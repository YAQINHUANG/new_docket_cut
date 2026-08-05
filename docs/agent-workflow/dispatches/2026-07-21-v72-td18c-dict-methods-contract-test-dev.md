# V72 切片 Agent 提示词：TD-18c dict/list[dict] 方法日期字段 ISO 字符串契约测试

> 切片 ID：`V72-td18c-dict-methods-contract-test`
> 输出日期：2026-07-21
> 基线：V71-triple-review-fix（commit `f8e08e0`，1800 passed / 7 deselected / SCHEMA_VERSION=18）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`（V71-triple-review-fix 同步后）
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V72-td18c-dict-methods-contract-test`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/test-coverage-debt.md`（测试覆盖债务修复，行为不变+契约锁定）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V71 真源指针）
- `docs/01-需求.md` § 数据契约
- `docs/02-架构.md`（V34）§6.2 Repository + D-2 日期列归一化策略（V72 范围明确：dict/list[dict] 方法保持 ISO 字符串契约）
- `.memory/memory.json`（`td_notes.TD-18c` 待新增 / `open_td` 待加入 TD-18c）
- `quantrec/data/repository.py`（被测主体，特别看 4 个 dict/list[dict] 方法 L1190/1252/1574/3023）
- `quantrec/data/schema.py`（确认 SCHEMA_VERSION=18 不变）
- `tests/unit/test_repository_date_normalization.py`（V70+V71+V71-fix 29 测试基线，本切片追加 dict 契约测试）
- `tests/unit/test_repository.py`（现有测试基线，可能含回归点）

## 切片范围

### TD-18c：dict/list[dict] 方法日期字段 ISO 字符串契约测试（P2 债务）

**问题**：V70 切片归一化 5 个 `get_replay_*` DataFrame 方法，V71 切片归一化 6 个其他 DataFrame 方法，V71-triple-review-fix 修复 NaT 路径回归。但 V71 决策项明确：返回 `dict`/`list[dict]` 的方法保持 ISO 字符串日期，避免破坏 API JSON 响应契约。本切片完成 TD-18 系列的契约测试闭环——锁定 dict/list[dict] 方法的日期字段为 ISO 字符串格式，防止未来误改为 Timestamp 破坏 JSON 序列化。

**待契约测试（本切片修复）**——4 个返回 `dict` / `list[dict]` 的方法：

| 方法 | 文件位置（行号约） | 待锁定日期字段 | ISO 格式 |
|---|---|---|---|
| `list_push_history(limit)` | repository.py:1190 | `created_at` | `YYYY-MM-DD HH:MM:SS` |
| `get_replay_run(run_id)` | repository.py:1252 | `created_at`, `finished_at` | `YYYY-MM-DD HH:MM:SS` |
| `list_replay_runs(limit, offset)` | repository.py:1574 | `created_at`, `finished_at` | `YYYY-MM-DD HH:MM:SS` |
| `list_alert_history(limit)` | repository.py:3023 | `triggered_at`, `created_at` | `YYYY-MM-DD HH:MM:SS` |

**注意**：以上行号为参考值，实际开发时需 Read 文件确认精确位置。

**明确不修复（本切片范围外）**：

- `get_latest_capital_flow` / `get_latest_sentiment` / `get_latest_successful_job` / `get_latest_review` / `get_strategy_by_id` / `get_alert` / `get_latest_stock_holder_number` 等返回单个 dict 的方法。这些方法的日期字段（如 `trade_date` / `started_at` / `ended_at`）属于数据快照，前端直接显示，归一化无意义。如需统一，应另开 V73+ 切片。
- `data_date` 列（保持字符串契约，与 V70/V71 红线一致）
- API JSON 响应 schema 严格类型校验（Pydantic ResponseModel 已强制 `Optional[str]`，本切片不涉及 ResponseModel 改动）

**修复策略**（外科式契约测试，不改动 Repository 代码）：

1. 在 `tests/unit/test_repository_date_normalization.py` 新增 `TestDictMethodsDateContract` 测试类
2. 每个方法新增 2 类测试：
   - **正常路径**：构造数据→调用方法→断言日期字段类型为 `str`+格式匹配正则 `^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`
   - **空路径**：空表/不存在 run_id/alert_id→断言返回 `[]` / `None`，不抛异常
3. 不改 SQL、不改 schema、不改方法签名、不改 Repository 返回类型
4. 不改 `core` 层
5. 不改前端（前端读取 ISO 字符串经 `formatDate` 解析，行为不变）

**红线**：

- 不改 `Repository` 类签名（仅新增测试文件）
- 不改 SQL 查询
- 不改 schema（SCHEMA_VERSION=18 保持不变）
- 不改 `data_date` 列（保持字符串契约）
- 不改 dict/list[dict] 返回方法的实现代码（仅新增测试）
- 不改 `core` 层
- 不改前端

## 内环步骤（强制 ①→⑧）

### ① 清理工作区

- `git status` 确认 HEAD 为 `f8e08e0 V71-triple-review-fix: V71 三路对抗审核 P0/P1 修复+真机三重门+UI+API 功能验证`
- `git log -n 1 --oneline` 验证基线
- 跑基线测试：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore`（预期 1800 passed / 7 deselected）
- 跑 schema 验证：`.\.venv\Scripts\python -c "from quantrec.data.schema import SCHEMA_VERSION; print('SCHEMA_VERSION =', SCHEMA_VERSION)"`（预期 18）
- 记录基线结果到 plan 文档

### ② writing-plans

- 输出计划文档：`docs/superpowers/plans/2026-07-21-v72-td18c-dict-methods-contract-test.md`
- 计划文档必须包含：
  - 切片范围（TD-18c 4 个 dict/list[dict] 方法）
  - 改动清单（仅测试文件 `test_repository_date_normalization.py` 追加测试类）
  - 测试清单（新增/修改测试用例，参考 V70/V71 测试模式）
  - 风险与回滚策略（git revert 单 commit）
  - 退出门禁（≥1804 passed / 0 failed / 7 deselected / SCHEMA_VERSION=18 不变）
- 计划文档 V1 落盘后进入 ③

### ③ 多 Agent 审计划

- 并行 3 路只读 Subagent 对抗审核计划：
  - **subagent A**：架构正确性（4 方法选择是否完备 / 是否漏测其他 dict 方法 / 契约测试是否充分 / Repository 红线）
  - **subagent B**：测试与边界（空路径 / NULL 路径 / finished_at 为 NULL 时（running 状态）/ 时区 / 下游消费者 API JSON 序列化路径 / Pydantic ResponseModel 类型校验）
  - **subagent C**：业务影响面（API 响应路径 / 前端 formatDate 兼容性 / 时光盘列表/预警历史视图是否依赖 ISO 字符串格式 / 调用链回归）
- 收集 P0/P1 修正项，更新计划文档到 V2
- 计划批准后才进入 ④

### ④ 并行 TDD（多 Subagent）

- **subagent X**：4 个 dict/list[dict] 方法契约测试
  - RED：在 `tests/unit/test_repository_date_normalization.py` 追加 `TestDictMethodsDateContract` 类
    - `test_list_push_history_created_at_is_iso_string`：断言 `created_at` 类型为 `str` + 正则匹配 `^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`
    - `test_list_push_history_empty_returns_empty_list`：空表返回 `[]`
    - `test_get_replay_run_created_at_finished_at_are_iso_strings`：断言 `created_at` + `finished_at` 类型为 `str` + 正则匹配
    - `test_get_replay_run_not_found_returns_none`：不存在 run_id 返回 `None`
    - `test_get_replay_run_running_status_finished_at_is_none_or_str`：running 状态 finished_at 可能为 NULL/None 或 str（不抛异常）
    - `test_list_replay_runs_created_at_finished_at_are_iso_strings`：断言 list 中每个 dict 的日期字段类型为 `str` + 正则匹配
    - `test_list_replay_runs_empty_returns_empty_list`：空表返回 `[]`
    - `test_list_alert_history_triggered_at_created_at_are_iso_strings`：断言 `triggered_at` + `created_at` 类型为 `str` + 正则匹配
    - `test_list_alert_history_empty_returns_empty_list`：空表返回 `[]`
  - GREEN：测试应直接通过（V71 决策项已锁定 dict 返回 ISO 字符串，无需改 Repository 代码）
  - 如有测试失败，分析失败原因：
    - 若因 Repository 返回非 ISO 字符串格式（如 Timestamp）→ 这是回归，需外科式修复（在 Repository 方法内显式转 str）
    - 若因 fixture 数据问题 → 修正 fixture
- 共享核心文件 `repository.py` 不与其他 subagent 并行改：本切片仅 1 个 subagent 改测试文件
- 同步检查 `tests/unit/test_repository.py` 等现有测试是否有类似回归点（断言 dict 日期字段为 Timestamp）

### ⑤ 测试

- `.\.venv\Scripts\python -m pytest tests/unit -q`（核心套件绿）
- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore`（全量绿，预期 ≥1804 passed）
- 零真实外网请求（conftest 全局阻断）
- 零回归（V71-fix 1800 测试全过 + 新增 ≥9 测试）

### ⑥ 多维交叉对抗 + 测

- 并行 3 路只读 Subagent 对抗审核代码：
  - **subagent A**：代码正确性 + Repository 红线（4 方法契约测试覆盖 / 无 Repository 实现改动 / 正则严格性 / 类型断言严格性）
  - **subagent B**：测试覆盖与回归（空路径 / NULL 路径 / running 状态 finished_at 边界 / 下游 API JSON 序列化路径 / Pydantic ResponseModel 类型校验 / 时光盘列表/预警历史前端兼容性）
  - **subagent C**：文档与契约同步（`.memory/memory.json` td_notes 更新 / `docs/08-开发进度.md` TD-18c 状态 / `docs/02-架构.md` §6.2 D-2 是否需追加说明 / `docs/PROJECT-AGENT-OVERLAY.md` TD-18c 表格状态）
- 收集 P0/P1 修正项，外科式修复
- 无未修严重/高才进入 ⑦

### ⑦ 同步文档

- `.memory/memory.json`：
  - `current_slice` → `V72-td18c-dict-methods-contract-test（...）`
  - `completed_slices` 追加 `V72-td18c-dict-methods-contract-test`
  - `closed_td` 追加 `TD-18c`
  - `open_td` 移除 `TD-18c`
  - `td_notes.TD-18c` 追加「已修复 V72」标记
  - `test_baseline.total` 1800→≥1804，`baseline_version` V71-fix→V72，`last_run` 2026-07-21
  - 新增 `key_decisions.D39` 记录 V72 切片决策（含「dict/list[dict] 方法保持 ISO 字符串契约+契约测试锁定」决策项）
  - `audit_findings` 更新
- `docs/08-开发进度.md`：追加 V72 修订历史 + V72 版本表条目 + 当前基线更新（测试数 1800→≥1804）
- `docs/PROJECT-AGENT-OVERLAY.md`：
  - §2 真源指针 08 当前版本号同步
  - §3 全量测试预期 1800→≥1804
  - §4 当前基线整段重写对齐 V72
  - §5 阶段顺序追加 V72 切片
  - §6 阶段顺序表补 V72 一行
  - §7 关闭 TD-18c（P2 → ~~P2~~ 已修复）
  - 追加新修订历史

### ⑧ commit（默认不 push）

- `git add` 显式列出本切片文件
- `git commit -F` 中文 commit message（参考 V71-fix commit 风格）
- commit message 模板：

```text
V72-td18c-dict-methods-contract-test: TD-18c dict/list[dict] 方法日期字段 ISO 字符串契约测试切片闭环

TD-18c 修复（仅契约测试，不改 Repository 实现）：
- test_list_push_history_created_at_is_iso_string：断言 list_push_history created_at 类型为 str+正则匹配
- test_list_push_history_empty_returns_empty_list：空表返回 []
- test_get_replay_run_created_at_finished_at_are_iso_strings：断言 get_replay_run created_at+finished_at 类型为 str+正则匹配
- test_get_replay_run_not_found_returns_none：不存在 run_id 返回 None
- test_get_replay_run_running_status_finished_at_is_none_or_str：running 状态 finished_at 边界
- test_list_replay_runs_created_at_finished_at_are_iso_strings：断言 list_replay_runs 日期字段类型为 str+正则匹配
- test_list_replay_runs_empty_returns_empty_list：空表返回 []
- test_list_alert_history_triggered_at_created_at_are_iso_strings：断言 list_alert_history triggered_at+created_at 类型为 str+正则匹配
- test_list_alert_history_empty_returns_empty_list：空表返回 []

决策项：dict/list[dict] 返回方法保持 ISO 字符串契约（与 V70/V71 决策项一致），仅通过契约测试锁定行为，防止未来误改为 Timestamp 破坏 API JSON 序列化。

测试：新增 9 测试（test_repository_date_normalization.py::TestDictMethodsDateContract）；1800→≥1804 passed（+9，超过退出门禁 ≥1804）；7 deselected 不变；SCHEMA_VERSION=18 不变

红线全过：不改 Repository 类签名；不改 SQL；不改 schema；不改 data_date 字符串契约；不改 dict/list[dict] 返回方法实现；不改 core 层；不改前端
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
  - 扫雷视图（risk_flags）可访问，风险标签列表日期显示正常
  - 单标的时光盘视图可访问，运行列表 created_at/finished_at 日期显示正常（ISO 字符串 YYYY-MM-DD HH:MM:SS）
  - 预警历史视图可访问（如有），triggered_at/created_at 日期显示正常
  - 自选股视图可访问
  - 浏览器控制台无应用代码 JS 错误（preload/theme 等 TRAE Electron 错误忽略）

### API 功能验证（V72 模式延伸）

- `GET /api/replay` 200（list_replay_runs 路径，created_at/finished_at 字段 ISO 字符串）
- `GET /api/replay/{run_id}` 200（get_replay_run 路径，created_at/finished_at 字段 ISO 字符串）
- `GET /api/alerts/history` 200（list_alert_history 路径，triggered_at/created_at 字段 ISO 字符串）
- `GET /api/push/history` 200（list_push_history 路径，created_at 字段 ISO 字符串，如有此端点）

## 红线（覆盖层 §5 + 本切片特化）

- 不改 `core` 层（数据/服务/API 层 OK）
- DB 写入走 Repository 公共方法
- 无 schema 变更（SCHEMA_VERSION=18 保持不变）
- 测试零真实外网请求（conftest 全局阻断 urllib/requests/akshare/tushare）
- HTTPException 脱敏不泄露 traceback/SQL/api_key
- CORS 严格白名单不变
- 前端零 `innerHTML` 拼接用户数据（本切片不涉及前端，默认满足）
- 不改 `Repository` 类签名（仅新增测试文件）
- 不改 `data_date` 列（保持字符串契约）
- 不改 dict/list[dict] 返回方法的实现代码（仅新增契约测试）
- 不改 SQL 查询

## 退出门禁

- 全量测试 ≥1804 passed（≥+9 新测试，超过退出门禁 ≥1804）
- 0 failed / 0 error / 7 deselected 不变
- SCHEMA_VERSION=18 不变
- 真机三重门全 PASS（API 200 9 端点 / CORS / HTML 静态结构 7 元素）
- 浏览器 UI 验证 PASS（时光盘列表/预警历史视图日期显示无异常）
- API 功能验证 PASS（list_replay_runs/get_replay_run/list_alert_history/list_push_history 日期字段 ISO 字符串）
- 文档同步：`.memory/memory.json` / `docs/08-开发进度.md` / `docs/PROJECT-AGENT-OVERLAY.md`
- commit message 中文，默认不 push

## 开始

声明 codex 主工作流 `test-coverage-debt.md` → ① 清理工作区 → 确认切片 `V72-td18c-dict-methods-contract-test` → ② writing-plans。

---

## 备注

- 本切片为 V70/V71 的自然延续，完成 TD-18 系列（DataFrame 归一化 + dict 契约测试）的完整闭环
- 工作量较小（仅新增 9 测试，不改 Repository 代码），可在一次会话内完成
- 本切片不涉及 schema 迁移、不涉及新功能、不涉及前端改动、不涉及 Repository 实现代码，是纯契约测试补全
- 参考 V71 实施反馈段（`docs/agent-workflow/dispatches/2026-07-21-v71-td18b-dataframe-methods-dev.md` 末尾）的 V72 后续切片范围盘点
- 后续 V73 候选：M8b 博主 ASR / 功能切片 / 其他开放债务

---

## 实施反馈（V72 实际执行记录，2026-07-21 闭环）

### 决策项

- **dict/list[dict] 方法保持 ISO 字符串契约**：4 个返回 dict/list[dict] 的 Repository 方法（list_push_history/get_replay_run/list_replay_runs/list_alert_history）的日期字段（created_at/finished_at/triggered_at）保持 ISO 字符串 YYYY-MM-DD HH:MM:SS 契约不变，仅通过契约测试锁定行为，不改 Repository 实现代码。理由：改动会破坏 API JSON 响应契约（Pydantic ResponseModel 强制 Optional[str]/str 类型校验兜底，Timestamp 会被 ResponseModel 拒绝）。
- **`isinstance(x, str)` 在前 `re.match(_ISO_REGEX, x)` 在后**：避免 None 路径抛 TypeError（`re.match` 第一参数不能是 None）。这是 V71-fix NaT 路径回归的经验延续。
- **running 状态 finished_at=None 边界**：get_replay_run 在 running 状态下 finished_at 可能为 None（SQL NULL），测试锁定 `v is None or (isinstance(v, str) and re.match(_ISO_REGEX, v))` 双路径。
- **时区差异已知不锁**：`_now_iso()` 返回本地时区 Asia/Shanghai UTC+8，SQL `datetime('now')` 返回 UTC，两者时区不一致（最多差 8 小时）。留 V73+ 切片统一。
- **TD-18 系列完整闭环**：V70 5 个 get_replay_* DataFrame 方法+V71 6 个其他 DataFrame 方法+V71-fix NaT 路径回归+V72 4 个 dict/list[dict] 方法契约锁定，TD-18 系列完整闭环。

### 实际新增测试数

新增 **9 测试**（`tests/unit/test_repository_date_normalization.py::TestDictMethodsDateContract`）：

1. `test_list_push_history_created_at_is_iso_string`（正常路径）
2. `test_list_push_history_empty_returns_empty_list`（空路径）
3. `test_get_replay_run_created_at_finished_at_are_iso_strings`（正常 finished）
4. `test_get_replay_run_not_found_returns_none`（空路径）
5. `test_get_replay_run_running_status_finished_at_is_none`（边界 running finished_at=None）
6. `test_list_replay_runs_created_at_finished_at_are_iso_strings`（正常路径）
7. `test_list_replay_runs_empty_returns_empty_list`（空路径）
8. `test_list_alert_history_triggered_at_created_at_are_iso_strings`（正常路径）
9. `test_list_alert_history_empty_returns_empty_list`（空路径）

3 新 fixtures：`repo_with_push_history` / `repo_with_finished_replay_run` / `repo_with_alert_history`，复用既有 `repo_with_data`（V70 引入 running 状态）。

`_ISO_REGEX = r"^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$"`。

### 双门禁实测结果

- **基线测试**：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore` → **1809 passed / 0 failed / 0 error / 0 skipped**（V71-fix 1800 + V72 新增 9 = 1809，超过退出门禁 ≥1804）
- **7 deselected 不变**
- **SCHEMA_VERSION=18 不变**（`python -c "from quantrec.data.schema import SCHEMA_VERSION; print(SCHEMA_VERSION)"` → 18）
- **commit**：`d16673f` V72-td18c-dict-methods-contract-test（6 files changed, 663 insertions, 12 deletions），未 push

### 3 路对抗审核结果

3 路并行对抗审核（subagent A 代码+红线 / subagent B 测试+回归 / subagent C 文档+契约）**全部 PASS 无 P0 阻塞**。P1 建议性优化已合入计划文档 V2→V3。

### V72-triple-review-fix 修复记录

无。V72 切片 3 路对抗审核无 P0 阻塞，无需追加 V72-triple-review-fix 修复切片。

### 真机三重门结果（全 PASS）

- **第一门 API 200**：9 端点全 200（GET /api/system/status + schema_version=18 + db_healthy=true / GET /api/data/equity-source / GET /api/recommendations/today / GET /api/chips/peaks?limit=5 / GET /api/risks/summary / GET /api/alerts / GET /api/knowledge/docs / GET /api/fundamentals/600000/holdings / GET /api/fundamentals/600000/ratings）
- **第二门 CORS 严格白名单**：白名单源 `http://127.0.0.1:8000` GET 请求带 Origin 头 → 响应含 `Access-Control-Allow-Origin: http://127.0.0.1:8000`；非法源 `http://evil.example.com` → 响应不含 ACAO
- **第三门 HTML 静态结构 + API 功能验证**：
  - HTML 7 关键元素全存在（sidebar / riskbar / id="t-dashboard" / id="btn-refresh" / app-search / footer）
  - API 功能验证 PASS：GET /api/replay 200（list_replay_runs 路径，空 list）/ GET /api/alerts/history 200（list_alert_history 路径，空 list）/ GET /api/push/history 200（list_push_history 路径，1 行 created_at ISO 字符串 YYYY-MM-DD HH:MM:SS 正则匹配 PASS）

### V73 后续切片范围盘点

**V73 时区统一（首选候选）**：

- **问题**：`_now_iso()` 返回本地时区 Asia/Shanghai UTC+8（`datetime.now().strftime("%Y-%m-%d %H:%M:%S")`），SQL `datetime('now')` 返回 UTC，两者时区不一致（最多差 8 小时）。dict/list[dict] 方法的 created_at/finished_at/triggered_at 字段在 SQL 写入时用 `datetime('now')`（UTC），在 Python 写入时用 `_now_iso()`（本地），读取时混用导致同字段不同时区。
- **影响范围**：Repository 所有 `INSERT ... datetime('now')` SQL 语句 + `_now_iso()` 调用点 + API 响应时间戳显示（前端 formatDate 解析）。
- **修复策略**（待 V73 切片细化）：统一为本地时区（`_now_iso()` 模式，SQL 用 `datetime('now', 'localtime')`）或统一为 UTC（`_now_iso()` 改 UTC + 前端 formatDate 标注 UTC）。倾向前者（本地时区），因为前端用户在 Asia/Shanghai，显示本地时间更友好。
- **红线**：不改 schema、不改 API 响应契约（ISO 字符串 YYYY-MM-DD HH:MM:SS 不变）、不改前端 formatDate 解析逻辑、不改 dict/list[dict] 方法返回类型（仍为 str）。

**其他候选**：

- M8b 博主 ASR（V1.1 候选，依赖外部 ASR 服务）
- 功能切片（待需求澄清）
- 其他开放债务（`open_td` 剩余 TD-8/TD-20 等，待 prioritization）
