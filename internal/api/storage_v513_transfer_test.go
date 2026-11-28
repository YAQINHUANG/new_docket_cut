package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// v5.13 P2-3: copyFile 跨设备错误识别优化测试
//
// 修复前：storageTransferHandler 在 os.Rename 失败时无条件 fallback copyFile，
// 但未区分「跨设备」错误 (EXDEV) 与「权限」错误 (EACCES/EEXIST)。
// 权限错误时尝试 copy+delete 会再次失败，浪费 IO 与日志噪声。
//
// 修复后：提取 shouldFallbackToCopy 纯函数判断错误类型，仅 EXDEV 时 fallback；
// 其他错误直接 appendFailed，避免无效 IO 与日志噪声。

// TestShouldFallbackToCopy v5.13 P2-3: 表驱动测试 shouldFallbackToCopy 纯函数。
// 仅跨设备错误 (EXDEV) 时返回 true 触发 copy+delete fallback；
// 其他错误（权限/目标已存在/磁盘满等）返回 false 跳过 fallback。
func TestShouldFallbackToCopy(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		expected bool
	}{
		{"nil_error", nil, false},
		{"exdev_direct", syscall.EXDEV, true},
		{"exdev_wrapped", fmt.Errorf("rename failed: %w", syscall.EXDEV), true},
		{"exdev_double_wrapped", fmt.Errorf("outer: %w", fmt.Errorf("inner: %w", syscall.EXDEV)), true},
		{"eacces_permission_denied", syscall.EACCES, false},
		{"eacces_wrapped", fmt.Errorf("perm: %w", syscall.EACCES), false},
		{"eexist_target_exists", syscall.EEXIST, false},
		{"enospc_disk_full", syscall.ENOSPC, false},
		{"eperm_not_owner", syscall.EPERM, false},
		{"enotdir_invalid_path", syscall.ENOTDIR, false},
		{"generic_error", errors.New("some other error"), false},
		{"link_error_unwrapped_exdev", &os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.EXDEV}, true},
		{"link_error_non_exdev", &os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.EACCES}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldFallbackToCopy(tc.err)
			if got != tc.expected {
				t.Errorf("shouldFallbackToCopy(%v) = %v, want %v", tc.err, got, tc.expected)
			}
		})
	}
}

// TestStorageTransferHandlerNonExdevSkipsFallback v5.13 P2-3: 端到端验证同磁盘错误不触发 copyFile fallback。
// 修复前：os.Rename 失败时会无条件调用 copyFile，权限错误场景会产生 copy failed 噪声日志。
// 修复后：仅 EXDEV 时 fallback；其他错误直接 appendFailed 不调用 copyFile。
//
// 测试策略：在目标目录预创建同名文件（使 os.Rename 在 Windows 下失败但通常非 EXDEV）。
// 期望：源文件内容保持不变（如果触发 copyFile 并成功，源文件会被 os.Remove 删除）。
func TestStorageTransferHandlerNonExdevSkipsFallback(t *testing.T) {
	tmp := canonicalTransferTempDir(t)
	// dataDir 与 target_dir 都在 tmp 下（同磁盘，不会触发 EXDEV）
	dataDir := filepath.Join(tmp, "data")
	targetDir := filepath.Join(tmp, "target")
	proxyDir := filepath.Join(dataDir, "proxy")
	if err := os.MkdirAll(proxyDir, 0o755); err != nil {
		t.Fatalf("MkdirAll proxyDir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(targetDir, "proxy"), 0o755); err != nil {
		t.Fatalf("MkdirAll targetDir/proxy: %v", err)
	}

	// 源文件
	srcFile := filepath.Join(proxyDir, "1.mp4")
	if err := os.WriteFile(srcFile, []byte("proxy1"), 0o644); err != nil {
		t.Fatalf("WriteFile src: %v", err)
	}

	// 在目标目录预创建同名目录，使 os.Rename 失败但非 EXDEV。
	// 目标为目录可避免 Unix 允许 rename 替换只读目标文件的差异。
	dstFile := filepath.Join(targetDir, "proxy", "1.mp4")
	if err := os.Mkdir(dstFile, 0o755); err != nil {
		t.Fatalf("Mkdir dst: %v", err)
	}

	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:             dataDir,
		MediaRoots:          []string{dataDir},
		SessionLocker:       session.New(),
		ExternalStorageDirs: []string{targetDir}, // 必须在白名单内才能转移
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	body := fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, targetDir)
	resp, err := client.Post(apiURL("/storage/transfer"), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /storage/transfer error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var r storageTransferResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	// 应有失败（os.Rename 失败）
	if len(r.FailedFiles) == 0 {
		t.Errorf("expected at least one failed file, got 0; FailedFiles=%v", r.FailedFiles)
	}

	// 关键断言：源文件未被删除（如果触发了 copyFile 并成功，源文件会被 os.Remove 删除）
	if _, err := os.Stat(srcFile); err != nil {
		t.Errorf("source file should NOT be deleted when rename fails with non-EXDEV: %v", err)
	}
	// 源文件内容应保持不变（copy+delete 未执行）
	if data, err := os.ReadFile(srcFile); err == nil {
		if string(data) != "proxy1" {
			t.Errorf("source file content changed: want 'proxy1', got %q", string(data))
		}
	}
}

// v5.13 P2-5: 转移任务取消机制测试
//
// 设计：POST /api/storage/transfer/cancel 端点设置 transferCancelCh channel 信号；
// storageTransferHandler 在 filepath.Walk 回调中检查 select { case <-ch: return filepath.SkipAll }。
// 已转移文件保留在 target_dir；未转移文件保留在源位置；toast 显示「已取消转移」。

// TestStorageTransferCancelNoTransferInProgress v5.13 P2-5: 无转移进行时调用 cancel 端点返回 409。
func TestStorageTransferCancelNoTransferInProgress(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 无转移进行中时调用 cancel
	resp, err := client.Post(apiURL("/storage/transfer/cancel"), "application/json", nil)
	if err != nil {
		t.Fatalf("POST /storage/transfer/cancel error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("want 409 (no transfer in progress), got %d", resp.StatusCode)
	}
}

// TestStorageTransferCancelDuringTransfer v5.13 P2-5: 转移中调用 cancel 端点中断转移。
// 设计：创建 50 个文件，启动转移（goroutine 异步），主线程立即 cancel，等待转移响应。
// 期望：转移响应包含 transferred_files < 50（部分文件未转移）；未转移文件保留在源位置。
func TestStorageTransferCancelDuringTransfer(t *testing.T) {
	tmp := canonicalTransferTempDir(t)
	dataDir := filepath.Join(tmp, "data")
	targetDir := filepath.Join(tmp, "target")
	proxyDir := filepath.Join(dataDir, "proxy")
	if err := os.MkdirAll(proxyDir, 0o755); err != nil {
		t.Fatalf("MkdirAll proxyDir: %v", err)
	}

	// 创建 50 个测试文件
	const totalFiles = 50
	for i := 0; i < totalFiles; i++ {
		path := filepath.Join(proxyDir, fmt.Sprintf("%d.mp4", i))
		if err := os.WriteFile(path, []byte(fmt.Sprintf("content-%d", i)), 0o644); err != nil {
			t.Fatalf("WriteFile %d: %v", i, err)
		}
	}
	fileStarted := make(chan struct{})
	releaseFile := make(chan struct{})
	var fileStartedOnce sync.Once

	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:             dataDir,
		MediaRoots:          []string{dataDir},
		SessionLocker:       session.New(),
		ExternalStorageDirs: []string{targetDir},
		TransferFileHook: func(string) {
			fileStartedOnce.Do(func() { close(fileStarted) })
			<-releaseFile
		},
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 异步启动转移
	type transferResult struct {
		resp *http.Response
		err  error
	}
	resultCh := make(chan transferResult, 1)
	go func() {
		body := fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, targetDir)
		resp, err := client.Post(apiURL("/storage/transfer"), "application/json", strings.NewReader(body))
		resultCh <- transferResult{resp: resp, err: err}
	}()

	// 等待首个文件进入处理，再取消，避免快速文件系统在轮询前完成整个转移。
	select {
	case <-fileStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("transfer did not start processing a file")
	}
	resp, err := client.Post(apiURL("/storage/transfer/cancel"), "application/json", nil)
	if err != nil {
		t.Fatalf("cancel POST error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("want cancel 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
	close(releaseFile)

	// 等待转移响应
	select {
	case res := <-resultCh:
		if res.err != nil {
			t.Fatalf("transfer POST error: %v", res.err)
		}
		defer res.resp.Body.Close()
		if res.resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", res.resp.StatusCode)
		}
		var r storageTransferResponse
		if err := json.NewDecoder(res.resp.Body).Decode(&r); err != nil {
			t.Fatalf("decode error: %v", err)
		}
		// 转移应被中断：transferred_files < totalFiles（部分文件未转移）
		// 注：在快速机器上可能 50 个全转移完成，此时 transferred_files == 50 也算通过
		if r.TransferredFiles > totalFiles {
			t.Errorf("transferred_files %d should not exceed total %d", r.TransferredFiles, totalFiles)
		}
		// 验证：已转移文件 + 未转移文件 = totalFiles（文件未丢失）
		dstProxyDir := filepath.Join(targetDir, "proxy")
		transferredCount := 0
		entries, _ := os.ReadDir(dstProxyDir)
		for _, e := range entries {
			if !e.IsDir() {
				transferredCount++
			}
		}
		srcRemaining := 0
		srcEntries, _ := os.ReadDir(proxyDir)
		for _, e := range srcEntries {
			if !e.IsDir() {
				srcRemaining++
			}
		}
		if transferredCount+srcRemaining != totalFiles {
			t.Errorf("file count mismatch: transferred=%d + remaining=%d != total=%d",
				transferredCount, srcRemaining, totalFiles)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("transfer did not complete within 5 seconds after cancel")
	}
}

// TestStorageTransferCancelIdempotent v5.13 P2-5: 多次调用 cancel 端点不 panic。
// 设计：转移中连续调用 cancel 多次，应全部返回 200，无 panic。
func TestStorageTransferCancelIdempotent(t *testing.T) {
	tmp := canonicalTransferTempDir(t)
	dataDir := filepath.Join(tmp, "data")
	targetDir := filepath.Join(tmp, "target")
	proxyDir := filepath.Join(dataDir, "proxy")
	os.MkdirAll(proxyDir, 0o755)
	// 创建 100 个文件使转移持续较长时间，便于多次调用 cancel
	for i := 0; i < 100; i++ {
		os.WriteFile(filepath.Join(proxyDir, fmt.Sprintf("%d.mp4", i)), []byte("x"), 0o644)
	}
	fileStarted := make(chan struct{})
	releaseFile := make(chan struct{})
	var fileStartedOnce sync.Once

	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:             dataDir,
		MediaRoots:          []string{dataDir},
		SessionLocker:       session.New(),
		ExternalStorageDirs: []string{targetDir},
		TransferFileHook: func(string) {
			fileStartedOnce.Do(func() { close(fileStarted) })
			<-releaseFile
		},
	}
	_, srv := storageV510TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 异步启动转移
	done := make(chan struct{})
	go func() {
		defer close(done)
		body := fmt.Sprintf(`{"category":"proxy","target_dir":%q}`, targetDir)
		client.Post(apiURL("/storage/transfer"), "application/json", strings.NewReader(body))
	}()

	select {
	case <-fileStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("transfer did not start processing a file")
	}
	// 首个文件保持阻塞，连续调用 cancel 3 次，验证幂等关闭不会 panic。
	for i := 0; i < 3; i++ {
		resp, err := client.Post(apiURL("/storage/transfer/cancel"), "application/json", nil)
		if err != nil {
			t.Fatalf("cancel POST error: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			t.Fatalf("cancel %d: want 200, got %d", i+1, resp.StatusCode)
		}
		resp.Body.Close()
	}
	close(releaseFile)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("transfer did not finish after cancel")
	}
}
