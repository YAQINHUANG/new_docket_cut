# V83 切片 Agent 提示词：FR-8.8/18.6 LLM 降级策略修复

> 切片 ID：`V83-llm-degradation-policy`
> 输出日期：2026-07-23
> 基线：V82（commit `6e3a601`，1956 passed / SCHEMA_VERSION=19）+ 外环审核 3 路对抗性审核通过
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V83-llm-degradation-policy`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/feature-addition.md`（本切片以需求偏离修复为主）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；`security-and-hardening`；真机 `browser-testing-with-devtools`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`
- `docs/01-需求.md` FR-8.8 + FR-18.6（无可用 LLM 时多 Agent 入口运行前校验失败并提示配置，不影响模板报告入口）
- `docs/superpowers/reviews/2026-07-23-project-status-audit.md`（DEVIATION-2 依据）
- `quantrec/agents/engine.py`（`_init_provider` 静默降级 MockProvider L120-132）
- `quantrec/api/routes/agents.py`（Agent session 创建路由）
- `tests/unit/test_agent_engine.py`
- `tests/unit/test_api_agents.py`

## 切片范围

### 问题（外环已确认）

**DEVIATION-2（FR-8.8 / FR-18.6）**：无 LLM 时静默降级 Mock 而非校验失败

- **需求**：「无可用 LLM 时该入口运行前校验失败并提示配置，不影响模板报告入口」
- **实际**：`AgentRunner._init_provider` 无可用 LLM 时自动降级到 MockProvider，分析继续运行产出 mock 结果，不向用户报错
- **位置**：`quantrec/agents/engine.py:120-132`

### 必须交付

1. **API 层校验**
   - 在 `api/routes/agents.py` 创建 session 前校验是否有 enabled 且 health check 通过的 LLM provider
   - 无可用 LLM 时返回 422 提示配置（类似 SMTP 门禁模式）
   - 错误消息：「未检测到可用的 LLM 配置，请在设置中配置 LLM API Key」

2. **AgentRunner 降级标注**
   - AgentRunner 内部降级可保留为容错机制
   - 但须在 result 中显式标注 `degraded=true`
   - 前端提示「LLM 降级运行中，结果仅供参考」

3. **TDD**
   - RED→GREEN：无 LLM 时创建 Agent session 返回 422
   - 测试覆盖：有 LLM 时正常创建、无 LLM 时 422、降级标注 degraded=true
   - 零真实外网

4. **文档同步**
   - `docs/01-需求.md` FR-8.8/18.6 标记已修复
   - `docs/08-开发进度.md` 追加 V83 行
   - `docs/PROJECT-AGENT-OVERLAY.md` §4/§6
   - `.memory/memory.json` current_slice / completed_slices / next_slice

### 非目标

- 不修复推送面板 UI 偏离（radio 互斥 vs checkbox 并排、独立设置页 vs 仪表盘折叠面板）（记 V1.1 后续候选）
- 不做 M8b 博主 ASR
- 不升级 SCHEMA_VERSION
- 不修改模板报告入口（FR-8.7 不依赖 LLM 保持不变）

### 退出门禁

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → ≥1956 passed
- alerts 单独跑 → 39 passed；合计 ≥1956 + 本切片新增
- SCHEMA_VERSION=19
- 真机三重门：`scripts/device_qa_check.py` 全 PASS
- API：无 LLM 时 POST /api/agents/sessions 返回 422
- Chrome DevTools：Agent 分析页面无 LLM 时显示提示

### 红线

- 密钥/webhook 不进日志、不进 HTTPException detail
- CORS / Repository / core 无 IO / 测试零外网
- commit 中文；默认不 push
- 不改模板报告入口（FR-8.7 纯规则不依赖 LLM）
- 不改 API 响应契约（仅新增 422 错误路径）
- 不改前端 JS 逻辑（仅后端校验+错误返回）

## 内环步骤（PHASE-WORKFLOW §6）

### ① 清理工作区

- 基线 `6e3a601` 或其后 commit；跑基线测试记数

### ② writing-plans

- 输出 `docs/superpowers/plans/2026-07-23-v83-llm-degradation-policy.md`

### ③ 计划审核（3 路）

- A 安全+LLM 降级策略
- B 测试边界
- C 文档/契约
- 无批准计划前禁止④（若用户已授权本 dispatch，③ 通过即可④）

### ④ TDD → ⑤ 全量回归 → ⑥ 对抗修 P0/P1 → ⑦ 文档同步 → ⑧ commit

### ⑦ 文档同步清单

- `docs/01-需求.md` FR-8.8/18.6 标记已修复
- `docs/08-开发进度.md` 追加 V83 行
- `docs/PROJECT-AGENT-OVERLAY.md` §4/§6
- `.memory/memory.json` current_slice / completed_slices / next_slice

## 真机测试要求（强制）

### 1. 真机三重门

```powershell
.\.venv\Scripts\python -m quantrec start
.\.venv\Scripts\python scripts\device_qa_check.py
```

### 2. API 功能验证（必做）

- 无 LLM 配置时 POST /api/agents/sessions 返回 422
- 错误消息不含 traceback/api_key
- 有 LLM 配置时正常创建 session

### 3. Chrome DevTools UI 验证

- Agent 分析页面无 LLM 时显示提示
- 控制台无应用 JS 错误

### 4. 真机报告

- 输出 `docs/superpowers/reviews/2026-07-23-v83-llm-degradation-policy-device-qa.md`
- 失败则 hotfix，不得宣称完成

## V84 后续候选（本切片不做）

- 推送面板 UI 偏离修复（radio 互斥 vs checkbox 并排、独立设置页 vs 仪表盘折叠面板）
- M8b 博主 ASR
- TD-44 覆盖率 / TD-8 / TD-20
- Telegram 真发
