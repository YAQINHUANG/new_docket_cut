# P-03 首帧延迟专项报告（2026-10-13 历史报告；后续正式 FAIL 优先）

**修订历史:**

- V1 (2026-10-13): 记录 faststart 代理验证、跨日期基线、10 月 13 日新镜像采样与复审边界。
- V2 (2026-10-21): 将后续正式 30/40 FAIL 提到当前优先级，保留 10/13 局部 PASS 和全部原始样本。
- V3 (2026-10-21): 补录 C10 资源诊断门通过但 DPR 预检阻断；未新增媒体样本，正式性能 FAIL 不变。

**当前优先级（2026-10-21）：** 后续正式系列 FAIL，30/40，最差 5180.254 ms；当前重采 NOT_RUN，根因 UNKNOWN。本报告的 10/13 局部 PASS 只代表当时受控结果，不能覆盖正式失败。C10 三点资源 Gate 为诊断准入 PASS（CPU 21/30/45%，均值 32%、峰值 45%，最低可用 RAM 7.998 GiB）；环境预检因 raw DPR 0.9999999801317828 与输入 1 严格不等而 BLOCKED，未 arm、未 click、媒体样本为 0。新 Stop 恢复状态为 STOPPED，不能改变正式失败或说明产品根因。当前状态见[软件续交付报告](2026-10-21-software-delivery-continuation.md)。

## 1. 结论与门禁

2026-10-13 历史受控桌面结果为：新镜像连续 20 次有效样本均小于 1 秒，固定顺序 ABBA 的新旧 20 次观测也均小于 1 秒。该局部结果当时限定为 CONTROLLED_LOCAL_P03: PASS，不代表当前正式门禁通过。新镜像组 p50 为 154.4 ms、最近秩 p95 为 205.5 ms、最大值为 254.8 ms；ABBA 新镜像 n=10 的 p50 为 148.0 ms、p95/最大值为 186.4 ms。

这些结果不能证明 10 月 11 日 n=5 中 2 次超过 1 秒的历史尖峰由尾置 `moov` 唯一造成。10 月 11 日旧镜像 n=20 是跨日历史基线；10 月 13 日的新镜像 n=20 与旧/新 ABBA 20 次是在同一浏览器和主机条件下采集，但不能描述成同日新旧各 20 次对照。ABBA 仅五轮、固定顺序且未随机盲测，均值差异较小，只作观察。

报告形成时，最终候选 Tree、`CANDIDATE_TEST_ATTESTATION` 和最终绑定审核尚未创建；Astra 本轮独立复审结论仅为 `LOCAL_B_PRELIMINARY_REVIEW: ADVISORY` / `PASS_WITHOUT_BINDING`。因此本报告不授予候选提交身份或发布资格。用户已授权在冻结范围内连续交付及完成候选门禁后的精确 Git 交付，正式范围仍以 [首帧专项计划](../superpowers/plans/2026-10-11-first-frame-latency.md) 为准。

## 2. 修改与结构证据

生产改动只在 `internal/media/ffmpeg.go` 的代理 MP4 参数中加入 `-movflags +faststart`；对应覆盖在 `internal/media/ffmpeg_test.go` 与 `internal/media/ffmpeg_proxy_integration_test.go`。导出路径、编码器、尺寸、HDR 滤镜、代理必选/可选语义、API、Range 服务和前端均未因本项改动调整。测试和诊断产物存于忽略目录 `.ai/first-frame-20261011/`。

验证容器 `ndc-first-frame-20261011` 的 ID 为 `ca946e15d2f8ec77f8ec0eab55b16fb12b251184c50da65a99612fd1ee94824f`，镜像为 `sha256:fa4d35121275a2dff1643e86d78bcdb5d3581da5a882c5a153239ac11a6866b1`，FFmpeg 为 `5.1.9-0+deb12u1`。输入与四个真实 API 代理如下；四个代理均通过 ffprobe、完整视频解码、PCM 音频解码和约 3.108333 秒目标帧提取，所有 `moov` 均位于 `mdat` 前、偏移 32。

| 输入 | 输入规格 / SHA-256 | 代理 | 字节数 / SHA-256 | `mdat` 偏移 |
| --- | --- | --- | --- | ---: |
| source1 | H.264/AAC、1920×1080、30 fps、60 s；`511e212e5a265580c29f668d94399e8acf4c58a7dd08ce3a6468b1c839ea97d8` | H.264/AAC、1280×720 | 12,271,345 / `4fd087690f110d1afb3b8757d3b5d8b8541b8169299f7c153cff973466abbc66` | 66,608 |
| source1 | 同上 | H.264/AAC、854×480 | 6,999,364 / `c4902ab2ca83e13185120c13c0d8b5191edb56a180b8004e03b0e799d2aeaca5` | 63,844 |
| source2 | H.264/AAC、1280×720、30 fps、15 s；`b1aa95ccc7219cf886fa5d08c163678ed409aecb1877ada3dc8e1416e7cb9113` | H.264/AAC、1280×720 | 3,065,542 / `1164cda40c3b7f43cd6f78a61a779dde7af26a58ed89fccfe46ad18f1a2d119f` | 17,232 |
| source2 | 同上 | H.264/AAC、854×480 | 1,736,825 / `e763d65fd2b3e0e8a564250489e754b787965ab008a850e18f692a7974387b3d` | 17,316 |

输入 1 的 720p 与 480p PCM mean 均为 -21.1 dB。完整结构、流和解码证据见 `.ai/first-frame-20261011/runtime/data/first-frame-validation/validation-results.json` 与 `atoms-summary.json`。API 路由 `/files/proxy/1_480.mp4` 的 GET 返回 200、6,999,364 字节，SHA 与新 480p 输出一致且不同于旧代理；旧代理 SHA 为 `f5ec665e88eefb8fd196bf5ddfa53ac5cd64e04070eb1d2bb31f05140c87109b`，其 `moov` 偏移 6,935,560、`mdat` 偏移 40。该路由只注册 GET，因此 HEAD 404 是正常行为；首次把 HEAD 404 当作失败的检查已由 `routing-proof-v2.json` 更正。

## 3. 浏览器协议与环境

V2 系列 ID 为 `FIRST-FRAME-20261013-V2`。目标帧是初始可见时间轴中心约 3.108333 秒；它不是保存位置或恢复播放位置。每个样本只从项目点击计时，到唯一匹配视频上命中目标时间的前台 `requestVideoFrameCallback` 结束。Astra 对 40 个起点独立检查：390×844 视口、前台/聚焦、无已有 video、单个匹配视频及目标帧、ABBA 顺序均符合记录。

环境为 Windows 桌面 Chrome 155、390×844、DPR≈1，页面可见并聚焦。旧、新隔离容器均限为 2 CPU / 4 GiB。关闭 HTTP 缓存、绕过 service worker，未启用 HTTP 节流。`navigator.connection` 的 `effectiveType/rtt` 被覆盖为 `3g/550`，这只是连接元数据，不是真实 3G 或延迟注入。关闭 HTTP 缓存也不代表操作系统文件缓存或解码器冷启动；此前尝试已实际加载过媒体。

产品的 contain 画面由 `previewGeometry/fitScale` 按比例居中实现，实际 video CSS `object-fit` 为 `fill`。计划旧文案把 CSS 属性写作 `object-fit: contain` 已纠正。两个 `prepared.final_clips` 的 `fit_mode=contain`、平移为 0、缩放为 1、旋转为 0；`new-layout-after-series.json` 与 `new-editor.png` 是采样后的布局快照，不用来声称逐样本采集了 CSS 属性。

10 月 13 日实际 V2 前的 attempt 1 已启动，不能称为点击前准备失败：诊断把磁盘版本化文件名误作浏览器 URL，实际稳定路由是 `/files/proxy/1_480.mp4`，造成 `match=null`；旧 Cookie 随跨服务切换导致一次 open 409。该系列 `valid=0, invalid=1` 后中止，原始诊断和截图保留，既不计入 V2，也不作为通过证据。V2 的稳定路由、重新导入文件及哈希链见 `routing-proof-v2.json` 和 `new-session-readiness.json`。

Cookie 按 host 共享，服务切换时在计时窗口外通过正常 UI 登录。V2 连续新镜像组显式重新认证 1 次、复用已就绪认证 19 次；ABBA 显式重新认证 11 次、复用 9 次。所有 `authReady` 早于点击，计时期间没有 401/409。审计曾把 `reauthenticated=false` 误判为无效；`v2-sample-audit-corrected.json` 更正其含义为复用预先就绪的认证状态。原始样本未改，Astra 按 raw 数据确认 40 次有效。

## 4. 延迟样本

### 4.1 新镜像连续 20 次

20/20 有效，0 次超过 1 秒；原始毫秒值按采集顺序列出，显示精度为 0.1 ms，完整记录保留在 JSON。

```text
254.8, 175.8, 164.6, 146.3, 125.5, 156.7, 146.1, 175.2, 205.5, 183.1,
139.5, 142.3, 156.2, 140.8, 160.3, 160.8, 154.4, 145.6, 149.0, 136.7
```

最近秩 p50 为 154.4 ms，p95 为 205.5 ms，最大值为 254.8 ms。分阶段数据为 p50 / p95 / max：点击到挂载 26.0 / 43.3 / 72.0 ms；点击到 metadata 51.2 / 91.8 / 137.6 ms；点击到 seeked 163.0 / 209.8 / 259.5 ms；首次媒体请求 28.0 / 45.6 / 75.2 ms；首次媒体响应头 48.2 / 89.4 / 133.9 ms；metadata 到 RVFC 103.2 / 113.7 / 117.2 ms；点击到目标 RVFC 154.4 / 205.5 / 254.8 ms。CDP `responseReceived` 只证明响应头到达，可作 TTFB 近似；未采到精确首字节时刻。

### 4.2 固定顺序 ABBA 五轮

下表按每轮实际 `old, new, new, old` 顺序列出全部 20 个观测，显示精度为 0.1 ms，完整记录保留在 JSON。差值为该轮新均值减旧均值。

| 轮次 | Old 1 | New 1 | New 2 | Old 2 | Old 均值 | New 均值 | New − Old |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 191.5 | 165.3 | 154.6 | 148.7 | 170.100 | 159.948 | -10.152 |
| 2 | 149.9 | 186.4 | 135.8 | 219.1 | 184.500 | 161.100 | -23.400 |
| 3 | 191.0 | 171.7 | 124.5 | 149.2 | 170.113 | 148.100 | -22.013 |
| 4 | 171.2 | 154.0 | 136.5 | 173.4 | 172.300 | 145.248 | -27.052 |
| 5 | 150.3 | 148.0 | 134.7 | 164.8 | 157.550 | 141.350 | -16.200 |

ABBA 旧组 n=10：p50 164.8 ms，p95/max 219.1 ms，0 次超过 1 秒。新组 n=10：p50 148.0 ms，p95/max 186.4 ms，0 次超过 1 秒。五轮均值均偏向新代理，但样本少、顺序固定、未随机盲测；不能据此单独确认因果。

10 月 11 日旧镜像跨日历史 n=20 为 p50 226.6 ms、p95 266.8 ms、max 316.0 ms、20/20 小于 1 秒。该历史组不等同于 10 月 13 日同场对照；10 月 11 日更早的 n=5 是 2/5 超过 1 秒。不同轮次未复现那些尖峰，无法确认其唯一原因。

### 4.3 Range 记录

| 组别 | 请求记录 | 解释 |
| --- | --- | --- |
| 新镜像连续 20 + ABBA 新镜像 10 | 30 次均为 `Range: bytes=0-`，响应 `206 Content-Range: bytes 0-6999363/6999364`。 | 新代理首读从文件开头，没有观察到尾部 `moov` 索引请求。 |
| ABBA 旧镜像 10 | 10/10 有 `bytes=6914048-`，响应 `bytes 6914048-6999363/6999364`；另有 `bytes=0-` ×10。目标媒体读取为 `bytes=65536-` ×2、`98304-` ×5、`163840-` ×1、`294912-` ×2。 | 旧代理尾部 `moov` 位于 6,935,560；区分尾部索引读取与定位目标媒体的中间偏移读取。 |

旧代理初始 `bytes=0-` 请求有时因 seek 被浏览器取消（`net::ERR_ABORTED`）；只要匹配目标 RVFC 通过，该取消不使样本失效。完整逐样本 Range 与响应头时刻见 `.ai/first-frame-20261011/latency-analysis.json`、`new-network.json`、`abba-network.json`。

## 5. 代理生成成本

同一输入 SHA `511e212e5a265580c29f668d94399e8acf4c58a7dd08ce3a6468b1c839ea97d8` 在同一镜像、2 CPU / 4 GiB 隔离容器中导入。容器 ID 为 `169e27bde2fffdc3862c584c26498927024998c8e7c57ebf7820b26a5b92fd55`，镜像与第 2 节相同。

| 阶段 | 客户端观测耗时 |
| --- | ---: |
| probe done 到 720p done | 38.380589 s |
| 720p done 到 480p done | 21.811690 s |
| API 导入 POST 到 ready | 72.676355 s |

这些是客户端观察到的流程阶段墙钟时间，含调度和其他处理，不是纯 FFmpeg 耗时或 `faststart` 增量成本。没有同条件无 faststart 对照。先前 94.133 s 记录因缺少首阶段 WebSocket 采样，不能拼接重建阶段耗时。详见 `cost-runtime/cost-analysis.json`。

## 6. 同镜像 F3 去重观察

在同一新镜像、所有首帧系列结束后，重复导入 SHA `511e212e5a265580c29f668d94399e8acf4c58a7dd08ce3a6468b1c839ea97d8` 得到 HTTP 202、source id=3/status=pending。约 2.149 s 后轮询结果中 id=3 消失，原 id=1/2 仍为 ready；事件记录只有一次 WebSocket `exists`（seq 9085），随后浏览器 GET sources，最终 DOM 只显示两条 ready。没有捕获临时 pending DOM，因此只证明 API pending/终态、一次 exists、自动刷新及最终列表，不能声称已完整捕获 pending DOM 到消失的画面链路。

该单独去重场景短暂使用 0.1 CPU 扩大窗口；前后资源快照证明随后恢复为 2 CPU / 4 GiB。它不属于首帧性能样本。`runtime/current-source-check.json` 记录 214 个源码 hash 零漂移、23 个 dist hash 零漂移且 server 匹配；本镜像与旧任务镜像不同，不复用旧产物验收作为当前候选通过证明。

## 7. 开发工作区验证

以下均为本地开发工作区反馈，不能替代精确候选 Tree 的隔离重测。正式候选阶段必须重新执行所需测试并把产物绑定到最终 Tree；此报告形成时 `CANDIDATE_TEST_ATTESTATION` 尚为 `NOT_CREATED`。

| 验证 | 命令关键内容 | 结果 | 日志 |
| --- | --- | --- | --- |
| 首帧定向 RED | `go test -p 1 ./internal/media -run ^TestProxyVariantArgs$ -count=1 -timeout 120s -v`；真实 FFmpeg RED 为 `-run ^TestProxyVariantFaststartRealFFmpeg$`。 | 退出码 1，分别 12.735 s、9.390 s；这是预期缺少 faststart 的 RED，不是通过。 | `red-unit.log`、`red-integration.log` |
| 首帧定向 GREEN | 下方完整命令。 | 退出码 0，6.255 s。 | `final-green-targeted.log` |
| Media 全量 | `go test -p 1 -tags test ./internal/media -count=1 -timeout 300s` | 退出码 0，27.898 s。 | `final-green-media.log` |
| Go short 全量 | `go test -p 1 -tags test ./... -short -count=1 -timeout 300s` | 退出码 0，130.168 s。 | `final-green-go-short.log` |
| Go 静态检查 | `go vet -p 1 -tags test ./...`；`staticcheck -tags test ./...` | 均退出码 0；19.285 s、19.668 s。 | `final-green-vet.log`、`final-green-staticcheck.log` |
| 前端 Vitest | `npx.cmd --no-install vitest run --pool=threads --maxWorkers=1` | 退出码 0；45 个文件、915 项通过，163.943 s。 | `resumed-20261013-vitest.log` |
| TypeScript / Web build | `npx.cmd --no-install tsc -b --pretty false`；`npm.cmd run build` | 均退出码 0；12.0 s、9.764 s。 | `resumed-20261013-tsc.log`、`resumed-20261013-web-build.log` |
| CodeGraph | `codegraph sync` 后检查状态。 | 退出码 0，`Already up to date`；220 个文件、3,936 个节点、12,555 条边、12.35 MB，无待同步项。该索引不等于运行时或候选身份验收。 | `resumed-20261013-codegraph-final.log` |

```powershell
go test -p 1 ./internal/media -run 'TestProxyVariantArgs|TestProxyVariantFaststartRealFFmpeg' -count=1 -timeout 120s -v
```

该首帧定向 GREEN 命令覆盖 `TestProxyVariantArgs` 与 `TestProxyVariantFaststartRealFFmpeg`。此前一次 Vitest 由用户暂停并中断，没有最终退出码，不计作 PASS；后续重新运行的完整套件才通过。RED 和中断记录均保留原状态，不计为 PASS。以上测试日志位于本机忽略目录 `.ai/first-frame-20261011/`，不构成网页只读审核者可读取的远端证据或独立执行证明。

## 8. 历史失败与审计更正

- 本轮 attempt 1 实际采样后因 URL 身份不匹配与 open 409 中止，按 `valid=0, invalid=1` 原样保留，不并入 V2。
- 首次路由校验把 API 不支持的 HEAD 404 误作失败；改用 GET + 响应 SHA 确认当前路由后通过。
- 一个样本审计把 `reauthenticated=false` 当作未认证；更正审计确认它表示复用已就绪认证，raw 样本无需修改。
- 计划把 contain 画面描述成 CSS `object-fit: contain` 不准确；实际为几何等比居中、CSS `object-fit: fill`。这项文档更正未改变布局或重新采样。

这些工具判定错误均保留原始材料和更正记录，正式结论基于原始数据、修订后的路由/样本核验以及 Astra 对 raw 的独立检查。

## 9. 证据索引与边界

- 协议与浏览器样本：`.ai/first-frame-20261011/measurement-protocol-v2.json`、`new-samples.json`、`new-network.json`、`abba-samples.json`、`abba-network.json`、`latency-analysis.json`。
- 旧跨日历史：`baseline-samples.json`、`baseline-network.json`；原始 n=5 详见五项历史报告。
- 首次作废诊断、旧审计和更正审计：`diagnostic-attempt-1.json`、`diagnostic-attempt-1.png`、`v2-sample-audit.json`、`v2-sample-audit-corrected.json`。
- 布局快照与源码身份：`new-layout-after-series.json`、`new-editor.png`、`runtime/current-source-check.json`。
- 新代理结构、完整解码、音频 PCM 与目标帧：`runtime/data/first-frame-validation/validation-results.json`、`atoms-summary.json`。
- 新路由及成本：`routing-proof-v2.json`、`cost-runtime/cost-analysis.json`。
- 同镜像 F3 当前证据：`runtime/duplicate-current-initial.json`、`duplicate-current-result.json`、`duplicate-browser-events.json`、`duplicate-final-dom.txt`、`duplicate-final.png`、`duplicate-resources-before.json`、`duplicate-resources-after.json`。

本报告只代表本机 Docker 与桌面 Chrome 的受控结果，不代表 NAS/QSV、实体手机、真实弱网或生产验收。后续精确暂存 Tree 的隔离测试和最终独立绑定仍需由根代理完成；本报告形成时尚无候选身份，不预测最终审核状态。
