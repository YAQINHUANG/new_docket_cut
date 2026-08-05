# V85 切片 Agent 提示词：推送面板 UI 偏离修复 + V83/V84 外环审核报告补齐

> 切片 ID：`V85-push-panel-ui-and-outer-audit`
> 输出日期：2026-07-24
> 基线：V84（commit `e12b201`，1992 passed / SCHEMA_VERSION=19）+ V84 外环审核修复已 commit
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

修订历史:

- V1 (2026-07-24): 初版 dispatch，承接 V84 device_qa §9.1 V85 候选第一项「推送面板 UI 偏离修复」+ 补齐 V83/V84 外环审核报告阻断项，聚焦 UI 一致性补全与外环审核报告落盘。
- V2 (2026-07-24): B 路对抗审核 P1-2 修复：3 处 API 端点路径同步为后端实际契约（① `GET /api/recommendations/today` → `GET /api/recommendations/today` 路径参数形式；② `GET /api/push/history` → `GET /api/push/history` 后端硬编码 limit=50 不接受查询参数；③ `PUT /api/push/config` → `PUT /api/push/config/smtp` 路径参数 `{channel}` 形式）。实施依据以 Plan V2 §3/§7.2 契约为准。

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V85-push-panel-ui-and-outer-audit`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/feature-addition.md`（本切片承接 V84 device_qa §9.1 V85 候选第一项「推送面板 UI 偏离修复」+ 补齐 V83/V84 外环审核报告阻断项）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `frontend-ui-engineering`；`code-review-and-quality`；`security-and-hardening`；真机 `browser-testing-with-devtools`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`
- `docs/01-需求.md` FR-6.1 / FR-6.2 / FR-6.3 / FR-6.4
- `docs/16-UI设计规范-V1.md`（V8）§4.1 仪表盘 + §4.18 推送历史页 + §4.19 设置页（推送渠道配置 panel）+ §3.7 导航分组状态
- `docs/superpowers/reviews/2026-07-24-v84-llm-degradation-ui-device-qa.md` §9.1 V85 候选清单
- `docs/superpowers/reviews/2026-07-23-v80-push-config-roundtrip-device-qa.md`（推送配置脱敏回写背景）
- `docs/superpowers/reviews/2026-07-23-v81-push-content-completion-device-qa.md` §9.1 V82 后续候选首次明确列出推送面板 UI 偏离
- `docs/superpowers/reviews/2026-07-22-v78-push-smtp-device-qa.md` §3.2 Telegram 渠道状态验证
- `quantrec/web/static/index.html` 推送面板 HTML 结构（约第 1028-1095 行 `#app-dashboard` + 第 1032-1069 行 `#push-settings-panel`）+ 推送相关 JS（约第 2618-2790 行 `loadPushConfigs` / `btnPushSave` / `btnPushTest` / `loadPushHistory`）
- `quantrec/notifications/senders.py`（SMTPSender 第 113-162 行 `from_addr`/`use_ssl` 默认值兜底逻辑）
- `quantrec/api/routes/push.py`（GET/PUT `/api/push/config` + GET `/api/push/history` + POST `/api/push/test` 契约）
- `tests/unit/test_web_static_arch.py`（HTML 静态结构测试范式，重点参考 V84 `TestLlmDegradationUi` + V82 `TestPushHistoryUiContent`）

## 切片范围

### 问题（V84 device_qa §9.1 V85 候选第一项 + 外环审核报告阻断项）

#### 问题 A：V83/V84 外环审核报告未落盘（阻断项）

V83 切片闭环摘要明确「2 路并行对抗审核无 P0，**6 P1 均为现有代码边界问题（非本切片引入）记入 V84+ 候选**」，但 V83 无独立 device_qa 报告，6 项 P1 清单未落盘。
V84 后外环对抗审核修复摘要明确「3 路并行对抗审核无 P0/P1，**A 路 2 项 P2 + B 路 6 项 P2 + C 路 6 项 P2 均为历史遗留或可选优化留 V85+**」（共 14 项 P2），但 V84 device_qa 报告 §9.1 只列了 5 项 V85 候选方向，14 项 P2 清单未落盘。

**阻断影响**：不补齐清单就无法评估 V86+ 候选方向的工作量，所有后续切片规划都会建立在不确定的基础上。

#### 问题 B：推送面板 UI 偏离（V84 device_qa §9.1 第一项）

V81 device_qa §9.1 与 V84 device_qa §9.1 均明确列出「推送面板 UI 偏离修复（radio 互斥 vs checkbox 并排、独立设置页 vs 仪表盘折叠面板）」作为后续候选。经调研识别 8 项偏离点 D1-D8，其中 P1 项 3 项可立即修复，P2 项 5 项需决策或留 V1.1。

### 必须交付

#### 1. 补齐 V83 外环审核报告（独立文件）

- 路径：`docs/superpowers/reviews/2026-07-23-v83-llm-degradation-policy-outer-audit.md`
- 内容：通过 `git log` / `git diff` 重构 V83 切片完成后的外环对抗审核结论，明确列出 6 项 P1 边界问题清单
- 每项 P1 包含：编号、严重度、描述、代码引用（file:/// 链接+行号）、修复建议、是否本切片顺带修复
- 报告结构对齐既有 device_qa 报告：§1 真机三重门（如适用）+ §2 API 验证（如适用）+ §3 外环审核结论 + §4 P1 清单 + §5 修复优先级建议

#### 2. 补齐 V84 外环审核报告（独立文件）

- 路径：`docs/superpowers/reviews/2026-07-24-v84-llm-degradation-ui-outer-audit.md`
- 内容：通过 `git log` / `git diff` 重构 V84 切片完成后的 3 路并行外环对抗审核结论，明确列出 A 路 2 项 + B 路 6 项 + C 路 6 项 P2 清单（共 14 项）
- 每项 P2 包含：编号、严重度、描述、代码引用（file:/// 链接+行号）、修复建议、是否本切片顺带修复
- 报告结构对齐既有 device_qa 报告

#### 3. 修复推送面板 UI 偏离 P1 项（D8 + D7 + D3）

##### 3.1 D8 仪表盘「今日推送摘要 panel」缺失（规范 §4.1 明确要求）

- 位置：`quantrec/web/static/index.html` `#app-dashboard` 内，`#action-bar` 与 `#push-settings-panel` 之间
- 结构（对齐规范 §4.1）：
  - 左侧统计：买入 N / 卖出·规避 N / 持有 N / 观望 N（调 `GET /api/recommendations/today` 聚合）
  - 右侧渠道状态：Web ✅/❌ / 飞书 ✅/❌ / Telegram ❌（延后）/ SMTP ✅/❌（调 `GET /api/push/config` 渲染 enabled 状态）
- 渲染函数：新增 `loadDashboardPushSummary()`，调 `/api/recommendations` + `/api/push/config`，`createElement+textContent` 渲染（零 innerHTML）
- 触发时机：仪表盘视图切换时调用 + 推送配置保存成功后刷新

##### 3.2 D7 渠道状态卡片缺失（规范 §4.18）

- 位置：`quantrec/web/static/index.html` `#push-settings-panel` 顶部，配置表单上方
- 结构（对齐规范 §4.18）：4 张卡片（Web/飞书/Telegram/SMTP），每张含渠道名 + 状态徽章（✅ 已启用/❌ 未启用/⏸ 延后）+ 最后推送时间（调 `GET /api/push/history` 取每渠道最近一条）
- 渲染函数：新增 `loadPushChannelCards()`，调 `/api/push/config` + `/api/push/history`，`createElement+textContent` 渲染
- 触发时机：推送面板展开时调用 + 推送配置保存/测试成功后刷新

##### 3.3 D3 SMTP use_ssl 字段缺失（587 端口用户需显式控制）

- 位置：`quantrec/web/static/index.html` `#smtp-config-fields` 内，`#push-smtp-to` 下方
- 新增：`<label><input type="checkbox" id="push-smtp-ssl"> 使用 SSL（端口 465 默认勾选，587 走 STARTTLS 取消勾选）</label>`
- JS 字段映射：
  - `loadPushConfigs`：从 `GET /api/push/config` 响应 smtp 配置读取 `use_ssl`，回填 checkbox 状态（默认 `port==465` 时勾选）
  - `btnPushSave`：PUT body smtp 配置新增 `use_ssl: document.getElementById('push-smtp-ssl').checked`
- 后端契约：`quantrec/api/routes/push.py` `PUT /api/push/config/{channel}`（如 `PUT /api/push/config/smtp`）已支持 `use_ssl` 字段透传（V80 已落地），无需改后端

#### 4. 顺带修复 V83/V84 外环 P1/P2 中可轻量修复的项

- 待外环审核报告落盘后，根据 14 项 P2 清单逐项评估
- 优先修复：文档同步类（如 16-UI 设计规范 V9 追加 `.alert` 类文档同步）+ 测试断言增强类
- 不修复：触及 V1 范围冻结/红线/独立切片方向的项

#### 5. TDD（HTML 静态结构测试 + JS 行为测试）

- `tests/unit/test_web_static_arch.py` 追加 V85 测试组 `TestPushPanelUiDeviation`：
  - **D8 仪表盘推送摘要 panel**：`#app-dashboard` 含推送摘要 panel 容器（如 `#dashboard-push-summary`）+ 4 项统计要素（买入/卖出/持有/观望）+ 4 项渠道状态要素（Web/飞书/Telegram/SMTP）存在性断言
  - **D7 渠道状态卡片**：`#push-settings-panel` 顶部含 4 张渠道状态卡片容器（如 `.push-channel-card`）+ 状态徽章 CSS 类存在性
  - **D3 SMTP use_ssl 字段**：`#push-smtp-ssl` checkbox 存在性 + label 文案含「SSL」
  - **loadDashboardPushSummary 函数存在性**：Grep `function loadDashboardPushSummary` 命中
  - **loadPushChannelCards 函数存在性**：Grep `function loadPushChannelCards` 命中
  - **零 innerHTML 区域断言**：新增渲染函数区域内 `innerHTML` 不命中（沿用 V82/V84 模式）
  - **textContent 使用断言**：新增渲染函数区域内 `textContent` 命中
  - **use_ssl 字段映射**：`btnPushSave` 区域内 `use_ssl` 字段映射存在性
- 零真实外网

#### 6. 文档同步

- `docs/01-需求.md` FR-6.1/6.2 修订历史追加 V36 行（V85 切片闭环：D8 仪表盘推送摘要 panel + D7 渠道状态卡片 + D3 SMTP use_ssl 字段补全）
- `docs/08-开发进度.md` 追加 V52 行（V85 切片）
- `docs/PROJECT-AGENT-OVERLAY.md` §4 当前基线 + §6 阶段顺序表追加 V85 行 + §7 债务表更新（如有关闭 TD-12 推送 UI 偏离子项）
- `docs/16-UI设计规范-V1.md` V8→V9（如需同步 `.alert` 类文档 + 推送摘要 panel 实现说明）
- `.memory/memory.json` current_slice / completed_slices / next_slice

### 非目标

- 不做 M8b 博主 ASR + 多空辩论增强（触及 V1 范围冻结，留 V1.1 第一切片候选）
- 不做 Telegram 真发（需产品决策反转，V1 已有三渠道满足推送需求）
- 不修复 TD-8 / TD-20 / TD-44（P3 留更低优先级切片；TD-20 已自然消解可顺带文档化关闭）
- 不修复 D1 控件类型（radio vs checkbox，规范与需求内在矛盾，建议更新规范而非改实现，本切片仅文档化决策）
- 不修复 D2 面板位置（启用 settings 视图触及 V66 静态结构测试 `test_nav_has_23_items` + `test_radio_id_matches_switchview_input`，留 V1.1）
- 不修复 D5 测试按钮（UX 改进，非阻塞；现有单按钮优先级方案已通过 V80 真机验证）
- 不修复 D6 保存按钮（UX 改进，非阻塞；现有批量保存反而更高效）
- 不修复 D3 SMTP from_addr 字段（后端有兜底默认 = user，实际不影响功能，留 V1.1）
- 不升级 SCHEMA_VERSION
- 不修改后端 API 契约（本切片仅前端消费现有 `/api/push/config` + `/api/push/history` + `/api/recommendations`）
- 不修改 `formatDate` 解析逻辑（红线绝对约束，渲染时间复用现有 `formatDate`）
- 不改模板报告入口（FR-8.7 纯规则不依赖 LLM 保持不变）
- 不改既有视图切换/搜索/Agent 分析等无关 JS（V84 红线放宽边界沿用）

### 退出门禁

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore` → ≥1992 + 本切片新增 passed
- alerts 单独跑 → 39 passed
- SCHEMA_VERSION=19 不变
- 真机三重门：`scripts/device_qa_check.py` 全 PASS
- Chrome DevTools UI 验证（强制）：
  - 仪表盘显示「今日推送摘要 panel」（4 项统计 + 4 项渠道状态）
  - 推送面板顶部显示 4 张渠道状态卡片
  - SMTP 配置含 use_ssl checkbox + 默认勾选行为符合 port==465 规则
  - 保存推送配置后渠道状态卡片自动刷新
  - 控制台无应用 JS 错误
- V83/V84 外环审核报告落盘 + P1/P2 清单明确（14 项 P2 清单逐项标注是否本切片修复）

### 红线（V84 红线放宽边界沿用）

V84 红线「不改前端 JS 逻辑」本切片**局部放宽**（沿用 V84 模式）：

- **允许**：新增推送摘要 panel + 渠道状态卡片渲染 JS + 新增 SMTP use_ssl checkbox + JS 字段映射 + 新增 DOM 容器与 CSS 类
- **禁止**：修改 `formatDate` 解析逻辑、修改既有视图切换/搜索/Agent 分析等无关 JS、修改后端 API 响应契约
- **禁止**：密钥/webhook 进日志、CORS / Repository / core 无 IO / 测试零外网
- **禁止**：commit 默认 push
- **强制**：前端零 innerHTML 拼接用户数据（沿用 V66/V82/V84 模式，全 `createElement+textContent`）
- **强制**：外环审核报告落盘前不得宣称切片完成

## 内环步骤（PHASE-WORKFLOW §6）

### ① 清理工作区

- 基线 `e12b201` 或其后 commit
- 跑基线测试记数（预期 1992 passed）
- `git status` 干净

### ② writing-plans

- 输出 `docs/superpowers/plans/2026-07-24-v85-push-panel-ui-and-outer-audit.md`
- 计划须明确：
  - 外环审核报告补齐方案：通过 `git log` / `git diff` 重构 vs 重新组织外环对抗审核（推荐前者，因 V83/V84 切片已闭环，重新审核成本高）
  - D8 仪表盘推送摘要 panel 实现位置（`#app-dashboard` 内具体插入点）+ 数据源（`/api/recommendations` 聚合 vs 新增 `/api/push/summary` 端点，推荐前者避免改后端）
  - D7 渠道状态卡片实现位置（`#push-settings-panel` 顶部）+ 数据源（`/api/push/config` + `/api/push/history` 组合）
  - D3 SMTP use_ssl 字段映射（前端 checkbox ↔ 后端 `use_ssl` 字段）
  - 顺带修复的 P2 项清单（待外环审核报告落盘后确定）

### ③ 计划审核（3 路并行）

- A 前端架构 + XSS 安全 + 红线遵守 + UI 规范一致性
- B 测试覆盖 + JS 行为边界（推送摘要渲染/渠道状态渲染/use_ssl 映射三态）
- C 文档/契约/外环审核报告完整性
- 无批准计划前禁止④（若用户已授权本 dispatch，③ 通过即可④）

### ④ TDD → ⑤ 全量回归 → ⑥ 对抗修 P0/P1 → ⑦ 文档同步 → ⑧ commit

### ⑦ 文档同步清单

- `docs/01-需求.md` FR-6.1/6.2 修订历史 V36 行
- `docs/08-开发进度.md` 追加 V52 行（V85 切片）
- `docs/PROJECT-AGENT-OVERLAY.md` §4 当前基线 + §6 阶段顺序 + §7 债务表（如有 TD-12 子项关闭）
- `docs/16-UI设计规范-V1.md` V8→V9（如需同步 `.alert` 类文档 + 推送摘要 panel 实现说明）
- `docs/superpowers/reviews/2026-07-23-v83-llm-degradation-policy-outer-audit.md`（V83 外环审核报告，新增）
- `docs/superpowers/reviews/2026-07-24-v84-llm-degradation-ui-outer-audit.md`（V84 外环审核报告，新增）
- `.memory/memory.json` current_slice / completed_slices / next_slice

## 真机测试要求（强制）

### 1. 真机三重门

```powershell
.\.venv\Scripts\python -m quantrec start
.\.venv\Scripts\python scripts\device_qa_check.py
```

### 2. API 功能验证（必做）

- `GET /api/recommendations/today` 200（仪表盘推送摘要 panel 数据源）
- `GET /api/push/config` 200（渠道状态卡片数据源）
- `GET /api/push/history` 200（渠道状态卡片最后推送时间数据源）
- `PUT /api/push/config/smtp` body 含 `use_ssl` 字段 200（D3 字段透传验证）
- 错误消息不含 traceback/api_key

### 3. Chrome DevTools UI 验证（必做）

- 仪表盘视图显示「今日推送摘要 panel」：
  - 左侧统计：买入 N / 卖出·规避 N / 持有 N / 观望 N（数字非 0 或有「暂无数据」兜底）
  - 右侧渠道状态：Web/飞书/Telegram/SMTP 4 项状态徽章渲染正确
- 推送面板展开后顶部显示 4 张渠道状态卡片：
  - 每张含渠道名 + 状态徽章（✅ 已启用/❌ 未启用/⏸ 延后）
  - 最后推送时间显示（复用 `formatDate` 渲染，无 NaT 字符串）
- SMTP 配置区域含 use_ssl checkbox：
  - 默认 port==465 时勾选
  - port 改为 587 时取消勾选（前端 JS 联动）
  - 保存后 GET 回填正确
- 保存推送配置后渠道状态卡片自动刷新（无需手动刷新页面）
- 控制台无应用 JS 错误（仅 TRAE Electron 自身 preload/theme 错误可接受）

### 4. 真机报告

- 输出 `docs/superpowers/reviews/2026-07-24-v85-push-panel-ui-and-outer-audit-device-qa.md`
- 报告须包含：
  - §1 真机三重门测试结果
  - §2 API 功能验证结果
  - §3 Chrome DevTools UI 验证结果（含截图描述）
  - §4 单元测试回归结果（≥1992 + 本切片新增 passed）
  - §5 SCHEMA_VERSION 验证结果（=19 不变）
  - §6 红线检查结果
  - §7 FR-6.1/6.2 需求符合度
  - §8 V83/V84 外环审核报告落盘确认
  - §9 测试结论
  - §10 V86 后续候选（如适用）
- 失败则 hotfix，不得宣称完成

## V86 后续候选（本切片不做）

- M8b 博主 ASR + 多空辩论增强（V1.1 第一切片候选，需先解除 V1 范围冻结或明确归入 V1.1 阶段）
- TD-44 部分模块覆盖率补齐（`data/refresh.py` ~31% / `knowledge/store.py` ~29% / `blogger.py` ~65%）
- TD-8 + TD-20 P3 债务文档化收口（TD-20 已自然消解可顺带关闭）
- 推送面板 UI 偏离 P2 项（D1 控件类型决策 + D2 启用 settings 视图 + D5 测试按钮 + D6 保存按钮 + D3 from_addr 字段）
- V83 外环 6 项 P1 + V84 外环 14 项 P2 中未顺带修复的项（待外环审核报告落盘后确定）
- Telegram 真发（如产品决策反转）

---
