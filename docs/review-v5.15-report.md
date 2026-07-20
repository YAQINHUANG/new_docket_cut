# v5.15 / v5.15.1 对抗性审核报告

**日期**: 2026-07-20  
**范围**: P-07 导出任务取消与失败恢复 MVP（v5.15）及本轮对抗性修复（v5.15.1）  
**维度**: 安全 / 正确性 / 性能 / 测试覆盖 / 文档·UI 一致性 / 需求·原型 drift

## 1. 进度结论

| 项 | 状态 |
|---|---|
| 当前版本 | **v5.15.1**（在 v5.15 MVP `0da4b7a` 之上对抗性修复） |
| v5.15 MVP（V101） | ✅ 已交付：DB 五字段、cancel 端点、错误分类、progress 节流、RecoverStaleStatus、前端取消 UI、自动取消旧导出 |
| 是否跑偏（需求） | **未跑偏**。对齐需求 F-14（导出失败重试）与 v5.14 规格 §11.1 MVP；不引入 resume（符合推迟项） |
| 是否跑偏（UI/原型） | **基本未跑偏**。仓库无独立 UI 原型图文件；对照需求 §9 失败态表 + v5.14 R2 ASCII 意图 + 既有 ExportPage/6 Tab 布局：取消按钮、确认弹窗、cancelled 橙色态、友好错误文案均一致。轻微偏差见 P2 |
| 下一阶段 | **v5.16**（见 v5.14 §11.2）：WS 推送完善 + 动态超时 + 导出历史列表 UI；resume POC 仍属 v5.17 |

## 2. 发现清单

### P0（阻塞）

无。本轮未发现可导致越权、数据丢失或服务崩溃的 P0。

### P1（已修复 → v5.15.1）

| ID | 维度 | 描述 | 处置 |
|---|---|---|---|
| P1-1 | 正确性/UI | 用户取消后 `finalizeExportState` 写入 `status=failed` + `error_code=cancelled`，前端橙色「导出已取消」分支不触发 | ✅ 改为 `status=cancelled` |
| P1-2 | 正确性 | 取消后仍走 `RunWithRetry(3)`，可能重启 ffmpeg，取消体验失效/变慢 | ✅ 取消感知 sleep + 入口 `isCancelled` 短路 |
| P1-3 | 正确性 | `UpdateExportRetryCount` 从未调用，「第 N 次重试中…」永远不出现 | ✅ 第 2 次及以后执行时持久化并同步内存 `RetryCount` |
| P1-4 | 正确性 | `runFFmpegWithProgress` 中 `select` 内裸 `break` 只跳出 select 不跳出 for | ✅ 标签 `break scanLoop` |
| P1-5 | 前端兼容 | 旧后端可能仍返回 failed+cancelled | ✅ 前端将 `failed && error_code===cancelled` 视为 cancelled |

### P2（接受现状 / 登记 v5.16）

| ID | 描述 | 处置 |
|---|---|---|
| P2-1 | 规格 R3「查看详情」展开 `last_error` 原文未实现 | 接受；友好文案已足够，列入 v5.16 导出历史 UI |
| P2-2 | CHANGELOG 写「toast 提示」但 UI 用状态区展示 | 文档措辞可忽略；行为正确 |
| P2-3 | `UpdateExportResult` 注释称 file 空则保持，实现会写成空串 | 接受；running 记录本就无 file |
| P2-4 | v5.15 规格 P1「WS 推送进度」未做（CHANGELOG 已标明推迟） | 明确为 v5.16 P0 |
| P2-5 | ~~Docker Desktop 本机不可用~~ → **已恢复**；本轮 Docker E2E 含真实 cancel→cancelled | 见 `review-v5.15-docker-e2e.md` |
| P2-6 | 关机 `jobContext` 取消可能 `error_code=cancelled`（非 interrupted） | 登记 v5.16 |
| P2-7 | `cancelExportByID` 日志 `auto-cancel` 恒 true | 登记 v5.16 |


## 3. 需求 / UI drift 检查

| 对照源 | 结论 |
|---|---|
| `requirements.md` F-14 导出与重试 | 自动 3 次重试 + 手动重试 + 降参重试保留；取消为 v5.14/v5.15 增强，不冲突 |
| `requirements.md` §9 异常表「导出失败」 | 友好文案 + 重试入口齐全；cancelled 独立态为增强 |
| `requirements.md` P-06 | 未引入自动删除；导出取消只删半成品 mp4，符合预期 |
| O-05 修剪手柄 | 仍按用户要求移除，未回潮 |
| EditorPage 6 Tab（剪辑/移动/属性/AI/素材/导出） | 未改布局；导出 Tab 内新增取消控件符合意图 |
| 独立原型图 | **仓库内未找到** `.trae`/docs 下 png/fig 原型；以需求文档 + 既有组件为真源 |

## 4. 测试证据

| 命令 | 结果 |
|---|---|
| `go test ./... -short` | ✅ 全绿（含新增 `TestFinalizeExportStateCancelledStatus`） |
| `cd web && npx vitest run` | ✅ 761+（ExportPage 35 含兼容用例） |
| `npx tsc --noEmit` / `npm run build` | ✅ |
| 真机 API E2E（本地 server :8080） | ✅ 登录→建项目→导入 media/1.mp4→append→export→cancel→**status=cancelled**→删项目；前端 `/` 200 |

## 5. 闭环状态

- 代码修复：✅ v5.15.1  
- 审核文档：本文件 + `docs/review-v5.15-adversarial.md`  
- 文档同步：CHANGELOG / AGENTS V102 / CLAUDE / manual-test-guide §11  
- 下一阶段提示词：交付物见对话最终回复  
