# V70 切片 Agent 提示词：TD-18 Repository 日期列归一化

> 切片 ID：`V70-td18-date-normalization`
> 输出日期：2026-07-20
> 基线：V69（commit `e68bb51`，1772 passed / 7 deselected / SCHEMA_VERSION=18）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`（V69 同步后）
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V70-td18-date-normalization`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/refactor-simplify.md`（行为不变的精简/去重 + 架构债务修复）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V69 真源指针）
- `docs/01-需求.md` § 数据契约
- `docs/02-架构.md`（V32）§6.2 Repository + §6 数据层
- `.memory/memory.json`（`td_notes.TD-18` / `open_td` 含 TD-18）
- `quantrec/data/repository.py`（被改主体）
- `quantrec/data/schema.py`（确认 SCHEMA_VERSION=18 不变）
- `tests/unit/test_repository.py` / `tests/unit/test_replay_repository.py`（现有测试基线）

## 切片范围

### TD-18：Repository 多处日期列返回字符串未做 datetime 归一化（P2 债务）

**问题**：`quantrec/data/repository.py` 中 `_cols_to_datetime_ns` 工具函数已在 `stock_daily/index_daily/etf_daily/fund_nav/recommendations` 等方法应用，但 `replay_*` 子表与若干 dict 返回方法的日期列仍返回 SQLite 字符串（object dtype），导致下游 pandas 操作（如日期比较、resample）行为不一致。

**当前已归一化（不动）**：

- 行情表：`stock_daily/index_daily/etf_daily/fund_nav` 的 `date` 列
- 推荐表：`recommendations` 的 `as_of/generated_at`
- `data_date` 列**保持字符串**（契约为 YYYY-MM-DD 字符串，非 datetime）

**待归一化（本切片修复）**——返回 `pd.DataFrame` 的方法，追加 `_cols_to_datetime_ns` 调用：

| 方法 | 文件位置（行号约） | 待归一化列 |
|---|---|---|
| `get_replay_daily_state(run_id)` | repository.py:1288 | `["date"]` |
| `get_replay_orders(run_id)` | repository.py:1325 | `["order_date"]` |
| `get_replay_trades(run_id)` | repository.py:1374 | `["fill_date"]` |
| `get_replay_positions(run_id)` | repository.py:1413 | `["date"]` |
| `get_replay_events(run_id)` | repository.py:1452 | `["date"]` |

**明确不修复（本切片范围外，留后续切片）**：

- 返回 `dict` / `list[dict]` 的方法：`list_push_history` / `get_replay_run` / `list_replay_runs` / `list_alert_history` 等。这些方法的日期字段（如 `created_at/finished_at/triggered_at`）保持字符串（ISO 格式），改动会破坏现有 API JSON 响应契约。如需统一，应另开切片+API 契约测试。

**修复策略**（外科式，行为可预期）：

1. 在上述 5 个 `get_replay_*` 方法的 `return pd.DataFrame(rows, columns=cols)` 前插入一行：

   ```python
   _cols_to_datetime_ns(df, [...])
   ```

   具体模板：

   ```python
   df = pd.DataFrame(rows, columns=cols)
   _cols_to_datetime_ns(df, ["date"])  # 或 ["order_date"] / ["fill_date"]
   return df
   ```

2. 空 DataFrame 分支（`if not rows: return pd.DataFrame(columns=cols)`）保持不变，但建议追加 `df["date"] = pd.Series(dtype="datetime64[ns]")` 与现有 `_empty_daily` 模式一致——**此为可选优化**，若现有测试不要求则不强加，避免范围扩散。
3. 不改 SQL、不改 schema、不改方法签名、不改其他方法的日期返回类型。

**红线**：

- 不改 `Repository` 类签名（仅 5 个方法内部追加工具函数调用）
- 不改 SQL 查询
- 不改 schema（SCHEMA_VERSION=18 保持不变）
- 不改 `data_date` 列（保持字符串契约）
- 不改返回 `dict`/`list[dict]` 的方法（避免 API 契约破坏）
- 不改 `core` 层
- 不改前端（前端读取 DataFrame 经 API JSON 序列化后是 ISO 字符串，行为不变）

## 内环步骤（强制 ①→⑧）

### ① 清理工作区

- `git status` 确认 HEAD 为 `e68bb51 V69-td9-holdings-analyst: TD-9 基金持仓+分析师评级数据接入切片闭环`
- `git log -n 1 --oneline` 验证基线
- 跑基线测试：`.\.venv\Scripts\python -m pytest -q --tb=no -W ignore --ignore=tests/unit/test_performance.py --ignore=tests/unit/test_tushare_provider.py --ignore=tests/unit/test_akshare_provider.py --ignore=tests/unit/test_capital_flow_provider.py --ignore=tests/unit/test_holder_number_provider.py`（预期 1772 passed / 7 deselected）
- 跑 schema 验证：`.\.venv\Scripts\python -c "from quantrec.data.schema import SCHEMA_VERSION; print('SCHEMA_VERSION =', SCHEMA_VERSION)"`（预期 18）
- 记录基线结果到 plan 文档

### ② writing-plans

- 输出计划文档：`docs/superpowers/plans/2026-07-20-v70-td18-date-normalization.md`
- 计划文档必须包含：
  - 切片范围（TD-18 DataFrame 5 方法子集）
  - 改动清单（repository.py 5 处 + 测试文件）
  - 测试清单（新增/修改测试用例）
  - 风险与回滚策略（git revert 单 commit）
  - 退出门禁（≥1782 passed / 0 failed / 7 deselected / SCHEMA_VERSION=18 不变）
- 计划文档 V1 落盘后进入 ③

### ③ 多 Agent 审计划

- 并行 3 路只读 Subagent 对抗审核计划：
  - **subagent A**：架构正确性（5 方法选择是否完备 / 是否漏修其他 DataFrame 方法 / `_cols_to_datetime_ns` 用法 / Repository 红线）
  - **subagent B**：测试与边界（空 DataFrame 分支 / NaT 处理 / 时区 / 与 `data_date` 字符串契约不冲突 / 下游消费者 replay_service/analysis_service 是否依赖字符串日期）
  - **subagent C**：业务影响面（API JSON 序列化路径 / 前端是否依赖字符串日期 / 时光盘视图是否受影响 / 调用链回归）
- 收集 P0/P1 修正项，更新计划文档到 V2
- 计划批准后才进入 ④

### ④ 并行 TDD（多 Subagent）

- **subagent X**：5 个 `get_replay_*` 方法日期归一化
  - RED：新增测试 `tests/unit/test_repository_date_normalization.py`（断言 5 方法返回 DataFrame 的 date/order_date/fill_date 列 dtype 为 `datetime64[ns]`，含空 DataFrame 分支）
  - GREEN：5 处追加 `_cols_to_datetime_ns(df, [...])` 调用
- 共享核心文件 `repository.py` 不与其他 subagent 并行改：本切片仅 1 个 subagent 改 repository.py
- 如发现下游消费者（replay_service 等）因 dtype 改变导致测试失败，**外科式修复**（如 `.astype(str)` 在调用边界或 `_get_bar_on_date` 内部适配），不扩大范围

### ⑤ 测试

- `.\.venv\Scripts\python -m pytest tests/unit -q`（核心套件绿）
- `.\.venv\Scripts\python -m pytest -q --tb=no -W ignore --ignore=tests/unit/test_performance.py --ignore=tests/unit/test_tushare_provider.py --ignore=tests/unit/test_akshare_provider.py --ignore=tests/unit/test_capital_flow_provider.py --ignore=tests/unit/test_holder_number_provider.py`（全量绿，预期 ≥1782 passed）
- 零真实外网请求（conftest 全局阻断）
- 零回归（V69 1772 测试全过 + 新增 ≥10 测试）

### ⑥ 多维交叉对抗 + 测

- 并行 3 路只读 Subagent 对抗审核代码：
  - **subagent A**：代码正确性 + Repository 红线（5 方法 dtype 一致性 / 空 DataFrame 分支 / `_cols_to_datetime_ns` 调用位置 / 无其他方法受影响）
  - **subagent B**：测试覆盖与回归（5 方法 dtype 断言 / 空 DataFrame 分支 / 下游 replay_service 调用链 / API JSON 序列化路径 / 时光盘前端）
  - **subagent C**：文档与契约同步（`.memory/memory.json` td_notes 更新 / `docs/08-开发进度.md` TD-18 状态 / `docs/02-架构.md` §6.2 是否需追加说明 / `docs/PROJECT-AGENT-OVERLAY.md` TD-18 表格状态）
- 收集 P0/P1 修正项，外科式修复
- 无未修严重/高才进入 ⑦

### ⑦ 同步文档

- `.memory/memory.json`：
  - `current_slice` → `V70-td18-date-normalization（...）`
  - `completed_slices` 追加 `V70-td18-date-normalization`
  - `closed_td` 追加 `TD-18`
  - `open_td` 移除 `TD-18`
  - `td_notes.TD-18` 追加「已修复 V70」标记
  - `test_baseline.total` 1772→≥1782，`baseline_version` V69→V70，`last_run` 2026-07-20
  - 新增 `key_decisions.D37` 记录 V70 切片决策（含「返回 dict/list[dict] 方法留后续切片」决策项）
  - `audit_findings` 更新
- `docs/08-开发进度.md`：追加 V70 修订历史 + V70 版本表条目 + 当前基线更新（测试数 1772→≥1782）
- `docs/PROJECT-AGENT-OVERLAY.md`：
  - §2 真源指针 08 当前版本号同步
  - §3 全量测试预期 1772→≥1782
  - §4 当前基线整段重写对齐 V70
  - §5 阶段顺序追加 V70 切片
  - §6 阶段顺序表补 V70 一行
  - §7 关闭 TD-18（P2 → ~~P2~~ 已修复）
  - 追加新修订历史

### ⑧ commit（默认不 push）

- `git add` 显式列出本切片文件
- `git commit -F` 中文 commit message（参考 V67/V68/V69 commit 风格）
- commit message 模板：

```text
V70-td18-date-normalization: TD-18 Repository 日期列归一化切片闭环

TD-18 修复：
- get_replay_daily_state 追加 _cols_to_datetime_ns(df, ["date"])
- get_replay_orders 追加 _cols_to_datetime_ns(df, ["order_date"])
- get_replay_trades 追加 _cols_to_datetime_ns(df, ["fill_date"])
- get_replay_positions 追加 _cols_to_datetime_ns(df, ["date"])
- get_replay_events 追加 _cols_to_datetime_ns(df, ["date"])

决策项：返回 dict/list[dict] 的方法（list_push_history/get_replay_run/list_replay_runs/list_alert_history 等）保持字符串日期，避免破坏 API JSON 响应契约，留后续切片。

测试：新增 N 测试（test_repository_date_normalization）；1772→≥1782 passed（+N，超过退出门禁 ≥1782）；7 deselected 不变；SCHEMA_VERSION=18 不变

红线全过：不改 Repository 类签名；不改 SQL；不改 schema；不改 data_date 字符串契约；不改 dict/list[dict] 返回方法；不改 core 层；不改前端
```

## 真机三重门（开发完成后强制执行）

### 第一门：API 200 验证

启动服务：`.\.venv\Scripts\python -m quantrec start --no-browser --port 8000`

使用 `scripts/device_qa_check.py` 验证 8 端点全 200：

```bash
.\.venv\Scripts\python scripts/device_qa_check.py
```

或手动验证：

- `GET /api/system/status` 200 + `schema_version=18` + `db_healthy=true`
- `GET /api/data/equity-source` 200
- `GET /api/recommendations/today` 200
- `GET /api/chips/peaks?limit=5` 200
- `GET /api/risks/summary` 200
- `GET /api/alerts` 200
- `GET /api/knowledge/docs` 200
- `GET /api/fundamentals/600000/holdings` 200
- `GET /api/fundamentals/600000/ratings` 200

### 第二门：CORS 严格白名单

- 白名单源 `http://127.0.0.1:8000` GET 请求带 `Origin` 头 → 响应含 `Access-Control-Allow-Origin: http://127.0.0.1:8000`
- 非法源 `http://evil.example.com` GET 请求带 `Origin` 头 → 响应不含 `Access-Control-Allow-Origin`

### 第三门：HTML 静态结构 + 浏览器 UI 验证

- `GET /` 200，HTML 包含 7 关键元素：`sidebar` / `riskbar` / `id="t-dashboard"` / `id="btn-refresh"` / `app-search` 或 `t-search` / `footer`
- 使用 `browser-testing-with-devtools` Skill 或 `browser_use` subagent 打开 `http://127.0.0.1:8000/`
- 验证：
  - 仪表盘正常渲染（推荐卡片可见）
  - 时光盘视图可访问（无 JS 错误）
  - 浏览器控制台无应用代码 JS 错误（preload/theme 等 TRAE Electron 错误忽略）
- 重点验证：日期列归一化后，时光盘视图的日期显示与归一化前一致（ISO 字符串 YYYY-MM-DD），未出现 `1970-01-01` / `NaT` / 时区偏移等异常

## 红线（覆盖层 §5 + 本切片特化）

- 不改 `core` 层（数据/服务/API 层 OK）
- DB 写入走 Repository 公共方法
- 无 schema 变更（SCHEMA_VERSION=18 保持不变）
- 测试零真实外网请求（conftest 全局阻断 urllib/requests/akshare/tushare）
- HTTPException 脱敏不泄露 traceback/SQL/api_key
- CORS 严格白名单不变
- 前端零 `innerHTML` 拼接用户数据（本切片不涉及前端，默认满足）
- 不改 `Repository` 类签名（仅 5 方法内部追加工具函数调用）
- 不改 `data_date` 列（保持字符串契约）
- 不改返回 `dict`/`list[dict]` 的方法（避免 API 契约破坏）
- 不改 SQL 查询

## 退出门禁

- 全量测试 ≥1782 passed（≥+10 新测试，超过退出门禁 ≥1782）
- 0 failed / 0 error / 7 deselected 不变
- SCHEMA_VERSION=18 不变
- 真机三重门全 PASS（API 200 9 端点 / CORS / HTML 静态结构 7 元素）
- 浏览器 UI 验证 PASS（时光盘视图日期显示无异常）
- 文档同步：`.memory/memory.json` / `docs/08-开发进度.md` / `docs/PROJECT-AGENT-OVERLAY.md`
- commit message 中文，默认不 push

## 开始

声明 codex 主工作流 `refactor-simplify.md` → ① 清理工作区 → 确认切片 `V70-td18-date-normalization` → ② writing-plans。

---

## 实施反馈（V70 实际执行记录，2026-07-20）

V70 切片已于 2026-07-20 执行闭环，commit `b2db5a4`。以下是实际执行与原提示词的差异和决策项：

### 决策项 1：空 DataFrame 分支保持 object dtype（不采纳"可选优化"）

原提示词 §4 红线段建议「空 DataFrame 分支保持不变，但建议追加 `df["date"] = pd.Series(dtype="datetime64[ns]")` 与现有 `_empty_daily` 模式一致——**此为可选优化**」。

**实际决策**：不采纳可选优化。空 DataFrame 分支保持 `pd.DataFrame(columns=cols)` 不变，即 date 列保持 object dtype 作为已知差异。

**决策依据**：与 _empty_daily 模式不强行对齐避免范围扩散。新增 5 个空表测试显式锁定 `str(df[...].dtype) == "object"`，防止未来误改。待 TD-18b 切片统一处理空表 dtype 时再调整。

### 决策项 2：test_repository.py:1061 回归点同步修正（原提示词未提及）

**原提示词 §4 切片范围**仅说"5 处追加 _cols_to_datetime_ns"，未提及 `tests/unit/test_repository.py:1061` 现有测试需同步修正。

**实际执行**：V70 归一化后 `df.iloc[0]["date"]` 返回 `pd.Timestamp`，原 assertion `== "2023-01-02"` 失败。修正为 `== pd.Timestamp("2023-01-02")`。

**pandas 类型严格说明**（重要）：

- 单 `Timestamp` 与 `str` 比较返回 `False`（pandas 2.x 类型严格，Python 数据模型回退到 identity 比较）
- `datetime64[ns] Series` 与 `str` 比较返回 `True`（broadcast 自动转换）
- `Series.iloc[0]` 与 `str` 比较返回 `False`（与单 Timestamp 一致，正是回归点的核心陷阱）

新增 `test_repository_date_normalization.py:239-254` 的 str-vs-Timestamp 回归点门禁测试三层断言完整锁定此行为。

### 实际新增测试：13 个（超过原提示词预估的 10 个）

- 5 个 dtype=datetime64[ns] 断言（5 方法各 1 个）
- 5 个空表 dtype=object 锁定（5 方法各 1 个，防未来误改）
- 1 个 NaT 安全测试（`[None, pd.NaT, "2024-01-02"]` 输入）
- 1 个跨表一致性测试（6 个 DataFrame 日期列 dtype 与 `get_stock_daily` 一致）
- 1 个 str-vs-Timestamp 回归点门禁（三层断言）

### 双门禁实测结果

- 带 `--ignore`（5 个外部 Provider 测试文件）：1688 passed（1675+13）
- 全集（无 `--ignore`）：1785 passed（1772+13），7 deselected
- SCHEMA_VERSION=18 不变

### 3 路对抗审核结果

并行 3 路只读 Subagent 对抗审核全部 PASS，无 P0 阻塞：

- subagent A（代码+红线）：PASS，1 项 P2 文档描述建议性优化
- subagent B（测试+回归）：PASS，2 项 P1 建议性优化（NaT 端到端测试+空表 dtype 统一，留 TD-18b）
- subagent C（文档+契约）：PASS，2 项 P0 文档同步问题（08-开发进度.md 架构版本 V32→V33+TD-18 表格状态）+3 项 P1 建议性优化，已在外环审核中修复

### TD-18b 后续切片范围（已盘点）

V70 决策项明确留 TD-18b 后续切片，范围已盘点：

- 6 个其他 DataFrame 方法（含日期列）：`get_watchlist(added_at)` / `get_single_sim_orders(order_date)` / `get_single_sim_trades(fill_date)` / `list_sim_runs(created_at)` / `get_etf_info(list_date)` / `get_all_risk_flags(updated_at)`
- dict/list[dict] 方法（保持 ISO 字符串，需 API 契约测试）：`list_push_history(created_at)` / `get_replay_run(created_at/finished_at)` / `list_replay_runs(created_at/finished_at)` / `list_alert_history(triggered_at)` 等

---

## 备注

- 本切片为 V1.1 候选中的小型债务修复切片，工作量较小（5 处一行改动 + 测试），可在一次会话内完成
- 返回 dict/list[dict] 方法的日期归一化留待后续切片，因涉及 API JSON 响应契约变更需更全面的契约测试
- 后续 V71 候选：M8b 博主 ASR / dict 返回方法日期归一化 / V72 功能切片
- 本切片不涉及 schema 迁移、不涉及新功能、不涉及前端改动，是纯 Repository 内部行为统一
