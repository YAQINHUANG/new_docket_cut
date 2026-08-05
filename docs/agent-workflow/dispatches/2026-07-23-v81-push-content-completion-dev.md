# V81 切片 Agent 提示词：FR-6.3 推送内容补全

> 切片 ID：`V81-push-content-completion`
> 输出日期：2026-07-23
> 基线：V80（commit `90ce820`，1935 passed / SCHEMA_VERSION=19）+ 外环审核 `docs/superpowers/reviews/2026-07-23-v80-push-config-roundtrip-device-qa.md`
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V81-push-content-completion`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/code-review-bugfix.md`（本切片以需求偏离修复为主）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；`security-and-hardening`；真机 `browser-testing-with-devtools`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`
- `docs/01-需求.md` FR-6.3（推送内容须含买入/卖出摘要、评分、理由、风险、数据日期、策略版本和免责声明）
- `docs/superpowers/reviews/2026-07-23-project-status-audit.md`（DEVIATION-1 依据）
- `quantrec/notifications/service.py`（`PushService.trigger_push` L40-54）
- `quantrec/services/recommendation_service.py`（`RecommendationResult` dataclass 字段）
- `quantrec/api/routes/push.py`（推送 API 路由）
- `tests/unit/test_push_service.py`
- `docs/08-开发进度.md` V46（V80 基线）

## 切片范围

### 问题（外环已确认）

**DEVIATION-1（FR-6.3）**：推送内容不完整

- **需求**：推送内容须含买入/卖出摘要、评分、**理由**、**风险**、数据日期、**策略版本**和免责声明
- **实际**：`PushService.trigger_push` 生成的 body 仅含 data_date + count + top3(code/action/score) + 免责声明
- **缺失**：`strategy_version`、`params_version`、`reason_summary`（理由）、`risk_json`（风险）
- **位置**：`quantrec/notifications/service.py:40-54`

### 必须交付

1. **推送内容补全**
   - `trigger_push` 接收 top3 的 `reason_summary` 和 `risk` 摘要，拼入 body
   - 从 `RecommendationResult` 传递 `strategy_version`/`params_version`
   - 推送正文格式：

     ```text
     📊 量化推荐摘要（{data_date}）
     
     策略版本：{strategy_version} v{params_version}
     
     🟢 买入推荐（{buy_count} 只）
     1. {code} {name} - {action}（评分 {score}）
        理由：{reason_summary}
        风险：{risk_flags}
     
     🔴 卖出推荐（{sell_count} 只）
     ...
     
     ⚠️ 免责声明：本内容仅供参考，不构成投资建议。投资有风险，入市需谨慎。
     ```

2. **TDD**
   - RED→GREEN：推送内容包含 strategy_version/params_version/reason_summary/risk
   - 测试覆盖：body 字符串包含所有必需字段
   - 零真实外网

3. **文档同步**
   - `docs/01-需求.md` FR-6.3 标记已完成
   - `docs/08-开发进度.md` 追加 V81 行
   - `docs/PROJECT-AGENT-OVERLAY.md` §4/§6
   - `.memory/memory.json` current_slice / completed_slices / next_slice

### 非目标

- 不修复 FR-8.8/18.6 LLM 降级策略（记 V1.1 后续候选）
- 不修复 UI 原型偏离（推送面板 radio 互斥 vs checkbox 并排、独立设置页 vs 仪表盘折叠面板）
- 不做 M8b / 10-Agent
- 不升级 SCHEMA_VERSION
- 不重写推送 UI 面板

### 退出门禁

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → ≥1935 passed
- alerts 单独跑 → 39 passed；合计 ≥1935 + 本切片新增
- SCHEMA_VERSION=19
- 真机三重门：`scripts/device_qa_check.py` 全 PASS
- API：推送 body 包含 strategy_version/params_version/reason_summary/risk 字段——用测试/临时脚本验证
- Chrome：推送历史页面查看推送内容，确认包含理由和风险

### 红线

- 密钥/webhook 不进日志、不进 HTTPException detail
- CORS / Repository / core 无 IO / 测试零外网
- commit 中文；默认不 push
- 不改 API 响应契约（推送 body 是内部格式，非 API 契约）
- 不改前端 JS 逻辑（仅改后端推送内容生成）

## 内环步骤（PHASE-WORKFLOW §6）

### ① 清理工作区

- 基线 `90ce820` 或其后 commit；跑基线测试记数

### ② writing-plans

- 输出 `docs/superpowers/plans/2026-07-23-v81-push-content-completion.md`

### ③ 计划审核（3 路）

- A 安全+推送内容格式
- B 测试边界
- C 文档/UI 契约
- 无批准计划前禁止④（若用户已授权本 dispatch，③ 通过即可④）

### ④ TDD → ⑤ 全量回归 → ⑥ 对抗修 P0/P1 → ⑦ 文档同步 → ⑧ commit

### ⑦ 文档同步清单

- `docs/01-需求.md` FR-6.3 标记已完成
- `docs/08-开发进度.md` 追加 V81 行
- `docs/PROJECT-AGENT-OVERLAY.md` §4/§6
- `.memory/memory.json` current_slice / completed_slices / next_slice

## 真机测试要求（强制）

### 1. 真机三重门

```powershell
.\.venv\Scripts\python -m quantrec start
.\.venv\Scripts\python scripts\device_qa_check.py
```

### 2. 推送内容验证（必做）

- 触发一次推送（手动调用 `PushService.trigger_push` 或通过 API）
- 检查推送 body 包含：strategy_version、params_version、reason_summary、risk
- 用测试脚本验证，**禁止**在日志打印真实 webhook

### 3. Chrome DevTools

- 推送历史页面：查看推送内容，确认包含理由和风险
- 控制台无应用 JS 错误

### 4. 真机报告

- 输出 `docs/superpowers/reviews/2026-07-23-v81-push-content-completion-device-qa.md`
- 失败则 hotfix，不得宣称完成

## V82 后续候选（本切片不做）

- FR-8.8/18.6 LLM 降级策略修复（静默降级 Mock → 校验失败提示配置）
- UI 原型偏离修复（推送面板 radio 互斥 vs checkbox 并排、独立设置页 vs 仪表盘折叠面板）
- M8b 博主 ASR
- TD-44 覆盖率 / TD-8 / TD-20
- Telegram 真发
