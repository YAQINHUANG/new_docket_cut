# v5.24 对抗审核报告 — 文档/UI 一致性维度

- **报告版本**：v1
- **审核时间**：2026-07-21
- **审核范围**：v5.24 阶段 1-2 改动文件（11 项：`internal/api/ai_plan_shutdown_test.go` / `internal/api/ai_plan_async_test.go` / `internal/api/ai_plan_cleanup_test.go` / `internal/api/api.go` 行 5960-6050 / `web/src/EditorPage.test.tsx` 行 782-791 / `CHANGELOG.md` 顶部 / `web/vite.config.ts` 行 12-22 / `docs/perf/vitest-singlefork-benchmark.md` / `web/package.json` / `AGENTS.md` 行 154-165 / `scripts/verify_no_test_helpers_in_prod.sh`）+ 待同步文档清单（`CHANGELOG.md` `[v5.24]` / `AGENTS.md` V117 / `CLAUDE.md` V117 / `docs/superpowers/plans/README.md` V56 / `web/public/sw.js` CACHE_NAME v5.24 / `web/src/pwa.test.ts` allowedPrefixes 追加 v5.24-pwa-）
- **审核维度**：文档/UI 一致性（参照 `docs/superpowers/audit-checklist.md` §2.5 文档/UI 一致性 checklist）
- **审核方法**：逐文件对照注释/文案/行号/字符数/数学计算/命令同步/版本号同步；交叉验证文档间引用一致性；历史遗留问题与本次引入问题分级隔离
- **审核人**：codex-engineering-workflows code-review-bugfix 子代理
- **结果汇总**：**0 P0 / 0 P1 / 7 P2 + 1 既有基线问题**

---

## §1 概述

本轮对 v5.24 阶段 1-2 改动的 11 个文件做文档/UI 一致性维度对抗审核。v5.24 处于 code-review-bugfix 工作流阶段 1-2（RED → GREEN），阶段 6 文档同步尚未执行，故 CHANGELOG `[v5.24]` / AGENTS-CLAUDE V117 / 路线图 V56 / PWA sw.js CACHE_NAME v5.24 / pwa.test.ts allowedPrefixes v5.24-pwa- 等文档同步项均预期缺失，登记为 P2 阶段 6 闭环，不阻塞 v5.24 发布。

### 1.1 任务摘要中 P1 评估的修正

任务交接摘要曾登记「P1: CLAUDE.md 测试命令未同步 `npm run test:stress` 和 `bash scripts/verify_no_test_helpers_in_prod.sh`（与 v5.23 V5.23-DOC-1 同类问题再次发生）」。本轮审核实际核查 `CLAUDE.md` 行 154-165 后发现：

- `CLAUDE.md:160` **已包含** `cd web && npm run test:stress   # v5.24 P2-TC-COV-8: flaky 回归验证（EditorPage.test.tsx 跑 10 次）` 命令行 ✅
- `CLAUDE.md:164` **已包含** `> v5.24 P2-TC-COV-8: 排查 EditorPage.test.tsx flaky 时跑 \`npm run test:stress\`，10/10 全绿视为通过；若出现失败需定位 flaky 根因。` 注释 ✅
- `CLAUDE.md:165` **已包含** `> v5.24 P2-TC-COV-3: 验证 SEC-22-1 生产二进制不含 test helpers，跑 \`bash scripts/verify_no_test_helpers_in_prod.sh\`，期望 exit 0；删除 \`//go:build test\` 行后应 exit 1.` 注释 ✅

与 `AGENTS.md:154-165` 对照，**两文件测试命令段完全一致**，未发生 v5.23 V5.23-DOC-1 同类问题。任务摘要中的 P1 评估**误判**，本轮不登记 P1。

### 1.2 v5.24 阶段 1-2 改动整体文档/UI 一致性评价

- **8 个文件文档/UI 一致性 ✅**：`api.go` / `ai_plan_async_test.go` / `ai_plan_cleanup_test.go` / `EditorPage.test.tsx` / `vite.config.ts` / `vitest-singlefork-benchmark.md` / `AGENTS.md` / `CLAUDE.md` 注释、命令、文案、数学计算与代码行为一致。
- **2 个文件注释行号引用有偏差 ⚠️**：`ai_plan_shutdown_test.go` 行 280 + 行 371 注释引用 `api.go:6029-6034` / `api.go:6031` 与实际 `api.go:6031-6034` / `api.go:6045` 行号偏差，登记 P2-DOC-5 / P2-DOC-6。
- **1 个文件 benchmark 数据软不一致 ⚠️**：`vitest-singlefork-benchmark.md` §2.3 时间分解合计 101.41s vs 总耗时 108.11s，差 6.7s 未在表中列出，登记 P2-DOC-7。
- **5 项文档同步待办 🟡**：CHANGELOG `[v5.24]` / AGENTS-CLAUDE V117 / 路线图 V56 / PWA sw.js CACHE_NAME v5.24 / pwa.test.ts allowedPrefixes v5.24-pwa-（阶段 6 同步）。
- **1 项既有基线问题 🟡**：`docs/perf/abortcontroller-cpu-benchmark.md` §3.4 行 111 软不一致（v5.23 V5.23-DOC-2 修订时漏改，非 v5.24 引入）。

---

## §2 审核范围

### 2.1 v5.24 阶段 1-2 改动文件清单（11 项）

| # | 文件 | 关键改动 |
|---|------|---------|
| 1 | `internal/api/ai_plan_shutdown_test.go` | 新增 `TestMarshalFailureWritesFailedStatus` 测试 + `math` import（验证 P2-CORR-2 修复：marshal 失败路径写入 status='failed'） |
| 2 | `internal/api/ai_plan_async_test.go` | P2-TC-COV-5（529→514 强断言）+ P2-TC-COV-9（全等断言）+ P2-TC-COV-2（新增 `TestPanicPathUpdateAIPlanResultErrorLogged` 测试 uerr 分支）+ `log` import |
| 3 | `internal/api/ai_plan_cleanup_test.go` | P2-TC-COV-6（新增 `TestSeedFailedAIPlansForTestBoundary` 边界测试）+ P2-TC-COV-7（日志强断言） |
| 4 | `internal/api/api.go` 行 5960-6050 | P2-SEC-1（panic 日志截断 500 字符 + "...(truncated)" 后缀）+ P2-CORR-2（marshal 失败分支补 shutdownCtx 检查） |
| 5 | `web/src/EditorPage.test.tsx` 行 782-791 | P2-TC-COV-10 注释（poll 间隔耦合说明） |
| 6 | `CHANGELOG.md` 顶部 | P2-DOC-2 注释（HTML 注释块说明测试命令变更） |
| 7 | `web/vite.config.ts` 行 12-22 | PERF-P2-4 实测基准数据注释 |
| 8 | `docs/perf/vitest-singlefork-benchmark.md` | 新增 benchmark 文档（v5.24 实测数据） |
| 9 | `web/package.json` | 新增 `test:stress` 脚本 |
| 10 | `AGENTS.md` 行 154-165 | test:stress + verify_no_test_helpers_in_prod.sh 集成 |
| 11 | `scripts/verify_no_test_helpers_in_prod.sh` | 新增 SEC-22-1 验证脚本 |

### 2.2 待同步文档清单（阶段 6 闭环）

- `CHANGELOG.md` `[v5.24]` 条目
- `AGENTS.md` V117 修订历史条目
- `CLAUDE.md` V117 修订历史条目
- `docs/superpowers/plans/README.md` V56 v5.24 路线图条目
- `web/public/sw.js` `CACHE_NAME` 升级 v5.23-pwa- → v5.24-pwa-
- `web/src/pwa.test.ts` `allowedPrefixes` 追加 `v5.24-pwa-`

### 2.3 审核方法

参照 `docs/superpowers/audit-checklist.md` §2.5 文档/UI 一致性 checklist，重点审核：

- 注释与代码一致性（字符数、计算、断言文案、行号引用）
- 文档与实际行为一致性（命令、配置、API）
- AGENTS.md / CLAUDE.md / CHANGELOG.md / 路线图 同步
- PWA CACHE_NAME 版本同步
- UI 文案与测试断言一致
- 文档内部跨章节一致性
- 文档间交叉引用有效

---

## §3 审核发现汇总

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| P2-DOC-1 | P2 | 🟡 阶段 6 同步（登记待办） | `CHANGELOG.md` 缺 `[v5.24]` 条目 |
| P2-DOC-2 | P2 | 🟡 阶段 6 同步（登记待办） | `AGENTS.md` / `CLAUDE.md` 缺 V117 v5.24 修订历史条目 |
| P2-DOC-3 | P2 | 🟡 阶段 6 同步（登记待办） | `docs/superpowers/plans/README.md` 缺 V56 v5.24 路线图条目 |
| P2-DOC-4 | P2 | 🟡 阶段 6 同步（登记待办） | `web/public/sw.js` `CACHE_NAME` 未升级 v5.24 + `web/src/pwa.test.ts` `allowedPrefixes` 未追加 `v5.24-pwa-` |
| P2-DOC-5 | P2 | 🟡 建议修复 | `ai_plan_shutdown_test.go:280` 注释「api.go:6029-6034」与实际 `api.go:6031-6034` 行号轻微偏差 |
| P2-DOC-6 | P2 | 🟡 建议修复 | `ai_plan_shutdown_test.go:371` 注释「与 api.go:6031 一致」引用错误，实际 "marshal plan output: " 前缀在 `api.go:6045` |
| P2-DOC-7 | P2 | 🟡 建议修复 | `docs/perf/vitest-singlefork-benchmark.md` §2.3 时间分解合计 101.41s vs §2.2 总耗时 108.11s，差 6.7s 未在表中列出 |
| 既有基线-1 | P2 | 🟡 v5.23 遗留未处理 | `docs/perf/abortcontroller-cpu-benchmark.md` §3.4 行 111「v5.20 setTimeout 最坏 2s 后才清理」软不一致（v5.23 V5.23-DOC-2 修订 §2.3 + §4.1 时漏改） |

---

## §4 P0/P1/P2 问题详情

### 4.1 P2-DOC-1（P2）— CHANGELOG.md 缺 [v5.24] 条目（阶段 6 同步待办）

- **代码位置**：`e:\Qin\ai\new_docket_cut\CHANGELOG.md:10`
- **事实**：
  - `CHANGELOG.md:10` 最新条目为 `## [v5.23] - 2026-07-21`，无 `## [v5.24]` 条目。
  - v5.24 阶段 1-2 已完成的改动（P2-SEC-1 panic 日志截断 / P2-CORR-2 marshal 失败 shutdownCtx 检查 / P2-TC-COV-2/5/6/7/9/10 测试补全 / PERF-P2-4 vite.config.ts 实测基准注释 / vitest-singlefork-benchmark.md 新增 / test:stress 脚本 + verify_no_test_helpers_in_prod.sh）未在 CHANGELOG 留痕。
- **影响**：v5.24 改动未在 CHANGELOG 留痕，违反 Keep a Changelog 「每次发布追加条目」惯例。
- **备注**：任务说明明确指出「v5.24 阶段 6 才同步，本阶段审核时缺失属预期」，故本阶段缺失属预期，登记为 P2 不阻塞 v5.24 发布。
- **修复建议**：v5.24 阶段 6 在 `CHANGELOG.md:10` 前追加 `## [v5.24] - 2026-07-21` 段，列入：
  1. v5.23 ~18 项 P2 defer 闭合（P2-SEC-1 / P2-CORR-2 / P2-TC-COV-2/5/6/7/9/10 等）
  2. PERF-P2-4 `vite.config.ts` 实测基准注释 + `docs/perf/vitest-singlefork-benchmark.md` 新增
  3. AGENTS.md / CLAUDE.md 测试命令同步 `test:stress` + `verify_no_test_helpers_in_prod.sh`
  4. `web/package.json` 新增 `test:stress` 脚本
  5. `scripts/verify_no_test_helpers_in_prod.sh` 新增 SEC-22-1 验证脚本
- **验证方法**：v5.24 阶段 6 完成后 `grep -n "## \[v5.24\]" CHANGELOG.md` 命中。

### 4.2 P2-DOC-2（P2）— AGENTS.md / CLAUDE.md 缺 V117 修订历史条目（阶段 6 同步待办）

- **代码位置**：`e:\Qin\ai\new_docket_cut\AGENTS.md:94`（V116 是最新条目）+ `e:\Qin\ai\new_docket_cut\CLAUDE.md:111`（V116 是最新条目）
- **事实**：
  - `AGENTS.md` 修订历史最新条目为 `V116 (2026-07-21): v5.23 ...`（行 94），无 V117 v5.24 条目。
  - `CLAUDE.md` 修订历史最新条目为 `V116 (2026-07-21): v5.23 ...`（行 111），无 V117 v5.24 条目。
  - 注：本阶段 AGENTS.md 行 154-165 + CLAUDE.md 行 154-165 已就地更新测试命令 + test:stress + verify_no_test_helpers_in_prod.sh 说明，但修订历史未追加 V117 条目记录此变更。
- **影响**：v5.24 改动未在 AGENTS/CLAUDE 修订历史留痕，违反 V111 起每次发版双文件同步的惯例。
- **备注**：与 P2-DOC-1 / P2-DOC-3 同理，v5.24 阶段 6 才同步。
- **修复建议**：v5.24 阶段 6 在 `AGENTS.md:94` 前 + `CLAUDE.md:111` 前追加 `- V117 (2026-07-21): v5.24 ...` 条目，内容引用 v5.24 改动清单（P2-SEC-1 / P2-CORR-2 / P2-TC-COV-2/5/6/7/9/10 / PERF-P2-4 / vitest-singlefork-benchmark.md / test:stress + verify_no_test_helpers_in_prod.sh）。
- **验证方法**：v5.24 阶段 6 完成后 `grep -nE "V117.*v5\.24" AGENTS.md CLAUDE.md` 双文件均命中。

### 4.3 P2-DOC-3（P2）— docs/superpowers/plans/README.md 缺 V56 v5.24 路线图条目（阶段 6 同步待办）

- **代码位置**：`e:\Qin\ai\new_docket_cut\docs\superpowers\plans\README.md:8`
- **事实**：路线图修订历史最新条目为 `V55 (2026-07-21): v5.23 ...`（行 8），无 V56 v5.24 条目。
- **影响**：v5.24 改动未在路线图留痕。
- **备注**：任务说明明确指出「v5.24 阶段 6 才同步」，故本阶段缺失属预期。
- **修复建议**：v5.24 阶段 6 在 `README.md:8` 前追加 `- V56 (2026-07-21): v5.24 ...` 条目，内容引用 v5.24 改动清单。
- **验证方法**：v5.24 阶段 6 完成后 `grep -nE "V56.*v5\.24" docs/superpowers/plans/README.md` 命中。

### 4.4 P2-DOC-4（P2）— PWA sw.js CACHE_NAME 未升级 v5.24（阶段 6 同步待办）

- **代码位置**：`e:\Qin\ai\new_docket_cut\web\public\sw.js:14` + `e:\Qin\ai\new_docket_cut\web\src\pwa.test.ts:108`
- **事实**：
  - `sw.js:14` 仍为 `const CACHE_NAME = 'v5.23-pwa-20260721';`，未升级为 `v5.24-pwa-`。
  - `pwa.test.ts:108` `allowedPrefixes` 数组首位仍为 `"v5.23-pwa-"`，未追加 `"v5.24-pwa-"`。
- **影响**：
  - v5.24 tag 发布后 Service Worker 不会触发 activate 清理旧 v5.23 缓存，旧 SW 缓存的 JS 可能调用新后端 API 失败。
  - 本阶段 v5.24 后端改动（api.go panic 截断 + marshal shutdownCtx 检查）对应前端调用语义未变（status 字段 / last_error 字段语义未变），理论影响为零。
- **备注**：任务说明明确指出「v5.24 阶段 6 才同步」，故本阶段未升级属预期。
- **修复建议**：v5.24 阶段 6 同步：
  - `sw.js:14` 改为 `const CACHE_NAME = 'v5.24-pwa-20260721';`
  - `sw.js:11-13` 注释段从 `v5.23` 更新为 `v5.24`（如有版本提及）
  - `pwa.test.ts:108` `allowedPrefixes` 数组首位追加 `"v5.24-pwa-"`
- **验证方法**：
  - `grep -n "v5\.24-pwa-" web/public/sw.js web/src/pwa.test.ts` 双文件均命中。
  - `cd web && npx vitest run` PWA 测试全绿。

### 4.5 P2-DOC-5（P2）— ai_plan_shutdown_test.go:280 注释行号轻微偏差

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_shutdown_test.go:280`
- **事实**：
  - 行 280 注释：`// TestMarshalFailureWritesFailedStatus v5.24 P2-CORR-2 正向测试：`
  - 行 280 注释续行：`// 验证 marshal 失败路径（api.go:6029-6034）在 shutdownCtx 未取消时正确写入 status='failed'。`
  - 实际 `api.go`：
    - 行 6029-6030 是 success-path shutdownCtx 检查的注释说明
    - 行 6031-6034 是 success-path shutdownCtx 检查代码
    - 行 6036-6037 是 `planBytes, merr := json.Marshal(output)` + `if merr != nil {`
    - 行 6038-6044 是 P2-CORR-2 新增的 marshal 失败路径 shutdownCtx 检查
    - 行 6045-6047 是 `UpdateAIPlanResult(planID, "", "failed", "marshal plan output: "+merr.Error())` 调用
  - 注释引用 `api.go:6029-6034` 实际指向 success-path shutdownCtx 检查（6031-6034）+ 注释段（6029-6030），与「marshal 失败路径」描述不完全对应——marshal 失败路径实际在 6036-6048。
- **影响**：
  - 注释行号偏差 2-15 行，开发者按行号查找「marshal 失败路径」时会指向 success-path 检查段，造成短暂困惑。
  - 不影响测试逻辑正确性（测试通过即可），仅注释行号引用瑕疵。
- **复现依据**：直接 Read `api.go` 行 6029-6048 + `ai_plan_shutdown_test.go:280`。
- **修复建议**：行 280 注释续行改为 `// 验证 marshal 失败路径（api.go:6036-6048）在 shutdownCtx 未取消时正确写入 status='failed'。` —— 精确指向 marshal 失败分支。
- **验证方法**：`grep -n "api.go:60" internal/api/ai_plan_shutdown_test.go` 输出行号引用与 `api.go` 实际 marshal 失败路径行号一致。

### 4.6 P2-DOC-6（P2）— ai_plan_shutdown_test.go:371 注释行号引用错误

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_shutdown_test.go:371`
- **事实**：
  - 行 371 注释：`// 核心断言 2：last_error 应含 "marshal plan output" 前缀（与 api.go:6031 一致）`
  - 实际 `api.go`：
    - 行 6031 是 success-path shutdownCtx 检查代码 `if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {`
    - 行 6045 是 marshal 失败路径的 `UpdateAIPlanResult(planID, "", "failed", "marshal plan output: "+merr.Error())` 调用，即 "marshal plan output: " 前缀的实际写入位置
  - 注释「与 api.go:6031 一质」指向了 success-path shutdownCtx 检查行，而非 marshal 失败路径的前缀写入行，**行号引用错误**。
- **影响**：
  - 开发者按行号查找 "marshal plan output" 前缀写入位置时会被误导到 success-path shutdownCtx 检查，造成困惑。
  - 不影响测试逻辑正确性（测试通过即可），仅注释行号引用错误。
- **复现依据**：直接 Read `api.go` 行 6031 + 行 6045 + `ai_plan_shutdown_test.go:371`。
- **修复建议**：行 371 注释改为 `// 核心断言 2：last_error 应含 "marshal plan output" 前缀（与 api.go:6045 一致）` —— 精确指向 `UpdateAIPlanResult` 调用行。
- **验证方法**：`grep -n "marshal plan output" internal/api/api.go` 命中行号（应为 6045）与 `ai_plan_shutdown_test.go:371` 注释引用行号一致。

### 4.7 P2-DOC-7（P2）— vitest-singlefork-benchmark.md §2.3 时间分解合计不一致

- **代码位置**：`e:\Qin\ai\new_docket_cut\docs\perf\vitest-singlefork-benchmark.md:42-49`
- **事实**：
  - §2.2 实测结果（行 37）：`Duration 108.11s (transform 1.75s, setup 5.29s, import 5.48s, tests 31.06s, environment 57.83s)`
  - §2.3 时间分解表（行 42-49）列出 5 项：
    - transform: 1.75s (1.6%)
    - setup: 5.29s (4.9%)
    - import: 5.48s (5.1%)
    - tests: 31.06s (28.7%)
    - environment: 57.83s (53.5%)
    - **总计**: 108.11s (100%)
  - 实际合计：1.75 + 5.29 + 5.48 + 31.06 + 57.83 = **101.41s**
  - 与总计 108.11s 差 **6.7s（6.2%）**，未在表中列出。
- **影响**：
  - §2.3 时间分解表内部不一致：5 项分项合计 ≠ 总计，读者可能困惑差额 6.7s 来自何处。
  - 可能的差额来源：Vitest 未分解的 reporter 输出 / 文件加载间隙 / 其他未分类开销。文档未明确说明。
- **复现依据**：直接 Read `vitest-singlefork-benchmark.md` 行 37 + 行 42-49，手动核算合计。
- **修复建议**：在 §2.3 表格末尾追加一行 `| 其他（reporter/调度等未分类） | 6.70s | 6.2% | 未在 Vitest 输出中分解 |`，或在 §2.3 下方加注「Vitest Duration 108.11s 是墙钟时间，5 项分项合计 101.41s 为 Vitest 输出的已分解部分，差额 6.7s 为未分类开销（reporter 输出、文件加载间隙等）」。
- **验证方法**：`grep -nE "108\.11|101\.41|6\.70" docs/perf/vitest-singlefork-benchmark.md` 应同时命中或在注脚中说明差额来源。

### 4.8 既有基线问题

#### 4.8.1 既有基线-1（P2）— abortcontroller-cpu-benchmark.md §3.4 软不一致（v5.23 遗留）

- **代码位置**：`e:\Qin\ai\new_docket_cut\docs\perf\abortcontroller-cpu-benchmark.md:111`
- **事实**：
  - v5.23 V5.23-DOC-2 修订了 §2.3（行 66）+ §4.1（行 122）的改善倍数 `~666x` → `~733x` + v5.20 上限「最长 2s」→「最长 2000ms + 50-200ms fetch 回调（≈ 2200ms）」。
  - §3.4 实测限制（行 111-112）仍为：
    - 行 111：`- **定性结论明确**：v5.21 AbortController 在 unmount 后立即清理，v5.20 setTimeout 最坏 2s 后才清理`
  - 与 §2.3 + §4.1 修订后的「2000ms + 50-200ms fetch 回调（≈ 2200ms）」表述软不一致（"2s" 是 2000ms 的口语化简称，未含 fetch 回调部分）。
- **影响**：
  - 同一文档 §2.3 / §4.1 vs §3.4 给出不同的 v5.20 上限描述（`≈ 2200ms` vs `2s`），软不一致。
  - 不影响文档结论（定性描述「v5.20 比 v5.21 慢」仍成立），仅表述口径不统一。
- **备注**：本问题非 v5.24 引入，是 v5.23 V5.23-DOC-2 修订时漏改 §3.4，作为既有基线问题登记，建议 v5.24 阶段 6 一并修订。
- **修复建议**：行 111 改为：`- **定性结论明确**：v5.21 AbortController 在 unmount 后立即清理，v5.20 setTimeout 最坏 2000ms + 50-200ms fetch 回调（≈ 2200ms）后才清理` —— 与 §2.3 + §4.1 一致。
- **验证方法**：`grep -nE "最坏 2s|最长 2s" docs/perf/abortcontroller-cpu-benchmark.md` 不再命中（统一为 `2000ms + 50-200ms fetch 回调（≈ 2200ms）`）。

---

## §5 综合结论

### 5.1 总体评估

v5.24 阶段 1-2 改动 11 个文件中：

- **8 个文件文档/UI 一致性 ✅**：
  - `api.go` P2-SEC-1 panic 截断 + P2-CORR-2 marshal shutdownCtx 检查，代码 + 注释 + 测试断言三位一体一致。
  - `ai_plan_async_test.go` P2-TC-COV-5（529→514 强断言）+ P2-TC-COV-9（全等断言）字符数核算准确。
  - `ai_plan_cleanup_test.go` P2-TC-COV-6 边界测试 + P2-TC-COV-7 日志强断言文案与代码一致。
  - `EditorPage.test.tsx` P2-TC-COV-10 注释「60s + 59s + 2s = 121s」数学正确 ✅ + 「poll 间隔 = 2000ms」与 `EditorPage.tsx:1159` `const t = setTimeout(r, 2000);` 一致 ✅。
  - `vite.config.ts` PERF-P2-4 实测基准数据注释与 `vitest-singlefork-benchmark.md` §2.2 完全一致 ✅。
  - `CHANGELOG.md` 顶部 HTML 注释 `<!-- v5.24 P2-DOC-2: ... -->` 在 Keep a Changelog 格式下作为元数据注释合规 ✅。
  - `AGENTS.md` + `CLAUDE.md` 测试命令段完全一致，test:stress + verify_no_test_helpers_in_prod.sh 说明清晰 ✅。
  - `scripts/verify_no_test_helpers_in_prod.sh` 注释「Go 1.17+」与项目 `go.mod:3` `go 1.26.3` 匹配（远超 1.17+ 要求）✅。

- **2 个文件注释行号引用有偏差 ⚠️**：`ai_plan_shutdown_test.go` 行 280 + 行 371 注释引用 `api.go:6029-6034` / `api.go:6031` 与实际 `api.go:6031-6034` / `api.go:6045` 行号偏差，登记 P2-DOC-5 / P2-DOC-6。

- **1 个文件 benchmark 数据软不一致 ⚠️**：`vitest-singlefork-benchmark.md` §2.3 时间分解合计 101.41s vs §2.2 总耗时 108.11s，差 6.7s 未在表中列出，登记 P2-DOC-7。

- **5 项文档同步待办 🟡**（阶段 6 闭环）：CHANGELOG `[v5.24]` / AGENTS-CLAUDE V117 / 路线图 V56 / PWA sw.js CACHE_NAME v5.24 / pwa.test.ts allowedPrefixes v5.24-pwa-。

- **1 项既有基线问题 🟡**：`abortcontroller-cpu-benchmark.md` §3.4 行 111 软不一致（v5.23 V5.23-DOC-2 修订时漏改，非 v5.24 引入）。

### 5.2 P0 / P1 / P2 计数

- **P0：0 项**（无阻塞发布问题）
- **P1：0 项**（任务摘要中评估的「CLAUDE.md 测试命令未同步」经实际核查为误判，CLAUDE.md 已完整同步 v5.24 内容）
- **P2：7 项**（P2-DOC-1 CHANGELOG 缺 [v5.24] / P2-DOC-2 AGENTS-CLAUDE 缺 V117 / P2-DOC-3 路线图缺 V56 / P2-DOC-4 PWA 未升级 v5.24 / P2-DOC-5 ai_plan_shutdown_test.go:280 行号偏差 / P2-DOC-6 ai_plan_shutdown_test.go:371 行号错误 / P2-DOC-7 vitest-singlefork-benchmark.md §2.3 合计不一致）
- **既有基线问题：1 项**（abortcontroller-cpu-benchmark.md §3.4 软不一致，v5.23 遗留）

### 5.3 v5.24 阶段 6 同步待办（4 项 P2，可一并闭环）

- **P2-DOC-1**：`CHANGELOG.md` 追加 `[v5.24]` 段。
- **P2-DOC-2**：`AGENTS.md` / `CLAUDE.md` 追加 V117 v5.24 修订历史条目。
- **P2-DOC-3**：`docs/superpowers/plans/README.md` 追加 V56 v5.24 路线图条目。
- **P2-DOC-4**：`web/public/sw.js` `CACHE_NAME` 升级 `v5.23-pwa-` → `v5.24-pwa-` + `web/src/pwa.test.ts` `allowedPrefixes` 追加 `v5.24-pwa-`。

### 5.4 v5.24 阶段 6 建议一并修复项（3 项 P2 + 1 项既有基线）

- **P2-DOC-5**：`ai_plan_shutdown_test.go:280` 注释续行 `api.go:6029-6034` → `api.go:6036-6048`（精确指向 marshal 失败分支）。
- **P2-DOC-6**：`ai_plan_shutdown_test.go:371` 注释 `api.go:6031` → `api.go:6045`（精确指向 "marshal plan output: " 前缀写入行）。
- **P2-DOC-7**：`docs/perf/vitest-singlefork-benchmark.md` §2.3 时间分解表追加「其他」行（6.70s / 6.2%）或加注脚说明差额来源。
- **既有基线-1**：`docs/perf/abortcontroller-cpu-benchmark.md:111` §3.4 「v5.20 setTimeout 最坏 2s 后才清理」→ 「v5.20 setTimeout 最坏 2000ms + 50-200ms fetch 回调（≈ 2200ms）后才清理」（与 §2.3 + §4.1 一致）。

### 5.5 验证通过项汇总

| 审核项 | 验证结果 |
|--------|---------|
| P2-TC-COV-10 注释「60s + 59s + 2s = 121s」数学 | ✅ 正确（60+59+2=121） |
| P2-TC-COV-10 注释「poll 间隔 = 2000ms」 | ✅ 与 `EditorPage.tsx:1159` `setTimeout(r, 2000)` 一致 |
| `vite.config.ts` 注释与 `vitest-singlefork-benchmark.md` §2.2 | ✅ 完全一致（tests: 31.06s / environment: 57.83s / 总耗时: 108.11s） |
| `vitest-singlefork-benchmark.md` 「781 tests / 36 files」 | ✅ 数据内部一致 |
| `CHANGELOG.md` 顶部 HTML 注释 `<!-- -->` | ✅ Keep a Changelog 格式下作为元数据注释合规 |
| `AGENTS.md` 新增 test:stress + verify_no_test_helpers_in_prod.sh 说明 | ✅ 清晰（命令行 + 注释双重说明） |
| `scripts/verify_no_test_helpers_in_prod.sh` 注释「Go 1.17+」 | ✅ 与 `go.mod:3` `go 1.26.3` 匹配（远超 1.17+ 要求） |
| `CLAUDE.md` 测试命令同步状态 | ✅ 已完整同步 v5.24 新增命令（行 160 + 行 164 + 行 165） |
| `AGENTS.md` vs `CLAUDE.md` 测试命令段一致性 | ✅ 完全一致（行 154-165 内容相同） |
| P2-SEC-1 panic 日志截断代码与注释 | ✅ 一致（`api.go:5978-5982` panicLogMsg 截断逻辑与 panicMsg 截断 `api.go:5991-5994` 一致） |
| P2-CORR-2 marshal 失败 shutdownCtx 检查代码与注释 | ✅ 一致（`api.go:6038-6044` 与其他 3 处路径一致） |
| `ai_plan_async_test.go` P2-TC-COV-5 字符数核算 | ✅ 准确（prefix 16 + message 484 = 500 截断 + 14 后缀 = 514） |
| `ai_plan_async_test.go` P2-TC-COV-9 全等断言 | ✅ 准确（`expectedMsg := "internal panic: " + strings.Repeat("B", 484)`） |

### 5.6 不在审核范围

- **代码正确性 / 安全 / 性能 / 测试覆盖维度**：由其他 4 份分维度对抗审核报告覆盖（`docs/review-v5.24-adversarial-correctness.md` / `-security.md` / `-performance.md` / `-test-coverage.md`）。
- **v5.23 已闭合项重新审核**：v5.23 主报告 §6 非目标明确「不重新审核 v5.20/v5.21/v5.22 已闭合 P0/P1 项」，v5.24 沿用此非目标。
- **resume / 动态超时 / 仅失败筛选 / L-11 APK 真机构建**：v5.23 非目标延续。
- **历史 CHANGELOG / AGENTS / CLAUDE / review 报告中 `~666x` 引用回溯修改**：历史记录不应回溯修改，本次审核仅要求当前活跃文档 `abortcontroller-cpu-benchmark.md` 内部一致（§2.3 + §4.1 已在 v5.23 修订，§3.4 漏改登记为既有基线问题）。

---

**审核人**：codex-engineering-workflows code-review-bugfix 子代理

**审核时间**：2026-07-21

**报告路径**：`e:\Qin\ai\new_docket_cut\docs\review-v5.24-adversarial-docs-ui-drift.md`

**问题计数**：**0 P0 / 0 P1 / 7 P2 + 1 既有基线问题**
