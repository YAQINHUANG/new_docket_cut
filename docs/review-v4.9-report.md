# v4.9 持续审查第19轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v4.8 收敛基线 `1d21d36` 之上）  
**审查方法**: 主工作流 `codex-engineering-workflows` → `code-review-bugfix`；静态扫描 + 运行时验证（debug session 804b7d）  
**审查重点**: 优雅关闭后 Queue 入队 panic、ExportedList/SourceBrowser 卸载竞态、PWA 同步；并移除 v4.8 调试埋点

## 假设与运行时结论

| ID | 假设 | 结论 | 证据 |
|----|------|------|------|
| H1 | `Close()` 后 `TrySubmit`/`Submit` 向已关闭 channel 发送会 panic | **CONFIRMED** | 修复前代码无 closed 标志；修复后 `TestQueueTrySubmitAfterClose` + 日志 `ok:false` |
| H2 | ExportedList 切换/卸载时旧 `listExports` 覆盖 state | **CONFIRMED** | 无 reqId/mounted；已补 + A→B→C 测试 |
| H3 | SourceBrowser 卸载后 browse/probe setState | **CONFIRMED** | 仅有 reqId；已补 mountedRef |
| H4 | applyAIPlan `unknown action: "+Action` 回传任意字符串 | **CONFIRMED** | 改为固定 `"unknown action"` |

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 韧性 / 正确性 | 0 | 1 | 0 | 1 | 1 |
| 前端竞态 | 0 | 0 | 2 | 2 | 2 |
| 安全 / PWA | 0 | 1 | 1 | 2 | 2 |
| **合计** | **0** | **2** | **3** | **5** | **5** |

## R1 修复项

### P1-JOB-1 ✅ Queue `closed` 原子标志 + recover

- Close 幂等；Close 后 TrySubmit 返回 false、Submit no-op，不 panic

### P1-SW-1 ✅ CACHE_NAME → `v4.9-pwa-20260711`

### P2-FE-1 ✅ ExportedList `mountedRef` + `reqIdRef`

### P2-FE-2 ✅ SourceBrowser `mountedRef`（browse + metaCache）

### P2-SEC-1 ✅ applyAIPlan unknown action 脱敏

### 清理 ✅ 移除 v4.8 strip 测试调试埋点

## 接受现状

- D13 / B11 / 400 领域 err.Error() / serveFile uploads 无归属（单用户 + 导入后删除）

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `go test ./... -count=1` | ✅ 13 包 ok |
| `npx vitest run` | ✅（见对抗性报告） |

## 收敛判定

R1 + R2 闭合；0 P0；可 tag v4.9。
