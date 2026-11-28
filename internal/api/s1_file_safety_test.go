package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// S1 只使用文件 SQLite、合成资产与真实认证 HTTP，不接触外部媒体。
func s1Fixture(t *testing.T) (*server, *store.Store, string, string, func(string, string) (int, []byte)) {
	t.Helper()
	data, target := t.TempDir(), t.TempDir()
	st, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("synthetic-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	s, srv := storageV510TestServer(t, Deps{Store: st, Auth: auth.New("probe", string(hash)),
		FPS: 30, DataDir: data, MediaRoots: []string{data}, ExternalStorageDirs: []string{target},
		SessionLocker: session.New(), CleanupThresholdBytes: 1})
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	request := func(path, body string) (int, []byte) {
		t.Helper()
		method := http.MethodPost
		if strings.HasPrefix(path, "DELETE ") {
			method = http.MethodDelete
			path = strings.TrimPrefix(path, "DELETE ")
		}
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		return r.StatusCode, b
	}
	code, b := request("/api/login", `{"username":"probe","password":"synthetic-password"}`)
	if code != 200 {
		t.Fatalf("login %d: %s", code, b)
	}
	return s, st, data, target, request
}

func s1Write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestS1CleanupKeepsActualSharedAndUnknownAssets(t *testing.T) {
	_, st, data, _, request := s1Fixture(t)
	p, err := st.CreateProject("synthetic")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"legacy.mp4", "12-import-task-version.mp4", "unknown-name.mp4"} {
		path := filepath.Join(data, "proxy", name)
		s1Write(t, path, name)
		src, err := st.CreateSource(p.ID, filepath.Join(data, "uploads", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: path, Status: "ready"}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.AppendClip(p.ID, src.ID, 0, 30); err != nil {
			t.Fatal(err)
		}
	}
	strip := filepath.Join(data, "strip", "versioned-directory")
	s1Write(t, filepath.Join(strip, "001.jpg"), "synthetic-frame")
	src, err := st.CreateSource(p.ID, filepath.Join(data, "uploads", "strip.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{StripDir: strip, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClip(p.ID, src.ID, 0, 30); err != nil {
		t.Fatal(err)
	}
	unknown := filepath.Join(data, "waveform", "unattributed.json")
	s1Write(t, unknown, "[]")
	code, b := request("/api/storage/cleanup", `{}`)
	if code != 200 {
		t.Fatalf("cleanup %d: %s", code, b)
	}
	for _, path := range []string{filepath.Join(data, "proxy", "legacy.mp4"), filepath.Join(data, "proxy", "12-import-task-version.mp4"), filepath.Join(data, "proxy", "unknown-name.mp4"), filepath.Join(strip, "001.jpg"), unknown} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("应保留资产被清理: %s: %v", filepath.Base(path), err)
		}
	}
}

func TestS1TransferCollisionKeepsBothFiles(t *testing.T) {
	_, _, data, target, request := s1Fixture(t)
	source, destination := filepath.Join(data, "proxy", "same.mp4"), filepath.Join(target, "proxy", "same.mp4")
	s1Write(t, source, "source")
	s1Write(t, destination, "existing")
	code, body := request("/api/storage/transfer", fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, target))
	if code != 200 {
		t.Fatalf("transfer %d: %s", code, body)
	}
	var result storageTransferResponse
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result.TransferredFiles != 0 || len(result.FailedFiles) != 1 {
		t.Errorf("碰撞结果: %s", body)
	}
	for path, want := range map[string]string{source: "source", destination: "existing"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("碰撞修改了资产: got %q err=%v", got, err)
		}
	}
}

func TestS1TransferDirectoryCancellationIsWholeAndPersistent(t *testing.T) {
	for _, cancelAt := range []int{1, 2, 3} {
		t.Run(fmt.Sprint(cancelAt), func(t *testing.T) {
			s, st, data, target, request := s1Fixture(t)
			p, _ := st.CreateProject("strip")
			source, _ := st.CreateSource(p.ID, filepath.Join(data, "uploads", "input.mp4"))
			strip := filepath.Join(data, "strip", "complete-asset")
			for _, name := range []string{"1.jpg", "2.jpg", "3.jpg"} {
				s1Write(t, filepath.Join(strip, name), name)
			}
			if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{StripDir: strip, Status: "ready"}); err != nil {
				t.Fatal(err)
			}
			operation := fmt.Sprintf("synthetic-cancel-%d", cancelAt)
			count := 0
			s.d.TransferFileHook = func(string) {
				count++
				if count == cancelAt {
					code, b := request("/api/storage/transfer/cancel", fmt.Sprintf(`{"operation_id":%q}`, operation))
					if code != 200 {
						t.Errorf("cancel %d %s", code, b)
					}
				}
			}
			code, b := request("/api/storage/transfer", fmt.Sprintf(`{"category":"strip","target_dir":%q,"operation_id":%q}`, target, operation))
			if code != 200 {
				t.Fatalf("transfer %d %s", code, b)
			}
			var result transferResult
			if err := json.Unmarshal(b, &result); err != nil {
				t.Fatal(err)
			}
			if !result.Canceled || result.TransferredFiles != 0 || result.RecoveryPending {
				t.Fatalf("partial directory published: %s", b)
			}
			current, _ := st.GetSource(source.ID)
			if current.StripDir != strip {
				t.Fatal("partial directory pointer changed")
			}
			for _, name := range []string{"1.jpg", "2.jpg", "3.jpg"} {
				if _, err := os.Stat(filepath.Join(strip, name)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := os.Stat(filepath.Join(target, "strip", "complete-asset")); !os.IsNotExist(err) {
				t.Fatalf("canceled target published: %v", err)
			}
			s1Write(t, filepath.Join(data, "waveform", "next.json"), "[]")
			code, b = request("/api/storage/transfer", fmt.Sprintf(`{"category":"waveform","target_dir":%q,"operation_id":%q}`, target, operation))
			if code != 200 || !strings.Contains(string(b), `"canceled":true`) {
				t.Fatalf("next category restarted: %d %s", code, b)
			}
			for i := 0; i < 2; i++ {
				if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 0 {
					t.Fatalf("recovery %d %v", pending, err)
				}
			}
		})
	}
}

func TestS1TransferDatabaseRejectKeepsOldReferenceAndFiles(t *testing.T) {
	_, st, data, target, request := s1Fixture(t)
	p, _ := st.CreateProject("db rejection")
	source, _ := st.CreateSource(p.ID, filepath.Join(data, "uploads", "input.mp4"))
	old := filepath.Join(data, "proxy", "owned.mp4")
	s1Write(t, old, "synthetic")
	if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{Proxy720: old, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	if err := st.DBExecForTest(`CREATE TRIGGER reject_s1_transfer BEFORE UPDATE OF proxy_path ON sources BEGIN SELECT RAISE(FAIL,'controlled database rejection'); END`); err != nil {
		t.Fatal(err)
	}
	code, b := request("/api/storage/transfer", fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, target))
	var result transferResult
	if code != 200 || json.Unmarshal(b, &result) != nil || !result.DBUpdateError || result.TransferredFiles != 0 || result.RecoveryPending {
		t.Fatalf("DB rejection %d %s", code, b)
	}
	current, _ := st.GetSource(source.ID)
	if current.ProxyPath != old {
		t.Fatal("DB rejection changed path")
	}
	if got, err := os.ReadFile(old); err != nil || string(got) != "synthetic" {
		t.Fatal("DB rejection lost original")
	}
	if _, err := os.Lstat(filepath.Join(target, "proxy", "owned.mp4")); !os.IsNotExist(err) {
		t.Fatalf("DB rejection target not rolled back: %v", err)
	}
}

func TestS1TransferTargetBoundariesAndConcurrentCollision(t *testing.T) {
	for _, mode := range []string{"root-link", "category-link", "file-link", "directory-collision", "replace-parent", "concurrent-file"} {
		t.Run(mode, func(t *testing.T) {
			s, _, data, target, request := s1Fixture(t)
			outside := t.TempDir()
			s1Write(t, filepath.Join(data, "proxy", "asset.mp4"), "source")
			s1Write(t, filepath.Join(outside, "sentinel"), "untouched")
			switch mode {
			case "root-link":
				if err := os.Remove(target); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, target); err != nil {
					t.Fatal(err)
				}
			case "category-link":
				if err := os.Symlink(outside, filepath.Join(target, "proxy")); err != nil {
					t.Fatal(err)
				}
			case "file-link":
				if err := os.Mkdir(filepath.Join(target, "proxy"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(outside, "sentinel"), filepath.Join(target, "proxy", "asset.mp4")); err != nil {
					t.Fatal(err)
				}
			case "directory-collision":
				if err := os.MkdirAll(filepath.Join(target, "proxy", "asset.mp4"), 0o755); err != nil {
					t.Fatal(err)
				}
			case "replace-parent":
				if err := os.Mkdir(filepath.Join(target, "proxy"), 0o755); err != nil {
					t.Fatal(err)
				}
				s.d.TransferFileHook = func(string) {
					if err := os.Rename(filepath.Join(target, "proxy"), filepath.Join(target, "held-proxy")); err != nil {
						t.Error(err)
					}
					if err := os.Symlink(outside, filepath.Join(target, "proxy")); err != nil {
						t.Error(err)
					}
				}
			case "concurrent-file":
				s.d.TransferFileHook = func(string) { s1Write(t, filepath.Join(target, "proxy", "asset.mp4"), "concurrent") }
			}
			code, b := request("/api/storage/transfer", fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, target))
			if code != 200 && code != 400 {
				t.Fatalf("boundary response %d %s", code, b)
			}
			if strings.Contains(string(b), outside) || strings.Contains(string(b), data) || strings.Contains(string(b), target) {
				t.Fatal("response exposed internal path")
			}
			if got, err := os.ReadFile(filepath.Join(data, "proxy", "asset.mp4")); err != nil || string(got) != "source" {
				t.Fatalf("original changed: %q %v", got, err)
			}
			if got, err := os.ReadFile(filepath.Join(outside, "sentinel")); err != nil || string(got) != "untouched" {
				t.Fatal("existing target changed")
			}
			if _, err := os.Stat(filepath.Join(outside, "asset.mp4")); !os.IsNotExist(err) {
				t.Fatal("write escaped target")
			}
			if mode == "concurrent-file" {
				got, _ := os.ReadFile(filepath.Join(target, "proxy", "asset.mp4"))
				if string(got) != "concurrent" {
					t.Fatal("concurrent target overwritten")
				}
			}
		})
	}
}

func TestS1TransferCopyFailureKeepsOriginal(t *testing.T) {
	s, st, data, target, request := s1Fixture(t)
	old := filepath.Join(data, "proxy", "asset.mp4")
	s1Write(t, old, "synthetic")
	s.d.TransferCopyFn = func(_ context.Context, _ <-chan struct{}, out io.Writer, _ io.Reader) (int64, error) {
		n, _ := out.Write([]byte("partial"))
		return int64(n), syscall.ENOSPC
	}
	code, b := request("/api/storage/transfer", fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, target))
	var result transferResult
	if code != 200 || json.Unmarshal(b, &result) != nil || result.TransferredFiles != 0 || len(result.FailedFiles) != 1 || result.RecoveryPending {
		t.Fatalf("copy failure %d %s", code, b)
	}
	if got, _ := os.ReadFile(old); string(got) != "synthetic" {
		t.Fatal("copy failure removed source")
	}
	if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 0 {
		t.Fatalf("copy recovery %d %v", pending, err)
	}
}

func TestS1TransferCrashChild(t *testing.T) {
	phase := os.Getenv("NDC_S1_CRASH_PHASE")
	if phase == "" {
		t.Skip("仅由隔离崩溃测试子进程执行")
	}
	data, target, db := os.Getenv("NDC_S1_DATA"), os.Getenv("NDC_S1_TARGET"), os.Getenv("NDC_S1_DB")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := st.CreateProject("crash probe")
	source, _ := st.CreateSource(p.ID, filepath.Join(data, "uploads", "input.mp4"))
	old := filepath.Join(data, "strip", "asset")
	s1Write(t, filepath.Join(old, "1.jpg"), "synthetic")
	if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{StripDir: old, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("synthetic"), bcrypt.MinCost)
	_, srv := storageV510TestServer(t, Deps{Store: st, Auth: auth.New("probe", string(hash)), DataDir: data, ExternalStorageDirs: []string{target}, FPS: 30,
		TransferPhaseHook: func(at, id string) {
			if at == phase {
				os.Exit(77)
			}
		}})
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp, err := client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"probe","password":"synthetic"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	resp, err = client.Post(srv.URL+"/api/storage/transfer", "application/json", strings.NewReader(fmt.Sprintf(`{"category":"strip","target_dir":%q}`, target)))
	if err == nil {
		resp.Body.Close()
	}
	t.Fatalf("expected process termination at %s; got %v", phase, err)
}

func TestS1TransferProcessRestartRecovery(t *testing.T) {
	for _, phase := range []string{"prepared", "copied", "published", "committed"} {
		t.Run(phase, func(t *testing.T) {
			data, target, db := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "app.db")
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestS1TransferCrashChild$", "-test.v")
			cmd.Env = append(os.Environ(), "NDC_S1_CRASH_PHASE="+phase, "NDC_S1_DATA="+data, "NDC_S1_TARGET="+target, "NDC_S1_DB="+db, "GIN_MODE=release")
			output, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 77 {
				t.Fatalf("child exit: %v %s", err, output)
			}
			st, err := store.Open(db)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			for i := 0; i < 2; i++ {
				if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 0 {
					t.Fatalf("restart recovery %d %v", pending, err)
				}
			}
			sources, err := st.ListAllSources()
			if err != nil || len(sources) != 1 {
				t.Fatal("source missing after restart")
			}
			want := filepath.Join(data, "strip", "asset")
			if phase == "committed" {
				want = filepath.Join(target, "strip", "asset")
			}
			if sources[0].StripDir != want {
				t.Fatalf("restart path %q, want %q", sources[0].StripDir, want)
			}
			if got, err := os.ReadFile(filepath.Join(want, "1.jpg")); err != nil || string(got) != "synthetic" {
				t.Fatal("restart lost complete asset")
			}
		})
	}
}

func TestS1CleanupCopyProjectAndHistoryKeepActualAssets(t *testing.T) {
	_, st, data, _, request := s1Fixture(t)
	p, _ := st.CreateProject("original")
	src, _ := st.CreateSource(p.ID, filepath.Join(data, "uploads", "synthetic.mp4"))
	proxy := filepath.Join(data, "proxy", fmt.Sprintf("%d-import-task-version.mp4", src.ID))
	s1Write(t, proxy, "shared-proxy")
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Proxy720: proxy, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClip(p.ID, src.ID, 0, 30); err != nil {
		t.Fatal(err)
	}
	code, b := request(fmt.Sprintf("/api/projects/%d/duplicate", p.ID), `{}`)
	var duplicate store.Project
	if code != 200 || json.Unmarshal(b, &duplicate) != nil {
		t.Fatalf("duplicate %d %s", code, b)
	}
	code, b = request(fmt.Sprintf("DELETE /api/projects/%d", p.ID), "")
	if code != 200 {
		t.Fatalf("delete original %d %s", code, b)
	}
	code, b = request("/api/storage/cleanup", `{}`)
	if code != 200 {
		t.Fatalf("cleanup %d %s", code, b)
	}
	if got, err := os.ReadFile(proxy); err != nil || string(got) != "shared-proxy" {
		t.Fatal("cleanup lost duplicate's shared asset")
	}
	clips, _ := st.ListClips(duplicate.ID)
	if len(clips) != 1 || clips[0].SourceID == src.ID {
		t.Fatal("duplicate ownership regression")
	}
	// 有效历史仍依赖现存 Source；显式删孤儿 Source 的 A04/R1 协议继续留在 S2。
	code, b = request(fmt.Sprintf("/api/projects/%d/clips/%d/delete", duplicate.ID, clips[0].ID), `{}`)
	if code != 200 {
		t.Fatalf("delete clip %d %s", code, b)
	}
	code, b = request("/api/storage/cleanup", `{}`)
	if code != 200 {
		t.Fatal(string(b))
	}
	code, b = request(fmt.Sprintf("/api/projects/%d/undo", duplicate.ID), `{}`)
	if code != 200 {
		t.Fatalf("history restore %d %s", code, b)
	}
	if got, err := os.ReadFile(proxy); err != nil || string(got) != "shared-proxy" {
		t.Fatal("cleanup lost history asset")
	}
}

func TestS1CleanupReferenceLeaseAndQueryFailure(t *testing.T) {
	s, st, data, _, request := s1Fixture(t)
	p, _ := st.CreateProject("lease")
	source, _ := st.CreateSource(p.ID, filepath.Join(data, "uploads", "input.mp4"))
	path := filepath.Join(data, "proxy", "999.mp4")
	s1Write(t, path, "synthetic")
	lease := st.AcquireSourcePathRead([]string{path})
	done := make(chan struct{})
	go func() { request("/api/storage/cleanup", `{}`); close(done) }()
	select {
	case <-done:
		t.Fatal("cleanup passed live publication lease")
	case <-time.After(20 * time.Millisecond):
	}
	if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{Proxy720: path}); err != nil {
		lease.Release()
		t.Fatal(err)
	}
	lease.Release()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup deadlocked")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("new actual reference was deleted")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if s.shouldDeleteCleanupFile("proxy", path) {
		t.Fatal("query failure allowed deletion")
	}
}

func TestS1RecoveryKeepsChangedPublishedTarget(t *testing.T) {
	for _, directory := range []bool{false, true} {
		t.Run(fmt.Sprint(directory), func(t *testing.T) {
			_, st, data, target, _ := s1Fixture(t)
			rel := filepath.Join("proxy", "asset.mp4")
			if directory {
				rel = filepath.Join("strip", "asset")
			}
			u := transferUnit{Target: target, Rel: rel, Directory: directory, Stage: filepath.Join(".ndc-transfer-0123456789abcdef0123456789abcdef", "asset")}
			id := "0123456789abcdef0123456789abcdef"
			path := filepath.Join(data, rel)
			if directory {
				path = filepath.Join(path, "1.jpg")
			}
			s1Write(t, path, "original")
			sr, _ := os.OpenRoot(data)
			defer sr.Close()
			dr, _ := openTransferTarget(target, []string{target})
			defer dr.Close()
			var err error
			u.Files, err = listTransferFiles(sr, rel, directory)
			if err != nil {
				t.Fatal(err)
			}
			if err = st.CreateStorageTransfer(id, u); err != nil {
				t.Fatal(err)
			}
			if err = copyTransferUnit(t.Context(), nil, sr, dr, u, nil, data, nil); err != nil {
				t.Fatal(err)
			}
			if err = publishTransferUnit(dr, id, u); err != nil {
				t.Fatal(err)
			}
			changed := filepath.Join(target, rel)
			if directory {
				changed = filepath.Join(changed, "1.jpg")
			}
			s1Write(t, changed, "changed-after-publication")
			for i := 0; i < 2; i++ {
				pending, err := RecoverStorageTransfers(st, data, []string{target})
				if err != nil || pending != 1 {
					t.Fatalf("changed target should remain pending: %d %v", pending, err)
				}
			}
			if got, _ := os.ReadFile(changed); string(got) != "changed-after-publication" {
				t.Fatal("recovery deleted changed target")
			}
			if got, _ := os.ReadFile(path); string(got) != "original" {
				t.Fatal("recovery deleted original")
			}
		})
	}
}
