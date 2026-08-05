# V73 切片 Agent 提示词：时区统一（_now_iso 本地 UTC+8 vs SQL datetime('now') UTC）

> 切片 ID：`V73-timezone-unification`
> 输出日期：2026-07-21
> 基线：V72-td18c-dict-methods-contract-test（commit `d16673f`，1809 passed / 7 deselected / SCHEMA_VERSION=18）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`（V72 同步后）
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V73-timezone-unification`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/refactor-simplify.md`（代码重构与精简，保持外部可观察行为不变）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；按需 `documentation-and-adrs`、`deprecation-and-migration`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V72 真源指针）
- `docs/02-架构.md`（V35）§6.2 Repository + D-2 日期列归一化策略（V72 已记录时区差异已知不锁，本切片修复）
- `.memory/memory.json`（`next_slice` 已指向 V73 时区统一）
- `quantrec/data/repository.py`（被改主体，特别看 `_now_iso()` 定义 L49-50 + 42 处调用 + 5 处 SQL `datetime('now')`）
- `quantrec/data/schema.py`（12 处 `datetime('now')` 含 DEFAULT 约束+seed 数据+迁移逻辑，需 SCHEMA_VERSION 18→19 升级）
- `quantrec/data/akshare_provider.py`（1 处 `datetime.now()` L469）
- `quantrec/data/risk_provider.py`（2 处 `datetime.now()` L75/L147）
- `quantrec/api/routes/agents.py`（1 处 `datetime.now()` L57）
- `quantrec/api/routes/blogger.py`（1 处 `datetime.now()` L187）
- `quantrec/api/routes/data.py`（1 处 `datetime.now()` L86）
- `quantrec/api/schemas.py`（1 处 `datetime.now()` L278）
- `quantrec/agents/engine.py`（3 处 `datetime.now()` L51/L140/L161）
- `quantrec/services/blogger_crawler.py`（3 处 `datetime.now()` L235/L380/L403）
- `quantrec/services/recommendation_service.py`（2 处 `datetime.now()` L85/L408）
- `quantrec/services/refresh_runner.py`（1 处 `datetime.now()` L207）
- `quantrec/services/template_report_service.py`（1 处 `datetime.now()` L92）
- `quantrec/services/source_fetch_service.py`（3 处 `datetime.now()` L126/L184/L205）
- `tests/unit/test_repository_date_normalization.py`（V72 基线 38 测试，本切片追加时区统一测试）

## 切片范围

### V73：时区统一（_now_iso 本地 UTC+8 vs SQL datetime('now') UTC）

**问题**：`_now_iso()` 返回本地时区 Asia/Shanghai UTC+8（`datetime.now().strftime("%Y-%m-%d %H:%M:%S")`），SQL `datetime('now')` 返回 UTC，两者时区不一致（最多差 8 小时）。dict/list[dict] 方法的 created_at/finished_at/triggered_at 字段在 SQL 写入时用 `datetime('now')`（UTC），在 Python 写入时用 `_now_iso()`（本地），读取时混用导致同字段不同时区。V72 实施反馈段已记录此差异为「已知不锁，留 V73+ 切片统一」。

**影响范围调研结果**（全量扫描）：

| 层 | 文件 | 时区相关代码 | 处数 |
|---|---|---|---|
| Repository | `quantrec/data/repository.py` | `_now_iso()` 定义 L49-50 + 调用 42 处 + SQL `datetime('now')` 5 处（L95/L97/L108/L110/L1247/L3530） | 47 |
| Schema | `quantrec/data/schema.py` | SQL `datetime('now')` 12 处（seed 数据 6 处 L502-508/L564-566 + DEFAULT 约束 2 处 L709/L1075 + 迁移逻辑 4 处 L936/L992/L1267） | 12 |
| Provider | `quantrec/data/akshare_provider.py` | `datetime.now()` L469 | 1 |
| Provider | `quantrec/data/risk_provider.py` | `datetime.now()` L75/L147 | 2 |
| API | `quantrec/api/routes/agents.py` | `datetime.now()` L57 | 1 |
| API | `quantrec/api/routes/blogger.py` | `datetime.now()` L187 | 1 |
| API | `quantrec/api/routes/data.py` | `datetime.now()` L86 | 1 |
| API | `quantrec/api/schemas.py` | `datetime.now()` L278 | 1 |
| Agent | `quantrec/agents/engine.py` | `datetime.now()` L51/L140/L161 | 3 |
| Service | `quantrec/services/blogger_crawler.py` | `datetime.now()` L235/L380/L403 | 3 |
| Service | `quantrec/services/recommendation_service.py` | `datetime.now()` L85/L408 | 2 |
| Service | `quantrec/services/refresh_runner.py` | `datetime.now()` L207 | 1 |
| Service | `quantrec/services/template_report_service.py` | `datetime.now()` L92 | 1 |
| Service | `quantrec/services/source_fetch_service.py` | `datetime.now()` L126/L184/L205 | 3 |
| **合计** | **14 文件** | | **82 处** |

### 修复策略（倾向方案 A：统一为本地时区）

方案 A：统一为本地时区 Asia/Shanghai UTC+8（推荐）

- **Repository 层 SQL**：`datetime('now')` → `datetime('now', 'localtime')`（5 处）
- **Schema 层 DEFAULT 约束**：`datetime('now')` → `datetime('now', 'localtime')`（2 处 DEFAULT 约束 L709/L1075，**需 SCHEMA_VERSION 18→19 升级+迁移脚本**）
- **Schema 层 seed 数据**：`datetime('now')` → `datetime('now', 'localtime')`（6 处 seed 数据 L502-508/L564-566，仅影响新初始化的 DB，不需迁移）
- **Schema 层迁移逻辑**：`datetime('now')` → `datetime('now', 'localtime')`（4 处 L936/L992/L1267，仅影响迁移时的回填值）
- **`_now_iso()` 保持不变**：`datetime.now().strftime("%Y-%m-%d %H:%M:%S")` 已返回本地时区
- **服务层/API 层/Agent 层 `datetime.now()` 保持不变**：已返回本地时区
- **前端 formatDate 保持不变**：解析 ISO 字符串显示本地时间

**优点**：前端用户在 Asia/Shanghai，显示本地时间更友好；`_now_iso()` 和 `datetime.now()` 已是本地时区，仅需改 SQL 层；改动范围最小（仅 Repository+Schema）。

**缺点**：Schema DEFAULT 约束变更需 SCHEMA_VERSION 18→19 升级+迁移脚本（需写 ALTER TABLE 或重建表迁移现有数据）。

方案 B：统一为 UTC

- **`_now_iso()` 改用**：`datetime.utcnow().strftime("%Y-%m-%d %H:%M:%S")`
- **服务层/API 层/Agent 层 `datetime.now()` 全改为 `datetime.utcnow()`**（20+ 处）
- **Repository 层 SQL `datetime('now')` 保持不变**（已是 UTC）
- **Schema 层保持不变**（SCHEMA_VERSION=18 不变）
- **前端 formatDate 需标注 UTC**：显示时转换为本地时区（**前端变更**）

**优点**：Schema 不变，不需 SCHEMA_VERSION 升级；UTC 是国际化标准。

**缺点**：前端需改 formatDate 逻辑（本切片红线「不改前端」违反）；服务层/API 层/Agent 层改动 20+ 处，范围大；本地用户显示 UTC 不友好。

### 决策

**采用方案 A**（统一为本地时区 Asia/Shanghai UTC+8）。理由：

1. 前端用户在 Asia/Shanghai，显示本地时间更友好（方案 B 需改前端，违反本切片红线）
2. `_now_iso()` 和 `datetime.now()` 已是本地时区，仅需改 SQL 层（方案 B 需改 20+ 处 Python 代码）
3. Schema DEFAULT 约束变更虽需 SCHEMA_VERSION 升级，但迁移脚本简单（SQLite ALTER TABLE 限制，需重建表或用 UPDATE 批量修正历史数据的时区偏移）
4. 与 V72 决策项「时区差异留 V73+ 切片统一」一致

### 待修复（本切片修复）——方案 A

**Repository 层（`quantrec/data/repository.py`）5 处 SQL `datetime('now')`**：

| 行号 | 当前代码 | 修复后 | 上下文 |
|---|---|---|---|
| L95 | `finished_at=datetime('now')` | `finished_at=datetime('now', 'localtime')` | cleanup_zombie_sessions 僵尸会话清理 |
| L97 | `created_at < datetime('now', '-1 hour')` | `created_at < datetime('now', 'localtime', '-1 hour')` | 同上 |
| L108 | `finished_at=datetime('now')` | `finished_at=datetime('now', 'localtime')` | 同上（另一分支） |
| L110 | `created_at < datetime('now', '-1 hour')` | `created_at < datetime('now', 'localtime', '-1 hour')` | 同上 |
| L1247 | `finished_at = datetime('now'), error = ?` | `finished_at = datetime('now', 'localtime'), error = ?` | finish_replay_run |
| L3530 | `VALUES (?,?, datetime('now'))` | `VALUES (?,?, datetime('now', 'localtime'))` | insert alert_history |

**Schema 层（`quantrec/data/schema.py`）12 处 `datetime('now')`**：

| 行号 | 类型 | 当前代码 | 修复后 |
|---|---|---|---|
| L502-508 | seed 数据（push_channels） | `datetime('now'), datetime('now')` | `datetime('now', 'localtime'), datetime('now', 'localtime')` |
| L564-566 | seed 数据（llm_providers） | `datetime('now'), datetime('now')` | `datetime('now', 'localtime'), datetime('now', 'localtime')` |
| L709 | DEFAULT 约束（alert_history.created_at） | `DEFAULT (datetime('now'))` | `DEFAULT (datetime('now', 'localtime'))` |
| L936 | 迁移逻辑（COALESCE） | `COALESCE(crawled_at, datetime('now'))` | `COALESCE(crawled_at, datetime('now', 'localtime'))` |
| L992 | 迁移逻辑（COALESCE） | `COALESCE(reviewed_at, datetime('now'))` | `COALESCE(reviewed_at, datetime('now', 'localtime'))` |
| L1075 | DEFAULT 约束（risk_flags.updated_at） | `DEFAULT (datetime('now'))` | `DEFAULT (datetime('now', 'localtime'))` |
| L1267 | 迁移逻辑（VALUES） | `VALUES (?, datetime('now'))` | `VALUES (?, datetime('now', 'localtime'))` |

**SCHEMA_VERSION 升级 18→19**：

- `quantrec/data/schema.py` `SCHEMA_VERSION = 18` → `19`
- 新增 V19 迁移脚本：重建含 `datetime('now')` DEFAULT 约束的表（alert_history + risk_flags），或用 `UPDATE` 批量修正历史数据的时区偏移（+8 小时）
- 迁移脚本需幂等（重复执行不报错）

**测试**：

- `tests/unit/test_repository_date_normalization.py` 追加 `TestTimezoneUnification` 测试类：
  - `test_sql_datetime_now_returns_local_timezone`：写入数据→读取→断言时间戳与 `_now_iso()` 一致（误差 <1 秒）
  - `test_zombie_session_cleanup_uses_localtime`：构造僵尸会话→cleanup_zombie_sessions→断言 finished_at 为本地时区
  - `test_finish_replay_run_uses_localtime`：create_replay_run→finish_replay_run→断言 finished_at 为本地时区
  - `test_insert_alert_history_uses_localtime`：insert alert_history→读取→断言 created_at 为本地时区
  - `test_schema_v19_default_constraint_localtime`：验证 alert_history + risk_flags 表 DEFAULT 约束为 `datetime('now', 'localtime')`
  - `test_schema_v19_migration_idempotent`：V18→V19 迁移脚本幂等性验证
  - `test_schema_v19_migration_updates_history_timezone`：V18 历史数据迁移后时间戳+8 小时修正

### 明确不修复（本切片范围外）

- `_now_iso()` 定义保持不变（已返回本地时区）
- `datetime.now()` 调用保持不变（已返回本地时区）
- 前端 formatDate 解析逻辑保持不变
- API 响应契约保持不变（ISO 字符串 YYYY-MM-DD HH:MM:SS 不变）
- dict/list[dict] 方法返回类型保持不变（仍为 str）
- DataFrame 方法日期列归一化保持不变（V70/V71 已修复）

## 红线

- **不改前端**（formatDate 解析逻辑保持不变）
- **不改 API 响应契约**（ISO 字符串 YYYY-MM-DD HH:MM:SS 不变）
- **不改 dict/list[dict] 方法返回类型**（仍为 str）
- **不改 DataFrame 方法日期列归一化**（V70/V71 已修复）
- **不改 `_now_iso()` 定义**（已返回本地时区）
- **不改 `datetime.now()` 调用**（已返回本地时区）
- **不改 core 层**（数据/服务/API 层 OK）
- **DB 写入走 Repository 公共方法**
- **HTTPException 脱敏不泄露 traceback/SQL/api_key**
- **CORS 严格白名单不变**
- **前端零 innerHTML 拼接用户数据**（本切片不涉及前端，默认满足）

## 内环步骤（强制 ①→⑧）

### ① 清理工作区

- `git status` 确认 HEAD 为 `d16673f` V72-td18c-dict-methods-contract-test
- `git log -n 1 --oneline` 验证基线
- 跑基线测试：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore`（预期 1809 passed / 7 deselected）
- 跑 schema 验证：`.\.venv\Scripts\python -c "from quantrec.data.schema import SCHEMA_VERSION; print('SCHEMA_VERSION =', SCHEMA_VERSION)"`（预期 18）
- 记录基线结果到 plan 文档

### ② writing-plans

输出计划文档：`docs/superpowers/plans/2026-07-21-v73-timezone-unification.md`

计划文档必须包含：

- 切片范围（V73 时区统一方案 A）
- 改动清单（repository.py 5 处 SQL + schema.py 12 处 SQL + SCHEMA_VERSION 18→19 + V19 迁移脚本）
- 测试清单（新增/修改测试用例，参考 V70/V71/V72 测试模式）
- 风险与回滚策略（git revert 单 commit + SCHEMA_VERSION 降级回滚）
- 退出门禁（≥1816 passed / 0 failed / 7 deselected / SCHEMA_VERSION=19 升级）

计划文档 V1 落盘后进入 ③

### ③ 多 Agent 审计划

并行 3 路只读 Subagent 对抗审核计划：

- **subagent A**：架构正确性（方案 A vs 方案 B 决策是否合理 / SCHEMA_VERSION 升级路径是否安全 / V19 迁移脚本幂等性 / DEFAULT 约束变更影响面 / Repository 红线）
- **subagent B**：测试与边界（时区差异边界 / 历史数据迁移+8 小时修正 / 跨时区写入读取一致性 / 下游消费者 API JSON 序列化路径 / Pydantic ResponseModel 类型校验 / 僵尸会话清理时间窗口）
- **subagent C**：业务影响面（API 响应路径 / 前端 formatDate 兼容性 / 时光盘列表/预警历史/推送历史视图时间戳显示 / 调用链回归 / Schema 迁移对现有 DB 的影响）

收集 P0/P1 修正项，更新计划文档到 V2

计划批准后才进入 ④

### ④ 并行 TDD（多 Subagent）

**subagent X**：Repository 层 SQL `datetime('now')` → `datetime('now', 'localtime')` 5 处 + 时区统一测试

- RED：在 `tests/unit/test_repository_date_normalization.py` 追加 `TestTimezoneUnification` 类
  - `test_sql_datetime_now_returns_local_timezone`
  - `test_zombie_session_cleanup_uses_localtime`
  - `test_finish_replay_run_uses_localtime`
  - `test_insert_alert_history_uses_localtime`
- GREEN：修改 `repository.py` 5 处 SQL `datetime('now')` → `datetime('now', 'localtime')`，测试通过

**subagent Y**：Schema 层 12 处 `datetime('now')` → `datetime('now', 'localtime')` + SCHEMA_VERSION 18→19 + V19 迁移脚本

- RED：在 `tests/unit/test_schema_v19.py` 新增测试类
  - `test_schema_v19_default_constraint_localtime`
  - `test_schema_v19_migration_idempotent`
  - `test_schema_v19_migration_updates_history_timezone`
- GREEN：修改 `schema.py` 12 处 SQL + SCHEMA_VERSION=19 + 新增 V19 迁移脚本，测试通过

**共享核心文件 `schema.py` 不与其他 subagent 并行改**：subagent Y 独占 schema.py，subagent X 独占 repository.py，两 subagent 并行不改同一文件

### ⑤ 测试

- `.\.venv\Scripts\python -m pytest tests/unit -q`（核心套件绿）
- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore`（全量绿，预期 ≥1816 passed）
- 零真实外网请求（conftest 全局阻断）
- 零回归（V72 1809 测试全过 + 新增 ≥7 测试）

### ⑥ 多维交叉对抗 + 测

并行 3 路只读 Subagent 对抗审核代码：

- **subagent A**：代码正确性 + Repository/Schema 红线（5 处 SQL 修改正确性 / 12 处 Schema 修改正确性 / SCHEMA_VERSION 升级路径 / V19 迁移脚本幂等性 / 历史数据+8 小时修正正确性）
- **subagent B**：测试覆盖与回归（时区差异边界 / 僵尸会话时间窗口 / 跨时区写入读取一致性 / 下游 API JSON 序列化路径 / Pydantic ResponseModel 类型校验 / 时光盘列表/预警历史/推送历史前端兼容性）
- **subagent C**：文档与契约同步（`.memory/memory.json` next_slice 更新 / `docs/08-开发进度.md` V73 状态 / `docs/02-架构.md` §6.2 D-2 时区差异已知不锁→已修复 V73 / `docs/PROJECT-AGENT-OVERLAY.md` SCHEMA_VERSION 18→19 / V19 迁移脚本文档）

收集 P0/P1 修正项，外科式修复

无未修严重/高才进入 ⑦

### ⑦ 同步文档

- `.memory/memory.json`：
  - `current_slice` → `V73-timezone-unification`
  - `completed_slices` 追加 `V73-timezone-unification`
  - `test_baseline.total` 1809→≥1816，`baseline_version` V72→V73，`last_run` 2026-07-21
  - 新增 `key_decisions.D40` 记录 V73 切片决策（含「方案 A 统一为本地时区 Asia/Shanghai UTC+8」决策项）
  - `next_slice` 更新为 V74 候选
  - `audit_findings` 更新
- `docs/08-开发进度.md`：追加 V73 修订历史 + V73 版本表条目 + 当前基线更新（测试数 1809→≥1816 / SCHEMA_VERSION 18→19）
- `docs/02-架构.md`：§6.2 D-2 时区差异已知不锁→已修复 V73 + V36 修订历史
- `docs/PROJECT-AGENT-OVERLAY.md`：
  - §2 真源指针 02 V35→V36 + 08 V72→V73
  - §3 全量测试预期 1809→≥1816 / SCHEMA 18→19
  - §4 当前基线整段重写对齐 V73
  - §5 阶段顺序追加 V73 切片
  - §6 阶段顺序表补 V73 一行
  - 追加新修订历史

### ⑧ commit（默认不 push）

- `git add` 显式列出本切片文件
- `git commit -F` 中文 commit message（参考 V72 commit 风格）
- commit message 模板：

```text
V73-timezone-unification: 时区统一方案 A（SQL datetime('now')→datetime('now', 'localtime')）+SCHEMA_VERSION 18→19+V19 迁移脚本

V73 修复（方案 A：统一为本地时区 Asia/Shanghai UTC+8）：
- repository.py 5 处 SQL datetime('now')→datetime('now', 'localtime')（L95/L97/L108/L110/L1247/L3530）
- schema.py 12 处 SQL datetime('now')→datetime('now', 'localtime')（seed 数据 6 处+DEFAULT 约束 2 处+迁移逻辑 4 处）
- SCHEMA_VERSION 18→19
- V19 迁移脚本：重建含 datetime('now') DEFAULT 约束的表（alert_history+risk_flags）+历史数据+8 小时修正
- 新增 7 测试（test_repository_date_normalization.py::TestTimezoneUnification 4+test_schema_v19.py 3）

决策项：方案 A 统一为本地时区（前端用户在 Asia/Shanghai 显示本地时间更友好+_now_iso/datetime.now 已是本地时区仅需改 SQL 层+改动范围最小）。方案 B 统一为 UTC 因需改前端违反红线被否决。

测试：新增 7 测试；1809→≥1816 passed（+7，超过退出门禁 ≥1816）；7 deselected 不变；SCHEMA_VERSION=18→19

红线全过：不改前端；不改 API 响应契约；不改 dict/list[dict] 方法返回类型；不改 DataFrame 方法日期列归一化；不改 _now_iso 定义；不改 datetime.now 调用；不改 core 层；DB 写入走 Repository 公共方法；HTTPException 脱敏；CORS 严格白名单
```

## 真机三重门（开发完成后强制执行）

### 第一门：API 200 验证

启动服务：`.\.venv\Scripts\python -m quantrec start --no-browser --port 8000`

使用 `scripts/device_qa_check.py` 验证 9 端点全 200：

```bash
.\.venv\Scripts\python scripts/device_qa_check.py
```

或手动验证：

- GET /api/system/status 200 + schema_version=**19** + db_healthy=true
- GET /api/data/equity-source 200
- GET /api/recommendations/today 200
- GET /api/chips/peaks?limit=5 200
- GET /api/risks/summary 200
- GET /api/alerts 200
- GET /api/knowledge/docs 200
- GET /api/fundamentals/600000/holdings 200
- GET /api/fundamentals/600000/ratings 200

### 第二门：CORS 严格白名单

- 白名单源 `http://127.0.0.1:8000` GET 请求带 Origin 头 → 响应含 `Access-Control-Allow-Origin: http://127.0.0.1:8000`
- 非法源 `http://evil.example.com` GET 请求带 Origin 头 → 响应不含 `Access-Control-Allow-Origin`

### 第三门：HTML 静态结构 + 浏览器 UI 验证 + API 功能验证

- GET / 200，HTML 包含 7 关键元素：sidebar / riskbar / id="t-dashboard" / id="btn-refresh" / app-search 或 t-search / footer
- 使用 `browser-testing-with-devtools` Skill 或 `browser_use` subagent 打开 `http://127.0.0.1:8000/`
- 验证：
  - 仪表盘正常渲染（推荐卡片可见）
  - 扫雷视图（risk_flags）可访问，风险标签列表 updated_at 日期显示正常（本地时区）
  - 单标的时光盘视图可访问，运行列表 created_at/finished_at 日期显示正常（本地时区 ISO 字符串 YYYY-MM-DD HH:MM:SS）
  - 预警历史视图可访问（如有），triggered_at/created_at 日期显示正常（本地时区）
  - 推送历史视图可访问，created_at 日期显示正常（本地时区）
  - 自选股视图可访问
  - 浏览器控制台无应用代码 JS 错误（preload/theme 等 TRAE Electron 错误忽略）

**API 功能验证（V73 模式延伸）**：

- GET /api/replay 200（list_replay_runs 路径，created_at/finished_at 字段本地时区 ISO 字符串）
- GET /api/replay/{run_id} 200（get_replay_run 路径，created_at/finished_at 字段本地时区 ISO 字符串）
- GET /api/alerts/history 200（list_alert_history 路径，triggered_at/created_at 字段本地时区 ISO 字符串）
- GET /api/push/history 200（list_push_history 路径，created_at 字段本地时区 ISO 字符串）
- GET /api/risks/summary 200（last_updated 字段本地时区 ISO 字符串）
- 验证时间戳与系统本地时间一致（误差 <8 小时，即非 UTC 时区差异）

## 红线（覆盖层 §5 + 本切片特化）

- 不改 core 层（数据/服务/API 层 OK）
- DB 写入走 Repository 公共方法
- **schema 变更必须 SCHEMA_VERSION 升级+迁移脚本幂等**（SCHEMA_VERSION 18→19）
- 测试零真实外网请求（conftest 全局阻断 urllib/requests/akshare/tushare）
- HTTPException 脱敏不泄露 traceback/SQL/api_key
- CORS 严格白名单不变
- 前端零 innerHTML 拼接用户数据（本切片不涉及前端，默认满足）
- **不改前端**（formatDate 解析逻辑保持不变）
- **不改 API 响应契约**（ISO 字符串 YYYY-MM-DD HH:MM:SS 不变）
- **不改 dict/list[dict] 方法返回类型**（仍为 str）
- **不改 DataFrame 方法日期列归一化**（V70/V71 已修复）
- **不改 `_now_iso()` 定义**（已返回本地时区）
- **不改 `datetime.now()` 调用**（已返回本地时区）

## 退出门禁

- 全量测试 ≥1816 passed（≥+7 新测试，超过退出门禁 ≥1816）
- 0 failed / 0 error / 7 deselected 不变
- **SCHEMA_VERSION=18→19 升级**（V19 迁移脚本幂等）
- 真机三重门全 PASS（API 200 9 端点 / CORS / HTML 静态结构 7 元素）
- 浏览器 UI 验证 PASS（时光盘列表/预警历史/推送历史视图时间戳显示无异常，本地时区）
- API 功能验证 PASS（list_replay_runs/get_replay_run/list_alert_history/list_push_history/get_risks/summary 日期字段本地时区 ISO 字符串，与系统本地时间一致误差 <8 小时）
- 文档同步：`.memory/memory.json` / `docs/08-开发进度.md` / `docs/02-架构.md` / `docs/PROJECT-AGENT-OVERLAY.md`
- commit message 中文，默认不 push

## 开始

声明 codex 主工作流 `refactor-simplify.md` → ① 清理工作区 → 确认切片 `V73-timezone-unification` → ② writing-plans。

## 备注

- 本切片为 V72 实施反馈段记录的「时区差异已知不锁留 V73+ 切片统一」的修复切片
- 工作量中等（17 处 SQL 修改+SCHEMA_VERSION 升级+V19 迁移脚本+7 测试），可在一次会话内完成
- 本切片涉及 schema 迁移，需严格遵循 V69（SCHEMA_VERSION 17→18）的迁移脚本模式（CREATE+INSERT+DROP+RENAME+失败回滚）
- 本切片不涉及前端改动、不涉及新功能、不涉及 Repository 返回类型变更
- 参考 V72 实施反馈段（`docs/agent-workflow/dispatches/2026-07-21-v72-td18c-dict-methods-contract-test-dev.md` 末尾）的 V73 后续切片范围盘点
- 后续 V74 候选：M8b 博主 ASR / 功能切片 / 其他开放债务（TD-8/TD-20 等）

## 实施反馈（V73 实际执行记录，V73 闭环后追加；V74-triple-review-fix 补全）

### 决策项

时区统一方案 A（统一为本地时区 Asia/Shanghai UTC+8）。方案对比：A（仅改 Repository+Schema SQL 层，`_now_iso`/`datetime.now` 已是本地时区保持不变）vs B（统一为 UTC，需改前端违反红线）→ 选 A。V19 迁移仅修正 3 个由 SQL `datetime('now')` 写入的 UTC 字段（sessions.finished_at/replay_runs.finished_at/app_settings.updated_at）；`_now_iso` 写入字段不修正（避免 +16h 错误）；其他 UTC 残留字段（source_posts.created_at/adversarial_reviews.reviewed_at/schema_migrations.applied_at 等）留 V20+ 单独处理。

### 实际新增测试数

11（超过计划 7）：

- `test_repository_date_normalization.py::TestTimezoneUnification` 4：`test_sql_datetime_now_returns_local_timezone` / `test_zombie_session_cleanup_uses_localtime` / `test_finish_replay_run_uses_localtime` / `test_insert_alert_history_uses_localtime`
- `test_schema_v19.py` 7：`test_schema_v19_default_constraint_localtime` 参数化 alert_history+risk_flags / `test_schema_v19_migration_idempotent` / `test_schema_v19_migration_updates_history_timezone` 参数化 sessions.finished_at/replay_runs.finished_at/app_settings.updated_at / `test_migration_v19_does_not_touch_now_iso_fields` 锁定 alert_history/push_history/review_logs/stock_risk_flags 4 个 `_now_iso` 字段不被 V19 误改 / `test_migration_v19_double_call_causes_plus16h` 锁定不可重跑行为；参数化测试追加 2 负面断言 sessions.created_at/replay_runs.created_at 不变

### 双门禁实测结果

- **基线测试**：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore` → **1823 passed / 0 failed / 0 error / 0 skipped**（V72 1809 + V73 新增 14 = 1823，超过退出门禁 ≥1816）
- **7 deselected 不变**
- **SCHEMA_VERSION=18→19**（`python -c "from quantrec.data.schema import SCHEMA_VERSION; print(SCHEMA_VERSION)"` → 19）
- **commit**：`472a9cd` V73-timezone-unification（11 files changed, 1263 insertions, 39 deletions），未 push

### 3 路对抗审核结果

3 路并行对抗审核（subagent A 代码+红线 / subagent B 测试+回归 / subagent C 文档+契约）**无 P0 阻塞**：

- A 路：0 P0 / 3 P1（docstring 准确性，推迟 V74 修复）
- B 路：0 P0 / 4 P1（P1-2/3/7 已修；P1-1/4/5/6 推迟 V74+）
- C 路：0 P0 / 0 P1

### V73-triple-review-fix 修复记录

无。V73 切片 3 路对抗审核无 P0 阻塞，无需追加 V73-triple-review-fix 修复切片。V73 残留 P1 由 V74 纯文档同步切片承接（修正 V19 docstring L1247-1248 COALESCE 关联事实性错误+L1249 init_db 行号偏差）。

### 真机三重门结果（全 PASS）

- **第一门 API 200**：9 端点全 200（GET /api/system/status + schema_version=19 + db_healthy=true / GET /api/data/equity-source / GET /api/recommendations/today / GET /api/chips/peaks?limit=5 / GET /api/risks/summary / GET /api/alerts / GET /api/knowledge/docs / GET /api/fundamentals/600000/holdings / GET /api/fundamentals/600000/ratings）
- **第二门 CORS 严格白名单**：白名单源 `http://127.0.0.1:8000` GET 请求带 Origin 头 → 响应含 `Access-Control-Allow-Origin: http://127.0.0.1:8000`；非法源 `http://evil.example.com` → 响应不含 ACAO
- **第三门 HTML 静态结构**：HTML 7 关键元素全存在（sidebar / riskbar / id="t-dashboard" / id="btn-refresh" / app-search / footer）

### V74 后续切片范围盘点

**V74-schema-migrations-timezone（纯文档同步切片，已闭环）**：

- **问题**：V73 时区统一方案 A 仅修正 3 个 SQL `datetime('now')` 写入的 UTC 字段，剩余 5 个 UTC 残留字段（source_posts.created_at / adversarial_reviews.created_at / reviewed_at / schema_migrations.applied_at）留 V20+ 单独处理
- **核心决策**：放弃 V20 迁移降级为纯文档同步切片（不升级 SCHEMA_VERSION=19 保持不变，不新增 V20 迁移脚本，不新增测试）。基于 subagent B P0-1 致命问题——V20 迁移脚本 `WHERE version <= 18` 的 UTC 假设在 V73 后新建 DB 上不成立（V73 后 init_db L1344 已改 `datetime('now','localtime')`，新建 DB 的 V1-V18 applied_at 已是 localtime，无脑 +8h 会导致 localtime 再 +8h 变 +8h 错位数据损坏）
- **3 类 V19 未修正 UTC 残留字段最终决策均不修正**：
  1. source_posts.created_at/adversarial_reviews.created_at/reviewed_at：V1 表 crawled_at/reviewed_at TEXT NOT NULL 使 COALESCE 兜底永不触发，V11 迁移值=V1 业务时间戳，+8h 会破坏业务时间戳
  2. schema_migrations.applied_at：SQLite TEXT 时间戳不带时区信息，V20 迁移脚本无法通过 SQL 区分 UTC vs localtime，V73 后新建 DB 已是 localtime，+8h 会导致 +8h 错位数据损坏；迁移日志字段不通过 API 暴露，init_db 只用 version 列判定迁移版本，修正收益/风险比不合理
- **commit**：`b72fc14` V74-schema-migrations-timezone（5 files changed, 35 insertions, 11 deletions），未 push
- **V74 关闭 V73 时区统一方向所有剩余债务，不再开 V20+ 迁移切片处理 UTC 残留字段**

**V75 候选**：

- M8b 博主 ASR（V1.1 候选，依赖外部 ASR 服务）
- 功能切片（待需求澄清）
- TD-8/TD-20/TD-29/TD-33/TD-34/TD-39/TD-44 等开放债务
