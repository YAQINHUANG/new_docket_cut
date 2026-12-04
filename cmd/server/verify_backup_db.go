package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"syscall"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
	"videoeditor/internal/store"
)

var (
	errBackupMissingExports = errors.New("已有成片历史的数据库缺少成片表。")
	errBackupOrphanClip     = errors.New("时间线片段缺少所属项目的素材。")
)

func backupDatabaseDiagnostic(err error) string {
	if err == errBackupMissingExports || err == errBackupOrphanClip {
		return err.Error()
	}
	var sqliteErr *sqlite.Error
	if errors.Is(err, syscall.ENOSPC) || (errors.As(err, &sqliteErr) && sqliteErr.Code()&0xff == sqlite3.SQLITE_FULL) {
		return "备份校验的临时空间不足，请腾出空间后重试。"
	}
	return "项目数据库校验失败。请确认选择了正确的数据目录，且应用可以打开其中的项目。"
}

func verifyBackupDatabase(path string, warnings io.Writer) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("缺少有效的数据库文件")
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return err
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "mode=ro"}
	source, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	defer source.Close()
	var signature int
	err = source.QueryRow(`SELECT count(*) FROM sqlite_schema
		WHERE type='table' AND name IN ('projects', 'sources', 'clips')`).Scan(&signature)
	if err != nil || signature != 3 {
		return fmt.Errorf("找不到项目、素材和片段表")
	}
	var integrity string
	if err := source.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		return fmt.Errorf("数据库完整性检查失败")
	}
	if err := verifyBackupDatabaseContents(source); err != nil {
		fmt.Fprintf(warnings, "项目数据库检查警告。%s 操作将继续。\n", backupDatabaseDiagnostic(err))
	}
	return nil
}

func verifyBackupDatabaseContents(source *sql.DB) error {
	var hasExports, hadExportSchema bool
	if err := source.QueryRow(`SELECT
		EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='exports'),
		EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name IN
			('markers','keyframes','user_actions','export_deletions','storage_transfer_jobs','source_cleanup_jobs'))`).Scan(&hasExports, &hadExportSchema); err != nil {
		return err
	}
	// These tables first shipped after exports. Check the source schema
	// before migrations have a chance to create an empty replacement.
	if !hasExports && hadExportSchema {
		return errBackupMissingExports
	}
	// Validate startup migrations on a separate SQLite snapshot. The archive
	// must preserve the original database for both upgrades and rollbacks.
	dir, err := os.MkdirTemp("", "docket-verify-db-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	copyPath := filepath.Join(dir, "app.db")
	if _, err := source.Exec("VACUUM INTO ?", copyPath); err != nil {
		return err
	}
	st, err := store.Open(copyPath)
	if err != nil {
		return err
	}
	defer st.Close()
	if _, err := st.PendingStorageTransfers(); err != nil {
		return err
	}
	if err := st.MigrateFrameFPS(30); err != nil {
		return err
	}
	projects, err := st.ListProjects()
	if err != nil {
		return err
	}
	archived, err := st.ListArchivedProjects()
	if err != nil {
		return err
	}
	if _, err := st.ListAllSources(); err != nil {
		return err
	}
	for _, project := range append(projects, archived...) {
		timeline, err := st.ReadExportTimeline(context.Background(), project.ID)
		if err != nil {
			return err
		}
		sources := make(map[int64]bool, len(timeline.Sources))
		for _, src := range timeline.Sources {
			sources[src.ID] = true
		}
		for _, clip := range timeline.Clips {
			if !sources[clip.SourceID] {
				return errBackupOrphanClip
			}
		}
		if _, err := st.ListExports(project.ID); err != nil {
			return err
		}
		if _, err := st.ListExportDeletions(project.ID); err != nil {
			return err
		}
	}
	return nil
}
