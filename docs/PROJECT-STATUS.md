# new_docket_cut 项目状态

**修订历史：**

- V1-V18 (2026-08-10—2026-10-13): 建立独立状态真源与长期红线，记录 AUDIT-001～006、五项整改证据、新镜像 P-03 受控结果、ABBA 与 F3 证据边界、首帧目标时间修正及连续交付/候选身份门禁；历史测试只适用于各自快照。
- V19–V25 (2026-10-13—2026-10-18): 校正候选 Tree 的隔离测试和复审顺序，补录 F1 V2 开发 GREEN 与 advisory，并保留候选未建状态。2026-10-18 更新恢复、旧 Tree 数据库、新镜像代理与首帧诊断；记录 Media 观测阻断、C1 设置阶段停止、0 个有效样本和恢复状态未知。记录无媒体预检、独立 BLOCKED/额度耗尽和重启后的 getState 诊断；保留旧停止态、0 个有效样本及外部报告边界。
- V26–V27 (2026-10-21): 汇总 T=4d91 有限通过、正式首帧 FAIL、C6 阻断与候选未创建；补录 C7 UNKNOWN/SETUP_FAILED、C8 资源 BLOCKED、软件验证准入边界及受控 Redroid 身份。
- V28 (2026-10-21): 补录 ec8 隔离测试、F2 UI FAIL 与开发修复、有限 Runtime 证据及 C10 DPR 预检阻断；最终候选门仍未通过。
- V29–V31 (2026-10-22—2026-10-25): 更正候选分支无upstream历史状态、限定F2开发测试及ec8数据库审计范围；补录P9 F4/F5受控执行8/8 PASS、两处库修订与36/36复测，证据等级CONTROLLED_DEVICE_WEBVIEW。
- V32（2026-11-23，北京时间）：新增当前 GitHub 交付事实与全链路审核摘要；记录本轮既有测试通过、17 受控反例、75 需求矩阵和 S0–S6 路线。只提交文档，不覆盖旧 FAIL/STOP 或宣称软件发布通过。
- V33–V35（2026-11-28）：按用户要求简化为“完成阶段并提交 PR，再网页审核”；把 S1–S6 建成任务单 Draft PR；S1 在 PR #9 提交实现，等待网页独立审核。
- V36–V37（2026-11-30）：Claude 全量审核最新开发分支：S1–S3 已审核通过，S4 完成一半；新发现 B01–B12；剩余工作改按三大阶段计划执行，每阶段由 Claude 审核后并入主版本。用户决定目标手机改为普通安卓手机、删除鸿蒙相关内容，软件为个人自用（需求 V17）。
- V38（2026-12-12）：同步阶段一合并与发布、阶段二粘贴修复和真机待验项。
- V39（2026-12-12）：记录自动保存前的复制与剪切修复，更新试用版本。

## 当前交付摘要（2026-12-12）

按[首版交付计划](superpowers/plans/2026-11-30-v1-delivery-plan-claude.md)执行**阶段二真机试用与调优**。[PR #17](https://github.com/YAQINHUANG/new_docket_cut/pull/17) 保持草稿，真机试用完成后交 Claude 审核。

| 项目 | 当前事实 |
| --- | --- |
| 阶段一 | [Claude 审核通过](https://github.com/YAQINHUANG/new_docket_cut/pull/16#issuecomment-7413054978)，合入 `main` 的提交为 `7a2dbd2`，已发布 [v1.0.0-rc1](https://github.com/YAQINHUANG/new_docket_cut/releases/tag/v1.0.0-rc1) |
| Windows 前测 | [RC1 前测](reports/2026-12-12-rc1-windows-preflight.md)发现跨项目写错时间线。`codex/v1-stage2-trial` 的 `ecddd25` 改为在打开的目标项目匹配原片，缺素材时不写入。该版已测编辑、软件导出、受控 HTTPS 断网重连、安装和备份恢复，仍会丢失粘贴片段的画面变换 |
| 上一候选 | 代码提交 `42c9581`，镜像 `docket-cut:stage2.20261212.1`。复制和剪切保存七项画面参数，粘贴一次写入。以下结论限于变换保存后操作。Windows Docker 与桌面 Chrome 已验证同项目和跨项目粘贴、项目隔离、撤销重做、重开和 1080p 有声成片画面对照 |
| 当前候选 | 代码提交 `62466a6`，镜像 `docket-cut:stage2.20261212.2`。上一版在自动保存前复制或剪切会丢失变换，撤销剪切也只能恢复旧构图。现按点击时的草稿复制，剪切先确认保存。新离线包在桌面 Chrome 已验证保存回执前复制及剪切、跨项目快照、连续撤销、重开与 1080p 有声成片对照 |
| 剩余验收 | 飞牛部署按用户要求暂停。恢复授权后按[试用清单](install/trial-checklist.md)检查安装、权限、HTTPS 和实际编码器。电脑与实体安卓 Chrome 仍需用真实手机视频完成剪辑、播放、导出、桌面入口、弱网与三档预览，实测首帧、定位、渲染和 1080p／4K 导出耗时 |

## 0. 交付摘要（历史，2026-11-28）

**当前执行方式：Codex 完成 S1 开发、测试和自查，提交阶段 PR 后再网页集中审核；通过后制定 S2 计划。** 用户已于 2026-11-28 要求精简流程，开发前不再等待多轮网页审核、Freeze 或单独 Issue。

**软件交付状态仍为 `CHANGES_REQUIRED`。** S1 当前候选、测试及剩余验证见 [PR #9](https://github.com/YAQINHUANG/new_docket_cut/pull/9) 和 [S1 任务单](delivery/stages/S1-file-safety.md)。下表中注明 2026-11-23 的记录属于既有结果。第 1 节以后的历史事实保留，现行要求见[工程流程](AI-ENGINEERING-WORKFLOW.md)。

| 项目 | 当前事实 |
| --- | --- |
| 当前业务分支 | `codex/software-delivery-20261021` |
| 业务 HEAD / Tree | `3896541c1d38655aec02a6c8941edf776b37562b` / `1af8bfefc0288c467a0a2c3afc8583f40e5953e2` |
| 默认分支 | main 仍为 `8a901dd41e254419456c2b8a85e4a1f8e669f840`；交付分支领先 14 个提交、落后 0 |
| 最新业务分支提交 | 2026-10-25 02:43 +08:00 的 P9 执行报告/状态更新；已推送不等于已验收 |
| 本轮任务 | 更新总控PR #8，建立六个阶段任务单Draft PR与统一索引；无业务代码改动 |
| 本轮文档分支 / PR base | `codex/audit-delivery-plan-20261123-chatgpt` → `codex/software-delivery-20261021`；不合并既有14提交到main |
| 2026-11-23 业务验证 | Go short 14 有测试包 PASS；vet/staticcheck PASS；前端45文件/938测试 PASS；类型检查/生产构建 PASS；5个真实FFmpeg顶层测试 PASS |
| 新增对抗证据 | 隔离副本17个反例RED，归并12整改主题：11新增主题 + 既有R1；不修改生产代码或正式测试集合 |
| 首要阻断 | 存活资产清理、转移越界/覆盖/失败恢复、历史保护、旧导出覆盖；另有逐帧/排序/导出页恢复等错误 |
| Issue #7 | H01–H35仍为NOT_RUN；保留R1功能范围、非目标和验收。旧C6等流程手续由现行工作流取代；不修改Issue正文或把历史STOP写为通过，S2待S1审核后的计划 |
| 实机/环境 | 本轮未运行当前真实浏览器、NAS/QSV、鸿蒙手机或生产HTTPS；历史/受控证据不升级为当前PASS |
| 当前阶段 | 总控资料在 PR #8。S1 候选在 PR #9 等待网页独立审核。S2–S6 按前一阶段审核结果推进 |
| 剩余工作量 | 初步18–31有效工程日；外部等待另计，S1/S2完成后重估，不承诺发布日期 |

本轮交付资料：

- [六阶段任务与PR索引](delivery/README.md)：每阶段的任务单、执行顺序、完成标准和云Codex接手入口。
- [全链路对抗性审核报告](reports/2026-11-23-full-chain-audit-chatgpt.md)：证据、12整改主题、已修旧Issue对账及优化判断。
- [75项活动需求覆盖矩阵](reports/2026-11-23-feature-coverage-chatgpt.md)：57核心+18增强，逐条明确当前证据和欠项。
- [17项受控反例复现附录](reports/2026-11-23-audit-reproduction-chatgpt.md)：固定源码、可复制代码/patch、结果与证据限制。
- [S0–S6分阶段交付计划](superpowers/plans/2026-11-23-phased-delivery-chatgpt.md)：文件安全→编辑历史→编辑导出→性能弱网→真实环境→最终RC。

当前流程仅为：**当前阶段开发、测试、自查并更新阶段PR → 网页审核 → 整改或安排下一阶段。** 六个Draft PR用于承接任务单及后续实现，建立PR不等于完成开发。无需先合并计划PR #8才开展S1；接续已创建的S1分支和PR，后续阶段按索引衔接。没有业务完成记录，不自动合并或发布。

历史正式首帧30/40已执行FAIL、最差5180.254ms，与后续0/40 STOPPED属于不同系列，均保留；受控P9 8/8亦不等于真实捏合缩放或实体设备通过。旧Issue #1–#5仍OPEN，但多项修复已存在，必须对账并补正式验收，不据Issue未关闭重复开发。

## 1. 累计基线快照

| 项目 | 启动快照（2026-10-11） |
| --- | --- |
| 产品 | 手机端远程视频编辑器，面向 NAS/远程部署与移动端操作。 |
| 基线分支 | `main`，SHA `8a901dd41e254419456c2b8a85e4a1f8e669f840`，Tree `208a6267d0f7dcdbd9352baec87eb671a7db9859`。 |
| 累计候选分支 | `codex/issue-undo-noop-transform-history-v1`，HEAD/upstream `c0d3f8b5f5d6e3bdd2f998010f32e354da42ed29`，Tree `e2174c0ed47dcde4fe8aa68ae02dfee101d915f2`，领先 main 9 个提交。 |
| 当前工作树 | 候选目录 `D:/Dev/new_docket_cut-issue-undo-noop-v1`；源码与测试含未提交 WIP，不能把 HEAD/远端 Tree 当成本轮源码 Tree。主目录 `{repo}` 保持 clean。 |
| 治理来源 | `GOVERNANCE_SOURCE_BRANCH = main`；当前读取的治理内容在 main 与候选之间一致。 |
| 远程事实源 | `origin`：`https://github.com/YAQINHUANG/new_docket_cut.git`。 |
| CodeGraph | 主目录历史索引为 205 个文件、3676 个节点、10663 条边；候选 10 月 11 日记录为 219 个文件、3922 个节点、12582 条边。10 月 13 日最终 sync/status 为 220 个文件、3936 个节点、12555 条边、12.35 MB，`Already up to date`、无待同步项；日志 `.ai/first-frame-20261011/resumed-20261013-codegraph-final.log`。 |
| 快照时间 | 2026-10-11；当前首帧和授权状态另见第 8 节。 |

本表保留 10 月 11 日任务启动时的基线，不代表 10 月 13 日最终候选身份。本文其他历史事实不因本轮更新而变成当前 Tree 证明。后续任务必须先执行 `AGENTS.md` 的启动命令，并按当前 SHA 更新结论。

`PROJECT-AGENT-OVERLAY.md` 只保留长期项目红线；现行流程以 `AGENTS.md` 和 `AI-ENGINEERING-WORKFLOW.md` 为准，历史流程资料不覆盖现行规则。

## 2. 产品与代码结构

| 层 | 当前实现 | 关键位置 |
| --- | --- | --- |
| 后端 | Go 1.26、Gin、认证、中间件、REST API 与 WebSocket 进度推送。 | `cmd/server/main.go`、`internal/api/`、`internal/auth/`、`internal/wshub/` |
| 数据与事务 | SQLite，包含项目、素材、片段、快照、导出、标记、关键帧、用户操作、AI 建议和 AI 计划；必需 table/column 迁移失败会阻止 Store 启动，纯索引失败可观测降级。 | `internal/store/store.go` |
| 媒体处理 | FFprobe/FFmpeg 导入、代理、缩略图、波形、预览与导出。 | `internal/media/`、`internal/api/api.go` |
| 前端 | React、TypeScript、Vite；编辑器、时间线、素材、导出、存储和 AI 面板。 | `web/src/` |
| 原生壳 | Capacitor，包含 API 地址恢复、相册选择、触觉反馈、状态栏和 Android 工程。 | `web/src/native.ts`、`android/` |
| 部署 | 单个 `app` 服务，宿主端口由 `APP_HOST_PORT` 控制，数据目录挂载到容器。 | `docker-compose.yml`、`docker-compose.local.yml` |
| 配置 | YAML，覆盖存储、CORS/Cookie、外部存储白名单和 cloud/ollama/hybrid LLM。 | `config.example.yaml`、`internal/config/config.go` |

## 3. 已进入源码的功能范围

- 项目、素材和片段 CRUD；项目复制/删除按 Source 生命周期串行，副本建立独立 Source ownership 并 remap clip，物理媒体路径保持共享；旧版跨项目 Source 引用会阻止源项目删除，也会从 orphan 列表排除并使 orphan 删除返回 409，避免悬空和误清理；导入时 QuickHash 去重、FFprobe 探测、720p/480p 代理、缩略图和波形。
- Canvas 时间线、拖动滚动、双指缩放、拆分、删除、合并、复制、排序、撤销/重做与片段分组。
- 预览变换、调速、音量/静音、淡入淡出、调色、模糊填充、倒放、定格帧、标记点与关键帧。
- 基于 FFmpeg 的导出、取消、重试、状态与导出历史。
- 用户主动触发的存储统计、孤儿源删除、清理和外部目录转移；路径白名单、引用计数和项目归属由服务端控制。
- AI 建议、操作日志和 AI 剪辑计划；计划异步状态为 `generating`、`pending`、`failed`、`applied` 或 `rejected`。
- PWA 与 Capacitor 原生壳的 API Base URL、同源/跨域配置、unsafe request Origin gate、相册选择和移动端交互。

## 4. 当前 AI 计划实现

`internal/llm/llm.go` 已实现 cloud 与 Ollama 客户端。Ollama 使用独立的 `plan_model` 和 `vision_model`；`llm.model` 只承担兼容回退。

计划生成采用非流式 JSON、JSON Schema、固定随机参数。任意 provider 返回后，`internal/api/api.go` 都会在写入 `pending` 前统一复核版本、动作、稳定 `clip_id`、时间、速度、数量和数值边界；非法模型输出整体转为 `failed`，不写入可应用计划。Cloud/Ollama 的响应 body、JSON `error`、transport cause 和解析细节不会进入 `last_error` 或状态 API，只保留固定 provider、失败类别、状态码和可重试分类；未知 Client 错误降级为通用文案。应用计划仍按项目与片段当前状态执行事务化后置校验。

该能力的设计和实施记录见：

- [`superpowers/specs/2026-08-07-ollama-ai-plan-design.md`](superpowers/specs/2026-08-07-ollama-ai-plan-design.md)
- [`superpowers/plans/2026-08-07-ollama-ai-plan.md`](superpowers/plans/2026-08-07-ollama-ai-plan.md)

## 5. 历史本地验证快照（截至 2026-08-21）

以下结果来自历史业务代码基线 `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` 和 2026-08-21 快照；不证明 2026-10-11 候选 WIP 的状态。

| 验证 | 证据 SHA | 结果 | 证据边界 |
| --- | --- | --- | --- |
| `go test -tags test ./... -short` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过。 | 覆盖 Go 单元/集成测试；不替代 NAS、设备或生产环境。 |
| `web` 中 `vitest run src/EditorPage.test.tsx src/Timeline.test.tsx` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过，196 项测试。 | 仅覆盖编辑器和时间线的相关前端回归。 |
| `npx.cmd tsc -b` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过。 | TypeScript 类型构建。 |
| `npm.cmd run build` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过。 | 当前前端生产构建。 |
| `git diff --check` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过。 | 基线提交前的文本空白检查。 |
| CodeGraph `status` / `sync` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过，索引已是最新。 | 静态代码索引，不是运行时验收。 |

### 历史 SHA 复核（2026-08-21）

历史复核基线为 `codex/audit-001-005-redroid@23ba6397984506bba3923b6d13f8546f137d03d3`；当时本地与远程同名分支 SHA 一致，工作树干净。

| 验证 | 结果 | 证据边界 |
| --- | --- | --- |
| `go test -tags test ./... -short -count=1 -timeout 300s` | 退出码 0，所有有测试包通过。 | 当时 SHA 的本地 Go 单元/集成测试；不替代 NAS、设备或生产环境。 |
| `npx.cmd vitest run --pool=threads --maxWorkers=1` | 43 个测试文件、901 个测试通过，退出码 0。 | 当时 SHA 的前端回归；测试环境 Canvas/Media `Not implemented` 提示未造成失败。 |
| `go vet -tags test ./...` / `staticcheck -tags test ./...` | 均退出码 0。 | 当时 SHA 静态检查。 |
| `npx.cmd tsc -b --pretty false` / `npm.cmd run build` | 均退出码 0。 | 当时 SHA TypeScript 与生产前端构建。 |
| `go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` | 退出码 0，20 轮通过，耗时 374.451 秒。 | 当时 SHA 的并发、AI 计划和 V539 回归；`-short` 只跳过明确标记的长超时测试。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | 退出码 0，耗时 90.503 秒。 | 当时 SHA 的设计内置长超时路径单轮验证。 |
| 同一短模式集合使用 `-timeout 300s` | 退出码 1，约 300 秒测试超时；单轮基线为 19.434 秒。 | 门禁预算不足；不作为业务代码断言失败，正确的 600 秒预算已通过。 |
| `node.exe scripts/browser-smoke-v539.mjs` | `[v5.39] PASS`；当时三组视口 × 六个 Tab 共 18 个场景，全部 `failed=0`，页面和 `.phone` 溢出均为 0。 | 当时构建、临时 Go 服务和受控 Chromium；报告见 [`report-v539.json`](test-results-browser-v539/report-v539.json)，不等同实体设备或生产 HTTPS。 |
| 2026-08-21 CodeGraph status | 205 个文件、3666 个节点、9177 条边；当时无已知待同步代码变更。 | 历史静态索引，不是运行时验收。 |

`go vet`、`staticcheck` 和完整前端套件的历史缺口由本节所列 2026-08-21 SHA 证据补齐。

## 6. 运行时与外部验收矩阵

| 场景 | 最新已知证据 | 当前结论 |
| --- | --- | --- |
| 本地 Docker/compose | 10 月 11 日历史受控导出镜像 `sha256:e5324650f3f2ff3d227f40697d925f21d3d802d42dc2698584b553217c8ccec7` 当时在 Docker Desktop `desktop-linux` 运行；60 秒/1080p API 导出分别测 volume=0、1 各 1 次，规格与音量断言通过。2026-08-21 曾无法连接 `dockerDesktopLinuxEngine`，仅作历史记录。 | 本地容器正确性样本通过；每种音量仅 1 个样本，不报告分位数，不代表 NAS、QSV、实体设备或生产环境吞吐。 |
| 历史受控 Chromium | 2026-08-21 使用当时 `web/dist`、临时 Go 服务和 Chromium 149.0.7827.55 完成三组视口 × 六个 Tab 的 18 个场景；服务和浏览器清理均 `ok=true`。 | 历史 `CONTROLLED_LOCAL_BROWSER`；不等同当前候选、实体设备、真实 NAS 或可信生产 HTTPS。 |
| Ollama 隔离服务 | 2026-08-07 记录过 `202 → pending → applied` 的非空计划链路。 | 历史本地模型证据；需要使用当前 SHA 和当前环境重新验证。 |
| Redroid 5554 PWA | 2026-08-07 记录过生成、查看并接受一项计划。 | `CONTROLLED_PWA_REDROID_SUBSTITUTE`，不等同实体设备。 |
| Redroid 原生 HTTPS | 2026-08-05 记录登录、导入、编辑和 480p 导出。 | `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不等同可信生产 HTTPS。 |
| 飞牛 / NAS | 仅确认过 fnOS 管理端口与部分网络可达；未确认项目 API、授权 SMB 或真实业务链路。 | `【阻断】`。 |
| 实体 Android / iOS / 鸿蒙 | 未取得当前实体设备、人工触控和真实性能原始证据。 | `【阻断】`。 |
| 可信生产 HTTPS 与发布签名 | 真实 CA、release keystore 和正式发布包未提供。 | `【阻断】`。 |

低等级证据不能覆盖高等级验收。Redroid、mock、受控浏览器、受控 HTTPS、历史报告和单一端点观测都必须保留原有等级标签。

## 7. 当前外部阻断与剩余风险（2026-10-13）

- 飞牛上的实际项目服务地址/API、授权 SMB 账号和可控的真实媒体环境未提供。
- 可信生产 HTTPS 所需真实 CA 与主机配置未提供；不得用自签名或跳过校验替代。
- 实体 Android、iOS、鸿蒙设备和人工触控/性能证据未取得。
- NAS 大文件导入取消、真实设备 P-04/P-08 原始性能数据未闭合。P-03 桌面端 10 月 11 日 n=5 的 2 次超时是历史观察；10 月 13 日新镜像受控样本另见第 8 节，不代表实体设备或生产验收。
- release keystore 和正式签名发布包未提供。

这些不是软件测试失败；在缺少对应外部条件时应明确写为 `【阻断】`，而不是降低验收目标。

## 8. 本轮交付与 P-03 当前状态

五项整改历史和较早首帧样本见 [五项交付阻断整改报告](reports/2026-10-11-delivery-five-blockers-report.md)；10 月 13 日首帧专项目标与新证据见 [首帧延迟专项报告](reports/2026-10-11-first-frame-latency-report.md)。用户于 10 月 13 日明确授权在当前冻结范围内连续完成，并在同 Tree 隔离候选测试与独立审核通过后按精确白名单提交、推送，再进行网页最新 Pro 只读复审。此授权取代先前审核后提交/禁止 Git 的任务边界，但不改变冻结范围、WIP 保护或候选身份门禁。

用户范围内的 WIP 复核比对启动时 672 项文件哈希；根代理记录仅有两项 FFmpeg 源码/测试文件与三项既有文档发生允许变化，其余无意外漂移，核验见忽略文件 `.ai/first-frame-20261011/preserved-wip-check.json`。新首帧报告为本次新增文档。最终暂存范围仍须由根代理按实际 diff 精确核验。

首帧实现的生产变更仅为 `internal/media/ffmpeg.go` 代理 MP4 参数增加 `-movflags +faststart`；对应测试为 `internal/media/ffmpeg_test.go` 与 `internal/media/ffmpeg_proxy_integration_test.go`。开发日志记录 Go 定向、Media 全量、Go short、vet、staticcheck、Vitest 45 文件/915 项、TypeScript 和 Web build 均通过；一轮早期 Vitest 被用户中断，未计为通过。当前完成验证的隔离镜像为 `sha256:fa4d35121275a2dff1643e86d78bcdb5d3581da5a882c5a153239ac11a6866b1`，现已停止；四个代理的完整媒体验证及镜像身份见[首帧专项报告](reports/2026-10-11-first-frame-latency-report.md)第 2 节。

10 月 13 日新镜像连续 20 个有效样本 p50/p95/max 为 154.4/205.5/254.8 ms，0 次超过 1 秒；同日固定 ABBA 五轮共 20 次全部有效，旧组 n=10 p50/p95/max 为 164.8/219.1/219.1 ms，新组 n=10 为 148.0/186.4/186.4 ms，五轮新均值均较低。旧镜像 n=20 是 10 月 11 日跨日历史基线，不能称为同日新旧各 20 次对照。ABBA 样本小、固定顺序；10 月 11 日 n=5 的历史超时唯一原因仍未证实。因此当前仅记 `CONTROLLED_LOCAL_P03: PASS`，不代表真实弱网、NAS/QSV、实体手机或生产验收。

V2 正式采样前中止的 attempt 1 曾启动采样；因版本化文件名被误作 URL、match 缺失并遇旧 Cookie 切换服务 open 409，该尝试中止并记为 `valid=0, invalid=1`，不属于后续有效 V2 系列，也不计入正式样本。路由 HEAD 404 误判和 `reauthenticated=false` 误判均按 GET/原始认证数据更正；contain 画面实际由 `previewGeometry/fitScale` 几何等比居中实现，CSS `object-fit` 是 `fill`。报告列出更正及证据边界。

同镜像另有 F3 去重观察：HTTP 202/pending 的重复源约 2.149 秒后从 sources 列表移除，记录一次 WS exists、自动刷新及最终两条 ready；未捕获临时 pending DOM，且短时 0.1 CPU 限额已恢复，不计为首帧性能样本。该验证镜像的源码清单 214 项和 dist 清单 23 项均无 hash 漂移，server 与来源匹配；完整证据保存在忽略目录，不能作为网页远端审核者可见或独立执行的证明。

报告形成时最终候选 Tree、`CANDIDATE_TEST_ATTESTATION` 与最终同 Tree 独立绑定尚未建立。此时 Astra 结论为 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `PASS_WITHOUT_BINDING`，不得等同最终审核或提交资格；后续精确候选测试和绑定由根代理继续记录。

五项整改的开发命令、历史 RED 与受控 Docker、浏览器、race 证据仍以五项报告为准；本状态文件只保留当前门禁和摘要，避免把历史快照复述成最新结果。实体设备、NAS/fnOS、可信生产 HTTPS、签名发布包与 NAS/QSV 验收仍未闭合。

### F1 V2 当前开发状态（2026-10-13）

当前 F1 冻结为 `F1-WEB-A01-A02-20261013-V2`，基线 HEAD/upstream 为 `6dff4e1932681875ca794aba021470f2c20dad60`、Tree `92269b6643e3b27747515547740d10e0c0b8aa1d`。两份生产源码和三项回归测试仍为 WIP；下列结果仅证明以该 HEAD 为基线的当前 WIP 开发反馈，不证明 HEAD Tree。

V2 使用最终解码值统一校验大小写与重复键语义，直接从校验通过的 wire 构造 `PlanOutput`；同时保留显式索引 0、历史 apply 兼容及仅在片段净变更时写入历史的原子事务语义。定向命令 `go test -p 1 -tags test ./internal/llm ./internal/api -short -run "TestPlanJSONProviderBoundary|TestGenerateAIPlanRawJSONFailsClosed|TestGenerateAIPlanExplicitIndexZeroSurvivesPlanJSON|TestGenerateAIPlanAnonymousSplitChainApplies|TestLegacyAIPlanPartialApply" -count=1 -timeout 120s` 退出码 0、56.181 秒；相邻命令 `go test -p 1 -tags test ./internal/llm ./internal/api -short -run "GenerateAIPlan|ValidatePlanOutput|ApplyAIPlan|TransformField" -count=1 -timeout 120s` 退出码 0、37.105 秒。记录见忽略目录 `.ai/ai-plan-web-fixes-20261013/green-v2-targeted.json` 和 `green-v2-adjacent.json`；相邻短模式跳过 `TestGenerateAIPlanTimeout`。

Astra 只读检查源码、测试与 runner，状态为 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `PASS_WITHOUT_BINDING`。`CANDIDATE_TEST_ATTESTATION = NOT_CREATED`；新镜像真实导入、同条件首帧、最终候选复审、commit/push 和本候选 Pro 全量复审均未运行。V1 REDv4 的“数值 null 后被后续合法标量覆盖仍应失败”预期已作废；有效反例为大写 `Fields` 中数值 `null` 残留拒绝及错误拒绝合法大小写/重复键输入，V2 顺序组没有单独 RED。旧 `6dff4e19` 的 Pro 回复晚于原输出观察期限，且原始覆盖未全读，仅作 advisory。

用户当前明确授权的执行顺序为：精确暂存并固定 Tree → 隔离环境测试同一 Tree → 新镜像真实导入 → 同条件首帧 → Astra 最终复审 → commit/push → 最新 Pro 全量远端复审。此授权覆盖此前对本轮 F1 的审核后提交/禁止 Git 边界；不包含 merge 或发布。具体证据与冻结细节见[五项交付阻断整改计划](superpowers/plans/2026-10-11-delivery-five-blockers.md)及[五项交付阻断整改报告](reports/2026-10-11-delivery-five-blockers-report.md)。

### 2026-10-18 恢复与诊断状态

2026-10-18 恢复后，停止态 SQLite 审计为 `PASS_WITH_LIMITS`，只绑定旧 index Tree `7674abb52e349de8be6fcb39091afda94fe3e7fa`，不能转用为诊断 Tree `3973c56dc12007910152ed1fee47a979ebb33814` 的证明。该诊断 Tree 的隔离账本记录 8 项测试全部通过；源码、产物和媒体绑定均为 `PASS_WITH_LIMITS`，对应新镜像 `sha256:d39e3bded37b7c07ba27a6065fb32cfdc2ba80026be36f756c5ca73983c2cdd9`。真实 HTTP API 导入两条合成素材；媒体绑定验证 4 个代理，检查项通过。

sample-01 的唯一首帧诊断命中匹配帧耗时 `1912.6 ms`，触发 `SLOW_STOP`；预算仍为 1/9，剩余 8 次未用。其服务端 sources/clips 请求 ID 15、16 均为 200，耗时分别为 `4.429754 ms`、`5.691356 ms`。现存 CDP buffer 的目标数据块时间为 `3500.368722` 至 `3500.399672`，请求时间为 `3500.35943`；Range 元数据为 HTTP 206 且范围字段一致，但样本窗内未观察到 `loadingFinished`。这些证据未证明首帧根因。

Media 能力只在健康页进行一次预检：Chrome 155 版本读取成功；`Media.enable` 和 `Media.disable` 均返回 `UNKNOWN_TOOL_ERROR`，错误对象有 name、无 code，未被识别为明确拒绝或超时；关闭专用 tab 3 成功。没有项目点击、媒体加载或目标 GET。Astra 本轮诊断裁决为观测门 `BLOCKED`，原因未知且无代码 Required finding；不能据此判断 Media 域不支持。用户希望优先使用内置浏览器，但当前界面找不到 Developer mode 开关；本机开关状态未知。OpenAI 的[Developer mode 文档](https://learn.chatgpt.com/docs/browser#developer-mode)说明内置浏览器可通过“Settings > Browser > Developer mode > Enable full CDP access”启用完整 CDP 访问；该设置能否解决本次工具错误仍未知。本轮没有新采样或命令重试，1/9 停止保持。

Astra 的独立只读评估认为内置浏览器仍可用于页面与 Network 观测；不批准通过共享 browser 2 的 tab 句柄直接开启 Tracing，因为采集范围、目标实例归属、工具许可和完整交付尚无证明，`getCategories` 成功也不足以放行。上游 Chromium 的 `InitializeDemuxer → ReportMetadata → CreateRenderer/InitializeRenderer` 仅是定位线索，不是本机 Chrome 155 的精确根因；本轮没有新 CDP 命令、采样或设置变更。

2026-10-18T02:51:28Z 的单点宿主读数为可用内存 `7.921 GiB`、CPU `23%`，不代表窗内连续资源观测。指定容器仍为原容器和镜像，`StartedAt=2026-10-18T02:05:12.701273586Z`，状态 running、OOM=false、restart=0；未停止或重启。

当前分支 HEAD 仍为 `6dff4e1932681875ca794aba021470f2c20dad60`，index Tree 仍为 `3973c56dc12007910152ed1fee47a979ebb33814`。本状态更新是未暂存 WIP，更新后的工作树不等于此前隔离测试 Tree，必须为后续候选重新精确暂存、测试并绑定。最终 `CANDIDATE_TEST_ATTESTATION = NOT_CREATED`、`CANDIDATE_QUALIFICATION = NOT_GRANTED`、`TWO_REVIEWER_GOVERNANCE = BLOCKED`、`CANDIDATE_TEST_IDENTITY_GOVERNANCE = BLOCKED`；本轮没有 commit、push 或 Pro 全量复审。正式性能 `FAIL`（30/40，`5180.254 ms`）保持不变。完整外部浏览器、代理或生产日志未取得，现有证据不足以归因；没有代码修复获批。

### 2026-10-18 内置浏览器差异诊断 C1 设置阶段停止

本轮基线为候选分支 HEAD 6dff4e1932681875ca794aba021470f2c20dad60；V4 记录的诊断来源 Tree 为 3973c56dc12007910152ed1fee47a979ebb33814。工作区原有 WIP 保持不变，本次未改业务源码或数据库。V4 冻结状态现为 STOPPED_AT_C1_NETWORK_SETUP_INVALID；准备文件/API绑定及工具测试、独立审核通过，具体文件路径和 SHA 见忽略归档。

准备绑定核对 23 项文件，API准备使用诊断编号17、18；未重复API。官方 markdownlint Node API 0.41.1 按 .markdownlint.json 对恢复方案V2精确检查1篇文档，前后 SHA 均为 74499BC7E5D990FE6A4829C444C85C32367ACAEF0970430D06B0F8780947D3F4，0 issues。Astra 对原方案SHA 9CF496F65D9975D7AA7B5FDDBB0C74BEEF8D2386E7058E0FB392A56E7B3ABD5A 的技术内容为 ADVISORY PASS、无 Required；当前 SHA 只包含地址排版与修订历史更改，未获得新 SHA 的独立内容审核绑定。

实际资源命令为 WMI 操作系统/总 CPU 单点采集，间隔5秒；只读 docker inspect allowlist 投影确认既有容器。三点 RAM 为 10.943/10.929/10.923 GiB，CPU 为 9/7/12%（均值 9.33%，峰值 12%）；C1 前点 10.921 GiB、21%，后点 10.577 GiB、19%。容器身份匹配，镜像 sha256:d39e3bded37b7c07ba27a6065fb32cfdc2ba80026be36f756c5ca73983c2cdd9，StartedAt 2026-10-18T02:05:12.701273586Z，running、OOM=false、restart=0。此资源证据不解释 C1 工具错误。

C1 仅进入自有 tab setup；Network.enable 失败并被中继归类为 RELAY_TOOL_ERROR，发生在冻结 runCase、项目点击、媒体读取和有效首帧之前。清理 reset_viewport 与 close_tab 成功；随后只读清单显示自有 tab 已关闭且原用户 tab 保留，但远端取消未获证明。C1 为1个 INVALID 诊断尝试，recovery UNKNOWN，series STOPPED、next=null、0个有效性能样本；其余案例未执行，未重试。不得把通用错误猜成 Network 不支持或 Developer mode 关闭。

历史 sample-01 的 1912.6 ms / SLOW_STOP / 1/9 预算与正式性能 FAIL（30/40，5180.254 ms）保持不变，首帧产品根因仍 UNKNOWN。旧 SQLite 审计只绑定 Tree 7674abb52e349de8be6fcb39091afda94fe3e7fa，不能替代当前诊断来源 Tree 3973c56dc12007910152ed1fee47a979ebb33814 的数据库审核。最终候选仍未创建，没有 commit 或 push。

Astra 曾判定 C1 为诊断工具 setup INVALID，不是候选必需测试 FAIL。该 C1 阶段记录完成时，无媒体能力预检尚未执行；后续最终预检结果见下一节。这些预检均不恢复或重置已停止的 V4 六例组。详细归档见 .ai/unfinished-20261018/builtin-differential/builtin-cdp-preflight-stage-archive-20261018T041344246Z.md，SHA256 4A2B1B058F567B3AA253E405A09C19F2D47D731263E009710D3B371FE2ED6E6A。

### 2026-10-18 内置浏览器最后一次无媒体能力预检失败

恢复预检计划 V3 和其 Node API Markdown 检查分别绑定 SHA 526082A59BC36151E6E762867A3EC5131ADBA608CAD6CA4A06E806026AB6E51D 与 B1503E149E81BAD281A7D5EFA0AD16422AD25DC276557088725ED593A0DAD25B。第一次无媒体预检因 network_cursor 等待超时为 UNKNOWN；冻结的第二次、最后一次预检结果为 CAPABILITY_PREFLIGHT_ONLY / FAIL。

本次健康页导航和重载均有尝试记录，但网络采集没有找到与该页面关联的精确 GET 或 HTTP 200：cursor 为 18 到 33，event_count=0，页面来源匹配且单页采集完成，exact_get_health_request=false、response_200=false，失败原因 HEALTH_ASSOCIATION_UNPROVEN。readEvents 和 7 项 Runtime capability probe 的步骤状态为成功，不等于健康页网络捕获通过。未执行三个 controls，未调用项目 API，未读取或采样媒体。tab 6 已关闭；remote_timeout_cancellation 未获证明。该结果不证明浏览器不支持网络捕获，也不解释产品首帧原因。

V4 旧组仍 STOPPED_AT_C1_NETWORK_SETUP_INVALID，C1 INVALID、recovery UNKNOWN、有效性能样本为0；不重试 C1、不重跑前两次预检、不恢复旧组六例。既有 1912.6 ms 诊断与正式 FAIL（30/40、5180.254 ms）保持原结论，产品根因仍 UNKNOWN。最终候选未创建，没有源码或数据库变更、commit 或 push。Astra 独立复核结论为 DIAGNOSTIC_CAPABILITY_GATE BLOCKED，核对了 C1、第一次预检和最后一次预检三份收据 SHA；无新增 Required 源码修改。该门禁止继续媒体或正式候选验收，2/2 预检额度已用尽、不得第三次。source_tab_matches=true 但 event_count=0 不是请求身份新证据，reload 调用成功也不证明 HTTP 200。

根的只读平台核验记录： [官方 Browser 文档](https://learn.chatgpt.com/docs/browser#developer-mode)说明 Settings > Browser 的 Enable full CDP，提供[设置页直达入口](codex://settings/browser-use)，并指出组织策略可以禁用。ProgramData 和 user requirements 两处目标文件均不存在，user config 中未发现对应显式 flag；这不证明桌面 Browser 设置当前启用或禁用。观察到的 MSIX OpenAI.Codex 版本为 26.1013.4894.0，primary runtime 版本为 26.1007.641.0；不据此判断最新或过旧。根已异步询问用户直达入口状态，等待回复，未更改设置。

本阶段的证据收据与完整边界见忽略归档 .ai/unfinished-20261018/builtin-differential/builtin-cdp-preflight-final-stage-archive-20261018T042248616Z.md，SHA256 84F535B2E0A8EFE25B33361CC4784CDDE888C1512CC9C2FD849386D7872694AF。

### 2026-10-18 内置浏览器重启后工具检查

恢复方案 SHA256 为 5CED84870094D481ECDCE4B97F1A055BC7A32C7CD795C2854007610D136219C0；Astra 的 PLAN_REVIEW 为 PASS（ADVISORY），不是最终 B 审核。用户报告 Enable full CDP access 已开启，先前设置未知，原因未确定。

公开 js_reset 成功后，首个 getState 仍在 JS 执行前失败（wall 0.0368 秒）。用户随后报告 Codex 已重启。重启后当前 root 聊天仅执行一次 getState 检查，仍在 JS 执行前失败，原始错误为 failed to write kernel assets: 系统找不到指定的路径。 (os error 3)，tool wall time 0.0546 秒；未执行 JS、未取得页面清单、无浏览器操作。当前状态为 USER_REPORT_RESTARTED、POST_RESTART_ORIGINAL_CHAT_TOOL_CHECK=FAIL。此后停止，未重试、未再次 reset。具体内部路径和原因 UNKNOWN。

用户转述另一聊天于 2026-10-18 北京时间约 14:17 的 getState 成功，返回 iab 与 mcpapps 两组 tabs[]。该证据只记为 EXTERNAL_AGENT_REPORT / other_chat_initialization=PASS_REPORTED，不是当前 root 聊天实测。当前聊天失败不能证明全局故障；另一聊天成功报告也不能证明当前聊天恢复。用户安排其他 Agent 排查工具初始化。

本轮仍没有媒体或正式能力预检；旧 C1 STOPPED、预检额度 2/2 已用尽、有效新样本为 0，正式性能 FAIL（30/40，5180.254 ms）保持不变。DIAGNOSTIC_CAPABILITY_GATE、TWO_REVIEWER_GOVERNANCE 和 CANDIDATE_TEST_IDENTITY_GOVERNANCE 仍为 BLOCKED。没有代码、数据库、commit 或 push 操作；原有 WIP 与暂存区保持。完整阶段归档见 .ai/unfinished-20261018/builtin-kernel-recovery-stage-archive-20261018.md，SHA256 96C221EB235E29DCA7F474F27FB5A1AFBAD41CC46C7DE80501898E4DFCB23112。

### 2026-10-21 软件交付延续状态

基线 SHA：4d91b5a90b9e360da55169edbbc9500190b6a5fc（隔离测试 Tree）；日期：2026-10-21。实际命令仅只读核对 git status --short、git diff 并读取冻结与证据 ledger；未运行测试、构建、服务或 Android。T 上 build/test ledger PASS，R4 数据库及导入/导出/取消/重启 PASS_WITH_LIMITS，均不是当前候选验收。首帧仍 FAIL（30/40，最差 5180.254 ms），C6 BLOCKED、C7 资源窗当时 NOT_RUN；10/18 浏览器观测阻断为历史，当前 getState/健康 C3 已恢复，新 C7 媒体诊断 NOT_RUN。真机 EXTERNALLY_OWNED，5554 安装未知不作为本轮软件诊断前置门。候选、最终 B、push、最新 Pro 与 RC 未创建。WIP/index 分离风险见[软件续交付报告](reports/2026-10-21-software-delivery-continuation.md)；10/18 WIP 正文保留。

### 2026-10-21 资源与真机续接

前述 C7 资源窗 NOT_RUN 是较早快照。本次 C7 执行结果为 UNKNOWN/SETUP_FAILED：采样函数在 collector dot-source 前被调用，命令退出码 1；原始 stdout/stderr 缺失，现存 stdout 是事后重构摘要。0 个样本点仅说明没有记录样本，不证明 CIM 未被调用；尝试已消耗，不再补采。

C8（2026-10-21 07:33:51.9273747Z–07:34:04.0356474Z）BLOCKED：CPU 均值 62.333333333333336%、峰值 74%，RAM 最低 6.713455 GiB，未超时。结果 SHA `8690047CEE78137E22B6A65C1FFDE6398FC86E92888CAC11DB58828F91E31E4F`；外层 execution SHA `05ADBC6B0B864E91EF4159991067060EEA0B831AC9561416879C85C6478DD2BC`。按既有 Phase 1 规则可在新软件窗口派生 `BUILD_TEST_SAFETY=ADMITTED_CPU_CONTENDED`，仅用于串行构建/功能测试，性能门仍阻断；未创建新候选、未运行新测试，也不再采集资源。

真机测试由 thread `01a15d0c...` 负责；实例已识别为受控 Redroid（5554，EXTERNALLY_OWNED），不能作为实体 Android 通过或替代真机验收。此前快照中的 5554 描述按本段更新解释；其余旧 WIP 正文保持原样。

### 2026-10-21 ec8 候选与 F2/C10 当前状态

独立候选分支为 `codex/software-delivery-20261021`，HEAD/base 为 `6dff4e1932681875ca794aba021470f2c20dad60`，当前未配置 upstream；现有 index Tree 为 `ec8acc4da5b4b70b9ba84c9a797bf6c6a11be7bb`。该 Tree 上 7 项检查与 R2 定向 race 共 8 项 PASS；账本本身 PASS，但候选测试 attestation 为 BLOCKED。F2 修复和本次文档修改尚未绑定到新 Tree。

F2 实际 UI 检查在撤销后观察到 fresh GET 返回音量 1、面板仍为 0，结果为 FAIL。两个工作区文件已修复，F2 定向 16/16、EditorPage 文件 138/138、TypeScript 与构建开发检查 PASS；修复后未重跑实际 UI，也未运行新的整个 web suite。F3/F4/F5 的既有源码修复不等于本轮 UI 验收通过。新镜像导入、完整解码、静音/有声音量、真实取消与重启有有限 PASS；数据库检查绑定旧 Tree，只证明只读快照完整性。

C10 资源准入为 PASS，但仅授权诊断；后续环境预检因 raw DPR `0.9999999801317828` 不等于输入 `1` 而 BLOCKED，未 arm、未 click、媒体样本为 0。ec8 隔离数据库审计另为 `PASS_WITH_LIMITS`：`query_only=1`、integrity OK、外键违规 0、四项逻辑引用计数为 0，数据库文件前后未变；它不证明迁移或生产。正式首帧 30/40 FAIL（最大 5180.254 ms）和旧 1/9 FAIL 保留，根因 UNKNOWN。F2 修复尚未经过新候选 UI 验收或最终独立审查；候选新 Tree、最终 B、commit/push、Pro、RC 均未完成，设备计划尚未绑定 RC/APK，不能派发。详见[软件续交付报告](reports/2026-10-21-software-delivery-continuation.md)。

### 2026-10-25 P9 F4/F5 受控执行完成

冻结 `p9-execution-freeze-v5`（绑定）+ `v6`（修订，独立审核 GO）下，P9 F4/F5 全部 8 用例于受控设备 {lan-ip}:5554 执行 PASS（run10，2026-10-25 02:12–02:13 +08）：F4 多源缩略图/双指缩放/单指横移/缺失源404 + F5 冷A释放/冷B取消/暖B释放/暖B取消。交付会话因模型服务繁忙于 00:36:44 中断，由监控轮次按无人值守合同接续完成；两处冻结库修订（orientation 解析设备格式、SCRIPT_ID_INVALID 收窄到活跃 registration）经 36/36 离线复测并记入 snapshot-v4。证据等级 CONTROLLED_DEVICE_WEBVIEW，不等同实体设备或生产 HTTPS；PINCH 缩放未见尺度级变化（仅布局重算）已如实记录。CA 262228e6.0 已按授权（仅 5554、测后移除）清除，nginx v2/reverse/forward 已收尾，代理文件恢复核验 200。详见[P9 F4/F5 执行报告](reports/2026-10-25-p9-f4f5-execution-report.md)。候选、最终 B、RC、正式首帧与网页复审状态不变，未创建。

## 9. 后续工作入口

不得自动启动业务切片。任何新任务都要先按 [`../AGENTS.md`](../AGENTS.md) 判定风险等级，并从以下入口之一开始：

- 修复已确认缺陷：走审核、冻结问题、RED → GREEN → 回归。
- 新功能或跨模块变化：先形成可审核切片和冻结契约。
- 外部验收：先获得目标设备、NAS、凭证或证书的明确授权，再执行最小必要操作。
- 文档或流程变更：核对本文件、工程工作流和项目红线是否一致，避免重复事实源。

## 10. 关联文档与维护规则

| 目的 | 文档 |
| --- | --- |
| Local Codex 入口 | [`../AGENTS.md`](../AGENTS.md) |
| 工程流程 | [`AI-ENGINEERING-WORKFLOW.md`](AI-ENGINEERING-WORKFLOW.md) |
| 项目红线 | [`PROJECT-AGENT-OVERLAY.md`](PROJECT-AGENT-OVERLAY.md) |
| 产品需求 | [`superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`](superpowers/specs/2026-06-01-mobile-video-editor-requirements.md) |
| 当前 AI 设计 | [`superpowers/specs/2026-08-07-ollama-ai-plan-design.md`](superpowers/specs/2026-08-07-ollama-ai-plan-design.md) |
| 最新变更 | [`../CHANGELOG.md`](../CHANGELOG.md) |

更新本文件时必须写明基线 SHA、执行日期、实际命令与证据等级。只保留最近 10 条单独修订历史；旧证据应链接到正式报告，不复制到本文件。
