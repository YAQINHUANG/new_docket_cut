# v5.28 正确性维度对抗审核报告

- **版本**：v5.28（v5.27 正确性维度 1 项 P2 defer 收尾，仅测试代码 + PWA 版本号同步，无生产代码变更）
- **审核维度**：正确性（参照 `docs/superpowers/audit-checklist.md` §2.2 正确性维度）
- **审核方法**：逐行代码审查 + 状态机手动推演 + 行号引用交叉验证 + helper 提取行为一致性比对 + 断言强度评估
- **审核范围**：v5.28 本轮实际改动的 4 项文件（同 §1.1）
- **审核人**：对抗审核员（正确性维度）
- **审核时间**：2026-07-22
- **结果汇总**：**0 P0 / 0 P1 / 2 P2（可接受现状，不阻塞 tag）**

---

## §1 审核重点

1. P2-V27-TC-1：`countShutdownCtxAndUpdateCalls` helper 提取后行为是否与原内联逻辑一致
2. P2-V27-TC-1：`TestBlockCommentStateMachineStringLiteral` 测试期望值是否正确（手动验证状态机逻辑）
3. P2-V27-CORR-1：已知限制注释说明是否准确
4. P2-DOC-NEW-2：行号引用修正是否指向正确的 api.go 位置（验证 api.go:6042-6058 和 api.go:6024-6032）
5. PWA CACHE_NAME 升级为 v5.28-pwa-20260722 + allowedPrefixes 追加 "v5.28-pwa-" 是否正确
6. 特别关注：`countShutdownCtxAndUpdateCalls` 提取后，`TestShutdownCtxCheckAllFourPaths` 的行为是否保持不变

---

## §1.1 改动文件清单

| # | 文件 | 改动内容 |
|---|------|----------|
| 1 | `internal/api/ai_plan_shutdown_test.go` | P2-V27-CORR-1 注释说明限制 + P2-V27-TC-1 提取 `countShutdownCtxAndUpdateCalls` helper + 新增 `TestBlockCommentStateMachineStringLiteral` 边界测试 |
| 2 | `internal/api/ai_plan_async_test.go` | P2-DOC-NEW-2 修正 2 处行号引用 |
| 3 | `web/public/sw.js` | CACHE_NAME 升级为 v5.28-pwa-20260722 |
| 4 | `web/src/pwa.test.ts` | allowedPrefixes 追加 "v5.28-pwa-" |

---

## §2 审核结果

### §2.1 P0/P1

**无 P0 / 无 P1 级问题。**

### §2.2 P2 级问题（可接受现状）

#### P2-V28-DOC-1：`TestBlockCommentStateMachineStringLiteral` 错误消息缺失右括号

- **代码位置**：`internal/api/ai_plan_shutdown_test.go:556`
- **事实**：`t.Fatalf` 格式串为 `"scenario 1-4: updateCount want 1 (1 code line with UpdateAIPlanResult(), got %d"`，开括号 `(` 在 "want 1" 之后未闭合
- **影响**：仅影响测试失败时的错误消息可读性，不影响测试逻辑正确性
- **修复建议**：将格式串改为 `"scenario 1-4: updateCount want 1 (1 code line with UpdateAIPlanResult(), got %d)"`
- **评估**：可接受现状——纯文案问题，不阻塞 tag

#### P2-V28-DOC-2：P2-V27-CORR-1 限制注释对回归捕获测试的归因略含糊

- **代码位置**：`internal/api/ai_plan_shutdown_test.go:466-467`
- **事实**：注释称「若未来重构引入此类模式，`TestBlockCommentStateMachineStringLiteral` 边界测试会捕获并失败」。但实际：
  - 若 `runAIPlanGeneration` 函数体引入 `str := "/* fake */s.shutdownCtx.Err()"` 模式 → 由 `TestShutdownCtxCheckAllFourPaths` 读取真实 api.go 后调用 helper 计数，若 count < 4 才会失败（若新增模式不导致 count 低于 4 则不会捕获）
  - 若状态机逻辑被修改（如新增字符串感知）→ `TestBlockCommentStateMachineStringLiteral` 场景 5 期望值 2 会变为 3，测试失败，提示更新期望
  - 即 `TestBlockCommentStateMachineStringLiteral` 捕获的是「状态机逻辑变更」，而注释上下文「若未来重构引入此类模式」指向的是「runAIPlanGeneration 函数体变更」，两者归因略有错位
- **影响**：不影响测试正确性。注释意图可理解，但精确归因应区分「函数体变更」由 `TestShutdownCtxCheckAllFourPaths` 捕获、「状态机逻辑变更」由 `TestBlockCommentStateMachineStringLiteral` 捕获
- **修复建议**：将注释改为「若未来状态机逻辑变更（如新增字符串感知），`TestBlockCommentStateMachineStringLiteral` 场景 5 期望值会失配；若 `runAIPlanGeneration` 函数体引入字符串字面量含 `/* */` 模式且导致 count < 4，`TestShutdownCtxCheckAllFourPaths` 会捕获」
- **评估**：可接受现状——注释意图清晰，不影响测试有效性

### §2.3 各修复正确性验证

#### P2-V27-TC-1 `countShutdownCtxAndUpdateCalls` helper 提取行为一致性 ✅

- **验证方法**：逐行比对 helper 实现（`ai_plan_shutdown_test.go:499-524`）与原内联逻辑描述（注释 v5.26 P2-CORR-v5.25-1 + v5.27 P2-V26-TC-2）
- **helper 实现**：
  - 行扫描 `strings.Split(funcBody, "\n")` ✅
  - 多行注释块状态机：`inBlockComment` 标志 + `Contains("*/")` 退出 + `Contains("/*")` 进入（同行 `*/` 不进入） ✅
  - 单行注释跳过：`HasPrefix(trimmedLine, "//")` ✅
  - 计数使用 `line`（非 `trimmedLine`），保留前导空白以匹配缩进代码 ✅
  - 计数模式：`strings.Count(line, "s.shutdownCtx.Err()")` + `strings.Count(line, "s.d.Store.UpdateAIPlanResult(")` ✅
- **与原内联逻辑一致性**：helper 实现与原内联逻辑（v5.26 行扫描 + v5.27 块注释状态机）完全一致，仅从测试函数体提取为独立函数
- **结论**：提取后行为一致，无逻辑变更

#### P2-V27-TC-1 `TestShutdownCtxCheckAllFourPaths` 行为保持不变 ✅

- **验证方法**：比对提取前后 `TestShutdownCtxCheckAllFourPaths` 的计数调用
- **提取前**：内联行扫描 + 状态机计数
- **提取后**：`codeCount, updateCount := countShutdownCtxAndUpdateCalls(funcBody)`（`ai_plan_shutdown_test.go:475`）
- **断言不变**：`codeCount < 4` 与 `updateCount < 4` 断言保留（行 476-489）
- **交叉验证**：grep 确认 `api.go` 中 `s.shutdownCtx.Err()` 恰好 4 处（行 5995/6019/6037/6047），`s.d.Store.UpdateAIPlanResult(` 恰好 4 处（行 6005/6030/6055/6061），均 >= 4，测试通过
- **结论**：`TestShutdownCtxCheckAllFourPaths` 行为完全保持不变

#### P2-V27-TC-1 `TestBlockCommentStateMachineStringLiteral` 期望值手动验证 ✅

**场景 1-4（normalBody）：**

| 行号 | 内容 | 状态机判定 | 计数 |
|------|------|------------|------|
| 1 | `// s.shutdownCtx.Err() in single-line comment → skip` | HasPrefix("//") → 跳过 | — |
| 2 | `\ts.shutdownCtx.Err()` | 代码行 | codeCount += 1 |
| 3 | `/*` | Contains("/*"), 不含 "*/" → inBlockComment=true, continue | — |
| 4 | `s.shutdownCtx.Err() in block comment → skip` | inBlockComment=true, 无 "*/" → continue | — |
| 5 | `s.d.Store.UpdateAIPlanResult(` | inBlockComment=true, 无 "*/" → continue | — |
| 6 | `*/` | inBlockComment=true, 含 "*/" → inBlockComment=false, continue | — |
| 7 | `/* same-line block: s.shutdownCtx.Err() */` | Contains("/*"), 含 "*/" → 不进入块模式, continue | — |
| 8 | `\ts.d.Store.UpdateAIPlanResult(planID, "", "failed", "")` | 代码行 | updateCount += 1 |

- **期望**：codeCount=1, updateCount=1 ✅
- **注释行号引用**："line 1 单行注释跳过，lines 3-6 块注释跳过，line 7 同行块注释跳过" — 与上表一致 ✅

**场景 5（limitBody，已知限制 P2-V27-CORR-1 N/A）：**

| 行号 | 内容 | 状态机判定 | 计数 |
|------|------|------------|------|
| 1 | `\ts.shutdownCtx.Err()` | 代码行 | codeCount += 1 |
| 2 | `str := "/* fake */s.shutdownCtx.Err()"` | Contains("/*"), 含 "*/" → continue（整行跳过） | — |
| 3 | `\ts.shutdownCtx.Err()` | 代码行 | codeCount += 1 |

- **期望**：codeCount=2 ✅
- **限制说明**：行 2 含字符串字面量 `"/* fake */"`，状态机将整行视为同行块注释跳过，导致字符串内的 `s.shutdownCtx.Err()` 未计入。若未来修复状态机支持字符串感知，期望应改为 3
- **结论**：期望值正确，正确文档化已知限制

#### P2-V27-CORR-1 已知限制注释说明 ✅（含 P2-V28-DOC-2 归因含糊）

- **代码位置**：`ai_plan_shutdown_test.go:461-467`
- **限制描述**：不解析字符串字面量中的 `/* */`，若代码含 `str := "/* fake */s.shutdownCtx.Err()"`，状态机会误跳过该行
- **N/A 理由**：`runAIPlanGeneration` 函数体（api.go:5986-6064）实际无此模式
- **验证**：grep `runAIPlanGeneration` 函数体确认无字符串字面量含 `/* */` 的场景 ✅
- **边界测试**：`TestBlockCommentStateMachineStringLiteral` 场景 5 验证此限制行为 ✅
- **结论**：限制说明准确，N/A 标记合理（详见 P2-V28-DOC-2 关于回归捕获归因的次要问题）

#### P2-DOC-NEW-2 行号引用修正 ✅

**引用 1：`ai_plan_async_test.go:273`（TestPanicPathLastErrorTruncation 注释）**
- 旧引用：`行 5996-5998` → 指向 panic 路径 shutdown skip（`log.Printf("...panic during shutdown...")` + `return`），**不是**正常错误路径截断
- 新引用：`行 6024-6032` → 指向 LLM 错误路径截断 + UpdateAIPlanResult 调用：
  - 6024: `// v5.20 SEC-2 修复：LLM 错误消息可能含 4MB 响应体...`
  - 6025: `errMsg := truncateForLog(err.Error(), 500)`
  - 6030: `if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", errMsg); uerr != nil {`
  - 6032: `}`
- **结论**：旧引用错误（指向 panic 路径），新引用正确指向 LLM 错误路径截断 ✅

**引用 2：`ai_plan_async_test.go:614`（TestGenerateAIPlanMarshalFailure 注释）**
- 旧引用：`api.go:5974-5980` → 指向 `truncateForLog` 函数结尾 + `runAIPlanGeneration` 注释开头，**不是** marshal 失败分支
- 新引用：`api.go:6042-6058` → 指向 marshal 失败分支：
  - 6042: `planBytes, merr := json.Marshal(output)`
  - 6043: `if merr != nil {`
  - 6053: `marshalErrMsg := truncateForLog("marshal plan output: "+merr.Error(), 500)`
  - 6055: `if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", marshalErrMsg); uerr != nil {`
  - 6058: `return`
- **结论**：旧引用错误（指向 truncateForLog 函数），新引用正确指向 marshal 失败分支 ✅

**额外验证**：`ai_plan_shutdown_test.go:282` 的 `api.go:6042-6058` 引用（v5.25 P2-DOC-1 已修正）也正确指向 marshal 失败路径 ✅

#### PWA 版本号更新 ✅

- **sw.js:14**：`const CACHE_NAME = 'v5.28-pwa-20260722';`
  - 版本号格式 `v5.28-pwa-YYYYMMDD` 与历史惯例一致 ✅
  - 日期 `20260722` 与审核日期（2026-07-22）一致 ✅
- **pwa.test.ts:108**：`allowedPrefixes` 数组首位追加 `"v5.28-pwa-"` ✅
  - 正则 `const CACHE_NAME\\s*=\\s*['"]v5\\.28-pwa-` 匹配 sw.js 实际值 ✅
  - 旧版本前缀（v5.19-pwa- ~ v5.27-pwa-）保留，允许回退 ✅
  - 远古版本排除断言（v5.6/v2.9/v5.5）保留 ✅
- **结论**：PWA 版本号同步正确，测试允许列表与 CACHE_NAME 一致

---

## §3 跨切片累积扫描

### §3.1 runAIPlanGeneration 4 路径 shutdownCtx 检查一致性 ✅

grep 确认 `api.go` 中 `s.shutdownCtx.Err()` 恰好 4 处（行 5995/6019/6037/6047），分别对应：
1. panic 路径（行 5995）
2. LLM 错误路径（行 6019）
3. 成功路径（行 6037）
4. marshal 失败路径（行 6047）

4 处检查均在 `s.d.Store.UpdateAIPlanResult(` 调用前，防御性深度一致 ✅

### §3.2 UpdateAIPlanResult 调用计数 ✅

grep 确认 `s.d.Store.UpdateAIPlanResult(` 恰好 4 处（行 6005/6030/6055/6061），与 4 路径一一对应 ✅

### §3.3 状态机边界情况覆盖

| 边界情况 | 状态机处理 | 测试覆盖 |
|----------|------------|----------|
| 单行 `//` 注释 | HasPrefix("//") 跳过 | normalBody line 1 ✅ |
| 跨行 `/* ... */` 块注释 | inBlockComment 状态机 | normalBody lines 3-6 ✅ |
| 同行 `/* ... */` 块注释 | Contains("/*") + Contains("*/") → continue | normalBody line 7 ✅ |
| 代码行 | 计数 | normalBody lines 2,8 ✅ |
| 字符串字面量含 `/* */` | 误跳过整行（已知限制） | limitBody line 2 ✅ |
| 空行 | 不含模式 → 计数（0 次匹配） | 隐式覆盖 |
| `//go:build` 指令 | HasPrefix("//") 跳过 | 隐式覆盖 |

---

## §4 结论

v5.28 正确性维度审核结果：**0 P0 / 0 P1 / 2 P2（可接受现状，不阻塞 tag）**。

v5.27 正确性维度 1 项 P2 defer（P2-V27-CORR-1 状态机不解析字符串字面量）已通过 v5.28 正确闭合：
- P2-V27-CORR-1：限制已用注释显式标记 N/A + 理由说明 ✅
- P2-V27-TC-1：`countShutdownCtxAndUpdateCalls` helper 提取行为一致 + `TestBlockCommentStateMachineStringLiteral` 边界测试期望值正确 ✅
- P2-DOC-NEW-2：2 处行号引用修正均指向正确位置 ✅
- PWA 版本号同步正确 ✅

**核心正确性验证全部通过**：
1. `countShutdownCtxAndUpdateCalls` helper 提取后行为与原内联逻辑完全一致
2. `TestShutdownCtxCheckAllFourPaths` 行为保持不变（仍通过 helper 计数 + >= 4 断言）
3. `TestBlockCommentStateMachineStringLiteral` 期望值经手动推演验证正确
4. 行号引用 `api.go:6042-6058`（marshal 失败）和 `api.go:6024-6032`（LLM 错误截断）均指向正确位置
5. PWA CACHE_NAME=v5.28-pwa-20260722 与 allowedPrefixes 一致

**2 项 P2 均为文档/文案层面的次要问题**（错误消息缺右括号 + 限制注释归因含糊），不影响测试逻辑正确性，可接受现状。

**可 tag v5.28。**
