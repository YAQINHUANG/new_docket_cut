# v5.25 结构化审核与分级（临时工作文件）

> 本文件合并 code-review-bugfix 6 阶段中阶段 1（确定范围）+ 阶段 2（结构化审核）+ 阶段 3（分级问题）的产物。
> 主报告 `docs/review-v5.25-report.md` 闭环后本文件可作为附录保留。

## §1 范围（28 项 P2 defer）

依据 `docs/review-v5.24-report.md` §7.1 登记的 28 项 P2 defer，按 5 维度分组：

- A 正确性：3 项
- B 安全：4 项
- C 性能：6 项
- D 测试覆盖：8 项
- E 文档/UI 一致性：7 项 + 1 既有基线

非目标：resume / §8 POC / 动态超时 / 仅失败筛选 / 削弱 P-06 / L-11 APK 真机构建 / 提交 cookies.txt / 向 5555 推送 apk 安装 / 重新审核 v5.20-v5.24 已闭合 P0/P1 项 / v5.24 报告中已标记「可接受现状」或「N/A」的项。

## §2 结构化审核（根因分析）+ §3 分级

### A 正确性维度（3 项）

| ID | 文件:行 | 根因 | 分级 | 评估 |
|---|---|---|---|---|
| P2-CORR-1 | `internal/api/ai_plan_shutdown_test.go:323` | `_ = apiSrv` 是测试中为防 unused 编译错误加的冗余赋值，实际 `apiSrv` 在本测试不调 BeginShutdown，可改用 `_ = apiSrv` 注释明确或直接删除并改用 `_ = h`（h 已用于 srv） | 快速修复 | < 5 行 |
| P2-CORR-2 | `scripts/verify_no_test_helpers_in_prod.sh:27` | `mktemp -t videoeditor_prod_XXXXXX` 在 macOS 上 `-t` 语义为「模板前缀」可能创建文件而非目录，Linux 上为「完整路径模板」；改为 `mktemp -d` 更兼容 | 快速修复 | < 5 行 |
| P2-CORR-3 | 测试文件 teardown | 测试清理顺序契约（先删数据再删表）未在注释中说明，新增测试可能误反顺序 | 仅注释 | < 5 行 |

### B 安全维度（4 项）

| ID | 文件:行 | 根因 | 分级 | 评估 |
|---|---|---|---|---|
| P2-SEC-3 | `internal/api/api.go:6045` | marshal 失败路径 `"marshal plan output: "+merr.Error()` 的 merr 未截断，若 merr 含 4MB 响应体会撑爆 DB last_error 字段；与 panic/LLM 错误路径截断逻辑不一致 | 快速修复 + 测试 | < 10 行 + 配套测试 P2-TC-COV-12 |
| P2-SAFE-3 | `scripts/verify_no_test_helpers_in_prod.sh` + CI | 项目无 `.github/workflows/`，CI 集成需先评估是否有 CI 配置 | 评估跳过 | N/A |
| P2-SHELL-1 | `scripts/verify_no_test_helpers_in_prod.sh:27-28` | `mktemp -t` 兼容性（与 P2-CORR-2 合并）+ `trap ... EXIT` 仅覆盖正常退出，未覆盖 INT/TERM/HUP 信号，Ctrl+C 时临时文件残留 | 快速修复 | < 10 行，与 P2-CORR-2 合并 |
| P2-LOG-1 | `internal/api/api.go:5997-5998, 6024-6025, 6046, 6050-6051` | 4 处 `UpdateAIPlanResult` 失败路径的 uerr 日志未截断，若 uerr 含 4MB 响应体会撑爆日志文件 | 快速修复 + 测试 | < 10 行 + 配套测试 P2-TC-COV-11 |

### C 性能维度（6 项）

| ID | 文件:行 | 根因 | 分级 | 评估 |
|---|---|---|---|---|
| PERF-P2-1 | `web/src/EditorPage.tsx` | 轮询超时 deadline=3s（`ai_plan_async_test.go:764`），原描述「30x 冗余」需核实；实际 EditorPage.tsx 轮询逻辑应检查是否有冗余 setTimeout | 快速修复 + 评估 | < 10 行 |
| PERF-P2-2 | `internal/api/ai_plan_cleanup_test.go` | 边界测试每个用例独立 `store.Open(":memory:")`，可共享 DB 实例减少开销 | 测试重构（中等） | 评估后决定 |
| PERF-P2-3 | `web/vite.config.ts` | vitest 108.11s 是否回退并行；v5.24 benchmark 已确认 singleFork 牺牲速度换稳定性，回退需先修复 EditorPage.test.tsx:302 flaky 根因 | 评估跳过 | 保持现状 |
| PERF-P2-4 | `docs/perf/vitest-singlefork-benchmark.md §2.3` | 时间分解合计 101.41s vs 总耗时 108.11s 差 6.7s，缺 environment 行说明 | 快速修复 | < 5 行文档 |
| PERF-P2-5 | `scripts/verify_no_test_helpers_in_prod.sh` | 验证脚本执行开销量化；go build + go tool nm 通常 < 10s | benchmark | 评估 |
| PERF-P2-6 | `internal/api/api.go:5978` | `fmt.Sprintf("internal panic: %v", r)` 的 r 已截断，但 Sprintf 本身会复制；改用 strings.Builder 或手动截断 | 快速修复 | < 10 行 |

### D 测试覆盖维度（8 项）

| ID | 文件 | 测试名 | 覆盖点 | 分级 |
|---|---|---|---|---|
| P2-TC-COV-11 | `internal/api/ai_plan_async_test.go` | TestPanicPathLastErrorTruncationBranch | P2-SEC-1 截断分支独立测试（panic 路径 last_error ≤ 500 字符） | 新增测试 |
| P2-TC-COV-12 | `internal/api/ai_plan_async_test.go` | TestMarshalFailureLastErrorTruncation | P2-SEC-3 marshal 失败路径 merr 截断测试 | 新增测试（与 P2-SEC-3 合并） |
| P2-TC-COV-13 | `web/src/EditorPage.test.tsx` | 时序依赖 flaky 风险测试 | 验证轮询超时测试不依赖真实时间 | 新增/改造测试 |
| P2-TC-COV-14 | `docs/review-v5.25-report.md` | 跨版本闭环验证 | 验证 v5.20-v5.24 所有 P0/P1 修复测试存在且通过 | 文档验证 |
| P2-TC-COV-15 | `internal/api/ai_plan_cleanup_test.go` | TestCleanupOldAIPlansMaxIterationsBoundary | maxIterations=100 边界值测试（99/100/101 三个用例） | 新增测试 |
| P2-TC-COV-16 | `internal/api/ai_plan_shutdown_test.go` | TestShutdownCtxCheckAllFourPaths | 验证 4 处 shutdownCtx 检查路径一致性 | 新增测试 |
| P2-TC-COV-17 | `internal/api/ai_plan_cleanup_test.go` | TestSeedFailedAIPlansForTestBoundary999 | 999/10000 边界遗漏补全 | 新增测试 |
| P2-TC-COV-18 | `scripts/verify_no_test_helpers_in_prod.sh` | 脚本自身测试 | 验证脚本在删除 //go:build test 后正确 exit 1 | 新增测试脚本 |

### E 文档/UI 一致性维度（7+1 项）

| ID | 文件:行 | 任务 | 分级 |
|---|---|---|---|
| P2-DOC-1 | `internal/api/ai_plan_shutdown_test.go:280` | 注释行号引用修正：`api.go:6029-6034` → `api.go:6036-6048` | < 5 行 |
| P2-DOC-2 | `internal/api/ai_plan_shutdown_test.go:371` | 注释行号引用修正：`api.go:6031` → `api.go:6045` | < 5 行 |
| P2-DOC-3 | `docs/perf/vitest-singlefork-benchmark.md §2.3` | 时间分解补充 environment 行（6.7s 差值来源） | < 5 行文档（与 PERF-P2-4 合并） |
| P2-DOC-4 | `docs/perf/abortcontroller-cpu-benchmark.md §3.4` | 既有基线-1 修复：v5.20 setTimeout 最坏 2s → 修正为实际值 | < 5 行文档 |
| P2-DOC-5 | `AGENTS.md V117 + CLAUDE.md V117` | 追加 v5.24 对抗审核就地修复描述（P2-SEC-1 / P2-CORR-2） | 文档增量（阶段 10） |
| P2-DOC-6 | `CHANGELOG.md [v5.24] 段` | 追加 v5.24 对抗审核就地修复描述 | 文档增量（阶段 10） |
| P2-DOC-7 | `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md L-06 行` | 补注 v5.24 变更（test:stress 脚本 + verify_no_test_helpers_in_prod.sh） | < 5 行文档 |
| 既有基线-1 | 同 P2-DOC-4 | 与 P2-DOC-4 合并修复 | — |

## §4 修复策略汇总

### 就地修复（本轮实施）

- A: P2-CORR-1 / P2-CORR-2 / P2-CORR-3
- B: P2-SEC-3 / P2-SHELL-1 / P2-LOG-1
- C: PERF-P2-1 / PERF-P2-4 / PERF-P2-6（PERF-P2-2 评估后决定，PERF-P2-3 评估跳过，PERF-P2-5 benchmark）
- D: P2-TC-COV-11~18 全部
- E: P2-DOC-1~7 + 既有基线-1 全部

### 评估跳过（N/A）

- P2-SAFE-3：项目无 CI 配置，脚本已集成到 AGENTS.md 测试命令块
- PERF-P2-3：v5.24 benchmark 已确认 singleFork 权衡合理，回退需先修复 flaky 根因

### Defer v5.26（无）

本轮 28 项全部处理。

## §5 实施顺序（TDD RED → GREEN → REFACTOR）

1. **RED 阶段**：先写失败测试
   - P2-TC-COV-11: TestPanicPathLastErrorTruncationBranch
   - P2-TC-COV-12: TestMarshalFailureLastErrorTruncation（合并 P2-SEC-3）
   - P2-TC-COV-15: TestCleanupOldAIPlansMaxIterationsBoundary
   - P2-TC-COV-16: TestShutdownCtxCheckAllFourPaths
   - P2-TC-COV-17: TestSeedFailedAIPlansForTestBoundary999

2. **GREEN 阶段**：实施修复使测试通过
   - B 安全：P2-SEC-3 merr 截断 → P2-LOG-1 uerr 截断 → P2-SHELL-1 shell 兼容性
   - A 正确性：P2-CORR-1 冗余清理 → P2-CORR-2 mktemp 兼容性 → P2-CORR-3 清理顺序注释
   - C 性能：PERF-P2-1 轮询合并 → PERF-P2-6 Sprintf 优化 → PERF-P2-4 文档补全
   - D 测试覆盖：P2-TC-COV-13/14/18 + 已在 RED 阶段完成的 11/12/15/16/17
   - E 文档：P2-DOC-1~7 + 既有基线-1

3. **REFACTOR 阶段**：抽取 `truncateForLog` helper 统一 4 处错误路径截断

---

**维护人**：codex-engineering-workflows code-review-bugfix
**创建时间**：2026-07-22
