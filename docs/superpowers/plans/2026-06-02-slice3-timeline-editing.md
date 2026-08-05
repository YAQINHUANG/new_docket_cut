# 切片 3：时间线 + 编辑核心 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在素材就绪基础上实现固定居中播放头时间线与全部基础编辑操作：分割/拖边修剪/删除(涟漪)/拖动排序/与下一段合并/复制剪切粘贴(含跨项目)/复制片段/跳剪辑点 + 撤销重做(≥50步) + 实时自动保存；前端 Canvas 时间线(条带渲染、自适应刻度、磁吸、片段上下文工具条) + 手势(滚动/捏合/长按拾起重排/修剪)。

**Architecture:** 编辑操作以纯函数 `[]TClip -> []TClip` 实现（`internal/timeline/ops.go`），API 应用后整表重写 clips 并压入历史快照(undo/redo)。前端把时间线数学(帧↔像素/命中/磁吸)与手势仲裁抽成可单测的纯模块，Canvas 组件只做渲染。沿用 slice 1/2 模式。

**Tech Stack:** Go 1.26、Gin、SQLite、React+Vite+TS、Canvas 2D、Pointer Events、Vitest。

---

修订历史:

- V1 (2026-06-02): 初始版本。对应需求 V6 §3.2 固定居中模型、O-01~O-09、O-18/O-22/O-23/O-24、F-08/F-10、D-07。前置依赖：slice 1（骨架）、slice 2（素材/条带/帧图）。O-16/O-17 因依赖 transform 字段移至 slice 4。

---

## 范围

**做：** 帧权威 clip 列表 + 涟漪；分割/修剪/删除/排序/合并/复制剪切粘贴(含跨项目)/复制片段(duplicate)/跳剪辑点；撤销重做≥50步；自动保存+崩溃恢复；前端固定居中 Canvas 时间线(条带/刻度/中线)、手势(滚动/捏合缩放/长按拾起重排/拖边修剪)、磁吸(辅助线+触觉+视口内)、片段上下文工具条、缩放复位与首尾跳转。
**不做（后续）：** 画面变换/参数面板/复制属性/替换片段(slice 4)、从源导出/音频(slice 5)、重链/弱网(slice 6)。

## 文件结构（增量）

```text
internal/timeline/ops.go + ops_test.go      # 纯函数编辑操作
internal/store/store.go (修改)              # ReplaceClips + history(undo/redo)
internal/store/history_test.go              # undo/redo 测试
internal/api/api.go (修改)                  # 编辑/撤销重做端点
web/src/timelineMath.ts + .test.ts          # 帧↔像素/命中/磁吸(纯)
web/src/timelineGesture.ts + .test.ts       # 手势仲裁状态机(纯)
web/src/Timeline.tsx + .test.tsx            # Canvas 时间线组件
web/src/ClipToolbar.tsx + .test.tsx         # 片段上下文工具条
web/src/EditorPage.tsx (修改)               # 接线编辑操作
web/src/api.ts (修改)                       # 编辑 API
```

---

## Task 1: 纯函数编辑操作（split/trim/delete+ripple/reorder/merge/duplicate）

**Files:** Create `internal/timeline/ops.go`, `internal/timeline/ops_test.go`

- [ ] **Step 1: 写测试**

```go
// internal/timeline/ops_test.go
package timeline

import "testing"

func clips() []TClip {
 return []TClip{
  {ID: 1, SourceID: 10, In: 0, Out: 100},
  {ID: 2, SourceID: 11, In: 0, Out: 50},
  {ID: 3, SourceID: 12, In: 0, Out: 80},
 }
}

func TestStartFrameDerivation(t *testing.T) {
 c := clips()
 if StartFrame(c, 0) != 0 || StartFrame(c, 1) != 100 || StartFrame(c, 2) != 150 {
  t.Fatalf("start frames wrong")
 }
}

func TestSplitAt(t *testing.T) {
 out, err := Split(clips(), 1, 30)
 if err != nil {
  t.Fatal(err)
 }
 if len(out) != 4 {
  t.Fatalf("want 4 clips, got %d", len(out))
 }
 if out[0].In != 0 || out[0].Out != 30 || out[1].In != 30 || out[1].Out != 100 {
  t.Fatalf("split bounds: %+v", out[:2])
 }
}

func TestTrimRipples(t *testing.T) {
 out, _ := Trim(clips(), 0, 10, 60)
 if out[0].In != 10 || out[0].Out != 60 {
  t.Fatalf("trim: %+v", out[0])
 }
 if StartFrame(out, 1) != 50 {
  t.Fatalf("ripple after trim: %d", StartFrame(out, 1))
 }
}

func TestDeleteRipples(t *testing.T) {
 out, _ := Delete(clips(), 2)
 if len(out) != 2 || out[1].ID != 3 {
  t.Fatalf("delete: %+v", out)
 }
 if StartFrame(out, 1) != 100 {
  t.Fatalf("ripple after delete")
 }
}

func TestReorderACB(t *testing.T) {
 out, _ := Reorder(clips(), 3, 1)
 if out[0].ID != 1 || out[1].ID != 3 || out[2].ID != 2 {
  t.Fatalf("reorder: %v %v %v", out[0].ID, out[1].ID, out[2].ID)
 }
}

func TestMergeWithNext(t *testing.T) {
 c := []TClip{{ID: 1, SourceID: 10, In: 0, Out: 50}, {ID: 2, SourceID: 10, In: 50, Out: 90}}
 out, err := MergeWithNext(c, 1)
 if err != nil {
  t.Fatal(err)
 }
 if len(out) != 1 || out[0].In != 0 || out[0].Out != 90 {
  t.Fatalf("merge: %+v", out)
 }
}

func TestMergeRejectsNonAdjacentSource(t *testing.T) {
 if _, err := MergeWithNext(clips(), 1); err == nil {
  t.Fatal("different sources should not merge")
 }
}

func TestDuplicate(t *testing.T) {
 out, _ := Duplicate(clips(), 2)
 if len(out) != 4 || out[2].SourceID != 11 {
  t.Fatalf("duplicate: %+v", out)
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现 `ops.go`**

```go
// internal/timeline/ops.go
package timeline

import (
 "errors"
 "slices"
)

// TClip 是时间线上一个片段（帧权威；顺序即列表顺序，timeline_start 派生）。
type TClip struct {
 ID       int64 `json:"id"`
 SourceID int64 `json:"source_id"`
 In       int   `json:"in_frame"`
 Out      int   `json:"out_frame"`
}

func (c TClip) Len() int { return c.Out - c.In }

func StartFrame(cs []TClip, i int) int {
 f := 0
 for k := 0; k < i; k++ {
  f += cs[k].Len()
 }
 return f
}

func indexOf(cs []TClip, id int64) int {
 for i, c := range cs {
  if c.ID == id {
   return i
  }
 }
 return -1
}

func Split(cs []TClip, clipID int64, offset int) ([]TClip, error) {
 i := indexOf(cs, clipID)
 if i < 0 {
  return nil, errors.New("clip not found")
 }
 c := cs[i]
 if offset <= 0 || offset >= c.Len() {
  return nil, errors.New("split offset out of range")
 }
 left := c
 left.Out = c.In + offset
 right := TClip{ID: 0, SourceID: c.SourceID, In: c.In + offset, Out: c.Out}
 out := slices.Clone(cs)
 out[i] = left
 out = slices.Insert(out, i+1, right)
 return out, nil
}

func Trim(cs []TClip, i int, newIn, newOut int) ([]TClip, error) {
 if i < 0 || i >= len(cs) {
  return nil, errors.New("index out of range")
 }
 if newIn < 0 || newOut <= newIn {
  return nil, errors.New("invalid trim range")
 }
 out := slices.Clone(cs)
 out[i].In = newIn
 out[i].Out = newOut
 return out, nil
}

func Delete(cs []TClip, clipID int64) ([]TClip, error) {
 i := indexOf(cs, clipID)
 if i < 0 {
  return nil, errors.New("clip not found")
 }
 return slices.Delete(slices.Clone(cs), i, i+1), nil
}

func Reorder(cs []TClip, clipID int64, toIndex int) ([]TClip, error) {
 i := indexOf(cs, clipID)
 if i < 0 {
  return nil, errors.New("clip not found")
 }
 if toIndex < 0 || toIndex >= len(cs) {
  return nil, errors.New("target index out of range")
 }
 out := slices.Clone(cs)
 c := out[i]
 out = slices.Delete(out, i, i+1)
 out = slices.Insert(out, toIndex, c)
 return out, nil
}

func MergeWithNext(cs []TClip, clipID int64) ([]TClip, error) {
 i := indexOf(cs, clipID)
 if i < 0 || i+1 >= len(cs) {
  return nil, errors.New("no next clip")
 }
 a, b := cs[i], cs[i+1]
 if a.SourceID != b.SourceID || a.Out != b.In {
  return nil, errors.New("clips not mergeable (different source or not contiguous)")
 }
 out := slices.Clone(cs)
 out[i].Out = b.Out
 out = slices.Delete(out, i+1, i+2)
 return out, nil
}

func Duplicate(cs []TClip, clipID int64) ([]TClip, error) {
 i := indexOf(cs, clipID)
 if i < 0 {
  return nil, errors.New("clip not found")
 }
 c := cs[i]
 c.ID = 0
 return slices.Insert(slices.Clone(cs), i+1, c), nil
}

// InsertAfter 在 afterClipID 之后插入 newClip（afterClipID=0 表示插到最前）。
func InsertAfter(cs []TClip, afterClipID int64, nc TClip) ([]TClip, error) {
 if afterClipID == 0 {
  return slices.Insert(slices.Clone(cs), 0, nc), nil
 }
 i := indexOf(cs, afterClipID)
 if i < 0 {
  return nil, errors.New("anchor clip not found")
 }
 return slices.Insert(slices.Clone(cs), i+1, nc), nil
}
```

- [ ] **Step 4: 运行确认通过** → `go test ./internal/timeline/ -v` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 时间线编辑纯函数(split/trim/delete/reorder/merge/duplicate)"`

---

## Task 2: store — ReplaceClips + 历史(undo/redo)

**Files:** Modify `internal/store/store.go`; Create `internal/store/history_test.go`

- [ ] **Step 1: 写测试**

```go
// internal/store/history_test.go
package store

import "testing"

func TestReplaceClipsAndHistory(t *testing.T) {
 s := newTestStore(t)
 p, _ := s.CreateProject("P")
 s.ReplaceClips(p.ID, []ClipInput{{SourceID: 1, InFrame: 0, OutFrame: 50}, {SourceID: 1, InFrame: 50, OutFrame: 90}})
 if v := s.ClipsCount(p.ID); v != 2 {
  t.Fatalf("want 2 clips, got %d", v)
 }
 s.PushHistory(p.ID)
 s.ReplaceClips(p.ID, []ClipInput{{SourceID: 1, InFrame: 0, OutFrame: 90}})
 if s.ClipsCount(p.ID) != 1 {
  t.Fatal("want 1 after merge")
 }
 if err := s.Undo(p.ID); err != nil {
  t.Fatalf("undo: %v", err)
 }
 if s.ClipsCount(p.ID) != 2 {
  t.Fatalf("undo should restore 2 clips, got %d", s.ClipsCount(p.ID))
 }
 if err := s.Redo(p.ID); err != nil {
  t.Fatalf("redo: %v", err)
 }
 if s.ClipsCount(p.ID) != 1 {
  t.Fatal("redo should give 1 clip")
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — 在 `store.go`：
  - `type ClipInput struct{ SourceID int64`json:"source_id"`; InFrame int`json:"in_frame"`; OutFrame int`json:"out_frame"`}`。
  - `ReplaceClips(projectID int64, clips []ClipInput) error`：事务内 `DELETE FROM clips WHERE project_id=?` 后按 index 作 sort_order 批量插入；`projects.version` +1（先 `ensureColumn("projects","version","INTEGER NOT NULL DEFAULT 0")`）。
  - `ClipsCount(projectID) int`。
  - 历史表：`CREATE TABLE IF NOT EXISTS snaps(project_id INTEGER, stack TEXT, seq INTEGER, json TEXT)`（stack ∈ {undo,redo}）。
    - `PushHistory(projectID)`：snapshot 当前 clips→压 undo 栈（seq 递增）、清空 redo 栈、undo 栈超 50 删最旧。
    - `Undo(projectID)`：当前 clips 压 redo；弹 undo 顶 json→`ReplaceClips`。无可撤销则返回错误。
    - `Redo(projectID)`：对称。
  - 快照 = `[]ClipInput` 的 JSON（不含 ID，避免漂移）。辅助：

```go
func (s *Store) snapshotClips(projectID int64) ([]ClipInput, error) {
 cs, err := s.ListClips(projectID)
 if err != nil {
  return nil, err
 }
 out := make([]ClipInput, len(cs))
 for i, c := range cs {
  out[i] = ClipInput{SourceID: c.SourceID, InFrame: c.InFrame, OutFrame: c.OutFrame}
 }
 return out, nil
}
```

- [ ] **Step 4: 运行确认通过** → `go test ./internal/store/ -v` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: store ReplaceClips + 撤销/重做历史(≥50步快照)"`

---

## Task 3: API — 编辑操作 + 撤销/重做端点

**Files:** Modify `internal/api/api.go`

- [ ] **Step 1: 写 httptest 测试** — 登录建项目，`ReplaceClips` 造 2 片段；①`POST /projects/:id/clips/split {clip_id, offset}`→3 片段；②`POST /projects/:id/clips/:cid/delete`→涟漪后 2；③`POST /projects/:id/undo`→回 3；④`POST /projects/:id/redo`→回 2。断言每步 `GET /clips` 数量与帧。

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — 通用 handler 模式：读当前 clips→转 `[]timeline.TClip`→`store.PushHistory`→调对应 `timeline.Xxx`→校验源时长上界（`out <= sourceFrameCount`，frameCount=`SecondsToFrames(source.DurationSec, fps)`）→`store.ReplaceClips`→返回新 clips。端点：
  - `POST /projects/:id/clips/split {clip_id, offset}`
  - `POST /projects/:id/clips/:cid/trim {in_frame, out_frame}`
  - `POST /projects/:id/clips/:cid/delete`
  - `POST /projects/:id/clips/:cid/move {to_index}`
  - `POST /projects/:id/clips/:cid/merge-next`
  - `POST /projects/:id/clips/:cid/duplicate`
  - `POST /projects/:id/clips/paste {quick_hash, in_frame, out_frame, after_clip_id}`（跨项目：`FindSourceByHash` 命中→用其 source_id；未命中→409 + 提示"目标项目未导入对应源"）
  - `POST /projects/:id/undo`、`POST /projects/:id/redo`
  - 操作即持久化（满足 F-08）。

- [ ] **Step 4: 运行确认通过** → `go test ./... -short` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: API 编辑操作端点+撤销/重做+自动保存"`

---

## Task 4: 前端时间线数学（纯模块）

**Files:** Create `web/src/timelineMath.ts`, `web/src/timelineMath.test.ts`

- [ ] **Step 1: 写测试**

```ts
// web/src/timelineMath.test.ts
import { describe, it, expect } from "vitest";
import { frameToX, xToFrame, clipAtFrame, snapFrame } from "./timelineMath";

const clips = [
  { id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 0 },
  { id: 2, source_id: 11, in_frame: 0, out_frame: 50, sort_order: 1 },
];
describe("timelineMath", () => {
  it("frame<->x roundtrip", () => {
    expect(frameToX(60, 2, 0)).toBe(120);
    expect(xToFrame(120, 2, 0)).toBe(60);
  });
  it("clipAtFrame by cumulative start", () => {
    expect(clipAtFrame(clips, 0)?.id).toBe(1);
    expect(clipAtFrame(clips, 120)?.id).toBe(2);
  });
  it("snapFrame within threshold", () => {
    expect(snapFrame(98, [0, 100, 150], 4)).toBe(100);
    expect(snapFrame(90, [0, 100, 150], 4)).toBe(90);
  });
});
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```ts
// web/src/timelineMath.ts
import type { Clip } from "./api";

export const frameToX = (frame: number, pxPerFrame: number, scrollFrame: number) =>
  (frame - scrollFrame) * pxPerFrame;
export const xToFrame = (x: number, pxPerFrame: number, scrollFrame: number) =>
  Math.round(x / pxPerFrame + scrollFrame);

export function clipStarts(clips: Clip[]): number[] {
  const starts: number[] = [];
  let f = 0;
  for (const c of clips) { starts.push(f); f += c.out_frame - c.in_frame; }
  return starts;
}
export function totalFrames(clips: Clip[]): number {
  return clips.reduce((s, c) => s + (c.out_frame - c.in_frame), 0);
}
export function clipAtFrame(clips: Clip[], frame: number): Clip | null {
  let f = 0;
  for (const c of clips) {
    const len = c.out_frame - c.in_frame;
    if (frame >= f && frame < f + len) return c;
    f += len;
  }
  return clips.length ? clips[clips.length - 1] : null;
}
export function boundaries(clips: Clip[]): number[] {
  const b = clipStarts(clips);
  b.push(totalFrames(clips));
  return b;
}
export function snapFrame(frame: number, targets: number[], thresholdFrames: number): number {
  let best = frame, bestD = thresholdFrames + 1;
  for (const t of targets) {
    const d = Math.abs(t - frame);
    if (d <= thresholdFrames && d < bestD) { best = t; bestD = d; }
  }
  return best;
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 前端时间线数学(帧/像素/命中/磁吸,纯模块)"`

---

## Task 5: 前端手势仲裁状态机（纯模块）

**Files:** Create `web/src/timelineGesture.ts`, `web/src/timelineGesture.test.ts`

- [ ] **Step 1: 写测试** — 喂指针事件断言识别：单指横移>8px→`scroll`；双指→`pinch`；按在片段且静止≥500ms→`longpress`；按在修剪手柄且横移→`trim`。

```ts
// web/src/timelineGesture.test.ts (要点)
import { describe, it, expect } from "vitest";
import { GestureMachine } from "./timelineGesture";

describe("GestureMachine", () => {
  it("single-finger horizontal move => scroll", () => {
    const m = new GestureMachine();
    m.feed({ type: "down", pointers: 1, x: 50, y: 60, t: 0 });
    m.feed({ type: "move", pointers: 1, x: 90, y: 62, t: 50 });
    expect(m.gesture).toBe("scroll");
  });
  it("hold still on clip => longpress", () => {
    const m = new GestureMachine();
    m.feed({ type: "down", pointers: 1, x: 50, y: 60, t: 0, onClip: 2 });
    m.feed({ type: "tick", t: 520 });
    expect(m.gesture).toBe("longpress");
  });
  it("two pointers => pinch", () => {
    const m = new GestureMachine();
    m.feed({ type: "down", pointers: 2, x: 50, y: 60, t: 0 });
    expect(m.gesture).toBe("pinch");
  });
});
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — `GestureMachine`：记录起点/指针数/计时；规则：2 指=pinch；`onHandle` 且横移>4px=trim；`onClip` 且静止≥500ms=longpress；否则横移>8px=scroll。暴露 `gesture` 与回调 `onScroll/onPinch/onPickup/onTrim`。`feed` 接受 `{type:'down'|'move'|'up'|'tick', pointers, x, y, t, onClip?, onHandle?}`。
- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 前端手势仲裁状态机(滚动/捏合/长按/修剪,纯模块)"`

---

## Task 6: Canvas 时间线组件（固定居中 + 条带 + 刻度 + 磁吸辅助线）

**Files:** Create `web/src/Timeline.tsx`, `web/src/Timeline.test.tsx`

- [ ] **Step 1: 写测试** — jsdom + mock `HTMLCanvasElement.prototype.getContext`（返回记录调用的桩）；断言：给定 clips+scrollFrame，组件把中线帧通过 `props.onSeek` 上报；点"分割"以中线帧调 `props.onSplit(centerFrame)`。测交互回调与几何，不测像素。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — `Timeline` props：`clips, pxPerFrame, scrollFrame, onScroll, onSeek, onPickup, onDrop, onTrim, snapEnabled`。固定中线竖线；当前帧=`scrollFrame + viewFramesHalf`。渲染片段块(`clipStarts`)、条带(`sourceStripURL` slice2，按 pxPerFrame 选密度)、自适应刻度(D-07：按 pxPerFrame 选 10min/1min/10s/1s/帧)、中线、磁吸动画虚线。接 `GestureMachine`+`timelineMath`：drag→scroll(吸附 `snapFrame(boundaries)`)；pinch→改 pxPerFrame；longpress→onPickup + 插入指示线 + 松手 onDrop(toIndex)；trim→onTrim。吸附/拾起触觉 `navigator.vibrate?.(10)`。
- [ ] **Step 4: 运行确认通过 + 构建** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 固定居中 Canvas 时间线(条带/刻度/中线/磁吸/手势)"`

---

## Task 7: 片段上下文工具条 + 编辑接线

**Files:** Create `web/src/ClipToolbar.tsx`, `web/src/ClipToolbar.test.tsx`; Modify `web/src/EditorPage.tsx`, `web/src/api.ts`

- [ ] **Step 1: 写测试** — `ClipToolbar`：选中 clip 时渲染 分割/删除/复制片段/与下一段合并/复制/剪切/跳上一/跳下一 按钮；点击触发对应回调。`api.ts`：`splitClip/trimClip/deleteClip/moveClip/mergeNext/duplicateClip/pasteClip/undo/redo` 调对应 URL。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — `api.ts` 增编辑函数；`ClipToolbar` 浮出动作条；`EditorPage` 用 `Timeline` 替换片段列表，接线：中线 seek、分割(中线帧)、撤销/重做、跳剪辑点(`boundaries`)、复制/剪切到内存剪贴板(含 quick_hash)、粘贴(`pasteClip`)。
- [ ] **Step 4: 运行确认通过 + 构建** → `npm run test && npm run build` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 片段上下文工具条 + 编辑操作接线"`

---

## Task 8: 集成验证

- [ ] **Step 1:** `go test ./... -short` + `npm run test` 全绿
- [ ] **Step 2:** 浏览器(电脑+手机)真实操作：滚动定位、分割、拖边修剪、删除涟漪、长按拖动排序(A B C→A C B)、与下一段合并、复制粘贴、复制片段、跳剪辑点、撤销/重做；确认磁吸辅助线与刷新后状态保留
- [ ] **Step 3:** 写 `docs/test/slice3-verification-2026-06-02.md`（含修订历史）
- [ ] **Step 4: Commit** — `git commit -am "test: 切片3 时间线编辑验证记录"`

---

## 完成标准

- 编辑纯函数全测过；undo/redo≥50步；前端固定居中时间线可滚动/缩放/分割/修剪/删除/排序/合并/复制粘贴/复制片段/跳剪辑点，磁吸生效，自动保存+刷新恢复。

## Self-Review

- 覆盖：§3.2(T4/T5/T6)、O-01缩放(T6)、O-02分割(T1/T3/T6)、O-03删除涟漪(T1/T3)、O-04排序(T1/T6)、O-05修剪(T1/T3/T6)、O-06磁吸(T4/T6)、O-07撤销重做(T2/T3)、O-08复制剪切粘贴含跨项目(T3/T7)、O-09合并(T1/T3)、O-18跳剪辑点(T7)、O-22缩放复位首尾跳转(T6/T7)、O-23上下文工具条(T7)、O-24复制片段(T1/T3/T7)、F-08自动保存(T2/T3)、F-10帧权威(T1)、D-07刻度(T6)。
- 类型一致：`TClip`(T1)/`ClipInput`(T2) 与 API(T3) 对齐；前端 `Clip`(slice1) 复用，`timelineMath`(T4)/`GestureMachine`(T5) 被 `Timeline`(T6) 使用。O-16/O-17 移至 slice 4（依赖 transform）。
