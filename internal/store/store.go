package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

type Project struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type Source struct {
	ID          int64   `json:"id"`
	ProjectID   int64   `json:"project_id"`
	Path        string  `json:"path"`
	ProxyPath   string  `json:"proxy_path"`
	DurationSec float64 `json:"duration_sec"`
	Status      string  `json:"status"`
	// New fields for slice 2:
	QuickHash string  `json:"quick_hash"`
	Codec     string  `json:"codec"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Fps       float64 `json:"fps"`
	Rotation  int     `json:"rotation"`
	IsHDR     bool    `json:"is_hdr"`
	Proxy480  string  `json:"proxy480"`
	StripDir  string  `json:"strip_dir"`
}

type SourceMeta struct {
	QuickHash, Codec     string
	Width, Height        int
	Fps                  float64
	Rotation             int
	IsHDR                bool
	DurationSec          float64
	Proxy720, Proxy480, StripDir, Status string
}

type Clip struct {
	ID        int64 `json:"id"`
	ProjectID int64 `json:"project_id"`
	SourceID  int64 `json:"source_id"`
	InFrame   int   `json:"in_frame"`
	OutFrame  int   `json:"out_frame"`
	SortOrder int   `json:"sort_order"`
}

const schema = `
CREATE TABLE IF NOT EXISTS projects (
  id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sources (
  id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL,
  path TEXT NOT NULL, proxy_path TEXT NOT NULL DEFAULT '',
  duration_sec REAL NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'pending');
CREATE TABLE IF NOT EXISTS clips (
  id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL,
  source_id INTEGER NOT NULL, in_frame INTEGER NOT NULL, out_frame INTEGER NOT NULL,
  sort_order INTEGER NOT NULL);`

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	st := &Store{db: db}
	for _, c := range [][2]string{
		{"quick_hash", "TEXT NOT NULL DEFAULT ''"},
		{"codec", "TEXT NOT NULL DEFAULT ''"},
		{"width", "INTEGER NOT NULL DEFAULT 0"},
		{"height", "INTEGER NOT NULL DEFAULT 0"},
		{"fps", "REAL NOT NULL DEFAULT 0"},
		{"rotation", "INTEGER NOT NULL DEFAULT 0"},
		{"is_hdr", "INTEGER NOT NULL DEFAULT 0"},
		{"proxy480", "TEXT NOT NULL DEFAULT ''"},
		{"strip_dir", "TEXT NOT NULL DEFAULT ''"},
	} {
		st.ensureColumn("sources", c[0], c[1])
	}
	return st, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) ensureColumn(table, col, decl string) {
	rows, err := s.db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt any
		rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk)
		if name == col {
			return
		}
	}
	s.db.Exec("ALTER TABLE " + table + " ADD COLUMN " + col + " " + decl)
}

func (s *Store) CreateProject(name string) (*Project, error) {
	r, err := s.db.Exec("INSERT INTO projects(name) VALUES(?)", name)
	if err != nil {
		return nil, err
	}
	id, _ := r.LastInsertId()
	return &Project{ID: id, Name: name}, nil
}

func (s *Store) ListProjects() ([]Project, error) {
	rows, err := s.db.Query("SELECT id,name FROM projects ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreateSource(projectID int64, path string) (*Source, error) {
	r, err := s.db.Exec("INSERT INTO sources(project_id,path,status) VALUES(?,?,'pending')", projectID, path)
	if err != nil {
		return nil, err
	}
	id, _ := r.LastInsertId()
	return &Source{ID: id, ProjectID: projectID, Path: path, Status: "pending"}, nil
}

func (s *Store) UpdateSourceProxy(id int64, proxyPath string, durationSec float64, status string) error {
	_, err := s.db.Exec("UPDATE sources SET proxy_path=?,duration_sec=?,status=? WHERE id=?",
		proxyPath, durationSec, status, id)
	return err
}

func (s *Store) UpdateSourceMeta(id int64, m SourceMeta) error {
	_, err := s.db.Exec(`UPDATE sources SET quick_hash=?,codec=?,width=?,height=?,fps=?,rotation=?,is_hdr=?,proxy_path=?,proxy480=?,strip_dir=?,duration_sec=?,status=? WHERE id=?`,
		m.QuickHash, m.Codec, m.Width, m.Height, m.Fps, m.Rotation, m.IsHDR, m.Proxy720, m.Proxy480, m.StripDir, m.DurationSec, m.Status, id)
	return err
}

func (s *Store) GetSource(id int64) (*Source, error) {
	var src Source
	err := s.db.QueryRow("SELECT id,project_id,path,proxy_path,duration_sec,status,quick_hash,codec,width,height,fps,rotation,is_hdr,proxy480,strip_dir FROM sources WHERE id=?", id).
		Scan(&src.ID, &src.ProjectID, &src.Path, &src.ProxyPath, &src.DurationSec, &src.Status,
			&src.QuickHash, &src.Codec, &src.Width, &src.Height, &src.Fps, &src.Rotation, &src.IsHDR, &src.Proxy480, &src.StripDir)
	if err != nil {
		return nil, err
	}
	return &src, nil
}

func (s *Store) FindSourceByHash(projectID int64, hash string) (*Source, error) {
	var src Source
	err := s.db.QueryRow("SELECT id,project_id,path,proxy_path,duration_sec,status,quick_hash,codec,width,height,fps,rotation,is_hdr,proxy480,strip_dir FROM sources WHERE project_id=? AND quick_hash=?", projectID, hash).Scan(
		&src.ID, &src.ProjectID, &src.Path, &src.ProxyPath, &src.DurationSec, &src.Status,
		&src.QuickHash, &src.Codec, &src.Width, &src.Height, &src.Fps, &src.Rotation, &src.IsHDR, &src.Proxy480, &src.StripDir)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &src, nil
}

func (s *Store) ListSources(projectID int64) ([]Source, error) {
	rows, err := s.db.Query("SELECT id,project_id,path,proxy_path,duration_sec,status,quick_hash,codec,width,height,fps,rotation,is_hdr,proxy480,strip_dir FROM sources WHERE project_id=? ORDER BY id", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Source
	for rows.Next() {
		var src Source
		if err := rows.Scan(&src.ID, &src.ProjectID, &src.Path, &src.ProxyPath, &src.DurationSec, &src.Status,
			&src.QuickHash, &src.Codec, &src.Width, &src.Height, &src.Fps, &src.Rotation, &src.IsHDR, &src.Proxy480, &src.StripDir); err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

func (s *Store) AppendClip(projectID, sourceID int64, inFrame, outFrame int) (*Clip, error) {
	var next int
	s.db.QueryRow("SELECT COALESCE(MAX(sort_order)+1,0) FROM clips WHERE project_id=?", projectID).Scan(&next)
	r, err := s.db.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order) VALUES(?,?,?,?,?)",
		projectID, sourceID, inFrame, outFrame, next)
	if err != nil {
		return nil, err
	}
	id, _ := r.LastInsertId()
	return &Clip{ID: id, ProjectID: projectID, SourceID: sourceID, InFrame: inFrame, OutFrame: outFrame, SortOrder: next}, nil
}

func (s *Store) ListClips(projectID int64) ([]Clip, error) {
	rows, err := s.db.Query("SELECT id,project_id,source_id,in_frame,out_frame,sort_order FROM clips WHERE project_id=? ORDER BY sort_order", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Clip
	for rows.Next() {
		var c Clip
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.SourceID, &c.InFrame, &c.OutFrame, &c.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
