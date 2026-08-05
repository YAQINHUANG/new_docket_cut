# V79 切片 Agent 提示词：HTTPException 全路由脱敏 hardening

> 切片 ID：`V79-httpexception-desensitize`
> 输出日期：2026-07-22
> 基线：V78-外环审核修复（commit `b5e3834`，1867 passed / 7 deselected / SCHEMA_VERSION=19）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`（V32 修订后）
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V79-httpexception-desensitize`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/hardening.md`（安全加固）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `test-driven-development` + `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；`security-and-hardening`；`test-driven-development`；真机阶段 `browser-testing-with-devtools`；按需 `documentation-and-adrs`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V32 真源指针）
- `docs/01-需求.md` NFR-3（HTTPException 脱敏）/ §7 当前代码差距
- `docs/superpowers/reviews/2026-07-22-v78-push-smtp-device-qa.md`（V78 审核发现 P2-8 test_push 端点透传链风险）
- `quantrec/api/` 全部路由文件（14 路由模块，逐一审计 HTTPException 用法）
- `quantrec/api/app.py`（全局异常处理器 + 中间件）
- `.memory/memory.json`（开放债 TD-8/TD-12/TD-20/TD-44；本切片不关闭它们）
- `tests/unit/test_api_*.py`（既有 API 测试基线）

## 切片范围

### V79：HTTPException detail=str(e) 全路由脱敏 hardening

**问题**：V78 外环审核 P2-8 发现 `test_push` 端点 `HTTPException(status_code=503, detail=result.get("error_msg") or "推送失败")` 直接透传 sender 的 error_msg。虽然 sender 已脱敏为分类消息，但透传链没有显式断言。全项目 14 路由模块可能存在类似的 `detail=str(e)` / `detail=result.get("error")` / `detail=str(exc)` 模式，可能泄露 traceback/SQL/api_key/password。

**目标**：全项目扫描 HTTPException 用法，确保所有 detail 字段使用分类脱敏文案，不包含原始异常信息/traceback/SQL/敏感字段值。

### 必须交付

1. **全项目 HTTPException 扫描**
   - Grep 扫描 `quantrec/api/routes/*.py` 所有 `HTTPException` 用法
   - 识别 `detail=str(e)` / `detail=str(exc)` / `detail=result.get("error")` / `detail=str(exception)` 等危险模式
   - 识别 `detail=f"...{e}..."` / `detail=f"...{exc}..."` 等 f-string 拼接异常模式
   - 输出扫描清单（文件/行号/当前文案/是否安全/修复建议）

2. **危险路径修复**
   - 所有 `detail=str(e)` / `detail=str(exc)` 改为分类脱敏文案（如"数据库访问异常"/"外部服务调用失败"/"参数校验失败"）
   - f-string 拼接异常的改为分类文案 + 日志记录原始异常（`logger.warning("...", exc_info=True)`）
   - 保留已有脱敏文案不动（如"系统初始化中"/"渠道配置不存在"等）

3. **全局异常处理器加固**（如需）
   - 检查 `quantrec/api/app.py` 是否有全局 exception_handler 兜底
   - 若无，补充一个兜底 handler 捕获未处理异常返回 500 + 通用脱敏文案"服务器内部错误"
   - 若有，确认兜底文案脱敏

4. **测试（TDD 强制）**
   - 全项目 HTTPException 脱敏测试：针对每个修复的危险路径，写测试验证 detail 不含原始异常信息
   - 全局兜底 handler 测试（如新增）：未捕获异常返回 500 + "服务器内部错误"
   - 既有 API 测试回归全绿
   - 可用参数化测试批量验证（`@pytest.mark.parametrize`）

### 非目标

- 不改 API 响应契约（status_code 不变，已脱敏的 detail 不变）
- 不改业务逻辑（仅改异常处理文案）
- 不做 M8b ASR / 10-Agent
- 不升级 SCHEMA_VERSION
- 不改前端
- 不实现 Telegram 真发（延后）
- 不改 Repository 类签名
- 不改 core 层（仅 api 层）

### 退出门禁

- 全量：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore --deselect tests/unit/test_alerts.py` → ≥1828 passed（V78 1792 + V79 新增测试，预估 ≥36）
- alerts：`.\.venv\Scripts\python -m pytest tests/unit/test_alerts.py -q --tb=no -W ignore --junitxml=pytest_alerts.xml` → 39 passed
- 合计 ≥1867 + 本切片新增测试数；0 failed / 0 error
- SCHEMA_VERSION=19 不变
- 真机三重门全 PASS：`.\.venv\Scripts\python scripts\device_qa_check.py`
- API 功能验证：GET 9 端点 200 + 触发错误路径（如 GET /api/fundamentals/INVALID/holdings）返回脱敏 detail
- Chrome DevTools：仪表盘正常加载 + 控制台无应用 JS 错误

## 红线

- **不改 API 响应契约**（status_code 不变，已脱敏的 detail 文案不变）
- **不改业务逻辑**（仅改异常处理文案）
- 不改前端
- 不改 Repository 类签名
- 不改 core 层（仅 api 层）
- 不升级 SCHEMA_VERSION
- HTTPException **必须脱敏**（无 traceback / SQL / api_key / password / token）
- CORS 严格白名单不变
- DB 写入走 Repository 公共方法
- 测试零真实外网
- commit message 中文；默认不 push

## 内环步骤（PHASE-WORKFLOW §6）

### ① 清理工作区

- `git status` / `git log -5`；确认基线 `b5e3834 V78-外环审核修复`
- 跑基线测试并记录数字（1867 passed）

### ② writing-plans

- 输出 `docs/superpowers/plans/2026-07-22-v79-httpexception-desensitize.md`
- 含：全项目扫描清单（②阶段先 Grep 输出初版清单）/ 修复策略 / 测试清单 / 退出门禁

### ③ 计划审核（3 路并行对抗）

- A 架构+安全（扫描完整性 / 修复策略正确性 / 全局兜底 handler 必要性）
- B 测试边界（脱敏断言覆盖 / 错误路径触发 / 参数化设计）
- C 文档+契约（NFR-3 对齐 / 08 进度同步 / OVERLAY 同步 / API 契约不变）

### ④ TDD

- 先写失败测试：针对每个危险路径写脱敏断言测试（detail 不含原始异常关键字）
- 再实现修复：改 detail 为分类脱敏文案 + logger 记录原始异常

### ⑤ 测试

- 相关套件 + 全量回归

### ⑥ 多维对抗 + 再测

- 修 P0/P1；红线全过
- 二次 Grep 确认无残留 `detail=str(e)` 模式

### ⑦ 文档同步

- `docs/01-需求.md` NFR-3：追加 V79 已落地说明
- `docs/08-开发进度.md` 追加版本行 + 基线
- `docs/PROJECT-AGENT-OVERLAY.md` §4/§6 + V33 修订历史
- `.memory/memory.json`：current_slice / completed_slices

### ⑧ commit

- 仅本切片；中文 message；**不 push**

## 真机测试要求（强制，开发完成后必须执行）

### 1. 真机三重门

```powershell
.\.venv\Scripts\python -m uvicorn quantrec.api.app:create_app --factory --host 127.0.0.1 --port 8000
.\.venv\Scripts\python scripts\device_qa_check.py
```

预期：9 端点 API 200 + CORS 白名单 + HTML 7 元素；schema_version=19

### 2. API 错误路径脱敏验证

- GET `/api/fundamentals/INVALID/holdings` → 404/422 + detail 脱敏（无 traceback/SQL）
- GET `/api/recommendations/today` 触发异常场景 → detail 脱敏
- POST `/api/push/test` 不可用渠道 → 503 + detail 脱敏（无 sender 原始异常）
- 逐一验证修复的危险路径

### 3. Chrome DevTools UI

- 打开 <http://127.0.0.1:8000/>
- 仪表盘正常加载
- 触发错误场景（如搜索无效代码）→ 错误提示脱敏
- 控制台无应用 JS 错误

### 4. 真机报告

- 输出 `docs/superpowers/reviews/2026-07-22-v79-httpexception-desensitize-device-qa.md`
- 含：三重门结果 / API 错误路径脱敏验证 / Chrome DevTools UI 验证 / 扫描清单（修复前/修复后对比）
- 任一门禁失败 → hotfix 内环，不得宣称完成

## V80 后续候选（参考，本切片不做）

- Telegram 真发（用户决策延后）
- M8b 博主 ASR + 闸1 多空辩论增强
- TD-44 覆盖率补测 / TD-8 track_* 退出条件 / TD-20 threadpool
- 完整 10 Agent / 复盘 ai_summary
- UI 规范 §4.19 推送渠道字段差异文档同步（V78 P2 建议）
- V78 P2-5 password="***" 合并触发条件 / P2-6 port/to_addrs 类型校验

## 修订历史

- V1 (2026-07-22): 初版，HTTPException detail=str(e) 全路由脱敏 hardening。基于 V78 外环审核 P2-8 发现 + project_memory.md Hard Constraints HTTPException 脱敏要求。
