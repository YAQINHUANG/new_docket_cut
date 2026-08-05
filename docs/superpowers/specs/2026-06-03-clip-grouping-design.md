# 设计：持久视频分组 + 批量操作（需求 2）

修订历史:

- V1 (2026-06-03): 初始版本。确定持久分组(clip 加 group_id)、加入/移出按钮交互、连续块不变量、允许多组、批量删除/复制/移动/解散，及三条细化(已分组不可新建组/复制副本成新组接在原组后/加入续接到组尾)。

---

## 1. 背景与目标

时间线片段当前为单选（中线选中）。用户需要把多个相邻片段当作一个**视频块**整体操作：批量复制、移动、删除。合并(merge)只能把同源片段并成单个 clip，无法表达"多段作为一个块一起操作"，故引入**持久分组**。

**目标：** 把若干**相邻**片段标记为一个组（红框块，可多组），对组做整体 复制 / 左右移动 / 删除 / 解散；组随项目持久化、纳入 undo/redo。

**非目标（YAGNI）：** 组名/自定义颜色；跨项目组；嵌套组；非连续组。

## 2. 数据模型

`clips` 表新增列：

```text
group_id INTEGER NOT NULL DEFAULT 0   -- 0 = 未分组；相同非零值 = 同一连续块组
```

**不变量：** 同一 `group_id`（非零）的片段在时间线上必须**连续相邻**（构成一个块）。所有改变顺序/成员的操作都必须维持该不变量。

字段贯穿：`store.Clip`、`store.ClipInput`、`timeline.TClip`、`toTClips/toClipInputs/clipsToInputs`、`ReplaceClips`、`snapshotClips`（undo/redo 一并保存恢复）。新组 id 由后端分配（取当前项目 `max(group_id)+1`）。

## 3. 交互与视觉

工具栏新增按钮（基于中线当前片段）：

| 按钮 | 启用条件 | 行为 |
|---|---|---|
| 新建分组 | 当前片段**未分组** | 给当前片段分配新 group_id；activeGroupId = 新 id |
| 加入本组 | 有 activeGroupId 且当前片段未分组 | 当前片段并入 activeGroupId，**重排到该组块末尾**保持连续 |
| 移出分组 | 当前片段已分组 | 清除当前片段 group_id（从块尾移出，维持其余连续）|
| 删除整组 | 当前片段已分组 | 删除当前片段所在组的全部片段 |
| 复制整组 | 当前片段已分组 | 在原组块**后面**插入整块副本，**副本为一个新组** |
| 整组左移 / 右移 | 当前片段已分组 | 整块与相邻非组片段交换位置 |
| 解散分组 | 当前片段已分组 | 清除该组所有片段的 group_id |

**activeGroupId（前端状态）：** 由"新建分组"设为新 id；当中线移到某已分组片段时设为该片段的组 id。用于"加入本组"的目标。

**视觉（Timeline canvas）：** 每个组用**红色粗框**(`#ff3b30`，线宽 3)包住整块，块左上角标 `G{n}`（n 为组序号）区分多组。单个选中片段仍用绿色描边（需求 4），与红框可叠加。

## 4. 约束

当前中线片段**已分组**时，禁用会破坏块结构的单片段操作：**分割、合并、单独复制、单独左右移**（按钮置灰）。此时只能用组级操作 + 移出/解散。新建分组在已分组片段上禁用。

## 5. 后端（纯函数 + 端点）

`internal/timeline/group.go`（纯函数，可单测，维持连续不变量）：

```go
// 新建：current 未分组时分配新组号(由调用方传入 newID)
func NewGroup(cs []TClip, clipID int64, newID int64) ([]TClip, error)
// 加入：把 clipID 并入 groupID，重排到该组块末尾
func JoinGroup(cs []TClip, clipID int64, groupID int64) ([]TClip, error)
// 移出：清 group_id（移到块尾外，保持其余连续）
func LeaveGroup(cs []TClip, clipID int64) ([]TClip, error)
// 删除整组
func DeleteGroup(cs []TClip, groupID int64) ([]TClip, error)
// 复制整组：块后插入副本，副本为新组 newID
func DuplicateGroup(cs []TClip, groupID int64, newID int64) ([]TClip, error)
// 整组移动：dir=-1 左 / +1 右，与相邻非组片段交换
func MoveGroup(cs []TClip, groupID int64, dir int) ([]TClip, error)
// 解散
func Dissolve(cs []TClip, groupID int64) ([]TClip, error)
```

API 端点（经 `editWithHistory`，复用 ID 保持型 `ReplaceClips`）：

```text
POST /projects/:id/groups/new        {clip_id}
POST /projects/:id/groups/join       {clip_id, group_id}
POST /projects/:id/clips/:cid/leave-group
POST /projects/:id/groups/:gid/delete
POST /projects/:id/groups/:gid/duplicate
POST /projects/:id/groups/:gid/move  {dir}
POST /projects/:id/groups/:gid/dissolve
```

新 group_id 由 handler 取 `max(group_id)+1` 后传入纯函数。

## 6. 前端

- `api.ts`：上述端点封装。
- `Timeline.tsx`：按 group_id 分组画红框块 + `G{n}` 标签（`ClipData` 加 `group_id`）。
- `ClipToolbar` 或新 `GroupToolbar`：组按钮 + 启用态。
- `EditorPage.tsx`：`activeGroupId` 状态接线；已分组时禁用单片段结构操作；操作后 `refresh()`。

## 7. 测试

- 后端纯函数 TDD：连续不变量、各操作（新建/加入续接到尾/移出/删除/复制副本接原组后且为新组/整组移动/解散）、多组共存。
- store：group_id 持久化 + undo/redo 恢复。
- api：端点 happy-path（httptest）。
- 前端：Timeline 红框渲染、工具栏启用态、组操作调用正确端点。

## 8. 数据流

中线选中片段 → 读 `currentClip.group_id` 判定按钮启用态 → 点组按钮调端点 → 后端纯函数维持连续不变量 + ID 保持 ReplaceClips + PushHistory → 返回新 clips → 前端 refresh → Timeline 重画红框块。
