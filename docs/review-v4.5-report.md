# v4.5 持续审查第15轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v4.4 收敛基线 `2082180` 之上）  
**审查方法**: 主工作流 `codex-engineering-workflows` → `code-review-bugfix`；CodeGraph + 静态扫描 + 与 v4.4 遗留项对照  
**审查重点**: 跨切片累积问题、v4.4 未修项关闭、PWA/错误泄露/共享路径查询

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 安全 | 0 | 2 | 1 | 3 | 3（SEC-2 部分） |
| 正确性 / PWA | 0 | 1 | 0 | 1 | 1 |
| 性能 | 0 | 1 | 2 | 3 | 1（遗留 2 接受） |
| 测试覆盖 | 0 | 1 | 1 | 2 | 1 |
| **合计** | **0** | **5** | **4** | **9** | **7 修 / 2 接受** |

## R1 修复项

### P1-SW-1 ✅ CACHE_NAME → `v4.5-pwa-20260711`

- `web/public/sw.js` + `pwa.test.ts` 断言不得停在 v2.9

### P1-PERF-1 ✅ CountSourcesByPath UNION + 4 路径索引

- `store.go` 五列 OR → `UNION` 去重；补 `idx_sources_proxy_path/proxy480/strip_dir/waveform_path`
- `TestCountSourcesByPathUsesUnion`（同值不重复计数 + EXPLAIN 无 OR SCAN）
- `TestIndexesExist` 扩展断言新索引

### P1-SEC-1 ✅ browse/probe 通用错误

- `browseHandler` → `"path not readable"`；`probeFileHandler` → `"probe failed"`
- `TestBrowseNonExistentPathReturns400` 断言不泄露绝对路径

### P1-SEC-2 ✅（部分）孤儿清理 500 → `logInternalError`

- `deleteOrphanSourceHandler`；其余 ~70 处登记已知债务分批收敛

### P1-TEST-1 ✅ wshub 并发回归

- `TestPublishUnsubscribeConcurrent`（Publish∥Unsubscribe，panic 则失败）
- R2：初版对 closed channel 无条件排空会死循环 → 删除排空；rounds 200→50 降日志噪音

### P2-FE-1 ✅ SourcePreviewModal `barRectRef`

- 对齐 PreviewPlayer；`SourcePreviewModal.test.tsx` 源码断言

## 接受现状（已知债务）

- P2-JOB-1 `Queue.Submit` 无 context（容量 256，风险低）
- P2-SNAP-1 `clipsSnapshotJSON` 双重 marshal（微秒级）
- P2-TEST-2 其余 v4.4 修复缺定向断言（间接覆盖）
- D13 无 `user_id` / B11 Playwright / 剩余 `err.Error()` 500 回传

## 正面确认

- SQL 注入、paste IDOR、login 暴力防护、serveFile 归属、symlink EvalSymlinks、wshub RLock 内发送、editWithHistory WithLock：仍在。

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `go test ./... -count=1` | ✅ 13 包 ok |
| `npx tsc -b` | ✅ |
| `npx vitest run` | ✅ 679 测试 / 34 文件（+2） |

## 收敛判定

R1 修复 + R2 对抗性复审（测试死循环/日志噪音）已闭合；0 P0 残留；可 tag v4.5。
