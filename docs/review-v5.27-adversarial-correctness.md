# v5.27 正确性维度对抗审核报告

- **版本**：v5.27（v5.26 正确性维度 2 项 P2 defer 收尾，仅测试代码 + 脚本修复，无生产代码变更）
- **审核维度**：正确性（参照 `docs/superpowers/audit-checklist.md` §2.2 正确性维度）
- **审核方法**：逐行代码审查 + 边界条件分析 + 状态机正确性验证 + 断言强度评估
- **审核范围**：v5.27 本轮实际改动的 4 项文件（同 §1.1）
- **审核人**：对抗审核员（正确性维度）
- **审核时间**：2026-07-22
- **结果汇总**：**0 P0 / 0 P1 / 1 P2（可接受现状，defer 至 v5.28+）**

---

## §1 审核重点

1. P2-CORR-v5.26-2/P2-V26-TC-1：UpdateAIPlanResult 计数从 `strings.Count(funcBody, "UpdateAIPlanResult")` 改为行扫描 + 精确模式 `s.d.Store.UpdateAIPlanResult(` 是否正确排除 log.Printf 字面量
2. P2-V26-TC-2：多行注释块状态机 `/* ... */` 是否正确处理所有边界情况（同行 `/* */`、跨行 `/* ... */`、嵌套）
3. P2-V26-TC-3：planID 参数格式断言是否正确解析 log 中的 planID 值
4. P2-V26-TC-5：「未知错误」回退文案断言是否与生产代码契约一致
5. sed 模式宽松化 `'/^\/\/go:build[[:space:]]\+test/d'` 是否过宽（误删非目标行）

---

## §2 审核结果

### §2.1 P0/P1

**无 P0 / 无 P1 级问题。**

### §2.2 P2 级问题（可 defer）

#### P2-V27-CORR-1：多行注释状态机不解析字符串字面量中的 `/* */`

- **代码位置**：`internal/api/ai_plan_shutdown_test.go:472-498`
- **事实**：多行注释状态机使用 `strings.Contains(trimmedLine, "/*")` 检测块注释开始，但不解析字符串字面量。若 `runAIPlanGeneration` 函数体中存在 `log.Printf("regex: /* */")` 形式的字符串，状态机会错误地将该行视为注释块开始
- **影响**：当前 `runAIPlanGeneration` 实际无此模式（已通过 grep 确认），不影响现有测试正确性。但若未来代码新增含 `/*` 的字符串字面量，状态机可能误判导致计数偏低
- **复现依据**：在 `api.go` 的 `runAIPlanGeneration` 函数中添加 `log.Printf("pattern /* test */")` 后运行测试
- **修复建议**：如需严格处理，可用 Go AST 解析器替代字符串扫描（但代价过高，当前可接受）
- **验证方法**：grep `runAIPlanGeneration` 函数体中的字符串字面量，确认无 `/*` 出现
- **评估**：可接受现状——runAIPlanGeneration 实际无此模式，状态机注释中已记录此限制。defer 至 v5.28+

### §2.3 各修复正确性验证

#### P2-CORR-v5.26-2 / P2-V26-TC-1 正确性

- **验证**：grep 确认 `api.go` 中 `s.d.Store.UpdateAIPlanResult(` 恰好 4 处（行 6005/6030/6055/6061），`log.Printf` 中含 "UpdateAIPlanResult" 的有 9 处。旧实现 `strings.Count(funcBody, "UpdateAIPlanResult")` = 4 + 9 = 13，新实现 `strings.Count(line, "s.d.Store.UpdateAIPlanResult(")` = 4。计数从 13 降为 4，精确匹配实际代码调用。
- **结论**：修复正确，精确模式有效排除 log.Printf 字面量。

#### P2-V26-TC-2 多行注释状态机正确性

- **边界情况 1（同行 `/* ... */`）**：`if strings.Contains(trimmedLine, "/*") && !strings.Contains(trimmedLine, "*/")` → 同行有 `*/` 时不进入块注释状态，整行 continue 跳过。正确。
- **边界情况 2（跨行 `/* ... */`）**：`/*` 行进入 `inBlockComment = true`，后续行检查 `*/` 退出。正确。
- **边界情况 3（`//` 单行注释在 `/* */` 块外）**：先检查块注释状态，再检查 `//` 前缀。正确。
- **边界情况 4（`//go:build test` 行）**：`HasPrefix("//")` 跳过。正确。
- **结论**：状态机正确处理所有常见边界情况。

#### P2-V26-TC-3 planID 格式断言正确性

- **验证**：log 格式为 `runAIPlanGeneration panic planID=%d: %s`。断言提取 `planID=` 之后的数字部分（到 `:` 或空格为止），`strconv.ParseInt` 解析为 int64，断言 > 0 且与 `resp.ID` 一致。
- **边界情况**：若 planID 为 0 或负数 → `loggedPlanID <= 0` 断言失败。若 planID 非数字 → `ParseInt` 返回 error，断言失败。若 log 中无 planID → `panicStart < 0` 断言失败。
- **结论**：断言逻辑正确，覆盖所有异常情况。

#### P2-V26-TC-5 「未知错误」回退文案正确性

- **验证**：生产代码 `EditorPage.tsx:1177`：`setLastError(\`AI 计划生成失败：${status.last_error || "未知错误"}，可重试\`)`。测试 mock `last_error: ""` → 空字符串为 falsy → 回退 "未知错误"。断言 `toContain("未知错误")` + `toContain("失败")` + `toContain("重试")`。
- **结论**：断言与生产代码契约一致，正确验证回退逻辑。

#### sed 模式宽松化正确性

- **验证**：`'/^\/\/go:build[[:space:]]\+test/d'` 匹配 `//go:build test`、`//go:build test && !production`、`//go:build test ` (尾部空格)。不匹配 `//go:buildtesting`（`[[:space:]]\+` 要求至少一个空白字符）。模式宽度合理，不会误删非目标行。
- **结论**：sed 模式宽松化正确，仅匹配 `//go:build` 后紧跟空白 + `test` 的行。

---

## §3 结论

v5.27 正确性维度审核结果：**0 P0 / 0 P1 / 1 P2（可接受现状，defer 至 v5.28+）**。

v5.26 正确性维度 2 项 P2 defer（P2-CORR-v5.26-1 + P2-CORR-v5.26-2）已正确修复。UpdateAIPlanResult 精确模式计数、多行注释状态机、planID 格式断言、「未知错误」回退文案、sed 模式宽松化均验证正确。唯一 P2 为状态机不解析字符串字面量中的 `/* */`，但 runAIPlanGeneration 实际无此模式，不影响现有测试。
