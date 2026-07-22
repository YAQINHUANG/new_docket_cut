# Agent 任务：new_docket_cut v5.26 — v5.25 5 维度审核 8 项 P2 defer 收尾 + code-review-bugfix 工作流 + 真机测试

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
5. 基线：`AGENTS.md` V118 / `CHANGELOG.md` `[v5.25]` / v5.25 五份分维度对抗审核报告：
   - `docs/review-v5.25-adversarial-correctness.md`（0 P0 / 1 P1 已修复 / 2 P2 defer v5.26）
   - `docs/review-v5.25-adversarial-security.md`（0 P0 / 0 P1 / 2 P2 defer v5.26 + 1 N/A）
   - `docs/review-v5.25-adversarial-performance.md`（0 P0 / 0 P1 / 3 P2 可接受现状）
   - `docs/review-v5.25-adversarial-test-coverage.md`（0 P0 / 0 P1 / 8 P2：4 已修复 + 4 defer v5.26）
   - `docs/review-v5.25-adversarial-docs-ui-drift.md`（0 P0 / 0 P1 / 2 P2 已修复）
6. v5.25 主报告：`docs/review-v5.25-report.md`（§3.4 v5.26 待办登记 8 项 P2 defer）

**勿** 重新审核 v5.20-v5.25 已闭合的 P0/P1 项。
**勿** 提交 `cookies.txt`；**勿** 向 5555 推送 apk 安装。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.25**（HEAD `092fe56`，v5.24 5 维度审核 28 项 P2 defer 收尾 + truncateForLog helper 抽取已交付） |
| 本轮 | **v5.26** v5.25 5 维度审核 8 项 P2 defer 收尾 + code-review-bugfix 工作流 + 真机测试 |
| 禁止 | resume POC、动态超时、历史「仅失败」筛选、削弱 P-06、L-11 APK 真机构建、提交 `cookies.txt`、向 5555 推送 apk 安装 |
| Git 约束 | 不主动执行 git 操作；仅在用户明确要求时 commit；不 push |
| 代码风格 | 注释中文 / 用户文案中文 / 标识符英文 / commit message 中文 |
| 测试命令 | Go 测试需加 `-tags test` |

---

## 2. 范围与重心

### 2.1 本轮必须做（8 项 P2 defer，按维度分组）

#### A. 正确性维度（2 项 defer）

| ID | 文件 | 任务 |
|----|------|------|
| P2-CORR-v5.25-1 | `internal/api/ai_plan_shutdown_test.go` | `TestShutdownCtxCheckAllFourPaths` 源码计数脆弱性：`strings.Count` 会把注释中 `s.shutdownCtx.Err()` 字面量也计入。**修复**：改为行扫描 + 跳过注释行（`strings.HasPrefix(strings.TrimSpace(line), "//")`） |
| P2-CORR-v5.25-2 | `scripts/verify_no_test_helpers_selftest.sh:44` | `tail -n +2` 删除首行假设脆弱。**修复**：改为 `sed '/^\/\/go:build test$/d'` 精确删除 |

#### B. 安全维度（2 项 defer，与 A 重叠）

| ID | 文件 | 任务 |
|----|------|------|
| P2-CORR-NEW-1 | `scripts/verify_no_test_helpers_selftest.sh:44` | 与 P2-CORR-v5.25-2 合并修复 |
| P2-CORR-NEW-2 | `scripts/verify_no_test_helpers_selftest.sh:30-35` | `cleanup()` 未检测 `cp` 返回值。**修复**：`cp` 后加 `\|\| { echo "cp failed"; cleanup; exit 1; }` |

#### C. 测试覆盖维度（4 项 defer）

| ID | 文件 | 测试名 | 覆盖点 |
|----|------|--------|--------|
| P2-V25-TC-1 | `internal/api/ai_plan_async_test.go` | `TestPanicPathLogTruncation` | 用 `log.SetOutput(bytes.Buffer)` 捕获日志，验证 panic 路径 `log.Printf` 的 `r` 截断至 500 字符 |
| P2-V25-TC-2 | `internal/api/ai_plan_async_test.go` | 改造 `TestMarshalFailureLastErrorTruncation` | 改用 `errors.New(strings.Repeat("X", 600))` mock，验证截断后 ≤ 500 字符 |
| P2-V25-TC-5 | `web/src/EditorPage.test.tsx` | 新增 `setLastError` 文案断言测试 | 验证 AI 计划生成失败时 `setLastError` 文案含「失败」+「重试」 |
| P2-V25-TC-7 | `internal/api/ai_plan_async_test.go` + `ai_plan_shutdown_test.go` | 评估 + 加注释 | 说明 3 个 marshal 测试覆盖点差异（panic vs shutdownCtx vs 截断） |

### 2.2 必须做：5 维度对抗审核（v5.26 改动范围）

完成 A/B/C 全部修改后，对 v5.26 改动做 5 维度并行审核：

| 维度 | 输出 |
|------|------|
| 安全 | `docs/review-v5.26-adversarial-security.md` |
| 正确性 | `docs/review-v5.26-adversarial-correctness.md` |
| 性能 | `docs/review-v5.26-adversarial-performance.md` |
| 测试覆盖 | `docs/review-v5.26-adversarial-test-coverage.md` |
| 文档/UI 一致性 | `docs/review-v5.26-adversarial-docs-ui-drift.md` |

汇总主报告：`docs/review-v5.26-report.md`

### 2.3 不在本轮范围

- resume / 规格 §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选
- L-11 APK 真机构建
- 需求文档/UI 原型图变更
- v5.20-v5.25 已闭合的 P0/P1 项重审
- v5.25 报告中已标记「可接受现状」或「N/A」的项（PERF-P2-25-1/2/3 + P2-SAFE-3）

---

## 3. 实施顺序（code-review-bugfix 6 阶段 + TDD）

1. **阶段 1 确定范围**：读取 v5.25 五份分维度报告，确认 8 项 P2 defer 清单
2. **阶段 2 结构化审核**：对每项 P2 做根因分析
3. **阶段 3 分级问题**：按修复难度分级
4. **阶段 4 RED**：先写失败测试（P2-V25-TC-1/2/5）
5. **阶段 5 GREEN → REFACTOR**：
   - A/B：P2-CORR-v5.25-1 计数过滤 → P2-CORR-v5.25-2 + P2-CORR-NEW-1 sed 精确删除 → P2-CORR-NEW-2 cp 错误处理
   - C：P2-V25-TC-1 log 截断测试 → P2-V25-TC-2 mock 600 字符 → P2-V25-TC-5 前端文案测试 → P2-V25-TC-7 评估 + 注释
6. **阶段 6 重新审核**：5 维度并行对抗审核
7. **阶段 7 全量验证**：
   - `go test -tags test ./... -short` 13 包全绿
   - `cd web && npx vitest run` 全绿（基线 782 + 新增 ~4）
   - `cd web && npx tsc -b` 零错误
   - `cd web && npx vite build` 成功
8. **阶段 8 Docker 真机冒烟**（详见 §5）
9. **阶段 9 浏览器真机抽查**（详见 §5）
10. **阶段 10 文档同步**：CHANGELOG `[v5.26]` / AGENTS V119 / CLAUDE V119 / 路线图 V58 / PWA sw.js `v5.26-pwa-20260722` / pwa.test.ts allowedPrefixes 追加 `v5.26-pwa-`
11. **阶段 11 主报告**：`docs/review-v5.26-report.md`
12. **阶段 12 commit**（用户未禁止时）：排除 `cookies.txt` 与 `docs/test-results-*.txt`；不 push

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
$createBody = '{"name":"v526_smoke"}'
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

1. **AI 计划生成流程未回归**：进入项目 → 点击「生成 AI 计划」→ 按钮显示「生成中...」→ 失败显示「AI 计划生成失败」+「重试」按钮
2. **unmount 防泄漏**：AI 计划生成中切到其他项目 → 控制台无 React 警告 → Network 面板轮询请求立即停止
3. **存储管理面板**：设置 → 存储 → 触发「清理 AI 计划」→ toast 显示「已清理 N 条」→ 快速二次点击无副作用
4. **导出流程未回归**：导出项目 → 进度推送正常 → 取消按钮可用 → 历史列表正常
5. **PWA 缓存更新**：DevTools → Application → Service Workers → 验证 `v5.26-pwa-20260722` 已激活

### 4.3 测试通过判据

- Docker 冒烟 10 步全 PASS
- 浏览器抽查 5 项全 PASS
- 全量 `go test -tags test` / `vitest` / `tsc -b` / `vite build` 全绿
- 5 维度对抗审核 0 P0 / 0 P1
- 文档同步：CHANGELOG `[v5.26]` / AGENTS V119 / CLAUDE V119 / 路线图 V58
- PWA `sw.js` CACHE_NAME 升级为 `v5.26-pwa-20260722`

---

## 5. 验收标准

1. **P2 修复**：A/B/C 部分 8 项 P2 全部处理
2. **测试补全**：C 部分 4 项测试补全全部完成；后端新增/改造 ≥ 2 个、前端新增 ≥ 1 个
3. **对抗审核**：5 份分维度报告 + 主报告齐全
4. **零 P0/P1**：所有新发现 P0/P1 已就地修复 + 配套回归测试
5. **全量测试**：`go test -tags test ./... -short` 13 包全绿；`cd web && npx vitest run` 全绿（≥ 786）；`npx tsc -b` 零错误；`npx vite build` 成功
6. **Docker 真机冒烟**：10 步全 PASS
7. **浏览器真机抽查**：5 项全 PASS
8. **PWA**：`sw.js` CACHE_NAME 升级为 `v5.26-pwa-20260722`
9. **文档同步**：CHANGELOG `[v5.26]` / AGENTS V119 / CLAUDE V119 / 路线图 V58
10. **commit**（用户未禁止时）：commit message 中文；排除 `cookies.txt` 与 `docs/test-results-*.txt`；不 push
