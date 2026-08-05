# V71 切片 Agent 提示词：TD-18b Repository 6 个 DataFrame 方法日期列归一化

> 切片 ID：`V71-td18b-dataframe-methods`
> 输出日期：2026-07-21
> 基线：V70-triple-review-fix（commit `11853da`，1785 passed / 7 deselected / SCHEMA_VERSION=18）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`（V70-triple-review-fix 同步后）
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V71-td18b-dataframe-methods`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/refactor-simplify.md`（行为不变的精简/去重 + 架构债务修复）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V70 真源指针）
- `docs/01-需求.md` § 数据契约
- `docs/02-架构.md`（V33）§6.2 Repository + D-2 日期列归一化策略
- `.memory/memory.json`（`td_notes.TD-18b` / `open_td` 含 TD-18b）
- `quantrec/data/repository.py`（被改主体，特别看 V70 已归一化的 5 处 `get_replay_*` 方法模式 L1288-1472）
- `quantrec/data/schema.py`（确认 SCHEMA_VERSION=18 不变）
- `tests/unit/test_repository_date_normalization.py`（V70 13 测试基线，本切片追加 6 方法测试）
- `tests/unit/test_repository.py`（现有测试基线，可能含回归点）

## 切片范围

### TD-18b：Repository 6 个其他 DataFrame 方法日期列归一化（P2 债务）

**问题**：V70 切片已归一化 5 个 `get_replay_*` 方法（daily_state/orders/trades/positions/events），但 V70 实施反馈段已盘点另外 6 个返回 DataFrame 的方法仍返回 SQLite 字符串日期列。本切片完成 DataFrame 方法的日期归一化闭环。

**待归一化（本切片修复）**——6 个返回 `pd.DataFrame` 的方法，追加 `_cols_to_datetime_ns` 调用（与 V70 5 方法同模式）：

| 方法 | 文件位置（行号约） | 待归一化列 |
|---|---|---|
| `get_watchlist(kind)` | repository.py:390 | `["added_at"]` |
| `get_single_sim_orders(run_id)` | repository.py:883 | `["order_date"]` |
| `get_single_sim_trades(run_id)` | repository.py:923 | `["fill_date"]` |
| `list_sim_runs(...)` | repository.py:962 | `["created_at"]` |
| `get_etf_info(...)` | repository.py:1065 | `["list_date"]` |
| `get_all_risk_flags(...)` | repository.py:3078 | `["updated_at"]` |

**注意**：以上行号为参考值，实际开发时需 Read 文件确认精确位置。

**明确不修复（本切片范围外）**：

- 返回 `dict` / `list[dict]` 的方法：`list_push_history` / `get_replay_run` / `list_replay_runs` / `list_alert_history` / `get_replay_run` 等。这些方法的日期字段（如 `created_at/finished_at/triggered_at`）保持字符串（ISO 格式），改动会破坏现有 API JSON 响应契约。如需统一，应另开 V72 切片+API 契约测试。

**修复策略**（外科式，与 V70 5 方法同模式）：

1. 在上述 6 个方法的 `return pd.DataFrame(rows, columns=cols)` 前插入：

   ```python
   df = pd.DataFrame(rows, columns=cols)
   _cols_to_datetime_ns(df, ["added_at"])  # 或其他列名
   return df
   ```

2. 空 DataFrame 分支（`if not rows: return pd.DataFrame(columns=cols)`）保持不变，即 date 列保持 object dtype 作为已知差异（与 V70 决策项 1 一致）。
3. 不改 SQL、不改 schema、不改方法签名、不改其他方法的日期返回类型。

**红线**：

- 不改 `Repository` 类签名（仅 6 个方法内部追加工具函数调用）
- 不改 SQL 查询
- 不改 schema（SCHEMA_VERSION=18 保持不变）
- 不改 `data_date` 列（保持字符串契约）
- 不改返回 `dict`/`list[dict]` 的方法（避免 API 契约破坏，留 V72 切片）
- 不改 `core` 层
- 不改前端（前端读取 DataFrame 经 API JSON 序列化后是 ISO 字符串，行为不变）

## 内环步骤（强制 ①→⑧）

### ① 清理工作区

- `git status` 确认 HEAD 为 `11853da V70-triple-review-fix: V70 三路对抗审核 P0/P1 修复+真机三重门+API 功能验证`
- `git log -n 1 --oneline` 验证基线
- 跑基线测试：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore`（预期 1785 passed / 7 deselected）
- 跑 schema 验证：`.\.venv\Scripts\python -c "from quantrec.data.schema import SCHEMA_VERSION; print('SCHEMA_VERSION =', SCHEMA_VERSION)"`（预期 18）
- 记录基线结果到 plan 文档

### ② writing-plans

- 输出计划文档：`docs/superpowers/plans/2026-07-21-v71-td18b-dataframe-methods.md`
- 计划文档必须包含：
  - 切片范围（TD-18b 6 个 DataFrame 方法）
  - 改动清单（repository.py 6 处 + 测试文件）
  - 测试清单（新增/修改测试用例，参考 V70 `test_repository_date_normalization.py` 模式）
  - 风险与回滚策略（git revert 单 commit）
  - 退出门禁（≥1795 passed / 0 failed / 7 deselected / SCHEMA_VERSION=18 不变）
- 计划文档 V1 落盘后进入 ③

### ③ 多 Agent 审计划

- 并行 3 路只读 Subagent 对抗审核计划：
  - **subagent A**：架构正确性（6 方法选择是否完备 / 是否漏修其他 DataFrame 方法 / `_cols_to_datetime_ns` 用法 / Repository 红线）
  - **subagent B**：测试与边界（空 DataFrame 分支 / NaT 处理 / 时区 / 与 `data_date` 字符串契约不冲突 / 下游消费者 watchlist/single_sim/risk_flags 是否依赖字符串日期）
  - **subagent C**：业务影响面（API JSON 序列化路径 / 前端是否依赖字符串日期 / 扫雷视图/单标的时光盘视图是否受影响 / 调用链回归）
- 收集 P0/P1 修正项，更新计划文档到 V2
- 计划批准后才进入 ④

### ④ 并行 TDD（多 Subagent）

- **subagent X**：6 个 DataFrame 方法日期归一化
  - RED：在 `tests/unit/test_repository_date_normalization.py` 追加测试（断言 6 方法返回 DataFrame 的 added_at/order_date/fill_date/created_at/list_date/updated_at 列 dtype 为 `datetime64[ns]`，含空 DataFrame 分支 object dtype 锁定）
  - GREEN：6 处追加 `_cols_to_datetime_ns(df, [...])` 调用
- 共享核心文件 `repository.py` 不与其他 subagent 并行改：本切片仅 1 个 subagent 改 repository.py
- 如发现下游消费者因 dtype 改变导致测试失败，**外科式修复**（如 `.astype(str)` 在调用边界），不扩大范围
- 同步检查 `tests/unit/test_repository.py` 等现有测试是否有类似 V70 `test_repository.py:1061` 的回归点（`== "YYYY-MM-DD"` 字符串断言），如有需同步修正为 `pd.Timestamp("YYYY-MM-DD")`

### ⑤ 测试

- `.\.venv\Scripts\python -m pytest tests/unit -q`（核心套件绿）
- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore`（全量绿，预期 ≥1795 passed）
- 零真实外网请求（conftest 全局阻断）
- 零回归（V70 1785 测试全过 + 新增 ≥10 测试）

### ⑥ 多维交叉对抗 + 测

- 并行 3 路只读 Subagent 对抗审核代码：
  - **subagent A**：代码正确性 + Repository 红线（6 方法 dtype 一致性 / 空 DataFrame 分支 / `_cols_to_datetime_ns` 调用位置 / 无其他方法受影响）
  - **subagent B**：测试覆盖与回归（6 方法 dtype 断言 / 空 DataFrame 分支 / 下游 watchlist/single_sim/risk_flags 调用链 / API JSON 序列化路径 / 扫雷前端/单标的时光盘前端）
  - **subagent C**：文档与契约同步（`.memory/memory.json` td_notes 更新 / `docs/08-开发进度.md` TD-18b 状态 / `docs/02-架构.md` §6.2 D-2 是否需追加说明 / `docs/PROJECT-AGENT-OVERLAY.md` TD-18b 表格状态）
- 收集 P0/P1 修正项，外科式修复
- 无未修严重/高才进入 ⑦

### ⑦ 同步文档

- `.memory/memory.json`：
  - `current_slice` → `V71-td18b-dataframe-methods（...）`
  - `completed_slices` 追加 `V71-td18b-dataframe-methods`
  - `closed_td` 追加 `TD-18b`
  - `open_td` 移除 `TD-18b`
  - `td_notes.TD-18b` 追加「已修复 V71」标记
  - `test_baseline.total` 1785→≥1795，`baseline_version` V70→V71，`last_run` 2026-07-21
  - 新增 `key_decisions.D38` 记录 V71 切片决策（含「返回 dict/list[dict] 方法留 V72 切片」决策项）
  - `audit_findings` 更新
- `docs/08-开发进度.md`：追加 V71 修订历史 + V71 版本表条目 + 当前基线更新（测试数 1785→≥1795）
- `docs/PROJECT-AGENT-OVERLAY.md`：
  - §2 真源指针 08 当前版本号同步
  - §3 全量测试预期 1785→≥1795
  - §4 当前基线整段重写对齐 V71
  - §5 阶段顺序追加 V71 切片
  - §6 阶段顺序表补 V71 一行
  - §7 关闭 TD-18b（P2 → ~~P2~~ 已修复，留 V72 dict/list[dict] 方法）
  - 追加新修订历史

### ⑧ commit（默认不 push）

- `git add` 显式列出本切片文件
- `git commit -F` 中文 commit message（参考 V70 commit 风格）
- commit message 模板：

```text
V71-td18b-dataframe-methods: TD-18b Repository 6 个 DataFrame 方法日期列归一化切片闭环

TD-18b 修复：
- get_watchlist 追加 _cols_to_datetime_ns(df, ["added_at"])
- get_single_sim_orders 追加 _cols_to_datetime_ns(df, ["order_date"])
- get_single_sim_trades 追加 _cols_to_datetime_ns(df, ["fill_date"])
- list_sim_runs 追加 _cols_to_datetime_ns(df, ["created_at"])
- get_etf_info 追加 _cols_to_datetime_ns(df, ["list_date"])
- get_all_risk_flags 追加 _cols_to_datetime_ns(df, ["updated_at"])

决策项：返回 dict/list[dict] 的方法（list_push_history/get_replay_run/list_replay_runs/list_alert_history 等）保持 ISO 字符串日期，避免破坏 API JSON 响应契约，留 V72 切片。

测试：新增 N 测试（test_repository_date_normalization.py 追加 6 方法 dtype 断言+6 空表 object 锁定）；1785→≥1795 passed（+N，超过退出门禁 ≥1795）；7 deselected 不变；SCHEMA_VERSION=18 不变

红线全过：不改 Repository 类签名；不改 SQL；不改 schema；不改 data_date 字符串契约；不改 dict/list[dict] 返回方法；不改 core 层；不改前端
```

## 真机三重门（开发完成后强制执行）

### 第一门：API 200 验证

启动服务：`.\.venv\Scripts\python -m quantrec start --no-browser --port 8000`

使用 `scripts/device_qa_check.py` 验证 9 端点全 200：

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

### 第三门：HTML 静态结构 + 浏览器 UI 验证 + API 功能验证

- `GET /` 200，HTML 包含 7 关键元素：`sidebar` / `riskbar` / `id="t-dashboard"` / `id="btn-refresh"` / `app-search` 或 `t-search` / `footer`
- 使用 `browser-testing-with-devtools` Skill 或 `browser_use` subagent 打开 `http://127.0.0.1:8000/`
- 验证：
  - 仪表盘正常渲染（推荐卡片可见）
  - 扫雷视图（risk_flags）可访问，风险标签列表日期显示正常（updated_at 字段 ISO 字符串 YYYY-MM-DD）
  - 单标的时光盘视图可访问，orders/trades 日期显示正常（order_date/fill_date 字段 ISO 字符串）
  - 自选股视图可访问，watchlist 日期显示正常（added_at 字段 ISO 字符串）
  - 浏览器控制台无应用代码 JS 错误（preload/theme 等 TRAE Electron 错误忽略）
- 重点验证：日期列归一化后，各视图的日期显示与归一化前一致（ISO 字符串 YYYY-MM-DD），未出现 `1970-01-01` / `NaT` / 时区偏移等异常

### API 功能验证（V70 模式延伸）

- `POST /api/replay/run` 200（创建单标的时光盘 run_id）
- `GET /api/replay/{run_id}/daily` 200（date 字段 ISO 字符串）
- `GET /api/replay/{run_id}/trades` 200（trade_date 字段 ISO 字符串）
- `GET /api/risks/flags/{code}` 200（updated_at 字段 ISO 字符串，如有）
- `GET /api/watchlist` 200（added_at 字段 ISO 字符串，如有）

## 红线（覆盖层 §5 + 本切片特化）

- 不改 `core` 层（数据/服务/API 层 OK）
- DB 写入走 Repository 公共方法
- 无 schema 变更（SCHEMA_VERSION=18 保持不变）
- 测试零真实外网请求（conftest 全局阻断 urllib/requests/akshare/tushare）
- HTTPException 脱敏不泄露 traceback/SQL/api_key
- CORS 严格白名单不变
- 前端零 `innerHTML` 拼接用户数据（本切片不涉及前端，默认满足）
- 不改 `Repository` 类签名（仅 6 方法内部追加工具函数调用）
- 不改 `data_date` 列（保持字符串契约）
- 不改返回 `dict`/`list[dict]` 的方法（避免 API 契约破坏，留 V72 切片）
- 不改 SQL 查询

## 退出门禁

- 全量测试 ≥1795 passed（≥+10 新测试，超过退出门禁 ≥1795）
- 0 failed / 0 error / 7 deselected 不变
- SCHEMA_VERSION=18 不变
- 真机三重门全 PASS（API 200 9 端点 / CORS / HTML 静态结构 7 元素）
- 浏览器 UI 验证 PASS（扫雷/单标的时光盘/自选股视图日期显示无异常）
- API 功能验证 PASS（replay daily/trades + risks/flags + watchlist 日期字段 ISO 字符串）
- 文档同步：`.memory/memory.json` / `docs/08-开发进度.md` / `docs/PROJECT-AGENT-OVERLAY.md`
- commit message 中文，默认不 push

## 开始

声明 codex 主工作流 `refactor-simplify.md` → ① 清理工作区 → 确认切片 `V71-td18b-dataframe-methods` → ② writing-plans。

---

## 备注

- 本切片为 V70 的自然延续，完成 DataFrame 方法日期归一化闭环
- 工作量较小（6 处一行改动 + 测试），可在一次会话内完成
- 返回 dict/list[dict] 方法的日期归一化留待 V72 切片，因涉及 API JSON 响应契约变更需更全面的契约测试
- 后续 V72 候选：dict/list[dict] 方法日期归一化 / M8b 博主 ASR / V73 功能切片
- 本切片不涉及 schema 迁移、不涉及新功能、不涉及前端改动，是纯 Repository 内部行为统一
- 参考 V70 实施反馈段（`docs/agent-workflow/dispatches/2026-07-20-v70-td18-date-normalization-dev.md` 末尾）的决策项与回归点处理模式

---

## 实施反馈（V71 实际执行记录，2026-07-21）

V71 切片已于 2026-07-21 执行闭环，commit `8bff294`。以下是实际执行与原提示词的差异和决策项：

### 决策项 1：risk_service.py:258 外科式适配（原提示词未提及）

**原提示词**未提及 risk_service.py 需要适配。

**实际执行**：`get_all_risk_flags` 归一化后，`risk_service.py:258` `df["updated_at"].max()` 返回 `pd.Timestamp`，需显式 `.strftime("%Y-%m-%d %H:%M:%S")` 转 str 保持 `RiskSummaryResponse.last_updated: Optional[str]` API 契约不变。

**安全性**：`risk_service.py:240-250` 已先判断 `if df.empty: return {... "last_updated": None ...}`，L258 执行时 `df` 必非空；`upsert_risk_flags`/`batch_upsert_risk_flags` 强制写入 `_now_iso()` 到 `updated_at`，生产路径下不会为 NULL/NaT。

### 决策项 2：source_fetch_service._convert_value 误报（A 路 P1-1）

**原提示词**未提及 source_fetch_service 需要适配。

**实际执行**：A 路对抗审核标记 P1-1 误报——`_convert_value` L93-94 已有 `isinstance(v, pd.Timestamp): return v.strftime("%Y-%m-%d")` 适配，V71 归一化后 list_date 从 str 路径切换到 Timestamp 路径，输出 "2005-02-23"（更规范），无异常风险。

### 决策项 3：5 个新 fixtures 直接构造不依赖 ReplayService

**原提示词**未指定 fixtures 构造方式。

**实际执行**：`repo_with_single_sim` 直接用 `Repository.create_single_sim_run + insert_single_sim_orders/trades` 构造，避免 ReplayService 复杂依赖。`repo_with_etf_info` 含 159919 NaT（`list_date=None`）+ 510050 Timestamp（`list_date="20050223"`）双路径，覆盖 NaT 边界。

### 实际新增测试：14 个（超过原提示词预估的 12 个）

- 6 个 dtype=datetime64[ns] 断言（6 方法各 1 个）
- 6 个空表 dtype=object 锁定（6 方法各 1 个，防未来误改）
- 1 个 risk_summary last_updated is_str 契约回归点（含正则 `^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`）
- 1 个 _lookup_info list_date 行为变化锁定（tuple 解构断言 `list_date == "2005-02-23"`，因_lookup_info 返回 tuple 而非 dict）

### 双门禁实测结果

- 全集：1799 passed（1785+14），7 deselected
- SCHEMA_VERSION=18 不变

### 3 路对抗审核结果

并行 3 路只读 Subagent 对抗审核全部 PASS，无 P0 阻塞：

- subagent A（代码+红线）：PASS，无 P0/P1
- subagent B（测试+回归）：PASS，2 项 P1 建议性优化（NaT 端到端测试+空表 dtype 统一）
- subagent C（文档+契约）：PASS，3 项 P0 文档同步问题+2 项 P1 建议性优化

### V71-triple-review-fix 外环审核修复（2026-07-21）

V71 commit 后外环 3 路对抗审核发现 P0×3 + P1×3，已修复：

- **P1-1 NaT 路径回归修复**（subagent B 发现）：V71 归一化后 list_date 为 NULL 时变为 `pd.NaT`（NaTType），`_lookup_info` L184 原守卫 `isinstance(val, float) and pd.isna(val)` 对 NaT 返回 False（因 `isinstance(pd.NaT, float)` == False），导致进入 else 分支返回 "NaT" 字符串。修复：增加 `pd.isna(val)` 守卫使 NaT 路径返回 None。同源问题 `_convert_value`（source_fetch_service.py）也增加 `pd.isna(v)` 守卫。补充 `test_lookup_info_etf_list_date_nat_returns_none` 测试验证。
- **P0-1 08-开发进度.md:48 架构版本号 V33→V34**（subagent C 发现）
- **P0-2 OVERLAY §2 真源指针 02-架构.md V33→V34**（subagent C 发现）
- **P0-3 08-开发进度.md TD 表格追加 TD-18b 独立行**（subagent C 发现）
- **P1-1 V71 agent 提示词追加实施反馈段**（本段，subagent C 建议）
- **P1-2 V71 agent 提示词必读段 02-架构.md 版本号同步说明**：V71 切片完成后 02-架构.md 升至 V34，§6.2 D-2 段重写为 11 方法+留 V72 切片

### V72 后续切片范围（已盘点）

V71 决策项明确留 V72 切片，范围已盘点：

- dict/list[dict] 方法（保持 ISO 字符串，需 API 契约测试）：`list_push_history(created_at)` / `get_replay_run(created_at/finished_at)` / `list_replay_runs(created_at/finished_at)` / `list_alert_history(triggered_at)` 等
- 涉及 API JSON 响应契约变更，需更全面的契约测试（Pydantic schema 严格类型校验+前端 formatDate 兼容性验证）
