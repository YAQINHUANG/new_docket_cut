# v5.0 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 运行时日志验证  
**基线**: v4.9 累计攻击面 76 个已闭合

## 攻击面清单

### ASP-1: Close 等待期间新 Submit 仍入队（P1-JOB-1R）— ✅ 闭合

`closed` CAS 在 `close(ch)` 前置位；Close 后 Submit/TrySubmit 快路径拒绝 + recover。Wait 只等已在途 worker。

### ASP-2: 双重 Close 死锁（P1-JOB-1R）— ✅ 闭合

第二次 Close 跳过 `close`，仍 `wg.Wait()`（已为 0，立即返回）。`TestQueueTrySubmitAfterClose` 连续 Close。

### ASP-3: uploads 403 后仍可经其他路径读（P1-SEC-1R）— ✅ 可接受

上传文件仅存 `data/uploads`；导入成功后删除。无公开静态挂载。拒绝 `/files/uploads` 关闭唯一 HTTP 直读窗口。

### ASP-4: ProjectsPage StrictMode 双挂载误杀（P2-FE-1R）— ✅ 闭合

effect 首行 `mountedRef.current = true`，与 Timeline/ExportedList 模式一致。

### ASP-5: CACHE_NAME bump 旧 chunk 404（P1-SW-1R）— ✅ 闭合

activate 保留最旧非当前缓存策略（v1.3+）仍生效。

### ASP-6: WaitGroup 与 handler panic（P1-JOB-1R）— ✅ 闭合

worker 内 per-job recover；`Done` 在 `range` 退出时执行，panic 不阻止 Wait 完成。

## 运行时证据

```text
{"sessionId":"804b7d","runId":"v5.0","hypothesisId":"H1","location":"queue_test.go:CloseWaits","message":"Close waited for in-flight","data":{"doneRan":true}}
```

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v4.9 | 6 | 76 |
| v5.0 | 6 | **82** |

## 收敛判定

6 个新攻击面全部闭合；累计 **82**。可 tag v5.0（埋点待用户确认后移除）。
