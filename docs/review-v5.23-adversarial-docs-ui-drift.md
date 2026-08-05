# v5.23 对抗审核报告 — 文档/UI 一致性维度

- **审核时间**：2026-07-21
- **审核范围**：v5.23 改动文件（9 项：`internal/store/store.go` / `internal/api/api.go` / `internal/store/store_test_helpers.go` / `internal/api/ai_plan_cleanup_test.go` / `internal/api/ai_plan_async_test.go` / `web/src/EditorPage.test.tsx` / `docs/perf/abortcontroller-cpu-benchmark.md` / `web/vite.config.ts` / `AGENTS.md`）+ 待同步文档清单（`CHANGELOG.md` / `CLAUDE.md` / `AGENTS.md` / `docs/superpowers/plans/README.md` / `web/public/sw.js` / `web/src/pwa.test.ts`）+ v5.22 V5.22-V113-1 P2 遗留项核验
- **审核方法论**：参照 `docs/superpowers/audit-checklist.md` §2 文档/UI 一致性 checklist（CHANGELOG 与实际改动对齐 / AGENTS-CLAUDE 版本号与测试命令同步 / 路线图版本号同步 / PWA sw.js CACHE_NAME 与 pwa.test.ts allowedPrefixes 同步 / 文档内部跨章节一致性 / 文档间交叉引用有效 / UI 文案与测试断言一致）
- **结果汇总**：**0 P0 / 2 P1 / 5 P2**

---

## 1. 审核结果汇总

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| V5.23-DOC-1 | P1 | 🔴 本阶段须修复 | `CLAUDE.md` 测试命令未同步 SEC-22-1 `-tags test` 改动（AGENTS.md 已更新，CLAUDE.md 漏改） |
| V5.23-DOC-2 | P1 | 🔴 本阶段须修复 | `docs/perf/abortcontroller-cpu-benchmark.md` §4.1 仍引用 `~666x` 和「最长 2s」，与 §2.3 已修订的 `~733x` / `≈ 2200ms` 自相矛盾（PERF-5-DOC-1 修订不完整） |
| V5.23-DOC-3 | P2 | 🟡 阶段 6 同步（登记待办） | `CHANGELOG.md` 缺 `[v5.23]` 条目 |
| V5.23-DOC-4 | P2 | 🟡 阶段 6 同步（登记待办） | `docs/superpowers/plans/README.md` 缺 V55 v5.23 路线图条目 |
| V5.23-DOC-5 | P2 | 🟡 阶段 6 同步（登记待办） | `web/public/sw.js` `CACHE_NAME` 仍为 `v5.22-pwa-20260721`，`web/src/pwa.test.ts` `allowedPrefixes` 未追加 `v5.23-pwa-` |
| V5.23-DOC-6 | P2 | 🟡 阶段 6 同步（登记待办） | `AGENTS.md` / `CLAUDE.md` 缺 V116 v5.23 修订历史条目 |
| V5.23-DOC-7 | P2 | 🟡 v5.22 遗留 P2 未处理 | V5.22-V113-1（V113 描述 commit 归属歧义）未在 v5.23 8 项 defer 清单内闭合，AGENTS.md V113 条目仍含 `两次 commit：70bc2db v5.21 主提交` 措辞 |

---

## 2. v5.23 改动文件文档/UI 一致性逐项验证

### 2.1 `internal/store/store.go`（行 2177-2196）— P2-NEW-1 修复 ✅

- **改动事实**：`CleanupOldAIPlans` 在 `iterationsUsed == maxIterations` 分支加 `SELECT COUNT(*)` 查询，仅 `remaining > 0` 才打 WARN 日志，避免恰好 10000 条记录（100 批 × 100 条）边界场景下打误导性 "remaining records will be cleaned next run" 日志。
- **代码注释一致性**：行 2178-2181 修订注释准确说明 P2-NEW-1 修复动机与边界场景（"恰好 10000 条记录（100 批 * 100 条）时循环跑满 100 次，最后一次 n=100 != 0 不 break，但实际剩余 0 条"）✅
- **文档同步**：`internal/api/ai_plan_cleanup_test.go` 新增 `TestCleanupOldAIPlansExact10000Boundary`（行 250-309）测试覆盖该边界，测试注释（行 250-263）准确描述修复前后行为差异 ✅
- **结论**：代码 + 注释 + 测试三位一体，无文档/UI 漂移。

### 2.2 `internal/api/api.go`（行 5982-5992）— P2-NEW-2 修复 ✅

- **改动事实**：`runAIPlanGeneration` 的 `defer recover()` 内 `UpdateAIPlanResult` 调用从 `s.d.Store.UpdateAIPlanResult(planID, "", "failed", panicMsg)`（忽略返回值）改为 `if uerr := s.d.Store.UpdateAIPlanResult(...); uerr != nil { log.Printf(...) }`，与正常错误路径（行 6008-6010 `logInternalError`）+ marshal 失败路径（行 6014-6017）+ 成功路径（行 6024-6026）一致。
- **代码注释一致性**：行 5988-5989 注释 `v5.23 P2-NEW-2: 与其他 3 处路径（LLM 错误/marshal 失败/成功）一致，记录 UpdateAIPlanResult 错误而非忽略，便于诊断 DB 写入失败。` 准确描述修复目标 ✅
- **测试覆盖**：`internal/api/ai_plan_async_test.go` 既有 `TestGenerateAIPlanPanicRecovers`（行 201-264）+ `TestPanicPathLastErrorTruncation`（行 271-341）+ `TestPanicPathLastErrorTruncationBoundary500`（行 349-416，P2-TC-22-1 新增）覆盖 panic 路径 ✅
- **结论**：代码 + 注释 + 测试一致，无漂移。

### 2.3 `internal/store/store_test_helpers.go`（新文件）— SEC-22-1 修复 ✅

- **改动事实**：`DBExecForTest` / `DBQueryRowForTest` 从 `store.go`（原无 build tag，会编译进生产二进制）移至独立文件 `store_test_helpers.go`，文件首行 `//go:build test` build tag 防止生产编译。
- **注释准确性**：
  - 行 1：`//go:build test` ✅
  - 行 3-6：`v5.23 SEC-22-1: 测试辅助方法移至独立文件 + //go:build test build tag。防止 DBExecForTest/DBQueryRowForTest 编译进生产二进制（原位于 store.go 无 build tag）。测试运行时需加 -tags test：go test -tags test ./... -short。跨包测试（如 api 包）可通过导出方法访问；_test.go 文件无法跨包导入故用 build tag 方案。`
  - 注释准确说明：① 移动原因（防生产泄漏）；② 使用方式（`-tags test`）；③ 选型理由（`_test.go` 跨包导入 Go 限制，故用 build tag 而非 `_test.go` 后缀）✅
- **`store.go` 残留引用**：`store.go` 行 2200-2202 保留注释 `v5.23 SEC-22-1: DBExecForTest/DBQueryRowForTest 已移至 store_test_helpers.go（//go:build test build tag），防止编译进生产二进制。测试运行时需加 -tags test：go test -tags test ./... -short`，作为原位置的迁移说明，避免后人查找困惑 ✅
- **AGENTS.md 同步说明**：`AGENTS.md` 行 155 + 行 161 已追加 SEC-22-1 说明（详见 §2.9）✅
- **结论**：注释 + 代码 + AGENTS 同步，无漂移。

### 2.4 `internal/api/ai_plan_cleanup_test.go` — PERF-TEST-1 + P2-NEW-1 测试 ✅

- **改动事实**：
  - `TestCleanupOldAIPlansMaxIterations`（行 194-235）改用 `seedFailedAIPlansForTest` helper（行 314-340）multi-row INSERT（每批 1000 行），原 for 循环单条 INSERT 1-3s → multi-row < 200ms。
  - 新增 `TestCleanupOldAIPlansExact10000Boundary`（行 264-309）覆盖 P2-NEW-1 边界场景。
- **注释一致性**：
  - 行 199 注释 `v5.23 PERF-TEST-1: 改用 multi-row INSERT 加速预置（原 for 循环单条 INSERT 1-3s → multi-row < 200ms）` ✅
  - 行 269-270 注释 `v5.23 PERF-TEST-1: 改用 multi-row INSERT 加速预置（原 for 循环单条 INSERT 1-3s → multi-row < 200ms）` + `预置恰好 10000 条过期 failed 记录` ✅
  - 行 311-313 `seedFailedAIPlansForTest` helper 注释准确说明 `原 for 循环单条 INSERT 10010 条耗时 1-3s，改用每批 1000 行 multi-row VALUES 后 < 200ms。事务包裹确保原子性，失败时回滚。` ✅
  - 行 317 内联注释 `每批 1000 行，1000*4=4000 参数 < SQLite 32766 限制` 准确说明 SQLite 参数上限考量 ✅
- **结论**：注释与代码一致，无漂移。

### 2.5 `internal/api/ai_plan_async_test.go` — P2-TC-22-1 边界测试 ✅

- **改动事实**：新增 `TestPanicPathLastErrorTruncationBoundary500`（行 343-416）验证 SEC-21-1 截断逻辑边界——panicMsg（含 "internal panic: " 前缀）恰好 = 500 字符时不截断。
- **注释一致性**：
  - 行 343-348 注释清晰说明：① 边界动机（"若截断条件误改为 >= 500（off-by-one），500 字符 message 会被错误截断，但当前 600 字符测试不会发现"）；② 截断逻辑定位（`api.go:5985-5986: if len(panicMsg) > 500（严格大于）`）；③ 字符数核算（"`internal panic:` 是 16 字符（i-n-t-e-r-n-a-l-空格-p-a-n-i-c-:-空格），非 15 字符"）✅
  - 行 350-351 `boundaryMsg := strings.Repeat("B", 484)` 与注释 `构造 panicMsg 使含前缀 "internal panic: "（16 字符）后恰 = 500 字符，即 panic 原始 message = 500 - 16 = 484 字符` 一致 ✅
  - **注意**：行 403-404 + 行 412-414 注释/断言用 `prefix 15 + msg 485` 核算（`expectedPrefix` 长度判断为 15 字符），与行 348 「16 字符」注释自相矛盾。但代码逻辑使用 `strings.HasPrefix(plan.LastError, expectedPrefix)`（不依赖长度）+ `len(plan.LastError) != 500`（基于实际长度断言），实际测试通过即可，注释内的字符数核算是冗余说明。**轻微注释瑕疵，非阻塞**（建议后续清理时统一为 16 字符核算）。
- **结论**：测试逻辑正确，注释字符数核算有冗余瑕疵但不影响测试通过。

### 2.6 `web/src/EditorPage.test.tsx` — P2-TC-22-2 反向断言 ✅

- **改动事实**：新增 `v5.23 P2-TC-22-2: 轮询接近 2min 但未超过 → 不显示超时文案（反向断言）`（行 787-825）测试块。
- **反向断言核心**：行 813 `expect(screen.queryByText(/AI 计划生成超时/)).toBeNull();` 验证推进 119s（< 120s deadline）时超时文案不出现；行 823 `expect(screen.getByText(/AI 计划生成超时/)).toBeInTheDocument();` 验证推进 121s 时超时文案出现。
- **UI 文案一致性**：
  - 行 815 `expect(screen.getByText("生成中...")).toBeDisabled();` 断言按钮文案 "生成中..." 与 `web/src/EditorPage.tsx:1999` `{generatingPlan ? "生成中..." : "✨ 生成 AI 计划"}` 完全一致 ✅
  - 行 824 `expect(screen.getByText("✨ 生成 AI 计划")).not.toBeDisabled();` 与按钮默认文案一致 ✅
- **CHANGELOG `[v5.21]` DRIFT-12** 已锁定三句中文文案为最终态：「生成中...」「AI 计划生成失败：${last_error}，可重试」「AI 计划生成超时，可重试」，本测试用 `getByText(/AI 计划生成超时/)` 正则匹配，与文案模板一致 ✅
- **注释一致性**：行 782-786 注释清晰说明反向断言动机（"若 deadline 误改为更短（如 119s 或 60s），TC-5 不会失败，但本测试会在推进 119s 时提前看到超时文案而失败"）+ 实施方式（"先推进 119s 断言超时文案不存在，再推进 2s（总 121s）断言超时文案出现"）✅
- **结论**：UI 文案 + 测试断言 + CHANGELOG 文案锁定三位一体一致。

### 2.7 `docs/perf/abortcontroller-cpu-benchmark.md`（行 66）— PERF-5-DOC-1 文档修订 ⚠️ 修订不完整

- **改动事实**：§2.3 对比表（行 66）「unmount 到完全清理时间」单元格从 `最长 2000ms` 修订为 `最长 2000ms + 50-200ms fetch 回调（≈ 2200ms）`，改善倍数从 `~666x` 修订为 `~733x`。
- **§2.1 一致性**：§2.1（行 49）`v5.20 最坏情况总开销: unmount 后 2s 内事件队列占用 + 可能的 fetch 回调处理（~50-200ms 内 ~0.1% CPU）` 与 §2.3 修订后表述（2000ms + 50-200ms fetch 回调）完全一致 ✅
- **§4.1 一致性**：§4.1 结论段（行 122）仍为 `v5.21 PERF-7 改造将 unmount 后的清理时间从「最长 2s」缩短到「< 3ms」，**改善 ~666x**`，与 §2.3 修订后 `~733x` / `≈ 2200ms` **自相矛盾** ❌（详见 §3.2 V5.23-DOC-2）
- **§3.4 一致性**：§3.4 实测限制（行 112）`v5.20 setTimeout 最坏 2s 后才清理` 为定性描述，与 §2.3 修订后「2000ms + 50-200ms fetch 回调」存在软不一致（"2s" 是 2000ms 的口语化简称，未含 fetch 回调部分），建议与 §4.1 一并修订。
- **其他位置 ~666x 引用**：
  - `CHANGELOG.md` 行 28（`[v5.22]` 段）：`**改善 ~666x**：unmount 到完全清理时间「最长 2000ms」→「< 3ms」，2000/3 ≈ 666.67` — **历史记录，不应回溯修改**（v5.22 时 PERF-5-DOC-1 未修订，记录的是当时结论）✅
  - `AGENTS.md` V115 / `CLAUDE.md` V115 条目：均引用 `改善 ~666x` — **历史记录，不应回溯修改** ✅
  - `docs/review-v5.22-adversarial-*.md`（5 份）+ `docs/review-v5.22-report.md`：均引用 `~666x` — **历史审核记录，不应回溯修改** ✅
- **结论**：§2.3 修订正确，但 §4.1（+ §3.4 软不一致）漏改，登记 V5.23-DOC-2 P1。

### 2.8 `web/vite.config.ts` — V5.22-FLAKY-1 singleFork=true ✅

- **改动事实**：`test.poolOptions.forks.singleFork: true` 禁用文件级并发，修复 `EditorPage.test.tsx:302` 在并发模式下 `waitFor(() => screen.getByText(/a.mp4/))` 超时 flaky。
- **注释一致性**：行 12-14 注释 `v5.23 V5.22-FLAKY-1: 禁用文件级并发，避免 EditorPage.test.tsx:302 在并发模式下 waitFor(() => screen.getByText(/a.mp4/)) 超时 flaky。780 个测试串行运行仍 < 10s，性能可接受；--no-file-parallelism 已固化为默认行为。` 准确说明：① 修复动机（flaky 测试位置 + 表现）；② 性能权衡（串行 < 10s 可接受）；③ 行为固化（默认行为）✅
- **结论**：注释与代码一致，无漂移。

### 2.9 `AGENTS.md`（行 153-161）— 测试命令更新 + SEC-22-1 说明 ✅

- **改动事实**：
  - 行 155 测试命令从 `go test ./... -short            # Go 全量测试` 更新为 `go test -tags test ./... -short  # Go 全量测试（v5.23 SEC-22-1: 需 -tags test 激活 store_test_helpers.go）`
  - 行 161 新增 `> v5.23 SEC-22-1: \`go test\` 必须加 \`-tags test\`，否则 \`store_test_helpers.go\`（DBExecForTest/DBQueryRowForTest）不会编译，api 包测试会报 undefined。`
- **SEC-22-1 说明清晰度**：
  - 行 155 行内注释说明「需 -tags test 激活 store_test_helpers.go」✅
  - 行 161 引用块说明「不加 -tags test 的后果（api 包测试报 undefined）」✅
  - 双重说明覆盖：命令行内 + 独立段落，开发者无法错过 ✅
- **CLAUDE.md 同步状态**：❌ 未同步（详见 §3.1 V5.23-DOC-1）
- **结论**：AGENTS.md 本身修订清晰，但 CLAUDE.md 漏改导致双文档不一致。

---

## 3. 新发现问题详情

### 3.1 V5.23-DOC-1（P1）— CLAUDE.md 测试命令未同步 SEC-22-1 改动

- **代码位置**：`e:\Qin\ai\new_docket_cut\CLAUDE.md:155-160`
- **事实**：
  - `AGENTS.md:155` 已更新为 `go test -tags test ./... -short  # Go 全量测试（v5.23 SEC-22-1: 需 -tags test 激活 store_test_helpers.go）`
  - `AGENTS.md:161` 已追加 `> v5.23 SEC-22-1: \`go test\` 必须加 \`-tags test\`，否则 \`store_test_helpers.go\`（DBExecForTest/DBQueryRowForTest）不会编译，api 包测试会报 undefined。`
  - `CLAUDE.md:155` 仍为 `go test ./... -short            # Go 全量测试`（缺 `-tags test`）
  - `CLAUDE.md:160` 后未追加 SEC-22-1 说明段落
- **影响**：
  - 开发者照 `CLAUDE.md` 跑测试会因 `store_test_helpers.go` 未编译导致 `api` 包测试（`ai_plan_cleanup_test.go` / `ai_plan_async_test.go` 等使用 `DBExecForTest` / `DBQueryRowForTest`）报 `undefined: st.DBExecForTest` 编译失败。
  - `AGENTS.md` 与 `CLAUDE.md` 长期不一致侵蚀文档可信度，违反 `docs/superpowers/audit-checklist.md` §2「AGENTS-CLAUDE 版本号同步」惯例（本项目自 V111 起每次发版双文件同步）。
- **复现依据**：
  - 直接 diff `AGENTS.md:153-161` 与 `CLAUDE.md:153-160` 测试命令段。
  - 新克隆仓库执行 `go test ./... -short`（按 CLAUDE.md 命令，无 `-tags test`）→ `store` 包无 `DBExecForTest` / `DBQueryRowForTest`（因 `store_test_helpers.go` 的 `//go:build test` 不满足）→ `api` 包 `ai_plan_cleanup_test.go:52` 编译失败 `st.DBExecForTest undefined`。
- **修复建议**：
  - `CLAUDE.md:155` 改为：`go test -tags test ./... -short  # Go 全量测试（v5.23 SEC-22-1: 需 -tags test 激活 store_test_helpers.go）`
  - `CLAUDE.md:160` 后追加：`> v5.23 SEC-22-1: \`go test\` 必须加 \`-tags test\`，否则 \`store_test_helpers.go\`（DBExecForTest/DBQueryRowForTest）不会编译，api 包测试会报 undefined。`
  - 与 `AGENTS.md:155-161` 完全对齐。
- **验证方法**：
  - `grep -nE "go test" CLAUDE.md AGENTS.md` 双文件命令一致。
  - 新克隆仓库按 `CLAUDE.md` 测试命令执行 → 13 包全绿。
  - `grep -n "SEC-22-1" CLAUDE.md AGENTS.md` 双文件均有 SEC-22-1 说明。

### 3.2 V5.23-DOC-2（P1）— PERF-5-DOC-1 修订后 §4.1 仍引用 ~666x 和「最长 2s」

- **代码位置**：`e:\Qin\ai\new_docket_cut\docs\perf\abortcontroller-cpu-benchmark.md:122`（§4.1 结论段）+ `:112`（§3.4 实测限制，软不一致）
- **事实**：
  - v5.23 PERF-5-DOC-1 将 §2.3 对比表（行 66）「unmount 到完全清理时间」单元格从 `最长 2000ms` 修订为 `最长 2000ms + 50-200ms fetch 回调（≈ 2200ms）`，改善倍数从 `~666x` 改为 `~733x`。
  - §4.1 结论段（行 122）仍为：`v5.21 PERF-7 改造将 unmount 后的清理时间从「最长 2s」缩短到「< 3ms」，**改善 ~666x**。主要收益：` — 未同步修订。
  - §3.4 实测限制（行 112）`v5.20 setTimeout 最坏 2s 后才清理` 为定性描述，与 §2.3 修订后「2000ms + 50-200ms fetch 回调」存在软不一致（"2s" 未含 fetch 回调）。
- **影响**：
  - 同一文档 §2.3 与 §4.1 给出不同的改善倍数（`~733x` vs `~666x`）和不同的 v5.20 上限描述（`≈ 2200ms` vs `最长 2s`），**自相矛盾**。
  - PERF-5-DOC-1 的「内部一致性」目标（v5.22 性能维度报告 §2.2 登记：`NEW-5 文档 §2.1 vs §2.3 内部一致性`）只完成了 §2.1 ↔ §2.3 对齐，**未完成 §2.3 ↔ §4.1 对齐**。
  - 读者读 §4.1 结论时会困惑哪个数值准确，文档可信度受损。
- **复现依据**：`grep -nE "666x|733x|最长 2s|最长 2000" docs/perf/abortcontroller-cpu-benchmark.md` 输出：
  - 行 66：`| unmount 到完全清理时间 | 最长 2000ms + 50-200ms fetch 回调（≈ 2200ms） | < 3ms | **~733x** |`
  - 行 122：`v5.21 PERF-7 改造将 unmount 后的清理时间从「最长 2s」缩短到「< 3ms」，**改善 ~666x**。主要收益：`
- **修复建议**：
  - 行 122 改为：`v5.21 PERF-7 改造将 unmount 后的清理时间从「最长 2000ms + 50-200ms fetch 回调（≈ 2200ms）」缩短到「< 3ms」，**改善 ~733x**（2200/3 ≈ 733.33）。主要收益：` —— 与 §2.3 完全对齐。
  - 行 112 改为：`v5.21 AbortController 在 unmount 后立即清理，v5.20 setTimeout 最坏 2000ms + 50-200ms fetch 回调（≈ 2200ms）后才清理` —— 软一致性同步。
- **验证方法**：
  - `grep -nE "666x|733x" docs/perf/abortcontroller-cpu-benchmark.md` 应只剩 `~733x` 一种表述（§2.3 + §4.1 + §3.4 一致）。
  - `grep -nE "最长 2s|最长 2000" docs/perf/abortcontroller-cpu-benchmark.md` 应统一为 `最长 2000ms + 50-200ms fetch 回调（≈ 2200ms）` 或定性「2s 内」（事件队列槽位描述等非清理时间语境可保留）。

### 3.3 V5.23-DOC-3（P2）— CHANGELOG.md 缺 [v5.23] 条目（阶段 6 同步待办）

- **代码位置**：`e:\Qin\ai\new_docket_cut\CHANGELOG.md:5`
- **事实**：`CHANGELOG.md` 最新条目为 `## [v5.22] - 2026-07-21`（行 5），无 `## [v5.23]` 条目。
- **影响**：v5.23 改动（SEC-22-1 / P2-NEW-1 / P2-NEW-2 / PERF-TEST-1 / P2-TC-22-1 / P2-TC-22-2 / PERF-5-DOC-1 / V5.22-FLAKY-1 / AGENTS 测试命令更新）未在 CHANGELOG 留痕。
- **备注**：任务说明明确指出「v5.23 阶段 6 才同步，本阶段审核时可能缺失，登记为待办」，故本阶段缺失属预期。
- **修复建议**：v5.23 阶段 6 在 `CHANGELOG.md:5` 前追加 `## [v5.23] - <日期>` 段，列入：
  1. 8 项 P2 defer 闭合（SEC-22-1 / P2-NEW-1 / P2-NEW-2 / PERF-5-DOC-1 / PERF-TEST-1 / P2-TC-22-1 / P2-TC-22-2 / V5.22-FLAKY-1）
  2. AGENTS.md / CLAUDE.md 测试命令更新（`-tags test` + SEC-22-1 说明）
  3. PERF-5-DOC-1 文档修订（§2.3 改善倍数 ~666x → ~733x，§4.1 同步待修）
  4. V5.23-DOC-1 / V5.23-DOC-2 P1 修复
- **验证方法**：v5.23 tag 前 `grep -n "## \[v5.23\]" CHANGELOG.md` 命中。

### 3.4 V5.23-DOC-4（P2）— docs/superpowers/plans/README.md 缺 V55 v5.23 路线图条目（阶段 6 同步待办）

- **代码位置**：`e:\Qin\ai\new_docket_cut\docs\superpowers\plans\README.md:8`
- **事实**：路线图修订历史最新条目为 `V54 (2026-07-21): v5.22 ...`（行 8），无 V55 v5.23 条目。
- **影响**：v5.23 改动未在路线图留痕。
- **备注**：任务说明明确指出「v5.23 阶段 6 才同步，本阶段审核时可能缺失，登记为待办」，故本阶段缺失属预期。
- **修复建议**：v5.23 阶段 6 在 `README.md:8` 前追加：

  ```text
  - V55 (2026-07-21): **v5.23** v5.22 8 项 P2 defer 闭合 + AGENTS/CLAUDE 测试命令更新 + PERF-5-DOC-1 文档修订：
    (1) SEC-22-1 DBExecForTest/DBQueryRowForTest 移至 store_test_helpers.go + //go:build test build tag；
    (2) P2-NEW-1 CleanupOldAIPlans 边界场景查 COUNT 确认 remaining > 0 才打 WARN；
    (3) P2-NEW-2 runAIPlanGeneration panic 路径 UpdateAIPlanResult 错误处理与正常路径一致；
    (4) PERF-5-DOC-1 abortcontroller-cpu-benchmark.md §2.3 对比表 v5.20 上限从「最长 2000ms」修订为「最长 2000ms + 50-200ms fetch 回调（≈ 2200ms）」，改善倍数 ~666x → ~733x；
    (5) PERF-TEST-1 ai_plan_cleanup_test.go 改 multi-row INSERT 加速预置；
    (6) P2-TC-22-1 TestPanicPathLastErrorTruncationBoundary500 边界 = 500 截断测试；
    (7) P2-TC-22-2 EditorPage.test.tsx TC-5 fake timer 反向断言；
    (8) V5.22-FLAKY-1 vite.config.ts singleFork=true 禁用文件级并发修复 flaky。
    AGENTS.md / CLAUDE.md 测试命令更新为 `go test -tags test ./... -short` + SEC-22-1 说明。
    CHANGELOG `[v5.23]`；AGENTS/CLAUDE V116；路线图 V55；sw.js CACHE_NAME v5.22→v5.23-pwa-（阶段 6 同步）。
  ```

- **验证方法**：v5.23 tag 前 `grep -nE "V55.*v5\.23" docs/superpowers/plans/README.md` 命中。

### 3.5 V5.23-DOC-5（P2）— web/public/sw.js CACHE_NAME 未升级为 v5.23（阶段 6 同步待办）

- **代码位置**：`e:\Qin\ai\new_docket_cut\web\public\sw.js:14` + `e:\Qin\ai\new_docket_cut\web\src\pwa.test.ts:108`
- **事实**：
  - `sw.js:14` 仍为 `const CACHE_NAME = 'v5.22-pwa-20260721';`，未升级为 `v5.23-pwa-`。
  - `pwa.test.ts:108` `allowedPrefixes` 数组首位仍为 `"v5.22-pwa-"`，未追加 `"v5.23-pwa-"`。
- **影响**：
  - v5.23 tag 发布后 Service Worker 不会触发 activate 清理旧 v5.22 缓存，旧 SW 缓存的 JS 可能调用新后端 API 失败。
  - 本阶段 v5.23 后端无新端点，影响有限；但 v5.23 改动了 `internal/store/store.go` / `internal/api/api.go`，对应前端调用语义未变，理论影响为零。
- **备注**：任务说明明确指出「v5.23 阶段 6 才同步，本阶段审核时可能缺失，登记为待办」，故本阶段未升级属预期。
- **修复建议**：v5.23 阶段 6 同步：
  - `sw.js:14` 改为 `const CACHE_NAME = 'v5.23-pwa-20260721';`
  - `sw.js:11-13` 注释段从 `v5.22` 更新为 `v5.23`（如有版本提及）
  - `pwa.test.ts:108` `allowedPrefixes` 数组首位追加 `"v5.23-pwa-"`
- **验证方法**：
  - `grep -n "v5\.23-pwa-" web/public/sw.js web/src/pwa.test.ts` 双文件均命中。
  - `cd web && npx vitest run` PWA 测试全绿。

### 3.6 V5.23-DOC-6（P2）— AGENTS.md / CLAUDE.md 缺 V116 v5.23 修订历史条目（阶段 6 同步待办）

- **代码位置**：`e:\Qin\ai\new_docket_cut\AGENTS.md:94`（V115 是最新条目）+ `e:\Qin\ai\new_docket_cut\CLAUDE.md:110`（V115 是最新条目）
- **事实**：
  - `AGENTS.md` 修订历史最新条目为 `V115 (2026-07-21): v5.22 ...`（行 94），无 V116 v5.23 条目。
  - `CLAUDE.md` 修订历史最新条目为 `V115 (2026-07-21): v5.22 ...`（行 110），无 V116 v5.23 条目。
  - 注：本阶段 AGENTS.md 行 153-161 已就地更新测试命令 + SEC-22-1 说明，但修订历史未追加 V116 条目记录此变更。
- **影响**：v5.23 改动未在 AGENTS/CLAUDE 修订历史留痕，违反 V111 起每次发版双文件同步的惯例。
- **备注**：与 V5.23-DOC-3 / V5.23-DOC-4 同理，v5.23 阶段 6 才同步。
- **修复建议**：v5.23 阶段 6 在 `AGENTS.md:94` 前 + `CLAUDE.md:110` 前追加 `- V116 (2026-07-21): v5.23 ...` 条目，内容引用 V5.23-DOC-4 修复建议中的 V55 路线图条目正文。
- **验证方法**：v5.23 tag 前 `grep -nE "V116.*v5\.23" AGENTS.md CLAUDE.md` 双文件均命中。

### 3.7 V5.23-DOC-7（P2）— V5.22-V113-1 P2 遗留项未在 v5.23 处理

- **代码位置**：`e:\Qin\ai\new_docket_cut\AGENTS.md:92`（V113 条目）+ `e:\Qin\ai\new_docket_cut\docs\review-v5.22-adversarial-docs-ui-drift.md:16`
- **事实**：
  - v5.22 文档/UI 一致性维度报告登记 `V5.22-V113-1` P2：「V113 描述 commit 归属歧义：`70bc2db` 实为 V112 主提交，V113 描述中列出容易让人误解为 V113 包含该 commit」。
  - v5.22 主报告 §7.1「v5.23 待办（8 项 P2 defer）」清单**未包含** V5.22-V113-1（清单为 SEC-22-1 / P2-NEW-1 / P2-NEW-2 / PERF-5-DOC-1 / PERF-TEST-1 / P2-TC-22-1 / P2-TC-22-2 / V5.22-FLAKY-1）。
  - v5.23 改动文件清单（9 项）也未涉及 V5.22-V113-1 修复。
  - `AGENTS.md:92` V113 条目末尾仍含 `两次 commit：\`70bc2db\` v5.21 主提交（32 文件）+ \`5af9214\` v5.21 测试缺口补齐（4 文件）+ 本轮清理 commit` —— 措辞仍有歧义（"两次 commit" 但列出 3 个 commit，且 `70bc2db` 实为 V112 主提交非 V113）。
- **影响**：
  - V5.22-V113-1 P2 处于「已登记但未正式 defer 到 v5.23、也未就地修复」的悬置状态。
  - V113 条目措辞继续误导读者将 `70bc2db` 归属到 V113。
- **修复建议**：
  - 选项 A（推荐，< 2 行修订）：`AGENTS.md:92` V113 条目末尾 `两次 commit：\`70bc2db\` v5.21 主提交（32 文件）+ \`5af9214\` v5.21 测试缺口补齐（4 文件）+ 本轮清理 commit` 改为 `本轮 V113 清理 commit（V112 主提交 \`70bc2db\` 32 文件 + V113 测试缺口补齐 \`5af9214\` 4 文件已在上文 V112/V113 各自条目中记录，此处不重复）`。
  - 选项 B：登记为 v5.24 待办，文档化「V5.22-V113-1 P2 未在 v5.23 8 项 defer 清单内闭合，转移至 v5.24」。
- **验证方法**：`grep -nE "70bc2db.*v5\.21 主提交" AGENTS.md` 不再返回 V113 条目内的归属歧义表述。

---

## 4. v5.23 改动与文档/UI 一致性 checklist 交叉验证

| Checklist 项 | 验证对象 | 结果 |
|--------------|---------|------|
| CHANGELOG 与实际改动对齐 | `CHANGELOG.md` 是否有 `[v5.23]` 条目 | ❌ 缺失（V5.23-DOC-3 P2，阶段 6 同步） |
| AGENTS-CLAUDE 版本号同步 | `AGENTS.md` / `CLAUDE.md` 是否有 V116 条目 | ❌ 缺失（V5.23-DOC-6 P2，阶段 6 同步） |
| AGENTS-CLAUDE 测试命令同步 | `AGENTS.md:155` vs `CLAUDE.md:155` `go test` 命令 | ❌ 不一致（V5.23-DOC-1 P1） |
| 路线图版本号同步 | `docs/superpowers/plans/README.md` 是否有 V55 条目 | ❌ 缺失（V5.23-DOC-4 P2，阶段 6 同步） |
| PWA sw.js CACHE_NAME 同步 | `web/public/sw.js:14` `CACHE_NAME` 是否为 `v5.23-pwa-` | ❌ 仍为 `v5.22-pwa-20260721`（V5.23-DOC-5 P2，阶段 6 同步） |
| PWA pwa.test.ts allowedPrefixes 同步 | `web/src/pwa.test.ts:108` 是否含 `v5.23-pwa-` | ❌ 未追加（V5.23-DOC-5 P2，阶段 6 同步） |
| 文档内部跨章节一致性 | `docs/perf/abortcontroller-cpu-benchmark.md` §2.3 vs §4.1 | ❌ 不一致（V5.23-DOC-2 P1） |
| 文档间交叉引用有效 | `docs/perf/abortcontroller-cpu-benchmark.md` §6 引用 `EditorPage.tsx#L91-L92` 等行号 | ✅ v5.22 已验证，v5.23 未改动 `EditorPage.tsx` 行号 |
| UI 文案与测试断言一致 | `EditorPage.tsx:1999` "生成中..." vs `EditorPage.test.tsx:815` `getByText("生成中...")` | ✅ 一致 |
| AGENTS SEC-22-1 说明清晰 | `AGENTS.md:155,161` SEC-22-1 双重说明 | ✅ 清晰 |
| store_test_helpers.go 注释准确 | `store_test_helpers.go:1-6` build tag 说明 | ✅ 准确 |
| v5.22 V5.22-V113-1 P2 遗留处理 | `AGENTS.md:92` V113 commit 归属措辞 | ❌ 未处理（V5.23-DOC-7 P2） |

---

## 5. 不在审核范围

- **代码正确性 / 安全 / 性能 / 测试覆盖维度**：由其他 4 份分维度对抗审核报告覆盖（`docs/review-v5.23-adversarial-correctness.md` / `-security.md` / `-performance.md` / `-test-coverage.md`）。
- **v5.22 已闭合项重新审核**：v5.22 主报告 §6 非目标明确「不重新审核 v5.20/v5.21 已闭合 P0/P1 项」，v5.23 沿用此非目标。
- **V5.22-FLAKY-1 singleFork 性能影响**：v5.23 性能维度报告覆盖（`web/vite.config.ts` 串行 vs 并行性能权衡）。
- **resume / 动态超时 / 仅失败筛选 / L-11 APK 真机构建**：v5.22 非目标延续。
- **历史 CHANGELOG / AGENTS / CLAUDE / review 报告中 `~666x` 引用回溯修改**：历史记录不应回溯修改，本次审核仅要求当前活跃文档 `abortcontroller-cpu-benchmark.md` 内部一致。

---

## 6. 结论

### 6.1 总体评估

v5.23 改动 9 个文件中：

- **7 个文件文档/UI 一致性 ✅**：`store.go` / `api.go` / `store_test_helpers.go` / `ai_plan_cleanup_test.go` / `ai_plan_async_test.go` / `EditorPage.test.tsx` / `vite.config.ts` 代码 + 注释 + 测试三位一体，UI 文案与测试断言一致。
- **1 个文件修订不完整 ⚠️**：`docs/perf/abortcontroller-cpu-benchmark.md` §2.3 修订正确但 §4.1 漏改（V5.23-DOC-2 P1）。
- **1 个文件修订不完整 ⚠️**：`AGENTS.md` 测试命令更新正确但 `CLAUDE.md` 漏改（V5.23-DOC-1 P1）。
- **5 项文档同步待办 🟡**：CHANGELOG / 路线图 / PWA / AGENTS-CLAUDE V116 / V5.22-V113-1 遗留 P2 未在 v5.23 处理（前 4 项阶段 6 同步，最后一项建议补登 v5.24 或就地 < 2 行修订）。

### 6.2 P0 / P1 / P2 计数

- **P0：0 项**
- **P1：2 项**（V5.23-DOC-1 CLAUDE.md 测试命令未同步 / V5.23-DOC-2 abortcontroller-cpu-benchmark.md §4.1 漏改）
- **P2：5 项**（V5.23-DOC-3 CHANGELOG 缺 [v5.23] / V5.23-DOC-4 路线图缺 V55 / V5.23-DOC-5 PWA 未升级 v5.23 / V5.23-DOC-6 AGENTS-CLAUDE 缺 V116 / V5.23-DOC-7 V5.22-V113-1 P2 遗留）

### 6.3 v5.23 tag 前必须修复

- **V5.23-DOC-1（P1）**：`CLAUDE.md:155-160` 测试命令同步 SEC-22-1 `-tags test` 改动 + 追加 SEC-22-1 说明段落（< 5 行）。
- **V5.23-DOC-2（P1）**：`docs/perf/abortcontroller-cpu-benchmark.md:122` §4.1 改善倍数 `~666x` → `~733x` + v5.20 上限「最长 2s」→「最长 2000ms + 50-200ms fetch 回调（≈ 2200ms）」（< 3 行）；§3.4 行 112 软一致性同步（< 1 行）。

### 6.4 v5.23 阶段 6 同步待办（4 项 P2）

- **V5.23-DOC-3**：`CHANGELOG.md` 追加 `[v5.23]` 段。
- **V5.23-DOC-4**：`docs/superpowers/plans/README.md` 追加 V55 v5.23 路线图条目。
- **V5.23-DOC-5**：`web/public/sw.js` `CACHE_NAME` 升级 `v5.22-pwa-` → `v5.23-pwa-` + `web/src/pwa.test.ts` `allowedPrefixes` 追加 `v5.23-pwa-`。
- **V5.23-DOC-6**：`AGENTS.md` / `CLAUDE.md` 追加 V116 v5.23 修订历史条目。

### 6.5 v5.22 遗留 P2 处理建议

- **V5.23-DOC-7**：V5.22-V113-1（V113 commit 归属歧义）建议 v5.23 阶段 6 一并就地修复（< 2 行 `AGENTS.md:92` 措辞修订），或正式登记 v5.24 待办。

---

**审核人**：codex-engineering-workflows code-review-bugfix

**审核时间**：2026-07-21
