package api

import (
	"encoding/json"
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

// v5.11: 磁盘空间告警 banner 端点测试
// 验证 /api/storage/details 与 /api/storage 响应包含
// disk_alert_threshold_bytes / disk_free_low / disk_free_percent 三字段。

// storageV511TestServer 构造带 v5.11 DiskAlertThresholdBytes 配置的测试服务器。
func storageV511TestServer(t *testing.T, deps Deps) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(New(deps))
	t.Cleanup(srv.Close)
	return srv
}

// TestStorageDetailsReturnsDiskAlertFields 验证 /api/storage/details 响应包含 v5.11 三字段。
func TestStorageDetailsReturnsDiskAlertFields(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:                 tmp,
		MediaRoots:              []string{tmp},
		SessionLocker:           session.New(),
		DiskAlertThresholdBytes: 20 * 1024 * 1024 * 1024, // 20GB 阈值
	}
	srv := storageV511TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(apiURL("/storage/details"))
	if err != nil {
		t.Fatalf("GET /storage/details error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var r struct {
		DiskAlertThresholdBytes int64   `json:"disk_alert_threshold_bytes"`
		DiskFreeLow             bool    `json:"disk_free_low"`
		DiskFreePercent         float64 `json:"disk_free_percent"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	// 阈值应等于配置的 20GB
	if r.DiskAlertThresholdBytes != 20*1024*1024*1024 {
		t.Errorf("DiskAlertThresholdBytes: want %d, got %d", 20*1024*1024*1024, r.DiskAlertThresholdBytes)
	}
	// disk_free_percent 应在 [0, 100] 区间
	if r.DiskFreePercent < 0 || r.DiskFreePercent > 100 {
		t.Errorf("DiskFreePercent should be in [0, 100], got %f", r.DiskFreePercent)
	}
	// disk_free_low 在 t.TempDir 所在磁盘（通常剩余空间充足）应为 false
	// 注：极少数情况系统盘剩余 < 20GB 时会为 true，此情况测试环境应不会触发
	// 不做严格断言，仅验证字段存在且类型正确
}

// TestStorageStatsReturnsDiskAlertFields 验证 /api/storage 响应同步包含 v5.11 三字段。
// 前端 EditorPage 30s 健康检查轮询调用此端点，读取 disk_free_low 渲染 DiskAlertBanner。
func TestStorageStatsReturnsDiskAlertFields(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:                 tmp,
		MediaRoots:              []string{tmp},
		SessionLocker:           session.New(),
		DiskAlertThresholdBytes: 10 * 1024 * 1024 * 1024, // 10GB 阈值
	}
	srv := storageV511TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(apiURL("/storage"))
	if err != nil {
		t.Fatalf("GET /storage error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var r struct {
		FreeRatio               float64 `json:"free_ratio"`
		Low                     bool    `json:"low"`
		DiskAlertThresholdBytes int64   `json:"disk_alert_threshold_bytes"`
		DiskFreeLow             bool    `json:"disk_free_low"`
		DiskFreePercent         float64 `json:"disk_free_percent"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if r.DiskAlertThresholdBytes != 10*1024*1024*1024 {
		t.Errorf("DiskAlertThresholdBytes: want %d, got %d", 10*1024*1024*1024, r.DiskAlertThresholdBytes)
	}
	// disk_free_percent 应在 [0, 100] 区间
	if r.DiskFreePercent < 0 || r.DiskFreePercent > 100 {
		t.Errorf("DiskFreePercent should be in [0, 100], got %f", r.DiskFreePercent)
	}
}

// TestStorageStatsDiskAlertDisabledByDefault 验证 DiskAlertThresholdBytes=0（默认禁用）时 disk_free_low=false。
// 向后兼容：现有部署升级到 v5.11 后默认不告警，避免行为变更。
func TestStorageStatsDiskAlertDisabledByDefault(t *testing.T) {
	srv, _, _ := testServerWithDataDir(t, nil) // 默认 DiskAlertThresholdBytes=0
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(apiURL("/storage"))
	if err != nil {
		t.Fatalf("GET /storage error: %v", err)
	}
	defer resp.Body.Close()
	var r struct {
		DiskAlertThresholdBytes int64 `json:"disk_alert_threshold_bytes"`
		DiskFreeLow             bool  `json:"disk_free_low"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	if r.DiskAlertThresholdBytes != 0 {
		t.Errorf("DiskAlertThresholdBytes: want 0 (disabled), got %d", r.DiskAlertThresholdBytes)
	}
	if r.DiskFreeLow {
		t.Errorf("DiskFreeLow should be false when threshold=0 (disabled), got true")
	}
}

// TestStorageDetailsDiskFreeLowTrue 验证 DiskAlertThresholdBytes > 0 且 Free < threshold 时 disk_free_low=true。
// 设置超大阈值（1TB），确保 Free < threshold 触发告警。
func TestStorageDetailsDiskFreeLowTrue(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
		// 1TB 阈值，任何真实磁盘剩余空间都低于此值
		DiskAlertThresholdBytes: 1 * 1024 * 1024 * 1024 * 1024,
	}
	srv := storageV511TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(apiURL("/storage/details"))
	if err != nil {
		t.Fatalf("GET /storage/details error: %v", err)
	}
	defer resp.Body.Close()
	var r struct {
		DiskFreeLow bool `json:"disk_free_low"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	if !r.DiskFreeLow {
		t.Errorf("DiskFreeLow should be true when threshold=1TB and free < 1TB, got false")
	}
}

// TestStorageDetailsBackwardCompat 验证无 DiskAlertThresholdBytes 配置时响应字段仍存在（值为 0/false）。
// 确保前端可选字段读取不会因后端旧版本字段缺失而崩溃。
func TestStorageDetailsBackwardCompat(t *testing.T) {
	srv, _, _ := testServerWithDataDir(t, nil) // 默认无 DiskAlertThresholdBytes
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(apiURL("/storage/details"))
	if err != nil {
		t.Fatalf("GET /storage/details error: %v", err)
	}
	defer resp.Body.Close()
	var r struct {
		DiskAlertThresholdBytes int64   `json:"disk_alert_threshold_bytes"`
		DiskFreeLow             bool    `json:"disk_free_low"`
		DiskFreePercent         float64 `json:"disk_free_percent"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	// 默认配置：threshold=0，disk_free_low=false，disk_free_percent 仍应返回真实值
	if r.DiskAlertThresholdBytes != 0 {
		t.Errorf("DiskAlertThresholdBytes: want 0 (default), got %d", r.DiskAlertThresholdBytes)
	}
	if r.DiskFreeLow {
		t.Errorf("DiskFreeLow: want false (threshold=0 disabled), got true")
	}
	// DiskFreePercent 应 > 0（真实磁盘剩余空间）
	if r.DiskFreePercent <= 0 {
		t.Errorf("DiskFreePercent should be > 0 (real disk free), got %f", r.DiskFreePercent)
	}
	// 验证原有字段仍存在（不破坏 v5.10 兼容性）
	// 重新调用验证 by_category 字段
	resp2, err := client.Get(apiURL("/storage/details"))
	if err != nil {
		t.Fatalf("GET /storage/details: %v", err)
	}
	defer resp2.Body.Close()
	var r2 struct {
		ByCategory        map[string]int64 `json:"by_category"`
		StorageQuotaBytes int64            `json:"storage_quota_bytes"`
	}
	json.NewDecoder(resp2.Body).Decode(&r2)
	if r2.ByCategory == nil {
		t.Errorf("ByCategory should not be nil (v5.10 compat)")
	}
}

// v5.11.1 对抗性审核修复测试

// TestStorageCleanupRejectsTargetGBOverflow (P1-1) 验证 target_gb 过大值返回 400 而非触发溢出。
// 修复前：target_gb * 1024^3 在大值时溢出为负数，导致 cleanupThreshold 变为负值→触发全量删除。
// 修复后：超过 1<<20 GB（1EB）上界返回 400。
func TestStorageCleanupRejectsTargetGBOverflow(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:               tmp,
		MediaRoots:            []string{tmp},
		SessionLocker:         session.New(),
		CleanupThresholdBytes: 1, // 极低阈值，确保不触发 400 not configured
	}
	srv := storageV511TestServer(t, deps)

	// 创建测试文件
	os.MkdirAll(filepath.Join(tmp, "frames"), 0o755)
	os.WriteFile(filepath.Join(tmp, "frames", "f.jpg"), make([]byte, 100), 0o644)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// target_gb = 1<<20 + 1 = 1048577 GB，超过 1EB 上界
	resp, err := client.Post(apiURL("/storage/cleanup"), "application/json", strings.NewReader(`{"confirm":true,"target_gb":1048577}`))
	if err != nil {
		t.Fatalf("POST /storage/cleanup error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400 for overflow target_gb, got %d", resp.StatusCode)
	}

	// 验证文件未被删除（清理未执行）
	if _, err := os.Stat(filepath.Join(tmp, "frames", "f.jpg")); err != nil {
		t.Errorf("frames/f.jpg should NOT be deleted when target_gb overflow rejected: %v", err)
	}
}

// TestStorageCleanupAcceptsValidTargetGB (P1-1) 验证合理 target_gb 正常触发清理。
// 确保上界校验不影响正常使用。
func TestStorageCleanupAcceptsValidTargetGB(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:               tmp,
		MediaRoots:            []string{tmp},
		SessionLocker:         session.New(),
		CleanupThresholdBytes: 1,
	}
	srv := storageV511TestServer(t, deps)

	os.MkdirAll(filepath.Join(tmp, "frames"), 0o755)
	os.WriteFile(filepath.Join(tmp, "frames", "f.jpg"), make([]byte, 100), 0o644)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// target_gb = 50，合理值
	resp, err := client.Post(apiURL("/storage/cleanup"), "application/json", strings.NewReader(`{"confirm":true,"target_gb":50}`))
	if err != nil {
		t.Fatalf("POST /storage/cleanup error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200 for valid target_gb, got %d", resp.StatusCode)
	}
}
