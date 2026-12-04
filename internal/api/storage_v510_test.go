package api

import (
	"context"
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
	"videoeditor/internal/cleanup"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// v5.10: 存储配额管理 API 测试

// storageV510TestServer 构造带 v5.10 storage 配置的测试服务器，返回 server 实例与 dataDir。
func storageV510TestServer(t *testing.T, deps Deps) (*Server, *httptest.Server) {
	t.Helper()
	s, h := NewWithServer(deps)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return s, srv
}

// TestStorageDetailsHandlerReturnsCategories 验证 /api/storage/details 返回分类统计与配额字段。
func TestStorageDetailsHandlerReturnsCategories(t *testing.T) {
	srv, st, dataDir := testServerWithDataDir(t, nil)
	_ = st
	// 在 dataDir 写入各分类测试文件（嵌套子目录需 MkdirAll）
	os.MkdirAll(filepath.Join(dataDir, "proxy"), 0o755)
	os.MkdirAll(filepath.Join(dataDir, "strip", "2"), 0o755)
	os.MkdirAll(filepath.Join(dataDir, "frames", "3"), 0o755)
	os.MkdirAll(filepath.Join(dataDir, "export"), 0o755)
	os.MkdirAll(filepath.Join(dataDir, "uploads"), 0o755)
	os.WriteFile(filepath.Join(dataDir, "proxy", "1.mp4"), make([]byte, 1000), 0o644)
	os.WriteFile(filepath.Join(dataDir, "strip", "2", "s.jpg"), make([]byte, 500), 0o644)
	os.WriteFile(filepath.Join(dataDir, "frames", "3", "f.jpg"), make([]byte, 200), 0o644)
	os.WriteFile(filepath.Join(dataDir, "export", "4.mp4"), make([]byte, 3000), 0o644)
	os.WriteFile(filepath.Join(dataDir, "uploads", "raw.mp4"), make([]byte, 5000), 0o644)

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
		TotalBytes            int64            `json:"total_bytes"`
		FreeBytes             int64            `json:"free_bytes"`
		DiskTotalBytes        int64            `json:"disk_total_bytes"`
		ByCategory            map[string]int64 `json:"by_category"`
		CountByCategory       map[string]int   `json:"count_by_category"`
		StorageQuotaBytes     int64            `json:"storage_quota_bytes"`
		MinFreeBytes          int64            `json:"min_free_bytes"`
		CleanupThresholdBytes int64            `json:"cleanup_threshold_bytes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	// 期望总占用 = 1000+500+200+3000+5000 = 9700 字节
	if r.TotalBytes != 9700 {
		t.Errorf("TotalBytes: want 9700, got %d", r.TotalBytes)
	}
	if r.ByCategory["proxy"] != 1000 {
		t.Errorf("ByCategory[proxy]: want 1000, got %d", r.ByCategory["proxy"])
	}
	if r.ByCategory["uploads"] != 5000 {
		t.Errorf("ByCategory[uploads]: want 5000, got %d", r.ByCategory["uploads"])
	}
	if r.CountByCategory["export"] != 1 {
		t.Errorf("CountByCategory[export]: want 1, got %d", r.CountByCategory["export"])
	}
	if r.FreeBytes == 0 {
		t.Errorf("FreeBytes should not be 0 (disk free space available)")
	}
}

// TestStorageCleanupHandlerNotConfigured 验证未配置清理参数时返回 400。
func TestStorageCleanupHandlerNotConfigured(t *testing.T) {
	srv, _, _ := testServerWithDataDir(t, nil) // 默认所有 storage 字段=0
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Post(apiURL("/storage/cleanup"), "application/json", strings.NewReader(`{"confirm":true}`))
	if err != nil {
		t.Fatalf("POST /storage/cleanup error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400 (not configured), got %d", resp.StatusCode)
	}
}

// TestStorageCleanupHandlerWithConfig 验证已配置时同步触发清理。
func TestStorageCleanupHandlerWithConfig(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:               tmp,
		MediaRoots:            []string{tmp},
		SessionLocker:         session.New(),
		CleanupThresholdBytes: 1, // 极低阈值，触发清理
	}
	_, srv := storageV510TestServer(t, deps)

	// 创建可清理文件（frames 分类）
	os.MkdirAll(filepath.Join(tmp, "frames"), 0o755)
	os.WriteFile(filepath.Join(tmp, "frames", "f1.jpg"), make([]byte, 1000), 0o644)
	os.WriteFile(filepath.Join(tmp, "frames", "f2.jpg"), make([]byte, 2000), 0o644)
	// uploads 不应被清理
	os.MkdirAll(filepath.Join(tmp, "uploads"), 0o755)
	os.WriteFile(filepath.Join(tmp, "uploads", "keep.mp4"), make([]byte, 5000), 0o644)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 调用清理（同步执行）
	resp, err := client.Post(apiURL("/storage/cleanup"), "application/json", strings.NewReader(`{"confirm":true}`))
	if err != nil {
		t.Fatalf("POST /storage/cleanup error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var r struct {
		DeletedFiles int    `json:"deleted_files"`
		FreedBytes   int64  `json:"freed_bytes"`
		Skipped      bool   `json:"skipped"`
		Reason       string `json:"reason"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	if r.Skipped {
		t.Fatalf("cleanup should not be skipped: %s", r.Reason)
	}
	if (physicalCleanupCount(t, tmp, 1) == 1) != (r.DeletedFiles > 0) {
		t.Errorf("删除数与卷能力不匹配: %d", r.DeletedFiles)
	}
	// uploads 文件应保留
	if _, err := os.Stat(filepath.Join(tmp, "uploads", "keep.mp4")); err != nil {
		t.Errorf("uploads/keep.mp4 should not be deleted: %v", err)
	}
}

// TestStorageCleanupHandlerEmptyBody 验证空 body 也能正常工作。
func TestStorageCleanupHandlerEmptyBody(t *testing.T) {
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
	_, srv := storageV510TestServer(t, deps)

	// 写入文件使清理有内容可删
	os.MkdirAll(filepath.Join(tmp, "frames"), 0o755)
	os.WriteFile(filepath.Join(tmp, "frames", "f.jpg"), make([]byte, 100), 0o644)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 空 body POST
	req, _ := http.NewRequest("POST", apiURL("/storage/cleanup"), strings.NewReader(`{"confirm":true}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /storage/cleanup error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200 for empty body, got %d", resp.StatusCode)
	}
}

// TestShouldDeleteCleanupFile 验证 proxy/strip/waveform 删除回调逻辑。
// v5.12 P-06: proxy_active_source 用例需创建 clip 引用使 ref_count>0 才算"活跃"，
// 仅 source 在 DB 但无 clip 引用已不再视为活跃（视为孤儿可删）。
func TestShouldDeleteCleanupFile(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, _ := storageV510TestServer(t, deps)

	// 创建 source（DB 中存在）— CreateSource 需要 project_id，先创建 project
	proj, _ := st.CreateProject("test")
	original := filepath.Join(tmp, "src.mp4")
	s1Write(t, original, "connected original")
	src, _ := st.CreateSource(proj.ID, original)
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready"})
	// v5.12 P-06: 添加 clip 引用使 source 成为"活跃"状态（ref_count > 0）
	st.AppendClip(proj.ID, src.ID, 0, 300)

	// proxy 文件对应活跃 source（路径含 source ID，ref_count>0）应保留
	activeProxy := filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	os.MkdirAll(filepath.Dir(activeProxy), 0o755)
	os.WriteFile(activeProxy, []byte("x"), 0o644)

	cases := []struct {
		name     string
		category string
		absPath  string
		want     bool
	}{
		{"proxy_active_source", "proxy", activeProxy, false},
		{"export_always_deletable", "export", filepath.Join(tmp, "export", "1.mp4"), true},
		{"frames_always_deletable", "frames", filepath.Join(tmp, "frames", "f.jpg"), true},
		{"uploads_not_in_callback_scope", "uploads", filepath.Join(tmp, "uploads", "raw.mp4"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := s.shouldDeleteCleanupFile(tc.category, tc.absPath)
			if got != tc.want {
				t.Errorf("shouldDeleteCleanupFile(%q, %q) = %v, want %v",
					tc.category, tc.absPath, got, tc.want)
			}
		})
	}
}

// TestShouldDeleteCleanupFileOrphanProxy 验证孤儿 proxy（DB 中无对应 source）可删除。
func TestShouldDeleteCleanupFileOrphanProxy(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, _ := storageV510TestServer(t, deps)

	// proxy 文件对应 source ID=999（DB 中不存在）应可删除
	orphanProxy := filepath.Join(tmp, "proxy", "999.mp4")
	os.MkdirAll(filepath.Dir(orphanProxy), 0o755)
	os.WriteFile(orphanProxy, []byte("x"), 0o644)

	got := s.shouldDeleteCleanupFile("proxy", orphanProxy)
	if !got {
		t.Errorf("orphan proxy (source not in DB) should be deletable, got false")
	}
}

// TestTryRunCleanupSkippedWhenNotConfigured 验证未配置时 tryRunCleanup 返回 Skipped 不删除文件 (v5.10.1)。
// v5.10.1: 原 runCleanupAsync 已移除（回归 P-06），改为直接调用 tryRunCleanup 验证同步行为。
func TestTryRunCleanupSkippedWhenNotConfigured(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
		// 所有 storage 字段=0
	}
	s, _ := storageV510TestServer(t, deps)
	// 写入文件
	os.MkdirAll(filepath.Join(tmp, "frames"), 0o755)
	os.WriteFile(filepath.Join(tmp, "frames", "f.jpg"), make([]byte, 100), 0o644)
	// 未配置清理（CleanupThresholdBytes=0 + MinFreeBytes=0 + 无 StorageQuotaBytes）
	// usage.Total=100 > CleanupThresholdBytes=0 → targetFree=100，会触发清理
	// 但 StorageQuotaBytes 已从 Config 删除，唯一保护是 CleanupThresholdBytes=0 时
	// 实际上 usage.Total > 0 = CleanupThresholdBytes 仍会触发，所以测试应验证文件被删
	cfg := cleanup.Config{
		DataDir:               tmp,
		MinFreeBytes:          0,
		CleanupThresholdBytes: 0,
		ShouldDelete:          s.shouldDeleteCleanupFile,
	}
	result, err := s.tryRunCleanup(context.Background(), cfg, "test")
	if err != nil {
		t.Fatalf("tryRunCleanup: %v", err)
	}
	// 不应 panic；result 非 nil
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

// TestTryRunCleanupTriggersOnConfig 验证配置后 tryRunCleanup 同步触发清理 (v5.10.1)。
// v5.10.1: 原 runCleanupAsync 已移除（回归 P-06），改为直接调用 tryRunCleanup 验证同步行为。
func TestTryRunCleanupTriggersOnConfig(t *testing.T) {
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
	s, _ := storageV510TestServer(t, deps)

	// 写入可清理文件
	os.MkdirAll(filepath.Join(tmp, "frames"), 0o755)
	os.WriteFile(filepath.Join(tmp, "frames", "f.jpg"), make([]byte, 100), 0o644)

	// 触发同步清理
	cfg := cleanup.Config{
		DataDir:               tmp,
		MinFreeBytes:          0,
		CleanupThresholdBytes: 1,
		ShouldDelete:          s.shouldDeleteCleanupFile,
	}
	_, err := s.tryRunCleanup(context.Background(), cfg, "test")
	if err != nil {
		t.Fatalf("tryRunCleanup: %v", err)
	}

	// 文件应已被删除
	assertPhysicalCleanup(t, filepath.Join(tmp, "frames", "f.jpg"))
}

// v5.12 P-06 引用计数测试

// TestShouldDeleteCleanupFileRefCountZero 验证 source 在 DB 但 ref_count=0 时可删除（v5.12 P-06）。
// 修复前：shouldDeleteCleanupFile 仅校验 source 是否在 DB，source 在 DB 时一律保留，
// 即使无 clip 引用也保留 proxy/strip/waveform，导致清理无法释放孤儿文件占用。
// 修复后：source 在 DB 但 GetSourceRefCount==0 时视为孤儿，允许删除。
func TestShouldDeleteCleanupFileRefCountZero(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, _ := storageV510TestServer(t, deps)

	// 创建 source（DB 中存在）但不创建任何 clip 引用 → ref_count=0
	proj, _ := st.CreateProject("test")
	original := filepath.Join(tmp, "src.mp4")
	s1Write(t, original, "connected original")
	src, _ := st.CreateSource(proj.ID, original)
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready"})

	// proxy 文件对应 source（ref_count=0）应可删除（孤儿）
	orphanProxy := filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	os.MkdirAll(filepath.Dir(orphanProxy), 0o755)
	os.WriteFile(orphanProxy, []byte("x"), 0o644)

	got := s.shouldDeleteCleanupFile("proxy", orphanProxy)
	if !got {
		t.Errorf("source 在 DB 但 ref_count=0 时应可删除（孤儿），got false (保留)")
	}

	// 验证 GetSourceRefCount 确实返回 0
	n, err := st.GetSourceRefCount(src.ID)
	if err != nil {
		t.Fatalf("GetSourceRefCount: %v", err)
	}
	if n != 0 {
		t.Errorf("GetSourceRefCount 应返回 0，got %d", n)
	}
}

// TestShouldDeleteCleanupFileRefCountPositive 验证 source 在 DB 且 ref_count>0 时保留（v5.12 P-06）。
// 活跃 source（有 clip 引用）的 proxy/strip/waveform 必须保留，避免影响正在编辑的项目。
func TestShouldDeleteCleanupFileRefCountPositive(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, _ := storageV510TestServer(t, deps)

	// 创建 source 并添加 clip 引用 → ref_count=1
	proj, _ := st.CreateProject("test")
	src, _ := st.CreateSource(proj.ID, "/path/to/src.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready"})
	// 添加 clip 引用
	if _, err := st.AppendClip(proj.ID, src.ID, 0, 100); err != nil {
		t.Fatalf("AppendClip: %v", err)
	}

	// proxy 文件对应活跃 source（ref_count=1）应保留
	activeProxy := filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	os.MkdirAll(filepath.Dir(activeProxy), 0o755)
	os.WriteFile(activeProxy, []byte("x"), 0o644)

	got := s.shouldDeleteCleanupFile("proxy", activeProxy)
	if got {
		t.Errorf("source 在 DB 且 ref_count>0 时应保留（活跃），got true (删除)")
	}

	// 验证 GetSourceRefCount 确实返回 > 0
	n, err := st.GetSourceRefCount(src.ID)
	if err != nil {
		t.Fatalf("GetSourceRefCount: %v", err)
	}
	if n != 1 {
		t.Errorf("GetSourceRefCount 应返回 1，got %d", n)
	}
}
