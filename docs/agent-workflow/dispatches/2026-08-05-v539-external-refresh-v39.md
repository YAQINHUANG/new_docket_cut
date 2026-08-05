# V39 外部现场刷新与验收 harness 收口

**修订历史:**

- V1 (2026-08-05): 按 Agent workflow 收口 SMB harness 剩余边界并刷新 5554 原生壳现场证据。

## 任务边界

继续上一切片的外部验收准备，只修改验收脚本和项目状态文档，不修改生产导入、前端业务或服务协议；不执行 Git stage、commit、push。redroid 5554 只作为替代调试环境。

## RED → 最小实现 → GREEN

### RED

- 临时目录、loopback 端口和运行时 YAML 写入发生在主 `try/finally` 之前，准备阶段异常可能遗留临时目录。
- `go build` 仍继承父进程的测试密码环境。
- 导入响应的 `id` 缺失、非整数或非正值未 fail-fast。
- 轮询固定使用 15 秒请求超时和 1 秒睡眠，可能越过用户设置的短 deadline。

### 最小实现

- 将准备阶段副作用纳入主 `try/finally`，清理异常可观测并维持非零退出。
- 构建前清空 `V539_SMB_TEST_PASSWORD`，finally 恢复调用方环境；服务启动继续显式传空值。
- 校验 `source_id` 存在、仅含整数数字、可转换为 int64 且大于 0；状态列表候选 ID 采用同一整数词法校验，避免 PowerShell 数值转换舍入。
- 每次轮询按剩余毫秒向下取整，单次 HTTP 超时不超过 15 秒，剩余不足 1 秒时停止新请求，睡眠按剩余时间截断。

## GREEN 证据

- PowerShell AST：`PASS`。
- `-TimeoutSeconds 0`：fail-fast，退出码 `1`。
- SMB 只读源：`\\192.168.192.24\smb\test_video.mp4`，`2,122,580` bytes，SHA-256 `08E5A5DC54FD22623CCF6027CF09F7FF89FD6125325BB4407592034A97AEC3D7`，H.264 1280x720/30fps、AAC、90s。
- 隔离导入：登录 HTTP `200`，导入 HTTP `202`，请求延迟观测为 `19–26ms`（最新 26ms），最终 `ready`，临时目录清理成功。
- 5554 直接冷启动：ADB `device`、Android 13、`com.newdocketcut.app/.MainActivity` 前台，WebView 标题“手机视频编辑器”，项目/新建首屏可见。
- 现场端口：`192.168.192.24` 的 `445` 可达；`8080`/`443` 与 `100.126.76.54` 的 `8080`/`443` 在短探测内无应用响应。

## 独立复核

独立审核 Agent 复核确认新增 P0/P1 为 0；脚本 AST、非法超时、source ID 校验、密码隔离和 5554/SMB 证据边界正确。轮询总时限采用脚本级软 deadline，不能替代真实现场性能计时。

## 未闭合门禁

- `P1-V539-IMPORT/PERF-1`：授权真实 NAS/大文件下阻塞 `ReadFile`/`Stat` 取消、HTTP 202 排队延迟、基线完成前源变更、异常生命周期和性能原始数据。
- `P1-V539-EXT-1`：可信 HTTPS、实体 Android/鸿蒙、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机性能。
- 当前共享只有 4 个小文件（最大约 3.8MB），不能证明大文件或长时间阻塞语义；当前 HTTP 隔离服务不能证明可信 HTTPS。

## 阶段结论

V39 可进入“独立外部验收准备”下一阶段，不是 `READY_FOR_DELIVERY`。只有取得授权现场的 A–E 原始证据后，才能关闭外部 P1 并进入发布决策。
