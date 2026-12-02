package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"videoeditor/internal/store"
)

// DefaultStagingCleanupAge 是服务重启时清理内部临时 staging 的最短存活时间。
// 仅处理有归属凭据的导入和导出暂存目录。
const DefaultStagingCleanupAge = 24 * time.Hour

// StagingCleanupResult 描述一次启动期 staging 扫描结果。
type StagingCleanupResult struct {
	Removed          int
	FreedBytes       int64
	Protected        int
	Pending          int
	Failed           int
	RecoveredUploads []RecoveredUpload
}

// CleanupStaleStaging 清理服务异常退出后遗留的内部 staging 目录。
// 用户源文件、导出成品和 export-staging 根目录均不在清理范围内。
func CleanupStaleStaging(dataDir string, st *store.Store, maxAge time.Duration) (StagingCleanupResult, error) {
	release, err := acquireStagingProcessLock(context.Background(), dataDir)
	if err != nil {
		return StagingCleanupResult{}, err
	}
	defer release()
	return cleanupStaleStagingAt(dataDir, st, maxAge, time.Now())
}

func cleanupStaleStagingAt(dataDir string, st *store.Store, maxAge time.Duration, now time.Time) (StagingCleanupResult, error) {
	var result StagingCleanupResult
	if strings.TrimSpace(dataDir) == "" {
		return result, errors.New("staging data directory is empty")
	}
	if st == nil {
		return result, errors.New("project database is required for staging cleanup")
	}
	if maxAge <= 0 {
		maxAge = DefaultStagingCleanupAge
	}
	root, _, err := openStagingDataRoot(dataDir)
	if err != nil {
		return result, err
	}
	defer root.Close()

	if err := scanStagingDirectories(root, st, "import", isImportSnapshotName, maxAge, now, &result); err != nil {
		return result, err
	}
	tasks, err := optionalStagingSubroot(root, "import-tasks")
	if err != nil {
		return result, err
	}
	if tasks != nil {
		defer tasks.Close()
		sources, err := fs.ReadDir(tasks.FS(), ".")
		if err != nil {
			return result, err
		}
		for _, source := range sources {
			if !source.IsDir() || !canonicalStagingNumber(source.Name(), 63, true) {
				continue
			}
			sourceRoot, err := walkTransferSubroot(tasks, source.Name(), false)
			if err != nil {
				result.Failed++
				continue
			}
			kind := "import-task/" + source.Name()
			err = scanStagingDirectories(sourceRoot, st, kind, isImportTaskName, maxAge, now, &result)
			sourceRoot.Close()
			if err != nil {
				return result, err
			}
		}
	}
	exports, err := optionalStagingSubroot(root, "export-staging")
	if err != nil || exports == nil {
		return result, err
	}
	defer exports.Close()
	err = scanStagingDirectories(exports, st, "export", isExportStagingName, maxAge, now, &result)
	return result, err
}

func (s *server) resolvedDataRoot() string {
	data, err := filepath.Abs(s.d.DataDir)
	if s.d.DataDir == "" || err != nil {
		return ""
	}
	return resolveExistingPrefix(data)
}

// The media root may include app data. Older references remain usable and
// protected, while new originals must come from durable locations.
func isInternalMediaStagingPath(data, file string) bool {
	if data == "" {
		return false
	}
	rel, err := filepath.Rel(data, file)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	directory, remaining, _ := strings.Cut(rel, string(os.PathSeparator))
	if directory == "import-tasks" || directory == "export-staging" || isImportSnapshotName(directory) {
		return true
	}
	if directory == "proxy" || directory == "strip" || directory == "waveform" {
		artifact, _, _ := strings.Cut(remaining, string(os.PathSeparator))
		return strings.HasPrefix(artifact, importPublishStagePrefix)
	}
	return false
}

func (s *server) isUnpublishedImportProxy(path string) bool {
	// Generated proxies can be visible before the source transaction commits.
	// The directory identity covers browsing the same volume through a bind mount.
	if s.d.DataDir == "" || !isManagedImportArtifactName(filepath.Base(path), ".mp4", false) ||
		!store.SourcePathsOverlap(filepath.Join(s.d.DataDir, "proxy"), path) {
		return false
	}
	if s.d.Store == nil {
		return true
	}
	refs, err := s.d.Store.CountSourcesByPath(path)
	return err != nil || refs == 0
}

func (s *server) isUnpublishedMediaFile(info os.FileInfo) bool {
	matched := false
	s.unpublishedMediaFiles.Range(func(_, entry any) bool {
		matched = os.SameFile(info, entry.(os.FileInfo))
		return !matched
	})
	return matched
}

func openStagingDataRoot(dataDir string) (*os.Root, string, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, "", err
	}
	root, err := openCleanupParent(filepath.Join(abs, ".staging-anchor"))
	return root, abs, err
}

func createImportTaskStaging(dataDir, taskDir string) (*ownedStagingDir, error) {
	if dataDir == "" {
		dataDir = "."
	}
	if err := ensureDir(dataDir); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir := filepath.Dir(taskDir)
	rel, err := filepath.Rel(dataDir, dir)
	if err != nil {
		return nil, err
	}
	parent, err := openTransferSubroot(root, rel)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return createOwnedImportStage(parent, taskDir, "import-task/"+filepath.Base(dir))
}

func createOwnedImportStage(parent *os.Root, path, kind string) (*ownedStagingDir, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(abs)
	if err := parent.Mkdir(name, 0o700); err != nil {
		return nil, err
	}
	opened, err := openTransferComponent(parent, name, false)
	if err != nil {
		return nil, err
	}
	info, err := opened.Lstat(".")
	if err != nil {
		opened.Close()
		return nil, err
	}
	recordStagingOwnerAt(parent, name, kind, name, info)
	return &ownedStagingDir{root: opened, info: info, path: abs, kind: kind, entries: make(map[string]ownedStagingEntry)}, nil
}

func recordStagingOwner(path, kind, name string) {
	if !confirmedCleanupSupported {
		return
	}
	parent, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		log.Printf("staging ownership parent unavailable kind=%s name=%s: %v", kind, name, err)
		return
	}
	defer parent.Close()
	entry := filepath.Base(path)
	if info, err := parent.Lstat(entry); err == nil {
		recordStagingOwnerAt(parent, entry, kind, name, info)
	}
}

func optionalStagingSubroot(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, nil
	}
	return openTransferComponent(root, name, false)
}

func scanStagingDirectories(root *os.Root, st *store.Store, kind string, validName func(string) bool, maxAge time.Duration, now time.Time, result *StagingCleanupResult) error {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !validName(entry.Name()) {
			continue
		}
		info, err := root.Lstat(entry.Name())
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			result.Failed++
			continue
		}
		if !info.IsDir() || now.Sub(info.ModTime()) <= maxAge {
			continue
		}
		cleanupStaleStagingDirectory(root, st, entry.Name(), kind, info, result)
	}
	return nil
}

func cleanupStaleStagingDirectory(root *os.Root, st *store.Store, name, kind string, info os.FileInfo, result *StagingCleanupResult) {
	dir, err := openTransferComponent(root, name, false)
	if err != nil {
		result.Protected++
		return
	}
	defer dir.Close()
	current, err := dir.Lstat(".")
	if err != nil || !os.SameFile(info, current) {
		result.Protected++
		return
	}
	lease, refs, err := checkStagingReferences(st, dir)
	defer lease.Release()
	if errors.Is(err, store.ErrSourceReferencesUnavailable) {
		result.Protected++
		return
	}
	if err != nil {
		result.Failed++
		return
	}
	if refs > 0 {
		result.Protected++
		return
	}
	present, verified := checkSnapshotReceipt(root, name, kind, info)
	if !present {
		verified = hasStagingOwner(root, name, kind, info)
	}
	if !verified {
		result.Protected++
		return
	}
	removeStaleStagingEntry(root, name, kind, info, result)
}

// Include the members because a bind mount can expose a child without its
// original parent directories. Hold the lease until the caller finishes removal.
func checkStagingReferences(st *store.Store, dir *os.Root) (*store.SourcePathLease, int, error) {
	if st == nil {
		return nil, 0, nil
	}
	var paths []store.SourceCleanupPath
	err := fs.WalkDir(dir.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil {
			paths = append(paths, store.SourceCleanupPath{Path: filepath.Join(dir.Name(), name), IsDir: entry.IsDir()})
		}
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	lease := st.AcquireSourcePathWrite(paths)
	refs, err := st.CheckSourcePathReferences(paths)
	return lease, refs, err
}

func removeStaleStagingEntry(root *os.Root, name, kind string, info os.FileInfo, result *StagingCleanupResult) {
	if info.IsDir() && (!knownStagingContents(root, name, kind, info) ||
		(strings.HasPrefix(kind, "import-task/") && !recordedImportMembers(root, name, info))) {
		result.Protected++
		return
	}
	remove := removeConfirmedCleanupEntry
	if info.IsDir() {
		remove = removeOwnedStagingDirectory
	}
	if err := remove(root, name, info); err != nil {
		log.Printf("staging_cleanup_kept kind=%s name=%s err=%v", kind, name, err)
		if errors.Is(err, errCleanupQuarantined) {
			result.Pending++
		} else {
			result.Protected++
		}
		return
	}
	result.Removed++
	if info.Mode().IsRegular() {
		result.FreedBytes += info.Size()
	}
}

func recordedImportMembers(parent *os.Root, name string, expected os.FileInfo) bool {
	dir, err := openTransferComponent(parent, name, false)
	if err != nil {
		return false
	}
	defer dir.Close()
	info, err := dir.Lstat(".")
	if err != nil || !os.SameFile(expected, info) {
		return false
	}
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return false
	}
	for _, entry := range entries {
		info, err := dir.Lstat(entry.Name())
		if err != nil || !hasStagingOwner(dir, entry.Name(), "import-member/"+name, info) {
			return false
		}
	}
	return true
}

func knownStagingContents(parent *os.Root, name, kind string, expected os.FileInfo) bool {
	dir, err := openTransferComponent(parent, name, false)
	if err != nil {
		return false
	}
	defer dir.Close()
	info, err := dir.Lstat(".")
	if err != nil || !os.SameFile(expected, info) {
		return false
	}
	return fs.WalkDir(dir.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "." || isKnownStagingMember(kind, path, entry) {
			return nil
		}
		return errors.New("unknown staging member")
	}) == nil
}

func isKnownStagingMember(kind, path string, entry fs.DirEntry) bool {
	switch {
	case kind == "import" || kind == "export":
		if path == snapshotReceiptName {
			return entry.Type().IsRegular()
		}
		suffix, ok := strings.CutPrefix(path, "source-")
		bits, positive := 32, false
		if kind == "export" {
			if strings.HasPrefix(path, "reverse-") {
				return isReverseExportStagingMember(path, entry)
			}
			bits, positive = 63, true
		}
		return ok && entry.Type().IsRegular() && canonicalStagingNumber(strings.TrimSuffix(suffix, filepath.Ext(suffix)), bits, positive)
	case strings.HasPrefix(kind, "import-task/"):
		switch path {
		case "strip":
			return entry.IsDir()
		case "proxy.mp4", "proxy480.mp4", "waveform.json":
			return entry.Type().IsRegular()
		default:
			file, ok := strings.CutPrefix(path, "strip/")
			return ok && entry.Type().IsRegular() && isStagingStripFrame(file)
		}
	case kind == "frames":
		stem, ok := strings.CutSuffix(path, ".jpg")
		sec, err := strconv.ParseFloat(stem, 64)
		return ok && err == nil && sec >= 0 && !math.IsInf(sec, 0) &&
			strconv.FormatFloat(sec, 'f', -1, 64) == stem && entry.Type().IsRegular()
	case kind == "import-artifact/strip":
		return entry.Type().IsRegular() && isStagingStripFrame(path)
	default:
		return false
	}
}

func isReverseExportStagingMember(path string, entry fs.DirEntry) bool {
	dir, name, nested := strings.Cut(strings.TrimPrefix(path, "reverse-"), "/")
	if !canonicalStagingNumber(dir, 32, false) {
		return false
	}
	if !nested {
		return entry.IsDir()
	}
	if !entry.Type().IsRegular() {
		return false
	}
	switch name {
	case "forward.pcm", "reversed.pcm", "video.txt", "prepared.mov":
		return true
	}
	phase, base, ok := strings.Cut(name, "-")
	number, hasExt := strings.CutSuffix(base, ".mov")
	if phase == "forward" && !hasExt {
		number, hasExt = strings.CutSuffix(base, ".avi")
		if !hasExt {
			number, hasExt = strings.CutSuffix(base, ".mkv")
		}
	}
	n, err := strconv.ParseUint(number, 10, 32)
	return ok && hasExt && (phase == "forward" || phase == "reversed") && err == nil && fmt.Sprintf("%08d", n) == number
}

func isStagingStripFrame(name string) bool {
	digits, ok := strings.CutPrefix(name, "strip_")
	if !ok {
		return false
	}
	digits, ok = strings.CutSuffix(digits, ".jpg")
	if !ok {
		return false
	}
	n, err := strconv.ParseUint(digits, 10, 64)
	return err == nil && fmt.Sprintf("%03d", n) == digits
}

// CleanupStaleImportArtifacts 清理导入异常留下的受管产物和未登记的临时上传。
// 它必须在 Store 打开后调用，只有确认没有 Source 引用时才删除。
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
	dataRoot, absDataDir, err := openStagingDataRoot(dataDir)
	if err != nil {
		return result, err
	}
	defer dataRoot.Close()
	if err := scanUploadStaging(context.Background(), dataRoot, dataDir, absDataDir, st, maxAge, now, true, &result); err != nil {
		log.Printf("upload startup recovery or cleanup deferred (%T)", err)
		result.Failed++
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
		root, readErr := walkTransferSubroot(dataRoot, spec.category, false)
		if os.IsNotExist(readErr) {
			continue
		}
		if readErr != nil {
			log.Printf("staging_cleanup_read_failed kind=import-artifact root=%s err=%v", spec.category, readErr)
			result.Failed++
			continue
		}
		defer root.Close()
		isPublishStage := func(name string) bool {
			artifact, ok := strings.CutPrefix(name, importPublishStagePrefix)
			return ok && isManagedImportArtifactName(artifact, spec.ext, spec.isDir)
		}
		if err := scanStagingDirectories(root, st, "import-task/"+spec.category, isPublishStage, maxAge, now, &result); err != nil {
			log.Printf("staging_cleanup_read_failed kind=import-publish root=%s err=%v", spec.category, err)
			result.Failed++
			continue
		}
		entries, readErr := fs.ReadDir(root.FS(), ".")
		if readErr != nil {
			log.Printf("staging_cleanup_read_failed kind=import-artifact root=%s err=%v", spec.category, readErr)
			result.Failed++
			continue
		}
		for _, entry := range entries {
			if !isManagedImportArtifactName(entry.Name(), spec.ext, spec.isDir) {
				continue
			}
			path := filepath.Join(absDataDir, spec.category, entry.Name())
			lease := st.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: path, IsDir: spec.isDir}})
			cleanupStaleImportArtifact(root, entry.Name(), path, "import-artifact/"+spec.category, spec.isDir, dataDir, st, maxAge, now, &result)
			lease.Release()
		}
	}
	return result, nil
}

func cleanupStaleImportArtifact(root *os.Root, name, path, kind string, isDir bool, dataDir string, st *store.Store, maxAge time.Duration, now time.Time, result *StagingCleanupResult) {
	info, err := root.Lstat(name)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		result.Failed++
		return
	}
	if (isDir && !info.IsDir()) || (!isDir && !info.Mode().IsRegular()) ||
		now.Sub(info.ModTime()) <= maxAge {
		return
	}
	if !hasStagingOwner(root, name, kind, info) {
		result.Protected++
		return
	}
	refs, countErr := st.CheckSourcePathReferences([]store.SourceCleanupPath{{Path: path}})
	if errors.Is(countErr, store.ErrSourceReferencesUnavailable) {
		result.Protected++
		return
	}
	protected, transferErr := pendingTransferProtectsPath(st, dataDir, path)
	if err := errors.Join(countErr, transferErr); err != nil {
		log.Printf("staging_cleanup_reference_failed kind=%s name=%s err=%v", kind, name, err)
		result.Failed++
		return
	}
	if protected {
		result.Pending++
	} else if refs > 0 {
		result.Protected++
	} else {
		removeStaleStagingEntry(root, name, kind, info, result)
	}
}

func canonicalStagingNumber(s string, bits int, positive bool) bool {
	n, err := strconv.ParseUint(s, 10, bits)
	return err == nil && (!positive || n > 0) && strconv.FormatUint(n, 10) == s
}

func isImportSnapshotName(name string) bool {
	suffix, ok := strings.CutPrefix(name, ".import-")
	return ok && canonicalStagingNumber(suffix, 32, false)
}

func isExportStagingName(name string) bool {
	id, random, ok := strings.Cut(name, "-")
	return ok && canonicalStagingNumber(id, 63, true) && canonicalStagingNumber(random, 32, false)
}

func isImportTaskName(name string) bool {
	timestamp, id, ok := strings.Cut(name, "-")
	return ok && canonicalStagingNumber(timestamp, 63, true) && canonicalStagingNumber(id, 64, true)
}

func isManagedImportArtifactName(name, ext string, isDir bool) bool {
	stem := name
	if !isDir {
		var ok bool
		stem, ok = strings.CutSuffix(name, ext)
		if !ok {
			return false
		}
	}
	id, task, ok := strings.Cut(stem, "-import-")
	if ext == ".mp4" {
		task = strings.TrimSuffix(task, "_480")
	}
	return ok && canonicalStagingNumber(id, 63, true) && isImportTaskName(task)
}
