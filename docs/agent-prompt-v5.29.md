# Agent 任务：new_docket_cut v5.29 — v5.28 P2 defer 收尾 + 5 维度对抗审核 + 真机测试

工作区：`E:\Qin\ai\new_docket_cut`
语言：中文注释 / 中文用户文案 / 中文 commit message
**agent-workflow**：先读 `using-agent-skills`，再启用 **`codex-engineering-workflows`** → 主工作流 **`code-review-bugfix`**（6 阶段）
Subagent 模型：**优先 `cursor-grok-4.5-high-fast`**；失败回退 `composer-2.5-fast` / `inherit`。

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\huang\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\huang\.agents\skills\codex-engineering-workflows\SKILL.md`
3. `C:\Users\huang\.agents\skills\codex-engineering-workflows\references\code-review-bugfix.md`（**主工作流**）
4. `C:\Users\huang\.claude\skills\test-driven-development\SKILL.md`（RED→GREEN→REFACTOR）
5. 方法论：`docs/superpowers/audit-checklist.md`
6. 基线：`AGENTS.md` V122 / `CHANGELOG.md` `[v5.28.1]` / `docs/review-v5.28.1-report.md`
7. defer 清单（**以分维度报告为准**）：
   - `docs/review-v5.28-report.md` §9（v5.28.1 已勘误）
   - `docs/review-v5.28-adversarial-test-coverage.md`
   - `docs/review-v5.28-adversarial-correctness.md`
8. 下一阶段草稿：`docs/superpowers/specs/2026-07-22-v5.28-next-phase.md`（**本轮执行方向 B**）

**勿** 重新审核 v5.20–v5.28 已闭合的 P0/P1。
**勿** 提交 `cookies.txt` / `docs/test-results-*.txt`。
**勿** push；**勿** 向 5555 推 APK；**勿** 改动 tag `v2.1`（仍指向 v5.27）。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.28.1**（HEAD 在 v5.28 `44eb1b5` 之上文档勘误提交） |
| 本轮 | **v5.29** — 方向 B：v5.28 登记的 P2 defer 收尾 |
| Vitest 基线 | **784**（勿再写 785） |
| Go 测试 | 必须 `go test -tags test ./... -short` |
| 禁止 | resume POC、动态超时、仅失败筛选、削弱 P-06、L-11 APK 真机构建执行 |
| Git | 仅在用户要求或本提示词明确要求时 commit；不 push |

---

## 2. 范围（必须做）

### 2.1 P2 闭合（来自 §9，ID 已勘误）

| ID | 文件 | 任务 | 建议处置 |
|----|------|------|----------|
| **P2-V28-TC-1** | `internal/api/ai_plan_shutdown_test.go` | `TestBlockCommentStateMachineStringLiteral` 追加「代码 + 行内块注释」场景 6–8；断言当前状态机**误跳过整行**行为并标注已知限制（与场景 5 同级） | 必做测试 |
| **P2-V28-TC-2** | 同上 | 覆盖空字符串、纯注释函数体、未闭合块注释等基本边界（期望 `(0,0)` 等） | 必做测试 |
| **P2-V28-TC-3** | `web/src/pwa.test.ts`（+ 若需改策略则 `sw.js` 注释） | `allowedPrefixes` 膨胀：实现「最近 N 个版本」上限或自动清理，并补测试防回归 | 必做 |
| **P2-V28-DOC-2** | `ai_plan_shutdown_test.go` 注释 | 限制注释归因含糊 | **可接受现状**；仅当改动 <5 行且不伤语义时微调，否则标记 N/A |

### 2.2 工作流阶段（强制）

按 `code-review-bugfix`：

1. **确定范围** — 只改上表文件；跑基线测试
2. **结构化审核** — 5 维度对抗审核本轮 diff（可并行 subagent）
3. **分级问题** — 新 P0/P1 必须本轮修；新 P2 可 defer v5.30+
4. **系统化调试** — 失败测试先稳定复现
5. **回归修复 TDD** — RED（先加失败测试）→ GREEN → REFACTOR
6. **重新审核** — 全量验证 + 真机冒烟后再宣称完成

### 2.3 文档同步（本轮结束时）

- PWA：若改 `sw.js` `CACHE_NAME`，同步 `pwa.test.ts` `allowedPrefixes`
- `CHANGELOG.md` `[v5.29]`
- `AGENTS.md` / `CLAUDE.md` 新 V 条
- 路线图 `docs/superpowers/plans/README.md` 新 V 行
- 主报告 `docs/review-v5.29-report.md` + 5 份 `docs/review-v5.29-adversarial-*.md`

### 2.4 真机测试（强制，完成后）

Docker 已起时：

```text
1. POST /api/login → 200
2. POST /api/projects → 201
3. POST .../ai-plans/generate → 202
4. GET  .../ai-plans/:id/status → 200 + Cache-Control: no-store...
5. POST /api/storage/cleanup-ai-plans → 200（可跑 2 次）
6. POST /api/exports/999999/cancel → 404
7. （可选）bash scripts/verify_no_test_helpers_in_prod.sh 或 Windows 等价 go list 检查
8. 删除测试项目
```

浏览器抽查（有素材时）：剪辑 Tab 打开 → PWA CACHE_NAME 含本轮前缀；无 clips 时标注 BLOCKED 原因，勿谎报 PASS。

---

## 3. 非目标

- 方向 A 真机性能基线（需用户素材 + 鸿蒙）— **本轮不做**
- 方向 C 鸿蒙端到端验收 — **本轮不做**
- 方向 D L-11 APK 构建执行 — **本轮不做**
- 方向 E 全站 UX 英文扫尾 — **本轮不做**
- resume / 动态超时 / 仅失败筛选
- 提交 cookies / test-results 日志
- push / 移动 tag v2.1

---

## 4. 验收标准

- [ ] TC-1 / TC-2 / TC-3 已处理（测试或明确 N/A 理由写入主报告）
- [ ] DOC-2 处置写明（N/A 或微调）
- [ ] `go test -tags test ./... -short` 全绿
- [ ] `cd web && npx vitest run` 全绿（≥784；若新增前端测试则更新计数）
- [ ] `npx tsc --noEmit` 零错误
- [ ] Docker 真机冒烟 PASS
- [ ] 5 维度对抗审核 0 未修 P0/P1
- [ ] CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告已同步
- [ ] 用户要求时已 commit（不含 cookies.txt）

---

## 5. 完成报告模板

完成后输出：`docs/review-v5.29-report.md`，含：闭合项表、测试命令与结果、冒烟结果、新发现 P2、非目标、文件清单、闭环声明。

**下一阶段建议**：若用户仍未提供真机素材，可继续方向 B 残余 / 小 UX；若素材就绪，切方向 A 或 C（另开提示词，主工作流可改为 `feature-addition` 或验收向 `code-review-bugfix`）。
