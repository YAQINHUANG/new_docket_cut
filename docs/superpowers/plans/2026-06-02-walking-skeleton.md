# 走路骨架（Walking Skeleton）实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 打通最薄的真实端到端链路——浏览器登录 → 新建项目 → 导入 1 个 NAS 视频并生成 720p QSV 代理 → 把它作为片段加到时间线 → 导出成片（视频）并能在浏览器播放。

**Architecture:** 前后端分离。后端 Go(Gin) + SQLite(modernc 纯 Go 驱动) + 调用 `ffmpeg`(QSV 硬编) 做代理与导出，REST API；前端 React(Vite+TS) 单页、移动优先（手机竖屏画框），通过 REST 调后端。全部在 Docker 内运行，QSV 走 `/dev/dri` 透传。

**Tech Stack:** Go 1.22、Gin、modernc.org/sqlite、golang.org/x/crypto/bcrypt、gopkg.in/yaml.v3、FFmpeg(h264_qsv)、React 18 + Vite + TypeScript、Vitest + React Testing Library、Docker。

---

**修订历史:**
- V1 (2026-06-02): 初始版本。对应需求文档 V6（`docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`）的「走路骨架」切片，覆盖 F-06/F-03/F-02/O-10/F-14 的最薄子集 + F-15 移动优先 + P-09 真实浏览器验证。

---

## 范围（本计划做什么 / 不做什么）

**做（最薄链路）：**
- 配置加载（config.yaml）、SQLite 存储、密码登录 + 会话 Cookie。
- 新建项目、项目列表。
- 导入 1 个源视频（按服务端路径）→ 后台生成 **720p h264_qsv 代理**（含音频，便于预览）→ 状态可查。
- 把已就绪源作为一个片段**追加到时间线末尾**并持久化。
- **导出**：把时间线按 sort_order 拼接（从代理、**视频流**）成 MP4（h264_qsv）。
- 前端：登录页、项目列表/新建、编辑页（导入框 + 素材列表 + 添加到时间线 + 片段列表 + 预览 `<video>` + 导出 + 播放结果），移动优先手机画框。
- Docker 打包 + 电脑/手机浏览器真实端到端验证。

**不做（留给后续切片）：** 480p 弱网代理、条带/帧图、固定居中 Canvas 时间线与手势、修剪/分割/排序/合并/复制粘贴/撤销重做、画面变换与参数面板、导出音频与变调、重试/降参、VFR/HDR/旋转精处理、重链/弱网/存储清理、WebSocket（本切片用轮询）。导出**从代理、无音频**是骨架简化，切片 5 会改为从源 + 含音频。

---

## 文件结构

```
new_docket_cut/
├── go.mod
├── cmd/server/main.go                  # 进程入口：装配 config/store/router 并监听
├── internal/config/config.go           # 配置结构 + 加载
├── internal/config/config_test.go
├── internal/timeline/frame.go          # 帧↔秒换算（项目帧权威）
├── internal/timeline/frame_test.go
├── internal/store/store.go             # SQLite 打开 + 迁移 + 项目/源/片段 CRUD
├── internal/store/store_test.go
├── internal/auth/auth.go               # bcrypt 校验 + 内存会话
├── internal/auth/auth_test.go
├── internal/media/ffmpeg.go            # 代理/导出 ffmpeg 参数构造 + 运行 + ffprobe
├── internal/media/ffmpeg_test.go
├── internal/api/api.go                 # Gin 路由 + 处理器（依赖注入 store/auth/media）
├── internal/api/helpers.go
├── internal/api/api_test.go
├── config.example.yaml
├── Dockerfile
├── docker-compose.yml
└── web/                                # Vite + React + TS
    ├── package.json
    ├── vite.config.ts
    ├── index.html
    ├── src/main.tsx
    ├── src/App.tsx
    ├── src/app.css                     # 移动优先 + 手机竖屏画框
    ├── src/api.ts                      # REST 客户端
    ├── src/api.test.ts
    ├── src/LoginPage.tsx + .test.tsx
    ├── src/ProjectsPage.tsx + .test.tsx
    └── src/EditorPage.tsx + .test.tsx
```

每个文件单一职责：`config` 只管配置；`timeline/frame` 只管换算；`store` 只管持久化；`auth` 只管认证；`media` 只管 ffmpeg；`api` 只管 HTTP 装配；前端每页一个组件 + 一个 `api.ts` 客户端。

---

## Task 0: 仓库脚手架与开发环境

**Files:**
- Create: `go.mod`, `config.example.yaml`, `cmd/server/main.go`（占位 main）

- [ ] **Step 1: 初始化 Go module 与依赖**

Run:
```bash
cd new_docket_cut
go mod init videoeditor
go get github.com/gin-gonic/gin@latest
go get modernc.org/sqlite@latest
go get golang.org/x/crypto/bcrypt@latest
go get gopkg.in/yaml.v3@latest
```
Expected: `go.mod` 生成且含上述依赖。

- [ ] **Step 2: 写示例配置 `config.example.yaml`**

```yaml
server:
  addr: ":8080"
  data_dir: "./data"          # 代理/导出产物
  media_roots:                 # 允许浏览/导入的源目录白名单
    - "./media"
auth:
  username: "admin"
  # bcrypt(password="admin")；如需重置见 Task 0 Step 4 的生成命令
  password_hash: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
ffmpeg:
  bin: "ffmpeg"
  ffprobe: "ffprobe"
project:
  default_fps: 30
```

- [ ] **Step 3: 占位 main（仅打印，待 Task 6 装配）**

```go
// cmd/server/main.go
package main

import "fmt"

func main() {
	fmt.Println("videoeditor starting...")
}
```

- [ ] **Step 4: 验证可编译；如需重置密码哈希**

Run: `go build ./...`
Expected: 无错误。
（可选，生成新 bcrypt：`go run -mod=mod ./cmd/server` 不含此功能；可临时用一次性脚本
`echo 'package main;import("fmt";"golang.org/x/crypto/bcrypt";"os");func main(){h,_:=bcrypt.GenerateFromPassword([]byte(os.Args[1]),10);fmt.Println(string(h))}' > /tmp/h.go && go run /tmp/h.go admin`）

- [ ] **Step 5: Commit**

```bash
git add go.mod go.sum config.example.yaml cmd/server/main.go
git commit -m "chore: 初始化 Go 脚手架与依赖"
```

---

## Task 1: 配置加载

**Files:**
- Create: `internal/config/config.go`, `internal/config/config_test.go`

- [ ] **Step 1: 写失败测试**

```go
// internal/config/config_test.go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadValid(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.yaml")
	os.WriteFile(p, []byte("server:\n  addr: \":9090\"\n  data_dir: \"d\"\n  media_roots: [\"m\"]\nauth:\n  username: \"u\"\n  password_hash: \"h\"\nffmpeg:\n  bin: \"ffmpeg\"\n  ffprobe: \"ffprobe\"\nproject:\n  default_fps: 25\n"), 0o600)
	c, err := Load(p)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if c.Server.Addr != ":9090" || c.Auth.Username != "u" || c.Project.DefaultFPS != 25 {
		t.Fatalf("unexpected: %+v", c)
	}
	if len(c.Server.MediaRoots) != 1 || c.Server.MediaRoots[0] != "m" {
		t.Fatalf("media roots: %+v", c.Server.MediaRoots)
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load("/no/such/file.yaml"); err == nil {
		t.Fatal("expected error for missing file")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/config/ -run TestLoad -v`
Expected: FAIL（`Load` 未定义 / 包无法编译）。

- [ ] **Step 3: 实现 `config.go`**

```go
// internal/config/config.go
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server struct {
		Addr       string   `yaml:"addr"`
		DataDir    string   `yaml:"data_dir"`
		MediaRoots []string `yaml:"media_roots"`
	} `yaml:"server"`
	Auth struct {
		Username     string `yaml:"username"`
		PasswordHash string `yaml:"password_hash"`
	} `yaml:"auth"`
	FFmpeg struct {
		Bin     string `yaml:"bin"`
		FFprobe string `yaml:"ffprobe"`
	} `yaml:"ffmpeg"`
	Project struct {
		DefaultFPS int `yaml:"default_fps"`
	} `yaml:"project"`
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if c.Project.DefaultFPS <= 0 {
		c.Project.DefaultFPS = 30
	}
	return &c, nil
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/config/ -v`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/config/
git commit -m "feat: 配置加载(config.yaml)"
```

---

## Task 2: 帧↔秒换算（项目帧权威）

**Files:**
- Create: `internal/timeline/frame.go`, `internal/timeline/frame_test.go`

- [ ] **Step 1: 写失败测试**

```go
// internal/timeline/frame_test.go
package timeline

import "testing"

func TestSecondsToFrames(t *testing.T) {
	if got := SecondsToFrames(2.0, 30); got != 60 {
		t.Fatalf("want 60 got %d", got)
	}
	if got := SecondsToFrames(0.05, 30); got != 2 { // 0.05*30=1.5 → 四舍五入 2
		t.Fatalf("want 2 got %d", got)
	}
}

func TestFramesToSeconds(t *testing.T) {
	if got := FramesToSeconds(90, 30); got != 3.0 {
		t.Fatalf("want 3.0 got %v", got)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/timeline/ -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 实现 `frame.go`**

```go
// internal/timeline/frame.go
package timeline

import "math"

// SecondsToFrames 按项目帧率把秒换算为帧（四舍五入）。
func SecondsToFrames(sec float64, fps int) int {
	return int(math.Round(sec * float64(fps)))
}

// FramesToSeconds 把帧换算为秒。
func FramesToSeconds(frame, fps int) float64 {
	return float64(frame) / float64(fps)
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/timeline/ -v`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/timeline/
git commit -m "feat: 帧/秒换算(项目帧权威)"
```

---

## Task 3: SQLite 存储 + 迁移 + CRUD

**Files:**
- Create: `internal/store/store.go`, `internal/store/store_test.go`

- [ ] **Step 1: 写失败测试**

```go
// internal/store/store_test.go
package store

import "testing"

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestProjectCreateAndList(t *testing.T) {
	s := newTestStore(t)
	p, err := s.CreateProject("My Project")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.ID == 0 || p.Name != "My Project" {
		t.Fatalf("bad project: %+v", p)
	}
	list, err := s.ListProjects()
	if err != nil || len(list) != 1 || list[0].Name != "My Project" {
		t.Fatalf("list: %v %+v", err, list)
	}
}

func TestSourceAndClipFlow(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, err := s.CreateSource(p.ID, "/media/a.mp4")
	if err != nil || src.Status != "pending" {
		t.Fatalf("create source: %v %+v", err, src)
	}
	if err := s.UpdateSourceProxy(src.ID, "/data/proxy/1.mp4", 5.0, "ready"); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ := s.GetSource(src.ID)
	if got.Status != "ready" || got.DurationSec != 5.0 || got.ProxyPath != "/data/proxy/1.mp4" {
		t.Fatalf("source after update: %+v", got)
	}
	c0, _ := s.AppendClip(p.ID, src.ID, 0, 150)
	c1, _ := s.AppendClip(p.ID, src.ID, 0, 150)
	if c0.SortOrder != 0 || c1.SortOrder != 1 {
		t.Fatalf("sort order: %d %d", c0.SortOrder, c1.SortOrder)
	}
	clips, _ := s.ListClips(p.ID)
	if len(clips) != 2 || clips[0].ID != c0.ID {
		t.Fatalf("clips: %+v", clips)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/store/ -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 实现 `store.go`**

```go
// internal/store/store.go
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
	Status      string  `json:"status"` // pending|ready|failed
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
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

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

func (s *Store) GetSource(id int64) (*Source, error) {
	var src Source
	err := s.db.QueryRow("SELECT id,project_id,path,proxy_path,duration_sec,status FROM sources WHERE id=?", id).
		Scan(&src.ID, &src.ProjectID, &src.Path, &src.ProxyPath, &src.DurationSec, &src.Status)
	if err != nil {
		return nil, err
	}
	return &src, nil
}

func (s *Store) ListSources(projectID int64) ([]Source, error) {
	rows, err := s.db.Query("SELECT id,project_id,path,proxy_path,duration_sec,status FROM sources WHERE project_id=? ORDER BY id", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Source
	for rows.Next() {
		var src Source
		if err := rows.Scan(&src.ID, &src.ProjectID, &src.Path, &src.ProxyPath, &src.DurationSec, &src.Status); err != nil {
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
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/store/ -v`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/store/
git commit -m "feat: SQLite 存储与项目/源/片段 CRUD"
```

---

## Task 4: 认证（bcrypt + 内存会话）

**Files:**
- Create: `internal/auth/auth.go`, `internal/auth/auth_test.go`

- [ ] **Step 1: 写失败测试**

```go
// internal/auth/auth_test.go
package auth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestCheckAndSession(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	a := New("admin", string(hash))
	if !a.Check("admin", "secret") {
		t.Fatal("valid creds should pass")
	}
	if a.Check("admin", "wrong") {
		t.Fatal("wrong password should fail")
	}
	if a.Check("bob", "secret") {
		t.Fatal("wrong user should fail")
	}
	tok := a.NewSession()
	if tok == "" || !a.ValidSession(tok) {
		t.Fatal("session should be valid")
	}
	a.DropSession(tok)
	if a.ValidSession(tok) {
		t.Fatal("dropped session should be invalid")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/auth/ -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 实现 `auth.go`**

```go
// internal/auth/auth.go
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

type Auth struct {
	user string
	hash string
	mu   sync.Mutex
	sess map[string]struct{}
}

func New(user, passwordHash string) *Auth {
	return &Auth{user: user, hash: passwordHash, sess: map[string]struct{}{}}
}

func (a *Auth) Check(user, password string) bool {
	if user != a.user {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(a.hash), []byte(password)) == nil
}

func (a *Auth) NewSession() string {
	b := make([]byte, 24)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	a.mu.Lock()
	a.sess[tok] = struct{}{}
	a.mu.Unlock()
	return tok
}

func (a *Auth) ValidSession(tok string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.sess[tok]
	return ok
}

func (a *Auth) DropSession(tok string) {
	a.mu.Lock()
	delete(a.sess, tok)
	a.mu.Unlock()
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/auth/ -v`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/auth/
git commit -m "feat: 密码登录(bcrypt)+内存会话"
```

---

## Task 5: FFmpeg 代理/导出参数构造 + 探测 + 运行

**Files:**
- Create: `internal/media/ffmpeg.go`, `internal/media/ffmpeg_test.go`, `internal/media/ffmpeg_integration_test.go`

参数构造是**纯函数**，单测可断言；真实执行有单独 integration 测试（`-short` 跳过）。

- [ ] **Step 1: 写失败测试（纯参数构造）**

```go
// internal/media/ffmpeg_test.go
package media

import (
	"strings"
	"testing"
)

func TestProxyArgs(t *testing.T) {
	args := ProxyArgs("/in/a.mp4", "/out/p.mp4")
	joined := strings.Join(args, " ")
	for _, want := range []string{"-i /in/a.mp4", "h264_qsv", "scale=-2:720", "/out/p.mp4"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("proxy args missing %q: %s", want, joined)
		}
	}
}

func TestExportArgsConcatVideoOnly(t *testing.T) {
	clips := []ExportClip{
		{ProxyPath: "/p/0.mp4", InSec: 0, OutSec: 2},
		{ProxyPath: "/p/1.mp4", InSec: 1, OutSec: 3},
	}
	args := ExportArgs(clips, "/out/final.mp4")
	joined := strings.Join(args, " ")
	if strings.Count(joined, "-i ") != 2 {
		t.Fatalf("want 2 inputs: %s", joined)
	}
	if !strings.Contains(joined, "trim=start=0:end=2") || !strings.Contains(joined, "trim=start=1:end=3") {
		t.Fatalf("trim missing: %s", joined)
	}
	if !strings.Contains(joined, "concat=n=2:v=1:a=0") {
		t.Fatalf("concat missing: %s", joined)
	}
	if !strings.Contains(joined, "h264_qsv") || !strings.Contains(joined, "/out/final.mp4") {
		t.Fatalf("encoder/out missing: %s", joined)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/media/ -run TestProxyArgs -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 实现 `ffmpeg.go`**

```go
// internal/media/ffmpeg.go
package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ProxyArgs 构造 720p h264_qsv 代理转码参数（含音频，便于预览）。
func ProxyArgs(in, out string) []string {
	return []string{
		"-y", "-hide_banner", "-i", in,
		"-vf", "scale=-2:720",
		"-c:v", "h264_qsv", "-b:v", "1500k",
		"-c:a", "aac", "-b:a", "128k",
		out,
	}
}

type ExportClip struct {
	ProxyPath string
	InSec     float64
	OutSec    float64
}

// ExportArgs 构造「从代理拼接、仅视频」的导出参数。
func ExportArgs(clips []ExportClip, out string) []string {
	args := []string{"-y", "-hide_banner"}
	for _, c := range clips {
		args = append(args, "-i", c.ProxyPath)
	}
	var filter strings.Builder
	var labels []string
	for i, c := range clips {
		fmt.Fprintf(&filter, "[%d:v]trim=start=%s:end=%s,setpts=PTS-STARTPTS[v%d];",
			i, trimNum(c.InSec), trimNum(c.OutSec), i)
		labels = append(labels, fmt.Sprintf("[v%d]", i))
	}
	fmt.Fprintf(&filter, "%sconcat=n=%d:v=1:a=0[v]", strings.Join(labels, ""), len(clips))
	args = append(args,
		"-filter_complex", filter.String(),
		"-map", "[v]",
		"-c:v", "h264_qsv", "-b:v", "8000k",
		out,
	)
	return args
}

func trimNum(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// Run 执行 ffmpeg，返回合并的 stderr 便于排错。
func Run(ctx context.Context, bin string, args []string) error {
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed: %v\n%s", err, string(out))
	}
	return nil
}

// ProbeDurationSec 用 ffprobe 取视频流时长（秒）。
func ProbeDurationSec(ctx context.Context, ffprobe, in string) (float64, error) {
	args := []string{"-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=duration", "-of", "json", in}
	out, err := exec.CommandContext(ctx, ffprobe, args...).Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe: %w", err)
	}
	var parsed struct {
		Streams []struct {
			Duration string `json:"duration"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil || len(parsed.Streams) == 0 {
		return 0, fmt.Errorf("ffprobe parse: %v", err)
	}
	return strconv.ParseFloat(parsed.Streams[0].Duration, 64)
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/media/ -run 'TestProxyArgs|TestExportArgs' -v`
Expected: PASS。

- [ ] **Step 5: 加真实执行集成测试（`-short` 跳过）**

```go
// internal/media/ffmpeg_integration_test.go
package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExportRealFFmpeg(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: 跳过真实 ffmpeg")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("无 ffmpeg")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "src.mp4")
	if err := Run(context.Background(), "ffmpeg",
		[]string{"-y", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=30:duration=3", "-pix_fmt", "yuv420p", in}); err != nil {
		t.Fatalf("make src: %v", err)
	}
	out := filepath.Join(dir, "out.mp4")
	// 用 libx264 验证拼接逻辑（QSV 在 Docker/真机验证）
	args := ExportArgs([]ExportClip{{ProxyPath: in, InSec: 0, OutSec: 1}}, out)
	for i, a := range args {
		if a == "h264_qsv" {
			args[i] = "libx264"
		}
	}
	if err := Run(context.Background(), "ffmpeg", args); err != nil {
		t.Fatalf("export: %v", err)
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
		t.Fatalf("output not produced: %v", err)
	}
}
```

Run: `go test ./internal/media/ -run TestExportRealFFmpeg -v`（需本机 ffmpeg）
Expected: PASS 或 SKIP。

- [ ] **Step 6: Commit**

```bash
git add internal/media/
git commit -m "feat: ffmpeg 代理/导出参数构造+ffprobe+真实执行测试"
```

---

## Task 6: HTTP API 装配（认证/项目/源导入/片段/导出）+ main

**Files:**
- Create: `internal/api/api.go`, `internal/api/helpers.go`, `internal/api/api_test.go`
- Modify: `cmd/server/main.go`

- [ ] **Step 1: 写失败测试（httptest 跑 未登录401 → 登录 → 建项目 → 列项目）**

```go
// internal/api/api_test.go
package api

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/store"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLoginThenCreateProject(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp, _ := client.Post(srv.URL+"/api/projects", "application/json", strings.NewReader(`{"name":"x"}`))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d", resp.StatusCode)
	}

	resp, _ = client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	u, _ := url.Parse(srv.URL)
	if len(jar.Cookies(u)) == 0 {
		t.Fatal("expected session cookie in jar")
	}

	resp, _ = client.Post(srv.URL+"/api/projects", "application/json", strings.NewReader(`{"name":"My P"}`))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create want 201 got %d", resp.StatusCode)
	}

	resp, _ = client.Get(srv.URL + "/api/projects")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list want 200 got %d", resp.StatusCode)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/api/ -v`
Expected: FAIL（`New`/`Deps` 未定义）。

- [ ] **Step 3: 实现 `helpers.go`**

```go
// internal/api/helpers.go
package api

import (
	"os"
	"strings"
)

func ensureDir(d string) error { return os.MkdirAll(d, 0o755) }

func startsWithDotDot(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
```

- [ ] **Step 4: 实现 `api.go`**

```go
// internal/api/api.go
package api

import (
	"context"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"videoeditor/internal/auth"
	"videoeditor/internal/media"
	"videoeditor/internal/store"
	"videoeditor/internal/timeline"
)

type Deps struct {
	Store      *store.Store
	Auth       *auth.Auth
	FFmpegBin  string
	FFprobe    string
	DataDir    string
	MediaRoots []string
	FPS        int
}

type expState struct {
	Status string `json:"status"` // running|done|failed
	File   string `json:"file,omitempty"`
}

type server struct {
	d       Deps
	mu      sync.Mutex
	exports map[int64]*expState
}

const cookieName = "vsession"

// New 返回装配好的 http.Handler。
func New(d Deps) http.Handler {
	if d.FPS <= 0 {
		d.FPS = 30
	}
	s := &server{d: d, exports: map[int64]*expState{}}
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.POST("/api/login", s.login)
	r.POST("/api/logout", s.logout)
	authed := r.Group("/api", s.requireAuth)
	authed.POST("/projects", s.createProject)
	authed.GET("/projects", s.listProjects)
	authed.POST("/projects/:id/sources/import", s.importSource)
	authed.GET("/projects/:id/sources", s.listSources)
	authed.POST("/projects/:id/clips", s.appendClip)
	authed.GET("/projects/:id/clips", s.listClips)
	authed.POST("/projects/:id/export", s.export)
	authed.GET("/projects/:id/export", s.exportStatus)
	r.GET("/files/*path", s.serveFile)
	return r
}

func (s *server) requireAuth(c *gin.Context) {
	tok, err := c.Cookie(cookieName)
	if err != nil || !s.d.Auth.ValidSession(tok) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	c.Next()
}

func (s *server) login(c *gin.Context) {
	var body struct{ Username, Password string }
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if !s.d.Auth.Check(body.Username, body.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	tok := s.d.Auth.NewSession()
	c.SetCookie(cookieName, tok, 7*24*3600, "/", "", false, true) // HttpOnly
	c.JSON(http.StatusOK, gin.H{"username": body.Username})
}

func (s *server) logout(c *gin.Context) {
	if tok, err := c.Cookie(cookieName); err == nil {
		s.d.Auth.DropSession(tok)
	}
	c.SetCookie(cookieName, "", -1, "/", "", false, true)
	c.Status(http.StatusOK)
}

func (s *server) createProject(c *gin.Context) {
	var body struct{ Name string }
	c.BindJSON(&body)
	if body.Name == "" {
		body.Name = "Untitled"
	}
	p, err := s.d.Store.CreateProject(body.Name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, p)
}

func (s *server) listProjects(c *gin.Context) {
	list, err := s.d.Store.ListProjects()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"projects": list})
}

func (s *server) importSource(c *gin.Context) {
	pid := pathID(c)
	var body struct{ Path string }
	c.BindJSON(&body)
	if !s.pathAllowed(body.Path) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path not under media_roots"})
		return
	}
	src, err := s.d.Store.CreateSource(pid, body.Path)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	go s.generateProxy(src)
	c.JSON(http.StatusAccepted, src)
}

func (s *server) generateProxy(src *store.Source) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	proxy := filepath.Join(s.d.DataDir, "proxy", strconv.FormatInt(src.ID, 10)+".mp4")
	ensureDir(filepath.Dir(proxy))
	if err := media.Run(ctx, s.d.FFmpegBin, media.ProxyArgs(src.Path, proxy)); err != nil {
		s.d.Store.UpdateSourceProxy(src.ID, "", 0, "failed")
		return
	}
	dur, _ := media.ProbeDurationSec(ctx, s.d.FFprobe, proxy)
	s.d.Store.UpdateSourceProxy(src.ID, proxy, dur, "ready")
}

func (s *server) listSources(c *gin.Context) {
	list, err := s.d.Store.ListSources(pathID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sources": list})
}

func (s *server) appendClip(c *gin.Context) {
	pid := pathID(c)
	var body struct {
		SourceID int64 `json:"source_id"`
	}
	c.BindJSON(&body)
	src, err := s.d.Store.GetSource(body.SourceID)
	if err != nil || src.Status != "ready" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source not ready"})
		return
	}
	outFrame := timeline.SecondsToFrames(src.DurationSec, s.d.FPS)
	clip, err := s.d.Store.AppendClip(pid, body.SourceID, 0, outFrame)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, clip)
}

func (s *server) listClips(c *gin.Context) {
	list, err := s.d.Store.ListClips(pathID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"clips": list})
}

func (s *server) export(c *gin.Context) {
	pid := pathID(c)
	clips, _ := s.d.Store.ListClips(pid)
	if len(clips) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no clips"})
		return
	}
	var ec []media.ExportClip
	for _, cl := range clips {
		src, err := s.d.Store.GetSource(cl.SourceID)
		if err != nil || src.ProxyPath == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "source proxy missing"})
			return
		}
		ec = append(ec, media.ExportClip{
			ProxyPath: src.ProxyPath,
			InSec:     timeline.FramesToSeconds(cl.InFrame, s.d.FPS),
			OutSec:    timeline.FramesToSeconds(cl.OutFrame, s.d.FPS),
		})
	}
	out := filepath.Join(s.d.DataDir, "export", strconv.FormatInt(pid, 10)+".mp4")
	ensureDir(filepath.Dir(out))
	s.setExport(pid, &expState{Status: "running"})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
		defer cancel()
		if err := media.Run(ctx, s.d.FFmpegBin, media.ExportArgs(ec, out)); err != nil {
			s.setExport(pid, &expState{Status: "failed"})
			return
		}
		s.setExport(pid, &expState{Status: "done", File: "/files/export/" + strconv.FormatInt(pid, 10) + ".mp4"})
	}()
	c.JSON(http.StatusAccepted, gin.H{"status": "running"})
}

func (s *server) exportStatus(c *gin.Context) {
	s.mu.Lock()
	st := s.exports[pathID(c)]
	s.mu.Unlock()
	if st == nil {
		c.JSON(http.StatusOK, gin.H{"status": "idle"})
		return
	}
	c.JSON(http.StatusOK, st)
}

func (s *server) setExport(pid int64, st *expState) {
	s.mu.Lock()
	s.exports[pid] = st
	s.mu.Unlock()
}

func (s *server) serveFile(c *gin.Context) {
	rel := filepath.Clean(c.Param("path"))
	c.File(filepath.Join(s.d.DataDir, rel))
}

func pathID(c *gin.Context) int64 {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	return id
}

func (s *server) pathAllowed(p string) bool {
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	for _, root := range s.d.MediaRoots {
		rabs, _ := filepath.Abs(root)
		if rel, err := filepath.Rel(rabs, abs); err == nil && !startsWithDotDot(rel) {
			return true
		}
	}
	return false
}
```

- [ ] **Step 5: 运行确认通过**

Run: `go test ./internal/api/ -v`
Expected: PASS。

- [ ] **Step 6: 装配 `main.go`**

```go
// cmd/server/main.go
package main

import (
	"log"
	"net/http"
	"os"

	"videoeditor/internal/api"
	"videoeditor/internal/auth"
	"videoeditor/internal/config"
	"videoeditor/internal/store"
)

func main() {
	cfgPath := os.Getenv("CONFIG")
	if cfgPath == "" {
		cfgPath = "config.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if err := os.MkdirAll(cfg.Server.DataDir, 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}
	st, err := store.Open(cfg.Server.DataDir + "/app.db")
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	a := auth.New(cfg.Auth.Username, cfg.Auth.PasswordHash)
	h := api.New(api.Deps{
		Store: st, Auth: a,
		FFmpegBin: cfg.FFmpeg.Bin, FFprobe: cfg.FFmpeg.FFprobe,
		DataDir: cfg.Server.DataDir, MediaRoots: cfg.Server.MediaRoots,
		FPS: cfg.Project.DefaultFPS,
	})
	mux := http.NewServeMux()
	mux.Handle("/api/", h)
	mux.Handle("/files/", h)
	mux.Handle("/", http.FileServer(http.Dir("web/dist")))
	log.Printf("listening on %s", cfg.Server.Addr)
	log.Fatal(http.ListenAndServe(cfg.Server.Addr, mux))
}
```

- [ ] **Step 7: 整体编译 + 全测试**

Run: `go build ./... && go test ./... -short`
Expected: 编译通过，全部 PASS。

- [ ] **Step 8: Commit**

```bash
git add internal/api/ cmd/server/main.go
git commit -m "feat: HTTP API(登录/项目/导入/片段/导出)+main 装配"
```

---

## Task 7: 前端脚手架 + 移动优先画框

**Files:**
- Create: `web/`（Vite React-TS）, `web/src/app.css`, `web/vite.config.ts`, `web/src/setupTests.ts`

- [ ] **Step 1: 初始化 Vite 项目**

Run:
```bash
cd new_docket_cut
npm create vite@latest web -- --template react-ts
cd web && npm install
npm install -D vitest @testing-library/react @testing-library/jest-dom jsdom
```

- [ ] **Step 2: 配置 Vitest + 代理到后端**

```ts
// web/vite.config.ts
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  server: { proxy: { "/api": "http://localhost:8080", "/files": "http://localhost:8080" } },
  test: { environment: "jsdom", globals: true, setupFiles: "./src/setupTests.ts" },
});
```

```ts
// web/src/setupTests.ts
import "@testing-library/jest-dom";
```

- [ ] **Step 3: 移动优先画框 CSS**

```css
/* web/src/app.css */
:root { --phone-w: 384px; --phone-h: 792px; }
* { box-sizing: border-box; }
body { margin: 0; background: #111; font-family: system-ui, sans-serif; }
#root { display: flex; justify-content: center; }
.phone {
  width: min(100vw, var(--phone-w));
  min-height: min(100vh, var(--phone-h));
  background: #1c1c1e; color: #eee; padding: 12px;
}
button { min-height: 44px; min-width: 44px; font-size: 16px; }
input { min-height: 44px; font-size: 16px; width: 100%; }
.row { display: flex; gap: 8px; align-items: center; }
.list-item { padding: 12px; border-bottom: 1px solid #333; }
```

- [ ] **Step 4: 配置脚本并验证测试脚手架能跑**

```json
// web/package.json 的 "scripts" 设为：
"scripts": { "dev": "vite", "build": "tsc -b && vite build", "test": "vitest run" }
```
Run: `cd web && npm run test`
Expected: 0 测试，命令成功退出（exit 0）。

- [ ] **Step 5: Commit**

```bash
git add web/
git commit -m "chore: 前端 Vite+RTL 脚手架与移动优先画框"
```

---

## Task 8: 前端 API 客户端 + 登录页

**Files:**
- Create: `web/src/api.ts` + `web/src/api.test.ts`, `web/src/LoginPage.tsx` + `web/src/LoginPage.test.tsx`

- [ ] **Step 1: 写 api 客户端失败测试**

```ts
// web/src/api.test.ts
import { describe, it, expect, vi } from "vitest";
import { login, listProjects } from "./api";

describe("api", () => {
  it("login posts credentials", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ username: "admin" }) });
    vi.stubGlobal("fetch", fetchMock);
    const r = await login("admin", "pw");
    expect(r.username).toBe("admin");
    expect(fetchMock).toHaveBeenCalledWith("/api/login", expect.objectContaining({ method: "POST" }));
  });

  it("listProjects returns array", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, json: async () => ({ projects: [{ id: 1, name: "P" }] }) }));
    const r = await listProjects();
    expect(r[0].name).toBe("P");
  });
});
```

- [ ] **Step 2: 运行确认失败**

Run: `cd web && npm run test`
Expected: FAIL（`./api` 未定义导出）。

- [ ] **Step 3: 实现 `api.ts`**

```ts
// web/src/api.ts
export type Project = { id: number; name: string };
export type Source = { id: number; status: string; proxy_path: string; duration_sec: number; path: string };
export type Clip = { id: number; source_id: number; sort_order: number; in_frame: number; out_frame: number };

async function j<T>(res: Response): Promise<T> {
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json() as Promise<T>;
}
const post = (url: string, body?: unknown) =>
  fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: body ? JSON.stringify(body) : undefined });

export const login = (username: string, password: string) =>
  post("/api/login", { username, password }).then(j<{ username: string }>);
export const logout = () => post("/api/logout");
export const createProject = (name: string) => post("/api/projects", { name }).then(j<Project>);
export const listProjects = () => fetch("/api/projects").then(j<{ projects: Project[] }>).then((r) => r.projects ?? []);
export const importSource = (pid: number, path: string) => post(`/api/projects/${pid}/sources/import`, { path }).then(j<Source>);
export const listSources = (pid: number) => fetch(`/api/projects/${pid}/sources`).then(j<{ sources: Source[] }>).then((r) => r.sources ?? []);
export const appendClip = (pid: number, sourceId: number) => post(`/api/projects/${pid}/clips`, { source_id: sourceId }).then(j<Clip>);
export const listClips = (pid: number) => fetch(`/api/projects/${pid}/clips`).then(j<{ clips: Clip[] }>).then((r) => r.clips ?? []);
export const startExport = (pid: number) => post(`/api/projects/${pid}/export`);
export const exportStatus = (pid: number) => fetch(`/api/projects/${pid}/export`).then(j<{ status: string; file?: string }>);
```

- [ ] **Step 4: 运行确认通过**

Run: `cd web && npm run test`
Expected: api 测试 PASS。

- [ ] **Step 5: 登录页失败测试**

```tsx
// web/src/LoginPage.test.tsx
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { LoginPage } from "./LoginPage";

vi.mock("./api", () => ({ login: vi.fn().mockResolvedValue({ username: "admin" }) }));

describe("LoginPage", () => {
  it("calls onLoggedIn after submit", async () => {
    const onLoggedIn = vi.fn();
    render(<LoginPage onLoggedIn={onLoggedIn} />);
    fireEvent.change(screen.getByPlaceholderText("用户名"), { target: { value: "admin" } });
    fireEvent.change(screen.getByPlaceholderText("密码"), { target: { value: "pw" } });
    fireEvent.click(screen.getByText("登录"));
    await waitFor(() => expect(onLoggedIn).toHaveBeenCalled());
  });
});
```

- [ ] **Step 6: 实现 `LoginPage.tsx`**

```tsx
// web/src/LoginPage.tsx
import { useState } from "react";
import { login } from "./api";

export function LoginPage({ onLoggedIn }: { onLoggedIn: () => void }) {
  const [u, setU] = useState("");
  const [p, setP] = useState("");
  const [err, setErr] = useState("");
  async function submit() {
    try { await login(u, p); onLoggedIn(); }
    catch { setErr("登录失败"); }
  }
  return (
    <div className="phone">
      <h2>登录</h2>
      <input placeholder="用户名" value={u} onChange={(e) => setU(e.target.value)} />
      <div style={{ height: 8 }} />
      <input placeholder="密码" type="password" value={p} onChange={(e) => setP(e.target.value)} />
      <div style={{ height: 12 }} />
      <button onClick={submit}>登录</button>
      {err && <p style={{ color: "salmon" }}>{err}</p>}
    </div>
  );
}
```

- [ ] **Step 7: 运行确认通过 + Commit**

Run: `cd web && npm run test`
Expected: PASS。
```bash
git add web/src/api.ts web/src/api.test.ts web/src/LoginPage.tsx web/src/LoginPage.test.tsx
git commit -m "feat: 前端 API 客户端 + 登录页"
```

---

## Task 9: 项目列表/新建页

**Files:**
- Create: `web/src/ProjectsPage.tsx` + `web/src/ProjectsPage.test.tsx`

- [ ] **Step 1: 失败测试**

```tsx
// web/src/ProjectsPage.test.tsx
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { ProjectsPage } from "./ProjectsPage";

vi.mock("./api", () => ({
  listProjects: vi.fn().mockResolvedValue([{ id: 1, name: "Alpha" }]),
  createProject: vi.fn().mockResolvedValue({ id: 2, name: "Beta" }),
}));

describe("ProjectsPage", () => {
  it("lists projects and opens one", async () => {
    const onOpen = vi.fn();
    render(<ProjectsPage onOpen={onOpen} />);
    await waitFor(() => screen.getByText("Alpha"));
    fireEvent.click(screen.getByText("Alpha"));
    expect(onOpen).toHaveBeenCalledWith(1);
  });
});
```

- [ ] **Step 2: 运行确认失败**

Run: `cd web && npm run test`
Expected: FAIL。

- [ ] **Step 3: 实现 `ProjectsPage.tsx`**

```tsx
// web/src/ProjectsPage.tsx
import { useEffect, useState } from "react";
import { listProjects, createProject, Project } from "./api";

export function ProjectsPage({ onOpen }: { onOpen: (id: number) => void }) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [name, setName] = useState("");
  async function refresh() { setProjects(await listProjects()); }
  useEffect(() => { refresh(); }, []);
  async function create() {
    if (!name) return;
    await createProject(name); setName(""); refresh();
  }
  return (
    <div className="phone">
      <h2>项目</h2>
      <div className="row">
        <input placeholder="新项目名" value={name} onChange={(e) => setName(e.target.value)} />
        <button onClick={create}>新建</button>
      </div>
      {projects.map((p) => (
        <div key={p.id} className="list-item" onClick={() => onOpen(p.id)}>{p.name}</div>
      ))}
    </div>
  );
}
```

- [ ] **Step 4: 运行确认通过 + Commit**

Run: `cd web && npm run test`
Expected: PASS。
```bash
git add web/src/ProjectsPage.tsx web/src/ProjectsPage.test.tsx
git commit -m "feat: 项目列表/新建页"
```

---

## Task 10: 编辑页（导入→加时间线→导出→播放）+ 入口装配

**Files:**
- Create: `web/src/EditorPage.tsx` + `web/src/EditorPage.test.tsx`
- Modify: `web/src/main.tsx`；Create: `web/src/App.tsx`

- [ ] **Step 1: 失败测试（列素材→添加 ready 源→出现片段）**

```tsx
// web/src/EditorPage.test.tsx
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { EditorPage } from "./EditorPage";

vi.mock("./api", () => ({
  listSources: vi.fn().mockResolvedValue([{ id: 5, status: "ready", proxy_path: "/data/p/5.mp4", duration_sec: 5, path: "/media/a.mp4" }]),
  listClips: vi.fn().mockResolvedValueOnce([]).mockResolvedValue([{ id: 9, source_id: 5, sort_order: 0, in_frame: 0, out_frame: 150 }]),
  importSource: vi.fn().mockResolvedValue({ id: 5, status: "pending" }),
  appendClip: vi.fn().mockResolvedValue({ id: 9, source_id: 5, sort_order: 0, in_frame: 0, out_frame: 150 }),
  startExport: vi.fn().mockResolvedValue({}),
  exportStatus: vi.fn().mockResolvedValue({ status: "done", file: "/files/export/1.mp4" }),
}));

describe("EditorPage", () => {
  it("adds a ready source to the timeline", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => screen.getByText(/a.mp4/));
    fireEvent.click(screen.getByText("添加到时间线"));
    await waitFor(() => screen.getByText(/片段 #9/));
  });
});
```

- [ ] **Step 2: 运行确认失败**

Run: `cd web && npm run test`
Expected: FAIL。

- [ ] **Step 3: 实现 `EditorPage.tsx`**

```tsx
// web/src/EditorPage.tsx
import { useEffect, useState } from "react";
import { listSources, listClips, importSource, appendClip, startExport, exportStatus, Source, Clip } from "./api";

export function EditorPage({ projectId, onBack }: { projectId: number; onBack: () => void }) {
  const [sources, setSources] = useState<Source[]>([]);
  const [clips, setClips] = useState<Clip[]>([]);
  const [path, setPath] = useState("");
  const [exportFile, setExportFile] = useState("");
  const [exporting, setExporting] = useState(false);

  async function refresh() {
    setSources(await listSources(projectId));
    setClips(await listClips(projectId));
  }
  useEffect(() => { refresh(); }, [projectId]);

  async function doImport() { if (path) { await importSource(projectId, path); setPath(""); setTimeout(refresh, 1000); } }
  async function add(srcId: number) { await appendClip(projectId, srcId); refresh(); }
  async function doExport() {
    setExporting(true); setExportFile("");
    await startExport(projectId);
    const poll = setInterval(async () => {
      const st = await exportStatus(projectId);
      if (st.status === "done" && st.file) { setExportFile(st.file); setExporting(false); clearInterval(poll); }
      if (st.status === "failed") { setExporting(false); clearInterval(poll); }
    }, 1500);
  }

  const firstReady = sources.find((s) => s.status === "ready");
  return (
    <div className="phone">
      <div className="row"><button onClick={onBack}>← 项目</button><h3>编辑器</h3></div>

      {firstReady && <video src={`/files/proxy/${firstReady.id}.mp4`} controls style={{ width: "100%", background: "#000" }} />}

      <h4>素材</h4>
      <div className="row">
        <input placeholder="/media/xxx.mp4" value={path} onChange={(e) => setPath(e.target.value)} />
        <button onClick={doImport}>导入</button>
      </div>
      {sources.map((s) => (
        <div key={s.id} className="list-item row" style={{ justifyContent: "space-between" }}>
          <span>{s.path.split("/").pop()} [{s.status}]</span>
          <button disabled={s.status !== "ready"} onClick={() => add(s.id)}>添加到时间线</button>
        </div>
      ))}

      <h4>时间线</h4>
      {clips.map((c) => <div key={c.id} className="list-item">片段 #{c.id}（源 {c.source_id}，{c.out_frame - c.in_frame} 帧）</div>)}

      <div style={{ height: 12 }} />
      <button disabled={clips.length === 0 || exporting} onClick={doExport}>{exporting ? "导出中…" : "导出"}</button>
      {exportFile && <video src={exportFile} controls style={{ width: "100%", marginTop: 8, background: "#000" }} />}
    </div>
  );
}
```

- [ ] **Step 4: 实现入口 `App.tsx` + 改 `main.tsx`**

```tsx
// web/src/App.tsx
import { useState } from "react";
import "./app.css";
import { LoginPage } from "./LoginPage";
import { ProjectsPage } from "./ProjectsPage";
import { EditorPage } from "./EditorPage";

export default function App() {
  const [authed, setAuthed] = useState(false);
  const [projectId, setProjectId] = useState<number | null>(null);
  if (!authed) return <LoginPage onLoggedIn={() => setAuthed(true)} />;
  if (projectId == null) return <ProjectsPage onOpen={setProjectId} />;
  return <EditorPage projectId={projectId} onBack={() => setProjectId(null)} />;
}
```

```tsx
// web/src/main.tsx
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";

createRoot(document.getElementById("root")!).render(<StrictMode><App /></StrictMode>);
```

- [ ] **Step 5: 运行全部前端测试 + 构建**

Run: `cd web && npm run test && npm run build`
Expected: 测试 PASS；`web/dist` 产出。

- [ ] **Step 6: Commit**

```bash
git add web/src/
git commit -m "feat: 编辑页(导入/加时间线/导出/预览)+入口装配"
```

---

## Task 11: Docker 打包（含 QSV）

**Files:**
- Create: `Dockerfile`, `docker-compose.yml`

- [ ] **Step 1: 写 Dockerfile（多阶段：构建前后端 + 运行含 ffmpeg）**

```dockerfile
# Dockerfile
# --- 前端构建 ---
FROM node:20 AS web
WORKDIR /web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- 后端构建 ---
FROM golang:1.22 AS gobuild
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

# --- 运行（带 QSV 的 ffmpeg：jellyfin-ffmpeg）---
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates wget gnupg && \
    wget -O /tmp/ff.deb https://repo.jellyfin.org/files/ffmpeg/debian/latest-6.x/amd64/jellyfin-ffmpeg6_6.0.1-7-bookworm_amd64.deb && \
    apt-get install -y /tmp/ff.deb && rm /tmp/ff.deb && \
    rm -rf /var/lib/apt/lists/*
ENV PATH="/usr/lib/jellyfin-ffmpeg:${PATH}"
COPY --from=gobuild /out/server /app/server
COPY --from=web /web/dist /app/web/dist
WORKDIR /app
EXPOSE 8080
CMD ["/app/server"]
```

> 备注：`config.yaml` 里把 `ffmpeg.bin`/`ffprobe` 设为 `ffmpeg`/`ffprobe`（jellyfin-ffmpeg 已加入 PATH）。若上面 deb 链接失效，换成 `apt-get install -y ffmpeg intel-media-va-driver-non-free`。QSV 需宿主透传 `/dev/dri`。

- [ ] **Step 2: 写 compose（透传 /dev/dri，挂载媒体与数据）**

```yaml
# docker-compose.yml
services:
  app:
    build: .
    ports: ["8080:8080"]
    devices: ["/dev/dri:/dev/dri"]   # QSV 硬编
    environment: { CONFIG: "/app/config.yaml" }
    volumes:
      - ./config.yaml:/app/config.yaml:ro
      - ./media:/app/media:ro         # 源视频（白名单根）
      - ./data:/app/data              # 代理/导出/db
```

- [ ] **Step 3: 准备运行配置与素材**

Run:
```bash
cp config.example.yaml config.yaml
# 编辑 config.yaml：media_roots: ["/app/media"]，data_dir: "/app/data"
mkdir -p media data
ffmpeg -f lavfi -i testsrc=size=1280x720:rate=30:duration=5 -pix_fmt yuv420p media/sample.mp4
```

- [ ] **Step 4: 构建并启动**

Run: `docker compose up --build -d && docker compose logs -f app`
Expected: 日志出现 `listening on :8080`。

- [ ] **Step 5: Commit**

```bash
git add Dockerfile docker-compose.yml config.example.yaml
git commit -m "chore: Docker 打包(含 QSV ffmpeg)与 compose"
```

---

## Task 12: 真实浏览器端到端验证（P-09，电脑 + 手机）

**Files:** Create: `docs/test/walking-skeleton-verification-2026-06-02.md`

- [ ] **Step 1: 后端 + 前端全量自动化测试**

Run:
```bash
go test ./... -short
cd web && npm run test && cd ..
```
Expected: 全 PASS。

- [ ] **Step 2: 电脑浏览器端到端（活容器）**

逐项确认：
1. 打开 `http://localhost:8080` → 出现**手机竖屏画框**（F-15）。
2. 用 `admin/admin` 登录 → 进入项目页。
3. 新建项目 "demo" → 出现在列表 → 点开进编辑器。
4. 导入框输入 `/app/media/sample.mp4` → 点导入 → 素材出现，状态由 `pending`→`ready`（约数秒，刷新可见）。
5. 预览区 `<video>` 能播放该代理。
6. 点"添加到时间线" → 时间线出现"片段 #N"。
7. 点"导出" → "导出中…" → 完成后出现结果 `<video>` 能播放。

Expected: 7 步全部通过；控制台无报错（登录前 401 属预期）。

- [ ] **Step 3: 手机浏览器验证（同局域网 / Tailscale）**

鸿蒙手机浏览器打开 `http://<NAS-IP>:8080`，重复 Step 2 的 1–7。重点确认：手机竖屏布局正常、按钮 ≥44pt 易点、全链路可用。

- [ ] **Step 4: 记录验证结果**

写 `docs/test/walking-skeleton-verification-2026-06-02.md`：记录电脑 + 手机两端 7 步结果、ffmpeg 是否走 QSV（看容器日志/输出含 `qsv`）、发现的问题。文件头部含修订历史。

- [ ] **Step 5: Commit**

```bash
git add docs/test/
git commit -m "test: 走路骨架电脑+手机浏览器端到端验证记录"
```

---

## 完成标准（本计划）

- 后端 `go test ./... -short` 全绿；前端 `npm run test` 全绿；`media` 真实 ffmpeg 集成测试在有 ffmpeg 时 PASS。
- Docker 内 `登录 → 建项目 → 导入(代理就绪) → 加时间线 → 导出 → 播放` 在**电脑与手机浏览器**均真实跑通（P-09）。
- 移动优先手机画框生效（F-15）。
- 代码 DRY/YAGNI，每任务独立提交。

下一份计划（切片 2：源导入 + 代理/抽帧流水线）在本骨架之上展开：480p 弱网代理、条带/帧图、quick_hash 去重、并发队列、VFR/旋转/HDR、WebSocket 进度。
