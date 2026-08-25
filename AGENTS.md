# AGENTS.md

本文件是 Local Codex 的短执行入口，只保留稳定规则和导航。

当前状态：

[`docs/PROJECT-STATUS.md`](docs/PROJECT-STATUS.md)

完整流程：

[`docs/AI-ENGINEERING-WORKFLOW.md`](docs/AI-ENGINEERING-WORKFLOW.md)

项目红线：

[`docs/PROJECT-AGENT-OVERLAY.md`](docs/PROJECT-AGENT-OVERLAY.md)

网页技术委员会与浏览器中继：

[`docs/AI-BROWSER-RELAY.md`](docs/AI-BROWSER-RELAY.md)

不要在本文件维护版本历史、测试数量或阶段流水账。它们分别属于状态文档、测试输出和正式报告。

## 0. 文档职责与基本约定

- `AGENTS.md`：Local Codex 的入口、职责、门禁、工作模式和停止规则。
- `docs/AI-ENGINEERING-WORKFLOW.md`：唯一现行完整 AI 工程流程。
- `docs/PROJECT-STATUS.md`：唯一动态项目状态入口。
- `docs/PROJECT-AGENT-OVERLAY.md`：new_docket_cut 特有的长期项目红线。
- `docs/AI-BROWSER-RELAY.md`：Web A/可选 Web B 的网页交接、会话合同、本地中继状态和 fail-closed 协议。
- `CLAUDE.md`：兼容入口，不独立维护流程、状态、测试数量或版本历史。
- `docs/agent-workflow/`：历史流程和历史提示词，仅用于追溯。
- 回复、代码注释、用户可见文案和 commit 说明使用简体中文；代码标识符、API、协议字段、命令和必要技术标识保留英文；文件统一使用 UTF-8。
- 正式 Markdown 文档在标题后维护精简修订历史，最多保留 10 条单独版本；本文件例外。

## 1. 开始任务

先执行：

~~~powershell
git status --short
git branch --show-current
git rev-parse HEAD
git remote -v
~~~

远程事实可能变化时执行：

~~~powershell
git fetch origin
~~~

GitHub `YAQINHUANG/new_docket_cut` 是跨 Agent 的唯一代码事实源。未 commit、未 push 的本地变更必须标记为 WIP，不能当作已交接事实。开始任务后不得只依赖旧提示词或历史报告。

涉及治理分支、RC 或最终集成时，必须在 fetch 后比较默认分支与治理源分支，输出 `GOVERNANCE_SOURCE_BRANCH`。Web A/Web B 只能读取该报告指定的分支和精确 SHA；工作分支存在治理内容不代表默认分支已更新。完整字段、混合提交边界和 PR 规则见 [AI 工程工作流](docs/AI-ENGINEERING-WORKFLOW.md) 第 2.1 节。

开始修改前按范围读取：

- 当前状态、项目红线和现行工程流程；
- 需求、设计、计划和最新正式审核文档；
- 将修改的文件及其相邻契约、测试和已有相似实现；
- 相关运行时或外部环境的最新证据。

`.codegraph/` 存在时先检查状态；代码变更后同步并复核 CodeGraph。没有 `.codegraph/` 时只提示初始化，不擅自创建。

## 2. 角色与技术责任

### 2.1 用户

`USER_ROLE = PRODUCT_OWNER_AND_FINAL_ACCEPTOR`

用户负责提出产品目标、使用场景、期望结果和不可接受结果，提供只有用户掌握的业务材料或外部条件，并对最终可运行软件进行体验验收。不得把数据库、并发、架构、测试、切片、分支或 A/B 技术分歧等纯技术选择交给用户；真实产品语义分歧必须转换为普通产品问题。

### 2.2 Local Codex

`CODEX_ROLE = DELIVERY_OWNER_AND_TECHNICAL_AUTHORITY`

Local Codex 可以独立完成：

- 现状和需求分析；
- 阶段规划、架构设计和架构审核；
- 视频整理和剪辑产品规划、SQLite 任务与状态机、FFmpeg 生命周期、AI/Ollama 计划、React/PWA/Capacitor、Docker/Runtime 和发布；
- 实施计划、计划审核、代码审核和对抗性审核；
- 开发、调试、测试和运行时验证；
- Docker、SQLite、FFmpeg、Android 和受控 Redroid 验证；
- 整改、本地验收、commit 和 push。

Local Codex 不是网页方案的机械执行器；负责在已批准范围内进行技术裁决和完整交付。若冻结方案与当前代码、配置、测试或安全边界冲突，必须带证据提出冲突，不得静默偏离。

### 2.3 A/B 双审与网页交接

现行唯一委员会合同为：

~~~text
REVIEW_GOVERNANCE = TWO_REVIEWER_MODEL
ORCHESTRATOR = LOCAL_CODEX
B_PROVIDER = LOCAL_CODEX_B | WEB_B
B_DEFAULT_PROVIDER = LOCAL_CODEX_B
B_INDEPENDENCE = SEPARATE_CONTEXT_REQUIRED
B_MODE = READ_ONLY_REVIEW
B_MAY_MODIFY_CODE = FALSE
WEB_C_ROLE = DEPRECATED
WEB_C_REQUIRED = FALSE
TWO_REVIEWER_GOVERNANCE = PASS | CHANGES_REQUIRED | BLOCKED
CANDIDATE_TEST_IDENTITY_GOVERNANCE: PASS | CHANGES_REQUIRED | BLOCKED
A_REVIEW = PASS | CHANGES_REQUIRED | BLOCKED
B_REVIEW = PASS | CHANGES_REQUIRED | BLOCKED
FINAL_TECHNICAL_DECISION = IMPLEMENT | REVISE | BLOCKED
A_STAGE_ACCEPTANCE = PASS | PASS_WITH_EXTERNAL_BLOCKERS | PASS_WITH_TECH_DEBT | FAIL
RELEASE_DISPOSITION = ELIGIBLE | RC_ONLY | BLOCKED
~~~

- A（主设计 / 主审核）：`A_PROVIDER = LOCAL_CODEX_A | WEB_A`，负责产品需求技术化、方案和计划主审、架构审查、阶段实现主审和阶段最终技术验收。
- B（独立复审）：`B_PROVIDER = LOCAL_CODEX_B | WEB_B`，负责独立反证 A 的结论、本地可实施性、计划、代码、测试/Runtime 证据、Finding 和修复复核；默认使用独立的 `LOCAL_CODEX_B`。
- Local Codex Orchestrator：负责选择 A/B Provider、综合证据、最终技术裁决、Freeze、开发、测试、整改、GitHub 流程、RC 和最终交付。

治理整改的最终输出必须同时包含 `TWO_REVIEWER_GOVERNANCE` 和 `CANDIDATE_TEST_IDENTITY_GOVERNANCE` 的精确 `PASS`、`CHANGES_REQUIRED` 或 `BLOCKED`；只有两者均为 `PASS` 才允许该整改任务提交 commit。

`LOCAL_CODEX_A` 与实现上下文可以由 Local Codex 的主设计上下文承担；`LOCAL_CODEX_B` 必须是独立 Subagent、独立会话或新的只读审核上下文。B 不得同步修改代码、机械复述实现者结论或把自测当成独立审核。无法满足独立性时，才将 `B_PROVIDER` 升级为 `WEB_B`；不得自动增加 Web C。

Web A Project 为 `new_docket_cut-Web-A`，Web B Project 为可选的 `new_docket_cut-Web-B`。二者均使用相互隔离的 Project-only memory；正式网页交接只允许普通 Chat，模型硬门为 `Model Option: Pro`，其项目契约映射为 `GPT-5.6 Sol Pro`。Web C 只作为 `LEGACY_WEB_C_REFERENCE` 保存历史引用，不创建、不删除、不迁移聊天，也不作为当前 Preflight、阶段验收或发布条件。完整会话合同、Preflight、输出监控与阻断规则见 [`docs/AI-BROWSER-RELAY.md`](docs/AI-BROWSER-RELAY.md)。

所有正式 Web Provider 节点统一遵守以下远端交接不变量：

~~~text
WEB_REVIEW_SOURCE = GITHUB_REMOTE_ONLY
NO_REMOTE_HANDOFF_SHA = NO_WEB_CHAT
NO_UNPUSHED_RELEVANT_DIFF = TRUE
WEB_HANDOFF_REQUIRES_REMOTE_VISIBILITY = TRUE
~~~

网页只能读取 GitHub 远端内容和当前 Prompt；本地工作树、未提交修改、已 commit 但未 push 的修改和 Local Codex 完成报告都不是网页审核证据。每个 Web Provider 节点必须先通过 `WEB_REMOTE_HANDOFF_GATE`，绑定远端可解析的 `WEB_HANDOFF_SHA/tree_sha`，且 `WEB_REMOTE_VISIBILITY = PASS`、`GitHub Readability = PASS`，再进入 Project/Chat Preflight；相关文件再次变化时旧网页结论立即失效。`B_PROVIDER = LOCAL_CODEX_B` 时不调用网页远端门，但仍执行独立只读审核。

Local B 的本地复审分为“初步建议”和“最终候选绑定”两个不同状态。Local B 可以在开发过程中多次查看 dirty diff，但这些输出只能记录为：

~~~text
LOCAL_B_PRELIMINARY_REVIEW: ADVISORY
status: PASS_WITHOUT_BINDING | CHANGES_REQUIRED | BLOCKED
~~~

`PASS_WITHOUT_BINDING` 不得生成 `GATED_CANDIDATE_SHA`，不得授权 commit、push、C11、RC 或 Issue Close。当 `B_PROVIDER = LOCAL_CODEX_B` 时，凡将用于提交、推送或发布候选的最终 Local B `PASS`，必须在独立只读上下文中审核一个不可变的 staged index tree 和同一 Tree 的候选测试证据。Orchestrator 必须先完成实现和开发测试反馈，列出候选文件白名单、隔离用户 WIP，只用 `git add -- <candidate files>` 暂存候选文件且不执行 commit，然后执行：

~~~powershell
git diff --cached --check
git diff --cached --name-status
git diff --cached --stat
git diff --cached --binary
git write-tree
~~~

完成上述暂存 Tree 后，才可在隔离清洁环境测试该 Tree，再把同一 Tree 和测试证据交给 Local B。

`git write-tree` 的结果记为 `REVIEWED_INDEX_TREE_SHA`；完整 `git diff --cached --binary` 的 SHA256 记为 `reviewed_diff_sha256`。最终复审必须记录 `LOCAL_B_REVIEW_SNAPSHOT`（`snapshot_id`、Repository、Branch、`base_sha`、`expected_parent_sha`、`reviewed_index_tree_sha`、`reviewed_diff_sha256`、`reviewed_files`、`reviewed_scope`、`required_tests`、`test_evidence`、`created_at`）和 `LOCAL_B_REVIEW_ATTESTATION`（`status`、`snapshot_id`、`reviewed_base_sha`、`reviewed_index_tree_sha`、`reviewed_diff_sha256`、`reviewed_files`、`reviewer_context_id`、`review_findings`、`required_tests_checked`、`evidence_limits`、`reviewed_at`）。脱敏快照或 patch 只可存放于被 `.gitignore` 忽略的 `.ai/handoffs/local-b-review/`，不得进入 Git。

当 `B_PROVIDER = LOCAL_CODEX_B` 时，只有 `CANDIDATE_TEST_ATTESTATION.status = PASS`、`tested_source_tree_sha = reviewed_index_tree_sha` 且 `LOCAL_B_REVIEW_ATTESTATION.status = PASS` 才能进入 commit；Local B 审核期间不得修改代码、工作区、index、暂存范围、patch、commit 或 push。PASS 后立即设置 `LOCAL_B_REVIEW_STATE = FROZEN_FOR_COMMIT`；commit 前再次执行 `git write-tree`、`git diff --cached --check` 和 `git diff --cached --name-status`，当前 index tree 必须等于 `reviewed_index_tree_sha`，否则标记 `INVALIDATED` 并重新审核。commit 后必须证明 `HEAD^ = expected_parent_sha` 且 `HEAD^{tree} = reviewed_index_tree_sha`，形成 `LOCAL_B_COMMIT_BINDING`；任一不等或 hook/formatter/generator 改变 commit tree 时不得 push，必须新建候选测试 attestation、快照并重新 Local B 审核。`B_PROVIDER = WEB_B` 时不要求 Local B attestation，但必须先完成候选测试 attestation 和 `tested_source_tree_sha = reviewed_index_tree_sha`，再按 `WEB_REMOTE_HANDOFF_GATE` 完成本地验证、commit/push 和远端核验后进入 Web B 审核。

当 `B_PROVIDER = LOCAL_CODEX_B` 时，commit binding 通过后才可 push。push 后必须 fetch 并同时核验 local commit、tracking upstream、当前分支远端 ref、commit tree 和 GitHub 可读的远端 commit/tree；只有 `commit_sha = upstream_sha = remote_branch_sha` 且 `reviewed_tree_sha = local_commit_tree_sha = upstream_tree_sha = remote_commit_tree_sha` 时，`LOCAL_B_REMOTE_BINDING = PASS`。随后 C9 Local 只执行 `LOCAL_B_CANDIDATE_BINDING` 的身份绑定，不重复第二次完整内容审核；候选测试 attestation、Local B attestation、commit binding、remote binding 和 candidate binding 均为 `PASS` 且 Tree 等式成立后，才允许输出 `B_REVIEW: PASS`、`GATED_CANDIDATE_SHA = Review SHA` 和 `GATED_REVIEW_TYPE = CODE_REVIEW`。任一不一致输出 `【候选测试同一性阻断】` 或 `【Local B 候选同一性阻断】`，不得进入 C11、RC、Web A/Web B 或 Issue Close。每次整改或任何候选内容变化都必须产生新的候选测试 attestation、snapshot、tested/reviewed tree、diff SHA、attestation 和两级 binding，旧 PASS 不得复用；无法隔离用户 WIP、候选文件与 WIP 混合或无法证明 reviewed files 与暂存范围一致时必须使用独立 worktree，不得 reset、unstage、stash 或删除用户内容。`B_PROVIDER = WEB_B` 时不要求上述 Local B binding，但必须先完成候选测试和 Tree 证明，再按 `WEB_REMOTE_HANDOFF_GATE` 完成本地验证、commit/push 和远端核验后进入 Web B 审核。

#### 最终候选测试与 Tree 同一性

开发工作区测试只用于反馈，统一记录为：

~~~text
DEVELOPMENT_TEST_RESULT: PASS | FAIL | BLOCKED
~~~

开发测试不能直接授权 Local B 最终 `PASS`、commit、push 或生成 `GATED_CANDIDATE_SHA`。最终候选必须按以下顺序闭环：

~~~text
实现和开发测试
→ 精确暂存候选文件
→ git write-tree
→ 在隔离清洁环境测试该 Tree
→ Local B 审核同一 Tree 和测试证据
→ commit
→ push
→ 核验远端 Tree
~~~

上述流程在 `B_PROVIDER = LOCAL_CODEX_B` 时由独立 Local B 执行最终内容审核；在 `B_PROVIDER = WEB_B` 时，隔离测试后改由本地验证、commit/push、远端 Tree 核验和 Web B 完整复审，不要求 Local B attestation，也不得把两条路径混合。

候选暂存只能使用 `git add -- <候选文件清单>`，禁止 `git add -A` 和 `git add .`，并必须执行：

~~~powershell
git diff --cached --check
git diff --cached --name-status
git diff --cached --binary
git write-tree
~~~

最终测试必须在临时 worktree、临时 commit 或其他可证明源码完全来自 `REVIEWED_INDEX_TREE_SHA` 的隔离环境中执行。推荐使用不指向任何分支的临时 commit：

~~~powershell
$reviewedTree = git write-tree
$parent = git rev-parse HEAD
$testCommit = git commit-tree $reviewedTree -p $parent -m "candidate-test-$reviewedTree"
git worktree add --detach <temporary-worktree> $testCommit
$testedSourceTree = git -C <temporary-worktree> rev-parse "HEAD^{tree}"
if ($testedSourceTree -ne $reviewedTree) { throw "【候选测试同一性阻断】" }
~~~

测试前后必须记录以下不可变证明；测试环境不得把生成文件写回候选工作树：

~~~text
CANDIDATE_TEST_ATTESTATION
status: PASS | FAIL | BLOCKED
snapshot_id:
reviewed_index_tree_sha:
tested_source_tree_sha:
test_commands:
test_results:
environment_fingerprint:
declared_non_repo_inputs:
artifact_digests:
tracked_clean_before:
tracked_clean_after:
evidence_limits:
~~~

候选尚未创建时，`CANDIDATE_TEST_ATTESTATION` 对象整体记录为 `NOT_CREATED`；一旦候选用于放行，必须完整记录上面的字段并使用 `status: PASS | FAIL | BLOCKED`，不得用开发测试结果替代。

Runtime、数据库、APK、NAS 或设备不能在隔离环境完成时，还必须绑定：

~~~text
source_tree_sha:
artifact_digest:
runtime_environment:
database_or_schema_reference:
device_identity_or_evidence_level:
result:
~~~

这些 Runtime/外部证据必须绑定当前候选，满足 `source_tree_sha = tested_source_tree_sha = reviewed_index_tree_sha = local_commit_tree_sha = upstream_tree_sha = remote_commit_tree_sha`；存在产物时还必须满足 `artifact_digest = tested_artifact_digest = candidate_artifact_digest`。任一等式不成立、来源不明或只能由旧 APK、旧日志、Mock、Host 或替代环境证明时，输出 `【候选测试同一性阻断】`。

最终候选必须满足。下列 Local B binding 中的 `reviewed_tree_sha` 只是 `reviewed_index_tree_sha` 的别名，不得作为独立 Tree 输入：

~~~text
tested_source_tree_sha = reviewed_index_tree_sha = local_commit_tree_sha = upstream_tree_sha = remote_commit_tree_sha
~~~

存在构建产物时还必须满足 `tested_artifact_digest = candidate_artifact_digest`。任一 Tree、产物摘要、环境或证据范围不一致时，必须输出 `【候选测试同一性阻断】`，不得进入 `B_REVIEW: PASS`、`GATED_CANDIDATE_SHA`、Web 审核、RC 或 Issue Close。`B_PROVIDER = LOCAL_CODEX_B` 时，`CANDIDATE_TEST_ATTESTATION.status = PASS` 且 Tree 等式成立，是 Local B 四级 binding 之外的强制前置条件；`B_PROVIDER = WEB_B` 时同样必须先完成候选测试 attestation 和 Tree 等式，再进入远端 Gate 与 Web B 审核。测试或生成器改变 tracked 文件时，旧 snapshot、测试 attestation、Local B 审核和全部后续 binding 立即失效，必须重新暂存、测试和审核。

Local B 最终审核必须使用独立只读上下文，逐项检查 Freeze/Scope、Overlay、reviewed Tree、完整 staged binary diff、`CANDIDATE_TEST_ATTESTATION`、测试命令/结果、环境指纹、证据限制，以及适用的 Runtime、数据库、APK、NAS、设备和产物证据；不能用开发工作区测试、Mock、旧 SHA、旧产物或替代环境代替当前候选 Tree 的证据。

网页输出观察上限固定为 `WEB_OUTPUT_TIMEOUT = 30_MINUTES`（1800 秒）；`Output Observation Deadline = Prompt Sent At + 30 minutes`。30 分钟内不得仅因回复缓慢判定超时、触发补全或重试；出现明确终态错误时仍按对应网页阻断规则 fail-closed。

### 2.4 无人值守完整交付合同

本项目支持以下长期自动化角色合同。它只在当前任务的工作模式、范围 X、Freeze 和全部适用硬门成立时生效，不改变用户明确指定的更严格模式：

~~~text
AUTOMATION_MODE = UNATTENDED_FULL_DELIVERY
ORCHESTRATOR = LOCAL_CODEX
USER_ROLE = PRODUCT_OWNER_AND_FINAL_ACCEPTOR
CODEX_ROLE = DELIVERY_OWNER_AND_TECHNICAL_AUTHORITY
PROJECT_DELIVERY_POLICY = CODEX_FULL_DELIVERY
FULL_DELIVERY_DELEGATION = STANDING_AUTHORIZATION

WEB_INTERFACE = CHAT
WEB_WORK_MODE = FORBIDDEN
WEB_CODEX_MODE = FORBIDDEN
WEB_DEEP_RESEARCH_MODE = FORBIDDEN
WEB_TEMPORARY_CHAT = FORBIDDEN
WEB_MODEL_OPTION = PRO
WEB_MODEL_EXPECTED = GPT-5.6_SOL_PRO
~~~

Local Codex 负责本地基线、技术裁决、网页交接、开发、测试、审核、整改和范围 X 内的正常 Git 交付；用户只负责产品目标、只有用户掌握的业务材料或外部条件，以及最终产品体验验收。网页结论不是本地状态或 Git 动作的直接指令。

## 3. 风险等级与工作模式

风险等级决定审核强度；工作模式决定 Local Codex 可以自动执行到哪里。两者互不替代，一级风险也不会自动获得 commit 或 push 权限。

任务派发优先级固定为：

~~~text
EXPLICIT_MODE_OVERRIDE
>
PRODUCT_DELIVERY_WITH_WRITE_OUTCOME
>
AUDIT_ONLY
~~~

- 用户明确说只读、只审核、只规划、只输出提示词、不得修改或改完先看时，采用 `EXPLICIT_MODE_OVERRIDE`，不得写业务代码、commit 或 push。
- 含有实施或产品结果的“审核并修复”“检查后整改”“实现功能”“持续开发到交付”“完成当前软件”等请求，必须进入 `PRODUCT_DELIVERY_WITH_WRITE_OUTCOME`，不能因含“审核”而降级为 `AUDIT_ONLY`。
- 只有分析、报告、问题验证、外部证据检查且没有写入结果的请求才进入 `AUDIT_ONLY`。

### 3.1 风险等级

| 等级 | 范围 | 审核要求 |
| --- | --- | --- |
| 一级 | 文档、测试、小 Bug、小型局部重构 | 可在本地完成完整工程闭环；Git 行为由当前工作模式决定。 |
| 二级 | 功能切片、P1、跨模块或重要行为变化 | 必须完成本地完整闭环；如果本次已经 push，必须交网页独立外审。Git 行为仍由当前工作模式决定。 |
| 三级 | 新阶段、需求、重大架构、数据库迁移、事务、并发、安全、隐私、破坏性 API | 开发前必须完成方案、独立对抗审核、修订、可实施性审核和最终冻结；任何工作模式都不能绕过冻结。 |

风险不确定时按更高等级处理。不得为了缩短流程把二级或三级伪装成一级。

### 3.2 审核后提交模式（默认）

流程：

`分析 → 计划 → 独立计划审核 → 开发 → 测试 → 独立代码审核 → 整改 → 重测 → 本地验收 → 完成报告 → 停止等待用户审核`

默认不 commit、不 push。用户审核并明确批准后，才允许另行执行：

`commit → push GitHub`

不得因为任务属于一级风险就自动提交。

审核后提交模式的实现内环严格停在⑦“整改、重测、文档同步、本地验收”；⑧ `commit → push`、C8 及其后的网页复审、Pre-Integration、RC 和最终集成均须等待用户另行批准，不得由 Standing Authorization 推断。

### 3.3 连续工作模式

连续工作模式必须由当前任务明确选择，或由已经明确纳入 `PROJECT_DELIVERY_POLICY = CODEX_FULL_DELIVERY` 的产品目标启用；用户为当前任务指定审核后提交或只读模式时，后者优先。等价意图包括：

- “进入连续工作模式”；
- “持续完成当前阶段”；
- “无需逐切片等我确认”；
- 其他等价的明确授权。

Standing Authorization 不是第四种工作模式，只在连续工作模式、范围 X、Freeze 和适用门禁成立时生效；用户为某项任务明确指定审核后提交或只读模式时，该更严格模式优先。

`TASK_DISPATCH = PRODUCT_DELIVERY` 时，任务自动从流程 C 的 C0 进入；冻结前的 Product Intent Envelope P 只服务 A/B 的设计与独立复审，派发结果为 `RESOLVED_WORK_MODE = P_PRE_FREEZE`。C5 将 P 与已冻结的需求、架构和计划固化为 Implementation Scope X 后，任务派发才自动转为连续工作模式；P 不能直接授权实施、一般 Git 或一般外部操作，网页基础设施例外是下述 `P_PROJECT_BOOTSTRAP`，网页设计输入的 docs-only Git 交接例外是 `P_REMOTE_HANDOFF_COMMIT`。只有选中的 Web Provider 需要执行 `P_DESIGN_RELAY`；它必须先通过 `WEB_REMOTE_HANDOFF_GATE`、Project/Chat 两个 Full Preflight 检查点和最终 `FULL_RELAY_PREFLIGHT: PASS`，再发送首阶段为 `REMOTE_INPUT_IDENTITY_CHECK` 的 Prompt；只有该 Prompt 返回 `REMOTE_INPUT_IDENTITY: PASS` 后才可产生网页结论。完整 P/X 契约见 [`docs/AI-ENGINEERING-WORKFLOW.md`](docs/AI-ENGINEERING-WORKFLOW.md) 第 1.3、4.2、4.2.2、5.2 和 5.3.1 节。

`P_PROJECT_BOOTSTRAP` 只适用于 `TASK_DISPATCH = PRODUCT_DELIVERY`、`PRODUCT_DELIVERY_WITH_WRITE_OUTCOME = TRUE`、A/B 设计或复审需要 Web Provider、P ID/Version 已建立、`Freeze Reference = PENDING`、`X = NOT_CREATED`、`EXPLICIT_MODE_OVERRIDE = NONE`，并由派发解析为 `RESOLVED_WORK_MODE = P_PRE_FREEZE`；创建前还必须确认 `GATED_CANDIDATE_SHA/TREE/SOURCE = NOT_CREATED`。它是 P 阶段唯一允许的网页基础设施写操作，只处理当前选中的精确 Project（Web A=`new_docket_cut-Web-A` 或 Web B=`new_docket_cut-Web-B`）。它不要求连续工作模式、X 或 Standing Authorization，不授予业务代码、Issue、一般 Git、SQLite、FFmpeg、NAS、Docker、Android/Redroid 或生产权限；必须先通过包含完整授权合同的 `BOOTSTRAP_PREFLIGHT`，创建或复用后完成 `FULL_RELAY_PREFLIGHT` 的 Project 检查点，再在 Project 内创建新 Chat 并完成 Chat 检查点，最终 Full Preflight 通过后才可发送首阶段为 `REMOTE_INPUT_IDENTITY_CHECK` 的 Prompt；只有该 Prompt 返回 `REMOTE_INPUT_IDENTITY: PASS` 后才可产生结论。多个同名 Project、无法证明唯一 Project ID/URL、Project-only memory 或设置传播无法确认时输出 `【网页项目阻断】`，不得重复创建或退回全局 Chat。已有 Web-C Project 只能保留并记录为 `LEGACY_WEB_C_REFERENCE`，不得由本流程删除或迁移。

`P_REMOTE_HANDOFF_COMMIT` 只允许提交和推送本次 Web A/Web B 需要读取的 P、A 设计候选/Proposal、B 复审输入、需求候选、架构输入或事实摘要文档；不得包含业务实现、测试实现、Schema、Migration、Issue、设备/NAS 状态或用户 WIP。没有相关变化时必须复用当前 tracking upstream，不创建空 commit；该例外不创建 X、不改变 Freeze、不授予一般 Git 或业务实现权限。

## 3.6 A/B 双审日常入口

日常任务不要求用户或每个提示词重复 C0～C15；统一从以下 1～8 入口进入，完整 C 状态只作为内部证据：

1. 用户产品需求与真实 Git 基线。
2. Local Codex 制定最小方案和计划。
3. A 主审：`LOCAL_CODEX_A` 或按风险选择 `WEB_A`。
4. B 独立复审：默认 `LOCAL_CODEX_B`，必要时升级为 `WEB_B`。
5. Local Codex Orchestrator 综合 A/B 证据并 Freeze。
6. Local Codex 开发、测试、Local B 代码审核和整改。
7. `commit → push`；仅在阶段边界、风险条件或用户要求满足时调用 Web A/Web B 远端审核。
8. RC → 用户最终验收 → 事务化最终集成和发布。

L1 默认 A/B 都使用独立 Local Codex 上下文且不调用网页；L2/L3 的设计或阶段验收可使用 Web A，Web B 仅在 Local B 独立性、证据能力、A/B 严重分歧、高风险边界或用户明确要求时升级。不得因为 L3 自动增加 Web C。

完整的外环 1～5 和内环 ①～⑧以 [`docs/AI-ENGINEERING-WORKFLOW.md`](docs/AI-ENGINEERING-WORKFLOW.md) 第 4.2 节为准；本文件只保留连续模式的执行边界。

在用户已批准的阶段、任务和范围内，只能运行外环 3 的当前阶段循环；每个切片必须执行内环 ①→⑧。⑧的 `commit → push` 只在当前连续模式明确授权范围内执行。

对于 `PRODUCT_DELIVERY`，外环 4 以 C5 已冻结的 Implementation Scope X 判断下一阶段：属于 X 时，重新核对 Freeze、风险、计划、验收标准和硬门后继续，无需逐阶段询问用户；不属于 X 时停止并重新建立 Product Intent Envelope P。其他任务的下一阶段仍须明确批准；不得根据 roadmap 自动跨阶段。外环 5 完成已批准范围总验收后必须停止。

出现以下任一情况必须停止并等待用户裁决：

- `PRODUCT_DELIVERY` 的下一阶段不在 Scope X 内，或其他任务的下一阶段未获明确批准；
- 出现三级风险变化、`【架构冲突】`、`【计划冲突】` 或 `【外部条件阻断】`；
- 发现当前范围之外的新 P0/P1；
- 必需测试失败或本地验收失败；
- 需要修改正式需求、已冻结架构或数据库；
- 需要破坏性数据库操作、force push、重写历史或 auto-merge；
- 需要未授权真实 NAS、fnOS、外部系统、账号、证书、密钥或生产权限。

### 3.4 只读模式

用于项目分析、阶段规划、架构设计审核、计划审核、代码审核、对抗性审核、问题验证和外部证据检查。

只读模式不修改业务代码，不 commit，不 push；除非用户明确扩大范围，不把审核动作变成实施动作。

审核整改任务以已冻结的 GitHub Issue 作为正式整改契约；候选问题未经网页复审、Local Codex 验证和问题冻结，不直接进入整改。完整 Issue 生命周期见 [`docs/AI-ENGINEERING-WORKFLOW.md`](docs/AI-ENGINEERING-WORKFLOW.md)。

### 3.5 项目长期完整交付政策与用户介入

`PROJECT_DELIVERY_POLICY = CODEX_FULL_DELIVERY`

`FULL_DELIVERY_DELEGATION = STANDING_AUTHORIZATION`

在连续工作模式、三级 Freeze 和范围 X 均成立时，Local Codex 可自行完成范围 X 内的常规技术裁决、切片、测试、整改、Issue、普通开发分支、commit、push、PR 和 Review 闭环；无需为数据库/并发设计、测试方法、普通 Bug 修复或正常 Git 行为逐项重新请求技术批准。C12.5 只是 Pre-Integration，不授权 merge；C14 必须验收同一不可变 RC 合同，C15 必须在目标分支无漂移且集成后证明通过后，才可显式最终集成。详细字段和失败处置以 [AI 工程工作流](docs/AI-ENGINEERING-WORKFLOW.md) 第 5.4、5.5 节为准。

它不覆盖范围 X、冻结契约、Overlay 或外部授权之外的工作，尤其不覆盖真实 NAS/fnOS、用户媒体、破坏性 SQLite Migration、未授权长时间 FFmpeg、Docker 生产变更、真实 Android/Redroid、凭证/付费、force push、历史重写、绕过保护、auto-merge、C14 用户最终验收或 C15 之前的最终集成。完整边界见 [`docs/AI-ENGINEERING-WORKFLOW.md`](docs/AI-ENGINEERING-WORKFLOW.md) 第 1.2、4.2.1 与 15 节；Browser Relay 还必须通过 [`docs/AI-BROWSER-RELAY.md`](docs/AI-BROWSER-RELAY.md) 的 Preflight。

除以下情况外，不得把常规技术决策交给用户：产品目标存在真实业务歧义；需要密码、2FA、CAPTCHA、付费、私有账号/样例；需要不可逆删除真实数据或高风险生产操作；Overlay 指定的外部授权；批准范围完成；或需要最终产品体验验收。询问必须使用产品语言。

## 4. 本地工程闭环

默认顺序：

1. 锁定基线。
2. 读取当前事实源。
3. 分析问题或需求。
4. 制定计划。
5. 独立审核计划。
6. 修订并冻结计划。
7. 开发。
8. 定向测试。
9. 必要的全量和运行时验证。
10. 独立代码审核。
11. 整改并重新测试。
12. 本地验收。
13. 按当前工作模式决定 Git 行为。
14. 输出完成报告并遵守对应停止条件。

禁止计划完成后直接编码；必须先完成风险等级对应的审核和冻结。

禁止代码完成后直接提交；必须先完成适用测试、运行时验证和独立代码审核。

每次实现保持最小范围：不顺手重构、不弱化断言、不把未验证外部结果写成 PASS。

## 5. 独立审核

计划审核和代码审核必须尝试否定原方案。条件允许时优先使用独立 Agent 或 Subagent；方案作者不能成为唯一批准者。

重点检查：

- 正确性、已有可复用实现、重复实现和过度设计；
- 范围是否扩大、状态所有权和隐藏耦合；
- SQLite 事务、并发、迁移和回滚边界；
- goroutine 生命周期、取消、陈旧任务覆盖和关闭顺序；
- FFmpeg 进程取消、临时文件清理和导出状态；
- 文件路径、符号链接、数据目录和项目归属；
- API、WebSocket、CORS、Cookie 与 HTTPS 兼容性；
- Secret、内部路径、URL、模型响应和错误信息脱敏；
- Ollama/LLM 输出的服务端二次校验与 fail-closed；
- 前端异步竞态、卸载清理、触控和响应式；
- 测试是否真正锁定根因，而不是只覆盖表面路径。

审核结论要区分已证实问题、推测和外部条件；同根因问题合并，不制造重复整改项。

## 6. 项目关键红线

详细规则读取 [`docs/PROJECT-AGENT-OVERLAY.md`](docs/PROJECT-AGENT-OVERLAY.md)。必须保持：

- 不自动删除用户媒体；清理和转移必须由用户主动触发。
- 文件访问必须验证路径和项目归属，防止目录或符号链接逃逸。
- 客户端错误不得泄露本机路径、NAS 路径、内部 URL、Secret 或原始模型响应。
- CORS、Cookie、WebSocket Origin 和 HTTPS 安全边界不得弱化。
- LLM 计划必须服务端二次校验，非法输出 fail-closed。
- 不把 Redroid、mock、受控 HTTPS 等替代证据写成实体设备或生产环境通过。
- 未经明确任务授权不得向真实 NAS 或 fnOS 执行破坏性写操作。
- release keystore、密码、Token、真实证书不得提交 Git。

## 7. 测试门禁

Go：

~~~powershell
go test -tags test ./... -short -count=1 -timeout 300s
go vet -tags test ./...
staticcheck -tags test ./...
~~~

前端：

~~~powershell
Set-Location web
npx.cmd vitest run --pool=threads --maxWorkers=1
npx.cmd tsc -b --pretty false
npm.cmd run build
~~~

按改动范围补充 Docker/compose、浏览器、Redroid、Android、FFmpeg、SMB/NAS、Markdownlint 和 CodeGraph。开发工作区测试只记录 `DEVELOPMENT_TEST_RESULT: PASS | FAIL | BLOCKED`，仅用于反馈，不能授权最终 B `PASS`、commit、push 或候选 SHA。最终候选测试必须在精确暂存后由 `git write-tree` 固定 Tree，并在临时 worktree、临时 commit 或等价隔离清洁环境中运行，记录 `CANDIDATE_TEST_ATTESTATION`；`tested_source_tree_sha` 必须等于 `reviewed_index_tree_sha`。没有实际执行的验证写 `未运行`；缺少真实环境、授权或材料的验收写 `【阻断】`。不得复用其他 SHA、其他安装包或历史环境的验收证据。

治理 Markdown 整改还必须执行：

~~~powershell
npx.cmd --no-install markdownlint-cli2 "*.md" "docs/**/*.md" "#.history/**" "#.trae/**" "#.workbuddy/**"
git diff --check
git check-ignore .ai/test
~~~

并检查文档链接、治理合同、CodeGraph、暂存区白名单和 `git diff --cached --check`。`.ai/` 未被忽略或任一治理合同断言失败时，不得提交。

## 8. 网页交接

冻结后的范围、架构约束、非目标、验收标准、必需测试和基线 SHA 属于强约束。

如果与真实本地事实冲突，可以报告：

- `【审核问题无效】`；
- `【架构冲突】`；
- `【计划冲突】`；
- `【外部条件阻断】`。
- `【基线冲突】`；
- `【远端交接阻断】`；
- `【远端同一性阻断】`；
- `【候选测试同一性阻断】`；
- `【推送阻断】`；
- `【GitHub读取阻断】`；
- `【网页交接条件阻断】`；
- `【模型条件阻断】`；
- `【网页输出不完整】`。

每个结论必须附当前源码、测试、运行时或 Git 证据。`A_PROVIDER = WEB_A` 或 `B_PROVIDER = WEB_B` 的正式网页节点必须先通过 `WEB_REMOTE_HANDOFF_GATE`，且 `WEB_HANDOFF_STATUS` 只能为 `READY` 或 `NO_CHANGES_REUSE_REMOTE`，远端可见性和 GitHub 可读性必须为 `PASS`；正式 Prompt 第一阶段必须执行 `REMOTE_INPUT_IDENTITY_CHECK`，只有 `REMOTE_INPUT_IDENTITY: PASS` 才能产生网页结论。`B_PROVIDER = LOCAL_CODEX_B` 时执行独立只读审核，不打开网页、不要求提前 commit。不得偷偷修改已冻结设计；网页外审也不得要求 Local Codex 机械执行与真实代码冲突的方案。网页会话不可确认、模型不可用/fallback、远端 SHA/Tree 不一致或输出不完整时必须 fail-closed；Relay Preflight 失败但可人工交接时标记 `MANUAL_WEB_HANDOFF`，否则停止并报告相应阻断码。详细处理见 [`docs/AI-BROWSER-RELAY.md`](docs/AI-BROWSER-RELAY.md)。

## 9. 停止与 Git 规则

本地验收完成后的 Git 行为由当前工作模式决定：

- 审核后提交模式：输出完成报告并停止，默认不 commit、不 push。
- 连续工作模式：在已批准范围内允许 `commit → push → 下一已批准切片`；对 `PRODUCT_DELIVERY`，阶段验收后仅当下一阶段属于 C5 已冻结 Scope X 且已重核 Freeze、风险、计划、验收标准和硬门时继续，X 外必须停止并重新建立 Product Intent Envelope P；其他任务仍须明确批准。
- 只读模式：不修改业务代码、不 commit、不 push。

任何模式都禁止 force push、历史重写、绕过分支保护、auto-merge 和自动启动未批准的新阶段。C12.5 Pre-Integration 只允许进入 RC，不得在 C14 用户验收前 merge 稳定分支。只有连续工作模式、`FULL_DELIVERY_DELEGATION = STANDING_AUTHORIZATION`、范围 X 已批准、C12.5 通过、C14 已验收同一 RC 合同、目标分支无漂移且 C15 集成后证明通过时，才允许一次显式的正常最终集成；审核后提交和只读模式不允许 merge。用户要求只规划、只审核或只输出提示词时，完成对应工作后立即停止。

治理 Markdown 任务只有在任务合同明确声明以下模式时，才允许自动提交和推送：

~~~text
WORK_MODE = CONTINUOUS_GOVERNANCE_REMEDIATION
AUTO_COMMIT = ENABLED
AUTO_PUSH = ENABLED
AUTO_MERGE = FORBIDDEN
FORCE_PUSH = FORBIDDEN
~~~

该模式只允许暂存任务合同列出的白名单文件；无差异时输出 `NO_CHANGES`，不创建空 commit、不 push。提交前必须执行暂存区检查，push 后必须证明本地 `HEAD` 与 upstream SHA 完全一致；非快进、权限失败或白名单外差异均输出 `【推送阻断】` 并停止，不得 force push、merge 或丢弃工作区内容。

正式调用 Web A/Web B 前还必须先计算 `HANDOFF_RELEVANT_DIFF` 并执行 `WEB_REMOTE_HANDOFF_GATE`：有相关修改时按“本地验证 → 精确暂存和 `git write-tree` → 候选 Tree 隔离测试和 `CANDIDATE_TEST_ATTESTATION` → Local 独立审核 → commit → push → fetch → 远端 SHA/Tree/branch ref 核验 → GitHub 可见性核验”执行；无相关修改时复用当前 tracking upstream，不创建空 commit。只有 `WEB_HANDOFF_STATUS = READY` 或 `NO_CHANGES_REUSE_REMOTE` 且已发送的身份检查阶段返回 `REMOTE_INPUT_IDENTITY: PASS`，才允许继续正式审核；当 B 升级为 Web B 时，B 设计复审还必须使用已 push 且包含 A 设计候选的 `C2_DESIGN_HANDOFF_SHA/tree_sha`；旧 SHA、未推送相关差异和本地完成报告不得替代远端证据。候选测试 Tree、产物摘要或测试证据不一致时输出 `【候选测试同一性阻断】`。`B_PROVIDER = LOCAL_CODEX_B` 时，dirty diff 只能产生 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY`；最终 `B_REVIEW: PASS` 必须经过候选测试 attestation、staged snapshot、commit-tree 和 remote-tree 的 `LOCAL_B_CANDIDATE_BINDING`，不能由“B PASS 后再形成 commit/push”推断已审核。

本轮治理 Markdown 补丁只有在独立对抗审核输出 `REMOTE_WEB_HANDOFF_GOVERNANCE: PASS`、`CANDIDATE_TEST_IDENTITY_GOVERNANCE: PASS`、`LOCAL_B_IDENTITY_GOVERNANCE: PASS` 且 Markdownlint、链接、治理合同、UTF-8、CodeGraph、忽略规则和 `git diff --check` 全部通过后，才允许精确暂存、commit 和 push；否则不得提交，不得创建空 commit。该静态治理结果只证明本轮三份 Markdown 的合同一致性，不伪造业务测试、Local B 运行时复审或外部验收。

本仓库治理 Markdown 整改的默认白名单仅为：

~~~text
AGENTS.md
docs/AI-ENGINEERING-WORKFLOW.md
docs/AI-BROWSER-RELAY.md
.gitignore
~~~

只允许使用 `git add -- AGENTS.md docs/AI-ENGINEERING-WORKFLOW.md docs/AI-BROWSER-RELAY.md .gitignore` 暂存；发现其他路径进入暂存区时，必须仅取消其暂存而不丢弃工作区内容。

如果当前任务合同列出更窄的白名单，以任务合同为准；本轮只允许暂存 `AGENTS.md`、`docs/AI-ENGINEERING-WORKFLOW.md` 和 `docs/AI-BROWSER-RELAY.md`，不得暂存 `.gitignore` 或任何其他路径。

## 10. 完成报告

报告至少包含：

- 任务和风险等级；
- 工作模式；
- 分支；
- 基线 SHA 与最终 SHA；
- `DEVELOPMENT_TEST_RESULT`；
- `CANDIDATE_TEST_ATTESTATION`、tested/reviewed/commit/upstream/remote Tree 与产物摘要等式；
- WEB_HANDOFF_SHA、WEB_HANDOFF_TREE_SHA 与 Compare Base SHA；
- 根因或设计理由；
- 修改文件；
- 测试和运行时证据；
- WEB_REMOTE_HANDOFF_GATE、HANDOFF_RELEVANT_DIFF、远端可见性、GitHub 可读性和 REMOTE_INPUT_IDENTITY_CHECK；
- 独立审核结果；
- 阻断项和剩余风险；
- commit SHA；
- push 状态；
- 工作树状态。
