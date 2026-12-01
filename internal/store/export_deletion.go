package store

import (
	"database/sql"
	"errors"
)

// ExportDeletion is the most recent confirmed deletion outcome for a record.
// Pending is saved before touching the file. An absent file alone cannot promote it to deleted.
type ExportDeletion struct {
	ExportID     int64  `json:"export_id"`
	ProjectID    int64  `json:"-"`
	File         string `json:"-"`
	Identity     string `json:"-"`
	Outcome      string `json:"outcome"`
	Reason       string `json:"reason,omitempty"`
	RelativePath string `json:"relative_path,omitempty"`
}

const exportDeletionSchema = `CREATE TABLE IF NOT EXISTS export_deletions(
	export_id INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL,
	file TEXT NOT NULL,
	identity TEXT NOT NULL,
	outcome TEXT NOT NULL CHECK(outcome IN ('deleted','protected','missing','pending','failed')),
	reason TEXT NOT NULL
)`

func scanExportDeletion(row interface{ Scan(...any) error }) (*ExportDeletion, error) {
	var result ExportDeletion
	err := row.Scan(&result.ExportID, &result.ProjectID, &result.File, &result.Identity, &result.Outcome, &result.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &result, err
}

const exportDeletionFields = "export_id,project_id,file,identity,outcome,reason"

func (s *Store) GetExportDeletion(id int64) (*ExportDeletion, error) {
	return scanExportDeletion(s.db.QueryRow("SELECT "+exportDeletionFields+" FROM export_deletions WHERE export_id=?", id))
}

func (s *Store) ListExportDeletions(projectID int64) ([]ExportDeletion, error) {
	rows, err := s.db.Query("SELECT "+exportDeletionFields+` FROM export_deletions WHERE project_id=?
        AND (outcome='deleted' OR EXISTS (SELECT 1 FROM exports
          WHERE exports.id=export_deletions.export_id AND exports.file=export_deletions.file))
        ORDER BY export_id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make([]ExportDeletion, 0)
	for rows.Next() {
		result, err := scanExportDeletion(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, *result)
	}
	return results, rows.Err()
}

const saveExportDeletion = `INSERT INTO export_deletions(
	export_id,project_id,file,identity,outcome,reason) VALUES(?,?,?,?,?,?)
	ON CONFLICT(export_id) DO UPDATE SET
		file=excluded.file,identity=excluded.identity,outcome=excluded.outcome,reason=excluded.reason
	WHERE project_id=excluded.project_id AND outcome<>'deleted'`

func (s *Store) SaveExportDeletion(result ExportDeletion) error {
	_, err := s.db.Exec(saveExportDeletion, result.ExportID, result.ProjectID, result.File, result.Identity, result.Outcome, result.Reason)
	return err
}

func (s *Store) FinishExportDeletion(result ExportDeletion) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	row, err := tx.Exec(`DELETE FROM exports WHERE id=? AND project_id=? AND file=?
		AND (status='done' OR (file='' AND status IN ('failed','cancelled')))`,
		result.ExportID, result.ProjectID, result.File)
	if changed, err := rowChanged(row, err); err != nil {
		return err
	} else if !changed {
		return sql.ErrNoRows
	}
	row, err = tx.Exec(`UPDATE export_deletions SET outcome='deleted',reason=''
		WHERE export_id=? AND project_id=? AND file=? AND identity=? AND outcome='pending'`,
		result.ExportID, result.ProjectID, result.File, result.Identity)
	if changed, err := rowChanged(row, err); err != nil {
		return err
	} else if !changed {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

// ExportFileReferencedExcept also protects the output name reserved by an unfinished export.
func (s *Store) ExportFileReferencedExcept(file string, exceptID int64) (bool, error) {
	var exists bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM exports WHERE id<>? AND
		(file=? OR (status='running' AND '/files/export/' || id || '.mp4' = ?)))`,
		exceptID, file, file).Scan(&exists)
	return exists, err
}
