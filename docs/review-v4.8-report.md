# v4.8 持续审查第18轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v4.7 收敛基线 `c03facb` 之上）  
**审查方法**: 主工作流 `codex-engineering-workflows` → `code-review-bugfix`；静态扫描 + 运行时验证（debug session 804b7d）  
**审查重点**: DB 污染路径越界读盘、StoragePanel 卸载、AI plan skipped 脱敏、PWA 版本同步；并移除 v4.7 调试埋点

## 假设与运行时结论

| ID | 假设 | 结论 | 证据 |
|----|------|------|------|
| H1 | StripDir 指向 DataDir 外时可 `c.File` 读任意文件 | **CONFIRMED** | 修复前无校验；修复后 `TestStripRejectsPathOutsideDataDir` → 403；日志 `status:403` |
| H2 | WaveformPath 越界可读任意 JSON | **CONFIRMED** | `TestWaveformRejectsPathOutsideDataDir` 返回空 data |
| H3 | frame ProxyPath 越界可被 ffmpeg 读取 | **CONFIRMED**（代码路径） | 补 `pathInDataDir(ProxyPath)` |
| H4 | StoragePanel 卸载后 setState | **CONFIRMED** | 仅有 reqId，无 mountedRef；已对齐 SourceLibrary |
| H5 | applyAIPlan skipped 回传 `err.Error()` | **CONFIRMED** | 改为固定 reason 文案 |

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 安全 | 0 | 2 | 1 | 3 | 3 |
| 正确性 / FE | 0 | 0 | 1 | 1 | 1 |
| PWA | 0 | 1 | 0 | 1 | 1 |
| **合计** | **0** | **3** | **2** | **5** | **5** |

## R1 修复项

### P1-SEC-1 ✅ `pathInDataDir` + strip/waveform/frame 纵深防御

- StripDir/WaveformPath/ProxyPath 必须落在 DataDir；越界 403 / 空波形
- DataDir 空时放行（兼容未注入 DataDir 的单测）

### P1-SEC-2 ✅ applyAIPlan skipped 通用 reason

- `split/delete/transform failed`，细节仅写服务端日志

### P1-SW-1 ✅ CACHE_NAME → `v4.8-pwa-20260711`

### P2-FE-1 ✅ StoragePanel `mountedRef`

### 清理 ✅ 移除 v4.7 `queue_test` 调试埋点（post-fix 已确认）

## 接受现状

- D13 / B11 / 400 领域 err.Error() / api.go 大文件拆分债务

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `go test ./... -count=1` | ✅ 13 包 ok |
| `npx vitest run` | ✅（见对抗性报告） |

## 收敛判定

R1 + R2 闭合；0 P0；可 tag v4.8。
