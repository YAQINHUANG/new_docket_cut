# v5.2 持续审查第22轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v5.1 收敛基线 `06dff74` 之上）  
**审查方法**: 主工作流 `codex-engineering-workflows` → `code-review-bugfix`；静态扫描 + 运行时验证（debug session 804b7d）  
**审查重点**: 导出/权重后台 goroutine 关库竞态、LoginPage 卸载 setState、PWA 同步；并移除 v5.1 调试埋点

## 假设与运行时结论

| ID | 假设 | 结论 | 证据 |
|----|------|------|------|
| H1 | 导出 `go func` 与 `updateWeightsForAction` 不被优雅关闭等待，关库时仍写库 | **CONFIRMED** | 修复前裸 `go`；修复后 `TestWaitBackgroundTracksTask` + 日志 `ran:true` |
| H2 | LoginPage `login` 异步后卸载仍 setState | **CONFIRMED** | 已补 mountedRef + 测试 |
| H3 | CACHE_NAME 仍停在 v5.1 | **CONFIRMED** | 已 bump → `v5.2-pwa-20260711` |

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 韧性 / 正确性 | 0 | 1 | 0 | 1 | 1 |
| 前端竞态 / PWA | 0 | 1 | 1 | 2 | 2 |
| **合计** | **0** | **2** | **1** | **3** | **3** |

## R1 修复项

### P1-JOB-1 ✅ `goBackground` + `bgWG` + `WaitBackground`

- 导出 ffmpeg goroutine 与 AI 权重更新计入 `bgWG`
- `main.go`：`Close` → `WaitImports` → `WaitBackground` → `Store.Close`

### P1-SW-1 ✅ CACHE_NAME → `v5.2-pwa-20260711`

### P2-FE-1 ✅ LoginPage `mountedRef`

### 清理 ✅ 移除 v5.1 WaitImports 调试埋点

## 接受现状

- D13 / B11 / ~22 处 400 领域 `err.Error()` / api.go 大文件拆分

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `TestWaitBackgroundTracksTask` | ✅ + NDJSON `ran:true` |
| `go test ./... -short` | ✅ |
| LoginPage + pwa vitest | ✅ |

## 收敛判定

R1 闭合；0 P0；待用户验证 H1 日志后移除埋点并可 tag v5.2。
