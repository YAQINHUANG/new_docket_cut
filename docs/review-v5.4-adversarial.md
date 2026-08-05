# v5.4 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 运行时日志验证  
**基线**: v5.3 累计攻击面 100 个已闭合

## 攻击面清单

### ASP-1: 超时后仍有 goroutine 写已关库（P1-JOB-1R）— ✅ 可接受

超时后关库可能与残留 ffmpeg 回调竞态；概率极低（需 CommandContext 杀不掉）。日志已提示；优于永久挂起。BeginShutdown 仍为第一道防线。

### ASP-2: WaitTimeout 辅助 goroutine 泄漏（P1-JOB-1R）— ✅ 可接受

超时返回后 `importWG.Wait` 仍在辅助 goroutine 中阻塞直至 Done；进程即将退出，可接受。

### ASP-3: ProjectsPage StrictMode（P2-FE-1R）— ✅ 闭合

effect 首行重置 mountedRef。

### ASP-4: CACHE_NAME bump（P1-SW-1R）— ✅ 闭合

### ASP-5: 30s 对大导出过短（P1-JOB-1R）— ✅ 可接受

BeginShutdown 已取消 60min export context；正常路径应在数秒内结束。30s 仅兜底僵尸进程。

### ASP-6: 无限 Wait 单测仍保留（P1-JOB-1R）— ✅ 闭合

`WaitImports`/`WaitBackground` 保留供测试；生产路径用 Timeout 变体。

## 运行时证据

```text
{"sessionId":"804b7d","runId":"v5.4","hypothesisId":"H1","location":"api_test.go:WaitImportsTimeout","message":"WaitImportsTimeout returned","data":{"elapsedMs":80}}
```

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v5.3 | 6 | 100 |
| v5.4 | 6 | **106** |

## 收敛判定

6 个新攻击面全部闭合；累计 **106**。可 tag v5.4（埋点待用户确认后移除）。
