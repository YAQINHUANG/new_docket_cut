# P1 第三批：定格+倒放+标记点 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现 L-14 定格 Freeze（当前帧定格成静帧片段）、L-15 倒放 Reverse（片段倒放播放）、L-16 标记点 Markers（时间线上添加标记点便于定位）。

**Architecture:** 定格通过在时间线插入一个单帧片段（in_frame=out_frame=当前帧）实现；倒放通过 clip 新增 `reverse` 布尔字段，导出时用 `reverse` 滤镜；标记点存储在独立的 `markers` 表（project_id, position_sec, label, color），前端在 Timeline canvas 上渲染标记线。

**Tech Stack:** Go (Gin/SQLite)、React (Vite/TS)、FFmpeg (reverse 滤镜)

---

## File Structure

- Modify: `internal/store/store.go` — Clip 新增 `reverse` 字段；新增 markers 表 CRUD
- Modify: `internal/timeline/ops.go` — TClip 新增 `Reverse` 字段；新增 FreezeClip 纯函数
- Modify: `internal/api/api.go` — 转换函数 + freeze/reverse API + markers CRUD API
- Modify: `internal/media/export.go` — ExportClipV2 新增 `Reverse` 字段；filter_complex 添加 reverse
- Modify: `web/src/api.ts` — Clip 类型 + Marker 类型 + API 函数
- Modify: `web/src/timelineMath.ts` — freezeClip 辅助函数
- Modify: `web/src/Timeline.tsx` — 标记点渲染
- Modify: `web/src/EditorPage.tsx` — freeze/reverse/marker 状态 + 操作
- Modify: `web/src/ParamPanel.tsx` — reverse 开关
- Modify: `web/src/ClipToolbar.tsx` — freeze 按钮

---

### Task 1: DB 迁移 + 后端结构体扩展

**Files:**
- Modify: `internal/store/store.go`
- Modify: `internal/timeline/ops.go`

- [ ] **Step 1: Clip/ClipInput/TClip 新增 Reverse 字段**

在三个结构体末尾添加 `Reverse bool` 字段。

- [ ] **Step 2: ensureColumn 迁移**

```go
{"reverse", "INTEGER NOT NULL DEFAULT 0"},
```

- [ ] **Step 3: 更新 SQL 语句**

AppendClipWithFPS INSERT、ListClips SELECT+Scan、ReplaceClips UPDATE/INSERT 都需要添加 reverse 字段。

- [ ] **Step 4: 新增 markers 表**

```go
s.db.Exec(`CREATE TABLE IF NOT EXISTS markers(
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL,
    position_sec REAL NOT NULL,
    label TEXT NOT NULL DEFAULT '',
    color TEXT NOT NULL DEFAULT '#ff9500',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
)`)
```

- [ ] **Step 5: 新增 Marker 结构体和 CRUD**

```go
type Marker struct {
    ID         int64   `json:"id"`
    ProjectID  int64   `json:"project_id"`
    PositionSec float64 `json:"position_sec"`
    Label      string  `json:"label"`
    Color      string  `json:"color"`
}

func (s *Store) ListMarkers(projectID int64) ([]Marker, error)
func (s *Store) AddMarker(projectID int64, pos float64, label, color string) (*Marker, error)
func (s *Store) DeleteMarker(id int64) error
```

- [ ] **Step 6: 更新转换函数**

toTClips/toClipInputs/clipsToInputs 添加 Reverse 字段。

- [ ] **Step 7: 编写测试并运行**

Run: `go test ./... -short`
Expected: PASS

- [ ] **Step 8: Commit**

```bash
git add -A
git commit -m "feat: clips 新增 reverse 字段 + markers 表 — DB迁移+结构体+CRUD"
```

---

### Task 2: 导出 filter_complex — reverse 滤镜

**Files:**
- Modify: `internal/media/export.go`
- Modify: `internal/api/api.go`

- [ ] **Step 1: ExportClipV2 新增 Reverse 字段**

- [ ] **Step 2: filter_complex 添加 reverse**

在视频链 `setpts` 之后添加 `reverse` 滤镜（倒放视频），在音频链 `atempo` 之后添加 `areverse`（倒放音频）：

```go
if c.Reverse {
    fc.WriteString(",reverse")
}
```

注意：reverse 滤镜需要整个片段在内存中，大文件可能 OOM。需在文档中标注限制。

- [ ] **Step 3: 更新 export handler 传递 Reverse**

- [ ] **Step 4: 编写测试**

测试 reverse=true 时 filter_complex 包含 `reverse` 和 `areverse`。

Run: `go test ./internal/media/ -run TestExportReverse -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add -A
git commit -m "feat: 导出 filter_complex 应用 reverse/areverse 滤镜"
```

---

### Task 3: API 端点 — freeze + reverse + markers

**Files:**
- Modify: `internal/api/api.go`

- [ ] **Step 1: freeze 端点**

`POST /api/projects/:id/clips/:cid/freeze` — 在当前帧位置将片段一分为二，中间插入一个单帧定格片段：

```go
func (s *server) freezeClipHandler(c *gin.Context) {
    // 1. 获取当前片段
    // 2. 获取冻结帧号（body.frame）
    // 3. Split(clips, cid, frame) → 左半段 + 右半段
    // 4. 在中间插入新片段：in_frame=frame, out_frame=frame+1, source_id 同原片段
    // 5. PushHistory + ReplaceClips
}
```

- [ ] **Step 2: reverse 端点**

`PATCH /api/projects/:id/clips/:cid/reverse` — 切换片段倒放：

```go
func (s *server) setClipReverse(c *gin.Context) {
    // body: { reverse: bool }
    // 更新 clip.Reverse，PushHistory + ReplaceClips
}
```

- [ ] **Step 3: markers CRUD 端点**

```go
authed.GET("/projects/:id/markers", s.listMarkers)
authed.POST("/projects/:id/markers", s.addMarker)
authed.DELETE("/projects/:id/markers/:mid", s.deleteMarker)
```

- [ ] **Step 4: 注册路由**

- [ ] **Step 5: 编写测试并运行**

Run: `go test ./... -short`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add -A
git commit -m "feat: freeze/reverse/markers API 端点"
```

---

### Task 4: 前端 — 类型 + API + Timeline 标记点

**Files:**
- Modify: `web/src/api.ts`
- Modify: `web/src/Timeline.tsx`
- Modify: `web/src/ClipToolbar.tsx`
- Modify: `web/src/ParamPanel.tsx`
- Modify: `web/src/EditorPage.tsx`

- [ ] **Step 1: api.ts 扩展**

Clip 类型添加 `reverse?: boolean`。新增 Marker 类型和相关 API 函数。

- [ ] **Step 2: Timeline 标记点渲染**

在 Canvas 上渲染标记线（竖线 + 标签），点击标记线跳转到该位置。

- [ ] **Step 3: ClipToolbar 添加 Freeze 按钮**

- [ ] **Step 4: ParamPanel 添加 Reverse 开关**

- [ ] **Step 5: EditorPage 状态管理**

markers state + load/save；freeze 操作调用 API 后 refresh；reverse toggle 调用 API。

- [ ] **Step 6: 更新测试**

Run: `cd web && npx vitest run`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add -A
git commit -m "feat: 前端 freeze/reverse/markers 功能"
```

---

### Task 5: 全量测试 + 构建验证

- [ ] **Step 1: Go 全量测试**

Run: `go test ./... -short`
Expected: All PASS

- [ ] **Step 2: 前端测试 + TypeScript + 构建**

Run: `cd web && npx vitest run && npx tsc -b && npm run build`
Expected: All PASS

- [ ] **Step 3: Commit**

```bash
git add -A
git commit -m "test: 全量测试通过 — P1 第三批定格/倒放/标记点"
```

---

## Self-Review

### Spec coverage
- L-14 定格 Freeze: Task 1 (DB) + Task 3 (freeze API) + Task 4 (ClipToolbar freeze 按钮) ✅
- L-15 倒放 Reverse: Task 1 (reverse 字段) + Task 2 (reverse 滤镜) + Task 3 (reverse API) + Task 4 (ParamPanel 开关) ✅
- L-16 标记点 Markers: Task 1 (markers 表) + Task 3 (markers API) + Task 4 (Timeline 渲染) ✅

### Placeholder scan
- No TBD/TODO found. All steps have concrete code or clear specifications.

### Type consistency
- `Reverse bool` used consistently across TClip, Clip, ClipInput, ExportClipV2, Clip (TS).
- `Marker` struct/type consistent across store.go and api.ts.
