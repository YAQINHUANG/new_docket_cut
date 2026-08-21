# new_docket_cut 项目状态

**修订历史：**

- V5 (2026-08-11): 同步 AUDIT-001～005 整改后的 Source ownership/历史引用删除防线、必需迁移 fail-closed、统一 AI 计划校验、Origin gate 和 provider 错误隔离边界。
- V6 (2026-08-13): 基于 `codex/audit-001-005-redroid@c09b4cc3b0c021ef6194776b52bad9c205f76691` 补齐 orphan 列表与删除入口的全局 Source 引用保护；通过 Store 定向测试、临时 SQLite/DataDir 和真实 httptest handler 验证 409、DB 行、B clip 与五类文件保留。当前仍为未提交本地 WIP。
- V7 (2026-08-18): 核对 `codex/audit-001-005-redroid@d0ce7fa550a62a69525e73ebbcf83c8159cf6e7e` 已推送；继续收口 AUDIT-001 的 Source 删除与新 clip/Source copy 并发边界。本轮本地改动仍为未提交 WIP，Issue #1 等待 Web Fix Review，不能表述为已完成。
- V8 (2026-08-20): `codex/audit-001-005-redroid@6ba14316454e1c695ddd3166943359f906c3bc3c` 已提交并推送，完成 AUDIT-006 异步 import 生命周期与 PR #6 P2 路径级 cleanup lease/manifest 收口；全量 Go、vet、staticcheck、定向 race、Markdownlint 和 CodeGraph 验证通过，当前工作树干净。真实 NAS、生产文件系统、实体设备和 Web A Final Acceptance 仍未完成，不能扩大为生产通过。
- V9 (2026-08-21): 基于当前 `23ba6397984506bba3923b6d13f8546f137d03d3` 重新执行 Go/前端全量测试、vet、staticcheck、TypeScript、生产构建和受控 Chromium 冒烟；Go 与前端全量测试、静态检查、构建均通过，浏览器冒烟三组视口六个 Tab 共 18 个场景全部通过且无溢出，Docker daemon 未运行仍保持阻断标记。
- V10 (2026-08-21): 完成当前 SHA 的 API 并发门禁复核：短模式 20 轮通过（374.451 秒），设计内置 95 秒超时路径单独通过（90.503 秒）；同一集合使用 300 秒预算的首次尝试因累计耗时超时，已证明是预算不足而非测试断言失败。
- V4 (2026-08-10): 将状态快照基线改为任务开始时动态确认的口径，移除会话级 Git 状态，并验证最近业务代码基线未变化。
- V1-V3 (2026-08-10): 建立独立状态真源，收敛治理入口、工程流程、长期红线和历史资料边界。

## 1. 快照边界

| 项目 | 当前事实 |
| --- | --- |
| 产品 | 手机端远程视频编辑器，面向 NAS/远程部署与移动端操作。 |
| 基线分支 | `main`。 |
| 状态快照起始基线 | `48f0efb41e8386b5df0b4e8755ab1ac55925c9df`；本次状态整理开始时的真实 `HEAD`。 |
| 最近业务代码基线 | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7`；已核对其后至状态快照起始基线的提交，均只修改治理 Markdown。 |
| 当前 GitHub HEAD | 每次任务开始时通过 `git fetch origin`、`git rev-parse HEAD` 和 `git rev-parse origin/main` 动态确认；本文件不维护固定 SHA。 |
| 远程事实源 | `origin`：`https://github.com/YAQINHUANG/new_docket_cut.git`。 |
| 快照时间 | 2026-08-10。 |

本文记录的是可追溯状态，不替代运行时测试。后续任务必须先执行 `AGENTS.md` 的启动命令，并按当前 SHA 更新结论。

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

## 5. 本地验证快照

以下是最近一次实际修改业务代码基线 `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` 上的有效验证证据；本节不用于声明当前 GitHub HEAD。

| 验证 | 证据 SHA | 结果 | 证据边界 |
| --- | --- | --- | --- |
| `go test -tags test ./... -short` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过。 | 覆盖 Go 单元/集成测试；不替代 NAS、设备或生产环境。 |
| `web` 中 `vitest run src/EditorPage.test.tsx src/Timeline.test.tsx` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过，196 项测试。 | 仅覆盖编辑器和时间线的相关前端回归。 |
| `npx.cmd tsc -b` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过。 | TypeScript 类型构建。 |
| `npm.cmd run build` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过。 | 当前前端生产构建。 |
| `git diff --check` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过。 | 基线提交前的文本空白检查。 |
| CodeGraph `status` / `sync` | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7` | 通过，索引已是最新。 | 静态代码索引，不是运行时验收。 |

### 当前 SHA 复核（2026-08-21）

当前复核基线为 `codex/audit-001-005-redroid@23ba6397984506bba3923b6d13f8546f137d03d3`，本地与远程同名分支 SHA 一致，工作树干净。

| 验证 | 结果 | 证据边界 |
| --- | --- | --- |
| `go test -tags test ./... -short -count=1 -timeout 300s` | 退出码 0，所有有测试包通过。 | 当前 SHA 的本地 Go 单元/集成测试；不替代 NAS、设备或生产环境。 |
| `npx.cmd vitest run --pool=threads --maxWorkers=1` | 43 个测试文件、901 个测试通过，退出码 0。 | 当前 SHA 的前端回归；测试环境 Canvas/Media `Not implemented` 提示未造成失败。 |
| `go vet -tags test ./...` / `staticcheck -tags test ./...` | 均退出码 0。 | 当前 SHA 静态检查。 |
| `npx.cmd tsc -b --pretty false` / `npm.cmd run build` | 均退出码 0。 | 当前 SHA TypeScript 与生产前端构建。 |
| `go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` | 退出码 0，20 轮通过，耗时 374.451 秒。 | 当前 SHA 的并发、AI 计划和 V539 回归；`-short` 只跳过明确标记的长超时测试。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | 退出码 0，耗时 90.503 秒。 | 当前 SHA 的设计内置长超时路径单轮验证。 |
| 同一短模式集合使用 `-timeout 300s` | 退出码 1，约 300 秒测试超时；单轮基线为 19.434 秒。 | 门禁预算不足；不作为业务代码断言失败，正确的 600 秒预算已通过。 |
| `node.exe scripts/browser-smoke-v539.mjs` | `[v5.39] PASS`；三组视口 × 六个 Tab 共 18 个场景，全部 `failed=0`，页面和 `.phone` 溢出均为 0。 | 当前构建、临时 Go 服务和受控 Chromium；报告见 [`report-v539.json`](test-results-browser-v539/report-v539.json)，不等同实体设备或生产 HTTPS。 |
| CodeGraph status | 205 个文件、3666 个节点、9177 条边；当前无已知待同步代码变更。 | 静态索引，不是运行时验收。 |

`go vet`、`staticcheck` 和完整前端套件的历史缺口已由本节当前 SHA 证据补齐。

## 6. 运行时与外部验收矩阵

| 场景 | 最新已知证据 | 当前结论 |
| --- | --- | --- |
| 本地 Docker/compose | 2026-08-21 `docker compose version` 可用，但 `docker version` 无法连接 `dockerDesktopLinuxEngine`；未运行当前 compose。 | `【阻断】`；Docker daemon 未运行，不能宣称当前 SHA 的 Docker/compose 通过。 |
| 当前 SHA 受控 Chromium | 2026-08-21 使用当前 `web/dist`、临时 Go 服务和 Chromium 149.0.7827.55 完成三组视口 × 六个 Tab 的 18 个场景，全部通过；服务和浏览器清理均 `ok=true`。 | `CONTROLLED_LOCAL_BROWSER`；不等同实体设备、真实 NAS 或可信生产 HTTPS。 |
| Ollama 隔离服务 | 2026-08-07 记录过 `202 → pending → applied` 的非空计划链路。 | 历史本地模型证据；需要使用当前 SHA 和当前环境重新验证。 |
| Redroid 5554 PWA | 2026-08-07 记录过生成、查看并接受一项计划。 | `CONTROLLED_PWA_REDROID_SUBSTITUTE`，不等同实体设备。 |
| Redroid 原生 HTTPS | 2026-08-05 记录登录、导入、编辑和 480p 导出。 | `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不等同可信生产 HTTPS。 |
| 飞牛 / NAS | 仅确认过 fnOS 管理端口与部分网络可达；未确认项目 API、授权 SMB 或真实业务链路。 | `【阻断】`。 |
| 实体 Android / iOS / 鸿蒙 | 未取得当前实体设备、人工触控和真实性能原始证据。 | `【阻断】`。 |
| 可信生产 HTTPS 与发布签名 | 真实 CA、release keystore 和正式发布包未提供。 | `【阻断】`。 |

低等级证据不能覆盖高等级验收。Redroid、mock、受控浏览器、受控 HTTPS、历史报告和单一端点观测都必须保留原有等级标签。

## 7. 当前阻断与剩余风险

- 飞牛上的实际项目服务地址/API、授权 SMB 账号和可控的真实媒体环境未提供。
- 可信生产 HTTPS 所需真实 CA 与主机配置未提供；不得用自签名或跳过校验替代。
- 实体 Android、iOS、鸿蒙设备和人工触控/性能证据未取得。
- NAS 大文件导入取消、弱网、源变更和 P-03/P-04/P-08 真机原始性能数据未闭合。
- release keystore 和正式签名发布包未提供。

这些不是软件测试失败；在缺少对应外部条件时应明确写为 `【阻断】`，而不是降低验收目标。

## 8. 后续工作入口

不得自动启动业务切片。任何新任务都要先按 [`../AGENTS.md`](../AGENTS.md) 判定风险等级，并从以下入口之一开始：

- 修复已确认缺陷：走审核、冻结问题、RED → GREEN → 回归。
- 新功能或跨模块变化：先形成可审核切片和冻结契约。
- 外部验收：先获得目标设备、NAS、凭证或证书的明确授权，再执行最小必要操作。
- 文档或流程变更：核对本文件、工程工作流和项目红线是否一致，避免重复事实源。

## 9. 关联文档与维护规则

| 目的 | 文档 |
| --- | --- |
| Local Codex 入口 | [`../AGENTS.md`](../AGENTS.md) |
| 工程流程 | [`AI-ENGINEERING-WORKFLOW.md`](AI-ENGINEERING-WORKFLOW.md) |
| 项目红线 | [`PROJECT-AGENT-OVERLAY.md`](PROJECT-AGENT-OVERLAY.md) |
| 产品需求 | [`superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`](superpowers/specs/2026-06-01-mobile-video-editor-requirements.md) |
| 当前 AI 设计 | [`superpowers/specs/2026-08-07-ollama-ai-plan-design.md`](superpowers/specs/2026-08-07-ollama-ai-plan-design.md) |
| 最新变更 | [`../CHANGELOG.md`](../CHANGELOG.md) |

更新本文件时必须写明基线 SHA、执行日期、实际命令与证据等级。只保留最近 10 条单独修订历史；旧证据应链接到正式报告，不复制到本文件。
