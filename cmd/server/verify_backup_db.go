package main

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"videoeditor/internal/store"
)

func verifyBackupDatabase(path string) error {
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
	if _, err := st.ListProjects(); err != nil {
		return err
	}
	if _, err := st.ListAllSources(); err != nil {
		return err
	}
	if _, err := st.ListClips(0); err != nil {
		return err
	}
	_, err = st.GetExport(0)
	return err
}
