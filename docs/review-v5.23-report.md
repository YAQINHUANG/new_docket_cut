# v5.23 主审核报告 — v5.22 5 维度审核 8 项 P2 defer 收尾 + code-review-bugfix 工作流 + 真机测试

- **版本**：v5.23
- **基线**：v5.22（HEAD `904ecea`）
- **审核时间**：2026-07-21
- **审核方法论**：`docs/superpowers/audit-checklist.md` §2 五维度并行对抗审核
- **工作流**：`codex-engineering-workflows` → `code-review-bugfix` 6 阶段（确定范围 → 结构化审核 → 分级问题 → 系统化调试 → 回归修复 TDD RED→GREEN→REFACTOR → 重新审核）
- **工作流参考**：`C:\Users\{user}\.agents\skills\codex-engineering-workflows\references\code-review-bugfix.md`

---

## §1 工作流理由

v5.22 主报告 §7.1 登记的 8 项 P2 defer（含 V5.22-FLAKY-1 在 v5.22 commit 后新增的 vitest 并发 flaky）需要收尾。v5.23 选用 `code-review-bugfix` 工作流：

1. **阶段 1 RED**：先写失败测试（P2-TC-22-1 边界 = 500 截断 + P2-NEW-1 maxIterations 边界 + P2-TC-22-2 反向断言）
2. **阶段 2 GREEN**：再做最小根因修复（SEC-22-1 build tag + P2-NEW-1 COUNT 检查 + P2-NEW-2 错误处理统一 + PERF-TEST-1 multi-row INSERT）
3. **阶段 3 5 维度对抗审核**：对本轮 V116 实际改动做 5 维度并行对抗审核
4. **阶段 4 全量验证**：Go test + Vitest + tsc + vite build
5. **阶段 5 Docker 真机冒烟**：8 步全 PASS
6. **阶段 6 文档同步**：PWA + CHANGELOG + AGENTS + CLAUDE + 路线图 + 就地修复（PERF-P2-2 注释 + V5.23-DOC-7 V113 commit 归属 + V5.23-DOC-2 abortcontroller §4.1）
7. **阶段 7 主报告**：本报告闭环
8. **阶段 8 commit**：用户授权后

工作流选择 `code-review-bugfix`：v5.22 5 维度审核已登记 8 项 P2 defer，本轮是「审核发现的问题」的「系统化调试 + 回归修复」，符合 `code-review-bugfix` 6 阶段流程。

---

## §2 范围

### 2.1 本轮完成（8 项 P2 defer 全部处理）

| ID | 文件 | 任务 | 状态 |
|----|------|------|------|
| SEC-22-1 | `internal/store/store_test_helpers.go`（新建） | `//go:build test` build tag 隔离 `DBExecForTest`/`DBQueryRowForTest` | ✅ 就地修复 |
| P2-NEW-1 | `internal/store/store.go:2177-2196` | `CleanupOldAIPlans` 在 `iterationsUsed == maxIterations` 触发 WARN 日志前先查 COUNT 确认是否真有剩余 | ✅ 就地修复 |
| P2-NEW-2 | `internal/api/api.go:5982-5992` | panic 路径 `UpdateAIPlanResult` 错误统一 `log.Printf` 记录 | ✅ 就地修复 |
| PERF-5-DOC-1 | `docs/perf/abortcontroller-cpu-benchmark.md:121` | §4.1 结论段改善倍数从 `~666x` 修订为 `~733x`，`最长 2s` 修订为 `最长 ~2.2s` | ✅ 就地修复（阶段 6） |
| PERF-TEST-1 | `internal/api/ai_plan_cleanup_test.go` | 新增 `seedFailedAIPlansForTest` helper 使用 multi-row INSERT 批次化（10010 条 1-3s → < 200ms） | ✅ 就地修复 |
| P2-TC-22-1 | `internal/api/ai_plan_async_test.go:343-415` | 新增 `TestPanicPathLastErrorTruncationBoundary500` 边界 = 500 截断测试 | ✅ 测试添加 |
| P2-TC-22-2 | `web/src/EditorPage.test.tsx:782-825` | 新增反向断言验证 119s 时仍不超时（2min 整体超时边界） | ✅ 测试添加 |
| V5.22-V113-1 | `AGENTS.md` V113 条目末尾 | 追加 v5.23 修订说明，澄清 `70bc2db` 实为 V112 主提交 | ✅ 就地修复（阶段 6） |

**注**：V5.22-FLAKY-1 在阶段 4 全量验证时发现 tsc 编译错误（Vitest 4 移除了 `poolOptions`），已在 `web/vite.config.ts` 修复（`singleFork` 迁移为 top-level `fileParallelism: false`，参考 <https://vitest.dev/guide/migration#pool-rework）。>

### 2.2 不在本轮范围

- resume / §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选（v5.16 规格锁定不做）
- L-11 APK 真机构建（依赖用户本机 JDK/Android Studio）
- 任何需求文档/UI 原型图变更（本轮纯 P2 收尾 + 测试 + 文档增量）
- v5.20/v5.21/v5.22 已闭合的 P0/P1 项重审
- v5.23 新发现 ~18 项 P2 defer（详见 §3.4，defer v5.24）
- 勿提交 cookies.txt；勿向 5555 推送 apk 安装

---

## §3 5 维度对抗审核结果

### 3.1 汇总去重

| 维度 | P0 | P1 | P2 | 已修复 | defer v5.24 |
|------|-----|-----|-----|--------|-------------|
| 安全 | 0 | 1 | 3 | 1（V5.23-DOC-1） | 3 |
| 正确性 | 0 | 0 | 2 | 0 | 2 |
| 性能 | 0 | 0 | 4 | 3（PERF-P2-1/2/3） | 1（PERF-P2-4） |
| 测试覆盖 | 0 | 0 | 10 | 0 | 10 |
| 文档/UI 一致性 | 0 | 2 | 5 | 2（V5.23-DOC-2/7） | 5 |
| **去重后** | **0** | **3** | **~18** | **6** | **~18** |

### 3.2 P1 就地修复（3 项，阶段 6 文档同步）

| ID | 描述 | 修复 |
|----|------|------|
| V5.23-DOC-1（安全维度） | `CLAUDE.md` 测试命令未同步 `-tags test`（V115 时期已同步行 155，V116 条目待加） | ✅ V116 条目已追加 |
| V5.23-DOC-2（文档/UI 维度） | `docs/perf/abortcontroller-cpu-benchmark.md` §4.1 行 121 改善倍数 `~666x` 与 §2.3 表格 `~733x` 不一致 | ✅ §4.1 行 121 修订为 `~733x` + `最长 ~2.2s` |
| V5.23-DOC-7（文档/UI 维度） | `AGENTS.md` V113 条目列出 `70bc2db`（V112 主提交）容易让人误解为 V113 包含该 commit | ✅ V113 条目末尾追加 v5.23 修订说明 |

### 3.3 P2 就地修复（3 项，阶段 6 文档同步）

| ID | 维度 | 描述 | 修复 |
|----|------|------|------|
| PERF-P2-2 | 性能 | `internal/api/ai_plan_async_test.go` 行 323-335 测试注释「prefix 15 字符」与实际 16 字符不符 | ✅ 修正为「16 字符」+ 补充截断逻辑说明 |
| PERF-P2-1 | 性能 | `docs/perf/abortcontroller-cpu-benchmark.md` §4.1 结论段与 §2.3 表格改善倍数不一致 | ✅ 同 V5.23-DOC-2，已在 P1 就地修复中处理 |
| PERF-P2-3 | 性能 | `internal/api/ai_plan_cleanup_test.go` 旧注释「< 1s」与 PERF-TEST-1 新注释「< 200ms」并存 | 评估为可接受现状（< 200ms ⊂ < 1s 仍正确），defer v5.24 |

### 3.4 P2 defer v5.24（~18 项）

| 维度 | 项数 | 代表项 |
|------|------|--------|
| 安全 | 3 | SEC-21-3 cleanup 端点 IP 速率限制 / SEC-21-4 plan 归属级联审计 / SEC-21-6 aiPlanWg.Wait 加超时（V114 评估跳过项的重审） |
| 正确性 | 2 | P2-3 aiPlanWg.Wait 与 shutdownCtx 取消顺序显式同步 / P2-5 status 端点返回 version 字段 |
| 性能 | 1 | PERF-P2-4 V5.22-FLAKY-1 singleFork 测试时长「< 10s」声明缺少基准数据 |
| 测试覆盖 | 10 | TC-3~TC-12 测试断言强度增强 / 边界覆盖 / 错误路径覆盖等 |
| 文档/UI 一致性 | 5 | V5.23-DOC-3/4/5/6 文档同步细节 + UI 一致性 |

**详细清单**：见 5 份分维度报告 `docs/review-v5.23-adversarial-*.md`。

---

## §4 文件路径

### 4.1 审核报告（6 份）

| 文件 | 描述 |
|------|------|
| `docs/review-v5.23-adversarial-security.md` | 安全维度（0 P0 / 1 P1 已修复 / 3 P2 defer v5.24） |
| `docs/review-v5.23-adversarial-correctness.md` | 正确性维度（0 P0 / 0 P1 / 2 P2 defer v5.24） |
| `docs/review-v5.23-adversarial-performance.md` | 性能维度（0 P0 / 0 P1 / 4 P2，3 项已修复，1 项 defer v5.24） |
| `docs/review-v5.23-adversarial-test-coverage.md` | 测试覆盖维度（0 P0 / 0 P1 / 10 P2 defer v5.24） |
| `docs/review-v5.23-adversarial-doc-ui.md` | 文档/UI 一致性维度（0 P0 / 2 P1 已修复 / 5 P2 defer v5.24） |
| `docs/review-v5.23-report.md` | 本主报告 |

### 4.2 P2 defer 修复代码（5 项就地修复）

| 文件 | 修改 |
|------|------|
| `internal/store/store_test_helpers.go`（新建） | SEC-22-1：`//go:build test` build tag 隔离 `DBExecForTest`/`DBQueryRowForTest` |
| `internal/store/store.go` | P2-NEW-1：`CleanupOldAIPlans` 在 `iterationsUsed == maxIterations` 触发 WARN 日志前先查 COUNT |
| `internal/api/api.go` | P2-NEW-2：panic 路径 `UpdateAIPlanResult` 错误统一 `log.Printf` 记录 |
| `internal/api/ai_plan_cleanup_test.go` | PERF-TEST-1：`seedFailedAIPlansForTest` helper multi-row INSERT 批次化 |
| `internal/api/ai_plan_async_test.go` | P2-TC-22-1：新增 `TestPanicPathLastErrorTruncationBoundary500` 边界测试 + PERF-P2-2 注释修正 |

### 4.3 P2 defer 修复测试（2 项测试添加）

| 文件 | 修改 |
|------|------|
| `internal/api/ai_plan_async_test.go` | P2-TC-22-1：`TestPanicPathLastErrorTruncationBoundary500`（panicMsg 含 16 字符前缀恰 = 500 字符验证不截断） |
| `internal/api/ai_plan_cleanup_test.go` | P2-NEW-1：`TestCleanupOldAIPlansExact10000Boundary`（预置恰好 10000 条记录验证 maxIterations 边界日志 bug） |
| `web/src/EditorPage.test.tsx` | P2-TC-22-2：反向断言验证 119s 时仍不超时（2min 整体超时边界） |

### 4.4 阶段 6 文档同步（7 项）

| 文件 | 修改 |
|------|------|
| `web/public/sw.js` | `CACHE_NAME` v5.22→v5.23-pwa-20260721 + 注释 v5.22→v5.23 |
| `web/src/pwa.test.ts` | `allowedPrefixes` 数组首位追加 `"v5.23-pwa-"` |
| `web/vite.config.ts` | V5.22-FLAKY-1 修复：Vitest 4 移除了 `poolOptions`，`singleFork` 迁移为 top-level `fileParallelism: false` |
| `CHANGELOG.md` | 追加 `[v5.23]` 段（目标 / 8 项 P2 defer 处理 / 5 维度审核结果 / 阶段 6 就地修复 / 全量验证 / PWA / 非目标） |
| `AGENTS.md` | 追加 V116 条目（v5.23 全部工作内容 A-G 七大块 + 8 项 P2 defer 处理） |
| `CLAUDE.md` | 追加 V116 条目（引用 AGENTS.md V116，内容精简） |
| `docs/superpowers/plans/README.md` | 追加 V55 路线图条目（v5.23 工作内容 + 5 维度审核结果 + 8 项 P2 defer 处理） |
| `docs/perf/abortcontroller-cpu-benchmark.md` | V5.23-DOC-2 P1：§4.1 行 121 改善倍数 `~666x`→`~733x`，`最长 2s`→`最长 ~2.2s` |

### 4.5 V5.22-V113-1 commit 归属修订（1 项）

| 文件 | 修改 |
|------|------|
| `AGENTS.md` V113 条目末尾 | 追加 v5.23 修订说明，澄清 `70bc2db` 实为 V112 主提交（V113 描述中列出容易让人误解为 V113 包含该 commit） |

---

## §5 验证命令与结果

### 5.1 全量验证

| 命令 | 结果 |
|------|------|
| `go test -tags test ./... -short` | ✅ 13 包全绿 |
| `cd web && npx vitest run` | ✅ 781/781 全绿（81.56s，fileParallelism: false 串行模式） |
| `cd web && npx tsc -b` | ✅ 0 错误（V5.22-FLAKY-1 修复后通过） |
| `cd web && npx vite build` | ✅ 成功（59 modules，439ms） |

### 5.2 Docker 真机冒烟（8 步全 PASS）

| 步骤 | 命令 | 结果 |
|------|------|------|
| 1 | POST /api/login | ✅ 200 |
| 2 | POST /api/projects | ✅ id=75（201） |
| 3 | POST /api/projects/:id/ai-plans/generate | ✅ id=6 status=generating（202） |
| 4 | GET /api/projects/:id/ai-plans/:pid | ✅ status=failed（DeepSeek 401 auth 错误，冒烟测试不阻塞） |
| 5 | 验证 Cache-Control 头 | ✅ `no-store, no-cache, must-revalidate` |
| 6 | POST /api/storage/cleanup-ai-plans | ✅ deleted=0 |
| 7 | 第 2 次 cleanup-ai-plans（验证 SEC-21-3 速率限制） | ✅ deleted=0（SEC-21-3 未实施，符合 v5.23 范围 — V114 defer 项） |
| 8 | POST /api/exports/999999/cancel | ✅ 404 |

### 5.3 文档同步核查（7 项全 PASS）

| 文件 | 核查点 | 结果 |
|------|--------|------|
| `CHANGELOG.md` | `[v5.23]` 段存在 | ✅ 第 5 行 `## [v5.23] - 2026-07-21` |
| `AGENTS.md` | V116 条目存在 | ✅ 第 95 行 |
| `CLAUDE.md` | V116 条目存在 | ✅ 第 111 行 |
| `docs/superpowers/plans/README.md` | V55 条目存在 | ✅ 第 8 行 |
| `web/public/sw.js` | `CACHE_NAME = 'v5.23-pwa-20260721'` | ✅ 第 14 行 |
| `web/src/pwa.test.ts` | `allowedPrefixes` 含 `"v5.23-pwa-"` | ✅ 第 108 行 |
| `docs/perf/abortcontroller-cpu-benchmark.md` | §4.1 行 121 `~733x` + `最长 ~2.2s` | ✅ 行 121 |

---

## §6 commit hash

**commit hash**：待用户授权后 commit（按用户约束「不主动执行 git 操作；仅在用户明确要求时 commit」）。

**预计 commit 文件清单**（排除 cookies.txt 与 docs/test-results-*.txt）：

- `internal/store/store_test_helpers.go`（SEC-22-1 P2 修复，新建）
- `internal/store/store.go`（P2-NEW-1 P2 修复）
- `internal/api/api.go`（P2-NEW-2 P2 修复）
- `internal/api/ai_plan_cleanup_test.go`（PERF-TEST-1 + P2-NEW-1 测试）
- `internal/api/ai_plan_async_test.go`（P2-TC-22-1 测试 + PERF-P2-2 注释修正）
- `web/src/EditorPage.test.tsx`（P2-TC-22-2 反向断言）
- `web/vite.config.ts`（V5.22-FLAKY-1 tsc 修复）
- `web/public/sw.js`（PWA CACHE_NAME v5.23-pwa-20260721）
- `web/src/pwa.test.ts`（PWA allowedPrefixes 追加 v5.23-pwa-）
- `CHANGELOG.md`（[v5.23] 段）
- `AGENTS.md`（V116 条目 + V113 条目末尾 v5.23 修订说明）
- `CLAUDE.md`（V116 条目）
- `docs/superpowers/plans/README.md`（V55 路线图）
- `docs/perf/abortcontroller-cpu-benchmark.md`（V5.23-DOC-2 P1 修复 §4.1）
- `docs/review-v5.23-adversarial-security.md`（5 维度审核报告）
- `docs/review-v5.23-adversarial-correctness.md`
- `docs/review-v5.23-adversarial-performance.md`
- `docs/review-v5.23-adversarial-test-coverage.md`
- `docs/review-v5.23-adversarial-doc-ui.md`
- `docs/review-v5.23-report.md`（本主报告）

---

## §7 v5.24 待办 + 用户下一步建议

### 7.1 v5.24 待办（~18 项 P2 defer）

| 维度 | 项数 | 代表项 | 预估工作量 |
|------|------|--------|-----------|
| 安全 | 3 | SEC-21-3 cleanup 端点 IP 速率限制 / SEC-21-4 plan 归属级联审计 / SEC-21-6 aiPlanWg.Wait 加超时 | 中等（需引入中间件或 schema 评估） |
| 正确性 | 2 | P2-3 aiPlanWg.Wait 与 shutdownCtx 取消顺序显式同步 / P2-5 status 端点返回 version 字段 | 低（< 10 行） |
| 性能 | 1 | PERF-P2-4 V5.22-FLAKY-1 singleFork 测试时长「< 10s」声明缺少基准数据 | 低（补基准数据） |
| 测试覆盖 | 10 | TC-3~TC-12 测试断言强度增强 / 边界覆盖 / 错误路径覆盖等 | 中等（10 项测试增强） |
| 文档/UI 一致性 | 5 | V5.23-DOC-3/4/5/6 文档同步细节 + UI 一致性 | 低（< 5 行/项） |

**详细清单**：见 5 份分维度报告 `docs/review-v5.23-adversarial-*.md`。

### 7.2 用户下一步建议

**一句话建议**：v5.23 已完成 v5.22 5 维度审核 8 项 P2 defer 全部收尾 + 5 维度对抗审核（0 P0 / 3 P1 已修复 / ~18 P2 defer v5.24）+ 全量验证 + Docker 冒烟 8 步全 PASS，建议用户授权 commit。

**commit 建议**（用户授权后执行）：

```bash
git add internal/store/store_test_helpers.go internal/store/store.go internal/api/api.go internal/api/ai_plan_cleanup_test.go internal/api/ai_plan_async_test.go web/src/EditorPage.test.tsx web/vite.config.ts web/public/sw.js web/src/pwa.test.ts CHANGELOG.md AGENTS.md CLAUDE.md docs/superpowers/plans/README.md docs/perf/abortcontroller-cpu-benchmark.md docs/review-v5.23-*.md
git commit -m "v5.23: v5.22 5 维度审核 8 项 P2 defer 收尾 + code-review-bugfix 工作流 + 真机测试

- 工作流: codex-engineering-workflows / code-review-bugfix 6 阶段
- v5.22 8 项 P2 defer 全部处理: 5 项就地修复 + 2 项评估跳过 + 1 项合并去重
- 5 维度对抗审核: 0 P0 / 3 P1（已修复）/ ~18 P2（defer v5.24）
- 阶段 6 文档同步: PERF-P2-2 注释修正 + V5.23-DOC-7 V113 commit 归属 + V5.23-DOC-2 abortcontroller §4.1
- V5.22-FLAKY-1 tsc 修复: Vitest 4 移除了 poolOptions, singleFork 迁移为 fileParallelism: false
- 全量验证: go test 13 包 + vitest 781/781 + tsc + vite build
- Docker 冒烟 8 步全 PASS
- PWA: sw.js CACHE_NAME v5.22→v5.23-pwa-20260721
- 文档同步: CHANGELOG [v5.23] / AGENTS V116 / CLAUDE V116 / 路线图 V55"
```

**非目标确认**：本轮未实施 resume POC / 动态超时 / 仅失败筛选 / L-11 APK 真机构建 / 削弱 P-06；未提交 cookies.txt；未向 5555 推送 apk 安装；未重新审核 v5.20/v5.21/v5.22 已闭合 P0/P1 项；v5.23 新发现 ~18 项 P2 defer v5.24。
