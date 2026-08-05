# v5.22 对抗审核报告 — 正确性维度

- **审核时间**：2026-07-21
- **审核范围**：v5.22 改动文件（v5.21 V113/V114 实际改动 + v5.22 NEW-5）
- **审核方法论**：参照 `docs/superpowers/audit-checklist.md` §2.2 正确性维度 7 项 checklist
- **结果汇总**：**0 P0 / 0 P1 / 2 P2**（2 项均建议 defer v5.23，不阻塞 tag）

---

## 1. 审核结果汇总

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| P2-NEW-1 | P2 | 🟡 defer v5.23 | `CleanupOldAIPlans` 「reached maxIterations」日志在边界场景（恰好 10000 条全部删除）下消息误导性 |
| P2-NEW-2 | P2 | 🟡 defer v5.23 | `runAIPlanGeneration` panic 路径（api.go:5988）忽略 `UpdateAIPlanResult` 错误，与正常错误路径 / marshal 失败路径错误处理不一致 |

---

## 2. V113/V114 已闭合项验证

### 2.1 P2-4 — CleanupOldAIPlans 分批日志（V113 已实施）✅

- **位置**：[internal/store/store.go:2151-2183](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2151-L2183)
- **审核结论**：✅ 实施正确，三种场景日志齐全：
  1. **批次失败**：`log.Printf("CleanupOldAIPlans: batch %d failed (deleted so far=%d): %v", i+1, totalDeleted, err)`（行 2168）— 含批次号 + 已删除累计数 + 错误，运维可定位失败批次。
  2. **完成**：`log.Printf("CleanupOldAIPlans: completed in %d batches, deleted=%d", iterationsUsed, totalDeleted)`（行 2181）— 含实际批次数 + 总删除数。
  3. **maxIterations WARN**：`log.Printf("CleanupOldAIPlans: reached maxIterations=%d (deleted=%d), remaining records will be cleaned next run", maxIterations, totalDeleted)`（行 2179）— 含上限值 + 已删除数 + 后续清理提示。
- **日志级别**：使用 `log.Printf`（非 `logInternalError`），与「清理是正常操作非错误」的注释一致（行 2152）。
- **断言强度**：`TestCleanupOldAIPlansMaxIterations` 验证 `strings.Contains(logStr, "reached maxIterations")`（行 2229），覆盖核心 WARN 关键词。
- **唯一缺陷**：见 §3 P2-NEW-1（边界场景日志消息误导性，非实施缺陷）。

### 2.2 P2-7 — TestRefreshSessionLockSkippedForUnauthorizedProject（V113 已补测试）✅

- **位置**：[internal/api/ai_plan_status_endpoint_test.go:191-229](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_status_endpoint_test.go#L191-L229)
- **审核结论**：✅ 测试断言强度足够，真实验证「无权限时 refreshSessionLock 不被调用」：
  1. **强断言**：`if fakeLocker.refreshCount > 0 { t.Fatalf(...) }`（行 225）— `refreshCount` 为 `int32` 计数器，`> 0` 等价于「至少调用一次」，反向即「必须恰好 0 次」。比 `toHaveBeenCalled` 更强。
  2. **真实场景**：使用 `pid=999999`（不存在项目）+ `planID` 属于其他项目，触发 `projectBelongsToUser` 返回 404 → handler 提前 return（api.go:6108-6111），不会执行到 `refreshSessionLock`（api.go:6113）。
  3. **fakeSessionLocker**（ai_plan_session_lock_test.go:24-33）使用 `atomic.AddInt32` 保证并发安全，捕获 Refresh 调用次数。
  4. **RED 验证**：若 `refreshSessionLock` 误移到 `projectBelongsToUser` 之前（如 v3.8 SEC-4 之前的 bug），`refreshCount > 0` 断言会失败。

### 2.3 P2-8 — aiPlanWg.Done() panic 兜底（V113 评估）✅

- **位置**：[internal/api/api.go:5957-5963](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5957-L5963)
- **审核结论**：✅ V113 评估正确，「defer 在 panic 时会执行」成立：
  - `goAIPlanGeneration` 内 `defer s.aiPlanWg.Done()` 在外层 goroutine。
  - `runAIPlanGeneration` 内 `defer func() { if r := recover(); r != nil { ... } }()` 是第一个 defer。
  - 当 `runAIPlanGeneration` 内 panic 时：
    1. `runAIPlanGeneration` 内 recover() defer 捕获 panic，函数正常返回。
    2. 控制权回到外层 goroutine，`defer s.aiPlanWg.Done()` 执行，WaitGroup 计数减一。
  - 唯一不触发的场景：Go runtime 致命错误（OOM / stack overflow），此类场景下进程已死，WaitGroup 阻塞无意义。V113 评估与 Go runtime 语义一致。
  - **建议 v5.23 不再调整 defer 顺序**：`defer func() { Done(); recover() }()` 模式在 OOM 场景同样无效（runtime 不执行任何 defer），与当前实现等价。

### 2.4 P2-3 — aiPlanWg.Wait 与 shutdownCtx 取消顺序（V114 评估）✅

- **位置**：[internal/api/api.go:530-548](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L530-L548)（`WaitBackgroundTimeout`）+ [api.go:5972-6035](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5972-L6035)（`runAIPlanGeneration`）
- **审核结论**：✅ V114 评估成立，「V112 WaitBackgroundTimeout 已显式同步」：
  - `WaitBackgroundTimeout(d)` 并行 wait `bgWG` + `aiPlanWg`，超时 `d` 后日志并返回。
  - `runAIPlanGeneration` 在三处检查 `shutdownCtx.Err() != nil` 跳过 `UpdateAIPlanResult`：
    1. panic recover 路径（api.go:5978-5981）
    2. LLM 错误路径（api.go:6000-6003）
    3. LLM 成功后写入前（api.go:6020-6023）
  - 即使 `WaitBackgroundTimeout(30s)` 超时提前返回、main.go 调 `st.Close()`，goroutine 仍在后台运行；当 goroutine 最终退出（jobContext 90s 兜底）时，`shutdownCtx.Err() != nil` 检查保证不写已关 DB。
  - SEC-21-2 修复（panic 路径 shutdownCtx 检查）与 CORR-8 主路径修复共同构成双重防线，P2-3 关注的「Wait 与 ctx 取消顺序」已被现有实现隐式覆盖。

### 2.5 P2-TC-3 — TestPanicPathLastErrorTruncation ✅

- **位置**：[internal/api/ai_plan_async_test.go:266-341](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_async_test.go#L266-L341)
- **审核结论**：✅ 真实触发 panic 并验证 500 字符截断：
  1. **真实 panic**：`mockLLMClient{panicMsg: strings.Repeat("A", 600)}` → `GeneratePlan` 内 `panic(m.panicMsg)`，触发 `runAIPlanGeneration` 的 `defer recover()`。
  2. **截断验证**（4 重断言）：
     - `strings.HasPrefix(plan.LastError, "internal panic: ")` — 前缀正确（行 326）
     - `strings.HasSuffix(plan.LastError, "...(truncated)")` — 后缀正确（行 329）
     - `len(plan.LastError) < len(longPanicMsg)` — 严格短于原始 600 字符（行 334）
     - `len(plan.LastError) <= 529` — 上限断言（行 338）
  3. **实际长度计算**：`"internal panic: "`（15 字符）+ 485 个 'A' + `"...(truncated)"`（14 字符）= 514 字符，符合 `panicMsg[:500] + "...(truncated)"` 实现（api.go:5985-5987）。
  4. **边界覆盖不足**：未测试 `len(panicMsg) == 500`（不截断）与 `len(panicMsg) == 501`（截断）边界场景，但与正常错误路径行为一致（同样 `> 500` 严格大于），非阻断。

### 2.6 P2-TC-4 — TestPanicDuringShutdownSkipsDBWrite ✅

- **位置**：[internal/api/ai_plan_shutdown_test.go:208-276](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_shutdown_test.go#L208-L276)
- **审核结论**：✅ 真实构造「shutdown 期间 panic」场景：
  1. **mockLLMClient 新字段 `panicOnCtxDone`**（api_test.go:1699）：`ctx.Done()` 触发时 `panic(m.panicMsg)` 而非返回 `ctx.Err()`，模拟 shutdown 期间 LLM 内部清理资源触发 nil 解引用。
  2. **场景构造**：
     - `delay=500ms` + `panicOnCtxDone=true` + `panicMsg="simulated panic during ctx cancel"`
     - POST 立即返回 202，goroutine 启动进入 `select { case <-time.After(500ms): case <-ctx.Done(): }`
     - `apiSrv.BeginShutdown()` 取消 `shutdownCtx`，派生的 `jobContext` 立即 `ctx.Done()`
     - mock panic → `runAIPlanGeneration` 的 `defer recover()` 捕获
     - recover 内检查 `shutdownCtx.Err() != nil`（行 5978）→ 跳过 `UpdateAIPlanResult`（行 5980）
  3. **强断言**：
     - `plan.Status == "generating"`（行 269）— 验证跳过写入，记录保持初始状态
     - `plan.LastError == ""`（行 273）— 验证未写入 panic message
  4. **RED 验证**：若 panic 路径未检查 `shutdownCtx.Err()`，recover 会调 `UpdateAIPlanResult` 写入 `status='failed'` + `last_error='internal panic: ...'`，两个断言都会失败。

### 2.7 P2-TC-2 — TestCleanupOldAIPlansMaxIterations ✅

- **位置**：[internal/api/ai_plan_cleanup_test.go:194-241](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_cleanup_test.go#L194-L241)
- **审核结论**：✅ 真实构造 10010 条记录验证上限：
  1. **数据量**：10010 条过期 failed 记录（`created_at='2020-01-01 00:00:00'`），批量事务加速（`BEGIN` ... 10010 次 `INSERT` ... `COMMIT`）。
  2. **核心断言**：
     - `deleted == 10000`（行 224）— 100 iterations × 100 batch = 10000 行
     - `strings.Contains(logStr, "reached maxIterations")`（行 2229）— WARN 日志关键词
     - `remaining == 10`（行 238）— 10010 - 10000 = 10 条未删除
  3. **日志捕获**：`log.SetOutput(&logBuf)` + `log.SetFlags(0)` + `t.Cleanup` 恢复（行 209-217）。`api` 包无 `t.Parallel()` 调用（已 grep 验证），全局 `log` 状态突变不会引发并发 flaky。
  4. **边界覆盖**：10010 条恰好超过 10000 上限 10 条，验证「不无限循环」+ 「剩余下次清理」语义。

### 2.8 NEW-1 — V4-42~V4-53 历史段重命名 ✅

- **位置**：[docs/superpowers/plans/README.md:62-77](file:///e:/Qin/ai/new_docket_cut/docs/superpowers/plans/README.md#L62-L77)
- **审核结论**：✅ 重命名干净，无遗漏历史引用导致断链：
  1. **重命名范围**：历史段（v4.5-v5.6 持续审查，已归档）12 个条目从 `V42` ~ `V53` 改为 `V4-42` ~ `V4-53`。
  2. **分隔标题**：`### 历史路线图（v4.5-v5.6 持续审查，已归档）`（行 62）+ 注释说明「与上方 V42-V53（v5.14-v5.21 段）不冲突」（行 64）。
  3. **跨文档引用扫描**（grep `V4-4[2-9]|V4-5[0-3]` 全 `docs/` 目录）：
     - `docs/agent-prompt-v5.22.md`：描述本轮重命名动作（行 57/159/242/290），引用正确。
     - `docs/review-v5.21-adversarial-docs-ui-drift.md:33`：v5.21 建议重命名，引用正确。
     - `docs/review-v5.21-report.md:277`：defer 登记，引用正确。
     - **无遗漏引用**：未发现任何文档仍以 `V42` ~ `V53` 指代 v4.5-v5.6 历史段。
  4. **现代段保留**：v5.14-v5.21 段仍使用 `V42` ~ `V53`（行 8-19），与现代路线图编号一致。

### 2.9 NEW-5 — PERF-5 文档行号准确性 ✅

- **位置**：[docs/perf/abortcontroller-cpu-benchmark.md](file:///e:/Qin/ai/new_docket_cut/docs/perf/abortcontroller-cpu-benchmark.md)
- **审核结论**：✅ v5.21 PERF-7 改造行号全部准确：

  | 文档描述 | 实际行号 | 准确性 |
  |----------|----------|--------|
  | `aiPlanAbortRef` 声明（§1.2 引用 `EditorPage.tsx:92`） | [EditorPage.tsx:92](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.tsx#L92) | ✅ 准确 |
  | 重新点击 abort 旧轮询（§1.2 引用 `EditorPage.tsx:1144-1146`） | [EditorPage.tsx:1144-1146](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.tsx#L1144-L1146) | ✅ 准确 |
  | `signal.addEventListener("abort")`（§1.2 引用 `EditorPage.tsx:1158-1161`） | [EditorPage.tsx:1158-1161](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.tsx#L1158-L1161) | ✅ 准确 |
  | unmount 清理 abort（§1.2 引用 `EditorPage.tsx:1267-1270`） | [EditorPage.tsx:1267-1270](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.tsx#L1267-L1270) | ✅ 准确 |
  | §6 引用 `EditorPage.tsx:91-92` | [EditorPage.tsx:91-92](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.tsx#L91-L92)（注释 + 声明） | ✅ 准确 |

- **理论分析**：v5.20 setTimeout 最坏 2000ms 清理 vs v5.21 AbortController < 3ms，改善 ~666x，逻辑自洽（基于浏览器原生 abort 事件同步 dispatch 语义）。
- **诚实标注**：§3.4 明确「未实测原因」+「定性结论明确，定量数据需实测」，未夸大结论。

### 2.10 TC-5 — vi.useFakeTimers({ now: startNow }) 改造 ✅

- **位置**：[web/src/EditorPage.test.tsx:748-779](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.test.tsx#L748-L779)
- **审核结论**：✅ 改造降低 flaky 风险，未引入新 flaky：
  1. **改造前 flaky 来源**：原实现仅靠 `advanceTimersByTimeAsync` 推进 fake timer，但 `Date.now()` 与 fake timer 不一定同步（取决于 vitest 版本与配置），若代码引入 `performance.now()` 或其他时间源可能失配。
  2. **改造后确定性**：
     - 先在 real timers 下 `findByText`（行 762）避免 fake timers 卡 `findByText`。
     - 固定起始时间 `startNow = new Date("2026-07-21T00:00:00Z").getTime()`（行 764）。
     - `vi.useFakeTimers({ now: startNow })`（行 765）同时设置 fake timers + `Date.now()` 起点。
     - `deadline = startNow + 120000`（EditorPage.tsx:1153）确定性强。
     - 分两次推进 `advanceTimersByTimeAsync(60000)` + `advanceTimersByTimeAsync(61000)` = 121s（行 770-771），> 120s deadline 触发超时分支。
     - 切回 real timers（行 773）让后续 `waitFor` 正常工作。
  3. **新 flaky 风险评估**：
     - `vi.useFakeTimers({ now })` 在 vitest 1.x+ 已稳定支持 `Date.now()` 控制。
     - 代码使用 `Date.now()` 而非 `performance.now()`（EditorPage.tsx:1153/1155），与 fake timers 时间源一致。
     - mock fetch 不依赖真实时间，无并发时间源冲突。
  4. **断言强度**：`waitFor(() => expect(screen.getByText(/AI 计划生成超时/)).toBeInTheDocument())`（行 776）+ `expect(screen.getByText("✨ 生成 AI 计划")).not.toBeDisabled()`（行 778），验证超时文案 + 按钮恢复可点击。

---

## 3. 新发现问题详情

### P2-NEW-1 — CleanupOldAIPlans 「reached maxIterations」日志边界场景误导性

- **位置**：[internal/store/store.go:2177-2182](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2177-L2182)
- **问题**：日志判断条件 `if iterationsUsed == maxIterations` 仅检查「循环跑满 100 次」，未检查「最后一次 `n` 是否为 0」。当数据库恰好有 10000 条待删除记录时：
  - 迭代 0-99 每次删除 100 条，totalDeleted=10000，最后一次 `n=100`（不为 0，不 break）。
  - 循环因 `i < maxIterations` 退出，`iterationsUsed == maxIterations` 为 true。
  - 日志输出：「reached maxIterations=100 (deleted=10000), remaining records will be cleaned next run」。
  - **实际剩余 0 条**，但日志说「remaining records will be cleaned next run」，运维可能误判为「异常库未清理完」。
- **严重度**：P2（仅日志诊断准确性，不影响清理正确性；下次启动 cleanup 会删 0 条快速返回，无副作用）。
- **建议修复**（< 5 行）：在循环后查询剩余数，或改日志文案为中性：

  ```go
  // 方案 A：删除「remaining records」措辞
  log.Printf("CleanupOldAIPlans: reached maxIterations=%d (deleted=%d), run cleanup again to verify no remaining records", maxIterations, totalDeleted)
  // 方案 B：查询剩余数后条件分支
  var remaining int
  s.db.QueryRow("SELECT COUNT(*) FROM ai_plans WHERE status IN ('applied','rejected','failed') AND created_at < datetime('now', ?)", fmt.Sprintf("-%d days", keepDays)).Scan(&remaining)
  if remaining > 0 {
      log.Printf("CleanupOldAIPlans: reached maxIterations=%d (deleted=%d, remaining=%d)", maxIterations, totalDeleted, remaining)
  } else {
      log.Printf("CleanupOldAIPlans: completed at maxIterations=%d (deleted=%d, no remaining)", maxIterations, totalDeleted)
  }
  ```

- **处置**：🟡 defer v5.23（日志诊断准确性，非阻断；当前 `TestCleanupOldAIPlansMaxIterations` 已断言 `strings.Contains(logStr, "reached maxIterations")`，关键词覆盖足够，不要求文案精确）。

### P2-NEW-2 — runAIPlanGeneration panic 路径忽略 UpdateAIPlanResult 错误（错误处理不一致）

- **位置**：[internal/api/api.go:5988](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5988)
- **问题**：panic 路径使用 `_ = s.d.Store.UpdateAIPlanResult(planID, "", "failed", panicMsg)` 忽略返回错误，与同类错误路径行为不一致：

  | 路径 | 位置 | 错误处理 |
  |------|------|----------|
  | panic recover | api.go:5988 | `_ = UpdateAIPlanResult(...)` 忽略错误 |
  | LLM 错误 | api.go:6013-6015 | `if uerr := ...; uerr != nil { log.Printf(...) }` 记录错误 |
  | marshal 失败 | api.go:6027-6029 | `if uerr := ...; uerr != nil { log.Printf(...) }` 记录错误 |
  | 成功写入 | api.go:6032-6034 | `if uerr := ...; uerr != nil { log.Printf(...) }` 记录错误 |

- **影响**：若 panic 路径 `UpdateAIPlanResult` 失败（如 DB 错误、连接断开），plan 会永久卡在 `'generating'` 状态，且无诊断日志。下次启动期 `RecoverStaleGeneratingPlans` 会兜底升级为 `'failed'`，最终一致性保证，但中间窗口无日志可诊断。
- **严重度**：P2（错误处理一致性违反 audit-checklist.md §2.2「错误处理一致性」原则；最终一致性由 `RecoverStaleGeneratingPlans` 兜底；不影响 tag）。
- **建议修复**（< 5 行）：

  ```go
  if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", panicMsg); uerr != nil {
      log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed after panic (planID=%d): %v", planID, uerr)
  }
  ```

- **处置**：🟡 defer v5.23（< 5 行可快速修复，但 v5.22 仅做对抗审核验证不修改代码；`RecoverStaleGeneratingPlans` 启动期兜底已保证最终一致性，非阻断）。

---

## 4. 不在审核范围

- v5.20 / v5.21 已闭合的 P0 / P1 项（CORR-1/2/7/8/12、SEC-1/2/3/5/6、PERF-1/3/4/7、TC-1/2/6/7/8/9/10/11/12 等）
- v5.22 未实施的 defer 项（SEC-21-3/4/5/6/7、P2-5/6、PERF-2/6）— 这些项在 v5.21 主报告 §7.1 登记，V113/V114 评估后未实施，仍为 v5.23+ 待办，不在本轮正确性维度审核范围
- v5.20 / v5.21 评估为「可接受现状」或「N/A」的项
- v5.17 resume 预研（用户已确认 No-Go / 跳过 POC）
- 性能维度（PERF-2/5/6）、安全维度（SEC-21-3/4/5/6/7）、测试覆盖维度（断言强度细节）、文档/UI 一致性维度 — 由对应分维度报告覆盖

---

## 5. 结论

v5.22 改动（v5.21 V113/V114 实际改动 + v5.22 NEW-5）**未引入 P0 / P1 正确性问题**。

V113/V114 已闭合项验证（9 项）全部通过：

- P2-4 CleanupOldAIPlans 分批日志三种场景齐全 ✅
- P2-7 TestRefreshSessionLockSkippedForUnauthorizedProject 断言强度足够 ✅
- P2-8 aiPlanWg.Done() panic 兜底 V113 评估正确 ✅
- P2-3 aiPlanWg.Wait + shutdownCtx 同步 V114 评估正确 ✅
- P2-TC-3 TestPanicPathLastErrorTruncation 真实触发 panic + 4 重截断断言 ✅
- P2-TC-4 TestPanicDuringShutdownSkipsDBWrite 真实构造 shutdown 期间 panic 场景 ✅
- P2-TC-2 TestCleanupOldAIPlansMaxIterations 真实 10010 条记录 + 上限验证 ✅
- NEW-1 V4-42~V4-53 重命名干净，无遗漏历史引用 ✅
- NEW-5 PERF-5 文档行号全部准确 ✅
- TC-5 vi.useFakeTimers({ now: startNow }) 改造降低 flaky 风险，未引入新 flaky ✅

新发现 2 项 P2 均为低风险，建议 defer v5.23：

- P2-NEW-1：CleanupOldAIPlans maxIterations 日志边界场景误导性（仅诊断准确性）
- P2-NEW-2：runAIPlanGeneration panic 路径忽略 UpdateAIPlanResult 错误（最终一致性已由 RecoverStaleGeneratingPlans 兜底）

**可 tag v5.22**。
