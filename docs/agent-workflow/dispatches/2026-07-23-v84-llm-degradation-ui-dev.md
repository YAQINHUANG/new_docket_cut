# V84 切片 Agent 提示词：前端 LLM 降级 UI 提示与 422 触发

> 切片 ID：`V84-llm-degradation-ui`
> 输出日期：2026-07-23
> 基线：V83（commit `3219441`，1975 passed / SCHEMA_VERSION=19）+ 外环对抗审核 3 路文档漂移修复已 commit
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V84-llm-degradation-ui`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/feature-addition.md`（本切片承接 V83 后端 422+degraded 字段，补全前端 UI 入口与降级提示）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `frontend-ui-engineering`；`code-review-and-quality`；`security-and-hardening`；真机 `browser-testing-with-devtools`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`
- `docs/01-需求.md` FR-8.6 / FR-8.7 / FR-8.8 / FR-18.6
- `docs/superpowers/plans/2026-07-23-v83-llm-degradation-policy.md`（V83 红线冲突裁决原文）
- `docs/superpowers/reviews/2026-07-23-project-status-audit.md`
- `quantrec/agents/engine.py`（`has_available_llm_provider` + `_init_provider` 降级路径 + `_assemble_result` 输出 `degraded`）
- `quantrec/api/routes/agents.py`（`submit_analysis` 422 校验路径 + `get_session_detail` / `list_recent_sessions` 三路 degraded 透传）
- `quantrec/api/schemas.py`（`SessionSnapshot.degraded: bool = False` + `SessionDetail.degraded: bool = False`）
- `quantrec/web/static/index.html` 第 10 视图 Agent 分析相关 JS（含硬编码 `provider:'mock'`）
- `tests/unit/test_web_static_arch.py`（HTML 静态结构测试范式）

## 切片范围

### 问题（V83 红线裁决延迟项 + 外环遗留）

**DEVIATION-2 UI 部分（V83 留 V84+）**：V83 已完成 API 层 422 + AgentState/Snapshot degraded 字段，但受红线约束暂缓前端改动，遗留 3 项 UI 缺陷：

1. **硬编码 `provider: 'mock'`**：前端 `quantrec/web/static/index.html` 第 10 视图 Agent 分析表单提交时硬编码 `provider:'mock'`，导致 `submit_analysis` 第 1 步 `if body.provider == "mock"` 跳过 422 校验，永远不触发 V83 新增的 LLM 可用性门禁
2. **422 未捕获展示**：API 返回 422 ErrorResponse 时前端无任何提示，fetch Promise reject 但无用户可见反馈
3. **degraded 字段未展示**：`get_session_detail` / `list_recent_sessions` 已透传 `degraded: bool`，但前端列表/详情无降级标注

### 必须交付

#### 1. 前端表单修复（删除硬编码 mock）

- Agent 分析表单新增 provider 选择控件（默认 `auto`，可选 `mock`/`auto`，或仅删除硬编码改为不发 provider 字段由后端默认 `auto`）
- 推荐方案：删除 `provider:'mock'` 硬编码，让 body 不传 provider，后端 `submit_analysis` 默认 `auto` 走真实 LLM 路径，触发 V83 422 校验
- 备选方案：保留 mock 选项作为调试入口（仅「调试模式」可见），默认隐藏

#### 2. 422 错误捕获与提示

- fetch /api/agents/sessions 返回非 2xx 时解析 ErrorResponse JSON，取 `error.message` 展示
- 展示位置：Agent 分析视图顶部告警框（复用现有 `.alert` / `.alert-error` CSS 类，禁止新增裸文字 ⚠）
- 422 文案：「未检测到可用的 LLM 配置，请在设置中配置 LLM API Key」
- 其他 4xx/5xx 文案：「分析启动失败，请稍后重试」
- 错误清除：用户再次点击提交时清空旧错误

#### 3. degraded 字段展示

- Agent session 列表项：`degraded=true` 时在卡片角标显示「降级」徽章（复用 `.b-warning` 或新增 `.b-degraded` Badge）
- Agent session 详情：`degraded=true` 时顶部插入告警框「LLM 降级运行中，结果仅供参考」
- 复用 V82 模式：零 innerHTML 全 textContent/createElement 防 XSS

#### 4. TDD（HTML 静态结构测试 + JS 行为测试）

- `tests/unit/test_web_static_arch.py` 追加 V84 测试组：
  - 硬编码 `provider:'mock'` 已删除（Grep `provider:\s*['"]mock['"]` 不命中或仅出现在调试开关上下文）
  - Agent 视图存在错误告警容器（CSS 类存在性）
  - 存在 422/ErrorResponse 解析逻辑（Grep `error.message` 或等效）
  - 存在 degraded 徽章 CSS 类
  - 存在 degraded 告警文案「LLM 降级运行中，结果仅供参考」（HTML 静态文本或 JS 模板字符串）
- 零真实外网

#### 5. 文档同步

- `docs/01-需求.md` FR-8.8/18.6 标注「V84 已完成前端 UI 入口 422 触发与降级提示」（修订历史追加 V34 行）
- `docs/08-开发进度.md` 追加 V50 行（V84 切片）
- `docs/PROJECT-AGENT-OVERLAY.md` §4 当前基线 + §6 阶段顺序表追加 V84 行 + §7 关闭 TD-12 推送 UI 偏离子项（如适用）
- `.memory/memory.json` current_slice / completed_slices / next_slice
- `docs/16-UI 设计规范.md` 如有 UI 偏离需同步

### 非目标

- 不修复推送面板 UI 偏离（radio 互斥 vs checkbox 并排、独立设置页 vs 仪表盘折叠面板）（继续留 V1.1 候选）
- 不做 M8b 博主 ASR
- 不升级 SCHEMA_VERSION
- 不修改后端 API 契约（V83 已完成 422 + degraded 字段，本切片仅前端消费）
- 不修改 `formatDate` 解析逻辑（红线绝对约束）
- 不改模板报告入口（FR-8.7 纯规则不依赖 LLM 保持不变）
- 不修复 TD-8 / TD-20 / TD-44（P3 留更低优先级切片）

### 退出门禁

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore` → ≥1975 + 本切片新增 passed
- alerts 单独跑 → 39 passed
- SCHEMA_VERSION=19 不变
- 真机三重门：`scripts/device_qa_check.py` 全 PASS
- API：无 LLM 配置时 POST /api/agents/sessions body 不含 provider 字段 → 返回 422
- Chrome DevTools UI 验证（强制）：
  - 无 LLM 配置时点击 Agent 分析提交，UI 显示 422 提示文案
  - 有 LLM 配置时正常创建 session，列表/详情正常渲染
  - session `degraded=true` 时详情页显示「LLM 降级运行中，结果仅供参考」
  - 控制台无应用 JS 错误

### 红线（V83 裁决放宽边界）

V83 红线「不改前端 JS 逻辑」本切片**局部放宽**：

- **允许**：删除硬编码 `provider:'mock'`、新增 422 错误捕获与展示 JS、新增 degraded 字段渲染 JS、新增告警容器 DOM 元素与 CSS 类
- **禁止**：修改 `formatDate` 解析逻辑、修改既有视图切换/搜索/推送面板等无关 JS、修改后端 API 响应契约
- **禁止**：密钥/webhook 进日志、CORS / Repository / core 无 IO / 测试零外网
- **禁止**：commit 默认 push
- **强制**：前端零 innerHTML 拼接用户数据（沿用 V66/V82 模式）

## 内环步骤（PHASE-WORKFLOW §6）

### ① 清理工作区

- 基线 `3219441` 或其后 commit
- 跑基线测试记数（预期 1975 passed）
- `git status` 干净

### ② writing-plans

- 输出 `docs/superpowers/plans/2026-07-24-v84-llm-degradation-ui.md`
- 计划须明确：provider 字段处理方案（删除 vs 保留调试入口，二选一并说明理由）、422 捕获实现位置（fetch 封装函数 vs 内联）、degraded 渲染位置（列表项 vs 详情头 vs 两者）

### ③ 计划审核（3 路并行）

- A 前端架构 + XSS 安全 + 红线遵守
- B 测试覆盖 + JS 行为边界（422/5xx/degraded 三态）
- C 文档/契约/UI 规范一致性
- 无批准计划前禁止④（若用户已授权本 dispatch，③ 通过即可④）

### ④ TDD → ⑤ 全量回归 → ⑥ 对抗修 P0/P1 → ⑦ 文档同步 → ⑧ commit

### ⑦ 文档同步清单

- `docs/01-需求.md` FR-8.8/18.6 修订历史 V34 行
- `docs/08-开发进度.md` 追加 V50 行（V84 切片）
- `docs/PROJECT-AGENT-OVERLAY.md` §4 当前基线 + §6 阶段顺序 + §7 债务表（如有 TD 关闭）
- `.memory/memory.json` current_slice / completed_slices / next_slice

## 真机测试要求（强制）

### 1. 真机三重门

```powershell
.\.venv\Scripts\python -m quantrec start
.\.venv\Scripts\python scripts\device_qa_check.py
```

### 2. API 功能验证（必做）

- 无 LLM 配置时 POST /api/agents/sessions body 不含 provider → 422
- 有 LLM 配置时 POST /api/agents/sessions body 不含 provider → 202
- 错误消息不含 traceback/api_key

### 3. Chrome DevTools UI 验证（必做）

- 无 LLM 配置时点击 Agent 分析提交，UI 显示 422 提示文案「未检测到可用的 LLM 配置，请在设置中配置 LLM API Key」
- 有 LLM 配置时正常创建 session，列表/详情正常渲染
- session `degraded=true` 时详情页显示「LLM 降级运行中，结果仅供参考」
- session `degraded=false` 时不显示降级提示
- 控制台无应用 JS 错误（仅 TRAE Electron 自身 preload/theme 错误可接受）

### 4. 真机报告

- 输出 `docs/superpowers/reviews/2026-07-24-v84-llm-degradation-ui-device-qa.md`
- 失败则 hotfix，不得宣称完成

## V85 后续候选（本切片不做）

- 推送面板 UI 偏离修复（radio 互斥 vs checkbox 并排、独立设置页 vs 仪表盘折叠面板）
- M8b 博主 ASR + 多空辩论增强
- Telegram 真发（如产品决策反转）
- TD-44 覆盖率 / TD-8 / TD-20
- V83 外环 6 项 P1 边界问题（如本切片未顺带覆盖）

---

修订历史:

- V1 (2026-07-23): 初版 dispatch，承接 V83 红线延迟项，聚焦前端 LLM 降级 UI 提示与 422 触发。
