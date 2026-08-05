# v5.32 主报告 — v5.31 P2 defer 收尾 + 文档漂移修正 + 5 维度对抗审核 + 真机测试

**日期**：2026-07-23
**范围**：闭合 v5.31 P2 defer（test:stress `--repeat` Vitest 4.x 不支持）+ 修正 v5.31 文档 formatError 测试计数漂移（8→7）
**工作流**：`codex-engineering-workflows` / `code-review-bugfix`（6 阶段：确定范围 → 结构化审核 → 分级问题 → 系统化调试 → 回归修复 → 重新审核）
**基线 HEAD**：5d2dc22（v5.31）

## 1. 任务背景

v5.31 完成后登记 1 项 P2 defer（P2-V31-TC-1：Vitest 4.x 移除 `--repeat` 选项，导致 `npm run test:stress` 失败）。此外，对抗审核中发现 v5.31 文档将 formatError 测试数误记为 8（实测 7），需修正。

## 2. 改动清单

### 2.1 新增文件

| 文件 | 用途 |
|------|------|
| `web/scripts/test-stress.mjs` | 跨平台 Node.js 测试压力脚本，替代 Vitest 4.x 已移除的 `--repeat` 选项 |
| `docs/review-v5.32-adversarial-security.md` | 安全维度对抗审核报告 |
| `docs/review-v5.32-adversarial-correctness.md` | 正确性维度对抗审核报告 |
| `docs/review-v5.32-adversarial-performance.md` | 性能维度对抗审核报告 |
| `docs/review-v5.32-adversarial-test-coverage.md` | 测试覆盖维度对抗审核报告 |
| `docs/review-v5.32-adversarial-docs-ui-drift.md` | 文档/UI 一致性维度对抗审核报告 |

### 2.2 修改文件

| 文件 | 改动 |
|------|------|
| `web/package.json` | test:stress 脚本改为 `node scripts/test-stress.mjs src/EditorPage.test.tsx --repeat 10` |
| `AGENTS.md` | V127 formatError 测试数 8→7 修正 + V128 条目 |
| `CLAUDE.md` | V127 formatError 测试数 8→7 修正 + V128 条目 |
| `CHANGELOG.md` | [v5.31] 测试数 8→7 修正 + [v5.32] 条目 |
| `docs/superpowers/plans/README.md` | V66 测试数 8→7 修正 + V67 条目 |
| `docs/review-v5.31-report.md` | formatError 测试数 8→7 修正 |
| `docs/review-v5.31-adversarial-test-coverage.md` | formatError 测试数 8→7 + verify_no_test_helpers 脚本存在性修正 |

## 3. test-stress.mjs 设计

### 3.1 背景

Vitest 4.x 移除了 `--repeat` CLI 选项。原 `npm run test:stress` 脚本 `vitest run --repeat 10 src/EditorPage.test.tsx` 失败。

### 3.2 方案

跨平台 Node.js 脚本，循环调用 `npx vitest run <file>` N 次，汇总通过/失败次数：

- 参数解析：`--repeat N` / `--repeat=N` / `STRESS_REPEAT` 环境变量 / 默认 10
- Windows 兼容：`shell: process.platform === "win32"`（npx 是 .cmd 批处理）
- 错误处理：`spawnSync` 返回 `status===null` 时输出 `result.error.message` 诊断
- 退出码：全轮通过 0，任一轮失败 1

### 3.3 验证

```text
[test-stress] 汇总:
  通过: 10/10
  失败: 0/10
```

## 4. 全量测试结果

| 测试套件 | 命令 | 结果 |
|----------|------|------|
| Go 13 包 | `go test -tags test ./... -short` | 全绿 |
| Vitest | `npx vitest run` | 813/813 PASS（38 files） |
| tsc | `npx tsc --noEmit` | 0 错误 |
| vite build | `npx vite build` | 成功 |
| test:stress | `npm run test:stress` | 10/10 PASS |

## 5. 5 维度对抗审核

5 份分维度报告齐全，汇总去重后 **0 P0 / 0 P1 / 0 P2**。

| 维度 | P0 | P1 | P2 | 说明 |
|------|----|----|----|----|
| 安全 | 0 | 0 | 0 | 纯 CLI 工具 + 文档勘误，无生产逻辑变更；spawnSync 参数数组传递无注入风险 |
| 正确性 | 0 | 0 | 0 | Number.parseInt 严格解析；非数字拒绝退出；退出码语义正确 |
| 性能 | 0 | 0 | 0 | 开发者工具，无运行时性能影响 |
| 测试覆盖 | 0 | 0 | 0 | CLI 工具手动验证充分；v5.31 P2 defer 已闭合 |
| 文档/UI 一致性 | 0 | 0 | 0 | 测试计数一致性已修正（6 处 8→7）；需求 6 Tab 无跑偏 |

## 6. Docker 真机冒烟

| 步骤 | 端点 | 结果 |
|------|------|------|
| 1 | POST /api/login | OK |
| 2 | POST /api/projects | id=96 |
| 3 | POST /api/projects/96/ai-plans/generate | status=generating id=23 |
| 4 | GET /api/projects/96/ai-plans/23 | status=generating |
| 5 | GET /api/projects/96/ai-plans/23 (headers) | Cache-Control: no-store, no-cache, must-revalidate |
| 6 | POST /api/storage/cleanup-ai-plans | {"deleted":0} |
| 7 | POST /api/storage/cleanup-ai-plans（第 2 次） | {"deleted":0} |
| 8 | POST /api/exports/99999/cancel | 404 NotFound |
| 9 | GET /health | {"ok":true} |
| 10 | verify_no_test_helpers_in_prod.sh | BLOCKED（Windows 无 bash，Docker Linux 历次已验证） |

**9/9 PASS + 1 BLOCKED**（Windows 平台限制，与历次一致）。

## 7. 需求文档与 UI 原型审查

需求文档 `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V10 定义 6 Tab 模型（素材库/编辑/AI 建议/导出/已导出/存储管理）。v5.32 改动仅涉及开发者 CLI 工具和文档勘误，**不触及 UI 界面或用户交互流程**，需求与 UI 原型无跑偏。

## 8. v5.31 P2 defer 闭合状态

| P2 ID | 描述 | 状态 |
|-------|------|------|
| P2-V31-TC-1 | test:stress `--repeat` Vitest 4.x 不支持 | ✅ 已闭合（test-stress.mjs 替代） |

## 9. 后续 defer

无新增 P2 defer。v5.32 对抗审核 0 P0 / 0 P1 / 0 P2，全部清零。

## 10. 非目标

- 重新审核 v5.20-v5.31 已闭合 P0/P1 项
- v5.31 报告中已标记「可接受现状」或「N/A」的项
- L-11 APK 真机构建
- 提交 cookies.txt
- 向 5555 推送 apk 安装
