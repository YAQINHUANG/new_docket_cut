# v5.23 正确性维度对抗审核报告

- **版本**：v5.23
- **基线**：v5.22
- **审核时间**：2026-07-21
- **审核维度**：正确性（逻辑错误 / 边界条件 / 并发安全 / 错误处理 / 资源泄漏 / 数据一致性）
- **审核方法论**：`docs/superpowers/audit-checklist.md` §2.2 正确性维度 7 项 + 跨切片累积扫描
- **工作流**：`codex-engineering-workflows` → code-review-bugfix

---

## §1 工作流理由

v5.23 收尾 v5.22 5 维度审核登记的 8 项 P2 defer（P2-NEW-1 / P2-NEW-2 / SEC-22-1 / PERF-TEST-1 / P2-TC-22-1 / P2-TC-22-2 / PERF-5-DOC-1 / V5.22-FLAKY-1），属于 bugfix + 测试加固 + 文档修订混合批次。按 `code-review-bugfix` 工作流：

1. **确定范围**：9 个改动文件（2 个生产代码 / 1 个新测试辅助文件 / 3 个测试文件 / 1 个文档 / 1 个 vitest 配置 / 1 个 AGENTS.md）。
2. **结构化审核**：聚焦正确性维度 7 项 checklist，叠加边界条件 off-by-one 扫描、shutdownCtx 检查顺序一致性扫描、SQL 参数化扫描、build tag 编译完整性扫描。
3. **分级问题**：按 P0/P1/P2 分级，每项写代码位置/事实/影响/复现依据/修复建议/验证方法。推测不得写成已确认 Bug。
4. **既有问题区分**：按 audit-checklist §1.1「区分既有问题与本次问题」，对非 v5.23 引入的问题单独标注。

---

## §2 范围

### 2.1 v5.23 改动文件清单（9 项）

| ID | 文件 | 改动类型 | 行号 |
|----|------|----------|------|
| P2-NEW-1 | `internal/store/store.go` | 生产代码修复 | 2177-2196 |
| P2-NEW-2 | `internal/api/api.go` | 生产代码修复 | 5982-5992 |
| SEC-22-1 | `internal/store/store_test_helpers.go` | 新文件 + build tag | 1-23 |
| PERF-TEST-1 | `internal/api/ai_plan_cleanup_test.go` | 测试优化 + 新测试 | 199, 250-339 |
| P2-TC-22-1 | `internal/api/ai_plan_async_test.go` | 新边界测试 | 343-416 |
| P2-TC-22-2 | `web/src/EditorPage.test.tsx` | 反向断言 | 781-824 |
| PERF-5-DOC-1 | `docs/perf/abortcontroller-cpu-benchmark.md` | 文档修订 | 66 |
| V5.22-FLAKY-1 | `web/vite.config.ts` | vitest 配置 | 12-15 |
| 文档同步 | `AGENTS.md` | 测试命令更新 | 153-161 |

### 2.2 不在本轮范围

- v5.22 已审核闭合的 27 项 defer 验证（已在 v5.22 主报告定稿）。
- 非 v5.23 改动文件的既有问题（仅标注，不计入 v5.23 P0/P1/P2 计数）。

---

## §3 审核结果

### 3.1 P0（阻塞）

| 计数 | 0 |
|------|---|

无 P0 问题。

### 3.2 P1（严重）

| 计数 | 0 |
|------|---|

无 P1 问题。

### 3.3 P2（建议）

| ID | 代码位置 | 事实 | 影响 | 复现依据 | 修复建议 | 验证方法 |
|----|----------|------|------|----------|----------|----------|
| P2-CORR-1 | `internal/api/ai_plan_async_test.go:403, 412, 414` | TestPanicPathLastErrorTruncationBoundary500 测试的注释和 Fatalf 错误消息字符串存在算术不一致。Line 348 正确指出 `"internal panic: "` 是 16 字符（`i-n-t-e-r-n-a-l-空格-p-a-n-i-c-:-空格`），line 351 正确计算 `500 - 16 = 484`，line 352 正确使用 `strings.Repeat("B", 484)`。但 line 403 注释写 `"internal panic: " + 485 'B' = 500 字符`（16+485=501≠500），line 412 注释写 `prefix 15 + message 485`（prefix 实际是 16），line 414 Fatalf 字符串写 `prefix 15 + msg 485`。 | 测试实际逻辑正确（boundaryMsg=484 → panicMsg=16+484=500 → `len > 500` 为 false 不截断 → 断言 `len != 500` 通过），测试会通过。但注释和错误消息误导未来维护者，且与同函数 line 348 的「非 15 字符」声明自相矛盾，可能在后续修改时引入真实 bug。 | 阅读对比 line 348/351/352（正确：16 字符/484）与 line 403/412/414（错误：485/prefix 15）。 | 将 line 403 的 `485 'B'` 改为 `484 'B'`；将 line 412 注释改为 `prefix 16 + message 484`；将 line 414 Fatalf 字符串改为 `prefix 16 + msg 484`。 | `cd e:\Qin\ai\new_docket_cut && go test -tags test ./internal/api/ -run TestPanicPathLastErrorTruncationBoundary500 -v`（修复前后均应 PASS，但修复后注释与代码一致） |
| P2-CORR-2（既有问题，非 v5.23 引入） | `internal/api/api.go:6029-6034` | runAIPlanGeneration 的 marshal 失败路径在调用 UpdateAIPlanResult 前未检查 shutdownCtx。v5.23 P2-NEW-2 修复了 panic 路径的 shutdownCtx 检查（line 5978-5981），LLM 错误路径有检查（line 6004-6007），成功路径有检查（line 6024-6027），但 marshal 失败路径（line 6029-6034）缺失。理论上存在 TOCTOU 竞态：success-path 检查通过后、marshal 失败前 shutdownCtx 被取消，UpdateAIPlanResult 可能在已关 DB 上调用，触发 `sql: database is closed` 二次 panic。 | 竞态窗口极小（marshal 是微秒级同步操作），实际触发概率低。但与 v5.23 P2-NEW-2 的「与其他 3 处路径一致」目标不符——4 处路径中仅 marshal 失败路径缺检查，P2-NEW-2 修复后变为「3 处有检查 + 1 处无检查」的不对称状态。 | 对比 line 6029-6034（无 shutdownCtx 检查）与 line 5978-5981 / 6004-6007 / 6024-6027（有检查）。 | 在 marshal 失败分支内、UpdateAIPlanResult 调用前补充 shutdownCtx 检查（与 panic 路径 line 5978-5981 模式一致）。 | `cd e:\Qin\ai\new_docket_cut && go test -tags test ./internal/api/ -run TestRunAIPlanGeneration -v` |

### 3.4 已验证正确的重点关注项

按任务要求逐项验证：

| 关注点 | 验证结论 | 依据 |
|--------|----------|------|
| P2-NEW-1 COUNT 查询 SQL 注入风险 | ✅ 无风险 | `store.go:2184-2188` 使用 `?` 参数化占位符，参数为 `fmt.Sprintf("-%d days", keepDays)`，`keepDays` 为 int 类型，`%d` 仅产生数字字符串。与原 DELETE 查询（line 2166）参数化方式一致。 |
| P2-NEW-1 COUNT 查询失败处理 | ✅ 正确 | `store.go:2188-2192`：`qerr == nil && remaining > 0` 才打 WARN；`else if qerr != nil` 打「failed to query remaining」日志；`remaining == 0` 静默不打 WARN。三分支覆盖完整，qerr != nil 不会误打「remaining records will be cleaned next run」。 |
| P2-NEW-2 panic 路径 shutdownCtx 检查顺序 | ✅ 正确 | `api.go:5973-5993`：`recover()` → log panic → `shutdownCtx.Err() != nil` 检查（line 5978）→ 构造 panicMsg + 截断 → `UpdateAIPlanResult` + 错误日志（line 5990-5992）。shutdownCtx 检查在 UpdateAIPlanResult 之前，顺序与 LLM 错误路径（line 6004-6007）一致。 |
| SEC-22-1 `//go:build test` 是否导致非测试构建缺少方法定义 | ✅ 无影响 | (1) `go.mod` 声明 `go 1.26.3`，支持 `//go:build` 语法（Go 1.17+ 引入）。(2) Grep 全仓库 `DBExecForTest\|DBQueryRowForTest` 仅命中 `store_test_helpers.go`（定义）、`store.go:2200`（注释）、`ai_plan_cleanup_test.go`（测试调用）及若干 `.md` 文档，**无生产代码调用**。(3) 非 `-tags test` 构建时方法不编译进二进制，符合 SEC-22-1 设计目标。 |
| PERF-TEST-1 multi-row INSERT 占位符 off-by-one | ✅ 无 off-by-one | `ai_plan_cleanup_test.go:325-326`：`strings.Repeat("(?,?,?,?,'2020-01-01 00:00:00'),", rows)` 后 `placeholders[:len(placeholders)-1]` 去尾逗号。rows=1 → 1 组占位符 + 4 args；rows=1000 → 1000 组 + 4000 args。占位符数与 args 数恒等（rows*4）。4000 < SQLite 32766 参数上限。 |
| P2-TC-22-1 的 484 字符构造 | ✅ 构造正确 | `ai_plan_async_test.go:352`：`boundaryMsg := strings.Repeat("B", 484)`。`"internal panic: "` = 16 字符，16 + 484 = 500。`len(panicMsg) > 500` 为 false（500 不大于 500），不截断。断言 `len(plan.LastError) != 500` 通过。**注**：line 403/412/414 的注释/错误消息文本误写为 485/prefix 15，见 P2-CORR-1。 |
| P2-TC-22-2 的 119s 推进验证 deadline=120000 | ✅ 正确 | `EditorPage.tsx:1153`：`const deadline = Date.now() + 120000`；line 1155：`while (Date.now() < deadline)`。测试 `EditorPage.test.tsx:802-817`：`startNow = 2026-07-21T00:00:00Z`，click 时 `Date.now()=startNow`，deadline=`startNow+120000`。推进 60s+59s=119s → `Date.now()=startNow+119000 < deadline` → 不超时（断言 `queryByText(/超时/).toBeNull()` 通过）。再推进 2s=121s → `Date.now()=startNow+121000 >= deadline` → 超时（断言 `getByText(/超时/)` 通过）。119<120<121 正确夹逼 deadline。 |

### 3.5 正确性维度 7 项 checklist

| checklist 项 | 结论 | 备注 |
|--------------|------|------|
| 错误处理一致性 | ⚠️ 见 P2-CORR-2 | marshal 失败路径缺 shutdownCtx 检查（既有问题） |
| 孤儿状态 | ✅ | P2-NEW-2 panic 路径已补 UpdateAIPlanResult 错误日志，避免 DB 写入失败被静默吞掉 |
| 竞态 | ✅ | shutdownCtx 检查覆盖 panic/LLM 错误/成功 3 路径；marshal 路径见 P2-CORR-2 |
| 边界条件 | ✅ | P2-NEW-1 修复 10000 边界；P2-TC-22-1 验证 500 边界；P2-TC-22-2 验证 120000 边界 |
| 跨平台 | N/A | 本批次无路径处理改动 |
| 资源泄漏 | ✅ | seedFailedAIPlansForTest BEGIN/COMMIT/ROLLBACK 事务包裹正确（line 316/335/339） |
| panic 兜底 | ✅ | P2-NEW-2 强化 panic 路径错误处理，与既有 defer recover() 模式一致 |

---

## §4 文件路径

### 4.1 已审核文件（绝对路径）

- `e:\Qin\ai\new_docket_cut\internal\store\store.go`（行 2150-2198, 2200-2202）
- `e:\Qin\ai\new_docket_cut\internal\api\api.go`（行 5940-6039）
- `e:\Qin\ai\new_docket_cut\internal\store\store_test_helpers.go`（全文 1-23）
- `e:\Qin\ai\new_docket_cut\internal\api\ai_plan_cleanup_test.go`（全文 1-340）
- `e:\Qin\ai\new_docket_cut\internal\api\ai_plan_async_test.go`（行 300-416）
- `e:\Qin\ai\new_docket_cut\web\src\EditorPage.test.tsx`（行 775-825）
- `e:\Qin\ai\new_docket_cut\docs\perf\abortcontroller-cpu-benchmark.md`（行 55-72）
- `e:\Qin\ai\new_docket_cut\web\vite.config.ts`（全文 1-17）
- `e:\Qin\ai\new_docket_cut\AGENTS.md`（行 145-161）

### 4.2 参考文件

- `e:\Qin\ai\new_docket_cut\docs\superpowers\audit-checklist.md`（方法论）
- `e:\Qin\ai\new_docket_cut\go.mod`（Go 版本 1.26.3，支持 `//go:build`）
- `e:\Qin\ai\new_docket_cut\web\src\EditorPage.tsx`（行 1151-1157，deadline 逻辑验证）

### 4.3 报告输出路径

- `e:\Qin\ai\new_docket_cut\docs\review-v5.23-adversarial-correctness.md`

---

## §5 验证命令

### 5.1 Go 测试（需 `-tags test` 激活 SEC-22-1 build tag）

```bash
cd e:\Qin\ai\new_docket_cut
go test -tags test ./internal/store/ -run TestCleanupOldAIPlans -v
go test -tags test ./internal/api/ -run TestCleanupAIPlansEndpoint -v
go test -tags test ./internal/api/ -run TestCleanupOldAIPlansExact10000Boundary -v
go test -tags test ./internal/api/ -run TestPanicPathLastErrorTruncation -v
go test -tags test ./internal/api/ -run TestPanicPathLastErrorTruncationBoundary500 -v
go test -tags test ./... -short
```

### 5.2 前端测试

```bash
cd e:\Qin\ai\new_docket_cut\web
npx vitest run src/EditorPage.test.tsx
```

### 5.3 编译完整性验证（SEC-22-1）

```bash
cd e:\Qin\ai\new_docket_cut
go build ./...                    # 生产构建：store_test_helpers.go 应被排除
go vet ./...                      # 静态检查
go test -tags test ./... -short   # 测试构建：store_test_helpers.go 应被包含
```

### 5.4 P2-CORR-1 修复后验证

```bash
cd e:\Qin\ai\new_docket_cut
go test -tags test ./internal/api/ -run TestPanicPathLastErrorTruncationBoundary500 -v
# 期望：PASS，且注释/错误消息文本与 line 348/351/352 一致（16 字符 / 484 'B'）
```

---

## §6 v5.24 待办

| ID | 优先级 | 内容 | 来源 |
|----|--------|------|------|
| TODO-v5.24-1 | P2 | 修复 `ai_plan_async_test.go:403, 412, 414` 的注释和 Fatalf 错误消息文本：`485 'B'` → `484 'B'`，`prefix 15 + message 485` → `prefix 16 + message 484`。测试逻辑无需改动。 | P2-CORR-1 |
| TODO-v5.24-2 | P2（既有问题） | 在 `api.go:6029-6034` marshal 失败分支内、UpdateAIPlanResult 调用前补充 shutdownCtx 检查，与 panic 路径（line 5978-5981）/ LLM 错误路径（line 6004-6007）/ 成功路径（line 6024-6027）一致。补回归测试：mock json.Marshal 失败 + shutdownCtx 已取消，断言不调用 UpdateAIPlanResult。 | P2-CORR-2 |
| TODO-v5.24-3 | 建议 | 顺带修复 `ai_plan_async_test.go:324, 332` 既有测试的注释错误：`prefix(15)` → `prefix(16)`（`"internal panic: "` 实际 16 字符，v5.23 line 348 已明确纠正，但旧测试注释未同步）。 | P2-CORR-1 顺带 |

---

## §7 审核结论

| 维度 | P0 | P1 | P2 | 状态 |
|------|----|----|----|----|
| 正确性 | 0 | 0 | 2（1 项 v5.23 新增注释不一致 + 1 项既有 marshal 路径不对称） | ✅ 可 tag v5.23 |

**结论**：v5.23 的 9 项改动在正确性维度无 P0/P1 阻塞问题。P2-NEW-1（COUNT 边界修复）、P2-NEW-2（panic 路径错误日志统一）、SEC-22-1（build tag 隔离测试辅助方法）、PERF-TEST-1（multi-row INSERT 优化）、P2-TC-22-1（500 字符边界测试）、P2-TC-22-2（119s 反向断言）、PERF-5-DOC-1（文档对齐）、V5.22-FLAKY-1（vitest 单 fork）均实施正确，逻辑/边界/并发/资源/数据一致性 5 子维度无回归。

2 项 P2 均为非阻塞建议：P2-CORR-1 是测试注释文本与代码不一致（测试实际通过），P2-CORR-2 是 v5.23 之前已存在的 marshal 路径 shutdownCtx 检查缺失（v5.23 P2-NEW-2 修复后该不对称更显眼，建议顺势补齐）。两项均可 defer 到 v5.24。

**可 tag v5.23**。

---

审核人：codex-engineering-workflows code-review-bugfix
审核时间：2026-07-21
