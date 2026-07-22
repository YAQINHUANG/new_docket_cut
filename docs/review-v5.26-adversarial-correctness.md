# v5.26 正确性维度对抗审核报告

- **版本**：v5.26
- **基线**：v5.25（正确性维度 0 P0 / 1 P1 已修复 / 2 P2 defer v5.26）
- **审核时间**：2026-07-22
- **审核维度**：正确性（边界条件 / 并发竞态 / 资源泄漏 / 错误处理路径覆盖 / TOCTOU / 幂等性 / 状态一致性）
- **审核方法论**：`docs/superpowers/audit-checklist.md` §2.2 正确性维度 7 项 + 逐文件逐行对抗性审核
- **审核人**：code-review-and-quality 对抗审核员

---

## §1 审核范围

### 1.1 v5.26 改动文件清单（4 项，全部为测试代码 + 脚本健壮性修复，无生产代码变更）

| ID | 文件 | 改动类型 | 关联登记 |
|----|------|----------|----------|
| 1 | `internal/api/ai_plan_async_test.go` | 新增 TestPanicPathLogTruncation（TC-1）+ TC-2 单元断言 + 3 处 marshal 测试注释追加覆盖矩阵 | P2-V25-TC-1 / P2-V25-TC-2 / P2-V25-TC-7 |
| 2 | `internal/api/ai_plan_shutdown_test.go` | P2-CORR-v5.25-1 修复（行扫描 + 跳过注释行）+ TC-7 覆盖矩阵注释 | P2-CORR-v5.25-1 / P2-V25-TC-7 |
| 3 | `scripts/verify_no_test_helpers_selftest.sh` | sed 精确删除 build tag + cleanup cp 返回值检测 + step 1 备份错误处理 | P2-CORR-v5.25-2 / P2-CORR-NEW-1 / P2-CORR-NEW-2 / P2-V26-SEC-1 |
| 4 | `web/src/EditorPage.test.tsx` | 新增 TC-5 测试（failed 文案含「失败」+「重试」） | P2-V25-TC-5 |

### 1.2 不在本轮范围

- v5.20-v5.25 已闭合的 P0/P1 项（禁止重新审核）。
- 非 v5.26 改动文件的既有问题（仅标注，不计入 v5.26 P0/P1/P2 计数）。
- 生产代码（api.go / EditorPage.tsx 等）本轮无变更，仅作为测试断言对照基准。

### 1.3 v5.25 正确性维度基线

v5.25 正确性维度报告（`docs/review-v5.25-adversarial-correctness.md`）结论：0 P0 / 1 P1 已修复 / 2 P2 defer v5.26：
- P2-CORR-v5.25-1：`strings.Count(funcBody, "s.shutdownCtx.Err()")` 注释字面量脆弱性 → v5.26 行扫描修复
- P2-CORR-v5.25-2：`tail -n +2` 行号依赖脆弱性 → v5.26 sed 精确匹配修复

本轮 v5.26 收尾上述 2 项 P2 defer，并补充 v5.25 登记的 6 项测试覆盖 P2 defer（TC-1/TC-2/TC-5/TC-7 + 2 项脚本健壮性）。

---

## §2 审核方法

1. **基线确认**：读取 v5.25 正确性报告确认 2 项 P2 defer 基线与 1 项 P1 修复状态。
2. **逐文件审核**：4 个改动文件全部逐行审核，对照生产代码（api.go:5985-6064 / EditorPage.tsx:1177）验证断言正确性。
3. **对抗性维度**：
   - 行扫描计数逻辑（TrimSpace + HasPrefix "//" 跳过注释行的完整性）
   - sed 模式匹配（精确匹配 `//go:build test` 整行的边界条件）
   - cleanup 函数 rm 移入 cp 成功分支后所有路径的备份清理正确性
   - TC-1 的 log.SetOutput 全局状态修改对并行测试的影响（t.Parallel 检查）
   - TC-2 的截断分支验证（500 + 14 = 514 上限的数学正确性）
   - TC-5 的 fake timers 切换时序（useFakeTimers → advance → useRealTimers）
4. **根因分析**：对 6 项审核重点逐一做根因分析，输出 P0/P1/P2 分级。

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

| 计数 | 0 |
|------|---|

无 P0 问题。

### §3.2 P1 问题（tag 前必修，配套回归测试）

| 计数 | 0 |
|------|---|

无 P1 问题。

### §3.3 P2 问题（可接受现状或 defer）

| 计数 | 2 |
|------|---|

| ID | 代码位置 | 事实 | 影响 | 复现依据 | 修复建议 | 验证方法 |
|----|----------|------|------|----------|----------|----------|
| P2-CORR-v5.26-1 | `scripts/verify_no_test_helpers_selftest.sh:37-48 + 54` | cleanup 函数在 step 1 cp 失败路径被显式调用（`|| { echo "cp failed"; cleanup; exit 1; }`），但 cleanup 内部执行 `cp "$BACKUP_FILE" "$HELPERS_FILE"` 恢复逻辑。step 1 cp 失败时（磁盘满 / 权限问题 / mktemp 创建的空备份文件），BACKUP_FILE 为空或部分内容，cleanup 会用空/部分备份覆盖原始 HELPERS_FILE，导致 store_test_helpers.go 被截断为 0 字节或部分内容。 | 磁盘满或权限异常场景下，原始 store_test_helpers.go 被破坏（可从 git 恢复，但脚本自测试目的失效）。当前概率低（需 cp 失败 + 备份为空/部分）。**注意：此问题为 pre-existing（v5.25 cleanup 已有 cp 恢复逻辑，trap 也会调用 cleanup），v5.26 显式调用 cleanup 是新代码路径但未改变 end-state（trap 仍会调用 cleanup）。** | 1. `mktemp` 创建空 BACKUP_FILE；2. step 1 `cp HELPERS_FILE BACKUP_FILE` 失败（磁盘满），BACKUP_FILE 留空或部分；3. `|| { cleanup; exit 1; }` 触发；4. cleanup `[ -f "$BACKUP_FILE" ]` 为 true；5. `cp "$BACKUP_FILE" "$HELPERS_FILE"` 将空/部分备份写回原始文件 → 原始文件被截断。 | **方案 A（推荐）**：step 1 失败时不调 cleanup，改为 `cp ... \|\| { echo "cp failed"; rm -f "$BACKUP_FILE"; exit 1; }`——删除 partial 备份后直接退出，trap cleanup 的 `[ -f "$BACKUP_FILE" ]` 为 false，no-op。**方案 B**：cleanup 内引入 `BACKUP_OK=0` flag，step 1 cp 成功后设 `BACKUP_OK=1`，cleanup 仅在 `BACKUP_OK=1` 时执行 cp 恢复。 | `bash scripts/verify_no_test_helpers_selftest.sh`（正常 PASS）；模拟磁盘满：`df -h /tmp` 确认空间，或在容器内 `mount -t tmpfs -o size=1k tmpfs /tmp` 后跑脚本验证不破坏原始文件 |
| P2-CORR-v5.26-2 | `internal/api/ai_plan_shutdown_test.go:457-465` | 行扫描计数逻辑用 `strings.HasPrefix(trimmedLine, "//")` 跳过整行注释，但不跳过行内注释（inline comment）。若代码行形如 `if s.shutdownCtx.Err() != nil { // checks s.shutdownCtx.Err() here`，`strings.Count(line, "s.shutdownCtx.Err()")` 会返回 2（代码 1 + 行内注释 1），计数虚高。 | 当前 api.go runAIPlanGeneration 函数体内无行内注释含 `s.shutdownCtx.Err()` 字面量（5995/6019/6037/6047 四处均为纯代码行，注释均在上方独立行），计数 = 4，断言通过。但属于测试脆弱性——未来维护者添加行内注释会导致计数虚高。比 v5.25 的 `strings.Count(funcBody, ...)` 全文匹配已显著改善（不再受整行注释影响），但行内注释仍是盲区。 | 逐行审核 api.go:5986-6064，4 处 shutdownCtx 检查行均为纯代码，无行内注释含目标字面量。 | 可 defer 到 v5.27。若要加固：改用 Go AST 解析（`go/ast` + `go/parser`）精确计数 `*ast.CallExpr` 中 `shutdownCtx.Err()` 调用，排除所有注释。或保持现状但在测试注释中显式警告「勿在 runAIPlanGeneration 行内注释中使用 s.shutdownCtx.Err() 字面量」。 | `go test -tags test ./internal/api/ -run TestShutdownCtxCheckAllFourPaths -v`（当前 PASS） |

---

## §4 详细审核记录

### §4.1 TC-1 TestPanicPathLogTruncation（log.SetOutput 全局状态 + 并行风险）

**任务要求**：验证 TC-1 的 log.SetOutput 全局状态修改是否影响并行测试（t.Parallel 检查）。

**审核结论**：✅ 正确，无并行风险。

**1. t.Parallel 检查**：

经 Grep 全文扫描 `internal/api/ai_plan_async_test.go` 和 `ai_plan_shutdown_test.go`，两个文件均**无 `t.Parallel()` 调用**。Go 测试默认串行执行（同包内），log.SetOutput 全局状态修改不会与其他测试的 log 输出交叉污染。✓

**2. log.SetOutput 保存/恢复模式**（ai_plan_async_test.go:1070-1078）：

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

- `origOut` + `origFlags` 在修改前保存，`t.Cleanup` 恢复。✓
- `t.Cleanup` 在测试结束时（包括 Fatal）执行，确保全局 logger 恢复。✓
- 与同文件既有 `TestPanicPathUpdateAIPlanResultErrorLogged`（748-755）模式完全一致，非新引入模式。✓

**3. 时序正确性（goroutine log 写入 vs 测试 log 读取）**：

goroutine 内执行顺序（api.go:5991-6005）：
1. `rStr := fmt.Sprintf("%v", r)` (5991)
2. `log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, truncateForLog(rStr, 500))` (5992) — 写 logBuf
3. `panicMsg := truncateForLog("internal panic: "+rStr, 500)` (6001)
4. `UpdateAIPlanResult(planID, "", "failed", panicMsg)` (6005) — 写 DB

测试轮询 DB 看到 `status="failed"` 时，step 2 的 log.Printf 已完成（happens-before 关系：goroutine 内程序顺序 + DB 写后测试读）。logBuf 已包含 panic 行。✓

**4. rPart 提取逻辑正确性**（ai_plan_async_test.go:1119-1142）：

```go
panicLineIdx := strings.Index(logStr, "runAIPlanGeneration panic planID=")
panicLine := logStr[panicLineIdx:]
if newlineIdx := strings.Index(panicLine, "\n"); newlineIdx >= 0 {
    panicLine = panicLine[:newlineIdx]
}
colonIdx := strings.Index(panicLine, ": ")
rPart := panicLine[colonIdx+2:]
```

- `panicLineIdx` 定位 panic 行起始。✓
- 截取到首个 `\n`（单行）。✓
- `strings.Index(panicLine, ": ")` 找首个 ": "——log 格式为 `runAIPlanGeneration panic planID=N: <rStr>`，首个 ": " 在 planID 数字后。✓
- `rPart = panicLine[colonIdx+2:]` 提取 r 部分。✓

**5. 断言强度**：

| 断言 | 验证内容 | 正确性 |
|------|----------|--------|
| Contains "runAIPlanGeneration panic planID=" | panic 路径 log.Printf 被触发 | ✓ |
| Contains "...(truncated)" | r 被 truncateForLog 截断 | ✓ |
| len(rPart) <= 514 | 500 截断 + 14 后缀上限 | ✓ |
| xCount <= 500 | 截断确实发生（不是 600） | ✓ |
| HasSuffix "...(truncated)" | r 部分以截断后缀结尾 | ✓ |

**6. 边界分析**：

- longPanicMsg = 600 字符 'X'，rStr = 600 字符 'X'
- `truncateForLog(rStr, 500)` → `s[:500] + "...(truncated)"` = 500 'X' + 14 后缀 = 514 字符
- log 行 = `runAIPlanGeneration panic planID=N: ` + 514 字符
- rPart = 514 字符 'X' + 后缀
- xCount = 500 ✓（500 <= 500）
- len(rPart) = 514 ✓（514 <= 514）

### §4.2 TC-2 单元断言（截断分支 500 + 14 = 514 上限）

**任务要求**：验证 TC-2 的单元断言是否正确验证截断分支（500 + 14 = 514 上限）。

**审核结论**：✅ 正确。

**代码**（ai_plan_async_test.go:1015-1029）：

```go
longMerrStr := strings.Repeat("X", 600)
marshalErrMsg := truncateForLog("marshal plan output: "+longMerrStr, 500)

// 断言 5：截断后长度 ≤ 514
if len(marshalErrMsg) > 514 { ... }
// 断言 6：以 "...(truncated)" 后缀结尾
if !strings.HasSuffix(marshalErrMsg, "...(truncated)") { ... }
// 断言 7：X 计数 ≤ 500
if strings.Count(marshalErrMsg, "X") > 500 { ... }
```

**数学验证**：

- 输入：`"marshal plan output: "` (20 字符) + 600 'X' = 620 字符
- `len(s) = 620 > maxLen = 500` → 触发截断分支
- `s[:500]` = `"marshal plan output: "` (20) + 480 'X' = 500 字符
- `s[:500] + "...(truncated)"` = 500 + 14 = 514 字符

| 断言 | 期望值 | 实际值 | 结果 |
|------|--------|--------|------|
| len <= 514 | 514 | 514 | ✓ PASS |
| HasSuffix "...(truncated)" | true | true | ✓ PASS |
| xCount <= 500 | ≤500 | 480 | ✓ PASS |

**与 TestTruncateForLogHelper 的关系**：

TC-2 单元断言用 `"marshal plan output: "` 前缀构造输入，镜像生产代码 api.go:6053 的调用方式。与 TestTruncateForLogHelper 的 `"超长截断"` case（4000 'A'，maxLen=500）有部分重叠，但 TC-2 专门验证 marshal 路径的前缀拼接 + 截断组合，弥补了 NaN 集成路径 merr 仅 ~35 字符无法触发截断的覆盖盲区。合理冗余。✓

### §4.3 P2-CORR-v5.25-1 行扫描计数逻辑

**任务要求**：验证行扫描计数逻辑是否正确（TrimSpace + HasPrefix "//" 跳过注释行）。

**审核结论**：✅ 正确（较 v5.25 显著改善），残留行内注释盲区见 P2-CORR-v5.26-2。

**代码**（ai_plan_shutdown_test.go:457-465）：

```go
lines := strings.Split(funcBody, "\n")
codeCount := 0
for _, line := range lines {
    trimmedLine := strings.TrimSpace(line)
    if strings.HasPrefix(trimmedLine, "//") {
        continue // 跳过注释行
    }
    codeCount += strings.Count(line, "s.shutdownCtx.Err()")
}
if codeCount < 4 { t.Fatalf(...) }
```

**1. TrimSpace + HasPrefix "//" 跳过整行注释**：

- `strings.TrimSpace(line)` 去除行首尾空白。✓
- `strings.HasPrefix(trimmedLine, "//")` 判断是否为注释行（含缩进注释如 `    // foo`）。✓
- 跳过后 `continue`，不计入字面量。✓

**2. 对当前 api.go 的验证**：

逐行审核 api.go:5986-6064（runAIPlanGeneration 函数体）：

| 行号 | 内容 | 类型 | 计入 |
|------|------|------|------|
| 5993 | `// v5.21 SEC-21-2: shutdownCtx 取消...` | 整行注释 | 跳过 ✓ |
| 5995 | `if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {` | 代码 | +1 ✓ |
| 6015 | `// v5.21 CORR-8: shutdownCtx 取消...` | 整行注释 | 跳过 ✓ |
| 6018 | `// 注意：仅检查 shutdownCtx.Err()...` | 整行注释 | 跳过 ✓（无 `s.` 前缀） |
| 6019 | `if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {` | 代码 | +1 ✓ |
| 6035 | `// v5.21 CORR-8: LLM 成功返回...` | 整行注释 | 跳过 ✓ |
| 6037 | `if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {` | 代码 | +1 ✓ |
| 6044 | `// v5.24 P2-CORR-2: 与 panic/LLM 错误...` | 整行注释 | 跳过 ✓ |
| 6047 | `if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {` | 代码 | +1 ✓ |

**codeCount = 4**，断言 `codeCount < 4` 为 false，测试 PASS。✓

**3. 与 v5.25 对比**：

| 维度 | v5.25 `strings.Count(funcBody, ...)` | v5.26 行扫描 |
|------|--------------------------------------|-------------|
| 整行注释含目标字面量 | 计入（脆弱） | 跳过 ✓ |
| 行内注释含目标字面量 | 计入（脆弱） | 计入（残留盲区） |
| 代码行含目标字面量 | 计入 | 计入 |
| 当前 api.go 计数 | 4（恰好无注释含字面量） | 4（注释行被跳过） |

v5.26 修复消除了「整行注释含 `s.shutdownCtx.Err()` 字面量导致计数虚高」的脆弱性。行内注释盲区为残留 P2（见 P2-CORR-v5.26-2）。

**4. `>= 4` 而非 `== 4` 的设计**（行 466）：

断言改为 `codeCount < 4`（即 `>= 4` 通过），注释说明「v5.25 P2-V25-TC-4: 改为 >= 4 而非 == 4，避免新增第 5 路径（含检查）时假阳性失败」。这是前向兼容设计——若未来新增第 5 条路径含 shutdownCtx 检查，计数 = 5，`== 4` 会假阳性失败，`>= 4` 仍通过。✓

### §4.4 sed 模式匹配

**任务要求**：验证 sed 模式匹配是否正确（精确匹配 `//go:build test` 整行）。

**审核结论**：✅ 正确。

**代码**（verify_no_test_helpers_selftest.sh:62）：

```bash
sed '/^\/\/go:build test$/d' "$BACKUP_FILE" > "$HELPERS_FILE"
```

**1. 正则解析**：

- `^` — 行首
- `\/\/` — 转义后的字面量 `//`（sed 分隔符为 `/`，需转义）
- `go:build test` — 字面文本
- `$` — 行尾

匹配条件：整行恰好为 `//go:build test`（无前导/尾部空白、无其他字符）。匹配则删除（`d` 命令）。✓

**2. 对 store_test_helpers.go 的验证**：

```
1→//go:build test
2→
3→// v5.23 SEC-22-1: 测试辅助方法移至独立文件...
```

第 1 行恰好为 `//go:build test`，sed 匹配并删除。输出文件（HELPERS_FILE）从第 2 行（空行）开始，build tag 被移除，模拟泄漏。✓

**3. 边界条件分析**：

| 场景 | sed 行为 | 正确性 |
|------|----------|--------|
| 首行 = `//go:build test` | 删除该行 | ✓（当前情况） |
| build tag 在非首行 | 删除该行（不依赖行号） | ✓（优于 v5.25 `tail -n +2`） |
| build tag 前有版权头 | 删除 build tag 行，保留版权头 | ✓（优于 v5.25） |
| build tag 前有空行 | 删除 build tag 行，保留空行 | ✓ |
| build tag 有尾部空格 `//go:build test ` | 不匹配（`$` 前有空格） | ⚠️ 不删除，泄漏模拟失败 |
| build tag 有前导空格 `  //go:build test` | 不匹配（`^` 后有空格） | ⚠️ 不删除（但 Go build tag 规范要求行首） |
| 使用 `//go:build !test` 语法 | 不匹配（字面量不同） | ⚠️ 不删除（当前文件未用此语法） |

**4. 与 v5.25 `tail -n +2` 对比**：

| 维度 | v5.25 `tail -n +2` | v5.26 `sed '/^\/\/go:build test$/d'` |
|------|--------------------|--------------------------------------|
| 依赖行号 | 是（第一行） | 否（按内容匹配） ✓ |
| build tag 前有版权头 | 删错行（删版权头） | 正确删 build tag ✓ |
| build tag 前有空行 | 删错行（删空行） | 正确删 build tag ✓ |
| build tag 有尾部空格 | 删第一行（可能对可能错） | 不删（泄漏模拟失败） |
| 多个 build tag | 只删第一行 | 删所有匹配行 ✓ |

v5.26 修复消除了行号依赖脆弱性。尾部空格/前导空格/`!test` 语法为残留边界条件，但当前文件不受影响（gofmt 会去除尾部空格，Go 规范要求 build tag 在行首）。✓

### §4.5 cleanup 函数 rm 移入 cp 成功分支

**任务要求**：验证 cleanup 函数的 rm 移入 cp 成功分支后，是否在所有路径下都正确清理备份。

**审核结论**：⚠️ 正常流程正确，step 1 失败路径有 pre-existing 数据覆盖风险（见 P2-CORR-v5.26-1）。

**代码**（verify_no_test_helpers_selftest.sh:37-54）：

```bash
cleanup() {
  if [ -f "$BACKUP_FILE" ]; then
    if cp "$BACKUP_FILE" "$HELPERS_FILE"; then
      rm -f "$BACKUP_FILE"
    else
      echo "cp failed: cannot restore $HELPERS_FILE from backup $BACKUP_FILE" >&2
      echo "Backup preserved at: $BACKUP_FILE for manual recovery" >&2
    fi
  fi
}
trap cleanup EXIT INT TERM HUP

# 步骤 1
cp "$HELPERS_FILE" "$BACKUP_FILE" || { echo "cp failed: cannot create backup of $HELPERS_FILE"; cleanup; exit 1; }
```

**1. 正常流程（step 1 cp 成功 → step 2 修改 → step 4 恢复）**：

| 步骤 | 操作 | cleanup 状态 | 正确性 |
|------|------|-------------|--------|
| step 1 | cp HELPERS_FILE → BACKUP_FILE 成功 | BACKUP_FILE = 原始内容 | ✓ |
| step 2 | sed 删 build tag → HELPERS_FILE | HELPERS_FILE = 泄漏内容 | ✓ |
| step 3 | verify 脚本 exit 1 | — | ✓ |
| step 4 | cleanup：cp BACKUP_FILE → HELPERS_FILE 成功 → rm BACKUP_FILE | HELPERS_FILE 恢复，BACKUP_FILE 删除 | ✓ |
| trap EXIT | cleanup：`[ -f "$BACKUP_FILE" ]` = false → no-op | — | ✓ |

**正常流程正确。**✓

**2. cp 恢复失败路径（step 4 cp 失败）**：

| 步骤 | 操作 | cleanup 状态 | 正确性 |
|------|------|-------------|--------|
| step 4 | cleanup：cp BACKUP_FILE → HELPERS_FILE 失败 | BACKUP_FILE 保留，打印诊断 | ✓（备份保留供手动恢复） |
| trap EXIT | cleanup：cp BACKUP_FILE → HELPERS_FILE 再试 | 可能成功或再失败 | ✓（幂等重试） |

**cp 恢复失败路径正确——备份保留供手动恢复，符合 P2-V26-SEC-1 设计意图。**✓

**3. step 1 cp 失败路径（P2-CORR-v5.26-1）**：

| 步骤 | 操作 | cleanup 状态 | 风险 |
|------|------|-------------|------|
| step 1 | cp HELPERS_FILE → BACKUP_FILE 失败（磁盘满/权限） | BACKUP_FILE = 空（mktemp 创建）或部分内容 | ⚠️ |
| `|| { cleanup; exit 1; }` | cleanup 被显式调用 | `[ -f "$BACKUP_FILE" ]` = true（空/部分文件存在） | ⚠️ |
| cleanup | cp BACKUP_FILE（空/部分）→ HELPERS_FILE | **HELPERS_FILE 被空/部分内容覆盖！** | ❌ 数据破坏 |
| trap EXIT | cleanup：BACKUP_FILE 已被 rm（上一步 cp 成功）或仍存在 | no-op 或再覆盖 | — |

**step 1 cp 失败时，HELPERS_FILE 尚未被 step 2 修改（仍为原始内容），cleanup 不应执行恢复——但 cleanup 无条件执行 cp 恢复，用空/部分备份覆盖原始文件。**

**根因**：cleanup 函数 conflates 两种语义：
- step 4 恢复模式：HELPERS_FILE 已被修改，需从备份恢复 + rm 备份
- step 1 清理模式：HELPERS_FILE 未被修改，仅需 rm partial 备份（不应恢复）

**注意**：此问题为 **pre-existing**（v5.25 cleanup 已有 cp 恢复逻辑，trap 在 step 1 cp 失败时也会调用 cleanup）。v5.26 显式调用 `cleanup; exit 1` 是新代码路径，但 end-state 与 v5.25 trap 调用 cleanup 相同。v5.26 的 rm 移入 cp 成功分支修复了「cp 恢复失败时备份被误删」问题（P2-V26-SEC-1），但未修复「step 1 失败时 cleanup 误恢复」问题。

**4. INT/TERM/HUP 信号路径**：

信号触发时 cleanup 被调用。若在 step 2（HELPERS_FILE 已被修改）期间收到信号，cleanup 正确恢复。若在 step 1 之前收到信号，BACKUP_FILE 可能不存在（mktemp 未执行）或为空，cleanup 的 `[ -f "$BACKUP_FILE" ]` 检查防护。基本正确，但 step 1 cp 失败路径的风险仍存在。✓（信号路径不是新引入的）

### §4.6 TC-5 fake timers 切换

**任务要求**：验证 TC-5 的 fake timers 切换是否正确（vi.useFakeTimers → advance → vi.useRealTimers）。

**审核结论**：✅ 正确。

**代码**（EditorPage.test.tsx:674-699）：

```tsx
it("v5.26 P2-V25-TC-5: failed 文案显式含「失败」+「重试」两个关键词", async () => {
  // ... mock setup: mockGetAIPlanLightweightStatus returns { status: "failed", last_error: "LLM timeout" } ...
  render(<EditorPage projectId={1} onBack={() => {}} />);
  await waitFor(() => expect(timelinePropsHolder.current).not.toBeNull());

  const btn = await screen.findByText("✨ 生成 AI 计划");
  vi.useFakeTimers();
  await act(async () => { fireEvent.click(btn); });
  expect(mockGenerateAIPlan).toHaveBeenCalledWith(1);
  await act(async () => { await vi.advanceTimersByTimeAsync(2000); });
  vi.useRealTimers();

  const errorEl = await screen.findByText(/AI 计划生成失败/);
  expect(errorEl.textContent).toContain("失败");
  expect(errorEl.textContent).toContain("重试");
  expect(screen.getByText("✨ 生成 AI 计划")).not.toBeDisabled();
});
```

**1. fake timers 切换时序**：

| 步骤 | 操作 | timers 模式 | 正确性 |
|------|------|------------|--------|
| 1 | `waitFor(() => timelinePropsHolder.current)` | real | ✓（waitFor 依赖 real timers） |
| 2 | `screen.findByText("✨ 生成 AI 计划")` | real | ✓（findByText 依赖 real timers） |
| 3 | `vi.useFakeTimers()` | → fake | ✓ |
| 4 | `fireEvent.click(btn)` | fake | ✓（触发 POST + setTimeout(2000) 轮询） |
| 5 | `vi.advanceTimersByTimeAsync(2000)` | fake | ✓（推进 2s 轮询，触发 getAIPlanLightweightStatus） |
| 6 | `vi.useRealTimers()` | → real | ✓（切回 real 让后续 findByText 正常工作） |
| 7 | `screen.findByText(/AI 计划生成失败/)` | real | ✓（findByText 依赖 real timers） |

**与 sibling 测试（654-660）模式完全一致。**✓

**2. afterEach 双保险**（EditorPage.test.tsx:563）：

```tsx
afterEach(() => { vi.useRealTimers(); });
```

即使测试中 `vi.useRealTimers()` 被遗漏，afterEach 也会恢复。TC-5 在 try-finally 之外但 afterEach 兜底。✓

**3. 断言正确性**：

生产代码（EditorPage.tsx:1177）：
```tsx
setLastError(`AI 计划生成失败：${status.last_error || "未知错误"}，可重试`);
```

mock 返回 `{ status: "failed", last_error: "LLM timeout" }`，setLastError 消息 = `AI 计划生成失败：LLM timeout，可重试`。

| 断言 | 验证内容 | 结果 |
|------|----------|------|
| `findByText(/AI 计划生成失败/)` | 错误元素存在 | ✓（regex 匹配） |
| `textContent.toContain("失败")` | 含「失败」关键词 | ✓ |
| `textContent.toContain("重试")` | 含「重试」关键词 | ✓ |
| `getByText("✨ 生成 AI 计划").not.toBeDisabled()` | 按钮恢复可点击 | ✓ |

**4. 边界条件分析**：

- `last_error = ""`（空）：生产代码 `status.last_error \|\| "未知错误"` → 消息 = `AI 计划生成失败：未知错误，可重试`，仍含「失败」+「重试」。✓
- `last_error` 含「失败」或「重试」：toContain 不关心位置，仍 PASS。可接受（测试验证关键词存在，不验证位置）。✓

**5. 与 sibling 测试的差异**：

sibling 测试（662-665）用 `getByText(/AI 计划生成失败：LLM timeout/)` regex 匹配，隐式覆盖「失败」但不验证「重试」。TC-5 显式 toContain 两个关键词，守住文案契约——若未来有人删掉「，可重试」后缀，sibling 仍 PASS 但 TC-5 FAIL。互补有效。✓

### §4.7 P2-V25-TC-7 覆盖矩阵准确性

**任务要求**：验证 3 个 marshal 相关测试注释中追加的覆盖矩阵说明是否准确。

**审核结论**：✅ 准确。

**矩阵**（ai_plan_async_test.go:273-281）：

| 测试 | 路径 | 覆盖维度 | 不覆盖 |
|------|------|----------|--------|
| TestPanicPathLastErrorTruncation | panic | DB last_error 截断 | log / shutdownCtx 计数 |
| TestMarshalFailureLastErrorTruncation | marshal 失败 | DB last_error 截断（集成）+ truncateForLog 单元（截断分支） | panic / shutdownCtx 计数 |
| TestShutdownCtxCheckAllFourPaths | 4 路径 | shutdownCtx.Err() 调用计数 | 截断 / DB last_error 内容 |
| TestPanicPathLogTruncation | panic | log.Printf 输出截断 | DB last_error / shutdownCtx 计数 |

**验证**：
- 4 个测试互补覆盖 3 个维度（截断 / shutdownCtx / log）的 4 个单元格。✓
- 矩阵诚实标注「不覆盖」列，未夸大覆盖范围。✓
- 未覆盖的单元格（LLM 错误路径 log 截断 / marshal 失败路径 log 截断 / 成功路径 log 截断）未在矩阵中列出——这些由 `truncateForLog` helper 的统一调用 + TestTruncateForLogHelper 单元测试间接覆盖。可接受。✓

---

## §5 与 v5.25 基线对比

### 5.1 v5.25 P2 defer 闭合状态

| v5.25 P2 defer | v5.26 处置 | 状态 |
|----------------|-----------|------|
| P2-CORR-v5.25-1（strings.Count 注释字面量脆弱性） | 行扫描 + TrimSpace + HasPrefix "//" 跳过整行注释 | ✅ 已闭合（残留行内注释盲区 → P2-CORR-v5.26-2） |
| P2-CORR-v5.25-2（tail -n +2 行号依赖） | sed '/^\/\/go:build test$/d' 精确匹配 | ✅ 已闭合 |

### 5.2 v5.25 其他 P2 defer 收尾状态

| v5.25 P2 defer | v5.26 处置 | 状态 |
|----------------|-----------|------|
| P2-V25-TC-1（panic 路径 log 截断未覆盖） | TestPanicPathLogTruncation 新增 | ✅ 已闭合 |
| P2-V25-TC-2（marshal 截断分支未触发） | TC-2 单元断言追加 | ✅ 已闭合 |
| P2-V25-TC-5（failed 文案关键词未显式断言） | TC-5 新增 | ✅ 已闭合 |
| P2-V25-TC-7（覆盖矩阵未文档化） | 3 处注释追加矩阵 | ✅ 已闭合 |
| P2-CORR-NEW-1（sed 精确删除，与 P2-CORR-v5.25-2 合并） | sed 实现 | ✅ 已闭合 |
| P2-CORR-NEW-2（cleanup cp 返回值检测） | cp if 分支 + 诊断输出 | ✅ 已闭合（残留 step 1 失败路径风险 → P2-CORR-v5.26-1） |
| P2-V26-SEC-1（rm 移入 cp 成功分支） | rm 移入 if 分支 | ✅ 已闭合 |

### 5.3 正确性维度对比

| 维度 | v5.25 | v5.26 |
|------|-------|-------|
| P0 | 0 | 0 |
| P1 | 1（已修复） | 0 |
| P2 | 2（defer v5.26） | 2（cleanup pre-existing 风险 + 行内注释盲区） |
| 既有基线 | BASE-1 UTF-8 截断 | BASE-1 沿用（无生产代码变更） |

---

## §6 结论

### 6.1 问题计数

| 维度 | P0 | P1 | P2 | 状态 |
|------|----|----|----|----|
| 正确性 | 0 | 0 | 2 | ✅ 可 tag |

### 6.2 P2 处置建议

| P2 | 建议 |
|----|------|
| P2-CORR-v5.26-1（cleanup step 1 失败路径数据覆盖风险） | **建议 v5.27 修复**（非阻塞）：step 1 cp 失败时改为 `rm -f "$BACKUP_FILE"; exit 1`（不调 cleanup），或引入 `BACKUP_OK` flag 区分恢复模式 vs 清理模式。当前概率低（需 cp 失败 + 磁盘满/权限异常），且原始文件可从 git 恢复。**注意：此问题为 pre-existing（v5.25 trap 也会调用 cleanup），v5.26 未引入但显式调用 cleanup 是新代码路径。** |
| P2-CORR-v5.26-2（行扫描不跳过行内注释） | **建议 v5.27 修复**（非阻塞）：改用 Go AST 解析精确计数 `*ast.CallExpr`，或保持现状但在测试注释中显式警告。当前 api.go 无行内注释含目标字面量，计数正确。 |

### 6.3 已验证正确的重点关注项

| 关注点 | 验证结论 | 依据 |
|--------|----------|------|
| **TC-1 log.SetOutput 全局状态并行风险** | ✅ 无风险 | 两文件均无 t.Parallel()，串行执行；origOut/origFlags 保存 + t.Cleanup 恢复；与既有 TestPanicPathUpdateAIPlanResultErrorLogged 模式一致 |
| **TC-1 rPart 提取逻辑** | ✅ 正确 | panicLineIdx 定位 + 截取到 \n + 首个 ": " 分隔 + colonIdx+2 提取；500 'X' + 14 后缀 = 514 字符，xCount=500 ≤ 500 |
| **TC-1 时序正确性** | ✅ 无竞态 | goroutine 内 log.Printf (5992) happens-before UpdateAIPlanResult (6005)；测试轮询 DB 见 failed 后读 logBuf，log 已写入 |
| **TC-2 截断分支 514 上限** | ✅ 正确 | 输入 20 + 600 = 620 > 500 触发截断；s[:500] (20 前缀 + 480 X) + 14 后缀 = 514；len ≤ 514 / HasSuffix / xCount ≤ 500 三断言全 PASS |
| **P2-CORR-v5.25-1 行扫描计数** | ✅ 正确（较 v5.25 改善） | TrimSpace + HasPrefix "//" 跳过整行注释；当前 api.go 4 处代码行 + 5 处整行注释，codeCount=4 ≥ 4 PASS；残留行内注释盲区 → P2-CORR-v5.26-2 |
| **sed 模式匹配** | ✅ 正确 | `^\/\/go:build test$` 精确匹配整行；store_test_helpers.go:1 匹配删除；不依赖行号，容忍版权头/空行；尾部空格/!test 为残留边界（当前不受影响） |
| **cleanup rm 移入 cp 成功分支** | ✅ 正常流程正确 | step 4 恢复：cp 成功 → rm 备份 ✓；cp 失败 → 保留备份 + 诊断 ✓；step 1 失败路径有 pre-existing 风险 → P2-CORR-v5.26-1 |
| **TC-5 fake timers 切换** | ✅ 正确 | useFakeTimers → click → advance 2000 → useRealTimers → findByText；与 sibling 测试模式一致；afterEach 双保险 |
| **TC-5 文案断言** | ✅ 正确 | 生产代码 `AI 计划生成失败：${last_error \|\| "未知错误"}，可重试`；toContain("失败") + toContain("重试") 守住文案契约；last_error="" 时仍 PASS |
| **P2-V25-TC-7 覆盖矩阵** | ✅ 准确 | 4×3 矩阵互补覆盖；诚实标注「不覆盖」列；未覆盖单元格由 TestTruncateForLogHelper 间接覆盖 |

### 6.4 出场门槛

- **P0 阻塞**：0 项 ✅
- **P1 必须修复**：0 项 ✅
- **P2 建议**：2 项（cleanup pre-existing 风险 + 行内注释盲区），均可 defer 到 v5.27
- **v5.25 P2 defer**：2/2 全部闭合 ✅
- **v5.25 其他 P2 defer**：6/6 全部闭合 ✅

**结论**：v5.26 的 4 项改动（全部为测试代码 + 脚本健壮性修复，无生产代码变更）在正确性维度发现 0 项 P0 / 0 项 P1 / 2 项 P2。2 项 P2 均为非阻塞的可 defer 项：
- P2-CORR-v5.26-1（cleanup step 1 失败路径数据覆盖风险）为 pre-existing 问题，v5.26 未引入但显式调用 cleanup 是新代码路径，概率低（需 cp 失败 + 磁盘满/权限异常），原始文件可从 git 恢复。
- P2-CORR-v5.26-2（行扫描不跳过行内注释）为测试脆弱性，当前 api.go 无受影响行，计数正确。

TC-1（log.SetOutput 全局状态 + 并行风险 + rPart 提取 + 时序）、TC-2（514 上限数学正确性）、TC-5（fake timers 切换 + 文案断言）、P2-CORR-v5.25-1（行扫描计数）、sed 模式匹配、cleanup 正常流程均验证通过。v5.25 的 2 项 P2 defer（strings.Count 脆弱性 + tail 行号依赖）全部闭合。**可直接 tag v5.26。**

---

审核人：code-review-and-quality 对抗审核员
审核时间：2026-07-22
