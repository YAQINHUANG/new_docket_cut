# V74 切片 Agent 提示词：V73 时区统一方向剩余 UTC 残留字段最终决策（纯文档同步）

> 切片 ID：`V74-schema-migrations-timezone`
> 输出日期：2026-07-21
> 基线：V73-timezone-unification（commit `472a9cd`，1823 passed / 7 deselected / SCHEMA_VERSION=19）
> 覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`（V73 同步后）
> 工作流主文件：`docs/agent-workflow/PHASE-WORKFLOW.md`

---

## 角色

你是 **QuantRec** 单切片编排 Agent。严格执行 `docs/agent-workflow/PHASE-WORKFLOW.md` 内环 ①→⑧。切片：`V74-schema-migrations-timezone`。覆盖层：`docs/PROJECT-AGENT-OVERLAY.md`。禁止跳步直接写业务代码。

## 技能栈（强制）

1. **codex-engineering-workflows**：声明并 Read 主工作流 `references/deprecation-and-migration.md`（弃用与迁移决策，本切片核心是迁移决策审计而非真正迁移）
2. **Superpowers**：② `writing-plans`；③⑥ `requesting-code-review` + `dispatching-parallel-agents`；④ `subagent-driven-development`；⑤⑥ `verification-before-completion`
3. **Agent Skills**：③⑥ `code-review-and-quality`；按需 `documentation-and-adrs`、`deprecation-and-migration`

内环步骤不删；技能按 PHASE-WORKFLOW §8 叠加。

## 必读

- `docs/agent-workflow/PHASE-WORKFLOW.md`
- `docs/PROJECT-AGENT-OVERLAY.md`（V73 真源指针）
- `docs/02-架构.md`（V36）§6.2 Repository + D-2 日期列归一化策略（V73 时区统一方案 A 已落地，本切片审计剩余 UTC 残留字段最终决策）
- `.memory/memory.json`（`next_slice` V74 候选，本切片关闭 V73 时区统一方向所有剩余债务）
- `quantrec/data/schema.py`（V19 docstring L1232-1263 待审计，特别看 L1244-1252 不修正字段列表+L1254-1263 V74 审计结论段待追加）
- `quantrec/data/repository.py`（V73 已改 6 处 SQL，本切片不动）
- `docs/superpowers/plans/2026-07-21-v74-schema-migrations-timezone.md`（V74 V2 计划文档）

## 切片范围

### V74：V73 时区统一方向剩余 UTC 残留字段最终决策（纯文档同步）

**问题**：V73 时区统一方案 A 仅修正 3 个由 SQL `datetime('now')` 写入的 UTC 字段（sessions.finished_at/replay_runs.finished_at/app_settings.updated_at），剩余 5 个 UTC 残留字段（source_posts.created_at/adversarial_reviews.created_at/adversarial_reviews.reviewed_at/schema_migrations.applied_at/...）留 V20+ 单独处理。本切片审计 V20+ 迁移可行性，决策是否新增 V20 迁移脚本。

**审计范围**（V19 docstring 已列）：

| 字段 | 写入位置 | V11 迁移值来源 | +8h 修正可行性 |
|---|---|---|---|
| `source_posts.created_at` | `_v11_insert_source_posts` L936 COALESCE 兜底 | V1 crawled_at（NOT NULL 业务时间戳） | 不可行：COALESCE 兜底永不触发，+8h 破坏业务时间戳 |
| `adversarial_reviews.created_at` | `_v11_insert_adversarial_reviews` L992 COALESCE 兜底 | V1 reviewed_at（NOT NULL 业务时间戳） | 不可行：同上 |
| `adversarial_reviews.reviewed_at` | `_v11_insert_adversarial_reviews` L993 直接取值 | V1 reviewed_at（业务时间戳） | 不可行：业务时间戳禁止 +8h |
| `schema_migrations.applied_at` | `init_db` L1344 VALUES 写入 | `datetime('now')`（V73 前为 UTC，V73 后为 localtime） | 不可行：SQLite TEXT 时间戳无时区信息，无法通过 SQL 区分 UTC vs localtime；V73 后新建 DB 已是 localtime，+8h 会数据损坏 |

**核心决策（P0×1 致命问题驱动）**：

放弃 V20 迁移降级为纯文档同步切片（不升级 SCHEMA_VERSION=19，不新增 V20 迁移脚本，不新增测试）。理由：subagent B P0-1 致命问题——V20 迁移脚本 `WHERE version <= 18` 的 UTC 假设在 V73 后新建 DB 上不成立（V73 后 init_db L1344 已改 `datetime('now','localtime')`，新建 DB 的 V1-V18 applied_at 已是 localtime，无脑 +8h 会导致 localtime 再 +8h 变 +8h 错位数据损坏；SQLite TEXT 时间戳不带时区信息无法通过 SQL 区分 UTC vs localtime）。

3 类 V19 未修正 UTC 残留字段最终决策均不修正：

1. **source_posts.created_at/adversarial_reviews.created_at/reviewed_at 不修正**：V1 表 crawled_at/reviewed_at TEXT NOT NULL 使 COALESCE 兜底永不触发，V11 迁移值=V1 业务时间戳（爬虫抓取时间/人工审核时间），+8h 会破坏业务时间戳
2. **schema_migrations.applied_at 不修正**：SQLite TEXT 时间戳不带时区信息，V20 迁移脚本无法通过 SQL 区分 UTC vs localtime，V73 后新建 DB 的 V1-V18 applied_at 已是 localtime，无脑 +8h 会导致 +8h 错位数据损坏；迁移日志字段不通过 API 暴露，init_db 只用 version 列判定迁移版本，修正收益/风险比不合理

## 改动清单

### V74 实际改动（5 文件，35 insertions / 11 deletions）

- **`quantrec/data/schema.py`**：V19 docstring L1244-1263 追加 V74 审计结论段（追加式不替换历史）+修正 L1247-1248 adversarial_reviews COALESCE 关联事实性错误（L992 COALESCE 写入 created_at 不是 reviewed_at，L993 reviewed_at 直接取值无 COALESCE）+修正 L1249 init_db L1322→L1329 行号偏差（V74-triple-review-fix 进一步修正 L1251/L1259 L1329→L1344）
- **`docs/02-架构.md`**：标题 V36→V37+当前基线 V36→V37+修订历史追加 V37 行+§3 表头 V73→V74+§6.2 D-2 追加 V74 审计结论段
- **`docs/08-开发进度.md`**：修订历史追加 V40 行+当前基线 V73→V74/架构 V36→V37+版本表追加 V74 行
- **`docs/PROJECT-AGENT-OVERLAY.md`**：修订历史追加 V27 行+§2 真源指针 02 V36→V37+08 V73→V74+§4 当前基线 V73→V74+§4 SCHEMA_VERSION 追加 V74 决策附注清理留 V20+ 孤儿引用+§5 阶段顺序追加 V74+§6 阶段顺序表追加 V74 行
- **`docs/superpowers/plans/2026-07-21-v74-schema-migrations-timezone.md`**：V74 V2 计划文档（含 ③ 三路对抗审核 P0×3+P1×8 修正项合入）

## 红线

- 不升级 SCHEMA_VERSION（保持 19）
- 不新增 V20 迁移脚本
- 不新增测试（纯文档同步切片）
- 禁止 +8h 修正业务时间戳（source_posts.created_at/adversarial_reviews.created_at/reviewed_at）
- 禁止 +8h 修正 schema_migrations.applied_at
- 不改前端/不改 API 响应契约/不改 dict+list[dict] 返回类型/不改 DataFrame 归一化/不改 _now_iso 定义/不改 datetime.now 调用/不改 core 层/DB 写入走 Repository/HTTPException 脱敏/CORS 严格白名单

## 内环步骤（agent-workflow PHASE-WORKFLOW §8）

### ① 清理工作区

- 确认基线 `git log --oneline -5` 最新为 `472a9cd V73-timezone-unification`
- 确认 `git status` 无残留改动
- 运行基线测试 `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore` → 预期 1823 passed / 7 deselected / 0 failed
- 确认 SCHEMA_VERSION=19（`.\.venv\Scripts\python -c "from quantrec.data.schema import SCHEMA_VERSION; print(SCHEMA_VERSION)"` → 19）

### ② writing-plans（计划文档）

- 输出 `docs/superpowers/plans/2026-07-21-v74-schema-migrations-timezone.md` 计划文档
- 包含：切片范围/审计表/核心决策/改动清单/红线/退出门禁/3 路对抗审核计划

### ③ 计划审核（3 路并行对抗审核）

- subagent A（架构+代码正确性）：审计 V20 迁移可行性+COALESCE 兜底路径分析
- subagent B（测试+边界）：审计 V20 迁移脚本在 V73 后新建 DB 上的行为+UTC 假设是否成立
- subagent C（文档+契约）：审计 V19 docstring 准确性+行号引用+文档同步状态

### ④ TDD（本切片无新增测试，纯文档同步跳过）

### ⑤ 测试（基线测试验证无回归）

- `.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore` → 预期 1823 passed / 7 deselected（保持不变）

### ⑥ 对抗审核（3 路并行）

- 修复 P0×3 + P1×8（详见 V74 V2 计划文档）
- P0-1：放弃 V20 迁移降级为纯文档同步切片
- P0-2：V19 docstring L1247-1248 COALESCE 关联事实性错误修正
- P0-3：init_db L1322→L1329 行号偏差修正
- P1×8：8 项建议性优化已合入计划文档 V2

### ⑦ 文档同步

- 02-架构.md V36→V37+§6.2 D-2 追加 V74 段
- 08-开发进度.md V39→V40+当前基线 V73→V74+版本表追加 V74 行
- PROJECT-AGENT-OVERLAY.md V26→V27+§2/§4/§5/§6 同步
- memory.json current_slice/completed_slices/baseline_version/next_slice/audit_findings 5 项同步（D41 由 V74-triple-review-fix 追加，本切片未触及 key_decisions）

### ⑧ commit

- `git add` 上述 5 文件
- `git commit -m "V74-schema-migrations-timezone: ..."`
- 退出门禁：1823 passed 保持不变 / 7 deselected 不变 / SCHEMA_VERSION=19 不变

## 备注

- 本切片为 V73 时区统一方向的最终决策切片，关闭所有剩余 UTC 残留字段债务
- 本切片工作量小（纯文档同步+5 处 schema.py docstring 修正），可在一次会话内完成
- 本切片不涉及前端改动、不涉及新功能、不涉及 Repository 代码变更
- 参考 V73 dispatch 实施反馈段（`docs/agent-workflow/dispatches/2026-07-21-v73-timezone-unification-dev.md` 末尾）的 V74 后续切片范围盘点
- 后续 V75 候选：M8b 博主 ASR / 功能切片 / 其他开放债务（TD-8/TD-20/TD-29/TD-33/TD-34/TD-39/TD-44 等）

## 实施反馈（V74 实际执行记录，V74 闭环后追加；V74-triple-review-fix 补全）

### 决策项

放弃 V20 迁移降级为纯文档同步切片（不升级 SCHEMA_VERSION=19 保持不变，不新增 V20 迁移脚本，不新增测试）。基于 V74 前置全量审计+3 路并行对抗审核发现 subagent B P0-1 致命问题：V20 迁移脚本 `WHERE version <= 18` 的 UTC 假设在 V73 后新建 DB 上不成立，决策放弃 V20 迁移。3 类 V19 未修正 UTC 残留字段最终决策均不修正（理由详见切片范围段）。

### 实际新增测试数

0（纯文档同步切片，无新增测试无回归）

### 双门禁实测结果

- **基线测试**：`.\.venv\Scripts\python -m pytest tests/unit -q --tb=no -W ignore` → **1823 passed / 0 failed / 0 error / 0 skipped**（保持 V73 基线不变）
- **7 deselected 不变**
- **SCHEMA_VERSION=19 不变**
- **commit**：`b72fc14` V74-schema-migrations-timezone（5 files changed, 35 insertions, 11 deletions），未 push

### 3 路对抗审核结果

3 路并行对抗审核（subagent A 架构+代码正确性 / subagent B 测试+边界 / subagent C 文档+契约）发现 **P0×3 + P1×8** 全部修复：

- A P0-1：V20 迁移脚本 WHERE version<=18 UTC 假设在 V73 后新建 DB 上不成立致命问题→放弃 V20 迁移
- A P0-2：V19 docstring L1247-1248 COALESCE 关联事实性错误→修正为两条准确描述
- A P0-3：init_db L1322 行号偏差→修正为 L1329
- B/C P1×8：8 项建议性优化已合入计划文档 V2

### V74-triple-review-fix 修复记录

V74-triple-review-fix 切片追加修复：

- **P0-1**：创建本 V74 dispatch 文件（V74 commit 未落盘 dispatch，违反 V70/V71/V72/V73 每切片必落盘惯例）
- **P0-2**：memory.json key_decisions 追加 D41 条目（V74 commit 未触及 key_decisions，D40 仍为最后一条）
- **P0-3**：V73 dispatch L381-383 实施反馈段空占位符补全（V73 已闭环但反馈段未填写）
- **P1-1**：schema.py V19 docstring L1251/L1259 `init_db L1329`→`L1344` 行号偏差修正（L1329 是 docstring 行，L1344 才是 VALUES SQL 语句行）

### 真机三重门结果（全 PASS）

- **第一门 API 200**：9 端点全 200（GET /api/system/status + schema_version=19 + db_healthy=true / GET /api/data/equity-source / GET /api/recommendations/today / GET /api/chips/peaks?limit=5 / GET /api/risks/summary / GET /api/alerts / GET /api/knowledge/docs / GET /api/fundamentals/600000/holdings / GET /api/fundamentals/600000/ratings）
- **第二门 CORS 严格白名单**：白名单源 `http://127.0.0.1:8000` GET 请求带 Origin 头 → 响应含 `Access-Control-Allow-Origin: http://127.0.0.1:8000`；非法源 `http://evil.example.com` → 响应不含 ACAO
- **第三门 HTML 静态结构 + API 功能验证**：HTML 7 关键元素全存在（sidebar / riskbar / id="t-dashboard" / id="btn-refresh" / app-search / footer）

### V75 后续切片范围盘点

V74 纯文档同步切片关闭 V73 时区统一方向所有剩余债务，不再开 V20+ 迁移切片处理 UTC 残留字段。V75 候选：

- **M8b 博主 ASR**（V1.1 候选，依赖外部 ASR 服务）
- **功能切片**（待需求澄清）
- **TD-8/TD-20/TD-29/TD-33/TD-34/TD-39/TD-44 等开放债务**
