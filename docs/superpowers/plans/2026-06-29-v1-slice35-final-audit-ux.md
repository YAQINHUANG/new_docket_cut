# 切片 35：最终全面审核 + UX 打磨

> 阶段 8 v1.0 关闭验收第 1 阶段。本计划记录切片 35 的执行情况。

修订历史:

- V1 (2026-06-29): 初始版本。记录 5 维度 subagent 审核、UX 打磨 12 个文件、循环 B 4 维度审核+复审、16 TDD 测试。

## 对应 Spec

- 计划文件：`.trae/specs/phase-8-v1-final-completion/spec.md` / `tasks.md` / `checklist.md`
- 阶段 1 Task 1.1 / 1.2 / 1.3

## Task 1.1：最终全面审核（5 subagent 并行）

### 执行方式

并行调用 5 个 search subagent 对全项目做最终审核：

- **subagent A（后端安全维度）**：审核 `internal/api/api.go`/`internal/store/store.go`/`internal/session/`/`internal/auth/`/`internal/jobs/`/`internal/llm/`/`internal/ai/`/`internal/timeline/`/`internal/media/`
- **subagent B（前端正确性维度）**：审核 `web/src/` 全部约 25 个组件
- **subagent C（功能完整性维度）**：审核约 39 个 API 端点 + 约 25 个前端组件
- **subagent D（性能维度）**：审核 SQLite 7 个索引使用/Canvas 分层效果/React.memo 透传/rAF 节流/懒加载 chunk
- **subagent E（文档一致性维度）**：审核 AGENTS.md/CLAUDE.md/需求文档/路线图/spec/tasks/checklist/审核报告

### 发现项与修复

| 严重度 | 文件 | 问题 | 修复 |
|--------|------|------|------|
| P0 | `internal/api/api.go` serveFile | `_480.mp4` 归属校验绕过（仅校验主文件不校验代理路径） | 新增 SessionLocker 接口 + serveFile 调用 _480 归属校验 + mockLocker 测试（TestServeFile480Ownership） |

### 通过判定

5 个 subagent 全部输出"通过" + 全量测试绿（Go 13 包 + 前端 ≥310 测试 + tsc + build）。

## Task 1.2：UX 打磨（基于审核报告）

### 审视组件清单（16 个核心组件）

EditorPage / PreviewPlayer / Timeline / ParamPanel / ClipToolbar / GroupToolbar / SourceBrowser / SourceLibrary / ExportPage / ExportedList / ActionSummaryPanel / AISuggestionBubble / ProjectsPage / LoginPage / OfflineBanner / StatusToasts。

### 修复清单（12 个文件）

| # | 文件 | 修复内容 | 对应需求 |
|---|------|---------|---------|
| 1 | `web/src/app.css` | select 全局规则 `min-height:44px` + `font-size:16px` | F-01 触摸命中区 |
| 2 | `web/src/OfflineBanner.tsx` | `role="alert"` + `aria-live="assertive"` | 可访问性 |
| 3 | `web/src/AISuggestionBubble.tsx` | × 关闭按钮触摸命中区 28→44（`width/height/minHeight:44`） | F-01 |
| 4 | `web/src/ClipToolbar.tsx` | 8 个按钮补 `title` 属性 | 可访问性 |
| 5 | `web/src/GroupToolbar.tsx` | 8 个按钮补 `title` 属性 | 可访问性 |
| 6 | `web/src/Timeline.tsx` | 移除 2 处 `confirm()`（标记点/关键帧删除改为直接删除+注释说明不可 undo） | 错误提示统一 |
| 7 | `web/src/SourceBrowser.tsx` | `alert()` → `onError` 回调 + `online` prop + `title` | 错误提示统一 + F-13 |
| 8 | `web/src/SourceLibrary.tsx` | loading state（"加载中..."）+ `online` prop + `title` | 加载态 + F-13 |
| 9 | `web/src/StatusToasts.tsx` | `window.prompt` → 内联输入框 + `role=status` + `aria-live=polite` | 错误提示统一 + 可访问性 |
| 10 | `web/src/ExportedList.tsx` | `window.confirm` → 二次点击确认 3 秒复位 + input `font-size:16` | 错误提示统一 + F-01 |
| 11 | `web/src/ProjectsPage.tsx` | `window.confirm` → 二次点击确认 3 秒复位 + `confirmingId` 列表变化清理 | 错误提示统一 |
| 12 | `web/src/EditorPage.tsx` | 传递 `online` / `onError` prop 给 SourceBrowser；新增 `lastError` 红色通道 + `handleSourceBrowserError` useCallback；30+ 处错误消息从 `setLastAction` 迁移到 `setLastError` | 错误提示统一 + React.memo 透传 |

### TDD 测试覆盖

新增 16 个 TDD 测试，分布如下：

- `OfflineBanner.test.tsx`：role=alert + aria-live=assertive（1）
- `AISuggestionBubble.test.tsx`：× 关闭按钮触摸命中区 ≥ 44pt（1）
- `ClipToolbar.test.tsx`：所有按钮带 title 属性（1）
- `GroupToolbar.test.tsx`：所有按钮带 title 属性（1）
- `SourceLibrary.test.tsx`：首次加载显示"加载中..."；online=false 时插入/追加按钮 disabled（2）
- `SourceBrowser.test.tsx`：online=false 时上传按钮 disabled；上传失败调用 onError 回调（2）
- `ProjectsPage.test.tsx`：删除项目二次确认；3 秒自动复位；错误提示 role=status/aria-live=polite；切换确认目标（4）
- `StatusToasts.test.tsx`：Enter 调用 onRelink；Escape 取消；无 onRelink 时回退按钮文案"重试"（3）
- `ExportedList.test.tsx`：全部删除确认态 3 秒复位（1）

## Task 1.3：阶段 1 多 subagent 多维度审核循环（循环 B）

### 第一轮审核（4 subagent 并行）

- **subagent A（UX 维度）**：触摸命中区/错误提示/加载态/可访问性/F-15 是否完整修复。
- **subagent B（正确性维度）**：UX 修复是否引入回归（状态同步/事件竞态）。
- **subagent C（性能维度）**：UX 修复是否影响渲染性能（重渲染/内存泄漏）。
- **subagent D（测试覆盖维度）**：UX 修复的测试覆盖是否充分。

### 首轮发现 5 P1 + 5 P2 必修项

| 严重度 | 文件 | 问题 | 修复 |
|--------|------|------|------|
| P1 | `StatusToasts.tsx` | 内联输入框 `fontSize:11` 触发 iOS Safari 聚焦放大 | fontSize:11 → 16 |
| P1 | `StatusToasts.tsx` | onRetry 回退按钮文案"重链"语义模糊 | 改为"重试"，title="重试刷新素材列表" |
| P1 | `StatusToasts.tsx` | relinkingId 在 sources 变化后未重置（missing 素材被删除后仍停留在重链输入态） | 新增 useEffect 监听 sources 变化重置 relinkingId |
| P1 | `EditorPage.tsx` | inline onError 破坏 SourceBrowser 的 React.memo | 提取为 useCallback handleSourceBrowserError |
| P1 | `EditorPage.tsx` | 错误消息显示在绿色背景的 lastAction 提示条上，语义混淆 | 新增 lastError 红色通道（`#c4452b`） |
| P2 | `StatusToasts.tsx` | 非 memo 化组件每次父级 render 都重渲染 | `memo()` 包裹 |
| P2 | `Timeline.tsx` | 标记点删除不可 undo，注释误导用户 | 注释改为"标记点不在 undo 快照中，不可 undo 恢复" |
| P2 | `Timeline.tsx` | 关键帧删除注释同样误导 | 注释改为"undo 仅能恢复至上一次快照中的关键帧集合" |
| P2 | `SourceLibrary.tsx` | projectId 切换时旧 sources 残留导致 loading state 不显示 | useEffect 追加 `setSources([])` |
| P2 | `ExportedList.tsx` | confirmAll 重置逻辑在 render 阶段执行（副作用） | 移到 useEffect |

### 复审（2 subagent 并行）

| 严重度 | 文件 | 问题 | 修复 |
|--------|------|------|------|
| P0 | `ExportedList.tsx` | 重命名 input `fontSize:12` 遗漏（iOS 聚焦放大） | fontSize:12 → 16 |
| P1 | `EditorPage.tsx` | 30+ 处错误消息仍走绿色 lastAction（handleSplit/handleDelete/handleMerge/handleDuplicate/handleMove/...） | 用 general_purpose_task subagent 批量迁移到 setLastError；共享 setTimeout 改为同时清空 lastAction + lastError |
| P2 | `ExportedList.tsx` | confirmAll 重置逻辑遗漏 useEffect 修复 | 已在首轮修复 |
| P2 | `SourceLibrary.tsx` | setSources 重置遗漏 | 已在首轮修复 |

### 通过判定

4 个 subagent 全部输出"通过" + 全量测试绿：

- Go 13 包通过
- 前端 26 文件 / 364 测试通过
- tsc + build 全绿

## Task 1.3 Step 3：同步文档 + commit

- [x] 更新 `AGENTS.md` V26 切片 35 修订记录
- [x] 更新 `CLAUDE.md` V26 切片 35 修订记录
- [x] 更新 `docs/superpowers/plans/README.md` V21 + 切片表追加切片 35 行
- [x] 更新 `.trae/specs/phase-8-v1-final-completion/tasks.md` 勾选阶段 1 全部 Step
- [x] 更新 `.trae/specs/phase-8-v1-final-completion/checklist.md` 勾选阶段 1 全部 Step
- [x] 创建本 plan 文档 `2026-06-29-v1-slice35-final-audit-ux.md`
- [x] `git commit -m "fix: 切片 35 最终全面审核+UX 打磨 — 5 维度 subagent 审核+触摸命中区+错误提示统一+加载态+可访问性+F-15 移动优先+手势仲裁"`

## 测试统计

| 维度 | 数量 |
|------|------|
| Go 包 | 13 通过 |
| 前端测试文件 | 26 |
| 前端测试用例 | 364 通过 |
| 新增 TDD 测试 | 16 |
| tsc | 通过 |
| build | 通过 |

## 后续阶段

- 阶段 2（切片 36）：性能量化基线 + 真机测试
- 阶段 3（切片 37）：文档闭环 + tag v1.0 发布
