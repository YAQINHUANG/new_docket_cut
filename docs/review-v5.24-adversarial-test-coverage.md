# v5.24 阶段 1-2 改动测试覆盖维度对抗审核报告

- **报告版本**：V1
- **审核范围**：v5.24 阶段 1-2 改动 11 个文件（P2-SEC-1 panic 日志截断 + P2-CORR-2 marshal 失败 shutdownCtx 检查 + 闭环 v5.23 测试覆盖维度 6 项 P2 defer + 新增 verify_no_test_helpers_in_prod.sh / test:stress 脚本 / benchmark 文档）
- **审核维度**：测试覆盖（Test Coverage）
- **审核方法**：codex-engineering-workflows `code-review-bugfix` 工作流 + `code-review-and-quality` 专项 + `docs/superpowers/audit-checklist.md` §2.4 测试覆盖维度 checklist
- **审核人**：codex-engineering-workflows code-review-bugfix
- **审核时间**：2026-07-21

---

## 1. 概述

v5.24 阶段 1-2 是 v5.23 测试覆盖维度审核登记的 10 项 P2 defer 的闭环版本，改动文件 11 个，其中 5 个为测试相关文件、1 个为生产代码修复（`api.go`）、1 个为新增验证脚本、4 个为文档/配置。本报告以「测试覆盖维度」对抗视角审核：

- **修复点是否被测试覆盖**（P2-SEC-1 / P2-CORR-2）
- **新增测试是否覆盖正向 + 反向 + 边界 + 错误路径**（P2-TC-COV-2 / 6 / 9）
- **既有测试是否与新测试形成回归网**（P2-TC-COV-5 / 7）
- **断言强度是否足以阻止静默跳过与未来回归**（P2-TC-COV-9 全等断言 / P2-TC-COV-7 日志强断言）
- **测试隔离与 flaky 风险**（P2-TC-COV-2 mock delay + st.Close 时序）
- **辅助脚本与文档的可验证性**（verify_no_test_helpers_in_prod.sh / test:stress / benchmark 文档）

**审核结论**：v5.24 修复方向正确，新增测试在正向 + 反向 + 边界覆盖上较 v5.23 显著加强（P2-TC-COV-5 从宽松 529 收紧到 514、P2-TC-COV-7 加 3 项日志断言、P2-TC-COV-9 加全等断言、P2-TC-COV-6 补 helper 边界测试、P2-TC-COV-2 补 uerr 分支测试、P2-TC-COV-3 补 SEC-22-1 验证脚本、P2-TC-COV-8 补 test:stress 脚本、P2-TC-COV-10 补 poll 间隔耦合注释）。未发现 P0/P1 级测试覆盖缺陷。**8 项 P2 集中在「P2-SEC-1 日志截断分支无测试」「P2-CORR-2 shutdownCtx 已取消路径未覆盖」「P2-TC-COV-2 flaky 风险」「P2-TC-COV-1 仍未闭环」「verify 脚本 Windows 兼容性与独立测试缺失」「P2-TC-COV-6 边界遗漏 count=999」「TestMarshalFailure 与既有测试重叠」七类**。所有 P2 均不阻塞 v5.24 发布，建议在 v5.25+ 闭环。

---

## 2. 审核范围

### 2.1 改动文件清单

| # | 文件 | 改动类型 | 测试覆盖审核点 |
|---|------|---------|---------------|
| 1 | `internal/api/ai_plan_shutdown_test.go` | 新增 `TestMarshalFailureWritesFailedStatus` 测试 + `math` import | P2-CORR-2 修复验证（marshal 失败路径写入 status='failed'） |
| 2 | `internal/api/ai_plan_async_test.go` | P2-TC-COV-5（529→514 强断言）+ P2-TC-COV-9（全等断言）+ P2-TC-COV-2（新增 `TestPanicPathUpdateAIPlanResultErrorLogged`）+ `log` import | uerr 分支覆盖、截断断言强度、全等断言正确性 |
| 3 | `internal/api/ai_plan_cleanup_test.go` | P2-TC-COV-6（新增 `TestSeedFailedAIPlansForTestBoundary`）+ P2-TC-COV-7（日志强断言） | helper 边界完整性、日志反向断言强度 |
| 4 | `internal/api/api.go` 行 5960-6050 | P2-SEC-1（panic 日志截断）+ P2-CORR-2（marshal 失败 shutdownCtx 检查） | 日志截断分支覆盖、shutdownCtx 取消路径覆盖 |
| 5 | `web/src/EditorPage.test.tsx` 行 782-791 | P2-TC-COV-10 注释（poll 间隔耦合说明） | 注释准确性、耦合说明完整性 |
| 6 | `CHANGELOG.md` 顶部 | P2-DOC-2 注释（测试命令变更提示） | 文档准确性 |
| 7 | `web/vite.config.ts` 行 12-22 | PERF-P2-4 实测基准数据注释 | 注释与 benchmark 文档一致性 |
| 8 | `docs/perf/vitest-singlefork-benchmark.md` | 新增 benchmark 文档 | 文档完整性、回退决策可操作性 |
| 9 | `web/package.json` | 新增 `test:stress` 脚本 | 脚本可用性、AGENTS.md 集成 |
| 10 | `AGENTS.md` 行 154-165 | test:stress + verify_no_test_helpers_in_prod.sh 集成 | 文档完整性、Windows 兼容性提示 |
| 11 | `scripts/verify_no_test_helpers_in_prod.sh` | 新增 SEC-22-1 验证脚本 | 脚本正确性、独立测试、Windows 兼容性 |

### 2.2 审核方法

1. 通读 11 个改动文件全文 + 关联生产代码（`api.go:5972-6053` / `store.go:2177-2198` / `store_test_helpers.go`）
2. 对每个修复点列出「应覆盖的分支清单」
3. 用 Grep / Read 在 `internal/api/`、`internal/store/`、`web/src/`、`scripts/` 中搜索对应测试
4. 对每个新增测试手工 trace 执行路径，验证断言强度与时序耦合
5. 验证 verify_no_test_helpers_in_prod.sh 脚本逻辑（build + nm + grep）+ 路径正确性 + Windows 兼容性
6. 按 P0（阻塞发布）/ P1（必须修复）/ P2（建议修复）分级

---

## 3. 审核发现汇总

| 级别 | 计数 | 说明 |
|------|------|------|
| P0 | **0** | 无阻塞发布问题 |
| P1 | **0** | 无必须修复问题 |
| P2 | **8** | 日志截断分支未覆盖 1 项 / shutdownCtx 路径未覆盖 1 项 / flaky 风险 1 项 / 既有 defer 项未闭环 1 项 / 脚本兼容性与独立测试 2 项 / 边界遗漏 1 项 / 测试重叠 1 项 |
| **合计** | **8** | 全部为 P2，建议 v5.25+ 闭环 |

### 3.1 P2 问题分布

| 类别 | P2 编号 | 简述 |
|------|---------|------|
| 日志截断分支未覆盖 | P2-TC-COV-11 | P2-SEC-1 panic 日志截断（`panicLogMsg > 500`）分支无任何测试覆盖 |
| shutdownCtx 路径未覆盖 | P2-TC-COV-12 | P2-CORR-2 marshal 失败 + shutdownCtx 已取消路径未覆盖（仅覆盖未取消正向路径） |
| flaky 风险 | P2-TC-COV-13 | `TestPanicPathUpdateAIPlanResultErrorLogged` delay=100ms + 立即 `st.Close()` 时序依赖，慢速 CI 上 POST > 100ms 时 goroutine 先 panic 会绕过 uerr 分支 |
| 既有 defer 项未闭环 | P2-TC-COV-14 | v5.23 P2-TC-COV-1（COUNT 查询失败分支）在 v5.24 仍未闭环；P2-TC-COV-7 反向断言间接覆盖但未正向验证 |
| 脚本 Windows 兼容性 | P2-TC-COV-15 | `verify_no_test_helpers_in_prod.sh` 用 `#!/usr/bin/env bash`，Windows 原生 cmd/PowerShell 无法运行，AGENTS.md 未说明需 Git Bash/WSL |
| 脚本独立测试缺失 | P2-TC-COV-16 | `verify_no_test_helpers_in_prod.sh` 本身无自动化测试验证「删除 build tag 后 exit 1」，仅 AGENTS.md 文档说明 |
| 边界遗漏 | P2-TC-COV-17 | `TestSeedFailedAIPlansForTestBoundary` 漏 count=999（单批未满）与 count=10000（恰好 10 批整除） |
| 测试重叠 | P2-TC-COV-18 | `TestMarshalFailureWritesFailedStatus` 与既有 `TestGenerateAIPlanMarshalFailure` 覆盖路径重叠，仅断言更严格 |

### 3.2 v5.23 P2 defer 闭环情况

| v5.23 P2 编号 | v5.24 处理 | 状态 |
|---------------|-----------|------|
| P2-TC-COV-1（COUNT 查询失败分支无测试） | **未闭环** ❌ | v5.24 未新增 `TestCleanupOldAIPlansQueryRemainingFailure`；P2-TC-COV-7 反向断言（不含 "failed to query remaining"）间接覆盖 COUNT 成功路径，但未正向验证 COUNT 失败时打日志 |
| P2-TC-COV-2（panic 路径 uerr 分支无测试） | ✅ 闭环 | 新增 `TestPanicPathUpdateAIPlanResultErrorLogged` 验证 uerr 分支日志（见 P2-TC-COV-13 flaky 风险） |
| P2-TC-COV-3（SEC-22-1 缺生产构建自动化验证） | ✅ 闭环 | 新增 `scripts/verify_no_test_helpers_in_prod.sh`（见 P2-TC-COV-15/16 兼容性与独立测试问题） |
| P2-TC-COV-4（注释字符数计算错误 prefix 15→16） | ✅ 闭环 | `ai_plan_async_test.go:416` 注释已改为「prefix 16 + message 484」 ✅ |
| P2-TC-COV-5（断言阈值 529→514） | ✅ 闭环 | `ai_plan_async_test.go:342` 改为 `if len(plan.LastError) > 514` ✅ |
| P2-TC-COV-6（helper 缺独立边界测试） | ✅ 闭环 | 新增 `TestSeedFailedAIPlansForTestBoundary`（见 P2-TC-COV-17 边界遗漏） |
| P2-TC-COV-7（日志断言强度不足） | ✅ 闭环 | 加 3 项日志反向断言（不含 "failed to query remaining" / "reached maxIterations" / "completed in"） ✅ |
| P2-TC-COV-8（singleFork flaky 缺自动化回归验证） | ✅ 闭环 | 新增 `web/package.json` `test:stress` 脚本 + AGENTS.md 集成 ✅ |
| P2-TC-COV-9（缺 message 内容全等断言） | ✅ 闭环 | `ai_plan_async_test.go:423-427` 加 `expectedMsg := "internal panic: " + strings.Repeat("B", 484)` 全等断言 ✅ |
| P2-TC-COV-10（poll 间隔耦合未文档化） | ✅ 闭环 | `EditorPage.test.tsx:788-791` 加 poll 间隔耦合注释 ✅ |

**闭环率**：9/10 闭环（90%），1 项（P2-TC-COV-1）未闭环。

---

## 4. P2 问题详情

### P2-TC-COV-11 — P2-SEC-1 panic 日志截断分支（`panicLogMsg > 500`）无测试覆盖

- **代码位置**：`internal/api/api.go:5978-5982`
- **事实**：P2-SEC-1 修复引入 panic 日志截断逻辑：

  ```go
  panicLogMsg := fmt.Sprintf("%v", r)
  if len(panicLogMsg) > 500 {
      panicLogMsg = panicLogMsg[:500] + "...(truncated)"
  }
  log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, panicLogMsg)
  ```

  注意：此处的 `panicLogMsg`（写入日志）与下方 `panicMsg`（写入 DB，line 5991-5994）是**两条独立的截断路径**：
  - `panicLogMsg`：P2-SEC-1 修复，写入 log，截断 `fmt.Sprintf("%v", r)`
  - `panicMsg`：P2-SEC-21-1 修复（v5.21），写入 DB last_error 列，截断 `fmt.Sprintf("internal panic: %v", r)`

  当前测试矩阵：
  - `TestPanicPathLastErrorTruncation`（600 字符 'A'）覆盖 `panicMsg > 500` 截断（DB 路径）✅
  - `TestPanicPathLastErrorTruncationBoundary500`（484 字符 'B'）覆盖 `panicMsg == 500` 不截断（DB 路径）✅
  - `TestPanicPathUpdateAIPlanResultErrorLogged`（28 字符 "test panic for uerr coverage"）覆盖 uerr 分支日志，但 **panic 消息仅 28 字符，`panicLogMsg > 500` 条件不成立，不触发日志截断分支** ❌
  - **无任何测试覆盖 `panicLogMsg > 500` 时的日志截断行为** ❌
- **影响**：
  - 若 P2-SEC-1 修复被回退（删除 `if len(panicLogMsg) > 500` 分支），无测试会失败
  - 若截断逻辑误改为 `> 1000` 或 `> 5000`，无测试会失败
  - P2-SEC-1 修复的核心是「日志膨胀防御」（4MB LLM 响应体 panic 时整段写入日志文件），无覆盖意味着修复行为无回归保护
  - `TestPanicPathUpdateAIPlanResultErrorLogged` line 781 注释声称「panic 日志应含 panic 消息（P2-SEC-1 截断后保留前 500 字符）」，但实际 panic 消息仅 28 字符，根本不触发截断，注释**误导维护者**以为已覆盖截断分支
- **复现依据**：`Grep "panicLogMsg" internal/` 仅命中 `api.go:5978-5982` 一处生产代码，无任何测试断言 panic 日志被截断。`TestPanicPathLastErrorTruncation` 仅断言 `plan.LastError`（DB 路径），未捕获 `log.Printf` 输出（日志路径）。
- **修复建议**：
  - **短期（不重构）**：新增 `TestPanicPathLogTruncation`，构造 > 500 字符的 panic message（如 `strings.Repeat("X", 600)`），捕获 `log.Writer()` 输出，断言日志含 "...(truncated)" 后缀且长度 ≤ 514。
  - **或扩展现有 `TestPanicPathUpdateAIPlanResultErrorLogged`**：将 panicMsg 改为 > 500 字符，同时验证日志截断 + uerr 分支。
- **验证方法**：`go test -tags test -run TestPanicPathLogTruncation -v`；删除 `if len(panicLogMsg) > 500` 分支后测试应失败。

---

### P2-TC-COV-12 — P2-CORR-2 marshal 失败 + shutdownCtx 已取消路径未覆盖

- **代码位置**：`internal/api/api.go:6037-6048`
- **事实**：P2-CORR-2 修复在 marshal 失败分支内新增 shutdownCtx 检查：

  ```go
  if merr != nil {
      // v5.24 P2-CORR-2: 与 panic/LLM 错误/成功 3 处路径一致
      if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {
          log.Printf("runAIPlanGeneration: shutdownCtx canceled at marshal failure (planID=%d), skip UpdateAIPlanResult", planID)
          return
      }
      if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", "marshal plan output: "+merr.Error()); uerr != nil {
          log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed (planID=%d): %v", planID, uerr)
      }
      return
  }
  ```

  新增测试 `TestMarshalFailureWritesFailedStatus`（`ai_plan_shutdown_test.go:302-380`）验证：
  - shutdownCtx **未取消**（`_ = apiSrv` 注释明确不调 BeginShutdown）→ 调用 UpdateAIPlanResult → status='failed' ✅
  - **未覆盖** shutdownCtx **已取消** → 跳过 UpdateAIPlanResult → plan 保持 'generating' ❌

  测试注释（line 286-291）明确说明 TOCTOU 限制：「success-path 检查（6031-6034）总是先于 marshal 失败路径（6037-6048），若 shutdownCtx 已取消，success-path 检查会 return，永远到不了 marshal 失败路径」。
- **影响**：
  - P2-CORR-2 修复的「防御性深度」分支（shutdownCtx 已取消时跳过写入）无测试覆盖
  - 若该分支被误删（回退到 v5.23 行为），无测试会失败
  - 注释解释合理（TOCTOU 窗口在实际代码中不可达），但意味着 P2-CORR-2 修复是「防御性深度」而非「修复实际可触发 bug」，测试仅验证「修复未破坏现有行为」而非「修复新增分支生效」
- **复现依据**：`Grep "shutdownCtx canceled at marshal failure" internal/` 仅命中 `api.go:6042`，无测试断言该日志。
- **修复建议**：
  - **方案 A（间接验证）**：新增测试，在 mock LLM 成功返回后、marshal 调用前注入延迟（如 mock delay=100ms + 主线程在 POST 后立即 BeginShutdown），验证 plan 保持 'generating'（shutdownCtx 取消后 success-path 检查跳过，不到 marshal 路径）。但这实际验证的是 success-path 检查，而非 marshal 失败路径的 shutdownCtx 检查。
  - **方案 B（接受 TOCTOU 限制）**：在测试注释中明确标注「marshal 失败 + shutdownCtx 已取消路径因 TOCTOU 限制无法精确测试，依赖代码审查保证」。
  - 建议方案 B，因 TOCTOU 限制客观存在，强行写测试会引入 flaky。
- **验证方法**：人工 review；确认 `api.go:6041-6044` 分支存在且逻辑正确。

---

### P2-TC-COV-13 — `TestPanicPathUpdateAIPlanResultErrorLogged` flaky 风险（delay=100ms + 立即 st.Close 时序依赖）

- **代码位置**：`internal/api/ai_plan_async_test.go:716-789`
- **事实**：测试设计：

  ```go
  mock := &mockLLMClient{
      delay:    100 * time.Millisecond, // 让主线程有时间关闭 st
      panicMsg: "test panic for uerr coverage",
  }
  ...
  r := post(...)  // 主线程 POST 同步等待返回 202
  ...
  st.Close()      // 立即关闭 db
  // 等待 goroutine 完成轮询日志（最多 3s）
  deadline := time.Now().Add(3 * time.Second)
  for time.Now().Before(deadline) {
      if strings.Contains(logBuf.String(), "UpdateAIPlanResult failed after panic") {
          break
      }
      time.Sleep(20 * time.Millisecond)
  }
  ```

  时序分析（正常情况）：
  - t=0: 主线程 POST 返回 202，goroutine 启动，主线程立即调 `st.Close()`
  - t≈0-10ms: `st.Close()` 完成，db 已关
  - t=100ms: mock `time.After(100ms)` 触发，goroutine panic
  - t≈100ms: `defer recover()` 捕获，检查 `shutdownCtx.Err() == nil`（未调 BeginShutdown）
  - t≈100ms: 调 `UpdateAIPlanResult` → db 已关 → `sql.ErrConnDone` → `uerr != nil` → 打日志 ✅
  - t≈120ms: 主线程轮询检测到日志，PASS

  flaky 场景（慢速 CI 机器）：
  - 若主线程 POST 同步等待耗时 > 100ms（如 150ms，共享 CI 调度抖动）：
    - t=0: 主线程 POST 发起，goroutine 启动
    - t=100ms: mock `time.After(100ms)` 触发，goroutine panic（**此时 db 未关，因主线程还在等 POST 返回**）
    - t=100ms: `defer recover()` 捕获，调 `UpdateAIPlanResult` → db 未关 → **成功（uerr == nil）** → **不打日志** ❌
    - t=150ms: 主线程 POST 返回 202，调 `st.Close()`
    - t=150ms-3150ms: 主线程轮询 3s，找不到日志，**测试失败** ❌

  3s 轮询上限分析：
  - 正常：100ms delay + 10ms recover + 10ms UpdateAIPlanResult ≈ 120ms，3s 余量 25 倍 ✅
  - 慢速 CI：POST 可能 1-2s，goroutine 在 1s + 100ms 后 panic，仍在 3s 内 ⚠️
  - 极慢 CI：POST > 2s，goroutine 在 2s + 100ms 后 panic，仍在 3s 内 ⚠️
  - 但若 POST 慢导致 goroutine 先 panic（db 未关），uerr == nil，**永远找不到日志** ❌
- **影响**：
  - 慢速 CI 机器上测试可能假阳性失败
  - 失败现象：`P2-TC-COV-2: log should contain 'UpdateAIPlanResult failed after panic', got:`（空日志）
  - 维护者需反向排查至 mock delay 与 POST 时序竞争，不易定位
- **复现依据**：手工 trace mock `GeneratePlan` 实现（`api_test.go:1702-1721`）：`delay > 0` 时 `select { case <-time.After(m.delay): ... }`，delay 到期后立即 panic。主线程 POST 是同步 HTTP 调用，耗时不可控。
- **修复建议**：
  - **方案 A（增大 delay）**：将 `delay` 从 100ms 改为 500ms 或 1s，给主线程足够时间完成 `st.Close()`。这是最简单的修复。
  - **方案 B（同步等待 goroutine 进入 delay）**：POST 后加 `time.Sleep(50ms)` 让 goroutine 先进入 `time.After` 等待，再调 `st.Close()`。
  - **方案 C（调长轮询上限）**：将 3s 改为 10s，覆盖慢速 CI。但这不解决「goroutine 先 panic 时 db 未关」的根本问题。
  - 推荐方案 A（delay=500ms）+ 方案 C（轮询 10s）组合，兼顾正常与慢速 CI。
- **验证方法**：本地 `go test -tags test -run TestPanicPathUpdateAIPlanResultErrorLogged -count=10 -v` 应 10/10 全绿；若在慢速 Docker 容器中跑（如 `docker run --cpus=0.1 ...`）可复现 flaky。

---

### P2-TC-COV-14 — v5.23 P2-TC-COV-1（COUNT 查询失败分支）仍未闭环

- **代码位置**：`internal/store/store.go:2190-2191`
- **事实**：v5.23 `docs/review-v5.23-adversarial-test-coverage.md` P2-TC-COV-1 登记「P2-NEW-1 COUNT 查询失败分支（`qerr != nil`）无测试覆盖」，建议 v5.24 闭环（高优先级，工作量 < 30 分钟）。

  v5.24 处理情况：
  - **未新增 `TestCleanupOldAIPlansQueryRemainingFailure`** ❌
  - P2-TC-COV-7 在 `TestCleanupOldAIPlansExact10000Boundary` 中新增 3 项日志反向断言：
    - 不含 "failed to query remaining" → 间接验证「COUNT 成功时不打该日志」✅
    - 不含 "reached maxIterations" → 间接验证「remaining==0 时不打 WARN」✅
    - 不含 "completed in" → 间接验证「iterationsUsed == maxIterations 时不打完成日志」✅
  - 但**未正向验证「COUNT 失败时打 'failed to query remaining' 日志」** ❌

  P2-TC-COV-7 的反向断言强度分析：
  - 若 `qerr != nil` 分支被误删（回退到 v5.22 行为），`TestCleanupOldAIPlansExact10000Boundary` 的反向断言「不含 'failed to query remaining'」**仍会通过**（因 COUNT 在该测试中总是成功）
  - 需要单独的测试构造 COUNT 失败场景（如 `st.Close()` 后调 `CleanupOldAIPlans`）才能捕获该分支回归
- **影响**：
  - v5.23 登记的 P2 defer 项在 v5.24 未闭环，跨版本 defer
  - P2-NEW-1 修复的 3 个分支中，`qerr != nil` 分支仍无回归保护
- **复现依据**：`Grep "TestCleanupOldAIPlansQueryRemainingFailure" internal/` 无结果；`Grep "failed to query remaining" internal/api/` 仅命中 `ai_plan_cleanup_test.go:312-313`（反向断言），无正向断言。
- **修复建议**：按 v5.23 P2-TC-COV-1 建议新增 `TestCleanupOldAIPlansQueryRemainingFailure`：
  1. 预置 10010 条过期 failed 记录（触发 maxIterations）
  2. 调用 `st.Close()` 关闭 DB（`s.db.QueryRow` 返回 `sql.ErrConnDone`）
  3. 重新打开 store 但不迁移（或直接调内部方法绕过迁移）
  4. 调用 `CleanupOldAIPlans(0)`，捕获日志
  5. 断言日志含 `"failed to query remaining"`
- **验证方法**：`go test -tags test -run TestCleanupOldAIPlansQueryRemainingFailure -v`；删除 `else if qerr != nil` 分支后测试应失败。

---

### P2-TC-COV-15 — `verify_no_test_helpers_in_prod.sh` Windows 兼容性问题

- **代码位置**：`scripts/verify_no_test_helpers_in_prod.sh:1`、`AGENTS.md:165`
- **事实**：脚本第 1 行 `#!/usr/bin/env bash`，依赖 bash 环境。
  - 用户当前操作系统：**Windows**（见环境信息）
  - Windows 原生 cmd.exe / PowerShell **无法直接运行 bash 脚本**
  - AGENTS.md 行 165 文档说明 `bash scripts/verify_no_test_helpers_in_prod.sh`，但未提示 Windows 用户需 Git Bash / WSL / MSYS2
  - 脚本使用 `mktemp -t videoeditor_prod_XXXXXX`：
    - GNU coreutils `mktemp -t` 在 Linux 上可用
    - macOS `mktemp -t` 行为不同（需要 prefix 而非 template）
    - Git Bash for Windows `mktemp` 可能不支持 `-t` 选项（需验证）
  - 脚本使用 `trap 'rm -f "$TMP_BIN"' EXIT`：bash 语法，Windows cmd 不支持
- **影响**：
  - Windows 用户按 AGENTS.md 指引运行脚本会失败（cmd 报 `'bash' 不是内部或外部命令`）
  - Windows 用户可能需要安装 Git Bash / WSL，但文档未说明
  - 跨平台一致性受损（项目其他脚本是否也有此问题未审核）
- **复现依据**：用户环境为 Windows；`Grep "^#!/usr/bin/env bash" scripts/` 命中本脚本；AGENTS.md 行 165 无 Windows 兼容性提示。
- **修复建议**：
  - **方案 A（文档补充）**：在 AGENTS.md 行 165 加注「Windows 用户需在 Git Bash / WSL 中运行」。
  - **方案 B（PowerShell 版本）**：新增 `scripts/verify_no_test_helpers_in_prod.ps1`，用 PowerShell 语法（`go build` + `go tool nm | Select-String`）。
  - **方案 C（Go 测试替代）**：将脚本逻辑改为 Go 测试（`TestNoTestHelpersInProductionBinary`），用 `go build -tags "" -o ...` + `go tool nm` 在测试中执行，跨平台兼容。
  - 推荐方案 C（最彻底，跨平台 + 自动化）或方案 A（最小改动）。
- **验证方法**：在 Windows cmd / PowerShell 中运行 `bash scripts/verify_no_test_helpers_in_prod.sh` 应失败；运行 PowerShell 版本或 Go 测试应成功。

---

### P2-TC-COV-16 — `verify_no_test_helpers_in_prod.sh` 缺独立自动化测试

- **代码位置**：`scripts/verify_no_test_helpers_in_prod.sh`、`AGENTS.md:165`
- **事实**：脚本本身的正确性验证方式：
  - AGENTS.md 行 165 文档说明「期望 exit 0；删除 `//go:build test` 行后应 exit 1」✅
  - **无自动化测试验证脚本本身的行为** ❌
  - 仓库无 `.github/workflows/`、无 CI 配置自动跑该脚本
  - 脚本逻辑（`go build` + `go tool nm` + `grep`）虽简单，但以下场景未被验证：
    1. 删除 `//go:build test` 行后脚本是否真的 exit 1？
    2. `go tool nm` 输出中 `DBExecForTest` 符号名格式是否匹配 grep 模式？（Go 方法符号名可能是 `videoeditor/internal/store.(*Store).DBExecForTest`）
    3. `go build -o "$TMP_BIN" ./cmd/server` 路径是否正确？（已验证 `cmd/server/main.go` 存在 ✅）
- **影响**：
  - 脚本本身可能有 bug（如 grep 模式不匹配实际符号名），但无测试发现
  - 若未来 Go 版本改变 `go tool nm` 输出格式，脚本可能失效但无人察觉
  - SEC-22-1 的「生产二进制不含 test helpers」保证依赖手动运行脚本，约束力弱
- **复现依据**：`Glob scripts/*_test.go` 无结果；`Glob scripts/test_*` 无结果；`Grep "verify_no_test_helpers" .github/` 无结果（仓库无 .github/）。
- **修复建议**：
  - **方案 A（Go 测试）**：新增 `scripts/verify_test_test.go`（或 `internal/store/verify_test_helpers_test.go`），用 `os/exec` 调用脚本并断言 exit code：

    ```go
    func TestVerifyNoTestHelpersScript(t *testing.T) {
        // 正向：当前 build tag 存在，脚本应 exit 0
        cmd := exec.Command("bash", "scripts/verify_no_test_helpers_in_prod.sh")
        err := cmd.Run()
        if err != nil { t.Fatalf("script should exit 0, got: %v", err) }
    }
    ```

  - **方案 B（CI 集成）**：在 AGENTS.md 测试命令节追加「commit 前必跑该脚本」，靠流程约束。
  - 推荐方案 A（自动化）。
- **验证方法**：`go test -tags test -run TestVerifyNoTestHelpersScript -v`；临时删除 `//go:build test` 行后测试应失败（脚本 exit 1）。

---

### P2-TC-COV-17 — `TestSeedFailedAIPlansForTestBoundary` 边界遗漏（count=999 / count=10000）

- **代码位置**：`internal/api/ai_plan_cleanup_test.go:369-400`
- **事实**：P2-TC-COV-6 新增 `TestSeedFailedAIPlansForTestBoundary` 测试用例：

  ```go
  cases := []struct {
      name  string
      count int
      want  int
  }{
      {"zero", 0, 0},
      {"one", 1, 1},
      {"exact_batch", 1000, 1000},
      {"batch_plus_one", 1001, 1001},
      {"multi_batch_partial", 9999, 9999},
  }
  ```

  helper 逻辑（`ai_plan_cleanup_test.go:330-356`）：

  ```go
  const insertBatch = 1000
  for start := 0; start < count; start += insertBatch {
      end := start + insertBatch
      if end > count {
          end = count
      }
      rows := end - start
      // multi-row INSERT with `rows` rows
  }
  ```

  边界分析：
  - count=0：for 不执行，0 行 ✅
  - count=1：start=0, end=1, rows=1, 1 行 ✅
  - count=999：start=0, end=999（1000 > 999）, rows=999, **单批未满**（仅 1 批，rows < insertBatch）❌ 未测试
  - count=1000：start=0, end=1000, rows=1000; start=1000, 退出 ✅
  - count=1001：start=0, end=1000, rows=1000; start=1000, end=1001, rows=1 ✅
  - count=9999：9 批 1000 + 1 批 999 ✅
  - count=10000：10 批 1000，**恰好整除多批**（与 count=1000 逻辑等价但跨批）❌ 未测试
  - count=10001：10 批 1000 + 1 批 1 ❌ 未测试（与 count=1001 逻辑等价）

  漏掉的边界：
  - **count=999**：测试「单批未满」（rows < insertBatch 但仅 1 批，`if end > count` 触发）。当前 count=1 覆盖了「单行单批」，count=9999 覆盖了「最后一批未满 + 跨批」，但 count=999 是「仅 1 批且未满」的独立场景。
  - **count=10000**：测试「恰好整除多批」（无最后一批未满）。当前 count=1000 覆盖了「恰好 1 批」，count=9999 覆盖了「未整除多批」，但 count=10000 是「恰好 10 批整除」的独立场景。
- **影响**：
  - 若 helper 的 `if end > count` 逻辑有 off-by-one（如误为 `if end >= count`），count=999 场景下 `end=1000 >= 999` 会触发截断，rows=999（仍正确）；但 count=1000 场景下 `end=1000 >= 1000` 会触发截断，rows=999（错误，少 1 行）——count=1000 已覆盖此场景 ✅
  - count=999 与 count=10000 的遗漏风险较低，因 helper 逻辑简单且已有 5 个边界覆盖
  - 但 P2-TC-COV-6 的目标是「补全 helper 边界测试」，遗漏 2 个边界（999 / 10000）未达「全边界覆盖」
- **复现依据**：`Read ai_plan_cleanup_test.go:370-380` 确认 cases 仅 5 项；手工 trace helper 逻辑确认 999 / 10000 是独立边界。
- **修复建议**：在 cases 中追加：

  ```go
  {"single_batch_partial", 999, 999},    // 单批未满（仅 1 批，rows=999 < 1000）
  {"exact_multi_batch", 10000, 10000},    // 恰好 10 批整除（无最后一批未满）
  ```

- **验证方法**：`go test -tags test -run TestSeedFailedAIPlansForTestBoundary -v`；故意把 `if end > count` 改为 `if end >= count` 后，count=1000 用例应失败（当前已覆盖）。

---

### P2-TC-COV-18 — `TestMarshalFailureWritesFailedStatus` 与既有 `TestGenerateAIPlanMarshalFailure` 覆盖路径重叠

- **代码位置**：`internal/api/ai_plan_shutdown_test.go:302-380`（新增）vs `internal/api/ai_plan_async_test.go:607-672`（既有）
- **事实**：两个测试覆盖相同的生产代码路径（`api.go:6036-6048` marshal 失败分支）：

  | 测试 | mock 构造 | 断言 |
  |------|----------|------|
   | `TestGenerateAIPlanMarshalFailure`（v5.21 TC-9） | `planOutput.Items[0].AtSec = math.NaN()` | status=='failed' ✅；last_error 含 'marshal' ✅；plan_json == '' ✅ |
   | `TestMarshalFailureWritesFailedStatus`（v5.24 P2-CORR-2） | 同上（`math.NaN()`） | status=='failed' ✅；last_error 含 'marshal plan output: ' 前缀 ✅（更严格）；last_error 含 'NaN' ✅（新增） |

  两个测试的 mock 构造完全相同（`planOutput.Items[0].AtSec = math.NaN()`），覆盖的代码路径完全相同（`api.go:6036-6048`），仅断言强度不同：
  - 既有测试断言 'marshal' 子串（宽松）
  - 新增测试断言 'marshal plan output: ' 前缀 + 'NaN' 子串（更严格）

  **P2-CORR-2 修复的核心是「marshal 失败分支新增 shutdownCtx 检查」**，但新增测试只验证了「shutdownCtx 未取消时写入 failed」（与修复前行为一致），未验证「shutdownCtx 已取消时跳过写入」（P2-TC-COV-12 已登记）。
- **影响**：
  - 测试冗余：两个测试覆盖相同路径，仅断言强度不同
  - 新增测试未覆盖 P2-CORR-2 修复的核心分支（shutdownCtx 已取消），仅覆盖了既有路径
  - 维护成本：未来若 marshal 失败路径逻辑变更，需同步修改两个测试
- **复现依据**：`Read ai_plan_shutdown_test.go:302-380` + `Read ai_plan_async_test.go:607-672` 对比确认覆盖路径相同。
- **修复建议**：
  - **方案 A（合并）**：删除 `TestMarshalFailureWritesFailedStatus`，将更严格的断言（prefix + NaN）合并到 `TestGenerateAIPlanMarshalFailure`。
  - **方案 B（区分场景）**：让两个测试覆盖不同场景，如 `TestGenerateAIPlanMarshalFailure` 验证基本路径，`TestMarshalFailureWritesFailedStatus` 验证 shutdownCtx 已取消路径（需解决 TOCTOU 限制，见 P2-TC-COV-12）。
  - 推荐方案 A（减少冗余）。
- **验证方法**：人工 review；确认合并后测试仍覆盖原断言。

---

### 4.9 既有基线问题（非本次引入）

| 问题 | 来源 | 说明 |
|------|------|------|
| P2-TC-COV-1 未闭环 | v5.23 defer | v5.23 登记「COUNT 查询失败分支无测试」，建议 v5.24 闭环，但 v5.24 未实施。详见本报告 P2-TC-COV-14。 |
| `mockLLMClient.GeneratePlan` delay 与 panicMsg 互斥 | v5.20 引入 | `api_test.go:1714-1716`：delay 到期后立即 panic，无法模拟「delay 期间 panic」。非本次引入，不影响 v5.24 改动。 |
| `EditorPage.tsx:1159` poll 间隔硬编码 | v5.20 引入 | `setTimeout(r, 2000)` 硬编码，测试隐式耦合。v5.24 P2-TC-COV-10 已加注释说明，未解耦。非本次引入。 |

---

## 5. 测试覆盖维度专项评估

### 5.1 测试完整性

| 修复点 | 应覆盖分支 | 已覆盖 | 缺失 | 评级 |
|--------|-----------|--------|------|------|
| P2-SEC-1（panic 日志截断） | `panicLogMsg <= 500` / `panicLogMsg > 500`（截断） | 1/2 | `> 500` 截断分支 | 🟡 P2-TC-COV-11 |
| P2-CORR-2（marshal 失败 shutdownCtx 检查） | shutdownCtx 未取消 → 写 failed / shutdownCtx 已取消 → 跳过 | 1/2 | shutdownCtx 已取消路径（TOCTOU 限制） | 🟡 P2-TC-COV-12 |
| P2-TC-COV-2（uerr 分支） | uerr == nil / uerr != nil | 1/2 + 1 间接 | uerr != nil 正向覆盖（有 flaky 风险） | 🟡 P2-TC-COV-13 |
| P2-TC-COV-1（qerr 分支） | qerr == nil / qerr != nil | 1/2 + 反向断言 | qerr != nil 正向覆盖 | 🟡 P2-TC-COV-14 |
| P2-TC-COV-6（helper 边界） | 0/1/999/1000/1001/9999/10000 | 5/7 | 999 / 10000 | 🟡 P2-TC-COV-17 |
| P2-TC-COV-9（全等断言） | prefix + 内容 + 长度 | 3/3 | 无 | 🟢 达标 |
| P2-TC-COV-7（日志强断言） | 3 项日志反向断言 | 3/3 | 无 | 🟢 达标 |
| P2-TC-COV-5（514 阈值） | 截断后总长 ≤ 514 | 1/1 | 无 | 🟢 达标 |
| P2-TC-COV-10（poll 间隔耦合注释） | 注释说明耦合 | 1/1 | 无 | 🟢 达标 |
| P2-TC-COV-8（test:stress 脚本） | 脚本 + AGENTS.md 集成 | 2/2 | 无 | 🟢 达标 |
| P2-TC-COV-3（verify 脚本） | 脚本 + AGENTS.md 集成 | 2/2 | Windows 兼容性 + 独立测试 | 🟡 P2-TC-COV-15/16 |
| PERF-P2-4（benchmark 文档） | 实测数据 + 回退决策 | 2/2 | 无 | 🟢 达标 |

**结论**：P2-SEC-1 日志截断分支与 P2-CORR-2 shutdownCtx 已取消路径是测试完整性的主要缺口。P2-TC-COV-1 跨版本未闭环。

### 5.2 边界覆盖

| 边界类型 | 测试 | 评级 |
|---------|------|------|
| P2-SEC-1 panicLogMsg 恰 500 字符（不截断） | ❌ 未覆盖 | 🟡 P2-TC-COV-11 |
| P2-SEC-1 panicLogMsg > 500 字符（截断） | ❌ 未覆盖 | 🟡 P2-TC-COV-11 |
| P2-TC-COV-9 panicMsg 恰 500 字符（不截断，DB 路径） | `TestPanicPathLastErrorTruncationBoundary500` ✅ | 🟢 |
| P2-TC-COV-9 panicMsg 600 字符（截断，DB 路径） | `TestPanicPathLastErrorTruncation` ✅ | 🟢 |
| P2-TC-COV-6 helper count=0/1/1000/1001/9999 | `TestSeedFailedAIPlansForTestBoundary` ✅ | 🟢 |
| P2-TC-COV-6 helper count=999/10000 | ❌ 未覆盖 | 🟡 P2-TC-COV-17 |
| P2-CORR-2 marshal 失败 + shutdownCtx 已取消 | ❌ 未覆盖（TOCTOU 限制） | 🟡 P2-TC-COV-12 |

**结论**：P2-SEC-1 的日志截断边界（500/600 字符）完全未覆盖；P2-TC-COV-6 漏 2 个边界。

### 5.3 反向断言

| 反向断言 | 测试 | 评级 |
|---------|------|------|
| P2-TC-COV-7 remaining==0 时不打 WARN（3 项子串断言） | `TestCleanupOldAIPlansExact10000Boundary:309-324` ✅ | 🟢 |
| P2-TC-COV-9 boundary=500 不截断（不含后缀） | `TestPanicPathLastErrorTruncationBoundary500:413-415` ✅ | 🟢 |
| P2-TC-COV-2 不应触发 shutdownCtx skip 路径 | `TestPanicPathUpdateAIPlanResultErrorLogged:786-788` ✅ | 🟢 |
| P2-TC-COV-12 marshal 失败 + shutdownCtx 已取消 → 跳过写入 | ❌ 未覆盖 | 🟡 |

**结论**：反向断言设计优秀，P2-TC-COV-7 的 3 项日志断言覆盖了所有可能的日志路径。P2-TC-COV-12 因 TOCTOU 限制无法覆盖。

### 5.4 错误路径覆盖

| 错误路径 | 测试 | 评级 |
|---------|------|------|
| P2-SEC-1 panicLogMsg > 500 截断 | ❌ | 🟡 P2-TC-COV-11 |
| P2-CORR-2 marshal 失败 + shutdownCtx 已取消 | ❌ | 🟡 P2-TC-COV-12 |
| P2-TC-COV-2 uerr != nil（UpdateAIPlanResult 失败） | `TestPanicPathUpdateAIPlanResultErrorLogged` ✅（有 flaky 风险） | 🟡 P2-TC-COV-13 |
| P2-TC-COV-1 qerr != nil（COUNT 失败） | ❌ | 🟡 P2-TC-COV-14 |
| P2-TC-COV-3 SEC-22-1 生产构建含 helper | `verify_no_test_helpers_in_prod.sh` ✅（Windows 兼容性问题） | 🟡 P2-TC-COV-15/16 |

**结论**：4 个错误路径分支中，1 个有覆盖但 flaky（P2-TC-COV-2），3 个无覆盖（P2-SEC-1 / P2-CORR-2 / P2-TC-COV-1）。

### 5.5 回归测试

| 回归点 | 测试 | 评级 |
|--------|------|------|
| P2-TC-COV-5 不破坏 600 字符截断 | `TestPanicPathLastErrorTruncation` 既有 + 514 阈值加强 ✅ | 🟢 |
| P2-TC-COV-9 不破坏 500 字符边界 | `TestPanicPathLastErrorTruncationBoundary500` + 全等断言 ✅ | 🟢 |
| P2-TC-COV-6 不破坏 10000/10010 条测试 | 两既有测试改用 helper 后仍通过 ✅ | 🟢 |
| P2-TC-COV-7 不破坏 remaining==0 静默路径 | `TestCleanupOldAIPlansExact10000Boundary` + 3 项断言 ✅ | 🟢 |
| P2-CORR-2 不破坏 marshal 失败现有行为 | `TestMarshalFailureWritesFailedStatus` ✅ | 🟢 |
| P2-SEC-1 不破坏 panic 日志现有行为 | ❌ 无测试 | 🟡 P2-TC-COV-11 |

**结论**：除 P2-SEC-1 外，回归测试网完整。

### 5.6 测试隔离

| 隔离维度 | 评估 | 评级 |
|---------|------|------|
| DB 隔离 | 所有 Go 测试用 `store.Open(":memory:")`，独立 DB ✅ | 🟢 |
| Server 隔离 | `httptest.NewServer` + `t.Cleanup(srv.Close)` ✅ | 🟢 |
| 全局 log 捕获 | `log.SetOutput(&logBuf)` + `t.Cleanup(restore)` ✅；无 `t.Parallel()`，包内串行无干扰 ✅ | 🟢 |
| 前端 mock 隔离 | `mockListClips.mockReset()` + `mockGenerateAIPlan.mockReset()` ✅ | 🟢 |
| Fake timer 隔离 | `vi.useFakeTimers` + `vi.useRealTimers()` 在测试末尾恢复 ✅ | 🟢 |
| `TestPanicPathUpdateAIPlanResultErrorLogged` 的 `st.Close()` | **不调 `t.Cleanup(st.Restore)`**，但 `store.Open(":memory:")` 是独立 store，关闭后不影响其他测试 ✅ | 🟢 |
| `TestSeedFailedAIPlansForTestBoundary` 子测试隔离 | 每个子测试用 `store.Open(":memory:")` 独立 store ✅ | 🟢 |

**结论**：测试隔离到位，无串扰风险。

### 5.7 flaky 风险

| flaky 风险点 | 评估 | 评级 |
|-------------|------|------|
| `TestPanicPathUpdateAIPlanResultErrorLogged` delay=100ms + 立即 st.Close() | **慢速 CI 上 POST > 100ms 时 goroutine 先 panic，db 未关，uerr == nil，不打日志** ❌ | 🟡 P2-TC-COV-13 |
| `TestMarshalFailureWritesFailedStatus` 5s 轮询超时 | mock 无 delay，立即返回 NaN，goroutine < 100ms 完成，5s 余量充足 ✅ | 🟢 |
| `TestSeedFailedAIPlansForTestBoundary` count=9999 multi-row INSERT | 内存 SQLite < 200ms，5s 余量充足 ✅ | 🟢 |
| `P2-TC-22-2` fake timer 推进 119s + 2s | fake timer 确定性，无实时依赖 ✅ | 🟢 |
| `test:stress` 脚本（EditorPage.test.tsx 跑 10 次） | 脚本存在但未实测验证 10/10 全绿 ⚠️ | 🟡 建议首次运行确认 |

**结论**：`TestPanicPathUpdateAIPlanResultErrorLogged` 有 flaky 风险，其他测试 flaky 风险低。

---

## 6. 综合结论

### 6.1 总体评价

v5.24 测试覆盖维度审核通过，**0 P0 + 0 P1 + 8 P2**，不阻塞发布。

**亮点**：

- P2-TC-COV-5 从宽松 529 收紧到 514，数学精确（500 截断 + 14 后缀）
- P2-TC-COV-9 加全等断言 `expectedMsg := "internal panic: " + strings.Repeat("B", 484)`，prefix 16 + 484 = 500 计算正确 ✅
- P2-TC-COV-7 加 3 项日志反向断言，覆盖所有可能的日志路径（reached maxIterations / failed to query remaining / completed in）
- P2-TC-COV-6 补 helper 边界测试（0/1/1000/1001/9999），覆盖关键边界
- P2-TC-COV-2 补 uerr 分支测试，验证 P2-NEW-2 修复行为
- P2-TC-COV-3 补 verify_no_test_helpers_in_prod.sh 脚本，SEC-22-1 有自动化验证手段
- P2-TC-COV-8 补 test:stress 脚本 + AGENTS.md 集成
- P2-TC-COV-10 补 poll 间隔耦合注释，说明依赖关系
- PERF-P2-4 补实测基准数据（108.11s），诚实修正「< 10s」早期估算
- 测试隔离到位，无串扰风险

**主要缺口**：

- P2-SEC-1 panic 日志截断分支（`panicLogMsg > 500`）完全无测试覆盖（P2-TC-COV-11）
- P2-CORR-2 marshal 失败 + shutdownCtx 已取消路径未覆盖（P2-TC-COV-12，TOCTOU 限制）
- P2-TC-COV-2 测试有 flaky 风险（delay=100ms + 立即 st.Close 时序依赖）（P2-TC-COV-13）
- v5.23 P2-TC-COV-1（COUNT 查询失败分支）跨版本未闭环（P2-TC-COV-14）
- verify_no_test_helpers_in_prod.sh Windows 兼容性 + 独立测试缺失（P2-TC-COV-15/16）
- P2-TC-COV-6 边界遗漏 count=999 / count=10000（P2-TC-COV-17）
- TestMarshalFailureWritesFailedStatus 与既有测试覆盖重叠（P2-TC-COV-18）

### 6.2 改进建议优先级

| 优先级 | P2 编号 | 建议 | 工作量 |
|--------|---------|------|--------|
| 高 | P2-TC-COV-11 | 新增 `TestPanicPathLogTruncation`（构造 > 500 字符 panic message，断言日志含 "...(truncated)"） | < 30 分钟 |
| 高 | P2-TC-COV-14 | 新增 `TestCleanupOldAIPlansQueryRemainingFailure`（st.Close 模拟 COUNT 失败） | < 30 分钟 |
| 高 | P2-TC-COV-13 | 将 mock delay 从 100ms 改为 500ms，3s 轮询上限改为 10s | < 5 分钟 |
| 中 | P2-TC-COV-15 | AGENTS.md 加注 Windows 需 Git Bash / WSL；或新增 PowerShell 版本 / Go 测试替代 | < 15 分钟（文档）/ < 1 小时（Go 测试） |
| 中 | P2-TC-COV-16 | 新增 `TestVerifyNoTestHelpersScript` Go 测试，用 os.exec 调脚本验证 exit code | < 30 分钟 |
| 中 | P2-TC-COV-17 | 在 cases 中追加 `{"single_batch_partial", 999, 999}` 和 `{"exact_multi_batch", 10000, 10000}` | < 5 分钟 |
| 低 | P2-TC-COV-18 | 合并 `TestMarshalFailureWritesFailedStatus` 到 `TestGenerateAIPlanMarshalFailure`，或区分场景 | < 15 分钟 |
| 低 | P2-TC-COV-12 | 在 `TestMarshalFailureWritesFailedStatus` 注释中明确标注 TOCTOU 限制无法精确测试 | < 5 分钟 |

### 6.3 风险评估

- **发布风险**：低。所有 P2 均为「测试覆盖缺口」或「flaky 风险」或「脚本兼容性」，不影响 v5.24 修复的正确性。
- **回归风险**：中。P2-SEC-1（panic 日志截断）与 P2-CORR-2（marshal 失败 shutdownCtx 检查）的错误路径分支无回归保护，未来误改不会触发测试失败。
- **flaky 风险**：中。`TestPanicPathUpdateAIPlanResultErrorLogged` 在慢速 CI 上可能假阳性失败。
- **维护风险**：低。注释误导（P2-TC-COV-11 中「P2-SEC-1 截断后保留前 500 字符」实际未触发截断）可能误导维护者，但代码逻辑正确。

### 6.4 建议闭环计划

- **v5.25**：闭环 P2-TC-COV-11 / 13 / 14 / 17（高 + 中优先级，工作量 < 1.5 小时）
- **v5.26**：闭环 P2-TC-COV-15 / 16 / 18（中 + 低优先级，工作量 < 2 小时）
- **v5.27+**：闭环 P2-TC-COV-12（TOCTOU 限制，需架构改动或接受限制并文档化）

---

**审核人**：codex-engineering-workflows code-review-bugfix
**审核时间**：2026-07-21
