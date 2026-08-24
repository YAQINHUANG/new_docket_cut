# new_docket_cut 网页技术委员会中继协议

**修订历史：**

- V1 (2026-08-24): 建立 Web A/B/C 普通 Chat + Pro 交接、会话合同、提示词去重、输出完成检测、裁决字段和 fail-closed 规则。

本文件是 Web A/B/C 的网页交接协议，不是新的工作模式，也不是绕过 [AI 工程工作流](AI-ENGINEERING-WORKFLOW.md) 中风险分级、Freeze、测试、独立审核、Issue 生命周期、安全红线或 Git 门禁的后门。

## 1. 适用范围与非目标

本协议只适用于 Local Codex 向网页技术委员会提交正式设计、审核、修复复审、阶段验收或 Release Gate 请求。网页技术委员会只输出技术意见，不能直接修改本地代码、Git、GitHub Issue、PR、配置、数据、设备或外部环境。

本协议不自动启动浏览器、不自动创建网页聊天、不自动创建 Issue，也不把浏览器可见状态视为当前 GitHub SHA、测试、Runtime 或外部验收证据。

现行流程、工作模式、Freeze、Issue 生命周期和 Git 权限见 [AI 工程工作流](AI-ENGINEERING-WORKFLOW.md)。项目长期数据、安全和外部操作红线见 [项目覆盖层](PROJECT-AGENT-OVERLAY.md)。

## 2. 技术委员会与聊天隔离

| 角色 | ChatGPT Project | 正式职责 |
| --- | --- | --- |
| Web A | new_docket_cut-Web-A | 需求技术化、架构和阶段方案、主审核、阶段验收、最终功能验收。 |
| Web B | new_docket_cut-Web-B | 独立架构/计划/代码/修复复审，主动尝试推翻 Web A 和 Local Codex 的结论。 |
| Web C | new_docket_cut-Web-C | 严重分歧、三级架构、数据/安全/隐私、Migration、高风险 Release 和最终交付复核。 |

Web B 不参与 Web A 第一版方案设计。Web C 不是每个 Slice 的必经环节。

三个 Project 必须相互独立，并确认使用 Project-only memory。不得把一个 Project 的长期聊天、上下文、结论或记忆混入另一个 Project。

每个正式任务使用独立的新聊天。出现 branch、Baseline SHA、Stage、Freeze 契约或审核者角色变化时，必须新建聊天。不得在一个长期聊天中混合多个版本、多个角色或多个冻结契约。

建议聊天名称：

~~~text
YYYYMMDD-<branch>-<sha8>-WEB-A-DESIGN
YYYYMMDD-<branch>-<sha8>-WEB-B-DESIGN-REVIEW
YYYYMMDD-<branch>-<sha8>-WEB-B-CODE-REVIEW
YYYYMMDD-<branch>-<sha8>-WEB-B-FIX-REVIEW
YYYYMMDD-<branch>-<sha8>-WEB-A-STAGE-ACCEPTANCE
YYYYMMDD-<branch>-<sha8>-WEB-C-RELEASE-GATE
~~~

## 3. 普通 Chat 与模型硬门

正式交接的目标必须满足：

~~~text
Interface: ChatGPT 网页版普通 Chat
Model Option: Pro
Expected Model: GPT-5.6 Sol Pro
Project Memory: Project-only
~~~

不得使用 Work 会话、Codex 会话、Deep Research、Temporary Chat、Canvas 代替正式输出、自动模型选择、Instant、Medium、High、Extra High、自动路由或 fallback 模型。

每次新建或恢复聊天前，必须重新确认：

1. 当前网页确为普通 Chat。
2. 当前 ChatGPT Project、账号和角色正确。
3. 模型选择器显示 Pro。
4. 页面没有额度耗尽、网络错误、模型切换或 fallback 提示。
5. Project-only memory 与本次会话合同可确认。

无法确认网页界面、Project、账号、会话合同或普通 Chat 时，输出 【网页交接条件阻断】。Pro 不可用、额度耗尽、模型发生 fallback 或无法确认 Expected Model 时，输出 【模型条件阻断】。不得静默改用 Extra High 或其他模型。

## 4. 会话合同

每次发送正式提示词前，必须在本次正式审核记录、冻结契约或对应 Issue/PR 的受控记录中保存以下字段。不得把会话级状态写入 PROJECT-STATUS.md。

~~~text
Repository:
Branch:
Baseline SHA:
Target SHA:
Approved Scope X:
Stage ID:
Slice ID:
Role:
ChatGPT Project:
Chat Title:
Chat URL / Chat ID:
Interface: Chat
Model Option: Pro
Expected Model: GPT-5.6 Sol Pro
Project Memory: Project-only
Prompt Type:
Prompt SHA256:
Started At:
Retry Count:
~~~

任何关键字段缺失、彼此不一致、无法回溯到当前 Freeze，或 Target SHA 尚未按请求类型准备好时，不发送提示词。设计审核可以使用冻结前的 Baseline SHA；代码、修复复审、阶段验收和 Release Gate 必须明确其真实目标 SHA。

## 5. 提示词合同与重复发送防护

每份正式提示词至少包含：

- 会话合同中的 Repository、Branch、Baseline SHA、Target SHA、范围 X、Stage、Slice 和角色；
- 当前任务类型、冻结范围、非目标、架构约束、验收标准和必需验证；
- 只允许使用的事实材料、证据等级和已知外部阻断；
- 请求的问题、期望输出结构、固定裁决字段和不得越界的事项；
- 对 Web A/B/C 的职责边界，以及网页结论不能直接修改本地状态的说明。

发送前计算 Prompt SHA256，并同时记录 Chat ID、Prompt Hash、最后一条用户消息和发送状态。页面卡顿、刷新或恢复后，先核对这些记录与聊天内容；不得重复提交同一 Prompt，避免产生并发且相互矛盾的技术结论。

## 6. 输出完成检测、补全与重试

不得只用固定 sleep 判断网页输出完成。至少同时确认以下十项：

1. Stop generating 已消失。
2. 输入框已恢复可用。
3. 回复操作栏或复制按钮已出现。
4. 连续三次稳定轮询中，回复长度不再增长。
5. 不存在 Continue generating。
6. 不存在网络错误。
7. 不存在额度错误。
8. 不存在模型切换或 fallback 提示。
9. 规定的固定裁决字段存在。
10. 输出不是错误页、空白页或空结论。

检测到输出不完整时，同一聊天最多发送一次补全请求。补全仍不完整时，最多进行两次自动重试；每次重试都必须新建隔离聊天、重新验证会话合同并重新计算 Prompt SHA256。达到上限仍不完整时，输出 【网页输出不完整】，停止自动循环。

~~~text
准备会话
  → 会话合同已验证
  → 提示词已去重发送
  → 输出完成检测
  ├─ 完整且裁决字段有效 → 交给 Local Codex 验证
  └─ 不完整 → 同聊天补全一次 → 新聊天重试（最多两次） → 【网页输出不完整】
~~~

## 7. 标准网页裁决与 Local 状态

网页输出必须包含下列之一。缺少对应字段、字段为空或使用未定义值时，不得进入下一环。

~~~text
WEB_A_DESIGN: APPROVED
WEB_A_DESIGN: CHANGES_REQUIRED
WEB_A_DESIGN: BLOCKED

WEB_B_DESIGN_REVIEW: PASS
WEB_B_DESIGN_REVIEW: CHANGES_REQUIRED
WEB_B_DESIGN_REVIEW: BLOCKED

WEB_B_CODE_REVIEW: PASS
WEB_B_CODE_REVIEW: CHANGES_REQUIRED
WEB_B_CODE_REVIEW: BLOCKED

WEB_B_FIX_REVIEW: PASS
WEB_B_FIX_REVIEW: CONDITIONAL_PASS
WEB_B_FIX_REVIEW: FAIL
WEB_B_FIX_REVIEW: BLOCKED

WEB_A_STAGE_ACCEPTANCE: PASS
WEB_A_STAGE_ACCEPTANCE: PASS_WITH_EXTERNAL_BLOCKERS
WEB_A_STAGE_ACCEPTANCE: PASS_WITH_TECH_DEBT
WEB_A_STAGE_ACCEPTANCE: FAIL

WEB_C_RELEASE_GATE: PASS
WEB_C_RELEASE_GATE: PASS_WITH_DECLARED_LIMITS
WEB_C_RELEASE_GATE: FAIL
~~~

网页结论不是自动指令。Local Codex 必须结合当前源码、Git diff、测试、Runtime、数据库、设备或外部环境，以及当前 Freeze 输出下列状态之一：

~~~text
LOCAL_TECHNICAL_DECISION: IMPLEMENTABLE
LOCAL_TECHNICAL_DECISION: REVISE
LOCAL_TECHNICAL_DECISION: ARCHITECTURE_CONFLICT
LOCAL_TECHNICAL_DECISION: PLAN_CONFLICT
LOCAL_TECHNICAL_DECISION: EXTERNAL_BLOCKED
~~~

裁决优先级固定为：当前可复现事实 → 已冻结需求和架构 → 当前测试和 Runtime → Web B 独立审核 → Web A 设计建议 → 历史计划。

## 8. 与 GitHub、Finding 和 Issue 的交接

浏览器主要用于 ChatGPT 网页技术委员会，不替代 Git、gh、GitHub Connector 或 API 的可靠 GitHub 操作。

审核问题必须继续遵循以下生命周期：

~~~text
Web A 主审核
→ Web B 独立复审
→ Local 只读验证
→ 证据综合
→ Finding Freeze
→ GitHub Issue
→ Local 整改
→ Local 独立代码审核
→ 测试 / Runtime
→ 按当前工作模式决定 commit / push
→ Web B Fix Review
→ Web A Final Acceptance
→ Close
~~~

第一次发现疑点不得创建 Issue。Issue 按根因加整改边界拆分。Fix SHA 已 push、测试通过或 Local Codex 自称修好均不等于可以 Close；只有 Web B 修复复审和 Web A 最终验收均通过后，才可按当前工作模式和 Git 门禁关闭。

代码审核、修复复审、阶段验收与 Release Gate 只能审真实 push 后的 Target SHA。审核后提交模式在用户批准前没有 Target SHA 交接，必须停在本地验收和完成报告。

## 9. 完整交付状态机

本协议映射 [AI 工程工作流](AI-ENGINEERING-WORKFLOW.md) 的流程 C，而不替代它：

~~~text
C0 用户需求
→ C1 真实基线
→ C2 Web A 设计
→ C3 Web B 设计审核
→ C4 Local 技术裁决
→ C5 Requirements / Architecture / Plan Freeze
→ C6 已冻结 Issue / Slice
→ C7 本地开发、测试、独立审核、整改
→ C8 按工作模式 Git 交接
→ C9 Web B 真实提交复审
→ C10 Local 验证与再整改
→ C11 Web A 阶段验收
→ C12 适用时 Web C Release Gate
→ C13 Local Codex 最终软件交付
→ C14 用户最终产品验收
~~~

以下条件全部满足前，C13 不得声明完成：批准范围的验收标准具有当前 SHA 证据；适用的测试、Runtime、DB、Docker、设备或外部验证已实际执行或明确标注未运行/【阻断】；独立 Local 审核、Web B 复审、Web A 阶段验收和适用的 Web C 发布门均通过；Git、文档、构建或部署产物、回滚和未关闭风险一致。

C14 只由用户基于产品体验完成。用户不需要自行阅读技术日志；交付报告必须先说明软件已实现什么、如何安装/启动/访问、如何验收、需要备份的数据、已知限制、回滚方式、版本/产物位置和外部阻断，再附技术证据。

## 10. 阻断码、停止与安全

| 阻断码 | 触发条件 | 必须动作 |
| --- | --- | --- |
| 【网页交接条件阻断】 | 不是普通 Chat，账号/Project/会话合同/Project-only memory 无法确认，或关键合同字段缺失。 | 不发送提示词，不降低交接条件。 |
| 【模型条件阻断】 | Pro 不可用、额度耗尽、模型 fallback，或 Expected Model 无法确认。 | 停止网页交接，不改用其他模型。 |
| 【网页输出不完整】 | 同聊天补全一次和最多两次新聊天重试后，输出仍不完整或缺少裁决字段。 | 停止自动重试，报告缺失证据。 |

其他冲突和外部阻断使用 [AI 工程工作流](AI-ENGINEERING-WORKFLOW.md) 定义的 【审核问题无效】、【架构冲突】、【计划冲突】 和 【外部条件阻断】，且必须附可复现证据。

不得将密码、2FA、验证码、Token、Cookie、真实证书、私有媒体、未脱敏本机/NAS 路径、内部 URL、原始模型响应或完整敏感提示词写入网页聊天、会话记录、Issue、PR、报告或 Git。需要这些材料、付费或不可逆外部操作时，按现行工作流停止并以产品语言请求用户授权。
