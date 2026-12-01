package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func reversePreparationFixture(t *testing.T) (*server, *store.Store, *http.Client, string, string) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	data := canonicalTransferTempDir(t)
	path := filepath.Join(data, "reversed-source.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "testsrc2=s=640x360:r=30:d=3,noise=alls=100:allf=t+u",
		"-f", "lavfi", "-i", "sine=d=3", "-c:v", "libx264", "-threads:v", "2", "-preset", "ultrafast", "-c:a", "aac", path)
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
	p, err := st.CreateProject("倒放导出准备")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(p.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := media.ContentHash(path)
	if err != nil {
		t.Fatal(err)
	}
	audio := true
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", ContentHash: digest, Width: 640, Height: 360, Fps: 30, DurationSec: 3, HasAudio: &audio}); err != nil {
		t.Fatal(err)
	}
	clip, err := st.AppendClipWithFPS(p.ID, src.ID, 0, 90, 30)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Exec("UPDATE clips SET reverse=1 WHERE id=?", clip.ID); err != nil {
		t.Fatal(err)
	}
	return s, st, historyTestClient(t, srv), srv.URL, fmt.Sprintf("%s/api/projects/%d/export", srv.URL, p.ID)
}

func startPreparationExport(t *testing.T, client *http.Client, url string) int64 {
	t.Helper()
	code, body := historyRequest(t, client, http.MethodPost, url, `{"resolution":"720p"}`)
	var started expState
	if code != http.StatusAccepted || json.Unmarshal(body, &started) != nil || started.ExportID <= 0 {
		t.Fatalf("start export: %d %s", code, body)
	}
	return started.ExportID
}

func TestReverseExportChecksSpaceForOverlappingFiles(t *testing.T) {
	for _, beforeMerge := range []bool{false, true} {
		t.Run(fmt.Sprintf("before_merge=%t", beforeMerge), func(t *testing.T) {
			s, st, client, _, url := reversePreparationFixture(t)
			seenReversedPieces := false
			s.exportFreeBytes = func(data string) (int64, error) {
				if !beforeMerge {
					return 40 << 20, nil
				}
				pieces, err := filepath.Glob(filepath.Join(data, "export-staging", "*", "reverse-*", "reversed-*.mov"))
				if len(pieces) > 0 {
					seenReversedPieces = true
					return 1 << 20, err
				}
				return 250 << 20, err
			}
			id := startPreparationExport(t, client, url)
			if !s.WaitBackgroundTimeout(30 * time.Second) {
				t.Fatal("export did not finish")
			}
			code, body := historyRequest(t, client, http.MethodGet, url, "")
			var state expState
			if code != http.StatusOK || json.Unmarshal(body, &state) != nil || state.Status != "failed" ||
				state.ErrorCode != ExportErrSpace || !strings.Contains(state.ErrorMessage, "剩余空间不足") || state.File != "" {
				t.Errorf("expected space error and no playable result: %d %s", code, body)
			}
			if beforeMerge && !seenReversedPieces {
				t.Error("the merge space check must observe the encoded reverse pieces")
			}
			row, err := st.GetExport(id)
			if err != nil || row == nil || row.File != "" {
				t.Errorf("must not register a file: %+v (%v)", row, err)
			}
			if _, err := os.Lstat(filepath.Join(s.d.DataDir, "export", fmt.Sprintf("%d.mp4", id))); !os.IsNotExist(err) {
				t.Errorf("failed export left a file at the published path: %v", err)
			}
		})
	}
}

func TestExportCancellationWinsOverLateSpaceResult(t *testing.T) {
	s, st, client, base, url := reversePreparationFixture(t)
	checking := make(chan struct{})
	resume := make(chan struct{})
	release := sync.OnceFunc(func() { close(resume) })
	t.Cleanup(release)
	var calls int
	s.exportFreeBytes = func(string) (int64, error) {
		calls++
		if calls == 2 {
			close(checking)
			<-resume
			return 0, nil
		}
		return 250 << 20, nil
	}
	id := startPreparationExport(t, client, url)
	select {
	case <-checking:
	case <-time.After(10 * time.Second):
		t.Fatal("the reverse space check did not start")
	}
	code, body := historyRequest(t, client, http.MethodPost, fmt.Sprintf("%s/api/exports/%d/cancel", base, id), "")
	if code != http.StatusOK {
		t.Fatalf("cancel export: %d %s", code, body)
	}
	release()
	if !s.WaitBackgroundTimeout(15 * time.Second) {
		t.Fatal("cancelled export did not exit")
	}
	code, body = historyRequest(t, client, http.MethodGet, url, "")
	var state expState
	if code != http.StatusOK || json.Unmarshal(body, &state) != nil || state.Status != "cancelled" || state.ErrorCode != ExportErrCancelled || state.File != "" {
		t.Errorf("late space result changed cancellation: %d %s", code, body)
	}
	if row, err := st.GetExport(id); err != nil || row == nil || row.Status != "cancelled" || row.File != "" {
		t.Errorf("cancelled terminal state must be durable: %+v (%v)", row, err)
	}
}
