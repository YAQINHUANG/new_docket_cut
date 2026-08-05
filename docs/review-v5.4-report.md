# v5.4 持续审查第24轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v5.3 收敛基线 `0c93552` 之上）  
**审查方法**: 主工作流 `codex-engineering-workflows` → `code-review-bugfix`；静态扫描 + 运行时验证（debug session 804b7d）  
**审查重点**: Wait* 在 ffmpeg 无视取消时仍可能永久阻塞；ProjectsPage 写操作卸载 setState；PWA 同步；并移除 v5.3 调试埋点

## 假设与运行时结论

| ID | 假设 | 结论 | 证据 |
|----|------|------|------|
| H1 | `WaitImports`/`WaitBackground` 无超时，极端情况下关停永久挂起 | **CONFIRMED** | 修复前无限 Wait；`TestWaitImportsTimeoutReturns` + 日志 `elapsedMs`≈80 |
| H2 | ProjectsPage create/rename/duplicate/delete 卸载后仍 setErr | **CONFIRMED** | 已补 mountedRef + 测试 |
| H3 | CACHE_NAME 仍停在 v5.3 | **CONFIRMED** | 已 bump → `v5.4-pwa-20260711` |

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 韧性 / 正确性 | 0 | 1 | 0 | 1 | 1 |
| 前端竞态 / PWA | 0 | 1 | 1 | 2 | 2 |
| **合计** | **0** | **2** | **1** | **3** | **3** |

## R1 修复项

### P1-JOB-1 ✅ `WaitImportsTimeout` / `WaitBackgroundTimeout`

- main 使用 30s 超时兜底，超时打日志后继续关库

### P1-SW-1 ✅ CACHE_NAME → `v5.4-pwa-20260711`

### P2-FE-1 ✅ ProjectsPage 写操作路径补 mounted 守卫

### 清理 ✅ 移除 v5.3 BeginShutdown 调试埋点

## 接受现状

- D13 / B11 / ~22 处 400 领域 `err.Error()` / api.go 大文件拆分

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `TestWaitImportsTimeoutReturns` | ✅ + NDJSON elapsedMs |
| `go test ./... -short` | ✅ |
| ProjectsPage + pwa vitest | ✅ |

## 收敛判定

R1 闭合；0 P0；待用户验证 H1 日志后移除埋点并可 tag v5.4。
