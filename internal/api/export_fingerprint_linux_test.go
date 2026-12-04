package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestRegisteredExportUsesOnlyQuickFingerprint(t *testing.T) {
	for _, tc := range []struct {
		name     string
		playback bool
		legacy   bool
	}{
		{name: "playback range", playback: true},
		{name: "delete with combined fingerprint"},
		{name: "delete with quick fingerprint", legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			if !tc.playback && physicalCleanupCount(t, data, 1) == 0 {
				t.Skip("requires confirmed physical deletion")
			}
			_, srv, st := rc1MediaServer(t, Deps{DataDir: data})
			client := historyTestClient(t, srv)
			project, err := st.CreateProject("快速核对成片")
			if err != nil {
				t.Fatal(err)
			}
			row, err := st.CreateExport(project.ID, exportPlaybackURL(1), "{}", "done")
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(data, "export", filepath.Base(row.File))
			s1Write(t, path, "test")
			if err := os.Truncate(path, 8<<20); err != nil {
				t.Fatal(err)
			}
			if tc.legacy {
				quick, err := media.QuickHash(path)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := st.Exec("UPDATE exports SET output_fingerprint=? WHERE id=?", quick, row.ID); err != nil {
					t.Fatal(err)
				}
			} else {
				markExportFixtureVerified(t, st, data, row)
			}

			before := processReadCharacters(t)
			if tc.playback {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+row.File, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Range", "bytes=0-3")
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				body, err := io.ReadAll(resp.Body)
				if err != nil || resp.StatusCode != http.StatusPartialContent || string(body) != "test" {
					t.Fatalf("playback: HTTP %d, %q (%v)", resp.StatusCode, body, err)
				}
			} else {
				endpoint := fmt.Sprintf("%s/api/exports/%d", srv.URL, row.ID)
				code, body := historyRequest(t, client, http.MethodDelete, endpoint, fmt.Sprintf(`{"confirm":true,"file":%q}`, row.File))
				var reply struct{ Results []store.ExportDeletion }
				if code != http.StatusOK || json.Unmarshal(body, &reply) != nil || len(reply.Results) != 1 || reply.Results[0].Outcome != "deleted" {
					t.Errorf("deletion: HTTP %d, %s", code, body)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("confirmed file must be removed: %v", err)
				}
			}
			reads := processReadCharacters(t) - before
			t.Logf("read %d bytes for an 8 MiB export", reads)
			if reads > 1<<20 {
				t.Errorf("a quick fingerprint must not read the full 8 MiB file, read %d bytes", reads)
			}
		})
	}
}

func TestExportFingerprintIsSufficientWithoutXattrs(t *testing.T) {
	if physicalCleanupCount(t, t.TempDir(), 1) == 0 {
		t.Skip("requires filesystem support for confirmed deletion")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires FFmpeg")
	}
	for _, scenario := range []struct {
		name                        string
		unsupported, group, replace bool
		storageType                 int64
		removeErr                   error
		changeDuringRemoval         bool
	}{
		{name: "unsupported xattr", unsupported: true},
		{name: "remove xattr"},
		{name: "remove xattr and replace content", replace: true},
		{name: "group writable directory", group: true, unsupported: true},
		{name: "group writable directory and replaced content", group: true, replace: true},
		{name: "exFAT requires manual cleanup", storageType: unix.EXFAT_SUPER_MAGIC},
		{name: "SMB requires manual cleanup", storageType: unix.SMB2_SUPER_MAGIC},
		{name: "NFS requires manual cleanup", storageType: unix.NFS_SUPER_MAGIC},
		{name: "share cannot isolate verified file", removeErr: errors.Join(errCleanupUnsupported, unix.EBUSY)},
		{name: "share denies deleting verified file", removeErr: unix.EACCES},
		{name: "file changed during denied removal", removeErr: unix.EBUSY, changeDuringRemoval: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
			if scenario.unsupported {
				s.writeExportOwner = func(*os.Root, string, string, string, os.FileInfo) error { return unix.ENOTSUP }
			}
			client := historyTestClient(t, srv)
			in := filepath.Join(data, "red.mp4")
			s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=1", "-c:v", "libx264", "-threads:v", "1", in)
			project, err := st.CreateProject("没有扩展属性的成片")
			if err != nil {
				t.Fatal(err)
			}
			src, err := st.CreateSource(project.ID, in)
			if err != nil {
				t.Fatal(err)
			}
			audio := false
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Width: 160, Height: 90, Fps: 30, DurationSec: 1, HasAudio: &audio}); err != nil {
				t.Fatal(err)
			}
			if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
				t.Fatal(err)
			}
			code, body := historyRequest(t, client, http.MethodPost, fmt.Sprintf("%s/api/projects/%d/export", srv.URL, project.ID), `{"resolution":"720p"}`)
			if code != http.StatusAccepted || !s.WaitBackgroundTimeout(15*time.Second) {
				t.Fatalf("start export: %d %s", code, body)
			}
			row, err := st.GetLastExport(project.ID)
			if err != nil || row == nil || row.Status != "done" || row.OutputFingerprint == "" {
				t.Fatalf("export did not register a fingerprint: %+v (%v)", row, err)
			}
			path := filepath.Join(data, "export", filepath.Base(row.File))
			if scenario.group {
				if err := os.Chmod(filepath.Dir(path), 0o775); err != nil {
					t.Fatal(err)
				}
			}
			if scenario.unsupported {
				if row.OutputOwner != "" {
					t.Fatal("an unavailable supplemental attribute must not be registered")
				}
			} else if err := unix.Removexattr(path, stagingOwnerAttribute(exportReservationKind(project.ID, row.OutputOwner))); err != nil {
				t.Fatal(err)
			}
			wantHTTP, wantDeletion := http.StatusOK, "deleted"
			if scenario.storageType != 0 {
				s.removeExportForDeletion = func(*os.Root, string, os.FileInfo) error {
					return cleanupFilesystemCapability(scenario.storageType, false)
				}
				wantDeletion = "protected"
			}
			if scenario.removeErr != nil {
				s.removeExportForDeletion = func(*os.Root, string, os.FileInfo) error {
					if scenario.changeDuringRemoval {
						if err := os.WriteFile(path, []byte("不同文件"), 0o600); err != nil {
							return err
						}
					}
					return scenario.removeErr
				}
				wantDeletion = "protected"
			}
			if scenario.replace {
				if err := os.WriteFile(path, []byte("不同文件"), 0o600); err != nil {
					t.Fatal(err)
				}
				wantHTTP, wantDeletion = http.StatusForbidden, "protected"
			}
			if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+exportPlaybackURL(row.ID), ""); code != wantHTTP {
				t.Errorf("playback returned %d, want %d", code, wantHTTP)
			}
			url := fmt.Sprintf("%s/api/exports/%d", srv.URL, row.ID)
			code, body = historyRequest(t, client, http.MethodDelete, url, fmt.Sprintf(`{"confirm":true,"file":%q}`, row.File))
			var deletion struct{ Results []store.ExportDeletion }
			if code != http.StatusOK || json.Unmarshal(body, &deletion) != nil || len(deletion.Results) != 1 || deletion.Results[0].Outcome != wantDeletion {
				t.Fatalf("deletion = %d %s, want %s", code, body, wantDeletion)
			}
			if scenario.storageType != 0 || (scenario.removeErr != nil && !scenario.changeDuringRemoval) {
				if deletion.Results[0].Reason != "manual_cleanup_storage" || deletion.Results[0].RelativePath != "export/"+filepath.Base(path) {
					t.Fatalf("unsupported storage must explain manual cleanup: %s", body)
				}
				if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+exportPlaybackURL(row.ID), ""); code != http.StatusOK {
					t.Errorf("manual-cleanup notice must preserve the playable file and its record: %d", code)
				}
			} else if wantDeletion == "protected" {
				if deletion.Results[0].RelativePath != "" {
					t.Errorf("a changed output must not be offered for manual removal: %s", body)
				}
				assertStagingContents(t, path, "不同文件")
			} else if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Errorf("deleted export still has a file: %v", err)
			}
		})
	}
}

func TestDataDirectoryDetectsReadOnlyWorkDirectories(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires a non-root app account to enforce permissions")
	}
	for _, tc := range []struct {
		dir           string
		uploadBlocked bool
	}{
		{"import-tasks", true},
		{"proxy", true},
		{"strip", true},
		{"waveform", true},
		{"export-staging", false},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			path := filepath.Join(data, tc.dir)
			if err := os.Mkdir(path, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
			status := CheckDataDirectory(data)
			if !status.Writable || status.Publication || status.UploadPublication == tc.uploadBlocked || status.ExportPublication != tc.uploadBlocked {
				t.Errorf("read-only %s reported incorrect availability: %+v", tc.dir, status)
			}
		})
	}
}

func TestReadOnlyKeyframeDirectoryDoesNotBlockOrdinaryExport(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires a non-root app account to enforce permissions")
	}
	data := t.TempDir()
	commands := filepath.Join(data, "sendcmd")
	if err := os.Mkdir(commands, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(commands, 0o700) })
	if status := CheckDataDirectory(data); !status.Publication || !status.UploadPublication || !status.ExportPublication || status.KeyframeExport {
		t.Errorf("ordinary export must remain available when only sendcmd is read-only: %+v", status)
	}
	if err := os.Chmod(commands, 0o700); err != nil {
		t.Fatal(err)
	}
	if status := CheckDataDirectory(data); !status.ExportPublication || !status.KeyframeExport {
		t.Errorf("a writable command directory must allow keyframe export: %+v", status)
	}
}

func TestReadOnlyDataRootWithInstalledExportDirectories(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires a non-root app account to enforce permissions")
	}
	data := t.TempDir()
	for _, dir := range []string{"export", "export-staging", "sendcmd"} {
		if err := os.Mkdir(filepath.Join(data, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(data, stagingLockFileName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(data, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(data, 0o700) })
	status := CheckDataDirectory(data)
	if status.Writable || status.UploadPublication || !status.ExportPublication || !status.KeyframeExport {
		t.Errorf("a read-only root does not stop exports using already installed directories: %+v", status)
	}
}

func TestCheckDataDirectoryLeavesNoProbeFile(t *testing.T) {
	data := t.TempDir()
	if got := CheckDataDirectory(data); !got.Writable {
		t.Fatalf("writable directory check = %+v", got)
	}
	if got := CheckDataDirectory(filepath.Join(data, "missing")); got.Writable || got.Xattrs {
		t.Fatalf("missing directory check = %+v", got)
	}
	if entries, err := os.ReadDir(data); err != nil || len(entries) != 0 {
		t.Fatalf("startup check left probe files: %v (%v)", entries, err)
	}
}

func TestDataDirectoryDetectsReadOnlyStagingLock(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires a non-root app account to enforce permissions")
	}
	data := t.TempDir()
	path := filepath.Join(data, stagingLockFileName)
	if err := os.WriteFile(path, nil, 0o444); err != nil {
		t.Fatal(err)
	}
	if release, err := acquireStagingProcessLock(context.Background(), data); !errors.Is(err, os.ErrPermission) {
		if release != nil {
			release()
		}
		t.Fatalf("expected the read-only lock to prevent work: %v", err)
	}
	if status := CheckDataDirectory(data); !status.Writable || status.Publication || status.UploadPublication || status.ExportPublication {
		t.Errorf("a read-only staging lock prevents both upload and export: %+v", status)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	release, err := acquireStagingProcessLock(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if status := CheckDataDirectory(data); !status.Publication || !status.UploadPublication || !status.ExportPublication {
		t.Errorf("a busy but writable lock must pass: %+v", status)
	}
}
