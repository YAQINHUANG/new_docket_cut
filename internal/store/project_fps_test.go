package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestS3LegacyProjectFPSPersistsAcrossConfigChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(schema + `
		INSERT INTO projects(id,name) VALUES(1,'旧项目');
		INSERT INTO sources(id,project_id,path) VALUES(1,1,'synthetic.mp4');
		INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order) VALUES(1,1,3,63,0);
		CREATE TABLE exports(id INTEGER PRIMARY KEY, project_id INTEGER, file TEXT, params TEXT, created_at TEXT, status TEXT);
		INSERT INTO exports VALUES(1,1,'old.mp4','{"fps":60}','2026-06-01','done');`); err != nil {
		old.Close()
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	for _, config := range []int{25, 50} {
		s, err := OpenWithProjectFPS(path, config)
		if err != nil {
			t.Fatal(err)
		}
		project, err := s.GetProject(1)
		if err != nil || project.ProjectFPS != 25 || project.Version != 0 {
			t.Fatalf("config=%d: legacy project=%+v err=%v", config, project, err)
		}
		clips, err := s.ListClips(1)
		if err != nil || len(clips) != 1 || clips[0].InFrame != 3 || clips[0].OutFrame != 63 {
			t.Fatalf("migration changed source frame boundaries: %+v %v", clips, err)
		}
		newProject, err := s.CreateProject("新项目")
		if err != nil || newProject.ProjectFPS != config {
			t.Fatalf("config=%d: new project=%+v err=%v", config, newProject, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
