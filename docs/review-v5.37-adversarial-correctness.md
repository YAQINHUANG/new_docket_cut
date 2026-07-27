# v5.37 正确性维度对抗审核报告

**日期**：2026-07-27
**范围**：v5.37 StoragePanel 测试稳定性修复正确性审核
**审核重点**：修复是否削弱断言强度 / 是否掩盖真实 bug / 修复路径选择合理性

## 1. 审核结论

**0 P0 / 0 P1 / 0 P2**

修复未削弱断言强度，未掩盖真实 bug，修复路径选择合理。

## 2. 审核项

### 2.1 断言强度审核

| 测试 | 修改前断言 | 修改后断言 | 削弱? |
|------|-----------|-----------|-------|
| v5.13-7 (line 1348) | 8 处 waitFor + 2 处 expect + 2 处 toBe + 1 处 toBeTruthy + 1 处 toBe(Array.isArray) + 1 处 toBe(2) | 同左（仅添加 `}, 30000)` timeout 参数） | ❌ 否 |
| v5.13-5b (line 1268) | 多处 waitFor + toHaveBeenCalledTimes(1) + toBeInTheDocument | 同左（仅添加 `}, 30000)` timeout 参数） | ❌ 否 |

**关键验证**：
- 断言数量不变
- 期望值不变（`toBe(2)` 仍验证 2 条历史记录）
- 未删除任何断言
- 未放宽任何期望值
- 未跳过任何测试

### 2.2 是否掩盖真实 bug

**假设：修复掩盖了真实的 transfer 逻辑 bug**

**证伪**：
1. 单文件正常负载下（environment 3.07s）42/42 PASS → 测试逻辑本身正确
2. 单文件高负载下（environment 34.60s）2 测试超时 → 超时是环境问题，非逻辑 bug
3. 修复后连续 5 次全量套件 843/843 PASS → 修复仅提高超时上限，逻辑仍被验证
4. v5.13-7 仍验证「连续 2 次转移后历史面板显示 2 条记录」+ localStorage 保存 2 条历史
5. v5.13-5b 仍验证「cancelTransferStorage 只被调用 1 次（防双击守卫）」

**结论**：修复未掩盖真实 bug。超时是环境负载导致的测试执行慢，非被测代码逻辑错误。

### 2.3 修复路径选择合理性

| 路径 | 评估 | 选定? |
|------|------|-------|
| A（waitFor timeout 5000→10000） | ✗ 不适用：错误信息为 "Test timed out in 5000ms"（test 超时），非 waitFor 超时。提高 waitFor timeout 无法解决 test 超时 | ❌ |
| B（describe.configure） | △ 可行但影响全部 42 测试，作用域过宽 | ❌ |
| C（global testTimeout） | △ 可行但影响全部 42 files，可能掩盖其他测试真实性能问题 | ❌ |
| D（findByTestId 重构） | ✗ 不适用：findByTestId 使用默认 waitFor，不解决 test 超时 | ❌ |
| **per-test timeout** | ✓ 最窄作用域，仅影响 2 个 flake 测试，直接修复根因 | ✅ |

**决策合理性**：
1. 根因调查充分：复现 + 单文件基线对比 + environment 耗时分析
2. 路径选择基于实测数据，非臆断
3. 30000ms 充分覆盖环境波动（实测单文件最长 51.44s，但实际 tests 执行仅 8.16s，超时主因是 environment setup）
4. 不混入无关清理（仅 2 处 timeout 参数 + 注释）

### 2.4 v5.36.1 报告描述更正

v5.36.1 §6.1 描述：「v5.13-7 在 waitFor(...) 5s 超时失败」

v5.37 实测发现：错误信息为 `Error: Test timed out in 5000ms`（vitest 默认 test 超时），非 waitFor 超时。

此更正不影响 v5.36.1 判定（P2 pre-existing），但明确了根因是 test 超时而非 waitFor 超时，指导了修复路径选择（per-test timeout 而非 waitFor timeout）。

## 3. 闭合判定

v5.37 正确性维度 **PASS**：
- 修复未削弱断言强度
- 修复未掩盖真实 bug
- 修复路径选择合理（基于实测数据）
- v5.36.1 报告描述更正不影响判定
