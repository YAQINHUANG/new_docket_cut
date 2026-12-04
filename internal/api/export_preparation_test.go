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
	return reversePreparationFixtureForSeconds(t, 3)
}

func reversePreparationFixtureForSeconds(t *testing.T, seconds int) (*server, *store.Store, *http.Client, string, string) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	data := canonicalTransferTempDir(t)
	path := filepath.Join(data, "reversed-source.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", fmt.Sprintf("testsrc2=s=640x360:r=30:d=%d,noise=alls=100:allf=t+u", seconds),
		"-f", "lavfi", "-i", fmt.Sprintf("sine=d=%d", seconds), "-c:v", "libx264", "-threads:v", "2", "-preset", "ultrafast", "-c:a", "aac", path)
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
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", ContentHash: digest, Width: 640, Height: 360, Fps: 30, DurationSec: float64(seconds), HasAudio: &audio}); err != nil {
		t.Fatal(err)
	}
	clip, err := st.AppendClipWithFPS(p.ID, src.ID, 0, seconds*30, 30)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Exec("UPDATE clips SET reverse=1 WHERE id=?", clip.ID); err != nil {
		t.Fatal(err)
	}
	return s, st, historyTestClient(t, srv), srv.URL, fmt.Sprintf("%s/api/projects/%d/export", srv.URL, p.ID)
}

func TestReverseExportForwardPiecesFitCheckedSpace(t *testing.T) {
	if testing.Short() {
		t.Skip("15-second reverse under constrained storage runs in the long-media job")
	}
	s, st, client, _, url := reversePreparationFixtureForSeconds(t, 15)
	const available = 175 << 20
	var peakForward int64
	s.exportFreeBytes = func(data string) (int64, error) {
		files, err := filepath.Glob(filepath.Join(data, "export-staging", "*", "reverse-*", "*"))
		if err != nil {
			return 0, err
		}
		var total, forward int64
		for _, path := range files {
			info, err := os.Stat(path)
			if err != nil {
				return 0, err
			}
			total += info.Size()
			if strings.HasPrefix(info.Name(), "forward") {
				forward += info.Size()
			}
		}
		peakForward = max(peakForward, forward)
		return max(0, available-total), nil
	}
	id := startPreparationExport(t, client, url)
	if !s.WaitBackgroundTimeout(30 * time.Second) {
		t.Fatal("reverse export did not finish")
	}
	if peakForward > available {
		t.Errorf("forward intermediates reached %d bytes, exceeding the checked %d bytes", peakForward, available)
	}
	if row, err := st.GetExport(id); err != nil || row.Status != "failed" || row.ErrorCode != ExportErrSpace || row.File != "" {
		t.Errorf("limited-space export = %+v (%v)", row, err)
	}
	s.exportFreeBytes = func(string) (int64, error) { return 512 << 20, nil }
	id = startPreparationExport(t, client, url)
	if !s.WaitBackgroundTimeout(45 * time.Second) {
		t.Fatal("reverse export retry did not finish")
	}
	row, err := st.GetExport(id)
	if err != nil || row.Status != "done" {
		t.Fatalf("retry = %+v (%v)", row, err)
	}
	meta, err := media.Probe(t.Context(), "ffprobe", filepath.Join(s.d.DataDir, "export", filepath.Base(row.File)))
	if err != nil || meta.FrameCount != 450 || !meta.HasAudio || meta.DurationSec < 14.99 || meta.DurationSec > 15.05 {
		t.Errorf("15-second output = %+v (%v)", meta, err)
	}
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
				forward, forwardErr := filepath.Glob(filepath.Join(data, "export-staging", "*", "reverse-*", "forward-*.mkv"))
				if forwardErr != nil {
					return 0, forwardErr
				}
				if len(pieces) > 0 && len(forward) == 0 {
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

func TestReverseExportChecksBeforeWritingReversedPieces(t *testing.T) {
	s, st, client, _, url := reversePreparationFixture(t)
	checkedBeforePiece := false
	s.exportFreeBytes = func(data string) (int64, error) {
		forward, err := filepath.Glob(filepath.Join(data, "export-staging", "*", "reverse-*", "forward-*.mkv"))
		if len(forward) > 0 {
			checkedBeforePiece = true
			return 1 << 20, err
		}
		return 55 << 20, err
	}
	id := startPreparationExport(t, client, url)
	if !s.WaitBackgroundTimeout(30 * time.Second) {
		t.Fatal("export did not finish")
	}
	if row, err := st.GetExport(id); err != nil || row == nil || row.Status != "failed" || row.ErrorCode != ExportErrSpace || row.File != "" || !checkedBeforePiece {
		t.Errorf("space shortage must be detected before writing a reverse piece: %+v (checked=%t, err=%v)", row, checkedBeforePiece, err)
	}
}

func TestReverseExportReportsActualDiskFull(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("requires /dev/full")
	}
	s, st, client, _, url := reversePreparationFixture(t)
	realFFmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NDC_TEST_REAL_FFMPEG", realFFmpeg)
	wrapper := filepath.Join(s.d.DataDir, "ffmpeg-full")
	if err := os.WriteFile(wrapper, []byte(`#!/bin/sh
for output do :; done
case "$output" in
    */reversed-*.mov)
        exec "$NDC_TEST_REAL_FFMPEG" -nostdin -y -hide_banner -loglevel error -f lavfi \
            -i color=s=32x32:d=0.25 -c:v libx264 -f mpegts /dev/full
        ;;
esac
exec "$NDC_TEST_REAL_FFMPEG" "$@"
`), 0o700); err != nil {
		t.Fatal(err)
	}
	s.d.FFmpegBin = wrapper
	s.exportFreeBytes = func(string) (int64, error) { return 250 << 20, nil }
	id := startPreparationExport(t, client, url)
	if !s.WaitBackgroundTimeout(30 * time.Second) {
		t.Fatal("export did not finish")
	}
	code, body := historyRequest(t, client, http.MethodGet, url, "")
	var state expState
	if code != http.StatusOK || json.Unmarshal(body, &state) != nil || state.Status != "failed" ||
		state.ErrorCode != ExportErrSpace || !strings.Contains(state.ErrorMessage, "剩余空间不足") || state.File != "" {
		t.Errorf("expected disk-full error from FFmpeg: %d %s", code, body)
	}
	if row, err := st.GetExport(id); err != nil || row == nil || row.File != "" {
		t.Errorf("must not publish partial results: %+v (%v)", row, err)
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
