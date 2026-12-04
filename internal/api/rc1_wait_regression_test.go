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
	if testing.Short() {
		t.Skip("long-input processing budgets run in the long-media job")
	}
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

func TestRelinkPassesConfirmedDurationToProxyTask(t *testing.T) {
	if testing.Short() {
		t.Skip("a twenty-minute relink runs in the long-media job")
	}
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	for _, wantTime := range []time.Duration{29 * time.Minute, 31 * time.Minute, 81 * time.Minute} {
		t.Run(wantTime.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var run func()
				st, s, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, func(_ int64, job func()) error {
					run = job
					return nil
				})
				defer closeServer()
				s.d.FFmpegBin, s.d.FFprobe = "ffmpeg", "ffprobe"
				path := filepath.Join(s.d.DataDir, "relinked.mp4")
				s3FFmpeg(t, "-f", "lavfi", "-i", "color=s=32x32:r=1/1200:d=1200", "-frames:v", "1", "-c:v", "libx264", "-threads:v", "1", path)
				content, err := media.ContentHash(path)
				if err != nil {
					t.Fatal(err)
				}
				src, err := st.CreateSource(pid, filepath.Join(s.d.DataDir, "previous.mp4"))
				if err != nil {
					t.Fatal(err)
				}
				if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{ContentHash: content, Status: "missing", DurationSec: 1200}); err != nil {
					t.Fatal(err)
				}
				var probes int
				var elapsed time.Duration
				s.d.ProbeFn = func(ctx context.Context, ffprobe, path string) (media.Meta, error) {
					probes++
					if probes == 2 {
						started := time.Now()
						timer := time.NewTimer(wantTime)
						defer timer.Stop()
						select {
						case <-ctx.Done():
							elapsed = time.Since(started)
							return media.Meta{}, ctx.Err()
						case <-timer.C:
							elapsed = time.Since(started)
						}
					}
					meta, err := media.Probe(ctx, ffprobe, path)
					meta.Fps = 1
					return meta, err
				}
				req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/%d/relink", pid, src.ID), strings.NewReader(fmt.Sprintf(`{"new_path":%q}`, path)))
				req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, req)
				if response.Code != http.StatusOK || run == nil {
					t.Fatalf("relink = %d %s", response.Code, response.Body)
				}
				updated, err := st.GetSource(src.ID)
				if err != nil || updated.Status != "pending" || updated.DurationSec != 1200 {
					t.Errorf("relink did not register confirmed duration: %+v (%v)", updated, err)
				}
				run()
				wantStatus := "ready"
				if wantTime > 80*time.Minute {
					wantStatus = "failed"
				}
				current, err := st.GetSource(src.ID)
				if err != nil || current.Status != wantStatus || current.DurationSec != 1200 || elapsed != min(wantTime, 80*time.Minute) {
					t.Errorf("task processed for %v; source = %+v (%v), want %s at %v", elapsed, current, err, wantStatus, min(wantTime, 80*time.Minute))
				}
			})
		})
	}
}

func TestRepeatImportKeepsVerifiedDurationWhenFastProbeFails(t *testing.T) {
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("requires %s", binary)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		st, s, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, nil)
		defer closeServer()
		s.d.FFprobe = ffprobeWithoutFormatDuration(t, s.d.DataDir)
		path := filepath.Join(s.d.DataDir, "previously-probed.mp4")
		s3FFmpeg(t, "-f", "lavfi", "-i", "color=s=32x32:r=1/1200:d=1200",
			"-frames:v", "1", "-c:v", "libx264", "-threads:v", "1", path)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		quick, err := media.QuickHash(path)
		if err != nil {
			t.Fatal(err)
		}
		content, err := media.ContentHash(path)
		if err != nil {
			t.Fatal(err)
		}
		original, err := st.CreateSourceWithQuickHash(pid, path, quick)
		if err != nil {
			t.Fatal(err)
		}
		meta := store.SourceMeta{Status: "ready", QuickHash: quick, ContentHash: content, DurationSec: 1200, FileSize: info.Size(), FileModTimeNS: info.ModTime().UnixNano()}
		if err := st.UpdateSourceMeta(original.ID, meta); err != nil {
			t.Fatal(err)
		}
		s.d.ContentHashFileFn = func(ctx context.Context, f *os.File) (string, error) {
			timer := time.NewTimer(31 * time.Minute)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-timer.C:
				return media.ContentHashFileContext(ctx, f)
			}
		}
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/import", pid), strings.NewReader(fmt.Sprintf(`{"path":%q}`, path)))
		req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != http.StatusAccepted {
			t.Fatalf("repeat import = %d %s", response.Code, response.Body)
		}
		s.WaitImports()
		rows, err := st.ListSources(pid)
		if err != nil || len(rows) != 1 || rows[0].ID != original.ID || rows[0].Status != "ready" || rows[0].DurationSec != 1200 {
			t.Errorf("repeat import must reuse the existing source after 31 minutes: %+v (%v)", rows, err)
		}
	})
}

func TestReplacementCannotKeepLongerSourceProcessingBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, s, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, nil)
		defer closeServer()
		s.d.FFprobe = filepath.Join(s.d.DataDir, "unavailable-ffprobe")
		path := filepath.Join(s.d.DataDir, "replaced.mp4")
		s1Write(t, path, "new short input")
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		quick, err := media.QuickHash(path)
		if err != nil {
			t.Fatal(err)
		}
		old := filepath.Join(s.d.DataDir, "previous.mp4")
		s1Write(t, old, "old long input")
		digest, err := media.ContentHash(old)
		if err != nil {
			t.Fatal(err)
		}
		original, err := st.CreateSourceWithQuickHash(pid, path, quick)
		if err != nil {
			t.Fatal(err)
		}
		// Model a replacement with the same quick samples, size and mtime.
		// Its full fingerprint is different from the stored 21:40 source.
		if err := st.UpdateSourceMeta(original.ID, store.SourceMeta{Status: "ready", QuickHash: quick,
			ContentHash: digest, DurationSec: 1300, FileSize: info.Size(), FileModTimeNS: info.ModTime().UnixNano()}); err != nil {
			t.Fatal(err)
		}
		var elapsed time.Duration
		s.d.ProbeFn = func(ctx context.Context, _, _ string) (media.Meta, error) {
			started := time.Now()
			<-ctx.Done()
			elapsed = time.Since(started)
			return media.Meta{}, ctx.Err()
		}
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/import", pid), strings.NewReader(fmt.Sprintf(`{"path":%q}`, path)))
		req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != http.StatusAccepted {
			t.Fatalf("replacement import = %d %s", response.Code, response.Body)
		}
		s.WaitImports()
		rows, err := st.ListSources(pid)
		if elapsed != 30*time.Minute || err != nil || len(rows) != 2 || rows[0].Status != "ready" ||
			rows[0].DurationSec != 1300 || rows[1].Status != "failed" {
			t.Errorf("replacement ran for %v, want 30 minutes with the existing record preserved: %+v (%v)", elapsed, rows, err)
		}
	})
}

func TestImportBudgetBeforeHashUsesTheCurrentVideoDuration(t *testing.T) {
	if testing.Short() {
		t.Skip("long-input replacement budgets run in the long-media job")
	}
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("requires %s", binary)
		}
	}
	for _, tc := range []struct {
		name       string
		duration   int
		short      bool
		wantStatus string
	}{
		{"short replacement", 325, true, "failed"},
		{"long video with legacy metadata", 1200, false, "ready"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				st, s, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, nil)
				defer closeServer()
				path := filepath.Join(s.d.DataDir, "original.mp4")
				s3FFmpeg(t, "-f", "lavfi", "-i", fmt.Sprintf("color=s=32x32:r=1/%d:d=%d", tc.duration, tc.duration),
					"-frames:v", "1", "-c:v", "libx264", "-threads:v", "1", path)
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				hash, err := media.QuickHash(path)
				if err != nil {
					t.Fatal(err)
				}
				existing, err := st.CreateSourceWithQuickHash(pid, path, hash)
				if err != nil {
					t.Fatal(err)
				}
				old := store.SourceMeta{Status: "ready", QuickHash: hash, DurationSec: 1200, FileSize: info.Size(), FileModTimeNS: info.ModTime().UnixNano()}
				if tc.short {
					old.DurationSec, old.ContentHash = 1300-1.0/30, strings.Repeat("b", 64)
				}
				if err := st.UpdateSourceMeta(existing.ID, old); err != nil {
					t.Fatal(err)
				}
				s.d.FFprobe, s.d.FFmpegBin = ffprobeWithoutFormatDuration(t, s.d.DataDir), "ffmpeg"
				var elapsed time.Duration
				s.d.ContentHashFileFn = func(ctx context.Context, file *os.File) (string, error) {
					started := time.Now()
					if tc.short {
						<-ctx.Done()
						elapsed = time.Since(started)
						return "", ctx.Err()
					}
					timer := time.NewTimer(31 * time.Minute)
					defer timer.Stop()
					select {
					case <-ctx.Done():
						elapsed = time.Since(started)
						return "", ctx.Err()
					case <-timer.C:
						elapsed = time.Since(started)
						return media.ContentHashFileContext(ctx, file)
					}
				}
				s.d.ProbeFn = func(ctx context.Context, _, snapshot string) (media.Meta, error) {
					meta, err := media.Probe(ctx, "ffprobe", snapshot)
					meta.Fps = 1
					return meta, err
				}
				req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/import", pid),
					strings.NewReader(fmt.Sprintf(`{"path":%q}`, path)))
				req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
				reply := httptest.NewRecorder()
				handler.ServeHTTP(reply, req)
				if reply.Code != http.StatusAccepted {
					t.Fatalf("import returned %d %s", reply.Code, reply.Body)
				}
				s.WaitImports()
				rows, err := st.ListSources(pid)
				wantTime := 31 * time.Minute
				if tc.short {
					wantTime = 30 * time.Minute
				}
				if err != nil || len(rows) != 2 || elapsed != wantTime || rows[1].Status != tc.wantStatus {
					t.Fatalf("read ran for %v, want %v with status %s: %+v (%v)", elapsed, wantTime, tc.wantStatus, rows, err)
				}
				if !tc.short {
					for _, proxy := range []string{rows[1].ProxyPath, rows[1].Proxy480} {
						if _, err := os.Stat(proxy); err != nil {
							t.Errorf("long video must produce both proxies: %v", err)
						}
					}
				}
			})
		})
	}
}

func ffprobeWithoutFormatDuration(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "ffprobe-no-format-duration")
	if err := os.WriteFile(path, []byte(`#!/bin/sh
case " $* " in *" format=duration "*) exit 1 ;; esac
exec ffprobe "$@"
`), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportHashBudgetSurvivesHeaderRetryAndLongAudio(t *testing.T) {
	for _, mode := range []string{"transient header error", "audio outlasts video"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "source.mp4")
			probe := "ffprobe"
			if mode == "transient header error" {
				s3FFmpeg(t, "-f", "lavfi", "-i", "color=s=32x32:r=1/1200:d=1200", "-frames:v", "1", "-c:v", "libx264", "-threads:v", "1", path)
				probe = filepath.Join(root, "ffprobe-first-error")
				script := `#!/bin/sh
first=$(dirname "$0")/probed-once
if [ ! -e "$first" ]; then touch "$first"; exit 1; fi
exec ffprobe "$@"
`
				if err := os.WriteFile(probe, []byte(script), 0o700); err != nil {
					t.Fatal(err)
				}
			} else {
				s3FFmpeg(t, "-f", "lavfi", "-i", "color=s=32x32:r=1:d=1", "-f", "lavfi", "-i", "anullsrc=r=8000:cl=mono:d=1200",
					"-c:v", "libx264", "-threads:v", "1", "-c:a", "aac", path)
			}
			digest, err := media.ContentHash(path)
			if err != nil {
				t.Fatal(err)
			}
			synctest.Test(t, func(t *testing.T) {
				s := &server{d: Deps{MediaRoots: []string{root}, FFprobe: probe}}
				input, err := s.openImportInput(path)
				if err != nil {
					t.Fatal(err)
				}
				defer input.close()
				input.useCandidateDuration(&store.Source{Path: path, FileSize: input.size,
					FileModTimeNS: input.modTime.UnixNano(), ContentHash: digest, DurationSec: 1200})
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				task := &importTask{processingLimit: minImportProcessingTime, cancelFunc: cancel}
				s.d.ContentHashFileFn = func(ctx context.Context, f *os.File) (string, error) {
					timer := time.NewTimer(31 * time.Minute)
					defer timer.Stop()
					select {
					case <-ctx.Done():
						return "", ctx.Err()
					case <-timer.C:
						return media.ContentHashFileContext(ctx, f)
					}
				}
				got, err := s.computeImportContentHashContext(ctx, input, task)
				if err != nil || got != digest || task.processingLimit != 80*time.Minute {
					t.Fatalf("a real 20-minute source must retain its 80-minute budget: %v (%v)", task.processingLimit, err)
				}
			})
		})
	}
}

func TestResentUploadUsesVerifiedDuration(t *testing.T) {
	if testing.Short() {
		t.Skip("a resent twenty-minute upload runs in the long-media job")
	}
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	for _, processing := range []time.Duration{29 * time.Minute, 31 * time.Minute, 81 * time.Minute} {
		t.Run(processing.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var run func()
				st, s, handler, project, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, func(_ int64, job func()) error {
					run = job
					return nil
				})
				defer closeServer()
				s.d.FFmpegBin, s.d.FFprobe = "ffmpeg", filepath.Join(s.d.DataDir, "unavailable-fast-probe")
				if err := os.WriteFile(s.d.FFprobe, []byte(`#!/bin/sh
case " $* " in *" format=duration "*) exit 1 ;; esac
exec ffprobe "$@"
`), 0o700); err != nil {
					t.Fatal(err)
				}
				uploads := filepath.Join(s.d.DataDir, "uploads")
				if err := os.Mkdir(uploads, 0o700); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(uploads, "source-ABCDEFGHIJKLMNOPQRSTUVWXYZ.mp4")
				s3FFmpeg(t, "-f", "lavfi", "-i", "color=s=32x32:r=1/1200:d=1200", "-frames:v", "1", "-c:v", "libx264", "-threads:v", "1", path)
				payload, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				digest, err := media.ContentHash(path)
				if err != nil {
					t.Fatal(err)
				}
				original, err := st.CreateUploadedSource(project, path, "长视频.mp4", digest)
				if err != nil {
					t.Fatal(err)
				}
				if err := st.UpdateSourceMeta(original.ID, store.SourceMeta{Status: "failed", ContentHash: digest, DurationSec: 1200}); err != nil {
					t.Fatal(err)
				}
				var elapsed time.Duration
				s.d.ProbeFn = func(ctx context.Context, _, snapshot string) (media.Meta, error) {
					started := time.Now()
					timer := time.NewTimer(processing)
					defer timer.Stop()
					select {
					case <-ctx.Done():
						elapsed = time.Since(started)
						return media.Meta{}, ctx.Err()
					case <-timer.C:
						elapsed = time.Since(started)
					}
					meta, err := media.Probe(ctx, "ffprobe", snapshot)
					meta.Fps = 1
					return meta, err
				}
				reply := httptest.NewRecorder()
				handler.ServeHTTP(reply, newUploadBoundaryRequest(t, project, token, payload))
				var accepted store.Source
				if reply.Code != http.StatusAccepted || json.Unmarshal(reply.Body.Bytes(), &accepted) != nil ||
					accepted.ID != original.ID || run == nil {
					t.Fatalf("retry must reuse the verified source: %d %s", reply.Code, reply.Body)
				}
				run()
				want := "ready"
				if processing > 80*time.Minute {
					want = "failed"
				}
				rows, err := st.ListSources(project)
				if err != nil || len(rows) != 1 || rows[0].ID != original.ID || rows[0].Status != want || rows[0].DurationSec != 1200 ||
					elapsed != min(processing, 80*time.Minute) {
					t.Errorf("retry processed for %v, rows=%+v (%v), want %s after %v", elapsed, rows, err, want, min(processing, 80*time.Minute))
				}
			})
		})
	}
}

func TestBatchImportWaitsForReadSlotsWithoutUsingProcessingBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("a twelve-file import runs in the long-media job")
	}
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
