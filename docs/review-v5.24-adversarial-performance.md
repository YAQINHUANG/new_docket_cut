# v5.24 性能维度对抗审核报告

- **版本**：v5.24（阶段 1-2 改动）
- **维度**：性能（CPU / 内存 / I/O / 锁竞争 / 批处理 / 测试运行时间）
- **审核方法**：codex-engineering-workflows / code-review-bugfix（结构化审核 + 系统化分级），参照 `docs/superpowers/audit-checklist.md` §2.3 性能维度 checklist
- **审核范围**：v5.24 阶段 1-2 全部 11 处改动（P2-CORR-2 修复 + P2-SEC-1 修复 + P2-TC-COV-2/5/6/7/9/10 测试覆盖强化 + PERF-P2-4 基准数据 + SEC-22-1 验证脚本 + 文档/注释同步）
- **审核人**：codex-engineering-workflows code-review-bugfix
- **审核时间**：2026-07-21

---

## 1. 审核范围与改动清单

| # | 文件 | 改动 | 性能相关性 |
|---|------|------|-----------|
| 1 | `internal/api/ai_plan_shutdown_test.go` | P2-CORR-2 正向测试 `TestMarshalFailureWritesFailedStatus` + `math` import | 中（5s 轮询上限，mock 无 delay 实际 < 100ms） |
| 2 | `internal/api/ai_plan_async_test.go` | P2-TC-COV-5（529→514 强断言）+ P2-TC-COV-9（全等断言）+ P2-TC-COV-2（`TestPanicPathUpdateAIPlanResultErrorLogged`）+ `log` import | 高（P2-TC-COV-2 单测上限 ~3.1s） |
| 3 | `internal/api/ai_plan_cleanup_test.go` | P2-TC-COV-6（`TestSeedFailedAIPlansForTestBoundary` 边界测试 5 用例）+ P2-TC-COV-7（日志强断言） | 中（5 个独立 Open(:memory:) + seed + COUNT） |
| 4 | `internal/api/api.go` L5960-6050 | P2-SEC-1（panic 日志截断）+ P2-CORR-2（marshal 失败分支补 shutdownCtx 检查） | 低（panic 路径 fmt.Sprintf + 切片；新增 1 次 ctx 检查） |
| 5 | `web/src/EditorPage.test.tsx` L782-791 | P2-TC-COV-10 注释（poll 间隔耦合说明） | 无（纯注释） |
| 6 | `CHANGELOG.md` 顶部 | P2-DOC-2 注释（测试命令变更提示） | 无（纯注释） |
| 7 | `web/vite.config.ts` L12-22 | PERF-P2-4 实测基准数据注释（108.11s / 781 tests） | 无（纯注释，但登记了既有回退） |
| 8 | `docs/perf/vitest-singlefork-benchmark.md` | 新增 benchmark 文档 | 无（纯文档） |
| 9 | `web/package.json` | 新增 `test:stress` 脚本 | 低（手动触发，CI 不自动跑） |
| 10 | `AGENTS.md` L154-165 | test:stress + verify_no_test_helpers_in_prod.sh 集成 | 无（纯文档） |
| 11 | `scripts/verify_no_test_helpers_in_prod.sh` | 新增 SEC-22-1 验证脚本 | 中（go build + go tool nm，构建时间 1-5s） |

---

## 2. 审核方法与依据

1. **读取全部 11 处改动文件** + 关联上下文（`internal/store/store.go` L2143-2198 `CleanupOldAIPlans` 实现、`internal/api/api.go` L557-564 `jobContext` 实现、`internal/api/api_test.go` L1729-1737 `testServerWithLLM` helper）。
2. **复核 mockLLMClient 行为**：通过 `ai_plan_async_test.go` 多处 mock 用例确认 `delay` 字段控制 LLM 调用阻塞时间，`panicMsg` / `panicOnCtxDone` 控制 panic 触发条件。
3. **复核 log 捕获机制**：P2-TC-COV-2 使用 `log.SetOutput(&logBuf)` 捕获 `log.Printf` 输出，验证 `log` 包同步写入语义（写入即立即可见）。
4. **复核 SQLite 限制**：`SQLITE_MAX_VARIABLE_NUMBER` ≥ 32766（SQLite 3.32.0+），PERF-TEST-1 单批 1000 行 × 4 占位符 = 4000 参数远低于上限（与 v5.23 复核一致）。
5. **复核 vitest 实测数据**：`docs/perf/vitest-singlefork-benchmark.md` §2.2 实测 108.11s（transform 1.75s / setup 5.29s / import 5.48s / tests 31.06s / environment 57.83s），合计 102.41s + 调度开销 ≈ 108.11s。
6. **复核脚本构建开销**：`scripts/verify_no_test_helpers_in_prod.sh` 调用 `go build -o "$TMP_BIN" ./cmd/server` + `go tool nm`，全量构建 1-5s，符号扫描毫秒级。
7. **不修改代码**，仅审核并报告。

---

## 3. 性能维度问题分级

### 3.1 P0 级问题

**无 P0。** 本次 v5.24 阶段 1-2 改动未发现会导致生产性能回退、资源耗尽、锁竞争恶化或测试阻塞的问题。生产代码改动仅 `api.go` 两处（P2-SEC-1 panic 截断 + P2-CORR-2 shutdownCtx 检查），均在 panic/marshal 失败异常路径，频率极低。

### 3.2 P1 级问题

**无 P1。** 所有可观察到的问题均为测试运行时间优化空间或文档完整性，不影响生产运行时性能与测试稳定性。

### 3.3 P2 级问题

---

#### PERF-P2-1：P2-TC-COV-2 测试轮询日志超时 3s 上限过长（30 倍冗余）

- **代码位置**：`internal/api/ai_plan_async_test.go` L763-770

  ```go
  // 等待 goroutine 完成轮询日志（最多 3s）
  deadline := time.Now().Add(3 * time.Second)
  for time.Now().Before(deadline) {
      if strings.Contains(logBuf.String(), "UpdateAIPlanResult failed after panic") {
          break
      }
      time.Sleep(20 * time.Millisecond)
  }
  ```

- **事实**：
  - mock `delay=100ms`（L718），POST 返回 202 后立即 `st.Close()`（L761）。
  - 100ms 后 mock LLM panic，进入 `defer recover()` 路径（`api.go` L5973-6001）。
  - `shutdownCtx.Err() == nil`（未调 BeginShutdown），进入 `UpdateAIPlanResult` 调用路径。
  - `st.Close()` 已关，`UpdateAIPlanResult` 返回 `sql.ErrConnDone`，触发 `log.Printf("...UpdateAIPlanResult failed after panic...")`（`api.go` L5998）。
  - `log` 包同步写入 `logBuf`，立即可见。
  - **预期实际耗时**：100ms（mock delay）+ ~1ms（panic + recover + log）≈ 100-110ms。
  - **轮询超时设 3s**：30 倍冗余，过长。
- **影响**：
  - 正常路径：~100ms，对 CI 总时长影响可忽略。
  - 异常路径（mock 未按预期 panic / log 未按预期写入）：跑满 3s 才失败，单测上限 3.1s。
  - 与同文件其他轮询测试对比：`TestGenerateAIPlanReturns202Immediately` L78 设 5s（delay=2s，2.5x 冗余）、`TestGenerateAIPlanPanicRecovers` L235 设 5s（无 delay，理论 < 100ms，50x 冗余但可接受）、`TestGenerateAIPlanMarshalFailure` L645 设 5s（无 delay，50x 冗余）。P2-TC-COV-2 的 3s 是同文件中较紧的，但仍偏宽松。
- **复现依据**：手动计算 mock delay 100ms + log 同步写入 < 1ms = 实际耗时 ~100ms，3s 上限 30x 冗余。
- **修复建议**：将 L764 的 `3 * time.Second` 改为 `1 * time.Second`（10x 冗余仍足够覆盖 goroutine 调度抖动与 GC 暂停）。若担心 CI 慢机器，可保留 2s（20x 冗余）。
- **验证方法**：本地跑 `go test -tags test -run TestPanicPathUpdateAIPlanResultErrorLogged -count=100 ./internal/api/`，观察实际耗时分布 P99 < 200ms。

---

#### PERF-P2-2：P2-TC-COV-6 边界测试 5 个用例独立 Open(:memory:) 可合并但收益微小

- **代码位置**：`internal/api/ai_plan_cleanup_test.go` L369-400

  ```go
  for _, tc := range cases {
      t.Run(tc.name, func(t *testing.T) {
          st, _ := store.Open(":memory:")  // 每个用例独立 Open
          st.DBExecForTest("INSERT INTO projects(id, name) VALUES(1, 'test')")
          pid := int64(1)
          seedFailedAIPlansForTest(t, st, pid, tc.count)
          var got int
          row := st.DBQueryRowForTest("SELECT COUNT(*) FROM ai_plans WHERE status='failed' AND project_id=?", pid)
          ...
      })
  }
  ```

- **事实**：
  - 5 个用例（count=0/1/1000/1001/9999）各自 `store.Open(":memory:")`，启动 5 个 SQLite 实例。
  - 每个 `Open(:memory:)` 开销 ~10-30ms（SQLite 初始化 + schema 创建）。
  - 5 个用例 Open 合计：50-150ms。
  - seed 开销：
    - count=0：BEGIN/COMMIT 空事务 < 1ms。
    - count=1：1 行 INSERT < 1ms。
    - count=1000：1 批 multi-row INSERT ~5-10ms。
    - count=1001：2 批 INSERT ~10-20ms。
    - count=9999：10 批 INSERT ~50-100ms（参考 PERF-TEST-1 优化后 10010 条 < 200ms）。
  - COUNT 开销：每个用例 < 1ms（索引扫描）。
  - **5 个用例总耗时估算：100-300ms**。
- **影响**：对 CI 总时长影响可忽略（< 300ms）。
- **复现依据**：参考 v5.23 PERF-TEST-1 实测 10010 条 multi-row INSERT < 200ms，外推 9999 条 < 180ms。
- **修复建议**：**不建议修改**。当前实现是「测试间隔离」最佳实践——每个用例独立 :memory: 确保 COUNT 不会被前序用例残留数据污染。若合并为单实例需 DELETE 清理，增加测试复杂度且收益微小（< 200ms）。
- **验证方法**：本地跑 `go test -tags test -run TestSeedFailedAIPlansForTestBoundary -count=100 ./internal/api/`，观察 5 个用例总耗时分布。
- **评估**：**可接受现状**，登记为 P2 仅为后续维护者提供优化可能性参考。

---

#### PERF-P2-3：vitest 实测 108.11s 远超原「< 10s」声明，v5.24 仅登记未优化

- **代码位置**：
  - `web/vite.config.ts` L12-22（v5.24 PERF-P2-4 实测数据注释）
  - `docs/perf/vitest-singlefork-benchmark.md` §2.2（实测 108.11s）
- **事实**：
  - v5.23 `vite.config.ts` 注释声明「780 个测试串行运行仍 < 10s」（v5.23 PERF-P2-4 登记为 defer 项）。
  - v5.24 实测 108.11s（781 tests / 36 files），**超出原声明 10.8 倍**。
  - 时间分解：
    - transform 1.75s（1.6%）
    - setup 5.29s（4.9%）
    - import 5.48s（5.1%）
    - tests 31.06s（28.7%）
    - environment 57.83s（53.5%） ← 主要瓶颈
    - 总计 108.11s
  - v5.24 通过 `vite.config.ts` 注释 + `docs/perf/vitest-singlefork-benchmark.md` 文档登记实测数据，符合 v5.23 PERF-P2-4 修复要求。
  - 但 v5.24 **未提供优化方案**，仅登记现状。
- **影响**：
  - **CI 影响**：若 CI 跑 `npm test`，每 PR 增加 ~108s 等待时间。8 核机器并发模式估算 20-40s，singleFork 回退 ~70-90s。
  - **开发体验**：本地跑测试等待 ~2min，影响迭代速度。
  - **是否性能回退**：
    - 相对于 v5.22 之前的并发模式：**是**（约 3-5x 回退）。
    - 相对于 v5.23 的 singleFork 状态：**否**（v5.23 已是 singleFork，v5.24 仅补实测数据，未引入新回退）。
  - **environment 53.5% 占比**：Vitest 4 jsdom 在 singleFork 模式下每个测试文件 setup/teardown 串行累积，36 文件 × ~1.6s/文件 ≈ 57.83s。
- **复现依据**：`docs/perf/vitest-singlefork-benchmark.md` §2.2 实测输出（`Duration 108.11s`）。
- **修复建议**：
  1. **短期（v5.25）**：在 benchmark 文档 §5 长期跟踪项中补充 environment 优化方案探索（如合并测试文件减少 setup 次数）。
  2. **中期（v5.26+）**：定位 `EditorPage.test.tsx:302` flaky 根因（v5.22 V5.22-FLAKY-1 登记项），恢复 `fileParallelism: true`，预估降至 20-40s。
  3. **长期（v5.27+）**：若测试规模增至 1500+ 用例，考虑 `--no-isolate` 或测试文件分组并发。
- **验证方法**：
  1. 短期：N/A（文档问题）。
  2. 中期：恢复 `fileParallelism: true` 后跑 `npx vitest run --repeat 10 src/EditorPage.test.tsx` 验证 10/10 全绿。
  3. CI 跑 3 次 `npx vitest run` 取中位数，对比 singleFork 108.11s。
- **评估**：v5.24 已完成 PERF-P2-4 修复要求（登记实测数据），108s 是 v5.23 已存在的既有问题（见 §5.2），v5.24 未引入新回退。**不阻塞 v5.24 合并**，但应作为 v5.25+ 优化目标。

---

#### PERF-P2-4：vitest environment 57.83s 占 53.5% 未提供优化方案

- **代码位置**：`docs/perf/vitest-singlefork-benchmark.md` §2.4 / §5
- **事实**：
  - benchmark 文档 §2.4 登记了 environment 占 53.5% 的事实，但 §5 长期跟踪项仅列「EditorPage.test.tsx:302 flaky 根因修复」与「测试规模增长监控」，**未列 environment 优化方案**。
  - environment 57.83s 是 vitest 4 jsdom 在 singleFork 模式下的固有开销：每个测试文件 setup/teardown jsdom 实例，36 文件串行累积。
  - 可能的优化方向：
    1. 合并测试文件减少 setup 次数（如将 36 文件合并为 10-15 个 module-level 文件）。
    2. 使用 `isolate: false` 牺牲隔离换速度（但可能引入跨测试污染）。
    3. 升级 jsdom 版本（当前 jsdom 29.1.1）观察性能改进。
- **影响**：
  - 当前 781 tests / 36 files = 21.7 tests/file，文件数较多导致 environment 累积。
  - 若测试规模增至 1500+ 用例，environment 开销线性增长至 ~120s，总耗时 > 200s。
- **复现依据**：`docs/perf/vitest-singlefork-benchmark.md` §2.3 时间分解表。
- **修复建议**：在 benchmark 文档 §5 补充 environment 优化方案探索项：

  ```text
  - **environment 优化方案探索**：当前 57.83s 占 53.5%，主要来自 36 文件 jsdom setup/teardown 串行累积。
    可选方案：(a) 合并测试文件减少 setup 次数；(b) isolate: false 牺牲隔离换速度；
    (c) 升级 jsdom 版本观察性能改进。需 v5.25+ 评估权衡。
  ```

- **验证方法**：N/A（文档问题）。
- **评估**：纯文档完整性问题，无运行时影响。建议 v5.25 补充。

---

#### PERF-P2-5：scripts/verify_no_test_helpers_in_prod.sh 每次 go build 全量构建

- **代码位置**：`scripts/verify_no_test_helpers_in_prod.sh` L30-34

  ```bash
  echo "[1/3] Building production binary (no -tags test)..."
  if ! go build -o "$TMP_BIN" ./cmd/server; then
      echo "FAIL: go build ./cmd/server failed"
      exit 1
  fi
  ```

- **事实**：
  - 脚本每次运行 `go build -o "$TMP_BIN" ./cmd/server`，全量构建生产二进制。
  - 构建开销：
    - 首次构建（无缓存）：1-5s（取决于项目规模）。
    - 增量构建（Go build cache 命中）：< 1s。
  - `go tool nm "$TMP_BIN" | grep -E 'DBExecForTest|DBQueryRowForTest'`：扫描符号表，毫秒级。
  - 当前 `AGENTS.md` L165 标注「排查 SEC-22-1 时跑」，**手动触发**，CI 不自动跑。
- **影响**：
  - 手动触发场景：可接受（< 5s）。
  - 若 CI 集成每 PR 跑：增加 1-5s 构建时间（首次）或 < 1s（增量）。
- **复现依据**：Go build cache 默认开启，增量构建仅需重新编译变更包。
- **修复建议**：
  1. **可接受现状**：手动触发场景下 1-5s 开销合理。
  2. **若 CI 集成**：可考虑复用 CI 已有的 `go build ./cmd/server` 产物（若 CI 工作流已构建生产二进制）。但当前脚本设计独立运行，便于本地验证，不建议为 CI 优化牺牲独立性。
- **验证方法**：本地跑 `time bash scripts/verify_no_test_helpers_in_prod.sh` 三次取中位数。
- **评估**：手动触发场景可接受。若 v5.25+ 集成到 CI 需评估构建缓存命中情况。

---

#### PERF-P2-6：P2-SEC-1 fmt.Sprintf 在大对象 panic 时复制开销

- **代码位置**：`internal/api/api.go` L5978-5981

  ```go
  panicLogMsg := fmt.Sprintf("%v", r)
  if len(panicLogMsg) > 500 {
      panicLogMsg = panicLogMsg[:500] + "...(truncated)"
  }
  ```

- **事实**：
  - `fmt.Sprintf("%v", r)` 将 `r interface{}` 转为字符串。若 `r` 是 4MB 字符串（如 LLM 响应体），Sprintf 会复制 4MB 到 `panicLogMsg`。
  - 切片 `panicLogMsg[:500]` 是 O(1) 操作，但原 4MB 字符串在 `panicLogMsg` 重新赋值前仍占内存。
  - 紧接着 `log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, panicLogMsg)` 输出截断后的 500 字符。
  - 同文件 L5991 `panicMsg := fmt.Sprintf("internal panic: %v", r)` 再次 Sprintf `r`，**第二次复制 4MB**。
  - **理论内存峰值**：4MB（原 r）+ 4MB（panicLogMsg）+ 4MB（panicMsg）= 12MB。
  - **理论 CPU 开销**：两次 Sprintf 4MB 复制 ≈ 几 ms。
- **影响**：
  - panic 是异常路径，频率极低（生产环境可能数月触发一次）。
  - 单次开销：几 ms CPU + 12MB 临时内存（GC 后释放）。
  - 对正常运行时性能无影响。
- **复现依据**：Go `fmt.Sprintf` 实现，`%v` 对 string 类型直接转换，复制字符串内容。
- **修复建议**：
  - 可优化为单次 Sprintf 复用：

    ```go
    rawMsg := fmt.Sprintf("%v", r)
    panicLogMsg := rawMsg
    if len(panicLogMsg) > 500 {
        panicLogMsg = panicLogMsg[:500] + "...(truncated)"
    }
    log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, panicLogMsg)
    // ... shutdownCtx 检查 ...
    panicMsg := "internal panic: " + rawMsg  // 复用 rawMsg 避免二次 Sprintf
    if len(panicMsg) > 500 {
        panicMsg = panicMsg[:500] + "...(truncated)"
    }
    ```

  - 但 panic 路径频率极低，优化收益微小。
- **验证方法**：benchmark 测试 `r` 为 4MB 字符串时 `fmt.Sprintf("%v", r)` 的开销（ns/op + B/op + allocs/op）。
- **评估**：**defer 到 v5.25+**。panic 路径频率极低，当前实现可接受。

---

## 4. 特别关注项专项分析

### 4.1 P2-TC-COV-2 测试单测耗时上限 ~3.1s 对 CI 影响

- **测试流程**：
  1. POST /ai-plans/generate（mock delay=100ms）→ 立即返回 202
  2. `st.Close()` 关闭 DB
  3. goroutine 等 100ms 后 panic → defer recover() → shutdownCtx.Err()==nil → 调用 UpdateAIPlanResult（失败） → log.Printf
  4. 主线程轮询 logBuf（最多 3s，每 20ms 检查一次）
- **实际耗时**：100ms（mock delay）+ ~1ms（panic + recover + log）+ 0-20ms（轮询首次检查延迟）≈ 100-120ms。
- **上限 3.1s 触发条件**：mock 未按预期 panic / log 未按预期写入 / goroutine 调度严重延迟。
- **CI 影响估算**：
  - 正常路径：~100ms，对 CI 总时长影响可忽略。
  - 异常路径（测试失败）：3.1s 上限，单次失败可接受。
  - 若 100 次跑出现 1 次跑满 3s，flaky 率 1%，需排查 goroutine 调度问题。
- **结论**：3s 上限偏宽松（30x 冗余），建议降到 1-2s（10-20x 冗余）。**详见 PERF-P2-1**。

### 4.2 P2-TC-COV-6 边界测试 5 个用例独立 Open + seed + COUNT 合计耗时

- **5 个用例耗时分解**：

  | 用例 | Open | seed | COUNT | 合计 |
  |------|------|------|-------|------|
  | zero (count=0) | ~20ms | < 1ms（空事务） | < 1ms | ~22ms |
  | one (count=1) | ~20ms | < 1ms（1 行 INSERT） | < 1ms | ~22ms |
  | exact_batch (count=1000) | ~20ms | ~5-10ms（1 批 INSERT） | < 1ms | ~30ms |
  | batch_plus_one (count=1001) | ~20ms | ~10-20ms（2 批 INSERT） | < 1ms | ~35ms |
  | multi_batch_partial (count=9999) | ~20ms | ~50-100ms（10 批 INSERT） | < 1ms | ~100ms |
  | **合计** | ~100ms | ~65-130ms | ~5ms | **~170-235ms** |

- **对比 v5.23 PERF-TEST-1 优化前**：原 for 循环单条 INSERT 10010 条需 1-3s，9999 条 ≈ 1-3s。v5.24 P2-TC-COV-6 受益于 PERF-TEST-1 的 multi-row INSERT 优化，9999 条 < 100ms。
- **结论**：5 个用例合计 < 300ms，对 CI 总时长影响可忽略。**详见 PERF-P2-2**。

### 4.3 vitest 实测 108.11s（781 tests）是否为性能回退

- **回退性质判定**：
  - **相对于 v5.22 之前的并发模式**：是性能回退（3-5x）。
  - **相对于 v5.23 的 singleFork 状态**：否，v5.23 已是 singleFork，v5.24 仅补实测数据。
- **回退根因**：v5.22 V5.22-FLAKY-1 为修复 `EditorPage.test.tsx:302` 并发模式 flaky 引入 `singleFork: true`（v5.23 迁移为 `fileParallelism: false`），禁用文件级并发。
- **回退权衡**：稳定性 > 速度。flaky 测试比慢测试更影响 CI 信号可靠性。
- **是否可优化**：
  - **environment 57.83s 占 53.5%**：是最大瓶颈。优化方向见 PERF-P2-4。
  - **tests 31.06s 占 28.7%**：平均 40ms/test，合理。
  - **transform/setup/import 12.52s 占 11.6%**：Vite 转译与模块加载，固定开销。
- **结论**：108.11s 是 v5.23 已存在的既有问题，v5.24 通过 benchmark 文档登记实测数据完成 PERF-P2-4 修复要求。**不构成 v5.24 新引入回退**，详见 §5.2 既有基线问题。

### 4.4 environment 57.83s 占 53.5% 是否可优化

- **根因**：Vitest 4 jsdom 在 singleFork 模式下，每个测试文件 setup/teardown jsdom 实例，36 文件串行累积。
- **优化方案评估**：

  | 方案 | 预估收益 | 风险 | 复杂度 |
  |------|----------|------|--------|
  | (a) 合并测试文件（36 → 15） | environment 降至 ~24s，总耗时 ~75s | 测试隔离减弱，可能引入跨测试污染 | 中（需重组测试文件） |
  | (b) `isolate: false` | environment 降至 ~5s，总耗时 ~50s | 跨测试污染风险高 | 低（配置一行） |
  | (c) 升级 jsdom 版本 | 未知 | 兼容性风险 | 低 |
  | (d) 恢复 `fileParallelism: true` | environment 降至 ~7s（57.83/8），总耗时 ~20-40s | EditorPage.test.tsx:302 flaky 复发 | 低（配置一行，但需先修复 flaky） |

- **推荐路径**：方案 (d) 是最优解，但依赖 v5.22 V5.22-FLAKY-1 根因修复。短期可探索方案 (a) 合并测试文件。
- **结论**：environment 优化空间存在但需权衡隔离性。**详见 PERF-P2-4**。

### 4.5 P2-SEC-1 截断每次 panic 路径开销可忽略

- **新增代码**：`api.go` L5978-5981

  ```go
  panicLogMsg := fmt.Sprintf("%v", r)
  if len(panicLogMsg) > 500 {
      panicLogMsg = panicLogMsg[:500] + "...(truncated)"
  }
  ```

- **开销分析**：
  - `fmt.Sprintf("%v", r)`：O(n) where n = len(string representation of r)。最坏 4MB ≈ 几 ms。
  - `len(panicLogMsg) > 500`：O(1)。
  - `panicLogMsg[:500] + "...(truncated)"`：O(500) 字符串拼接，< 1μs。
  - **总开销**：几 ms（最坏 4MB r）。
- **执行频率**：panic 路径，生产环境数月触发一次。
- **结论**：开销可忽略。但存在 4MB 二次复制的微小优化空间，**详见 PERF-P2-6**。

### 4.6 scripts/verify_no_test_helpers_in_prod.sh 构建时间开销

- **脚本流程**：
  1. `go build -o "$TMP_BIN" ./cmd/server`（1-5s 首次 / < 1s 增量）
  2. `go tool nm "$TMP_BIN" | grep -E 'DBExecForTest|DBQueryRowForTest'`（毫秒级）
  3. 验证退出码
- **构建缓存**：Go build cache 默认开启，重复运行增量构建 < 1s。
- **CI 集成场景**：若 CI 已有 `go build ./cmd/server` 步骤，可复用产物；当前脚本独立运行便于本地验证。
- **结论**：手动触发场景可接受。**详见 PERF-P2-5**。

---

## 5. 既有基线与本次改善确认

### 5.1 本次改善确认

| 改动 | 改善前 | 改善后 | 验证 |
|------|--------|--------|------|
| P2-CORR-2 marshal 失败分支 shutdownCtx 检查 | 4 处路径中 3 处有 shutdownCtx 检查，marshal 失败分支缺失 | 4 处路径全部一致（防御性深度） | `TestMarshalFailureWritesFailedStatus` 验证正向行为不破坏 |
| P2-SEC-1 panic 日志截断 | panic 日志未截断，4MB 响应体风险 | `fmt.Sprintf("%v", r)` 截断至 500 字符 + "...(truncated)" | `TestPanicPathLastErrorTruncation` 既有测试覆盖 |
| P2-TC-COV-2 panic 路径 uerr 分支覆盖 | uerr 分支无测试覆盖 | `TestPanicPathUpdateAIPlanResultErrorLogged` 验证日志含 "UpdateAIPlanResult failed after panic" | log 捕获 + 强断言 |
| P2-TC-COV-5 截断长度断言强化 | 宽松 529 字符断言 | 严格 514 字符断言（500 截断 + 14 后缀） | 数学上限验证 |
| P2-TC-COV-9 全等断言 | 仅长度断言 | 全等比较 "internal panic: " + 484 'B' | 防止前缀/后缀正确但中间内容错误 |
| P2-TC-COV-6 seedFailedAIPlansForTest 边界覆盖 | 无边界测试 | 5 用例（0/1/1000/1001/9999）覆盖批次切分 | 每 用例独立 COUNT 验证 |
| P2-TC-COV-7 日志强断言 | 仅断言 "remaining records" 不出现 | 加断言 "failed to query remaining" / "reached maxIterations" / "completed in" 不出现 | 防止 P2-NEW-1 修复误改条件 |
| P2-TC-COV-10 poll 间隔耦合注释 | 无耦合说明 | 注释说明 60s + 59s + 2s = 121s 隐式耦合 poll 间隔 = 2000ms | 纯文档 |
| P2-DOC-2 测试命令变更提示 | CHANGELOG 顶部无提示 | HTML 注释提示 `-tags test` 必要性 | 纯文档 |
| PERF-P2-4 vitest 基准数据 | v5.23 注释声明「< 10s」无实测 | vite.config.ts 注释 + benchmark 文档登记 108.11s 实测 | 详见 §4.3 |
| SEC-22-1 验证脚本 | 无自动化验证 | `scripts/verify_no_test_helpers_in_prod.sh` go build + go tool nm | 详见 §4.6 |
| test:stress 脚本 | 无 flaky 回归验证命令 | `vitest run --repeat 10 src/EditorPage.test.tsx` | 手动触发 |

### 5.2 既有基线问题（非本次引入）

- **vitest singleFork 108.11s 性能回退**：v5.22 V5.22-FLAKY-1 引入 singleFork 绕过 `EditorPage.test.tsx:302` 并发模式 flaky，v5.23 迁移为 `fileParallelism: false`，v5.24 仅补实测数据。**根因是 v5.22 V5.22-FLAKY-1 未根因修复 EditorPage flaky**，需 v5.25+ 修复后恢复并发。预估恢复并发后总耗时降至 20-40s。
- **vitest environment 57.83s 占比 53.5%**：Vitest 4 jsdom 在 singleFork 模式下的固有开销，36 文件 setup/teardown 串行累积。非 v5.24 引入，v5.24 仅登记数据。
- **EditorPage.test.tsx:302 并发模式 flaky**：v5.22 登记的 FLAKY-1，v5.23 用 singleFork 绕开，v5.24 未根因修复。若后续测试规模增至 1500+，singleFork 串行可能成为 CI 瓶颈（> 300s）。
- **mockLLMClient delay 字段未设上限**：`ai_plan_async_test.go` 多处 mock 使用 `delay` 字段，若误设大值（如 100s）会导致单测阻塞。当前测试代码 delay 最大值 95s（`TestGenerateAIPlanTimeout` L442，已标 `testing.Short()` 跳过）。非 v5.24 引入。

---

## 6. 综合结论

### 6.1 性能维度整体评估

v5.24 阶段 1-2 改动在性能维度上**未引入新的生产运行时性能回退**，主要改动集中在测试覆盖强化与文档完整性：

- **生产代码改动**（`api.go` P2-SEC-1 + P2-CORR-2）：均在 panic / marshal 失败异常路径，频率极低，开销可忽略。
- **测试覆盖强化**（P2-TC-COV-2/5/6/7/9/10）：新增测试上限 ~3.1s（P2-TC-COV-2）+ ~300ms（P2-TC-COV-6），对 CI 总时长影响 < 4s，可接受。
- **vitest 基准数据登记**（PERF-P2-4）：完成 v5.23 defer 项要求，登记实测 108.11s 数据，但未提供优化方案。
- **SEC-22-1 验证脚本**：手动触发场景构建开销 1-5s，可接受。

### 6.2 问题计数

- **P0**：0
- **P1**：0
- **P2**：6
  - PERF-P2-1：P2-TC-COV-2 测试轮询日志 3s 上限过长（30x 冗余，建议降到 1-2s）
  - PERF-P2-2：P2-TC-COV-6 边界测试 5 个用例独立 Open(:memory:)（评估为可接受现状，不修改）
  - PERF-P2-3：vitest 实测 108.11s 远超原「< 10s」声明（v5.24 已登记，需 v5.25+ 优化）
  - PERF-P2-4：vitest environment 57.83s 占 53.5% 未提供优化方案（文档完整性）
  - PERF-P2-5：scripts/verify_no_test_helpers_in_prod.sh 每次 go build 全量构建（手动触发可接受）
  - PERF-P2-6：P2-SEC-1 fmt.Sprintf 在大对象 panic 时二次复制（defer 到 v5.25+）

### 6.3 建议优先级

1. **应修复**（低成本）：PERF-P2-1 单行修改（3s → 1s 或 2s），建议本次 v5.24 一并修掉。
2. **应补充**（中成本）：PERF-P2-4 文档补充 environment 优化方案探索项，建议 v5.25 处理。
3. **应评估**（中成本）：PERF-P2-3 vitest 108s 优化方案，需 v5.25+ 评估 EditorPage flaky 根因修复 vs singleFork 维持的权衡。
4. **可接受现状**：PERF-P2-2（测试隔离最佳实践）、PERF-P2-5（手动触发场景）、PERF-P2-6（panic 路径频率极低）。
5. **长期跟踪**：EditorPage.test.tsx:302 flaky 根因修复（恢复并发能力）+ 测试规模增长监控（> 1500 用例需重新评估 singleFork 权衡）。

### 6.4 出场门槛

- 本次 v5.24 阶段 1-2 改动**不阻塞合并**（0 P0 / 0 P1）。
- 建议在合并前修复 PERF-P2-1（单行修改，3s → 1s 或 2s）。
- PERF-P2-2 / PERF-P2-5 / PERF-P2-6 评估为可接受现状或 defer，不阻塞 v5.24。
- PERF-P2-3 / PERF-P2-4 作为 v5.25+ 优化目标，需配合 EditorPage flaky 根因修复。

---

**审核人**：codex-engineering-workflows code-review-bugfix
**审核时间**：2026-07-21
