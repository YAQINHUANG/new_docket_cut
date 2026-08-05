package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanupStaleStagingRemovesOnlyOldInternalDirectories(t *testing.T) {
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	maxAge := 24 * time.Hour

	oldImport := filepath.Join(dataDir, ".import-old")
	newImport := filepath.Join(dataDir, ".import-new")
	unrelated := filepath.Join(dataDir, ".import-file")
	for _, path := range []string{oldImport, newImport} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create staging directory %s: %v", path, err)
		}
	}
	if err := os.WriteFile(unrelated, []byte("keep"), 0o644); err != nil {
		t.Fatalf("create unrelated file: %v", err)
	}

	exportRoot := filepath.Join(dataDir, "export-staging")
	oldExport := filepath.Join(exportRoot, "123-old")
	newExport := filepath.Join(exportRoot, "456-new")
	foreignExport := filepath.Join(exportRoot, "not-a-job")
	for _, path := range []string{oldExport, newExport, foreignExport} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create export staging directory %s: %v", path, err)
		}
	}
	for _, path := range []string{oldImport, oldExport} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatalf("age staging directory %s: %v", path, err)
		}
	}

	result, err := cleanupStaleStagingAt(dataDir, maxAge, time.Now())
	if err != nil {
		t.Fatalf("cleanup stale staging: %v", err)
	}
	if result.Removed != 2 || result.Failed != 0 {
		t.Fatalf("cleanup result = %+v, want removed=2 failed=0", result)
	}

	for _, path := range []string{oldImport, oldExport} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("stale staging %s still exists, stat error=%v", path, err)
		}
	}
	for _, path := range []string{newImport, unrelated, exportRoot, newExport, foreignExport} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("non-stale path %s should remain: %v", path, err)
		}
	}
}

func TestCleanupStaleStagingRejectsInvalidRoot(t *testing.T) {
	if _, err := cleanupStaleStagingAt(filepath.Join(t.TempDir(), "missing"), time.Hour, time.Now()); err == nil {
		t.Fatal("missing data directory should return an error")
	}
}

func TestRemoveStagingDirIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".import-test")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("create staging directory: %v", err)
	}
	if err := removeStagingDir("import", path); err != nil {
		t.Fatalf("remove staging directory: %v", err)
	}
	if err := removeStagingDir("import", path); err != nil {
		t.Fatalf("second staging cleanup should be idempotent: %v", err)
	}
}

func TestIsExportStagingNameRequiresDecimalExportID(t *testing.T) {
	valid := []string{"0-job", "123-job"}
	invalid := []string{"+123-job", "-1-job", "123-", "job-123", "123"}
	for _, name := range valid {
		if !isExportStagingName(name) {
			t.Errorf("isExportStagingName(%q) = false, want true", name)
		}
	}
	for _, name := range invalid {
		if isExportStagingName(name) {
			t.Errorf("isExportStagingName(%q) = true, want false", name)
		}
	}
}
