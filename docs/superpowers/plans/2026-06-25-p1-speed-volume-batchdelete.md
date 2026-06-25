# P1 功能增强第一批：调速+音量+批量删除 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为已完成的 P0 首版核心增加三个 P1 功能：片段调速持久化+导出(L-01)、每段音量/静音(L-03)、批量删除(L-13)。

**Architecture:** 三个功能共享 clips 表扩展（speed/volume/muted 三列），后端全链路传递（store→ops→api→export），前端在现有 ParamPanel/PreviewPlayer/EditorPage 上扩展。L-01 和 L-03 改导出 filter_complex，L-13 纯前端多选+API。

**Tech Stack:** Go (Gin) + React (Vite/TS) + SQLite + FFmpeg

**对应需求:** `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V7 §10 L-01/L-03/L-13

---

## 文件结构

### 后端修改
- `internal/store/store.go` — Clip/ClipInput 结构体扩展 speed/volume/muted；SQL 语句更新；迁移函数
- `internal/timeline/ops.go` — TClip 结构体扩展；Split/Duplicate 继承新字段
- `internal/api/api.go` — 转换函数传递新字段；新增 speed/volume API 端点；导出 handler 传递新字段；批量删除端点
- `internal/media/export.go` — ExportClipV2 扩展；filter_complex 应用 setpts/atempo/volume

### 前端修改
- `web/src/api.ts` — Clip 类型扩展；新增 apiSetSpeed/apiSetVolume/batchDeleteClips
- `web/src/timelineMath.ts` — clipDurSec 除以 speed
- `web/src/PreviewPlayer.tsx` — speed 与 currentClip 同步持久化
- `web/src/ParamPanel.tsx` — 新增音量滑杆+静音按钮
- `web/src/EditorPage.tsx` — speed/volume 状态管理+持久化；多选模式+批量删除
- `web/src/Timeline.tsx` — 多选渲染高亮

### 测试
- `internal/timeline/ops_test.go` — Split/Duplicate 继承 speed/volume/muted
- `internal/media/export_test.go` — filter_complex 含 setpts/atempo/volume
- `web/src/timelineMath.test.ts` — clipDurSec 除以 speed

---

## Task 1: DB 迁移 + 后端结构体扩展

**Files:**
- Modify: `internal/store/store.go` (Clip/ClipInput 结构体、ensureColumn、AppendClipWithFPS、ListClips、ReplaceClips、snapshotClips)
- Modify: `internal/timeline/ops.go` (TClip 结构体)
- Test: `internal/timeline/ops_test.go`

- [ ] **Step 1: 写失败测试 — Split 继承 speed/volume/muted**

在 `internal/timeline/ops_test.go` 添加测试：

```go
func TestSplitInheritsSpeedVolumeMuted(t *testing.T) {
	clips := []TClip{
		{ID: 1, SourceID: 1, In: 0, Out: 100, Speed: 2.0, Volume: 0.5, Muted: true},
	}
	out, err := Split(clips, 1, 50)
	if err != nil {
		t.Fatalf("Split failed: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 clips, got %d", len(out))
	}
	// 右半段应继承 speed/volume/muted
	if out[1].Speed != 2.0 {
		t.Errorf("right half speed: got %v, want 2.0", out[1].Speed)
	}
	if out[1].Volume != 0.5 {
		t.Errorf("right half volume: got %v, want 0.5", out[1].Volume)
	}
	if !out[1].Muted {
		t.Errorf("right half muted: got false, want true")
	}
}

func TestDuplicateInheritsSpeedVolumeMuted(t *testing.T) {
	clips := []TClip{
		{ID: 1, SourceID: 1, In: 0, Out: 100, Speed: 0.5, Volume: 1.5, Muted: true},
	}
	out, err := Duplicate(clips, 1)
	if err != nil {
		t.Fatalf("Duplicate failed: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 clips, got %d", len(out))
	}
	if out[1].Speed != 0.5 {
		t.Errorf("duplicate speed: got %v, want 0.5", out[1].Speed)
	}
	if out[1].Volume != 1.5 {
		t.Errorf("duplicate volume: got %v, want 1.5", out[1].Volume)
	}
	if !out[1].Muted {
		t.Errorf("duplicate muted: got false, want true")
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test ./internal/timeline/ -run TestSplitInheritsSpeedVolumeMuted -v`
Expected: FAIL — `unknown field Speed` 或编译错误

- [ ] **Step 3: 扩展 TClip 结构体**

在 `internal/timeline/ops.go` 的 TClip 结构体添加三个字段：

```go
type TClip struct {
	ID       int64   `json:"id"`
	SourceID int64   `json:"source_id"`
	In       int     `json:"in_frame"`
	Out      int     `json:"out_frame"`
	TX       float64 `json:"tx"`
	TY       float64 `json:"ty"`
	Scale    float64 `json:"scale"`
	Rotation float64 `json:"rotation"`
	FitMode  string  `json:"fit_mode"`
	FlipH    bool    `json:"flip_h"`
	FlipV    bool    `json:"flip_v"`
	GroupID  int64   `json:"group_id"`
	FrameFPS int     `json:"frame_fps"`
	Speed    float64 `json:"speed"`
	Volume   float64 `json:"volume"`
	Muted    bool    `json:"muted"`
}
```

- [ ] **Step 4: Split/Duplicate 继承新字段**

在 `internal/timeline/ops.go` 的 `Split` 函数中，右半段已复制全部字段（`c` 的副本），确保 Speed/Volume/Muted 被继承。检查 Split 函数第 43-63 行，右半段创建方式为 `cs[i]` 的副本修改 In/Out/ID，因此自动继承。无需额外代码。

`Duplicate` 同理 — 复制 `cs[i]` 并置 ID=0，自动继承。

- [ ] **Step 5: 扩展 store.Clip 和 ClipInput 结构体**

在 `internal/store/store.go` 的 Clip 结构体（第 62-78 行）末尾添加：

```go
type Clip struct {
	// ... 现有字段 ...
	FrameFPS int     `json:"frame_fps"`
	Speed    float64 `json:"speed"`
	Volume   float64 `json:"volume"`
	Muted    bool    `json:"muted"`
}
```

ClipInput 结构体（第 80-94 行）同样添加：

```go
type ClipInput struct {
	// ... 现有字段 ...
	FrameFPS int     `json:"frame_fps"`
	Speed    float64 `json:"speed"`
	Volume   float64 `json:"volume"`
	Muted    bool    `json:"muted"`
}
```

- [ ] **Step 6: 添加 ensureColumn 迁移**

在 `internal/store/store.go` 的 `Open` 函数中，现有 `ensureColumn("clips", "frame_fps", ...)` 之后添加：

```go
ensureColumn("clips", "speed", "REAL NOT NULL DEFAULT 1.0")
ensureColumn("clips", "volume", "REAL NOT NULL DEFAULT 1.0")
ensureColumn("clips", "muted", "INTEGER NOT NULL DEFAULT 0")
```

- [ ] **Step 7: 更新 AppendClipWithFPS SQL**

在 `internal/store/store.go` 的 `AppendClipWithFPS` 函数（第 356-379 行），INSERT 语句添加 speed/volume/muted：

```go
r, err := tx.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,frame_fps,speed,volume,muted) VALUES(?,?,?,?,?,0,0,1,0,'contain',0,0,?,1.0,1.0,0)",
    projectID, sourceID, inFrame, outFrame, next, frameFPS)
```

返回的 Clip 也需设置默认值：

```go
return &Clip{ID: id, ProjectID: projectID, SourceID: sourceID, InFrame: inFrame, OutFrame: outFrame, SortOrder: next,
    Scale: 1, FitMode: "contain", FrameFPS: frameFPS, Speed: 1.0, Volume: 1.0, Muted: false}, nil
```

- [ ] **Step 8: 更新 ListClips SQL**

在 `internal/store/store.go` 的 `ListClips` 函数（第 381-396 行），SELECT 和 Scan 添加三个字段：

```go
rows, err := s.db.Query("SELECT id,project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id,frame_fps,speed,volume,muted FROM clips WHERE project_id=? ORDER BY sort_order", projectID)
```

Scan 添加：

```go
if err := rows.Scan(&c.ID, &c.ProjectID, &c.SourceID, &c.InFrame, &c.OutFrame, &c.SortOrder, &c.TX, &c.TY, &c.Scale, &c.Rotation, &c.FitMode, &c.FlipH, &c.FlipV, &c.GroupID, &c.FrameFPS, &c.Speed, &c.Volume, &c.Muted); err != nil {
```

- [ ] **Step 9: 更新 ReplaceClips SQL**

在 `internal/store/store.go` 的 `ReplaceClips` 函数（第 459-532 行），三个分支的 SQL 都需添加 speed/volume/muted：

UPDATE 分支：
```go
if _, err := tx.Exec(`UPDATE clips SET source_id=?,in_frame=?,out_frame=?,sort_order=?,tx=?,ty=?,scale=?,rotation=?,fit_mode=?,flip_h=?,flip_v=?,group_id=?,frame_fps=?,speed=?,volume=?,muted=? WHERE id=? AND project_id=?`,
    c.SourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID, c.FrameFPS, nzf(c.Speed, 1.0), nzf(c.Volume, 1.0), c.Muted, c.ID, projectID); err != nil {
```

显式 ID INSERT 分支：
```go
if _, err := tx.Exec("INSERT INTO clips(id,project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id,frame_fps,speed,volume,muted) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
    c.ID, projectID, c.SourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID, c.FrameFPS, nzf(c.Speed, 1.0), nzf(c.Volume, 1.0), c.Muted); err != nil {
```

自动 ID INSERT 分支：
```go
if _, err := tx.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id,frame_fps,speed,volume,muted) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
    projectID, c.SourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID, c.FrameFPS, nzf(c.Speed, 1.0), nzf(c.Volume, 1.0), c.Muted); err != nil {
```

在文件中添加辅助函数 `nzf`（零值回退）：

```go
// nzf 零值回退默认值（用于 float64 字段）
func nzf(v, def float64) float64 {
	if v == 0 {
		return def
	}
	return v
}
```

- [ ] **Step 10: 更新 snapshotClips**

在 `internal/store/store.go` 的 `snapshotClips` 函数中，确保 SELECT 和 Scan 包含 speed/volume/muted（与 ListClips 一致）。

- [ ] **Step 11: 运行测试验证通过**

Run: `go test ./internal/timeline/ -run TestSplitInheritsSpeedVolumeMuted -v && go test ./internal/store/ -short -v`
Expected: PASS

- [ ] **Step 12: Commit**

```bash
git add internal/store/store.go internal/timeline/ops.go internal/timeline/ops_test.go
git commit -m "feat: clips 表扩展 speed/volume/muted 字段 — DB迁移+结构体+SQL"
```

---

## Task 2: 后端转换函数 + API 端点

**Files:**
- Modify: `internal/api/api.go` (toTClips/toClipInputs/clipsToInputs、新增 speed/volume 端点、批量删除端点)
- Modify: `internal/timeline/ops.go` (InsertAfter 默认值)

- [ ] **Step 1: 更新转换函数**

在 `internal/api/api.go` 的 `toTClips` 函数（第 901-909 行）添加 Speed/Volume/Muted：

```go
func toTClips(clips []store.Clip) []timeline.TClip {
	out := make([]timeline.TClip, len(clips))
	for i, c := range clips {
		out[i] = timeline.TClip{ID: c.ID, SourceID: c.SourceID, In: c.InFrame, Out: c.OutFrame,
			TX: c.TX, TY: c.TY, Scale: c.Scale, Rotation: c.Rotation, FitMode: c.FitMode, FlipH: c.FlipH, FlipV: c.FlipV, GroupID: c.GroupID, FrameFPS: c.FrameFPS,
			Speed: c.Speed, Volume: c.Volume, Muted: c.Muted}
	}
	return out
}
```

`toClipInputs` 函数（第 911-919 行）同样添加：

```go
func toClipInputs(tcs []timeline.TClip) []store.ClipInput {
	out := make([]store.ClipInput, len(tcs))
	for i, c := range tcs {
		out[i] = store.ClipInput{ID: c.ID, SourceID: c.SourceID, InFrame: c.In, OutFrame: c.Out,
			TX: c.TX, TY: c.TY, Scale: c.Scale, Rotation: c.Rotation, FitMode: c.FitMode, FlipH: c.FlipH, FlipV: c.FlipV, GroupID: c.GroupID, FrameFPS: c.FrameFPS,
			Speed: c.Speed, Volume: c.Volume, Muted: c.Muted}
	}
	return out
}
```

`clipsToInputs` 函数（第 921-931 行）同样添加：

```go
func clipsToInputs(clips []store.Clip) []store.ClipInput {
	out := make([]store.ClipInput, len(clips))
	for i, c := range clips {
		out[i] = store.ClipInput{
			ID: c.ID, SourceID: c.SourceID, InFrame: c.InFrame, OutFrame: c.OutFrame,
			TX: c.TX, TY: c.TY, Scale: c.Scale, Rotation: c.Rotation,
			FitMode: c.FitMode, FlipH: c.FlipH, FlipV: c.FlipV, GroupID: c.GroupID, FrameFPS: c.FrameFPS,
			Speed: c.Speed, Volume: c.Volume, Muted: c.Muted,
		}
	}
	return out
}
```

- [ ] **Step 2: 新增 set-speed 端点**

在 `internal/api/api.go` 的路由注册区域添加：

```go
s.router.PATCH("/api/projects/:pid/clips/:cid/speed", s.setClipSpeed)
```

Handler 实现：

```go
func (s *server) setClipSpeed(c *gin.Context) {
	pid := pathID(c)
	cid, err := strconv.ParseInt(c.Param("cid"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clip id"})
		return
	}
	var body struct {
		Speed float64 `json:"speed"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.Speed < 0.25 || body.Speed > 4.0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "speed must be between 0.25 and 4.0"})
		return
	}
	clips, err := s.d.Store.ListClips(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	inputs := clipsToInputs(clips)
	found := false
	for i := range inputs {
		if inputs[i].ID == cid {
			inputs[i].Speed = body.Speed
			found = true
			break
		}
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "clip not found"})
		return
	}
	if err := s.d.Store.PushHistory(pid, clips); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := s.d.Store.ReplaceClips(pid, inputs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
```

- [ ] **Step 3: 新增 set-volume 端点**

在路由注册区域添加：

```go
s.router.PATCH("/api/projects/:pid/clips/:cid/volume", s.setClipVolume)
```

Handler 实现：

```go
func (s *server) setClipVolume(c *gin.Context) {
	pid := pathID(c)
	cid, err := strconv.ParseInt(c.Param("cid"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clip id"})
		return
	}
	var body struct {
		Volume float64 `json:"volume"`
		Muted  bool    `json:"muted"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.Volume < 0 || body.Volume > 3.0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "volume must be between 0 and 3.0"})
		return
	}
	clips, err := s.d.Store.ListClips(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	inputs := clipsToInputs(clips)
	found := false
	for i := range inputs {
		if inputs[i].ID == cid {
			inputs[i].Volume = body.Volume
			inputs[i].Muted = body.Muted
			found = true
			break
		}
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "clip not found"})
		return
	}
	if err := s.d.Store.PushHistory(pid, clips); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := s.d.Store.ReplaceClips(pid, inputs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
```

- [ ] **Step 4: 新增批量删除端点**

在路由注册区域添加：

```go
s.router.POST("/api/projects/:pid/clips/batch-delete", s.batchDeleteClips)
```

Handler 实现：

```go
func (s *server) batchDeleteClips(c *gin.Context) {
	pid := pathID(c)
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(body.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no ids provided"})
		return
	}
	clips, err := s.d.Store.ListClips(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// 构建删除集合
	delSet := make(map[int64]bool)
	for _, id := range body.IDs {
		delSet[id] = true
	}
	// 过滤掉待删除的片段
	inputs := make([]store.ClipInput, 0, len(clips))
	for _, cl := range clips {
		if !delSet[cl.ID] {
			inputs = append(inputs, clipsToInputs([]store.Clip{cl})[0])
		}
	}
	// 推送历史快照（用于撤销）
	if err := s.d.Store.PushHistory(pid, clips); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := s.d.Store.ReplaceClips(pid, inputs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "deleted": len(body.IDs)})
}
```

- [ ] **Step 5: 更新 InsertAfter 默认值**

在 `internal/timeline/ops.go` 的 `InsertAfter` 函数中，新片段应设置 Speed=1.0, Volume=1.0, Muted=false：

```go
func InsertAfter(cs []TClip, anchorID int64, newClip TClip) ([]TClip, error) {
	// ... 现有逻辑 ...
	// 确保新片段有默认值
	if newClip.Speed == 0 {
		newClip.Speed = 1.0
	}
	if newClip.Volume == 0 {
		newClip.Volume = 1.0
	}
	// ... 插入逻辑 ...
}
```

- [ ] **Step 6: 运行测试**

Run: `go test ./... -short`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add internal/api/api.go internal/timeline/ops.go
git commit -m "feat: 新增 speed/volume/batch-delete API 端点 + 转换函数全链路传递"
```

---

## Task 3: 导出 filter_complex 应用调速+音量

**Files:**
- Modify: `internal/media/export.go` (ExportClipV2 结构体、ExportArgsV2 filter_complex)
- Modify: `internal/api/api.go` (导出 handler 传递 Speed/Volume/Muted)
- Test: `internal/media/export_test.go`

- [ ] **Step 1: 写失败测试 — filter_complex 含 setpts/atempo/volume**

在 `internal/media/export_test.go` 添加测试：

```go
func TestExportArgsV2AppliesSpeedAndVolume(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 10, FitMode: "contain", HasAudio: true, Speed: 2.0, Volume: 0.5, Muted: false},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := ""
	for i, a := range args {
		if a == "-filter_complex" && i+1 < len(args) {
			fc = args[i+1]
			break
		}
	}
	if fc == "" {
		t.Fatal("filter_complex not found in args")
	}
	// 调速 2x：视频 setpts=PTS/2.0，音频 atempo=2.0
	if !strings.Contains(fc, "setpts=PTS/2") {
		t.Errorf("filter_complex should contain setpts=PTS/2 for 2x speed, got: %s", fc)
	}
	if !strings.Contains(fc, "atempo=2") {
		t.Errorf("filter_complex should contain atempo=2 for 2x speed, got: %s", fc)
	}
	// 音量 0.5：volume=0.5
	if !strings.Contains(fc, "volume=0.5") {
		t.Errorf("filter_complex should contain volume=0.5, got: %s", fc)
	}
	// 调速后时长应为 5 秒（10/2）
	if !strings.Contains(fc, "d=5") {
		t.Errorf("background duration should be 5s (10/2), got: %s", fc)
	}
}

func TestExportArgsV2MutedClip(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 5, FitMode: "contain", HasAudio: true, Speed: 1.0, Volume: 1.0, Muted: true},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := ""
	for i, a := range args {
		if a == "-filter_complex" && i+1 < len(args) {
			fc = args[i+1]
			break
		}
	}
	// 静音片段应使用 anullsrc 而非源音频
	if !strings.Contains(fc, "anullsrc") {
		t.Errorf("muted clip should use anullsrc, got: %s", fc)
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test ./internal/media/ -run TestExportArgsV2AppliesSpeedAndVolume -v`
Expected: FAIL — `unknown field Speed` 或 filter_complex 不含 setpts

- [ ] **Step 3: 扩展 ExportClipV2 结构体**

在 `internal/media/export.go` 的 ExportClipV2 结构体（第 10-20 行）添加：

```go
type ExportClipV2 struct {
	SrcPath       string
	SrcW, SrcH    int
	InSec, OutSec float64
	TX, TY        float64
	Scale         float64
	Rotation      float64
	FitMode       string
	FlipH, FlipV  bool
	HasAudio      bool
	Speed         float64
	Volume        float64
	Muted         bool
}
```

- [ ] **Step 4: 更新 ExportArgsV2 filter_complex**

在 `internal/media/export.go` 的 `ExportArgsV2` 函数中，修改每个 clip 的处理：

```go
func ExportArgsV2(clips []ExportClipV2, o ExportOpts) []string {
	args := []string{"-y", "-hide_banner"}
	for _, c := range clips {
		args = append(args, "-i", c.SrcPath)
	}
	var fc strings.Builder
	var avLabels []string
	for i, c := range clips {
		srcW, srcH := c.SrcW, c.SrcH
		if srcW <= 0 || srcH <= 0 {
			srcW, srcH = o.OutW, o.OutH
		}
		base := fitScaleGo(srcW, srcH, o.OutW, o.OutH, c.FitMode) * nz(c.Scale, 1)
		sw, sh := clampDims(int(float64(srcW)*base), int(float64(srcH)*base), maxIntermediateDim)
		// 调速后的时长
		speed := nz(c.Speed, 1.0)
		rawDur := c.OutSec - c.InSec
		dur0 := rawDur / speed // 调速后实际时长
		// 1. 黑底背景
		fmt.Fprintf(&fc, "color=c=black:s=%dx%d:r=%d:d=%s[bg%d];", o.OutW, o.OutH, o.Fps, trimNum(dur0), i)
		// 2. 视频处理链：trim → setpts(归零) → setpts(调速) → fps → flip → scale → rotate
		fmt.Fprintf(&fc, "[%d:v]trim=start=%s:end=%s,setpts=PTS-STARTPTS", i, trimNum(c.InSec), trimNum(c.OutSec))
		if speed != 1.0 {
			fmt.Fprintf(&fc, ",setpts=PTS/%s", trimNum(speed))
		}
		fmt.Fprintf(&fc, ",fps=%d", o.Fps)
		if c.FlipH {
			fc.WriteString(",hflip")
		}
		if c.FlipV {
			fc.WriteString(",vflip")
		}
		fmt.Fprintf(&fc, ",scale=%d:%d", sw, sh)
		switch int(c.Rotation) % 360 {
		case 90:
			fc.WriteString(",transpose=1")
		case 180:
			fc.WriteString(",transpose=2,transpose=2")
		case 270:
			fc.WriteString(",transpose=2")
		default:
			if c.Rotation != 0 {
				fmt.Fprintf(&fc, ",rotate=%s", trimNum(c.Rotation*3.14159265/180))
			}
		}
		fmt.Fprintf(&fc, "[fg%d];", i)
		// 3. overlay
		fmt.Fprintf(&fc, "[bg%d][fg%d]overlay=x=(W-w)/2+%s*W:y=(H-h)/2+%s*H:shortest=1[v%d];",
			i, i, trimNum(c.TX), trimNum(c.TY), i)
		// 4. 音频处理
		if c.HasAudio && !c.Muted {
			// 有音频且未静音：atrim → asetpts → atempo(调速) → volume(音量) → aresample
			fmt.Fprintf(&fc, "[%d:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS", i, trimNum(c.InSec), trimNum(c.OutSec))
			if speed != 1.0 {
				// atempo 仅支持 0.5-2.0，超出范围需链式
				tempo := speed
				for tempo > 2.0 {
					fc.WriteString(",atempo=2.0")
					tempo /= 2.0
				}
				for tempo < 0.5 {
					fc.WriteString(",atempo=0.5")
					tempo /= 0.5
				}
				if tempo != 1.0 {
					fmt.Fprintf(&fc, ",atempo=%s", trimNum(tempo))
				}
			}
			vol := nz(c.Volume, 1.0)
			if vol != 1.0 {
				fmt.Fprintf(&fc, ",volume=%s", trimNum(vol))
			}
			fc.WriteString(",aresample=async=1")
			fmt.Fprintf(&fc, "[a%d];", i)
		} else {
			// 无音频或静音：anullsrc 静音占位
			fmt.Fprintf(&fc, "anullsrc=channel_layout=stereo:sample_rate=48000,atrim=duration=%s[a%d];", trimNum(dur0), i)
		}
		avLabels = append(avLabels, fmt.Sprintf("[v%d][a%d]", i, i))
	}
	fmt.Fprintf(&fc, "%sconcat=n=%d:v=1:a=1[v][a]", strings.Join(avLabels, ""), len(clips))
	args = append(args,
		"-filter_complex", fc.String(),
		"-map", "[v]", "-map", "[a]",
		"-c:v", o.VCodec, "-b:v", o.Bitrate, "-r", strconv.Itoa(o.Fps),
		"-c:a", "aac", "-b:a", "192k",
		"-max_muxing_queue_size", "1024",
		o.Out,
	)
	return args
}
```

- [ ] **Step 5: 更新导出 handler 传递新字段**

在 `internal/api/api.go` 的 `export` handler 中，构建 ExportClipV2 时添加 Speed/Volume/Muted：

```go
ec = append(ec, media.ExportClipV2{
    SrcPath: src.Path, SrcW: srcW, SrcH: srcH,
    InSec:  timeline.FramesToSeconds(cl.InFrame, clipFps),
    OutSec: timeline.FramesToSeconds(cl.OutFrame, clipFps),
    TX: cl.TX, TY: cl.TY, Scale: cl.Scale, Rotation: cl.Rotation,
    FitMode: cl.FitMode, FlipH: cl.FlipH, FlipV: cl.FlipV, HasAudio: hasAudio,
    Speed: cl.Speed, Volume: cl.Volume, Muted: cl.Muted,
})
```

- [ ] **Step 6: 运行测试验证通过**

Run: `go test ./internal/media/ -run TestExportArgsV2 -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add internal/media/export.go internal/media/export_test.go internal/api/api.go
git commit -m "feat: 导出 filter_complex 应用调速(setpts/atempo)+音量(volume)+静音(anullsrc)"
```

---

## Task 4: 前端类型 + timelineMath 调速

**Files:**
- Modify: `web/src/api.ts` (Clip 类型、新增 API 函数)
- Modify: `web/src/timelineMath.ts` (clipDurSec 除以 speed)
- Test: `web/src/timelineMath.test.ts`

- [ ] **Step 1: 写失败测试 — clipDurSec 除以 speed**

在 `web/src/timelineMath.test.ts` 添加测试：

```typescript
it('clipDurSec divides by speed', () => {
  const sources: Source[] = [{ id: 1, fps: 30 } as Source];
  const clip: Clip = { id: 1, source_id: 1, sort_order: 0, in_frame: 0, out_frame: 300, frame_fps: 30, speed: 2.0 };
  // 300 frames / 30 fps = 10 sec, / 2x speed = 5 sec
  expect(clipDurSec(clip, sources)).toBe(5);
});

it('clipDurSec defaults speed to 1', () => {
  const sources: Source[] = [{ id: 1, fps: 30 } as Source];
  const clip: Clip = { id: 1, source_id: 1, sort_order: 0, in_frame: 0, out_frame: 300, frame_fps: 30 };
  expect(clipDurSec(clip, sources)).toBe(10);
});
```

- [ ] **Step 2: 运行测试验证失败**

Run: `cd web && npx vitest run timelineMath.test.ts`
Expected: FAIL — `speed` 属性不存在或结果为 10 而非 5

- [ ] **Step 3: 扩展 Clip 类型**

在 `web/src/api.ts` 的 Clip 类型添加三个字段：

```typescript
export type Clip = { id: number; source_id: number; sort_order: number; in_frame: number; out_frame: number; group_id?: number; tx?: number; ty?: number; scale?: number; rotation?: number; fit_mode?: string; flip_h?: boolean; flip_v?: boolean; frame_fps?: number; speed?: number; volume?: number; muted?: boolean };
```

- [ ] **Step 4: 新增 API 函数**

在 `web/src/api.ts` 添加：

```typescript
export async function apiSetSpeed(projectId: number, clipId: number, speed: number) {
  const res = await fetch(`/api/projects/${projectId}/clips/${clipId}/speed`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ speed }),
  });
  if (!res.ok && res.status !== 204) throw new Error(`set speed failed: ${res.status}`);
}

export async function apiSetVolume(projectId: number, clipId: number, volume: number, muted: boolean) {
  const res = await fetch(`/api/projects/${projectId}/clips/${clipId}/volume`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ volume, muted }),
  });
  if (!res.ok && res.status !== 204) throw new Error(`set volume failed: ${res.status}`);
}

export async function batchDeleteClips(projectId: number, ids: number[]) {
  const res = await fetch(`/api/projects/${projectId}/clips/batch-delete`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ ids }),
  });
  if (!res.ok) throw new Error(`batch delete failed: ${res.status}`);
  return res.json();
}
```

- [ ] **Step 5: 更新 clipDurSec**

在 `web/src/timelineMath.ts` 的 `clipDurSec` 函数中除以 speed：

```typescript
export function clipDurSec(clip: Clip, sources: Source[]): number {
  const speed = clip.speed && clip.speed > 0 ? clip.speed : 1;
  return (clip.out_frame - clip.in_frame) / fpsOfClip(clip, sources) / speed;
}
```

- [ ] **Step 6: 运行测试验证通过**

Run: `cd web && npx vitest run timelineMath.test.ts`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add web/src/api.ts web/src/timelineMath.ts web/src/timelineMath.test.ts
git commit -m "feat: 前端 Clip 类型扩展 speed/volume/muted + clipDurSec 除以 speed"
```

---

## Task 5: PreviewPlayer 调速持久化

**Files:**
- Modify: `web/src/PreviewPlayer.tsx` (speed 与 clip 同步)
- Modify: `web/src/EditorPage.tsx` (传递 speed prop、持久化)

- [ ] **Step 1: PreviewPlayer 接受 speed prop**

在 `web/src/PreviewPlayer.tsx` 的 Props 接口添加 `speed` 和 `onSpeedChange`：

```typescript
interface PreviewPlayerProps {
  // ... 现有 props ...
  speed: number;
  onSpeedChange: (speed: number) => void;
}
```

将内部 `const [speed, setSpeed] = useState(1);` 改为使用 props：

```typescript
// 删除: const [speed, setSpeed] = useState(1);
// 使用 props 传入的 speed 和 onSpeedChange
```

调速按钮 onClick 改为：

```tsx
<button aria-label="Cycle speed" onClick={() => {
  const speeds = [0.5, 1, 2, 4];
  const idx = speeds.indexOf(speed);
  onSpeedChange(speeds[(idx + 1) % speeds.length]);
}}>
  {speed}x
</button>
```

- [ ] **Step 2: EditorPage 管理 speed 状态**

在 `web/src/EditorPage.tsx` 添加 speed 状态和持久化逻辑：

```typescript
const [speed, setSpeedState] = useState(1);
const speedRef = useRef(1);
speedRef.current = speed;

// 切换片段时从 clip 加载 speed
useEffect(() => {
  if (currentClip) {
    const s = (currentClip as any).speed ?? 1;
    setSpeedState(s);
  }
}, [currentClip?.id, transformVersion]);

// 调速时持久化
const handleSpeedChange = useCallback(async (newSpeed: number) => {
  setSpeedState(newSpeed);
  if (!currentClip) return;
  try {
    await apiSetSpeed(projectId, currentClip.id, newSpeed);
    // 乐观更新本地 clips
    setClips(prev => prev.map(c => c.id === currentClip.id ? { ...c, speed: newSpeed } : c));
    setCanUndo(true);
  } catch { /* 下次重试 */ }
}, [projectId, currentClip]);
```

- [ ] **Step 3: 传递 speed 给 PreviewPlayer**

在 EditorPage 的 JSX 中，PreviewPlayer 组件添加 props：

```tsx
<PreviewPlayer
  // ... 现有 props ...
  speed={speed}
  onSpeedChange={handleSpeedChange}
/>
```

- [ ] **Step 4: TypeScript 类型检查**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 5: Commit**

```bash
git add web/src/PreviewPlayer.tsx web/src/EditorPage.tsx
git commit -m "feat: PreviewPlayer 调速持久化到 clip — 切换片段加载/调速时保存"
```

---

## Task 6: ParamPanel 音量/静音控制

**Files:**
- Modify: `web/src/ParamPanel.tsx` (新增音量滑杆+静音按钮)
- Modify: `web/src/EditorPage.tsx` (volume/muted 状态+持久化)

- [ ] **Step 1: ParamPanel 添加音量控制 UI**

在 `web/src/ParamPanel.tsx` 的 Props 接口添加：

```typescript
interface ParamPanelProps {
  // ... 现有 props ...
  volume: number;
  muted: boolean;
  onVolumeChange: (v: number) => void;
  onMuteToggle: () => void;
}
```

在 Row 3（Fit mode 按钮）和 Row 4（操作按钮）之间插入音量控制行：

```tsx
{/* Row 3.5: 音量控制 */}
<div style={{ display: "flex", alignItems: "center", gap: 8 }}>
  <span style={labelStyle}>音量</span>
  <input
    type="range"
    min={0}
    max={200}
    step={5}
    value={muted ? 0 : Math.round(volume * 100)}
    onChange={(e) => onVolumeChange(parseInt(e.target.value) / 100)}
    style={{ flex: 1, accentColor: "#0a84ff" }}
    disabled={!hasClip}
  />
  <span style={{ ...labelStyle, width: 36, textAlign: "right" }}>
    {muted ? "🔇" : `${Math.round(volume * 100)}%`}
  </span>
  <button style={btnStyle} disabled={!hasClip} onClick={onMuteToggle}>
    {muted ? "🔇 静音" : "🔊 取消静音"}
  </button>
</div>
```

- [ ] **Step 2: EditorPage 管理 volume/muted 状态**

在 `web/src/EditorPage.tsx` 添加：

```typescript
const [volume, setVolumeState] = useState(1.0);
const [muted, setMutedState] = useState(false);

// 切换片段时加载 volume/muted
useEffect(() => {
  if (currentClip) {
    const c = currentClip as any;
    setVolumeState(c.volume ?? 1.0);
    setMutedState(c.muted ?? false);
  }
}, [currentClip?.id, transformVersion]);

// 音量变化持久化（防抖）
const volumeTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
const handleVolumeChange = useCallback((v: number) => {
  setVolumeState(v);
  if (!currentClip) return;
  setMutedState(false); // 调音量时自动取消静音
  if (volumeTimer.current) clearTimeout(volumeTimer.current);
  volumeTimer.current = setTimeout(async () => {
    try {
      await apiSetVolume(projectId, currentClip.id, v, false);
      setClips(prev => prev.map(c => c.id === currentClip.id ? { ...c, volume: v, muted: false } : c));
      setCanUndo(true);
    } catch { /* 重试 */ }
  }, 500);
}, [projectId, currentClip]);

// 静音切换持久化
const handleMuteToggle = useCallback(async () => {
  if (!currentClip) return;
  const newMuted = !muted;
  setMutedState(newMuted);
  try {
    await apiSetVolume(projectId, currentClip.id, volume, newMuted);
    setClips(prev => prev.map(c => c.id === currentClip.id ? { ...c, muted: newMuted } : c));
    setCanUndo(true);
  } catch { /* 重试 */ }
}, [projectId, currentClip, volume, muted]);
```

- [ ] **Step 3: 传递 props 给 ParamPanel**

在 EditorPage 的 JSX 中，ParamPanel 组件添加：

```tsx
<ParamPanel
  // ... 现有 props ...
  volume={volume}
  muted={muted}
  onVolumeChange={handleVolumeChange}
  onMuteToggle={handleMuteToggle}
/>
```

- [ ] **Step 4: TypeScript 类型检查**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 5: Commit**

```bash
git add web/src/ParamPanel.tsx web/src/EditorPage.tsx
git commit -m "feat: ParamPanel 新增音量滑杆+静音按钮 — 防抖持久化"
```

---

## Task 7: 批量删除（多选模式）

**Files:**
- Modify: `web/src/EditorPage.tsx` (多选状态+批量删除)
- Modify: `web/src/Timeline.tsx` (多选渲染高亮)

- [ ] **Step 1: EditorPage 添加多选状态**

在 `web/src/EditorPage.tsx` 添加：

```typescript
const [multiSelectMode, setMultiSelectMode] = useState(false);
const [selectedClipIds, setSelectedClipIds] = useState<Set<number>>(new Set());

// 切换多选模式时清空选择
const toggleMultiSelect = () => {
  setMultiSelectMode(prev => {
    if (prev) setSelectedClipIds(new Set()); // 退出时清空
    return !prev;
  });
};

// 多选模式下点击片段切换选中
const handleClipClick = (clipId: number) => {
  if (!multiSelectMode) return;
  setSelectedClipIds(prev => {
    const next = new Set(prev);
    if (next.has(clipId)) next.delete(clipId);
    else next.add(clipId);
    return next;
  });
};

// 批量删除
async function handleBatchDelete() {
  if (selectedClipIds.size === 0) return;
  try {
    await batchDeleteClips(projectId, [...selectedClipIds]);
    setCanUndo(true); setCanRedo(false);
    setLastAction(`已删除 ${selectedClipIds.size} 个片段`);
    setSelectedClipIds(new Set());
    setMultiSelectMode(false);
  } catch (e) {
    setLastAction("批量删除失败: " + (e instanceof Error ? e.message : ""));
  }
  setTimeout(() => setLastAction(""), 2000);
  refresh();
}
```

- [ ] **Step 2: 添加多选 UI 按钮**

在编辑器工具栏区域（ClipToolbar 附近）添加：

```tsx
<button
  style={{ fontSize: 12, padding: "4px 6px", background: multiSelectMode ? "#0a84ff" : "#333", color: "#eee" }}
  onClick={toggleMultiSelect}
>
  {multiSelectMode ? "退出多选" : "多选"}
</button>
{multiSelectMode && (
  <>
    <span style={{ fontSize: 12, color: "#888" }}>已选 {selectedClipIds.size} 个</span>
    <button
      style={{ fontSize: 12, padding: "4px 6px", background: "#ff3b30", color: "#fff" }}
      disabled={selectedClipIds.size === 0}
      onClick={handleBatchDelete}
    >
      批量删除 ({selectedClipIds.size})
    </button>
  </>
)}
```

- [ ] **Step 3: Timeline 多选渲染**

在 `web/src/Timeline.tsx` 的 Props 接口添加：

```typescript
interface TimelineProps {
  // ... 现有 props ...
  multiSelectMode?: boolean;
  selectedClipIds?: Set<number>;
  onClipClick?: (clipId: number) => void;
}
```

在 Canvas 绘制中，多选模式下选中片段用蓝色高亮边框：

```tsx
// 在片段边框绘制处，添加多选高亮
const isSelected = multiSelectMode && selectedClipIds?.has(c.id);
if (isSelected) {
  ctx.strokeStyle = "#0a84ff";
  ctx.lineWidth = 4;
  ctx.strokeRect(xGap - 1, top - 1, wGap + 2, bh + 2);
}
```

在 Canvas 的 onClick 处理中，多选模式下调用 onClipClick：

```tsx
const handleCanvasClick = (e: React.PointerEvent) => {
  if (multiSelectMode && onClipClick) {
    // 根据点击位置计算所在片段
    const rect = canvasRef.current?.getBoundingClientRect();
    if (!rect) return;
    const x = e.clientX - rect.left;
    const sec = xToSec(x, pxPerSecond, scrollSec);
    const clip = clipAtSec(clips, sources, sec);
    if (clip) onClipClick(clip.id);
    return;
  }
  // ... 现有单击逻辑 ...
};
```

- [ ] **Step 4: EditorPage 传递多选 props 给 Timeline**

```tsx
<Timeline
  // ... 现有 props ...
  multiSelectMode={multiSelectMode}
  selectedClipIds={selectedClipIds}
  onClipClick={handleClipClick}
/>
```

- [ ] **Step 5: TypeScript 类型检查**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 6: Commit**

```bash
git add web/src/EditorPage.tsx web/src/Timeline.tsx
git commit -m "feat: 批量删除 — 多选模式+蓝色高亮+批量删除API"
```

---

## Task 8: 全量测试 + 构建验证

- [ ] **Step 1: Go 全量测试**

Run: `go test ./... -short`
Expected: 全部 PASS

- [ ] **Step 2: 前端测试**

Run: `cd web && npx vitest run`
Expected: 全部 PASS

- [ ] **Step 3: TypeScript 类型检查**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 4: 生产构建**

Run: `cd web && npm run build`
Expected: 构建成功

- [ ] **Step 5: Commit**

```bash
git add -A
git commit -m "test: P1 第一批功能全量测试通过 — 调速+音量+批量删除"
```

---

## Self-Review

### 1. Spec coverage
- L-01 视频段调速：Task 1 (DB+struct) → Task 2 (API) → Task 3 (export setpts/atempo) → Task 4 (timelineMath) → Task 5 (PreviewPlayer 持久化) ✅
- L-03 每段音量/静音：Task 1 (DB+struct) → Task 2 (API) → Task 3 (export volume/anullsrc) → Task 6 (ParamPanel UI) ✅
- L-13 批量删除：Task 2 (API) → Task 7 (多选+批量删除) ✅

### 2. Placeholder scan
无 TBD/TODO/placeholder — 所有步骤含完整代码。

### 3. Type consistency
- `Speed float64` / `speed?: number` — 后端 float64，前端 number，JSON 传递一致
- `Volume float64` / `volume?: number` — 同上
- `Muted bool` / `muted?: boolean` — 后端 bool，前端 boolean，JSON 传递一致
- `nzf()` 辅助函数用于零值回退，与现有 `nz()` 模式一致
- `apiSetSpeed` / `apiSetVolume` / `batchDeleteClips` — 函数名在 api.ts 定义，在 EditorPage 中引用，命名一致
