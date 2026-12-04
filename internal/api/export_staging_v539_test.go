package api

import (
	"context"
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

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestExportReportsInsufficientSpaceBeforePreparation(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires FFmpeg")
	}
	for _, reverse := range []bool{false, true} {
		name := "before snapshot"
		if reverse {
			name = "before reverse"
		}
		t.Run(name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			path := filepath.Join(data, "source.mp4")
			s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=1", "-c:v", "libx264", "-threads:v", "1", path)
			s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
			var checks int
			s.exportFreeBytes = func(string) (int64, error) {
				checks++
				if reverse && checks == 1 {
					return 100 << 20, nil
				}
				return 0, nil
			}
			client := historyTestClient(t, srv)
			p, err := st.CreateProject("导出磁盘不足")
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
			audio := false
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", ContentHash: digest, Width: 160, Height: 90, Fps: 30, DurationSec: 1, HasAudio: &audio}); err != nil {
				t.Fatal(err)
			}
			clip, err := st.AppendClipWithFPS(p.ID, src.ID, 0, 30, 30)
			if err != nil {
				t.Fatal(err)
			}
			if reverse {
				if _, err := st.Exec("UPDATE clips SET reverse=1 WHERE id=?", clip.ID); err != nil {
					t.Fatal(err)
				}
			}
			url := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, p.ID)
			code, body := historyRequest(t, client, http.MethodPost, url, `{"resolution":"720p"}`)
			if code != http.StatusAccepted || !s.WaitBackgroundTimeout(15*time.Second) {
				t.Fatalf("start export: %d %s", code, body)
			}
			var state expState
			code, body = historyRequest(t, client, http.MethodGet, url, "")
			if code != http.StatusOK || json.Unmarshal(body, &state) != nil || state.Status != "failed" ||
				state.ErrorCode != "insufficient_space" || !strings.Contains(state.ErrorMessage, "剩余空间不足") || state.File != "" {
				t.Fatalf("space error: %d %s (disk checks %d)", code, body, checks)
			}
		})
	}
}

func TestStageExportSourcesKeepsSnapshotAfterSourceMutation(t *testing.T) {
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "source.mp4")
	original := []byte("stable-export-source")
	if err := os.WriteFile(sourcePath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	contentHash, err := media.ContentHash(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{d: Deps{DataDir: tmp}}
	sources := []*store.Source{{ID: 1, Path: sourcePath, ContentHash: contentHash}}
	ec := []media.ExportClipV2{{SrcPath: sourcePath}}

	_, cleanup, err := s.stageExportSources(context.Background(), make(chan struct{}), sources, ec, 1)
	if err != nil {
		t.Fatalf("stage export source: %v", err)
	}
	defer cleanup()
	if ec[0].SrcPath == sourcePath {
		t.Fatal("staging must replace the original source path")
	}
	if got, err := os.ReadFile(ec[0].SrcPath); err != nil || string(got) != string(original) {
		t.Fatalf("staged content mismatch: err=%v got=%q", err, got)
	}
	if err := os.WriteFile(sourcePath, []byte("mutated-after-stage"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(ec[0].SrcPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatalf("staged source changed with original: got=%q", got)
	}
}

func TestStageExportSourcesRejectsCancelledTask(t *testing.T) {
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "source.mp4")
	if err := os.WriteFile(sourcePath, []byte("cancelled-export-source"), 0o644); err != nil {
		t.Fatal(err)
	}
	cancelCh := make(chan struct{})
	close(cancelCh)
	s := &server{d: Deps{DataDir: tmp}}
	ec := []media.ExportClipV2{{SrcPath: sourcePath}}
	_, _, err := s.stageExportSources(context.Background(), cancelCh, []*store.Source{{ID: 1, Path: sourcePath}}, ec, 1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestStageExportSourcesRejectsTruncatedLegacyRecording(t *testing.T) {
	data := t.TempDir()
	sourcePath := filepath.Join(data, "recording.mp4")
	s1Write(t, sourcePath, "first part and remainder of recording")
	s := &server{d: Deps{DataDir: data}}
	s.exportFreeBytes = func(string) (int64, error) {
		return 1 << 30, os.Truncate(sourcePath, int64(len("first part")))
	}
	clip := []media.ExportClipV2{{SrcPath: sourcePath}}
	_, cleanup, err := s.stageExportSources(t.Context(), nil, []*store.Source{{ID: 1, Path: sourcePath}}, clip, 1)
	defer cleanup()
	if err == nil || clip[0].SrcPath != sourcePath {
		t.Errorf("truncated source must not be handed off for export: %v, %q", err, clip[0].SrcPath)
	}
	matches, err := filepath.Glob(filepath.Join(data, "export-staging", "*", snapshotReceiptName))
	if err != nil || len(matches) != 0 {
		t.Errorf("truncated recording was registered as a complete snapshot: %v (%v)", matches, err)
	}
}

func TestStageExportSourcesRejectsChangedRawContent(t *testing.T) {
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "source.mp4")
	if err := os.WriteFile(sourcePath, []byte("original-export-source"), 0o644); err != nil {
		t.Fatal(err)
	}
	expectedHash, err := media.ContentHash(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	quickHash, err := media.QuickHash(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, []byte("changed-export-source"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &server{d: Deps{DataDir: tmp}}
	ec := []media.ExportClipV2{{SrcPath: sourcePath}}
	_, _, err = s.stageExportSources(context.Background(), make(chan struct{}), []*store.Source{{ID: 1, Path: sourcePath, ContentHash: expectedHash}}, ec, 1)
	if err == nil || !strings.Contains(err.Error(), "changed while staging") {
		t.Fatalf("want changed-content error, got %v", err)
	}
	ec = []media.ExportClipV2{{SrcPath: sourcePath}}
	_, cleanup, err := s.stageExportSources(context.Background(), make(chan struct{}), []*store.Source{{ID: 1, Path: sourcePath, QuickHash: quickHash}}, ec, 2)
	defer cleanup()
	if err == nil {
		t.Error("legacy original changed before staging was accepted for encoding")
	}
}
