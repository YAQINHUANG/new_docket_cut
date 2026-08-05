# v5.37 主报告 — StoragePanel 测试稳定性修复 + 真机浏览器回归测试 + 自动 commit

**日期**：2026-07-27
**范围**：闭合 v5.36.1 §6.1 登记的 1 项 P2（P2-V36-TC-1 StoragePanel.test.tsx v5.13-7 全量套件下 5s waitFor 超时 flake）
**基线 HEAD**：563932b（v5.36.1）
**工作流**：codex-engineering-workflows / code-review-bugfix（6 阶段）

---

## 1. 任务背景

v5.36.1（563932b）独立对抗性复核确认 v5.36 验收通过，0 P0 / 0 P1 / 1 P2（StoragePanel flake pre-existing，非 v5.36 回归），并在 §6.1 / §8 #4 提出修复建议：

- **现象**：并行运行 npx vitest run 全套件时，StoragePanel.test.tsx 中 v5.13-7 在 waitFor(...) 5s 超时失败
- **独立验证**：单文件运行 npx vitest run src/StoragePanel.test.tsx → 42/42 PASS in 3.43s
- **判定**：P2（pre-existing 测试稳定性问题，非 v5.36 回归）
- **建议**：未来可在 vitest.config.ts 全局配置 testTimeout: 10000 或对 StoragePanel.test.tsx 单独提高 timeout

本阶段（v5.37）将该 P2 收尾闭合。

## 2. 改动概要

| 维度 | 数据 |
|------|------|
| 范围 | 闭合 v5.36.1 §6.1 登记的 1 项 P2（P2-V36-TC-1） |
| 生产代码改动 | 0（零产品代码变更，纯测试稳定性修复） |
| 测试代码改动 | `web/src/StoragePanel.test.tsx`（2 处 per-test timeout 30000ms + 注释） |
| 新增脚本 | `web/scripts/verify-storagepanel-flake.mjs`（单文件 5 连验证）+ `web/scripts/verify-fullsuite-v537.mjs`（全量套件 N 连验证）+ `web/scripts/browser-smoke-v537.mjs`（真机浏览器回归） |
| package.json | 新增 `"test:flake:storage"` script |
| 真机浏览器测试 | 7/7 PASS（回归验证 v5.36 已闭合项不回归） |

## 3. 阶段 1-2 范围确认 + 结构化审核

### 3.1 读取文件确认 flake 闭合标准

- `docs/review-v5.36.1-report.md` §6.1（StoragePanel flake 现象 + 建议修复路径）
- `docs/review-v5.36.1-report.md` §8 #4（独立改进项登记）
- `web/vite.config.ts`（当前 fileParallelism: false，无 testTimeout 配置）
- `web/src/StoragePanel.test.tsx`（重点 line 1348-1389 v5.13-7 测试，含 2 处 { timeout: 5000 }）
- `web/src/setupTests.ts`（mock 配置）
- `web/src/StoragePanel.tsx`（被测组件，确认 transfer-button 启用逻辑 line 727: `disabled={!online || transferRunning || loading || !!transferDialog}`）

### 3.2 根因假设（须以实测数据验证）

- **假设 A**：waitFor 5s 超时不足 → 全量套件下 jsdom 资源竞争使 mock 完成更慢
- **假设 B**：mock 异步完成时机不确定 → act() 包裹不当或 microtask 排序问题
- **假设 C**：测试间状态泄漏 → 前序测试未完全清理 localStorage / mock 状态

### 3.3 修复路径评估

| 路径 | 描述 | 适用性 |
|------|------|--------|
| A（waitFor timeout 5000→10000） | 提高 waitFor 超时 | ✗ 不适用：根因是 test 超时非 waitFor 超时 |
| B（describe.configure） | 文件级 test 超时 | △ 可行但影响全部 42 测试 |
| C（global testTimeout） | 全局 test 超时 | △ 可行但影响全部 42 files |
| D（findByTestId 重构） | 隐式 waitFor | ✗ 不适用：不解决 test 超时 |
| **选定（per-test timeout）** | `it(name, fn, 30000)` | ✓ 最小作用域，仅影响 v5.13-7 + v5.13-5b |

## 4. 阶段 3-4 分级与调试

### 4.1 分级

P2-V36-TC-1 为 P2（pre-existing 测试稳定性，非阻断），本阶段为收尾，不涉及 P0/P1。

### 4.2 系统化调试

#### 4.2.1 复现 flake（修复前）

| 运行 | 类型 | 结果 | 耗时 | environment 耗时 | v5.13-7 |
|------|------|------|------|------------------|---------|
| Run 1 | 单文件 | 2 FAIL (40/42) | 51.44s | 34.60s | ✗ Test timed out in 5000ms |
| Run 2 | 单文件 | 42/42 PASS | 6.86s | 3.07s | — |

**关键发现**：

1. 单文件 Run 1 失败，environment setup 耗时 34.60s（异常，vs 正常 3.07s）
2. 单文件 Run 2 通过，environment setup 耗时 3.07s（正常）
3. 同一代码、同一机器，仅环境负载差异 → 资源竞争假说确认
4. **根因更正**：错误信息为 `Error: Test timed out in 5000ms`（vitest 默认 test 超时），非 waitFor 超时。v5.36.1 报告描述为「waitFor 5s 超时」为近似描述，实际为 test 超时

#### 4.2.2 单文件基线对比

- 修复前单文件 Run 1（环境负载高）：42 测试中 2 失败（v5.13-7 + v5.13-5b）
- 修复前单文件 Run 2（环境负载正常）：42/42 PASS in 6.86s
- 修复后单文件：42/42 PASS in 7.27s

#### 4.2.3 根因调查

**v5.13-7 测试结构分析**（line 1348-1389）：

- 含 8 处 `await waitFor(...)`
- 其中 2 处显式 `{ timeout: 5000 }`（line 1361, 1370）
- 其余 6 处使用默认超时

**v5.13-5b 测试结构分析**（line 1268-1315）：

- 含多处 `await waitFor(...)` + controlled promise
- 使用 controlled promise 阻止 transferStorage resolve

**根因确认**：vitest 默认 test 超时 5s 不足。环境负载下 jsdom setup/teardown 累积耗时（单文件 environment 可达 34.60s vs 正常 3.07s）使多 waitFor 测试整体超过 5s test 超时。这解释了：

- 单文件高负载时失败（environment 34.60s → 测试执行慢 → 超 5s）
- 单文件正常负载时通过（environment 3.07s → 测试执行快 → 不超 5s）
- 全量套件更易失败（42 files 累积 environment 开销）

**v5.36.1 报告对比**：v5.36.1 报告称「单文件 42/42 PASS in 3.43s」，本阶段复现时单文件可达 51.44s（environment 34.60s），表明环境负载波动是 flake 的直接诱因。

## 5. 阶段 5 回归修复 TDD（RED → GREEN → REFACTOR）

### 5.1 RED

**复现证据**：

- 单文件 Run 1（修复前）：2 测试超时失败
  - `v5.13-7: 连续 2 次转移后展开历史面板显示 2 条记录` → `Error: Test timed out in 5000ms`
  - `v5.13-5b: 取消按钮防双击——点击后立即 disable` → `Error: Test timed out in 5000ms`（waitFor transfer-dialog）
- 单文件 Run 2（修复前）：42/42 PASS（环境负载正常）

**复现脚本**：

- `web/scripts/verify-storagepanel-flake.mjs`：连续运行单文件 5 次，断言全部 PASS
- `web/scripts/verify-fullsuite-v537.mjs`：连续运行全量套件 N 次，断言全部 PASS

### 5.2 GREEN

**修复方案**：per-test timeout 30000ms（路径：`it(name, fn, timeout)`）

**决策理由**：

1. 根因是 vitest 默认 test 超时 5s 不足（非 waitFor 超时），Path A（提高 waitFor timeout）不适用
2. per-test timeout 最窄作用域，仅影响 2 个 flake 测试（v5.13-7 + v5.13-5b）
3. 不削弱断言强度（断言数量与期望值不变）
4. 不掩盖其他测试真实性能问题（仅 2 处修改）
5. 30000ms 充分覆盖环境负载波动（实测单文件最长 51.44s，但实际测试执行仅 8.16s，超时主因是 environment setup）

**修改实现**：

`web/src/StoragePanel.test.tsx`：

- Line 1318（v5.13-5b 结尾）：`}, 30000);` + 注释
- Line 1393（v5.13-7 结尾）：`}, 30000);` + 注释

注释内容：

```text
// v5.37 P2-V36-TC-1: 提高 per-test 超时至 30s，缓解环境负载下 jsdom setup/teardown
// 累积耗时使多 waitFor 测试整体超过 vitest 默认 5s test 超时（非 waitFor 超时）
```

### 5.3 REFACTOR

- 验证修复未引入新测试问题：tsc 0 错误
- 验证修复未削弱断言强度：断言数量与期望值不变（仅添加 timeout 参数）
- 验证修复不影响其他测试文件：仅修改 StoragePanel.test.tsx 2 处
- 验证修复后 v5.13-7 仍验证业务正确性：连续 2 次转移后历史面板显示 2 条记录 + localStorage 保存 2 条历史

## 6. 阶段 6 真机浏览器回归测试

### 6.1 测试环境

- Go server：`go run ./cmd/server` 直接运行，端口 8080
- 浏览器：Playwright + 本地 Chromium（headless=new）
- 测试脚本：`web/scripts/browser-smoke-v537.mjs`
- 测试结果：`docs/test-results-browser-v537/report-v537.json` + 截图

### 6.2 回归测试结果（7/7 PASS）

v5.37 零产品代码变更，真机测试目标为回归验证 v5.36 已闭合项不回归：

| 用例 | 状态 | 关键证据 |
|------|------|---------|
| S-5-后续-1 CSP nonce | PASS | CSP 头部含 nonce / 原始 HTML 含 nonce / 3 次请求 nonce 唯一 |
| C-8/D-8 数据可视化色 | PASS | 深色/浅色模式 6 个 --color-viz-* 变量值一致 |
| C-9 密集工具栏响应式 | PASS | 移动端 375px 44px / 桌面端 1024px :root 30px |
| CQ-1 container query | PASS | .phone container-type=inline-size / 后代 44px / :root 30px |
| TC-1 FOUC 回归 | PASS | 3 轮硬刷新 dataset.theme === "dark" + body 背景色 rgb(17,17,17) |
| TC-3 WCAG AA 回归 | PASS | 6 组对比度全部 ≥4.5:1（最低 5.169） |
| 深色模式功能回归 | PASS | 4 步状态机 + localStorage 持久化 + 系统跟随 |

## 7. 全量自动化测试

| 测试套件 | 命令 | 结果 |
|----------|------|------|
| Go 13 包 | `go test -tags test ./... -short -timeout 300s` | ✅ 全绿（api 61.150s，其余 cached） |
| Vitest 全量（5 连） | `npx vitest run` × 5 | ✅ 5/5 PASS（843/843），0 次 v5.13-7 超时 |
| Vitest 单文件 | `npx vitest run src/StoragePanel.test.tsx` | ✅ 42/42 PASS |
| tsc | `npx tsc --noEmit` | ✅ 0 错误 |
| vite build | `npx vite build` | ✅ 成功（1.05s，332.50 kB JS） |
| test:stress | `npm run test:stress` | ✅ 10/10 PASS（EditorPage 118 tests × 10 轮） |
| verify:viz-colors | `npm run verify:viz-colors` | ✅ exit 0（11 项双源一致） |

### 7.1 连续 5 次 Vitest 全量运行详情

| 运行 | 结果 | 测试数 | 耗时 |
|------|------|--------|------|
| Run 1 | ✅ PASS | 843/843 | 287.18s |
| Run 2 | ✅ PASS | 843/843 | 331.12s |
| Run 3 | ✅ PASS | 843/843 | ~300s |
| Run 4 | ✅ PASS | 843/843 | ~300s |
| Run 5 | ✅ PASS | 843/843 | ~300s |

**0 次 v5.13-7 超时失败，0 次 v5.13-5b 超时失败**。

## 8. 5 维度对抗审核

5 份分维度报告齐全，汇总去重后 **0 P0 / 0 P1 / 0 P2（全部清零）**：

| 维度 | P0 | P1 | P2 | 判定 |
|------|----|----|----|------|
| 安全 | 0 | 0 | 0 | ✅ 通过（纯测试改动，无安全风险） |
| 正确性 | 0 | 0 | 0 | ✅ 通过（修复未削弱断言强度，路径选择合理） |
| 性能 | 0 | 0 | 0 | ✅ 通过（per-test timeout 对全量测试时长影响 ≤5%） |
| 测试覆盖 | 0 | 0 | 0 | ✅ 通过（P2-V36-TC-1 闭合验证方法充分） |
| 文档/UI 一致性 | 0 | 0 | 0 | ✅ 通过（零产品代码变更，注释 rationale 清晰） |

## 9. P2-V36-TC-1 闭合状态

| 项 ID | 维度 | v5.36.1 登记 | v5.37 闭合实现 | 闭合判定 |
|-------|------|-----------|---------------|---------|
| P2-V36-TC-1 | 测试覆盖 | StoragePanel.test.tsx v5.13-7 全量套件下 5s waitFor 超时 flake | per-test timeout 30000ms（v5.13-7 + v5.13-5b）+ 复现脚本 + 连续 5 次全量验证 | ✅ 已闭合 |

## 10. 文档同步

- `CHANGELOG.md`：新增 `[v5.37]` 条目
- `AGENTS.md` / `CLAUDE.md`：新增 V133 条目
- `docs/superpowers/plans/README.md`：新增 V72 条目
- 主报告：`docs/review-v5.37-report.md`
- 更新 `docs/review-v5.36.1-report.md` §6.1 标记 P2-V36-TC-1 已闭合
- PWA `web/public/sw.js`：`CACHE_NAME` 沿用 v5.36-pwa-20260727（零产品代码变更，无 PWA 资源变更）
- PWA `web/src/pwa.test.ts`：`currentVersion` 沿用 36（allowedPrefixes 仍覆盖 v5.32-v5.36）

## 11. 非目标

- 真机性能基线补全（P-03 scrub p95 / P-04 时间线 <16ms / P-08 导出耗时，需真实素材 + 真机环境）
- L-11 APK 真机构建（需用户本机 JDK/Android Studio）
- 华为鸿蒙端到端验收（需鸿蒙 4.0 设备访问）
- resume / 动态超时 / 仅失败筛选
- 提交 cookies.txt
- 向 5555 推送 apk 安装
- push tag
- 重新审核 v5.20-v5.36 已闭合 P0/P1/P2 项
- v5.36 报告中已标记「可接受现状」或「N/A」的项
- 新增产品功能（本阶段仅修复测试稳定性，零产品代码变更）
- 后端 API 变更（纯前端测试任务）
- 重写 StoragePanel.test.tsx 或大规模重构测试结构

## 12. 风险与回滚

| 风险 | 概率 | 影响 | 缓解 |
|------|------|------|------|
| per-test timeout 仍不足（环境极端负载） | 低 | 低 | 可升级到 describe.configure 或 global testTimeout |
| 修复掩盖其他测试真实性能问题 | 低 | 中 | 仅 2 处修改，不影响其他 40 测试 |
| 修复后 v5.13-7 不再验证业务正确性 | 低 | 高 | 不删除/不放宽断言，仅调整 timeout；GREEN 后人工核对测试逻辑 |
| 真机浏览器回归发现 v5.36 已闭合项回归 | 低 | 高 | git revert；v5.37 零产品代码变更，理论上不可能引入回归 |
| testTimeout 提升延长全量测试时长 | 低 | 低 | 实测对比修复前后总耗时，预期 ≤5% 增长 |

**回滚方法**：`git revert <v5.37 commit hash>`

## 13. v5.37 任务完成总结

P2-V36-TC-1 闭合完成：

- 根因调查完成：vitest 默认 test 超时 5s 不足，环境负载下 jsdom setup/teardown 累积耗时使多 waitFor 测试整体超时（非 waitFor 超时）
- 修复路径选定：per-test timeout 30000ms（最窄作用域，仅影响 v5.13-7 + v5.13-5b）
- 修复未削弱断言强度：断言数量与期望值不变
- 连续 5 次 npx vitest run 全套件 PASS，0 次 v5.13-7 超时失败
- 单文件基线对比：npx vitest run src/StoragePanel.test.tsx 仍 42/42 PASS
- 回归验证：v5.36 已闭合 7 项真机浏览器回归 PASS
- 全量自动化测试通过（Go 13 包 + Vitest 5 连 + tsc + build + stress + verify:viz-colors）
- 5 维度对抗审核 0 P0 / 0 P1 / 0 P2
- 文档同步完整（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告 / v5.36.1 报告更新）

v5.37 验收通过，已自动 commit。

---

## 14. v5.37.1 后续补丁标注（2026-07-27）

v5.37 闭合后追加 v5.37.1 增量补丁：在 per-test timeout 30000ms 基础上，对 v5.13-7 测试中 2 处 `waitFor` 显式 timeout 由 5000ms 提升至 10000ms，形成「per-test 30s + per-call 10s」双保险稳定性策略。v5.37.1 零产品代码变更，仅 `web/src/StoragePanel.test.tsx` 2 处 waitFor per-call timeout + 2 处注释更新。详见 `docs/review-v5.37.1-report.md`。
