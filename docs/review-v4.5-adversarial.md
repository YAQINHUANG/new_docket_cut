# v4.5 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 运行时验证（测试挂死/日志风暴）  
**基线**: v4.4 累计攻击面 44 个已闭合

## 攻击面清单

### ASP-1: CACHE_NAME 更新导致旧页面 chunk 404（P1-SW-1R）— ✅ 闭合

仅 bump 常量；activate 保留最旧非当前缓存策略未改。测试断言 `v4.5-pwa-`。

### ASP-2: CountSourcesByPath UNION 重复计数（P1-PERF-1R）— ✅ 闭合

`UNION`（非 ALL）按 id 去重；`TestCountSourcesByPathUsesUnion` 强制 path==proxy_path 时 count=1。空 path 早退；查询失败仍保守跳过删除。

### ASP-3: browse 通用错误破坏前端（P1-SEC-1R）— ✅ 闭合

SourceBrowser 经 `onError` 展示通用失败，不依赖 OS 文案分支。

### ASP-4: wshub 并发测试假阳性 / 测试挂死（P1-TEST-1R）— ✅ 闭合

**运行时证据**：初版在 Unsubscribe 后对 closed channel 用 `select { case <-ch: }` 排空 → 永久读零值，`go test` 挂死（PID 39796 超时）。  
**修复**：删除排空；Publish panic 经 recover 写入 errCh 使测试失败；rounds 降至 50。  
**验证**：`TestPublishUnsubscribeConcurrent` PASS（0.39s）。

### ASP-5: barRectRef 缓存过期（P2-FE-1R）— ✅ 可接受

与 v4.4 PreviewPlayer ASP-5 同缓解（pointer capture + 短拖动）。

### ASP-6: 并发测试 drop 日志风暴（R2 新发现）— ✅ 闭合

200 rounds × 50 Publish 在无人消费时刷满 buffer=16 → 海量 `wshub: drop message` 日志（3 万+ 行）。rounds→50 后可接受。

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v4.4 | 5 | 5 |
| v4.5 | 6 | 6 |
| **累计** | **50** | **50** |

## 已知债务（本轮不修）

- D13 项目表无 `user_id`
- B11 Playwright 端到端
- P2-JOB-1 / P2-SNAP-1
- 剩余 ~70 处 `err.Error()` 500 回传（分批收敛）

## 修复验证

| 验证项 | 结果 |
|--------|------|
| `go test ./... -count=1` | ✅ 13 包 ok |
| `npx tsc -b` + `npx vitest run` | ✅ 679 测试 |
