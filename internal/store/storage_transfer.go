package store

import (
	"encoding/json"
	"fmt"
)

// StorageTransferJob 的 payload 只供服务器恢复使用，不能直接返回客户端。
// preparing 时源资产仍完整；committed 与路径切换在同一 SQLite 事务提交。
type StorageTransferJob struct {
	ID      string
	State   string
	Payload string
}

type StorageTransferUpdate struct {
	SourceID  int64  `json:"source_id"`
	ProjectID int64  `json:"project_id"`
	Field     string `json:"field"`
	OldPath   string `json:"old_path"`
	NewPath   string `json:"new_path"`
}

func (s *Store) CreateStorageTransfer(id string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO storage_transfer_jobs(id,state,payload) VALUES(?,'preparing',?)`, id, string(b))
	return err
}

func (s *Store) SetStorageTransferState(id, state string) error {
	if state != "completed" && state != "rolled_back" {
		return fmt.Errorf("invalid transfer state")
	}
	_, err := s.db.Exec(`UPDATE storage_transfer_jobs SET state=? WHERE id=?`, state, id)
	return err
}

func (s *Store) PendingStorageTransfers() ([]StorageTransferJob, error) {
	rows, err := s.db.Query(`SELECT id,state,payload FROM storage_transfer_jobs WHERE state IN ('preparing','committed') ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []StorageTransferJob
	for rows.Next() {
		var j StorageTransferJob
		if err := rows.Scan(&j.ID, &j.State, &j.Payload); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

// CommitStorageTransfer 必须由持有旧/新资产路径写 lease 的执行器调用。
// 不再取得读 lease，保持 lease → Store.mu，避免自锁。旧路径/归属变化时整体拒绝。
func (s *Store) CommitStorageTransfer(id string, updates []StorageTransferUpdate) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var state string
	if err := tx.QueryRow(`SELECT state FROM storage_transfer_jobs WHERE id=?`, id).Scan(&state); err != nil {
		return 0, err
	}
	if state != "preparing" {
		return 0, fmt.Errorf("transfer no longer preparing")
	}
	for _, u := range updates {
		switch u.Field {
		case "proxy_path", "proxy480", "strip_dir", "waveform_path":
		default:
			return 0, fmt.Errorf("unsupported transfer field")
		}
		res, err := tx.Exec(`UPDATE sources SET `+u.Field+`=? WHERE id=? AND project_id=? AND `+u.Field+`=?`, u.NewPath, u.SourceID, u.ProjectID, u.OldPath)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil || n != 1 {
			return 0, fmt.Errorf("transfer ownership changed")
		}
	}
	if _, err := tx.Exec(`UPDATE storage_transfer_jobs SET state='committed' WHERE id=?`, id); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(updates), nil
}

func (s *Store) CancelStorageTransferOperation(id string) error {
	_, err := s.db.Exec(`INSERT INTO storage_transfer_operations(id,canceled) VALUES(?,1) ON CONFLICT(id) DO UPDATE SET canceled=1`, id)
	return err
}

func (s *Store) StorageTransferOperationCanceled(id string) (bool, error) {
	if id == "" {
		return false, nil
	}
	if _, err := s.db.Exec(`INSERT OR IGNORE INTO storage_transfer_operations(id,canceled) VALUES(?,0)`, id); err != nil {
		return false, err
	}
	var canceled bool
	err := s.db.QueryRow(`SELECT canceled FROM storage_transfer_operations WHERE id=?`, id).Scan(&canceled)
	return canceled, err
}
