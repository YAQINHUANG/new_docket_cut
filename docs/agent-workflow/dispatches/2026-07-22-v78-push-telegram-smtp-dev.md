# V78 切片 Agent 提示词：FR-6.2 SMTP 真发 + API 启用门禁（Telegram 延后，飞书已替代）

> 切片 ID：`V78-push-smtp`
> 输出日期：2026-07-22
> 基线：V76 代码 + V77-docs 收口（见 `docs/superpowers/reviews/2026-07-22-project-status-audit.md`，1831 passed / 7 deselected / SCHEMA_VERSION=19）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V78-push-smtp`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/feature-addition.md`
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；`security-and-hardening`；`test-driven-development`；真机阶段 `browser-testing-with-devtools`；按需 `documentation-and-adrs` / `api-and-interface-design`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`
- `docs/01-需求.md` FR-6.2 / §7 / §8 推送决策（V1.1：SMTP 真发；Telegram 延后用飞书替代）
- `docs/superpowers/reviews/2026-07-22-project-status-audit.md`（本切片依据：F5 推送门禁错位）
- `quantrec/notifications/senders.py`（`SmtpSender` 当前 `raise PushError("…尚未实现")`；`FeishuWebhookSender` 已真发作参考；`TelegramSender` 保持骨架延后）
- `quantrec/notifications/service.py`（PushService + SENDER_MAP 消费）
- `quantrec/api/routes/push.py`（PUT config 可对 smtp 设 `enabled=true`，无产品门禁；telegram 保持禁用）
- `quantrec/web/static/index.html`（推送设置：SMTP checkbox 现为 disabled +「V1.1+」文案；Telegram checkbox 保持 disabled）
- 既有飞书实现作参考：同文件 `FeishuWebhookSender` / 相关单测 `tests/unit/test_push*.py`
- `.memory/memory.json`（开放债 TD-8/12/20/44；本切片不关闭它们，除非顺手完成 TD-12 全量扫尾）

## 范围调整说明（V2 修订）

**原 V1 dispatch**：FR-6.2 Telegram Bot + SMTP 真发。
**V2 调整（用户决策 2026-07-22）**：Telegram 先延后，V1.1 推送渠道用飞书（已真发实现）替代。本切片仅做 SMTP 真发 + API 启用门禁 + 前端 SMTP 解除 disabled。TelegramSender 保持骨架，API/前端门禁保持禁用。

## 切片范围

### V78：FR-6.2 SMTP 邮件真发 + API 启用门禁（Telegram 延后）

**问题（外环审核已确认）**：

1. `SmtpSender` 已进 `SENDER_MAP`，但 `send()` 直接抛 `PushError("SMTP 渠道尚未实现")`。
2. `PUT /api/push/config/smtp` **无 V1.1 门禁**，可把渠道 `enabled=true`，导致每次推送必失败写 history（fail-open 掩盖产品缺口）。
3. UI 侧 SMTP checkbox 仍 disabled，与 API 可启用不一致。
4. 需求 FR-6.2 明确 V1.1 交付 SMTP；01§7 已改为「骨架未实现」。
5. **Telegram 延后**：`TelegramSender` 保持骨架抛 `PushError`，API PUT 返回 422「Telegram 延后，请用飞书」，前端 checkbox 保持 disabled + 文案「延后，用飞书」。

### 必须交付

1. **SmtpSender 真发**（最小可用）
   - 使用标准库 `smtplib` + `email.message.EmailMessage`
   - 配置字段与现有 `config_json` 契约对齐（host/port/user/password/from/to；缺字段 → 明确 PushError 分类文案，不泄露密码）
   - 密码从 Repository/Fernet 解密路径读取（与现有飞书/API key 模式一致；禁止明文落日志）
   - 超时、TLS/STARTTLS 策略写清；失败 fail-open 写 push_history，不影响推荐主流程

2. **API 产品门禁（SMTP）**
   - `PUT /api/push/config/smtp`：未实现前不得静默成功启用；实现后允许启用，但配置校验失败返回 422（脱敏）
   - 若切片内采用「feature flag / settings 开关」：默认关闭，启用需配置完整
   - `GET` 配置响应继续脱敏 password → `***`

3. **API 产品门禁（Telegram 延后）**
   - `PUT /api/push/config/telegram`：返回 422「Telegram 渠道延后，请使用飞书 webhook」
   - `TelegramSender.send()` 保持 `raise PushError("Telegram 渠道尚未实现，请使用飞书")`
   - 前端 Telegram checkbox 保持 disabled + 文案「延后，用飞书」

4. **前端（仅 SMTP）**
   - 解除 SMTP checkbox 的 `disabled`（或改为「配置完整后可启用」）
   - 文案去掉误导性「未实现」；保留免责声明与渠道说明
   - 零 `innerHTML` 拼接用户/密钥数据；沿用 textContent / escapeHtml
   - **Telegram checkbox 保持 disabled 不动**

5. **测试（TDD 强制）**
   - RED→GREEN：SmtpSender 成功路径（mock smtplib）
   - 缺配置 / 网络失败 → PushError 分类码，detail 无密码
   - PUT smtp enabled=true 在缺配置时 422
   - PUT telegram enabled=true → 422「延后，请使用飞书」（门禁回归）
   - 既有飞书/Web 推送回归全绿
   - **禁止真实外网**（conftest 全局阻断；全部 mock）

### 非目标

- **不实现 Telegram 真发**（延后，飞书已替代）
- 不实现完整邮件模板引擎 / HTML 富文本
- 不接第三方邮件 SaaS
- 不做 M8b ASR / 10-Agent
- 不升级 SCHEMA_VERSION（除非确需新表——默认不需要）
- 不顺手清扫全部 `detail=str(e)`（可记入后续 hardening；本切片仅保证 push 路径脱敏）

### 退出门禁

- 全量：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → ≥1792 passed
- alerts：`.\.venv\Scripts\python -m pytest tests/unit/test_alerts.py -q --tb=no -W ignore --junitxml=pytest_alerts.xml` → 39 passed
- 合计 ≥1831 + 本切片新增测试数；0 failed / 0 error
- SCHEMA_VERSION=19（若未改 schema）
- 真机三重门全 PASS：`.\.venv\Scripts\python scripts\device_qa_check.py`
- API：`GET /api/system/status` 200；`GET/PUT /api/push/config/smtp` 行为符合门禁；`PUT /api/push/config/telegram` 返回 422；`POST` 测试推送（mock）不泄露密钥
- Chrome DevTools：推送设置页 SMTP 可配置；Telegram 保持 disabled；控制台无应用 JS 错误

## 红线

- **不实现 Telegram 真发**（延后，保持骨架+422 门禁）
- 不实盘、不上传持仓到云
- HTTPException / PushError **脱敏**（无 traceback / SQL / token / password）
- CORS 严格白名单不变
- DB 写入走 Repository 公共方法
- 测试零真实外网
- 前端零 innerHTML 拼接密钥/用户输入
- **Telegram 前端 checkbox 保持 disabled**
- commit message 中文；默认不 push

## 内环步骤（PHASE-WORKFLOW §6）

### ① 清理工作区

- `git status` / `git log -5`；确认基线干净或仅本切片文件
- 跑基线测试并记录数字

### ② writing-plans

- 输出 `docs/superpowers/plans/2026-07-22-v78-push-smtp.md`
- 含：配置字段契约、安全设计、测试清单、UI 改动（仅 SMTP）、Telegram 延后门禁、退出门禁

### ③ 计划审核（3 路并行对抗）

- A 架构+安全（SSRF/密钥/脱敏/SMTP TLS 策略）
- B 测试边界（缺配置/超时/启用门禁/Telegram 422 回归）
- C 文档+契约（01 FR-6.2 Telegram 延后说明 / 08 / OVERLAY / UI 文案）
- **无用户批准计划前禁止④编码**（若当前会话用户已授权本 dispatch，则③通过后即可④）

### ④ TDD

- 先写失败测试，再实现 SmtpSender / 路由门禁 / UI
- 共享文件（`senders.py` / `push.py` / `index.html`）禁止并行互相覆盖
- TelegramSender 保持现状不改动 send() 逻辑（仅可调整 PushError 文案为「延后，请使用飞书」）

### ⑤ 测试

- 相关套件 + 全量回归

### ⑥ 多维对抗 + 再测

- 修 P0/P1；红线全过

### ⑦ 文档同步

- `docs/01-需求.md` §7：SMTP 改为「V78 已落地」；Telegram 标注「延后，V1.1 用飞书替代」
- `docs/08-开发进度.md` 追加版本行 + 基线
- `docs/PROJECT-AGENT-OVERLAY.md` §4/§6
- `.memory/memory.json`：current_slice / completed_slices / next_slice

### ⑧ commit

- 仅本切片；中文 message；**不 push**

## 真机测试要求（强制，开发完成后必须执行）

### 1. 真机三重门

```powershell
.\.venv\Scripts\python -m quantrec start
.\.venv\Scripts\python scripts\device_qa_check.py
```

预期：9 端点 API 200 + CORS 白名单 + HTML 7 元素；schema_version=19

### 2. 推送 API 验证

- GET `/api/push/config`：smtp 字段存在且密钥脱敏；telegram 字段存在
- PUT smtp 缺配置启用 → 422
- PUT smtp 完整配置（测试用假值）→ 200；测试发送走 mock 不打真实外网（单测覆盖）；真机可用「测试推送」按钮验证 UI 不崩
- **PUT telegram enabled=true → 422「延后，请使用飞书」**

### 3. Chrome DevTools UI

- 打开 <http://127.0.0.1:8000/> → 推送设置
- SMTP 控件可交互（不再永久 disabled）
- **Telegram checkbox 保持 disabled + 显示「延后，用飞书」文案**
- 飞书 webhook 配置正常（已实现，回归验证）
- 控制台无应用 JS 错误
- riskbar / 免责声明仍在

### 4. 真机报告

- 输出 `docs/superpowers/reviews/2026-07-22-v78-push-smtp-device-qa.md`
- 任一门禁失败 → hotfix 内环，不得宣称完成

## V79 后续候选（参考，本切片不做）

- **Telegram 真发**（用户决策延后，待后续切片）
- M8b 博主 ASR + 闸1 多空辩论增强
- HTTPException `detail=str(e)` 全路由脱敏 hardening
- TD-44 覆盖率补测 / TD-8 track_* 退出条件 / TD-20 threadpool
- 完整 10 Agent / 复盘 ai_summary

## 修订历史

- V1 (2026-07-22): 初版，FR-6.2 Telegram Bot + SMTP 真发。
- V2 (2026-07-22): 用户决策 Telegram 延后，用飞书（已真发）替代。切片范围缩为 SMTP 真发 + API 启用门禁 + 前端 SMTP 解除 disabled；Telegram 保持骨架+422 门禁+前端 disabled。
