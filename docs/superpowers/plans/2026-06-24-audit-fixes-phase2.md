# 审核修复第二阶段：剩余中危问题

**Goal:** 修复审核报告中剩余的中危问题，涵盖并发竞态、输入校验、错误处理、类型安全和前端状态管理。

**Architecture:** 后端修复 7 项（竞态、超时、校验、错误检查），前端修复 4 项（状态准确性、类型安全、竞态防护）。

---

## Backend Tasks

### Task 20: AppendClip sort_order 事务化

**Files:** `internal/store/store.go:348-358`

- [ ] **Step 1: 修改 AppendClip — 用事务包裹 SELECT MAX + INSERT**

将 `AppendClip` 函数替换为：

```go
func (s *Store) AppendClip(projectID, sourceID int64, inFrame, outFrame int) (*Clip, error) {
 tx, err := s.db.Begin()
 if err != nil {
  return nil, err
 }
 defer tx.Rollback()
 var next int
 if err := tx.QueryRow("SELECT COALESCE(MAX(sort_order)+1,0) FROM clips WHERE project_id=?", projectID).Scan(&next); err != nil {
  return nil, err
 }
 r, err := tx.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v) VALUES(?,?,?,?,?,0,0,1,0,'contain',0,0)",
  projectID, sourceID, inFrame, outFrame, next)
 if err != nil {
  return nil, err
 }
 id, _ := r.LastInsertId()
 if err := tx.Commit(); err != nil {
  return nil, err
 }
 return &Clip{ID: id, ProjectID: projectID, SourceID: sourceID, InFrame: inFrame, OutFrame: outFrame, SortOrder: next, TX: 0, TY: 0, Scale: 1, Rotation: 0, FitMode: "contain", FlipH: false, FlipV: false}, nil
}
```

---

### Task 21: MaxGroupID 事务化

**Files:** `internal/store/store.go`

- [ ] **Step 1: 修改 MaxGroupID — 在事务中读取**

找到 `MaxGroupID` 函数，将其改为接受 tx 或在调用处用事务。更简单的方案：在 `groupNewHandler` 和 `groupDuplicateHandler` 中用 `editWithHistory` 的回调内计算 MaxGroupID，确保在同一个操作周期内。

实际上，由于 `editWithHistory` 已经读取 clips 并在内存中操作，更简单的修复是在回调内从 tcs 计算 MaxGroupID 而非单独查 DB：

在 `internal/api/api.go` 的 `groupNewHandler` 中，将：

```go
 newID := s.d.Store.MaxGroupID(pid) + 1
 clips, err := s.editWithHistory(pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
  return timeline.NewGroup(tcs, body.ClipID, newID)
 })
```

改为：

```go
 clips, err := s.editWithHistory(pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
  newID := s.d.Store.MaxGroupID(pid) + 1
  return timeline.NewGroup(tcs, body.ClipID, newID)
 })
```

对 `groupDuplicateHandler` 做同样修改。

---

### Task 22: 导出重试独立 context 超时

**Files:** `internal/api/api.go:568-574`

- [ ] **Step 1: 修改导出重试 — 每次重试获得独立超时**

将：

```go
  ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
  defer cancel()
  args := media.ExportArgsV2(ec, opts)
  err := media.RunWithRetry(3, func() error {
   s.pubProgress(pid, rec.ID, "export", "running")
   return media.Run(ctx, s.d.FFmpegBin, args)
  }, time.Sleep)
```

改为：

```go
  args := media.ExportArgsV2(ec, opts)
  err := media.RunWithRetry(3, func() error {
   s.pubProgress(pid, rec.ID, "export", "running")
   ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
   defer cancel()
   return media.Run(ctx, s.d.FFmpegBin, args)
  }, time.Sleep)
```

---

### Task 23: Cookie 安全配置

**Files:** `internal/api/api.go:151,159`

- [ ] **Step 1: 修改 Cookie — 添加 SameSite 属性**

将第 151 行：

```go
 c.SetCookie(cookieName, tok, 7*24*3600, "/", "", false, true)
```

改为：

```go
 c.SetSameSite(http.SameSiteLaxMode)
 c.SetCookie(cookieName, tok, 7*24*3600, "/", "", false, true)
```

将第 159 行 logout 中的：

```go
 c.SetCookie(cookieName, "", -1, "/", "", false, true)
```

改为：

```go
 c.SetSameSite(http.SameSiteLaxMode)
 c.SetCookie(cookieName, "", -1, "/", "", false, true)
```

---

### Task 24: pasteHandler InFrame 校验 + frameHandler 错误检查

**Files:** `internal/api/api.go:1145,802`

- [ ] **Step 1: pasteHandler — 添加 InFrame >= 0 校验**

在第 1145 行 `if outFrame <= body.InFrame {` 之前添加：

```go
 if body.InFrame < 0 {
  c.JSON(http.StatusBadRequest, gin.H{"error": "in_frame must be >= 0"})
  return
 }
```

- [ ] **Step 2: frameHandler — 检查 ffmpeg 返回值**

将第 799-803 行：

```go
 if _, err := os.Stat(fpath); os.IsNotExist(err) {
  ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
  defer cancel()
  media.Run(ctx, s.d.FFmpegBin, media.FrameArgs(src.ProxyPath, fpath, sec))
 }
 c.File(fpath)
```

改为：

```go
 if _, err := os.Stat(fpath); os.IsNotExist(err) {
  ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
  defer cancel()
  if err := media.Run(ctx, s.d.FFmpegBin, media.FrameArgs(src.ProxyPath, fpath, sec)); err != nil {
   c.JSON(http.StatusInternalServerError, gin.H{"error": "frame extraction failed"})
   return
  }
 }
 c.File(fpath)
```

---

### Task 25: replaceHandler 帧范围校验

**Files:** `internal/api/api.go:1480`

- [ ] **Step 1: replaceHandler — 替换源后校验并调整帧范围**

在第 1480 行 `clips[idx].SourceID = body.SourceID` 之后添加帧范围校验：

```go
 clips[idx].SourceID = body.SourceID
 // 校验新源时长，裁剪 in/out 到有效范围
 newSrcFps := effectiveFPS(src.Fps, s.d.FPS)
 maxFrame := timeline.SecondsToFrames(src.DurationSec, newSrcFps)
 if clips[idx].InFrame >= maxFrame {
  clips[idx].InFrame = 0
 }
 if clips[idx].OutFrame > maxFrame || clips[idx].OutFrame <= clips[idx].InFrame {
  clips[idx].OutFrame = maxFrame
 }
```

---

## Frontend Tasks

### Task 26: activeGroupId 离开分组后重置

**Files:** `web/src/EditorPage.tsx:159-161`

- [ ] **Step 1: 修改 activeGroupId effect — 当 currentGroupId 为 0 时重置**

将：

```tsx
  useEffect(() => {
    if (currentGroupId !== 0) setActiveGroupId(currentGroupId);
  }, [currentGroupId]);
```

改为：

```tsx
  useEffect(() => {
    if (currentGroupId !== 0) {
      setActiveGroupId(currentGroupId);
    } else {
      setActiveGroupId(0);
    }
  }, [currentGroupId]);
```

---

### Task 27: Clip 类型扩展 transform 字段

**Files:** `web/src/api.ts:3`

- [ ] **Step 1: 扩展 Clip 类型 — 添加 transform 字段**

将第 3 行：

```tsx
export type Clip = { id: number; source_id: number; sort_order: number; in_frame: number; out_frame: number; group_id?: number };
```

改为：

```tsx
export type Clip = { id: number; source_id: number; sort_order: number; in_frame: number; out_frame: number; group_id?: number; tx?: number; ty?: number; scale?: number; rotation?: number; fit_mode?: string; flip_h?: boolean; flip_v?: boolean };
```

---

### Task 28: SourceBrowser showInfo 竞态修复

**Files:** `web/src/SourceBrowser.tsx:25-32`

- [ ] **Step 1: 修改 showInfo — 使用请求 ID 防竞态**

将：

```tsx
  async function showInfo(path: string) {
    setInfoPath(path);
    setInfoLoading(true);
    try {
      setInfo(await probeFile(path));
    } catch { setInfo(null); }
    setInfoLoading(false);
  }
```

改为：

```tsx
  const infoReqId = useRef(0);
  async function showInfo(path: string) {
    const reqId = ++infoReqId.current;
    setInfoPath(path);
    setInfoLoading(true);
    try {
      const data = await probeFile(path);
      if (reqId !== infoReqId.current) return; // 被后续请求取代，丢弃
      setInfo(data);
    } catch {
      if (reqId !== infoReqId.current) return;
      setInfo(null);
    }
    if (reqId === infoReqId.current) setInfoLoading(false);
  }
```

并在 import 中添加 `useRef`：

```tsx
import { useEffect, useRef, useState } from "react";
```

---

### Task 29: canUndo/canRedo 后端返回准确状态

**Files:** `internal/api/api.go` (undoHandler/redoHandler), `web/src/api.ts`, `web/src/EditorPage.tsx`

- [ ] **Step 1: 后端 undo/redo 返回 can_undo/can_redo**

在 `internal/store/store.go` 中添加辅助函数：

```go
func (s *Store) CanUndoRedo(projectID int64) (canUndo, canRedo bool) {
 s.db.QueryRow("SELECT COUNT(*) FROM snaps WHERE project_id=? AND stack='undo'", projectID).Scan(&canUndo)
 s.db.QueryRow("SELECT COUNT(*) FROM snaps WHERE project_id=? AND stack='redo'", projectID).Scan(&canRedo)
 return
}
```

在 `internal/api/api.go` 的 `undoHandler` 中，将：

```go
 cs, _ := s.d.Store.ListClips(pid)
 c.JSON(200, gin.H{"clips": cs})
```

改为：

```go
 cs, _ := s.d.Store.ListClips(pid)
 canUndo, canRedo := s.d.Store.CanUndoRedo(pid)
 c.JSON(200, gin.H{"clips": cs, "can_undo": canUndo, "can_redo": canRedo})
```

对 `redoHandler` 做同样修改。

- [ ] **Step 2: 前端 api.ts — undo/redo 返回 can_undo/can_redo**

修改 `undo` 和 `redo` 函数返回类型，使其包含 `can_undo` 和 `can_redo`。

- [ ] **Step 3: 前端 EditorPage — 使用后端返回的 can_undo/can_redo**

修改 `handleUndo` 和 `handleRedo` 使用返回值更新状态。

---

## 闭环状态（V1 2026-07-01）

✅ 本文档所有审核发现项已修复。修复记录见 AGENTS.md 修订历史 V4（第二阶段）及后续打磨版本。

| 编号 | 严重度 | 问题 | 修复版本 | 状态 |
|------|--------|------|----------|------|
| Task 20 | 中危 | AppendClip sort_order 竞态（非事务化） | V4 | ✅已修复 |
| Task 21 | 中危 | MaxGroupID 竞态（与 editWithHistory 非同事务） | V4 | ✅已修复 |
| Task 22 | 中危 | 导出重试共享 context 超时（一次失败后续重试无超时） | V4 | ✅已修复 |
| Task 23 | 中危 | Cookie 未设置 SameSite | V4（V25 沙箱注释说明 Tailscale 内网可接受） | ✅已修复 |
| Task 24 | 中危 | pasteHandler InFrame 无校验 + frameHandler 错误忽略 | V4（V24 P2-6 frameHandler sec 参数 ParseFloat 错误检查） | ✅已修复 |
| Task 25 | 中危 | replaceHandler 替换源后无帧范围校验 | V4（V25 打磨2 改用 clipEffectiveFPS 与导出基准一致） | ✅已修复 |
| Task 26 | 中危 | activeGroupId 离开分组后未重置 | V4 | ✅已修复 |
| Task 27 | 中危 | Clip 类型缺 transform 字段（前端类型不完整） | V4（V6 TClip/ClipInput/转换函数全链路补 frame_fps；V8 扩展 speed/volume/muted；V9 扩展色彩/淡入淡出字段；V10 扩展 reverse） | ✅已修复 |
| Task 28 | 中危 | SourceBrowser showInfo 竞态（旧请求覆盖新） | V4（V25 M-2 改用 browseReqId 前缀匹配防路径穿越） | ✅已修复 |
| Task 29 | 中危 | undo/redo 前端 can_undo/can_redo 状态不准确 | V4 | ✅已修复 |

验证：Go 11 包（V4）→ Go 13 包（V25）测试通过；前端 154（V4）→ 364（V26）测试通过；tsc + build 全绿。
