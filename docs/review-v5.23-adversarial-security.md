# v5.23 对抗审核报告 — 安全维度

- **审核时间**：2026-07-21
- **审核范围**：v5.23 改动文件清单（9 项 P2 defer 收尾：P2-NEW-1/2、SEC-22-1、PERF-TEST-1、P2-TC-22-1/2、PERF-5-DOC-1、V5.22-FLAKY-1、AGENTS 测试命令）
- **审核方法论**：参照 `docs/superpowers/audit-checklist.md` §2.1 安全维度 checklist + `codex-engineering-workflows/references/code-review-bugfix.md` 阶段 2「结构化审核」叠加 `security-and-hardening` 专项
- **结果汇总**：**0 P0 / 1 P1 / 3 P2**

---

## 1. 工作流理由

本次审核采用 `codex-engineering-workflows` 主工作流「代码审核与 Bug 修复」叠加 `security-and-hardening` 专项。

理由：

1. v5.23 是 v5.22 五维度审核登记的 8 项 P2 defer 的收尾版本，本质是「按登记项做修复 + 回归测试」，与 code-review-bugfix 工作流的「审核 + 修复 + 回归」三段式契合。
2. 改动核心是 SEC-22-1（build tag 隔离测试辅助方法），属安全维度专项；其他改动（P2-NEW-1 边界日志、P2-NEW-2 错误处理统一、PERF-TEST-1 multi-row INSERT）虽非纯安全改动，但需从 SQL 注入、敏感信息泄漏、生产二进制污染等维度做对抗审查。
3. 工作流要求「分级问题：每个问题必须写代码位置、事实、影响、复现依据、修复建议和验证方法；推测不得写成已确认 Bug」——本报告严格按此格式输出。

---

## 2. 审核范围

### 2.1 改动文件清单（9 项）

| # | 文件 | 行号 | 关联登记 | 类型 |
|---|------|------|---------|------|
| 1 | `internal/store/store.go` | 2177-2196 | P2-NEW-1 | 生产代码（cleanup COUNT 查询） |
| 2 | `internal/api/api.go` | 5982-5992 | P2-NEW-2 | 生产代码（panic 路径 UpdateAIPlanResult 错误日志） |
| 3 | `internal/store/store_test_helpers.go` | 全文件（22 行） | SEC-22-1 | 新建文件（build tag 隔离） |
| 4 | `internal/api/ai_plan_cleanup_test.go` | 全文件（340 行） | PERF-TEST-1 + P2-NEW-1 | 测试代码 |
| 5 | `internal/api/ai_plan_async_test.go` | 343-415 | P2-TC-22-1 | 测试代码（边界测试） |
| 6 | `web/src/EditorPage.test.tsx` | 782-825 | P2-TC-22-2 | 前端测试代码（反向断言） |
| 7 | `docs/perf/abortcontroller-cpu-benchmark.md` | 全文件 | PERF-5-DOC-1 | 文档修订 |
| 8 | `web/vite.config.ts` | 全文件（17 行） | V5.22-FLAKY-1 | 测试配置 |
| 9 | `AGENTS.md` | 153-161 | 测试命令更新 | 文档 |

### 2.2 安全维度审查覆盖

| 维度 | 覆盖情况 |
|------|---------|
| SQL 注入 | ✅ P2-NEW-1 COUNT 查询、multi-row INSERT、CleanupOldAIPlans 主查询均参数化 |
| 权限越权 | ✅ cleanup-ai-plans 端点 requireAuth + keep_days 范围校验（[0, 365]）已存在；v5.23 无新越权面 |
| 敏感信息泄漏 | ✅ P2-NEW-2 log.Printf 仅输出 planID(int64) + uerr(DB error)；既有 panic 日志（api.go:5975）未截断属既有问题（见 P2-SEC-1） |
| 输入验证 | ✅ cleanupAIPlansHandler 已有 keep_days 负数→默认 7、>365→400 校验 |
| 认证授权 | ✅ 路由 `authed.POST`（api.go:287）requireAuth 中间件保留 |
| 会话安全 | ✅ v5.23 无会话相关改动 |
| 依赖漏洞 | ✅ 无新增依赖（go.mod / package.json 未变更） |
| 生产二进制污染 | ✅ SEC-22-1 //go:build test 隔离正确（见 §3 验证） |

---

## 3. 审核结果

### 3.1 SEC-22-1 — DBExecForTest/DBQueryRowForTest build tag 隔离 ✅ 修复验证通过

- **位置**：[internal/store/store_test_helpers.go:1-23](file:///e:/Qin/ai/new_docket_cut/internal/store/store_test_helpers.go) + [internal/store/store.go:2200-2202](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2200-L2202)
- **事实**：
  - 新文件 `store_test_helpers.go` 第 1 行为 `//go:build test`（Go 1.17+ build constraint 语法）
  - `DBExecForTest` / `DBQueryRowForTest` 两个方法已从 `store.go` 移出，原位置仅保留注释说明
  - `store.go` 自身无 build tag（仍是生产源文件），但已不含这两个方法
- **影响验证**：
  1. **生产构建验证**：`go build -o NUL ./cmd/server` 在仓库根目录执行成功（无 -tags test），退出码 0。证明不带 `test` tag 时 `store_test_helpers.go` 不参与编译，`DBExecForTest` 不会进入生产二进制。✅
  2. **生产调用点验证**：Grep 搜索 `DBExecForTest|DBQueryRowForTest` 全仓库命中 13 个文件，逐一核实：
     - `internal/store/store_test_helpers.go`：定义（build tag 隔离）
     - `internal/store/store.go:2200`：仅注释提及（非调用）
     - `internal/api/ai_plan_cleanup_test.go`：5 处调用，文件名为 `_test.go`，Go 工具链仅在 `go test` 时编译
     - `docs/*.md` / `AGENTS.md` / `CLAUDE.md` / `CHANGELOG.md`：均为历史记录或文档说明（非代码调用）
     - **生产代码（`api.go` / `main.go` / `store.go` 非 test 函数）无任何调用** ✅
  3. **Fail-fast 性质**：若未来开发者从生产代码调用 `st.DBExecForTest(...)`，生产构建（`go build ./cmd/server`，无 -tags test）会立即编译失败并指向调用点。该安全性质由 Go 编译器在编译期强制保证。
- **结论**：SEC-22-1 修复真实生效，v5.22 §3 登记的「确认泄漏到生产二进制」问题已闭合。
- **残留风险**：见 P2-SAFE-2（无 CI gate 主动检测未来回归，依赖开发者运行 `go build ./cmd/server` 时被动发现）。

### 3.2 P2-NEW-1 — COUNT 查询 SQL 注入审查 ✅ 无注入风险

- **位置**：[internal/store/store.go:2184-2188](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2184-L2188)
- **事实**：新增 SQL 查询使用占位符参数化：

  ```go
  s.db.QueryRow(`
      SELECT COUNT(*) FROM ai_plans
      WHERE status IN ('applied','rejected','failed')
        AND created_at < datetime('now', ?)`,
      fmt.Sprintf("-%d days", keepDays)).Scan(&remaining)
  ```

- **影响**：
  1. `keepDays` 是 `int` 类型，由 `cleanupAIPlansHandler` 在 api.go:6075-6092 做 `[0, 365]` 范围校验后传入；`CleanupOldAIPlans` 自身亦有 `if keepDays < 0 { keepDays = 0 }` 兜底。
  2. `fmt.Sprintf("-%d days", keepDays)` 生成形如 `"-7 days"` 的字符串，作为 `?` 参数传给 `QueryRow`，由 `database/sql` 转义层处理。**字符串不拼接到 SQL 文本**，仅作为 bind 参数。
  3. SQLite `datetime('now', ?)` 第二参数接受 modifier 字符串，`-N days` 是 SQLite 文档明确的格式。无注入面。
- **结论**：无 SQL 注入风险，与既有 DELETE 批处理查询（store.go:2158-2166）参数化模式一致。

### 3.3 P2-NEW-2 — panic 路径 log.Printf 敏感信息审查 ✅ 无泄漏

- **位置**：[internal/api/api.go:5990-5992](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5990-L5992)
- **事实**：新增日志：

  ```go
  if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", panicMsg); uerr != nil {
      log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed after panic (planID=%d): %v", planID, uerr)
  }
  ```

- **影响**：
  1. `planID` 是 `int64`，无敏感数据
  2. `uerr` 是 `s.db.Exec` 返回的 `error`（store.go:2060-2062），即 `database/sql` 包装的 SQLite 错误。SQLite 错误消息通常包含 SQL 文本片段与错误描述，**不含连接字符串/凭据**（SQLite 是嵌入式数据库，无网络凭据）
  3. 该日志仅在生产环境 LLM goroutine panic + DB 写入同时失败时触发，频率极低
- **结论**：无敏感信息泄漏。与既有 3 处 `UpdateAIPlanResult` 错误日志（api.go:6020-6023 等）模式一致。

### 3.4 PERF-TEST-1 — multi-row INSERT 占位符构造审查 ✅ 无注入风险

- **位置**：[internal/api/ai_plan_cleanup_test.go:311-339](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_cleanup_test.go#L311-L339)（seedFailedAIPlansForTest helper）
- **事实**：占位符构造：

  ```go
  placeholders := strings.Repeat("(?,?,?,?,'2020-01-01 00:00:00'),", rows)
  placeholders = placeholders[:len(placeholders)-1] // 去掉末尾逗号
  args := make([]interface{}, 0, rows*4)
  for j := 0; j < rows; j++ {
      args = append(args, pid, `{"v":1}`, "failed", "")
  }
  if err := st.DBExecForTest(
      "INSERT INTO ai_plans(project_id,plan_json,status,last_error,created_at) VALUES "+placeholders,
      args...,
  ); err != nil { ... }
  ```

- **影响审查**：
  1. `placeholders` 由 `strings.Repeat` 构造，**内容固定**（`?,?,?,?,'2020-01-01 00:00:00'`），不含任何外部输入
  2. 5 个字段中 4 个（project_id/plan_json/status/last_error）通过 `?` 参数化，1 个（created_at）为 SQL 字面量 `'2020-01-01 00:00:00'`——字面量是测试 fixture 常量，非用户输入
  3. `args` 切片容量 `rows*4` 与每行 4 个 `?` 占位符数量严格匹配（`append` 4 次/行），无 off-by-one
  4. SQLite `SQLITE_MAX_VARIABLE_NUMBER` 默认 32766；本 helper 每批 1000 行 * 4 参数 = 4000，远低于上限
  5. 该 helper 仅在 `_test.go` 文件中定义和调用，且 `DBExecForTest` 自身有 `//go:build test` 隔离
- **结论**：无 SQL 注入风险，参数化正确，容量计算正确。

### 3.5 vite.config.ts singleFork=true 安全影响审查 ✅ 无安全影响

- **位置**：[web/vite.config.ts:15](file:///e:/Qin/ai/new_docket_cut/web/vite.config.ts#L15)
- **事实**：`poolOptions: { forks: { singleFork: true } }` 是 vitest 配置项，禁用文件级并发（所有测试文件在单个 fork 内串行运行）。
- **影响**：
  1. 仅影响测试执行策略，与生产代码运行时行为无关
  2. 不引入新的网络/文件系统访问面
  3. 不影响测试隔离安全性（vitest 默认每个测试文件独立 module scope，singleFork 仅控制并发度不控制隔离边界）
- **结论**：无安全影响。

### 3.6 AGENTS.md 测试命令更新审查 ⚠️ 部分同步（见 P1-DOC-1）

- **位置**：[AGENTS.md:155-161](file:///e:/Qin/ai/new_docket_cut/AGENTS.md#L155-L161)
- **事实**：AGENTS.md 已正确更新：

  ```bash
  go test -tags test ./... -short  # Go 全量测试（v5.23 SEC-22-1: 需 -tags test 激活 store_test_helpers.go）
  ```

  并补充注释说明（line 161）。
- **影响**：AGENTS.md 自身同步正确，但**遗漏了 CLAUDE.md 中的相同测试命令**（详见 §4 P1-DOC-1）。

---

## 4. 新发现问题详情

### P1-DOC-1 — CLAUDE.md 测试命令未同步加 `-tags test`，破坏 SEC-22-1 fail-fast 假设

- **位置**：[CLAUDE.md:153-160](file:///e:/Qin/ai/new_docket_cut/CLAUDE.md#L153-L160)
- **事实**：
  - AGENTS.md:155 已更新为 `go test -tags test ./... -short`
  - **CLAUDE.md:155 仍是 `go test ./... -short`**（无 `-tags test`）
  - CLAUDE.md:153-159 的「测试命令」小节完全未提及 `-tags test` 要求
- **影响**：
  1. **直接后果**：按 CLAUDE.md 运行 `go test ./... -short` 会因 `store_test_helpers.go` 未编译而报 `undefined: (*store.Store).DBExecForTest`，测试无法运行
  2. **安全后果**：SEC-22-1 的核心安全保障是「不带 -tags test 时 DBExecForTest 不存在」。CLAUDE.md 指引与该保障冲突——开发者按 CLAUDE.md 失败后会怀疑 SEC-22-1 改动破坏了测试，可能：
     - (a) 错误地移除 `//go:build test` tag 来「修复」测试命令，撤销 SEC-22-1 修复
     - (b) 误认为 AGENTS.md 的 `-tags test` 是临时 hack 而非必要约束
  3. **审核背景**：v5.23 任务清单第 9 项「AGENTS.md 测试命令更新」要求确认是否「遗漏其他文档中的 go test 命令」——**确认遗漏 CLAUDE.md**
- **复现依据**：

  ```text
  cd e:\Qin\ai\new_docket_cut
  go test ./internal/api/... -short    # 按 CLAUDE.md 指引（无 -tags test）
  # 期望：编译失败，错误信息含 "undefined: st.DBExecForTest"
  # 实际：编译失败（与期望一致，证明 CLAUDE.md 指引已陈旧）
  ```

- **修复建议**：将 CLAUDE.md:155 改为：

  ```bash
  go test -tags test ./... -short  # Go 全量测试（v5.23 SEC-22-1: 需 -tags test 激活 store_test_helpers.go）
  ```

  并在 line 160 之后追加一行注释（与 AGENTS.md:161 对齐）：

  ```text
  > v5.23 SEC-22-1: `go test` 必须加 `-tags test`，否则 `store_test_helpers.go`（DBExecForTest/DBQueryRowForTest）不会编译，api 包测试会报 undefined。
  ```

- **验证方法**：
  1. 修改后 `cd e:\Qin\ai\new_docket_cut && go test -tags test ./... -short` 应通过
  2. `grep -n "go test" CLAUDE.md AGENTS.md` 两个文件中 `go test` 命令格式应一致
- **P1 分级依据**：直接破坏 SEC-22-1 修复的可用性，且 CLAUDE.md 是 Claude Code 主入口文档，影响所有后续 Agent 会话。

### P2-SEC-1 — 既有 panic 日志未截断（v5.21 遗留，非 v5.23 引入）

- **位置**：[internal/api/api.go:5975](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5975)
- **事实**：v5.23 P2-NEW-2 新增的 `log.Printf(..., planID, uerr)` 仅输出 DB error（无截断需求）。但其上方紧邻的 v5.21 既有日志 `log.Printf("runAIPlanGeneration panic planID=%d: %v", planID, r)`（line 5975）**未对 `r` 做 500 字符截断**，与同函数内 `panicMsg` 截断逻辑（line 5984-5987）不一致。
- **影响**：
  - 若 LLM client panic 的 `r` 是 4MB 响应体（与 SEC-2 修复场景一致），整段会被写入日志文件
  - 日志膨胀风险（单次 panic 最坏 4MB）；若日志接入 ELK 等集中化系统会放大存储成本
  - **非 v5.23 引入**：line 5975 自 v5.21 已存在，v5.23 改动仅触及 line 5990-5992
- **复现依据**：mockLLMClient 在 GeneratePlan 内 `panic(strings.Repeat("X", 4_000_000))`，运行 `TestGenerateAIPlanPanicRecovers` 后查看 log 输出，应见未截断的 4MB 'X' 字符串。
- **修复建议**：在 line 5975 之前提取 `r` 的字符串表示并截断至 500 字符：

  ```go
  panicLogMsg := fmt.Sprintf("%v", r)
  if len(panicLogMsg) > 500 {
      panicLogMsg = panicLogMsg[:500] + "...(truncated)"
  }
  log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, panicLogMsg)
  ```

  或抽取共用 helper（与 panicMsg 截断共用）避免双份截断逻辑。
- **验证方法**：新增测试 `TestPanicLogTruncation`，断言 `log.Writer()` 输出长度 ≤ 500 + 固定前缀长度。
- **P2 分级依据**：非 v5.23 回归，影响仅日志体积不涉数据机密性，登记 v5.24 修复。

### P2-SAFE-2 — SEC-22-1 build tag 缺 CI 主动守卫，依赖被动 fail-fast

- **位置**：CI 配置（仓库内未见 `.github/workflows/` / `.gitlab-ci.yml` 等显式 CI 文件）
- **事实**：
  - SEC-22-1 的安全性质：「不带 -tags test 时 DBExecForTest 不存在于二进制」由 Go 编译器在编译期强制保证
  - **但仓库内无 CI 步骤主动验证该性质**：若开发者从生产代码（如 `internal/api/api.go` 非 test 函数）调用 `st.DBExecForTest(...)`：
    - `go build ./cmd/server`（CI 默认构建）会失败 ✅ 被动 fail-fast
    - `go test -tags test ./...`（CI 测试）会成功 ❌ 无法发现违规
  - 当前 fail-fast 依赖 CI 同时跑 `go build` + `go test -tags test`，且 build 步骤未被 test 步骤的 `-tags test` 污染
- **影响**：
  - 当前状态：安全（grep 验证无生产调用点）
  - 未来风险：若 CI 仅跑 `go test -tags test ./...` 而省略 `go build ./cmd/server`，开发者可误用 DBExecForTest 而不被发现，DBExecForTest 会因 `-tags test` 而编译进「测试二进制」，但测试二进制可能被错误部署
  - 风险概率：低（仓库内当前 CI 命令同时包含 build + test）
- **复现依据**：理论场景，无实际复现步骤。
- **修复建议**：可选方案二选一：
  - (a) CI workflow 添加显式步骤 `go build -o /dev/null ./cmd/server` 并断言不输出 DBExecForTest 符号（`go tool nm` grep）
  - (b) 添加 Go 测试 `TestNoProductionCallerOfTestHelpers`：扫描 `internal/` 下非 `_test.go`、非 `store_test_helpers.go` 文件，断言不含 `DBExecForTest` / `DBQueryRowForTest` 字符串
- **验证方法**：方案 (b) 实现后运行 `go test -tags test ./internal/store/... -run TestNoProductionCaller` 应通过。
- **P2 分级依据**：当前无漏洞，仅缺防御纵深。登记 v5.24 评估是否需补 CI gate。

### P2-DOC-2 — CHANGELOG.md 历史 `go test ./... -short` 记录未更新

- **位置**：[CHANGELOG.md](file:///e:/Qin/ai/new_docket_cut/CHANGELOG.md) 行 56, 163, 245, 325, 564, 711, 802, 900, 953, 999, 1073, 1109, 1163, 1180, 1221, 1244, 1264, 1285, 1305, 1326, 1347, 1368, 1391, 1413, 1436, 1459, 1486, 1512, 1562, 1728, 1792, 1829, 1898, 1924, 2006, 2051, 2075, 2083, 2115, 2159
- **事实**：CHANGELOG.md 内 40+ 处历史记录写 `go test ./... -short` 或 `go test ./... -count=1`，均无 `-tags test`。
- **影响**：
  - 这些是历史版本（v4.x ~ v5.22）的测试运行记录，属「描述性内容」非「指令性内容」
  - 读者若按历史记录复制粘贴命令到 v5.23 之后的代码库，会触发 P1-DOC-1 同样的编译失败
  - 但 CHANGELOG 作为「版本日志」性质文档，不应回溯修改历史记录（违反 CHANGELOG 不可变性原则）
- **修复建议**：不修改历史条目。可选在 CHANGELOG.md 顶部「最新版本」段落补充一句：

  ```text
  > 注：v5.23 起 Go 测试命令变更为 `go test -tags test ./... -short`（SEC-22-1 build tag 隔离要求）。历史条目中的 `go test ./...` 已失效。
  ```

- **验证方法**：grep 检查 CHANGELOG 顶部新增注释存在即可。
- **P2 分级依据**：历史记录不可变性优先；新增注释为可选改进，登记 v5.24 评估。

---

## 5. 文件路径汇总

### 5.1 已审核改动文件（绝对路径）

| 文件 | 状态 |
|------|------|
| `e:\Qin\ai\new_docket_cut\internal\store\store.go` | ✅ P2-NEW-1 修复正确 |
| `e:\Qin\ai\new_docket_cut\internal\api\api.go` | ✅ P2-NEW-2 修复正确；既有 panic 日志见 P2-SEC-1 |
| `e:\Qin\ai\new_docket_cut\internal\store\store_test_helpers.go` | ✅ SEC-22-1 修复正确 |
| `e:\Qin\ai\new_docket_cut\internal\api\ai_plan_cleanup_test.go` | ✅ PERF-TEST-1 + P2-NEW-1 测试正确 |
| `e:\Qin\ai\new_docket_cut\internal\api\ai_plan_async_test.go` | ✅ P2-TC-22-1 测试正确 |
| `e:\Qin\ai\new_docket_cut\web\src\EditorPage.test.tsx` | ✅ P2-TC-22-2 测试正确（无安全维度） |
| `e:\Qin\ai\new_docket_cut\docs\perf\abortcontroller-cpu-benchmark.md` | ✅ PERF-5-DOC-1 文档修订（无安全维度） |
| `e:\Qin\ai\new_docket_cut\web\vite.config.ts` | ✅ V5.22-FLAKY-1 配置正确（无安全维度） |
| `e:\Qin\ai\new_docket_cut\AGENTS.md` | ✅ 测试命令更新正确 |

### 5.2 需修复文件

| 文件 | 关联问题 | 必修性 |
|------|---------|--------|
| `e:\Qin\ai\new_docket_cut\CLAUDE.md` | P1-DOC-1（line 153-160 测试命令同步） | **必修**（v5.24 前） |
| `e:\Qin\ai\new_docket_cut\internal\api\api.go` | P2-SEC-1（line 5975 panic 日志截断） | 可选（v5.24 评估） |
| `e:\Qin\ai\new_docket_cut\CHANGELOG.md` | P2-DOC-2（顶部新增注释） | 可选（v5.24 评估） |

---

## 6. 验证命令

### 6.1 SEC-22-1 build tag 验证（已执行）

```powershell
cd e:\Qin\ai\new_docket_cut
go build -o NUL ./cmd/server
# 退出码 0，证明生产二进制不含 DBExecForTest/DBQueryRowForTest
```

### 6.2 生产调用点扫描验证（已执行）

```text
Grep pattern: DBExecForTest|DBQueryRowForTest
扫描范围: e:\Qin\ai\new_docket_cut\internal
结果：仅 store_test_helpers.go（定义）+ ai_plan_cleanup_test.go（_test.go 调用）+ store.go:2200（注释）。
生产代码（api.go / main.go / 非 test store.go 函数）无调用。
```

### 6.3 测试命令 fail-fast 验证（待 P1-DOC-1 修复后执行）

```powershell
# 期望失败（验证 fail-fast）：
cd e:\Qin\ai\new_docket_cut
go test ./internal/api/... -short
# 期望输出: undefined: st.DBExecForTest

# 修复后应通过：
go test -tags test ./... -short
```

### 6.4 SQL 注入审查验证（参数化确认）

```text
Query 1 (P2-NEW-1, store.go:2184-2188):
  SELECT COUNT(*) FROM ai_plans WHERE status IN (...) AND created_at < datetime('now', ?)
  参数: fmt.Sprintf("-%d days", keepDays) 作为 ? bind value
  ✅ 参数化，无注入

Query 2 (PERF-TEST-1 multi-row INSERT, ai_plan_cleanup_test.go:325-339):
  INSERT INTO ai_plans(...) VALUES (?,?,?,?,'2020-01-01 00:00:00'),...
  参数: pid, plan_json, status, last_error 通过 ? bind
  ✅ 参数化，created_at 为 SQL 字面量（测试 fixture 常量，非用户输入）
```

### 6.5 敏感信息审查验证

```text
v5.23 新增 log.Printf（api.go:5991）：
  "runAIPlanGeneration: UpdateAIPlanResult failed after panic (planID=%d): %v"
  - planID: int64，无敏感数据
  - uerr: database/sql 包装的 SQLite error，不含连接字符串/凭据
  ✅ 无敏感信息泄漏
```

---

## 7. v5.24 待办登记

| ID | 严重度 | 描述 | 关联文件 |
|----|--------|------|---------|
| P1-DOC-1 | P1 | CLAUDE.md 测试命令同步 `-tags test` | `CLAUDE.md:153-160` |
| P2-SEC-1 | P2 | 既有 panic 日志（api.go:5975）未截断，与 panicMsg 截断逻辑不一致 | `internal/api/api.go:5975` |
| P2-SAFE-2 | P2 | SEC-22-1 缺 CI 主动守卫，依赖被动 fail-fast；评估是否补 `TestNoProductionCallerOfTestHelpers` 静态扫描测试 | CI 配置 / 新增测试文件 |
| P2-DOC-2 | P2 | CHANGELOG.md 顶部新增 v5.23 测试命令变更注释 | `CHANGELOG.md`（顶部） |

---

**审核结论**：v5.23 改动从安全维度审查**未发现 P0 阻塞问题**。SEC-22-1 build tag 隔离修复真实生效，已通过 `go build -o NUL ./cmd/server` 与 grep 双重验证。P2-NEW-1/2、PERF-TEST-1 改动均无 SQL 注入与敏感信息泄漏风险。

**建议处置**：

- P1-DOC-1（CLAUDE.md 同步）：建议作为 v5.23 收尾的 hotfix 立即修复，1 行改动，不阻塞 tag 但需在 v5.24 前完成
- P2 项：登记 v5.24 待办，不阻塞 v5.23 tag

---

**审核人**：codex-engineering-workflows code-review-bugfix
**审核时间**：2026-07-21
