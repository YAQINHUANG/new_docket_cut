# v4.6 对抗性审查报告

**审查日期**: 2026-07-11  
**审查方法**: 对 R1 修复项做红队推演 + 静态/单测验证  
**基线**: v4.5 累计攻击面 50 个已闭合

## 攻击面清单

### ASP-1: 批量替换误改 400 领域错误（P1-SEC-1R）— ✅ 闭合

扫描确认仅 `c.JSON(400, gin.H{"error": err.Error()})` 保留（约 22 处）；500 路径全部走 `logInternalError` 或固定通用文案。  
`TestNoInternalServerErrorLeaksErrError` 静态正则防回归。

### ASP-2: 前端依赖旧 500 文案分支（P1-SEC-1R）— ✅ 闭合

前端错误展示走通用 toast/`lastError`，不解析 OS/SQL 文案；`"internal error"` 与既有 `logInternalError` 调用点一致。

### ASP-3: importBatch `"create failed"` 破坏路径定位（P1-SEC-2R）— ✅ 可接受

results 仍含 `path` 字段；服务端 `log.Printf` 保留完整 err。前端可按 path 提示失败项，无需内部 SQL。

### ASP-4: strip 归属校验绕过（P1-SEC-3R）— ✅ 闭合

`projectBelongsToUser` 在 GetSource 之前；`TestWriteHandlersProjectOwnership/strip` 对 pid=99999 断言 404。  
既有 `src.ProjectID != pid` 仍防跨项目源 IDOR。

### ASP-5: CACHE_NAME bump 旧 chunk 404（P1-SW-1R）— ✅ 闭合

仅 bump 常量；activate 保留最旧非当前缓存策略未改。测试断言 `v4.6-pwa-` 且不得为 v4.5/v2.9。

### ASP-6: wsOriginPatterns 注释误导运维放宽 Origin（P2-DOC-1R）— ✅ 闭合

注释与实现一致：空列表不回退 `["*"]`。代码路径未改行为。

### ASP-7: `logInternalError("api", err)` 上下文过粗（可观测性）— ✅ 可接受

部分调用仍用通用 `"api"` context；关键路径已用更具体标签（`strip get source` / `save upload` / `create upload source`）。后续可按需细化，非安全回归。

## 累计攻击面统计

| 轮次 | 新增 | 已闭合 |
|------|------|--------|
| v4.5 | 6 | 6 |
| v4.6 | 7 | 7 |
| **累计** | **57** | **57** |

## 已知债务（本轮不修）

- D13 项目表无 `user_id`
- B11 Playwright 端到端
- P2-JOB-1 / P2-SNAP-1
- 400 `err.Error()` 领域错误（有意保留）

## 修复验证

| 验证项 | 结果 |
|--------|------|
| `go test ./internal/api -count=1 -run "TestLogInternalError\|TestNoInternalServerError\|TestWriteHandlersProjectOwnership/strip"` | ✅（运行时证据） |
| `go test ./... -count=1` | ✅ 13 包 ok |
| `npx tsc -b` + `npx vitest run` | ✅ |
