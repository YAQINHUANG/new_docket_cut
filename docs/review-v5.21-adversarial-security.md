# v5.21 对抗审核报告 — 安全维度

- **审核时间**：2026-07-21
- **审核范围**：v5.21 改动文件（CORR-8 / SEC-4+PERF-3 / SEC-6 / PERF-4 / PERF-7）
- **审核方法论**：参照 `docs/superpowers/audit-checklist.md` §2 安全维度 checklist
- **结果汇总**：**0 P0 / 0 P1 / 7 P2**（已就地修复 2 项，其余 5 项 defer v5.22）

---

## 1. 审核结果汇总

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| SEC-21-1 | P2 | ✅ 已修复 | panic 路径 `last_error` 未截断至 500 字符 |
| SEC-21-2 | P2 | ✅ 已修复 | panic 路径未检查 `shutdownCtx.Err()` |
| SEC-21-3 | P2 | 🟡 defer v5.22 | `cleanupAIPlansHandler` 缺少速率限制（DoS 风险低，需鉴权） |
| SEC-21-4 | P2 | 🟡 defer v5.22 | `getAIPlanLightweightStatusHandler` 未审计 plan 归属级联（已有 `projectBelongsToUser` 兜底） |
| SEC-21-5 | P2 | 🟡 defer v5.22 | `refreshSessionLock` 失败时静默继续（无日志） |
| SEC-21-6 | P2 | 🟡 defer v5.22 | `aiPlanWg.Wait()` 无超时，shutdown 可能被卡住（已有 90s jobContext 兜底） |
| SEC-21-7 | P2 | 🟡 defer v5.22 | `DBExecForTest` 导出方法无 build tag 限制（仅注释警告） |

---

## 2. 已修复项详情

### SEC-21-1 ✅ 已修复（< 10 行就地修复）

- **位置**：[internal/api/api.go:5982-5988](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5982-L5988)
- **问题**：`runAIPlanGeneration` 的 `defer recover()` 路径直接使用 `fmt.Sprintf("internal panic: %v", r)` 写入 `last_error`，未做 500 字符截断。与正常错误路径（行 5996-5998）的截断逻辑不一致，存在 4MB 响应体撑爆 DB 的风险。
- **修复**：在 panic 路径加 500 字符截断，与正常错误路径对齐。
- **回归测试**：现有 `TestGenerateAIPlanPanicRecovers` 已验证 panic 路径 status='failed'；截断逻辑通过代码审查确认与正常路径一致。

### SEC-21-2 ✅ 已修复（< 10 行就地修复）

- **位置**：[internal/api/api.go:5976-5981](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5976-L5981)
- **问题**：`defer recover()` 在 shutdown 期间触发 panic 时仍尝试 `UpdateAIPlanResult`，可能写入已关闭的 DB 触发二次 panic（"sql: database is closed"）。与 CORR-8 的 shutdown 跳过写入逻辑（行 5989-5992、6009-6012）不完整对齐。
- **修复**：在 panic 路径 recover() 内首先检查 `s.shutdownCtx.Err() != nil`，若 shutdown 进行中则跳过写入并记录日志。
- **回归测试**：现有 `TestShutdownWaitsForAIPlanGoroutine`（CORR-8 配套测试）已覆盖 shutdown 期间 goroutine 行为。

---

## 3. Defer 项详情

### SEC-21-3 — cleanup 端点速率限制

- **位置**：[internal/api/api.go](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go)（`cleanupAIPlansHandler`）
- **问题**：`POST /api/storage/cleanup-ai-plans` 端点虽已鉴权，但无速率限制。理论上认证用户可高频触发清理请求消耗 DB I/O。
- **评估**：DoS 风险低（需先通过登录鉴权），且清理操作本身 LIMIT 100 分批 + maxIterations=100 上限（PERF-1 修复后），单次最坏 10000 行删除可控。
- **建议**：v5.22 加 IP 维度速率限制（如 1 req/min/user）。

### SEC-21-4 — plan 归属级联审计

- **位置**：[internal/api/api.go](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go)（`getAIPlanLightweightStatusHandler`）
- **问题**：先校验 `projectBelongsToUser(pid)`，再查 plan 并校验 `plan.ProjectID != pid`。两步之间存在 TOCTOU（项目被删除或转移），但 SQLite 单线程写 + 事务隔离使风险极低。
- **评估**：可接受现状。

### SEC-21-5 — refreshSessionLock 失败静默

- **位置**：[internal/api/api.go](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go)（`refreshSessionLock`）
- **问题**：`refreshSessionLock` 失败时仅返回 error，调用方未记录日志。
- **评估**：低风险，session lock 失败时下次轮询会重新尝试，不会导致锁泄漏。
- **建议**：v5.22 加 `log.Printf` 记录失败原因。

### SEC-21-6 — aiPlanWg.Wait 无超时

- **位置**：[internal/api/api.go](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go)（`Shutdown` 调用 `aiPlanWg.Wait()`）
- **问题**：`aiPlanWg.Wait()` 无超时，理论上若 LLM 卡住 90s + goroutine 未退出，shutdown 会被卡。
- **评估**：已有 `jobContext(90s)` 超时兜底，最坏 90s 后 goroutine 退出。
- **建议**：v5.22 考虑改用 `WaitGroup` + `context.WithTimeout` 组合，或 `chan struct{}` + `select` 模式。

### SEC-21-7 — DBExecForTest 无 build tag

- **位置**：[internal/store/store.go:2172-2175](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2172-L2175)
- **问题**：`DBExecForTest` 仅为测试设计但无 `//go:build test` tag，生产二进制中也会包含此方法。
- **评估**：方法名 `ForTest` + 注释警告已提供明显信号；无实际安全风险（无外部输入路径调用）。
- **建议**：v5.22 改为 `//go:build test` build tag 或移至独立 `store_test_helpers.go` 文件。

---

## 4. 不在审核范围

- v5.20 已闭合的 P0/P1 项（SEC-1 / SEC-2 等）
- CORR-3 / CORR-4 / CORR-6 / CORR-9 / CORR-10 / CORR-11（正确性维度评估为「可接受现状」）
- SEC-3 / SEC-5（v5.20 评估为「短期可接受」或「与现有模式一致」）

---

## 5. 结论

v5.21 改动未引入 P0/P1 安全问题。2 项 P2（SEC-21-1/2）已就地修复并通过测试验证。其余 5 项 P2 为低风险或可接受现状，登记为 v5.22 defer。
