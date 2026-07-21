# Agent 任务：new_docket_cut v5.22 — v5.21 P2 收尾 + NEW-1 P1 修复 + 测试缺口补全 + 文档增量 + 5 维度对抗审核 + 真机测试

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
6. 基线：`AGENTS.md` V114 / `CHANGELOG.md` `[v5.21]` / v5.21 五份分维度对抗审核报告：
   - `docs/review-v5.21-adversarial-security.md`（0 P0 / 0 P1 / 7 P2，已修复 2 / defer 5）
   - `docs/review-v5.21-adversarial-correctness.md`（0 P0 / 0 P1 / 8 P2，已修复 2 / defer 6）
   - `docs/review-v5.21-adversarial-performance.md`（0 P0 / 0 P1 / 7 P2，已修复 3 / defer 3 / N/A 1）
   - `docs/review-v5.21-adversarial-test-coverage.md`（0 P0 / 0 P1 / 9 P2，defer 5 / N/A 4）
   - `docs/review-v5.21-adversarial-docs-ui-drift.md`（0 P0 / **1 P1（NEW-1 遗留）** / 4 P2，defer 3 / N/A 1）
7. v5.21 主报告：`docs/review-v5.21-report.md`（§7.1 v5.22 待办登记 22 项 defer + 5 项测试缺口 + 1 项 P1 遗留）

**勿** 重新审核 v5.20/v5.21 已闭合的 P0/P1 项。
**勿** 修改 v5.21 spec/plan/CHANGELOG/AGENTS/CLAUDE 中已对齐的描述。
**勿** 把 v5.17 resume 预研当未完成项（用户已确认 No-Go / 跳过 POC）。
**勿** 提交 `cookies.txt`；**勿** 向 5555 推送 apk 安装。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.21**（HEAD `aa9f696`，v5.20 P2 收尾 + 测试覆盖补全 + 文档对齐 + 5 维度对抗审核已交付） |
| 本轮 | **v5.22** v5.21 P2 收尾 + NEW-1 P1 修复 + 测试缺口补全 + 文档增量 + 5 维度对抗审核 + 真机测试 |
| 禁止 | resume POC、动态超时、历史「仅失败」筛选、削弱 P-06、L-11 APK 真机构建、提交 `cookies.txt`、向 5555 推送 apk 安装 |
| Git 约束 | 不主动执行 git 操作；仅在用户明确要求时 commit；不 push |
| 工作区 | 应仅 `cookies.txt` 与 `docs/test-results-*.txt` 未跟踪；若发现有其他未提交改动先停下来澄清 |
| 代码风格 | 注释中文 / 用户文案中文 / 标识符英文 / commit message 中文 |
| 异步守卫 | 新增异步逻辑必须使用 `mountedRef` / `xxxRef` 防止 unmount 后 setState（参照 v5.20 `aiMountedRef` / v5.21 `aiPlanAbortRef` 模式） |
| 错误处理 | 所有文件路径必须 `pathInDataDir` 校验；用户输入必须 `BindJSON` 校验；goroutine 必须有 `context` 取消 |

---

## 2. 范围与重心

### 2.1 本轮必须做（1 项 P1 + 22 项 P2 + 5 项测试 + 4 项文档增量）

#### A. P1 修复（NEW-1 遗留）

| ID | 来源 | 文件 | 任务 |
|----|------|------|------|
| NEW-1 | 文档/UI | `docs/superpowers/plans/README.md` | 路线图 README.md V42-V53 编号冲突修复：v5.14-v5.21 段使用 V42-V53，v4.5-v5.6 历史段也使用 V42-V53，导致编号重复。**修复方案**：将历史段（v4.5-v5.6）重命名为 `V4-42` ~ `V4-53`（在 `V` 后加 `4-` 前缀区分第四大阶段）；或重命名为 `H-42` ~ `H-53`（H=Historical）；或新增分隔标题 `## 历史路线图（已归档，编号与最新不冲突）`。**推荐方案**：重命名为 `V4-42` ~ `V4-53`，最小改动且语义清晰。 |

#### B. P2 收尾（22 项 defer，按维度分组）

##### B.1 安全维度（5 项 defer）

| ID | 文件 | 任务 | 评估 |
|----|------|------|------|
| SEC-21-3 | `internal/api/api.go` + `internal/auth/` 或新 helper | `cleanupAIPlansHandler` 加 IP 维度速率限制（如 `golang.org/x/time/rate`，1 req/min/user）。鉴权后检查 IP 维度 limiter，超限返回 429 Too Many Requests。 | DoS 风险低，但 v5.22 引入正式限流框架利于后续扩展 |
| SEC-21-4 | `internal/api/api.go` | `getAIPlanLightweightStatusHandler` plan 归属级联审计：在 `projectBelongsToUser` 与 `plan.ProjectID != pid` 之间加事务化查询或 `SELECT ... FOR UPDATE`（SQLite 用 `BEGIN IMMEDIATE`）。 | SQLite 单线程写已使风险极低；可接受现状但 v5.22 加显式事务更稳健 |
| SEC-21-5 | `internal/api/api.go` | `refreshSessionLock` 失败加 `log.Printf` 日志，记录失败原因（session lock 失败不会导致锁泄漏，但日志利于诊断）。 | < 5 行改动 |
| SEC-21-6 | `internal/api/api.go` + `internal/server/server.go`（若有） | `aiPlanWg.Wait()` 改用 `WaitGroup` + `context.WithTimeout` 组合，或 `chan struct{}` + `select` 模式，避免 shutdown 被卡。超时建议 95s（略大于 90s jobContext）。 | 已有 90s jobContext 兜底，但显式超时更稳健 |
| SEC-21-7 | `internal/store/store.go` | `DBExecForTest` 改为 `//go:build test` build tag，或移至独立 `store_test_helpers.go` 文件（文件名带 `_test` 后缀自动仅测试编译）。 | 推荐移至 `store_test_helpers_test.go`（Go 惯例，无需 build tag） |

##### B.2 正确性维度（6 项 defer）

| ID | 文件 | 任务 | 评估 |
|----|------|------|------|
| P2-3 | `internal/api/api.go` | `aiPlanWg.Wait()` 与 `shutdownCtx` 取消顺序显式同步：在 `Shutdown` 方法中先 `cancel(shutdownCtx)` 再 `aiPlanWg.Wait()`，确保 goroutine 先收到 ctx 取消再退出。 | V112 已实现，v5.22 加注释说明顺序契约 |
| P2-4 | `internal/store/store.go` | `CleanupOldAIPlans` 分批事务边界加日志：每批 LIMIT 100 删除后 `log.Printf("CleanupOldAIPlans batch deleted=%d remaining=%d", ...)`。 | < 5 行改动 |
| P2-5 | `internal/api/api.go` + `internal/store/store.go` + `web/src/api.ts` + `web/src/EditorPage.tsx` | status 端点返回 `version` 字段（int64 自增或 `updated_at` 时间戳），前端轮询时比较 version 未变则跳过 setState。 | schema 变更（新增 `version` 列或用 `updated_at`），中等工作量 |
| P2-6 | `web/src/EditorPage.tsx` | `AbortController` 与 `aiMountedRef` 双重保护保持现状，加注释说明双重保护的理由（AbortController 取消 fetch，aiMountedRef 防 setState）。 | 仅注释，无代码逻辑改动 |
| P2-7 | `internal/api/ai_plan_session_lock_test.go` | 新增 `TestRefreshSessionLockSkippedForUnauthorizedProject`：预置未授权项目，调用 `getAIPlanLightweightStatusHandler`，验证 `refreshSessionLock` 未被调用。 | 测试补全 |
| P2-8 | `internal/api/api.go` | `aiPlanWg.Done()` 改为 `defer func() { Done(); recover() }()` 顺序：确保 panic 时 WaitGroup 也能 Done，避免 shutdown 卡死。 | < 5 行改动，与 SEC-21-6 配合 |

##### B.3 性能维度（3 项 defer）

| ID | 文件 | 任务 | 评估 |
|----|------|------|------|
| PERF-2 | `internal/api/api.go` | status 端点 gzip 压缩：若响应体 > 1KB 才压缩（plan_json 完整时），status 端点响应 < 100 字节不压缩。 | 实际收益低，可接受现状；v5.22 评估后可标记 N/A |
| PERF-5 | 文档 | AbortController CPU 占用 Chrome DevTools 量化：在 `docs/perf/` 新增 `abortcontroller-cpu-benchmark.md`，记录 unmount 后 CPU 占用对比（v5.20 setTimeout vs v5.21 AbortController）。 | 文档工作，非代码改动 |
| PERF-6 | `internal/store/store.go` | `idx_ai_plans_status_created` 索引写入开销量化：新增 benchmark 测试 `BenchmarkInsertAIPlanWithIndex`，对比有/无索引的插入耗时。 | benchmark 测试，非生产代码改动 |

##### B.4 测试覆盖维度（5 项 defer）

| ID | 文件 | 测试名 | 覆盖点 |
|----|------|--------|--------|
| P2-TC-1 | `internal/api/ai_plan_status_endpoint_test.go` | `TestGetAIPlanLightweightStatusResponseBodySize` | status 端点响应体字节数断言 < 100 字节（无 plan_json 时） |
| P2-TC-2 | `internal/api/ai_plan_cleanup_test.go` | `TestCleanupOldAIPlansMaxIterations` | 已在 V114 修复，本轮验证测试存在且通过 |
| P2-TC-3 | `internal/api/ai_plan_async_test.go` | `TestPanicPathLastErrorTruncation` | panic 路径 `last_error` 截断至 500 字符（SEC-21-1 修复后补测试） |
| P2-TC-4 | `internal/api/ai_plan_async_test.go` | `TestPanicDuringShutdownSkipsDBWrite` | shutdown 期间 panic 路径跳过 DB 写入（SEC-21-2 修复后补测试） |
| P2-TC-5 | `web/src/EditorPage.test.tsx` | TC-5 改用 `vi.setSystemTime` 显式控制时间 | 替代 `useFakeTimers` 模式，避免 flaky |

#### C. 文档增量（4 项 defer）

| ID | 文件 | 修改 |
|----|------|------|
| NEW-2 | `CHANGELOG.md` `[v5.21]` 段 | 在 v5.21 段末尾追加「对抗审核就地修复」子段，标注 SEC-21-1/SEC-21-2/PERF-1/PERF-3/PERF-4 修复（V112 主提交时就地修复，V113/V114 增量补全） |
| NEW-3 | `AGENTS.md` V113 + `CLAUDE.md` V113 | 追加 V113 条目描述 PERF-1 maxIterations / SEC-21-1 panic 截断 / SEC-21-2 shutdown 跳过写入（V112 在审核前定稿未提及） |
| NEW-4 | `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` L-06 行 | 补注 PERF-4 轻量端点路径 `/api/projects/:id/ai-plans/:pid/status` 与 `POST /api/storage/cleanup-ai-plans` 清理端点 |
| NEW-5（新增） | `docs/perf/abortcontroller-cpu-benchmark.md` | PERF-5 文档工作：记录 AbortController vs setTimeout CPU 占用对比 |

### 2.2 必须做：5 维度对抗审核（v5.22 改动范围）

完成 A/B/C 全部修改后，对 v5.22 改动做 5 维度并行审核：

| 维度 | 重心 | 输出 |
|------|------|------|
| 安全 | SEC-21-3 速率限制是否引入新 DoS（limiter 本身被耗尽）；SEC-21-4 事务化是否引入死锁；SEC-21-7 build tag 是否真的隔离生产代码；NEW-1 路线图重命名是否影响引用 | `docs/review-v5.22-adversarial-security.md` |
| 正确性 | P2-3 shutdown 顺序注释是否准确；P2-5 version 字段并发更新是否正确；P2-8 defer recover 顺序是否正确；NEW-1 重命名是否遗漏历史引用 | `docs/review-v5.22-adversarial-correctness.md` |
| 性能 | SEC-21-3 速率限制内存开销；P2-5 version 字段查询开销；PERF-6 benchmark 结果是否合理 | `docs/review-v5.22-adversarial-performance.md` |
| 测试覆盖 | P2-TC-3/TC-4 是否真实触发 panic；P2-TC-5 setSystemTime 是否稳定；本轮新增测试的断言强度 | `docs/review-v5.22-adversarial-test-coverage.md` |
| 文档/UI 一致性 | NEW-2/3/4 是否闭合；本轮 CHANGELOG/AGENTS/CLAUDE/路线图是否同步；需求文档 L-06 注脚是否准确 | `docs/review-v5.22-adversarial-docs-ui-drift.md` |

汇总主报告：`docs/review-v5.22-report.md`（含 §1 工作流理由 / §2 范围 / §3 5 维度结果 / §4 文件路径 / §5 验证命令与结果 / §6 commit hash / §7 v5.23 待办 + 用户下一步建议）

### 2.3 不在本轮范围

- resume / 规格 §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选（v5.16 规格锁定不做）
- L-11 APK 真机构建（依赖用户本机 JDK/Android Studio）
- 任何需求文档/UI 原型图变更（本轮纯 P2 收尾 + 测试 + 文档增量）
- v5.20/v5.21 已闭合的 P0/P1 项重审
- 评估为「可接受现状」或「N/A」的项（v5.21 报告中已标记）

---

## 3. 审核契约（对照 `audit-checklist.md` §2）

### 3.1 P0/P1/P2 分级

- **P0**：< 20 行就地修复阻塞 tag；≥ 20 行或需架构改动 defer 到 v5.23
- **P1**：必须在 tag 前修复，每个 P1 配套一个回归测试
- **P2**：可快速修复（< 10 行、无架构改动）→ 就地修复；否则 defer 到 v5.23

### 3.2 汇总去重

- 同一问题被多维度标记时合并为单条；标注涉及维度
- 5 维度 subagent 独立输出后由主 agent 汇总去重

### 3.3 修复策略

- 本轮已实施的 A/B/C 全部修改视为 v5.22 范围内变更，不重新审核其本身
- 5 维度审核聚焦「跨切片累积的系统性问题」与「本轮修改引入的新问题」
- 每个新发现的 P1 修复配套一个回归测试

---

## 4. 实施顺序（TDD + verification-before-completion）

1. **RED-GREEN-REFACTOR**：每个代码修改先写失败测试再实现
2. **顺序**：
   1. **阶段 1 — NEW-1 P1 修复**：路线图 README.md V42-V53 编号冲突修复（历史段重命名为 `V4-42` ~ `V4-53`）。先 grep 全工作区是否有其他文档引用 `V42` ~ `V53`，确保重命名不破坏引用。
   2. **阶段 2 — P2 收尾（B 部分）**：按维度顺序实施
      - B.1 安全维度（5 项）：SEC-21-7（移至 `store_test_helpers_test.go`）→ SEC-21-5（refreshSessionLock 日志）→ SEC-21-6（aiPlanWg 超时）→ SEC-21-3（速率限制）→ SEC-21-4（事务化）
      - B.2 正确性维度（6 项）：P2-8（defer recover 顺序）→ P2-3（shutdown 顺序注释）→ P2-4（分批日志）→ P2-6（双重保护注释）→ P2-7（测试补全）→ P2-5（version 字段）
      - B.3 性能维度（3 项）：PERF-5（文档）→ PERF-6（benchmark）→ PERF-2（评估后标记 N/A 或实施）
      - B.4 测试覆盖维度（5 项）：P2-TC-2（验证已存在）→ P2-TC-1/TC-3/TC-4/TC-5（新增）
   3. **阶段 3 — 文档增量（C 部分）**：NEW-2 CHANGELOG / NEW-3 AGENTS+CLAUDE V113 / NEW-4 需求文档 L-06 / NEW-5 PERF-5 文档
   4. **阶段 4 — 文档同步**：CHANGELOG `[v5.22]` / AGENTS V115 / CLAUDE V115 / 路线图 V54 同步本轮变更
   5. **阶段 5 — 全量验证**：
      - `go test ./... -short` 13 包全绿
      - `cd web && npx vitest run` 全绿（基线 780 测试 + 新增 ~5 测试）
      - `cd web && npx tsc --noEmit` 零错误
      - `cd web && npx vite build` 成功
   6. **阶段 6 — Docker 真机冒烟**（详见 §5）
   7. **阶段 7 — 浏览器真机抽查**（详见 §5）
   8. **阶段 8 — 5 维度并行对抗审核**：5 个 search subagent 各自输出报告 → 主 agent 汇总去重 → 修复所有 P0/P1 → P2 快速修复或 defer
   9. **阶段 9 — 主报告**：`docs/review-v5.22-report.md` 闭环
   10. **阶段 10 — commit**（用户未禁止时）：排除 `cookies.txt` 与 `docs/test-results-*.txt`；不 push
3. **verification-before-completion**：每阶段结束前自我验证

---

## 5. 真机测试契约（用户明确要求）

### 5.1 Docker 真机冒烟（必须 PASS）

```powershell
# 重建镜像（Windows 用 docker-compose.local.yml 移除 /dev/dri）
docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build

# 等待 health
docker compose ps   # new_docket_cut-app-1 状态应为 healthy

# 1. 登录
$body = '{"username":"admin","password":"admin"}'
$resp = Invoke-WebRequest -Uri http://localhost:8080/api/login -Method Post -Body $body -ContentType "application/json" -SessionVariable s -UseBasicParsing
# 期望：200

# 2. 创建测试项目（避免空项目列表）
$createBody = '{"name":"v522_smoke_test"}'
$createResp = Invoke-RestMethod -Uri http://localhost:8080/api/projects -Method Post -Body $createBody -ContentType "application/json" -WebSession $s
$projectId = $createResp.id
# 期望：200 + { id, name }

# 3. 触发 AI 计划生成（异步）
$genResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/generate" -Method Post -WebSession $s
# 期望：202 + { id, status: 'generating' }
$planId = $genResp.id

# 4. 轮询 status（轻量端点）
Start-Sleep -Seconds 2
$statusResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession $s
# 期望：200 + { status, last_error? }
# 注意：无 LLM API key 时 status='failed' + last_error 含 DeepSeek 401，符合预期

# 5. 验证 Cache-Control 头
$headers = (Invoke-WebRequest -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession $s -UseBasicParsing).Headers
$headers['Cache-Control']  # 期望：no-store, no-cache, must-revalidate

# 6. 触发 ai_plans 清理端点（v5.22 验证 SEC-21-3 速率限制未误伤正常请求）
$cleanupResp = Invoke-RestMethod -Uri "http://localhost:8080/api/storage/cleanup-ai-plans" -Method Post -WebSession $s
# 期望：200 + { deleted: N }

# 7. 验证 SEC-21-3 速率限制（连续 2 次快速调用 cleanup-ai-plans，第 2 次应返回 429）
try {
    Invoke-RestMethod -Uri "http://localhost:8080/api/storage/cleanup-ai-plans" -Method Post -WebSession $s
    # 若未触发限流，记录实际行为
} catch {
    $_.Exception.Response.StatusCode.value__  # 期望：429（若 SEC-21-3 已实施）
}

# 8. 取消一个不存在的 export（验证 v5.15 cancel 路径未回归）
try {
    Invoke-RestMethod -Uri "http://localhost:8080/api/exports/999999/cancel" -Method Post -WebSession $s
} catch {
    $_.Exception.Response.StatusCode.value__  # 期望：404
}
```

### 5.2 浏览器真机抽查（必须 PASS）

在浏览器中访问 `http://localhost:8080`，登录 admin/admin，抽查以下路径：

1. **路线图无断链**：在 GitHub/GitLab/IDE 中点击 README.md 内 `V42` ~ `V53` 锚点，验证重命名后历史段 `V4-42` ~ `V4-53` 锚点可正常跳转（若有 IDE 渲染 Markdown）
2. **AI 计划生成流程未回归**：进入任一项目 → 点击「生成 AI 计划」→ 按钮显示「生成中...」→ 等待 2s 内首次轮询 → 若 LLM 失败显示「AI 计划生成失败」+ 「重试」按钮
3. **unmount 防泄漏**：AI 计划生成中切到其他项目 → 控制台无 React 警告 → Network 面板观察轮询请求立即停止（AbortController 生效）
4. **存储管理面板**：设置 → 存储 → 触发「清理 AI 计划」按钮 → toast 显示「已清理 N 条 AI 计划记录」→ 快速二次点击验证 SEC-21-3 速率限制（若已实施，第 2 次应被限流）
5. **导出流程未回归**：导出任一项目 → 进度推送正常 → 取消按钮可用 → 历史列表正常

### 5.3 测试通过判据

- Docker 冒烟 8 步全 PASS（含 SEC-21-3 速率限制验证）
- 浏览器抽查 5 项全 PASS
- 全量 `go test` / `vitest` / `tsc` / `vite build` 全绿
- 5 维度对抗审核 0 P0 / 0 P1（NEW-1 已修复；或所有新 P1 已就地修复 + 配套回归测试）
- 文档同步：CHANGELOG `[v5.22]` / AGENTS V115 / CLAUDE V115 / 路线图 V54 版本号一致
- PWA `sw.js` CACHE_NAME 升级为 `v5.22-pwa-20260721` + `pwa.test.ts` allowedPrefixes 追加 `v5.22-pwa-`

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
- 重新审核 v5.20/v5.21 已闭合的 P0/P1 项
- v5.21 报告中已标记「可接受现状」或「N/A」的项

---

## 7. 完成报告结构

`docs/review-v5.22-report.md`：

1. 主工作流 + 理由
2. 范围（做/不做）
3. 5 维度审核结果（P0/P1/P2 数量 + 修复明细）
4. 文件路径（审核报告 + 修复代码 + 测试 + 文档同步）
5. 验证命令与结果（go test / vitest / tsc / build / Docker smoke / 浏览器抽查）
6. commit hash 或未 commit
7. v5.23 待办（defer 项）+ 用户下一步一句话建议

---

## 8. 验收标准

1. **NEW-1 P1 修复**：路线图 README.md V42-V53 编号冲突已修复（历史段重命名为 `V4-42` ~ `V4-53`）
2. **P2 修复**：B 部分 22 项 P2 全部处理（实施或评估标记 N/A 后不实施，需在报告中说明理由）
3. **测试补全**：B.4 部分 5 项测试补全全部完成；后端新增测试 ≥ 3 个、前端新增/改造测试 ≥ 2 个
4. **文档增量**：C 部分 4 项文档增量全部闭合（NEW-2/3/4/5）
5. **对抗审核**：5 份分维度报告 `docs/review-v5.22-adversarial-*.md` + 主报告 `docs/review-v5.22-report.md` 齐全
6. **零 P0/P1**：所有新发现 P0/P1 已就地修复 + 配套回归测试；NEW-1 P1 已闭合
7. **全量测试**：`go test ./... -short` 13 包全绿；`cd web && npx vitest run` 全绿（≥ 785 测试）；`npx tsc --noEmit` 零错误；`npx vite build` 成功
8. **Docker 真机冒烟**：8 步全 PASS（login / 创建项目 / POST ai-plans/generate / GET status / Cache-Control 头 / cleanup-ai-plans 端点 / SEC-21-3 速率限制 / export cancel 404）
9. **浏览器真机抽查**：5 项全 PASS（路线图锚点 / AI 计划流程 / unmount 防泄漏 / 存储清理 / 导出未回归）
10. **PWA**：`sw.js` CACHE_NAME 升级为 `v5.22-pwa-20260721`；`pwa.test.ts` allowedPrefixes 追加 `v5.22-pwa-`
11. **文档同步**：CHANGELOG `[v5.22]` / AGENTS V115 / CLAUDE V115 / 路线图 V54 版本号一致
12. **commit**（用户未禁止时）：commit message 中文；排除 `cookies.txt` 与 `docs/test-results-*.txt`；不 push
