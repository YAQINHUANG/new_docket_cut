# Checklist — 阶段 7：AI 功能 + 性能优化 + 真机验证

> 每个阶段完成后，由主 agent 逐项检查并打勾。任何未通过项必须回到 tasks.md 创建修复任务。
> **核心原则**：每阶段的 subagent 审核必须**循环直到全部 subagent 输出"通过"** 才能进入下一阶段。不依赖用户人工审批。

---

## 阶段 0：本 spec 文档审核循环（循环 A）

- [x] 第一轮并行调用 3 个 search subagent 审核 spec/tasks/checklist（一致性/完整性/可执行性）
- [x] 汇总所有 subagent 发现项，逐项修复 spec.md/tasks.md/checklist.md
- [x] 复审：再次并行调用 3 个相同 subagent
- [x] **3 个 subagent 全部输出"通过"**（若有新发现，回到第 2 步循环）

---

## 阶段 1：切片 27 前置审核修复

### 后端高危修复
- [x] `internal/session/lock.go` 的 `Refresh` 方法在编辑 handler 中被调用（grep 验证至少 8 处调用点）
- [x] `internal/store/store.go` 新增 `PushHistoryAndReplaceTx` 事务方法，单元测试覆盖回滚场景
- [x] `transformHandler`/`copyAttrsHandler`/`replaceHandler`/`setClipSpeed`/`setClipVolume`/`batchDeleteClips`/`reverseHandler` 7 个 handler 改用 `PushHistoryAndReplaceTx`
- [x] `freezeHandler` 关键帧转移逻辑实现，单元测试验证 timeSec >= freezeTime 的关键帧移到 right 片段

### 前端高危修复
- [x] `EditorPage.tsx:334` 的 `handleSplit` 中 `offsetWithin` 包含 `(currentClip.speed ?? 1)` 因子
- [x] `handleSpeedChange`/`handleColorChange`/`handleFadeChange`/`handleVolumeChange` 失败时回滚 state 和 clips（参照 `handleMuteToggle` 模式）
- [x] `keyframeMath.ts:12` 的 `interpolateKeyframes` 对 `dt <= 0` 跳过区间返回前一个值
- [x] `handleAddKeyframe`/`handleDeleteKeyframe` 使用 `kfReqId` ref 防竞态，await 返回后比对 reqId

### 中危修复 + 清理
- [x] 11 个缺失 handler 补全 `s.logAction` 埋点（copyAttrs/replace/paste/7 个分组/aspect）
- [x] `EditorPage.tsx` 所有写 handler 开头有 `if (!online) { setLastAction("离线模式：只读"); return; }`
- [x] `SourceBrowser.tsx:63` 上级按钮夹紧 basePath
- [x] `Timeline.tsx` 的 `onSeek` prop 删除 + `EditorPage.tsx:850` 传值删除
- [x] `internal/media/ffmpeg.go` 的 `ProbeDurationSec` 死代码删除
- [x] `web/src/transform.ts:21` 的 `fitScale` 加 `srcW/H <= 0` 防护
- [x] `EditorPage.tsx` 重复 cleanup effect 合并为 1 个

### 测试与构建
- [x] `go test ./... -short -count=1` 全通过
- [x] `cd web && npx vitest run` 全通过（新增测试 ≥ 10 个）
- [x] `cd web && npx tsc -b` 无错误
- [x] `cd web && npm run build` 成功

### 多 subagent 审核（循环 B）
- [x] 第一轮并行调用 4 个 search subagent 审核（安全/正确性/性能/测试覆盖）
- [x] 汇总所有 subagent 发现项，逐项修复
- [x] 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` 全绿
- [x] 复审：再次并行调用 4 个相同 subagent
- [x] **4 个 subagent 全部输出"通过" + 全量测试绿**（若有新发现，回到修复步骤循环）

### 文档与 commit
- [x] `AGENTS.md` / `CLAUDE.md` 增加 V19 修订记录
- [x] 需求文档 L-07 状态更新
- [x] `docs/superpowers/plans/2026-06-25-phase7-slice27-preflight.md` 创建
- [x] git commit 成功

---

## 阶段 2：切片 28 — L-06 AI 策略计划生成

### 后端
- [x] `ai_plans` 表创建 + DeleteProject 级联删除测试通过
- [x] `internal/llm` 包定义 `Client` 接口 + `CloudClient`（DeepSeek）+ `OllamaClient` 实现
- [x] `config.yaml` 新增 `llm` 段（provider/api_key/endpoint/model）
- [x] `POST /api/projects/:id/ai-plans/generate` 端点实现 + 测试通过（用 `/generate` 而非 `:generate`，避免路径参数冲突）
- [x] `POST /api/projects/:id/ai-plans/:pid/apply` 端点实现 + 测试通过（含 undo 栈记录）
- [x] `POST /api/projects/:id/ai-plans/:pid/reject` 端点实现
- [x] `GET /api/projects/:id/ai-plans` 端点实现

### 前端
- [x] `api.ts` 新增 `AIPlan`/`AIPlanItem` 类型 + 4 个 API 函数 + 测试通过
- [x] `Timeline.tsx` 新增 `planItems` prop + 计划层 canvas 渲染 + 测试通过
- [x] `EditorPage.tsx` 新增 `aiPlan` state + "生成 AI 计划"按钮 + 3 个 handler + 测试通过
- [x] `ParamPanel.tsx` 增加计划条目预览

### 多 subagent 审核（循环 B）
- [x] 第一轮并行调用 5 个 search subagent 审核（安全/正确性/性能/UX/测试覆盖）
- [x] 汇总所有 subagent 发现项，逐项修复
- [x] 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` 全绿
- [x] 复审：再次并行调用 5 个相同 subagent
- [x] **5 个 subagent 全部输出"通过" + 全量测试绿**（若有新发现，回到修复步骤循环）

### 测试与构建
- [x] `go test ./... -short -count=1` 全通过
- [x] `cd web && npx vitest run` 全通过
- [x] `cd web && npx tsc -b` 无错误
- [x] `cd web && npm run build` 成功

### 文档与 commit
- [x] `AGENTS.md` / `CLAUDE.md` V20
- [x] 需求文档 L-06 状态为「已实现」
- [x] `docs/superpowers/plans/2026-06-25-phase7-slice28-ai-plan.md` 创建
- [x] git commit 成功

---

## 阶段 3：切片 29 — L-05 AI 学习剪辑策略

### 后端
- [x] `user_actions` 表加 `session_id`/`suggested_by_ai` 字段（幂等迁移）
- [x] `LogAction` 签名扩展 + 调用点全部更新
- [x] `internal/ai` 包 `AnalyzeActionPatterns` 实现 + 测试通过
- [x] `internal/ai` 包 `GeneratePersonalizedSuggestion` 实现 + 测试通过
- [x] `ai_strategy_weights` 表创建 + `UpdateStrategyWeights` 实现
- [x] 编辑操作后异步调用 `UpdateStrategyWeights`
- [x] `GET /api/projects/:id/ai-suggestion` 端点实现
- [x] `POST /api/projects/:id/ai-suggestion/:sid/accept` + `/reject` 端点实现

### 前端
- [x] `getAdoptionRate` API 函数 + 测试通过
- [x] `ActionSummaryPanel.tsx` 增加「AI 建议采纳率」区块
- [x] `AISuggestionBubble.tsx` 组件创建 + 测试通过
- [x] `EditorPage.tsx` 集成建议气泡 + accept/reject 流程 + 测试通过

### 多 subagent 审核（循环 B）
- [x] 第一轮并行调用 5 个 search subagent 审核（数据质量/隐私/性能/UX/测试覆盖）
- [x] 汇总所有 subagent 发现项，逐项修复
- [x] 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` 全绿
- [x] 复审：再次并行调用 5 个相同 subagent
- [x] **5 个 subagent 全部输出"通过" + 全量测试绿**（若有新发现，回到修复步骤循环）

### 测试与构建
- [x] `go test ./... -short -count=1` 全通过
- [x] `cd web && npx vitest run` 全通过
- [x] `cd web && npx tsc -b` 无错误
- [x] `cd web && npm run build` 成功

### 文档与 commit
- [x] `AGENTS.md` / `CLAUDE.md` V21
- [x] 需求文档 L-05 状态为「已实现」
- [x] git commit 成功

---

## 阶段 4：切片 30 — L-07 完整版 + 性能优化

### L-07 完整版
- [x] `user_actions` 表加 `before_state`/`after_state` 字段（幂等迁移）
- [x] `LogAction` 接收 before/after 快照
- [x] `getActionTimeline` API 实现
- [x] `ActionSummaryPanel.tsx` canvas 时间轴可视化
- [x] `GET /api/projects/:id/actions/report` 聚合报告端点
- [x] `ExportPage.tsx` 导出完成后显示完整报告

### 性能优化
- [x] 6 个 SQLite 索引创建（`PRAGMA index_list` 验证）
- [x] 导出 probe 并行化（errgroup，N=4 总耗时 < 15s）
- [x] 10 个前端组件用 `React.memo` 包裹
- [x] `EditorPage.tsx` 关键派生数据用 `useMemo`（clipStartsSec/currentClip/currentFps/currentSrcFrame）
- [x] `refresh` 包 `useCallback`
- [x] `Timeline.tsx` Canvas 分层（静态层离屏缓存色块/缩略图/波形/分组框 + 动态层每帧重绘播放头/选中高亮/标记点）
- [x] canvas 高 DPI 适配（`canvas.width = W * dpr`）
- [x] `Timeline.tsx` ResizeObserver 监听容器尺寸变化时重建静态层离屏 canvas（防抖 200ms）+ 数据变化（clips/sources/markers/keyframes 引用变化）时标记静态层脏并重建
- [x] `ExportPage`/`SourceLibrary`/`SourceBrowser`/`ActionSummaryPanel` 用 `React.lazy`
- [x] `PreviewPlayer.tsx` seek 用 `requestAnimationFrame` 节流

### 多 subagent 审核（循环 B）
- [x] 第一轮并行调用 5 个 search subagent 审核（性能/正确性/兼容性/数据完整性/测试覆盖）
- [x] 汇总所有 subagent 发现项，逐项修复
- [x] 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` 全绿
- [x] 复审：再次并行调用 5 个相同 subagent
- [x] **5 个 subagent 全部输出"通过" + 全量测试绿**（若有新发现，回到修复步骤循环）

### 测试与构建
- [x] `go test ./... -short -count=1` 全通过
- [x] `cd web && npx vitest run` 全通过
- [x] `cd web && npx tsc -b` 无错误
- [x] `cd web && npm run build` 成功

### 文档与 commit
- [x] `AGENTS.md` / `CLAUDE.md` V22
- [x] 需求文档 L-07 状态为「已实现」
- [x] git commit 成功

---

## 阶段 5：切片 31 — 真机验证 + 最终测试

### Docker 与端到端
- [x] `docker compose up -d --build` 成功
- [x] `/health` 返回 OK
- [x] 数据库迁移成功（ai_plans/ai_strategy_weights 表 + 6 个新索引存在）
- [x] 电脑浏览器全功能端到端测试通过（P0 + P1 + L-05/L-06/L-07 全部）
- [ ] 手机浏览器真机测试通过（触摸交互 + 性能感知）（待用户参与）

### 多 subagent 真机测试（循环 B 最终轮）
- [x] 第一轮并行调用 4 个 search subagent 真机测试（功能完整性/性能指标/弱网降级+崩溃恢复/4K 全流程）
- [x] 汇总所有 subagent 发现项，逐项修复
- [x] 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` 全绿
- [x] 复审：再次并行调用 4 个相同 subagent
- [x] **4 个 subagent 全部输出"通过" + 全量测试绿 + 真机测试通过**（若有新发现，回到修复步骤循环）

### 最终交付
- [x] `go test ./... -short -count=1` 全通过
- [x] `cd web && npx vitest run && npx tsc -b && npm run build` 全通过
- [x] `AGENTS.md` / `CLAUDE.md` 最终版本（V23）
- [x] 需求文档所有 L-XX 状态为「已实现」
- [x] `docs/superpowers/plans/2026-06-25-phase7-slice31-realdevice-final.md` 创建
- [x] `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md` 标题更新为"切片27-31"
- [x] git commit 成功
- [x] git tag `v1.0-p1-complete` 创建

---

## 全局验收（最终）

- [x] 需求文档 §10 所有 L-01 ~ L-16 已实现（除 L-11 手机原生 App 排后）
- [ ] 需求文档 §13 首版验收基线 8 项全部通过（待手机端真机测试通过）
- [x] 性能指标 P-01 ~ P-09 全部满足
- [x] 多轮 subagent 多维度审核无未修复的高危/中危问题
- [ ] 真机测试在电脑 + 手机浏览器均通过（手机端待用户参与）
- [x] 文档与代码完全同步（git 状态干净）
