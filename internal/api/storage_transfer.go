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
	Target    string                        `json:"target"`
	Rel       string                        `json:"rel"`
	Stage     string                        `json:"stage"`
	Directory bool                          `json:"directory"`
	Files     []transferFile                `json:"files"`
	Updates   []store.StorageTransferUpdate `json:"updates"`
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
func openTransferTarget(target string, allowed []string) (*os.Root, error) {
	if !filepath.IsAbs(target) {
		return nil, errors.New("target must be absolute")
	}
	for _, part := range strings.Split(filepath.ToSlash(target), "/") {
		if part == ".." {
			return nil, errors.New("target traversal rejected")
		}
	}
	target = filepath.Clean(target)
	for _, base := range allowed {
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
		root, err := openTransferSubroot(anchor, rel)
		anchor.Close()
		if err != nil {
			return nil, err
		}
		child, _ := filepath.Rel(base, target)
		result, err := openTransferSubroot(root, child)
		root.Close()
		return result, err
	}
	return nil, errors.New("target outside external storage roots")
}
func syncTransferDir(root *os.Root, rel string) error {
	f, err := root.Open(rel)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func hashTransferFile(root *os.Root, rel string) (transferFile, error) {
	return hashTransferFileContext(context.Background(), nil, root, rel)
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
func listTransferFiles(root *os.Root, rel string, directory bool) ([]transferFile, error) {
	return listTransferFilesContext(context.Background(), nil, root, rel, directory)
}
func listTransferFilesContext(ctx context.Context, ch <-chan struct{}, root *os.Root, rel string, directory bool) ([]transferFile, error) {
	if err := noTransferSymlinks(root, rel); err != nil {
		return nil, err
	}
	if !directory {
		f, err := hashTransferFileContext(ctx, ch, root, rel)
		return []transferFile{f}, err
	}
	var files []transferFile
	err := fs.WalkDir(root.FS(), filepath.ToSlash(rel), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("transfer directory contains symlink")
		}
		if d.IsDir() {
			return nil
		}
		f, err := hashTransferFileContext(ctx, ch, root, filepath.FromSlash(path))
		if err != nil {
			return err
		}
		f.Rel, err = filepath.Rel(rel, filepath.FromSlash(path))
		if err != nil {
			return err
		}
		files = append(files, f)
		return nil
	})
	return files, err
}
func transferAssetFile(base string, f transferFile, directory bool) string {
	if directory {
		return filepath.Join(base, f.Rel)
	}
	return base
}
func verifyTransferFiles(root *os.Root, base string, u transferUnit) error {
	for _, f := range u.Files {
		actual, err := hashTransferFile(root, transferAssetFile(base, f, u.Directory))
		if err != nil || actual.SHA != f.SHA || actual.Size != f.Size {
			return errors.New("transfer asset incomplete or changed")
		}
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
func copyTransferUnit(ctx context.Context, ch <-chan struct{}, src, dst *os.Root, u transferUnit, hook func(string), dataDir string, copier func(context.Context, <-chan struct{}, io.Writer, io.Reader) (int64, error)) error {
	if err := dst.Mkdir(filepath.Dir(u.Stage), 0o700); err != nil {
		return err
	}
	if u.Directory {
		if err := dst.Mkdir(u.Stage, 0o700); err != nil {
			return err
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
func publishTransferUnit(root *os.Root, id string, u transferUnit) error {
	if err := noTransferSymlinks(root, filepath.Dir(u.Rel)); err != nil {
		return err
	}
	if err := root.MkdirAll(filepath.Dir(u.Rel), 0o755); err != nil {
		return err
	}
	if u.Directory {
		marker, err := root.OpenFile(filepath.Join(u.Stage, transferMarker(id)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = marker.WriteString(id)
		if err == nil {
			err = marker.Sync()
		}
		closeErr := marker.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		if err = syncTransferDir(root, u.Stage); err != nil {
			return err
		}
		if err = publishTransferDirectory(root, u.Stage, u.Rel); err != nil {
			return err
		}
	} else {
		if err := root.Link(u.Stage, u.Rel); err != nil {
			return err
		}
	}
	return syncTransferDir(root, filepath.Dir(u.Rel))
}
func transferTargetMatches(root *os.Root, target string, u transferUnit) error {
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
	return verifyTransferFiles(root, u.Rel, u)
}

// finishStorageTransfer 不自动重做复制或覆盖目标。准备态只撤回本任务发布的目标；
// 提交态先核验完整目标，再释放没有任何 Source 引用且内容未变化的旧缓存。
func finishStorageTransfer(st *store.Store, src, dst *os.Root, dataDir string, j store.StorageTransferJob, u transferUnit) error {
	if j.State == "preparing" {
		ours := false
		if u.Directory {
			f, err := dst.Open(filepath.Join(u.Rel, transferMarker(j.ID)))
			if err == nil {
				b, e := io.ReadAll(io.LimitReader(f, 128))
				f.Close()
				ours = e == nil && string(b) == j.ID
			}
		} else {
			a, e1 := dst.Lstat(u.Stage)
			b, e2 := dst.Lstat(u.Rel)
			ours = e1 == nil && e2 == nil && os.SameFile(a, b)
		}
		if ours {
			if err := verifyTransferFiles(dst, u.Rel, u); err != nil {
				return err
			}
			refs, err := st.CountSourcesByPath(filepath.Join(u.Target, u.Rel))
			if err != nil || refs > 0 {
				return errors.New("transfer target referenced during recovery")
			}
			if u.Directory {
				// 不删除任务发布后加入的未知文件。
				files, err := listTransferFiles(dst, u.Rel, true)
				if err != nil || len(files) != len(u.Files)+1 {
					return errors.New("transfer target changed during recovery")
				}
				known := map[string]bool{transferMarker(j.ID): true}
				for _, f := range u.Files {
					known[f.Rel] = true
				}
				for _, f := range files {
					if !known[f.Rel] {
						return errors.New("unknown transfer target file")
					}
				}
			}
			if err := dst.RemoveAll(u.Rel); err != nil {
				return err
			}
		}
		if err := dst.RemoveAll(filepath.Dir(u.Stage)); err != nil {
			return err
		}
		return st.SetStorageTransferState(j.ID, "rolled_back")
	}
	if err := transferTargetMatches(dst, u.Target, u); err != nil {
		return err
	}
	refs, err := st.CountSourcesByPath(filepath.Join(dataDir, u.Rel))
	if err != nil {
		return err
	}
	if refs == 0 {
		_, err := src.Lstat(u.Rel)
		if err == nil {
			if err = verifyTransferFiles(src, u.Rel, u); err != nil {
				return err
			}
			if u.Directory {
				files, e := listTransferFiles(src, u.Rel, true)
				if e != nil || len(files) != len(u.Files) {
					return errors.New("old transfer directory changed")
				}
			}
			if err = src.RemoveAll(u.Rel); err != nil {
				return err
			}
			if err = syncTransferDir(src, filepath.Dir(u.Rel)); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err = dst.RemoveAll(filepath.Dir(u.Stage)); err != nil {
		return err
	}
	if u.Directory {
		if err = dst.Remove(filepath.Join(u.Rel, transferMarker(j.ID))); err != nil && !errors.Is(err, os.ErrNotExist) {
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
		dst, err := openTransferTarget(u.Target, external)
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
	if len(parts) < 2 || !transferCategory(parts[0]) {
		return false
	}
	for _, f := range u.Files {
		if u.Directory && !filepath.IsLocal(f.Rel) {
			return false
		}
	}
	return true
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
	if !filepath.IsAbs(body.Target) || isPathWithinDir(body.Target, s.d.DataDir) || len(s.d.ExternalStorageDirs) == 0 {
		c.JSON(400, gin.H{"error": "invalid transfer target or storage whitelist"})
		return
	}
	dst, err := openTransferTarget(body.Target, s.d.ExternalStorageDirs)
	if err != nil {
		c.JSON(400, gin.H{"error": "目标目录不可用或超出允许范围"})
		return
	}
	defer dst.Close()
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
			u := transferUnit{Target: filepath.Clean(body.Target), Rel: rel, Stage: filepath.Join(".ndc-transfer-"+id, "asset"), Directory: entry.IsDir()}
			lease := s.d.Store.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: filepath.Join(s.d.DataDir, rel)}, {Path: filepath.Join(body.Target, rel)}})
			defer lease.Release()
			var err error
			u.Files, err = listTransferFilesContext(c.Request.Context(), ch, src, rel, u.Directory)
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
			if err = copyTransferUnit(c.Request.Context(), ch, src, dst, u, s.d.TransferFileHook, s.d.DataDir, s.d.TransferCopyFn); err != nil {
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
			if err = transferTargetMatches(dst, body.Target, u); err != nil {
				return err
			}
			if transferCanceled(c.Request.Context(), ch) {
				return context.Canceled
			}
			updated, err := s.d.Store.CommitStorageTransfer(id, u.Updates)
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
			result.FailureCode = "asset_transfer_failed"
		}
		if result.RecoveryPending {
			result.Status = "recovery_pending"
			break
		}
	}
	if result.RecoveryPending {
		result.Status = "recovery_pending"
	}
	log.Printf("storage_transfer category=%s transferred=%d failed=%d failed_truncated=%d updated=%d db_error=%t recovery_pending=%t canceled=%t elapsed_ms=%d", body.Category, result.TransferredFiles, len(result.FailedFiles), result.FailedFilesTruncated, result.UpdatedSources, result.DBUpdateError, result.RecoveryPending, result.Canceled, time.Since(start).Milliseconds())
	c.JSON(http.StatusOK, result)
}
