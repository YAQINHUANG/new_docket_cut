# v5.0 持续审查第20轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v4.9 收敛基线 `a039a77` 之上）  
**审查方法**: 主工作流 `codex-engineering-workflows` → `code-review-bugfix`；静态扫描 + 运行时验证（debug session 804b7d）  
**审查重点**: 优雅关闭时 Queue 不等待在途 job、`/files/uploads` 直读窗口、ProjectsPage 卸载竞态、PWA 同步；并移除 v4.9 调试埋点

## 假设与运行时结论

| ID | 假设 | 结论 | 证据 |
|----|------|------|------|
| H1 | `Queue.Close()` 只 `close(ch)` 不等 worker，关库时导入仍写库 | **CONFIRMED** | 修复前无 `WaitGroup`；修复后 `TestQueueCloseWaitsForInFlight` + 日志 `doneRan:true` |
| H2 | `/files/uploads/*` 经 requireAuth 后无归属即可直读暂存文件 | **CONFIRMED** | `TestServeFileUploadsForbidden` 期望 403 |
| H3 | ProjectsPage `listProjects` 卸载后仍 `setState` | **CONFIRMED** | 无 mountedRef；已补 + 卸载迟到响应测试 |
| H4 | CACHE_NAME 仍停在 v4.9 | **CONFIRMED** | 已 bump → `v5.0-pwa-20260711` |

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 韧性 / 正确性 | 0 | 1 | 0 | 1 | 1 |
| 安全 | 0 | 1 | 0 | 1 | 1 |
| 前端竞态 / PWA | 0 | 1 | 1 | 2 | 2 |
| **合计** | **0** | **3** | **1** | **4** | **4** |

## R1 修复项

### P1-JOB-1 ✅ Queue `WaitGroup`：Close 等待在途 job

- `New` 为每个 worker `Add(1)`，worker 退出 `Done`；`Close` 在 `close(ch)` 后 `wg.Wait()`
- 与 `main.go`「先关队列再关库」语义对齐

### P1-SEC-1 ✅ serveFile 拒绝 `uploads/` 前缀

- 登录后亦不可经 `/files/uploads/*` 直读上传暂存文件

### P1-SW-1 ✅ CACHE_NAME → `v5.0-pwa-20260711`

### P2-FE-1 ✅ ProjectsPage `mountedRef`

- `refresh`/`listProjects` 卸载后不 `setState`

### 清理 ✅ 移除 v4.9 Queue 关闭后入队调试埋点（本轮 H1 埋点保留至用户验证）

## 接受现状

- D13 项目表无 `user_id` / B11 Playwright E2E / ~22 处 400 领域 `err.Error()`
- `clipsSnapshotJSON` 双重 marshal / api.go 大文件拆分

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `go test ./internal/jobs -run TestQueueCloseWaitsForInFlight` | ✅ + NDJSON `doneRan:true` |
| `go test ./internal/api -run TestServeFileUploadsForbidden` | ✅ |
| `go test ./... -short` | ✅（见对抗性报告） |
| `npx vitest` ProjectsPage + pwa | ✅ |

## 收敛判定

R1 闭合；0 P0；待用户验证 H1 日志后移除埋点并可 tag v5.0。
