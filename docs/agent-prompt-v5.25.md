# Agent 任务：new_docket_cut v5.25 — v5.24 5 维度审核 28 项 P2 defer 收尾 + code-review-bugfix 工作流 + 真机测试

工作区：`E:\Qin\ai\new_docket_cut`
语言：中文注释 / 中文用户文案 / 中文 commit message
**agent-workflow**：`codex-engineering-workflows` → **`code-review-bugfix`** 6 阶段（确定范围 → 结构化审核 → 分级问题 → 系统化调试 → 回归修复 TDD RED→GREEN→REFACTOR → 重新审核）
Subagent 模型：**优先 `cursor-grok-4.5-high-fast`**；失败回退 `composer-2.5-fast`。

宣告：`使用 codex-engineering-workflows / code-review-bugfix 6 阶段；叠加 TDD + verification-before-completion。`

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\huang\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\huang\.agents\skills\codex-engineering-workflows\SKILL.md` + `references/code-review-bugfix.md`
3. `C:\Users\huang\.claude\skills\test-driven-development\SKILL.md`
4. Superpowers `verification-before-completion`
5. 方法论清单：`docs/superpowers/audit-checklist.md`（5 维度 checklist + P0 分级策略）
6. 基线：`AGENTS.md` V117 / `CHANGELOG.md` `[v5.24]` / v5.24 五份分维度对抗审核报告：
   - `docs/review-v5.24-adversarial-correctness.md`（0 P0 / 0 P1 / 3 P2 defer v5.25+）
   - `docs/review-v5.24-adversarial-security.md`（0 P0 / 0 P1 / 4 P2 defer v5.25+）
   - `docs/review-v5.24-adversarial-performance.md`（0 P0 / 0 P1 / 6 P2 defer v5.25+）
   - `docs/review-v5.24-adversarial-test-coverage.md`（0 P0 / 0 P1 / 8 P2 defer v5.25+）
   - `docs/review-v5.24-adversarial-docs-ui-drift.md`（0 P0 / 0 P1 / 7 P2 + 1 既有基线 defer v5.25+）
7. v5.24 主报告：`docs/review-v5.24-report.md`（§7.1 v5.25 待办登记 28 项 P2 defer）

**勿** 重新审核 v5.20-v5.24 已闭合的 P0/P1 项。
**勿** 修改 v5.24 spec/plan/CHANGELOG/AGENTS/CLAUDE 中已对齐的描述。
**勿** 把 v5.17 resume 预研当未完成项（用户已确认 No-Go / 跳过 POC）。
**勿** 提交 `cookies.txt`；**勿** 向 5555 推送 apk 安装。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.24**（HEAD `0b057d6`，v5.23 5 维度审核 ~18 项 P2 defer 收尾 + code-review-bugfix 工作流已交付） |
| 本轮 | **v5.25** v5.24 5 维度审核 28 项 P2 defer 收尾 + code-review-bugfix 工作流 + 真机测试 |
| 禁止 | resume POC、动态超时、历史「仅失败」筛选、削弱 P-06、L-11 APK 真机构建、提交 `cookies.txt`、向 5555 推送 apk 安装 |
| Git 约束 | 不主动执行 git 操作；仅在用户明确要求时 commit；不 push |
| 工作区 | 应仅 `cookies.txt` 与 `docs/test-results-*.txt` 未跟踪；若发现有其他未提交改动先停下来澄清 |
| 代码风格 | 注释中文 / 用户文案中文 / 标识符英文 / commit message 中文 |
| 异步守卫 | 新增异步逻辑必须使用 `mountedRef` / `xxxRef` 防止 unmount 后 setState |
| 错误处理 | 所有文件路径必须 `pathInDataDir` 校验；用户输入必须 `BindJSON` 校验；goroutine 必须有 `context` 取消 |
| 测试命令 | Go 测试需加 `-tags test`（v5.24 P2-DOC-2 已在 CHANGELOG 顶部加注释提示） |

---

## 2. 范围与重心

### 2.1 本轮必须做（28 项 P2 defer，按维度分组）

#### A. 正确性维度（3 项 defer）

| ID | 文件 | 任务 | 评估 |
|----|------|------|------|
| P2-CORR-1 | `internal/api/api.go` 或测试文件 | `_ = apiSrv` 冗余赋值清理：检查 v5.24 测试中是否有 `_ = apiSrv` 模式，若有则改为有意义的赋值或删除。 | < 5 行改动 |
| P2-CORR-2 | `scripts/verify_no_test_helpers_in_prod.sh` | `mktemp -t` 跨平台兼容性：macOS/Linux 的 `mktemp -t` 语义不同，改为 `mktemp -d` 或 `mktemp -p` 提升兼容性。 | < 5 行改动 |
| P2-CORR-3 | 测试文件 | 测试清理顺序提示：在测试 teardown 中加注释说明清理顺序契约（先删数据再删表）。 | 仅注释 |

#### B. 安全维度（4 项 defer）

| ID | 文件 | 任务 | 评估 |
|----|------|------|------|
| P2-SEC-3 | `internal/api/api.go` | marshal 失败路径 `merr` 未截断至 500 字符：在 `UpdateAIPlanResult` 调用前对 `merr.Error()` 截断。 | < 10 行改动 |
| P2-SAFE-3 | `scripts/verify_no_test_helpers_in_prod.sh` + CI 配置 | CI 集成：将验证脚本集成到 CI 流水线（若项目有 `.github/workflows/` 或类似配置）。 | 中等工作量，若无 CI 配置则评估跳过 |
| P2-SHELL-1 | `scripts/verify_no_test_helpers_in_prod.sh` | `mktemp`/`trap` 兼容性：与 P2-CORR-2 合并修复，确保 shell 脚本在 bash/dash/zsh 兼容。 | < 10 行改动 |
| P2-LOG-1 | `internal/api/api.go` | 既有 `uerr` 日志未截断：检查 `runAIPlanGeneration` 中其他 `UpdateAIPlanResult` 失败路径的 `uerr` 日志是否截断。 | < 10 行改动 |

#### C. 性能维度（6 项 defer）

| ID | 文件 | 任务 | 评估 |
|----|------|------|------|
| PERF-P2-1 | `web/src/EditorPage.tsx` | 轮询超时 30x 冗余：检查 `aiPlanPollId` 或 `AbortController` 是否有 30 倍冗余的 setTimeout 调用，合并为单次。 | < 10 行改动 |
| PERF-P2-2 | `internal/api/ai_plan_cleanup_test.go` | 边界测试独立 Open：每个边界用例独立打开 DB，改为共享 DB 实例减少开销。 | 测试重构 |
| PERF-P2-3 | `web/vite.config.ts` | vitest 108.11s 回退评估：检查 `fileParallelism: false` 是否仍必要，若 vitest 升级后已稳定可恢复并行。 | 评估后决定 |
| PERF-P2-4 | `docs/perf/vitest-singlefork-benchmark.md` | environment 文档完整性：补充 §2.3 时间分解的 environment 行（6.7s 差值来源）。 | < 5 行文档 |
| PERF-P2-5 | `scripts/verify_no_test_helpers_in_prod.sh` | 验证脚本构建开销：量化脚本执行耗时，若 > 10s 则优化。 | benchmark |
| PERF-P2-6 | `internal/api/api.go` | panic 路径 `Sprintf` 二次复制：`fmt.Sprintf("internal panic: %v", r)` 的 `r` 已截断，但 `Sprintf` 本身会复制。改用 `fmt.Sprintf` + 手动截断或 `strings.Builder`。 | < 10 行改动 |

#### D. 测试覆盖维度（8 项 defer）

| ID | 文件 | 测试名 | 覆盖点 |
|----|------|--------|--------|
| P2-TC-COV-11 | `internal/api/ai_plan_async_test.go` | `TestPanicPathLastErrorTruncationBranch` | P2-SEC-1 截断分支独立测试（验证 panic 路径 last_error ≤ 500 字符） |
| P2-TC-COV-12 | `internal/api/ai_plan_async_test.go` | `TestMarshalFailureLastErrorTruncation` | P2-SEC-3 marshal 失败路径 merr 截断测试 |
| P2-TC-COV-13 | `web/src/EditorPage.test.tsx` | 时序依赖 flaky 风险测试 | 验证轮询超时测试不依赖真实时间 |
| P2-TC-COV-14 | `docs/review-v5.25-report.md` | 跨版本闭环验证 | 验证 v5.20-v5.24 所有 P0/P1 修复测试存在且通过 |
| P2-TC-COV-15 | `internal/api/ai_plan_cleanup_test.go` | `TestCleanupOldAIPlansMaxIterationsBoundary` | maxIterations=100 边界值测试（99/100/101 三个用例） |
| P2-TC-COV-16 | `internal/api/ai_plan_shutdown_test.go` | `TestShutdownCtxCheckAllFourPaths` | 验证 4 处 shutdownCtx 检查路径一致性 |
| P2-TC-COV-17 | `internal/api/ai_plan_cleanup_test.go` | `TestSeedFailedAIPlansForTestBoundary999` | 999/10000 边界遗漏补全（v5.24 P2-TC-COV-6 登记） |
| P2-TC-COV-18 | `scripts/verify_no_test_helpers_in_prod.sh` | 脚本自身测试 | 验证脚本在删除 `//go:build test` 后正确 exit 1 |

#### E. 文档/UI 一致性维度（7 项 P2 + 1 既有基线 defer）

| ID | 文件 | 任务 | 评估 |
|----|------|------|------|
| P2-DOC-1 | `internal/api/ai_plan_shutdown_test.go:280` | 注释行号引用修正：`api.go:6029-6034` → `api.go:6031-6034` | < 5 行改动 |
| P2-DOC-2 | `internal/api/ai_plan_shutdown_test.go:371` | 注释行号引用修正：`api.go:6031` → `api.go:6045` | < 5 行改动 |
| P2-DOC-3 | `docs/perf/vitest-singlefork-benchmark.md` §2.3 | 时间分解补充 environment 行（6.7s 差值来源） | < 5 行文档 |
| P2-DOC-4 | `docs/perf/abortcontroller-cpu-benchmark.md` §3.4 | 既有基线-1 修复：v5.20 setTimeout 最坏 2s → 修正为实际值 | < 5 行文档 |
| P2-DOC-5 | `AGENTS.md` V117 + `CLAUDE.md` V117 | 追加 v5.24 对抗审核就地修复描述（P2-SEC-1 / P2-CORR-2） | 文档增量 |
| P2-DOC-6 | `CHANGELOG.md` `[v5.24]` 段 | 追加 v5.24 对抗审核就地修复描述 | 文档增量 |
| P2-DOC-7 | `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` L-06 行 | 补注 v5.24 变更（test:stress 脚本 + verify_no_test_helpers_in_prod.sh） | < 5 行文档 |
| 既有基线-1 | 同 P2-DOC-4 | 与 P2-DOC-4 合并修复 | — |

### 2.2 必须做：5 维度对抗审核（v5.25 改动范围）

完成 A/B/C/D/E 全部修改后，对 v5.25 改动做 5 维度并行审核：

| 维度 | 重心 | 输出 |
|------|------|------|
| 安全 | P2-SEC-3 merr 截断是否引入新问题；P2-LOG-1 uerr 截断是否影响日志可读性；P2-SHELL-1 shell 兼容性修复是否引入新漏洞 | `docs/review-v5.25-adversarial-security.md` |
| 正确性 | P2-CORR-1/2/3 修复是否引入新问题；P2-TC-COV-16 四路径一致性测试是否真实覆盖；本轮新增测试的断言强度 | `docs/review-v5.25-adversarial-correctness.md` |
| 性能 | PERF-P2-1 轮询超时合并是否影响功能；PERF-P2-3 vitest 并行恢复是否 flaky；PERF-P2-6 Sprintf 优化是否可衡量 | `docs/review-v5.25-adversarial-performance.md` |
| 测试覆盖 | P2-TC-COV-11~18 是否真实触发目标分支；P2-TC-COV-14 跨版本闭环验证是否完整；本轮新增测试的断言强度 | `docs/review-v5.25-adversarial-test-coverage.md` |
| 文档/UI 一致性 | P2-DOC-1~7 是否闭合；本轮 CHANGELOG/AGENTS/CLAUDE/路线图是否同步；需求文档 L-06 注脚是否准确 | `docs/review-v5.25-adversarial-docs-ui-drift.md` |

汇总主报告：`docs/review-v5.25-report.md`（含 §1 工作流理由 / §2 范围 / §3 5 维度结果 / §4 文件路径 / §5 验证命令与结果 / §6 commit hash / §7 v5.26 待办 + 用户下一步建议）

### 2.3 不在本轮范围

- resume / 规格 §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选（v5.16 规格锁定不做）
- L-11 APK 真机构建（依赖用户本机 JDK/Android Studio）
- 任何需求文档/UI 原型图变更（本轮纯 P2 收尾 + 测试 + 文档增量）
- v5.20-v5.24 已闭合的 P0/P1 项重审
- 评估为「可接受现状」或「N/A」的项

---

## 3. 审核契约（对照 `audit-checklist.md` §2）

### 3.1 P0/P1/P2 分级

- **P0**：< 20 行就地修复阻塞 tag；≥ 20 行或需架构改动 defer 到 v5.26
- **P1**：必须在 tag 前修复，每个 P1 配套一个回归测试
- **P2**：可快速修复（< 10 行、无架构改动）→ 就地修复；否则 defer 到 v5.26

### 3.2 汇总去重

- 同一问题被多维度标记时合并为单条；标注涉及维度
- 5 维度 subagent 独立输出后由主 agent 汇总去重

### 3.3 修复策略

- 本轮已实施的 A/B/C/D/E 全部修改视为 v5.25 范围内变更，不重新审核其本身
- 5 维度审核聚焦「跨切片累积的系统性问题」与「本轮修改引入的新问题」
- 每个新发现的 P1 修复配套一个回归测试

---

## 4. 实施顺序（code-review-bugfix 6 阶段 + TDD）

### 阶段 1 — 确定范围

- 读取 v5.24 五份分维度报告，确认 28 项 P2 defer 清单
- 按维度分组（A 正确性 3 / B 安全 4 / C 性能 6 / D 测试覆盖 8 / E 文档 7+1）
- 评估每项工作量，标记「就地修复」/「评估跳过」/「defer v5.26」

### 阶段 2 — 结构化审核

- 对每项 P2 做根因分析：是代码缺陷 / 测试缺口 / 文档 drift / 设计权衡
- 记录审核结论到 `docs/review-v5.25-structured-analysis.md`（临时工作文件，可合并到主报告）

### 阶段 3 — 分级问题

- 按修复难度分级：快速修复（< 10 行）/ 中等（10-50 行）/ 复杂（> 50 行或需架构改动）
- 快速修复本轮实施；中等本轮实施但需配套测试；复杂 defer v5.26

### 阶段 4 — 系统化调试（RED）

- 对每项代码修复先写失败测试：
  - P2-SEC-3：`TestMarshalFailureLastErrorTruncation`（验证 merr 截断至 500 字符）
  - P2-LOG-1：`TestUerrLogTruncation`（验证 uerr 日志截断）
  - P2-TC-COV-11：`TestPanicPathLastErrorTruncationBranch`（独立截断分支测试）
  - P2-TC-COV-12：`TestMarshalFailureLastErrorTruncation`（与 P2-SEC-3 合并）
  - P2-TC-COV-15：`TestCleanupOldAIPlansMaxIterationsBoundary`（99/100/101 边界）
  - P2-TC-COV-16：`TestShutdownCtxCheckAllFourPaths`（4 路径一致性）
  - P2-TC-COV-17：`TestSeedFailedAIPlansForTestBoundary999`（999/10000 边界补全）

### 阶段 5 — 回归修复（GREEN → REFACTOR）

- 实施修复使测试通过：
  - B 安全维度（4 项）：P2-SEC-3 merr 截断 → P2-LOG-1 uerr 截断 → P2-SHELL-1 shell 兼容性 → P2-SAFE-3 CI 集成（评估）
  - A 正确性维度（3 项）：P2-CORR-1 冗余清理 → P2-CORR-2 mktemp 兼容性 → P2-CORR-3 清理顺序注释
  - C 性能维度（6 项）：PERF-P2-1 轮询合并 → PERF-P2-6 Sprintf 优化 → PERF-P2-2 测试 DB 共享 → PERF-P2-3 vitest 并行评估 → PERF-P2-4 文档补全 → PERF-P2-5 脚本开销量化
  - D 测试覆盖维度（8 项）：P2-TC-COV-11~18 按顺序实施
  - E 文档维度（7+1 项）：P2-DOC-1~7 + 既有基线-1 按顺序实施

### 阶段 6 — 重新审核（5 维度并行对抗审核）

- 5 个 search subagent 各自输出报告
- 主 agent 汇总去重
- 修复所有新发现 P0/P1
- P2 快速修复或 defer v5.26

### 阶段 7 — 全量验证

- `go test -tags test ./... -short` 13 包全绿
- `cd web && npx vitest run` 全绿（基线 781 测试 + 新增 ~7 测试）
- `cd web && npx tsc -b` 零错误
- `cd web && npx vite build` 成功

### 阶段 8 — Docker 真机冒烟（详见 §5）

### 阶段 9 — 浏览器真机抽查（详见 §5）

### 阶段 10 — 文档同步

- `CHANGELOG.md` `[v5.25]` 段
- `AGENTS.md` V118 条目
- `CLAUDE.md` V118 条目
- `docs/superpowers/plans/README.md` V57 路线图条目
- `web/public/sw.js` CACHE_NAME → `v5.25-pwa-20260722`
- `web/src/pwa.test.ts` allowedPrefixes 追加 `v5.25-pwa-`

### 阶段 11 — 主报告

- `docs/review-v5.25-report.md` 闭环

### 阶段 12 — commit（用户未禁止时）

- 排除 `cookies.txt` 与 `docs/test-results-*.txt`
- 不 push

---

## 5. 真机测试契约（用户明确要求）

### 5.1 Docker 真机冒烟（必须 PASS）

```powershell
# 重建镜像（Windows 用 docker-compose.local.yml 移除 /dev/dri）
docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build

# 等待 health
docker compose ps   # new_docket_cut-app-1 状态应为 Up

# 1. 登录
$body = '{"username":"admin","password":"admin"}'
$resp = Invoke-WebRequest -Uri http://localhost:8080/api/login -Method Post -Body $body -ContentType "application/json" -SessionVariable s -UseBasicParsing
# 期望：200

# 2. 创建测试项目
$createBody = '{"name":"v525_smoke_test"}'
$createResp = Invoke-RestMethod -Uri http://localhost:8080/api/projects -Method Post -Body $createBody -ContentType "application/json" -WebSession $s
$projectId = $createResp.id
# 期望：200 + { id, name }

# 3. 触发 AI 计划生成（异步）
$genResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/generate" -Method Post -WebSession $s
# 期望：202 + { id, status: 'generating' }
$planId = $genResp.id

# 4. 轮询 status（轻量端点）
Start-Sleep -Seconds 2
$statusResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession $s
# 期望：200 + { status, last_error? }

# 5. 验证 Cache-Control 头
$headers = (Invoke-WebRequest -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession $s -UseBasicParsing).Headers
$headers['Cache-Control']  # 期望：no-store, no-cache, must-revalidate

# 6. 触发 ai_plans 清理端点
$cleanupResp = Invoke-RestMethod -Uri "http://localhost:8080/api/storage/cleanup-ai-plans" -Method Post -WebSession $s
# 期望：200 + { deleted: N }

# 7. 第 2 次 cleanup-ai-plans（验证无副作用）
$cleanupResp2 = Invoke-RestMethod -Uri "http://localhost:8080/api/storage/cleanup-ai-plans" -Method Post -WebSession $s
# 期望：200 + { deleted: 0 }

# 8. 取消不存在的 export
try {
    Invoke-RestMethod -Uri "http://localhost:8080/api/exports/999999/cancel" -Method Post -WebSession $s
} catch {
    $_.Exception.Response.StatusCode.value__  # 期望：404
}

# 9. 验证 SEC-22-1 生产二进制不含 test helpers（v5.24 P2-TC-COV-3 脚本）
# 在宿主机执行（非容器内）：
# bash scripts/verify_no_test_helpers_in_prod.sh
# 期望：exit 0
```

### 5.2 浏览器真机抽查（必须 PASS）

在浏览器中访问 `http://localhost:8080`，登录 admin/admin，抽查以下路径：

1. **AI 计划生成流程未回归**：进入任一项目 → 点击「生成 AI 计划」→ 按钮显示「生成中...」→ 等待 2s 内首次轮询 → 若 LLM 失败显示「AI 计划生成失败」+ 「重试」按钮
2. **unmount 防泄漏**：AI 计划生成中切到其他项目 → 控制台无 React 警告 → Network 面板观察轮询请求立即停止（AbortController 生效）
3. **存储管理面板**：设置 → 存储 → 触发「清理 AI 计划」按钮 → toast 显示「已清理 N 条 AI 计划记录」→ 快速二次点击验证无副作用
4. **导出流程未回归**：导出任一项目 → 进度推送正常 → 取消按钮可用 → 历史列表正常
5. **PWA 缓存更新**：浏览器 DevTools → Application → Service Workers → 验证 `v5.25-pwa-20260722` 已激活

### 5.3 测试通过判据

- Docker 冒烟 9 步全 PASS
- 浏览器抽查 5 项全 PASS
- 全量 `go test -tags test` / `vitest` / `tsc -b` / `vite build` 全绿
- 5 维度对抗审核 0 P0 / 0 P1（或所有新 P1 已就地修复 + 配套回归测试）
- 文档同步：CHANGELOG `[v5.25]` / AGENTS V118 / CLAUDE V118 / 路线图 V57 版本号一致
- PWA `sw.js` CACHE_NAME 升级为 `v5.25-pwa-20260722` + `pwa.test.ts` allowedPrefixes 追加 `v5.25-pwa-`

---

## 6. 非目标

- resume / §8 POC
- 导出动态超时 / 历史「仅失败」筛选
- 削弱 P-06
- L-11 APK 真机构建
- 需求文档/UI 原型图变更（仅 L-06 末尾补注脚）
- 无关大重构
- 提交 `cookies.txt`
- 向 5555 推送 apk 安装
- 重新审核 v5.20-v5.24 已闭合的 P0/P1 项
- v5.24 报告中已标记「可接受现状」或「N/A」的项

---

## 7. 完成报告结构

`docs/review-v5.25-report.md`：

1. 主工作流 + 理由（code-review-bugfix 6 阶段）
2. 范围（做/不做）
3. 5 维度审核结果（P0/P1/P2 数量 + 修复明细）
4. 文件路径（审核报告 + 修复代码 + 测试 + 文档同步）
5. 验证命令与结果（go test / vitest / tsc / build / Docker smoke / 浏览器抽查）
6. commit hash 或未 commit
7. v5.26 待办（defer 项）+ 用户下一步一句话建议

---

## 8. 验收标准

1. **P2 修复**：A/B/C/D/E 部分 28 项 P2 全部处理（实施或评估标记 N/A 后不实施，需在报告中说明理由）
2. **测试补全**：D 部分 8 项测试补全全部完成；后端新增测试 ≥ 5 个、前端新增/改造测试 ≥ 2 个
3. **文档增量**：E 部分 7+1 项文档增量全部闭合
4. **对抗审核**：5 份分维度报告 `docs/review-v5.25-adversarial-*.md` + 主报告 `docs/review-v5.25-report.md` 齐全
5. **零 P0/P1**：所有新发现 P0/P1 已就地修复 + 配套回归测试
6. **全量测试**：`go test -tags test ./... -short` 13 包全绿；`cd web && npx vitest run` 全绿（≥ 788 测试）；`npx tsc -b` 零错误；`npx vite build` 成功
7. **Docker 真机冒烟**：9 步全 PASS（login / 创建项目 / POST ai-plans/generate / GET status / Cache-Control 头 / cleanup-ai-plans 端点 / 第 2 次 cleanup / export cancel 404 / verify_no_test_helpers_in_prod.sh）
8. **浏览器真机抽查**：5 项全 PASS（AI 计划流程 / unmount 防泄漏 / 存储清理 / 导出未回归 / PWA 缓存更新）
9. **PWA**：`sw.js` CACHE_NAME 升级为 `v5.25-pwa-20260722`；`pwa.test.ts` allowedPrefixes 追加 `v5.25-pwa-`
10. **文档同步**：CHANGELOG `[v5.25]` / AGENTS V118 / CLAUDE V118 / 路线图 V57 版本号一致
11. **commit**（用户未禁止时）：commit message 中文；排除 `cookies.txt` 与 `docs/test-results-*.txt`；不 push
