# 派发任务：M8a-schema-migration-safety

修订历史:

- V1 (2026-07-14): 主控 Agent 派发，修复 P1-001（V10/V11 测试契约不一致）和 P1-002（V11 破坏性迁移），让 Schema 迁移契约可验证且不静默丢数据。

## 切片元数据

| 字段 | 值 |
|---|---|
| 切片 ID | `M8a-schema-migration-safety` |
| 优先级 | P1（P0-001 已在上一切片关闭，本切片处理 P1 阻断） |
| 主工作流 | `codex-engineering-workflows` → `references/code-review-bugfix.md` |
| 派发时间 | 2026-07-14 |
| 派发方 | 主控 Agent |
| 前置切片 | `M8a-hotfix-import-baseline`（已 PASS，commit `2765563`） |
| 基线审计报告 | [2026-07-14-m8a-baseline-audit.md](../../superpowers/reviews/2026-07-14-m8a-baseline-audit.md) |
| 上切片验收报告 | [2026-07-14-m8a-hotfix-import-baseline-acceptance.md](../../superpowers/reviews/2026-07-14-m8a-hotfix-import-baseline-acceptance.md) |

## 目标

让 V10/V11 迁移契约可验证且不静默丢数据。两个子目标：

1. **P1-001**：修复 `test_schema_v10.py` 与 V11 版本契约不一致。
2. **P1-002**：为旧数据库含已有博主数据的场景补迁移测试；禁止无条件删除已有业务数据；如确需破坏性升级，必须先检测并硬停。

## 问题根因（已由主控 Agent 复现确认）

### P1-001 V10 测试与 V11 实现不一致

- [quantrec/data/schema.py](../../../quantrec/data/schema.py#L13) 第 13 行：`SCHEMA_VERSION = 11`
- [tests/unit/test_schema_v10.py](../../../tests/unit/test_schema_v10.py#L7-L8) 第 7-8 行：`assert SCHEMA_VERSION == 10`
- [tests/unit/test_schema_v11.py](../../../tests/unit/test_schema_v11.py#L7-L8) 第 7-8 行：`assert SCHEMA_VERSION == 11`
- 冲突：`test_schema_v10.py::test_schema_version_is_10` 必然失败，当前测试基线不可信。

### P1-002 V11 迁移无条件 DROP TABLE

- [quantrec/data/schema.py](../../../quantrec/data/schema.py) V11 migration 执行四个 `DROP TABLE IF EXISTS`，删除旧的 `source_registry`/`source_posts`/`extracted_claims`/`adversarial_reviews`。
- 影响：已有本地数据库升级时会丢失信息源、文章、观点和审查记录；迁移不可回滚。
- `docs/19` §3 P1-002 记录仍然成立，未修复。

## 必须处理

### 1. P1-001：V10 测试契约修正

- `test_schema_v10.py::test_schema_version_is_10` 的版本断言与当前生产代码 `SCHEMA_VERSION = 11` 冲突。
- **推荐方案**：保留 V10 迁移行为测试（`test_v10_adds_source_ref_and_page_columns`/`test_v10_idempotent`/`test_v10_applied_recorded`/`test_v10_insert_chunk_with_source_ref_and_page`/`test_v10_insert_chunk_without_source_ref_defaults_null` 这 5 个测试验证的是 V10 迁移的行为，仍然有效），但把 `test_schema_version_is_10` 改为验证"V10 迁移已被应用且 schema_migrations 表有 version=10 记录"，而不是断言当前 `SCHEMA_VERSION == 10`。或者直接删除 `test_schema_version_is_10`（因为 `test_schema_v11.py::test_schema_version_is_11` 已经覆盖了当前版本断言）。
- 执行 Agent 需在计划中说明选择方案及理由。
- **不删除 V10 迁移行为测试**——这些测试验证 V10 migration 函数的正确性，是回归保护。

### 2. P1-002：V11 迁移安全性

- 当前 V11 migration 无条件 `DROP TABLE IF EXISTS` 会静默删除已有博主数据。
- **必须处理**：
  - 为旧数据库含已有博主数据（`source_registry`/`source_posts`/`extracted_claims`/`adversarial_reviews` 有行）的场景补迁移测试，验证迁移后关键行数、字段和关联关系保持。
  - 禁止无条件删除已有业务数据。
  - 如 V11 迁移确实需要重建表结构（例如列定义不兼容），必须采用以下策略之一：
    - **策略 A（推荐，保留数据）**：用 `ALTER TABLE` / `CREATE TABLE new + INSERT SELECT + DROP old + RENAME` 模式保留数据，迁移后校验行数和关键字段。
    - **策略 B（硬停）**：迁移开始前检测旧表是否有数据，若有则抛出异常硬停，等待用户明确授权（提示用户手动备份后再升级）。
  - 执行 Agent 需在计划中说明选择策略及理由。
- **新增 V10→V11 迁移路径测试**：构造一个已应用 V10 的数据库（含 knowledge_chunks 数据 + 可能的旧博主数据），执行 V11 迁移，验证：
  - V10 的 knowledge_chunks 数据完整保留（行数、source_ref、page 字段）。
  - V11 新表（source_registry/source_posts/extracted_claims/adversarial_reviews）结构正确。
  - 若采用策略 A：旧博主数据行数和关键字段保持。
  - 若采用策略 B：旧表有数据时迁移抛异常，原库不被破坏。
- **失败迁移不破坏原数据**：迁移中途失败时，原数据库应保持迁移前状态（或事务回滚）。

## 非目标（禁止触碰）

- 不修复 TD-40（test_blogger_api.py fixture DB 污染）—— 属 `M8a-review-integrity` 切片。
- 不修复 TD-41（claim_extractor.py 红线过滤）—— 属 `M8a-review-integrity` 切片。
- 不修复 P1-003（docs/08 与 memory.json 基线数字）—— 属 `docs-baseline-sync` 切片。
- 不修复 P1-004（README/03/OVERLAY 漂移）—— 属 `docs-baseline-sync` 切片。
- 不修改 `quantrec/api/` 任何文件（Schema 导入已在上一切片修复）。
- 不修改 `quantrec/core/` 任何文件。
- 不修改 `quantrec/data/repository.py`（除非 V11 迁移策略需要新增 Repository 方法，且仅限迁移相关）。
- 不修改博主路由业务逻辑、blogger_crawler.py、claim_extractor.py、adversarial_service.py。
- 不清理无关的 ruff 警告或格式化无关文件。

## 允许修改文件

| 文件 | 改动类型 |
|---|---|
| `quantrec/data/schema.py` | V11 migration 函数改造（策略 A 保留数据 / 策略 B 硬停检测） |
| `tests/unit/test_schema_v10.py` | 修正 `test_schema_version_is_10` 断言或删除 |
| `tests/unit/test_schema_v11.py` | 新增 V10→V11 迁移路径测试、旧数据保留测试或硬停测试 |
| `tests/unit/test_schema_v9.py` | 如有连带影响可调整（仅限必要） |
| `docs/08-开发进度.md` | 追加 V36 记录（仅本切片状态，不修改测试基线数字） |

## 退出条件（逐项必须满足）

1. `test_schema_v10.py` 全部通过（`test_schema_version_is_10` 已修正或删除，V10 迁移行为测试保留且通过）。
2. `test_schema_v11.py` 全部通过（含新增的 V10→V11 迁移路径测试）。
3. V11 迁移不无条件 DROP TABLE；采用策略 A 或策略 B，且有测试覆盖。
4. 旧数据迁移测试通过（策略 A：行数/字段/关联保持；策略 B：硬停 + 原库不破坏）。
5. `.\.venv\Scripts\python -m pytest tests/unit -q --co` 收集阶段零 error。
6. `.\.venv\Scripts\python -m pytest tests/unit/test_schema_v10.py tests/unit/test_schema_v11.py tests/unit/test_schema_v9.py -v` 全部通过。
7. 全量 `pytest tests/unit -q` 除 TD-40/TD-41（test_blogger_api.py 的 3 个失败）外无新增失败。
8. 未引入 `try/except ImportError` fallback。

## 测试命令（执行 Agent 必须运行并记录输出）

```powershell
# 1. Schema 测试全部通过
.\.venv\Scripts\python -m pytest tests/unit/test_schema_v10.py tests/unit/test_schema_v11.py tests/unit/test_schema_v9.py -v

# 2. 收集阶段零 error
.\.venv\Scripts\python -m pytest tests/unit -q --co

# 3. 全量测试（除 TD-40/TD-41 外无新增失败）
.\.venv\Scripts\python -m pytest tests/unit -q 2>&1 | Select-Object -Last 30

# 4. 语法检查
.\.venv\Scripts\python -m compileall -q quantrec/data tests/unit
```

## 执行 Agent 内环 ①→⑧

1. ① 清理工作区并记录基线：运行 `git status --short`、`pytest tests/unit/test_schema_v10.py tests/unit/test_schema_v11.py -v`，记录 P1-001 失败状态。
2. ② 使用 `writing-plans` 写本切片计划：说明 P1-001 修正方案、P1-002 迁移策略（A 或 B）、改动文件清单、测试用例设计。
3. ③ 计划经至少三种视角只读审核：需求正确性 / 迁移安全性 / 文档一致性。
4. ④ TDD：先写失败测试（V10→V11 迁移路径测试、旧数据保留测试），再做最小修复。
5. ⑤ 运行上述测试命令，记录输出。
6. ⑥ 多维交叉审核：正确性 / 数据安全 / 测试质量 / 回归风险 / 文档一致性。
7. ⑦ 更新 `docs/08-开发进度.md`：追加 V36 记录，说明本切片修复 P1-001/P1-002。不修改测试基线数字（等全量通过后统一更新）。标题后追加修订历史。
8. ⑧ 只提交本切片文件，commit message 使用中文，默认不 push。

## 共享契约约束

- `quantrec/data/schema.py` 是共享文件，本切片独占修改，不与其他切片并行。
- `tests/unit/test_schema_*.py` 是共享测试文件，本切片独占修改。
- 不得修改 `quantrec/api/`（属上一切片已关闭范围）。
- 不得修改 `quantrec/data/repository.py`（除非 V11 迁移策略必需，且仅限迁移相关方法）。

## 完成回报要求

执行 Agent 完成后必须向主控 Agent 回报：

1. commit hash 或明确说明尚未提交；
2. P1-001 修正方案（修正断言 or 删除测试）及理由；
3. P1-002 迁移策略（A 保留数据 or B 硬停）及理由；
4. 实际修改文件列表；
5. 退出条件逐项结果（8 项）；
6. 实际运行命令和输出摘要；
7. 未关闭问题、回滚方式和数据风险。

主控 Agent 将独立运行测试复验，不接受仅凭执行 Agent 报告判定通过。

## 硬停条件

- 如发现 V11 迁移策略选择会导致已有用户数据不可逆丢失，且无法用策略 A 或 B 覆盖，停止并报告主控。
- 如发现 V10→V11 迁移路径存在不可调和的 schema 不兼容（例如列类型冲突），停止并报告主控。
