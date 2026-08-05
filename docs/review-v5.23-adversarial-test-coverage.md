# v5.23 改动测试覆盖维度对抗审核报告

- **报告版本**：V1
- **审核范围**：v5.23 收尾 v5.22 5 维度审核登记的 8 项 P2 defer
- **审核维度**：测试覆盖（Test Coverage）
- **审核方法**：codex-engineering-workflows `code-review-bugfix` 工作流 + `code-review-and-quality` 专项
- **审核人**：codex-engineering-workflows code-review-bugfix
- **审核时间**：2026-07-21

---

## 1. 概述

v5.23 是 v5.22 5 维度审核登记的 8 项 P2 defer 的收尾版本，改动文件 9 个，其中 5 个为测试相关文件。本报告以「测试覆盖维度」对抗视角审核：

- **修复点是否被测试覆盖**（P2-NEW-1 / P2-NEW-2 / SEC-22-1）
- **新增测试是否覆盖正向 + 反向 + 边界 + 错误路径**（P2-TC-22-1 / P2-TC-22-2）
- **既有测试是否与新测试形成回归网**（PERF-TEST-1 / V5.22-FLAKY-1）
- **断言强度是否足以阻止静默跳过与未来回归**
- **测试隔离与 flaky 风险**

**审核结论**：v5.23 修复方向正确，新增测试在正向 + 反向 + 边界覆盖上达标，未发现 P0/P1 级测试覆盖缺陷。10 项 P2 集中在「错误路径分支未覆盖」「注释字符数计算错误」「断言阈值过松」「helper 缺独立测试」「flaky 回归无自动化验证」五类。所有 P2 均不阻塞 v5.23 发布，建议在 v5.24+ 闭环。

---

## 2. 审核范围

### 2.1 改动文件清单

| # | 文件 | 改动类型 | 测试覆盖审核点 |
|---|------|---------|---------------|
| 1 | `internal/store/store.go:2177-2196` | 修复 P2-NEW-1 | COUNT 查询失败分支（qerr != nil）、remaining > 0 打 WARN、remaining == 0 不打 WARN |
| 2 | `internal/api/api.go:5982-5992` | 修复 P2-NEW-2 | panic 路径 UpdateAIPlanResult 错误日志分支（uerr != nil） |
| 3 | `internal/store/store_test_helpers.go`（新文件） | 修复 SEC-22-1 | 生产构建（无 -tags test）不含 DBExecForTest |
| 4 | `internal/api/ai_plan_cleanup_test.go` | PERF-TEST-1 + P2-NEW-1 测试 | seedFailedAIPlansForTest helper 自身测试、boundary 测试完整性 |
| 5 | `internal/api/ai_plan_async_test.go:343-415` | P2-TC-22-1 测试 | 484 字符构造正确性、boundary 不截断断言 |
| 6 | `web/src/EditorPage.test.tsx:782-825` | P2-TC-22-2 测试 | 119s 反向断言、121s 正向断言、deadline=120000 时序耦合 |
| 7 | `docs/perf/abortcontroller-cpu-benchmark.md` | PERF-5-DOC-1 文档 | 不在测试覆盖维度审核范围 |
| 8 | `web/vite.config.ts` | V5.22-FLAKY-1 | singleFork=true 是否真正解决 EditorPage.test.tsx:302 flaky |
| 9 | `AGENTS.md` | 测试命令更新 | `go test -tags test ./... -short` 正确性 |

### 2.2 审核方法

1. 通读 9 个改动文件全文
2. 对每个修复点列出「应覆盖的分支清单」
3. 用 Grep / Read 在 `internal/api/`、`internal/store/`、`web/src/` 中搜索对应测试
4. 对每个新增测试手工 trace 执行路径，验证断言强度与时序耦合
5. 按 P0（阻塞发布）/ P1（必须修复）/ P2（建议修复）分级

---

## 3. 审核发现汇总

| 级别 | 计数 | 说明 |
|------|------|------|
| P0 | **0** | 无阻塞发布问题 |
| P1 | **0** | 无必须修复问题 |
| P2 | **10** | 错误路径未覆盖 3 项 / 注释与断言精度 3 项 / helper 与 flaky 验证 2 项 / 断言强度 2 项 |
| **合计** | **10** | 全部为 P2，建议 v5.24+ 闭环 |

### 3.1 P2 问题分布

| 类别 | P2 编号 | 简述 |
|------|---------|------|
| 错误路径分支未覆盖 | P2-TC-COV-1 | P2-NEW-1 COUNT 查询失败分支无测试 |
| 错误路径分支未覆盖 | P2-TC-COV-2 | P2-NEW-2 panic 路径 UpdateAIPlanResult uerr 分支无测试 |
| 错误路径分支未覆盖 | P2-TC-COV-3 | SEC-22-1 缺少生产构建自动化验证 |
| 注释精度 | P2-TC-COV-4 | P2-TC-22-1 测试注释字符数计算错误（prefix 16 误写 15） |
| 断言精度 | P2-TC-COV-5 | 既有 TestPanicPathLastErrorTruncation 上界阈值 529 应为 514 |
| 断言强度 | P2-TC-COV-7 | TestCleanupOldAIPlansExact10000Boundary 日志断言可加强 |
| 断言强度 | P2-TC-COV-9 | P2-TC-22-1 缺 message 内容断言（仅 prefix + 长度） |
| helper 测试 | P2-TC-COV-6 | seedFailedAIPlansForTest 缺独立单元测试 |
| flaky 回归 | P2-TC-COV-8 | V5.22-FLAKY-1 singleFork=true 缺自动化回归验证 |
| 时序耦合 | P2-TC-COV-10 | P2-TC-22-2 反向断言隐式耦合 poll 间隔 = 2s |

---

## 4. P2 问题详情

### P2-TC-COV-1 — P2-NEW-1 COUNT 查询失败分支（qerr != nil）无测试覆盖

- **代码位置**：`internal/store/store.go:2182-2192`
- **事实**：P2-NEW-1 修复引入 `if qerr == nil && remaining > 0` + `else if qerr != nil` 两个分支，分别对应「查询成功且有剩余 → 打 WARN」与「查询失败 → 打 failed to query remaining 日志」。当前测试矩阵：
  - `TestCleanupOldAIPlansMaxIterations`（10010 条）覆盖 `qerr == nil && remaining > 0` ✅
  - `TestCleanupOldAIPlansExact10000Boundary`（10000 条）覆盖 `qerr == nil && remaining == 0`（两分支都不进）✅
  - **无任何测试覆盖 `qerr != nil` 分支** ❌
- **影响**：若 `qerr != nil` 分支被误删、`log.Printf` 格式串写错、或 `qerr` 判断条件被改为 `qerr == nil`，无测试会失败。该分支是 P2-NEW-1 修复的 3 个分支之一，无覆盖意味着修复的 1/3 行为未回归保护。
- **复现依据**：`Grep "failed to query remaining" internal/` 仅命中 `store.go:2191` 一处生产代码，无任何测试断言该日志。
- **修复建议**：新增 `TestCleanupOldAIPlansQueryRemainingFailure`：
  1. 预置 10010 条过期 failed 记录（触发 maxIterations）
  2. 调用 `st.Close()` 关闭 DB（或更细粒度：用 `st.DBExecForTest("DETACH ...")` 破坏 ai_plans 表）
  3. 重新打开 store 但不迁移（或直接调内部方法绕过迁移）
  4. 调用 `CleanupOldAIPlans(0)`，捕获日志
  5. 断言日志含 `"failed to query remaining"`
  
  注意：直接 `st.Close()` 后 `s.db.QueryRow` 会返回 `sql.ErrConnDone`，是模拟 COUNT 失败的最简方式。
- **验证方法**：`go test -tags test -run TestCleanupOldAIPlansQueryRemainingFailure -v`；删除 `else if qerr != nil` 分支后测试应失败。

---

### P2-TC-COV-2 — P2-NEW-2 panic 路径 UpdateAIPlanResult uerr 分支无测试覆盖

- **代码位置**：`internal/api/api.go:5990-5992`
- **事实**：P2-NEW-2 修复将「忽略 uerr」改为「`if uerr != nil { log.Printf(...) }`」。`Deps.Store` 类型为 `*store.Store`（`api.go:48`），是具体类型而非 interface，无法在测试中注入「返回错误的 mock Store」。当前测试矩阵：
  - `TestGenerateAIPlanPanicRecovers` 覆盖 panic 恢复 + status='failed' ✅
  - `TestPanicPathLastErrorTruncation` 覆盖 600 字符截断 ✅
  - `TestPanicPathLastErrorTruncationBoundary500` 覆盖 500 字符不截断 ✅
  - **无任何测试覆盖 `uerr != nil` 分支** ❌（UpdateAIPlanResult 在测试场景下总是成功，因为 DB 是 in-memory SQLite 且未关闭）
- **影响**：若 `uerr != nil` 分支被误删（回退到 v5.22 行为），无测试会失败。P2-NEW-2 修复的核心是「记录错误便于诊断」，无覆盖意味着修复行为无回归保护。同样问题存在于 LLM 错误路径（6017-6018）/marshal 失败路径（6031-6032）/成功路径（6036-6037），但本次仅 panic 路径属 v5.23 修复范围。
- **复现依据**：`Grep "UpdateAIPlanResult failed after panic" internal/` 仅命中 `api.go:5991`，无测试断言该日志。
- **修复建议**：
  - **短期（不重构）**：新增测试，在 panic 触发前调 `st.Close()`，验证日志含 `"UpdateAIPlanResult failed after panic"`。需注意 `s.shutdownCtx.Err()` 检查（5978-5981）会先短路——若 `st.Close()` 不触发 shutdown，则 uerr 分支可达。可行路径：直接关闭 store 的 db 句柄而不调 BeginShutdown。
  - **长期（重构）**：将 `Deps.Store` 改为 interface（如 `StoreInterface`），允许测试注入 mock 实现。这是更彻底的方案，但超出 v5.23 范围。
- **验证方法**：短期方案：`go test -tags test -run TestPanicPathUpdateAIPlanResultErrorLogged -v`；删除 `if uerr != nil` 分支后测试应失败。

---

### P2-TC-COV-3 — SEC-22-1 缺少生产构建自动化验证

- **代码位置**：`internal/store/store_test_helpers.go:1`（`//go:build test`）
- **事实**：SEC-22-1 修复将 `DBExecForTest` / `DBQueryRowForTest` 移至独立文件并加 `//go:build test` tag。验证方式目前是：
  - `AGENTS.md:155` 文档说明「需加 -tags test」✅
  - `AGENTS.md:161` 警告「不加 -tags test 会报 undefined」✅
  - **无 CI / Makefile / 脚本自动验证 `go build ./...`（无 -tags test）的二进制不含 DBExecForTest** ❌
  
  仓库无 `.github/workflows/`、无 `Makefile`、无 `scripts/verify_no_test_helpers_in_prod.sh`。
- **影响**：若未来开发者：
  1. 误删 `//go:build test` 行
  2. 在 `store.go` 新增同类辅助方法忘记加 tag
  3. 将 `store_test_helpers.go` 内容回迁到 `store.go`
  
  无自动化检测，SEC-22-1 修复会静默回退。`AGENTS.md` 文档约束力弱于 CI。
- **复现依据**：`Glob .github/workflows/*.yml` 无结果；`Glob Makefile` 无结果；`Grep "go tool nm" internal/` 无结果。
- **修复建议**：新增 `scripts/verify_no_test_helpers_in_prod.sh`：

  ```bash
  #!/usr/bin/env bash
  set -euo pipefail
  go build -o /tmp/videoeditor_prod ./cmd/videoeditor
  if go tool nm /tmp/videoeditor_prod | grep -E "DBExecForTest|DBQueryRowForTest"; then
    echo "FAIL: test helpers leaked into production binary"
    exit 1
  fi
  echo "OK: no test helpers in production binary"
  ```

  并在 `AGENTS.md` 测试命令节追加该脚本调用。
- **验证方法**：执行脚本应 exit 0；删除 `//go:build test` 行后应 exit 1。

---

### P2-TC-COV-4 — P2-TC-22-1 测试注释字符数计算错误（prefix 16 误写 15）

- **代码位置**：`internal/api/ai_plan_async_test.go:412`
- **事实**：测试 `TestPanicPathLastErrorTruncationBoundary500` 注释行 412 写：

  ```go
  // 总长度应恰 = 500（prefix 15 + msg 485）
  ```

  但同测试 line 348 注释明确写：

  ```go
  // 注意："internal panic: " 是 16 字符（i-n-t-e-r-n-a-l-空格-p-a-n-i-c-:-空格），非 15 字符。
  ```

  且 line 351-352：

  ```go
  // 构造 panicMsg 使含前缀 "internal panic: "（16 字符）后恰 = 500 字符
  // 即 panic 原始 message = 500 - 16 = 484 字符
  ```

  代码 `boundaryMsg := strings.Repeat("B", 484)` ✅ 正确。
  
  正确注释应为「prefix 16 + msg 484 = 500」，line 412 写成「prefix 15 + msg 485」与代码和上方注释自相矛盾。
- **影响**：
  - 测试逻辑正确（boundaryMsg=484 → panicMsg=16+484=500 → 不截断 → len==500 ✅），不影响测试通过
  - 但注释误导：未来维护者若按 line 412 注释把 `boundaryMsg` 改为 485，会导致 `panicMsg = 16+485 = 501 > 500` 触发截断，测试反向失败（断言「不应含截断后缀」会失败）
  - 同测试文件内三处注释对 prefix 长度自相矛盾（348 说 16，412 说 15），代码 review 时易困惑
- **复现依据**：手工数 `"internal panic: "` = i(1) n(2) t(3) e(4) r(5) n(6) a(7) l(8) (9) p(10) a(11) n(12) i(13) c(14) :(15) (16) = 16 字符。
- **修复建议**：将 line 412 注释改为：

  ```go
  // 总长度应恰 = 500（prefix 16 + msg 484）
  ```

- **验证方法**：人工 review；确认 line 348 / 412 / 351 三处注释一致。

---

### P2-TC-COV-5 — 既有 TestPanicPathLastErrorTruncation 注释与上界断言阈值错误

- **代码位置**：`internal/api/ai_plan_async_test.go:332-339`
- **事实**：既有测试 `TestPanicPathLastErrorTruncation`（v5.21 引入）注释：

  ```go
  // SEC-21-1 核心断言：last_error 应截断至 500 字符 + "...(truncated)" = 514 字符
  // 前缀 "internal panic: " (15 字符) + 截断后的 message
  ...
  // 总长度限制：prefix(15) + 截断 message(500) + 后缀(14) = 529 字符
  ```

  断言：

  ```go
  if len(plan.LastError) > 529 {
      t.Fatalf("last_error too long after truncation: got %d, want <= 529", len(plan.LastError))
  }
  ```
  
  实际截断逻辑（`api.go:5985-5986`）：

  ```go
  if len(panicMsg) > 500 {
      panicMsg = panicMsg[:500] + "...(truncated)"  // 总长 = 500 + 14 = 514
  }
  ```

  截断是对**整个 panicMsg**（含 prefix）切片到 500 字符，再加 14 字符后缀，总长 514。注释「prefix(15) + 截断 message(500) + 后缀(14) = 529」数学错误：
  - prefix 实际 16 字符（非 15）
  - 截断的是 panicMsg 整体（非 message 部分）
  - 实际总长 = 500 + 14 = 514（非 529）
- **影响**：
  - 当前断言 `> 529` 永远通过（实际 514 < 529），测试不会失败
  - 若未来截断逻辑误改为「prefix + 截断 message(500) + suffix」（总长 530），断言 `> 529` 会失败但仅差 1 字符，且断言文案误导维护者
  - 阈值过松，无法捕获截断逻辑回归
- **复现依据**：构造 600 字符 panicMsg，实际 stored = 514；`514 > 529` 为 false，断言通过。若改为 stored = 530（误逻辑），`530 > 529` 为 true，断言失败——但失败信息「want <= 529」会误导维护者改为 `> 530`，掩盖回归。
- **修复建议**：
  - 将注释改为「截断后总长 = 500 + 14 = 514 字符；prefix(16) 包含在 500 内」
  - 将断言改为强断言：`if len(plan.LastError) != 514 { t.Fatalf(...) }`
- **验证方法**：构造 600 字符 panicMsg，断言 `len == 514`；改截断逻辑为「prefix + msg(500) + suffix」后断言失败。

---

### P2-TC-COV-6 — seedFailedAIPlansForTest 缺独立单元测试

- **代码位置**：`internal/api/ai_plan_cleanup_test.go:314-339`
- **事实**：PERF-TEST-1 引入 `seedFailedAIPlansForTest` helper（multi-row INSERT，每批 1000 行），被两个测试间接覆盖：
  - `TestCleanupOldAIPlansMaxIterations`：count=10010（10 批 1000 + 1 批 10）✅
  - `TestCleanupOldAIPlansExact10000Boundary`：count=10000（10 批 1000）✅
  
  但未独立测试以下边界：
  - count=0（应不插入任何记录）❌
  - count=1（单行单批）❌
  - count=1000（恰好一批）❌
  - count=1001（跨批，第二批仅 1 行）❌
  - count=9999（非整除，最后一批 999 行）❌
  
  helper 自身含分支逻辑：`if end > count { end = count }`、`placeholders[:len(placeholders)-1]`（去末尾逗号）、`args` 切片构造。
- **影响**：若 helper 切片逻辑有 off-by-one（如 `end > count` 误为 `end >= count`，或 `placeholders[:len-1]` 误删首字符），仅在特定 count 下暴露。当前间接覆盖仅 10000 / 10010 两个值，无法捕获 count=1 或 count=1001 的边界 bug。
- **复现依据**：`Grep "TestSeedFailedAIPlansForTest" internal/` 无结果。
- **修复建议**：新增 `TestSeedFailedAIPlansForTestBoundaries`：

  ```go
  func TestSeedFailedAIPlansForTestBoundaries(t *testing.T) {
      cases := []int{0, 1, 999, 1000, 1001, 9999, 10000}
      for _, c := range cases {
          st, _ := store.Open(":memory:")
          st.DBExecForTest("INSERT INTO projects(id, name) VALUES(1, 'test')")
          seedFailedAIPlansForTest(t, st, 1, c)
          var got int
          st.DBQueryRowForTest("SELECT COUNT(*) FROM ai_plans WHERE project_id=1").Scan(&got)
          if got != c {
              t.Errorf("count=%d: want %d rows, got %d", c, c, got)
          }
          st.Close()
      }
  }
  ```

- **验证方法**：`go test -tags test -run TestSeedFailedAIPlansForTestBoundaries -v`；故意把 `if end > count` 改为 `if end >= count` 后，count=1000 用例应失败。

---

### P2-TC-COV-7 — TestCleanupOldAIPlansExact10000Boundary 日志断言强度不足

- **代码位置**：`internal/api/ai_plan_cleanup_test.go:304-308`
- **事实**：测试 `TestCleanupOldAIPlansExact10000Boundary` 核心断言 3：

  ```go
  logStr := logBuf.String()
  if strings.Contains(logStr, "remaining records will be cleaned next run") {
      t.Fatalf("P2-NEW-1: log should NOT contain 'remaining records will be cleaned next run'...")
  }
  ```

  仅断言「不含特定 WARN 子串」。但手工 trace `store.go:2182-2196`：
  - `iterationsUsed == maxIterations`（100 == 100）✅ 进入 if 块
  - `qerr == nil && remaining > 0`：remaining=0，false
  - `qerr != nil`：qerr=nil，false
  - 两分支均不进，**logBuf 应为空字符串**
- **影响**：当前断言无法区分「正确不打 WARN」与「打了其他误导性日志」。若代码改为：

  ```go
  // 错误修改：打 INFO 而非不打
  log.Printf("CleanupOldAIPlans: maxIterations reached, deleted=%d, no remaining", totalDeleted)
  ```

  测试仍通过，但行为偏离 P2-NEW-1 修复意图（「remaining==0 时不打任何日志」）。
- **复现依据**：当前实现下 logBuf 必为空（两分支都不进）；测试仅检查子串缺失。
- **修复建议**：加强断言：

  ```go
  if logStr != "" {
      t.Fatalf("P2-NEW-1: expected empty log when remaining=0, got: %q", logStr)
  }
  ```

  若担心未来加 INFO 日志（如「completed in 100 batches」），可放宽为 `!strings.Contains(logStr, "maxIterations")`，但仍应比当前「不含 remaining 子串」更强。
- **验证方法**：当前测试通过；在 `store.go:2193` 注释处加一行 `log.Printf("maxIterations reached, no remaining")` 后，加强断言应失败，当前断言仍通过（暴露弱点）。

---

### P2-TC-COV-8 — V5.22-FLAKY-1 singleFork=true 缺自动化回归验证

- **代码位置**：`web/vite.config.ts:15`
- **事实**：注释声称「避免 EditorPage.test.tsx:302 waitFor(() => screen.getByText(/a.mp4/)) 超时 flaky」，并固化为默认行为。但：
  - 无压力测试（如 `vitest run --repeat 10`）验证 flaky 已消除
  - 无 CI 配置（仓库无 `.github/workflows/`）定期跑压力测试
  - 注释说「780 个测试串行运行仍 < 10s」但无 benchmark 数据记录
  - singleFork 是全局配置，影响所有测试文件，性能损失未量化
- **影响**：
  - 若未来 vitest 版本升级改变 singleFork 行为，或新增测试文件隐式依赖并发，可能引入新 flaky 而无人察觉
  - singleFork 抹平所有文件级并发，780 测试串行 < 10s 是经验数据，无 benchmark 防回归
  - EditorPage.test.tsx:302 的 flaky 根因（waitFor 超时）未公开分析，仅靠 singleFork 绕过
- **复现依据**：`Glob .github/workflows/*.yml` 无结果；`Glob web/package.json` 中无 `test:stress` 脚本。
- **修复建议**：
  - 在 `web/package.json` 加 `"test:stress": "vitest run --repeat 10 src/EditorPage.test.tsx"`
  - 在 `AGENTS.md` 测试命令节追加「flaky 排查时跑 `npm run test:stress`」
  - 在 `vite.config.ts` 注释补充 flaky 根因（如「EditorPage.test.tsx:302 waitFor 在并发模式下与 jsdom 定时器竞争」）
- **验证方法**：本地 `cd web && npx vitest run --repeat 10 src/EditorPage.test.tsx` 应 10/10 全绿。

---

### P2-TC-COV-9 — TestPanicPathLastErrorTruncationBoundary500 缺 message 内容断言

- **代码位置**：`internal/api/ai_plan_async_test.go:404-415`
- **事实**：测试 `TestPanicPathLastErrorTruncationBoundary500` 断言：

  ```go
  expectedPrefix := "internal panic: "
  if !strings.HasPrefix(plan.LastError, expectedPrefix) { ... }
  if strings.HasSuffix(plan.LastError, "...(truncated)") { ... }
  if len(plan.LastError) != 500 { ... }
  ```

  仅验证 prefix + 长度 + 不含截断后缀，未验证中间 484 字符是否全为 'B'。
- **影响**：若 `api.go:5984` 拼接逻辑被误改，如：

  ```go
  // 错误修改：少一个空格
  panicMsg := fmt.Sprintf("internal panic:%v", r)  // prefix 变 15 字符
  ```

  则 panicMsg = 15 + 484 = 499 字符，不截断，stored = 499。断言 `len != 500` 会失败——此场景能捕获。
  
  但若改为：

  ```go
  // 错误修改：加换行
  panicMsg := fmt.Sprintf("internal panic: \n%v", r)  // prefix 变 17 字符
  ```

  panicMsg = 17 + 484 = 501 > 500，触发截断，stored = 500 + 14 = 514。断言 `len != 500` 失败——此场景也能捕获。
  
  但若改为：

  ```go
  // 错误修改：拼接到末尾
  panicMsg := fmt.Sprintf("internal panic: %v ", r)  // 末尾多空格
  ```

  panicMsg = 16 + 484 + 1 = 501，截断到 500，stored = 514。断言失败——能捕获。
  
  但若 `boundaryMsg` 本身被误改（如 `strings.Repeat("B", 483)` + 一个 'C'），panicMsg = 16 + 484 = 500，不截断，stored = "internal panic: " + 483'B' + 'C' = 500。断言全通过——**无法捕获 message 内容篡改**。
- **复现依据**：当前断言不验证 `plan.LastError == "internal panic: " + strings.Repeat("B", 484)`。
- **修复建议**：加全等断言：

  ```go
  expected := "internal panic: " + strings.Repeat("B", 484)
  if plan.LastError != expected {
      t.Fatalf("last_error at boundary=500: want exact match (prefix + 484 'B'), got length=%d, content=%q", len(plan.LastError), plan.LastError)
  }
  ```

- **验证方法**：当前测试通过；把 `boundaryMsg` 改为 `strings.Repeat("B", 483) + "C"` 后，加强断言失败，当前断言仍通过（暴露弱点）。

---

### P2-TC-COV-10 — P2-TC-22-2 反向断言隐式耦合 poll 间隔 = 2s

- **代码位置**：`web/src/EditorPage.test.tsx:808-815`
- **事实**：测试 `v5.23 P2-TC-22-2` 反向断言推进 119s（60s + 59s），断言超时文案不出现。再推进 2s（总 121s）触发超时。
  
  手工 trace `EditorPage.tsx:1153-1204` poll 循环：
  - `deadline = Date.now() + 120000`（120s）
  - 每轮 `setTimeout(r, 2000)`（2s sleep）+ mock 立即返回 generating + `continue`
  - 119s 时位于第 60 轮 sleep 中（118s→120s），while 条件 `119000 < 120000` 仍 true，未退出循环，未触发超时分支 → 反向断言通过 ✅
  - 121s 时第 60 轮 sleep 完成（120s），poll 返回 generating，continue，while 条件 `120000 < 120000` false，退出循环，触发超时分支 → 正向断言通过 ✅
  
  **隐式耦合**：测试假设 poll 间隔 = 2s。若未来 `EditorPage.tsx:1159` 的 `setTimeout(r, 2000)` 改为：
  - `setTimeout(r, 1500)`：119s 时第 79 轮 sleep（118.5s→120s），仍 < 120s，反向断言通过；但 121s 时第 80 轮 sleep 已完成（120s），while 退出，正向断言通过——OK
  - `setTimeout(r, 3000)`：119s 时第 39 轮 sleep（117s→120s），仍 < 120s，反向断言通过；但 121s 时第 40 轮 sleep（120s→123s）未完成，while 未退出，**正向断言可能失败**（waitFor 超时）
  - `setTimeout(r, 4000)`：119s 时第 29 轮 sleep（116s→120s），仍 < 120s；121s 时第 30 轮 sleep（120s→124s）未完成，**正向断言失败**
  
  测试注释（line 808-809）未标注此耦合。
- **影响**：若未来为性能优化调整 poll 间隔（如改为 3s 减少 API 调用），P2-TC-22-2 正向断言会假阳性失败，维护者需反向排查至 fake timer 推进量。测试与实现隐式耦合且未文档化。
- **复现依据**：`EditorPage.tsx:1159` 硬编码 `setTimeout(r, 2000)`；测试注释 line 786 说「先推进 119s 断言超时文案不存在，再推进 2s（总 121s）断言超时文案出现」，未说明 119s 与 poll 间隔的关系。
- **修复建议**：
  - **方案 A（注释）**：在测试 line 808 加注释「依赖 EditorPage.tsx poll 间隔 = 2s；若改间隔需同步本测试推进量」
  - **方案 B（解耦）**：将 `setTimeout(r, 2000)` 间隔提取为模块常量 `AI_PLAN_POLL_INTERVAL_MS = 2000` 并 export，测试引用常量计算推进量：

    ```ts
    const pollInterval = 2000;
    const deadline = 120000;
    // 推进到 deadline - pollInterval/2（确保在 sleep 中）
    await act(async () => { await vi.advanceTimersByTimeAsync(deadline - pollInterval); });
    ```

  - 方案 B 更彻底，但改动跨文件，超出 v5.23 范围；建议 v5.24+ 采纳。
- **验证方法**：人工 review；临时把 `setTimeout(r, 2000)` 改为 `setTimeout(r, 3000)` 跑测试，正向断言应失败（验证耦合存在）。

---

## 5. 测试覆盖维度专项评估

### 5.1 测试完整性

| 修复点 | 应覆盖分支 | 已覆盖 | 缺失 | 评级 |
|--------|-----------|--------|------|------|
| P2-NEW-1 | qerr==nil && remaining>0 / qerr==nil && remaining==0 / qerr!=nil | 2/3 | qerr!=nil | 🟡 P2 |
| P2-NEW-2 | uerr==nil / uerr!=nil | 1/2 | uerr!=nil | 🟡 P2 |
| SEC-22-1 | build tag 生效（生产不含 helper） | 0/1 | 全部 | 🟡 P2 |
| P2-TC-22-1 | boundary=500 不截断 / >500 截断 / panic 恢复 | 3/3 | 无 | 🟢 达标 |
| P2-TC-22-2 | <deadline 不超时 / >=deadline 超时 | 2/2 | 无 | 🟢 达标 |
| PERF-TEST-1 | helper 边界（0/1/1000/1001/非整除） | 2/7 间接 | 5 边界 | 🟡 P2 |
| V5.22-FLAKY-1 | flaky 不再复现 | 0/1 | 全部 | 🟡 P2 |

**结论**：3 个修复点（P2-NEW-1 / P2-NEW-2 / SEC-22-1）的错误路径分支无覆盖，是测试完整性的主要缺口。P2-TC-22-1 / P2-TC-22-2 的正向 + 反向覆盖达标。

### 5.2 边界覆盖

| 边界类型 | 测试 | 评级 |
|---------|------|------|
| P2-NEW-1 恰好 10000 条（100 批 * 100） | `TestCleanupOldAIPlansExact10000Boundary` ✅ | 🟢 |
| P2-NEW-1 10010 条（超 10 条） | `TestCleanupOldAIPlansMaxIterations` ✅ | 🟢 |
| P2-TC-22-1 panicMsg 恰 500 字符 | `TestPanicPathLastErrorTruncationBoundary500` ✅ | 🟢 |
| P2-TC-22-1 panicMsg 600 字符 | `TestPanicPathLastErrorTruncation` ✅ | 🟢 |
| P2-TC-22-2 推进 119s（< 120s deadline） | 反向断言 ✅ | 🟢 |
| P2-TC-22-2 推进 121s（> 120s deadline） | 正向断言 ✅ | 🟢 |
| PERF-TEST-1 count=1000（恰好一批）/ 1001（跨批） | ❌ 未覆盖 | 🟡 P2-TC-COV-6 |

**结论**：核心修复点的边界覆盖达标；PERF-TEST-1 helper 的批次边界未独立测试。

### 5.3 反向断言

| 反向断言 | 测试 | 评级 |
|---------|------|------|
| P2-NEW-1 remaining==0 时不打 WARN | `TestCleanupOldAIPlansExact10000Boundary` line 305-308 ✅ | 🟢（但强度不足，见 P2-TC-COV-7） |
| P2-TC-22-1 boundary=500 不截断（不含后缀） | `TestPanicPathLastErrorTruncationBoundary500` line 409-411 ✅ | 🟢 |
| P2-TC-22-2 119s 时不显示超时文案 | line 813 `expect(screen.queryByText(...)).toBeNull()` ✅ | 🟢 |

**结论**：3 个新增测试均含反向断言，覆盖到位。P2-TC-COV-7 指出反向断言强度可加强。

### 5.4 错误路径覆盖

| 错误路径 | 测试 | 评级 |
|---------|------|------|
| P2-NEW-1 COUNT 查询失败（qerr != nil） | ❌ | 🟡 P2-TC-COV-1 |
| P2-NEW-2 UpdateAIPlanResult 失败（uerr != nil） | ❌ | 🟡 P2-TC-COV-2 |
| P2-NEW-2 shutdownCtx 取消时跳过 UpdateAIPlanResult | `ai_plan_shutdown_test.go` 既有测试 ✅ | 🟢（非本次新增） |
| SEC-22-1 生产构建含 helper | ❌ | 🟡 P2-TC-COV-3 |

**结论**：3 个修复点的错误路径分支均无覆盖。其中 P2-NEW-2 的 uerr 分支受 `Deps.Store` 具体类型限制，短期难以测试；P2-NEW-1 的 qerr 分支可通过 `st.Close()` 模拟，易修复。

### 5.5 回归测试

| 回归点 | 测试 | 评级 |
|--------|------|------|
| P2-NEW-1 不破坏 10010 条 WARN 行为 | `TestCleanupOldAIPlansMaxIterations` 既有 ✅ | 🟢 |
| P2-TC-22-1 不破坏 600 字符截断 | `TestPanicPathLastErrorTruncation` 既有 ✅ | 🟢 |
| P2-TC-22-1 不破坏 panic 恢复 | `TestGenerateAIPlanPanicRecovers` 既有 ✅ | 🟢 |
| P2-TC-22-2 不破坏 121s 超时 | TC-5 既有 + 本测试正向断言 ✅ | 🟢 |
| PERF-TEST-1 不破坏 10000/10010 条测试 | 两既有测试改用 helper 后仍通过 ✅ | 🟢 |

**结论**：回归测试网完整，新增测试未削弱既有覆盖。

### 5.6 测试隔离

| 隔离维度 | 评估 | 评级 |
|---------|------|------|
| DB 隔离 | 所有 Go 测试用 `store.Open(":memory:")`，独立 DB ✅ | 🟢 |
| Server 隔离 | `httptest.NewServer` + `t.Cleanup(srv.Close)` ✅ | 🟢 |
| 全局 log 捕获 | `log.SetOutput(&logBuf)` + `t.Cleanup(restore)` ✅；无 `t.Parallel()`，包内串行无干扰 ✅ | 🟢 |
| 前端 mock 隔离 | `mockListClips.mockReset()` + `mockGenerateAIPlan.mockReset()` ✅ | 🟢 |
| Fake timer 隔离 | `vi.useFakeTimers` + `vi.useRealTimers()` 在测试末尾恢复 ✅ | 🟢 |
| 跨测试状态 | `ai_plan_cleanup_test.go` 两测试均用独立 store，无共享状态 ✅ | 🟢 |

**结论**：测试隔离到位，无串扰风险。

### 5.7 flaky 风险

| flaky 风险点 | 评估 | 评级 |
|-------------|------|------|
| Go 测试 5s 轮询超时（`TestPanicPathLastErrorTruncationBoundary500` line 383） | mock 同步 panic，goroutine recover < 100ms，5s 余量充足 ✅ | 🟢 |
| `TestCleanupOldAIPlansExact10000Boundary` multi-row INSERT 10000 行 | 注释说 < 200ms，内存 SQLite 充足 ✅ | 🟢 |
| `P2-TC-22-2` fake timer 推进 119s + 2s | fake timer 确定性，无实时依赖 ✅ | 🟢 |
| V5.22-FLAKY-1 singleFork=true 是否真正消除 EditorPage.test.tsx:302 flaky | **无自动化压力测试验证** ❌ | 🟡 P2-TC-COV-8 |
| `P2-TC-22-2` poll 间隔耦合 | **隐式耦合 setTimeout(2000)** ❌ | 🟡 P2-TC-COV-10 |

**结论**：新增测试本身 flaky 风险低；但 V5.22-FLAKY-1 修复缺乏回归验证，P2-TC-22-2 与 poll 间隔隐式耦合。

---

## 6. 结论与改进建议

### 6.1 总体评价

v5.23 测试覆盖维度审核通过，**0 P0 + 0 P1 + 10 P2**，不阻塞发布。

**亮点**：

- P2-TC-22-1 / P2-TC-22-2 反向断言设计优秀，填补了 v5.21 TC-3 / TC-5 的反向覆盖缺口
- P2-NEW-1 boundary 测试（恰好 10000 条）精准覆盖 off-by-one 边界
- PERF-TEST-1 multi-row INSERT 将测试预置从 1-3s 降到 < 200ms，且未削弱既有断言
- 测试隔离到位，无串扰风险
- 回归测试网完整，新增测试未破坏既有覆盖

**主要缺口**：

- 3 个修复点的错误路径分支无覆盖（P2-NEW-1 qerr / P2-NEW-2 uerr / SEC-22-1 build tag）
- 2 处注释字符数计算错误（prefix 15 vs 16）
- 2 处断言强度不足（log 子串检查 / message 内容未全等）
- 1 个 helper 缺独立边界测试
- 1 个 flaky 修复缺自动化回归验证

### 6.2 改进建议优先级

| 优先级 | P2 编号 | 建议 | 工作量 |
|--------|---------|------|--------|
| 高 | P2-TC-COV-1 | 新增 TestCleanupOldAIPlansQueryRemainingFailure（st.Close 模拟 COUNT 失败） | < 30 分钟 |
| 高 | P2-TC-COV-3 | 新增 scripts/verify_no_test_helpers_in_prod.sh + AGENTS.md 集成 | < 30 分钟 |
| 中 | P2-TC-COV-4 | 修正 ai_plan_async_test.go:412 注释（15 → 16，485 → 484） | < 5 分钟 |
| 中 | P2-TC-COV-5 | 修正 TestPanicPathLastErrorTruncation 阈值（529 → 514）+ 注释 | < 10 分钟 |
| 中 | P2-TC-COV-7 | 加强 TestCleanupOldAIPlansExact10000Boundary 日志断言 | < 5 分钟 |
| 中 | P2-TC-COV-9 | 加强 TestPanicPathLastErrorTruncationBoundary500 全等断言 | < 10 分钟 |
| 中 | P2-TC-COV-6 | 新增 TestSeedFailedAIPlansForTestBoundaries（0/1/1000/1001/9999） | < 30 分钟 |
| 低 | P2-TC-COV-8 | 加 npm test:stress 脚本 + AGENTS.md 文档 | < 15 分钟 |
| 低 | P2-TC-COV-10 | P2-TC-22-2 测试加 poll 间隔耦合注释 | < 5 分钟 |
| 低 | P2-TC-COV-2 | P2-NEW-2 uerr 分支：短期 st.Close 验证，长期 Deps.Store 改 interface | < 1 小时（短期）/ > 4 小时（长期） |

### 6.3 风险评估

- **发布风险**：低。所有 P2 均为「测试覆盖缺口」或「注释/断言精度」，不影响 v5.23 修复的正确性。
- **回归风险**：中。P2-NEW-1 / P2-NEW-2 / SEC-22-1 的错误路径分支无回归保护，未来误改不会触发测试失败。
- **维护风险**：低。注释错误（P2-TC-COV-4 / 5）可能误导维护者，但代码逻辑正确。

### 6.4 建议闭环计划

- **v5.24**：闭环 P2-TC-COV-1 / 3 / 4 / 5 / 7 / 9（高 + 中优先级，工作量 < 1.5 小时）
- **v5.25**：闭环 P2-TC-COV-6 / 8 / 10（低优先级 + helper 测试，工作量 < 1 小时）
- **v5.26+**：闭环 P2-TC-COV-2 长期方案（Deps.Store 改 interface，工作量 > 4 小时，影响面大需独立设计）

---

**审核人**：codex-engineering-workflows code-review-bugfix
**审核时间**：2026-07-21
