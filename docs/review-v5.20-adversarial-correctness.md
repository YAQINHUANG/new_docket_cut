# v5.20 对抗性正确性审核报告

- **版本**：v5.20
- **维度**：正确性
- **审核日期**：2026-07-20
- **依据**：`docs/superpowers/audit-checklist.md` §2.2 正确性 7 项 checklist

## 审核范围

- `internal/store/store.go` — CreateAIPlanWithStatus / UpdateAIPlanResult / RecoverStaleGeneratingPlans / AIPlan struct LastError 字段
- `internal/api/api.go` — generateAIPlanHandler 异步化 / runAIPlanGeneration / getAIPlanStatusHandler / 路由
- `cmd/server/main.go` — 启动期 RecoverStaleGeneratingPlans 调用
- `web/src/api.ts` / `web/src/EditorPage.tsx` — 异步轮询

## §2.2 7 项 checklist 逐项验证

| Checklist 项 | 结论 | 说明 |
|---|---|---|
| 错误处理一致性 | ⚠️ 见 CORR-1 | LLM 失败 + marshal 失败均调用 UpdateAIPlanResult(failed)，但 panic 路径无 recover |
| 孤儿状态 | ✅ 通过 | LLM 失败/marshal 失败均 UpdateAIPlanResult(failed)；goroutine 启动失败由 RecoverStaleGeneratingPlans 兜底 |
| 竞态 | ⚠️ 见 CORR-12 | aiPlanPollId JS 单线程安全；UpdateAIPlanResult vs ListAIPlans 由 SQLite MaxOpenConns(1)+WAL+busy_timeout 保护；但 rejectAIPlan 不校验 plan.Status 可导致丢失更新 |
| 边界条件 | ✅ 通过 | GetAIPlan nil → 404；plan.ProjectID != pid 类型一致 |
| 资源泄漏 | ⚠️ 见 CORR-8 | shutdown 流程 WaitBackgroundTimeout(30s) 不跟踪 runAIPlanGeneration，若 LLM 90s 跨越 30s 窗口，st.Close() 后 goroutine 可能访问已关闭 DB |
| panic 兜底 | ❌ 见 CORR-1 | runAIPlanGeneration 无 defer recover()，与既有 4 处 goroutine 模式不一致 |
| 路由冲突 | ✅ 通过 | gin radix tree 按路径段数区分，无冲突 |

## 发现明细

| ID | 严重度 | 文件 | 行号 | 问题描述 | 修复建议 |
|----|--------|------|------|----------|----------|
| CORR-1 | **P0** | `internal/api/api.go` | 5924-5951 | `runAIPlanGeneration` 缺 `defer recover()`。CHANGELOG 第 23 行声称「goroutine 内 `recover()` panic 兜底」但实际未实现。LLM panic 会崩溃整个进程。 | 函数顶部添加 `defer func() { if r := recover(); r != nil { log.Printf("runAIPlanGeneration panic planID=%d: %v", planID, r); _ = s.d.Store.UpdateAIPlanResult(planID, "", "failed", fmt.Sprintf("internal panic: %v", r)) } }()` |
| CORR-2 | **P1** | `web/src/EditorPage.tsx` / `CHANGELOG.md` | 1143 / 26 | 文档/代码超时不一致：CHANGELOG 写「5min 整体超时」，实际代码 `Date.now() + 120000` = 2min。spec §假设 4 自相矛盾。 | 统一为 2min，修正 CHANGELOG 与 spec §假设 4 |
| CORR-3 | P2 | `internal/api/api.go` | 5935-5949 | UpdateAIPlanResult 失败时仅 log.Printf 不重试。 | 可接受（有 RecoverStaleGeneratingPlans 兜底） |
| CORR-4 | P2 | `internal/api/api.go` | 5910-5916 | 预创建 DB 记录后 go 语句若 runtime OOM 无法启动，记录永久 generating。 | 已由 RecoverStaleGeneratingPlans 覆盖 |
| CORR-5 | P2 | 测试 | — | 未覆盖 LLM client panic 场景 | 添加 mockLLMClientWithPanic 测试 |
| CORR-6 | P2 | store.go / EditorPage.tsx | 2081 / — | ListAIPlans SQL 无 status 过滤 | 前端 UI 未调用 listAIPlans，无实际影响 |
| CORR-7 | P2 | api.go | 6014-6023 | applyAIPlanHandler 对 'generating'/'failed' 状态文案误导 | 改为 "plan not ready, status=" + plan.Status |
| CORR-8 | P2 | main.go / api.go | 130-140 / 5928 | shutdown 不跟踪 runAIPlanGeneration goroutine | 将 goroutine 纳入 WaitBackground 跟踪 |
| CORR-9 | P2 | EditorPage.tsx | 1159-1164 | 轮询中收到 'applied'/'rejected' 状态时仍 setAIPlans，可能掩盖 bug | 改为 setLastError("plan 状态异常：" + plan.status) |
| CORR-10 | P2 | EditorPage.tsx | 1137 | aiPlanPollId.current += 1 无注释 | 添加注释说明 JS 单线程安全 |
| CORR-11 | P2 | api_test.go | 1794-1805 | TestGenerateAIPlan 未断言 generating 中间态 | POST 后立即调 listAIPlans 断言返回 generating |
| CORR-12 | **P1** | `internal/api/api.go` | 6221-6245 | `rejectAIPlanHandler` 不校验 plan.Status，可拒绝 'generating' 计划；goroutine 完成后 UpdateAIPlanResult(planID, planJSON, "pending", "") 会覆盖 'rejected' → 丢失更新（v5.20 引入的回归） | 添加 `if plan.Status == "generating" { c.JSON(409, gin.H{"error": "plan is still generating"}); return }` 守卫 |

## CHANGELOG 与实际代码偏差专项核查

| CHANGELOG 声称 | 实际代码 | 偏差 |
|----------------|----------|------|
| 「goroutine 内 `recover()` panic 兜底 + `logInternalError` 日志」(CHANGELOG.md:23) | runAIPlanGeneration 无任何 `defer recover()`；3 处日志均为 `log.Printf` 非 `logInternalError` | **P0 虚假声明** |
| 「5min 整体超时」(CHANGELOG.md:26) | EditorPage.tsx:1143 `Date.now() + 120000` = 2min | **P1 文档虚高** |
| 「aiMountedRef / aiPlanPollId」(CHANGELOG.md:26) | EditorPage.tsx:87-90, 1137-1191 已实现 | ✅ 一致 |
| 「启动期 RecoverStaleGeneratingPlans」(CHANGELOG.md:24) | main.go:43-54 顺序正确 | ✅ 一致 |
| 「getAIPlanStatusHandler + 路由」(CHANGELOG.md:22) | api.go:317, 5956-5974 已注册 | ✅ 一致 |
| 「CreateAIPlanWithStatus / UpdateAIPlanResult」(CHANGELOG.md:17-18) | store.go:2041-2058 已实现 | ✅ 一致 |

## 汇总

| 严重度 | 数量 | ID |
|--------|------|----|
| **P0** | **1** | CORR-1 |
| **P1** | **2** | CORR-2 / CORR-12 |
| **P2** | **9** | CORR-3 ~ CORR-11 |
| 合计 | 12 | — |

### P0 处置（就地修复，阻塞 tag）

**CORR-1**（< 20 行）：依据 audit-checklist.md §3 P0 分级策略就地修复。修复后应补 CORR-5 回归测试。

### P1 处置（就地修复）

- **CORR-2**：修正 CHANGELOG 第 26 行「5min」→「2min」，修正 spec §假设 4「5min」→「2min」
- **CORR-12**：rejectAIPlanHandler 加 generating 守卫（< 5 行）

### P2 处置

- CORR-3 / CORR-4：可接受现状
- CORR-5：CORR-1 修复后补测试
- CORR-6 / CORR-7 / CORR-9 / CORR-10：可 defer
- CORR-8：shutdown 竞态 defer v5.21
- CORR-11：测试增强 defer

## 结论

v5.20 异步任务化实现整体正确，但存在 **1 项 P0**（runAIPlanGeneration 缺 defer recover()，CHANGELOG 虚假声称已实现）+ **2 项 P1**（CHANGELOG 超时虚高 / rejectAIPlan 状态机回归）需在 tag 前就地修复。
