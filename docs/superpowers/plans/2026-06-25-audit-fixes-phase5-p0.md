# 切片22：P0 高危审核修复（Phase 1）

> 修复切片21全量审核发现的 6 项 P0 高危问题。

**修订历史:**
- V1 (2026-06-25): 初始计划。覆盖 F1 调速播放头同步、B3/B4/B5 Undo/Redo 事务化、B2 重命名导出文件、B1 复制项目内容、F2 frame_fps 推广。

---

## 任务清单

### T1: F1 — 调速播放头推进量补偿（前端 PreviewPlayer.tsx）
- **问题**：`intervalMs = Math.max(1000/(fps*speed), 16)` 被 16ms 钳位后，每 tick 仍推 `1/fps` 秒，导致 4x/2x 高帧源播放头落后于视频。
- **修复**：当 interval 被钳位时，每 tick 推进量改为 `intervalMs/1000*speed` 秒（等价于 `speed/fps` 帧的秒数），使 `推进量 × tick频率 ≈ speed`。
- **文件**：`web/src/PreviewPlayer.tsx:158-166`

### T2: B3+B4 — Undo/Redo 与 restoreProject 事务化（后端 store.go）
- **问题**：Undo/Redo 多步操作（读快照→存当前→插redo/undo→删原→restore）不在同一事务；restoreProject 的关键帧 DELETE/INSERT 错误被忽略且非事务。
- **修复**：Undo/Redo 全部操作放入 `db.BeginTx` 事务；restoreProject 接受 `tx` 参数或内部开事务；检查所有 error。
- **文件**：`internal/store/store.go:759-1015`

### T3: B5 — split/duplicate 关键帧操作事务化（后端 api.go）
- **问题**：split/duplicate 的关键帧转移/复制在 editWithHistory 事务外执行，错误被忽略。
- **修复**：关键帧转移/复制操作的 error 检查并返回；如果失败回滚已做的片段变更。
- **文件**：`internal/api/api.go:1102-1310`

### T4: B2 — 重命名导出文件同时重命名磁盘文件（后端 api.go）
- **问题**：renameExportHandler 只改 DB 的 file 字段，不重命名磁盘文件。
- **修复**：先 `os.Rename(oldPath, newPath)` 再更新 DB；校验 name 不含路径分隔符和 `..`。
- **文件**：`internal/api/api.go:243-269`

### T5: B1 — 复制项目包含全部关联数据（后端 api.go + store.go）
- **问题**：duplicateProjectHandler 只建空壳项目。
- **修复**：在事务中复制源项目的 clips（含 transform 全字段）和 markers。
- **文件**：`internal/api/api.go:219-232`、`internal/store/store.go`

### T6: F2 — frame_fps 推广至 EditorPage/PreviewPlayer/Timeline（前端）
- **问题**：三处仍用 `source.fps` 而非 `clip.frame_fps`；Timeline 局部 fpsOf 还漏 Math.round。
- **修复**：导出 `fpsOfClip`；EditorPage/PreviewPlayer/Timeline 统一改用 `fpsOfClip(clip, sources)`。
- **文件**：`web/src/timelineMath.ts`、`web/src/EditorPage.tsx`、`web/src/PreviewPlayer.tsx`、`web/src/Timeline.tsx`

## 验证
- `go test ./... -short` 全通过
- `cd web && npx vitest run` 全通过
- `cd web && npx tsc -b` 无错误
- Docker API 冒烟：undo/redo、split、duplicate、复制项目、重命名导出
