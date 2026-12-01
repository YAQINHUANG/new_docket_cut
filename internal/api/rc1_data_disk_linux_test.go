package api

import (
	"bytes"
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
	data := canonicalTransferTempDir(t)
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
	result, err := cleanupStaleStagingAt(data, DefaultStagingCleanupAge, time.Now().Add(48*time.Hour))
	if err != nil || result.Removed != 1 || result.Protected != 1 {
		t.Errorf("startup staging cleanup = %+v (%v)", result, err)
	}
	assertStagingContents(t, path, "user original")
	assertStagingContents(t, unknown, "unowned file")
}
