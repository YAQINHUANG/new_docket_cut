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
