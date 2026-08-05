# v5.37 测试结果汇总

**日期**：2026-07-27
**基线 HEAD**：563932b（v5.36.1）
**任务**：P2-V36-TC-1 StoragePanel 测试稳定性修复

## 1. 根因调查

### 1.1 复现数据

| 运行 | 类型 | 结果 | 耗时 | v5.13-7 超时 |
|------|------|------|------|-------------|
| Run 1（修复前） | 单文件 | 2 FAIL (40/42) | 51.44s | ✗ Test timed out in 5000ms |
| Run 2（修复前） | 单文件 | 42/42 PASS | 6.86s | — |
| Run 3（修复后） | 单文件 | 42/42 PASS | 7.27s | — |
| Run 4（修复后） | 全量套件 | 843/843 PASS | 287.18s | — |
| Run 5（修复后） | 全量套件 | 843/843 PASS | 331.12s | — |
| Run 6-8（修复后） | 全量套件 3 连 | 3/3 PASS | ~300s/次 | — |

### 1.2 根因

**错误信息**：`Error: Test timed out in 5000ms`（vitest 默认 test 超时，非 waitFor 超时）

**根因**：vitest 默认 test 超时 5s 不足。v5.13-7 / v5.13-5b 含多个 `waitFor`（含 2 处 `{ timeout: 5000 }`），环境负载下 jsdom setup/teardown 累积耗时（单文件 environment 可达 34.60s vs 正常 3.07s）使多 waitFor 测试整体超过 5s test 超时。

**关键证据**：

- 单文件 Run 1：environment 34.60s（异常），2 测试超时
- 单文件 Run 2：environment 3.07s（正常），42/42 PASS
- 同一代码、同一机器，仅环境负载差异 → 资源竞争假说确认

### 1.3 修复路径选择

| 路径 | 描述 | 适用性 |
|------|------|--------|
| A（waitFor timeout 5000→10000） | 提高 waitFor 超时 | ✗ 不适用：根因是 test 超时非 waitFor 超时 |
| B（describe.configure） | 文件级 test 超时 | △ 可行但需验证 API |
| C（global testTimeout） | 全局 test 超时 | △ 可行但影响全部 42 files |
| **选定（per-test timeout）** | `it(name, fn, 30000)` | ✓ 最小作用域，仅影响 v5.13-7 + v5.13-5b |

**决策**：选用 per-test timeout（`it(name, fn, 30000)`），原因：

1. 最窄作用域：仅影响 2 个 flake 测试
2. 直接修复根因：提高 test 超时（非 waitFor 超时）
3. 不削弱断言强度：断言数量与期望值不变
4. 不掩盖其他测试真实性能问题

## 2. 修复实现

### 2.1 修改文件

`web/src/StoragePanel.test.tsx`：

- Line 1318（v5.13-5b）：`}, 30000);` + 注释
- Line 1393（v5.13-7）：`}, 30000);` + 注释

### 2.2 新增脚本

- `web/scripts/verify-storagepanel-flake.mjs`：单文件 5 连运行验证脚本
- `web/scripts/verify-fullsuite-v537.mjs`：全量套件 N 连运行验证脚本

### 2.3 package.json

新增 `"test:flake:storage": "node scripts/verify-storagepanel-flake.mjs"`

## 3. 全量验证

| 测试套件 | 命令 | 结果 |
|----------|------|------|
| Go 13 包 | `go test -tags test ./... -short -timeout 300s` | ✅ 全绿（api 61.150s，其余 cached） |
| Vitest 全量 | `npx vitest run` × 5 | ✅ 5/5 PASS（843/843），0 次 v5.13-7 超时 |
| Vitest 单文件 | `npx vitest run src/StoragePanel.test.tsx` | ✅ 42/42 PASS |
| tsc | `npx tsc --noEmit` | ✅ 0 错误 |
| vite build | `npx vite build` | ✅ 成功（1.05s，332.50 kB JS） |
| test:stress | `npm run test:stress` | ✅ 10/10 PASS（EditorPage 118 tests × 10 轮） |
| verify:viz-colors | `npm run verify:viz-colors` | ✅ exit 0（11 项双源一致） |
| 真机浏览器回归 | `node scripts/browser-smoke-v537.mjs` | ✅ 7/7 ALL PASS |

## 4. 真机浏览器回归（7/7 PASS）

| 用例 | 状态 |
|------|------|
| S-5-后续-1 CSP nonce 后端注入 | ✅ PASS |
| C-8/D-8 数据可视化色 | ✅ PASS |
| C-9 密集工具栏响应式 | ✅ PASS |
| CQ-1 container query | ✅ PASS |
| TC-1 FOUC 回归 | ✅ PASS |
| TC-3 WCAG AA 回归 | ✅ PASS（最低 5.169） |
| 深色模式功能回归 | ✅ PASS |

## 5. 完成标准核对

- [x] P2-V36-TC-1：根因调查完成（vitest 默认 test 超时 5s 不足，环境负载下累积超时）
- [x] 修复路径选定（per-test timeout 30000ms）并应用
- [x] 修复未削弱断言强度（断言数量与期望值不变）
- [x] 连续 5 次 npx vitest run 全套件 PASS，0 次 v5.13-7 超时失败
- [x] 单文件基线对比：npx vitest run src/StoragePanel.test.tsx 仍 42/42 PASS
- [x] 回归验证：v5.36 已闭合 7 项真机浏览器回归 PASS
- [x] Go 13 包全绿
- [x] Vitest 全绿（基线 843，无新增/删除测试）
- [x] tsc 0 错误
- [x] vite build 成功
- [x] test:stress 10/10 PASS
- [x] verify:viz-colors exit 0
- [x] 5 份分维度对抗审核报告
- [x] 文档同步
- [x] 自动 commit 完成
