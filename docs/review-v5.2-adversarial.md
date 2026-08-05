# v5.2 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 运行时日志验证  
**基线**: v5.1 累计攻击面 88 个已闭合

## 攻击面清单

### ASP-1: bgWG Add 在 go 内竞态（P1-JOB-1R）— ✅ 闭合

`goBackground` 在 `go` 之前 `Add(1)`。

### ASP-2: 导出 panic 路径未 Done（P1-JOB-1R）— ✅ 闭合

`defer bgWG.Done()` 在 `goBackground` 包装层，与业务 recover 无关。

### ASP-3: WaitImports / WaitBackground 顺序（P1-JOB-1R）— ✅ 闭合

先等导入再等导出/权重；两者互不依赖。

### ASP-4: LoginPage StrictMode 双挂载（P2-FE-1R）— ✅ 闭合

effect 首行重置 `mountedRef.current = true`。

### ASP-5: CACHE_NAME bump（P1-SW-1R）— ✅ 闭合

### ASP-6: WS read loop 未计入 bgWG（P1-JOB-1R）— ✅ 可接受

WS 读循环仅 `cancel`，不写 Store；HTTP Shutdown 后连接关闭即可。

## 运行时证据

```text
{"sessionId":"804b7d","runId":"v5.2","hypothesisId":"H1","location":"api_test.go:WaitBackground","message":"WaitBackground waited for task","data":{"ran":true}}
```

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v5.1 | 6 | 88 |
| v5.2 | 6 | **94** |

## 收敛判定

6 个新攻击面全部闭合；累计 **94**。可 tag v5.2（埋点待用户确认后移除）。
