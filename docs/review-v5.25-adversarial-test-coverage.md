# v5.25 测试覆盖维度对抗审核报告

- **报告版本**：V1
- **审核范围**：v5.25 本轮改动 7 个文件（P2-TC-COV-11~18 测试覆盖维度 8 项 P2 defer 收尾 + truncateForLog helper 重构 + verify_no_test_helpers_selftest.sh 新建）
- **审核维度**：测试覆盖（Test Coverage）
- **审核方法**：codex-engineering-workflows `code-review-bugfix` 工作流 + `code-review-and-quality` 专项 + `docs/superpowers/audit-checklist.md` §2.4 测试覆盖维度 checklist
- **基线**：`docs/review-v5.24-adversarial-test-coverage.md`（0 P0 / 0 P1 / 8 P2 defer v5.25+）
- **审核人**：codex-engineering-workflows code-review-bugfix
- **审核时间**：2026-07-22

---

## §1 审核范围

### 1.1 本轮改动文件清单（7 个）

| # | 文件 | 改动类型 | 测试覆盖审核点 |
|---|------|---------|---------------|
| 1 | `internal/api/api.go` | 新增 `truncateForLog` helper（行 5965-5974）+ 重构 `runAIPlanGeneration` 4 处错误路径调用 helper（行 5986-6064） | helper 单元测试覆盖、4 处路径集成覆盖、log 截断分支覆盖 |
| 2 | `internal/api/ai_plan_async_test.go` | 新增 3 个测试：`TestTruncateForLogHelper`（行 794-817）+ `TestPanicPathLastErrorTruncationBranch`（行 819-903）+ `TestMarshalFailureLastErrorTruncation`（行 905-989） | helper 边界覆盖、panic 路径截断断言强度、marshal 失败路径截断真实性 |
| 3 | `internal/api/ai_plan_cleanup_test.go` | 新增 `TestCleanupOldAIPlansMaxIterationsBoundary`（行 414-501，3 个子用例 99/100/101 批）+ 扩展 `TestSeedFailedAIPlansForTestBoundary` 追加 999/10000 边界（行 379-412）+ 清理顺序契约注释（行 369-378） | 边界值覆盖完整性、断言强度、清理顺序契约文档化 |
| 4 | `internal/api/ai_plan_shutdown_test.go` | 新增 `TestShutdownCtxCheckAllFourPaths`（行 390-447，源码结构验证 4 处 `s.shutdownCtx.Err()` 调用） | 源码结构验证有效性、脆弱性评估、TOCTOU 限制权衡 |
| 5 | `scripts/verify_no_test_helpers_selftest.sh`（新建） | P2-TC-COV-18 脚本自测试（77 行） | 自测试逻辑正确性、备份/恢复机制、CI 集成评估 |
| 6 | `web/src/EditorPage.test.tsx` | 新增 P2-TC-COV-13 flaky 风险测试（行 832-868，`vi.useFakeTimers` + `realElapsed < 5000ms`） | fake timers 有效性、阈值稳定性、新 flaky 风险 |
| 7 | `docs/review-v5.25-structured-analysis.md` | 阶段 1+2+3 产物（P2-TC-COV-14 跨版本闭环验证登记） | 跨版本闭环验证方法完整性 |

### 1.2 非目标

- 勿重新审核 v5.20-v5.24 已闭合的 P0/P1 项
- 勿修改 v5.24 spec/plan/CHANGELOG/AGENTS/CLAUDE 中已对齐的描述
- 勿把 v5.17 resume 预研当未完成项
- 勿审核 resume POC / 动态超时 / 历史「仅失败」筛选 / L-11 APK 真机构建

---

## §2 审核方法

1. 读取 `docs/review-v5.24-report.md` §7.1 确认 28 项 P2 defer 清单基线
2. 读取 `docs/review-v5.24-adversarial-test-coverage.md` 确认 v5.24 测试覆盖维度基线（0 P0 / 0 P1 / 8 P2 defer）
3. 读取本轮修改的所有测试文件全文 + 关联生产代码（`api.go:5965-6064`）
4. 对 10 项审核重点逐一做根因分析
5. 验证源码结构（`grep "s.shutdownCtx.Err()"` 确认 4 处调用）
6. 验证测试断言强度（强断言 vs 弱断言、独立测试 vs 间接覆盖）
7. 验证跨版本闭环（搜索 `docs/review-v5.25-report.md` 是否存在）
8. 按 P0（阻塞 tag）/ P1（tag 前必修 + 回归测试）/ P2（快速修复或 defer v5.26）分级

---

## §3 审核结果

### 3.1 P0 问题（阻塞 tag）

**无。**

### 3.2 P1 问题（tag 前必修，配套回归测试）

**无。**

### 3.3 P2 问题（快速修复或 defer v5.26）

| 编号 | 简述 | 文件:行 | 分级建议 |
|------|------|---------|---------|
| P2-V25-TC-1 | v5.24 P2-TC-COV-11（log 截断分支）实际未闭环——v5.25 `TestPanicPathLastErrorTruncationBranch` 测试 DB 路径（`plan.LastError`）而非 log 路径（`log.Printf`） | `internal/api/ai_plan_async_test.go:819-903` + `internal/api/api.go:5992` | defer v5.26（< 30 分钟） |
| P2-V25-TC-2 | `TestMarshalFailureLastErrorTruncation` 未真实触发截断——NaN merr 仅 ~35 字符，500 截断分支不触发；测试注释承认「本测试仍 PASS」 | `internal/api/ai_plan_async_test.go:905-989` | defer v5.26（< 30 分钟） |
| P2-V25-TC-3 | P2-TC-COV-14 跨版本闭环验证未实际执行——structured-analysis §2.D 仅列表登记，实际验证应在 `docs/review-v5.25-report.md`（该文件不存在） | `docs/review-v5.25-structured-analysis.md:54` | v5.25 主报告闭环（< 30 分钟） |
| P2-V25-TC-4 | `TestShutdownCtxCheckAllFourPaths` 计数 `== 4` 断言脆弱——第 5 路径添加（含检查）会假阳性失败；函数拆分重构也会破坏 | `internal/api/ai_plan_shutdown_test.go:434-438` | 快速修复（< 5 行，改为 `>= 4` + 注释） |
| P2-V25-TC-5 | 前端新增测试数量 1 < 期望阈值 2——仅 P2-TC-COV-13 一个前端测试 | `web/src/EditorPage.test.tsx:839-868` | defer v5.26 |
| P2-V25-TC-6 | v5.24 P2-TC-COV-15（Windows 原生兼容性）在 v5.25 重新编号中静默丢弃——shell 兼容性已由 P2-SHELL-1 修复，Windows 原生 cmd/PowerShell 仍无法运行 bash 脚本 | `scripts/verify_no_test_helpers_selftest.sh:1` + `AGENTS.md` | defer v5.26（文档 < 5 行） |
| P2-V25-TC-7 | v5.24 P2-TC-COV-18（测试重叠）在 v5.25 加剧——marshal 失败路径现有 3 个测试覆盖（`TestGenerateAIPlanMarshalFailure` / `TestMarshalFailureWritesFailedStatus` / `TestMarshalFailureLastErrorTruncation`） | `internal/api/ai_plan_async_test.go:607-672` + `internal/api/ai_plan_shutdown_test.go:308-388` + `internal/api/ai_plan_async_test.go:919-989` | defer v5.26（合并 < 30 分钟） |
| P2-V25-TC-8 | `TestPanicPathLastErrorTruncationBranch` 断言 d（C 字符计数 `> 500`）较弱——实际 484 字符，断言仅捕获完全未截断，无法捕获 off-by-one（如截断至 501 字符） | `internal/api/ai_plan_async_test.go:900-902` | 快速修复（< 5 行，改为 `> 484`） |

**合计**：0 P0 / 0 P1 / 8 P2

---

## §4 详细审核记录

### §4.1 P2-TC-COV-11 panic 路径截断分支独立测试

**测试位置**：`internal/api/ai_plan_async_test.go:819-903` `TestPanicPathLastErrorTruncationBranch`

**审核结论**：部分达标，存在 P2-V25-TC-1（v5.24 P2-TC-COV-11 log 截断分支实际未闭环）

**逐项核查**：

1. **是否真实触发 panic 路径**：✅ 是。构造 1000 字符 'C' 的 `panicMsg`，`mockLLMClient` 在 `GeneratePlan` 中 panic，进入 `defer recover()` 路径。
2. **断言是否检查 `last_error ≤ 500 字符`（不是 ≥，是 ≤）**：✅ 正确。断言 c（行 894-897）检查 `len(plan.LastError) > 514` 即 ≤ 514（500 截断 + 14 后缀）。注意：实际断言是 ≤ 514 而非 ≤ 500，这与 `truncateForLog` 返回 `maxLen + 14` 的语义一致，正确。
3. **是否独立测试（不依赖其他测试的副作用）**：✅ 是。测试自建 `store.Open(":memory:")` + `httptest.NewServer`，不共享状态。
4. **是否覆盖 panic 路径的 shutdownCtx 取消 + 未取消两种场景**：⚠️ 仅覆盖未取消场景。
   - 未取消场景：本测试未调 `BeginShutdown`，`shutdownCtx.Err() == nil`，进入 `UpdateAIPlanResult` 调用路径，写入 `plan.LastError` ✅
   - 取消场景：由 `TestPanicDuringShutdownSkipsDBWrite`（`ai_plan_shutdown_test.go:211-279`）覆盖，但该测试用短 `panicMsg`（"simulated panic during ctx cancel"）且断言 `plan.Status == "generating"` + `plan.LastError == ""`（跳过写入），不验证截断行为。
   - **设计合理性**：当 `shutdownCtx` 取消时，代码在 `api.go:5995-5998` 提前 `return`，`panicMsg`（行 6001）根本不计算，`UpdateAIPlanResult` 不调用。因此「shutdownCtx 取消时截断」无意义——截断逻辑仅在写入 DB 时生效，跳过写入时截断无关。这是合理的设计，不构成缺口。

**关键发现 P2-V25-TC-1**：

v5.24 P2-TC-COV-11 登记的问题是「P2-SEC-1 panic **日志**截断分支（`panicLogMsg > 500`）无测试覆盖」——明确指向 **log 路径**（`log.Printf`），而非 DB 路径（`plan.LastError`）。v5.24 报告原文：

> 此处的 `panicLogMsg`（写入日志）与下方 `panicMsg`（写入 DB，line 5991-5994）是**两条独立的截断路径**

v5.25 `TestPanicPathLastErrorTruncationBranch` 测试的是 `plan.LastError`（DB 路径），与既有 `TestPanicPathLastErrorTruncation`（v5.21 P2-TC-3，600 字符 'A'）覆盖**相同路径**，仅断言更细化（prefix + suffix + count）。**v5.24 P2-TC-COV-11 登记的 log 路径截断分支仍无集成测试**：

- `api.go:5992`：`log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, truncateForLog(rStr, 500))` —— `truncateForLog` 集成调用无测试覆盖
- 若有人删除 `truncateForLog(rStr, 500)` 改回 `rStr`，无测试失败
- `TestPanicPathUpdateAIPlanResultErrorLogged`（行 716-789）捕获了 log 输出，但 `panicMsg` 仅 28 字符（"test panic for uerr coverage"），不触发截断
- `TestTruncateForLogHelper` 单元测试覆盖 helper 本身，但不覆盖「helper 被正确集成到 log.Printf 调用」

**影响**：低。helper 已被单元测试覆盖，集成回归风险是 log 文件膨胀（4MB panic 消息写入日志），不影响正确性/安全性。

**修复建议**：扩展 `TestPanicPathUpdateAIPlanResultErrorLogged`，将 `panicMsg` 改为 > 500 字符（如 `strings.Repeat("X", 600)`），在已有 log 捕获基础上追加断言：log 含 "...(truncated)" 后缀且 log 行长度 ≤ 514 + 前缀长度。

---

### §4.2 P2-TC-COV-12 marshal 失败路径 merr 截断测试

**测试位置**：`internal/api/ai_plan_async_test.go:905-989` `TestMarshalFailureLastErrorTruncation`

**审核结论**：部分达标，存在 P2-V25-TC-2（未真实触发截断）

**逐项核查**：

1. **是否真实触发 marshal 失败（用 NaN）**：✅ 是。`planOutput.Items[0].AtSec = math.NaN()` 让 `json.Marshal` 返回 `"json: unsupported value: NaN"` 错误。
2. **断言是否检查 merr 截断至 500 字符**：⚠️ 断言存在但未实际触发截断。
   - 断言 4（行 986-988）：`if len(plan.LastError) > 514` —— 检查 ≤ 514 ✅
   - 但 NaN 的 merr.Error() = "json: unsupported value: NaN"（约 35 字符），加上前缀 "marshal plan output: "（22 字符）= 约 57 字符，**远低于 500 截断阈值**
   - 测试注释（行 913-917）明确承认：「虽然实际 merr 较短不会触发截断，但验证 truncateForLog 被调用」「若 P2-SEC-3 修复被回退（删除 truncateForLog 调用），last_error 仍为短消息，本测试仍 PASS（因 merr 短）」
3. **与 P2-SEC-3 修复的对应关系**：⚠️ 间接覆盖。
   - P2-SEC-3 修复在 `api.go:6053`：`marshalErrMsg := truncateForLog("marshal plan output: "+merr.Error(), 500)`
   - 本测试验证 `plan.LastError` 以 "marshal plan output: " 开头 + 含 "NaN" + 长度 ≤ 514
   - 但因 merr 短，即使删除 `truncateForLog` 调用改回 `"marshal plan output: "+merr.Error()`，本测试仍 PASS
   - `truncateForLog` helper 本身由 `TestTruncateForLogHelper` 独立覆盖 ✅
4. **是否覆盖 marshal 失败路径的 shutdownCtx 取消 + 未取消两种场景**：⚠️ 仅覆盖未取消场景。
   - 未取消场景：本测试 + 既有 `TestMarshalFailureWritesFailedStatus` + `TestGenerateAIPlanMarshalFailure` 均覆盖 ✅
   - 取消场景：TOCTOU 限制——`api.go:6037` success-path 检查总先于 `api.go:6047` marshal 失败检查，若 `shutdownCtx` 已取消 success-path 会 `return`，永远到不了 marshal 失败路径。这是客观限制，由 `TestShutdownCtxCheckAllFourPaths` 源码结构验证补足（见 §4.6）。

**关键发现 P2-V25-TC-2**：

测试注释坦诚承认「本测试仍 PASS（因 merr 短）」——这是一个**弱断言**。P2-SEC-3 修复的核心是「merr 含 4MB 响应体时截断」，但测试构造的 merr 仅 35 字符，不触发截断分支。若 `truncateForLog` 调用被删除，本测试不会失败。

**影响**：低。helper 已被单元测试覆盖，且 marshal 失败场景下 merr 通常是 Go 标准库错误（短消息），4MB merr 是理论场景。

**修复建议**：注入自定义 `MarshalJSON` 方法返回长 error（如 `fmt.Errorf("%s", strings.Repeat("E", 4000))`），构造 > 500 字符 merr，验证 `plan.LastError` ≤ 514 + 含 "...(truncated)" 后缀。

---

### §4.3 P2-TC-COV-13 时序依赖 flaky 风险测试

**测试位置**：`web/src/EditorPage.test.tsx:832-868` `v5.25 P2-TC-COV-13: 轮询超时测试不依赖真实时间`

**审核结论**：✅ 达标

**逐项核查**：

1. **是否使用 `vi.useFakeTimers`**：✅ 是。行 855 `vi.useFakeTimers({ now: startNow })`。
2. **`realElapsed < 5000ms` 断言是否能稳定通过**：✅ 是。
   - `realStart` 在 `useFakeTimers` 之前捕获（行 854）
   - `realElapsed = Date.now() - realStart` 在 `useRealTimers` 之后捕获（行 861）
   - `useFakeTimers` 期间 `Date.now()` 返回 fake 时间，但 `useRealTimers` 后恢复真实时间
   - 实际真实耗时 = `fireEvent.click` + `advanceTimersByTimeAsync(121000)` + `useRealTimers` ≈ < 1s（jsdom + mock resolve）
   - 5s 阈值留足 5 倍容错空间 ✅
3. **是否真实验证「轮询超时测试不依赖真实时间」**：✅ 是。
   - `advanceTimersByTimeAsync(121000)` 瞬时推进 121s（fake timer），不消耗真实时间
   - 若有人误删 `useFakeTimers` 或改为 `await sleep(121000)`，真实耗时 > 121s > 5s，断言失败 ✅
4. **测试本身是否会引入新的 flaky 风险**：⚠️ 低风险。
   - 5s 阈值在极慢 CI（如 CPU 限流 0.1）上可能不够，但相比 121s 真实等待是大幅收紧
   - `waitFor` 轮询超时（默认 1000ms）在 fake timer 模式下行为需注意——测试在 `useRealTimers` 后才调 `waitFor`（行 864），避免 fake timer 干扰 `waitFor` 内部 `setTimeout`
   - 设计合理，新 flaky 风险可接受

**断言强度**：强。
- 断言 1：超时文案出现（场景正确触发）✅
- 断言 2：`realElapsed < 5000`（fake timers 确定性）✅

---

### §4.4 P2-TC-COV-14 跨版本闭环验证

**审核位置**：`docs/review-v5.25-structured-analysis.md` §2.D 行 54

**审核结论**：未达标，存在 P2-V25-TC-3（验证未实际执行）

**逐项核查**：

1. **审核 structured-analysis 中 P2-TC-COV-14 的验证方法**：
   - structured-analysis §2.D 行 54 登记为：`| P2-TC-COV-14 | docs/review-v5.25-report.md | 跨版本闭环验证 | 验证 v5.20-v5.24 所有 P0/P1 修复测试存在且通过 | 文档验证 |`
   - 「文件」列指向 `docs/review-v5.25-report.md`——**该文件不存在**（仅有 `review-v5.25-structured-analysis.md`）
   - structured-analysis 本身仅列表登记，未实际执行验证（未列出 v5.20-v5.24 各 P0/P1 项及其对应测试名）
2. **是否检查 v5.20-v5.24 所有 P0/P1 修复测试存在且通过**：❌ 未检查。
   - v5.24 报告 §5.1 显示 `go test -tags test ./... -short` 13 包全绿 + `vitest run` 781/781 全绿——所有测试通过
   - 但「跨版本闭环验证」要求**逐一对应** P0/P1 项 → 测试名，确认每项修复有专属回归测试
   - structured-analysis 未提供此对应表
3. **验证方法是否完整（是否覆盖所有 P0/P1 项）**：❌ 不完整。
   - v5.20-v5.24 累积 P0/P1 项约 10-15 项（含 v5.20 TC-1/CORR-1/SEC-1/PERF-6/DRIFT-1、v5.21 SEC-21-1/SEC-21-2/CORR-8、v5.23 P2-NEW-1/P2-NEW-2 等）
   - structured-analysis 未列出清单，无法确认覆盖完整性

**关键发现 P2-V25-TC-3**：

P2-TC-COV-14 在 structured-analysis 中仅为「占位登记」，实际跨版本闭环验证未执行。本轮声称「28 项全部处理」（§4 行 87），但 P2-TC-COV-14 的实际验证工作未落地。

**影响**：中。跨版本闭环验证是防回归的重要环节，缺失意味着 v5.20-v5.24 的 P0/P1 修复可能存在未察觉的测试缺口。

**修复建议**：在 v5.25 主报告（`docs/review-v5.25-report.md`）中追加 §「跨版本闭环验证」章节，列出 v5.20-v5.24 所有 P0/P1 项及其对应测试名 + 测试文件:行号 + 当前通过状态。

---

### §4.5 P2-TC-COV-15 maxIterations=100 边界值测试

**测试位置**：`internal/api/ai_plan_cleanup_test.go:414-501` `TestCleanupOldAIPlansMaxIterationsBoundary`

**审核结论**：✅ 达标

**逐项核查**：

1. **是否覆盖 99/100/101 三个边界用例**：✅ 是。表驱动测试 3 个子用例：
   - `99_batches_9900_below_max`：seedCount=9900
   - `100_batches_10000_exact_max_no_remaining`：seedCount=10000
   - `101_batches_10010_above_max`：seedCount=10010
2. **99 应全部清理、100 应全部清理、101 应保留部分**：✅ 正确。
   - 99 批（9900 条）：`wantDeleted=9900` + `wantRemaining=0` + `wantLogContains="completed in 99 batches"` ✅
   - 100 批（10000 条）：`wantDeleted=10000` + `wantRemaining=0` + `wantLogNotContain="reached maxIterations"`（v5.23 P2-NEW-1 修复：remaining=0 不打 WARN）✅
   - 101 批（10010 条）：`wantDeleted=10000`（maxIterations=100 × 100 = 10000 上限）+ `wantRemaining=10` + `wantLogContains="reached maxIterations"` ✅
   - 注意：用户任务描述说「101 应保留 1 条」，实际是保留 10 条（10010 - 10000 = 10），测试正确使用 10。
3. **断言强度是否足够（不只是「无 panic」，而是「正确清理数量」）**：✅ 强断言。
   - `deleted` 数量断言 ✅
   - `remaining` 数量断言 ✅
   - 日志含/不含子串断言 ✅
   - 不仅验证「无 panic」，还验证「正确清理数量」+「正确日志路径」

**额外亮点**：
- 99 批用例的 `wantLogContains="completed in 99 batches"` 验证了 `else if totalDeleted > 0` 分支（行 320-324 反向断言已验证该分支不打日志，本测试正向验证该分支打日志）
- 100 批用例与既有 `TestCleanupOldAIPlansExact10000Boundary` 覆盖相同场景，但本测试将其整合为表驱动，便于回归

---

### §4.6 P2-TC-COV-16 4 路径一致性测试

**测试位置**：`internal/api/ai_plan_shutdown_test.go:390-447` `TestShutdownCtxCheckAllFourPaths`

**审核结论**：部分达标，存在 P2-V25-TC-4（计数断言脆弱性）

**逐项核查**：

1. **源码结构验证是否能真实捕获回归**：✅ 是。
   - `strings.Count(funcBody, "s.shutdownCtx.Err()")` 计数 4 处调用
   - 当前 `api.go` 确认 4 处：行 5995（panic）/ 6019（LLM error）/ 6037（success）/ 6047（marshal failure）✅
   - 若任一路径的检查被删除，计数 < 4，断言失败 ✅
2. **`s.shutdownCtx.Err()` 前缀是否能精确排除注释中的文字提及**：✅ 是。
   - `api.go` 中注释提及 "shutdownCtx" 但不含 `s.shutdownCtx.Err()` 字面量
   - `s.` 前缀精确匹配代码调用，排除注释文字 ✅
   - 验证：`Grep "s\.shutdownCtx\.Err\(\)" internal/api/api.go` 命中 4 行，均为代码（非注释）✅
3. **是否有更可靠的运行时测试方法（TOCTOU 限制下的权衡）**：⚠️ 当前权衡合理但有局限。
   - panic 路径：`TestPanicDuringShutdownSkipsDBWrite` 运行时覆盖 ✅
   - LLM 错误/成功路径：`TestShutdownCtxCancelSkipsDBWrite` 运行时覆盖 ✅
   - marshal 失败路径：TOCTOU 限制——`api.go:6037` success-path 检查总先于 `api.go:6047` marshal 失败检查，无法运行时触发 shutdown + marshal 失败组合
   - 源码结构验证是 TOCTOU 限制下的合理妥协 ✅
4. **测试是否会因 api.go 行号变化而脆弱**：✅ 不脆弱。
   - 测试用 `strings.Index` 搜索函数签名，不依赖行号
   - 函数体重构（如重命名 `runAIPlanGeneration`）会触发 `t.Fatal("runAIPlanGeneration function not found")`，这是合理的回归提示

**关键发现 P2-V25-TC-4**：

计数 `== 4` 断言存在两个脆弱性：

1. **第 5 路径添加假阳性失败**：若未来新增第 5 条路径（如「plan_bytes 大小超限路径」）并正确添加 `s.shutdownCtx.Err()` 检查，计数变为 5，`== 4` 断言失败——这是**假阳性**（正确添加了检查却测试失败）。建议改为 `>= 4` + 注释说明「预期至少 4 处（panic/LLM error/success/marshal failure），新增路径应同步添加检查」。

2. **函数体提取逻辑假设函数签名单行**：`rest[len("func runAIPlanGeneration("):]` 假设 `func runAIPlanGeneration(` 后紧接参数在同一行。若未来函数签名换行（如多行参数列表），提取逻辑可能出错。但当前签名 `func (s *server) runAIPlanGeneration(projectID int64, planID int64, planInput llm.PlanInput)` 单行，风险低。

**额外验证**：`UpdateAIPlanResult` 计数 `>= 4`（行 443-447）——这是合理的下限断言，不脆弱 ✅

**影响**：低。当前 4 路径稳定，脆弱性在未来重构时才会显现。

**修复建议**：将 `count != 4` 改为 `count < 4`（行 435），注释说明「至少 4 处，新增路径应同步添加」。

---

### §4.7 P2-TC-COV-17 999/10000 边界补全

**测试位置**：`internal/api/ai_plan_cleanup_test.go:379-412` `TestSeedFailedAIPlansForTestBoundary`（扩展）

**审核结论**：✅ 达标

**逐项核查**：

1. **是否覆盖 999/10000 边界**：✅ 是。cases 数组（行 380-392）含 7 个用例：
   - `{"zero", 0, 0}`
   - `{"one", 1, 1}`
   - `{"sub_batch_999", 999, 999}` ← v5.25 P2-TC-COV-17 新增 ✅
   - `{"exact_batch", 1000, 1000}`
   - `{"batch_plus_one", 1001, 1001}`
   - `{"multi_batch_partial", 9999, 9999}`
   - `{"exact_10_batches_10000", 10000, 10000}` ← v5.25 P2-TC-COV-17 新增 ✅
2. **999 应全部清理、10000 应保留部分（或类似边界行为）**：⚠️ 澄清——本测试是 **helper 预置测试**，不是清理测试。
   - `seedFailedAIPlansForTest` 是 helper，负责**插入** `count` 条记录，不负责清理
   - 测试断言 `got == tc.want`：插入 999 条后 COUNT(*) = 999，插入 10000 条后 COUNT(*) = 10000 ✅
   - 「全部清理」/「保留部分」是 `TestCleanupOldAIPlansMaxIterationsBoundary` 的职责（见 §4.5），不是本测试
   - 用户任务描述的「全部清理/保留部分」措辞与本测试实际验证内容略有偏差，但本测试正确验证了 helper 的预置行为
3. **与 v5.24 P2-TC-COV-6 登记的对应关系**：✅ 对应。
   - v5.24 P2-TC-COV-17 登记「`TestSeedFailedAIPlansForTestBoundary` 边界遗漏（count=999 / count=10000）」
   - v5.25 在 cases 中追加 `{"sub_batch_999", 999, 999}` 和 `{"exact_10_batches_10000", 10000, 10000}` ✅
   - 边界分析：
     - count=999：1 批 999 行（不足 insertBatch=1000），验证 `if end > count` 触发截断 ✅
     - count=10000：10 批 1000 行（恰好整除多批），验证无最后一批未满 ✅

**断言强度**：强。通过实际 `COUNT(*)` 验证预置数量，不仅「无 panic」✅

---

### §4.8 P2-TC-COV-18 脚本自身测试

**测试位置**：`scripts/verify_no_test_helpers_selftest.sh`（新建，77 行）

**审核结论**：✅ 达标

**逐项核查**：

1. **是否正确验证 `verify_no_test_helpers_in_prod.sh`**：✅ 是。
   - 步骤 1（行 39-40）：备份原始 `store_test_helpers.go`
   - 步骤 2（行 42-45）：`tail -n +2` 删除第一行 `//go:build test`，模拟泄漏
   - 步骤 3（行 47-58）：运行 `verify_no_test_helpers_in_prod.sh`，期望 exit 1（检测到泄漏）
   - 步骤 4（行 60-73）：恢复原始文件，再次运行，期望 exit 0
2. **测试逻辑：删除 //go:build test tag 后脚本应 exit 1，恢复后应 exit 0**：✅ 正确。
   - `tail -n +2 "$BACKUP_FILE" > "$HELPERS_FILE"` 跳过第一行（`//go:build test`）✅
   - `set +e` + `bash "$VERIFY_SCRIPT" > /dev/null 2>&1` + `EXIT_CODE=$?` + `set -e` 正确捕获退出码 ✅
   - `if [ "$EXIT_CODE" -ne 1 ]` 验证泄漏时 exit 1 ✅
   - `if [ "$EXIT_CODE" -ne 0 ]` 验证恢复后 exit 0 ✅
3. **备份/恢复机制是否可靠（trap cleanup）**：✅ 可靠。
   - `trap cleanup EXIT INT TERM HUP`（行 36）覆盖正常退出 + 中断/终止/挂起信号 ✅
   - `cleanup` 函数检查 `[ -f "$BACKUP_FILE" ]` 后恢复，避免双调用问题 ✅
   - 步骤 4 显式调 `cleanup`（行 61），EXIT trap 再调一次——`cleanup` 内 `[ -f "$BACKUP_FILE" ]` 第二次为 false（已 `rm -f`），幂等 ✅
   - `BACKUP_FILE="$(mktemp)"`（无 `-t` 标志）跨平台兼容 ✅
4. **该自测试是否需要在 CI 中运行**：⚠️ 建议是，但项目无 CI。
   - 项目无 `.github/workflows/`（v5.24 报告确认）
   - 当前依赖 AGENTS.md 文档约束「commit 前必跑」
   - 建议未来 CI 配置后加入自测试 + verify 脚本到 CI 流水线
   - 当前可作为本地 pre-commit hook 或手动运行

**额外验证**：
- `set -euo pipefail`（行 19）启用严格模式 ✅
- `cd "$REPO_ROOT"`（行 23）确保从仓库根运行 ✅
- `VERIFY_SCRIPT="scripts/verify_no_test_helpers_in_prod.sh"` 路径正确 ✅

---

### §4.9 新增测试断言强度汇总

**统计**：

| 测试 | 文件 | 类型 | 断言强度 | 评级 |
|------|------|------|---------|------|
| `TestTruncateForLogHelper` | `ai_plan_async_test.go:794-817` | 后端单元 | 强（6 个 case 含边界 0/500/501/4000，全等断言 `got == tc.want`） | 🟢 |
| `TestPanicPathLastErrorTruncationBranch` | `ai_plan_async_test.go:819-903` | 后端集成 | 强（prefix + suffix + ≤ 514 + count）但断言 d 较弱（P2-V25-TC-8） | 🟡 |
| `TestMarshalFailureLastErrorTruncation` | `ai_plan_async_test.go:905-989` | 后端集成 | 中（status + prefix + NaN + ≤ 514）但截断未真实触发（P2-V25-TC-2） | 🟡 |
| `TestCleanupOldAIPlansMaxIterationsBoundary` | `ai_plan_cleanup_test.go:414-501` | 后端集成 | 强（deleted + remaining + log contains/not contains，3 个边界用例） | 🟢 |
| `TestShutdownCtxCheckAllFourPaths` | `ai_plan_shutdown_test.go:390-447` | 后端源码结构 | 中（count == 4 脆弱 P2-V25-TC-4，UpdateAIPlanResult >= 4 合理） | 🟡 |
| `TestSeedFailedAIPlansForTestBoundary`（扩展） | `ai_plan_cleanup_test.go:379-412` | 后端集成 | 强（COUNT(*) 全等，7 个边界含 999/10000 新增） | 🟢 |
| P2-TC-COV-13 flaky 风险测试 | `EditorPage.test.tsx:832-868` | 前端集成 | 强（realElapsed < 5000 + 超时文案出现） | 🟢 |

**数量统计**：
- 后端新增测试：5 个（`TestTruncateForLogHelper` + `TestPanicPathLastErrorTruncationBranch` + `TestMarshalFailureLastErrorTruncation` + `TestCleanupOldAIPlansMaxIterationsBoundary` + `TestShutdownCtxCheckAllFourPaths`）✅ ≥ 5
- 前端新增测试：1 个（P2-TC-COV-13）❌ < 2（P2-V25-TC-5）

**是否有测试只验证「无 panic」而无功能断言**：✅ 无。所有测试均有功能断言（status / prefix / length / count / log contains / realElapsed 等），无「无 panic」弱断言测试。

**断言强度分布**：
- 强断言：4/7（57%）
- 中断言：3/7（43%）
- 弱断言（仅「无 panic」）：0/7（0%）

---

### §4.10 跨切片累积系统性测试覆盖

**审核结论**：存在 P2-V25-TC-6 / P2-V25-TC-7（跨版本项遗漏 + 测试重叠加剧）

**逐项核查**：

1. **v5.20-v5.25 累积的测试覆盖是否有新缺口**：⚠️ 有。

   **P2-V25-TC-6：v5.24 P2-TC-COV-15（Windows 原生兼容性）静默丢弃**
   - v5.24 P2-TC-COV-15 登记「`verify_no_test_helpers_in_prod.sh` 用 `#!/usr/bin/env bash`，Windows 原生 cmd/PowerShell 无法运行」
   - v5.25 重新编号后，P2-TC-COV-15 变为「maxIterations=100 边界值测试」，原 Windows 兼容性项消失
   - v5.25 P2-SHELL-1（安全维度）修复了 shell 兼容性（`mktemp -d` + trap INT/TERM/HUP），但 **Windows 原生 cmd/PowerShell 兼容性未追踪**
   - 当前 `scripts/verify_no_test_helpers_selftest.sh` 同样用 `#!/usr/bin/env bash`，Windows 原生用户仍无法运行
   - 建议：AGENTS.md 加注「Windows 用户需在 Git Bash / WSL 中运行」或新增 PowerShell 版本

   **P2-V25-TC-7：v5.24 P2-TC-COV-18（测试重叠）在 v5.25 加剧**
   - v5.24 P2-TC-COV-18 登记「`TestMarshalFailureWritesFailedStatus` 与既有 `TestGenerateAIPlanMarshalFailure` 覆盖路径重叠」
   - v5.25 新增 `TestMarshalFailureLastErrorTruncation`，使 marshal 失败路径有 **3 个测试**覆盖：
     1. `TestGenerateAIPlanMarshalFailure`（v5.21 TC-9，`ai_plan_async_test.go:607-672`）：mock NaN，断言 status='failed' + 'marshal' 子串 + plan_json=''
     2. `TestMarshalFailureWritesFailedStatus`（v5.24 P2-CORR-2，`ai_plan_shutdown_test.go:308-388`）：mock NaN，断言 status='failed' + 'marshal plan output: ' 前缀 + 'NaN'
     3. `TestMarshalFailureLastErrorTruncation`（v5.25 P2-TC-COV-12，`ai_plan_async_test.go:919-989`）：mock NaN，断言 status='failed' + 'marshal plan output: ' 前缀 + 'NaN' + ≤ 514
   - 3 个测试 mock 构造完全相同（`math.NaN()`），覆盖代码路径完全相同（`api.go:6042-6058`），仅断言强度递增
   - 测试 3 是测试 2 的超集（断言更严格），测试 2 可合并到测试 3
   - 建议：合并 `TestMarshalFailureWritesFailedStatus` 到 `TestMarshalFailureLastErrorTruncation`，或区分场景（如测试 2 验证 shutdownCtx 未取消，测试 3 验证截断）

2. **本轮新增的源码读取测试（os.ReadFile）是否会因 api.go 重构而误报**：⚠️ 中等风险。
   - `TestShutdownCtxCheckAllFourPaths` 用 `os.ReadFile("api.go")` + `strings.Index` 定位函数体
   - 若 api.go 重命名 `runAIPlanGeneration` → `runAIPlanGen`，测试 `t.Fatal("runAIPlanGeneration function not found")` 失败——这是合理的回归提示
   - 若函数拆分为子函数，计数可能 < 4——这是合理回归提示
   - 若新增第 5 路径（含检查），计数 == 5 != 4，假阳性失败（P2-V25-TC-4）
   - 整体风险：中等，可通过 `>= 4` + 注释缓解

3. **测试套件整体运行时间是否在可接受范围**：✅ 可接受。
   - v5.24 报告：`go test -tags test ./... -short` 13 包 42.4s（api 包）；`vitest run` 781/781 108.11s（singleFork 串行）
   - v5.25 新增 5 个后端测试 + 1 个前端测试 + 扩展 2 个边界用例
   - 后端新增：`TestTruncateForLogHelper`（< 1ms）+ `TestPanicPathLastErrorTruncationBranch`（~5s 轮询）+ `TestMarshalFailureLastErrorTruncation`（~5s 轮询）+ `TestCleanupOldAIPlansMaxIterationsBoundary`（3 子用例 × ~200ms = 600ms）+ `TestShutdownCtxCheckAllFourPaths`（< 10ms os.ReadFile）
   - 后端总增量：约 10-12s（主要是 2 个 5s 轮询测试）
   - 前端新增：P2-TC-COV-13（< 1s，fake timers 瞬时）
   - 整体增量在可接受范围（< 15s）

---

## §5 与 v5.24 基线对比

| 维度 | v5.24 基线 | v5.25 实际 | 变化 |
|------|-----------|-----------|------|
| P0 | 0 | 0 | 持平 ✅ |
| P1 | 0 | 0 | 持平 ✅ |
| P2 | 8（defer v5.25+） | 8（其中 3 项快速修复 / 5 项 defer v5.26） | 持平 ⚠️ |
| 测试完整性 | P2-SEC-1 log 截断无覆盖 / P2-CORR-2 shutdownCtx 已取消无覆盖 / P2-TC-COV-1 闭环 | P2-SEC-1 log 截断仍无集成覆盖（P2-V25-TC-1）/ P2-CORR-2 源码结构验证补足 / P2-TC-COV-1 未闭环（P2-V25-TC-3） | 部分改善 |
| 边界覆盖 | P2-TC-COV-6 漏 999/10000 | 999/10000 已补全 ✅ | 改善 |
| 反向断言 | P2-TC-COV-7 已达标 | 持平 ✅ | 持平 |
| 错误路径覆盖 | 4 个错误路径 3 个无覆盖 | 2 个仍无集成覆盖（log 截断 / marshal 长截断）+ 1 个源码结构验证 | 部分改善 |
| 回归测试 | P2-SEC-1 无测试 | helper 单元测试 + DB 路径测试（log 路径仍无） | 改善 |
| 测试隔离 | 到位 | 持平 ✅ | 持平 |
| flaky 风险 | P2-TC-COV-13 有 delay=100ms 风险 | P2-TC-COV-13 前端 fake timers 验证补足；后端 delay=100ms 未改 | 部分改善 |
| 脚本兼容性 | P2-TC-COV-15 Windows + P2-TC-COV-16 独立测试缺失 | P2-TC-COV-18 自测试补足 ✅；Windows 原生兼容性静默丢弃（P2-V25-TC-6） | 部分改善 |
| 测试重叠 | P2-TC-COV-18 2 个测试重叠 | 3 个测试重叠（P2-V25-TC-7） | 恶化 |

### v5.24 P2 闭环情况

| v5.24 P2 编号 | v5.25 处理 | 状态 |
|---------------|-----------|------|
| P2-TC-COV-11（panic log 截断分支无测试） | v5.25 TestPanicPathLastErrorTruncationBranch 测试 DB 路径，**log 路径仍无集成测试** | ❌ 未闭环（P2-V25-TC-1） |
| P2-TC-COV-12（marshal + shutdownCtx 已取消） | v5.25 TestShutdownCtxCheckAllFourPaths 源码结构验证补足 | ✅ 闭环（TOCTOU 限制下合理妥协） |
| P2-TC-COV-13（flaky 风险） | v5.25 前端 P2-TC-COV-13 fake timers 验证；后端 delay=100ms 未改 | ⚠️ 部分闭环（前端改善，后端未改） |
| P2-TC-COV-14（P2-TC-COV-1 闭环） | v5.25 P2-TC-COV-14 重新定义为「跨版本闭环验证」但未实际执行 | ❌ 未闭环（P2-V25-TC-3） |
| P2-TC-COV-15（Windows 兼容性） | v5.25 重新编号为 maxIterations 边界，**Windows 原生兼容性静默丢弃** | ❌ 未闭环（P2-V25-TC-6） |
| P2-TC-COV-16（脚本独立测试缺失） | v5.25 P2-TC-COV-18 自测试脚本补足 | ✅ 闭环 |
| P2-TC-COV-17（999/10000 边界遗漏） | v5.25 TestSeedFailedAIPlansForTestBoundary 追加 999/10000 | ✅ 闭环 |
| P2-TC-COV-18（测试重叠） | v5.25 新增第 3 个 marshal 失败测试，重叠加剧 | ❌ 恶化（P2-V25-TC-7） |

**闭环率**：3/8 闭环（37.5%），2/8 部分闭环，3/8 未闭环或恶化。

---

## §6 结论

### 6.1 总体评价

v5.25 测试覆盖维度审核通过，**0 P0 + 0 P1 + 8 P2**，不阻塞 tag。

**亮点**：
- `TestTruncateForLogHelper` 单元测试覆盖 helper 边界完整（0/500/501/4000 + 空 + maxLen=0），全等断言强 ✅
- `TestCleanupOldAIPlansMaxIterationsBoundary` 表驱动 3 边界用例（99/100/101 批），断言强度高（deleted + remaining + log）✅
- `TestSeedFailedAIPlansForTestBoundary` 补全 999/10000 边界，与 maxIterations=100 × LIMIT 100 对齐 ✅
- `verify_no_test_helpers_selftest.sh` 自测试逻辑完整（备份/泄漏/恢复/验证），trap 覆盖 EXIT/INT/TERM/HUP ✅
- P2-TC-COV-13 前端 fake timers 验证设计合理，5s 阈值留足 5 倍容错 ✅
- `truncateForLog` helper 重构统一 4 处错误路径截断，消除重复 if-truncate 模式 ✅
- 新增测试均有功能断言，无「无 panic」弱断言 ✅

**主要缺口**：
- v5.24 P2-TC-COV-11（log 截断分支）实际未闭环——v5.25 测试 DB 路径而非 log 路径（P2-V25-TC-1）
- `TestMarshalFailureLastErrorTruncation` 未真实触发截断——NaN merr 太短（P2-V25-TC-2）
- P2-TC-COV-14 跨版本闭环验证未实际执行——structured-analysis 仅占位登记（P2-V25-TC-3）
- `TestShutdownCtxCheckAllFourPaths` 计数 == 4 脆弱——第 5 路径假阳性风险（P2-V25-TC-4）
- 前端新增测试数量 1 < 期望阈值 2（P2-V25-TC-5）
- v5.24 P2-TC-COV-15（Windows 原生兼容性）静默丢弃（P2-V25-TC-6）
- v5.24 P2-TC-COV-18（测试重叠）加剧为 3 个测试覆盖相同路径（P2-V25-TC-7）
- `TestPanicPathLastErrorTruncationBranch` 断言 d 较弱（P2-V25-TC-8）

### 6.2 改进建议优先级

| 优先级 | P2 编号 | 建议 | 工作量 |
|--------|---------|------|--------|
| 高 | P2-V25-TC-3 | v5.25 主报告追加「跨版本闭环验证」章节，列出 v5.20-v5.24 P0/P1 项 → 测试名对应表 | < 30 分钟 |
| 高 | P2-V25-TC-1 | 扩展 `TestPanicPathUpdateAIPlanResultErrorLogged`，panicMsg 改为 > 500 字符，追加 log 截断断言 | < 30 分钟 |
| 中 | P2-V25-TC-4 | `TestShutdownCtxCheckAllFourPaths` 计数 `== 4` 改为 `>= 4` + 注释 | < 5 行 |
| 中 | P2-V25-TC-8 | `TestPanicPathLastErrorTruncationBranch` 断言 d 改为 `> 484` 或 `== 484` | < 5 行 |
| 中 | P2-V25-TC-2 | 注入自定义 MarshalJSON 返回长 error，验证 marshal 截断真实触发 | < 30 分钟 |
| 中 | P2-V25-TC-7 | 合并 `TestMarshalFailureWritesFailedStatus` 到 `TestMarshalFailureLastErrorTruncation` | < 15 分钟 |
| 低 | P2-V25-TC-6 | AGENTS.md 加注「Windows 用户需 Git Bash / WSL 运行 verify 脚本」 | < 5 行文档 |
| 低 | P2-V25-TC-5 | v5.26 补充前端测试至 ≥ 2 个，或调整阈值说明 | v5.26 |

### 6.3 风险评估

- **发布风险**：低。所有 P2 均为「测试覆盖缺口」或「断言强度不足」或「文档遗漏」，不影响 v5.25 修复的正确性。
- **回归风险**：中。log 截断分支（P2-V25-TC-1）和 marshal 长截断（P2-V25-TC-2）无集成测试，未来误改不会触发测试失败；helper 单元测试提供间接保护。
- **flaky 风险**：低。前端 P2-TC-COV-13 已用 fake timers 消除真实时间依赖；后端 `TestPanicPathUpdateAIPlanResultErrorLogged` delay=100ms 风险延续 v5.24 评估（中风险，但本轮未恶化）。
- **维护风险**：中。测试重叠加剧（3 个 marshal 失败测试，P2-V25-TC-7）增加未来维护成本；源码结构验证脆弱性（P2-V25-TC-4）在未来重构时显现。

### 6.4 建议闭环计划

- **v5.25 tag 前**（建议就地修复 < 10 行）：
  - P2-V25-TC-4：`count != 4` → `count < 4`（< 5 行）
  - P2-V25-TC-8：`> 500` → `> 484`（< 5 行）
- **v5.25 主报告闭环**：
  - P2-V25-TC-3：追加「跨版本闭环验证」章节
- **v5.26**：
  - P2-V25-TC-1：log 截断集成测试
  - P2-V25-TC-2：marshal 长截断测试
  - P2-V25-TC-5：前端测试补充
  - P2-V25-TC-6：Windows 兼容性文档
  - P2-V25-TC-7：marshal 失败测试合并

---

**审核人**：codex-engineering-workflows code-review-bugfix
**审核时间**：2026-07-22
