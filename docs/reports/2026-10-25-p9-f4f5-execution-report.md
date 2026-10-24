# P9 F4/F5 平台输入与补帧受控执行报告

**修订历史：**

- 2026-10-25：首版。记录冻结 v5+v6 合同下的 F4/F5 设备受控执行（run10，8/8 PASS）、两处冻结库修订、测量协议澄清与授权收尾。

## 1. 执行依据与中断接续

- 治理合同：`p9-execution-freeze-v5`（绑定）+ `p9-execution-freeze-v6`（修订），独立只读审核于 2026-10-25 00:28 输出 GO；基础计划 `NDC-ANDROID-F4F5-PLATFORM-INPUT-20261023-P9-V3`（plan-v4）。
- 交付会话（session 6d41f78f，标题"new_docket_cut 交接整改与完整软件交付"）于 2026-10-25 00:36:44 因模型服务繁忙（`StartPlanBusyAutoRetryExhaustedError`）异常中断，中断点为执行前库修订（SurfaceOrientation 解析正则）。
- 由监控轮次（session ae61c242，automation-0d2f5bce）按无人值守交付合同接续：完成中断修订、补齐编排器（`execution/execute-f4f5.mjs`，新文件，不改 11 实现/4 测试之外的冻结文件）、按冻结合同执行全部用例。

## 2. 身份与数据绑定（全部实测）

| 项 | 值 |
| --- | --- |
| 设备 | `192.168.3.65:5554`，Android 13，WebView 调试通道 `webview_devtools_remote_17494` |
| 产品进程 | pid 17494，uid 10095（`FIXED.uid` 一致），renderer pid 17521 |
| 窗口身份 | AccessibilityWindowInfo id 30（taskId 146 匹配，`dumpsys accessibility` 解析） |
| 屏幕 | 720x1350，rotation 0；WebView 屏幕区域 (0,48)-(720,1254)（mAppBounds 实测 + innerHeight×dpr 自洽） |
| helper | `com.newdocketcut.deviceprobe`，APK SHA256 `CD8DE1B90D180F8B3BD8F0C907545A7668EC1D968083FCC9F15B55100A9587E4` |
| project2 | id 2（p2-f4f5-20261025），sources 3/4/5（ready），clips 3→source3、5→source5；source4 无 clip 为 404 专用第三素材；实际 ID 以创建响应绑定（freeze v6 R3） |

## 3. 冻结库修订（36/36 离线测试复测 PASS，snapshot-v4 记录 SHA）

1. `adb-transport.mjs`：verifyIdentity 的方向解析由 `SurfaceOrientation:` 改为设备实际输出格式 `(?<![A-Za-z])orientation=(\d+)`。实测组合命令输出中该格式恰好 1 处（dumpsys input Viewport 行），严格性（恰好一个匹配 + 值相等）保持；旧格式仅存于负路径用例。此为交付会话中断前已定案的修订，由接续轮次完成并复测。
2. `cdp-controller.mjs`：`SCRIPT_ID_INVALID` 查重范围收窄到仍活跃的 registration（新增 `s.active &&`）。依据：本 WebView 在 `Page.removeScriptToEvaluateOnNewDocument` 后复用 identifier，冷 B 注册与已移除冷 A 的历史 id 撞车（run6 证据：SCRIPT_ID_INVALID 且 cleanup 中 script_COLD_B 移除 PASS）。意图不变：同一 identifier 不得双重绑定。该行为无单测钉死（mock 从不产生复用 id）。

快照：`evidence/final-source-test-snapshot-v4.json`（含 v1–v3 演进与逐文件 SHA256）。

## 4. 测量协议澄清（记入执行收据，非静默偏离）

- `canvas_count` 只计手势点可命中的交互 canvas。编辑器实际挂载 2 个 canvas：主交互 canvas + AI 计划 overlay（`Timeline.tsx:696` 绝对定位 + `pointer-events:none`，源码注释明确"不拦截主 canvas 交互"）。命中测试证据（elementFromPoint 命中主 canvas 自身）存于 `F4-PINCH-geometry.json`。
- 适配器过滤 WebView 内部默认海报纹理请求（scheme `android-webview-video-poster:`，ROM 私有、非应用请求），按 requestId 过滤并计数留痕（journal `cycle_controller_recreated`）。过滤该 scheme 后所有应用请求仍受控制器 origin/pathname 白名单完整校验。

## 5. 执行结果（run10，2026-10-25 02:12–02:13 +08，8/8 PASS）

| 用例 | 结果 | 断言要点 |
| --- | --- | --- |
| F4-MULTI-SOURCE-THUMBS | PASS | 清缓存后 sources 3/5 strip 均 200；两源共 6 次 strip 绘制进时间线 canvas |
| F4-PINCH-2F | PASS | 7 事件手势 PASS；28 条 pointer 记录全部 is_trusted=true；gotpointercapture/lostpointercapture 各 4；触发重绘（32→55）与布局重算 |
| F4-PAN-2F | PASS | 7 事件手势 PASS；blit crop x 位移（342→382→402→432）证明内容横移，槽位重绘 |
| F4-MISSING-SOURCE-404 | PASS | 删除 source3 代理（容器内备份）→ `Network.clearBrowserCache` → 整页重载 → 重进编辑器：video `error: PIPELINE_ERROR_DECODE`、readyState 1、src 指向已删代理；代理请求被捕获；截图留档；随后恢复并核验 200（876210B 原尺寸） |
| F5-COLD-A-RELEASE | PASS | `prepareCold(COLD_A)`+`verifyCold`：新 loaderId `5312F0D2231FE1480E97941D67F5CFC8`/context/timeOrigin 与 marker（COLD_A、3g/rtt550 元数据）全部验证；held 手势 is_trusted 且有 capture；release 后重绘 |
| F5-COLD-B-CANCEL | PASS | 冷 B 文档验证（新 loaderId `5BCAAC5C8DE135D3E9C6DA90E96AC972`）；cancel 路径同上 |
| F5-WARM-B-RELEASE | PASS | 同 B 文档（`beginWarm(WARM_RELEASE)`），36 条 trusted pointer 记录 |
| F5-WARM-B-CANCEL | PASS | 同 B 文档；捕获真实 inflight `/files/proxy/5_480.mp4`（弱网补帧语义的媒体在途证据）；held 期间无新增媒体元素 |

诚实发现（不作为产品缺陷结论，供后续判读）：

- PINCH 未观察到 ctx transform 或 strip 宽度级缩放变化，仅布局重算与绘制集变化——可能 ±80px 双指间距未达产品缩放阈值；缩放断言按"触发响应但未见尺度变化"如实记录。
- F4-404 的媒体栈未发出可直接观测的 404 response 事件（CDP 捕获到 requestWillBeSent 与 video error），缺失源降级以 DOM error 状态 + 截图 + 请求捕获共同证明。

## 6. 证据与预算

- 证据根：`D:\Dev\new_docket_cut-issue-undo-noop-v1\.ai\delivery-20261021\software-continuation\android-f4f5-platform-input-v1\evidence\execution-20261025\`（`.ai/` 被 .gitignore 忽略，不入库）。含 `execution-receipt.json`（总收据）、`journal.jsonl`（全轮日志）、run1–run9 迭代留痕、逐用例收据与截图。
- 预算：UI 总窗 600s 内完成；远早于执行截止 2026-10-25T14:59:00Z（CA notAfter 14:59:41Z 前余量充足）。
- 冻结文件完整性：11 实现 + 4 测试中仅上述两处修订，其余与 snapshot-v2 链一致；编排器与探针为新增执行工具（`execution/`），不属于冻结库。

## 7. 收尾与清理（授权范围内）

- CA（`262228e6.0`，授权指纹 4085E02E...，仅 5554）：已从 `/system/etc/security/cacerts/` 移除并验证 NOT_PRESENT，staging 文件已删，产品已 force-stop 去除运行中信任。
- 通道：`adb reverse tcp:18443` 与 `adb forward tcp:9225` 已移除（遗留 9223/9224 为更早阶段产物，指向已死 socket，未动）。
- `ndc-https-v2-20261025` 容器已停止；容器内 `/tmp/p9-404-bak` 已删。
- 未触碰：产品 APK/镜像、后端容器 `ndc-candidate-func-20261024`、项目数据、project1。

## 8. 证据等级边界

本轮全部证据为 CONTROLLED_DEVICE_WEBVIEW（受控 192.168.3.65:5554 Android13 WebView + 受控 HTTPS + 注入手势 `ANDROID_INSTRUMENTATION_INJECTION`）。不等同实体设备触控、真实 NAS、可信生产 HTTPS 或正式发布。手势为注入事件（is_trusted=true 是 WebView 属性，非物理手指证明）。正式首帧性能范围（formal-first-frame 系列）另行归档，本报告不覆盖。
