# v5.25 安全维度对抗审核报告

- **版本**：v5.25（v5.24 5 维度审核 28 项 P2 defer 收尾 + code-review-bugfix 工作流）
- **审核维度**：安全（参照 `docs/superpowers/audit-checklist.md` §2.1 安全维度 5 项 + `security-and-hardening` 专项）
- **审核方法**：静态代码审查 + DB schema 比对 + shell 兼容性验证；分级问题严格按 P0/P1/P2 输出代码位置、事实、影响、复现依据、修复建议、验证方法；推测不得写成已确认 Bug；既有问题单独列出
- **审核范围**：v5.25 本轮实际改动的 13 项文件（详见 §2.1）
- **审核人**：对抗审核员（安全维度）
- **审核时间**：2026-07-22
- **结果汇总**：**0 P0 / 0 P1 / 2 P2 新发现 + 1 项既有评估延续**

---

## §1 审核范围

### §1.1 v5.25 修改文件清单（13 项）

| # | 文件 | 改动核心 | 关联登记 | 类型 |
|---|------|---------|---------|------|
| 1 | `internal/api/api.go` | 新增 `truncateForLog` helper（line 5965-5974）+ 重构 `runAIPlanGeneration` 4 处错误路径统一调用 helper（line 5986-6064） | P2-SEC-3 / P2-LOG-1 / PERF-P2-6 | 生产代码 |
| 2 | `internal/api/ai_plan_async_test.go` | 新增 3 个测试（`TestTruncateForLogHelper` / `TestPanicPathLastErrorTruncationBranch` / `TestMarshalFailureLastErrorTruncation`） | P2-TC-COV-11 / P2-TC-COV-12 | 测试代码 |
| 3 | `internal/api/ai_plan_cleanup_test.go` | `TestCleanupOldAIPlansMaxIterationsBoundary` 99/100/101 边界用例 + 清理顺序契约注释 | P2-TC-COV-15 / P2-TC-COV-17 / P2-CORR-3 | 测试代码 |
| 4 | `internal/api/ai_plan_shutdown_test.go` | 新增 `os` / `path/filepath` import + `TestShutdownCtxCheckAllFourPaths` 测试 | P2-TC-COV-16 | 测试代码 |
| 5 | `scripts/verify_no_test_helpers_in_prod.sh` | `mktemp -t` → `mktemp -d`；trap 增加 INT/TERM/HUP 信号；改清理临时目录 | P2-CORR-2 / P2-SHELL-1 | shell 脚本 |
| 6 | `scripts/verify_no_test_helpers_selftest.sh` | 新建自测试脚本 | P2-TC-COV-18 | shell 脚本（新增） |
| 7 | `web/src/EditorPage.test.tsx` | P2-TC-COV-13 flaky 风险测试 | P2-TC-COV-13 | 前端测试 |
| 8 | `docs/perf/vitest-singlefork-benchmark.md` | §2.3 时间分解补注 6.7s 未归类差值 | P2-DOC-3 / PERF-P2-4 | 文档 |
| 9 | `docs/perf/abortcontroller-cpu-benchmark.md` | §3.4「最坏 2s」→「最坏 ~2.2s」 | P2-DOC-4 / 既有基线-1 | 文档 |
| 10 | `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` | L-06 行补注 v5.24 变更 | P2-DOC-7 | 文档 |
| 11 | `AGENTS.md` + `CLAUDE.md` | V117 条目末尾追加 v5.25 P2-DOC-5 补注 | P2-DOC-5 | 文档 |
| 12 | `CHANGELOG.md` | [v5.24] 段末尾追加 v5.25 P2-DOC-6 补注 | P2-DOC-6 | 文档 |
| 13 | `docs/review-v5.25-structured-analysis.md` | 阶段 1+2+3 产物 | 工作文件 | 文档 |

### §1.2 安全维度审核重点

1. P2-SEC-3 merr 截断（marshal 失败路径）
2. P2-LOG-1 uerr 截断（4 处日志路径）
3. P2-SHELL-1 shell 兼容性（mktemp / trap）
4. `truncateForLog` helper 安全性（边界 / UTF-8 / DB 列匹配）
5. `verify_no_test_helpers_selftest.sh` 安全性（备份/恢复 / trap / 临时文件清理）
6. 跨切片累积系统性问题（path validation / context cancellation / 新增 os.ReadFile+filepath.Join）

---

## §2 审核方法

### §2.1 静态代码审查

- 逐行审查 `internal/api/api.go:5940-6070`（含 helper + 4 处错误路径）
- 审查 `scripts/verify_no_test_helpers_in_prod.sh` 全文（56 行）
- 审查 `scripts/verify_no_test_helpers_selftest.sh` 全文（77 行）
- 审查新增测试断言强度与覆盖盲区

### §2.2 DB schema 比对

- 读取 `internal/store/store.go` 确认 `ai_plans.last_error` 列定义
- 比对 `truncateForLog` 上限（514 字符）与 DB 列约束

### §2.3 shell 兼容性验证

- 静态推演 `mktemp -d` 在 bash / dash / zsh 下的行为
- 静态推演 `trap '...' EXIT INT TERM HUP` 在信号终止时的触发覆盖
- 静态推演 `tail -n +2` 在源文件结构变化时的行为

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

无。

### §3.2 P1 问题（tag 前必修，配套回归测试）

无。

### §3.3 P2 问题（快速修复或 defer v5.26）

#### 本轮已闭合（v5.24 登记 → v5.25 实施闭合）

| ID | 描述 | 闭合位置 | 验证测试 |
|----|------|---------|---------|
| P2-SEC-3 | marshal 失败路径 merr.Error() 未截断 | `api.go:6053` 改用 `truncateForLog("marshal plan output: "+merr.Error(), 500)` | `TestMarshalFailureLastErrorTruncation` |
| P2-LOG-1 | 4 处 `UpdateAIPlanResult` uerr 日志未截断 | `api.go:6006 / 6031 / 6056 / 6062` 4 处调用 `truncateForLog(uerr.Error(), 500)` | `TestTruncateForLogHelper` + `TestPanicPathLastErrorTruncationBranch` 间接覆盖 |
| P2-SHELL-1 | `mktemp -t` 跨平台兼容性 + trap 信号覆盖不全 | `verify_no_test_helpers_in_prod.sh:29` 改 `mktemp -d`；`:32` 改 `trap 'rm -rf "$TMP_DIR"' EXIT INT TERM HUP` | `verify_no_test_helpers_selftest.sh` 自测试 |

#### 既有评估延续（v5.24 登记 → v5.25 评估跳过）

| ID | 描述 | v5.25 处置 | 残留风险 |
|----|------|-----------|---------|
| P2-SAFE-3 | `verify_no_test_helpers_in_prod.sh` 未集成 CI workflow | 评估跳过（N/A）：项目无 `.github/workflows/` / `.gitlab-ci.yml`，脚本已集成到 AGENTS.md 测试命令块（手动运行） | 项目级决策；未来若引入 CI 配置应自动集成该脚本作为 gate |

#### 新发现（defer v5.26）

| ID | 描述 | 文件:行 | 风险等级 |
|----|------|--------|---------|
| P2-CORR-NEW-1 | `selftest.sh` 用 `tail -n +2` 删除首行（假设首行是 `//go:build test`），未来若加 license header / 文档块会误删错行 | `scripts/verify_no_test_helpers_selftest.sh:44` | 低（fail-safe：误删时 selftest 失败 exit 1 暴露问题） |
| P2-CORR-NEW-2 | `selftest.sh` `cleanup()` 未检测 `cp` 返回值，恢复失败时源文件停留在 tail 修改后的泄漏状态 | `scripts/verify_no_test_helpers_selftest.sh:30-35` | 低（fail-safe：泄漏被 `verify_no_test_helpers_in_prod.sh` 二次兜底 exit 1） |

---

## §4 详细审核记录

### §4.1 P2-SEC-3 merr 截断审查 ✅ 修复正确

- **位置**：[`internal/api/api.go:6051-6057`](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L6051-L6057)
- **事实**：v5.24 登记的「marshal 失败路径 `merr.Error()` 未截断」已在 v5.25 闭合：

  ```go
  // v5.25 P2-SEC-3: marshal 失败路径 merr 截断至 500 字符，与 panic/LLM 错误路径截断一致。
  marshalErrMsg := truncateForLog("marshal plan output: "+merr.Error(), 500)
  // v5.25 P2-LOG-1: uerr 日志截断至 500 字符，防 DB 错误消息撑爆日志文件。
  if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", marshalErrMsg); uerr != nil {
      log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed (planID=%d): %s", planID, truncateForLog(uerr.Error(), 500))
  }
  ```

- **安全审查**：
  1. **截断调用顺序正确**：`truncateForLog("marshal plan output: "+merr.Error(), 500)` 在 `UpdateAIPlanResult` 调用前执行，截断后的字符串作为第 4 参数传入，DB `last_error` 列接收的是截断后值。
  2. **UTF-8 多字节字符边界**：`truncateForLog` 内部用 `s[:maxLen]` 字节切片，可能在 UTF-8 多字节字符（如中文/日文）中间截断，导致最后 1-3 字节是无效 UTF-8 序列。但这是 v5.21 P2-SEC-1 既有行为（`panicMsg = "internal panic: " + r`[:500]），本轮只是把同款逻辑提取为 helper——**未引入新风险**。Go string 可承载任意字节序列，截断后不会 panic；唯一影响是日志/DB 显示时最后一个字符可能显示为 U+FFFD（替换字符），属可读性问题而非安全问题。LLM 错误消息与 json.Marshal 错误消息通常为 ASCII（如 `"json: unsupported value: NaN"`），实际触发概率极低。
  3. **DB 列长度匹配**：`ai_plans.last_error` 定义为 `TEXT NOT NULL DEFAULT ''`（store.go:297）。SQLite TEXT 列无长度约束（动态变长），514 字符上限是应用层防御性深度。截断后不会撑爆 DB 列，也不会触发 SQLite 行长度限制（SQLite 单行最大 1GB，514 字符远低于）。
  4. **merr 内容审查**：`merr` 是 `json.Marshal` 返回的 error，通常是 `*json.UnsupportedValueError`（如 NaN/Inf）或 `*json.MarshalerError`。错误消息形如 `"json: unsupported value: NaN"`（约 35 字符）或含 Go 类型名（如 `llm.PlanOutput`）。这些是 Go 反射信息，**不属于敏感数据**（无用户数据/凭据/密钥）。截断后保留前缀 `"marshal plan output: json: unsupported value: ..."`，诊断能力不受影响。
  5. **测试覆盖**：`TestMarshalFailureLastErrorTruncation`（ai_plan_async_test.go:919-989）用 NaN 触发 marshal 失败，断言：a) `status == "failed"`；b) `last_error` 以 `"marshal plan output: "` 前缀开头；c) 含 `"NaN"` 子串；d) `len(plan.LastError) <= 514`。覆盖盲区：测试 merr 长度约 60 字符不触发截断分支，仅验证 `truncateForLog` 被调用（≤514 上限）；若未来 merr 变长需补 > 500 字符 merr 测试——但 `truncateForLog` helper 本身由 `TestTruncateForLogHelper` 表驱动测试独立覆盖（含 maxLen+1 / 超长 / 边界）。
- **结论**：P2-SEC-3 闭合。marshal 失败路径 merr 已截断，与 panic/LLM 错误路径一致。4MB 响应体场景不再撑爆 DB last_error 列。

### §4.2 P2-LOG-1 uerr 截断审查 ✅ 修复正确

- **位置**：[`internal/api/api.go:6006, 6031, 6056, 6062`](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L6006)
- **事实**：v5.24 登记的「4 处 `UpdateAIPlanResult` uerr 日志未截断」已在 v5.25 闭合。4 处统一改为：

  ```go
  log.Printf("... UpdateAIPlanResult failed ... (planID=%d): %s", planID, truncateForLog(uerr.Error(), 500))
  ```

  | 路径 | 行号 | 截断调用 |
  |------|------|---------|
  | panic | 6006 | `truncateForLog(uerr.Error(), 500)` ✅ |
  | LLM 错误 | 6031 | `truncateForLog(uerr.Error(), 500)` ✅ |
  | marshal 失败 | 6056 | `truncateForLog(uerr.Error(), 500)` ✅ |
  | 成功 | 6062 | `truncateForLog(uerr.Error(), 500)` ✅ |

- **安全审查**：
  1. **4 处路径覆盖完整**：grep `truncateForLog(uerr.Error()` 命中 4 处，与 `UpdateAIPlanResult` 调用次数对齐。无遗漏路径。
  2. **诊断能力评估**：`uerr` 是 `database/sql` 包装的 SQLite error。SQLite 是嵌入式数据库（无网络凭据/连接字符串），error 通常 < 200 字符，形如 `"sql: database is closed"` 或 `"constraint failed: UNIQUE constraint failed: ai_plans.id (1555)"`。截断至 500 字符不损失关键信息（错误类型前缀、SQL 状态码、约束名等都在前 200 字符内）。
  3. **截断后保留前缀**：`truncateForLog` 保留 `s[:500]`（错误前缀部分），SQLite error 的诊断关键信息（错误类型、表名、约束名）都在前缀，截断不影响诊断。
  4. **HTTP 状态码保留**：若未来切换到 PostgreSQL/MySQL，error 可能含连接字符串或查询文本——但数据库 error 不会含 HTTP 状态码（HTTP 状态码由 API 层设置，与 DB error 解耦）。截断不会影响 HTTP 响应诊断。
  5. **测试覆盖**：`TestTruncateForLogHelper`（ai_plan_async_test.go:794-817）表驱动测试覆盖 helper 边界：短字符串/恰好 maxLen/maxLen+1/超长/空字符串/maxLen=0 六个用例。`TestPanicPathLastErrorTruncationBranch`（ai_plan_async_test.go:831-903）用 1000 字符 'C' panic message 验证 panic 路径 last_error 截断至 ≤514。覆盖盲区：4 处 uerr 日志截断分支未独立运行时验证（依赖 helper 单元测试间接覆盖）——可接受，因 4 处调用模式同质。
- **结论**：P2-LOG-1 闭合。4 处 uerr 日志已截断，与 panicMsg/errMsg/marshalErrMsg 截断逻辑统一。SQLite error 长度可控，诊断能力不受影响。

### §4.3 P2-SHELL-1 shell 兼容性审查 ✅ 修复正确

- **位置**：[`scripts/verify_no_test_helpers_in_prod.sh:26-32`](file:///e:/Qin/ai/new_docket_cut/scripts/verify_no_test_helpers_in_prod.sh#L26-L32)
- **事实**：v5.24 登记的「`mktemp -t` 跨平台兼容性 + trap 信号覆盖不全」已在 v5.25 闭合：

  ```bash
  # v5.25 P2-CORR-2/P2-SHELL-1: mktemp -t 在 macOS/Linux 语义不同。
  # 改用 mktemp -d 创建临时目录 + 二进制文件，兼容 bash/dash/zsh。
  TMP_DIR="$(mktemp -d)"
  TMP_BIN="$TMP_DIR/videoeditor_prod"
  # v5.25 P2-SHELL-1: trap 覆盖 EXIT + INT/TERM/HUP 信号，Ctrl+C 时也清理临时目录。
  trap 'rm -rf "$TMP_DIR"' EXIT INT TERM HUP
  ```

- **安全审查**：
  1. **`mktemp -d` 跨平台兼容性**：
     - bash（Linux/macOS 默认）/ dash（Debian 默认 `/bin/sh`）/ zsh：`mktemp -d` 不带参数均创建临时目录（路径由 mktemp 内部决定，通常 `$TMPDIR/tmp.XXXXXX` 或 `/tmp/tmp.XXXXXX`）。POSIX 兼容，三平台行为一致。
     - 相比 v5.24 的 `mktemp -t videoeditor_prod_XXXXXX`：消除 GNU mktemp `-t` deprecated 警告 + BSD mktemp `-t prefix` 语义差异 + Linux 旧版本 "too few X's in template" 报错。
     - **结论**：兼容性修复正确。
  2. **临时目录隔离优于临时文件**：
     - v5.24：`TMP_BIN=mktemp -t videoeditor_prod_XXXXXX`（单文件）→ `go build -o "$TMP_BIN"` 写入
     - v5.25：`TMP_DIR=mktemp -d`（目录）→ `TMP_BIN="$TMP_DIR/videoeditor_prod"` → `go build -o "$TMP_BIN"` 写入
     - 优势：临时目录隔离二进制文件，避免与其他脚本的临时文件命名冲突；`rm -rf "$TMP_DIR"` 一次性清理目录及子文件，不会残留子文件。
     - **结论**：隔离性提升。
  3. **trap 信号覆盖完整性**：
     - `trap 'rm -rf "$TMP_DIR"' EXIT INT TERM HUP`
     - EXIT：脚本正常退出（exit 0 / exit 1 / set -e 触发退出）
     - INT：Ctrl+C（SIGINT）
     - TERM：`kill <pid>`（SIGTERM，CI 默认终止信号）
     - HUP：终端关闭（SIGHUP）
     - **未覆盖**：`kill -9`（SIGKILL，无法被 trap 捕获）——但 SIGKILL 是不可捕获信号，无任何 trap 能拦截，属不可避免残留。
     - **结论**：信号覆盖完整。
  4. **trap 注册时机审查**：
     - line 29-30：`TMP_DIR="$(mktemp -d)"` 创建临时目录
     - line 32：`trap '...' EXIT INT TERM HUP` 注册 trap
     - **窗口风险**：若 `mktemp -d` 成功但 trap 注册前进程被 SIGINT 终止（极罕见，毫秒级窗口），临时目录会残留。但这是 shell 脚本固有窗口，无法消除（除非用 `mktemp -d --tmpdir` + 立即 trap）。
     - **实际影响**：临时二进制文件约 10-30MB，残留风险是磁盘占用，非安全风险。
     - **结论**：窗口风险可接受。
  5. **`rm -rf` 安全性**：
     - `rm -rf "$TMP_DIR"` 中 `$TMP_DIR` 是 `mktemp -d` 返回的随机路径（如 `/tmp/tmp.abc123`），无空格/特殊字符问题（mktemp 输出经 shell 引号包裹）。
     - `set -u` 启用，若 `$TMP_DIR` 未定义会立即报错退出（不会执行 `rm -rf ""` 危险操作）。
     - **结论**：`rm -rf` 使用安全。
  6. **临时文件竞争与符号链接攻击**：
     - `mktemp -d` 内部用 `O_CREAT|O_EXCL` 原子系统调用创建目录，无 race condition。
     - 目录权限默认 0700（仅当前用户可访问），防止其他用户在目录内创建文件。
     - **结论**：无竞争/符号链接攻击风险。
- **结论**：P2-SHELL-1 闭合。`mktemp -d` 跨平台兼容，trap 信号覆盖完整，临时目录隔离与清理安全。

### §4.4 truncateForLog helper 安全性审查 ✅ 实现安全

- **位置**：[`internal/api/api.go:5965-5974`](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5965-L5974)
- **事实**：v5.25 新增 helper 统一 4 处错误路径截断逻辑：

  ```go
  // truncateForLog 截断字符串至 maxLen 字符，超出则追加 "...(truncated)" 后缀（14 字符）。
  // 截断后总长度 = maxLen + 14（后缀），调用方按 maxLen=500 → 总长 514 预期。
  func truncateForLog(s string, maxLen int) string {
      if len(s) <= maxLen {
          return s
      }
      return s[:maxLen] + "...(truncated)"
  }
  ```

- **安全审查**：
  1. **边界条件覆盖**（由 `TestTruncateForLogHelper` 验证）：

     | 输入 | maxLen | 输出 | 长度 |
     |------|--------|------|------|
     | `"hello"` | 500 | `"hello"` | 5（不截断） |
     | `strings.Repeat("A", 500)` | 500 | 500×A | 500（恰好 maxLen 不截断，`<=` 判断正确） |
     | `strings.Repeat("A", 501)` | 500 | 500×A + "...(truncated)" | 514（maxLen+1 触发截断） |
     | `strings.Repeat("A", 4000)` | 500 | 500×A + "...(truncated)" | 514（超长截断） |
     | `""` | 500 | `""` | 0（空字符串安全） |
     | `"hello"` | 0 | `"...(truncated)"` | 14（maxLen=0 边界） |

     - **结论**：边界条件全部正确，无 off-by-one。
  2. **空字符串处理**：`len("") == 0 <= maxLen`（任何 maxLen ≥ 0）→ 返回 `""`。不会触发 `s[:maxLen]` 越界 panic。
  3. **maxLen=0 处理**：`len("hello") == 5 > 0` → 返回 `"" + "...(truncated)"` = `"...(truncated)"`（14 字符）。`s[:0]` 是合法空切片，不 panic。
  4. **maxLen 负数处理**（未在测试覆盖）：若调用方误传 `maxLen=-1`，`len(s) <= -1` 永远为 false（len 返回非负整数），进入 `s[:-1]` 分支——**会 panic**（`slice bounds out of range [-1:]`）。但本轮所有 8 处调用均传 `500` 字面量，无负数风险。属理论防御性深度，不登记为问题。
  5. **超长字符串处理**：`len(s) > maxLen` 时 `s[:maxLen]` 是 O(1) 切片操作（共享底层数组），不分配新内存；`+ "...(truncated)"` 拼接新字符串分配 514 字节。对 4MB 输入字符串，`truncateForLog` 调用后产生 514 字节新字符串，原 4MB 字符串可被 GC 回收——瞬时内存峰值 4MB（与输入同等量级），无内存放大。
  6. **UTF-8 多字节字符边界**（既有行为沿用）：
     - `s[:maxLen]` 是字节切片，可能在 UTF-8 多字节字符中间截断（如中文每字符 3 字节，maxLen=500 时可能在第 167 个字符的第 2 字节截断）。
     - Go string 可承载任意字节序列，截断后不会 panic。
     - 唯一影响：日志/DB 显示时最后一个字符可能显示为 U+FFFD（替换字符），属可读性问题而非安全问题。
     - 这是 v5.21 P2-SEC-1 既有行为（`panicMsg = "internal panic: " + r`[:500]），本轮只是把同款逻辑提取为 helper——**未引入新风险**。
     - **既有基线观察**（非本轮新增）：未来若需严格 UTF-8 字符边界截断，可改用 `[]rune(s)[:maxRuneCount]` 方案，但会改变 514 字节上限语义（变成 `maxRuneCount*4 + 14`），与 DB 注释 `≤500 字符` 不一致。当前字节截断是合理工程权衡。
  7. **DB 列长度匹配**：
     - `ai_plans.last_error` 定义为 `TEXT NOT NULL DEFAULT ''`（store.go:297）——SQLite TEXT 列无长度约束，514 字符上限是应用层防御性深度。
     - `exports.last_error` 同样为 `TEXT`（store.go:343）——同上。
     - store.go:88 注释 `// 截断后的错误描述（≤500 字符）`——这是 v5.15 既有注释，实际截断后上限 514 字符（500+14 后缀）。注释与代码略有出入，但属既有基线问题（v5.15 引入），非本轮新增。可登记为「既有基线观察」，不阻塞 tag。
  8. **4 处错误路径调用完整性**：
     - panic 路径：`api.go:5992`（rStr 日志截断）+ `6001`（panicMsg DB 写入截断）+ `6006`（uerr 日志截断）= 3 处
     - LLM 错误路径：`6025`（errMsg DB 写入截断）+ `6031`（uerr 日志截断）= 2 处
     - marshal 失败路径：`6053`（marshalErrMsg DB 写入截断）+ `6056`（uerr 日志截断）= 2 处
     - 成功路径：`6062`（uerr 日志截断）= 1 处
     - **总计 8 处调用**，覆盖 4 处错误路径的日志输出与 DB 写入。
     - **结论**：调用覆盖完整，无遗漏路径。
- **结论**：`truncateForLog` helper 实现安全，边界条件覆盖完整。UTF-8 字节截断是既有行为沿用，未引入新风险。4 处错误路径调用覆盖完整。

### §4.5 verify_no_test_helpers_selftest.sh 安全性审查 ✅ 总体安全，发现 2 项 P2 defer

- **位置**：[`scripts/verify_no_test_helpers_selftest.sh`](file:///e:/Qin/ai/new_docket_cut/scripts/verify_no_test_helpers_selftest.sh)（全文件 77 行）
- **事实**：脚本流程——
  1. 备份 `internal/store/store_test_helpers.go` 到 `mktemp` 临时文件
  2. `tail -n +2` 删除首行（`//go:build test`）模拟泄漏
  3. 运行 `verify_no_test_helpers_in_prod.sh`，期望 exit 1（检测到泄漏）
  4. `cleanup` 函数恢复原始文件
  5. 重新运行 `verify_no_test_helpers_in_prod.sh`，期望 exit 0（恢复成功）
- **安全审查**：
  1. **trap 覆盖完整性**：
     - `trap cleanup EXIT INT TERM HUP`（line 36）覆盖 4 类信号
     - `cleanup` 函数（line 30-35）：若备份文件存在则恢复 + 删除备份
     - **未覆盖**：SIGKILL（不可捕获）——若 `kill -9` 终止脚本，源文件停留在 `tail -n +2` 修改后的状态。但生产构建的 `verify_no_test_helpers_in_prod.sh` 会检测到泄漏 exit 1，阻止发布——**fail-safe 兜底**。
     - **结论**：trap 覆盖完整，SIGKILL 残留由 verify 脚本兜底。
  2. **备份/恢复机制竞态**：
     - 步骤 1（line 39）：`cp "$HELPERS_FILE" "$BACKUP_FILE"` 备份
     - 步骤 2（line 44）：`tail -n +2 "$BACKUP_FILE" > "$HELPERS_FILE"` 修改源文件（重定向覆盖）
     - 步骤 3-4（line 48-58）：运行 verify + 验证 exit 1
     - 步骤 4（line 61）：`cleanup` 显式调用恢复
     - 步骤 5（line 63-73）：重新运行 verify + 验证 exit 0
     - **窗口风险**：步骤 2 之后到步骤 4 之前，源文件处于泄漏状态。若此时被 Ctrl+C / kill 终止，trap 触发 cleanup 恢复——属正常流程。
     - **结论**：窗口风险可控。
  3. **`tail -n +2` 假设审查**（P2-CORR-NEW-1）：
     - `tail -n +2` 跳过第一行，假设第一行是 `//go:build test`。
     - 当前成立：`store_test_helpers.go:1` 确认是 `//go:build test`。
     - **未来风险**：若给 `store_test_helpers.go` 加 license header / 文档块（如 `// Copyright 2026 ...`），首行不再是 `//go:build test`，`tail -n +2` 会误删 license 行而非 build tag。此时 `verify_no_test_helpers_in_prod.sh` 仍会 exit 1（test helpers 仍在），selftest 会 exit 1（"verify script should exit 1 when test helpers leak, got exit 1" 断言会通过，但恢复后步骤 4 的 exit 0 验证可能失败——因 license 行被误删，源码结构异常但 build tag 仍在，verify 仍 exit 0）。
     - **fail-safe 评估**：误删 license 行不会导致 test helpers 泄漏到生产（build tag 仍在）；selftest 步骤 4 仍会 exit 0 通过——属「假阴性」（selftest 通过但未真正测试删除 build tag 的场景）。
     - **修复建议**：改用 `sed '/^\/\/go:build test$/d'` 精确删除 `//go:build test` 行，不依赖行号。
     - **P2 分级依据**：当前假设成立，无实际触发；未来若加 license header 会失效但不会通过（selftest 失败时开发者会修复）。属设计选择改进，defer v5.26。
  4. **`cleanup` 未检测 `cp` 失败**（P2-CORR-NEW-2）：
     - `cleanup` 函数 `cp "$BACKUP_FILE" "$HELPERS_FILE"` 恢复，未检查 `cp` 退出码。
     - 若 `cp` 失败（磁盘满 / 权限问题 / 备份文件损坏），源文件停留在 `tail -n +2` 修改后的泄漏状态。
     - `rm -f "$BACKUP_FILE"` 在 `cp` 之后执行——若 `cp` 失败 `set -e` 会让 `cleanup` 立即退出，但 `rm` 未执行，备份文件残留（不是问题，备份是有用的）。
     - **fail-safe 评估**：泄漏状态被 `verify_no_test_helpers_in_prod.sh` 二次兜底——开发者下次运行 verify 脚本时会 exit 1，发现源文件异常。
     - **修复建议**：`cleanup` 改为检测 `cp` 返回值，失败时 exit 1 + 保留备份文件供手动恢复：

       ```bash
       cleanup() {
         if [ -f "$BACKUP_FILE" ]; then
           if ! cp "$BACKUP_FILE" "$HELPERS_FILE"; then
             echo "FAIL: restore failed, backup kept at $BACKUP_FILE" >&2
             exit 1
           fi
           rm -f "$BACKUP_FILE"
         fi
       }
       ```

     - **P2 分级依据**：fail-safe（被 verify 脚本二次兜底），无实际触发路径。属防御性深度改进，defer v5.26。
  5. **临时文件清理**：
     - `BACKUP_FILE="$(mktemp)"` 创建临时文件
     - `cleanup` 中 `rm -f "$BACKUP_FILE"` 清理
     - trap 覆盖所有退出路径（除 SIGKILL）
     - **结论**：临时文件清理完整。
  6. **`set +e` / `set -e` 切换审查**：
     - line 49：`set +e` 关闭严格模式（允许 verify 脚本 exit 1 不终止 selftest）
     - line 51：`EXIT_CODE=$?` 捕获退出码
     - line 52：`set -e` 重新启用严格模式
     - **窗口风险**：`set +e` 与 `set -e` 之间的命令若失败不会被捕获。但中间只有 `bash "$VERIFY_SCRIPT" > /dev/null 2>&1` 与 `EXIT_CODE=$?` 两条命令，`EXIT_CODE=$?` 是赋值不会失败。
     - **结论**：`set +e`/`set -e` 切换安全。
  7. **`set -u` 未定义变量审查**：所有变量（`SCRIPT_DIR` / `REPO_ROOT` / `HELPERS_FILE` / `BACKUP_FILE` / `VERIFY_SCRIPT` / `EXIT_CODE`）在使用前均赋值，无未定义引用。
- **结论**：selftest 脚本总体安全，trap 覆盖完整，临时文件清理完整。发现 2 项 P2 defer v5.26（`tail -n +2` 假设 / `cleanup` 未检测 cp 失败），均属 fail-safe 设计，不阻塞 tag。

### §4.6 跨切片累积系统性问题审查 ✅ 无新漏洞

- **新增 `os.ReadFile` + `filepath.Join` 路径遍历审查**：
  - 本轮新增的 `os.ReadFile` + `filepath.Join` 仅出现在 `internal/api/ai_plan_shutdown_test.go:409-410` 测试代码中：

    ```go
    srcPath := filepath.Join(".", "api.go")
    src, err := os.ReadFile(srcPath)
    ```

  - 路径固定为 `./api.go`（测试文件与 `api.go` 同目录），无用户输入参与，无 path traversal 风险。
  - 生产代码（`internal/api/api.go`）本轮未新增文件 I/O 路径——所有 `os.ReadFile` / `filepath.Join` 调用均为 v5.20 之前既有代码。
  - **结论**：本轮无新增 path traversal 风险。
- **context cancellation 4 处路径一致性审查**：
  - v5.24 P2-CORR-2 已闭合 4 处 `shutdownCtx.Err()` 检查路径一致性。
  - v5.25 `TestShutdownCtxCheckAllFourPaths`（ai_plan_shutdown_test.go:407-448）通过源码结构验证 4 处检查均存在：`strings.Count(funcBody, "s.shutdownCtx.Err()") == 4`。
  - 本轮重构（提取 `truncateForLog` helper）未变更 `shutdownCtx` 检查逻辑——4 处检查位置与 v5.24 一致。
  - **结论**：context cancellation 一致性维持，无回归。
- **error handling 统一截断审查**：
  - v5.25 之前：4 处错误路径截断逻辑重复（panic 用 `if len > 500 { ...[:500] + "..." }`，LLM 错误用同款，marshal 失败无截断，uerr 日志无截断）。
  - v5.25 之后：4 处错误路径统一调用 `truncateForLog` helper，消除重复。
  - 重构未引入新漏洞，反而消除「复制粘贴」维护风险（未来修改截断阈值只需改 helper 一处）。
  - **结论**：error handling 一致性提升，无回归。
- **PERF-P2-6 r Sprintf 复用审查**：
  - v5.24：`panicLogMsg := fmt.Sprintf("%v", r)` + `panicMsg := "internal panic: " + fmt.Sprintf("%v", r)`（r 被 Sprintf 两次，对 4MB 响应体产生 8MB 内存峰值）
  - v5.25：`rStr := fmt.Sprintf("%v", r)` 一次 Sprintf，`panicLogMsg` 与 `panicMsg` 复用 `rStr`——内存峰值降至 4MB。
  - **安全审查**：`rStr` 是字符串值（不可变），多处复用无 race condition 风险。GC 在 helper 返回后回收原 4MB 字符串。
  - **结论**：PERF-P2-6 修复正确，无安全回归。
- **既有基线沿用**（非本轮新增，记录用于跨版本追踪）：
  - UTF-8 字节截断：v5.21 P2-SEC-1 引入，v5.25 helper 沿用。属可读性问题，非安全问题。
  - store.go:88 注释 `≤500 字符` 与实际 514 字符上限不一致：v5.15 既有注释。属文档一致性问题，非安全问题。
- **结论**：跨切片累积审查无新漏洞。本轮改动重构性质（提取 helper + 补测试），未引入新的攻击面。

---

## §5 与 v5.24 基线对比

| 维度 | v5.24 基线 | v5.25 审核结果 |
|------|-----------|--------------|
| P0（阻塞发布） | 0 | 0 |
| P1（必须修复） | 0 | 0 |
| P2（建议修复） | 4 项 defer（P2-SEC-3 / P2-SAFE-3 / P2-SHELL-1 / P2-LOG-1） | 3 项闭合 + 1 项评估延续 + 2 项新发现 defer v5.26 |
| 已闭合项 | — | P2-SEC-3 / P2-LOG-1 / P2-SHELL-1（含 P2-CORR-2 合并） |
| 评估延续 | — | P2-SAFE-3（项目无 CI 配置，AGENTS.md 文档说明手动运行） |
| 新发现 | — | P2-CORR-NEW-1（selftest tail 假设）/ P2-CORR-NEW-2（cleanup cp 失败未检测） |

### §5.1 v5.24 登记项闭合状态

| v5.24 登记 ID | v5.25 处置 | 闭合状态 |
|---------------|-----------|---------|
| P2-SEC-3（marshal merr 未截断） | v5.25 改用 `truncateForLog` helper（api.go:6053） | ✅ 闭合 |
| P2-LOG-1（uerr 日志未截断） | v5.25 4 处统一调用 `truncateForLog` helper | ✅ 闭合 |
| P2-SHELL-1（mktemp -t + trap 信号） | v5.25 改 `mktemp -d` + trap EXIT INT TERM HUP | ✅ 闭合 |
| P2-SAFE-3（CI 集成缺失） | 评估跳过（N/A）：项目无 CI 配置 | ⚠️ 评估延续（项目级决策，非本轮闭合） |

### §5.2 v5.25 新发现问题详情

#### P2-CORR-NEW-1 — selftest.sh `tail -n +2` 假设首行是 `//go:build test`

- **位置**：[`scripts/verify_no_test_helpers_selftest.sh:44`](file:///e:/Qin/ai/new_docket_cut/scripts/verify_no_test_helpers_selftest.sh#L44)
- **事实**：`tail -n +2 "$BACKUP_FILE" > "$HELPERS_FILE"` 跳过第一行，假设第一行是 `//go:build test`。
- **当前成立**：`internal/store/store_test_helpers.go:1` 确认是 `//go:build test`。
- **未来风险**：若加 license header / 文档块，首行变化会导致 `tail -n +2` 误删错行（不是 build tag 行）。此时 `verify_no_test_helpers_in_prod.sh` 仍 exit 1（test helpers 仍在），selftest 步骤 4 恢复后 verify 仍 exit 0——属「假阴性」（selftest 通过但未真正测试删除 build tag 的场景）。
- **影响**：低。fail-safe（误删不会导致 test helpers 泄漏到生产，build tag 仍在）。属可用性问题（selftest 失效）而非安全问题。
- **复现依据**：理论场景。需未来给 `store_test_helpers.go` 加 license header。
- **修复建议**：改用 `sed '/^\/\/go:build test$/d' "$BACKUP_FILE" > "$HELPERS_FILE"` 精确删除 `//go:build test` 行，不依赖行号。
- **验证方法**：手动在 `store_test_helpers.go` 首行前加 `// Copyright 2026` 注释，运行 `bash scripts/verify_no_test_helpers_selftest.sh`，期望仍 exit 0（精确匹配删除 build tag 行而非首行）。
- **P2 分级依据**：当前假设成立，无实际触发；fail-safe（误删时被 verify 脚本兜底）。属设计选择改进，defer v5.26。

#### P2-CORR-NEW-2 — selftest.sh cleanup() 未检测 `cp` 失败

- **位置**：[`scripts/verify_no_test_helpers_selftest.sh:30-35`](file:///e:/Qin/ai/new_docket_cut/scripts/verify_no_test_helpers_selftest.sh#L30-L35)
- **事实**：`cleanup` 函数 `cp "$BACKUP_FILE" "$HELPERS_FILE"` 恢复，未检查 `cp` 退出码。若 `cp` 失败（磁盘满 / 权限问题 / 备份文件损坏），源文件停留在 `tail -n +2` 修改后的泄漏状态。
- **fail-safe 评估**：泄漏状态被 `verify_no_test_helpers_in_prod.sh` 二次兜底——开发者下次运行 verify 脚本时会 exit 1，发现源文件异常。
- **影响**：低。属防御性深度缺失，被 verify 脚本兜底。
- **复现依据**：理论场景。需 `cp` 失败（磁盘满 / 权限问题）。
- **修复建议**：

  ```bash
  cleanup() {
    if [ -f "$BACKUP_FILE" ]; then
      if ! cp "$BACKUP_FILE" "$HELPERS_FILE"; then
        echo "FAIL: restore failed, backup kept at $BACKUP_FILE" >&2
        exit 1
      fi
      rm -f "$BACKUP_FILE"
    fi
  }
  ```

- **验证方法**：手动构造 `cp` 失败场景（如 chmod 444 备份文件），运行 selftest，期望 cleanup 检测到失败并 exit 1 + 保留备份。
- **P2 分级依据**：fail-safe（被 verify 脚本兜底），无实际触发路径。属防御性深度改进，defer v5.26。

---

## §6 结论

### §6.1 问题计数

| 严重度 | 数量 | 详情 |
|--------|------|------|
| P0（阻塞发布） | 0 | — |
| P1（必须修复） | 0 | — |
| P2（建议修复） | 2 项新发现 defer v5.26 + 1 项评估延续 | P2-CORR-NEW-1（selftest tail 假设）/ P2-CORR-NEW-2（cleanup cp 失败未检测）/ P2-SAFE-3（CI 集成延续） |

### §6.2 各修复点安全审查结论

| 修复点 | 安全结论 | 残留风险 |
|--------|---------|---------|
| P2-SEC-3（marshal merr 截断） | ✅ 修复正确，截断在 UpdateAIPlanResult 调用前执行 | 无 |
| P2-LOG-1（4 处 uerr 日志截断） | ✅ 修复正确，4 处路径覆盖完整 | 无 |
| P2-SHELL-1（mktemp -d + trap 信号） | ✅ 修复正确，跨平台兼容 + 信号覆盖完整 | 无（trap 注册时机毫秒级窗口可接受） |
| `truncateForLog` helper | ✅ 实现安全，边界条件完整 | 无（UTF-8 字节截断是既有行为沿用） |
| `verify_no_test_helpers_selftest.sh` | ✅ 总体安全，trap 覆盖完整 | P2-CORR-NEW-1（tail 假设）/ P2-CORR-NEW-2（cleanup cp 未检测） |
| PERF-P2-6（r Sprintf 复用） | ✅ 修复正确，内存峰值降低 | 无 |
| 跨切片累积审查 | ✅ 无新漏洞 | 无 |

### §6.3 出场门槛

- **v5.25 tag 门槛**：✅ **通过**
  - 0 P0：无阻塞发布问题
  - 0 P1：无必须修复问题
  - 2 项 P2 新发现：均属 fail-safe 设计（被 verify 脚本二次兜底），不阻塞 tag
  - 1 项 P2 评估延续：P2-SAFE-3（项目无 CI 配置）属项目级决策，非本轮范围

### §6.4 v5.26 待办登记

| ID | 严重度 | 描述 | 关联文件 |
|----|--------|------|---------|
| P2-CORR-NEW-1 | P2 | selftest.sh `tail -n +2` 假设首行是 `//go:build test`，未来加 license header 会失效 | `scripts/verify_no_test_helpers_selftest.sh:44` |
| P2-CORR-NEW-2 | P2 | selftest.sh `cleanup()` 未检测 `cp` 失败，恢复失败时源文件停留泄漏状态 | `scripts/verify_no_test_helpers_selftest.sh:30-35` |
| P2-SAFE-3（延续） | P2 | `verify_no_test_helpers_in_prod.sh` 未集成 CI workflow（项目无 CI 配置，AGENTS.md 文档说明手动运行） | CI 配置 |

---

**审核结论**：v5.25 本轮改动从安全维度审查**未发现 P0/P1 问题**。P2-SEC-3 marshal 失败路径 merr 截断修复正确，与 panic/LLM 错误路径截断一致；P2-LOG-1 4 处 uerr 日志截断统一调用 `truncateForLog` helper，诊断能力不受影响；P2-SHELL-1 `mktemp -d` + trap EXIT INT TERM HUP 跨平台兼容与信号覆盖完整；`truncateForLog` helper 实现安全边界条件完整；`verify_no_test_helpers_selftest.sh` 总体安全，发现 2 项 P2 defer v5.26（均属 fail-safe 设计，被 verify 脚本二次兜底）。3 项 v5.24 登记 P2 闭合（P2-SEC-3 / P2-LOG-1 / P2-SHELL-1），1 项评估延续（P2-SAFE-3 项目级决策）。

**建议处置**：

- v5.25 tag：可发布（0 P0 / 0 P1）
- v5.26 待办：2 项新发现 P2 + 1 项评估延续 P2

---

**审核人**：对抗审核员（安全维度）
**审核时间**：2026-07-22
