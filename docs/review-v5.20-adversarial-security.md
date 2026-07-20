# v5.20 安全维度对抗审核报告

- **版本**：v5.20
- **维度**：安全
- **审核日期**：2026-07-20
- **依据**：`docs/superpowers/audit-checklist.md` §2.1 安全维度（5 项）
- **审核范围**：v5.20 未提交变更（AI 计划异步任务化 P2-Perf-1）
- **审核方式**：静态扫描 + 配置审计 + 跨文件追踪

## §2.1 安全维度 5 项 checklist 逐项结论

| Checklist 项 | 结论 | 说明 |
|---|---|---|
| 路径穿越 | ✅ 通过 | `:pid` 经 `pathIDFromParam` 解析为 int64，未与 `filepath.Join` 拼接 |
| 密钥泄露 | ⚠️ 见 SEC-2 | LLM apiKey 仅在 header 中传递；但 LLM 错误消息未截断直接写入 DB `last_error` |
| CSRF | ✅ 通过 | POST 走 `post()` helper 含 `credentials: "include"`；GET 显式 `{ credentials: "include" }`；SameSite=Lax |
| 注入 | ✅ 通过 | 新增 SQL 全部 `?` 参数化；`grep fmt.Sprintf.*(SELECT\|INSERT\|UPDATE\|DELETE)` 在新增方法中无匹配 |
| 权限边界 | ⚠️ 见 SEC-5 | generateAIPlanHandler / getAIPlanStatusHandler 均有双重校验；RecoverStaleGeneratingPlans 全表 UPDATE 单用户假设 |

## 安全发现明细

| ID | 严重度 | 文件 | 行号 | 问题描述 | 修复建议 |
|----|--------|------|------|----------|----------|
| SEC-1 | **P1** | `internal/api/api.go` | 5924-5951 | `runAIPlanGeneration` goroutine 缺 `defer recover()` panic 保护。与现有 4 个 goroutine 模式不一致（processImport/export/SSE/updateWeightsForAction 均有 recover）。audit-checklist §2.2 第 7 项明确要求。**CHANGELOG 第 23 行虚假声称已实现**。 | 在 goroutine 入口添加 `defer func() { if r := recover(); r != nil { log.Printf("runAIPlanGeneration panic planID=%d: %v", planID, r); _ = s.d.Store.UpdateAIPlanResult(planID, "", "failed", "internal panic") } }()` |
| SEC-2 | P2 | `internal/llm/llm.go` / `internal/api/api.go` | llm.go:200-205 / api.go:5935 | LLM 错误消息未截断直接写入 DB `last_error` 列。`io.LimitReader(resp.Body, 4<<20)` 限制 LLM 响应体 4MB，错误消息可能含 4MB 响应体。与 export `last_error` ≤500 字符惯例不一致。 | 在 `runAIPlanGeneration` 调用 `UpdateAIPlanResult` 前对 `errMsg` 截断至 500 字符 |
| SEC-3 | P2 | `internal/api/api.go` | 5863-5918 | 无 LLM 调用限流，高频点击消耗 LLM 配额并创建大量 generating 记录。spec §5 Open Question 3 默认不限制。 | 短期可接受；中长期同项目限制 1 个活跃 generating 记录返回 409 |
| SEC-4 | P2 | `internal/store/store.go` | 291-300, 2079-2097 | ai_plans 表无清理机制，长期运行表膨胀。ListAIPlans 已有 `LIMIT 100` 缓解查询性能。 | 定期清理已 applied/rejected/failed 旧记录 |
| SEC-5 | P2 | `internal/store/store.go` | 2109-2116 | `RecoverStaleGeneratingPlans` 全表 UPDATE 无 `WHERE project_id`。当前单用户系统无越权风险，但与现有 `RecoverStaleStatus` 模式一致。 | 当前可接受；若未来多用户需按 project_id 分批 |
| SEC-6 | P2 | `internal/api/api.go` | 5956-5974 | `getAIPlanStatusHandler` 未调用 `refreshSessionLock`，与 listClips 轮询场景惯例不一致。 | 在归属校验后添加 `s.refreshSessionLock(c, pid)` |

## 汇总

| 严重度 | 数量 | 处置建议 |
|--------|------|----------|
| P0 | 0 | — |
| P1 | 1 | SEC-1 阻塞 tag，就地修复（< 10 行） |
| P2 | 5 | SEC-2 ~ SEC-6 登记到 v5.21 待办 |

**结论**：修复 SEC-1 后可 tag v5.20，P2 项登记到 v5.21 待办。
