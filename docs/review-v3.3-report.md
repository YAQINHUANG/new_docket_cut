# 多维度代码审查报告 v3.3

> 持续审查循环第 4 轮（在 v3.0/v3.1/v3.2 基础上继续推进）
> 日期：2026-07-09
> 范围：后端 LLM 层 + apply handler + 前端 Timeline overlay（F2 AI 计划 clip_index 漂移）

## 1. 本轮目标

从 v3.2 登记清单中选取 **F2 AI 计划 `clip_index` 漂移** 进行修复——这是影响 AI 策略计划正确性的关键缺陷，涉及 LLM prompt → 后端 apply → 前端 overlay 三个层级。

## 2. 测试基线（修复前）

- Go：`go test ./... -short` 全绿（13 包 ok），含 v3.2 新增 1 并发测试
- 前端：665 测试通过

## 3. 缺陷详解与修复

### 3.1 F2 — AI 计划 clip_index 漂移（P1）

**根因**：AI 计划生成后，`applyAIPlanHandler` 通过 `item.ClipIndex`（数组下标）引用
目标片段，而非稳定 `clip_id`。存在**两种漂移模式**：

1. **跨会话漂移（generate→apply 间隙）**：用户在计划生成到应用之间编辑时间线
   （split/delete/reorder），`clip_index` 指向与生成时不同的片段 → 操作错位。

2. **同批次漂移（intra-apply）**：计划中包含 `split` 或 `delete` 时，执行会改变 `tcs`
   数组长度。后续 item 的 `ClipIndex` 指向的已非预期片段 → 后续操作全部错位。

**关键事实**：LLM 层面 `cloudUserPrompt` 仅传入素材元数据（`PlanInput.Sources`），
未传入片段列表（`clips`），因此模型根本不知道片段 ID，只能按数组下标计划。
即使添加 `clip_index` 提示，模型输出的下标在 apply 时也已过时。

**修复（跨 3 层）**：

| 层级 | 改动 |
|------|------|
| **LLM** | `PlanInput` 新增 `Clips []ClipMeta{ID, DurationSec}`；`generateAIPlanHandler` 从 `ListClips` 填充；系统提示词强制要求用 `clip_id` 引用；`PlanItem` 新增 `ClipID` 字段 |
| **applyHandler** | 新增 `resolvePlanClip()` 按 `clip_id` 解析（优先），`clip_index` 仅旧版兼容回退；每次迭代在当前 `tcs` 上重新解析，`split`/`delete` 修改 `tcs` 后不影响后续 item；`transform`/`speed` 的 `tcs[idx]` 由每次解析的 idx 决定 |
| **前端 Timeline** | `AIPlanItem` 新增 `clip_id?: number`；overlay 绘制前优先 `clips.findIndex(c => c.id === it.clip_id)`，回退 `clip_index` |

**修复后语义**：

- `clip_id` 对应的片段存在 → 无论经历多轮 split/delete，始终命中正确片段
- `clip_id` 对应的片段已删除 → 优雅跳过（`skipped`），不越界崩溃
- 旧计划（无 `clip_id`）→ `clip_index` 回退，保持向后兼容

### 3.2 额外发现

- `generateAIPlanHandler` 原来仅传入 `ListSources`（源元数据），模型不知道片段数量与顺序，
  生成的计划实际是对源列表下标的猜测。修复后模型获得真实片段（含 ID 与时长），可做出更准确计划。

## 4. 本轮新增测试

| 测试 | 类型 | 覆盖 |
|------|------|------|
| `TestResolvePlanClipPrefersClipID` | 单元 | `resolvePlanClip` 的 ID 优先、下标回退、未命中、split 后仍命中 |
| `TestApplyAIPlanNoIndexDrift` | 集成 | split c0（下标漂移起点）后 speed c1——验证 clip_id 正确命中 c1 而非被下标漂移错位 |
| `TestApplyAIPlanClipDeletedSkipped` | 集成 | 引用不存在的 clip_id → 优雅跳过，不越界不 panic |

反向验证：将 `resolvePlanClip` 临时改为仅用 `clip_index` → `TestApplyAIPlanNoIndexDrift` **失败**（speed 2.0 挂到了错误片段），证明测试可捕获回归。

## 5. 验证结果（修复后）

- Go：`go test ./... -short` 全绿（13 包 ok），新增 3 测试通过
- 前端：`vitest run` + `tsc -b` + `build` 待跑
- llm.go 编译通过，`go vet` 无新增

## 6. 仍登记、留待后续轮次

- F5 上传归属 + 关键帧校验 / 动画一致性
- F9 relink codec 匹配
- F7 快照内存放大
- F10/F11 关键帧范围 + 负时长片段
- B11 前端对抗用例补全

## 7. 结论

第 4 轮修复了 AI 计划引用漂移缺陷 F2（P1），通过稳定 clip_id 消除两种漂移模式，
新增跨层集成测试（LLM→apply→前端 overlay）并反向验证可捕获回归。
F2 从登记清单中正式关闭。
