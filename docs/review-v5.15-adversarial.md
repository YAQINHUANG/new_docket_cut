# v5.15 对抗性红队报告（含 v5.15.1 闭合）

**日期**: 2026-07-20  
**方法**: 攻击面枚举 → 对照实现 → 真机复现 → 修复/登记

## 攻击面清单

| # | 攻击面 | 预期风险 | 实测 | 状态 |
|---|---|---|---|---|
| A1 | 未登录调用 `POST /exports/:eid/cancel` | 越权取消 | 路由在 `authed` 组；无 cookie → 401 | ✅ 闭合 |
| A2 | 枚举他人 eid 取消 | IDOR | `exportBelongsToUser`；不存在 → 404 | ✅ 闭合 |
| A3 | 重复 cancel / 并发 cancel | panic close | 幂等 `select{case <-ch: default: close}` | ✅ 闭合 |
| A4 | cancel 后 RunWithRetry 重启 ffmpeg | 取消失效 | **v5.15 复现** → v5.15.1 取消短路 | ✅ 已修 |
| A5 | 取消终态写 failed | UI 误报「导出失败」 | **v5.15 复现** → status=cancelled | ✅ 已修 |
| A6 | auto-cancel 旧导出覆盖新状态 | 新导出状态被冲掉 | ExportID guard + 测试 | ✅ 闭合 |
| A7 | 半成品 mp4 残留占盘 | 配额压力 | defer `os.Remove(out)` + cancel 终止 | ✅ 闭合 |
| A8 | progress 高频写 DB | SQLite 争用 | 5%/10s 节流 | ✅ 闭合 |
| A9 | 服务崩溃 running 残留 | 假 running | RecoverStaleStatus → interrupted | ✅ 闭合 |
| A10 | 刷新丢终态 | 用户不知上次结果 | GetLastExport 恢复 | ✅ 闭合 |
| A11 | retry_count 永不增长 | 重试文案虚设 | **v5.15 复现** → UpdateExportRetryCount | ✅ 已修 |
| A12 | select 内 break 无效 | 取消扫描延迟 | 标签 break | ✅ 已修 |
| A13 | P-06 自动删 | 违规删用户文件 | 无自动 cleanup 路径 | ✅ 闭合 |
| A14 | WS 进度为主（规格 R7） | 轮询浪费/弱网 | 仍轮询；登记 v5.16 | ✅ v5.16 已交付 |
| A15 | 关机 jobContext 取消误标 cancelled | 前端当成用户取消 | classify→interrupted；用户取消 isCancelled 短路 | ✅ v5.16 已修 |
| A16 | cancel 日志 auto-cancel 恒 true | 可观测性混淆 | `cancelExportByID(eid, reason)` → `reason=user\|auto` | ✅ v5.16 已修 |

**累计闭合攻击面**: A1–A16（A14–A16 在 v5.16 闭合；见 `docs/review-v5.16-adversarial.md`）

### 2026-07-20 复验（Docker）

- 未登录 cancel → **401**；不存在 eid → **404**
- 真实导出 `export_id=32` → cancel → GET status=`cancelled` + `error_code=cancelled` **PASS**
- 后端短审：[后端对抗性短审](4a2401ad-ad7f-4714-8ddc-f2c267d66b02)；UI 漂移短审：[前端UI漂移短审](77668f1a-a9b9-42f1-91ec-d2706b3924f5)


## 红队场景摘要

1. **假取消**：用户点取消后仍听到/看到编码继续 → 根因 A4；修复后 E2E 在 cancel 后 500ms 内轮询到 `cancelled`。
2. **假失败**：取消后红字「导出失败」→ 根因 A5；修复后返回 `status=cancelled`，前端橙色态。
3. **重试幽灵**：失败重试时 UI 无「第 N 次」→ 根因 A11；已接线 DB/内存。
4. **越权探测**：`/api/exports/999999/cancel` → 404，不区分细节。

## 真机复现命令（可复现）

```powershell
# 仓库根目录，先启动: .\bin\server.exe
$base = "http://localhost:8080"
$session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
Invoke-RestMethod "$base/api/login" -Method POST -ContentType "application/json" `
  -Body '{"username":"admin","password":"admin"}' -WebSession $session | Out-Null
# … import → append → POST export → POST cancel → GET export
# 期望: status=cancelled, error_code=cancelled
```

详见 `docs/manual-test-guide.md` §11。
