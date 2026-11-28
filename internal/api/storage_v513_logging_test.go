package api

import (
	"bytes"
	"encoding/json"
	"log"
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

// v5.13 P3-1: 转移与清理结构化日志测试
//
// 设计：捕获 log.Output 验证日志格式（key=value，ELK/Loki 友好）。
// 修复前：log.Printf 使用纯文本日志，难以被日志系统解析与告警。
// 修复后：log.Printf("storage_transfer category=%s target=%s transferred=%d ... elapsed_ms=%d", ...)
//         log.Printf("cleanup deleted=%d freed_bytes=%d emergency_mode=%t ... elapsed_ms=%d", ...)
//
// 测试策略：替换 log.SetOutput 为 bytes.Buffer，触发 handler 后检查 buffer 内容含期望 key=value。

// captureLogOutput 替换 log.Output 为 bytes.Buffer，返回 cleanup 函数与 buffer 引用。
// 调用方应在测试结束后调用 cleanup 函数恢复 log 输出，避免影响其他测试。
func captureLogOutput(t *testing.T) (*bytes.Buffer, func()) {
	t.Helper()
	var buf bytes.Buffer
	origOut := log.Writer()
	origFlags := log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0) // 移除时间戳前缀，便于字符串匹配
	return &buf, func() {
		log.SetOutput(origOut)
		log.SetFlags(origFlags)
	}
}

// TestStorageTransferStructuredLog v5.13 P3-1: 验证 storageTransferHandler 输出结构化日志。
// 期望日志含：storage_transfer category=proxy target=<dir> transferred=<n> failed=0 failed_truncated=0 updated=0 db_error=false elapsed_ms=<n>
func TestStorageTransferStructuredLog(t *testing.T) {
	tmp := canonicalTransferTempDir(t)
	dataDir := filepath.Join(tmp, "data")
	targetDir := filepath.Join(tmp, "target")
	proxyDir := filepath.Join(dataDir, "proxy")
	if err := os.MkdirAll(proxyDir, 0o755); err != nil {
		t.Fatalf("MkdirAll proxyDir: %v", err)
	}
	// 创建 2 个测试文件
	os.WriteFile(filepath.Join(proxyDir, "1.mp4"), []byte("proxy1"), 0o644)
	os.WriteFile(filepath.Join(proxyDir, "2.mp4"), []byte("proxy2"), 0o644)

	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:             dataDir,
		MediaRoots:          []string{dataDir},
		SessionLocker:       session.New(),
		ExternalStorageDirs: []string{targetDir},
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 捕获 log 输出
	buf, restoreLog := captureLogOutput(t)
	defer restoreLog()

	// 触发转移
	// 使用 encoding/json 编码 body 避免 Windows 路径反斜杠未转义导致 JSON parse 失败
	reqBody, _ := json.Marshal(struct {
		Category  string `json:"category"`
		TargetDir string `json:"target_dir"`
	}{Category: "proxy", TargetDir: targetDir})
	resp, err := client.Post(apiURL("/storage/transfer"), "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST /storage/transfer error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// 读取响应体帮助诊断
		respBody := make([]byte, 1024)
		n, _ := resp.Body.Read(respBody)
		t.Fatalf("want 200, got %d, body: %s", resp.StatusCode, string(respBody[:n]))
	}

	// 验证 log 含期望字段
	logOutput := buf.String()
	if !strings.Contains(logOutput, "storage_transfer") {
		t.Errorf("log should contain 'storage_transfer' prefix, got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "category=proxy") {
		t.Errorf("log should contain 'category=proxy', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "transferred=2") {
		t.Errorf("log should contain 'transferred=2', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "failed=0") {
		t.Errorf("log should contain 'failed=0', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "failed_truncated=0") {
		t.Errorf("log should contain 'failed_truncated=0', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "updated=0") {
		t.Errorf("log should contain 'updated=0', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "db_error=false") {
		t.Errorf("log should contain 'db_error=false', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "elapsed_ms=") {
		t.Errorf("log should contain 'elapsed_ms=', got: %s", logOutput)
	}
}

// TestCleanupStructuredLog v5.13 P3-1: 验证 storageCleanupHandler 输出结构化日志。
// 期望日志含：cleanup deleted=0 freed_bytes=0 emergency_mode=false skipped=true reason=<...> elapsed_ms=<n>
// 注：未配置 storage_quota_gb / min_free_gb / cleanup_threshold_gb 时 cleanup 返回 400，不会输出日志。
// 配置一个 cleanup_threshold_bytes 使其进入 cleanup.Run，但无文件可清理时 skipped=true reason="not configured"。
func TestCleanupStructuredLog(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:             tmp,
		MediaRoots:          []string{tmp},
		SessionLocker:       session.New(),
		// 配置 cleanup_threshold_bytes 使其进入 tryRunCleanup 而非 400
		CleanupThresholdBytes: 100 * 1024 * 1024, // 100MB
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 捕获 log 输出
	buf, restoreLog := captureLogOutput(t)
	defer restoreLog()

	// 触发清理（target_gb=1 设置 1GB 阈值）
	resp, err := client.Post(apiURL("/storage/cleanup"), "application/json", strings.NewReader(`{"target_gb":1}`))
	if err != nil {
		t.Fatalf("POST /storage/cleanup error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	// 验证 log 含期望字段
	logOutput := buf.String()
	if !strings.Contains(logOutput, "cleanup ") {
		t.Errorf("log should contain 'cleanup ' prefix, got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "deleted=") {
		t.Errorf("log should contain 'deleted=', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "freed_bytes=") {
		t.Errorf("log should contain 'freed_bytes=', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "emergency_mode=") {
		t.Errorf("log should contain 'emergency_mode=', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "skipped=") {
		t.Errorf("log should contain 'skipped=', got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "elapsed_ms=") {
		t.Errorf("log should contain 'elapsed_ms=', got: %s", logOutput)
	}
}
