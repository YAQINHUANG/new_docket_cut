# V36 外部状态刷新与 5554 redroid 重验

**修订历史:**

- V1 (2026-08-05): 刷新 SMB 端点、正常导入和 5554 redroid 替代链路的当前证据，保持真实外部阻断边界。

## 目标

在不把 redroid、隔离服务或小型 SMB 素材升级为完整外部验收的前提下，刷新当前状态，确认上一阶段证据没有回归。

## 当前状态探测

- `192.168.192.24:445`：可达；共享 `smb` 可列出。
- `192.168.192.24:8080`、`:443`：在本次隔离受控服务启动前无应用响应；该时序证据不用于推断 NAS/HTTPS 功能结论。
- `192.168.192.159:5554`：ADB `device`，Android 13，当前 X Browser 前台。
- `test_video.mp4`：`2,122,580` bytes，SHA-256 `08E5A5DC54FD22623CCF6027CF09F7FF89FD6125325BB4407592034A97AEC3D7`，H.264 1280x720/30fps、AAC、90s。

## GREEN 证据

### SMB 正常导入

`scripts/smb-acceptance-v539.ps1` 在临时配置/数据目录启动受控服务，登录 HTTP `200`，导入 HTTP `202`，请求延迟 `20 ms`，最终状态 `ready`，临时环境清理成功。

### 5554 redroid

`scripts/redroid-smoke-v539.ps1` 使用当前 `web/dist` 重建并安装 APK；Vite/Capacitor/Gradle 构建成功，APK `4,281,390` bytes、SHA-256 `81ABD35705395E4FC3F5C58D4231DDC5227E8B79DE5BCACB7D287F98523C1132`；WebView `125.0.6422.113`，原生包启动、Firefox/X Browser 页面、`admin/admin` 登录项目页和两项清理均通过。

## 证据边界

本切片只确认正常路径没有回归：

- 不证明 NAS 产品身份、独立授权凭据、真实 NAS 目录策略；
- 不证明大文件 HTTP 202 排队延迟、阻塞 `ReadFile`/`Stat` 取消、源变更边界或异常生命周期；
- 不证明可信 HTTPS、实体 Android/鸿蒙、真实账号/合规素材、弱网、物理触控或 P-03/P-04/P-08 真机性能。

因此 `P1-V539-IMPORT/PERF-1` 仍未闭合，`P1-V539-EXT-1` 仍为 `BLOCKED`，不能标记 `READY_FOR_DELIVERY`。

## 下一切片

需要授权真实 NAS/大文件、可观测取消注入条件、可信 HTTPS、实体设备/真实账号与合规素材后，逐项采集带版本、指纹、原始日志和截图的 A–E 证据；当前不执行 Git stage/commit/push。
