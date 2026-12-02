package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"videoeditor/internal/media"
)

func TestDataDiskLifecycleWhenExclusiveRenameIsUnavailable(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	for _, existing := range []bool{false, true} {
		t.Run(fmt.Sprintf("existing-shared-dirs=%t", existing), func(t *testing.T) {
			testDataDiskLifecycleWhenExclusiveRenameIsUnavailable(t, existing)
		})
	}
}

func testDataDiskLifecycleWhenExclusiveRenameIsUnavailable(t *testing.T, existing bool) {
	t.Helper()
	data := canonicalTransferTempDir(t)
	if existing {
		for _, dir := range []string{"uploads", "export"} {
			path := filepath.Join(data, dir)
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0o775); err != nil {
				t.Fatal(err)
			}
		}
	}
	input := filepath.Join(t.TempDir(), "original.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=1", "-f", "lavfi", "-i", "sine=d=1",
		"-c:v", "libx264", "-threads:v", "1", "-c:a", "aac", input)
	payload, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	oldRename := renameNoReplaceAt
	renameNoReplaceAt = func(_ int, _ string, _ int, _ string, flags uint) error {
		if flags != unix.RENAME_NOREPLACE {
			t.Errorf("unexpected rename flags = %d", flags)
		}
		return unix.EINVAL // Linux NFS rejects RENAME_NOREPLACE.
	}
	t.Cleanup(func() { renameNoReplaceAt = oldRename })
	if status := CheckDataDirectory(data); !status.Writable || !status.Publication {
		t.Errorf("data directory probe = %+v", status)
	}
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{filepath.Dir(input)}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
	s.writeExportOwner = func(*os.Root, string, string, string, os.FileInfo) error { return unix.ENOTSUP }
	client := historyTestClient(t, srv)
	project, err := st.CreateProject("文件发布与恢复")
	if err != nil {
		t.Fatal(err)
	}
	endpoint := fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID)
	upload := newUploadBoundaryRequest(t, project.ID, s.d.Auth.NewSession(), payload)
	upload.URL.Scheme, upload.URL.Host = "http", strings.TrimPrefix(srv.URL, "http://")
	upload.RequestURI = ""
	response, err := client.Do(upload)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusAccepted || !s.WaitImportsTimeout(15*time.Second) {
		t.Fatalf("upload status = %d, want 202", response.StatusCode)
	}
	browseProject, err := st.CreateProject("浏览导入")
	if err != nil {
		t.Fatal(err)
	}
	browseEndpoint := fmt.Sprintf("%s/api/projects/%d", srv.URL, browseProject.ID)
	code, body := historyRequest(t, client, http.MethodPost, browseEndpoint+"/sources/import", fmt.Sprintf(`{"path":%q}`, input))
	if code != http.StatusAccepted || !s.WaitImportsTimeout(15*time.Second) {
		t.Fatalf("import = %d %s", code, body)
	}
	for _, projectID := range []int64{project.ID, browseProject.ID} {
		sources, err := st.ListSources(projectID)
		if err != nil || len(sources) != 1 || sources[0].Status != "ready" || sources[0].Proxy480 == "" || sources[0].StripDir == "" {
			t.Fatalf("import must publish both proxies and the strip: %+v (%v)", sources, err)
		}
		if _, err := st.AppendClipWithFPS(projectID, sources[0].ID, 0, 30, 30); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.Exec(`CREATE TRIGGER delay_registration BEFORE UPDATE OF status ON exports
		WHEN NEW.status = 'done' BEGIN SELECT RAISE(ABORT, 'fixture registration delay'); END`); err != nil {
		t.Fatal(err)
	}
	id := startPreparationExport(t, client, endpoint+"/export")
	if !s.WaitBackgroundTimeout(30 * time.Second) {
		t.Fatal("export did not finish")
	}
	if _, err := st.Exec("DROP TRIGGER delay_registration"); err != nil {
		t.Fatal(err)
	}
	if recovered, err := RecoverCompletedExports(st, data); err != nil || recovered != 1 {
		t.Fatalf("startup recovered %d completed exports: %v", recovered, err)
	}
	asset := exportPlaybackURL(id)
	if code, body := historyRequest(t, client, http.MethodGet, srv.URL+asset, ""); code != http.StatusOK || len(body) == 0 {
		t.Fatalf("recovered export playback = %d", code)
	}
	meta, err := media.Probe(t.Context(), "ffprobe", filepath.Join(data, "export", filepath.Base(asset)))
	if err != nil || !meta.HasAudio || meta.FrameCount != 30 {
		t.Errorf("recovered export tracks = %+v (%v)", meta, err)
	}
	code, body = historyRequest(t, client, http.MethodDelete, fmt.Sprintf("%s/api/exports/%d", srv.URL, id), fmt.Sprintf(`{"confirm":true,"file":%q}`, asset))
	if code != http.StatusOK || !bytes.Contains(body, []byte(`"outcome":"deleted"`)) {
		t.Errorf("confirmed deletion = %d %s", code, body)
	}
	if got, err := os.ReadFile(input); err != nil || !bytes.Equal(got, payload) {
		t.Error("publishing or deletion changed the user original")
	}
}

func TestSharedPublicationFallbackNeverOverwritesExistingFile(t *testing.T) {
	path := canonicalTransferTempDir(t)
	if err := os.Chmod(path, 0o775); err != nil {
		t.Fatal(err)
	}
	old := renameNoReplaceAt
	renameNoReplaceAt = func(int, string, int, string, uint) error { return unix.EINVAL }
	t.Cleanup(func() { renameNoReplaceAt = old })
	s1Write(t, filepath.Join(path, "incoming"), "application file")
	s1Write(t, filepath.Join(path, "existing"), "existing user file")
	dir, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	info, err := os.Stat(filepath.Join(path, "incoming"))
	if err != nil {
		t.Fatal(err)
	}
	if err := moveImportArtifactAt(dir, "incoming", dir, "existing", info); !errors.Is(err, os.ErrExist) {
		t.Errorf("publication over an existing name returned %v, want EEXIST", err)
	}
	assertStagingContents(t, filepath.Join(path, "incoming"), "application file")
	assertStagingContents(t, filepath.Join(path, "existing"), "existing user file")
}

func TestSharedPublicationCleanupPreservesReplacement(t *testing.T) {
	path := canonicalTransferTempDir(t)
	if err := os.Chmod(path, 0o775); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(path, "incoming")
	s1Write(t, src, "application file")
	file, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	published := filepath.Join(path, "published")
	if err := os.Rename(src, published); err != nil {
		t.Fatal(err)
	}
	s1Write(t, src, "unrelated replacement")
	dir, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := removePublishedSource(dir, "incoming", file, false); !errors.Is(err, errCleanupIdentity) {
		t.Errorf("cleanup of a replacement returned %v", err)
	}
	assertStagingContents(t, src, "unrelated replacement")
	assertStagingContents(t, published, "application file")
}

func TestSharedUploadPublicationPreservesReplacementBeforeFallback(t *testing.T) {
	path := canonicalTransferTempDir(t)
	if err := os.Chmod(path, 0o775); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const staged, final, archived = ".uploading-73.mp4", "published.mp4", "archived.mp4"
	s1Write(t, filepath.Join(path, staged), "accepted upload")
	file, err := root.Open(staged)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	owned, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	old := renameNoReplaceAt
	renameNoReplaceAt = func(_ int, from string, _ int, to string, _ uint) error {
		if from == staged && to == final {
			if err := root.Rename(staged, archived); err != nil {
				return err
			}
			s1Write(t, filepath.Join(path, staged), "unrelated replacement")
		}
		return unix.EINVAL
	}
	t.Cleanup(func() { renameNoReplaceAt = old })
	if published, err := publishUploadedFile(root, staged, final, owned, file); published || !errors.Is(err, errCleanupIdentity) {
		t.Errorf("replaced upload returned published=%t err=%v", published, err)
	}
	assertStagingContents(t, filepath.Join(path, staged), "unrelated replacement")
	assertStagingContents(t, filepath.Join(path, archived), "accepted upload")
	if _, err := root.Lstat(final); !os.IsNotExist(err) {
		t.Errorf("replacement was published: %v", err)
	}
}

func TestDataDirectoryReportsUnavailableExistingPublicationFolder(t *testing.T) {
	for _, blocked := range []string{"uploads", "export"} {
		t.Run(blocked, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			s1Write(t, filepath.Join(data, blocked), "an existing personal file")
			status := CheckDataDirectory(data)
			if !status.Writable || status.Publication {
				t.Errorf("publishing cannot succeed with an existing file in place of %s: %+v", blocked, status)
			}
			raw, err := json.Marshal(status)
			if err != nil {
				t.Fatal(err)
			}
			var published map[string]bool
			if err := json.Unmarshal(raw, &published); err != nil {
				t.Fatal(err)
			}
			if published["upload_publication"] != (blocked == "export") || published["export_publication"] != (blocked == "uploads") {
				t.Errorf("expected only %s to be unavailable, got %s", blocked, raw)
			}
			assertStagingContents(t, filepath.Join(data, blocked), "an existing personal file")
		})
	}
}

func TestSettingsReadCurrentDataDirectoryAfterStorageChanges(t *testing.T) {
	data := canonicalTransferTempDir(t)
	initial := CheckDataDirectory(data)
	if !initial.Publication {
		t.Fatalf("writable control = %+v", initial)
	}
	_, srv, _ := rc1MediaServer(t, Deps{DataDir: data, DataDirectory: initial})
	client := historyTestClient(t, srv)
	path := filepath.Join(data, "export")
	s1Write(t, path, "unavailable folder fixture")
	check := func(client *http.Client, wantExport bool) {
		t.Helper()
		code, raw := historyRequest(t, client, http.MethodGet, srv.URL+"/health?check_storage=1", "")
		var health struct {
			Data DataDirectoryStatus `json:"data_directory"`
		}
		if code != http.StatusOK || json.Unmarshal(raw, &health) != nil || health.Data.ExportPublication != wantExport || !health.Data.UploadPublication {
			t.Errorf("status %d %s, expected upload ready and export ready=%t", code, raw, wantExport)
		}
	}
	check(srv.Client(), true)
	check(client, false)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check(client, true)
}

func TestImportSnapshotsCleanUpInGroupWritableDataDirectory(t *testing.T) {
	data := canonicalTransferTempDir(t)
	if err := os.Chmod(data, 0o775); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(data, "original.mp4")
	s1Write(t, path, "user original")
	s := &server{d: Deps{DataDir: data, MediaRoots: []string{data}}}
	for i := range 3 {
		input, err := s.openImportInput(path)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, _, _, cleanup, err := s.snapshotImportInputFromHandle(input)
		if err != nil {
			t.Fatal(err)
		}
		assertStagingContents(t, snapshot, "user original")
		if i < 2 {
			cleanup()
			if _, err := os.Lstat(snapshot); !os.IsNotExist(err) {
				t.Errorf("finished import retained a full snapshot: %v", err)
			}
		} else {
			defer cleanup()
		}
	}
	unknown := filepath.Join(data, ".import-123", "source-456.mp4")
	s1Write(t, unknown, "unowned file")
	result, err := cleanupStaleStagingAt(data, stagingTestStore(t), DefaultStagingCleanupAge, time.Now().Add(48*time.Hour))
	if err != nil || result.Removed != 1 || result.Protected != 1 {
		t.Errorf("startup staging cleanup = %+v (%v)", result, err)
	}
	assertStagingContents(t, path, "user original")
	assertStagingContents(t, unknown, "unowned file")
}

func TestRestoredSnapshotRequiresProofOfTheCopiedBytes(t *testing.T) {
	data := canonicalTransferTempDir(t)
	restored := canonicalTransferTempDir(t)
	original := filepath.Join(data, "original.mp4")
	s1Write(t, original, "original media bytes")
	s := &server{d: Deps{DataDir: data, MediaRoots: []string{data}}}
	for _, replace := range []bool{false, true} {
		input, err := s.openImportInput(original)
		if err != nil {
			t.Fatal(err)
		}
		path, _, _, cleanup, err := s.snapshotImportInputFromHandle(input)
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		dir := filepath.Dir(path)
		restoredDir := filepath.Join(restored, filepath.Base(dir))
		if err := os.Mkdir(restoredDir, 0o700); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			contents, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			// A backup restored to a new volume has different file IDs and may
			// not carry extended attributes at all.
			if err := os.WriteFile(filepath.Join(restoredDir, entry.Name()), contents, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if replace {
			if err := os.WriteFile(filepath.Join(restoredDir, filepath.Base(path)), []byte("replaced media bytes"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	result, err := cleanupStaleStagingAt(restored, stagingTestStore(t), DefaultStagingCleanupAge, time.Now().Add(48*time.Hour))
	if err != nil || result.Removed != 1 || result.Protected != 1 {
		t.Errorf("restored snapshots cleanup = %+v (%v), want one verified copy removed and one changed copy protected", result, err)
	}
	assertStagingContents(t, original, "original media bytes")
}
