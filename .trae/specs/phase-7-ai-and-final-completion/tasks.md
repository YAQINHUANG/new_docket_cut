# Tasks — 阶段 7：AI 功能 + 性能优化 + 真机验证

> **执行原则（双循环，全自动不依赖用户审批）**：
> - **循环 A（文档审核）**：每阶段文档输出后，并行调用 ≥ 3 个 search subagent 审核（一致性/完整性/可执行性）→ 修复 → 复审 → 全部通过才进入代码开发。
> - **循环 B（代码审核）**：代码开发完成后，并行调用 ≥ 4 个 search subagent 审核（安全/正确性/性能/测试覆盖/UX）→ 修复 → 重跑测试 → 复审 → 全部通过 + 测试绿才同步文档 + commit → 进入下一阶段。
> - 开发用 `general_purpose_task` subagent（TDD），审核用 `search` subagent 多维度并行。
> - 切片编号：阶段1=切片27 / 阶段2=切片28 / 阶段3=切片29 / 阶段4=切片30 / 阶段5=切片31。

---

## 阶段 0：本 spec 文档审核循环（立即执行）

### Task 0.1：并行审核 spec/tasks/checklist

- [ ] **Step 1：并行调用 3 个 search subagent 审核文档**
  - **subagent A（一致性维度）**：spec ↔ tasks ↔ checklist ↔ 需求文档 ↔ AGENTS.md 是否一致；任务是否覆盖 spec 全部 Requirements；checklist 是否覆盖 tasks 全部 Step；切片编号 27-31 是否统一。
  - **subagent B（完整性维度）**：8 个高危修复是否完整对应审核报告；L-05/L-06/L-07 是否覆盖需求文档 §10 全部子项（含 5 维度建议/plan_json schema/LLM 失败处理/采纳率）；性能优化是否覆盖 P-03/P-04；真机验证是否覆盖 §13 全部 8 项（含崩溃恢复）。
  - **subagent C（可执行性维度）**：每个 Step 是否有明确文件路径/代码示例/验证命令；测试文件是"追加"还是"新建"是否明确；PushHistoryTx 改造方式是否清晰；LLM API 细节是否充分；plan_json schema 是否定义。

- [ ] **Step 2：收集报告并修复**
  - 主 agent 汇总所有 subagent 发现项，逐项修复 spec.md/tasks.md/checklist.md。

- [ ] **Step 3：复审直到全部通过**
  - 再次并行调用 3 个相同 subagent 复审；若有新发现，回到 Step 2 循环。
  - **全部 subagent 输出"通过"** 才进入阶段 1。

---

## 阶段 1：切片 27 前置审核修复

### Task 1.1：后端高危修复（H-1/H-2/H-3）

- [ ] **Step 1：H-1 会话锁续期（TDD）**
  - 在 `internal/session/lock_test.go` 文件**追加**测试函数 `TestRefreshExtendsTTL`（不修改现有测试）：Acquire → 时间快进 → Refresh → 验证 TTL 续期。
  - 在 `internal/api/api_test.go` 文件**追加**测试函数 `TestEditHandlerRefreshesLock`：调用任意编辑 handler → 验证 `locker.Refresh` 被调用（用 mock locker 计数）。
  - 实现：在 `editWithHistory`（api.go:1167）和 7 个手动 PushHistory handler（transformHandler/copyAttrsHandler/replaceHandler/setClipSpeed/setClipVolume/batchDeleteClips/reverseHandler）入口处调用 `s.locker.Refresh(pid, tok)`；tok 从 cookie 取：`if cookie, err := c.Cookie(cookieName); err == nil { s.locker.Refresh(pid, cookie.Value) }`（`cookieName` 常量定义在 api.go:55，值为 `"vsession"`，**不要**用 `"session"`）；失败不阻塞主流程但日志告警。

- [ ] **Step 2：H-2 PushHistory + ReplaceClips 事务化（TDD）**
  - 在 `internal/store/store_test.go` 文件**追加**测试函数 `TestPushHistoryAndReplaceTxRollback`：在 ReplaceClips 模拟失败时验证 PushHistory 也回滚（snaps 表无新记录）。
  - 改造方式：先提取 `PushHistoryTx(tx *sql.Tx, projectID int64) error`（让现有 `PushHistory` 包装它：`Begin → PushHistoryTx → Commit`）；新增 `PushHistoryAndReplaceTx(pid int64, inputs []ClipInput) error` 复用 `PushHistoryTx + ReplaceClipsTx`（内部 `db.BeginTx` 包裹）。
  - 重构 7 个 handler（transformHandler/copyAttrsHandler/replaceHandler/setClipSpeed/setClipVolume/batchDeleteClips/reverseHandler）改用新事务方法。

- [ ] **Step 3：H-3 freezeHandler 关键帧转移（TDD）**
  - 在 `internal/api/api_test.go` 文件**追加**测试函数 `TestFreezeTransfersKeyframes`：原片段在 freeze 帧之后有 2 个关键帧 → freeze 后验证关键帧移到 right 片段且 time_sec 调整。
  - **追加**测试 `TestFreezeAtLastFrame`：freeze 帧 = 最后一帧时 right 片段为 0 长度，关键帧直接丢弃，不产生负 time_sec。
  - 实现：在 `freezeHandler` 的 `editWithHistory` 闭包内，参照 `splitHandler` 在 `api.go:1242-1258` 的内联关键帧转移逻辑（ListKeyframes → 遍历 `TimeSec >= freezeTimeSec` 的关键帧 → AddKeyframe 到 right 片段 `TimeSec - freezeTimeSec` + DeleteKeyframe 原记录）。若 right 片段长度为 0，直接 DeleteKeyframe 不转移。

### Task 1.2：前端高危修复（H1/H2/H3/H4/H5）

- [ ] **Step 1：H1 handleSplit 漏乘 speed（TDD）**
  - 在 `web/src/EditorPage.fps.test.tsx` 文件**追加**测试：speed=2 片段在中线分割 → 验证 split API 收到的 `at_frame` 按源帧 1/2 处而非 1/4 处。
  - 修复 `EditorPage.tsx:334`（注意是 334 行非 333）：`const offsetWithin = Math.round(offsetSec * (currentClip.speed ?? 1) * currentFps);`

- [ ] **Step 2：H2/H3 乐观更新失败回滚（TDD）**
  - 在 `web/src/EditorPage.test.tsx` 文件**追加**测试：mock apiSetSpeed/apiSetTransform/apiSetVolume 抛错 → 验证 state 和 clips 回滚到原值。
  - 修复 `handleSpeedChange`（494-508）/`handleColorChange`（558-585）/`handleFadeChange`（588-616）/`handleVolumeChange`（511-531）：失败时 `setSpeedState(prev)`/`setClips(prev)`/`setColorState(prev)`/`setVolumeState(prev)` 回滚（参照 `handleMuteToggle` 534-555 / `handleReverseToggle` 635-654 模式）。

- [ ] **Step 3：H4 前端 interpolateKeyframes 除零防护（TDD）**
  - 在 `web/src/keyframeMath.test.ts` 文件**追加**测试：两个 time_sec 相同的关键帧 → 验证返回前一个值而非 NaN。
  - 修复 `keyframeMath.ts:12`：`const dt = filtered[i+1].time_sec - filtered[i].time_sec; if (dt <= 0) { return filtered[i].value; } p = (t - filtered[i].time_sec) / dt;`

- [ ] **Step 4：H5 关键帧切换片段竞态（TDD）**
  - 在 `web/src/EditorPage.test.tsx` 文件**追加**测试：在 `addKeyframe` await 期间切换 currentClip → 验证 setKeyframes 不写入旧片段数据到新片段。
  - 修复 `handleAddKeyframe`（EditorPage.tsx:681）/`handleDeleteKeyframe`（EditorPage.tsx:703）：用 `kfReqId` ref 模式（参照加载关键帧的 useEffect `EditorPage.tsx:298-306`），await 返回后比对 reqId 是否过期。

### Task 1.3：中危修复 + 顺手清理

- [ ] **Step 1：M-3 L-07 埋点补全 11 个 handler**
  - 在 `copyAttrsHandler`（1801）/`replaceHandler`（1874）/`pasteHandler`（1441）/`groupNewHandler`/`groupJoinHandler`/`groupLeaveHandler`/`groupDeleteHandler`/`groupDuplicateHandler`/`groupMoveHandler`/`groupDissolveHandler`（1505-1616）/`aspectHandler`（1777）末尾调用 `s.logAction(pid, actionType, clipID, paramsJSON)`，失败不阻塞。
  - 在 `internal/api/api_test.go` 文件**追加**测试 `TestCopyAttrsLogsAction` 验证埋点写入。

- [ ] **Step 2：M-1 离线只读真正禁用编辑**
  - `EditorPage.tsx`：在 `handleSplit`（328）/`handleDelete`（351）/`handleMove`（386）/`handleMerge`（362）/`handleDuplicate`（374）/`handleTransformChange`/`handleSpeedChange`（494）/`handleVolumeChange`（511）/`handleFreeze`（619）/`handleReverseToggle`（635）/`handlePaste` 等所有写 handler 开头加 `if (!online) { setLastAction("离线模式：只读"); return; }`。

- [ ] **Step 3：M-3 SourceBrowser 上级按钮夹紧 + M-4 删除 onSeek 死代码 + 顺手清理**
  - [x] ✓ `SourceBrowser.tsx:63`：`const parent = p.substring(0, p.lastIndexOf("/")); setCurrentPath(parent.length >= basePath.length ? parent : basePath);`
  - [x] ✓ 删除 `Timeline.tsx:24` 的 `onSeek` prop 声明 + `EditorPage.tsx` 传值（实际行 899，非 850）。
  - [ ] 删除 `internal/media/ffmpeg.go:98-114` 的 `ProbeDurationSec` 死代码。（后端任务，本轮前端范围跳过）
  - [x] ✓ `web/src/transform.ts` 的 `fitScale` 函数体内（第 28 行 `const sx = outW / srcW;` 之前）加 `if (srcW <= 0 || srcH <= 0) return 1;`
  - [x] ✓ 合并 `EditorPage.tsx` 211-244 和 247-258 两个重复 cleanup effect 为 1 个。
  - [x] ✓ 顺手修复 Timeline.test.tsx（删除 6 处 onSeek 传值）+ EditorPage.test.tsx 类型错误（afterEach 未用 + 3 处 mock 泛型）。

### Task 1.4：阶段 1 多 subagent 多维度审核循环（循环 B）

- [ ] **Step 1：第一轮并行调用 4 个 search subagent 审核**
  - **subagent A（安全维度）**：审核会话锁续期/事务化/路径穿越/cookie 安全。
  - **subagent B（正确性维度）**：审核关键帧转移/调速分割/乐观回滚/除零防护的语义正确性；freeze 后 right 片段 0 长度处理。
  - **subagent C（性能维度）**：审核事务化对吞吐的影响、埋点对延迟的影响、cleanup effect 合并后的资源释放。
  - **subagent D（测试覆盖维度）**：审核新增测试是否覆盖关键路径、是否有遗漏的边缘场景。

- [ ] **Step 2：收集报告 → 修复 → 重跑测试 → 复审（循环）**
  - 主 agent 汇总所有 subagent 发现项 → 用 `general_purpose_task` subagent 逐项修复 → 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` → 再次并行调用 4 个相同 subagent 复审。
  - **循环直到 4 个 subagent 全部输出"通过" + 全量测试绿** 才进入 Step 3。

- [ ] **Step 3：同步文档 + commit**
  - 更新 `AGENTS.md`/`CLAUDE.md` 增加 V19 修订记录。
  - 更新需求文档 L-07 状态。
  - 创建 `docs/superpowers/plans/2026-06-25-phase7-slice27-preflight.md` 记录阶段 1 完成情况。
  - `git commit -m "fix: 切片27 前置审核修复 — 会话锁续期/PushHistory事务化/freeze关键帧转移/调速分割/乐观回滚/除零防护/竞态/埋点补全/离线只读/死代码清理"`

---

## 阶段 2：切片 28 — L-06 AI 策略计划生成

### Task 2.1：后端 ai_plans 表 + LLM 客户端抽象

- [x] **Step 1：新增 ai_plans 表 + 级联删除（TDD）**
  - `store.go`：`CREATE TABLE ai_plans (id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL, plan_json TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending', created_at DATETIME DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE)`
  - 在 `internal/store/store_test.go` **追加**测试 `TestCreateAIPlan`/`TestListAIPlans`/`TestUpdateAIPlanStatus`/`TestDeleteProjectCascadesAIPlans`。
  - 实现 `CreateAIPlan`/`ListAIPlans`/`UpdateAIPlanStatus`/`GetAIPlan`。

- [x] **Step 2：新增 internal/llm 包（TDD）**
  - 在 `internal/llm/llm_test.go` **新建**测试 `TestCloudClientGenerate`（mock HTTP）+ `TestOllamaClientDescribeImage`。
  - 定义 `Client` 接口 + `PlanInput`/`PlanOutput`/`PlanItem` 结构体（详见 spec.md 阶段 2 LLM Client 接口与实现小节）。
  - 实现 `CloudClient`（DeepSeek API：`POST https://api.deepseek.com/v1/chat/completions`，Header `Authorization: Bearer <api_key>`，Body `{"model":"deepseek-chat","messages":[{"role":"system","content":"你是视频剪辑助手，根据素材元数据和缩略图描述生成 JSON 剪辑计划"},{"role":"user","content":"<PlanInput JSON> 输出格式：{\"version\":\"1\",\"items\":[...]"}]}`，解析 `choices[0].message.content` 为 JSON）。
  - 实现 `OllamaClient`（`POST http://localhost:11434/api/generate`，Body `{"model":"qwen3-vl:4b","prompt":"描述这张视频缩略图","images":["<base64>"]}`，解析 `response` 字段）。
  - 超时与重试：`context.WithTimeout(ctx, 30*time.Second)` + 失败重试 1 次（指数退避 2s）；最终失败返回 error。
  - 配置：在 `internal/config/config.go` 的 `Config` 结构体新增 `LLM LLMConfig \`yaml:"llm"\`` 字段（`LLMConfig` 含 `Provider/APIKey/Endpoint/Model` 4 个 string 字段）；在 `config.example.yaml` 添加 llm 段模板（`provider: "cloud"` / `api_key: ""` / `endpoint: "https://api.deepseek.com/v1/chat/completions"` / `model: "deepseek-chat"`）；`config.yaml` 在 `.gitignore` 中由用户自行复制并填写。

- [x] **Step 3：新增 AI 计划 API 端点（TDD）**
  - 在 `internal/api/api_test.go` **追加**测试 `TestGenerateAIPlan`（mock LLM client）+ `TestApplyAIPlan` + `TestApplyAIPlanInvalidJSON` + `TestApplyAIPlanConflictSkipped` + `TestRejectAIPlan` + `TestListAIPlans`。
  - 实现 `POST /api/projects/:id/ai-plans/generate`（用 `/generate` 而非 `:generate`）：收集素材元数据 + 缩略图描述（Ollama）+ 波形特征 → 调用 `Client.GeneratePlan` → 存 `ai_plans` 表；LLM 失败返回 503。
  - 实现 `POST /api/projects/:id/ai-plans/:pid/apply`：解析 plan_json + schema 校验（plan_json schema 见 spec.md）+ 逐项执行（split/delete/transform/speed）+ 冲突跳过记录到 `skipped` 数组 + `PushHistoryAndReplaceTx`；全部冲突返回 207。
  - 实现 `POST /api/projects/:id/ai-plans/:pid/reject`：更新 status='rejected'。
  - 实现 `GET /api/projects/:id/ai-plans`：列出所有计划。

### Task 2.2：前端 AI 计划 UI

- [ ] **Step 1：API 函数 + 类型（TDD）**
  - `api.ts`：新增 `AIPlan`/`AIPlanItem` 类型 + `listAIPlans`/`generateAIPlan`/`applyAIPlan`/`rejectAIPlan` 函数。
  - 在 `web/src/api.test.ts` **追加**测试：mock fetch 验证 4 个函数的请求方法和路径。

- [ ] **Step 2：Timeline 计划层渲染（TDD）**
  - `Timeline.tsx`：新增 `planItems?: AIPlanItem[]` prop + **独立 overlay canvas 层**渲染彩色半透明矩形覆盖在对应时间区域（不混入主 canvas，为阶段 4 Canvas 分层预留扩展点）+ 每条建议的接受/拒绝按钮（canvas hit-test）。
  - 在 `web/src/Timeline.test.tsx` **追加**测试：传入 planItems → 验证 canvas 绘制调用包含计划矩形。

- [ ] **Step 3：EditorPage AI 计划按钮 + state（TDD）**
  - `EditorPage.tsx`：新增 `aiPlan` state + `handleGenerateAIPlan`（try/catch + loading 态 + 错误提示"AI 服务暂不可用，可重试"）/`handleApplyAIPlanItem`/`handleRejectAIPlanItem` handler + "生成 AI 计划"按钮（仅在有素材时可见）。
  - 在 `web/src/EditorPage.test.tsx` **追加**测试：点击"生成 AI 计划" → 验证调用 generateAIPlan API + Timeline 收到 planItems。

- [ ] **Step 4：ParamPanel 计划条目预览**
  - `ParamPanel.tsx`：增加 `planItems` prop + 渲染当前片段相关计划条目列表（含"接受"/"拒绝"按钮）。

### Task 2.3：阶段 2 多 subagent 多维度审核循环（循环 B）

- [ ] **Step 1：第一轮并行调用 5 个 search subagent 审核**
  - **subagent A（安全维度）**：LLM API key 存储/传输、ai_plans 鉴权、apply 操作的合法性校验、plan_json schema 校验。
  - **subagent B（正确性维度）**：plan_json schema、apply 转换为操作序列的正确性、undo 栈一致性、冲突跳过逻辑、LLM 失败 503 处理。
  - **subagent C（性能维度）**：LLM 调用超时/重试、Ollama 加载延迟、ai_plans 表查询索引。
  - **subagent D（UX 维度）**：计划生成的 loading 态、错误提示、接受/拒绝交互流畅性。
  - **subagent E（测试覆盖维度）**：LLM mock 是否充分、apply 端到端测试、边界场景（空素材/LLM 失败/计划冲突/schema 无效）。

- [ ] **Step 2：收集报告 → 修复 → 重跑测试 → 复审（循环）**
  - 主 agent 汇总所有 subagent 发现项 → 用 `general_purpose_task` subagent 逐项修复 → 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` → 再次并行调用 5 个相同 subagent 复审。
  - **循环直到 5 个 subagent 全部输出"通过" + 全量测试绿** 才进入 Step 3。

- [ ] **Step 3：同步文档 + commit**
  - 更新 `AGENTS.md`/`CLAUDE.md` V20。
  - 更新需求文档 L-06 状态为「已实现」。
  - 创建 `docs/superpowers/plans/2026-06-25-phase7-slice28-ai-plan.md`。
  - `git commit -m "feat: 切片28 L-06 AI策略计划生成 — ai_plans表+LLM客户端+生成/应用/拒绝API+Timeline计划层+EditorPage按钮"`

---

## 阶段 3：切片 29 — L-05 AI 学习剪辑策略

### Task 3.1：后端操作模式分析 + 个性化建议

- [x] **Step 1：user_actions 表扩展字段 + ai_suggestions 表（TDD）**
  - `store.go`：`ALTER TABLE user_actions ADD COLUMN session_id TEXT` + `suggested_by_ai INTEGER DEFAULT 0`（幂等迁移）。
  - `store.go`：`CREATE TABLE ai_suggestions (id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL, clip_id INTEGER NOT NULL, suggestion_type TEXT NOT NULL, time_sec REAL, status TEXT NOT NULL DEFAULT 'pending', created_at DATETIME DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE)`。
  - 在 `internal/store/store_test.go` **追加**测试验证新字段读写 + ai_suggestions CRUD + DeleteProject 级联删除。
  - 修改 `LogAction` 签名增加 `sessionID`/`suggestedByAI` 参数。
  - 实现 `CreateAISuggestion`/`UpdateAISuggestionStatus`/`ListAISuggestions`/`GetAdoptionRate`（采纳率 = accepted/total）。

- [x] **Step 2：新增 internal/ai 包（TDD）**
  - 在 `internal/ai/ai_test.go` **新建**测试 `TestAnalyzeActionPatterns`：给定 10 条操作记录 → 验证统计结果（平均片段时长/切点频率/删除片段特征/保留片段特征/旋转分布/缩放分布/调速分布）。
  - 实现 `AnalyzeActionPatterns(projectID) (PatternStats, error)`：SQL 聚合 + Go 计算。PatternStats 结构见 spec.md 阶段 3。
  - **追加**测试 `TestGeneratePersonalizedSuggestion`：给定历史模式 + 当前片段 → 验证 5 类建议（suggest_split/suggest_delete/suggest_keep/suggest_rotate/suggest_zoom）按 spec.md 阶段 3「5 类建议的判断条件」表格触发。
  - 实现 `GeneratePersonalizedSuggestion(projectID, currentClip) (Suggestion, error)`，判断条件按 spec.md 表格：
    - `suggest_split`：当前片段时长 > `avgClipDurSec × 1.5` 且 > 5s
    - `suggest_delete`：当前片段时长 < `avgClipDurSec × 0.5` 且 < 2s
    - `suggest_keep`：当前片段时长 ∈ `[avgClipDurSec × 0.8, avgClipDurSec × 1.2]`
    - `suggest_rotate`：历史旋转分布中 `rotation != 0` 占比 > 30% 且当前 `clip.rotation == 0`
    - `suggest_zoom`：历史缩放分布中 `scale > 1.5` 占比 > 30% 且当前 `clip.scale <= 1.0`
    - 不满足任何条件时默认 `suggest_keep`

- [x] **Step 3：新增 ai_strategy_weights 表 + 在线学习（TDD）**
  - `store.go`：`CREATE TABLE ai_strategy_weights (project_id INTEGER PRIMARY KEY, weights_json TEXT, updated_at DATETIME)`
  - 在 `internal/store/store_test.go` **追加**测试验证权重读写 + 更新。
  - 实现 `UpdateStrategyWeights(projectID, delta)`：
    - `weights_json` schema：`{"split":0.2,"delete":0.2,"keep":0.2,"rotate":0.2,"zoom":0.2}`（5 维向量，初始均匀分布）。
    - `delta` 是 5 维 one-hot 向量：用户做了 split 操作 → `delta = {"split":1,"delete":0,"keep":0,"rotate":0,"zoom":0}`；做了 transform 中的 rotation → `delta = {"split":0,"delete":0,"keep":0,"rotate":1,"zoom":0}`；以此类推（action_type → 维度映射：split→split / delete→delete / merge→keep / move→keep / duplicate→keep / batch_delete→delete / freeze→keep / reverse→keep / transform 含 rotation→rotate / transform 含 scale→zoom / speed→keep / volume→keep / color→keep）。
    - 公式：`weights[k] = weights[k] * 0.9 + delta[k] * 0.1`（k ∈ {split,delete,keep,rotate,zoom}）。
  - 每次编辑操作后异步调用 `UpdateStrategyWeights`（在 logAction 之后 fire-and-forget，根据 action_type 映射到对应维度）。

- [x] **Step 4：AI 建议 API 端点（TDD）**
  - `GET /api/projects/:id/ai-suggestion?clip_id=X`：返回当前片段的个性化建议（写入 `ai_suggestions` 表 status='pending'）。
  - `POST /api/projects/:id/ai-suggestion/:sid/accept` + `/reject`：更新 `ai_suggestions.status` 为 'accepted'/'rejected'，并设置 `user_actions.suggested_by_ai=1`（仅 accept）。
  - 在 `internal/api/api_test.go` **追加**测试覆盖 3 个端点 + 采纳率统计。

### Task 3.2：前端 AI 建议 UI

- [x] **Step 1：ActionSummaryPanel 增强采纳率统计（TDD）**
  - 新增 `getAdoptionRate(projectID)` API 函数。
  - `ActionSummaryPanel.tsx`：新增「AI 建议采纳率」区块（已接受数/总建议数 + 进度条）。
  - 在 `web/src/ActionSummaryPanel.test.tsx` **追加**测试验证渲染。

- [x] **Step 2：AISuggestionBubble 组件（TDD）**
  - 新建 `web/src/AISuggestionBubble.tsx`：浮动气泡显示 5 类建议文本（suggest_split/suggest_delete/suggest_keep/suggest_rotate/suggest_zoom）+ "接受"/"忽略"按钮。
  - 新建 `web/src/AISuggestionBubble.test.tsx` 测试验证点击接受/忽略回调。

- [x] **Step 3：EditorPage 集成建议气泡（TDD）**
  - 选中片段后调用 `getAISuggestion` → 显示 `AISuggestionBubble`。
  - 接受建议 → 调用 accept API + 执行建议操作（如分割/删除/旋转/缩放）。
  - 忽略建议 → 调用 reject API。
  - 在 `web/src/EditorPage.test.tsx` **追加**测试覆盖交互流程。

### Task 3.3：阶段 3 多 subagent 多维度审核循环（循环 B）

- [x] **Step 1：第一轮并行调用 5 个 search subagent 审核**
  - **subagent A（数据质量维度）**：user_actions 新字段语义、操作模式统计算法正确性（5 维度）、权重更新公式（指数移动平均）。
  - **subagent B（隐私维度）**：操作日志是否含敏感信息、AI 建议是否泄露其他项目数据。
  - **subagent C（性能维度）**：异步权重更新的延迟、建议生成的响应时间、SQL 聚合的索引使用。
  - **subagent D（UX 维度）**：建议气泡的呈现时机/位置/打扰程度、采纳率统计的可读性。
  - **subagent E（测试覆盖维度）**：边缘场景（无历史数据/权重为 0/建议冲突/5 类建议全覆盖）。

- [x] **Step 2：收集报告 → 修复 → 重跑测试 → 复审（循环）**
  - 主 agent 汇总所有 subagent 发现项 → 用 `general_purpose_task` subagent 逐项修复 → 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` → 再次并行调用 5 个相同 subagent 复审。
  - **循环直到 5 个 subagent 全部输出"通过" + 全量测试绿** 才进入 Step 3。

- [x] **Step 3：同步文档 + commit**
  - 更新 `AGENTS.md`/`CLAUDE.md` V21。
  - 更新需求文档 L-05 状态为「已实现」。
  - `git commit -m "feat: 切片29 L-05 AI学习剪辑策略 — 操作模式分析5维度+个性化建议5类+在线学习+采纳率统计+建议气泡"`

---

## 阶段 4：切片 30 — L-07 完整版 + 性能优化

### Task 4.1：L-07 完整版（user_actions 扩展 + 时间轴可视化）

- [x] **Step 1：user_actions 加 before_state/after_state 字段（TDD）**
  - `store.go`：`ALTER TABLE user_actions ADD COLUMN before_state TEXT` + `after_state TEXT`（幂等）。
  - 修改 `LogAction` 接收 before/after 快照（JSON string）；**仅结构操作** split/delete/merge/move/duplicate/batch_delete/freeze/reverse 写入快照，transform/speed/volume/color 等参数调整复用现有 params_json 不写快照（避免高频编辑导致数据库膨胀）。
  - 在 `internal/store/store_test.go` **追加**测试验证字段读写 + 结构操作有快照/参数操作无快照。

- [x] **Step 2：ActionSummaryPanel 时间轴可视化（TDD）**
  - 新增 `getActionTimeline(projectID)` API 返回按时间分布的操作列表。
  - `ActionSummaryPanel.tsx`：新增 canvas 时间轴绘制（操作点按时间排列，颜色按 action_type 区分）。
  - 在 `web/src/ActionSummaryPanel.test.tsx` **追加**测试验证渲染。

- [x] **Step 3：导出报告增强**
  - `ExportPage.tsx`：导出完成后显示完整报告（采纳率/操作分布饼图/编辑时长统计）。
  - 后端：`GET /api/projects/:id/actions/report` 返回聚合报告 JSON。

### Task 4.2：性能优化（SQLite 索引 + 并行 probe + 前端 memo）

- [x] **Step 1：SQLite 索引补全（TDD）**
  - `store.go`：新增 6 个 `CREATE INDEX IF NOT EXISTS`：
    - `idx_clips_project_sortorder ON clips(project_id, sort_order)`
    - `idx_sources_project_hash ON sources(project_id, quick_hash)`
    - `idx_exports_project ON exports(project_id)`
    - `idx_markers_project_pos ON markers(project_id, position_sec)`
    - `idx_snaps_project_stack_seq ON snaps(project_id, stack, seq)`
    - `idx_keyframes_clip_time ON keyframes(clip_id, time_sec)`
  - 在 `internal/store/store_test.go` **追加**测试验证索引存在（`PRAGMA index_list`）。

- [x] **Step 2：导出 probe 并行化（TDD）**
  - `internal/api/api.go:602-622`：用 `errgroup.Group` 并行 N 个 probe，每个独立 10s 超时。
  - 在 `internal/api/api_test.go` **追加**测试验证 N=4 时总耗时 < 15s（mock probe sleep 10s）。

- [x] **Step 3：前端 React.memo + useMemo（TDD）**
  - 用 `React.memo` 包裹 `PreviewPlayer`/`Timeline`/`ParamPanel`/`ClipToolbar`/`GroupToolbar`/`SourceBrowser`/`SourceLibrary`/`ExportPage`/`ExportedList`/`ActionSummaryPanel` 10 个组件。
  - `EditorPage.tsx`：用 `useMemo` 稳定 `clipStartsSec`/`currentClip`/`currentFps`/`currentSrcFrame`。
  - `refresh` 包 `useCallback`。
  - 在 `web/src/EditorPage.test.tsx` **追加**测试验证 props 不变时不重渲染（mock 子组件统计 render 次数）。

- [x] **Step 4：Canvas 分层 + 高 DPI 适配 + resize 重建（TDD）**
  - `Timeline.tsx`：拆分为静态层（离屏 canvas 缓存色块/缩略图/波形/分组框）+ 动态层（每帧重绘播放头/选中高亮/标记点）。
  - canvas 乘 `devicePixelRatio`：`canvas.width = W * dpr; ctx.scale(dpr, dpr); canvas.style.width = W + "px"`。
  - **ResizeObserver 监听容器尺寸变化时重建静态层离屏 canvas（防抖 200ms）**。
  - **数据变化检测**：用 `useRef` 缓存上一次的 clips/sources/markers/keyframes 的 JSON 哈希或长度，引用变化时标记静态层脏并重建。
  - 在 `web/src/Timeline.test.tsx` **追加**测试验证 dpr=2 时 canvas.width 是 W*2 + 数据变化后静态层重建。

- [x] **Step 5：懒加载 + seek 节流**
  - `App.tsx`：`ExportPage`/`SourceLibrary`/`SourceBrowser`/`ActionSummaryPanel` 用 `React.lazy + Suspense`。
  - `PreviewPlayer.tsx:116-128`：seek 用 `requestAnimationFrame` 节流，避免每帧 seek。
  - 在 `web/src/PreviewPlayer.test.tsx` **追加**测试验证懒加载组件不在首屏 bundle。

### Task 4.3：阶段 4 多 subagent 多维度审核循环（循环 B）

- [x] **Step 1：第一轮并行调用 5 个 search subagent 审核**
  - **subagent A（性能维度）**：索引是否生效（EXPLAIN QUERY PLAN）、并行 probe 的 goroutine 泄漏、memo 后的 render 次数、Canvas 分层前后对比。
  - **subagent B（正确性维度）**：Canvas 分层后绘制一致性、懒加载后的路由切换、节流后的 seek 准确性、ResizeObserver 重建逻辑。
  - **subagent C（兼容性维度）**：索引迁移对历史库的影响、React.memo 对 props 透传的影响、devicePixelRatio 在不同浏览器的兼容性。
  - **subagent D（数据完整性维度）**：before_state/after_state 快照的一致性、报告聚合的准确性。
  - **subagent E（测试覆盖维度）**：性能测试的可信度、边界场景（空项目/超长项目/0 DPI/窗口 resize）。

- [x] **Step 2：收集报告 → 修复 → 重跑测试 → 复审（循环）**
  - 主 agent 汇总所有 subagent 发现项 → 用 `general_purpose_task` subagent 逐项修复 → 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` → 再次并行调用 5 个相同 subagent 复审。
  - **循环直到 5 个 subagent 全部输出"通过" + 全量测试绿** 才进入 Step 3。

- [x] **Step 3：同步文档 + commit**
  - 更新 `AGENTS.md`/`CLAUDE.md` V22。
  - 更新需求文档 L-07 状态为「已实现」。
  - `git commit -m "feat: 切片30 L-07完整版+性能优化 — user_actions快照+时间轴可视化+导出报告+SQLite索引+并行probe+React.memo+Canvas分层+高DPI+resize重建+懒加载+seek节流"`

---

## 阶段 5：切片 31 — 真机验证 + 最终测试

### Task 5.1：Docker 重建 + 真机端到端测试

- [ ] **Step 1：Docker 重建 + 健康检查**
  - `docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build`
  - 验证 `/health` 返回 OK + 数据库迁移成功（ai_plans/ai_strategy_weights 表存在 + 6 个新索引存在）。

- [ ] **Step 2：电脑浏览器全功能端到端测试**
  - 登录 → 新建项目 → 导入素材 → 编辑（split/trim/delete/move/merge/duplicate/transform/speed/volume/color/freeze/reverse/marker/keyframe/batch_delete）→ AI 计划生成/应用 → AI 建议气泡 → 预览（播放/暂停/全屏/scrub/帧步进/时间码显示正确）→ 导出 → 撤销/重做。
  - 验证所有功能正常 + 无控制台错误。

- [ ] **Step 3：手机浏览器真机测试**
  - 通过 Tailscale 访问 `http://100.126.76.54:8080`。
  - 触摸交互测试（双指缩放/长按拖动/修剪手柄/磁吸反馈）。
  - 性能感知测试（播放流畅性/滚动响应/导出耗时）。
  - 弱网模拟工具：电脑端用 Chrome DevTools Network 面板的 Custom throttling 预设（10-30Mbps 上行 + 500ms 延迟）；容器间测试用 docker compose 网络层 `tc qdisc` 限速。

### Task 5.2：多 subagent 多维度真机测试循环（循环 B 最终轮）

- [ ] **Step 1：第一轮并行调用 4 个 search subagent 真机测试**
  - **subagent A（功能完整性）**：通过 Docker API + 浏览器自动化验证所有 P0+P1+L-05/L-06/L-07 功能。
  - **subagent B（性能指标）**：测量 P-03（中线帧 p95 < 300ms）、P-04（主线程单帧 < 16ms）、P-08（1080p 1 分钟 < 数分钟）；Canvas 分层前后对比。
  - **subagent C（弱网降级 + 崩溃恢复）**：模拟 10-30Mbps 上行 + 500ms 延迟，验证 480p 代理降级 + 离线只读 + 重连恢复 + 编辑→docker compose down→up→验证项目状态恢复到最后一次自动保存。
  - **subagent D（4K 全流程）**：4K 素材导入 → 编辑 → 导出全链路验证（含 QSV 硬编 / 无 QSV 软编回退）。

- [ ] **Step 2：收集报告 → 修复 → 重跑测试 → 复审（循环）**
  - 主 agent 汇总所有 subagent 发现项 → 用 `general_purpose_task` subagent 逐项修复 → 重跑 `go test ./... -short -count=1` + `cd web && npx vitest run` + `npx tsc -b` + `npm run build` → 再次并行调用 4 个相同 subagent 复审。
  - **循环直到 4 个 subagent 全部输出"通过" + 全量测试绿 + 真机测试通过** 才进入 Step 3。

- [ ] **Step 3：最终全量测试 + 同步全部文档 + tag 发布**
  - `go test ./... -short -count=1` + `cd web && npx vitest run && npx tsc -b && npm run build` 全通过。
  - 更新 `AGENTS.md`/`CLAUDE.md` 最终版本（V23）。
  - 更新需求文档所有 L-XX 状态为「已实现」。
  - 更新 `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md` 标题为"切片27-31"。
  - 创建 `docs/superpowers/plans/2026-06-25-phase7-slice31-realdevice-final.md` 记录真机验证结果。
  - `git commit -m "test: 切片31 真机验证+最终测试 — Docker重建+电脑/手机端到端+性能指标+弱网降级+崩溃恢复+4K全流程+文档同步"`
  - `git tag v1.0-p1-complete`

---

## Task Dependencies

- **阶段 1** 是 **阶段 2** 的前置（必须修复审核 bug 才能开发 AI 功能）。
- **阶段 2**（L-06 计划生成）是 **阶段 3**（L-05 学习）的前置（学习需要计划数据 + ai_plans 表 + LLM 客户端）。
- **阶段 3**（L-05 学习）依赖 **阶段 2** 的 ai_plans 表和 LLM 客户端；其 `suggested_by_ai` 字段是 **阶段 4** L-07 完整版采纳率统计的前置。
- **阶段 4**（性能优化）的 Canvas 分层依赖 **阶段 2** 的 Timeline overlay canvas 设计（已预留扩展点）。
- **阶段 5**（真机验证）依赖前 4 个阶段全部完成。

## Parallelizable Work

- 阶段 1 内：Task 1.1（后端）和 Task 1.2（前端）可并行。
- 阶段 2 内：Task 2.1（后端 LLM）和 Task 2.2 Step 1（前端 API 类型）可并行。
- 阶段 4 内：Task 4.1（L-07 完整版）和 Task 4.2（性能优化）可并行。
- 阶段 5 内：4 个 subagent 真机测试可并行。
