# 实施计划：时间线改为时间(秒)轴

修订历史:

- V1 (2026-06-04): 初始版本。把时间线坐标系从「帧」改为「秒」，解决混合 fps 下片段宽度不按时长、编辑按真实帧的问题；导出已正确不变。

## 背景

片段 in/out_frame 按各源真实 fps 存储。时间线原按「帧数」排布 → 混合 fps 时宽度 ∝ 帧数而非时长，视觉失真。改为按「秒」排布：每段跨度 = `(out_frame−in_frame)/源fps` 秒。导出仍按秒裁剪→目标 fps（已正确）。

## 设计决定

- 时间线 x 轴单位：秒。`pxPerSecond` / `scrollSec` / `centerSec` 取代 `pxPerFrame` / `scrollFrame` / `centerFrame`。
- 刻度尺显示时间（HH:MM:SS / MM:SS），与 fps 无关。
- 播放头读数显示「当前片段的真实源帧」，贴合按真实帧编辑。
- split/trim 在「秒 ↔ 当前片段源帧」间换算。

## 任务（每个走 TDD：先 RED 后 GREEN）

1. **timelineMath 秒基准纯函数**：`clipDurSec`/`clipStartsSec`/`totalSec`/`clipAtSec`/`secToX`/`xToSec`/`dragScrollSec`/`zoomAnchorScrollSec`/`rulerLabelSec`/`rulerStepSec`/`snapSec`/`scrollSecForOffset`（需传 `sources` 取每段源 fps）。`pinchZoom`/`thumbSlots`/`stripTileIndex` 复用。
2. **Timeline.tsx**：按 `pxPerSecond`+`scrollSec` 渲染，传 sources 算各段宽度；刻度尺走 `rulerLabelSec`/`rulerStepSec`。
3. **EditorPage.tsx**：`scrollFrame→scrollSec`、`pxPerFrame→pxPerSecond`、`centerFrame→centerSec`；`currentClip=clipAtSec`；move/seek/split 偏移换算；播放头读数显示当前片段真实帧。
4. **PreviewPlayer.tsx**：由 `centerSec × 当前源fps` 推导 `currentFrame`，seek 映射回秒。
5. **测试修复**：更新 `timelineMath.test`/`Timeline.test`/`EditorPage*`/`PreviewPlayer` 等受影响用例为秒语义。
6. **清理 + 终审**：移除不再使用的帧基准函数；全量验证 vitest / tsc / build / go test。

## 验证

每步保持绿灯；最终前端全量 + tsc + build + Go 全绿。分支 `feature/timeline-time-based`，完成后合并 main。
