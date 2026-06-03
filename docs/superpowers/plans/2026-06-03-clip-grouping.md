# 持久视频分组 + 批量操作 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 给时间线片段加持久分组，把若干相邻片段当作一个红框"视频块"，支持整组 新建/加入/移出/删除/复制/左右移动/解散。

**Architecture:** clip 加 `group_id`（0=未分组，同非零值=一个连续块）。后端 `timeline` 包用纯函数维持"组内连续"不变量，API 经既有 `editWithHistory`（ID 保持型 `ReplaceClips` + PushHistory）落库并纳入 undo/redo。前端工具栏按钮 + Timeline canvas 画红框块 + `EditorPage` 用 `activeGroupId` 接线。

**Tech Stack:** Go (Gin, modernc sqlite)、React + Vite + TS、Vitest、Go testing。

**修订历史:**
- V1 (2026-06-03): 初始版本，对应设计 `docs/superpowers/specs/2026-06-03-clip-grouping-design.md` V1。

---

## 文件结构

- `internal/timeline/ops.go`（改）：`TClip` 加 `GroupID`
- `internal/timeline/group.go`（建）+ `group_test.go`（建）：分组纯函数
- `internal/store/store.go`（改）：`Clip`/`ClipInput` 加 `GroupID`；迁移列；`ReplaceClips`/`ListClips`/`snapshotClips` 带 group_id；新增 `MaxGroupID`
- `internal/store/store_test.go`（改）：group_id 持久化测试
- `internal/api/api.go`（改）：mappers 带 GroupID；7 个分组端点 + 路由
- `internal/api/api_test.go`（改）：端点 httptest
- `web/src/api.ts`（改）：`Clip` 加 `group_id`；7 个分组 API
- `web/src/Timeline.tsx`（改）：`ClipData` 加 `group_id`；画红框块 + 组号
- `web/src/GroupToolbar.tsx`（建）：分组按钮
- `web/src/EditorPage.tsx`（改）：`activeGroupId` 接线 + 已分组时禁用单片段结构操作

---

## Task 1: 数据层加 group_id（贯穿 struct / 迁移 / ReplaceClips / 快照）

**Files:**
- Modify: `internal/timeline/ops.go`（TClip）
- Modify: `internal/store/store.go`
- Test: `internal/store/store_test.go`

- [ ] **Step 1: 写失败测试** — 追加到 `internal/store/store_test.go`

```go
func TestGroupIDPersistAndMax(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	c0, _ := s.AppendClip(p.ID, 1, 0, 100)
	c1, _ := s.AppendClip(p.ID, 1, 0, 100)
	// 原样回写并给 c0 设 group_id=5（带 ID 保持）
	inputs := []ClipInput{
		{ID: c0.ID, SourceID: 1, InFrame: 0, OutFrame: 100, GroupID: 5},
		{ID: c1.ID, SourceID: 1, InFrame: 0, OutFrame: 100, GroupID: 0},
	}
	if err := s.ReplaceClips(p.ID, inputs); err != nil {
		t.Fatalf("replace: %v", err)
	}
	cs, _ := s.ListClips(p.ID)
	if cs[0].GroupID != 5 || cs[1].GroupID != 0 {
		t.Fatalf("group_id 未持久化: %+v", cs)
	}
	if got := s.MaxGroupID(p.ID); got != 5 {
		t.Fatalf("MaxGroupID want 5 got %d", got)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/store/ -run TestGroupIDPersistAndMax`
Expected: 编译失败（`GroupID`、`MaxGroupID` 未定义）

- [ ] **Step 3: 实现**

3a. `internal/timeline/ops.go` 的 `TClip` 末尾加字段（在 `FlipV bool` 之后）：

```go
	FlipV    bool    `json:"flip_v"`
	GroupID  int64   `json:"group_id"`
```

3b. `internal/store/store.go` 的 `Clip` 结构在 `FlipV` 后加：

```go
	FlipV     bool    `json:"flip_v"`
	GroupID   int64   `json:"group_id"`
```

3c. `ClipInput` 结构在 `FlipV` 后加：

```go
	FlipV    bool    `json:"flip_v"`
	GroupID  int64   `json:"group_id"`
```

3d. 迁移：在 clips 的 `ensureColumn` 循环里（`{"flip_v", ...}` 那组）追加一行：

```go
		{"flip_v", "INTEGER NOT NULL DEFAULT 0"},
		{"group_id", "INTEGER NOT NULL DEFAULT 0"},
```

3e. `ListClips` 的 SELECT 与 Scan 加 group_id。把：

```go
	rows, err := s.db.Query("SELECT id,project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v FROM clips WHERE project_id=? ORDER BY sort_order", projectID)
```
改为：
```go
	rows, err := s.db.Query("SELECT id,project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id FROM clips WHERE project_id=? ORDER BY sort_order", projectID)
```
并把 Scan：
```go
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.SourceID, &c.InFrame, &c.OutFrame, &c.SortOrder, &c.TX, &c.TY, &c.Scale, &c.Rotation, &c.FitMode, &c.FlipH, &c.FlipV); err != nil {
```
改为：
```go
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.SourceID, &c.InFrame, &c.OutFrame, &c.SortOrder, &c.TX, &c.TY, &c.Scale, &c.Rotation, &c.FitMode, &c.FlipH, &c.FlipV, &c.GroupID); err != nil {
```

3f. `ReplaceClips` 三条写语句加 group_id。UPDATE 分支：

```go
			if _, err := tx.Exec(`UPDATE clips SET source_id=?,in_frame=?,out_frame=?,sort_order=?,tx=?,ty=?,scale=?,rotation=?,fit_mode=?,flip_h=?,flip_v=?,group_id=? WHERE id=? AND project_id=?`,
				c.SourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID, c.ID, projectID); err != nil {
				return err
			}
```
显式 ID 插入分支：
```go
			if _, err := tx.Exec("INSERT INTO clips(id,project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
				c.ID, projectID, c.SourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID); err != nil {
				return err
			}
```
自动 ID 插入分支：
```go
			if _, err := tx.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)",
				projectID, c.SourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID); err != nil {
				return err
			}
```

3g. `snapshotClips` 的 ClipInput 构造加 `GroupID: c.GroupID`：

```go
		out[i] = ClipInput{ID: c.ID, SourceID: c.SourceID, InFrame: c.InFrame, OutFrame: c.OutFrame,
			TX: c.TX, TY: c.TY, Scale: c.Scale, Rotation: c.Rotation,
			FitMode: c.FitMode, FlipH: c.FlipH, FlipV: c.FlipV, GroupID: c.GroupID}
```

3h. 新增 `MaxGroupID`（放在 `ClipsCount` 附近）：

```go
// MaxGroupID 返回项目内现有最大 group_id（无分组返回 0），用于分配新组号。
func (s *Store) MaxGroupID(projectID int64) int64 {
	var m int64
	s.db.QueryRow("SELECT COALESCE(MAX(group_id),0) FROM clips WHERE project_id=?", projectID).Scan(&m)
	return m
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/store/ -run TestGroupIDPersistAndMax -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/timeline/ops.go internal/store/store.go internal/store/store_test.go
git commit -m "feat: clips 加 group_id 列(贯穿 struct/迁移/ReplaceClips/快照)+MaxGroupID"
```

---

## Task 2: 分组纯函数（一）NewGroup / JoinGroup / LeaveGroup

**Files:**
- Create: `internal/timeline/group.go`
- Create: `internal/timeline/group_test.go`

- [ ] **Step 1: 写失败测试** — `internal/timeline/group_test.go`

```go
package timeline

import "testing"

func gclips() []TClip {
	return []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 10},
		{ID: 2, SourceID: 10, In: 10, Out: 20},
		{ID: 3, SourceID: 10, In: 20, Out: 30},
	}
}

func TestNewGroup(t *testing.T) {
	out, err := NewGroup(gclips(), 2, 7)
	if err != nil {
		t.Fatal(err)
	}
	if out[1].GroupID != 7 {
		t.Fatalf("应给 clip2 设组7: %+v", out[1])
	}
	// 已分组不可再新建
	if _, err := NewGroup(out, 2, 8); err == nil {
		t.Fatal("已分组应拒绝新建")
	}
}

func TestJoinGroupAppendsToTail(t *testing.T) {
	// clip1 成组7，再把 clip3 加入 → clip3 续接到组块末尾(clip1 之后)
	cs, _ := NewGroup(gclips(), 1, 7)
	out, err := JoinGroup(cs, 3, 7)
	if err != nil {
		t.Fatal(err)
	}
	// 期望顺序: [1(g7), 3(g7), 2] —— 3 接到组块尾，块保持连续
	if out[0].ID != 1 || out[1].ID != 3 || out[2].ID != 2 {
		t.Fatalf("加入应续接到组块尾: %v", []int64{out[0].ID, out[1].ID, out[2].ID})
	}
	if out[1].GroupID != 7 {
		t.Fatalf("clip3 应属组7: %+v", out[1])
	}
}

func TestLeaveGroup(t *testing.T) {
	cs, _ := NewGroup(gclips(), 1, 7)
	cs, _ = JoinGroup(cs, 2, 7) // [1(g7),2(g7),3]
	out, err := LeaveGroup(cs, 1)
	if err != nil {
		t.Fatal(err)
	}
	// clip1 离组，应移到剩余组块(clip2)之后，且 group_id=0
	for _, c := range out {
		if c.ID == 1 && c.GroupID != 0 {
			t.Fatalf("clip1 应已离组: %+v", c)
		}
	}
	// 剩余组成员 clip2 仍连续(只有它自己)
	if _, err := LeaveGroup(gclips(), 1); err == nil {
		t.Fatal("未分组应报错")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/timeline/ -run "TestNewGroup|TestJoinGroup|TestLeaveGroup"`
Expected: 编译失败（函数未定义）

- [ ] **Step 3: 实现** — `internal/timeline/group.go`

```go
package timeline

import (
	"errors"
	"slices"
)

// groupIndices 返回属于 groupID 的片段在 cs 中的下标(按当前顺序)。
func groupIndices(cs []TClip, groupID int64) []int {
	var idx []int
	for i, c := range cs {
		if c.GroupID == groupID {
			idx = append(idx, i)
		}
	}
	return idx
}

// NewGroup 把未分组的 clipID 设为新组 newID。
func NewGroup(cs []TClip, clipID int64, newID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	if cs[i].GroupID != 0 {
		return nil, errors.New("clip already grouped")
	}
	out := slices.Clone(cs)
	out[i].GroupID = newID
	return out, nil
}

// JoinGroup 把未分组的 clipID 并入 groupID，并重排到该组块末尾，保持块连续。
func JoinGroup(cs []TClip, clipID int64, groupID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	if cs[i].GroupID != 0 {
		return nil, errors.New("clip already grouped")
	}
	if len(groupIndices(cs, groupID)) == 0 {
		return nil, errors.New("group not found")
	}
	out := slices.Clone(cs)
	c := out[i]
	c.GroupID = groupID
	out = slices.Delete(out, i, i+1)
	gi := groupIndices(out, groupID)
	insertAt := gi[len(gi)-1] + 1
	out = slices.Insert(out, insertAt, c)
	return out, nil
}

// LeaveGroup 把 clipID 移出其组：清 group_id 并移到剩余组块之后，保持其余连续。
func LeaveGroup(cs []TClip, clipID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	g := cs[i].GroupID
	if g == 0 {
		return nil, errors.New("clip not grouped")
	}
	out := slices.Clone(cs)
	c := out[i]
	c.GroupID = 0
	out = slices.Delete(out, i, i+1)
	rem := groupIndices(out, g)
	if len(rem) == 0 {
		out = slices.Insert(out, i, c) // 无其余成员，原位放回
	} else {
		out = slices.Insert(out, rem[len(rem)-1]+1, c)
	}
	return out, nil
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/timeline/ -run "TestNewGroup|TestJoinGroup|TestLeaveGroup" -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/timeline/group.go internal/timeline/group_test.go
git commit -m "feat: 分组纯函数 NewGroup/JoinGroup/LeaveGroup(维持连续块)"
```

---

## Task 3: 分组纯函数（二）DeleteGroup / DuplicateGroup / MoveGroup / Dissolve

**Files:**
- Modify: `internal/timeline/group.go`
- Modify: `internal/timeline/group_test.go`

- [ ] **Step 1: 写失败测试** — 追加到 `internal/timeline/group_test.go`

```go
func grouped() []TClip {
	// [1(g7),2(g7),3] —— 组7是前两段的连续块
	return []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 10, GroupID: 7},
		{ID: 2, SourceID: 10, In: 10, Out: 20, GroupID: 7},
		{ID: 3, SourceID: 10, In: 20, Out: 30},
	}
}

func TestDeleteGroup(t *testing.T) {
	out, err := DeleteGroup(grouped(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 3 {
		t.Fatalf("应只剩 clip3: %+v", out)
	}
}

func TestDuplicateGroupAfterOriginalAsNewGroup(t *testing.T) {
	out, err := DuplicateGroup(grouped(), 7, 9)
	if err != nil {
		t.Fatal(err)
	}
	// 期望: [1(g7),2(g7), copy1(g9),copy2(g9), 3]
	if len(out) != 5 {
		t.Fatalf("应有 5 段, got %d", len(out))
	}
	if out[0].ID != 1 || out[1].ID != 2 {
		t.Fatalf("原组应在前: %+v", out[:2])
	}
	if out[2].GroupID != 9 || out[3].GroupID != 9 {
		t.Fatalf("副本应为新组9: %+v", out[2:4])
	}
	if out[2].ID != 0 || out[3].ID != 0 {
		t.Fatalf("副本应为新片段(ID=0): %+v", out[2:4])
	}
	if out[4].ID != 3 {
		t.Fatalf("非组片段应在副本之后: %+v", out[4])
	}
}

func TestMoveGroup(t *testing.T) {
	// 右移: [1(g7),2(g7),3] → [3,1(g7),2(g7)]
	out, _ := MoveGroup(grouped(), 7, 1)
	if out[0].ID != 3 || out[1].ID != 1 || out[2].ID != 2 {
		t.Fatalf("右移错误: %v", []int64{out[0].ID, out[1].ID, out[2].ID})
	}
	// 左移恢复: [3,1,2] → [1,2,3]
	back, _ := MoveGroup(out, 7, -1)
	if back[0].ID != 1 || back[1].ID != 2 || back[2].ID != 3 {
		t.Fatalf("左移错误: %v", []int64{back[0].ID, back[1].ID, back[2].ID})
	}
}

func TestDissolve(t *testing.T) {
	out, err := Dissolve(grouped(), 7)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range out {
		if c.GroupID != 0 {
			t.Fatalf("解散后不应有组: %+v", c)
		}
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/timeline/ -run "TestDeleteGroup|TestDuplicateGroup|TestMoveGroup|TestDissolve"`
Expected: 编译失败（函数未定义）

- [ ] **Step 3: 实现** — 追加到 `internal/timeline/group.go`

```go
// DeleteGroup 删除 groupID 的全部片段。
func DeleteGroup(cs []TClip, groupID int64) ([]TClip, error) {
	if len(groupIndices(cs, groupID)) == 0 {
		return nil, errors.New("group not found")
	}
	out := make([]TClip, 0, len(cs))
	for _, c := range cs {
		if c.GroupID != groupID {
			out = append(out, c)
		}
	}
	return out, nil
}

// DuplicateGroup 在原组块之后插入整块副本，副本为新组 newID、ID=0。
func DuplicateGroup(cs []TClip, groupID int64, newID int64) ([]TClip, error) {
	gi := groupIndices(cs, groupID)
	if len(gi) == 0 {
		return nil, errors.New("group not found")
	}
	end := gi[len(gi)-1]
	copies := make([]TClip, 0, len(gi))
	for _, idx := range gi {
		c := cs[idx]
		c.ID = 0
		c.GroupID = newID
		copies = append(copies, c)
	}
	out := slices.Clone(cs)
	out = slices.Insert(out, end+1, copies...)
	return out, nil
}

// MoveGroup 整组块与相邻非组片段交换：dir<0 左移、dir>0 右移；到边界则不动。
func MoveGroup(cs []TClip, groupID int64, dir int) ([]TClip, error) {
	gi := groupIndices(cs, groupID)
	if len(gi) == 0 {
		return nil, errors.New("group not found")
	}
	start, end := gi[0], gi[len(gi)-1]
	out := slices.Clone(cs)
	if dir < 0 {
		if start == 0 {
			return out, nil
		}
		nb := out[start-1]
		out = slices.Delete(out, start-1, start)
		out = slices.Insert(out, end, nb)
	} else {
		if end == len(cs)-1 {
			return out, nil
		}
		nb := out[end+1]
		out = slices.Delete(out, end+1, end+2)
		out = slices.Insert(out, start, nb)
	}
	return out, nil
}

// Dissolve 解散：清除该组所有片段的 group_id。
func Dissolve(cs []TClip, groupID int64) ([]TClip, error) {
	gi := groupIndices(cs, groupID)
	if len(gi) == 0 {
		return nil, errors.New("group not found")
	}
	out := slices.Clone(cs)
	for _, idx := range gi {
		out[idx].GroupID = 0
	}
	return out, nil
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/timeline/ -v`
Expected: 全部 PASS

- [ ] **Step 5: Commit**

```bash
git add internal/timeline/group.go internal/timeline/group_test.go
git commit -m "feat: 分组纯函数 DeleteGroup/DuplicateGroup/MoveGroup/Dissolve"
```

---

## Task 4: API 端点 + 路由 + mappers 带 GroupID

**Files:**
- Modify: `internal/api/api.go`
- Test: `internal/api/api_test.go`

- [ ] **Step 1: 写失败测试** — 追加到 `internal/api/api_test.go`

```go
func TestGroupEndpoints(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	c0 := clips[0].ID

	// 新建分组
	r := post(fmt.Sprintf("/projects/%d/groups/new", proj.ID), fmt.Sprintf(`{"clip_id":%d}`, c0))
	if r.StatusCode != 200 {
		t.Fatalf("new group want 200 got %d", r.StatusCode)
	}
	clips = decodeClips(r)
	var gid int64
	for _, c := range clips {
		if c.ID == c0 {
			gid = c.GroupID
		}
	}
	if gid == 0 {
		t.Fatalf("clip0 应已分组")
	}
	// 解散
	r = post(fmt.Sprintf("/projects/%d/groups/%d/dissolve", proj.ID, gid), ``)
	if r.StatusCode != 200 {
		t.Fatalf("dissolve want 200 got %d", r.StatusCode)
	}
	for _, c := range decodeClips(r) {
		if c.GroupID != 0 {
			t.Fatalf("解散后不应有组: %+v", c)
		}
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/api/ -run TestGroupEndpoints`
Expected: FAIL（404 路由未注册 → StatusCode 不是 200）

- [ ] **Step 3: 实现**

3a. mappers 带 GroupID。`toTClips` 的 `timeline.TClip{...}` 末尾加 `GroupID: c.GroupID`：

```go
		out[i] = timeline.TClip{ID: c.ID, SourceID: c.SourceID, In: c.InFrame, Out: c.OutFrame,
			TX: c.TX, TY: c.TY, Scale: c.Scale, Rotation: c.Rotation, FitMode: c.FitMode, FlipH: c.FlipH, FlipV: c.FlipV, GroupID: c.GroupID}
```
`toClipInputs` 的 `store.ClipInput{...}` 末尾加 `GroupID: c.GroupID`：
```go
		out[i] = store.ClipInput{ID: c.ID, SourceID: c.SourceID, InFrame: c.In, OutFrame: c.Out,
			TX: c.TX, TY: c.TY, Scale: c.Scale, Rotation: c.Rotation, FitMode: c.FitMode, FlipH: c.FlipH, FlipV: c.FlipV, GroupID: c.GroupID}
```
`clipsToInputs` 的 `store.ClipInput{...}` 加一行 `GroupID: c.GroupID,`（在 `FlipV: c.FlipV,` 后）。

3b. 注册路由（在 `authed.POST("/projects/:id/clips/paste", ...)` 一行之后追加）：

```go
	authed.POST("/projects/:id/groups/new", s.groupNewHandler)
	authed.POST("/projects/:id/groups/join", s.groupJoinHandler)
	authed.POST("/projects/:id/clips/:cid/leave-group", s.groupLeaveHandler)
	authed.POST("/projects/:id/groups/:gid/delete", s.groupDeleteHandler)
	authed.POST("/projects/:id/groups/:gid/duplicate", s.groupDuplicateHandler)
	authed.POST("/projects/:id/groups/:gid/move", s.groupMoveHandler)
	authed.POST("/projects/:id/groups/:gid/dissolve", s.groupDissolveHandler)
```

3c. 在 `duplicateHandler` 之后新增 handlers：

```go
func (s *server) groupNewHandler(c *gin.Context) {
	pid := pathID(c)
	var body struct {
		ClipID int64 `json:"clip_id"`
	}
	c.BindJSON(&body)
	newID := s.d.Store.MaxGroupID(pid) + 1
	clips, err := s.editWithHistory(pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.NewGroup(tcs, body.ClipID, newID)
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupJoinHandler(c *gin.Context) {
	pid := pathID(c)
	var body struct {
		ClipID  int64 `json:"clip_id"`
		GroupID int64 `json:"group_id"`
	}
	c.BindJSON(&body)
	clips, err := s.editWithHistory(pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.JoinGroup(tcs, body.ClipID, body.GroupID)
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupLeaveHandler(c *gin.Context) {
	pid := pathID(c)
	cid := pathIDFromParam(c, "cid")
	clips, err := s.editWithHistory(pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.LeaveGroup(tcs, cid)
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupDeleteHandler(c *gin.Context) {
	pid := pathID(c)
	gid := pathIDFromParam(c, "gid")
	clips, err := s.editWithHistory(pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.DeleteGroup(tcs, gid)
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupDuplicateHandler(c *gin.Context) {
	pid := pathID(c)
	gid := pathIDFromParam(c, "gid")
	newID := s.d.Store.MaxGroupID(pid) + 1
	clips, err := s.editWithHistory(pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.DuplicateGroup(tcs, gid, newID)
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupMoveHandler(c *gin.Context) {
	pid := pathID(c)
	gid := pathIDFromParam(c, "gid")
	var body struct {
		Dir int `json:"dir"`
	}
	c.BindJSON(&body)
	clips, err := s.editWithHistory(pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.MoveGroup(tcs, gid, body.Dir)
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupDissolveHandler(c *gin.Context) {
	pid := pathID(c)
	gid := pathIDFromParam(c, "gid")
	clips, err := s.editWithHistory(pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.Dissolve(tcs, gid)
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"clips": clips})
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/api/ -run TestGroupEndpoints -v && go test ./... -short`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/api/api.go internal/api/api_test.go
git commit -m "feat: 分组 API 端点(new/join/leave/delete/duplicate/move/dissolve)+mappers带group_id"
```

---

## Task 5: 前端 api.ts 分组 API + Clip 类型

**Files:**
- Modify: `web/src/api.ts`

- [ ] **Step 1: 实现**（无独立单测；由 Task 7 组件与构建覆盖）

1a. `Clip` 类型加 `group_id`。把：
```ts
export type Clip = { id: number; source_id: number; sort_order: number; in_frame: number; out_frame: number };
```
改为：
```ts
export type Clip = { id: number; source_id: number; sort_order: number; in_frame: number; out_frame: number; group_id?: number };
```

1b. 在 `moveClip` 定义附近追加（沿用本文件既有 `post` 辅助，签名 `post(path, body?)`）：

```ts
export const newGroup = (pid: number, clipId: number) => post(`/api/projects/${pid}/groups/new`, { clip_id: clipId });
export const joinGroup = (pid: number, clipId: number, groupId: number) => post(`/api/projects/${pid}/groups/join`, { clip_id: clipId, group_id: groupId });
export const leaveGroup = (pid: number, cid: number) => post(`/api/projects/${pid}/clips/${cid}/leave-group`);
export const deleteGroup = (pid: number, gid: number) => post(`/api/projects/${pid}/groups/${gid}/delete`);
export const duplicateGroup = (pid: number, gid: number) => post(`/api/projects/${pid}/groups/${gid}/duplicate`);
export const moveGroup = (pid: number, gid: number, dir: number) => post(`/api/projects/${pid}/groups/${gid}/move`, { dir });
export const dissolveGroup = (pid: number, gid: number) => post(`/api/projects/${pid}/groups/${gid}/dissolve`);
```

- [ ] **Step 2: 验证编译**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 3: Commit**

```bash
git add web/src/api.ts
git commit -m "feat: 前端分组 API + Clip 加 group_id"
```

---

## Task 6: Timeline 画红框组块 + 组号

**Files:**
- Modify: `web/src/Timeline.tsx`

- [ ] **Step 1: 实现**

1a. `ClipData` 接口加 `group_id?: number;`（在 `sort_order: number;` 后）。

1b. 在 `draw` 里 `clips.forEach(...)` 结束后、Ruler 绘制之前，插入组红框绘制：

```tsx
    // 分组红框：每个非零 group_id 是一个连续块，画红框 + 组号 G{n}
    const groupOrder: number[] = [];
    clips.forEach((c) => {
      const g = c.group_id ?? 0;
      if (g !== 0 && !groupOrder.includes(g)) groupOrder.push(g);
    });
    groupOrder.forEach((g, gi) => {
      let x0 = Infinity, x1 = -Infinity;
      clips.forEach((c, i) => {
        if ((c.group_id ?? 0) !== g) return;
        const xs = (starts[i] - scrollFrame) * pxPerFrame;
        const xe = xs + (c.out_frame - c.in_frame) * pxPerFrame;
        if (xs < x0) x0 = xs;
        if (xe > x1) x1 = xe;
      });
      if (x1 <= 0 || x0 >= W) return;
      ctx.strokeStyle = "#ff3b30";
      ctx.lineWidth = 3;
      ctx.strokeRect(x0 + 1, top - 3, x1 - x0 - 2, bh + 6);
      ctx.fillStyle = "#ff3b30";
      ctx.fillRect(Math.max(0, x0), top - 16, 26, 14);
      ctx.fillStyle = "#fff";
      ctx.font = "bold 10px system-ui";
      ctx.fillText(`G${gi + 1}`, Math.max(0, x0) + 4, top - 5);
    });
```

- [ ] **Step 2: 验证编译 + 现有测试**

Run: `cd web && npx tsc -b && npx vitest run src/timelineMath.test.ts`
Expected: 编译通过，测试 PASS

- [ ] **Step 3: Commit**

```bash
git add web/src/Timeline.tsx
git commit -m "feat: 时间线画分组红框块+组号"
```

---

## Task 7: GroupToolbar 组件 + 测试

**Files:**
- Create: `web/src/GroupToolbar.tsx`
- Create: `web/src/GroupToolbar.test.tsx`

- [ ] **Step 1: 写失败测试** — `web/src/GroupToolbar.test.tsx`

```tsx
import { render, fireEvent, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { GroupToolbar } from "./GroupToolbar";

const base = {
  grouped: false,
  hasActiveGroup: false,
  onNew: vi.fn(), onJoin: vi.fn(), onLeave: vi.fn(),
  onDelete: vi.fn(), onDuplicate: vi.fn(),
  onMoveLeft: vi.fn(), onMoveRight: vi.fn(), onDissolve: vi.fn(),
  hasClip: true,
};

describe("GroupToolbar", () => {
  it("未分组片段: 新建分组可用, 组级操作禁用", () => {
    render(<GroupToolbar {...base} />);
    expect((screen.getByRole("button", { name: "新建分组" }) as HTMLButtonElement).disabled).toBe(false);
    expect((screen.getByRole("button", { name: "删除整组" }) as HTMLButtonElement).disabled).toBe(true);
  });
  it("已分组片段: 新建禁用, 组级操作可用", () => {
    render(<GroupToolbar {...base} grouped={true} />);
    expect((screen.getByRole("button", { name: "新建分组" }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole("button", { name: "删除整组" }) as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "删除整组" }));
    expect(base.onDelete).toHaveBeenCalled();
  });
  it("有活动组且当前未分组: 加入本组可用", () => {
    render(<GroupToolbar {...base} hasActiveGroup={true} />);
    expect((screen.getByRole("button", { name: "加入本组" }) as HTMLButtonElement).disabled).toBe(false);
  });
});
```

- [ ] **Step 2: 运行确认失败**

Run: `cd web && npx vitest run src/GroupToolbar.test.tsx`
Expected: FAIL（找不到模块）

- [ ] **Step 3: 实现** — `web/src/GroupToolbar.tsx`

```tsx
export function GroupToolbar({
  grouped, hasActiveGroup, hasClip,
  onNew, onJoin, onLeave, onDelete, onDuplicate, onMoveLeft, onMoveRight, onDissolve,
}: {
  grouped: boolean;
  hasActiveGroup: boolean;
  hasClip: boolean;
  onNew: () => void;
  onJoin: () => void;
  onLeave: () => void;
  onDelete: () => void;
  onDuplicate: () => void;
  onMoveLeft: () => void;
  onMoveRight: () => void;
  onDissolve: () => void;
}) {
  const btn = { fontSize: 12, padding: "4px 6px" } as const;
  return (
    <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: 6 }}>
      <button style={btn} disabled={!hasClip || grouped} onClick={onNew}>新建分组</button>
      <button style={btn} disabled={!hasClip || grouped || !hasActiveGroup} onClick={onJoin}>加入本组</button>
      <button style={btn} disabled={!grouped} onClick={onLeave}>移出分组</button>
      <button style={btn} disabled={!grouped} onClick={onMoveLeft}>◀ 整组左移</button>
      <button style={btn} disabled={!grouped} onClick={onMoveRight}>整组右移 ▶</button>
      <button style={btn} disabled={!grouped} onClick={onDuplicate}>复制整组</button>
      <button style={btn} disabled={!grouped} onClick={onDelete}>删除整组</button>
      <button style={btn} disabled={!grouped} onClick={onDissolve}>解散分组</button>
    </div>
  );
}
```

- [ ] **Step 4: 运行确认通过**

Run: `cd web && npx vitest run src/GroupToolbar.test.tsx`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/GroupToolbar.tsx web/src/GroupToolbar.test.tsx
git commit -m "feat: GroupToolbar 组件(分组按钮+启用态)"
```

---

## Task 8: EditorPage 接线（activeGroupId + 禁用单片段操作）

**Files:**
- Modify: `web/src/EditorPage.tsx`

- [ ] **Step 1: 实现**

1a. import 追加（合并进现有 `./api` import）：`newGroup, joinGroup, leaveGroup, deleteGroup, duplicateGroup, moveGroup, dissolveGroup`；并 `import { GroupToolbar } from "./GroupToolbar";`

1b. 状态：在 `const [playing, setPlaying] = useState(false);` 后加：

```tsx
  const [activeGroupId, setActiveGroupId] = useState(0);
```

1c. 当前片段的组：在 `currentClip` 定义后加：

```tsx
  const currentGroupId = (currentClip as any)?.group_id ?? 0;
```

1d. 中线移到已分组片段时把它设为活动组：加一个 effect（放在乐观同步 clips 的 effect 之后）：

```tsx
  useEffect(() => {
    if (currentGroupId !== 0) setActiveGroupId(currentGroupId);
  }, [currentGroupId]);
```

1e. 分组操作 handlers（放在 `handleMove` 之后）：

```tsx
  async function gNew() {
    if (!currentClip) return;
    await flushTransform();
    try { await newGroup(projectId, currentClip.id); setCanUndo(true); setLastAction("已新建分组"); }
    catch (e) { setLastAction("新建分组失败: " + (e instanceof Error ? e.message : "")); }
    setTimeout(() => setLastAction(""), 2000); refresh();
  }
  async function gJoin() {
    if (!currentClip || !activeGroupId) return;
    await flushTransform();
    try { await joinGroup(projectId, currentClip.id, activeGroupId); setCanUndo(true); setLastAction("已加入本组"); }
    catch (e) { setLastAction("加入失败: " + (e instanceof Error ? e.message : "")); }
    setTimeout(() => setLastAction(""), 2000); refresh();
  }
  async function gLeave() {
    if (!currentClip) return;
    try { await leaveGroup(projectId, currentClip.id); setCanUndo(true); setLastAction("已移出分组"); }
    catch (e) { setLastAction("移出失败: " + (e instanceof Error ? e.message : "")); }
    setTimeout(() => setLastAction(""), 2000); refresh();
  }
  async function gDelete() {
    if (!currentGroupId) return;
    try { await deleteGroup(projectId, currentGroupId); setCanUndo(true); setLastAction("已删除整组"); }
    catch (e) { setLastAction("删除组失败: " + (e instanceof Error ? e.message : "")); }
    setTimeout(() => setLastAction(""), 2000); refresh();
  }
  async function gDuplicate() {
    if (!currentGroupId) return;
    try { await duplicateGroup(projectId, currentGroupId); setCanUndo(true); setLastAction("已复制整组"); }
    catch (e) { setLastAction("复制组失败: " + (e instanceof Error ? e.message : "")); }
    setTimeout(() => setLastAction(""), 2000); refresh();
  }
  async function gMove(dir: number) {
    if (!currentGroupId) return;
    try { await moveGroup(projectId, currentGroupId, dir); setCanUndo(true); setLastAction(dir < 0 ? "整组左移" : "整组右移"); }
    catch (e) { setLastAction("移动组失败: " + (e instanceof Error ? e.message : "")); }
    setTimeout(() => setLastAction(""), 2000); refresh();
  }
  async function gDissolve() {
    if (!currentGroupId) return;
    try { await dissolveGroup(projectId, currentGroupId); setLastAction("已解散分组"); setActiveGroupId(0); }
    catch (e) { setLastAction("解散失败: " + (e instanceof Error ? e.message : "")); }
    setTimeout(() => setLastAction(""), 2000); refresh();
  }
```

1f. 已分组时禁用单片段结构操作：把 `<ClipToolbar` 的 `hasClip={!!currentClip}` 改为 `hasClip={!!currentClip && currentGroupId === 0}`；把"左移片段/右移片段"两个按钮的 `disabled={!currentClip}` 改为 `disabled={!currentClip || currentGroupId !== 0}`。

1g. 在"左移片段/右移片段"那一行 `</div>` 之后插入 GroupToolbar：

```tsx
      <GroupToolbar
        grouped={currentGroupId !== 0}
        hasActiveGroup={activeGroupId !== 0}
        hasClip={!!currentClip}
        onNew={gNew}
        onJoin={gJoin}
        onLeave={gLeave}
        onDelete={gDelete}
        onDuplicate={gDuplicate}
        onMoveLeft={() => gMove(-1)}
        onMoveRight={() => gMove(1)}
        onDissolve={gDissolve}
      />
```

- [ ] **Step 2: 验证编译 + 全量前端测试**

Run: `cd web && npx tsc -b && npm test`
Expected: 编译通过，全部 PASS

- [ ] **Step 3: Commit**

```bash
git add web/src/EditorPage.tsx
git commit -m "feat: EditorPage 接线分组(activeGroupId+禁用单片段操作+GroupToolbar)"
```

---

## Task 9: 全量验证 + Docker 重建

**Files:** 无（验证）

- [ ] **Step 1: 全量测试**

Run: `go test ./... -short && cd web && npm test && npx tsc -b && npm run build`
Expected: Go 全包 PASS、前端全部 PASS、构建成功

- [ ] **Step 2: Docker 重建并起服务**

Run: `docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build`
然后 `curl -s -o /dev/null -w "%{http_code}" http://localhost:8080/` 期望 200

- [ ] **Step 3: API 冒烟（新建组→复制组→整组移动→删除组→撤销）**

用 curl 登录后对项目 5 跑一遍 7 个端点，确认返回 200 且 clips 的 group_id 符合预期；每步后 undo 恢复。

- [ ] **Step 4: 手机端目视**

http://192.168.192.24:8080：选片段→新建分组（红框+G1）→移到相邻片段→加入本组（块续接）→复制整组（副本块跟随其后）→整组左右移→删除/解散；确认已分组时分割/合并/单独移动按钮置灰。

- [ ] **Step 5: 写验证记录**

`docs/test/clip-grouping-verification-2026-06-03.md`（含修订历史）。

```bash
git add docs/test/clip-grouping-verification-2026-06-03.md
git commit -m "test: 视频分组验证记录"
```

---

## Self-Review 结论
- **Spec 覆盖：** 数据模型(T1)、纯函数全部操作(T2/T3)、API(T4)、前端 API(T5)、红框块(T6)、按钮+启用态(T7)、activeGroupId+禁用单片段(T8)、约束(T8 1f)、多组(T6 groupOrder)、undo/redo(T1 snapshot)、三条细化(已分组禁新建 T2/T7、复制副本成新组接原组后 T3、加入续接组尾 T2)。均有任务覆盖。
- **占位符：** 无。
- **类型一致：** `GroupID`(Go)/`group_id`(json/ts) 一致；纯函数签名与 handler 调用一致；GroupToolbar props 与 EditorPage 传参一致。
