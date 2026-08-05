# 项目：手机端远程视频编辑器 new_docket_cut

> 本文件为项目级 Codex 指令与状态文档（之前 bug 列表存于 Codex 注入记忆、非仓库文件，现固化为版本化文档）。

修订历史:

- V215 (2026-08-05): 以当前提交 `e29fb29` 重跑 `scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554`，exit `0`；APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`，登录/项目/Photo Picker/上传 `202`/导入 `ready`/素材 UI/导出均通过，P-03 `129/145/149ms`，P-08 `725ms`，清理 10/10 全 True。5554/5556 为 redroid，实体 Android 节点、可信 HTTPS/CA、NAS/SMB、鸿蒙、真实账号素材、弱网、真机性能和 release keystore 仍未闭合。

- V214 (2026-08-05): 按安全加固流程修复 web clean lockfile 的 4 个间接开发依赖漏洞：`web/package.json` 增加 overrides（brace-expansion `5.0.9`、postcss `8.5.25`、tar `7.5.22`、undici `7.29.0`），锁文件同步更新并带完整 integrity；clean-style `web/npm ci --ignore-scripts`、完整 `npm audit`（0 high/0 moderate/0 critical）、`npm ls` 覆盖确认、lint、43 文件/897 测试、tsc 和 build 均 exit `0`。未改生产依赖或业务代码，外部设备、可信 HTTPS、NAS/弱网、真机性能和 release keystore 阻断不变。

- V213 (2026-08-05): 当前工作区 APK 在 5554 redroid 原生 HTTPS 回归 exit `0`：登录、相册上传、导入 `ready`、素材 UI、追加片段、导出通过，P-03 `133/157/166ms`、P-08 `705ms`，清理 10/10 全 True；APK SHA-256 仍为 `D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`。`assembleRelease` exit `0` 但仅生成 `app-release-unsigned.apk`，`apksigner` exit `1`（缺少 `META-INF/MANIFEST.MF`），发布 keystore 仍是外部阻断。当前 E 盘剩余约 `10.32%`，P-06 “磁盘空间不足”提示符合设计；禁止自动删除，需用户手动清理或转移。

- V212 (2026-08-05): 清洁归档检出基线 `93222a3` 已复现：根目录 `npm ci`、`web/npm ci` 在线安装均 exit `0`；web lint、43 文件/897 测试、Vite build 均 exit `0`；`bootstrap-android-v539.ps1` exit `0`；`android/gradlew.bat assembleDebug --no-daemon --rerun-tasks` exit `0`（217 个 actionable tasks），清洁检出 debug APK 为 `8,344,137` bytes、SHA-256=`A3737D02D2785B8C996DE2FA8B3AE00372F61E374AC786285D80EB762072FCB3`。根/web `npm audit --omit=dev` 均为 0 漏洞；完整 web audit 的 4 个间接开发依赖漏洞（brace-expansion、postcss、tar、undici）不升级为运行时阻断，发布签名与真实外环仍未闭合。双 lockfile 必须分别安装，外部实体设备、可信 HTTPS、NAS/弱网、真机性能和 release 签名边界继续保持 BLOCKED。

- V211 (2026-08-05): 当前状态复核：Go 全量短测试、go vet、staticcheck、前端 lint/43 文件 897 测试、tsc、Vite build、native media/SMB 契约、PowerShell AST 和 Markdownlint 346/0 全部通过；CodeGraph `196/3372/8195` 且 index up to date。源码确认单文件/批量/上传完整 ContentHash 在 HTTP 202 后异步执行，redroid smoke 的设备侧密码文件、BaseUrl/HealthUrl 派生、topActivity 失败聚合、ExternalStorageDirs 过滤、staging 启动扫描和配额预留均已有回归；未新增内部 P0/P1。授权真实 Windows/SMB/NAS 的阻塞取消、大文件延迟、源变更/异常生命周期，以及可信 HTTPS、实体设备/鸿蒙、真实账号素材、弱网、真机性能和 clean checkout/release 签名仍为外部边界，不得用替代证据关闭。

- V210 (2026-08-05): 按 RED→GREEN 修复 5554 原生 HTTPS harness 在相册插件回收期间一次 `uiautomator dump` 非零即中断的问题：新增 `Get-UiXmlIfAvailable` 将瞬态 UI dump 失败交给既有有界恢复轮询；契约与 PowerShell AST 通过，当前 APK 短档重跑 exit `0`（APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`，P-03 `129/212/325ms`，P-08 480p `707ms`，ffprobe H.264/854×480/30fps/2s，清理全 True）。证据仍为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，真实设备、NAS、可信 HTTPS、弱网和真机性能边界不变。

- V209 (2026-08-05): 按 RED→GREEN 收口导出 HTTP 202 与存储转移测试阻断：导出后台任务在 202 响应写入并 Flush 后再释放启动门闩，完整内容 hash 不占用请求线程；转移测试改用跨平台非 `EXDEV` 夹具和 nil-safe `TransferFileHook` 保留取消/幂等 HTTP 断言。WSL Ubuntu Go 1.26.5+cgo/gcc 下 `go test -p 1 -tags test -race ./... -short` 全包 exit `0`，`go vet`、`staticcheck` 均 exit `0`；CodeGraph `196/3372/8195` 且 index up to date；Windows 原生 TSan `error 87` 仍是宿主环境限制，不冒充代码 race PASS。真实 SMB/NAS、可信 HTTPS、实体设备、账号素材、弱网和真机性能边界仍未关闭。

- V208 (2026-08-05): 5554 当前源码 1920×1080/60 秒现实规格原生 HTTPS 替代 harness 退出 `0`：当前 APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`；合成 H.264 素材、设备侧登录/相册/导入/素材 UI/追加片段、P-03 `169/214/237ms`、P-08 1080p 导出 `22954ms`、ffprobe `1920×1080/30fps/60s` 和 10 项清理全通过。证据等级仍为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不关闭真实 NAS/HTTPS/实体设备/物理触控/弱网/真机性能边界。

- V207 (2026-08-05): 5554 当前源码原生 HTTPS 替代 harness 重新跑通并退出 `0`：当前 APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`；设备侧登录、相册上传、项目导入、素材 UI、追加片段、P-03 `145/177/222ms`、P-08 480p 导出 `1379ms`、H.264/854×480/30fps/2s ffprobe 和 10 项清理全通过。证据等级仍为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，真实 HTTPS/CA、实体设备/物理触控、授权 NAS/大文件取消、真实账号素材、弱网和真机性能边界仍未关闭。

- V206 (2026-08-05): 提交 `38d5fa7` 收口静态门禁和前端 lint；当前 debug APK `F7F0CDEB27D554C3ECD19FDC3D509F52ADEC59B610CAF0157CF82846A4F2E245` 已在 `192.168.192.159:5554` 安装并启动，`MainActivity` 与登录/项目首屏 UI dump 可见；CodeGraph `196/3371/8278` 且 index up to date。工作区仅保留未跟踪 npm 缓存和 Markdownlint 原始日志，真实 SMB/NAS、可信 HTTPS、实体设备、账号素材、弱网和真机性能边界仍未关闭。

- V1-V205（历史合并摘要）: 历史审核、代码修复、测试和外部验收边界详见各版本报告与 CHANGELOG；顶部索引仅保留最近 10 条，不删除正文证据。

## 概述

Go (Gin) + React (Vite/TS) 视频编辑器，SQLite 存储，FFmpeg 媒体处理，Docker 部署。
用户通过 NAS（飞牛 OS）运行，当前在 Windows Docker 调试，通过 Tailscale 从手机端浏览器访问。

## 启动方式

```bash
cd e:\Qin\ai\new_docket_cut
# 重建并后台运行（Windows 用 local override 去掉 /dev/dri）
docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build
# 访问 http://localhost:8080 登录 admin/admin
# 手机访问 http://192.168.192.24:8080 或 http://100.126.76.54:8080
```

### L-11 跨域支持配置（v1.5 新增）

PWA 同源场景默认配置即可（`cors_allowed_origins: []` + `cookie_samesite: "lax"`）。L-11 原生壳跨域场景需在 `config.yaml` 配置：

```yaml
server:
  # 空=关闭 CORS（PWA 同源默认）；如 ["https://localhost"] 启用 CORS 严格白名单
  cors_allowed_origins: ["https://localhost"]
auth:
  # lax（默认，PWA 同源）| none（L-11 跨域，要求 HTTPS 后端）| strict
  cookie_samesite: "none"
```

- `cookie_samesite=none` 自动派生 `Secure=true`，要求后端必须 HTTPS（HTTP 链路下 Secure cookie 被丢弃）
- `cookie_samesite=none` 要求 `cors_allowed_origins` 非空（校验阻断）
- OPTIONS 预检请求短路 204 绕过 requireAuth，避免预检触发 401
- WS OriginPatterns 从 `cors_allowed_origins` 派生，空列表回退空切片让 websocket 库做同源校验（作为 SameSite 之外的第二层防御）

## 测试命令

```bash
go test -tags test ./... -short  # Go 全量测试（v5.23 SEC-22-1: 需 -tags test 激活 store_test_helpers.go）
cd web && npx vitest run        # 前端测试（务必在 web/ 目录运行，否则用默认 node 环境会报 document is not defined）
cd web && npx tsc -b            # TypeScript 类型检查
cd web && npm run build         # 生产构建
cd web && npm run test:stress   # v5.24 P2-TC-COV-8: flaky 回归验证（EditorPage.test.tsx 跑 10 次）
```

> 注意：`go test` 会把 shell 工作目录切到仓库根；之后跑前端测试务必先 `cd web`。
> v5.23 SEC-22-1: `go test` 必须加 `-tags test`，否则 `store_test_helpers.go`（DBExecForTest/DBQueryRowForTest）不会编译，api 包测试会报 undefined。
> v5.24 P2-TC-COV-8: 排查 EditorPage.test.tsx flaky 时跑 `npm run test:stress`，10/10 全绿视为通过；若出现失败需定位 flaky 根因。
> v5.24 P2-TC-COV-3: 验证 SEC-22-1 生产二进制不含 test helpers，跑 `bash scripts/verify_no_test_helpers_in_prod.sh`，期望 exit 0；删除 `//go:build test` 行后应 exit 1。

## 已完成功能

项目 CRUD、素材导入（QuickHash 去重、FFprobe 探测）、720p/480p 代理生成、strip 缩略图（tile 10x10）。
时间线编辑：段 split/delete/reorder/merge/duplicate + undo/redo（≥50 步快照栈）。
Canvas 时间线渲染（固定中线播放头、交替色块、自适应刻度尺）、单指拖动滚动 + 双指捏合缩放。
Clip 变换（tx/ty/scale/rotation/fit_mode/flip_h/flip_v）入库 + 预览 CSS transform。
ParamPanel + PreviewPlayer（代理视频预览 + playInline + seek + 手势 + 0.5/1/2/4x 调速）。
导出：从源裁剪 + 应用变换 + 音频拼接 + 重试 + 参数配置 + exports 记录管理。
持久视频分组（group_id + 7 个纯函数 + API + 前后端）：新建/加入/移出/删除/复制/整组移动/解散；已分组时禁用单片段结构操作。
分辨率档位 480p/720p/1080p/2k/4K，**按输出比例计算具体宽高**；粘贴属性剪贴板；素材库显示分辨率/帧数。
P1 第一批：调速持久化(0.5/1/2/4x + 导出 setpts/atempo)、每段音量/静音(滑块+静音按钮+导出 volume/anullsrc)、批量删除(多选模式+残组自动解散)。
P1 第二批：色彩调色(亮度/对比度/饱和度/色温/色调 eq+colorbalance 导出+CSS filter 预览)、音频淡入淡出(afade 导出)、模糊背景填充(fit_mode=blur boxblur 导出+模糊 video 层预览)。
P1 第三批：定格帧(freezeHandler 拆分插入单帧片段+ClipToolbar ❄按钮)、倒放(reverse 字段+导出 reverse/areverse 滤镜+ParamPanel 开关)、标记点(L-16 markers 表+CRUD+undo/redo 支持+Timeline 渲染+长按添加/删除，V40 重新启用前端入口)。
P1 第四批：音频波形显示(FFmpeg PCM 降采样+JSON 缓存+Timeline canvas 半透明镜像渲染+按 clip 裁取)、手机本地上传(multipart 端点+扩展名白名单+2GB 限制+SourceBrowser 上传按钮+进度条)。
P1 第五批：关键帧动画(keyframes 表+CRUD API+Timeline 菱形标记按属性着色+ParamPanel ◇开关按钮+PreviewPlayer 插值预览 4 种缓动+导出 sendcmd 动态 eq 滤镜+Undo/Redo 恢复关键帧+Split/Duplicate 关键帧转移)。
L-06 AI策略计划生成(ai_plans表+internal/llm包 DeepSeek云端+Ollama本地多模态+生成/应用/拒绝API+Timeline计划层overlay+EditorPage按钮+冲突跳过207)。
L-05 AI学习剪辑策略(internal/ai包+ai_suggestions/ai_strategy_weights表+5维度操作模式分析+5类个性化建议suggest_split/suggest_delete/suggest_keep/suggest_rotate/suggest_zoom+在线学习EMA权重+采纳率统计+AISuggestionBubble组件)。
L-07 AI操作日志完整版(user_actions before/after快照+12+11个handler埋点+ActionSummaryPanel canvas时间轴可视化+触摸交互tooltip+颜色图例+ExportPage导出报告区块采纳率进度条+GET /actions/timeline+/actions/report端点)。
真机功能补齐：磁吸虚线辅助线+触觉反馈+跨项目粘贴剪切+跳剪辑点+缩放复位+首尾跳转(O-05 修剪手柄已按用户要求移除)。
性能基线：5项基线脚本(P-03中线帧p95/P-04主线程p95/P-05最大缩放条带/P-06 SSD余量/P-08 1080p导出)+SQLite索引验证+Canvas分层rAF+真机降级方案(bench-touch.ts)。
v1.1 验证闭环：Docker E2E 冒烟测试(smoke-e2e.go 16步全链路实测 PASS)、suggested_by_ai 字段补全(AI 建议采纳率统计完整闭环)、真实素材性能基线(带噪声 noise=20，duration=58s)、Canvas 渲染计数器(开发模式 static/dynamic 渲染次数)、弱网自动化测试(500ms/2000ms 延迟+OfflineBanner 验证)。
v1.1 UI 重排版与素材库增强：EditorPage 初版 4 Tab（剪辑/属性/素材/导出）；**自 v5.7 起为 6 Tab**（+🚚移动 +🤖AI，四类主入口保留）+素材库横向卡片(64×48 缩略图+帧数/时长/大小/格式)+预览播放弹窗(SourcePreviewModal 倍数+进度条)+PreviewPlayer 进度条拖动(与 Timeline seek 联动)+高级折叠(details 收纳调色/音量/淡入淡出/倒放/调速/freeze/AI 建议)+组操作移到时间线下方+移除 "+ 标记" 按钮(V37 已屏蔽)。
L-17 素材库增强(横向卡片+64×48 缩略图+帧数/时长/大小/格式+预览播放弹窗+倍数+进度条)。
L-18 预览播放区进度条拖动(PreviewPlayer 进度条与 Timeline seek 联动)。
L-11 手机原生 App（代码层完成）: Capacitor WebView 壳方案，v1.5 CORS/SameSite/base URL 前置改造 + v1.6 MVP 原生工程(Capacitor 8.x 依赖 + native.ts helper + hapticLight + pickVideoFromGallery + Preferences 双写 + bootstrap 阻塞式启动) + v1.7 状态栏沉浸式 + v2.7 韧性收口。工程层 APK 构建+真机验证待用户手动执行。
v1.2 核心功能补全与 PWA 支持：L-16 标记点重新启用(SnapshotData Markers 字段+restoreProjectTx 事务化恢复+addMarker/deleteMarker PushHistory 支持 undo/redo+EditorPage markers state+Timeline 渲染)、PWA 支持(manifest.json standalone+Service Worker 路由策略表+静态资源 CacheFirst+动态资源 NetworkOnly+ws/wss 放行+iOS meta 标签+4 PNG 图标)、存储管理 UI(DeleteOrphanSource 原子删除+cleanupSourceFiles 清理 5 磁盘路径+StoragePanel 组件 孤儿源列表+清理按钮二次确认+EditorPage 导出 Tab 集成)、O-05 修剪手柄彻底移除(删除后端 trimHandler+路由+Trim 纯函数+前端 trimClip+全部测试)。
v1.5 L-11 前置代码改造：后端 CORS+SameSite 可配置+WS OriginPatterns(config.go CORSAllowedOrigins/CookieSameSite 字段+api.go CORSMiddleware gin 中间件 OPTIONS 预检短路 204+setAuthCookie helper Secure 联动+WS OriginPatterns 派生)、前端 base URL 注入+credentials+URL helper+UI 设置入口(api.ts apiBase/setApiBase/apiUrl/initApiBaseFromStorage+所有 fetch credentials:"include"+WS URL 回退+5 URL helper 经 apiUrl 拼接+SettingsPanel 组件+LoginPage ⚙ 按钮集成+SourcePreviewModal previewFileURL helper)。PWA 行为不变，L-11 跨域通过 config.yaml 配置开关启用。
v1.6 L-11 手机原生 App MVP 代码层：Capacitor 8.x(@capacitor/core/cli/haptics/camera/preferences)+native.ts(isNativePlatform/hapticLight/pickVideoFromGallery/getNativePref/setNativePref/removeNativePref 浏览器静默降级)+Timeline hapticLight 磁吸触觉+snap 节流+SourceBrowser 相册按钮原生 chooseFromGallery/浏览器 input 回退+SettingsPanel apiBase 双写 localStorage+Preferences+main.tsx bootstrap 阻塞式从 Preferences 恢复 apiBase 再 render。
v1.7 L-11 状态栏沉浸式：@capacitor/status-bar 8.x+native.ts setStatusBarStyle 动态 import+capacitor.config.json StatusBar overlaysWebView:true+style:DARK+main.tsx fire-and-forget 不阻塞首屏。
v2.7 韧性收口：RecoverStaleStatus 重启孤儿恢复+deleteProject 磁盘对称清理+marker position_sec 校验统一+fetchWithTimeout 30s/LLM 90s 弱网超时+Dockerfile ffmpeg dpkg -i+go vet 零警告+smoke-e2e 22 步扩展。
v5.7 UI 改版+素材库增强+用户反馈 6 项修复：用户反馈(变换模式拆为🔍缩放/🔄旋转三态 off/scale/rotate 闭环+撤销按钮修复 canRedo 默认 false 服务端同步+ClipToolbar 添加粘贴按钮++标记 title+×删除+❄定格 title 解释+ClipToolbar 移除重复撤销/重做)；后端增强(/media-roots API 可配置媒体根目录+/export-check 预检 API 源文件缺失+720p 降级提示+proxy 回退导出尺寸修复 usingProxy 标志使用探测尺寸防拉伸+listClips 返回 can_undo/can_redo+processImport 保留视频文件供导出)；前端增强(SourceBrowser mediaRoots 导航+多文件上传+文件夹上传+ExportPage 预检弹窗+防重复点击守卫 exportingRef+弹窗期间按钮 disabled+SourceBrowser mediaRoots 失败降级 onError+/app/media 兜底+ClipToolbar 缩放/旋转按钮分离+激活态+PreviewPlayer 手势模式分离 scale/rotate 互不干扰+Timeline 标记管理+添加/删除)。
v5.8 P2 健壮性打磨：SourceBrowser 健壮性增强(handleUploadMultiple try/finally 确保 setUploading(false) 总执行+多文件上传过滤 !file.type 空类型+根目录←上级按钮 isRoot 时 disabled+showRoots 下拉菜单点击外部自动关闭)+EditorPage 离线守卫一致性(handleCopy 添加离线只读守卫与 handleCut/handlePaste 一致)+Timeline 标记查找性能优化(render 中 IIFE 遍历 markers 改为 useMemo 缓存依赖 [markers,centerSec])+ExportPage 健壮性收尾(confirmFallbackExport 添加 exportingRef 防双击守卫+重试/降参重试按钮在弹窗期间 disabled)。
v5.10 磁盘配额管理+LRU 清理：后端存储配额(internal/cleanup 新包 LRU 清理 7 类优先级 export>frames>file_frames>waveform>strip>proxy>uploads 永不清理+紧急模式+panic recover+isPathWithinDir 路径穿越防护+internal/diskstat GetDataDirUsage 分类统计+internal/config Server 段新增 StorageQuotaGB/MinFreeGB/CleanupThresholdGB 字段+阈值链校验 min_free<cleanup_threshold<storage_quota+GET /api/storage/details 返回分类详情+POST /api/storage/cleanup 手动触发 target_gb 可选+shouldDeleteCleanupFile 回调按 source ID 查 DB 保护活跃源+启动/导入/导出三路自动触发+cleanupMu 互斥锁串行化)+MediaRoots 路径校验(绝对路径/data_dir 之外/可读/非嵌套+仅警告不阻断)+前端 StoragePanel 增强(配额进度条+分类占用列表+紧急告警 banner+一键清理二次确认 3s 复位+cleanupRunning 状态防双击+offline 禁用+orphans 一键删除)+api.ts 新增 StorageDetails/CleanupResult 类型+getStorageDetails/cleanupStorage 函数。向后兼容：storage_quota_gb=0 默认时 cleanup 完全禁用。
v5.10.1 对抗性审核修复-回归 P-06：v5.10 实现了 LRU 自动清理并在启动/导入/导出后自动触发，违反需求文档 P-06「SSD 余量<20% 触发告警，提示用户手动清理或转移 proxy/缓存到 HDD，系统不自动删除任何文件；支持配额、引用计数、手动清理」。本轮回归 P-06 移除所有自动触发路径仅保留手动 POST /api/storage/cleanup 端点+5 项 P1 修复(P1-BE-1 删除 cleanup.Config.StorageQuotaBytes 死代码字段+P1-BE-2 diskstat/usage.go DiskStats 失败不再静默吞掉错误+cleanup.go Run() 检测 TotalDisk==0 时跳过紧急模式避免假紧急清理误删+P1-BE-3 cleanup.go Run() 使用 filepath.EvalSymlinks 解析 dataDir 符号链接+P1-BE-4 cleanup.go isPathWithinDir 与 api.go 版本对齐使用 EvalSymlinks 解析真实路径+P1-FE-1 api.ts cleanupStorage 超时从默认 30s 提升至 120s 与后端 HTTP 超时 2min 对齐)。文档同步：CHANGELOG.md 补 v5.10/v5.10.1 章节+AGENTS.md V93 修订记录+config.example.yaml 补三个新字段。
v5.11 P-06 完整实现-磁盘空间告警 banner+清理预估 UX：实现 P-06 后半句「SSD 余量<阈值触发告警+提示手动清理」+清理预估 UX 完成 P-06 完整闭环。后端(config.go Server 段新增 disk_alert_threshold_gb 字段默认 0=禁用告警 banner 向后兼容+校验 disk_alert_threshold_gb>storage_quota_gb 时 warning 不阻断+diskstat/usage.go 新增 IsDiskFreeLow 函数与 DataDirUsage.DiskFreePercent 字段+api.go Deps 新增 DiskAlertThresholdBytes 字段 storageHandler/storageDetailsHandler 响应新增 disk_alert_threshold_bytes/disk_free_low/disk_free_percent 三个字段+main.go 注入 DiskAlertThresholdBytes)；前端(DiskAlertBanner.tsx 黄色 banner+立即清理/关闭按钮+mountedRef 守卫+role=alert aria-live=polite+sessionStorage dismiss 本次会话不再显示重启后重新提示+React.memo 包裹+EditorPage 集成 DiskAlertBanner 复用现有 30s 健康检查轮询从 /api/storage 提取 disk_free_low 避免新增 60s 轮询逻辑+离线时自然暂停+阈值=0 时不渲染+StoragePanel.tsx 一键清理改为两步流程第一步拉取 /api/storage/details 计算预估释放大小显示弹窗第二步用户确认后调用 cleanupStorage+emergency 模式 export 全部计入 normal 模式标注「仅清理 30 天前」+cleanupRunningRef 防双击守卫与 exportingRef 模式一致+role=dialog aria-modal=true aria-labelledby+Esc 键关闭参考 v5.9 ExportPage 降级弹窗模式)。文档同步：CHANGELOG.md 补 v5.11 章节+AGENTS.md V94 修订记录+CLAUDE.md 同步至 v5.11+config.example.yaml 补 disk_alert_threshold_gb 字段默认 0=禁用。
v5.11.1 对抗性审核修复-5 项 P1 安全与正确性修复：v5.11 完成后进行第二轮 4 维度(后端安全/前端正确性/文档一致性/需求 UI 一致性)对抗性审核发现 5 项 P1 问题本轮统一修复。P1-1 后端 int64 溢出校验(api.go storageCleanupHandler: target_gb*1024^3 在 target_gb=9999999999 时溢出为负数导致 cleanupThreshold 变为负值触发全量删除用户所有 export/proxy/frames 等文件+修复添加上界校验 target_gb>1<<20 约 10^6 GB=1EB 返回 400 Bad Request)；P1-2 GB→Bytes 转换溢出校验(config.go: main.go 中 4 处 int64(gb)*1024^3 转换无上界校验+修复 config.Load() 中对 4 个 GB 字段 storage_quota_gb/min_free_gb/cleanup_threshold_gb/disk_alert_threshold_gb 统一添加 [0, 1<<20] 上界校验超过返回错误)；P1-3 cleanup_threshold_gb=0 语义反转(config.go: 原逻辑仅在 storage_quota_gb>0 时校验 min_free_gb<cleanup_threshold_gb 关系+修复独立校验 cleanup_threshold_gb>0 && min_free_gb>0 && min_free_gb>=cleanup_threshold_gb 关系与 storage_quota_gb 配置解耦)；P1-4 前端超时边界竞态(api.ts cleanupStorage: 后端 HTTP 超时 120s 前端也设 120s 存在边界竞态+修复前端超时从 120s 提升至 130s 10s 缓冲)；P1-5 规格文档回归说明缺失(docs/superpowers/plans/2026-07-19-v5.10-storage-quota.md: v5.10 规格文档 2.5 自动触发段未补充 v5.10.1 回归说明+修复补充 v5.10.1 回归 P-06 修订说明标注原设计已废弃删除线+现行机制仅手动触发+v5.11 告警 banner)。测试统计(后端新增 8 个+前端新增 2 个=总计 10 个新测试)。文档同步：CHANGELOG.md 补 v5.11.1 章节+AGENTS.md V95 修订记录+已知限制+v5.11.1 已完成功能条目。
v5.12 P-06 引用计数与配额写拒绝完整实现+P2-2 GetDataDirUsage 符号链接修复：v5.11.1 对抗性审核发现 P-06 完成度存在 4 项 P1 级差距本轮统一修复完成 P-06「支持配额、引用计数、手动清理」三项硬约束完整闭环。P1-1 P2-2 GetDataDirUsage 符号链接修复(internal/diskstat/usage.go: v5.10.1 修复了 cleanup.Run 中的符号链接但未同步修复 GetDataDirUsage 导致 dataDir 为符号链接时 stats 端点返回 0 占用+修复入口处 filepath.EvalSymlinks 解析真实路径+解析失败 warning 日志回退原路径与 cleanup.Run 一致)；P1-2 P-06 引用计数实现(internal/store/store.go+internal/api/api.go: shouldDeleteCleanupFile 仅查 sources 表判断存在非真正引用计数+修复 store 层新增 GetSourceRefCount(sourceID int64) (int, error) 方法用 SELECT COUNT(*) FROM clips WHERE source_id=? 复用 idx_clips_source 索引+shouldDeleteCleanupFile 升级 source 在 DB 但 ref_count=0 视为孤儿可删/source 在 DB 且 ref_count>0 保留活跃源+保持函数签名 func(category, absPath string) bool 向后兼容)；P1-3 P-06 配额写拒绝实现(internal/api/api.go: storage_quota_gb 仅展示用未在写操作前校验+修复新增 checkQuotaExceeded() (bool, error) 辅助函数+在 importSource/export/uploadSourceHandler 三个写操作入口集成校验+超配额返回 507 Insufficient Storage+JSON 中文错误提示+storage_quota_gb=0 跳过校验向后兼容+查询失败保守放行与 IsDiskFreeLow 一致+不阻断读取/列表/登录)；P1-4 P-06 转移功能实现(internal/api/api.go+web/src/StoragePanel.tsx+web/src/api.ts: DiskAlertBanner 文案提示转移但无实际端点+修复后端新增 POST /api/storage/transfer 端点校验 category+target_dir 绝对路径+不在 dataDir 之内+filepath.Walk+os.Rename 跨磁盘回退 copyFile+os.Remove+单文件失败不中断记录 failed_files+DB 路径更新 proxy_path/strip_dir/waveform_path 避免 cleanup 误删+store 层新增 ListAllSources/UpdateSourceStripDir/UpdateSourceWaveformPath 方法+前端 StoragePanel 新增转移到 HDD 按钮+弹窗目标目录输入框+分类多选 checkbox+确认/取消+transferRunningRef 防双击守卫+Esc 关闭+转移完成 toast 已转移 N 个文件释放 M GB 空间+api.ts 新增 transferStorage 函数与 StorageTransferCategory/StorageTransferResult 类型)。测试统计(后端新增 15 个: P2-2 修复 2+引用计数 4+配额写拒绝 4+转移功能 5+前端新增 5 个=总计 20 个新测试)。约束遵循(不修改 P-06 已回归部分+不破坏 v5.10/v5.10.1/v5.11/v5.11.1 任何已修复项+引用计数实现不改变 shouldDeleteCleanupFile 签名+配额写拒绝不阻断读取/列表/登录+转移功能必须更新 DB 路径+转移是用户主动触发符合 P-06 手动清理语义+转移非删除文件保留在 target_dir+向后兼容 storage_quota_gb=0 默认禁用所有新功能)。
v5.12.1 对抗性审核修复-5 P0+9 P1 修复：v5.12 实现的 P-06 转移功能经对抗性审核发现 5 项 P0 级正确性 bug+9 项 P1 级安全/UX 问题本轮统一修复完成 P-06 转移功能健壮闭环。P0-1 serveFile 硬编码 DataDir 导致转移后文件无法读取(修复从 DB 读取 src.ProxyPath/Proxy480/StripDir/WaveformPath 覆盖默认值+pathInAllowedDirs 校验)；P0-2 stripHandler pathInDataDir 拒绝转移后路径(升级为 pathInAllowedDirs 同时校验 DataDir 与 ExternalStorageDirs)；P0-3 strip DB 更新使用 == 比较永远 false(改用 strings.HasPrefix 前缀匹配+filepath.Dir 计算新 StripDir)；P0-4 waveformHandler 静默失败导致转移后波形丢失(升级为 pathInAllowedDirs)；P0-5 DB 更新非事务化导致部分更新(新增 TransferPathUpdate struct+TransferSourcePathsTx 事务化批量更新+Store.WithLock 包裹+BEGIN/COMMIT/ROLLBACK)；P1-be-1 target_dir 任意目录可能写入系统目录(新增 ExternalStorageDirs 配置+EvalSymlinks 解析+白名单校验)；P1-be-2 TOCTOU 窗口导致并发转移/清理冲突(新增 transferMu+quotaCheckMu 串行化)；P1-be-3 copyFile 未检查 Sync+Close 导致跨磁盘丢数据(添加 Sync+Close 错误检查+写入字节数校验)；P1-5 UpdateSourceProxy 覆盖 duration_sec/status(新增 UpdateSourceProxyPath/UpdateSourceProxy480Path 单列更新方法)；需求/UI P1-1 proxy480 DB 未更新(updateSourcePathsAfterTransfer 新增 proxy480 字段+*480.mp4 后缀匹配)；P1-fe-1 跨弹窗守卫缺失(handleCleanupClick 检查 transferRunningRef+handleTransferClick 检查 cleanupRunningRef+handleConfirmTransfer 双重校验)；P1-fe-2 部分失败 toast 互斥显示丢失失败信息(用 parts[] 数组累积+合并显示)；P1-doc-1 allowedCategory 5 类与规格文档 4 类不一致(移除 file_frames 对齐规格 §2.4)；P1-doc-2 响应体缺少 updated_sources/db_update_error 字段(响应体新增两字段对齐规格 §2.4)。新增配置项 external_storage_dirs(外部存储目录白名单+空列表禁用向后兼容)。测试统计后端测试更新 5 个+前端新增 3 个=8 个测试。
v5.12.2 对抗性审核修复-5 P0+11 P1 修复：v5.12.1 完成后进行第三轮 4 维度(后端安全/前端正确性/文档一致性/需求 UI 一致性)对抗性审核发现 v5.12/v5.12.1 转移功能仍存在 5 项 P0 级正确性 bug+11 项 P1 级安全/UX 问题本轮统一修复完成 P-06 转移功能最终闭环。P0-1 frameHandler 遗漏 pathInAllowedDirs 升级(v5.12.1 修复了 stripHandler/waveformHandler/serveFile 但遗漏 frameHandler 仍用 pathInDataDir 导致 proxy 转移到 ExternalStorageDirs 后 frame 接口 403+修复改用 pathInAllowedDirs 与其他三处对齐)；P0-2 exportHandler probe 遗漏 pathInAllowedDirs 升级(同 P0-1 frameHandler 场景 export 入口 probe 失败+修复 pathInAllowedDirs)；P0-3 importBatchHandler 缺 checkQuotaExceeded(规格 §2.3 要求 4 处写操作集成 checkQuotaExceeded 但 v5.12 仅实现 3 处+修复批量导入前调用 checkQuotaExceeded 超配额返回 507)；P0-4 TransferSourcePathsTx 失败返回错误计数(事务 ROLLBACK 后仍返回 updated 计数导致 DB 与文件系统状态不一致+修复 3 处失败路径返回 0)；P0-5 前端跨弹窗守卫不对称(handleConfirmCleanup 缺 transferRunningRef 校验导致 cleanup 与 transfer 可并发执行+修复对称守卫)；P1-1 exportCheckHandler 遗漏 pathInAllowedDirs 升级(同 P0-1 frameHandler)；P1-2 cleanupSourceFiles 不支持 ExternalStorageDirs(新增 externalDirs 参数+isPathInAnyDir 同时校验 dataDir 与 ExternalStorageDirs)；P1-3 os.Remove 失败静默(转移中 os.Remove 失败未计入 failed_files 仍计入成功+修复加入 failed_files 且不计入成功)；P1-4 failed_files 无上限(maxFailedFiles=1000+FailedFilesTruncated 字段)；P1-5 成功 toast 走 onError(新增 onSuccess 绿色通道+EditorPage 集成 handleStorageSuccess)；P1-6 弹窗焦点管理缺失(aria-modal 契约 autoFocus+焦点恢复+焦点陷阱+transferDialogRef/cleanupDialogRef+requestAnimationFrame 聚焦+cleanup 恢复焦点+tabIndex={-1})；P1-7 target_dir 校验不足(绝对路径+路径穿越校验)；P1-8 确认按钮不检查 online(!online disabled)；P1-9 failed_files 无 fallback(Array.isArray fallback)；P1-10 项目切换状态泄漏(useEffect 复位 running 状态与 ref)；P1-11 双击竞态(cleanupFetchingRef 守卫)。文档同步(CHANGELOG.md 补 v5.12.2 章节+AGENTS.md V98 修订记录+已完成功能段补 v5.12.1/v5.12.2+已知限制段补 v5.12.2+CLAUDE.md V98 同步+规格文档 §2.4 响应体补 db_update_error 字段+§8 v5.12.1/v5.12.2 修订说明)。测试统计(后端新增 2 个 TestImportBatchQuotaExceededReturns507+TestTransferSourcePathsTxFailureReturnsZero+前端新增 3 个 onSuccess 通道+守卫对称+target_dir 校验=总计 5 个新测试)。约束遵循(不修改 P-06+不破坏 v5.10~v5.12.1 任何已修复项+向后兼容 storage_quota_gb=0+external_storage_dirs=空列表+规格 §2.3 4 处写操作集成 checkQuotaExceeded+规格 §2.4 转移 DB 更新事务化+category 4 类不含 file_frames+响应体含 updated_sources/db_update_error 字段+转移是用户主动触发+转移非删除文件保留在 target_dir+aria-modal 契约 autoFocus+焦点恢复+tabIndex)。
v5.13 P2 收尾+可观测性增强(5 P2+2 P3)：v5.12.2 三轮对抗性审核闭环后识别出 5 项 P2 级技术债与 2 项 P3 级非功能性增强本轮统一收尾避免技术债累积进入 P-07 阶段。P2-1 failed_files_truncated 前端消费(api.ts StorageTransferResult 类型新增 failed_files_truncated?:number 字段+StoragePanel handleConfirmTransfer 在 failedCats 中追加（已截断 N 条）提示+v5.13-1 测试 mock 返回 failed_files_truncated=5 验证 toast 包含「已截断」)；P2-2 pathInAllowedDirs 提取到 helpers.go(新增纯函数 pathInAllowedDirs+pathInExternalDirsOnly 仅校验白名单不含 DataDir 用于转移目标校验+helpers_test.go 新增 TestPathInAllowedDirs 11 子用例+TestPathInExternalDirsOnly 5 子用例覆盖 dataDir 内/外/ExternalStorageDirs 内/外/空 ExternalStorageDirs/符号链接场景)；P2-3 copyFile 跨设备错误识别优化(新增 shouldFallbackToCopy(err) bool 纯函数检查 errors.Is(err, syscall.EXDEV) 仅跨设备时 fallback 其他错误直接 appendFailed 避免无效 IO 与日志噪声+storage_v513_transfer_test.go 新增 TestShouldFallbackToCopy 4 子用例+TestStorageTransferHandlerNonExdevSkipsFallback)；P2-4 转移完成后 refresh 时机优化(handleConfirmTransfer 移除循环内 refresh() 统一在 try 块末尾调用一次 await refresh() 避免多次刷新 UI 闪烁与 IO 浪费+v5.12-5 测试调整期望 mockGetStorageDetails 应只被调用 1 次最终刷新而非 N 次)；P2-5 转移任务取消机制(后端 server struct 新增 transferCancelMu sync.Mutex+transferCancelCh chan struct{} 字段+storageTransferHandler 进入时创建 cancelCh 存入 server defer 清理+filepath.Walk 回调添加 select{case <-cancelCh: return filepath.SkipAll;default:} 检查+新增 POST /api/storage/transfer/cancel 端点 storageTransferCancelHandler 调用 close(transferCancelCh)+前端新增 cancelTransferStorage() API 函数 10s 短超时+StoragePanel 新增 transferCancelRef 防双击守卫+transferCanceling 状态+转移中显示「取消转移」按钮红色边框 aria-label 完整描述+并发安全 transferCancelMu 仅保护 channel 字段读写不保护 Walk 循环 Walk 用本地 ch 引用避免锁竞争+多次 cancel 幂等已关闭时仍返回 200 不重复 close 避免 panic+cancel 与 transfer 入口互不阻塞 cancel 不获取 transferMu+测试后端新增 TestStorageTransferCancelNoTransferInProgress+TestStorageTransferCancelDuringTransfer+TestStorageTransferCancelIdempotent 前端新增 v5.13-5+v5.13-5b)；P3-1 转移与清理结构化日志(storageTransferHandler 输出 storage_transfer category=%s target=%s transferred=%d failed=%d failed_truncated=%d updated=%d db_error=%t elapsed_ms=%d 结构化 key=value 日志+storageCleanupHandler 输出 cleanup deleted=%d freed_bytes=%d emergency_mode=%t skipped=%t reason=%s elapsed_ms=%d 结构化日志+新增 internal/observability/metrics.go 占位文件定义 TransferCounter/CleanupCounter 接口与 DefaultTransferCounter/DefaultCleanupCounter no-op 实现不引入 Prometheus 依赖为未来接入预留扩展点+测试 storage_v513_logging_test.go 新增 TestStorageTransferStructuredLog+TestCleanupStructuredLog 使用 log.SetOutput+bytes.Buffer 捕获日志输出验证 key=value 格式)；P3-2 StoragePanel 转移历史本地缓存(新增 TransferHistoryEntry 类型 timestamp/category/targetDir/transferred/failed/dbError+STORAGE_HISTORY_MAX=10 常量+transferHistory useState 维护历史数组+loadTransferHistory/saveTransferHistory 回调 try-catch 包裹 localStorage 操作隐私模式或 QuotaExceededError 时降级为内存数组+useEffect 在 projectId 变化时加载对应历史 key: storage_transfer_history*projectId 切项目时折叠历史面板+转移成功后至少一个分类成功追加到队首超 10 条 LRU 淘汰最旧+UI 显示「最近转移」折叠面板默认折叠 aria-expanded 受控展开后显示完整记录时间/分类/转移数/失败数/DB 错误标记/目标路径+项目切换时 reset effect 同时清理 transferCancelRef/transferCanceling 状态避免 A 项目取消中切到 B 仍显示取消中+测试 StoragePanel.test.tsx 新增 v5.13-7/v5.13-7b/v5.13-7c/v5.13-7d 共 4 个测试连续转移 2 次显示历史/切项目历史切换/localStorage 失败降级/失败转移不追加历史)。测试统计(后端新增 8 个测试+前端新增 7 个测试)。约束遵循(向后兼容所有新字段 optional+不修改 P-06+不破坏 v5.10~v5.12.2 任何已修复项+异步守卫 transferCancelRef 防止取消后继续 setState+P3-1 不引入 Prometheus 依赖+P3-2 localStorage 必须有 try-catch)。
v5.18.1 v5.18 对抗性短审 + v5.19 任务规划：代码/文档/UI 三维度对抗性审核 0 P0/P1/P2；需求 O-08 无 drift；Go 13 包 + 前端 774 测试 + tsc + build + Docker smoke 全 PASS；产出 `docs/review-v5.18-report.md` + `docs/agent-prompt-v5.19.md`（持续审查第 25 轮：4 维度对抗性深度复审，重心 AI 模块 + 时间线编辑核心 + 关键帧动画 + markers）。
v5.18 O-08 跨项目粘贴 flake 加固：剪切前等 sources 含 `quick_hash`；`handlePasteCrossProject` 空 hash 按 sourceId 回退解析；规格 `2026-07-20-v5.18-o08-paste-flake.md` + `docs/agent-prompt-v5.18.md`。
v5.17.1 进度梳理 + 对抗性短审：导出路径 0 P0/P1；旧审查「下一阶段=resume POC」superseded；ExportedList「回退编辑」；详见 `docs/review-v5.17.1-progress.md`。
v5.17 P-07 断点续编预研：**用户已确认跳过 resume**（No-Go 生产；本轮及当前阶段跳过代码 POC）；§8 可选设计保留、未获单独批准前不实现。详见 `docs/superpowers/plans/2026-07-20-v5.17-export-resume-poc.md` + `docs/review-v5.17-*`。
v5.16.1 验收复审：取消日志不再硬编码「by user」；需求文档 V12（6 Tab + P-07 编号分叉）；`review-v5.15-adversarial` A14–A16 标已闭合；详见 `docs/review-v5.16.1-report.md`。
v5.16 P-07 导出体验增强：WS 导出进度（`pubExportProgress` + ExportPage `connectProgress` + 轮询 1.5→3→5→10s 退避）+ 失败「查看详情」展开 `last_error` + `ExportedList` 历史字段（status/error_code/finished_at/progress）+ stalled 可交互弹窗（取消须二次确认；禁止 10 分钟硬失败）；P1 关机取消→interrupted + cancel 日志 `reason=user|auto`；按批准规格不做后端动态超时与历史「仅失败」筛选。Docker API+WS E2E PASS；详见 docs/review-v5.16-*。
v5.15.1 对抗性审核修复：修复 v5.15 取消终态误写 failed、取消后仍 RunWithRetry、retry_count 未持久化、progress 循环 break 无效；真机 API E2E cancel→cancelled PASS；详见 docs/review-v5.15-report.md。
v5.15 P-07 导出任务取消与失败恢复 MVP：按 v5.14 规格文档 §11.1 MVP 范围实现 P0 必须完成 9 项+P1 尽量完成 4 项。后端 DB schema 迁移(exports 表新增 error_code TEXT/last_error TEXT/finished_at DATETIME/retry_count INTEGER DEFAULT 0/progress REAL DEFAULT 0 五字段+ALTER TABLE ADD COLUMN execIgnoreErr 包裹+Export struct 扩展+UpdateExportResult/UpdateExportProgress/UpdateExportRetryCount/GetLastExport 方法)；后端取消基础设施(server struct 新增 exportCmds map[int64]*exec.Cmd+exportCancelChs map[int64]chan struct{}+exportMu sync.Mutex per-export cancel map+defer 清理)；后端 cancel 端点(POST /api/exports/:eid/cancel+幂等 select{case <-ch: default: close(ch)}+terminateFFmpegCmd 跨平台 SIGTERM→3s→SIGKILL Windows Kill+404/409 状态码+删除半成品文件)；导出 goroutine 改造(classifyExportErr 错误分类 cancelled/timeout/oom/codec/io/probe/panic/interrupted/unknown+finalizeExportState 统一终态更新内存+DB 带 ExportID guard 防 stale goroutine 覆盖+progress 节流持久化每 5%或 10s+新导出自动取消旧导出替代 409 Conflict 返回 202 Accepted+panic recovery)；RecoverStaleStatus 升级(running→failed+error_code=interrupted+finished_at)；exportStatus 从 DB 恢复(内存无状态时从 DB 查询最新终态+响应新增 export_id/retry_count/error_code/error_message/progress 字段)；前端 API 层(cancelExport 函数 10s 短超时+ExportStatus 类型扩展+修复 j ExportStatus() 类型推断错误)；前端取消按钮+确认弹窗(红色边框按钮+role=dialog aria-modal+「确定要取消导出吗？当前进度将丢失。」文案+exportCancelRef 防双击守卫+cancelled 状态独立展示+「重新导出」按钮+cancelExport 失败恢复按钮状态)；P1 失败展示升级(EXPORT_ERROR_CODE_MSG 中文友好文案映射)+P1 重试状态展示(「第 N 次重试中…」)+P1 移除 10 分钟硬超时失败(改为 stalled 告警允许继续等待或取消)+P1 前端单元测试(12 个测试覆盖取消按钮/确认弹窗/cancelled 展示/error_code 友好文案/防双击守卫/retry_count 展示)。测试统计(后端新增 10 个测试+前端新增 12 个测试=总计 22 个新测试)。向后兼容(ALTER TABLE ADD COLUMN DEFAULT NULL/0+API 新字段 omitempty+不破坏 v5.10~v5.14 任何已修复项)。全量验证 Go 15 包 ok+前端 760 测试全绿+npx tsc --noEmit 零错误+npm run build 成功+真机 API 验证通过。

## 组件位置

- Go 后端：`internal/api/api.go`（路由+handlers）、`internal/api/helpers.go`（归属校验等辅助）、`internal/store/store.go`（DB CRUD）、`internal/timeline/ops.go`（段编辑纯函数）、`internal/timeline/group.go`（分组纯函数）、`internal/timeline/frame.go`（帧↔秒换算）、`internal/timeline/transform.go`（变换纯函数）、`internal/media/export.go`（导出 filter_complex）、`internal/media/probe.go`（FFprobe）、`internal/media/waveform.go`（音频波形提取）、`internal/media/ffmpeg.go`（FFmpeg命令）、`internal/media/hash.go`（QuickHash）、`internal/media/retry.go`（重试逻辑）、`internal/llm/llm.go`（LLM 客户端：DeepSeek 云端 + Ollama 本地多模态）、`internal/ai/ai.go`（AI 学习剪辑策略：操作模式分析+个性化建议+策略权重缓存）、`internal/session/lock.go`（会话锁 TTL+Refresh）、`internal/auth/auth.go`（token认证+密码哈希）、`internal/jobs/queue.go`（导入队列+worker recover）、`internal/config/config.go`（配置+LLM配置+v5.10 存储配额字段 StorageQuotaGB/MinFreeGB/CleanupThresholdGB+MediaRoots 校验）、`internal/wshub/hub.go`（WebSocket推送）、`internal/diskstat/`（磁盘余量告警+v5.10 GetDataDirUsage 分类统计）、`internal/cleanup/cleanup.go`（v5.10 LRU 清理：Run/collectCandidates/ExtractSourceID+7类优先级+紧急模式+panic recover）、`internal/relink/match.go`（源重链匹配）
- 前端：`web/src/App.tsx`（应用根组件，路由分发）、`web/src/main.tsx`（React 渲染入口，v1.6/v1.7 L-11 bootstrap 逻辑）、`web/src/EditorPage.tsx`（主编排）、`web/src/PreviewPlayer.tsx`（预览+手势+调速）、`web/src/Timeline.tsx`（canvas 时间线+计划层overlay+Canvas分层+高DPI适配+ResizeObserver响应式W+标记点渲染+EditorPage 传入 markers/onAddMarker/onDeleteMarker）、`web/src/ExportPage.tsx`（导出参数+报告区块）、`web/src/ExportedList.tsx`（导出记录列表）、`web/src/ActionSummaryPanel.tsx`（操作摘要面板+canvas时间轴可视化+触摸交互）、`web/src/AISuggestionBubble.tsx`（AI建议气泡）、`web/src/ProjectsPage.tsx`（项目列表页）、`web/src/LoginPage.tsx`（登录页+v1.5 ⚙ 按钮切换 SettingsPanel）、`web/src/OfflineBanner.tsx`（离线提示横幅）、`web/src/DiskAlertBanner.tsx`（v5.11 磁盘空间告警 banner：P-06 完整实现，黄色 banner+立即清理/关闭按钮+sessionStorage dismiss+mountedRef 守卫+role=alert）、`web/src/StatusToasts.tsx`（状态提示）、`web/src/SettingsPanel.tsx`（v1.5 后端地址配置面板+清除按钮+localStorage 持久化+LoginPage 集成）、`web/src/exportDims.ts`（分辨率档位→宽高，与后端一致）、`web/src/GroupToolbar.tsx`、`web/src/ParamPanel.tsx`、`web/src/SourceLibrary.tsx`、`web/src/SourceBrowser.tsx`（素材浏览+上传）、`web/src/SourcePreviewModal.tsx`（素材预览播放弹窗+倍数+进度条+v1.5 previewFileURL helper）、`web/src/StoragePanel.tsx`（存储管理面板+孤儿源清理+磁盘余量+v5.11 清理预估弹窗+v5.12 转移到 HDD 弹窗+分类多选+transferRunningRef 防双击守卫）、`web/src/timelineMath.ts`、`web/src/keyframeMath.ts`（关键帧插值算法）、`web/src/api.ts`（v1.5 apiBase/setApiBase/apiUrl/initApiBaseFromStorage+credentials:"include"+WS URL 回退+5 URL helper fileFrameURL/sourceFrameURL/proxyMediaURL/exportFileURL/previewFileURL）、`web/src/ClipToolbar.tsx`（片段工具栏+定格按钮）、`web/src/transform.ts`（预览几何和色彩滤镜 CSS 生成）、`web/src/mediaFmt.ts`（媒体格式化工具）、`web/src/native.ts`（v1.6 L-11 原生增强 helper：isNativePlatform/hapticLight/pickVideoFromGallery/getNativePref/setNativePref/removeNativePref+v1.7 setStatusBarStyle 状态栏沉浸式）、`web/public/manifest.json`（PWA manifest）、`web/public/sw.js`（Service Worker 路由策略）
- 性能基线脚本：`docs/perf/`（bench-midframe.go/bench-zoom-max.go/list_indexes.go/verify-storage-quota.sh/bench-export.sh/smoke-e2e.go/gen-realistic-media.sh/bench-export-realistic.sh + baseline-v1.0.md + realdevice-v1.0.md + README-smoke.md + dep-audit-v1.0.md）、`web/perf/`（bench-render.ts + bench-touch.ts + bench-weak-network.ts）

## Bug 修复记录（原「已知待修复」清单）

- **Bug 1 ✅** 调速播放帧推进间隔不随 speed 变化 → `PreviewPlayer` 播放循环 useEffect 依赖加入 `speed`、直接用 `speed` 计算间隔。
- **Bug 2 ✅** 移动片段后播放头用陈旧 clips 计算 → `handleMove` 改用 `moveClipDir` 返回的新顺序 + 纯函数 `scrollFrameForOffset` 还原片段内相对位置。
- **Bug 3 ⏹️ 非代码缺陷** 导出 vcodec 为空 → `main.go` 注入 `media.VideoCodec`，`api.go` 空值回退 config，逻辑正确。仅需真机验证。
- **Bug 4 ✅** 粘贴属性不立即落库 → 粘贴时立即 `apiSetTransform` 持久化，不再仅依赖 800ms 防抖。
- **Bug 5 ✅** 导入 out_frame 用硬编码 fps 估算有误 → 前端传 `out_frame:0`，后端按源真实 fps 计算全时长。
- **Bug 6 ✅** 右移片段插入视频组内部 → 新增组感知纯函数 `MoveClipDir` + `move-dir` 端点，单片段移动整体跨越相邻组。
- **Bug 7 ✅** 导出分辨率需显示具体宽高 → 新增 `exportDims.ts`，按输出比例展示「档位 (宽×高)」，随比例变化。
- **Bug 8 ✅（审核补修）** `MoveGroup` 整组移动经过另一相邻组时拆散对方组 → 改为整体跨越邻块。
- **Bug 9 ✅（审核补修）** `InsertAfter` 在组内片段后插入会破坏组连续性 → 改为插到整组块之后。

## 规格变更

- **4K 不再固定 4096×2160**：按输出比例计算（16:9→3840×2160，9:16→2160×3840），前后端 `outputDims` 一致。
- **帧↔秒换算改用源真实 fps**：新增 `effectiveFPS(srcFps, fallback)`（源 fps 四舍五入取整，无效回退默认）。`appendClip`/`pasteHandler`/`export` 及前端时间线/预览/导出帧率默认均改用源真实 fps，不再写死 30。

## 历史审核已修复项

- **[已修复] SourceLibrary refresh 竞态保护（K-1，V43）**：引入 `reqIdRef` 模式（与 EditorPage `refreshReqId` / StoragePanel `reqIdRef` 一致），A→B→C 快速切换项目时旧响应不覆盖新响应。
- **[已修复] errorTimerRef + lastActionTimerRef 卸载清理（K-2/K-4，V43）**：`EditorPage` 卸载 cleanup 中 clearTimeout 两个 timer ref；`setLastAction` 匿名 setTimeout 群（34 处）统一为 `clearLastActionSoon` 单 timer 复用模式。
- **[已修复] 历史片段 fps 重解释**：clips 表新增 `frame_fps` 列，启动时 `MigrateFrameFPS` 自动迁移历史片段（30fps 基准→源真实 fps），幂等执行。新片段通过 `AppendClipWithFPS`/`pasteHandler`/`replaceHandler` 设置 `frame_fps`。
- **[已修复] 导出帧率孤值**：`ExportPage` 的 `fpsOptions` 已包含当前 `fps`，切换片段后下拉不会为空。
- **[已修复] 粘贴属性双重历史**：`EditorPage` 新增 `skipNextDebounce` ref，粘贴属性时跳过防抖 effect 的重复保存。
- **[已修复] 前后端 fps 取整一致性**：`timelineMath.ts::fpsOf` 和 `PreviewPlayer.tsx::clipFps` 改为 `Math.round`，与后端 `effectiveFPS` 一致，修复 NTSC 源（29.97/23.976）帧级偏差。
- **[已修复] 0 时长源 → 0 长片段**：`appendClip` 已校验 `DurationSec <= 0` 拒绝插入；`pasteHandler` 已添加 `InFrame >= 0` 校验和 `outFrame <= InFrame` 检查。
- **[已修复] 审核发现的高危/中危问题**：两阶段审核修复已覆盖全部 7 项高危和主要中危问题（安全鉴权、并发竞态、资源泄漏、错误处理、类型安全等），详见 V3/V4 修订记录。
- **[已修复] v1.9 审计 P2 9 项（V52）**：P2-SEC-1 thumbW 上限保护 + P2-SEC-2 metaCache 降级文档 + P2-SEC-3 getNativePref try/catch + P2-CORR-2/3/4 注释修正 + P2-PERF-2 withTimeout 超时 + P2-PERF-3 metaCache 降级文档 + P2-PERF-4 文档说明。审核遗留项归零。
- **[已修复] v1.7 审计可快速修复 P2 + v2.2 审核 P2 可快速修复项（V53）**：v1.7 部分 P2-SEC-1 api.ts 日志脱敏 + P2-SEC-8 capacitor hostname + P2-SEC-6 network_security 注释 + P2-TEST-2 isNativePlatform 桥接异常测试 + P2-TEST-4 O-04 vibrate finally + P2-TEST-5 SettingsPanel 空输入测试 + isNativePlatform try/catch 安全降级；v2.2-P2-OBS-1 getNativePref catch warn + v2.2-P2-OBS-2 SourceBrowser rejected debug + v2.2-P2-TEST-1 withTimeout 改名 + v2.2-P2-TEST-2 thumbW 下限测试。v1.7 审计可快速修复项全部关闭，v2.2 审核 P2 可快速修复项全部关闭，审核遗留项彻底关闭。
- **[已解决] 混合 fps 时间线宽度**：时间线已改为按「秒」排布（分支 feature/timeline-time-based）：`timelineMath` 提供 `clipDurSec/clipStartsSec/clipAtSec/...`，`Timeline`/`EditorPage`/`PreviewPlayer` 用 `pxPerSecond/scrollSec/centerSec`，各片段宽度与时长成正比、刻度尺显示时间、播放头读数显示当前片段真实帧。
- **[已修复] 切片21全量审核发现 P0 项**：F1 调速播放头同步、B3/B4 Undo/Redo 事务化、B5 split/duplicate 关键帧错误检查、B2 重命名导出文件、B1 复制项目数据、F2 frame_fps 推广，详见 V14 修订记录和 `docs/superpowers/plans/2026-06-25-audit-fixes-phase5-p0.md`。
- **[已修复] 切片21全量审核发现 P1 中危项**：B6(CopyKeyframes事务)、B7(优雅关闭顺序)、B8(WS Origin)、B9(帧缓存清理)、B10(Probe独立超时)、B11(easing单独更新)、B15(importBatch去重)、F3(refresh catch)、F4(关键帧竞态)、F5(pasteClip类型化)、F6(静音回滚)，详见 V15 修订记录。
- **[已修复] 切片21全量审核发现 P2 低危项**：B12(rand.Read panic)、B14(hash.Seek错误检查)、B16(ensureColumn白名单)、B17(导出归属校验)、B18(source归属校验)、F8(OfflineBanner死逻辑移除)、F9(as any移除)、F10(onBlur双保存修复)、F11(j泛型化+any消除)、F12(Image onload卸载保护)、F13(SourceBrowser catch)，详见 V16 修订记录。B13 确认 Phase1 已修复。
- **[已修复] v2.7 韧性收口 7 项 P1（V57）**：88a 重启孤儿状态恢复(RecoverStaleStatus exports running/sources pending→failed)+88b deleteProject 磁盘对称清理(cleanupSourceFiles/removeExportFile+共享路径保护)+88c marker position_sec 单一常量 maxMarkerPositionSec=86400+89a fetchWithTimeout 30s 默认/generateAIPlan 90s+89b Dockerfile jellyfin-ffmpeg dpkg -i+89c go vet api_test.go 11 处 resp 守卫+90 smoke-e2e 步骤 17-22 扩展。

## 切片36性能基线已知限制（详见 docs/perf/baseline-v1.0.md V3）

- P-04 bench-render.ts 为 mock 模式，不反映真实 GPU/CPU 渲染时间，exit code 2=PASS-MOCK-INSUFFICIENT 标注（v1.1 新增 Canvas 渲染计数器部分缓解，详见 Timeline 开发模式 staticCountRef/dynamicCountRef）
- P-08 bench-export.sh 使用 testsrc 合成素材仅 19MB（v1.1 已用真实素材 noise=20 重跑，duration=58s PASS，详见 bench-export-realistic.sh）
- Canvas 分层（静态层离屏+动态层每帧重绘）未实测渲染次数对比，mock 模式 p95=0.05ms 不等同于真机 GPU 性能（v1.1 新增开发模式渲染计数器部分缓解）
- 真机性能数据待补充（需在真机浏览器运行 bench-touch.ts + 手动操作计时）
- 弱网场景与 4K 导出场景未在自动化测试中覆盖（v1.1 新增 bench-weak-network.ts 覆盖弱网 500ms/2000ms 延迟，高延迟 2000ms 未触发 OfflineBanner 为已知限制；4K 仍待补充）
- bench-touch.ts 双指缩放退化为单指模拟（Playwright headless 限制），修剪手柄无法 headless 模拟，标注 passed:false 待真机复核

## v1.1 验证闭环已知限制

- 弱网自动化测试 bench-weak-network.ts 高延迟（2000ms）未触发 OfflineBanner（仅 500ms 触发成功，2000ms 场景待真机复核）
- 端到端 docker compose 验证因环境限制待用户后续执行（v1.1 已用 smoke-e2e.go 16步全链路冒烟测试覆盖，实测 16/16 PASS）

## v1.7 已知限制

- 状态栏沉浸式未经真机验证（@capacitor/status-bar overlaysWebView:true 行为+setStyle(Style.Dark)+env(safe-area-inset-top) 配合需 Android 真机确认，代码层 v1.7 完成）
- v1.7 P2 审核报告 26 项 P2 中 19 项为代码质量打磨（注释措辞/命名规范等），7 项已修复，其余接受现状（详见 docs/review-v1.7-p2-audit.md）

## v5.7/v5.8 已知限制

- SourceBrowser 上级按钮 isRoot 计算重复 3 次可后续 useMemo 优化，roots 数组通常 1-3 项影响可忽略（v5.8 V89 接受现状）
- v5.7/v5.8 commit 3464b0a 跳过了正式对抗审查文档，v5.9 第 27 轮已补审并修复 2 P0+13 P1（详见 docs/review-v5.9-report.md 与 docs/review-v5.9-adversarial.md）

## v5.10/v5.10.1 已知限制

- v5.10 实现的 LRU 自动清理在启动/导入/导出后自动触发违反需求文档 P-06「系统不自动删除任何文件」，v5.10.1 已回归修复：移除三路自动触发，仅保留手动 POST /api/storage/cleanup 端点（用户主动触发）
- v5.10 cleanup.Config.StorageQuotaBytes 字段为死代码（Run() 从未引用），v5.10.1 已删除该字段；配额由 api.Deps.StorageQuotaBytes 在 storage stats 端点单独报告
- v5.10 diskstat DiskStats 失败时静默吞掉错误，Free=0 触发假紧急清理可能误删用户近期 export 文件，v5.10.1 已修复：失败时记录 warning 日志+cleanup.Run 检测 TotalDisk==0 时跳过紧急模式
- v5.10 cleanup.go dataDir 为符号链接时 filepath.Walk 不跟随导致 cleanup 静默失效，v5.10.1 已修复：Run() 使用 filepath.EvalSymlinks 解析真实路径
- v5.10 cleanup.go isPathWithinDir 与 api.go 版本不一致（未解析符号链接），v5.10.1 已对齐：均使用 EvalSymlinks 解析真实路径防止 symlink 逃逸
- v5.10 前端 cleanupStorage 使用 post() 默认 30s 超时，后端 HTTP 超时 2min，大仓库清理时前端「假失败」，v5.10.1 已对齐至 120s
- 手动清理端点的并发触发由 cleanupMu.TryLock 串行化，占用时返回 Skipped=true 不阻塞
- MediaRoots 路径校验仅警告不阻断（绝对路径/data_dir 之外/可读/非嵌套），用户可手动校正配置后重启

## v5.11 已知限制

- 磁盘空间告警阈值采用「剩余字节数」（disk_alert_threshold_gb）而非需求文档 P-06 字面的「20% 百分比」，因 20% 在不同磁盘容量下绝对值差异大（500GB SSD 20%=100GB，2TB SSD 20%=400GB），字节数阈值更精确可控；如需百分比语义，用户可按磁盘容量 × 20% 自行换算配置
- 告警 banner dismiss 状态仅存 sessionStorage（不持久化），关闭浏览器或刷新页面后会重新提示；这是设计取舍，避免用户永久忽略告警导致磁盘满
- 清理预估弹窗在 normal 模式下 export 类别显示但标注「仅清理 30 天前」（后端 /api/storage/details 未返回此细分），用户看到的「预计释放」大小不包含 export；emergency 模式下 export 全部计入
- DiskAlertBanner 复用 30s 健康检查轮询而非独立的 60s 轮询，原因：避免双轮询互相干扰+30s 响应更快+离线时自然暂停；副作用是健康检查请求带上 storage 字段增加少量响应体字节（< 100B），可忽略
- DiskAlertBanner 阈值=0 时不渲染（向后兼容默认禁用），用户需在 config.yaml 显式配置 disk_alert_threshold_gb 才会启用告警

## v5.11.1 已知限制

- 后端 int64 溢出校验上界为 1<<20 GB（约 1EB），超过此值返回 400 Bad Request；理论上仍有极少数边缘情况（如配置文件被恶意篡改为负数后绕过 YAML 解析），但 config.Load 已添加 `< 0` 校验
- GB→Bytes 转换溢出校验在 config.Load 中统一处理，但 main.go 仍使用 `int64(gb) * 1024 * 1024 * 1024` 转换；config 校验保证 gb ≤ 1<<20，转换结果最大为 2^30 * 2^30 = 2^60，仍在 int64 范围内（int64 最大约 2^63）
- cleanup_threshold_gb 与 min_free_gb 关系独立校验仅当两者均 > 0 时触发；若用户仅配置 cleanup_threshold_gb 而不配置 min_free_gb，紧急模式默认禁用（min_free_gb=0），符合"0=禁用"语义
- 前端 cleanupStorage 超时为 130s（后端 120s + 10s 缓冲）；若后端因网络或磁盘 IO 延迟超过 130s，前端仍会 abort，但后端可能继续执行完成；这是合理取舍，避免前端无限等待
- 规格文档 docs/superpowers/plans/2026-07-19-v5.10-storage-quota.md「2.5 自动触发」段已用删除线标注原设计废弃，但未删除原文以保留历史记录

## v5.12 已知限制

- 引用计数 `GetSourceRefCount` 使用 `SELECT COUNT(*) FROM clips WHERE source_id=?`，每次 cleanup 调用对每个候选 source 单独查询；大批量清理场景下可能有 N+1 风险，但 cleanup 是手动触发且复用 `idx_clips_source` 索引，单次查询 < 1ms，可忽略；如未来出现性能问题可在 store 层添加 `GetSourceRefCountBatch` 批量查询或缓存（与 `ai.UpdateStrategyWeights` 缓存模式一致）
- 配额写拒绝 `checkQuotaExceeded` 查询失败时保守放行（与 `IsDiskFreeLow` 一致），避免统计失败导致写操作永久阻塞；但代价是磁盘统计异常时无法阻写，需依赖运维监控告警发现异常
- 配额写拒绝仅校验 `storage_quota_gb > 0` 时生效，不校验 `min_free_gb` 与 `cleanup_threshold_gb`；若用户仅配置 `min_free_gb`（紧急模式）而不配置 `storage_quota_gb`（配额），写操作不会被拒绝，仅 cleanup 紧急模式会触发
- 转移功能跨磁盘 `os.Rename` 失败时回退 `copyFile + os.Remove`，跨磁盘大文件（如 4GB 源视频）转移可能耗时数十秒；前端不显示进度，仅显示完成后 toast；用户需耐心等待，不要重复点击（已有 `transferRunningRef` 防双击守卫）
- ~~转移功能 DB 路径更新非事务化（仅逐字段 UPDATE）~~（v5.12.1 已修复：使用 `TransferSourcePathsTx` + `Store.WithLock` 事务化批量更新）
- ~~转移功能 `target_dir` 校验「不在 data_dir 之内」使用 `filepath.Rel` 判断，但不解析符号链接~~（v5.12.1 已修复：使用 `EvalSymlinks` 解析后比较 + `ExternalStorageDirs` 白名单校验）

## v5.12.1 已知限制

- 转移功能 `ExternalStorageDirs` 配置为空列表时，`target_dir` 仅校验「不在 data_dir 之内」+「绝对路径」，未限制白名单；用户需自行保证 `target_dir` 是合法的 HDD 挂载点；推荐配置 `external_storage_dirs: ["/mnt/hdd/video_editor"]` 启用白名单严格校验
- 转移功能 `checkQuotaExceeded` 与 `storageTransferHandler` 之间使用 `quotaCheckMu` + `transferMu` 串行化缩小 TOCTOU 窗口，但非完全消除；极端并发场景下仍可能在 checkQuota 通过后但 transferMu 获取前有其他写操作（import/export）导致超配额；这是合理取舍，避免全局锁阻塞所有写操作
- 转移功能 DB 更新失败时（`db_update_error=true`）已转移文件不回滚，由用户决定是否重新转移；如需更强一致性可改用「先 DB 更新后文件转移」或「补偿事务」模式，但当前实现避免 DB 回滚后文件已被转移导致清理误删
- 转移功能 `proxy` 类别同时更新 `proxy_path` 与 `proxy480`（通过文件名后缀 `_480.mp4` 区分），若用户自定义代理文件名不含此后缀将无法正确区分；这是与代理生成逻辑一致的约定（参考 `internal/media/proxy.go`）
- 转移功能 `serveFile` 从 DB 读取路径覆盖默认值，但仅对 `proxy`/`strip`/`waveform` 三类生效；`frames`/`file_frames` 类别仍从 DataDir 提供（这两类无 DB 字段记录路径，且 cleanup 时直接删除而非转移）

## v5.12.2 已知限制

- 转移功能 `failed_files` 数组上限 1000 项，超过部分通过 `failed_files_truncated` 字段报告截断数；用户需查看后端日志获取完整失败列表
- 转移功能 `cleanupSourceFiles` 同时扫描 DataDir 与 ExternalStorageDirs，但 ExternalStorageDirs 中的文件不会在 LRU 清理中被删除（仅作为 serveFile 读取路径白名单）；如需清理 ExternalStorageDirs 中的过期文件，用户需手动管理
- 弹窗焦点管理使用 `requestAnimationFrame` 异步聚焦，在低端设备上可能存在 1 帧延迟；如需严格立即聚焦可改用 `useLayoutEffect`，但会增加首次渲染阻塞
- 跨弹窗守卫使用 `cleanupRunningRef`/`transferRunningRef`/`cleanupFetchingRef` 三个 ref 实现，未使用全局状态机；如未来扩展更多弹窗可考虑引入状态机统一管理互斥关系

## v5.17 已知限制

- **真 resume 未实现**（**用户已确认跳过 resume / No-Go 生产**；本轮及当前阶段跳过代码 POC）
- 可选 POC（规格 §8）仅在长视频反馈 **且** 另行批准后启动；配置须默认关闭；**未获单独批准前不实现**
- R4-C（`-ss` 到关键帧）否决为生产路径；未来若 POC 仅考虑 clip 边界分段（B2）
- 详见 `docs/superpowers/plans/2026-07-20-v5.17-export-resume-poc.md`

## v5.16 已知限制

- 后端导出超时仍固定 60min（规格锁定不做动态超时）
- 历史列表不做「仅失败」筛选（规格锁定）
- ~~断点续编 resume → 仍推迟 v5.17~~ → **v5.17 预研已闭环（不做生产开启）**
- 取消态「查看详情」价值有限（`last_error` 多为友好短文案）；主要服务失败态
- stalled 弹窗浏览器目视需真等约 10min；自动化用 fake timers 覆盖
- Playwright MCP Bridge 未强制；手机浏览器目视建议用户复验导出 Tab WS/详情/历史

## v5.15 / v5.15.1 已知限制

- v5.15 MVP 曾将用户取消写入 `status=failed`（error_code=cancelled），导致前端橙色取消态不触发；v5.15.1 已改为 `cancelled`，并兼容旧响应
- v5.15 MVP 取消后仍可能 `RunWithRetry` 重启 ffmpeg；v5.15.1 已短路
- ~~「查看详情」/WS 主推送/历史列表 UI~~ → **v5.16 已交付**；动态超时按 v5.16 批准规格仍不做
- ~~断点续编 resume → 仍推迟 v5.17~~ → **v5.17 预研已闭环（用户确认跳过 / No-Go 生产）**
- 本轮真机：Docker Desktop 已恢复；见 `docs/review-v5.16-docker-e2e.md`

## v5.13 已知限制

- P2-5 取消机制仅支持单次转移串行（受 `transferMu` 限制），并发转移场景下取消信号可能错位（v5.14 评估是否需要 per-transfer 唯一 ID）
- P3-1 结构化日志仅做格式化，未接入 Prometheus 依赖（`internal/observability/metrics.go` 仅为接口占位，未来接入时无需修改现有 `log.Printf` 调用点）
- P3-2 转移历史仅存 `localStorage` 不跨设备同步（多端使用时各自独立，符合「UX 增强」定位非数据同步）
- P3-2 `localStorage` 在隐私模式禁用或 `QuotaExceededError` 时降级为内存数组（刷新后丢失），这是合理取舍避免抛错中断用户体验
- P3-2 历史记录 `TransferHistoryEntry.dbError` 字段为 v5.13 新增，旧版本数据无此字段时 `loadTransferHistory` 过滤无效条目降级为空数组

## 验证方式

- 真机目视：手机浏览器访问上述地址，admin/admin 登录。
- 后端日志：`docker logs -f new_docket_cut-app-1` 查看导出失败原因。
- API 冒烟：登录后对项目做 新建分组→加入→复制→移动→删除→撤销→重做。

## 注意事项

- Windows Git 有 CRLF 警告（LF will be replaced by CRLF），可忽略。
- 所有导入素材源路径在容器内是 `/app/media/xxx`；本地调试确保 `./media` 目录有测试视频。
- 不用 `/dev/dri`（Windows 无 QSV），`config.yaml` 配 `vcodec: libx264`。
- 前端构建产物在 `web/dist/`，Dockerfile 自动 `npm ci + npm run build`。
- 代码注释用中文；代码字符串/用户可见文案用中文（产品定位为中文用户）；标识符用英文；commit message 用中文；文件 UTF-8（无 BOM）。
