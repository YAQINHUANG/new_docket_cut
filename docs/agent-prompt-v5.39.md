# v5.39 全部阻断项清理开发 Agent 提示词

**修订历史:**

- V1 (2026-07-27): 创建 v5.39 阻断项修复、真实浏览器验收、外部交付门禁核验与独立复审交接提示词。
- V2 (2026-07-27): 将阻断项表格改为分项清单，消除 Markdown 表格与行宽格式问题。
- V3 (2026-07-27): 校正需求文档版本基线：磁盘修订历史已存在 V13，本轮按递增规则升级 V14。

> **执行角色:** 独立开发 Agent
> **基线 HEAD:** `b4f41f8`
> **主工作流:** `codex-engineering-workflows` / `code-review-bugfix`
> **开发方法:** 系统化调试 + RED → GREEN → REFACTOR
> **后续审核:** 开发 Agent 结束后，由另一独立审核 Agent 复核；开发 Agent 不得自称审核通过
> **Git 边界:** 当前用户未授权 Git 写操作，禁止 `add`、`commit`、`push`、`tag`、建分支或改写历史

---

## 一、角色与唯一目标

你是 `new_docket_cut` 的独立开发 Agent。你的唯一目标是修复本提示词列出的全部
P1 产品阻断项，并尽最大可能完成发布门禁验证。必须按代码审核与 Bug 修复
workflow 开发，不能只改文档、只改测试、降低断言、扩大 timeout 或把阻断项改名为
“可接受现状”。

完成代码和验证后停止，不执行 Git 写操作。保留工作区供下一位独立审核 Agent
检查。若缺少鸿蒙手机、Android SDK/JDK、NAS、账号或真实素材，继续完成所有不依赖
该资源的工作，并把外部门禁明确标为 `BLOCKED`；不得把未执行项写成通过。

## 二、阶段 0：项目约束、Skills 与 CodeGraph

### 2.1 必读文件

先完整读取：

1. `AGENTS.md`
2. `CLAUDE.md`
3. `docs/agent-prompt-v5.39.md`
4. `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`
5. `docs/review-v5.37.1-report.md`
6. `docs/review-v5.37-report.md`
7. `docs/perf/baseline-v1.9.md`
8. `docs/perf/realdevice-v1.9-plan.md`
9. `docs/l-11-android/BUILD.md`

### 2.2 必用 Skills

按顺序读取并遵守：

1. `superpowers:using-superpowers`
2. `codex-engineering-workflows`
3. `codex-engineering-workflows/references/code-review-bugfix.md`
4. `superpowers:systematic-debugging`
5. `superpowers:test-driven-development`
6. `security-and-hardening`
7. `performance-optimization`
8. `code-review-and-quality`
9. `superpowers:verification-before-completion`

一次只使用 `code-review-bugfix` 作为主工作流；安全、性能、UI、浏览器能力是覆盖层，
不能替代主工作流。

### 2.3 CodeGraph

当前项目已经初始化 CodeGraph，已知健康基线：

- indexed files: 182
- nodes: 3000
- edges: 7881
- database: 9.89 MB

开发前执行 `codegraph_status`。理解代码、调用链和影响范围时先使用
`codegraph_explore`，不要先用 grep 重建索引已有关系。

每轮代码修改结束后必须执行：

```powershell
D:\Dev\npm-global\codegraph.cmd sync
```

若状态显示未初始化或 `.codegraph/` 损坏，才执行：

```powershell
D:\Dev\npm-global\codegraph.cmd init -i .
```

### 2.4 工作区保护

当前存在用户所有的未跟踪目录 `docs/agent-workflow/`。它与本任务无关：

- 禁止修改、移动、删除或提交；
- 禁止使用 `git clean`；
- 禁止把该目录加入 `.gitignore`；
- 最终报告必须确认该目录仍被保留。

允许修改 `docs/agent-prompt-v5.39.md` 以修正提示词自身的事实错误，但必须追加修订
历史，不能覆盖 V1。

## 三、范围与分级

### 3.1 必须清零的 P1 产品阻断项

1. **P1-39-BE-1:** AI 计划生成去重存在 TOCTOU，可并发创建多个
   `generating` 并重复调用 LLM。核心位置：
   `internal/api/api.go:5904`、`internal/store/store.go:2046`。
2. **P1-39-BE-2:** AI apply/reject 并发可形成“片段已应用、计划却
   rejected”。核心位置：`internal/api/api.go:6248`、
   `internal/api/api.go:6413`、`internal/store/store.go:2105`。
3. **P1-39-FE-1:** 素材/导出 Tab 用 `display:none` 隐藏但始终挂载，
   默认剪辑页启动目录浏览、视频探测、导出/存储请求和 WebSocket。
   核心位置：`web/src/EditorPage.tsx:2028`、
   `web/src/EditorPage.tsx:2042`。
4. **P1-39-UI-1:** 移动端大量真实控件只有 24–32px，违反 F-01
   所有可点控件命中区 ≥44pt。核心位置：`web/src/EditorPage.tsx`、
   `web/src/PreviewPlayer.tsx`、`web/src/Timeline.tsx`、
   `web/src/SourceBrowser.tsx`、`web/src/SourceLibrary.tsx`、
   `web/src/ExportPage.tsx`、`web/src/StoragePanel.tsx`。
5. **P1-39-PWA-1:** PWA 离线回退用全局 `caches.match`，升级后可能
   先返回旧 `index.html`。核心位置：`web/public/sw.js:29-39`、
   `web/public/sw.js:102-118`。
6. **P1-39-ERR-1:** StoragePanel/SourceLibrary 等路径把后端原始错误
   直接展示到生产 UI。核心位置：`web/src/StoragePanel.tsx:283`、
   `web/src/SourceLibrary.tsx:46`。

### 3.2 必须同步闭合的伴随问题

这些问题与 P1 修复共享同一状态机、测试或验收文档，必须同时处理：

1. reject 对 `applied` / `failed` 计划仅修改内存对象并返回伪造的 `rejected`；
2. 现有 C-9/CQ-1 浏览器脚本只读取 CSS 变量，没有进入编辑器测量真实控件；
3. 项目列表 384px 下“新建”被压成两行，并出现 1px 横向溢出；
4. PWA 当前版本测试允许落后四个版本，不能阻止忘记更新缓存版本；
5. 需求文档头部写 V11、修订历史已有 V13，本轮应按递增规则升级 V14；
6. O-05 已废弃修剪，但 §13 仍把拖边修剪列入首版验收；
7. 受版本控制的 `.trae` UI spec 仍声明 4 Tab，并引用被忽略的历史 HTML；
8. 报告中的“真机浏览器”实际是本机 headless Chromium，证据名称必须纠正。

### 3.3 非目标

除非是修复上述阻断项的直接必要改动，不处理：

- CSP 404/500 统一响应头；
- LLM 任意字段日志注入与字段总数上限；
- 同挂载切换 `projectId` 时 AI 轮询状态清理；
- localStorage 异常时主题首屏降级差异；
- 项目/导出列表新增完整 loading/empty/error 设计；
- 大规模拆分 `EditorPage.tsx`；
- 新功能、resume、动态超时、仅失败筛选；
- 下载或安装新的全局软件；
- 修改生产配置、真实用户数据或外部服务。

发现非目标缺陷时只登记事实、影响和建议，不顺手修复。

## 四、强制工作流

每个阻断项依次执行以下六阶段，禁止并行修改共享文件：

1. **确定范围:** 用 CodeGraph 找调用方、状态边界和测试位置；记录当前行为。
2. **稳定复现:** 建立确定性复现，不以“代码看起来有问题”代替证据。
3. **RED:** 新增修复前必定失败的测试或浏览器脚本，运行并保存失败原因。
4. **GREEN:** 只做使回归测试通过的最小修复。
5. **REFACTOR:** 清理本次产生的重复/孤儿引用，不扩大功能范围。
6. **相邻验证:** 运行定向测试；通过后才进入下一阻断项。

回归测试必须执行一次反证：

1. 修复后测试 PASS；
2. 临时还原关键修复，测试必须 FAIL；
3. 恢复修复，测试再次 PASS。

不得把注释、源码字符串匹配、mock 调用存在或 timeout 增大当作行为验证。

## 五、实施任务

### Task 1：原子化 AI 计划生成

**修改范围:**

- `internal/store/store.go`
- `internal/api/api.go`
- `internal/api/ai_plan_async_test.go` 或新建聚焦的并发回归测试文件

**RED 验收:**

使用带 barrier 的阻塞型 mock LLM，同时向同一项目发送两个已认证
`POST /api/projects/:id/ai-plans/generate`。修复前必须稳定观察到两个 202、两个
`generating` 或两次 LLM 调用中的至少一种错误结果。

**实现契约:**

- 数据库层提供单次原子“若不存在 generating 则创建”操作；
- 不允许 handler 继续使用独立 `COUNT` 后再 `INSERT`；
- 数据库错误必须返回 500，不能按“当前没有任务”继续；
- 并发冲突映射为 409；
- 不用进程内布尔值替代数据库约束；
- 不新增跨项目全局串行锁。

可采用单条 `INSERT ... SELECT ... WHERE NOT EXISTS` 并检查
`RowsAffected`，或等价的数据库原子方案。最终接口名称由现有 Store 命名风格决定，
但必须返回“已创建/已存在/数据库错误”三个可区分结果。

**GREEN 验收:**

- 两个并发请求恰好一个 202、一个 409；
- 只有一条 `generating`；
- LLM 恰好调用一次；
- 不同项目可以并发生成；
- 失败/完成后同项目可以再次生成。

### Task 2：统一 AI apply/reject 状态机

**修改范围:**

- `internal/store/store.go`
- `internal/api/api.go`
- `internal/api/api_test.go` 或新建聚焦状态机测试

**RED 验收:**

1. 对同一 pending plan 并发 apply/reject；
2. 断言禁止出现“clips 已改变且 plan.status=rejected”；
3. applied/failed 后调用 reject，修复前响应会伪造 `rejected`，随后 GET 又返回原状态。

**实现契约:**

- reject 必须使用 `WHERE status='pending'` 的 CAS，或与 apply 共享同一原子临界区；
- CAS 失败后读取并返回数据库真实状态；
- `rejected` 可幂等返回 200；
- `applied` / `failed` / `generating` 返回 409 和真实状态；
- apply 的 clips 替换与 `applied` 状态仍保持同一事务；
- 不允许仅修改内存中的 `plan.Status` 伪造成功。

**GREEN 验收:**

并发执行至少验证 20 轮，每轮终态只能是：

- `applied` 且 clips 已按计划修改；或
- `rejected` 且 clips 未修改。

不得出现第三种不一致状态。

### Task 3：隐藏 Tab 副作用延迟到激活时

**修改范围:**

- `web/src/EditorPage.tsx`
- `web/src/EditorPage.test.tsx`
- 必要时相关组件的卸载清理测试

**RED 验收:**

默认打开“剪辑”Tab，断言下列副作用均未发生：

- `mediaRoots`
- `browse`
- `probeFile`
- 项目 exports 查询
- `/api/storage/details`
- 素材进度 WebSocket

注意：EditorPage 自身的 sources/clips/markers、health 和项目存储告警请求是合法基线，
不能误禁。

**实现契约:**

- 素材与导出面板按 active Tab 条件挂载；
- 离开 Tab 后组件卸载并释放 WebSocket、timer、请求序号和监听器；
- 不以 CSS `display:none` 代替生命周期隔离；
- 如保留表单状态会显著扩大改动，优先选择卸载并重建的最小正确方案；
- 更新现有“隐藏 Tab 仍保持挂载”测试，不能继续固化错误行为。

**GREEN 验收:**

- 初始剪辑页无上述隐藏副作用；
- 首次进入素材 Tab 后才请求媒体根、浏览、probe 并建立 WS；
- 离开素材 Tab 后 WS 关闭，停止继续 probe；
- 进入导出 Tab 后才请求 exports 与存储详情；
- 六个 Tab 切换和原有编辑行为不回归。

### Task 4：真实 44pt 触控与响应式修复

**修改范围:**

- `web/src/app.css`
- 所有实际写死 `minHeight` / `minWidth` 为 24–32px 的交互组件
- `web/src/ProjectsPage.tsx`
- 新建 `web/scripts/browser-smoke-v539.mjs`
- 更新相关 UI 单测

**实现契约:**

- 384px 手机视口内，所有可见 `button`、`select`、可点击 input、
  `[role=button]`、`[role=tab]` 的实际命中矩形宽高均 ≥44 CSS px；
- 不能只验证 `--toolbar-min-h` 变量；
- 不能用不可点击伪元素覆盖按钮来骗过测量；
- 禁止横向页面溢出；
- 六个 Tab 必须一行完整显示；
- “新建”不得折成两行；
- 桌面端外层可以密集，但 `.phone` 容器内部仍按容器宽度执行 44px；
- 优先移除冲突的内联 24/28/30/32px，统一复用现有
  `--toolbar-min-h`；若使用 `!important`，报告必须说明必要性和影响面。

**浏览器 RED/GREEN:**

真实 Chromium 登录并打开项目，逐一切换六个 Tab，对全部可见交互控件执行
`getBoundingClientRect()` 断言。至少覆盖：

- 384×792，DPR 1；
- 375×812，DPR 3；
- 1024×768 中的 `.phone` 容器。

脚本必须输出每个 Tab 的控件总数、失败数、失败控件文本和矩形，并保存包含被测控件
的截图。任何 Tab 存在失败矩形则退出码非 0。

### Task 5：PWA 当前缓存优先与确定性回退

**修改范围:**

- `web/public/sw.js`
- `web/src/pwa.test.ts`
- 新建或扩展 PWA 行为测试

**RED 验收:**

构造当前缓存和旧缓存都含 `/` / `index.html` 的 CacheStorage：

- 网络失败；
- 旧缓存先创建；
- 当前缓存后创建。

修复前必须复现返回旧首页。

**实现契约:**

- NetworkFirst 失败后先打开 `CACHE_NAME` 并查询当前缓存；
- 当前缓存缺失时才按明确、可测试的顺序回退上一版本；
- 不用字符串字典序判断 `v5.9` 与 `v5.10` 的新旧；
- 静态哈希资源仍保持 CacheFirst；
- 动态 `/api/`、`/files/`、`/exports/` 仍保持 NetworkOnly；
- 因本轮有生产前端改动，更新为 `v5.39-pwa-20260727`；
- 当前版本测试必须精确等于 39，不能继续容忍最近五个版本任一值。

行为测试使用 Vitest + Node 内置能力或项目现有依赖模拟 fetch/CacheStorage，不为此新增
大型第三方依赖。

### Task 6：生产 UI 错误脱敏

**修改范围:**

- `web/src/StoragePanel.tsx`
- `web/src/SourceLibrary.tsx`
- 与这两个组件直接共享错误展示路径的现有组件
- 对应测试

**RED 验收:**

mock 后端错误包含：

```text
disk full at C:\secret\data\editor.db
```

修复前 UI 或成功 toast 会出现原文。测试必须断言生产用户界面不包含
`disk full`、`C:\secret`、数据库文件名或堆栈。

**实现契约:**

- 统一使用 `formatError(错误类型, 恢复建议, rawError)`；
- 用户只看到稳定中文错误类型和可执行恢复建议；
- 原始错误仅允许在 DEV 守卫下写入开发控制台；
- 失败不能走绿色 `onSuccess` toast；
- 409 等已知业务错误使用稳定业务文案，不靠字符串包含 `"409"` 判断；
- 不改变后端 API 错误枚举。

### Task 7：需求、历史原型与证据口径同步

**修改范围:**

- `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`
- `.trae/specs/v1.1-ui-revamp-source-enhance/spec.md`
- `CHANGELOG.md`
- `AGENTS.md`
- `CLAUDE.md`
- `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md`
- 新建 `docs/review-v5.39-development-report.md`

**文档契约:**

1. 需求文档版本升级到 V14，并追加修订历史；
2. 删除 §13 已废弃的拖边修剪验收，明确按 O-05/V40 决策废弃；
3. 状态改为“功能代码已实现，完整交付验收中”或与实际证据等价的准确表述；
4. `.trae` v1.1 spec 标记为“历史 4 Tab 原型”，当前权威入口指向 V14 的 6 Tab；
5. 不修改被忽略的 `.superpowers` 历史 HTML；
6. 所有“真机浏览器”改为“本机真实 Chromium”或“headless Chromium”，真实设备证据
   单列；
7. 报告逐项登记 P1-39-* 的 RED、GREEN、命令、退出码和证据路径；
8. 外部设备未执行时写 `BLOCKED`，不得写 `PASS`、`已完成` 或 `0 P1`；
9. 所有正式 Markdown 文档追加修订历史并通过 markdownlint。

## 六、发布门禁验证

### 6.1 全量软件门禁

在修改后的同一工作区执行，必须等待最终退出码：

```powershell
go test -tags test ./... -short -timeout 300s -count=1
Set-Location web
npm.cmd test
npx.cmd tsc -b --pretty false
npm.cmd run build
npm.cmd run test:stress
npm.cmd run verify:viz-colors
node.exe scripts/browser-smoke-v539.mjs
Set-Location ..
D:\Dev\npm-global\codegraph.cmd sync
```

若命令超时，超时既不是 PASS 也不是 FAIL；继续等待或定位阻塞，直到获得最终退出码。
不得只跑定向测试后推断全量通过。

React `act(...)` warning、未处理 Promise rejection、console error 泄漏均视为测试门禁失败，
至少本轮修改涉及的测试路径必须清零。

### 6.2 电脑浏览器真实闭环

使用当前 build、受控本地服务和真实 Chromium：

1. 登录；
2. 创建临时项目；
3. 导入项目现有真实视频素材；
4. 添加到时间线；
5. 在六个 Tab 完成分割、移动、属性修改、素材浏览、AI 状态和导出操作；
6. 预览；
7. 启动导出、取消、重试并完成一次导出；
8. 验证离线/恢复；
9. 清理本次创建的临时项目和导出，不删除用户既有数据。

浏览器脚本必须记录当前 JS/CSS 资源 hash、浏览器版本、视口、项目 ID、测试步骤和截图，
避免测试到旧服务或旧 bundle。

### 6.3 PWA 行为

至少验证：

- 首次安装；
- v5.36 旧缓存 → v5.39 当前缓存升级；
- 网络失败时优先返回 v5.39 首页；
- 当前缓存缺失时才回退上一版本；
- 离线加载、恢复联网和后台/前台切换；
- API/视频/导出资源不进入静态缓存。

### 6.4 性能门禁

在可用真实素材和受控环境中执行：

- P-03：scrub / 中线帧 p95 < 300ms；
- P-04：真实 Chromium 时间线主线程单帧 < 16ms，不能使用 jsdom mock；
- P-08：1 分钟 1080p/H.264 真实素材数分钟内完成，并记录机器、编码器、素材和耗时。

若设备或 NAS 不可用，保留本机可执行的浏览器测量，并把真机/NAS部分标为
`BLOCKED: <缺失资源>`。

### 6.5 Android / 鸿蒙外部门禁

先只读检查：

```powershell
java -version
adb devices -l
Test-Path $env:ANDROID_HOME
Test-Path android
```

如果已有 JDK 17+、Android SDK 34 和可用设备，则按
`docs/l-11-android/BUILD.md` 完成：

```powershell
Set-Location web
npm.cmd run build
Set-Location ..
npx.cmd cap sync android
.\android\gradlew.bat assembleDebug
```

验证 APK 安装、登录、播放、触摸编辑、相册上传、导出、离线恢复。存在鸿蒙设备时再执行
鸿蒙浏览器/PWA/WebView 完整闭环。

禁止自行下载安装 JDK、Android Studio、SDK、驱动或证书。环境缺失时写明检查命令和
结果，标为外部 `BLOCKED`。

## 七、开发 Agent 自审

交付前逐项回答：

1. 六个 P1-39-* 是否都有稳定 RED 和 GREEN 证据？
2. AI 并发不变量是否由数据库原子性保证，而非测试时序碰巧通过？
3. 默认剪辑 Tab 是否确实没有隐藏面板请求与 WS？
4. 浏览器是否量取真实控件矩形，而非 CSS 变量？
5. PWA 是否在旧/新缓存同时存在时返回当前首页？
6. 生产 UI 是否完全不显示 mock 的敏感原始错误？
7. 需求、原型、报告是否没有“真机”“已完成”等过度声明？
8. `docs/agent-workflow/` 是否未被修改？
9. CodeGraph 是否已同步且无 pending files？
10. 是否完全没有执行 Git 写操作？

任何答案为“否”时，不得报告 DONE。

## 八、最终交接格式

开发 Agent 最终只输出以下结构：

```text
STATUS: DONE | DONE_WITH_EXTERNAL_BLOCKERS | BLOCKED

已修复:
- P1-39-...: 根因 / 修复 / 回归测试

验证:
- <实际命令>: exit <code>, <通过数/失败数>

浏览器与设备:
- 本机 Chromium: PASS/FAIL
- PWA: PASS/FAIL/BLOCKED
- Android APK/WebView: PASS/FAIL/BLOCKED
- 鸿蒙: PASS/FAIL/BLOCKED
- P-03/P-04/P-08: 实测值或 BLOCKED

未解决:
- 仅列真实剩余项

修改文件:
- <path>

Git:
- 未执行 add/commit/push/tag/branch

交接:
- 工作区已保留，等待独立审核 Agent 复核
```

不要在最终输出中要求用户确认是否继续。完成所有可执行工作后一次性交接。
