# v5.24 正确性维度对抗审核报告

- **版本**：v5.24（阶段 1-2）
- **基线**：v5.23
- **审核时间**：2026-07-21
- **审核维度**：正确性（逻辑错误 / 边界条件 / 并发安全 / 错误处理 / 资源泄漏 / 数据一致性）
- **审核方法论**：`docs/superpowers/audit-checklist.md` §2.2 正确性维度 7 项 + 跨切片累积扫描
- **工作流**：`codex-engineering-workflows` → code-review-bugfix
- **审核人**：codex-engineering-workflows code-review-bugfix 对抗审核员

---

## §1 工作流理由

v5.24 阶段 1-2 收尾 v5.23 5 维度审核登记的 ~18 项 P2 defer（重点是 P2-CORR-1 注释一致性、P2-CORR-2 marshal 路径 shutdownCtx 检查、P2-SEC-1 panic 日志截断、P2-TC-COV-2/5/6/7/9/10 测试覆盖加固、PERF-P2-4 vitest 基准数据、SEC-22-1 验证脚本），属于 bugfix + 测试加固 + 文档修订 + 工具脚本混合批次。按 `code-review-bugfix` 工作流：

1. **确定范围**：11 个改动文件（1 个生产代码修复 `api.go` / 5 个测试文件 / 2 个文档 / 1 个配置 / 1 个 package.json / 1 个 shell 脚本）。
2. **结构化审核**：聚焦正确性维度 7 项 checklist，叠加 P2-CORR-2 TOCTOU 限制专项、P2-TC-COV-2 测试时序设计专项、P2-SEC-1 截断逻辑一致性专项。
3. **分级问题**：按 P0/P1/P2 分级，每项写代码位置/事实/影响/复现依据/修复建议/验证方法。推测不得写成已确认 Bug。
4. **既有问题区分**：按 audit-checklist §1.1「区分既有问题与本次问题」，对非 v5.24 引入的问题单独标注。

---

## §2 审核范围

### 2.1 v5.24 阶段 1-2 改动文件清单（11 项）

| ID | 文件 | 改动类型 | 行号 | 关联登记 |
|----|------|----------|------|----------|
| 1 | `internal/api/ai_plan_shutdown_test.go` | 新增测试 + `math` import | 1-380 | P2-CORR-2 正向测试 |
| 2 | `internal/api/ai_plan_async_test.go` | 强断言 + 新增测试 + `log` import | 334-344, 407-427, 703-789 | P2-TC-COV-5/9/2 |
| 3 | `internal/api/ai_plan_cleanup_test.go` | 新增边界测试 + 日志强断言 | 199, 250-400 | P2-TC-COV-6/7 |
| 4 | `internal/api/api.go` | 生产代码修复 | 5973-6052 | P2-SEC-1 + P2-CORR-2 |
| 5 | `web/src/EditorPage.test.tsx` | 注释 | 782-791 | P2-TC-COV-10 |
| 6 | `CHANGELOG.md` | 注释 | 5-8 | P2-DOC-2 |
| 7 | `web/vite.config.ts` | 注释 | 12-22 | PERF-P2-4 |
| 8 | `docs/perf/vitest-singlefork-benchmark.md` | 新文档 | 1-133 | PERF-P2-4 |
| 9 | `web/package.json` | 新增脚本 | 10 | P2-TC-COV-8 |
| 10 | `AGENTS.md` | 文档同步 | 154-165 | P2-TC-COV-8/3 |
| 11 | `scripts/verify_no_test_helpers_in_prod.sh` | 新脚本 | 1-52 | P2-TC-COV-3 / SEC-22-1 |

### 2.2 不在本轮范围

- v5.23 已审核闭合的 8 项 P2 defer 验证（已在 v5.23 主报告定稿）。
- 非 v5.24 改动文件的既有问题（仅标注，不计入 v5.24 P0/P1/P2 计数）。

---

## §3 正确性维度问题分级

### 3.1 P0（阻塞发布）

| 计数 | 0 |
|------|---|

无 P0 问题。

### 3.2 P1（必须修复）

| 计数 | 0 |
|------|---|

无 P1 问题。

### 3.3 P2（建议修复）

| ID | 代码位置 | 事实 | 影响 | 复现依据 | 修复建议 | 验证方法 |
|----|----------|------|------|----------|----------|----------|
| P2-CORR-v5.24-1 | `internal/api/ai_plan_shutdown_test.go:314, 323` | `TestMarshalFailureWritesFailedStatus` 使用 `NewWithServer` 创建 `apiSrv`，但仅用 `_ = apiSrv` 防止 unused，未调用 `BeginShutdown`/`WaitBackgroundTimeout` 等任何方法。同文件其他测试（如 `TestShutdownWaitsForAIPlanGoroutine` 行 86、`TestShutdownCtxCancelSkipsDBWrite` 行 173-174）使用 `apiSrv.WaitBackgroundTimeout` / `apiSrv.BeginShutdown`，本测试不需要这些方法。可改用 `testServerWithLLM` helper 简化（与 `ai_plan_async_test.go` 行 617 的 `TestGenerateAIPlanMarshalFailure` 风格一致）。 | 仅代码冗余，不影响测试正确性。`NewWithServer` 返回的 `*server` 实例不会被 GC 回收（httptest.Server 持有引用，`t.Cleanup(srv.Close)` 会清理），无资源泄漏。但与同包其他 marshal 失败测试风格不一致，未来维护者可能误以为 `apiSrv` 有特殊用途。 | 对比 `ai_plan_shutdown_test.go:314, 323`（`_ = apiSrv`）与 `ai_plan_async_test.go:617`（`testServerWithLLM`）。 | 改用 `testServerWithLLM(t, mock)` 获取 `srv, _`，删除 `_ = apiSrv` 行；或保留 `NewWithServer` 但删除 `_ = apiSrv` 行（Go 编译器允许未使用的返回值，无需显式赋空）。 | `cd e:\Qin\ai\new_docket_cut && go test -tags test ./internal/api/ -run TestMarshalFailureWritesFailedStatus -v` |
| P2-CORR-v5.24-2 | `scripts/verify_no_test_helpers_in_prod.sh:27` | `mktemp -t videoeditor_prod_XXXXXX` 在不同平台行为不一致：Linux GNU coreutils `-t template`（deprecated，template 含 ≥6 个 X，在 `$TMPDIR` 创建文件，XXXXXX 被替换为随机字符）；macOS BSD `-t prefix`（prefix 不应含 X，在 `$TMPDIR` 创建 `prefix.XXXXXX`，若 prefix 含 X 则字面保留 X）；Windows Git Bash 通常用 GNU coreutils（行为同 Linux）。当前脚本注释行 17 仅声明「Go 1.17+，需在仓库根目录运行」，未声明平台限制。 | 在 Windows Git Bash / Linux 上脚本正确工作。在 macOS 上 `mktemp -t videoeditor_prod_XXXXXX` 可能创建 `$TMPDIR/videoeditor_prod_XXXXXX.XXXXXX`（文件名含字面 X），trap 仍能清理（`rm -f "$TMP_BIN"`），脚本不会失败，但临时文件名含字面 X 不符合「随机化」预期。本项目主开发环境为 Windows（见 AGENTS.md），故影响极小。 | 在 macOS 上跑 `mktemp -t videoeditor_prod_XXXXXX` 对比 Linux 行为。 | 改用 POSIX 兼容写法：`TMP_BIN="$(mktemp)"` 或 `TMP_BIN="$(mktemp -d)/videoeditor_prod"`，避免 `-t` 平台差异。或保留现状但在脚本注释中声明「仅在 Linux/Git Bash 上验证」。 | `bash scripts/verify_no_test_helpers_in_prod.sh`（期望 exit 0）；手动在 macOS 上验证修复后行为。 |
| P2-CORR-v5.24-3 | `internal/api/ai_plan_async_test.go:721, 761, 742-745` | `TestPanicPathUpdateAIPlanResultErrorLogged` 通过 `testServerWithLLM` 获取 `srv, st`，`testServerWithLLM` 内部注册 `t.Cleanup(srv.Close)`（`api_test.go:1735`），但未注册 `t.Cleanup(st.Close)`。测试在行 761 显式调用 `st.Close()` 关闭 DB，让 goroutine 后续 `UpdateAIPlanResult` 失败。`t.Cleanup` 的执行顺序是 LIFO：测试函数体执行完毕 → 显式 `st.Close()` 已在测试函数体内执行 → `t.Cleanup(srv.Close)` 执行（httptest.Server.Close 关闭 HTTP 监听器，不依赖 DB，安全）。 | 无实际正确性问题。`httptest.Server.Close()` 不依赖 `store.Store`，`st.Close()` 后 `srv.Close()` 仍能正常关闭。但测试中 DB 生命周期管理不对称：`srv` 由 `t.Cleanup` 管理，`st` 由测试函数体显式管理。若未来 `testServerWithLLM` 改为 `t.Cleanup(st.Close)`，会导致 `st` 被关闭两次（第二次 `sql.ErrConnDone` 被忽略），不会 panic 但有日志噪音。 | 阅读 `api_test.go:1729-1737` `testServerWithLLM` helper 与 `ai_plan_async_test.go:761` 显式 `st.Close()`。 | 不需修复。若未来重构 `testServerWithLLM` 添加 `t.Cleanup(st.Close)`，需同步移除测试函数体内的显式 `st.Close()`。当前设计正确反映「测试主动控制 DB 关闭时机」的意图。 | `cd e:\Qin\ai\new_docket_cut && go test -tags test ./internal/api/ -run TestPanicPathUpdateAIPlanResultErrorLogged -v` |

### 3.4 已验证正确的重点关注项

按任务要求逐项验证：

| 关注点 | 验证结论 | 依据 |
|--------|----------|------|
| **P2-CORR-2 修复正确性** | ✅ 正确 | `api.go:6037-6048`：marshal 失败分支（`merr != nil`）内，先检查 `s.shutdownCtx != nil && s.shutdownCtx.Err() != nil`（行 6041-6044），若已取消则 `log.Printf` + `return`，跳过 `UpdateAIPlanResult`；否则调用 `UpdateAIPlanResult` 写入 `status='failed'` + `"marshal plan output: "+merr.Error()`。检查顺序与 panic 路径（行 5985-5988）/ LLM 错误路径（行 6011-6014）/ 成功路径（行 6031-6034）完全一致，4 处路径对称。 |
| **P2-CORR-2 TOCTOU 限制说明** | ✅ 准确 | `api.go:6039-6040` 注释明确说明「实际 TOCTOU 窗口被上方 success-path 检查（line 6031-6034）消除」。逻辑链：success-path 检查 `shutdownCtx.Err()`（行 6031）→ 若已取消则 `return`（行 6033）→ 永远到不了 `json.Marshal`（行 6036）→ 永远到不了 marshal 失败分支（行 6037）。因此 marshal 失败分支的 `shutdownCtx` 检查是「防御性深度」（未来若 success-path 检查被重构/移除仍有保护），不是修复实际可触发 bug。与任务描述「不是修复实际可触发 bug」一致。 |
| **P2-TC-COV-2 测试时序设计** | ✅ 可行 | `ai_plan_async_test.go:716-789`：mock `delay=100ms` + `panicMsg="test panic for uerr coverage"`，`panicOnCtxDone=false`（默认）。主线程 POST 返回 202 后立即 `st.Close()`（行 761），不调 `BeginShutdown`（`shutdownCtx.Err()==nil`）。goroutine 在 `mockLLMClient.GeneratePlan` 内 `case <-time.After(100ms)`（`api_test.go:1705`）等 100ms 后 fallthrough 到 `if m.panicMsg != nil { panic(m.panicMsg) }`（行 1714-1715）。panic 触发 `defer recover()`（`api.go:5973-6001`）：`shutdownCtx.Err()==nil`（未取消）→ 构造 `panicMsg` → 调用 `UpdateAIPlanResult`（`api.go:5997`）→ `s.db.Exec`（`store.go:2060`）在已关 DB 上返回 `sql.ErrConnDone` → `uerr != nil` 分支 `log.Printf("...UpdateAIPlanResult failed after panic...")`（行 5998）。主线程轮询 `logBuf` 含 `"UpdateAIPlanResult failed after panic"`（行 766-770），deadline=3s 足够（100ms delay + ~10ms panic/recover/DB 错误 << 3s）。`log.SetOutput(&logBuf)` 捕获 `log.Printf` 输出（`log` 标准库全局 logger，`log.Printf` 内部有 mutex 保证 goroutine 安全）。 |
| **P2-TC-COV-2 测试反向断言** | ✅ 正确 | 行 786-788 断言日志不含 `"panic during shutdown"`，验证未触发 shutdownCtx skip 路径。生产代码 `api.go:5986` shutdownCtx skip 日志为 `"runAIPlanGeneration panic during shutdown (planID=%d), skip UpdateAIPlanResult"`，包含子串 `"panic during shutdown"`，断言能正确检测。 |
| **P2-SEC-1 截断逻辑一致性** | ✅ 一致 | `api.go:5978-5981` 新增 `panicLogMsg` 截断：`panicLogMsg := fmt.Sprintf("%v", r)`；`if len(panicLogMsg) > 500 { panicLogMsg = panicLogMsg[:500] + "...(truncated)" }`。与既有 `panicMsg` 截断（行 5991-5994）模式完全一致：`if len(panicMsg) > 500 { panicMsg = panicMsg[:500] + "...(truncated)" }`。两处均使用 `len > 500`（严格大于）+ `[:500]`（切片前 500 字节）+ `"...(truncated)"`（14 字符后缀）= 最坏 514 字符。`"...(truncated)"` 字符数验证：`. . . ( t r u n c a t e d )` = 3+1+9+1 = 14 字符 ✓。两处独立截断，`panicLogMsg` 仅含 `r` 的字符串表示（用于日志），`panicMsg` 含 `"internal panic: " + r`（用于 DB last_error），内容不同但截断逻辑一致。 |
| **P2-TC-COV-5 强断言（529→514）** | ✅ 正确 | `ai_plan_async_test.go:342-344`：`if len(plan.LastError) > 514 { t.Fatalf(...) }`。数学上限：截断 `panicMsg` 至 500 字符 + 14 字符后缀 = 514 字符。`longPanicMsg = strings.Repeat("A", 600)`，`panicMsg = "internal panic: " + 600 'A' = 616 字符 > 500`，截断后 `panicMsg[:500] + "...(truncated)" = 514 字符`。断言 `> 514` 在 514 时为 false（不触发），在 515+ 时为 true（触发）。能检测截断逻辑误改为「不截断」（616 > 514 触发）或「后缀长度变化」（如 515 > 514 触发）。注：不能检测 `>= 500` off-by-one（500 字符 panicMsg 截断后仍 514 字符，断言不触发），但该场景由 P2-TC-COV-9 全等断言覆盖。 |
| **P2-TC-COV-9 全等断言** | ✅ 正确 | `ai_plan_async_test.go:423-427`：`expectedMsg := "internal panic: " + strings.Repeat("B", 484)`；`if plan.LastError != expectedMsg { t.Fatalf(...) }`。`boundaryMsg = strings.Repeat("B", 484)`，`panicMsg = "internal panic: " + 484 'B' = 16 + 484 = 500 字符`，`len(panicMsg) > 500` 为 false（500 不大于 500），不截断，`last_error = panicMsg = 500 字符`。全等断言能检测：(1) 前缀错误（如 `"internal panic:"` 缺空格）；(2) 中间内容错误（如 `Repeat("B", 485)` 导致长度 501 ≠ 500）；(3) 后缀错误（如误截断加 `...(truncated)` 导致 514 ≠ 500）。比仅长度断言（行 417-419）更强。 |
| **P2-TC-COV-6 边界测试** | ✅ 正确 | `ai_plan_cleanup_test.go:369-400`：5 个边界用例 `count ∈ {0, 1, 1000, 1001, 9999}`，期望 `want == count`。验证 `seedFailedAIPlansForTest` 批次切分逻辑（`insertBatch=1000`）：count=0 → for 循环 `0 < 0` false，不执行；count=1 → start=0, end=1, rows=1，1 行 multi-row INSERT；count=1000 → start=0, end=1000, rows=1000，1 批，下次 `1000 < 1000` false 退出；count=1001 → start=0 end=1000 rows=1000，start=1000 end=2000→1001 rows=1，2 批；count=9999 → 9 批 1000 + 1 批 999，10 批。通过 `SELECT COUNT(*)` 实际查询验证，比仅长度断言更强。能检测 `end = start + insertBatch` 未截断（count=1001 时 end=2000 > 1001 会导致 INSERT 失败或参数数不匹配）。 |
| **P2-TC-COV-7 日志强断言** | ✅ 正确 | `ai_plan_cleanup_test.go:309-324`：4 项日志反向断言——不含 `"remaining records will be cleaned next run"`、`"failed to query remaining"`、`"reached maxIterations"`、`"completed in"`。验证 P2-NEW-1 修复后 `remaining=0` 时静默路径（不打 WARN）。能检测：(1) P2-NEW-1 修复误将 `remaining == 0` 分支打 WARN（如条件写成 `>= 0`）；(2) COUNT 查询失败分支误触发（`failed to query remaining`）；(3) maxIterations WARN 误触发（`reached maxIterations`）；(4) `else if totalDeleted > 0` 分支误触发（`completed in`）。覆盖完整。 |
| **P2-TC-COV-10 注释** | ✅ 正确 | `EditorPage.test.tsx:788-791`：注释说明测试推进量 `60s + 59s + 2s = 121s` 隐式耦合 `EditorPage.tsx:1159` poll 间隔 `2000ms`，最后一次推进 2s 是为了让至少一轮 poll 跑完触发 deadline 检查。注释清晰，无逻辑问题。若修改 poll 间隔需同步调整测试推进量，注释明确提示维护者。 |
| **PERF-P2-4 实测基准数据** | ✅ 一致 | `vite.config.ts:14-19` 注释数据：tests 31.06s / environment 57.83s / 总耗时 108.11s / 781 tests / 36 files。与 `docs/perf/vitest-singlefork-benchmark.md` §2.2-2.3 实测数据完全一致。注释诚实承认「原「< 10s」声明为早期估算，v5.24 实测已超出」，指向 benchmark 文档。 |
| **test:stress 脚本** | ✅ 正确 | `web/package.json:10`：`"test:stress": "vitest run --repeat 10 src/EditorPage.test.tsx"`。`--repeat 10` 让 EditorPage.test.tsx 跑 10 次，验证 flaky 回归。Vitest 4 支持 `--repeat` 选项。脚本合理。 |
| **verify_no_test_helpers_in_prod.sh** | ✅ 正确 | `scripts/verify_no_test_helpers_in_prod.sh:30-49`：(1) `go build -o "$TMP_BIN" ./cmd/server` 构建生产二进制（无 `-tags test`）；(2) `go tool nm "$TMP_BIN" \| grep -E 'DBExecForTest\|DBQueryRowForTest'` 扫描符号；(3) 若 `LEAKS`非空则 exit 1，否则 exit 0。`set -euo pipefail`严格模式。`trap 'rm -f "$TMP_BIN"' EXIT`清理临时文件。`go tool nm` 列出二进制所有符号，Go 方法符号名格式 `videoeditor/internal/store.(*Store).DBExecForTest`，`grep 'DBExecForTest'` 能匹配。若 `//go:build test` tag 被误删，方法编译进生产二进制，脚本检测到符号泄漏 → exit 1。SEC-22-1 验证逻辑正确。 |
| **P2-DOC-2 注释** | ✅ 正确 | `CHANGELOG.md:5-8`：HTML 注释 `<!-- v5.24 P2-DOC-2: 测试命令变更提示 -->` 说明自 v5.23 起 `go test` 必须加 `-tags test`。注释位于 v5.23 标题之前，作为版本顶部提示，符合预期。 |
| **AGENTS.md 文档同步** | ✅ 正确 | `AGENTS.md:154-165`：(1) 行 156 `go test -tags test ./... -short` 已含 `-tags test`；(2) 行 160 新增 `cd web && npm run test:stress`；(3) 行 164-165 新增 P2-TC-COV-8（test:stress 说明）和 P2-TC-COV-3（verify_no_test_helpers_in_prod.sh 说明）。文档与代码同步。 |
| **v5.23 P2-CORR-1 闭合验证** | ✅ 已闭合 | v5.23 §6 TODO-v5.24-1 登记的 `ai_plan_async_test.go:403, 412, 414` 注释/Fatalf 文本错误（`485 'B'` / `prefix 15 + message 485`）已在 v5.24 修复：行 407 注释改为 `484 'B'`，行 416 注释改为 `prefix 16 + message 484`，行 418 Fatalf 改为 `prefix 16 + msg 484`。与同函数行 348/351/352（16 字符 / 484）一致。 |
| **v5.23 P2-CORR-2 闭合验证** | ✅ 已闭合 | v5.23 §3.3 P2-CORR-2 登记的 marshal 失败路径缺 shutdownCtx 检查（既有问题）已在 v5.24 修复（`api.go:6041-6044`）。4 处路径（panic/LLM 错误/成功/marshal 失败）现在全部有 shutdownCtx 检查，对称一致。 |
| **v5.23 TODO-v5.24-3 闭合验证** | ✅ 已闭合 | v5.23 §6 TODO-v5.24-3 登记的「`ai_plan_async_test.go:324, 332` 既有测试注释 `prefix(15)` → `prefix(16)`」在 v5.24 中已是正确版本：行 324-326 注释为 `"internal panic: " (16 字符)` + `v5.23 PERF-P2-2: 修正注释——前缀实际 16 字符（非 15）`。v5.23 PERF-P2-2 已就地修复，v5.24 无 prefix(15) 残留。 |

### 3.5 正确性维度 7 项 checklist

| checklist 项 | 结论 | 备注 |
|--------------|------|------|
| 错误处理一致性 | ✅ | P2-CORR-2 修复后 4 处路径（panic/LLM 错误/成功/marshal 失败）全部有 shutdownCtx 检查 + UpdateAIPlanResult 错误日志，对称一致。P2-SEC-1 新增 panicLogMsg 截断与既有 panicMsg 截断逻辑一致。 |
| 孤儿状态 | ✅ | marshal 失败路径写入 `status='failed'` + `last_error='marshal plan output: ...'`（`api.go:6045`），避免记录永久卡在 'generating'。`TestMarshalFailureWritesFailedStatus` 验证此行为。 |
| 竞态 | ✅ | P2-CORR-2 修复后 marshal 失败路径也检查 shutdownCtx，4 处路径全部覆盖。TOCTOU 窗口已被 success-path 检查消除，marshal 失败路径检查是防御性深度。`shutdownCtx` 是 `context.Context`，`Err()` 返回值是 goroutine 安全的（context 包内部有 mutex）。 |
| 边界条件 | ✅ | P2-TC-COV-5 验证 514 字符上限；P2-TC-COV-9 验证 500 字符边界全等；P2-TC-COV-6 验证 0/1/1000/1001/9999 批次切分边界；P2-TC-COV-7 验证 remaining=0 静默路径。 |
| 跨平台 | ⚠️ 见 P2-CORR-v5.24-2 | `verify_no_test_helpers_in_prod.sh` 的 `mktemp -t` 在 macOS 上行为不一致（不影响 Linux/Git Bash）。 |
| 资源泄漏 | ✅ | `verify_no_test_helpers_in_prod.sh` 用 `trap 'rm -f "$TMP_BIN"' EXIT` 清理临时文件；`TestPanicPathUpdateAIPlanResultErrorLogged` 用 `t.Cleanup` 恢复 `log.SetOutput`/`log.SetFlags`；`TestMarshalFailureWritesFailedStatus` 用 `t.Cleanup(srv.Close)` 清理 httptest.Server。 |
| panic 兜底 | ✅ | P2-SEC-1 强化 panic 路径日志截断（panicLogMsg），与既有 panicMsg 截断一致。`defer recover()` 模式与既有 4 处 goroutine 一致。`TestPanicPathUpdateAIPlanResultErrorLogged` 验证 uerr 分支日志。 |

---

## §4 特别关注项专项分析

### 4.1 P2-CORR-2 的 TOCTOU 限制分析

**任务描述**：P2-CORR-2 修复是「防御性深度」+「4 处路径一致性」（success-path 检查总在 marshal 失败路径之前，实际 TOCTOU 窗口已被消除），不是修复实际可触发 bug。

**审核结论**：✅ 与任务描述一致。

**代码路径分析**（`api.go:6005-6048`）：

```text
GeneratePlan(ctx, planInput) → err
  ├─ err != nil → LLM 错误路径（行 6011-6014 检查 shutdownCtx）
  └─ err == nil → success-path 检查 shutdownCtx（行 6031-6034）
      ├─ shutdownCtx.Err() != nil → return（不到 marshal）
      └─ shutdownCtx.Err() == nil → json.Marshal(output) → merr
          ├─ merr != nil → marshal 失败路径（行 6041-6044 检查 shutdownCtx）← P2-CORR-2 新增
          └─ merr == nil → UpdateAIPlanResult 写入 'pending'
```

**TOCTOU 窗口分析**：

- success-path 检查（行 6031）与 marshal 失败路径检查（行 6041）之间隔了 `json.Marshal`（行 6036），这是同步微秒级操作。
- 理论上存在 TOCTOU 窗口：success-path 检查通过后（`shutdownCtx.Err()==nil`）、`json.Marshal` 失败前，`shutdownCtx` 被取消。
- 但 `json.Marshal` 是纯 CPU 操作，不涉及 I/O，耗时 < 1μs。在此窗口内 `shutdownCtx` 被取消的概率极低（需 BeginShutdown 恰好在 1μs 窗口内调用）。
- 即使发生，marshal 失败路径的 shutdownCtx 检查（行 6041）会捕获，跳过 `UpdateAIPlanResult`，不会写已关 DB。

**P2-CORR-2 修复价值**：

1. **防御性深度**：未来若 success-path 检查被重构/移除，marshal 失败路径仍有保护。
2. **4 处路径一致性**：panic（行 5985）/ LLM 错误（行 6011）/ 成功（行 6031）/ marshal 失败（行 6041）4 处路径全部有 shutdownCtx 检查，对称一致，便于维护者理解。
3. **非修复实际可触发 bug**：实际 TOCTOU 窗口已被 success-path 检查消除，marshal 失败路径检查是冗余保护。

**测试覆盖**：`TestMarshalFailureWritesFailedStatus`（`ai_plan_shutdown_test.go:302-380`）验证 marshal 失败路径的正向行为（shutdownCtx 未取消时写入 `status='failed'`），确保 P2-CORR-2 修复不破坏现有行为。测试用 `math.NaN` 触发 `json.Marshal` 失败，断言 `plan.Status == "failed"` + `last_error` 含 `"marshal plan output: "` 前缀和 `"NaN"` 字符串。测试在修复前后均应 PASS（修复前后行为一致），符合「防御性深度」定位。

### 4.2 P2-TC-COV-2 测试时序设计分析

**任务描述**：mock delay=100ms + panicMsg，主线程在 POST 返回后立即 st.Close()（不调 BeginShutdown），让 goroutine 进入 defer recover() 调用 UpdateAIPlanResult 失败路径。

**审核结论**：✅ 时序设计可行，能验证 uerr 分支。

**时序图**：

```text
主线程                          goroutine（goAIPlanGeneration）
─────                          ───────────────────────────────
POST /ai-plans/generate        ← 启动
  → CreateAIPlanWithStatus     → GeneratePlan(ctx, in)
  → goAIPlanGeneration           → delay=100ms, select case <-time.After(100ms)
  → c.JSON(202, ...)             │  （等待 100ms）
← 202 返回                      │
st.Close()                      │  （DB 已关）
                                ↓ 100ms 到
                                → panicMsg != nil → panic("test panic for uerr coverage")
                                → defer recover() 捕获
                                → panicLogMsg = "test panic for uerr coverage"（< 500，不截断）
                                → log.Printf("runAIPlanGeneration panic planID=%d: %s", ...)  ← 日志 1
                                → shutdownCtx.Err() == nil（未取消）
                                → panicMsg = "internal panic: test panic for uerr coverage"（< 500，不截断）
                                → UpdateAIPlanResult → s.db.Exec → sql.ErrConnDone  ← DB 已关
                                → uerr != nil
                                → log.Printf("...UpdateAIPlanResult failed after panic (planID=%d): %v", ...)  ← 日志 2

主线程轮询 logBuf（20ms 间隔，deadline=3s）
  → 检测到 "UpdateAIPlanResult failed after panic"
  → break
```

**关键验证点**：

1. **mock delay=100ms**：让主线程有足够时间在 goroutine panic 之前 `st.Close()`。POST 处理（`CreateAIPlanWithStatus` + `goAIPlanGeneration`）< 10ms，主线程在 202 返回后立即 `st.Close()`，DB 在 goroutine panic 之前已关。
2. **panicOnCtxDone=false（默认）**：mock 走 `case <-time.After(100ms)` 后 fallthrough 到 `if m.panicMsg != nil { panic }`，不依赖 ctx 取消。
3. **不调 BeginShutdown**：`shutdownCtx.Err() == nil`，让 defer recover() 跳过 shutdownCtx skip 路径，进入 `UpdateAIPlanResult` 调用路径。
4. **st.Close() 关闭 DB**：`store.Store.Close()` 调用 `s.db.Close()`（`store.go:373`），`UpdateAIPlanResult` 调用 `s.db.Exec`（`store.go:2060`）在已关 DB 上返回 `sql.ErrConnDone`。
5. **log.SetOutput(&logBuf)**：捕获 `log.Printf` 全局 logger 输出（`log` 包内部 mutex 保证 goroutine 安全）。
6. **deadline=3s**：100ms delay + ~10ms panic/recover/DB 错误 + log.Printf << 3s，足够。

**断言覆盖**：

- 断言 1（行 774-776）：日志含 `"UpdateAIPlanResult failed after panic"` → 验证 uerr 分支被触发。
- 断言 2（行 778-780）：日志含 `"planID="` → 验证 log.Printf 格式串含 planID。
- 断言 3（行 782-784）：日志含 `"test panic for uerr coverage"` → 验证 panic 消息被写入日志（P2-SEC-1 截断后保留前 500 字符，此处 30 字符 < 500 不截断）。
- 断言 4（行 786-788）：日志不含 `"panic during shutdown"` → 反向验证未触发 shutdownCtx skip 路径。

**潜在风险（已评估为可接受）**：

- `log.SetOutput`/`log.SetFlags` 是全局状态，测试期间会影响其他 goroutine 的日志输出。但 `t.Cleanup` 恢复全局状态，且测试不调用 `t.Parallel`（Go 测试默认串行），无并行干扰。
- `st.Close()` 后 `testServerWithLLM` 的 `t.Cleanup(srv.Close)` 仍会执行。`httptest.Server.Close()` 不依赖 `store.Store`，安全。

### 4.3 P2-SEC-1 截断逻辑一致性分析

**任务描述**：对 r（panic recover 返回值）截断至 500 字符 + "...(truncated)"，与既有 panicMsg 截断一致。

**审核结论**：✅ 截断逻辑一致。

**两处截断对比**：

| 位置 | 变量 | 构造 | 截断条件 | 截断结果 | 用途 |
|------|------|------|----------|----------|------|
| `api.go:5978-5981`（P2-SEC-1 新增） | `panicLogMsg` | `fmt.Sprintf("%v", r)` | `len(panicLogMsg) > 500` | `panicLogMsg[:500] + "...(truncated)"` | 写入日志（`log.Printf`） |
| `api.go:5991-5994`（既有） | `panicMsg` | `fmt.Sprintf("internal panic: %v", r)` | `len(panicMsg) > 500` | `panicMsg[:500] + "...(truncated)"` | 写入 DB last_error |

**一致性验证**：

1. **截断条件**：两处均使用 `len > 500`（严格大于），边界 500 字符不截断。
2. **截断结果**：两处均使用 `[:500] + "...(truncated)"`，最坏 514 字符（500 + 14）。
3. **`"...(truncated)"` 字符数**：`. . . ( t r u n c a t e d )` = 3 + 1 + 9 + 1 = 14 字符 ✓。
4. **`len()` 语义**：Go `len(string)` 返回字节数，非字符数。若 `r` 含 Unicode（如中文），500 字节可能截断多字节字符的中间字节，导致乱码。但 panic message 通常是英文（如 "nil pointer dereference"），且两处截断逻辑一致，不是新引入的问题。
5. **内容差异**：`panicLogMsg` 仅含 `r` 的字符串表示（用于日志），`panicMsg` 含 `"internal panic: " + r`（用于 DB last_error）。内容不同但截断逻辑一致，符合「日志和 DB 各自独立截断」的设计。

**P2-SEC-1 修复价值**：

1. **日志膨胀防护**：若 LLM client panic 的 `r` 是 4MB 响应体（如 `panic(hugeResponseString)`），原 `log.Printf("...%v", r)` 会将整段 4MB 写入日志文件。P2-SEC-1 截断至 500 字符 + 14 后缀 = 514 字符，与既有 `panicMsg` 截断一致。
2. **与既有逻辑对齐**：`panicMsg`（DB last_error）已有截断（v5.20 SEC-2），`panicLogMsg`（日志）现在也有截断，两处对称。
3. **不影响 DB 写入**：`panicMsg` 截断逻辑未改动，DB last_error 仍按原逻辑截断。

**测试覆盖**：

- `TestPanicPathLastErrorTruncation`（`ai_plan_async_test.go:272-345`）：验证 `panicMsg` 截断（DB last_error），600 字符 'A' → 514 字符（500 + 14）。
- `TestPanicPathLastErrorTruncationBoundary500`（`ai_plan_async_test.go:353-428`）：验证 500 字符边界不截断。
- `TestPanicPathUpdateAIPlanResultErrorLogged`（`ai_plan_async_test.go:716-789`）：验证 `panicLogMsg` 写入日志（P2-TC-COV-2 断言 3 验证日志含 panic 消息）。注：本测试用 30 字符 panicMsg（< 500），不触发截断，未直接验证 P2-SEC-1 截断逻辑。建议未来补一个 > 500 字符 panicMsg 的测试，验证 `panicLogMsg` 截断至 514 字符。但这是测试覆盖加固建议，不是 bug。

---

## §5 既有基线问题（非本次引入）

| ID | 代码位置 | 事实 | 来源 |
|----|----------|------|------|
| BASE-1 | `internal/api/api.go:5978-5994` | P2-SEC-1 新增 `panicLogMsg` 截断与既有 `panicMsg` 截断均使用 `len(string) > 500` 字节数判断，对 Unicode 多字节字符可能截断中间字节导致乱码。 | 既有 `panicMsg` 截断（v5.20 SEC-2）已有此特性，P2-SEC-1 沿用，非新引入。 |
| BASE-2 | `internal/api/api_test.go:1699` | `mockLLMClient` 结构体字段 `panicOnCtxDone` 与 `panicMsg`/`delay`/`planOutput`/`planError` 对齐不一致（空格数量差异），但 Go gofmt 不强制对齐结构体字段。 | v5.21 P2-TC-4 引入 `panicOnCtxDone` 字段时已有此对齐，非 v5.24 引入。 |
| BASE-3 | `internal/store/store.go:373` | `Store.Close()` 仅调用 `s.db.Close()`，不等待进行中的 DB 操作完成。若 goroutine 持有 DB 连接正在执行 `Exec`，`Close` 会等待该操作完成才关闭（`sql.DB.Close` 内部有 wait logic），但若 goroutine 在 `Close` 后尝试 `Exec`，返回 `sql.ErrConnDone`。 | v5.20 P2-Perf-1 引入异步 goroutine 时已有此设计，v5.21 CORR-8 用 `aiPlanWg` + `shutdownCtx` 缓解，非 v5.24 引入。 |

---

## §6 综合结论

### 6.1 问题计数

| 维度 | P0 | P1 | P2 | 状态 |
|------|----|----|----|----|
| 正确性 | 0 | 0 | 3（1 项代码风格 + 1 项跨平台兼容性 + 1 项测试清理顺序） | ✅ 可 tag v5.24 |

### 6.2 v5.23 §6 待办闭合状态

| ID | 状态 | 说明 |
|----|------|------|
| TODO-v5.24-1（P2-CORR-1 注释一致性） | ✅ 已闭合 | `ai_plan_async_test.go:407, 416, 418` 注释/Fatalf 文本已修复为 `484 'B'` / `prefix 16 + msg 484`。 |
| TODO-v5.24-2（P2-CORR-2 marshal 路径 shutdownCtx 检查） | ✅ 已闭合 | `api.go:6041-6044` 补充 shutdownCtx 检查，4 处路径对称一致。回归测试 `TestMarshalFailureWritesFailedStatus` 验证正向行为。 |
| TODO-v5.24-3（顺带修复 prefix(15) 注释） | ✅ 已闭合 | v5.23 PERF-P2-2 已就地修复，v5.24 无 prefix(15) 残留。 |

### 6.3 建议优先级

| 优先级 | 项 | 建议处置 |
|--------|----|----------|
| P2 | P2-CORR-v5.24-1（`_ = apiSrv` 冗余） | 可 defer 到 v5.25 顺手清理，或就地修复（< 5 行改动）。 |
| P2 | P2-CORR-v5.24-2（`mktemp -t` 跨平台） | 可 defer 到 v5.25，或在脚本注释中声明「仅在 Linux/Git Bash 上验证」。本项目主开发环境为 Windows，影响极小。 |
| P2 | P2-CORR-v5.24-3（测试清理顺序） | 不需修复。当前设计正确反映「测试主动控制 DB 关闭时机」的意图。仅在未来重构 `testServerWithLLM` 时需同步调整。 |

### 6.4 出场门槛

- **P0 阻塞**：0 项 ✅
- **P1 必须修复**：0 项 ✅
- **P2 建议**：3 项，均为非阻塞性建议（代码风格 / 跨平台兼容性 / 测试清理顺序），可 defer 到 v5.25。
- **v5.23 §6 待办**：3/3 全部闭合 ✅

**结论**：v5.24 阶段 1-2 的 11 项改动在正确性维度无 P0/P1 阻塞问题。P2-SEC-1（panic 日志截断）、P2-CORR-2（marshal 失败路径 shutdownCtx 检查）、P2-TC-COV-2/5/6/7/9/10（测试覆盖加固）、PERF-P2-4（vitest 基准数据）、P2-TC-COV-3（SEC-22-1 验证脚本）、P2-TC-COV-8（test:stress 脚本）、P2-DOC-2（测试命令变更提示）均实施正确，逻辑/边界/并发/资源/数据一致性 5 子维度无回归。

3 项 P2 均为非阻塞建议：P2-CORR-v5.24-1 是测试代码风格冗余（`_ = apiSrv` 可简化），P2-CORR-v5.24-2 是 shell 脚本跨平台兼容性（`mktemp -t` 在 macOS 上行为不一致，不影响 Linux/Git Bash），P2-CORR-v5.24-3 是测试清理顺序提示（不需修复，仅未来重构时注意）。三项均可 defer 到 v5.25。

v5.23 §6 登记的 3 项 TODO（P2-CORR-1 注释一致性、P2-CORR-2 marshal 路径 shutdownCtx 检查、TODO-v5.24-3 prefix(15) 注释）全部闭合。

**可 tag v5.24**。

---

审核人：codex-engineering-workflows code-review-bugfix 对抗审核员
审核时间：2026-07-21
