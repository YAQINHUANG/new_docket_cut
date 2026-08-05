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

// v5.12.2 P0-3 修复测试：importBatchHandler 配额写拒绝
//
// 设计：规格文档 §2.3 要求 4 处写操作集成 checkQuotaExceeded：
//   1. importSource
//   2. export
//   3. uploadSourceHandler
//   4. importBatchHandler  ← v5.12.2 补齐
//
// 修复前：v5.12 仅实现 3 处，importBatchHandler 漏掉 checkQuotaExceeded 调用，
// 超配额时仍可通过批量导入写入大量文件，绕过 P-06 配额写拒绝约束。
//
// 修复后：importBatchHandler 在 BindJSON + 路径数量上限校验后、并行 QuickHash 前调用
// checkQuotaExceeded，超配额时返回 507 + 中文错误提示。

// TestImportBatchQuotaExceededReturns507 验证超配额时批量导入返回 507（v5.12.2 P0-3）。
func TestImportBatchQuotaExceededReturns507(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	// 在 dataDir/proxy 写入 1000 字节使占用超过配额（配额 100 字节）
	os.MkdirAll(filepath.Join(tmp, "proxy"), 0o755)
	os.WriteFile(filepath.Join(tmp, "proxy", "big.mp4"), make([]byte, 1000), 0o644)

	// 准备 2 个测试源文件（pathAllowed 校验需要文件存在）
	srcFile1 := filepath.Join(tmp, "src1.mp4")
	srcFile2 := filepath.Join(tmp, "src2.mp4")
	os.WriteFile(srcFile1, []byte("x"), 0o644)
	os.WriteFile(srcFile2, []byte("y"), 0o644)

	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:            tmp,
		MediaRoots:         []string{tmp},
		SessionLocker:      session.New(),
		StorageQuotaBytes:  100, // 极低配额，dataDir 已超配额
	}
	_, srv := storageV510TestServer(t, deps)

	proj, _ := st.CreateProject("test")

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 尝试批量导入 → 应返回 507
	body := fmt.Sprintf(`{"paths":[%q,%q]}`, srcFile1, srcFile2)
	resp, err := client.Post(apiURL("/projects/"+strconvInt64(proj.ID)+"/sources/import-batch"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST import-batch error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInsufficientStorage {
		t.Fatalf("want 507 Insufficient Storage, got %d", resp.StatusCode)
	}
	var r map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if msg, ok := r["error"].(string); !ok || !strings.Contains(msg, "配额") {
		t.Errorf("error message should contain '配额', got: %v", r["error"])
	}

	// 验证 source 未被创建（配额拒绝应阻止写入）
	sources, _ := st.ListSources(proj.ID)
	if len(sources) != 0 {
		t.Errorf("quota exceeded should block source creation, got %d sources", len(sources))
	}
}

// TestImportBatchQuotaZeroAllowsImport 验证 storage_quota_gb=0 时批量导入正常工作（v5.12.2 P0-3 回归）。
// 配额=0 时跳过 checkQuotaExceeded，避免破坏向后兼容。
func TestImportBatchQuotaZeroAllowsImport(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	srcFile1 := filepath.Join(tmp, "src1.mp4")
	srcFile2 := filepath.Join(tmp, "src2.mp4")
	os.WriteFile(srcFile1, []byte("x"), 0o644)
	os.WriteFile(srcFile2, []byte("y"), 0o644)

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

	body := fmt.Sprintf(`{"paths":[%q,%q]}`, srcFile1, srcFile2)
	resp, err := client.Post(apiURL("/projects/"+strconvInt64(proj.ID)+"/sources/import-batch"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST import-batch error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusInsufficientStorage {
		t.Fatalf("quota=0 时不应返回 507, got %d", resp.StatusCode)
	}
	// 接受 200/202（批量导入统一返回 200/202，新源返回 202 表示 importing）
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		t.Fatalf("quota=0 时批量导入应返回 200/202, got %d", resp.StatusCode)
	}
	server.WaitImports()
}
