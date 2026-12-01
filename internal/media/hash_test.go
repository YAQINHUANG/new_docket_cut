package media

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type blockingHashReader struct {
	started  chan struct{}
	release  chan struct{}
	finished chan struct{}
}

func (r *blockingHashReader) Read([]byte) (int, error) {
	defer close(r.finished)
	select {
	case <-r.started:
	default:
		close(r.started)
	}
	<-r.release
	return 0, io.EOF
}

func TestContentHashReaderContextStopsBlockedRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &blockingHashReader{started: make(chan struct{}), release: make(chan struct{}), finished: make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		_, err := contentHashReaderContext(ctx, r)
		done <- err
	}()
	select {
	case <-r.started:
	case <-time.After(time.Second):
		t.Fatal("hash reader did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}
	case <-time.After(time.Second):
		close(r.release)
		t.Fatal("content hash remained blocked after context cancellation")
	}
	close(r.release)
	select {
	case <-r.finished:
	case <-time.After(time.Second):
		t.Fatal("blocked reader did not finish after release")
	}
}

func TestContentHashContextStopsWhenCancelled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cancelled-content.bin")
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), 2*1024*1024), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ContentHashContext(ctx, path)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestContentHashFileContextStopsBlockedPipeRead(t *testing.T) {
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatalf("create pipe: %v", err)
	}
	defer writeEnd.Close()
	defer readEnd.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, hashErr := ContentHashFileContext(ctx, readEnd)
		done <- hashErr
	}()
	// 管道没有数据，给阻塞 Read 一个短窗口后取消；该回归验证可中断管道
	// 路径的有限时间收敛，不把 Sleep 误当作真实 NAS/SMB 已进入 Read 的证明。
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case hashErr := <-done:
		if !errors.Is(hashErr, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", hashErr)
		}
	case <-time.After(time.Second):
		t.Fatal("ContentHashFileContext remained blocked on a pipe read")
	}
}

func TestQuickHashStableAndDistinct(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.bin")
	os.WriteFile(a, []byte("hello world content for hashing 12345"), 0o600)
	h1, err := QuickHash(a)
	if err != nil || h1 == "" {
		t.Fatalf("hash a: %v", err)
	}
	h2, _ := QuickHash(a)
	if h1 != h2 {
		t.Fatal("hash must be stable")
	}
	b := filepath.Join(dir, "b.bin")
	os.WriteFile(b, []byte("different content entirely here 67890"), 0o600)
	hb, _ := QuickHash(b)
	if hb == h1 {
		t.Fatal("different files must differ")
	}
}

func TestQuickHashEmptyFile(t *testing.T) {
	tmp := t.TempDir() + "/empty.mp4"
	os.WriteFile(tmp, []byte{}, 0644)
	hash, err := QuickHash(tmp)
	if err != nil {
		t.Errorf("empty file should not error: %v", err)
	}
	if hash == "" {
		t.Error("empty file should return non-empty hash")
	}
}

func TestQuickHashFileMatchesPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "handle.bin")
	if err := os.WriteFile(path, []byte("handle-bound quick hash"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open file: %v", err)
	}
	defer f.Close()
	fromPath, err := QuickHash(path)
	if err != nil {
		t.Fatalf("QuickHash: %v", err)
	}
	if _, err := f.Seek(4, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	fromFile, err := QuickHashFile(f)
	if err != nil {
		t.Fatalf("QuickHashFile: %v", err)
	}
	if fromFile != fromPath {
		t.Fatalf("QuickHashFile = %q, QuickHash = %q", fromFile, fromPath)
	}
	if offset, err := f.Seek(0, io.SeekCurrent); err != nil || offset != 4 {
		t.Errorf("QuickHashFile changed the caller's offset: %d (%v)", offset, err)
	}
}

func TestContentHashDetectsMiddleContentChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "middle-change.bin")
	content := bytes.Repeat([]byte("x"), 2*64*1024+1)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write original: %v", err)
	}
	first, err := ContentHash(path)
	if err != nil {
		t.Fatalf("hash original: %v", err)
	}
	content[len(content)/2] = 'y'
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write replacement: %v", err)
	}
	second, err := ContentHash(path)
	if err != nil {
		t.Fatalf("hash replacement: %v", err)
	}
	if first == second {
		t.Fatalf("content hash did not change for middle-byte mutation: %q", first)
	}
}

func TestContentHashFileMatchesPathAndRestoresOffset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "content-handle.bin")
	if err := os.WriteFile(path, bytes.Repeat([]byte("content-handle"), 8192), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open source: %v", err)
	}
	defer f.Close()
	if _, err := f.Seek(7, 0); err != nil {
		t.Fatalf("seek before hash: %v", err)
	}
	want, err := ContentHash(path)
	if err != nil {
		t.Fatalf("ContentHash: %v", err)
	}
	got, err := ContentHashFile(f)
	if err != nil {
		t.Fatalf("ContentHashFile: %v", err)
	}
	if got != want {
		t.Fatalf("ContentHashFile = %q, ContentHash = %q", got, want)
	}
	offset, err := f.Seek(0, 1)
	if err != nil {
		t.Fatalf("seek after hash: %v", err)
	}
	if offset != 7 {
		t.Fatalf("ContentHashFile changed offset to %d, want 7", offset)
	}
}
