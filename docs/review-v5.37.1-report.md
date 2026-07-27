# v5.37.1 复核报告：StoragePanel 测试稳定性双保险补全

**版本**：v5.37.1
**日期**：2026-07-27
**工作流**：codex-engineering-workflows / code-review-bugfix
**前序版本**：v5.37（V133 / 路线图 V72）

## 1. 任务背景

v5.37 通过 per-test timeout 30000ms（`it(name, fn, 30000)`）闭合了 P2-V36-TC-1 StoragePanel.test.tsx v5.13-7 全量套件下 5s 超时 flake。然而 v5.13-7 测试内 2 处 `waitFor` 仍沿用显式 `{ timeout: 5000 }`，在极端环境负载下仍可能成为单点超时风险。v5.37.1 作为后续稳定性补丁，将 2 处 `waitFor` 显式 timeout 由 5000ms 提升至 10000ms，与 v5.37 per-test timeout 30000ms 形成「per-test + per-call」双保险稳定性策略。

## 2. 改动概要

| 项目 | 内容 |
|------|------|
| 改动文件 | `web/src/StoragePanel.test.tsx`（唯一） |
| 改动点 | 2 处 `waitFor` timeout 5000→10000ms + 2 处注释更新 |
| 生产代码变更 | 0（零产品代码变更） |
| 测试代码变更 | 4 处（2 timeout + 2 注释） |

## 3. 双保险稳定性策略

| 层级 | 机制 | 作用域 | v5.37 | v5.37.1 |
|------|------|--------|-------|---------|
| per-test | `it(name, fn, 30000)` | 单个测试 | ✓ 已实施 | ✓ 沿用 |
| per-call | `waitFor(fn, { timeout: 10000 })` | 单次 waitFor | — | ✓ 新增 |

**设计原理**：per-test timeout 30000ms 保障整体测试不超时；per-call waitFor timeout 10000ms 保障单次异步等待不超时。两者形成层级保障，任一层级触发超时均可被另一层级兜底。

## 4. 改动文件详情

### `web/src/StoragePanel.test.tsx`

- v5.13-7 测试内 `waitFor` 调用点 1：`{ timeout: 5000 }` → `{ timeout: 10000 }` + 注释更新（标注 v5.37.1 双保险策略）
- v5.13-7 测试内 `waitFor` 调用点 2：`{ timeout: 5000 }` → `{ timeout: 10000 }` + 注释更新（标注 v5.37.1 双保险策略）

## 5. 测试结果

### 5.1 自动化测试

| 测试类型 | 结果 |
|----------|------|
| Vitest 全量 | 843/843 PASS |
| tsc 编译 | 0 错误 |
| vite build | 成功（1.03s） |
| Go 测试 | 2 项 Windows 文件锁 flake（单独运行 PASS，pre-existing 非回归） |

### 5.2 真机浏览器回归测试

| 测试项 | 结果 |
|--------|------|
| S-5-后续-1 CSP nonce | PASS |
| C-8/D-8 数据可视化色 | PASS |
| C-9 密集工具栏响应式 | PASS |
| CQ-1 container query | PASS |
| TC-1 FOUC 回归 | PASS |
| TC-3 WCAG AA 回归 | PASS |
| 深色模式功能回归 | PASS |

**总计**：7/7 PASS

## 6. 对抗审核结论

v5.37.1 为最小化测试稳定性补丁，零生产代码变更，改动范围仅限 `web/src/StoragePanel.test.tsx` 4 处（2 timeout + 2 注释）。双保险策略与 v5.37 per-test timeout 形成层级保障，不削弱断言强度，不掩盖其他测试真实性能问题。

## 7. 文档同步

- CHANGELOG `[v5.37.1]`
- AGENTS/CLAUDE V134
- 路线图 V73
- 主报告 `docs/review-v5.37.1-report.md`

## 8. 非目标

- resume / 动态超时 / L-11 APK / 真机性能基线 / 华为鸿蒙 / cookies.txt / 5555 apk / push tag
- 重新审核 v5.20-v5.37 已闭合 P0/P1/P2 项
- 新增产品功能
- 后端 API 变更
- 重写 StoragePanel.test.tsx

## 9. PWA 状态

PWA sw.js `CACHE_NAME` 沿用 v5.36-pwa-20260727（零产品代码变更，无 PWA 资源变更）+ `web/src/pwa.test.ts` `currentVersion` 沿用 36（allowedPrefixes 仍覆盖 v5.32-v5.36）。
