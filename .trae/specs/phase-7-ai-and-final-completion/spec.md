# 阶段 7：AI 功能 + 性能优化 + 真机验证 Spec

## Why

切片 1-26 已完成 P0 核心 + P1 全部功能 + 30 项审核修复 + 15 项多轮打磨（V18，后端中危3+低危4 / 前端中危5+低危3），Go 单测全通过。启动切片 27-31（AI 功能 + 性能优化 + 真机验证）前，本轮（2026-06-25）由主 agent 调用 2 个 search subagent 对后端 11 个 Go 包 + 前端 24 个 React 组件做多维度代码审核，发现 **后端 3 高危 + 8 中危 + 12 低危 = 23 项**、**前端 5 高危 + 7 中危 + 8 低危 = 20 项**，合计 43 项残留问题。**关键项**（8 高危 + 4 精选中危[1 后端 + 3 前端] + 3 清理[3 前端低危] = 15 项）必须在 AI 功能开发前修复（部分直接影响关键帧/调速/会话锁/undo 正确性，是 L-05/L-06 的数据基础），见下方"阶段 1"清单；**延期项**（后端 7 中危 + 12 低危 + 前端 4 中危 + 5 低危 = 28 项）在阶段 5 真机测试后视情况择机修复或记录到已知限制。15 + 28 = 43 项分类闭合。本 spec 覆盖剩余全部交付物：审核修复 → L-06 AI 计划 → L-05 AI 学习 → L-07 完整版 + 性能优化 → 真机验证。

> **切片编号**：本 spec 重新编号为切片 27-31（roadmap.md 原编号 27-29 待同步）：
> - 阶段 1 = 切片 27 前置审核修复
> - 阶段 2 = 切片 28 L-06 AI 策略计划
> - 阶段 3 = 切片 29 L-05 AI 学习
> - 阶段 4 = 切片 30 L-07 完整版 + 性能优化
> - 阶段 5 = 切片 31 真机验证 + 最终测试

## 自动化多智能体审核循环（核心执行原则）

**不依赖用户人工审批**。每阶段严格执行双循环：

### 循环 A：文档审核循环（spec/tasks/checklist 与本阶段产出的计划文档）
1. 主 agent 输出/修改文档后，**立即并行调用 ≥ 3 个 search subagent** 从多维度审核：
   - **维度 1（一致性）**：spec ↔ tasks ↔ checklist ↔ 需求文档 ↔ AGENTS.md 是否一致。
   - **维度 2（完整性）**：任务是否覆盖 spec 全部需求、是否有遗漏的边缘场景、依赖关系是否正确。
   - **维度 3（可执行性）**：每个 Step 是否有明确文件路径/代码示例/验证命令，能否被 subagent 直接执行。
2. 收集所有 subagent 报告 → 逐项修复 → 再次并行调用相同 subagent 复审。
3. **循环直到全部 subagent 输出"通过"** 才进入代码开发。

### 循环 B：代码审核循环（每阶段开发完成后）
1. 主 agent 用 `general_purpose_task` subagent 按 TDD 完成代码后，**立即并行调用 ≥ 4 个 search subagent** 从多维度审核：
   - **维度 1（安全）**：鉴权/路径穿越/SQL 注入/密钥泄露/CSRF。
   - **维度 2（正确性）**：业务逻辑/数据一致性/undo 栈/事务原子性。
   - **维度 3（性能）**：索引使用/goroutine 泄漏/重渲染/内存泄漏。
   - **维度 4（测试覆盖）**：TDD 是否遵守/边缘场景/失败回滚/竞态。
   - **维度 5（UX）**：触摸响应/错误提示/加载态/可访问性（前端阶段加）。
2. 收集报告 → 逐项修复（用 subagent） → 重跑全量测试 → 再次并行调用相同 subagent 复审。
3. **循环直到全部 subagent 输出"通过" + 全量测试绿** 才同步文档并 commit。
4. commit 后才能进入下一阶段。

**禁止跳过审核循环**。任何"差不多就行"/"先 commit 后修"的尝试都属于违反 spec。如果某 subagent 长期不通过，主 agent 应深入分析根因，而非降低标准。

## What Changes

### 阶段 1（切片 27 前置审核修复）
- **后端高危修复**：
  - H-1 会话锁 Refresh 未调用（`internal/session/lock.go:53` Refresh 已实现但全代码库未调用）：在 `editWithHistory`（api.go:1167）和 7 个手动 PushHistory handler 入口处调用 `s.locker.Refresh(pid, tok)`，tok 从 cookie 取：`if cookie, err := c.Cookie(cookieName); err == nil { s.locker.Refresh(pid, cookie.Value) }`（`cookieName` 常量定义在 api.go:55，值为 `"vsession"`，全代码库统一使用此常量，**不要**用 `"session"`）；失败不阻塞主流程但日志告警。
  - H-2 PushHistory + ReplaceClips 跨调用事务化：先提取 `PushHistoryTx(tx *sql.Tx, pid int64) error`（让 `PushHistory` 包装它：`Begin → PushHistoryTx → Commit`），新增 `PushHistoryAndReplaceTx(pid, inputs []ClipInput) error` 复用 `PushHistoryTx + ReplaceClipsTx`。
  - H-3 freezeHandler 关键帧转移：参照 `splitHandler` 在 `api.go:1242-1258` 的内联关键帧转移逻辑（ListKeyframes → 遍历 `TimeSec >= freezeTimeSec` 的关键帧 → AddKeyframe 到 right 片段 `TimeSec - freezeTimeSec` + DeleteKeyframe 原记录）。
- **前端高危修复**：
  - H1 `handleSplit` 调速片段漏乘 speed（`EditorPage.tsx:334`，注意是 334 行非 333）：`const offsetWithin = Math.round(offsetSec * (currentClip.speed ?? 1) * currentFps);`
  - H2/H3 `handleSpeedChange`（494-508）/`handleColorChange`（558-585）/`handleFadeChange`（588-616）/`handleVolumeChange`（511-531）失败回滚：参照 `handleMuteToggle`（534-555）/`handleReverseToggle`（635-654）模式，失败时 `setXxxState(prev)` + `setClips(prev)` 回滚。
  - H4 前端 `interpolateKeyframes` 除零防护（`keyframeMath.ts:12`）：`const dt = filtered[i+1].time_sec - filtered[i].time_sec; if (dt <= 0) { return filtered[i].value; } p = (t - filtered[i].time_sec) / dt;`
  - H5 `handleAddKeyframe`/`handleDeleteKeyframe` 切换片段竞态：用 `kfReqId` ref 模式（参照加载关键帧的 useEffect `EditorPage.tsx:298-306`），await 返回后比对 reqId 是否过期。
- **中危修复（精选）**：
  - M-3 L-07 埋点补全 11 个 handler（`copyAttrsHandler`/`replaceHandler`/`pasteHandler`/7 个分组 handler `groupNewHandler`~`groupDissolveHandler`/`aspectHandler`）。
  - M-1 离线只读真正禁用编辑（`EditorPage.tsx` 所有写 handler 开头加 `if (!online) { setLastAction("离线模式：只读"); return; }`）。
  - M-3 前端 SourceBrowser 上级按钮夹紧 basePath（`SourceBrowser.tsx:63`）。
  - M-4 删除 `onSeek` 死代码（`Timeline.tsx:24` prop + `EditorPage.tsx:850` 传值）。
- **顺手清理**：删除 `ProbeDurationSec` 死代码（`internal/media/ffmpeg.go:98-114`）；`fitScale` 加 `srcW/H<=0` 防护（`web/src/transform.ts:21`）；`EditorPage.tsx` 211-244 和 247-258 两个重复 cleanup effect 合并。

### 阶段 2（切片 28：L-06 AI 策略计划生成）

#### plan_json schema（强约束）

```json
{
  "version": "1",
  "items": [
    {"action": "split", "clip_index": 0, "at_sec": 5.0},
    {"action": "delete", "clip_index": 2},
    {"action": "transform", "clip_index": 3, "fields": {"brightness": 0.2, "contrast": 0.1}},
    {"action": "speed", "clip_index": 1, "speed": 2.0}
  ]
}
```

apply 端点对每个 item 校验：`clip_index < len(clips)` + `at_sec <= clipDurSec` + `fields` 仅允许 transform 支持的字段；冲突项跳过并记录到响应的 `skipped` 数组，全部冲突返回 207 多状态。

#### LLM Client 接口与实现

```go
type Client interface {
    GeneratePlan(ctx context.Context, in PlanInput) (PlanOutput, error)
    DescribeImage(ctx context.Context, imageBytes []byte) (string, error)
}

type PlanInput struct {
    Sources []SourceMeta  // 时长/fps/分辨率/codec/bitrate/has_audio
    Strips  []string      // 缩略图描述（Ollama 生成）
    Waves   []WaveSummary // 波形特征（峰值/静音段）
}
type PlanOutput struct {
    Items []PlanItem  // 对应 plan_json.items
}
```

- **CloudClient**（DeepSeek API）：`POST https://api.deepseek.com/v1/chat/completions`，Header `Authorization: Bearer <api_key>`，Body `{"model":"deepseek-chat","messages":[{"role":"system","content":"你是视频剪辑助手..."},{"role":"user","content":"<PlanInput JSON>"}]}`，解析 `choices[0].message.content` 为 JSON。
- **OllamaClient**：`POST http://localhost:11434/api/generate`，Body `{"model":"qwen3-vl:4b","prompt":"描述这张视频缩略图","images":["<base64>"]}`，解析 `response` 字段。
- **超时与重试**：`context.WithTimeout(ctx, 30*time.Second)` + 失败重试 1 次（指数退避 2s）；最终失败返回 503 + 前端显示"AI 服务暂不可用，可重试"。
- **prompt 模板**（中文）：系统消息"你是视频剪辑助手，根据素材元数据和缩略图描述生成 JSON 剪辑计划"；用户消息包含 PlanInput JSON 和"输出格式：{\"version\":\"1\",\"items\":[...]}"

#### 数据库与端点

- 新增 `ai_plans` 表（id/project_id/plan_json TEXT NOT NULL/status TEXT NOT NULL DEFAULT 'pending'/created_at）+ `FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE`。
- DeleteProject 级联删除（已在表定义中通过外键保证）。
- `POST /api/projects/:id/ai-plans/generate`（注意：用 `/generate` 而非 `:generate`，避免与路径参数冒号冲突）。
- `POST /api/projects/:id/ai-plans/:pid/apply`：解析 plan_json + schema 校验 + 逐项执行 + 冲突跳过 + PushHistoryAndReplaceTx。
- `POST /api/projects/:id/ai-plans/:pid/reject`。
- `GET /api/projects/:id/ai-plans`。

#### 前端

- 新增 `AIPlan`/`AIPlanItem` 类型 + 4 个 API 函数（`listAIPlans`/`generateAIPlan`/`applyAIPlan`/`rejectAIPlan`）。
- `Timeline.tsx` 新增 `planItems?: AIPlanItem[]` prop + **独立 overlay canvas 层**渲染彩色半透明矩形（不混入主 canvas，为阶段 4 Canvas 分层预留扩展点）+ 每条建议的接受/拒绝按钮（canvas hit-test）。
- `EditorPage.tsx` 新增 `aiPlan` state + "生成 AI 计划"按钮（仅在有素材时可见）+ `handleGenerateAIPlan`（try/catch + loading 态 + 错误提示）/`handleApplyAIPlanItem`/`handleRejectAIPlanItem` handler。
- `ParamPanel.tsx` 增加计划条目预览。
- 配置：`config.yaml` 新增 `llm: { provider: "cloud"|"ollama"|"hybrid", api_key: "", endpoint: "", model: "" }`；`config.example.yaml` 同步。

### 阶段 3（切片 29：L-05 AI 学习剪辑策略）

`AnalyzeActionPatterns` 输出完整覆盖需求文档 L-05 的"何时切/哪些删/哪些留/是否旋转/是否放大"五维度。

#### 5 类建议的判断条件

`GeneratePersonalizedSuggestion(projectID, currentClip)` 基于历史模式生成 5 类建议，每类的判断阈值如下（可在 config 中调整）：

| 建议类型 | 触发条件 |
|---------|---------|
| `suggest_split` | 当前片段时长 > `avgClipDurSec × 1.5` 且 > 5s（用户历史倾向切短） |
| `suggest_delete` | 当前片段时长 < `avgClipDurSec × 0.5` 且 < 2s（匹配被删片段特征分布） |
| `suggest_keep` | 当前片段时长 ∈ `[avgClipDurSec × 0.8, avgClipDurSec × 1.2]`（接近平均时长） |
| `suggest_rotate` | 历史旋转分布中 `rotation != 0` 占比 > 30% 且当前 `clip.rotation == 0` |
| `suggest_zoom` | 历史缩放分布中 `scale > 1.5` 占比 > 30% 且当前 `clip.scale <= 1.0` |

不满足任何条件时返回 `suggest_keep`（默认保留）。

#### 在线学习权重

```go
type PatternStats struct {
    AvgClipDurSec     float64           // 平均片段时长（切点频率）
    DeleteFeatures    map[string]float64 // 被删片段特征分布（时长/分辨率/音频特征）
    KeepFeatures      map[string]float64 // 保留片段特征分布
    TransformDist     map[string]int    // 常用变换 top3（rotation/scale/brightness/...）
    RotationDist      map[int]int       // 旋转角度分布（0/90/180/270）
    ScaleDist         map[string]int    // 缩放档位分布（<1.0 / 1.0-1.5 / >1.5）
    SpeedDist         map[float64]int   // 调速档位分布
}
```

- `GeneratePersonalizedSuggestion(projectID, currentClip)` 基于模式生成 5 类建议（判断条件见上方表格）：`suggest_split`（建议在 X 秒分割）/`suggest_delete`（建议删除该片段）/`suggest_keep`（建议保留）/`suggest_rotate`（建议旋转 90°）/`suggest_zoom`（建议放大到 1.2x）。
- `user_actions` 表新增 `session_id TEXT`/`suggested_by_ai INTEGER DEFAULT 0` 字段（幂等迁移，标识操作是否由 AI 建议采纳）。
- 新增 `ai_suggestions` 表（id/project_id/clip_id/suggestion_type TEXT/time_sec REAL/status TEXT DEFAULT 'pending'/created_at）追踪每条建议的 pending/accepted/rejected 三态，用于采纳率统计。
- `ai_strategy_weights` 表（project_id PRIMARY KEY/weights_json TEXT/updated_at）+ `UpdateStrategyWeights(projectID, delta)`：
  - `weights_json` schema：`{"split":0.2,"delete":0.2,"keep":0.2,"rotate":0.2,"zoom":0.2}`（5 维向量，初始均匀分布）。
  - `delta` 是 5 维 one-hot 向量：用户做了 split 操作 → `delta = {"split":1,"delete":0,"keep":0,"rotate":0,"zoom":0}`；做了 transform 中的 rotation → `delta = {"split":0,"delete":0,"keep":0,"rotate":1,"zoom":0}`；以此类推。
  - 公式：`weights[k] = weights[k] * 0.9 + delta[k] * 0.1`（指数移动平均，k ∈ {split,delete,keep,rotate,zoom}）。
- 每次编辑操作后异步调用 `UpdateStrategyWeights`（在 logAction 之后 fire-and-forget，根据 action_type 映射到对应维度）。
- API：`GET /api/projects/:id/ai-suggestion?clip_id=X` + `POST /api/projects/:id/ai-suggestion/:sid/accept` + `/reject`（accept/reject 更新 `ai_suggestions.status`）。
- 采纳率 = `count(status='accepted') / count(*)`（从 `ai_suggestions` 表统计）。
- 前端：`ActionSummaryPanel` 增强「AI 建议采纳率」区块（从 `ai_suggestions` 表读取）+ 新建 `AISuggestionBubble.tsx`（支持 5 类建议的展示与一键应用）+ `EditorPage` 集成建议气泡。

### 阶段 4（切片 30：L-07 完整版 + 性能优化）

- **L-07 完整版**（跨阶段：阶段 1 补全 11 个 handler 埋点 / 阶段 3 加 session_id/suggested_by_ai 字段 / 阶段 4 加 before_state/after_state 字段 + 时间轴可视化 + 导出报告）：`user_actions` 表加 `before_state TEXT`/`after_state TEXT` 快照字段（幂等，**仅结构操作** split/delete/merge/move/duplicate/batch_delete/freeze/reverse 写入快照，transform/speed/volume/color 等参数调整复用现有 params_json 不写快照以避免高频编辑导致数据库膨胀）；`getActionTimeline(projectID)` API；`ActionSummaryPanel` canvas 时间轴可视化；`GET /api/projects/:id/actions/report` 聚合报告；`ExportPage.tsx` 导出完成后显示完整报告（采纳率/操作分布饼图/编辑时长统计）。
- **性能优化**：
  - SQLite 索引补全（6 个）：clips(project_id,sort_order)/sources(project_id,quick_hash)/exports(project_id)/markers(project_id,position_sec)/snaps(project_id,stack,seq)/keyframes(clip_id,time_sec)。
  - 导出 probe 并行化（errgroup，N×10s → ~10s）。
  - 前端 `React.memo` 包裹 10 个子组件 + `useMemo` 稳定 `clipStartsSec`/`currentClip`/`currentFps`/`currentSrcFrame`；`refresh` 包 `useCallback`。
  - Canvas 分层（静态层离屏缓存色块/缩略图/波形/分组框 + 动态层每帧重绘播放头/选中高亮/标记点）+ 高 DPI 适配（`canvas.width = W * dpr`）+ **ResizeObserver 监听容器尺寸变化时重建静态层离屏 canvas（防抖 200ms）**。
  - `ExportPage`/`SourceLibrary`/`SourceBrowser`/`ActionSummaryPanel` 用 `React.lazy + Suspense` 懒加载。
  - `PreviewPlayer.tsx` 视频 seek 用 `requestAnimationFrame` 节流（~10 次/秒）。
- **P-05/P-06 声明**：P-05（帧级时间线缩放）已由 V1 strip 缩略图（10×10 网格）满足，本阶段不额外优化；P-06（存储分层与清理）首版不做配额/引用计数，仅保留现有 SSD 余量告警（`internal/diskstat`）+ 手动清理，自动删除/分层排后。

### 阶段 5（切片 31：真机验证 + 最终测试）
- Docker 容器重建 + 健康检查（含数据库迁移验证：ai_plans/ai_strategy_weights 表 + 6 个新索引存在）。
- 电脑浏览器全功能端到端测试：登录 → 新建项目 → 导入素材 → 编辑（split/trim/delete/move/merge/duplicate/transform/speed/volume/color/freeze/reverse/marker/keyframe/batch_delete）→ AI 计划生成/应用 → AI 建议气泡 → 预览（播放/暂停/全屏/scrub/帧步进/时间码显示正确）→ 导出 → 撤销/重做。
- 手机浏览器真机测试（Tailscale `http://{tailscale-ip}:8080`）：触摸交互（双指缩放/长按拖动/修剪手柄/磁吸反馈）+ 性能感知。
- 多 subagent 多维度真机测试：
  - 功能完整性（Docker API + 浏览器自动化验证所有 P0+P1+L-05/L-06/L-07）。
  - 性能指标（P-03 中线帧 p95 < 300ms / P-04 主线程单帧 < 16ms / P-08 1080p 1 分钟 < 数分钟；Canvas 分层前后对比）。
  - 弱网降级 + **崩溃恢复**（10-30Mbps 上行 + 500ms 延迟验证 480p 代理降级 + 离线只读 + 重连恢复 + 编辑→docker compose down→up→验证项目状态恢复到最后一次自动保存）。
  - 4K 全流程（4K 素材导入 → 编辑 → 导出全链路验证）。
- 最终文档同步 + tag `v1.0-p1-complete` 发布。

## Impact

- **Affected specs**: 需求文档 §10 L-05/L-06/L-07；路线图 `2026-06-25-next-phase-roadmap.md`（标题待更新为"切片27-31"）。
- **Affected code**:
  - 后端：`internal/api/api.go`（handlers + 路由）、`internal/store/store.go`（事务 + 新表 + 索引）、`internal/media/export.go`（关键帧/sendcmd）、`internal/session/lock.go`（Refresh 调用）、新增 `internal/llm/`、`internal/ai/`。
  - 前端：`web/src/EditorPage.tsx`（巨型组件 + AI 集成）、`web/src/Timeline.tsx`（计划层 overlay + 性能优化）、`web/src/PreviewPlayer.tsx`（seek 节流）、`web/src/api.ts`（AI API）、`web/src/ActionSummaryPanel.tsx`（采纳率）、`web/src/keyframeMath.ts`（除零防护）、新增 `web/src/AISuggestionBubble.tsx`（AI 计划预览复用 `ParamPanel.tsx` 增设计划条目区块，不单独建 `AIPlanPanel.tsx`）。
- **数据库迁移**：新增 `ai_plans`/`ai_strategy_weights` 表；`user_actions` 表加 `session_id`/`suggested_by_ai`/`before_state`/`after_state` 字段；新增 6 个索引（幂等迁移）。
- **配置**：在 `internal/config/config.go` 的 `Config` 结构体新增 `LLM` 字段：
  ```go
  type Config struct {
      // ... 现有字段
      LLM LLMConfig `yaml:"llm"`
  }
  type LLMConfig struct {
      Provider string `yaml:"provider"` // "cloud" | "ollama" | "hybrid"
      APIKey   string `yaml:"api_key"`
      Endpoint string `yaml:"endpoint"`
      Model    string `yaml:"model"`
  }
  ```
  在 `config.example.yaml` 添加 llm 段模板（`config.yaml` 在 `.gitignore` 中，由用户自行复制并填写）：
  ```yaml
  llm:
    provider: "cloud"  # cloud | ollama | hybrid
    api_key: ""
    endpoint: "https://api.deepseek.com/v1/chat/completions"
    model: "deepseek-chat"
  ```

## ADDED Requirements

### Requirement: 阶段 1 审核修复
The system SHALL 修复本轮多维度审核发现的 8 个高危问题（后端 3 + 前端 5）和精选中危问题，确保 AI 功能开发建立在稳定的代码基础之上。

#### Scenario: 会话锁续期
- **WHEN** 用户编辑超过 30 分钟
- **THEN** 会话锁通过编辑 handler 写时续期保持有效，其他会话无法 Acquire

#### Scenario: PushHistory 与 ReplaceClips 原子化
- **WHEN** 任意编辑 handler 调用 PushHistory 后 ReplaceClips 失败
- **THEN** 整个事务回滚，undo 栈不产生无效快照

#### Scenario: 调速片段分割正确
- **WHEN** 用户对 speed=2 的片段在中线位置分割
- **THEN** 分割点落在源帧的 1/2 处而非 1/4 处

#### Scenario: 乐观更新失败回滚
- **WHEN** 调速/调色/淡入淡出/音量 API 调用失败
- **THEN** 前端 state 和 clips 回滚到操作前状态，UI 不显示错误的新值

#### Scenario: 关键帧除零防护
- **WHEN** 两个关键帧 time_sec 相同
- **THEN** 前端 `interpolateKeyframes` 跳过该区间返回前一个关键帧值，预览画面不消失

#### Scenario: 关键帧切换片段竞态
- **WHEN** 用户在 await addKeyframe 期间切换到另一片段
- **THEN** 返回的关键帧列表属于原片段，不会被设为新片段的关键帧

#### Scenario: freeze 后 right 片段为 0 长度
- **WHEN** freeze 帧 = 片段最后一帧导致 right 片段时长为 0
- **THEN** right 片段不创建（或长度为 0），其关键帧直接丢弃，不产生负 time_sec

### Requirement: L-06 AI 策略计划生成
The system SHALL 在用户导入素材后，调用 LLM 生成 JSON 剪辑计划，前端以彩色标记预览，用户确认后应用为实际片段操作。

#### Scenario: 生成计划
- **WHEN** 用户点击「生成 AI 计划」按钮
- **THEN** 后端收集素材元数据 + 缩略图描述 + 波形特征，调用 LLM 生成 JSON 计划，存入 ai_plans 表

#### Scenario: 计划预览
- **WHEN** 计划生成完成
- **THEN** Timeline 显示彩色半透明标记层（独立 overlay canvas），每条建议可独立接受/拒绝

#### Scenario: 应用计划
- **WHEN** 用户点击「应用」按钮
- **THEN** 计划转为实际片段操作（split/delete/transform/speed），undo 栈记录

#### Scenario: LLM 调用失败
- **WHEN** LLM 服务不可用（API 限流/Ollama 加载失败/超时 30s + 重试 1 次仍失败）
- **THEN** 后端返回 503，前端显示"AI 服务暂不可用，可重试"按钮，不阻塞编辑流程

#### Scenario: plan_json schema 校验
- **WHEN** LLM 返回的 JSON 不符合 schema（未知 action 类型/clip_index 越界/at_sec 超出片段时长）
- **THEN** apply 端点跳过冲突项并记录到响应 `skipped` 数组，全部冲突时返回 207 多状态

### Requirement: L-05 AI 学习剪辑策略
The system SHALL 基于用户操作日志（user_actions）分析剪辑模式，生成 5 类个性化建议（split/delete/keep/rotate/zoom），并在分割/删除等操作前显示。

#### Scenario: 操作模式分析（5 维度）
- **WHEN** 用户在项目内累计 10 次以上编辑操作
- **THEN** 系统统计平均片段时长/切点频率/删除片段特征/保留片段特征/旋转分布/缩放分布/调速分布，生成 PatternStats

#### Scenario: 个性化建议（5 类）
- **WHEN** 用户选中片段准备操作
- **THEN** 系统基于历史模式显示 `suggest_split`/`suggest_delete`/`suggest_keep`/`suggest_rotate`/`suggest_zoom` 之一，用户可接受或忽略

#### Scenario: 采纳率统计
- **WHEN** 用户导出项目
- **THEN** ActionSummaryPanel 显示 AI 建议采纳率（接受数/总建议数）

### Requirement: 性能优化
The system SHALL 通过 SQLite 索引、并行 probe、React.memo、Canvas 分层、懒加载等手段，满足 P-03（中线帧 p95 < 300ms）和 P-04（主线程单帧 < 16ms）指标。

#### Scenario: SQLite 索引生效
- **WHEN** ListClips/ListSources/ListMarkers 等查询执行
- **THEN** 使用 (project_id, sort_order) 等复合索引，避免全表扫描

#### Scenario: 导出 probe 并行
- **WHEN** 项目有 N 个片段需要 probe
- **THEN** errgroup 并行执行，总耗时从 N×10s 降至 ~10s

#### Scenario: Canvas 高 DPI 适配 + resize 重建
- **WHEN** 在 Retina/手机高清屏上渲染 Timeline，或窗口/容器尺寸变化
- **THEN** canvas 乘 devicePixelRatio 绘制清晰不模糊；ResizeObserver 防抖 200ms 重建静态层离屏 canvas

## MODIFIED Requirements

### Requirement: F-13 断网只读
原 V3 修复仅在 UI 显示离线横幅，但未真正禁用编辑。本阶段修改为：所有写 handler 在 `online=false` 时直接 return 并提示，确保只读语义一致。

### Requirement: L-07 操作日志
原 L-07 基础版只覆盖 12 个 handler，本 spec 横跨阶段 1/3/4 扩展为完整版：阶段 1 补全 11 个缺失 handler 埋点（copyAttrs/replace/paste/7 个分组/aspect）；阶段 3 加 session_id/suggested_by_ai 字段；阶段 4 加 before_state/after_state 快照字段（仅结构操作）+ 时间轴可视化 + 导出报告。

## REMOVED Requirements

### Requirement: ProbeDurationSec 死代码
**Reason**: 函数定义但全代码库未调用，属 V1 残留。
**Migration**: 直接删除，无影响。

### Requirement: Timeline onSeek 死代码
**Reason**: prop 声明但组件内从未调用，EditorPage 传空函数。
**Migration**: 删除 prop 声明和 EditorPage 传值。
