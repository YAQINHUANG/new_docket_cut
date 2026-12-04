package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"videoeditor/internal/cleanup"
	"videoeditor/internal/diskstat"
	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func readOnlyMediaAlias(t *testing.T, dir string) string {
	t.Helper()
	alias := t.TempDir()
	if err := unix.Mount(dir, alias, "", unix.MS_BIND, ""); err == unix.EPERM {
		t.Skip("bind mount requires CAP_SYS_ADMIN")
	} else if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := unix.Unmount(alias, 0); err != nil {
			t.Error(err)
		}
	})
	if err := unix.Mount("", alias, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY, ""); err != nil {
		t.Fatal(err)
	}
	return alias
}

func TestExportDeletionAndHistoryRecheckFileReferences(t *testing.T) {
	for _, change := range []string{"replacement", "removed", "hard_link", "bind_mount", "mount_unavailable"} {
		t.Run(change, func(t *testing.T) {
			s, st, data, _, request := s1Fixture(t)
			editor, err := st.CreateProject("成片")
			if err != nil {
				t.Fatal(err)
			}
			other, err := st.CreateProject("使用同一文件的项目")
			if err != nil {
				t.Fatal(err)
			}
			const name = "registered.mp4"
			file := "/files/export/" + name
			path := filepath.Join(data, "export", name)
			s1Write(t, path, "registered export")
			row, err := st.CreateExport(editor.ID, file, "{}", "done")
			if err != nil {
				t.Fatal(err)
			}
			markExportFixtureVerified(t, st, data, row)
			s.removeExportForDeletion = func(*os.Root, string, os.FileInfo) error { return unix.EROFS }
			deletePath := fmt.Sprintf("DELETE /api/exports/%d", row.ID)
			payload := fmt.Sprintf(`{"confirm":true,"file":%q}`, file)
			type deletionReply struct{ Results []store.ExportDeletion }
			type historyReply struct{ Deletions []store.ExportDeletion }
			listPath := fmt.Sprintf("GET /api/projects/%d/exports", editor.ID)
			first := requireCleanupJSON[deletionReply](t, request, deletePath, payload)
			fresh := requireCleanupJSON[historyReply](t, request, listPath, "")
			if len(first.Results) != 1 || first.Results[0].Reason != "manual_cleanup_storage" ||
				len(fresh.Deletions) != 1 || fresh.Deletions[0].RelativePath != "export/"+name {
				t.Fatalf("unchanged output must still offer its manual location: %+v, %+v", first, fresh)
			}

			want, contents := "shared_reference", "registered export"
			preserved := path
			switch change {
			case "replacement":
				want, contents = "file_changed", "another video"
				s1Write(t, path, contents)
			case "removed":
				want, preserved = exportFileAbsent, path+".moved"
				if err := os.Rename(path, preserved); err != nil {
					t.Fatal(err)
				}
			case "hard_link", "bind_mount", "mount_unavailable":
				var alias string
				switch change {
				case "hard_link":
					alias = filepath.Join(t.TempDir(), "material.mp4")
					if err := os.Link(path, alias); err != nil {
						t.Fatal(err)
					}
				case "bind_mount":
					alias = filepath.Join(readOnlyMediaAlias(t, filepath.Dir(path)), name)
				case "mount_unavailable":
					alias = disconnectMediaAlias(t, path)
					want = "references_unavailable"
				}
				src, err := st.CreateSource(other.ID, alias)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := st.AppendClipWithFPS(other.ID, src.ID, 0, 30, 30); err != nil {
					t.Fatal(err)
				}
				if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Fps: 30, FrameCount: 30, DurationSec: 1}); err != nil {
					t.Fatal(err)
				}
			}
			fresh = requireCleanupJSON[historyReply](t, request, listPath, "")
			if len(fresh.Deletions) != 1 || fresh.Deletions[0].Reason != want || fresh.Deletions[0].RelativePath != "" {
				t.Errorf("history must retract the manual deletion instruction: %+v", fresh)
			}
			if change == "removed" && len(fresh.Deletions) == 1 && fresh.Deletions[0].Outcome != "missing" {
				t.Errorf("a moved export should be shown as missing: %+v", fresh)
			}
			s.removeExportForDeletion = nil
			repeated := requireCleanupJSON[deletionReply](t, request, deletePath, payload)
			if len(repeated.Results) != 1 || repeated.Results[0].Reason != want || repeated.Results[0].RelativePath != "" {
				t.Errorf("deletion must protect the replaced or shared file: %+v", repeated)
			}
			checkFixtureBytes(t, preserved, contents)
		})
	}
}

// Model a mount point that is present but no longer exposes the previously
// visible file. The target stays on the same filesystem and has one name.
func disconnectMediaAlias(t *testing.T, path string) string {
	t.Helper()
	alias, disconnect := attachMediaAlias(t, path)
	disconnect()
	return alias
}

func attachMediaAlias(t *testing.T, path string) (string, func()) {
	t.Helper()
	mountPoint := t.TempDir()
	if err := unix.Mount(filepath.Dir(path), mountPoint, "", unix.MS_BIND, ""); err == nil {
		alias := filepath.Join(mountPoint, filepath.Base(path))
		if !store.SourcePathsOverlap(alias, path) {
			t.Fatal("original was not accessible during the bind mount")
		}
		mounted := true
		unmount := func() {
			if mounted {
				if err := unix.Unmount(mountPoint, 0); err != nil {
					t.Error(err)
				}
				mounted = false
			}
		}
		t.Cleanup(unmount)
		return alias, unmount
	} else if err != unix.EPERM {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "media")
	if err := os.Symlink(filepath.Dir(path), dir); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, filepath.Base(path))
	if !store.SourcePathsOverlap(alias, path) {
		t.Fatal("original must resolve through the connected alias")
	}
	return alias, func() {
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCacheCleanupKeepsAnOfflineOriginalEditedAfterImport(t *testing.T) {
	s, st, data, _, _ := s1Fixture(t)
	if physicalCleanupCount(t, data, 1) == 0 {
		t.Skip("requires confirmed file removal")
	}
	path := filepath.Join(data, "proxy", "777.mp4")
	s1Write(t, path, "original cache bytes")
	alias, disconnect := attachMediaAlias(t, path)
	project, err := st.CreateProject("使用代理作为原片")
	if err != nil {
		t.Fatal(err)
	}
	s.d.MediaRoots = []string{data, filepath.Dir(alias)}
	input, err := s.openImportInput(alias)
	if err != nil {
		t.Fatal(err)
	}
	defer input.close()
	quick, err := media.QuickHashFile(input.file)
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSourceWithImportLocation(project.ID, alias, quick, input.originalLocation)
	if err != nil {
		t.Fatal(err)
	}
	content, err := media.ContentHashFile(input.file)
	if err != nil {
		t.Fatal(err)
	}
	current, err := os.Stat(alias)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{ContentHash: content, FileSize: current.Size(), Status: "ready", DurationSec: 1, FrameCount: 30, Fps: 30}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
		t.Fatal(err)
	}
	if err := input.close(); err != nil {
		t.Fatal(err)
	}
	s1Write(t, path, "edited audio bytes preserved in the same file")
	disconnect()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if disposition, err := s.removeCleanupFile(diskstat.CategoryProxy, path, info); disposition != cleanup.Protected || err != nil {
		t.Errorf("cache cleanup must preserve a revised offline original: %v (%v)", disposition, err)
	}
	checkFixtureBytes(t, path, "edited audio bytes preserved in the same file")
}

func TestExportDeletionKeepsOriginalWhenAnotherVolumeLooksIdentical(t *testing.T) {
	for _, variant := range []string{"full", "quick", "no digest"} {
		t.Run(variant, func(t *testing.T) {
			_, st, data, _, request := s1Fixture(t)
			if physicalCleanupCount(t, data, 1) == 0 {
				t.Skip("requires confirmed file removal")
			}
			author, err := st.CreateProject("成片")
			if err != nil {
				t.Fatal(err)
			}
			p, err := st.CreateProject("成片用作原片")
			if err != nil {
				t.Fatal(err)
			}
			const file = "/files/export/registered.mp4"
			path := filepath.Join(data, "export", "registered.mp4")
			base := strings.Repeat("a", 1228800)
			s1Write(t, path, base)
			row, err := st.CreateExport(author.ID, file, "{}", "done")
			if err != nil {
				t.Fatal(err)
			}
			markExportFixtureVerified(t, st, data, row)
			alias, detach := attachMediaAlias(t, path)
			var sourceID int64
			meta := store.SourceMeta{FileSize: int64(len(base)), Status: "ready", Fps: 30, FrameCount: 30, DurationSec: 1}
			if variant == "full" {
				src, err := st.CreateSource(p.ID, alias)
				if err != nil {
					t.Fatal(err)
				}
				sourceID = src.ID
				meta.ContentHash, err = media.ContentHash(path)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				// Populate a row as the old database did, without recording a location.
				res, err := st.Exec("INSERT INTO sources(project_id,path,status) VALUES(?,?,'pending')", p.ID, alias)
				if err != nil {
					t.Fatal(err)
				}
				sourceID, err = res.LastInsertId()
				if err != nil {
					t.Fatal(err)
				}
				if variant == "quick" {
					meta.QuickHash, err = media.QuickHash(path)
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := st.UpdateSourceMeta(sourceID, meta); err != nil {
				t.Fatal(err)
			}
			if _, err := st.AppendClipWithFPS(p.ID, sourceID, 0, 30, 30); err != nil {
				t.Fatal(err)
			}
			detach()
			backup := base
			if variant != "full" {
				backup = base[:len(base)/2] + "b" + base[len(base)/2+1:]
			}
			s1Write(t, alias, backup)
			if same, err := media.QuickHash(alias); err != nil {
				t.Fatal(err)
			} else if orig, err := media.QuickHash(path); err != nil || orig != same {
				t.Fatalf("replacement must have the same sampled bytes: %v", err)
			}
			type deletionReply struct{ Results []store.ExportDeletion }
			got := requireCleanupJSON[deletionReply](t, request, fmt.Sprintf("DELETE /api/exports/%d", row.ID), fmt.Sprintf(`{"confirm":true,"file":%q}`, file))
			if len(got.Results) != 1 || got.Results[0].Reason != "references_unavailable" {
				t.Errorf("a different file at the alias cannot clear the original reference: %+v", got)
			}
			checkFixtureBytes(t, path, base)
			checkFixtureBytes(t, alias, backup)
		})
	}
}

func TestArchiveKeepsOfflineOriginalAcrossTransferAndRollback(t *testing.T) {
	for _, mode := range []string{"committed", "published"} {
		t.Run(mode, func(t *testing.T) {
			s, st, data, target, request := s1Fixture(t)
			a, err := st.CreateProject("归档代理")
			if err != nil {
				t.Fatal(err)
			}
			b, err := st.CreateProject("将同一文件用作原片")
			if err != nil {
				t.Fatal(err)
			}
			old := filepath.Join(data, "proxy", "archive.mp4")
			archived := filepath.Join(target, "proxy", "archive.mp4")
			original := filepath.Join(data, "original.mp4")
			s1Write(t, old, "archive contents")
			s1Write(t, original, "independent original")
			src, err := st.CreateSource(a.ID, original)
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: old, Status: "ready"}); err != nil {
				t.Fatal(err)
			}
			path := old
			if mode == "published" {
				path = archived
				if err := st.DBExecForTest(`CREATE TRIGGER reject_archive_commit BEFORE UPDATE OF state ON storage_transfer_jobs
					WHEN NEW.state='committed' BEGIN SELECT RAISE(FAIL,'test rollback'); END`); err != nil {
					t.Fatal(err)
				}
			}
			s.d.TransferPhaseHook = func(phase, _ string) {
				if phase != mode {
					return
				}
				full, err := media.ContentHash(path)
				if err != nil {
					t.Error(err)
					return
				}
				alias := disconnectMediaAlias(t, path)
				ref, err := st.CreateSource(b.ID, alias)
				if err != nil {
					t.Error(err)
					return
				}
				if err := st.UpdateSourceMeta(ref.ID, store.SourceMeta{Status: "ready", ContentHash: full, FileSize: int64(len("archive contents")), DurationSec: 1, FrameCount: 30}); err != nil {
					t.Error(err)
					return
				}
				if _, err := st.AppendClipWithFPS(b.ID, ref.ID, 0, 30, 30); err != nil {
					t.Error(err)
				}
			}
			code, body := request("/api/storage/transfer", fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, target))
			if code != 200 {
				t.Fatalf("transfer = %d %s", code, body)
			}
			checkFixtureBytes(t, old, "archive contents")
			checkFixtureBytes(t, archived, "archive contents")
		})
	}
}

func TestUnpublishedExportCleanupKeepsAnOfflineOriginalReference(t *testing.T) {
	s, st, data, _, _ := s1Fixture(t)
	a, err := st.CreateProject("导出项目")
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.CreateProject("引用成片的项目")
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CreateExport(a.ID, "", "{}", "running")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(data, "export"), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := s.reserveExportOutput(row.ID, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := out.file.WriteString("recorded media"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(data, "export", out.name)
	src, err := st.CreateSource(b.ID, disconnectMediaAlias(t, path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClipWithFPS(b.ID, src.ID, 0, 30, 30); err != nil {
		t.Fatal(err)
	}
	out.release(false)
	checkFixtureBytes(t, path, "recorded media")
}

func TestLiveAndStartupStagingPreserveReferencedFile(t *testing.T) {
	for _, mode := range []string{"live_direct", "live_bind", "restart_bind", "live_offline", "restart_offline"} {
		t.Run(mode, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			st := stagingTestStore(t)
			original := filepath.Join(data, "original.mp4")
			s1Write(t, original, "original")
			s := &server{d: Deps{Store: st, DataDir: data, MediaRoots: []string{data}}}
			input, err := s.openImportInput(original)
			if err != nil {
				t.Fatal(err)
			}
			defer input.close()
			snapshot, _, _, finish, err := s.snapshotImportInputFromHandle(input)
			if err != nil {
				t.Fatal(err)
			}
			r := snapshot
			switch mode {
			case "live_bind", "restart_bind":
				r = filepath.Join(readOnlyMediaAlias(t, filepath.Dir(snapshot)), filepath.Base(snapshot))
			case "live_offline", "restart_offline":
				r = disconnectMediaAlias(t, snapshot)
			}
			project, err := st.CreateProject("旧项目引用暂存文件")
			if err != nil {
				t.Fatal(err)
			}
			src, err := st.CreateSource(project.ID, r)
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Fps: 30, FrameCount: 30, DurationSec: 1}); err != nil {
				t.Fatal(err)
			}
			if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
				t.Fatal(err)
			}
			if mode == "restart_bind" || mode == "restart_offline" {
				result, err := cleanupStaleStagingAt(data, st, time.Hour, time.Now().Add(48*time.Hour))
				if err != nil || result.Protected != 1 || result.Removed != 0 {
					t.Errorf("startup must preserve the aliased original: %+v (%v)", result, err)
				}
			}
			finish()
			checkFixtureBytes(t, snapshot, "original")
			checkFixtureBytes(t, original, "original")
		})
	}
}

func TestActiveUploadCannotBecomeAnOriginalThroughAnAlias(t *testing.T) {
	var s *server
	var checked bool
	hooks := uploadHandlerHooks{openInput: func(path string) (*importInput, error) {
		checked = true
		alias := filepath.Join(s.d.DataDir, "another-name.mp4")
		if err := os.Link(path, alias); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(alias)
		input, err := s.openImportInput(alias)
		if err == nil {
			input.close()
			t.Error("media import opened the original handle of an in-flight upload")
		}
		return s.openDataImportInput(path)
	}}
	_, current, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, hooks, nil)
	s = current
	defer closeServer()
	s.d.MediaRoots = []string{s.d.DataDir}
	reply := httptest.NewRecorder()
	handler.ServeHTTP(reply, newUploadBoundaryRequest(t, pid, token, []byte("test upload body")))
	if reply.Code != http.StatusAccepted || !checked {
		t.Fatalf("upload control = %d %s, checked=%t", reply.Code, reply.Body, checked)
	}
}

func TestCleanupRetainsOriginalWhenMediaAliasCannotBeVerified(t *testing.T) {
	for _, mode := range []string{"orphan", "cache", "wrong mount", "queued import", "same sample on wrong mount"} {
		t.Run(mode, func(t *testing.T) {
			s, st, data, _, _ := s1Fixture(t)
			if physicalCleanupCount(t, data, 1) == 0 {
				t.Skip("requires confirmed file removal")
			}
			path := filepath.Join(data, "proxy", "777.mp4")
			const size = 1232274
			contents := strings.Repeat("a", size)
			s1Write(t, path, contents)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			hash, err := media.QuickHash(path)
			if err != nil {
				t.Fatal(err)
			}
			alias := disconnectMediaAlias(t, path)
			full := ""
			if mode == "wrong mount" || mode == "same sample on wrong mount" {
				replacement := strings.Repeat("b", size)
				if mode == "same sample on wrong mount" {
					replacement = contents[:size/2] + "b" + contents[size/2+1:]
					full, err = media.ContentHash(path)
					if err != nil {
						t.Fatal(err)
					}
				}
				s1Write(t, alias, replacement)
				if err := os.Chtimes(alias, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
				if mode == "same sample on wrong mount" {
					if got, err := media.QuickHash(alias); err != nil || got != hash {
						t.Fatalf("wrong volume must have the same sampled digest: %v", err)
					}
				}
			}
			b, err := st.CreateProject("项目 B 正在用原片")
			if err != nil {
				t.Fatal(err)
			}
			src, err := st.CreateSourceWithQuickHash(b.ID, alias, hash)
			if err != nil {
				t.Fatal(err)
			}
			if mode != "queued import" {
				if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{QuickHash: hash, ContentHash: full, FileSize: size, FileModTimeNS: info.ModTime().UnixNano(), Status: "ready", Fps: 30, FrameCount: 30, DurationSec: 1}); err != nil {
					t.Fatal(err)
				}
				if _, err := st.AppendClipWithFPS(b.ID, src.ID, 0, 30, 30); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "orphan" {
				a, err := st.CreateProject("项目 A 清理孤儿")
				if err != nil {
					t.Fatal(err)
				}
				orphan, err := st.CreateSource(a.ID, path)
				if err != nil {
					t.Fatal(err)
				}
				result, err := s.cleanConfirmedOrphan(*orphan)
				if err != nil || result.Outcome != "protected" {
					t.Errorf("orphan cleanup must preserve the original: %+v (%v)", result, err)
				}
			} else {
				result, err := s.removeCleanupFile(diskstat.CategoryProxy, path, info)
				if result != cleanup.Protected || err != nil {
					t.Errorf("cache cleanup must preserve the original: %v (%v)", result, err)
				}
			}
			actual, err := os.ReadFile(path)
			if err != nil || string(actual) != contents {
				t.Fatalf("original was removed or changed: %d bytes (%v)", len(actual), err)
			}
		})
	}
}

func TestCacheCleanupCanExcludeAnUnrelatedOfflineOriginal(t *testing.T) {
	s, st, data, _, _ := s1Fixture(t)
	if physicalCleanupCount(t, data, 1) == 0 {
		t.Skip("requires confirmed file removal")
	}
	target := filepath.Join(data, "proxy", "777.mp4")
	original := filepath.Join(data, "other", "original.mp4")
	s1Write(t, target, "cached content")
	s1Write(t, original, "an original mp")
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := media.ContentHash(original)
	if err != nil {
		t.Fatal(err)
	}
	p, err := st.CreateProject("暂时离线的另一项目")
	if err != nil {
		t.Fatal(err)
	}
	alias, detach := attachMediaAlias(t, original)
	src, err := st.CreateSource(p.ID, alias)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{ContentHash: digest, FileSize: info.Size(), Status: "ready", Fps: 30, FrameCount: 30}); err != nil {
		t.Fatal(err)
	}
	detach()
	if result, err := s.removeCleanupFile(diskstat.CategoryProxy, target, info); result != cleanup.Removed || err != nil {
		t.Fatalf("a different full fingerprint should permit clearing this cache: %v (%v)", result, err)
	}
	checkFixtureBytes(t, original, "an original mp")
}

func TestOrphanCleanupChecksThumbnailFilesAgainstOfflineOriginals(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(fmt.Sprintf("shared=%t", shared), func(t *testing.T) {
			_, st, data, _, request := s1Fixture(t)
			if physicalCleanupCount(t, data, 1) == 0 {
				t.Skip("requires confirmed file removal")
			}
			p, err := st.CreateProject("包含缩略图的孤儿素材")
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(data, "uploads", "orphan.mp4")
			strip := filepath.Join(data, "strip", "orphan")
			s1Write(t, path, "orphan original")
			s1Write(t, filepath.Join(strip, "strip_000.jpg"), "thumbnail")
			orphan, err := st.CreateSource(p.ID, path)
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateSourceMeta(orphan.ID, store.SourceMeta{Status: "ready", StripDir: strip}); err != nil {
				t.Fatal(err)
			}
			other, err := st.CreateProject("原片挂载离线")
			if err != nil {
				t.Fatal(err)
			}
			original := filepath.Join(data, "other", "video.mp4")
			if shared {
				original = filepath.Join(strip, "video.mp4")
			}
			s1Write(t, original, "original from other project")
			alias, detach := attachMediaAlias(t, original)
			src, err := st.CreateSource(other.ID, alias)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.AppendClip(other.ID, src.ID, 0, 30); err != nil {
				t.Fatal(err)
			}
			detach()
			endpoint := fmt.Sprintf("DELETE /api/projects/%d/orphans/%d", p.ID, orphan.ID)
			got := requireCleanupJSON[struct {
				Outcome string `json:"cleanup_outcome"`
			}](t, request, endpoint, confirmedOrphanPayload(path))
			checkFixtureBytes(t, original, "original from other project")
			if shared {
				if got.Outcome != "protected" {
					t.Fatalf("expected the offline original in the thumbnail tree to be protected: %+v", got)
				}
				checkFixtureBytes(t, path, "orphan original")
				return
			}
			if got.Outcome != "deleted" {
				t.Fatalf("an unrelated missing original should not block thumbnail cleanup: %+v", got)
			}
			for _, removed := range []string{path, strip} {
				if _, err := os.Stat(removed); !os.IsNotExist(err) {
					t.Fatalf("orphan entry remains: %v", err)
				}
			}
		})
	}
}

func TestPublishedProxyCannotBeImportedWhileTaskIsPending(t *testing.T) {
	for _, bind := range []bool{false, true} {
		t.Run(fmt.Sprintf("bind=%t", bind), func(t *testing.T) {
			s, st, data, _, _ := s1Fixture(t)
			proxyDir := filepath.Join(data, "proxy")
			name := "1-import-123-4.mp4"
			proxy := filepath.Join(proxyDir, name)
			s1Write(t, proxy, "proxy has moved to its final location, but is not registered")
			mediaRoot := data
			if bind {
				mediaRoot = readOnlyMediaAlias(t, proxyDir)
				proxyDir = mediaRoot
			}
			s.d.MediaRoots = []string{mediaRoot}
			if input, err := s.openImportInput(filepath.Join(proxyDir, name)); err == nil {
				input.close()
				t.Fatal("an unpublished generated proxy must not be accepted as an original")
			}
			p, err := st.CreateProject("代理已登记")
			if err != nil {
				t.Fatal(err)
			}
			original := filepath.Join(data, "original.mp4")
			s1Write(t, original, "original")
			src, err := st.CreateSource(p.ID, original)
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: proxy, Status: "ready"}); err != nil {
				t.Fatal(err)
			}
			input, err := s.openImportInput(filepath.Join(proxyDir, name))
			if err != nil {
				t.Fatalf("registered artifact: %v", err)
			}
			input.close()
		})
	}
}

func TestOrphanCleanupDoesNotDeleteAReplacementOnWrongVolume(t *testing.T) {
	s, st, data, _, _ := s1Fixture(t)
	if physicalCleanupCount(t, data, 1) == 0 {
		t.Skip("requires confirmed file removal")
	}
	path := filepath.Join(data, "archive", "material.mp4")
	s1Write(t, path, "saved original")
	hash, err := media.QuickHash(path)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("需要核对归属的原片")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSourceWithQuickHash(project.ID, path, hash)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate another volume presenting the same registered path.
	replacement := "a different mp"
	s1Write(t, path, replacement)
	result, err := s.cleanConfirmedOrphan(*src)
	if err != nil || result.Outcome != "protected" {
		t.Errorf("wrong-volume file must be protected: %+v (%v)", result, err)
	}
	checkFixtureBytes(t, path, replacement)
}

func TestUnregisteredProxyCannotBeImportedThroughRenamedAlias(t *testing.T) {
	s, _, data, _, _ := s1Fixture(t)
	stagePath := filepath.Join(data, "import-tasks", "1", "123-4")
	stage, err := createImportTaskStaging(data, stagePath)
	if err != nil {
		t.Fatal(err)
	}
	task := &importTask{sourceID: 1, artifactRoot: stagePath, stage: stage, ctx: t.Context()}
	defer s.cleanupImportTaskArtifacts(task)
	proxy := filepath.Join(stagePath, "proxy.mp4")
	if err := task.reserveArtifact(proxy, false); err != nil {
		t.Fatal(err)
	}
	s1Write(t, proxy, "unregistered proxy")
	meta, err := s.publishImportTaskArtifacts(task, store.SourceMeta{Proxy720: proxy})
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(data, "other-name.mp4")
	if err := os.Link(meta.Proxy720, alias); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(alias)
	s.d.MediaRoots = []string{data}
	if input, err := s.openImportInput(alias); err == nil {
		input.close()
		t.Fatal("publishing a proxy must not expose it as an original through another name")
	}
}

func TestReservedProxiesCannotBeOpenedThroughAliasesBeforePublication(t *testing.T) {
	s, _, data, _, _ := s1Fixture(t)
	task := s.newImportTask(1, 1, 1, nil)
	defer func() { s.finishImportTask(task); <-task.done }()
	stage, err := createImportTaskStaging(data, task.artifactRoot)
	if err != nil {
		t.Fatal(err)
	}
	task.stage = stage
	defer s.cleanupImportTaskArtifacts(task)
	s.d.MediaRoots = []string{data}
	for _, name := range []string{"proxy.mp4", "proxy480.mp4"} {
		path := filepath.Join(task.artifactRoot, name)
		if err := task.reserveArtifact(path, false); err != nil {
			t.Fatal(err)
		}
		s1Write(t, path, "still being rendered")
		alias := filepath.Join(data, "library-"+name)
		if err := os.Link(path, alias); err != nil {
			t.Fatal(err)
		}
		if input, err := s.openImportInput(alias); err == nil {
			input.close()
			t.Errorf("reserved %s was accepted through its library alias", name)
		}
		if err := os.Remove(alias); err != nil {
			t.Fatal(err)
		}
	}
}

func processReadCharacters(t *testing.T) uint64 {
	t.Helper()
	body, err := os.ReadFile("/proc/self/io")
	if err != nil {
		t.Skip("requires Linux process I/O counters")
	}
	for line := range strings.SplitSeq(string(body), "\n") {
		if value, ok := strings.CutPrefix(line, "rchar:"); ok {
			count, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			return count
		}
	}
	t.Fatal("missing rchar counter")
	return 0
}

func TestManualExportHistoryDoesNotReadEveryOriginal(t *testing.T) {
	_, st, data, _, request := s1Fixture(t)
	p, err := st.CreateProject("备查成片")
	if err != nil {
		t.Fatal(err)
	}
	const fileSize = 1 << 20
	makeFile := func(path, label string) {
		t.Helper()
		s1Write(t, path, label)
		if err := os.Truncate(path, fileSize); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 128 {
		path := filepath.Join(data, "library", fmt.Sprintf("original-%d.mp4", i))
		makeFile(path, fmt.Sprintf("original %d", i))
		fingerprint, err := media.ContentHash(path)
		if err != nil {
			t.Fatal(err)
		}
		src, err := st.CreateSource(p.ID, path)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", ContentHash: fingerprint, FileSize: fileSize}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 15 {
		name := fmt.Sprintf("%d.mp4", i+1)
		file := "/files/export/" + name
		path := filepath.Join(data, "export", name)
		makeFile(path, fmt.Sprintf("export %d", i))
		row, err := st.CreateExport(p.ID, file, "{}", "done")
		if err != nil {
			t.Fatal(err)
		}
		markExportFixtureVerified(t, st, data, row)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SaveExportDeletion(store.ExportDeletion{ExportID: row.ID, ProjectID: p.ID, File: file,
			Identity: cleanupFileIdentity(info), Outcome: "protected", Reason: "manual_cleanup_storage"}); err != nil {
			t.Fatal(err)
		}
	}
	before := processReadCharacters(t)
	type response struct{ Deletions []store.ExportDeletion }
	rows := requireCleanupJSON[response](t, request, fmt.Sprintf("GET /api/projects/%d/exports", p.ID), "")
	reads := processReadCharacters(t) - before
	t.Logf("history read %d bytes for 128 full-only sources and 15 receipts", reads)
	if len(rows.Deletions) != 15 || rows.Deletions[0].RelativePath == "" {
		t.Fatalf("existing safe manual receipts must remain available: %d rows", len(rows.Deletions))
	}
	if reads > 1<<20 {
		t.Fatalf("refresh must not reread media payloads, read %d bytes", reads)
	}

	shared := filepath.Join(data, "library", "shared-legacy-original.mp4")
	makeFile(shared, "shared original")
	fingerprint, err := media.ContentHash(shared)
	if err != nil {
		t.Fatal(err)
	}
	for range 8 {
		src, err := st.CreateSource(p.ID, shared)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", ContentHash: fingerprint, FileSize: fileSize}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Exec("UPDATE sources SET original_location='' WHERE id=?", src.ID); err != nil {
			t.Fatal(err)
		}
	}
	cache := filepath.Join(data, "proxy", "unrelated.mp4")
	s1Write(t, cache, "different file")
	before = processReadCharacters(t)
	refs, err := st.CheckSourcePathReferences([]store.SourceCleanupPath{{Path: cache}})
	reads = processReadCharacters(t) - before
	t.Logf("reference check read %d bytes for eight legacy rows sharing a 1 MiB original", reads)
	if err != nil || refs != 0 || reads > fileSize+1<<16 {
		t.Fatalf("reference check should read the shared original once: %d bytes, %d references, %v", reads, refs, err)
	}
}
