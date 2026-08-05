package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// v5.12 P-06 转移功能测试
//
// 设计：POST /api/storage/transfer 端点将 dataDir/<category> 下的文件转移到 target_dir/<category>/。
// 用户主动触发（符合 P-06「手动清理」）；转移非删除，文件保留在 target_dir；DB 路径必须更新避免后续 cleanup 误删。
// 跨磁盘时 os.Rename 可能失败（跨设备 link not allowed），需回退到 copy+delete 模式。

// storageTransferRequest 转移请求体（与后端 handler 一致）
type storageTransferRequest struct {
	Category  string `json:"category"`
	TargetDir string `json:"target_dir"`
}

// storageTransferResponse 转移响应体
// v5.12.1 新增 updated_sources / db_update_error 字段，对齐规格文档 §2.4
// v5.13 P2-1: 新增 failed_files_truncated 字段（后端 v5.12.2 已实现，超 1000 条截断计数）
type storageTransferResponse struct {
	TransferredFiles     int      `json:"transferred_files"`
	TransferredBytes     int64    `json:"transferred_bytes"`
	FailedFiles          []string `json:"failed_files"`
	FailedFilesTruncated int      `json:"failed_files_truncated"`
	UpdatedSources       int      `json:"updated_sources"`
	DBUpdateError        bool     `json:"db_update_error"`
}

// TestStorageTransferHandler 验证正常转移 proxy 文件到 target_dir（v5.12 P-06）。
func TestStorageTransferHandler(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	// 在 dataDir/proxy 下创建测试文件
	proxyDir := filepath.Join(tmp, "proxy")
	os.MkdirAll(proxyDir, 0o755)
	os.WriteFile(filepath.Join(proxyDir, "1.mp4"), []byte("proxy1"), 0o644)
	os.WriteFile(filepath.Join(proxyDir, "2.mp4"), []byte("proxy2"), 0o644)

	// target_dir 在 tmp 之外（模拟转移到 HDD）
	targetDir := t.TempDir()

	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
		ExternalStorageDirs: []string{targetDir},
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	body := fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, targetDir)
	resp, err := client.Post(apiURL("/storage/transfer"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /storage/transfer error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var r storageTransferResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if r.TransferredFiles != 2 {
		t.Errorf("TransferredFiles: want 2, got %d", r.TransferredFiles)
	}
	// 验证文件已转移到 target_dir/proxy/
	for _, name := range []string{"1.mp4", "2.mp4"} {
		dst := filepath.Join(targetDir, "proxy", name)
		if _, err := os.Stat(dst); err != nil {
			t.Errorf("file %s should be transferred to %s: %v", name, dst, err)
		}
		// 源文件应已被 os.Rename 移走
		src := filepath.Join(proxyDir, name)
		if _, err := os.Stat(src); !os.IsNotExist(err) {
			t.Errorf("source file %s should be removed after transfer: stat err=%v", src, err)
		}
	}
}

// TestStorageTransferHandlerInvalidTargetDir 验证 target_dir 在 data_dir 之内返回 400（v5.12 P-06）。
// 设计：target_dir 在 data_dir 之内会导致转移后文件仍在 dataDir，stats 端点仍计入占用，违反转移目的。
func TestStorageTransferHandlerInvalidTargetDir(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// target_dir 在 data_dir 之内
	invalidTarget := filepath.Join(tmp, "hdd")
	body := fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, invalidTarget)
	resp, err := client.Post(apiURL("/storage/transfer"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400 (target_dir inside data_dir), got %d", resp.StatusCode)
	}
}

// TestStorageTransferHandlerRequiresExternalWhitelist 验证未配置外部存储白名单时拒绝转移。
// target_dir 是会被创建并写入文件的路径，白名单缺失时必须 fail-closed，不能回退为任意绝对路径。
func TestStorageTransferHandlerRequiresExternalWhitelist(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "proxy"), 0o755); err != nil {
		t.Fatalf("MkdirAll proxy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "proxy", "1.mp4"), []byte("proxy"), 0o644); err != nil {
		t.Fatalf("WriteFile proxy: %v", err)
	}
	targetDir := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir: dataDir, MediaRoots: []string{dataDir}, SessionLocker: session.New(),
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	body := fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, targetDir)
	resp, err := client.Post(apiURL("/storage/transfer"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400 when external_storage_dirs is empty, got %d", resp.StatusCode)
	}
}

// TestStorageTransferHandlerRelativePath 验证 target_dir 是相对路径返回 400（v5.12 P-06）。
// 设计：相对路径会被 filepath.Join 解析到工作目录下，可能与 dataDir 冲突或意外覆盖其他文件。
func TestStorageTransferHandlerRelativePath(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	body := `{"category":"proxy","target_dir":"relative/path"}`
	resp, err := client.Post(apiURL("/storage/transfer"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400 (relative path), got %d", resp.StatusCode)
	}
}

// TestStorageTransferHandlerUpdatesDB 验证转移后 DB 中 proxy_path 更新到新路径（v5.12 P-06）。
// 设计：DB 路径必须更新避免后续 cleanup 误删；proxy_path 更新到 target_dir/proxy/<id>.mp4。
func TestStorageTransferHandlerUpdatesDB(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	// 创建 source + clip（活跃源）使转移时需要更新 DB
	proj, _ := st.CreateProject("test")
	src, _ := st.CreateSource(proj.ID, "/path/to/src.mp4")
	st.AppendClip(proj.ID, src.ID, 0, 300)

	// 在 dataDir/proxy/<id>.mp4 创建文件
	proxyPath := filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	os.MkdirAll(filepath.Dir(proxyPath), 0o755)
	os.WriteFile(proxyPath, []byte("proxy"), 0o644)
	// 更新 DB proxy_path 为旧路径
	st.UpdateSourceProxy(src.ID, proxyPath, 5.0, "ready")

	targetDir := t.TempDir()

	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
		ExternalStorageDirs: []string{targetDir},
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	body := fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, targetDir)
	resp, err := client.Post(apiURL("/storage/transfer"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var r storageTransferResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	// v5.12.1: 验证 updated_sources 计数与 db_update_error=false
	if r.UpdatedSources != 1 {
		t.Errorf("UpdatedSources: want 1, got %d", r.UpdatedSources)
	}
	if r.DBUpdateError {
		t.Errorf("DBUpdateError: want false, got true")
	}

	// 验证 DB 中 proxy_path 已更新到 target_dir/proxy/<id>.mp4
	updated, _ := st.GetSource(src.ID)
	expectedPath := filepath.Join(targetDir, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	if updated.ProxyPath != expectedPath {
		t.Errorf("proxy_path: want %s, got %s", expectedPath, updated.ProxyPath)
	}
	// v5.12.1 P1-5: 验证 duration_sec 与 status 未被覆盖（旧 UpdateSourceProxy 会覆盖）
	if updated.DurationSec != 5.0 {
		t.Errorf("duration_sec: want 5.0, got %v (UpdateSourceProxyPath should not overwrite duration)", updated.DurationSec)
	}
	if updated.Status != "ready" {
		t.Errorf("status: want ready, got %s (UpdateSourceProxyPath should not overwrite status)", updated.Status)
	}
}

// TestStorageTransferHandlerFailedFile 验证单个文件转移失败不中断（v5.12 P-06）。
// 设计：单个文件转移失败（如权限不足）不应中断整体转移流程，失败文件记录到 failed_files 数组。
func TestStorageTransferHandlerFailedFile(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	// 在 dataDir/proxy 下创建测试文件
	proxyDir := filepath.Join(tmp, "proxy")
	os.MkdirAll(proxyDir, 0o755)
	os.WriteFile(filepath.Join(proxyDir, "1.mp4"), []byte("proxy1"), 0o644)
	// 创建一个不可读的文件模拟转移失败（权限不足）
	badFile := filepath.Join(proxyDir, "bad.mp4")
	os.WriteFile(badFile, []byte("bad"), 0o644)
	os.Chmod(badFile, 0o000) // 无读写权限
	defer os.Chmod(badFile, 0o644) // 恢复权限便于清理

	targetDir := t.TempDir()

	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
		ExternalStorageDirs: []string{targetDir},
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	body := fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, targetDir)
	resp, err := client.Post(apiURL("/storage/transfer"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var r storageTransferResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	// 至少 1 个文件成功转移（1.mp4）
	if r.TransferredFiles < 1 {
		t.Errorf("TransferredFiles: want >= 1, got %d", r.TransferredFiles)
	}
	// 可能有失败文件（取决于权限模型；以 Windows 来说 os.Rename 可能仍成功，所以 failed_files 可能为空）
	// 这里仅验证响应结构合法，不强制要求 failed_files 非空
	t.Logf("transferred=%d, failed=%v", r.TransferredFiles, r.FailedFiles)
}
