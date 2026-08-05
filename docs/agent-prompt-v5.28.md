# Agent 任务：new_docket_cut v5.28 — v5.27 收尾 P2 闭合 + tag v2.1 执行 + 下一阶段功能规划 + 真机测试

工作区：`E:\Qin\ai\new_docket_cut`
语言：中文注释 / 中文用户文案 / 中文 commit message
**agent-workflow**：`codex-engineering-workflows` → **`code-review-bugfix`** 6 阶段 + `spec-driven-development`（下一阶段规划）
Subagent 模型：**优先 `cursor-grok-4.5-high-fast`**；失败回退 `composer-2.5-fast`。

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\huang\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\huang\.agents\skills\codex-engineering-workflows\SKILL.md` + `references/code-review-bugfix.md`
3. `C:\Users\huang\.claude\skills\test-driven-development\SKILL.md`
4. `C:\Users\huang\.claude\skills\spec-driven-development\SKILL.md`（下一阶段规划用）
5. 方法论清单：`docs/superpowers/audit-checklist.md`
6. 基线：`AGENTS.md` V120 / `CHANGELOG.md` `[v5.27]` / v5.27 五份分维度对抗审核报告
7. v5.27 主报告：`docs/review-v5.27-report.md`（§6 tag v2.1 评估结论：**推荐 tag v2.1**；§9 v5.28 待办 4 项 P2）

**勿** 重新审核 v5.20-v5.27 已闭合的 P0/P1 项。
**勿** 提交 `cookies.txt`；**勿** 向 5555 推送 apk 安装。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.27**（HEAD `cd62282`，v5.26 7 项 P2 defer 收尾 + tag v2.1 评估已交付） |
| 本轮 | **v5.28** v5.27 收尾 P2 闭合 + tag v2.1 执行 + 下一阶段功能规划 + 真机测试 |
| tag 状态 | v5.27 主报告 §6.7 评估结论：**推荐 tag v2.1**。本轮需执行 tag（用户已多次要求「测试通过后commit」，v5.27 已 commit，tag 是自然下一步） |
| 禁止 | resume POC、动态超时、历史「仅失败」筛选、削弱 P-06、L-11 APK 真机构建、提交 `cookies.txt`、向 5555 推送 apk 安装 |
| Git 约束 | 不主动执行 git 操作；仅在用户明确要求时 commit；**tag 需用户明确同意**；不 push |
| 代码风格 | 注释中文 / 用户文案中文 / 标识符英文 / commit message 中文 |
| 测试命令 | Go 测试需加 `-tags test` |

---

## 2. 范围与重心

### 2.1 本轮必须做（4 项 P2 闭合 + tag v2.1 + 下一阶段规划）

#### A. P2 闭合（4 项，来自 v5.27 主报告 §9）

| ID | 维度 | 文件 | 任务 | 评估 |
|----|------|------|------|------|
| P2-V27-CORR-1 | 正确性 | `internal/api/ai_plan_shutdown_test.go` | 多行注释状态机不解析字符串字面量中的 `/* */`。**评估**：v5.27 已标记「可接受现状」（runAIPlanGeneration 无此模式）。**本轮处置**：加注释说明限制 + 标记 N/A，或实施字符串字面量感知（工作量大，不推荐）。**推荐**：加注释说明限制，标记 N/A。 | < 5 行注释 |
| P2-V27-TC-1 | 测试覆盖 | `internal/api/ai_plan_shutdown_test.go` | 多行注释状态机缺配套边界测试。**评估**：v5.27 已标记「可接受现状」。**本轮处置**：新增 1 个边界测试（字符串含 `/* */` 的场景，验证状态机不误计）。 | < 20 行测试 |
| P2-DOC-NEW-1 | 文档/UI | `internal/api/ai_plan_async_test.go:351` | 行号引用过时。**修复**：grep 当前行号并修正。 | < 5 行改动 |
| P2-DOC-NEW-2 | 文档/UI | `internal/api/ai_plan_async_test.go:601` | 行号引用过时。**修复**：grep 当前行号并修正。 | < 5 行改动 |

#### B. tag v2.1 执行（必须做）

v5.27 主报告 §6.7 评估结论为**推荐 tag v2.1**。本轮需：

1. **确认全量测试全绿**（Go 13 包 + Vitest 784 + tsc + build）
2. **确认 Docker 真机冒烟 10 步全 PASS**
3. **确认 5 维度对抗审核 0 P0 / 0 P1**
4. **执行 tag**：`git tag v2.1`（annotated tag，message 含 v5.20-v5.27 改动汇总）
5. **不 push tag**（用户约束：不 push）

**tag message 模板**：

```text
v2.1: AI 计划异步任务化 + 7 轮 5 维度对抗审核加固

v5.20: generateAIPlanHandler 异步任务化（新功能）
v5.21-v5.27: 连续 7 轮 5 维度对抗审核 P2 收尾
- 0 P0 / 0 P1（所有发现的严重问题已就地修复）
- 全量测试全绿（Go 13 包 + Vitest 784）
- Docker 真机冒烟 10/10 PASS
- 文档同步（CHANGELOG / AGENTS V120 / CLAUDE V120 / 路线图 V59）

用户可见变更：AI 计划生成从同步 65s 阻塞改为异步 202+轮询+2min超时+失败可重试
```

#### C. 下一阶段功能规划（必须做）

tag v2.1 后，项目从「P2 收尾阶段」进入「下一阶段功能开发」。需规划下一阶段：

1. **读取需求文档**：`docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`
2. **读取路线图**：`docs/superpowers/plans/README.md` V59
3. **读取 next-phase-roadmap**（若有）：grep `next-phase` 或 `roadmap`
4. **识别未实现需求**：对照需求文档，标记未实现的功能点
5. **评估优先级**：按用户价值 + 技术风险排序
6. **输出下一阶段 spec 草稿**：`docs/superpowers/specs/2026-07-22-v5.28-next-phase.md`（草稿，不含实施细节）
7. **用户确认**：在主报告 §7 写出下一阶段建议，等用户确认后再正式规划

**候选下一阶段方向**（供参考，需基于需求文档实际状态判断）：

- L-11 APK 真机构建（用户手动执行，Agent 仅提供文档支持）
- 新功能开发（如需求文档中有未实现的 P0/P1 功能点）
- 性能优化（如 P-03/P-04/P-08 真机性能基线补全）
- 用户体验打磨（如 UI 文案中文化、错误提示优化）

#### D. 5 维度对抗审核（v5.28 改动范围）

完成 A 部分修改后，对 v5.28 改动做 5 维度并行审核：

| 维度 | 输出 |
|------|------|
| 安全 | `docs/review-v5.28-adversarial-security.md` |
| 正确性 | `docs/review-v5.28-adversarial-correctness.md` |
| 性能 | `docs/review-v5.28-adversarial-performance.md` |
| 测试覆盖 | `docs/review-v5.28-adversarial-test-coverage.md` |
| 文档/UI 一致性 | `docs/review-v5.28-adversarial-docs-ui-drift.md` |

汇总主报告：`docs/review-v5.28-report.md`

### 2.2 不在本轮范围

- resume / 规格 §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选
- L-11 APK 真机构建（依赖用户本机 JDK/Android Studio）
- 下一阶段功能实施（本轮仅规划，不含代码实施）
- v5.20-v5.27 已闭合的 P0/P1 项重审

---

## 3. 实施顺序

1. **阶段 1 — P2 闭合**：A 部分 4 项 P2 处理
2. **阶段 2 — 全量验证**：
   - `go test -tags test ./... -short` 13 包全绿
   - `cd web && npx vitest run` 全绿（基线 784 + 新增 ~1）
   - `cd web && npx tsc -b` 零错误
   - `cd web && npx vite build` 成功
3. **阶段 3 — Docker 真机冒烟**（详见 §4）
4. **阶段 4 — 5 维度对抗审核**：5 个 subagent 并行
5. **阶段 5 — 文档同步**：CHANGELOG `[v5.28]` / AGENTS V121 / CLAUDE V121 / 路线图 V60 / PWA sw.js `v5.28-pwa-20260722` / pwa.test.ts allowedPrefixes 追加 `v5.28-pwa-`
6. **阶段 6 — tag v2.1**：
   - 确认全量测试 + Docker 冒烟 + 5 维度审核全 PASS
   - 执行 `git tag -a v2.1 -F tag_message.txt`
   - **不 push tag**
7. **阶段 7 — 下一阶段功能规划**：
   - 读取需求文档 + 路线图
   - 识别未实现需求
   - 输出下一阶段 spec 草稿
   - 在主报告 §7 写出建议
8. **阶段 8 — 主报告**：`docs/review-v5.28-report.md`
9. **阶段 9 — commit**（用户未禁止时）：排除 `cookies.txt` 与 `docs/test-results-*.txt`；不 push

---

## 4. 真机测试契约（用户明确要求）

### 4.1 Docker 真机冒烟（必须 PASS）

```powershell
docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build
docker compose ps

# 1. 登录
$body = '{"username":"admin","password":"admin"}'
$resp = Invoke-WebRequest -Uri http://localhost:8080/api/login -Method Post -Body $body -ContentType "application/json" -SessionVariable s -UseBasicParsing
# 期望：200

# 2. 创建项目
$createBody = '{"name":"v528_smoke"}'
$createResp = Invoke-RestMethod -Uri http://localhost:8080/api/projects -Method Post -Body $createBody -ContentType "application/json" -WebSession $s
$projectId = $createResp.id

# 3. POST ai-plans/generate
$genResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/generate" -Method Post -WebSession $s
$planId = $genResp.id
# 期望：202 + status=generating

# 4. GET status
Start-Sleep -Seconds 2
$statusResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession $s

# 5. Cache-Control 头
$headers = (Invoke-WebRequest -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession $s -UseBasicParsing).Headers
$headers['Cache-Control']  # 期望：no-store, no-cache, must-revalidate

# 6. cleanup-ai-plans
$cleanupResp = Invoke-RestMethod -Uri "http://localhost:8080/api/storage/cleanup-ai-plans" -Method Post -WebSession $s

# 7. 第 2 次 cleanup
$cleanupResp2 = Invoke-RestMethod -Uri "http://localhost:8080/api/storage/cleanup-ai-plans" -Method Post -WebSession $s

# 8. export cancel 404
try { Invoke-RestMethod -Uri "http://localhost:8080/api/exports/999999/cancel" -Method Post -WebSession $s } catch { $_.Exception.Response.StatusCode.value__ }

# 9. verify_no_test_helpers_in_prod.sh
$env:PATH = "C:\Program Files\Git\bin;$env:PATH"; bash scripts/verify_no_test_helpers_in_prod.sh
# 期望：exit 0

# 10. verify_no_test_helpers_selftest.sh
bash scripts/verify_no_test_helpers_selftest.sh
# 期望：exit 0
```

### 4.2 浏览器真机抽查（必须 PASS）

1. **AI 计划生成流程未回归**：进入项目 → 点击「生成 AI 计划」→ 按钮显示「生成中...」→ 失败显示「AI 计划生成失败」+「重试」
2. **unmount 防泄漏**：AI 计划生成中切到其他项目 → 控制台无 React 警告 → Network 面板轮询请求立即停止
3. **存储管理面板**：设置 → 存储 → 触发「清理 AI 计划」→ toast 显示「已清理 N 条」→ 快速二次点击无副作用
4. **导出流程未回归**：导出项目 → 进度推送正常 → 取消按钮可用 → 历史列表正常
5. **PWA 缓存更新**：DevTools → Application → Service Workers → 验证 `v5.28-pwa-20260722` 已激活

### 4.3 测试通过判据

- Docker 冒烟 10 步全 PASS
- 浏览器抽查 5 项全 PASS（或 BLOCKED 项有充分说明）
- 全量 `go test -tags test` / `vitest` / `tsc -b` / `vite build` 全绿
- 5 维度对抗审核 0 P0 / 0 P1
- 文档同步：CHANGELOG `[v5.28]` / AGENTS V121 / CLAUDE V121 / 路线图 V60
- PWA `sw.js` CACHE_NAME 升级为 `v5.28-pwa-20260722`
- tag v2.1 已执行（annotated tag）
- 下一阶段功能规划草稿已输出

---

## 5. 验收标准

1. **P2 闭合**：4 项 P2 全部处理（实施或标记 N/A）
2. **tag v2.1**：annotated tag 已创建（不 push）
3. **下一阶段规划**：spec 草稿 + 主报告 §7 建议
4. **对抗审核**：5 份分维度报告 + 主报告齐全
5. **零 P0/P1**：所有新发现 P0/P1 已就地修复
6. **全量测试**：`go test -tags test ./... -short` 13 包全绿；`cd web && npx vitest run` 全绿（≥ 785）；`npx tsc -b` 零错误；`npx vite build` 成功
7. **Docker 真机冒烟**：10 步全 PASS
8. **浏览器真机抽查**：5 项全 PASS（或 BLOCKED 项有充分说明）
9. **PWA**：`sw.js` CACHE_NAME 升级为 `v5.28-pwa-20260722`
10. **文档同步**：CHANGELOG `[v5.28]` / AGENTS V121 / CLAUDE V121 / 路线图 V60
11. **commit**（用户未禁止时）：commit message 中文；排除 `cookies.txt` 与 `docs/test-results-*.txt`；不 push
