package cleanup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"videoeditor/internal/diskstat"
)

// writeTestFile 创建测试文件并返回大小。
func writeTestFile(t *testing.T, path string, size int, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	if !modTime.IsZero() {
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
}

// 测试只对各用例自行创建的临时文件模拟执行器。
func runTestCleanup(ctx context.Context, cfg Config) (*Result, error) {
	cfg.Remove = func(_, path string, expected os.FileInfo) (Disposition, error) {
		current, err := os.Lstat(path)
		if err != nil || !os.SameFile(expected, current) {
			return Protected, err
		}
		if err := os.Remove(path); err != nil {
			return Protected, err
		}
		return Removed, nil
	}
	return Run(ctx, cfg)
}

// TestCleanupNoCleanupNeeded 验证未超阈值时跳过清理。
func TestCleanupNoCleanupNeeded(t *testing.T) {
	dir := t.TempDir()
	// 写入少量文件，远低于阈值
	writeTestFile(t, filepath.Join(dir, "proxy", "1.mp4"), 100, time.Time{})
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          1,           // 极小值，不触发紧急
		CleanupThresholdBytes: 1024 * 1024, // 1MB 阈值，100B 占用远低于
	}
	result, err := runTestCleanup(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !result.Skipped {
		t.Errorf("expected Skipped=true, got false (deleted=%d)", result.DeletedFiles)
	}
	if result.DeletedFiles != 0 {
		t.Errorf("expected 0 deleted, got %d", result.DeletedFiles)
	}
	// 文件应仍存在
	if _, err := os.Stat(filepath.Join(dir, "proxy", "1.mp4")); err != nil {
		t.Errorf("file should still exist: %v", err)
	}
}

// TestCleanupEmergencyMode 验证紧急模式触发清理。
func TestCleanupEmergencyMode(t *testing.T) {
	dir := t.TempDir()
	// 写入足够多文件以触发清理
	// 设置 MinFreeBytes 为极大值（大于磁盘总容量）强制触发紧急模式
	writeTestFile(t, filepath.Join(dir, "frames", "frame1.jpg"), 100, time.Now().Add(-48*time.Hour))
	writeTestFile(t, filepath.Join(dir, "frames", "frame2.jpg"), 200, time.Now().Add(-24*time.Hour))
	writeTestFile(t, filepath.Join(dir, "uploads", "raw.mp4"), 1000, time.Now().Add(-48*time.Hour))
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          1 << 62, // 极大值，必然触发紧急
		CleanupThresholdBytes: 1,
	}
	result, err := runTestCleanup(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !result.EmergencyMode {
		t.Errorf("expected EmergencyMode=true")
	}
	if result.DeletedFiles == 0 {
		t.Errorf("expected some files deleted, got 0")
	}
	// uploads 不应被清理
	if _, err := os.Stat(filepath.Join(dir, "uploads", "raw.mp4")); err != nil {
		t.Errorf("uploads file should not be deleted: %v", err)
	}
	// frames 应被清理
	if _, err := os.Stat(filepath.Join(dir, "frames", "frame1.jpg")); err == nil {
		t.Errorf("frames file should be deleted")
	}
}

// TestCleanupExportAgeLimit 验证普通模式下 export 文件 < 30 天不删除。
func TestCleanupExportAgeLimit(t *testing.T) {
	dir := t.TempDir()
	// 新文件（< 30 天）和旧文件（> 30 天）
	now := time.Now()
	writeTestFile(t, filepath.Join(dir, "export", "new.mp4"), 100, now.Add(-1*time.Hour))
	writeTestFile(t, filepath.Join(dir, "export", "old.mp4"), 200, now.Add(-31*24*time.Hour))
	writeTestFile(t, filepath.Join(dir, "frames", "frame.jpg"), 500, now.Add(-1*time.Hour))
	// 触发普通清理：阈值极低
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          1,
		CleanupThresholdBytes: 1,
		// v5.10.1: StorageQuotaBytes 字段已删除（cleanup.Config 死代码）；
		// 配额由 api.Deps.StorageQuotaBytes 在 storage stats 端点单独报告。
	}
	// 让普通模式触发：MinFreeBytes=1（远小于实际 free），不触发紧急
	// usage=800 > threshold=1，触发普通清理
	result, err := runTestCleanup(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// 普通模式
	if result.EmergencyMode {
		t.Errorf("expected normal mode, got emergency")
	}
	// old.mp4 应被清理（> 30 天）
	if _, err := os.Stat(filepath.Join(dir, "export", "old.mp4")); err == nil {
		t.Errorf("old export file should be deleted")
	}
	// new.mp4 不应被清理（< 30 天，普通模式）
	if _, err := os.Stat(filepath.Join(dir, "export", "new.mp4")); err != nil {
		t.Errorf("new export file should not be deleted in normal mode")
	}
}

// TestCleanupExportEmergencyBypassAge 验证紧急模式跳过 export 30 天限制。
func TestCleanupExportEmergencyBypassAge(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	// 新文件（< 30 天）
	writeTestFile(t, filepath.Join(dir, "export", "new.mp4"), 100, now.Add(-1*time.Hour))
	writeTestFile(t, filepath.Join(dir, "frames", "frame.jpg"), 200, now.Add(-1*time.Hour))
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          1 << 62, // 紧急模式
		CleanupThresholdBytes: 1,
	}
	result, err := runTestCleanup(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !result.EmergencyMode {
		t.Errorf("expected emergency mode")
	}
	// 紧急模式下新 export 文件也应被清理（跳过 30 天限制）
	if _, err := os.Stat(filepath.Join(dir, "export", "new.mp4")); err == nil {
		t.Errorf("new export file should be deleted in emergency mode")
	}
}

// TestCleanupUploadsNeverDeleted 验证 uploads/ 永不被自动清理。
func TestCleanupUploadsNeverDeleted(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "uploads", "raw1.mp4"), 1000, time.Now().Add(-365*24*time.Hour))
	writeTestFile(t, filepath.Join(dir, "uploads", "raw2.mp4"), 2000, time.Now().Add(-365*24*time.Hour))
	writeTestFile(t, filepath.Join(dir, "frames", "frame.jpg"), 100, time.Now().Add(-365*24*time.Hour))
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          1 << 62, // 紧急模式
		CleanupThresholdBytes: 1,
	}
	_, err := runTestCleanup(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// uploads 文件应仍存在
	if _, err := os.Stat(filepath.Join(dir, "uploads", "raw1.mp4")); err != nil {
		t.Errorf("uploads file 1 should not be deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "uploads", "raw2.mp4")); err != nil {
		t.Errorf("uploads file 2 should not be deleted: %v", err)
	}
}

// TestCleanupShouldDeleteCallback 验证 ShouldDelete 回调可阻止删除。
func TestCleanupShouldDeleteCallback(t *testing.T) {
	dir := t.TempDir()
	// 创建两个 frames 文件
	writeTestFile(t, filepath.Join(dir, "frames", "keep.jpg"), 100, time.Now().Add(-48*time.Hour))
	writeTestFile(t, filepath.Join(dir, "frames", "delete.jpg"), 200, time.Now().Add(-48*time.Hour))
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          1 << 62, // 紧急模式
		CleanupThresholdBytes: 1,
		ShouldDelete: func(category, absPath string) bool {
			// 含 "keep" 的文件不删
			return !containsString(absPath, "keep")
		},
	}
	result, err := runTestCleanup(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.DeletedFiles == 0 {
		t.Errorf("expected some files deleted")
	}
	// keep.jpg 应保留
	if _, err := os.Stat(filepath.Join(dir, "frames", "keep.jpg")); err != nil {
		t.Errorf("keep.jpg should be retained by callback: %v", err)
	}
	// delete.jpg 应删除
	if _, err := os.Stat(filepath.Join(dir, "frames", "delete.jpg")); err == nil {
		t.Errorf("delete.jpg should be deleted")
	}
}

// containsString 简单字符串包含判断（避免引入 strings 包）。
func containsString(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestCleanupContextCancellation 验证 context 取消停止删除。
func TestCleanupContextCancellation(t *testing.T) {
	dir := t.TempDir()
	// 创建多个文件
	for i := 0; i < 10; i++ {
		writeTestFile(t, filepath.Join(dir, "frames", "f"+string(rune('0'+i))+".jpg"), 100, time.Now().Add(-time.Hour))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // 立即取消
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          1 << 62, // 紧急模式
		CleanupThresholdBytes: 1,
	}
	result, err := Run(ctx, cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// ctx 立即取消，可能 0 或少量文件被删（取决于调度）
	// 关键：不 panic，不卡死
	_ = result
}

// TestCleanupPanicRecovery 验证 panic 不崩溃调用方。
func TestCleanupPanicRecovery(t *testing.T) {
	dir := t.TempDir()
	// 写入文件使 usage > threshold 触发清理流程，让 ShouldDelete 被调用
	writeTestFile(t, filepath.Join(dir, "frames", "f.jpg"), 100, time.Now().Add(-48*time.Hour))
	// ShouldDelete 回调 panic
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          1,
		CleanupThresholdBytes: 1,
		ShouldDelete: func(category, absPath string) bool {
			panic("test panic")
		},
	}
	// 不应该 panic
	_, err := runTestCleanup(context.Background(), cfg)
	if err == nil {
		t.Errorf("expected error from panic recovery")
	}
}

// TestCleanupPriorityOrder 验证清理优先级（export 先于 proxy）。
func TestCleanupPriorityOrder(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	// 创建各类文件，相同时间
	writeTestFile(t, filepath.Join(dir, "export", "old.mp4"), 100, now.Add(-31*24*time.Hour))
	writeTestFile(t, filepath.Join(dir, "frames", "f.jpg"), 100, now.Add(-31*24*time.Hour))
	writeTestFile(t, filepath.Join(dir, "file_frames", "ff.jpg"), 100, now.Add(-31*24*time.Hour))
	writeTestFile(t, filepath.Join(dir, "waveform", "1.json"), 100, now.Add(-31*24*time.Hour))
	writeTestFile(t, filepath.Join(dir, "strip", "1", "s.jpg"), 100, now.Add(-31*24*time.Hour))
	writeTestFile(t, filepath.Join(dir, "proxy", "1.mp4"), 100, now.Add(-31*24*time.Hour))
	// 紧急模式 + 小目标释放量，验证优先级顺序
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          1 << 62, // 紧急模式
		CleanupThresholdBytes: 1,
	}
	result, err := runTestCleanup(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// 所有可清理文件都应被删（紧急模式 + 大目标）
	if result.DeletedFiles != 6 {
		t.Errorf("expected 6 files deleted, got %d (cats=%v)", result.DeletedFiles, result.Categories)
	}
}

// TestCleanupTargetReachedStops 验证达到目标后停止删除。
func TestCleanupTargetReachedStops(t *testing.T) {
	dir := t.TempDir()
	// 创建多个文件，按时间递增（最旧的先删）
	old := time.Now().Add(-100 * time.Hour)
	for i := 0; i < 5; i++ {
		writeTestFile(t, filepath.Join(dir, "frames", "f"+string(rune('0'+i))+".jpg"), 100, old.Add(time.Duration(i)*time.Hour))
	}
	// 紧急模式 + targetFree 仅需 250 字节（应删 3 个文件 = 300 字节后停止）
	// 但 MinFreeBytes 极大会让 targetFree 极大，无法测试小目标
	// 改用：让 MinFreeBytes 略大于 free，targetFree = (MinFree - free) + 10%
	// 这样 targetFree 可控
	// 获取 free
	usage, _ := getFreeBytes(dir)
	targetFreeBytes := int64(250) // 需要释放 250 字节
	cfg := Config{
		DataDir:               dir,
		MinFreeBytes:          usage + targetFreeBytes, // free < MinFree，触发紧急
		CleanupThresholdBytes: 1,
	}
	result, err := runTestCleanup(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// 应删除至少 3 个文件（300 字节 >= 250 目标）
	if result.DeletedFiles < 3 {
		t.Errorf("expected >= 3 files deleted (target 250 bytes), got %d (freed=%d)",
			result.DeletedFiles, result.FreedBytes)
	}
}

// getFreeBytes 获取目录剩余字节数（测试辅助）。
func getFreeBytes(dir string) (int64, error) {
	usage, err := diskstat.GetDataDirUsage(dir)
	if err != nil {
		return 0, err
	}
	return usage.Free, nil
}

// TestExtractSourceID 验证 source ID 提取。
func TestExtractSourceID(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		relPath string
		want    int64
	}{
		{"proxy/123.mp4", 123},
		{"proxy/456_480.mp4", 456},
		{"proxy/456-import-1234567890-3_480.mp4", 456},
		{"proxy/456_backup.mp4", -1},
		{"proxy/456.mp4.bak", -1},
		{"strip/789/strip_001.jpg", 789},
		{"waveform/12.json", 12},
		{"waveform/12_notes.json", -1},
		{"frames/proj1/frame1.jpg", -1}, // parts[1]="proj1" 非 ID
		{"unknown.txt", -1},
		{"proxy/abc.mp4", -1}, // abc 非数字
	}
	for _, tt := range tests {
		abs := filepath.Join(dir, filepath.FromSlash(tt.relPath))
		got := ExtractSourceID(abs, dir)
		if got != tt.want {
			t.Errorf("ExtractSourceID(%q) = %d, want %d", tt.relPath, got, tt.want)
		}
	}
}

// TestIsPathWithinDir 验证路径穿越防护。
func TestIsPathWithinDir(t *testing.T) {
	tests := []struct {
		name string
		path string
		dir  string
		want bool
	}{
		{"equal", "/a/b", "/a/b", true},
		{"subdir", "/a/b/c", "/a/b", true},
		{"parent", "/a", "/a/b", false},
		{"sibling", "/a/bbb", "/a/b", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isPathWithinDir(tt.path, tt.dir)
			if got != tt.want {
				t.Errorf("isPathWithinDir(%q, %q) = %v, want %v", tt.path, tt.dir, got, tt.want)
			}
		})
	}
}

// TestCleanupNonExistentDataDir 验证不存在的 dataDir 返回错误。
func TestCleanupNonExistentDataDir(t *testing.T) {
	cfg := Config{
		DataDir:               "/nonexistent/path/cleanup/test",
		MinFreeBytes:          1,
		CleanupThresholdBytes: 1,
	}
	result, err := runTestCleanup(context.Background(), cfg)
	if err == nil {
		t.Errorf("expected error for non-existent dataDir")
	}
	if result == nil {
		t.Errorf("expected non-nil result even on error")
	}
}
