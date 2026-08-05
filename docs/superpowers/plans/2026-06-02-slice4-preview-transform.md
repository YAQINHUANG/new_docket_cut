# 切片 4：预览 + 画面变换 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现预览播放与画面变换：预览区实时帧/播放暂停/全屏/帧步进/时间码(向下取整)；片段变换(缩放/旋转/平移/镜像翻转/Contain/Cover/Custom)与参数面板**双向实时同步**；切换输出比例、↻90°；复制/粘贴属性、替换片段。变换参数入库供导出(slice 5)读取。

**Architecture:** 后端给 clips 加 transform 字段并扩展 `ClipInput`（随 ReplaceClips/undo 一并流转）；项目加 `aspect_ratio`。变换/适配/时间码数学抽成可单测纯模块。前端预览用代理 `<video>` + 输出比例画框 + CSS 变换，手势与参数面板共享一份 transform state 实现双向绑定。

**Tech Stack:** Go 1.26、Gin、SQLite、React+Vite+TS、Vitest、CSS transform / Pointer Events。

---

修订历史:

- V1 (2026-06-02): 初始版本。对应需求 V6 D-02/D-03/D-04/D-09、O-11~O-17、O-25。前置依赖：slice 1–3。变换字段为 slice 5 导出滤镜所读取。

---

## 范围

**做：** 预览播放/暂停/全屏/scrub/帧步进(1/5/10/30/60)；时间码 HH:MM:SS:FF 向下取整；clip transform(tx/ty/scale/rotation/fit_mode/flip)；预览手势↔参数面板双向同步；输出比例切换；↻90°；镜像翻转；复制/粘贴属性；替换片段。
**不做（后续）：** 从源导出与音频(slice 5)、重链/弱网/清理(slice 6)、调速/调色(后续版本)。

## 文件结构（增量）

```text
internal/store/store.go (修改)              # clips transform 字段 + ClipInput 扩展 + project aspect_ratio
internal/timeline/transform.go + _test.go   # fit/timecode 纯数学(后端供导出复用)
internal/api/api.go (修改)                  # 更新变换/比例/复制属性/替换源
web/src/transform.ts + .test.ts             # 适配/CSS变换/时间码(纯)
web/src/PreviewPlayer.tsx + .test.tsx       # 预览播放/全屏/帧步进/时间码
web/src/ParamPanel.tsx + .test.tsx          # 参数面板(双向绑定)
web/src/EditorPage.tsx (修改)               # 接线
web/src/api.ts (修改)                       # 变换/比例/属性/替换 API
```

---

## Task 1: store — clips transform 字段 + project aspect_ratio

**Files:** Modify `internal/store/store.go`; test in `internal/store/store_test.go`

- [ ] **Step 1: 写测试**

```go
// internal/store/store_test.go (追加)
func TestClipTransformPersist(t *testing.T) {
 s := newTestStore(t)
 p, _ := s.CreateProject("P")
 s.ReplaceClips(p.ID, []ClipInput{{SourceID: 1, InFrame: 0, OutFrame: 50,
  TX: 0.1, TY: -0.2, Scale: 1.5, Rotation: 90, FitMode: "cover", FlipH: true}})
 cs, _ := s.ListClips(p.ID)
 if cs[0].Scale != 1.5 || cs[0].Rotation != 90 || cs[0].FitMode != "cover" || !cs[0].FlipH {
  t.Fatalf("transform not persisted: %+v", cs[0])
 }
 s.SetAspectRatio(p.ID, "9:16")
 pr, _ := s.GetProject(p.ID)
 if pr.AspectRatio != "9:16" {
  t.Fatalf("aspect: %+v", pr)
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** —
  - `Clip`/`ClipInput` 增字段：`TX, TY, Scale, Rotation float64; FitMode string; FlipH, FlipV bool`（默认 Scale=1、FitMode="contain"，在 ReplaceClips 插入时若 Scale==0 则置 1、FitMode==""置 contain）。
  - 幂等迁移 clips 增列：`tx/ty REAL DEFAULT 0`、`scale REAL DEFAULT 1`、`rotation REAL DEFAULT 0`、`fit_mode TEXT DEFAULT 'contain'`、`flip_h/flip_v INTEGER DEFAULT 0`。
  - `ReplaceClips` 的 INSERT 与 `ListClips` 的 SELECT 带上新列。
  - `Project` 增 `AspectRatio string`（迁移 projects 加 `aspect_ratio TEXT DEFAULT '16:9'`、`version INTEGER DEFAULT 0`）。新增 `SetAspectRatio(id int64, r string) error`、`GetProject(id) (*Project, error)`。
  - `snapshotClips`(slice3) 须含 transform 字段（已随 ClipInput）。

- [ ] **Step 4: 运行确认通过** → `go test ./internal/store/ -v` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: store clip 变换字段 + 项目输出比例"`

---

## Task 2: 适配/时间码 纯数学（后端，导出复用）

**Files:** Create `internal/timeline/transform.go`, `internal/timeline/transform_test.go`

- [ ] **Step 1: 写测试**

```go
// internal/timeline/transform_test.go
package timeline

import "testing"

func approx(a, b float64) bool { d := a - b; return d < 1e-9 && d > -1e-9 }

func TestFitScaleContainCover(t *testing.T) {
 contain := FitScale(1920, 1080, 1080, 1920, "contain")
 cover := FitScale(1920, 1080, 1080, 1920, "cover")
 if !approx(contain, 1080.0/1920.0) {
  t.Fatalf("contain: %v", contain)
 }
 if !approx(cover, 1920.0/1080.0) {
  t.Fatalf("cover: %v", cover)
 }
}

func TestTimecodeFloor(t *testing.T) {
 if got := Timecode(95, 30); got != "00:00:03:05" {
  t.Fatalf("timecode: %s", got)
 }
 if got := Timecode(0, 30); got != "00:00:00:00" {
  t.Fatalf("zero: %s", got)
 }
 if got := Timecode(30, 30); got != "00:00:01:00" {
  t.Fatalf("one sec: %s", got)
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// internal/timeline/transform.go
package timeline

import "fmt"

// FitScale 计算把 src 适配进 out 画框的基础缩放（contain 取较小、cover 取较大）。
func FitScale(srcW, srcH, outW, outH int, mode string) float64 {
 sx := float64(outW) / float64(srcW)
 sy := float64(outH) / float64(srcH)
 if mode == "cover" {
  if sx > sy {
   return sx
  }
  return sy
 }
 if sx < sy {
  return sx
 }
 return sy
}

// Timecode 把帧号格式化为 HH:MM:SS:FF，秒向下取整。
func Timecode(frame, fps int) string {
 if fps <= 0 {
  fps = 30
 }
 totalSec := frame / fps
 ff := frame % fps
 h := totalSec / 3600
 m := (totalSec % 3600) / 60
 s := totalSec % 60
 return fmt.Sprintf("%02d:%02d:%02d:%02d", h, m, s, ff)
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 适配缩放/时间码(向下取整)纯数学"`

---

## Task 3: API — 更新变换/比例/复制属性/替换源

**Files:** Modify `internal/api/api.go`

- [ ] **Step 1: 写 httptest 测试** — 造 2 片段：①`PATCH /projects/:id/clips/:cid/transform {scale,rotation,fit_mode,...}` → `GET /clips` 确认；②`PUT /projects/:id/aspect {ratio:"9:16"}`→`GetProject`；③`POST /projects/:id/clips/:cid/copy-attrs-to {target_clip_ids:[...]}`；④`POST /projects/:id/clips/:cid/replace {source_id}` 保留 in/out/transform 仅换源。每步前 `PushHistory`。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — 在 `api.go`：
  - `transformHandler`(PATCH)：读 clips→`PushHistory`→改指定 clip transform→`ReplaceClips`。手动改 scale/rotation 后 `fit_mode='custom'`（前端传或 handler 检测）。
  - `aspectHandler`(PUT)：`store.SetAspectRatio`。
  - `copyAttrsHandler`：把源 clip transform 写到 target_clip_ids 每个目标。
  - `replaceHandler`：保留目标 clip 的 in/out/transform，仅改 source_id（校验目标 source ready）。
  - 路由：`PATCH /projects/:id/clips/:cid/transform`、`PUT /projects/:id/aspect`、`POST /projects/:id/clips/:cid/copy-attrs-to`、`POST /projects/:id/clips/:cid/replace`。
- [ ] **Step 4: 运行确认通过** → `go test ./... -short` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: API 变换/比例/复制属性/替换源"`

---

## Task 4: 前端 适配/CSS变换/时间码（纯模块）

**Files:** Create `web/src/transform.ts`, `web/src/transform.test.ts`

- [ ] **Step 1: 写测试**

```ts
// web/src/transform.test.ts
import { describe, it, expect } from "vitest";
import { cssTransform, timecode, fitScale } from "./transform";

describe("transform", () => {
  it("timecode floors seconds", () => {
    expect(timecode(95, 30)).toBe("00:00:03:05");
    expect(timecode(30, 30)).toBe("00:00:01:00");
  });
  it("fitScale contain/cover", () => {
    expect(fitScale(1920, 1080, 1080, 1920, "contain")).toBeCloseTo(1080 / 1920);
    expect(fitScale(1920, 1080, 1080, 1920, "cover")).toBeCloseTo(1920 / 1080);
  });
  it("cssTransform composes rotate/flip", () => {
    const s = cssTransform({ tx: 0.1, ty: 0, scale: 2, rotation: 90, flip_h: true, flip_v: false });
    expect(s).toContain("rotate(90deg)");
    expect(s).toContain("scale(-2");
  });
});
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```ts
// web/src/transform.ts
export type Transform = { tx: number; ty: number; scale: number; rotation: number; flip_h: boolean; flip_v: boolean };

export function timecode(frame: number, fps: number): string {
  if (fps <= 0) fps = 30;
  const totalSec = Math.floor(frame / fps);
  const ff = frame % fps;
  const h = Math.floor(totalSec / 3600);
  const m = Math.floor((totalSec % 3600) / 60);
  const s = totalSec % 60;
  const p = (n: number) => String(n).padStart(2, "0");
  return `${p(h)}:${p(m)}:${p(s)}:${p(ff)}`;
}

export function fitScale(srcW: number, srcH: number, outW: number, outH: number, mode: string): number {
  const sx = outW / srcW, sy = outH / srcH;
  return mode === "cover" ? Math.max(sx, sy) : Math.min(sx, sy);
}

export function cssTransform(t: Transform): string {
  const sx = t.scale * (t.flip_h ? -1 : 1);
  const sy = t.scale * (t.flip_v ? -1 : 1);
  return `translate(${t.tx * 100}%, ${t.ty * 100}%) rotate(${t.rotation}deg) scale(${sx}, ${sy})`;
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 前端 适配/CSS变换/时间码 纯模块"`

---

## Task 5: 预览播放器（代理 + 中线帧 + 时间码 + 播放/暂停/全屏/帧步进）

**Files:** Create `web/src/PreviewPlayer.tsx`, `web/src/PreviewPlayer.test.tsx`; Modify `web/src/api.ts`

- [ ] **Step 1: 写测试** — jsdom 提供 `<video>`（stub `play/pause/requestFullscreen`）；断言：传 `currentFrame`+`fps` 渲染正确时间码；点播放调 `play`、暂停调 `pause`；点帧步进按钮以 `gear` 调 `onSeek(currentFrame±gear)`；点全屏调 `requestFullscreen`。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — `PreviewPlayer` props：`clips, sources, currentFrame, fps, aspect, onSeek, transform`。输出比例画框(按 `aspect` letterbox)；活跃片段代理 `<video>` 套 `cssTransform(transform)`；顶部时间码 `timecode(currentFrame,fps)` + 总时长；控制条：⏪⏩(挡位 1/5/10/30/60；双指左右滑触发)、播放/暂停、全屏。播放时按 fps 递增 currentFrame 驱动 onSeek；弱网用帧图(`sourceFrameURL` slice2)做 scrub。
- [ ] **Step 4: 运行确认通过 + 构建** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 预览播放器(中线帧/时间码/播放暂停/全屏/帧步进)"`

---

## Task 6: 参数面板（双向绑定）+ 变换手势 + 比例/旋转/镜像/复制属性/替换

**Files:** Create `web/src/ParamPanel.tsx`, `web/src/ParamPanel.test.tsx`; Modify `web/src/PreviewPlayer.tsx`, `web/src/EditorPage.tsx`, `web/src/api.ts`

- [ ] **Step 1: 写测试** — `ParamPanel`：渲染 X/Y/缩放/旋转/Contain/Cover/Custom/重置 + 镜像/翻转 + ↻90°；改"缩放"触发 `onChange({scale})`（面板→预览）；外部 `value` 变化时输入更新（预览→面板）。`api.ts`：`setTransform/setAspect/copyAttrs/replaceSource` 调对应 URL。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** —
  - `EditorPage` 持有活跃片段 `transform` state（单一数据源）。
  - `ParamPanel` 受控：`value=transform`，`onChange` 改 state（→预览实时 `cssTransform`）；手动改缩放/旋转/平移后 `fit_mode='custom'`，点 Contain/Cover 弹确认后重算 scale=`fitScale`。
  - `PreviewPlayer` 变换模式：预览区双指 pinch/rotate、单指 pan→改同一 `transform` state（→面板数值实时更新），即双向绑定(O-11/O-12)。
  - 顶部：输出比例下拉(O-13→`setAspect`)、↻90°(O-15，rotation=(rotation+90)%360)、镜像/翻转(O-25，flip 取反)。
  - 失焦/确认后 `setTransform`(PATCH)持久化 + 入历史。
  - 复制属性(O-16)：复制 transform 进剪贴板态→点目标片段 `copyAttrs`。替换片段(O-17)：选目标素材→`replaceSource`。
- [ ] **Step 4: 运行确认通过 + 构建** → `npm run test && npm run build` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 参数面板双向绑定+变换手势+比例/旋转/镜像/复制属性/替换"`

---

## Task 7: 集成验证

- [ ] **Step 1:** `go test ./... -short` + `npm run test` 全绿
- [ ] **Step 2:** 浏览器(电脑+手机)：播放/暂停/全屏/scrub/帧步进/时间码正确；预览双指缩放旋转/单指平移 ↔ 参数面板数值双向同步；切比例、↻90°、镜像翻转、复制属性、替换片段；刷新后变换保留
- [ ] **Step 3:** 写 `docs/test/slice4-verification-2026-06-02.md`（含修订历史）
- [ ] **Step 4: Commit** — `git commit -am "test: 切片4 预览与变换验证记录"`

---

## 完成标准

- 预览播放/帧步进/时间码(向下取整)正确；transform 双向绑定生效并入库；比例/旋转/镜像/复制属性/替换可用；刷新恢复。变换字段供 slice 5 导出读取。

## Self-Review

- 覆盖：D-02/D-04(T5)、D-03时间码(T2/T4/T5)、D-09全屏(T5)、O-11缩放旋转平移(T6)、O-12参数面板双向(T4/T6)、O-13比例(T3/T6)、O-14帧步进(T5)、O-15↻90°(T6)、O-16复制属性(T3/T6)、O-17替换(T3/T6)、O-25镜像翻转(T4/T6)。
- 类型一致：`ClipInput` 变换字段(T1) 与 `FitScale/Timecode`(T2)、前端 `Transform/cssTransform/timecode/fitScale`(T4) 对齐；`PreviewPlayer`(T5) 与 `ParamPanel`(T6) 共享 EditorPage 的 transform 单一数据源实现双向绑定。
