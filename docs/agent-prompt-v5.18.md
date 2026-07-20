# Agent 任务：new_docket_cut v5.18 — O-08 跨项目粘贴 flake 加固

工作区：`E:\Qin\ai\new_docket_cut`  
语言：中文注释 / 中文用户文案 / 中文 commit message  
**agent-workflow**：`using-agent-skills` 阶段路由 + `codex-engineering-workflows` → **code-review-bugfix**（`references/code-review-bugfix.md`）  
Subagent 模型：**优先 `cursor-grok-4.5-high-fast`**；失败回退 `composer-2.5-fast`。

宣告：`使用 codex-engineering-workflows → code-review-bugfix；叠加 TDD + verification-before-completion。`

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\huang\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\huang\.agents\skills\codex-engineering-workflows\SKILL.md` + `references/code-review-bugfix.md`
3. `C:\Users\huang\.claude\skills\test-driven-development\SKILL.md`
4. Superpowers `verification-before-completion`
5. 规格：`docs/superpowers/plans/2026-07-20-v5.18-o08-paste-flake.md`
6. 基线：`AGENTS.md` V107 / CHANGELOG `[v5.17.1]` / `docs/review-v5.17.1-progress.md`

**勿**把 `docs/agent-prompt-v5.17.md` 当执行清单（resume 已结案）。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 版本 | **v5.17.1**（resume No-Go 结案） |
| 本轮 | **v5.18** O-08 flake 加固 |
| 禁止 | resume POC、动态超时、仅失败筛选、削弱 P-06 |

---

## 2. 修复契约（对照规格 §3）

| ID | 做 | 验收 |
|----|----|------|
| P0-1 | 测试：剪切前等 `timelineProps.sources` 含 `quick_hash` | 消除「sources 未就绪」竞态 |
| P0-2 | `handlePasteCrossProject`：空 hash 时按 `sourceId` 从 `sources` 回退解析 | 迟到 sources 仍可粘贴 |
| P0-3 | 回归测试覆盖「剪切时无 hash → 粘贴时 sources 已有 hash」 | 锁定 P0-2 |
| DOC | CHANGELOG/AGENTS/CLAUDE/路线图 | 版本一致 |

---

## 3. 实施顺序（TDD）

1. RED：写/改测试复现 flake 路径  
2. GREEN：最小实现 P0-2 + 测试等待 P0-1  
3. 验证：vitest EditorPage + 全量、tsc、Docker health/login  
4. 文档同步；**勿提交 cookies.txt**  
5. 可验收且全绿后可 commit（用户未禁止时）

---

## 4. 非目标

- resume / §8 POC  
- 导出动态超时 / 历史「仅失败」  
- L-11 APK 真机构建  
- 无关重构  

---

## 5. 完成报告结构

1. 主工作流 + 理由  
2. 范围（做/不做）  
3. 文件路径  
4. 验证命令与结果  
5. commit hash 或未 commit  
6. 用户下一步一句话建议  
