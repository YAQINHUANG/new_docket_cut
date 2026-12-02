package api

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

const uploadStagingPrefix = ".uploading-"
const uploadStagingKind = "upload-staging"
const uploadPublicationPrefix = ".upload-ready-"

var errAmbiguousUploadSource = errors.New("uploaded file has no uniquely matching source")

type uploadPublication struct {
	ProjectID   int64  `json:"project_id"`
	FinalName   string `json:"final_name"`
	ContentHash string `json:"content_hash"`
	Generation  int64  `json:"generation,omitempty"`
	SourceKey   string `json:"source_key,omitempty"`
}

// RecoveredUpload 保留启动期已恢复文件的归属与凭据，直到导入可以安全接手。
type RecoveredUpload struct {
	sourceID     int64
	publication  uploadPublication
	stagedName   string
	receiptInfo  fs.FileInfo
	verifiedFile fs.FileInfo
}

func uploadExtensionAllowed(ext string) bool {
	switch ext {
	case ".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v", ".3gp":
		return true
	default:
		return false
	}
}

func isUploadStagingName(name string) bool {
	ext := filepath.Ext(name)
	number, ok := strings.CutPrefix(strings.TrimSuffix(name, ext), uploadStagingPrefix)
	return ok && uploadExtensionAllowed(ext) && canonicalStagingNumber(number, 32, false)
}

func (s *server) isStagedUploadPath(resolved string) bool {
	name := filepath.Base(resolved)
	_, isReceipt := uploadStageFromReceipt(strings.TrimSuffix(name, ".tmp"))
	if !isUploadStagingName(name) && !isReceipt {
		return false
	}
	uploads, err := filepath.Abs(filepath.Join(s.d.DataDir, "uploads"))
	if err != nil {
		return true
	}
	return store.SourcePathsOverlap(uploads, resolved)
}

func (s *server) isActiveUploadFile(info os.FileInfo) bool {
	matched := false
	s.activeUploadFiles.Range(func(_, entry any) bool {
		matched = os.SameFile(info, entry.(os.FileInfo))
		return !matched
	})
	return matched
}

func openUploadRoot(dataDir string) (*os.Root, error) {
	root, err := os.OpenRoot(filepath.Clean(dataDir))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return openTransferSubroot(root, "uploads")
}

// 上传仍在数据盘流式写入。只给刚由本任务创建的文件登记暂存归属。
func uploadStagingFileOps(root *os.Root, ops uploadFileOps, ext string, register func(*os.File, os.FileInfo)) uploadFileOps {
	create := ops.createTemp
	ops.createTemp = func(dir, _ string) (uploadTempFile, error) {
		temp, err := create(dir, uploadStagingPrefix+"*"+ext)
		file, ok := temp.(*os.File)
		if err != nil || !ok {
			return temp, err
		}
		name := filepath.Base(file.Name())
		info, err := file.Stat()
		atPath, pathErr := root.Lstat(name)
		if err != nil || pathErr != nil || !isUploadStagingName(name) || !atPath.Mode().IsRegular() || !os.SameFile(info, atPath) {
			return nil, errors.Join(errCleanupIdentity, err, pathErr, file.Close())
		}
		register(file, info)
		recordStagingOwnerAt(root, name, uploadStagingKind, name, info)
		return file, nil
	}
	return ops
}

func publishUploadedFile(root *os.Root, stagedName, finalName string, owned fs.FileInfo, file *os.File) (bool, error) {
	if file == nil || owned == nil || !isUploadStagingName(stagedName) {
		return false, errCleanupIdentity
	}
	opened, err := file.Stat()
	current, pathErr := root.Lstat(stagedName)
	if err != nil || pathErr != nil || !current.Mode().IsRegular() || !os.SameFile(owned, opened) || !os.SameFile(owned, current) {
		return false, errors.Join(errCleanupIdentity, err, pathErr)
	}
	parent, err := root.Open(".")
	if err != nil {
		return false, err
	}
	defer parent.Close()
	if err := moveImportArtifactAt(parent, stagedName, parent, finalName, owned); err != nil {
		return false, err
	}
	created, err := root.Lstat(finalName)
	if err != nil || !os.SameFile(owned, created) {
		return false, errors.Join(errCleanupIdentity, err)
	}
	clearUploadStagingOwner(file)
	return true, flushTransferDirectory(parent)
}

func uploadPublicationName(stagedName string) string {
	return uploadPublicationPrefix + strings.TrimPrefix(stagedName, uploadStagingPrefix) + ".json"
}

func uploadStageFromReceipt(name string) (string, bool) {
	suffix, ok := strings.CutPrefix(name, uploadPublicationPrefix)
	stagedName := uploadStagingPrefix + strings.TrimSuffix(suffix, ".json")
	return stagedName, ok && strings.HasSuffix(suffix, ".json") && isUploadStagingName(stagedName)
}

func validPublishedUploadName(name, ext string) bool {
	encoded, ok := strings.CutPrefix(strings.TrimSuffix(name, ext), "source-")
	return ok && filepath.Ext(name) == ext && len(encoded) == 26 &&
		strings.IndexFunc(encoded, func(c rune) bool {
			return !(c >= 'A' && c <= 'Z') && !(c >= '2' && c <= '7')
		}) < 0
}

func saveUploadPublication(root *os.Root, stagedName string, publication uploadPublication) (fs.FileInfo, error) {
	dest := uploadPublicationName(stagedName)
	temp := dest + ".tmp"
	if err := writeSyncedReceipt(root, temp, publication); err != nil {
		return nil, err
	}
	info, err := root.Lstat(temp)
	if err != nil {
		return nil, err
	}
	defer removeUploadPublication(root, temp, info)
	if err := publishReceipt(root, temp, dest); err != nil {
		return nil, err
	}
	return info, nil
}

func readUploadPublication(root *os.Root, stagedName string) (uploadPublication, fs.FileInfo, error) {
	file, info, err := openRegularFileInRoot(root, uploadPublicationName(stagedName))
	if err != nil {
		return uploadPublication{}, nil, err
	}
	defer file.Close()
	var publication uploadPublication
	raw, err := io.ReadAll(io.LimitReader(file, 1024))
	if err != nil {
		return uploadPublication{}, nil, err
	}
	if err := json.Unmarshal(raw, &publication); err != nil {
		return uploadPublication{}, nil, err
	}
	if publication.Generation == 0 {
		publication.Generation = 1 // RC1 早期凭据只用于首次导入。
	}
	digest, err := hex.DecodeString(publication.ContentHash)
	if err != nil || len(digest) != 32 || publication.ProjectID <= 0 || publication.Generation < 1 ||
		(publication.SourceKey != "" && publication.SourceKey != publication.FinalName) || !validPublishedUploadName(publication.FinalName, filepath.Ext(stagedName)) {
		return uploadPublication{}, nil, errCleanupIdentity
	}
	return publication, info, nil
}

func removeUploadPublication(root *os.Root, name string, info fs.FileInfo) {
	if current, err := root.Lstat(name); err == nil && info != nil && os.SameFile(info, current) {
		_ = root.Remove(name)
	}
}

// A resent file reuses a verified original from the same project. The caller
// holds importLifecycleMu through this check and creation of any new source.
func (s *server) reuseReceivedUpload(ctx context.Context, root *os.Root, projectID int64, stage, displayName, digest string) (*store.Source, error) {
	sources, err := s.d.Store.ListSources(projectID)
	if err != nil {
		return nil, err
	}
	owners := make(map[string]int64)
	pathReferences := make(map[string]int)
	for _, source := range sources {
		if source.UploadKey != "" {
			owners[source.UploadKey] = source.ID
		}
		if absolute, err := filepath.Abs(source.Path); err == nil {
			pathReferences[absolute]++
		}
	}
	ambiguous := false
	for _, candidate := range sources {
		if candidate.Status != "ready" && candidate.Status != "pending" && candidate.Status != "failed" {
			continue
		}
		if candidate.ContentHash != digest && (candidate.ContentHash != "" || candidate.DisplayName != displayName) {
			continue
		}
		name := filepath.Base(candidate.Path)
		if !validPublishedUploadName(name, filepath.Ext(name)) || !uploadExtensionAllowed(filepath.Ext(name)) {
			continue
		}
		owner := owners[name]
		if (candidate.UploadKey != "" && candidate.UploadKey != name) || (owner != 0 && owner != candidate.ID) {
			continue
		}
		current, alternate, err := uploadStoredPaths(s.d.DataDir, name)
		if err != nil || (candidate.Path != current && candidate.Path != alternate) {
			continue
		}
		file, info, err := openRegularFileInRoot(root, name)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) || errors.Is(err, errCleanupIdentity) {
				continue
			}
			return nil, err
		}
		observed, err := media.ContentHashFileContext(ctx, file)
		file.Close()
		if err != nil {
			return nil, err
		}
		atPath, err := root.Lstat(name)
		if observed != digest || err != nil || !os.SameFile(info, atPath) ||
			info.Size() != atPath.Size() || !info.ModTime().Equal(atPath.ModTime()) {
			continue
		}
		absolute, err := filepath.Abs(candidate.Path)
		if err != nil {
			return nil, err
		}
		if owner == 0 && pathReferences[absolute] != 1 {
			ambiguous = true
			continue
		}
		if candidate.Status == "failed" {
			generation, err := s.d.Store.GetSourceImportGeneration(candidate.ID)
			if err != nil {
				return nil, err
			}
			publication := uploadPublication{ProjectID: projectID, FinalName: name, ContentHash: digest, Generation: generation + 1, SourceKey: name}
			receipt, err := saveUploadPublication(root, stage, publication)
			if err != nil {
				return nil, err
			}
			if err := s.resumeRecoveredUpload(RecoveredUpload{
				sourceID: candidate.ID, publication: publication, stagedName: stage, receiptInfo: receipt, verifiedFile: info,
			}, generation); err != nil {
				return nil, err
			}
			candidate.Status = "pending"
		}
		return &candidate, nil
	}
	if ambiguous {
		return nil, errAmbiguousUploadSource
	}
	return nil, nil
}

func uploadStoredPaths(dataDir, name string) (path, alternate string, err error) {
	path = filepath.Join(dataDir, "uploads", name)
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	alternate = abs
	if dir, cwdErr := os.Getwd(); cwdErr == nil && path == abs {
		if relative, relErr := filepath.Rel(dir, abs); relErr == nil && filepath.IsLocal(relative) {
			alternate = relative
		}
	}
	return path, alternate, nil
}

// 恢复启动前已提交的上传文件。未通过内容核验或素材归属检查的文件一律保留。
func recoverUploadPublications(ctx context.Context, root *os.Root, dataDir string, st *store.Store, entries []fs.DirEntry) ([]RecoveredUpload, error) {
	type uploadFile struct {
		projectID int64
		name      string
	}
	type candidate struct {
		RecoveredUpload
		file       uploadFile
		status     string
		generation int64
	}
	var combined error
	var candidates []candidate
	sourceByFile := make(map[uploadFile]int64)
	ambiguous := make(map[uploadFile]bool)
	// 核对同一原片的所有凭据后再恢复或删除，防止不同代次的旧凭据分别指向两条素材。
	for _, entry := range entries {
		stagedName, ok := uploadStageFromReceipt(entry.Name())
		if !ok {
			continue
		}
		publication, receiptInfo, err := readUploadPublication(root, stagedName)
		if err != nil {
			combined = errors.Join(combined, err)
			continue
		}
		path, alternate, err := uploadStoredPaths(dataDir, publication.FinalName)
		if err != nil {
			combined = errors.Join(combined, err)
			continue
		}
		file := uploadFile{projectID: publication.ProjectID, name: publication.FinalName}
		sourceID, status, generation, err := st.FindUploadReceiptSource(publication.ProjectID, path, alternate,
			publication.ContentHash, publication.SourceKey, publication.Generation)
		if err != nil {
			ambiguous[file] = true
			if !errors.Is(err, store.ErrAmbiguousUploadReceipt) {
				combined = errors.Join(combined, err)
			}
			continue
		}
		if sourceID == 0 {
			continue
		}
		if previous := sourceByFile[file]; previous != 0 && previous != sourceID {
			ambiguous[file] = true
		}
		sourceByFile[file] = sourceID
		candidates = append(candidates, candidate{
			RecoveredUpload: RecoveredUpload{sourceID: sourceID, publication: publication, stagedName: stagedName, receiptInfo: receiptInfo},
			file:            file, status: status, generation: generation,
		})
	}
	var recovered []RecoveredUpload
	selected := make(map[int64]uploadPublication)
	for _, match := range candidates {
		publication := match.publication
		if ambiguous[match.file] || publication.Generation > match.generation {
			continue
		}
		receiptName := uploadPublicationName(match.stagedName)
		if publication.Generation < match.generation || (match.status != "pending" && match.status != "failed") {
			removeUploadPublication(root, receiptName, match.receiptInfo)
			continue
		}
		// 已找到唯一素材。旧凭据在核对文件后也使用同一归属，恢复接手时写入数据库。
		publication.SourceKey = publication.FinalName
		if previous, seen := selected[match.sourceID]; seen {
			// 只有另一份同代次凭据已核验并可接手时，才移除重复凭据。
			if previous == publication {
				removeUploadPublication(root, receiptName, match.receiptInfo)
			}
			continue
		}
		verified, err := recoverUploadFile(ctx, root, match.stagedName, publication)
		if err != nil {
			combined = errors.Join(combined, err)
			continue
		}
		selected[match.sourceID] = publication
		match.publication, match.verifiedFile = publication, verified
		recovered = append(recovered, match.RecoveredUpload)
	}
	return recovered, combined
}

// ResumeRecoveredUploads 在接收 HTTP 请求前恢复已完整接收的上传。
func (s *server) ResumeRecoveredUploads(uploads []RecoveredUpload) int {
	count := 0
	for _, upload := range uploads {
		if err := s.resumeRecoveredUpload(upload, upload.publication.Generation); err != nil {
			log.Printf("upload recovery: unable to resume source=%d (%T)", upload.sourceID, err)
			continue
		}
		count++
	}
	return count
}

func (s *server) resumeRecoveredUpload(upload RecoveredUpload, expectedGeneration int64) error {
	source, err := s.d.Store.GetSource(upload.sourceID)
	if err != nil {
		return err
	}
	path, alternate, err := uploadStoredPaths(s.d.DataDir, upload.publication.FinalName)
	if err != nil {
		return err
	}
	if source.ProjectID != upload.publication.ProjectID || (source.Path != path && source.Path != alternate) {
		return errCleanupIdentity
	}
	input, err := s.openDataImportInput(source.Path)
	if err != nil {
		return err
	}
	info, err := input.openedFile().Stat()
	if err != nil || !os.SameFile(info, upload.verifiedFile) || info.Size() != upload.verifiedFile.Size() ||
		!info.ModTime().Equal(upload.verifiedFile.ModTime()) {
		return errors.Join(errCleanupIdentity, err, input.close())
	}
	generation := upload.publication.Generation
	resumed, err := s.d.Store.ResumeUnpublishedUpload(source.ID, source.ProjectID, source.Path,
		upload.publication.SourceKey, upload.publication.ContentHash, expectedGeneration, generation)
	if err != nil || !resumed {
		return errors.Join(errCleanupIdentity, err, input.close())
	}
	source.Status = "pending"
	if err := s.scheduleReceivedUpload(source, input, upload.stagedName, upload.receiptInfo, upload.publication); err != nil {
		_, markErr := s.d.Store.FailPendingSourceImport(source.ID, source.ProjectID, generation)
		return errors.Join(err, markErr, input.close())
	}
	return nil
}

func (s *server) scheduleReceivedUpload(source *store.Source, input *importInput, stage string, receipt fs.FileInfo, publication uploadPublication) error {
	input.receivedContentHash = publication.ContentHash
	var verifiedDuration float64
	if source.ContentHash == publication.ContentHash {
		verifiedDuration = source.DurationSec
	}
	return s.scheduleImportTaskWithCleanup(source.ID, source.ProjectID, publication.Generation, verifiedDuration, input, nil, func(task *importTask) {
		s.processQueuedImportFromHandleTask(task, source, input, source.ProjectID)
		current, err := s.d.Store.GetSource(source.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return
		}
		if current != nil && (current.Status == "pending" || (current.Status == "failed" && s.shutdownCtx.Err() != nil)) {
			return
		}
		root, err := openUploadRoot(s.d.DataDir)
		if err == nil {
			defer root.Close()
			removeUploadPublication(root, uploadPublicationName(stage), receipt)
		}
	})
}

func recoverUploadFile(ctx context.Context, root *os.Root, stagedName string, publication uploadPublication) (fs.FileInfo, error) {
	file, info, err := openRegularFileInRoot(root, publication.FinalName)
	alreadyPublished := err == nil
	if errors.Is(err, os.ErrNotExist) {
		file, info, err = openRegularFileInRoot(root, stagedName)
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	hash, err := media.ContentHashFileContext(ctx, file)
	if err != nil || hash != publication.ContentHash {
		return nil, errors.Join(err, errCleanupIdentity)
	}
	if alreadyPublished {
		clearUploadStagingOwner(file)
		return info, nil
	}
	_, err = publishUploadedFile(root, stagedName, publication.FinalName, info, file)
	return info, err
}

func scanUploadStaging(ctx context.Context, dataRoot *os.Root, dataDir, absDataDir string, st *store.Store, maxAge time.Duration, now time.Time, recoverPublications bool, result *StagingCleanupResult) error {
	uploads, err := optionalStagingSubroot(dataRoot, "uploads")
	if err != nil || uploads == nil {
		return err
	}
	defer uploads.Close()
	entries, err := fs.ReadDir(uploads.FS(), ".")
	if err != nil {
		return err
	}
	var recoveryErr error
	if recoverPublications {
		result.RecoveredUploads, recoveryErr = recoverUploadPublications(ctx, uploads, dataDir, st, entries)
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			break
		}
		if name := entry.Name(); isUploadStagingName(name) {
			cleanupUploadStage(uploads, dataDir, absDataDir, name, st, maxAge, now, result)
		}
	}
	return recoveryErr
}

func cleanupUploadStage(uploads *os.Root, dataDir, absDataDir, name string, st *store.Store, maxAge time.Duration, now time.Time, result *StagingCleanupResult) {
	path := filepath.Join(absDataDir, "uploads", name)
	publication, receipt, err := readUploadPublication(uploads, name)
	var finalPath, finalAlternate string
	paths := []store.SourceCleanupPath{{Path: path}}
	if err == nil {
		finalPath, finalAlternate, err = uploadStoredPaths(dataDir, publication.FinalName)
		if err == nil {
			paths = append(paths, store.SourceCleanupPath{Path: finalPath})
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		result.Protected++
		return
	}
	lease := st.AcquireSourcePathWrite(paths)
	defer lease.Release()
	if receipt != nil {
		refs, err := countSourcePathReferences(st, finalPath, finalAlternate)
		if err != nil {
			result.Failed++
			return
		}
		if refs > 0 {
			result.Pending++
			return
		}
	}
	before := result.Removed
	cleanupStaleImportArtifact(uploads, name, path, uploadStagingKind, false, dataDir, st, maxAge, now, result)
	if receipt != nil && result.Removed > before {
		removeUploadPublication(uploads, uploadPublicationName(name), receipt)
	}
}
