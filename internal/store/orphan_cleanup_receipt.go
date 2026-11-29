package store

import (
	"database/sql"
	"errors"
	"slices"
)

type OrphanCleanupReceipt struct {
	SourceID  int64  `json:"source_id"`
	ProjectID int64  `json:"-"`
	Path      string `json:"-"`
	Outcome   string `json:"outcome"`
	Reason    string `json:"reason,omitempty"`
	Removed   int    `json:"removed"`
}

const orphanCleanupReceiptSchema = `CREATE TABLE IF NOT EXISTS orphan_cleanup_receipts(
	source_id INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL,
    path TEXT NOT NULL,
	outcome TEXT NOT NULL CHECK(outcome IN ('deleted','protected','missing','pending','failed')),
	reason TEXT NOT NULL,
	removed INTEGER NOT NULL
)`

func scanOrphanCleanupReceipt(row interface{ Scan(...any) error }) (*OrphanCleanupReceipt, error) {
	var r OrphanCleanupReceipt
	err := row.Scan(&r.SourceID, &r.ProjectID, &r.Path, &r.Outcome, &r.Reason, &r.Removed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

const orphanCleanupReceiptFields = "source_id,project_id,path,outcome,reason,removed"

func (s *Store) GetOrphanCleanupReceipt(id int64) (*OrphanCleanupReceipt, error) {
	return scanOrphanCleanupReceipt(s.db.QueryRow("SELECT "+orphanCleanupReceiptFields+" FROM orphan_cleanup_receipts WHERE source_id=?", id))
}

func (s *Store) listOrphanCleanupReceipts(projectID int64) ([]OrphanCleanupReceipt, error) {
	rows, err := s.db.Query("SELECT "+orphanCleanupReceiptFields+` FROM orphan_cleanup_receipts WHERE project_id=?
        AND (outcome='deleted' OR EXISTS (SELECT 1 FROM sources
          WHERE sources.id=orphan_cleanup_receipts.source_id AND sources.path=orphan_cleanup_receipts.path))
        ORDER BY source_id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]OrphanCleanupReceipt, 0)
	for rows.Next() {
		row, err := scanOrphanCleanupReceipt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *row)
	}
	return out, rows.Err()
}

// OrphansAndCleanupReceipts reads the visible rows and receipts under the same lock as cleanup.
func (s *Store) OrphansAndCleanupReceipts(projectID int64) ([]Source, []OrphanCleanupReceipt, error) {
	var orphans []Source
	var receipts []OrphanCleanupReceipt
	err := s.WithLock(func() error {
		var err error
		orphans, err = s.OrphanSources(projectID)
		if err != nil {
			return err
		}
		receipts, err = s.listOrphanCleanupReceipts(projectID)
		return err
	})
	return orphans, receipts, err
}

const writeOrphanCleanupReceipt = `INSERT INTO orphan_cleanup_receipts(source_id,project_id,path,outcome,reason,removed)
    VALUES(?,?,?,?,?,?) ON CONFLICT(source_id) DO UPDATE SET
        path=excluded.path,outcome=excluded.outcome,reason=excluded.reason,removed=excluded.removed
	WHERE project_id=excluded.project_id AND outcome<>'deleted'`

func (s *Store) SaveOrphanCleanupReceipt(r OrphanCleanupReceipt) error {
	_, err := s.db.Exec(writeOrphanCleanupReceipt, r.SourceID, r.ProjectID, r.Path, r.Outcome, r.Reason, r.Removed)
	return err
}

var ErrSourceReferencedByClip = errors.New("source is referenced by clips")
var ErrOrphanChanged = errors.New("source paths changed")

// CleanOrphanSource retains the row throughout filesystem work and only removes
// it when the scoped callback proves that all associated files were removed.
func (s *Store) CleanOrphanSource(snapshot Source, clean func(Source) (OrphanCleanupReceipt, error)) (OrphanCleanupReceipt, error) {
	lease := s.AcquireSourcePathWrite(sourceCleanupPaths(snapshot))
	defer lease.Release()
	var r OrphanCleanupReceipt
	err := s.WithLock(func() error {
		current, err := s.GetSource(snapshot.ID)
		if err != nil {
			return err
		}
		if current.ProjectID != snapshot.ProjectID || !slices.Equal(sourceCleanupPaths(snapshot), sourceCleanupPaths(*current)) {
			return ErrOrphanChanged
		}
		if retained, err := s.SourceHasHistory(current.ID); err != nil {
			return err
		} else if retained {
			return ErrSourceReferencedByHistory
		}
		if refs, err := s.GetSourceRefCount(current.ID); err != nil {
			return err
		} else if refs > 0 {
			return ErrSourceReferencedByClip
		}
		r, err = clean(*current)
		if err != nil || r.Outcome != "deleted" {
			return err
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		s.invokeLifecycleTestHook("beforeOrphanSourceDelete")
		if deleted, err := deleteOrphanSourceTx(tx, current.ID, current.ProjectID); err != nil {
			return err
		} else if !deleted {
			return ErrSourceReferencedByClip
		}
		_, err = tx.Exec(writeOrphanCleanupReceipt, r.SourceID, r.ProjectID, r.Path, r.Outcome, r.Reason, r.Removed)
		if err != nil {
			return err
		}
		return tx.Commit()
	})
	return r, err
}
