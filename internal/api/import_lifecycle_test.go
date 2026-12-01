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
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

type controlledImportDeadline struct {
	context.Context
	expired <-chan struct{}
}

func TestImportUsesConfirmedShorterDuration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		task := &importTask{ctx: ctx, cancelFunc: cancel, processingStarted: time.Now(), processingLimit: importProcessingLimit(1300)}
		task.processingTimer = time.AfterFunc(task.processingLimit, func() { cancel(context.DeadlineExceeded) })
		defer task.processingTimer.Stop()
		time.Sleep(8 * time.Minute)
		task.setProcessingDuration(1)
		<-ctx.Done()
		if elapsed := time.Since(task.processingStarted); elapsed != 30*time.Minute {
			t.Errorf("confirmed short input processing stopped at %v, want 30 minutes", elapsed)
		}
	})
}

func TestImportCanWaitInQueueBeyondThirtyMinutes(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "queue.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	project, err := st.CreateProject("排队素材")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(project.ID, "queued.mp4")
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		var run func()
		s := &server{d: Deps{Store: st, ScheduleImportFn: func(_ int64, queued func()) error {
			run = queued
			return nil
		}}}
		processed := false
		if err := s.scheduleSourceImport(src, nil, func(task *importTask) {
			if task.ctx.Err() != nil {
				return
			}
			task.setProcessingDuration(15 * 60) // a 15-minute source gets one hour
			time.Sleep(59 * time.Minute)
			if task.ctx.Err() != nil {
				t.Error("a 15-minute source must get one hour of processing time")
			}
			<-task.ctx.Done()
			if !errors.Is(context.Cause(task.ctx), context.DeadlineExceeded) || time.Since(task.processingStarted) != time.Hour {
				t.Error("processing deadline must stop at four times the media duration")
			}
			processed = true
		}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(31 * time.Minute)
		synctest.Wait()
		run()
		if !processed {
			t.Fatal("an import that waited 31 minutes must still start processing")
		}
	})
}

func TestImportCanWaitForArtifactGateBeyondThirtyMinutes(t *testing.T) {
	data := canonicalTransferTempDir(t)
	st, err := store.Open(filepath.Join(data, "queue.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	project, err := st.CreateProject("等待转码锁的第二段素材")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(project.ID, "queued.mp4")
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		finished := make(chan struct{})
		var probed bool
		s := &server{d: Deps{Store: st, DataDir: data,
			ScheduleImportFn: func(_ int64, run func()) error {
				go func() { defer close(finished); run() }()
				return nil
			},
			ProbeFn: func(ctx context.Context, _, _ string) (media.Meta, error) {
				probed = ctx.Err() == nil
				return media.Meta{}, errors.New("探测已执行，结束测试任务")
			},
		}}
		if err := s.importArtifactMu.LockContext(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := s.scheduleSourceImport(src, nil, func(task *importTask) {
			s.processImportWithContentHashTask(task, src, src.Path, "", "", project.ID, nil)
		}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		time.Sleep(31 * time.Minute)
		synctest.Wait()
		select {
		case <-finished:
			t.Error("等待另一段素材转码的时间不能耗尽处理时限")
		default:
		}
		s.importArtifactMu.Unlock()
		<-finished
		if !probed {
			t.Error("取得转码锁后，第二段素材应执行媒体探测")
		}
	})
}

func TestAcceptedUploadWaitsForSnapshotLock(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	path := filepath.Join(t.TempDir(), "upload.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=1", "-c:v", "libx264", "-threads:v", "1", path)
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, cancelWaiting := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%t", cancelWaiting), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var run func()
				st, s, handler, pid, token, closeServer := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{}, func(_ int64, job func()) error {
					run = job
					return nil
				})
				defer closeServer()
				s.d.FFmpegBin, s.d.FFprobe = "ffmpeg", "ffprobe"
				var probes atomic.Int32
				s.d.ProbeFn = func(ctx context.Context, ffprobe, path string) (media.Meta, error) {
					probes.Add(1)
					return media.Probe(ctx, ffprobe, path)
				}
				release, err := acquireStagingProcessLock(t.Context(), s.d.DataDir)
				if err != nil {
					t.Fatal(err)
				}
				defer release()
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, newUploadBoundaryRequest(t, pid, token, payload))
				var source store.Source
				if response.Code != http.StatusAccepted || json.Unmarshal(response.Body.Bytes(), &source) != nil || source.ID <= 0 || run == nil {
					t.Fatalf("upload must be accepted while the snapshot lock is held: %d %s", response.Code, response.Body)
				}
				finished := make(chan struct{})
				go func() { defer close(finished); run() }()
				synctest.Wait()
				time.Sleep(31 * time.Second)
				synctest.Wait()
				if row, err := st.GetSource(source.ID); err != nil || row.Status != "pending" || probes.Load() != 0 {
					t.Errorf("upload should still be waiting after 31 seconds: %+v, probes=%d (%v)", row, probes.Load(), err)
				}
				if cancelWaiting {
					if !s.cancelImportTasks([]int64{source.ID}, 0) {
						t.Fatal("could not cancel the waiting upload")
					}
					<-finished
					if probes.Load() != 0 {
						t.Error("cancelled waiting upload ran a probe")
					}
				} else {
					release()
					<-finished
					if row, err := st.GetSource(source.ID); err != nil || row.Status != "ready" || probes.Load() != 1 {
						t.Errorf("accepted upload must finish after release without retry: %+v, probes=%d (%v)", row, probes.Load(), err)
					}
				}
				if _, err := os.Stat(source.Path); err != nil {
					t.Errorf("the uploaded original must remain in place: %v", err)
				}
			})
		})
	}
}

func TestImportBuilds480pFrom720pProxy(t *testing.T) {
	realFFmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("requires FFmpeg")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("requires ffprobe")
	}
	data := canonicalTransferTempDir(t)
	path := filepath.Join(data, "source.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=320x240:r=30:d=1", "-c:v", "libx264", "-threads:v", "1", path)
	trace := filepath.Join(data, "ffmpeg-arguments")
	t.Setenv("NDC_PROXY_TRACE", trace)
	t.Setenv("NDC_PROXY_FFMPEG", realFFmpeg)
	ffmpeg := filepath.Join(data, "ffmpeg-fixture")
	if err := os.WriteFile(ffmpeg, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$NDC_PROXY_TRACE\"\nexec \"$NDC_PROXY_FFMPEG\" \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: ffmpeg, FFprobe: "ffprobe"})
	client := historyTestClient(t, srv)
	project, err := st.CreateProject("代理来源")
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("%s/api/projects/%d/sources/import", srv.URL, project.ID)
	code, body := historyRequest(t, client, http.MethodPost, url, fmt.Sprintf(`{"path":%q}`, path))
	if code != http.StatusAccepted || !s.WaitImportsTimeout(15*time.Second) {
		t.Fatalf("import: %d %s", code, body)
	}
	if sources, err := st.ListSources(project.ID); err != nil || len(sources) != 1 || sources[0].Status != "ready" || sources[0].Proxy480 == "" {
		t.Fatalf("both proxies must be published: %+v (%v)", sources, err)
	}
	args, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	var output720, input480 string
	for _, line := range strings.Split(string(args), "\n") {
		fields := strings.Fields(line)
		for i, arg := range fields {
			switch arg {
			case "scale=-2:720":
				output720 = fields[len(fields)-1]
			case "scale=-2:480":
				for j := 0; j < i; j++ {
					if fields[j] == "-i" {
						input480 = fields[j+1]
					}
				}
			}
		}
	}
	if output720 == "" || input480 != output720 {
		t.Errorf("480p input %q is not the generated 720p proxy %q", input480, output720)
	}
}

func (c controlledImportDeadline) Done() <-chan struct{} { return c.expired }

func (c controlledImportDeadline) Err() error {
	select {
	case <-c.expired:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func TestLateImportReadFailurePreservesReadySource(t *testing.T) {
	data := canonicalTransferTempDir(t)
	path := filepath.Join(data, "original.mp4")
	s1Write(t, path, "received video")
	s, _, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}})
	project, err := st.CreateProject("迟到的导入失败")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(project.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	generation, err := st.GetSourceImportGeneration(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	input, err := s.openImportInput(path)
	if err != nil {
		t.Fatal(err)
	}
	task := s.newImportTask(src.ID, project.ID, generation, input)
	t.Cleanup(func() {
		s.finishImportTask(task)
		<-task.done
	})
	proxy := filepath.Join(data, "proxy", "ready.mp4")
	s1Write(t, proxy, "already published proxy")
	ready := store.SourceMeta{Status: "ready", Width: 640, Height: 480, DurationSec: 3, Proxy720: proxy, ContentHash: "saved digest"}
	if written, err := st.UpdateSourceMetaIfGeneration(src.ID, project.ID, generation, ready); err != nil || !written {
		t.Fatalf("publish successful attempt: %t (%v)", written, err)
	}
	if err := input.close(); err != nil {
		t.Fatal(err)
	}
	s.processQueuedImportFromHandleTask(task, src, input, project.ID)
	current, err := st.GetSource(src.ID)
	if err != nil || current.Status != "ready" || current.ProxyPath != proxy || current.DurationSec != ready.DurationSec || current.ContentHash != ready.ContentHash {
		t.Errorf("late read failure overwrote the ready source: %+v (%v)", current, err)
	}
	assertStagingContents(t, path, "received video")
	assertStagingContents(t, proxy, "already published proxy")
}

func TestImportDeadlineFinalizesOnlyCurrentPendingSource(t *testing.T) {
	for _, scenario := range []struct {
		name       string
		start      bool
		replace    bool
		wantStatus string
	}{
		{name: "while-queued", wantStatus: "failed"},
		{name: "during-probe", start: true, wantStatus: "failed"},
		{name: "newer-generation", replace: true, wantStatus: "pending"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			path := filepath.Join(data, "input.mp4")
			s1Write(t, path, "synthetic import")
			queue, expired, probing := make(chan struct{}), make(chan struct{}), make(chan struct{})
			s, httpServer, st := rc1MediaServer(t, Deps{
				DataDir: data, MediaRoots: []string{data},
				ScheduleImportFn: func(_ int64, run func()) error {
					go func() {
						<-queue
						run()
					}()
					return nil
				},
				ProbeFn: func(ctx context.Context, _, _ string) (media.Meta, error) {
					close(probing)
					<-ctx.Done()
					return media.Meta{}, ctx.Err()
				},
			})
			s.shutdownCtx = controlledImportDeadline{Context: context.Background(), expired: expired}
			var dequeueOnce sync.Once
			dequeue := func() { dequeueOnce.Do(func() { close(queue) }) }
			t.Cleanup(dequeue)
			client := historyTestClient(t, httpServer)
			project, err := st.CreateProject("导入超时")
			if err != nil {
				t.Fatal(err)
			}
			endpoint := fmt.Sprintf("%s/api/projects/%d/sources/import", httpServer.URL, project.ID)
			code, response := historyRequest(t, client, http.MethodPost, endpoint, fmt.Sprintf(`{"path":%q}`, path))
			var source store.Source
			if code != http.StatusAccepted || json.Unmarshal(response, &source) != nil || source.Status != "pending" {
				t.Fatalf("导入应先确认排队，收到 %d %s", code, response)
			}
			reg := s.importTaskRegistry()
			var task *importTask
			reg.mu.Lock()
			for tracked := range reg.bySource[source.ID] {
				task = tracked
			}
			reg.mu.Unlock()
			if task == nil {
				t.Fatal("未找到排队任务")
			}
			if scenario.start {
				dequeue()
				select {
				case <-probing:
				case <-time.After(2 * time.Second):
					t.Fatal("任务没有进入探测")
				}
			}
			if scenario.replace {
				path = filepath.Join(data, "replacement.mp4")
				if err := st.RelinkSource(source.ID, path, store.SourceMeta{Status: "pending"}); err != nil {
					t.Fatal(err)
				}
			}
			close(expired)
			select {
			case <-task.done:
			case <-time.After(2 * time.Second):
				t.Error("超时任务未在出队前结束")
			}
			dequeue()
			if !s.WaitImportsTimeout(2 * time.Second) {
				t.Fatal("超时任务未从队列退出")
			}
			if got, err := st.GetSource(source.ID); err != nil || got.Status != scenario.wantStatus || got.Path != path {
				t.Fatalf("超时后素材 = %+v (%v), want status %q and its current path", got, err, scenario.wantStatus)
			}
			if !scenario.start {
				select {
				case <-probing:
					t.Fatal("已超时的排队任务开始了媒体探测")
				default:
				}
			}
		})
	}
}

func TestImportTaskRegistryCancelsAndWaits(t *testing.T) {
	s := &server{shutdownCtx: context.Background()}
	task := s.newImportTask(10, 20, 1, nil)
	task.startOnce.Do(func() { close(task.started) })
	stopped := make(chan struct{})
	go func() {
		<-task.ctx.Done()
		close(stopped)
		s.finishImportTask(task)
	}()

	if !s.cancelImportTasks([]int64{10}, 0) {
		t.Fatal("cancelImportTasks should wait for the matching task")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("cancelImportTasks returned before the task exited")
	}
}

func TestImportDeadlineReleasesSnapshotWhileArtifactGateIsBusy(t *testing.T) {
	data := canonicalTransferTempDir(t)
	if err := os.Chmod(data, 0o775); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(data, "input.mp4")
	s1Write(t, path, "synthetic import for snapshot")
	probed := make(chan struct{}, 1)
	s, _, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data},
		ProbeFn: func(context.Context, string, string) (media.Meta, error) {
			probed <- struct{}{}
			return media.Meta{}, errors.New("unexpected probe")
		},
	})
	expired := make(chan struct{})
	s.shutdownCtx = controlledImportDeadline{Context: context.Background(), expired: expired}
	if err := s.importArtifactMu.LockContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer s.importArtifactMu.Unlock()
	project, err := st.CreateProject("等待转码锁")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(project.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	input, err := s.openImportInput(path)
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan string, 1)
	if err := s.scheduleSourceImport(src, input, func(task *importTask) {
		if err := s.awaitImportContentHashContext(task.ctx, input); err != nil {
			return
		}
		file, quick, content, cleanup, err := s.snapshotImportInputFromHandleContext(task.ctx, task, input)
		if err != nil {
			return
		}
		defer cleanup()
		ready <- file
		s.processImportWithContentHashTask(task, src, file, quick, content, project.ID, nil)
	}); err != nil {
		t.Fatal(err)
	}
	var snapshot string
	select {
	case snapshot = <-ready:
	case <-time.After(4 * time.Second):
		t.Fatal("task did not finish copying the source snapshot")
	}
	assertStagingContents(t, snapshot, "synthetic import for snapshot")
	close(expired)
	if !s.WaitImportsTimeout(2 * time.Second) {
		t.Error("expired task remained blocked on the artifact lock")
	}
	if current, err := st.GetSource(src.ID); err != nil || current.Status != "failed" {
		t.Errorf("expired import was not marked failed while lock remained held: %+v (%v)", current, err)
	}
	if _, err := os.Lstat(snapshot); !os.IsNotExist(err) {
		t.Errorf("expired import retained its snapshot: %v", err)
	}
	assertStagingContents(t, path, "synthetic import for snapshot")
	select {
	case <-probed:
		t.Error("expired task started a probe")
	default:
	}
}

func TestImportTaskRegistryCancelsQueuedTask(t *testing.T) {
	s := &server{shutdownCtx: context.Background()}
	input := &importInput{contentHashReady: make(chan importContentHashResult)}
	close(input.contentHashReady)
	task := s.newImportTask(11, 21, 1, input)

	if !s.cancelImportTasks([]int64{11}, 0) {
		t.Fatal("cancelImportTasks should finish a queued task")
	}
	select {
	case <-task.done:
	default:
		t.Fatal("queued task should be finished after cancellation")
	}
}

func TestImportTaskAdmissionFailureFinalizesTask(t *testing.T) {
	s := &server{d: Deps{
		DataDir: t.TempDir(),
		ScheduleImportFn: func(int64, func()) error {
			return errors.New("admission rejected")
		},
	}}
	err := s.scheduleImportTask(12, 22, 1, nil, func(*importTask) {})
	if err == nil || err.Error() != "admission rejected" {
		t.Fatalf("scheduleImportTask error = %v, want admission rejection", err)
	}
	registry := s.importTaskRegistry()
	registry.mu.Lock()
	remaining := len(registry.bySource[12])
	registry.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("admission failure left %d task(s) registered", remaining)
	}
	s.WaitImports()
	if !s.cancelImportTasks([]int64{12}, 0) {
		t.Fatal("admission failure task should be cancellable and finalized")
	}
}

func TestImportTaskWaitsForContentHashChild(t *testing.T) {
	root := t.TempDir()
	inputPath := filepath.Join(root, "input.mp4")
	if err := os.WriteFile(inputPath, []byte("hash child"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	file, err := os.Open(inputPath)
	if err != nil {
		t.Fatalf("open input: %v", err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		t.Fatalf("stat input: %v", err)
	}
	hashStarted := make(chan struct{})
	var hashOnce sync.Once
	s := &server{d: Deps{
		DataDir: root,
		ContentHashFileFn: func(ctx context.Context, _ *os.File) (string, error) {
			hashOnce.Do(func() { close(hashStarted) })
			<-ctx.Done()
			return "", ctx.Err()
		},
	}}
	input := &importInput{file: file, resolvedPath: inputPath, size: info.Size(), modTime: info.ModTime(), identity: info}
	if err := s.scheduleImportTask(13, 23, 1, input, func(task *importTask) {
		<-task.ctx.Done()
	}); err != nil {
		t.Fatalf("scheduleImportTask: %v", err)
	}
	select {
	case <-hashStarted:
	case <-time.After(time.Second):
		t.Fatal("content hash child did not start")
	}
	if !s.cancelImportTasks([]int64{13}, 0) {
		t.Fatal("cancelImportTasks should wait for content hash child")
	}
	s.WaitImports()
}

func TestImportTaskPublishesAndCleansManagedArtifacts(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	s := &server{d: Deps{DataDir: dataDir}}
	task := s.newImportTask(14, 24, 1, nil)
	taskSource := s.importTaskSource(&store.Source{ID: 14, ProjectID: 24}, task)
	stage, err := createImportTaskStaging(dataDir, task.artifactRoot)
	if err != nil {
		t.Fatal(err)
	}
	task.stage = stage
	if err := task.reserveArtifact(taskSource.StripDir, true); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{taskSource.ProxyPath, taskSource.Proxy480, taskSource.WaveformPath} {
		if err := task.reserveArtifact(path, false); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("artifact"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s1Write(t, filepath.Join(taskSource.StripDir, "strip_001.jpg"), "frame")
	meta, err := s.publishImportTaskArtifacts(task, store.SourceMeta{
		Proxy720: taskSource.ProxyPath, Proxy480: taskSource.Proxy480,
		StripDir: taskSource.StripDir, WaveformPath: taskSource.WaveformPath,
	})
	if err != nil {
		t.Fatalf("publishImportTaskArtifacts: %v", err)
	}
	if filepath.Dir(meta.Proxy720) != filepath.Join(dataDir, "proxy") || filepath.Dir(meta.Proxy480) != filepath.Join(dataDir, "proxy") {
		t.Fatalf("proxy artifacts escaped managed directory: %+v", meta)
	}
	if filepath.Dir(meta.StripDir) != filepath.Join(dataDir, "strip") || filepath.Dir(meta.WaveformPath) != filepath.Join(dataDir, "waveform") {
		t.Fatalf("auxiliary artifacts escaped managed directory: %+v", meta)
	}
	for _, path := range []string{meta.Proxy720, meta.Proxy480, meta.StripDir, meta.WaveformPath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("published artifact %s missing: %v", path, err)
		}
	}
	s.cleanupImportTaskArtifacts(task)
	for _, path := range []string{meta.Proxy720, meta.Proxy480, meta.StripDir, meta.WaveformPath} {
		assertPhysicalCleanup(t, path)
	}
}

func TestImportTaskPublishRejectsExistingDestination(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	s := &server{d: Deps{DataDir: dataDir}}
	task := s.newImportTask(15, 25, 1, nil)
	taskSource := s.importTaskSource(&store.Source{ID: 15, ProjectID: 25}, task)
	defer func() {
		s.finishImportTask(task)
		<-task.done
	}()
	stage, err := createImportTaskStaging(dataDir, task.artifactRoot)
	if err != nil {
		t.Fatal(err)
	}
	task.stage = stage
	if err := task.reserveArtifact(taskSource.ProxyPath, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(taskSource.ProxyPath, []byte("staged"), 0o644); err != nil {
		t.Fatalf("write proxy staging: %v", err)
	}
	destination := s.importTaskFinalArtifactPath(task, "proxy")
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		t.Fatalf("create proxy destination parent: %v", err)
	}
	if err := os.WriteFile(destination, []byte("existing"), 0o644); err != nil {
		t.Fatalf("write existing proxy destination: %v", err)
	}
	if _, err := s.publishImportTaskArtifacts(task, store.SourceMeta{Proxy720: taskSource.ProxyPath}); err == nil {
		t.Fatal("publishing must reject an existing managed destination")
	}
	s.cleanupImportTaskArtifacts(task)
	if contents, err := os.ReadFile(destination); err != nil || string(contents) != "existing" {
		t.Fatalf("既有目标应保留: %q %v", contents, err)
	}
	assertPhysicalCleanup(t, task.artifactRoot)
}

func TestCancelledImportCannotCommitReady(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("cancel import")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	src, err := st.CreateSource(project.ID, "/media/input.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	probeStarted := make(chan struct{})
	var probeOnce sync.Once
	srv, _ := newServerWithRoutes(Deps{
		Store: st, DataDir: t.TempDir(), FPS: 30,
		ProbeFn: func(ctx context.Context, _, _ string) (media.Meta, error) {
			probeOnce.Do(func() { close(probeStarted) })
			<-ctx.Done()
			return media.Meta{}, ctx.Err()
		},
	})
	task := srv.newImportTask(src.ID, project.ID, 1, nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.processImportWithContentHashTask(task, src, "/media/input.mp4", "quick", "content", project.ID, nil)
	}()
	select {
	case <-probeStarted:
	case <-time.After(time.Second):
		t.Fatal("probe did not start")
	}
	task.cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancelled import did not exit")
	}
	srv.finishImportTask(task)
	current, err := st.GetSource(src.ID)
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	if current.Status == "ready" {
		t.Fatal("cancelled import must not commit ready")
	}
	if filepath.Base(current.ProxyPath) == "proxy.mp4" {
		t.Fatal("cancelled import must not publish a stable proxy path")
	}
}

func TestCancelledImportRejectsFinalMetadataCommit(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("commit gate")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	src, err := st.CreateSource(project.ID, "/media/input.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	srv, _ := newServerWithRoutes(Deps{Store: st, DataDir: t.TempDir()})
	task := srv.newImportTask(src.ID, project.ID, 1, nil)
	task.cancel()
	if srv.commitImportMeta(context.Background(), task, src, store.SourceMeta{Status: "ready"}, 0, nil) {
		t.Fatal("cancelled task must not commit final metadata")
	}
	current, err := st.GetSource(src.ID)
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	if current.Status == "ready" {
		t.Fatal("cancelled task must not set source ready")
	}
	srv.finishImportTask(task)
}

func TestImportCleanupKeepsObjectsWithoutCreationReceipt(t *testing.T) {
	data := canonicalTransferTempDir(t)
	s := &server{d: Deps{DataDir: data}}
	t.Run("rejected-stage", func(t *testing.T) {
		task := s.newImportTask(30, 1, 1, nil)
		manual := filepath.Join(task.artifactRoot, "proxy.mp4")
		s1Write(t, manual, "already present")
		if _, err := createImportTaskStaging(data, task.artifactRoot); err == nil {
			t.Fatal("拒绝沿用任务未创建的目录")
		}
		s.cleanupImportTaskArtifacts(task)
		if got, err := os.ReadFile(manual); err != nil || string(got) != "already present" {
			t.Fatalf("收尾改动了既有对象: %q %v", got, err)
		}
	})
	t.Run("unrecorded-member", func(t *testing.T) {
		task := s.newImportTask(31, 1, 1, nil)
		stage, err := createImportTaskStaging(data, task.artifactRoot)
		if err != nil {
			t.Fatal(err)
		}
		task.stage = stage
		manual := filepath.Join(task.artifactRoot, "waveform.json")
		s1Write(t, manual, "unowned member")
		s.cleanupImportTaskArtifacts(task)
		if got, err := os.ReadFile(manual); err != nil || string(got) != "unowned member" {
			t.Fatalf("收尾改动了未登记对象: %q %v", got, err)
		}
	})
}
