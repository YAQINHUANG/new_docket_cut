# v5.28 测试覆盖维度对抗审核报告

- **版本**：v5.28（v5.27 测试覆盖维度 1 项 P2 defer 收尾，仅测试代码 + 注释 + PWA 配置变更，无生产代码逻辑变更）
- **审核维度**：测试覆盖（参照 `docs/superpowers/audit-checklist.md` §2.4 测试覆盖维度）
- **审核方法**：状态机边界覆盖分析 + helper 提取后行为一致性验证 + 行号引用准确性核对 + 断言强度评估
- **审核范围**：v5.28 本轮实际改动的 4 项文件（同 §1.1）
- **审核人**：对抗审核员（测试覆盖维度）
- **审核时间**：2026-07-22
- **结果汇总**：**0 P0 / 0 P1 / 3 P2（可接受现状，defer 至 v5.29+）**

---

## §1 审核重点

1. P2-V27-TC-1 收尾：`TestBlockCommentStateMachineStringLiteral` 是否充分覆盖状态机的各种场景
2. P2-V27-CORR-1 限制说明：字符串字面量含 `/* */` 的已知限制是否充分文档化 + 配套测试
3. P2-V27-TC-1 helper 提取：`countShutdownCtxAndUpdateCalls` 提取后 `TestShutdownCtxCheckAllFourPaths` 是否仍有效覆盖
4. 是否有遗漏的边界场景（如空字符串、只有注释的函数体、代码 + 行内块注释组合等）
5. P2-DOC-NEW-2 修正的行号引用是否准确（需核对 api.go 实际行号）
6. PWA CACHE_NAME 升级 + allowedPrefixes 追加是否有配套测试覆盖

---

## §2 审核结果

### §2.1 P0/P1

**无 P0 / 无 P1 级问题。**

### §2.2 P2 级问题（可 defer）

#### P2-V28-TC-1：TestBlockCommentStateMachineStringLiteral 遗漏「代码 + 行内块注释」组合场景

- **代码位置**：`internal/api/ai_plan_shutdown_test.go:538-575`（`TestBlockCommentStateMachineStringLiteral`）
- **事实**：状态机在「不在块注释中」分支检测到当前行含 `/*` 时，无论同行是否含 `*/` 都 `continue` 跳过整行（见 `countShutdownCtxAndUpdateCalls` 行 511-516）。这导致以下 3 种「代码 + 行内块注释」组合场景的代码部分被误跳过：
  1. `s.shutdownCtx.Err() /* trailing comment */` — 代码后跟行内块注释，状态机因含 `/*` 跳过整行，`s.shutdownCtx.Err()` 被误跳过，codeCount 偏低
  2. `/* leading */ s.shutdownCtx.Err()` — 行内块注释后跟代码，状态机因含 `/*` 跳过整行，`s.shutdownCtx.Err()` 被误跳过，codeCount 偏低
  3. `/* a */ s.shutdownCtx.Err() /* b */` — 多个行内块注释夹代码，状态机跳过整行
- **影响**：`runAIPlanGeneration` 实际无此模式（已通过源码审查确认 api.go:5986-6064 全部为注释 + 代码调用，无 `code /* comment */` 形式），当前不影响 `TestShutdownCtxCheckAllFourPaths` 的计数正确性。但若未来重构引入此类行内注释模式（如 `s.shutdownCtx.Err() // 已检查` 改为 `s.shutdownCtx.Err() /* 已检查 */`），状态机会误跳过该行，导致 codeCount < 4 测试假阳性失败
- **修复建议**：在 `TestBlockCommentStateMachineStringLiteral` 中追加场景 6-8，构造含 `code /* comment */` 模式的测试字符串，验证状态机当前行为（误跳过整行，codeCount 偏低），并标注为已知限制（与场景 5 同级）
- **验证方法**：
  ```go
  // 场景 6：代码后跟行内块注释（已知限制：状态机误跳过整行）
  inlineBody := `	s.shutdownCtx.Err() /* trailing comment */`
  inlineCodeCount, _ := countShutdownCtxAndUpdateCalls(inlineBody)
  // 期望：0（状态机因含 /* 跳过整行，已知限制）
  if inlineCodeCount != 0 { t.Fatalf(...) }
  ```
- **评估**：可接受现状——`runAIPlanGeneration` 实际无此模式，状态机逻辑简单。defer 至 v5.29+

#### P2-V28-TC-2：未覆盖空字符串、纯注释函数体、未闭合块注释等基本边界

- **代码位置**：`internal/api/ai_plan_shutdown_test.go:538-575`（`TestBlockCommentStateMachineStringLiteral`）
- **事实**：`countShutdownCtxAndUpdateCalls` 作为 v5.28 新提取的独立 helper，缺少以下基本边界测试：
  1. **空字符串**：`countShutdownCtxAndUpdateCalls("")` 应返回 `(0, 0)` — `strings.Split("", "\n")` 返回 `[""]`（1 个空字符串元素），循环执行 1 次但不计入任何计数，预期返回 `(0, 0)`
  2. **纯注释函数体**：`countShutdownCtxAndUpdateCalls("// only comments\n/* block */")` 应返回 `(0, 0)` — 验证无代码行时计数为 0
  3. **未闭合块注释**：`countShutdownCtxAndUpdateCalls("/* unclosed\ns.shutdownCtx.Err()")` 应返回 `(0, 0)` — 状态机进入块注释模式后直到函数体结束仍未闭合，块注释内的字面量应被跳过
  4. **无目标字面量的代码行**：`countShutdownCtxAndUpdateCalls("x := 1\ny := 2")` 应返回 `(0, 0)` — 验证无匹配时计数为 0
- **影响**：当前 `TestShutdownCtxCheckAllFourPaths` 间接覆盖了非空、有代码的场景，但上述 4 种边界未被任何测试覆盖。若未来修改 `strings.Split` 行为或状态机初始化逻辑（如 `inBlockComment` 默认值改为 `true`），空字符串边界会暴露问题
- **修复建议**：在 `TestBlockCommentStateMachineStringLiteral` 中追加上述 4 种边界场景的子测试
- **评估**：可接受现状——helper 逻辑简单，空字符串等边界行为可推理。defer 至 v5.29+

#### P2-V28-TC-3：allowedPrefixes 列表持续膨胀无清理机制

- **代码位置**：`web/src/pwa.test.ts:108`
- **事实**：`allowedPrefixes` 列表已包含 10 个前缀（v5.19 到 v5.28），每次发版追加一个。列表会随版本迭代无限增长，且最早版本（v5.19）仍被保留。这是 v5.19 P1-2 修复后的已知设计（「使用当前已发布版本号列表 + 排除远古版本」），但缺少自动清理机制（如只保留最近 N 个版本）
- **影响**：列表膨胀增加维护成本，且若远古版本前缀被误用（如 v5.19 缓存未清理），可能导致 SW 缓存漂移检测假阳性。但当前 `not.toMatch` 排除规则（v5.6/v2.9/v5.5）已守住明显漂移场景
- **修复建议**：考虑改为动态生成（如 `Array.from({length: 10}, (_, i) => \`v5.${28-i}-pwa-\`)`）或只保留最近 5 个版本
- **评估**：可接受现状——既有设计延续，非 v5.28 新增问题。defer 至 v5.29+ 或产品演进时处理

---

### §2.3 各修复测试覆盖评估

#### P2-V27-TC-1 收尾：TestBlockCommentStateMachineStringLiteral 场景覆盖

- **已覆盖场景**（5 种）：
  1. 单行注释含目标字面量 → 跳过 ✅
  2. 多行块注释含目标字面量 → 跳过 ✅
  3. 同行完整块注释含目标字面量 → 跳过 ✅
  4. 代码行含目标字面量 → 计入 ✅
  5. 字符串字面量含 `/* */` → 已知限制（状态机误跳过）✅
- **断言强度**：强——场景 1-4 用精确 `==` 断言（`codeCount != 1` / `updateCount != 1`），场景 5 用精确 `== 2` 断言并标注已知限制
- **状态机行为验证**：手动跟踪 5 种场景的状态机执行路径，全部与期望值一致
- **结论**：场景覆盖充分，但遗漏「代码 + 行内块注释」组合场景（见 P2-V28-TC-1）和基本边界（见 P2-V28-TC-2）。v5.27 P2-V27-TC-1 defer 项已正确收尾

#### P2-V27-CORR-1 限制说明文档化

- **文档化位置**：`ai_plan_shutdown_test.go:461-467`（注释块）+ `:496-498`（helper 函数注释）
- **说明内容**：明确标注「不解析字符串字面量中的 `/* */`」「runAIPlanGeneration 实际无此模式，可接受」「TestBlockCommentStateMachineStringLiteral 验证此行为」
- **配套测试**：场景 5 已验证已知限制的行为（codeCount=2，非 3），并标注「若未来修复状态机支持字符串感知，此处应改为 3」
- **结论**：限制说明充分文档化，配套测试到位

#### countShutdownCtxAndUpdateCalls helper 提取后行为一致性

- **提取前后行为对比**：
  - 提取前：`TestShutdownCtxCheckAllFourPaths` 内联状态机逻辑
  - 提取后：调用 `countShutdownCtxAndUpdateCalls(funcBody)` 返回 `(codeCount, updateCount)`
  - 逻辑完全一致——逐行扫描 + 跳过单行注释 + 跳过多行块注释 + 精确模式匹配
- **TestShutdownCtxCheckAllFourPaths 有效性**：仍验证 `codeCount >= 4` 和 `updateCount >= 4`，断言强度未降低
- **结论**：helper 提取后行为一致，`TestShutdownCtxCheckAllFourPaths` 仍有效覆盖 4 条路径

#### P2-DOC-NEW-2 行号引用准确性核对

逐项核对 `ai_plan_async_test.go` 中修正的 2 处行号引用：

| 引用位置 | 修正前行号 | 修正后行号 | api.go 实际内容 | 核对结果 |
|----------|-----------|-----------|----------------|----------|
| `TestPanicPathLastErrorTruncation` 注释（行 273） | `行 5996-5998` | `行 6024-6032` | 行 6024: `// v5.20 SEC-2 修复：LLM 错误消息...` ~ 行 6032: `}`（LLM 错误路径截断） | ✅ 准确 |
| `TestGenerateAIPlanMarshalFailure` 注释（行 614） | `api.go:5974-5980` | `api.go:6042-6058` | 行 6042: `planBytes, merr := json.Marshal(output)` ~ 行 6058: `}`（marshal 失败路径） | ✅ 准确 |

- **额外核对**：其他既有行号引用（api.go:5992/6001/5969/6053/5986-6064）全部准确
- **结论**：行号引用全部准确，无需额外测试验证（注释性变更不影响测试逻辑）

#### PWA CACHE_NAME 升级 + allowedPrefixes 追加

- **CACHE_NAME**：`'v5.27-pwa-...'` → `'v5.28-pwa-20260722'`（`sw.js:14`），符合 v5.19 P1-2 修复后的版本同步策略
- **allowedPrefixes**：追加 `"v5.28-pwa-"`（`pwa.test.ts:108`），与 CACHE_NAME 升级同步
- **测试覆盖**：`pwa.test.ts:106-117` 验证 CACHE_NAME 匹配 allowedPrefixes 且排除明显漂移的旧版本（v5.6/v2.9/v5.5）
- **结论**：升级 + 追加符合既有策略，测试覆盖充分

---

## §3 既有问题延续

### §3.1 v5.27 测试覆盖维度 P2 defer 收尾

| ID | 状态 | 说明 |
|----|------|------|
| P2-V27-TC-1 (多行注释状态机缺少配套边界测试) | ✅ 已修复 | 新增 `TestBlockCommentStateMachineStringLiteral`，覆盖 5 种场景（单行注释/多行块注释/同行块注释/代码行/字符串字面量已知限制） |

### §3.2 v5.28 新增 P2 defer 登记

| ID | 优先级 | 问题 | 处置 |
|----|--------|------|------|
| P2-V28-TC-1 | P2 | 状态机遗漏「代码 + 行内块注释」组合场景 | defer 至 v5.29+ |
| P2-V28-TC-2 | P2 | 未覆盖空字符串/纯注释/未闭合块注释等基本边界 | defer 至 v5.29+ |
| P2-V28-TC-3 | P2 | allowedPrefixes 列表持续膨胀无清理机制 | defer 至 v5.29+ 或产品演进 |

---

## §4 结论

v5.28 测试覆盖维度审核结果：**0 P0 / 0 P1 / 3 P2（可接受现状，defer 至 v5.29+）**。

v5.27 测试覆盖维度 1 项 P2 defer（P2-V27-TC-1 多行注释状态机边界测试）已正确收尾——`TestBlockCommentStateMachineStringLiteral` 覆盖 5 种场景，断言强度充分，状态机行为验证正确。`countShutdownCtxAndUpdateCalls` helper 提取后行为一致，`TestShutdownCtxCheckAllFourPaths` 仍有效覆盖 4 条路径。P2-DOC-NEW-2 行号引用全部准确。PWA CACHE_NAME 升级 + allowedPrefixes 追加符合既有策略。

3 项新 P2 均为可接受现状：
- P2-V28-TC-1/TC-2：`runAIPlanGeneration` 实际无相关模式，状态机逻辑简单，当前不影响计数正确性
- P2-V28-TC-3：既有设计延续，非 v5.28 新增问题

**可 tag v5.28。**
