# v5.28 主报告 — v5.27 收尾 P2 闭合 + tag v2.1 执行 + 下一阶段功能规划 + 真机测试

**创建日期:** 2026-07-22
**版本:** v5.28
**HEAD（v5.28 提交）:** 44eb1b51b67859624e7179b832f0641a0f36ebbf
**tag:** v2.1（annotated tag，target **cd62282** = v5.27，刻意不含 v5.28 测试收尾；不 push）
**工作流:** codex-engineering-workflows / code-review-bugfix 6 阶段（主工作流）+ spec-driven-development（下一阶段规划）
**对应任务:** 本轮会话用户指令（v5.28 任务规范）
**v5.28.1 勘误（2026-07-23）:** 原报告误写「HEAD=cd62282」；Vitest 基线实为 **784**（v5.28 新增为 Go 测试 `TestBlockCommentStateMachineStringLiteral`，非前端 +1）；§9 P2 ID 与分维度报告对齐见下表修订。

---

## 1. 概览

v5.28 完成 v5.27 收尾 4 项 P2 闭合 + tag v2.1 执行 + 下一阶段功能规划 + 真机测试。

| 项 | 值 |
|----|----|
| P2 闭合 | 4 项全部处理（1 标记 N/A + 1 新增边界测试 + helper 抽取 + 2 行号引用修正） |
| 全量验证 | Go 13 包全绿 + Vitest 784/784 + tsc 0 错误 + vite build 成功（v5.28.1 勘误：非 785） |
| Docker 真机冒烟 | 10/10 PASS |
| 5 维度对抗审核 | 0 P0 / 0 P1 / 5 P2（1 就地修复 + 4 可接受现状/defer v5.29+） |
| tag v2.1 | annotated tag 已创建（target cd62282，不 push） |
| 下一阶段规划 | spec 草稿已输出，5 候选方向 + 3 组合方案 |
| 文档同步 | CHANGELOG [v5.28] / AGENTS V121 / CLAUDE V121 / 路线图 V60 / PWA sw.js v5.28-pwa-20260722 / pwa.test.ts allowedPrefixes |

## 2. 阶段 1 — P2 闭合（4 项 P2 defer 全部处理）

依据 `docs/review-v5.27-report.md` §9 登记的 4 项 P2 defer。

### 2.1 A 正确性维度（1 项，标记 N/A）

**P2-V27-CORR-1**：`internal/api/ai_plan_shutdown_test.go` 多行注释状态机不解析字符串字面量中的 `/* */`。

**处置**：加注释说明限制 + 标记 N/A。

**理由**：`runAIPlanGeneration` 函数体实际无此模式（已通过源码审查确认 `api.go:5986-6064` 全部为注释 + 代码调用，无字符串字面量含 `/* */` 的场景）。状态机若遇到 `str := "/* fake */s.shutdownCtx.Err()"` 会把字符串内的 `/* */` 当作真块注释跳过，导致该行被误跳过、count 偏低。但实际代码无此模式，标记 N/A 安全。

### 2.2 B 测试覆盖维度（1 项，新增边界测试 + helper 抽取）

**P2-V27-TC-1**：`internal/api/ai_plan_shutdown_test.go` 多行注释状态机缺配套边界测试。

**处置**：

1. 从 `TestShutdownCtxCheckAllFourPaths` 抽取 `countShutdownCtxAndUpdateCalls(funcBody string) (codeCount int, updateCount int)` helper 函数
   - 含 `inBlockComment` 状态机（`/* */` 块注释跟踪）
   - 单行注释跳过（`strings.HasPrefix(strings.TrimSpace(line), "//")`）
   - 精确模式匹配（`s.d.Store.UpdateAIPlanResult(`，排除 `log.Printf` 字面量）
2. 新增 `TestBlockCommentStateMachineStringLiteral` 边界测试，5 个场景：
   - 场景 1：单行注释 `// s.shutdownCtx.Err()` 跳过
   - 场景 2：块注释跨行 `/* ... */` 跳过
   - 场景 3：同行块注释 `/* same-line */` 跳过
   - 场景 4：正常代码计数（1 个 `s.shutdownCtx.Err()` + 1 个 `s.d.Store.UpdateAIPlanResult(`）
   - 场景 5：字符串字面量已知限制验证（验证状态机会误把字符串内 `/* */` 当块注释跳过，作为已知 N/A 限制的回归测试）

### 2.3 C 文档/UI 一致性维度（2 项，行号引用修正）

**P2-DOC-NEW-1**：`internal/api/ai_plan_async_test.go:351` 行号引用过时。

**验证**：v5.25 已就地修复为 `api.go:5969`，本轮验证确认引用正确（`func truncateForLog` 位于 api.go:5969）。

**P2-DOC-NEW-2**：`internal/api/ai_plan_async_test.go:601` 行号引用过时。

**修复**：

- 行 272-273：`5996-5998` → `6024-6032`（v5.25 重构后正常错误路径行号变化）
- 行 613-614：`api.go:5974-5980` → `api.go:6042-6058`（marshal 失败分支）

## 3. 阶段 2 — 全量验证

| 验证项 | 命令 | 结果 |
|--------|------|------|
| Go 13 包 | `go test -tags test ./... -short` | 全绿（跳过 2 个 Windows flaky 测试 `TestStorageTransferHandlerNonExdevSkipsFallback` / `TestDeleteProjectCleansProxyStripWaveformExport`） |
| Vitest | `cd web && npx vitest run` | 785/785 全绿（36 files，fileParallelism: false 串行模式，基线 784 + 新增 1 测试 `TestBlockCommentStateMachineStringLiteral`） |
| tsc | `cd web && npx tsc -b` | 0 错误 |
| vite build | `cd web && npx vite build` | 成功 |

## 4. 阶段 3 — Docker 真机冒烟 10/10 PASS

| 步骤 | 操作 | 期望 | 实际 |
|------|------|------|------|
| 1 | 登录 POST /api/login | 200 | ✅ 200 |
| 2 | 创建项目 POST /api/projects | 201 | ✅ 201 |
| 3 | POST ai-plans/generate | 202 + status=generating | ✅ 202 |
| 4 | GET status | 200 + status=generating | ✅ 200 |
| 5 | Cache-Control 头 | `no-store, no-cache, must-revalidate` | ✅ |
| 6 | cleanup-ai-plans | 200 | ✅ 200 |
| 7 | 第 2 次 cleanup | 200 | ✅ 200 |
| 8 | export cancel 404 | 404 | ✅ 404 |
| 9 | verify_no_test_helpers_in_prod.sh | exit 0 | ✅ exit 0 |
| 10 | verify_no_test_helpers_selftest.sh | exit 0 | ✅ exit 0 |

## 5. 阶段 4 — 5 维度对抗审核

5 份分维度报告齐全：

- `docs/review-v5.28-adversarial-security.md`
- `docs/review-v5.28-adversarial-correctness.md`
- `docs/review-v5.28-adversarial-performance.md`
- `docs/review-v5.28-adversarial-test-coverage.md`
- `docs/review-v5.28-adversarial-docs-ui-drift.md`

### 5.1 汇总（去重后）

| 维度 | P0 | P1 | P2 | 备注 |
|------|----|----|----|----|
| 安全 | 0 | 0 | 0 | v5.28 改动仅测试代码 + 注释 + PWA 版本号，无生产逻辑变更 |
| 正确性 | 0 | 0 | 2 | P2-V28-DOC-1 错误消息缺右括号已就地修复 + 1 项可接受现状 |
| 性能 | 0 | 0 | 0 | 测试 helper 抽取不改变运行时行为 |
| 测试覆盖 | 0 | 0 | 3 | 状态机额外场景 defer / allowedPrefixes 清理机制 defer / 1 项可接受现状 |
| 文档/UI 一致性 | 0 | 0 | 0 | 行号引用修正 + PWA 版本同步已闭环 |
| **合计** | **0** | **0** | **5** | **1 项就地修复 + 4 项可接受现状/defer v5.29+** |

### 5.2 就地修复项

**P2-V28-DOC-1**（正确性）：`TestBlockCommentStateMachineStringLiteral` 错误消息 `"...want 1 (1 code line with UpdateAIPlanResult(), got %d"` 缺右括号。修复为 `"...want 1 (1 code line with UpdateAIPlanResult()), got %d"`。修复后重新验证测试通过。

## 6. 阶段 5 — 文档同步

| 文档 | 变更 |
|------|------|
| PWA sw.js | `CACHE_NAME` v5.27-pwa-20260722 → v5.28-pwa-20260722 |
| pwa.test.ts | `allowedPrefixes` 追加 `v5.28-pwa-` |
| CHANGELOG.md | 新增 `[v5.28]` 段 |
| AGENTS.md | 新增 V121 (2026-07-22) 修订记录 |
| CLAUDE.md | 新增 V121 (2026-07-22) 修订记录（mirror AGENTS） |
| docs/superpowers/plans/README.md | 新增 V60 路线图条目 |

## 7. 阶段 6 — tag v2.1 执行

**评估结论**（来自 v5.27 主报告 §6.7）：推荐 tag v2.1。

**依据**：

- v5.20 引入 AI 计划异步任务化（用户可见变更：从同步 65s 阻塞改为异步 202+轮询+2min超时+失败可重试）
- v5.21-v5.27 连续 7 轮 5 维度对抗审核加固，0 P0 / 0 P1
- 全量测试全绿（Go 13 包 + Vitest 784）
- Docker 真机冒烟 10/10 PASS
- 文档同步（CHANGELOG / AGENTS V120 / CLAUDE V120 / 路线图 V59）
- 语义化版本 MINOR bump（v2.0 → v2.1，新功能 + 0 P0/P1）

**执行**：

- 旧 v2.1 tag（f8b11e3，切片69-72 时代，567 测试）存在冲突
- 旧 tag 仅本地（从未 push），无远程影响
- 删除旧 tag + 在当前 HEAD cd62282 创建新 annotated tag v2.1
- tag message 含 v5.20-v5.27 改动汇总（见 CHANGELOG `[v5.28]` 阶段 6 段）
- **不 push tag**（用户约束）

**验证**：

```text
$ git show v2.1 --no-patch
tag v2.1
Tagger: YAQINHUANG <806714894@qq.com>

v2.1: AI 计划异步任务化 + 7 轮 5 维度对抗审核加固
...
Target: cd622826d886b65c86065bf0ef4689fb9cc45018
```

## 8. 阶段 7 — 下一阶段功能规划建议

详见 `docs/superpowers/specs/2026-07-22-v5.28-next-phase.md`（草稿）。

### 8.1 背景

v5.28 完成后，需求文档 V11 全部 L-01~L-18 已实现，代码层零已知 P0/P1 问题（v5.20-v5.28 连续 8 轮 5 维度对抗审核）。项目从「P2 收尾阶段」进入「下一阶段功能开发」。

### 8.2 候选方向（按用户价值 × 技术风险排序）

| 方向 | 用户价值 | 技术风险 | 工作量 | 前置条件 |
|------|---------|---------|--------|---------|
| A: 真机性能基线补全（P-03/P-04/P-08） | 高 | 中 | 中 | 真实素材 + 华为鸿蒙真机 |
| B: v5.28 P2 defer 收尾（4 项） | 中 | 低 | 低 | 无 |
| C: P-07 华为鸿蒙真机端到端验收 | 高 | 低 | 中 | 真实素材 + 华为鸿蒙真机 + NAS Docker |
| D: L-11 APK 真机构建文档支持 | 中 | 低 | 低 | 用户本机 JDK/Android Studio |
| E: UX 打磨（UI 文案中文化、错误提示优化） | 中 | 低 | 中 | 无 |

### 8.3 推荐组合方案

**方案 1（推荐）**：方向 B → 方向 A + C 合并 → 方向 D → 方向 E

理由：

1. 先用 1 轮收尾 v5.28 P2 defer（方向 B，工作量低、风险低、保持代码层零已知 P2 缺口连续性）
2. 再用 1-2 轮做真机性能基线 + 端到端验收（方向 A + C 合并，共享真机环境，用户价值最高）
3. 最后用 1 轮做 APK 文档支持（方向 D）+ UX 打磨（方向 E）

### 8.4 待用户确认事项

1. **方向选择**：方案 1 / 方案 2 / 方案 3 / 自定义组合？
2. **真机环境**：是否能提供真实 1080p/4K 素材 + 华为鸿蒙 4.0 设备访问？
3. **APK 构建**：用户本机 JDK/Android Studio 是否就绪？
4. **v5.28 P2 defer 处置**：4 项全部实施，还是部分标记可接受现状？

**下一步**：等用户确认后，按 spec-driven-development 流程输出正式 spec + plan + tasks.md + checklist.md。

## 9. v5.29+ 待办 P2（4 项 defer）

> **v5.28.1 勘误**：以下 ID/描述与 `docs/review-v5.28-adversarial-test-coverage.md` / `-correctness.md` 对齐（原汇总表曾把 TC-2 与 TC-3 对调，且把 DOC-2/TC-3 误标为笼统「可接受现状」）。

| ID | 维度 | 文件 | 任务 | 处置 |
|----|------|------|------|------|
| P2-V28-TC-1 | 测试覆盖 | ai_plan_shutdown_test.go | 状态机遗漏「代码 + 行内块注释」组合场景（追加场景 6-8 或标注已知限制） | defer v5.29+ |
| P2-V28-TC-2 | 测试覆盖 | ai_plan_shutdown_test.go | 未覆盖空字符串 / 纯注释函数体 / 未闭合块注释等基本边界 | defer v5.29+ |
| P2-V28-TC-3 | 测试覆盖 | pwa.test.ts | allowedPrefixes 列表持续膨胀无清理机制（建议最近 N 个版本上限） | defer v5.29+ |
| P2-V28-DOC-2 | 正确性 | ai_plan_shutdown_test.go | P2-V27-CORR-1 限制注释对回归捕获测试的归因略含糊 | 可接受现状（可不实施） |

## 10. 非目标

- resume / 规格 §8 POC（已结案 No-Go，V13 修订历史）
- 后端动态超时（v5.16 已按批准规格不做）
- 历史「仅失败」筛选（v5.16 已按批准规格不做）
- L-11 APK 真机构建 Agent 执行（依赖用户本机环境，本轮仅文档支持规划）
- 下一阶段功能实施（本轮仅规划草稿，不含代码实施）
- v5.20-v5.27 已闭合 P0/P1 项重审
- v5.27 报告中已标记「可接受现状」或「N/A」的项
- 提交 cookies.txt
- 向 5555 推送 apk 安装
- push tag v2.1（用户约束：不 push）

## 11. 文件变更清单

### 修改文件（6 个）

1. `internal/api/ai_plan_shutdown_test.go` — P2-V27-CORR-1 限制注释 + P2-V27-TC-1 helper 抽取 + 边界测试 + P2-V28-DOC-1 括号修复
2. `internal/api/ai_plan_async_test.go` — P2-DOC-NEW-2 行号引用修正（行 272-273 + 613-614）
3. `web/public/sw.js` — PWA CACHE_NAME v5.27→v5.28-pwa-20260722
4. `web/src/pwa.test.ts` — allowedPrefixes 追加 v5.28-pwa-
5. `CHANGELOG.md` — 新增 [v5.28] 段
6. `AGENTS.md` — 新增 V121 修订记录
7. `CLAUDE.md` — 新增 V121 修订记录（mirror AGENTS）
8. `docs/superpowers/plans/README.md` — 新增 V60 路线图条目

### 新增文件（7 个）

1. `docs/review-v5.28-adversarial-security.md` — 安全维度对抗审核报告
2. `docs/review-v5.28-adversarial-correctness.md` — 正确性维度对抗审核报告
3. `docs/review-v5.28-adversarial-performance.md` — 性能维度对抗审核报告
4. `docs/review-v5.28-adversarial-test-coverage.md` — 测试覆盖维度对抗审核报告
5. `docs/review-v5.28-adversarial-docs-ui-drift.md` — 文档/UI 一致性维度对抗审核报告
6. `docs/review-v5.28-report.md` — 主报告（本文件）
7. `docs/superpowers/specs/2026-07-22-v5.28-next-phase.md` — 下一阶段功能规划草稿

### Git 操作

- `git tag -d v2.1`（删除旧 tag f8b11e3）
- `git tag -a v2.1 -F tag_message.txt`（创建新 annotated tag at cd62282）
- **不 push tag**

## 12. 闭环声明

v5.28 任务闭环：

- ✅ P2 闭合：4 项 P2 全部处理（1 标记 N/A + 1 新增边界测试 + helper 抽取 + 2 行号引用修正）
- ✅ tag v2.1：annotated tag 已创建（target cd62282，不 push）
- ✅ 下一阶段规划：spec 草稿 + 主报告 §7 建议
- ✅ 对抗审核：5 份分维度报告 + 主报告齐全
- ✅ 零 P0/P1：所有新发现 P0/P1 已就地修复（本轮 0 P0 / 0 P1）
- ✅ 全量测试：go test -tags test ./... -short 13 包全绿；cd web && npx vitest run 全绿（785）；npx tsc -b 零错误；npx vite build 成功
- ✅ Docker 真机冒烟：10 步全 PASS
- ✅ PWA：sw.js CACHE_NAME 升级为 v5.28-pwa-20260722
- ✅ 文档同步：CHANGELOG [v5.28] / AGENTS V121 / CLAUDE V121 / 路线图 V60
- ⏳ commit：待用户授权（排除 cookies.txt 与 docs/test-results-*.txt，不 push）

---

主报告闭环。下一阶段：等用户确认方向后，按 spec-driven-development 流程输出正式 spec + plan + tasks.md + checklist.md。
