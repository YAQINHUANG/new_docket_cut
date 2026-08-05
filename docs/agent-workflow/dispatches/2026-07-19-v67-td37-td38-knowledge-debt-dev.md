# V67 切片 Agent 提示词：TD-37+TD-38 知识库层债务合并修复

> 切片 ID：`V67-td37-td38-knowledge-debt`
> 输出日期：2026-07-19
> 基线：V66（commit `151bd55`，1654 passed / 7 deselected / SCHEMA_VERSION=17）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`（V19）
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V67-td37-td38-knowledge-debt`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/refactor-simplify.md`（行为不变的精简/去重 + 架构债务修复）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；按需 `security-and-hardening`（LIKE 转义涉及 SQL 注入防护）；`documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V19 真源指针）
- `docs/01-需求.md`（V30）§ FR-13 知识库
- `docs/02-架构.md`（V30）§ Repository 分层
- `.memory/memory.json`（`td_notes.TD-37` / `td_notes.TD-38`）
- `quantrec/knowledge/store.py`（被改主体）
- `quantrec/data/repository.py`（`search_chunks_by_keyword` 实现位置）
- `quantrec/knowledge/__init__.py`（store.py 公共 API 导出）
- `tests/unit/test_knowledge_*`（现有测试基线）

## 切片范围

### TD-37：store.py 多连接绕过 _lock 修复（P2 架构债务）

**问题**：`quantrec/knowledge/store.py` 中 `insert_doc`/`insert_chunk`/`insert_strategy`/`load_index` 等函数每次调用 `Repository(DB_PATH)` 新建独立连接，绕过 `app.state.repo._lock`。多连接并发写可能触发 `database is locked`。当前注释明确「业务代码应直接 new Repository，不经过本模块」，但 demo 脚本与潜在调用方仍依赖 store.py 公共 API。

**修复策略**（外科式，保留向后兼容）：

1. 所有 store.py 函数新增可选参数 `repo: Repository | None = None`，默认 `None` 时内部 `new Repository(DB_PATH)`（保持现有 demo 脚本行为不变）。
2. 调用方传入 `repo` 时复用该 Repository 实例（共享 `_lock`），不新建连接、不 close。
3. `conn` 参数保留兼容（实际不使用，已在注释中说明），追加 `DeprecationWarning` 提示业务代码改用 `Repository` 直接调用或传 `repo=` 参数。
4. `get_conn(path)` 不变（仅 demo 脚本使用，不涉及并发写）。
5. `__init__.py` 公共导出不变。

**红线**：

- 不改 `Repository` 类（数据层红线）
- 不改 `Repository.search_chunks_by_keyword` 签名（仅 TD-38 改实现）
- 不删除 `conn` 参数（兼容现有 demo 脚本）
- `get_conn` 行为不变
- 业务代码（`knowledge_service`）不强制改造（仅新增 `repo=` 参数能力，业务代码切换留待后续切片）

### TD-38：search_chunks_by_keyword limit + LIKE 转义（P2 性能+安全债务）

**问题**：`Repository.search_chunks_by_keyword(keyword)` 缺 `limit` 参数可能返回全表结果；`keyword` 含 `%` 或 `_` 会改变 LIKE 语义（可能返回非预期结果，最坏情况用于 SQL 注入探测）。

**修复策略**（外科式，行为可预期）：

1. `search_chunks_by_keyword(keyword, limit: int = 50)` 新增 `limit` 参数，默认 50，SQL 末尾追加 `LIMIT ?`，参数化绑定。
2. `keyword` 中 `%` 和 `_` 用 `keyword.replace('\\', '\\\\').replace('%', '\\%').replace('_', '\\_')` 转义，SQL `LIKE ? ESCAPE '\\'`。
3. 保留现有 `keyword=None` 时返回空列表的兜底逻辑。
4. 调用方 `knowledge_service` 默认受益（不传 limit 走默认 50），不强制改造。
5. 单元测试覆盖：`%`/`_` 转义、limit 截断、limit=None 退化路径（如果保留）。

**红线**：

- 不改 `Repository` 类签名除新增 `limit` 外（数据层红线）
- 不改 `search_chunks` 调用契约（业务代码不强制改造）
- 转义实现必须是 SQL 参数化绑定 + ESCAPE 子句，禁止字符串拼接 SQL

## 内环步骤（强制 ①→⑧）

### ① 清理工作区

- `git status` 确认 HEAD 为 `151bd55 V66: UI 架构层重建对齐 16-UI 设计规范 V8 + 3 路对抗审核 P0×2 修复`
- `git log -n 1 --oneline` 验证基线
- 跑基线测试：`.\.venv\Scripts\python -m pytest -q --tb=no -W ignore`（预期 1654 passed / 7 deselected）
- 跑 schema 验证：`.\.venv\Scripts\python -c "from quantrec.data.schema import SCHEMA_VERSION; print('SCHEMA_VERSION =', SCHEMA_VERSION)"`（预期 17）
- 记录基线结果到 plan 文档

### ② writing-plans

- 输出计划文档：`docs/superpowers/plans/2026-07-19-v67-td37-td38-knowledge-debt.md`
- 计划文档必须包含：
  - 切片范围（TD-37 + TD-38）
  - 改动清单（store.py / repository.py / 测试文件）
  - 测试清单（新增/修改测试用例）
  - 风险与回滚策略（git revert 单 commit）
  - 退出门禁（≥1664 passed / 0 failed / 7 deselected / SCHEMA_VERSION=17 不变）
- 计划文档 V1 落盘后进入 ③

### ③ 多 Agent 审计划

- 并行 3 路只读 Subagent 对抗审核计划：
  - **subagent A**：架构正确性（store.py 兼容性策略 / Repository 红线 / 分层契约）
  - **subagent B**：测试与边界（TD-38 LIKE 转义边界 / limit=0 / limit=None / 空字符串 / Unicode）
  - **subagent C**：业务影响面（demo 脚本 / knowledge_service 调用链 / 迁移路径）
- 收集 P0/P1 修正项，更新计划文档到 V2
- 计划批准后才进入 ④

### ④ 并行 TDD（多 Subagent）

- **subagent X**：TD-37 store.py `repo=` 参数注入
  - RED：新增测试 `tests/unit/test_knowledge_store_repo_injection.py`（断言传入 repo 时不新建连接、不 close、共享 _lock）
  - GREEN：改造 store.py 5 函数 `insert_doc/insert_chunk/insert_strategy/load_index/search_chunks` 新增 `repo: Repository | None = None`
- **subagent Y**：TD-38 search_chunks_by_keyword limit + LIKE 转义
  - RED：新增测试 `tests/unit/test_search_chunks_keyword_escape.py`（断言 `%`/`_` 转义、limit 截断、ESCAPE 子句存在）
  - GREEN：改造 `Repository.search_chunks_by_keyword(keyword, limit: int = 50)`
- 共享核心文件 `repository.py` / `store.py` 不并行改：subagent X 先合并 store.py 改动，subagent Y 后合并 repository.py 改动，主 Agent 协调合并顺序

### ⑤ 测试

- `.\.venv\Scripts\python -m pytest tests/unit -q`（核心套件绿）
- `.\.venv\Scripts\python -m pytest -q --tb=no -W ignore`（全量绿，预期 ≥1664 passed）
- 零真实外网请求（conftest 全局阻断）
- 零回归（V66 1654 测试全过 + 新增 ≥10 测试）

### ⑥ 多维交叉对抗 + 测

- 并行 3 路只读 Subagent 对抗审核代码：
  - **subagent A**：代码正确性 + Repository 红线（store.py repo 注入路径 / Repository 签名变更 / ESCAPE 语义）
  - **subagent B**：测试覆盖与回归（TD-37/38 边界 / demo 脚本兼容性 / knowledge_service 不受影响）
  - **subagent C**：文档与契约同步（store.py docstring / **init**.py 导出 / .memory/memory.json td_notes 更新）
- 收集 P0/P1 修正项，外科式修复
- 无未修严重/高才进入 ⑦

### ⑦ 同步文档

- `.memory/memory.json`：
  - `current_slice` → `V67-td37-td38-knowledge-debt（...）`
  - `completed_slices` 追加 `V67-td37-td38-knowledge-debt`
  - `closed_td` 追加 `TD-37` / `TD-38`
  - `open_td` 移除 `TD-37` / `TD-38`
  - `td_notes.TD-37` / `td_notes.TD-38` 追加「已修复 V67」标记
  - `test_baseline.total` 1654→≥1664，`baseline_version` V66→V67，`last_run` 2026-07-19
  - 新增 `key_decisions.D34` 记录 V67 切片决策
  - `audit_findings` 更新
- `docs/08-开发进度.md`：追加 V33 修订历史 + V67 版本表条目 + 当前基线更新
- `docs/PROJECT-AGENT-OVERLAY.md`：V19→V20
  - §2 真源指针 08 V32→V33
  - §3 全量测试预期 1654→≥1664
  - §4 当前基线整段重写对齐 V67
  - §5 阶段顺序追加 V67 切片
  - §6 阶段顺序表补 V67 一行
  - §7 关闭 TD-37/TD-38
  - 追加 V20 修订历史

### ⑧ commit（默认不 push）

- `git add` 显式列出本切片文件
- `git commit -F` 中文 commit message（参考 V66 commit 风格）
- commit message 模板：

```text
V67: TD-37 store.py repo 参数注入 + TD-38 search_chunks_by_keyword limit+LIKE 转义

TD-37 修复：
- store.py 5 函数（insert_doc/insert_chunk/insert_strategy/load_index/search_chunks）新增 repo: Repository | None = None 参数
- 默认 None 时内部 new Repository(DB_PATH) 兼容现有 demo 脚本
- 传入 repo 时复用该 Repository 实例（共享 _lock），不新建连接、不 close
- conn 参数保留兼容（实际不使用），追加 DeprecationWarning 提示业务代码改用 repo= 参数

TD-38 修复：
- Repository.search_chunks_by_keyword(keyword, limit: int = 50) 新增 limit 参数
- keyword 中 % 和 _ 转义（replace('\\','\\\\').replace('%','\\%').replace('_','\\_')）
- SQL LIKE ? ESCAPE '\\' 子句
- 保留 keyword=None 返回空列表兜底

测试：新增 N 测试（test_knowledge_store_repo_injection + test_search_chunks_keyword_escape）；1654→≥1664 passed（+N，超过退出门禁 ≥1664）；7 deselected 不变；SCHEMA_VERSION=17 不变

红线全过：不改 Repository 类除新增 limit 参数外；不改 search_chunks 调用契约；不改业务代码（knowledge_service 默认受益）；转义必须是 SQL 参数化绑定 + ESCAPE 子句；零字符串拼接 SQL
```

## 真机三重门（开发完成后强制执行）

### 第一门：API 200 验证

启动服务：`.\.venv\Scripts\python -m quantrec start --no-browser --port 8000`

验证 6 端点全 200：

- `GET /api/system/status`
- `GET /api/data/status`
- `GET /api/data/equity-source`
- `GET /api/recommendations/today`
- `GET /api/alerts/history`
- `GET /api/data/refresh-status`

### 第二门：CORS 严格白名单

- 白名单源 `http://127.0.0.1:8000` GET 请求带 `Origin` 头 → 响应含 `Access-Control-Allow-Origin: http://127.0.0.1:8000`
- 非法源 `http://evil.com` GET 请求带 `Origin` 头 → 响应不含 `Access-Control-Allow-Origin`

### 第三门：知识库搜索功能验证

- 使用 `browser_use` subagent 打开 `http://127.0.0.1:8000/`，切换到知识库视图
- 验证知识库导入/搜索基础功能可用（无 JS 错误）
- 验证搜索框输入含 `%` 或 `_` 时不报错、不返回非预期结果（行为可预期）
- 验证搜索结果默认 limit 50 截断（如测试数据 > 50 条 chunks，可注入测试数据验证）
- 浏览器控制台无应用 JS 错误

## 红线（覆盖层 §5 + 本切片特化）

- 不改 `core` 层（数据/服务/API 层 OK）
- DB 写入走 Repository 公共方法
- 无 schema 变更（SCHEMA_VERSION=17 保持不变）
- 测试零真实外网请求（conftest 全局阻断 urllib/requests/akshare/tushare）
- HTTPException 脱敏不泄露 traceback/SQL/api_key
- CORS 严格白名单不变
- 前端零 `innerHTML` 拼接用户数据（本切片不涉及前端，默认满足）
- `Repository.search_chunks_by_keyword` 转义必须是 SQL 参数化绑定 + ESCAPE 子句
- `store.py` 不删除 `conn` 参数（兼容现有 demo 脚本）
- 业务代码（`knowledge_service`）不强制改造（仅新增 `repo=` 参数能力）

## 退出门禁

- 全量测试 ≥1664 passed（≥+10 新测试，超过退出门禁 ≥1664）
- 0 failed / 0 error / 7 deselected 不变
- SCHEMA_VERSION=17 不变
- 真机三重门全 PASS
- 文档同步：`.memory/memory.json` / `docs/08-开发进度.md` / `docs/PROJECT-AGENT-OVERLAY.md`
- commit message 中文，默认不 push

## 开始

声明 codex 主工作流 `refactor-simplify.md` → ① 清理工作区 → 确认切片 `V67-td37-td38-knowledge-debt` → ② writing-plans。

---

## 备注

- 本切片为 V1.1 候选中的小型债务合并修复切片，工作量适中，可在一次会话内完成
- V66-audit-fix 残留的 P1×3+P2×7 是 plan V2 决策延后的设计性延期（非 bug），不在本切片范围内
- 后续 V68 候选：M8b 博主 ASR / TD-9 holdings+analyst_reports / TD-18 日期列归一化
