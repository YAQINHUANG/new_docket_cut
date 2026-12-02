package api

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"syscall"

	"github.com/gin-gonic/gin"

	"videoeditor/internal/store"
)

type exportDeleteTarget struct {
	ID   int64  `json:"id"`
	File string `json:"file"`
}

type confirmExportDeletion struct {
	Confirm bool    `json:"confirm"`
	File    *string `json:"file"`
}

func (s *server) deleteExportHandler(c *gin.Context) {
	id := pathIDFromParam(c, "eid")
	s.exportFileMu.Lock()
	defer s.exportFileMu.Unlock()
	row, err := s.d.Store.GetExport(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("read export", err)})
		return
	}
	var pid int64
	if row != nil {
		pid = row.ProjectID
	} else {
		receipt, err := s.d.Store.GetExportDeletion(id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("read export deletion", err)})
			return
		}
		if receipt != nil {
			pid = receipt.ProjectID
		}
	}
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "export not found"})
		return
	}
	var confirmation confirmExportDeletion
	if c.ShouldBindJSON(&confirmation) != nil || !confirmation.Confirm || confirmation.File == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请明确确认成片及文件后再永久删除"})
		return
	}
	result := s.deleteConfirmedExport(pid, exportDeleteTarget{ID: id, File: *confirmation.File})
	c.JSON(http.StatusOK, gin.H{"results": []store.ExportDeletion{result}})
}

func (s *server) deleteAllExportsHandler(c *gin.Context) {
	pid := pathID(c)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	var body struct {
		Confirm bool                 `json:"confirm"`
		Targets []exportDeleteTarget `json:"targets"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if c.ShouldBindJSON(&body) != nil || !body.Confirm || len(body.Targets) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请确认要永久删除的明确成片列表"})
		return
	}
	seen := make(map[int64]bool, len(body.Targets))
	for _, target := range body.Targets {
		if target.ID <= 0 || seen[target.ID] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "成片列表无效"})
			return
		}
		seen[target.ID] = true
	}
	s.exportFileMu.Lock()
	defer s.exportFileMu.Unlock()
	results := make([]store.ExportDeletion, 0, len(body.Targets))
	for _, target := range body.Targets {
		if c.Request.Context().Err() != nil {
			break
		}
		results = append(results, s.deleteConfirmedExport(pid, target))
	}
	c.JSON(http.StatusOK, gin.H{"results": results})
}

// deleteConfirmedExport runs with exportFileMu held and uses the same identity-bound
// cleanup primitive and source-path lease as storage cleanup.
func (s *server) deleteConfirmedExport(pid int64, target exportDeleteTarget) store.ExportDeletion {
	result := store.ExportDeletion{ExportID: target.ID, ProjectID: pid, File: target.File, Outcome: "failed"}
	prior, err := s.d.Store.GetExportDeletion(target.ID)
	if err != nil {
		return exportDeletionResult(result, "failed", "receipt_read")
	}
	confirmedPrior := prior != nil && prior.ProjectID == pid && prior.File == target.File
	if confirmedPrior && prior.Outcome == "deleted" {
		return *prior
	}
	row, err := s.d.Store.GetExport(target.ID)
	if err != nil {
		return exportDeletionResult(result, "failed", "record_read")
	}
	if row == nil || row.ProjectID != pid || row.File != target.File {
		return exportDeletionResult(result, "protected", "target_changed")
	}
	save := func(state, reason string) store.ExportDeletion {
		result = exportDeletionResult(result, state, reason)
		if err := s.d.Store.SaveExportDeletion(result); err != nil {
			log.Printf("export deletion %d: persist %s: %v", target.ID, state, err)
			return exportDeletionResult(result, "failed", "receipt_write")
		}
		return result
	}
	s.exportMu.Lock()
	active := s.exportCancelChs[target.ID] != nil
	s.exportMu.Unlock()
	if row.Status == "running" || active {
		return save("protected", "active_export")
	}
	file := target.File
	var discardedReceipt string
	var discardedReceiptInfo fs.FileInfo
	var inspectedFile fs.FileInfo
	var exportRoot *os.Root
	var contentDigest string
	var quickDigest string
	if target.File == "" {
		exportRoot, err = openExportRoot(s.d.DataDir)
		if errors.Is(err, os.ErrNotExist) {
			return save("missing", "no_file")
		}
		if err != nil {
			return save("protected", "identity_unconfirmed")
		}
		defer exportRoot.Close()
		if completed := s.replayCompletedExport(exportRoot, target.ID, pid); completed != nil && completed.File != "" {
			return exportDeletionResult(result, "protected", "target_changed")
		}
		inspection := inspectUnregisteredExport(exportRoot, row)
		if inspection.outcome != "" {
			if inspection.outcome == "pending" {
				return exportDeletionResult(result, inspection.outcome, inspection.reason)
			}
			if confirmedPrior && prior.Outcome == "pending" {
				return *prior
			}
			return save(inspection.outcome, inspection.reason)
		}
		discardedReceipt, discardedReceiptInfo = inspection.receiptName, inspection.receiptInfo
		inspectedFile = inspection.fileInfo
		file = exportPlaybackURL(target.ID)
	} else if row.Status != "done" {
		return save("protected", "identity_unconfirmed")
	}
	name, ok := exportStoredFilename(file)
	if !ok {
		return save("protected", "identity_unconfirmed")
	}
	abs, err := cleanupPathAbsolute(filepath.Join(s.d.DataDir, "export", name), s.d.DataDir, nil)
	if err != nil {
		return save("protected", "identity_unconfirmed")
	}
	lease := s.d.Store.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: abs}})
	defer lease.Release()
	parent, err := openCleanupParent(abs)
	if err != nil {
		if confirmedPrior && prior.Outcome == "pending" {
			return *prior
		}
		if errors.Is(err, os.ErrNotExist) {
			return save("missing", exportFileAbsent)
		}
		return save("protected", "identity_unconfirmed")
	}
	defer parent.Close()
	info, err := parent.Lstat(name)
	if confirmedPrior && prior.Outcome == "pending" &&
		(err != nil || prior.Identity == "" || cleanupFileIdentity(info) != prior.Identity) {
		return *prior
	}
	if errors.Is(err, os.ErrNotExist) {
		return save("missing", exportFileAbsent)
	}
	if err != nil || !info.Mode().IsRegular() {
		if target.File != "" {
			return save("protected", exportFileChanged)
		}
		return save("protected", "identity_unconfirmed")
	}
	if target.File == "" {
		if !os.SameFile(inspectedFile, info) || cleanupFileIdentity(inspectedFile) != cleanupFileIdentity(info) || !ownsExportOutput(parent, name, info, row) {
			return save("protected", "identity_unconfirmed")
		}
	} else {
		output, verified, issue := openRegisteredExport(parent, row)
		if output != nil {
			defer output.Close()
		}
		if issue != "" {
			return save("protected", issue)
		}
		if !os.SameFile(info, verified) || cleanupFileIdentity(info) != cleanupFileIdentity(verified) {
			return save("protected", exportFileChanged)
		}
		quickDigest, contentDigest = exportFingerprintDigests(row.OutputFingerprint)
		if contentDigest == "" {
			return save("protected", exportOwnershipUnverified)
		}
		if !matchesExportContent(context.Background(), output, verified, contentDigest) {
			return save("protected", exportFileChanged)
		}
	}
	result.Identity = cleanupFileIdentity(info)
	if result.Identity == "" {
		return save("protected", "identity_unconfirmed")
	}
	referenced, err := s.exportPathReferenced(file, store.SourceCleanupPath{Path: abs, VerifiedFile: info,
		VerifiedQuickHash: quickDigest, VerifiedContentHash: contentDigest}, target.ID)
	if errors.Is(err, store.ErrSourceReferencesUnavailable) {
		return save("protected", "references_unavailable")
	}
	if err != nil {
		return save("failed", "reference_query")
	}
	if referenced {
		return save("protected", "shared_reference")
	}
	if pending, err := pendingTransferProtectsPath(s.d.Store, s.d.DataDir, abs); err != nil {
		return save("failed", "reference_query")
	} else if pending {
		return save("pending", "transfer_recovery")
	}
	if pending := save("pending", "completion_unconfirmed"); pending.Outcome != "pending" {
		return pending
	}

	var removeErr error
	if s.removeExportForDeletion != nil {
		removeErr = s.removeExportForDeletion(parent, name, info)
	} else {
		removeErr = removeCleanupEntry(parent, name, info, contentDigest)
	}
	manualStorage := errors.Is(removeErr, errCleanupUnsupported) || errors.Is(removeErr, errCleanupIdentity) ||
		errors.Is(removeErr, errCleanupStorage) || errors.Is(removeErr, os.ErrPermission) ||
		errors.Is(removeErr, syscall.EBUSY) || errors.Is(removeErr, syscall.EROFS)
	if manualStorage && !errors.Is(removeErr, errCleanupQuarantined) && contentDigest != "" {
		// A share can cache a pre-rename timestamp after restoring a name.
		// Verify the current named file using metadata from its open handle.
		if current := verifiedManualExportFile(parent, name, contentDigest); current != nil {
			result.Identity = cleanupFileIdentity(current)
			return save("protected", "manual_cleanup_storage")
		}
		return save("protected", exportFileChanged)
	}
	switch err := removeErr; {
	case errors.Is(err, errCleanupQuarantined):
		return save("pending", "isolation_recovery")
	case errors.Is(err, errCleanupIdentity), errors.Is(err, errCleanupUnsupported), errors.Is(err, errCleanupStorage):
		return save("protected", "identity_unconfirmed")
	case err != nil:
		log.Printf("export deletion %d failed: %v", target.ID, err)
		return save("failed", "remove_failed")
	}
	if err := s.d.Store.FinishExportDeletion(result); err != nil {
		log.Printf("export deletion %d: finish: %v", target.ID, err)
		return result
	}
	if discardedReceiptInfo != nil {
		removeExportCompletion(exportRoot, discardedReceipt, discardedReceiptInfo)
	}
	s.exportPlaybackProofs.Delete(target.ID)
	s.mu.Lock()
	if latest := s.exports[pid]; latest != nil && latest.ExportID == target.ID {
		delete(s.exports, pid)
	}
	s.mu.Unlock()
	return exportDeletionResult(result, "deleted", "")
}

func (s *server) exportPathReferenced(file string, path store.SourceCleanupPath, id int64) (bool, error) {
	referenced, err := s.d.Store.ExportFileReferencedExcept(file, id)
	if err != nil || referenced {
		return referenced, err
	}
	refs, err := s.d.Store.CheckSourcePathReferences([]store.SourceCleanupPath{path})
	return refs > 0, err
}

// A manual instruction is only valid while the registered bytes remain there
// and no project needs that file as a source.
func (s *server) currentExportDeletion(root *os.Root, row *store.Export, prior store.ExportDeletion) store.ExportDeletion {
	if prior.Reason != "manual_cleanup_storage" {
		return exportDeletionResult(prior, prior.Outcome, prior.Reason)
	}
	if root == nil || row == nil || row.Status != "done" || row.File != prior.File || row.OutputFingerprint == "" {
		return exportDeletionResult(prior, "protected", "identity_unconfirmed")
	}
	name, ok := exportStoredFilename(row.File)
	if !ok {
		return exportDeletionResult(prior, "protected", "identity_unconfirmed")
	}
	path := filepath.Join(root.Name(), name)
	lease := s.d.Store.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: path}})
	defer lease.Release()
	quick, content := exportFingerprintDigests(row.OutputFingerprint)
	if content == "" {
		return exportDeletionResult(prior, "protected", exportOwnershipUnverified)
	}
	file, info, err := openRegularFileInRoot(root, name)
	if errors.Is(err, os.ErrNotExist) {
		return exportDeletionResult(prior, "missing", exportFileAbsent)
	}
	if err != nil {
		return exportDeletionResult(prior, "protected", exportFileChanged)
	}
	defer file.Close()
	if prior.Identity == "" || cleanupFileIdentity(info) != prior.Identity {
		if !matchesQuickFingerprint(file, info, quick) || !s.verifyExportPlayback(context.Background(), file, info, row) {
			return exportDeletionResult(prior, "protected", exportFileChanged)
		}
	}
	current, err := root.Lstat(name)
	if err != nil || !sameUnchangedExportFile(info, current) {
		return exportDeletionResult(prior, "protected", exportFileChanged)
	}
	referenced, err := s.exportPathReferenced(row.File, store.SourceCleanupPath{Path: path, VerifiedFile: info,
		VerifiedQuickHash: quick, VerifiedContentHash: content}, row.ID)
	if errors.Is(err, store.ErrSourceReferencesUnavailable) {
		return exportDeletionResult(prior, "protected", "references_unavailable")
	}
	if err != nil {
		return exportDeletionResult(prior, "protected", "reference_query")
	}
	if referenced {
		return exportDeletionResult(prior, "protected", "shared_reference")
	}
	if pending, err := pendingTransferProtectsPath(s.d.Store, s.d.DataDir, path); err != nil || pending {
		return exportDeletionResult(prior, "protected", "transfer_recovery")
	}
	return exportDeletionResult(prior, prior.Outcome, prior.Reason)
}

func verifiedManualExportFile(root *os.Root, name, fingerprint string) fs.FileInfo {
	file, _, err := openRegularFileInRoot(root, name)
	if err != nil {
		return nil
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil || !matchesExportContent(context.Background(), file, before, fingerprint) {
		return nil
	}
	current, err := root.Lstat(name)
	if err != nil || !sameUnchangedExportFile(before, current) {
		return nil
	}
	return current
}

func exportDeletionResult(result store.ExportDeletion, outcome, reason string) store.ExportDeletion {
	result.Outcome, result.Reason = outcome, reason
	result.RelativePath = ""
	if reason == "manual_cleanup_storage" {
		file := result.File
		if file == "" {
			file = exportPlaybackURL(result.ExportID)
		}
		if name, ok := exportStoredFilename(file); ok {
			result.RelativePath = "export/" + name
		}
	}
	return result
}
