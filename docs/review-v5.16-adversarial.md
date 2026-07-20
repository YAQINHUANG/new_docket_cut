# v5.16 对抗性红队报告

**日期**: 2026-07-20  
**方法**: 攻击面枚举 → 对照实现 → Docker 真机复现 → 修复/登记  
**规格锁定**: stalled→取消二次确认；后端动态超时不做；历史「仅失败」筛选不做

## 攻击面清单

| # | 攻击面 | 预期风险 | 实测 | 状态 |
|---|---|---|---|---|
| A1 | 未登录 WS `/ws/progress` | 窃听进度 | 需 cookie；无 cookie 握手失败 | ✅ 闭合（既有） |
| A2 | WS 消息混淆导入/导出 | SourceLibrary 误刷 | ExportPage 过滤 `phase==="export"`；`source_id=0` | ✅ 闭合 |
| A3 | 旧客户端只认 `source_id=eid` | 进度丢 | 前端 `resolveExportIdFromMsg` 兼容 | ✅ 闭合 |
| A4 | WS 断连丢终态 | UI 假 running | 轮询兜底 + onOpen `exportStatus` 补偿 | ✅ 闭合 |
| A5 | 轮询风暴 | 弱网耗电 | 1.5→3→5→10s；进度变化重置 1.5s | ✅ 闭合 |
| A6 | 高频 progress 写库/推送 | SQLite/WS 压力 | 与 DB 同节奏 5%/10s 节流；终态必推 | ✅ 闭合 |
| A7 | `last_error` 泄露内部路径给他人 | IDOR | 仅项目导出状态/列表；归属校验既有 | ✅ 闭合 |
| A8 | 失败详情 XSS | 原文注入 DOM | React 文本节点渲染，非 `dangerouslySetInnerHTML` | ✅ 闭合 |
| A9 | stalled 一键 cancel 无确认 | 误触丢进度 | `onStalledCancelClick` 只开确认框 | ✅ 闭合 |
| A10 | stalled 硬失败 | 长导出误标 failed | 禁止；仅弹窗；继续等待重置计时 | ✅ 闭合 |
| A11 | 历史列表新建端点绕过鉴权 | 面扩大 | **不新建端点**；复用 ListExports | ✅ 闭合 |
| A12 | P-06 自动删 | 违规 | 无自动 cleanup；取消只删半成品 | ✅ 闭合 |
| A13 | 关机误标 cancelled | UX 混淆 | classify → interrupted（用户取消短路保留） | ✅ 闭合 |
| A14 | cancel 日志 reason 恒 auto | 可观测性 | `reason=user\|auto` | ✅ 闭合 |
| A15 | 动态超时偷偷改短 | 规格违约 | **未改**，仍 60min | ✅ 闭合 |
| A16 | 「仅失败」筛选偷偷上 | 规格违约 | **未做** | ✅ 闭合 |

**v5.16.1 追加**：EXP-P1-1 成片完成后晚到 cancel 误删 → `exportTerminalOutcome` 优先 done（见 `review-v5.16.1-report.md`）。

**累计闭合**: A1–A16（相对 v5.15 的 A14–A16 本轮闭合）+ EXP-P1-1

## 红队场景摘要

1. **WS/导入串台**：导入 `phase` 消息不应驱动导出进度条 → ExportPage 过滤 `phase==="export"`。
2. **假停滞失败**：10 分钟无进展不得 `setStatus("failed")` → stalled 弹窗 + 单测断言。
3. **误取消**：stalled「取消」必须再过确认框 → 断言未直接调用 `cancelExport`。
4. **真机 WS**：Docker Dial 收到 `phase=export` + `progress` + 终态 `cancelled`（见 docker-e2e）。

## Docker 复现要点

见 `docs/review-v5.16-docker-e2e.md`：

- API：export → cancel → `status=cancelled` + list 字段
- WS：running progress → cancelled 终态 payload
