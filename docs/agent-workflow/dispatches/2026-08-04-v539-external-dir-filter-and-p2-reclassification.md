# V34 外部目录过滤与当前 P2 重分类

**修订历史:**

- V1 (2026-08-04): 登记非法 `ExternalStorageDirs` 运行时过滤、配置回归和当前 P2 状态重分类。
- V2 (2026-08-04): 补充 relink 异步导入测试清理生命周期修复及全量软件、浏览器、CodeGraph、PowerShell 和 5554 redroid 替代验证结果。

## 目标

按 `docs/agent-workflow/PHASE-WORKFLOW.md` 的 `code-review-bugfix` 内环，收口可在本机证明的配置安全边界，并把正式报告中的历史 P2 与当前阻断分开。

## RED

- 配置含相对路径、`data_dir` 内路径、普通文件和外部目录子目录时，`Config.Load` 虽记录 warning，仍把原始列表传给运行时。
- 新增回归必须在修复前确认非法项仍出现在 `Config.Server.ExternalStorageDirs`。

## 最小实现

- `validateExternalStorageDirs` 只把结构合法的绝对目录加入运行时白名单。
- 不存在但绝对合法的目录继续保留，兼容 HDD/NAS 在服务启动后挂载。
- 非法项仍记录 warning，但不再进入 `api.Deps.ExternalStorageDirs`。
- 不改变空白白名单 fail-closed、路径越界校验或用户主动转移语义。

## GREEN 与回归

- 配置目标测试、`internal/config` 全量测试。
- 测试辅助器改用 `NewWithServer`，清理时取消并有界等待在途导入；relink 清理回归 20/20 通过。
- Go 全量、`go vet`、前端全量、TypeScript、生产构建、浏览器契约。
- Chromium 18/18、PowerShell AST 解析、Markdownlint 336 文件、CodeGraph 194/3343/8595。
- CodeGraph 同步并确认索引最新。
- 5554 redroid 当前 APK、WebView、浏览器和 `admin/admin` 登录替代证据通过；不升级为实体设备、HTTPS、NAS 或真机性能 PASS。

## 当前 P2 口径

- `P2-V539-SEC-4`：本切片闭合配置非法项过滤；未挂载绝对目录仍是允许的运行时场景。
- `P2-V539-DOC-1`：O-05 已由需求 V14 明确废弃且仅作历史记录；在当前状态表标为 `superseded/closed-by-V14-wording`，不再作为现行功能阻断。
- `P2-V539-SEC-3`：`last_error` 保留已认证用户的技术详情契约；继续记录为接受/后续安全策略项，不将其伪装成外部交付 PASS。

## 禁止事项

- 不执行 Git stage/commit/push。
- 不把历史报告的 P2 计数直接当作当前计数。
- 不因 5554、fixture 或 mock 关闭真实 HTTPS、NAS、实体设备、账号、素材和性能门禁。
