# 派发任务：M8a-review-integrity

修订历史:

- V1 (2026-07-14): 主控 Agent 派发，修复博主审查链路的分页 total、外部响应大小上限、SQLite 外键、TD-40/TD-41。

## 切片元数据

| 字段 | 值 |
|---|---|
| 切片 ID | `M8a-review-integrity` |
| 优先级 | P2（P0/P1 已在前面切片关闭，本切片处理博主审查链路完整性和剩余 TD） |
| 主工作流 | `codex-engineering-workflows` → `references/code-review-bugfix.md` |
| 派发时间 | 2026-07-14 |
| 派发方 | 主控 Agent |
| 前置切片 | `M8a-hotfix-import-baseline`（PASS，commit `2765563`）+ `M8a-schema-migration-safety`（PASS，commit `865b35c`） |
| 验收报告 | [2026-07-14-m8a-schema-migration-safety-acceptance.md](../../superpowers/reviews/2026-07-14-m8a-schema-migration-safety-acceptance.md) |

## 目标

修复博主审查链路的完整性问题，让 test_blogger_api.py 全部通过，并关闭 docs/19 §4 记录的 P2-001~P2-004 和 TD-40/TD-41。

## 问题根因（已由主控 Agent 调研确认）

### TD-40 test_blogger_api.py fixture DB 污染

- 位置：[tests/unit/test_blogger_api.py](../../../tests/unit/test_blogger_api.py#L8-L18) fixture 第 10 行 `app = create_app()` 不传 DB_PATH。
- 事实：fixture 第 12 行 `app.state.repo = Repository(":memory:")` 设置内存 DB，但 `with TestClient(app)` 进入 lifespan 时会用文件 DB `data/quantrec.db` 重新初始化 `app.state.repo`，覆盖 fixture 的 `:memory:` 设置。
- 影响：测试用文件 DB，多次运行累积数据，`test_list_sources`/`test_list_posts` 断言 `total == 2` 失败（实际 52/92）。
- 复现：`pytest tests/unit/test_blogger_api.py::TestSourceApi::test_list_sources -v` → `assert 52 == 2`。

### TD-41 claim_extractor 红线过滤测试失败

- 位置：[tests/unit/test_blogger_api.py](../../../tests/unit/test_blogger_api.py#L235) `test_redline_gate1_reject`。
- 事实：测试 POST "000001保收益稳赚必涨，加入VIP一对一。"，期望 `len(claims) == 0`（extractor 红线直接返回空），实际返回 10 条 claim。
- 调研：[quantrec/services/claim_extractor.py](../../../quantrec/services/claim_extractor.py#L39-L60) 第 39-42 行有 `_REDLINE_KEYWORDS` 列表（含"保收益"/"稳赚"/"必涨"/"VIP"/"一对一"），第 57-60 行有红线检查 `if kw in text: return []`。逻辑看起来正确。
- 推测根因：`blogger.py` 第 146 行 `extract_and_save(post["id"], post_content, repo)` 可能未正确接收 content，或 fixture DB 污染导致旧 claim 累积。需执行 Agent 用 `systematic-debugging` 复现并定位。
- 影响：`test_redline_gate1_reject` 失败。

### P2-002 列表 total 通过最多 1000 条记录估算

- 位置：[quantrec/api/routes/blogger.py](../../../quantrec/api/routes/blogger.py) 4 处：
  - 第 74 行 `list_sources`：`total = len(repo.list_sources(limit=1000, enabled_only=enabled_only))`
  - 第 225 行 `list_posts`：`total = len(repo.list_posts(..., limit=1000))`
  - 第 272 行 `list_claims`：`total = len(repo.list_claims(..., limit=1000))`
  - 第 349 行 `list_reviews_by_filters`：`total = len(repo.list_reviews_by_filters(..., limit=1000))`
- 影响：数据超过 1000 条时 total 错误，且每次请求额外加载大批记录。
- 修复方向：Repository 新增 `count_sources`/`count_posts`/`count_claims`/`count_reviews_by_filters` 方法（`SELECT COUNT(*)` + 同一过滤条件），路由改用真实 count。已有 `count_reviews()`（无过滤）可参考风格。

### P2-001 外部响应体没有大小上限

- 位置：[quantrec/services/source_fetch_service.py](../../../quantrec/services/source_fetch_service.py#L306) `raw = resp.read()`。
- 影响：允许的 RSS/网页源返回超大响应时可能耗尽本地内存。
- 修复方向：增加响应头预检（Content-Length）和分块读取上限（如 10MB），超限返回受控错误，不进入 XML/HTML 解析。

### P2-003 重复复审留下无界历史记录

- 位置：[quantrec/api/routes/blogger.py](../../../quantrec/api/routes/blogger.py#L283-L298) `trigger_review`。
- 事实：路由第 288 行注释"删除旧的审查记录"，实际没有删除；`review_claim` 直接 INSERT 新记录。
- 影响：重复复审会产生多条审查记录，审查历史、统计和人工审核对象可能不一致。
- 修复方向：明确"保留审查历史"还是"同一 claim 单活记录"。
  - 方案 A（保留历史）：删除路由注释"删除旧的审查记录"，API 显式返回审查历史列表。
  - 方案 B（单活记录）：`review_claim` 内用事务 UPDATE 或 DELETE + INSERT，保持同一 claim 只有 1 条 review。
  - 执行 Agent 需在计划中说明选择方案及理由。推荐方案 B（与现有 `get_review_by_claim_id` 契约一致）。

### P2-004 SQLite 外键未启用

- 位置：[quantrec/data/repository.py](../../../quantrec/data/repository.py#L53) 连接初始化。
- 事实：grep `PRAGMA foreign_keys` 无匹配，Schema 中的外键约束不会实际生效。
- 影响：可写入孤儿 source/post/claim/review 数据，删除和查询结果可能与业务关系不一致。
- 修复方向：Repository 连接初始化执行 `PRAGMA foreign_keys = ON`；补非法父键写入测试（应被拒绝）和级联删除测试。

## 必须处理

1. **TD-40**：修复 test_blogger_api.py fixture DB 污染。推荐 fixture 在 `with TestClient(app)` 进入 lifespan 之后再设置 `app.state.repo = Repository(":memory:")`，或 `create_app` 支持传入 DB_PATH 参数。
2. **TD-41**：用 `systematic-debugging` 复现 `test_redline_gate1_reject` 失败根因并修复。
3. **P2-002**：Repository 新增 `count_sources`/`count_posts`/`count_claims`/`count_reviews_by_filters` 方法，路由 4 处改用真实 count。
4. **P2-001**：`source_fetch_service.http_fetch` 增加响应大小上限（推荐 10MB），超限返回受控错误。
5. **P2-003**：明确复审历史模型（方案 A 或 B），修复路由注释与实际行为不一致。
6. **P2-004**：Repository 连接初始化启用 `PRAGMA foreign_keys = ON`，补非法父键和级联删除测试。

## 非目标（禁止触碰）

- 不修复 P1-003（docs/08 与 memory.json 基线数字）—— 属 `docs-baseline-sync` 切片。
- 不修复 P1-004（README/03/OVERLAY 漂移）—— 属 `docs-baseline-sync` 切片。
- 不修改 `quantrec/data/schema.py`（migration 已在上一切片修复）。
- 不修改 `quantrec/core/` 任何文件。
- 不重构博主路由业务逻辑（`blogger.py` 的端点实现保持不动，仅改 total 计算和注释/复审模型）。
- 不清理无关的 ruff 警告或格式化无关文件。

## 允许修改文件

| 文件 | 改动类型 |
|---|---|
| `quantrec/data/repository.py` | 新增 count_* 方法、连接初始化启用 PRAGMA foreign_keys、复审历史模型调整（如方案 B） |
| `quantrec/api/routes/blogger.py` | 4 处 total 改用真实 count、trigger_review 注释/逻辑修正 |
| `quantrec/services/source_fetch_service.py` | http_fetch 增加响应大小上限 |
| `quantrec/services/adversarial_service.py` | 复审历史模型调整（如方案 B，需与 repository 协调） |
| `tests/unit/test_blogger_api.py` | fixture 修复（TD-40） |
| `tests/unit/test_blogger_repository.py` | 新增 count_* 测试、外键约束测试 |
| `tests/unit/test_source_fetch.py` | 新增响应大小上限测试 |
| `tests/unit/test_claim_extractor.py` | 红线过滤回归测试（TD-41 修复后） |
| `docs/08-开发进度.md` | 追加 V37 记录 |

## 退出条件（逐项必须满足）

1. `test_blogger_api.py` 全部通过（17 个测试，含 TD-40/TD-41 修复）。
2. 4 个列表接口（sources/posts/claims/reviews）使用真实 `COUNT(*)`，不能用 `limit=1000` 猜 total。
3. `source_fetch_service.http_fetch` 有响应大小上限，超限返回受控错误，有测试覆盖。
4. 复审历史模型明确（方案 A 或 B），路由注释与实际行为一致，有测试覆盖。
5. Repository 连接启用 `PRAGMA foreign_keys = ON`，非法父键写入被拒绝，有测试覆盖。
6. 新增回归测试先 RED 后 GREEN。
7. `.\.venv\Scripts\python -m pytest tests/unit -q --co` 收集阶段零 error。
8. `.\.venv\Scripts\python -m pytest tests/unit -q` 全量通过（无 TD-40/TD-41 失败，无新增失败）。
9. 未引入 `try/except ImportError` fallback。

## 测试命令（执行 Agent 必须运行并记录输出）

```powershell
# 1. 博主 API 测试全通过
.\.venv\Scripts\python -m pytest tests/unit/test_blogger_api.py -v

# 2. 受影响模块测试
.\.venv\Scripts\python -m pytest tests/unit/test_blogger_repository.py tests/unit/test_source_fetch.py tests/unit/test_claim_extractor.py tests/unit/test_adversarial_service.py -v

# 3. 收集阶段零 error
.\.venv\Scripts\python -m pytest tests/unit -q --co

# 4. 全量测试
.\.venv\Scripts\python -m pytest tests/unit -q

# 5. 语法检查
.\.venv\Scripts\python -m compileall -q quantrec tests
```

## 执行 Agent 内环 ①→⑧

1. ① 清理工作区并记录基线：运行 `git status --short`、`pytest tests/unit/test_blogger_api.py -v`，记录 3 个失败（TD-40/TD-41）。
2. ② 使用 `writing-plans` 写本切片计划：说明 TD-40 fixture 修复方案、TD-41 根因和修复、P2-002 count 方法设计、P2-001 大小上限值、P2-003 复审模型选择（A/B）、P2-004 外键启用和测试设计。
3. ③ 计划经至少三种视角只读审核：需求正确性 / 数据完整性 / 安全性。
4. ④ TDD：先写失败回归测试（count_* 测试、外键约束测试、大小上限测试、红线过滤测试），再做最小修复。TD-41 用 `systematic-debugging` 复现根因。
5. ⑤ 运行上述测试命令，记录输出。
6. ⑥ 多维交叉审核：正确性 / 数据安全 / 测试质量 / 回归风险 / 文档一致性。
7. ⑦ 更新 `docs/08-开发进度.md`：追加 V37 记录，说明本切片修复 TD-40/TD-41/P2-001~P2-004。标题后追加修订历史。
8. ⑧ 只提交本切片文件，commit message 使用中文，默认不 push。

## 共享契约约束

- `quantrec/data/repository.py` 是共享文件，本切片独占修改，不与其他切片并行。
- `quantrec/api/routes/blogger.py` 是共享文件，本切片独占修改。
- `tests/unit/test_blogger_api.py` 是共享测试文件，本切片独占修改。
- 不得修改 `quantrec/data/schema.py`（属上一切片已关闭范围）。
- 不得修改 `quantrec/core/` 任何文件。

## 完成回报要求

执行 Agent 完成后必须向主控 Agent 回报：

1. commit hash 或明确说明尚未提交；
2. TD-40 fixture 修复方案及理由；
3. TD-41 根因（systematic-debugging 结论）和修复；
4. P2-002 count 方法列表；
5. P2-001 响应大小上限值；
6. P2-003 复审模型选择（A/B）及理由；
7. P2-004 外键启用和测试覆盖；
8. 实际修改文件列表；
9. 退出条件逐项结果（9 项）；
10. 实际运行命令和输出摘要；
11. 未关闭问题、回滚方式。

主控 Agent 将独立运行测试复验，不接受仅凭执行 Agent 报告判定通过。

## 硬停条件

- 如发现 TD-41 根因涉及 `blogger.py` 端点业务逻辑不可逆改动，停止并报告主控。
- 如发现 P2-003 复审模型选择会导致已有 review 数据丢失，停止并报告主控。
- 如发现 P2-004 启用外键后已有孤儿数据导致迁移失败，停止并报告主控（需先清理孤儿数据）。
