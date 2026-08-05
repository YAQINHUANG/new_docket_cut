# v4.8 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 运行时日志验证  
**基线**: v4.7 累计攻击面 64 个已闭合

## 攻击面清单

### ASP-1: pathInDataDir 空 DataDir 绕过（P1-SEC-1R）— ✅ 可接受

生产 `main` 始终注入 DataDir；空 DataDir 仅兼容单测。`TestPathInDataDirEmptyDataDirAllows` 锁定该契约。

### ASP-2: StripDir 合法但 tile 名穿越（P1-SEC-1R）— ✅ 闭合

仍用 `filepath.Base(n)`；再对最终 abs 做 `pathInDataDir`。

### ASP-3: waveform 越界改空数组破坏前端（H2R）— ✅ 闭合

与「无波形文件」同形响应，Timeline 已按空 data 跳过绘制。

### ASP-4: skipped 通用文案丢失调试信息（P1-SEC-2R）— ✅ 可接受

transform 失败仍 `log.Printf`；客户端仅需知跳过原因类别。

### ASP-5: StoragePanel mounted + reqId（P2-FE-1R）— ✅ 闭合

既有卸载测试仍绿；与 SourceLibrary v4.7 模式一致。

### ASP-6: CACHE_NAME bump（P1-SW-1R）— ✅ 闭合

activate 策略未改。

## 运行时证据

```text
{"sessionId":"804b7d","runId":"v4.8","hypothesisId":"H1","message":"strip outside DataDir","data":{"status":403}}
```

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v4.7 | 7 | 7 |
| v4.8 | 6 | 6 |
| **累计** | **70** | **70** |

## 修复验证

| 验证项 | 结果 |
|--------|------|
| `TestStripRejectsPathOutsideDataDir` | ✅ 403 |
| `TestWaveformRejectsPathOutsideDataDir` | ✅ 空 data |
| `go test ./...` | ✅ |
| `npx vitest run` | ✅ |
