# V37 SMB 验收 harness 硬化

**修订历史:**

- V1 (2026-08-05): 按 RED→GREEN 收口 SMB 验收脚本的超时、source 绑定、进程树清理、清理错误和密码环境继承边界。

## 范围

只修改 `scripts/smb-acceptance-v539.ps1` 验收 harness，不修改生产导入逻辑，不把正常 SMB 小素材路径升级为完整 NAS/性能 PASS。

## RED

- `TimeoutSeconds` 缺少范围约束。
- 源列表使用 `sources[0]`，未绑定导入响应的 `source_id`。
- finally 只停止服务 PID，清理失败静默吞掉。
- 受控服务继承 `V539_SMB_TEST_PASSWORD` 环境变量。

## 最小实现

- 限制 `TimeoutSeconds` 为 1–3600 秒，非法值立即退出。
- 按导入响应 `source_id` 过滤状态列表。
- 使用 `Process.Kill($true)` 终止服务进程树；清理异常告警并以非零退出。
- 启动受控服务时覆盖为空的 `V539_SMB_TEST_PASSWORD`。

## GREEN

- PowerShell AST：`PASS`。
- `-TimeoutSeconds 0`：退出码 `1`，范围错误。
- 当前 SMB 源：登录 HTTP `200`、导入 HTTP `202`、最终状态 `ready`、请求延迟 `65ms`。
- 临时目录 `new-docket-cut-smb-*`：无残留。

## 边界

本切片只关闭 harness P2。`P1-V539-IMPORT/PERF-1` 仍需授权真实 NAS/大文件的阻塞 `ReadFile`/`Stat` 取消、排队延迟、源变更和异常生命周期证据；`P1-V539-EXT-1` 仍需可信 HTTPS、实体设备、真实账号/素材、弱网及 P-03/P-04/P-08 真机数据，不能标记 `READY_FOR_DELIVERY`。
