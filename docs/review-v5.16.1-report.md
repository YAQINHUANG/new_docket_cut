# v5.16.1 验收复审报告（文档债 + 可观测性打磨）

> **脚注（2026-07-20）**：下文「下一阶段 = v5.17 resume POC」为 **v5.16.1 当时**登记。**v5.17 预研已结案（用户确认 No-Go / 跳过 POC）**，见 `AGENTS.md` V106、`CHANGELOG` `[v5.17]`、`docs/review-v5.17-report.md`。勿再按开放 resume 待办开工。

**日期**: 2026-07-20  
**范围**: 对「声称基线 v5.15.1、下一阶段 v5.16」的任务提示做事实核对；在已落地的 **v5.16** 代码上做对抗性复验 + 文档漂移修复  
**维度**: 安全 / 正确性 / 性能 / 测试覆盖 / 需求·UI 漂移

## 1. 进度事实（须纠正任务提示）

| 项 | 任务提示假设 | 工作区实际（v5.16.1 当时） |
|---|---|---|
| 当前版本 | v5.15.1 | **v5.16 已实现**（见 CHANGELOG `[v5.16]` / AGENTS V103；其后已 commit） |
| A15 关机误标 cancelled | 待修 P2 | ✅ 已修：`classifyExportErr` → `interrupted`；用户取消 `isCancelled()` 短路 |
| A16 cancel 日志 reason | 待修 P2 | ✅ 已修：`cancelExportByID(eid, reason)` → `user`/`auto` |
| WS / 查看详情 / 历史 / stalled | 留给 v5.16 勿做 | ✅ 已在 v5.16 交付 |
| 下一阶段（当时） | v5.16 | **v5.17**（resume 预研）→ **现已结案 No-Go**（V106） |

**结论**：本轮不是「从 v5.15.1 进 v5.16」，而是 **v5.16 验收复审 + 文档债收口**；版本号记 **v5.16.1**（含 1 处日志措辞修正）。

## 2. 发现清单

### P1

| ID | 维度 | 描述 | 处置 |
|---|---|---|---|
| EXP-P1-1 | 正确性 | `RunWithRetry` 已成功后晚到 `cancelCh` 仍走 cancelled → defer 删成片 | ✅ `exportTerminalOutcome`：`err==nil` 优先 `done`；单测 `TestExportTerminalOutcome*` |

### P0

无。

### P2（本轮已修）

| ID | 描述 | 处置 |
|---|---|---|
| P2-LOG-1 | 导出 goroutine 在 `isCancelled()` 分支固定打印 `cancelled by user`，auto-cancel 顶替时日志误导 | ✅ 改为 `cancelled (cancelCh closed)`；具体 reason 仍以 `cancelExportByID` 日志为准 |
| P2-DOC-1 | 需求文档仍写 4 Tab，实现为 6 Tab | ✅ requirements 修订历史 V12 + AGENTS「已完成功能」措辞 |
| P2-DOC-2 | 需求 §7 `P-07=真机验收` vs 产品线 P-07=导出体验 编号分叉未说明 | ✅ requirements V12 + P-07 行脚注 |
| P2-DOC-3 | `review-v5.15-adversarial.md` 仍标 A14–A16 未修 | ✅ 改为 v5.16 已闭合 |

### 接受现状

| ID | 描述 |
|---|---|
| P2-KEEP-1 | 后端超时仍 60min；历史不做「仅失败」筛选（规格锁定） |
| P2-KEEP-2 | resume → v5.17 | → **已结案**：预研 No-Go / 跳过 POC（V106）；§8 未获单独批准前不实现 |
| P2-KEEP-3 | 取消态「查看详情」价值有限（友好短文案）；主要服务失败态 |

## 3. 对抗性复验要点

1. **用户取消 ≠ interrupted**：`cancelCh` 关闭 → `isCancelled()` 优先 finalize `cancelled`；`classifyExportErr` 仅在非 cancelCh 路径把 `context.Canceled` 标 `interrupted`。
2. **reason 日志**：用户端点 `"user"`，新导出顶替 `"auto"`；goroutine 终态日志不再硬编码「by user」。
3. **WS 串台**：ExportPage 过滤 `phase==="export"`（既有 v5.16 闭合，本轮未改行为）。
4. **越权 cancel**：仍需鉴权 + `exportBelongsToUser`（既有）。

## 4. 测试证据

| 命令 | 结果 |
|---|---|
| `go test ./internal/api/ -short -count=1 -run ClassifyExportErr\|ExportCancel\|FinalizeExport\|ExportWs\|Shutdown` | ✅ |
| `go test ./... -short -count=1` | ✅ 全包 ok |
| `cd web && npx vitest run` | ⚠️ 全量 772 pass / 1 flake（`EditorPage` O-08 `handlePasteCrossProject`）；单独 `-t handlePasteCrossProject` ✅；与本轮改动无关 |
| `cd web && npx tsc --noEmit` | ✅ |
| API 冒烟（localhost:8080） | ✅ login；cancel 不存在 eid → **404**；exportStatus → `idle` |
| Docker 容器内日志措辞 | 需 `--build` 后才含「cancelCh closed」；功能路径沿用 v5.16 E2E（`review-v5.16-docker-e2e.md`） |

## 5. 闭环状态

- 代码：✅ 1 处日志措辞（`api.go`）
- 文档：✅ requirements V12 / AGENTS·CLAUDE V104 / CHANGELOG `[v5.16.1]` / 路线图 V45 / review-v5.15 A14–A16 / 本报告
- **可进 v5.17**：是（当时）；**现**：v5.17 预研已结案（No-Go）
- **Commit**：✅ 已合入（`68cc771` 等）；勿提交 `cookies.txt`
- **变更说明**：`v5.16.1 验收复审：取消日志措辞 + 需求 6 Tab/P-07 编号分叉文档同步`
