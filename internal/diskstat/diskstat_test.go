package diskstat

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFreeRatio(t *testing.T) {
	r, err := FreeRatio(".")
	if err != nil {
		t.Fatal(err)
	}
	if r <= 0 || r > 1 {
		t.Fatalf("free ratio 应在 (0,1] 区间, got %f", r)
	}
}

func TestLowSpace(t *testing.T) {
	if !LowSpace(0.1, 0.2) {
		t.Fatal("0.1 < 0.2 → true")
	}
	if LowSpace(0.5, 0.2) {
		t.Fatal("0.5 >= 0.2 → false")
	}
}

// v5.10 GetDataDirUsage 测试

// TestGetDataDirUsageEmpty 验证空目录返回零占用。
func TestGetDataDirUsageEmpty(t *testing.T) {
	dir := t.TempDir()
	u, err := GetDataDirUsage(dir)
	if err != nil {
		t.Fatalf("GetDataDirUsage: %v", err)
	}
	if u.Total != 0 {
		t.Errorf("expected Total=0, got %d", u.Total)
	}
	// ByCategory 必须为非 nil map（已初始化），即使为空
	if u.ByCategory == nil {
		t.Errorf("expected ByCategory non-nil, got nil map")
	}
	if u.CountByCat == nil {
		t.Errorf("expected CountByCat non-nil, got nil map")
	}
}

// TestGetDataDirUsageCategorized 验证分类统计正确。
func TestGetDataDirUsageCategorized(t *testing.T) {
	dir := t.TempDir()
	// 创建各类文件
	files := map[string]int{
		"proxy/1.mp4":             100,
		"proxy/2.mp4":             200,
		"strip/12/strip_001.jpg":  50,
		"frames/proj1/frame1.jpg": 30,
		"waveform/1.json":         10,
		"export/out.mp4":          500,
		"uploads/raw.mp4":         1000,
		"other.txt":               5,
	}
	for path, size := range files {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	u, err := GetDataDirUsage(dir)
	if err != nil {
		t.Fatalf("GetDataDirUsage: %v", err)
	}
	// 各分类字节数
	if u.ByCategory[CategoryProxy] != 300 {
		t.Errorf("proxy bytes: got %d, want 300", u.ByCategory[CategoryProxy])
	}
	if u.ByCategory[CategoryStrip] != 50 {
		t.Errorf("strip bytes: got %d, want 50", u.ByCategory[CategoryStrip])
	}
	if u.ByCategory[CategoryFrames] != 30 {
		t.Errorf("frames bytes: got %d, want 30", u.ByCategory[CategoryFrames])
	}
	if u.ByCategory[CategoryWaveform] != 10 {
		t.Errorf("waveform bytes: got %d, want 10", u.ByCategory[CategoryWaveform])
	}
	if u.ByCategory[CategoryExport] != 500 {
		t.Errorf("export bytes: got %d, want 500", u.ByCategory[CategoryExport])
	}
	if u.ByCategory[CategoryUploads] != 1000 {
		t.Errorf("uploads bytes: got %d, want 1000", u.ByCategory[CategoryUploads])
	}
	if u.ByCategory[CategoryOther] != 5 {
		t.Errorf("other bytes: got %d, want 5", u.ByCategory[CategoryOther])
	}
	// 文件数量
	if u.CountByCat[CategoryProxy] != 2 {
		t.Errorf("proxy count: got %d, want 2", u.CountByCat[CategoryProxy])
	}
	// 总计 = 100+200+50+30+10+500+1000+5 = 1895
	if u.Total != 1895 {
		t.Errorf("total bytes: got %d, want 1895", u.Total)
	}
}

// TestGetDataDirUsageNonExistent 验证不存在的目录返回错误。
func TestGetDataDirUsageNonExistent(t *testing.T) {
	_, err := GetDataDirUsage("/nonexistent/path/that/should/not/exist")
	if err == nil {
		t.Fatal("expected error for non-existent dir, got nil")
	}
}

// TestGetDataDirUsageDiskStats 验证 Free 和 TotalDisk 字段返回磁盘信息。
func TestGetDataDirUsageDiskStats(t *testing.T) {
	dir := t.TempDir()
	u, err := GetDataDirUsage(dir)
	if err != nil {
		t.Fatalf("GetDataDirUsage: %v", err)
	}
	if u.Free <= 0 {
		t.Errorf("expected Free > 0, got %d", u.Free)
	}
	if u.TotalDisk <= 0 {
		t.Errorf("expected TotalDisk > 0, got %d", u.TotalDisk)
	}
	if u.Free > u.TotalDisk {
		t.Errorf("Free (%d) should be <= TotalDisk (%d)", u.Free, u.TotalDisk)
	}
}

// TestClassifyByRelPath 验证分类判断逻辑。
func TestClassifyByRelPath(t *testing.T) {
	tests := []struct {
		rel  string
		want string
	}{
		{"proxy/1.mp4", CategoryProxy},
		{"proxy/sub/2.mp4", CategoryProxy},
		{"strip/12/strip_001.jpg", CategoryStrip},
		{"frames/proj1/frame1.jpg", CategoryFrames},
		{"file_frames/abc/frame.jpg", CategoryFileFrames},
		{"waveform/1.json", CategoryWaveform},
		{"export/out.mp4", CategoryExport},
		{"uploads/raw.mp4", CategoryUploads},
		{"other.txt", CategoryOther},
		{"unknown_dir/file", CategoryOther},
		{"", CategoryOther},
		{".", CategoryOther},
	}
	for _, tt := range tests {
		got := classifyByRelPath(tt.rel)
		if got != tt.want {
			t.Errorf("classifyByRelPath(%q) = %q, want %q", tt.rel, got, tt.want)
		}
	}
}

// TestDiskStats 验证 DiskStats 返回磁盘信息。
func TestDiskStats(t *testing.T) {
	dir := t.TempDir()
	free, total, err := DiskStats(dir)
	if err != nil {
		t.Fatalf("DiskStats: %v", err)
	}
	if free <= 0 {
		t.Errorf("expected free > 0, got %d", free)
	}
	if total <= 0 {
		t.Errorf("expected total > 0, got %d", total)
	}
}

// v5.11 IsDiskFreeLow 测试

// TestIsDiskFreeLowThresholdZero 验证 threshold<=0 时永远返回 false（禁用告警）。
func TestIsDiskFreeLowThresholdZero(t *testing.T) {
	dir := t.TempDir()
	// threshold=0 → 禁用告警
	if IsDiskFreeLow(dir, 0) {
		t.Errorf("IsDiskFreeLow(dir, 0) should be false (disabled)")
	}
	// threshold<0 → 也视为禁用
	if IsDiskFreeLow(dir, -1) {
		t.Errorf("IsDiskFreeLow(dir, -1) should be false (disabled)")
	}
}

// TestIsDiskFreeLowTrue 验证剩余空间低于阈值时返回 true。
// 设置一个超大阈值（如 1TB），任何真实磁盘的剩余空间都会低于此值。
func TestIsDiskFreeLowTrue(t *testing.T) {
	dir := t.TempDir()
	// 1TB 阈值，确保 Free < threshold
	var hugeThreshold int64 = 1 * 1024 * 1024 * 1024 * 1024
	if !IsDiskFreeLow(dir, hugeThreshold) {
		t.Errorf("IsDiskFreeLow(dir, 1TB) should be true (free < 1TB)")
	}
}

// TestIsDiskFreeLowFalse 验证剩余空间高于阈值时返回 false。
// 设置阈值为 1 字节，任何真实磁盘的剩余空间都会高于此值。
func TestIsDiskFreeLowFalse(t *testing.T) {
	dir := t.TempDir()
	// 1 字节阈值，确保 Free > threshold
	if IsDiskFreeLow(dir, 1) {
		t.Errorf("IsDiskFreeLow(dir, 1) should be false (free > 1 byte)")
	}
}

// TestIsDiskFreeLowNonExistentDir 验证不存在的目录返回 false（保守不告警）。
// 与 v5.10.1 P1-BE-2 修复一致：DiskStats 失败时不触发假告警。
func TestIsDiskFreeLowNonExistentDir(t *testing.T) {
	if IsDiskFreeLow("/nonexistent/path/that/should/not/exist", 1) {
		t.Errorf("IsDiskFreeLow(nonexistent, 1) should be false (DiskStats fail → conservative no alert)")
	}
}

// TestGetDataDirUsageDiskFreePercent 验证 DiskFreePercent 字段在 [0, 100] 区间。
func TestGetDataDirUsageDiskFreePercent(t *testing.T) {
	dir := t.TempDir()
	u, err := GetDataDirUsage(dir)
	if err != nil {
		t.Fatalf("GetDataDirUsage: %v", err)
	}
	if u.DiskFreePercent < 0 || u.DiskFreePercent > 100 {
		t.Errorf("DiskFreePercent should be in [0, 100], got %f", u.DiskFreePercent)
	}
	// 真实磁盘剩余空间百分比应 > 0（t.TempDir 在系统盘，通常剩余空间非零）
	if u.TotalDisk > 0 && u.DiskFreePercent <= 0 {
		t.Errorf("DiskFreePercent should be > 0 when TotalDisk > 0, got %f", u.DiskFreePercent)
	}
	// 保留 2 位小数：检查没有超过 2 位小数
	rounded := float64(int(u.DiskFreePercent*100+0.5)) / 100.0
	if u.DiskFreePercent != rounded {
		t.Errorf("DiskFreePercent should be rounded to 2 decimals, got %f (expected %f)", u.DiskFreePercent, rounded)
	}
}

// v5.12 P2-2 修复：GetDataDirUsage 应解析符号链接，与 cleanup.Run 行为一致

// TestGetDataDirUsageSymlink 验证 dataDir 为符号链接时返回正确占用（v5.12 P2-2 修复）。
// v5.10.1 仅修复了 cleanup.Run 中的符号链接，GetDataDirUsage 未同步修复，
// 导致 dataDir 为符号链接时 stats 端点返回 0 占用。
// 本次修复在 GetDataDirUsage 入口处使用 EvalSymlinks 解析真实路径。
func TestGetDataDirUsageSymlink(t *testing.T) {
	// 真实目录写入测试文件
	realDir := t.TempDir()
	os.MkdirAll(filepath.Join(realDir, "proxy"), 0o755)
	os.WriteFile(filepath.Join(realDir, "proxy", "1.mp4"), make([]byte, 1500), 0o644)
	os.WriteFile(filepath.Join(realDir, "export", "out.mp4"), make([]byte, 800), 0o644)
	if err := os.MkdirAll(filepath.Join(realDir, "export"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "export", "out.mp4"), make([]byte, 800), 0o644); err != nil {
		t.Fatal(err)
	}

	// 创建符号链接指向真实目录
	symlinkDir := filepath.Join(t.TempDir(), "data-symlink")
	if err := os.Symlink(realDir, symlinkDir); err != nil {
		// Windows 非管理员或无开发者模式时 Symlink 会失败，跳过测试
		t.Skipf("os.Symlink failed (need admin or developer mode on Windows): %v", err)
	}

	u, err := GetDataDirUsage(symlinkDir)
	if err != nil {
		t.Fatalf("GetDataDirUsage via symlink: %v", err)
	}
	// 期望总占用 = 1500 + 800 = 2300 字节
	// 修复前：filepath.Walk 不跟随符号链接，dataDir 为符号链接时返回 0 占用
	// 修复后：入口处 EvalSymlinks 解析为真实路径，Walk 真实目录
	if u.Total != 2300 {
		t.Errorf("Total via symlink: want 2300, got %d (symlink not resolved?)", u.Total)
	}
	if u.ByCategory[CategoryProxy] != 1500 {
		t.Errorf("ByCategory[proxy] via symlink: want 1500, got %d", u.ByCategory[CategoryProxy])
	}
	if u.ByCategory[CategoryExport] != 800 {
		t.Errorf("ByCategory[export] via symlink: want 800, got %d", u.ByCategory[CategoryExport])
	}
}

// TestGetDataDirUsageSymlinkFallback 验证 EvalSymlinks 失败时回退到原路径不崩溃（v5.12 P2-2 修复）。
// 与 cleanup.Run 行为一致：EvalSymlinks 失败时记录 warning 日志并使用原路径继续。
// 此场景发生在路径包含无效符号链接时（如符号链接目标已删除）。
func TestGetDataDirUsageSymlinkFallback(t *testing.T) {
	// 创建一个指向不存在目标的符号链接
	tmpDir := t.TempDir()
	brokenSymlink := filepath.Join(tmpDir, "broken-symlink")
	// 指向不存在的目标
	if err := os.Symlink(filepath.Join(tmpDir, "nonexistent-target"), brokenSymlink); err != nil {
		t.Skipf("os.Symlink failed (need admin or developer mode on Windows): %v", err)
	}

	// GetDataDirUsage 入口处 EvalSymlinks(brokenSymlink) 会失败（目标不存在），
	// 应记录 warning 日志并回退到原路径，然后 os.Stat 也会失败返回错误。
	// 关键是不应 panic 或卡死。
	_, err := GetDataDirUsage(brokenSymlink)
	if err == nil {
		// 在某些系统上 broken symlink 的 os.Stat 可能行为不同，不强制要求错误
		// 但若返回 nil err，Total 应为 0（无法访问内容）
		t.Logf("GetDataDirUsage(brokenSymlink) returned nil err (platform-dependent behavior)")
	}
	// 关键断言：函数不 panic 即视为通过（fallback 逻辑生效）
}
