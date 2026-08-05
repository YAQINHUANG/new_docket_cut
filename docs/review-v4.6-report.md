# v4.6 持续审查第16轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v4.5 收敛基线 `fef886b` 之上）  
**审查方法**: 主工作流 `codex-engineering-workflows` → `code-review-bugfix`；静态扫描 + 与 v4.5 遗留项对照  
**审查重点**: 关闭 v4.5 登记的 ~70 处 500 `err.Error()` 泄露债务；strip 归属校验对齐；PWA CACHE_NAME 同步

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 安全 | 0 | 3 | 1 | 4 | 4 |
| 正确性 / 文档 | 0 | 1 | 1 | 2 | 2 |
| 性能 | 0 | 0 | 0 | 0 | — |
| 测试覆盖 | 0 | 1 | 0 | 1 | 1 |
| **合计** | **0** | **5** | **2** | **7** | **7** |

## R1 修复项

### P1-SEC-1 ✅ 批量收敛 500 `err.Error()` → `logInternalError`

- `api.go` 约 60+ 处 `c.JSON(500|StatusInternalServerError, … err.Error())` 改为 `logInternalError(...)`
- 客户端统一收到 `"internal error"`；完整错误仅写服务端日志
- **有意保留**：约 22 处 **400** 领域错误继续回传 `err.Error()`（时间线/undo 等用户可理解文案）

### P1-SEC-2 ✅ importBatch / upload 错误面收紧

- `importBatchHandler` CreateSource 失败：results 的 `error` 改为 `"create failed"`（不回传路径/SQL）
- `uploadSourceHandler` SaveUploadedFile / CreateSource → `logInternalError`；QuickHash 失败打日志不阻塞

### P1-SEC-3 ✅ stripHandler 补 `projectBelongsToUser`

- 与 frame/waveform 对齐；不存在项目返回 404
- GetSource 500 → `logInternalError("strip get source", err)`

### P1-SW-1 ✅ CACHE_NAME → `v4.6-pwa-20260711`

- `web/public/sw.js` + `pwa.test.ts` 断言不得停在 v4.5 / v2.9

### P2-DOC-1 ✅ wsOriginPatterns 注释修正

- 删除「空时回退 `["*"]`」误述；与实现一致（空切片 + 库同源校验）

### P1-TEST-1 ✅ 回归测试

- `TestLogInternalErrorReturnsGenericMessage`
- `TestNoInternalServerErrorLeaksErrError`（静态扫描防 500 再泄露）
- `TestWriteHandlersProjectOwnership` 增补 `strip` case

## 接受现状（已知债务）

- D13 项目表无 `user_id`
- B11 Playwright 端到端
- P2-JOB-1 `Queue.Submit` 无 context
- P2-SNAP-1 `clipsSnapshotJSON` 双重 marshal
- 400 路径的 `err.Error()`（领域错误，有意保留；若含路径需个案评估）
- `invalid plan_json: "+err.Error()` 等 LLM 校验文案（低风险）

## 正面确认

- v4.5 修复（UNION CountSourcesByPath、browse/probe 通用错误、wshub 并发）无回归
- SQL 注入、paste IDOR、login 暴力防护、symlink EvalSymlinks、editWithHistory WithLock：仍在

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `go test ./... -count=1` | ✅ 13 包 ok（见对抗性报告） |
| `npx tsc -b` | ✅ |
| `npx vitest run` | ✅（见对抗性报告） |

## 收敛判定

R1 修复 + R2 对抗性复审已闭合；0 P0 残留；v4.5 登记的 500 泄露债务正式关闭；可 tag v4.6。
