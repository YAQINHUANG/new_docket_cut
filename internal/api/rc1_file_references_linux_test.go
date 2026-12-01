package api

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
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
	for _, change := range []string{"replacement", "hard_link", "bind_mount"} {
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
			switch change {
			case "replacement":
				want, contents = "file_changed", "another video"
				s1Write(t, path, contents)
			case "hard_link", "bind_mount":
				var alias string
				if change == "hard_link" {
					alias = filepath.Join(t.TempDir(), "material.mp4")
					if err := os.Link(path, alias); err != nil {
						t.Fatal(err)
					}
				} else {
					alias = filepath.Join(readOnlyMediaAlias(t, filepath.Dir(path)), name)
				}
				src, err := st.CreateSource(other.ID, alias)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := st.AppendClipWithFPS(other.ID, src.ID, 0, 30, 30); err != nil {
					t.Fatal(err)
				}
			}
			fresh = requireCleanupJSON[historyReply](t, request, listPath, "")
			if len(fresh.Deletions) != 1 || fresh.Deletions[0].Reason != want || fresh.Deletions[0].RelativePath != "" {
				t.Errorf("history must retract the manual deletion instruction: %+v", fresh)
			}
			s.removeExportForDeletion = nil
			repeated := requireCleanupJSON[deletionReply](t, request, deletePath, payload)
			if len(repeated.Results) != 1 || repeated.Results[0].Reason != want || repeated.Results[0].RelativePath != "" {
				t.Errorf("deletion must protect the replaced or shared file: %+v", repeated)
			}
			checkFixtureBytes(t, path, contents)
		})
	}
}

func TestLiveAndStartupStagingPreserveReferencedFile(t *testing.T) {
	for _, mode := range []string{"live_direct", "live_bind", "restart_bind"} {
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
			if mode != "live_direct" {
				r = filepath.Join(readOnlyMediaAlias(t, filepath.Dir(snapshot)), filepath.Base(snapshot))
			}
			project, err := st.CreateProject("旧项目引用暂存文件")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.CreateSource(project.ID, r); err != nil {
				t.Fatal(err)
			}
			if mode == "restart_bind" {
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
