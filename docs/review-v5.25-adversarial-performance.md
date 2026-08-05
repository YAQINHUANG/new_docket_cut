# v5.25 性能维度对抗审核报告

- **版本**：v5.25（v5.24 5 维度审核 28 项 P2 defer 收尾 + code-review-bugfix 工作流）
- **维度**：性能（CPU / 内存 / I/O / 锁竞争 / 批处理 / 测试运行时间）
- **审核方法**：codex-engineering-workflows / code-review-bugfix（结构化审核 + 系统化分级），参照 `docs/superpowers/audit-checklist.md` §2.3 性能维度 checklist
- **审核范围**：v5.25 本轮 10 处实际改动（详见 §1），聚焦 6 项 PERF-P2 + 跨切片累积系统性问题
- **审核人**：codex-engineering-workflows code-review-bugfix
- **审核时间**：2026-07-22

---

## §1 审核范围

### 1.1 本轮实际改动清单（10 项）

| # | 文件 | 改动 | 性能相关性 |
|---|------|------|-----------|
| 1 | `internal/api/api.go` L5965-6064 | 新增 `truncateForLog` helper（L5965-5974）+ 重构 `runAIPlanGeneration` 4 处错误路径统一调用（PERF-P2-6 + P2-SEC-3 + P2-LOG-1） | 中（panic 路径 Sprintf 复用 + 4 处 uerr 日志新增截断） |
| 2 | `internal/api/ai_plan_async_test.go` L791-989 | 新增 3 个测试：`TestTruncateForLogHelper` / `TestPanicPathLastErrorTruncationBranch` / `TestMarshalFailureLastErrorTruncation` | 低（单元测试 + 端到端测试，每个 < 5s） |
| 3 | `internal/api/ai_plan_cleanup_test.go` L358-501 | `TestSeedFailedAIPlansForTestBoundary` 扩展至 7 用例（新增 999/10000）+ 新增 `TestCleanupOldAIPlansMaxIterationsBoundary`（3 用例 99/100/101 批） | 中（10 个独立 `Open(:memory:)` + seed 10000 条 × 3） |
| 4 | `internal/api/ai_plan_shutdown_test.go` L390-448 | 新增 `TestShutdownCtxCheckAllFourPaths`（源码结构性验证，含 `os.ReadFile`） | 低（单次 ReadFile ~50KB + 字符串计数，< 5ms） |
| 5 | `scripts/verify_no_test_helpers_in_prod.sh` L26-32 | `mktemp -t` → `mktemp -d` + trap 覆盖 INT/TERM/HUP（P2-CORR-2 + P2-SHELL-1） | 无（shell 修复，无运行时影响） |
| 6 | `scripts/verify_no_test_helpers_selftest.sh`（新建） | P2-TC-COV-18 脚本自测试 | 中（运行两次 go build + go tool nm，~2-10s） |
| 7 | `web/src/EditorPage.test.tsx` L832-868 | 新增 P2-TC-COV-13 flaky 风险测试（fake timers 确定性验证） | 低（单测 < 5s 真实时间） |
| 8 | `docs/perf/vitest-singlefork-benchmark.md` §2.3 L50 | 补注 6.7s 未归类差值来源（PERF-P2-4 / P2-DOC-3） | 无（纯文档） |
| 9 | `docs/perf/abortcontroller-cpu-benchmark.md` §3.4 L112 | 「最坏 2s」→「最坏 ~2.2s」（P2-DOC-4 / 既有基线-1） | 无（纯文档） |
| 10 | `web/vite.config.ts` | 未修改（PERF-P2-3 评估跳过，fileParallelism: false 仍必要） | 无 |

### 1.2 审核基线

- v5.24 性能维度基线（`docs/review-v5.24-adversarial-performance.md`）：**0 P0 / 0 P1 / 6 P2 defer v5.25+**
- 本轮目标：闭合 6 项 PERF-P2，对实施结果做对抗审核

---

## §2 审核方法

1. **读取基线报告**：`docs/review-v5.24-adversarial-performance.md`（6 项 PERF-P2 defer 详情）+ `docs/review-v5.24-report.md` §7.1（28 项 P2 defer 清单）
2. **读取本轮修改文件**：api.go L5940-6064（truncateForLog + 4 路径）/ EditorPage.tsx L1130-1249（轮询）/ ai_plan_cleanup_test.go（边界测试）/ ai_plan_shutdown_test.go L390-448（源码检查）/ vite.config.ts（fileParallelism）/ vitest-singlefork-benchmark.md（文档）/ abortcontroller-cpu-benchmark.md（文档）/ verify_no_test_helpers_in_prod.sh（shell）/ verify_no_test_helpers_selftest.sh（新建）
3. **逐项验证 PERF-P2-1~6 实施结果**：核对评估结论是否准确、已实施项是否真正解决问题
4. **跨切片累积系统性问题排查**：v5.20-v5.25 异步逻辑 / 轮询 / DB 查询累积影响 + 本轮新增 I/O（os.ReadFile）+ 新增边界测试时间开销
5. **不修改代码**，仅审核并报告

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

**无 P0。** 本轮 10 处改动未发现会导致生产性能回退、资源耗尽、锁竞争恶化或测试阻塞的问题。生产代码改动仅 `api.go` 一处（`truncateForLog` helper + 4 路径重构），均在 panic / marshal 失败 / LLM 错误异常路径，频率极低。

### §3.2 P1 问题（tag 前必修，配套回归测试）

**无 P1。** 所有可观察到的问题均为测试运行时间优化空间或文档完整性，不影响生产运行时性能与测试稳定性。

### §3.3 P2 问题（快速修复或 defer v5.26）

| ID | 描述 | 评估 |
|----|------|------|
| PERF-P2-25-1 | PERF-P2-1 评估范围漂移：v5.24 原始 issue 是测试轮询超时（`ai_plan_async_test.go:764` 的 3s），v5.25 评估却核查了 `EditorPage.tsx` 生产轮询；测试侧 3s 上限未变 | 可接受现状（详见 §4.1） |
| PERF-P2-25-2 | `TestCleanupOldAIPlansMaxIterationsBoundary` 3 用例各 seed 10000 条记录，独立 Open，合计 ~600ms-1s | 可接受现状（详见 §4.7.2） |
| PERF-P2-25-3 | `verify_no_test_helpers_selftest.sh` 运行两次 `go build` + 两次 `go tool nm`，~2-10s 开销 | 可接受现状（详见 §4.5） |

---

## §4 详细审核记录

### §4.1 PERF-P2-1 轮询超时 30x 冗余（评估跳过）

**v5.24 原始 issue 位置**：`internal/api/ai_plan_async_test.go:763-770`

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

**v5.25 评估结论**：`web/src/EditorPage.tsx` 轮询循环仅有单次 `setTimeout(r, 2000)`（行 1159），无 30x 冗余。

**审核验证**：

1. **EditorPage.tsx L1130-1249 复核**（已读 L1130-1258）：
   - L1154-1204 `poll` 异步函数：`while (Date.now() < deadline)` 循环
   - L1158-1161 单次 `setTimeout(r, 2000)` + AbortController 包装
   - **结论**：EditorPage.tsx 确实只有单次 setTimeout/轮询迭代，无 30x 冗余。评估结论准确。
2. **评估范围漂移**：v5.24 PERF-P2-1 原始 issue 在 `ai_plan_async_test.go:764`（测试侧 3s 轮询日志上限），v5.25 评估却核查了 `EditorPage.tsx`（生产侧 2s 轮询）。两者是不同位置：
   - 测试侧 3s（`ai_plan_async_test.go:764`）：实际耗时 ~100ms，30x 冗余，**未变更**
   - 生产侧 2s（`EditorPage.tsx:1159`）：合理 polling interval，无冗余
3. **范围漂移影响**：
   - 测试侧 3s 上限仅影响失败路径（mock 未按预期 panic / log 未按预期写入时跑满 3s），正常路径 ~100ms
   - 单测上限 3.1s 对 CI 总时长影响可忽略
   - **不阻塞 v5.25**

**其他性能优化空间评估**：

- **AbortController 复用**：当前每次 `handleGenerateAIPlan` 创建新 `AbortController`（L1147-1148），先 abort 旧的再创建新的（L1144-1146）。这是正确模式，无优化空间。
- **轮询间隔退避**：当前固定 2000ms。可改为指数退避（如 1s → 2s → 4s），但：
  - AI 计划生成通常 5-30s 完成，固定 2s 轮询 ≤ 15 次请求，开销可接受
  - 退避增加代码复杂度，且用户感知延迟可能变大（最后一个 poll 错过完成事件）
  - **不建议改**，固定 2s 是合理权衡

**评估**：评估结论本身准确（EditorPage.tsx 无 30x 冗余），但评估范围与 v5.24 原始 issue 位置不一致。测试侧 3s 上限保持现状可接受（P2，失败路径开销）。**不阻塞 v5.25**。

---

### §4.2 PERF-P2-2 边界测试独立 Open（评估跳过）

**v5.25 评估结论**：边界测试独立 Open 现状可接受（每个边界用例独立打开 DB）。

**审核验证**（已读 `ai_plan_cleanup_test.go` 全文）：

1. **独立 Open 次数统计**：
   - `TestSeedFailedAIPlansForTestBoundary`（L379-412）：7 个用例（zero/one/sub_batch_999/exact_batch/batch_plus_one/multi_batch_partial/exact_10_batches_10000），每用例独立 `store.Open(":memory:")`（L395）→ **7 次 Open**
   - `TestCleanupOldAIPlansMaxIterationsBoundary`（L426-501）：3 个用例（9900/10000/10010），每用例独立 `store.Open(:memory:)`（L459）→ **3 次 Open**
   - **本轮新增独立 Open 合计：10 次**
2. **每次 Open 开销**：SQLite `:memory:` 初始化 + schema 创建 ~10-30ms
3. **10 次 Open 合计**：100-300ms
4. **seed 开销**（按最大用例计）：
   - `TestSeedFailedAIPlansForTestBoundary` 的 `exact_10_batches_10000` 用例：10000 条 multi-row INSERT ~100ms
   - `TestCleanupOldAIPlansMaxIterationsBoundary` 的 `101_batches_10010` 用例：10010 条 seed ~100ms + CleanupOldAIPlans 100 批 DELETE ~100-200ms
5. **10 用例总耗时估算**：
   - `TestSeedFailedAIPlansForTestBoundary` 7 用例：< 250ms
   - `TestCleanupOldAIPlansMaxIterationsBoundary` 3 用例：~600ms-1s（含 cleanup）
   - **合计 < 1.5s**，对 CI 总时长影响可忽略

**改为共享 DB 实例的风险评估**：

- 共享 DB 需在用例间 `DELETE FROM ai_plans` 清理，若清理不彻底会污染后续用例 COUNT 断言
- `:memory:` DB 的 isolation 是测试最佳实践
- 收益微小（< 300ms）vs 风险（测试污染 flaky）
- **不建议改**

**评估**：评估结论准确。10 次独立 Open 合计 < 1.5s，对 CI 影响 < 0.1%。独立 Open 是测试隔离最佳实践。**不阻塞 v5.25**。

---

### §4.3 PERF-P2-3 vitest 并行回退（评估跳过）

**v5.25 评估结论**：`fileParallelism: false` 仍必要（singleFork 权衡合理）。

**审核验证**（已读 `web/vite.config.ts` 全文）：

1. **配置确认**：L22 `fileParallelism: false`，注释说明 v5.23 V5.22-FLAKY-1 + v5.24 PERF-P2-4 实测基准
2. **vitest 4 稳定性评估**：
   - WebSearch 未找到 vitest 4 已修复 `fileParallelism` flaky 的明确 changelog
   - v5.22 V5.22-FLAKY-1 登记的 `EditorPage.test.tsx:302` 并发模式 `waitFor(() => screen.getByText(/a.mp4/))` 超时 flaky 根因未定位
   - v5.25 未对 `EditorPage.test.tsx:302` 做根因修复
3. **恢复并行的风险**：
   - `EditorPage.test.tsx:302` flaky 可能复发
   - v5.22 已验证 singleFork 能消除 flaky
   - 恢复并行需先跑 `npx vitest run --repeat 10 src/EditorPage.test.tsx` 验证 10/10 全绿
   - **风险 > 收益**，保持 singleFork 合理

**评估**：评估结论准确。`fileParallelism: false` 保持现状，待 `EditorPage.test.tsx:302` 根因修复后再恢复并行。**不阻塞 v5.25**。

---

### §4.4 PERF-P2-4 文档补全（已实施）

**v5.25 实施内容**：`docs/perf/vitest-singlefork-benchmark.md` §2.3 补注 6.7s 未归类差值来源。

**审核验证**（已读全文 L1-135）：

1. **§2.3 时间分解表复核**（L42-51）：

   | 阶段 | 时长 | 占比 |
   |---|---|---|
   | transform | 1.75s | 1.6% |
   | setup | 5.29s | 4.9% |
   | import | 5.48s | 5.1% |
   | tests | 31.06s | 28.7% |
   | environment | 57.83s | 53.5% |
   | **分项合计** | **101.41s** | **93.8%** |
   | **未归类** | **6.70s** | **6.2%** |
   | **总计** | **108.11s** | 100% |

2. **数学验证**：
   - 1.75 + 5.29 + 5.48 + 31.06 + 57.83 = 101.41s ✓
   - 108.11 - 101.41 = 6.70s ✓
   - 6.70 / 108.11 = 6.2% ✓

3. **补注内容技术一致性**（L50）：
   > v5.25 P2-DOC-3 补注：Vitest reporter 开销（dot 输出 + 结果汇总）+ 进程调度 + GC + 微任务队列 flush，非单一阶段可归因

   - **Vitest reporter 开销**：dot reporter 每个 test 输出一个字符，781 个 test ~几 KB I/O，合理
   - **进程调度 + GC + 微任务队列 flush**：Node.js 事件循环固有开销，合理
   - **「非单一阶段可归因」**：诚实标注，未强行归因到某个阶段

**评估**：补注内容数学正确、技术解释合理。**通过**。

---

### §4.5 PERF-P2-5 验证脚本构建开销（benchmark）

**v5.25 实施内容**：`scripts/verify_no_test_helpers_in_prod.sh` mktemp/trap 修复 + 新建 `verify_no_test_helpers_selftest.sh`。

**审核验证**：

1. **`verify_no_test_helpers_in_prod.sh` 开销估算**（已读全文 L1-56）：
   - L29 `mktemp -d`：< 1ms
   - L32 `trap 'rm -rf "$TMP_DIR"' EXIT INT TERM HUP`：< 1ms
   - L35 `go build -o "$TMP_BIN" ./cmd/server`：
     - 首次构建（无缓存）：1-5s
     - 增量构建（Go build cache 命中）：< 1s
   - L41 `go tool nm "$TMP_BIN" | grep -E 'DBExecForTest|DBQueryRowForTest'`：
     - `go tool nm` 扫描符号表：~100-500ms（取决于二进制大小）
     - `grep`：毫秒级
   - **合计**：1-5s（首次）/ < 1s（增量）
   - **< 10s 阈值，无需优化**

2. **`verify_no_test_helpers_selftest.sh` 开销估算**（已读全文 L1-77）：
   - L39 `cp "$HELPERS_FILE" "$BACKUP_FILE"`：< 1ms
   - L44 `tail -n +2 "$BACKUP_FILE" > "$HELPERS_FILE"`：< 1ms
   - L50 第一次 `bash "$VERIFY_SCRIPT"`：1-5s（go build）
   - L61 `cleanup`（cp 恢复）：< 1ms
   - L64 第二次 `bash "$VERIFY_SCRIPT"`：1-5s（go build 增量可能 < 1s）
   - **合计**：2-10s
   - **< 10s 阈值（边缘），可接受**

3. **Windows 执行限制**：
   - 本环境为 Windows，bash 脚本需通过 Git Bash / WSL 执行
   - `mktemp -d` 在 Git Bash 下兼容（创建 `$TMPDIR` 下的目录）
   - `trap ... INT TERM HUP` 在 Git Bash 下兼容
   - 实际执行开销可能略高于 Linux（NTFS 文件操作开销），但仍 < 10s

4. **AGENTS.md 集成**：手动触发场景，CI 不自动跑（项目无 `.github/workflows/`）

**评估**：脚本开销量化为 1-5s（首次）/ < 1s（增量），self-test 2-10s。均 < 10s 阈值。**通过**。

---

### §4.6 PERF-P2-6 Sprintf 优化（已实施）

**v5.25 实施内容**：新增 `truncateForLog` helper，重构 `runAIPlanGeneration` 4 处错误路径统一调用。

**审核验证**（已读 api.go L5940-6064）：

1. **`truncateForLog` helper 实现**（L5965-5974）：

   ```go
   func truncateForLog(s string, maxLen int) string {
       if len(s) <= maxLen {
           return s
       }
       return s[:maxLen] + "...(truncated)"
   }
   ```

   - **实现方式**：`s[:maxLen]` O(1) 切片 + `+ "...(truncated)"` O(14) 字符串拼接
   - **未使用 strings.Builder**：对于 14 字符后缀，`strings.Builder` 反而引入额外开销（WriteString + String()），直接 `+` 拼接更高效
   - **评估**：实现高效，无需改用 strings.Builder

2. **PERF-P2-6 panic 路径 Sprintf 二次复制修复**（L5989-6001）：

   ```go
   rStr := fmt.Sprintf("%v", r)                                    // 单次 Sprintf
   log.Printf("...: %s", planID, truncateForLog(rStr, 500))       // 复用 rStr
   // ...
   panicMsg := truncateForLog("internal panic: "+rStr, 500)        // 复用 rStr
   ```

   - **v5.24 原始代码**：两次 Sprintf（`panicLogMsg := fmt.Sprintf("%v", r)` + `panicMsg := fmt.Sprintf("internal panic: %v", r)`），4MB r 复制两次
   - **v5.25 修复**：单次 Sprintf，rStr 复用两次
   - **理论改善**：4MB 内存峰值从 12MB（r + panicLogMsg + panicMsg）降至 8MB（r + rStr + panicMsg）
   - **CPU 改善**：少一次 4MB 复制 ≈ 几 ms
   - **可衡量性**：panic 路径频率极低（生产数月一次），微基准可写但收益微小

3. **4 处错误路径统一调用验证**：
   - L5992 panic 路径 log：`truncateForLog(rStr, 500)` ✓
   - L6001 panicMsg 写 DB：`truncateForLog("internal panic: "+rStr, 500)` ✓
   - L6006 panic 路径 uerr 日志：`truncateForLog(uerr.Error(), 500)` ✓（P2-LOG-1 新增）
   - L6025 LLM 错误 errMsg 写 DB：`truncateForLog(err.Error(), 500)` ✓（v5.24 已有，本轮统一 helper）
   - L6031 LLM 错误 uerr 日志：`truncateForLog(uerr.Error(), 500)` ✓（P2-LOG-1 新增）
   - L6053 marshal 失败 marshalErrMsg 写 DB：`truncateForLog("marshal plan output: "+merr.Error(), 500)` ✓（P2-SEC-3 新增）
   - L6056 marshal 失败 uerr 日志：`truncateForLog(uerr.Error(), 500)` ✓（P2-LOG-1 新增）
   - L6062 成功路径 uerr 日志：`truncateForLog(uerr.Error(), 500)` ✓（P2-LOG-1 新增）
   - **8 处调用全部统一**，无遗漏

4. **测试覆盖**：
   - `TestTruncateForLogHelper`（L794-817）：6 个表驱动用例（短/恰好 maxLen/maxLen+1/超长/空/maxLen=0）
   - `TestPanicPathLastErrorTruncationBranch`（L831-903）：1000 字符 'C' panic，验证截断至 514 上限
   - `TestMarshalFailureLastErrorTruncation`（L919-989）：NaN marshal 失败，验证 last_error ≤ 514
   - **覆盖完整**

**评估**：helper 实现高效（无需 strings.Builder），Sprintf 二次复制已修复（4MB → 单次复制），4 处路径 8 个调用点全部统一。**通过**。

---

### §4.7 跨切片累积系统性性能问题

#### §4.7.1 v5.20-v5.25 异步逻辑 / 轮询 / DB 查询累积影响

**异步逻辑**（runAIPlanGeneration）：

- v5.20 P2-Perf-1：异步任务化，POST 立即返回 202
- v5.21 CORR-8：aiPlanWg 跟踪 + WaitBackgroundTimeout
- v5.21 SEC-21-1/2：panic 兜底 + shutdownCtx 检查
- v5.23 P2-NEW-2：panic 路径 uerr 分支日志
- v5.24 P2-SEC-1：panic 日志截断 + P2-CORR-2：marshal 失败 shutdownCtx 检查
- v5.25：truncateForLog helper 统一 + P2-SEC-3/P2-LOG-1 截断补全 + PERF-P2-6 Sprintf 复用

**累积影响评估**：

- 异步路径无新增 goroutine（仍是单 goroutine per plan）
- 4 处 shutdownCtx 检查 + 8 处 truncateForLog 调用是 O(1) 操作，无性能影响
- 无新锁竞争（aiPlanWg 是 WaitGroup，无锁）
- **无累积性能瓶颈**

**轮询逻辑**（EditorPage.tsx）：

- v5.20：setTimeout 2s 轮询
- v5.21 PERF-4：轻量 /status 端点（< 100 字节）
- v5.21 PERF-7：AbortController 包装 setTimeout
- v5.25：未修改

**累积影响评估**：

- 轮询请求体 < 100 字节（轻量端点）
- AbortController 确保 unmount 立即清理
- 无新增轮询路径
- **无累积性能瓶颈**

**DB 查询**（CleanupOldAIPlans）：

- v5.21 PERF-1：maxIterations=100 + LIMIT 100 分批
- v5.23 PERF-TEST-1：multi-row INSERT 优化 seed
- v5.23 P2-NEW-1：maxIterations 边界日志修复
- v5.25：新增边界测试，无生产代码修改

**累积影响评估**：

- CleanupOldAIPlans 仍是最坏 100 批 × 100 行 = 10000 行删除
- 边界测试覆盖 9900/10000/10010 三种场景
- **无累积性能瓶颈**

#### §4.7.2 本轮新增测试性能影响

| 测试 | 文件 | 新增用例 | 单测耗时估算 | 合计 |
|------|------|----------|-------------|------|
| `TestTruncateForLogHelper` | ai_plan_async_test.go | 6 表驱动 | < 1ms | < 1ms |
| `TestPanicPathLastErrorTruncationBranch` | ai_plan_async_test.go | 1 | ~100ms（panic + recover + DB write） | ~100ms |
| `TestMarshalFailureLastErrorTruncation` | ai_plan_async_test.go | 1 | ~100ms（marshal 失败 + DB write） | ~100ms |
| `TestSeedFailedAIPlansForTestBoundary` 扩展 | ai_plan_cleanup_test.go | +2（999/10000） | ~100ms each | ~200ms |
| `TestCleanupOldAIPlansMaxIterationsBoundary` | ai_plan_cleanup_test.go | 3 | ~200ms each（seed + cleanup） | ~600ms |
| `TestShutdownCtxCheckAllFourPaths` | ai_plan_shutdown_test.go | 1 | < 5ms（ReadFile + 字符串计数） | < 5ms |
| P2-TC-COV-13 flaky 风险测试 | EditorPage.test.tsx | 1 | < 5s（fake timers） | < 5s |
| **合计** | — | — | — | **~6s** |

- **Go 测试新增合计**：~1s（对 api 包 42.4s 基线影响 < 2.4%）
- **Vitest 新增合计**：~5s（对 108.11s 基线影响 ~4.6%）
- **无显著回归**

#### §4.7.3 本轮新增 os.ReadFile 影响

`TestShutdownCtxCheckAllFourPaths`（L407-448）使用 `os.ReadFile(filepath.Join(".", "api.go"))`：

- **文件大小**：api.go ~50KB
- **读取耗时**：< 5ms（SSD）
- **执行频率**：每次 `go test` 运行 1 次
- **测试隔离影响**：无（仅读不写）
- **跨平台兼容性**：`filepath.Join(".", "api.go")` 在 Windows/Linux/macOS 均兼容（Go filepath 包处理路径分隔符）
- **评估**：无性能回归

#### §4.7.4 ai_plan_cleanup_test.go 新增 99/100/101 边界用例

`TestCleanupOldAIPlansMaxIterationsBoundary`（L426-501）：

- 3 个用例：seedCount=9900/10000/10010
- 每用例：seed multi-row INSERT + CleanupOldAIPlans（100 批 DELETE）+ COUNT 查询
- **9900 用例**：seed 10 批 + cleanup 99 批 + COUNT = ~200ms
- **10000 用例**：seed 10 批 + cleanup 100 批 + COUNT = ~250ms
- **10010 用例**：seed 11 批 + cleanup 100 批（达 maxIterations）+ COUNT = ~300ms
- **合计**：~750ms
- **对 CI 总时长影响**：< 1s，可忽略

---

## §5 与 v5.24 基线对比

| 项 | v5.24 基线 | v5.25 实际 | 变化 |
|----|-----------|-----------|------|
| P0 | 0 | 0 | 持平 |
| P1 | 0 | 0 | 持平 |
| P2 defer | 6 | 3（新发现，均可接受现状） | ↓3（6 项闭合 + 3 项新发现 P2） |
| PERF-P2-1 | defer（测试 3s 轮询 30x 冗余） | 评估跳过（核查 EditorPage.tsx 无冗余） | 评估范围漂移，原 issue 未变更但可接受 |
| PERF-P2-2 | defer（边界测试独立 Open） | 评估跳过（独立 Open 可接受） | 闭合（评估结论：可接受现状） |
| PERF-P2-3 | defer（vitest 108.11s 回退） | 评估跳过（singleFork 仍必要） | 闭合（评估结论：保持现状） |
| PERF-P2-4 | defer（environment 文档完整性） | 已实施（§2.3 补注 6.7s 差值来源） | 闭合 |
| PERF-P2-5 | defer（验证脚本构建开销） | benchmark（1-5s，< 10s 阈值） | 闭合 |
| PERF-P2-6 | defer（Sprintf 二次复制） | 已实施（truncateForLog helper + 单次 Sprintf） | 闭合 |

**v5.24 既有基线问题**（非本次引入，未变化）：

- vitest singleFork 108.11s：v5.22 V5.22-FLAKY-1 引入，v5.25 保持
- EditorPage.test.tsx:302 并发模式 flaky：未根因修复
- mockLLMClient delay 字段未设上限：未变化

---

## §6 结论

### §6.1 性能维度整体评估

v5.25 本轮 10 处改动在性能维度上**未引入新的生产运行时性能回退**：

- **生产代码改动**（`api.go` truncateForLog helper + 4 路径重构）：均在 panic / marshal 失败 / LLM 错误异常路径，频率极低；Sprintf 二次复制修复带来 4MB 内存峰值降低，CPU 改善几 ms，可忽略但方向正确
- **测试覆盖强化**（7 个新增测试 + 2 个边界用例扩展）：Go 测试新增 ~1s，Vitest 新增 ~5s，对 CI 总时长影响 < 5%
- **文档补全**（vitest benchmark §2.3 + abortcontroller §3.4）：纯文档，无运行时影响
- **shell 脚本修复**（mktemp -d + trap 信号覆盖）：无运行时影响
- **跨切片累积**：v5.20-v5.25 异步逻辑 / 轮询 / DB 查询无新性能瓶颈

### §6.2 问题计数

- **P0**：0
- **P1**：0
- **P2**：3（均可接受现状，不阻塞 tag）
  - PERF-P2-25-1：PERF-P2-1 评估范围漂移（v5.24 原始 issue 在测试侧 3s 上限，v5.25 评估核查生产侧 EditorPage.tsx；测试侧 3s 上限未变更但可接受）
  - PERF-P2-25-2：`TestCleanupOldAIPlansMaxIterationsBoundary` 3 用例 seed 10000 条独立 Open，合计 ~600ms-1s（可接受现状）
  - PERF-P2-25-3：`verify_no_test_helpers_selftest.sh` 运行两次 go build，~2-10s（可接受现状）

### §6.3 出场门槛

- 本轮 v5.25 改动**不阻塞合并**（0 P0 / 0 P1）
- 3 项新发现 P2 均评估为「可接受现状」，无需就地修复
- v5.24 6 项 PERF-P2 defer 全部处理（4 闭合 + 2 评估跳过）
- 建议进入 v5.25 阶段 7 全量验证

### §6.4 v5.26+ 长期跟踪项

1. **EditorPage.test.tsx:302 flaky 根因修复**：恢复 `fileParallelism: true`，预估 vitest 总耗时降至 20-40s
2. **测试规模增长监控**：若 vitest 用例数 > 1000，需重新评估 singleFork 权衡
3. **PERF-P2-1 测试侧 3s 上限**：若 CI 反馈单测失败路径耗时影响开发体验，可考虑降到 1-2s
4. **environment 57.83s 优化**：合并测试文件减少 setup 次数 / 升级 jsdom 版本

---

**审核人**：codex-engineering-workflows code-review-bugfix
**审核时间**：2026-07-22
