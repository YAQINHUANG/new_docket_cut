# v4.9 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 运行时日志验证  
**基线**: v4.8 累计攻击面 70 个已闭合

## 攻击面清单

### ASP-1: closed 标志与 Close 竞态仍 panic（P1-JOB-1R）— ✅ 闭合

`TrySubmit`/`Submit` 均 `defer recover`；标志为快路径，recover 为关闭窗口兜底。

### ASP-2: 双重 Close（P1-JOB-1R）— ✅ 闭合

`CompareAndSwap` 保证只 close 一次；测试连续 `Close()` 两次。

### ASP-3: ExportedList 空列表不渲染导致竞态难测（P2-FE-1R）— ✅ 闭合

A→B→C 测试最终项目有记录（#30），断言旧 #2 不出现。

### ASP-4: SourceBrowser onError 入 deps 导致多余 browse（P2-FE-2R）— ✅ 可接受

父组件应稳定 `onError`（EditorPage 已 useCallback）；正确性优先于少一次请求。

### ASP-5: unknown action 脱敏丢失调试（P2-SEC-1R）— ✅ 可接受

非法 action 本身来自 LLM/计划 JSON；固定文案足够前端展示。

### ASP-6: CACHE_NAME bump（P1-SW-1R）— ✅ 闭合

## 运行时证据

```text
{"sessionId":"804b7d","runId":"v4.9","hypothesisId":"H1","message":"TrySubmit after Close","data":{"ok":false}}
```

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v4.8 | 6 | 6 |
| v4.9 | 6 | 6 |
| **累计** | **76** | **76** |

## 修复验证

| 验证项 | 结果 |
|--------|------|
| `TestQueueTrySubmitAfterClose` | ✅ ok=false 无 panic |
| `go test ./...` | ✅ |
| `npx vitest run` | ✅ |
