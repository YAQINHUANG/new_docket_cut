# new_docket_cut 项目覆盖层

**修订历史:**

- V45 (2026-08-06): 当前源码在 `192.168.192.159:5554` redroid 原生 HTTPS 回归 exit `0`；登录、项目、Photo Picker、上传/导入 `202`→`ready`、素材 UI、追加片段、480p 导出通过，P-03 `126/150/153ms`、P-08 `712ms`、清理 10/10 全 True。飞牛 `443/445/5666/5667` 可达但项目常见端口无响应；本机 Docker CLI 与 `127.0.0.1:8080` 请求超时。

- V44 (2026-08-05): 只读复核飞牛 ZeroTier 地址 `192.168.192.159` 的应用端口：`443/445/5666/5667` 可达，常见应用端口含 `8080` 均未监听；`5666/5667` 为 fnOS 管理页，`/api/health` 返回 `404`，未发现项目 API。SMB harness contract、Android bootstrap 安全门禁和 native media contract 均 PASS；未执行远端写入。

- V43 (2026-08-05): 对抗性审核收口 P2-V539-SEC-3：export/AI 的 `last_error` 在客户端响应和生产写入路径统一脱敏 Windows/UNC/POSIX 路径及 HTTP/SMB/WebSocket 内部 URL，服务端日志保留原始错误；导出状态、AI 轻量状态和路径/URL 单测均通过，异地组网与 redroid→飞牛 ZeroTier 路径已确认。真实 CA、飞牛项目 API/实际端口、SMB 授权、实体设备、弱网、真机性能和发布签名仍 BLOCKED。

- V42 (2026-08-05): 在提交 `a7cd0f4` 后重跑 5554 当前 APK 原生 HTTPS 受控链路 exit `0`；P-03 `150/226/346ms`、P-08 `690ms`，登录、项目、相册、导入、素材 UI、导出和 10 项清理通过。异地组网与 redroid→飞牛 ZeroTier 路径已确认，但可信生产 HTTPS、飞牛项目 API、授权 NAS、实体设备和发布签名仍 BLOCKED。

- V41 (2026-08-05): 按 RED→GREEN 补齐 Android 生产 CA bootstrap：`-ProductionCaPath`/`-ProductionHost` 成对注入、host-scoped main、有效 X.509 PEM/私钥/主机校验、遗留 CA fail-closed 和 `NOT_PROVIDED` 状态；Pester 8/8 与真实工作区 `-SkipSync` 门禁通过。当前无真实 CA，可信生产 HTTPS、飞牛项目 API、授权 NAS、实体设备和发布签名仍 BLOCKED。

- V40 (2026-08-05): redroid 经 ZeroTier/飞牛宿主 `192.168.192.159` 可达 `80/443/445/5666/5667`，fnOS 管理页与 Tailscale `100.97.138.46:5667` 正文一致；两条地址 `8080` 均未监听。异地组网与容器到飞牛路径已确认，阻断转为应用服务部署/实际 API 端口、可信 CA、授权 NAS、实体设备与发布签名。

- V39 (2026-08-05): 提交 `2034afb` 后 5554 原生 HTTPS 受控回归 exit `0`，P-03 `203/286/323ms`（p95 `<300ms`）、P-08 `1350ms`、清理 10/10 全 True；redroid `eth0` 经 `172.27.0.1` 有默认路由，但到 fnOS `100.97.138.46` 的 `443/445/5667` 超时，异地组网存在而容器到 fnOS 的端到端转发仍待确认。

- V38 (2026-08-05): 只读识别 `100.97.138.46` 的 443→5667 管理页标题为“飞牛 fnOS”，TLS leaf 为 `O=fnOS, CN=fnOS` 自签名；仅确认疑似 fnOS 端点，不关闭 SMB 授权或可信 CA 门禁。

- V37 (2026-08-05): Tailscale 在线对端 `100.97.138.46` 只读预检显示 TCP `445`/`443` 可达、`8080` 不可达；SMB `net view` 为系统错误 `5 Access is denied`，HTTPS 正常校验为 `SEC_E_UNTRUSTED_ROOT`。仅证明网络可达，未取得授权 SMB 文件或可信 CA，不升级外部 PASS。

- V36 (2026-08-05): 当前提交 `e29fb29` 后重跑 5554 原生 HTTPS 受控链路 exit `0`；登录、项目、Photo Picker、上传 `202`、导入 `ready`、素材 UI、导出通过，P-03 `129/145/149ms`、P-08 `725ms`、清理 10/10 全 True。证据仍为 redroid 替代，不关闭实体设备、可信 HTTPS/CA、NAS/SMB、鸿蒙、弱网、真机性能和发布签名门禁。

- V5-V35 (2026-08-04—2026-08-06): 历史合并摘要：软件门禁、SMB/5554 redroid 验收准备、超时/绑定/清理/密码隔离、HTTPS-only 原生壳、项目/媒体/导出身份绑定、素材 UI、Photo Picker 上传、Android cleartext=false 和 UI dump 瞬态恢复均按 RED→GREEN 收口；只形成替代证据，不升级为真实 NAS、可信 HTTPS、实体设备或真机性能 PASS。

> 通用流程见 [`docs/agent-workflow/PHASE-WORKFLOW.md`](agent-workflow/PHASE-WORKFLOW.md)。本文件只记录本项目差异；若与更具体的用户指令冲突，以用户指令为准。

## 1. 身份

| 字段 | 内容 |
|---|---|
| 项目名 | new_docket_cut |
| 产品 | 手机端远程视频编辑器 |
| 技术栈 | Go/Gin + React/Vite/TypeScript + SQLite + FFmpeg + Capacitor |
| 当前阶段 | V90：飞牛 ZeroTier 应用端口只读预检确认 `443/445/5666/5667` 可达但 `8080` 等常见项目端口均未监听，`5666/5667` 为 fnOS 管理页且 `/api/health` 为 `404`；SMB harness、Android bootstrap 安全门禁和 native media contract GREEN。项目服务实际部署/API 端口、可信 CA、SMB 授权、实体设备、NAS 大文件取消、弱网、真机性能和发布签名仍未闭合 |

## 2. 真源文档

| 角色 | 路径 |
|---|---|
| 项目规则与当前状态 | [`AGENTS.md`](../AGENTS.md)、[`CLAUDE.md`](../CLAUDE.md) |
| 最新审计与阻断清单 | [`review-v5.39-development-report.md`](review-v5.39-development-report.md)，以最后增量章节为准 |
| 产品需求与验收 | [`superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`](superpowers/specs/2026-06-01-mobile-video-editor-requirements.md) |
| 原生 App 设计 | [`l-11-native-app-design.md`](l-11-native-app-design.md) |
| 当前切片记录 | [`agent-workflow/dispatches/`](agent-workflow/dispatches/) |
| Agent workflow 宪法 | [`agent-workflow/PHASE-WORKFLOW.md`](agent-workflow/PHASE-WORKFLOW.md) |
| 历史路线图 | [`superpowers/plans/2026-06-25-next-phase-roadmap.md`](superpowers/plans/2026-06-25-next-phase-roadmap.md)（仅历史背景，不覆盖最新报告） |

## 3. 基线命令

命令均在 Windows PowerShell 7 下执行；Go 命令必须带 `-tags test`。

| 用途 | 命令 |
|---|---|
| Go 全量 | `go test -tags test ./... -short -count=1 -timeout 300s` |
| Go 静态检查 | `go vet -tags test ./...` |
| 前端单测 | `cd web; npx.cmd vitest run --pool=threads --maxWorkers=1` |
| 前端类型/构建 | `cd web; npx.cmd tsc -b --pretty false`；`npm.cmd run build` |
| 浏览器契约 | `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` |
| Markdownlint | `npx.cmd markdownlint-cli2 "*.md" "docs/**/*.md" "#.history/**" "#.trae/**" "#.workbuddy/**"` |
| CodeGraph | `D:\Dev\npm-global\codegraph.cmd sync`；`D:\Dev\npm-global\codegraph.cmd status` |
| 5554 redroid | 受控原生 HTTPS：先设置 `V539_JAVA_HOME`（Java 21）和 `V539_ANDROID_SDK`，再运行 `scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554`（每次强制当前源码重建）；仅记录 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不替代可信生产 HTTPS/实体设备 |
| 5554 PWA/浏览器 | `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554 -BaseUrl http://192.168.192.24:8080 -HealthUrl http://127.0.0.1:8080`；Firefox/X Browser 页面可见仅为 `CONTROLLED_PWA_REDROID_SUBSTITUTE`，未提供密码时不执行登录 |
| 5554 现实性能档案 | `scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554 -RealisticPerformance`；1920×1080/60 秒、P-03/P-08 仅为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`；设备 offline 或 ZeroTier peer 不可达时不得将局部日志记为完整 GREEN |
| SMB 正常导入观测 | 设置 `V539_SMB_TEST_PASSWORD` 后运行 `scripts/smb-acceptance-v539.ps1 -SourcePath "\\192.168.192.24\smb\test_video.mp4"`；结果仅为 SMB_NORMAL_IMPORT_OBSERVATION |

## 4. 红线与硬门禁

- 先读需求、当前报告和本覆盖层，再按 `code-review-bugfix` 执行 RED → 最小实现 → GREEN → 旧回归；不得以历史日志代替当前证据。
- 未经用户明确授权不执行 Git stage/commit/push；保留现有脏工作区和用户 WIP。
- redroid、Chromium、mock、fixture 和自动化 UI 只能作为替代证据，不能升级为实体 Android/iOS/鸿蒙、物理触控、真实 NAS/SMB、HTTPS、真实账号/素材或真机性能 PASS。
- `P1-V539-IMPORT/PERF-1` 的真实 Windows/SMB/NAS 单次读取取消、大文件延迟、基线完成前源变更边界必须保持单独标记，不能被本机测试覆盖结果掩盖。
- SMB 正常导入 HTTP 202/`ready` 只能证明当前会话对一个端点和小型素材的正常路径，不关闭上述取消、延迟、源变更与性能边界。
- `P1-V539-EXT-1` 及 A–E 外部门禁在缺少实体设备、受信任 HTTPS、授权 NAS/弱网、合规素材和 P-03/P-04/P-08 原始数据时保持 `BLOCKED`。
- 存储清理必须是用户主动触发；转移、配额、引用计数、路径白名单和异常清理不得回归为静默删除或越界写入。
- 正式 Markdown 文档标题后维护修订历史，单独版本最多保留 10 条；代码注释使用中文，文件保存 UTF-8。
- 每次代码修改后同步 CodeGraph；完成声明前必须提供当前命令退出码和独立审计结论。

## 5. 阶段顺序与切片

| 阶段/切片 | 范围 | 退出门禁 | 主工作流 |
|---|---|---|---|
| V32 | staging 锁等待有界化与当前证据交接 | Go/前端/脚本/CodeGraph/文档全绿；5554 替代回归通过 | `code-review-bugfix` |
| V33 | 原生 HTTPS 地址恢复、导入/导出可关闭源的取消传播和 P2 文档/证据收口 | RED/GREEN、全量回归、CodeGraph、5554 替代回归、独立审计 | `code-review-bugfix` |
| V34 | 外部目录非法项过滤、当前 P2 重分类、异步 relink 测试清理等待与证据同步 | RED/GREEN、配置/relink 回归、全量回归、CodeGraph、独立审计 | `code-review-bugfix` |
| V35 | SMB 端点只读探测、隔离正常导入观测、外部边界分级 | PowerShell 解析、HTTP 202、最终 `ready`、临时环境清理；不关闭完整 NAS/性能/设备门禁 | `full-product` + 专项审核 |
| V36 | 刷新 SMB/5554 redroid 正常路径证据 | 当前端点/素材指纹、SMB HTTP 202/`ready`、APK/WebView/登录/清理；不关闭真实外部门禁 | `full-product` + 专项审核 |
| V37 | SMB 验收 harness 超时/绑定/清理/密码环境硬化 | RED/GREEN、非法超时、正常导入、AST、临时清理；不关闭真实 NAS/性能/设备门禁 | `code-review-bugfix` |
| V39 | 外部现场刷新与原生壳冷启动检查 | harness 准备阶段清理/环境隔离/ID/轮询回归；5554 首屏可见；不关闭 HTTPS、真实 NAS/大文件、实体设备/性能门禁 | `full-product` + 专项审核 |
| V40 | 受控 HTTPS redroid 原生业务链 | 空地址 fail-closed；当前 APK 在 5554 完成首启、登录、建项目、打开编辑器并产生真实代理请求；不关闭可信 HTTPS、实体设备、NAS/性能门禁 | `full-product` + 专项审核 |
| 外环 5 | 实体设备、HTTPS、授权 NAS/弱网、真实素材与真机性能验收 | A–E 逐项原始截图/日志/设备版本/指纹 | `full-product` + 专项审核 |

## 6. 外环 5 总测清单

| Agent | 职责 |
|---|---|
| T1 功能 | PWA/原生壳登录、导入、剪辑、预览、导出、恢复 |
| T2 内容/门禁 | 需求/UI/错误脱敏/路径安全/账号与 HTTPS 证据 |
| T3 性能 | P-03/P-04/P-08 原始测量，真实素材与设备版本 |
| T4 平台专项 | Android/鸿蒙/NAS/SMB/弱网/升级回退 |

性能与包体文档：[`perf/`](perf/)、[`l-11-android/BUILD.md`](l-11-android/BUILD.md)。

## 7. 并行禁区

- `internal/api/api.go`、`internal/store/store.go`、`web/src/api.ts`、`web/src/App.tsx` 和配置/路由注册不能被多个 Agent 同时修改。
- 同一切片的生产代码、测试和报告必须由一个主 Agent 串行收口；只读审计 Agent 不写文件、不做 Git 操作。
- redroid 设备 5554 的清数据、安装和运行时状态属于同一验收会话，禁止并发脚本互相覆盖。

## 8. Git / 发布

- 默认不 push；当前工作区已有大量用户 WIP，未经授权不 stage/commit。
- 未提交代码不得写入“已完成交付”结论；阶段报告必须明确当前工作区/提交状态。
- 只有 P0/P1 关闭、全量门禁通过、独立审核完成且外部 A–E 证据齐备后，才可进入发布决策。
