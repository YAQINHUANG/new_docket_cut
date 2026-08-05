# Agent 任务：new_docket_cut v5.21 — v5.20 P2 收尾 + 测试覆盖补全 + 文档对齐 + 5 维度对抗审核 + 真机测试

工作区：`E:\Qin\ai\new_docket_cut`
语言：中文注释 / 中文用户文案 / 中文 commit message
**agent-workflow**：`using-agent-skills` 阶段路由 + `codex-engineering-workflows` → **implement + audit**（先开发后审核，方法论见 `docs/superpowers/audit-checklist.md`）
Subagent 模型：**优先 `cursor-grok-4.5-high-fast`**；失败回退 `composer-2.5-fast`。

宣告：`使用 codex-engineering-workflows → implement → audit；叠加 TDD + verification-before-completion。`

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\huang\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\huang\.agents\skills\codex-engineering-workflows\SKILL.md` + `references/implement.md`、`references/audit.md`（若存在）
3. `C:\Users\huang\.claude\skills\test-driven-development\SKILL.md`
4. Superpowers `verification-before-completion`
5. 方法论清单：`docs/superpowers/audit-checklist.md`（5 维度 checklist + P0 分级策略）
6. 基线：`AGENTS.md` V111 / `CHANGELOG.md` `[v5.20]` / v5.20 五份分维度对抗审核报告：
   - `docs/review-v5.20-adversarial-security.md`（0 P0 / 1 P1 / 5 P2）
   - `docs/review-v5.20-adversarial-correctness.md`（1 P0 / 2 P1 / 9 P2）
   - `docs/review-v5.20-adversarial-performance.md`（0 P0 / 2 P1 / 6 P2）
   - `docs/review-v5.20-adversarial-test-coverage.md`（0 P0 / 2 P1 / 10 P2）
   - `docs/review-v5.20-adversarial-docs-ui-drift.md`（1 P0 / 4 P1 / 10 P2）
7. v5.20 spec/plan：`docs/superpowers/specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` + `docs/superpowers/plans/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md`

**勿** 重新审核 v5.20 已修复的 P0/P1 项（CORR-1/SEC-1/PERF-1/PERF-2/TC-1/TC-2/DRIFT-1/2/3/4/5/CORR-2/CORR-7/CORR-12/SEC-2 均已闭合）。
**勿** 修改 v5.20 spec/plan 中已被纠正的描述（5min→2min / error_code 字段删除 / §假设 4 已对齐）。
**勿** 把 v5.17 resume 预研当未完成项（用户已确认 No-Go / 跳过 POC）。
**勿** 提交 `cookies.txt`。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.20**（HEAD `803803e`，AI 计划异步任务化 + 5 维度对抗审核 P0/P1 修复已交付） |
| 本轮 | **v5.21** v5.20 P2 收尾 + 测试覆盖补全 + 文档对齐 + 5 维度对抗审核 + 真机测试 |
| 禁止 | resume POC、动态超时、历史「仅失败」筛选、削弱 P-06、L-11 APK 真机构建、提交 `cookies.txt`、向 5555 推送 apk 安装 |
| Git 约束 | 不主动执行 git 操作；仅在用户明确要求时 commit；不 push |
| 工作区 | 应仅 `cookies.txt` 未跟踪；若发现有其他未提交改动先停下来澄清 |
| 代码风格 | 注释中文 / 用户文案中文 / 标识符英文 / commit message 中文 |
| 异步守卫 | 新增异步逻辑必须使用 `mountedRef` / `xxxRef` 防止 unmount 后 setState（参照 v5.20 `aiMountedRef` / `aiPlanPollId` 模式） |
| 错误处理 | 所有文件路径必须 `pathInDataDir` 校验；用户输入必须 `BindJSON` 校验；goroutine 必须有 `context` 取消；新增 cleanup 必须含恢复机制 + 日志 |

---

## 2. 范围与重心

### 2.1 本轮必须做（13 项代码 + 10 项测试 + 10 项文档）

#### A. 代码 P2 收尾（5 维度审核登记的 v5.21 defer 项）

| ID | 来源 | 文件 | 任务 |
|----|------|------|------|
| CORR-8 | 正确性 | `cmd/server/main.go` + `internal/api/api.go` + `internal/server/server.go`（若有 WaitBackground 抽象） | shutdown 跟踪 `runAIPlanGeneration` goroutine：在 `server` 结构体添加 `aiPlanWg sync.WaitGroup`（或复用既有 `WaitBackground`），`runAIPlanGeneration` 入口 `aiPlanWg.Add(1)` + `defer aiPlanWg.Done()`；`Shutdown` 时 `aiPlanWg.Wait()` 与 `WaitBackgroundTimeout(30s)` 串联，确保进程关闭前 goroutine 完成或被 `shutdownCtx` 取消。**注意**：若 goroutine 在 `shutdownCtx` 取消后仍尝试写 DB 会 panic，需在 `UpdateAIPlanResult` 前检查 `ctx.Err() != nil` 跳过写入。 |
| SEC-4 + PERF-3 | 安全 + 性能 | `internal/store/store.go` + `internal/api/api.go` + `cmd/server/main.go` | ai_plans 表清理机制：(1) `store.CleanupOldAIPlans(ctx, keepDays=7)` 删除 `applied`/`rejected`/`failed` 且 `created_at < now-keepDays` 的记录，分批 `LIMIT 100` 避免锁表；(2) `main.go` 启动期 `RecoverStaleGeneratingPlans` 后调用一次 `CleanupOldAIPlans`；(3) 可选：新增 `idx_ai_plans_status_created` 索引加速 `WHERE status='generating'` 与清理查询；(4) 新增 `POST /api/storage/cleanup-ai-plans` 端点（鉴权 + 归属校验）支持手动触发，返回 `{deleted: N}`。 |
| SEC-6 | 安全 | `internal/api/api.go` | `getAIPlanStatusHandler` 调用 `refreshSessionLock(c, pid)` 与 `listClips` 轮询场景惯例对齐：在 `planBelongsToUser` 校验后立即调用，避免长时间轮询期间 session lock 过期被其他端踢下线。 |
| PERF-4 | 性能 | `internal/api/api.go` + `web/src/api.ts` + `web/src/EditorPage.tsx` | 轻量状态轮询端点：新增 `GET /api/projects/:id/ai-plans/:planId/status` 仅返回 `{ status, last_error? }`（不含 `plan_json`，< 100 字节）；前端 `EditorPage.tsx` 轮询改用此端点；完成时（status=`pending`/`failed`）再调原 `GET /api/projects/:id/ai-plans/:planId` 获取完整 plan_json 一次。**注意**：保留原端点不变以兼容 v5.20 客户端；新端点同样设 `Cache-Control: no-store`。 |
| PERF-7 | 性能 | `web/src/EditorPage.tsx` | 轮询 `setTimeout` 改用 `AbortController` + `signal.aborted` 检查，unmount 时立即 `abort()` 而非等当前 2s sleep 完成。结合 `aiMountedRef` 双重保护。 |

#### B. 测试覆盖补全（v5.20 P2-TC-3 ~ P2-TC-12）

| ID | 文件 | 测试名 | 覆盖点 |
|----|------|--------|--------|
| TC-3 | `internal/api/export_cancel_v515_test.go` | 改造 `TestExportRetryCountIncrementOnRetry` 为端到端 | 通过 `Deps.RunExportFn` 注入会失败 2 次后成功的 ffmpeg mock，验证 `retry_count` 真实递增；删除原闭包逻辑复刻路径 |
| TC-4 | `internal/media/export_keyframe_test.go` | 新增 `TestGenerateSendcmdFilesOutTimeClamp` | 构造 `dur0 < float64(totalFrames)/fps` 场景，验证 `if outTime > dur0 { outTime = dur0 }` 截断分支 |
| TC-5 | `web/src/EditorPage.test.tsx` | 新增 `it("轮询超过 2min → 显示「AI 计划生成超时，可重试」")` | 用 `useFakeTimers` 推进 121s，验证 `setLastError` 被调用且文案含「超时」 |
| TC-6 | `web/src/EditorPage.test.tsx` | 加强 `TestGenerateAIPlanPolling` 断言 | `toBeGreaterThanOrEqual(1)` 改为 `toHaveBeenCalledTimes(1)` 强断言 |
| TC-7 | `internal/api/api_test.go` | 改造 `TestGenerateAIPlan` 等测试 | `if g.StatusCode == 200` 改为 `if g.StatusCode != http.StatusOK { t.Fatalf(...) }`，避免静默跳过 |
| TC-8 | `internal/api/ai_plan_recovery_test.go` | 新增 `TestRecoverStaleGeneratingPlansOnStartup` | 预置 generating 记录后启动 server（通过 `newTestServer` helper），验证启动后 GET 端点返回 `failed` + `last_error` 含「程序异常中断」 |
| TC-9 | `internal/api/ai_plan_async_test.go` | 新增 `TestGenerateAIPlanMarshalFailure` | 注入会 panic 的 `marshalFn`（或通过 mockLLMClient 返回无法 marshal 的字段），验证 status='failed' + last_error 含「marshal」 |
| TC-10 | `internal/api/ai_plan_async_test.go` | 新增 `TestGetAIPlanStatusUnauth` | 不调 `/login` 直接 `GET /api/projects/:id/ai-plans/:planId`，断言 401 |
| TC-11 | `internal/api/ai_plan_async_test.go` | 扩展 `TestGenerateAIPlanReturns202Immediately` | 末尾追加轮询 GET 验证 final status='pending'（含 mock LLM 立即返回成功场景） |
| TC-12 | `web/src/EditorPage.test.tsx` | 加强 unmount 防泄漏测试 | 配合 TC-6 修复，先 `toHaveBeenCalledTimes(1)`，unmount 后再 `toHaveBeenCalledTimes(1)` 验证未增加 |

#### C. 文档对齐（v5.20 P2-DRIFT-6 ~ P2-DRIFT-15）

| ID | 文件 | 修改 |
|----|------|------|
| DRIFT-6 | `docs/superpowers/specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` §Testing Strategy | 修订测试清单对齐实际：列出已存在的 `TestGenerateAIPlanReturns202Immediately` / `TestGetAIPlanStatusHandler` / `TestGenerateAIPlanPanicRecovers` / `TestGenerateAIPlanTimeout` / `TestGenerateAIPlanConflictWhenGenerating` / `TestRejectAIPlanGenerating` / `TestApplyAIPlanGenerating` / `TestRecoverStaleGeneratingPlansObservableViaAPI` / `TestRecoverStaleGeneratingPlansIdempotentViaAPI` + 本轮新增的 TC-8/TC-9/TC-10/TC-11 |
| DRIFT-7 | `docs/superpowers/specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` §Code Style Go 示例 | 修订 `ctx, cancel := context.WithTimeout(s.d.ShutdownCtx, 90*time.Second)` → `ctx, cancel := s.jobContext(90 * time.Second)` |
| DRIFT-8 | `CHANGELOG.md` `[v5.20]` 段 + `AGENTS.md` V111 | 修订「goroutine 内 `logInternalError` 日志」为「goroutine 内 `log.Printf` 日志，handler 内 `logInternalError`」 |
| DRIFT-9 | `docs/superpowers/specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` §Success Criteria | 二选一：(a) 新增 `TestGenerateAIPlanReturnsUnder200ms` 性能基准测试；(b) 修订成功标准为「< 1s」与实际测试断言对齐。**优先 (b)** |
| DRIFT-10 | `AGENTS.md` V111 + `CLAUDE.md` V111 | 统一 V111 描述：两份文档均包含「goroutine 内 `defer recover()` panic 兜底 + `log.Printf` 日志 + LLM 错误消息截断 500 字符 SEC-2 + `jobContext(90s)`」 |
| DRIFT-11 | `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` L-06 行 | 在 L-06 描述末尾补注：「v5.20 起改为异步任务化：POST 立即返回 202+generating，前端轮询至 pending/failed，失败可重试；v5.21 新增轻量 status 端点 + ai_plans 表定期清理」 |
| DRIFT-12 | `CHANGELOG.md` `[v5.21]` 段 §Code Style | 明确记录三句中文用户文案为最终态：「生成中...」「AI 计划生成失败：${last_error}，可重试」「AI 计划生成超时，可重试」 |
| DRIFT-13 | `docs/superpowers/specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` §Code Style 前端示例 | 修订 `setLastError("AI 计划生成失败，可重试")` → `setLastError(\`AI 计划生成失败：${plan.last_error \|\| "未知错误"}，可重试\`)` 与实际代码对齐 |
| DRIFT-14 | `docs/superpowers/plans/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` §3 Task 3 | 修订行号为「5863-5918（handler）+ 5924-5951（goroutine）」对齐实际代码 |
| DRIFT-15 | `docs/superpowers/plans/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` §8 第 1 项 | 补注：「轮询间隔 2s / 超时 2min ✅（与 spec §假设 4 原 5min 不一致，原因：LLM 实测 65s + 容错，2min 已足够；spec 假设 4 已在 v5.20 修订为 2min）」 |

### 2.2 必须做：5 维度对抗审核（v5.21 改动范围）

完成 A/B/C 全部修改后，对 v5.21 改动做 5 维度并行审核（参照 v5.20 模式）：

| 维度 | 重心 | 输出 |
|------|------|------|
| 安全 | CORR-8 shutdown 跟踪是否引入新竞态；SEC-4 cleanup 端点是否有路径穿越/越权；PERF-4 status 端点是否泄露敏感字段；SEC-6 refreshSessionLock 是否引入死锁 | `docs/review-v5.21-adversarial-security.md` |
| 正确性 | aiPlanWg.Wait() 与 shutdownCtx 取消的顺序；CleanupOldAIPlans 分批事务边界；status 端点与原端点一致性；AbortController 与 aiMountedRef 双重保护的正确性 | `docs/review-v5.21-adversarial-correctness.md` |
| 性能 | CleanupOldAIPlans LIMIT 100 是否足够；status 端点响应体大小；AbortController 是否真正减少 unmount 后 CPU 占用；新增索引的写入开销 | `docs/review-v5.21-adversarial-performance.md` |
| 测试覆盖 | TC-3 E2E 是否真正端到端；TC-8 启动恢复测试是否覆盖 server 启动顺序；TC-9 marshal panic 是否真实触发；TC-11 goroutine 完成验证是否 flaky；本轮新增测试的断言强度 | `docs/review-v5.21-adversarial-test-coverage.md` |
| 文档/UI 一致性 | DRIFT-6~15 是否全部闭合；本轮 CHANGELOG/AGENTS/CLAUDE/路线图是否同步；需求文档 L-06 注脚是否准确；spec/plan 示例是否对齐 | `docs/review-v5.21-adversarial-docs-ui-drift.md` |

汇总主报告：`docs/review-v5.21-report.md`（含 §1 工作流理由 / §2 范围 / §3 5 维度结果 / §4 文件路径 / §5 验证命令与结果 / §6 commit hash / §7 v5.22 待办 + 用户下一步建议）

### 2.3 不在本轮范围

- resume / 规格 §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选（v5.16 规格锁定不做）
- L-11 APK 真机构建（依赖用户本机 JDK/Android Studio）
- 任何需求文档/UI 原型图变更（本轮纯 P2 收尾 + 测试 + 文档对齐）
- v5.20 已闭合的 P0/P1 项重审
- CORR-3 / CORR-4 / CORR-6 / CORR-9 / CORR-10 / CORR-11（正确性维度评估为「可接受现状」或「无实际影响」）
- SEC-3 / SEC-5（安全维度评估为「短期可接受」或「与现有模式一致」）
- PERF-5 / PERF-8（性能维度评估为「低优先级」）
- CORR-7 状态文案（v5.20 已通过 generating 守卫修复，文案微调 defer）

---

## 3. 审核契约（对照 `audit-checklist.md` §2）

### 3.1 P0/P1/P2 分级

- **P0**：< 20 行就地修复阻塞 tag；≥ 20 行或需架构改动 defer 到 v5.22
- **P1**：必须在 tag 前修复，每个 P1 配套一个回归测试（命名 `TestXxxRegression` 或注释标 `P1-N`）
- **P2**：可快速修复（< 10 行、无架构改动）→ 就地修复；否则 defer 到 v5.22，登记到 `docs/review-v5.21-report.md` §6

### 3.2 汇总去重

- 同一问题被多维度标记时合并为单条；标注涉及维度
- 5 维度 subagent 独立输出后由主 agent 汇总去重

### 3.3 修复策略

- **本轮已实施的 A/B/C 全部修改**视为 v5.21 范围内变更，不重新审核其本身（测试已覆盖）
- 5 维度审核聚焦「跨切片累积的系统性问题」与「本轮修改引入的新问题」
- 每个新发现的 P1 修复配套一个回归测试

---

## 4. 实施顺序（TDD + verification-before-completion）

1. **RED-GREEN-REFACTOR**：每个代码修改先写失败测试再实现
2. **顺序**：
   1. **阶段 1 — 文档对齐（C 部分）**：先修订 v5.20 spec/plan/CHANGELOG/AGENTS/CLAUDE/需求文档，消除 DRIFT-6~15 共 10 项文档债
   2. **阶段 2 — 测试覆盖补全（B 部分）**：实施 TC-3~TC-12 共 10 项测试补全；TC-3/TC-8/TC-9 涉及 mock 注入重构，先确认测试可失败再实施
   3. **阶段 3 — 代码 P2 收尾（A 部分）**：按 CORR-8 → SEC-4+PERF-3 → SEC-6 → PERF-4 → PERF-7 顺序实施；每项配套回归测试
      - CORR-8 shutdown goroutine 跟踪：先写 `TestShutdownWaitsForAIPlanGoroutine` 测试（mock LLM delay=2s，调 Shutdown 立即返回后 goroutine 仍完成），再实施 `aiPlanWg`
      - SEC-4+PERF-3 ai_plans 清理：先写 `TestCleanupOldAIPlansDeletesOldTerminalStates` + `TestCleanupOldAIPlansBatchesAt100` + `TestCleanupOldAIPlansKeepsRecent` 测试，再实施 `CleanupOldAIPlans` 方法 + 端点
      - SEC-6 refreshSessionLock：先写 `TestGetAIPlanStatusRefreshesSessionLock` 测试，再添加调用
      - PERF-4 status 端点：先写 `TestGetAIPlanStatusLightweightEndpoint` 测试，再实施端点 + 前端切换
      - PERF-7 AbortController：先写 `TestPollingAbortsImmediatelyOnUnmount` 测试，再改造 `setTimeout` 为 `AbortController`
   4. **阶段 4 — 文档同步**：CHANGELOG `[v5.21]` / AGENTS V112 / CLAUDE V112 / 路线图 V53 同步本轮变更
   5. **阶段 5 — 全量验证**：
      - `go test ./... -short` 13 包全绿
      - `cd web && npx vitest run` 全绿（基线 778 测试 + 新增 ~15 测试）
      - `cd web && npx tsc --noEmit` 零错误
      - `cd web && npx vite build` 成功
   6. **阶段 6 — Docker 真机冒烟**（详见 §5）
   7. **阶段 7 — 浏览器真机抽查**（详见 §5）
   8. **阶段 8 — 5 维度并行对抗审核**：5 个 search subagent 各自输出报告 → 主 agent 汇总去重 → 修复所有 P0/P1 → P2 快速修复或 defer
   9. **阶段 9 — 主报告**：`docs/review-v5.21-report.md` 闭环
   10. **阶段 10 — commit**（用户未禁止时）：排除 `cookies.txt`；不 push
3. **verification-before-completion**：每阶段结束前自我验证 — 测试是否全绿 / 文档是否同步 / 是否遗漏 P0/P1 修复

---

## 5. 真机测试契约（用户明确要求）

### 5.1 Docker 真机冒烟（必须 PASS）

```powershell
# 重建镜像（Windows 用 docker-compose.local.yml 移除 /dev/dri）
docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build

# 等待 health
docker compose ps   # new_docket_cut-app-1 状态应为 healthy

# 1. 登录
$loginBody = '{"username":"admin","password":"admin"}'
$loginResp = Invoke-RestMethod -Uri http://localhost:8080/api/login -Method Post -Body $loginBody -ContentType "application/json" -SessionVariable s
# 期望：200 + 返回 projects 列表

# 2. 项目列表
$projectsResp = Invoke-RestMethod -Uri http://localhost:8080/api/projects -Method Get -WebSession s
# 期望：200 + 至少 1 个项目

# 3. 触发 AI 计划生成（异步）
$projectId = $projectsResp[0].id
$genResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/generate" -Method Post -WebSession s
# 期望：202 + { id: N, status: 'generating' }
$planId = $genResp.id

# 4. 轮询 status（轻量端点）
$statusResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession s
# 期望：200 + { status: 'generating' | 'pending' | 'failed', last_error? }
# 注意：无 LLM API key 时 status='failed' + last_error 含 DeepSeek 401，符合预期

# 5. 验证 Cache-Control 头
$headers = (Invoke-WebRequest -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession s).Headers
$headers["Cache-Control"]  # 期望：no-store, no-cache, must-revalidate

# 6. 触发 ai_plans 清理端点
$cleanupResp = Invoke-RestMethod -Uri "http://localhost:8080/api/storage/cleanup-ai-plans" -Method Post -WebSession s
# 期望：200 + { deleted: N }

# 7. 取消一个不存在的 export（验证 v5.15 cancel 路径未回归）
try {
    Invoke-RestMethod -Uri "http://localhost:8080/api/exports/999999/cancel" -Method Post -WebSession s
} catch {
    $_.Exception.Response.StatusCode  # 期望：404
}
```

### 5.2 浏览器真机抽查（必须 PASS）

在浏览器中访问 `http://localhost:8080`，登录 admin/admin，抽查以下路径：

1. **AI 计划生成流程**：进入任一项目 → 点击「生成 AI 计划」→ 按钮显示「生成中...」→ 等待 2s 内首次轮询 → 若 LLM 失败显示「AI 计划生成失败：${last_error}，可重试」+ 「重试」按钮
2. **超时路径**：若方便测试，可 mock LLM delay > 2min（或临时把前端 `deadline` 改为 5s）→ 显示「AI 计划生成超时，可重试」
3. **unmount 防泄漏**：AI 计划生成中切到其他项目 → 控制台无 React 警告（`Can't perform a React state update on an unmounted component`）→ Network 面板观察轮询请求立即停止（AbortController 生效）
4. **存储管理面板**：设置 → 存储 → 触发「清理 AI 计划」按钮 → toast 显示「已清理 N 条 AI 计划记录」
5. **导出流程未回归**：导出任一项目 → 进度推送正常 → 取消按钮可用 → 历史列表正常

### 5.3 测试通过判据

- Docker 冒烟 7 步全 PASS
- 浏览器抽查 5 项全 PASS
- 全量 `go test` / `vitest` / `tsc` / `vite build` 全绿
- 5 维度对抗审核 0 P0 / 0 P1（或所有 P1 已就地修复 + 配套回归测试）
- 文档同步：CHANGELOG `[v5.21]` / AGENTS V112 / CLAUDE V112 / 路线图 V53 版本号一致
- PWA `sw.js` CACHE_NAME 升级为 `v5.21-pwa-20260721` + `pwa.test.ts` allowedPrefixes 追加 `v5.21-pwa-`

---

## 6. 非目标

- resume / §8 POC
- 导出动态超时 / 历史「仅失败」筛选
- 削弱 P-06
- L-11 APK 真机构建
- 需求文档/UI 原型图变更（仅 L-06 末尾补注脚）
- 无关大重构
- 提交 `cookies.txt`
- 向 5555 推送 apk 安装
- 重新审核 v5.20 已闭合的 P0/P1 项
- CORR-3/4/6/9/10/11 + SEC-3/5 + PERF-5/8 + CORR-7 文案（已评估为「可接受现状」或「defer」）

---

## 7. 完成报告结构

`docs/review-v5.21-report.md`：

1. 主工作流 + 理由
2. 范围（做/不做）
3. 5 维度审核结果（P0/P1/P2 数量 + 修复明细）
4. 文件路径（审核报告 + 修复代码 + 测试 + 文档同步）
5. 验证命令与结果（go test / vitest / tsc / build / Docker smoke / 浏览器抽查）
6. commit hash 或未 commit
7. v5.22 待办（defer 项）+ 用户下一步一句话建议

---

## 8. 验收标准

1. **代码**：A 部分 5 项 P2 修复全部完成（CORR-8 / SEC-4+PERF-3 / SEC-6 / PERF-4 / PERF-7）
2. **测试**：B 部分 10 项测试补全全部完成（TC-3 ~ TC-12）；后端新增测试 ≥ 6 个、前端新增/改造测试 ≥ 4 个
3. **文档**：C 部分 10 项文档对齐全部闭合（DRIFT-6 ~ DRIFT-15）
4. **对抗审核**：5 份分维度报告 `docs/review-v5.21-adversarial-*.md` + 主报告 `docs/review-v5.21-report.md` 齐全
5. **零 P0/P1**：所有新发现 P0/P1 已就地修复 + 配套回归测试
6. **全量测试**：`go test ./... -short` 13 包全绿；`cd web && npx vitest run` 全绿（≥ 793 测试）；`npx tsc --noEmit` 零错误；`npx vite build` 成功
7. **Docker 真机冒烟**：7 步全 PASS（login / projects / POST ai-plans/generate / GET status / Cache-Control 头 / cleanup-ai-plans 端点 / export cancel 404）
8. **浏览器真机抽查**：5 项全 PASS（AI 计划流程 / 超时路径 / unmount 防泄漏 / 存储清理 / 导出未回归）
9. **PWA**：`sw.js` CACHE_NAME 升级为 `v5.21-pwa-20260721`；`pwa.test.ts` allowedPrefixes 追加 `v5.21-pwa-`
10. **文档同步**：CHANGELOG `[v5.21]` / AGENTS V112 / CLAUDE V112 / 路线图 V53 版本号一致
11. **commit**（用户未禁止时）：commit message 中文；排除 `cookies.txt`；不 push
