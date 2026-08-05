# 派发任务：M8a-hotfix-import-baseline

修订历史:

- V1 (2026-07-14): 主控 Agent 派发，修复 P0-001 API 应用导入阻断，恢复测试收集基线。

## 切片元数据

| 字段 | 值 |
|---|---|
| 切片 ID | `M8a-hotfix-import-baseline` |
| 优先级 | P0（阻断所有 API/Web 测试收集） |
| 主工作流 | `codex-engineering-workflows` → `references/code-review-bugfix.md` |
| 派发时间 | 2026-07-14 |
| 派发方 | 主控 Agent |
| 基线审计报告 | [2026-07-14-m8a-baseline-audit.md](../../superpowers/reviews/2026-07-14-m8a-baseline-audit.md) |

## 目标

恢复 API 应用导入和测试收集。`from quantrec.api.app import create_app` 必须成功，11 个因收集阶段 `ModuleNotFoundError` 中断的测试模块必须能被收集。

## 问题根因（已由主控 Agent 复现确认）

- [quantrec/api/app.py](../../../quantrec/api/app.py) 第 20 行：`from quantrec.api.routes.blogger import router as blogger_router`
- [quantrec/api/routes/blogger.py](../../../quantrec/api/routes/blogger.py) 第 13 行：`from quantrec.api.schemas.blogger import (...)`
- 事实：`quantrec/api/` 目录下只有 `schemas.py`（文件），没有 `schemas/`（包目录）。Python 把 `schemas` 解析为模块，无法再 `schemas.blogger` 子模块导入。
- 对比：其他 6 个路由（push/agents/recommendations/data/system/analysis）均使用 `from quantrec.api.schemas import (...)`，只有 `blogger.py` 错误地把 `schemas` 当包。
- 复现命令：`.\.venv\Scripts\python -c "from quantrec.api.app import create_app"` → 退出码 1，`ModuleNotFoundError: No module named 'quantrec.api.schemas.blogger'; 'quantrec.api.schemas' is not a package`

## 必须处理

1. 统一 `quantrec.api.schemas` 拓扑。两个可选方案（执行 Agent 选其一，需在计划中说明理由）：
   - **方案 A（推荐，最小改动）**：将博主 Schema 定义（`SourceCreate`/`SourceUpdate`/`SourceResponse`/`SourceListResponse`/`PostManualCreate`/`PostResponse`/`PostListResponse`/`ClaimResponse`/`ClaimListResponse`/`ClaimHumanReview`/`ReviewResponse`/`ReviewListResponse`/`FetchResponse`/`AdoptResponse`）放入现有 `quantrec/api/schemas.py`，并把 `blogger.py` 的 import 改为 `from quantrec.api.schemas import (...)`，与其他 6 个路由一致。
   - **方案 B**：将 `schemas.py` 升级为 `schemas/` 包：新建 `quantrec/api/schemas/__init__.py`（re-export 原 `schemas.py` 全部公共符号，保证其他 6 个路由 `from quantrec.api.schemas import (...)` 不被破坏）、`quantrec/api/schemas/blogger.py`（博主 Schema）、`quantrec/api/schemas/common.py` 或保留原内容拆分。删除原 `schemas.py` 文件。
2. 补充 `from quantrec.api.app import create_app` 的回归测试（如 `tests/unit/test_app_import.py` 或扩展 `tests/unit/test_api_app.py`），断言 `create_app` 可调用且返回 FastAPI 实例。

## 非目标（禁止触碰）

- 不修改 `quantrec/data/repository.py`、`quantrec/data/schema.py`（migration）、`quantrec/core/` 任何文件。
- 不修复 P1-001（`test_schema_v10.py` 断言 `== 10`）—— 属下一个切片 `M8a-schema-migration-safety`。
- 不修复 P1-002（V11 破坏性迁移）—— 属下一个切片。
- 不重构博主路由业务逻辑（`blogger.py` 的端点实现、`blogger_crawler.py`、`claim_extractor.py`、`adversarial_service.py` 保持不动）。
- 不修改 `tests/conftest.py`（除非回归测试需要，且只追加不改现有 fixture）。
- 不清理无关的 ruff 警告或格式化无关文件。
- 不引入临时 import fallback（如 `try/except ImportError`）。

## 允许修改文件

| 文件 | 改动类型 |
|---|---|
| `quantrec/api/schemas.py` | 方案 A：追加博主 Schema 定义 |
| `quantrec/api/schemas/__init__.py`（新建） | 方案 B：re-export 公共符号 |
| `quantrec/api/schemas/blogger.py`（新建） | 方案 B：博主 Schema 定义 |
| `quantrec/api/routes/blogger.py` | 仅 import 行调整（方案 A），或不变（方案 B） |
| `tests/unit/test_api_app.py` 或 `tests/unit/test_app_import.py`（新建） | 回归测试 |

## 退出条件（逐项必须满足）

1. `.\.venv\Scripts\python -c "from quantrec.api.app import create_app; print('app import passed')"` 退出码 0，输出 `app import passed`。
2. `.\.venv\Scripts\python -m pytest tests/unit -q --co` 收集阶段零 error（所有测试模块能被收集，包括此前中断的 11 个）。
3. `.\.venv\Scripts\python -m pytest tests/unit/test_api_app.py tests/unit/test_api_system.py tests/unit/test_web_static.py tests/unit/test_blogger_api.py -v` 全部通过。
4. 新增的 `create_app` 回归测试存在且通过。
5. 未引入临时 import fallback（代码审查确认无 `try/except ImportError`）。
6. 其他 6 个路由文件（push/agents/recommendations/data/system/analysis）的 import 行未被修改（方案 A）或行为等价（方案 B 的 `__init__.py` re-export）。

## 测试命令（执行 Agent 必须运行并记录输出）

```powershell
# 1. 应用导入（必须退出码 0）
.\.venv\Scripts\python -c "from quantrec.api.app import create_app; print('app import passed')"

# 2. 收集阶段零 error
.\.venv\Scripts\python -m pytest tests/unit -q --co

# 3. 受影响测试全部通过
.\.venv\Scripts\python -m pytest tests/unit/test_api_app.py tests/unit/test_api_system.py tests/unit/test_web_static.py tests/unit/test_blogger_api.py -v

# 4. 语法检查
.\.venv\Scripts\python -m compileall -q quantrec/api tests/unit
```

## 执行 Agent 内环 ①→⑧

1. ① 清理并分类脏工作区：记录当前 11 modified + 19 untracked 状态，不删除他人修改。基线 pytest 退出码 2（11 collection errors）已记录。
2. ② 使用 `writing-plans` 写本切片计划：说明选方案 A 还是 B、理由、改动文件清单、测试用例设计。
3. ③ 计划经至少三种视角只读审核：需求正确性 / 模块拓扑一致性 / 文档一致性。
4. ④ TDD：先写失败回归测试（`from quantrec.api.app import create_app` 断言），再做最小修复。
5. ⑤ 运行上述测试命令，记录输出。
6. ⑥ 多维交叉审核：正确性 / 架构依赖 / 测试质量 / 安全（无 import fallback）/ 文档一致性。
7. ⑦ 更新 `docs/08-开发进度.md`（仅记录本切片状态，不修改测试基线数字直到全量通过）、`.memory/memory.json`（如需）。
8. ⑧ 只提交本切片文件，commit message 使用中文，默认不 push。

## 共享契约约束

- `quantrec/api/schemas.py` 或 `quantrec/api/schemas/` 是共享文件，本切片独占修改，不与其他切片并行。
- `tests/unit/test_api_app.py` 是共享测试文件，本切片独占修改。
- 不得修改 `quantrec/data/schema.py`（属 `M8a-schema-migration-safety` 切片范围）。

## 完成回报要求

执行 Agent 完成后必须向主控 Agent 回报：

1. commit hash 或明确说明尚未提交；
2. 实际修改文件列表（含新建文件）；
3. 退出条件逐项结果（6 项）；
4. 实际运行命令和输出摘要；
5. 未关闭问题、回滚方式和数据风险；
6. 选用的方案（A 或 B）及理由。

主控 Agent 将独立运行测试复验，不接受仅凭执行 Agent 报告判定通过。
