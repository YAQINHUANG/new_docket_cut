# V86 切片 Agent 提示词：推送面板测试覆盖增强 + V84-P2-B3 异常路径修复 + TD-8/TD-20 P3 文档化收口

> 切片 ID：`V86-push-panel-test-coverage-and-td-closeout`
> 输出日期：2026-07-25
> 基线：V85（commit `b7d11d1`，2018 passed / SCHEMA_VERSION=19）+ V85 后 3 路并行对抗审核已 commit
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

修订历史:

- V1 (2026-07-25): 初版 dispatch，承接 V85 device_qa §10 V86 候选方向第 2/3/5 项 + V85 后 3 路并行对抗审核 B 路 4 项 P1 测试覆盖增强留 V86+ + V84 外环审核报告中唯一建议 V86 优先处理的 P2 项（V84-P2-B3 异常路径边界）。聚焦测试覆盖增强+异常路径修复+P3 文档化收口，不触及产品决策。

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V86-push-panel-test-coverage-and-td-closeout`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/feature-addition.md`（本切片承接 V85 后留 V86+ 的测试覆盖增强+异常路径修复+P3 文档化收口，含 V85 B 路 4 项 P1 + V84-P2-B3 + TD-8/TD-20）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；`security-and-hardening`；真机 `browser-testing-with-devtools`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V41，§5 阶段顺序+§6 阶段顺序表+§7 开放债务 TD-8/TD-20）
- `docs/01-需求.md` FR-6.1 / FR-6.2 / FR-6.3 / FR-8.8 / FR-18.6
- `docs/16-UI设计规范-V1.md`（V10）§4.1 仪表盘 + §4.18 推送历史页 + §4.19 设置页（推送渠道配置 panel）
- `docs/superpowers/reviews/2026-07-24-v85-push-panel-ui-and-outer-audit-device-qa.md` §10 V86 候选清单
- `docs/superpowers/reviews/2026-07-24-v84-llm-degradation-ui-outer-audit.md` §4.2 V84-P2-B3 清单 + §5.4 风险评估（B3 建议优先处理）
- `docs/superpowers/reviews/2026-07-23-v83-llm-degradation-policy-outer-audit.md` §4 V83 6 项 P1 清单（4 项文档化 P1 可顺带引用）
- `quantrec/web/static/index.html` 推送面板 HTML 结构（V85 已新增 `#dashboard-push-summary` + `#push-channel-cards` + `#push-smtp-ssl`）+ 推送相关 JS（`loadDashboardPushSummary` / `loadPushChannelCards` / `loadPushConfigs` / `btnPushSave` / `btnPushTest` / `loadPushHistory`）
- `quantrec/web/static/index.html` V84 LLM 降级 UI JS（`btnAgent` click handler + `pollAgentSession` + `showAgentAlert`/`hideAgentAlert`/`showAgentDegradedAlert`/`hideAgentDegradedAlert` 4 个辅助函数 + `#agent-alert`/`#agent-degraded-alert` 两个告警容器）
- `tests/unit/test_web_static_arch.py`（HTML 静态结构测试范式，重点参考 V85 `TestPushPanelUiDeviation` 26 测试 + V84 `TestLlmDegradationUi` 16 测试）
- `quantrec/agents/engine.py`（`has_available_llm_provider` 工具函数 V83-P1-1/2 引用）
- `quantrec/api/routes/agents.py`（`submit_analysis` 422 校验 + `_extract_degraded` V83-P1-3/4 引用）
- `quantrec/data/repository.py` track_* 方法（TD-8 文档化对象）
- `quantrec/api/routes/push.py`（GET/PUT `/api/push/config/{channel}` + GET `/api/push/history` + POST `/api/push/test` 契约）

## 切片范围

### 问题（V85 device_qa §10 V86 候选 + V85 后 3 路对抗审核留 V86+ + V84 外环审核 B3 优先项）

#### 问题 A：V84-P2-B3 异常路径边界缺陷（V84 外环报告唯一建议 V86 优先处理项）

V84 切片在 `btnAgent` click handler 的 `catch(e)` 块中仅调用 `showAgentAlert` 显示错误，**未调用 `hideAgentDegradedAlert`** 清理前次会话可能残留的降级告警。当用户连续触发 btnAgent 异常路径（如先触发 LLM 降级会话显示「LLM 降级运行中」告警，再触发 5xx 异常），前次会话的降级告警会残留显示，造成 UI 状态混乱。

**代码引用**：[index.html btnAgent catch 块](file:///{local-dir}/ai/make_money/quantrec/web/static/index.html)（V84 commit 4707e02 新增，`btnAgent` click handler 的 `catch(e)` 块）

**影响**：异常路径下 UI 状态不一致（降级告警残留），用户体验问题，非功能缺陷。

#### 问题 B：V85 B 路 4 项 P1 测试覆盖增强（V85 后 3 路对抗审核留 V86+）

V85 切片闭环时 3 路并行对抗审核 B 路（测试覆盖/JS 行为）发现 4 项 P1 测试覆盖不足，留 V86+：

- **B-P1-1**：渠道 enabled 三态测试（true/false/missing）—— `loadPushConfigs` 处理 `enabled` 字段三态行为未覆盖
- **B-P1-2**：null 防御测试 —— `loadPushConfigs` 在配置字段缺失（null/undefined）时不抛错的行为未覆盖
- **B-P1-3**：Telegram 无条件渲染断言 —— Telegram 渠道卡片恒 ⏸ 延后状态的断言未覆盖（V85 已实现但未单测锁定）
- **B-P1-4**：card-badge/last 8 id 存在性测试 —— 4 张渠道状态卡片各有 `.push-channel-card-badge` + 最后 8 id 字符的 DOM 存在性未覆盖

#### 问题 C：TD-8 + TD-20 P3 债务文档化收口（V85 device_qa §10 第 3 项）

- **TD-8 P3**：`track_*` 退出条件待明确 —— `track_*` 方法（如 `track_recommendation`/`track_replay_run`）为内部战绩追踪，不需退出条件，仅文档化决策关闭
- **TD-20 P3**：async 路由阻塞事件循环 —— V85 后所有路由均为同步 `def`（D6 决策），async 路由已自然消解，文档化关闭

### 必须交付

#### 1. 修复 V84-P2-B3 异常路径边界（index.html btnAgent catch 块）

- 位置：`quantrec/web/static/index.html` `btnAgent` click handler 的 `catch(e)` 块
- 修复：catch 块内补 `hideAgentDegradedAlert()` + `hideAgentAlert()` 调用（防前次会话告警残留）
- 顺序：先 `hideAgentDegradedAlert()` 清理降级告警 → 再 `hideAgentAlert()` 清理错误告警 → 再 `showAgentAlert('分析启动失败，请稍后重试')` 显示新错误
- 零 innerHTML 沿用 V84/V85 模式
- 不改其他 JS 逻辑（仅 catch 块新增 2 行 hide 函数调用）

#### 2. V85 B 路 4 项 P1 测试覆盖增强（TDD）

`tests/unit/test_web_static_arch.py` 追加 V86 测试组 `TestPushPanelTestCoverageV86`（或扩展 `TestPushPanelUiDeviation`）：

- **B-P1-1 渠道 enabled 三态测试**：
  - 测试 `loadPushConfigs` 函数区域内对 `enabled` 字段的处理逻辑（Grep `enabled` 命中至少 4 次，对应 4 个渠道）
  - 测试代码中包含三态处理逻辑（如 `cfg.enabled === true` / `cfg.enabled === false` / `!cfg.enabled` 兜底）
  - 静态结构测试：Grep 函数区域，断言 `enabled` 字段处理存在性
- **B-P1-2 null 防御测试**：
  - 测试 `loadPushConfigs` 函数区域内对缺失字段的兜底逻辑（如 `cfg.webhook || ''` / `cfg.password ? '***' : ''` / `cfg.to_addrs || []`）
  - 静态结构测试：Grep 函数区域，断言 `||` 或 `??` 兜底操作符存在性
- **B-P1-3 Telegram 无条件渲染断言**：
  - 测试 `loadPushChannelCards` 函数区域内 Telegram 渠道恒 ⏸ 状态的渲染逻辑
  - 静态结构测试：Grep 函数区域，断言 `⏸` 或 `延后` 文案在 Telegram 卡片渲染分支中存在
  - 测试 `loadDashboardPushSummary` 函数区域内 Telegram 渠道状态恒 ⏸ 的渲染逻辑
- **B-P1-4 card-badge/last 8 id 存在性测试**：
  - 测试 HTML 静态结构中 `.push-channel-card-badge` CSS 类存在性（4 张卡片各有 badge）
  - 测试 `loadPushChannelCards` 函数区域内 `last 8` 或 `slice(-8)` 字符截取逻辑存在性（最后 8 id 字符显示）
  - 静态结构测试：Grep `push-channel-card-badge` CSS 类命中 ≥4 次，Grep `slice(-8)` 或 `substring.*8` 命中

#### 3. V84-P2-B3 修复测试（TDD）

`tests/unit/test_web_static_arch.py` 追加测试：

- 测试 `btnAgent` click handler 的 `catch(e)` 块内含 `hideAgentDegradedAlert()` 调用
- 测试 `btnAgent` click handler 的 `catch(e)` 块内含 `hideAgentAlert()` 调用
- 测试 catch 块内 `hideAgentDegradedAlert` 在 `showAgentAlert` 之前调用（顺序断言，通过行号或正则匹配）
- 静态结构测试：Grep `btnAgent` 函数区域，断言 `catch` 块内 `hideAgentDegradedAlert` + `hideAgentAlert` 均命中

#### 4. TD-8 P3 文档化收口

- 位置：`docs/PROJECT-AGENT-OVERLAY.md` §7 开放债务表
- 修改：TD-8 行由 `P3 track_*退出条件待明确` 改为 `~~P3~~ 已关闭 文档化决策：track_* 为内部战绩追踪方法（track_recommendation/track_replay_run 等），设计上无退出条件需求（与外部迭代器/生成器不同），仅用于写入战绩表，无需关闭或退出。V86 文档化关闭。`
- 不改代码（track_* 方法保持现状）
- 在 §7 表格下方追加 TD-8 关闭说明（追加式不覆盖历史）

#### 5. TD-20 P3 文档化收口

- 位置：`docs/PROJECT-AGENT-OVERLAY.md` §7 开放债务表
- 修改：TD-20 行由 `P3 async路由阻塞事件循环（本地单用户可接受）` 改为 `~~P3~~ 已关闭 文档化决策：V85 后所有 FastAPI 路由均为同步 def（D6 决策），async 路由已自然消解。本地单用户场景同步路由阻塞可接受，多用户场景需重新评估异步化。V86 文档化关闭。`
- 不改代码（路由保持同步 def）
- 在 §7 表格下方追加 TD-20 关闭说明（追加式不覆盖历史）

#### 6. 文档同步

- `docs/01-需求.md` 修订历史追加 V38 行（V86 切片闭环：V84-P2-B3 异常路径修复 + V85 B 路 4 项 P1 测试覆盖增强 + TD-8/TD-20 P3 文档化收口）
- `docs/08-开发进度.md` 追加 V53 行（V86 切片）
- `docs/PROJECT-AGENT-OVERLAY.md` §4 当前基线 + §5 阶段顺序追加 V86 + §6 阶段顺序表追加 V86 行 + §7 债务表 TD-8/TD-20 关闭
- `docs/16-UI设计规范-V1.md`（如需同步 V84-P2-B3 修复说明，可追加 V11 修订史）
- `.memory/memory.json` current_slice / completed_slices / next_slice

### 非目标

- 不做 M8b 博主 ASR + 多空辩论增强（触及 V1 范围冻结，留 V1.1 第一切片候选）
- 不做 TD-44 部分模块覆盖率补齐（工作量大致独立切片，留 V87+）
- 不修复 V83-P1-1（provider 列表硬编码，触及 provider 架构，留 V88+）
- 不修复 V83-P1-2（同步 health_check，触及 API 异步架构，留 V88+）
- 不修复 V84-P2-A2/B1/B2/B4/B5/B6（非阻塞可选优化，留 V87+）
- 不修复推送面板 UI 偏离 P2 项 D1/D2/D5/D6/D3 from_addr（需产品决策，留 V1.1）
- 不做 Telegram 真发（需产品决策反转）
- 不升级 SCHEMA_VERSION
- 不修改后端 API 契约（本切片仅前端 catch 块修复 + 测试增强）
- 不修改 `formatDate` 解析逻辑（红线绝对约束）
- 不改模板报告入口（FR-8.7 纯规则不依赖 LLM 保持不变）
- 不改既有视图切换/搜索/Agent 分析等无关 JS（V84/V85 红线放宽边界沿用）
- 不改 track_* 方法实现（TD-8 仅文档化关闭）
- 不改 FastAPI 路由签名（TD-20 仅文档化关闭，路由保持同步 def）

### 退出门禁

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore` → ≥2018 + 本切片新增 passed（最低 +5：1 catch 修复测试 + 4 B 路 P1 测试）
- alerts 单独跑 → 39 passed 保持不变
- SCHEMA_VERSION=19 不变
- 真机三重门：`scripts/device_qa_check.py` 全 PASS
- Chrome DevTools UI 验证（强制）：
  - 仪表盘推送摘要 panel + 渠道状态卡片 + SMTP use_ssl checkbox 渲染正常（V85 已实现，V86 验证不回归）
  - btnAgent 异常路径触发后无降级告警残留（V86 修复验证）
  - 控制台无应用 JS 错误

### 红线（V84/V85 红线放宽边界沿用）

V84 红线「不改前端 JS 逻辑」本切片**局部放宽**（沿用 V84/V85 模式）：

- **允许**：btnAgent catch 块新增 2 行 hide 函数调用（V84-P2-B3 修复）+ 新增测试代码
- **禁止**：修改 `formatDate` 解析逻辑、修改既有视图切换/搜索/推送面板/Agent 分析等无关 JS、修改后端 API 响应契约
- **禁止**：密钥/webhook 进日志、CORS / Repository / core 无 IO / 测试零外网
- **禁止**：commit 默认 push
- **强制**：前端零 innerHTML 拼接用户数据（沿用 V66/V82/V84/V85 模式，全 `createElement+textContent`）
- **强制**：3 路并行对抗审核通过后再 commit

## 内环步骤（PHASE-WORKFLOW §6）

### ① 清理工作区

- 基线 `b7d11d1`（V85 commit）或其后 commit
- 跑基线测试记数（预期 2018 passed）
- `git status` 干净

### ② writing-plans

- 输出 `docs/superpowers/plans/2026-07-25-v86-push-panel-test-coverage-and-td-closeout.md`
- 计划须明确：
  - V84-P2-B3 修复方案：catch 块新增 2 行 hide 函数调用的精确位置+顺序
  - B-P1-1/2/3/4 测试方案：每项测试的 Grep 模式+断言强度（避免假阳性，沿用 V85 P0 修复教训，严格匹配变量名+操作符）
  - TD-8/TD-20 文档化方案：OVERLAY §7 表格修改+追加关闭说明
  - 真机测试重点：btnAgent 异常路径触发验证（手动触发 422 + 5xx 路径验证降级告警不残留）

### ③ 计划审核（3 路并行）

- A 代码正确性 + XSS + 红线遵守（catch 块修复不引入新 XSS 风险+不破坏现有 alert 状态机）
- B 测试覆盖 + 回归（V85 推送面板测试不回归+V86 新测试覆盖充分+正则严格性防假阳性）
- C 文档 + 契约（OVERLAY §7 TD-8/TD-20 关闭说明准确+01/08/OVERLAY/16-UI 同步）
- 无批准计划前禁止④（若用户已授权本 dispatch，③ 通过即可④）

### ④ TDD → ⑤ 全量回归 → ⑥ 对抗修 P0/P1 → ⑦ 文档同步 → ⑧ commit

### ⑦ 文档同步清单

- `docs/01-需求.md` 修订历史 V38 行
- `docs/08-开发进度.md` 追加 V53 行（V86 切片）
- `docs/PROJECT-AGENT-OVERLAY.md` §4 当前基线 + §5 阶段顺序 + §6 阶段顺序表 + §7 债务表（TD-8/TD-20 关闭）
- `docs/16-UI设计规范-V1.md`（如需同步 V84-P2-B3 修复说明，可追加 V11 修订史）
- `.memory/memory.json` current_slice / completed_slices / next_slice

## 真机测试要求（强制）

### 1. 真机三重门

```powershell
.\.venv\Scripts\python -m quantrec start
.\.venv\Scripts\python scripts\device_qa_check.py
```

### 2. API 功能验证（必做）

- `GET /api/system/status` 200（schema_version=19 / db_healthy=true）
- `GET /api/recommendations/today` 200（仪表盘推送摘要 panel 数据源，V85 已实现）
- `GET /api/push/config` 200（渠道状态卡片数据源，V85 已实现）
- `GET /api/push/history` 200（渠道状态卡片最后推送时间数据源，V85 已实现）
- `POST /api/agents/sessions` 422（无可用 LLM 时，验证 V83 422 校验+V84 UI 422 提示+V86 catch 块修复后无告警残留）
- 错误消息不含 traceback/api_key

### 3. Chrome DevTools UI 验证（必做）

- 仪表盘视图显示「今日推送摘要 panel」（V85 已实现，V86 验证不回归）：
  - 左侧统计：买入 N / 卖出·规避 N / 持有 N / 观望 N
  - 右侧渠道状态：Web/飞书/Telegram/SMTP 4 项状态徽章渲染正确（Telegram 恒 ⏸）
- 推送面板展开后顶部显示 4 张渠道状态卡片（V85 已实现，V86 验证不回归）：
  - 每张含渠道名 + 状态徽章 + 最后推送时间
  - 4 张卡片均有 `.push-channel-card-badge` CSS 类
  - 最后推送时间显示最后 8 id 字符（如有历史）
- SMTP 配置区域含 use_ssl checkbox（V85 已实现，V86 验证不回归）
- **V86 重点验证**：btnAgent 异常路径触发后无降级告警残留：
  - 触发 LLM 降级会话（如可用 LLM 但 health_check 失败）→ 显示「LLM 降级运行中」告警
  - 触发 5xx 异常（如 LLM 不可用）→ 显示「分析启动失败」告警 + **降级告警自动清理**（V86 修复验证）
  - 反向验证：触发 5xx 异常后再次触发 LLM 降级会话 → 错误告警自动清理（hideAgentAlert 调用验证）
- 控制台无应用 JS 错误（仅 TRAE Electron 自身 preload/theme 错误可接受）

### 4. 真机报告

- 输出 `docs/superpowers/reviews/2026-07-25-v86-push-panel-test-coverage-and-td-closeout-device-qa.md`
- 报告须包含：
  - §1 真机三重门测试结果
  - §2 API 功能验证结果（含 POST /api/agents/sessions 422 验证）
  - §3 Chrome DevTools UI 验证结果（含 V86 重点验证：btnAgent 异常路径告警清理）
  - §4 单元测试回归结果（≥2018 + 本切片新增 passed）
  - §5 SCHEMA_VERSION 验证结果（=19 不变）
  - §6 红线检查结果
  - §7 V85 B 路 4 项 P1 测试覆盖增强达成度
  - §8 V84-P2-B3 异常路径修复验证
  - §9 TD-8/TD-20 P3 文档化收口确认
  - §10 测试结论
  - §11 V87 后续候选（如适用）
- 失败则 hotfix，不得宣称完成

## V87 后续候选（本切片不做）

- M8b 博主 ASR + 多空辩论增强（V1.1 第一切片候选，需先解除 V1 范围冻结或明确归入 V1.1 阶段）
- TD-44 部分模块覆盖率补齐（`data/refresh.py` ~31% / `knowledge/store.py` ~29% / `blogger.py` ~65%，独立切片）
- V83-P1-1 provider 列表硬编码（触及 provider 架构，需统一从 `PROVIDER_MAP` 或 DB 读取 enabled 列表）
- V83-P1-2 同步 health_check（触及 API 异步架构，需评估 `health_check` 异步化 + 超时策略）
- V83-P1-1 + V83-P1-2 建议同切片处理（耦合度高）
- V84-P2-A2/B1/B2/B4/B5/B6（非阻塞可选优化，可按需排期）
- 推送面板 UI 偏离 P2 项 D1/D2/D5/D6/D3 from_addr（需产品决策，留 V1.1）
- Telegram 真发（如产品决策反转）

---

**切片边界声明**：本切片严格聚焦 V85 后留 V86+ 的测试覆盖增强+V84-P2-B3 异常路径修复+TD-8/TD-20 P3 文档化收口，不触及产品决策、不升级 SCHEMA_VERSION、不改后端 API 契约、不改 track_* 方法实现、不改 FastAPI 路由签名。V84/V85 红线放宽边界沿用：仅允许 btnAgent catch 块新增 2 行 hide 函数调用+新增测试代码+文档同步。
