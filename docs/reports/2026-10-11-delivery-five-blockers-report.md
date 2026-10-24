# 五项交付阻断整改报告

**修订历史:**

- V1–V2 (2026-10-11): 建立五项整改证据报告，补录初轮 Go/前端验证、CodeGraph 状态和 RED 证据校正；完整运行与性能验收仍待完成。
- V3 (2026-10-11): 补录稳定 Go short 全量、Docker 两种音量的 60 秒/1080p API 导出及产物环境边界；race 和有效浏览器行为/性能证据仍待完成。
- V4 (2026-10-11): 补录 F3 浏览器 UI 链路及首帧/时间线实测样本；首帧 1 秒目标未全部满足，F4 图像复测、F5 实际弱网及 race 仍待收口。
- V5 (2026-10-11): 补录 F4 桌面 Chromium Canvas 和纯函数对照数据；该模拟视口不代替实体手机 P04 验收，F5 与 race 仍待闭合。
- V6 (2026-10-11): 补齐受控弱网 F5、race 与运行时身份；五项实现证据闭合，但首帧 1 秒目标未满足，开发结果为 FAIL。
- V7–V8 (2026-10-13): 更正历史 3.108 秒指编辑器初始可见时间轴中心/中线，不是保存位置；10 月 11 日样本不变。
- V9 (2026-10-13): 追加 F1 V2 当前开发与审核状态；原五项证据仍绑定各自历史源码，当前候选测试、运行时和远端全量复审尚未完成。
- V10 (2026-10-21): 澄清禁止暂存文字仅属 10/11 原始边界，并链接当前续交付状态；保留历史失败和候选未创建事实。
- V11 (2026-10-21): 补录 ec8 隔离测试、F2 实际 UI 失败及开发修复反馈、C10 预检阻断与当前候选发布门。
- V12 (2026-10-22): 限定 F2 修复后的开发测试范围，并更正候选分支 upstream 状态。

## 1. 当前结论

**历史授权说明（2026-10-21）：** 本报告中的“本轮禁止暂存/不暂存”是 2026-10-11 原始边界。2026-10-13 F1 V2 后续授权与候选门禁见第 10 节；当前状态、正式首帧 FAIL 和候选未创建见[软件续交付报告](2026-10-21-software-delivery-continuation.md)。本补记不改写旧 SHA 的五项证据。

**当前续接（2026-10-21）：** 后续 ec8 隔离 Tree 的 7 项检查与 R2 race 检查通过，但正式候选测试 attestation 仍 BLOCKED。F2 浏览器撤销检查实际 FAIL；两文件修复后的 F2 定向 16 项、EditorPage 文件 138 项、TypeScript 和构建反馈通过，未运行新的整个 web suite，也未完成修复后的浏览器复验。候选分支当前未配置 upstream。C10 资源门仅为诊断准入，raw DPR 预检 BLOCKED；首帧正式失败保持原结论。详见[当前软件续交付报告](2026-10-21-software-delivery-continuation.md)。

本报告原始结论对应 `Freeze Reference = X-20261011-FIVE-BLOCKERS-V2` 和审核后提交模式；当时禁止暂存、commit、push、merge 或写入 Issue。2026-10-13 后续 F1 V2 的当前授权和门禁见第 10 节；它不改写本报告中绑定旧 SHA 的五项证据。

Go、前端、静态检查、受控 Docker 导出与定向 race 均通过。F1–F5 的源码 finding 已由测试及受控浏览器证据闭合；F4/F5 的浏览器数据有明确设备、素材和缓存范围。P-03 首帧 5 样本中 2 个超过 1 秒目标，所以 `DEVELOPMENT_TEST_RESULT: FAIL`（这是验收目标未达，不是代码测试断言失败）。Astra 独立复审的最新状态为 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `CHANGES_REQUIRED`，原因是首帧目标未满足。该 2026-10-11 快照未产生候选测试 Tree：`CANDIDATE_TEST_ATTESTATION = NOT_CREATED`；不得给最终 `B_REVIEW: PASS`、`GATED_CANDIDATE_SHA` 或发布授权。逐项命令和退出码见第 5 节。

## 2. 基线、WIP 与产物身份

| 对象 | SHA / 状态 | 证据边界 |
| --- | --- | --- |
| `main` / `origin/main` | `8a901dd41e254419456c2b8a85e4a1f8e669f840`；Tree `208a6267d0f7dcdbd9352baec87eb671a7db9859`。 | 本轮起始基线。 |
| 候选分支 HEAD / upstream | `codex/issue-undo-noop-transform-history-v1`；`c0d3f8b5f5d6e3bdd2f998010f32e354da42ed29`；Tree `e2174c0ed47dcde4fe8aa68ae02dfee101d915f2`。候选领先 main 9 个既有提交。 | 仅表示已提交代码；本轮实现未提交。 |
| 候选工作树 | 后端、前端源码和测试有未提交 WIP；本轮禁止暂存，不建立 Git Tree 候选身份。 | 本地 source manifest 覆盖 211 个文件，SHA-256 `6D669233EB5989D641AC7E1A6468AD754B07693FEEF6A6513342199E01FB95CD`；Astra 逐项核对与当前源码匹配。不得生成 `tested_source_tree_sha` 等正式候选字段。 |
| 当前构建产物 | Docker 镜像 `sha256:e5324650f3f2ff3d227f40697d925f21d3d802d42dc2698584b553217c8ccec7`，构建时间 2026-10-11 10:25 CST。 | 容器内新编译 server SHA-256 `AFFF5577D3C10E9275E456E4936B7A4992EC2A30DBE3E5BB637ED54EEA5B7D20`；web 主 JS `index-DlLvvvlI.js` SHA-256 `01BE2B676742E0E6FE62961864E93ADB0B6FEDB239BCF1F3DC7A43AB9C1B6A35`。基础镜像 digest `53ff4614…` 仅提供 runtime layers，Docker build 将本轮编译的 server 和 dist 复制进镜像；不把基础层当作旧业务源码，也不形成 Git Tree 候选身份。 |
| 主目录 | `E:/Qin/ai/new_docket_cut` 开始时 clean。 | 本轮文档与实现操作在 `D:/Dev/new_docket_cut-issue-undo-noop-v1`。 |

`.ai/delivery-20261011/` 中的 RED/GREEN 日志是候选工作树本地证据，不能作为代码候选提交或远端可见性证明。CodeGraph 主目录索引已同步（205 个文件、3676 个节点、10663 条边）；经用户授权，候选 init/sync/status 已完成并在工具配置隔离后复核：219 个文件、3922 个节点、12582 条边，12.35 MB，状态 `uptodate`。首次在候选目录执行 `pwsh -NoProfile -Command 'codegraph sync .'` 时进程退出码为 0，但工具输出 `[ERR] CodeGraph not initialized in D:\Dev\new_docket_cut-issue-undo-noop-v1`，status 仍未初始化，不能记作通过；用户授权后完成 init/sync/status 并复核成功。最终日志位于忽略的 `.ai/delivery-20261011/codegraph-{init,sync-final,status-final}.log`。

Go 验证运行于候选 Windows 工作树，环境设置 `GOMAXPROCS=2`、`GOPROXY=off`；初次 race 构建因进程 PATH 中 DLL 搜索冲突失败，随后在临时修正进程 PATH 后定向 race 通过，未改系统配置。前端 Vitest 版本为 4.1.8。容器运行于 Docker Desktop `desktop-linux`，实际 FFmpeg 为 Debian amd64 `5.1.9-0+deb12u1`，导出使用 `libx264` 软件编码。主机生成合成素材使用 FFmpeg 8.1.1；该素材生成耗时不是 API 导出耗时，两种环境不可混为一组。主机指纹见忽略证据 `runtime/host-environment.json`：i5-13500H、12 核/16 逻辑线程、约 31.64 GiB RAM、Go 1.26.3、Node 24.13.1、Docker 29.8.0。首帧测量起点是点击项目进入编辑器，终点是编辑器初始可见时间轴中心约 3.108 秒处的首个匹配 RVFC；这不是保存位置或恢复位置。首次 722.1 ms 与 Go short 并行，排除。F3/F4/F5 浏览器证据均已采集，具体范围见下文。

## 3. 五项整改证据

| 项目 | 根因与兼容性边界 | RED 证据 | 当前 GREEN / 剩余验证 |
| --- | --- | --- | --- |
| F1 AI 字段校验 | 新计划生成和应用共用现有白名单/数值范围；非法字段使新计划整体 failed，不保存可应用的 `plan_json`。保留 tx/ty/scale/rotation 的既有有限数规则和历史 pending 的逐项 skip/207 行为。 | `backend-red.log`：brightness=2、unknown_field 和越界调色/fade 仍形成 pending；执行记录的 Go 测试进程退出码为 1。 | `f1-green.log` 和最新 Go targeted/稳定 Go short 全量通过；全量命令及日志见第 5 节。 |
| F2 显式音量 0 | 保存、复制、结构编辑与导出保留显式 0；只对旧快照中缺失的 volume 应用默认 1，新片段默认 1，speed 等其他缺省语义不变。 | `f2-red.log`：修正测试对 GET JSON 对象的解码后，PATCH 返回 `volume=1`，裸数组和 `SnapshotData` 缺失字段恢复为 0；执行记录退出码为 1。`export-volume-red.log`：volume=0 的 PCM RMS 为 `2844.964727`，退出码 1。 | `backend-targeted-final.log` 中的音量、旧快照与真实 FFmpeg sine 导出 PCM 回归退出码为 0；当前容器 API 的 volume=0/1 单次导出均通过音量、时长和规格断言。每种条件仅一个样本，不形成性能分位数。 |
| F3 去重终态通知 | 保留通用 `importTaskCurrent` 守卫；专用终态在任务锁与条件删除后发布一次 exists。项目删除、重链代次、取消和同 Source 任务替换必须阻止旧任务迟到通知。 | `backend-red.log`：真实 HTTP 重复导入后 `count=0 events=[]`；测试执行记录退出码为 1。 | 最新 Go targeted 的 9 个用例包括真实 HTTP 项目删除、受控 hash gate、Relink 代次、同 Source 任务替换和无迟到事件；Store/API/Media 包通过，退出码 0。受控浏览器证据显示 id=6 从 pending 收到一次 WebSocket `exists` 后，列表自行移除且没有手动刷新；Astra 已确认 UI 证据闭环。API/Store 定向 race 也通过，覆盖范围见第 5 节。 |
| F4 可见缩略图槽位 | 先算与扩展视口相交的原始 k 区间，再生成可见槽位；保留原索引、边界、尾槽中心钳制及源秒采样。 | `frontend-red.log`：旧算法 oracle 边界用例失败；长片段/高缩放仍生成 33,334 个槽位，目标应随视口宽度增长。首轮 404 空/不完整图像及 1280 桌面视口数据均不作为通过证据。 | 前端定向 314 项和全量 915 项通过。Node oracle 对照 n=31，120000 全段槽位先生成再过滤 p50/p95 `3.291/8.595 ms`，当前仅生成 8 个可见槽位 `0.0013/0.0029 ms`，集合一致。桌面 Chrome 155、390×844 DPR≈1 的合成长素材 Canvas 观察：119 个含 Canvas 操作的同步 `requestAnimationFrame` 回调 p50/p95/max `0.2/0.3/0.4 ms`，120 个帧间隔 p50/p95 `8.3/8.4 ms`，无 >50 ms long task。测试不含 React/GPU 整帧开销，也不是实体手机 P04 <16 ms 验收。 |
| F5 弱网媒体缓存门控 | 单指横移时只绘制已有内存媒体缓存，禁止新增缩略图/波形请求、代理换源和视频 seek；已有 in-flight 媒体请求可完成。小型编辑 JSON 元数据（如 keyframes）允许继续请求，不宣称所有 HTTP 为 0。contain/blur 保持媒体挂载，网络换档 metadata 绑定实际媒体 URL；松手补最新帧。 | `hotcache-red.log`（退出码 1，6.262 秒）复现同 clip 暂停 4 秒切换 720p/480p 后 `currentTime=0`，预期 4 秒。`frontend-red.log` 记录 F4/F5 首轮失败。 | `frontend-six-final.log` 定向集含 hotcache GREEN，共 6 文件/314 项；`frontend-full.log` 共 45 文件/915 项通过。Astra 已验收一组受控浏览器测试：CDP 网络延迟 600 ms、下载 192000、上传 64000 bytes/s，热缓存、鼠标模拟。held 期间无媒体事件、呈现帧或新增媒体请求，keyframes GET 与 transform PATCH 保留；松手后切换源并定位约 0.5 秒，pointerup 到匹配帧 52.6 ms。另行 4g/50↔3g/650 是 `NetworkInformation` 元数据覆盖，仅证明档位变化触发换源后仍定位至编辑器初始可见时间轴中线约 3.108 秒；不是 HTTP 弱网下载性能。浏览器 cancel 捕获返回 `captured:false`，取消/卸载由组件测试覆盖。 |

## 4. 修改文件与兼容性

| 范围 | 文件 | 关键行为和兼容性 |
| --- | --- | --- |
| F1 | `internal/llm/llm.go`、`internal/api/api.go`、`internal/timeline/transform_fields.go`、`internal/api/ai_plan_fields_test.go`。 | 共用字段校验；失败新计划不能部分落库，历史 pending 的 apply 行为不改变。 |
| F2 | `internal/api/api.go`、`internal/store/store.go`、`internal/media/export.go`、`internal/timeline/ops.go`；`internal/api/volume_zero_test.go`、`internal/store/volume_snapshot_test.go`、`internal/media/export_volume_test.go`。 | 显式 0 与缺省 1 分离；新建片段的 API 入口和数据库缺省为 1；旧快照缺失字段默认 1，不改变数据库 Schema。 |
| F3 | `internal/api/api.go`、`internal/store/store.go`；`internal/api/import_duplicate_test.go`、`internal/store/duplicate_import_terminal_test.go`。 | 条件删除、代次和任务身份检查后再发终态；不移除通用进度守卫或来源引用保护。 |
| F4 | `web/src/timelineMath.ts`、`web/src/Timeline.tsx`；`web/src/timelineMath.delivery.test.ts`、`web/src/Timeline.delivery.test.tsx`。 | 仅生成可见原始索引范围，不改变旧槽位采样语义。 |
| F5 | `web/src/EditorPage.tsx`、`web/src/Timeline.tsx`、`web/src/PreviewPlayer.tsx`、`web/src/useLowBandwidth.ts`；`web/src/EditorPage.test.tsx`、`web/src/Timeline.delivery.test.tsx`。 | 媒体缓存门控不阻止 keyframes 等小型 JSON 请求；网络变化只对实际源 URL 更新 metadata。 |
| 文档 | 本报告、五项计划、`docs/PROJECT-STATUS.md`。 | 正式记录当前状态、测试与边界；不改变产品需求或治理规则。 |

本轮最终工作树共 23 个业务文件变更，其中源码/测试 20 个、正式文档 3 个；本节按整改项列出了全部路径，实际状态快照见完成时的 `git status --short`。工具运行曾生成的 3 个 `.serena` 配置文件已保留并移动到忽略路径 `.ai/delivery-20261011/tooling/serena/`，不列为业务候选文件；忽略的 `.ai/` 证据目录也不计入 Git 文件。

## 5. 测试命令、结果与失败记录

本节日志均位于忽略目录 `.ai/delivery-20261011/`；带 `runtime/` 或 `browser/` 前缀的路径相对该目录，其他文件名也相对该目录。整合后的命令、退出码、耗时和日志索引为 `commands-results.json`；日志保留在本机，不进入 Git。

| 命令/测试组 | 退出码与耗时 | 结果与日志 |
| --- | --- | --- |
| F1/F3 首轮 Go RED | 进程退出码 1（来自执行记录；日志含 `go test -x` 的测试二进制 trace）。 | `.ai/delivery-20261011/backend-red.log`；F1 非法字段仍 pending，F3 HTTP exists 为 0。F2 测试当时把 JSON 对象按数组解析，不作为音量根因证据。 |
| F2 Store/API RED | 进程退出码 1（来自执行记录；完整外层命令未保留）。 | `f2-red.log`；修正 GET 响应解码后仍证实显式音量 0 被改为 1、快照缺字段回退缺失。 |
| F2 实际 FFmpeg RED | `EXIT_CODE=1`，`6.083` 秒。 | `export-volume-red.log`；真实 FFmpeg 导出后 PCM RMS `2844.964727`，零音量仍有声音。 |
| F1 GREEN | `EXIT_CODE=0`；耗时日志未保存。 | `f1-green.log`；`internal/api`、`internal/llm`、`internal/timeline` 相关用例通过。 |
| F4/F5 首轮前端 RED | 测试摘要 6 failed；进程退出码未写入日志。 | `frontend-red.log`；保留失败断言和调用路径。 |
| F5 hotcache RED | `EXIT_CODE=1`，`6.262` 秒。 | `hotcache-red.log`；metadata 已就绪但事件已发完时，切换 720p/480p 后 `currentTime=0`、预期 4。 |
| Go targeted GREEN | `EXIT_CODE=0`，`17.52` 秒。 | `backend-targeted-final.log`；api/store/media 9 个用例通过，覆盖音量、导出 PCM、HTTP duplicate、DELETE、Relink 代次、取消/迟到通知及任务替换。 |
| F3 受控浏览器 UI 观察 | 外层执行命令与退出码未保留；Astra 独立确认该 UI 证据闭环。 | `browser/duplicate-http202.json` 的 id=6/status=pending；限容器到 0.1 CPU 扩大竞态窗口后，DOM 从 184931.1 ms 的两条 ready 加 pending 到 205842.7 ms 仅剩原两条 ready；网络 sequence 297 收到一次 WebSocket `exists` id=6，sequence 298 GET sources，无手动刷新。见 `browser/duplicate-throttled-dom.json`、`browser/duplicate-throttled-network.json` 及 pending/complete PNG。 |
| F4 Canvas/槽位浏览器观察 | 外层 harness 命令与退出码未保留；结果 JSON 记录 120 个帧间隔和 119 个含 Canvas 操作的同步 rAF 回调。 | `browser/f4-canvas-images-mobile-result.json` 与对应 PNG；Chrome 155 桌面窗口模拟 390×844 视口，合成一小时元数据和重复彩条/波形图。早期 404/不完整图像和 1280 桌面组均不用于最终结论。纯函数对照见 `browser/pure-benchmark.json`。 |
| F5 受控弱网 held/released 浏览器观察 | 单组 held→released 观察；CDP `Network.emulateNetworkConditions` 设置 latency 600 ms、download 192000、upload 64000 bytes/s；缓存热，鼠标指针模拟。 | held 期间没有媒体事件、呈现帧或新增媒体请求；keyframes GET 与 transform PATCH 保留。松手后源切至 clip5 并定位约 0.5 秒，pointerup 到匹配帧 52.6 ms。见 `browser/f5-held.json`、`browser/f5-held-network.json`、`browser/f5-released.json`、`browser/f5-environment.json`。此为受控弱网功能观察，不代表真实手机或冷缓存性能。 |
| F5 连接元数据及播放观察 | 另外覆盖 `NetworkInformation` 元数据，从 4g/50 改为 3g/650；HTTP 节流不在该组使用。 | `browser/network-profile-strong.json`、`browser/network-profile-weak-hotcache.json`：热缓存暂停视频 720p→480p 换档后仍定位到 3.108 秒并呈现匹配帧。`browser/normal-playback.json` 记录 8 个 RVFC，只证明播放推进；前两个 RVFC 间隔约 300 ms，不能据此称播放流畅或没有掉帧。 |
| Go short 全量初测 | `EXIT_CODE=0`，`151.51` 秒。 | `backend-short.log`；执行期间补入后端测试，保留为历史过程，不作为最终稳定源码结果。 |
| `go vet` / `staticcheck` | 均 `EXIT_CODE=0`；分别 `78.73` 秒、`42.61` 秒。 | `backend-vet.log`、`backend-staticcheck.log`；Go 全仓静态检查通过。 |
| 前端定向 GREEN | `EXIT_CODE=0`，外层 `35.75` 秒；6 个测试文件 / 314 项通过。 | `frontend-six-final.log`；包括 hotcache GREEN。 |
| 前端全量 | `EXIT_CODE=0`，`134.00` 秒；45 个测试文件 / 915 项通过。 | `frontend-full.log`；Canvas/Media `Not implemented` 提示没有导致失败。 |
| TypeScript 构建 | `EXIT_CODE=0`，`18.51` 秒。 | `frontend-tsc-final.log`；`npx.cmd --no-install tsc -b --pretty false`。 |
| 前端生产构建 | `EXIT_CODE=0`，外层 `7.47` 秒；Vite 内部 461 ms。 | `frontend-build.log`；dist 主 JS 337.28 kB（gzip 102.35 kB）。 |
| Windows race 初次尝试 | Go 进程 `EXIT_CODE=1`、`206.81` 秒；`cgo.exe` 子进程退出码 2。 | `backend-race.log`；进程 PATH 中 IDMVSSTD 的 libwinpthread DLL 抢先加载，导致 MSYS2 `cc1.exe` 报 `0xC0000139`，race 测试未执行。这是构建环境问题，不是测试失败。 |
| Windows 定向 race 重试 | `EXIT_CODE=0`，`45.88` 秒；API 8.708 秒、Store 2.361 秒。 | `backend-race-fixed-path.log`；只在本次 PowerShell 进程临时前置 `D:/msys64/ucrt64/bin`，finally 恢复 PATH；API/Store 命令列出的定向用例通过，不代表全仓 race。 |
| 稳定源码 Go short 重跑 | `EXIT_CODE=0`，`144.64` 秒。 | `go test -p 1 -tags test ./... -short -count=1 -timeout 300s`；`backend-short-final.log`。这是最终定向测试加入后的稳定重跑。 |
| Docker 首轮构建 | `EXIT_CODE=1`。 | BuildKit 将基础镜像 digest 形式交给 DaoCloud mirror 解析，返回 HTTP 403 allowlist；`runtime/build-runtime-run.log` 保留失败。 |
| Docker 候选构建重试 | `EXIT_CODE=0`，`15.72` 秒。 | `.ai/delivery-20261011/runtime/build-runtime.ps1`；改为本机标签 `new_docket_cut:candidate-c0d3f8b5` 并校验其 digest 后生成当前镜像，日志 `runtime/build-runtime-run-2.log`，身份见第 2 节。 |
| Docker 容器准备 | `EXIT_CODE=0`，`86.77` 秒。 | 在 runtime 目录执行 `python verify-runtime.py prepare`；`runtime/prepare.log`，当前候选服务、测试项目和合成媒体准备完成。 |
| Docker API 导出 volume=0/1 | `EXIT_CODE=0`，`175.97` 秒；volume=0 `88.73` 秒、volume=1 `84.62` 秒。 | 在 runtime 目录执行 `python verify-runtime.py export`；`runtime/export.log` 和 `runtime/export-results.json`。两个 60 秒/1080p H.264/AAC 导出均满足时长、尺寸、帧率和音量断言。每种设置 n=1，不计算 p50/p95，不代表 NAS/QSV 吞吐。 |

已保存的完整 GREEN 命令如下。race 重试仅在当前 PowerShell 进程临时调整 PATH 并在 `finally` 中恢复；不修改系统配置。首轮 RED 的外层命令若未进入日志，报告保留执行结果中的退出码并明确标注未记录，不从 `go test -x` 的测试二进制 trace 推断完整调用。

```powershell
go test -p 1 -tags test ./internal/api ./internal/llm ./internal/timeline -short -run "GenerateAIPlanTransformFields|ApplyAIPlan|TransformField|ValidatePlanOutput" -count=1 -timeout 90s
go test -p 1 -tags test ./internal/store ./internal/api ./internal/media -run 'TestSnapshotVolumeMissingAndExplicitZero|TestVolumeZeroSurvivesEditingAndCopy|TestDeleteDuplicateSourceIfCurrentGuards|TestDeleteDuplicateSourceAndRelinkOrder|TestDuplicateImportHTTPPublishesExists|TestCompleteDuplicateImportCancelAndLateEvent|TestDuplicateImportHTTPNoLateExistsAfterDeleteOrReplacement|TestDuplicateImportTaskReplacementKeepsNewTask|TestExportVolumeZeroRealAudio' -count=1 -timeout 180s
go test -p 1 -tags test ./... -short -count=1 -timeout 300s
go vet -p 1 -tags test ./...
staticcheck -tags test ./...
go test -race -p 1 -tags test ./internal/api ./internal/store -run 'TestDuplicateImportHTTPPublishesExists|TestCompleteDuplicateImportCancelAndLateEvent|TestDuplicateImportHTTPNoLateExistsAfterDeleteOrReplacement|TestDuplicateImportTaskReplacementKeepsNewTask|TestDeleteDuplicateSourceAndRelinkOrder|TestVolumeZeroSurvivesEditingAndCopy' -count=1 -timeout 240s
npx.cmd --no-install vitest run src/timelineMath.delivery.test.ts src/Timeline.delivery.test.tsx src/timelineMath.test.ts src/Timeline.test.tsx src/PreviewPlayer.test.tsx src/EditorPage.test.tsx --pool=threads --maxWorkers=1
npx.cmd --no-install vitest run --pool=threads --maxWorkers=1
npx.cmd --no-install tsc -b --pretty false
npm.cmd run build
```

“RED”日志是测试在修复前按预期失败的证据，不能混作当前测试失败。代码测试、静态检查和定向 race 均通过；由于 P-03 首帧性能目标未满足，最终 `DEVELOPMENT_TEST_RESULT: FAIL`。这不是代码断言失败，也不代替候选测试 attestation。

## 6. 性能样本与环境边界

| 指标 | 测量边界 | 样本与分位数 | 当前状态 |
| --- | --- | --- | --- |
| P-03 首帧显示延迟 | 关闭 HTTP 缓存、bypass service worker 后，从点击项目进入编辑器，到初始可见时间轴中心约 3.108 秒处的首个视频 RVFC；该时间不是保存位置或恢复位置，也不是系统冷启动或从 0 秒播放。Chrome 155，前台 visible/focus，无重负载，代理源 480p；DevTools HTTP 无节流，连接 API 显示 3g/rtt=550，不据此称真实弱网。 | n=5，nearest-rank p50 `866.73 ms`、p95 `1254.862 ms`（n=5 时 p95 为最大样本）；原序列 `1254.862/1165.70/866.73/489.70/510.00 ms`。首个并发初测 `722.1 ms` 与 Go short 并行，排除。 | 2/5 超过 1 秒目标，验收目标未满足；样本小，p95 仅作描述。旧 286 ms 仅为 HTTP 抽帧，不含 seek、解码和显示，已退休。原始数据：`browser/first-frame-measurement.js`、`browser/first-frame-stable-samples.json`、`browser/first-frame-stable-network.json`。 |
| 中线目标帧呈现延迟 | 首次单指 move 到匹配目标帧 RVFC；另计 pointer up 到匹配帧；缓存热、480p、鼠标单指针。DevTools HTTP 无节流；该组观测的 `navigator.connection` 为 3g/rtt=550，不据此声称真实弱网。 | 两项均 n=10；nearest-rank move→frame p50/p95 `54.4/279.3 ms`，pointerup→frame `21.1/234.7 ms`。 | 桌面自动化鼠标结果，不等于真实触控或受控弱网。旧 jsdom `0.05 ms` 不代表真实浏览器。原始数据：`browser/p03-warm-midline-samples.json`。 |
| F4 长素材高缩放 | Chrome 155，桌面窗口/390×844 DPR≈1 视口，visible/focus；一小时合成媒体元数据与重复受控彩条 strip/waveform；记录可见槽位、含 Canvas 操作的同步 rAF 回调和帧间隔。 | n=119 个同步 rAF 回调，p50/p95/max `0.2/0.3/0.4 ms`；120 个帧间隔 p50/p95 `8.3/8.4 ms`；0 个 >50 ms long task；可见槽位 8。纯函数 n=31：旧全量 120000 槽位后过滤 p50/p95 `3.291/8.595 ms`，新算法 8 槽位 p50/p95 `0.0013/0.0029 ms`。 | oracle 集合一致；桌面 Canvas 观察不含 React/GPU 整帧开销，也不是实体手机 P04 <16 ms 验收。首轮 404 空/不完整图像和 1280 桌面组均排除。原始数据：`browser/f4-canvas-images-mobile-result.json`、`browser/pure-benchmark.json`。 |
| F5 弱网拖动 | Chrome 155 桌面 390×844，鼠标模拟；热缩略图、波形与代理缓存；CDP 网络仿真延迟 600 ms、下载 192000、上传 64000 bytes/s。 | 一组 held→released 观察；held 期间媒体事件/呈现帧/新增媒体请求均 0，允许 keyframes GET 与 transform PATCH；释放切至 clip5、定位约 0.5 秒，pointerup→匹配帧 52.6 ms。 | Astra 确认受控弱网、热缓存条件下的跨源冻结/释放范围通过；这不是冷缓存、实体触控或分位数性能结果。`NetworkInformation` 4g/50↔3g/650 独立覆盖仅验证 metadata 档位换源后的 3.108 秒热缓存定位。取消捕获在浏览器未证实（`captured:false`），取消/卸载由组件测试覆盖；播放测试只证明有播放进度，不能推断无掉帧。 |
| 1080p 导出 | 当前候选 Docker API 从请求到终态；同一 60 秒合成输入分别设 volume=0/1，检查 H.264/AAC、1920×1080、30 fps、duration 与解码音量。 | n=2，但每种音量各测 1 次：volume=0 为 88.734 秒，volume=1 为 84.616 秒；不同音量条件不用于计算分位数。 | 两个输出均为 60 秒 1080p H.264/AAC；volume=0 PCM mean `-91.0 dB`，volume=1 mean `-21.1 dB`、max `-16.5 dB`。这是受控本地容器观察，不代表 NAS 或 QSV 吞吐；旧 58 秒 `testsrc + noise` 已退休。 |

合成素材、桌面 Chromium、软件编码、实体手机、NAS 与 QSV 必须分别标注。任何旧构建产物或历史运行时都不能充当当前源码 WIP 的验证。

## 7. 独立审核、整改和本地审核资格

- 计划冻结：`X-20261011-FIVE-BLOCKERS-V2`；计划 V9 记录执行证据、F5 受控弱网验证、race 重试与首帧目标未达情况，不改变冻结核心范围或授权边界。
- Astra 首轮代码复审：`CHANGES_REQUIRED`，指出 contain/blur 媒体挂载、metadata 实际 URL 绑定和 F3 真实 HTTP 删除/同源任务替换迟到事件测试。实现上下文已补对应改动；二轮认为前三项的源码/测试设计问题已闭合，实际运行证据待测。
- Astra 第二轮为 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY`、`CHANGES_REQUIRED`：三项先前源码/测试设计 finding 已闭合；热缓存边界在 `hotcache-red.log` 中复现（同 clip 暂停 4 秒，仅切换 720p/480p，`sourceChanged=true`、`readyState=1`、`currentTime=0`）。实现已改为 metadata ready 时立即定位、未就绪时监听后续事件。Astra 后续复审未发现新的确定源码缺陷；hotcache GREEN 已由前端定向测试覆盖，最终行为证据见 F5 测量记录。
- F3 浏览器链路：HTTP 导入返回 id=6/status=pending（`browser/duplicate-http202.json`）；在隔离测试容器将 CPU 限制到 0.1 以扩大竞态窗口后，DOM 从两条 ready 加 pending（184931.1 ms）变化为仅两条原 ready（205842.7 ms）；网络序列 297 收到一次 WebSocket `exists` id=6，序列 298 发起 GET sources，无手动刷新。证据为 `browser/duplicate-throttled-dom.json`、`browser/duplicate-throttled-network.json` 及 pending/complete PNG；Astra 确认该 UI 证据闭环。CPU 限制只用于竞态观察，不作为正常性能样本；探测期间出现三次 `probe-file` 400，保留记录并排除出正常行为/性能结论。测试后容器已恢复 2 CPU/4 GiB。
- Astra 已检查本轮最终浏览器、Docker、Go race 与身份核验数据。F3 UI 链路、F4 桌面 Canvas/槽位观察、F5 受控 600 ms 网络拖动与连接元数据换档均在各自范围内闭环；五项源码 finding 已关闭。最终 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` 为 `CHANGES_REQUIRED`，原因是首帧目标 n=5 有 2 次超过 1 秒。播放观察只证明取得 8 个 RVFC，前两帧间隔约 300 ms，不构成流畅播放或无掉帧结论。
- 本轮禁止暂存，故 `CANDIDATE_TEST_ATTESTATION = NOT_CREATED`；没有 reviewed index Tree、Local B staged snapshot、commit binding 或 remote binding。不得输出最终 `B_REVIEW: PASS`、`GATED_CANDIDATE_SHA`、RC 或发布资格。

## 8. 外部验收限制

| 项目 | 本地证据 | 结论 |
| --- | --- | --- |
| Docker 容器构建首轮 | BuildKit 解析本地 runtime 基础镜像 digest 时尝试访问 DaoCloud mirror，返回 HTTP 403 allowlist。 | 原始失败保留于 `build-runtime-run.log`；只是镜像解析方式失败。 |
| 当前候选 Docker 镜像/API 导出 | 换用本地标签 `new_docket_cut:candidate-c0d3f8b5` 后构建成功，镜像 digest 与新编译 server、dist 摘要见第 2 节。容器 prepare 退出码 0；volume=0 和 volume=1 两次导出均到达 done，退出码 0，规格与音量检查通过。 | 受控 Docker Desktop Linux 环境下的候选容器验证通过；两次导出样本不足以给稳定分位数，且不代表真实 NAS、手机或生产环境。 |
| 受控浏览器 | Chrome 155 中 F3 pending 项自动消失、n=5 首帧、n=10 中线、F4 Canvas/槽位、F5 600 ms HTTP 节流 held/released 及独立 NetworkInformation 元数据换档已留存；部分 harness 外层命令和退出码未保留。临时 0.1 CPU 用于扩大 F3 竞态窗口，期间三次 `probe-file` 返回 400；探测后容器恢复 2 CPU/4 GiB。另有 F4 首次图像 404 不完整和取消捕获 `captured:false`。 | 首帧样本有 2/5 超过 1 秒目标；0.1 CPU、404 和捕获失败不作为通过证据。F4/F5 为桌面自动化和合成缓存场景，不等同实体手机触控、冷缓存或真实 NAS。F5 浏览器 cancel 未证实，取消/卸载仅有组件测试；F5 网络门控在受控弱网和热缓存范围内已通过。 |
| 真实 NAS/fnOS/SMB | 无本轮授权的真实 NAS 写入和业务账号证据。 | 外部阻断；不得运行真实破坏性写入。 |
| 可信生产 HTTPS | 真实 CA/主机配置未提供。 | 外部阻断；受控 HTTPS 不等同生产 HTTPS。 |
| 实体设备与签名 | 实体设备触控、鸿蒙、release keystore 和签名包未提供。 | 外部阻断；本地测试不能替代。 |
| NAS/QSV | 真实 NAS 和 QSV 编码器执行证据未提供。 | 外部阻断；桌面软件编码不能替代。 |

## 9. 修改文件与任务停止点

本报告原始记录的文档修改限于五项计划、项目状态与本报告。工具生成的 3 个 `.serena` 配置文件已移至忽略路径 `.ai/delivery-20261011/tooling/serena/` 并保留，不属于业务 WIP 或候选文件。原最终身份核验 `runtime/final-identity-check.json` 显示 211 项源码摘要 0 漂移、46 项 dist 摘要 0 漂移、server 摘要匹配当时运行镜像；Docker 测试容器和临时浏览器 harness 已停止，证据数据保留。原报告形成时没有 Git 发布授权；2026-10-13 F1 V2 当前授权与停止门见第 10 节。

文档检查：仓库 Markdownlint 命令退出码 0，检查 360 个文件、0 个问题；三份本轮文档均通过严格 UTF-8 解码，修订历史各不超过 10 条。基础本地链接扫描覆盖 361 个 Markdown 文件和 425 个本地链接目标；本轮三份文档无缺失目标，全仓其余 46 个未解析目标均来自其他既有文档（历史审核引用、外部项目路径或 UUID/pseudo-path）。该扫描只检查行内链接的文件目标，不检查锚点；没有修改这些无关历史引用。

## 10. F1 V2 当前开发反馈（2026-10-13）

当前冻结为 `F1-WEB-A01-A02-20261013-V2`，基线分支 `codex/issue-undo-noop-transform-history-v1`、HEAD/upstream `6dff4e1932681875ca794aba021470f2c20dad60`、Tree `92269b6643e3b27747515547740d10e0c0b8aa1d`。生产源码仅为 `internal/llm/llm.go`、`internal/api/api.go`；新增测试仅为 `internal/llm/plan_json_boundary_test.go`、`internal/api/ai_plan_json_boundary_test.go`、`internal/api/ai_plan_partial_apply_test.go`。这五项均为未提交 WIP，HEAD 没有对应候选 Tree。

实现以私有 JSON wire 保留数值字段原文并复用 `encoding/json` 对大小写键和重复 `fields` 对象的合并行为；校验最终消费值后直接构造 `PlanOutput`。显式 `ClipIndex=0`、历史 apply 兼容、净变更才写历史及既有 207/skip 行为保持。两组开发命令都退出码 0：定向 GREEN 耗时 56.181 秒，相邻 GREEN 耗时 37.105 秒；记录为 `.ai/ai-plan-web-fixes-20261013/green-v2-targeted.json`、`green-v2-adjacent.json` 和对应日志。相邻短模式跳过 `TestGenerateAIPlanTimeout`。这些仅证明以该 HEAD 为基线的当前 WIP 开发反馈，不证明 HEAD Tree，也不能作为候选测试 attestation。

Astra 只读检查源码、测试和 runner，输出 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `PASS_WITHOUT_BINDING`。`CANDIDATE_TEST_ATTESTATION = NOT_CREATED`；新镜像真实导入、新首帧样本、最终候选 Astra 复审、commit/push 和最新 Pro 全量复审均为 `NOT_RUN`。V1 REDv4 中“数字 null 后被后续合法标量覆盖仍应失败”的预期已因 V2 最终消费值语义作废；有效 RED 依据限于大写 `Fields` 中数值 `null` 残留拒绝和错误拒绝合法大小写/重复键输入，V2 顺序组未单独形成 RED。旧 `6dff4e19` 的 Pro 回复虽在 Cloudflare 恢复后完整到达，但晚于原定 30 分钟观察期限且原始覆盖未全读，只作 advisory，不能替代最新候选的全量审核。

用户已明确恢复当前执行顺序：精确暂存并固定 Tree → 隔离环境测试同一 Tree → 新镜像真实导入 → 同条件首帧测量 → Astra 对同一候选和证据最终复审 → commit/push → 最新 Pro 全量远端复审。该授权覆盖此前审核后提交/禁止 Git 的旧边界；不授权 merge 或发布。所有新测试、镜像、性能与网页结论必须绑定同一新候选，不得沿用本报告旧 SHA 的历史结果。
