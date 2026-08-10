# new_docket_cut 项目状态

**修订历史：**

- V3 (2026-08-10): 记录本轮治理文档本地审核结果；8 个 Markdown 文件通过格式、链接、范围、编码和 CodeGraph 门禁，仍处于 WIP，未 commit 或 push。
- V2 (2026-08-10): 修正治理文档已推送后的基线口径，区分当前 GitHub 治理基线与最近业务代码基线，并记录本轮审核后提交模式。
- V1 (2026-08-10): 建立独立状态真源，按当前源码、配置、Git 基线和已验证证据重新梳理产品范围、运行边界与外部阻断。

## 1. 快照边界

| 项目 | 当前事实 |
| --- | --- |
| 产品 | 手机端远程视频编辑器，面向 NAS/远程部署与移动端操作。 |
| 基线分支 | `main`。 |
| 当前 GitHub 治理基线 | `c43af10a6dc8c2fd55b26937c0b48918ae78e0f1`（`main`，2026-08-10）。 |
| 最近业务代码基线 | `1fdca6e8fc119767e6fbf16ac21604d2bc001ae7`。`c43af10` 仅包含治理文档。 |
| 远程事实源 | `origin`：`https://github.com/YAQINHUANG/new_docket_cut.git`。 |
| 快照时间 | 2026-08-10，开始本轮治理整改时 `HEAD` 与 `origin/main` 均为 `c43af10`，工作树干净。 |
| 当前批准工作 | AI 工程治理文档整改；纯文档范围，不修改业务代码、测试、数据库、Schema、配置、依赖或业务需求。 |
| 当前工作模式 | 审核后提交模式；本轮完成本地治理审核后停止，未授权 commit 或 push。 |
| 当前工作树状态 | 本轮整改中的本地文档变更属于 WIP，未作为 GitHub 事实源交接。 |

本文记录的是可追溯状态，不替代运行时测试。后续任务必须先执行 `AGENTS.md` 的启动命令，并按当前 SHA 更新结论。

`PROJECT-AGENT-OVERLAY.md` 只保留长期项目红线；现行流程以 `AGENTS.md` 和 `AI-ENGINEERING-WORKFLOW.md` 为准，历史流程资料不覆盖现行规则。

## 2. 产品与代码结构

| 层 | 当前实现 | 关键位置 |
| --- | --- | --- |
| 后端 | Go 1.26、Gin、认证、中间件、REST API 与 WebSocket 进度推送。 | `cmd/server/main.go`、`internal/api/`、`internal/auth/`、`internal/wshub/` |
| 数据与事务 | SQLite，包含项目、素材、片段、快照、导出、标记、关键帧、用户操作、AI 建议和 AI 计划。 | `internal/store/store.go` |
| 媒体处理 | FFprobe/FFmpeg 导入、代理、缩略图、波形、预览与导出。 | `internal/media/`、`internal/api/api.go` |
| 前端 | React、TypeScript、Vite；编辑器、时间线、素材、导出、存储和 AI 面板。 | `web/src/` |
| 原生壳 | Capacitor，包含 API 地址恢复、相册选择、触觉反馈、状态栏和 Android 工程。 | `web/src/native.ts`、`android/` |
| 部署 | 单个 `app` 服务，宿主端口由 `APP_HOST_PORT` 控制，数据目录挂载到容器。 | `docker-compose.yml`、`docker-compose.local.yml` |
| 配置 | YAML，覆盖存储、CORS/Cookie、外部存储白名单和 cloud/ollama/hybrid LLM。 | `config.example.yaml`、`internal/config/config.go` |

## 3. 已进入源码的功能范围

- 项目、素材和片段 CRUD；导入时 QuickHash 去重、FFprobe 探测、720p/480p 代理、缩略图和波形。
- Canvas 时间线、拖动滚动、双指缩放、拆分、删除、合并、复制、排序、撤销/重做与片段分组。
- 预览变换、调速、音量/静音、淡入淡出、调色、模糊填充、倒放、定格帧、标记点与关键帧。
- 基于 FFmpeg 的导出、取消、重试、状态与导出历史。
- 用户主动触发的存储统计、孤儿源删除、清理和外部目录转移；路径白名单、引用计数和项目归属由服务端控制。
- AI 建议、操作日志和 AI 剪辑计划；计划异步状态为 `generating`、`pending`、`failed`、`applied` 或 `rejected`。
- PWA 与 Capacitor 原生壳的 API Base URL、同源/跨域配置、相册选择和移动端交互。

## 4. 当前 AI 计划实现

`internal/llm/llm.go` 已实现 cloud 与 Ollama 客户端。Ollama 使用独立的 `plan_model` 和 `vision_model`；`llm.model` 只承担兼容回退。

计划生成采用非流式 JSON、JSON Schema、固定随机参数，并在服务端复核版本、动作、稳定 `clip_id`、时间、速度和数值边界。非法模型输出整体失败，不写入可应用计划。`internal/api/api.go` 在后台任务完成后才从 `generating` 更新为 `pending` 或 `failed`，应用计划仍在服务端按项目与片段状态执行事务化校验。

该能力的设计和实施记录见：

- [`superpowers/specs/2026-08-07-ollama-ai-plan-design.md`](superpowers/specs/2026-08-07-ollama-ai-plan-design.md)
- [`superpowers/plans/2026-08-07-ollama-ai-plan.md`](superpowers/plans/2026-08-07-ollama-ai-plan.md)

## 5. 本地验证快照

以下命令在本状态文档编辑前、基线 `1fdca6e` 上实际执行：

| 验证 | 结果 | 证据边界 |
| --- | --- | --- |
| `go test -tags test ./... -short` | 通过。 | 覆盖 Go 单元/集成测试；不替代 NAS、设备或生产环境。 |
| `web` 中 `vitest run src/EditorPage.test.tsx src/Timeline.test.tsx` | 通过，196 项测试。 | 仅覆盖编辑器和时间线的相关前端回归。 |
| `npx.cmd tsc -b` | 通过。 | TypeScript 类型构建。 |
| `npm.cmd run build` | 通过。 | 当前前端生产构建。 |
| `git diff --check` | 通过。 | 基线提交前的文本空白检查。 |
| CodeGraph `status` / `sync` | 通过，索引已是最新。 | 静态代码索引，不是运行时验收。 |

`go vet`、`staticcheck` 和完整前端套件在历史 V5.39 记录中通过，但未在本次状态文档编辑前重新执行；若本次或后续代码修改涉及对应范围，必须重新运行并记录当前输出。

## 6. 本轮治理文档验证

本轮为纯治理文档整改，只验证文档和仓库治理边界，不运行完整业务回归：

| 验证 | 结果 | 证据边界 |
| --- | --- | --- |
| Markdownlint | 8 个目标 Markdown 文件、0 issues。 | 仅证明文档结构格式；不证明业务代码。 |
| Markdown 本地链接 | `LOCAL_GOVERNANCE_LINKS_OK`。 | 检查现行入口、状态、Overlay、目录 README 及两个历史入口顶部链接；历史正文链接不被升级为现行契约。 |
| 文档范围合同 | `GOVERNANCE_CONTRACT_OK`。 | 三种工作模式、风险解耦、历史入口、Overlay 红线、兼容入口和状态基线均通过。 |
| `git diff --check` | 通过。 | 当前工作树文本空白检查。 |
| UTF-8 | 8 个目标文件均 UTF-8、无 BOM。 | 编码检查。 |
| CodeGraph | sync 显示 `Already up to date`；status 为 197 files、3404 nodes、8322 edges。 | 静态索引，不是运行时验收。 |
| 业务回归 | 未运行。 | 本轮未修改业务代码、测试、配置、数据库或 Schema。 |

## 7. 运行时与外部验收矩阵

| 场景 | 最新已知证据 | 当前结论 |
| --- | --- | --- |
| 本地 Docker/compose | 2026-08-06 在 `APP_HOST_PORT=18080` 完成镜像构建、health、登录与项目 CRUD。 | 历史本地证据；本次未重跑。 |
| Ollama 隔离服务 | 2026-08-07 记录过 `202 → pending → applied` 的非空计划链路。 | 历史本地模型证据；当前环境需重跑。 |
| Redroid 5554 PWA | 2026-08-07 记录过生成、查看并接受一项计划。 | `CONTROLLED_PWA_REDROID_SUBSTITUTE`，不等同实体设备。 |
| Redroid 原生 HTTPS | 2026-08-05 记录登录、导入、编辑和 480p 导出。 | `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不等同可信生产 HTTPS。 |
| 飞牛 / NAS | 仅确认过 fnOS 管理端口与部分网络可达；未确认项目 API、授权 SMB 或真实业务链路。 | `【阻断】`。 |
| 实体 Android / iOS / 鸿蒙 | 未取得当前实体设备、人工触控和真实性能原始证据。 | `【阻断】`。 |
| 可信生产 HTTPS 与发布签名 | 真实 CA、release keystore 和正式发布包未提供。 | `【阻断】`。 |

低等级证据不能覆盖高等级验收。Redroid、mock、受控浏览器、受控 HTTPS、历史报告和单一端点观测都必须保留原有等级标签。

## 8. 当前阻断与剩余风险

- 飞牛上的实际项目服务地址/API、授权 SMB 账号和可控的真实媒体环境未提供。
- 可信生产 HTTPS 所需真实 CA 与主机配置未提供；不得用自签名或跳过校验替代。
- 实体 Android、iOS、鸿蒙设备和人工触控/性能证据未取得。
- NAS 大文件导入取消、弱网、源变更和 P-03/P-04/P-08 真机原始性能数据未闭合。
- release keystore 和正式签名发布包未提供。

这些不是软件测试失败；在缺少对应外部条件时应明确写为 `【阻断】`，而不是降低验收目标。

## 9. 后续工作入口

当前没有自动启动的业务切片。任何新任务都要先按 [`../AGENTS.md`](../AGENTS.md) 判定风险等级，并从以下入口之一开始：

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
