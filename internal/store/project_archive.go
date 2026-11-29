package store

import (
	"database/sql"
)

// SetProjectArchived changes only visibility. Keeping the project and its
// references makes a record-only removal reversible.
func (s *Store) SetProjectArchived(id int64, archived bool) error {
	return s.WithLock(func() error {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if archived {
			var referenced bool
			err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM clips c JOIN sources s ON s.id=c.source_id
				WHERE s.project_id=? AND c.project_id<>?)`, id, id).Scan(&referenced)
			if err != nil {
				return err
			}
			if referenced {
				return ErrProjectSourceReferencedExternally
			}
			if err := preserveOtherProjectHistory(tx, id); err != nil {
				return err
			}
		}
		result, err := tx.Exec("UPDATE projects SET archived=? WHERE id=?", archived, id)
		if changed, err := rowChanged(result, err); err != nil {
			return err
		} else if !changed {
			return sql.ErrNoRows
		}
		return tx.Commit()
	})
}

func (s *Store) ListArchivedProjects() ([]Project, error) {
	return s.listProjects(true)
}
