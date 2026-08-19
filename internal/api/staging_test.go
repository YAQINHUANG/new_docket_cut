package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"videoeditor/internal/store"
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

func TestCleanupStaleStagingRemovesOldImportTaskDirectories(t *testing.T) {
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	oldTask := filepath.Join(dataDir, "import-tasks", "7", "old-task")
	newTask := filepath.Join(dataDir, "import-tasks", "7", "new-task")
	for _, path := range []string{oldTask, newTask} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create import task directory %s: %v", path, err)
		}
	}
	if err := os.Chtimes(oldTask, old, old); err != nil {
		t.Fatalf("age import task directory: %v", err)
	}
	result, err := cleanupStaleStagingAt(dataDir, 24*time.Hour, time.Now())
	if err != nil {
		t.Fatalf("cleanup stale import task: %v", err)
	}
	if result.Removed != 1 || result.Failed != 0 {
		t.Fatalf("cleanup result = %+v, want removed=1 failed=0", result)
	}
	if _, err := os.Stat(oldTask); !os.IsNotExist(err) {
		t.Fatalf("old import task still exists, err=%v", err)
	}
	if _, err := os.Stat(newTask); err != nil {
		t.Fatalf("new import task should remain: %v", err)
	}
}

func TestCleanupStaleImportArtifactsKeepsReferencedPaths(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("import cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	referenced := filepath.Join(dataDir, "proxy", "7-import-old.mp4")
	src, err := st.CreateSource(project.ID, "/media/source.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: referenced, Status: "ready"}); err != nil {
		t.Fatalf("reference import artifact: %v", err)
	}
	unreferenced := filepath.Join(dataDir, "proxy", "8-import-old.mp4")
	for _, path := range []string{referenced, unreferenced} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create artifact parent: %v", err)
		}
		if err := os.WriteFile(path, []byte("artifact"), 0o644); err != nil {
			t.Fatalf("write artifact: %v", err)
		}
		old := time.Now().Add(-48 * time.Hour)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatalf("age artifact: %v", err)
		}
	}
	result, err := cleanupStaleImportArtifactsAt(dataDir, st, 24*time.Hour, time.Now())
	if err != nil {
		t.Fatalf("cleanup stale import artifacts: %v", err)
	}
	if result.Removed != 1 || result.Failed != 0 {
		t.Fatalf("cleanup result = %+v, want removed=1 failed=0", result)
	}
	if _, err := os.Stat(unreferenced); !os.IsNotExist(err) {
		t.Fatalf("unreferenced artifact still exists, err=%v", err)
	}
	if _, err := os.Stat(referenced); err != nil {
		t.Fatalf("referenced artifact should remain: %v", err)
	}
}

func TestCleanupStaleImportArtifactsKeepsRelativeReferencedPaths(t *testing.T) {
	dataDir, err := os.MkdirTemp(".", "audit006-data-")
	if err != nil {
		t.Fatalf("create relative data directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dataDir) })
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("relative import cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	referenced := filepath.Join(dataDir, "proxy", "7-import-relative.mp4")
	src, err := st.CreateSource(project.ID, "/media/source.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: referenced, Status: "ready"}); err != nil {
		t.Fatalf("reference relative import artifact: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(referenced), 0o755); err != nil {
		t.Fatalf("create artifact parent: %v", err)
	}
	if err := os.WriteFile(referenced, []byte("artifact"), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(referenced, old, old); err != nil {
		t.Fatalf("age artifact: %v", err)
	}

	result, err := cleanupStaleImportArtifactsAt(dataDir, st, 24*time.Hour, time.Now())
	if err != nil {
		t.Fatalf("cleanup stale relative import artifact: %v", err)
	}
	if result.Removed != 0 || result.Failed != 0 {
		t.Fatalf("cleanup result = %+v, want removed=0 failed=0", result)
	}
	if _, err := os.Stat(referenced); err != nil {
		t.Fatalf("relative referenced artifact should remain: %v", err)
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
