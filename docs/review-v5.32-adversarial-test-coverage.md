# v5.32 对抗审核报告 — 测试覆盖维度

**审核日期**：2026-07-23
**审核范围**：v5.32 test:stress 脚本修复 + v5.31 文档漂移修复

## 1. 审核项

### 1.1 test-stress.mjs 自身测试覆盖

**结论**：✅ 通过（可接受现状）

- test-stress.mjs 是开发者 CLI 工具（非生产代码），手动验证已充分：
  - `--repeat 2` formatError.test.ts → 2/2 PASS
  - 参数解析（--repeat N / --repeat=N / STRESS_REPEAT / 默认 10）经代码审查确认
  - 边界处理（无参数 / 非数字 / 启动失败）经代码审查确认
- 不为 CLI 工具新增单元测试——避免过度工程化（项目约定：最小改动，不为一次性操作创建抽象）

### 1.2 v5.31 P2 defer 闭合验证

**结论**：✅ 通过

- P2-V31-TC-1（test:stress `--repeat` Vitest 4.x 不支持）：**已闭合**
  - 替代方案：`web/scripts/test-stress.mjs` 跨平台 Node.js 循环
  - `web/package.json` test:stress 脚本更新
  - 手动验证 2/2 PASS
- v5.31 test-coverage 报告 §1.6 「verify_no_test_helpers：脚本不存在」：**已修正为脚本存在**
  - 实际脚本：`scripts/verify_no_test_helpers_in_prod.sh` + `scripts/verify_no_test_helpers_selftest.sh`
  - Windows 平台无法直接运行 bash 脚本（需 WSL/git bash），Docker 真机冒烟（Linux）中已验证

### 1.3 全量测试结果

**结论**：✅ 通过

| 测试套件 | 结果 |
|----------|------|
| Go 13 包（`go test -tags test ./... -short`） | 全绿 |
| Vitest（`npx vitest run`） | 813/813 PASS（38 files） |
| tsc（`npx tsc --noEmit`） | 0 错误 |
| vite build | 成功（543ms） |
| test:stress（`node scripts/test-stress.mjs src/utils/formatError.test.ts --repeat 2`） | 2/2 PASS |

### 1.4 formatError 测试计数一致性

**结论**：✅ 已修正

- 实测 `formatError.test.ts` = 7 tests（非 v5.31 文档声称的 8）
- 已修正文件：AGENTS V127 / CLAUDE V127 / CHANGELOG [v5.31] / 路线图 V66 / 主报告 / test-coverage 报告（6 处）
- v5.31 test-coverage 报告 §1.1 原本就写「7 个单元测试」（正确），无需修改

## 2. 汇总

| 严重度 | 数量 | 状态 |
|--------|------|------|
| P0 | 0 | — |
| P1 | 0 | — |
| P2 | 0 | — |

**审核结论**：测试覆盖维度 0 P0 / 0 P1 / 0 P2，通过。v5.31 P2 defer（test:stress）已闭合。
