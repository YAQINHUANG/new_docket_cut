package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

const (
	exportCompletionPrefix        = ".completed-"
	exportCompletionPendingPrefix = ".completing-"
	exportCompletionFailure       = "成片尚未登记。可在「已导出」中查看或清理保留的文件。"
	exportReservationKindPrefix   = "reserved-export/"
	exportFileAbsent              = "file_absent"
	exportFileChanged             = "file_changed"
	exportOwnershipUnverified     = "ownership_unverified"
	exportFileChangedMessage      = "成片已移走或更换，原记录和现有文件已保留。"
)

var errUnprovedExportCompletion = errors.New("invalid export completion receipt")

type exportCompletion struct {
	ProjectID   int64  `json:"project_id"`
	Fingerprint string `json:"fingerprint"`
	FinishedAt  string `json:"finished_at"`
}

type reservedExportOutput struct {
	parent *os.Root
	file   *os.File
	name   string
	info   fs.FileInfo
	store  *store.Store
}

func exportCompletionName(id int64) string {
	return fmt.Sprintf("%s%d.json", exportCompletionPrefix, id)
}

func exportCompletionPendingName(id int64) string {
	return fmt.Sprintf("%s%d.json", exportCompletionPendingPrefix, id)
}

func exportOutputKind(projectID int64) string {
	return fmt.Sprintf("export-output/%d", projectID)
}

func exportReservationKind(projectID int64, owner string) string {
	return fmt.Sprintf("%s%d/%s", exportReservationKindPrefix, projectID, owner)
}

func ownsExportOutput(root *os.Root, name string, info fs.FileInfo, row *store.Export) bool {
	kind := exportOutputKind(row.ProjectID)
	if row.OutputOwner != "" {
		kind = exportReservationKind(row.ProjectID, row.OutputOwner)
	}
	return hasStagingOwner(root, name, kind, info)
}

func (out *reservedExportOutput) release(keep bool) {
	defer out.parent.Close()
	defer out.file.Close()
	if keep {
		return
	}
	path := filepath.Join(out.parent.Name(), out.name)
	paths := []store.SourceCleanupPath{{Path: path}}
	lease := out.store.AcquireSourcePathWrite(paths)
	defer lease.Release()
	actual, err := out.parent.Lstat(out.name)
	if err != nil || !os.SameFile(out.info, actual) {
		return
	}
	if actual.Size() > 0 {
		refs, err := out.store.CheckSourcePathReferences(paths)
		if err != nil || refs > 0 {
			return
		}
	}
	if err := out.parent.Remove(out.name); err != nil {
		log.Printf("export: failed to remove reserved output (%T)", err)
	}
}

func (out *reservedExportOutput) completion(projectID int64) (exportCompletion, error) {
	if err := out.file.Sync(); err != nil {
		return exportCompletion{}, err
	}
	info, err := out.parent.Lstat(out.name)
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(out.info, info) || info.Size() == 0 {
		return exportCompletion{}, errors.Join(errCleanupIdentity, err)
	}
	hash, err := fingerprintCompletedOutput(out.file, info)
	if err != nil {
		return exportCompletion{}, err
	}
	return exportCompletion{ProjectID: projectID, Fingerprint: hash, FinishedAt: time.Now().UTC().Format(time.RFC3339)}, nil
}

// 仅在编码成功且成片已同步后留下可重放的凭据。重启不能用一个已有 MP4 推断任务成功。
func saveExportCompletion(root *os.Root, id int64, receipt exportCompletion) error {
	name := exportCompletionPendingName(id)
	if err := writeSyncedReceipt(root, name, receipt); err != nil {
		return err
	}
	if err := syncTransferDir(root, "."); err != nil {
		return err
	}
	return publishExportCompletion(root, id)
}

func writeSyncedReceipt(root *os.Root, name string, receipt any) error {
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(file).Encode(receipt)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

func publishExportCompletion(root *os.Root, id int64) error {
	return publishReceipt(root, exportCompletionPendingName(id), exportCompletionName(id))
}

func publishReceipt(root *os.Root, from, to string) error {
	expected, err := root.Lstat(from)
	if err != nil {
		return err
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := moveImportArtifactAt(dir, from, dir, to, expected); err != nil {
		return err
	}
	return flushTransferDirectory(dir)
}

func openRegularFileInRoot(root *os.Root, name string) (*os.File, fs.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errCleanupIdentity
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, nil, err
	}
	if opened, err := file.Stat(); err != nil || !os.SameFile(info, opened) {
		file.Close()
		return nil, nil, errors.Join(errCleanupIdentity, err)
	}
	return file, info, nil
}

// Verify the registered output on the opened file. Older rows without a
// fingerprint continue to use the legacy ownership check.
func openRegisteredExport(root *os.Root, row *store.Export) (*os.File, fs.FileInfo, string) {
	name, ok := exportStoredFilename(row.File)
	if !ok {
		return nil, nil, exportFileChanged
	}
	if root == nil {
		return nil, nil, exportFileAbsent
	}
	file, info, err := openRegularFileInRoot(root, name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, exportFileAbsent
	}
	if err != nil {
		return nil, nil, exportFileChanged
	}
	if row.OutputFingerprint == "" {
		if ownsExportOutput(root, name, info, row) {
			return file, info, ""
		}
		if row.OutputOwner == "" {
			return file, info, exportOwnershipUnverified
		}
		file.Close()
		return nil, nil, exportFileChanged
	}
	quick, _ := exportFingerprintDigests(row.OutputFingerprint)
	if !matchesQuickFingerprint(file, info, quick) {
		file.Close()
		return nil, nil, exportFileChanged
	}
	return file, info, ""
}

func matchesQuickFingerprint(file *os.File, info fs.FileInfo, fingerprint string) bool {
	matching, _ := checkQuickFingerprint(file, info, fingerprint)
	return matching
}

func checkQuickFingerprint(file *os.File, info fs.FileInfo, fingerprint string) (bool, error) {
	hash, err := media.QuickHashFile(file)
	current, statErr := file.Stat()
	if err := errors.Join(err, statErr); err != nil {
		return false, err
	}
	if !sameUnchangedExportFile(info, current) {
		return false, errCleanupIdentity
	}
	return hash == fingerprint, nil
}

func sameUnchangedExportFile(before, after fs.FileInfo) bool {
	return os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()) &&
		cleanupFileIdentity(before) == cleanupFileIdentity(after)
}

func exportFingerprintDigests(value string) (quick, content string) {
	if stored, ok := strings.CutPrefix(value, "sha256:"); ok {
		quick, content, _ = strings.Cut(stored, ":")
		if !validExportDigest(quick) || !validExportDigest(content) {
			return "", ""
		}
		return quick, content
	}
	if validExportDigest(value) {
		return value, ""
	}
	return "", ""
}

func validExportDigest(value string) bool {
	_, err := hex.DecodeString(value)
	return len(value) == 64 && err == nil
}

func fingerprintCompletedOutput(file *os.File, info fs.FileInfo) (string, error) {
	quick, err := media.QuickHashFile(file)
	if err != nil {
		return "", err
	}
	content, err := media.ContentHashFile(file)
	current, statErr := file.Stat()
	if err != nil || statErr != nil || !sameUnchangedExportFile(info, current) {
		return "", errors.Join(errCleanupIdentity, err, statErr)
	}
	return "sha256:" + quick + ":" + content, nil
}

func matchesExportContent(ctx context.Context, file *os.File, info fs.FileInfo, expected string) bool {
	hash, err := media.ContentHashFileContext(ctx, file)
	current, statErr := file.Stat()
	return err == nil && statErr == nil && hash == expected && sameUnchangedExportFile(info, current)
}

type exportPlaybackProof struct {
	content string
	info    fs.FileInfo
}

// Only playback reuses a proof for the same unchanged file. A destructive
// operation always verifies the entire output against the stored digest.
func (s *server) verifyExportPlayback(ctx context.Context, file *os.File, info fs.FileInfo, row *store.Export) bool {
	_, content := exportFingerprintDigests(row.OutputFingerprint)
	if content == "" {
		return true
	}
	reusable := cleanupFileIdentity(info) != ""
	if reusable {
		if cached, ok := s.exportPlaybackProofs.Load(row.ID); ok {
			proof := cached.(exportPlaybackProof)
			if proof.content == content && sameUnchangedExportFile(proof.info, info) {
				return true
			}
		}
	}
	if !matchesExportContent(ctx, file, info, content) {
		return false
	}
	if reusable {
		s.exportPlaybackProofs.Store(row.ID, exportPlaybackProof{content: content, info: info})
	}
	return true
}

func readExportCompletion(root *os.Root, id int64) (exportCompletion, string, fs.FileInfo, error) {
	name := exportCompletionName(id)
	marker, markerInfo, err := openRegularFileInRoot(root, name)
	if errors.Is(err, os.ErrNotExist) {
		name = exportCompletionPendingName(id)
		marker, markerInfo, err = openRegularFileInRoot(root, name)
	}
	if err != nil {
		return exportCompletion{}, name, nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(marker, 4096))
	marker.Close()
	if err != nil {
		return exportCompletion{}, name, markerInfo, err
	}
	var receipt exportCompletion
	if err := json.Unmarshal(raw, &receipt); err != nil || receipt.ProjectID <= 0 {
		return exportCompletion{}, name, markerInfo, errUnprovedExportCompletion
	}
	if quick, _ := exportFingerprintDigests(receipt.Fingerprint); quick == "" {
		return exportCompletion{}, name, markerInfo, errUnprovedExportCompletion
	}
	if _, err := time.Parse(time.RFC3339, receipt.FinishedAt); err != nil {
		return exportCompletion{}, name, markerInfo, errUnprovedExportCompletion
	}
	return receipt, name, markerInfo, nil
}

func removeExportCompletion(root *os.Root, name string, info fs.FileInfo) {
	if actual, err := root.Lstat(name); err == nil && os.SameFile(info, actual) {
		if err := root.Remove(name); err != nil {
			log.Printf("export: unable to clear completion receipt (%T)", err)
		}
	}
}

func registerExportCompletion(st *store.Store, root *os.Root, id, projectID int64) (*store.Export, bool, error) {
	receipt, name, markerInfo, err := readExportCompletion(root, id)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if projectID != 0 && receipt.ProjectID != projectID {
		return nil, false, errCleanupIdentity
	}
	row, err := st.GetExport(id)
	if err != nil || row == nil || row.ProjectID != receipt.ProjectID {
		return nil, false, err
	}
	url := exportPlaybackURL(id)
	if row.Status == "done" && row.File == url {
		removeExportCompletion(root, name, markerInfo)
		return row, false, nil
	}
	if !exportMayNeedRegistration(row) {
		return nil, false, nil
	}
	if matching, err := exportCompletionMatchesOutput(root, filepath.Base(url), receipt); err != nil || !matching {
		return nil, false, errors.Join(errCleanupIdentity, err)
	}
	if name == exportCompletionPendingName(id) {
		if err := publishExportCompletion(root, id); err != nil {
			return nil, false, err
		}
		name = exportCompletionName(id)
	}
	updated, err := st.RegisterCompletedExport(id, receipt.ProjectID, url, receipt.FinishedAt, receipt.Fingerprint)
	if err != nil || !updated {
		return nil, false, err
	}
	row.File, row.Status, row.Progress, row.FinishedAt = url, "done", 1, receipt.FinishedAt
	row.ErrorCode, row.LastError = "", ""
	row.OutputFingerprint = receipt.Fingerprint
	removeExportCompletion(root, name, markerInfo)
	return row, true, nil
}

func exportCompletionMatchesOutput(root *os.Root, name string, receipt exportCompletion) (bool, error) {
	output, info, err := openRegularFileInRoot(root, name)
	if err != nil {
		return false, err
	}
	defer output.Close()
	quick, content := exportFingerprintDigests(receipt.Fingerprint)
	if info.Size() == 0 {
		return false, nil
	}
	if content != "" {
		hash, err := media.ContentHashFile(output)
		current, statErr := output.Stat()
		if err := errors.Join(err, statErr); err != nil {
			return false, err
		}
		if !sameUnchangedExportFile(info, current) {
			return false, errCleanupIdentity
		}
		if hash != content {
			return false, nil
		}
	}
	return checkQuickFingerprint(output, info, quick)
}

func exportMayNeedRegistration(row *store.Export) bool {
	return row.File == "" && (row.Status == "running" ||
		(row.Status == "failed" && (row.ErrorCode == ExportErrInterrupted || row.ErrorCode == ExportErrRegistration)))
}

type unregisteredExportInspection struct {
	outcome     string
	reason      string
	fileInfo    fs.FileInfo
	receiptName string
	receiptInfo fs.FileInfo
}

// A recoverable file stays available for registration. A damaged or incomplete
// file can only be removed after verifying the separate reservation ownership.
func inspectUnregisteredExport(root *os.Root, row *store.Export) unregisteredExportInspection {
	if row.File != "" || (row.Status != "failed" && row.Status != "cancelled") {
		return unregisteredExportInspection{outcome: "protected", reason: "identity_unconfirmed"}
	}
	name := filepath.Base(exportPlaybackURL(row.ID))
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return unregisteredExportInspection{outcome: "missing", reason: "no_file"}
	}
	if err != nil || !info.Mode().IsRegular() || !ownsExportOutput(root, name, info, row) {
		return unregisteredExportInspection{outcome: "protected", reason: "identity_unconfirmed"}
	}
	receipt, markerName, markerInfo, err := readExportCompletion(root, row.ID)
	if err == nil {
		matching, checkErr := exportCompletionMatchesOutput(root, name, receipt)
		if receipt.ProjectID != row.ProjectID || checkErr != nil || (matching && exportMayNeedRegistration(row)) {
			return unregisteredExportInspection{outcome: "pending", reason: "completion_unconfirmed"}
		}
		// A completion receipt proves what we finished writing. A later
		// valid-sized replacement is the user's file, even on the same inode.
		// Fewer than eight bytes cannot contain even one MP4 box header.
		if !matching && info.Size() >= 8 {
			return unregisteredExportInspection{outcome: "protected", reason: exportFileChanged}
		}
	} else if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errUnprovedExportCompletion) {
		return unregisteredExportInspection{outcome: "pending", reason: "completion_unconfirmed"}
	}
	return unregisteredExportInspection{fileInfo: info, receiptName: markerName, receiptInfo: markerInfo}
}

func (s *server) isExportBrowseDir(dir string) bool {
	expected, err := filepath.Abs(filepath.Join(s.d.DataDir, "export"))
	if err != nil {
		return false
	}
	if dir == resolveExistingPrefix(expected) {
		return true
	}
	exportDir, err := os.Stat(expected)
	if err != nil {
		return false
	}
	candidate, err := os.Stat(dir)
	return err == nil && candidate.IsDir() && os.SameFile(exportDir, candidate)
}

func (s *server) hideUnregisteredExport(name string) bool {
	if strings.HasPrefix(name, exportCompletionPrefix) || strings.HasPrefix(name, exportCompletionPendingPrefix) {
		return true
	}
	id, err := strconv.ParseInt(strings.TrimSuffix(name, ".mp4"), 10, 64)
	if err != nil || id <= 0 || name != filepath.Base(exportPlaybackURL(id)) {
		return false
	}
	if s.d.Store == nil {
		return true
	}
	row, err := s.d.Store.GetExport(id)
	return err != nil || (row != nil && row.File == "")
}

// RecoverCompletedExports 必须先于将运行中任务标记为中断的启动恢复执行。
func RecoverCompletedExports(st *store.Store, dataDir string) (int, error) {
	root, err := openExportRoot(dataDir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return 0, err
	}
	var count int
	var failed error
	seen := make(map[int64]bool)
	for _, entry := range entries {
		number, ok := strings.CutPrefix(entry.Name(), exportCompletionPrefix)
		if !ok {
			number, ok = strings.CutPrefix(entry.Name(), exportCompletionPendingPrefix)
			if !ok {
				continue
			}
		}
		id, err := strconv.ParseInt(strings.TrimSuffix(number, ".json"), 10, 64)
		if err != nil || id <= 0 || seen[id] ||
			(entry.Name() != exportCompletionName(id) && entry.Name() != exportCompletionPendingName(id)) {
			continue
		}
		seen[id] = true
		_, updated, err := registerExportCompletion(st, root, id, 0)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("export %d: %w", id, err))
		}
		if updated {
			count++
		}
	}
	return count, failed
}

func (s *server) completeExport(output *reservedExportOutput, id int64, receipt exportCompletion) error {
	s.exportFileMu.Lock()
	defer s.exportFileMu.Unlock()
	if err := saveExportCompletion(output.parent, id, receipt); err != nil {
		return err
	}
	if s.replayCompletedExport(output.parent, id, receipt.ProjectID) == nil {
		s.mu.Lock()
		if current := s.exports[receipt.ProjectID]; current != nil && current.ExportID == id {
			current.ETA = "成片已生成，等待保存记录"
		}
		s.mu.Unlock()
	}
	return nil
}

// replayCompletedExport 在 exportFileMu 内调用，使 HTTP 轮询和历史列表可以重试登记。
func (s *server) replayCompletedExport(root *os.Root, id, projectID int64) *store.Export {
	row, updated, err := registerExportCompletion(s.d.Store, root, id, projectID)
	if err != nil {
		log.Printf("export %d: completion registration deferred (%T)", id, err)
		return nil
	}
	if !updated {
		return row
	}
	s.mu.Lock()
	if current := s.exports[projectID]; current != nil && current.ExportID == id {
		state := expStateFromExport(row)
		s.exports[projectID] = &state
	}
	s.mu.Unlock()
	s.pubExportProgress(projectID, id, "done", 1, "", row.RetryCount, "", "")
	return row
}
