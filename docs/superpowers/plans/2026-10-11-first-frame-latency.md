# P-03 首帧延迟专项整改计划

**修订历史:**

- V1 (2026-10-11): 建立代理 MP4 索引布局的最小整改方案与初步测量输入。
- V2 (2026-10-11): 记录独立方案审核结论并冻结实施范围，补齐固定交替样本、单视频目标帧和代理规格验证条件。
- V3 (2026-10-11): 记录已完成的预期失败证据和最小源码改动状态，明确后续验证仍在进行。
- V4 (2026-10-11): 补齐代理集成测试白名单，明确临时产物、后续文档收尾及浏览器网络时序证据边界。
- V5 (2026-10-13): 记录本轮新镜像验证、修正 CSS contain 和测量用语、补充审核更正与真实采样边界；用户已授权在候选测试和最终独立绑定通过后按白名单连续交付。
- V6 (2026-10-13): 明确先按白名单精确暂存并固定 Tree，再隔离测试和同 Tree 独立复审；区分 V2 正式采样前中止的 attempt 1。

## 1. 审议状态、范围与基线

```text
PLAN_REVIEW_STATUS: PASS
PLAN_REVIEWER: independent /root/first_frame_astra
PLAN_REVIEW_SCOPE: plan feasibility only
LOCAL_B_PRELIMINARY_REVIEW: ADVISORY
LOCAL_B_PRELIMINARY_REVIEW_STATUS: PASS_WITHOUT_BINDING
A_PROVIDER: LOCAL_CODEX_A
B_PROVIDER: LOCAL_CODEX_B
FINAL_TECHNICAL_DECISION: IMPLEMENT
FREEZE_REFERENCE: X-FIRST-FRAME-20261011-V1
RESOLVED_WORK_MODE: 连续工作模式（用户于 2026-10-13 明确授权）
GOVERNANCE_SOURCE_BRANCH: main
CANDIDATE_TEST_ATTESTATION: NOT_CREATED
```

独立方案审核已通过，仅确认计划可实施；它不是最终代码审核，不生成候选绑定。用户于 2026-10-13 授权在当前冻结范围内连续交付，并在精确候选测试及同 Tree 最终独立审核通过后提交、推送和完成网页最新 Pro 审核。该新授权替代此前本计划中的“审核后提交/禁止 Git”边界；Freeze 核心与候选白名单不变。

冻结后的代码候选文件白名单为：

- `docs/superpowers/plans/2026-10-11-first-frame-latency.md`
- `internal/media/ffmpeg.go`
- `internal/media/ffmpeg_test.go`
- `internal/media/ffmpeg_proxy_integration_test.go`

测试运行产生的临时产物和日志只能写入被忽略的 `.ai/first-frame-20261011/` 新文件；测试源码属于上述跟踪文件白名单，不受临时产物目录限制。不得覆盖既有基线证据。此前 23 项未提交 WIP 必须保留，并与首帧范围按根代理最终白名单共同交付。
若实现需要触及代码候选白名单以外的跟踪文件，先停止并重新审核范围。候选内容须先按白名单精确暂存并固定 Tree，再在隔离环境测试该 Tree 并完成同 Tree 独立复审；两项门禁均通过后，才可 commit 和 push。

最终证据形成后，允许按证据完成以下文档收尾：

- 新建 `docs/reports/2026-10-11-first-frame-latency-report.md`；
- 更新 `docs/PROJECT-STATUS.md`；
- 仅更正既有首帧专项旧报告和旧计划中把约 3.108 秒称为“保存位置”的表述，改为编辑器初始可见时间轴中线。

以上报告与状态更新须等待根代理提供本轮最终证据。

本轮启动事实基线为 `main` `8a901dd41e254419456c2b8a85e4a1f8e669f840`，候选分支 `codex/issue-undo-noop-transform-history-v1` 的 HEAD 为 `c0d3f8b5f5d6e3bdd2f998010f32e354da42ed29`。这些是 10 月 11 日启动快照，不代表本轮最终候选身份。报告形成时尚未建立候选 Tree，`CANDIDATE_TEST_ATTESTATION` 为 `NOT_CREATED`。

## 2. 问题范围与事实

产品需求 [P-03](../specs/2026-06-01-mobile-video-editor-requirements.md) 要求“代理首帧 < 1s”。此前 Chrome 155 首帧样本 n=5 的最近秩 p50/p95 为 866.73/1254.862 ms，2/5 超过 1 秒。这是有效的超时观察，但不能证明超时稳定复现或根因唯一。

旧镜像重新测得 n=20，耗时范围 177.2–316.0 ms，最近秩 p50/p95 为 226.6/266.8 ms，max 316.0 ms，20/20 小于 1 秒。首次详细诊断为 468.9 ms。较早的 2/5 超时在这组复测中没有重现，所以不得把 `moov` 位置写成唯一根因，也不得把环境回暖归因于拟议修改。原始材料位于忽略目录 `.ai/first-frame-20261011/`：`baseline-samples.json`、`baseline-network.json`、`baseline-mp4-atoms.json` 和 `baseline-diagnostic-1.json`。

旧代理 MP4 顶层 atom 顺序为 `ftyp → free → mdat → moov`。480p 文件大小 6,999,364 字节，`moov` 从偏移 6,935,560 开始；720p 文件大小 12,271,345 字节，`moov` 从偏移 12,204,777 开始。浏览器 Range 记录曾观察到请求文件开头、接近尾部的索引区域和后续媒体数据，范围包括 `bytes=0-`、`bytes=6914048-` 和 `bytes=32768-`。这证明旧输出存在尾置索引布局，但没有证明它导致所有首帧超时。

代理参数由 `internal/media/ffmpeg.go` 的 `ProxyVariantArgs` 统一生成，API 导入流程会为 720p 和 480p 调用此函数。计划只调整这一生成参数；`internal/media/export.go` 已有独立的 `-movflags +faststart`，本次不改导出路径。现有 `internal/media/ffmpeg_test.go` 的 `TestProxyVariantArgs` 覆盖 720p、480p 和 HDR 参数。

FFmpeg 官方 [MOV/MP4 格式说明](https://ffmpeg.org/ffmpeg-formats.html#mov_002c-mp4_002c-ismv)指出，索引通常写在文件末尾；`+faststart` 会通过第二遍处理把 `moov` 移到文件开头，可能增加处理时间，并且不适用于分片输出。项目代理使用普通 MP4；实际输出布局、额外生成时间和音视频正确性都须用真实 FFmpeg 验证。

此前把约 3.108 秒称为“保存目标”不准确。编辑器初始 `scrollSec=0`；390×844 浏览器下时间线宽度约 373 px、密度为 60 px/s，因此默认中线时间为 `timelineWidthPx / (2 * pxPerSecond)`，约 3.108 秒。该计算不依赖帧率；30 fps 只用于目标帧容差。这里没有从持久化状态恢复播放位置。准确测量名称为“点击项目进入编辑器，到默认中线约 3.108 秒处首个匹配 RVFC”。

## 3. 最小实施方案

先扩展 `TestProxyVariantArgs` 并保存 RED，再只在 `ProxyVariantArgs` 的 MP4 输出参数中为 720p 和 480p 加入 `-movflags +faststart`，随后保存 GREEN。真实 MP4 输出的 box 布局与解码回归放在 `internal/media/ffmpeg_proxy_integration_test.go`。
保留现有编码器、分辨率、帧率、码率、HDR 滤镜、文件命名、API、Range 响应和导出参数，不改前端加载、缓存、预取或时间线架构。

必须保留现有代理生成契约：720p 是必需代理，480p 是可选代理；两次 FFmpeg `Run` 仍按现有方式同步等待；不得改变失败处理、状态机或返回语义。性能样本只有在本次合成素材的 720p 和 480p 均完整生成并通过检查时才有效。若 480p 失败，按既有可选档策略处理，但不能把该次双档性能采样记为通过。

本改动只作用于之后新生成的代理。既有代理不自动重写、不批量迁移；测试使用旧/新镜像的独立数据副本和相同字节的合成输入，避免同一 Source 去重跳过代理生成，也避免新输出覆盖旧对照或真实媒体。

## 4. 实施后的验证方案

### 4.1 参数、真实媒体与 API 生成

- 先更新参数测试并运行 RED，确认 720p、480p 和 HDR 变体缺少 `-movflags +faststart` 时会失败；实现后再运行同一测试取得 GREEN。每个命令记录完整参数、退出码、耗时与日志路径。
- 在 `internal/media/ffmpeg_proxy_integration_test.go` 中使用 Go 标准库解析 MP4 顶层 box 边界，不增加依赖或生产解析器。检查声明长度与文件边界一致，并分别断言真实 FFmpeg 生成的 720p、480p 输出中 `moov` 位于 `mdat` 前。
- 合成输入应含可辨识视频帧和非静音音轨。对两档分别验证实际输出分辨率、帧率和音视频流，完整解码，并在约 3.108333 秒处 seek 后继续解码；验证音轨可解码且信号不是静音。不得只以参数列表或 `ffprobe` 能读头部作为完整回归通过。
- 若执行环境没有可用 FFmpeg/编码器，真实文件回归记为“未运行”，不能以 Mock 或参数测试替代真实输出 PASS；该项未完成前不得宣称真实代理布局与兼容性已验证。
- 用本轮新镜像的真实 API 导入相同 SHA-256 的合成输入，使用独立、干净的数据副本确保代理确实重新生成。确认两档均成功并通过上述检查；记录镜像完整 ID、源和两档代理 SHA-256、文件大小、atom 偏移、FFmpeg 版本，以及 API 对每档代理的实际生成耗时。第二遍重排增加的 I/O 成本由 API 生成耗时和代理大小呈现；若没有直接 I/O 计数，不声称已测得字节级额外 I/O。

### 4.2 固定条件的浏览器样本

预定方案包含旧镜像 20、新镜像 20 与固定顺序 `ABBA` 五轮 20 次。实际证据的日期需分开标记：旧镜像 n=20 是 10 月 11 日跨日历史基线；10 月 13 日仅执行新镜像连续 20 次及旧/新 ABBA 五轮 20 次。不得把两日数据表述成同日各 20 次对照，也不得根据观测追加、改序或删样。每个镜像使用隔离容器 2 CPU / 4 GiB；测试串行进行。记录镜像完整 ID、源素材和两档代理摘要。

浏览器固定为 Chrome 155、390×844、前台且可见/聚焦；产品 contain 几何由 `previewGeometry/fitScale` 等比居中实现，video CSS `object-fit` 实际为 `fill`。关闭 HTTP 缓存并绕过 service worker，HTTP 不节流。前后使用同一个 `navigator.connection` 对象并将其 `effectiveType/rtt` 元数据固定为 `3g/550`；这是连接提示元数据覆盖，不是真实 3G，也不施加 HTTP 延迟。不得预热媒体或主动预取；记录无法控制的操作系统文件缓存限制。

每个样本必须确认页面中恰有一个用于本次采样的视频元素，且该元素 `currentSrc` 与本次 480p 代理的实际 URL 匹配；仅接受此元素的 `requestVideoFrameCallback`。计时从项目列表点击开始，到该元素 `mediaTime` 命中中线目标约 3.108333 秒 ± 一帧（`1/30 + 0.001` 秒）的首个前台 RVFC 结束。背景视频、poster、其他视频元素和 0 秒帧均不算命中；不满足视频身份或目标时间条件的样本标为无效，说明原因，不能改用其他帧补值。

每次记录项目点击、video 挂载、`currentTime` 写入、`loadedmetadata`、seek、匹配视频的 RVFC、Range 请求/响应及容器/浏览器条件。Range 分析要区分读取 `moov` 索引与读取目标媒体数据；验收不要求 HTTP Range 全为零，也不把目标媒体的中间偏移读取误判成索引尾读。沿用 `.ai/first-frame-20261011/measure-first-frame.js` 的诊断字段，确保只绑定本次匹配视频。

逐项保存连续旧 20、新 20 和固定 ABBA 20 次的完整样本。各组报告样本数、全部原始耗时、最近秩 p50/p95、max、`>1000 ms` 数量；同时列出每次 Range 起始偏移、206 `Content-Range`、CDP `responseReceived` 的响应头到达时刻（仅作 TTFB 近似，不代表精确首字节到达时刻）与匹配帧时刻。ABBA 每轮分别列出旧/新观测及差值，不能将顺序实验表述成随机盲测。

### 4.3 验收判定

将结构、媒体正确性、当前延迟和因果归因分开记录：

1. **结构缺陷修复：** 两档真实 API 新输出均满足 `moov < mdat`，box 边界有效，目标时间 seek 后音视频完整解码；网络记录中不再出现为读取尾置 `moov` 索引而发出的尾部请求。目标媒体本身所需的 Range 请求允许存在。
2. **当前采样目标：** 新镜像连续 20 个有效样本均需小于 1000 ms 才可记本组达到目标；无效样本必须说明原因并按既定样本方案处理，不因结果追加观测。报告 p50、最近秩 p95、max 和超时数，不能只报 p95 掩盖 max。
3. **旧新比较与归因：** 保留 10 月 11 日旧镜像 n=20（p50 226.6 ms、p95 266.8 ms、max 316.0 ms、0 次超时）与先前 n=5（2 次超时）的历史反例。10 月 13 日 ABBA 观察到五轮均值差为负，但样本小且固定顺序；只能报告观察到的差异，不能据此声称稳定因果或尾置布局是早先尖峰的唯一成因。
4. **生成成本：** 单独报告两档 API 代理生成耗时、输出大小和环境。不得以首帧数据掩盖 `faststart` 第二遍处理带来的导入成本。

这些结果只代表本机 Docker 与桌面 Chromium 的受控证据，不代表 NAS/QSV、实体手机、真实弱网或生产环境验收。

## 5. 非目标与停止条件

- 不修改既有代理、不批量重编码、不触碰真实媒体或 NAS；只使用隔离测试副本，并让后续新代理按正常 API 路径生成。
- 不改变 720p 必需、480p 可选、同步等待和既有失败处理；不改前端预加载、缓存策略、首帧目标时间、时间线状态或服务端 Range 协议。
- `faststart` 的第二遍处理可能延长生成时间；记录实测，不用理论值替代。若代理成为分片 MP4、目标编码器不支持、`moov` 未前移或音视频/seek 回归失败，停止并报告，不静默扩大到前端 workaround。
- 若实现需要代码候选白名单外的跟踪文件，或只在新旧代理之间观察不到稳定性能差异，不扩大实施范围；前者重新审核范围，后者保留性能因果未证实的结论。

## 6. 审核与执行状态

冻结标识为 `X-FIRST-FRAME-20261011-V1`，技术决策为 `IMPLEMENT`。独立计划审核仅确认方案可实施；10 月 13 日 Astra 代码复核为 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `PASS_WITHOUT_BINDING`，关闭三项中间发现，确认生产源码仅增加代理 MP4 faststart 参数、原始 Go 日志 PASS、复核源码/测试与当日快照一致。该建议不生成候选 Tree、最终 `B_REVIEW: PASS` 或候选身份绑定。

实现与验证结果见 [本轮专项报告](../../reports/2026-10-11-first-frame-latency-report.md)。10 月 13 日新镜像连续 20 个有效样本均小于 1 秒；新旧 ABBA 20 次全部有效，五轮新均值均低于旧均值。旧镜像 n=20 是 10 月 11 日跨日历史数据，不能作为同日 20+20 对照。性能结果支持受控 P-03 当前样本达标，但历史 n=5 中 2 个尖峰的唯一原因仍未证实。

V2 正式采样前中止的 attempt 1 已实际启动采样，因版本化磁盘路径误当 URL 导致 `match=null`，且旧 Cookie 切换服务时出现 open 409；该无效尝试按 `valid=0, invalid=1` 中止，不属于后续有效 V2 系列，也不计入正式样本。HEAD 404 被误作路由失败、`reauthenticated=false` 被误作认证失败，分别通过 GET+SHA 与原始认证时间戳复核更正；保留原始审计材料。浏览器首次响应头时刻只能作为 TTFB 近似，不能表述成 CDP 采得精确首字节时间。

审核还确认产品 contain 呈现依赖 `previewGeometry/fitScale` 几何等比居中，实际 CSS `object-fit` 为 `fill`；采样后布局快照不代表每次采样都记录了 CSS 属性。约 3.108333 秒是编辑器进入后初始可见时间轴中心，不是保存位置或恢复位置。

同一新镜像另有 F3 重复导入观察：API 返回 202/pending，随后终态移除重复 id，单次 WS exists 后触发 sources 刷新且最终列表只保留原 ready 项；没有采到临时 pending DOM。该功能观察短暂限容器资源，不计入首帧样本；详见专项报告第 6 节。

报告形成时最终候选 Tree、隔离候选测试、`CANDIDATE_TEST_ATTESTATION` 和最终 Tree 绑定均未创建。所有后续门禁按用户 10 月 13 日连续交付授权执行；候选测试与最终独立审核必须绑定同一 Tree 后，根代理方可按精确白名单提交、推送。10 月 11 日原始 RED、历史基线及其他用户 WIP 保持原样。
