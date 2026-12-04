# v5.24 主审核报告 — v5.23 5 维度审核 ~18 项 P2 defer 收尾 + code-review-bugfix 工作流 + 真机测试

- **版本**：v5.24
- **基线**：v5.23（HEAD `3f92c42`）
- **审核时间**：2026-07-21
- **审核方法论**：`docs/superpowers/audit-checklist.md` §2 五维度并行对抗审核
- **工作流**：`codex-engineering-workflows` → `code-review-bugfix` 6 阶段（确定范围 → 结构化审核 → 分级问题 → 系统化调试 → 回归修复 TDD RED→GREEN→REFACTOR → 重新审核）
- **工作流参考**：`C:\Users\{user}\.agents\skills\codex-engineering-workflows\references\code-review-bugfix.md`

---

## §1 工作流理由

v5.23 主报告 §7.1 登记的 ~18 项 P2 defer 需要收尾。v5.24 选用 `code-review-bugfix` 工作流：

1. **阶段 1 RED**：先写失败测试（P2-TC-COV-2 panic 路径 uerr 分支测试等）
2. **阶段 2 GREEN**：再做最小根因修复（14 项：P2-SEC-1 日志截断 + P2-CORR-2 shutdownCtx 检查 + 正向测试 + P2-TC-COV-2 uerr 分支测试 + P2-TC-COV-3 验证脚本 + P2-TC-COV-4 注释字符数修正 + P2-TC-COV-5 断言阈值 529→514 + P2-TC-COV-6 helper 边界测试 + P2-TC-COV-7 日志强断言 + P2-TC-COV-8 test:stress + P2-TC-COV-9 全等断言 + P2-TC-COV-10 耦合注释 + P2-DOC-2 测试命令提示 + PERF-P2-4 基准数据 + P2-SAFE-2 评估）
3. **阶段 3 5 维度对抗审核**：对本轮 V117 实际改动做 5 维度并行对抗审核
4. **阶段 4 全量验证**：Go test + Vitest + tsc + vite build
5. **阶段 5 Docker 真机冒烟**：8 步全 PASS
6. **阶段 6 文档同步**：PWA + CHANGELOG + AGENTS + CLAUDE + 路线图
7. **阶段 7 主报告**：本报告闭环
8. **阶段 8 commit**：用户授权后

工作流选择 `code-review-bugfix`：v5.23 5 维度审核已登记 ~18 项 P2 defer，本轮是「审核发现的问题」的「系统化调试 + 回归修复」，符合 `code-review-bugfix` 6 阶段流程。

---

## §2 范围

### 2.1 本轮完成（阶段 2 GREEN 14 项）

| ID | 文件 | 任务 | 状态 |
|----|------|------|------|
| P2-SEC-1 | `internal/api/api.go:5975` | panic 路径 `log.Printf` 的 `r` 未截断，补 500 字符截断与 panicMsg 截断对齐 | ✅ 就地修复 |
| P2-CORR-2 | `internal/api/api.go:6036-6049` + `internal/api/ai_plan_shutdown_test.go`（新增 `TestMarshalFailureWritesFailedStatus` 正向测试） | marshal 失败路径补 `shutdownCtx.Err()` 检查（4 处路径一致性，防御性深度）+ 正向测试验证修复不破坏现有行为 | ✅ 就地修复 + 测试添加 |
| P2-TC-COV-2 | `internal/api/ai_plan_async_test.go` | 新增 `TestPanicPathUpdateAIPlanResultErrorLogged` 测试（验证 uerr 分支日志含 "UpdateAIPlanResult failed after panic"） | ✅ 测试添加 |
| P2-TC-COV-3 | `scripts/verify_no_test_helpers_in_prod.sh`（新建）+ `AGENTS.md` | SEC-22-1 生产构建自动化验证脚本（go build → go tool nm 扫描 → 符号检查） + AGENTS.md 集成 | ✅ 就地修复 |
| P2-TC-COV-4 | `internal/api/ai_plan_async_test.go:416` | 注释字符数计算修正：prefix 15→16 字符（"internal panic: " 长度实为 16） | ✅ 就地修复 |
| P2-TC-COV-5 | `internal/api/ai_plan_async_test.go:342` | 断言阈值从宽松 529 改为严格 514（500 截断 + 14 后缀的数学上限） | ✅ 就地修复 |
| P2-TC-COV-6 | `internal/api/ai_plan_cleanup_test.go`（新增 `TestSeedFailedAIPlansForTestBoundary`） | helper 边界测试：0/1/1000/1001/9999 五个边界（999/10000 边界遗漏已登记 P2-TC-COV-17 defer v5.25+） | ✅ 测试添加 |
| P2-TC-COV-7 | `internal/api/ai_plan_cleanup_test.go:309-324` | 日志强断言：remaining=0 时不打 "failed to query remaining" / "reached maxIterations" / "completed in" 三项反向断言 | ✅ 就地修复 |
| P2-TC-COV-8 | `web/package.json` + `AGENTS.md` | 新增 `test:stress` 脚本 + AGENTS.md 测试命令块集成 | ✅ 就地修复 |
| P2-TC-COV-9 | `internal/api/ai_plan_async_test.go:420-427` | message 内容全等断言：`expectedMsg := "internal panic: " + strings.Repeat("B", 484)` | ✅ 就地修复 |
| P2-TC-COV-10 | `web/src/EditorPage.test.tsx` | P2-TC-22-2 反向断言测试末尾追加 poll 间隔耦合注释 | ✅ 就地修复 |
| P2-DOC-2 | `CHANGELOG.md` 顶部 | 追加 HTML 注释块提示 Go 测试命令需加 `-tags test` | ✅ 就地修复 |
| PERF-P2-4 | `web/vite.config.ts` + `docs/perf/vitest-singlefork-benchmark.md`（新建） | 注释从「< 10s」修订为实测数据 + 新建 benchmark 文档 | ✅ 就地修复 |
| P2-SAFE-2 | — | 评估结论为 P2-TC-COV-3 已覆盖 SEC-22-1 生产二进制验证，无需额外静态扫描测试 | ✅ 评估跳过 |

### 2.2 不在本轮范围

- resume / §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选（v5.16 规格锁定不做）
- L-11 APK 真机构建（依赖用户本机 JDK/Android Studio）
- 任何需求文档/UI 原型图变更（本轮纯 P2 收尾 + 测试 + 文档增量）
- v5.20-v5.23 已闭合的 P0/P1 项重审
- v5.24 新发现 28 项 P2 defer（详见 §3.4，defer v5.25+）
- 勿提交 cookies.txt；勿向 5555 推送 apk 安装

---

## §3 5 维度对抗审核结果

### 3.1 汇总去重

| 维度 | P0 | P1 | P2 | 已修复 | defer v5.25+ |
|------|-----|-----|-----|--------|--------------|
| 正确性 | 0 | 0 | 3 | 0 | 3 |
| 安全 | 0 | 0 | 4 | 0 | 4 |
| 性能 | 0 | 0 | 6 | 0 | 6 |
| 测试覆盖 | 0 | 0 | 8 | 0 | 8 |
| 文档/UI 一致性 | 0 | 0 | 7 + 1 既有基线 | 0 | 7 + 1 既有基线 |
| **去重后** | **0** | **0** | **28** | **0** | **28** |

### 3.2 P0/P1 就地修复

本轮 5 维度对抗审核 **0 P0 / 0 P1**，无需就地修复。v5.24 tag 门槛通过。

### 3.3 P2 代表项（28 项 defer v5.25+）

| 维度 | 项数 | 代表项 |
|------|------|--------|
| 正确性 | 3 | `_ = apiSrv` 冗余 / `mktemp -t` 跨平台兼容性 / 测试清理顺序提示 |
| 安全 | 4 | P2-SEC-3 marshal merr 未截断 / P2-SAFE-3 CI 集成缺失 / P2-SHELL-1 mktemp/trap 兼容性 / P2-LOG-1 既有 uerr 日志未截断 |
| 性能 | 6 | PERF-P2-1 轮询超时 30x 冗余 / PERF-P2-2 边界测试独立 Open / PERF-P2-3 vitest 108.11s 回退 / PERF-P2-4 environment 文档完整性 / PERF-P2-5 验证脚本构建开销 / PERF-P2-6 panic 路径 Sprintf 二次复制 |
| 测试覆盖 | 8 | P2-TC-COV-11~18，含 P2-SEC-1 截断分支无测试 / 时序依赖 flaky 风险 / 跨版本未闭环等 |
| 文档/UI 一致性 | 7 + 1 既有基线 | 文档同步细节 + UI 一致性 |

**详细清单**：见 5 份分维度报告 `docs/review-v5.24-adversarial-*.md`。

---

## §4 文件路径

### 4.1 审核报告（6 份）

| 文件 | 描述 |
|------|------|
| `docs/review-v5.24-adversarial-correctness.md` | 正确性维度（0 P0 / 0 P1 / 3 P2 defer v5.25+） |
| `docs/review-v5.24-adversarial-security.md` | 安全维度（0 P0 / 0 P1 / 4 P2 defer v5.25+） |
| `docs/review-v5.24-adversarial-performance.md` | 性能维度（0 P0 / 0 P1 / 6 P2 defer v5.25+） |
| `docs/review-v5.24-adversarial-test-coverage.md` | 测试覆盖维度（0 P0 / 0 P1 / 8 P2 defer v5.25+） |
| `docs/review-v5.24-adversarial-docs-ui-drift.md` | 文档/UI 一致性维度（0 P0 / 0 P1 / 7 P2 + 1 既有基线 defer v5.25+） |
| `docs/review-v5.24-report.md` | 本主报告 |

### 4.2 阶段 2 GREEN 修复代码（14 项）

| 文件 | 修改 |
|------|------|
| `internal/api/api.go` | P2-SEC-1：panic 路径 `log.Printf` 的 `r` 补 500 字符截断；P2-CORR-2：marshal 失败路径补 `shutdownCtx.Err()` 检查 |
| `internal/api/ai_plan_async_test.go` | P2-TC-COV-2：新增 `TestPanicPathUpdateAIPlanResultErrorLogged` 测试（87 行）+ `log` import；P2-TC-COV-4：注释 prefix 15→16 字符修正；P2-TC-COV-5：断言阈值 529→514；P2-TC-COV-9：message 内容全等断言 |
| `internal/api/ai_plan_shutdown_test.go` | P2-CORR-2：新增 `TestMarshalFailureWritesFailedStatus` 正向测试（104 行）+ `math` import，验证 marshal 失败路径写入 status='failed'（shutdownCtx 未取消） |
| `internal/api/ai_plan_cleanup_test.go` | P2-TC-COV-6：新增 `TestSeedFailedAIPlansForTestBoundary` 边界测试（5 个用例：0/1/1000/1001/9999）；P2-TC-COV-7：`TestCleanupOldAIPlansExact10000Boundary` 加 3 项日志反向断言 |
| `web/src/EditorPage.test.tsx` | P2-TC-COV-10：P2-TC-22-2 反向断言测试末尾追加 poll 间隔耦合注释 |
| `CHANGELOG.md` | P2-DOC-2：顶部追加 HTML 注释块提示 Go 测试命令需加 `-tags test` |
| `web/vite.config.ts` | PERF-P2-4：注释从「< 10s」修订为实测数据（781 tests / 108.11s） |
| `docs/perf/vitest-singlefork-benchmark.md`（新建） | PERF-P2-4：新建 benchmark 文档（134 行，含背景/实测数据/时间分解/并发模式对比估算/回退决策建议） |
| `web/package.json` | P2-TC-COV-8：新增 `test:stress` 脚本 |
| `AGENTS.md` | P2-TC-COV-8 + P2-TC-COV-3：测试命令块集成 test:stress + verify_no_test_helpers_in_prod.sh |
| `scripts/verify_no_test_helpers_in_prod.sh`（新建） | P2-TC-COV-3：SEC-22-1 生产构建自动化验证脚本（go build → go tool nm 扫描 → 符号检查） |

### 4.3 阶段 6 文档同步（6 项）

| 文件 | 修改 |
|------|------|
| `web/public/sw.js` | `CACHE_NAME` v5.23→v5.24-pwa-20260721 + 注释 v5.23→v5.24 |
| `web/src/pwa.test.ts` | `allowedPrefixes` 数组首位追加 `"v5.24-pwa-"` |
| `CHANGELOG.md` | 追加 `[v5.24]` 段（目标 / 14 项 GREEN / 5 维度审核结果 / 全量验证 / PWA / 非目标） |
| `AGENTS.md` | 追加 V117 条目（v5.24 全部工作内容 A-G 七大块） |
| `CLAUDE.md` | 追加 V117 条目（引用 AGENTS.md V117，内容精简） |
| `docs/superpowers/plans/README.md` | 追加 V56 路线图条目（v5.24 工作内容 + 5 维度审核结果） |

---

## §5 验证命令与结果

### 5.1 全量验证

| 命令 | 结果 |
|------|------|
| `go test -tags test ./... -short` | ✅ 13 包全绿（api 包 42.4s） |
| `cd web && npx vitest run` | ✅ 781/781 全绿（108.11s，fileParallelism: false 串行模式） |
| `cd web && npx tsc -b` | ✅ 0 错误 |
| `cd web && npx vite build` | ✅ 成功（59 modules，374ms） |

### 5.2 Docker 真机冒烟（8 步全 PASS）

| 步骤 | 命令 | 结果 |
|------|------|------|
| 1 | POST /api/login | ✅ 200 |
| 2 | POST /api/projects | ✅ id=77（201） |
| 3 | POST /api/projects/:id/ai-plans/generate | ✅ id=7 status=generating（202） |
| 4 | GET /api/projects/:id/ai-plans/:pid/status | ✅ status=generating（200） |
| 5 | 验证 Cache-Control 头 | ✅ `no-store, no-cache, must-revalidate` |
| 6 | POST /api/storage/cleanup-ai-plans | ✅ deleted=0（200） |
| 7 | 第 2 次 cleanup-ai-plans | ✅ deleted=0（200） |
| 8 | POST /api/exports/999999/cancel | ✅ 404 |

### 5.3 文档同步核查（6 项全 PASS）

| 文件 | 核查点 | 结果 |
|------|--------|------|
| `CHANGELOG.md` | `[v5.24]` 段存在 | ✅ 第 10 行 `## [v5.24] - 2026-07-21` |
| `AGENTS.md` | V117 条目存在 | ✅ 第 96 行 |
| `CLAUDE.md` | V117 条目存在 | ✅ 第 112 行 |
| `docs/superpowers/plans/README.md` | V56 条目存在 | ✅ 第 9 行 |
| `web/public/sw.js` | `CACHE_NAME = 'v5.24-pwa-20260721'` | ✅ 第 14 行 |
| `web/src/pwa.test.ts` | `allowedPrefixes` 含 `"v5.24-pwa-"` | ✅ 第 108 行 |

---

## §6 commit hash

**commit hash**：待用户授权后 commit（按用户约束「不主动执行 git 操作；仅在用户明确要求时 commit」）。

**预计 commit 文件清单**（排除 cookies.txt 与 docs/test-results-*.txt）：

- `internal/api/api.go`（P2-SEC-1 + P2-CORR-2 P2 修复）
- `internal/api/ai_plan_async_test.go`（P2-TC-COV-2 测试 + P2-TC-COV-4 注释 + P2-TC-COV-5 断言 + P2-TC-COV-9 全等断言 + log import）
- `internal/api/ai_plan_shutdown_test.go`（P2-CORR-2 正向测试 TestMarshalFailureWritesFailedStatus + math import）
- `internal/api/ai_plan_cleanup_test.go`（P2-TC-COV-6 边界测试 + P2-TC-COV-7 日志强断言）
- `web/src/EditorPage.test.tsx`（P2-TC-COV-10 耦合注释）
- `web/vite.config.ts`（PERF-P2-4 实测基准数据）
- `web/package.json`（P2-TC-COV-8 test:stress 脚本）
- `web/public/sw.js`（PWA CACHE_NAME v5.24-pwa-20260721）
- `web/src/pwa.test.ts`（PWA allowedPrefixes 追加 v5.24-pwa-）
- `CHANGELOG.md`（[v5.24] 段 + P2-DOC-2 注释）
- `AGENTS.md`（V117 条目 + P2-TC-COV-8/3 集成）
- `CLAUDE.md`（V117 条目）
- `docs/superpowers/plans/README.md`（V56 路线图）
- `docs/perf/vitest-singlefork-benchmark.md`（PERF-P2-4 benchmark 文档，新建）
- `scripts/verify_no_test_helpers_in_prod.sh`（P2-TC-COV-3 验证脚本，新建）
- `docs/review-v5.24-adversarial-correctness.md`（5 维度审核报告）
- `docs/review-v5.24-adversarial-security.md`
- `docs/review-v5.24-adversarial-performance.md`
- `docs/review-v5.24-adversarial-test-coverage.md`
- `docs/review-v5.24-adversarial-docs-ui-drift.md`
- `docs/review-v5.24-report.md`（本主报告）

---

## §7 v5.25 待办 + 用户下一步建议

### 7.1 v5.25 待办（28 项 P2 defer）

| 维度 | 项数 | 代表项 | 预估工作量 |
|------|------|--------|-----------|
| 正确性 | 3 | `_ = apiSrv` 冗余 / `mktemp -t` 跨平台兼容性 / 测试清理顺序提示 | 低（< 5 行/项） |
| 安全 | 4 | P2-SEC-3 marshal merr 未截断 / P2-SAFE-3 CI 集成缺失 / P2-SHELL-1 mktemp/trap 兼容性 / P2-LOG-1 既有 uerr 日志未截断 | 低-中（截断 < 10 行，CI 集成中等） |
| 性能 | 6 | PERF-P2-1 轮询超时 30x 冗余 / PERF-P2-2 边界测试独立 Open / PERF-P2-3 vitest 108.11s 回退 / PERF-P2-4 environment 文档完整性 / PERF-P2-5 验证脚本构建开销 / PERF-P2-6 panic 路径 Sprintf 二次复制 | 低-中（部分 < 10 行，vitest 回退需评估） |
| 测试覆盖 | 8 | P2-TC-COV-11~18，含截断分支测试 / 时序依赖 flaky 风险 / 跨版本未闭环等 | 中等（8 项测试增强） |
| 文档/UI 一致性 | 7 + 1 既有基线 | 文档同步细节 + UI 一致性 | 低（< 5 行/项） |

**详细清单**：见 5 份分维度报告 `docs/review-v5.24-adversarial-*.md`。

### 7.2 用户下一步建议

**一句话建议**：v5.24 已完成 v5.23 5 维度审核 ~18 项 P2 defer 收尾 + 阶段 2 GREEN 14 项修复 + 5 维度对抗审核（0 P0 / 0 P1 / 28 P2 defer v5.25+）+ 全量验证 + Docker 冒烟 8 步全 PASS + 文档同步，建议用户授权 commit。

**commit 建议**（用户授权后执行）：

```bash
git add internal/api/api.go internal/api/ai_plan_async_test.go internal/api/ai_plan_shutdown_test.go internal/api/ai_plan_cleanup_test.go web/src/EditorPage.test.tsx web/vite.config.ts web/package.json web/public/sw.js web/src/pwa.test.ts CHANGELOG.md AGENTS.md CLAUDE.md docs/superpowers/plans/README.md docs/perf/vitest-singlefork-benchmark.md scripts/verify_no_test_helpers_in_prod.sh docs/review-v5.24-*.md
git commit -m "v5.24: v5.23 5 维度审核 ~18 项 P2 defer 收尾 + code-review-bugfix 工作流 + 真机测试

- 工作流: codex-engineering-workflows / code-review-bugfix 6 阶段
- 阶段 2 GREEN 14 项修复: P2-SEC-1 日志截断 + P2-CORR-2 shutdownCtx 检查+正向测试 + P2-TC-COV-2 uerr 分支测试 + P2-TC-COV-3 验证脚本 + P2-TC-COV-4 注释修正 + P2-TC-COV-5 断言阈值 + P2-TC-COV-6 helper 边界测试 + P2-TC-COV-7 日志强断言 + P2-TC-COV-8 test:stress + P2-TC-COV-9 全等断言 + P2-TC-COV-10 耦合注释 + P2-DOC-2 测试命令提示 + PERF-P2-4 基准数据 + P2-SAFE-2 评估
- 5 维度对抗审核: 0 P0 / 0 P1 / 28 P2（defer v5.25+）
- 全量验证: go test 13 包 + vitest 781/781 + tsc + vite build
- Docker 冒烟 8 步全 PASS
- PWA: sw.js CACHE_NAME v5.23→v5.24-pwa-20260721
- 文档同步: CHANGELOG [v5.24] / AGENTS V117 / CLAUDE V117 / 路线图 V56"
```

**非目标确认**：本轮未实施 resume POC / 动态超时 / 仅失败筛选 / L-11 APK 真机构建 / 削弱 P-06；未提交 cookies.txt；未向 5555 推送 apk 安装；未重新审核 v5.20-v5.23 已闭合 P0/P1 项；v5.24 新发现 28 项 P2 defer v5.25+。
