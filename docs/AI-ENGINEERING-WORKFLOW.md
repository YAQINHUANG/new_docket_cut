# new_docket_cut AI 软件工程工作流

**修订历史：**

- V19 (2026-08-25): 将开发测试与最终候选测试分离，要求候选测试绑定 reviewed index tree，并统一测试、Local B、commit、upstream 与 remote tree 及产物摘要的同一性。
- V18 (2026-08-25): 将 Local B 最终复审绑定到不可变 staged index tree，并增加 review、commit、upstream 与 GitHub remote tree 的等式证明；C9 Local 路径改为候选身份绑定。
- V17 (2026-08-25): 将现行委员会收敛为 A/B 双审，默认由独立 Local B 复审，Web A/Web B 按风险升级，Web C 降为 LEGACY_WEB_C_REFERENCE，并将发布资格收敛到 A/B、Local Codex 与 RC/最终集成硬门。
- V16 (2026-08-25): 根据第三轮独立审核拆分静态 REMOTE_WEB_HANDOFF_GOVERNANCE 与运行时交付聚合，并明确 WEB_HANDOFF_STATUS 的状态所有权。
- V15 (2026-08-25): 根据第二轮独立审核禁止输出身份不明路径提前写入最终 OUTPUT_UNKNOWN，并将 WEB_REMOTE_HANDOFF_GATE 收敛为合同对象、统一由 WEB_HANDOFF_STATUS 表达状态。
- V14 (2026-08-25): 根据独立对抗审核拆分 GitHub 远端可见性与网页身份检查，固定 C3 使用包含 C2 方案的 C2_DESIGN_HANDOFF_SHA，并统一每次输出尝试的 30 分钟恢复窗口。
- V13 (2026-08-25): 将网页版输出观察期限固定为 30 分钟（1800 秒），明确慢输出在期限届满前不得判定超时、补全或重试。
- V12 (2026-08-25): 增加先 commit/push 再网页审核的 WEB_REMOTE_HANDOFF_GATE、远端可见性和 REMOTE_INPUT_IDENTITY_CHECK，固定 C2/C3/C9/C10/C11/C12 的远端 SHA 绑定与旧结论失效规则。
- V11 (2026-08-25): 增加 P_PROJECT_BOOTSTRAP 与 Bootstrap/Full 两阶段 Preflight，解除 C2/C3 首次缺失 Project 时的授权死锁并保持 P/X 权限边界。
- V10 (2026-08-25): 固化无人值守任务派发优先级、治理自动化角色合同、GATED_CANDIDATE_SHA 和事务化最终集成字段。

## 1. 目的、角色与文档分工

网页 ChatGPT 和 Local Codex 都可以在被选中的 A/B Provider 范围内进行分析、规划、设计和审核。

Local Codex 额外负责实际开发、调试、测试、运行时验证、commit 和 push。Local Codex 不是网页方案的机械执行器，可以独立完成从现状分析到本地验收的工程闭环。

流程支持网页主导和本地主导两种入口。无论入口如何，GitHub 上已推送的 SHA 是跨 Agent 的唯一代码事实源；未提交或未推送的本地变更必须标记为 WIP。

### 1.1 角色与裁决边界

`USER_ROLE = PRODUCT_OWNER_AND_FINAL_ACCEPTOR`

用户负责产品目标、用户场景、期望和不可接受结果、只有用户掌握的业务材料或外部条件，以及最终产品体验验收。用户不承担技术架构、数据库、Schema、Migration、并发、状态所有权、API、代码/测试设计、切片、Git 策略或 A/B 技术分歧裁决。确有产品语义歧义时，必须将问题转换为普通产品语言后再询问。

`CODEX_ROLE = DELIVERY_OWNER_AND_TECHNICAL_AUTHORITY`

Local Codex 是本项目的总项目经理、技术负责人、架构和方案最终裁决者、开发/调试/测试负责人、GitHub 流程负责人和最终软件交付负责人；负责需求产品化、基线审计、架构和计划、冻结可实施性审核、切片、开发、测试、Runtime/DB/设备验证、独立审核、整改、GitHub 流程、阶段验收和最终软件交付。网页结论与当前代码、测试、数据库或 Runtime 冲突时，Local Codex 以可复现证据裁决，不得静默偏离冻结契约。

### 1.2 项目长期完整交付政策

`PROJECT_DELIVERY_POLICY = CODEX_FULL_DELIVERY`

`FULL_DELIVERY_DELEGATION = STANDING_AUTHORIZATION`

无人值守完整交付的长期角色合同为：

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

本政策固定用户与 Local Codex 的长期分工：用户提出产品目标、场景、期望和不可接受结果；Local Codex 以 `TASK_DISPATCH = PRODUCT_DELIVERY` 进入流程 C，将 Product Intent Envelope P 收敛为 C5 后的 Implementation Scope X，并在连续工作模式、范围 X、三级 Freeze 和适用门禁成立时，自行完成 A/B 双审交接、技术裁决、切片、开发、测试、整改、Issue/普通分支/PR、commit、push 和 Review 闭环。用户不必逐项批准数据库/Schema 的非破坏性设计、并发模型、测试方法、普通 Bug 修复、切片顺序或正常 Git 行为。

Standing Authorization 不是第四种工作模式，也不会覆盖用户为单个任务明确选择的审核后提交或只读模式。它不覆盖范围 X 之外的新用户功能、新且未 Freeze 的三级风险、已冻结契约变更、密码、2FA、CAPTCHA、新增付费、不可逆真实数据删除、高风险生产写操作、项目 Overlay 硬门、真实 NAS/fnOS 写操作、用户媒体删除、破坏性 SQLite Migration、未授权长时间 FFmpeg、Docker 生产变更、真实 Android/Redroid 操作、force push、历史重写、绕过分支保护、auto-merge、C14 用户最终验收或 C15 之前的最终集成。

### 1.3 PRODUCT_DELIVERY、Product Intent Envelope P 与 Implementation Scope X

`TASK_DISPATCH = PRODUCT_DELIVERY` 是产品交付入口：任务接入后自动从流程 C 的 C0 开始，而不是被默认为流程 A 或 B。P 至少包含产品目标、用户场景、期望结果、不可接受结果、用户提供的业务材料/外部条件、已知约束和明确非目标，并具有可追溯的 P ID 与版本。

任务派发优先级固定为：

~~~text
EXPLICIT_MODE_OVERRIDE
>
PRODUCT_DELIVERY_WITH_WRITE_OUTCOME
>
AUDIT_ONLY
~~~

用户明确说只读、只审核、只规划、只输出提示词、不得修改或改完先看时，使用 `EXPLICIT_MODE_OVERRIDE`，采用更严格限制。含有实施或产品结果的“审核并修复”“检查后整改”“实现功能”“持续开发到交付”“完成当前软件”等请求，使用 `PRODUCT_DELIVERY_WITH_WRITE_OUTCOME` 并自动进入流程 C；不能因为请求中包含“审核”而降级为 `AUDIT_ONLY`。只有分析、报告、问题验证或外部证据检查且没有写入结果的请求才使用 `AUDIT_ONLY`。

自动化必须将派发解析持久化为以下字段，并在 Relay、C8、Issue 写操作和 C15 重复校验：

~~~text
TASK_DISPATCH: PRODUCT_DELIVERY | AUDIT | DEVELOPMENT
PRODUCT_DELIVERY_WITH_WRITE_OUTCOME: TRUE | FALSE
EXPLICIT_MODE_OVERRIDE: NONE | READ_ONLY | REVIEW_AFTER_SUBMIT
RESOLVED_WORK_MODE: READ_ONLY | P_PRE_FREEZE | CONTINUOUS | REVIEW_AFTER_SUBMIT
MODE_SOURCE: USER_REQUEST | PROJECT_POLICY | DEFAULT
~~~

`TASK_DISPATCH = PRODUCT_DELIVERY` 本身不授予写权限；`PRODUCT_DELIVERY_WITH_WRITE_OUTCOME` 缺失或为 `FALSE` 时不得进入写路径。模式解析固定为：`EXPLICIT_MODE_OVERRIDE = READ_ONLY` → `RESOLVED_WORK_MODE = READ_ONLY`；`EXPLICIT_MODE_OVERRIDE = REVIEW_AFTER_SUBMIT` → `RESOLVED_WORK_MODE = REVIEW_AFTER_SUBMIT`；`TASK_DISPATCH = PRODUCT_DELIVERY`、`EXPLICIT_MODE_OVERRIDE = NONE` 且 `PRODUCT_DELIVERY_WITH_WRITE_OUTCOME = TRUE` 时，C5 前默认 `RESOLVED_WORK_MODE = P_PRE_FREEZE`，仅允许 P_PROJECT_BOOTSTRAP、P_REMOTE_HANDOFF_COMMIT 和 A/B 设计 Relay，C5 后才转为 `CONTINUOUS`；`EXPLICIT_MODE_OVERRIDE = NONE` 且无写结果 → `READ_ONLY`。字段冲突、来源无法追溯或缺失时，必须采用 `READ_ONLY` 并阻止实施、Issue、commit、push、merge 和最终集成。任何字段不一致都必须 fail-closed，不能依赖自然语言或 Standing Authorization 猜测放行。

冻结前，P 只服务 A 主设计和 B 独立复审，并且只能作为网页 Provider 提示词的最小必要输入。C4 只能使用同一 P 版本产生的 A/B 候选需求、架构方案和审核结论，以及当前本地事实作可实施性裁决；不得把未冻结的 P 本身当作实施裁决输入。P 不是冻结需求、不是 Implementation Scope X，也不授权业务实现、Issue、一般 Git 交付、PR、稳定分支集成或一般外部写操作；网页基础设施写操作例外是下述 `P_PROJECT_BOOTSTRAP`，网页设计输入的 docs-only Git 交接例外是 `P_REMOTE_HANDOFF_COMMIT`，且 `P_DESIGN_RELAY` 只有在被选中的 Web Provider 的 Full Preflight 和远端交接 Gate 通过后才可发送 Prompt。

`P_PROJECT_BOOTSTRAP` 是 P 阶段为启动 Web Provider A/B 设计或复审所保留的唯一网页基础设施写操作。它不构成 X、Freeze、实施、Issue、Git、数据库、FFmpeg、NAS、Docker、Android/Redroid 或生产授权，也不要求 X 已建立、连续工作模式或 Standing Authorization 已启用。它只在以下合同全部满足时生效：

~~~text
TASK_DISPATCH = PRODUCT_DELIVERY
PRODUCT_DELIVERY_WITH_WRITE_OUTCOME = TRUE
Flow C = A_DESIGN | B_REVIEW
P ID / Version = ESTABLISHED
Freeze Reference = PENDING
X = NOT_CREATED
EXPLICIT_MODE_OVERRIDE = NONE
~~~

该合同解析出的 `RESOLVED_WORK_MODE` 必须为 `P_PRE_FREEZE`；`GATED_CANDIDATE_SHA`、`GATED_CANDIDATE_TREE_SHA` 和 `GATED_CANDIDATE_SOURCE` 必须全部为 `NOT_CREATED`。`P_PROJECT_BOOTSTRAP` 只处理当前选中的精确 Project（Web A=`new_docket_cut-Web-A` 或 Web B=`new_docket_cut-Web-B`）。P 阶段当前 Provider Project 查找前先通过 `BOOTSTRAP_PREFLIGHT`，再创建并完成设置传播核验；已有唯一且可确认的正确 Project 时不得重复创建；多个同名 Project、Project ID/URL 唯一性无法证明、Project-only memory 或设置传播无法确认时输出 `【网页项目阻断】`。创建或复用后先通过 `FULL_RELAY_PREFLIGHT` 的 Project 检查点，在该 Project 内创建新 Chat 并完成 Chat 检查点；只有两个检查点都通过、最终 Full Preflight 为 `PASS` 后才能发送 Prompt。P 阶段不得退回全局 Chat；已有 Web-C Project 只保留为 `LEGACY_WEB_C_REFERENCE`，不得删除或迁移。

`P_REMOTE_HANDOFF_COMMIT` 只允许提交和推送本次 Web A/Web B 需要读取的 P、A 设计候选/Proposal、B 复审输入、需求候选、架构输入或事实摘要文档；不得包含业务实现、测试实现、Schema、Migration、Issue、设备/NAS 状态或用户 WIP。若没有相关变化，必须复用当前 tracking upstream，不得创建空 commit。该例外不创建 X、不改变 Freeze、不授予一般 Git 或业务实现权限。

C5 必须将同一 P 版本与同时冻结的 Requirements、Architecture、Plan 编译为 Implementation Scope X。X 至少包含 X ID、P reference、允许的阶段/切片、目标分支、整改范围、非目标、架构约束、验收标准、必需验证、回滚边界和外部授权边界。C5 成功后，`TASK_DISPATCH = PRODUCT_DELIVERY` 自动转为连续工作模式并可启用 Standing Authorization；若当前任务明确指定审核后提交或只读模式，该更严格指令优先，P/X 均不得绕过。

### 1.4 文档分工

| 文档 | 责任 |
| --- | --- |
| [`../AGENTS.md`](../AGENTS.md) | Local Codex 执行入口、职责、工作模式、门禁和停止规则。 |
| [`PROJECT-STATUS.md`](PROJECT-STATUS.md) | 当前基线、实现范围、实际验证和外部阻断。 |
| [`PROJECT-AGENT-OVERLAY.md`](PROJECT-AGENT-OVERLAY.md) | new_docket_cut 长期项目红线。 |
| [`AI-BROWSER-RELAY.md`](AI-BROWSER-RELAY.md) | Web A/可选 Web B 网页交接、会话和提示词合同、完成检测、重试与 fail-closed 协议。 |
| 需求、设计、计划和审核报告 | 某个切片或阶段的可追溯契约与结论。 |
| `docs/agent-workflow/` | 历史流程和历史提示词，不是现行工程入口。 |

稳定流程只在本文维护，动态状态只在 `PROJECT-STATUS.md` 和正式报告中维护，项目红线只在 `PROJECT-AGENT-OVERLAY.md` 中维护。`AGENTS.md` 只做入口和门禁导航；`AI-BROWSER-RELAY.md` 只维护网页协议，不得绕过本文的风险、Freeze、测试、证据或安全门。

## 2. 事实源与优先级

优先级从高到低：

1. 当前用户明确指令和安全限制。
2. GitHub 已推送的目标分支 SHA。
3. 当前本地工作树、源码、配置、测试和运行时输出。
4. 已冻结的需求、设计、计划和审核结论。
5. 项目状态、项目红线和历史报告。

发生冲突时以当前可复现证据为准。不得把历史截图、过期报告、mock 或另一 SHA 的测试结果当作当前代码的证明。

### 2.1 治理分支事实源

涉及治理规则、A/B 交接、RC、Release 或最终集成时，必须先 `git fetch origin`，再比较默认分支与候选治理分支。正式报告和网页会话合同必须输出：

~~~text
GOVERNANCE_SOURCE_BRANCH:
GOVERNANCE_SOURCE_SHA:
DEFAULT_BRANCH:
DEFAULT_BRANCH_SHA:
COMMON_ANCESTOR_SHA:
DEFAULT_AHEAD / GOVERNANCE_AHEAD:
GOVERNANCE_COMMIT_RANGE:
BUSINESS_OR_RUNTIME_COMMIT_RANGE:
OVERALL_MERGE_SCOPE: GOVERNANCE_ONLY | MIXED | FULL_DELIVERY_REVIEW_REQUIRED
DEFAULT_GOVERNANCE_STATUS: CURRENT | STALE
WEB_A_B_SOURCE:
~~~

`GOVERNANCE_SOURCE_BRANCH` 与 `GOVERNANCE_SOURCE_SHA` 必须指向包含现行治理合同的已 push 分支和 SHA；Web A/Web B 只能读取这一对值，不得因默认分支名称为 `main` 就假定其治理已更新。仅当 `git merge-base --is-ancestor <governance-source-sha> <default-branch-sha>` 成功时，才能写 `DEFAULT_GOVERNANCE_STATUS: CURRENT`。

所有适用仓库的正式 Web Provider 节点还必须统一记录以下远端交接不变量：

~~~text
WEB_REVIEW_SOURCE = GITHUB_REMOTE_ONLY
NO_REMOTE_HANDOFF_SHA = NO_WEB_CHAT
NO_UNPUSHED_RELEVANT_DIFF = TRUE
WEB_HANDOFF_REQUIRES_REMOTE_VISIBILITY = TRUE
~~~

网页正式输入只能来自 GitHub 远端可读取内容和当前 Prompt；本地工作树、未提交修改、已 commit 但未 push 的修改和 Local Codex 完成报告都不是网页审核证据。每个正式节点必须绑定可解析的 `WEB_HANDOFF_SHA` 与 `WEB_HANDOFF_TREE_SHA`；相关文件或证据再次变化会使旧网页结论立即失效。

候选治理分支相对默认分支包含业务、运行时、测试、配置、数据或其他非治理提交时，必须写 `OVERALL_MERGE_SCOPE: MIXED`；即使 Git 拓扑允许 fast-forward，也不得把整体合并描述为治理专用合并。此时只能由用户另行批准完整交付合并，或从默认分支建立只包含已审核治理提交的专用治理分支/PR；不得自动建分支、PR 或 merge。

## 3. 风险分级

风险等级决定审核强度，不决定 commit 或 push 权限。Git 行为由第 4 节的工作模式决定。

### 一级：局部可逆变更

适用：文档、测试、小 Bug、小型局部重构。

要求：Local Codex 可以独立完成分析、计划、独立计划审核、开发、测试、独立代码审核、整改和本地验收。是否 commit 或 push 由当前工作模式决定。

### 二级：功能切片或重要行为变化

适用：P1、跨模块功能、重要用户行为、性能或兼容性变化。

要求：完成完整本地闭环。如果本次已经 push，必须对真实 GitHub SHA 进行网页独立外审。是否自动 push 仍由当前工作模式决定。

### 三级：高风险设计与数据边界

适用：新阶段、新需求、重大架构、数据库迁移、事务、并发、安全、隐私和破坏性 API。

开发前必须完成：

`方案 → 独立对抗审核 → 修订 → Local Codex 可实施性审核 → 最终冻结`

任何工作模式都不能绕过三级冻结。需要改变冻结内容时，先修订需求、设计和验收契约。

## 4. 三种工作模式

风险等级和工作模式是两个不同概念：风险等级决定审核强度，工作模式决定 Local Codex 可以自动执行到哪里。

### 4.1 审核后提交模式（默认）

流程：

`分析 → 计划 → 独立计划审核 → 开发 → 测试 → 独立代码审核 → 整改 → 重测 → 本地验收 → 完成报告 → 停止等待用户审核`

本模式默认不 commit、不 push。用户审核并明确批准后，才允许执行：

`commit → push GitHub`

一级风险也不能绕过用户审核停点。

审核后提交模式的实现内环严格停在⑦“整改、重测、文档同步、本地验收”；⑧ `commit → push`、C8 及其后的网页复审、Pre-Integration、RC 和 C15 最终集成均须等待用户另行批准。

### 4.2 连续工作模式

连续工作模式可由当前任务明确选择；对 `TASK_DISPATCH = PRODUCT_DELIVERY`，任务自动从流程 C C0 进入，P 支持 C2/C3 设计与对抗审核，C5 生成范围 X 后由任务派发自动转为连续模式。用户为当前任务指定审核后提交或只读模式时，后者优先。非产品交付任务的等价意图包括：

- 进入连续工作模式；
- 持续完成当前阶段；
- 无需逐切片等我确认；
- 其他明确允许在已批准范围内连续推进的表达。

连续工作模式的固定外环为：

`外环 1 审核现状 → 外环 2 阶段计划与事实对齐 → 外环 3 当前批准阶段循环（每个切片执行内环 ①→⑧） → 外环 4 阶段切换门 → 外环 5 批准范围总验收 → STOP`

- 外环 1：审核当前源码、文档、Git 基线、测试证据、风险和外部阻断，区分已确认问题与推测。
- 外环 2：使当前阶段计划、冻结范围、验收标准和真实事实对齐；出现冲突时先按第 14 节报告，不得静默改写。
- 外环 3：只在用户已批准的阶段、任务和范围内运行当前阶段循环；每个切片必须完整执行内环 ①→⑧。
- 外环 4：对 `PRODUCT_DELIVERY`，只以 C5 冻结的 Implementation Scope X 判断下一阶段。下一阶段已明确属于 X 时，重新核对 Freeze、风险、计划、验收标准和全部硬门后继续，不得为 X 内每个阶段重新要求用户批准；下一阶段不属于 X 时 STOP，并重新建立 Product Intent Envelope P。roadmap、历史计划或已完成当前阶段均不能替代 X。非 `PRODUCT_DELIVERY` 任务仍须获得适用的明确批准。
- 外环 5：按已批准范围完成总验收；总验收后 STOP，不自动启动新的阶段或切片。

内环 ①→⑧：

| 步骤 | 内容 |
| --- | --- |
| ① | 基线：锁定分支、SHA、工作树和外部条件。 |
| ② | 计划：明确范围、非目标、架构约束、验收标准和必需验证。 |
| ③ | 独立计划审核：尝试否定计划，修订并冻结后才能开发。 |
| ④ | TDD 开发：涉及行为变更或 Bug 修复时执行 `RED → 最小实现 → GREEN → 旧回归`。 |
| ⑤ | 测试 / Runtime：按影响范围执行定向、全量或运行时验证。 |
| ⑥ | 独立代码审核：检查正确性、范围、安全边界、兼容性和回归风险。 |
| ⑦ | 整改、重测、文档同步、本地验收：关闭已确认问题并记录当前证据。 |
| ⑧ | `commit → push`：只在连续模式且属于当前明确授权范围时执行。 |

外环 5 的总验收按批准范围覆盖涉及的 Go、React、SQLite、FFmpeg、Docker、Runtime、必要的 Redroid/设备，以及文档/Git 一致性；不涉及的项目写 `未运行`，缺少真实环境或授权的项目写 `【阻断】`。连续工作模式只取消每个切片等待用户确认的停点，不能降低内环门禁。

#### 4.2.1 Standing Full Delivery Authorization

`FULL_DELIVERY_DELEGATION = STANDING_AUTHORIZATION` 是第 1.2 节长期政策在连续工作模式和范围 X 内的授权标记，不是第四种工作模式。它表示用户已将范围 X 内的常规技术决策、Issue、普通开发分支、commit、push、PR 与 Review 闭环交给 Local Codex；不得在每个 Slice、数据库/Schema 的非破坏性设计、并发模型、测试方法、普通 Bug 修复或正常 Git 动作前重新索要技术批准。

在范围 X 内，Local Codex 可以决定技术架构、实施方案、切片顺序、Bug 修复、测试、普通重构、数据兼容和回滚、Issue 拆分、分支/PR、commit/push，以及是否再次请求 Web A 或升级为 Web B。Browser Relay 的 `P_DESIGN_RELAY` 只能在 `TASK_DISPATCH = PRODUCT_DELIVERY`、`PRODUCT_DELIVERY_WITH_WRITE_OUTCOME = TRUE`、`RESOLVED_WORK_MODE = P_PRE_FREEZE`、`EXPLICIT_MODE_OVERRIDE = NONE`、Flow C=A_DESIGN/B_REVIEW、P 的最小披露、`GATED_CANDIDATE_* = NOT_CREATED` 和 Relay Preflight 均通过时发送设计或复审请求，不继承实现或 Git 权限；`X_DELIVERY_RELAY` 只能在第 5 节范围 X 内、连续工作模式和 Relay Preflight 均通过时继承这一授权。Preflight 失败不得假定浏览器、账号、Project、模型或网页输出可用。

Standing Authorization 不覆盖三级 Freeze、项目 Overlay、真实 NAS/fnOS 写操作、用户媒体删除、破坏性 SQLite Migration、未授权长时间 FFmpeg、Docker 生产变更、真实 Android/Redroid 操作、凭证/付费/生产授权、范围 X 之外的工作、force push、历史重写、绕过分支保护、auto-merge、C14 用户最终产品验收或 C15 之前的最终集成。C12.5 只作 Pre-Integration；稳定分支的最终正常集成仍须在 C14 通过后遵循 C15 与第 15 节的显式门禁。

#### 4.2.2 P_PROJECT_BOOTSTRAP 与两阶段 Relay Preflight

`P_PROJECT_BOOTSTRAP` 不继承 4.2.1 的连续工作模式或 Standing Authorization；它只是 `RESOLVED_WORK_MODE = P_PRE_FREEZE` 时选中的 Web Provider 发送设计或复审 Prompt 前的受限网页基础设施动作。`BOOTSTRAP_PREFLIGHT` 不要求当前 Project 已存在，但在搜索、复用或创建前必须持久化并逐项核验以下完整授权合同：`TASK_DISPATCH = PRODUCT_DELIVERY`、`PRODUCT_DELIVERY_WITH_WRITE_OUTCOME = TRUE`、Flow C=A_DESIGN/B_REVIEW、P ID/Version 已建立、`Freeze Reference = PENDING`、`X = NOT_CREATED`、`EXPLICIT_MODE_OVERRIDE = NONE`、派发结果为 `RESOLVED_WORK_MODE = P_PRE_FREEZE`、`MODE_SOURCE` 已记录且与该解析一致，以及 `GATED_CANDIDATE_SHA/TREE/SOURCE = NOT_CREATED`。它还核验浏览器可调用、`chatgpt.com` 可访问、账号正确、普通 Chat、Pro 可用、P 与当前 Web Provider 可确认、Expected Project 精确名称、Relay Lock、`.ai/` 忽略状态以及登录/额度/安全阻断均不存在。账号、P、Provider 或 Expected Project 身份不确定时统一输出 `【网页项目阻断】`，不得继续搜索、创建或退回全局 Chat。

Bootstrap 阶段搜索当前角色的精确 Project 名称：零个匹配时才允许创建；一个且 ID/URL 与角色映射唯一匹配时复用，不得重复创建；多个同名或无法证明唯一 ID/URL 时输出 `【网页项目阻断】`。创建前必须持久化唯一的 Bootstrap Transaction/Intent，并将 Project 创建状态写为 `CREATE_IN_FLIGHT`；创建响应、浏览器或状态发生未知时写为 `CREATE_UNKNOWN`，重启后只能先重新搜索并核验，禁止盲目再次创建。搜索到唯一且完整核验的创建结果才可写为 `CREATED_CONFIRMED`；无创建动作但复用唯一正确 Project 时写为 `REUSED_CONFIRMED`。创建时只能设置 Project-only memory、写入最小项目说明和仓库边界，并在重新进入设置后核验精确名称、Project ID/URL、memory 和设置传播，然后更新或初始化 `project-map.json`。创建或复用后必须重新执行 `FULL_RELAY_PREFLIGHT` 的 Project 检查点；在 Project 内创建新 Chat 后补齐 Chat 检查点，后者必须核验 Chat Project ID、Chat Title、`Interface = Chat`、`Work Mode = Not Selected`、`Model = Pro`、`Fallback = false`、Prompt SHA256、`Send Status = NOT_SENT` 和 Retry Count。只有两个检查点都通过，最终 Full Preflight 才能为 `PASS`，随后发送 Prompt。

该例外的成功只表示选中的 Web Provider 网页基础设施已准备好，不表示 P 已 Freeze、X 已创建、业务代码/Issue/Git/数据库/FFmpeg/NAS/Docker/设备已获授权，也不改变 `FF_ONLY`、`GATED_CANDIDATE_SHA` 或事务化 C15 最终集成门禁。

### 4.3 只读模式

用于项目分析、阶段规划、架构设计审核、计划审核、代码审核、对抗性审核、问题验证和外部证据检查。

只读模式不修改业务代码，不 commit，不 push。除非用户明确扩大范围，不把审核动作变成实施动作。

### 4.4 连续模式强制停止条件

出现以下任一情况，连续模式必须停止并等待用户裁决：

- 对 `PRODUCT_DELIVERY`，下一阶段不属于 C5 冻结的范围 X；对其他任务，下一阶段未获适用的明确批准；
- 出现三级风险变化、`【架构冲突】`、`【计划冲突】` 或 `【外部条件阻断】`；
- 发现当前范围之外的新 P0/P1；
- 必需测试失败或本地验收失败；
- 需要修改正式需求或已冻结架构；
- 需要破坏性数据库操作、force push、重写历史、绕过分支保护或 auto-merge；
- 需要未授权真实 NAS、fnOS、外部系统、账号、证书、密钥或生产权限。

## 5. 流程 C：Codex 主导的多端技术设计与完整交付

流程 C 是流程 A（审核整改）和流程 B（阶段开发）的上层编排器：它判断何时需要调用 A 或 B，并将用户需求收敛为可运行、可验证、可交接的软件。流程 C 不得跳过风险分级、三级 Freeze、测试、证据、安全红线或项目 Overlay。

### 5.1 A/B 双审与 Provider 路由

现行唯一合同为：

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
CANDIDATE_TEST_IDENTITY_GOVERNANCE = PASS | CHANGES_REQUIRED | BLOCKED
~~~

#### A：主设计 / 主审核

`A_PROVIDER = LOCAL_CODEX_A | WEB_A`

A 负责产品需求技术化、方案和计划主审、架构审查、阶段代码或实现主审以及阶段最终技术验收。`LOCAL_CODEX_A` 可以由 Local Codex 的主设计上下文承担；`WEB_A` 只有在风险、阶段边界或用户要求需要网页主审时才启用。

#### B：独立复审

`B_PROVIDER = LOCAL_CODEX_B | WEB_B`

B 负责独立反证 A 的结论、本地可实施性审核、计划复审、代码审核、测试和 Runtime 证据审核、Finding 复核和修复复核。默认使用 `LOCAL_CODEX_B`；它必须是独立 Subagent、独立会话或新的只读审核上下文，不得同步修改代码、先看实现者最终结论后机械同意，或把自测结果当成独立审核。无法满足独立性时才升级为 `WEB_B`。

#### Local Codex Orchestrator

Local Codex Orchestrator 负责选择 A/B Provider、综合 A/B 证据、最终技术裁决、Freeze、开发、测试、整改、GitHub 流程、RC 和最终交付。A/B 结论均为技术意见，最终决定始终由 Local Codex Orchestrator 根据真实代码、测试、Runtime、数据库、设备和冻结契约作出。

Provider 默认路由如下：

| 风险 | A_PROVIDER | B_PROVIDER | 网页使用规则 |
| --- | --- | --- | --- |
| L1：小型文档、小 Bug、小型测试、局部可逆重构 | `LOCAL_CODEX_A` | `LOCAL_CODEX_B` | 不强制调用网页；A/B 必须使用不同上下文。 |
| L2：跨模块功能、重要 Bug、阶段切片、较大重构 | `WEB_A` | `LOCAL_CODEX_B` | 设计和阶段完成可由 Web A 主审；每个 Slice 默认只由 Local B 审核。 |
| L3：Schema、Migration、事务、状态所有权、安全、隐私、协议、实时链路、数据恢复、设备或正式 Release | `WEB_A` | `LOCAL_CODEX_B` | Web A 负责高风险主审；仅在升级条件满足时将 B 切换为 Web B。 |

以下情况可以将 `B_PROVIDER` 从 `LOCAL_CODEX_B` 升级为 `WEB_B`：Local B 无法建立独立上下文、A/B 严重冲突、Local B 缺少必要证据读取能力、高风险边界需要第二个外部上下文或用户明确要求外部双审。不得因为属于 L3 自动增加 Web C。

Web A Project 为 `new_docket_cut-Web-A`，Web B Project 为可选的 `new_docket_cut-Web-B`；二者必须使用相互隔离的 Project-only memory。已有 Web-C Project 不删除、不自动迁移历史聊天，只在状态和历史文档中记录为 `LEGACY_WEB_C_REFERENCE`，不得作为当前 Project、Preflight、阶段验收或发布条件。网页技术委员会只能给出技术意见，不能直接修改本地代码、Git、Issue、PR 或外部环境状态。

B 的重点反证范围保持不变：DB 与文件系统一致性、陈旧 goroutine/task、取消和超时、半成品被标为成功、FFmpeg 进程泄漏与临时文件、canonical path/符号链接/项目归属、AI 输出直接写入和 LLM fail-open、React 异步竞态、PWA 与 Android 差异，以及 mock 掩盖真实环境。

#### 最终候选测试与 Tree 同一性

开发工作区测试只用于反馈，统一记录为：

~~~text
DEVELOPMENT_TEST_RESULT: PASS | FAIL | BLOCKED
~~~

`DEVELOPMENT_TEST_RESULT` 不能直接授权 Local B 最终 `PASS`、commit、push 或生成 `GATED_CANDIDATE_SHA`。最终候选必须固定按以下顺序闭环：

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

候选暂存只能使用 `git add -- <候选文件清单>`，禁止 `git add -A` 和 `git add .`。至少必须执行：

~~~powershell
git diff --cached --check
git diff --cached --name-status
git diff --cached --binary
git write-tree
~~~

最终测试必须在临时 worktree、临时 commit 或其他可以证明源码完全来自 `reviewed_index_tree_sha` 的隔离环境中执行。临时 commit 只用于测试，不是候选 commit，不得 push：

~~~powershell
$reviewedTree = git write-tree
$parent = git rev-parse HEAD
$testCommit = git commit-tree $reviewedTree -p $parent -m "candidate-test-$reviewedTree"
git worktree add --detach <temporary-worktree> $testCommit
$testedSourceTree = git -C <temporary-worktree> rev-parse "HEAD^{tree}"
if ($testedSourceTree -ne $reviewedTree) { throw "【候选测试同一性阻断】" }
~~~

测试环境不得把生成文件写回候选工作树；测试前后必须保存以下不可变证明：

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

不能在隔离环境完成的 Runtime、数据库、APK、NAS 或设备验证，必须另外绑定：

~~~text
source_tree_sha:
artifact_digest:
runtime_environment:
database_or_schema_reference:
device_identity_or_evidence_level:
result:
~~~

这些 Runtime/外部证据必须绑定当前候选，满足 `source_tree_sha = tested_source_tree_sha = reviewed_index_tree_sha = local_commit_tree_sha = upstream_tree_sha = remote_commit_tree_sha`；存在产物时还必须满足 `artifact_digest = tested_artifact_digest = candidate_artifact_digest`。任一等式不成立、来源不明或只能由旧 APK、旧日志、Mock、Host 或替代环境证明时，输出 `【候选测试同一性阻断】`。

候选放行必须满足。下列 Local B binding 中的 `reviewed_tree_sha` 只是 `reviewed_index_tree_sha` 的别名，不得作为独立 Tree 输入：

~~~text
tested_source_tree_sha = reviewed_index_tree_sha = local_commit_tree_sha = upstream_tree_sha = remote_commit_tree_sha
~~~

存在构建产物时还必须满足 `tested_artifact_digest = candidate_artifact_digest`。任一 Tree、产物摘要、环境或证据范围不一致时，必须输出 `【候选测试同一性阻断】`，不得进入 `B_REVIEW: PASS`、`GATED_CANDIDATE_SHA`、Web 审核、RC 或 Issue Close。`B_PROVIDER = LOCAL_CODEX_B` 时，除上述测试 attestation 和 Tree 等式外，还必须满足 `LOCAL_B_REVIEW_ATTESTATION`、`LOCAL_B_COMMIT_BINDING`、`LOCAL_B_REMOTE_BINDING`、`LOCAL_B_CANDIDATE_BINDING` 全部为 `PASS`；`B_PROVIDER = WEB_B` 时不要求 Local B attestation，但候选测试 attestation 和 `tested_source_tree_sha = reviewed_index_tree_sha` 必须在 commit/push 和 Web B 远端审核前成立。测试或生成器改变 tracked 文件时，旧 snapshot、测试 attestation、Local B 审核和全部后续 binding 立即失效，必须重新暂存、测试和审核。

Local B 最终审核必须使用独立只读上下文，逐项检查 Freeze/Scope、Overlay、reviewed Tree、完整 staged binary diff、`CANDIDATE_TEST_ATTESTATION`、测试命令/结果、环境指纹、证据限制，以及适用的 Runtime、数据库、APK、NAS、设备和产物证据；不能用开发工作区测试、Mock、旧 SHA、旧产物或替代环境代替当前候选 Tree 的证据。`B_PROVIDER = WEB_B` 时，Web B 远端审核也必须引用同一候选测试 attestation、Tree、产物和这些证据限制；不把 Local B attestation 当作 Web B 的替代。

#### Local B 候选身份绑定

Local B 的 dirty diff 观察与最终可放行复审不是同一状态。开发期间的建议只能记录为：

~~~text
LOCAL_B_PRELIMINARY_REVIEW: ADVISORY
status: PASS_WITHOUT_BINDING | CHANGES_REQUIRED | BLOCKED
~~~

`PASS_WITHOUT_BINDING` 不得授权 commit、push、C11、RC、Issue Close 或生成 `GATED_CANDIDATE_SHA`。当 `B_PROVIDER = LOCAL_CODEX_B` 时，凡用于提交、推送或发布候选的最终 B `PASS`，必须由独立的 `LOCAL_CODEX_B` 只读上下文审核一个候选文件白名单对应的不可变 staged index tree 和该 Tree 的候选测试证据；当 `B_PROVIDER = WEB_B` 时，不要求 Local B attestation，但必须先完成精确暂存、`git write-tree` 和候选 Tree 隔离测试，再走本地验证、commit/push、远端 SHA/Tree 核验和 `WEB_REMOTE_HANDOFF_GATE` 后的 Web B 完整复审。Local B 路径下，Orchestrator 必须先完成实现和开发测试反馈，再按“精确暂存 → git write-tree → 候选 Tree 隔离测试 → Local B 复审”的顺序执行；不得使用 `git add -A` 或 `git add .`，且不得在 Local B 审核期间修改代码、工作区、index、patch、commit 或 push。

最终复审前必须执行：

~~~powershell
git diff --cached --check
git diff --cached --name-status
git diff --cached --stat
git diff --cached --binary
git write-tree
~~~

`git write-tree` 的结果是 `REVIEWED_INDEX_TREE_SHA`；完整 `git diff --cached --binary` 的 SHA256 是 `reviewed_diff_sha256`。必须记录以下不可变对象：

~~~text
LOCAL_B_REVIEW_SNAPSHOT
snapshot_id:
repository:
branch:
base_sha:
expected_parent_sha:
reviewed_index_tree_sha:
reviewed_diff_sha256:
reviewed_files:
reviewed_scope:
required_tests:
test_evidence:
created_at:

LOCAL_B_REVIEW_ATTESTATION
status: PASS | CHANGES_REQUIRED | BLOCKED
snapshot_id:
reviewed_base_sha:
reviewed_index_tree_sha:
reviewed_diff_sha256:
reviewed_files:
reviewer_context_id:
review_findings:
required_tests_checked:
evidence_limits:
reviewed_at:
~~~

当 `B_PROVIDER = LOCAL_CODEX_B` 时，只有 `CANDIDATE_TEST_ATTESTATION.status = PASS`、`tested_source_tree_sha = reviewed_index_tree_sha` 且 `LOCAL_B_REVIEW_ATTESTATION.status = PASS` 才能进入 C8 commit。PASS 后设置 `LOCAL_B_REVIEW_STATE = FROZEN_FOR_COMMIT`；commit 前再次执行 `git write-tree`、`git diff --cached --check` 和 `git diff --cached --name-status`，当前 index tree 必须等于 `reviewed_index_tree_sha`，否则为 `INVALIDATED`，必须重新实现、重测、暂存并重新 Local B。commit 后要求 `HEAD^ = expected_parent_sha` 且 `HEAD^{tree} = reviewed_index_tree_sha`，并记录：`B_PROVIDER = WEB_B` 时不要求 Local B attestation，而是先确认候选测试 attestation 和 `tested_source_tree_sha = reviewed_index_tree_sha`，再按 `WEB_REMOTE_HANDOFF_GATE` 完成本地验证、commit/push 和远端核验后进入 Web B 审核。

~~~text
LOCAL_B_COMMIT_BINDING
status: PASS | MISMATCH | BLOCKED
snapshot_id:
reviewed_tree_sha:
commit_sha:
commit_parent_sha:
commit_tree_sha:
bound_at:
~~~

commit binding 通过后才允许 push。push 后必须核验 tracking upstream、当前分支远端 ref、local commit tree 和 GitHub 可读的 remote commit/tree，记录 `LOCAL_B_REMOTE_BINDING`；只有 `commit_sha = upstream_sha = remote_branch_sha` 且 `reviewed_tree_sha = local_commit_tree_sha = upstream_tree_sha = remote_commit_tree_sha` 才能为 `PASS`。C9 的 Local B 路径随后只执行 `LOCAL_B_CANDIDATE_BINDING`，不重复第二次完整内容审核：

~~~text
LOCAL_B_CANDIDATE_BINDING
status: PASS | MISMATCH | BLOCKED
snapshot_id:
review_attestation_status:
reviewed_tree_sha:
commit_binding_status:
remote_binding_status:
review_sha:
review_sha_tree:
verified_at:
~~~

commit 与远端 binding 的最小核验命令为：

~~~powershell
git rev-parse HEAD
git rev-parse "HEAD^"
git rev-parse "HEAD^{tree}"
git fetch origin
git rev-parse '@{u}'
git rev-parse "@{u}^{tree}"
git ls-remote --heads origin <current branch>
~~~

还必须通过 GitHub API 或 `gh` 读取远端 commit/tree，记录 `remote_branch_sha` 和 `remote_commit_tree_sha`；只证明 SHA 可达而未证明 tree 等式时，binding 仍为 `MISMATCH` 或 `BLOCKED`。

当 `B_PROVIDER = LOCAL_CODEX_B` 时，只有以下状态同时为 `PASS`，才可输出 `B_REVIEW: PASS`、`GATED_CANDIDATE_SHA = Review SHA`、`GATED_REVIEW_TYPE = CODE_REVIEW`：

~~~text
CANDIDATE_TEST_ATTESTATION.status = PASS
tested_source_tree_sha = reviewed_index_tree_sha
LOCAL_B_REVIEW_ATTESTATION.status = PASS
LOCAL_B_COMMIT_BINDING.status = PASS
LOCAL_B_REMOTE_BINDING.status = PASS
LOCAL_B_CANDIDATE_BINDING.status = PASS
~~~

任一不一致必须输出 `【候选测试同一性阻断】` 或 `【Local B 候选同一性阻断】`，不得进入 C11、RC、Web A/Web B 或 Issue Close。`B_PROVIDER = WEB_B` 时由 Web B 的远端审核产生 B_REVIEW，但候选测试 attestation 和 Tree 绑定仍是 Web B 远端 Gate 的前置条件，不得把 Local B snapshot 当作 Web B 远端 Gate 的替代。`CHANGES_REQUIRED`、任意候选内容变化、commit hook/formatter/generator 改变 tree 或每轮 C10 Fix 都必须生成新的 `snapshot_id`、reviewed tree、tested source tree、diff SHA、attestation、commit binding 和 remote binding，旧 PASS 不得复用；无法隔离用户 WIP 或证明 reviewed files 与暂存范围一致时必须使用独立 worktree，不得 reset、unstage、stash 或删除用户内容。设计、计划或 Freeze 文档若 Local B PASS 将用于后续 commit/push，也必须采用同一候选测试和 staged snapshot 规则。

### 5.2 C0～C15 编排

| 编号 | 阶段 | 责任与门禁 |
| --- | --- | --- |
| C0 | 用户需求接入 | `TASK_DISPATCH = PRODUCT_DELIVERY` 时自动进入流程 C；用户以产品语言说明目标、场景、期望和不可接受结果，Local Codex 建立带 P ID/版本的 Product Intent Envelope P。 |
| C1 | 真实项目基线 | Local Codex 核对仓库、分支、SHA、工作树、upstream、当前证据、动态状态和红线。 |
| C2 | A 主设计 | A 以 P 为冻结前最小必要输入，提供需求、架构和阶段方案，附范围、非目标、验收和风险；`A_PROVIDER = LOCAL_CODEX_A` 时由独立本地主设计上下文完成，`A_PROVIDER = WEB_A` 时先通过 `WEB_REMOTE_HANDOFF_GATE`，缺失 Web A Project 时只可先执行 `P_PROJECT_BOOTSTRAP`，P 不授权实施。 |
| C3 | B 独立设计复审 | B 以同一 P 版本独立反证 C2；`B_PROVIDER = LOCAL_CODEX_B` 时未用于后续 commit 的 dirty diff 只能形成 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY`，若结论将用于提交则必须绑定 staged snapshot；`B_PROVIDER = WEB_B` 时必须读取包含 A 设计候选/Proposal 的 `C2_DESIGN_HANDOFF_SHA` 并通过网页硬门；不得退回全局 Chat。 |
| C4 | 本地可实施性与裁决 | Local Codex 用当前源码、测试、Runtime、数据库和外部事实作技术裁决。 |
| C5 | Freeze 与 Scope X | Requirements、Architecture、Plan 和 P reference 同时冻结并编译为 Implementation Scope X；`PRODUCT_DELIVERY` 任务派发自动转为连续模式，显式审核后提交/只读指令仍优先。 |
| C6 | Issue / Slice | 已冻结审核问题按流程 A 创建 Issue；已冻结阶段工作按流程 B 建立 Slice。候选 Finding 不得在此直接创建 Issue。 |
| C7 | 本地闭环 | Local Codex 开发、开发测试反馈、候选 Tree 隔离测试、Local B 初步建议或最终 staged-tree 复审、整改和本地验收；开发测试和初步建议均不产生候选资格。 |
| C8 | Review SHA 交接 | `B_PROVIDER = LOCAL_CODEX_B` 时，只有候选测试 attestation 为 `PASS`、`tested_source_tree_sha = reviewed_index_tree_sha`、`LOCAL_B_REVIEW_ATTESTATION: PASS` 且 index tree 与 reviewed tree 相等，才可执行 `commit → commit binding PASS → push → remote binding PASS → PR`，产生 `Review SHA`；`B_PROVIDER = WEB_B` 时也必须先有候选测试 attestation 和 reviewed Tree 证明，再按 Web Remote Gate 的本地验证、commit/push 和远端核验顺序产生 `Review SHA`。审核后提交模式必须严格在 C7/内环⑦停止等待用户批准。 |
| C9 | B 候选复审/身份绑定 | `B_PROVIDER = LOCAL_CODEX_B` 时，候选测试 attestation 和 Tree 等式成立后不重复完整内容审核，只执行 `LOCAL_B_CANDIDATE_BINDING`，证明 Local B 已审 tree、commit tree 和 GitHub remote tree 完全相等；`B_PROVIDER = WEB_B` 时必须先完成候选测试 attestation，再通过 `WEB_REMOTE_HANDOFF_GATE` 和 `REMOTE_INPUT_IDENTITY_CHECK` 审核同一 SHA/Tree 范围；只有适用绑定全部 `PASS` 才能输出 `B_REVIEW: PASS` 进入 C11，`CHANGES_REQUIRED` 进入 C10，`BLOCKED` 或同一性不一致停止。 |
| C10 | 整改、Fix SHA 与 B 修复复审 | Local Codex 验证有效 Finding、整改、开发测试反馈、重新生成候选 Tree 并在隔离环境重测，明确 Fix 文件；`B_PROVIDER = LOCAL_CODEX_B` 时按“精确暂存 → 新候选测试 attestation → 新 staged snapshot → 新 PASS → commit → commit binding PASS → push → remote binding PASS → Fix SHA → candidate binding”执行，`B_PROVIDER = WEB_B` 时按候选 Tree 重测 → 本地验证 → commit/push → 远端核验 → Web Remote Gate 重新交接；随后审核 `Review SHA → Fix SHA`，旧 attestation 不得覆盖新提交。 |
| C11 | A 阶段验收 | `A_PROVIDER = LOCAL_CODEX_A` 时由 Local A/Orchestrator 基于当前候选、证据和 Freeze 验收；`A_PROVIDER = WEB_A` 时先绑定已 push 且可读取的 `GATED_CANDIDATE_SHA/tree_sha` 并通过远端 Gate；适用的 Issue 最终验收不得被跳过。 |
| C12 | Local Codex 发布资格聚合 | Local Codex 根据 `A_STAGE_ACCEPTANCE`、`B_REVIEW`、Required Tests、RC Acceptance Contract、项目专项硬门和外部证据生成 `RELEASE_DISPOSITION`（`ELIGIBLE` / `RC_ONLY` / `BLOCKED`）；不再要求 Web C Release Gate。历史 Web C 结论只能记录为 `LEGACY_WEB_C_REFERENCE`，不得成为当前放行条件。 |
| C12.5 | Pre-Integration Gate | Local Codex 固化不可变 RC 验收合同，核验 RC Source SHA/Tree、目标稳定分支基线、目标基线祖先关系、`FF_ONLY` 策略、PR/checks/review/线程、Freeze、回滚与产物；只允许进入 C13，不得 merge 稳定分支。 |
| C13 | Release Candidate / 可运行产品交付 | Local Codex 仅按不可变 RC 验收合同准备可运行构建或部署产物、交接、回滚信息和未关闭风险；这不是 Final Release 或最终集成。 |
| C14 | 用户最终产品验收 | 用户仅验收不可变合同所绑定的 RC Source SHA、RC Tree、产物、验收标准版本与运行环境，并输出固定的 USER_PRODUCT_ACCEPTANCE 裁决。 |
| C15 | Final Integration / Release / Tag / Issue Close | 先 fetch 目标分支并消除漂移，再证明最终树和产物与已验收 RC 等价；只有 `C15_POST_INTEGRATION_ATTESTATION: PASS` 才允许显式正常集成、发布、Tag 或对应范围的 Issue Close。 |

正式网页 Provider 的 `WEB_REMOTE_HANDOFF_GATE`、远端 SHA/Tree、GitHub 可见性、`REMOTE_INPUT_IDENTITY_CHECK`、会话、模型、提示词、输出完成检测、Relay Preflight、持久中继状态和固定裁决字段由 [`AI-BROWSER-RELAY.md`](AI-BROWSER-RELAY.md) 规定。`A_PROVIDER = WEB_A` 或 `B_PROVIDER = WEB_B` 时，网页不能确认普通 Chat、Pro、正确账号/Project、额度、精确远端 SHA 或完整输出必须 fail-closed；Local Provider 不打开网页，但必须保持对应独立审核和本地证据门。

C2/C3 只有在对应 Provider 为 Web A/Web B 时，才在当前 Provider Project 查找前执行 `WEB_REMOTE_HANDOFF_GATE`；只有 `WEB_HANDOFF_STATUS` 为 `READY` 或 `NO_CHANGES_REUSE_REMOTE` 且远端可见性/可读性为 `PASS` 时，才按第 4.2.2 节执行 `BOOTSTRAP_PREFLIGHT → P_PROJECT_BOOTSTRAP → FULL_RELAY_PREFLIGHT(Project Checkpoint) → 新 Chat → FULL_RELAY_PREFLIGHT(Chat Checkpoint)`，随后发送首阶段为 `REMOTE_INPUT_IDENTITY_CHECK` 的正式 Prompt。只有该 Prompt 返回 `REMOTE_INPUT_IDENTITY: PASS` 后才可生成网页设计/审核结论；Full Preflight 或身份检查未通过不得继续。A 设计完成后，如 B 升级为 Web B，必须把 A 设计候选/Proposal 写入 P 允许的文档范围，通过 `P_REMOTE_HANDOFF_COMMIT` 产生并 push `C2_DESIGN_HANDOFF_SHA/tree_sha`；B 的 `WEB_HANDOFF_SHA` 固定为该 SHA，不得复用只含原始 P 的 SHA。Local B 的最终内容复审必须先绑定 staged tree，再进入 C8；C9 只做候选身份绑定，不为 Local B 创建中间 commit。A/B 不要求任何 Web-C Project 存在，后续 Web Provider 只在自身首次交接前初始化或复用精确 Project。

### 5.3 Review SHA 与 Fix SHA 的严格边界

`Review SHA` 是 C8 在 Local B 路径按“候选 Tree 隔离测试 → 最终 staged-tree 复审 → commit → commit binding PASS → push → remote binding PASS”完成后的真实目标 SHA；它不是 `Fix SHA`。Web B 路径不要求 Local B staged-tree attestation，但必须先绑定候选测试 attestation 和 reviewed Tree，再按本地验证 → commit/push → 远端核验 → `WEB_REMOTE_HANDOFF_GATE` 产生同一 `Review SHA`，再交 Web B 完整复审。C9 的 Local B `B_REVIEW` 只以 `LOCAL_B_CANDIDATE_BINDING` 证明 `Baseline SHA → Review SHA` 的已审 tree 与远端 tree 一致，不重复第二次完整内容审核；C9 的 Web B 路径仍以候选测试 attestation 和 `Baseline SHA → Review SHA` 为完整远端审核输入，不能用修复复审代替首次代码审核。

只有 C9 的有效 `B_REVIEW: CHANGES_REQUIRED` 进入 C10 后，整改、重测候选 Tree、重新 staged snapshot、Local B 新 PASS、commit、commit binding PASS、push 和 remote binding PASS 完成后产生的新 SHA 才是 `Fix SHA`。Local B 的修复路径仍先取得新的候选测试 attestation，再审核新的不可变 staged tree，按“commit → commit binding PASS → push → remote binding PASS”完成后，以 `LOCAL_B_CANDIDATE_BINDING` 绑定 `Review SHA → Fix SHA`；Web B 的修复路径按候选 Tree 重测 → 本地验证 → commit/push → 远端核验 → `WEB_REMOTE_HANDOFF_GATE` 后，以同一 SHA/Tree 范围进行完整远端复审。旧 SHA 的 snapshot、测试 attestation 或 Review 结论不能覆盖新提交。C9 直接 `B_REVIEW: PASS` 时，`Fix SHA = NOT_APPLICABLE`，不伪造修复复审。

`B_REVIEW: CHANGES_REQUIRED` 不是通过。它必须冻结未满足条件、回到 C10 验证/整改/候选 Tree 重测，并以新的 `snapshot_id`、reviewed tree、tested source tree、diff SHA、测试 attestation、commit binding 和 remote binding 在对应 Target SHA 上取得新的精确 `B_REVIEW: PASS`。`CHANGES_REQUIRED`、`BLOCKED`、候选测试同一性不一致或任一 Local B 候选同一性不一致都不得进入 C11、C12.5、C13、C14、C15 或触发任何 merge。

Local B 的四级绑定对象必须保持以下关系：

~~~text
LOCAL_B_REVIEW_ATTESTATION.status = PASS
LOCAL_B_COMMIT_BINDING.status = PASS
LOCAL_B_REMOTE_BINDING.status = PASS
LOCAL_B_CANDIDATE_BINDING.status = PASS

reviewed_tree_sha = reviewed_index_tree_sha
tested_source_tree_sha = reviewed_index_tree_sha
commit_tree_sha = reviewed_tree_sha
upstream_tree_sha = reviewed_tree_sha
remote_commit_tree_sha = reviewed_tree_sha
commit_sha = upstream_sha = remote_branch_sha = Review SHA | Fix SHA
~~~

存在构建产物时还必须满足 `tested_artifact_digest = candidate_artifact_digest`。任一候选内容变化都会使旧候选测试和 Local B PASS 失效；不得以“文件看起来相同”、`current HEAD`、旧 Prompt、旧 SHA 或仅有 commit/upstream SHA 相等替代等式证明。

#### 5.3.1 WEB_REMOTE_HANDOFF_GATE 与 Web Provider 远端身份

每个 `A_PROVIDER = WEB_A` 或 `B_PROVIDER = WEB_B` 的正式网页节点都必须先执行 `WEB_REMOTE_HANDOFF_GATE`。Local Codex Provider 不打开网页，但必须记录独立上下文和本地证据。Gate 至少记录：

~~~text
Repository / Branch / Upstream Ref:
Provider: WEB_A | WEB_B
Baseline SHA:
WEB_HANDOFF_SHA:
WEB_HANDOFF_TREE_SHA:
C2_DESIGN_HANDOFF_SHA / C2_DESIGN_HANDOFF_TREE_SHA:
Compare Base SHA:
HANDOFF_RELEVANT_DIFF: YES | NO
Handoff Scope / Handoff Files:
Artifact Digests:
Required Tests / Local Test Evidence:
Local Review Result:
Commit Status / Push Status:
WEB_REMOTE_VISIBILITY: PASS | PENDING | BLOCKED
GitHub Readability: PASS | PENDING | BLOCKED
Created At:
WEB_HANDOFF_STATUS: READY | NO_CHANGES_REUSE_REMOTE | COMMIT_REQUIRED | PUSH_REQUIRED | REMOTE_PENDING | BLOCKED
~~~

只有 `WEB_HANDOFF_STATUS = READY` 或 `NO_CHANGES_REUSE_REMOTE` 且远端可见性、GitHub 可读性均为 `PASS` 时才能打开正式网页 Chat。`HANDOFF_RELEVANT_DIFF = YES` 时，必须完成“本地修改 → 本地验证 → Local 独立审核 → 精确暂存 → commit → push → fetch → Branch/Upstream/HEAD/Tree/远端 branch ref 核验 → GitHub 可见性核验”的完整顺序；其中任一步失败都不得为调用网页提前提交。`HANDOFF_RELEVANT_DIFF = NO` 时直接复用当前 tracking upstream 的 SHA，不创建空 commit，不改变历史。

正式 Prompt 的第一阶段必须是 `REMOTE_INPUT_IDENTITY_CHECK`，并输出 `REMOTE_INPUT_IDENTITY: PASS | BLOCKED | MISMATCH`、Repository、Branch、Requested SHA、Observed SHA、Tree SHA、Compare Base、Files Read 和 GitHub Source。只有 Repository/Branch 一致、`Observed SHA = WEB_HANDOFF_SHA`、Tree 一致、目标文件确实从 GitHub 远端读取且没有旧 SHA 时，才可进入该节点的设计/审核；否则 fail-closed。

节点绑定固定为：A 使用 Web A 时，主设计使用 `P_HANDOFF_SHA`；B 升级为 Web B 时，必须先由 `P_REMOTE_HANDOFF_COMMIT` push 包含 A 结果的设计候选/Proposal，并产生 `C2_DESIGN_HANDOFF_SHA/tree_sha`，B 使用该 SHA 且 Compare Base 为 A 使用的 `P_HANDOFF_SHA`。B 代码复审使用 `Review SHA`，B 修复复审使用最新 `Fix SHA`；A 阶段验收使用当前已 push 的 `GATED_CANDIDATE_SHA/tree_sha` 及同一 RC identity/artifact digest。Local A/Local B 不执行网页 Gate；Local B 的最终内容复审发生在 C8 commit 前的 staged tree，C9 Local 仅做候选身份绑定。A/B 的相关 P/设计输入若有修改只允许 `P_REMOTE_HANDOFF_COMMIT` docs-only commit/push；没有相关修改不得空提交。

相关文件变化、新 commit、amend、rebase、cherry-pick、merge、目标分支漂移、产物摘要变化、测试证据对应 SHA 变化、P/X/Freeze/Review SHA/Fix SHA/Gated Candidate SHA 变化，都会立即使旧网页结论失效。失效后必须重新验证、commit、push、远端核验并新建适用 Chat；只有同一远端 SHA 且仓库无变化时，才允许在原 Chat 补全截断或缺失字段、进行一次澄清。

Gated Candidate 必须由实际候选测试、审核结果和完整身份绑定确定，不得用开发测试结果、历史 SHA、未审核的工作树或只相等的 commit/upstream SHA 替代：

~~~text
C9 直接 PASS：
CANDIDATE_TEST_ATTESTATION.status = PASS
tested_source_tree_sha = reviewed_index_tree_sha
GATED_CANDIDATE_SHA = Review SHA
GATED_REVIEW_TYPE = CODE_REVIEW
Fix SHA = NOT_APPLICABLE
LOCAL_B_CANDIDATE_BINDING = PASS（B_PROVIDER = LOCAL_CODEX_B 时）

C10 整改后精确 PASS：
CANDIDATE_TEST_ATTESTATION.status = PASS
tested_source_tree_sha = reviewed_index_tree_sha
GATED_CANDIDATE_SHA = 最新 Fix SHA
GATED_REVIEW_TYPE = FIX_REVIEW
LOCAL_B_CANDIDATE_BINDING = PASS（B_PROVIDER = LOCAL_CODEX_B 时）
~~~

C11 阶段验收、C12 发布资格、C12.5 RC 合同、C13、C14 用户验收和 C15 最终集成都必须绑定 `GATED_CANDIDATE_SHA`，并记录 `GATED_CANDIDATE_TREE_SHA` 与 `GATED_CANDIDATE_SOURCE`。A/B 在候选尚未创建时必须显式记录 `GATED_CANDIDATE_SHA: NOT_CREATED`。C10 发生整改时不得继续使用 Review SHA；B 直接通过时不得伪造 Fix SHA。候选 commit、树、来源或目标分支变化时，旧 Prompt、网页裁决和后续 Gate 立即失效，不能用 `current HEAD` 自动替代。

候选三元组的等式和来源固定为：

~~~text
GATED_CANDIDATE_SHA = rc_source_sha = PR HEAD
GATED_CANDIDATE_TREE_SHA = git rev-parse <GATED_CANDIDATE_SHA>^{tree} = reviewed_index_tree_sha = tested_source_tree_sha = rc_source_tree_sha
GATED_CANDIDATE_SOURCE = REVIEW_SHA | FIX_SHA | NOT_CREATED
~~~

C9 直接 `B_REVIEW: PASS` 时，三元组来源为 `REVIEW_SHA`；C10 精确 `B_REVIEW: PASS` 时，来源为 `FIX_SHA`；Local B 只有候选测试 attestation、Tree 等式和四级 binding 均为 `PASS` 时才能贡献该裁决；A/B 尚未创建候选时，SHA、tree、source 和候选测试 attestation 都必须显式记录为 `NOT_CREATED` 或 `NOT_APPLICABLE`。C9、C10、C12.5、C14、C15 和每个相关网页裁决必须逐项校验候选测试、三元组与 `rc_source_sha/tree_sha` 完全相等；存在构建产物时还要校验 `tested_artifact_digest = candidate_artifact_digest`。未适用字段必须显式为 `NOT_APPLICABLE`，不得留空或用其他 SHA 替代。

所有自动化节点还必须输出以下运行时交付聚合结果：

~~~text
FINAL_GOVERNANCE_VERDICT: PASS | CHANGES_REQUIRED | BLOCKED
UNATTENDED_MULTI_ENDPOINT_DELIVERY: PASS | CHANGES_REQUIRED | BLOCKED
CANDIDATE_TEST_IDENTITY_GOVERNANCE: PASS | CHANGES_REQUIRED | BLOCKED
~~~

聚合器只接受精确值，不得用前缀匹配或自由文本推断。`PASS_WITH_EXTERNAL_BLOCKERS`、`PASS_WITH_TECH_DEBT`、`RELEASE_DISPOSITION: RC_ONLY`、`B_REVIEW: CHANGES_REQUIRED`、`MANUAL_WEB_HANDOFF`、`未运行`、`UNKNOWN`、缺失字段、候选 SHA/树不一致、候选测试 attestation 缺失或不一致、远端 Gate 未通过或任何必需硬门阻断，都不能贡献运行时 `FINAL_GOVERNANCE_VERDICT: PASS`；只有所有适用固定裁决为无条件精确 `PASS`、`CANDIDATE_TEST_IDENTITY_GOVERNANCE: PASS`、`FINAL_TECHNICAL_DECISION: IMPLEMENT`、`RELEASE_DISPOSITION: ELIGIBLE`、当前候选和 RC 合同完全匹配、每个适用网页节点的远端 Gate/身份检查通过、必需验证有当前证据且外部硬门已闭合时，才能输出 `FINAL_GOVERNANCE_VERDICT: PASS`，并令 `UNATTENDED_MULTI_ENDPOINT_DELIVERY` 与其完全相等。条件通过应为 `CHANGES_REQUIRED`，外部/证据不可验证应为 `BLOCKED`。

`REMOTE_WEB_HANDOFF_GOVERNANCE` 是独立的静态治理合同审核结果，不是运行时交付聚合字段。只有静态审核确认三份治理文档完整、三文件边界明确、Web Provider 使用的 `WEB_REMOTE_HANDOFF_GATE` 必需记录、`WEB_HANDOFF_STATUS` 状态所有权、远端 SHA/Tree/可见性、首阶段身份核验、A/B 相关节点失效规则和 30 分钟输出恢复规则之间无冲突时，才能为 `PASS`；它不要求本轮实际执行 Web A/Web B、真实 ChatGPT 网页、业务测试或外部硬门，也不得把这些未运行项写成 `PASS`。

治理 Markdown 自动提交还必须单独输出 `CANDIDATE_TEST_IDENTITY_GOVERNANCE: PASS` 和 `LOCAL_B_IDENTITY_GOVERNANCE: PASS`。前者证明三份文档对开发测试反馈、候选 Tree 隔离测试、测试 attestation、产物摘要和测试/候选/commit/upstream/remote Tree 等式没有冲突；后者证明 Local B snapshot、commit binding、remote binding、candidate binding、Web B 升级分支和用户 WIP 边界没有冲突。这两个静态结果都不伪造业务测试或 Local B 运行时复审。只有 `REMOTE_WEB_HANDOFF_GOVERNANCE: PASS`、`CANDIDATE_TEST_IDENTITY_GOVERNANCE: PASS`、`LOCAL_B_IDENTITY_GOVERNANCE: PASS` 以及全部文档门禁同时通过时，才允许本轮治理 commit/push。

各节点的合法成功值和聚合优先级固定为：

~~~text
A_REVIEW: PASS | CHANGES_REQUIRED | BLOCKED
B_REVIEW: PASS | CHANGES_REQUIRED | BLOCKED
FINAL_TECHNICAL_DECISION: IMPLEMENT | REVISE | BLOCKED
A_STAGE_ACCEPTANCE: PASS | PASS_WITH_EXTERNAL_BLOCKERS | PASS_WITH_TECH_DEBT | FAIL
RELEASE_DISPOSITION: ELIGIBLE | RC_ONLY | BLOCKED
PRE_INTEGRATION_GATE: PASS | NOT_APPLICABLE
USER_PRODUCT_ACCEPTANCE: PASS
C15_POST_INTEGRATION_ATTESTATION: PASS

FINAL_GOVERNANCE_VERDICT priority: BLOCKED > CHANGES_REQUIRED > PASS
~~~

`A_REVIEW: PASS` 与 `B_REVIEW: PASS` 是 A/B 的无条件成功值；但 `B_PROVIDER = LOCAL_CODEX_B` 时，`B_REVIEW: PASS` 的前置条件必须包含四级 Local B binding 全部 `PASS`。`A_STAGE_ACCEPTANCE` 的两个 `PASS_WITH_*` 只能进入受限处置，不能直接产生 `RELEASE_DISPOSITION: ELIGIBLE`。`RELEASE_DISPOSITION: RC_ONLY` 只能交付同一 RC 合同供用户验收，`ELIGIBLE` 还必须满足 `PRE_INTEGRATION_GATE`、`USER_PRODUCT_ACCEPTANCE` 和 C15 最终集成证明。`PRE_INTEGRATION_GATE: NOT_APPLICABLE` 只有在没有 PR/merge、目标分支已指向同一 candidate 且同一 RC 合同和无 PR/merge 证据完整时才是该节点的成功值。未到达的后续节点标记 `NOT_APPLICABLE` 并不得按缺失处理；已适用节点缺失、值不合法或无法证明时为 `BLOCKED`。任一 A/B 或最终硬门为 `BLOCKED` 时最终为 `BLOCKED`；无阻断但有整改条件时为 `CHANGES_REQUIRED`；只有所有当前阶段适用成功值精确匹配且后续硬门均满足时才为 `PASS`。

### 5.4 C12.5 Pre-Integration Gate

Pre-Integration Gate 的 `rc_source_sha` 固定为：发生 C10 时 `rc_source_sha = expected head SHA = PR HEAD = Fix SHA`；C9 直接通过时 `rc_source_sha = expected head SHA = PR HEAD = Review SHA`。`rc_source_tree_sha` 必须由 `git rev-parse <rc_source_sha>^{tree}` 得到。required checks、适用 Review 结论和未解决 review thread 都必须对应该同一 `rc_source_sha`。

C12.5 必须在目标分支已 fetch 的事实上创建一条不可变的 `RC_ACCEPTANCE_CONTRACT`。合同至少记录：

~~~text
RC_ACCEPTANCE_CONTRACT:
scope_x:
freeze_reference:
rc_source_sha:
rc_source_tree_sha:
target_branch:
target_base_sha:
merge_strategy: FF_ONLY | NOT_APPLICABLE
artifact_name:
artifact_sha256 / deployment_revision:
acceptance_criteria_reference:
runtime_environment:
~~~

`target_base_sha` 是 C12.5 时已 fetch 的 `target_branch` SHA，且必须由 `git merge-base --is-ancestor <target_base_sha> <rc_source_sha>` 证明是 `rc_source_sha` 的祖先。`merge_strategy` 只能为 `FF_ONLY`；仅当 `target_branch` 已指向同一 `rc_source_sha`、确实无需 PR/merge 时才可为 `NOT_APPLICABLE`。祖先关系不成立、策略不是上述两者，或任何集成会改变 RC Tree 时，C12.5 为 `BLOCKED`；必须基于当前目标基线重建 RC、重新构建并重新 C14 验收，不得以非 fast-forward 的最终树继承原 RC 验收。构建产物必须记录 `artifact_name` 和 `artifact_sha256`，部署交付必须记录可复现的 `deployment_revision`；`acceptance_criteria_reference` 必须包含标准版本。合同字段缺失、修改、来源不一致或无法审计时，C12.5 同样为 `BLOCKED`，不得用后续文字补写或覆盖旧合同。

C12.5 输出 `PRE_INTEGRATION_GATE: PASS | FAIL | BLOCKED | NOT_APPLICABLE`。没有 PR 且冻结范围明确无需 merge 时，才允许 `NOT_APPLICABLE`，并记录具体原因、同一份 RC 验收合同、当前远端分支和无 PR/merge 证据；仍须完成同一 RC Source SHA 的测试、复审、Freeze、工作树和产物核验。有效的 `PASS` 或 `NOT_APPLICABLE` 仅表示可以进入 C13，不等于已合入，绝不授权 merge、Tag、发布或 Close。

C12.5 是 Pre-Integration，不得在 C14 用户验收前 merge 稳定分支。C14 只能验收不可变 RC 验收合同；`target_branch`、PR HEAD、`rc_source_sha`、`rc_source_tree_sha`、产物摘要/部署版本、验收标准版本或运行环境任一变化时，Pre-Integration 已陈旧，必须回到 C12.5，并按影响重新建立 RC 和 C14 验收。

### 5.5 用户介入与最终交付

除真实产品语义歧义、密码/2FA/CAPTCHA、付费或开通服务、私有账号/样例/业务数据、不可逆真实数据删除、高风险生产操作、Overlay 指定的外部授权、范围 X 完成或最终产品体验验收外，Codex 不得中断用户处理常规技术决策。所有询问必须使用产品语言。

C13 不等于“代码写完”、最终集成或 Final Release。C13 的 Release Candidate 只有在需求和 Freeze 未被破坏、所有 Slice 与验收标准有当前 SHA 证据、必需测试/Runtime/DB/设备验证完成、本地 B 复审通过、A 阶段技术/功能验收通过、`RELEASE_DISPOSITION: RC_ONLY | ELIGIBLE`、C12.5 的有效结果（`PRE_INTEGRATION_GATE: PASS`，或无 PR/merge 时有证据的 `NOT_APPLICABLE`）已取得、文档与 Git 一致、不可变 RC 验收合同完整、构建或部署产物可用、回滚明确且外部阻断未伪装为 PASS 时，才能交给用户 C14 验收。历史 Web C 结论只能作为 `LEGACY_WEB_C_REFERENCE`，不再是 C13 的必需条件。

C14 只能输出：

~~~text
USER_PRODUCT_ACCEPTANCE: PASS | FAIL | BLOCKED
~~~

该记录必须逐项绑定并等于同一份 RC 验收合同中的 `rc_source_sha`、`rc_source_tree_sha`、`artifact_sha256 / deployment_revision`、`acceptance_criteria_reference` 与 `runtime_environment`。任一字段缺失、不等、产物不可复现或验收环境变更时只能输出 `BLOCKED`，不得将体验结论继承到新 RC。C14 `FAIL` 或 `BLOCKED` 时，不得最终集成、发布、Tag 或提前 Close Issue；必须保留或回滚 Release Candidate，回到对应 Slice 整改并重新经过适用门禁。只有同一合同上的 `PASS` 才能进入 C15。

`A_STAGE_ACCEPTANCE: PASS_WITH_EXTERNAL_BLOCKERS` 或 `PASS_WITH_TECH_DEBT` 只能由 Local Codex 生成 `RELEASE_DISPOSITION: RC_ONLY`，并记录限制、影响范围、责任人、重新放行条件和回滚边界；不得借此生成 `ELIGIBLE`。`B_REVIEW: CHANGES_REQUIRED` 必须回到 C10 验证、整改、重测并重新复审；`BLOCKED` 不得进入 C11、C12.5、C13、C14 或 C15。该规则替代历史 Web C Release Gate（`LEGACY_WEB_C_REFERENCE`），不改变 RC、用户验收和事务化最终集成门禁。

事务化最终交付必须先建立精确的 `FINAL_INTEGRATION_CANDIDATE`，其值等于已通过适用审核且绑定 RC 合同的 `GATED_CANDIDATE_SHA`。稳定分支更新前必须完成：

~~~text
INTEGRATION_TRANSACTION_ID:
INTEGRATION_STATE: PREPARED | IN_FLIGHT | COMMITTED | ABORTED | UNKNOWN
target_old_sha:
target_new_sha:
integration_intent_sha256:
post_ref_sha:
release_state:
tag_state:
issue_close_state:
FINAL_INTEGRATION_CANDIDATE:
PRE_UPDATE_FINAL_ATTESTATION: PASS | FAIL | BLOCKED
TARGET_BRANCH_DRIFT: false | true
REMOTE_UPDATE_ATTESTATION: PASS | FAIL | BLOCKED
FINAL_INTEGRATION_ROLLBACK.status: NOT_REQUIRED | REQUIRED | PASS
post_integration_tests: PASS | FAIL | BLOCKED
~~~

`PRE_UPDATE_FINAL_ATTESTATION: PASS` 必须证明候选 commit/tree、产物摘要、验收标准版本、RC 合同和目标分支基线均一致；之后重新 fetch 并确认目标分支无漂移，才允许以 `FF_ONLY` 将目标分支更新到该精确 candidate。更新后必须核验远端 commit/tree 与产物摘要，并在最终 commit 上运行 `post_integration_tests`，取得 `REMOTE_UPDATE_ATTESTATION: PASS`。任一步失败都不得 Tag、Release 或 Close；恢复只能使用普通 revert commit/PR，禁止 force push、历史重写和 auto-merge。

集成必须按幂等顺序执行：只读准备 → 持久化不可变 Integration Intent → 携带精确 `target_old_sha` 的单次 `FF_ONLY` ref compare-and-swap update → 立即核验目标 ref/tree/产物/测试 → 仅验证成功后执行 Release/Tag/Close。远端 ref 更新必须以 `target_old_sha` 为 expected-old SHA；条件不匹配时设置 `TARGET_BRANCH_DRIFT = true`、`INTEGRATION_STATE = ABORTED`，不得重试同一事务，必须重建受影响的 C12.5、RC 和 C14 合同。若进程在 ref 更新或后置验证期间崩溃，恢复时先用远端 ref 与 `INTEGRATION_TRANSACTION_ID` 判断是 `COMMITTED` 还是 `UNKNOWN`；`UNKNOWN`、远端已更新但后置验证不完整或状态持久化失败时只能 `BLOCKED`，不得重复更新、Release、Tag、Close 或把状态猜成 PASS。`AUTO_MERGE = FORBIDDEN`；C15 即使在全部条件满足时也只允许显式的 fast-forward ref 更新，不允许 merge commit、`gh pr merge`、rebase 或 auto-merge。

C15 前必须再次 `git fetch` `target_branch`。若其当前 SHA 不等于 RC 验收合同的 `target_base_sha`，必须输出 `TARGET_BRANCH_DRIFT`，停止最终集成，并重新执行受影响的 C12.5、RC 构建和必要的 C14 用户验收。无漂移时才允许进行一次显式正常最终集成，并创建 `C15_POST_INTEGRATION_ATTESTATION`：

~~~text
C15_POST_INTEGRATION_ATTESTATION: PASS | FAIL | BLOCKED
accepted_rc_tree_sha:
target_base_sha:
final_commit_sha:
final_tree_sha:
merge_strategy: FF_ONLY | NOT_APPLICABLE
rc_to_final_tree_diff: EMPTY | NON_EMPTY | NOT_COMPUTED
final_artifact_digest / deployment_revision:
post_integration_tests:
~~~

`C15_POST_INTEGRATION_ATTESTATION: PASS` 的必要条件是：`accepted_rc_tree_sha = rc_source_tree_sha`；`final_commit_sha = rc_source_sha = FINAL_INTEGRATION_CANDIDATE`；`final_tree_sha = accepted_rc_tree_sha`；`rc_to_final_tree_diff = EMPTY`；`merge_strategy = FF_ONLY`，或已满足前述 `NOT_APPLICABLE` 条件；`PRE_UPDATE_FINAL_ATTESTATION = PASS`；`REMOTE_UPDATE_ATTESTATION = PASS`；`FINAL_INTEGRATION_ROLLBACK.status = NOT_REQUIRED`；`TARGET_BRANCH_DRIFT = false`；最终产物摘要或部署版本与已验收 RC 完全相同；并且 `post_integration_tests` 在 `final_commit_sha` 和同一 `runtime_environment` 上通过。任一树、提交、产物、部署版本、策略或测试证据不等价时，Attestation 必须为 `FAIL` 或 `BLOCKED`，不得 Release、Tag 或 Close。

## 6. 启动与基线

每个任务先执行：

~~~powershell
git status --short
git branch --show-current
git rev-parse HEAD
git remote -v
~~~

远程可能变化时执行：

~~~powershell
git fetch origin
~~~

随后完成以下判断：

- 脏工作树属于当前任务、用户 WIP、构建缓存还是未知内容；
- 当前基线 SHA、目标分支和当前工作模式是否允许 commit/push；
- 需要读取的源码、测试、配置、需求、设计和状态文档；
- 风险等级、非目标、验收标准和外部依赖；
- 可复用实现、共享核心文件和并行禁区。

`.codegraph/` 已存在时检查状态；代码变更后同步并复核。不存在时只报告缺失，不擅自初始化。

## 7. 本地工程闭环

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
13. 按工作模式决定 Git 行为。
14. 输出完成报告并执行停止规则。

计划完成不等于可以编码；必须先经过风险等级对应的独立审核与冻结。代码完成不等于可以提交；必须有当前测试、运行时证据和独立代码审核。

## 8. 流程 B：阶段开发

阶段开发解决“接下来做什么，以及怎么做”：

`稳定基线 → 当前状态分析 → 下一阶段选择 → A/B 架构方案 → 独立 A/B 计划审核 → 最终方案 → Local Codex 可实施性审核 → 必要时文档冻结 → 切片开发 → 本地 B 独立审核 → 本地验收 → 按工作模式决定 Git 行为 → 阶段验收`

阶段验收后进入第 4.2 节的外环 4：对 `PRODUCT_DELIVERY`，下一阶段属于 C5 已冻结 Scope X 时，重新核对 Freeze、风险、计划、验收标准和硬门后可以继续；不属于 X 时必须停止并重新建立 Product Intent Envelope P。其他任务仍须获得适用的明确批准。连续工作模式可以在其已批准范围内继续下一个切片，但不得根据 roadmap、历史计划或当前阶段完成自动跨出 Scope X。

三级任务的 A/B 方案至少比较：现有实现复用、数据和兼容性影响、安全边界、测试成本、回滚方式和未解决风险。选择结果必须可被独立审核，而不是只给出一个实现草图。

## 9. 计划、切片与冻结

每个切片必须明确：

- 切片编号和基线 SHA；
- 范围、进入条件和退出条件；
- 架构约束和非目标；
- 验收标准、必需测试与运行时验证；
- 文档影响、回滚边界和外部依赖；
- 共享文件、状态所有权和并行禁区。

切片必须能独立开发、测试、审核和回滚。共享的路由、配置、数据库事务、API 类型或全局状态不得由多个写入 Agent 并行修改。

整改前冻结：

- 问题和根因；
- 影响范围与架构约束；
- 非目标与验收标准；
- 必需测试和运行时验证；
- 回归与回滚风险。

## 10. 流程 A：独立审核、问题冻结与 GitHub Issue

正式审核解决两个问题：现有实现有没有问题，以及下一步方案能否安全实施。

正式审核整改流程：

`审核基线 → A 主审核（LOCAL_CODEX_A 或 WEB_A） → B 独立复审（LOCAL_CODEX_B，必要时 WEB_B） → Local Codex 只读验证 → 证据综合 → 问题冻结 → 创建 GitHub Issue → Local Codex 整改 → 本地独立代码审核 → 测试 / Runtime 验证 → 本地验收 → 按当前工作模式决定 Git 行为 → 适用的 B 修复复审（Local B 候选身份绑定或 Web B 远端复审） → A 最终技术验收 → 关闭 GitHub Issue`

问题使用 `P0`、`P1`、`P2`、`P3`。高价值问题应包含证据、触发条件、实际行为、预期行为、根因、影响和验收标准。同根因问题必须合并。

### 10.1 问题确认与 Issue 创建时机

第一次发现疑点时不创建 Issue。候选问题必须先完成以下步骤：

`A 主审核 + B 独立复审 + Local Codex 验证 + 证据综合 + 问题冻结`

只有完成上述步骤后才创建 GitHub Issue。这样可以避免误报污染 Issue、重复问题、未经确认的根因直接进入开发，以及把未冻结的判断误当作整改契约。

### 10.2 Issue 拆分原则与最低契约

Issue 按“根因 + 整改边界”拆分，不机械规定一条审核问题对应一个 Issue。同一根因的多个审核问题可以合并为一个 Issue，并在其中记录来源问题；不同根因或不同整改边界的问题必须分开。

每个 GitHub Issue 至少包含：

- 标题。
- 审核基线：Repository、Branch、Baseline SHA。
- 来源：A 审核问题、B 复审、Local Validation；记录实际 Provider。
- 严重度：`P0` / `P1` / `P2` / `P3`。
- `【已确认事实】`。
- 根因。
- 影响范围。
- 整改范围。
- 非目标。
- 架构约束。
- 验收标准。
- 必需验证。

整改完成后补充：

- Review SHA。
- Fix SHA（仅当 C10 确有整改提交时）。
- 测试证据。
- 修复复审。
- 最终技术验收。

不为本契约创建复杂 GitHub Issue 模板文件；本节是当前流程的最低内容要求。

### 10.3 Issue 生命周期与关闭门禁

Issue 生命周期为：

`OPEN → 已冻结 → 整改中 → Fix 已 push → 适用的 B 修复复审通过 → A 最终技术验收通过 → CLOSE`

审核后提交模式中，本地验收完成但用户尚未批准 Git 行为时，Issue 仍处于“整改中”，不得写成“Fix 已 push”。Local Codex 不能仅凭“修好了”、测试通过或 push 成功自行关闭 Issue；只有适用的 B 修复复审（Local B 候选身份绑定或升级后的 Web B 远端复审）和 A 最终技术验收都通过后才能关闭。该技术验收不替代流程 C 的 C14 用户最终产品验收。

当 Issue 属于流程 C 的完整产品交付范围时，`CLOSE` 的实际动作还必须在 C15 执行：C14 用户最终产品验收失败时不得提前 Close，必须回到对应 Slice 整改。独立的流程 A 整改 Issue 若不属于含 C14 的产品发布范围，仍按上述原有生命周期关闭，不凭本地或 push 证据提前关闭。

### 10.4 Issue 与三种工作模式

审核后提交模式：

`Issue → Local Codex 整改 → 本地验收 → 完成报告 → 停止等待用户审核 → 用户批准 →（B_PROVIDER=LOCAL_CODEX_B：staged snapshot/attestation；B_PROVIDER=WEB_B：本地验证）→ commit + commit binding → push + remote Gate → Local B 候选身份绑定或 Web B 修复复审 → A 最终技术验收 → 关闭 Issue`

连续工作模式：

如果用户已明确授权连续工作，且 Issue 属于当前已批准阶段和范围：

`Issue 整改 → 本地验收 →（B_PROVIDER=LOCAL_CODEX_B：staged snapshot/attestation；B_PROVIDER=WEB_B：本地验证）→ commit + commit binding → push + remote Gate → Local B 候选身份绑定或 Web B 修复复审 → A 最终技术验收 → 关闭 Issue → 下一已批准 Issue / 切片`

连续工作模式仍不能自动跨阶段。

只读模式只允许审核、复审、Local Validation 和 Issue 内容准备；不得修改业务代码，不得 commit，不得 push，也不得把候选问题直接标记为已冻结或已关闭。

方案作者不能作为唯一批准者。审核必须主动检查：

- 事实是否正确、是否有已有实现可复用；
- 是否重复实现、过度设计或扩大范围；
- 状态所有权、隐藏耦合、事务、并发和生命周期；
- 文件、数据库、临时文件的一致性与回滚；
- 安全边界、兼容性、错误脱敏和 LLM fail-closed；
- 测试是否覆盖根因及失败路径；
- 切片是否过大或无法独立回滚。

条件允许时优先使用独立聊天或 Subagent。独立审核不等于形式化复述，必须尝试推翻原方案。

## 11. 代码、测试与运行时验证

涉及行为改变或 Bug 修复时使用：

`RED → 最小实现 → GREEN → 旧回归`

不得删除断言、放宽阈值或用 mock 替代真实问题来制造通过。

开发工作区的测试结果只记录 `DEVELOPMENT_TEST_RESULT: PASS | FAIL | BLOCKED`，只用于反馈。任何用于候选放行的最终测试都必须在精确暂存后通过 `git write-tree` 固定 Tree，并在临时 worktree、临时 commit 或等价隔离清洁环境中运行；其来源必须完全等于 `reviewed_index_tree_sha`，并形成 `CANDIDATE_TEST_ATTESTATION`。测试或生成器改变 tracked 文件时，必须丢弃旧 snapshot 和 attestation，重新暂存、重测、复审并重新完成 Tree/产物绑定。没有候选测试 attestation 或无法证明 `tested_source_tree_sha = reviewed_index_tree_sha` 时，不得输出最终 B `PASS`、commit、push、`GATED_CANDIDATE_SHA`、Web 审核或 RC。

基础门禁：

~~~powershell
go test -tags test ./... -short -count=1 -timeout 300s
go vet -tags test ./...
staticcheck -tags test ./...

Set-Location web
npx.cmd vitest run --pool=threads --maxWorkers=1
npx.cmd tsc -b --pretty false
npm.cmd run build
~~~

按影响面增加 Docker/compose、浏览器、Redroid、Android、FFmpeg、SMB/NAS、Markdownlint 和 CodeGraph。运行时验证必须使用当前 SHA、当前配置和可追溯材料。

## 12. 证据等级与外部阻断

每条证据都必须标明实际等级：

- 单元 / 集成测试；
- 本地 Docker；
- 受控浏览器；
- Redroid；
- 受控 HTTPS；
- SMB 观测；
- 真实 NAS；
- 实体设备；
- 可信生产 HTTPS；
- 真机性能；
- 正式签名发布包。

低等级证据不得替代高等级验收。没有实际执行写 `未运行`；缺少目标环境、授权、账号、证书或材料写 `【阻断】`。

Redroid、mock、固定 fixture、桌面 Chromium、历史截图、受控 HTTPS 和 HTTP 客户端通过，都不能被写成实体设备、真实 NAS、可信生产环境或正式发布通过。

## 13. 项目安全与数据红线

详细规则见 [`PROJECT-AGENT-OVERLAY.md`](PROJECT-AGENT-OVERLAY.md)。以下规则不能降级：

- 用户媒体只能由用户触发清理或转移；不得静默删除。
- 路径必须同时校验数据目录、外部目录白名单、符号链接和项目归属。
- 客户端不得收到本机/NAS 路径、内部 URL、Secret、原始 LLM 响应或未脱敏错误。
- CORS、Cookie、WebSocket Origin、HTTPS 和认证边界不得为了联通性而弱化。
- LLM 输出必须经过服务端二次校验；非法计划不执行部分写入。
- 未授权不得对真实 NAS、fnOS、证书、账号、媒体或发布基础设施做破坏性写操作。
- 密钥、密码、Token、cookie、真实证书和 release keystore 不得进入 Git 或报告。

## 14. 网页交接与冲突处理

冻结后的范围、架构约束、非目标、验收标准、必需测试和基线 SHA 都是强约束。

如果外审或网页方案与本地当前事实冲突，允许报告：

- `【审核问题无效】`；
- `【架构冲突】`；
- `【计划冲突】`；
- `【外部条件阻断】`。
- `【基线冲突】`；
- `【远端交接阻断】`；
- `【远端同一性阻断】`；
- `【Local B 候选同一性阻断】`；
- `【候选测试同一性阻断】`；
- `【推送阻断】`；
- `【GitHub读取阻断】`；
- `【网页交接条件阻断】`；
- `【网页项目阻断】`；
- `【模型条件阻断】`；
- `【网页输出不完整】`。

每个结论必须附当前代码、测试、运行时或 Git 证据。Local Codex 不能擅自改写冻结设计；网页也不能要求 Local Codex 执行与真实代码或红线冲突的方案。网页意见不会直接修改本地状态，Local Codex 必须先输出 `FINAL_TECHNICAL_DECISION` 并完成对应本地验证。

正式网页交接必须先满足 [`AI-BROWSER-RELAY.md`](AI-BROWSER-RELAY.md) 的 `WEB_REMOTE_HANDOFF_GATE`：`WEB_HANDOFF_STATUS` 只能为 `READY` 或 `NO_CHANGES_REUSE_REMOTE`，`WEB_HANDOFF_SHA/tree_sha`、远端可见性和 GitHub 可读性必须通过；然后才执行 P 阶段的 `BOOTSTRAP_PREFLIGHT`（当前角色 Project 查找前）或 `FULL_RELAY_PREFLIGHT`、普通 Chat、`Model Option: Pro`、Project-only memory、独立聊天、会话合同、提示词去重、持久状态恢复和完整输出检测。每个 Prompt 第一阶段必须为 `REMOTE_INPUT_IDENTITY_CHECK`；P 阶段账号、Project 或角色身份不确定时优先报告 `【网页项目阻断】`，远端身份、SHA、树或文件不一致时报告 `【远端同一性阻断】`，GitHub 无法读取新 SHA 时报告 `【GitHub读取阻断】`，Local B 候选 tree 不一致时报告 `【Local B 候选同一性阻断】`，候选测试 Tree、产物摘要或测试证据不一致时报告 `【候选测试同一性阻断】`，其他失败按通用网页阻断码处理。`Pro → GPT-5.6 Sol Pro` 是项目契约映射；网页未显示完整底层标签本身不构成阻断。缺少任一关键字段、发生模型 fallback 或无法取得规定裁决字段时，不得进入下一环；Preflight 失败但可人工交接时标记 `MANUAL_WEB_HANDOFF`，否则报告相应阻断码。

网页版输出观察期限固定为 `WEB_OUTPUT_TIMEOUT = 30_MINUTES`（1800 秒），并将每个当前 Prompt 的 `Output Observation Deadline` 固定为 `Prompt Sent At + 30 minutes`。原始 Prompt、`SAME_CHAT_COMPLETION` 和每次 `ISOLATED_CHAT_RETRY` 都必须从各自的 `Prompt Sent At` 获得完整 30 分钟窗口；前一窗口届满后才能进入下一次补全或重试。窗口届满前，若页面仍在生成、消息身份不明或回复结构不完整且没有明确终态错误，只能记录当前尝试状态，不得写入最终 `OUTPUT_UNKNOWN` 或报告 `【网页输出不完整】`；明确的网络、额度、模型或安全终态仍按对应阻断规则 fail-closed。只有全部允许的窗口和重试耗尽后仍无法证明当前 Prompt 对应的完整直接回复时，才可记录最终 `OUTPUT_UNKNOWN` 并报告 `【网页输出不完整】`。

## 15. Git、发布与停止规则

本地验收完成后的 Git 行为按工作模式决策：

- 审核后提交模式：完成报告后停止，默认不 commit、不 push；用户明确批准后才允许 `commit → push GitHub`。
- 连续工作模式：在已批准阶段、任务和范围内允许 `commit → push → 下一已批准切片`；对 `PRODUCT_DELIVERY`，阶段验收后进入外环 4 并只按 C5 冻结的范围 X 判断下一阶段，X 外才停止并重建 P。
- 只读模式：不修改业务代码、不 commit、不 push。

正式调用 Web A/Web B 前，必须先执行 `WEB_REMOTE_HANDOFF_GATE`。`HANDOFF_RELEVANT_DIFF = YES` 时，先完成当前范围的本地验证和 Local 独立审核，再精确暂存、commit、push、fetch、远端 SHA/Tree/branch ref 核验和 GitHub 可读性核验；`HANDOFF_RELEVANT_DIFF = NO` 时复用当前 tracking upstream，不创建空 commit。`WEB_HANDOFF_STATUS` 未达到 `READY` 或 `NO_CHANGES_REUSE_REMOTE` 时不得打开正式网页 Chat。A/B 的 P 阶段仅允许 `P_REMOTE_HANDOFF_COMMIT` 提交网页设计输入文档，不改变 P/X/Freeze 边界；B 升级为 Web B 时必须使用已 push 的 `C2_DESIGN_HANDOFF_SHA`。Local B 的最终内容复审必须在 C8 commit 前绑定 staged tree；C9 Local 不再重复完整审核，只做候选身份绑定。

本轮治理 Markdown 补丁只有在独立对抗审核输出 `REMOTE_WEB_HANDOFF_GOVERNANCE: PASS`、`CANDIDATE_TEST_IDENTITY_GOVERNANCE: PASS`、`LOCAL_B_IDENTITY_GOVERNANCE: PASS` 且 Markdownlint、链接、治理合同、UTF-8、CodeGraph、忽略规则和 `git diff --check` 全部通过后，才允许精确暂存、commit 和 push；否则不得提交，不得创建空 commit。

在连续工作模式且 `FULL_DELIVERY_DELEGATION = STANDING_AUTHORIZATION` 的范围 X 内，Local Codex 可以创建/更新 Issue、创建普通开发分支、commit、push、创建 PR、回复 Review 和更新 Issue。C12.5 Pre-Integration 必须固化 `scope_x`、Freeze、RC Source SHA/Tree、目标分支/基线、目标基线为 RC Source 祖先的证明、`FF_ONLY` 或受限 `NOT_APPLICABLE` 策略、产物或部署版本、验收标准版本和运行环境；它仅允许进入 C13，绝不在 C14 用户验收前 merge 稳定分支。

没有 PR 或无需 merge 的仓库必须记录 `PRE_INTEGRATION_GATE: NOT_APPLICABLE` 和具体原因；不得静默跳过。流程 C 的完整产品交付范围只有同一 RC 验收合同上的 `USER_PRODUCT_ACCEPTANCE: PASS`、C12.5 未陈旧、目标分支未漂移且 `C15_POST_INTEGRATION_ATTESTATION: PASS` 后，才能显式正常最终集成稳定分支、执行 Final Release、Tag 或 Issue Close；用户验收失败、受限通过或 Attestation 非 PASS 时不得提前集成或关闭。

任何模式都禁止 force push、历史重写、绕过分支保护、跳过 required checks、提前关闭 Issue、删除未经授权的远程分支和 auto-merge。正常 merge 不是自动行为，必须在全部适用门禁通过后显式执行。以下情况停止并报告，不自动进入下一阶段：

- 用户要求只规划、只审核或只输出提示词；
- 三级方案尚未冻结；
- 外部条件阻断；
- 对 `PRODUCT_DELIVERY`，当前阶段验收完成但下一阶段不属于 C5 冻结的范围 X；对其他任务，当前阶段验收完成且下一阶段未获适用批准；
- 需要新的用户目标、权限或未批准范围。

## 16. 完成报告模板

完成报告至少包含：

~~~text
任务与风险等级：
工作模式：
FULL_DELIVERY_DELEGATION / 批准范围 X：
GOVERNANCE_SOURCE_BRANCH / DEFAULT_BRANCH / 比较范围：
分支：
基线 SHA / Review SHA / Fix SHA / 最终 SHA：
LOCAL_B_REVIEW_SNAPSHOT / REVIEWED_INDEX_TREE_SHA / reviewed_diff_sha256：
LOCAL_B_REVIEW_ATTESTATION / LOCAL_B_COMMIT_BINDING / LOCAL_B_REMOTE_BINDING / LOCAL_B_CANDIDATE_BINDING：
WEB_HANDOFF_SHA / WEB_HANDOFF_TREE_SHA / Compare Base SHA：
根因或设计理由：
修改文件：
流程 A / 流程 B / 流程 C 结果：
A/B Provider 与 A/B 裁决：
Relay Preflight、持久状态、会话合同、模型与输出完成状态：
WEB_OUTPUT_TIMEOUT / Output Observation Deadline：
WEB_REMOTE_HANDOFF_GATE / HANDOFF_RELEVANT_DIFF / Handoff Scope / Handoff Files：
WEB_REMOTE_VISIBILITY / GitHub Readability / REMOTE_INPUT_IDENTITY_CHECK：
RC_ACCEPTANCE_CONTRACT / USER_PRODUCT_ACCEPTANCE / TARGET_BRANCH_DRIFT / C15_POST_INTEGRATION_ATTESTATION：
DEVELOPMENT_TEST_RESULT：
CANDIDATE_TEST_ATTESTATION / reviewed_index_tree_sha / tested_source_tree_sha：
local_commit_tree_sha / upstream_tree_sha / remote_commit_tree_sha：
tested_artifact_digest / candidate_artifact_digest：
Runtime / DB / APK / NAS / 设备证据：
测试与运行时证据：
独立审核结果：
阻断项与剩余风险：
Issue / PR / merge / Close 状态：
commit SHA：
push 状态：
工作树状态：
~~~

治理自动化任务还必须输出：

~~~text
Repository:
Branch:
Baseline SHA:
Commit SHA:
Upstream SHA:
Governance Source Branch/SHA:

对应网页 Project:
- Web A:
- Web B:
- LEGACY_WEB_C_REFERENCE:

网页合同:
- 普通 Chat:
- Work 禁止:
- 对应 Project 选择:
- Project 内新 Chat:
- Project-only memory:
- Pro:
- 自动发送 Prompt:
- 自动监控回复:
- 防重复:
- 重试:
- 跨重启恢复:

无人值守:
- P:
- X:
- Flow C:
- Local 技术裁决:
- Local 开发/测试/审核:
- GATED_CANDIDATE_SHA:
- WEB_REVIEW_SOURCE:
- WEB_HANDOFF_STATUS:
- HANDOFF_RELEVANT_DIFF:
- WEB_REMOTE_VISIBILITY:
- GitHub Readability:
- REMOTE_INPUT_IDENTITY:
- RC:
- 事务化最终集成:

验证:
- Markdownlint:
- 链接:
- 治理合同:
- CodeGraph:
- git check-ignore .ai/test:
- git diff --check:
- git diff --cached --check:

Git:
- commit:
- push:
- local/upstream:
- remote branch SHA:
- force push: 未执行
- merge: 未执行

业务测试:
未运行（纯治理 Markdown）

最终裁决:
FINAL_GOVERNANCE_VERDICT: PASS | CHANGES_REQUIRED | BLOCKED
UNATTENDED_MULTI_ENDPOINT_DELIVERY: PASS | CHANGES_REQUIRED | BLOCKED
REMOTE_WEB_HANDOFF_GOVERNANCE: PASS | CHANGES_REQUIRED | BLOCKED
LOCAL_B_IDENTITY_GOVERNANCE: PASS | CHANGES_REQUIRED | BLOCKED
CANDIDATE_TEST_IDENTITY_GOVERNANCE: PASS | CHANGES_REQUIRED | BLOCKED
~~~
