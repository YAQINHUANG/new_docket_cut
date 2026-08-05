# new_docket_cut 项目覆盖层

**修订历史:**

- V36 (2026-08-05): 当前提交 `e29fb29` 后重跑 5554 原生 HTTPS 受控链路 exit `0`；登录、项目、Photo Picker、上传 `202`、导入 `ready`、素材 UI、导出通过，P-03 `129/145/149ms`、P-08 `725ms`、清理 10/10 全 True。证据仍为 redroid 替代，不关闭实体设备、可信 HTTPS/CA、NAS/SMB、鸿蒙、弱网、真机性能和发布签名门禁。

- V35 (2026-08-05): 按安全加固流程收口 web clean lockfile 的 4 个间接开发依赖漏洞，新增四项最小范围 overrides 并同步 integrity；clean `npm ci`、完整 `npm audit`（各严重级别均为 0）、`npm ls` 覆盖确认、lint、43 文件/897 测试、tsc、build 均 exit `0`。未改生产代码；发布 keystore、实体设备、可信 HTTPS、NAS/弱网、真实账号素材和真机性能仍 BLOCKED。

- V34 (2026-08-05): 当前 5554 debug 原生 HTTPS 回归 exit `0`，P-03 `133/157/166ms`、P-08 `705ms`、清理 10/10 全 True；`assembleRelease` 只生成 unsigned APK，`apksigner` 未通过，发布 keystore 仍未提供。E 盘剩余约 `10.32%`，P-06 低空间提示为预期，禁止自动删除。

- V33 (2026-08-05): 清洁归档检出 `HEAD=93222a3` 已复现双 lockfile 安装、web lint/43 文件 897 测试/build、Android bootstrap 和 Gradle debug 构建；清洁 APK SHA-256=`A3737D02D2785B8C996DE2FA8B3AE00372F61E374AC786285D80EB762072FCB3`。根/web 生产依赖 audit 均为 0，完整 web audit 的 4 个间接开发依赖漏洞单独登记；release 签名和真实外环仍为 BLOCKED。

- V32 (2026-08-05): 当前软件门禁复核全绿：Go 全量短测试、vet/staticcheck、前端 lint/43 文件 897 测试、tsc/build、native media/SMB 契约、PowerShell AST、Markdownlint 346/0 和 CodeGraph `196/3372/8195` 通过；源码内部 P0/P1 清零，完整 ContentHash 已在 HTTP 202 后异步执行。真实 Windows/SMB/NAS 阻塞取消与大文件边界、可信 HTTPS、实体设备/鸿蒙、账号素材、弱网、真机性能和 clean checkout/release 签名仍保持外部 BLOCKED。

- V31 (2026-08-05): 按 RED→GREEN 修复 5554 原生 HTTPS harness 相册插件回收期间的瞬态 UI dump 中断：`Get-UiXmlIfAvailable` 将非零 dump 交给有界媒体页恢复轮询；契约、PowerShell AST 和当前 APK 短档重跑均通过（exit `0`，P-03 `129/212/325ms`，P-08 480p `707ms`，清理全 True）。证据仍为 redroid 替代，真实设备、NAS、可信 HTTPS、弱网和真机性能继续 BLOCKED。

- V30 (2026-08-05): 按 RED→GREEN 收口导出 202 接受语义与存储转移跨平台测试：后台完整 hash 在 202 写入并 Flush 后启动；转移取消/幂等测试使用 nil-safe 测试钩子稳定复现 HTTP 门禁。WSL Go 1.26.5 全仓库 race、vet、staticcheck 通过；CodeGraph `196/3372/8195` 已同步；Windows 原生 TSan `error 87` 仍保持环境限制，真实 NAS/可信 HTTPS/实体设备/账号素材/弱网/真机性能仍 BLOCKED。

- V29 (2026-08-05): 5554 当前源码 1920×1080/60 秒现实规格原生 HTTPS 替代 harness 退出 `0`；P-03 `169/214/237ms`、P-08 1080p `22954ms`、H.264/1920×1080/30fps/60s ffprobe 和 10 项清理通过。证据仍为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不关闭真实 HTTPS/CA、实体设备/物理触控、授权 NAS/大文件取消、弱网和真机性能边界。

- V28 (2026-08-05): 5554 当前源码原生 HTTPS 替代 harness 退出 `0`；当前 APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`，设备侧登录、相册上传、项目导入、素材 UI、追加片段、P-03 `145/177/222ms`、P-08 480p `1379ms`、ffprobe 和 10 项清理通过。证据仍为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，真实 HTTPS/CA、实体设备/物理触控、授权 NAS/大文件取消、真实账号素材、弱网和真机性能未闭合。

- V27 (2026-08-05): 当前提交 `38d5fa7` 已收口静态门禁和前端 lint；debug APK SHA-256=`F7F0CDEB27D554C3ECD19FDC3D509F52ADEC59B610CAF0157CF82846A4F2E245`，在 `192.168.192.159:5554` 安装、`MainActivity` 冷启动和登录/项目首屏 UI dump 通过；CodeGraph `196/3371/8278` 已同步。证据仍为 `REDROID_SUBSTITUTE_GREEN`，真实可信 HTTPS、实体设备/物理触控、授权 NAS/大文件取消、真实账号素材、弱网和真机性能未闭合。

- V5-V26 (2026-08-04—2026-08-05): 历史合并摘要：SMB/5554 redroid 验收准备、超时/绑定/清理/密码隔离、HTTPS-only 原生壳、项目/媒体/导出身份绑定、素材 UI、Photo Picker 上传和 Android cleartext=false 均按 RED→GREEN 收口；只形成替代证据，不升级为真实 NAS、可信 HTTPS、实体设备或真机性能 PASS。

> 通用流程见 [`docs/agent-workflow/PHASE-WORKFLOW.md`](agent-workflow/PHASE-WORKFLOW.md)。本文件只记录本项目差异；若与更具体的用户指令冲突，以用户指令为准。

## 1. 身份

| 字段 | 内容 |
|---|---|
| 项目名 | new_docket_cut |
| 产品 | 手机端远程视频编辑器 |
| 技术栈 | Go/Gin + React/Vite/TypeScript + SQLite + FFmpeg + Capacitor |
| 当前阶段 | V82：web clean lockfile 供应链审计已 GREEN；当前提交后的 5554 原生 HTTPS 短档复跑 GREEN，进入 `REDROID_SUBSTITUTE_GREEN`，外部真实设备、可信 HTTPS、NAS/大文件取消、弱网、真机性能和发布签名门禁仍未闭合 |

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
