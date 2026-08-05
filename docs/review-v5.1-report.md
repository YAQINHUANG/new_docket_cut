# v5.1 持续审查第21轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v5.0 收敛基线 `136374b` 之上）  
**审查方法**: 主工作流 `codex-engineering-workflows` → `code-review-bugfix`；静态扫描 + 运行时验证（debug session 804b7d）  
**审查重点**: 队列满 fallback 导入未被优雅关闭等待、ExportPage 启动失败卸载 setState、PWA 同步；并移除 v5.0 调试埋点

## 假设与运行时结论

| ID | 假设 | 结论 | 证据 |
|----|------|------|------|
| H1 | `TrySubmit` 失败后的 `go processImport` 不被 `Queue.Close` 等待，关库时仍写库 | **CONFIRMED** | 4 处裸 `go processImport`；修复后 `TestWaitImportsTracksFallback` + 日志 `ran:true` |
| H2 | ExportPage `startExportV2` catch 无 mounted 守卫 | **CONFIRMED** | 已补 `mountedRef` 检查 |
| H3 | CACHE_NAME 仍停在 v5.0 | **CONFIRMED** | 已 bump → `v5.1-pwa-20260711` |

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 韧性 / 正确性 | 0 | 1 | 0 | 1 | 1 |
| 前端竞态 / PWA | 0 | 1 | 1 | 2 | 2 |
| **合计** | **0** | **2** | **1** | **3** | **3** |

## R1 修复项

### P1-JOB-1 ✅ `scheduleImport` + `importWG` + `WaitImports`

- 统一 importSource/importBatch/relink/upload 调度
- `Add` 在入队/`go` 之前，避免 Wait 竞态
- `main.go`：`Close` → `WaitImports` → `Store.Close`

### P1-SW-1 ✅ CACHE_NAME → `v5.1-pwa-20260711`

### P2-FE-1 ✅ ExportPage 导出启动失败路径补 mounted 守卫

### 清理 ✅ 移除 v5.0 Queue Close 调试埋点

## 接受现状

- D13 / B11 / ~22 处 400 领域 `err.Error()` / cleanupSourceFiles N×5 / api.go 大文件

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `TestWaitImportsTracksFallback` | ✅ + NDJSON `ran:true` |
| `go test ./... -short` | ✅（见对抗性报告） |

## 收敛判定

R1 闭合；0 P0；待用户验证 H1 日志后移除埋点并可 tag v5.1。
