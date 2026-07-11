# v4.7 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 运行时日志验证  
**基线**: v4.6 累计攻击面 57 个已闭合

## 攻击面清单

### ASP-1: TrySubmit 满队列丢任务（P1-JOB-1R）— ✅ 闭合

满队列时降级 `go processImport`，任务不丢；仅绕过有界 worker 池。日志记录 fallback。  
**运行时证据**：`debug-804b7d.log` → `{"hypothesisId":"H1","data":{"ok":false}}`，且测试在 500ms 内完成（非阻塞）。

### ASP-2: 降级 goroutine 无 recover（P1-JOB-1R）— ✅ 闭合

`processImport` 顶部已有 `defer recover`（v2.4 P2-2），降级路径同样受保护。

### ASP-3: frame/waveform 404 破坏前端（P1-SEC-1R）— ✅ 闭合

前端对 frame/waveform 失败已有空数据/占位回退；不存在项目本不应请求。

### ASP-4: plan_json 通用错误破坏调试（P1-SEC-2R）— ✅ 可接受

服务端仍 `log.Printf` 完整 Unmarshal 错误；客户端仅需知「计划损坏」。

### ASP-5: errors.Is 与 WithLock 包装（P2-CORR-1R）— ✅ 闭合

`WithLock` 直接 `return fn()`，不包装 error；`errors.Is` 命中 sentinel。

### ASP-6: SourceLibrary mounted + reqId 双重守卫（P2-FE-1R）— ✅ 闭合

卸载测试覆盖晚到响应；A→B→C 竞态测试仍绿。

### ASP-7: CACHE_NAME bump（P1-SW-1R）— ✅ 闭合

activate 保留最旧非当前缓存策略未改。

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v4.6 | 7 | 7 |
| v4.7 | 7 | 7 |
| **累计** | **64** | **64** |

## 已知债务（本轮不修）

- D13 / B11 / P2-SNAP-1 / 400 领域 err.Error()

## 修复验证

| 验证项 | 结果 |
|--------|------|
| `go test ./internal/jobs -run TestQueueTrySubmitFull` | ✅ + NDJSON `ok:false` |
| `go test ./... -count=1` | ✅ 13 包 ok |
| `npx vitest run` | ✅ |
