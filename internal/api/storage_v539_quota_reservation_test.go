package api

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"videoeditor/internal/diskstat"
)

func newQuotaReservationTestServer(t *testing.T, quotaBytes int64) *server {
	t.Helper()
	dataDir := t.TempDir()
	return &server{d: Deps{DataDir: dataDir, StorageQuotaBytes: quotaBytes}}
}

func quotaUsageWithFile(t *testing.T, s *server, size int) int64 {
	t.Helper()
	path := filepath.Join(s.d.DataDir, "existing.bin")
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatalf("write existing usage file: %v", err)
	}
	usage, err := diskstat.GetDataDirUsage(s.d.DataDir)
	if err != nil {
		t.Fatalf("read existing usage: %v", err)
	}
	return usage.Total
}

// TestQuotaReservationDisabled 保证默认 storage_quota_gb=0 不改变现有行为。
func TestQuotaReservationDisabled(t *testing.T) {
	s := newQuotaReservationTestServer(t, 0)
	release, err := s.reserveStagingQuota(1024)
	if err != nil {
		t.Fatalf("disabled quota reservation failed: %v", err)
	}
	release()
	release()
	if s.quotaReservedBytes != 0 {
		t.Fatalf("disabled quota reserved bytes = %d, want 0", s.quotaReservedBytes)
	}
}

// TestQuotaReservationCountsAgainstQuota 验证在途 staging 预留会参与下一次配额判断。
func TestQuotaReservationCountsAgainstQuota(t *testing.T) {
	s := newQuotaReservationTestServer(t, 0)
	used := quotaUsageWithFile(t, s, 128)
	s.d.StorageQuotaBytes = used + 32
	release, err := s.reserveStagingQuota(16)
	if err != nil {
		t.Fatalf("first reservation failed: %v", err)
	}
	defer release()
	if exceeded, err := s.checkQuotaExceeded(); err != nil || exceeded {
		t.Fatalf("quota check with available reservation = (%v, %v), want (false, nil)", exceeded, err)
	}
	if _, err := s.reserveStagingQuota(16); !errors.Is(err, errQuotaReservationExceeded) {
		t.Fatalf("second reservation error = %v, want errQuotaReservationExceeded", err)
	}
}

// TestQuotaReservationReleaseIsIdempotent 验证复制成功/失败路径释放预留不会重复扣减。
func TestQuotaReservationReleaseIsIdempotent(t *testing.T) {
	s := newQuotaReservationTestServer(t, 4096)
	release, err := s.reserveStagingQuota(1024)
	if err != nil {
		t.Fatalf("reservation failed: %v", err)
	}
	release()
	release()
	if s.quotaReservedBytes != 0 {
		t.Fatalf("released quota bytes = %d, want 0", s.quotaReservedBytes)
	}
	if _, err := s.reserveStagingQuota(4095); err != nil {
		t.Fatalf("reservation after release failed: %v", err)
	}
}

// TestQuotaReservationBoundaries 锁定 remaining-1 可预留、remaining 不可预留的边界。
func TestQuotaReservationBoundaries(t *testing.T) {
	s := newQuotaReservationTestServer(t, 100)
	release, err := s.reserveStagingQuota(99)
	if err != nil {
		t.Fatalf("remaining-1 reservation failed: %v", err)
	}
	if _, err := s.reserveStagingQuota(1); !errors.Is(err, errQuotaReservationExceeded) {
		t.Fatalf("remaining reservation error = %v, want errQuotaReservationExceeded", err)
	}
	release()
	if s.quotaReservedBytes != 0 {
		t.Fatalf("boundary release left %d bytes", s.quotaReservedBytes)
	}
}

// TestQuotaReservationConcurrentRelease 验证并发预留和重复释放不会把计数减成负数。
func TestQuotaReservationConcurrentRelease(t *testing.T) {
	s := newQuotaReservationTestServer(t, 1<<20)
	const workers = 16
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			release, err := s.reserveStagingQuota(1024)
			if err != nil {
				return
			}
			release()
			release()
		}()
	}
	wg.Wait()
	s.quotaCheckMu.Lock()
	reserved := s.quotaReservedBytes
	s.quotaCheckMu.Unlock()
	if reserved != 0 {
		t.Fatalf("concurrent releases left %d bytes", reserved)
	}
}

// TestSnapshotImportRejectsQuotaBeforeCreatingStaging 验证 staging 入口确实使用预留，
// 配额不足时不会先创建临时目录再失败。
func TestSnapshotImportRejectsQuotaBeforeCreatingStaging(t *testing.T) {
	s := newQuotaReservationTestServer(t, 0)
	sourceDir := t.TempDir()
	sourcePath := filepath.Join(sourceDir, "source.mp4")
	if err := os.WriteFile(sourcePath, []byte("source-content"), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}
	input, err := s.openImportInputAtPath(sourcePath, false)
	if err != nil {
		t.Fatalf("open source input: %v", err)
	}
	defer input.close()
	usage, err := diskstat.GetDataDirUsage(s.d.DataDir)
	if err != nil {
		t.Fatalf("read data usage: %v", err)
	}
	s.d.StorageQuotaBytes = usage.Total + input.size
	if _, _, _, _, err := s.snapshotImportInputFromHandle(input); !errors.Is(err, errQuotaReservationExceeded) {
		t.Fatalf("snapshot quota error = %v, want errQuotaReservationExceeded", err)
	}
	entries, err := os.ReadDir(s.d.DataDir)
	if err != nil {
		t.Fatalf("read data dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".import-") {
			t.Fatalf("quota-rejected snapshot left staging entry %q", entry.Name())
		}
	}
}
