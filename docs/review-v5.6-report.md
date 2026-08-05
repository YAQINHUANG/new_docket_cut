# v5.6 持续审查第26轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v5.5 收敛基线之上）  
**审查方法**: 并行子代理（后端安全 + 前端正确性）+ 人工交叉复核 + 运行时验证（debug session 804b7d）  
**审查重点**: appendClip 撤销失效；AI 计划状态非原子；会话恢复误杀；无登出入口

## 假设与运行时结论

| ID | 假设 | 结论 | 证据 |
|----|------|------|------|
| H1 | appendClip 先 Append 再 PushHistory，undo 快照含新片段 → 撤销无效 | **CONFIRMED** | 修复后 `TestAppendClipUndoRemovesClip` + 日志 `before:1,after:0` |
| H2 | 会话探测把网络错误当未登录；无登出 | **CONFIRMED** | AuthError 区分 401；网络错误显示重试；ProjectsPage「退出」 |
| H3 | applyAIPlan clips 与 status 非原子 → 可重复 apply | **CONFIRMED** | `PushHistoryReplaceAndSetAIPlanTx`；非 pending 返回 200 幂等 |

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 后端正确性 | 0 | 2 | 2 | 4 | 2 |
| 前端会话 / 竞态 | 0 | 4 | 2 | 6 | 4 |
| **合计** | **0** | **6** | **4** | **10** | **6** |

## R1 修复项

### P1-BE-1 ✅ appendClip 可撤销

- ListClips → 内存追加 ClipInput(ID=0) → `PushHistoryAndReplaceTx`

### P1-BE-2 ✅ AI 计划原子应用

- 新增 `PushHistoryReplaceAndSetAIPlanTx`；非 pending 返回 200 幂等

### P1-FE-1 ✅ `AuthError`（HTTP 401）

### P1-FE-2 ✅ App 网络错误显示重试，不误判未登录

### P1-FE-3 ✅ EditorPage.refresh 卸载守卫（复用 aiMountedRef）

### P1-FE-4 ✅ handleForceAcquire 离线守卫 + ProjectsPage 退出登录

### P1-SW-1 ✅ CACHE_NAME → `v5.6-pwa-20260711`

## 接受现状（P2）

- deleteProject ListSources 失败仍删库 / CountSourcesByPath N×5 / pathInDataDir 空 DataDir / ExportedList 写操作 mounted / keyframe effect 卸载

## 验证结果

| 验证项 | 结果 |
|--------|------|
| TestAppendClipUndoRemovesClip | ✅ before=1 after=0 |
| TestApplyAIPlanAlreadyAppliedReturns200 | ✅ |
| App / ProjectsPage / pwa vitest | ✅ |
| `go test ./... -short` | ✅ |

## 收敛判定

R1 闭合；0 P0；6 P1 已修；待用户验证 H1 日志后可移除埋点。
