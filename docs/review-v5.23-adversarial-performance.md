# v5.23 性能维度对抗审核报告

- **版本**：v5.23
- **维度**：性能（CPU / 内存 / I/O / 锁竞争 / 批处理 / 测试运行时间）
- **审核方法**：codex-engineering-workflows / code-review-bugfix（结构化审核 + 系统化分级）
- **审核范围**：v5.23 收口 v5.22 5 维度审核登记的 8 项 P2 defer 改动
- **审核人**：codex-engineering-workflows code-review-bugfix
- **审核时间**：2026-07-21

---

## 1. 审核范围与改动清单

| # | 文件 | 改动 | 性能相关性 |
|---|------|------|-----------|
| 1 | `internal/store/store.go` L2177-2196 | P2-NEW-1：CleanupOldAIPlans 打 WARN 前查 COUNT 确认是否真有剩余 | 中（异常路径新增 1 次 COUNT 查询） |
| 2 | `internal/api/api.go` L5982-5992 | P2-NEW-2：panic 路径 UpdateAIPlanResult 错误统一记录 | 无（仅错误路径 log.Printf） |
| 3 | `internal/store/store_test_helpers.go`（新文件） | SEC-22-1：`//go:build test` build tag | 无（编译期，运行时零开销） |
| 4 | `internal/api/ai_plan_cleanup_test.go` | PERF-TEST-1：`seedFailedAIPlansForTest` multi-row INSERT 批次化 | 高（测试 seed 1-3s → < 200ms） |
| 5 | `internal/api/ai_plan_async_test.go` L343-415 | P2-TC-22-1：截断边界 500 测试 | 低（5s 轮询上限） |
| 6 | `web/src/EditorPage.test.tsx` L782-825 | P2-TC-22-2：超时反向断言 | 无（fake timers，无实际等待） |
| 7 | `docs/perf/abortcontroller-cpu-benchmark.md` L66 | PERF-5-DOC-1：~666x → ~733x | 无（纯文档） |
| 8 | `web/vite.config.ts` | V5.22-FLAKY-1：`poolOptions.forks.singleFork=true` | 高（禁用文件级并发，780 测试串行） |
| 9 | `AGENTS.md` | 测试命令更新 `-tags test` | 无 |

---

## 2. 审核方法与依据

1. **读取全部 9 处改动文件** + 关联上下文（`internal/store/store.go` L291-308 表结构与索引、`internal/api/ai_plan_async_test.go` 周边 mock、`docs/perf/abortcontroller-cpu-benchmark.md` 完整 156 行）。
2. **复核索引支撑**：`idx_ai_plans_status_created ON ai_plans(status, created_at)` 复合索引确认存在（store.go L305），用于评估 P2-NEW-1 新增 COUNT 查询的实际开销。
3. **复核 SQLite 限制**：`SQLITE_MAX_VARIABLE_NUMBER` 自 SQLite 3.32.0（2020-05-22）起为 32766，PERF-TEST-1 单批 1000 行 × 4 占位符 = 4000 参数远低于上限。
4. **复核 PERF-5-DOC-1 计算**：2200ms / 3ms = 733.33，~733x 数学正确；2000ms / 3ms = 666.67，~666x 原计算亦正确。
5. **复核 build tag**：`//go:build test` 是 Go 1.17+ 新语法，对应旧 `// +build test`；本项目 Go 版本支持。
6. **不修改代码**，仅审核并报告。

---

## 3. 性能维度问题分级

### 3.1 P0 级问题

**无 P0。** 本次 v5.23 改动未发现会导致生产性能回退、资源耗尽、锁竞争恶化或测试阻塞的问题。

### 3.2 P1 级问题

**无 P1。** 所有可观察到的问题均为文档/注释一致性或基准数据缺失，不影响运行时性能与测试稳定性。

### 3.3 P2 级问题

---

#### PERF-P2-1：PERF-5-DOC-1 文档内部不一致——表格更新但结论段遗漏

- **代码位置**：`docs/perf/abortcontroller-cpu-benchmark.md`
  - L66（表格）：`| unmount 到完全清理时间 | 最长 2000ms + 50-200ms fetch 回调（≈ 2200ms） | < 3ms | **~733x** |`
  - L122（§4.1 结论）：`v5.21 PERF-7 改造将 unmount 后的清理时间从「最长 2s」缩短到「< 3ms」，**改善 ~666x**。主要收益：`
- **事实**：PERF-5-DOC-1 任务描述为「改善倍数从 ~666x 改为 ~733x（因总开销从 2000ms 改为 2200ms）」。实际仅 L66 表格被更新为 ~733x；L122 结论段仍保留旧值 ~666x。同一文档内出现两套互相矛盾的改善倍数。
- **影响**：文档读者引用结论段会得到错误的 ~666x；运维汇报或后续 perf 评估若引用 §4.1 结论会低估改善幅度。纯文档问题，无运行时影响。
- **复现依据**：`grep -n "~666x\|~733x" docs/perf/abortcontroller-cpu-benchmark.md`
  - L66: `**~733x**`
  - L122: `**改善 ~666x**`
- **修复建议**：将 L122 的 `**改善 ~666x**` 改为 `**改善 ~733x**`，并在句子中补一句「（2200ms → 3ms，含 50-200ms fetch 回调）」以与表格口径对齐。
- **验证方法**：`grep -n "~666x" docs/perf/abortcontroller-cpu-benchmark.md` 应无匹配；`grep -n "~733x" docs/perf/abortcontroller-cpu-benchmark.md` 应同时命中 L66 与 L122。

---

#### PERF-P2-2：P2-TC-22-1 边界测试注释与断言消息内部不一致（off-by-one 文档漂移）

- **代码位置**：`internal/api/ai_plan_async_test.go`
  - L348（前置注释）：`// 注意："internal panic: " 是 16 字符（i-n-t-e-r-n-a-l-空格-p-a-n-i-c-:-空格），非 15 字符。`
  - L351-352（构造代码）：`// 即 panic 原始 message = 500 - 16 = 484 字符` + `boundaryMsg := strings.Repeat("B", 484)`
  - L403（断言前注释）：`// 核心断言：恰 500 字符时不截断，last_error 应 = "internal panic: " + 485 'B' = 500 字符`
  - L412（断言前注释）：`// 总长度应恰 = 500（prefix 15 + message 485）`
  - L414（断言消息字符串）：`t.Fatalf("last_error at boundary=500: want length=500 (prefix 15 + msg 485), got %d", len(plan.LastError))`
- **事实**：测试本意是为纠正「15 字符前缀」的错误认知（前置注释明确写「非 15 字符」）。但 L403 / L412 / L414 仍沿用旧的「prefix 15 + message 485」表述，与实际 `strings.Repeat("B", 484)` 不符。算术验证：16 + 484 = 500 ✓；15 + 485 = 500 ✓（两种算法都得到 500，但前缀长度事实错误）。
- **影响**：测试逻辑正确（`Repeat("B", 484)` 与 `len != 500` 断言均正确），不影响测试通过率。但注释/消息字符串传递错误的「prefix 15」事实，后续维护者若据此调整边界值（如改为 501 / 499）会重蹈 v5.22 的 off-by-one 覆辙。性能维度无影响。
- **复现依据**：手动数 `"internal panic: "` 字符数：i(1) n(2) t(3) e(4) r(5) n(6) a(7) l(8) (空格)(9) p(10) a(11) n(12) i(13) c(14) :(15) (空格)(16) = 16 字符。
- **修复建议**：
  - L403：`"internal panic: " + 485 'B'` → `"internal panic: " + 484 'B'`
  - L412：`prefix 15 + message 485` → `prefix 16 + message 484`
  - L414：`want length=500 (prefix 15 + msg 485)` → `want length=500 (prefix 16 + msg 484)`
- **验证方法**：`grep -n "prefix 15\|msg 485\|485 'B'" internal/api/ai_plan_async_test.go` 应无匹配。

---

#### PERF-P2-3：ai_plan_cleanup_test.go 旧注释「< 1s」与 PERF-TEST-1 新注释「< 200ms」并存

- **代码位置**：`internal/api/ai_plan_cleanup_test.go`
  - L193（TestCleanupOldAIPlansMaxIterations 顶部注释）：`// 该测试在内存 SQLite 中执行，事务批量 INSERT 10010 条记录 < 1s。`
  - L199（同测试内 PERF-TEST-1 新注释）：`// v5.23 PERF-TEST-1: 改用 multi-row INSERT 加速预置（原 for 循环单条 INSERT 1-3s → multi-row < 200ms）`
  - L269-270（TestCleanupOldAIPlansExact10000Boundary 内）：`// v5.23 PERF-TEST-1: 改用 multi-row INSERT 加速预置（原 for 循环单条 INSERT 1-3s → multi-row < 200ms）`
- **事实**：L193 是 PERF-TEST-1 优化前的旧注释，描述「< 1s」；L199 / L269 是优化后的新注释，描述「< 200ms」。同一测试文件内对同一 helper 的耗时描述存在 5x 差距（1s vs 200ms）。L193 严格上仍正确（< 200ms ⊂ < 1s），但已过时。
- **影响**：后续维护者读 L193 会误以为 seed 仍需 ~1s，可能据此估算测试总时长或决定是否跳过 -short。性能维度无直接影响，但会导致基准认知漂移。
- **复现依据**：`grep -n "< 1s\|< 200ms" internal/api/ai_plan_cleanup_test.go` 同时返回 L193 / L199 / L270。
- **修复建议**：将 L193 改为 `// 该测试在内存 SQLite 中执行，事务批量 multi-row INSERT 10010 条记录 < 200ms（v5.23 PERF-TEST-1）。`
- **验证方法**：`grep -n "< 1s" internal/api/ai_plan_cleanup_test.go` 应无匹配。

---

#### PERF-P2-4：V5.22-FLAKY-1 singleFork 测试时长「< 10s」声明缺少基准数据

- **代码位置**：`web/vite.config.ts` L14-15

  ```text
  // 780 个测试串行运行仍 < 10s，性能可接受；--no-file-parallelism 已固化为默认行为。
  poolOptions: { forks: { singleFork: true } },
  ```

- **事实**：`singleFork: true` 禁用 vitest 文件级并发，所有测试文件在单个 fork 内串行执行。注释声称「780 个测试串行运行仍 < 10s」，但本次 diff 未附带任何基准数据（无 vitest 输出截图、无 CI 日志、无 `time npx vitest run` 结果）。
- **影响**：性能维度风险点：
  1. 若 780 测试中存在个位数慢测试（如使用 `waitFor` 默认 1000ms 超时、`vi.useFakeTimers` + `advanceTimersByTimeAsync` 多次推进、React Testing Library 重渲染），单文件串行后总时长可能从原本并发 < 5s 退化为 10-20s，超过注释声明。
  2. CI 总时长可能从 < 10s 退化为 > 30s（视机器核数与原并发度而定），影响 PR 反馈速度。
  3. P2-TC-22-2 反向断言（L787-825）含 `vi.advanceTimersByTimeAsync(60000) + (59000) + (2000)` 多次推进，理论上 fake timers 不耗时，但 `act(async () => ...)` 包装会触发 microtask flush，多次累积可能达数十 ms。
- **复现依据**：本次审核无法在审核环境运行 `cd web && time npx vitest run`，需项目维护者在本地或 CI 提供实测数据。可观察的间接证据：v5.22 FLAKY-1 登记的前提是 EditorPage.test.tsx:302 在并发模式下 `waitFor(() => screen.getByText(/a.mp4/))` 超时 flaky，说明并发模式下确有竞争；改 singleFork 后稳定性优先于速度。
- **修复建议**：
  1. 在 `web/vite.config.ts` 注释中补实测数据点，如 `// 实测：8 核 i7-12700 / Node 20.10 / vitest 1.6：780 tests 串行 7.3s（并发 4.1s）`，注明机器型号与 Node 版本。
  2. 或在 `docs/perf/` 下新增 `vitest-singlefork-benchmark.md`，记录并发 vs 串行的实测对比，便于后续回退决策。
  3. 若 CI 显示总时长 > 15s，考虑替代方案：`fileParallelism: false` 配合 `--no-isolate`（牺牲隔离换速度），或将 EditorPage.test.tsx 单独走 `test.singleFork: true`（vitest 1.6+ 支持文件级 `describe.only` / 配置 `test.concurrent: false`）。
- **验证方法**：本地运行 `cd web && time npx vitest run` 三次取中位数；CI 日志追加 `--reporter=verbose` 输出总时长。

---

## 4. 特别关注项专项分析

### 4.1 P2-NEW-1 新增 COUNT 查询开销

- **触发条件**：仅 `iterationsUsed == maxIterations`（即 100 批 DELETE 跑满仍有数据）时执行。正常路径（< 100 批完成）无 COUNT 开销。
- **查询语句**：`SELECT COUNT(*) FROM ai_plans WHERE status IN ('applied','rejected','failed') AND created_at < datetime('now', ?)`
- **索引支撑**：`idx_ai_plans_status_created ON ai_plans(status, created_at)`（store.go L305）复合索引覆盖 `status IN (...) AND created_at < ?`，SQLite 走索引范围扫描而非全表扫描。
- **开销估算**：
  - 正常路径：0 次额外查询。
  - 异常路径（maxIterations 触发）：+1 次 COUNT 查询，开销 O(剩余行数) 索引扫描。最坏情况：表里 10010 条 failed 全部过期，DELETE 删 10000 条后剩 10 条，COUNT 走索引扫描 10 行 < 1ms。
  - 即使极端场景（外部脚本批量注入 100000 条），DELETE 跑满 100 批删 10000 条后剩 90000 条，COUNT 扫 90000 行索引 ≈ 5-20ms（SQLite B-tree 扫描），可接受。
- **结论**：异常路径 +1 查询可接受，正常路径零开销。设计正确。

### 4.2 PERF-TEST-1 multi-row INSERT 批次大小 1000 是否最优

- **限制复核**：
  - SQLite 3.32.0+ 的 `SQLITE_MAX_VARIABLE_NUMBER` = 32766。
  - 单行 4 个 `?` 占位符（pid, plan_json, status, last_error，created_at 内联在 SQL 字面量）。
  - 单批 1000 行 × 4 = 4000 参数，远低于 32766。
  - 即使每批 8000 行（8000 × 4 = 32000 参数）也在限制内。
- **批次大小评估**：
  - 1000 行/批：10010 条需 11 批（10 满 + 1 尾批 10 行），round-trips = 11。
  - 5000 行/批：10010 条需 3 批（2 满 + 1 尾批 10 行），round-trips = 3。
  - 10000 行/批：10010 条需 2 批，round-trips = 2。
  - 但单批越大，单条 SQL 语句字符串越长（1000 行 ≈ 33KB，10000 行 ≈ 330KB），SQLite 解析开销上升。
- **结论**：1000 行/批是保守合理选择。理论最优在 2000-4000 行/批（平衡 round-trips 与 SQL 解析开销），但 1000 行/批已将 1-3s 降至 < 200ms，收益 10-15x，进一步优化收益递减。**当前选择无性能问题。**

### 4.3 PERF-TEST-1 multi-row INSERT 内存峰值

- **每批内存估算**：
  - `placeholders` 字符串：`"(?,?,?,?,'2020-01-01 00:00:00'),"` × 1000 = 33 字节/行 × 1000 = **33KB**
  - `args` 切片：1000 × 4 = 4000 个 `interface{}`，每个 16 字节（type ptr + data ptr）= **64KB**
  - `args` 底层值：pid（int64 8 字节，所有行共享）、`{"v":1}`（字符串常量，共享）、`"failed"`（字符串常量，共享）、`""`（字符串常量，共享）→ 共享，**0KB 额外**
  - 完整 INSERT SQL 语句（placeholders + 前缀）：≈ **33KB**
  - **单批峰值 ≈ 130KB**
- **跨批次 GC**：每批循环结束后 placeholders / args / SQL 语句均失去引用，Go GC 可在下一批分配前回收（或稍晚回收），不会累积。
- **11 批总峰值**：≈ 130KB（每批复用），非 11 × 130KB。
- **结论**：无内存峰值问题。即使每批 10000 行也仅 ~1.3MB，远低于 Go 默认 GC 触发阈值。

### 4.4 V5.22-FLAKY-1 singleFork=true 对测试总时长的影响

- **并发 vs 串行**：
  - 原并发模式：vitest 默认按文件分 fork，N 核机器并行 N 个文件。780 测试假设分到 ~20-40 个文件，8 核机器并行 8 文件，单文件平均 ~20 测试，单文件耗时 ~200-500ms，总时长 ~1-3s。
  - singleFork 串行模式：所有文件单 fork 顺序执行，总时长 = sum(每文件耗时)。若每文件 ~200-500ms × 30 文件 = 6-15s。
- **声明 vs 实测**：注释「< 10s」落在估算区间内，但**未在 diff 中提供实测数据**。需项目维护者补 `time npx vitest run` 输出。
- **稳定性 vs 速度权衡**：v5.22 已确认 EditorPage.test.tsx:302 在并发模式下 flaky，singleFork 是正确权衡（稳定性 > 速度）。但应在文档中登记实测数据，便于后续回退决策。
- **结论**：权衡合理，但基准数据缺失（见 PERF-P2-4）。

### 4.5 P2-NEW-1 修复后两个大测试的运行时间

- **TestCleanupOldAIPlansMaxIterations（10010 条）**：
  - seed：multi-row INSERT 10010 条 / 1000 批 = 11 批，事务包裹，< 200ms（PERF-TEST-1 声明）。
  - CleanupOldAIPlans：100 批 DELETE × 100 行/批 = 10000 行删除，每批 DELETE 走 `idx_ai_plans_status_created` 索引，内存 SQLite 单批 < 1ms，100 批 < 100ms。
  - COUNT 收尾：iterationsUsed == maxIterations 触发，扫 10 行索引 < 1ms。
  - **总耗时估算：< 300ms**（seed 200ms + cleanup 100ms）。
- **TestCleanupOldAIPlansExact10000Boundary（10000 条）**：
  - seed：10000 条 / 1000 = 10 批，< 200ms。
  - CleanupOldAIPlans：100 批 DELETE × 100 行/批 = 10000 行删除，< 100ms。
  - COUNT 收尾：iterationsUsed == maxIterations 触发，扫 0 行索引 < 1ms（且 remaining == 0 不打 WARN）。
  - **总耗时估算：< 300ms**。
- **对比 v5.22 之前**：原 for 循环单条 INSERT 10010 条需 1-3s，两个测试合计 2-6s；v5.23 优化后两测试合计 < 600ms。**改善 5-10x。**
- **结论**：PERF-TEST-1 优化有效，两测试均在可接受范围内。

### 4.6 PERF-5-DOC-1 改善倍数 ~733x 计算正确性

- **算术验证**：
  - v5.20 总开销：2000ms（setTimeout 等待）+ 50-200ms（fetch 回调）= 2050-2200ms，文档取上限 **2200ms**。
  - v5.21 总开销：**< 3ms**。
  - 改善倍数：2200 / 3 = **733.33** → ~733x ✓
- **原 ~666x 验证**：2000 / 3 = 666.67 → ~666x ✓（仅取 2000ms 不含 fetch 回调）
- **结论**：~733x 数学计算正确，反映更保守的「含 fetch 回调」总开销。**但 §4.1 结论段（L122）未同步更新**，仍写 ~666x，详见 PERF-P2-1。

---

## 5. 既有基线与本次改善确认

### 5.1 本次改善确认

| 改动 | 改善前 | 改善后 | 验证 |
|------|--------|--------|------|
| PERF-TEST-1 seedFailedAIPlansForTest | for 循环单条 INSERT 10010 条 1-3s | multi-row 1000 行/批 < 200ms | 测试注释 + 索引支撑 + 内存估算 |
| P2-NEW-1 CleanupOldAIPlans WARN 误导 | iterationsUsed == maxIterations 即打 WARN | 先 COUNT 确认 remaining > 0 才打 WARN | 走 idx_ai_plans_status_created 索引，开销可接受 |
| V5.22-FLAKY-1 EditorPage.test.tsx:302 flaky | 并发模式 waitFor 超时 | singleFork 串行稳定 | 稳定性提升，速度回退待实测 |
| SEC-22-1 测试 helper 隔离 | 无 build tag，可能编译进生产 | `//go:build test` build tag | 编译期隔离，运行时零开销 |
| P2-NEW-2 panic 路径错误统一 | 忽略 UpdateAIPlanResult 错误 | log.Printf 记录 | 仅错误路径执行 |

### 5.2 既有基线问题（非本次引入）

- **EditorPage.test.tsx 并发模式 flaky**：v5.22 登记的 FLAKY-1，v5.23 用 singleFork 绕开，但**未根因修复**。若后续测试规模增至 1500+，singleFork 串行可能成为 CI 瓶颈。建议长期方案：识别共享状态（如全局 mock 未 reset）并改为测试间隔离，恢复并发。
- **SQLite 旧版本兼容性**：PERF-TEST-1 批次 1000 × 4 = 4000 参数，依赖 SQLite 3.32.0+ 的 32766 上限。若项目需支持 SQLite < 3.32.0（上限 999），当前批次会失败。需在 CI 或 go.mod 确认 `mattn/go-sqlite3` 静态链接的 SQLite 版本 ≥ 3.32.0。本次审核未验证此项。

---

## 6. 综合结论

### 6.1 性能维度整体评估

v5.23 收口的 8 项 P2 defer 在性能维度上**未引入回退**，主要收益集中在测试运行时间：

- **PERF-TEST-1**：测试 seed 1-3s → < 200ms，改善 10-15x，是本次最显著的性能收益。
- **P2-NEW-1**：正常路径零开销，异常路径 +1 索引扫描查询（< 20ms），设计正确。
- **V5.22-FLAKY-1**：稳定性优先于速度的合理权衡，但缺少实测基准数据。
- **其他改动**（P2-NEW-2 / SEC-22-1 / P2-TC-22-1 / P2-TC-22-2 / PERF-5-DOC-1 / AGENTS.md）：性能维度零影响或纯文档。

### 6.2 问题计数

- **P0**：0
- **P1**：0
- **P2**：4
  - PERF-P2-1：PERF-5-DOC-1 文档内部不一致（表格 ~733x vs 结论 ~666x）
  - PERF-P2-2：P2-TC-22-1 边界测试注释「prefix 15」与实际 16 字符不符
  - PERF-P2-3：ai_plan_cleanup_test.go L193 旧注释「< 1s」与 PERF-TEST-1 新注释「< 200ms」并存
  - PERF-P2-4：V5.22-FLAKY-1 singleFork 测试时长「< 10s」声明缺基准数据

### 6.3 建议优先级

1. **应修复**（低成本）：PERF-P2-1、PERF-P2-2、PERF-P2-3 均为文档/注释一致性，单行修改，建议本次 v5.23 一并修掉。
2. **应补充**（中成本）：PERF-P2-4 需项目维护者本地或 CI 跑 `time npx vitest run` 三次取中位数，补到 vite.config.ts 注释或新增 `docs/perf/vitest-singlefork-benchmark.md`。
3. **长期跟踪**：EditorPage.test.tsx 并发 flaky 根因修复（恢复并发能力）+ SQLite 版本兼容性确认。

### 6.4 出场门槛

- 本次 v5.23 改动**不阻塞合并**（0 P0 / 0 P1）。
- 建议在合并前修复 PERF-P2-1 / PERF-P2-2 / PERF-P2-3（合计约 5 行注释/文档修改）。
- PERF-P2-4 可作为 v5.24 跟进项，不阻塞 v5.23。

---

**审核人**：codex-engineering-workflows code-review-bugfix
**审核时间**：2026-07-21
