# Agent 持续阶段开发工作流（通用）

**用途**：跨项目的主编排闭环——从现状审计到需求做完、再到验收总测。  
**复制到新项目**：整目录拷贝 `docs/agent-workflow/`，再按 [`PROJECT-OVERLAY.template.md`](./PROJECT-OVERLAY.template.md) 填一份项目覆盖层。

**免人工模式（本仓库现行）**：每个切片固定循环  
`写计划/文档 → 多 Agent 对抗(③) → 编码+测试 → 多 Agent 对抗(⑥) → 通过才 commit(⑧) → 自动下一切片`  
仅重大硬停等人。完整提示词见 [`PROMPT-M3-fix-then-M4-continuous.md`](./PROMPT-M3-fix-then-M4-continuous.md)。

| 层 | 含义 |
|---|---|
| **外环** §1–§5 | 跨阶段：审计 → 文档同步 → 阶段循环 → 下一阶段 → 验收总测 |
| **内环** §6 ①→⑧ | 每一个开发切片内部不可跳步 |
| **覆盖层** | 项目真源路径、测试命令、红线、切片 ID（见仓库根下的 `PROJECT-AGENT-OVERLAY.md`） |

**技能栈**（§8）：`codex-engineering-workflows` × Superpowers × Agent Skills。同名 TDD / 规划 / 主审查只保留 Superpowers 一套。

**提示词**：[`AGENT-PROMPT-CONTINUOUS.md`](./AGENT-PROMPT-CONTINUOUS.md)｜[`AGENT-PROMPT-PHASE.md`](./AGENT-PROMPT-PHASE.md)

---

## 0. 总览

```text
【启动】外环 1：审核文档+代码，梳理进度与问题
    → 外环 2：文档未对齐则同步并 commit；已对齐则跳过
        → 有 Bug / 未完成 / 待做阶段？
            ├─ 是 → 外环 3：阶段循环（每切片跑内环 ①→⑧）
            │         → 下一切片计划 → 审计划 → 再开发…
            │         → 直到本阶段退出条件满足
            └─ 否 → 外环 4：进入下一阶段，回到 3
                → 全部需求/计划完成？
                    └─ 是 → 外环 5：多 Agent 功能+性能（真机/端到端）总测
```

原则：外环选「做哪个阶段」；内环保证「这个切片做对」。未过内环⑥与⑧，不得宣称阶段完成。

---

## 1. 外环步骤 1 — 审核现状

**目标**：弄清现状；先不大规模开发。

1. 读覆盖层列出的真源文档（计划、状态、宪法、开放决策、规格等）
2. `git status` / `git log`；跑覆盖层规定的**基线测试命令**
3. 抽检覆盖层**红线**与文档/代码漂移
4. 并行只读 Subagent（建议 ≥3）：文档一致性｜代码/Bug｜进度与阻塞

**交付**：`docs/superpowers/reviews/YYYY-MM-DD-project-status-audit.md`  
含：进度表、问题分级（严重/高/中/低；区分已确认 vs 推测）、漂移清单、建议下一切片 ID。

**门禁**：向用户确认下一动作（修 Bug / 开切片 / 仅同步文档）。

---

## 2. 外环步骤 2 — 文档同步并 commit

1. 按审计清单更新真源文档（有触达才改）
2. **未提交的代码改动不得写入 STATUS/进度文档当「已完成」**
3. 仅文档（或审计明确纳入的极小修复）→ commit；代码债留给步骤 3
4. 已对齐则可记「跳过」并写入审计报告

---

## 3. 外环步骤 3 — 阶段循环

```text
3a. 已知 Bug/未完成 → 纳入本切片或先开 hotfix 切片
3b. 完整内环 ①→⑧（§6）
3c. 输出【下一切片】任务说明 + writing-plans 计划文档
3d. 多 Subagent 审「下一切片计划」
3e. 通过 → 新切片回到 3b
3f. 本阶段退出条件未满足 → 继续 3b–3e
```

### 内环⑥终审纬度（可按项目增删）

| 纬度 | 检查点 |
|---|---|
| 需求 | 切片验收 vs 真源/规格 |
| 模块 | 本切片改动的包/层 |
| 交叉 | 调用链、契约、相邻测试 |
| 回归 | 覆盖层规定的测试 + 必要构建 |
| 文档 | STATUS/进度是否与代码一致 |

**离开步骤 3**：本阶段退出条件满足 + 无未修严重/高 Bug + 文档已同步并 commit → 步骤 4。

---

## 4. 外环步骤 4 — 下一阶段

对照覆盖层中的阶段顺序与门禁；有未完成阶段则选定首切片并**回到步骤 3**；全部完成则进入步骤 5。  
禁止跳过硬门禁宣称后阶段完成；禁止无计划审核就开下一阶段。

---

## 5. 外环步骤 5 — 验收总测

前提：计划/需求已完成，或用户明确进入总测。

并行多 Agent（建议 ≥4），职责由覆盖层填写（功能旅程、内容/门禁、性能预算、平台专项等）。

**交付**：`docs/superpowers/reviews/YYYY-MM-DD-release-device-qa.md`  
缺陷 → hotfix 内环 ①→⑧ → 再测相关项。通过 → 更新状态为发布候选并 commit（不擅自 push，除非用户授权）。

---

## 6. 内环 ①→⑧（每个切片强制）

| 步 | 名称 | 门禁 |
|---|---|---|
| ① | 清理工作区 | 脏树已分类；基线测试结果已记 |
| ② | writing-plans | 计划文档落盘 |
| ③ | 多 Agent 审计划 | 用户/审核通过才开发 |
| ④ | 多 Subagent 并行 TDD | RED→GREEN；共享核心文件不并行改 |
| ⑤ | 测试 | 相关套件绿 |
| ⑥ | 多维交叉对抗 + 测 | 无未修严重/高 |
| ⑦ | 同步相关文档 | 进度/STATUS 必更新 |
| ⑧ | commit | 只含本切片；默认不 push |

未批准计划禁止④；⑥未通过禁止⑧。切片 ID 与硬门禁见项目覆盖层。

---

## 7. 角色分工

| 角色 | 外环 | 内环 |
|---|---|---|
| 主编排 | 1–5 决策与汇报 | 编排 ①–⑧、合并、门禁 |
| 审计 Subagent | 1、5 | ③⑥ 只读 |
| TDD Subagent | — | ④ RED-GREEN |
| 计划协助 | 3c–3d | ② 可起草，主 Agent 定稿 |

---

## 8. 技能体系

### 8.1 总规则

1. 每步/每切片先说：`使用 codex-engineering-workflows，选择与当前任务匹配的主工作流。` 并 **Read** 对应 `references/*.md`，只选一个主工作流。
2. **本文外环+内环**是项目级编排；codex 是本步工程方法——叠加，不互相替换。
3. **Superpowers**：澄清、计划、Worktree、子 Agent、TDD、调试、审查请求、验证、分支收尾。同名能力只留一套。
4. **Agent Skills**：UI/安全/性能/浏览器/文档/精简/发布等覆盖层，按需加载。
5. 复杂任务：计划获批准前不编码。

### 8.2 主工作流路由

| 场景 | 参考文件 |
|---|---|
| 审计、修 Bug、终审找缺陷 | `references/code-review-bugfix.md` |
| 向已有产品加边界清晰功能 | `references/feature-addition.md` |
| UI/组件/响应式/无障碍为主 | `references/ui-refactor.md` |
| 行为不变的精简/去重 | `references/refactor-simplify.md` |
| 从零到上线或全量发布验证 | `references/full-product.md` |
| 多信号 | 阻断 Bug → code-review-bugfix 优先；UI 作覆盖；重构等行为稳定后 |

### 8.3 Superpowers 映射

| 步骤 | Superpowers |
|---|---|
| 外环 1 | `requesting-code-review`，`dispatching-parallel-agents` |
| 外环 2 | `verification-before-completion`（核对清单） |
| 内环① | 基线测试；隔离用 `using-git-worktrees` |
| 内环② | **`writing-plans`**；范围不清加 `brainstorming` / `context-engineering` |
| 内环③ | `requesting-code-review` + `dispatching-parallel-agents` |
| 内环④ | **`test-driven-development`** + **`subagent-driven-development`** + 并行；怪 Bug 用 `systematic-debugging` |
| 内环⑤⑥ | `verification-before-completion` + `requesting-code-review` |
| 外环 5 / 收尾 | `verification-before-completion`；用户要求合并时 `finishing-a-development-branch` |

并行：仅独立任务；共享类型/状态/契约文件禁止并行修改。

### 8.4 Agent Skills 覆盖层

| 信号 | Skill |
|---|---|
| 结构化审核（外环1、内环⑥） | `code-review-and-quality` |
| 安全 | `security-and-hardening` |
| 性能 | `performance-optimization` |
| 浏览器/真机 | `browser-testing-with-devtools` |
| UI | `frontend-ui-engineering` |
| 外部库/API 事实 | `source-driven-development` |
| 文档/ADR | `documentation-and-adrs` |
| 精简（行为稳定后） | `code-simplification` |
| CI | `ci-cd-and-automation` |
| 发布 | `shipping-and-launch` |
| 接口契约 | `api-and-interface-design` |
| 可观测 | `observability-and-instrumentation` |
| 迁移 | `deprecation-and-migration` |

### 8.5 逐步速查

| 步 | 开场 |
|---|---|
| 1 | codex → code-review-bugfix；SP 审查+并行；AS code-review-and-quality |
| 2 | AS documentation-and-adrs；SP verification-before-completion |
| 内环② | codex → feature-addition 或 ui-refactor；SP writing-plans |
| 内环③⑥ | SP 审查+并行；AS code-review-and-quality |
| 内环④ | SP TDD + subagent-driven；（UI）AS frontend-ui-engineering |
| 5 | codex → full-product 验证段或 code-review-bugfix；AS 浏览器/性能/安全/发布 |

### 8.6 冲突保留

| 冲突 | 保留 |
|---|---|
| 两套 TDD / 规划 | 仅 Superpowers |
| 两套主审查 | SP `requesting-code-review` 编排 + AS `code-review-and-quality` 清单 |
| codex vs 外环 | 外环/内环步骤不删；codex 只选 references 与技能组合 |

---

## 9. 进度判断

| 信号 | 动作 |
|---|---|
| 文档漂移、进度撒谎 | 外环 2 |
| 测试红 / Bug / 功能未完成 | 外环 3 |
| 本阶段退出条件满足 | 外环 4 |
| 全阶段完成 | 外环 5 |
| 总测出缺陷 | hotfix 内环 → 再 5 |
