# V33 原生地址恢复与 staging 取消切片

**修订历史:**

- V1 (2026-08-04): 初始切片计划；按 code-review-bugfix 工作流收口原生持久化地址的 HTTPS 边界与导入/导出阻塞读取取消。

## 目标

修复两个当前代码可证明的高风险边界：

1. 原生壳启动时从 localStorage/Capacitor Preferences 恢复 `apiBase`，必须复用 HTTPS 校验；被篡改或旧版本遗留的 HTTP 值不得进入 fetch、WebSocket 或媒体 URL。
2. 导入/导出 staging 复制在读取已阻塞时收到关停/取消信号，应关闭可关闭的源句柄并返回取消错误；已有的路径身份、内容 hash、配额和清理契约保持不变。

## 范围

- `web/src/api.ts`、`web/src/main.tsx` 及对应测试：增加统一地址规范化/原生 HTTPS 恢复边界；PWA 仍允许 HTTP，同源空值行为不变。
- `internal/api/api.go` 及对应测试：抽取最小 context/cancel-aware reader 复制辅助逻辑，导入和导出共用；取消时仅关闭实现 `io.Closer` 的源，不改变正常关闭路径。
- `docs/review-v5.39-development-report.md`、`AGENTS.md`、`CLAUDE.md`、`CHANGELOG.md`：仅在代码和门禁完成后同步 V33 证据。

## 非目标与硬边界

- 不把关闭 `*os.File` 的本机测试当作 SMB/NAS `ReadFile` 可取消的证明；真实 NAS/网络文件系统仍需现场测量。
- 不放宽原生 HTTPS 要求，不新增明文 HTTP fallback，不修改 debug 网络安全配置来伪造 HTTPS 通过。
- 不改变 ContentHash、staging 配额预留、路径白名单、导出 hash 校验、媒体处理和数据库事务。
- 不执行 Git 写操作，不修改其他 Agent 正在触达的共享核心文件之外的无关代码。

## 内环门禁

1. 先新增阻断回归测试：native 双存储 HTTP/HTTPS 组合；导入/导出源在 `Read` 阻塞期间取消。
2. 记录 RED 首个失败，再做最小实现；GREEN 后跑相邻包与旧回归。
3. 主 Agent 终审：需求、调用链、取消生命周期、日志/错误、文档同步和测试隔离。
4. 运行 Go 全量/vet、前端全量/tsc/build、浏览器契约、Markdownlint、CodeGraph 和 5554 回归。
5. 独立 Agent 只读对抗审核；未闭合真实 NAS/实体设备/HTTPS/账号/素材/性能边界不得标记交付完成。

## 退出条件

- 原生恢复仅接受规范化后的 HTTPS origin；无效持久值被忽略/清理，PWA HTTP 和空值回归不变。
- 导入/导出阻塞读取取消测试可在有界时间内返回 `context.Canceled`，源关闭且 staging 不泄漏；既有 hash/配额/清理测试保持通过。
- 所有新增测试与规定的软件门禁退出码为 0；CodeGraph 同步且索引最新。
- 真实 NAS/实体设备、可信 HTTPS 证书、真实账号/素材、弱网和 P-03/P-04/P-08 真机性能继续单独记录为未闭合或 BLOCKED。
