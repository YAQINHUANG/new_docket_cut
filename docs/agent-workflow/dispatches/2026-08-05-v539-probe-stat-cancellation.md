# V69 媒体探测二次 Stat 阻断收口

**修订历史:**

- V1 (2026-08-05): 按 RED→GREEN 移除 `media.Probe` 在 ffprobe 后对输入路径执行的不可取消二次 `os.Stat`，改用同一次 ffprobe `format.size`，并补跨平台缺失路径回归。

## 范围

只修改 `internal/media/probe.go` 与对应测试和进度文档；不宣称解决真实 Windows/SMB/NAS 所有 `ReadFile`/`Stat` 取消、HTTP 202 大文件延迟或外部验收门禁。

## RED

- `TestParseProbeReadsFileSizeFromFormat` 首次运行失败：`want 1234567, got 0`。
- 根因是 `parseProbe` 未读取 `format.size`，`Probe` 只能在 ffprobe 后再次调用无 context 的 `os.Stat`。

## 最小实现

- 解析 ffprobe `format.size` 到 `Meta.FileSize`。
- 删除 `Probe` 末尾的 `os.Stat`，避免把已完成的受控 ffprobe 请求重新带入不可取消的网络文件系统 Stat。
- fake-ffprobe 回归使用不存在的输入路径，验证成功元数据不会依赖第二次 Stat。

## GREEN

- `go test ./internal/media -run '^TestProbeUsesFFprobeSizeWithoutSecondStat$' -count=1 -v`：通过。
- `go test -tags test ./internal/media ./internal/api -short -run 'Test(ParseProbe|Import|PrepareImportInput|Relink|StageExportSources|CopyExportSource|CopyImportSnapshot|Export)' -count=1 -timeout 360s`：两包通过。
- CodeGraph：`196 files / 3,371 nodes / 8,265 edges`，index up to date。

## 边界

该切片仅关闭媒体探测链路的一处本机二次 Stat 风险。真实 NAS/SMB 单次读取取消、异常生命周期、大文件 HTTP 202 延迟、实体 Android/鸿蒙、可信 HTTPS、真实账号/素材、弱网和真机 P-03/P-04/P-08 仍需现场证据，不能标记 `READY_FOR_DELIVERY`。
