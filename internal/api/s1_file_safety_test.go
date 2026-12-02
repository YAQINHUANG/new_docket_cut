package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/cleanup"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// S1 只使用文件 SQLite、合成资产与真实认证 HTTP，不接触外部媒体。
func s1Fixture(t *testing.T) (*server, *store.Store, string, string, func(string, string, ...int64) (int, []byte)) {
	t.Helper()
	data, target := canonicalTransferTempDir(t), canonicalTransferTempDir(t)
	st, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s, request := s1StorageServer(t, st, data, target)
	return s, st, data, target, request
}

func s1StorageServer(t *testing.T, st *store.Store, data, target string) (*server, func(string, string, ...int64) (int, []byte)) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("synthetic-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	s, srv := storageV510TestServer(t, Deps{Store: st, Auth: auth.New("probe", string(hash)),
		FPS: 30, DataDir: data, MediaRoots: []string{data}, ExternalStorageDirs: []string{target},
		SessionLocker: session.New(), CleanupThresholdBytes: 1})
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	request := func(path, body string, epochs ...int64) (int, []byte) {
		t.Helper()
		method := http.MethodPost
		if strings.HasPrefix(path, "DELETE ") {
			method = http.MethodDelete
			path = strings.TrimPrefix(path, "DELETE ")
		} else if strings.HasPrefix(path, "GET ") {
			method = http.MethodGet
			path = strings.TrimPrefix(path, "GET ")
		}
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if len(epochs) == 1 {
			req.Header.Set(historyEpochHeader, fmt.Sprint(epochs[0]))
		}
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
	return s, request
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
	const versionedProxy = "12-import-1700000000000000000-1.mp4"
	names := []string{"legacy.mp4", "12-import-task-version.mp4", "unknown-name.mp4", versionedProxy}
	var playbackURL string
	for _, name := range names {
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
		if name == versionedProxy {
			playbackURL = fmt.Sprintf("GET /files/proxy/%d.mp4", src.ID)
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
	code, b := request("/api/storage/cleanup", `{"confirm":true}`)
	if code != 200 {
		t.Fatalf("cleanup %d: %s", code, b)
	}
	paths := []string{filepath.Join(strip, "001.jpg"), unknown}
	for _, name := range names {
		paths = append(paths, filepath.Join(data, "proxy", name))
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("应保留资产被清理: %s: %v", filepath.Base(path), err)
		}
	}
	if code, body := request(playbackURL, ""); code != http.StatusOK || string(body) != versionedProxy {
		t.Fatalf("清理后代理应仍可通过素材 ID 读取，收到 %d: %s", code, body)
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

func TestS1TransferDirectoryCancellationKeepsWholeAsset(t *testing.T) {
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
			for i := 0; i < 2; i++ {
				if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 0 {
					t.Fatalf("recovery %d %v", pending, err)
				}
			}
		})
	}
}

func TestS1TransferCancellationBetweenCategoriesSurvivesRestart(t *testing.T) {
	data, target, db := canonicalTransferTempDir(t), canonicalTransferTempDir(t), filepath.Join(t.TempDir(), "app.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	_, request := s1StorageServer(t, st, data, target)
	const operation = "synthetic-cancel-between-categories"
	proxy := filepath.Join("proxy", "first.mp4")
	waveform := filepath.Join("waveform", "next.json")
	s1Write(t, filepath.Join(data, proxy), "first")
	s1Write(t, filepath.Join(data, waveform), "[]")
	transfer := func(cat, id, destination string) transferResult {
		t.Helper()
		code, b := request("/api/storage/transfer", fmt.Sprintf(`{"category":%q,"target_dir":%q,"operation_id":%q}`, cat, destination, id))
		var result transferResult
		if code != 200 || json.Unmarshal(b, &result) != nil {
			t.Fatalf("transfer %d %s", code, b)
		}
		return result
	}
	if got := transfer("proxy", operation, target); got.Status != "completed" || got.TransferredFiles != 1 {
		t.Fatalf("first category did not finish: %+v", got)
	}
	for range 2 {
		code, b := request("/api/storage/transfer/cancel", fmt.Sprintf(`{"operation_id":%q}`, operation))
		if code != 200 || !strings.Contains(string(b), `"canceled":true`) {
			t.Fatalf("cancel between categories %d %s", code, b)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	_, request = s1StorageServer(t, reopened, data, target)
	missingTarget := filepath.Join(target, "late-next-category")
	if got := transfer("waveform", operation, missingTarget); got.Status != "canceled" || !got.Canceled || got.TransferredFiles != 0 || got.RecoveryPending {
		t.Fatalf("late next category restarted: %+v", got)
	}
	for path, want := range map[string]string{filepath.Join(target, proxy): "first", filepath.Join(data, waveform): "[]"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("cancel lost asset: %q, %v", got, err)
		}
	}
	if _, err := os.Stat(missingTarget); !os.IsNotExist(err) {
		t.Fatalf("late request published a target: %v", err)
	}
	if got := transfer("waveform", "synthetic-fresh-operation", target); got.Status != "completed" || got.TransferredFiles != 1 {
		t.Fatalf("cancel affected a fresh operation: %+v", got)
	}
}

func TestS1TransferDatabaseRejectKeepsOldReferenceAndFiles(t *testing.T) {
	_, st, data, target, request := s1Fixture(t)
	p, _ := st.CreateProject("db rejection")
	original := filepath.Join(data, "uploads", "input.mp4")
	s1Write(t, original, "independent source")
	source, _ := st.CreateSource(p.ID, original)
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

func TestS1TransferDatabaseCommitFailureRollsBackReferencesAndFiles(t *testing.T) {
	_, st, data, target, request := s1Fixture(t)
	proxy := filepath.Join(data, "proxy", "shared.mp4")
	s1Write(t, proxy, "synthetic")
	var sourceIDs []int64
	for _, name := range []string{"original", "shared"} {
		p, err := st.CreateProject(name)
		if err != nil {
			t.Fatal(err)
		}
		original := filepath.Join(data, "uploads", name+".mp4")
		s1Write(t, original, "independent source")
		source, err := st.CreateSource(p.ID, original)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{Proxy720: proxy, Status: "ready"}); err != nil {
			t.Fatal(err)
		}
		sourceIDs = append(sourceIDs, source.ID)
	}
	for _, ddl := range []string{
		`CREATE TABLE commit_probe_parent(id INTEGER PRIMARY KEY)`,
		`CREATE TABLE commit_probe_child(parent_id INTEGER REFERENCES commit_probe_parent(id) DEFERRABLE INITIALLY DEFERRED)`,
		`CREATE TRIGGER reject_s1_commit AFTER UPDATE OF state ON storage_transfer_jobs
		 WHEN NEW.state='committed' BEGIN INSERT INTO commit_probe_child(parent_id) VALUES(1); END`,
	} {
		if err := st.DBExecForTest(ddl); err != nil {
			t.Fatal(err)
		}
	}
	code, b := request("/api/storage/transfer", fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, target))
	var result transferResult
	if code != 200 || json.Unmarshal(b, &result) != nil || !result.DBUpdateError || result.TransferredFiles != 0 || result.UpdatedSources != 0 || result.RecoveryPending || result.Status != "partial" {
		t.Fatalf("DB commit failure %d %s", code, b)
	}
	for _, id := range sourceIDs {
		source, err := st.GetSource(id)
		if err != nil || source.ProxyPath != proxy {
			t.Fatalf("commit failure changed source %d: %v", id, err)
		}
	}
	if got, err := os.ReadFile(proxy); err != nil || string(got) != "synthetic" {
		t.Fatalf("commit failure lost original: %q, %v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(target, "proxy", "shared.mp4")); !os.IsNotExist(err) {
		t.Fatalf("commit failure target not rolled back: %v", err)
	}
	var rows int
	if err := st.DBQueryRowForTest(`SELECT count(*) FROM commit_probe_child`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("failed transaction left a partial write: %d, %v", rows, err)
	}
	if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 0 {
		t.Fatalf("commit failure left pending recovery: %d, %v", pending, err)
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
	original := filepath.Join(data, "uploads", "input.mp4")
	s1Write(t, original, "independent source")
	source, _ := st.CreateSource(p.ID, original)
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
			data, target, db := canonicalTransferTempDir(t), canonicalTransferTempDir(t), filepath.Join(t.TempDir(), "app.db")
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
			if phase == "published" {
				// The archive mount disappeared, leaving an empty directory at
				// the same visible path. Absence on that disk is not a rollback.
				disconnected := target + ".disconnected"
				if err := os.Rename(target, disconnected); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.RemoveAll(disconnected) })
				if err := os.Mkdir(target, 0o700); err != nil {
					t.Fatal(err)
				}
				if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 1 {
					t.Errorf("recovery on a different volume must keep the journal: %d, %v", pending, err)
				}
				checkFixtureBytes(t, filepath.Join(disconnected, "strip", "asset", "1.jpg"), "synthetic")
				if err := os.Remove(target); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(disconnected, target); err != nil {
					t.Fatal(err)
				}
			}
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
			if phase == "published" {
				if _, err := os.Stat(filepath.Join(target, "strip", "asset")); !os.IsNotExist(err) {
					t.Fatalf("rollback after reconnect must retire its own target copy: %v", err)
				}
			}
		})
	}
}

func TestS1TransferDirectoryReleaseResumesAndKeepsEmptyMembers(t *testing.T) {
	s, st, data, target, request := s1Fixture(t)
	p, err := st.CreateProject("remaining directory members")
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(data, "uploads", "synthetic.mp4")
	s1Write(t, original, "independent source")
	source, err := st.CreateSource(p.ID, original)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(data, "strip", "asset")
	s1Write(t, filepath.Join(old, "1.jpg"), "first")
	s1Write(t, filepath.Join(old, "nested", "2.jpg"), "second")
	empty := filepath.Join("nested", "empty")
	if err := os.Mkdir(filepath.Join(old, empty), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{StripDir: old, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	s.d.TransferPhaseHook = func(phase, _ string) {
		if phase == "committed" {
			// 模拟上次已释放一个目录成员后中断，当前仍需整理剩余旧成员。
			if err := os.Remove(filepath.Join(old, "1.jpg")); err != nil {
				t.Error(err)
			}
		}
	}
	code, b := request("/api/storage/transfer", fmt.Sprintf(`{"category":"strip","target_dir":%q}`, target))
	var result transferResult
	if code != 200 || json.Unmarshal(b, &result) != nil || result.Status != "completed" || result.TransferredFiles != 2 || result.RecoveryPending {
		t.Fatalf("resume directory release %d %s", code, b)
	}
	destination := filepath.Join(target, "strip", "asset")
	updated, err := st.GetSource(source.ID)
	if err != nil || updated.StripDir != destination {
		t.Fatalf("directory did not commit: %v", err)
	}
	for member, want := range map[string]string{"1.jpg": "first", filepath.Join("nested", "2.jpg"): "second"} {
		if got, err := os.ReadFile(filepath.Join(destination, member)); err != nil || string(got) != want {
			t.Fatalf("complete target member missing: %q, %v", got, err)
		}
	}
	if info, err := os.Stat(filepath.Join(destination, empty)); err != nil || !info.IsDir() {
		t.Fatalf("empty nested directory was lost: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old directory was not retired: %v", err)
	}
	for range 2 {
		if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 0 {
			t.Fatalf("directory recovery is not idempotent: %d, %v", pending, err)
		}
	}
}

func TestS1RecoveryCommittedTargetRequiresCompleteRepair(t *testing.T) {
	s, st, data, target, request := s1Fixture(t)
	p, err := st.CreateProject("committed repair")
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(data, "uploads", "synthetic.mp4")
	s1Write(t, original, "independent source")
	source, err := st.CreateSource(p.ID, original)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(data, "strip", "asset", "1.jpg")
	destination := filepath.Join(target, "strip", "asset", "1.jpg")
	s1Write(t, old, "original")
	if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{StripDir: filepath.Dir(old), Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	s.d.TransferPhaseHook = func(phase, _ string) {
		if phase == "committed" {
			if err := os.WriteFile(destination, []byte("changed"), 0o600); err != nil {
				t.Error(err)
			}
		}
	}
	code, b := request("/api/storage/transfer", fmt.Sprintf(`{"category":"strip","target_dir":%q}`, target))
	var result transferResult
	if code != 200 || json.Unmarshal(b, &result) != nil || result.Status != "recovery_pending" || !result.RecoveryPending || result.FreedBytes != 0 {
		t.Fatalf("unreadable committed target not reported: %d %s", code, b)
	}
	for range 2 {
		if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 1 {
			t.Fatalf("changed target should remain pending: %d, %v", pending, err)
		}
	}
	for path, want := range map[string]string{old: "original", destination: "changed"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("recovery lost competing asset: %q, %v", got, err)
		}
	}
	backup := filepath.Join(target, "preserved-synthetic-copy.jpg")
	if err := os.Rename(destination, backup); err != nil {
		t.Fatal(err)
	}
	s1Write(t, destination, "original")
	for range 2 {
		if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 0 {
			t.Fatalf("repair did not settle committed transfer: %d, %v", pending, err)
		}
	}
	updated, err := st.GetSource(source.ID)
	if err != nil || updated.StripDir != filepath.Dir(destination) {
		t.Fatalf("repair changed the committed reference: %v", err)
	}
	for path, want := range map[string]string{backup: "changed", destination: "original"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("repair lost recorded asset: %q, %v", got, err)
		}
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
	code, b = request("/api/storage/cleanup", `{"confirm":true}`)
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
	// 历史窗口内 Source 及共享代理继续可恢复。
	meta, err := st.HistoryMeta(duplicate.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, b = request(fmt.Sprintf("/api/projects/%d/clips/%d/delete", duplicate.ID, clips[0].ID), `{}`, meta.Epoch)
	if code != 200 {
		t.Fatalf("delete clip %d %s", code, b)
	}
	code, b = request("/api/storage/cleanup", `{"confirm":true}`)
	if code != 200 {
		t.Fatal(string(b))
	}
	meta, err = st.HistoryMeta(duplicate.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, b = request(fmt.Sprintf("/api/projects/%d/undo", duplicate.ID), historyBody("a04-shared-asset-undo", store.HistoryState{HistoryMeta: meta}))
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
	go func() { request("/api/storage/cleanup", `{"confirm":true}`); close(done) }()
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
	for _, mode := range []string{"file", "directory-file", "directory-empty", "missing-source"} {
		t.Run(mode, func(t *testing.T) {
			directory := strings.HasPrefix(mode, "directory-")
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
			dr, _ := openTransferTarget(target, []string{target}, false)
			defer dr.Close()
			var err error
			u.Files, u.Dirs, err = listTransferAsset(t.Context(), nil, sr, rel, directory)
			if err != nil {
				t.Fatal(err)
			}
			if err = st.CreateStorageTransfer(id, u); err != nil {
				t.Fatal(err)
			}
			if err = copyTransferUnit(t.Context(), nil, sr, dr, id, u, nil, data, nil); err != nil {
				t.Fatal(err)
			}
			if err = publishTransferUnit(dr, id, u); err != nil {
				t.Fatal(err)
			}
			changed := filepath.Join(target, rel)
			if directory {
				changed = filepath.Join(changed, "1.jpg")
			}
			unknown := filepath.Join(target, rel, "new-empty-directory")
			sourceBackup := filepath.Join(t.TempDir(), "unavailable.mp4")
			switch mode {
			case "directory-empty":
				if err := os.Mkdir(unknown, 0o700); err != nil {
					t.Fatal(err)
				}
			case "missing-source":
				if err := os.Rename(path, sourceBackup); err != nil {
					t.Fatal(err)
				}
			default:
				s1Write(t, changed, "changed-after-publication")
			}
			for i := 0; i < 2; i++ {
				pending, err := RecoverStorageTransfers(st, data, []string{target})
				if err != nil || pending != 1 {
					t.Fatalf("changed target should remain pending: %d %v", pending, err)
				}
			}
			switch mode {
			case "directory-empty":
				if info, err := os.Stat(unknown); err != nil || !info.IsDir() {
					t.Fatal("recovery deleted unknown empty directory")
				}
			case "missing-source":
				if got, _ := os.ReadFile(changed); string(got) != "original" {
					t.Fatal("recovery deleted the only accessible copy")
				}
				if err := os.Rename(sourceBackup, path); err != nil {
					t.Fatal(err)
				}
				if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 0 {
					t.Fatalf("restored source did not allow recovery: %d, %v", pending, err)
				}
			default:
				if got, _ := os.ReadFile(changed); string(got) != "changed-after-publication" {
					t.Fatal("recovery deleted changed target")
				}
			}
			if got, _ := os.ReadFile(path); string(got) != "original" {
				t.Fatal("recovery deleted original")
			}
		})
	}
}

func TestS1RecoveryPreservesPreexistingStageContents(t *testing.T) {
	s, st, data, target, request := s1Fixture(t)
	old := filepath.Join(data, "proxy", "asset.mp4")
	s1Write(t, old, "source")
	s.d.TransferPhaseHook = func(phase, id string) {
		if phase == "prepared" {
			dir := filepath.Join(target, ".ndc-transfer-"+id)
			existing := filepath.Join(dir, "unrelated.txt")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Error(err)
				return
			}
			if err := os.WriteFile(existing, []byte("unrelated"), 0o600); err != nil {
				t.Error(err)
			}
		}
	}
	code, b := request("/api/storage/transfer", fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, target))
	var result transferResult
	if code != 200 || json.Unmarshal(b, &result) != nil || !result.RecoveryPending || result.TransferredFiles != 0 {
		t.Fatalf("preexisting stage not reported: %d %s", code, b)
	}
	if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 1 {
		t.Fatalf("preexisting contents should remain pending: %d, %v", pending, err)
	}
	jobs, err := st.PendingStorageTransfers()
	if err != nil || len(jobs) != 1 {
		t.Fatalf("recovery lost the journal: %d, %v", len(jobs), err)
	}
	existing := filepath.Join(target, ".ndc-transfer-"+jobs[0].ID, "unrelated.txt")
	for path, want := range map[string]string{old: "source", existing: "unrelated"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("recovery altered existing data: %q, %v", got, err)
		}
	}
}

func TestS1RecoveryDoesNotCreateMissingTarget(t *testing.T) {
	_, st, data, target, _ := s1Fixture(t)
	missing := filepath.Join(target, "not-mounted")
	const id = "0123456789abcdef0123456789abcdef"
	u := transferUnit{Target: missing, Rel: filepath.Join("proxy", "asset.mp4"), Stage: filepath.Join(".ndc-transfer-"+id, "asset"), Files: []transferFile{{}}}
	if err := st.CreateStorageTransfer(id, u); err != nil {
		t.Fatal(err)
	}
	if pending, err := RecoverStorageTransfers(st, data, []string{target}); err != nil || pending != 1 {
		t.Fatalf("unavailable target should remain pending: %d, %v", pending, err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("recovery created the missing target: %v", err)
	}
}

func TestS1TransferNormalizesDataRootBeforeCreatingDestination(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, spelling := range []string{"absolute", "relative"} {
		t.Run(spelling, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			whitelist := filepath.Dir(data)
			configured := data
			if spelling == "relative" {
				configured, err = filepath.Rel(cwd, data)
				if err != nil {
					t.Fatal(err)
				}
			}
			st, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			_, request := s1StorageServer(t, st, configured, whitelist)
			source := filepath.Join(data, "proxy", "sample.mp4")
			s1Write(t, source, "synthetic source")
			for _, target := range []string{data, filepath.Join(data, "never-created", "nested")} {
				body, err := json.Marshal(map[string]string{"category": "proxy", "target_dir": target})
				if err != nil {
					t.Fatal(err)
				}
				if code, result := request("/api/storage/transfer", string(body)); code != 400 {
					t.Fatalf("内部路径返回 %d: %s", code, result)
				}
				entries, err := os.ReadDir(data)
				if err != nil || len(entries) != 1 || entries[0].Name() != "proxy" {
					t.Fatalf("拒绝的目标产生文件系统副作用: %v %v", entries, err)
				}
				if got, err := os.ReadFile(source); err != nil || string(got) != "synthetic source" {
					t.Fatalf("拒绝后源文件发生变化: %q %v", got, err)
				}
				if jobs, err := st.PendingStorageTransfers(); err != nil || len(jobs) != 0 {
					t.Fatalf("拒绝后出现转移记录: %v %v", jobs, err)
				}
			}
			target := filepath.Join(whitelist, "external-"+spelling)
			body, err := json.Marshal(map[string]string{"category": "proxy", "target_dir": target})
			if err != nil {
				t.Fatal(err)
			}
			if code, result := request("/api/storage/transfer", string(body)); code != 200 {
				t.Fatalf("合法外部路径返回 %d: %s", code, result)
			}
			if got, err := os.ReadFile(filepath.Join(target, "proxy", "sample.mp4")); err != nil || string(got) != "synthetic source" {
				t.Fatalf("合法外部路径未得到完整副本: %q %v", got, err)
			}
		})
	}
}

func TestS1TransferRefusesInternalCategoryAndAliasBeforeWrites(t *testing.T) {
	parent := canonicalTransferTempDir(t)
	data := filepath.Join(parent, "proxy")
	source := filepath.Join(data, "proxy", "sample.mp4")
	s1Write(t, source, "synthetic source")
	st, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_, request := s1StorageServer(t, st, data, parent)
	t.Run("generated-category", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"category": "proxy", "target_dir": parent})
		if code, result := request("/api/storage/transfer", string(body)); code != 400 {
			t.Fatalf("内部分类目标返回 %d: %s", code, result)
		}
		entries, err := os.ReadDir(parent)
		if err != nil || len(entries) != 1 || entries[0].Name() != "proxy" {
			t.Fatalf("拒绝后出现暂存内容: %v %v", entries, err)
		}
	})
	t.Run("resolved-alias", func(t *testing.T) {
		alias := filepath.Join(parent, "alias")
		if err := os.Symlink(data, alias); err != nil {
			t.Skipf("当前环境无法建立目录别名: %v", err)
		}
		target := filepath.Join(alias, "never-created")
		body, _ := json.Marshal(map[string]string{"category": "proxy", "target_dir": target})
		if code, result := request("/api/storage/transfer", string(body)); code != 400 {
			t.Fatalf("内部别名目标返回 %d: %s", code, result)
		}
		if _, err := os.Stat(filepath.Join(data, "never-created")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("别名目标产生文件系统副作用: %v", err)
		}
	})
	if got, err := os.ReadFile(source); err != nil || string(got) != "synthetic source" {
		t.Fatalf("拒绝后源文件发生变化: %q %v", got, err)
	}
	if jobs, err := st.PendingStorageTransfers(); err != nil || len(jobs) != 0 {
		t.Fatalf("拒绝后出现转移记录: %v %v", jobs, err)
	}
}

func TestS1RecoveryPreservesRecordedInternalDestination(t *testing.T) {
	_, st, data, _, _ := s1Fixture(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(cwd, data)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("1", 32)
	rel := filepath.Join("proxy", "fixture.mp4")
	unit := transferUnit{
		Target: filepath.Join(data, "existing-internal"), Rel: rel,
		Stage: filepath.Join(".ndc-transfer-"+id, "asset"), StageOwner: true,
		Files: []transferFile{{Size: 9, SHA: fmt.Sprintf("%x", sha256.Sum256([]byte("synthetic")))}},
	}
	source := filepath.Join(data, rel)
	sentinel := filepath.Join(unit.Target, "keep.txt")
	s1Write(t, source, "synthetic")
	s1Write(t, sentinel, "undisturbed")
	if !validTransferUnit(id, unit) {
		t.Fatal("恢复记录应与现有日志格式兼容")
	}
	if err := st.CreateStorageTransfer(id, unit); err != nil {
		t.Fatal(err)
	}
	before, err := st.PendingStorageTransfers()
	if err != nil || len(before) != 1 {
		t.Fatalf("待恢复的合成记录缺失: %v %v", before, err)
	}

	for _, root := range []string{data, relative} {
		if err := validateTransferDestination(root, unit.Target, filepath.Dir(rel)); err == nil {
			t.Fatal("现有内部转移目标应被拒绝")
		}
		if pending, err := RecoverStorageTransfers(st, root, []string{data}); err != nil || pending != 1 {
			t.Fatalf("内部恢复记录应保留: %d %v", pending, err)
		}
	}
	after, err := st.PendingStorageTransfers()
	if err != nil || len(after) != 1 || after[0] != before[0] {
		t.Fatalf("拒绝后恢复记录发生变化: %v %v", after, err)
	}
	for path, wanted := range map[string]string{source: "synthetic", sentinel: "undisturbed"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != wanted {
			t.Fatalf("拒绝后文件发生变化: %q %v", got, err)
		}
	}
	if entries, err := os.ReadDir(unit.Target); err != nil || len(entries) != 1 || entries[0].Name() != "keep.txt" {
		t.Fatalf("拒绝后内部位置发生变化: %v %v", entries, err)
	}
}

func TestS1ManualCleanupReportsActualRemovalAndRetention(t *testing.T) {
	_, st, data, target, request := s1Fixture(t)
	cleanable := filepath.Join(data, "proxy", "7001.mp4")
	unknown := filepath.Join(data, "proxy", "unknown.mp4")
	unconfirmed := filepath.Join(data, "frames", "unconfirmed", "keep.jpg")
	recovering := filepath.Join(data, "proxy", "7002.mp4")
	for _, path := range []string{cleanable, unknown, unconfirmed, recovering} {
		s1Write(t, path, "synthetic")
	}
	if confirmedCleanupSupported {
		if err := os.Chmod(filepath.Dir(unconfirmed), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.CreateStorageTransfer("synthetic-hold", transferUnit{
		Target: target, Rel: filepath.Join("proxy", "7002.mp4"), Stage: filepath.Join(".synthetic-transfer", "asset"),
	}); err != nil {
		t.Fatal(err)
	}
	code, body := request("/api/storage/cleanup", `{"confirm":true}`)
	var stats cleanup.Result
	if code != 200 || json.Unmarshal(body, &stats) != nil {
		t.Fatalf("cleanup response: %d %s", code, body)
	}
	removed := physicalCleanupCount(t, filepath.Dir(cleanable), 1)
	if stats.DeletedFiles != removed || stats.FreedBytes != int64(removed*len("synthetic")) ||
		stats.ProtectedFiles != 3-removed || stats.PendingFiles != 1 {
		t.Fatalf("保留项不能计为释放: %+v", stats)
	}
	assertPhysicalCleanup(t, cleanable)
	for _, path := range []string{unknown, unconfirmed, recovering} {
		if got, err := os.ReadFile(path); err != nil || string(got) != "synthetic" {
			t.Fatalf("保留对象发生变化: %q %v", got, err)
		}
	}
}

func TestArchiveProjectRetainsProtectedAuxiliaryAssets(t *testing.T) {
	_, st, data, _, request := s1Fixture(t)
	project, err := st.CreateProject("synthetic cleanup")
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateProject("synthetic shared export")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(data, "uploads", "source.mp4")
	s1Write(t, source, "source")
	src, err := st.CreateSource(project.ID, source)
	if err != nil {
		t.Fatal(err)
	}
	frame := filepath.Join(data, "frames", strconv.FormatInt(src.ID, 10), "manual-note.txt")
	export := filepath.Join(data, "export", "shared.mp4")
	s1Write(t, frame, "unknown content")
	s1Write(t, export, "shared")
	for _, pid := range []int64{project.ID, other.ID} {
		if _, err := st.CreateExport(pid, "/files/export/shared.mp4", "{}", "done"); err != nil {
			t.Fatal(err)
		}
	}
	code, body := request(fmt.Sprintf("DELETE /api/projects/%d", project.ID), "")
	var result struct {
		Archived bool `json:"archived"`
	}
	if code != 200 || json.Unmarshal(body, &result) != nil || !result.Archived {
		t.Fatalf("archive response=%d %s", code, body)
	}
	for path, want := range map[string]string{frame: "unknown content", export: "shared", source: "source"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("项目保留资产发生变化: %q %v", got, err)
		}
	}
}
