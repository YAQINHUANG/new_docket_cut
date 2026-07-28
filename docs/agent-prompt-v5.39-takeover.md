# v5.39 阻断项清理接管 Agent 提示词

**修订历史:**

- V1 (2026-07-28): 基于当前未提交工作区生成接管提示词，要求按 Agent Workflow
  复核既有 WIP、清理剩余阻断项并完成全量验证。

> **执行角色:** 独立开发 Agent
> **仓库:** `E:\Qin\ai\new_docket_cut`
> **基线 HEAD:** `b4f41f8`
> **主工作流:** `codex-engineering-workflows` / `code-review-bugfix`
> **开发方法:** 系统化调试 + TDD RED → GREEN → REFACTOR
> **重要边界:** 当前工作区已有未提交 WIP；禁止重置、覆盖、清理或假定其正确
> **Git 边界:** 用户未授权 Git 写操作，禁止 add、commit、push、tag、建分支和改写历史

---

## 一、任务目标

接管当前 v5.39 未提交工作区，按 Agent Workflow 完成以下工作：

1. 复核并修正六项 P1 产品阻断修复；
2. 补齐尚未完成的文档、证据和发布门禁；
3. 完成全量软件验证和本机真实 Chromium 验收；
4. 对缺少设备、NAS、账号或真实素材的门禁给出可复现的 `BLOCKED` 证据；
5. 保留工作区，交给下一位独立审核 Agent，不执行 Git 写操作。

当前代码不是干净基线，也不是已验收成品。前任 Agent 已产生大量修改，但尚未完成
独立审核、全量测试、正式报告和交付。你必须先审查现有 WIP，不能从头重写，也不能
直接相信前任 Agent 的 PASS 声明。

## 二、阶段 0：强制上下文与工作区保护

### 2.1 必读内容

完整读取：

- `AGENTS.md`
- `CLAUDE.md`
- `docs/agent-prompt-v5.39.md`
- `docs/agent-prompt-v5.39-takeover.md`
- `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`
- `docs/review-v5.37.1-report.md`
- `docs/review-v5.37-report.md`
- `docs/perf/baseline-v1.9.md`
- `docs/perf/realdevice-v1.9-plan.md`
- `docs/l-11-android/BUILD.md`

### 2.2 必用 Skills

按顺序读取并执行：

- `superpowers:using-superpowers`
- `codex-engineering-workflows`
- `codex-engineering-workflows/references/code-review-bugfix.md`
- `superpowers:systematic-debugging`
- `superpowers:test-driven-development`
- `security-and-hardening`
- `performance-optimization`
- `code-review-and-quality`
- `superpowers:verification-before-completion`

以 `code-review-bugfix` 六阶段为唯一主工作流。安全、性能、UI 和浏览器验证是覆盖层，
不能替代主工作流。

### 2.3 CodeGraph

项目已初始化 CodeGraph。最近一次只读状态为：

- files: 184
- nodes: 3055
- edges: 7549
- database: 10.47 MB

开始时重新执行 `codegraph_status`。理解代码、调用链和影响范围时优先使用
`codegraph_explore`。每轮代码修改后执行：

```powershell
D:\Dev\npm-global\codegraph.cmd sync
```

只有状态明确显示未初始化或 `.codegraph/` 损坏时才执行：

```powershell
D:\Dev\npm-global\codegraph.cmd init -i .
```

### 2.4 当前工作区保护

先执行只读检查：

```powershell
git status --short
git diff --stat
git diff --check
```

禁止：

- `git reset`、`git checkout --`、`git restore`；
- `git clean`；
- 删除或覆盖当前未提交修改；
- 用格式化器批量改写无关文件；
- 修改、移动、删除或提交用户所有的 `docs/agent-workflow/`；
- 删除当前 `docs/test-results-browser-v539/` 证据，除非先确认它是本任务生成且已被新证据替代。

所有现有修改都按 WIP 处理。若发现互相冲突或明显错误，在报告中记录证据并做最小
修正，不回滚整批工作。

## 三、当前进度快照

### 3.1 已存在但尚未独立验收的 WIP

当前修改主要覆盖：

- 后端 AI 计划生成、apply/reject 状态机及并发测试；
- 隐藏 Tab 条件挂载及副作用测试；
- 44px 触控尺寸、响应式布局及浏览器脚本；
- PWA 当前缓存优先和行为测试；
- SourceLibrary、StoragePanel、ApiError 的错误脱敏与结构化状态；
- 需求 V14、历史 4 Tab 原型标记和路线图口径。

当前工作区包含但不限于：

- `internal/api/api.go`
- `internal/store/store.go`
- `internal/api/ai_plan_async_test.go`
- `internal/api/ai_plan_state_machine_v539_test.go`
- `web/src/EditorPage.tsx`
- `web/src/EditorPage.test.tsx`
- `web/src/app.css`
- `web/src/PreviewPlayer.tsx`
- `web/src/Timeline.tsx`
- `web/src/SourceBrowser.tsx`
- `web/src/SourceLibrary.tsx`
- `web/src/StoragePanel.tsx`
- `web/src/ExportPage.tsx`
- `web/src/api.ts`
- `web/public/sw.js`
- `web/src/pwa.test.ts`
- `web/scripts/browser-smoke-v539.mjs`
- `docs/test-results-browser-v539/`

### 3.2 前任 Agent 自报证据

以下仅是前任 Agent 的自报，不是验收结论：

- BE-1：复现同项目并发生成 `accepted=2`，改为数据库原子
  `INSERT ... SELECT` 后定向测试通过；
- BE-2：复现 applied/failed reject 假成功，改为共享锁和 pending CAS，
  20 轮并发测试自报通过；
- FE-1：默认剪辑 Tab 不再触发隐藏素材/导出副作用，四个聚焦测试自报通过；
- UI-1：三个视口 × 六个 Tab 共 18 组浏览器测量，自报失败数和横向溢出均为 0；
- PWA-1：旧/新缓存行为 RED 已复现，`pwa.test.ts` 自报 21/21 通过；
- ERR-1：原始路径泄露和失败误报成功已复现，SourceLibrary/API 82/82、
  StoragePanel 42/42、四个聚焦用例 4/4 自报通过；
- 每项自报执行过临时还原反证；
- Task 6 后自报 CodeGraph 已同步。

你必须复核这些声明。只要代码语义、测试设计、反证或最终全量门禁不成立，就继续修复，
不能引用自报作为完成证据。

### 3.3 明确尚未完成

当前至少仍缺：

- 全量 Go 测试；
- 全量 Vitest；
- TypeScript 编译；
- Vite build；
- stress 和可视化色同步校验；
- 修改后同一构建的浏览器重跑；
- 浏览器证据人工抽查；
- 正式 `docs/review-v5.39-development-report.md`；
- `CHANGELOG.md`、`AGENTS.md`、`CLAUDE.md` 的 v5.39 同步；
- 所有正式 Markdown 的 markdownlint；
- Android、鸿蒙、PWA 安装升级和真实性能等外部门禁结论；
- 下一位独立审核 Agent 的审核。

## 四、必须清零的内部 P1 阻断

### P1-39-BE-1：AI 计划生成 TOCTOU

验收不变量：

- 同一项目两个并发 generate 恰好一个 202、一个 409；
- 只有一条 `generating`；
- LLM 恰好调用一次；
- 不同项目可并发；
- 完成或失败后可再次生成；
- 数据库错误返回 500；
- 原子性由数据库保证，不靠 handler 的 COUNT + INSERT 或进程内布尔值。

重点审查：

- SQL 的 `RowsAffected` 和错误分支是否完整；
- handler 是否仍保留竞态检查；
- 是否错误引入跨项目全局串行；
- SQLite 事务和锁行为是否与测试一致。

### P1-39-BE-2：apply/reject 状态机竞争

验收不变量：

- pending plan 并发 apply/reject 至少连续验证 20 轮；
- 终态只能为 applied 且 clips 已更新，或 rejected 且 clips 未更新；
- applied、failed、generating 后 reject 返回 409 和数据库真实状态；
- rejected 可幂等返回 200；
- clips 替换与 applied 状态保持同一原子事务；
- 不允许只修改内存对象伪造 rejected；
- 审查共享锁是否可能嵌套死锁或扩大到无关项目。

### P1-39-FE-1：隐藏 Tab 副作用

默认剪辑 Tab 必须不触发：

- `mediaRoots`
- `browse`
- `probeFile`
- exports 查询
- `/api/storage/details`
- 素材进度 WebSocket

进入素材或导出 Tab 后才能启动对应副作用；离开素材 Tab 后必须释放 WebSocket、timer、
监听器和异步序号。不能用 `display:none` 代替生命周期隔离。

EditorPage 自身的 sources、clips、markers、health 和项目存储告警属于合法基线，测试
不能误禁。

### P1-39-UI-1：真实 44px 触控和响应式

使用当前生产构建进入真实编辑器，逐一切换六个 Tab，测量所有可见：

- `button`
- `select`
- 可点击 input
- `[role=button]`
- `[role=tab]`

验收：

- 实际 `getBoundingClientRect()` 宽高均不小于 44 CSS px；
- 384×792 DPR 1 通过；
- 375×812 DPR 3 通过；
- 1024×768 的 `.phone` 容器通过；
- 六个 Tab 一行完整显示；
- 项目列表“新建”不换行；
- 页面和 `.phone` 均无横向溢出；
- 不能只测 CSS 变量，也不能过滤失败控件或通过伪元素欺骗命中区。

人工抽查 `docs/test-results-browser-v539/` 的 JSON 和至少六张截图，确认截图确实进入
编辑器、覆盖六个 Tab、使用当前 bundle。

### P1-39-PWA-1：当前缓存优先

行为验收：

- 当前和旧缓存同时包含 `/` 或 `index.html`；
- 网络失败且旧缓存先创建时，必须返回当前缓存；
- 当前缓存缺失时才按数值版本确定性回退最近旧版本；
- `v5.10` 必须新于 `v5.9`，禁止字典序；
- 哈希静态资源保持 CacheFirst；
- `/api/`、`/files/`、`/exports/` 保持 NetworkOnly；
- 当前缓存版本精确为 v5.39，不允许测试容忍最近五版任一值；
- 复核 `v5.39-pwa-20260727` 与正式发布口径一致，不为跨日机械改版本。

测试必须执行 CacheStorage/fetch 行为，源码字符串匹配只能作为补充。

### P1-39-ERR-1：生产 UI 错误脱敏

使用包含以下内容的后端错误做回归：

```text
disk full at C:\secret\data\editor.db
```

验收：

- SourceLibrary、StoragePanel 和直接共享路径的生产 UI 不出现原始英文、
  `C:\secret`、数据库名或堆栈；
- 用户只看到稳定中文错误类型和可执行恢复建议；
- 原始错误仅允许在 DEV 守卫下输出；
- 部分成功时成功内容走 `onSuccess`，失败内容单独走 `onError`；
- 失败不能出现在绿色成功 toast；
- 409 使用结构化 `ApiError.status`，不靠错误字符串包含 `"409"`；
- 不改变后端既有错误枚举或无关 UI。

## 五、Agent Workflow

对每项现有 WIP 依次执行六阶段：

1. **范围确认：** 用 CodeGraph 找状态边界、调用方、测试和当前 diff；
2. **结构化审核：** 检查行为、错误处理、并发、性能、安全、文档和 UI；
3. **分级：** 确认问题仍为 P1，识别修复引入的新 P0/P1/P2；
4. **根因验证：** 运行现有 RED 或建立最小稳定复现，不凭代码外观下结论；
5. **回归修复：** 若 WIP 有误，按 RED → GREEN → REFACTOR 做最小修复；
6. **真实验收：** 运行定向测试和真实 Chromium 行为验证。

每项必须做一次反证：

1. 当前修复 PASS；
2. 临时撤去关键修复，目标测试 FAIL；
3. 立即恢复修复，目标测试再次 PASS。

临时反证只能修改本项相关行，不得用 Git reset/checkout/restore。操作前保存准确补丁，
恢复后用 diff 确认没有遗留。

禁止：

- 降低断言；
- 跳过失败用例；
- 扩大 timeout 代替根因修复；
- 只检查源码字符串；
- 用 mock 调用存在代替用户行为；
- 把内部 P1 改名为“可接受现状”；
- 顺手修复与本任务无关的 P2。

## 六、文档收尾

当前已有部分文档 WIP：

- 需求文档头部已改为 V14，状态改为“完整交付验收中”；
- 修订历史原本已存在 V13，因此本轮必须使用 V14，禁止重复 V13；
- `.trae` v1.1 spec 已标记历史 4 Tab；
- 路线图已追加 V6。

先审核这些修改是否准确，再完成：

- `CHANGELOG.md`
- `AGENTS.md`
- `CLAUDE.md`
- `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md`
- `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`
- `.trae/specs/v1.1-ui-revamp-source-enhance/spec.md`
- 新建 `docs/review-v5.39-development-report.md`

要求：

- 正式文档在标题后、正文前追加精简修订历史；
- 需求 §13 不再把已废弃 O-05 拖边修剪列为首版验收；
- 当前 6 Tab 是权威实现，4 Tab 只作为历史原型；
- “本机真实 Chromium”与“真实手机设备”分开表述；
- 报告逐项记录 RED、GREEN、反证、命令、退出码和证据路径；
- 未执行的外部门禁写 `BLOCKED: <缺失资源>`；
- 未独立审核前不得写“0 P1”“完整交付”或“审核通过”；
- 不改被忽略的历史 HTML；
- 不改 `docs/agent-workflow/`。

## 七、全量门禁

### 7.1 软件门禁

在修改后的同一工作区执行并等待最终退出码：

```powershell
go test -tags test ./... -short -timeout 300s -count=1
Set-Location web
npm.cmd test
npx.cmd tsc -b --pretty false
npm.cmd run build
npm.cmd run test:stress
npm.cmd run verify:viz-colors
Set-Location ..
D:\Dev\npm-global\codegraph.cmd sync
```

要求：

- 超时既不是 PASS 也不是 FAIL，必须取得最终退出状态或给出根因；
- 本轮涉及路径不得有 React `act(...)` warning、未处理 rejection 或控制台泄露；
- 全量失败时按系统化调试定位，不得只单文件复跑后忽略全量问题；
- Go 并发测试额外执行多轮：

```powershell
go test -tags test ./internal/api `
  -run "AIPlan|V539|Concurrent" -count=20 -timeout 300s
```

### 7.2 当前构建的 Chromium 验收

必须重新 build、启动受控本地服务，再运行：

```powershell
Set-Location web
node.exe scripts/browser-smoke-v539.mjs
Set-Location ..
```

不得复用来源不明或旧 bundle 的服务。报告记录：

- 服务 PID 和启动命令；
- JS/CSS 资源 hash；
- Chromium 版本；
- 三组视口；
- 六个 Tab 的控件数、失败数和矩形；
- 页面与 `.phone` 溢出；
- 证据 JSON 和截图路径；
- 服务清理结果。

还要验证默认剪辑 Tab 不发起隐藏素材/导出网络请求，进入/离开 Tab 后请求和 WebSocket
生命周期符合 FE-1。

### 7.3 PWA、设备和性能门禁

尽可能执行：

- PWA 首次安装、v5.36 → v5.39 升级、离线回退、恢复联网、后台/前台；
- Android 当前 APK build、安装、WebView 登录/播放/编辑/导出/离线恢复；
- 鸿蒙浏览器/PWA/WebView 完整闭环；
- P-03 scrub p95 < 300ms；
- P-04 真实 Chromium 主线程单帧 < 16ms；
- P-08 一分钟 1080p/H.264 真实导出耗时；
- 目标 NAS、弱网和真实素材链路。

先只读检查现有环境，不自行下载安装 JDK、Android Studio、SDK、驱动或证书。缺少资源
时继续完成所有本机工作，并写：

```text
BLOCKED: <门禁>；缺失资源=<具体资源>；检查命令=<命令>；恢复条件=<条件>
```

外部 `BLOCKED` 不能掩盖内部代码、测试、文档或本机浏览器失败。

## 八、交付前自审

逐项回答：

- 六个 P1 是否都有可重复 RED、GREEN 和临时撤销反证？
- BE-1 是否由数据库原子性保证？
- BE-2 是否不存在死锁、伪造状态和 clips/status 不一致？
- 默认剪辑 Tab 是否真的没有隐藏副作用？
- 浏览器脚本是否测量真实控件而非变量？
- PWA 是否在旧缓存先创建时仍返回当前首页？
- 生产 UI 是否不显示敏感原始错误？
- 全量 Go、Vitest、tsc、build、stress、颜色同步是否取得最终退出码？
- 文档是否准确区分已实现、已验证、外部 `BLOCKED` 和待独立审核？
- `docs/agent-workflow/` 是否保持原样？
- CodeGraph 是否已同步且没有 pending files？
- 是否完全没有执行 Git 写操作？

任何内部项答案为“否”，状态不得写 DONE。

## 九、最终交接格式

最终只输出：

```text
STATUS: DONE | DONE_WITH_EXTERNAL_BLOCKERS | BLOCKED

现有 WIP 复核:
- <文件/问题>: 正确 / 已修正 / 仍阻断

已清理的内部阻断:
- P1-39-...: 根因 / 最终修复 / RED-GREEN-反证

全量验证:
- <命令>: exit <code>, <通过数/失败数>

浏览器与设备:
- 本机真实 Chromium: PASS/FAIL
- PWA 安装升级: PASS/FAIL/BLOCKED
- Android APK/WebView: PASS/FAIL/BLOCKED
- 鸿蒙: PASS/FAIL/BLOCKED
- P-03/P-04/P-08: 实测值或 BLOCKED

文档:
- <文件>: <实际同步内容>

剩余阻断:
- <仅列真实未解决项>

修改文件:
- <path>

工作区保护:
- docs/agent-workflow/: 未修改
- Git 写操作: 未执行
- CodeGraph: 已同步/状态

交接:
- 保留未提交工作区，等待独立审核 Agent
```

完成所有可执行工作后停止。不要启动下一位审核 Agent，不要要求用户确认是否继续。
