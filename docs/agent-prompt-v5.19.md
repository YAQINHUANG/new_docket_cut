# Agent 任务：new_docket_cut v5.19 — 持续审查第 25 轮（4 维度对抗性深度复审）

工作区：`E:\Qin\ai\new_docket_cut`
语言：中文注释 / 中文用户文案 / 中文 commit message
**agent-workflow**：`using-agent-skills` 阶段路由 + `codex-engineering-workflows` → **audit**（4 维度并行审核，方法论见 `docs/superpowers/audit-checklist.md`）
Subagent 模型：**优先 `cursor-grok-4.5-high-fast`**；失败回退 `composer-2.5-fast`。

宣告：`使用 codex-engineering-workflows → audit；叠加 TDD + verification-before-completion。`

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\huang\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\huang\.agents\skills\codex-engineering-workflows\SKILL.md` + `references/audit.md`（若存在）
3. `C:\Users\huang\.claude\skills\test-driven-development\SKILL.md`
4. Superpowers `verification-before-completion`
5. 方法论清单：`docs/superpowers/audit-checklist.md`（4 维度 22 项 checklist + P0 分级策略）
6. 基线：`AGENTS.md` V108 / CHANGELOG `[v5.18]` / `docs/review-v5.18-report.md` / `docs/review-v5.17.1-progress.md`

**勿** 把 `docs/agent-prompt-v5.18.md` 当执行清单（已结案）。
**勿** 把 v5.17 resume 预研当未完成项（用户已确认 No-Go / 跳过 POC）。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.18**（HEAD `cd5b5b7`，O-08 flake 加固已交付） |
| 本轮 | **v5.19** 持续审查第 25 轮（继 v3.0–v5.4 第 1–24 轮后；v5.5–v5.18 为功能/导出专题） |
| 禁止 | resume POC、动态超时、历史「仅失败」筛选、削弱 P-06、L-11 APK 真机构建、提交 `cookies.txt` |
| 工作区 | 应仅 `cookies.txt` 未跟踪；若发现有其他未提交改动先停下来澄清 |

---

## 2. 审核范围与重心

### 2.1 重心（最近未深度复审的模块）

| 模块 | 上次深度审核 | 文件位置 |
|------|-------------|----------|
| L-05 AI 学习剪辑策略 | v3.x 持续审查 | `internal/ai/ai.go` |
| L-06 AI 策略计划生成 | v3.x 持续审查 | `internal/llm/llm.go`、`internal/api/api.go` AI plan handlers |
| L-07 AI 操作日志 | v3.x 持续审查 | `internal/api/api.go` action handlers + `ActionSummaryPanel.tsx` |
| 关键帧动画 | 切片 20 实现后未深度复审 | `internal/media/export_keyframe*.go`、`web/src/keyframeMath.ts` |
| 标记点 markers | 切片 18 实现后未深度复审 | `internal/api/api.go` marker handlers |
| 时间线编辑核心 | v3.x 持续审查 | `internal/timeline/*.go`、`web/src/timelineMath.ts`、`Timeline.tsx` |

### 2.2 必须复核（最近 v5.14–v5.18 改动）

- v5.15 export cancel MVP（`exportCancelChs` map + `classifyExportErr` + `finalizeExportState`）
- v5.15.1 cancel 终态 `cancelled` + retry_count 短路
- v5.16 WS `pubExportProgress` + ExportPage `connectProgress` + stalled 二次确认
- v5.16.1 `exportTerminalOutcome` 防晚到 cancel 误删
- v5.18 `handlePasteCrossProject` 空 hash 回退

### 2.3 不在本轮范围

- resume / 规格 §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选（v5.16 规格锁定不做）
- L-11 APK 真机构建（依赖用户本机 JDK/Android Studio）
- 任何需求文档/UI 原型图变更（本轮纯审核 + 修复）

---

## 3. 审核契约（对照 `audit-checklist.md` §2）

### 3.1 4 维度并行（每个维度 1 个 search subagent）

| 维度 | 重心 | 输出 |
|------|------|------|
| 安全 | 路径穿越 / 密钥泄露 / CSRF / SQL 注入 / 权限边界 | `docs/review-v5.19-adversarial-security.md` |
| 正确性 | 错误处理一致性 / 孤儿状态 / 竞态 / 边界条件 / 资源泄漏 / panic 兜底 | `docs/review-v5.19-adversarial-correctness.md` |
| 性能 | 主线程阻塞 / 内存泄漏 / React 重渲染 / 缓存策略 | `docs/review-v5.19-adversarial-performance.md` |
| 测试覆盖 | 边界盲区 / mock 假阳性 / 断言强度 / 未覆盖路径 | `docs/review-v5.19-adversarial-test-coverage.md` |

### 3.2 汇总去重与分级（`audit-checklist.md` §3）

- 同一问题被多维度标记时合并为单条；标注涉及维度
- P0 分级策略：
  - P0 且 < 20 行 → 就地修复，阻塞 tag
  - P0 且 ≥ 20 行或需架构改动 → defer 到 v5.20，tag 说明中标注
  - 修复引入新 P1/P2 → 不阻塞 tag，登记到 v5.20

### 3.3 修复策略

- **所有 P0 / P1 必须在 tag 前修复**
- P2 中可快速修复（< 10 行、无架构改动）→ 就地修复
- P2 中需架构改动或大改 → defer 到 v5.20，登记到 `docs/review-v5.19-report.md` §6
- 每个 P1 修复配套一个回归测试（命名 `TestXxxRegression` 或注释标 `P1-N`）

---

## 4. 实施顺序（TDD）

1. **RED-GREEN-REFACTOR**：每个修复先写失败测试再实现
2. **顺序**：
   1. 并行 4 维度审核（subagent 各自输出报告）
   2. 汇总去重 + 分级
   3. 修 P0 → 修 P1 → 修可快速修复 P2
   4. 每个修复配套回归测试
   5. 文档同步（CHANGELOG `[v5.19]` / AGENTS V109 / CLAUDE V109 / 路线图 V50）
   6. 全量验证：`go test ./...` + `cd web && npx vitest run` + `npx tsc --noEmit` + `npx vite build`
   7. Docker 真机冒烟：`new_docket_cut-app-1` 容器 health + login admin/admin + projects 列表 + `POST /api/exports/999999/cancel` 404
3. **可验收且全绿后可 commit**（用户未禁止时）；排除 `cookies.txt`；不 push

---

## 5. 非目标

- resume / §8 POC
- 导出动态超时 / 历史「仅失败」筛选
- 削弱 P-06
- L-11 APK 真机构建
- 需求文档/UI 原型图变更
- 无关大重构
- 提交 `cookies.txt`

---

## 6. 完成报告结构

1. 主工作流 + 理由
2. 范围（做/不做）
3. 4 维度审核结果（P0/P1/P2 数量 + 修复明细）
4. 文件路径（审核报告 + 修复代码 + 测试 + 文档同步）
5. 验证命令与结果（go test / vitest / tsc / build / Docker smoke）
6. commit hash 或未 commit
7. v5.20 待办（defer 项）+ 用户下一步一句话建议

---

## 7. 验收标准

1. `docs/review-v5.19-report.md` 主报告 + 4 份分维度 adversarial 报告齐全
2. 所有 P0/P1 已修复并配套回归测试
3. `go test ./...` 13 包全绿
4. `cd web && npx vitest run` 全绿（基线 774 测试 + 新增回归测试）
5. `cd web && npx tsc --noEmit` 零错误
6. `cd web && npx vite build` 成功
7. Docker 容器 `new_docket_cut-app-1` health + login + projects + export cancel 404 冒烟全 PASS
8. CHANGELOG `[v5.19]` / AGENTS V109 / CLAUDE V109 / 路线图 V50 版本号一致
9. 真机测试通过（Docker 冒烟 + 浏览器抽查关键路径）
