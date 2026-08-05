# V44/V46/V47/V49 5554 受控媒体链路切片

**修订历史:**

- V14 (2026-08-05): 5554 redroid 恢复在线后，当前源码短档与现实规格档均完整 GREEN。设备身份/ADB root、唯一证书主题、动态登录表单、无 BOM 密码注入与中文 UI 编码修复均通过；现实档 1920×1080/30fps/60 秒导入 `ready`、P-03 p50/p95/p99=`163/236/259ms`、1080p 导出 `19,972ms`、ffprobe `h264/1920×1080/30fps/60s`、10 项清理全 True。阶段从 `BLOCKED_RUNTIME` 转为 `REDROID_SUBSTITUTE_GREEN`；真实可信 HTTPS、实体设备/物理触控、授权 NAS/大文件取消、真实账号素材、弱网和真机性能仍 BLOCKED，未执行 Git 写操作。

- V13 (2026-08-05): 重新预检 5554/5556，ADB 新鲜状态为 5554 `offline`、5556 当前 `device not found`（历史曾为 `offline`），目标系统邻居缓存 `Incomplete` 且 Ping 失败；harness 在首个 `getprop` 处 fail-fast，未取得设备资源，finally 的 10 项清理全 True 仅表示空清理成功，不算运行时 GREEN。阶段保持 `BLOCKED_RUNTIME`，未执行 Git 写操作。

- V12 (2026-08-05): V55 收口 harness P2：fixture/export ffprobe 强制 H.264，导出高度按 profile 强制 480/1080；契约与 AST 通过。5554 前置诊断为 ZeroTier 网卡上的目标系统邻居缓存 `Incomplete`、Ping 丢包、ADB 握手超时，保持 `BLOCKED_RUNTIME`，未执行 Git 写操作。

- V11 (2026-08-05): V54 为 fixture 与导出文件补齐 ffprobe 编码/宽高/帧率/时长自证，契约和 AST 通过；追加 5554 回归在导入 `ready` 后设备变为 offline，UI dump 与 7 项设备清理失败，按环境阻断登记，不记为完整 GREEN。

- V8 (2026-08-05): V51 按 RED→GREEN 收口项目 POST 全状态单提交计数、P-03 100 次帧响应 image/非空校验、证书冲突 fail-closed、gallery/证书 partial push 清理登记、EditText 脱敏、项目列表/相册 loading Activity 恢复；当前 APK 5554 全链路与 cleanup 10 项通过，P-03/P-08 仅记录 redroid substitute 数值，真实外环仍 BLOCKED，未执行 Git 写操作。

- V9 (2026-08-05): V52 在同一 5554 redroid 目标刷新当前源码 PWA/浏览器替代证据：隔离服务健康、Web/APK 重建、WebView、Firefox/X Browser 页面可见和清理通过；未提供运行时密码，登录未执行；外环仍 BLOCKED，未执行 Git 写操作。

- V10 (2026-08-05): V53 新增 `-RealisticPerformance` 现实规格档案并按 RED→GREEN 通过：1920×1080/60 秒导入 `ready`、P-03 100 次 p50/p95/p99=`146/190/214ms`、1080p 导出 `19,072ms`、ffprobe `60s`、10 项清理全 True；默认短档回归通过，仍为 redroid substitute，未执行 Git 写操作。

- V7 (2026-08-05): RED 复现宿主侧 `adb input` 注入 password 字节被 redroid 吞掉并导致登录 401；最小修复改为设备侧随机密码文件/输入脚本、Enter 提交、finally 删除两项临时文件，并加入契约断言。当前源码 APK 在 5554 重跑登录、项目、相册、导入、素材 UI、导出全链路 exit 0，10 项清理全 True；真实外环仍 BLOCKED，未执行 Git 写操作。

- V1-V6（历史合并摘要）: 受控素材生成、RED/GREEN 契约、UI 动态定位、相册上传、安全门禁、Android bootstrap 与取消码回归均有正文证据；不把替代证据升级为真实 NAS、实体设备或交付 PASS。

## 目标

在 V43 原生 HTTPS 登录/建项目/进入编辑器闭环之上，使用脚本临时目录生成短视频，通过当前受控 HTTPS 后端完成素材导入、状态收敛、片段追加和导出终态校验，并在 source `ready` 后用当前 UI hierarchy 动态定位素材 Tab，确认导入源名在原生 WebView 中可见。媒体 API 链路与原生 UI 证据仍分开记录，避免把宿主 API 驱动误报为原生触控验收。

## 范围与边界

- 修改 `web/src/native.ts`、`web/src/SourceBrowser.tsx`、`web/src/SourceLibrary.tsx` 及其回归，`scripts/redroid-native-https-v539.ps1`、新增 `scripts/bootstrap-android-v539.ps1`/安全模板、根工程依赖与本 dispatch/验证文档；Android 生成目录仍 ignored，但 clean checkout 可由 bootstrap 生成并复写安全门禁。
- 临时视频、数据库、导出文件均位于脚本随机临时目录，正常路径 finally 清理。
- 5554 是唯一允许的 redroid 调试端点；不使用 5556。
- 受控链路证据等级为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不能关闭真实可信 HTTPS、实体设备/物理触控、授权 NAS 阻塞读取取消、HTTP 202 性能、真实账号/素材和 P-03/P-04/P-08 真机性能门禁。

## RED → 最小实现 → GREEN

- RED：契约验证要求脚本输出媒体生成、导入 `ready`、片段追加、导出 `done` 和非零导出文件/探测证据；V43 脚本尚无这些标记，验证应失败。
- 最小实现：当前源码重建后，在受控后端/HTTPS 代理启动完成且原生项目创建成功时，生成 2 秒 320×180 MP4；用同一 HTTPS 会话查询项目并调用现有导入、素材状态、片段追加、导出状态 API；所有轮询有界，非预期终态 fail-fast；导出文件用字节数和 ffprobe 再验一次。
- GREEN：先通过契约验证，再用 5554 当前 APK 执行完整脚本；脚本主流程和 8 项清理均成功才返回 0，并输出 `native_gallery_source_hash_match=True`、`native_media_ui_visible=True` 与源文件名。

## 明确不做

- 不自动修改 NAS、HDD、真实用户素材或仓库媒体文件。
- 不伪造原生相册/物理触控证据；媒体导入/导出 API 证据标为受控宿主替代。
- 不删除或重写既有 WIP，不执行 Git stage/commit/push。

## 当前 GREEN 证据（V51）

- `native_media_contract=PASS`；PowerShell AST `PASS`；`redroid_identity_verified=True`；V50 当前 APK SHA-256 `1A9C1DC6030D4669DD60E7A3FDCF0B3D01E0030D3A5F868AACF73CDC406DE944`；`native_password_input_via_device=True`。
- 原生登录动态控件定位后，设备侧随机密码文件/脚本注入并按 Enter 提交；登录项目页通过，受控 API 登录 `200`；finally 删除密码文件与脚本。
- `controlled_media_generated=True`、`controlled_media_bytes=199236`、gallery 夹具 `198954` bytes；Photo Picker 可见/选择，上传 HTTP `202`，gallery source `ready` 且 `native_gallery_source_hash_match=True`。
- 主机导入最终 `ready`、片段数 `1`；`native_media_ui_visible=True`，素材 Tab 动态 bounds 点击后显示 `v539-controlled.mp4`；导出 HTTP `202` 最终 `done`。
- `controlled_export_bytes=241483`、ffprobe 时长 `2` 秒；动态端口 `5049/5050`；`cleanup_ok=True` 且 app、密码文件、密码脚本、reverse、证书、后端、代理、临时目录及 gallery file 共 10 项为 True；无正常路径临时目录残留。
- 该结果只允许标记为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，可进入外环 5 外部原始证据准备，不是 `READY_FOR_DELIVERY`。

### V51 受控性能与恢复证据

- 项目创建代理日志统计全部 `POST /api/projects -> <status>`，本轮 delta `1`；失败状态不会被 201-only 计数掩盖。项目 UI 未刷新时仅重载 WebView，未再次点击创建；相册插件卡在 `IONCAMRLoadingActivity` 时仅 Back 返回，避免重复选择。
- `Invoke-ControlledBinary` 对 100 次 `/frame?sec=` 请求校验 HTTP 200、`Content-Type: image/*` 和非空 body；采样窗口为源时长 75%，输出 nearest-rank p50/p95/p99。最新一轮为 `130/166/173ms`，仅为 redroid substitute。
- P-08 计时覆盖受控导出 POST 到 `done`，最新 `redroid_p08_fixture_duration_sec=2`、`redroid_p08_export_elapsed_ms=748`；这不是真实 1080p/1 分钟性能门禁。
- 证书固定 subject hash 写入前检查目标不存在；gallery/证书 push 前登记路径，EditText UI 文本输出 `[REDACTED]`；最新 `cleanup_ok=True`、10 项清理全 True。

### V52 PWA/浏览器替代刷新

- `scripts/redroid-smoke-v539.ps1` 在 `192.168.192.159:5554` 上强制当前 Web/APK 构建；`server_health_ready=True`、`adb_state_ready=True`、宿主 TCP 探测 exit `0`、APK 安装/启动 exit `0`。
- 当前 WebView 为 `com.android.webview 125.0.6422.113`；Firefox 与 X Browser 均启动/导航 exit `0`，地址栏和页面文本可见，`page_ready=True`；脚本 exit `0`，`redroid_cleanup_ok=True`。
- `browser_login_attempted=False` 仅表示未提供运行时密码；该结果标记为 `CONTROLLED_PWA_REDROID_SUBSTITUTE`，不替代实体设备、可信 HTTPS、真实账号、NAS/弱网和真机性能证据。

### V53 现实规格受控性能档案

- `-RealisticPerformance` 生成 1920×1080、30fps、60 秒、43,456,601 bytes 夹具；当前 APK 在 5554 redroid 上完成登录、相册选择、导入 `ready`、素材 UI、片段追加和导出 `done`。
- P-03 最近一次完整 GREEN 的 100 次中线帧请求 p50/p95/p99=`165/206/215ms`；P-08 使用 1080p 导出，`19,746ms` 完成，ffprobe 时长 `60s`，输出 `8,167,774` bytes；cleanup 10 项全 True。
- V54 为输入与导出补充 ffprobe 编码/宽高/帧率/时长输出，契约 `PASS`、PowerShell AST `0` 错误；追加回归在主导入 `ready` 后 5554 变为 offline，后续 UI dump 和 7 项设备清理失败，不能记为完整 GREEN。
- 默认短档最近一次完整 GREEN 为 2 秒/320×180/480p；所有现实档案只用于当前受控替代证据，不关闭真实设备、可信 HTTPS、授权 NAS/SMB、弱网和真机性能门禁。

### V55 网络阻断诊断与 P2 收口

- fixture/export ffprobe 现在 fail-closed 要求 `codec_name=h264`；导出短档高度 `480`、现实档高度 `1080`，契约 `PASS`、PowerShell AST `0` 错误。
- 当前 `adb devices` 对 5554/5556 均为 `offline`；Windows ZeroTier 网卡上的目标系统邻居缓存为 `Incomplete`、Ping 丢失，`adb connect` 握手超时。`zerotier-cli` peer 明细因当前会话无 authtoken 权限未读取；该首因仍指向外部 redroid 网络节点，恢复后必须重新取得 UI dump、导出元数据和 10 项清理全 True 的完整日志。
- 当前 harness 在首个 `getprop` 身份检查处 fail-fast，exit `1`；未进入构建/安装，finally 的 `cleanup_ok=True` 与 10 项清理全 True，避免对离线设备继续执行破坏性操作。

### V56 外部节点预检复核

- 重新执行 ADB 状态、Ping 和邻居缓存检查，5554 为 `offline`、5556 当前为 `device not found`（历史曾为 `offline`），目标系统邻居仍为 `Incomplete`；重跑 harness 在首个 `getprop ro.hardware` 处退出 `1`。
- 该次 finally 的 `cleanup_ok=True` 与 10 项清理全 True，但因未取得设备资源仅表示空清理成功；没有新的设备运行时 GREEN，恢复 redroid/ZeroTier 节点后继续 V55 的短档、现实档、UI dump 和导出元数据门禁。

### V57 5554 恢复后的完整 GREEN

- 新鲜连接状态为 `device`；`ro.hardware=redroid`、`ro.build.version.release=13`、`ro.product.cpu.abi=x86_64`，`adb root` 成功。当前 APK 重建、安装和 SHA-256 `1A9C1DC6030D4669DD60E7A3FDCF0B3D01E0030D3A5F868AACF73CDC406DE944` 校验通过。
- 短档完成登录→项目→相册→导入→素材 UI→导出，P-03 p50/p95/p99=`148/207/219ms`，480p ffprobe 通过；现实档完成 60 秒 1920×1080/30fps H.264 夹具导入与导出，P-03=`163/236/259ms`，P-08=`19,972ms`，导出 ffprobe=`h264/1920×1080/30fps/60s`，文件 `8,167,774` bytes。
- 原生相册选择可见，上传 HTTP `202`，源 hash 匹配；两次脚本 exit `0`、stderr 为空，`cleanup_ok=True` 且 10 项清理全 True。该证据只标记 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不得升级为真实设备或生产 HTTPS/NAS 性能 PASS。

## V49 工程边界收口

- `pickVideoFromGallery` 对远程 HTTP fail-closed；用户取消仍静默，权限/超时/大小/读取错误通过 `onError` 显示可恢复提示。
- 客户端 Blob/File 上限固定 500MB，服务端既有 2GB 硬上限保持不变；两层限制分别服务于移动端内存安全与后端契约，不能用作 2GB NAS 性能证据。
- `bootstrap-android-v539.ps1` 是干净 checkout 的 Android 工程入口；release 仍需用户提供真实 Tailscale CA，5554 debug user CA 不得进入生产。
