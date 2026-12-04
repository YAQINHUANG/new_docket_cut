package api

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const stagingLockFileName = ".staging.lock"

const stagingProcessLockWaitTimeout = 30 * time.Second
const stagingBusyMessage = "数据目录繁忙，请稍后重试"
const stagingBusyCode = "staging_busy"

var errStagingBusy = errors.New("staging lock wait expired")

// acquireStagingProcessLock 使用操作系统文件锁串行化跨进程 staging 临界区。
// 锁文件故障退出后由操作系统释放；等待锁有界且仍响应调用方取消，不猜测 stale lock。
func acquireStagingProcessLock(ctx context.Context, dataDir string) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	lockCtx, cancel := context.WithTimeout(ctx, stagingProcessLockWaitTimeout)
	defer cancel()
	release, err := waitStagingProcessLock(lockCtx, dataDir)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return nil, errStagingBusy
	}
	return release, err
}

// Accepted background tasks can wait for their turn using the job's cancellation context.
func waitStagingProcessLock(ctx context.Context, dataDir string) (func(), error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("staging data directory is empty")
	}
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve staging lock directory: %w", err)
	}
	if err := os.MkdirAll(absDataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create staging lock directory: %w", err)
	}
	lockDir, err := filepath.EvalSymlinks(absDataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve staging lock directory symlink: %w", err)
	}
	root, err := os.OpenRoot(lockDir)
	if err != nil {
		return nil, fmt.Errorf("open staging lock directory: %w", err)
	}
	defer root.Close()
	file, err := openStagingLock(root, os.O_CREATE|os.O_RDWR)
	if err != nil {
		return nil, fmt.Errorf("open staging lock: %w", err)
	}
	if err := lockStagingFile(ctx, file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("acquire staging lock: %w", err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = unlockStagingFile(file)
			_ = file.Close()
		})
	}, nil
}

func openStagingLock(root *os.Root, flags int) (*os.File, error) {
	before, err := root.Lstat(stagingLockFileName)
	if err != nil && (!errors.Is(err, os.ErrNotExist) || flags&os.O_CREATE == 0) {
		return nil, err
	}
	if before != nil && !before.Mode().IsRegular() {
		return nil, errCleanupIdentity
	}
	file, err := root.OpenFile(stagingLockFileName, flags, 0o600)
	if err != nil {
		return nil, err
	}
	opened, openErr := file.Stat()
	current, statErr := root.Lstat(stagingLockFileName)
	if openErr != nil || statErr != nil || !current.Mode().IsRegular() ||
		!os.SameFile(opened, current) || before != nil && !os.SameFile(before, opened) {
		file.Close()
		return nil, errCleanupIdentity
	}
	return file, nil
}
