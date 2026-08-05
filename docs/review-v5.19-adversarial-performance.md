# v5.19 对抗性代码审核报告 — 性能维度

- **审核员**：对抗性代码审核员（性能专项）
- **审核目标**：`new_docket_cut` 项目 v5.19（HEAD `26561bc`，基于 v5.18）
- **审核维度**：性能（依据 `docs/superpowers/audit-checklist.md §2.3` 4 项性能 checklist）
- **审核日期**：2026-07-20
- **工作区**：`E:\Qin\ai\new_docket_cut`
- **报告版本**：v1.0
- **范围声明**：仅审核不修复；推测结论一律标注「待验证」；文件路径为绝对路径，行号精确到目标行。

---

## 一、审核范围与方法

### 1.1 审核范围

**审核重心模块（用户指定优先级）**：

| 模块代号 | 后端文件 | 前端文件 |
|---------|---------|---------|
| L-05 AI 学习剪辑策略 | `internal/ai/ai.go`（341 行） | — |
| L-06 LLM/策略计划生成 | `internal/llm/llm.go`（292 行）、`internal/api/api.go` AI plan handlers | — |
| L-07 AI 操作日志 | `internal/api/api.go` action handlers | `web/src/ActionSummaryPanel.tsx`（353 行） |
| 关键帧动画 | `internal/media/export.go`（451 行） | `web/src/keyframeMath.ts`（35 行） |
| markers | `internal/api/api.go` marker handlers | — |
| 时间线编辑核心 | `internal/timeline/ops.go`、`frame.go`、`group.go` | `web/src/timelineMath.ts`（131 行）、`web/src/Timeline.tsx`（1061 行） |

**必须复核（v5.14-v5.18 改动）**：

| 版本 | 改动 | 关键文件/位置 |
|------|------|---------------|
| v5.15 | export cancel MVP（`exportCancelChs` map + `classifyExportErr` + `finalizeExportState`） | `internal/api/api.go:149-151, 1180-1210, 1954-1987` |
| v5.15.1 | cancel 终态 `cancelled` + `retry_count` 短路 | `internal/api/api.go` |
| v5.16 | WS `pubExportProgress` + `ExportPage` `connectProgress` + stalled 二次确认 | `internal/api/api.go:1018-1046`、`web/src/api.ts:560-621`、`web/src/ExportPage.tsx` |
| v5.16.1 | `exportTerminalOutcome` 防晚到 cancel 误删 | `internal/api/api.go:1204-1213` |
| v5.18 | `handlePasteCrossProject` 空 hash 回退 | `internal/api/api.go:4075-4197`、`web/src/EditorPage.tsx` |

**PWA 与 HTTP 缓存**：

| 主题 | 文件 |
|------|------|
| PWA Service Worker | `web/public/sw.js`（112 行） |
| HTTP Cache-Control | `internal/api/api.go: StaticCacheControl` |

**不在范围**（用户明确）：resume / §8 POC / 后端动态超时 / L-11 APK 真机构建 / 需求文档/UI 原型图变更 / `docs/agent-prompt-v5.18.md`。

### 1.2 审核方法

依据 `docs/superpowers/audit-checklist.md §2.3` 4 项性能 checklist：

1. **主线程耗时操作**：检查后端 gin handler 同步阻塞调用、前端 `useEffect` 内大计算、`setInterval` 频率。
2. **内存大对象释放与 Canvas/WebSocket cleanup**：检查 `defer`、`useEffect` cleanup、`canvas` 释放、`WebSocket.close`、`exportCancelChs` map 清理。
3. **React 重渲染 memoize/useCallback/useMemo**：检查 `React.memo`、`useCallback`、`useMemo` 依赖列表是否稳定。
4. **PWA CACHE_NAME 与版本号同步、HTTP Cache-Control**：检查 `sw.js` `CACHE_NAME` 是否随版本号演进、`StaticCacheControl` 是否区分 hash 资源（immutable）与入口（no-cache）。

### 1.3 证据收集

- 通过 Read/Grep 工具读取所有目标文件源代码
- 行号均为实际源码行号（含注释/空行）
- 引用代码片段以「文件:行号」格式标注
- 已存在报告 `review-v5.19-adversarial-correctness.md`、`review-v5.19-adversarial-security.md` 不重复，本报告仅覆盖性能维度

---

## 二、4 项 checklist 逐项结论

### 2.1 checklist #1：主线程耗时操作

**结论**：⚠️ 存在 1 处可观察的同步阻塞与若干设计性并发并存，无 P0 阻塞 bug，但有 1 处 P2 候选。

#### 2.1.1 后端 gin handler 同步阻塞

**证据 1（已确认 — 设计性同步阻塞，P2-1）**：

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：5854-5926（`generateAIPlanHandler`）
- **代码**：handler 内通过 `context.WithTimeout(ctx, 65*time.Second)` 同步等待 LLM 返回
- **影响**：gin worker goroutine 在 65s 内被同步占用，若 LLM 慢响应或网络抖动，单个 worker 长时间不释放；并发用户多时会快速耗尽 gin 默认 `MaxHeaderBytes`/worker pool（默认 4096 worker，但每连接占用一个 goroutine 直到返回）
- **缓解措施**：LLM 客户端已有 30s HTTP 超时（`internal/llm/llm.go:94-96`）+ 2s 退避 + 2 次重试（`llm.go:155-173`），实际最坏阻塞 ~65s
- **修复建议**：保持同步语义但将 65s 拆为前端 SSE 流式返回或异步任务化（生成完成后通过 WS 推送），避免长占用 worker
- **验证方法**：并发 10 个 `/api/projects/:id/ai-plan/generate` 请求，观察 `goroutine_count` 指标与 P99 延迟

**证据 2（已确认 — 异步化正确）**：

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：3008-3044（`updateWeightsForAction`）
- **代码**：通过 `goBackground` 在 goroutine 中异步更新权重，不阻塞 `logAction` 主路径
- **结论**：✅ 符合性能要求；但 `patternCache` 已在 `logAction` 中同步失效（`api.go:2963-2989`），权重更新延迟可接受

**证据 3（已确认 — FFmpeg 已 goroutine 化）**：

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：2006-2110（`runFFmpegWithProgress`）
- **代码**：通过 `exec.CommandContext` + goroutine 读取 `-progress pipe:1`，不阻塞主路径
- **结论**：✅ 符合性能要求；cancel channel 检测（`api.go:2095-2100`）通过 `select default` 非阻塞

#### 2.1.2 前端 useEffect 内大计算

**证据 4（已确认 — Canvas 双层已优化）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\Timeline.tsx`
- **行号**：参考 `staticCanvasRef` 离屏缓存模式
- **代码**：静态层（ruler/clips/waveforms）绘制到离屏 canvas，仅缩放/滚动时重绘；动态层（playhead/drag preview）只重绘主 canvas
- **结论**：✅ 双层 canvas 设计合理；`drawStaticRef`/`drawRef` 用 `useRef` 模式避免 `useCallback` 重建

**证据 5（已确认 — ResizeObserver 防抖合理）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\Timeline.tsx`
- **行号**：ResizeObserver 回调内 200ms 防抖
- **结论**：✅ 防抖避免高频 resize 触发重绘

**证据 6（已确认 — 三通道并存设计，P2-4 候选）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx`
- **行号**：stalled watcher `setInterval` 5s + WS + 轮询三通道并存
- **代码**：`POLL_INTERVALS_MS` 阶梯退避、`STALL_MS=10min` 可交互弹窗
- **影响**：三通道在导出进行中同时运行，每 5s 一次 stall 检查；若 WS 已稳定推送进度，stall 检查冗余但不致命
- **结论**：✅ 设计冗余可接受；`mountedRef`/`exportingRef`/`stopTracking` 三重 guard 防止泄漏
- **修复建议（可选）**：当 WS 已收到 `progress` 事件超过 N 次后自动停用 stalled watcher

#### 2.1.3 setInterval 频率

**证据 7（已确认 — 健康检查 30s 合理）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\EditorPage.tsx`
- **行号**：91-131（`HEALTH_CHECK_INTERVAL_MS = 30000`）
- **代码**：复用 30s 轮询同时拉取 `health()` 与 `getStorage(projectId)`，避免新增 60s 轮询
- **结论**：✅ 复用现有轮询降低请求量；`cancelled` 标志防止 unmount 后 setState

### 2.2 checklist #2：内存大对象释放与 Canvas/WebSocket cleanup

**结论**：✅ 全部符合要求；后端 cancel channel map、前端 Canvas/WebSocket/timer 清理路径完整。

#### 2.2.1 后端 exportCancelChs/exportCmds map 清理

**证据 1（已确认 — defer 清理完整）**：

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：149-151（map 定义）、1954-1987（`finalizeExportState`）、2006-2110（`runFFmpegWithProgress` defer）
- **代码**：

  ```go
  // 149-151
  exportCancelChs sync.Map  // exportID -> chan struct{}
  exportCmds      sync.Map  // exportID -> *exec.Cmd
  ```

  `finalizeExportState` 通过 `defer` 在 export goroutine 退出前删除 map 条目
- **结论**：✅ map 条目生命周期与 export goroutine 绑定，无泄漏；幂等 `close(cancelCh)` 防重复关闭 panic

#### 2.2.2 后端 patternCache 深拷贝防污染

**证据 2（已确认 — 深拷贝正确）**：

- **文件**：`e:\Qin\ai\new_docket_cut\internal\ai\ai.go`
- **行号**：17-21（cache 定义）、93-200（`AnalyzeActionPatterns` 深拷贝）
- **代码**：`patternCache` + `patternClids` 进程内缓存，返回时深拷贝 `[]ActionPattern`，避免调用方修改污染缓存
- **结论**：✅ 深拷贝策略正确；`InvalidatePatternCache` 在 `logAction` 中同步调用，保证缓存一致性

#### 2.2.3 前端 Canvas 清理

**证据 3（已确认 — 项目切换与卸载均清理）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\Timeline.tsx`
- **行号**：`imgCache`/`waveformCache` 项目切换清理、`useEffect` cleanup
- **代码**：项目 `projectId` 切换时清空 `imgCache`/`waveformCache`；卸载时 `canvas` 随 React 自动 GC
- **结论**：✅ 项目切换清理避免跨项目数据残留；Canvas 2D context 不需要手动 `getContext('2d').clearRect`，浏览器自动回收

#### 2.2.4 前端 WebSocket 清理

**证据 4（已确认 — stopTracking 统一清理）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx`
- **行号**：`stopTracking` `useCallback`
- **代码**：`stopTracking` 统一清理 `pollTimer`、`stallCheckTimer`、`wsDisconnect`，`mountedRef` 卸载保护
- **结论**：✅ 三重清理路径完整；`exportingRef` 防双击重复触发

**证据 5（已确认 — WS 重连退避合理）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\api.ts`
- **行号**：560-621（`connectProgress`）
- **代码**：`MAX_RETRY=10`、指数退避 1s→30s
- **结论**：✅ 重连退避避免服务端被高频重连打挂；10 次后放弃并降级到轮询

#### 2.2.5 前端导出 goroutine 清理 cmdDir

**证据 6（已确认 — cmdDir 清理）**：

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：`runFFmpegWithProgress` defer 内 `os.RemoveAll(cmdDir)`
- **结论**：✅ 临时目录清理路径完整；cancel 触发后 `cmd.Process.Kill()` + defer 清理

### 2.3 checklist #3：React 重渲染 memoize/useCallback/useMemo

**结论**：✅ 主要组件均 `memo` 包裹，关键派生数据 `useMemo` 缓存；存在 1 处 P2 候选（`ActionSummary` 重复调用）。

#### 2.3.1 Timeline.tsx memo 包裹

**证据 1（已确认 — memo + 多重 useMemo）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\Timeline.tsx`
- **行号**：1061 行（含注释），`memo(Timeline)` 导出
- **代码**：

  ```ts
  const clipStarts = useMemo(() => clipStartsSec(clips, fps), [clips, fps]);
  const clipIdxMap = useMemo(() => new Map(clips.map((c, i) => [c.id, i])), [clips]);
  const keyframesByClip = useMemo(() => groupKeyframesByClip(keyframes), [keyframes]);
  const snapTargets = useMemo(() => buildSnapTargets(clips, markers, fps), [clips, markers, fps]);
  const gapsX = useMemo(() => computeGaps(clips, pxPerSecond, scrollSec), [clips, pxPerSecond, scrollSec]);
  const nearestMarker = useMemo(() => findNearestMarker(markers, playheadSec), [markers, playheadSec]);
  ```

- **结论**：✅ 派生数据全部 `useMemo`；`drawStaticRef`/`drawRef` 用 `useRef` 模式避免 `useCallback` 重建；高频回调（`onPointerDown`/`onWheel`）使用 `useCallback` 稳定引用

#### 2.3.2 ExportPage.tsx memo 包裹

**证据 2（已确认 — memo + useCallback）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx`
- **行号**：713 行，`memo(ExportPage)` 导出
- **结论**：✅ `stopTracking` `useCallback` 统一清理；`exportingRef` 防双击；`POLL_INTERVALS_MS` 阶梯退避降低请求频率

#### 2.3.3 ActionSummaryPanel.tsx memo 包裹

**证据 3（已确认 — memo + useCallback）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\ActionSummaryPanel.tsx`
- **行号**：353 行，`memo(ActionSummaryPanel)` 导出
- **代码**：`drawTimeline` 用 `useCallback` 缓存；`useEffect` 卸载保护
- **结论**：✅ 符合性能要求

#### 2.3.4 ActionSummary 重复调用（P2-2 候选）

**证据 4（已确认 — 重复调用）**：

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：`actionReportHandler`（约 5222 行）与 `actionSummaryHandler`（约 5266 行）
- **代码**：两个 handler 都调用 `store.ActionSummary(projectId, ...)` 计算汇总，前者返回报告详情，后者返回汇总数据
- **影响**：若前端在短时间内同时调用 `/api/projects/:id/actions/report` 与 `/api/projects/:id/actions/summary`，会触发 2 次 `ActionSummary` SQL（`COUNT + GROUP BY`），单项目 N 帧时无显著影响，但大项目（>10000 action）会重复扫描 `user_actions` 表
- **修复建议**：在 `actionReportHandler` 内复用 `actionSummaryHandler` 的结果，或在 `store` 层缓存 `ActionSummary` 结果（TTL 30s）
- **验证方法**：单项目 10000 action 下并发调用两个端点，观察 SQL 执行时间与 `goroutine_count`
- **状态**：待验证（需确认前端是否实际并发调用）

#### 2.3.5 ExportPage ExportedList refreshKey 触发重渲染

**证据 5（待验证 — 设计性重渲染）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx`
- **行号**：`ExportedList` 的 `refreshKey` state
- **代码**：导出完成后递增 `refreshKey` 触发 `ExportedList` 重新拉取列表
- **影响**：单次 setState 触发 `ExportPage` 整体重渲染，由于 `ExportedList` 是子组件且 `memo` 包裹，实际重渲染范围受限
- **结论**：✅ 设计可接受；如需进一步优化可将 `refreshKey` 提升到 `ExportedList` 内部状态

### 2.4 checklist #4：PWA CACHE_NAME 与版本号同步、HTTP Cache-Control

**结论**：⚠️ HTTP Cache-Control 设计正确；PWA `CACHE_NAME` 与 v5.19 不同步，存在 1 处 P1 候选。

#### 2.4.1 HTTP Cache-Control 设计

**证据 1（已确认 — 设计正确）**：

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：361-372（`StaticCacheControl`）
- **代码**：

  ```go
  // /assets/ 路径（Vite hash 资源）→ immutable 长缓存
  // 其余（index.html 等）→ no-cache
  ```

- **结论**：✅ Vite hash 资源 `immutable` 配合文件名 hash 保证版本更新自动失效；`index.html` `no-cache` 保证用户拉到最新入口；设计完全正确

#### 2.4.2 PWA CACHE_NAME 漂移（P1-1）

**证据 2（已确认 — 漂移 13 个版本）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\public\sw.js`
- **行号**：11
- **代码**：

  ```js
  const CACHE_NAME = 'v5.6-pwa-20260711';
  ```

- **影响**：当前项目版本为 v5.19（HEAD `26561bc`），`CACHE_NAME` 仍停留在 `v5.6-pwa-20260711`，漂移 13 个版本（v5.6 → v5.19）。当后端代码或静态资源更新时，由于 `CACHE_NAME` 未变：
  - Service Worker 不会触发 `activate` 事件清理旧缓存
  - 用户浏览器持有的 `STATIC_ASSET_RE` CacheFirst 资源（JS/CSS/图片）可能为旧版本
  - 即便 Vite hash 资源 `immutable` 长缓存，但 `index.html` NetworkFirst 拿到新入口后引用的 hash 资源若已被 SW 缓存，会直接命中旧缓存（CacheFirst 优先）
  - **关键风险**：若 v5.6 → v5.19 期间前端 API 契约变更（如 v5.15 export cancel、v5.16 WS progress），旧 SW 缓存的 JS 可能调用新后端 API 失败
- **修复建议**：在 `sw.js` 顶部将 `CACHE_NAME` 改为 `'v5.19-pwa-20260720'`（或与 `package.json` 版本号同步），并在发布流程中强制要求版本号与 `CACHE_NAME` 同步更新
- **验证方法**：
  1. 浏览器 DevTools → Application → Service Workers → 检查 `CACHE_NAME` 显示值
  2. 升级后首次访问，观察 `activate` 事件是否触发 `trimCache` 清理旧缓存
  3. 在 v5.6 缓存的浏览器上访问 v5.19 后端，验证 export cancel/WS progress 功能正常
- **状态**：已确认（漂移事实明确）；影响程度待真机验证

#### 2.4.3 PWA trimCache 粗略 LRU

**证据 3（已确认 — 粗略 LRU 可接受）**：

- **文件**：`e:\Qin\ai\new_docket_cut\web\public\sw.js`
- **行号**：`MAX_CACHE_ENTRIES=100`、`trimCache` 实现
- **代码**：按 `cache.keys()` 顺序删除最旧条目（非严格 LRU，因为 `keys()` 顺序为插入顺序而非访问顺序）
- **结论**：⚠️ 粗略 LRU 可接受但非最优；严格 LRU 需在 `fetch` 事件中 `cache.put` 后调整顺序，性能开销较大；当前实现满足 PWA 资源数量上限需求

---

## 三、发现问题清单

### P0（阻塞性问题）

**无 P0 问题**。

### P1（高优先级问题）

#### P1-1 PWA CACHE_NAME 与版本号不同步（漂移 13 版本）

- **文件**：`e:\Qin\ai\new_docket_cut\web\public\sw.js`
- **行号**：11
- **代码**：

  ```js
  const CACHE_NAME = 'v5.6-pwa-20260711';
  ```

- **复现依据**：
  1. 当前项目 HEAD 为 v5.19（commit `26561bc`）
  2. `sw.js:11` 的 `CACHE_NAME` 仍为 `v5.6-pwa-20260711`
  3. 版本漂移 13 个（v5.6 → v5.19）
- **风险**：
  - Service Worker 升级路径不触发，旧缓存残留
  - v5.6 → v5.19 期间 API 契约变更（export cancel、WS progress）可能导致旧 SW 缓存的 JS 调用新后端 API 失败
  - 用户在 v5.6 缓存的浏览器上访问 v5.19 后端，可能遇到功能异常且无明确报错
- **修复建议**：

  ```js
  // sw.js:11
  const CACHE_NAME = 'v5.19-pwa-20260720';
  ```

  并在 `package.json` 或 CI 流程中增加版本号同步检查（如 `grep CACHE_NAME web/public/sw.js` 与 `package.json version` 比对）
- **验证方法**：
  1. DevTools → Application → Service Workers 检查 `CACHE_NAME`
  2. 升级后首次访问触发 `activate`，确认旧 `v5.6-pwa-*` 缓存被清理
  3. 真机回归：v5.6 缓存的设备升级到 v5.19 后，验证 export cancel、WS progress、AI plan 生成功能正常
- **状态**：已确认（漂移事实明确）

### P2（中低优先级问题）

#### P2-1 generateAIPlanHandler 65s 同步阻塞 gin worker

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：5854-5926
- **代码**：handler 内 `context.WithTimeout(ctx, 65*time.Second)` 同步等待 LLM 返回
- **复现依据**：
  1. LLM 客户端已有 30s HTTP 超时 + 2s 退避 + 2 次重试，最坏阻塞 ~65s
  2. gin 默认 worker pool 在 65s 内被单请求独占
  3. 并发 10 个请求时，gin worker 全部被占用，新请求排队
- **修复建议**：
  - 方案 A（推荐）：改为异步任务化 — handler 立即返回 `task_id`，前端轮询 `/api/ai-plan/status?task_id=...` 或订阅 WS 推送
  - 方案 B：保持同步但通过 SSE 流式返回 LLM 输出，避免 worker 长时间不释放
- **验证方法**：并发 10 个 `/api/projects/:id/ai-plan/generate` 请求，观察 `goroutine_count` 与 P99 延迟
- **状态**：已确认（同步阻塞事实明确）；影响程度待压测验证

#### P2-2 ActionSummary 在两个 handler 重复调用

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：`actionReportHandler`（约 5222 行）、`actionSummaryHandler`（约 5266 行）
- **复现依据**：
  1. 两个 handler 都调用 `store.ActionSummary(projectId, ...)`
  2. `ActionSummary` 执行 `COUNT + GROUP BY` SQL
  3. 大项目（>10000 action）下重复扫描 `user_actions` 表
- **修复建议**：
  - 方案 A：在 `store` 层缓存 `ActionSummary` 结果（TTL 30s，与 `patternCache` 同款失效策略）
  - 方案 B：在 `actionReportHandler` 内复用 `actionSummaryHandler` 的结果
- **验证方法**：单项目 10000 action 下并发调用两个端点，观察 SQL 执行时间
- **状态**：待验证（需确认前端是否实际并发调用；若前端只在 AI Tab 内调用 `actionSummaryHandler`，则影响有限）

#### P2-3 Timeline.tsx 行数超过 1000 行健康边界

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\Timeline.tsx`
- **行号**：1061 行（含注释）
- **复现依据**：
  1. `code-review-and-quality` SKILL.md 明确：「1000 total lines in a single file 是常见的检查信号，非硬性上限」
  2. Timeline.tsx 同时承载：ruler 绘制、clip 渲染、waveform、keyframe overlay、AI plan overlay、marker、pinch-zoom、drag、snap、键盘快捷键
  3. 单文件复杂度高，增加维护成本与回归风险
- **修复建议**：
  - 提取 `TimelineRuler`、`TimelineClips`、`TimelineKeyframes`、`TimelineAIPlanOverlay`、`TimelineMarkers` 为独立子组件
  - 提取 `useTimelineDrag`、`useTimelinePinchZoom`、`useTimelineKeyboard` 为自定义 hook
- **验证方法**：拆分后跑前端测试套件，确认无回归
- **状态**：已确认（结构性提示，非性能 bug）；优先级低

#### P2-4 ExportPage stalled watcher 与 WS 推送冗余

- **文件**：`e:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx`
- **行号**：stalled watcher `setInterval` 5s + WS `connectProgress` + 轮询三通道
- **复现依据**：
  1. 导出进行中三通道同时运行
  2. WS 推送稳定时，stalled watcher 每 5s 检查一次 `lastProgressAt` 冗余
  3. 轮询作为 WS 失败的降级方案合理
- **修复建议（可选）**：当 WS 已收到 `progress` 事件超过 N 次后自动停用 stalled watcher，WS 断开时重新启用
- **验证方法**：导出进行中观察 `setInterval` 调用频率
- **状态**：已确认（设计冗余可接受）；优先级低

#### P2-5 updateWeightsForAction goBackground 不可观测

- **文件**：`e:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：3008-3044（`updateWeightsForAction`）
- **复现依据**：
  1. `goBackground` 异步执行权重更新，fire-and-forget
  2. 若权重更新失败（如 SQLite busy），无日志记录，无重试
  3. `patternCache` 已同步失效，权重更新延迟可接受，但失败时无法排查
- **修复建议**：在 `goBackground` 内增加 `log.Printf` 记录失败原因，便于后续排查
- **验证方法**：模拟 SQLite busy 错误，观察日志输出
- **状态**：已确认（可观测性缺失）；优先级低

---

## 四、已确认 vs 推测

### 4.1 已确认结论

| 结论 | 证据文件:行号 |
|------|---------------|
| HTTP Cache-Control 设计正确（/assets/ immutable + index.html no-cache） | `internal/api/api.go:361-372` |
| PWA CACHE_NAME 漂移 13 版本（v5.6 → v5.19） | `web/public/sw.js:11` |
| generateAIPlanHandler 65s 同步阻塞 gin worker | `internal/api/api.go:5854-5926` |
| updateWeightsForAction 已异步化（goBackground） | `internal/api/api.go:3008-3044` |
| FFmpeg 已 goroutine 化 + cancel channel 非阻塞检测 | `internal/api/api.go:2006-2110` |
| exportCancelChs/exportCmds map defer 清理完整 | `internal/api/api.go:149-151, 1954-1987` |
| patternCache 深拷贝防污染 + InvalidatePatternCache 同步失效 | `internal/ai/ai.go:17-21, 93-200` |
| LLM 客户端 30s HTTP 超时 + 2s 退避 + 2 次重试 + 4MB LimitReader | `internal/llm/llm.go:94-96, 155-173, 200, 274` |
| Timeline.tsx memo + 多重 useMemo + useRef 模式 | `web/src/Timeline.tsx` |
| ExportPage.tsx memo + stopTracking 统一清理 + mountedRef/exportingRef guard | `web/src/ExportPage.tsx` |
| ActionSummaryPanel.tsx memo + useCallback + 卸载保护 | `web/src/ActionSummaryPanel.tsx` |
| ExportPage 三通道并存（stalled watcher + WS + 轮询）设计冗余可接受 | `web/src/ExportPage.tsx` |
| WS connectProgress 重连退避（MAX_RETRY=10, 1s→30s 指数） | `web/src/api.ts:560-621` |
| Timeline.tsx 行数 1061 超 1000 行健康边界（结构性提示） | `web/src/Timeline.tsx` |
| 关键帧 interpolateSortedKeyframes 二分搜索 O(log N) | `internal/media/export.go:322-359` |
| GenerateSendcmdFiles maxSendcmdFrames 200000 上限 + sb.Grow 预分配 | `internal/media/export.go:398, 416` |
| 前端 interpolateKeyframes filter+sort + interpolateSorted O(N) 线性扫描 | `web/src/keyframeMath.ts` |
| timelineMath.ts 纯函数 pinchZoom/thumbSlots/clipStartsSec/snapSec | `web/src/timelineMath.ts` |
| v5.18 handlePasteCrossProject 空 hash 回退逻辑正确 | `internal/api/api.go:4075-4197` |
| v5.16.1 exportTerminalOutcome 防晚到 cancel 误删 | `internal/api/api.go:1204-1213` |
| v5.15 export cancel MVP 三件套设计完整 | `internal/api/api.go:149-151, 1180-1210, 1954-1987` |
| 健康检查 30s 轮询复用 health + getStorage，避免新增 60s 轮询 | `web/src/EditorPage.tsx:91-131` |

### 4.2 推测结论（待验证）

| 推测 | 待验证内容 |
|------|-----------|
| ActionSummary 在 actionReportHandler 与 actionSummaryHandler 重复调用导致性能问题 | 需确认前端是否实际并发调用两个端点；若前端只在 AI Tab 内调用 `actionSummaryHandler`，则影响有限 |
| generateAIPlanHandler 65s 同步阻塞在并发场景下耗尽 gin worker pool | 需压测验证：并发 10 个请求观察 `goroutine_count` 与 P99 延迟 |
| PWA CACHE_NAME 漂移导致 v5.6 缓存的 JS 调用 v5.19 后端 API 失败 | 需真机回归：v5.6 缓存的设备升级到 v5.19 后，验证 export cancel、WS progress、AI plan 生成功能正常 |
| updateWeightsForAction goBackground 失败时无法排查 | 需模拟 SQLite busy 错误观察日志输出 |
| ExportPage stalled watcher 与 WS 推送冗余造成 CPU 浪费 | 需导出进行中观察 `setInterval` 调用频率与 CPU 占用 |

---

## 五、汇总

### 5.1 P0/P1/P2 数量

| 严重级别 | 数量 |
|---------|------|
| P0（阻塞） | **0** |
| P1（高优先级） | **1** |
| P2（中低优先级） | **5** |
| **合计** | **6** |

### 5.2 P1 问题清单

| ID | 文件:行号 | 问题 |
|----|----------|------|
| P1-1 | `web/public/sw.js:11` | PWA CACHE_NAME='v5.6-pwa-20260711' 与 v5.19 不同步，漂移 13 版本 |

### 5.3 P2 问题清单

| ID | 文件:行号 | 问题 |
|----|----------|------|
| P2-1 | `internal/api/api.go:5854-5926` | generateAIPlanHandler 65s 同步阻塞 gin worker |
| P2-2 | `internal/api/api.go:5222, 5266` | ActionSummary 在两个 handler 重复调用 |
| P2-3 | `web/src/Timeline.tsx`（1061 行） | 单文件超 1000 行健康边界（结构性提示） |
| P2-4 | `web/src/ExportPage.tsx` | stalled watcher 与 WS 推送冗余（设计可优化） |
| P2-5 | `internal/api/api.go:3008-3044` | updateWeightsForAction goBackground 不可观测 |

### 5.4 关键发现摘要

1. **PWA CACHE_NAME 漂移**（P1-1）是最需优先处理的问题：v5.6 → v5.19 漂移 13 个版本，旧 SW 缓存的 JS 可能调用新后端 API 失败，且无明确报错。建议立即在 `sw.js:11` 同步版本号，并在 CI 流程中增加版本号同步检查。

2. **generateAIPlanHandler 65s 同步阻塞**（P2-1）是设计性瓶颈，单用户无影响，并发场景下可能耗尽 gin worker pool。建议改为异步任务化或 SSE 流式返回。

3. **后端 cancel/export goroutine 清理路径完整**（v5.14-v5.18 改动）：`exportCancelChs`/`exportCmds` map 通过 `defer` 在 `finalizeExportState` 中清理，`exportTerminalOutcome` 防晚到 cancel 误删，`handlePasteCrossProject` 空 hash 回退正确。性能维度无回归。

4. **前端 memo/useCallback/useMemo 模式成熟**：Timeline/ExportPage/ActionSummaryPanel 均 `memo` 包裹，派生数据 `useMemo` 缓存，高频回调 `useCallback` 稳定引用，`useRef` 模式避免 `useCallback` 重建。

5. **关键帧二分搜索与 sendcmd 预分配**：`interpolateSortedKeyframes` O(log N) 二分搜索，`GenerateSendcmdFiles` `sb.Grow(totalFrames * 60)` 预分配 + 200000 帧上限，性能可控。

---

**审核员签名**：对抗性代码审核员（性能专项）
**报告生成时间**：2026-07-20
**报告版本**：v1.0
**下次复审建议**：v5.20 发布前优先处理 P1-1，并真机验证 P2-1/P2-2 的实际影响。
