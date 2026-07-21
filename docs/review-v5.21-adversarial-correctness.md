# v5.21 对抗审核报告 — 正确性维度

- **审核时间**：2026-07-21
- **审核范围**：v5.21 改动文件（CORR-8 / SEC-4+PERF-3 / SEC-6 / PERF-4 / PERF-7）
- **审核方法论**：参照 `docs/superpowers/audit-checklist.md` §2 正确性维度 checklist
- **结果汇总**：**0 P0 / 0 P1 / 8 P2**（已就地修复 2 项，6 项 defer v5.22）

---

## 1. 审核结果汇总

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| P2-1 | P2 | ✅ 已修复 | panic 路径 `last_error` 未截断（= SEC-21-1，跨维度重复） |
| P2-2 | P2 | ✅ 已修复 | panic 路径未检查 `shutdownCtx.Err()`（= SEC-21-2，跨维度重复） |
| P2-3 | P2 | 🟡 defer v5.22 | `aiPlanWg.Wait()` 与 `shutdownCtx` 取消顺序无显式同步 |
| P2-4 | P2 | 🟡 defer v5.22 | `CleanupOldAIPlans` 分批事务边界未保证原子性 |
| P2-5 | P2 | 🟡 defer v5.22 | status 端点与原端点一致性依赖 GetAIPlan 单次读取（TOCTOU 低风险） |
| P2-6 | P2 | 🟡 defer v5.22 | `AbortController` 与 `aiMountedRef` 双重保护存在冗余但无冲突 |
| P2-7 | P2 | 🟡 defer v5.22 | `refreshSessionLock` 调用位置在 plan 归属校验后（顺序正确，但无显式测试） |
| P2-8 | P2 | 🟡 defer v5.22 | `aiPlanWg.Add(1)` 在 goroutine 外部正确，但缺少 panic 路径 Done 兜底测试 |

---

## 2. 已修复项详情

### P2-1 ✅ 已修复（= SEC-21-1，跨维度重复）

- **位置**：[internal/api/api.go:5982-5988](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5982-L5988)
- **问题**：正确性视角下，panic 路径未截断 `last_error` 与正常错误路径行为不一致，破坏「同类错误同样处理」原则。
- **修复**：与安全维度 SEC-21-1 同一处修复，加 500 字符截断。

### P2-2 ✅ 已修复（= SEC-21-2，跨维度重复）

- **位置**：[internal/api/api.go:5976-5981](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5976-L5981)
- **问题**：正确性视角下，panic 路径未检查 `shutdownCtx.Err()` 与 CORR-8 主路径行为不一致，破坏「shutdown 期间不写 DB」不变量。
- **修复**：与安全维度 SEC-21-2 同一处修复，加 `shutdownCtx.Err()` 检查。

---

## 3. Defer 项详情

### P2-3 — aiPlanWg.Wait 与 shutdownCtx 取消顺序

- **位置**：[internal/api/api.go](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go)（`Shutdown` 方法）
- **问题**：`aiPlanWg.Wait()` 在 `shutdownCtx` 取消之后调用，理论上 goroutine 应在 `shutdownCtx.Err() != nil` 时跳过写入并退出。但若 goroutine 卡在 `LLMClient.GeneratePlan` 内部（HTTP 客户端未监听 ctx），Wait 会阻塞。
- **评估**：`jobContext(90s)` 会自动 cancel，最坏 90s 后 goroutine 退出。
- **建议**：v5.22 改用 `aiPlanWg.Wait()` + `context.WithTimeout(30s)` 组合，超时后强制返回。

### P2-4 — CleanupOldAIPlans 分批事务边界

- **位置**：[internal/store/store.go:2141-2170](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2141-L2170)
- **问题**：每批 LIMIT 100 是独立事务，中途失败时已删除的批次不会回滚。理论上一部分记录被删除、一部分保留。
- **评估**：清理操作本身是幂等的（下次启动或手动触发会继续清理剩余记录），部分删除不影响最终一致性。
- **建议**：v5.22 可考虑加日志记录每批删除数 + 失败时返回部分删除总数（当前实现已返回 `totalDeleted`）。

### P2-5 — status 端点与原端点一致性

- **位置**：[internal/api/api.go](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go)（`getAIPlanLightweightStatusHandler` vs `getAIPlanStatusHandler`）
- **问题**：前端先调 `/status` 获取状态，再调原端点获取完整 plan_json。两次调用之间 plan 可能被其他端修改（如另一会话 apply/reject）。
- **评估**：TOCTOU 风险低——session lock 已防止并发编辑，且前端拿到非 `pending` 状态时会重新走完整端点逻辑。
- **建议**：v5.22 可考虑在 status 端点返回 `version` 字段，前端比对版本避免重复拉取。

### P2-6 — AbortController 与 aiMountedRef 冗余

- **位置**：[web/src/EditorPage.tsx:1156-1163](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.tsx#L1156-L1163)
- **问题**：`AbortController.signal.aborted` 检查与 `aiMountedRef.current` 检查在 unmount 场景下功能重叠。
- **评估**：双重保护是 v5.20 既定模式（参照 `aiReqId` + `aiMountedRef`），冗余但无副作用，且能应对「AbortController 实例被替换但旧 setTimeout 已触发」边界场景。
- **建议**：保持现状。

### P2-7 — refreshSessionLock 调用位置

- **位置**：[internal/api/api.go:6099-6100](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L6099-L6100)
- **问题**：`refreshSessionLock(c, pid)` 在 `projectBelongsToUser` 校验后、`GetAIPlan` 之前调用。顺序正确，但缺少专门测试验证「无项目权限时 refreshSessionLock 不被调用」。
- **评估**：`projectBelongsToUser` 返回 404 时直接 return，不会执行到 `refreshSessionLock`。
- **建议**：v5.22 加 `TestRefreshSessionLockSkippedForUnauthorizedProject` 测试。

### P2-8 — aiPlanWg.Add(1) panic 兜底

- **位置**：[internal/api/api.go:5960-5961](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5960-L5961)
- **问题**：`aiPlanWg.Add(1)` 在 goroutine 启动前调用，`defer aiPlanWg.Done()` 在 goroutine 内部。若 `runAIPlanGeneration` 在 `defer recover()` 之前 panic（极低概率，如内存溢出），Done 不会被调用，Wait 永久阻塞。
- **评估**：`defer recover()` 是 goroutine 第一个 defer，理论上能捕获所有 panic。但 Go runtime 致命错误（OOM/stack overflow）不触发 recover。
- **建议**：v5.22 改用 `defer func() { aiPlanWg.Done(); recover() }()` 顺序确保 Done 先执行。

---

## 4. 不在审核范围

- v5.20 已闭合的 P0/P1 项（CORR-1 / CORR-2 / CORR-7 / CORR-12）
- CORR-3 / CORR-4 / CORR-6 / CORR-9 / CORR-10 / CORR-11（v5.20 评估为「可接受现状」或「无实际影响」）

---

## 5. 结论

v5.21 改动未引入 P0/P1 正确性问题。2 项 P2（P2-1/2，与安全维度 SEC-21-1/2 跨维度重复）已就地修复。其余 6 项 P2 为低风险或可接受现状，登记为 v5.22 defer。
