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
	Removed   int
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
	return runSourceCleanupManifest(st, manifest, dataDir, externalDirs, existingLease, removeHook, true)
}

func runSourceCleanupManifest(st *store.Store, manifest store.SourceCleanupManifest, dataDir string, externalDirs []string, existingLease *store.SourcePathLease, removeHook func(string), bind bool) sourceCleanupResult {
	if existingLease == nil {
		lease := st.AcquireSourcePathWrite(manifest.Paths)
		defer lease.Release()
	}

	paths := manifest.Paths
	var err error
	if bind && manifest.Status == "pending" && manifest.Attempts == 0 {
		paths = bindSourceCleanupPaths(paths, dataDir, externalDirs)
		err = st.BindSourceCleanupPaths(manifest.ID, paths)
	} else {
		err = st.MarkSourceCleanupRunning(manifest.ID)
	}
	if err != nil {
		log.Printf("source cleanup manifest %d mark running failed: %v", manifest.ID, err)
		return sourceCleanupResult{Status: "failed", Pending: true, Reason: "manifest_status_update"}
	}

	result := cleanupSourcePaths(st, paths, dataDir, externalDirs, removeHook)
	if err := st.UpdateSourceCleanupStatus(manifest.ID, result.Status, result.Reason); err != nil {
		log.Printf("source cleanup manifest %d mark %s failed: %v", manifest.ID, result.Status, err)
		markCleanupPending(&result, "manifest_status_update")
	}
	return result
}

// RecoverSourceCleanup 只恢复已绑定对象身份的清理，不从历史路径认领现有文件。
func RecoverSourceCleanup(st *store.Store, dataDir string, externalDirs []string) (int, error) {
	manifests, err := st.ListPendingSourceCleanup()
	if err != nil {
		return 0, err
	}
	for _, manifest := range manifests {
		result := runSourceCleanupManifest(st, manifest, dataDir, externalDirs, nil, nil, false)
		if result.Pending || result.Protected {
			log.Printf("source cleanup manifest %d retained: reason=%s pending=%t", manifest.ID, result.Reason, result.Pending)
		}
	}
	return len(manifests), nil
}

// cleanupSourceFiles 保留旧的测试/内部调用契约；生产删除入口使用 manifest 执行器。
func cleanupSourceFiles(st *store.Store, src *store.Source, dataDir string, externalDirs []string) {
	if src == nil {
		return
	}
	paths := sourceCleanupPaths(*src)
	lease := st.AcquireSourcePathWrite(paths)
	defer lease.Release()
	_ = cleanupSourcePaths(st, bindSourceCleanupPaths(paths, dataDir, externalDirs), dataDir, externalDirs, nil)
}

func bindSourceCleanupPaths(paths []store.SourceCleanupPath, dataDir string, externalDirs []string) []store.SourceCleanupPath {
	bound := append([]store.SourceCleanupPath(nil), paths...)
	for i := range bound {
		bound[i].Identity = ""
		abs, err := cleanupPathAbsolute(bound[i].Path, dataDir, externalDirs)
		if err != nil {
			continue
		}
		parent, err := openCleanupParent(abs)
		if err != nil {
			continue
		}
		info, err := parent.Lstat(filepath.Base(abs))
		parent.Close()
		if err == nil {
			bound[i].Identity = cleanupFileIdentity(info)
		}
	}
	return bound
}

var (
	errCleanupOutsideRoots = errors.New("cleanup path outside allowed roots")
	errCleanupIdentity     = errors.New("cleanup object identity unconfirmed")
	errCleanupQuarantined  = errors.New("cleanup requires isolation recovery")
	errCleanupUnsupported  = errors.New("safe physical cleanup unavailable")
)

func cleanupSourcePaths(st *store.Store, paths []store.SourceCleanupPath, dataDir string, externalDirs []string, removeHook func(string)) sourceCleanupResult {
	result := sourceCleanupResult{Status: "completed"}
	for _, target := range paths {
		if strings.TrimSpace(target.Path) == "" {
			continue
		}
		reason, pending, removed := cleanupSourcePath(st, target, dataDir, externalDirs, removeHook)
		if removed {
			result.Removed++
		}
		if pending {
			markCleanupPending(&result, reason)
			if reason == "shared_reference" {
				markCleanupProtected(&result, reason)
			}
		} else if reason != "" {
			markCleanupProtected(&result, reason)
		}
	}
	return result
}

func cleanupSourcePath(st *store.Store, target store.SourceCleanupPath, dataDir string, externalDirs []string, removeHook func(string)) (reason string, pending, removed bool) {
	fullAbs, err := cleanupPathAbsolute(target.Path, dataDir, externalDirs)
	if errors.Is(err, errCleanupOutsideRoots) {
		return "path_outside_allowlist", false, false
	}
	if err != nil {
		return "path_resolve", false, false
	}
	parent, err := openCleanupParent(fullAbs)
	if err != nil {
		return "path_unconfirmed", false, false
	}
	defer parent.Close()
	name := filepath.Base(fullAbs)
	info, err := parent.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, false
	}
	if err != nil {
		return "lstat_failed", false, false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "symlink", false, false
	}
	if !confirmedCleanupSupported {
		return "physical_cleanup_unavailable", false, false
	}
	if target.Identity == "" || target.Identity != cleanupFileIdentity(info) {
		return "identity_unconfirmed", false, false
	}
	if (target.IsDir && !info.IsDir()) || (!target.IsDir && !info.Mode().IsRegular()) {
		return "remove_failed", true, false
	}
	dir, err := parent.Open(".")
	if err != nil {
		return "path_unconfirmed", false, false
	}
	capabilityErr := cleanupParentCapability(dir)
	dir.Close()
	if capabilityErr != nil {
		return "physical_cleanup_unavailable", false, false
	}

	count, err := countSourcePathReferences(st, target.Path, fullAbs)
	if err != nil {
		log.Printf("source cleanup reference query failed: %v", err)
		return "reference_query", true, false
	}
	if count > 0 {
		return "shared_reference", true, false
	}
	if protected, err := pendingTransferProtectsPath(st, dataDir, fullAbs); err != nil || protected {
		return "transfer_recovery", true, false
	}
	if removeHook != nil {
		removeHook(fullAbs)
	}

	currentParent, err := openCleanupParent(fullAbs)
	if err != nil {
		return "path_unconfirmed", false, false
	}
	defer currentParent.Close()
	wantParent, wantErr := parent.Lstat(".")
	gotParent, gotErr := currentParent.Lstat(".")
	if wantErr != nil || gotErr != nil || !os.SameFile(wantParent, gotParent) {
		return "identity_unconfirmed", false, false
	}
	if err := removeConfirmedCleanupEntry(parent, name, info); err != nil {
		log.Printf("source cleanup retained path %q: %v", fullAbs, err)
		switch {
		case errors.Is(err, errCleanupQuarantined):
			return "isolation_recovery", true, false
		case errors.Is(err, errCleanupIdentity):
			return "identity_unconfirmed", false, false
		case errors.Is(err, errCleanupUnsupported):
			return "physical_cleanup_unavailable", false, false
		default:
			return "remove_failed", true, false
		}
	}
	return "", false, true
}

// removeBoundCleanupPath 仅从允许根重新打开父目录，并在删除原语中验证已记录对象。
func removeBoundCleanupPath(path, dataDir string, externalDirs []string, expected os.FileInfo) error {
	abs, err := cleanupPathAbsolute(path, dataDir, externalDirs)
	if err != nil {
		return errors.Join(errCleanupIdentity, err)
	}
	parent, err := openCleanupParent(abs)
	if err != nil {
		return errors.Join(errCleanupIdentity, err)
	}
	defer parent.Close()
	return removeConfirmedCleanupEntry(parent, filepath.Base(abs), expected)
}

// 从卷根逐级打开实际目录，父目录打开后始终通过其句柄访问文件。
func openCleanupParent(path string) (*os.Root, error) {
	volume := filepath.VolumeName(path) + string(os.PathSeparator)
	root, err := os.OpenRoot(volume)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	rel, err := filepath.Rel(volume, filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	return walkTransferSubroot(root, rel, false)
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
	// 允许正常的相对路径前缀。中途的 .. 可能使词法路径和文件系统解析结果不同。
	leadingParent := !filepath.IsAbs(path)
	for part := range strings.SplitSeq(filepath.ToSlash(strings.TrimPrefix(path, filepath.VolumeName(path))), "/") {
		switch part {
		case "", ".":
		case "..":
			if !leadingParent {
				return "", errCleanupIdentity
			}
		default:
			leadingParent = false
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	allowed := false
	for _, root := range append([]string{dataDir}, externalDirs...) {
		if strings.TrimSpace(root) == "" {
			continue
		}
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		if pathLexicallyWithinDir(rootAbs, abs) {
			return "", errCleanupOutsideRoots
		}
		allowed = allowed || pathLexicallyWithinDir(abs, rootAbs)
	}
	if allowed {
		return abs, nil
	}
	return "", errCleanupOutsideRoots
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

func (result *sourceCleanupResult) add(other sourceCleanupResult) {
	result.Removed += other.Removed
	result.Pending = result.Pending || other.Pending
	result.Protected = result.Protected || other.Protected
}

// 项目附属资产来自已删除记录或由 Source ID 推导的受管缓存。
func (s *server) cleanupProjectAsset(path, kind string, isDir bool) sourceCleanupResult {
	abs, err := cleanupPathAbsolute(path, s.d.DataDir, nil)
	if err != nil {
		return sourceCleanupResult{Protected: true}
	}
	lease := s.d.Store.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: abs, IsDir: isDir}})
	defer lease.Release()
	parent, err := openCleanupParent(abs)
	if errors.Is(err, os.ErrNotExist) {
		return sourceCleanupResult{}
	}
	if err != nil {
		return sourceCleanupResult{Protected: true}
	}
	defer parent.Close()
	name := filepath.Base(abs)
	info, err := parent.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return sourceCleanupResult{}
	}
	if err != nil || (isDir && !info.IsDir()) || (!isDir && !info.Mode().IsRegular()) {
		return sourceCleanupResult{Protected: true}
	}
	if kind == "frames" && !knownStagingContents(parent, name, kind, info) {
		return sourceCleanupResult{Protected: true}
	}
	if kind == "export" {
		referenced, err := s.d.Store.ExportFileReferenced("/files/export/" + name)
		if err != nil || referenced {
			return sourceCleanupResult{Protected: true}
		}
	}
	refs, refErr := s.d.Store.CountSourcesByPath(abs)
	recovery, recoveryErr := pendingTransferProtectsPath(s.d.Store, s.d.DataDir, abs)
	if recovery {
		return sourceCleanupResult{Pending: true}
	}
	if refs > 0 || refErr != nil || recoveryErr != nil {
		return sourceCleanupResult{Protected: true}
	}
	if err := removeConfirmedCleanupEntry(parent, name, info); err != nil {
		log.Printf("cleanup kept project asset kind=%s: %v", kind, err)
		if errors.Is(err, errCleanupQuarantined) {
			return sourceCleanupResult{Pending: true}
		}
		return sourceCleanupResult{Protected: true}
	}
	return sourceCleanupResult{Removed: 1}
}
