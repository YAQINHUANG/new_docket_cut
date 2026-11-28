package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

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
