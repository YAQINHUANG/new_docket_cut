# v5.20 性能维度对抗审核报告

- **版本**：v5.20
- **维度**：性能（audit-checklist.md §2.3，4 项）
- **审核日期**：2026-07-20

## §2.3 4 项 checklist 逐项核对

| §2.3 子项 | 状态 | 说明 |
|----------|------|------|
| 主线程：耗时操作移到 goroutine 或 Web Worker | ✅ 达成 / ⚠ 有遗留 | 65s LLM 已移入 goroutine；但 handler 仍同步执行 ListSources + ListClips + CreateAIPlanWithStatus 3 次 DB 操作（PERF-5） |
| 内存：大对象用完即释放；Canvas / WebSocket 显式 cleanup | ⚠ 部分达成 | 90s goroutine 超时 + shutdownCtx 已避免泄漏；但 LLM 调用无并发上限（PERF-2） |
| 重渲染：React 组件 memoize；useCallback/useMemo | ✅ 达成 | Timeline 已 React.memo；setAIPlans/setPlanItems 仅轮询完成时触发 1 次 |
| 缓存：PWA CACHE_NAME 与版本号同步；HTTP Cache-Control 合理 | ⚠ 部分达成 | sw.js CACHE_NAME 已同步 v5.20 ✓；但 GET /ai-plans/:pid 轮询端点未设 Cache-Control: no-store（PERF-1） |

## 发现汇总表

| ID | 严重度 | 文件 | 行号 | 问题描述 | 修复建议 |
|----|--------|------|------|----------|----------|
| PERF-1 | **P1** | `internal/api/api.go` | 5956-5974, 6247-6261 | `getAIPlanStatusHandler` 与 `listAIPlansHandler` 均未设置 `Cache-Control: no-store, no-cache, must-revalidate`。前端 2s × 60 次轮询可能被浏览器/代理缓存，导致拿到旧 status='generating' 直到 304 失效，前端 UX 卡顿或误判超时。 | handler 顶部 `c.Header("Cache-Control", "no-store, no-cache, must-revalidate")` + `c.Header("Pragma", "no-cache")` |
| PERF-2 | **P1** | `internal/api/api.go` | 5863-5918, 5924-5951 | LLM 后台 goroutine **无并发上限**。前端 `aiPlanPollId` 仅取消前端轮询，**后端 goroutine 仍在运行**——用户连续点击 5 次会产生 5 个并发 LLM 请求 + 5 条 generating 残留记录。LLM 后端（DeepSeek）有 QPS 限制，多并发会触发 429。 | 同项目查询 `SELECT 1 FROM ai_plans WHERE project_id=? AND status='generating' LIMIT 1`，存在则返回 409 Conflict。 |
| PERF-3 | P2 | `internal/store/store.go` | 2105-2116 | `RecoverStaleGeneratingPlans` 全表 UPDATE 无 LIMIT 也无 status 索引，启动期同步阻塞。 | 加 LIMIT 100 分批；或新增 idx_ai_plans_status 索引 |
| PERF-4 | P2 | `internal/api/api.go` | 5956-5974 | 轮询每次返回完整 AIPlan（含 plan_json），完成时刻可达数 KB~数十 KB。 | 新增 status-only 轻量端点；或支持 ?fields=status |
| PERF-5 | P2 | `internal/api/api.go` | 5876, 5898 | generateAIPlanHandler 主请求路径同步执行 3 次 DB 操作。 | 把 planInput 收集移入 goroutine 内执行 |
| PERF-6 | P2 | `internal/api/api.go` | 5920-5951 | runAIPlanGeneration goroutine 缺 defer recover()（跨正确性维度，CORR-1） | 加 defer recover()（同 CORR-1） |
| PERF-7 | P2 | `web/src/EditorPage.tsx` | 1144-1182 | 轮询 setTimeout 在 unmount 时只能等当前 2s sleep 完成后才退出 | 用 AbortController + signal.aborted |
| PERF-8 | P2 | `internal/api/api.go` | 5876, 5898 | ListSources / ListClips SELECT 全列但只用部分列 | 新增 meta-only 查询方法（低优先级） |

## 已验证无问题

1. SQLite 锁冲突：`db.SetMaxOpenConns(1)` + WAL + `busy_timeout=5000` 三重保护
2. 前端 Timeline 重渲染：React.memo + setAIPlans/setPlanItems 仅触发 1 次
3. sw.js CACHE_NAME 已同步到 `'v5.20-pwa-20260720'` ✓
4. 静态资源 Cache-Control 正确区分 `/assets/` 长缓存与 `index.html` no-cache ✓
5. goroutine 90s 超时通过 jobContext 派生自 shutdownCtx，进程关闭时取消
6. 前端轮询 2min 上限：`deadline = Date.now() + 120000`
7. `getAIPlanStatusHandler` 无 N+1 查询（PK 查询）
8. `RecoverStaleGeneratingPlans` 幂等性

## 汇总

| 严重度 | 数量 | 处置建议 |
|--------|------|----------|
| **P0** | 0 | — |
| **P1** | 2 | PERF-1（< 10 行就修）/ PERF-2（≤ 20 行就修）应在 tag 前修复 |
| **P2** | 6 | PERF-3 ~ PERF-8 defer v5.21（PERF-6 跨正确性维度优先） |

**结论**：v5.20 异步化改造达成「POST 不再阻塞 65s」核心目标，但 P1 项若不修复将打破 v2.8 起维持的「零 defer 项」基线，建议就地修复 PERF-1 + PERF-2。
