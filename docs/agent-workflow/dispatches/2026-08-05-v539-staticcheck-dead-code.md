# V71 静态门禁死代码收口

**修订历史:**

- V1 (2026-08-05): 按 RED→GREEN 清理静态门禁暴露的无调用生产代码和测试告警，保留外部验收边界。

## 范围

只处理 `staticcheck -tags test ./...` 报告且经调用方与 `git blame` 双重确认的无调用入口和测试告警，不改变导入、导出、关键帧或历史恢复的实际路径。

## RED

- `staticcheck -tags test ./...` 首次报告 4 个生产 U1000：`processQueuedImport`、`snapshotImportInput`、`interpolateKeyframes`、`restoreClips`。
- 同时报告 5 个测试侧告警：无调用 `findClip`、无效 `clipAID` 赋值、静态字符串 `fmt.Sprintf`、无效 `stillExists` 赋值和无调用 `storageTransferRequest`。
- 对每个生产入口执行全仓库调用搜索，并检查引入提交；均为未导出的历史/兼容包装，当前无调用方。

## 最小实现

- 删除 4 个无调用生产函数，不改被实际使用的 `processQueuedImportFromHandle`、`snapshotImportInputWithContentHash`、`interpolateSortedKeyframes`、`ReplaceClips`。
- 删除测试侧无调用声明和无效赋值；保留实际的取消 channel 关闭断言。
- 更新 Store 迁移注释，移除已删除函数名引用。

## GREEN

- `go test -tags test ./internal/api ./internal/media ./internal/store -short -count=1 -timeout 180s`：通过。
- `go test -p 1 -tags test ./... -short -count=1 -timeout 600s`：全部 Go 包通过。
- `go vet -tags test ./...`：exit `0`。
- `staticcheck -tags test ./...`：exit `0`。
- CodeGraph：`196 files / 3,371 nodes / 8,560 edges`，index up to date。

## 外部边界

本切片只关闭本机静态门禁阻断，不把 redroid 5554 替代环境当作实体 Android/物理触控验收。真实 SMB/NAS 阻塞 `ReadFile`/`Stat` 取消、大文件 HTTP 202 延迟、源变更和异常生命周期、可信 HTTPS/CA、真实账号与合规素材、弱网、P-03/P-04/P-08 真机性能以及 clean checkout/发布签名仍未验证。

## Git 状态

前序 APK 验证提交为 `bf97338`；本轮代码和文档为未提交 WIP，未执行新的 `git add`、`git commit` 或推送。
