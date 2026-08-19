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

	"videoeditor/internal/store"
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
	importTasksRoot := filepath.Join(absDataDir, "import-tasks")
	if removed, failed := cleanupImportTaskStaging(importTasksRoot, maxAge, now); removed > 0 || failed > 0 {
		result.Removed += removed
		result.Failed += failed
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

func cleanupImportTaskStaging(root string, maxAge time.Duration, now time.Time) (removed, failed int) {
	rootInfo, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return 0, 0
	}
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return 0, 0
	}
	sourceEntries, err := os.ReadDir(root)
	if err != nil {
		log.Printf("staging_cleanup_read_failed kind=import-task root=%s err=%v", filepath.Base(root), err)
		return 0, 1
	}
	for _, sourceEntry := range sourceEntries {
		if !sourceEntry.IsDir() || sourceEntry.Type()&os.ModeSymlink != 0 {
			continue
		}
		sourceRoot := filepath.Join(root, sourceEntry.Name())
		taskEntries, readErr := os.ReadDir(sourceRoot)
		if readErr != nil {
			log.Printf("staging_cleanup_read_failed kind=import-task source=%s err=%v", sourceEntry.Name(), readErr)
			failed++
			continue
		}
		for _, taskEntry := range taskEntries {
			if !taskEntry.IsDir() || taskEntry.Type()&os.ModeSymlink != 0 {
				continue
			}
			removedOne, failedOne := cleanupStagingEntry(sourceRoot, taskEntry.Name(), "import-task", maxAge, now)
			if removedOne {
				removed++
			}
			if failedOne {
				failed++
			}
		}
	}
	return removed, failed
}

// CleanupStaleImportArtifacts 清理导入任务在“发布到受管目录”和最终 CAS 之间
// 崩溃留下的孤儿产物。它必须在 Store 打开后调用，只有确认没有 Source 引用时才删除。
func CleanupStaleImportArtifacts(dataDir string, st *store.Store, maxAge time.Duration) (StagingCleanupResult, error) {
	release, err := acquireStagingProcessLock(context.Background(), dataDir)
	if err != nil {
		return StagingCleanupResult{}, err
	}
	defer release()
	return cleanupStaleImportArtifactsAt(dataDir, st, maxAge, time.Now())
}

func cleanupStaleImportArtifactsAt(dataDir string, st *store.Store, maxAge time.Duration, now time.Time) (StagingCleanupResult, error) {
	var result StagingCleanupResult
	if strings.TrimSpace(dataDir) == "" {
		return result, errors.New("import artifact data directory is empty")
	}
	if st == nil {
		return result, errors.New("import artifact store is nil")
	}
	if maxAge <= 0 {
		maxAge = DefaultStagingCleanupAge
	}
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return result, fmt.Errorf("resolve import artifact data directory: %w", err)
	}
	absDataDir, err = filepath.EvalSymlinks(absDataDir)
	if err != nil {
		return result, fmt.Errorf("resolve import artifact data directory symlink: %w", err)
	}
	if info, statErr := os.Stat(absDataDir); statErr != nil {
		return result, fmt.Errorf("stat import artifact data directory: %w", statErr)
	} else if !info.IsDir() {
		return result, fmt.Errorf("import artifact data directory is not a directory: %s", filepath.Base(absDataDir))
	}

	type artifactSpec struct {
		category string
		ext      string
		isDir    bool
	}
	for _, spec := range []artifactSpec{
		{category: "proxy", ext: ".mp4"},
		{category: "strip", isDir: true},
		{category: "waveform", ext: ".json"},
	} {
		root := filepath.Join(absDataDir, spec.category)
		entries, readErr := os.ReadDir(root)
		if os.IsNotExist(readErr) {
			continue
		}
		if readErr != nil {
			log.Printf("staging_cleanup_read_failed kind=import-artifact root=%s err=%v", spec.category, readErr)
			result.Failed++
			continue
		}
		for _, entry := range entries {
			if !isManagedImportArtifactName(entry.Name(), spec.ext, spec.isDir) {
				continue
			}
			path := filepath.Join(root, entry.Name())
			info, statErr := os.Lstat(path)
			if statErr != nil {
				if !os.IsNotExist(statErr) {
					log.Printf("staging_cleanup_stat_failed kind=import-artifact name=%s err=%v", entry.Name(), statErr)
					result.Failed++
				}
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 || info.IsDir() != spec.isDir || now.Sub(info.ModTime()) <= maxAge {
				continue
			}
			// 发布路径可能沿用配置中的相对 DataDir，而启动扫描使用规范化绝对路径；
			// 两种表示都必须查询，避免把仍被 Source 引用的产物误删。
			refs := 0
			configuredPath := filepath.Join(dataDir, spec.category, entry.Name())
			candidates := []string{path}
			if configuredPath != path {
				candidates = append(candidates, configuredPath)
			}
			referenceFailed := false
			for _, candidate := range candidates {
				candidateRefs, countErr := st.CountSourcesByPath(candidate)
				if countErr != nil {
					log.Printf("staging_cleanup_reference_failed kind=import-artifact name=%s err=%v", entry.Name(), countErr)
					referenceFailed = true
					break
				}
				if candidateRefs > 0 {
					refs = candidateRefs
					break
				}
			}
			if referenceFailed {
				result.Failed++
				continue
			}
			if refs > 0 {
				continue
			}
			var removeErr error
			if spec.isDir {
				removeErr = os.RemoveAll(path)
			} else {
				removeErr = os.Remove(path)
			}
			if removeErr != nil && !os.IsNotExist(removeErr) {
				log.Printf("staging_cleanup_failed kind=import-artifact name=%s err=%v", entry.Name(), removeErr)
				result.Failed++
				continue
			}
			result.Removed++
		}
	}
	return result, nil
}

func isManagedImportArtifactName(name, ext string, isDir bool) bool {
	stem := name
	if !isDir {
		if !strings.HasSuffix(stem, ext) {
			return false
		}
		stem = strings.TrimSuffix(stem, ext)
	}
	prefix, _, ok := strings.Cut(stem, "-import-")
	if !ok || prefix == "" {
		return false
	}
	_, err := strconv.ParseInt(prefix, 10, 64)
	return err == nil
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
