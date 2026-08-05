# 对抗性红队审查报告 v3.3

> 持续审查循环第 4 轮 · 红队视角（AI 计划正确性维度）
> 日期：2026-07-09
> 假设：用户生成计划后执行编辑操作再点击「应用计划」

## 0. 攻击面（AI 计划引用稳定性）

```text
生成 AI 计划 ─→ 用户编辑时间线 ─→ 应用计划
  clip_index: [0,1,2]      split/del…       clip_index 指向[0,?]？
                                               ↑ 漂移：操作错位
```

## 1. 已击穿控制（本轮修复）

### A1 · AI 计划下标漂移（F2，severity: MEDIUM-HIGH）

**前提**：用户生成 AI 计划（引用片段下标），期间或之后编辑时间线。

**步骤（同批次漂移）**：

1. 时间线 clips = `[c0(10s), c1(5s), c2(5s)]`
2. AI 计划：`[{action: split, clip_index: 0, at_sec: 5}, {action: speed, clip_index: 1, speed: 2.0}]`
3. 逐项应用：
   - item 0：split c0 → c0 拆为 c0(5s) + c3(5s)，`tcs` 变为 `[c0, c3, c1, c2]`
   - item 1：`tcs[1]` = **c3**（非 c1！）→ speed 2.0 写入 c3 ❌

**步骤（跨会话漂移）**：

1. 用户生成计划（clip_index: 1 对应某片段 A）
2. 用户在时间线删除或重排片段，A 当前下标已非 1
3. 用户点击「应用计划」→ 修改了错误片段 ❌

**修复后**：计划引用 `clip_id`（稳定），每次迭代在当前 `tcs` 上重新解析；`split` 后
后续 item 仍命中正确 `clip_id`；片段已删除则优雅跳过（`skipped`）。

**红队复核**：

- `TestApplyAIPlanNoIndexDrift`：split c0 → speed c1（clip_id 引用），c1.speed==2.0 ✅
- 反向强制 `clip_index` → c1.speed==1.0 ❌（证明测试可捕获）
- `TestApplyAIPlanClipDeletedSkipped`：不存在的 clip_id → 全部 skipped，无 panic ✅
- `TestResolvePlanClipPrefersClipID`：split 后 clip_id 仍命中 ✅

## 2. 下游影响评估

| 变更 | 兼容性 |
|------|--------|
| plan_json 新增 `clip_id` 字段 | 向后兼容（解析时作为可选字段，无此字段时回退到 `clip_index`） |
| LLM 系统提示词变更 | 仅影响新生成计划；旧计划 `clip_index` 仍可回退使用 |
| `PlanInput.Clips` 新增 | 对现有 LLM 调用透明（新增字段，不影响旧逻辑） |

## 3. 下一轮建议红队目标

1. **上传归属**（F5）：上传端点是否校验源归属当前项目 + 关键帧随源删除。
2. **relink codec 匹配**（F9）：导入/导出链路 codec 不匹配导致静默失败。
3. **快照内存放大**（F7）：长时间编辑是否因 snap 历史造成内存增长。

## 4. 结论

第 4 轮以 AI 计划正确性维度红队视角验证了 F2 的真实可利用性（同时存在 intra-apply
和 cross-session 两种漂移），并完成跨层（LLM→apply→前端）闭环修复 + 对抗测试。
F2 正式关闭。
