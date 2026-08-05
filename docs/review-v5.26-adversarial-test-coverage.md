# v5.26 测试覆盖维度对抗审核报告

- **报告版本**：V1
- **审核范围**：v5.26 本轮改动 4 个文件（v5.25 4 项 defer 收尾：TC-1/TC-2/TC-5/TC-7 + P2-CORR-v5.25-1 行扫描修复 + selftest.sh 健壮性修复）
- **审核维度**：测试覆盖（Test Coverage）
- **审核方法**：codex-engineering-workflows `code-review-bugfix` 工作流 + `code-review-and-quality` 专项 + `docs/superpowers/audit-checklist.md` §2.4 测试覆盖维度 checklist
- **基线**：`docs/review-v5.25-adversarial-test-coverage.md`（0 P0 / 0 P1 / 8 P2：4 已修复 + 4 defer v5.26）
- **审核人**：codex-engineering-workflows code-review-bugfix
- **审核时间**：2026-07-22

---

## §1 审核范围

### 1.1 本轮改动文件清单（4 个）

| # | 文件 | 改动类型 | 测试覆盖审核点 |
|---|------|---------|---------------|
| 1 | `internal/api/ai_plan_async_test.go` | 新增 `TestPanicPathLogTruncation`（行 1032-1156，TC-1 log 路径截断集成测试）+ `TestMarshalFailureLastErrorTruncation` 末尾追加 TC-2 单元断言（行 1008-1029）+ 3 个测试注释追加 P2-V25-TC-7 覆盖矩阵说明 | TC-1 是否真正覆盖 log.Printf 路径；TC-2 双重策略合理性；断言强度；log 全局状态隔离 |
| 2 | `internal/api/ai_plan_shutdown_test.go` | P2-CORR-v5.25-1：`TestShutdownCtxCheckAllFourPaths` 计数逻辑从 `strings.Count` 改为行扫描 + 跳过注释行（行 446-465）+ TC-7 跨测试覆盖矩阵注释（行 406-412） | 行扫描边界覆盖（空行/纯注释/行内注释/多行注释块）；`UpdateAIPlanResult` 计数未同步修复 |
| 3 | `scripts/verify_no_test_helpers_selftest.sh` | `tail` → `sed` 精确匹配（行 62）+ `cleanup()` cp 错误检测 + rm 移入 cp 成功分支（行 37-48）+ 步骤 1 备份 cp 错误检测（行 54） | sed 边界覆盖（build tag 位置/多个/无/复杂形式）；cleanup cp 错误处理覆盖所有错误路径；步骤 1 备份失败时 cleanup 调用安全性 |
| 4 | `web/src/EditorPage.test.tsx` | 新增 TC-5 测试（行 668-699）：验证 AI 计划生成失败时 setLastError 文案显式含「失败」+「重试」两个关键词 | toContain vs regex 断言强度；mock 设置；测试隔离性；与 sibling 测试重叠 |

### 1.2 非目标

- 勿重新审核 v5.20-v5.25 已闭合的 P0/P1 项
- 勿审核 v5.26 范围外的生产代码变更（本轮无生产代码变更）
- 勿把 v5.25 P2-V25-TC-3（跨版本闭环验证）/ P2-V25-TC-6（Windows 兼容性）当作 v5.26 遗漏项——这两项不在 v5.26 收尾范围

---

## §2 审核方法

1. 读取 `docs/review-v5.25-adversarial-test-coverage.md` 确认 v5.25 基线（0 P0 / 0 P1 / 8 P2）
2. 读取本轮修改的 4 个文件全文 + 关联生产代码（`api.go:5986-6064` runAIPlanGeneration 函数体）
3. 验证 TC-1 是否真正覆盖 log.Printf 路径（`api.go:5992`）而非 DB 路径（`api.go:6001`）
4. 验证 TC-2 双重策略合理性（PlanOutput 字段全为具体类型，无法注入自定义 MarshalJSON）
5. 验证 TC-5 断言强度（toContain vs regex match）
6. 验证 P2-CORR-v5.25-1 行扫描计数边界覆盖（`grep "s\.shutdownCtx\.Err\(\)" api.go` 确认 4 处调用）
7. 验证 selftest.sh sed 修复边界覆盖 + cleanup cp 错误处理覆盖所有错误路径
8. 按 P0（阻塞 tag）/ P1（tag 前必修 + 回归测试）/ P2（快速修复或 defer v5.27）/ N/A 分级

---

## §3 审核结果

### 3.1 P0 问题（阻塞 tag）

无。

### 3.2 P1 问题（tag 前必修，配套回归测试）

| 编号 | 简述 | 文件:行 | 分级建议 |
|------|------|---------|---------|
| P1-V26-TC-1 | `selftest.sh` 步骤 1 备份失败时显式调用 `cleanup`，cleanup 会用部分写入的 BACKUP_FILE 覆写完整的 HELPERS_FILE，导致原始 `store_test_helpers.go` 损坏（清空或部分覆写） | `scripts/verify_no_test_helpers_selftest.sh:54` | tag 前必修（< 5 行） |

### 3.3 P2 问题（快速修复或 defer v5.27）

| 编号 | 简述 | 文件:行 | 分级建议 |
|------|------|---------|---------|
| P2-V26-TC-1 | `TestShutdownCtxCheckAllFourPaths` 的 `UpdateAIPlanResult` 计数仍用 `strings.Count`（行 474），未同步修复为行扫描。当前 api.go 中该函数体含 8 处 `UpdateAIPlanResult`（4 代码 + 4 log.Printf 字符串字面量），`>= 4` 通过；但若未来删除所有代码调用仅保留 log.Printf 字符串，测试假绿 | `internal/api/ai_plan_shutdown_test.go:474` | 快速修复（< 5 行，改为 `strings.Count(funcBody, "s.d.Store.UpdateAIPlanResult(")`） |
| P2-V26-TC-2 | `TestShutdownCtxCheckAllFourPaths` 行扫描未处理多行注释块（`/* ... */`）。当前 api.go 无多行注释块含 `s.shutdownCtx.Err()` 字面量，但未来添加可能引入假阳性计数 | `internal/api/ai_plan_shutdown_test.go:457-465` | defer v5.27（增加多行注释块状态机，或在注释中说明限制） |
| P2-V26-TC-3 | `TestPanicPathLogTruncation` 修改全局 `log` 包状态（`log.SetOutput` + `log.SetFlags`），未调 `t.Parallel()`。当前串行运行安全，但若未来改为并行会污染其他测试的 log 输出 | `internal/api/ai_plan_async_test.go:1070-1078` | defer v5.27（注释说明不并行运行的原因，或改用临时 logger） |
| P2-V26-TC-4 | `selftest.sh` 的 sed 模式 `^\/\/go:build test$` 精确匹配整行，不匹配复杂 build tag（如 `//go:build test && !production`）或带尾空格的行。当前 store_test_helpers.go 只有简单 build tag，但未来变复杂时 sed 不会删除，selftest 步骤 3 会失败（期望 exit 1 但实际 exit 0） | `scripts/verify_no_test_helpers_selftest.sh:62` | defer v5.27（改为 `^\/\/go:build test` 前缀匹配，或用 grep -v） |
| P2-V26-TC-5 | TC-5 未测试 `last_error` 为空时的「未知错误」分支（`status.last_error \|\| "未知错误"`）。本测试专注「失败」+「重试」关键词，last_error 空分支由 sibling 测试覆盖（但 sibling 测试也用 "LLM timeout"，未测试空分支） | `web/src/EditorPage.test.tsx:681` | defer v5.27（补充子测试 mockGetAIPlanLightweightStatus 返回 `{ status: "failed", last_error: "" }`） |
| P2-V26-TC-6 | `TestMarshalFailureLastErrorTruncation` 的 TC-2 单元断言与集成断言耦合在同一函数，若集成部分失败（`t.Fatalf` 退出），单元部分不会执行 | `internal/api/ai_plan_async_test.go:1008-1029` | N/A（可接受现状，共享 mock 构造代码减少重复；未来重构可拆分为 `t.Run` 子测试） |
| P2-V26-TC-7 | `TestPanicPathLogTruncation` 断言 2（log 含 "...(truncated)"）与断言 5（r 部分以 "...(truncated)" 结尾）部分重复，断言 2 是断言 5 的弱形式，冗余 | `internal/api/ai_plan_async_test.go:1115-1118` | N/A（可接受现状，冗余断言不影响正确性） |

**合计**：0 P0 / 1 P1 / 7 P2

---

## §4 详细审核记录

### §4.1 TC-1：TestPanicPathLogTruncation（v5.25 P2-V25-TC-1 闭环）

**测试位置**：`internal/api/ai_plan_async_test.go:1032-1156` `TestPanicPathLogTruncation`

**审核结论**：✅ 达标，闭环 v5.25 P2-V25-TC-1

**逐项核查**：

1. **是否真正覆盖 log.Printf 路径（而非 DB 路径）**：✅ 是。
   - `api.go:5992`：`log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, truncateForLog(rStr, 500))` —— log 路径
   - `api.go:6001`：`panicMsg := truncateForLog("internal panic: "+rStr, 500)` —— DB 路径（写入 plan.LastError）
   - 本测试用 `log.SetOutput(&logBuf)` 捕获 log 输出，验证 logBuf 中 r 部分被截断 ✅
   - 与 `TestPanicPathLastErrorTruncationBranch`（DB 路径）明确区分 ✅
   - 防回归：若有人删除 `api.go:5992` 的 `truncateForLog` 调用改回 `rStr`，log 含 600 个 X 而非 500 + 后缀，断言 4（X 计数 ≤ 500）失败 ✅

2. **5 个核心断言强度**：✅ 强。
   - 断言 1（行 1112-1114）：log 含 "runAIPlanGeneration panic planID=" —— 验证 panic 路径 log.Printf 被触发 ✅
   - 断言 2（行 1116-1118）：log 含 "...(truncated)" —— 验证截断后缀存在 ✅
   - 断言 3（行 1120-1142）：r 部分（": " 之后到行尾）≤ 514 字符 —— 验证截断后长度上限 ✅
   - 断言 4（行 1144-1147）：r 部分中 "X" 计数 ≤ 500 —— 验证截断确实发生（不是 600）✅
   - 断言 5（行 1149-1155）：r 部分以 "...(truncated)" 结尾 —— 验证后缀位置正确 ✅

3. **r 部分提取逻辑是否脆弱**：⚠️ 中等风险。
   - 用 `strings.Index(panicLine, ": ")` 提取 r 部分
   - log.Printf 格式串是 `"runAIPlanGeneration panic planID=%d: %s"`，第一个 `:` 出现在 `planID=N` 之后
   - 提取逻辑 `panicLine[colonIdx+2:]` 正确 ✅
   - **脆弱性**：若格式串改为 `"runAIPlanGeneration panic: planID=%d msg=%s"`，第一个 `:` 在 `panic` 之后，提取逻辑会失效
   - **影响**：低——格式串变化会先被断言 1 捕获（"runAIPlanGeneration panic planID=" 不匹配）

4. **log 全局状态隔离性**：⚠️ P2-V26-TC-3。
   - `log.SetOutput(&logBuf)` + `log.SetFlags(0)` 修改全局 `log` 包状态
   - `t.Cleanup` 恢复 `origOut` + `origFlags` ✅
   - 当前测试未调 `t.Parallel()`，Go test 默认串行运行同包测试，实际风险低
   - **风险**：若未来改为并行，会污染其他测试的 log 输出
   - `TestPanicPathUpdateAIPlanResultErrorLogged`（行 746-755）使用相同模式，串行运行下 `t.Cleanup` 可保证隔离

5. **与既有测试的覆盖矩阵**：✅ 互补。
   - `TestPanicPathLastErrorTruncation`（行 282）：panic 路径 DB last_error 截断
   - `TestPanicPathLastErrorTruncationBranch`（行 841）：panic 路径 DB last_error 截断分支边界
   - `TestPanicPathLogTruncation`（行 1048）：panic 路径 log.Printf 输出截断 ← **v5.26 新增**
   - `TestMarshalFailureLastErrorTruncation`（行 937）：marshal 路径 DB last_error 截断 + 单元
   - `TestShutdownCtxCheckAllFourPaths`（行 415）：4 路径 shutdownCtx 计数
   - 4 个测试互补覆盖 3 个维度（截断 / shutdownCtx / log）✅

**关键结论**：v5.25 P2-V25-TC-1 登记的「log 路径截断分支无集成测试」缺口已闭环 ✅

---

### §4.2 TC-2：TestMarshalFailureLastErrorTruncation 单元断言（v5.25 P2-V25-TC-2 闭环）

**测试位置**：`internal/api/ai_plan_async_test.go:1008-1029`（`TestMarshalFailureLastErrorTruncation` 末尾追加）

**审核结论**：✅ 达标，闭环 v5.25 P2-V25-TC-2（双重策略合理）

**逐项核查**：

1. **「集成 + 单元」双重策略是否合理**：✅ 合理。
   - **集成部分**（行 937-1006）：NaN 触发 json.Marshal 失败，验证 status='failed' + 前缀 + NaN + ≤ 514
   - **单元部分**（行 1008-1029）：直接调用 `truncateForLog("marshal plan output: "+longMerrStr, 500)` 构造 600 字符 merr，验证截断分支被触发
   - **PlanOutput 字段全为具体类型**：`Version string` / `Items []PlanItem`，PlanItem 字段 `Action string` / `AtSec float64` / `ClipIndex int` —— 无法注入自定义 MarshalJSON 返回 600 字符 error
   - **NaN 是触发 marshal 失败的最简单方式**，但产生的 merr 固定为 ~35 字符（"json: unsupported value: NaN"）
   - 双重策略弥补覆盖盲区：集成验证路径连通，单元验证截断分支 ✅

2. **3 个核心断言强度**：✅ 强。
   - 断言 5（行 1019-1021）：截断后长度 ≤ 514（500 截断 + 14 后缀）✅
   - 断言 6（行 1023-1025）：以 "...(truncated)" 后缀结尾（截断分支被触发）✅
   - 断言 7（行 1027-1029）：X 计数 ≤ 500（截断确实发生，不是 600）✅

3. **单元断言与集成断言的耦合性**：⚠️ P2-V26-TC-6。
   - 单元断言在集成测试函数末尾追加，非独立测试函数
   - 若集成部分失败（`t.Fatalf` 退出），单元部分不会执行
   - **影响**：低——集成部分稳定（NaN 必触发 marshal 失败），单元部分几乎必执行
   - **设计合理性**：共享 mock 构造代码，减少重复

4. **与 TestTruncateForLogHelper 的重叠**：⚠️ 可接受。
   - `TestTruncateForLogHelper`（行 804-827）的 `{"maxLen+1 截断", strings.Repeat("A", 501), 500, ...}` 用例覆盖相同截断分支
   - 本测试的单元断言与该用例重叠
   - **设计合理性**：本测试在 marshal 失败上下文中验证截断，有文档价值

**关键结论**：v5.25 P2-V25-TC-2 登记的「NaN merr 太短，500 截断分支不触发」缺口已闭环 ✅

---

### §4.3 TC-5：EditorPage failed 文案关键词断言（v5.25 P2-V25-TC-5 闭环）

**测试位置**：`web/src/EditorPage.test.tsx:668-699`

**审核结论**：✅ 达标，闭环 v5.25 P2-V25-TC-5（前端测试数量达 2）

**逐项核查**：

1. **断言强度：toContain vs regex match**：✅ toContain 合适。
   - `expect(errorEl.textContent).toContain("失败")` ✅
   - `expect(errorEl.textContent).toContain("重试")` ✅
   - toContain 是子串匹配，对中文文案合适（不需要 regex 转义）
   - **覆盖场景**：若未来有人把 setLastError 文案里的「，可重试」后缀误删（例如改为 `"AI 计划生成失败：${last_error}"`），toContain("重试") 失败 ✅
   - **未覆盖场景**：不验证顺序（「失败」在「重试」之前）——若文案改为「可重试：AI 计划生成失败」，测试仍通过
   - **评估**：顺序对用户理解影响小，regex 验证顺序会降低可读性，toContain 是合理选择 ✅

2. **mock 设置**：✅ 正确。
   - `mockGetAIPlanLightweightStatus.mockResolvedValue({ status: "failed", last_error: "LLM timeout" })` ✅
   - 与 sibling 测试（行 640-666）相同的 mock 设置 ✅
   - `mockListClips.mockReset()` + `mockGenerateAIPlan.mockReset()` + `mockGetAIPlanLightweightStatus.mockReset()` ✅

3. **测试隔离性**：✅ 良好。
   - 位于 `describe` 块内（行 446 `beforeEach(resetMocks)` + 行 563 `afterEach(vi.useRealTimers)`）
   - `vi.useFakeTimers()` + `vi.advanceTimersByTimeAsync(2000)` 推进轮询
   - `vi.useRealTimers()` 恢复 + `afterEach` 双保险 ✅
   - mockReset + beforeEach resetMocks 保证测试间状态隔离 ✅

4. **与 sibling 测试的重叠**：⚠️ 可接受。
   - sibling 测试（行 640-666）用 regex `/AI 计划生成失败：LLM timeout/` 匹配
   - 本测试用 toContain「失败」+「重试」
   - **重叠**：两者都验证「失败」关键词
   - **差异**：本测试额外验证「重试」关键词，专注文案契约
   - **评估**：测试重叠但断言维度不同，可接受 ✅

5. **边界条件覆盖**：⚠️ P2-V26-TC-5。
   - 未测试 `last_error` 为空时的「未知错误」分支（`status.last_error || "未知错误"`）
   - **影响**：低——本测试专注「失败」+「重试」关键词，last_error 空分支超出 TC-5 范围
   - **修复建议**：可补充子测试 mockGetAIPlanLightweightStatus 返回 `{ status: "failed", last_error: "" }`，验证文案含「未知错误」

**关键结论**：v5.25 P2-V25-TC-5 登记的「前端新增测试数量 1 < 期望阈值 2」缺口已闭环 ✅

---

### §4.4 P2-CORR-v5.25-1：行扫描 + 跳过注释行

**测试位置**：`internal/api/ai_plan_shutdown_test.go:446-465`（`TestShutdownCtxCheckAllFourPaths` 计数逻辑）

**审核结论**：部分达标，存在 P2-V26-TC-1 / P2-V26-TC-2

**逐项核查**：

1. **行扫描边界覆盖**：

   | 边界情况 | 处理方式 | 评估 |
   |---------|---------|------|
   | 纯注释行（`// 防御：检查 s.shutdownCtx.Err()`）| TrimSpace 后 HasPrefix "//" → 跳过 | ✅ 正确 |
   | 空行 | TrimSpace 后为空，不含 "//" → 不跳过，strings.Count 返回 0 | ✅ 正确 |
   | 行内注释（`if s.shutdownCtx.Err() != nil { // 检查 ctx`）| TrimSpace 后是 `if`，不跳过，strings.Count 计入 1 | ✅ 正确（行内注释前的代码应被计数）|
   | 代码行 | 计数 | ✅ 正确 |
   | 多行注释块（`/* ... */` 含字面量）| ⚠️ 未处理——每行不以 `//` 开头，会被错误计入 | P2-V26-TC-2 |

2. **当前 api.go 实际计数验证**：✅ 正确。
   - `grep "s\.shutdownCtx\.Err\(\)" api.go` 命中 4 行（行 5995/6019/6037/6047），均为代码行 ✅
   - 行扫描计数 = 4，`>= 4` 通过 ✅
   - 每行 `s.shutdownCtx.Err()` 出现 1 次，strings.Count 返回 1，总计 4 ✅

3. **`>= 4` vs `== 4` 的权衡**（v5.25 P2-V25-TC-4 闭环）：✅ 已修复。
   - 行 466：`if codeCount < 4`（即 `>= 4` 通过）✅
   - 注释清晰说明「至少 4 处，新增路径应同步添加」✅
   - v5.25 P2-V25-TC-4 登记的「计数 == 4 脆弱」已闭环 ✅

4. **`UpdateAIPlanResult` 计数未同步修复**：⚠️ P2-V26-TC-1。
   - 行 474：`updateCount := strings.Count(funcBody, "UpdateAIPlanResult")` 仍用 strings.Count
   - 当前 api.go 中 runAIPlanGeneration 函数体含 8 处 `UpdateAIPlanResult`：
     - 4 处代码调用：行 6005/6030/6055/6061 ✅
     - 4 处 log.Printf 字符串字面量：行 6006/6031/6056/6062 ⚠️
   - `strings.Count` 返回 8，`>= 4` 通过 ✅
   - **风险**：若未来删除所有 4 处代码调用仅保留 log.Printf 字符串字面量，`strings.Count` 仍返回 4，测试假绿
   - **修复建议**：改为 `strings.Count(funcBody, "s.d.Store.UpdateAIPlanResult(")` 精确匹配代码调用形式，排除 log.Printf 字符串字面量

5. **测试隔离性**：⚠️ 低风险。
   - `os.ReadFile(filepath.Join(".", "api.go"))` 依赖当前工作目录
   - Go test 默认在工作目录 = 包目录运行（`internal/api/`），`./api.go` 能找到 ✅
   - 若用 `go test -C /other/path`，会失败
   - **影响**：低——项目约定在包目录运行 go test

**关键结论**：P2-CORR-v5.25-1 行扫描修复部分达标——注释行跳过正确，但多行注释块未处理（P2-V26-TC-2）+ UpdateAIPlanResult 计数未同步修复（P2-V26-TC-1）

---

### §4.5 P2-V25-TC-7：跨测试覆盖矩阵注释

**测试位置**：`internal/api/ai_plan_async_test.go:273-281` + `930-936` + `1042-1045` + `internal/api/ai_plan_shutdown_test.go:406-412`

**审核结论**：✅ 达标，闭环 v5.25 P2-V25-TC-7

**逐项核查**：

1. **覆盖矩阵是否清晰**：✅ 是。
   - 在 `TestPanicPathLastErrorTruncation` 注释中提供 4×4 矩阵表：

     | 测试 | 路径 | 覆盖点 | 不覆盖 |
     |------|------|--------|--------|
     | TestPanicPathLastErrorTruncation | panic | DB last_error 截断 | log.Printf；shutdownCtx 计数 |
     | TestMarshalFailureLastErrorTruncation | marshal 失败 | DB last_error 截断（集成）+ truncateForLog 单元 | panic 路径；shutdownCtx 计数 |
     | TestShutdownCtxCheckAllFourPaths | 4 路径 | shutdownCtx.Err() 调用计数 | 截断逻辑；DB last_error 内容 |
     | TestPanicPathLogTruncation | panic | log.Printf 输出截断 | DB last_error；shutdownCtx 计数 |

   - 4 个测试互补覆盖 3 个维度（截断 / shutdownCtx / log）✅

2. **矩阵说明是否在所有相关测试中引用**：✅ 是。
   - `TestPanicPathLastErrorTruncation`（行 273-281）：完整矩阵表
   - `TestMarshalFailureLastErrorTruncation`（行 930-936）：引用矩阵第 2 行
   - `TestPanicPathLogTruncation`（行 1042-1045）：引用矩阵第 4 行
   - `TestShutdownCtxCheckAllFourPaths`（行 406-412）：引用矩阵第 3 行

3. **测试重叠是否实际减轻**：⚠️ 文档化减轻。
   - v5.25 P2-V25-TC-7 登记「3 个 marshal 失败测试覆盖相同路径」
   - v5.26 通过矩阵注释明确各测试覆盖点差异，减轻维护成本
   - **未实际合并测试**：3 个 marshal 失败测试仍存在（`TestGenerateAIPlanMarshalFailure` / `TestMarshalFailureWritesFailedStatus` / `TestMarshalFailureLastErrorTruncation`）
   - **评估**：文档化是合理的妥协——合并测试会丢失断言维度，矩阵注释让维护者理解各测试职责

**关键结论**：v5.25 P2-V25-TC-7 登记的「测试重叠加剧」已通过矩阵注释文档化闭环 ✅

---

### §4.6 selftest.sh：sed 精确匹配 + cleanup cp 错误检测

**测试位置**：`scripts/verify_no_test_helpers_selftest.sh:37-48, 54, 62`

**审核结论**：部分达标，存在 P1-V26-TC-1（步骤 1 备份失败时 cleanup 损坏原始文件）+ P2-V26-TC-4（sed 边界覆盖）

#### §4.6.1 sed 精确匹配（行 62）

**逐项核查**：

1. **sed 边界覆盖**：

   | 边界情况 | 处理方式 | 评估 |
   |---------|---------|------|
   | build tag 在文件第一行（当前 store_test_helpers.go:1）| sed `/^\/\/go:build test$/d` 删除该行 | ✅ 正确 |
   | build tag 在文件中间 | sed 精确匹配整行删除 | ✅ 正确 |
   | 多个 build tag（如 `//go:build test && !production`）| sed 模式 `^\/\/go:build test$` 精确匹配 `//go:build test`，不匹配复杂形式 | ⚠️ P2-V26-TC-4 |
   | 无 build tag | sed 不删除任何行，HELPERS_FILE 内容不变，verify 脚本检测到泄漏 exit 1 | ✅ 正确 |
   | build tag 前有空行/版权注释 | sed 精确匹配，不依赖位置 | ✅ 正确（修复 v5.25 tail -n +2 的假设）|
   | 行尾有空格（`//go:build test`）| sed 模式 `^\/\/go:build test$` 不匹配带尾空格的行 | ⚠️ 低风险（gofmt 自动去除）|

2. **与 v5.25 tail -n +2 的对比**：✅ 改善。
   - v5.25 `tail -n +2` 假设第一行是 `//go:build test`，若文件首行是空行或版权注释，tail 误删非目标行
   - v5.26 sed 精确匹配整行，无论该行在文件什么位置都能正确删除 ✅
   - **修复验证**：当前 store_test_helpers.go:1 是 `//go:build test`，sed 正确删除 ✅

3. **sed 跨平台兼容性**：✅ 良好。
   - `sed '/^\/\/go:build test$/d'` 在 GNU sed 和 BSD sed（macOS）都兼容
   - 不用 `-i`（in-place），避免跨平台 `-i ''` vs `-i` 差异 ✅

#### §4.6.2 cleanup cp 错误检测（行 37-48）

**逐项核查**：

1. **cleanup 内 cp 失败处理**：✅ 改善。
   - v5.25：`cp "$BACKUP_FILE" "$HELPERS_FILE"` 在 set -e 下失败即退出，rm 未执行，备份保留
   - v5.26：`if cp ...; then rm; else echo error; fi` 显式检测 cp 失败，保留备份 + 打印诊断信息 ✅
   - **修复场景**：步骤 4 恢复时 cp 失败（如权限问题），v5.26 保留备份供手动恢复 ✅

2. **cleanup 幂等性**：✅ 良好。
   - 多次调用（trap EXIT + 显式调用）：第一次 cp + rm，第二次 `[ -f "$BACKUP_FILE" ]` 为 false 跳过 ✅
   - 注释说明「不递归调用 cleanup 避免无限递归」✅

3. **步骤 1 备份失败时 cleanup 调用安全性**：⚠️ P1-V26-TC-1。
   - 行 54：`cp "$HELPERS_FILE" "$BACKUP_FILE" || { echo ...; cleanup; exit 1; }`
   - **问题**：步骤 1 备份失败时，HELPERS_FILE **尚未被修改**（步骤 2 sed 还未执行），是完整的原始文件
   - cleanup 调用：`if [ -f "$BACKUP_FILE" ]; then cp "$BACKUP_FILE" "$HELPERS_FILE"; ...`
   - **风险场景**：cp 备份失败时（磁盘满/配额限制），BACKUP_FILE 可能被创建为**空文件或部分内容**
     - GNU cp：若目标不存在，先创建空文件再写入；写入失败后保留部分内容
     - `[ -f "$BACKUP_FILE" ]` 为 true（文件存在）
     - `cp "$BACKUP_FILE" "$HELPERS_FILE"` 复制空/部分备份 → 完整原始文件，**cp 成功**（复制空/部分文件本身不失败）
     - rm BACKUP_FILE
     - **HELPERS_FILE 被清空或部分覆写**！
   - **后果**：原始 `store_test_helpers.go` 损坏，需 `git checkout` 恢复
   - **触发条件**：磁盘满 / 配额限制导致 cp 部分写入（开发环境罕见但不可忽视）
   - **v5.25 对比**：v5.25 步骤 1 是 `cp "$HELPERS_FILE" "$BACKUP_FILE"`（无 `||`），set -e 退出时 trap EXIT 也调用 cleanup，行为相同——v5.26 未恶化，但也未修复
   - **v5.26 特有问题**：v5.26 显式 `|| { cleanup; exit 1; }` 调用 cleanup，虽然 trap EXIT 也会调（幂等），但显式调用表明 v5.26 的意图是「备份失败时清理」——然而 cleanup 的设计目的是「恢复 HELPERS_FILE」，在 HELPERS_FILE 尚未被修改时调用 cleanup 是多余的且有害

   **修复建议**（< 5 行）：

   ```bash
   cp "$HELPERS_FILE" "$BACKUP_FILE" || { echo "cp failed: cannot create backup of $HELPERS_FILE"; rm -f "$BACKUP_FILE"; exit 1; }
   ```

   - `rm -f "$BACKUP_FILE"` 删除部分写入的备份
   - `exit 1` 退出
   - trap EXIT 调 cleanup，`[ -f "$BACKUP_FILE" ]` 为 false（已 rm），跳过
   - HELPERS_FILE 保持原始完整 ✅

#### §4.6.3 步骤 1 备份 cp 错误检测（行 54）

**逐项核查**：

1. **v5.26 新增 cp 错误检测**：✅ 改善（但修复不完整）。
   - v5.25：`cp "$HELPERS_FILE" "$BACKUP_FILE"` 在 set -e 下失败即退出，无诊断信息
   - v5.26：`|| { echo "cp failed: cannot create backup of $HELPERS_FILE"; cleanup; exit 1; }` 显式检测 + 诊断信息 ✅
   - **不完整**：cleanup 调用有害（见 P1-V26-TC-1）

---

### §4.7 v5.25 P2 闭环情况汇总

| v5.25 P2 编号 | v5.26 处理 | 状态 |
|---------------|-----------|------|
| P2-V25-TC-1（log 截断分支无集成测试）| v5.26 `TestPanicPathLogTruncation` 用 log.SetOutput 捕获 log.Printf 输出，验证 r 截断 | ✅ 闭环 |
| P2-V25-TC-2（marshal 长截断未真实触发）| v5.26 TC-2 单元断言直接调用 truncateForLog 构造 600 字符 merr，验证截断分支 | ✅ 闭环（双重策略）|
| P2-V25-TC-3（跨版本闭环验证未执行）| 不在 v5.26 收尾范围 | ❌ 未处理（defer v5.27+）|
| P2-V25-TC-4（计数 == 4 脆弱）| v5.26 已改为 `codeCount < 4`（即 `>= 4`）+ 注释 | ✅ 闭环 |
| P2-V25-TC-5（前端测试数量 1 < 2）| v5.26 TC-5 新增前端测试，数量达 2 | ✅ 闭环 |
| P2-V25-TC-6（Windows 原生兼容性）| 不在 v5.26 收尾范围 | ❌ 未处理（defer v5.27+）|
| P2-V25-TC-7（测试重叠加剧）| v5.26 覆盖矩阵注释文档化各测试覆盖点差异 | ✅ 闭环（文档化）|
| P2-V25-TC-8（断言 d 较弱 `> 500`）| v5.26 已改为 `> 484`（`strings.Count(plan.LastError, "C") > 484`）| ✅ 闭环 |

**闭环率**：6/8 闭环（75%），2/8 未处理（P2-V25-TC-3 / P2-V25-TC-6 不在 v5.26 范围）

---

## §5 与 v5.25 基线对比

| 维度 | v5.25 基线 | v5.26 实际 | 变化 |
|------|-----------|-----------|------|
| P0 | 0 | 0 | 持平 ✅ |
| P1 | 0 | 1（P1-V26-TC-1 selftest.sh 备份失败损坏原始文件）| 恶化 ⚠️ |
| P2 | 8（4 已修复 + 4 defer v5.26）| 7（5 defer v5.27 + 2 N/A）| 改善 ✅ |
| log 截断覆盖 | P2-V25-TC-1 log 路径无集成测试 | `TestPanicPathLogTruncation` 闭环 ✅ | 改善 |
| marshal 长截断 | P2-V25-TC-2 NaN merr 太短不触发截断 | TC-2 单元断言闭环 ✅ | 改善 |
| 前端测试数量 | P2-V25-TC-5 数量 1 < 2 | TC-5 新增，数量达 2 ✅ | 改善 |
| 测试重叠 | P2-V25-TC-7 3 个 marshal 测试重叠 | 覆盖矩阵注释文档化 ✅ | 改善 |
| 计数断言脆弱性 | P2-V25-TC-4 `== 4` 脆弱 | `>= 4` + 注释 ✅ | 改善 |
| 断言强度 | P2-V25-TC-8 `> 500` 较弱 | `> 484` ✅ | 改善 |
| 脚本健壮性 | tail -n +2 假设首行 + cleanup cp 静默失败 | sed 精确匹配 + cp 错误检测 ✅ | 部分改善（P1-V26-TC-1 新增风险）|

---

## §6 结论

### 6.1 总体评价

v5.26 测试覆盖维度审核**部分通过**，**0 P0 + 1 P1 + 7 P2**，P1 需 tag 前修复。

**亮点**：

- `TestPanicPathLogTruncation`（TC-1）真正覆盖 log.Printf 路径，5 个强断言（prefix + suffix + 长度 + 字符计数 + 后缀位置），闭环 v5.25 P2-V25-TC-1 ✅
- TC-2「集成 + 单元」双重策略合理——PlanOutput 字段全为具体类型无法注入自定义 MarshalJSON，单元断言直接调用 truncateForLog 构造 600 字符 merr 验证截断分支 ✅
- TC-5 toContain 断言强度合适——对中文文案无需 regex，显式断言「失败」+「重试」两个关键词，守住文案契约 ✅
- P2-CORR-v5.25-1 行扫描 + 跳过注释行修复 v5.25 strings.Count 的脆弱性，正确处理纯注释行/空行/行内注释/代码行 ✅
- P2-V25-TC-7 覆盖矩阵注释清晰，4×4 矩阵表明确各测试覆盖点差异，减轻测试重叠维护成本 ✅
- v5.25 8 项 P2 中 6 项闭环（TC-1/TC-2/TC-4/TC-5/TC-7/TC-8），闭环率 75% ✅
- sed 精确匹配修复 v5.25 tail -n +2 的位置假设，跨平台兼容 ✅

**主要缺口**：

- `selftest.sh` 步骤 1 备份失败时显式调用 cleanup，cleanup 会用部分写入的 BACKUP_FILE 覆写完整的 HELPERS_FILE，导致原始文件损坏（P1-V26-TC-1）
- `TestShutdownCtxCheckAllFourPaths` 的 `UpdateAIPlanResult` 计数仍用 strings.Count，未同步修复为行扫描/精确匹配（P2-V26-TC-1）
- `TestShutdownCtxCheckAllFourPaths` 行扫描未处理多行注释块（P2-V26-TC-2）
- `TestPanicPathLogTruncation` 修改全局 log 包状态，未注释说明不并行运行的原因（P2-V26-TC-3）
- `selftest.sh` sed 模式不匹配复杂 build tag（P2-V26-TC-4）
- TC-5 未测试 last_error 为空时的「未知错误」分支（P2-V26-TC-5）

### 6.2 改进建议优先级

| 优先级 | 编号 | 建议 | 工作量 |
|--------|------|------|--------|
| **P1（tag 前必修）**| P1-V26-TC-1 | `selftest.sh:54` 步骤 1 备份失败时不调 cleanup，改为 `rm -f "$BACKUP_FILE"; exit 1` | < 5 行 |
| 高 | P2-V26-TC-1 | `TestShutdownCtxCheckAllFourPaths:474` 改为 `strings.Count(funcBody, "s.d.Store.UpdateAIPlanResult(")` | < 5 行 |
| 中 | P2-V26-TC-3 | `TestPanicPathLogTruncation` 注释说明不并行运行的原因 | < 3 行文档 |
| 中 | P2-V26-TC-4 | `selftest.sh:62` sed 模式改为 `^\/\/go:build test` 前缀匹配 | < 3 行 |
| 低 | P2-V26-TC-2 | `TestShutdownCtxCheckAllFourPaths` 增加多行注释块状态机，或在注释中说明限制 | defer v5.27 |
| 低 | P2-V26-TC-5 | TC-5 补充子测试 mockGetAIPlanLightweightStatus 返回 `{ status: "failed", last_error: "" }` | defer v5.27 |
| N/A | P2-V26-TC-6 | TC-2 单元断言与集成断言耦合——可接受现状 | N/A |
| N/A | P2-V26-TC-7 | TC-1 断言 2 冗余——可接受现状 | N/A |

### 6.3 风险评估

- **发布风险**：低。P1-V26-TC-1 触发条件罕见（磁盘满 + cp 部分写入），后果可恢复（git checkout），但建议 tag 前修复（< 5 行）。
- **回归风险**：低。v5.26 新增测试均有强断言，TC-1 闭环 log 截断分支回归保护，TC-2 闭环 marshal 长截断分支回归保护。
- **flaky 风险**：低。TC-5 使用 fake timers + afterEach 双保险，无真实时间依赖；TC-1/TC-2 轮询超时 5s 留足容错。
- **维护风险**：中。覆盖矩阵注释减轻测试重叠维护成本；行扫描脆弱性（P2-V26-TC-1/TC-2）在未来重构时显现。

### 6.4 建议闭环计划

- **v5.26 tag 前**（建议就地修复 < 10 行）：
  - P1-V26-TC-1：`selftest.sh:54` 改为 `cp "$HELPERS_FILE" "$BACKUP_FILE" || { echo ...; rm -f "$BACKUP_FILE"; exit 1; }`（< 5 行）
  - P2-V26-TC-1：`ai_plan_shutdown_test.go:474` 改为 `strings.Count(funcBody, "s.d.Store.UpdateAIPlanResult(")`（< 5 行）
- **v5.27**：
  - P2-V26-TC-2：行扫描多行注释块处理
  - P2-V26-TC-3：log 全局状态注释说明
  - P2-V26-TC-4：sed 模式前缀匹配
  - P2-V26-TC-5：TC-5 last_error 空分支子测试
  - P2-V25-TC-3：跨版本闭环验证（v5.25 遗留）
  - P2-V25-TC-6：Windows 原生兼容性文档（v5.25 遗留）

---

**审核人**：codex-engineering-workflows code-review-bugfix
**审核时间**：2026-07-22
