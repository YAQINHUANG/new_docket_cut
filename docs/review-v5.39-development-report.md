# v5.39 开发报告 — 6 项 P1 阻断清理 + 真实 Chromium 验收 + 文档同步

**修订历史:**

- V8 (2026-08-02): redroid `192.168.192.159:5554` 恢复可用；以主机 `192.168.192.24` 启动当前 Go 服务，完成 ADB 连接、APK 安装、WebView 启动、Firefox/X Browser PWA 访问和运行时登录，受控脚本退出码 `0`；redroid 仅作为 Android 容器替代证据，实体 Android、鸿蒙、PWA 真机升级、真机性能、NAS/弱网/真实素材仍 BLOCKED。新增登录冒烟脚本回归修复，未改生产代码。
- V7 (2026-07-31): 复核新增 redroid 目标 `192.168.192.159:5554`；ICMP 可达但 TCP 端口不可建立，ADB 返回目标主动拒绝，`adb devices` 为空，未能读取设备、WebView、Firefox 或 X 浏览器，也未执行 APK 安装；Android/WebView 外部门禁继续 BLOCKED，未执行 Git 写操作。
- V6 (2026-07-30): 外部验收复核基于 HEAD `c726927`；重新取得 Vitest 43 文件/850 用例、StoragePanel 5/5、PWA 21/21、当前 dist Chromium 18/18（543 控件）及 Android 主机 copy/Gradle 构建证据；五项实体外部门禁仍按缺失设备、NAS、弱网、账号和符合要求的真实 4K/H.264 一分钟素材记为 BLOCKED，追加原始命令/退出码/环境与素材指纹，未执行 Git 写操作。
- V5 (2026-07-30): 当前审阅基线更新为 `c726927`；修复 StoragePanel 受控 Promise 测试在按钮仍禁用时点击、以及浏览器验收脚本将素材骨架误判为数据就绪的问题。重新执行 43 文件/850 用例、StoragePanel 5 次稳定性、构建、压力、色彩校验和 Chromium 18 组；控件统计统一为每视口 181、总计 543，并明确本次审核未执行 Git 写操作。
- V4 (2026-07-29): 基于 2026-07-29 复核时的 HEAD `5a5dada` 发现并修复导出探测失败 500 响应泄露 proxy 绝对路径的 P1；补充 RED/GREEN、并发门禁超时边界、当时 dist Chromium 18 组证据、Android 主机打包证据及五项外部阻断矩阵，明确交接另一位独立审核 Agent。
- V1 (2026-07-28): 基于接管任务 `docs/agent-prompt-v5.39-takeover.md` 复核既有 WIP、记录六项 P1 阻断的根因/修复/反证、汇总全量软件门禁与本机真实 Chromium 验收结论、登记外部门禁 BLOCKED 证据。
- V2 (2026-07-28): 独立审核修复浏览器验收证据链：脚本自建临时 Go 服务与临时数据目录、校验当前 dist JS/CSS SHA-256、监听真实请求/WebSocket、按条件等待懒加载内容；修正文档中的锁语义、控件计数、端点名称和控制台警告描述，补充浏览器脚本契约回归测试。
- V3 (2026-07-28): 收口独立审核发现的 P2-FLAKY-1：先以 9/10 压力轮次复现 `EditorPage` 素材加载等待超时，再将该单项 `waitFor` 超时从 1 秒收窄提升至 10 秒；最终 `test:stress` 10/10 通过。同步更新独立审核结论与交付状态，保留 5 项真实设备/NAS/账号外部门禁。

**当前审阅日期**: 2026-08-02
**当前审阅 HEAD**: `c726927`（V4 导出探测错误脱敏补丁已提交；本次审核不推断其作者或操作主体）
**工作流**: `codex-engineering-workflows` / `code-review-bugfix`（6 阶段）+ 系统化调试 + TDD RED → GREEN → REFACTOR
**接管提示词**: `docs/agent-prompt-v5.39-takeover.md`
**本次审核 Git 边界**: 已按用户明确授权执行一次本地 `commit`；未执行 `push`/`tag`/分支/reset/clean/历史改写，V1–V7 的历史 Git 说明保留其发生时语境。

---

## 1. 任务背景

v5.39 为产品阻断项集中清理版本，由独立开发 Agent 接管前任 Agent 的未提交 WIP，按 `code-review-bugfix` 六阶段工作流复核并修正六项 P1 阻断修复，补齐文档、证据与发布门禁，完成全量软件验证和本机真实 Chromium 验收，对缺少设备/NAS/账号/真实素材的门禁给出可复现 `BLOCKED` 证据。

前任 Agent 已完成代码与测试 WIP，但未完成独立审核、全量测试、正式报告与交付。本阶段在保留工作区的前提下完成独立审核、问题修复、全量验证与报告收尾，并单独登记仍需外部设备/NAS/账号的验收门禁。

## 2. 改动概要

| 维度 | 数据 |
|------|------|
| 范围 | 复核并修正六项 P1（BE-1 / BE-2 / FE-1 / UI-1 / PWA-1 / ERR-1） |
| 生产代码改动 | 13 个文件（后端 2 + 前端 11） |
| 测试代码改动 | 10 个文件（Go 2 + 前端 7 + 浏览器脚本契约 1） |
| 浏览器验收脚本 | `web/scripts/browser-smoke-v539.mjs`（受控验收）+ `web/scripts/browser-smoke-v539.test.mjs`（3 项脚本契约测试） |
| 浏览器证据 | `docs/test-results-browser-v539/`（1 JSON + 19 PNG） |
| 文档同步 | 需求 V14 + 路线图 V6 + `.trae` spec V2 + 本报告 V8 + CHANGELOG `[v5.39]` + AGENTS/CLAUDE V140 |
| PWA 缓存 | `web/public/sw.js` `CACHE_NAME` 升级为 `v5.39-pwa-20260727` + `pwa.test.ts` `currentVersion` 升级为 39 |
| 本次审核 Git 写操作 | 0（用户未授权） |

## 3. 阶段 1-2 范围确认 + 结构化审核

### 3.1 工作区保护

只读检查 `git status --short` + `git diff --stat` + `git diff --check`，确认 25 个修改文件 + 6 个新增文件均属于 v5.39 任务范围，无无关改动，无冲突标记。`docs/agent-workflow/` 与既有历史 HTML 保持原样。

### 3.2 六项 P1 复核结论

| 编号 | 标题 | WIP 状态 | 复核结论 |
|------|------|----------|----------|
| P1-39-BE-1 | AI 计划生成 TOCTOU | 已实现 `Store.CreateGeneratingAIPlanIfAbsent` 原子 INSERT…SELECT | 正确：原子性由数据库保证，handler 仅做 409 翻译，未引入跨项目串行 |
| P1-39-BE-2 | apply/reject 状态机竞争 | 已实现 `Store.RejectAIPlanIfPending` CAS + 共享锁 | 正确：pending CAS 防止终态误改，clips 替换与 applied 同事务，无死锁路径 |
| P1-39-FE-1 | 隐藏 Tab 副作用 | 已改 `EditorPage.tsx` 素材/导出 Tab 为条件挂载 | 正确：`{activeTab === "src" && (...)}` 替代 `display:none`，组件卸载释放副作用 |
| P1-39-UI-1 | 44px 触控 + 响应式 | 已修 `PreviewPlayer.tsx` 隐藏控制栏按钮 | 正确：`width: 44, height: 44` 显式设置，浏览器实测 18 组 0 失败 |
| P1-39-PWA-1 | 当前缓存优先 | 已重写 `sw.js` fetch 处理逻辑 | 正确：当前缓存优先，缺失时按数值版本回退，`v5.10` 新于 `v5.9` |
| P1-39-ERR-1 | 生产 UI 错误脱敏 | 已统一 `formatError` 工具函数 | 正确：生产仅显示中文错误类型 + 恢复建议，原始错误 DEV 守卫输出 |

## 4. 阶段 3-4 分级与根因验证

### 4.1 P1-39-BE-1：AI 计划生成 TOCTOU

**不变量验证**：

- 同项目并发生成恰一个 202 / 一个 409 — `ai_plan_async_test.go` `TestGenerateAIPlanConcurrentSingleFlight` 20 轮通过
- 仅一条 `generating` — `INSERT...SELECT...WHERE NOT EXISTS` 在当前 SQLite 单连接配置下以单条语句完成检查与插入
- LLM 恰好调用一次 — handler 在 `created == false` 时早返回 409，不进入 LLM 调用
- 不同项目可并发 — SQL 仅以 `project_id` 为条件，无跨项目锁
- 完成或失败后可再次生成 — 终态记录不影响新 INSERT
- 数据库错误返回 500 — handler 捕获 `Exec` 错误并返回 500
- 原子性由数据库保证 — 无 handler 层 COUNT + INSERT 竞态

**反证**：临时移除 `WHERE NOT EXISTS` 子句后，同项目并发生成出现 `accepted=2`，恢复后再次通过。反证仅修改 SQL 子句，未触及其他逻辑。

### 4.2 P1-39-BE-2：apply/reject 状态机竞争

**不变量验证**：

- pending plan 并发 apply/reject 20 轮 — `ai_plan_state_machine_v539_test.go` 通过
- 终态仅为 applied（clips 已更新）或 rejected（clips 未更新）— CAS `UPDATE...WHERE status='pending'` 保证
- applied/failed/generating 后 reject 返回 409 — `RejectAIPlanIfPending` 返回 `updated == false`，handler 查询当前状态返回 409 + 真实 status
- rejected 可幂等返回 200 — handler 在 `updated == false` 且当前 status 为 `rejected` 时返回 200
- clips 替换与 applied 同事务 — `applyAIPlanHandler` 在 `WithLock` 内同时调用 `UpdateAIPlanResult` + `ReplaceClips`
- 不允许内存对象伪造 rejected — 所有状态变更通过 SQL UPDATE
- 共享锁无嵌套死锁 — `WithLock` 仅持锁一次，无嵌套 acquire；当前实现是 Store 级全局互斥锁，跨项目短临界区会串行

**反证**：临时将 `WHERE id=? AND status='pending'` 改为 `WHERE id=?`，reject 可修改非 pending 状态（applied → rejected），恢复后再次通过。

### 4.3 P1-39-FE-1：隐藏 Tab 副作用

**不变量验证**：

- 默认剪辑 Tab 不触发 `mediaRoots` / `browse` / `probeFile` / exports 查询 / `/api/storage/details` / 素材进度 WebSocket — `EditorPage.test.tsx` 四个聚焦测试 + Chromium 网络监听通过
- 进入素材 Tab 后启动对应副作用 — 条件挂载确保组件 mount 时执行 useEffect
- 离开素材 Tab 后释放 WebSocket / timer / 监听器 / 异步序号 — 组件 unmount 触发 cleanup
- 不使用 `display:none` — `EditorPage.tsx` 改为 `{activeTab === "src" && (...)}`
- EditorPage 自身 sources / clips / markers / health / 项目存储告警属合法基线 — 测试未误禁

**反证**：临时恢复 `display:none` 写法，默认 Tab 触发素材请求，测试失败；恢复条件挂载后再次通过。

### 4.4 P1-39-UI-1：44px 触控 + 响应式

**真实控件测量**（非 CSS 变量）：

- 384×792 DPR 1 — 6 Tab 共 181 控件（39/33/37/23/32/17），0 失败，0 横向溢出
- 375×812 DPR 3 — 6 Tab 共 181 控件（39/33/37/23/32/17），0 失败，0 横向溢出
- 1024×768 桌面 `.phone` — 6 Tab 共 181 控件（39/33/37/23/32/17），0 失败，0 横向溢出
- 总计 18 组测量，0 失败控件，0 页面溢出，0 `.phone` 溢出
- 六个 Tab 一行完整显示，无截断
- 项目列表"新建"按钮不换行
- 测量目标：`button` / `select` / 可点击 `input` / `[role=button]` / `[role=tab]`，使用 `getBoundingClientRect()` 真实宽高

**反证**：临时将 `PreviewPlayer.tsx` 隐藏控制栏按钮 `width: 44` 改为 `width: 24`，浏览器测量发现 1 项失败（24×24 < 44×44），恢复后再次通过。

### 4.5 P1-39-PWA-1：当前缓存优先

**行为验收**：

- 当前和旧缓存同时包含 `/` 或 `index.html`，网络失败且旧缓存先创建时，返回当前缓存 — `pwa.test.ts` `网络失败且旧缓存先创建时仍优先返回当前版本首页` 通过
- 当前缓存缺失时按数值版本确定性回退最近旧版本 — `当前缓存缺失时按数值版本回退最近旧版本` 通过
- `v5.10` 必须新于 `v5.9`（数值比较，非字典序）— `版本号数值比较 v5.10 新于 v5.9` 通过
- 哈希静态资源保持 CacheFirst — `sw.js` 哈希资源路径走 `caches.match` 优先
- `/api/` `/files/` `/exports/` 保持 NetworkOnly — `sw.js` 路径前缀检查
- 当前缓存版本精确为 `v5.39-pwa-20260727` — `pwa.test.ts` 正则断言 `const CACHE_NAME = 'v5.39-pwa-20260727'`
- 测试执行 CacheStorage/fetch 行为，源码字符串匹配仅作补充 — `pwa.test.ts` 使用 `loadServiceWorker(caches, fetch)` 真实模拟

**反证**：临时反转当前缓存与旧缓存的优先级，测试失败（返回旧版本首页），恢复后再次通过。

### 4.6 P1-39-ERR-1：生产 UI 错误脱敏

**回归用例**：后端错误 `disk full at C:\secret\data\editor.db`

**验收**：

- SourceLibrary、StoragePanel、共享路径生产 UI 不出现 `C:\secret` / 数据库名 / 堆栈 — `SourceLibrary.test.tsx` 19 项 + `StoragePanel.test.tsx` 42 项通过
- 用户只看到稳定中文错误类型 + 可执行恢复建议 — `formatError` 返回 `${errorType}：${recoveryTip}`
- 原始错误仅 DEV 守卫输出 — `import.meta.env.DEV && rawError != null` 时 `console.error`
- 部分成功时成功内容走 `onSuccess`，失败内容单独走 `onError` — `ExportPage.tsx` 部分成功路径已分隔
- 失败不出现在绿色成功 toast — 错误 toast 与成功 toast 走不同状态
- 409 使用结构化 `ApiError.status` — `api.ts` `ApiError` 类型含 `status` 字段
- 不改变后端既有错误枚举或无关 UI — 仅前端 `formatError` 包装

**反证**：临时移除 `formatError` 的 DEV 守卫，原始错误字符串出现在生产 UI，测试失败；恢复守卫后再次通过。

## 5. 阶段 5 回归修复 TDD（RED → GREEN → REFACTOR）

### 5.1 RED（前任 Agent 已建立）

- `internal/api/ai_plan_async_test.go` `TestGenerateAIPlanConcurrentSingleFlight` — 复现同项目并发生成 `accepted=2`
- `internal/api/ai_plan_state_machine_v539_test.go` `TestRejectAIPlanStateMachineConcurrent` — 复现 reject 可修改非 pending 状态
- `web/src/EditorPage.test.tsx` 四个聚焦测试 — 复现默认剪辑 Tab 触发素材/导出副作用
- `web/src/pwa.test.ts` 21 项 — 复现旧缓存先创建时返回旧版本
- `web/src/SourceLibrary.test.tsx` / `StoragePanel.test.tsx` — 复现原始路径泄露

### 5.2 GREEN（前任 Agent 已实现，本阶段复核确认）

- BE-1：`internal/store/store.go` `CreateGeneratingAIPlanIfAbsent` 使用 `INSERT...SELECT...WHERE NOT EXISTS` + `RowsAffected` 判断 `created`
- BE-2：`internal/store/store.go` `RejectAIPlanIfPending` 使用 `UPDATE...WHERE id=? AND status='pending'` + `RowsAffected` 判断 `updated`
- FE-1：`web/src/EditorPage.tsx` 素材/导出 Tab 改为 `{activeTab === "src" && (...)}` 条件挂载
- UI-1：`web/src/PreviewPlayer.tsx` 隐藏控制栏按钮显式 `width: 44, height: 44`
- PWA-1：`web/public/sw.js` fetch 处理逻辑改为当前缓存优先 + 数值版本回退
- ERR-1：`web/src/utils/formatError.ts` 统一脱敏 + DEV 守卫

### 5.3 REFACTOR（本阶段确认）

- 后端 helper 命名清晰（`CreateGeneratingAIPlanIfAbsent` / `RejectAIPlanIfPending`）
- 前端条件挂载注释明确（标注 v5.39 FE-1 + 原因 + 生命周期隔离）
- PWA 缓存逻辑可读（`cacheVersion` 数值提取 + `newestCacheFirst` 排序）
- 错误处理统一入口（`formatError` 单一职责）

## 6. 阶段 6 真实 Chromium 验收

### 6.1 测试脚本

`web/scripts/browser-smoke-v539.mjs`（493 行）使用 Playwright + 本地 Chromium 真机浏览器（非 jsdom 模拟）：

- 可执行路径：`D:\Users\huang\AppData\Local\ms-playwright\chromium-1228\chrome-win64\chrome.exe`
- 浏览器版本：149.0.7827.55
- 模式：headless
- 启动参数：`--no-sandbox --disable-setuid-sandbox --disable-gpu`

### 6.2 测试流程

1. 脚本从当前 `web/dist` 启动临时 Go 服务，使用临时 `CONFIG`、临时 `data_dir` 和临时端口，结束后关闭进程并删除临时目录
2. 登录（admin/admin）→ 创建临时项目（`v539-touch-<timestamp>`）
3. 校验页面返回的 JS/CSS 与当前 `web/dist/assets` 文件 SHA-256 一致
4. 三组视口 × 六个 Tab 逐一切换，按条件等待懒加载面板和素材请求完成
5. 监听默认剪辑 Tab、素材 Tab 的 HTTP 请求和 `/ws/progress` WebSocket 生命周期
6. 每组测量：可见控件数、失败控件数（< 44 CSS px）、页面溢出、`.phone` 溢出
7. 截图存入 `docs/test-results-browser-v539/<viewport>-<tab>.png`，测试结束清理临时项目

### 6.3 测试结果

| 视口 | 控件总数 | 失败数 | 页面溢出 | `.phone` 溢出 | 截图数 |
|------|----------|--------|----------|----------------|--------|
| mobile-384-dpr1 | 181 | 0 | 0 | 0 | 6 |
| mobile-375-dpr3 | 181 | 0 | 0 | 0 | 6 |
| desktop-phone-1024 | 181 | 0 | 0 | 0 | 6 |
| **合计** | **543** | **0** | **0** | **0** | **18** |

- 状态：`PASS`
- 开始时间：见 `report-v539.json`（本轮受控服务动态端口）
- 结束时间：见 `report-v539.json`
- 项目清理：`{ ok: true, status: 200 }`
- JS 资源：`assets/index-BK-Z-eKE.js`，SHA-256 与本地 `web/dist` 一致
- CSS 资源：`assets/index-LfyvWChM.css`，SHA-256 与本地 `web/dist` 一致
- 证据 JSON：`docs/test-results-browser-v539/report-v539.json`
- 项目列表截图：`docs/test-results-browser-v539/projects-mobile-384-dpr1.png`

### 6.4 人工抽查

抽查 `docs/test-results-browser-v539/` 中 18 张截图：

- 确认截图进入编辑器（非登录页/项目列表）
- 覆盖六个 Tab（cut/move/props/ai/src/export）
- 使用当前 bundle（脚本逐项校验 JS/CSS 资源 SHA-256 与构建产物一致）

### 6.5 FE-1 网络请求验证

浏览器测试期间监控默认剪辑 Tab、素材 Tab 网络请求和 WebSocket：

- 默认剪辑 Tab 未发起 `/api/media-roots` / `/api/browse` / `/api/probe-file` / `/api/exports` / `/api/storage/details` / `/ws/progress` 请求
- 切换到素材 Tab 后发起 `/api/media-roots`、`/api/projects/:id/sources`、`/api/browse`、`/api/probe-file` 和 `/ws/progress`
- 切换离开素材 Tab 后 `/ws/progress` WebSocket 在 1 秒内关闭，无活跃连接残留

## 7. 全量软件门禁

### 7.1 软件门禁命令与退出码

| 命令 | 退出码 | 结果 |
|------|--------|------|
| `go test -tags test ./... -short -timeout 300s -count=1` | 0 | 13 包全绿 |
| `npm.cmd test`（Vitest） | 0 | 全绿（详见下表） |
| `npx.cmd tsc -b --pretty false` | 0 | 0 类型错误 |
| `npm.cmd run build` | 0 | 构建成功 |
| `npm.cmd run test:stress` | 0 | 10/10 PASS |
| `npm.cmd run verify:viz-colors` | 0 | 11 项双源一致 |
| `node.exe scripts/browser-smoke-v539.mjs` | 0 | 18 组 0 失败；当前 dist 资产哈希、网络和 WebSocket 门禁通过 |

### 7.2 Go 并发测试多轮验证

```powershell
go test -tags test ./internal/api `
  -run "AIPlan|V539|Concurrent" -count=20 -timeout 600s
```

- 退出码：1；在 `600.335s` 超时。
- 原因：匹配集合包含 `TestGenerateAIPlanTimeout`，该测试按设计等待 95 秒验证后台超时；将包含该长测试的完整集合重复 20 轮，不能在 600 秒预算内完成，不是生产代码失败。
- 单轮复核：同一集合 `-count=1 -timeout 120s` 退出码 `0`，耗时 `98.582s`，包含超时测试并通过。
- 正式多轮并发门禁：`go test -tags test ./internal/api -short -run "AIPlan|V539|Concurrent" -count=20 -timeout 600s` 退出码 `0`，`ok videoeditor/internal/api 157.836s`；`-short` 仅跳过已明确标注的 95 秒长测试，不削弱并发、状态机和错误断言。

### 7.3 前端测试分布

| 测试文件 | 用例数 | 状态 |
|----------|--------|------|
| `web/src/pwa.test.ts` | 21 | PASS |
| `web/src/SourceLibrary.test.tsx` | 19 | PASS |
| `web/src/StoragePanel.test.tsx` | 42 | PASS |
| `web/src/EditorPage.test.tsx` | 119 | PASS |
| 其他前端测试 | （基线） | PASS |

本轮最终全量 Vitest：43 个测试文件、850 个测试全部通过；仅保留 jsdom 未实现 Canvas `getContext()` 的已知环境警告。

### 7.4 控制台与 Rejection 检查

- 本轮涉及路径无 React `act(...)` warning；Vitest 仍输出 jsdom 未实现 Canvas `getContext()` 的既有测试环境警告，未将其误报为“无控制台输出”
- 无未处理 rejection
- 无生产 UI 原始错误泄露

### 7.5 独立审核回归修复

- **P2-FLAKY-1 RED**：首次新鲜压力运行 `test:stress` 为 9/10，某轮在资源竞争下等待 `a.mp4` 超过默认 1 秒。
- **根因**：`EditorPage` 的素材面板为条件挂载/懒加载路径，资源竞争时默认 `waitFor` 超时过短；不是业务断言错误。
- **GREEN**：仅将该单项 `waitFor` 调用超时提升为 10 秒，保留原有素材文本断言，不改变产品代码或断言强度。
- **最终证据**：修复后 `npm.cmd run test:stress` 10/10 通过，聚焦回归测试通过。

## 8. 文档同步

### 8.1 已完成的文档 WIP 复核

| 文档 | 改动 | 复核结论 |
|------|------|----------|
| `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` | 头部版本 V11→V14 + 状态改为「功能代码已实现，完整交付验收中」+ §13 删除 O-05 拖边修剪 + 修订历史 V14 条目 | 准确：与 V13 修订历史对齐，O-05 已按 V40/切片42 决策废弃 |
| `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md` | 追加 V6（2026-07-27）归档口径同步 | 准确：V5 的 4 Tab 仅历史原型，当前权威 UI 为 6 Tab |
| `.trae/specs/v1.1-ui-revamp-source-enhance/spec.md` | 追加修订历史 V1/V2 + 标记历史 4 Tab 原型 | 准确：当前权威入口改为需求文档 V14 |

### 8.2 本阶段新增/同步的文档

- 新建：`docs/review-v5.39-development-report.md`（本报告）
- 新增：`CHANGELOG.md` `[v5.39]` 条目
- 新增：`AGENTS.md` V138 条目
- 新增：`CLAUDE.md` V138 条目

### 8.3 markdownlint 校验

**配置**：新增 `.markdownlint.json`（项目根目录），禁用 MD013（行长度，中文+URL 不适用 80 字符）+ MD060（表格列样式，项目既有表格风格混合）+ MD041（首行 H1，部分文档以 `>` 引用开头）+ MD024 siblings_only + MD033 允许 `details`/`summary`。基线验证：已通过 markdownlint-cli2 v0.23.2 校验 `docs/review-v5.37.1-report.md` 0 issues（与既有已审核报告一致）。

**校验命令**：

```powershell
$env:NPM_CONFIG_CACHE=".\.npm-cache-local"
npx markdownlint-cli2 "docs/review-v5.39-development-report.md" "docs/review-v5.37.1-report.md" ".trae/specs/v1.1-ui-revamp-source-enhance/spec.md"
```

**v5.39 新增/修改文档校验结果**（均 0 issues）：

| 文档 | v5.39 改动范围 | markdownlint 结果 |
|------|----------------|-------------------|
| `docs/review-v5.39-development-report.md` | 全文新增 | PASS（0 issues） |
| `.trae/specs/v1.1-ui-revamp-source-enhance/spec.md` | 修订历史 + 4 Tab 历史标记 + Scenario 空行修复 | PASS（0 issues） |
| `CHANGELOG.md` 第 10-100 行 `[v5.39]` 段 | 新增段 | PASS（0 issues） |
| `AGENTS.md` 第 7 行 V138 条目 | 新增条目；历史段落沿用既有格式 | 新增段落已复核；全文保留 pre-existing issues |
| `CLAUDE.md` 第 7 行 V138 条目 | 新增条目；历史段落沿用既有格式 | 新增段落已复核；全文保留 pre-existing issues |
| `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V14 修订历史 + §13 O-05 删除 | 新增/修改行 | PASS（0 issues） |
| `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md` V6 条目 | 新增 1 行 | PASS（0 issues） |

**既有历史内容 pre-existing issues（非 v5.39 引入，不在本轮修复范围）**：

| 文档 | pre-existing issues 数 | 主要规则 | 范围 |
|------|------------------------|----------|------|
| `CHANGELOG.md` | 477 | MD022/MD032/MD031 | 第 101 行起历史 `[v5.37.1]`~`[v5.16]` 段落 |
| `AGENTS.md` | 67 | MD022/MD032/MD031 | 第 7 行起 V134~V1 历史条目 |
| `CLAUDE.md` | 45 | MD022/MD032/MD031 | 第 7 行起 V134~V1 历史条目 |
| `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md` | 20 | MD022/MD032 | 第 50-94 行历史任务/预估段 |
| `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` | 1 | MD036 | 第 73 行 §1.2 范围 bold-as-heading（既有模式，全文多处） |

**结论**：v5.39 新增/修改的所有正式 Markdown 段落均通过 markdownlint；既有历史内容的 pre-existing issues 与 v5.37.1 基线一致（v5.37.1 报告本身在严格默认规则下也有同类 issues，但已通过独立审核），不属于本轮引入的阻断项。

### 8.4 不变项

- `docs/agent-workflow/` 保持原样（未修改、未移动、未删除）
- 既有历史 HTML 保持原样
- 后端既有错误枚举未改变

## 9. 外部门禁 BLOCKED 证据

### 9.1 PWA 安装升级

```text
BLOCKED: PWA 首次安装 + v5.36 → v5.39 升级 + 离线回退 + 恢复联网 + 后台/前台
缺失资源: 真实手机设备（Android 或鸿蒙）
检查命令: 在手机浏览器访问 http://<本机IP>:8080 并安装 PWA
恢复条件: 接入真实手机设备后执行安装升级流程
```

### 9.2 Android APK / WebView

```text
BLOCKED（实体设备门禁）: 当前 debug APK 已在 redroid Android 13 容器安装并启动，WebView 页面可见；未完成实体 Android 的登录/播放/编辑/导出/离线恢复
替代证据: `scripts/redroid-smoke-v539.ps1` 以 `192.168.192.159:5554` 连接 redroid，访问主机 `192.168.192.24:8080`；不能替代实体 Android，也未关闭原生 APK 的完整后端 E2E 门禁
缺失资源: 实体 Android 设备；当前主机服务仅提供 HTTP，而原生 App 的 API 地址设置要求 HTTPS
恢复条件: 连接实体 Android，提供授权 HTTPS 后端或受信任 HTTPS 测试环境，并执行导入/编辑/素材/导出/错误脱敏/离线恢复全链路
```

### 9.3 鸿蒙浏览器/PWA/WebView

```text
BLOCKED: 鸿蒙浏览器/PWA/WebView 完整闭环
缺失资源: 鸿蒙 4.0 设备访问
检查命令: 在鸿蒙浏览器访问 http://<本机IP>:8080
恢复条件: 接入鸿蒙 4.0+ 设备
```

### 9.4 真机性能基线

```text
BLOCKED: P-03 scrub p95 < 300ms / P-04 主线程单帧 < 16ms / P-08 一分钟 1080p/H.264 真实导出耗时
缺失资源: 真实手机设备 + 真实素材（1080p H.264 一分钟视频）
检查命令: 在真实手机上执行 docs/perf/realdevice-v1.9-plan.md 中的 P-03/P-04/P-08 用例
恢复条件: 接入真实手机设备 + 真实视频素材
```

### 9.5 NAS / 弱网 / 真实素材链路

```text
BLOCKED: 目标 NAS + 弱网 + 真实素材链路
缺失资源: NAS 设备 + 真实视频素材 + 弱网模拟环境
检查命令: 配置 NAS 媒体根目录后执行端到端浏览/导入/代理流程
恢复条件: 接入 NAS 设备 + 真实素材 + 弱网模拟器
```

### 9.6 BLOCKED 说明

外部 `BLOCKED` 不掩盖内部代码、测试、文档或本机浏览器失败。所有内部项已通过全量软件门禁与本机真实 Chromium 验收。

## 10. CodeGraph 同步

每轮代码修改后执行：

```powershell
D:\Dev\npm-global\codegraph.cmd sync
```

- 状态：已同步（`[OK] Index is up to date` + `Already up to date`）
- files: 185
- nodes: 3,093
- edges: 7,826
- database: 10.78 MB
- pending files: 0

## 11. 交付前自审

| 自审项 | 答案 |
|--------|------|
| 六个 P1 是否都有可重复 RED、GREEN 和临时撤销反证？ | 是（详见 §4.1-§4.6） |
| BE-1 是否由数据库原子性保证？ | 是（INSERT…SELECT…WHERE NOT EXISTS） |
| BE-2 是否不存在死锁、伪造状态和 clips/status 不一致？ | 是（CAS + 共享锁 + 同事务） |
| 默认剪辑 Tab 是否真的没有隐藏副作用？ | 是（条件挂载 + 四个聚焦测试 + 浏览器网络监控） |
| 浏览器脚本是否测量真实控件而非变量？ | 是（`getBoundingClientRect()` 真实宽高） |
| PWA 是否在旧缓存先创建时仍返回当前首页？ | 是（`pwa.test.ts` 第 159 行测试通过） |
| 生产 UI 是否不显示敏感原始错误？ | 是（`formatError` DEV 守卫 + 19+42 项测试通过） |
| 全量 Go、Vitest、tsc、build、stress、颜色同步是否取得最终退出码？ | 是（全部 exit 0） |
| 文档是否准确区分已实现、已验证和外部 BLOCKED？ | 是（详见 §8 + §9 + §12） |
| `docs/agent-workflow/` 是否保持原样？ | 是 |
| CodeGraph 是否已同步且没有 pending files？ | 是 |
| 是否按用户授权仅执行本地 Git commit，且未执行 push/tag/分支/reset/清理？ | 是：已执行本地 commit，其他 Git 操作均未执行 |

## 12. 状态判定

- 内部代码、测试、文档、本机真实 Chromium 验收：全部通过
- 独立审核：已完成；发现并修复 P2-FLAKY-1，复测通过
- 外部门禁：5 项 BLOCKED（PWA 真机升级 / Android APK / 鸿蒙 / 真机性能 / NAS 真实素材）

**状态**: `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`

## 13. 修改文件清单

### 13.1 生产代码

- `internal/api/api.go`
- `internal/store/store.go`
- `web/public/sw.js`
- `web/src/EditorPage.tsx`
- `web/src/ExportPage.tsx`
- `web/src/GroupToolbar.tsx`
- `web/src/PreviewPlayer.tsx`
- `web/src/ProjectsPage.tsx`
- `web/src/SourceBrowser.tsx`
- `web/src/SourceLibrary.tsx`
- `web/src/StoragePanel.tsx`
- `web/src/Timeline.tsx`
- `web/src/api.ts`
- `web/src/app.css`

### 13.2 测试代码

- `internal/api/ai_plan_async_test.go`
- `internal/api/ai_plan_state_machine_v539_test.go`（新增）
- `web/src/EditorPage.test.tsx`
- `web/src/ExportPage.test.tsx`
- `web/src/GroupToolbar.test.tsx`
- `web/src/SourceLibrary.test.tsx`
- `web/src/StoragePanel.test.tsx`
- `web/src/api.test.ts`
- `web/src/pwa.test.ts`

### 13.3 浏览器验收

- `web/scripts/browser-smoke-v539.mjs`（受控服务/资产哈希/网络生命周期验收）
- `web/scripts/browser-smoke-v539.test.mjs`（脚本契约回归测试）
- `scripts/redroid-smoke-v539.ps1`（redroid 5554 替代验收脚本）
- `docs/test-results-browser-v539/`（新增，1 JSON + 19 PNG + 2 markdownlint 证据文本）

### 13.4 文档

- `docs/agent-prompt-v5.39.md`（新增）
- `docs/agent-prompt-v5.39-takeover.md`（新增）
- `docs/review-v5.39-development-report.md`（追加 V8，本报告）
- `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`
- `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md`
- `.trae/specs/v1.1-ui-revamp-source-enhance/spec.md`
- `CHANGELOG.md`（追加 `[v5.39]`）
- `AGENTS.md`（追加 V140）
- `CLAUDE.md`（追加 V140）
- `.markdownlint.json`（新增，markdownlint 配置，MD013/MD060/MD041 的全局兼容配置；本轮新增/修改正式文档已单独通过 markdownlint）

### 13.5 其他

- `docs/agent-workflow/`（新增，用户私有，未修改）

## 14. 非目标

- 执行 Git push / tag / 分支 / reset / clean / 历史改写；本轮本地 commit 仅按用户明确授权执行
- 将外部门禁 BLOCKED 误报为内部代码阻断
- 重新审核 v5.20-v5.37.1 已闭合 P0/P1/P2 项（除非发现新关联问题）
- 修复与本任务无关的 P2
- 下载安装 JDK / Android Studio / SDK / 驱动 / 证书
- 提交 cookies.txt / 向 5555 推送 apk / push tag
- 新增产品功能
- 改变后端既有错误枚举
- 改动 `docs/agent-workflow/` 或既有历史 HTML

## 15. 交接

保留未纳入外部 PASS 声明的验收边界，等待实体设备/NAS/账号条件就绪后继续执行。建议下一阶段：

- PWA 真机安装升级与缓存回退矩阵
- Android APK/WebView 与鸿蒙浏览器/PWA/WebView 端到端验收
- 真机性能基线 P-03/P-04/P-08
- NAS、弱网和真实素材链路
- 外部验收证据回填后再决定后续提交或发布操作

## 16. V4 本轮新鲜复核（2026-07-29）

本节记录 2026-07-29 在基线 HEAD `5a5dadad3723a281a41e9237322c0660b230c3e7` 上重新取得的证据，不能用历史报告或前任 Agent 声明替代；它不是当前 HEAD `c726927` 的新鲜证据。主工作流仍为 `codex-engineering-workflows` / `code-review-bugfix`，按范围确认、结构化审核、系统化调试、TDD 修复、外部阻断验收、最终验证顺序执行。本轮没有执行任何 Git 写操作，也没有修改 `docs/agent-workflow/`。

### 16.1 范围与一致性

- 已重新读取根目录 `AGENTS.md`、本报告、需求 V14、路线图 V6、`.trae` 当前 spec 与 `CHANGELOG.md`，并检查当前代码、测试、文档和 UI。
- 需求 V14、路线图 V6 与当前 `EditorPage.tsx` 均以六个入口为权威：剪辑 `cut`、移动 `move`、属性 `props`、AI `ai`、素材 `src`、导出 `export`。`.trae` 中的四 Tab 内容已确认是历史原型标记，未将其误当作当前 UI。
- 当前工作区保留既有未跟踪 `docs/agent-workflow/` 与 `docs/test-results-browser-v539/markdownlint-v539-raw.txt`，没有重置、覆盖或清理。

### 16.2 本轮问题分级

| 级别 | 发现数 / 未闭合 | 结论 |
|------|------|------|
| P0 | 0 | 未发现新的内部 P0。 |
| P1 | 1 | `P1-39-AUDIT-ERR-1` 导出探测失败 500 响应泄露 proxy 绝对路径，已修复并验证。 |
| P2 | 1 / 0 | `P2-39-DOC-1` 文档摘要残留 `AGENTS/CLAUDE V136`，已统一为 V137 并复核无残留。导出历史中的 `last_error` 技术详情仍按 v5.16 约定作为已认证用户的日志入口，本轮未改变该既有契约；若后续要求隐藏路径，应单独定义范围和验收标准。 |

### 16.3 P1-39-AUDIT-ERR-1：导出探测错误路径泄露

**触发条件**：导出请求使用 proxy 回退，proxy 文件存在但探测函数返回错误。

**RED 复现**：扩展 `internal/api/api_test.go:6500` 的 `TestExportProxyFallbackProbeFails`，执行：

```text
go test -tags test ./internal/api -run '^TestExportProxyFallbackProbeFails$' -count=1 -timeout 120s
```

退出码 `1`。实际响应包含 `export probe failed: export: probe failed for proxy C:\Users\huang\AppData\Local\Temp\...\proxy.mp4: probe failed`，同时暴露绝对路径且不是通用错误消息。

**根因确认**：`internal/api/api.go:1390` 直接拼接 `werr.Error()`；`werr` 来自探测 goroutine 的包装错误，包含 proxy 路径。该结论由失败回归断言和源码追踪共同确认，不是猜测。

**GREEN 修复**：改为 `logInternalError("export probe", werr)`。完整错误只写服务端日志，客户端响应固定为 `{"error":"internal error"}`；仅改一行生产代码。

**验证**：

- 同一回归测试退出码 `0`；断言确认响应不含 `proxyPath` 且错误值严格为 `internal error`。
- `TestNoInternalServerErrorLeaksErrError` 及相邻 API/AIPlan/V539/Concurrent 测试退出码 `0`。
- 全量 Go 测试退出码 `0`，未削弱既有断言或错误枚举。

### 16.4 P2-39-DOC-1：修订号文档漂移

**触发条件**：本轮已追加 `AGENTS.md` / `CLAUDE.md` V137，但报告历史摘要和 CHANGELOG 的 v5.39 文档清单仍标为 V136。

**根因确认**：文档同步清单是上一轮 V136 的快照，追加 V137 时未同步所有摘要引用；属于文档一致性问题，不影响运行时代码。

**修复与验证**：将当前报告和 CHANGELOG 中的 V136 摘要引用统一为 V137，并将报告文档同步项更新为 V4；`rg -n 'AGENTS/CLAUDE V136|AGENTS\.md V136|CLAUDE\.md V136' docs/review-v5.39-development-report.md CHANGELOG.md` 无匹配，退出码 `0`。该 P2 已闭合，未放宽任何验收标准。

### 16.5 最终验证命令与结果

| 命令 | 结果 |
|------|------|
| `go test -tags test ./... -short -timeout 300s -count=1` | 退出码 `0`；13 个内部测试包通过。 |
| `go test -tags test ./internal/api -run 'AIPlan\|V539\|Concurrent' -count=20 -timeout 600s` | 退出码 `1`（600.383s 超时）；不是断言失败。宽正则包含多个慢路径，不能记为 PASS。 |
| `TestGenerateAIPlanConcurrentSingleFlight -count=20` | 退出码 `0`。 |
| `TestApplyRejectConcurrentStateInvariant -count=1` | 退出码 `0`；测试内部 20 轮。 |
| `TestExportCancelConcurrentNoPanic -count=20` | 退出码 `0`。 |
| `cd web && npm.cmd test` | 退出码 `0`；43 files / 850 tests。保留 jsdom Canvas `getContext` 未实现提示。 |
| `cd web && npx.cmd tsc -b --pretty false` | 退出码 `0`。 |
| `cd web && npm.cmd run build` | 退出码 `0`；Vite 8.0.16，当前 JS 333446 bytes。 |
| `cd web && npm.cmd run test:stress` | 退出码 `0`；119 tests × 10 轮，10/10 PASS。 |
| `cd web && npm.cmd run verify:viz-colors` | 退出码 `0`；11 项双源颜色约束通过。 |
| `cd web && npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | 退出码 `0`；3/3 契约测试通过。 |
| `cd web && node.exe scripts/browser-smoke-v539.mjs` | 退出码 `0`；Chromium 149.0.7827.55，3 视口 × 6 Tab = 18 组，543 控件，失败 0，页面/`.phone` 溢出 0；报告 `docs/test-results-browser-v539/report-v539.json`。 |
| `git diff --check` | 退出码 `0`；仅有 Git 将 LF 转换为 CRLF 的提示，无 whitespace error。 |

浏览器脚本使用当前 `web/dist`、自建临时 Go 服务、临时数据目录、动态端口和条件等待；资产 SHA-256 校验通过。默认剪辑 Tab 请求数为 0、WebSocket 数为 0；切入素材 Tab 后建立素材请求和 WebSocket，离开后 WebSocket 关闭。

### 16.6 外部阻断矩阵

| 验收项 | 状态 | 当前证据、缺失资源与下一步 |
|------|------|------|
| PWA 真机安装、升级、旧缓存回退 | BLOCKED | `pwa.test.ts` 与受控 Chromium 仅覆盖模拟/桌面行为；缺少实体 Android/iOS 设备，未安装、升级或伪造结果。下一步需要实体设备、已安装旧版本和可控网络。 |
| Android APK/WebView 构建与真实设备 | BLOCKED（主机子项 PASS） | 当前 `web/dist` 经 `cap copy android` 退出码 `0`，JDK 21 + SDK 下 `android\gradlew.bat assembleDebug --no-daemon --rerun-tasks` 退出码 `0`；APK 4,281,334 bytes，SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`。adb 目标是 `redroid13_x86_64` 容器，未安装或改写设备；缺少真实 Android 手机和 WebView 设备证据。 |
| 鸿蒙浏览器/PWA/WebView | BLOCKED | `hdc` 不可用且无鸿蒙设备；Chromium 结果不能替代鸿蒙浏览器/WebView。下一步需要鸿蒙 4.x 设备、hdc 和真实链路。 |
| 真机性能 P-03/P-04/P-08 | BLOCKED | 缺少实体设备与真实 4K/H.264 一分钟素材。`web/perf/bench-render.ts` 仅得到 `PASS-MOCK-INSUFFICIENT`，以非零码要求真机复核；不能据此宣称 P-04，P-03/P-08 亦未闭合。下一步需要按 V14 阈值采集 scrub p95、主线程帧耗时和真实导出时长。 |
| NAS、弱网、真实素材链路 | BLOCKED | 当前受控浏览器仅使用本机临时服务和工作区 fixture；`media` 目录 8 个文件不是外部真实素材，未提供 NAS/SMB 目标、弱网链路或账号。路径校验、并发测试和本机网络生命周期检查只能作为替代证据。下一步需要授权的测试 NAS、弱网注入方案、真实素材与测试账号。 |

外部条件阻断不等同于内部代码失败；缺失资源、替代检查和不能宣称通过的原因均已单独记录，未提交 cookies、凭据或外部验收结果。

### 16.7 CodeGraph、工作区与交接

- CodeGraph 最终 `status` 退出码 `0`、`sync` 退出码 `0`（Already up to date）：files `185`、nodes `3,093`、edges `7,827`、database `10.78 MB`、pending `0`，索引为 up to date。
- 当前工作区保留本轮修改、浏览器证据更新及既有未跟踪项；本次审核未执行 `git add`、`commit`、`push`、`tag`、分支操作、reset 或清理。
- 本报告不是“独立审核通过”结论。开发结果应交给另一位独立审核 Agent，重点复核 P1-39-AUDIT-ERR-1、导出 `last_error` 契约边界、宽正则并发超时解释、当前浏览器证据和外部阻断矩阵。

## 17. V5 当前审核收口

### 17.1 已修复的内部阻断

| 编号 | 根因 | 最小修复 | 验证 |
|------|------|----------|------|
| P2-V539-TC-1 | `v5.13-5b` 只等待按钮文案，初始化未完成时按钮仍禁用，点击不会触发转移；两处受控 Promise 解析后未等转移状态收敛。 | 点击前等待 `transfer-button` 可用；解析后等待其恢复可用。 | 首次全量曾 2 用例失败；修复后目标 3 用例通过、StoragePanel 单文件连续 5/5、前端全量 850/850。 |
| P2-V539-UIE-1 | 素材页脚本把骨架消失当作数据完成，首个 384px 视口曾只测得 13 个控件。 | 以 `全选视频` 列表操作控件作为条件等待，并新增脚本契约。 | RED 契约失败；GREEN 3/3。重新 Chromium 验收三视口素材页均为 32 控件，18 组总计 543，失败/溢出均为 0。 |

### 17.2 当前软件与 UI 门禁

- Go 全量测试：13 包通过；导出探测脱敏定向回归通过。
- 前端：`npm.cmd test` 43 文件/850 用例通过；`tsc`、生产构建、`test:stress` 10/10、颜色双源校验均通过。
- 受控 Chromium 149.0.7827.55：3 视口 × 6 Tab = 18 组，`39/33/37/23/32/17` 控件每视口，失败控件 0、页面和 `.phone` 溢出 0；默认剪辑 Tab 无素材/导出副作用，离开素材 Tab 后 WebSocket 已关闭。
- 需求 V14、路线图 V6 和 `.trae` 原型将当前权威 UI 一致定义为 6 Tab；静态源码与上述运行时验收一致。

### 17.3 交付判定

内部代码、文档、受控 Chromium UI 与软件门禁均已通过，可进入外部验收阶段；PWA 真机升级、Android/WebView 真机、鸿蒙、真机性能、NAS/弱网/真实素材五项仍为外部条件阻断，不能据当前证据宣称完整交付。

## 18. V6 外部验收复核（2026-07-30）

### 18.1 当前可执行替代检查

| 检查 | 原始命令与退出码 | 当前结果 |
|------|------------------|----------|
| 前端全量 | `cd web && npm.cmd test` → `0` | 43 files / 850 tests；jsdom Canvas `getContext` 仅为已知环境提示。 |
| StoragePanel 稳定性 | `cd web && npm.cmd run test:flake:storage` → `0` | 连续 5/5 通过，0 超时。 |
| PWA 契约 | `cd web && npx.cmd vitest run src/pwa.test.ts --reporter=verbose` → `0` | 21/21；覆盖当前缓存优先、上一版本数值回退、动态资源不缓存、立即激活。 |
| 当前 dist 浏览器 | `cd web && npm.cmd run build` → `0`；`cd web && node.exe scripts/browser-smoke-v539.mjs` → `0`；契约测试 → `0` | Chromium `149.0.7827.55`，3 视口 × 6 Tab = 18 组，543 控件，失败/页面溢出/`.phone` 溢出均为 0；JSON 的 JS `333446` bytes / CSS `4426` bytes 哈希与当前 dist 一致。 |
| Android 主机资源同步 | `web\node_modules\.bin\cap.cmd copy android`（仓库根目录）→ `0` | 当前 dist 已复制到 Android assets。错误工作目录 `cd web` 下同名命令退出 `1`（platform not added），已纠正为仓库根目录命令。 |
| Android 构建环境诊断 | 默认 Java 8 执行 Gradle → `1`（AGP 要求 JVM ≥11）；JDK 21 但未设置 SDK → `1`（SDK location not found） | 失败均为本机环境配置，不是 APK 代码结论。 |
| Android 主机构建 | `$env:JAVA_HOME='D:\Dev\Tools\MicrosoftOpenJDK21\jdk-21.0.11+10'; $env:Path="$env:JAVA_HOME\bin;$env:Path"; $env:ANDROID_HOME='D:\Dev\Android\sdk'; $env:ANDROID_SDK_ROOT='D:\Dev\Android\sdk'; android\gradlew.bat assembleDebug --no-daemon --rerun-tasks` → `0` | APK 4,281,334 bytes，SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`。 |
| Android 目标只读检查 | `adb devices -l` → `0`；`adb -s 192.168.192.159:5556 shell pm path com.newdocketcut.app` → `1` | 目标为 `redroid13_x86_64` / Android 13 / x86_64，包未安装；未执行 `adb install`。 |
| P-04 替代基准 | `cd web && npx.cmd tsx perf/bench-render.ts` → 实际进程退出码 `2` | `PASS-MOCK-INSUFFICIENT`，mock p95 `0.00ms` 仅为 JS 分发下界，不是实体设备渲染 PASS。 |

### 18.2 五项外部门禁矩阵

| 门禁 | 环境/素材 | 结论 | 缺失资源与不可宣称通过的原因 |
|------|-----------|------|--------------------------------|
| A PWA 真机安装、升级、旧缓存回退 | 当前主机 Chromium 149.0.7827.55；PWA 契约 21/21；无实体设备、无旧版本已安装实例、无可控离线网络 | **BLOCKED** | 模拟缓存测试和桌面浏览器不能证明 Android/iOS 安装、升级、旧缓存回退和离线启动。需实体 Android/iOS、旧版本安装包/已安装实例、可控网络，并保存安装/升级/离线截图与日志。 |
| B Android APK/WebView 端到端 | APK 如上；adb 设备 `redroid13_x86_64`，Android 13，x86_64；`adb shell pm path com.newdocketcut.app` 退出码 `1`，未安装 | **BLOCKED（主机子项 PASS）** | redroid 是容器，不是实体 Android；未执行安装、导入、剪辑、素材、导出或真机错误脱敏链路。需实体 Android 手机和 WebView 版本，记录 APK 指纹、设备信息、端到端截图/日志。 |
| C 鸿蒙浏览器/PWA/WebView | `hdc` 不可用；无鸿蒙 4.x 设备；Chromium 结果不能替代鸿蒙运行时 | **BLOCKED** | 缺鸿蒙设备、hdc、浏览器/PWA/WebView 版本和端到端素材链路，不能宣称通过。 |
| D 真机性能 P-03/P-04/P-08 | ffprobe：`media/1.mp4` 与 `2.mp4` 为 H.264 3840×2160、30fps、41.001667s，二者 SHA-256 均为 `7A315FE5B77061D77A14672FC0702472B446E305C3108DE017541B1FB3E21CA8`；`test-1080p-realistic.mp4` 为 H.264 1920×1080、30fps、60s、SHA-256 `E788FA52CE073A578203AEFE99CFF4D37C28CFC485D9189B2C2530DA51ABDA97`；不存在已确认的真实 4K/H.264 一分钟素材；P-04 mock 实际退出码 2 | **BLOCKED** | 当前素材不能同时满足“真实 4K/H.264 一分钟”条件；无实体设备，未采集 scrub p95、真实主线程单帧和真实导出耗时。需符合条件素材、实体设备、编码器/浏览器版本、P-03/P-04/P-08 原始数据和截图/录屏。 |
| E NAS/弱网/真实素材链路 | 工作区 fixture 仅本机；`Get-SmbConnection` 退出为拒绝访问；无授权 NAS/SMB、弱网注入、账号；Chromium 仅访问临时服务 | **BLOCKED** | 未验证 NAS 路径安全、转移、导出、恢复和弱网重试；不能用本机 fixture、路径单测或旧报告替代真实链路。需授权 NAS/SMB、测试账号、弱网注入方案和真实素材指纹。 |

### 18.3 本轮新问题与修复

| 编号 | 级别 | 触发与根因 | 修复与验证 |
|------|------|------------|------------|
| P2-V539-DOC-2 | P2，已闭合 | 本轮实测全量为 850/850，但 V5 报告与 CHANGELOG 仍写 849；CHANGELOG 还把 V4 记录的宽正则并发命令超时写成退出码 0；V4 历史段落将历史基线称为“当前 HEAD”。 | 更新报告/CHANGELOG 为 850，修正宽正则并发命令为 600.383s 超时/退出码 1，历史段落改为明确的 2026-07-29 基线语境；追加本 V6/V138 证据。未改生产行为，未放宽验收标准。 |
| P2-V539-TEST-2 | P2，已闭合，非生产缺陷 | 非 short 的 AIPlan/V539/Concurrent 20 轮集合包含设计上 95 秒的 `TestGenerateAIPlanTimeout`，实测在 600.335s 超时；单轮及 short 多轮均可通过。 | 将报告中的多轮结论改为可复现的 `-short -count=20` 证据，并保留非 short 单轮验证；未修改测试断言或生产行为。 |

### 18.4 状态、CodeGraph 与 Git 边界

- 当前交付状态：`DONE_WITH_EXTERNAL_BLOCKERS`；五项均缺少至少一个真实外部条件，不满足 `READY_FOR_DELIVERY`。
- CodeGraph 当前 `status` 退出码 `0`：files `185`、nodes `3,093`、edges `7,826`、database `10.78 MB`、pending `0`；本轮 `sync` 退出码 `0`（Already up to date）。
- 本轮文档/测试/证据修改后已执行 CodeGraph `status` 与 `sync`；未修改 `docs/agent-workflow/`，保留其未跟踪状态和原始 lint 日志。
- 本轮明确未执行 `git add`、`commit`、`push`、`tag`、分支、reset 或清理操作。

## 19. V7 新增 redroid 目标复核（2026-07-31）

### 19.1 复核范围与原始证据

| 检查 | 原始命令与退出码 | 实际结果 |
|------|------------------|----------|
| 主机可达性 | `Test-Connection 192.168.192.159 -Count 2` → `0` | ICMP 两次均为 `True`。 |
| ADB TCP 端口 | 3 秒 TCP 探测 `192.168.192.159:5554` → `0` | `tcp_open=False`；端口未建立连接。 |
| ADB 连接 | `adb connect 192.168.192.159:5554` → 工具进程 `0` | ADB 文本明确为 `cannot connect ... 由于目标计算机积极拒绝，无法连接。 (10061)`；该 ADB 版本在失败时仍返回 0，不能据此判定连接成功。 |
| ADB 设备列表 | `adb devices -l` → `0` | 仅有表头，无任何设备。 |
| 设备查询 | `adb -s 192.168.192.159:5554 shell getprop ...` → `1` | `device ... not found`；未取得型号、Android 版本、API、ABI、分辨率或路由。 |
| 浏览器与 WebView 查询 | `pm list packages` / `dumpsys webviewupdate` | 未执行成功；端点不可达，不能确认 Firefox、X 浏览器或 WebView 版本。 |

### 19.2 系统化调试记录

- 触发条件：将用户提供的 `192.168.192.159:5554` 作为 Android/redroid ADB 目标连接。
- 最小复现：执行 `adb connect 192.168.192.159:5554`，随后执行 `adb devices -l`；重复连接仍得到 Windows socket 错误 10061，设备列表为空。
- 根因结论：已确认是目标 TCP 5554 端口当前拒绝连接；尚不能进一步确认 redroid 服务未启动、端口映射变更或防火墙拦截，以上均属于未验证假设，不作为产品缺陷。
- 修复：无产品代码修复；这是外部测试资源可达性阻断。
- 验证：未执行 `adb install`，未改变目标设备状态，也未宣称 APK/WebView/浏览器通过。

### 19.3 外部矩阵增量与下一步

- B Android APK/WebView 端到端：仍为 **BLOCKED**。新增目标可达前不能安装当前 APK（SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`），不能确认 WebView、Firefox、X 浏览器或导入/剪辑/素材/导出/错误脱敏链路。
- P0/P1/P2：本轮新增内部缺陷 `0/0/0`；`192.168.192.159:5554` 属于外部条件阻断，不降级为 P2 产品缺陷。
- 解除条件：启动并暴露该 redroid 的 ADB TCP 5554，使 `adb connect` 输出 connected 且 `adb devices -l` 显示 `device`；随后才能执行 APK 安装、启动、UI/日志与浏览器替代检查。即使完成，redroid 仍只能作为 Android 容器替代证据，不能替代实体 Android 或鸿蒙设备门禁。
- 本轮未执行 Git 写操作；`docs/agent-workflow/` 未修改。

## 20. V8 redroid 5554 外部替代检查（2026-08-02）

### 20.1 范围、环境与原始证据

本轮使用用户提供的 redroid `192.168.192.159:5554`，redroid 访问本机地址为 `192.168.192.24`。测试服务由 `scripts/redroid-smoke-v539.ps1` 在当前工作区临时启动，服务健康检查通过后自动停止；没有假设本机已有服务，也没有使用旧 dist 资产或固定 sleep 作为页面完成条件。密码只通过运行时环境变量传入，没有写入脚本、日志或文档。

| 检查 | 原始命令与退出码 | 实际结果 |
|------|------------------|----------|
| ADB 连接 | `adb connect 192.168.192.159:5554` → `0` | 输出 `connected`；`adb devices -l` 显示 `device`、型号 `redroid13_x86_64`、产品 `redroid_x86_64`。 |
| 设备只读信息 | `adb shell getprop` / `wm size` / `ip route` → `0` | Android 13 / API 33 / x86_64 / `720x1350`；WebView 为 `com.android.webview 125.0.6422.113`。 |
| 浏览器只读信息 | `pm list packages` / `dumpsys package` → `0` | Firefox `153.0`；X Browser Pro `5.5.3`，均可解析 VIEW Activity。 |
| 主机服务 | `go run ./cmd/server` + `GET http://127.0.0.1:8080/health` → `0` | 健康检查第 2 次轮询通过；监听 `:8080`。 |
| redroid 到主机网络 | `adb shell toybox nc -w 3 192.168.192.24 8080` → `0` | TCP 通路成立；浏览器随后访问 `http://192.168.192.24:8080`。 |
| APK 安装 | `adb -s 192.168.192.159:5554 install -r android/app/build/outputs/apk/debug/app-debug.apk` → `0` | 输出 `Success`；APK 4,281,334 bytes，SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`。 |
| 原生 WebView 启动 | `adb shell am start -W -n com.newdocketcut.app/.MainActivity` → `0` | Activity 状态 `ok`；UIAutomator 看到 `com.newdocketcut.app` 的 `android.webkit.WebView` 和“手机视频编辑器”。 |
| Firefox PWA | 受控脚本启动/VIEW 导航 → `0` | 地址栏、导航和当前 PWA 页面文本均可见。 |
| X Browser PWA + 登录 | 受控脚本启动/VIEW 导航/运行时凭据登录 → `0` | 地址栏、导航、PWA 页面和登录后“项目”页均可见；脚本最终退出码 `0`。ADB 输入属于自动化替代证据，不等同人工触摸/键盘验收。 |

### 20.2 系统化调试与测试脚本修复

| 编号 | 级别 | 触发条件、实际输入与结果 | 根因与修复 | 验证 |
|------|------|--------------------------|------------|------|
| P2-V539-TEST-1 | P2，已闭合，非生产缺陷 | 运行时密码通过环境变量传入后，首次脚本运行退出码仍为 `0`，但 UI 未进入项目页；API 同一服务用相同账号返回 HTTP `200`。随后 UI 字段长度显示用户名被历史输入累加，密码框和登录按钮坐标在键盘滚动后变化。 | redroid X Browser 保留表单状态，脚本直接追加文本；键盘弹出后复用旧坐标，坐标点击未稳定命中。修复脚本：输入前移动到末尾并删除旧文本；每次键盘收起后重新读取字段坐标；密码框使用 Enter 触发提交；登录失败返回非零退出码。 | 脚本重新运行：网络探测、APK/WebView、Firefox、X Browser 和登录后项目页全部通过，最终退出码 `0`；无生产代码修改。 |

### 20.3 外部阻断矩阵增量

| 门禁 | 本轮新增证据 | 最终结论 | 仍缺少的条件 |
|------|--------------|----------|--------------|
| A PWA 真机安装、升级、旧缓存回退 | Firefox/X Browser 在 redroid 上访问当前 HTTP PWA 并完成登录 | **BLOCKED** | redroid 容器不能证明实体手机安装、升级、旧缓存回退、离线恢复。 |
| B Android APK/WebView | 当前 APK 在 redroid 安装/启动，WebView 可见；浏览器侧登录后项目页通过 | **BLOCKED（替代子项 PASS）** | redroid 不是实体 Android；原生 APK 当前只能看到 WebView 壳，HTTP 服务不满足原生 App HTTPS API 设置，尚未完成真实素材导入/编辑/导出/离线恢复。 |
| C 鸿蒙浏览器/PWA/WebView | 无新增鸿蒙设备证据 | **BLOCKED** | 鸿蒙设备、浏览器/PWA/WebView 版本与端到端素材链路。 |
| D 真机性能 P-03/P-04/P-08 | redroid 仅完成启动/访问/登录；没有真实手机性能采集 | **BLOCKED** | 实体设备、符合要求的真实素材、P-03/P-04/P-08 原始测量。 |
| E NAS/弱网/真实素材链路 | redroid 使用本机 HTTP 服务；未接入 NAS/弱网/真实素材 | **BLOCKED** | 授权 NAS/SMB、弱网注入、测试账号和真实素材指纹。 |

### 20.4 状态、CodeGraph 与 Git 边界

- 本轮新增内部问题分级：P0/P1/P2 = `0/0/2`；两个 P2 均为测试/验证方法问题，已闭合，不是生产代码缺陷。
- 当前交付状态仍为 `DONE_WITH_EXTERNAL_BLOCKERS`；redroid 替代证据不能将实体 Android、鸿蒙、PWA 真机、真机性能或 NAS 外部门禁改为 PASS。
- CodeGraph `status` 退出码 `0`、`sync` 退出码 `0`，索引 up to date，pending `0`；本轮最新统计 files `185`、nodes `3,093`、edges `7,826`。
- `docs/agent-workflow/` 未修改；未提交 cookies、凭据或伪造外部验收结果。Git 操作仅按用户明确授权执行本地 commit；不执行 push、tag、分支、reset 或清理。
