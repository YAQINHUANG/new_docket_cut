# Agent 任务：new_docket_cut v5.27 — v5.26 5 维度审核 7 项 P2 defer 收尾 + 评估 tag v2.1 时机 + code-review-bugfix 工作流 + 真机测试

工作区：`E:\Qin\ai\new_docket_cut`
语言：中文注释 / 中文用户文案 / 中文 commit message
**agent-workflow**：`codex-engineering-workflows` → **`code-review-bugfix`** 6 阶段
Subagent 模型：**优先 `cursor-grok-4.5-high-fast`**；失败回退 `composer-2.5-fast`。

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\huang\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\huang\.agents\skills\codex-engineering-workflows\SKILL.md` + `references/code-review-bugfix.md`
3. `C:\Users\huang\.claude\skills\test-driven-development\SKILL.md`
4. 方法论清单：`docs/superpowers/audit-checklist.md`
5. 基线：`AGENTS.md` V119 / `CHANGELOG.md` `[v5.26]` / v5.26 五份分维度对抗审核报告：
   - `docs/review-v5.26-adversarial-security.md`（0 P0 / 0 P1 / 2 P2：1 已修复 + 1 defer）
   - `docs/review-v5.26-adversarial-correctness.md`（0 P0 / 0 P1 / 2 P2 defer）
   - `docs/review-v5.26-adversarial-performance.md`（0 P0 / 0 P1 / 2 P2 可接受现状）
   - `docs/review-v5.26-adversarial-test-coverage.md`（0 P0 / 1 P1 已修复 / 7 P2：1 已修复 + 6 defer）
   - `docs/review-v5.26-adversarial-docs-ui-drift.md`（0 P0 / 0 P1 / 2 P2 已修复）
6. v5.26 主报告：`docs/review-v5.26-report.md`（§9 v5.27 待办登记 7 项 P2 defer）

**勿** 重新审核 v5.20-v5.26 已闭合的 P0/P1 项。
**勿** 提交 `cookies.txt`；**勿** 向 5555 推送 apk 安装。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.26**（HEAD `5edc146`，v5.25 8 项 P2 defer 收尾，本轮无生产代码变更） |
| 本轮 | **v5.27** v5.26 5 维度审核 7 项 P2 defer 收尾 + 评估 tag v2.1 时机 + code-review-bugfix + 真机测试 |
| 禁止 | resume POC、动态超时、历史「仅失败」筛选、削弱 P-06、L-11 APK 真机构建、提交 `cookies.txt`、向 5555 推送 apk 安装 |
| Git 约束 | 不主动执行 git 操作；仅在用户明确要求时 commit；不 push |
| 代码风格 | 注释中文 / 用户文案中文 / 标识符英文 / commit message 中文 |
| 测试命令 | Go 测试需加 `-tags test` |
| 关键背景 | v5.20-v5.26 连续 7 轮均为 P2 收尾（无新功能），v5.26 主报告 §8 称「可直接 tag」。需评估是否到了 tag v2.1 的时机 |

---

## 2. 范围与重心

### 2.1 本轮必须做（7 项 P2 defer 收尾 + tag v2.1 评估）

#### A. P2 defer 收尾（7 项，按 v5.26 主报告 §9）

| ID | 维度 | 文件 | 任务 | 评估 |
|----|------|------|------|------|
| P2-V26-SEC-2 / P2-CORR-v5.26-1 | 安全/正确性 | `scripts/verify_no_test_helpers_selftest.sh:56` | cleanup 加 `[ -s "$BACKUP_FILE" ]` 非空检查：备份文件为空时不恢复（避免空覆盖）。 | < 5 行改动 |
| P2-CORR-v5.26-2 / P2-V26-TC-1 | 正确性/测试覆盖 | `internal/api/ai_plan_shutdown_test.go:474` | `UpdateAIPlanResult` 计数同步改为行扫描（与 P2-CORR-v5.25-1 同模式，`strings.Count` → 行扫描跳注释）。 | < 15 行改动 |
| P2-V26-TC-2 | 测试覆盖 | `internal/api/ai_plan_shutdown_test.go` | 行扫描跳过多行注释块：当前仅跳 `//` 单行注释，`/* ... */` 块注释内匹配会虚高。**修复**：加多行注释块状态机。 | < 20 行改动 |
| P2-V26-TC-3 | 测试覆盖 | `internal/api/ai_plan_async_test.go` | TC-1 验证 planID 参数格式：`TestPanicPathLogTruncation` 断言 planID > 0 且为整数。 | < 5 行改动 |
| P2-V26-TC-4 | 测试覆盖 | `scripts/verify_no_test_helpers_selftest.sh` | sed 匹配复杂 build tag 形式：当前 `sed '/^\/\/go:build test$/d'` 仅匹配精确行，`//go:build test` 后有空格或 tab 会漏。**修复**：改为 `sed '/^\/\/go:build[[:space:]]\+test/d'`。 | < 5 行改动 |
| P2-V26-TC-5 | 测试覆盖 | `web/src/EditorPage.test.tsx` | TC-5 测试「未知错误」回退文案：当 `plan.last_error` 为空时验证 `setLastError` 文案含「未知错误」。 | < 20 行改动 |
| P2-V26-TC-6 | 测试覆盖 | `scripts/verify_no_test_helpers_selftest.sh` | Windows verify 脚本检测泄漏：Windows Go 链接器死码消除导致 `go tool nm` 无法检测。**修复**：加 `GOOS=linux` 交叉编译检测分支，或文档注明 Windows 限制 + Linux/Docker 验证。**推荐**：加 `GOOS=linux go build` 交叉编译分支。 | < 15 行改动 |

#### B. tag v2.1 时机评估（必须做）

v5.20-v5.26 连续 7 轮 P2 收尾，无新功能开发。项目最后 tag 为 v1.9（V34）→ v2.0（V34）。需评估：

1. **v5.20-v5.26 改动汇总**：AI 计划异步任务化（v5.20）+ 7 轮 P2 对抗审核收尾（v5.20-v5.26）
2. **用户可见变更**：AI 计划生成从同步 65s 阻塞改为异步 202+轮询 + 失败可重试 + 2min 超时
3. **生产代码变更量**：v5.20 核心（api.go ~100 行 + store.go ~50 行 + main.go ~5 行）+ v5.20-v5.26 后续均为测试/脚本/文档
4. **评估结论**：在 `docs/review-v5.27-report.md` §6 给出 tag 建议（推荐 tag v2.1 或 defer）
5. **tag 操作**：若评估结论为推荐 tag，需在报告末尾明确写「建议用户执行 `git tag v2.1`」，**不主动执行 tag**

#### C. 5 维度对抗审核（v5.27 改动范围）

完成 A 部分修改后，对 v5.27 改动做 5 维度并行审核：

| 维度 | 重心 | 输出 |
|------|------|------|
| 安全 | selftest.sh 非空检查是否引入新问题；GOOS=linux 交叉编译分支是否影响脚本可移植性 | `docs/review-v5.27-adversarial-security.md` |
| 正确性 | P2-CORR-v5.26-2 计数同步是否一致；P2-V26-TC-2 多行注释状态机是否正确；P2-V26-TC-4 sed 匹配是否过宽 | `docs/review-v5.27-adversarial-correctness.md` |
| 性能 | GOOS=linux 交叉编译开销；多行注释状态机对测试速度影响 | `docs/review-v5.27-adversarial-performance.md` |
| 测试覆盖 | P2-V26-TC-3/5 断言强度；P2-V26-TC-6 Windows 限制是否充分文档化；本轮新增测试的断言强度 | `docs/review-v5.27-adversarial-test-coverage.md` |
| 文档/UI 一致性 | 本轮 CHANGELOG/AGENTS/CLAUDE/路线图是否同步；需求文档 L-06 是否需要更新；tag v2.1 评估是否充分 | `docs/review-v5.27-adversarial-docs-ui-drift.md` |

汇总主报告：`docs/review-v5.27-report.md`

### 2.2 不在本轮范围

- resume / 规格 §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选
- L-11 APK 真机构建
- 需求文档/UI 原型图变更
- v5.20-v5.26 已闭合的 P0/P1 项重审
- v5.26 报告中已标记「可接受现状」的项

---

## 3. 实施顺序（code-review-bugfix 6 阶段 + TDD）

1. **阶段 1 确定范围**：读取 v5.26 五份分维度报告，确认 7 项 P2 defer 清单 + tag v2.1 评估任务
2. **阶段 2 结构化审核**：对每项 P2 做根因分析
3. **阶段 3 分级问题**：按修复难度分级
4. **阶段 4 RED**：先写失败测试（P2-V26-TC-3/5）
5. **阶段 5 GREEN → REFACTOR**：
   - P2-V26-SEC-2 / P2-CORR-v5.26-1：cleanup 非空检查
   - P2-CORR-v5.26-2 / P2-V26-TC-1：UpdateAIPlanResult 计数行扫描
   - P2-V26-TC-2：多行注释块状态机
   - P2-V26-TC-3：planID 参数格式断言
   - P2-V26-TC-4：sed 匹配宽松化
   - P2-V26-TC-5：未知错误回退文案测试
   - P2-V26-TC-6：GOOS=linux 交叉编译分支
6. **阶段 6 重新审核**：5 维度并行对抗审核
7. **阶段 7 全量验证**：
   - `go test -tags test ./... -short` 13 包全绿
   - `cd web && npx vitest run` 全绿（基线 783 + 新增 ~2）
   - `cd web && npx tsc -b` 零错误
   - `cd web && npx vite build` 成功
8. **阶段 8 Docker 真机冒烟**（详见 §4）
9. **阶段 9 浏览器真机抽查**（详见 §4）
10. **阶段 10 文档同步**：CHANGELOG `[v5.27]` / AGENTS V120 / CLAUDE V120 / 路线图 V59 / PWA sw.js `v5.27-pwa-20260722` / pwa.test.ts allowedPrefixes 追加 `v5.27-pwa-`
11. **阶段 11 tag v2.1 评估**：在主报告 §6 写出评估结论
12. **阶段 12 主报告**：`docs/review-v5.27-report.md`
13. **阶段 13 commit**（用户未禁止时）：排除 `cookies.txt` 与 `docs/test-results-*.txt`；不 push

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
$createBody = '{"name":"v527_smoke"}'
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

# 10. verify_no_test_helpers_selftest.sh（含 GOOS=linux 交叉编译分支）
bash scripts/verify_no_test_helpers_selftest.sh
# 期望：exit 0
```

### 4.2 浏览器真机抽查（必须 PASS）

1. **AI 计划生成流程未回归**：进入项目 → 点击「生成 AI 计划」→ 按钮显示「生成中...」→ 失败显示「AI 计划生成失败」+「重试」
2. **unmount 防泄漏**：AI 计划生成中切到其他项目 → 控制台无 React 警告 → Network 面板轮询请求立即停止
3. **存储管理面板**：设置 → 存储 → 触发「清理 AI 计划」→ toast 显示「已清理 N 条」→ 快速二次点击无副作用
4. **导出流程未回归**：导出项目 → 进度推送正常 → 取消按钮可用 → 历史列表正常
5. **PWA 缓存更新**：DevTools → Application → Service Workers → 验证 `v5.27-pwa-20260722` 已激活

### 4.3 测试通过判据

- Docker 冒烟 10 步全 PASS
- 浏览器抽查 5 项全 PASS
- 全量 `go test -tags test` / `vitest` / `tsc -b` / `vite build` 全绿
- 5 维度对抗审核 0 P0 / 0 P1
- 文档同步：CHANGELOG `[v5.27]` / AGENTS V120 / CLAUDE V120 / 路线图 V59
- PWA `sw.js` CACHE_NAME 升级为 `v5.27-pwa-20260722`
- tag v2.1 评估结论写入主报告 §6

---

## 5. 验收标准

1. **P2 修复**：7 项 P2 defer 全部处理（实施或评估标记 N/A）
2. **tag v2.1 评估**：主报告 §6 含评估结论（推荐 tag 或 defer，附理由）
3. **对抗审核**：5 份分维度报告 + 主报告齐全
4. **零 P0/P1**：所有新发现 P0/P1 已就地修复 + 配套回归测试
5. **全量测试**：`go test -tags test ./... -short` 13 包全绿；`cd web && npx vitest run` 全绿（≥ 785）；`npx tsc -b` 零错误；`npx vite build` 成功
6. **Docker 真机冒烟**：10 步全 PASS
7. **浏览器真机抽查**：5 项全 PASS
8. **PWA**：`sw.js` CACHE_NAME 升级为 `v5.27-pwa-20260722`
9. **文档同步**：CHANGELOG `[v5.27]` / AGENTS V120 / CLAUDE V120 / 路线图 V59
10. **commit**（用户未禁止时）：commit message 中文；排除 `cookies.txt` 与 `docs/test-results-*.txt`；不 push；**不主动 tag**
