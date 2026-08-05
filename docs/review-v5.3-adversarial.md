# v5.3 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 运行时日志验证  
**基线**: v5.2 累计攻击面 94 个已闭合

## 攻击面清单

### ASP-1: 测试空 server 的 nil shutdownCtx（P1-JOB-1R）— ✅ 闭合

`jobContext` 在 `shutdownCtx==nil` 时回退 `Background`，兼容 `&server{}` 单测。

### ASP-2: BeginShutdown 后新请求仍入队（P1-JOB-1R）— ✅ 闭合

HTTP `Shutdown` 先于 `BeginShutdown`，新请求已拒绝。

### ASP-3: 取消后 Store 仍被写 failed 状态（P1-JOB-1R）— ✅ 可接受

导入/导出失败路径写 failed 发生在 Wait*返回前；关库在 Wait* 之后。

### ASP-4: 双重 BeginShutdown（P1-JOB-1R）— ✅ 闭合

`context.CancelFunc` 幂等。

### ASP-5: CACHE_NAME bump（P1-SW-1R）— ✅ 闭合

### ASP-6: HTTP Request.Context 回归（P1-JOB-1R）— ✅ 闭合

仍不使用 Request.Context；仅 shutdown 父级取消，保留 v3.8 P0-1 语义。

## 运行时证据

```text
{"sessionId":"804b7d","runId":"v5.3","hypothesisId":"H1","location":"api_test.go:BeginShutdown","message":"BeginShutdown cancelled jobContext","data":{"err":"context canceled"}}
```

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v5.2 | 6 | 94 |
| v5.3 | 6 | **100** |

## 收敛判定

6 个新攻击面全部闭合；累计 **100**。可 tag v5.3（埋点待用户确认后移除）。
