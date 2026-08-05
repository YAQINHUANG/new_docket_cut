package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// v5.12 P-06 配额写拒绝测试
//
// 设计：storage_quota_gb 配置后，写操作（import/export/upload）必须先校验当前 dataDir 占用
// 是否超配额，超配额时返回 507 Insufficient Storage + 中文错误提示。
// storage_quota_gb=0 时跳过校验（向后兼容）；读取/列表/登录等非写操作不受影响。

// TestImportSourceQuotaExceededReturns507 验证超配额时导入返回 507（v5.12 P-06）。
// 修复前：storage_quota_gb 仅用于 stats 端点展示，写操作前不校验，超配额仍可写入导致磁盘满。
// 修复后：importSource 在创建 source 前调用 checkQuotaExceeded，超配额时返回 507。
func TestImportSourceQuotaExceededReturns507(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	// 在 dataDir 写入 1000 字节文件，配额设为 100 字节 → 超配额
	os.MkdirAll(filepath.Join(tmp, "proxy"), 0o755)
	os.WriteFile(filepath.Join(tmp, "proxy", "big.mp4"), make([]byte, 1000), 0o644)

	// 创建测试源文件路径（pathAllowed 校验需要）
	srcFile := filepath.Join(tmp, "src.mp4")
	os.WriteFile(srcFile, []byte("x"), 0o644)

	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:            tmp,
		MediaRoots:         []string{tmp},
		SessionLocker:      session.New(),
		StorageQuotaBytes:  100, // 极低配额，dataDir 已超配额
	}
	_, srv := storageV510TestServer(t, deps)

	// 创建项目
	proj, _ := st.CreateProject("test")

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 尝试导入 → 应返回 507
	body := fmt.Sprintf(`{"path":%q}`, srcFile)
	resp, err := client.Post(apiURL("/projects/"+strconvInt64(proj.ID)+"/sources/import"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST import error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInsufficientStorage {
		t.Fatalf("want 507 Insufficient Storage, got %d", resp.StatusCode)
	}
	var r map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&r)
	if msg, ok := r["error"].(string); !ok || !strings.Contains(msg, "配额") {
		t.Errorf("error message should contain '配额', got: %v", r["error"])
	}
}

// TestExportQuotaExceededReturns507 验证超配额时导出返回 507（v5.12 P-06）。
func TestExportQuotaExceededReturns507(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	// 在 dataDir 写入大文件使超配额
	os.MkdirAll(filepath.Join(tmp, "proxy"), 0o755)
	os.WriteFile(filepath.Join(tmp, "proxy", "big.mp4"), make([]byte, 1000), 0o644)

	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:            tmp,
		MediaRoots:         []string{tmp},
		SessionLocker:      session.New(),
		StorageQuotaBytes:  100, // 极低配额
	}
	_, srv := storageV510TestServer(t, deps)

	// 创建项目 + clip（导出需要 clip）
	proj, _ := st.CreateProject("test")
	src, _ := st.CreateSource(proj.ID, "/path/to/src.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready"})
	st.AppendClip(proj.ID, src.ID, 0, 30)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 尝试导出 → 应返回 507
	body := `{"resolution":"720p","fps":30}`
	resp, err := client.Post(apiURL("/projects/"+strconvInt64(proj.ID)+"/export"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST export error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInsufficientStorage {
		t.Fatalf("want 507 Insufficient Storage, got %d", resp.StatusCode)
	}
}

// TestQuotaExceededSkippedWhenQuotaZero 验证 storage_quota_gb=0 时不校验（向后兼容）。
func TestQuotaExceededSkippedWhenQuotaZero(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	// 在 dataDir 写入大文件（但 quota=0 不校验）
	os.MkdirAll(filepath.Join(tmp, "proxy"), 0o755)
	os.WriteFile(filepath.Join(tmp, "proxy", "big.mp4"), make([]byte, 1000), 0o644)

	srcFile := filepath.Join(tmp, "src.mp4")
	os.WriteFile(srcFile, []byte("x"), 0o644)

	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:           tmp,
		MediaRoots:        []string{tmp},
		SessionLocker:     session.New(),
		StorageQuotaBytes: 0, // 禁用配额校验
	}
	server, srv := storageV510TestServer(t, deps)

	proj, _ := st.CreateProject("test")

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 导入应正常工作（不返回 507）
	body := fmt.Sprintf(`{"path":%q}`, srcFile)
	resp, err := client.Post(apiURL("/projects/"+strconvInt64(proj.ID)+"/sources/import"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST import error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusInsufficientStorage {
		t.Fatalf("quota=0 时不应返回 507, got %d", resp.StatusCode)
	}
	// 接受 200/202（去重返回 200，新源返回 202）
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		t.Fatalf("quota=0 时导入应成功 (200/202), got %d", resp.StatusCode)
	}
	server.WaitImports()
}

// TestQuotaExceededNotAffectReadOps 验证超配额时读取/列表正常工作（v5.12 P-06）。
// 配额写拒绝不得阻断读取/列表/登录等非写操作。
func TestQuotaExceededNotAffectReadOps(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	os.MkdirAll(filepath.Join(tmp, "proxy"), 0o755)
	os.WriteFile(filepath.Join(tmp, "proxy", "big.mp4"), make([]byte, 1000), 0o644)

	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:            tmp,
		MediaRoots:         []string{tmp},
		SessionLocker:      session.New(),
		StorageQuotaBytes:  100, // 极低配额
	}
	_, srv := storageV510TestServer(t, deps)

	// 创建项目
	st.CreateProject("test")

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 1. 列出项目（读取操作）
	resp, err := client.Get(apiURL("/projects"))
	if err != nil {
		t.Fatalf("GET /projects error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /projects: want 200, got %d (read ops should not be blocked by quota)", resp.StatusCode)
	}

	// 2. 获取存储详情（读取操作）
	resp, err = client.Get(apiURL("/storage/details"))
	if err != nil {
		t.Fatalf("GET /storage/details error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /storage/details: want 200, got %d (read ops should not be blocked by quota)", resp.StatusCode)
	}
}

// strconvInt64 是测试辅助函数，避免引入 strconv 包到测试文件。
// 放在测试文件内便于维护；与 strconv.FormatInt 等价。
func strconvInt64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// 保留 httptest 引用避免 unused 编译错误（若后续测试不再用 httptest 可删除）。
var _ = httptest.NewServer
