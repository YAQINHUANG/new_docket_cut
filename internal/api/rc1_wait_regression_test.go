package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"videoeditor/internal/jobs"
	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestImportProcessingCountsReadsButNotWaitingForReadSlot(t *testing.T) {
	for _, tc := range []struct {
		name     string
		wait     time.Duration
		read     time.Duration
		wantDone string
	}{
		{"wait for a read slot", 31 * time.Minute, time.Minute, "ready"},
		{"slow read of twenty minute source", 0, 31 * time.Minute, "ready"},
		{"eighty minutes spent reading", 0, 80 * time.Minute, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, bin := range []string{"ffmpeg", "ffprobe"} {
				if _, err := exec.LookPath(bin); err != nil {
					t.Skipf("requires %s", bin)
				}
			}
			synctest.Test(t, func(t *testing.T) {
				var run func()
				st, s, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, func(_ int64, job func()) error {
					run = job
					return nil
				})
				defer closeServer()
				s.d.FFmpegBin, s.d.FFprobe = "ffmpeg", "ffprobe"
				long := filepath.Join(s.d.DataDir, "twenty-minutes.mp4")
				s3FFmpeg(t, "-f", "lavfi", "-i", "color=s=32x32:r=1/1200:d=1200", "-frames:v", "1", "-c:v", "libx264", "-threads:v", "1", long)
				duration, err := media.ProbeDuration(t.Context(), "ffprobe", long)
				if err != nil || duration != 1200 {
					t.Fatalf("fixture duration = %v (%v)", duration, err)
				}
				// Use the same real one-frame video for the encoder, without making it
				// synthesize 20 minutes of 720p frames in a virtual-time test.
				s.d.ProbeFn = func(ctx context.Context, ffprobe, path string) (media.Meta, error) {
					meta, err := media.Probe(ctx, ffprobe, path)
					meta.Fps = 1
					return meta, err
				}
				readResult := make(chan time.Duration, 1)
				s.d.ContentHashFileFn = func(ctx context.Context, f *os.File) (string, error) {
					start := time.Now()
					timer := time.NewTimer(tc.read + time.Millisecond)
					defer timer.Stop()
					select {
					case <-ctx.Done():
						readResult <- time.Since(start)
						return "", ctx.Err()
					case <-timer.C:
						return media.ContentHashFileContext(ctx, f)
					}
				}
				if tc.wait > 0 {
					firstSlot, err := s.acquireImportContentHashSlot(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					for range importContentHashConcurrency - 1 {
						release, err := s.acquireImportContentHashSlot(t.Context())
						if err != nil {
							t.Fatal(err)
						}
						defer release()
					}
					released := make(chan struct{})
					go func() { time.Sleep(tc.wait); firstSlot(); close(released) }()
					defer func() { <-released }()
				}
				req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/import", pid), strings.NewReader(fmt.Sprintf(`{"path":%q}`, long)))
				req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, req)
				var source store.Source
				if response.Code != http.StatusAccepted || json.Unmarshal(response.Body.Bytes(), &source) != nil || source.ID <= 0 || run == nil {
					t.Fatalf("import must be accepted: %d %s", response.Code, response.Body)
				}
				finished := make(chan struct{})
				go func() { defer close(finished); run() }()
				time.Sleep(minImportProcessingTime + time.Second)
				synctest.Wait()
				if row, err := st.GetSource(source.ID); err != nil || row.Status != "pending" {
					t.Errorf("after 30 minutes import must remain pending: %+v (%v)", row, err)
				}
				<-finished
				if row, err := st.GetSource(source.ID); err != nil || row.Status != tc.wantDone {
					t.Errorf("final import state = %+v (%v), want %s", row, err, tc.wantDone)
				}
				if tc.wantDone == "failed" {
					select {
					case elapsed := <-readResult:
						if elapsed != 80*time.Minute {
							t.Errorf("read ran for %s, want 80 minutes", elapsed)
						}
					default:
						t.Error("timeout did not cancel the file read")
					}
				}
			})
		})
	}
}

func TestBatchImportWaitsForReadSlotsWithoutUsingProcessingBudget(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	fixture := filepath.Join(t.TempDir(), "sample.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=s=32x32:r=30:d=0.2", "-c:v", "libx264", "-threads:v", "1", fixture)
	payload, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		st, s, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, nil)
		defer closeServer()
		s.d.FFmpegBin, s.d.FFprobe = "ffmpeg", "ffprobe"
		s.d.Jobs = jobs.New(2, func(jobs.Job) {})
		defer s.d.Jobs.Close()
		var releaseSlots []func()
		for range importContentHashConcurrency {
			release, err := s.acquireImportContentHashSlot(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			releaseSlots = append(releaseSlots, release)
		}
		defer func() {
			for _, release := range releaseSlots {
				release()
			}
		}()
		var paths []string
		for i := range 12 {
			name := filepath.Join(s.d.DataDir, fmt.Sprintf("source-%02d.mp4", i))
			// Giving each valid MP4 a distinct trailing byte avoids content deduplication.
			if err := os.WriteFile(name, append(payload, byte(i)), 0o600); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, name)
		}
		body, err := json.Marshal(map[string][]string{"paths": paths})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/import-batch", pid), strings.NewReader(string(body)))
		req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != http.StatusAccepted {
			t.Fatalf("batch import = %d %s", response.Code, response.Body)
		}
		check := func(want string) {
			rows, err := st.ListSources(pid)
			if err != nil || len(rows) != len(paths) {
				t.Fatalf("batch has %d sources (%v), want %d", len(rows), err, len(paths))
			}
			for _, row := range rows {
				if row.Status != want {
					t.Errorf("source %d is %s, want %s", row.ID, row.Status, want)
				}
			}
		}
		time.Sleep(31 * time.Minute)
		synctest.Wait()
		check("pending")
		for _, release := range releaseSlots {
			release()
		}
		releaseSlots = nil
		s.WaitImports()
		check("ready")
	})
}

func TestRelinkReportsBusyWithStagingLockHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, s, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, nil)
		defer closeServer()
		path := filepath.Join(s.d.DataDir, "original.mp4")
		s1Write(t, path, "original source")
		src, err := st.CreateSource(pid, path)
		if err != nil {
			t.Fatal(err)
		}
		release, err := acquireStagingProcessLock(t.Context(), s.d.DataDir)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/%d/relink", pid, src.ID), strings.NewReader(fmt.Sprintf(`{"new_path":%q}`, path)))
		req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "繁忙，请稍后重试") ||
			!strings.Contains(response.Body.String(), `"code":"staging_busy"`) {
			t.Errorf("relink should report a retryable busy status: %d %s", response.Code, response.Body)
		}
	})
}

func TestReversePreviewReportsBusyWithStagingLockHeld(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		st, s, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, nil)
		defer closeServer()
		s.d.FFmpegBin, s.d.FFprobe = "ffmpeg", "ffprobe"
		path := filepath.Join(s.d.DataDir, "proxy.mp4")
		s3FFmpeg(t, "-f", "lavfi", "-i", "color=s=32x32:r=30:d=1", "-c:v", "libx264", "-threads:v", "1", path)
		src, err := st.CreateSource(pid, path)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: path, Fps: 30, DurationSec: 1, Status: "ready"}); err != nil {
			t.Fatal(err)
		}
		clip, err := st.AppendClipWithFPS(pid, src.ID, 0, 30, 30)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.Exec("UPDATE clips SET reverse=1 WHERE id=?", clip.ID); err != nil {
			t.Fatal(err)
		}
		release, err := acquireStagingProcessLock(t.Context(), s.d.DataDir)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/clips/%d/reverse-preview", pid, clip.ID), nil)
		req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "繁忙，请稍后重试") ||
			!strings.Contains(response.Body.String(), `"code":"staging_busy"`) {
			t.Errorf("reverse preview should report a retryable busy status: %d %s", response.Code, response.Body)
		}
	})
}

func TestAcceptedExportWaitsForStagingLockAndCanCancel(t *testing.T) {
	for _, cancelWaiting := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%t", cancelWaiting), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &server{d: Deps{DataDir: canonicalTransferTempDir(t)}}
				s.exportFreeBytes = func(string) (int64, error) { return 1 << 20, nil }
				path := filepath.Join(s.d.DataDir, "source.mp4")
				s1Write(t, path, "source snapshot")
				release, err := acquireStagingProcessLock(t.Context(), s.d.DataDir)
				if err != nil {
					t.Fatal(err)
				}
				defer release()
				cancelCh := make(chan struct{})
				ctx, cancel := contextWithExportCancel(t.Context(), cancelCh)
				defer cancel()
				result := make(chan error, 1)
				go func() {
					_, cleanup, err := s.stageExportSources(ctx, cancelCh, []*store.Source{{ID: 1, Path: path}}, []media.ExportClipV2{{SrcPath: path}}, 1)
					cleanup()
					result <- err
				}()
				time.Sleep(31 * time.Second)
				select {
				case err := <-result:
					t.Fatalf("export stopped waiting after 30 seconds: %v", err)
				default:
				}
				if cancelWaiting {
					close(cancelCh)
					if err := <-result; !errors.Is(err, context.Canceled) {
						t.Errorf("cancelling a waiting export returned %v", err)
					}
				} else {
					release()
					if err := <-result; err != nil {
						t.Errorf("export could not continue after lock release: %v", err)
					}
				}
			})
		})
	}
}
