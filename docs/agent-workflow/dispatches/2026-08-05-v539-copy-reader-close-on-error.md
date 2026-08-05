# V70 复制异常路径源句柄收口

**修订历史:**

- V1 (2026-08-05): 按 RED→GREEN 修复共享复制辅助函数在目标写入失败时未关闭源句柄的问题，新增写失败回归并同步外部边界。

## 范围

只处理 `copyReaderWithContext` 的异常资源生命周期；成功复制仍由调用方保留源句柄所有权，不宣称解决真实 SMB/NAS 阻塞 `ReadFile` 的底层取消能力。

## RED

- 新增 `TestCopyImportSnapshotWithContextClosesReaderOnWriteError`。
- 修复前测试失败：`write failure did not close the source reader`。
- 根因是共享读取 goroutine 只在 context/cancel channel 分支关闭源，目标写入失败、短写和读取错误直接返回，源句柄未关闭。

## 最小实现

- `copyReaderWithContext` 记录是否成功读完；异常返回统一关闭实现 `io.Closer` 的源句柄，并统一关闭读取停止通道。
- 成功收到 `io.EOF` 且写入完整时不关闭源句柄，保持 `snapshotImportInputFromHandle` 与 `copyExportSource` 的调用方所有权语义。

## GREEN

- `go test -tags test ./internal/api -run '^TestCopyImportSnapshotWithContextCloses(ReaderOnWriteError|BlockedReaderOnCancel)$' -count=1 -v`：通过。
- `go test -tags test ./internal/api -short -run 'Test(Copy|Stage|Import|Export)' -count=1 -timeout 360s`：通过。
- `go test -p 1 -tags test ./... -short -count=1 -timeout 360s`：全部 Go 包通过。
- `go vet -tags test ./...`：exit `0`。
- CodeGraph：`196 files / 3,377 nodes / 8,247 edges`，index up to date。

## 边界

该切片关闭本机可证明的复制异常句柄泄漏；普通 Windows/SMB regular `ReadFile` 在底层是否能被 `Close` 立即打断、真实 NAS 大文件 HTTP 202 延迟、源变更和异常生命周期仍需授权现场证据。可信 HTTPS、实体设备/物理触控、真实账号/素材、弱网、P-03/P-04/P-08 真机性能和 clean checkout 仍为外部阻断。
