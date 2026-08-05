# v5.24 对抗审核报告 — 安全维度

- **版本**：v5.24（阶段 1-2 改动）
- **审核维度**：安全（参照 `docs/superpowers/audit-checklist.md` §2.1 安全维度 5 项 + `security-and-hardening` 专项）
- **审核方法**：`codex-engineering-workflows` 主工作流「代码审核与 Bug 修复」阶段 2「结构化审核」叠加 `security-and-hardening` 专项；分级问题严格按 P0/P1/P2 输出代码位置、事实、影响、复现依据、修复建议、验证方法；推测不得写成已确认 Bug；既有问题（非本次引入）放入 §3 末尾「既有基线问题」小节
- **审核范围**：v5.24 阶段 1-2 改动的 11 项文件（详见 §2.1）
- **审核人**：codex-engineering-workflows code-review-bugfix（对抗审核员）
- **审核时间**：2026-07-21
- **结果汇总**：**0 P0 / 0 P1 / 4 P2**（3 项新发现 + 1 项既有基线）

---

## §1 工作流理由

本次审核采用 `codex-engineering-workflows` 主工作流「代码审核与 Bug 修复」叠加 `security-and-hardening` 专项。

理由：

1. v5.24 是 v5.23 五维度审核登记的 ~18 项 P2 defer 的收尾版本（阶段 1-2 实施 P2-SEC-1、P2-CORR-2、P2-TC-COV-2/5/6/7/9/10、P2-DOC-2、PERF-P2-4、P2-TC-COV-3/8 共 11 项），与 code-review-bugfix 工作流「审核 + 修复 + 回归」契合。
2. 改动核心是 P2-SEC-1（panic 日志截断）+ P2-CORR-2（marshal 失败路径补 shutdownCtx 检查）+ P2-TC-COV-3（新增 SEC-22-1 主动守卫脚本），均直接关联安全维度；其他改动（测试覆盖强化、文档同步、benchmark 数据）需从 SQL 注入、敏感信息泄漏、生产二进制污染、shell 脚本注入等维度做对抗审查。
3. 工作流要求「分级问题：每个问题必须写代码位置、事实、影响、复现依据、修复建议和验证方法；推测不得写成已确认 Bug；既有问题单独列出」——本报告严格按此格式输出。

---

## §2 审核范围

### §2.1 改动文件清单（11 项）

| # | 文件 | 行号 | 关联登记 | 类型 |
|---|------|------|---------|------|
| 1 | `internal/api/ai_plan_shutdown_test.go` | 16-32 (import), 279-380 (新增测试) | P2-CORR-2 | 测试代码 |
| 2 | `internal/api/ai_plan_async_test.go` | 11-24 (import), 334-344 (强断言), 420-427 (全等断言), 703-789 (新增测试) | P2-TC-COV-5/9/2 | 测试代码 |
| 3 | `internal/api/ai_plan_cleanup_test.go` | 16-29 (import), 309-325 (日志强断言), 358-400 (边界测试) | P2-TC-COV-6/7 | 测试代码 |
| 4 | `internal/api/api.go` | 5975-5982 (P2-SEC-1), 6037-6044 (P2-CORR-2) | P2-SEC-1, P2-CORR-2 | 生产代码 |
| 5 | `web/src/EditorPage.test.tsx` | 782-791 | P2-TC-COV-10 | 前端测试注释 |
| 6 | `CHANGELOG.md` | 5-8 | P2-DOC-2 | 文档（HTML 注释） |
| 7 | `web/vite.config.ts` | 12-22 | PERF-P2-4 | 配置注释 |
| 8 | `docs/perf/vitest-singlefork-benchmark.md` | 全文件（133 行） | PERF-P2-4 | 新增文档 |
| 9 | `web/package.json` | 10 | P2-TC-COV-8 | 测试脚本 |
| 10 | `AGENTS.md` | 154-165 | P2-TC-COV-3/8 | 文档 |
| 11 | `scripts/verify_no_test_helpers_in_prod.sh` | 全文件（52 行） | P2-TC-COV-3 / SEC-22-1 主动守卫 | 新增 shell 脚本 |

### §2.2 安全维度审查覆盖表

| 维度 | 覆盖情况 |
|------|---------|
| SQL 注入 | ✅ 本轮无新增 SQL 查询；既有 `seedFailedAIPlansForTest` multi-row INSERT 参数化已在 v5.23 §3.4 闭合；`verify_no_test_helpers_in_prod.sh` 不执行 SQL |
| 敏感信息泄漏 | ⚠️ P2-SEC-1 panic 日志截断已修复（line 5975-5982）；P2-CORR-2 marshal 失败路径 merr.Error() 未截断（见 §3.2 P2-SEC-3）；既有 uerr 日志未截断（见 §3.5 P2-LOG-1） |
| 输入验证 | ✅ 本轮无新增用户输入端点；P2-CORR-2 仅补 shutdownCtx 检查，未变更输入校验链 |
| 认证授权 | ✅ 本轮无路由变更；既有 `authed.POST` requireAuth 中间件保留 |
| 生产二进制污染 | ✅ SEC-22-1 build tag 隔离已 v5.23 闭合；P2-TC-COV-3 新增 `verify_no_test_helpers_in_prod.sh` 主动守卫脚本，但 CI 集成缺失（见 §3.3 P2-SAFE-3） |
| 依赖漏洞 | ✅ `web/package.json` 仅新增 npm script，未新增依赖；`go.mod` 未变更 |
| 会话安全 | ✅ 本轮无 cookie/session 改动 |
| Shell 脚本安全 | ⚠️ `verify_no_test_helpers_in_prod.sh` mktemp/trap 跨平台兼容性与信号覆盖（见 §3.4 P2-SHELL-1） |

---

## §3 审核结果

### §3.1 P2-SEC-1 — panic 日志截断修复审查 ✅ 修复正确

- **位置**：[`internal/api/api.go:5975-5982`](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5975-L5982)
- **事实**：v5.23 P2-SEC-1 登记的「既有 panic 日志未截断」问题已在 v5.24 修复：

  ```go
  // v5.24 P2-SEC-1: 既有 panic 日志未截断，与 panicMsg 截断逻辑（下方 line 5985-5987）不一致。
  panicLogMsg := fmt.Sprintf("%v", r)
  if len(panicLogMsg) > 500 {
      panicLogMsg = panicLogMsg[:500] + "...(truncated)"
  }
  log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, panicLogMsg)
  ```

- **安全审查**：
  1. **4MB 响应体泄漏风险已消除**：截断逻辑在 `log.Printf` 之前执行，4MB 字符串被截断为 500 字符 + "...(truncated)" 后缀（14 字符），总长 514 字符。LLM client panic 的 `r`（含 4MB 响应体场景）不再原样写入日志文件。
  2. **截断逻辑正确性**：`len(panicLogMsg) > 500` 严格大于，`panicLogMsg[:500]` 取前 500 字符（Go 切片语法正确，基于字节计数，对 UTF-8 多字节字符可能在字符中间截断但无安全影响）。拼接后缀后总长 514 字符，与 `TestPanicPathLastErrorTruncation` 断言（line 342-344：`len(plan.LastError) > 514` 失败）口径一致。
  3. **与 panicMsg 截断一致性**：基本一致但语义略有差异：
     - `panicLogMsg`（line 5978-5981）：截断 `r` 字符串本身至 500 字符 + 后缀 = 514 字符
     - `panicMsg`（line 5991-5994）：截断 `"internal panic: " + r` 整体至 500 字符 + 后缀 = 514 字符（其中前缀 16 字符，r 内容仅保留 484 字符）
     - 两者都把日志/DB 输出限制在 514 字符上限，安全等价；语义差异（panicLogMsg 保留更多 r 内容）不影响安全。
  4. **`fmt.Sprintf("%v", r)` 内存安全**：对 4MB 响应体，`fmt.Sprintf` 会分配 4MB 字符串，但截断后 `panicLogMsg[:500]` 创建新字符串头，原 4MB 字符串可被 GC 回收。瞬时内存峰值 4MB，可接受（与 LLM 响应体本身同等量级）。
  5. **测试覆盖**：v5.24 P2-TC-COV-2（`TestPanicPathUpdateAIPlanResultErrorLogged` line 703-789）验证 panic 路径日志含 panic 消息（断言 3：`strings.Contains(logStr, "test panic for uerr coverage")`）。该测试 panic message 长度 27 字符不触发截断，**未验证截断在日志路径的实际生效**——但 v5.21 `TestPanicPathLastErrorTruncation`（line 267-345）已验证 panicMsg 截断至 514 字符，且 P2-SEC-1 截断逻辑与 panicMsg 截断逻辑同源，可认为间接覆盖。
- **结论**：P2-SEC-1 修复正确，v5.23 §3 登记的「既有 panic 日志未截断」问题已闭合。4MB 响应体不再泄漏到日志文件。

### §3.2 P2-CORR-2 — marshal 失败分支 shutdownCtx 检查审查 ✅ 修复正确，但发现 P2-SEC-3 残留风险

- **位置**：[`internal/api/api.go:6037-6048`](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L6037-L6048)
- **事实**：v5.23 P2-CORR-2 登记的「marshal 失败路径缺 shutdownCtx 检查（与其他 3 处路径不一致）」已在 v5.24 修复：

  ```go
  if merr != nil {
      // v5.24 P2-CORR-2: 与 panic/LLM 错误/成功 3 处路径一致，marshal 失败也检查 shutdownCtx。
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

- **安全审查**：
  1. **shutdownCtx 检查正确性**：条件 `s.shutdownCtx != nil && s.shutdownCtx.Err() != nil` 与 panic 路径（line 5985）、LLM 错误路径（line 6011）、成功路径（line 6031）完全一致。4 处路径模式统一，防御性深度闭合。
  2. **TOCTOU 窗口说明**：注释（line 6039-6040）正确说明「实际 TOCTOU 窗口被上方 success-path 检查（line 6031-6034）消除」——若 shutdownCtx 已取消，success-path 检查会 return，永远到不了 marshal 失败路径。本修复属「防御性深度 + 4 处路径一致性」，非修复实际可触发 bug，与 P2-CORR-2 登记描述一致。
  3. **merr 错误消息内容审查**：`merr` 是 `json.Marshal` 返回的 `error`，通常是 `*json.UnsupportedValueError`（如 NaN/Inf）或 `*json.MarshalerError`。错误消息形如 `"json: unsupported value: NaN"`，含 Go 类型名（如 `llm.PlanOutput`）和字段名（如 `AtSec`）。这些是 Go 反射信息，**不属于敏感数据**（无用户数据/凭据/密钥）。
  4. **log.Printf 输出审查**：`log.Printf("... UpdateAIPlanResult failed (planID=%d): %v", planID, uerr)` 输出 `planID`（int64，无敏感数据）+ `uerr`（database/sql 包装的 SQLite error，不含连接字符串/凭据，SQLite 是嵌入式数据库无网络凭据）。与 v5.23 P2-NEW-2 审查结论一致，无敏感信息泄漏。
  5. **测试覆盖**：`TestMarshalFailureWritesFailedStatus`（line 302-380）验证 marshal 失败路径写入 status='failed' + last_error 含 "marshal plan output: " 前缀 + "NaN" 子串。测试覆盖正向行为，但未验证 shutdownCtx 取消时跳过写入的分支（TOCTOU 窗口无法精确模拟，见测试注释 line 286-291）。
- **结论**：P2-CORR-2 修复正确，4 处路径 shutdownCtx 检查一致。但发现残留风险 P2-SEC-3（见下）。

### §3.3 P2-TC-COV-2 — st.Close() 后 UpdateAIPlanResult 测试审查 ✅ 测试安全，无副作用泄漏

- **位置**：[`internal/api/ai_plan_async_test.go:716-789`](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_async_test.go#L716-L789)（`TestPanicPathUpdateAIPlanResultErrorLogged`）
- **事实**：测试策略——mockLLMClient delay=100ms + panicMsg，POST 后立即关闭 st（不调 BeginShutdown），让 goroutine 进入 defer recover() 路径，调用 UpdateAIPlanResult 失败（db 已关，sql.ErrConnDone），验证日志含 "UpdateAIPlanResult failed after panic"。
- **安全审查**：
  1. **st.Close() 后调用 UpdateAIPlanResult 安全性**：`database/sql` 处理已关连接返回 `sql.ErrConnDone` error，**不触发 panic**。`defer recover()` 兜底保护即使二次 panic 也不会击穿 goroutine 边界。测试设计安全。
  2. **测试副作用审查**：
     - `log.SetOutput(&logBuf)` + `log.SetFlags(0)` 是全局状态污染，但 `t.Cleanup(func() { log.SetOutput(origOut); log.SetFlags(origFlags) })` 正确恢复。Go testing 默认串行运行同一 package 内测试，无并行污染风险。
     - `st.Close()` 关闭 store：测试函数返回时 store 不再使用，无副作用。但若 goroutine 在测试函数返回后仍在运行（mock delay > 测试 timeout），可能写入已关 store 触发 log.Printf——本测试 mock delay=100ms，3s 轮询窗口足够 goroutine 完成，无残留风险。
     - `httptest.Server` 通过 `testServerWithLLM` helper 的 `t.Cleanup(srv.Close)` 正确清理（v5.21 既有 helper）。
  3. **测试断言强度审查**：
     - 断言 1：`strings.Contains(logStr, "UpdateAIPlanResult failed after panic")` ✅ 验证 P2-NEW-2 修复的 uerr 分支
     - 断言 2：`strings.Contains(logStr, "planID=")` ✅ 验证 log.Printf 格式串含 planID
     - 断言 3：`strings.Contains(logStr, "test panic for uerr coverage")` ✅ 验证 panic 消息进入日志（27 字符，不触发 P2-SEC-1 截断）
     - 断言 4：`!strings.Contains(logStr, "panic during shutdown")` ✅ 反向断言验证未走 shutdownCtx skip 路径
     - **覆盖盲区**：测试 panic message 长度 27 字符，**未验证 P2-SEC-1 截断在 panic 日志路径的实际生效**。建议未来补一个 > 500 字符 panic message 的日志截断测试（与 `TestPanicPathLastErrorTruncation` 互补，前者验证 DB last_error 截断，后者验证 log.Printf 截断）。
  4. **潜在问题**：测试通过 `log.SetOutput` 捕获全局 log 标准库输出。若 `runAIPlanGeneration` 内部使用其他 logger（如 `s.d.Logger` 或自定义 log），断言会失败。但代码审查确认 `api.go:5982, 5998, 6025, 6046, 6051` 均使用标准库 `log.Printf`，断言有效。
- **结论**：P2-TC-COV-2 测试安全，无副作用泄漏。st.Close() 后 UpdateAIPlanResult 调用由 database/sql 返回 error 处理，无 panic 风险。

### §3.4 verify_no_test_helpers_in_prod.sh — Shell 脚本安全审查 ✅ 无注入风险，发现 P2-SHELL-1 兼容性问题

- **位置**：[`scripts/verify_no_test_helpers_in_prod.sh`](file:///e:/Qin/ai/new_docket_cut/scripts/verify_no_test_helpers_in_prod.sh)（全文件 52 行）
- **事实**：脚本流程——`set -euo pipefail` 启用严格模式 → `mktemp -t videoeditor_prod_XXXXXX` 创建临时二进制路径 → `go build -o "$TMP_BIN" ./cmd/server` 构建生产二进制 → `go tool nm "$TMP_BIN" | grep -E 'DBExecForTest|DBQueryRowForTest'` 扫描符号 → `trap 'rm -f "$TMP_BIN"' EXIT` 清理临时文件。
- **安全审查**：
  1. **命令注入审查**：
     - `SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"` —— `${BASH_SOURCE[0]}` 是脚本路径，由调用者控制。若攻击者控制脚本路径（如通过 symlink），`cd` 会跟随 symlink，但 `pwd` 返回物理路径。脚本路径在 CI/本地环境通常可信，无注入面。
     - `REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"` —— `$SCRIPT_DIR` 已是可信路径，`..` 是固定字符串，无注入。
     - `go build -o "$TMP_BIN" ./cmd/server` —— `$TMP_BIN` 是 mktemp 生成的随机路径，攻击者无法控制；`./cmd/server` 是固定字符串，无注入。
     - `go tool nm "$TMP_BIN" 2>/dev/null | grep -E 'DBExecForTest|DBQueryRowForTest' || true` —— `$TMP_BIN` 可信，grep 模式固定字符串转义，无注入。
     - **结论**：无命令注入风险。
  2. **mktemp 使用安全性**：
     - `mktemp -t videoeditor_prod_XXXXXX` 创建临时文件，mktemp 内部使用原子 `O_CREAT|O_EXCL` 系统调用，无 race condition（无符号链接攻击风险）。
     - **跨平台兼容性问题**：`-t` 选项在 GNU mktemp（Linux coreutils）和 BSD mktemp（macOS）行为不一致：
       - GNU mktemp：`-t template` 在 `$TMPDIR` 下创建（但 `-t` 已 deprecated，推荐 `--tmpdir`）；某些旧版本 GNU mktemp 要求 `-t` 后跟完整 template 含 XXXXXX，否则报错
       - BSD mktemp：`-t prefix` 是前缀模式，创建 `$TMPDIR/prefix.XXXXXX`
     - 在 Windows Git Bash / WSL 环境下，mktemp 实现取决于发行版，行为可能不一致
     - **建议改进**：使用 `mktemp` 不带 `-t`，依赖 `$TMPDIR` 默认行为，跨平台一致（见 P2-SHELL-1）
  3. **trap 清理完整性**：
     - `trap 'rm -f "$TMP_BIN"' EXIT` 覆盖 EXIT 信号，bash 中 EXIT trap 在脚本正常退出和被信号终止（除 `kill -9`）时都会执行
     - **未覆盖 INT/TERM/HUP 信号**：若脚本被 Ctrl+C（SIGINT）或 `kill`（SIGTERM）中断，bash 默认行为是退出并触发 EXIT trap，所以临时文件会被清理。但某些 shell 实现可能不触发 EXIT trap 在信号终止时——为防御性深度，建议补充 `trap '...' EXIT INT TERM HUP`
     - **实际影响**：临时二进制文件约 10-30MB，残留风险是磁盘占用，非安全风险
  4. **set -euo pipefail 严格模式**：
     - `-e`：未检查的命令失败立即退出
     - `-u`：未定义变量引用报错
     - `-o pipefail`：管道失败传播（`go tool nm | grep` 若 grep 无匹配返回 1，pipefail 会让管道返回 1，但脚本用 `|| true` 兜底）
     - **结论**：严格模式启用正确
  5. **SEC-22-1 主动守卫有效性验证**：
     - 脚本主动构建生产二进制（`go build` 无 `-tags test`）并扫描符号，不依赖编译期 fail-fast
     - `go tool nm` 列出二进制所有符号，`grep -E 'DBExecForTest|DBQueryRowForTest'` 精确匹配两个测试辅助方法
     - 若 `//go:build test` tag 被误删，`DBExecForTest` 会编译进二进制，脚本 exit 1
     - **结论**：脚本逻辑正确，主动守卫有效
- **结论**：脚本无命令注入风险，SEC-22-1 主动守卫逻辑正确。发现 P2-SHELL-1（mktemp 跨平台兼容性 + trap 信号覆盖）。

### §3.5 P2-SAFE-2 评估结论 — P2-TC-COV-3 部分覆盖 SEC-22-1 CI 主动守卫需求

- **位置**：`scripts/verify_no_test_helpers_in_prod.sh` + CI 配置（仓库内未见）
- **事实**：v5.23 P2-SAFE-2 登记的需求是「SEC-22-1 build tag 缺 CI 主动守卫，依赖被动 fail-fast；评估是否补 `TestNoProductionCallerOfTestHelpers` 静态扫描测试」。v5.24 P2-TC-COV-3 的实现选择是新增 shell 脚本而非 Go 测试。
- **覆盖度评估**：
  1. ✅ **主动验证**：脚本主动构建生产二进制并扫描符号，不依赖编译期 fail-fast
  2. ✅ **自动化潜力**：脚本可通过 CI 调用，退出码 0/1 适合 CI gate
  3. ✅ **覆盖范围**：扫描整个二进制符号表，比 Go 测试扫描源码字符串更精确（`go tool nm` 看实际编译产物，源码扫描可能漏过反射字符串）
  4. ⚠️ **CI 集成缺失**：脚本本身可执行，但**仓库内未见 CI 配置文件（`.github/workflows/*.yml` / `.gitlab-ci.yml`）实际调用该脚本**。AGENTS.md:165 仅说明手动运行方式，未在 CI workflow 中添加自动执行步骤。
  5. ⚠️ **跨平台限制**：脚本使用 `#!/usr/bin/env bash`，在 Windows CI 上需通过 Git Bash 或 WSL 运行。AGENTS.md 文档未明确 Windows CI 的运行方式。
  6. ⚠️ **测试二进制变体未覆盖**：脚本仅验证 `./cmd/server` 的生产二进制。当前仓库只有 `./cmd/server`，覆盖充分；但若未来新增 `./cmd/cli` 等二进制，需扩展脚本参数。
- **结论**：P2-TC-COV-3 提供了主动守卫的脚本工具，**部分覆盖** P2-SAFE-2 需求——提供了工具但未自动化集成 CI。建议登记 v5.25 补 CI workflow 集成（见 §3.6 P2-SAFE-3）。

---

## §4 新发现问题详情

### P2-SEC-3 — marshal 失败路径 merr.Error() 未截断，与 panic/LLM 错误路径截断不一致

- **位置**：[`internal/api/api.go:6045`](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L6045)
- **关联修复**：P2-CORR-2（本轮新增 shutdownCtx 检查时未顺手补截断）
- **事实**：
  - P2-CORR-2 新增 shutdownCtx 检查后，marshal 失败路径调用：

    ```go
    s.d.Store.UpdateAIPlanResult(planID, "", "failed", "marshal plan output: "+merr.Error())
    ```

  - `merr.Error()` 未做 500 字符截断，与 panic 路径（line 5991-5994 对 panicMsg 截断）和 LLM 错误路径（line 6017-6020 对 errMsg 截断）不一致
  - 4 处错误路径截断一致性：

    | 路径 | 位置 | 截断 | 上限 |
    |------|------|------|------|
    | panic | line 5991-5994 | ✅ panicMsg 截断 500 + 后缀 14 = 514 | 514 |
    | LLM 错误 | line 6017-6020 | ✅ errMsg 截断 500 + 后缀 14 = 514 | 514 |
    | **marshal 失败** | line 6045 | ❌ merr.Error() 不截断 | 无上限 |
    | 成功 | line 6050-6052 | N/A（无 error） | N/A |

- **影响**：
  - `json.Marshal` 错误消息通常 < 200 字符（如 `"json: unsupported value: NaN"`），无实际触发路径
  - 但理论上若 `llm.PlanOutput` 或 `llm.PlanItem` 实现自定义 `MarshalJSON` 返回超长 error，可能超过 500 字符
  - 与 P2-SEC-1 修复的「4MB 响应体截断」防御性深度目标不一致——P2-SEC-1 截断 panic 日志，但 marshal 失败的 DB last_error 列无截断保护
- **复现依据**：理论场景。需 `llm.PlanOutput` 实现自定义 `MarshalJSON` 返回 > 500 字符 error。当前代码 `llm.PlanOutput` 是普通 struct 无自定义 MarshalJSON，`json.Marshal` 错误来自标准库，长度可控。
- **修复建议**：抽取共用 helper 统一所有错误路径截断：

  ```go
  // truncateForLog 截断字符串至 max 字符 + "...(truncated)" 后缀
  func truncateForLog(s string, max int) string {
      if len(s) > max {
          return s[:max] + "...(truncated)"
      }
      return s
  }
  ```

  marshal 失败路径改为：

  ```go
  marshalErr := truncateForLog("marshal plan output: "+merr.Error(), 500)
  if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", marshalErr); uerr != nil { ... }
  ```

  同时可重构 panic 路径（line 5991-5994）和 LLM 错误路径（line 6017-6020）使用同一 helper，消除 4 处截断逻辑重复。
- **验证方法**：新增测试 `TestMarshalFailureLastErrorTruncation`，构造自定义 `MarshalJSON` 返回 600 字符 error，断言 `len(plan.LastError) <= 514` 且 `strings.HasSuffix(plan.LastError, "...(truncated)")`。
- **P2 分级依据**：理论风险，无实际触发路径（当前 `llm.PlanOutput` 无自定义 MarshalJSON）。建议 v5.25 统一所有错误路径截断逻辑。

### P2-SAFE-3 — verify_no_test_helpers_in_prod.sh 未集成 CI workflow，P2-SAFE-2 仅部分闭合

- **位置**：CI 配置（仓库内未见 `.github/workflows/*.yml` 或 `.gitlab-ci.yml` 实际调用脚本）
- **关联登记**：v5.23 P2-SAFE-2（SEC-22-1 缺 CI 主动守卫）
- **事实**：
  - v5.24 P2-TC-COV-3 提供了 `scripts/verify_no_test_helpers_in_prod.sh` 主动验证脚本
  - AGENTS.md:165 文档说明手动运行方式：`bash scripts/verify_no_test_helpers_in_prod.sh`，期望 exit 0
  - 但**仓库内无 CI workflow 自动执行该脚本**——开发者需手动运行或 CI 单独配置
  - Glob 扫描 `.github/workflows/` 与 `.gitlab-ci.yml` 未见实际调用步骤
- **影响**：
  - 当前状态：依赖开发者手动运行脚本（AGENTS.md 文档指引）
  - 未来风险：若开发者从生产代码（如 `internal/api/api.go` 非 test 函数）调用 `st.DBExecForTest(...)`，CI 默认构建步骤（`go build ./cmd/server`）会编译失败 ✅ 被动 fail-fast 仍生效；但 `verify_no_test_helpers_in_prod.sh` 提供的主动守卫未自动化，开发者可能忘记运行
  - P2-SAFE-2 登记的「CI 主动守卫」需求仅部分闭合：工具就绪，自动化缺失
- **复现依据**：Glob `.github/workflows/*.yml` 与 `.gitlab-ci.yml` 确认无调用 `verify_no_test_helpers_in_prod.sh` 的步骤。
- **修复建议**：在 CI workflow 中添加步骤（以 GitHub Actions 为例）：

  ```yaml
  - name: Verify no test helpers in production binary
    run: bash scripts/verify_no_test_helpers_in_prod.sh
  ```

  若仓库无 CI 配置，建议在 AGENTS.md §测试命令中明确「提交前必跑」清单，包含该脚本。
- **验证方法**：CI 配置文件 grep `verify_no_test_helpers_in_prod` 应命中 1 处调用步骤。
- **P2 分级依据**：提供了工具但未自动化，当前依赖被动 fail-fast 仍安全。登记 v5.25 补 CI 集成。

### P2-SHELL-1 — verify_no_test_helpers_in_prod.sh mktemp -t 跨平台兼容性 + trap 信号覆盖不全

- **位置**：[`scripts/verify_no_test_helpers_in_prod.sh:27-28`](file:///e:/Qin/ai/new_docket_cut/scripts/verify_no_test_helpers_in_prod.sh#L27-L28)
- **事实**：
  1. **mktemp -t 跨平台兼容性**：
     - `TMP_BIN="$(mktemp -t videoeditor_prod_XXXXXX)"`
     - GNU mktemp（Linux coreutils）：`-t` 已 deprecated，行为是「在 `$TMPDIR` 下用 template 创建」；某些旧版本要求 `-t` 后跟完整 template 含 XXXXXX
     - BSD mktemp（macOS 默认）：`-t prefix` 是前缀模式，创建 `$TMPDIR/prefix.XXXXXX`
     - Windows Git Bash / WSL：mktemp 实现取决于发行版
     - 实测风险：在 Linux 某些 GNU coreutils 版本，`mktemp -t videoeditor_prod_XXXXXX` 可能报错 `mktemp: too few X's in template 'videoeditor_prod_XXXXXX'`（因 `-t` 与 template 语法冲突）
  2. **trap 信号覆盖不全**：
     - `trap 'rm -f "$TMP_BIN"' EXIT` 仅注册 EXIT 信号
     - bash 中 EXIT trap 在脚本正常退出和被信号终止（除 `kill -9`）时都会执行，所以临时文件通常会被清理
     - 但防御性深度建议补充 INT/TERM/HUP 信号，确保所有退出路径都触发清理
- **影响**：
  - mktemp 兼容性：脚本在 Linux 某些版本可能失败，导致 SEC-22-1 主动守卫无法运行（非安全风险，可用性风险）
  - trap 信号覆盖：临时二进制文件约 10-30MB，残留风险是磁盘占用，非安全风险
- **复现依据**：
  - mktemp：在 Linux GNU coreutils 8.x+ 运行 `mktemp -t videoeditor_prod_XXXXXX`，观察是否报错
  - trap：`bash scripts/verify_no_test_helpers_in_prod.sh &` 后 `kill -INT %1`，检查临时文件是否残留（EXIT trap 应触发，但防御性深度仍建议补信号覆盖）
- **修复建议**：

  ```bash
  # 改用 mktemp 不带 -t，依赖 $TMPDIR 默认行为，跨平台一致
  TMP_BIN="$(mktemp)"
  # 补充 INT/TERM/HUP 信号覆盖
  trap 'rm -f "$TMP_BIN"' EXIT INT TERM HUP
  ```

- **验证方法**：
  1. Linux/macOS/Windows Git Bash 三平台运行 `mktemp` 不带参数，应均成功创建临时文件
  2. 修改后运行 `bash scripts/verify_no_test_helpers_in_prod.sh &` 后 `kill -INT %1`，检查 `$TMPDIR` 下无 `tmp.XXXXXX` 残留
- **P2 分级依据**：脚本可用性改进，非安全风险。建议 v5.25 顺手修复。

### §4.4 既有基线问题（非 v5.24 引入）

#### P2-LOG-1 — UpdateAIPlanResult 错误日志（uerr）未截断

- **位置**：[`internal/api/api.go:5998, 6025, 6046, 6051`](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5998)
- **引入版本**：v5.21 P2-NEW-2（line 5998 第一处），v5.24 P2-CORR-2 沿用模式（line 6046）
- **事实**：4 处 `log.Printf("... UpdateAIPlanResult failed ...: %v", planID, uerr)` 输出 `uerr` 不截断。`uerr` 是 `database/sql` 包装的 SQLite error，通常 < 200 字符。
- **影响**：
  - SQLite error 不含敏感数据（无凭据/连接字符串，SQLite 是嵌入式数据库）
  - 但若未来切换到 PostgreSQL/MySQL，error 可能含连接字符串或查询文本
  - 与 P2-SEC-1 截断逻辑不一致，4 处日志均无防御性深度
- **复现依据**：理论场景。当前 SQLite error 长度可控。
- **修复建议**：与 P2-SEC-3 共用 `truncateForLog` helper，统一所有日志截断：

  ```go
  if uerr := s.d.Store.UpdateAIPlanResult(...); uerr != nil {
      log.Printf("... UpdateAIPlanResult failed (planID=%d): %s", planID, truncateForLog(fmt.Sprintf("%v", uerr), 500))
  }
  ```

- **验证方法**：新增测试 `TestUpdateAIPlanResultErrorLogTruncation`，mock DB 返回 > 500 字符 error，断言日志长度 ≤ 514。
- **P2 分级依据**：既有问题（v5.21 P2-NEW-2 引入第一处），非 v5.24 回归。建议 v5.25 与 P2-SEC-3 一并统一处理。

---

## §5 综合结论

### §5.1 问题计数

| 严重度 | 数量 | 详情 |
|--------|------|------|
| P0（阻塞发布） | 0 | — |
| P1（必须修复） | 0 | — |
| P2（建议修复） | 4 | P2-SEC-3（marshal merr 未截断）/ P2-SAFE-3（CI 集成缺失）/ P2-SHELL-1（mktemp/trap 兼容性）/ P2-LOG-1（既有 uerr 日志未截断） |

### §5.2 各修复点安全审查结论

| 修复点 | 安全结论 | 残留风险 |
|--------|---------|---------|
| P2-SEC-1（panic 日志截断） | ✅ 修复正确，4MB 响应体不再泄漏到日志 | 无 |
| P2-CORR-2（marshal 失败 shutdownCtx 检查） | ✅ 修复正确，4 处路径一致 | P2-SEC-3（merr 未截断，理论风险） |
| P2-TC-COV-2（uerr 分支测试） | ✅ 测试安全，无副作用 | 无（覆盖盲区：未验证截断在日志路径生效） |
| P2-TC-COV-3（SEC-22-1 主动守卫脚本） | ✅ 脚本逻辑正确，无注入风险 | P2-SAFE-3（CI 集成缺失）/ P2-SHELL-1（mktemp/trap 兼容性） |
| P2-TC-COV-5/9（断言加强） | ✅ 无安全维度 | 无 |
| P2-TC-COV-6/7（边界 + 日志断言） | ✅ 无安全维度 | 无 |
| P2-TC-COV-10（注释） | ✅ 无安全维度 | 无 |
| P2-DOC-2（CHANGELOG 注释） | ✅ v5.23 P2-DOC-2 闭合 | 无 |
| PERF-P2-4（benchmark 数据） | ✅ 无安全维度 | 无 |
| P2-TC-COV-8（test:stress 脚本） | ✅ `--repeat 10` 是 vitest 内置 flag，无注入 | 无 |

### §5.3 建议优先级

1. **P2-SEC-3 + P2-LOG-1（合并修复）**：v5.25 抽取 `truncateForLog` helper，统一 4 处错误路径（panic/LLM 错误/marshal 失败/UpdateAIPlanResult uerr）截断逻辑。1 个 helper + 4 处调用点重构 + 1 个测试，预估 < 30 行改动。
2. **P2-SAFE-3**：v5.25 补 CI workflow 集成 `verify_no_test_helpers_in_prod.sh`，1 个 yaml 步骤。
3. **P2-SHELL-1**：v5.25 顺手修复 mktemp/trap 兼容性，2 行改动。

### §5.4 出场门槛

- **v5.24 tag 门槛**：✅ **通过**
  - 0 P0：无阻塞发布问题
  - 0 P1：无必须修复问题
  - 4 P2：均为防御性深度改进或既有基线问题，不阻塞 tag
- **v5.25 待办登记**：4 项 P2（P2-SEC-3 / P2-SAFE-3 / P2-SHELL-1 / P2-LOG-1）

### §5.5 v5.23 登记项闭合状态

| v5.23 登记 ID | v5.24 处置 | 闭合状态 |
|---------------|-----------|---------|
| P2-SEC-1（panic 日志未截断） | v5.24 P2-SEC-1 修复（api.go:5975-5982） | ✅ 闭合 |
| P2-CORR-2（marshal 失败缺 shutdownCtx 检查） | v5.24 P2-CORR-2 修复（api.go:6037-6044） | ✅ 闭合 |
| P2-SAFE-2（SEC-22-1 缺 CI 主动守卫） | v5.24 P2-TC-COV-3 提供脚本，CI 集成缺失 | ⚠️ 部分闭合（见 P2-SAFE-3） |
| P2-DOC-2（CHANGELOG 顶部测试命令注释） | v5.24 P2-DOC-2 修复（CHANGELOG.md:5-8） | ✅ 闭合 |

---

## §6 验证命令

### §6.1 P2-SEC-1 panic 日志截断验证

```bash
cd e:\Qin\ai\new_docket_cut
go test -tags test ./internal/api/... -run TestPanicPathLastErrorTruncation -short -v
# 期望：PASS，断言 len(plan.LastError) <= 514
```

### §6.2 P2-CORR-2 marshal 失败路径验证

```bash
cd e:\Qin\ai\new_docket_cut
go test -tags test ./internal/api/... -run TestMarshalFailureWritesFailedStatus -short -v
# 期望：PASS，断言 plan.Status == "failed" + last_error 含 "marshal plan output: " + "NaN"
```

### §6.3 P2-TC-COV-2 uerr 分支日志验证

```bash
cd e:\Qin\ai\new_docket_cut
go test -tags test ./internal/api/... -run TestPanicPathUpdateAIPlanResultErrorLogged -short -v
# 期望：PASS，断言日志含 "UpdateAIPlanResult failed after panic" + "planID=" + panic 消息
```

### §6.4 P2-TC-COV-3 SEC-22-1 主动守卫脚本验证

```bash
cd e:\Qin\ai\new_docket_cut
bash scripts/verify_no_test_helpers_in_prod.sh
# 期望：exit 0，输出 "OK: no test helpers (DBExecForTest/DBQueryRowForTest) in production binary"

# 反向验证（删除 //go:build test 行后应 exit 1）：
# 临时修改 internal/store/store_test_helpers.go 删除第 1 行 //go:build test
# bash scripts/verify_no_test_helpers_in_prod.sh
# 期望：exit 1，输出 "FAIL: test helpers leaked into production binary"
```

### §6.5 P2-SEC-3 merr 未截断验证（待修复后执行）

```bash
# 修复前：理论场景，无实际触发路径
# 修复后（v5.25）：新增 TestMarshalFailureLastErrorTruncation 测试
cd e:\Qin\ai\new_docket_cut
go test -tags test ./internal/api/... -run TestMarshalFailureLastErrorTruncation -short -v
# 期望：PASS，断言 len(plan.LastError) <= 514
```

---

## §7 v5.25 待办登记

| ID | 严重度 | 描述 | 关联文件 |
|----|--------|------|---------|
| P2-SEC-3 | P2 | marshal 失败路径 merr.Error() 未截断，与 panic/LLM 错误路径不一致 | `internal/api/api.go:6045` |
| P2-SAFE-3 | P2 | verify_no_test_helpers_in_prod.sh 未集成 CI workflow，P2-SAFE-2 仅部分闭合 | CI 配置 |
| P2-SHELL-1 | P2 | verify_no_test_helpers_in_prod.sh mktemp -t 跨平台兼容性 + trap 信号覆盖不全 | `scripts/verify_no_test_helpers_in_prod.sh:27-28` |
| P2-LOG-1 | P2 | 既有 UpdateAIPlanResult 错误日志（uerr）未截断（v5.21 P2-NEW-2 引入） | `internal/api/api.go:5998, 6025, 6046, 6051` |

---

**审核结论**：v5.24 阶段 1-2 改动从安全维度审查**未发现 P0/P1 问题**。P2-SEC-1 panic 日志截断修复正确，4MB 响应体不再泄漏到日志；P2-CORR-2 marshal 失败路径 shutdownCtx 检查与 4 处路径一致；P2-TC-COV-2 uerr 分支测试安全无副作用；P2-TC-COV-3 SEC-22-1 主动守卫脚本逻辑正确无注入风险。4 项 P2 均为防御性深度改进或既有基线问题，不阻塞 v5.24 tag。

**建议处置**：

- v5.24 tag：可发布（0 P0 / 0 P1）
- v5.25 待办：4 项 P2，建议合并 P2-SEC-3 + P2-LOG-1 统一抽取 `truncateForLog` helper

---

**审核人**：codex-engineering-workflows code-review-bugfix（对抗审核员）
**审核时间**：2026-07-21
