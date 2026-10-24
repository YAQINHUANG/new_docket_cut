# 五项交付阻断整改计划

**修订历史:**

- V1–V2 (2026-10-11): 重建五项整改范围和兼容边界，经独立审核修订并冻结核心计划。
- V3–V4 (2026-10-11): 澄清 F5 媒体缓存门控、补录早期检查，并修正 RED 证据边界。
- V5–V9 (2026-10-11): 补录 Go、Docker、F3–F5 浏览器、race 与身份核验证据；首帧目标未满足，F4/F5 仍保留设备和环境边界。
- V10 (2026-10-13): 更正历史首帧测量目标为编辑器初始可见时间轴中心；原始样本与当时结论不变。
- V11 (2026-10-13): 增补 F1-WEB-A01/A02 V1 冻结、白名单和新候选验证门；未声明本轮测试通过。
- V12 (2026-10-13): 记录 REDv4 揭示的 JSON 大小写/重复键语义偏差，并追加经独立复审通过的 V2 修订冻结。
- V13 (2026-10-13): 补录 F1 V2 开发 GREEN、Astra advisory 与候选待建状态，更新当前暂存、运行时、首帧和远端复审门禁。
- V14 (2026-10-21): 补记 ec8 候选构建测试、F2 UI 失败与未闭合的首帧/最终候选门。

## 1. 基线与授权

- 原冻结时工作模式为审核后提交；该阶段禁止暂存/commit/push 的边界属于历史授权。用户于 2026-10-13 明确恢复 V2 门禁并授权在全部前置门通过后依次执行精确暂存、隔离测试、新镜像真实导入、同条件首帧、Astra 最终复审、commit/push 和最新 Pro 全量复审；不得 merge 或发布。

以下 `main`、`c0d3f8b5` 及“不创建不可变候选”等条目均保留 2026-10-11 启动快照语境；当前 F1 V2 基线、候选身份和 Git 授权以第 8 节为准。

- main：`8a901dd41e254419456c2b8a85e4a1f8e669f840`，Tree `208a6267d0f7dcdbd9352baec87eb671a7db9859`。
- 累计候选：`codex/issue-undo-noop-transform-history-v1@c0d3f8b5f5d6e3bdd2f998010f32e354da42ed29`，Tree `e2174c0ed47dcde4fe8aa68ae02dfee101d915f2`，领先 main 9 个既有修复提交。
- `git fetch origin` 后上述远端身份未变化。`GOVERNANCE_SOURCE_BRANCH = main`，治理文件在 main 与候选之间无差异；默认分支治理为 CURRENT。
- 指定候选目录已缺失，通过现存候选分支重建同路径工作树。旧审核目录与未提交的 9 月 8 日计划 WIP 不在磁盘，不能声称已恢复；本轮新计划不覆盖它们。
- 主目录保持不变。候选修改均为 WIP；不创建不可变候选，`CANDIDATE_TEST_ATTESTATION = NOT_CREATED`。
- 主目录 CodeGraph 已检查并同步；候选 CodeGraph 经用户授权后完成 init/sync/status，并在隔离工具配置后复核，共 219 个文件、3922 个节点、12582 条边，索引 12.35 MB 且 `uptodate`。此前首次 `sync` 未初始化错误保留为已解决的历史失败；主目录索引不作为候选同步证明，最终日志位于忽略路径 `.ai/delivery-20261011/codegraph-{init,sync-final,status-final}.log`。

## 2. 风险、方案与冻结条件

整体按三级强度审核：F1 涉及不可信模型边界，F3 涉及并发终态；其余为二级行为/兼容性整改。维持既有架构、表结构、任务队列和产品需求，不引入依赖。

独立只读 B 已核对候选源码并提出 F3 锁序和 F5 手势边界修订，本版本落实这些要求。Local A/Orchestrator 确认无需 Schema、架构或正式需求变更，可在现有锁和组件内实施，计划冻结为 `X-20261011-FIVE-BLOCKERS-V2`。B 不参与实现，只能形成 ADVISORY。

## 3. 切片与验收

### F1：生成前统一字段校验

- 根因：`ValidatePlanOutput` 只检验 fields 有限数，应用阶段另有字段白名单/范围。
- 把现有 AI 数值字段规则提取为生成与应用共用的校验函数；先校验再赋值。保留 tx/ty/scale/rotation 的既有有限数语义，调色和 fade 保留现有范围，不扩展字段。
- 新生成计划任一字段非法则整体 failed、不可应用、无片段修改；保留版本、动作、项目/片段、数量、split 和 speed 防线。
- 历史 pending 继续保留应用时逐项 skip/207 的兼容语义；不借此重新定义历史计划。
- 真实 HTTP handler 回归覆盖合法 speed 混合非法字段、未知字段、上下边界、越界、NaN/Inf；先 RED，再 GREEN，验证状态、plan_json、数据库片段和失败后不可应用。

### F2：音量零值与缺省值分离

- 根因：保存、复制和导出使用零值回退，显式 0 被变成 1。
- 仅移除 volume 的数值零回退，保留 speed 和其他默认规则。新建片段与数据库默认仍为 1。
- 旧快照 JSON 需要区分缺失 volume 与显式 0：只在解码缺失字段时赋 1，兼容裸数组和 SnapshotData，不改变表结构。
- API 回归：PATCH→GET、undo/redo、项目复制、拆分/其他结构编辑后保留 0；检查默认新片段仍为 1。
- 使用带 sine 音轨的合成素材通过当前导出代码实际运行 FFmpeg，解码输出 PCM 检查 0 音量静音与 1 音量有声；不能只断言命令字符串。先 RED，再 GREEN。

### F3：受保护的去重终态

- 根因：删除临时 Source 后，普通进度守卫因 Source 消失拒绝 exists。
- 为去重完成建立专用操作，在 task.stateMu 内先检查取消，再执行一条条件 DELETE，最后在同一临界区直接同步发布非阻塞 Hub exists。SQL 同时验证 Source/project/generation、项目存在、无 clip 引用，以及同项目 ready 且完整 hash 相同的候选。Store 只处理条件删除，不引入 Store→Hub callback。
- worker 不获取 importLifecycleMu：生产项目/Source 删除持该锁 cancel/wait，worker 获取会导致互等。直接 Store 删除与 Hub 发布之间的全局排序不属于该 API 生命周期保证。
- 通用 `importTaskCurrent` 保留。专用终态只由成功删除当前代次的任务发布，不能在无保护的提前通知或锁外重新检查后发布。
- 复用既有删除 handler 的 cancel/wait 边界，验证任务替换、取消、项目删除、陈旧代次均无迟到 exists；不得削弱 Source 引用保护。重链并不先 cancel，而以 generation 更新与条件 DELETE 排序：重链先提交则去重失败不发 exists；去重先提交则重链更新零行失败。覆盖两个顺序。
- 通过真实生产异步 HTTP 导入、真实 Hub 订阅先复现 RED；GREEN 验证一条 exists、临时 Source 删除、保留已有素材。补定向 race 和受控浏览器临时条目消失证据。

### F4：仅生成可见缩略图槽位

- 根据完整 wClip 和原槽位宽度先计算与扩展视口相交的原 k 范围，再仅生成该范围；保留原索引、尾槽中心钳制和源秒采样。
- 旧完整算法作为测试 oracle，对比过滤后可见集合；覆盖短/长片段、负起点、恰好相交边界、残槽、视口在外、缩放和不同 fps。
- 先证明旧算法生成量随全段长度增长，再验证可见生成量；同输入比较数量和耗时。实际浏览器测 Canvas/主线程，纯函数和 jsdom 结果不代替 P04 真机 <16ms。

### F5：弱网手势期间缓存门控

- 正式 P04 要求弱网强滑动仅渲染已有内存，松手后请求；既有 480p 降级和 rAF 合并不满足。
- 复用现有 connection 弱网条件（2g/3g 或 rtt>500ms），统一最小共享网络状态；活动状态仅表示单指横向滚动超过既有 10px 阈值，单击/长按重排/双指缩放不抑制。第二指加入即退出单指滚动，切回单指按当前位置重新基准。Timeline 报告状态到 EditorPage，由父层向 Timeline/PreviewPlayer 传递延迟标志。
- 弱网单指横移期间只读取已有内存媒体缓存：缩略图或波形缓存未命中时不新建媒体请求；Preview 不 seek、不因代理换源引发媒体请求。小型编辑 JSON 元数据（例如 keyframes）仍可请求，因此不要求全部 HTTP 请求为 0。门控期间已启动的媒体请求可完成，不强制 abort。
- 媒体显示状态切换（包括 contain/blur）应维持视频元素挂载；网络换档时的 metadata 回调必须绑定实际媒体 URL，忽略过期源的回调。松手后以最新时间/片段补帧与补缓存，并防快速再拖时的陈旧回调。
- 代理源换档时若 `sourceChanged = true` 且 `readyState >= 1`，应使用当前已就绪 metadata 立即定位；只有 metadata 未就绪时才等待后续事件，并绑定实际 URL。覆盖同 clip 暂停在 4 秒、720p/480p 切换以及事件先到/后到。
- 正常网络、正常播放、逐帧和双指缩放保持既有交互；取消/丢失捕获/卸载清理状态，不遗留永远抑制。
- RED→GREEN 测图片/波形新增请求、代理换源/视频 seek、缓存命中未命中、keyframes 等允许继续的元数据请求、松手补帧、快速再拖、跨片段、取消/卸载和正常网络/播放。受控弱网浏览器记录真实网络和视频定位，明确自动化指针不等于实体触控。

## 4. 实施所有权与验证

- Orchestrator 单独修改后端共享 `api.go`、Store 和媒体路径；可委派一个前端实现上下文独占 F4/F5 相关前端文件。B 永远只读；重测试串行调度。
- 每项顺序：新增回归→保存 RED 日志→最小修复→GREEN 与相邻回归→独立审核→必要整改重测。
- Go 使用进程级 `GOMAXPROCS=2`、`go test -p 1 -tags test ./... -short -count=1 -timeout 300s`、`go vet -p 1 -tags test ./...`、`staticcheck -tags test ./...`；前端 Vitest 单 worker、tsc、生产构建。
- Docker 当前 API 可用，完成源码修改后构建任务独立镜像/容器/端口/数据目录，不干预其他容器或卷；本地临时 SQLite 和合成媒体只位于本项目 `.ai/`。
- 测当前构建首帧和中线到显示的端到端延迟，写清起止点、样本、分位数、缓存和网络；测长素材高缩放真实浏览器渲染与弱网请求；测 1 分钟合成输入 1080p 当前导出耗时、编码器/机器/输出正确性。
- 证据存于候选 `.ai/delivery-20261011/`；正式计划、报告、性能说明和 PROJECT-STATUS 同步。Markdownlint、链接、UTF-8、diff 空白检查及适用 CodeGraph 收口。

## 5. 完成与停止边界

五项全部实施并完成可用本地证据后输出逐项结果、文件、兼容性、命令/日志、性能、独立审核和外部缺口；本轮只能 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `PASS_WITHOUT_BINDING | CHANGES_REQUIRED | BLOCKED`，不得输出最终 B PASS、候选 SHA 或发布授权。

不操作真实 NAS/fnOS、用户媒体、生产、真实凭证/证书/设备；实体鸿蒙、NAS/QSV、可信生产 HTTPS、签名证据单独保留阻断。范围外新 P0/P1、正式需求/架构冲突按项目规则停止。已明确非目标不扩展。回滚为撤销本轮精确文件差异，保留既有 9 个提交和所有用户 WIP；不执行自动 Git 回滚。

## 6. 执行进度与复审补充（2026-10-11）

本节记录实现和证据进度，不改变 `Freeze Reference = X-20261011-FIVE-BLOCKERS-V2` 的核心范围、模式和 Git 停止边界。F5 的缩略图、波形和代理视频门控是既有“弱网滑动只用内存媒体缓存”要求的实施澄清；小型编辑 JSON 元数据可继续请求。二轮独立意见确认这属于同一 F5，不新增服务、状态机或接口。最终验收仍需同一候选工作区的执行证据。

- 首轮独立代码复审为 `CHANGES_REQUIRED`：要求固定 contain/blur 媒体元素挂载、以实际 URL 绑定网络换档 metadata 回调，以及补充真实 HTTP 项目删除与同 Source 任务替换时无迟到 exists 的测试。实现上下文已提交相应源码/测试 WIP；二轮复审认为上述三项在源码和测试设计层已闭合，运行证据待完成。
- Astra 第二轮输出 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `CHANGES_REQUIRED`：三项先前源码/测试设计 finding 已闭合，热缓存 metadata 仍需反证。RED `hotcache-red.log`（退出码 1，6.262 秒）复现同一 clip 暂停在 4 秒，仅切换 720p/480p 代理源时，`sourceChanged = true`、`readyState = 1`，但 `currentTime` 仍为 0。实现上下文已改为 `readyState >= 1` 时立即定位、未就绪时监听后续事件。Astra 第三轮只读源码复审未发现新确定缺陷并确认 RED 符合复现，GREEN 与运行证据待完成。
- `backend-red.log` 记录 F1 非法 AI 字段仍进入 pending、F3 HTTP exists 丢失的 RED，进程退出码 1 由执行记录提供。其 Go `-x` trace 显示测试二进制运行 `TestGenerateAIPlanTransformFields`、`TestVolumeZeroSurvivesEditingAndCopy`、`TestDuplicateImportHTTPPublishesExists`，使用 short、单次执行、90 秒测试超时。该日志中的 F2 测试当时把 GET JSON 对象按数组解析，不能作音量根因证据。`f2-red.log` 是修正解析后的有效 RED，记录 PATCH 零音量丢失及旧快照缺失字段恢复为 0，进程退出码 1 由执行记录提供。`export-volume-red.log` 记录 volume=0 导出非静音（RMS `2844.964727`，退出码 1）；`frontend-red.log` 记录 F4/F5 首轮失败。
- 已保存 GREEN 日志：`f1-green.log`（`go test -p 1 -tags test ./internal/api ./internal/llm ./internal/timeline -short -run "GenerateAIPlanTransformFields|ApplyAIPlan|TransformField|ValidatePlanOutput" -count=1 -timeout 90s`，退出码 0）、`backend-targeted-final.log`（api/store/media 共 9 个定向用例，包含真实 FFmpeg sine 输入、导出及 PCM RMS 断言，退出码 0，17.52 秒）、`backend-vet.log`（`go vet -p 1 -tags test ./...`，退出码 0，78.73 秒）、`backend-staticcheck.log`（`staticcheck -tags test ./...`，退出码 0，42.61 秒）、`frontend-six-final.log`（6 个文件 / 314 项通过，包含 hotcache GREEN，退出码 0，外层 35.75 秒）、`frontend-full.log`（45 个文件 / 915 项通过，退出码 0，134.00 秒）、`frontend-tsc-final.log`（退出码 0，18.51 秒）及 `frontend-build.log`（`npm.cmd run build`，退出码 0，7.47 秒）。
- `backend-short.log` 记录 `go test -p 1 -tags test ./... -short -count=1 -timeout 300s` 退出码 0、151.51 秒，但执行期间后端仍补入测试，不代表当前完整源码集合。稳定后重跑的 `backend-short-final.log` 退出码 0、144.64 秒；Go short 全量通过。
- 日志位于忽略的 `.ai/delivery-20261011/`；这条本地证据路径不意味着会纳入 Git。本轮不暂存，`CANDIDATE_TEST_ATTESTATION = NOT_CREATED`，Local B 只能给 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY`。
- 首次 Windows 定向 race 构建记录在 `backend-race.log`：进程退出码 1、206.813 秒，`cgo.exe` 编译子进程退出码 2；原因是进程 PATH 中 DLL 冲突导致 cgo 构建失败，并非测试断言失败。随后仅在当前 PowerShell 进程临时将 `D:/msys64/ucrt64/bin` 前置到 PATH，`backend-race-fixed-path.log` 定向 API/Store race 通过，退出码 0、45.88 秒（API 8.708 秒、Store 2.361 秒）；环境变量在 finally 中恢复，未修改系统配置。该结果只覆盖命令列出的定向用例。
- Docker 首次构建的 `FROM ...@sha256` 被 BuildKit 交给 DaoCloud mirror 解析并收到 403 allowlist；日志 `runtime/build-runtime-run.log` 保留失败。改用本机标签 `new_docket_cut:candidate-c0d3f8b5` 解析相同 runtime digest 后成功生成镜像 `sha256:e5324650f3f2ff3d227f40697d925f21d3d802d42dc2698584b553217c8ccec7`。当前编译 server 与 dist 已复制进镜像；base digest 只提供 runtime layers。Astra 对 211 项 source manifest 的摘要逐项核对与当前工作树匹配。
- 受控容器 `prepare.log` 退出码 0、86.773 秒；60 秒 1080p H.264/AAC API 导出 `export.log` 退出码 0、175.975 秒，共 volume=0 和 volume=1 两种情形。volume=0 PCM mean `-91.0 dB`，volume=1 mean `-21.1 dB`/max `-16.5 dB`；两份输出时长、尺寸、H.264/AAC 规格和摘要均已核对。每种音量只有 1 个样本，不用于 p50/p95，也不是 NAS/QSV 性能结论。素材生成由主机 FFmpeg 8.1.1 执行（6.298 秒与 0.926 秒）；容器实际使用 Debian amd64 FFmpeg 5.1.9/libx264，这两组耗时与环境分开记录。
- F3 浏览器 UI 链路已通过受控证据确认：导入 HTTP 202 返回 id=6/status=pending；隔离测试容器临时限为 0.1 CPU 后，DOM 中 pending 项在一次 WebSocket `exists` 后消失，不需手动刷新。Astra 已确认 UI 证据闭环。探测时出现三次 `probe-file` 400，日志保留但不混入正常行为或性能结论；测试后容器恢复 2 CPU/4 GiB。该 CPU 限制只用于扩大竞态窗口。
- P-03 首帧 Chrome 155 n=5 的 nearest-rank p50/p95 为 866.73/1254.862 ms，2/5 超过 1 秒目标。测量起点是点击项目进入编辑器，终点是初始可见时间轴中心约 3.108 秒处的首个 `requestVideoFrameCallback`；该时间不是保存位置或恢复位置，也不代表系统冷启动或从 0 秒播放。HTTP 缓存关闭、service worker 旁路，DevTools 网络无节流；首次 722.1 ms 与 Go short 并行，排除。该历史性能目标当时未满足。
- 中线 n=10：首次 move→匹配帧 p50/p95 54.4/279.3 ms，pointerup→匹配帧 21.1/234.7 ms；缓存热、480p、鼠标单指针、HTTP 无节流。浏览器连接 API 报告 3g/rtt=550 不代表 HTTP 弱网，也不等价于实体触控。
- F4 桌面 Chrome 155 的 390×844/DPR≈1 合成素材观察：119 个含 Canvas 操作的同步 `requestAnimationFrame` 回调，p50/p95/max 0.2/0.3/0.4 ms；120 个帧间隔 p50/p95 8.3/8.4 ms、0 个超过 50 ms long task、8 个可见槽位。Node oracle n=31、全段 120000 槽位与可见集合一致；旧全量后过滤 p50/p95 3.291/8.595 ms，当前仅生成 8 槽 p50/p95 0.0013/0.0029 ms。结果不含 React/GPU 整帧开销，不能替代实体手机 P04 <16 ms 验收；首轮 404 空图不计。
- F5 浏览器 held/released 测试实际设置 CDP HTTP 条件：延迟 600 ms、下载 192000、上传 64000 bytes/s，鼠标单指针、缓存热。横移期间没有媒体事件、呈现帧或新增媒体请求，允许的 keyframes GET 与 transform PATCH 仍可发生；释放后切换代理源，定位至约 0.5 秒，pointerup 到匹配帧 52.6 ms。Astra 已确认该范围内证据通过。单独 4g/50↔3g/650 测试是 `NetworkInformation` 元数据覆盖，不是 HTTP 下载性能；浏览器取消捕获返回 `captured:false`，取消/卸载由组件测试覆盖。正常播放仅观察到播放进度及 8 个 RVFC，不据此声称没有掉帧。
- 本轮所有代码测试与定向 race 均通过，但 P-03 首帧样本有 2/5 超过 1 秒目标，因此 `DEVELOPMENT_TEST_RESULT: FAIL`。Astra 独立复审结论为 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `CHANGES_REQUIRED`，理由是首帧性能目标仍未达；不形成候选测试 attestation 或发布授权。
- 主机环境记录在忽略路径 `runtime/host-environment.json`：i5-13500H、12 核/16 逻辑线程、约 31.64 GiB RAM、Go 1.26.3、Node 24.13.1、Docker 29.8.0。容器是 2 CPU/4 GiB 的 Docker Desktop Linux，实际 FFmpeg 为 Debian amd64 5.1.9/libx264；主机素材生成 FFmpeg 8.1.1。
- 最终 source manifest 211 项与当前源码摘要相符，镜像 server 和 46 项 dist 摘要核验无漂移，证据见忽略路径 `runtime/final-identity-check.json`。测试服务与临时浏览器 harness 已停止，证据数据保留。
- 最终测试命令、退出码、全部失败/重试记录、端到端性能样本与 Docker/浏览器运行时数据由 [本轮完成报告](../../reports/2026-10-11-delivery-five-blockers-report.md) 统一记录。本轮不暂存；没有 Git Tree 候选，`CANDIDATE_TEST_ATTESTATION = NOT_CREATED`。

## 7. F1-WEB-A01/A02 补充冻结（2026-10-13）

- Freeze：`F1-WEB-A01-A02-20261013-V1`，记录于忽略路径 `.ai/ai-plan-web-fixes-20261013/freeze-v1.json`，SHA-256 `3db1b0bbd07fb5794c507468ad799e51f6462e845901fc834837fcbf39072fab`。基线为提交 `6dff4e1932681875ca794aba021470f2c20dad60`、Tree `92269b6643e3b27747515547740d10e0c0b8aa1d`；范围仅为 `X-20261011-FIVE-BLOCKERS-V2/F1`，维持 L3 审核强度，不扩展架构、Schema 或产品需求。
- **A01：保留模型 JSON 的字段边界。** 新增仅供 Cloud/Ollama provider（含 fallback）使用的私有共享原始 JSON 解码器，在正常类型校验前保留数值目标与 `fields` 的出现/ `null` 状态。目标字段按出现状态校验；冻结的显式 0 兼容规则（`clip_id`/`clip_index`）必须保留，不能把省略或显式 `null` 当作 0。拒绝数值字段 `null` 及 `fields`/ `fieldvalue` 为 `null`；`ValidatePlanOutput` 拒绝空 transform fields。移除 `ClipIndex` 的 `omitempty`，让显式索引 0 可序列化；历史 apply 匿名 decoder 保持原样。
- **A02：只对真实净变更提交历史。** 在既有 apply 锁内克隆初始 `TClip` 切片并与最终切片用 `slices.Equal` 比较。存在净变更时沿用原子 clips/history/applied 事务；无净变更时只更新 plan status。`207` 仅在存在非空 skipped 项时返回。
- 生产文件白名单仅为 `internal/llm/llm.go`、`internal/api/api.go`。测试源码白名单仅为 `internal/llm/plan_json_boundary_test.go`、`internal/api/ai_plan_json_boundary_test.go`、`internal/api/ai_plan_partial_apply_test.go`。不得扩大到其他业务文件。
- 先编写并运行专属回归以保存 RED，再改生产代码并验证 GREEN。覆盖空/无效计划不写数据库历史、显式索引 0 的生成/序列化/应用及历史省略 0 兼容、多个历史坏字段与合法 speed/delete 的两种顺序、同项混合字段、全无效、相同值、变更后恢复原值、undo/redo、事务失败回滚和重复应用。高耗时 Go 验证串行执行，并将 `GOMAXPROCS=2`。
- 原始冻结源为已推送候选 `6dff4e1932681875ca794aba021470f2c20dad60`；其测试日志、产物和运行时证据不能替代本次候选。必须为本轮改动建立新的精确暂存 Tree，在隔离环境测试同一 Tree，并为适用的运行时/产物重新绑定来源；首帧性能若需作比较，使用同条件新测量。测试、候选绑定或独立复审尚未完成时不得记录通过结论。
- 完成后由独立 Astra 对新候选与证据复审；通过本地门后按当前用户授权 commit、push，并进行新的 Pro 远端复审。不得 merge。此补充仅更新 F1 的计划，不改变原五项的历史记录或验收结论。

### V2：原始 JSON 解码语义修订（2026-10-13）

V1 冻结内容保留为历史记录；实现按 V2 冻结执行，V2 supersedes V1。Astra 对修订方案独立审核为 `PASS_REVISED_V2_ASTRA`，root 已将 `F1-WEB-A01-A02-20261013-V2` 冻结为 `FROZEN_BEFORE_V2_PRODUCTION_IMPLEMENTATION`。这只是方案审核，不代表代码或候选通过。

- V1 REDv4 已复现大小写匹配与重复 `fields` 对象语义不一致：Cloud、Ollama schema 和 fallback 对大写/混合大小写目标键及重复对象合并有拒绝合法输入或接受非法输入的情况。日志退出码 1、26.819 秒；`red-go-test-v4.json` 记录源码前后摘要一致。仅作为方案修订依据，不作为 V2 通过证据。
- V2 私有 wire struct 的数值字段使用 `json.RawMessage`，`fields` 使用值类型 wrapper 并将对象直接解入现有 Map，保持 `encoding/json` 的大小写匹配和重复对象合并语义。重复对象按解码规则合并；`null` 会清空当前 Map，后续对象可重新填充；最终消费值仍为 `null` 时拒绝。重复标量按最终解码值校验，不因后来被覆盖的中间值单独拒绝。
- 通过校验的 wire 值直接构造 `PlanOutput`，禁止再把原始 JSON 整体解码一次，以免校验和实际消费路径产生差异。`ClipIndex` 显式 0、匿名 split 序列化以及历史 apply 兼容规则保持不变；空 transform fields 仍须拒绝。A02 净变更、事务和 207 语义继续沿用 V1 冻结。
- V2 生产白名单仍仅为 `internal/llm/llm.go`、`internal/api/api.go`；专属测试白名单仍仅为 `internal/llm/plan_json_boundary_test.go`、`internal/api/ai_plan_json_boundary_test.go`、`internal/api/ai_plan_partial_apply_test.go`。不得扩大文件范围。
- 测试须覆盖 Cloud、Ollama schema、fallback 三条路径的大小写键、重复 scalar 最终值、重复 `fields` 对象合并顺序、对象与 `null` 的先后顺序、异步大写 `Fields: null` 拒绝、显式数值 0、匿名 split 和历史 apply；并保留 V1 冻结的空计划无副作用、历史部分应用、净变更、事务回滚、undo/redo 与幂等用例。
- 冻结身份：提交 `6dff4e1932681875ca794aba021470f2c20dad60`、Tree `92269b6643e3b27747515547740d10e0c0b8aa1d`，范围与风险仍为 `X-20261011-FIVE-BLOCKERS-V2/F1`、L3，不扩展依赖、Schema、迁移、认证、路径、媒体或前端。高耗时 Go 测试串行并设 `GOMAXPROCS=2`。
- V2 仍处于生产实现前冻结；须在新精确 Tree 的隔离环境完成候选测试并绑定适用产物/Runtime，旧 `6dff4e19` 测试及 Runtime 不能代替。之后由 Astra 对同一候选独立审核；按既有授权完成 commit、push 和新的 Pro 远端复审，不 merge。当前不声明 V2 RED/GREEN、候选测试或发布门通过。

## 8. F1 V2 当前开发状态（2026-10-13）

- 本地开发基线仍为分支 `codex/issue-undo-noop-transform-history-v1` 的 HEAD/upstream `6dff4e1932681875ca794aba021470f2c20dad60`、Tree `92269b6643e3b27747515547740d10e0c0b8aa1d`；V2 冻结身份为 `F1-WEB-A01-A02-20261013-V2`。源码两文件和三项新测试仍为未提交 WIP，尚无新候选 Tree。
- V2 实现按最终消费值统一 JSON 校验：数值字段用 `json.RawMessage`、`fields` wrapper 复用现有 Map 合并语义，并直接从已校验 wire 构造 `PlanOutput`；保留显式 `ClipIndex=0` 序列化、历史 apply 兼容、净变更才写历史的事务边界及既有 207/skip 语义。
- 开发定向测试 `green-v2-targeted.json` 退出码 0、56.181 秒；相邻回归 `green-v2-adjacent.json` 退出码 0、37.105 秒，均记录在忽略目录 `.ai/ai-plan-web-fixes-20261013/`，且源码摘要前后不变。相邻短模式跳过 `TestGenerateAIPlanTimeout`；这些仅证明以该 HEAD 为基线的当前 WIP 开发反馈，不证明 HEAD Tree。
- Astra 只读检查源码、测试与 runner，结果为 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `PASS_WITHOUT_BINDING`；`CANDIDATE_TEST_ATTESTATION = NOT_CREATED`。新镜像真实导入、同条件首帧、新提交/推送及本候选 Pro 复审均未运行。
- V1 REDv4 中“数值 null 后被合法标量覆盖仍应失败”的预期已因 V2 最终消费值语义作废；保留的大写 `Fields` 中数值 `null` 残留拒绝和错误拒绝合法大小写/重复键输入才是有效反例，V2 新增的顺序组未单独形成 RED。旧 `6dff4e19` 的 Pro 回复虽在 Cloudflare 恢复后完整到达，但晚于原输出观察期限且原始覆盖未全部读取，只能作 advisory，不能算最新候选全量通过。
- 当前必经顺序为：精确暂存并固定 Tree → 隔离环境测试同一 Tree → 新镜像真实导入 → 同条件首帧测量 → Astra 对同一候选及证据最终复审 → commit/push → 最新 Pro 全量远端复审。历史 SHA 的测试、运行时与网页意见均不得替代本轮候选证据。

## 9. 续交付状态补记（2026-10-21）

本节仅记录后续候选证据，不改写本计划冻结范围或第 1–8 节历史失败。独立候选测试源 Tree `ec8acc4da5b4b70b9ba84c9a797bf6c6a11be7bb` 的八项构建/测试检查通过；这不代表 F2–F5 的 UI 验收或整体候选 attestation 通过。

F2 Undo 后的真实 UI 基线仍为失败：服务 GET 返回 volume=1，而面板为 0。当前两文件修复的开发检查为 F2 定向 16 项、EditorPage 文件 138 项、TSC 与 build 通过；修复后的浏览器验收和新的整个 web suite 均未运行。新镜像运行与数据库审计边界、P-03 正式 30/40 FAIL，以及 C10 预检 BLOCKED 的证据与限制见[软件交付延续报告](../../reports/2026-10-21-software-delivery-continuation.md)。

候选尚无最终 reviewed Tree、最终独立复审、commit、push、Pro 或 RC；P-03 仍未达标。不得把隔离检查、开发反馈或有限 Runtime 当作五项全部完成或发布放行。
