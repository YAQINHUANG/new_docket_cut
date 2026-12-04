//go:build linux

package api

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"videoeditor/internal/store"
)

func TestImportArtifactsPublishAcrossVolumes(t *testing.T) {
	for _, collision := range []bool{false, true} {
		name := "complete-file-and-directory"
		if collision {
			name = "destination-already-exists"
		}
		t.Run(name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			stageVolume, err := os.MkdirTemp("/dev/shm", "ndc-cross-volume-")
			if err != nil {
				t.Skipf("second test volume unavailable: %v", err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(stageVolume) })
			var sourceMount, targetMount unix.Stat_t
			if err := unix.Stat(stageVolume, &sourceMount); err != nil {
				t.Fatal(err)
			}
			if err := unix.Stat(data, &targetMount); err != nil {
				t.Fatal(err)
			}
			if sourceMount.Dev == targetMount.Dev {
				t.Skip("test volumes are on the same filesystem")
			}
			st, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			project, err := st.CreateProject("跨卷导入")
			if err != nil {
				t.Fatal(err)
			}
			input := filepath.Join(data, "input.mp4")
			s1Write(t, input, "original media")
			src, err := st.CreateSource(project.ID, input)
			if err != nil {
				t.Fatal(err)
			}
			s := &server{d: Deps{DataDir: data, Store: st}}
			task := s.newImportTask(src.ID, project.ID, 0, nil)
			defer func() {
				s.cleanupImportTaskArtifacts(task)
				s.finishImportTask(task)
				<-task.done
			}()
			task.artifactRoot = filepath.Join(stageVolume, "import-tasks", strconv.FormatInt(src.ID, 10), filepath.Base(task.artifactRoot))
			task.stage, err = createImportTaskStaging(stageVolume, task.artifactRoot)
			if err != nil {
				t.Fatal(err)
			}
			fixture := s.importTaskSource(src, task)
			if err := task.reserveArtifact(fixture.StripDir, true); err != nil {
				t.Fatal(err)
			}
			for path, contents := range map[string]string{fixture.ProxyPath: "720p", fixture.Proxy480: "480p", fixture.WaveformPath: "[]"} {
				if err := task.reserveArtifact(path, false); err != nil {
					t.Fatal(err)
				}
				s1Write(t, path, contents)
			}
			s1Write(t, filepath.Join(fixture.StripDir, "strip_001.jpg"), "frame")
			waveform := s.importTaskFinalArtifactPath(task, "waveform")
			if collision {
				s1Write(t, waveform, "another artifact")
			}
			meta, err := s.publishImportTaskArtifacts(task, store.SourceMeta{
				Proxy720: fixture.ProxyPath, Proxy480: fixture.Proxy480, StripDir: fixture.StripDir,
				WaveformPath: fixture.WaveformPath, Status: "ready",
			})
			if collision {
				if !errors.Is(err, os.ErrExist) {
					t.Fatalf("cross-volume collision: want existing-destination error, got %v", err)
				}
				s.cleanupImportTaskArtifacts(task)
				assertStagingContents(t, waveform, "another artifact")
				for _, category := range []string{"proxy", "proxy480", "strip"} {
					assertPhysicalCleanup(t, s.importTaskFinalArtifactPath(task, category))
				}
			} else {
				if err != nil {
					t.Fatalf("cross-volume publication: %v", err)
				}
				for _, path := range []string{meta.Proxy720, meta.Proxy480, meta.StripDir, meta.WaveformPath} {
					parent, err := os.OpenRoot(filepath.Dir(path))
					if err != nil {
						t.Fatal(err)
					}
					name := filepath.Base(path)
					info, err := parent.Lstat(name)
					marked := err == nil && hasStagingOwner(parent, name, "import-artifact/"+filepath.Base(filepath.Dir(path)), info)
					parent.Close()
					if !marked {
						t.Errorf("published artifact has no crash-recovery receipt: %s", name)
					}
				}
				if err := st.UpdateSourceMeta(src.ID, meta); err != nil {
					t.Fatal(err)
				}
				s.cleanupImportTaskArtifacts(task)
				assertStagingContents(t, meta.Proxy720, "720p")
				assertStagingContents(t, meta.Proxy480, "480p")
				assertStagingContents(t, filepath.Join(meta.StripDir, "strip_001.jpg"), "frame")
				assertStagingContents(t, meta.WaveformPath, "[]")
			}
			assertPhysicalCleanup(t, task.artifactRoot)
			assertStagingContents(t, input, "original media")
			for _, kind := range []string{"proxy", "strip", "waveform"} {
				leftover, err := filepath.Glob(filepath.Join(data, kind, ".import-publish-*"))
				if err != nil || len(leftover) > 0 {
					t.Errorf("cross-volume staging left behind for %s: %v (%v)", kind, leftover, err)
				}
			}
		})
	}
}

func TestCleanupStaleCrossVolumePublicationStage(t *testing.T) {
	data := canonicalTransferTempDir(t)
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	proxy := filepath.Join(data, "proxy")
	if err := os.Mkdir(proxy, 0o700); err != nil {
		t.Fatal(err)
	}
	parent, err := os.OpenRoot(proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	crashed := filepath.Join(proxy, importPublishStagePrefix+"7-import-1700000000000000000-1.mp4")
	foreign := filepath.Join(proxy, importPublishStagePrefix+"8-import-1700000000000000000-1.mp4")
	stage, err := createOwnedImportStage(parent, crashed, "import-task/proxy")
	if err != nil {
		t.Fatal(err)
	}
	if err := stage.reserveArtifact("proxy.mp4", false); err != nil {
		stage.root.Close()
		t.Fatal(err)
	}
	if err := errors.Join(stage.entries["proxy.mp4"].handle.Close(), stage.root.Close()); err != nil {
		t.Fatal(err)
	}
	s1Write(t, filepath.Join(foreign, "proxy.mp4"), "user file outside the task")
	old := time.Now().Add(-48 * time.Hour)
	for _, path := range []string{crashed, foreign} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	removed := physicalCleanupCount(t, proxy, 1)
	got, err := CleanupStaleImportArtifacts(data, st, 24*time.Hour)
	if err != nil || got.Removed != removed || got.Protected != 2-removed || got.Failed != 0 || got.Pending != 0 {
		t.Fatalf("cross-volume cleanup = %+v (%v), want %d removals", got, err, removed)
	}
	assertStagingContents(t, filepath.Join(foreign, "proxy.mp4"), "user file outside the task")
}
