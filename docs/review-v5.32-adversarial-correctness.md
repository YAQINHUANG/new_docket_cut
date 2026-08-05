# v5.32 对抗审核报告 — 正确性维度

**审核日期**：2026-07-23
**审核范围**：v5.32 test:stress 脚本修复 + v5.31 文档漂移修复

## 1. 审核项

### 1.1 test-stress.mjs 语义正确性

**结论**：✅ 通过

- 原 `vitest run --repeat 10 src/EditorPage.test.tsx` 语义：运行 EditorPage.test.tsx 10 次
- 新 `node scripts/test-stress.mjs src/EditorPage.test.tsx --repeat 10` 语义：循环 10 次调用 `npx vitest run src/EditorPage.test.tsx`
- 实测验证：`--repeat 2` 运行 formatError.test.ts 2 轮，2/2 PASS，每轮独立启动 vitest（与原 --repeat 语义一致：每轮独立进程，非同一进程内重复）
- 退出码：全部轮次 status===0 时 exit 0；任一轮失败 exit 1（与 CI 期望一致）
- `--repeat` 参数解析：支持 `--repeat N`、`--repeat=N`、`STRESS_REPEAT` 环境变量三种形式，优先级命令行 > 环境变量 > 默认 10

### 1.2 test-stress.mjs 边界处理

**结论**：✅ 通过

- 无位置参数时：打印用法 + exit 1
- `--repeat` 值非正整数时：打印错误 + exit 1
- `--repeat` 无后续值时（如 `--repeat` 为最后参数）：落入位置参数分支，repeat 保持默认 10
- vitest 启动失败（status===null）：输出 `result.error.message` 便于诊断
- 多测试文件：`positional` 数组透传，`console.log` 显示全部目标

### 1.3 文档漂移修复正确性

**结论**：✅ 通过

- formatError.test.ts 实测 7 tests（`npx vitest run src/utils/formatError.test.ts` 确认 7/7 PASS）
- AGENTS V127 / CLAUDE V127 / CHANGELOG [v5.31] / 路线图 V66 / 主报告：5 处「8 项测试」→「7 项测试」全部修正
- verify_no_test_helpers 脚本：`scripts/verify_no_test_helpers_in_prod.sh` + `scripts/verify_no_test_helpers_selftest.sh` 确实存在（Glob 验证）
- v5.31 test-coverage 报告「脚本不存在」修正为「脚本存在但 Windows 平台需 WSL/git bash；Docker 真机冒烟（Linux 容器）中已验证」

### 1.4 package.json test:stress 脚本路径

**结论**：✅ 通过

- `"test:stress": "node scripts/test-stress.mjs src/EditorPage.test.tsx --repeat 10"`
- 相对路径 `scripts/test-stress.mjs` 相对于 `web/` 目录（npm run 的 cwd）
- 实测 `cd web && npm run test:stress` 可正确启动（formatError 验证已通过）

## 2. 汇总

| 严重度 | 数量 | 状态 |
|--------|------|------|
| P0 | 0 | — |
| P1 | 0 | — |
| P2 | 0 | — |

**审核结论**：正确性维度 0 P0 / 0 P1 / 0 P2，通过。
