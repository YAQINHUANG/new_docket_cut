package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"videoeditor/internal/diskstat"
	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestCompletedExportWaitsForDatabaseAndRegistersAgain(t *testing.T) {
	t.Run("while-running", func(t *testing.T) { testExportRegistrationAfterFailure(t, false) })
	t.Run("after-interruption", func(t *testing.T) { testExportRegistrationAfterFailure(t, true) })
}

func testExportRegistrationAfterFailure(t *testing.T, recoverOnStartup bool) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is needed for the export regression: %v", bin, err)
		}
	}
	data := canonicalTransferTempDir(t)
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
	client := historyTestClient(t, srv)
	p, err := st.CreateProject("成片登记恢复")
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(data, "source.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=2", "-f", "lavfi", "-i", "sine=f=440:d=2",
		"-c:v", "libx264", "-threads:v", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", input)
	src, err := st.CreateSource(p.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	hasAudio := true
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Width: 160, Height: 90, Fps: 30, DurationSec: 2, HasAudio: &hasAudio, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClipWithFPS(p.ID, src.ID, 0, 30, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Exec(`CREATE TRIGGER block_export_finish BEFORE UPDATE OF status ON exports
		WHEN NEW.status='done' BEGIN SELECT RAISE(ABORT, 'synthetic database write failure'); END`); err != nil {
		t.Fatal(err)
	}
	endpoint := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, p.ID)
	code, body := historyRequest(t, client, http.MethodPost, endpoint, `{"resolution":"480p","vcodec":"libx264"}`)
	var accepted expState
	if code != http.StatusAccepted || json.Unmarshal(body, &accepted) != nil || accepted.ExportID == 0 {
		t.Fatalf("start export: %d %s", code, body)
	}
	if !s.WaitBackgroundTimeout(20 * time.Second) {
		t.Fatal("export render did not exit")
	}
	file := exportPlaybackURL(accepted.ExportID)
	output := filepath.Join(data, "export", filepath.Base(file))
	meta, err := media.Probe(t.Context(), "ffprobe", output)
	if err != nil || meta.FrameCount != 30 || !meta.HasAudio || s3RMS(t, output, "0", "0.8") < 500 {
		t.Fatalf("complete video and sound must survive the database fault: %+v (%v)", meta, err)
	}
	code, body = historyRequest(t, client, http.MethodGet, endpoint, "")
	var before expState
	if code != http.StatusOK || json.Unmarshal(body, &before) != nil || before.Status == "done" || before.File != "" {
		t.Errorf("status advertised an unregistered file: %d %s", code, body)
	}
	if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+file, ""); code != http.StatusForbidden {
		t.Errorf("playback exposed a file before the database committed: %d", code)
	}
	if recoverOnStartup {
		if n, err := RecoverCompletedExports(st, data); err == nil || n != 0 {
			t.Fatalf("startup while writes are blocked: %d (%v)", n, err)
		}
		if _, _, err := st.RecoverStaleStatus(); err != nil {
			t.Fatal(err)
		}
		if s.shouldDeleteCleanupFile(diskstat.CategoryExport, output) {
			t.Fatal("manual cleanup would remove a completed file whose registration needs retry")
		}
	}
	if _, err := st.Exec(`DROP TRIGGER block_export_finish`); err != nil {
		t.Fatal(err)
	}
	if recoverOnStartup {
		partial, err := st.CreateExport(p.ID, "", "{}", "running")
		if err != nil {
			t.Fatal(err)
		}
		partialPath := filepath.Join(data, "export", filepath.Base(exportPlaybackURL(partial.ID)))
		s1Write(t, partialPath, "never completed")
		if n, err := RecoverCompletedExports(st, data); err != nil || n != 1 {
			t.Fatalf("startup must register exactly the proved complete export: %d (%v)", n, err)
		}
		if _, _, err := st.RecoverStaleStatus(); err != nil {
			t.Fatal(err)
		}
		if other, err := st.GetExport(partial.ID); err != nil || other == nil || other.Status != "failed" || other.File != "" {
			t.Errorf("unproved partial export was registered: %+v (%v)", other, err)
		}
		if _, err := os.Stat(partialPath); err != nil {
			t.Errorf("startup must not remove an unproved file: %v", err)
		}
		s.mu.Lock()
		s.exports[p.ID] = nil // startup has no cached status
		s.mu.Unlock()
		_, body := historyRequest(t, client, http.MethodGet, fmt.Sprintf("%s/api/projects/%d/exports", srv.URL, p.ID), "")
		var inventory struct{ Exports []store.Export }
		if err := json.Unmarshal(body, &inventory); err != nil || len(inventory.Exports) != 2 || inventory.Exports[1].Status != "done" {
			t.Errorf("recovered export absent from history: %s", body)
		}
	} else {
		code, body = historyRequest(t, client, http.MethodGet, endpoint, "")
		var after expState
		if code != http.StatusOK || json.Unmarshal(body, &after) != nil || after.Status != "done" || after.File != file {
			t.Errorf("status failed to register the completed export after recovery: %d %s", code, body)
		}
	}
	row, err := st.GetExport(accepted.ExportID)
	if err != nil || row == nil || row.Status != "done" || row.File != file {
		t.Errorf("database did not retain the recovered export: %+v (%v)", row, err)
	}
	if code, payload := historyRequest(t, client, http.MethodGet, srv.URL+file, ""); code != http.StatusOK || len(payload) == 0 {
		t.Errorf("registered export is not playable: %d (%d bytes)", code, len(payload))
	}
}
