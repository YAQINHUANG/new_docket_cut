# v5.16 对抗性审核报告

**日期**: 2026-07-20  
**范围**: P-07 导出体验增强（WS 进度 / 查看详情 / 历史列表 / stalled 可交互）  
**规格**: `docs/superpowers/plans/2026-07-20-v5.16-export-ws-history.md`（用户已批准）  
**维度**: 安全 / 正确性 / 性能 / 测试覆盖 / 文档·UI 一致性

## 1. 进度结论

| 项 | 状态 |
|---|---|
| 当前版本 | **v5.16**（基于 v5.15.1） |
| P0-1 WS 导出进度 | ✅ `pubExportProgress` + ExportPage `connectProgress` + 轮询 1.5→3→5→10s |
| P0-2 查看详情 | ✅ `exportStatus.last_error` + 失败态「查看详情」 |
| P0-3 历史列表 | ✅ `ExportedList` / `ExportRecord` 展示 status/error_code/finished_at/progress |
| P0-4 stalled | ✅ 可交互弹窗；取消→二次确认；禁止 10 分钟硬失败 |
| 锁定决定 | ✅ 动态超时不做（仍 60min）；历史「仅失败」筛选不做 |
| 下一阶段（当时） | **v5.17**：resume 预研（按需）→ **现已结案 No-Go / 跳过 POC**（见 `review-v5.17-report.md` / AGENTS V106）；并发多导出 UI 仍非目标 |

## 2. 发现清单

### P0（阻塞）

无。

### P1（本轮已交付 / 已闭合）

| ID | 维度 | 描述 | 处置 |
|---|---|---|---|
| P1-A15 | 正确性 | 关机 `jobContext` 取消误标 `cancelled` | ✅ `classifyExportErr`：`context.Canceled` / `signal: terminated` → **interrupted**；用户取消仍由 `isCancelled()` 短路为 cancelled |
| P1-A16 | 可观测性 | cancel 日志无法区分用户/自动 | ✅ `cancelExportByID(eid, reason)`：`reason=user\|auto` 结构化日志 |
| P1-TEST-FLAKE | 测试 | 全量 vitest 下 StoragePanel disabled 点击 flake | ✅ 补 `waitFor(...).not.toBeDisabled()` + 等弹窗关闭 |

### P2（接受 / 登记后续）

| ID | 描述 | 处置 |
|---|---|---|
| P2-1 | 取消态 `last_error` 常为友好短文案（非 ffmpeg stderr） | 接受；「查看详情」主要服务失败态 |
| P2-2 | 后端超时仍固定 60min（规格锁定不做动态超时） | 接受；与批准规格一致 |
| P2-3 | 浏览器目视 stalled 弹窗依赖 10min 真等，自动化用 fake timers | 接受；单元测试覆盖路径 |
| P2-4 | `truncateErr` 按字节截断可能切坏 UTF-8 | 接受现状（v5.15 起）；仅展示用 |

## 3. 需求 / UI drift

| 对照 | 结论 |
|---|---|
| v5.14 §11.2 / v5.16 规格 | 对齐；resume 仍推迟 |
| P-06 | 未引入自动删除；取消仅删半成品 mp4 |
| stalled→取消二次确认 | 代码 `onStalledCancelClick` → `setConfirmCancel(true)`，不直接 `cancelExport` |
| 6 Tab 布局 | 未改；导出 Tab 内增强 |

## 4. 测试证据

| 命令 | 结果 |
|---|---|
| `go test ./... -short -count=1` | ✅ |
| `cd web && npx vitest run` | ✅（含 ExportPage/ExportedList v5.16 + StoragePanel flake 加固） |
| `npx tsc --noEmit` / `npm run build` | ✅ |
| Docker API E2E cancel→cancelled + list 字段 | ✅ `docs/review-v5.16-docker-e2e.md` |
| Docker WS E2E phase=export + progress | ✅ 同上 |

## 5. 闭环状态

- 代码：✅  
- 审核：本文件 + `docs/review-v5.16-adversarial.md`  
- Docker E2E：`docs/review-v5.16-docker-e2e.md` + manual §12  
- 文档：CHANGELOG `[v5.16]` + AGENTS/CLAUDE V103 + 路线图  
- **Commit：未执行**（待用户确认；勿提交 `cookies.txt`）
