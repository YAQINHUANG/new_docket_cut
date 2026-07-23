# v5.29 测试覆盖维度对抗审核报告

- **版本**：v5.29（仅测试代码 + 注释 + PWA 配置变更，无生产代码逻辑变更）
- **审核维度**：测试覆盖（参照 `docs/superpowers/audit-checklist.md` §2.4 测试覆盖维度 6 项）
- **审核方法**：状态机边界覆盖分析 + helper 行为一致性验证 + 行号引用核对 + 断言强度评估 + 动态生成逻辑验证
- **审核范围**：v5.29 本轮实际改动的 2 个文件
  - `internal/api/ai_plan_shutdown_test.go`：场景 6-8（代码+行内块注释组合已知限制）+ 4 个边界测试 + DOC-2 注释归因澄清
  - `web/src/pwa.test.ts`：allowedPrefixes 改为动态生成最近 5 个版本
- **审核人**：对抗审核员（测试覆盖维度）
- **审核时间**：2026-07-23
- **结果汇总**：**0 P0 / 0 P1 / 2 P2（可接受现状，defer 至 v5.30+）**

---

## §1 审核重点

1. v5.28 defer 的 P2-V28-TC-1 收尾：场景 6-8 是否充分覆盖「代码+行内块注释」组合的各种情况
2. v5.28 defer 的 P2-V28-TC-2 收尾：4 个边界测试是否覆盖 helper 的基本边界
3. v5.28 defer 的 P2-V28-TC-3 收尾：allowedPrefixes 动态生成是否有配套测试验证长度
4. 断言强度是否足够（精确 == 断言 vs 宽松断言）
5. DOC-2 注释归因澄清是否准确
6. 是否有遗漏的边界场景

---

## §2 §2.4 测试覆盖维度 6 项逐项检查

### 检查项 1：边界条件覆盖

- **状态**：✅ 通过
- **事实**：
  - `countShutdownCtxAndUpdateCalls` helper 新增 4 个边界子测试：空字符串、纯注释、未闭合块注释、无目标字面量，全部期望 `(0,0)`，手动跟踪状态机执行路径均正确
  - 场景 6-8 覆盖 3 种「代码+行内块注释」组合：代码后跟行内块注释、行内块注释后跟代码、多个行内块注释夹代码，全部标注为已知限制（codeCount=0）
  - 场景 5 覆盖字符串字面量含 `/* */` 的已知限制（codeCount=2）
- **评估**：边界覆盖充分。helper 从 v5.28 的 5 种正常场景扩展到 v5.29 的 5+3+4=12 种场景，覆盖正常行为、已知限制、基本边界三个维度

### 检查项 2：mock 假阳性

- **状态**：✅ 通过（本轮无新增 mock）
- **事实**：本轮改动仅扩展 `TestBlockCommentStateMachineStringLiteral` 的输入字符串和 `pwa.test.ts` 的动态生成逻辑，未引入新 mock。既有 mock（`mockLLMClient`）的假阳性风险已在 v5.21-v5.28 审核中评估
- **评估**：无新增 mock 假阳性风险

### 检查项 3：断言强度

- **状态**：✅ 通过
- **事实**：
  - 场景 6-8：精确 `!= 0` 断言（`trailingCodeCount != 0` / `leadingCodeCount != 0` / `multiCodeCount != 0`），强度充分
  - 4 个边界子测试：精确 `(0,0)` 双断言（`codeCount != 0 || updateCount != 0`），同时验证两个返回值
  - `allowedPrefixes` 长度断言：`expect(allowedPrefixes.length).toBe(keepRecent)` —— 精确 `===` 断言，验证动态生成逻辑的长度正确性
  - CACHE_NAME 匹配断言：`expect(matched).toBe(true)` + 3 个 `not.toMatch` 排除旧版本漂移
- **评估**：断言强度充分，全部使用精确 `==` 断言而非宽松断言（如 `>=` / `toBeTruthy`）

### 检查项 4：cleanup 验证

- **状态**：✅ 通过（本轮无新增资源）
- **事实**：本轮改动未引入新资源（文件/连接/goroutine）。`TestBlockCommentStateMachineStringLiteral` 为纯函数测试，无外部资源。`pwa.test.ts` 为静态文件内容测试，无外部资源
- **评估**：无新增 cleanup 需求

### 检查项 5：跨平台

- **状态**：✅ 通过
- **事实**：
  - `countShutdownCtxAndUpdateCalls` 使用 `strings.Split(funcBody, "\n")` —— Go 的 `strings.Split` 对 `\n` 分割在 Windows（`\r\n`）上会在行末留 `\r`，但 `strings.TrimSpace(line)` 会去除 `\r`，因此跨平台行为一致
  - `pwa.test.ts` 使用 `Array.from` + 模板字符串生成前缀，无路径操作，跨平台无差异
- **评估**：跨平台风险已隐式处理（`TrimSpace` 去 `\r`）

### 检查项 6：回归测试

- **状态**：✅ 通过
- **事实**：
  - 场景 6-8 本身即为 v5.28 P2-V28-TC-1 的回归测试——验证状态机对「代码+行内块注释」组合的已知限制行为
  - 4 个边界子测试为 v5.28 P2-V28-TC-2 的回归测试——验证 helper 基本边界
  - `allowedPrefixes` 长度断言为 v5.28 P2-V28-TC-3 的回归测试——验证动态生成逻辑不无限膨胀
  - DOC-2 注释归因澄清（`api.go:6053`）经核对准确（api.go:6053 确为 `truncateForLog("marshal plan output: "+merr.Error(), 500)`）
- **评估**：回归测试覆盖充分，每个 v5.28 defer P2 均有配套回归

---

## §3 场景 6-8 覆盖充分性评估

### §3.1 已覆盖场景

| 场景 | 输入 | 期望 codeCount | 状态机行为 | 评估 |
|------|------|----------------|------------|------|
| 6 | `s.shutdownCtx.Err() /* trailing */` | 0 | 行含 `/*` → continue 跳过整行 | ✅ 正确验证已知限制 |
| 7 | `/* leading */ s.shutdownCtx.Err()` | 0 | 行含 `/*` → continue 跳过整行 | ✅ 正确验证已知限制 |
| 8 | `/* a */ s.shutdownCtx.Err() /* b */` | 0 | 行含 `/*` → continue 跳过整行 | ✅ 正确验证已知限制 |

### §3.2 状态机逻辑手动跟踪验证

核对 `countShutdownCtxAndUpdateCalls` 行 511-516 的逻辑：
```go
if strings.Contains(trimmedLine, "/*") {
    if !strings.Contains(trimmedLine, "*/") {
        inBlockComment = true
    }
    continue  // 无论是否含 */，只要含 /* 就跳过整行
}
```

- 场景 6：`trimmedLine = "s.shutdownCtx.Err() /* trailing comment */"` → 含 `/*` → 进入 if → 含 `*/` → 不设 inBlockComment → `continue` 跳过 → codeCount 不增 → 期望 0 ✅
- 场景 7：`trimmedLine = "/* leading */ s.shutdownCtx.Err()"` → 含 `/*` → 进入 if → 含 `*/` → 不设 inBlockComment → `continue` 跳过 → codeCount 不增 → 期望 0 ✅
- 场景 8：`trimmedLine = "/* a */ s.shutdownCtx.Err() /* b */"` → 含 `/*` → 进入 if → 含 `*/` → 不设 inBlockComment → `continue` 跳过 → codeCount 不增 → 期望 0 ✅

### §3.3 覆盖充分性结论

场景 6-8 覆盖了 3 种典型的「代码+行内块注释」组合模式：
1. 代码在前、注释在后（场景 6）
2. 注释在前、代码在后（场景 7）
3. 注释夹代码（场景 8）

这 3 种模式穷尽了单行内代码与行内块注释的相对位置组合。覆盖充分。

---

## §4 4 个边界测试覆盖充分性评估

| 子测试 | 输入 | 期望 (codeCount, updateCount) | 状态机行为 | 评估 |
|--------|------|-------------------------------|------------|------|
| empty string | `""` | (0, 0) | `strings.Split("", "\n")` → `[""]` → 1 次循环 → TrimSpace 后空字符串 → 不含 `/*` 或 `//` → 不含目标字面量 → 不计入 | ✅ |
| pure comments | `// only comments\n/* block */\n/* multi\nline\nblock\n*/` | (0, 0) | 行 1 `//` 前缀跳过；行 2 `/*` 含 `*/` 跳过；行 3-6 `/*` 不含 `*/` 进入块注释 → 行 4-5 块注释内跳过 → 行 6 含 `*/` 退出块注释 | ✅ |
| unclosed block comment | `/* unclosed\ns.shutdownCtx.Err()\ns.d.Store.UpdateAIPlanResult(` | (0, 0) | 行 1 `/*` 不含 `*/` → inBlockComment=true → 行 2-3 块注释内跳过 → 直到结束未闭合 | ✅ |
| no target literals | `x := 1\ny := 2\nz := x + y` | (0, 0) | 3 行代码均不含目标字面量 → codeCount/updateCount 均为 0 | ✅ |

**结论**：4 个边界测试覆盖了 helper 的 4 种基本边界：
1. 空输入（empty string）
2. 全注释无代码（pure comments）
3. 异常输入——未闭合块注释（unclosed block comment）
4. 全代码无目标（no target literals）

覆盖充分。

---

## §5 allowedPrefixes 动态生成测试覆盖评估

### §5.1 动态生成逻辑验证

`pwa.test.ts:107-115` 的测试逻辑：
```typescript
const currentVersion = 28;
const keepRecent = 5;
const allowedPrefixes = Array.from({ length: keepRecent }, (_, i) => `v5.${currentVersion - i}-pwa-`);
// 生成：["v5.28-pwa-", "v5.27-pwa-", "v5.26-pwa-", "v5.25-pwa-", "v5.24-pwa-"]
```

**配套验证**：
1. **长度断言**：`expect(allowedPrefixes.length).toBe(keepRecent)` —— 验证动态生成不无限膨胀 ✅
2. **匹配断言**：`expect(matched).toBe(true)` —— 验证 CACHE_NAME 匹配 5 个前缀之一 ✅
3. **排除断言**：3 个 `not.toMatch` 排除 v5.6/v2.9/v5.5 漂移 ✅

### §5.2 覆盖充分性结论

动态生成的核心风险是「列表膨胀」和「版本漂移」。测试通过长度断言 + 匹配断言 + 排除断言三重验证，覆盖充分。

**注意**：`currentVersion = 28` 硬编码，每次发版需手动更新。这是有意设计（与 sw.js 的 CACHE_NAME 手动更新一致），非遗漏。

---

## §6 P0/P1/P2 汇总

### §6.1 P0/P1

**无 P0 / 无 P1 级问题。**

### §6.2 P2 级问题

#### P2-V29-TC-1：状态机未覆盖「行注释 + 行内块注释同行」组合

- **代码位置**：`internal/api/ai_plan_shutdown_test.go:546-652`（`TestBlockCommentStateMachineStringLiteral`）
- **事实**：状态机逻辑为「先检查 `//` 前缀跳过，再检查 `/*` 跳过整行」。若代码行形如 `code // comment /* not-a-real-block */`，`//` 前缀检查不触发（行不以 `//` 开头），但 `/*` 检查触发，整行被跳过——包括 `code` 部分。然而若代码行形如 `// comment /* fake */`，`//` 前缀检查先触发，整行被跳过，`/*` 检查不执行——行为正确。
  
  但存在一种边缘组合：`s.shutdownCtx.Err() // line comment /* not closed */`。此行以代码开头、含 `//` 但不以 `//` 开头，状态机会先检查 `/*`（行 511），发现含 `/*` → 跳过整行。`s.shutdownCtx.Err()` 被误跳过。
  
- **影响**：`runAIPlanGeneration` 实际无此模式（api.go:5986-6064 无 `code // comment /* ... */` 形式）。与场景 6-8 同级已知限制
- **修复建议**：可追加场景 9 验证此边缘组合，标注为已知限制。或接受现状——与场景 6-8 行为一致（行含 `/*` 即跳过）
- **评估**：可接受现状。defer 至 v5.30+

#### P2-V29-TC-2：`currentVersion` 硬编码需手动更新

- **代码位置**：`web/src/pwa.test.ts:107`
- **事实**：`const currentVersion = 28` 硬编码。每次发版需手动更新此值 + sw.js 的 CACHE_NAME。若忘记更新，`allowedPrefixes` 生成的 5 个前缀（v5.24-v5.28）仍包含当前 CACHE_NAME（v5.28-pwa-...），测试仍 PASS——但下一版本（v5.29）若仅更新 CACHE_NAME 而未更新 `currentVersion`，`allowedPrefixes` 仍为 v5.24-v5.28，不包含 v5.29，测试会 FAIL
- **影响**：测试 FAIL 会提醒开发者更新 `currentVersion`，因此不会静默漂移。但增加了发版时的手动步骤
- **修复建议**：考虑从 package.json 或构建配置动态读取版本号，或在发版 checklist 中明确标注此更新点
- **评估**：可接受现状——既有设计延续（v5.19-v5.28 均为手动更新），非 v5.29 新增问题。defer 至 v5.30+ 或产品演进时处理

---

## §7 v5.28 defer P2 收尾状态

| ID | 状态 | 说明 |
|----|------|------|
| P2-V28-TC-1（代码+行内块注释组合场景） | ✅ 已修复 | 新增场景 6-8，覆盖 3 种相对位置组合，标注已知限制 |
| P2-V28-TC-2（基本边界测试） | ✅ 已修复 | 新增 4 个子测试：空字符串/纯注释/未闭合块注释/无目标字面量 |
| P2-V28-TC-3（allowedPrefixes 膨胀） | ✅ 已修复 | 改为动态生成最近 5 个版本 + 长度断言 + 匹配断言 |

v5.28 的 3 项 defer P2 全部正确收尾，零遗留。

---

## §8 DOC-2 注释归因澄清核对

| 引用位置 | 修正内容 | api.go 实际行号 | 核对结果 |
|----------|----------|-----------------|----------|
| `TestMarshalFailureWritesFailedStatus` 注释（行 379） | `api.go:6053` | 行 6053: `marshalErrMsg := truncateForLog("marshal plan output: "+merr.Error(), 500)` | ✅ 准确 |

---

## §9 结论

v5.29 测试覆盖维度审核结果：**0 P0 / 0 P1 / 2 P2（可接受现状，defer 至 v5.30+）**。

v5.28 的 3 项 defer P2 全部正确收尾：
- P2-V28-TC-1：场景 6-8 覆盖 3 种「代码+行内块注释」组合，断言强度充分（精确 `== 0`），状态机行为手动跟踪验证正确
- P2-V28-TC-2：4 个边界子测试覆盖 helper 的 4 种基本边界（空输入/全注释/未闭合/无目标），期望值与状态机行为一致
- P2-V28-TC-3：allowedPrefixes 改为动态生成 + 长度断言 + 匹配断言 + 排除断言，三重验证覆盖充分

DOC-2 注释归因澄清准确（api.go:6053 核对一致）。§2.4 测试覆盖维度 6 项全部通过。

2 项新 P2 均为可接受现状：
- P2-V29-TC-1：边缘组合（`code // comment /* ... */`）与场景 6-8 同级已知限制，`runAIPlanGeneration` 无此模式
- P2-V29-TC-2：`currentVersion` 硬编码为既有设计延续，测试 FAIL 会提醒更新，不会静默漂移

**可 tag v5.29。**
