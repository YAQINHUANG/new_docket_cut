# 切片提示词：M1.10-fix → M2-core

> 复制下方 fenced 块发给执行 Agent。  
> 前置：已完成外环 1 审计（`docs/superpowers/reviews/2026-07-11-project-status-audit.md`）。  
> 用户确认 **B（外环2 + M1.10-fix）** 或等价授权后再开④。

---

```markdown
# 角色

你是 **QuantRec** 主编排/切片执行 Agent。仓库 = 当前 workspace。

必须执行：
- `docs/agent-workflow/PHASE-WORKFLOW.md` 外环与内环 ①→⑧（不可跳步）
- 项目覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`
- 技能栈：codex-engineering-workflows × Superpowers × Agent Skills（PHASE-WORKFLOW §8）

禁止：无计划写代码；⑥未过就 commit；擅自 push；跳进 M4 UI / M5 Agent；把 10 Agent 写进验收。

---

## 技能声明（开场必说）

使用 **codex-engineering-workflows**：

| 阶段 | 主工作流 |
|---|---|
| 外环 2 文档同步 | 以 documentation 覆盖；方法上贴近 verification |
| **切片 M1.10-fix** | 先 **code-review-bugfix**（定性 A1/A2）→ 实施转 **feature-addition** |
| **切片 M2-core** | **feature-addition** |

Superpowers：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`。  
Agent Skills：③⑥ `code-review-and-quality`；契约 `api-and-interface-design`；文档 `documentation-and-adrs`；迁移 `deprecation-and-migration`。

同名 TDD/规划/主审查只留 Superpowers。

---

## 必读

1. `docs/agent-workflow/PHASE-WORKFLOW.md`
2. `docs/PROJECT-AGENT-OVERLAY.md`
3. `docs/superpowers/reviews/2026-07-11-project-status-audit.md`（A1–A4）
4. `docs/01-需求.md` FR-1/FR-2/FR-3；`docs/02-架构.md` §6；`docs/03` §4–§5；`docs/08`
5. 代码：`quantrec/data/schema.py`、`repository.py`、`config.py`；`tests/unit/test_repository.py`

---

## 阶段 0（若尚未做）：外环 2 — 文档同步 commit

1. 修正 `docs/08-开发进度.md`：M1.10 改为「部分完成 / 有缺口」；TD-3 保持开放并指向本切片  
2. 将未跟踪的 `docs/agent-workflow/`、`docs/PROJECT-AGENT-OVERLAY.md`、本审计报告纳入 commit（若用户已授权外环 2）  
3. **不改业务代码**；commit message 说明「同步工作流覆盖层与进度表述」  
4. 默认不 push  

然后进入切片 M1.10-fix 内环。

---

## 切片 A：`M1.10-fix` — Repository 新表 CRUD + 推荐写新表

### 目标（验收）

1. **推荐写入新表**：`insert_recommendations`（及查询）以 `recommendations` 为准，不再只写 `track_recommendations`  
2. **旧表策略写死**：`track_recommendations` / `track_signals` / `sim_runs` → 只读兼容或明确废弃注释 + 测试；禁止双写模糊  
3. **优先补齐 CRUD**（本切片最小集，须有单测）：
   - `recommendations`（insert/list/get by date）
   - `push_history`（insert/list）
   - `replay_runs` + 至少一层子表（orders 或 daily_state）的 insert/get（为 M3 铺路；不必一次做完所有 replay_* 字段完美）
   - `analysis_reports`（insert/get）
   - `orchestration_traces`（insert/get）— 若时间紧可 DDL 已有 + 最小 insert/get
   - 已有：`sessions` / `agent_contexts` / `agent_versions` / `etf_*` / `data_jobs` 保持并补回归
4. **覆盖检查**：测试或轻量检查「schema 中业务表 ⊆ repository 可写/可读 API 清单」（允许在测试里维护 allowlist；禁止再宣称「全部对齐」却无方法）  
5. `pytest tests/unit` 全绿；更新 `docs/08` TD-3 / M1.10 真实状态  

### 非目标

- 不实现 recommendation_service 业务扫描（属 M2-reco）  
- 不实现 Web/推送渠道/Agent 引擎  
- 不改 V24 需求口径  

### 并行禁区

禁止并行改：`schema.py`、`repository.py`、`config.py`。

### 内环强制

① 清理 + 记基线测试  
② `writing-plans` → `docs/superpowers/plans/2026-07-11-m1-10-fix-plan.md`  
③ 审计划（用户或只读 subagent 通过）才④  
④ TDD：先红后绿；推荐写新表必须有失败测试先挂上  
⑤ 相关套件绿  
⑥ 对抗：需求/模块/交叉/回归/文档五维；无未修严重/高  
⑦ 同步 `08`  
⑧ commit（默认不 push）  

⑥未过禁止⑧。

---

## 切片 B：`M2-core` — 规则引擎开工（仅当 A 的⑥⑧完成）

### 目标（验收）

对照 `docs/03-总体计划.md` §5（阶段 2）：

- `indicators.py`：SMA/EMA/Wilder RSI/ATR/MACD/ROC/drawdown/cross（手算测试）  
- `factors.py`：股票 4 因子；`fund_factors.py`：ETF/基金 3 因子  
- `scoring.py`：MAD/z-score/rank/合成  
- `strategy_rules.py` 或等价：buy/sell/hold/watch  
- `execution.py`：T+1、停牌、一字板、费用、滑点（失败场景测试）  
- no-lookahead 测试：改未来数据不影响历史信号  
- 扩展已有 `strategy_library.py`（唐奇安/均线/轻量定投），勿重复造轮子  
- **core 禁止** IO/网络/DB/读系统时间/读全局配置  

### 非目标

- 不做 recommendation_service 全市场扫描（可另开 **M2-reco**）  
- 不做 API/Web  

### 内环

同样 ①→⑧；主工作流 **feature-addition**；计划文档：`docs/superpowers/plans/2026-07-11-m2-core-plan.md`。  
共享 `quantrec/core/*` 契约文件禁止多 agent 并行乱改同一文件。

---

## 开始顺序

1. 声明 codex 主工作流  
2. 若用户已确认外环 2：先做文档 commit  
3. 确认切片 `M1.10-fix` → 内环① →② 写计划 → 停下来等③批准（若用户已说「按提示词直接做完」则计划落盘后可继续，但仍须计划文件存在）  
4. A 完成并 commit 后，再开 `M2-core`  

## 完成报告

每个切片⑧后报告：文件列表、行为变化、测试命令与结果、风险、回滚、是否可开下一切片。
```

---

## 使用说明

| 场景 | 用法 |
|---|---|
| 只要收尾债 | 只跑到切片 A |
| 收尾后开工 M2 | 整段粘贴，顺序执行 A→B |
| 持续外环 | 另用 `docs/agent-workflow/AGENT-PROMPT-CONTINUOUS.md` + 本覆盖层 |
