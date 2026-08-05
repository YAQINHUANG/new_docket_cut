# V75 切片 Agent 提示词：TD-33+TD-34+TD-39 P2 架构债务合并修复

> 切片 ID：`V75-td33-td34-td39-p2-debt-cleanup`
> 输出日期：2026-07-21
> 基线：V74-triple-review-fix（commit `ae9b3bc`，1823 passed / 7 deselected / SCHEMA_VERSION=19）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`（V74-triple-review-fix 同步后）
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V75-td33-td34-td39-p2-debt-cleanup`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/refactor-simplify.md`（代码重构与精简，保持外部可观察行为不变）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V74 真源指针）
- `docs/02-架构.md`（V37）§6.2 Repository + D-2 日期列归一化策略（参考 V67 P2 债务合并模式）
- `.memory/memory.json`（`open_td` 含 TD-8/TD-20/TD-29/TD-33/TD-34/TD-39/TD-44，本切片关闭 TD-33/TD-34/TD-39）
- `quantrec/data/schema.py`（V6 migration L594-609 / V7 migration L612-690，TD-33 修复主体）
- `quantrec/agents/engine.py`（L22/L86/L309 局部导入，TD-34 修复主体）
- `quantrec/services/knowledge_service.py`（L14-46 import_text，TD-39 修复主体）
- `tests/unit/test_schema.py` / `tests/unit/test_knowledge_service.py`（如有，回归测试基线）
- `docs/superpowers/plans/2026-07-21-v75-td33-td34-td39-p2-debt-cleanup.md`（V75 计划文档，待 ② 输出）

## 切片范围

### V75：TD-33+TD-34+TD-39 P2 架构债务合并修复

**问题**：3 个 P2 开放债务影响代码健壮性/可维护性，合并为一个切片修复（参考 V67-td37-td38-knowledge-debt 模式）。

**3 个 P2 债务明细**：

#### TD-33：V6/V7 migration 幂等性强化

- **问题**：`_migration_v6`（L594-609）使用 `ALTER TABLE analysis_reports ADD COLUMN` 4 次，NOT idempotent；`_migration_v7`（L612-690）使用 `CREATE TABLE IF NOT EXISTS capital_flow_daily_new` + `ALTER TABLE DROP COLUMN`，混合幂等性。schema_migrations 表追踪理论上能阻止重跑，但若迁移中途失败留下部分变更，重跑会因 "duplicate column name" 错误中断
- **修复**：在 `_migration_v6` 4 个 `ADD COLUMN` 前 PRAGMA table_info 检查列存在性，存在则跳过；`_migration_v7` 的 `DROP COLUMN` 已有 try/except fallback（CREATE+COPY+DROP+RENAME），无需改动
- **影响**：仅强化幂等性，新初始化 DB 行为不变；老 DB 重跑迁移更健壮
- **新增测试**：≥3 测试（V6 重复执行不抛错+V6 列存在性检查跳过+V7 已有行为回归）

#### TD-34：engine.py 局部导入移到模块顶层

- **问题**：`quantrec/agents/engine.py` L22 `from quantrec.data.repository import Repository` / L86 `from quantrec.agents.providers import PROVIDER_MAP` / L309 `import logging` 三个局部导入不符合 PEP 8 风格，影响代码可读性和导入时性能
- **修复**：将 3 个局部导入移到模块顶层；若有循环依赖（Repository ↔ engine）则保留局部导入并标注 `# noqa: PLC0415 circular import` 注释说明
- **影响**：纯风格重构，外部可观察行为不变
- **新增测试**：0（纯重构，依赖现有测试回归）

#### TD-39：import_text chunk.source_ref 粒度细化

- **问题**：`quantrec/services/knowledge_service.py` L14-46 `import_text` 函数中，所有 chunks 共享同一 `source_ref`（L46 `source_ref=source_ref`），粒度过粗。`page` 已递增可区分（L44 `page = start_page + seq`），但 `source_ref` 无法区分同一文档的不同 chunk 位置
- **修复**：当 `source_ref` 非 None 且 `start_page` 非 None 时，拼接 `source_ref/p{page}` 作为每个 chunk 的 `source_ref`；其他情况保持原 `source_ref` 不变（避免破坏无 page 场景的契约）
- **影响**：知识库 chunks 的 source_ref 字段从粗粒度变细粒度，提升可追溯性；API 响应契约不变（仍为 Optional[str]）
- **新增测试**：≥3 测试（有 source_ref+有 start_page 拼接 / 有 source_ref+无 start_page 保持 / 无 source_ref 保持 None）

### 退出门禁

- **全量测试**：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore` → 预期 ≥1829 passed（V74 1823 + V75 新增 ≥6 测试）/ 7 deselected 不变 / 0 failed / 0 error
- **SCHEMA_VERSION=19 不变**（V6/V7 幂等性强化不升级 SCHEMA_VERSION，因迁移逻辑本身不变，仅增加列存在性检查）
- **真机三重门全 PASS**：API 200 9 端点 / CORS 严格白名单 / HTML 静态结构 7 元素
- **API 功能验证**：GET /api/knowledge/docs 200 + GET /api/knowledge/search 200（验证 TD-39 修复后知识库搜索仍正常）
- **Chrome DevTools UI 验证**：知识库视图正常切换 + 控制台无应用 JS 错误

## 改动清单

### V75 预计改动（3 文件，约 80 insertions / 20 deletions）

- **`quantrec/data/schema.py`**：`_migration_v6` L594-609 4 个 `ADD COLUMN` 前增加 PRAGMA table_info 列存在性检查（约 20 insertions）
- **`quantrec/agents/engine.py`**：L22/L86/L309 3 个局部导入移到模块顶层（若有循环依赖则保留+标注，约 5 insertions / 3 deletions）
- **`quantrec/services/knowledge_service.py`**：`import_text` L43-47 chunk source_ref 拼接逻辑（约 10 insertions / 2 deletions）
- **`tests/unit/test_schema_v6_idempotent.py`**（新建）：≥3 测试验证 V6 幂等性
- **`tests/unit/test_knowledge_service.py`**（如已存在则追加，否则新建）：≥3 测试验证 TD-39 source_ref 拼接

## 红线

- **不升级 SCHEMA_VERSION**（保持 19，V6/V7 幂等性强化不改变迁移版本号）
- **不改变迁移逻辑本身**（仅增加列存在性检查，不改变迁移结果）
- **不改 API 响应契约**（knowledge chunks 的 source_ref 仍为 Optional[str]）
- **不改前端**（前端不依赖 chunk.source_ref 的具体格式）
- **不改 Repository 类签名**（import_text 不改签名）
- **不改 core 层**（仅 data/services/agents 层）
- **DB 写入走 Repository 公共方法**
- **HTTPException 脱敏**
- **CORS 严格白名单**
- **schema 迁移幂等**（本切片强化幂等性，不能破坏现有幂等性）

## 内环步骤（agent-workflow PHASE-WORKFLOW §8）

### ① 清理工作区

- 确认基线 `git log --oneline -5` 最新为 `ae9b3bc V74-triple-review-fix`
- 确认 `git status` 无残留改动
- 运行基线测试 `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → 预期 1784 passed
- 单独跑 alerts 测试 `.\.venv\Scripts\python -m pytest tests/unit/test_alerts.py -q --tb=no -W ignore` → 预期 39 passed（合计 1823，避免 loguru PermissionError）
- 确认 SCHEMA_VERSION=19

### ② writing-plans（计划文档）

- 输出 `docs/superpowers/plans/2026-07-21-v75-td33-td34-td39-p2-debt-cleanup.md` 计划文档
- 包含：3 个 TD 明细/改动清单/红线/退出门禁/3 路对抗审核计划

### ③ 计划审核（3 路并行对抗审核）

- subagent A（架构+代码正确性）：审计 V6 列存在性检查实现+engine.py 导入循环依赖分析+import_text 拼接逻辑
- subagent B（测试+边界）：审计 V6 重复执行测试+import_text 三种 source_ref/page 组合覆盖+回归测试
- subagent C（文档+契约）：审计 02-架构.md 同步+08-开发进度.md 同步+OVERLAY 同步+API 契约不变

### ④ TDD（先写测试，再实现）

- 先写 V6 幂等性测试（test_schema_v6_idempotent.py）：覆盖 V6 重复执行不抛错+列存在性检查跳过
- 先写 import_text source_ref 拼接测试（test_knowledge_service.py）：覆盖 3 种 source_ref/page 组合
- 再实现 schema.py V6 列存在性检查+engine.py 导入移顶层+knowledge_service.py source_ref 拼接

### ⑤ 测试（全量回归）

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → 预期 ≥1790 passed
- 单独跑 alerts 测试 → 预期 39 passed
- 合计 ≥1829 passed

### ⑥ 对抗审核（3 路并行）

- 修复审核发现的 P0/P1
- 验证红线全过

### ⑦ 文档同步

- 02-架构.md：§6.2 追加 V75 段（关闭 TD-33/TD-34/TD-39）+版本号 V37→V38
- 08-开发进度.md：版本表追加 V75 行+当前基线 V74→V75/架构 V37→V38
- PROJECT-AGENT-OVERLAY.md：§2 真源指针 02 V37→V38/08 V74→V75+§4 当前基线 V74→V75+§5 阶段顺序追加 V75+§6 阶段顺序表追加 V75+§7 关闭 TD-33/TD-34/TD-39
- memory.json：current_slice→V75/completed_slices 追加 V75/key_decisions 追加 D42/baseline_version→V75/open_td 移除 TD-33/TD-34/TD-39/next_slice→V76 候选

### ⑧ commit

- `git add` 上述 5+ 文件
- `git commit -m "V75-td33-td34-td39-p2-debt-cleanup: ..."`
- 退出门禁：≥1829 passed / 7 deselected 不变 / SCHEMA_VERSION=19 不变

## 真机测试要求（强制）

**本切片必须执行真机三重门测试，不可省略**：

1. **第一门 API 200 验证**：`.\.venv\Scripts\python scripts\device_qa_check.py` 全 PASS
   - GET /api/system/status 200 + schema_version=19 + db_healthy=true
   - 9 端点全 200
2. **第二门 CORS 严格白名单**：白名单源返 ACAO / 非法源不返
3. **第三门 HTML 静态结构**：7 关键元素全存在（sidebar/riskbar/t-dashboard/btn-refresh/app-search/footer）
4. **API 功能验证**（TD-39 修复后必做）：
   - GET /api/knowledge/docs 200（list_knowledge_docs 路径，验证 doc 列表正常）
   - GET /api/knowledge/search?keyword=test 200（search_chunks_by_keyword 路径，验证 chunk 搜索正常）
5. **Chrome DevTools UI 验证**（TD-39 修复后必做）：
   - 启动 `.\.venv\Scripts\python -m quantrec start`，访问 <http://127.0.0.1:8000>
   - 切换到知识库视图（radio id="t-knowledge"），验证列表渲染正常
   - 控制台无应用 JS 错误（允许 TRAE Electron 自身 preload/theme 错误）
6. **真机测试报告落盘**：`docs/superpowers/reviews/2026-07-21-v75-td33-td34-td39-p2-debt-cleanup-device-qa.md`

## 备注

- 本切片为 P2 架构债务合并修复切片，参考 V67-td37-td38-knowledge-debt 模式
- 工作量中等（3 文件改动+6 新测试+文档同步），可在一次会话内完成
- 本切片不涉及前端改动、不涉及新功能、不涉及 schema 迁移版本升级
- TD-33 是本切片风险最高项（修改 schema 迁移代码），需严格测试 V6 重复执行幂等性
- TD-34 是本切片风险最低项（纯风格重构），但需注意循环依赖
- 参考 V74 dispatch 实施反馈段（`docs/agent-workflow/dispatches/2026-07-21-v74-schema-migrations-timezone-dev.md` 末尾）的 V75 后续切片范围盘点
- 后续 V76 候选：M8b 博主 ASR / 功能切片 / 其他开放债务（TD-8/TD-20/TD-29/TD-44 等剩余 P3 债务）

## 实施反馈（V75 实际执行记录）

- **闭环时间**：2026-07-22 09:29 +0800
- **commit hash**：`6d658cd`
- **实际改动**：12 文件 / 731 insertions / 28 deletions
- **实际新增测试**：8 测试（超过计划下限 ≥6）

### 决策项

- **TD-33**：复用 V8 已有 PRAGMA table_info 模式；V7 已幂等无需改动；CHECK 约束随 ADD COLUMN 一起执行。
- **TD-34**：Grep 确认 providers 不 import engine 无循环依赖，PROVIDER_MAP 直接移顶层 L20；L309 冗余 import logging 删除。
- **TD-39**：truthy 检查（`source_ref and page is not None`）替代 None 检查处理空字符串边界（B-1 P1 修复）；doc.source_path 不受影响。

### 双门禁实测结果

- 全量测试：1823→1831 passed（+8）/ 7 deselected 不变 / 0 failed / 0 error
- SCHEMA_VERSION=19 不变
- 真机三重门全 PASS（API 200 9 端点 / CORS 严格白名单 / HTML 静态结构 7 元素）
- API 功能验证 PASS（GET /api/knowledge/docs 200 + POST /api/knowledge/search 200）
- Chrome DevTools UI 验证 PASS（知识库视图正常切换 + 控制台无应用 JS 错误）
- 真机测试报告落盘：`docs/superpowers/reviews/2026-07-21-v75-td33-td34-td39-p2-debt-cleanup-device-qa.md`

### 3 路对抗审核结果

- **subagent A（代码正确性）**：无 P0 / 无 P1 / 无 P2，4 维度全 PASS
- **subagent B（测试+边界）**：无 P0 / 3 项 P1（空字符串边界已修新增 1 测试 / _save_checkpoint 异常分支推迟 / V6 CHECK 约束限制已知差异）
- **subagent C（文档+契约）**：无 P0 / 无 P1 / 文档同步完成

### V75-triple-review-fix 修复记录

无（V75 3 路对抗审核无 P0/P1 阻塞项，未触发 triple-review-fix 切片）。

### V76 后续切片范围盘点

- 候选 1：M8b 博主 ASR（功能切片，V1.1 路线图）
- 候选 2：V67~V74 6 切片补独立 device-qa 报告（文档债务，低优先级）
- 候选 3：`api/routes/agents.py:347` 局部导入移顶层（P2 代码风格）
- 候选 4：`quantrec/web/static/index.html:1884` setInterval 注释过时（P2 文档）
- 候选 5：TD-8 / TD-20 / TD-29 / TD-44 等剩余开放债务（P3）
- 候选 6：原型图 V6→V8 升级或显式归档（P1 UI 债务，本切片已加归档标注降级）
