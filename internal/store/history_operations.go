package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	HistoryProtocol  = 1
	historySQLBudget = 10 * time.Second
)

var ErrHistoryEpochConflict = errors.New("history epoch changed")

var ErrHistoryOperationConflict = errors.New("history operation ID is already bound to another command")

type HistoryMeta struct {
	Protocol int   `json:"protocol"`
	Version  int64 `json:"edit_version,string"`
	Epoch    int64 `json:"history_epoch,string"`
}

type HistoryCommand struct {
	ID              string `json:"operation_id"`
	Protocol        int    `json:"protocol"`
	ProjectID       int64  `json:"project_id"`
	Action          string `json:"action"`
	ExpectedVersion int64  `json:"expected_version,string"`
	ExpectedEpoch   int64  `json:"expected_history_epoch,string"`
}

type HistoryReceipt struct {
	HistoryCommand
	Outcome string `json:"outcome"`
	Version int64  `json:"edit_version,string"`
	Epoch   int64  `json:"history_epoch,string"`
}

type HistoryState struct {
	HistoryMeta
	AspectRatio     string          `json:"aspect_ratio,omitempty"`
	ProjectFPS      int             `json:"project_fps,omitempty"`
	Exists          bool            `json:"project_exists"`
	Clips           []Clip          `json:"clips"`
	CanUndo         bool            `json:"can_undo"`
	CanRedo         bool            `json:"can_redo"`
	Receipt         *HistoryReceipt `json:"receipt,omitempty"`
	OperationStatus string          `json:"operation_status,omitempty"`
	Markers         *[]Marker       `json:"markers,omitempty"`
	Keyframes       *[]Keyframe     `json:"keyframes,omitempty"`
}

type historyQueryer interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func readHistoryMeta(q historyQueryer, projectID int64) (HistoryMeta, error) {
	m := HistoryMeta{Protocol: HistoryProtocol}
	err := q.QueryRow("SELECT version, history_epoch FROM projects WHERE id=?", projectID).Scan(&m.Version, &m.Epoch)
	return m, err
}

func (s *Store) HistoryMeta(projectID int64) (HistoryMeta, error) {
	return readHistoryMeta(s.db, projectID)
}

func advanceHistoryVersion(tx *sql.Tx, projectID int64, epoch bool) error {
	result, err := tx.Exec("UPDATE projects SET version=version+1, history_epoch=history_epoch+? WHERE id=?", epoch, projectID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return ErrProjectNotFound
	}
	return err
}

func readHistoryReceipt(tx *sql.Tx, id string) (*HistoryReceipt, error) {
	var r HistoryReceipt
	r.ID = id
	err := tx.QueryRow(`SELECT protocol,project_id,action,expected_version,expected_epoch,outcome,version,epoch
		FROM history_receipts WHERE operation_id=?`, id).Scan(&r.Protocol, &r.ProjectID, &r.Action,
		&r.ExpectedVersion, &r.ExpectedEpoch, &r.Outcome, &r.Version, &r.Epoch)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// RunHistoryCommand 提交操作和回执，或返回已持久化的原回执。事务从取得写锁后开始。
func (s *Store) RunHistoryCommand(ctx context.Context, command HistoryCommand) (HistoryState, error) {
	s.invokeLifecycleTestHook("historyBeforeLock")
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, historySQLBudget)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return HistoryState{}, err
	}
	defer tx.Rollback()

	receipt, err := readHistoryReceipt(tx, command.ID)
	if err != nil {
		return HistoryState{}, err
	}
	if receipt != nil && receipt.HistoryCommand != command {
		return HistoryState{}, ErrHistoryOperationConflict
	}
	if receipt == nil {
		meta, err := readHistoryMeta(tx, command.ProjectID)
		receipt = &HistoryReceipt{HistoryCommand: command, Version: meta.Version, Epoch: meta.Epoch}
		switch {
		case errors.Is(err, sql.ErrNoRows):
			var wasAllocated bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_sequence WHERE name='projects' AND seq>=?)", command.ProjectID).Scan(&wasAllocated); err != nil {
				return HistoryState{}, err
			}
			if !wasAllocated {
				return HistoryState{}, ErrProjectNotFound
			}
			receipt.Outcome = "project_deleted"
		case err != nil:
			return HistoryState{}, err
		case command.ExpectedVersion != meta.Version || command.ExpectedEpoch != meta.Epoch:
			receipt.Outcome = "conflict"
		default:
			err := s.moveHistoryTx(tx, command.ProjectID, command.Action)
			switch {
			case errors.Is(err, ErrNothingToUndo):
				receipt.Outcome = "nothing_to_undo"
			case errors.Is(err, ErrNothingToRedo):
				receipt.Outcome = "nothing_to_redo"
			case err != nil:
				return HistoryState{}, err
			default:
				if _, err := tx.Exec("UPDATE projects SET history_epoch=history_epoch+1 WHERE id=?", command.ProjectID); err != nil {
					return HistoryState{}, err
				}
				receipt.Outcome = "applied"
				meta, err := readHistoryMeta(tx, command.ProjectID)
				if err != nil {
					return HistoryState{}, err
				}
				receipt.Version, receipt.Epoch = meta.Version, meta.Epoch
			}
		}
		if _, err := tx.Exec(`INSERT INTO history_receipts
			(operation_id,protocol,project_id,action,expected_version,expected_epoch,outcome,version,epoch)
			VALUES(?,?,?,?,?,?,?,?,?)`, command.ID, command.Protocol, command.ProjectID, command.Action,
			command.ExpectedVersion, command.ExpectedEpoch, receipt.Outcome, receipt.Version, receipt.Epoch); err != nil {
			return HistoryState{}, err
		}
	}
	state, err := readHistoryState(tx, command.ProjectID, receipt)
	if err != nil {
		return HistoryState{}, err
	}
	s.invokeLifecycleTestHook("historyBeforeCommit")
	if err := tx.Commit(); err != nil {
		return HistoryState{}, err
	}
	return state, nil
}

// ReadHistoryState 在同一 SQLite 读快照内确认项目、栈和命令。普通读取保留小响应。
func (s *Store) ReadHistoryState(ctx context.Context, projectID int64, operationID string) (HistoryState, error) {
	ctx, cancel := context.WithTimeout(ctx, historySQLBudget)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return HistoryState{}, err
	}
	defer tx.Rollback()
	var receipt *HistoryReceipt
	if operationID != "" {
		receipt, err = readHistoryReceipt(tx, operationID)
		if err != nil {
			return HistoryState{}, err
		}
		if receipt != nil && receipt.ProjectID != projectID {
			return HistoryState{}, ErrHistoryOperationConflict
		}
	}
	state, err := readHistoryState(tx, projectID, receipt)
	if operationID != "" && receipt == nil {
		state.OperationStatus = "unknown"
	}
	if err != nil {
		return HistoryState{}, err
	}
	return state, tx.Commit()
}

func readHistoryState(tx *sql.Tx, projectID int64, receipt *HistoryReceipt) (HistoryState, error) {
	meta, err := readHistoryMeta(tx, projectID)
	state := HistoryState{HistoryMeta: meta, Receipt: receipt}
	if receipt != nil {
		state.OperationStatus = "terminal"
	}
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	if err != nil {
		return HistoryState{}, err
	}
	state.Exists = true
	if err := tx.QueryRow("SELECT aspect_ratio,project_fps FROM projects WHERE id=?", projectID).Scan(&state.AspectRatio, &state.ProjectFPS); err != nil {
		return HistoryState{}, err
	}
	state.Clips, err = listClips(tx, projectID)
	if err != nil {
		return HistoryState{}, err
	}
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM snaps WHERE project_id=? AND stack='undo'),
		EXISTS(SELECT 1 FROM snaps WHERE project_id=? AND stack='redo')`, projectID, projectID).Scan(&state.CanUndo, &state.CanRedo)
	if err != nil {
		return HistoryState{}, err
	}
	if receipt != nil {
		markers, err := listMarkers(tx, projectID)
		if err != nil {
			return HistoryState{}, err
		}
		keyframes, err := listProjectKeyframes(tx, projectID)
		if err != nil {
			return HistoryState{}, err
		}
		state.Markers, state.Keyframes = &markers, &keyframes
	}
	return state, nil
}

func (s *Store) moveHistoryTx(tx *sql.Tx, projectID int64, from string) error {
	to, empty := "redo", ErrNothingToUndo
	if from == "redo" {
		to, empty = "undo", ErrNothingToRedo
	} else if from != "undo" {
		return errors.New("invalid history action")
	}
	var raw string
	var seq int
	err := tx.QueryRow("SELECT json,seq FROM snaps WHERE project_id=? AND stack=? ORDER BY seq DESC LIMIT 1", projectID, from).Scan(&raw, &seq)
	if errors.Is(err, sql.ErrNoRows) {
		return empty
	}
	if err != nil {
		return err
	}
	target, err := unmarshalSnapshot(raw)
	if err != nil {
		return err
	}
	current, err := snapshotProject(tx, projectID)
	if err != nil {
		return err
	}
	data, err := json.Marshal(current)
	if err != nil {
		return err
	}
	var maxSeq int
	if err := tx.QueryRow("SELECT COALESCE(MAX(seq),0) FROM snaps WHERE project_id=? AND stack=?", projectID, to).Scan(&maxSeq); err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?,?,?,?)", projectID, to, maxSeq+1, string(data)); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM snaps WHERE project_id=? AND ((stack=? AND seq<=?) OR (stack=? AND seq=?))",
		projectID, to, maxSeq-maxHistoryStack+1, from, seq); err != nil {
		return err
	}
	return s.restoreProjectTx(tx, projectID, target)
}

func (s *Store) runLocalHistory(projectID int64, action string) error {
	return s.WithLock(func() error {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := s.moveHistoryTx(tx, projectID, action); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE projects SET history_epoch=history_epoch+1 WHERE id=?", projectID); err != nil {
			return err
		}
		return tx.Commit()
	})
}

func (s *Store) migrateHistorySchema() error {
	if err := s.ensureColumn("projects", "history_epoch", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS history_receipts (
		operation_id TEXT NOT NULL PRIMARY KEY,
		protocol INTEGER NOT NULL,
		project_id INTEGER NOT NULL,
		action TEXT NOT NULL,
		expected_version INTEGER NOT NULL,
		expected_epoch INTEGER NOT NULL,
		outcome TEXT NOT NULL,
		version INTEGER NOT NULL,
		epoch INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("migrate history receipts: %w", err)
	}
	var keys, operationKeys int
	if err := s.db.QueryRow(`SELECT COUNT(*) FILTER (WHERE pk>0),COUNT(*) FILTER (WHERE name='operation_id' AND pk=1)
		FROM pragma_table_info('history_receipts')`).Scan(&keys, &operationKeys); err != nil {
		return fmt.Errorf("verify history receipt key: %w", err)
	}
	if keys != 1 || operationKeys != 1 {
		return errors.New("history receipts require an operation ID primary key")
	}
	return nil
}

// EditProjectMetadata 将显式改名或改画幅纳入现有项目历史，不改变旧快照的恢复合同。
func (s *Store) EditProjectMetadata(ctx context.Context, projectID, expectedEpoch int64, name, aspect *string) error {
	return s.editSnapshot(ctx, projectID, &expectedEpoch, func(tx *sql.Tx) (bool, error) {
		return updateProjectMetadata(tx, projectID, name, aspect)
	})
}

func updateProjectMetadata(tx *sql.Tx, projectID int64, name, aspect *string) (bool, error) {
	result, err := tx.Exec(`UPDATE projects SET name=COALESCE(?,name), aspect_ratio=COALESCE(?,aspect_ratio)
		WHERE id=? AND (name IS NOT COALESCE(?,name) OR aspect_ratio IS NOT COALESCE(?,aspect_ratio))`,
		name, aspect, projectID, name, aspect)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// EditSnapshot 在一个事务内记录并应用写入，失败或无变化时不推进历史或版本。
func (s *Store) EditSnapshot(ctx context.Context, projectID int64, write func(*sql.Tx) (bool, error)) error {
	return s.editSnapshot(ctx, projectID, nil, write)
}

func (s *Store) editSnapshot(ctx context.Context, projectID int64, expectedEpoch *int64, write func(*sql.Tx) (bool, error)) error {
	ctx, cancel := context.WithTimeout(ctx, historySQLBudget)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if expectedEpoch != nil {
		meta, err := readHistoryMeta(tx, projectID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrProjectNotFound
		}
		if err != nil {
			return err
		}
		if meta.Epoch != *expectedEpoch {
			return ErrHistoryEpochConflict
		}
	}
	if err := s.pushCurrentHistory(tx, projectID); err != nil {
		return err
	}
	changed, err := write(tx)
	if err != nil || !changed {
		return err
	}
	if err := advanceHistoryVersion(tx, projectID, false); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) withClipKeyframeWrite(clipID int64, write func(*sql.Tx) (bool, error)) error {
	return s.withKeyframeProjectWrite("SELECT project_id FROM clips WHERE id=?", clipID, write)
}

func (s *Store) withKeyframeProjectWrite(query string, id int64, write func(*sql.Tx) (bool, error)) error {
	return s.WithLock(func() error {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var projectID int64
		if err := tx.QueryRow(query, id).Scan(&projectID); err != nil {
			return err
		}
		changed, err := write(tx)
		if err != nil || !changed {
			return err
		}
		if err := advanceHistoryVersion(tx, projectID, false); err != nil {
			return err
		}
		return tx.Commit()
	})
}

var ErrClipNotFound = errors.New("clip not found")

func (s *Store) ReadMarkers(ctx context.Context, projectID int64) ([]Marker, HistoryMeta, error) {
	ctx, cancel := context.WithTimeout(ctx, historySQLBudget)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, HistoryMeta{}, err
	}
	defer tx.Rollback()
	meta, err := readHistoryMeta(tx, projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, meta, ErrProjectNotFound
	}
	if err != nil {
		return nil, meta, err
	}
	s.invokeLifecycleTestHook("markersReadMeta")
	markers, err := listMarkers(tx, projectID)
	if err != nil {
		return nil, meta, err
	}
	return markers, meta, tx.Commit()
}

func (s *Store) ReadKeyframes(ctx context.Context, projectID, clipID int64) ([]Keyframe, HistoryMeta, error) {
	ctx, cancel := context.WithTimeout(ctx, historySQLBudget)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, HistoryMeta{}, err
	}
	defer tx.Rollback()
	meta, err := readHistoryMeta(tx, projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, meta, ErrProjectNotFound
	}
	if err != nil {
		return nil, meta, err
	}
	var owned bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM clips WHERE id=? AND project_id=?)", clipID, projectID).Scan(&owned); err != nil {
		return nil, meta, err
	}
	if !owned {
		return nil, meta, ErrClipNotFound
	}
	s.invokeLifecycleTestHook("keyframesReadMeta")
	frames, err := listKeyframes(tx, clipID)
	if err != nil {
		return nil, meta, err
	}
	return frames, meta, tx.Commit()
}

func migrateHistorySnapshots(tx *sql.Tx, changed map[int64]bool, update func(*SnapshotData) (bool, error)) error {
	rows, err := tx.Query("SELECT rowid,project_id,json FROM snaps")
	if err != nil {
		return err
	}
	type snapshotRow struct {
		rowID, projectID int64
		raw              string
	}
	var snapshots []snapshotRow
	for rows.Next() {
		var row snapshotRow
		if err := rows.Scan(&row.rowID, &row.projectID, &row.raw); err != nil {
			rows.Close()
			return err
		}
		snapshots = append(snapshots, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, row := range snapshots {
		snapshot, err := unmarshalSnapshot(row.raw)
		if err != nil {
			return err
		}
		modified, err := update(&snapshot)
		if err != nil {
			return err
		}
		if !modified {
			continue
		}
		encoded, err := json.Marshal(snapshot)
		if err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE snaps SET json=? WHERE rowid=?", string(encoded), row.rowID); err != nil {
			return err
		}
		changed[row.projectID] = true
	}
	return nil
}

func finishHistoryMigration(tx *sql.Tx, changed map[int64]bool) error {
	for projectID := range changed {
		// 旧库可能残留已删除项目的快照或关键帧。数据变化无需为它们重建项目。
		if _, err := tx.Exec("UPDATE projects SET version=version+1,history_epoch=history_epoch+1 WHERE id=?", projectID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) migrateKeyframeHistory() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const invalid = "property NOT IN ('tx','ty','scale','rotation','brightness','contrast','saturation')"
	rows, err := tx.Query("SELECT DISTINCT c.project_id FROM keyframes k JOIN clips c ON c.id=k.clip_id WHERE k." + invalid)
	if err != nil {
		return err
	}
	changed := make(map[int64]bool)
	for rows.Next() {
		var projectID int64
		if err := rows.Scan(&projectID); err != nil {
			rows.Close()
			return err
		}
		changed[projectID] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM keyframes WHERE " + invalid); err != nil {
		return err
	}
	if err := migrateHistorySnapshots(tx, changed, func(snapshot *SnapshotData) (bool, error) {
		filtered := snapshot.Keyframes[:0]
		for _, frame := range snapshot.Keyframes {
			switch frame.Property {
			case "tx", "ty", "scale", "rotation", "brightness", "contrast", "saturation":
				filtered = append(filtered, frame)
			}
		}
		modified := len(filtered) != len(snapshot.Keyframes)
		snapshot.Keyframes = filtered
		return modified, nil
	}); err != nil {
		return err
	}
	return finishHistoryMigration(tx, changed)
}

var ErrSourceReferencedByHistory = errors.New("source is referenced by edit history")

func historySourceIDs(q historyQueryer, excludingProject int64) (map[int64]bool, error) {
	rows, err := q.Query("SELECT json FROM snaps WHERE project_id<>?", excludingProject)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	references := make(map[int64]bool)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		data, err := unmarshalSnapshot(raw)
		if err != nil {
			return nil, err
		}
		for _, clip := range data.Clips {
			references[clip.SourceID] = true
		}
	}
	return references, rows.Err()
}

func preserveHistorySource(tx *sql.Tx, sourceID int64) error {
	references, err := historySourceIDs(tx, 0)
	if err != nil {
		return err
	}
	if references[sourceID] {
		return ErrSourceReferencedByHistory
	}
	return nil
}

func preserveOtherProjectHistory(tx *sql.Tx, projectID int64) error {
	references, err := historySourceIDs(tx, projectID)
	if err != nil {
		return err
	}
	rows, err := tx.Query("SELECT id FROM sources WHERE project_id=?", projectID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if references[id] {
			return ErrProjectSourceReferencedExternally
		}
	}
	return rows.Err()
}

func (s *Store) SourceHasHistory(sourceID int64) (bool, error) {
	references, err := historySourceIDs(s.db, 0)
	return references[sourceID], err
}
