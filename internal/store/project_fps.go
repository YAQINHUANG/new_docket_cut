package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var ErrProjectFPSLocked = errors.New("project frame rate is locked while the timeline has clips")

func ValidProjectFPS(fps int) bool {
	return fps >= 20 && fps <= 60
}

func normalizeDefaultProjectFPS(fps int) int {
	if fps <= 0 {
		return 30
	}
	return min(60, max(20, fps))
}

// 0 仅表示尚未回填的旧项目。项目基准源于服务配置，避免误用旧导出任务的参数。
func (s *Store) migrateProjectFPS() error {
	if err := s.ensureColumn("projects", "project_fps", "INTEGER NOT NULL DEFAULT 0 CHECK(project_fps=0 OR project_fps BETWEEN 20 AND 60)"); err != nil {
		return err
	}
	if _, err := s.db.Exec("UPDATE projects SET project_fps=? WHERE project_fps=0", s.defaultProjectFPS); err != nil {
		return fmt.Errorf("initialize project frame rate: %w", err)
	}
	return nil
}

// SetProjectFPS 由现有带代际的编辑锁调用，检查、写入和历史记录共用一个事务。
func (s *Store) SetProjectFPS(ctx context.Context, projectID int64, fps int) error {
	if !ValidProjectFPS(fps) {
		return fmt.Errorf("invalid project frame rate: %d", fps)
	}
	return s.EditSnapshot(ctx, projectID, func(tx *sql.Tx) (bool, error) {
		var current int
		var hasClips bool
		if err := tx.QueryRow("SELECT project_fps, EXISTS(SELECT 1 FROM clips WHERE project_id=?) FROM projects WHERE id=?", projectID, projectID).Scan(&current, &hasClips); err != nil {
			return false, err
		}
		if current == fps {
			return false, nil
		}
		if hasClips {
			return false, ErrProjectFPSLocked
		}
		_, err := tx.Exec("UPDATE projects SET project_fps=? WHERE id=?", fps, projectID)
		return err == nil, err
	})
}

type ExportTimeline struct {
	Project   *Project
	Clips     []Clip
	Sources   []Source
	Keyframes []Keyframe
}

// ReadExportTimeline 在短读事务内取得项目帧率和该版本的剪辑。探测和编码在事务之外执行。
func (s *Store) ReadExportTimeline(ctx context.Context, id int64) (ExportTimeline, error) {
	var timeline ExportTimeline
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return timeline, err
	}
	defer tx.Rollback()
	if timeline.Project, err = getProject(tx, id); err != nil {
		return timeline, err
	}
	if timeline.Clips, err = listClips(tx, id); err != nil {
		return timeline, err
	}
	if len(timeline.Clips) == 0 {
		return timeline, tx.Commit()
	}
	if timeline.Sources, err = listSources(tx, id); err != nil {
		return timeline, err
	}
	if timeline.Keyframes, err = listProjectKeyframes(tx, id); err != nil {
		return timeline, err
	}
	return timeline, tx.Commit()
}
