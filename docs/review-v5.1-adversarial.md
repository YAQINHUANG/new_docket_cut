# v5.1 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 运行时日志验证  
**基线**: v5.0 累计攻击面 82 个已闭合

## 攻击面清单

### ASP-1: WaitGroup Add 在 goroutine 内导致 Wait 竞态（P1-JOB-1R）— ✅ 闭合

`importWG.Add(1)` 移到 `TrySubmit`/`go` 之前。

### ASP-2: TrySubmit 成功与 fallback 双跑（P1-JOB-1R）— ✅ 闭合

成功则 `return`；失败才 `go wrapped()`；关闭 channel 的 panic 路径 recover 后 `ok=false` 且未入队。

### ASP-3: Queue.Close 与 WaitImports 顺序（P1-JOB-1R）— ✅ 闭合

先 `Close`（等队列 done，含已入队 import）再 `WaitImports`（等 fallback）；避免关库竞态。

### ASP-4: ExportPage 卸载后 catch setState（P2-FE-1R）— ✅ 闭合

catch 首行检查 `mountedRef`。

### ASP-5: CACHE_NAME bump（P1-SW-1R）— ✅ 闭合

### ASP-6: Jobs=nil 测试路径（P1-JOB-1R）— ✅ 闭合

`TestWaitImportsTracksFallback` 覆盖 Jobs=nil fallback。

## 运行时证据

```text
{"sessionId":"804b7d","runId":"v5.1","hypothesisId":"H1","location":"api_test.go:WaitImports","message":"WaitImports waited for fallback","data":{"ran":true}}
```

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v5.0 | 6 | 82 |
| v5.1 | 6 | **88** |

## 收敛判定

6 个新攻击面全部闭合；累计 **88**。可 tag v5.1（埋点待用户确认后移除）。
