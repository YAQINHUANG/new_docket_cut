package main

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"videoeditor/internal/store"
)

func TestBackupDatabaseDiagnosticIdentifiesTemporarySpace(t *testing.T) {
	message := backupDatabaseDiagnostic(fmt.Errorf("private work directory: %w", syscall.ENOSPC))
	if !strings.Contains(message, "临时空间不足") || strings.Contains(message, "private work directory") {
		t.Fatalf("temporary disk exhaustion should give an actionable message: %q", message)
	}
	if message := backupDatabaseDiagnostic(fmt.Errorf("private directory: %w", syscall.EACCES)); strings.Contains(message, "临时空间不足") || strings.Contains(message, "private directory") {
		t.Fatalf("other failures should omit internal paths: %q", message)
	}
}

func TestVerifyBackupDatabaseRunsStartupMigrationsOnCopy(t *testing.T) {
	const legacySchema = `
		CREATE TABLE projects(id INTEGER PRIMARY KEY, name TEXT NOT NULL);
		CREATE TABLE sources(id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL, path TEXT NOT NULL,
			proxy_path TEXT NOT NULL DEFAULT '', duration_sec REAL NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'pending');
		CREATE TABLE clips(id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL, source_id INTEGER NOT NULL,
			in_frame INTEGER NOT NULL, out_frame INTEGER NOT NULL, sort_order INTEGER NOT NULL);
		INSERT INTO projects VALUES(1, '旧项目');`
	for _, tc := range []struct {
		name, schema string
		warning      string
		valid        bool
	}{
		{"migratable legacy project", legacySchema, "", true},
		{"orphan clip", legacySchema + `INSERT INTO clips VALUES(1,1,999,0,30,0);`, "时间线片段缺少所属项目的素材", true},
		{"lost exports from an installation with markers", legacySchema + `
			CREATE TABLE markers(id INTEGER PRIMARY KEY, project_id INTEGER, position_sec REAL, label TEXT, color TEXT);
		`, "已有成片历史的数据库缺少成片表", true},
		{"missing storage recovery column", legacySchema + `
			CREATE TABLE exports(id INTEGER PRIMARY KEY, project_id INTEGER, file TEXT, params TEXT, created_at TEXT, status TEXT);
			CREATE TABLE storage_transfer_jobs(id TEXT PRIMARY KEY,payload TEXT NOT NULL);`, "项目数据库检查警告", true},
		{"unrelated SQLite", `CREATE TABLE unrelated(id INTEGER PRIMARY KEY);`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "app.db")
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(tc.schema); err != nil {
				db.Close()
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var warnings strings.Builder
			if err := verifyBackupDatabase(path, &warnings); (err == nil) != tc.valid {
				t.Errorf("validation result: %v, want accepted=%t", err, tc.valid)
			}
			if tc.warning == "" {
				if warnings.Len() != 0 {
					t.Errorf("unexpected warning: %q", warnings.String())
				}
			} else if !strings.Contains(warnings.String(), "项目数据库检查警告") || !strings.Contains(warnings.String(), tc.warning) {
				t.Errorf("warning = %q, want %q", warnings.String(), tc.warning)
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("validation modified the supplied database: %v", err)
			}
		})
	}
}

func TestVerifyBackupDatabaseWarnsAboutLogicalDamageInProjects(t *testing.T) {
	for _, tc := range []struct {
		name, damage string
		archived     bool
	}{
		{"invalid timeline row", "UPDATE clips SET in_frame='invalid'", false},
		{"invalid export row", "UPDATE exports SET created_at=NULL", false},
		{"missing modern exports table", "DROP TABLE exports", false},
		{"archived project with invalid timeline", "UPDATE clips SET in_frame='invalid'", true},
		{"archived project with invalid export", "UPDATE exports SET created_at=NULL", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "app.db")
			st, err := store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			p, err := st.CreateProject("待恢复的项目")
			if err != nil {
				t.Fatal(err)
			}
			src, err := st.CreateSource(p.ID, "original.mp4")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.AppendClipWithFPS(p.ID, src.ID, 0, 30, 30); err != nil {
				t.Fatal(err)
			}
			if _, err := st.CreateExport(p.ID, "/files/export/1.mp4", "{}", "done"); err != nil {
				t.Fatal(err)
			}
			if tc.archived {
				if err := st.SetProjectArchived(p.ID, true); err != nil {
					t.Fatal(err)
				}
			}
			var warnings strings.Builder
			if err := verifyBackupDatabase(path, &warnings); err != nil || warnings.Len() != 0 {
				t.Fatalf("healthy control: %v, warnings %q", err, warnings.String())
			}
			if _, err := st.Exec(tc.damage); err != nil {
				t.Fatal(err)
			}
			if err := verifyBackupDatabase(path, &warnings); err != nil || !strings.Contains(warnings.String(), "项目数据库检查警告") {
				t.Errorf("logical damage must warn and allow the operation: %v, warnings %q", err, warnings.String())
			}
		})
	}
}

func TestVerifyBackupDatabaseRejectsPhysicalCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`
		CREATE TABLE projects(id INTEGER PRIMARY KEY);
		CREATE TABLE sources(id INTEGER PRIMARY KEY);
		CREATE TABLE clips(id INTEGER PRIMARY KEY);
	`); err != nil {
		t.Fatal(err)
	}
	var pageSize, rootPage int64
	if err := db.QueryRow("PRAGMA page_size").Scan(&pageSize); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT rootpage FROM sqlite_schema WHERE name='clips'").Scan(&rootPage); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt([]byte{0}, (rootPage-1)*pageSize)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("corrupt the clips b-tree page: %v, %v", err, closeErr)
	}
	var warnings strings.Builder
	if err := verifyBackupDatabase(path, &warnings); err == nil || err.Error() != "数据库完整性检查失败" || warnings.Len() != 0 {
		t.Errorf("physical damage must fail the integrity check: %v, warnings %q", err, warnings.String())
	}
}
