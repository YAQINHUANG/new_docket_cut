# V82 切片 Agent 提示词：推送历史 UI 展示补全

> 切片 ID：`V82-push-history-ui`
> 输出日期：2026-07-23
> 基线：V81（commit `42443be`，1948 passed / SCHEMA_VERSION=19）+ 外环审核 `docs/superpowers/reviews/2026-07-23-v81-push-content-completion-device-qa.md`
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V82-push-history-ui`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/feature-addition.md`（本切片以 UI 功能补全为主）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；`frontend-ui-engineering`；真机 `browser-testing-with-devtools`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`
- `docs/01-需求.md` FR-6.3（推送内容须含买入/卖出摘要、评分、理由、风险、数据日期、策略版本和免责声明）
- `docs/superpowers/reviews/2026-07-23-v81-push-content-completion-device-qa.md`（Agent B P1-1 依据）
- `quantrec/web/static/index.html`（推送历史面板 `loadPushHistory` 函数）
- `quantrec/api/routes/push.py`（推送历史 API）
- `tests/unit/test_web_static_arch.py`（前端结构测试）
- `docs/16-UI设计规范-V1.md`（UI 规格）

## 切片范围

### 问题（外环已确认）

**Agent B P1-1**：`loadPushHistory()` 未展示新增字段 `reason_summary`/`risk`

- **现状**：V81 在推送内容中新增了 `reason_summary` 和 `risk_json` 字段，但前端推送历史面板未展示这些字段
- **需求**：推送历史应展示完整的推送内容，包括理由和风险
- **位置**：`quantrec/web/static/index.html` `loadPushHistory()` 函数

### 必须交付

1. **推送历史 UI 展示补全**
   - `loadPushHistory()` 函数中增加对 `reason_summary` 和 `risk_json` 的展示
   - 参考推荐卡片 `renderRecoList()` 的实现方式
   - 推送历史项展示：
     - 数据日期
     - 买入/卖出/持有数量
     - Top3 股票代码、动作、评分
     - **新增**：理由（reason_summary）
     - **新增**：风险标签（risk_json 中的 data_stale/suspended/limit_up_risk/notes）
     - 策略版本和参数版本
     - 免责声明

2. **TDD**
   - RED→GREEN：推送历史 HTML 包含 reason_summary 和 risk 标签
   - 测试覆盖：`test_web_static_arch.py` 新增前端结构测试
   - 零真实外网

3. **文档同步**
   - `docs/08-开发进度.md` 追加 V82 行
   - `docs/PROJECT-AGENT-OVERLAY.md` §4/§6
   - `.memory/memory.json` current_slice / completed_slices / next_slice

### 非目标

- 不修复 FR-8.8/18.6 LLM 降级策略（记 V1.1 后续候选）
- 不修复推送面板 UI 偏离（radio 互斥 vs checkbox 并排、独立设置页 vs 仪表盘折叠面板）（记 V1.1 后续候选）
- 不做 M8b / 10-Agent
- 不升级 SCHEMA_VERSION
- 不修改后端推送内容生成逻辑（V81 已完成）

### 退出门禁

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → ≥1948 passed
- alerts 单独跑 → 39 passed；合计 ≥1948 + 本切片新增
- SCHEMA_VERSION=19
- 真机三重门：`scripts/device_qa_check.py` 全 PASS
- Chrome DevTools：推送历史页面展示 reason_summary 和 risk 标签
- 控制台无应用 JS 错误

### 红线

- 密钥/webhook 不进日志、不进 HTTPException detail
- CORS / Repository / core 无 IO / 测试零外网
- commit 中文；默认不 push
- 不改后端推送内容生成逻辑（仅改前端展示）
- 不改 API 响应契约

## 内环步骤（PHASE-WORKFLOW §6）

### ① 清理工作区

- 基线 `42443be` 或其后 commit；跑基线测试记数

### ② writing-plans

- 输出 `docs/superpowers/plans/2026-07-23-v82-push-history-ui.md`

### ③ 计划审核（3 路）

- A 安全+前端代码质量
- B 测试边界
- C 文档/UI 契约
- 无批准计划前禁止④（若用户已授权本 dispatch，③ 通过即可④）

### ④ TDD → ⑤ 全量回归 → ⑥ 对抗修 P0/P1 → ⑦ 文档同步 → ⑧ commit

### ⑦ 文档同步清单

- `docs/08-开发进度.md` 追加 V82 行
- `docs/PROJECT-AGENT-OVERLAY.md` §4/§6
- `.memory/memory.json` current_slice / completed_slices / next_slice

## 真机测试要求（强制）

### 1. 真机三重门

```powershell
.\.venv\Scripts\python -m quantrec start
.\.venv\Scripts\python scripts\device_qa_check.py
```

### 2. Chrome DevTools UI 验证（必做）

- 打开推送历史页面
- 检查推送内容展示包含：reason_summary、risk 标签、strategy_version
- 控制台无应用 JS 错误

### 3. 真机报告

- 输出 `docs/superpowers/reviews/2026-07-23-v82-push-history-ui-device-qa.md`
- 失败则 hotfix，不得宣称完成

## V83 后续候选（本切片不做）

- FR-8.8/18.6 LLM 降级策略修复（静默降级 Mock → 校验失败提示配置）
- 推送面板 UI 偏离修复（radio 互斥 vs checkbox 并排、独立设置页 vs 仪表盘折叠面板）
- M8b 博主 ASR
- TD-44 覆盖率 / TD-8 / TD-20
- Telegram 真发
