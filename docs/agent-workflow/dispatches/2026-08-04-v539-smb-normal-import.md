# V35 SMB 正常导入观测

**修订历史:**

- V1 (2026-08-04): 登记 SMB 端点只读探测、隔离受控服务正常导入结果及未闭合的真实 NAS/取消/性能边界。

## 目标

在不把 redroid、mock 或本机小文件测试升级为完整 NAS 验收的前提下，验证当前 Windows 会话可访问的 SMB 端点是否能完成一次正常导入，并把证据边界写清楚。

## 前置只读探测

- `192.168.192.24:445` 可达，`net view \\192.168.192.24` 显示共享 `smb`。
- `\\192.168.192.24\smb\test_video.mp4`：`2,122,580` bytes，SHA-256 `08E5A5DC54FD22623CCF6027CF09F7FF89FD6125325BB4407592034A97AEC3D7`。
- FFprobe：H.264 `1280x720`、`30/1` fps、AAC、`90.000000` 秒。

## RED

新增 `scripts/smb-acceptance-v539.ps1` 后首轮执行失败，根因是 PowerShell 7 的 `Split-Path -LiteralPath` 参数集不能与 `-Parent` 联用。

## 最小修复

将源目录提取改为 `Split-Path -Path $SourcePath -Parent`，不改变服务、API、数据或 SMB 读取逻辑。脚本使用临时配置/数据目录和 loopback 端口；密码只从 `V539_SMB_TEST_PASSWORD` 环境读取。

二次运行发现 `WaitForExit(5000)` 返回值会混入 JSON 输出，已改为 `| Out-Null`，确保成功结果是单一 JSON 文档。

## GREEN

命令：

```powershell
$env:V539_SMB_TEST_PASSWORD = '由执行环境注入，不写入日志'
pwsh -NoProfile -File .\scripts\smb-acceptance-v539.ps1 `
  -SourcePath '\\192.168.192.24\smb\test_video.mp4' `
  -TimeoutSeconds 180
```

结果：PowerShell AST `PASS`；受控服务健康检查 `true`；登录 HTTP `200`；导入 HTTP `202`；请求延迟 `51 ms`；最终状态 `ready`；输出为单一 JSON 文档；服务、配置和临时数据自动清理。

## 证据分级

本结果记为 `SMB_NORMAL_IMPORT_OBSERVATION`，只说明当前 Windows 会话对一个 SMB 端点和一个小型素材的正常导入路径可用。以下仍未证明：

- NAS 产品身份、独立授权凭据、真实 NAS 目录策略；
- 阻塞 Windows/SMB `ReadFile` 与 `Stat` 的取消响应；
- 大文件 HTTP 202 排队延迟、基线完成前源变更保护、异常生命周期和 P-03/P-04/P-08 性能；
- 可信 HTTPS、实体 Android/鸿蒙、真实账号/合规素材、弱网和物理触控。

因此 `P1-V539-IMPORT/PERF-1` 仍未闭合，`P1-V539-EXT-1` 仍为 `BLOCKED`；不得据此发布或标记 `READY_FOR_DELIVERY`。

## 禁止事项

- 不执行 Git stage/commit/push。
- 不把本次正常导入观测升级为 NAS/SMB 完整验收 PASS。
- 不把 redroid 5554 替代证据升级为实体设备或真机性能 PASS。
