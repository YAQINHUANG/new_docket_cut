# v5.26 性能维度对抗审核报告

- **版本**：v5.26（v5.25 8 项 P2 defer 收尾 + 测试覆盖强化 + 脚本健壮性修复）
- **维度**：性能（CPU / 内存 / I/O / 锁竞争 / 批处理 / 测试运行时间）
- **审核方法**：对抗性审核（结构化分级 + 系统化排查），参照 `docs/superpowers/audit-checklist.md` §2.3 性能维度 checklist
- **审核范围**：v5.26 本轮 4 处实际改动（详见 §1），全部为测试代码 + 脚本健壮性修复，**无生产代码变更**
- **审核人**：v5.26 性能维度对抗审核员
- **审核时间**：2026-07-22

---

## §1 审核范围

### 1.1 本轮实际改动清单（4 项）

| # | 文件 | 改动 | 性能相关性 |
|---|------|------|-----------|
| 1 | `internal/api/ai_plan_async_test.go` L1032-1156（新增 TestPanicPathLogTruncation）+ L1008-1029（TestMarshalFailureLastErrorTruncation 追加 TC-2 单元断言）+ L273-281/L930-936/L1042-1046（TC-7 覆盖矩阵注释） | TC-1：用 `log.SetOutput(&logBuf)` 捕获 panic 路径 log.Printf 输出，验证 r 被 truncateForLog 截断至 514；TC-2：在 TestMarshalFailureLastErrorTruncation 末尾追加直接调用 `truncateForLog` 的 600 字符单元断言；TC-7：3 处覆盖矩阵注释 | 低（单测 < 5s；600 字符 strings.Repeat + 514 字符 logBuf 内存 < 2KB） |
| 2 | `internal/api/ai_plan_shutdown_test.go` L412-465（P2-CORR-v5.25-1）+ L406-411（TC-7 注释） | 计数逻辑从 `strings.Count(funcBody, ...)` 改为 `strings.Split` + 逐行 `for range` + 跳过 `//` 注释行后再 `strings.Count` | 低（funcBody ~3-5KB，~80 行；旧实现单次 O(n) 扫描，新实现 O(n) + ~80 行临时 string header 分配，差异 < 1µs / < 6KB） |
| 3 | `scripts/verify_no_test_helpers_selftest.sh` L37-48（cleanup cp 错误检测 + rm 移入 cp 成功分支）+ L54（步骤 1 备份 cp 错误检测）+ L57-63（tail → sed 精确匹配） | P2-CORR-NEW-2 + P2-V26-SEC-1：cleanup 增加返回值检测；P2-CORR-v5.25-2 + P2-CORR-NEW-1：`tail -n +2` → `sed '/^\/\/go:build test$/d'` 精确删除 | 无（shell 脚本修复，运行频率手动触发，文件 < 5KB） |
| 4 | `web/src/EditorPage.test.tsx` L668-699（新增 TC-5 测试） | P2-V25-TC-5：新增显式断言 failed 状态文案同时含「失败」+「重试」两个关键词，守住文案契约 | 低（fake timers 推进 2000ms，真实耗时 ~50-200ms；对 vitest 108.11s 基线影响 < 0.2%） |

### 1.2 审核基线

- v5.25 性能维度基线（`docs/review-v5.25-adversarial-performance.md`）：**0 P0 / 0 P1 / 3 P2 可接受现状**
  - PERF-P2-25-1：PERF-P2-1 评估范围漂移（可接受现状）
  - PERF-P2-25-2：`TestCleanupOldAIPlansMaxIterationsBoundary` 3 用例 seed 10000 条独立 Open，合计 ~600ms-1s（可接受现状）
  - PERF-P2-25-3：`verify_no_test_helpers_selftest.sh` 运行两次 go build，~2-10s（可接受现状）
- v5.24 既有基线问题（非本次引入）：vitest singleFork 108.11s / EditorPage.test.tsx:302 并发模式 flaky / mockLLMClient delay 字段未设上限
- 本轮目标：闭合 v5.25 8 项 P2 defer 中的剩余测试覆盖项（TC-1 / TC-2 / TC-5 / TC-7 + 脚本健壮性）

---

## §2 审核方法

1. **读取基线报告**：`docs/review-v5.25-adversarial-performance.md`（3 项 P2 + 4 项长期跟踪项）
2. **读取本轮修改文件**：
   - `internal/api/ai_plan_async_test.go` 全文（重点 L273-281 / L930-1030 / L1032-1156）
   - `internal/api/ai_plan_shutdown_test.go` 全文（重点 L390-478）
   - `scripts/verify_no_test_helpers_selftest.sh` 全文
   - `web/src/EditorPage.test.tsx` TC-5 段落（L668-699）
   - `internal/api/api.go` L5986 / L5995 / L6019 / L6037 / L6047（确认 runAIPlanGeneration 函数体大小 + 4 处 shutdownCtx.Err() 调用）
3. **逐项性能对抗审核**：
   - §3.1 行扫描计数 vs strings.Count 的复杂度与分配差异
   - §3.2 log.SetOutput(&logBuf) 的内存使用与全局状态竞争
   - §3.3 strings.Repeat("X", 600) 内存分配峰值
   - §3.4 sed vs tail 的 I/O 性能差异
   - §3.5 TC-5 新增测试对 vitest 总执行时间的影响
4. **跨切片累积系统性问题排查**：v5.20-v5.26 异步逻辑 / 轮询 / DB 查询 / 日志捕获累积影响
5. **不修改代码**，仅审核并报告

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

**无 P0。** 本轮 4 处改动全部为测试代码 + 脚本健壮性修复，**无生产代码变更**，不存在生产性能回退、资源耗尽、锁竞争恶化或测试阻塞的风险。

### §3.2 P1 问题（tag 前必修，配套回归测试）

**无 P1。** 所有可观察到的问题均为测试运行时间的微小增量或测试内部分配的临时内存，不影响生产运行时性能与测试稳定性。

### §3.3 P2 问题（可接受现状或 defer）

| ID | 描述 | 评估 |
|----|------|------|
| PERF-P2-26-1 | `TestShutdownCtxCheckAllFourPaths` 计数逻辑从 `strings.Count` 改为 `strings.Split` + 逐行 `for range` + 跳过注释行，新增 ~80 个 string header 临时分配（~3-6KB） | 可接受现状（详见 §4.1） |
| PERF-P2-26-2 | TC-5 新增测试为 vitest 套件新增 ~50-200ms 真实耗时，对 108.11s 基线影响 < 0.2% | 可接受现状（详见 §4.5） |

---

## §4 详细审核记录

### §4.1 PERF-P2-26-1 行扫描计数 vs strings.Count（可接受现状）

**位置**：`internal/api/ai_plan_shutdown_test.go` L445-465

**v5.25 旧实现**（已被 v5.26 替换）：

```go
count := strings.Count(funcBody, "s.shutdownCtx.Err()")
```

**v5.26 新实现**：

```go
lines := strings.Split(funcBody, "\n")
codeCount := 0
for _, line := range lines {
    trimmedLine := strings.TrimSpace(line)
    if strings.HasPrefix(trimmedLine, "//") {
        continue
    }
    codeCount += strings.Count(line, "s.shutdownCtx.Err()")
}
```

**性能差异分析**：

| 维度 | 旧实现（strings.Count） | 新实现（行扫描） | 差异 |
|------|------------------------|------------------|------|
| 时间复杂度 | O(n)，n = len(funcBody) | O(n)（Split O(n) + 遍历 O(n) + 每行 Count O(len(line))，合计 O(n)） | 渐近相同 |
| 实际扫描次数 | 1 次全量扫描 | 2 次全量扫描（Split + per-line Count） | ~2x 常数因子 |
| 内存分配 | 0 次（Count 不分配） | 1 次 slice 分配（~80 个 string header） | +~3-6KB 临时分配 |
| GC 压力 | 无 | 1 个 slice 待回收 | 微小 |

**funcBody 实际大小评估**：

- `runAIPlanGeneration` 函数体：api.go L5986-6064，~80 行，~3-5KB 源码
- `strings.Split` 产生 ~80 个 string header（每个 16 字节 on 64-bit）= ~1.3KB slice
- 加上 slice 底层数组 + 临时字符串引用，峰值 ~3-6KB

**实际耗时差异**：

- 旧实现：~1-5µs（O(n) 单次扫描 3-5KB）
- 新实现：~3-10µs（Split + 遍历 + 每行 Count）
- 差异：< 10µs，对 `go test` 总时长影响可忽略

**为何不建议回退**：

1. **正确性优先**：旧实现的脆弱性（注释中的字面量被计入）会导致测试假绿——若未来有人误删某一路径的真实检查，只要注释还在，count 仍 ≥ 4，测试不会发现回归。这是 v5.26 P2-CORR-v5.25-1 修复的核心动机。
2. **性能差异微小**：< 10µs / < 6KB，且仅在 `go test` 运行 TestShutdownCtxCheckAllFourPaths 时执行 1 次。
3. **可衡量性**：差异远小于 Go testing 框架本身的 overhead（~1ms/test）。

**评估**：行扫描虽引入 ~3-6KB 临时分配和 ~2x 常数因子，但差异 < 10µs / < 6KB，且换来测试正确性提升（避免注释字面量假绿）。**可接受现状，不建议回退**。

---

### §4.2 log.SetOutput(&logBuf) 内存与全局状态竞争

**位置**：`internal/api/ai_plan_async_test.go` L1070-1078（TestPanicPathLogTruncation）

**实现**：

```go
var logBuf strings.Builder
origOut := log.Writer()
origFlags := log.Flags()
log.SetOutput(&logBuf)
log.SetFlags(0)
t.Cleanup(func() {
    log.SetOutput(origOut)
    log.SetFlags(origFlags)
})
```

**内存分析**：

| 项 | 大小估算 | 说明 |
|---|---------|------|
| `strings.Repeat("X", 600)` | 600 字节 | panic message 构造 |
| `fmt.Sprintf("%v", r)` 内部 rStr | 600 字节 | panic recover 后的字符串形式 |
| `truncateForLog(rStr, 500)` 返回值 | 514 字节 | 500 截断 + 14 后缀 |
| logBuf 实际写入内容 | ~550-600 字节 | 前缀 "runAIPlanGeneration panic planID=N: "（~35 字符）+ 514 字符 r 部分 |
| logBuf 底层 []byte 容量 | ~1-2KB | strings.Builder 指数扩容，最终容量略大于写入量 |
| **峰值内存** | **~2-3KB** | rStr + truncateForLog 返回 + logBuf 内容同时存活的瞬间 |

**全局状态竞争分析**：

- `log` 包默认 logger 是全局 singleton
- 本测试未调用 `t.Parallel()`，Go testing 在包内默认串行执行
- 既有 `TestPanicPathUpdateAIPlanResultErrorLogged`（L746-755）使用相同模式，v5.25 已审核通过
- `t.Cleanup` 保证 log.SetOutput 在测试结束时恢复 origOut
- **无并发竞争风险**

**潜在泄漏评估**：

- `logBuf` 是局部变量，测试结束后被 GC 回收
- `origOut` / `origFlags` 在 t.Cleanup 中恢复，不影响后续测试
- httptest.Server 通过 `testServerWithLLM` 内部 t.Cleanup 注册清理
- **无内存泄漏 / 无 goroutine泄漏**

**评估**：logBuf 峰值 ~2-3KB，远小于 v5.25 PERF-P2-6 修复前 panic 路径的 4MB r 复制峰值。全局状态在串行测试下无竞争。**通过**。

---

### §4.3 strings.Repeat("X", 600) 内存分配

**位置**：

- `internal/api/ai_plan_async_test.go` L1050（TestPanicPathLogTruncation）
- `internal/api/ai_plan_async_test.go` L1015（TestMarshalFailureLastErrorTruncation TC-2 单元断言）

**分配分析**：

| 调用点 | 字符串 | 大小 | 存活期 |
|--------|--------|------|--------|
| L1050 `longPanicMsg := strings.Repeat("X", 600)` | "X" × 600 | 600 字节 | 整个测试函数（~100-200ms） |
| L1015 `longMerrStr := strings.Repeat("X", 600)` | "X" × 600 | 600 字节 | TC-2 断言段（< 1ms） |
| L1016 `"marshal plan output: " + longMerrStr` | 拼接结果 | 621 字节 | 临时（传入 truncateForLog） |
| L1016 `truncateForLog(..., 500)` 返回值 | 截断结果 | 514 字节 | 临时（用于断言） |

**峰值内存**：

- TestPanicPathLogTruncation：~1.5KB（longPanicMsg + rStr + logBuf）
- TC-2 单元断言：~1.7KB（longMerrStr + 拼接 + 截断结果）
- 均在测试函数栈帧 + 短期 GC 存活，无累积

**与 v5.25 基线对比**：

- v5.25 TestPanicPathLastErrorTruncationBranch 用 `strings.Repeat("C", 1000)` = 1000 字节
- v5.25 TestPanicPathLastErrorTruncation 用 `strings.Repeat("A", 600)` = 600 字节
- v5.26 新增的 600 字符 'X' 与既有模式一致，无新增风险

**评估**：600 字节分配微小，且与 v5.25 既有测试模式一致。**通过**。

---

### §4.4 sed vs tail 的 I/O 性能差异

**位置**：`scripts/verify_no_test_helpers_selftest.sh` L62

**v5.25 旧实现**（已被 v5.26 替换）：

```bash
tail -n +2 "$BACKUP_FILE" > "$HELPERS_FILE"
```

**v5.26 新实现**：

```bash
sed '/^\/\/go:build test$/d' "$BACKUP_FILE" > "$HELPERS_FILE"
```

**I/O 性能分析**：

| 维度 | tail -n +2 | sed '/pattern/d' | 差异 |
|------|-----------|------------------|------|
| I/O 模型 | 流式读取，从第 2 行开始输出 | 流式读取，逐行匹配正则，不匹配行输出 | 均为 O(n) 流式 |
| 单行处理开销 | 行计数 + 输出 | 正则编译 + 行匹配 + 输出 | sed 略重 |
| 文件大小 | `store_test_helpers.go` ~1-5KB | 同左 | 微小 |
| 实际耗时 | < 1ms | < 1ms | < 1ms 差异 |

**为何性能差异可忽略**：

1. **文件极小**：`internal/store/store_test_helpers.go` 是 Go 测试辅助文件，典型大小 1-5KB（< 100 行）
2. **单次执行**：selftest 脚本仅在手动触发时运行 1 次，非 CI 高频路径
3. **sed 正则开销**：sed 对 `^\/\/go:build test$` 模式编译为 DFA，单次编译后逐行匹配为 O(len(line))，对 < 100 行文件总开销 < 1ms

**正确性收益**：

- `tail -n +2` 假设第一行就是 `//go:build test` tag，若文件首行是空行/版权注释/其他内容，会误删非目标行
- `sed '/^\/\/go:build test$/d'` 精确匹配整行，无论该行在文件什么位置都能正确删除，且不会误删其他行
- 这是 P2-CORR-v5.25-2 + P2-CORR-NEW-1 的核心动机

**cleanup() cp 错误检测性能影响**：

- L37-48 cleanup 函数新增 cp 返回值检测：`if cp "$BACKUP_FILE" "$HELPERS_FILE"; then ...`
- 这是纯错误处理逻辑，无 I/O 性能影响
- L54 步骤 1 备份 cp 错误检测：`cp ... || { ...; cleanup; exit 1; }`
- 同样是错误处理，无性能影响

**评估**：sed 与 tail 对 < 5KB 文件的 I/O 差异 < 1ms，且 sed 提供精确匹配的正确性收益。**通过**。

---

### §4.5 TC-5 新增测试对 vitest 总执行时间的影响

**位置**：`web/src/EditorPage.test.tsx` L674-699

**测试结构**：

```tsx
it("v5.26 P2-V25-TC-5: failed 文案显式含「失败」+「重试」两个关键词", async () => {
    // mock 设置 + render + click button
    vi.useFakeTimers();
    await act(async () => { fireEvent.click(btn); });
    await act(async () => { await vi.advanceTimersByTimeAsync(2000); });
    vi.useRealTimers();
    // 断言 toContain("失败") + toContain("重试")
});
```

**耗时分析**：

| 阶段 | 耗时估算 | 说明 |
|------|---------|------|
| mock 设置 + render | ~20-50ms | React Testing Library render + jsdom 初始化 |
| fireEvent.click | ~5-10ms | 同步事件派发 |
| advanceTimersByTimeAsync(2000) | ~10-30ms 真实时间 | fake timers 虚拟推进 2s，真实耗时仅 microtask flush |
| waitFor / findByText | ~20-50ms | DOM 查询 + 断言 |
| vi.useRealTimers 切换 | < 1ms | 计时器切换 |
| **单测合计** | **~50-200ms** | 与 sibling 测试 "轮询返回 failed"（L640-666）相当 |

**对 vitest 基线影响**：

| 基线 | v5.25 实测 | v5.26 新增 | 占比 |
|------|-----------|-----------|------|
| vitest singleFork 总耗时 | 108.11s | +50-200ms | < 0.2% |
| 用例数 | 781（v5.25 估算） | +1 | +0.13% |
| environment 阶段 | 57.83s | 不变 | — |
| tests 阶段 | 31.06s | +50-200ms | < 0.6% |

**与既有 sibling 测试的重复性评估**：

- 既有测试 "轮询返回 failed"（L640-666）用 regex `/AI 计划生成失败：LLM timeout/` 匹配
- TC-5 用 `toContain("失败")` + `toContain("重试")` 双关键词断言
- 两者覆盖点不同：既有测试隐式覆盖「失败」但未显式断言「重试」；TC-5 守住「可重试」文案契约
- **不是冗余测试**，TC-5 有独立的防回归价值（防止「，可重试」后缀被误删）

**fake timers 风险评估**：

- TC-5 使用 `vi.useFakeTimers()` + `vi.advanceTimersByTimeAsync(2000)` + `vi.useRealTimers()`
- 与既有 sibling 测试（L640-666）模式完全一致
- v5.22 V5.22-FLAKY-1 登记的 flaky 在 L302（并发模式 waitFor），与 TC-5 的 fake timers 模式无关
- singleFork 配置下 TC-5 不会触发 flaky

**评估**：TC-5 新增 ~50-200ms 真实耗时，对 108.11s 基线影响 < 0.2%，且有独立防回归价值。**可接受现状**。

---

### §4.6 跨切片累积系统性性能问题

#### §4.6.1 v5.20-v5.26 异步逻辑 / 轮询 / DB 查询 / 日志捕获累积影响

**异步逻辑**（runAIPlanGeneration）：

- v5.20-v5.25 累积：异步任务化 + aiPlanWg 跟踪 + panic 兜底 + shutdownCtx 4 路径检查 + truncateForLog helper 统一 + Sprintf 单次复制
- v5.26：**无生产代码变更**，仅测试覆盖强化（TC-1 log 路径截断 + TC-2 marshal 截断分支单元断言）

**累积影响评估**：

- 异步路径无新增 goroutine
- truncateForLog 8 处调用均为 O(1) 操作
- 无新锁竞争
- **无累积性能瓶颈**

**轮询逻辑**（EditorPage.tsx）：

- v5.20-v5.25 累积：setTimeout 2s + 轻量 /status 端点 + AbortController 包装
- v5.26：**无生产代码变更**，仅 TC-5 新增文案契约断言

**累积影响评估**：

- 轮询请求体 < 100 字节（轻量端点）
- AbortController 确保 unmount 立即清理
- TC-5 不触发新轮询路径，仅断言既有 failed 文案
- **无累积性能瓶颈**

**DB 查询**（CleanupOldAIPlans）：

- v5.20-v5.25 累积：maxIterations=100 + LIMIT 100 分批 + multi-row INSERT seed
- v5.26：**无 DB 查询变更**

**日志捕获**（测试侧）：

- v5.24 TestPanicPathUpdateAIPlanResultErrorLogged：首次引入 `log.SetOutput(&logBuf)` 模式
- v5.26 TestPanicPathLogTruncation：第二次使用同模式
- 两次使用均在串行测试下，无并发竞争
- logBuf 峰值均 < 3KB
- **无累积风险**

#### §4.6.2 本轮新增测试性能影响

| 测试 | 文件 | 新增用例 | 单测耗时估算 | 合计 |
|------|------|----------|-------------|------|
| `TestPanicPathLogTruncation` | ai_plan_async_test.go | 1 | ~100-200ms（panic + recover + DB write + logBuf 断言） | ~100-200ms |
| `TestMarshalFailureLastErrorTruncation` TC-2 段 | ai_plan_async_test.go | +3 断言（追加） | < 1ms（直接调用 truncateForLog） | < 1ms |
| TC-5 | EditorPage.test.tsx | 1 | ~50-200ms（fake timers） | ~50-200ms |
| **合计** | — | — | — | **~150-400ms** |

- **Go 测试新增合计**：~100-200ms（对 api 包 42.4s 基线影响 < 0.5%）
- **Vitest 新增合计**：~50-200ms（对 108.11s 基线影响 < 0.2%）
- **无显著回归**

#### §4.6.3 本轮新增 strings.Repeat / strings.Split 分配影响

| 调用点 | 分配 | 大小 | 存活期 |
|--------|------|------|--------|
| TestPanicPathLogTruncation L1050 | `strings.Repeat("X", 600)` | 600 字节 | ~100-200ms |
| TestMarshalFailureLastErrorTruncation L1015 | `strings.Repeat("X", 600)` | 600 字节 | < 1ms |
| TestShutdownCtxCheckAllFourPaths L457 | `strings.Split(funcBody, "\n")` | ~80 string header + slice | < 10µs |
| **合计峰值** | — | **< 5KB** | 全部短期 GC 回收 |

- 全部为测试内局部变量，无跨测试泄漏
- GC 压力可忽略

---

## §5 与 v5.25 基线对比

| 项 | v5.25 基线 | v5.26 实际 | 变化 |
|----|-----------|-----------|------|
| P0 | 0 | 0 | 持平 |
| P1 | 0 | 0 | 持平 |
| P2 | 3（均可接受现状） | 2（均可接受现状） | ↓1（v5.25 3 项 P2 中 PERF-P2-25-1/2/3 均保持现状，v5.26 新发现 2 项 P2） |
| 生产代码改动 | api.go truncateForLog helper + 4 路径重构 | **无** | ↓（v5.26 纯测试 + 脚本） |
| Go 测试新增耗时 | ~1s | ~100-200ms | ↓（v5.26 新增测试更轻量） |
| Vitest 新增耗时 | ~5s | ~50-200ms | ↓（v5.26 仅 1 个 fake timer 测试） |
| 临时内存分配 | 4MB panic r 复制修复 | < 5KB 测试内分配 | ↓（v5.26 无大分配） |

**v5.25 既有 P2 项追踪**：

- PERF-P2-25-1（PERF-P2-1 评估范围漂移）：v5.26 未触及，保持现状
- PERF-P2-25-2（边界测试独立 Open ~600ms-1s）：v5.26 未触及，保持现状
- PERF-P2-25-3（selftest 脚本两次 go build ~2-10s）：v5.26 修复了 selftest 脚本的 cp/tail/sed 健壮性，但 go build 次数未变，保持现状

**v5.24 既有基线问题**（非本次引入，未变化）：

- vitest singleFork 108.11s：v5.22 V5.22-FLAKY-1 引入，v5.26 保持
- EditorPage.test.tsx:302 并发模式 flaky：未根因修复
- mockLLMClient delay 字段未设上限：未变化

---

## §6 结论

### §6.1 性能维度整体评估

v5.26 本轮 4 处改动在性能维度上**未引入任何生产运行时性能回退**（无生产代码变更），且对测试运行时间的影响 < 0.5%：

- **测试覆盖强化**（TestPanicPathLogTruncation + TC-2 单元断言 + TC-5 文案契约）：Go 测试新增 ~100-200ms，Vitest 新增 ~50-200ms，对 CI 总时长影响 < 0.5%
- **测试正确性提升**（P2-CORR-v5.25-1 行扫描）：新增 ~3-6KB 临时分配 + < 10µs 耗时，换来避免注释字面量假绿的正确性收益
- **脚本健壮性修复**（sed 精确匹配 + cp 错误检测）：I/O 差异 < 1ms，无运行时影响
- **跨切片累积**：v5.20-v5.26 异步逻辑 / 轮询 / DB 查询 / 日志捕获无新性能瓶颈

### §6.2 问题计数

- **P0**：0
- **P1**：0
- **P2**：2（均可接受现状，不阻塞 tag）
  - PERF-P2-26-1：`TestShutdownCtxCheckAllFourPaths` 行扫描计数新增 ~3-6KB 临时分配 + < 10µs 耗时（可接受现状，正确性收益 > 性能成本）
  - PERF-P2-26-2：TC-5 新增测试对 vitest 基线影响 < 0.2%（可接受现状，有独立防回归价值）

### §6.3 出场门槛

- 本轮 v5.26 改动**不阻塞合并**（0 P0 / 0 P1）
- 2 项新发现 P2 均评估为「可接受现状」，无需就地修复
- v5.25 3 项 P2 保持现状（未触及）
- 建议进入 v5.26 阶段 7 全量验证

### §6.4 v5.27+ 长期跟踪项

1. **EditorPage.test.tsx:302 flaky 根因修复**（继承自 v5.25）：恢复 `fileParallelism: true`，预估 vitest 总耗时降至 20-40s
2. **测试规模增长监控**（继承自 v5.25）：若 vitest 用例数 > 1000，需重新评估 singleFork 权衡
3. **PERF-P2-1 测试侧 3s 上限**（继承自 v5.25）：若 CI 反馈单测失败路径耗时影响开发体验，可考虑降到 1-2s
4. **environment 57.83s 优化**（继承自 v5.25）：合并测试文件减少 setup 次数 / 升级 jsdom 版本
5. **行扫描计数模式推广**（v5.26 新增）：若未来其他源码结构验证测试需要类似计数，可考虑抽取 `countCodeLinesContaining(substr, src)` helper 复用行扫描逻辑，避免重复实现

---

**审核人**：v5.26 性能维度对抗审核员
**审核时间**：2026-07-22
