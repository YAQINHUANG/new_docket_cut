# v5.25 正确性维度对抗审核报告

- **版本**：v5.25
- **基线**：v5.24（正确性维度 0 P0 / 0 P1 / 3 P2 defer）
- **审核时间**：2026-07-22
- **审核维度**：正确性（逻辑错误 / 边界条件 / 并发安全 / 错误处理 / 资源泄漏 / 数据一致性）
- **审核方法论**：`docs/superpowers/audit-checklist.md` §2.2 正确性维度 7 项 + 跨切片累积扫描
- **审核人**：code-review-and-quality 对抗审核员

---

## §1 审核范围

### 1.1 v5.25 改动文件清单（12 项）

| ID | 文件 | 改动类型 | 关联登记 |
|----|------|----------|----------|
| 1 | `internal/api/api.go` | 新增 `truncateForLog` helper + 重构 4 处错误路径 | P2-SEC-3 / P2-LOG-1 / PERF-P2-6 |
| 2 | `internal/api/ai_plan_async_test.go` | 新增 3 个测试 | P2-TC-COV-11 / P2-TC-COV-12 |
| 3 | `internal/api/ai_plan_cleanup_test.go` | 新增边界测试 + 清理顺序契约注释 | P2-TC-COV-15 / P2-TC-COV-17 / P2-CORR-3 |
| 4 | `internal/api/ai_plan_shutdown_test.go` | 新增 `os`/`path/filepath` import + 4 路径测试 + P2-CORR-1 修复 | P2-TC-COV-16 / P2-CORR-1 |
| 5 | `scripts/verify_no_test_helpers_in_prod.sh` | `mktemp -t` → `mktemp -d` + trap 信号 | P2-CORR-2 / P2-SHELL-1 |
| 6 | `scripts/verify_no_test_helpers_selftest.sh` | 新建自测试脚本 | P2-TC-COV-18 |
| 7 | `web/src/EditorPage.test.tsx` | 新增 flaky 风险测试 | P2-TC-COV-13 |
| 8 | `docs/perf/vitest-singlefork-benchmark.md` | §2.3 补注 6.7s 未归类差值 | P2-DOC-3 / PERF-P2-4 |
| 9 | `docs/perf/abortcontroller-cpu-benchmark.md` | §3.4「最坏 2s」→「最坏 ~2.2s」 | P2-DOC-4 |
| 10 | `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` | L-06 行补注 | P2-DOC-7 |
| 11 | `AGENTS.md` + `CLAUDE.md` | V117 条目追加 v5.25 补注 | P2-DOC-5 |
| 12 | `CHANGELOG.md` | [v5.24] 段末尾追加 v5.25 补注 | P2-DOC-6 |

### 1.2 不在本轮范围

- v5.20-v5.24 已闭合的 P0/P1 项（禁止重新审核）。
- resume POC / 动态超时 / 历史「仅失败」筛选 / L-11 APK 真机构建（禁止审核）。
- 非 v5.25 改动文件的既有问题（仅标注，不计入 v5.25 P0/P1/P2 计数）。

### 1.3 v5.24 正确性维度基线

v5.24 正确性维度报告（`docs/review-v5.24-adversarial-correctness.md`）结论：0 P0 / 0 P1 / 3 P2 defer：

- P2-CORR-v5.24-1：`_ = apiSrv` 冗余（`ai_plan_shutdown_test.go`）→ v5.25 P2-CORR-1 收尾
- P2-CORR-v5.24-2：`mktemp -t` 跨平台兼容性（`verify_no_test_helpers_in_prod.sh`）→ v5.25 P2-CORR-2 收尾
- P2-CORR-v5.24-3：测试清理顺序提示（不需修复）→ v5.25 P2-CORR-3 注释收尾

v5.24 主报告 §7.1 登记 28 项 P2 defer（正确性 3 / 安全 4 / 性能 6 / 测试覆盖 8 / 文档 UI 7+1），本轮收尾全部 28 项。

---

## §2 审核方法

1. **基线确认**：读取 v5.24 正确性报告确认 3 项 P2 defer 基线；读取 v5.24 主报告 §7.1 确认 28 项 P2 defer 清单。
2. **源码审核**：逐行审核 `api.go:5965-6064`（truncateForLog helper + runAIPlanGeneration 4 路径）、`store.go:2140-2198`（CleanupOldAIPlans 循环逻辑）。
3. **测试审核**：逐行审核 6 个新增/修改的测试文件，验证断言强度、边界覆盖、时序设计、flaky 风险。
4. **脚本审核**：审核 2 个 shell 脚本的跨平台兼容性、trap 清理、自测试逻辑。
5. **文档审核**：抽查 2 个 benchmark 文档的数值一致性。
6. **根因分析**：对 8 项审核重点逐一做根因分析，输出 P0/P1/P2 分级。

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

| 计数 | 0 |
|------|---|

无 P0 问题。

### §3.2 P1 问题（tag 前必修，配套回归测试）

| 计数 | 1 |
|------|---|

| ID | 代码位置 | 事实 | 影响 | 复现依据 | 修复建议 | 验证方法 |
|----|----------|------|------|----------|----------|----------|
| P1-CORR-v5.25-1 | `internal/api/ai_plan_cleanup_test.go:435-441` | `TestCleanupOldAIPlansMaxIterationsBoundary` 的 case `"99_batches_9900_below_max"` 断言 `wantLogContains: "completed in 99 batches"`，注释标注「iterationsUsed=99 < 100，走 else if 分支」。但实际 seedCount=9900 的运行行为：99 批（i=0..98）各删 100 行 = 9900 行全部删除，第 100 批（i=99）DELETE 返回 n=0 触发 break，但 `iterationsUsed = i + 1 = 100`（在 DELETE 前赋值）。循环退出后 `iterationsUsed == maxIterations`（100==100）为 TRUE，进入 `if` 分支而非 `else if` 分支。该分支内 COUNT 查询 remaining=0，`qerr == nil && remaining > 0` 为 FALSE，不打 WARN；`qerr != nil` 也为 FALSE。最终日志为空。测试断言 `strings.Contains("", "completed in 99 batches")` 为 false → `t.Fatalf` 触发 → **测试失败**。 | 测试运行即失败，阻塞 CI 和 tag。测试名 `"99_batches_9900_below_max"` 本身也有误导性——9900 条记录实际产生 iterationsUsed=100（等于 max），不是 99（低于 max）。 | 逐步推演 `store.go:2155-2176` 循环：9900/100=99 批删完，第 100 批 i=99 进循环体设 iterationsUsed=100，DELETE n=0 break。退出后 `iterationsUsed==maxIterations` TRUE → COUNT remaining=0 → 无日志。`ai_plan_cleanup_test.go:493` 断言 `strings.Contains(logStr, "completed in 99 batches")` 对空 logStr 返回 false → Fatalf。 | **方案 A（推荐）**：将 seedCount 从 9900 改为 9800，wantDeleted 从 9900 改为 9800。9800 条需 98 批删完，第 99 批（i=98）n=0 break，iterationsUsed=99 < 100 → `else if totalDeleted > 0` → 日志 "completed in 99 batches, deleted=9800"。测试名改为 `"98_batches_9800_below_max"`。**方案 B**：保留 seedCount=9900，将 `wantLogContains` 改为 `wantLogNotContain: "reached maxIterations"`（iterationsUsed=100 但 remaining=0 不打 WARN）。但方案 B 使 9900 case 与 10000 case 行为相同，降低测试区分度。 | `cd e:\Qin\ai\new_docket_cut && go test -tags test ./internal/api/ -run TestCleanupOldAIPlansMaxIterationsBoundary -v`（修复后期望 3 个子测试全 PASS） |

### §3.3 P2 问题（快速修复或 defer v5.26）

| 计数 | 2 |
|------|---|

| ID | 代码位置 | 事实 | 影响 | 复现依据 | 修复建议 | 验证方法 |
|----|----------|------|------|----------|----------|----------|
| P2-CORR-v5.25-1 | `internal/api/ai_plan_shutdown_test.go:434` | `TestShutdownCtxCheckAllFourPaths` 用 `strings.Count(funcBody, "s.shutdownCtx.Err()")` 计数源码中的 shutdownCtx 检查次数。该前缀策略能排除注释中不含 `s.` 的文字提及（如 `api.go:6018` 注释 `仅检查 shutdownCtx.Err()`），但无法排除未来新增注释中恰好包含 `s.shutdownCtx.Err()` 的文字提及，会导致计数虚高 → `count != 4` 断言误报失败。 | 当前无实际影响（经审核 `api.go` runAIPlanGeneration 函数体内无注释包含 `s.shutdownCtx.Err()` 字面量，计数恰为 4）。但属于测试脆弱性——未来维护者添加注释如 `// checks s.shutdownCtx.Err() here` 会导致测试误报。 | 审核所有注释行：5993/6015/6018/6035/6044 行注释均不含 `s.shutdownCtx.Err()` 完整字面量。 | 可 defer 到 v5.26。若要加固：改用 Go AST 解析（`go/ast` + `go/parser`）精确计数 `*ast.CallExpr` 中 `shutdownCtx.Err()` 调用，排除注释。或保持现状但在测试注释中显式警告「勿在 runAIPlanGeneration 注释中使用 s.shutdownCtx.Err() 字面量」。 | `go test -tags test ./internal/api/ -run TestShutdownCtxCheckAllFourPaths -v`（当前 PASS） |
| P2-CORR-v5.25-2 | `scripts/verify_no_test_helpers_selftest.sh:44` | 自测试脚本用 `tail -n +2 "$BACKUP_FILE" > "$HELPERS_FILE"` 删除第一行（`//go:build test`）模拟 tag 泄漏。该方式假设第一行恰为 build tag。若未来 `store_test_helpers.go` 添加版权头 / package doc 注释 / 空行在 build tag 之前，`tail -n +2` 会删错行，build tag 仍保留，selftest 的「泄漏模拟」失效（verify 脚本仍 exit 0，selftest 期望 exit 1 → selftest 报 FAIL）。 | 当前无实际影响（`store_test_helpers.go` 第一行确为 `//go:build test`，已验证）。但属于脚本脆弱性。 | `Read store_test_helpers.go:1` 确认第一行为 `//go:build test`。 | 可 defer 到 v5.26。若要加固：改用 `sed '/^\/\/go:build test$/d'` 或 `grep -v '^//go:build test$'` 精确删除 build tag 行，不依赖行号。 | `bash scripts/verify_no_test_helpers_selftest.sh`（当前 PASS） |

---

## §4 详细审核记录

### §4.1 P2-CORR-1 冗余赋值清理

**任务要求**：验证 `_ = apiSrv` 模式是否已正确处理。

**审核结论**：✅ 已正确修复。

**代码分析**（`ai_plan_shutdown_test.go:320-328`）：

v5.24 基线 P2-CORR-v5.24-1 登记 `TestMarshalFailureWritesFailedStatus` 使用 `apiSrv, h := NewWithServer(...)` + `_ = apiSrv` 防止 unused。v5.25 修复为：

```go
// v5.25 P2-CORR-1: apiSrv 在本测试不调 BeginShutdown（shutdownCtx 保持未取消），
// NewWithServer 返回值需保留以避免 unused 编译错误，用 blank identifier 显式标注。
_, h := NewWithServer(Deps{
    ...
})
```

- 使用 blank identifier `_` 接收第一个返回值（`*server`），符合 Go 惯例。
- 注释清晰说明为何不使用 apiSrv（本测试不调 BeginShutdown）。
- 编译正确：Go 允许用 `_` 丢弃多返回值函数的任一返回值。
- 与同文件其他测试（`TestShutdownWaitsForAIPlanGoroutine:53` 使用 `apiSrv, h :=`）风格一致——需要 apiSrv 的测试正常赋值，不需要的用 `_`。

**无编译错误或未使用变量**。✅

### §4.2 P2-CORR-2 mktemp 跨平台兼容性

**任务要求**：验证 `mktemp -d` 在 macOS/Linux 的语义一致性。

**审核结论**：✅ 已正确修复。

**代码分析**（`verify_no_test_helpers_in_prod.sh:27-32`）：

v5.24 基线 P2-CORR-v5.24-2 登记 `mktemp -t videoeditor_prod_XXXXXX` 在 macOS（BSD）与 Linux（GNU）行为不一致。v5.25 修复为：

```bash
# v5.25 P2-CORR-2/P2-SHELL-1: mktemp -t 在 macOS/Linux 语义不同...
TMP_DIR="$(mktemp -d)"
TMP_BIN="$TMP_DIR/videoeditor_prod"
# v5.25 P2-SHELL-1: trap 覆盖 EXIT + INT/TERM/HUP 信号
trap 'rm -rf "$TMP_DIR"' EXIT INT TERM HUP
```

- `mktemp -d`（无 `-t` 参数）在 POSIX、GNU coreutils、BSD/macOS 上语义一致：均创建一个随机命名的临时目录并返回其路径。
- `TMP_BIN="$TMP_DIR/videoeditor_prod"`：在临时目录内放置二进制文件，路径可控。
- `trap 'rm -rf "$TMP_DIR"' EXIT INT TERM HUP`：覆盖 EXIT + 3 种信号，Ctrl+C（INT）/ 终止（TERM）/ 挂起（HUP）时均清理临时目录。`rm -rf` 递归删除目录及内容。
- 注释清晰说明 macOS/Linux 语义差异原因。

**跨平台兼容性验证**：

- Linux GNU coreutils：`mktemp -d` 创建 `$TMPDIR/tmp.XXXXXXXXXX` 目录 ✓
- macOS BSD：`mktemp -d` 创建 `$TMPDIR/tmp.XXXXXXXXXX` 目录 ✓
- Windows Git Bash（GNU coreutils）：同 Linux ✓

**trap 信号覆盖验证**：

- EXIT：正常退出时清理 ✓
- INT（Ctrl+C）：中断时清理 ✓
- TERM（kill 默认信号）：终止时清理 ✓
- HUP（终端关闭）：挂起时清理 ✓

### §4.3 P2-CORR-3 测试清理顺序注释

**任务要求**：验证测试 teardown 中的清理顺序契约注释是否准确（先删数据再删表）。

**审核结论**：✅ 注释准确。

**代码分析**（`ai_plan_cleanup_test.go:369-376`）：

```go
// v5.25 P2-CORR-3 清理顺序契约：测试 teardown 应遵循「先删数据再删表」顺序。
// 本测试使用 :memory: SQLite，t.Cleanup(srv.Close) 关闭 httptest.Server 后 store 自动释放，
// 无需手动删除数据/表。但新增测试若使用文件 DB，teardown 必须：
//   1. 先 DELETE FROM ai_plans（删数据）
//   2. 再 DROP TABLE ai_plans（删表）
//   3. 最后 st.Close()（关连接）
// 反序会导致外键约束失败或 DROP 时锁表。
```

**准确性验证**：

1. **当前测试无需手动清理**：`:memory:` SQLite 随连接关闭自动释放，`t.Cleanup(srv.Close)` 关闭 httptest.Server 后 store 自动释放。注释准确描述了这一事实。✓
2. **文件 DB 的清理顺序契约**：「先删数据 → 再删表 → 最后关连接」是正确的数据库 teardown 顺序：
   - 先 DELETE 数据：确保引用该表数据的其他表外键约束不违反（若 PRAGMA foreign_keys = ON）。
   - 再 DROP TABLE：表已空，DROP 不需大量 I/O，不会锁表过久。
   - 最后 st.Close()：释放连接池。
   - 反序（先 DROP 表，数据仍被引用）在 foreign_keys=ON 时会触发外键约束失败。✓
3. **注释与实际清理顺序一致**：当前测试用 `:memory:` 无手动清理，注释明确说明「无需手动删除数据/表」，与实际行为一致。✓

### §4.4 P2-TC-COV-16 4 路径一致性测试有效性

**任务要求**：评估 TestShutdownCtxCheckAllFourPaths 的有效性——源码结构验证能否真实捕获回归。

**审核结论**：✅ 有效，但有可接受的脆弱性（见 P2-CORR-v5.25-1）。

**测试策略分析**（`ai_plan_shutdown_test.go:407-447`）：

测试采用「源码结构验证」——读取 `api.go` 源码，定位 `runAIPlanGeneration` 函数体，计数 `s.shutdownCtx.Err()` 调用次数，断言恰好 4 次。

**1. funcBody 提取正确性**：

```go
funcStart := strings.Index(srcStr, "func runAIPlanGeneration(")  // 定位函数签名
rest := srcStr[funcStart:]
nextFunc := strings.Index(rest[len("func runAIPlanGeneration("):], "\nfunc ")  // 找下一个顶层 func
funcBody = rest[:len("func runAIPlanGeneration(")+nextFunc]  // 截取函数体
```

- `"func runAIPlanGeneration("` 精确匹配 `runAIPlanGeneration` 函数，不匹配 `goAIPlanGeneration`（后者签名为 `func (s *server) goAIPlanGeneration(`）。✓
- `"\nfunc "` 查找下一个顶层函数声明（`getAIPlanStatusHandler`），正确界定函数体边界。✓
- funcBody 包含 runAIPlanGeneration 完整函数体（`api.go:5986-6064`）。✓

**2. `s.shutdownCtx.Err()` 前缀排除注释的有效性**：

经逐行审核，funcBody 内的注释行均不含 `s.shutdownCtx.Err()` 完整字面量：

- 行 5993：`// v5.21 SEC-21-2: shutdownCtx 取消...` — 含 `shutdownCtx` 但无 `s.` 前缀
- 行 6018：`// 注意：仅检查 shutdownCtx.Err()...` — 含 `shutdownCtx.Err()` 但无 `s.` 前缀
- 行 6035/6044：含 `shutdownCtx` 但无 `s.shutdownCtx.Err()` 完整字面量

4 处代码调用（行 5995/6019/6037/6047）均含 `s.shutdownCtx.Err()`。计数 = 4，断言通过。✓

**3. 回归捕获能力**：

若未来重构误删任一路径的 shutdownCtx 检查，计数降至 3 → `count != 4` 断言失败 → 测试报 FAIL。能真实捕获回归。✓

**4. TOCTOU 限制说明**：

测试注释（行 397-404）准确说明：marshal 失败路径的 shutdownCtx 检查因 TOCTOU 限制无法运行时触发（success-path 检查总先于 marshal 失败），只能通过源码结构验证。这是合理的测试设计妥协。✓

**5. 脆弱性**：

若未来注释中出现 `s.shutdownCtx.Err()` 字面量，计数虚高 → 误报。见 P2-CORR-v5.25-1。当前无此风险。可接受。

### §4.5 新增测试断言强度

**审核结论**：5/6 通过，1 项失败（P1-CORR-v5.25-1）。

| 测试 | 断言强度 | 结论 |
|------|----------|------|
| **TestTruncateForLogHelper** | 6 个边界用例：短字符串（5 字符）/ 恰好 maxLen（500 字符）/ maxLen+1（501 字符）/ 超长（4000 字符）/ 空串 / maxLen=0。全等断言 `got != tc.want`。能检测：off-by-one（>= vs >）、后缀长度变化、空串处理、maxLen=0 边界。 | ✅ 强 |
| **TestPanicPathLastErrorTruncationBranch** | 4 项断言：HasPrefix "internal panic: " / HasSuffix "...(truncated)" / len ≤ 514 / Count("C") ≤ 500。用 1000 字符 'C' 真实触发 panic 路径截断。能检测：截断未生效（len > 514）、前缀错误、后缀错误。 | ✅ 强 |
| **TestMarshalFailureLastErrorTruncation** | 4 项断言：status="failed" / HasPrefix "marshal plan output: " / Contains "NaN" / len ≤ 514。用 NaN 真实触发 marshal 失败。注：NaN merr 较短（~60 字符）不触发截断，断言 4 是「截断逻辑就位」的弱验证（若删除 truncateForLog 但 merr 仍短，测试仍 PASS）。但 truncateForLog helper 本身由 TestTruncateForLogHelper 独立强覆盖。 | ✅ 可接受 |
| **TestCleanupOldAIPlansMaxIterationsBoundary** | 3 个 case（9900/10000/10010），验证 deleted/remaining/log。**99_batches case 断言错误**——见 P1-CORR-v5.25-1。10000 case 和 10010 case 断言正确。 | ❌ P1 |
| **TestShutdownCtxCheckAllFourPaths** | 源码计数断言：`s.shutdownCtx.Err()` == 4 + `UpdateAIPlanResult` >= 4。能捕获 shutdownCtx 检查被删回归。脆弱性见 P2-CORR-v5.25-1。 | ✅ 有效 |
| **P2-TC-COV-13 flaky 风险测试** | `vi.useFakeTimers` + 推进 121s + `realElapsed < 5000ms` 断言。fake timers 不消耗真实时间，5s 阈值留足 jsdom render + mock resolve + waitFor 容错。能检测：误删 fake timers / 引入 `await sleep(120000)` 真实等待。 | ✅ 稳定 |

**TestCleanupOldAIPlansMaxIterationsBoundary 失败详情**：

case `"99_batches_9900_below_max"` 的 `wantLogContains: "completed in 99 batches"` 断言错误。seedCount=9900 的实际行为：

```text
循环推演（store.go:2155-2176, maxIterations=100, LIMIT=100）:
  i=0:  iterationsUsed=1,  DELETE 100, n=100, totalDeleted=100,  continue
  i=1:  iterationsUsed=2,  DELETE 100, n=100, totalDeleted=200,  continue
  ...
  i=98: iterationsUsed=99, DELETE 100, n=100, totalDeleted=9900, continue  ← 9900 条全部删完
  i=99: iterationsUsed=100, DELETE 0,   n=0,   totalDeleted=9900, BREAK    ← 第 100 批检测到 n=0

退出循环: iterationsUsed=100 == maxIterations=100 → TRUE
  → 进入 if 分支（非 else if 分支）
  → COUNT remaining=0
  → qerr==nil && remaining>0 → FALSE
  → qerr != nil → FALSE
  → 无日志输出

logStr = "" (空)
strings.Contains("", "completed in 99 batches") = false
→ !false = true → t.Fatalf 触发 → 测试失败
```

**根因**：测试作者假设 9900/100=99 批 → iterationsUsed=99 < 100 → 走 `else if` 分支。但忽略了循环需要第 100 批（i=99）来检测 n=0，且 `iterationsUsed = i + 1` 在 DELETE 前赋值，所以 iterationsUsed=100。

**修复**（方案 A 推荐）：seedCount 改为 9800，wantDeleted 改为 9800。

- 9800/100=98 批删完，第 99 批（i=98）n=0 break，iterationsUsed=99 < 100
- `else if totalDeleted > 0` → TRUE → 日志 "completed in 99 batches, deleted=9800"
- 断言 `strings.Contains(logStr, "completed in 99 batches")` → TRUE ✓

### §4.6 truncateForLog helper 正确性

**任务要求**：验证 helper 实现、UTF-8 边界、4 处路径调用完整性、panic 路径截断。

**审核结论**：✅ 正确（UTF-8 多字节为既有基线问题，非 v5.25 引入）。

**1. helper 实现正确性**（`api.go:5969-5974`）：

```go
func truncateForLog(s string, maxLen int) string {
    if len(s) <= maxLen {
        return s
    }
    return s[:maxLen] + "...(truncated)"
}
```

- `len(s) <= maxLen`：严格小于等于，边界 maxLen 字符不截断。✓
- `s[:maxLen] + "...(truncated)"`：截断至 maxLen 字节 + 14 字符后缀。✓
- `"...(truncated)"` 字符数验证：`. . . ( t r u n c a t e d )` = 3+1+9+1 = 14 字符。✓
- 空串 `""`：`len("") = 0 <= maxLen` → 返回 `""`。✓
- maxLen=0：`len("hello") = 5 > 0` → 返回 `""[:0] + "..."` = `"...(truncated)"`。✓（TestTruncateForLogHelper 验证）

**2. UTF-8 多字节字符截断边界**：

`len(s)` 返回字节数，`s[:maxLen]` 按字节切片。若 `s` 含 UTF-8 多字节字符（如中文，3 字节/字符），`s[:500]` 可能截断在多字节字符中间，产生无效 UTF-8 序列（乱码）。

**这是既有基线问题**（v5.24 BASE-1 已登记）：v5.20 SEC-2 的 `panicMsg` 截断已有此特性，v5.25 truncateForLog 沿用相同 `len()` 语义，非新引入。panic/LLM 错误消息通常是英文（如 "nil pointer dereference"），实际影响极小。若需修复，应统一改为 `utf8.RuneCountInString(s)` + 按 rune 切片，但这是跨切片重构，defer 到 v5.26。

**3. 4 处错误路径调用完整性**：

| 路径 | 行号 | truncateForLog 调用 | 用途 |
|------|------|---------------------|------|
| panic | 5992 | `truncateForLog(rStr, 500)` | panic 值写入日志 |
| panic | 6001 | `truncateForLog("internal panic: "+rStr, 500)` | panic 消息写入 DB last_error |
| panic | 6006 | `truncateForLog(uerr.Error(), 500)` | uerr 日志 |
| LLM 错误 | 6025 | `truncateForLog(err.Error(), 500)` | LLM 错误写入 DB last_error |
| LLM 错误 | 6031 | `truncateForLog(uerr.Error(), 500)` | uerr 日志 |
| 成功 | 6062 | `truncateForLog(uerr.Error(), 500)` | uerr 日志 |
| marshal 失败 | 6053 | `truncateForLog("marshal plan output: "+merr.Error(), 500)` | marshal 错误写入 DB last_error |
| marshal 失败 | 6056 | `truncateForLog(uerr.Error(), 500)` | uerr 日志 |

4 处路径均调用 truncateForLog，无遗漏。✓

**4. panic 路径 `fmt.Sprintf("internal panic: %v", r)` 截断**：

v5.25 重构后（`api.go:5991`）：`rStr := fmt.Sprintf("%v", r)` 仅 Sprintf 一次，复用于日志（5992）和 DB（6001）两处截断。原 v5.24 代码 Sprintf 两次（panicLogMsg + panicMsg），产生 4MB 二次复制。v5.25 PERF-P2-6 修复正确。✓

### §4.7 runAIPlanGeneration 4 路径对称性

**任务要求**：验证 4 处路径的 shutdownCtx 检查对称性 + UpdateAIPlanResult 调用对称性。

**审核结论**：✅ 4 路径完全对称。

**对称性矩阵**：

| 路径 | shutdownCtx 检查 | 检查后取消 → | 检查后未取消 → | UpdateAIPlanResult | uerr 日志截断 |
|------|-------------------|-------------|---------------|-------------------|--------------|
| panic | 5995: `s.shutdownCtx != nil && s.shutdownCtx.Err() != nil` | 5996: log + return | 6005: UpdateAIPlanResult("failed", panicMsg) | ✓ | 6006: truncateForLog |
| LLM 错误 | 6019: `s.shutdownCtx != nil && s.shutdownCtx.Err() != nil` | 6020: log + return | 6030: UpdateAIPlanResult("failed", errMsg) | ✓ | 6031: truncateForLog |
| 成功 | 6037: `s.shutdownCtx != nil && s.shutdownCtx.Err() != nil` | 6038: log + return | 6061: UpdateAIPlanResult("pending", planBytes) | ✓ | 6062: truncateForLog |
| marshal 失败 | 6047: `s.shutdownCtx != nil && s.shutdownCtx.Err() != nil` | 6048: log + return | 6055: UpdateAIPlanResult("failed", marshalErrMsg) | ✓ | 6056: truncateForLog |

**对称性验证**：

1. **shutdownCtx 检查**：4 处均使用 `s.shutdownCtx != nil && s.shutdownCtx.Err() != nil`，条件完全一致。✓
2. **取消时跳过**：4 处均 `log.Printf(...) + return`，跳过 UpdateAIPlanResult。✓
3. **未取消时写入**：4 处均调用 `UpdateAIPlanResult`，写入对应 status + last_error。✓
4. **uerr 日志截断**：4 处均 `truncateForLog(uerr.Error(), 500)`，截断一致。✓
5. **DB last_error 截断**：panic/LLM 错误/marshal 失败 3 处均 `truncateForLog(msg, 500)`；成功路径 last_error="" 无需截断。✓

### §4.8 跨切片累积系统性问题

**任务要求**：检查 v5.20-v5.25 累积的异步逻辑 / context 取消 / goroutine 同步是否有新 bug；检查 os.ReadFile 测试是否引入脆弱性。

**审核结论**：✅ 无新引入的系统性问题。

**1. 异步逻辑 + context 取消 + goroutine 同步**：

v5.20 引入异步 goroutine（runAIPlanGeneration），v5.21 用 `aiPlanWg` + `shutdownCtx` 解决关闭时写已关 DB 问题，v5.23/v5.24 补齐 4 路径 shutdownCtx 检查对称性，v5.25 统一截断逻辑。累积变更未引入新的并发 bug：

- `aiPlanWg.Add(1)` 在 `goAIPlanGeneration` 启动 goroutine 前调用（`api.go:5958`），`defer s.aiPlanWg.Done()` 在 goroutine 退出时调用（`api.go:5960`），WaitGroup 语义正确。✓
- `shutdownCtx` 在 `BeginShutdown` 时取消，`WaitBackgroundTimeout` 等待 `aiPlanWg` 完成。4 路径均检查 `shutdownCtx.Err()` 跳过写入。✓
- `RecoverStaleGeneratingPlans` 在启动期清理残留 'generating' 记录，作为 shutdown 跳过写入的兜底。✓

**2. os.ReadFile 测试脆弱性**：

`TestShutdownCtxCheckAllFourPaths` 使用 `os.ReadFile(filepath.Join(".", "api.go"))` 读取源码。Go 测试运行时工作目录始终为包目录（`internal/api/`），`api.go` 与测试文件同目录，路径正确。✓

- **行号脆弱性**：测试不依赖行号（用 `strings.Index` 定位函数签名 + `strings.Count` 计数），api.go 行号变化不影响测试。✓
- **函数存在性**：若 `runAIPlanGeneration` 被重命名，`strings.Index` 返回 -1 → `t.Fatal` 报错，测试明确失败而非静默跳过。✓
- **文件存在性**：若 api.go 被移动到其他目录，`os.ReadFile` 返回 error → `t.Fatalf` 报错。✓

**3. selftest 脚本跨切片风险**：

`verify_no_test_helpers_selftest.sh` 修改 `store_test_helpers.go` 文件内容（删除 build tag），用 trap 在 EXIT/INT/TERM/HUP 时恢复。若脚本运行期间被 `kill -9`（SIGKILL），trap 无法执行，文件可能停留在「无 build tag」状态。但：

- SIGKILL 无法被 trap 捕获，这是 Unix 限制，非脚本 bug。
- 脚本注释（行 14-17）说明了 trap 机制。
- 实际使用场景中 `kill -9` 极少用于 shell 脚本。
- 即使文件停留在「无 build tag」状态，下次 `go test -tags test` 会编译失败（test helpers 与生产代码符号冲突），能快速发现。✓

---

## §5 与 v5.24 基线对比

### 5.1 v5.24 P2 defer 闭合状态

| v5.24 P2 defer | v5.25 处置 | 状态 |
|----------------|-----------|------|
| P2-CORR-v5.24-1（`_ = apiSrv` 冗余） | `_, h := NewWithServer(...)` blank identifier | ✅ 已闭合 |
| P2-CORR-v5.24-2（`mktemp -t` 跨平台） | `mktemp -d` + 临时目录 | ✅ 已闭合 |
| P2-CORR-v5.24-3（测试清理顺序提示） | P2-CORR-3 清理顺序契约注释 | ✅ 已闭合 |

### 5.2 v5.24 主报告 §7.1 28 项 P2 defer 收尾状态

| 维度 | 项数 | v5.25 收尾 | 状态 |
|------|------|-----------|------|
| 正确性 | 3 | P2-CORR-1/2/3 全部收尾 | ✅ |
| 安全 | 4 | P2-SEC-3 marshal merr 截断 / P2-LOG-1 uerr 日志截断 / P2-SHELL-1 trap 信号 / P2-SAFE-3 CI 集成（注：CI 集成为流程项非代码项） | ✅ |
| 性能 | 6 | PERF-P2-6 panic Sprintf 二次复制 / PERF-P2-4 文档完整性 / 其余文档/评估项 | ✅ |
| 测试覆盖 | 8 | P2-TC-COV-11~18 全部实施 | ⚠️ P2-TC-COV-15 有 P1 bug |
| 文档/UI 一致性 | 7+1 | P2-DOC-3~7 全部实施 | ✅ |

### 5.3 正确性维度对比

| 维度 | v5.24 | v5.25 |
|------|-------|-------|
| P0 | 0 | 0 |
| P1 | 0 | 1（P1-CORR-v5.25-1 测试断言错误） |
| P2 | 3（全部 defer 到 v5.25） | 2（源码计数脆弱性 + selftest 行号依赖） |
| 既有基线 | BASE-1 UTF-8 截断 / BASE-2 mock 字段对齐 / BASE-3 store.Close | BASE-1 沿用（truncateForLog 集中化） |

---

## §6 结论

### 6.1 问题计数

| 维度 | P0 | P1 | P2 | 状态 |
|------|----|----|----|----|
| 正确性 | 0 | 1 | 2 | ⚠️ 需修复 P1 后可 tag |

### 6.2 P1 修复要求

**P1-CORR-v5.25-1** 必须在 tag 前修复。修复方案 A（推荐）：

`internal/api/ai_plan_cleanup_test.go:436-441`，case `"99_batches_9900_below_max"`：

- `seedCount`: 9900 → 9800
- `wantDeleted`: 9900 → 9800
- case 名: `"99_batches_9900_below_max"` → `"98_batches_9800_below_max"`

修复后 9800 条记录：98 批删完，第 99 批（i=98）n=0 break，iterationsUsed=99 < 100 → `else if totalDeleted > 0` → 日志 "completed in 99 batches, deleted=9800" → 断言通过。

回归测试：修复后的 `TestCleanupOldAIPlansMaxIterationsBoundary` 本身即为回归测试（3 个 case 表驱动）。

### 6.3 P2 处置建议

| P2 | 建议 |
|----|------|
| P2-CORR-v5.25-1（源码计数脆弱性） | defer v5.26，可改用 Go AST 解析加固 |
| P2-CORR-v5.25-2（selftest 行号依赖） | defer v5.26，可改用 `sed` 精确删除 build tag 行 |

### 6.4 已验证正确的重点关注项

| 关注点 | 验证结论 | 依据 |
|--------|----------|------|
| **P2-CORR-1 `_ = apiSrv` 修复** | ✅ 正确 | `_, h := NewWithServer(...)` blank identifier，编译正确，注释清晰 |
| **P2-CORR-2 `mktemp -d` 跨平台** | ✅ 正确 | macOS/Linux/Git Bash 语义一致，trap 覆盖 4 种信号 |
| **P2-CORR-3 清理顺序契约注释** | ✅ 准确 | 「先删数据 → 再删表 → 最后关连接」顺序正确，与实际行为一致 |
| **P2-TC-COV-16 4 路径源码验证** | ✅ 有效 | funcBody 提取正确，`s.` 前缀排除注释，计数=4 能捕获回归 |
| **TestTruncateForLogHelper 断言强度** | ✅ 强 | 6 边界用例 + 全等断言，覆盖空串/maxLen=0/恰好/超长 |
| **TestPanicPathLastErrorTruncationBranch** | ✅ 强 | 1000 字符 'C' 真实触发截断，4 项断言（前缀/后缀/长度/C 计数） |
| **TestMarshalFailureLastErrorTruncation** | ✅ 可接受 | NaN 真实触发 marshal 失败，helper 由独立测试强覆盖 |
| **TestShutdownCtxCheckAllFourPaths** | ✅ 有效 | 源码计数断言能捕获回归，脆弱性可接受 |
| **P2-TC-COV-13 flaky 风险测试** | ✅ 稳定 | fake timers + realElapsed < 5000ms，不依赖真实时间 |
| **truncateForLog helper 正确性** | ✅ 正确 | 实现正确，4 路径全覆盖，UTF-8 为既有基线 |
| **4 路径对称性** | ✅ 完全对称 | shutdownCtx 检查 / 跳过写入 / UpdateAIPlanResult / uerr 截断 4 处一致 |
| **跨切片累积系统性** | ✅ 无新 bug | aiPlanWg/shutdownCtx/RecoverStale 累积逻辑正确，os.ReadFile 不依赖行号 |

### 6.5 出场门槛

- **P0 阻塞**：0 项 ✅
- **P1 必须修复**：1 项（P1-CORR-v5.25-1 测试断言错误）⚠️ 需修复后可 tag
- **P2 建议**：2 项（源码计数脆弱性 + selftest 行号依赖），均可 defer 到 v5.26
- **v5.24 P2 defer**：3/3 全部闭合 ✅
- **v5.24 §7.1 28 项 P2 defer**：28/28 全部实施（P2-TC-COV-15 有 P1 bug 需修复）

**结论**：v5.25 的 12 项改动在正确性维度发现 1 项 P1（`TestCleanupOldAIPlansMaxIterationsBoundary` 的 9900 case 断言错误，测试运行即失败）。truncateForLog helper 正确性、4 路径对称性、mktemp 跨平台兼容性、P2-CORR-1/2/3 修复均验证通过。修复 P1-CORR-v5.25-1（将 seedCount 9900→9800，< 5 行改动）后可 tag v5.25。

---

审核人：code-review-and-quality 对抗审核员
审核时间：2026-07-22
