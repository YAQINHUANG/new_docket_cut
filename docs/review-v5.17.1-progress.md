# v5.17.1 进度梳理 + 对抗性短审

**日期**: 2026-07-20  
**HEAD 基线**: `65cb5f5`（v5.17 resume 预研结案）→ 本轮文档/UI 小修后另记 commit  
**工作流**: `codex-engineering-workflows` → code-review-bugfix；`verification-before-completion`  
**维度**: 安全 / 正确性 / 性能 / 测试覆盖 / 需求·UI 漂移

---

## 1. 进度事实（核实后）

| 项 | 结论 |
|----|------|
| 当前版本 | **v5.17** 预研结案（用户确认 **跳过 resume / No-Go**）+ 本轮 **v5.17.1** 进度梳理 |
| 已交付边界 | 至 v5.16.1 的导出体验（cancel / WS / 详情 / 历史 / stalled）完整可用；v5.17 **无** resume 业务代码 |
| 下一阶段 | ~~与 resume 无关的其他 backlog~~ → **v5.18 O-08 flake 加固已交付**；其后仍为其他 backlog；规格 §8 可选 POC 仅在长视频反馈 **且** 另行批准后评估 |
| 工作区 | 除 `cookies.txt`（勿提交）外，基线干净；本轮仅文档漂移 + 1 处 UI 文案 |

---

## 2. 对抗性短审结果

### 导出 / WS / 取消（代码）

**0 P0 / 0 P1**

| 核对项 | 结果 |
|--------|------|
| cancel 终态 `status=cancelled` | ✅ |
| 取消后短路 `RunWithRetry` | ✅ |
| `exportTerminalOutcome` 防晚到 cancel 误删 | ✅ |
| `pubExportProgress`（phase=export, source_id=0, export_id） | ✅ |
| ExportPage：`connectProgress` + 轮询退避 + stalled 二次确认 | ✅ |
| resume 业务代码泄漏 | ✅ 无（仅文档 / `seekResume` 无关命名） |

**P2（接受）**: HTTP cancel 立即回 cancelled、DB 稍后 finalize 的极短窗口；旧 `failed+error_code=cancelled` 兼容保留。

### 文档漂移

| ID | 级别 | 处置 |
|----|------|------|
| D1 `review-v5.15-progress-drift` 仍写下一阶段=resume POC | P1 | ✅ superseded 横幅 + 待做回填 |
| D2 `review-v5.16.1-report` 下一阶段/KEEP-2 | P1 | ✅ 结案注脚 |
| D3 `review-v5.16-report` 下一阶段 | P1 | ✅ 结案注脚 |
| D4 CHANGELOG `[v5.16.1]`「仍 v5.17」 | P2 | ✅ 改为「后由 v5.17 预研结案为 No-Go」 |
| agent-prompt v5.16/v5.17 | — | 顶部已有过时/结案横幅，未再催实现 |

### UI

| 项 | 结果 |
|----|------|
| ExportPage / ExportedList 与 v5.16 能力 | ✅ 一致 |
| `ExportedList`「Back to edit」英文 | P2 → ✅ 改为「回退编辑」 |
| 需求 6 Tab | ✅ V12 已对齐 |

---

## 3. 验证证据

| 命令 / 检查 | 结果 |
|-------------|------|
| `go test ./... -short -count=1` | ✅ 全包 ok（api ~55s） |
| `cd web && npx vitest run` | ✅ 773 passed / 36 files |
| `cd web && npx tsc --noEmit` | ✅ exit 0 |
| Docker health | ✅ `{"ok":true}` |
| Docker login admin/admin | ✅ |
| `GET .../projects/:id/export` | ✅ `idle`（有效项目） |
| `POST /api/exports/999999/cancel` | ✅ **404** |

---

## 4. 风险 / 已知 flake

- ~~前端偶发 `EditorPage` O-08 `handlePasteCrossProject` 全量 flake~~ → **v5.18 已加固**（见 `2026-07-20-v5.18-o08-paste-flake.md`）
- stalled 弹窗浏览器目视需真等约 10min；手机导出 Tab 建议用户抽查
- L-11 APK / 状态栏真机仍待用户工程层执行
- resume §8 可选 POC：**未获单独批准前禁止实现**

---

## 5. 闭环

- 版本：`[v5.17.1]` 进度梳理（非 resume 实现）
- 报告：本文
- Commit：用户已要求；排除 `cookies.txt`；不 push
