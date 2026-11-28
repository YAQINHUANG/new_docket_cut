package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"videoeditor/internal/store"
)

func TestExecuteSourceCleanupManifestResolvesRelativeDataDirPaths(t *testing.T) {
	dataDir, err := os.MkdirTemp(".", "audit006-cleanup-relative-")
	if err != nil {
		t.Fatalf("create relative data directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dataDir) })
	path := filepath.Join(dataDir, "proxy", "relative.mp4")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create artifact parent: %v", err)
	}
	if err := os.WriteFile(path, []byte("artifact"), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	manifest, err := st.CreateSourceCleanupManifest(6, []store.SourceCleanupPath{{Path: path}})
	if err != nil {
		t.Fatalf("create manifest: %v", err)
	}

	result := executeSourceCleanupManifest(st, *manifest, dataDir, nil, nil)
	if result.Pending || result.Status != "completed" {
		t.Fatalf("relative DataDir cleanup result=%+v", result)
	}
	assertPhysicalCleanup(t, path)
}

func TestExecuteSourceCleanupManifestProtectsRelativePathOutsideRoots(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	outsideDir, err := os.MkdirTemp(".", "audit006-cleanup-relative-outside-")
	if err != nil {
		t.Fatalf("create relative outside directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outsideDir) })
	path := filepath.Join(outsideDir, "outside.mp4")
	if err := os.WriteFile(path, []byte("user media"), 0o644); err != nil {
		t.Fatalf("write outside artifact: %v", err)
	}
	decoy := filepath.Join(dataDir, path)
	if err := os.MkdirAll(filepath.Dir(decoy), 0o755); err != nil {
		t.Fatalf("create decoy parent: %v", err)
	}
	if err := os.WriteFile(decoy, []byte("decoy"), 0o644); err != nil {
		t.Fatalf("write decoy: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	manifest, err := st.CreateSourceCleanupManifest(7, []store.SourceCleanupPath{{Path: path}})
	if err != nil {
		t.Fatalf("create manifest: %v", err)
	}

	result := executeSourceCleanupManifest(st, *manifest, dataDir, nil, nil)
	if result.Pending || !result.Protected || result.Status != "completed" {
		t.Fatalf("relative outside path should be protected: %+v", result)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("relative outside path should remain: %v", err)
	}
	if _, err := os.Stat(decoy); err != nil {
		t.Fatalf("decoy under DataDir should remain: %v", err)
	}
}

func TestExecuteSourceCleanupManifestKeepsSharedPathAndRetries(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	project, err := st.CreateProject("cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	sharedPath := filepath.Join(dataDir, "shared.mp4")
	if err := os.WriteFile(sharedPath, []byte("shared"), 0o644); err != nil {
		t.Fatalf("write shared file: %v", err)
	}
	first, err := st.CreateSource(project.ID, sharedPath)
	if err != nil {
		t.Fatalf("create first source: %v", err)
	}
	second, err := st.CreateSource(project.ID, sharedPath)
	if err != nil {
		t.Fatalf("create second source: %v", err)
	}
	if err := st.DeleteSource(first.ID); err != nil {
		t.Fatalf("delete first source: %v", err)
	}
	manifest, err := st.CreateSourceCleanupManifest(first.ID, []store.SourceCleanupPath{{Path: sharedPath}})
	if err != nil {
		t.Fatalf("create manifest: %v", err)
	}

	result := executeSourceCleanupManifest(st, *manifest, dataDir, nil, nil)
	if physicalCleanupCount(t, dataDir, 1) == 0 {
		if !result.Protected || result.Pending {
			t.Fatalf("当前平台应保留文件: %+v", result)
		}
		assertPhysicalCleanup(t, sharedPath)
		return
	}
	if !result.Pending || result.Status != "failed" || result.Reason != "shared_reference" {
		t.Fatalf("shared path should remain retryable: %+v", result)
	}
	if _, err := os.Stat(sharedPath); err != nil {
		t.Fatalf("shared path should remain: %v", err)
	}

	if err := st.DeleteSource(second.ID); err != nil {
		t.Fatalf("delete second source: %v", err)
	}
	pending, err := st.ListPendingSourceCleanup()
	if err != nil || len(pending) != 1 {
		t.Fatalf("manifest should remain pending: count=%d err=%v", len(pending), err)
	}
	result = executeSourceCleanupManifest(st, pending[0], dataDir, nil, nil)
	if result.Pending || result.Status != "completed" {
		t.Fatalf("retry should complete: %+v", result)
	}
	assertPhysicalCleanup(t, sharedPath)
	if pending, err := st.ListPendingSourceCleanup(); err != nil || len(pending) != 0 {
		t.Fatalf("completed manifest should leave no pending row: count=%d err=%v", len(pending), err)
	}
}

func TestExecuteSourceCleanupManifestRejectsOutsideAndSymlink(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	outsideDir := t.TempDir()
	outsidePath := filepath.Join(outsideDir, "outside.mp4")
	if err := os.WriteFile(outsidePath, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	manifest, err := st.CreateSourceCleanupManifest(1, []store.SourceCleanupPath{{Path: outsidePath}})
	if err != nil {
		t.Fatalf("create manifest: %v", err)
	}
	result := executeSourceCleanupManifest(st, *manifest, dataDir, nil, nil)
	if result.Pending || !result.Protected || result.Status != "completed" || result.Reason != "path_outside_allowlist" {
		t.Fatalf("outside path should be protected and terminal: %+v", result)
	}
	if _, err := os.Stat(outsidePath); err != nil {
		t.Fatalf("outside path should remain: %v", err)
	}

	target := filepath.Join(dataDir, "target.mp4")
	link := filepath.Join(dataDir, "link.mp4")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink test requires symlink privilege: %v", err)
	}
	manifest, err = st.CreateSourceCleanupManifest(2, []store.SourceCleanupPath{{Path: link}})
	if err != nil {
		t.Fatalf("create symlink manifest: %v", err)
	}
	result = executeSourceCleanupManifest(st, *manifest, dataDir, nil, nil)
	if result.Pending || !result.Protected || result.Status != "completed" || result.Reason != "symlink" {
		t.Fatalf("symlink should be protected and terminal: %+v", result)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("symlink should remain: %v", err)
	}
}

func TestExecuteSourceCleanupManifestKeepsRemoveFailureRetryable(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	blockedDir := filepath.Join(dataDir, "blocked")
	if err := os.MkdirAll(blockedDir, 0o755); err != nil {
		t.Fatalf("create blocked directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(blockedDir, "child"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("write child: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	manifest, err := st.CreateSourceCleanupManifest(3, []store.SourceCleanupPath{{Path: blockedDir, IsDir: false}})
	if err != nil {
		t.Fatalf("create manifest: %v", err)
	}
	result := executeSourceCleanupManifest(st, *manifest, dataDir, nil, nil)
	if physicalCleanupCount(t, dataDir, 1) == 1 && (!result.Pending || result.Reason != "remove_failed") {
		t.Fatalf("remove failure should remain retryable: %+v", result)
	}
	if _, err := os.Stat(blockedDir); err != nil {
		t.Fatalf("failed cleanup target should remain: %v", err)
	}
}

func TestRecoverSourceCleanupHandlesRunningManifest(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	st, err := store.Open(filepath.Join(t.TempDir(), "cleanup.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, test := range []struct {
		name    string
		binding string
	}{
		{"bound", "same"},
		{"legacy", ""},
		{"different-object", "different"},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := filepath.Join(dataDir, test.name+".mp4")
			s1Write(t, target, "synthetic source")
			paths := []store.SourceCleanupPath{{Path: target}}
			manifest, err := st.CreateSourceCleanupManifest(4, paths)
			if err != nil {
				t.Fatal(err)
			}
			switch test.binding {
			case "":
				err = st.MarkSourceCleanupRunning(manifest.ID)
			case "same":
				err = st.BindSourceCleanupPaths(manifest.ID, bindSourceCleanupPaths(paths, dataDir, nil))
			case "different":
				other := filepath.Join(dataDir, "confirmation-substitute.mp4")
				s1Write(t, other, "another synthetic source")
				pinned := bindSourceCleanupPaths([]store.SourceCleanupPath{{Path: other}}, dataDir, nil)
				paths[0].Identity = pinned[0].Identity
				err = st.BindSourceCleanupPaths(manifest.ID, paths)
			}
			if err != nil {
				t.Fatal(err)
			}
			count, err := RecoverSourceCleanup(st, dataDir, nil)
			if err != nil || count != 1 {
				t.Fatalf("recover count=%d err=%v", count, err)
			}
			if test.binding == "same" {
				assertPhysicalCleanup(t, target)
			} else if got, err := os.ReadFile(target); err != nil || string(got) != "synthetic source" {
				t.Fatalf("保留对象发生变化: %q %v", got, err)
			}
			if pending, err := st.ListPendingSourceCleanup(); err != nil || len(pending) != 0 {
				t.Fatalf("recovery should leave no blind retries: count=%d err=%v", len(pending), err)
			}
		})
	}
}

func TestSourceCleanupFileIODoesNotHoldStoreMutex(t *testing.T) {
	dataDir := canonicalTransferTempDir(t)
	if physicalCleanupCount(t, dataDir, 1) == 0 {
		t.Skip("当前卷保留未能安全删除的对象")
	}
	path := filepath.Join(dataDir, "blocked.mp4")
	if err := os.WriteFile(path, []byte("blocked"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	project, err := st.CreateProject("cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	manifest, err := st.CreateSourceCleanupManifest(5, []store.SourceCleanupPath{{Path: path}})
	if err != nil {
		t.Fatalf("create manifest: %v", err)
	}
	hookStarted := make(chan struct{})
	resume := make(chan struct{})
	cleanupDone := make(chan sourceCleanupResult, 1)
	go func() {
		cleanupDone <- executeSourceCleanupManifestWithHook(st, *manifest, dataDir, nil, nil, func(string) {
			close(hookStarted)
			<-resume
		})
	}()
	select {
	case <-hookStarted:
	case <-time.After(time.Second):
		t.Fatal("cleanup remove hook did not start")
	}
	createDone := make(chan error, 1)
	go func() {
		_, err := st.CreateSource(project.ID, filepath.Join(dataDir, "other.mp4"))
		createDone <- err
	}()
	select {
	case err := <-createDone:
		if err != nil {
			t.Fatalf("unrelated source create: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("unrelated Store write blocked by cleanup file I/O")
	}
	close(resume)
	select {
	case result := <-cleanupDone:
		if result.Pending || result.Status != "completed" {
			t.Fatalf("cleanup result=%+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("cleanup did not finish")
	}
}

func TestDeleteProjectProtectsUserMediaOutsideManagedRoots(t *testing.T) {
	srv, st, _ := testServerWithDataDir(t, nil)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	loginResp, err := client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if loginResp.StatusCode != http.StatusOK {
		loginResp.Body.Close()
		t.Fatalf("login status=%d", loginResp.StatusCode)
	}
	loginResp.Body.Close()

	project, err := st.CreateProject("protected media")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	mediaDir := t.TempDir()
	mediaPath := filepath.Join(mediaDir, "user.mp4")
	if err := os.WriteFile(mediaPath, []byte("user media"), 0o644); err != nil {
		t.Fatalf("write user media: %v", err)
	}
	if _, err := st.CreateSource(project.ID, mediaPath); err != nil {
		t.Fatalf("create source: %v", err)
	}

	req, err := http.NewRequest(http.MethodDelete, srv.URL+"/api/projects/"+fmt.Sprint(project.ID), nil)
	if err != nil {
		t.Fatalf("create delete request: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("delete project: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete project status=%d", resp.StatusCode)
	}
	var body struct {
		CleanupStatus    string `json:"cleanup_status"`
		CleanupPending   bool   `json:"cleanup_pending"`
		CleanupProtected bool   `json:"cleanup_protected"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode delete response: %v", err)
	}
	if body.CleanupStatus != "protected" || body.CleanupPending || !body.CleanupProtected {
		t.Fatalf("user media cleanup response=%+v", body)
	}
	if _, err := os.Stat(mediaPath); err != nil {
		t.Fatalf("user media should remain: %v", err)
	}
	if pending, err := st.ListPendingSourceCleanup(); err != nil || len(pending) != 0 {
		t.Fatalf("protected media should not leave retryable manifest: count=%d err=%v", len(pending), err)
	}
}

func TestRemoveConfirmedCleanupRejectsDifferentObject(t *testing.T) {
	dir := canonicalTransferTempDir(t)
	target := filepath.Join(dir, "asset.mp4")
	substitute := filepath.Join(dir, "substitute.mp4")
	s1Write(t, target, "authorized path")
	s1Write(t, substitute, "different identity")
	root, err := openCleanupParent(target)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	expected, err := root.Lstat(filepath.Base(substitute))
	if err != nil {
		t.Fatal(err)
	}
	if err := removeConfirmedCleanupEntry(root, filepath.Base(target), expected); err == nil {
		t.Fatal("身份不符时拒绝物理清理")
	}
	for path, want := range map[string]string{target: "authorized path", substitute: "different identity"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("未获授权的对象发生变化: %q %v", got, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("拒绝产生文件系统副作用: %v %v", entries, err)
	}
}
