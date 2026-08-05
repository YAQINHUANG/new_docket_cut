# v5.20 文档/UI 一致性审核报告

- **版本**：v5.20
- **维度**：文档/UI 一致性
- **审核日期**：2026-07-20

## 审核范围

| # | 文件 | 用途 |
|---|------|------|
| 1 | `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` | 需求文档 L-06 |
| 2 | `docs/superpowers/specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` | v5.20 spec |
| 3 | `docs/superpowers/plans/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` | v5.20 plan |
| 4 | `CHANGELOG.md` 前 80 行 | v5.20 段 |
| 5 | `AGENTS.md` V111 / `CLAUDE.md` V111 | 修订记录 |
| 6 | `docs/superpowers/plans/README.md` V52 | 路线图 |
| 7 | `internal/api/api.go` 5863-5974 | 实际代码 |
| 8 | `internal/store/store.go` 2017-2110 | 实际代码 |
| 9 | `web/src/EditorPage.tsx` 1128-1185 | 实际代码 |

## 发现汇总表

| ID | 严重度 | 位置 | 问题描述 | 修复建议 |
|----|--------|------|----------|----------|
| DRIFT-1 | **P0** | `CHANGELOG.md:23` / `AGENTS.md:91` / `README.md:8` 声称；实际 `internal/api/api.go:5924-5951` | CHANGELOG/AGENTS V111/路线图 V52 均声称「goroutine 内 `recover()` panic 兜底 + `logInternalError` 日志」。实际 `runAIPlanGeneration` 仅有 `defer cancel()`，**无 `defer recover()`**。全文件 grep `recover()` 仅 4 处，无一在 AI plan goroutine。**CHANGELOG 宣称的安全网不存在**。 | 优先补代码（添加 defer recover），代码补完后文档自然成真 |
| DRIFT-2 | **P1** | `CHANGELOG.md:26` / `AGENTS.md:91` / `CLAUDE.md:108` / `README.md:8` 声称 5min；实际 `web/src/EditorPage.tsx:1143` | 4 份文档均声称「5min 整体超时」，实际代码为 `const deadline = Date.now() + 120000; // 2min 整体超时`。spec §Code Style 示例（行 163）与 plan §8（行 207）均为 2min。 | 统一为 2min：修订 CHANGELOG/AGENTS/CLAUDE/README 将「5min」改为「2min（LLM 65s + 容错）」 |
| DRIFT-3 | **P1** | `CHANGELOG.md:19` / `README.md:8` 声称；实际 `internal/store/store.go:2110` | CHANGELOG 声称 `RecoverStaleGeneratingPlans`「升级为 `failed`（error_code=interrupted）」。实际 SQL 为 `UPDATE ai_plans SET status='failed', last_error='程序异常中断，请重试' WHERE status='generating'`——**只写 last_error，未写 error_code**。`ai_plans` 表无 `error_code` 列，`error_code='interrupted'` 是 **exports 表** `RecoverStaleStatus` 的行为。CHANGELOG 把两张表的恢复逻辑混淆。 | 修订 CHANGELOG/README 删除「error_code=interrupted」，改为「last_error='程序异常中断，请重试'」 |
| DRIFT-4 | **P1** | `specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md:10` vs `:163` | spec 内部自相矛盾：§假设 4（行 10）写「5min」，§Code Style 前端示例（行 163）写 `}, 120000); // 整体超时 2min`。plan §8（行 207）确认为 2min 但未说明与 spec 假设 4 的偏离理由。 | 修订 spec §假设 4 将「5min」改为「2min」 |
| DRIFT-5 | **P1** | `CHANGELOG.md:35` / `spec:69,185-186` 声称；实际 `internal/api/ai_plan_recovery_test.go` 不存在 | CHANGELOG 声称「API 层 4 个（异步）+ 2 个（启动恢复）」。spec §Project Structure（行 69）与 §Testing Strategy（行 185-186）列出 `ai_plan_recovery_test.go`（含 `TestRecoverStaleGeneratingPlansOnStartup` / `TestRecoverStaleGeneratingPlansWithLastError`）。实际该文件**不存在**，全 api 目录 grep 这两个测试名零命中。启动恢复仅在 store 层测试。 | 二选一：(a) 补建 `ai_plan_recovery_test.go` + 2 个 API 层启动恢复测试；(b) 修订 CHANGELOG/spec 将「2 个（启动恢复）」改为「store 层已覆盖，API 层 0 个」。优先 (a) |
| DRIFT-6 | P2 | `spec:181-186` 列 6 测试名；实际 `internal/api/ai_plan_async_test.go` | spec §Testing Strategy 列出 6 个 Go 测试名，实际仅 2 个存在：`TestGenerateAIPlanReturns202Immediately`、`TestGetAIPlanStatusHandler`。缺失 4 个：`TestGenerateAIPlanAsyncUpdatesStatus`、`TestGenerateAIPlanAsyncFailure`、`TestRecoverStaleGeneratingPlansOnStartup`、`TestRecoverStaleGeneratingPlansWithLastError`。 | 补齐缺失测试或修订 spec 测试清单对齐实际 |
| DRIFT-7 | P2 | `spec:120` 示例；实际 `internal/api/api.go:5925` | spec §Code Style Go 示例写 `ctx, cancel := context.WithTimeout(s.d.ShutdownCtx, 90*time.Second)`，实际代码为 `ctx, cancel := s.jobContext(90 * time.Second)`。 | 修订 spec 示例改为 `s.jobContext(90 * time.Second)` |
| DRIFT-8 | P2 | `CHANGELOG.md:23` / `AGENTS.md:91` 声称；实际 `internal/api/api.go:5936,5944,5949` | CHANGELOG/AGENTS 声称「goroutine 内 `logInternalError` 日志」。实际 runAIPlanGeneration 内 3 处日志均为 `log.Printf`，无 `logInternalError` 调用。 | 修订 CHANGELOG/AGENTS 将「goroutine 内 `logInternalError` 日志」改为「goroutine 内 `log.Printf` 日志，handler 内 `logInternalError`」 |
| DRIFT-9 | P2 | `spec:30,226` 成功标准；实际 `internal/api/ai_plan_async_test.go:27` | spec §Objective 与 §Success Criteria 要求「POST 在 < 200ms 内返回 202」。实际测试 `TestGenerateAIPlanReturns202Immediately` 断言为「< 1s 内返回 202」，无任何测试验证 200ms 阈值。 | 新增性能基准测试，或修订成功标准为「< 1s」 |
| DRIFT-10 | P2 | `AGENTS.md:91` vs `CLAUDE.md:108` | 同一 V111 条目描述不一致：AGENTS 写「后台 goroutine 调 LLM（含 `recover()` panic 兜底 + `logInternalError`）」，CLAUDE 写「后台 goroutine 调 LLM」**未提 recover() 也未提 logInternalError**。 | 统一 AGENTS 与 CLAUDE 的 V111 描述 |
| DRIFT-11 | P2 | `requirements.md:272`（L-06，V11） | 需求文档 L-06 描述为「AI 操作前策略计划 \| 导入后生成 JSON 计划，时间线彩色标记，用户确认后才应用」，**未提及异步任务化 / generating 中间态 / 轮询 / 超时重试**。 | 在需求文档 L-06 行补注：「v5.20 起改为异步任务化：POST 立即返回 202+generating，前端轮询至 pending/failed，失败可重试」 |
| DRIFT-12 | P2 | `docs/ui/` / `docs/prototype/` 目录均不存在 | 项目无 UI 原型/设计文档目录。三句文案（「生成中...」「AI 计划生成失败，可重试」「AI 计划生成超时，可重试」）仅存在于代码。 | 在 CHANGELOG 或 spec §Code Style 明确记录三句文案为「中文用户文案」最终态 |
| DRIFT-13 | P2 | `spec:159` 示例；实际 `web/src/EditorPage.tsx:1158` | spec §Code Style 前端示例写 `setLastError("AI 计划生成失败，可重试")`（无错误详情插值）。实际代码为 `setLastError(\`AI 计划生成失败：${plan.last_error \|\| "未知错误"}，可重试\`)`——**包含 last_error 插值**。 | 修订 spec 示例对齐实际 |
| DRIFT-14 | P2 | `plan:70` 行号；实际 `internal/api/api.go:5863` | plan §3 Task 3 称 `generateAIPlanHandler`（行 5861-5933）。实际函数定义在行 5863，函数体结束于行 5918；行 5933 落在 runAIPlanGeneration 内部。 | 修订 plan Task 3 行号为「5863-5918（handler）+ 5924-5951（goroutine）」 |
| DRIFT-15 | P2 | `plan:207` §8 Open Questions 处置 | plan §8 第 1 项写「轮询间隔 2s / 超时 2min ✅」，但未注明此值与 spec §假设 4 的「5min」不一致。 | 在 plan §8 第 1 项补注偏离理由 |

## 分维度详述

### A. CHANGELOG 与实际代码偏差（最严重「跑偏」）

**DRIFT-1（P0）— recover() 兜底完全不存在**：本轮最严重的发现。CHANGELOG 第 23 行、AGENTS V111、路线图 V52 三处均明确声称「goroutine 内 `recover()` panic 兜底」。但实际代码 `runAIPlanGeneration` 仅有 `defer cancel()`，无任何 recover。全文件 grep `recover()` 仅 4 处（processImport/export/SSE/updateWeightsForAction），无一在 AI plan 路径。**CHANGELOG 宣称的安全网是虚构的**。

**DRIFT-2（P1）— 5min vs 2min 超时**：4 份文档一致写「5min 整体超时」，但 EditorPage.tsx:1143 实际为 2min。

**DRIFT-3（P1）— error_code=interrupted 张冠李戴**：CHANGELOG 把 exports 表 RecoverStaleStatus 的 `error_code='interrupted'` 行为误栽到 ai_plans 表 RecoverStaleGeneratingPlans 上。ai_plans 表无 error_code 列。

**DRIFT-5（P1）— 启动恢复 API 测试与文件不存在**：CHANGELOG 声称「API 层 4 个 + 2 个（启动恢复）」，spec 列出 `ai_plan_recovery_test.go` 文件名 + 2 个测试名，但实际文件不存在，测试名零命中。

### B. Spec 与实际实现偏差

- DRIFT-4：spec 自相矛盾（假设 4 写 5min，Code Style 示例写 2min）
- DRIFT-6：spec 测试清单 6 个仅 2 个存在
- DRIFT-7：spec 示例 context.WithTimeout vs 实际 s.jobContext
- DRIFT-9：成功标准「< 200ms」无测试验证

### C. AGENTS / CLAUDE V111 一致性

- DRIFT-10：AGENTS 与 CLAUDE 描述不对称

### D. 需求文档 L-06

- DRIFT-11：需求文档未同步异步化（文档债）

### E. UI 文案

- DRIFT-12：无 UI 原型目录
- DRIFT-13：失败文案 spec 与代码不一致

### F. Open Questions 处置

- DRIFT-15：plan §8 未说明偏离 spec 假设 4 的理由

## 末尾汇总

| 严重度 | 数量 | ID |
|--------|------|----|
| **P0** | **1** | DRIFT-1（recover() 兜底虚构，影响进程稳定性） |
| **P1** | **4** | DRIFT-2（5min/2min 超时）、DRIFT-3（error_code 张冠李戴）、DRIFT-4（spec 自相矛盾）、DRIFT-5（恢复测试文件不存在） |
| **P2** | **10** | DRIFT-6 至 DRIFT-15 |
| 合计 | **15** | |

## 修复优先级建议

1. **立即修（P0）**：DRIFT-1——给 runAIPlanGeneration 补 defer recover()，代码补完后文档自然成真
2. **本轮修（P1）**：DRIFT-2/3/5 改文档对齐代码；DRIFT-4 改 spec 假设 4
3. **择机修（P2）**：DRIFT-6 补缺失测试或改 spec 清单；DRIFT-7/13/14 改 spec/plan 示例；DRIFT-8/10 统一日志函数描述；DRIFT-9 补性能测试或放宽标准；DRIFT-11/12 补需求脚注；DRIFT-15 补 plan 偏离理由

## 结论

v5.20 异步任务化核心功能代码已实现且 main.go 调用到位，但**对外文档（CHANGELOG/AGENTS/CLAUDE/README）系统性夸大了安全网**——recover() 兜底虚构、5min 超时失实、error_code 字段张冠李戴、2 个 API 恢复测试不存在。最严重跑偏为 DRIFT-1，建议优先补代码而非改文档。
