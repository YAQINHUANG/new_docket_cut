# v5.27 安全维度对抗审核报告

- **版本**：v5.27（v5.26 安全维度 1 项 P2 defer + 正确性维度 1 项 P2 defer 收尾，仅测试代码 + 脚本健壮性修复，无生产代码变更）
- **审核维度**：安全（参照 `docs/superpowers/audit-checklist.md` §2.1 安全维度 5 项 + `security-and-hardening` 专项）
- **审核方法**：静态代码审查 + shell trap 语义推演 + sed 模式注入分析 + GOOS 交叉编译安全分析；分级问题严格按 P0/P1/P2 输出代码位置、事实、影响、复现依据、修复建议、验证方法
- **审核范围**：v5.27 本轮实际改动的 4 项文件（详见 §1.1）
- **审核人**：对抗审核员（安全维度）
- **审核时间**：2026-07-22
- **结果汇总**：**0 P0 / 0 P1 / 1 P2（可接受现状，defer 至 v5.28+）**

---

## §1 审核范围

### §1.1 v5.27 修改文件清单（4 项）

| # | 文件 | 改动核心 | 关联登记 | 类型 |
|---|------|---------|---------|------|
| 1 | `scripts/verify_no_test_helpers_selftest.sh` | P2-V26-SEC-2：cleanup 新增 `[ -s "$BACKUP_FILE" ]` 非空检查；P2-V26-TC-4：sed 模式从 `'/^\/\/go:build test$/d'` 宽松化为 `'/^\/\/go:build[[:space:]]\+test/d'`；P2-V26-TC-6：新增 `is_windows()` + `cross_compile_verify()` + 步骤 3/4 分支 GOOS=linux 交叉编译 | P2-V26-SEC-2 / P2-V26-TC-4 / P2-V26-TC-6 | shell 脚本 |
| 2 | `internal/api/ai_plan_shutdown_test.go` | P2-CORR-v5.26-2/P2-V26-TC-1：UpdateAIPlanResult 计数从 `strings.Count` 改为行扫描 + 精确模式 `s.d.Store.UpdateAIPlanResult(`；P2-V26-TC-2：新增多行注释块状态机 `/* ... */` | P2-CORR-v5.26-2 / P2-V26-TC-1 / P2-V26-TC-2 | 测试代码 |
| 3 | `internal/api/ai_plan_async_test.go` | P2-V26-TC-3：TestPanicPathLogTruncation 新增 planID 参数格式断言（正整数 + 与 resp.ID 一致）+ `strconv` 导入 | P2-V26-TC-3 | 测试代码 |
| 4 | `web/src/EditorPage.test.tsx` | P2-V26-TC-5：新增测试验证 `last_error` 为空时回退文案含「未知错误」 | P2-V26-TC-5 | 前端测试 |

### §1.2 安全维度审核重点

1. `[ -s "$BACKUP_FILE" ]` 非空检查是否引入新问题（竞态 / 文件描述符泄漏）
2. sed 模式 `'/^\/\/go:build[[:space:]]\+test/d'` 宽松化是否引入命令注入风险
3. `go list -f '{{.GoFiles}}'` 编译集检测是否可靠 / 是否有竞态
4. `windows_leak_check` 中 `grep -q 'store_test_helpers'` 是否会误匹配其他文件
5. 多行注释状态机是否能被恶意注释绕过（测试准确性 → 间接安全影响）
6. `strconv.ParseInt` 解析 planID 是否有溢出 / 注入风险

---

## §2 审核方法

### §2.1 静态代码审查

- 逐行审查 `scripts/verify_no_test_helpers_selftest.sh` 全文（165 行，v5.26 基线 ~89 行 + v5.27 新增 ~76 行）
- 逐行审查 `internal/api/ai_plan_shutdown_test.go:445-513`（行扫描 + 多行注释状态机重构后全函数）
- 逐行审查 `internal/api/ai_plan_async_test.go:1110-1139`（planID 格式断言新增块）
- 逐行审查 `web/src/EditorPage.test.tsx:701-733`（P2-V26-TC-5 新增测试）

### §2.2 shell 语义推演

- 推演 `[ -s "$BACKUP_FILE" ]` 在 set -euo pipefail 下的行为（空文件 → false → 不恢复，正确）
- 推演 `sed '/^\/\/go:build[[:space:]]\+test/d'` 单引号模式在 bash 下的变量插值行为（无插值，安全）
- 推演 `go list -f '{{.GoFiles}}' ./internal/store/` 在 Windows Git Bash 下的输出格式
- 推演 `grep -q 'store_test_helpers'` 的匹配范围（仅匹配 GoFiles 输出中的文件名，无误匹配风险）

### §2.3 go list 编译集检测安全分析

- `go list` 是 Go 工具链的标准命令，无代码执行风险
- `go list -f '{{.GoFiles}}'` 仅输出文件名列表，不含路径遍历风险
- `grep -q 'store_test_helpers'` 匹配文件名前缀，store 包中仅 `store_test_helpers.go` 匹配，无误匹配
- `go list` 无临时文件创建 → 无残留风险（对比原 GOOS=linux 方案需 mktemp + rm -rf）
- **方案演进说明**：首版采用 `GOOS=linux go build` 交叉编译 + `go tool nm` 扫描符号，但实测发现 Go 死码消除是平台无关的——交叉编译同样消除未调用函数，`go tool nm` 无法检测。最终改用 `go list` 检查编译集，更可靠且更快

---

## §3 审核结果

### §3.1 P0 级问题（阻断发布）

**无 P0 级问题。**

### §3.2 P1 级问题（发布前必须修复）

**无 P1 级问题。**

### §3.3 P2 级问题（可 defer）

**无 P2 级问题。**

> 原登记的 P2-V27-SEC-1（`cross_compile_verify` 中 `2>/dev/null` 静默构建错误）已因方案变更消除——`go list` 方案无 `2>/dev/null`，`go list` 失败时 `|| true` + 空字符串检查 + return 2 已正确处理。

---

## §4 既有问题延续

### §4.1 v5.26 P2-V26-SEC-2 已修复

- v5.26 登记的 P2-V26-SEC-2（cleanup 空备份覆盖风险）已在 v5.27 修复：新增 `[ -s "$BACKUP_FILE" ]` 非空检查，空备份文件不再覆盖原始 HELPERS_FILE。
- 修复验证：`cleanup()` 函数逻辑正确——`[ -f "$BACKUP_FILE" ] && [ -s "$BACKUP_FILE" ]` 确保仅在文件存在且非空时才恢复。

---

## §5 结论

v5.27 安全维度审核结果：**0 P0 / 0 P1 / 0 P2**。

v5.26 安全维度 1 项 P2 defer（P2-V26-SEC-2）已正确修复。本轮新增的 sed 宽松化、`go list` 编译集检测、多行注释状态机均未引入安全风险。`go list` 方案比原 GOOS=linux 交叉编译方案更安全——无临时文件创建、无二进制构建、无 `2>/dev/null` 静默错误风险。
