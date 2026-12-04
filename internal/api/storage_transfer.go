package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"videoeditor/internal/store"
)

type transferFile struct {
	Rel  string `json:"rel"`
	Size int64  `json:"size"`
	SHA  string `json:"sha"`
}
type transferUnit struct {
	Target     string                        `json:"target"`
	SourceRoot string                        `json:"source_root_identity,omitempty"`
	TargetRoot string                        `json:"target_root_identity,omitempty"`
	Rel        string                        `json:"rel"`
	Stage      string                        `json:"stage"`
	StageOwner bool                          `json:"stage_owner,omitempty"`
	Directory  bool                          `json:"directory"`
	Files      []transferFile                `json:"files"`
	Dirs       []string                      `json:"dirs,omitempty"`
	Updates    []store.StorageTransferUpdate `json:"updates"`
}
type transferResult struct {
	TransferredFiles     int      `json:"transferred_files"`
	TransferredBytes     int64    `json:"transferred_bytes"`
	FreedBytes           int64    `json:"freed_bytes"`
	FailedFiles          []string `json:"failed_files"`
	FailedFilesTruncated int      `json:"failed_files_truncated"`
	UpdatedSources       int      `json:"updated_sources"`
	DBUpdateError        bool     `json:"db_update_error"`
	Status               string   `json:"status"`
	Canceled             bool     `json:"canceled"`
	RecoveryPending      bool     `json:"recovery_pending"`
	FailureCode          string   `json:"failure_code,omitempty"`
	OperationID          string   `json:"operation_id,omitempty"`
}

func transferCategory(cat string) bool {
	return cat == "proxy" || cat == "strip" || cat == "waveform" || cat == "frames"
}
func transferCanceled(ctx context.Context, ch <-chan struct{}) bool {
	if ctx.Err() != nil {
		return true
	}
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// 根及所有已存在的组件不接受链接。后续操作始终使用 Root，避免检查后替换为越界链接。
func noTransferSymlinks(root *os.Root, rel string) error {
	if rel == "." {
		return nil
	}
	if !filepath.IsLocal(rel) {
		return errors.New("invalid relative transfer path")
	}
	current := ""
	for _, p := range strings.Split(filepath.Clean(rel), string(os.PathSeparator)) {
		current = filepath.Join(current, p)
		info, err := root.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("transfer symlink rejected")
		}
	}
	return nil
}

// 在创建目标、暂存或分类目录前统一检查请求和恢复记录。
func validateTransferDestination(dataDir, target, category string) error {
	target, err := cleanTransferTarget(target)
	if err != nil || strings.TrimSpace(dataDir) == "" {
		return errors.New("invalid transfer roots")
	}
	dataAbs, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	dataReal, err := filepath.EvalSymlinks(dataAbs)
	if err != nil {
		return err
	}
	dataInfo, err := os.Stat(dataReal)
	if err != nil || !dataInfo.IsDir() {
		return errors.New("data root identity unavailable")
	}
	destination := filepath.Join(target, category)
	if pathLexicallyWithinDir(target, dataAbs) || pathLexicallyWithinDir(destination, dataAbs) ||
		pathLexicallyWithinDir(dataAbs, destination) {
		return errors.New("transfer destination overlaps the data root")
	}
	for _, path := range []string{target, destination} {
		for prefix := path; ; prefix = filepath.Dir(prefix) {
			info, err := os.Stat(prefix)
			if err == nil {
				real, err := filepath.EvalSymlinks(prefix)
				if err != nil {
					return err
				}
				if os.SameFile(dataInfo, info) || pathLexicallyWithinDir(real, dataReal) ||
					(prefix == destination && pathLexicallyWithinDir(dataReal, real)) {
					return errors.New("transfer destination overlaps the data root")
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if filepath.Dir(prefix) == prefix {
				break
			}
		}
	}
	return nil
}

func cleanTransferTarget(target string) (string, error) {
	if !filepath.IsAbs(target) {
		return "", errors.New("target must be absolute")
	}
	for _, part := range strings.Split(filepath.ToSlash(target), "/") {
		if part == ".." {
			return "", errors.New("target traversal rejected")
		}
	}
	return filepath.Clean(target), nil
}

func openTransferTarget(target string, allowed []string, create bool) (*os.Root, error) {
	target, err := cleanTransferTarget(target)
	if err != nil {
		return nil, err
	}
	for _, base := range allowed {
		if strings.TrimSpace(base) == "" {
			continue
		}
		base, err := filepath.Abs(base)
		if err != nil || !pathLexicallyWithinDir(target, base) {
			continue
		}
		// 从文件系统根锚定，包含白名单根在内的每个现有组件都必须是普通目录。
		volume := filepath.VolumeName(base) + string(os.PathSeparator)
		anchor, err := os.OpenRoot(volume)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(volume, base)
		if err != nil {
			anchor.Close()
			return nil, err
		}
		root, err := walkTransferSubroot(anchor, rel, create)
		anchor.Close()
		if err != nil {
			return nil, err
		}
		child, _ := filepath.Rel(base, target)
		result, err := walkTransferSubroot(root, child, create)
		root.Close()
		return result, err
	}
	return nil, errors.New("target outside external storage roots")
}
func syncTransferDir(root *os.Root, rel string) error {
	dir, err := walkTransferSubroot(root, rel, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	return flushTransferDirectory(f)
}
func hashTransferFileContext(ctx context.Context, ch <-chan struct{}, root *os.Root, rel string) (transferFile, error) {
	info, err := root.Lstat(rel)
	if err != nil {
		return transferFile{}, err
	}
	if !info.Mode().IsRegular() {
		return transferFile{}, errors.New("transfer requires regular file")
	}
	f, err := root.Open(rel)
	if err != nil {
		return transferFile{}, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return transferFile{}, errors.New("transfer file changed")
	}
	h := sha256.New()
	n, err := copyReaderWithContext(ctx, ch, h, f)
	if err != nil {
		return transferFile{}, err
	}
	if n != info.Size() {
		return transferFile{}, errors.New("transfer size changed")
	}
	return transferFile{Size: n, SHA: hex.EncodeToString(h.Sum(nil))}, nil
}
func listTransferAsset(ctx context.Context, ch <-chan struct{}, root *os.Root, rel string, directory bool) ([]transferFile, []string, error) {
	if err := noTransferSymlinks(root, rel); err != nil {
		return nil, nil, err
	}
	if !directory {
		f, err := hashTransferFileContext(ctx, ch, root, rel)
		return []transferFile{f}, nil, err
	}
	var files []transferFile
	var dirs []string
	err := fs.WalkDir(root.FS(), filepath.ToSlash(rel), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if transferCanceled(ctx, ch) {
			return context.Canceled
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("transfer directory contains symlink")
		}
		member, err := filepath.Rel(rel, filepath.FromSlash(path))
		if err != nil {
			return err
		}
		if d.IsDir() {
			if member != "." {
				dirs = append(dirs, member)
			}
			return nil
		}
		if member == "." {
			return errors.New("transfer asset is no longer a directory")
		}
		f, err := hashTransferFileContext(ctx, ch, root, filepath.FromSlash(path))
		if err != nil {
			return err
		}
		f.Rel = member
		files = append(files, f)
		return nil
	})
	return files, dirs, err
}
func transferAssetFile(base string, f transferFile, directory bool) string {
	if directory {
		return filepath.Join(base, f.Rel)
	}
	return base
}

// 较早的日志只记录文件。从已知文件推导目录，不擅自处理记录中不可确认的空目录。
func transferDirectories(u transferUnit) []string {
	if u.Dirs != nil {
		return u.Dirs
	}
	var dirs []string
	seen := map[string]bool{}
	for _, f := range u.Files {
		for dir := filepath.Dir(f.Rel); dir != "." && !seen[dir]; dir = filepath.Dir(dir) {
			dirs = append(dirs, dir)
			seen[dir] = true
		}
	}
	return dirs
}

// 释放可被中断。允许已删除的成员缺失，但拒绝任何变化或未知成员。
func verifyTransferAsset(ctx context.Context, ch <-chan struct{}, root *os.Root, base string, u transferUnit, markerID string, allowMissing bool) error {
	files, dirs, err := listTransferAsset(ctx, ch, root, base, u.Directory)
	if err != nil {
		return err
	}
	expectedFiles := make(map[string]transferFile, len(u.Files))
	for _, f := range u.Files {
		expectedFiles[f.Rel] = f
	}
	for _, actual := range files {
		if markerID != "" && actual.Rel == transferMarker(markerID) {
			sha := sha256.Sum256([]byte(markerID))
			if actual.Size != int64(len(markerID)) || actual.SHA != hex.EncodeToString(sha[:]) {
				return errors.New("transfer ownership marker changed")
			}
			continue
		}
		if wanted, ok := expectedFiles[actual.Rel]; !ok || actual != wanted {
			return errors.New("transfer asset changed")
		}
		delete(expectedFiles, actual.Rel)
	}
	expectedDirs := map[string]bool{}
	for _, dir := range transferDirectories(u) {
		expectedDirs[dir] = true
	}
	for _, dir := range dirs {
		if !expectedDirs[dir] {
			return errors.New("transfer asset contains unknown directory")
		}
		delete(expectedDirs, dir)
	}
	if !allowMissing && (len(expectedFiles) != 0 || len(expectedDirs) != 0) {
		return errors.New("transfer asset incomplete")
	}
	return nil
}
func transferUpdates(sources []store.Source, oldPath, newPath string, directory bool) []store.StorageTransferUpdate {
	var result []store.StorageTransferUpdate
	for _, s := range sources {
		for field, path := range map[string]string{"proxy_path": s.ProxyPath, "proxy480": s.Proxy480, "strip_dir": s.StripDir, "waveform_path": s.WaveformPath} {
			if path == "" {
				continue
			}
			abs, err := filepath.Abs(path)
			if err != nil {
				continue
			}
			oldAbs, _ := filepath.Abs(oldPath)
			real, err := filepath.EvalSymlinks(abs)
			if err == nil {
				abs = real
			}
			oldReal, err := filepath.EvalSymlinks(oldAbs)
			if err == nil {
				oldAbs = oldReal
			}
			if abs != oldAbs && (!directory || !pathLexicallyWithinDir(abs, oldAbs)) {
				continue
			}
			rel, err := filepath.Rel(oldAbs, abs)
			if err != nil {
				continue
			}
			result = append(result, store.StorageTransferUpdate{SourceID: s.ID, ProjectID: s.ProjectID, Field: field, OldPath: path, NewPath: filepath.Join(newPath, rel)})
		}
	}
	return result
}
func copyTransferUnit(ctx context.Context, ch <-chan struct{}, src, dst *os.Root, id string, u transferUnit, hook func(string), dataDir string, copier func(context.Context, <-chan struct{}, io.Writer, io.Reader) (int64, error)) error {
	if err := dst.Mkdir(filepath.Dir(u.Stage), 0o700); err != nil {
		return err
	}
	if err := writeTransferMarker(dst, filepath.Dir(u.Stage), id); err != nil {
		return err
	}
	if u.Directory {
		if err := dst.Mkdir(u.Stage, 0o700); err != nil {
			return err
		}
		for _, dir := range u.Dirs {
			if transferCanceled(ctx, ch) {
				return context.Canceled
			}
			if err := dst.MkdirAll(filepath.Join(u.Stage, dir), 0o700); err != nil {
				return err
			}
		}
	}
	for _, f := range u.Files {
		inRel := transferAssetFile(u.Rel, f, u.Directory)
		if hook != nil {
			hook(filepath.Join(dataDir, inRel))
		}
		if transferCanceled(ctx, ch) {
			return context.Canceled
		}
		if err := noTransferSymlinks(src, inRel); err != nil {
			return err
		}
		in, err := src.Open(inRel)
		if err != nil {
			return err
		}
		outRel := transferAssetFile(u.Stage, f, u.Directory)
		if err = dst.MkdirAll(filepath.Dir(outRel), 0o700); err != nil {
			in.Close()
			return err
		}
		out, err := dst.OpenFile(outRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			in.Close()
			return err
		}
		h := sha256.New()
		if copier == nil {
			copier = copyReaderWithContext
		}
		n, copyErr := copier(ctx, ch, io.MultiWriter(out, h), in)
		in.Close()
		if copyErr == nil {
			copyErr = out.Sync()
		}
		closeErr := out.Close()
		if copyErr == nil {
			copyErr = closeErr
		}
		if copyErr != nil {
			return copyErr
		}
		if n != f.Size || hex.EncodeToString(h.Sum(nil)) != f.SHA {
			return errors.New("source changed during transfer copy")
		}
	}
	if u.Directory {
		var dirs []string
		if err := fs.WalkDir(dst.FS(), filepath.ToSlash(u.Stage), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				dirs = append(dirs, filepath.FromSlash(path))
			}
			return nil
		}); err != nil {
			return err
		}
		for i := len(dirs) - 1; i >= 0; i-- {
			if err := syncTransferDir(dst, dirs[i]); err != nil {
				return err
			}
		}
	}
	if err := syncTransferDir(dst, "."); err != nil {
		return err
	}
	return syncTransferDir(dst, filepath.Dir(u.Stage))
}
func transferMarker(id string) string { return ".ndc-transfer-owner-" + id }
func writeTransferMarker(root *os.Root, rel, id string) error {
	stage, err := walkTransferSubroot(root, rel, false)
	if err != nil {
		return err
	}
	defer stage.Close()
	marker, err := stage.OpenFile(transferMarker(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = marker.WriteString(id)
	if err == nil {
		err = marker.Sync()
	}
	if err = errors.Join(err, marker.Close()); err != nil {
		return err
	}
	return syncTransferDir(stage, ".")
}

func publishTransferUnit(root *os.Root, id string, u transferUnit) error {
	parent, err := openTransferSubroot(root, filepath.Dir(u.Rel))
	if err != nil {
		return err
	}
	parent.Close()
	if u.Directory {
		if err := writeTransferMarker(root, u.Stage, id); err != nil {
			return err
		}
	}
	if err := publishTransferPath(root, u.Stage, u.Rel, u.Directory); err != nil {
		return err
	}
	if u.Directory {
		if err := syncTransferDir(root, filepath.Dir(u.Stage)); err != nil {
			return err
		}
	}
	if err := syncTransferDir(root, filepath.Dir(u.Rel)); err != nil {
		return err
	}
	return syncTransferDir(root, ".")
}
func transferTargetMatches(ctx context.Context, ch <-chan struct{}, root *os.Root, target, id string, u transferUnit) error {
	if err := noTransferSymlinks(root, u.Rel); err != nil {
		return err
	}
	anchored, err := root.Stat(u.Rel)
	if err != nil {
		return err
	}
	absolute, err := os.Lstat(filepath.Join(target, u.Rel))
	if err != nil || !os.SameFile(anchored, absolute) {
		return errors.New("transfer target replaced")
	}
	return verifyTransferAsset(ctx, ch, root, u.Rel, u, id, false)
}

func transferReferencePaths(root string, u transferUnit) []store.SourceCleanupPath {
	base := filepath.Join(root, u.Rel)
	paths := []store.SourceCleanupPath{{Path: base, IsDir: u.Directory}}
	if u.Directory {
		for _, file := range u.Files {
			paths = append(paths, store.SourceCleanupPath{Path: filepath.Join(base, file.Rel)})
		}
	}
	return paths
}

func rollbackTransferTarget(st *store.Store, dst *os.Root, id string, u transferUnit) error {
	ours := false
	if u.Directory {
		ours = hasTransferMarker(dst, u.Rel, id)
	} else {
		a, e1 := dst.Lstat(u.Stage)
		b, e2 := dst.Lstat(u.Rel)
		ours = e1 == nil && e2 == nil && os.SameFile(a, b)
	}
	if !ours {
		return nil
	}
	if err := verifyTransferAsset(context.Background(), nil, dst, u.Rel, u, id, u.Directory); err != nil {
		return err
	}
	refs, err := st.CheckSourcePathReferences(transferReferencePaths(u.Target, u))
	if err != nil || refs > 0 {
		return errors.New("transfer target referenced during recovery")
	}
	if u.Directory {
		// 先整体撤回到私有暂存目录，之后即使清理中断也不会暴露部分目标。
		if err := publishTransferDirectory(dst, u.Rel, u.Stage); err != nil {
			return err
		}
	} else if err := removeTransferEntry(dst, u.Rel); err != nil {
		return err
	}
	return syncTransferDir(dst, filepath.Dir(u.Rel))
}

func hasTransferMarker(root *os.Root, rel, id string) bool {
	path := filepath.Join(rel, transferMarker(id))
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := root.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(len(id)+1)))
	return err == nil && string(data) == id
}

func cleanupTransferStage(dst *os.Root, id string, u transferUnit) error {
	parent, asset := filepath.Dir(u.Stage), filepath.Base(u.Stage)
	stage, err := walkTransferSubroot(dst, parent, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer stage.Close()
	entries, err := fs.ReadDir(stage.FS(), ".")
	if err != nil || len(entries) == 0 {
		// 创建暂存目录与写入凭据之间中断时，无法证明空目录归属。
		return err
	}
	if hasTransferMarker(stage, ".", id) {
		for _, entry := range entries {
			if entry.Name() != asset && entry.Name() != transferMarker(id) {
				return errors.New("transfer stage contains unknown entry")
			}
		}
	} else if u.StageOwner || len(entries) != 1 || entries[0].Name() != asset {
		return errors.New("transfer stage ownership unavailable")
	} else if err = verifyTransferAsset(context.Background(), nil, stage, asset, u, id, false); err != nil {
		// 旧日志没有保留暂存凭据，只清理与完整清单匹配的暂存内容。
		return err
	}
	if err := stage.RemoveAll(asset); err != nil {
		return err
	}
	if err := stage.Remove(transferMarker(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	identity, err := stage.Lstat(".")
	current, checkErr := dst.Lstat(parent)
	if err != nil || checkErr != nil || !os.SameFile(identity, current) {
		return errors.New("transfer stage changed")
	}
	return removeTransferEntry(dst, parent)
}

func removeTransferEntry(root *os.Root, rel string) error {
	parent, err := walkTransferSubroot(root, filepath.Dir(rel), false)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Remove(filepath.Base(rel))
}

func releaseTransferSource(src *os.Root, u transferUnit) error {
	if _, err := src.Lstat(u.Rel); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err := verifyTransferAsset(context.Background(), nil, src, u.Rel, u, "", u.Directory); err != nil {
		return err
	}
	for _, file := range u.Files {
		if err := removeTransferEntry(src, transferAssetFile(u.Rel, file, u.Directory)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if u.Directory {
		dirs := slices.Clone(transferDirectories(u))
		slices.SortFunc(dirs, func(a, b string) int { return len(b) - len(a) })
		for _, dir := range dirs {
			if err := removeTransferEntry(src, filepath.Join(u.Rel, dir)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if err := removeTransferEntry(src, u.Rel); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return syncTransferDir(src, filepath.Dir(u.Rel))
}

// finishStorageTransfer 不重做复制或覆盖目标。提交后仅在目标完整且旧资产无引用时释放旧资产。
func transferRootIdentity(root *os.Root) string {
	info, err := root.Stat(".")
	if err != nil {
		return ""
	}
	return store.FileEntryIdentity(root.Name(), info)
}

func finishStorageTransfer(st *store.Store, src, dst *os.Root, dataDir string, j store.StorageTransferJob, u transferUnit) error {
	if (u.SourceRoot != "" && transferRootIdentity(src) != u.SourceRoot) ||
		(u.TargetRoot != "" && transferRootIdentity(dst) != u.TargetRoot) {
		return errors.New("storage transfer volume changed")
	}
	if j.State == "preparing" {
		// 若旧资产不可读，暂存或已发布副本可能是可恢复的唯一内容。
		if err := verifyTransferAsset(context.Background(), nil, src, u.Rel, u, "", false); err != nil {
			return err
		}
		if u.TargetRoot == "" && u.StageOwner {
			// An older journal has no volume identity. If all traces are
			// absent, keep it until the original target can be inspected.
			_, targetErr := dst.Lstat(u.Rel)
			_, stageErr := dst.Lstat(filepath.Dir(u.Stage))
			if errors.Is(targetErr, os.ErrNotExist) && errors.Is(stageErr, os.ErrNotExist) {
				return errors.New("storage transfer target cannot be verified")
			}
		}
		if err := rollbackTransferTarget(st, dst, j.ID, u); err != nil {
			return err
		}
		if err := cleanupTransferStage(dst, j.ID, u); err != nil {
			return err
		}
		if err := syncTransferDir(dst, "."); err != nil {
			return err
		}
		return st.SetStorageTransferState(j.ID, "rolled_back")
	}
	if err := transferTargetMatches(context.Background(), nil, dst, u.Target, j.ID, u); err != nil {
		return err
	}
	refs, err := st.CheckSourcePathReferences(transferReferencePaths(dataDir, u))
	if err != nil {
		return err
	}
	if refs == 0 {
		if err := releaseTransferSource(src, u); err != nil {
			return err
		}
	}
	if err = cleanupTransferStage(dst, j.ID, u); err != nil {
		return err
	}
	if u.Directory {
		if err = removeTransferEntry(dst, filepath.Join(u.Rel, transferMarker(j.ID))); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return st.SetStorageTransferState(j.ID, "completed")
}

// RecoverStorageTransfers 只恢复本环境受管目录和仍在允许根内的任务，幂等且保守保留未知文件。
func RecoverStorageTransfers(st *store.Store, dataDir string, external []string) (int, error) {
	jobs, err := st.PendingStorageTransfers()
	if err != nil {
		return 0, err
	}
	src, err := os.OpenRoot(dataDir)
	if err != nil {
		return 0, err
	}
	defer src.Close()
	pending := 0
	for _, j := range jobs {
		var u transferUnit
		if json.Unmarshal([]byte(j.Payload), &u) != nil || !validTransferUnit(j.ID, u) {
			pending++
			continue
		}
		if err := validateTransferDestination(dataDir, u.Target, filepath.Dir(u.Rel)); err != nil {
			pending++
			continue
		}
		dst, err := openTransferTarget(u.Target, external, false)
		if err != nil {
			pending++
			continue
		}
		lease := st.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: filepath.Join(dataDir, u.Rel)}, {Path: filepath.Join(u.Target, u.Rel)}})
		err = finishStorageTransfer(st, src, dst, dataDir, j, u)
		lease.Release()
		dst.Close()
		if err != nil {
			pending++
			log.Printf("storage_transfer recovery job=%s state=%s pending=true", j.ID, j.State)
		}
	}
	return pending, nil
}
func validTransferUnit(id string, u transferUnit) bool {
	if len(id) != 32 {
		return false
	}
	if _, err := hex.DecodeString(id); err != nil {
		return false
	}
	if !filepath.IsLocal(u.Rel) || u.Rel == "." || u.Stage != filepath.Join(".ndc-transfer-"+id, "asset") {
		return false
	}
	parts := strings.Split(filepath.ToSlash(u.Rel), "/")
	if len(parts) != 2 || !transferCategory(parts[0]) || filepath.Clean(u.Rel) != u.Rel {
		return false
	}
	if !u.Directory {
		return len(u.Files) == 1 && u.Files[0].Rel == "" && len(u.Dirs) == 0
	}
	for _, f := range u.Files {
		if !validTransferMember(f.Rel) {
			return false
		}
	}
	for _, dir := range u.Dirs {
		if !validTransferMember(dir) {
			return false
		}
	}
	return true
}

func validTransferMember(rel string) bool {
	return filepath.IsLocal(rel) && rel != "." && filepath.Clean(rel) == rel
}

func (s *server) transferStorage(c *gin.Context) {
	var body struct {
		Category    string `json:"category"`
		Target      string `json:"target_dir"`
		OperationID string `json:"operation_id"`
	}
	if c.ShouldBindJSON(&body) != nil || !transferCategory(body.Category) || len(body.OperationID) > 128 {
		c.JSON(400, gin.H{"error": "invalid transfer request"})
		return
	}
	if len(s.d.ExternalStorageDirs) == 0 || validateTransferDestination(s.d.DataDir, body.Target, body.Category) != nil {
		c.JSON(400, gin.H{"error": "invalid transfer target or storage whitelist"})
		return
	}
	if !s.transferMu.TryLock() {
		c.JSON(409, gin.H{"error": "transfer already running", "skipped": true})
		return
	}
	defer s.transferMu.Unlock()
	ch := make(chan struct{})
	s.transferCancelMu.Lock()
	s.transferCancelCh = ch
	s.transferOperationID = body.OperationID
	s.transferCancelMu.Unlock()
	defer func() {
		s.transferCancelMu.Lock()
		s.transferCancelCh = nil
		s.transferOperationID = ""
		s.transferCancelMu.Unlock()
	}()
	result := transferResult{FailedFiles: []string{}, Status: "completed", OperationID: body.OperationID}
	canceled, err := s.d.Store.StorageTransferOperationCanceled(body.OperationID)
	if err != nil {
		c.JSON(500, gin.H{"error": "无法读取转移状态"})
		return
	}
	if canceled {
		result.Status = "canceled"
		result.Canceled = true
		c.JSON(200, result)
		return
	}
	if !s.importArtifactMu.TryLock() {
		c.JSON(409, gin.H{"error": "素材处理中，请稍后转移"})
		return
	}
	defer s.importArtifactMu.Unlock()
	if transferCanceled(c.Request.Context(), ch) {
		result.Status = "canceled"
		result.Canceled = true
		c.JSON(200, result)
		return
	}
	// 防止恢复记录未收尾时新操作复用同一目标；恢复不发起新复制。
	pending, err := RecoverStorageTransfers(s.d.Store, s.d.DataDir, s.d.ExternalStorageDirs)
	if err != nil || pending > 0 {
		result.Status = "recovery_pending"
		result.RecoveryPending = true
		result.FailureCode = "recovery_required"
		c.JSON(200, result)
		return
	}
	if transferCanceled(c.Request.Context(), ch) {
		result.Status = "canceled"
		result.Canceled = true
		c.JSON(200, result)
		return
	}
	dst, err := openTransferTarget(body.Target, s.d.ExternalStorageDirs, true)
	if err != nil {
		c.JSON(400, gin.H{"error": "目标目录不可用或超出允许范围"})
		return
	}
	defer dst.Close()
	src, err := os.OpenRoot(s.d.DataDir)
	if err != nil {
		c.JSON(500, gin.H{"error": "源存储不可用"})
		return
	}
	defer src.Close()
	if err = noTransferSymlinks(src, body.Category); err != nil {
		c.JSON(400, gin.H{"error": "源目录不允许使用链接"})
		return
	}
	dir, err := src.Open(body.Category)
	if errors.Is(err, os.ErrNotExist) {
		if transferCanceled(c.Request.Context(), ch) {
			result.Status = "canceled"
			result.Canceled = true
		}
		c.JSON(200, result)
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "源分类不可用"})
		return
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		c.JSON(500, gin.H{"error": "读取源分类失败"})
		return
	}
	start := time.Now()
	sourceRoot, targetRoot := transferRootIdentity(src), transferRootIdentity(dst)
	for _, entry := range entries {
		if transferCanceled(c.Request.Context(), ch) {
			result.Canceled = true
			result.Status = "canceled"
			break
		}
		rel := filepath.Join(body.Category, entry.Name())
		unitErr := func() error {
			idBytes := make([]byte, 16)
			if _, err := rand.Read(idBytes); err != nil {
				return err
			}
			id := hex.EncodeToString(idBytes)
			u := transferUnit{Target: filepath.Clean(body.Target), SourceRoot: sourceRoot, TargetRoot: targetRoot,
				Rel: rel, Stage: filepath.Join(".ndc-transfer-"+id, "asset"), StageOwner: true, Directory: entry.IsDir()}
			lease := s.d.Store.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: filepath.Join(s.d.DataDir, rel)}, {Path: filepath.Join(body.Target, rel)}})
			defer lease.Release()
			var err error
			u.Files, u.Dirs, err = listTransferAsset(c.Request.Context(), ch, src, rel, u.Directory)
			if err != nil {
				return err
			}
			sources, err := s.d.Store.ListAllSources()
			if err != nil {
				return err
			}
			u.Updates = transferUpdates(sources, filepath.Join(s.d.DataDir, rel), filepath.Join(body.Target, rel), u.Directory)
			if err = s.d.Store.CreateStorageTransfer(id, u); err != nil {
				result.DBUpdateError = true
				return err
			}
			committed := false
			defer func() {
				jobs, e := s.d.Store.PendingStorageTransfers()
				if e != nil {
					result.RecoveryPending = true
					return
				}
				for _, j := range jobs {
					if j.ID == id {
						if j.State == "committed" {
							committed = true
						}
						if e = finishStorageTransfer(s.d.Store, src, dst, s.d.DataDir, j, u); e != nil {
							result.RecoveryPending = true
						}
					}
				}
				if !committed {
					return
				}
				if _, err := src.Lstat(u.Rel); errors.Is(err, os.ErrNotExist) {
					for _, f := range u.Files {
						result.FreedBytes += f.Size
					}
				}
			}()
			if s.d.TransferPhaseHook != nil {
				s.d.TransferPhaseHook("prepared", id)
			}
			if err = copyTransferUnit(c.Request.Context(), ch, src, dst, id, u, s.d.TransferFileHook, s.d.DataDir, s.d.TransferCopyFn); err != nil {
				return err
			}
			if transferCanceled(c.Request.Context(), ch) {
				return context.Canceled
			}
			if s.d.TransferPhaseHook != nil {
				s.d.TransferPhaseHook("copied", id)
			}
			if err = publishTransferUnit(dst, id, u); err != nil {
				return err
			}
			if s.d.TransferPhaseHook != nil {
				s.d.TransferPhaseHook("published", id)
			}
			if err = transferTargetMatches(c.Request.Context(), ch, dst, body.Target, id, u); err != nil {
				return err
			}
			s.transferCancelMu.Lock()
			if transferCanceled(c.Request.Context(), ch) {
				s.transferCancelMu.Unlock()
				return context.Canceled
			}
			updated, err := s.d.Store.CommitStorageTransfer(id, u.Updates)
			s.transferCancelMu.Unlock()
			if err != nil {
				result.DBUpdateError = true
				return err
			}
			committed = true
			if s.d.TransferPhaseHook != nil {
				s.d.TransferPhaseHook("committed", id)
			}
			result.UpdatedSources += updated
			result.TransferredFiles += len(u.Files)
			for _, f := range u.Files {
				result.TransferredBytes += f.Size
			}
			return nil
		}()
		if unitErr != nil {
			log.Printf("storage_transfer unit_failed category=%s recovery_pending=%t", body.Category, result.RecoveryPending)
			if errors.Is(unitErr, context.Canceled) || transferCanceled(c.Request.Context(), ch) {
				result.Status = "canceled"
				result.Canceled = true
				break
			}
			if len(result.FailedFiles) < 1000 {
				result.FailedFiles = append(result.FailedFiles, "资产转移未完成")
			} else {
				result.FailedFilesTruncated++
			}
			result.Status = "partial"
			if result.DBUpdateError {
				result.FailureCode = "database_update_failed"
				break
			} else {
				result.FailureCode = "asset_transfer_failed"
			}
		}
		if result.RecoveryPending {
			result.Status = "recovery_pending"
			break
		}
	}
	if len(entries) == 0 && transferCanceled(c.Request.Context(), ch) {
		result.Status = "canceled"
		result.Canceled = true
	}
	if result.RecoveryPending {
		result.Status = "recovery_pending"
		result.FailureCode = "recovery_required"
	}
	log.Printf("storage_transfer category=%s transferred=%d failed=%d failed_truncated=%d updated=%d db_error=%t recovery_pending=%t canceled=%t elapsed_ms=%d", body.Category, result.TransferredFiles, len(result.FailedFiles), result.FailedFilesTruncated, result.UpdatedSources, result.DBUpdateError, result.RecoveryPending, result.Canceled, time.Since(start).Milliseconds())
	c.JSON(http.StatusOK, result)
}
