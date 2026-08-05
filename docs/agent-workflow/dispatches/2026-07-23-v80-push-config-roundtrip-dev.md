# V80 切片 Agent 提示词：推送配置脱敏回写修复 + SMTP 测试渠道

> 切片 ID：`V80-push-config-roundtrip`
> 输出日期：2026-07-23
> 基线：V79（commit `7b474cb`，1915 passed / 7 deselected / SCHEMA_VERSION=19）+ 外环审核 `docs/superpowers/reviews/2026-07-23-project-status-audit.md`
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V80-push-config-roundtrip`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/code-review-bugfix.md`（本切片以缺陷修复为主）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`；怪 Bug 用 `systematic-debugging`
3. **Agent Skills**：③⑥ `code-review-and-quality`；`security-and-hardening`；真机 `browser-testing-with-devtools`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`
- `docs/superpowers/reviews/2026-07-23-project-status-audit.md`（P0 依据）
- `quantrec/api/routes/push.py`（`_sanitize_config`、SMTP password 留空合并、Telegram 门禁）
- `quantrec/web/static/index.html`（`loadPushConfigs` L2562+、`btnPushSave` L2620+、`btnPushTest` L2661+）
- `quantrec/notifications/senders.py`（SmtpSender port/use_ssl、to_addrs）
- `tests/unit/test_api_push.py` / `tests/unit/test_feishu_sender.py`
- `docs/01-需求.md` FR-6.2

## 切片范围

### 问题（外环已确认）

1. **P0 飞书 webhook 脱敏回写**：GET `_sanitize_config` 将含 `webhook` 的键掩成 `***`；`loadPushConfigs` 原样填入 `#push-feishu-url`；`btnPushSave` 的 `Promise.all` 总会 PUT feishu → 真实 URL 被写成字面量 `***`。用户只改 SMTP 再保存也会毁掉飞书。
2. **P1 SMTP password 同模式**：若客户端 PUT `password: "***"`，现有「留空合并」不触发（`***` truthy），会把密码存成 `***`。
3. **P1 测试按钮**：`btnPushTest` 仅选 `web|feishu`，从不测 SMTP。
4. **P1 类型**：`port` 字符串时 `port == 465` 失败导致 SSL 错路径；`to_addrs` 若为 str，`join` 按字符拆。

### 必须交付

1. **服务端掩码合并（对齐 password）**
   - PUT feishu：若 `webhook_url` 为空或等于 `***`（及同类掩码），从已存配置合并真实 URL，禁止写回掩码
   - PUT smtp：若 `password` 为 `***` 或空，合并已存 password；**拒绝**把字面 `***` 写入 DB（422 脱敏文案）
   - 可选：统一 `_is_mask_value(v) -> bool` 辅助

2. **前端加固**
   - `loadPushConfigs`：飞书 URL 若为 `***` 则输入框留空（或显示 placeholder「已配置，留空保持不变」），**不要**把 `***` 填进 value
   - `btnPushSave`：飞书 URL 空 → 发空字符串触发服务端合并（与 SMTP password 一致）
   - `btnPushTest`：若 SMTP enabled，允许测 `smtp`（优先已勾选渠道：smtp > feishu > web）

3. **SmtpSender / API 类型校验**
   - `port` 规范为 int；465 → SSL；587/其他 → STARTTLS（与现设计文档一致）
   - `to_addrs` 必须为非空 list[str]；字符串则 split；非法 → PushError / 422

4. **TDD**
   - RED→GREEN：webhook 掩码合并；password=`***` 不落库；测试按钮路径（API 层即可）；port/to_addrs 边界
   - 零真实外网

### 非目标

- 不实现 Telegram 真发
- 不做 M8b / 10-Agent
- 不升级 SCHEMA_VERSION
- 不重写整页推送 UI；不顺手改 FR-6.3 推送正文字段（可记后续）

### 退出门禁

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → ≥1876 passed
- alerts 单独跑 → 39 passed；合计 ≥1915 + 本切片新增
- SCHEMA_VERSION=19
- 真机三重门：`scripts/device_qa_check.py` 全 PASS
- API：保存 SMTP 后 GET feishu webhook 仍为真实值（或脱敏显示但 DB 内非 `***`）——用测试/临时脚本验证，**禁止**在日志打印真实 webhook
- Chrome：推送面板保存后飞书 URL 不被清空成 `***`；SMTP 测试按钮可触发

## 红线

- 密钥/webhook 不进日志、不进 HTTPException detail
- CORS / Repository / core 无 IO / 测试零外网
- commit 中文；默认不 push

## 内环步骤（PHASE-WORKFLOW §6）

### ① 清理工作区

- 基线 `7b474cb` 或其后 docs 收口 commit；跑基线测试记数

### ② writing-plans

- 输出 `docs/superpowers/plans/2026-07-23-v80-push-config-roundtrip.md`

### ③ 计划审核（3 路）

- A 安全+回写路径
- B 测试边界
- C 文档/UI 契约
- 无批准计划前禁止④（若用户已授权本 dispatch，③ 通过即可④）

### ④ TDD → ⑤ 全量回归 → ⑥ 对抗修 P0/P1 → ⑦ 文档同步 → ⑧ commit

### ⑦ 文档同步清单

- `docs/08-开发进度.md` 追加 V80 行
- `docs/PROJECT-AGENT-OVERLAY.md` §4/§6
- `.memory/memory.json` current_slice / completed_slices / next_slice
- 可选：`docs/16` §4.19 推送渠道与 V78/V80 对齐（若触及）

## 真机测试要求（强制）

### 1. 真机三重门

```powershell
.\.venv\Scripts\python -m quantrec start
.\.venv\Scripts\python scripts\device_qa_check.py
```

### 2. 推送回归（必做）

- 配置飞书真实测试 webhook（或 DB 预置假值）→ 改 SMTP 保存 → 确认 feishu `config_json.webhook_url` **不是** `***`
- SMTP enabled + 测试按钮 → history/toast 行为正确（mock 环境可用 API 测）
- GET config 仍脱敏显示

### 3. Chrome DevTools

- 推送设置面板：保存后飞书输入不为字面 `***`
- 控制台无应用 JS 错误

### 4. 真机报告

- 输出 `docs/superpowers/reviews/2026-07-23-v80-push-config-roundtrip-device-qa.md`
- 失败则 hotfix，不得宣称完成

## V81 后续候选（本切片不做）

- M8b 博主 ASR
- TD-44 覆盖率 / TD-8 / TD-20
- Telegram 真发
- FR-6.3 推送正文补全
- docs/16 §4.19 全量扫尾（若 V80 未做）
