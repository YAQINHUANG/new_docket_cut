package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/cleanup"
	"videoeditor/internal/media"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

type uploadBoundaryEvents struct {
	mu     sync.Mutex
	events []string
}

func (e *uploadBoundaryEvents) add(event string) {
	e.mu.Lock()
	e.events = append(e.events, event)
	e.mu.Unlock()
}

func (e *uploadBoundaryEvents) snapshot() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.events...)
}

type uploadBoundarySource struct {
	reader   *bytes.Reader
	events   *uploadBoundaryEvents
	closeErr error
	closeCnt atomic.Int32
}

func (s *uploadBoundarySource) Read(p []byte) (int, error) { return s.reader.Read(p) }

func (s *uploadBoundarySource) ReadAt(p []byte, off int64) (int, error) {
	return s.reader.ReadAt(p, off)
}

func (s *uploadBoundarySource) Seek(offset int64, whence int) (int64, error) {
	return s.reader.Seek(offset, whence)
}

func (s *uploadBoundarySource) Close() error {
	s.closeCnt.Add(1)
	if s.events != nil {
		s.events.add("source.close")
	}
	return s.closeErr
}

type uploadBoundaryTempFile struct {
	name     string
	content  bytes.Buffer
	events   *uploadBoundaryEvents
	syncErr  error
	closeErr error
	syncCnt  atomic.Int32
	closeCnt atomic.Int32
}

func (f *uploadBoundaryTempFile) Name() string { return f.name }

func (f *uploadBoundaryTempFile) Write(p []byte) (int, error) { return f.content.Write(p) }

func (f *uploadBoundaryTempFile) Sync() error {
	f.syncCnt.Add(1)
	if f.events != nil {
		f.events.add("dest.sync")
	}
	return f.syncErr
}

func (f *uploadBoundaryTempFile) Close() error {
	f.closeCnt.Add(1)
	if f.events != nil {
		f.events.add("dest.close")
	}
	return f.closeErr
}

func TestUploadFailureBoundarySaveOperationMatrix(t *testing.T) {
	tests := []struct {
		name           string
		openErr        error
		createErr      error
		copyErr        error
		syncErr        error
		destCloseErr   error
		sourceCloseErr error
		wantRemove     int
		wantSync       int
		wantSource     int
		wantDest       int
		wantEvents     []string
	}{
		{
			name:       "source open",
			openErr:    errors.New("upload source open sentinel"),
			wantEvents: nil,
		},
		{
			name:       "create temp",
			createErr:  errors.New("upload temp create sentinel"),
			wantSource: 1,
			wantEvents: []string{"source.close"},
		},
		{
			name:       "copy",
			copyErr:    errors.New("upload copy sentinel"),
			wantRemove: 1,
			wantSource: 1,
			wantDest:   1,
			wantEvents: []string{"source.close", "dest.close", "remove"},
		},
		{
			name:       "sync",
			syncErr:    errors.New("upload sync sentinel"),
			wantRemove: 1,
			wantSync:   1,
			wantSource: 1,
			wantDest:   1,
			wantEvents: []string{"dest.sync", "source.close", "dest.close", "remove"},
		},
		{
			name:         "destination close",
			destCloseErr: errors.New("upload destination close sentinel"),
			wantRemove:   1,
			wantSync:     1,
			wantSource:   1,
			wantDest:     1,
			wantEvents:   []string{"dest.sync", "source.close", "dest.close", "remove"},
		},
		{
			name:           "source close",
			sourceCloseErr: errors.New("upload source close sentinel"),
			wantRemove:     1,
			wantSync:       1,
			wantSource:     1,
			wantDest:       1,
			wantEvents:     []string{"dest.sync", "source.close", "dest.close", "remove"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := &uploadBoundaryEvents{}
			var removeCnt atomic.Int32
			source := &uploadBoundarySource{
				reader:   bytes.NewReader([]byte("upload boundary payload")),
				events:   events,
				closeErr: tt.sourceCloseErr,
			}
			dest := &uploadBoundaryTempFile{
				name:     filepath.Join(t.TempDir(), "source-test.mp4"),
				events:   events,
				syncErr:  tt.syncErr,
				closeErr: tt.destCloseErr,
			}
			ops := uploadFileOps{
				open: func(io.ReadCloser) (io.ReadCloser, error) {
					if tt.openErr != nil {
						return nil, tt.openErr
					}
					return source, nil
				},
				createTemp: func(string, string) (uploadTempFile, error) {
					if tt.createErr != nil {
						return nil, tt.createErr
					}
					return dest, nil
				},
				copy: func(io.Writer, io.Reader) (int64, error) {
					if tt.copyErr != nil {
						return 0, tt.copyErr
					}
					return io.Copy(&dest.content, source)
				},
				remove: func(string) error {
					removeCnt.Add(1)
					events.add("remove")
					return nil
				},
			}

			path, err := saveUploadedFileAtomicWithOps(ops, io.NopCloser(strings.NewReader("fixture")), t.TempDir(), ".mp4")
			var wantErr error
			switch {
			case tt.openErr != nil:
				wantErr = tt.openErr
			case tt.createErr != nil:
				wantErr = tt.createErr
			case tt.copyErr != nil:
				wantErr = tt.copyErr
			case tt.syncErr != nil:
				wantErr = tt.syncErr
			case tt.destCloseErr != nil:
				wantErr = tt.destCloseErr
			case tt.sourceCloseErr != nil:
				wantErr = tt.sourceCloseErr
			}
			if err == nil || !errors.Is(err, wantErr) {
				t.Fatalf("save error = %v, want errors.Is(..., %v)", err, wantErr)
			}
			if path != "" {
				t.Fatalf("save path = %q, want empty on failure", path)
			}
			if got := int(removeCnt.Load()); got != tt.wantRemove {
				t.Fatalf("remove count = %d, want %d", got, tt.wantRemove)
			}
			if got := int(source.closeCnt.Load()); got != tt.wantSource {
				t.Fatalf("source close count = %d, want %d", got, tt.wantSource)
			}
			if got := int(dest.closeCnt.Load()); got != tt.wantDest {
				t.Fatalf("destination close count = %d, want %d", got, tt.wantDest)
			}
			if got := int(dest.syncCnt.Load()); got != tt.wantSync {
				t.Fatalf("sync count = %d, want %d", got, tt.wantSync)
			}
			if got := events.snapshot(); !slicesEqual(got, tt.wantEvents) {
				t.Fatalf("events = %v, want %v", got, tt.wantEvents)
			}
		})
	}
}

func TestUploadFailureBoundaryRemoveErrorPreservesPrimary(t *testing.T) {
	events := &uploadBoundaryEvents{}
	primary := errors.New("upload copy primary sentinel")
	removeErr := errors.New("upload remove secondary sentinel")
	source := &uploadBoundarySource{reader: bytes.NewReader([]byte("payload")), events: events}
	dest := &uploadBoundaryTempFile{name: filepath.Join(t.TempDir(), "source-test.mp4"), events: events}
	var removeCnt atomic.Int32
	path, err := saveUploadedFileAtomicWithOps(uploadFileOps{
		open:       func(io.ReadCloser) (io.ReadCloser, error) { return source, nil },
		createTemp: func(string, string) (uploadTempFile, error) { return dest, nil },
		copy:       func(io.Writer, io.Reader) (int64, error) { return 0, primary },
		remove: func(string) error {
			removeCnt.Add(1)
			events.add("remove")
			return removeErr
		},
	}, io.NopCloser(strings.NewReader("fixture")), t.TempDir(), ".mp4")
	if err == nil || !errors.Is(err, primary) || !errors.Is(err, removeErr) {
		t.Fatalf("save error = %v, want primary and remove errors", err)
	}
	if path != "" {
		t.Fatalf("save path = %q, want empty", path)
	}
	if got := int(removeCnt.Load()); got != 1 {
		t.Fatalf("remove count = %d, want 1", got)
	}
}

func TestUploadFailureBoundaryClosesResourcesReturnedWithErrors(t *testing.T) {
	t.Run("source open resource", func(t *testing.T) {
		openErr := errors.New("upload source open resource sentinel")
		closeErr := errors.New("upload source open close sentinel")
		source := &uploadBoundarySource{
			reader:   bytes.NewReader([]byte("open resource payload")),
			events:   &uploadBoundaryEvents{},
			closeErr: closeErr,
		}
		var removeCnt atomic.Int32
		path, err := saveUploadedFileAtomicWithOps(uploadFileOps{
			open: func(io.ReadCloser) (io.ReadCloser, error) {
				return source, openErr
			},
			remove: func(string) error {
				removeCnt.Add(1)
				return nil
			},
		}, io.NopCloser(strings.NewReader("fixture")), t.TempDir(), ".mp4")
		if err == nil || !errors.Is(err, openErr) || !errors.Is(err, closeErr) {
			t.Fatalf("save error = %v, want open and close errors", err)
		}
		if path != "" {
			t.Fatalf("save path = %q, want empty", path)
		}
		if got := source.closeCnt.Load(); got != 1 {
			t.Fatalf("source close count = %d, want 1", got)
		}
		if got := removeCnt.Load(); got != 0 {
			t.Fatalf("remove count = %d, want 0 before temp creation", got)
		}
	})

	t.Run("create temp resource", func(t *testing.T) {
		createErr := errors.New("upload temp create resource sentinel")
		closeErr := errors.New("upload temp create close sentinel")
		source := &uploadBoundarySource{
			reader: bytes.NewReader([]byte("create resource payload")),
			events: &uploadBoundaryEvents{},
		}
		dest := &uploadBoundaryTempFile{
			name:     filepath.Join(t.TempDir(), "source-create-resource.mp4"),
			events:   source.events,
			closeErr: closeErr,
		}
		var removeCnt atomic.Int32
		path, err := saveUploadedFileAtomicWithOps(uploadFileOps{
			open: func(io.ReadCloser) (io.ReadCloser, error) {
				return source, nil
			},
			createTemp: func(string, string) (uploadTempFile, error) {
				return dest, createErr
			},
			remove: func(string) error {
				removeCnt.Add(1)
				return nil
			},
		}, io.NopCloser(strings.NewReader("fixture")), t.TempDir(), ".mp4")
		if err == nil || !errors.Is(err, createErr) || !errors.Is(err, closeErr) {
			t.Fatalf("save error = %v, want create and close errors", err)
		}
		if path != "" {
			t.Fatalf("save path = %q, want empty", path)
		}
		if got := source.closeCnt.Load(); got != 1 {
			t.Fatalf("source close count = %d, want 1", got)
		}
		if got := dest.closeCnt.Load(); got != 1 {
			t.Fatalf("destination close count = %d, want 1", got)
		}
		if got := removeCnt.Load(); got != 0 {
			t.Fatalf("remove count = %d, want 0 before temp creation", got)
		}
	})
}

func TestUploadFailureBoundaryAggregatesAllCleanupErrors(t *testing.T) {
	primary := errors.New("upload copy all cleanup primary sentinel")
	sourceCloseErr := errors.New("upload source all cleanup sentinel")
	destCloseErr := errors.New("upload destination all cleanup sentinel")
	removeErr := errors.New("upload remove all cleanup sentinel")
	events := &uploadBoundaryEvents{}
	source := &uploadBoundarySource{
		reader:   bytes.NewReader([]byte("all cleanup payload")),
		events:   events,
		closeErr: sourceCloseErr,
	}
	dest := &uploadBoundaryTempFile{
		name:     filepath.Join(t.TempDir(), "source-all-cleanup.mp4"),
		events:   events,
		closeErr: destCloseErr,
	}
	path, err := saveUploadedFileAtomicWithOps(uploadFileOps{
		open:       func(io.ReadCloser) (io.ReadCloser, error) { return source, nil },
		createTemp: func(string, string) (uploadTempFile, error) { return dest, nil },
		copy:       func(io.Writer, io.Reader) (int64, error) { return 0, primary },
		remove: func(string) error {
			events.add("remove")
			return removeErr
		},
	}, io.NopCloser(strings.NewReader("fixture")), t.TempDir(), ".mp4")
	if err == nil {
		t.Fatal("save returned nil error")
	}
	for _, sentinel := range []error{primary, sourceCloseErr, destCloseErr, removeErr} {
		if !errors.Is(err, sentinel) {
			t.Fatalf("save error = %v, want errors.Is(..., %v)", err, sentinel)
		}
	}
	if path != "" {
		t.Fatalf("save path = %q, want empty", path)
	}
	if got := events.snapshot(); !slicesEqual(got, []string{"source.close", "dest.close", "remove"}) {
		t.Fatalf("cleanup events = %v, want source close, destination close, remove", got)
	}
}

func TestUploadFailureBoundaryLegacyWrapperRejectsNilFile(t *testing.T) {
	_, err := saveUploadedFileAtomic(nil, t.TempDir(), ".mp4")
	if err == nil {
		t.Fatal("saveUploadedFileAtomic(nil) returned nil error")
	}
}

func TestUploadFailureBoundaryHandlerUsesFileHooks(t *testing.T) {
	tests := []struct {
		name    string
		install func(*uploadHandlerHooks, *atomic.Int32, error)
		wantErr string
	}{
		{
			name: "source open",
			install: func(hooks *uploadHandlerHooks, calls *atomic.Int32, sentinel error) {
				hooks.fileOps.open = func(io.ReadCloser) (io.ReadCloser, error) {
					calls.Add(1)
					return nil, sentinel
				}
			},
			wantErr: "upload handler source open sentinel",
		},
		{
			name: "create temp",
			install: func(hooks *uploadHandlerHooks, calls *atomic.Int32, sentinel error) {
				hooks.fileOps.createTemp = func(string, string) (uploadTempFile, error) {
					calls.Add(1)
					return nil, sentinel
				}
			},
			wantErr: "upload handler create temp sentinel",
		},
		{
			name: "copy",
			install: func(hooks *uploadHandlerHooks, calls *atomic.Int32, sentinel error) {
				hooks.fileOps.copy = func(io.Writer, io.Reader) (int64, error) {
					calls.Add(1)
					return 0, sentinel
				}
			},
			wantErr: "upload handler copy sentinel",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sentinel := errors.New(tt.wantErr)
			var calls atomic.Int32
			hooks := uploadHandlerHooks{}
			tt.install(&hooks, &calls, sentinel)
			_, handler, projectID, token, cleanup := newUploadBoundaryServer(t, hooks, nil)
			defer cleanup()
			logs := captureUploadBoundaryLogs(t)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, newUploadBoundaryRequest(t, projectID, token, []byte("hook payload")))
			assertGenericUploadFailure(t, recorder, sentinel.Error(), "")
			if calls.Load() != 1 {
				t.Fatalf("hook calls = %d, want 1", calls.Load())
			}
			if !strings.Contains(logs.String(), sentinel.Error()) {
				t.Fatalf("logs = %q, want sentinel %q", logs.String(), sentinel)
			}
		})
	}
}

func TestUploadFailureBoundaryHandlerAggregatesOpenAndRemoveErrors(t *testing.T) {
	openErr := errors.New("upload input open sentinel")
	closeErr := errors.New("upload input open close sentinel")
	removeErr := errors.New("upload input remove sentinel")
	var removedPath string
	var closeCnt atomic.Int32
	hooks := uploadHandlerHooks{
		fileOps: uploadFileOps{
			remove: func(path string) error {
				removedPath = path
				return removeErr
			},
		},
		openInput: func(path string) (*importInput, error) {
			file, err := os.Open(path)
			if err != nil {
				return nil, err
			}
			return &importInput{
				file: file,
				closeFn: func(f *os.File) error {
					closeCnt.Add(1)
					_ = f.Close()
					return closeErr
				},
			}, openErr
		},
	}
	_, handler, projectID, token, cleanup := newUploadBoundaryServer(t, hooks, nil)
	defer cleanup()
	logs := captureUploadBoundaryLogs(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, newUploadBoundaryRequest(t, projectID, token, []byte("open cleanup payload")))
	assertGenericUploadFailure(t, recorder, openErr.Error(), closeErr.Error(), removeErr.Error(), removedPath)
	if removedPath == "" {
		t.Fatal("remove hook was not called")
	}
	if got := closeCnt.Load(); got != 1 {
		t.Fatalf("input close count = %d, want 1", got)
	}
	for _, sentinel := range []error{openErr, closeErr, removeErr} {
		if !strings.Contains(logs.String(), sentinel.Error()) {
			t.Fatalf("logs = %q, want sentinel %q", logs.String(), sentinel)
		}
	}
}

func TestUploadFailureBoundaryHandlerUsesCleanupHooks(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*uploadBoundarySource, *uploadBoundaryTempFile, error)
	}{
		{
			name: "sync",
			setup: func(_ *uploadBoundarySource, dest *uploadBoundaryTempFile, sentinel error) {
				dest.syncErr = sentinel
			},
		},
		{
			name: "destination close",
			setup: func(_ *uploadBoundarySource, dest *uploadBoundaryTempFile, sentinel error) {
				dest.closeErr = sentinel
			},
		},
		{
			name: "source close",
			setup: func(source *uploadBoundarySource, _ *uploadBoundaryTempFile, sentinel error) {
				source.closeErr = sentinel
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sentinel := errors.New("upload handler " + tt.name + " sentinel")
			events := &uploadBoundaryEvents{}
			source := &uploadBoundarySource{
				reader: bytes.NewReader([]byte("handler cleanup payload")),
				events: events,
			}
			dest := &uploadBoundaryTempFile{
				name:   filepath.Join(t.TempDir(), "source-handler-cleanup.mp4"),
				events: events,
			}
			tt.setup(source, dest, sentinel)
			var removeCnt atomic.Int32
			hooks := uploadHandlerHooks{
				fileOps: uploadFileOps{
					open: func(io.ReadCloser) (io.ReadCloser, error) {
						return source, nil
					},
					createTemp: func(string, string) (uploadTempFile, error) {
						return dest, nil
					},
					copy: func(dst io.Writer, src io.Reader) (int64, error) {
						return io.Copy(dst, src)
					},
					remove: func(string) error {
						removeCnt.Add(1)
						events.add("remove")
						return nil
					},
				},
			}
			_, handler, projectID, token, cleanup := newUploadBoundaryServer(t, hooks, nil)
			defer cleanup()
			logs := captureUploadBoundaryLogs(t)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, newUploadBoundaryRequest(t, projectID, token, []byte("handler cleanup payload")))
			assertGenericUploadFailure(t, recorder, sentinel.Error())
			if got := source.closeCnt.Load(); got != 1 {
				t.Fatalf("source close count = %d, want 1", got)
			}
			if got := dest.closeCnt.Load(); got != 1 {
				t.Fatalf("destination close count = %d, want 1", got)
			}
			if got := dest.syncCnt.Load(); got != 1 {
				t.Fatalf("destination sync count = %d, want 1", got)
			}
			if got := removeCnt.Load(); got != 1 {
				t.Fatalf("remove count = %d, want 1", got)
			}
			if !strings.Contains(logs.String(), sentinel.Error()) {
				t.Fatalf("logs = %q, want sentinel %q", logs.String(), sentinel)
			}
		})
	}
}

func TestUploadFailureBoundaryHandlerAggregatesCreateSourceErrors(t *testing.T) {
	createErr := errors.New("upload create source sentinel")
	closeErr := errors.New("upload input close sentinel")
	removeErr := errors.New("upload source remove sentinel")
	var removedPath string
	var closeCnt atomic.Int32
	hooks := uploadHandlerHooks{
		fileOps: uploadFileOps{
			remove: func(path string) error {
				removedPath = path
				return removeErr
			},
		},
		openInput: func(path string) (*importInput, error) {
			file, err := os.Open(path)
			if err != nil {
				return nil, err
			}
			return &importInput{
				file: file,
				closeFn: func(f *os.File) error {
					closeCnt.Add(1)
					_ = f.Close()
					return closeErr
				},
			}, nil
		},
		createSource: func(int64, string, string, string) (*store.Source, error) { return nil, createErr },
	}
	_, handler, projectID, token, cleanup := newUploadBoundaryServer(t, hooks, nil)
	defer cleanup()
	logs := captureUploadBoundaryLogs(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, newUploadBoundaryRequest(t, projectID, token, []byte("create cleanup payload")))
	assertGenericUploadFailure(t, recorder, createErr.Error(), removedPath)
	if removedPath == "" {
		t.Fatal("remove hook was not called")
	}
	if got := closeCnt.Load(); got != 1 {
		t.Fatalf("input close count = %d, want 1", got)
	}
	for _, sentinel := range []error{createErr, closeErr, removeErr} {
		if !strings.Contains(logs.String(), sentinel.Error()) {
			t.Errorf("logs = %q, want sentinel %q", logs.String(), sentinel)
		}
	}
}

func TestUploadFailureBoundaryHandlerAggregatesScheduleErrorsAndPreservesMedia(t *testing.T) {
	scheduleErr := errors.New("upload schedule sentinel")
	closeErr := errors.New("upload scheduled input close sentinel")
	updateErr := errors.New("upload source update sentinel")
	var closeCnt atomic.Int32
	var updateCnt atomic.Int32
	var updatedID atomic.Int64
	var removedCnt atomic.Int32
	hooks := uploadHandlerHooks{
		fileOps: uploadFileOps{
			remove: func(string) error {
				removedCnt.Add(1)
				return nil
			},
		},
		openInput: func(path string) (*importInput, error) {
			file, err := os.Open(path)
			if err != nil {
				return nil, err
			}
			return &importInput{
				file: file,
				closeFn: func(f *os.File) error {
					closeCnt.Add(1)
					_ = f.Close()
					return closeErr
				},
			}, nil
		},
		updateSource: func(id int64, status string) error {
			if status != "failed" {
				return fmt.Errorf("unexpected upload source status %q", status)
			}
			updatedID.Store(id)
			updateCnt.Add(1)
			return updateErr
		},
	}
	schedule := func(int64, func()) error { return scheduleErr }
	st, _, handler, projectID, token, cleanup := newUploadBoundaryServerWithStore(t, hooks, schedule)
	defer cleanup()
	logs := captureUploadBoundaryLogs(t)
	payload := []byte("schedule preserve payload")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, newUploadBoundaryRequest(t, projectID, token, payload))
	assertGenericUploadFailure(t, recorder, scheduleErr.Error(), "")
	if got := closeCnt.Load(); got != 1 {
		t.Fatalf("input close count = %d, want 1", got)
	}
	if got := updateCnt.Load(); got != 1 || updatedID.Load() == 0 {
		t.Fatalf("update calls/id = %d/%d, want one positive update", got, updatedID.Load())
	}
	if got := removedCnt.Load(); got != 0 {
		t.Fatalf("remove count after Source ownership = %d, want 0", got)
	}
	src, err := st.GetSource(updatedID.Load())
	if err != nil {
		t.Fatalf("get source: %v", err)
	}
	if src == nil || src.Path == "" {
		t.Fatalf("source = %#v, want persisted path", src)
	}
	got, err := os.ReadFile(src.Path)
	if err != nil {
		t.Fatalf("read preserved media: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("preserved media = %q, want %q", got, payload)
	}
	for _, sentinel := range []error{scheduleErr, closeErr, updateErr} {
		if !strings.Contains(logs.String(), sentinel.Error()) {
			t.Errorf("logs = %q, want sentinel %q", logs.String(), sentinel)
		}
	}
}

func TestUploadFailureBoundaryInputCloseIsIdempotentAndLoggedBeforeDone(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	server, _ := newServerWithRoutes(Deps{Store: st, Auth: auth.New("admin", ""), SessionLocker: session.New(), DataDir: t.TempDir()})
	t.Cleanup(func() { _ = st.Close() })
	tmpFile, err := os.CreateTemp(t.TempDir(), "upload-close-")
	if err != nil {
		t.Fatalf("create input: %v", err)
	}
	closeErr := errors.New("upload input close race sentinel")
	var closeCnt atomic.Int32
	closeStarted := make(chan struct{})
	releaseClose := make(chan struct{})
	input := &importInput{
		file: tmpFile,
		closeFn: func(file *os.File) error {
			closeCnt.Add(1)
			close(closeStarted)
			<-releaseClose
			_ = file.Close()
			return closeErr
		},
	}
	task := server.newImportTask(1, 1, 1, input)
	logWriter := &uploadBoundaryLogWriter{logged: make(chan struct{}), done: task.done}
	originalLogWriter := log.Writer()
	log.SetOutput(logWriter)
	t.Cleanup(func() { log.SetOutput(originalLogWriter) })
	server.finishImportTask(task)
	<-closeStarted
	const concurrentCallers = 16
	startCalls := make(chan struct{})
	entered := make(chan struct{}, concurrentCallers)
	results := make(chan error, concurrentCallers)
	var wg sync.WaitGroup
	wg.Add(concurrentCallers)
	for i := 0; i < concurrentCallers; i++ {
		go func() {
			defer wg.Done()
			<-startCalls
			entered <- struct{}{}
			results <- input.close()
		}()
	}
	close(startCalls)
	for i := 0; i < concurrentCallers; i++ {
		<-entered
	}
	close(releaseClose)
	wg.Wait()
	close(results)
	for result := range results {
		if !errors.Is(result, closeErr) {
			t.Fatalf("close error = %v, want sentinel", result)
		}
	}
	if got := closeCnt.Load(); got != 1 {
		t.Fatalf("real close count = %d, want 1", got)
	}
	select {
	case <-logWriter.logged:
	case <-time.After(5 * time.Second):
		t.Fatal("finishImportTask did not log close error")
	}
	if logWriter.doneObserved.Load() {
		t.Fatal("close error was logged after task.done")
	}
	if !strings.Contains(logWriter.String(), closeErr.Error()) {
		t.Fatalf("logs = %q, want close sentinel before task completion", logWriter.String())
	}
	select {
	case <-task.done:
	default:
		t.Fatal("finishImportTask did not close task.done")
	}
}

func TestUploadFailureBoundaryDefaultHooksAcceptUpload(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if err != nil {
		_ = st.Close()
		t.Fatalf("hash password: %v", err)
	}
	a := auth.New("admin", string(hash))
	project, err := st.CreateProject("upload default hooks")
	if err != nil {
		_ = st.Close()
		t.Fatalf("create project: %v", err)
	}
	release := make(chan struct{})
	server, handler := newServerWithRoutes(Deps{
		Store: st, Auth: a, FPS: 30, SessionLocker: session.New(), DataDir: t.TempDir(),
		MediaRoots: []string{t.TempDir()},
		ScheduleImportFn: func(_ int64, run func()) error {
			go func() {
				<-release
				run()
			}()
			return nil
		},
	})
	t.Cleanup(func() {
		close(release)
		server.WaitImports()
		_ = st.Close()
	})
	payload := []byte("default hook payload")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, newUploadBoundaryRequest(t, project.ID, a.NewSession(), payload))
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("upload status = %d, body = %s, want 202", recorder.Code, recorder.Body.String())
	}
	sources, err := st.ListSources(project.ID)
	if err != nil {
		t.Fatalf("list sources: %v", err)
	}
	if len(sources) != 1 || sources[0].Path == "" {
		t.Fatalf("sources = %#v, want one source with path", sources)
	}
	got, err := os.ReadFile(sources[0].Path)
	if err != nil {
		t.Fatalf("read uploaded source: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("uploaded source = %q, want %q", got, payload)
	}
}

func newUploadBoundaryServer(t *testing.T, hooks uploadHandlerHooks, schedule func(int64, func()) error) (*server, http.Handler, int64, string, func()) {
	_, server, handler, projectID, token, cleanup := newUploadBoundaryServerWithStore(t, hooks, schedule)
	return server, handler, projectID, token, cleanup
}

func newUploadBoundaryServerWithStore(t *testing.T, hooks uploadHandlerHooks, schedule func(int64, func()) error) (*store.Store, *server, http.Handler, int64, string, func()) {
	t.Helper()
	dataDir := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if err != nil {
		_ = st.Close()
		t.Fatalf("hash password: %v", err)
	}
	a := auth.New("admin", string(hash))
	project, err := st.CreateProject("upload failure boundary")
	if err != nil {
		_ = st.Close()
		t.Fatalf("create project: %v", err)
	}
	deps := Deps{
		Store: st, Auth: a, FPS: 30, SessionLocker: session.New(), DataDir: dataDir,
		MediaRoots: []string{dataDir}, ScheduleImportFn: schedule,
	}
	server, handler := newServerWithRoutesAndHooks(deps, hooks)
	return st, server, handler, project.ID, a.NewSession(), func() {
		server.WaitImports()
		_ = st.Close()
	}
}

func newUploadBoundaryRequest(t *testing.T, projectID int64, token string, payload []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "failure-boundary.mp4")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("close multipart form: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/upload", projectID), bytes.NewReader(body.Bytes()))
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
	return req
}

func captureUploadBoundaryLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	original := log.Writer()
	buffer := &bytes.Buffer{}
	log.SetOutput(buffer)
	t.Cleanup(func() { log.SetOutput(original) })
	return buffer
}

type uploadBoundaryLogWriter struct {
	mu           sync.Mutex
	buffer       bytes.Buffer
	logged       chan struct{}
	loggedOnce   sync.Once
	done         <-chan struct{}
	doneObserved atomic.Bool
}

func (w *uploadBoundaryLogWriter) Write(p []byte) (int, error) {
	select {
	case <-w.done:
		w.doneObserved.Store(true)
	default:
	}
	w.mu.Lock()
	count, err := w.buffer.Write(p)
	w.mu.Unlock()
	w.loggedOnce.Do(func() { close(w.logged) })
	return count, err
}

func (w *uploadBoundaryLogWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buffer.String()
}

func assertGenericUploadFailure(t *testing.T, recorder *httptest.ResponseRecorder, forbidden ...string) {
	t.Helper()
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("upload status = %d, body = %s, want 500", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "internal error") {
		t.Fatalf("upload body = %q, want generic error", body)
	}
	for _, value := range forbidden {
		if value != "" && strings.Contains(body, value) {
			t.Fatalf("upload body = %q, must not contain %q", body, value)
		}
	}
}

func slicesEqual(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

type unexpectedUploadBody struct {
	read bool
}

func (b *unexpectedUploadBody) Read([]byte) (int, error) {
	b.read = true
	return 0, errors.New("oversized upload body was read")
}
func (*unexpectedUploadBody) Close() error { return nil }

func TestUploadRejectsOversizedContentLengthWithoutReading(t *testing.T) {
	_, handler, projectID, token, cleanup := newUploadBoundaryServer(t, uploadHandlerHooks{}, nil)
	defer cleanup()
	req := newUploadBoundaryRequest(t, projectID, token, nil)
	body := &unexpectedUploadBody{}
	req.Body = body
	req.ContentLength = (2 << 30) + (1 << 20)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge || body.read {
		t.Fatalf("oversized upload: status=%d body read=%v", rec.Code, body.read)
	}
}

func TestUploadStreamsBeforeMultipartEnds(t *testing.T) {
	opened := make(chan string, 1)
	hooks := uploadHandlerHooks{fileOps: uploadFileOps{
		createTemp: func(dir, pattern string) (uploadTempFile, error) {
			opened <- dir
			return os.CreateTemp(dir, pattern)
		},
	}}
	s, handler, projectID, token, cleanup := newUploadBoundaryServer(t, hooks, nil)
	defer cleanup()
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/upload", projectID), reader)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
	rec := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		handler.ServeHTTP(rec, req)
	}()
	sendTail := make(chan struct{})
	writeError := make(chan error, 1)
	go func() {
		part, err := form.CreateFormFile("file", "synthetic.mp4")
		if err == nil {
			_, err = io.WriteString(part, "upload proof")
		}
		<-sendTail
		if err == nil {
			err = form.Close()
		}
		writeError <- err
		_ = writer.CloseWithError(err)
	}()
	select {
	case path := <-opened:
		if path != filepath.Join(s.d.DataDir, "uploads") {
			t.Error("upload did not write into its data directory")
		}
	case <-time.After(2 * time.Second):
		t.Error("upload read ahead of file creation and did not stream")
	}
	close(sendTail)
	if err := <-writeError; err != nil {
		t.Fatal(err)
	}
	<-finished
	if rec.Code != http.StatusAccepted {
		t.Fatalf("upload status %d, expected accepted", rec.Code)
	}
}

type uploadZeroBytes struct{}

func (uploadZeroBytes) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestUploadChunkedFileLimitRemovesPartial(t *testing.T) {
	hooks := uploadHandlerHooks{fileOps: uploadFileOps{
		// Exercise the actual 2 GB limit with streamed fixture bytes and no large file on disk.
		copy: func(_ io.Writer, input io.Reader) (int64, error) {
			return io.Copy(io.Discard, input)
		},
	}}
	st, s, handler, projectID, token, cleanup := newUploadBoundaryServerWithStore(t, hooks, nil)
	defer cleanup()
	var formBytes bytes.Buffer
	form := multipart.NewWriter(&formBytes)
	if _, err := form.CreateFormFile("file", "large.mp4"); err != nil {
		t.Fatal(err)
	}
	headerLen := formBytes.Len()
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	header, footer := formBytes.Bytes()[:headerLen], formBytes.Bytes()[headerLen:]
	payload := io.MultiReader(bytes.NewReader(header), io.LimitReader(uploadZeroBytes{}, maxUploadSize+1), bytes.NewReader(footer))
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/sources/upload", projectID), payload)
	req.ContentLength = -1
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked upload: status %d, expected 413", rec.Code)
	}
	files, err := os.ReadDir(filepath.Join(s.d.DataDir, "uploads"))
	if err != nil || len(files) != 0 {
		t.Fatalf("partial upload was retained: files=%d (%v)", len(files), err)
	}
	sources, err := st.ListSources(projectID)
	if err != nil || len(sources) != 0 {
		t.Fatalf("partial upload published a source: %d (%v)", len(sources), err)
	}
}

func TestUploadRestartReclaimsOnlyOwnedPartialFiles(t *testing.T) {
	if data := os.Getenv("NDC_UPLOAD_CRASH_FIXTURE"); data != "" {
		st, err := store.Open(filepath.Join(data, "app.db"))
		if err != nil {
			t.Fatal(err)
		}
		project, err := st.CreateProject("未完成上传")
		if err != nil {
			t.Fatal(err)
		}
		a := auth.New("admin", "")
		_, handler := newServerWithRoutesAndHooks(Deps{Store: st, Auth: a, DataDir: data}, uploadHandlerHooks{
			fileOps: uploadFileOps{copy: func(out io.Writer, in io.Reader) (int64, error) {
				n, err := io.CopyN(out, in, 7)
				if err != nil {
					return n, err
				}
				os.Exit(76) // simulate an abrupt container exit without handler defers
				return n, nil
			}},
		})
		handler.ServeHTTP(httptest.NewRecorder(), newUploadBoundaryRequest(t, project.ID, a.NewSession(), []byte("partial fixture payload")))
		t.Fatal("test process never interrupted the upload")
	}
	if !confirmedCleanupSupported {
		t.Skip("startup requires filesystem ownership receipts")
	}
	data := canonicalTransferTempDir(t)
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestUploadRestartReclaimsOnlyOwnedPartialFiles$")
	cmd.Env = append(os.Environ(), "NDC_UPLOAD_CRASH_FIXTURE="+data)
	if out, err := cmd.CombinedOutput(); err == nil || cmd.ProcessState.ExitCode() != 76 {
		t.Fatalf("expected process interruption during upload: %v %s", err, out)
	}
	root := filepath.Join(data, "uploads")
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || !entries[0].Type().IsRegular() {
		t.Fatalf("expected exactly one interrupted staging file: %v (%v)", entries, err)
	}
	partial := filepath.Join(root, entries[0].Name())
	assertStagingContents(t, partial, "partial")
	st, err := store.Open(filepath.Join(data, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if sources, err := st.ListAllSources(); err != nil || len(sources) != 0 {
		t.Fatalf("interrupted request published a source: %+v (%v)", sources, err)
	}
	permanent := filepath.Join(root, "source-103.mp4")
	unowned := filepath.Join(root, ".uploading-194.mp4")
	s1Write(t, permanent, "previously accepted upload")
	s1Write(t, unowned, "file with no application receipt")
	old := time.Now().Add(-48 * time.Hour)
	for _, path := range []string{partial, permanent, unowned} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	removed := physicalCleanupCount(t, root, 1)
	result, err := CleanupStaleImportArtifacts(data, st, DefaultStagingCleanupAge)
	if err != nil || result.Removed != removed || result.Protected != 2-removed || result.Failed != 0 || result.Pending != 0 {
		t.Errorf("startup must reclaim only the interrupted upload: %+v (%v)", result, err)
	}
	assertPhysicalCleanup(t, partial)
	assertStagingContents(t, permanent, "previously accepted upload")
	assertStagingContents(t, unowned, "file with no application receipt")
}

func TestUploadRestartsBetweenDatabaseAndPublication(t *testing.T) {
	const crashFixture = "NDC_UPLOAD_PUBLICATION_CRASH_FIXTURE"
	if data := os.Getenv(crashFixture); data != "" {
		st, err := store.Open(filepath.Join(data, "app.db"))
		if err != nil {
			t.Fatal(err)
		}
		project, err := st.CreateProject("上传提交被中断")
		if err != nil {
			t.Fatal(err)
		}
		movie, err := os.ReadFile(filepath.Join(data, "test-input.mp4"))
		if err != nil {
			t.Fatal(err)
		}
		a := auth.New("admin", "")
		_, handler := newServerWithRoutesAndHooks(Deps{Store: st, Auth: a, DataDir: data}, uploadHandlerHooks{
			createSource: func(pid int64, path, name, digest string) (*store.Source, error) {
				src, err := st.CreateUploadedSource(pid, path, name, digest)
				if err == nil {
					os.Exit(77)
				}
				return src, err
			},
		})
		req := newUploadBoundaryRequest(t, project.ID, a.NewSession(), movie)
		handler.ServeHTTP(httptest.NewRecorder(), req)
		t.Fatal("did not interrupt the upload after the SQLite commit")
	}
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is needed for the upload regression", bin)
		}
	}
	data := canonicalTransferTempDir(t)
	input := filepath.Join(data, "test-input.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=blue:s=160x90:r=30:d=1",
		"-c:v", "libx264", "-threads:v", "1", input)
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestUploadRestartsBetweenDatabaseAndPublication$")
	cmd.Env = append(os.Environ(), crashFixture+"="+data)
	if out, err := cmd.CombinedOutput(); err == nil || cmd.ProcessState.ExitCode() != 77 {
		t.Fatalf("expected process interruption after database commit: %v %s", err, out)
	}
	st, err := store.Open(filepath.Join(data, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sources, err := st.ListAllSources()
	if err != nil || len(sources) != 1 {
		t.Fatalf("expected one uploaded record before publication: %+v (%v)", sources, err)
	}
	record := sources[0]
	if _, err := os.Stat(record.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file published before interruption: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(data, "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if isUploadStagingName(entry.Name()) {
			old := time.Now().Add(-48 * time.Hour)
			if err := os.Chtimes(filepath.Join(data, "uploads", entry.Name()), old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	var recovered []RecoveredUpload
	for range 2 {
		result, err := CleanupStaleImportArtifacts(data, st, DefaultStagingCleanupAge)
		if err != nil {
			t.Fatal(err)
		}
		recovered = result.RecoveredUploads
		if _, _, err := st.RecoverStaleStatus(); err != nil {
			t.Fatal(err)
		}
	}
	got, err := media.ContentHash(record.Path)
	want, fixtureErr := media.ContentHash(input)
	if err != nil || fixtureErr != nil || got != want {
		t.Fatalf("startup must make the full received file reusable at its registered path: %q (%v), want %q (%v)", got, err, want, fixtureErr)
	}
	if meta, err := media.ProbeMetadata(t.Context(), "ffprobe", record.Path); err != nil || meta.Width != 160 || meta.Height != 90 {
		t.Errorf("recovered file is not the original video: %+v (%v)", meta, err)
	}
	sources, err = st.ListAllSources()
	if err != nil || len(sources) != 1 || sources[0].ID != record.ID || sources[0].DisplayName != record.DisplayName {
		t.Errorf("recovery duplicated the upload or lost its name: %+v (%v)", sources, err)
	}
	a := auth.New("admin", "")
	var queued atomic.Int32
	s, handler := NewWithServer(Deps{Store: st, Auth: a, DataDir: data, FFmpegBin: "ffmpeg", FFprobe: "ffprobe",
		ScheduleImportFn: func(_ int64, fn func()) error {
			queued.Add(1)
			go fn()
			return nil
		},
	})
	defer s.BeginShutdown()
	if n := s.ResumeRecoveredUploads(recovered); n != 1 {
		t.Fatalf("expected one resumed import, got %d", n)
	}
	if !s.WaitImportsTimeout(20 * time.Second) {
		t.Fatal("resumed import did not finish")
	}
	row, err := st.GetSource(record.ID)
	if err != nil || row == nil || row.Status != "ready" || row.ContentHash != want || row.ProxyPath == "" {
		t.Fatalf("resumed source is not ready with its original media: %+v (%v)", row, err)
	}
	if result, err := CleanupStaleImportArtifacts(data, st, DefaultStagingCleanupAge); err != nil || len(result.RecoveredUploads) != 0 {
		t.Errorf("ready upload was queued a second time: %+v (%v)", result, err)
	}
	payload, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, newUploadBoundaryRequest(t, record.ProjectID, a.NewSession(), payload))
	var retried store.Source
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &retried) != nil || retried.ID != record.ID {
		t.Errorf("retry after lost response must return the recovered source %d: %d %s", record.ID, rec.Code, rec.Body)
	}
	if !s.WaitImportsTimeout(20 * time.Second) {
		t.Fatal("retry left an active import")
	}
	if sources, err := st.ListSources(record.ProjectID); err != nil || len(sources) != 1 || queued.Load() != 1 {
		t.Errorf("retry created another source or transcode: %d sources, %d jobs (%v)", len(sources), queued.Load(), err)
	}
	if files, err := os.ReadDir(filepath.Join(data, "uploads")); err != nil || len(files) != 1 || files[0].Name() != filepath.Base(record.Path) {
		t.Errorf("retry left a second media copy: %v (%v)", files, err)
	}
}

func TestAcceptedUploadRemainsRecoverableUntilImportEnds(t *testing.T) {
	const fixtureKey = "NDC_ACCEPTED_UPLOAD_CRASH_FIXTURE"
	if data := os.Getenv(fixtureKey); data != "" {
		st, err := store.Open(filepath.Join(data, "app.db"))
		if err != nil {
			t.Fatal(err)
		}
		project, err := st.CreateProject("上传已经受理")
		if err != nil {
			t.Fatal(err)
		}
		a := auth.New("admin", "")
		var scheduled int
		_, handler := NewWithServer(Deps{Store: st, Auth: a, DataDir: data, ScheduleImportFn: func(int64, func()) error {
			scheduled++
			return nil
		}})
		for range 2 {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, newUploadBoundaryRequest(t, project.ID, a.NewSession(), []byte("fully received queued video")))
			if rec.Code != http.StatusAccepted {
				t.Fatalf("accept upload: %d %s", rec.Code, rec.Body)
			}
		}
		if scheduled != 1 {
			t.Errorf("identical uploads while queued scheduled %d jobs, want one", scheduled)
			os.Exit(79)
		}
		os.Exit(78)
	}
	data := canonicalTransferTempDir(t)
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestAcceptedUploadRemainsRecoverableUntilImportEnds$")
	cmd.Env = append(os.Environ(), fixtureKey+"="+data)
	out, err := cmd.CombinedOutput()
	if err == nil || cmd.ProcessState.ExitCode() != 78 {
		t.Errorf("expected one accepted queued upload before abrupt exit: %v %s", err, out)
	}
	st, err := store.Open(filepath.Join(data, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if sources, err := st.ListAllSources(); err != nil || len(sources) != 1 || sources[0].Status != "pending" {
		t.Errorf("expected one pending source after admission: %+v (%v)", sources, err)
	}
	result, err := CleanupStaleImportArtifacts(data, st, DefaultStagingCleanupAge)
	if err != nil || len(result.RecoveredUploads) != 1 {
		t.Fatalf("accepted queued upload is not recoverable: %+v (%v)", result, err)
	}
}

func TestUploadRecoveryQueuesOneAttemptPerSource(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is needed for the upload regression", bin)
		}
	}
	fixture := filepath.Join(t.TempDir(), "import.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=640x480:r=30:d=1", "-c:v", "libx264", "-threads:v", "1", fixture)
	movie, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, retry := range []bool{true, false} {
		name := "historical duplicate receipts"
		if retry {
			name = "queue timeout then retry"
		}
		t.Run(name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			st, err := store.Open(filepath.Join(data, "app.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			project, err := st.CreateProject("重启恢复一次上传")
			if err != nil {
				t.Fatal(err)
			}
			a := auth.New("admin", "")
			var queued []func()
			deps := Deps{Store: st, Auth: a, DataDir: data, FFmpegBin: "ffmpeg", FFprobe: "ffprobe",
				ScheduleImportFn: func(_ int64, run func()) error {
					queued = append(queued, run)
					return nil
				},
			}
			s, handler := NewWithServer(deps)
			defer s.BeginShutdown()
			upload := func() store.Source {
				t.Helper()
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, newUploadBoundaryRequest(t, project.ID, a.NewSession(), movie))
				var src store.Source
				if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &src) != nil || src.Status != "pending" {
					t.Fatalf("upload was not accepted: %d %s", rec.Code, rec.Body)
				}
				return src
			}
			parentCtx := s.shutdownCtx
			expired := make(chan struct{})
			if retry {
				s.shutdownCtx = controlledImportDeadline{Context: context.Background(), expired: expired}
			}
			source := upload()
			if retry {
				registry := s.importTaskRegistry()
				registry.mu.Lock()
				var first *importTask
				for task := range registry.bySource[source.ID] {
					first = task
				}
				registry.mu.Unlock()
				if first == nil {
					t.Fatal("upload was not queued")
				}
				close(expired)
				select {
				case <-first.done:
				case <-time.After(2 * time.Second):
					t.Fatal("queued attempt did not time out")
				}
				s.shutdownCtx = parentCtx
				if current, err := st.GetSource(source.ID); err != nil || current.Status != "failed" {
					t.Fatalf("expired attempt must be failed before retry: %+v (%v)", current, err)
				}
				if retried := upload(); retried.ID != source.ID {
					t.Fatalf("retry created a second source: %+v", retried)
				}
				if generation, err := st.GetSourceImportGeneration(source.ID); err != nil || generation <= first.generation {
					t.Errorf("retry must supersede the expired generation %d, got %d (%v)", first.generation, generation, err)
				} else if updated, err := st.FailPendingSourceImport(source.ID, project.ID, first.generation); err != nil || updated {
					t.Errorf("old timeout must leave the new queued attempt pending: %t (%v)", updated, err)
				}
			} else {
				root, err := openUploadRoot(data)
				if err != nil {
					t.Fatal(err)
				}
				defer root.Close()
				publication := uploadPublication{ProjectID: project.ID, FinalName: filepath.Base(source.Path), ContentHash: source.ContentHash}
				if _, err := saveUploadPublication(root, ".uploading-986754.mp4", publication); err != nil {
					t.Fatal(err)
				}
			}
			// Stop before either queued attempt transcodes. Their recovery receipts survive.
			s.BeginShutdown()
			for _, run := range queued {
				run()
			}
			queued = nil
			result, err := CleanupStaleImportArtifacts(data, st, DefaultStagingCleanupAge)
			if err != nil || len(result.RecoveredUploads) != 1 {
				t.Errorf("expected one recoverable attempt, got %+v (%v)", result.RecoveredUploads, err)
			}
			if _, _, err := st.RecoverStaleStatus(); err != nil {
				t.Fatal(err)
			}
			restarted, _ := NewWithServer(deps)
			defer restarted.BeginShutdown()
			if n := restarted.ResumeRecoveredUploads(result.RecoveredUploads); n != 1 || len(queued) != 1 {
				t.Errorf("restart queued %d attempts (%d callbacks), want one", n, len(queued))
			}
			for _, run := range queued {
				run()
			}
			current, err := st.GetSource(source.ID)
			if err != nil || current.Status != "ready" || current.ProxyPath == "" || current.DurationSec <= 0 || current.ContentHash != source.ContentHash {
				t.Fatalf("recovered source must be ready with its own metadata: %+v (%v)", current, err)
			}
			files, err := os.ReadDir(filepath.Join(data, "uploads"))
			if err != nil || len(files) != 1 || files[0].Name() != filepath.Base(source.Path) {
				t.Errorf("only the original should remain after recovery: %v (%v)", files, err)
			}
			proxies, err := os.ReadDir(filepath.Join(data, "proxy"))
			if err != nil || len(proxies) != 2 || current.Proxy480 == "" {
				t.Errorf("expected one pair of proxies: %v (%v)", proxies, err)
			}
		})
	}
}

func TestUploadRecoveryKeepsTheOriginalSourceWhenPathsAreShared(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is needed for the upload regression", bin)
		}
	}
	fixture := filepath.Join(t.TempDir(), "video.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=1", "-c:v", "libx264", "-threads:v", "1", fixture)
	movie, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := media.ContentHash(fixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"accepted upload", "both sources at the same retry generation", "unique legacy receipt", "ambiguous legacy receipt", "competing generations in a legacy receipt"} {
		t.Run(scenario, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			st, err := store.Open(filepath.Join(data, "app.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			project, err := st.CreateProject("共享上传原片")
			if err != nil {
				t.Fatal(err)
			}
			alias, err := st.CreateSource(project.ID, fixture)
			if err != nil {
				t.Fatal(err)
			}
			a := auth.New("admin", "")
			var queued []func()
			deps := Deps{Store: st, Auth: a, DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe",
				ScheduleImportFn: func(_ int64, run func()) error {
					queued = append(queued, run)
					return nil
				},
			}
			upload := func(handler http.Handler) store.Source {
				t.Helper()
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, newUploadBoundaryRequest(t, project.ID, a.NewSession(), movie))
				var src store.Source
				if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &src) != nil {
					t.Fatalf("upload was not accepted: %d %s", rec.Code, rec.Body)
				}
				return src
			}
			first, handler := NewWithServer(deps)
			defer first.BeginShutdown()
			var original store.Source
			const legacyStage = ".uploading-401724.mp4"
			const legacyRetryStage = ".uploading-401725.mp4"
			if strings.HasSuffix(scenario, "legacy receipt") {
				root, err := openUploadRoot(data)
				if err != nil {
					t.Fatal(err)
				}
				defer root.Close()
				name := "source-ABCDEFGHIJKLMNOPQRSTUVWXYZ.mp4"
				path := filepath.Join(data, "uploads", name)
				if err := root.WriteFile(name, movie, 0o600); err != nil {
					t.Fatal(err)
				}
				// A row and receipt from before upload identity was recorded.
				source, err := st.CreateSource(project.ID, path)
				if err != nil {
					t.Fatal(err)
				}
				if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{Status: "pending", ContentHash: digest}); err != nil {
					t.Fatal(err)
				}
				_, err = saveUploadPublication(root, legacyStage, uploadPublication{ProjectID: project.ID, FinalName: name, ContentHash: digest})
				if err != nil {
					t.Fatal(err)
				}
				if scenario == "competing generations in a legacy receipt" {
					if _, err := saveUploadPublication(root, legacyRetryStage, uploadPublication{
						ProjectID: project.ID, FinalName: name, ContentHash: digest, Generation: 2,
					}); err != nil {
						t.Fatal(err)
					}
				}
				original = *source
			} else {
				original = upload(handler)
				if original.Status != "pending" {
					t.Fatalf("accepted source was not pending: %+v", original)
				}
				if scenario == "both sources at the same retry generation" {
					if updated, err := st.FailPendingSourceImport(original.ID, project.ID, 1); err != nil || !updated {
						t.Fatalf("simulate first queue timeout: %t (%v)", updated, err)
					}
					if result := upload(handler); result.ID != original.ID || result.Status != "pending" {
						t.Fatalf("retry should queue the same source: %+v", result)
					}
				}
			}
			if err := st.RelinkSource(alias.ID, original.Path, store.SourceMeta{Status: "ready", ContentHash: digest, DurationSec: 1, FrameCount: 30}); err != nil {
				t.Fatal(err)
			}
			if scenario == "ambiguous legacy receipt" {
				if _, err := st.Exec("UPDATE sources SET import_generation=1 WHERE id=?", alias.ID); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "accepted upload" || scenario == "both sources at the same retry generation" {
				if repeated := upload(handler); repeated.ID != original.ID {
					t.Errorf("retry returned alias %d instead of the accepted upload %d", repeated.ID, original.ID)
				}
			}
			first.BeginShutdown()
			for _, run := range queued {
				run()
			}
			queued = nil
			result, err := CleanupStaleImportArtifacts(data, st, DefaultStagingCleanupAge)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "ambiguous legacy receipt" || scenario == "competing generations in a legacy receipt" {
				if len(result.RecoveredUploads) != 0 {
					t.Errorf("ambiguous receipt selected a source: %+v", result.RecoveredUploads)
				}
				stages := []string{legacyStage}
				if scenario == "competing generations in a legacy receipt" {
					stages = append(stages, legacyRetryStage)
				}
				for _, stage := range stages {
					marker := filepath.Join(data, "uploads", uploadPublicationName(stage))
					if _, err := os.Stat(marker); err != nil {
						t.Errorf("ambiguous receipt must be retained: %v", err)
					}
				}
				assertStagingContents(t, original.Path, string(movie))
				return
			}
			if len(result.RecoveredUploads) != 1 || result.RecoveredUploads[0].sourceID != original.ID {
				t.Fatalf("startup must retain the receipt for source %d, got %+v", original.ID, result.RecoveredUploads)
			}
			if _, _, err := st.RecoverStaleStatus(); err != nil {
				t.Fatal(err)
			}
			restarted, handler := NewWithServer(deps)
			defer restarted.BeginShutdown()
			if count := restarted.ResumeRecoveredUploads(result.RecoveredUploads); count != 1 || len(queued) != 1 {
				t.Fatalf("expected one resumed import, got %d (%d callbacks)", count, len(queued))
			}
			queued[0]()
			if src, err := st.GetSource(original.ID); err != nil || src.Status != "ready" || src.ProxyPath == "" || src.ContentHash != digest {
				t.Errorf("the accepted upload was not recovered: %+v (%v)", src, err)
			}
			if src, err := st.GetSource(alias.ID); err != nil || src.Status != "ready" || src.ProxyPath != "" || src.FrameCount != 30 || src.DurationSec != 1 {
				t.Errorf("recovery modified the relinked source: %+v (%v)", src, err)
			}
			if repeated := upload(handler); repeated.ID != original.ID || repeated.Status != "ready" || len(queued) != 1 {
				t.Errorf("repeating a recovered upload must reuse %d without scheduling more work: %+v (%d callbacks)", original.ID, repeated, len(queued))
			}
			assertStagingContents(t, original.Path, string(movie))
		})
	}
}

func TestStaleUploadCleanupManualAndAfterArchive(t *testing.T) {
	if !confirmedCleanupSupported || physicalCleanupCount(t, t.TempDir(), 1) == 0 {
		t.Skip("requires ownership attributes and safe removal support")
	}
	data := canonicalTransferTempDir(t)
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestUploadRestartReclaimsOnlyOwnedPartialFiles$")
	cmd.Env = append(os.Environ(), "NDC_UPLOAD_CRASH_FIXTURE="+data)
	if out, err := cmd.CombinedOutput(); err == nil || cmd.ProcessState.ExitCode() != 76 {
		t.Fatalf("expected interruption during upload: %v %s", err, out)
	}
	uploads := filepath.Join(data, "uploads")
	files, err := os.ReadDir(uploads)
	if err != nil || len(files) != 1 || !files[0].Type().IsRegular() {
		t.Fatalf("expected one partial upload: %v (%v)", files, err)
	}
	partialName := files[0].Name()
	partial := filepath.Join(uploads, partialName)
	st, err := store.Open(filepath.Join(data, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := CleanupStaleImportArtifacts(data, st, DefaultStagingCleanupAge); err != nil || got.Removed != 0 {
		t.Fatalf("young partial must survive an immediate restart: %+v (%v)", got, err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	safe := map[string]string{"source-saved.mp4": "accepted", ".uploading-194.mp4": "without ownership"}
	for name, body := range safe {
		s1Write(t, filepath.Join(uploads, name), body)
	}
	old := time.Now().Add(-48 * time.Hour)
	for _, name := range []string{partialName, "source-saved.mp4", ".uploading-194.mp4"} {
		if err := os.Chtimes(filepath.Join(uploads, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	runTar := func(args ...string) {
		t.Helper()
		if output, err := exec.CommandContext(t.Context(), "tar", args...).CombinedOutput(); err != nil {
			t.Fatalf("archive fixture: %v %s", err, output)
		}
	}
	runTar("--xattrs", "--xattrs-include=user.new_docket_cut.staging", "-czf", archive, "-C", data, ".")

	t.Run("默认设置下的手动清理", func(t *testing.T) {
		_, srv, _ := rc1MediaServer(t, Deps{DataDir: data})
		client := historyTestClient(t, srv)
		code, body := historyRequest(t, client, http.MethodPost, srv.URL+"/api/storage/cleanup", `{"confirm":true}`)
		var result cleanup.Result
		if code != http.StatusOK || json.Unmarshal(body, &result) != nil || result.DeletedFiles != 1 || result.FreedBytes != 7 {
			t.Errorf("manual cleanup did not reclaim the exact expired partial: %d %s", code, body)
		}
		assertPhysicalCleanup(t, partial)
		for name, body := range safe {
			assertStagingContents(t, filepath.Join(uploads, name), body)
		}
	})
	t.Run("恢复备份后仍识别暂存归属", func(t *testing.T) {
		restored := canonicalTransferTempDir(t)
		runTar("--xattrs", "--xattrs-include=user.new_docket_cut.staging", "-xzf", archive, "-C", restored)
		restoredStore, err := store.Open(filepath.Join(restored, "app.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer restoredStore.Close()
		result, err := CleanupStaleImportArtifacts(restored, restoredStore, DefaultStagingCleanupAge)
		if err != nil || result.Removed != 1 || result.Protected != 1 {
			t.Errorf("restored partial lost its ownership: %+v (%v)", result, err)
		}
		assertPhysicalCleanup(t, filepath.Join(restored, "uploads", partialName))
		for name, body := range safe {
			assertStagingContents(t, filepath.Join(restored, "uploads", name), body)
		}
	})
}

func TestManualCleanupReportsActiveUploadInsteadOfEmptyScan(t *testing.T) {
	if !confirmedCleanupSupported || physicalCleanupCount(t, t.TempDir(), 1) == 0 {
		t.Skip("requires ownership attributes and safe removal support")
	}
	data := canonicalTransferTempDir(t)
	stage := filepath.Join(data, "uploads", ".uploading-42.mp4")
	s1Write(t, stage, "old partial")
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(stage, old, old); err != nil {
		t.Fatal(err)
	}
	recordStagingOwner(stage, uploadStagingKind, filepath.Base(stage))
	s, srv, _ := rc1MediaServer(t, Deps{DataDir: data})
	client := historyTestClient(t, srv)
	url := srv.URL + "/api/storage/cleanup"
	s.uploadStagingMu.RLock()
	status, body := historyRequest(t, client, http.MethodPost, url, `{"confirm":true}`)
	s.uploadStagingMu.RUnlock()
	if status != http.StatusOK || !strings.Contains(string(body), `"upload_staging_deferred":true`) || strings.Contains(string(body), "cleanup_not_configured") {
		t.Errorf("cleanup must indicate the active upload prevented the scan: %d %s", status, body)
	}
	assertStagingContents(t, stage, "old partial")
	status, body = historyRequest(t, client, http.MethodPost, url, `{"confirm":true}`)
	var result cleanup.Result
	if status != http.StatusOK || json.Unmarshal(body, &result) != nil || result.DeletedFiles != 1 {
		t.Errorf("retry after the upload did not reclaim the expired partial: %d %s", status, body)
	}
	assertPhysicalCleanup(t, stage)
}

func TestUploadPublishCollisionKeepsUnrelatedMedia(t *testing.T) {
	var st *store.Store
	var occupied string
	st, _, handler, projectID, token, cleanup := newUploadBoundaryServerWithStore(t, uploadHandlerHooks{
		createSource: func(pid int64, path, name, digest string) (*store.Source, error) {
			src, err := st.CreateUploadedSource(pid, path, name, digest)
			if err != nil {
				return nil, err
			}
			occupied = path
			return src, os.WriteFile(path, []byte("other video"), 0o600)
		},
	}, nil)
	defer cleanup()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, newUploadBoundaryRequest(t, projectID, token, []byte("new upload")))
	if rec.Code != http.StatusInternalServerError || occupied == "" {
		t.Fatalf("collision was not refused: %d %s", rec.Code, rec.Body)
	}
	assertStagingContents(t, occupied, "other video")
	if list, err := st.ListSources(projectID); err != nil || len(list) != 0 {
		t.Errorf("failed publication must not register the existing file: %+v (%v)", list, err)
	}
	if entries, err := os.ReadDir(filepath.Dir(occupied)); err != nil || len(entries) != 1 {
		t.Errorf("failed publication left staging files: %v (%v)", entries, err)
	}
}

func TestIncompleteUploadIsUnavailableToMediaBrowser(t *testing.T) {
	data := canonicalTransferTempDir(t)
	uploads := filepath.Join(data, "uploads")
	partial := filepath.Join(uploads, ".uploading-194.mp4")
	permanent := filepath.Join(uploads, "source-103.mp4")
	s1Write(t, partial, "still uploading")
	s1Write(t, permanent, "already received")
	_, srv, _ := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}})
	client := historyTestClient(t, srv)
	code, response := historyRequest(t, client, http.MethodGet, srv.URL+"/api/browse?path="+url.QueryEscape(uploads), "")
	if code != http.StatusOK || strings.Contains(string(response), filepath.Base(partial)) || !strings.Contains(string(response), filepath.Base(permanent)) {
		t.Errorf("browse exposed incomplete bytes: %d %s", code, response)
	}
	if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+"/api/preview-file?path="+url.QueryEscape(partial), ""); code != http.StatusForbidden {
		t.Errorf("preview exposed unregistered upload: %d", code)
	}
}
