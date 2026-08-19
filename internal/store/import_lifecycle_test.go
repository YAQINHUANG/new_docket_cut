package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestImportGenerationCASRejectsDeletedSource(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("import lifecycle")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	src, err := s.CreateSource(project.ID, "/media/source.mp4")
	if err != nil {
		t.Fatalf("CreateSource: %v", err)
	}
	generation, err := s.GetSourceImportGeneration(src.ID)
	if err != nil {
		t.Fatalf("GetSourceImportGeneration: %v", err)
	}
	if generation != 1 {
		t.Fatalf("initial import generation = %d, want 1", generation)
	}
	if err := s.DeleteSource(src.ID); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	updated, err := s.UpdateSourceMetaIfGeneration(src.ID, src.ProjectID, generation, SourceMeta{Status: "ready"})
	if err != nil {
		t.Fatalf("stale CAS returned error: %v", err)
	}
	if updated {
		t.Fatal("stale import must not commit metadata after source deletion")
	}
}

func TestCreateSourceRejectsMissingProject(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.CreateSourceWithQuickHash(404, "/media/source.mp4", "quick"); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("CreateSourceWithQuickHash missing project error = %v, want ErrProjectNotFound", err)
	}
}

func TestImportGenerationMigratesLegacyFileStore(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	legacySchema := []string{
		`CREATE TABLE projects(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL)`,
		`CREATE TABLE sources(id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL, path TEXT NOT NULL, proxy_path TEXT NOT NULL DEFAULT '', duration_sec REAL NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'pending')`,
		`CREATE TABLE clips(id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL, source_id INTEGER NOT NULL, in_frame INTEGER NOT NULL, out_frame INTEGER NOT NULL, sort_order INTEGER NOT NULL)`,
		`INSERT INTO projects(id, name) VALUES(1, 'legacy')`,
		`INSERT INTO sources(id, project_id, path, status) VALUES(7, 1, '/legacy/source.mp4', 'pending')`,
	}
	for _, statement := range legacySchema {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			t.Fatalf("create legacy schema: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open migrated db: %v", err)
	}
	generation, err := st.GetSourceImportGeneration(7)
	if err != nil || generation != 1 {
		t.Fatalf("migrated generation = %d, err=%v, want 1", generation, err)
	}
	if updated, err := st.UpdateSourceMetaIfGeneration(7, 1, generation, SourceMeta{Status: "ready"}); err != nil || !updated {
		t.Fatalf("migrated source CAS = %v, err=%v", updated, err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close migrated db: %v", err)
	}
	st, err = Open(dbPath)
	if err != nil {
		t.Fatalf("reopen migrated db: %v", err)
	}
	defer st.Close()
	generation, err = st.GetSourceImportGeneration(7)
	if err != nil || generation != 1 {
		t.Fatalf("reopened generation = %d, err=%v, want 1", generation, err)
	}
}

func TestSourceUpdatesRejectMissingRows(t *testing.T) {
	s := newTestStore(t)
	if err := s.UpdateSourceProxy(404, "", 0, "failed"); !errors.Is(err, ErrSourceNotFound) {
		t.Fatalf("UpdateSourceProxy missing row error = %v, want ErrSourceNotFound", err)
	}
	if err := s.UpdateSourceMeta(404, SourceMeta{Status: "failed"}); !errors.Is(err, ErrSourceNotFound) {
		t.Fatalf("UpdateSourceMeta missing row error = %v, want ErrSourceNotFound", err)
	}
}
