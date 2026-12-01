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
	for _, scenario := range []struct {
		name        string
		denyRemoval bool
	}{
		{name: "actual-volume-capability"},
		{name: "denied-volume-capability", denyRemoval: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dataDir := canonicalTransferTempDir(t)
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			project, err := st.CreateProject("import cleanup")
			if err != nil {
				t.Fatal(err)
			}

			proxy := filepath.Join(dataDir, "proxy")
			const kind = "import-artifact/proxy"
			referenced := filepath.Join(proxy, "7-import-1700000000000000000-1.mp4")
			candidate := filepath.Join(proxy, "8-import-1700000000000000000-2_480.mp4")
			unmarked := filepath.Join(proxy, "9-import-1700000000000000000-3.mp4")
			malformed := filepath.Join(proxy, "8-import-unknown.mp4")
			unrelated := filepath.Join(dataDir, "uploads", "unrelated.mp4")
			alwaysRetained := map[string]string{
				referenced: "referenced proxy",
				unmarked:   "unmarked proxy",
				malformed:  "malformed proxy",
				unrelated:  "unrelated file",
			}
			const candidateBytes = "unreferenced proxy"
			s1Write(t, candidate, candidateBytes)
			for path, content := range alwaysRetained {
				s1Write(t, path, content)
			}
			for _, path := range []string{candidate, referenced, malformed} {
				recordStagingOwner(path, kind, filepath.Base(path))
			}
			now := time.Now()
			old := now.Add(-48 * time.Hour)
			for _, path := range []string{referenced, candidate, unmarked, malformed, unrelated} {
				if err := os.Chtimes(path, old, old); err != nil {
					t.Fatal(err)
				}
			}
			src, err := st.CreateSource(project.ID, "/media/source.mp4")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: referenced, Status: "ready"}); err != nil {
				t.Fatal(err)
			}

			if scenario.denyRemoval && confirmedCleanupSupported {
				// 在独立临时目录模拟无法确认的父目录权限。
				if err := os.Chmod(proxy, 0o777); err != nil {
					t.Fatal(err)
				}
			}
			expectedRemoved := physicalCleanupCount(t, proxy, 1)
			if scenario.denyRemoval && expectedRemoved != 0 {
				t.Fatal("受控父目录应被判定为不可安全清理")
			}

			result, err := cleanupStaleImportArtifactsAt(dataDir, st, 24*time.Hour, now)
			if err != nil {
				t.Fatal(err)
			}
			expectedProtected := 3 - expectedRemoved
			if result.Removed != expectedRemoved || result.Protected != expectedProtected || result.Pending != 0 || result.Failed != 0 {
				t.Fatalf("清理结果 %+v，预期删除 %d 个对象，保护 %d 个，无失败及待恢复项", result, expectedRemoved, expectedProtected)
			}
			t.Logf("由卷能力决定的删除数为 %d", result.Removed)
			if expectedRemoved == 1 {
				if _, err := os.Lstat(candidate); !os.IsNotExist(err) {
					t.Fatalf("已删除的候选应不存在: %v", err)
				}
			} else {
				assertStagingContents(t, candidate, candidateBytes)
			}
			for path, content := range alwaysRetained {
				assertStagingContents(t, path, content)
			}
		})
	}
}

func assertStagingContents(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s 应保留原始字节: %q, %v", filepath.Base(path), got, err)
	}
}

func TestCleanupStaleImportArtifactsKeepsRelativeReferencedPaths(t *testing.T) {
	dataDir, err := os.MkdirTemp(".", "audit006-data-")
	if err != nil {
		t.Fatalf("create relative data directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dataDir) })
	dbPath := filepath.Join(t.TempDir(), "app.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("relative import cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	referenced := filepath.Join(dataDir, "proxy", "7-import-1700000000000000000-1.mp4")
	strip := filepath.Join(dataDir, "strip", "7-import-1700000000000000000-1")
	waveform := filepath.Join(dataDir, "waveform", "7-import-1700000000000000000-1.json")
	src, err := st.CreateSource(project.ID, "/media/source.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: referenced, StripDir: strip, WaveformPath: waveform, Status: "ready"}); err != nil {
		t.Fatalf("reference relative import artifact: %v", err)
	}
	frame := filepath.Join(strip, "strip_001.jpg")
	s1Write(t, referenced, "artifact")
	s1Write(t, frame, "frame")
	s1Write(t, waveform, "[]")
	old := time.Now().Add(-48 * time.Hour)
	for kind, path := range map[string]string{"proxy": referenced, "strip": strip, "waveform": waveform} {
		recordStagingOwner(path, "import-artifact/"+kind, filepath.Base(path))
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatalf("age artifact: %v", err)
		}
	}

	result, err := cleanupStaleImportArtifactsAt(dataDir, st, 24*time.Hour, time.Now())
	if err != nil {
		t.Fatalf("cleanup stale relative import artifact: %v", err)
	}
	if result.Removed != 0 || result.Failed != 0 {
		t.Fatalf("cleanup result = %+v, want removed=0 failed=0", result)
	}
	assertStagingContents(t, referenced, "artifact")
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	result, err = CleanupStaleImportArtifacts(abs, st, 24*time.Hour)
	if err != nil || result.Protected != 3 || result.Removed != 0 || result.Failed != 0 || result.Pending != 0 {
		t.Fatalf("restart with absolute data directory: cleanup = %+v, err = %v", result, err)
	}
	assertStagingContents(t, referenced, "artifact")
	assertStagingContents(t, frame, "frame")
	assertStagingContents(t, waveform, "[]")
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
