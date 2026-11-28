package api

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"videoeditor/internal/store"
)

type sourceCleanupResult struct {
	Status    string
	Pending   bool
	Protected bool
	Reason    string
}

func sourceCleanupStatus(pending, protected bool) string {
	if pending {
		return "pending"
	}
	if protected {
		return "protected"
	}
	return "completed"
}

func sourceCleanupPaths(src store.Source) []store.SourceCleanupPath {
	return []store.SourceCleanupPath{
		{Path: src.Path},
		{Path: src.ProxyPath},
		{Path: src.Proxy480},
		{Path: src.StripDir, IsDir: true},
		{Path: src.WaveformPath},
	}
}

// executeSourceCleanupManifest 在 Store.mu 之外执行物理 cleanup。
// existingLease 非 nil 时由调用方持有覆盖 manifest 的写 lease，执行器只负责状态更新和文件操作。
func executeSourceCleanupManifest(st *store.Store, manifest store.SourceCleanupManifest, dataDir string, externalDirs []string, existingLease *store.SourcePathLease) sourceCleanupResult {
	return executeSourceCleanupManifestWithHook(st, manifest, dataDir, externalDirs, existingLease, nil)
}

func executeSourceCleanupManifestWithHook(st *store.Store, manifest store.SourceCleanupManifest, dataDir string, externalDirs []string, existingLease *store.SourcePathLease, removeHook func(string)) sourceCleanupResult {
	var lease *store.SourcePathLease
	if existingLease == nil {
		lease = st.AcquireSourcePathWrite(manifest.Paths)
		defer lease.Release()
	}
	if err := st.MarkSourceCleanupRunning(manifest.ID); err != nil {
		log.Printf("source cleanup manifest %d mark running failed: %v", manifest.ID, err)
		return sourceCleanupResult{Status: "failed", Pending: true, Reason: "manifest_status_update"}
	}

	result := cleanupSourcePaths(st, manifest.Paths, dataDir, externalDirs, removeHook)
	if err := st.UpdateSourceCleanupStatus(manifest.ID, result.Status, result.Reason); err != nil {
		log.Printf("source cleanup manifest %d mark %s failed: %v", manifest.ID, result.Status, err)
		return sourceCleanupResult{Status: "failed", Pending: true, Reason: "manifest_status_update"}
	}
	return result
}

// RecoverSourceCleanup 恢复启动前遗留的 pending、failed 和 running cleanup manifest。
// 单条清理失败只记录日志并保留 manifest，不阻断服务启动。
func RecoverSourceCleanup(st *store.Store, dataDir string, externalDirs []string) (int, error) {
	manifests, err := st.ListPendingSourceCleanup()
	if err != nil {
		return 0, err
	}
	for _, manifest := range manifests {
		result := executeSourceCleanupManifest(st, manifest, dataDir, externalDirs, nil)
		if result.Pending {
			log.Printf("source cleanup manifest %d remains retryable: reason=%s", manifest.ID, result.Reason)
		}
	}
	return len(manifests), nil
}

// cleanupSourceFiles 保留旧的测试/内部调用契约；生产删除入口使用 manifest 执行器。
func cleanupSourceFiles(st *store.Store, src *store.Source, dataDir string, externalDirs []string) {
	if src == nil {
		return
	}
	_ = cleanupSourcePaths(st, sourceCleanupPaths(*src), dataDir, externalDirs, nil)
}

func cleanupSourcePaths(st *store.Store, paths []store.SourceCleanupPath, dataDir string, externalDirs []string, removeHook func(string)) sourceCleanupResult {
	result := sourceCleanupResult{Status: "completed"}
	for _, target := range paths {
		if strings.TrimSpace(target.Path) == "" {
			continue
		}
		fullAbs, err := cleanupPathAbsolute(target.Path, dataDir, externalDirs)
		if err != nil {
			log.Printf("source cleanup resolve path failed: %v", err)
			markCleanupPending(&result, "path_resolve")
			continue
		}
		if !pathInAllowedDirs(fullAbs, dataDir, externalDirs) {
			log.Printf("source cleanup skipped path outside allowlist: %q", fullAbs)
			markCleanupProtected(&result, "path_outside_allowlist")
			continue
		}

		info, lstatErr := os.Lstat(fullAbs)
		if lstatErr != nil && !errors.Is(lstatErr, os.ErrNotExist) {
			log.Printf("source cleanup lstat failed: %v", lstatErr)
			markCleanupPending(&result, "lstat_failed")
			continue
		}
		if lstatErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				log.Printf("source cleanup skipped symlink")
				markCleanupProtected(&result, "symlink")
				continue
			}
			resolved, resolveErr := filepath.EvalSymlinks(fullAbs)
			if resolveErr != nil {
				log.Printf("source cleanup resolve symlink failed: %v", resolveErr)
				markCleanupProtected(&result, "symlink_resolve")
				continue
			}
			if !pathInAllowedDirs(resolved, dataDir, externalDirs) {
				log.Printf("source cleanup skipped resolved path outside allowlist")
				markCleanupProtected(&result, "resolved_path_outside_allowlist")
				continue
			}
		}

		count, countErr := countSourcePathReferences(st, target.Path, fullAbs)
		if countErr != nil {
			log.Printf("source cleanup reference query failed: %v", countErr)
			markCleanupPending(&result, "reference_query")
			continue
		}
		if count > 0 {
			log.Printf("source cleanup kept shared path referenced by %d sources", count)
			markCleanupPending(&result, "shared_reference")
			continue
		}
		protected, err := pendingTransferProtectsPath(st, dataDir, fullAbs)
		if err != nil || protected {
			markCleanupPending(&result, "transfer_recovery")
			continue
		}

		if removeHook != nil {
			removeHook(fullAbs)
		}
		var removeErr error
		if target.IsDir {
			removeErr = os.RemoveAll(fullAbs)
		} else {
			removeErr = os.Remove(fullAbs)
		}
		if removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			log.Printf("source cleanup remove failed: %v", removeErr)
			markCleanupPending(&result, "remove_failed")
		}
	}
	return result
}

// 未完成的转移需要保留源、目标和暂存内容，即使 Source 已指向另一处。
func pendingTransferProtectsPath(st *store.Store, dataDir, path string) (bool, error) {
	jobs, err := st.PendingStorageTransfers()
	if err != nil {
		return false, err
	}
	for _, job := range jobs {
		var unit transferUnit
		if err := json.Unmarshal([]byte(job.Payload), &unit); err != nil {
			return false, err
		}
		if unit.Rel == "." || !filepath.IsLocal(unit.Rel) || !filepath.IsLocal(unit.Stage) || !filepath.IsAbs(unit.Target) {
			return false, errors.New("invalid pending transfer path")
		}
		if store.SourcePathsOverlap(path, filepath.Join(dataDir, unit.Rel)) ||
			store.SourcePathsOverlap(path, filepath.Join(unit.Target, unit.Rel)) ||
			store.SourcePathsOverlap(path, filepath.Join(unit.Target, unit.Stage)) {
			return true, nil
		}
	}
	return false, nil
}

func markCleanupPending(result *sourceCleanupResult, reason string) {
	result.Status = "failed"
	result.Pending = true
	if result.Reason == "" {
		result.Reason = reason
	}
}

func markCleanupProtected(result *sourceCleanupResult, reason string) {
	result.Protected = true
	if result.Reason == "" {
		result.Reason = reason
	}
}

func cleanupPathAbsolute(path, dataDir string, externalDirs []string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Abs(path)
	}

	directAbs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	// DataDir 为相对路径时，数据库中由 filepath.Join(DataDir, ...) 生成的路径
	// 已经包含 DataDir 前缀，不能再次拼接；外部存储目录同理。
	for _, root := range append([]string{dataDir}, externalDirs...) {
		if strings.TrimSpace(root) == "" {
			continue
		}
		rootAbs, rootErr := filepath.Abs(root)
		if rootErr != nil {
			continue
		}
		if pathLexicallyWithinDir(directAbs, rootAbs) {
			return directAbs, nil
		}
	}
	// 不把不带受控根前缀的相对路径猜测性地重定位到 DataDir，避免把用户媒体
	// 映射成另一个受控文件；后续 allowlist 校验会将该路径标记为 protected。
	return directAbs, nil
}

func pathLexicallyWithinDir(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func countSourcePathReferences(st *store.Store, rawPath, absolutePath string) (int, error) {
	candidates := []string{rawPath}
	if absolutePath != rawPath {
		candidates = append(candidates, absolutePath)
	}
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		count, err := st.CountSourcesByPath(candidate)
		if err != nil {
			return 0, err
		}
		if count > 0 {
			return count, nil
		}
	}
	return 0, nil
}
