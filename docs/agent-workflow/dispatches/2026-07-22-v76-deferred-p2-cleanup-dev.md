# V76 切片 Agent 提示词：V76 外环审核遗留 P2 defer 合并清理

> 切片 ID：`V76-deferred-p2-cleanup`
> 输出日期：2026-07-22
> 基线：V76-外环审核（commit `7c2aa37`，1831 passed / 7 deselected / SCHEMA_VERSION=19）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`（V76-外环审核 同步后）
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V76-deferred-p2-cleanup`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/refactor-simplify.md`（代码重构与精简，保持外部可观察行为不变）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V76 真源指针）
- `docs/02-架构.md`（V38）§6.2 Repository + D-2 日期列归一化策略（参考 V75 P2 债务合并模式）
- `.memory/memory.json`（`open_td` 含 TD-8/TD-20/TD-29/TD-44，本切片关闭 TD-29；其余 TD-8/TD-20/TD-44 保持开放）
- `quantrec/api/routes/agents.py`（L347 局部导入，P2-1 修复主体）
- `quantrec/web/static/index.html`（L1884 注释过时，P2-2 修复主体）
- `quantrec/data/capital_flow_provider.py`（L146 北向单位转换，TD-29 评估主体）
- `quantrec/core/capital_factors.py`（北向资金趋势信号，TD-29 影响评估）
- `tests/unit/test_api_agents.py` / `tests/unit/test_capital_flow.py`（如有，回归测试基线）
- `docs/superpowers/plans/2026-07-22-v76-deferred-p2-cleanup.md`（V76 计划文档，待 ② 输出）

## 切片范围

### V76：V76 外环审核遗留 P2 defer 合并清理

**问题**：V76 外环审核发现 3 个 P2 defer 未修复（routes/agents.py 局部导入 / web setInterval 注释过时 / TD-29 北向单位转换均值猜脆弱），合并为一个切片清理（参考 V75-td33-td34-td39-p2-debt-cleanup 模式）。

**3 个 P2 债务明细**：

### P2-1：routes/agents.py:347 局部导入移顶层

- **问题**：`quantrec/api/routes/agents.py` L347 `from quantrec.agents.providers import PROVIDER_MAP` 是函数内局部导入，不符合 PEP 8 风格。V75 TD-34 已将 engine.py 同类局部导入移顶层，本切片对 routes/agents.py 同样处理。
- **修复**：将 L347 `from quantrec.agents.providers import PROVIDER_MAP` 移到模块顶层 import 区。Grep 确认 `quantrec/agents/providers/__init__.py` 不 import `quantrec.api.routes.agents`，无循环依赖。L351 `from quantrec.agents.providers.ollama import _validate_base_url` 是条件导入（仅 ollama 分支用），保留局部导入并标注 `# noqa: PLC0415 conditional import` 注释说明。
- **影响**：纯风格重构，外部可观察行为不变
- **新增测试**：0（纯重构，依赖现有测试回归）

### P2-2：web/static/index.html:1884 setInterval 注释过时

- **问题**：`quantrec/web/static/index.html` L1884 注释 `// 注意：这里不能用 await，因为 setInterval 回调需要处理 Promise` 过时。实际 `checkSystemReady()` 通过 `startPolling(2000, checkSystemReady)` 调用（L1876/L1909/L2513/L2539），`startPolling` 内部使用 `setTimeout` 递归（L1776/L1782/L1786/L1789），不是 `setInterval`。
- **修复**：将 L1884 注释改为 `// 注意：这里不能用 await，因为 startPolling 回调（setTimeout 递归）需要处理 Promise`。仅改注释文本，不改 JS 逻辑。
- **影响**：纯文档修复，JS 行为不变
- **新增测试**：0（纯注释修改，依赖现有静态结构测试 `test_index_html_static_structure` 回归）
- **红线提示**：本次仅改注释文本，不改任何 JS 逻辑/HTML 结构/CSS 样式，不触发"不改前端"红线

### P2-3 / TD-29：北向单位转换均值猜脆弱 - 评估并决策关闭

- **问题**：`quantrec/data/capital_flow_provider.py` L146 `df["north_net"] = df["north_net"] * 1e8 if (df["north_net"].abs().mean() < 1e4) else df["north_net"] * 10000.0` 使用均值猜单位（< 1e4 视为元，乘 1e8 转亿元；否则视为万元，乘 10000 转元），逻辑脆弱。`.memory/memory.json` TD-29 notes 标注"M7b已切换stock_zh_a_spot_em真实接口，可延后或废弃"。
- **修复**：本切片**评估并决策关闭**，不改代码。在 ③ 三路对抗审核中由 subagent A 评估：
  - 选项 A（保留+加注释）：查 akshare `stock_hsgt_north_net_flow_in` 文档确认返回单位（元/万元/亿元），加注释说明单位约定，保留均值猜作为兜底
  - 选项 B（加断言）：明确字段单位断言，若单位不符合预期则抛 ValueError 提示数据源变更
  - 选项 C（废弃 TD-29）：若北向数据已不依赖此路径（M7b 切真实接口后北向数据来源已切换），标记 TD-29 废弃
- **决策原则**：优先选 C（废弃），其次 A（加注释）；不选 B（加断言可能阻塞运行时数据刷新）
- **影响**：纯文档决策，不改代码；若选 A 则仅加注释不改逻辑
- **新增测试**：0（纯决策，依赖现有 `test_capital_flow.py` 回归）

### 退出门禁

- **全量测试**：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → 预期 1792 passed（V75 1784 保持不变）/ 7 deselected 不变 / 0 failed / 0 error
- **单独跑 alerts 测试**：`.\.venv\Scripts\python -m pytest tests/unit/test_alerts.py -q --tb=no -W ignore --junitxml=pytest_alerts.xml` → 预期 39 passed（合计 1831，避免 loguru PermissionError）
- **SCHEMA_VERSION=19 不变**（本切片不改 schema）
- **真机三重门全 PASS**：API 200 9 端点 / CORS 严格白名单 / HTML 静态结构 7 元素
- **API 功能验证**：GET /api/system/status 200 + GET /api/recommendations/today 200（验证 routes/agents.py 导入重构后系统正常）
- **Chrome DevTools UI 验证**：仪表盘正常加载 + checkSystemReady 轮询正常工作 + 控制台无应用 JS 错误

## 改动清单

### V76 预计改动（2 文件，约 5 insertions / 3 deletions）

- **`quantrec/api/routes/agents.py`**：L347 `from quantrec.agents.providers import PROVIDER_MAP` 移到模块顶层 import 区；L351 保留局部导入并加 `# noqa: PLC0415 conditional import` 注释（约 3 insertions / 1 deletion）
- **`quantrec/web/static/index.html`**：L1884 注释文本更新 `setInterval 回调` → `startPolling 回调（setTimeout 递归）`（约 1 insertion / 1 deletion）
- **TD-29 决策**：纯文档关闭，在 `docs/superpowers/plans/2026-07-22-v76-deferred-p2-cleanup.md` 记录决策依据；若选 A 加注释则 `quantrec/data/capital_flow_provider.py` L146 上方加 1 行注释说明 akshare 单位约定

## 红线

- **不升级 SCHEMA_VERSION**（保持 19）
- **不改 schema 迁移逻辑**
- **不改 API 响应契约**（routes/agents.py 仅改导入位置，端点行为不变）
- **不改前端 JS 逻辑/HTML 结构/CSS 样式**（仅改 index.html L1884 注释文本）
- **不改 Repository 类签名**
- **不改 core 层**（仅 api/web/data 层）
- **DB 写入走 Repository 公共方法**
- **HTTPException 脱敏**
- **CORS 严格白名单**

## 内环步骤（agent-workflow PHASE-WORKFLOW §8）

### ① 清理工作区

- 确认基线 `git log --oneline -5` 最新为 `7c2aa37 V76-外环审核`
- 确认 `git status` 无残留改动
- 运行基线测试 `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → 预期 1792 passed
- 单独跑 alerts 测试 `.\.venv\Scripts\python -m pytest tests/unit/test_alerts.py -q --tb=no -W ignore --junitxml=pytest_alerts.xml` → 预期 39 passed（合计 1831，避免 loguru PermissionError）
- 确认 SCHEMA_VERSION=19

### ② writing-plans（计划文档）

- 输出 `docs/superpowers/plans/2026-07-22-v76-deferred-p2-cleanup.md` 计划文档
- 包含：3 个 P2 明细/改动清单/红线/退出门禁/3 路对抗审核计划
- TD-29 决策依据记录在计划文档（含 akshare 单位约定调研结论）

### ③ 计划审核（3 路并行对抗审核）

- **subagent A（架构+代码正确性）**：审计 routes/agents.py 导入循环依赖分析（Grep 确认 providers 不 import routes）+TD-29 单位转换现状评估（akshare 文档查证）+capital_flow_provider.py L146 是否需改
- **subagent B（测试+边界）**：审计 routes/agents.py 导入重构后 test_api_agents.py 回归覆盖+index.html 静态结构测试覆盖+TD-29 关闭后 test_capital_flow.py 回归
- **subagent C（文档+契约）**：审计 02-架构.md 同步+08-开发进度.md 同步+OVERLAY 同步+TD-29 决策记录+API 契约不变

### ④ TDD（先写测试，再实现）

- 本切片纯重构+注释+决策，无新增测试（依赖现有测试回归）
- 若 subagent B 建议补 routes/agents.py 导入顶层化的契约测试（如 `test_agents_module_imports_at_top_level`），可追加 1-2 测试

### ⑤ 测试（全量回归）

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → 预期 ≥1792 passed
- 单独跑 alerts 测试 → 预期 39 passed
- 合计 ≥1831 passed（与基线一致，无新增测试则数量不变）

### ⑥ 对抗审核（3 路并行）

- 修复审核发现的 P0/P1
- 验证红线全过
- TD-29 决策最终确认（A/B/C 三选一，记录决策依据）

### ⑦ 文档同步

- `docs/02-架构.md`：§6.2 追加 V76 段（关闭 TD-29；P2-1/P2-2 defer 清理）+版本号 V38→V39
- `docs/08-开发进度.md`：版本表追加 V76 行+当前基线 V75→V76/架构 V38→V39
- `docs/PROJECT-AGENT-OVERLAY.md`：§2 真源指针 02 V38→V39/08 V75→V76+§4 当前基线 V75→V76+§5 阶段顺序追加 V76+§6 阶段顺序表追加 V76+§7 关闭 TD-29（从 open_td 移到 closed_td）
- `.memory/memory.json`：current_slice→V76-deferred-p2-cleanup/completed_slices 追加 V76/open_td 移除 TD-29/closed_td 追加 TD-29/td_notes TD-29 更新为"已废弃 V76"+test_baseline last_run 更新

### ⑧ commit

- `git add` 改动文件（排除 server_*.log / .codegraph/ / .memory/）
- `git commit -m "V76-deferred-p2-cleanup: ..."`（中文 message，参考 V75 commit 格式）
- **不 push**（用户未要求）

## 真机测试要求（用户明确要求）

开发完成后**必须**执行真机测试，验证三方面：

### 1. 真机三重门（必跑）

- 启动服务 `start.bat` 或 `.\.venv\Scripts\python -m uvicorn quantrec.web.app:app --host 127.0.0.1 --port 8000`
- 运行 `.\.venv\Scripts\python scripts/device_qa_check.py`
- 预期：API 200 9 端点 / CORS 严格白名单 / HTML 静态结构 7 元素 全 PASS
- schema_version=19 / db_healthy=True

### 2. API 功能验证（必跑）

- GET /api/system/status 200（验证 routes/agents.py 导入重构后系统正常）
- GET /api/recommendations/today 200（验证策略引擎正常）
- GET /api/agents/providers 200（验证 Provider 配置接口正常，导入重构无副作用）
- 若 TD-29 选 A 加注释：GET /api/risks/summary 200（验证北向资金数据正常）

### 3. Chrome DevTools UI 验证（必跑）

- 打开 <http://127.0.0.1:8000/>
- 验证仪表盘正常加载
- 验证 checkSystemReady 轮询正常工作（状态栏显示"就绪"）
- 打开 Chrome DevTools Console，确认无应用 JS 错误（仅允许 loguru PermissionError 等无关警告）
- 验证 L1884 注释修改后 JS 逻辑无变化（checkSystemReady 函数行为不变）

### 4. 真机测试报告

- 输出 `docs/superpowers/reviews/2026-07-22-v76-deferred-p2-cleanup-device-qa.md` 真机测试报告
- 包含：三重门结果/API 功能验证结果/Chrome DevTools UI 验证结果/截图（如有）
- 任一门禁失败则立即修复并重测，不得跳过

## V77 后续切片候选（参考）

- M8b 博主 ASR 功能切片
- V67~V74 补 device-qa 报告（纯文档补全）
- TD-8 / TD-20 / TD-44 剩余开放债务（需盘查具体内容后决定优先级）
- data/refresh.py 覆盖率补测（TD-44 P3，当前 31%）
