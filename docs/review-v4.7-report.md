# v4.7 持续审查第17轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v4.6 收敛基线 `f64fc15` 之上）  
**审查方法**: 主工作流 `codex-engineering-workflows` → `code-review-bugfix`；静态扫描 + 运行时验证（debug session 804b7d）  
**审查重点**: 导入队列阻塞、frame/waveform 归属对齐、plan_json 错误脱敏、undo sentinel、SourceLibrary 卸载

## 假设与运行时结论

| ID | 假设 | 结论 | 证据 |
|----|------|------|------|
| H1 | `Queue.Submit` 通道满时阻塞 HTTP | **CONFIRMED** | `TestQueueTrySubmitFull` + `debug-804b7d.log` `ok:false` 且 500ms 内返回 |
| H2 | frame/waveform 缺 `projectBelongsToUser` | **CONFIRMED** | 代码审查；ownership 表驱动补 case 404 |
| H3 | `invalid plan_json: "+err.Error()` 泄露 | **CONFIRMED** | `TestApplyAIPlanInvalidJSON` 断言仅 `"invalid plan_json"` |
| H4 | undo/redo 字符串比较脆弱 | **CONFIRMED** | 改为 `errors.Is(ErrNothingToUndo/Redo)` |
| H5 | SourceLibrary 卸载后 setState | **CONFIRMED** | 缺 mountedRef；已补 + 卸载测试 |

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 安全 | 0 | 2 | 1 | 3 | 3 |
| 正确性 | 0 | 0 | 2 | 2 | 2 |
| 性能 / 韧性 | 0 | 1 | 0 | 1 | 1 |
| 测试 / PWA | 0 | 1 | 0 | 1 | 1 |
| **合计** | **0** | **4** | **3** | **7** | **7** |

## R1 修复项

### P1-JOB-1 ✅ `Queue.TrySubmit` 非阻塞 + 导入降级

- 通道满返回 false；import/importBatch/upload/relink 降级 `go processImport`，避免 HTTP 挂死

### P1-SEC-1 ✅ frame/waveform 补 `projectBelongsToUser`

- 与 strip 对齐；不存在项目 404

### P1-SEC-2 ✅ applyAIPlan `invalid plan_json` 脱敏

- 不再拼接 `err.Error()`；细节仅写服务端日志

### P1-SW-1 ✅ CACHE_NAME → `v4.7-pwa-20260711`

### P2-CORR-1 ✅ `store.ErrNothingToUndo/Redo` + `errors.Is`

### P2-FE-1 ✅ SourceLibrary `mountedRef` + refresh 依赖补全

## 接受现状（已知债务）

- D13 项目表无 `user_id`
- B11 Playwright 端到端
- P2-SNAP-1 `clipsSnapshotJSON` 双重调用（非双重 marshal；微秒级）
- 400 领域 `err.Error()`（时间线操作，有意保留）

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `go test ./... -count=1` | ✅ 13 包 ok |
| `npx tsc -b` + `npx vitest run` | ✅（见对抗性报告） |

## 收敛判定

R1 + R2 闭合；0 P0；可 tag v4.7。
