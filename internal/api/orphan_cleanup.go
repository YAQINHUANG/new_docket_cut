package api

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"

	"videoeditor/internal/store"
)

func (s *server) deleteOrphanSourceHandler(c *gin.Context) {
	pid, sid := pathID(c), pathIDFromParam(c, "sid")
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.importLifecycleMu.Lock()
	defer s.importLifecycleMu.Unlock()
	src, err := s.d.Store.GetSource(sid)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("read orphan source", err)})
		return
	}
	prior, receiptErr := s.d.Store.GetOrphanCleanupReceipt(sid)
	if receiptErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("read orphan cleanup", receiptErr)})
		return
	}
	if (err != nil || src.ProjectID != pid) && (prior == nil || prior.ProjectID != pid || prior.Outcome != "deleted") {
		c.JSON(http.StatusNotFound, gin.H{"error": "source not found"})
		return
	}
	var confirm struct {
		Confirm bool    `json:"confirm"`
		Path    *string `json:"path"`
	}
	if c.ShouldBindJSON(&confirm) != nil || !confirm.Confirm || confirm.Path == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请确认永久清理的素材"})
		return
	}
	if (src != nil && src.Path != *confirm.Path) || (src == nil && prior.Path != *confirm.Path) {
		c.JSON(http.StatusOK, orphanCleanupResponse(store.OrphanCleanupReceipt{Outcome: "protected", Reason: "target_changed"}))
		return
	}
	if src == nil {
		c.JSON(http.StatusOK, orphanCleanupResponse(*prior))
		return
	}
	s.refreshSessionLock(c, pid)
	registry := s.importTaskRegistry()
	registry.mu.Lock()
	importing := len(registry.bySource[sid]) > 0
	registry.mu.Unlock()
	result, err := s.d.Store.CleanOrphanSource(*src, func(current store.Source) (store.OrphanCleanupReceipt, error) {
		if prior != nil && prior.Path == current.Path && prior.Outcome == "pending" && prior.Reason != "transfer_recovery" {
			return *prior, nil
		}
		if importing {
			result := store.OrphanCleanupReceipt{ProjectID: pid, SourceID: sid, Path: current.Path, Outcome: "protected", Reason: "active_import"}
			return result, s.d.Store.SaveOrphanCleanupReceipt(result)
		}
		return s.cleanConfirmedOrphan(current)
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		c.JSON(http.StatusNotFound, gin.H{"error": "source not found"})
	case errors.Is(err, store.ErrSourceReferencedByHistory):
		c.JSON(http.StatusConflict, gin.H{"error": "素材仍可从撤销或重做中恢复，已保留"})
	case errors.Is(err, store.ErrSourceReferencedByClip), errors.Is(err, store.ErrOrphanChanged):
		c.JSON(http.StatusConflict, gin.H{"error": "素材仍被引用或已改变，已保留"})
	case err != nil:
		if result.Outcome == "deleted" {
			// Bytes are gone but the record transaction failed. The persisted pending
			// receipt remains authoritative across refresh and restart.
			log.Printf("orphan cleanup %d finalize failed: %v", sid, err)
			result.Outcome, result.Reason = "pending", "completion_unconfirmed"
			c.JSON(http.StatusOK, orphanCleanupResponse(result))
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("orphan cleanup", err)})
	default:
		c.JSON(http.StatusOK, orphanCleanupResponse(result))
	}
}

func (s *server) cleanConfirmedOrphan(src store.Source) (store.OrphanCleanupReceipt, error) {
	result := store.OrphanCleanupReceipt{ProjectID: src.ProjectID, SourceID: src.ID, Path: src.Path}
	save := func(outcome, reason string) (store.OrphanCleanupReceipt, error) {
		result.Outcome, result.Reason = outcome, reason
		return result, s.d.Store.SaveOrphanCleanupReceipt(result)
	}
	if src.Path == "" {
		return save("missing", "no_file")
	}
	paths := sourceCleanupPaths(src)
	// The original is touched last so a partial cache cleanup leaves the source usable.
	paths = append(paths[1:], paths[0])
	bound := bindSourceCleanupPaths(paths, s.d.DataDir, s.d.ExternalStorageDirs)
	original, _ := cleanupPathAbsolute(src.Path, s.d.DataDir, s.d.ExternalStorageDirs)
	seen := make([]string, 0, len(bound))
	targets := make([]store.SourceCleanupPath, 0, len(bound))
	options := sourceCleanupOptions{exceptSource: src.ID, dryRun: true}
	for i, target := range bound {
		if target.Path == "" {
			continue
		}
		canonical, err := cleanupPathAbsolute(target.Path, s.d.DataDir, s.d.ExternalStorageDirs)
		if err == nil {
			// Export rows have an independent lifecycle and are cleaned only through
			// their own explicit confirmation.
			if store.SourcePathsOverlap(canonical, filepath.Join(s.d.DataDir, "export")) {
				return save("protected", "export_area")
			}
			if canonical == original && i != len(bound)-1 {
				continue
			}
			duplicate := false
			for _, existing := range seen {
				if existing == canonical {
					duplicate = true
				} else if store.SourcePathsOverlap(existing, canonical) {
					return save("protected", "overlapping_source_paths")
				}
			}
			if duplicate {
				continue
			}
			seen = append(seen, canonical)
		}
		reason, pending, _ := cleanupSourcePathWithOptions(s.d.Store, target, s.d.DataDir, s.d.ExternalStorageDirs, options)
		if reason != "" {
			return save(orphanCleanupOutcome(reason, pending), reason)
		}
		targets = append(targets, target)
	}
	if _, err := save("pending", "completion_unconfirmed"); err != nil {
		return result, err
	}
	options.dryRun = false
	for _, target := range targets {
		reason, pending, removed := cleanupSourcePathWithOptions(s.d.Store, target, s.d.DataDir, s.d.ExternalStorageDirs, options)
		if !removed {
			if result.Removed > 0 {
				return save("pending", "partial_cleanup")
			}
			return save(orphanCleanupOutcome(reason, pending), reason)
		}
		result.Removed++
	}
	result.Outcome, result.Reason = "deleted", ""
	return result, nil
}

func orphanCleanupOutcome(reason string, pending bool) string {
	switch {
	case reason == "file_absent":
		return "missing"
	case reason == "transfer_recovery" || reason == "isolation_recovery":
		return "pending"
	case pending && reason != "shared_reference":
		return "failed"
	default:
		return "protected"
	}
}

func orphanCleanupResponse(r store.OrphanCleanupReceipt) gin.H {
	return gin.H{"ok": true, "cleanup_outcome": r.Outcome, "cleanup_reason": r.Reason,
		"record_removed": r.Outcome == "deleted", "cleanup_removed": r.Removed}
}
