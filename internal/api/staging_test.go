package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"videoeditor/internal/store"
)

func TestCleanupStaleStagingRemovesOnlyOldInternalDirectories(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	old := time.Now().Add(-48 * time.Hour)
	maxAge := 24 * time.Hour

	oldImport := filepath.Join(dataDir, ".import-100")
	newImport := filepath.Join(dataDir, ".import-101")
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
	oldExport := filepath.Join(exportRoot, "123-200")
	newExport := filepath.Join(exportRoot, "456-201")
	foreignExport := filepath.Join(exportRoot, "not-a-job")
	for _, path := range []string{oldExport, newExport, foreignExport} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create export staging directory %s: %v", path, err)
		}
	}
	s1Write(t, filepath.Join(oldImport, "source-31.mp4"), "snapshot")
	s1Write(t, filepath.Join(oldExport, "source-21.mov"), "snapshot")
	recordStagingOwner(oldImport, "import", filepath.Base(oldImport))
	recordStagingOwner(newImport, "import", filepath.Base(newImport))
	recordStagingOwner(oldExport, "export", filepath.Base(oldExport))
	recordStagingOwner(newExport, "export", filepath.Base(newExport))
	unmarked := filepath.Join(dataDir, ".import-102")
	unknownMember := filepath.Join(dataDir, ".import-103", "manual.txt")
	malformed := filepath.Join(exportRoot, "123-old")
	s1Write(t, filepath.Join(unmarked, "source-20.mp4"), "keep")
	s1Write(t, unknownMember, "keep")
	s1Write(t, filepath.Join(malformed, "source-21.mp4"), "keep")
	recordStagingOwner(filepath.Dir(unknownMember), "import", ".import-103")
	recordStagingOwner(malformed, "export", filepath.Base(malformed))
	for _, path := range []string{oldImport, oldExport, unmarked, filepath.Dir(unknownMember), malformed} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatalf("age staging directory %s: %v", path, err)
		}
	}

	result, err := cleanupStaleStagingAt(dataDir, maxAge, time.Now())
	if err != nil {
		t.Fatalf("cleanup stale staging: %v", err)
	}
	expectedRemoved := physicalCleanupCount(t, dataDir, 2)
	if result.Removed != expectedRemoved || result.Failed != 0 {
		t.Fatalf("cleanup result = %+v, want removed=%d failed=0", result, expectedRemoved)
	}

	for _, path := range []string{oldImport, oldExport} {
		assertPhysicalCleanup(t, path)
	}
	for _, path := range []string{newImport, unrelated, exportRoot, newExport, foreignExport, unmarked, unknownMember, malformed} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("non-stale path %s should remain: %v", path, err)
		}
	}
}

func TestCleanupStaleStagingRemovesOldImportTaskDirectories(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	old := time.Now().Add(-48 * time.Hour)
	oldTask := filepath.Join(dataDir, "import-tasks", "7", "1700000000000000000-1")
	newTask := filepath.Join(dataDir, "import-tasks", "7", "1700000000000000001-2")
	for _, path := range []string{oldTask, newTask} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create import task directory %s: %v", path, err)
		}
	}
	s1Write(t, filepath.Join(oldTask, "strip", "strip_001.jpg"), "frame")
	s1Write(t, filepath.Join(oldTask, "proxy480.mp4"), "proxy")
	for _, name := range []string{"strip", "proxy480.mp4"} {
		recordStagingOwner(filepath.Join(oldTask, name), "import-member/"+filepath.Base(oldTask), name)
	}
	recordStagingOwner(oldTask, "import-task/7", filepath.Base(oldTask))
	recordStagingOwner(newTask, "import-task/7", filepath.Base(newTask))
	unknown := filepath.Join(dataDir, "import-tasks", "7", "manual")
	foreignSource := filepath.Join(dataDir, "import-tasks", "07", filepath.Base(oldTask))
	for _, path := range []string{unknown, foreignSource} {
		s1Write(t, filepath.Join(path, "proxy.mp4"), "keep")
		recordStagingOwner(path, "import-task/"+filepath.Base(filepath.Dir(path)), filepath.Base(path))
	}
	for _, path := range []string{oldTask, unknown, foreignSource} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{unknown, foreignSource} {
		t.Cleanup(func() {
			if got, err := os.ReadFile(filepath.Join(path, "proxy.mp4")); err != nil || string(got) != "keep" {
				t.Errorf("unconfirmed task changed: %q, %v", got, err)
			}
		})
	}
	result, err := cleanupStaleStagingAt(dataDir, 24*time.Hour, time.Now())
	if err != nil {
		t.Fatalf("cleanup stale import task: %v", err)
	}
	expectedRemoved := physicalCleanupCount(t, dataDir, 1)
	if result.Removed != expectedRemoved || result.Failed != 0 {
		t.Fatalf("cleanup result = %+v, want removed=%d failed=0", result, expectedRemoved)
	}
	assertPhysicalCleanup(t, oldTask)
	if _, err := os.Stat(newTask); err != nil {
		t.Fatalf("new import task should remain: %v", err)
	}
}

func TestCleanupStaleImportArtifactsKeepsReferencedPaths(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("import cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	referenced := filepath.Join(dataDir, "proxy", "7-import-1700000000000000000-1.mp4")
	src, err := st.CreateSource(project.ID, "/media/source.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: referenced, Status: "ready"}); err != nil {
		t.Fatalf("reference import artifact: %v", err)
	}
	unreferenced := filepath.Join(dataDir, "proxy", "8-import-1700000000000000000-2_480.mp4")
	unmarked := filepath.Join(dataDir, "proxy", "9-import-1700000000000000000-3.mp4")
	malformed := filepath.Join(dataDir, "proxy", "8-import-unknown.mp4")
	for _, path := range []string{referenced, unreferenced, unmarked, malformed} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create artifact parent: %v", err)
		}
		if err := os.WriteFile(path, []byte("artifact"), 0o644); err != nil {
			t.Fatalf("write artifact: %v", err)
		}
		if path != unmarked {
			recordStagingOwner(path, "import-artifact/proxy", filepath.Base(path))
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
	expectedRemoved := physicalCleanupCount(t, dataDir, 1)
	if result.Removed != expectedRemoved || result.Failed != 0 {
		t.Fatalf("cleanup result = %+v, want removed=%d failed=0", result, expectedRemoved)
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
	referenced := filepath.Join(dataDir, "proxy", "7-import-1700000000000000000-1.mp4")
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
	recordStagingOwner(referenced, "import-artifact/proxy", filepath.Base(referenced))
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

func TestOwnedStagingCleanupIsIdempotent(t *testing.T) {
	data := canonicalTransferTempDir(t)
	path := filepath.Join(data, ".import-123")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	stage, err := openOwnedStagingDir(path, "import")
	if err != nil {
		t.Fatal(err)
	}
	stage.cleanup(data, false)
	stage.cleanup(data, false)
	assertPhysicalCleanup(t, path)
}

func TestIsExportStagingNameRequiresDecimalExportID(t *testing.T) {
	valid := []string{"123-0", "123-4294967295"}
	invalid := []string{"0-1", "123-old", "123-4294967296", "0123-123", "123-001", "+123-1", "-1-1", "123-", "job-123", "123"}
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

func physicalCleanupCount(t *testing.T, dir string, count int) int {
	t.Helper()
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if cleanupParentCapability(root) != nil {
		return 0
	}
	return count
}

func assertPhysicalCleanup(t *testing.T, path string) {
	t.Helper()
	_, err := os.Stat(path)
	if physicalCleanupCount(t, filepath.Dir(path), 1) == 1 && !os.IsNotExist(err) {
		t.Fatalf("已确认的对象应被清理: %s: %v", filepath.Base(path), err)
	}
	if physicalCleanupCount(t, filepath.Dir(path), 1) == 0 && err != nil {
		t.Fatalf("当前卷应保留对象: %s: %v", filepath.Base(path), err)
	}
}
