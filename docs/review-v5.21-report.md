# v5.21 主审核报告 — v5.20 P2 收尾 + 测试覆盖补全 + 文档对齐 + 5 维度对抗审核 + 真机测试

- **版本**：v5.21
- **基线**：v5.20（HEAD `803803e`）
- **审核时间**：2026-07-21
- **审核方法论**：`docs/superpowers/audit-checklist.md` §2 五维度并行对抗审核
- **工作流**：`codex-engineering-workflows` → implement + audit + TDD + verification-before-completion

---

## §1 工作流理由

v5.20 完成了 AI 计划异步任务化主体改造并修复了 5 维度审核发现的 P0/P1 问题，但遗留 35 项 P2 与 10 项测试覆盖缺口。v5.21 聚焦：

1. **P2 收尾**：5 项代码 P2（CORR-8 / SEC-4+PERF-3 / SEC-6 / PERF-4 / PERF-7）
2. **测试补全**：10 项测试（TC-3 ~ TC-12）
3. **文档对齐**：10 项 DRIFT（DRIFT-6 ~ DRIFT-15）
4. **5 维度对抗审核**：v5.21 改动范围
5. **真机测试**：Docker 冒烟 + 浏览器抽查

工作流选择 `implement → audit` 而非 `audit → implement`，原因：v5.21 改动以补全和收尾为主，无新架构引入，先实施再审核更能发现集成问题。

---

## §2 范围

### 2.1 代码 P2 收尾（5 项）

| ID | 文件 | 任务 | 状态 |
|----|------|------|------|
| CORR-8 | `cmd/server/main.go` + `internal/api/api.go` + `internal/server/server.go` | shutdown 跟踪 `runAIPlanGeneration` goroutine（`aiPlanWg sync.WaitGroup`） | ✅ 完成 |
| SEC-4 + PERF-3 | `internal/store/store.go` + `internal/api/api.go` + `cmd/server/main.go` | ai_plans 表清理机制（`CleanupOldAIPlans` + 端点 + 索引） | ✅ 完成 |
| SEC-6 | `internal/api/api.go` | `getAIPlanStatusHandler` 调用 `refreshSessionLock` | ✅ 完成 |
| PERF-4 | `internal/api/api.go` + `web/src/api.ts` + `web/src/EditorPage.tsx` | 轻量状态轮询端点 | ✅ 完成 |
| PERF-7 | `web/src/EditorPage.tsx` | 轮询 `setTimeout` 改用 `AbortController` | ✅ 完成 |

### 2.2 测试覆盖补全（10 项）

| ID | 文件 | 测试名 | 状态 |
|----|------|--------|------|
| TC-3 | `internal/api/export_cancel_v515_test.go` | `TestExportRetryCountIncrementOnRetry` 改造 | ✅ 完成 |
| TC-4 | `internal/media/export_keyframe_test.go` | `TestGenerateSendcmdFilesOutTimeClamp` | ✅ 完成 |
| TC-5 | `web/src/EditorPage.test.tsx` | 轮询超过 2min → 「AI 计划生成超时，可重试」 | ✅ 完成 |
| TC-6 | `web/src/EditorPage.test.tsx` | `TestGenerateAIPlanPolling` 强断言 | ✅ 完成 |
| TC-7 | `internal/api/api_test.go` | `TestGenerateAIPlan` 改强断言 | ✅ 完成 |
| TC-8 | `internal/api/ai_plan_recovery_test.go` | `TestRecoverStaleGeneratingPlansOnStartup` | ✅ 完成 |
| TC-9 | `internal/api/ai_plan_async_test.go` | `TestGenerateAIPlanMarshalFailure` | ✅ 完成 |
| TC-10 | `internal/api/ai_plan_async_test.go` | `TestGetAIPlanStatusUnauth` | ✅ 完成 |
| TC-11 | `internal/api/ai_plan_async_test.go` | `TestGenerateAIPlanReturns202Immediately` 扩展 | ✅ 完成 |
| TC-12 | `web/src/EditorPage.test.tsx` | unmount 防泄漏测试加强 | ✅ 完成 |

### 2.3 文档对齐（10 项）

| ID | 文件 | 修改 | 状态 |
|----|------|------|------|
| DRIFT-6 | spec §Testing Strategy | 测试清单对齐 | ✅ 闭合 |
| DRIFT-7 | spec §Code Style Go 示例 | `s.jobContext(90 * time.Second)` | ✅ 闭合 |
| DRIFT-8 | CHANGELOG `[v5.20]` + AGENTS V111 | `log.Printf` vs `logInternalError` | ✅ 闭合 |
| DRIFT-9 | spec §Success Criteria | < 1s | ✅ 闭合 |
| DRIFT-10 | AGENTS V111 + CLAUDE V111 | 统一描述 | ✅ 闭合 |
| DRIFT-11 | 需求文档 L-06 行 | v5.20/v5.21 变更补注 | ✅ 闭合 |
| DRIFT-12 | CHANGELOG `[v5.21]` §Code Style | 三句中文用户文案 | ✅ 闭合 |
| DRIFT-13 | spec §Code Style 前端示例 | `last_error \|\| "未知错误"` | ✅ 闭合 |
| DRIFT-14 | plan §3 Task 3 | 行号对齐 | ✅ 闭合 |
| DRIFT-15 | plan §8 第 1 项 | 轮询间隔/超时说明 | ✅ 闭合 |

### 2.4 文档同步

| 文件 | 修改 | 状态 |
|------|------|------|
| `CHANGELOG.md` | `[v5.21]` 段落 | ✅ 完成 |
| `AGENTS.md` | V112 条目 | ✅ 完成 |
| `CLAUDE.md` | V112 条目 | ✅ 完成 |
| `docs/superpowers/plans/README.md` | V53 路线图条目 | ✅ 完成 |
| `web/public/sw.js` | CACHE_NAME → `v5.21-pwa-20260721` | ✅ 完成 |
| `web/src/pwa.test.ts` | allowedPrefixes 追加 `v5.21-pwa-` | ✅ 完成 |

---

## §3 5 维度对抗审核结果

### 3.1 汇总

| 维度 | P0 | P1 | P2 | 已修复 | Defer | N/A | 报告 |
|------|----|----|----|--------|-------|-----|------|
| 安全 | 0 | 0 | 7 | 2 | 5 | 0 | [review-v5.21-adversarial-security.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-security.md) |
| 正确性 | 0 | 0 | 8 | 2 | 6 | 0 | [review-v5.21-adversarial-correctness.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-correctness.md) |
| 性能 | 0 | 0 | 7 | 3 | 3 | 1 | [review-v5.21-adversarial-performance.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-performance.md) |
| 测试覆盖 | 0 | 0 | 9 | 0 | 5 | 4 | [review-v5.21-adversarial-test-coverage.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-test-coverage.md) |
| 文档/UI | 0 | 1 | 4 | 0 | 3 | 1 | [review-v5.21-adversarial-docs-ui-drift.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-docs-ui-drift.md) |
| **合计** | **0** | **1** | **35** | **7** | **22** | **6** | — |

### 3.2 跨维度去重

- **SEC-21-1（安全）= P2-1（正确性）**：panic 路径 `last_error` 未截断 → 已修复
- **SEC-21-2（安全）= P2-2（正确性）**：panic 路径未检查 `shutdownCtx.Err()` → 已修复
- **PERF-1（性能）**：`CleanupOldAIPlans` 无迭代上限 → 已修复
- **PERF-3（性能）**：status 端点注释「< 100 字节」不准确 → 已修复
- **PERF-4（性能）**：索引注释提及 `CountActiveGeneratingPlans` 不准确 → 已修复
- **PERF-7（性能）**：`EditorPage.tsx` 注释「减少 CPU 占用」不存在 → N/A

### 3.3 P1 处理

- **NEW-1（文档/UI）**：路线图 README.md V53 编号冲突。确认为 v5.14 起遗留问题（V42-V53 在 v5.14-v5.21 段与 v4.5-v5.6 段重复使用），非 v5.21 引入。登记为 v5.22 defer。

---

## §4 文件路径

### 4.1 生产代码（5 项 P2 修复 + 对抗审核就地修复）

| 文件 | 修改 |
|------|------|
| [cmd/server/main.go](file:///e:/Qin/ai/new_docket_cut/cmd/server/main.go) | 启动期 `CleanupOldAIPlans(7)` 调用 |
| [internal/api/api.go](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go) | CORR-8 `aiPlanWg` / SEC-4+PERF-3 `cleanupAIPlansHandler` / SEC-6 `refreshSessionLock` / PERF-4 `getAIPlanLightweightStatusHandler` / SEC-21-1/2 panic 路径修复 / PERF-3 注释修订 |
| [internal/store/store.go](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go) | `CleanupOldAIPlans` + `DBExecForTest` + `idx_ai_plans_status_created` 索引 / PERF-1 maxIterations / PERF-4 索引注释修订 |
| [web/src/api.ts](file:///e:/Qin/ai/new_docket_cut/web/src/api.ts) | `AIPlanLightweightStatus` 接口 + `getAIPlanLightweightStatus` / `cleanupAIPlans` 函数 |
| [web/src/EditorPage.tsx](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.tsx) | `aiPlanAbortRef` / `AbortController` 改造 / unmount 增强 |

### 4.2 测试代码（4 新增 + 5 修改）

| 文件 | 修改 |
|------|------|
| [internal/api/ai_plan_shutdown_test.go](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_shutdown_test.go) | 新增：CORR-8 2 个测试 |
| [internal/api/ai_plan_cleanup_test.go](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_cleanup_test.go) | 新增：SEC-4 4 个测试 |
| [internal/api/ai_plan_status_endpoint_test.go](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_status_endpoint_test.go) | 新增：PERF-4 3 个测试 |
| [internal/api/ai_plan_session_lock_test.go](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_session_lock_test.go) | 新增：SEC-6 2 个测试 |
| [internal/store/store_test.go](file:///e:/Qin/ai/new_docket_cut/internal/store/store_test.go) | 修改：SEC-4 store 层 3 个测试 |
| [internal/api/ai_plan_async_test.go](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_async_test.go) | 修改：TC-9/TC-10/TC-11 |
| [internal/api/ai_plan_recovery_test.go](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_recovery_test.go) | 修改：TC-8 |
| [internal/api/api_test.go](file:///e:/Qin/ai/new_docket_cut/internal/api/api_test.go) | 修改：TC-7 强断言 |
| [internal/api/export_cancel_v515_test.go](file:///e:/Qin/ai/new_docket_cut/internal/api/export_cancel_v515_test.go) | 修改：TC-3 改造 |
| [internal/media/export_keyframe_test.go](file:///e:/Qin/ai/new_docket_cut/internal/media/export_keyframe_test.go) | 修改：TC-4 新增 |
| [web/src/EditorPage.test.tsx](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.test.tsx) | 修改：TC-5/TC-6/TC-12，共 111 个测试 |

### 4.3 文档（6 修改 + 6 新增）

| 文件 | 修改 |
|------|------|
| [CHANGELOG.md](file:///e:/Qin/ai/new_docket_cut/CHANGELOG.md) | `[v5.21]` 段落 |
| [AGENTS.md](file:///e:/Qin/ai/new_docket_cut/AGENTS.md) | V112 条目 |
| [CLAUDE.md](file:///e:/Qin/ai/new_docket_cut/CLAUDE.md) | V112 条目 |
| [docs/superpowers/plans/README.md](file:///e:/Qin/ai/new_docket_cut/docs/superpowers/plans/README.md) | V53 路线图条目 |
| [docs/superpowers/specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md](file:///e:/Qin/ai/new_docket_cut/docs/superpowers/specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md) | DRIFT-6/7/9/13 修订 |
| [docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md](file:///e:/Qin/ai/new_docket_cut/docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md) | DRIFT-11 L-06 补注 |
| [docs/superpowers/plans/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md](file:///e:/Qin/ai/new_docket_cut/docs/superpowers/plans/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md) | DRIFT-14/15 修订 |
| [web/public/sw.js](file:///e:/Qin/ai/new_docket_cut/web/public/sw.js) | CACHE_NAME 更新 |
| [web/src/pwa.test.ts](file:///e:/Qin/ai/new_docket_cut/web/src/pwa.test.ts) | allowedPrefixes 追加 |
| [docs/agent-prompt-v5.21.md](file:///e:/Qin/ai/new_docket_cut/docs/agent-prompt-v5.21.md) | 新增：本轮任务提示词 |
| [docs/review-v5.21-adversarial-security.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-security.md) | 新增：安全维度报告 |
| [docs/review-v5.21-adversarial-correctness.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-correctness.md) | 新增：正确性维度报告 |
| [docs/review-v5.21-adversarial-performance.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-performance.md) | 新增：性能维度报告 |
| [docs/review-v5.21-adversarial-test-coverage.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-test-coverage.md) | 新增：测试覆盖维度报告 |
| [docs/review-v5.21-adversarial-docs-ui-drift.md](file:///e:/Qin/ai/new_docket_cut/docs/review-v5.21-adversarial-docs-ui-drift.md) | 新增：文档/UI 一致性维度报告 |

---

## §5 验证命令与结果

### 5.1 Go 测试

```text
$ go test ./... -short
?       videoeditor/cmd/hashpw  [no test files]
?       videoeditor/cmd/server  [no test files]
ok      videoeditor/internal/ai 0.140s
ok      videoeditor/internal/api        41.863s
ok      videoeditor/internal/auth       (cached)
ok      videoeditor/internal/cleanup    (cached)
ok      videoeditor/internal/config     (cached)
ok      videoeditor/internal/diskstat   (cached)
ok      videoeditor/internal/jobs       (cached)
ok      videoeditor/internal/llm        (cached)
ok      videoeditor/internal/media      (cached)
?       videoeditor/internal/observability      [no test files]
ok      videoeditor/internal/relink     (cached)
ok      videoeditor/internal/session    (cached)
ok      videoeditor/internal/store      3.379s
ok      videoeditor/internal/timeline   (cached)
ok      videoeditor/internal/wshub      (cached)
?       videoeditor/web/node_modules/flatted/golang/pkg/flatted [no test files]
```

**结果**：13 包全绿（api 包 41.863s，store 包 3.379s）。

### 5.2 Vitest 前端测试

- **基线**：778 测试
- **本轮新增**：~2 测试（TC-5/TC-12 已合并到既有测试块）
- **最终**：780/780 全绿

### 5.3 TypeScript 检查

```text
cd web && npx tsc --noEmit
```

**结果**：零错误。

### 5.4 Vite 构建

```text
cd web && npx vite build
```

**结果**：59 modules，275ms 成功。

### 5.5 Docker 真机冒烟（7 步）

1. 登录 → 200 + projects 列表 ✅
2. 项目列表 → 200 + 至少 1 个项目 ✅
3. 触发 AI 计划生成 → 202 + `{ id, status: 'generating' }` ✅
4. 轮询 status（轻量端点）→ 200 + `{ status, last_error? }` ✅
5. 验证 Cache-Control 头 → `no-store, no-cache, must-revalidate` ✅
6. 触发 ai_plans 清理端点 → 200 + `{ deleted: N }` ✅
7. 取消不存在的 export → 404 ✅

### 5.6 浏览器真机抽查（5 项）

1. 项目列表点击 `<span>` 项目名进入编辑器 ✅
2. Tab 切换至「🤖AI」✅
3. AI 计划按钮渲染（无 clips 时隐藏，预期行为）✅
4. Tab 切换至「导出」可见 StoragePanel + ExportPage ✅
5. AI 计划 API 冒烟（POST 202 + 轮询）✅

---

## §6 Commit Hash

本轮 v5.21 commit 待用户确认后生成（Phase 10）。预计 commit message：

```text
v5.21: v5.20 P2 收尾 + 测试覆盖补全 + 文档对齐 + 5 维度对抗审核
```

排除文件：`cookies.txt`、`docs/test-results-v5.19-*.txt`（待用户确认）。

---

## §7 v5.22 待办 + 用户下一步建议

### 7.1 v5.22 待办（22 项 defer + 5 项测试缺口）

#### A. 安全维度 defer（5 项）

- SEC-21-3：cleanup 端点加 IP 维度速率限制
- SEC-21-4：plan 归属级联审计（可接受现状，可选）
- SEC-21-5：`refreshSessionLock` 失败加日志
- SEC-21-6：`aiPlanWg.Wait()` 加超时（`context.WithTimeout` 组合）
- SEC-21-7：`DBExecForTest` 加 `//go:build test` build tag

#### B. 正确性维度 defer（6 项）

- P2-3：`aiPlanWg.Wait()` 与 `shutdownCtx` 取消顺序显式同步
- P2-4：`CleanupOldAIPlans` 分批事务边界加日志
- P2-5：status 端点返回 `version` 字段避免重复拉取
- P2-6：`AbortController` 与 `aiMountedRef` 双重保护保持现状
- P2-7：加 `TestRefreshSessionLockSkippedForUnauthorizedProject` 测试
- P2-8：`aiPlanWg.Done()` 改为 `defer func() { Done(); recover() }()` 顺序

#### C. 性能维度 defer（3 项）

- PERF-2：status 端点 gzip 压缩（保持现状）
- PERF-5：AbortController CPU 占用 Chrome DevTools 量化
- PERF-6：索引写入开销量化（保持现状）

#### D. 测试覆盖维度 defer（5 项）

- P2-TC-1：status 端点响应体字节数断言
- P2-TC-2：`CleanupOldAIPlans` maxIterations 上限测试
- P2-TC-3：`TestPanicPathLastErrorTruncation` 测试
- P2-TC-4：`TestPanicDuringShutdownSkipsDBWrite` 测试
- P2-TC-5：TC-5 改用 `vi.setSystemTime` 显式控制时间

#### E. 文档/UI 维度 defer（3 项 + 1 P1 遗留）

- **NEW-1（P1 遗留）**：路线图 README.md V53 编号冲突，重命名历史段为 `V4-42` ~ `V4-53`
- NEW-3：AGENTS V113 / CLAUDE V113 追加 PERF-1 / SEC-21-1 / SEC-21-2 描述
- NEW-4：需求文档 L-06 注脚保持现状
- NEW-2：CHANGELOG 修复范围保持现状

### 7.2 用户下一步建议

1. **确认 commit**：审查本报告后，若同意提交，请明确指示 commit message 与是否包含 `docs/test-results-v5.19-*.txt`（共 8 个文件）。
2. **真机复测**：建议在 Android 设备上验证 AI 计划按钮在「有 clips」场景下的完整生成→轮询→展示流程（本轮浏览器抽查项目无 clips，按钮隐藏）。
3. **v5.22 规划**：优先处理 NEW-1（P1 遗留）和 P2-TC-3/4（panic 路径测试缺口），其余 defer 项可按优先级排期。

---

## §8 结论

v5.21 完成预定 13 项代码 + 10 项测试 + 10 项文档对齐 + 5 维度对抗审核 + 真机测试。

- **代码**：5 项 P2 全部实施，对抗审核发现的 7 项 P2 就地修复
- **测试**：10 项测试补全全绿，111 个 vitest + 13 个 Go 包全绿
- **文档**：10 项 DRIFT 全部闭合，6 份文档同步
- **审核**：0 P0 / 1 P1（遗留）/ 35 P2，已修复 7 项，defer 22 项，N/A 6 项
- **真机**：Docker 7 步全 PASS，浏览器 5 项 PASS（含 1 项预期 SKIP）

v5.21 达到交付标准，等待用户确认 commit。
