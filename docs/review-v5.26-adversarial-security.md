# v5.26 安全维度对抗审核报告

- **版本**：v5.26（v5.25 安全维度 2 项 P2 defer + 1 项 N/A 延续的收尾工作，仅测试代码 + 脚本健壮性修复，无生产代码变更）
- **审核维度**：安全（参照 `docs/superpowers/audit-checklist.md` §2.1 安全维度 5 项 + `security-and-hardening` 专项）
- **审核方法**：静态代码审查 + shell trap 语义推演 + sed 模式注入分析 + log 全局状态竞态推演；分级问题严格按 P0/P1/P2 输出代码位置、事实、影响、复现依据、修复建议、验证方法；推测不得写成已确认 Bug；既有问题单独列出
- **审核范围**：v5.26 本轮实际改动的 4 项文件（详见 §2.1）
- **审核人**：对抗审核员（安全维度）
- **审核时间**：2026-07-22
- **结果汇总**：**0 P0 / 0 P1 / 2 P2 新发现 + 1 项既有评估延续**

---

## §1 审核范围

### §1.1 v5.26 修改文件清单（4 项）

| # | 文件 | 改动核心 | 关联登记 | 类型 |
|---|------|---------|---------|------|
| 1 | `internal/api/ai_plan_async_test.go` | 新增 `TestPanicPathLogTruncation`（TC-1，log.SetOutput 捕获 panic 路径 log.Printf 截断）+ `TestMarshalFailureLastErrorTruncation` 末尾追加 TC-2 单元断言（直接调用 `truncateForLog` 验证截断分支）+ 3 处 marshal 测试注释追加 P2-V25-TC-7 覆盖矩阵说明 | P2-V25-TC-1 / P2-V25-TC-2 / P2-V25-TC-7 | 测试代码 |
| 2 | `internal/api/ai_plan_shutdown_test.go` | P2-CORR-v5.25-1：`TestShutdownCtxCheckAllFourPaths` 计数逻辑从 `strings.Count` 改为行扫描 + 跳过注释行 + TC-7 跨测试覆盖矩阵注释 | P2-CORR-v5.25-1 / P2-V25-TC-7 | 测试代码 |
| 3 | `scripts/verify_no_test_helpers_selftest.sh` | P2-CORR-v5.25-2 + P2-CORR-NEW-1：步骤 2 `tail -n +2` 改为 `sed '/^\/\/go:build test$/d'`（精确匹配整行删除）+ P2-CORR-NEW-2：`cleanup()` 新增 cp 返回值检测 + 步骤 1 备份命令新增错误处理 | P2-CORR-v5.25-2 / P2-CORR-NEW-1 / P2-CORR-NEW-2 | shell 脚本 |
| 4 | `web/src/EditorPage.test.tsx` | 新增 TC-5 测试：验证 AI 计划生成失败时 `setLastError` 文案显式含「失败」+「重试」两个关键词 | P2-V25-TC-5 | 前端测试 |

### §1.2 安全维度审核重点

1. `log.SetOutput(&logBuf)` 全局状态捕获是否会泄露敏感信息到测试输出 / 是否有并行竞态
2. `sed '/^\/\/go:build test$/d'` 模式是否存在命令注入风险（特殊字符 / 变量插值）
3. `cleanup()` cp 返回值检测是否可靠——备份文件在 cp 失败时是否被误删导致无法恢复
4. 步骤 1 备份错误处理 `|| { cleanup; exit 1; }` 是否可能在备份不完整时调用 cleanup 摧毁原始文件
5. `trap cleanup EXIT INT TERM HUP` 信号处理可靠性 / 竞态条件
6. 行扫描跳过注释逻辑是否能被内联注释绕过（测试准确性 → 间接安全影响）
7. 前端 TC-5 文案断言是否有敏感信息泄露风险

---

## §2 审核方法

### §2.1 静态代码审查

- 逐行审查 `internal/api/ai_plan_async_test.go:1032-1156`（TestPanicPathLogTruncation 全函数 + TC-2 断言块 1008-1029）
- 逐行审查 `internal/api/ai_plan_shutdown_test.go:390-479`（TestShutdownCtxCheckAllFourPaths 重构后全函数）
- 逐行审查 `scripts/verify_no_test_helpers_selftest.sh` 全文（89 行，v5.25 基线 77 行 + v5.26 新增 12 行）
- 逐行审查 `web/src/EditorPage.test.tsx:668-699`（TC-5 测试全函数）

### §2.2 shell 语义推演

- 推演 `set -euo pipefail` 下 `if ! cp ...; then ...; fi` + `rm -f` 的控制流（cp 失败时 rm 是否执行）
- 推演 `cp ... || { ...; cleanup; exit 1; }` 中 cleanup 被调用时 BACKUP_FILE 的状态（空文件 / 部分写入 / 不存在）
- 推演 `trap cleanup EXIT` 在 set -e 触发退出时的二次调用安全性
- 推演 `sed '/^\/\/go:build test$/d'` 单引号模式在 bash 下的变量插值行为

### §2.3 log 全局状态竞态推演

- 推演 `log.SetOutput(&logBuf)` 在 Go test 并行模式（`t.Parallel()`）下的竞态风险
- 推演 `t.Cleanup` 恢复 `log.SetOutput(origOut)` 的执行时机与 goroutine 异步写日志的窗口
- 比对既有同款测试（`TestPanicPathUpdateAIPlanResultErrorLogged` line 746-755）的先例一致性

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

无。

### §3.2 P1 问题（tag 前必修，配套回归测试）

无。

### §3.3 P2 问题（快速修复或 defer v5.27）

#### 本轮已闭合（v5.25 登记 → v5.26 实施闭合）

| ID | 描述 | 闭合位置 | 验证方法 |
|----|------|---------|---------|
| P2-CORR-NEW-1 | `selftest.sh` `tail -n +2` 假设首行是 `//go:build test` | `scripts/verify_no_test_helpers_selftest.sh:56` 改为 `sed '/^\/\/go:build test$/d'` 精确匹配整行删除 | selftest 脚本自验证 |
| P2-CORR-NEW-2（部分闭合） | `selftest.sh` `cleanup()` 未检测 `cp` 返回值 | `scripts/verify_no_test_helpers_selftest.sh:35-39` 新增 `if ! cp ...; then echo ...; fi` 检测 | ⚠️ 检测已加但备份仍被删除，见 §4.3 P2-V26-SEC-1 |

#### 既有评估延续（v5.25 登记 → v5.26 评估跳过）

| ID | 描述 | v5.26 处置 | 残留风险 |
|----|------|-----------|---------|
| P2-SAFE-3 | `verify_no_test_helpers_in_prod.sh` 未集成 CI workflow | 评估跳过（N/A）：项目无 `.github/workflows/` / `.gitlab-ci.yml`，脚本已集成到 AGENTS.md 测试命令块（手动运行） | 项目级决策；未来若引入 CI 配置应自动集成该脚本作为 gate |

#### 新发现（defer v5.27）

| ID | 描述 | 文件:行 | 风险等级 |
|----|------|--------|---------|
| P2-V26-SEC-1 | `cleanup()` 在 cp 失败后仍执行 `rm -f "$BACKUP_FILE"` 删除备份——v5.26 修复仅加了 echo 诊断但未阻止备份删除，反而比 v5.25（set -e 意外保留备份）更差 | `scripts/verify_no_test_helpers_selftest.sh:35-40` | 低（fail-safe：泄漏被 verify 脚本兜底 + git 可恢复） |
| P2-V26-SEC-2 | 步骤 1 备份失败时 `\|\| { cleanup; exit 1; }` 调用 cleanup，cleanup 可能用空备份覆盖原始文件——v5.25 既有问题，v5.26 显式化但未修复 | `scripts/verify_no_test_helpers_selftest.sh:48` | 低（cp 备份失败概率极低 + git 可恢复） |

---

## §4 详细审核记录

### §4.1 TestPanicPathLogTruncation log.SetOutput 安全性审查 ✅ 实现安全

- **位置**：[`internal/api/ai_plan_async_test.go:1048-1156`](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_async_test.go#L1048-L1156)
- **事实**：v5.26 新增 TC-1 测试，用 `log.SetOutput(&logBuf)` 捕获 panic 路径 `log.Printf` 输出，验证 `r` 参数被 `truncateForLog` 截断至 500 字符 + "...(truncated)" 后缀。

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

- **安全审查**：
  1. **log.SetOutput 全局状态竞态**：
     - `log.SetOutput` 修改的是 Go 标准 log 包的**全局** logger 输出目标。
     - 若本测试与同包其他测试并行执行（`t.Parallel()`），其他测试的 `log.Printf` 输出会写入 `logBuf` 造成交叉污染。
     - **实际检查**：本测试及同包所有测试**均未调用 `t.Parallel()`**，Go 测试默认按包内串行执行。无竞态风险。
     - **既有先例**：`TestPanicPathUpdateAIPlanResultErrorLogged`（line 746-755）使用完全相同的 `log.SetOutput` + `t.Cleanup` 模式，v5.24 已审核通过。本轮沿用既有模式，无新风险。
     - **结论**：无竞态风险。
  2. **t.Cleanup 恢复时机**：
     - `t.Cleanup` 在测试函数返回后执行，恢复 `log.SetOutput(origOut)`。
     - 测试内的 goroutine（`runAIPlanGeneration`）在 `httptest.Server` 关闭后（`t.Cleanup(srv.Close)`）停止，不会在 log 恢复后继续写日志。
     - **窗口风险**：`t.Cleanup` 按注册顺序逆序执行——`srv.Close`（line 1054 的 `testServerWithLLM` 内部注册）先于 `log.SetOutput(origOut)`（本测试 line 1075 注册）执行。srv 关闭后 goroutine 退出，不会在 log 恢复后写日志。窗口安全。
     - **结论**：恢复时机安全。
  3. **敏感信息泄露评估**：
     - `logBuf` 捕获的内容是 `log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, truncateForLog(rStr, 500))` 的输出。
     - `planID` 是 int64 数据库主键——非敏感。
     - `r` 是 panic interface{}，在测试中由 `mockLLMClient.panicMsg = strings.Repeat("X", 600)` 控制——合成数据，非真实用户数据。
     - 测试失败时 `t.Fatalf("... got: %s", logStr)` 会将 logBuf 内容打印到测试输出——但内容是合成的 600 个 'X'，无敏感信息。
     - **生产场景对比**：生产代码中 `r` 可能含 LLM 响应体片段（4MB），但已被 `truncateForLog` 截断至 500 字符。测试验证的正是截断生效，反而**增强了**防泄露能力。
     - **结论**：无敏感信息泄露。
  4. **log.SetFlags(0) 影响**：
     - `log.SetFlags(0)` 移除时间戳前缀，简化测试断言（避免时间戳干扰字符串匹配）。
     - `t.Cleanup` 恢复 `log.SetFlags(origFlags)`，不影响后续测试。
     - **结论**：无安全影响。
  5. **断言 3 行解析逻辑审查**（line 1119-1142）：
     - 提取 panic 行的 r 部分：`panicLine[colonIdx+2:]`。
     - `colonIdx` 是 `strings.Index(panicLine, ": ")`——查找第一个 `": "` 分隔符。
     - **边界风险**：若 panic message 本身含 `": "`（如 `"error: something"`），`colonIdx` 会匹配到 panic message 内部的 `": "` 而非格式串的分隔符，导致 `rPart` 提取错误。
     - **实际影响**：本测试 panic message 是 600 个 'X'，不含 `": "`，不会触发此边界。但若未来有人修改测试用例使用含 `": "` 的 panic message，断言 3 的 `len(rPart) > 514` 可能误判。
     - **安全评估**：这是测试断言准确性问题，非安全问题。rPart 提取偏短只会导致断言偏宽松（可能漏检截断失效），不会引入安全漏洞。
     - **结论**：非安全问题，可接受。
- **结论**：TestPanicPathLogTruncation 实现安全。log.SetOutput 全局状态在串行测试下无竞态，t.Cleanup 恢复时机正确，logBuf 捕获内容为合成数据无敏感信息泄露。

### §4.2 TestShutdownCtxCheckAllFourPaths 行扫描审查 ✅ 实现安全（测试准确性观察）

- **位置**：[`internal/api/ai_plan_shutdown_test.go:415-479`](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_shutdown_test.go#L415-L479)
- **事实**：v5.26 P2-CORR-v5.25-1 将计数逻辑从 `strings.Count(funcBody, "s.shutdownCtx.Err()")` 改为行扫描 + 跳过注释行：

  ```go
  lines := strings.Split(funcBody, "\n")
  codeCount := 0
  for _, line := range lines {
      trimmedLine := strings.TrimSpace(line)
      if strings.HasPrefix(trimmedLine, "//") {
          continue // 跳过注释行，不计入字面量
      }
      codeCount += strings.Count(line, "s.shutdownCtx.Err()")
  }
  ```

- **安全审查**：
  1. **os.ReadFile + filepath.Join 路径遍历审查**（既有，v5.25 已审核）：
     - `srcPath := filepath.Join(".", "api.go")`——固定路径 `./api.go`，无用户输入参与。
     - v5.25 §4.6 已确认无 path traversal 风险。v5.26 未变更此路径。
     - **结论**：无路径遍历风险。
  2. **行扫描注释跳过逻辑审查**：
     - `strings.HasPrefix(trimmedLine, "//")` 正确识别**全行注释**（行首 `//`，允许前导空白）。
     - **内联注释盲区**：若代码行形如 `if err := s.shutdownCtx.Err(); err != nil { // 检查 s.shutdownCtx.Err()`，`strings.Count(line, "s.shutdownCtx.Err()")` 会同时计入代码和内联注释中的字面量，导致 count 虚高。
     - **当前代码审查**：`api.go` 中 `runAIPlanGeneration` 的 4 处 `s.shutdownCtx.Err()` 调用均为纯代码行，无内联注释含该字面量。当前测试结果正确。
     - **未来风险**：若有人在代码行内联注释中写 `s.shutdownCtx.Err()` 字面量，count 会虚高，可能掩盖某一路径检查被删除的回归。属测试准确性问题。
     - **安全评估**：测试准确性问题不直接等同于安全漏洞。count 虚高导致测试假绿 → 可能掩盖 shutdownCtx 检查被删除 → 可能导致 shutdown 后写已关 DB 触发 panic。但这是间接链条，且 verify_no_test_helpers_in_prod.sh + 其他运行时测试（TestPanicDuringShutdownSkipsDBWrite 等）提供多重兜底。
     - **结论**：非安全问题，属测试覆盖观察。不登记为 P2。
  3. **函数体定位逻辑审查**（既有，v5.25 已审核）：
     - `strings.Index(srcStr, funcPattern)` + 查找下一个 `\nfunc` 定位函数体边界。
     - **边界风险**：若 `runAIPlanGeneration` 是最后一个函数，`nextFunc < 0` 时取到文件末尾——可能包含后续非本函数的注释/代码。
     - **实际影响**：当前 `api.go` 中 `runAIPlanGeneration` 后面有其他函数，`nextFunc` 会正确匹配。属理论风险。
     - **结论**：v5.25 既有逻辑，非 v5.26 新增，非安全问题。
- **结论**：行扫描实现安全。注释跳过逻辑正确处理全行注释，内联注释盲区属测试准确性观察（非安全漏洞），当前代码无实际触发。

### §4.3 verify_no_test_helpers_selftest.sh 安全性审查 ⚠️ 发现 2 项 P2 defer

- **位置**：[`scripts/verify_no_test_helpers_selftest.sh`](file:///e:/Qin/ai/new_docket_cut/scripts/verify_no_test_helpers_selftest.sh)（全文件 89 行）
- **事实**：v5.26 三项改动——
  1. 步骤 2：`tail -n +2` → `sed '/^\/\/go:build test$/d'`（精确匹配整行删除）
  2. `cleanup()`：新增 `if ! cp ...; then echo ...; fi` 检测
  3. 步骤 1：`cp ... || { echo ...; cleanup; exit 1; }` 错误处理
- **安全审查**：

  #### 4.3.1 sed 模式命令注入审查 ✅ 安全

  - **位置**：line 56 `sed '/^\/\/go:build test$/d' "$BACKUP_FILE" > "$HELPERS_FILE"`
  - **事实**：sed 模式 `'/^\/\/go:build test$/d'` 用**单引号**包裹。
  - **注入分析**：
    1. 单引号内 bash 不进行变量插值、命令替换、转义——模式是纯字面量。
    2. `$BACKUP_FILE` 和 `$HELPERS_FILE` 在 sed 模式串**之外**（作为 sed 的文件参数），且用双引号包裹，变量展开后作为文件路径传给 sed。即使路径含特殊字符（如空格），双引号包裹确保 sed 接收完整路径。
    3. `$BACKUP_FILE` 来自 `mktemp` 输出（随机路径如 `/tmp/tmp.XXXXXX`），无用户可控内容。
    4. `$HELPERS_FILE` 是硬编码 `"internal/store/store_test_helpers.go"`，无用户输入。
    5. sed 模式 `^\/\/go:build test$` 中 `/` 已转义为 `\/`，`$` 锚定行尾，`^` 锚定行首——精确匹配整行 `//go:build test`，不会误匹配注释片段或部分行。
  - **结论**：无命令注入风险。相比 v5.25 的 `tail -n +2`（假设首行是 build tag），sed 精确匹配更健壮，消除「加 license header 后误删错行」风险。P2-CORR-NEW-1 闭合。

  #### 4.3.2 cleanup() cp 失败后备份删除审查 ⚠️ P2-V26-SEC-1

  - **位置**：line 33-42 `cleanup()` 函数
  - **事实**：

    ```bash
    cleanup() {
      if [ -f "$BACKUP_FILE" ]; then
        if ! cp "$BACKUP_FILE" "$HELPERS_FILE"; then
          echo "cp failed: cannot restore $HELPERS_FILE from backup $BACKUP_FILE" >&2
          # 注意：不在此处递归调用 cleanup 以避免无限递归；仅打印诊断信息，
          # 调用方（trap 或 step 1）负责后续 exit 1。
        fi
        rm -f "$BACKUP_FILE"  # ← cp 失败时仍执行
      fi
    }
    ```

  - **问题**：`rm -f "$BACKUP_FILE"` 在 `if ! cp ...; then ...; fi` 之后，**无论 cp 成功或失败都会执行**。当 cp 失败（恢复失败）时：
    - `HELPERS_FILE`（`store_test_helpers.go`）停留在被 sed 修改后的泄漏状态（无 `//go:build test` tag）
    - `BACKUP_FILE`（唯一备份）被 `rm -f` 删除
    - **无法通过备份恢复原始文件**
  - **与 v5.25 对比**：
    - v5.25 cleanup()：`cp "$BACKUP_FILE" "$HELPERS_FILE"` + `rm -f "$BACKUP_FILE"`（无 cp 检测）
    - v5.25 行为：cp 失败 → `set -e` 触发 → cleanup 函数立即退出 → **`rm -f` 未执行** → 备份意外保留
    - v5.25 报告原文（§4.5 第 4 点）：「若 cp 失败... `set -e` 会让 cleanup 立即退出，但 rm 未执行，备份文件残留（不是问题，备份是有用的）」
    - v5.26 行为：cp 失败 → `if ! cp` 捕获失败（set -e 被 if 条件禁用）→ echo 诊断 → **`rm -f` 执行** → 备份被删除
    - **v5.26 修复引入了回归**：v5.25 的 set -e 意外保留了备份（可手动恢复），v5.26 的 `if ! cp` 禁用了 set -e，导致 rm -f 必然执行，备份被删除。
  - **注释审查**：注释说「调用方（trap 或 step 1）负责后续 exit 1」——但这是**错误的**：
    - trap 调用 cleanup 后，无论 cleanup 内部 cp 是否失败，trap 都会让脚本退出。trap 不检查 cleanup 的返回值。
    - 步骤 4 显式调用 `cleanup` 后，脚本继续执行 verify 脚本。即使 cleanup 内 cp 失败，脚本也不会 exit 1（除非 verify 脚本 exit 非 0）。
    - 步骤 1 的 `|| { cleanup; exit 1; }` 中，cleanup 执行完后 exit 1 确实会执行——但备份已被 cleanup 内的 rm -f 删除，exit 1 无助于恢复。
  - **影响评估**：
    - **概率**：低。需 cp 失败（磁盘满 / 权限问题 / 备份文件损坏）。
    - **影响**：`store_test_helpers.go` 停留在泄漏状态（无 build tag），test helpers 代码会编译进生产二进制。备份被删除，无法通过脚本恢复。
    - **fail-safe 兜底**：
      1. `verify_no_test_helpers_in_prod.sh` 会在下次构建时 exit 1 检测到泄漏。
      2. `git checkout internal/store/store_test_helpers.go` 可恢复原始文件（文件在版本控制中）。
    - **安全等级**：低。属防御性深度缺失，被 verify 脚本 + git 双重兜底。
  - **修复建议**：

    ```bash
    cleanup() {
      if [ -f "$BACKUP_FILE" ]; then
        if cp "$BACKUP_FILE" "$HELPERS_FILE"; then
          rm -f "$BACKUP_FILE"  # 仅在 cp 成功时删除备份
        else
          echo "cp failed: backup kept at $BACKUP_FILE for manual recovery" >&2
          # 不删除备份，保留供手动恢复
        fi
      fi
    }
    ```

  - **验证方法**：手动构造 cp 失败场景（如 `chmod 000 "$BACKUP_FILE"`），运行 selftest，期望 cleanup 检测到失败 + **保留备份文件**（不删除）。
  - **P2 分级依据**：fail-safe（verify 脚本 + git 兜底），概率低。但 v5.26 修复引入了比 v5.25 更差的行为（备份从「意外保留」变为「必然删除」），应尽快修复。defer v5.27。

  #### 4.3.3 步骤 1 备份失败调用 cleanup 摧毁原始文件审查 ⚠️ P2-V26-SEC-2

  - **位置**：line 48 `cp "$HELPERS_FILE" "$BACKUP_FILE" || { echo "cp failed: cannot create backup of $HELPERS_FILE"; cleanup; exit 1; }`
  - **事实**：步骤 1 备份失败时，`||` 块调用 `cleanup`。
  - **问题推演**：
    1. `mktemp` 创建 `BACKUP_FILE`（空文件，line 26）
    2. `cp "$HELPERS_FILE" "$BACKUP_FILE"` 失败（如 HELPERS_FILE 不存在 / 权限问题 / 磁盘满）
    3. `BACKUP_FILE` 此时是**空文件**（mktemp 创建的，cp 未写入任何内容）
    4. `||` 块执行：`echo "cp failed"; cleanup; exit 1`
    5. cleanup 内：`[ -f "$BACKUP_FILE" ]` = true（空文件存在）
    6. cleanup 内：`cp "$BACKUP_FILE" "$HELPERS_FILE"` —— **将空文件覆盖原始 `store_test_helpers.go`**
    7. cleanup 内：`rm -f "$BACKUP_FILE"` —— 删除空备份
    8. exit 1
    9. **结果**：`store_test_helpers.go` 被清空（0 字节），原始内容丢失
  - **与 v5.25 对比**：
    - v5.25 步骤 1 无 `||` 错误处理：`cp "$HELPERS_FILE" "$BACKUP_FILE"` 失败 → `set -e` 触发 → 脚本退出 → trap EXIT 调用 cleanup → **同样将空备份覆盖原始文件**
    - **v5.25 已存在此问题**，v5.26 的 `||` 块只是显式化了错误处理路径，但未修复底层问题。
  - **影响评估**：
    - **概率**：极低。需 cp 备份失败（磁盘满 / HELPERS_FILE 不存在 / 权限问题）。
    - **影响**：`store_test_helpers.go` 被清空，test helpers 代码丢失。但文件在 git 中，`git checkout` 可恢复。
    - **fail-safe 兜底**：`git checkout internal/store/store_test_helpers.go` + `verify_no_test_helpers_in_prod.sh` 会在下次构建时 exit 1（文件为空时 build tag 也没了，test helpers 代码也没了，但 verify 脚本可能因文件为空而表现不同——需确认）。
  - **修复建议**：cleanup 应在恢复前验证备份文件非空：

    ```bash
    cleanup() {
      if [ -f "$BACKUP_FILE" ] && [ -s "$BACKUP_FILE" ]; then
        # -s 检查文件非空，防止空备份覆盖原始文件
        if cp "$BACKUP_FILE" "$HELPERS_FILE"; then
          rm -f "$BACKUP_FILE"
        else
          echo "cp failed: backup kept at $BACKUP_FILE" >&2
        fi
      fi
    }
    ```

  - **验证方法**：手动构造步骤 1 cp 备份失败场景（如 `chmod 000 "$HELPERS_FILE"`），运行 selftest，期望原始文件**不被清空**（cleanup 检测到空备份不执行恢复）。
  - **P2 分级依据**：v5.25 既有问题（非 v5.26 新增），概率极低，git 可恢复。defer v5.27。

  #### 4.3.4 trap 信号处理可靠性审查 ✅ 安全（沿用 v5.25）

  - **位置**：line 43 `trap cleanup EXIT INT TERM HUP`
  - **事实**：trap 覆盖 EXIT + INT/TERM/HUP，与 v5.25 一致。
  - **审查**：
    1. **信号覆盖**：EXIT（正常退出）+ INT（Ctrl+C）+ TERM（kill）+ HUP（终端关闭）。未覆盖 SIGKILL（不可捕获，不可避免）。
    2. **trap 二次调用安全性**：步骤 4 显式调用 `cleanup` 后，`BACKUP_FILE` 已被删除。脚本继续执行到末尾 exit 0，trap EXIT 再次调用 cleanup——`[ -f "$BACKUP_FILE" ]` 为 false，cleanup 空操作。**安全**。
    3. **trap 注册时机**：line 43 在变量定义（line 25-27）之后注册。无窗口风险（变量未定义时 trap 不会触发 cleanup）。
    4. **INT 信号期间的 cleanup 递归**：若 cleanup 执行期间收到 SIGINT，trap 不会重入（bash trap 在执行期间不会被同类型信号中断）。但若 cleanup 内 `cp` 耗时较长，SIGTERM 可能在 cp 期间到达——bash 会在 cp 完成后处理信号。**无递归风险**。
  - **结论**：trap 信号处理可靠，与 v5.25 一致。

  #### 4.3.5 set +e / set -e 切换审查 ✅ 安全（沿用 v5.25）

  - **位置**：line 61-64 `set +e` / `set -e`
  - **事实**：与 v5.25 一致，`set +e` 允许 verify 脚本 exit 1 不终止 selftest，`EXIT_CODE=$?` 捕获退出码，`set -e` 重新启用。
  - **结论**：安全，v5.25 已审核。

  #### 4.3.6 set -u 未定义变量审查 ✅ 安全

  - **事实**：所有变量（`SCRIPT_DIR` / `REPO_ROOT` / `HELPERS_FILE` / `BACKUP_FILE` / `VERIFY_SCRIPT` / `EXIT_CODE`）在使用前均赋值。
  - **结论**：无未定义变量引用。

- **结论**：selftest 脚本 sed 改动安全（P2-CORR-NEW-1 闭合），trap 信号处理可靠。但 cleanup() cp 失败后仍删除备份（P2-V26-SEC-1，v5.26 修复引入回归）+ 步骤 1 备份失败时 cleanup 可能用空备份覆盖原始文件（P2-V26-SEC-2，v5.25 既有问题）。两项均属 fail-safe 设计（verify 脚本 + git 兜底），defer v5.27。

### §4.4 EditorPage.test.tsx TC-5 文案断言审查 ✅ 实现安全

- **位置**：[`web/src/EditorPage.test.tsx:668-699`](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.test.tsx#L668-L699)
- **事实**：v5.26 新增 TC-5 测试，验证 AI 计划生成失败时 `setLastError` 文案显式含「失败」+「重试」两个关键词。

  ```tsx
  const errorEl = await screen.findByText(/AI 计划生成失败/);
  expect(errorEl.textContent).toContain("失败");
  expect(errorEl.textContent).toContain("重试");
  ```

- **安全审查**：
  1. **敏感信息泄露评估**：
     - 测试使用 `mockGetAIPlanLightweightStatus.mockResolvedValue({ status: "failed", last_error: "LLM timeout" })`——`last_error` 是合成的 "LLM timeout"，非真实用户数据。
     - 测试断言只检查文案含「失败」+「重试」关键词，不打印 `last_error` 内容到测试输出。
     - 生产代码 `EditorPage.tsx:1177` 的 `setLastError(`AI 计划生成失败：${last_error || "未知错误"}，可重试`)` 将 `last_error` 显示给用户——这是既有行为，v5.26 未变更。
     - **结论**：无敏感信息泄露。
  2. **输入验证**：
     - 测试输入是 mock 数据，无用户输入参与。
     - `toContain` 断言是字符串包含检查，无注入风险。
     - **结论**：无输入验证问题。
  3. **认证/授权边界**：
     - 测试不涉及认证/授权逻辑，纯前端文案断言。
     - **结论**：无认证/授权问题。
  4. **fake timers 清理**：
     - line 687 `vi.useFakeTimers()` → line 691 `vi.useRealTimers()`——在断言前切回 real timers，避免影响 `findByText` 的 waitFor 轮询。
     - 与既有 sibling 测试（line 655-660）模式一致。
     - **结论**：fake timers 清理正确。
  5. **文案契约安全意义**：
     - 「重试」关键词引导用户在失败后重试，而非放弃操作——UX 改进。
     - 若文案被误删「，可重试」后缀，用户可能误以为失败是终态，导致体验下降——但非安全问题。
     - **结论**：文案契约是 UX 问题，非安全问题。
- **结论**：TC-5 测试实现安全。无敏感信息泄露，无输入验证问题，fake timers 清理正确。

### §4.5 跨切片累积系统性问题审查 ✅ 无新漏洞

- **OWASP Top 10 对照**：
  - **A03:2021 注入**：sed 模式用单引号包裹纯字面量，无变量插值，无注入风险（§4.3.1 已审查）。
  - **A07:2021 认证失败**：v5.26 无认证代码变更（仅测试代码 + 脚本）。
  - **A09:2021 日志监控失败**：`log.SetOutput` 捕获是测试行为，t.Cleanup 恢复，不影响生产日志（§4.1 已审查）。
  - **其他 OWASP 类别**：v5.26 无生产代码变更，不涉及。
- **输入验证**：
  - 测试输入均为合成 mock 数据（`strings.Repeat("X", 600)` / `{ status: "failed", last_error: "LLM timeout" }`）。
  - 脚本输入为硬编码路径 + mktemp 随机路径，无用户可控内容。
  - **结论**：无输入验证风险。
- **最小权限**：
  - 脚本使用 `mktemp` 创建临时文件（权限 0600），无提权操作。
  - 测试代码在测试环境运行，无生产权限。
  - **结论**：最小权限满足。
- **敏感信息泄露**：
  - logBuf 捕获内容为合成数据（600 个 'X'），无真实用户数据。
  - 测试失败时 t.Fatalf 打印 logStr，但内容是合成的。
  - 前端测试断言不打印 last_error 内容。
  - **结论**：无敏感信息泄露。
- **认证/授权边界**：
  - v5.26 无认证/授权代码变更。
  - 既有 `TestGetAIPlanStatusUnauth` / `TestGetAIPlanStatusCrossProject` 等认证测试未被修改。
  - **结论**：无认证/授权边界问题。
- **安全配置**：
  - `set -euo pipefail` 维持。
  - trap 信号覆盖维持 EXIT INT TERM HUP。
  - 无新增配置文件或环境变量。
  - **结论**：安全配置无变化。
- **既有基线沿用**（非本轮新增，记录用于跨版本追踪）：
  - UTF-8 字节截断：v5.21 P2-SEC-1 引入，v5.25 helper 沿用，v5.26 测试验证截断生效。属可读性问题，非安全问题。
  - store.go:88 注释 `≤500 字符` 与实际 514 字符上限不一致：v5.15 既有注释。属文档一致性问题，非安全问题。
  - P2-SAFE-3（CI 集成缺失）：项目级决策延续。
- **结论**：跨切片累积审查无新漏洞。v5.26 改动性质为测试代码补充 + 脚本健壮性修复，未引入新的攻击面。

---

## §5 与 v5.25 基线对比

| 维度 | v5.25 基线 | v5.26 审核结果 |
|------|-----------|--------------|
| P0（阻塞发布） | 0 | 0 |
| P1（必须修复） | 0 | 0 |
| P2（建议修复） | 2 项 defer v5.26 + 1 项评估延续 | 2 项闭合（P2-CORR-NEW-1 完全闭合 / P2-CORR-NEW-2 部分闭合）+ 2 项新发现 defer v5.27 + 1 项评估延续 |
| 已闭合项 | — | P2-CORR-NEW-1（sed 精确匹配）/ P2-CORR-NEW-2（部分闭合——cp 检测已加但备份仍被删除） |
| 评估延续 | P2-SAFE-3（CI 集成缺失） | P2-SAFE-3（延续） |
| 新发现 | P2-CORR-NEW-1 / P2-CORR-NEW-2 | P2-V26-SEC-1（cleanup 删除备份回归）/ P2-V26-SEC-2（空备份覆盖原始文件） |

### §5.1 v5.25 登记项闭合状态

| v5.25 登记 ID | v5.26 处置 | 闭合状态 |
|---------------|-----------|---------|
| P2-CORR-NEW-1（selftest tail 假设首行是 build tag） | v5.26 改为 `sed '/^\/\/go:build test$/d'` 精确匹配整行 | ✅ 完全闭合 |
| P2-CORR-NEW-2（cleanup 未检测 cp 失败） | v5.26 新增 `if ! cp ...; then echo ...; fi` 检测 | ⚠️ 部分闭合——检测已加但 rm -f 仍执行导致备份被删除，反而比 v5.25 set -e 意外保留备份更差。新登记 P2-V26-SEC-1 defer v5.27 |
| P2-SAFE-3（CI 集成缺失） | 评估跳过（N/A）：项目无 CI 配置 | ⚠️ 评估延续（项目级决策，非本轮闭合） |

### §5.2 v5.26 新发现问题详情

#### P2-V26-SEC-1 — cleanup() cp 失败后仍删除备份（v5.26 修复引入回归）

- **位置**：[`scripts/verify_no_test_helpers_selftest.sh:35-40`](file:///e:/Qin/ai/new_docket_cut/scripts/verify_no_test_helpers_selftest.sh#L35-L40)
- **事实**：v5.26 在 cleanup() 中新增 `if ! cp "$BACKUP_FILE" "$HELPERS_FILE"; then echo "..."; fi` 检测 cp 失败。但 `rm -f "$BACKUP_FILE"` 在 if 块之后，**无论 cp 成功或失败都会执行**。
- **与 v5.25 行为对比**：
  - v5.25：cp 失败 → `set -e` 触发 → cleanup 退出 → `rm -f` **未执行** → 备份意外保留（可手动恢复）
  - v5.26：cp 失败 → `if ! cp` 捕获（set -e 被 if 条件禁用）→ echo 诊断 → `rm -f` **执行** → 备份被删除（无法恢复）
- **影响**：低。cp 失败概率低；fail-safe（verify 脚本 + git 兜底）。
- **复现依据**：手动构造 cp 失败（如 `chmod 000 "$BACKUP_FILE"`），运行 selftest，观察 BACKUP_FILE 在 cleanup 后是否被删除。
- **修复建议**：将 `rm -f` 移入 cp 成功分支：

  ```bash
  if cp "$BACKUP_FILE" "$HELPERS_FILE"; then
    rm -f "$BACKUP_FILE"
  else
    echo "cp failed: backup kept at $BACKUP_FILE for manual recovery" >&2
  fi
  ```

- **验证方法**：构造 cp 失败场景，运行 selftest，期望 BACKUP_FILE **被保留**（不删除）。
- **P2 分级依据**：fail-safe（verify 脚本 + git 兜底），概率低。但 v5.26 修复引入了比 v5.25 更差的行为（备份从「意外保留」变为「必然删除」），应尽快修复。defer v5.27。

#### P2-V26-SEC-2 — 步骤 1 备份失败时 cleanup 可能用空备份覆盖原始文件（v5.25 既有问题）

- **位置**：[`scripts/verify_no_test_helpers_selftest.sh:48`](file:///e:/Qin/ai/new_docket_cut/scripts/verify_no_test_helpers_selftest.sh#L48)
- **事实**：步骤 1 `cp "$HELPERS_FILE" "$BACKUP_FILE" || { echo "..."; cleanup; exit 1; }` 中，若 cp 备份失败，BACKUP_FILE 是 mktemp 创建的空文件。cleanup 调用 `cp "$BACKUP_FILE" "$HELPERS_FILE"` 会将空文件覆盖原始 `store_test_helpers.go`。
- **与 v5.25 对比**：v5.25 步骤 1 无 `||` 错误处理，但 `set -e` 触发退出后 trap cleanup 同样会执行——**v5.25 已存在此问题**，v5.26 显式化了错误处理路径但未修复底层问题。
- **影响**：极低。需 cp 备份失败（磁盘满 / 文件不存在 / 权限问题）；git 可恢复。
- **复现依据**：手动构造步骤 1 cp 失败（如 `chmod 000 "$HELPERS_FILE"`），运行 selftest，观察 `store_test_helpers.go` 是否被清空。
- **修复建议**：cleanup 应验证备份非空：

  ```bash
  if [ -f "$BACKUP_FILE" ] && [ -s "$BACKUP_FILE" ]; then
    # -s 检查文件非空，防止空备份覆盖原始文件
    ...
  fi
  ```

- **验证方法**：构造步骤 1 cp 失败场景，运行 selftest，期望原始文件**不被清空**。
- **P2 分级依据**：v5.25 既有问题（非 v5.26 新增），概率极低，git 可恢复。defer v5.27。

---

## §6 结论

### §6.1 问题计数

| 严重度 | 数量 | 详情 |
|--------|------|------|
| P0（阻塞发布） | 0 | — |
| P1（必须修复） | 0 | — |
| P2（建议修复） | 2 项新发现 defer v5.27 + 1 项评估延续 | P2-V26-SEC-1（cleanup 删除备份回归）/ P2-V26-SEC-2（空备份覆盖原始文件）/ P2-SAFE-3（CI 集成延续） |

### §6.2 各改动点安全审查结论

| 改动点 | 安全结论 | 残留风险 |
|--------|---------|---------|
| TestPanicPathLogTruncation（TC-1 log.SetOutput 捕获） | ✅ 实现安全——串行测试无竞态，t.Cleanup 恢复时机正确，logBuf 内容为合成数据 | 无 |
| TestMarshalFailureLastErrorTruncation TC-2（truncateForLog 单元断言） | ✅ 实现安全——纯函数调用，无副作用 | 无 |
| TestShutdownCtxCheckAllFourPaths（行扫描 + 跳过注释） | ✅ 实现安全——os.ReadFile 固定路径无遍历风险，注释跳过逻辑正确 | 内联注释盲区属测试准确性观察（非安全） |
| selftest.sh sed 精确匹配（P2-CORR-NEW-1 闭合） | ✅ 安全——单引号字面量无注入风险 | 无 |
| selftest.sh cleanup() cp 检测（P2-CORR-NEW-2 部分闭合） | ⚠️ 检测已加但备份仍被删除——v5.26 修复引入回归 | P2-V26-SEC-1 |
| selftest.sh 步骤 1 备份错误处理 | ⚠️ 显式化错误处理但 cleanup 可能用空备份覆盖原始文件 | P2-V26-SEC-2（v5.25 既有） |
| selftest.sh trap 信号处理 | ✅ 安全——EXIT INT TERM HUP 覆盖完整，二次调用安全 | 无（SIGKILL 不可避免） |
| EditorPage.test.tsx TC-5（文案关键词断言） | ✅ 实现安全——合成 mock 数据无敏感信息泄露 | 无 |
| 跨切片累积审查 | ✅ 无新漏洞——v5.26 无生产代码变更 | 无 |

### §6.3 出场门槛

- **v5.26 tag 门槛**：✅ **通过**
  - 0 P0：无阻塞发布问题
  - 0 P1：无必须修复问题
  - 2 项 P2 新发现：均属 fail-safe 设计（verify 脚本 + git 双重兜底），不阻塞 tag
  - 1 项 P2 评估延续：P2-SAFE-3（项目无 CI 配置）属项目级决策，非本轮范围

### §6.4 v5.27 待办登记

| ID | 严重度 | 描述 | 关联文件 |
|----|--------|------|---------|
| P2-V26-SEC-1 | P2 | selftest.sh `cleanup()` cp 失败后仍执行 `rm -f` 删除备份——v5.26 修复引入回归，备份从「v5.25 意外保留」变为「必然删除」 | `scripts/verify_no_test_helpers_selftest.sh:35-40` |
| P2-V26-SEC-2 | P2 | selftest.sh 步骤 1 备份失败时 cleanup 可能用空备份覆盖原始文件——v5.25 既有问题，v5.26 显式化但未修复 | `scripts/verify_no_test_helpers_selftest.sh:48` |
| P2-SAFE-3（延续） | P2 | `verify_no_test_helpers_in_prod.sh` 未集成 CI workflow（项目无 CI 配置，AGENTS.md 文档说明手动运行） | CI 配置 |

---

**审核结论**：v5.26 本轮改动从安全维度审查**未发现 P0/P1 问题**。TestPanicPathLogTruncation 的 `log.SetOutput` 全局状态在串行测试下无竞态、t.Cleanup 恢复时机正确、logBuf 内容为合成数据无敏感信息泄露；sed 精确匹配模式用单引号包裹无命令注入风险（P2-CORR-NEW-1 完全闭合）；EditorPage TC-5 文案断言无安全风险。但 selftest.sh `cleanup()` 的 cp 失败检测修复（P2-CORR-NEW-2）存在回归——`rm -f "$BACKUP_FILE"` 在 cp 失败后仍执行，导致备份被删除，反而比 v5.25 的 `set -e` 意外保留备份更差（P2-V26-SEC-1 defer v5.27）；步骤 1 备份失败时 cleanup 可能用空备份覆盖原始文件（P2-V26-SEC-2，v5.25 既有问题 defer v5.27）。两项 P2 均属 fail-safe 设计（verify 脚本 + git 双重兜底），不阻塞 tag。

**建议处置**：

- v5.26 tag：可发布（0 P0 / 0 P1）
- v5.27 待办：2 项新发现 P2 + 1 项评估延续 P2

---

**审核人**：对抗审核员（安全维度）
**审核时间**：2026-07-22
