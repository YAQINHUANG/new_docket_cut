# new_docket_cut 项目状态

**修订历史：**

- V1-V4 (2026-08-10): 建立独立状态真源、收敛治理入口与长期红线，并将快照基线改为任务开始时动态确认。
- V5-V10 (2026-08-11—2026-08-21): 记录 AUDIT-001～006 的 Source 引用保护、迁移 fail-closed、AI 计划校验、异步导入生命周期和路径级清理收口；历史测试只适用于各自快照。
- V11-V17 (2026-10-11): 汇总五项整改各阶段 Go、前端、Docker 和浏览器证据；旧首帧样本当时未达标，测试结论仅适用于原记录快照。
- V18 (2026-10-13): 更新新镜像 P-03 受控结果、ABBA 与 F3 证据边界，纠正首帧目标时间措辞；记录用户已授权的连续交付和最终候选身份门禁。
- V19 (2026-10-13): 更正候选 Tree 的暂存、隔离测试和复审顺序，区分 V2 正式采样前中止的 attempt 1，并校正 F5 中线与 Docker 历史/当前镜像状态。

## 1. 累计基线快照

| 项目 | 启动快照（2026-10-11） |
| --- | --- |
| 产品 | 手机端远程视频编辑器，面向 NAS/远程部署与移动端操作。 |
| 基线分支 | `main`，SHA `8a901dd41e254419456c2b8a85e4a1f8e669f840`，Tree `208a6267d0f7dcdbd9352baec87eb671a7db9859`。 |
| 累计候选分支 | `codex/issue-undo-noop-transform-history-v1`，HEAD/upstream `c0d3f8b5f5d6e3bdd2f998010f32e354da42ed29`，Tree `e2174c0ed47dcde4fe8aa68ae02dfee101d915f2`，领先 main 9 个提交。 |
| 当前工作树 | 候选目录 `D:/Dev/new_docket_cut-issue-undo-noop-v1`；源码与测试含未提交 WIP，不能把 HEAD/远端 Tree 当成本轮源码 Tree。主目录 `E:/Qin/ai/new_docket_cut` 保持 clean。 |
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
