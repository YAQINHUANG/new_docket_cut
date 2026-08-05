# v3.5 第 1 轮深度审核报告

> 对 v3.4（commit 13a29c8）修复的多维度交叉对抗审查。
> 4 个独立子代理并行审查：后端安全/正确性、前端正确性/UX、跨层攻击面、测试覆盖/回归。

## 审查维度与执行

| 维度 | 子代理 | P0 | P1 | P2 |
|------|--------|-----|-----|-----|
| 后端安全/正确性 | Agent-1 | 0 | 1 | 8 |
| 前端正确性/UX | Agent-2 | 0 | 2 | 7 |
| 跨层攻击面 | Agent-3 | 0 | 2 | 10 |
| 测试覆盖/回归 | Agent-4 | 1 | 3 | 6 |
| **合计（去重）** | | **1** | **6** | **~25** |

## P0 发现（1 项）

### P0-1: D7-D13 后端修复零回归测试（测试覆盖 Agent-4）

v3.4 对后端 7 项修复（D7 关键帧 time_sec 上限、D8 AI fade 范围、D9 零/负时长片段、D10 关键帧值范围、D11 操作日志内存放大、D12 旧快照 keyframes nil 守卫、D13 IDOR 上传清理）均未补充回归测试。任一回归无法被现有测试捕获。

**影响**：后端核心安全/正确性修复无测试护栏，后续重构可能静默回退。

## P1 发现（6 项，已去重）

### P1-1: D12 Keyframes `omitempty` 导致 nil 守卫失效（后端 Agent-1 E1）

`SnapshotData.Keyframes` 字段仍带 `json:"keyframes,omitempty"`（store.go:1367）。当项目无关键帧时，`snapshotProject` 返回空切片，序列化时 `omitempty` 省略该字段，反序列化后 `data.Keyframes == nil`。`restoreProjectTx` 的 `if data.Keyframes != nil` 守卫（store.go:1410）跳过 DELETE+INSERT，导致 **undo 无法清空关键帧**。

**对比**：`Markers` 字段已在 P1-1 修复中移除 `omitempty`（store.go:1371），Keyframes 遗漏。

**修复**：移除 `omitempty` + `snapshotProject` 增加 `if kfs == nil { kfs = []Keyframe{} }`。

### P1-2: batchDeleteClips 缺 WithLock → TOCTOU 丢失更新（跨层 Agent-3 E1）

`batchDeleteClips`（api.go:3312）直接 `ListClips` → 内存过滤 → `PushHistoryAndReplaceTx`，未包裹 `WithLock`。v3.2 F4-conc 已将 `editWithHistory` 内部加锁，但 `batchDeleteClips` 不走 `editWithHistory`，同项目并发编辑会丢失更新。

**修复**：用 `Store.WithLock` 包裹 `ListClips → PushHistoryAndReplaceTx` 临界区。

### P1-3: transformHandler 缺 WithLock → TOCTOU 丢失更新（跨层 Agent-3 E2）

`transformHandler`（api.go:2885）同样直接 `ListClips` → 修改字段 → `PushHistoryAndReplaceTx`，未加锁。

**修复**：同 P1-2，用 `WithLock` 包裹临界区。

### P1-4: D3 前端 fade 钳制 [0,10] vs 后端 [0,60] 不一致（前端 Agent-2 E2）

`ParamPanel` 淡入/淡出 `onChange` 钳制到 `[0, 10]`（ParamPanel.tsx:484,503），但 `transformHandler` 后端校验 `[0, 60]`（api.go:2937,2941），AI 计划 `applyTransformField` 也允许 `[0, 60]`。当 AI 设置 fade=30s 后用户触碰输入框，`onChange` 会静默截断到 10s。

**修复**：前端钳制对齐到 `[0, 60]`。

### P1-5: D2 收窄白名单后 scale/rotation 孤儿关键帧无清理（前端 Agent-2 E3 / 测试 Agent-4 E4）

v3.4 D2 将 `keyframePropertyWhitelist` 从 7 属性收窄到 3 属性（brightness/contrast/saturation），但已有 `property="scale"/"rotation"/"tx"/"ty"` 的关键帧仍存留在 DB 中：

- `ListKeyframes` / `ListKeyframesByProject` 仍返回它们
- 前端 `ParamPanel` 移除了 scale/rotation 的 `kfButton`，无 UI 删除入口
- 导出 `interpolateKeyframes` 可能仍应用这些孤儿关键帧

**修复**：`listKeyframesHandler` 过滤非白名单属性 + 启动迁移 DELETE 孤儿关键帧。

### P1-6: D4 测试为 virtual pass（测试 Agent-4 E2）

D4 测试（EditorPage.test.tsx:2608）使用单片段（start=0, dur=5s），`clampScrollSec` 上限 = 5-3.25 = 1.75，`timeInClip = 1.75 - 0 = 1.75 < 5`，D4 钳制 `Math.min(5, max(0, 1.75))` = 1.75 不改变值。**移除 D4 修复后测试仍通过**。

**修复**：改用 `mockClipDurSec` 返回小值（1s）使 `timeInClip(2.75) > clipDur(1)`，触发真实钳制。

### P1-7: D6 clampScrollSec 极端 case 未覆盖（测试 Agent-4 E3）

当 `timelineEndSec < centerOffsetSec`（时间线短于半屏宽度），`upper = timelineEndSec - centerOffsetSec < 0`，`Math.min(负数, ...)` 将 scrollSec 锁到负值，用户无法滚动。

**修复**：`upper` 条件改为 `timelineEndSec > centerOffsetSec ? timelineEndSec - centerOffsetSec : MAX_SAFE_INTEGER` + 补测试。

## P2 发现（精选，~25 项，本轮记录不修复）

- D13 失败路径 IDOR：`processImport` 删除 uploads 失败时仅 log，不回滚 import
- QuickHash `Read` 错误已检查但 `Seek` 偏移未校验
- D15 双指→单指切换时 30s 定时器重启逻辑边界
- D4 `handleAddKeyframe` 死代码分支（timeInClip 计算后未使用中间变量）
- 导出 `interpolateKeyframes` 未过滤非白名单属性（与 P1-5 关联）
- `keyframeValueRange` 缺 temperature/tint（白名单外但导出仍用）
- 前端 `EditorPage` 切项目时 `aiPlan` state 未清空
- `restoreProjectTx` markers nil 守卫与 keyframes 不对称（keyframes 已修）
- 等等

## 修复计划

| 优先级 | 编号 | 修复内容 | 涉及文件 |
|--------|------|----------|----------|
| P0 | P0-1 | 补 D7-D13 回归测试 7 项 | api_test.go |
| P1 | P1-1 | 移除 Keyframes omitempty + nil→空切片 | store.go |
| P1 | P1-2 | batchDeleteClips 包 WithLock | api.go |
| P1 | P1-3 | transformHandler 包 WithLock | api.go |
| P1 | P1-4 | 前端 fade 钳制 [0,60] | ParamPanel.tsx |
| P1 | P1-5 | listKeyframes 过滤 + 迁移 | api.go, store.go |
| P1 | P1-6 | D4 测试改非 virtual pass | EditorPage.test.tsx |
| P1 | P1-7 | D6 极端 case 修复 + 测试 | EditorPage.tsx, EditorPage.test.tsx |
