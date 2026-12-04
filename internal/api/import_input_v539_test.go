package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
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
	"videoeditor/internal/jobs"
	"videoeditor/internal/media"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// TestImportSourceDoesNotProcessReplacedPath 验证异步导入持有请求时打开的输入句柄，
// 请求返回后替换原始路径会被检测并拒绝，不会把变更内容交给媒体处理链路。
// 队列屏障保证替换发生在 HTTP 请求完成之后、异步任务开始之前；替换保持文件大小、头部和尾部
// 不变，只修改中间内容，用于复现 quick_hash 不足以证明完整内容不可变的 P1。
func TestImportSourceDoesNotProcessReplacedPath(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	originalPath := filepath.Join(mediaDir, "clip.mp4")
	originalContent := bytes.Repeat([]byte("o"), 2*64*1024+1)
	if err := os.WriteFile(originalPath, originalContent, 0o644); err != nil {
		t.Fatalf("write original media: %v", err)
	}

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	a := auth.New("admin", string(hash))

	blockStarted := make(chan struct{})
	release := make(chan struct{})
	q := jobs.New(1, func(job jobs.Job) {
		if job.ID != 999 {
			return
		}
		close(blockStarted)
		<-release
	})
	t.Cleanup(q.Close)
	if !q.TrySubmit(jobs.Job{ID: 999, Kind: "test-barrier"}, nil) {
		t.Fatal("submit queue barrier")
	}
	<-blockStarted

	var probeCalled atomic.Bool
	var probedPath atomic.Value
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		probeCalled.Store(true)
		probedPath.Store(in)
		return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
	}
	srv, handler := NewWithServer(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		DataDir:       dataDir,
		MediaRoots:    []string{mediaDir},
		Jobs:          q,
		ProbeFn:       mockProbe,
		FFmpegBin:     "ffmpeg-does-not-exist",
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		r, err := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return r
	}

	resp := post("/login", `{"username":"admin","password":"pw"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"TOCTOU"}`)
	if resp.StatusCode != http.StatusCreated {
		resp.Body.Close()
		t.Fatalf("create project want 201 got %d", resp.StatusCode)
	}
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	resp = post("/projects/"+itoa(project.ID)+"/sources/import", `{"path":"`+escapeJSON(originalPath)+`"}`)
	if resp.StatusCode != http.StatusAccepted {
		resp.Body.Close()
		t.Fatalf("import want 202 got %d", resp.StatusCode)
	}
	var source store.Source
	if err := json.NewDecoder(resp.Body).Decode(&source); err != nil {
		resp.Body.Close()
		t.Fatalf("decode source: %v", err)
	}
	resp.Body.Close()

	replacementContent := append([]byte(nil), originalContent...)
	replacementContent[len(replacementContent)/2] = 'r'
	if err := os.WriteFile(originalPath, replacementContent, 0o644); err != nil {
		t.Fatalf("replace media after request: %v", err)
	}
	close(release)
	srv.WaitImports()

	if probeCalled.Load() {
		t.Fatalf("ProbeFn must not consume changed source path %q", probedPath.Load())
	}
	updated, err := st.GetSource(source.ID)
	if err != nil {
		t.Fatalf("get source after replacement: %v", err)
	}
	if updated.Status != "failed" {
		t.Fatalf("replaced source status = %q, want failed", updated.Status)
	}
}

// TestImportSourceRejectsSameInodeMiddleMutation 验证同一 inode 在请求后被原地改写、
// 且恢复原修改时间时仍必须 fail-closed；仅依赖 SameFile/size/mtime 不能覆盖该边界。
func TestImportSourceRejectsSameInodeMiddleMutation(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	originalPath := filepath.Join(mediaDir, "clip.mp4")
	originalContent := bytes.Repeat([]byte("o"), 2*64*1024+1)
	if err := os.WriteFile(originalPath, originalContent, 0o644); err != nil {
		t.Fatalf("write original media: %v", err)
	}
	originalInfo, err := os.Stat(originalPath)
	if err != nil {
		t.Fatalf("stat original media: %v", err)
	}

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	a := auth.New("admin", string(hash))

	blockStarted := make(chan struct{})
	release := make(chan struct{})
	q := jobs.New(1, func(job jobs.Job) {
		if job.ID != 999 {
			return
		}
		close(blockStarted)
		<-release
	})
	t.Cleanup(q.Close)
	if !q.TrySubmit(jobs.Job{ID: 999, Kind: "test-barrier"}, nil) {
		t.Fatal("submit queue barrier")
	}
	<-blockStarted

	var probeCalled atomic.Bool
	hashReady := make(chan struct{})
	var hashOnce sync.Once
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		probeCalled.Store(true)
		return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
	}
	srv, handler := NewWithServer(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		DataDir:       dataDir,
		MediaRoots:    []string{mediaDir},
		Jobs:          q,
		ProbeFn:       mockProbe,
		FFmpegBin:     "ffmpeg-does-not-exist",
		ContentHashFileFn: func(_ context.Context, file *os.File) (string, error) {
			hash, err := media.ContentHashFile(file)
			hashOnce.Do(func() { close(hashReady) })
			return hash, err
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, err := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"same inode mutation"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	resp = post("/projects/"+itoa(project.ID)+"/sources/import", `{"path":"`+escapeJSON(originalPath)+`"}`)
	if resp.StatusCode != http.StatusAccepted {
		resp.Body.Close()
		t.Fatalf("import want 202 got %d", resp.StatusCode)
	}
	var source store.Source
	if err := json.NewDecoder(resp.Body).Decode(&source); err != nil {
		resp.Body.Close()
		t.Fatalf("decode source: %v", err)
	}
	resp.Body.Close()
	select {
	case <-hashReady:
	case <-time.After(2 * time.Second):
		t.Fatal("content hash baseline was not captured before mutation")
	}

	mutated := append([]byte(nil), originalContent...)
	mutated[len(mutated)/2] = 'm'
	f, err := os.OpenFile(originalPath, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open media for in-place mutation: %v", err)
	}
	if _, err := f.WriteAt(mutated[len(mutated)/2:len(mutated)/2+1], int64(len(mutated)/2)); err != nil {
		f.Close()
		t.Fatalf("write middle byte: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close mutated media: %v", err)
	}
	if err := os.Chtimes(originalPath, originalInfo.ModTime(), originalInfo.ModTime()); err != nil {
		t.Fatalf("restore media mtime: %v", err)
	}
	currentInfo, err := os.Stat(originalPath)
	if err != nil {
		t.Fatalf("stat mutated media: %v", err)
	}
	if !currentInfo.ModTime().Equal(originalInfo.ModTime()) {
		t.Fatalf("test setup did not restore mtime: got %v want %v", currentInfo.ModTime(), originalInfo.ModTime())
	}

	close(release)
	srv.WaitImports()
	if probeCalled.Load() {
		t.Fatal("ProbeFn consumed same-inode content mutation")
	}
	updated, err := st.GetSource(source.ID)
	if err != nil {
		t.Fatalf("get source after mutation: %v", err)
	}
	if updated.Status != "failed" {
		t.Fatalf("same-inode mutated source status = %q, want failed", updated.Status)
	}
}

// TestSnapshotRejectsReplacedPathIdentity 验证源路径被原子替换时，即使大小和修改时间相同也 fail-closed。
func TestSnapshotRejectsReplacedPathIdentity(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	originalPath := filepath.Join(mediaDir, "clip.mp4")
	replacementPath := filepath.Join(mediaDir, "clip.replacement")
	if err := os.WriteFile(originalPath, bytes.Repeat([]byte("o"), 1024), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	if err := os.WriteFile(replacementPath, bytes.Repeat([]byte("r"), 1024), 0o644); err != nil {
		t.Fatalf("write replacement: %v", err)
	}
	s := &server{d: Deps{DataDir: dataDir, MediaRoots: []string{mediaDir}}}
	input, err := s.openImportInput(originalPath)
	if err != nil {
		t.Fatalf("open import input: %v", err)
	}
	// Windows 持有文件句柄时不允许 rename；直接切换解析后的路径模拟原子替换后的新 inode。
	input.resolvedPath = replacementPath
	_, _, _, _, snapshotErr := s.snapshotImportInputFromHandle(input)
	if snapshotErr == nil {
		t.Fatal("snapshot should reject replacement with a different file identity")
	}
}

// TestRelinkArtifactCleanupSharesRelinkLock 验证旧重链产物清理不会绕过 relinkMu，
// 避免与新重链的引用计数和数据库更新临界区交叉执行。
func TestRelinkArtifactCleanupSharesRelinkLock(t *testing.T) {
	dataDir := t.TempDir()
	s := &server{d: Deps{DataDir: dataDir}}
	outsidePath := filepath.Join(filepath.Dir(dataDir), "outside.mp4")
	s.relinkMu.Lock()
	done := make(chan struct{})
	go func() {
		s.removeUnreferencedRelinkArtifacts([]string{outsidePath})
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("relink artifact cleanup bypassed relinkMu")
	case <-time.After(50 * time.Millisecond):
	}
	s.relinkMu.Unlock()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("relink artifact cleanup did not finish after relinkMu release")
	}
}

// TestRelinkKeepsArtifactsWhenStoreUpdateFails 验证重链数据库更新失败时不提前删除旧代理，
// 避免文件系统与数据库同时处于新旧状态。
func TestRelinkKeepsArtifactsWhenStoreUpdateFails(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	newPath := filepath.Join(mediaDir, "new.mp4")
	if err := os.WriteFile(newPath, []byte("new-content"), 0o644); err != nil {
		t.Fatalf("write new media: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	a := auth.New("admin", string(hash))
	oldProxy := filepath.Join(dataDir, "proxy", "1.mp4")
	if err := os.MkdirAll(filepath.Dir(oldProxy), 0o755); err != nil {
		t.Fatalf("create proxy dir: %v", err)
	}
	if err := os.WriteFile(oldProxy, []byte("old-proxy"), 0o644); err != nil {
		t.Fatalf("write old proxy: %v", err)
	}

	_, handler := NewWithServer(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		DataDir:       dataDir,
		MediaRoots:    []string{mediaDir},
		ProbeFn: func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
		},
		RelinkSourceFn: func(id int64, path string, meta store.SourceMeta) error {
			return errors.New("injected relink store failure")
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}

	post := func(path, body string) *http.Response {
		resp, err := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"relink atomicity"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()
	src, err := st.CreateSource(project.ID, "/old.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	quickHash, err := media.QuickHash(newPath)
	if err != nil {
		t.Fatalf("quick hash new media: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: quickHash, Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 1, Status: "ready", Proxy720: oldProxy,
	}); err != nil {
		t.Fatalf("seed source: %v", err)
	}

	resp = post(fmt.Sprintf("/projects/%d/sources/%d/relink", project.ID, src.ID),
		fmt.Sprintf(`{"new_path":%q}`, newPath))
	if resp.StatusCode != http.StatusInternalServerError {
		resp.Body.Close()
		t.Fatalf("relink injected failure want 500 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	if _, err := os.Stat(oldProxy); err != nil {
		t.Fatalf("old proxy must remain after DB failure: %v", err)
	}
	updated, err := st.GetSource(src.ID)
	if err != nil {
		t.Fatalf("get source after failed relink: %v", err)
	}
	if updated.Path != "/old.mp4" || updated.ProxyPath != oldProxy {
		t.Fatalf("failed relink mutated source: path=%q proxy=%q", updated.Path, updated.ProxyPath)
	}
}

// TestRelinkKeepsSharedProxyArtifact 验证跨项目浅拷贝共享代理时，重链一个 source
// 不得删除仍被其他 source 引用的旧代理文件。
func TestRelinkKeepsSharedProxyArtifact(t *testing.T) {
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
	}
	srv, st, dataDir := testServerWithDataDir(t, mockProbe)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(srv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"source-a"}`)
	var projectA struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&projectA); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project A: %v", err)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"source-b"}`)
	var projectB struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&projectB); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project B: %v", err)
	}
	resp.Body.Close()

	oldPath := filepath.Join(dataDir, "old.mp4")
	newPath := filepath.Join(dataDir, "new.mp4")
	if err := os.WriteFile(oldPath, []byte("old source"), 0o644); err != nil {
		t.Fatalf("write old source: %v", err)
	}
	if err := os.WriteFile(newPath, []byte("new source"), 0o644); err != nil {
		t.Fatalf("write new source: %v", err)
	}
	srcA, err := st.CreateSource(projectA.ID, oldPath)
	if err != nil {
		t.Fatalf("create source A: %v", err)
	}
	proxyPath := filepath.Join(dataDir, "proxy", fmt.Sprintf("%d.mp4", srcA.ID))
	if err := os.MkdirAll(filepath.Dir(proxyPath), 0o755); err != nil {
		t.Fatalf("create proxy dir: %v", err)
	}
	if err := os.WriteFile(proxyPath, []byte("shared proxy"), 0o644); err != nil {
		t.Fatalf("write proxy: %v", err)
	}
	oldHash, err := media.ContentHash(oldPath)
	if err != nil {
		t.Fatalf("hash old source: %v", err)
	}
	quickHash, err := media.QuickHash(oldPath)
	if err != nil {
		t.Fatalf("quick hash old source: %v", err)
	}
	if err := st.UpdateSourceMeta(srcA.ID, store.SourceMeta{
		QuickHash: quickHash, ContentHash: oldHash, Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 1, Status: "ready", Proxy720: proxyPath,
	}); err != nil {
		t.Fatalf("seed source A: %v", err)
	}
	if _, err := st.DuplicateSourceToProject(srcA.ID, projectB.ID); err != nil {
		t.Fatalf("duplicate shared source: %v", err)
	}

	resp = post(fmt.Sprintf("/projects/%d/sources/%d/relink", projectA.ID, srcA.ID), fmt.Sprintf(`{"new_path":%q}`, newPath))
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("relink want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	if _, err := os.Stat(proxyPath); err != nil {
		t.Fatalf("shared proxy must remain after relink, stat err=%v", err)
	}
}

// TestRelinkUsesTaskArtifactsWhenProxyShared 验证共享代理重链时使用任务独立目录。
func TestRelinkUsesTaskArtifactsWhenProxyShared(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	projectA, err := st.CreateProject("source-a")
	if err != nil {
		t.Fatalf("create project A: %v", err)
	}
	projectB, err := st.CreateProject("source-b")
	if err != nil {
		t.Fatalf("create project B: %v", err)
	}
	src, err := st.CreateSource(projectA.ID, filepath.Join(dataDir, "old.mp4"))
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	sharedProxy := filepath.Join(dataDir, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: sharedProxy}); err != nil {
		t.Fatalf("seed source: %v", err)
	}
	if _, err := st.DuplicateSourceToProject(src.ID, projectB.ID); err != nil {
		t.Fatalf("duplicate source: %v", err)
	}
	s := &server{d: Deps{Store: st, DataDir: dataDir, MediaRoots: []string{dataDir}}}
	if !s.hasSharedRelinkArtifact([]string{sharedProxy}) {
		t.Fatal("shared proxy was not detected")
	}
	task := s.newImportTask(src.ID, projectA.ID, 1, nil)
	taskSource := s.importTaskSource(&store.Source{ID: src.ID, ProjectID: projectA.ID}, task)
	defer func() {
		s.finishImportTask(task)
		<-task.done
	}()
	for _, path := range []string{taskSource.ProxyPath, taskSource.Proxy480, taskSource.StripDir, taskSource.WaveformPath} {
		if path == sharedProxy {
			t.Fatalf("versioned artifact reused shared path %q", path)
		}
		if !isPathWithinDir(path, task.artifactRoot) {
			t.Fatalf("artifact path %q is outside task root %q", path, task.artifactRoot)
		}
	}
}

// TestImportSourceQuickHashCollisionCreatesNewSource 验证 QuickHash 只作为候选去重索引，
// 同大小且头尾相同但中间内容不同的文件不能直接复用已有 source。
func TestImportSourceQuickHashCollisionCreatesNewSource(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	oldPath := filepath.Join(mediaDir, "old.mp4")
	newPath := filepath.Join(mediaDir, "new.mp4")
	oldContent := bytes.Repeat([]byte("o"), 2*64*1024+1)
	newContent := append([]byte(nil), oldContent...)
	newContent[len(newContent)/2] = 'n'
	if err := os.WriteFile(oldPath, oldContent, 0o644); err != nil {
		t.Fatalf("write old source: %v", err)
	}
	if err := os.WriteFile(newPath, newContent, 0o644); err != nil {
		t.Fatalf("write new source: %v", err)
	}
	quickHash, err := media.QuickHash(oldPath)
	if err != nil {
		t.Fatalf("quick hash old source: %v", err)
	}
	newQuickHash, err := media.QuickHash(newPath)
	if err != nil {
		t.Fatalf("quick hash new source: %v", err)
	}
	if quickHash != newQuickHash {
		t.Fatalf("fixture quick hashes differ: old=%s new=%s", quickHash, newQuickHash)
	}
	oldContentHash, err := media.ContentHash(oldPath)
	if err != nil {
		t.Fatalf("content hash old source: %v", err)
	}

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	barrierStarted := make(chan struct{})
	release := make(chan struct{})
	q := jobs.New(1, func(job jobs.Job) {
		if job.ID != 999 {
			return
		}
		close(barrierStarted)
		<-release
	})
	t.Cleanup(func() { close(release); q.Close() })
	if !q.TrySubmit(jobs.Job{ID: 999, Kind: "test-barrier"}, nil) {
		t.Fatal("submit queue barrier")
	}
	<-barrierStarted

	_, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		SessionLocker: session.New(), DataDir: dataDir, MediaRoots: []string{mediaDir}, Jobs: q,
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"quick collision"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()
	src, err := st.CreateSource(project.ID, oldPath)
	if err != nil {
		t.Fatalf("create existing source: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: quickHash, ContentHash: oldContentHash, Codec: "h264", Width: 1920,
		Height: 1080, Fps: 30, DurationSec: 1, Status: "ready",
	}); err != nil {
		t.Fatalf("seed existing source: %v", err)
	}

	resp = post(fmt.Sprintf("/projects/%d/sources/import", project.ID), fmt.Sprintf(`{"path":%q}`, newPath))
	if resp.StatusCode != http.StatusAccepted {
		resp.Body.Close()
		t.Fatalf("collision import want 202 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	sources, err := st.ListSources(project.ID)
	if err != nil {
		t.Fatalf("list sources: %v", err)
	}
	if len(sources) != 2 {
		t.Fatalf("quick hash collision should create a second source, got %d", len(sources))
	}
}

// TestImportSourceQuickHashCandidateKeepsPendingUntilBackground 验证候选去重在 HTTP 202 前
// 只完成 QuickHash 和 pending source 绑定，完整基线在后台计算，后台完成复核和 staging 后
// 才删除内容相同的临时源。
func TestImportSourceQuickHashCandidateKeepsPendingUntilBackground(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	path := filepath.Join(mediaDir, "duplicate.mp4")
	content := bytes.Repeat([]byte("d"), 2*64*1024+1)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	quickHash, err := media.QuickHash(path)
	if err != nil {
		t.Fatalf("quick hash: %v", err)
	}
	contentHash, err := media.ContentHash(path)
	if err != nil {
		t.Fatalf("content hash: %v", err)
	}
	var requestHashCalls atomic.Int32

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pw, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	barrierStarted := make(chan struct{})
	release := make(chan struct{})
	q := jobs.New(1, func(job jobs.Job) {
		if job.ID != 999 {
			return
		}
		close(barrierStarted)
		<-release
	})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
		q.Close()
	})
	if !q.TrySubmit(jobs.Job{ID: 999, Kind: "test-barrier"}, nil) {
		t.Fatal("submit queue barrier")
	}
	<-barrierStarted

	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(pw)), FPS: 30,
		SessionLocker: session.New(), DataDir: dataDir, MediaRoots: []string{mediaDir}, Jobs: q,
		ContentHashFileFn: func(_ context.Context, file *os.File) (string, error) {
			requestHashCalls.Add(1)
			return contentHash, nil
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"deferred duplicate"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()
	existing, err := st.CreateSource(project.ID, path)
	if err != nil {
		t.Fatalf("create existing source: %v", err)
	}
	if err := st.UpdateSourceMeta(existing.ID, store.SourceMeta{QuickHash: quickHash, ContentHash: contentHash, Status: "ready"}); err != nil {
		t.Fatalf("seed existing source: %v", err)
	}

	resp = post(fmt.Sprintf("/projects/%d/sources/import", project.ID), fmt.Sprintf(`{"path":%q}`, path))
	if resp.StatusCode != http.StatusAccepted {
		resp.Body.Close()
		t.Fatalf("candidate import want 202 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	sources, err := st.ListSources(project.ID)
	if err != nil {
		t.Fatalf("list pending sources: %v", err)
	}
	if len(sources) != 2 {
		t.Fatalf("deferred candidate should create pending source before worker, got %d", len(sources))
	}

	close(release)
	server.WaitImports()
	if got := requestHashCalls.Load(); got != 1 {
		t.Fatalf("quick hash candidate must compute one background content hash, calls=%d", got)
	}
	// 通过 server 指针等待导入，确保后台完整 hash 已完成并清理临时源。
	deadline := time.Now().Add(5 * time.Second)
	for {
		sources, err = st.ListSources(project.ID)
		if err != nil {
			t.Fatalf("list completed sources: %v", err)
		}
		if len(sources) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("duplicate candidate was not removed, sources=%d", len(sources))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := st.UpdateSourceProxy(existing.ID, "", 0, "failed"); err != nil {
		t.Fatalf("mark candidate failed: %v", err)
	}
	resp = post(fmt.Sprintf("/projects/%d/sources/import", project.ID), fmt.Sprintf(`{"path":%q}`, path))
	if resp.StatusCode != http.StatusAccepted {
		resp.Body.Close()
		t.Fatalf("failed candidate import want 202 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	server.WaitImports()
	sources, err = st.ListSources(project.ID)
	if err != nil {
		t.Fatalf("list failed candidate sources: %v", err)
	}
	if len(sources) != 2 {
		t.Fatalf("failed candidate must not suppress re-import, sources=%d", len(sources))
	}
}

// TestImportSourceContentHashDoesNotBlockAccepted 验证完整 ContentHash 基线在 HTTP 202
// 之后异步计算，避免大文件/NAS 读取把导入请求同步阻塞。哈希函数故意阻塞；只要响应在
// 释放哈希前返回 202，即证明请求阶段没有等待完整内容读取。
func TestImportSourceContentHashDoesNotBlockAccepted(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	path := filepath.Join(mediaDir, "async-hash.mp4")
	content := bytes.Repeat([]byte("h"), 2*64*1024+1)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	contentHash, err := media.ContentHash(path)
	if err != nil {
		t.Fatalf("content hash: %v", err)
	}

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pw, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	hashStarted := make(chan struct{})
	releaseHash := make(chan struct{})
	var hashOnce sync.Once
	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(pw)), FPS: 30,
		SessionLocker: session.New(), DataDir: dataDir, MediaRoots: []string{mediaDir},
		FFmpegBin: "ffmpeg-does-not-exist",
		ProbeFn: func(context.Context, string, string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
		},
		ContentHashFileFn: func(_ context.Context, _ *os.File) (string, error) {
			hashOnce.Do(func() { close(hashStarted) })
			<-releaseHash
			return contentHash, nil
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	t.Cleanup(func() {
		select {
		case <-releaseHash:
		default:
			close(releaseHash)
		}
		server.WaitImports()
	})
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"async content hash"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	type postResult struct {
		resp *http.Response
		err  error
	}
	result := make(chan postResult, 1)
	go func() {
		r, postErr := client.Post(httpSrv.URL+"/api"+fmt.Sprintf("/projects/%d/sources/import", project.ID), "application/json", strings.NewReader(fmt.Sprintf(`{"path":%q}`, path)))
		result <- postResult{resp: r, err: postErr}
	}()
	select {
	case <-hashStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("content hash did not start")
	}
	select {
	case got := <-result:
		if got.err != nil {
			t.Fatalf("import request failed before hash release: %v", got.err)
		}
		got.resp.Body.Close()
		if got.resp.StatusCode != http.StatusAccepted {
			t.Fatalf("import want 202 before hash release, got %d", got.resp.StatusCode)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("HTTP 202 blocked on full content hash")
	}
	close(releaseHash)
	server.WaitImports()
}

// TestImportBatchContentHashDoesNotBlockAccepted 验证批量导入同样不会在 HTTP 202 前等待
// 完整 ContentHash；后台基线被阻塞时请求仍应先返回 accepted。
func TestImportBatchContentHashDoesNotBlockAccepted(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	path := filepath.Join(mediaDir, "async-batch-hash.mp4")
	if err := os.WriteFile(path, bytes.Repeat([]byte("b"), 2*64*1024+1), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pw, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	hashStarted := make(chan struct{})
	releaseHash := make(chan struct{})
	var hashOnce sync.Once
	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(pw)), FPS: 30,
		SessionLocker: session.New(), DataDir: dataDir, MediaRoots: []string{mediaDir},
		ContentHashFileFn: func(_ context.Context, _ *os.File) (string, error) {
			hashOnce.Do(func() { close(hashStarted) })
			<-releaseHash
			return "batch-content-hash", nil
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	t.Cleanup(func() {
		select {
		case <-releaseHash:
		default:
			close(releaseHash)
		}
		server.WaitImports()
	})
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"async batch content hash"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	type postResult struct {
		resp *http.Response
		err  error
	}
	result := make(chan postResult, 1)
	go func() {
		r, postErr := client.Post(httpSrv.URL+"/api"+fmt.Sprintf("/projects/%d/sources/import-batch", project.ID), "application/json", strings.NewReader(fmt.Sprintf(`{"paths":[%q]}`, path)))
		result <- postResult{resp: r, err: postErr}
	}()
	select {
	case <-hashStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("batch content hash did not start")
	}
	select {
	case got := <-result:
		if got.err != nil {
			t.Fatalf("batch import request failed before hash release: %v", got.err)
		}
		got.resp.Body.Close()
		if got.resp.StatusCode != http.StatusAccepted {
			t.Fatalf("batch import want 202 before hash release, got %d", got.resp.StatusCode)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("batch HTTP 202 blocked on full content hash")
	}
	close(releaseHash)
	server.WaitImports()
}

// TestUploadSourceContentHashDoesNotBlockAccepted 验证手机上传路径也不在 202 响应前等待
// 完整 ContentHash；上传文件落盘后由后台基线任务继续处理。
func TestUploadSourceContentHashDoesNotBlockAccepted(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pw, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	hashStarted := make(chan struct{})
	releaseHash := make(chan struct{})
	var hashOnce sync.Once
	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(pw)), FPS: 30,
		SessionLocker: session.New(), DataDir: tmp, MediaRoots: []string{tmp},
		ContentHashFileFn: func(_ context.Context, _ *os.File) (string, error) {
			hashOnce.Do(func() { close(hashStarted) })
			<-releaseHash
			return "uploaded-content-hash", nil
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	t.Cleanup(func() {
		select {
		case <-releaseHash:
		default:
			close(releaseHash)
		}
		server.WaitImports()
	})
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"async upload content hash"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "upload.mp4")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write(bytes.Repeat([]byte("u"), 64*1024)); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("close multipart form: %v", err)
	}
	result := make(chan struct {
		resp *http.Response
		err  error
	}, 1)
	go func() {
		req, reqErr := http.NewRequest(http.MethodPost, httpSrv.URL+"/api/projects/"+fmt.Sprintf("%d/sources/upload", project.ID), bytes.NewReader(body.Bytes()))
		if reqErr != nil {
			result <- struct {
				resp *http.Response
				err  error
			}{err: reqErr}
			return
		}
		req.Header.Set("Content-Type", form.FormDataContentType())
		response, doErr := client.Do(req)
		result <- struct {
			resp *http.Response
			err  error
		}{resp: response, err: doErr}
	}()
	select {
	case <-hashStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("upload content hash did not start")
	}
	select {
	case got := <-result:
		if got.err != nil {
			t.Fatalf("upload request failed before hash release: %v", got.err)
		}
		got.resp.Body.Close()
		if got.resp.StatusCode != http.StatusAccepted {
			t.Fatalf("upload want 202 before hash release, got %d", got.resp.StatusCode)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("upload HTTP 202 blocked on full content hash")
	}
	close(releaseHash)
	server.WaitImports()
}

// TestUploadSourceConcurrentSameNameUsesDistinctPaths 验证同名上传在同项目和跨项目并发时，
// 每个 Source 都绑定独立文件，后续请求不能覆盖先前请求的内容。
func TestUploadSourceConcurrentSameNameUsesDistinctPaths(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		_ = st.Close()
		t.Fatalf("hash password: %v", err)
	}
	a := auth.New("admin", string(hash))
	projectA, err := st.CreateProject("concurrent upload A")
	if err != nil {
		_ = st.Close()
		t.Fatalf("create project A: %v", err)
	}
	projectB, err := st.CreateProject("concurrent upload B")
	if err != nil {
		_ = st.Close()
		t.Fatalf("create project B: %v", err)
	}
	release := make(chan struct{})
	var releaseOnce sync.Once
	var scheduled atomic.Int32
	server, handler := NewWithServer(Deps{
		Store: st, Auth: a, FPS: 30, SessionLocker: session.New(), DataDir: tmp,
		MediaRoots: []string{tmp}, FFmpegBin: "ffmpeg-does-not-exist",
		ProbeFn: func(context.Context, string, string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
		},
		ScheduleImportFn: func(_ int64, run func()) error {
			scheduled.Add(1)
			go func() {
				<-release
				run()
			}()
			return nil
		},
	})
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(release) })
		server.WaitImports()
		_ = st.Close()
	})
	token := a.NewSession()
	type uploadResult struct {
		source  store.Source
		payload []byte
		err     error
	}
	const originalFilename = "海边日落.mp4"
	const uploadCount = 16
	results := make(chan uploadResult, uploadCount)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < uploadCount; i++ {
		i := i
		projectID := projectA.ID
		if i%2 == 1 {
			projectID = projectB.ID
		}
		payload := bytes.Repeat([]byte{byte(i + 1)}, 64*1024)
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, createErr := form.CreateFormFile("file", originalFilename)
		if createErr != nil {
			t.Fatalf("create multipart file %d: %v", i, createErr)
		}
		if _, writeErr := part.Write(payload); writeErr != nil {
			t.Fatalf("write multipart file %d: %v", i, writeErr)
		}
		if closeErr := form.Close(); closeErr != nil {
			t.Fatalf("close multipart form %d: %v", i, closeErr)
		}
		req := httptest.NewRequest(http.MethodPost,
			fmt.Sprintf("/api/projects/%d/sources/upload", projectID), bytes.NewReader(body.Bytes()))
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		recorder := httptest.NewRecorder()
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			handler.ServeHTTP(recorder, req)
			if recorder.Code != http.StatusAccepted {
				results <- uploadResult{err: fmt.Errorf("upload %d status = %d, body = %s", i, recorder.Code, recorder.Body.String())}
				return
			}
			var source store.Source
			if decodeErr := json.Unmarshal(recorder.Body.Bytes(), &source); decodeErr != nil {
				results <- uploadResult{err: fmt.Errorf("decode upload %d response: %w", i, decodeErr)}
				return
			}
			results <- uploadResult{source: source, payload: payload}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	if got := scheduled.Load(); got != uploadCount {
		t.Fatalf("scheduled uploads = %d, want %d", got, uploadCount)
	}
	seenPaths := make(map[string]struct{}, uploadCount)
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if result.source.Path == "" {
			t.Fatal("upload response returned empty source path")
		}
		if result.source.DisplayName != originalFilename {
			t.Errorf("upload display name = %q, want %q", result.source.DisplayName, originalFilename)
		}
		if _, exists := seenPaths[result.source.Path]; exists {
			t.Fatalf("concurrent same-name uploads reused path %q", result.source.Path)
		}
		seenPaths[result.source.Path] = struct{}{}
		got, readErr := os.ReadFile(result.source.Path)
		if readErr != nil {
			t.Fatalf("read uploaded source %q: %v", result.source.Path, readErr)
		}
		if !bytes.Equal(got, result.payload) {
			t.Fatalf("uploaded source %q content was bound to another request", result.source.Path)
		}
	}
	for _, project := range []*store.Project{projectA, projectB} {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/projects/%d/sources", project.ID), nil)
		req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		var response struct {
			Sources []store.Source `json:"sources"`
		}
		if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &response) != nil || len(response.Sources) != uploadCount/2 {
			t.Fatalf("list uploaded sources status=%d count=%d: %s", recorder.Code, len(response.Sources), recorder.Body)
		}
		for _, item := range response.Sources {
			if item.ProjectID != project.ID || item.DisplayName != originalFilename {
				t.Errorf("refreshed source did not keep project and original filename: %+v", item)
			}
		}
	}
}

type closeStoreOnRefreshLocker struct {
	store *store.Store
	once  sync.Once
}

func (l *closeStoreOnRefreshLocker) Acquire(int64, string) (bool, time.Time) {
	return true, time.Time{}
}
func (*closeStoreOnRefreshLocker) Conflict(int64, string) (bool, time.Time) {
	return false, time.Time{}
}
func (l *closeStoreOnRefreshLocker) Release(int64, string) {}
func (l *closeStoreOnRefreshLocker) Refresh(int64, string) {
	l.once.Do(func() { _ = l.store.Close() })
}
func (l *closeStoreOnRefreshLocker) ForceAcquire(int64, string) {}

// TestUploadSourceCreateSourceFailureCleansOwnFile 验证 Source 建立前失败时，
// 本请求的临时文件会被清理，且不会留下半成品。
func TestUploadSourceCreateSourceFailureCleansOwnFile(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		_ = st.Close()
		t.Fatalf("hash password: %v", err)
	}
	a := auth.New("admin", string(hash))
	project, err := st.CreateProject("upload create failure")
	if err != nil {
		_ = st.Close()
		t.Fatalf("create project: %v", err)
	}
	_, handler := NewWithServer(Deps{
		Store: st, Auth: a, FPS: 30, SessionLocker: &closeStoreOnRefreshLocker{store: st},
		DataDir: tmp, MediaRoots: []string{tmp},
	})
	t.Cleanup(func() { _ = st.Close() })
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "create-failure.mp4")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write([]byte("create failure payload")); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("close multipart form: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost,
		fmt.Sprintf("/api/projects/%d/sources/upload", project.ID), bytes.NewReader(body.Bytes()))
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: cookieName, Value: a.NewSession()})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("upload create failure status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	entries, err := os.ReadDir(filepath.Join(tmp, "uploads"))
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatalf("read uploads directory: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("source creation failure left %d upload file(s)", len(entries))
	}
}

// TestUploadSourceScheduleFailurePreservesMedia 验证 Source 建立后调度失败时，
// 已归属 Source 的媒体文件仍保留，并将 Source 标记为 failed。
func TestUploadSourceScheduleFailurePreservesMedia(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		_ = st.Close()
		t.Fatalf("hash password: %v", err)
	}
	a := auth.New("admin", string(hash))
	project, err := st.CreateProject("upload schedule failure")
	if err != nil {
		_ = st.Close()
		t.Fatalf("create project: %v", err)
	}
	server, handler := NewWithServer(Deps{
		Store: st, Auth: a, FPS: 30, SessionLocker: session.New(), DataDir: tmp, MediaRoots: []string{tmp},
		ScheduleImportFn: func(int64, func()) error { return errors.New("admission rejected") },
	})
	t.Cleanup(func() {
		server.WaitImports()
		_ = st.Close()
	})
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "schedule-failure.mp4")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	payload := []byte("schedule failure payload")
	if _, err := part.Write(payload); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("close multipart form: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost,
		fmt.Sprintf("/api/projects/%d/sources/upload", project.ID), bytes.NewReader(body.Bytes()))
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: cookieName, Value: a.NewSession()})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("upload schedule failure status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	sources, err := st.ListSources(project.ID)
	if err != nil {
		t.Fatalf("list sources: %v", err)
	}
	if len(sources) != 1 || sources[0].Status != "failed" {
		t.Fatalf("sources after schedule failure = %#v, want one failed source", sources)
	}
	got, err := os.ReadFile(sources[0].Path)
	if err != nil {
		t.Fatalf("read preserved upload %q: %v", sources[0].Path, err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("preserved upload %q content changed", sources[0].Path)
	}
}

// TestImportContentHashCancellationStopsSemaphoreWait 验证关停时等待 hash 并发槽的任务
// 会收到 context.Canceled，不会把 WaitImports 永久卡在 semaphore 上。
func TestImportContentHashCancellationStopsSemaphoreWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	s := &server{shutdownCtx: ctx, contentHashSem: make(chan struct{}, importContentHashConcurrency)}
	for i := 0; i < importContentHashConcurrency; i++ {
		s.contentHashSem <- struct{}{}
	}
	input := &importInput{}
	cancel()
	s.startImportContentHash(input)
	if err := s.awaitImportContentHash(input); !errors.Is(err, context.Canceled) {
		t.Fatalf("awaitImportContentHash error = %v, want context.Canceled", err)
	}
	s.WaitImports()
}

// TestCopyImportSnapshotWithContextStopsBeforeRead 验证 staging 复制在已取消 context
// 时 fail-fast；真实 NAS 单次 Read 是否可被底层驱动打断仍需现场验证。
func TestCopyImportSnapshotWithContextStopsBeforeRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	written, err := copyImportSnapshotWithContext(ctx, io.Discard, strings.NewReader("source"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("copy error = %v, want context.Canceled", err)
	}
	if written != 0 {
		t.Fatalf("copy wrote %d bytes after cancellation, want 0", written)
	}
}

type blockingClosableReader struct {
	started   chan struct{}
	closed    chan struct{}
	startOnce sync.Once
	closeOnce sync.Once
}

func (r *blockingClosableReader) Read([]byte) (int, error) {
	r.startOnce.Do(func() { close(r.started) })
	<-r.closed
	return 0, io.ErrClosedPipe
}

func (r *blockingClosableReader) Close() error {
	r.closeOnce.Do(func() { close(r.closed) })
	return nil
}

func TestCopyImportSnapshotWithContextClosesBlockedReaderOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := &blockingClosableReader{started: make(chan struct{}), closed: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		_, err := copyImportSnapshotWithContext(ctx, io.Discard, reader)
		result <- err
	}()
	select {
	case <-reader.started:
	case <-time.After(time.Second):
		t.Fatal("reader did not enter blocked Read")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("copy error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("copy did not return after cancellation")
	}
	select {
	case <-reader.closed:
	default:
		t.Fatal("cancellation did not close the source reader")
	}
}

type closeTrackingReader struct {
	closed    chan struct{}
	closeOnce sync.Once
}

func (r *closeTrackingReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, io.EOF
	}
	p[0] = 'x'
	return 1, io.EOF
}

func (r *closeTrackingReader) Close() error {
	r.closeOnce.Do(func() { close(r.closed) })
	return nil
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("destination write failed")
}

func TestCopyImportSnapshotWithContextClosesReaderOnWriteError(t *testing.T) {
	reader := &closeTrackingReader{closed: make(chan struct{})}
	_, err := copyImportSnapshotWithContext(context.Background(), failingWriter{}, reader)
	if err == nil || err.Error() != "destination write failed" {
		t.Fatalf("copy error = %v, want destination write failed", err)
	}
	select {
	case <-reader.closed:
	case <-time.After(time.Second):
		t.Fatal("write failure did not close the source reader")
	}
}

func TestCopyExportSourceReaderClosesBlockedReaderOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := &blockingClosableReader{started: make(chan struct{}), closed: make(chan struct{})}
	result := make(chan error, 1)
	go func() { _, err := copyExportSourceReader(ctx, nil, reader, io.Discard, ""); result <- err }()
	select {
	case <-reader.started:
	case <-time.After(time.Second):
		t.Fatal("reader did not enter blocked Read")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("copy error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("export copy did not return after cancellation")
	}
	select {
	case <-reader.closed:
	default:
		t.Fatal("export cancellation did not close the source reader")
	}
}

func TestCopyExportSourceReaderClosesBlockedReaderOnCancelChannel(t *testing.T) {
	ctx := context.Background()
	cancelCh := make(chan struct{})
	reader := &blockingClosableReader{started: make(chan struct{}), closed: make(chan struct{})}
	result := make(chan error, 1)
	go func() { _, err := copyExportSourceReader(ctx, cancelCh, reader, io.Discard, ""); result <- err }()
	select {
	case <-reader.started:
	case <-time.After(time.Second):
		t.Fatal("reader did not enter blocked Read")
	}
	close(cancelCh)
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("copy error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("export copy did not return after cancel channel")
	}
	select {
	case <-reader.closed:
	default:
		t.Fatal("cancel channel did not close the source reader")
	}
}

// TestExportFallsBackToProxyWhenSourceContentChanged 验证原始源内容变更后导出不再读取错源。
func TestExportFallsBackToProxyWhenSourceContentChanged(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is required for the end-to-end export regression: %v", bin, err)
		}
	}
	tmp := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	var probedPath atomic.Value
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		SessionLocker: session.New(), DataDir: tmp, MediaRoots: []string{tmp}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe",
		ProbeFn: func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
			probedPath.Store(in)
			return media.Probe(ctx, ffprobe, in)
		},
	}
	server, handler := NewWithServer(deps)
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	t.Cleanup(func() {
		// HTTP 202 precedes the background staging and cleanup.
		if !server.WaitBackgroundTimeout(5 * time.Second) {
			t.Error("export did not finish before fixture teardown")
		}
	})
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"export source integrity"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()
	rawPath := filepath.Join(tmp, "raw.mp4")
	original := []byte("original source")
	if err := os.WriteFile(rawPath, original, 0o644); err != nil {
		t.Fatalf("write raw source: %v", err)
	}
	contentHash, err := media.ContentHash(rawPath)
	if err != nil {
		t.Fatalf("hash raw source: %v", err)
	}
	src, err := st.CreateSource(project.ID, rawPath)
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	proxyPath := filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	if err := os.MkdirAll(filepath.Dir(proxyPath), 0o755); err != nil {
		t.Fatalf("create proxy dir: %v", err)
	}
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=2", "-f", "lavfi", "-i", "sine=f=528:d=2",
		"-c:v", "libx264", "-threads:v", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", proxyPath)
	originalHasAudio := false
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		ContentHash: contentHash, Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 2, Status: "ready", Proxy720: proxyPath, HasAudio: &originalHasAudio,
	}); err != nil {
		t.Fatalf("seed source: %v", err)
	}
	if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
		t.Fatalf("append clip: %v", err)
	}
	exportURL := fmt.Sprintf("/projects/%d/export", project.ID)
	checkResp, err := client.Get(httpSrv.URL + "/api" + exportURL + "/check")
	if err != nil {
		t.Fatal(err)
	}
	var check struct {
		Missing       int `json:"missing"`
		FallbackProxy int `json:"fallback_proxy"`
	}
	err = json.NewDecoder(checkResp.Body).Decode(&check)
	checkResp.Body.Close()
	if err != nil || checkResp.StatusCode != http.StatusOK || check.Missing != 0 || check.FallbackProxy != 0 {
		t.Fatalf("original should pass preflight before changing: %+v (%v)", check, err)
	}
	if err := os.WriteFile(rawPath, []byte("replacement source"), 0o644); err != nil {
		t.Fatalf("replace raw source: %v", err)
	}
	run := func(body string) int64 {
		t.Helper()
		resp := post(exportURL, body)
		defer resp.Body.Close()
		var accepted struct {
			ExportID int64 `json:"export_id"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&accepted); resp.StatusCode != http.StatusAccepted || err != nil || accepted.ExportID <= 0 {
			t.Fatalf("read export receipt: status %d, %+v (%v)", resp.StatusCode, accepted, err)
		}
		if !server.WaitBackgroundTimeout(15 * time.Second) {
			t.Fatal("proxy export did not reach a terminal state")
		}
		return accepted.ExportID
	}
	unconfirmed := run(`{"resolution":"4k","fps":30}`)
	rejected, err := st.GetExport(unconfirmed)
	if err != nil || rejected == nil || rejected.Status != "failed" || rejected.ErrorCode != "proxy_consent_required" || rejected.File != "" || probedPath.Load() != nil {
		t.Fatalf("4K export must require consent before processing replacement with proxy: %+v (%v)", rejected, err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "export", fmt.Sprintf("%d.mp4", unconfirmed))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unconfirmed 4K export left an output: %v", err)
	}
	confirmed := run(`{"resolution":"720p","fps":30,"allow_proxy_fallback":true}`)
	if got := probedPath.Load(); got == nil || got.(string) != proxyPath {
		t.Fatalf("export probe path = %v, want proxy %q", got, proxyPath)
	}
	row, err := st.GetExport(confirmed)
	if err != nil || row == nil || row.Status != "done" || row.File == "" {
		t.Fatalf("proxy export did not finish successfully: %+v (%v)", row, err)
	}
	output := filepath.Join(tmp, "export", filepath.Base(row.File))
	meta, err := media.Probe(t.Context(), "ffprobe", output)
	if err != nil || meta.FrameCount != 30 || !meta.HasAudio || s3RMS(t, output, "0", "0.8") < 500 {
		t.Fatalf("expected proxy video and audible audio in completed export: %+v (%v)", meta, err)
	}
	s3AssertColor(t, s3RGB(t, output, "0.5"), 50, 50, "red")
}

// TestExportContentHashRunsAfterAccepted 验证导出完整 hash 在 HTTP 202 之后执行。
func TestExportContentHashRunsAfterAccepted(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pw, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	rawPath := filepath.Join(tmp, "raw.mp4")
	proxyPath := filepath.Join(tmp, "proxy", "1.mp4")
	if err := os.MkdirAll(filepath.Dir(proxyPath), 0o755); err != nil {
		t.Fatalf("create proxy dir: %v", err)
	}
	if err := os.WriteFile(rawPath, []byte("raw"), 0o644); err != nil {
		t.Fatalf("write raw: %v", err)
	}
	expectedContentHash, err := media.ContentHash(rawPath)
	if err != nil {
		t.Fatalf("hash raw: %v", err)
	}
	if err := os.WriteFile(proxyPath, []byte("proxy"), 0o644); err != nil {
		t.Fatalf("write proxy: %v", err)
	}
	hashStarted := make(chan struct{})
	releaseHash := make(chan struct{})
	runArgs := make(chan []string, 1)
	t.Cleanup(func() {
		select {
		case <-releaseHash:
		default:
			close(releaseHash)
		}
	})
	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(pw)), FPS: 30,
		SessionLocker: session.New(), DataDir: tmp, MediaRoots: []string{tmp},
		ContentHashFn: func(string) (string, error) {
			select {
			case <-hashStarted:
			default:
				close(hashStarted)
			}
			<-releaseHash
			return expectedContentHash, nil
		},
		ProbeFn: func(context.Context, string, string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
		},
		RunExportFn: func(_ context.Context, _ int64, _ int64, args []string, _ float64, _ chan struct{}) error {
			runArgs <- append([]string(nil), args...)
			return os.WriteFile(args[len(args)-3], []byte("completed test export"), 0o600)
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"async export hash"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()
	src, err := st.CreateSource(project.ID, rawPath)
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{ContentHash: expectedContentHash, Proxy720: proxyPath, Width: 1920, Height: 1080, Fps: 30, DurationSec: 1, Status: "ready"}); err != nil {
		t.Fatalf("seed source: %v", err)
	}
	if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
		t.Fatalf("append clip: %v", err)
	}

	respCh := make(chan *http.Response, 1)
	go func() {
		respCh <- post(fmt.Sprintf("/projects/%d/export", project.ID), `{"resolution":"720p","fps":30}`)
	}()
	select {
	case resp = <-respCh:
		if resp.StatusCode != http.StatusAccepted {
			resp.Body.Close()
			t.Fatalf("export want 202 got %d", resp.StatusCode)
		}
		resp.Body.Close()
	case <-time.After(2 * time.Second):
		t.Fatal("export did not return 202 before full content hash")
	}
	// hashStarted 与 HTTP 客户端读响应属于不同 goroutine，不能用事件先后判断服务端写入顺序。
	// ContentHashFn 会阻塞，若请求线程同步读取完整文件，上面的 202 就无法在超时内返回。
	select {
	case <-hashStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("background export did not start full content hash")
	}
	status, statusErr := client.Get(fmt.Sprintf("%s/api/projects/%d/export", httpSrv.URL, project.ID))
	if statusErr != nil {
		t.Error(statusErr)
	} else {
		var preparing expState
		decodeErr := json.NewDecoder(status.Body).Decode(&preparing)
		status.Body.Close()
		if status.StatusCode != http.StatusOK || decodeErr != nil || preparing.Status != "running" || !preparing.Preparing {
			t.Errorf("export in source validation must report preparation: %d %+v (%v)", status.StatusCode, preparing, decodeErr)
		}
	}
	close(releaseHash)
	server.WaitBackground()
	select {
	case args := <-runArgs:
		staged := false
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "-i" && strings.Contains(args[i+1], "export-staging") {
				staged = true
				break
			}
		}
		if !staged {
			t.Fatalf("ffmpeg args did not use export staging snapshot: %v", args)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("background export did not invoke RunExportFn")
	}
}

// TestExportCheckSkipsFullContentHash 验证预检不读取原片的完整内容。
func TestExportCheckSkipsFullContentHash(t *testing.T) {
	tmp := t.TempDir()
	rawPath := filepath.Join(tmp, "raw.mp4")
	if err := os.WriteFile(rawPath, []byte("raw"), 0o644); err != nil {
		t.Fatalf("write raw: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pw, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	var hashCalls atomic.Int32
	_, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(pw)), FPS: 30,
		SessionLocker: session.New(), DataDir: tmp, MediaRoots: []string{tmp},
		ContentHashFn: func(string) (string, error) {
			hashCalls.Add(1)
			return "expected", nil
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"export check hash cache"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()
	src, err := st.CreateSource(project.ID, rawPath)
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	quick, err := media.QuickHash(rawPath)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(rawPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{ContentHash: "expected", QuickHash: quick, FileSize: info.Size(), FileModTimeNS: info.ModTime().UnixNano(), Status: "ready"}); err != nil {
		t.Fatalf("seed source: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := st.AppendClipWithFPS(project.ID, src.ID, i*30, (i+1)*30, 30); err != nil {
			t.Fatalf("append clip %d: %v", i, err)
		}
	}
	resp, err = client.Get(fmt.Sprintf("%s/api/projects/%d/export/check", httpSrv.URL, project.ID))
	if err != nil {
		t.Fatalf("GET export check: %v", err)
	}
	var check struct{ Missing int }
	if err := json.NewDecoder(resp.Body).Decode(&check); err != nil {
		resp.Body.Close()
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export check want 200 got %d", resp.StatusCode)
	}
	if check.Missing != 0 {
		t.Fatalf("matching source must pass preflight: %+v", check)
	}
	for _, changed := range []struct {
		name, bytes string
		mtime       time.Time
		wantMissing int
	}{
		{name: "size", bytes: "longer", mtime: info.ModTime(), wantMissing: 2},
		{name: "mtime", bytes: "raw", mtime: info.ModTime().Add(time.Second)},
		{name: "quick fingerprint", bytes: "new", mtime: info.ModTime(), wantMissing: 2},
	} {
		if err := os.WriteFile(rawPath, []byte(changed.bytes), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(rawPath, changed.mtime, changed.mtime); err != nil {
			t.Fatal(err)
		}
		res, err := client.Get(fmt.Sprintf("%s/api/projects/%d/export/check", httpSrv.URL, project.ID))
		if err != nil {
			t.Fatal(err)
		}
		var changedCheck struct{ Missing int }
		decodeErr := json.NewDecoder(res.Body).Decode(&changedCheck)
		res.Body.Close()
		if decodeErr != nil || res.StatusCode != http.StatusOK || changedCheck.Missing != changed.wantMissing {
			t.Errorf("preflight after changing %s = %+v (%v), want missing=%d", changed.name, changedCheck, decodeErr, changed.wantMissing)
		}
	}
	if got := hashCalls.Load(); got != 0 {
		t.Fatalf("content hash calls = %d, want 0", got)
	}
}

// TestStaleRelinkImportCannotMarkCurrentSourceFailed 验证旧重链任务不能把新重链状态改成 failed。
func TestStaleRelinkImportCannotMarkCurrentSourceFailed(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("stale relink")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	src, err := st.CreateSource(project.ID, "/media/new.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if err := st.RelinkSource(src.ID, "/media/new.mp4", store.SourceMeta{ContentHash: "new-hash", Status: "ready"}); err != nil {
		t.Fatalf("seed current relink: %v", err)
	}
	server := &server{d: Deps{
		Store: st,
		ProbeFn: func(context.Context, string, string) (media.Meta, error) {
			return media.Meta{}, errors.New("stale probe")
		},
	}}
	server.processImportWithContentHashGuard(src, "/snapshot/old.mp4", "old-quick", "old-hash", project.ID, &importCommitGuard{
		expectedPath: "/media/old.mp4", expectedContentHash: "old-hash",
	})
	current, err := st.GetSource(src.ID)
	if err != nil {
		t.Fatalf("get source: %v", err)
	}
	if current.Status != "ready" || current.Path != "/media/new.mp4" || current.ContentHash != "new-hash" {
		t.Fatalf("stale relink changed current source: %+v", current)
	}
}

// TestExportRejectsOutsideRawPathAndUsesProxy 验证原始路径越过白名单时不被导出读取。
func TestExportRejectsOutsideRawPathAndUsesProxy(t *testing.T) {
	tmp := t.TempDir()
	allowedDir := filepath.Join(tmp, "data")
	outsideDir := filepath.Join(tmp, "outside")
	if err := os.MkdirAll(filepath.Join(allowedDir, "proxy"), 0o755); err != nil {
		t.Fatalf("create allowed dir: %v", err)
	}
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatalf("create outside dir: %v", err)
	}
	rawPath := filepath.Join(outsideDir, "raw.mp4")
	proxyPath := filepath.Join(allowedDir, "proxy", "1.mp4")
	if err := os.WriteFile(rawPath, []byte("outside raw"), 0o644); err != nil {
		t.Fatalf("write raw: %v", err)
	}
	if err := os.WriteFile(proxyPath, []byte("safe proxy"), 0o644); err != nil {
		t.Fatalf("write proxy: %v", err)
	}
	s := &server{d: Deps{DataDir: allowedDir, MediaRoots: []string{allowedDir}}}
	path, usingProxy, err := s.resolveExportSourcePath(&store.Source{ID: 1, Path: rawPath, ProxyPath: proxyPath})
	if err != nil {
		t.Fatalf("resolve export path: %v", err)
	}
	if !usingProxy || path != proxyPath {
		t.Fatalf("resolve path = %q usingProxy=%t, want safe proxy %q", path, usingProxy, proxyPath)
	}
	if _, _, err := s.resolveExportSourcePath(&store.Source{ID: 1, Path: rawPath}); err == nil {
		t.Fatal("outside raw without proxy must be rejected")
	}
}

func TestPrepareImportInputCreatesStableSnapshot(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	sourcePath := filepath.Join(mediaDir, "clip.mp4")
	original := []byte("stable-original-content")
	if err := os.WriteFile(sourcePath, original, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	expectedQuickHash, err := media.QuickHash(sourcePath)
	if err != nil {
		t.Fatalf("quick hash source: %v", err)
	}
	expectedContentHash, err := media.ContentHash(sourcePath)
	if err != nil {
		t.Fatalf("content hash source: %v", err)
	}

	s := &server{d: Deps{DataDir: dataDir, MediaRoots: []string{mediaDir}}}
	snapshotPath, gotHash, cleanup, err := s.prepareImportInput(sourcePath, expectedContentHash)
	if err != nil {
		t.Fatalf("prepare snapshot: %v", err)
	}
	if gotHash != expectedQuickHash {
		t.Fatalf("snapshot quick hash = %q, want %q", gotHash, expectedQuickHash)
	}
	if snapshotPath == sourcePath {
		t.Fatal("snapshot must not reuse the user-provided source path")
	}
	snapshot, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if string(snapshot) != string(original) {
		t.Fatalf("snapshot content = %q, want %q", snapshot, original)
	}
	if err := os.WriteFile(sourcePath, []byte("changed-after-snapshot"), 0o644); err != nil {
		t.Fatalf("replace source after snapshot: %v", err)
	}
	snapshot, err = os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatalf("read stable snapshot: %v", err)
	}
	if string(snapshot) != string(original) {
		t.Fatalf("snapshot changed with source: %q", snapshot)
	}
	cleanup()
	if _, err := os.Stat(snapshotPath); !os.IsNotExist(err) {
		t.Fatalf("snapshot cleanup error = %v, want file removed", err)
	}
}

func TestRelinkSnapshotRejectsUnstableContent(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	sourcePath := filepath.Join(mediaDir, "unstable.mp4")
	if err := os.WriteFile(sourcePath, []byte("stable snapshot input"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	s := &server{d: Deps{
		DataDir:    filepath.Join(tmp, "data"),
		MediaRoots: []string{mediaDir},
		ContentHashFileFn: func(_ context.Context, _ *os.File) (string, error) {
			return "different-after-copy", nil
		},
	}}
	input, err := s.openImportInput(sourcePath)
	if err != nil {
		t.Fatalf("open source: %v", err)
	}
	_, _, _, cleanup, err := s.snapshotImportInputFromHandle(input)
	if err == nil {
		cleanup()
		t.Fatal("snapshot should reject unstable second content read")
	}
	cleanup()
}

func TestPrepareImportInputRejectsChangedSource(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	sourcePath := filepath.Join(mediaDir, "clip.mp4")
	if err := os.WriteFile(sourcePath, []byte("original"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	expectedHash, err := media.ContentHash(sourcePath)
	if err != nil {
		t.Fatalf("hash source: %v", err)
	}
	if err := os.WriteFile(sourcePath, []byte("replacement"), 0o644); err != nil {
		t.Fatalf("replace source: %v", err)
	}

	s := &server{d: Deps{DataDir: filepath.Join(tmp, "data"), MediaRoots: []string{mediaDir}}}
	_, _, cleanup, err := s.prepareImportInput(sourcePath, expectedHash)
	if err == nil {
		cleanup()
		t.Fatal("changed source should be rejected")
	}
	cleanup()
}

func TestPrepareImportInputRejectsMissingExpectedHash(t *testing.T) {
	s := &server{d: Deps{DataDir: t.TempDir()}}
	_, _, cleanup, err := s.prepareImportInput("/not-used.mp4", "")
	if err == nil {
		cleanup()
		t.Fatal("missing expected hash should fail closed")
	}
	cleanup()
}

func TestImportBatchUsesStableImportSnapshot(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	sourcePath := filepath.Join(mediaDir, "batch.mp4")
	if err := os.WriteFile(sourcePath, []byte("batch-original-content"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	barrierStarted := make(chan struct{})
	release := make(chan struct{})
	q := jobs.New(1, func(job jobs.Job) {
		if job.ID != 999 {
			return
		}
		close(barrierStarted)
		<-release
	})
	t.Cleanup(q.Close)
	if !q.TrySubmit(jobs.Job{ID: 999, Kind: "test-barrier"}, nil) {
		t.Fatal("submit queue barrier")
	}
	<-barrierStarted

	var probedPath atomic.Value
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		probedPath.Store(in)
		return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
	}
	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		SessionLocker: session.New(), DataDir: dataDir, MediaRoots: []string{mediaDir},
		Jobs: q, ProbeFn: mockProbe, FFmpegBin: "ffmpeg-does-not-exist",
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, err := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"batch snapshot"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	body := fmt.Sprintf(`{"paths":[%q]}`, sourcePath)
	resp = post(fmt.Sprintf("/projects/%d/sources/import-batch", project.ID), body)
	if resp.StatusCode != http.StatusAccepted {
		resp.Body.Close()
		t.Fatalf("import batch want 202 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	close(release)
	server.WaitImports()

	if value := probedPath.Load(); value == nil || !strings.Contains(value.(string), ".import-") {
		t.Fatalf("ProbeFn path = %v, want a staging snapshot", value)
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("read data dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".import-") {
			t.Fatalf("staging directory was not cleaned: %q", entry.Name())
		}
	}
}

// TestImportBatchRejectsSameInodeMiddleMutation 验证批量导入也保存请求阶段完整 hash 基线，
// 同 inode 原地改写并恢复 mtime 时不能把变更内容交给媒体处理。
func TestImportBatchRejectsSameInodeMiddleMutation(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	sourcePath := filepath.Join(mediaDir, "batch-mutation.mp4")
	originalContent := bytes.Repeat([]byte("b"), 2*64*1024+1)
	if err := os.WriteFile(sourcePath, originalContent, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	originalInfo, err := os.Stat(sourcePath)
	if err != nil {
		t.Fatalf("stat source: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pw, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	barrierStarted := make(chan struct{})
	release := make(chan struct{})
	q := jobs.New(1, func(job jobs.Job) {
		if job.ID != 999 {
			return
		}
		close(barrierStarted)
		<-release
	})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
		q.Close()
	})
	if !q.TrySubmit(jobs.Job{ID: 999, Kind: "test-barrier"}, nil) {
		t.Fatal("submit queue barrier")
	}
	<-barrierStarted

	var probeCalled atomic.Bool
	hashReady := make(chan struct{})
	var hashOnce sync.Once
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		probeCalled.Store(true)
		return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
	}
	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(pw)), FPS: 30,
		SessionLocker: session.New(), DataDir: dataDir, MediaRoots: []string{mediaDir},
		Jobs: q, ProbeFn: mockProbe, FFmpegBin: "ffmpeg-does-not-exist",
		ContentHashFileFn: func(_ context.Context, file *os.File) (string, error) {
			hash, err := media.ContentHashFile(file)
			hashOnce.Do(func() { close(hashReady) })
			return hash, err
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"batch mutation"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	resp = post(fmt.Sprintf("/projects/%d/sources/import-batch", project.ID), fmt.Sprintf(`{"paths":[%q]}`, sourcePath))
	if resp.StatusCode != http.StatusAccepted {
		resp.Body.Close()
		t.Fatalf("import batch want 202 got %d", resp.StatusCode)
	}
	var result struct {
		Sources []struct {
			ID int64 `json:"id"`
		} `json:"sources"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		resp.Body.Close()
		t.Fatalf("decode batch result: %v", err)
	}
	resp.Body.Close()
	if len(result.Sources) != 1 || result.Sources[0].ID <= 0 {
		t.Fatalf("unexpected batch result: %+v", result.Sources)
	}
	select {
	case <-hashReady:
	case <-time.After(2 * time.Second):
		t.Fatal("batch content hash baseline was not captured before mutation")
	}

	mutated := append([]byte(nil), originalContent...)
	mutated[len(mutated)/2] = 'm'
	f, err := os.OpenFile(sourcePath, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open source for mutation: %v", err)
	}
	if _, err := f.WriteAt(mutated[len(mutated)/2:len(mutated)/2+1], int64(len(mutated)/2)); err != nil {
		f.Close()
		t.Fatalf("write middle byte: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close mutated source: %v", err)
	}
	if err := os.Chtimes(sourcePath, originalInfo.ModTime(), originalInfo.ModTime()); err != nil {
		t.Fatalf("restore source mtime: %v", err)
	}
	currentInfo, err := os.Stat(sourcePath)
	if err != nil {
		t.Fatalf("stat mutated source: %v", err)
	}
	if !currentInfo.ModTime().Equal(originalInfo.ModTime()) {
		t.Fatalf("test setup did not restore mtime: got %v want %v", currentInfo.ModTime(), originalInfo.ModTime())
	}

	close(release)
	server.WaitImports()
	if probeCalled.Load() {
		t.Fatal("batch ProbeFn consumed same-inode content mutation")
	}
	updated, err := st.GetSource(result.Sources[0].ID)
	if err != nil {
		t.Fatalf("get batch source: %v", err)
	}
	if updated.Status != "failed" {
		t.Fatalf("batch mutated source status = %q, want failed", updated.Status)
	}
}

// TestImportBatchDeduplicatesSamePathInFlight 验证同一批次重复提交同一路径时复用同一 pending source，
// 不因请求内尚未 ready 而重复排队转码。
func TestImportBatchDeduplicatesSamePathInFlight(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	sourcePath := filepath.Join(mediaDir, "duplicate.mp4")
	if err := os.WriteFile(sourcePath, []byte("duplicate-content"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	barrierStarted := make(chan struct{})
	release := make(chan struct{})
	q := jobs.New(1, func(job jobs.Job) {
		if job.ID != 999 {
			return
		}
		close(barrierStarted)
		<-release
	})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
		q.Close()
	})
	if !q.TrySubmit(jobs.Job{ID: 999, Kind: "test-barrier"}, nil) {
		t.Fatal("submit queue barrier")
	}
	<-barrierStarted
	_, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		SessionLocker: session.New(), DataDir: dataDir, MediaRoots: []string{mediaDir}, Jobs: q,
		ProbeFn: func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
		},
		FFmpegBin: "ffmpeg-does-not-exist",
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"batch same path"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	body := fmt.Sprintf(`{"paths":[%q,%q]}`, sourcePath, sourcePath)
	resp = post(fmt.Sprintf("/projects/%d/sources/import-batch", project.ID), body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("import batch want 202 got %d", resp.StatusCode)
	}
	var payload struct {
		Sources []struct {
			ID int64 `json:"id"`
		} `json:"sources"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode batch response: %v", err)
	}
	if len(payload.Sources) != 2 {
		t.Fatalf("batch result count = %d, want 2", len(payload.Sources))
	}
	if payload.Sources[0].ID == 0 || payload.Sources[0].ID != payload.Sources[1].ID {
		t.Fatalf("same path should reuse source id, got %d and %d", payload.Sources[0].ID, payload.Sources[1].ID)
	}
	sources, err := st.ListSources(project.ID)
	if err != nil {
		t.Fatalf("list sources: %v", err)
	}
	if len(sources) != 1 {
		t.Fatalf("same path should create one source, got %d", len(sources))
	}
	close(release)
}

// TestImportBatchBindsDuplicateBeforeScheduling 验证同批结果全部绑定后才启动后台任务，
// 避免首个候选快速完成并删除临时 source 后，第二项仍复用已删除 ID。
func TestImportBatchBindsDuplicateBeforeScheduling(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	sourcePath := filepath.Join(mediaDir, "duplicate-ready.mp4")
	if err := os.WriteFile(sourcePath, []byte("duplicate-ready-content"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	contentHash, err := media.ContentHash(sourcePath)
	if err != nil {
		t.Fatalf("content hash source: %v", err)
	}
	quickHash, err := media.QuickHash(sourcePath)
	if err != nil {
		t.Fatalf("quick hash source: %v", err)
	}
	var batchRecorder *httptest.ResponseRecorder
	var scheduledBeforeResponse bool
	_, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		SessionLocker: session.New(), DataDir: dataDir, MediaRoots: []string{mediaDir},
		ScheduleImportFn: func(srcID int64, run func()) error {
			if batchRecorder == nil || batchRecorder.Body.Len() == 0 {
				scheduledBeforeResponse = true
			}
			// 模拟无队列时的快速候选完成，验证调度发生在响应已经写入之后。
			run()
			return nil
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"batch scheduling order"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()
	candidate, err := st.CreateSource(project.ID, sourcePath)
	if err != nil {
		t.Fatalf("create candidate: %v", err)
	}
	if err := st.UpdateSourceMeta(candidate.ID, store.SourceMeta{
		QuickHash: quickHash, ContentHash: contentHash, Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 1, Status: "ready",
	}); err != nil {
		t.Fatalf("seed candidate: %v", err)
	}

	parsedURL, err := url.Parse(httpSrv.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/projects/"+itoa(project.ID)+"/sources/import-batch", strings.NewReader(fmt.Sprintf(`{"paths":[%q,%q]}`, sourcePath, sourcePath)))
	for _, cookie := range jar.Cookies(parsedURL) {
		req.AddCookie(cookie)
	}
	batchRecorder = httptest.NewRecorder()
	handler.ServeHTTP(batchRecorder, req)
	if batchRecorder.Code != http.StatusAccepted {
		t.Fatalf("import batch want 202 got %d", batchRecorder.Code)
	}
	if scheduledBeforeResponse {
		t.Fatal("batch import scheduled a fast job before writing the response")
	}
	var payload struct {
		Sources []struct {
			ID int64 `json:"id"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(batchRecorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode batch response: %v", err)
	}
	if len(payload.Sources) != 2 || payload.Sources[0].ID == 0 || payload.Sources[0].ID != payload.Sources[1].ID {
		t.Fatalf("same path response IDs = %#v, want same nonzero ID", payload.Sources)
	}
}

func TestRelinkProbesStableImportSnapshot(t *testing.T) {
	var probedPath string
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		probedPath = in
		return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10}, nil
	}
	srv, st, dataDir := testServerWithDataDir(t, mockProbe)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(path string) string { return srv.URL + "/api" + path }
	post := func(path, body string) *http.Response {
		resp, err := client.Post(apiURL(path), "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return resp
	}

	resp := post("/login", `{"username":"admin","password":"pw"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"relink snapshot"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	src, err := st.CreateSource(project.ID, filepath.Join(dataDir, "old.mp4"))
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	proxyPath := filepath.Join(dataDir, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	if err := os.MkdirAll(filepath.Dir(proxyPath), 0o755); err != nil {
		t.Fatalf("create proxy dir: %v", err)
	}
	if err := os.WriteFile(proxyPath, []byte("proxy"), 0o644); err != nil {
		t.Fatalf("write proxy: %v", err)
	}
	newPath := filepath.Join(dataDir, "relink.mp4")
	if err := os.WriteFile(newPath, []byte("relink source"), 0o644); err != nil {
		t.Fatalf("write relink source: %v", err)
	}
	hash, err := media.QuickHash(newPath)
	if err != nil {
		t.Fatalf("hash relink source: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: hash, Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10, Status: "ready", Proxy720: proxyPath,
	}); err != nil {
		t.Fatalf("seed source metadata: %v", err)
	}

	resp = post(fmt.Sprintf("/projects/%d/sources/%d/relink", project.ID, src.ID), fmt.Sprintf(`{"new_path":%q}`, newPath))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("relink want 200 got %d", resp.StatusCode)
	}
	if probedPath == newPath || !strings.Contains(probedPath, ".import-") {
		t.Fatalf("ProbeFn path = %q, want a staging snapshot rather than original %q", probedPath, newPath)
	}
}

// TestRelinkRevalidatesLatestSourceSpecUnderLock 验证探测与提交之间发生并发源规格变化时，
// 重链必须在锁内重新匹配最新规格，不能用过期快照覆盖并发更新。
func TestRelinkRevalidatesLatestSourceSpecUnderLock(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	newPath := filepath.Join(mediaDir, "new.mp4")
	if err := os.WriteFile(newPath, []byte("new source"), 0o644); err != nil {
		t.Fatalf("write new media: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	a := auth.New("admin", string(hash))
	_, handler := NewWithServer(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		DataDir:       dataDir,
		MediaRoots:    []string{mediaDir},
		ProbeFn: func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
			// 模拟另一条请求在本请求完成锁外探测后提交了不兼容规格。
			if updateErr := st.UpdateSourceMeta(1, store.SourceMeta{
				ContentHash: "concurrent-hash",
				Codec:       "hevc",
				Width:       3840,
				Height:      2160,
				Fps:         60,
				DurationSec: 60,
				Status:      "ready",
			}); updateErr != nil {
				t.Fatalf("update concurrent source: %v", updateErr)
			}
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
		},
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = post("/projects", `{"name":"relink latest spec"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()
	src, err := st.CreateSource(project.ID, "/old.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if src.ID != 1 {
		t.Fatalf("source id = %d, want 1 for injected concurrent update", src.ID)
	}
	newHash, err := media.ContentHash(newPath)
	if err != nil {
		t.Fatalf("hash new media: %v", err)
	}
	quickHash, err := media.QuickHash(newPath)
	if err != nil {
		t.Fatalf("quick hash new media: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: quickHash, ContentHash: "old-hash", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 1, Status: "ready",
	}); err != nil {
		t.Fatalf("seed source metadata: %v", err)
	}

	resp = post(fmt.Sprintf("/projects/%d/sources/%d/relink", project.ID, src.ID), fmt.Sprintf(`{"new_path":%q}`, newPath))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("relink with changed latest spec want 409 got %d (new hash %s)", resp.StatusCode, newHash)
	}
	latest, err := st.GetSource(src.ID)
	if err != nil {
		t.Fatalf("get source after rejected relink: %v", err)
	}
	if latest.Path != "/old.mp4" || latest.ContentHash != "concurrent-hash" {
		t.Fatalf("rejected relink overwrote latest source: path=%q hash=%q", latest.Path, latest.ContentHash)
	}
}

// TestRelinkMarksPendingDuringProxyRegeneration 验证代理重生成完成前 source 不会暴露为 ready。
func TestRelinkMarksPendingDuringProxyRegeneration(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatalf("create media dir: %v", err)
	}
	oldPath := filepath.Join(mediaDir, "old.mp4")
	newPath := filepath.Join(mediaDir, "new.mp4")
	if err := os.WriteFile(oldPath, []byte("old source"), 0o644); err != nil {
		t.Fatalf("write old source: %v", err)
	}
	if err := os.WriteFile(newPath, []byte("new source"), 0o644); err != nil {
		t.Fatalf("write new source: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	barrierStarted := make(chan struct{})
	release := make(chan struct{})
	released := false
	q := jobs.New(1, func(job jobs.Job) {
		if job.ID != 999 {
			return
		}
		close(barrierStarted)
		<-release
	})
	t.Cleanup(func() {
		if !released {
			close(release)
		}
		q.Close()
	})
	if !q.TrySubmit(jobs.Job{ID: 999, Kind: "test-barrier"}, nil) {
		t.Fatal("submit queue barrier")
	}
	<-barrierStarted
	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		SessionLocker: session.New(), DataDir: dataDir, MediaRoots: []string{mediaDir}, Jobs: q,
		ProbeFn: func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 1}, nil
		},
		FFmpegBin: "ffmpeg-does-not-exist",
	})
	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string) *http.Response {
		resp, postErr := client.Post(httpSrv.URL+"/api"+path, "application/json", strings.NewReader(body))
		if postErr != nil {
			t.Fatalf("POST %s: %v", path, postErr)
		}
		return resp
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	resp = post("/projects", `{"name":"relink pending"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()
	src, err := st.CreateSource(project.ID, oldPath)
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	oldQuick, err := media.QuickHash(oldPath)
	if err != nil {
		t.Fatalf("hash old source: %v", err)
	}
	oldContent, err := media.ContentHash(oldPath)
	if err != nil {
		t.Fatalf("content hash old source: %v", err)
	}
	proxyPath := filepath.Join(dataDir, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	if err := os.MkdirAll(filepath.Dir(proxyPath), 0o755); err != nil {
		t.Fatalf("create proxy dir: %v", err)
	}
	if err := os.WriteFile(proxyPath, []byte("old proxy"), 0o644); err != nil {
		t.Fatalf("write proxy: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: oldQuick, ContentHash: oldContent, Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 1, Status: "ready", Proxy720: proxyPath,
	}); err != nil {
		t.Fatalf("seed source: %v", err)
	}
	resp = post(fmt.Sprintf("/projects/%d/sources/%d/relink", project.ID, src.ID), fmt.Sprintf(`{"new_path":%q}`, newPath))
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("relink want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	updated, err := st.GetSource(src.ID)
	if err != nil {
		t.Fatalf("get source: %v", err)
	}
	if updated.Status != "pending" {
		t.Fatalf("relink status = %q, want pending before regeneration", updated.Status)
	}
	released = true
	close(release)
	server.WaitImports()
}

func escapeJSON(s string) string {
	b, _ := json.Marshal(s)
	return strings.Trim(string(b), "\"")
}

func itoa(v int64) string {
	return fmt.Sprintf("%d", v)
}
