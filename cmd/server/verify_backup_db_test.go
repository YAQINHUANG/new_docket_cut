package main

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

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
		valid        bool
	}{
		{"migratable legacy project", legacySchema, true},
		{"missing storage recovery column", legacySchema + `
			CREATE TABLE exports(id INTEGER PRIMARY KEY, project_id INTEGER, file TEXT, params TEXT, created_at TEXT, status TEXT);
			CREATE TABLE storage_transfer_jobs(id TEXT PRIMARY KEY,payload TEXT NOT NULL);`, false},
		{"unrelated SQLite", `CREATE TABLE unrelated(id INTEGER PRIMARY KEY);`, false},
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
			if err := verifyBackupDatabase(path); (err == nil) != tc.valid {
				t.Errorf("validation result: %v, want accepted=%t", err, tc.valid)
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("validation modified the supplied database: %v", err)
			}
		})
	}
}
