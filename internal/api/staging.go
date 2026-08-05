package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultStagingCleanupAge 是服务重启时清理内部临时 staging 的最短存活时间。
// 只处理服务自己创建的 .import-* 和 export-staging/<export-id>-* 目录，绝不扫描用户素材目录。
const DefaultStagingCleanupAge = 24 * time.Hour

// StagingCleanupResult 描述一次启动期 staging 扫描结果。
type StagingCleanupResult struct {
	Removed int
	Failed  int
}

// CleanupStaleStaging 清理服务异常退出后遗留的内部 staging 目录。
// 用户源文件、导出成品和 export-staging 根目录均不在清理范围内。
func CleanupStaleStaging(dataDir string, maxAge time.Duration) (StagingCleanupResult, error) {
	release, err := acquireStagingProcessLock(context.Background(), dataDir)
	if err != nil {
		return StagingCleanupResult{}, err
	}
	defer release()
	return cleanupStaleStagingAt(dataDir, maxAge, time.Now())
}

func cleanupStaleStagingAt(dataDir string, maxAge time.Duration, now time.Time) (StagingCleanupResult, error) {
	var result StagingCleanupResult
	if strings.TrimSpace(dataDir) == "" {
		return result, errors.New("staging data directory is empty")
	}
	if maxAge <= 0 {
		maxAge = DefaultStagingCleanupAge
	}
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return result, fmt.Errorf("resolve staging data directory: %w", err)
	}
	absDataDir, err = filepath.EvalSymlinks(absDataDir)
	if err != nil {
		return result, fmt.Errorf("resolve staging data directory symlink: %w", err)
	}
	dataInfo, err := os.Stat(absDataDir)
	if err != nil {
		return result, fmt.Errorf("stat staging data directory: %w", err)
	}
	if !dataInfo.IsDir() {
		return result, fmt.Errorf("staging data directory is not a directory: %s", filepath.Base(absDataDir))
	}

	entries, err := os.ReadDir(absDataDir)
	if err != nil {
		return result, fmt.Errorf("read staging data directory: %w", err)
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".import-") {
			continue
		}
		removed, failed := cleanupStagingEntry(absDataDir, entry.Name(), "import", maxAge, now)
		if removed {
			result.Removed++
		}
		if failed {
			result.Failed++
		}
	}

	exportRoot := filepath.Join(absDataDir, "export-staging")
	exportInfo, err := os.Lstat(exportRoot)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return result, fmt.Errorf("stat export staging root: %w", err)
	}
	if exportInfo.Mode()&os.ModeSymlink != 0 {
		log.Printf("staging_cleanup_skip kind=export reason=symlink")
		return result, nil
	}
	if !exportInfo.IsDir() {
		return result, errors.New("export staging root is not a directory")
	}
	exportEntries, err := os.ReadDir(exportRoot)
	if err != nil {
		return result, fmt.Errorf("read export staging root: %w", err)
	}
	for _, entry := range exportEntries {
		if !isExportStagingName(entry.Name()) {
			continue
		}
		removed, failed := cleanupStagingEntry(exportRoot, entry.Name(), "export", maxAge, now)
		if removed {
			result.Removed++
		}
		if failed {
			result.Failed++
		}
	}
	return result, nil
}

func cleanupStagingEntry(parentDir, name, kind string, maxAge time.Duration, now time.Time) (removed, failed bool) {
	path := filepath.Join(parentDir, name)
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, false
		}
		log.Printf("staging_cleanup_stat_failed kind=%s name=%s err=%v", kind, name, err)
		return false, true
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || now.Sub(info.ModTime()) <= maxAge {
		return false, false
	}
	if err := removeStagingDir(kind, path); err != nil {
		return false, true
	}
	return true, false
}

func isExportStagingName(name string) bool {
	separator := strings.IndexByte(name, '-')
	if separator <= 0 || separator == len(name)-1 {
		return false
	}
	for _, digit := range name[:separator] {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	_, err := strconv.ParseInt(name[:separator], 10, 64)
	return err == nil
}

func removeStagingDir(kind, path string) error {
	if err := os.RemoveAll(path); err != nil {
		log.Printf("staging_cleanup_failed kind=%s name=%s err=%v", kind, filepath.Base(path), err)
		return err
	}
	return nil
}

// removeStagingDirWithProcessLock 在任务结束时重新获取跨进程锁，
// 防止启动扫描与长生命周期任务的清理动作交叉删除同一临时目录。
func removeStagingDirWithProcessLock(dataDir, kind, path string) error {
	release, err := acquireStagingProcessLock(context.Background(), dataDir)
	if err != nil {
		log.Printf("staging_cleanup_lock_failed kind=%s name=%s err=%v", kind, filepath.Base(path), err)
		return err
	}
	defer release()
	return removeStagingDir(kind, path)
}
