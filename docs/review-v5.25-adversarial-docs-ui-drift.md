# v5.25 对抗审核报告 — 文档/UI 一致性维度

- **报告版本**：v1
- **审核时间**：2026-07-22
- **审核范围**：v5.25 本轮 P2-DOC-1~7 + 既有基线-1 收尾改动文件（`internal/api/ai_plan_shutdown_test.go` / `internal/api/api.go` / `docs/perf/vitest-singlefork-benchmark.md` / `docs/perf/abortcontroller-cpu-benchmark.md` / `AGENTS.md` / `CLAUDE.md` / `CHANGELOG.md` / `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`）+ 跨切片累积 drift 扫描（`internal/api/ai_plan_async_test.go` 行号引用）+ 阶段 10 文档同步完整性检查（`web/public/sw.js` / `web/src/pwa.test.ts` / `docs/superpowers/plans/README.md` / `CHANGELOG.md [v5.25]` / `AGENTS.md V118` / `CLAUDE.md V118`）
- **审核维度**：文档/UI 一致性（参照 `docs/superpowers/audit-checklist.md` §2.5 文档/UI 一致性 checklist）
- **审核方法**：逐文件对照注释/文案/行号/字符数/数学计算/命令同步/版本号同步；交叉验证文档间引用一致性；扫描跨切片累积行号引用漂移；与 `docs/review-v5.25-structured-analysis.md` 计划对照核实实施一致性
- **审核人**：codex-engineering-workflows code-review-bugfix 子代理（文档/UI 一致性维度）
- **结果汇总**：**0 P0 / 0 P1 / 2 P2 新发现**（v5.25 重构引入的跨切片行号引用漂移）+ 7 项 P2-DOC + 1 既有基线 全部就地修复验证通过 + 6 项阶段 10 待同步（不阻塞 tag）

---

## §1 审核范围

### 1.1 v5.25 文档/UI 一致性维度本轮改动清单

依据任务交接 + `docs/review-v5.25-structured-analysis.md` §3 E 维度登记，本轮 v5.25 文档/UI 一致性维度共 7 项 P2 + 1 既有基线（与 P2-DOC-4 合并）：

| ID | 文件 | 任务 | 来源 |
|----|------|------|------|
| P2-DOC-1 | `internal/api/ai_plan_shutdown_test.go:282` | 注释行号引用修正 `api.go:6029-6034` → `api.go:6042-6058` | v5.24 P2-DOC-5 |
| P2-DOC-2 | `internal/api/ai_plan_shutdown_test.go:378` | 注释行号引用修正 `api.go:6031` → `api.go:6053` | v5.24 P2-DOC-6 |
| P2-DOC-3 | `docs/perf/vitest-singlefork-benchmark.md §2.3` | 时间分解补充 environment 行（6.7s 差值来源） | v5.24 P2-DOC-7 / PERF-P2-4 |
| P2-DOC-4 | `docs/perf/abortcontroller-cpu-benchmark.md §3.4` | 「最坏 2s」→「最坏 ~2.2s」 | v5.24 既有基线-1 |
| P2-DOC-5 | `AGENTS.md` + `CLAUDE.md` V117 条目末尾 | 追加 v5.24 对抗审核就地修复无回归补注 | v5.25 新增 |
| P2-DOC-6 | `CHANGELOG.md [v5.24]` 段末尾 | 追加 v5.24 对抗审核就地修复无回归补注 | v5.25 新增 |
| P2-DOC-7 | `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` L-06 行 | 补注 v5.24 新增 test:stress + verify_no_test_helpers_in_prod.sh | v5.25 新增 |
| 既有基线-1 | 同 P2-DOC-4 | 与 P2-DOC-4 合并修复 | v5.23 遗留 |

### 1.2 v5.24 基线对照

- **基线报告**：`docs/review-v5.24-adversarial-docs-ui-drift.md`（0 P0 / 0 P1 / 7 P2 + 1 既有基线 defer v5.25+）
- **基线清单**：
  - P2-DOC-1 CHANGELOG 缺 [v5.24]（阶段 6 同步，v5.24 阶段 6 已闭环）
  - P2-DOC-2 AGENTS/CLAUDE 缺 V117（阶段 6 同步，v5.24 阶段 6 已闭环）
  - P2-DOC-3 路线图缺 V56（阶段 6 同步，v5.24 阶段 6 已闭环）
  - P2-DOC-4 PWA sw.js 未升级 v5.24（阶段 6 同步，v5.24 阶段 6 已闭环）
  - P2-DOC-5 ai_plan_shutdown_test.go:280 行号偏差 → v5.25 P2-DOC-1
  - P2-DOC-6 ai_plan_shutdown_test.go:371 行号错误 → v5.25 P2-DOC-2
  - P2-DOC-7 vitest-singlefork-benchmark.md §2.3 合计不一致 → v5.25 P2-DOC-3
  - 既有基线-1 abortcontroller-cpu-benchmark.md §3.4 软不一致 → v5.25 P2-DOC-4

### 1.3 v5.25 额外重构对行号的影响

v5.25 同时实施了其他维度的就地修复（P2-SEC-3 marshal merr 截断 / P2-LOG-1 uerr 日志截断 / PERF-P2-6 truncateForLog helper 抽取 / P2-CORR-1 apiSrv 冗余清理），这些改动在 `api.go` 行 5965-6064 区域引入了 `truncateForLog` 函数（行 5969-5974）+ 多处截断注释，使 `runAIPlanGeneration` 函数体行号整体下移约 6-8 行。本审核重点关注：(1) P2-DOC-1/2 注释行号是否正确反映 v5.25 重构后的实际行号；(2) 重构是否引入新的跨切片行号引用漂移。

---

## §2 审核方法

1. **基线确认**：读取 `docs/review-v5.24-report.md` §7.1 + `docs/review-v5.24-adversarial-docs-ui-drift.md` 全文，确认 28 项 P2 defer 清单 + 7 项 P2-DOC + 1 既有基线。
2. **逐项验证**：对 P2-DOC-1~7 + 既有基线-1，直接 Read 对应文件 + `internal/api/api.go` 实际行号，对照注释引用是否准确。
3. **数学核算**：对 P2-DOC-3 时间分解表手动核算 1.75+5.29+5.48+31.06+57.83 = 101.41s，再 +6.70 = 108.11s。
4. **跨章节一致性**：对 P2-DOC-4 验证 §3.4 与 §2.1/§2.3/§4.1 口径一致；扫描 `abortcontroller-cpu-benchmark.md` 残留「2s」引用。
5. **跨切片累积扫描**：grep `api\.go:[0-9]+` 全 `internal/api/*_test.go`，定位所有行号引用并逐一核实。
6. **文档同步完整性**：检查 `web/public/sw.js` / `web/src/pwa.test.ts` / `docs/superpowers/plans/README.md` / `CHANGELOG.md [v5.25]` / `AGENTS.md V118` / `CLAUDE.md V118` 是否已升级到 v5.25（预期未升级，阶段 10 任务）。
7. **计划一致性**：对照 `docs/review-v5.25-structured-analysis.md` §3 E 维度推荐行号 vs 实际实施行号，评估偏差合理性。

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

无。

### §3.2 P1 问题（tag 前必修，配套回归测试）

无。

### §3.3 P2 问题（快速修复或 defer v5.26）

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| P2-DOC-NEW-1 | P2 | 🟡 建议修复 | `internal/api/ai_plan_async_test.go:351` 注释 `api.go:5985-5986: if len(panicMsg) > 500` 行号 + 代码片段双重过时（v5.25 抽取 `truncateForLog` 后行号下移 + 条件结构改写） |
| P2-DOC-NEW-2 | P2 | 🟡 建议修复 | `internal/api/ai_plan_async_test.go:601` 注释 `api.go:5974-5980` 行号过时（v5.25 重构后 `runAIPlanGeneration` 起始行下移至 5986，marshal 失败分支在 6042-6058） |

**就地修复通过项（7 项 P2-DOC + 1 既有基线）**：详见 §4.1-§4.8。

**阶段 10 待同步项（6 项，不视为 P0/P1）**：详见 §4.9。

---

## §4 详细审核记录

### §4.1 P2-DOC-1 注释行号引用修正 — ✅ 通过

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_shutdown_test.go:282`
- **实施内容**：行 282 注释续行 `api.go:6029-6034` → `api.go:6042-6058`
- **实际验证**：
  - `ai_plan_shutdown_test.go:282` 当前注释：`// 验证 marshal 失败路径（api.go:6042-6058）在 shutdownCtx 未取消时正确写入 status='failed'。`
  - `ai_plan_shutdown_test.go:307` 补注：`// v5.25 P2-DOC-1: 修正注释行号引用 api.go:6029-6034 → api.go:6042-6058（v5.25 重构后行号变化）。`
  - 读取 `api.go` 行 6042-6058 实测：
    - 行 6042：`planBytes, merr := json.Marshal(output)`（marshal 调用起始）
    - 行 6043：`if merr != nil {`
    - 行 6044-6050：v5.24 P2-CORR-2 shutdownCtx 检查
    - 行 6051-6053：v5.25 P2-SEC-3 merr 截断 + marshalErrMsg 构造
    - 行 6054-6057：v5.25 P2-LOG-1 uerr 日志截断
    - 行 6058：`return`
  - ✅ 行 6042-6058 完整覆盖 marshal 失败路径整个 `if merr != nil { ... }` 块，注释行号引用**精确准确**。
- **与 v5.24 推荐（P2-DOC-5: 6036-6048）的差异**：
  - v5.24 doc 报告推荐 `api.go:6036-6048`（基于 v5.24 代码状态）。
  - v5.25 实施使用 `api.go:6042-6058`（基于 v5.25 重构后代码状态）。
  - 差异原因：v5.25 P2-SEC-3/P2-LOG-1/PERF-P2-6 重构引入 `truncateForLog` 函数（行 5969-5974，6 行新增）+ 多处截断注释，使 marshal 失败路径整体下移 6 行。
  - ✅ 实施行号比 v5.24 推荐更准确（反映 v5.25 实际代码状态）。
- **结论**：✅ 通过。

### §4.2 P2-DOC-2 注释行号引用修正 — ✅ 通过（实施比任务描述更准确）

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_shutdown_test.go:378`
- **任务描述预期**：`api.go:6031` → `api.go:6045`
- **实际实施**：`api.go:6031` → `api.go:6053`
- **实际验证**：
  - `ai_plan_shutdown_test.go:378` 当前注释：`// 核心断言 2：last_error 应含 "marshal plan output" 前缀（与 api.go:6053 一致）`
  - `ai_plan_shutdown_test.go:379` 补注：`// v5.25 P2-DOC-2: 修正注释行号引用 api.go:6031 → api.go:6053（v5.25 重构后行号变化）。`
  - 读取 `api.go` 行 6053 实测：`marshalErrMsg := truncateForLog("marshal plan output: "+merr.Error(), 500)` —— **正是 "marshal plan output: " 前缀构造位置**。
  - ✅ 行 6053 精确指向 "marshal plan output: " 前缀的构造行，注释行号引用**精确准确**。
- **与任务描述预期（6045）的差异**：
  - 任务描述摘要列出 `api.go:6045`（基于 v5.24 doc 报告 P2-DOC-6 推荐 + v5.24 代码状态）。
  - 实际实施使用 `api.go:6053`（基于 v5.25 重构后代码状态）。
  - 差异原因：
    - v5.24 推荐指向 `UpdateAIPlanResult` 调用行（v5.24 时位于 6045）。
    - v5.25 P2-SEC-3 重构将原 `UpdateAIPlanResult(planID, "", "failed", "marshal plan output: "+merr.Error())` 拆为两行：行 6053 `marshalErrMsg := truncateForLog("marshal plan output: "+merr.Error(), 500)` + 行 6055 `UpdateAIPlanResult(planID, "", "failed", marshalErrMsg)`。
    - 实施选择指向行 6053（前缀构造位置），比 v5.24 推荐的 `UpdateAIPlanResult` 调用行（6055）更精确——因为测试断言的是 `last_error` 字段内容（前缀），而非 `UpdateAIPlanResult` 调用本身。
  - ✅ 实施行号比任务描述预期更准确（指向前缀构造源头而非调用行）。
- **观察**：任务描述「v5.25 修改的文件清单」中 P2-DOC-2 摘要 `api.go:6045` 与实际实施 `api.go:6053` 不一致，原因是任务描述基于 v5.24 代码状态编写，未反映 v5.25 重构后的行号变化。本审核不视为实施缺陷——实施更准确。
- **结论**：✅ 通过。

### §4.3 P2-DOC-3 vitest-singlefork-benchmark.md §2.3 补注 — ✅ 通过

- **代码位置**：`e:\Qin\ai\new_docket_cut\docs\perf\vitest-singlefork-benchmark.md:42-51`
- **实施内容**：§2.3 时间分解表追加「分项合计」+「未归类」两行
- **实际验证**：
  - 行 49：`| **分项合计** | **101.41s** | **93.8%** | 上述 5 项之和 |`
  - 行 50：`| **未归类** | **6.70s** | **6.2%** | v5.25 P2-DOC-3 补注：Vitest reporter 开销（dot 输出 + 结果汇总）+ 进程调度 + GC + 微任务队列 flush，非单一阶段可归因 |`
  - 行 51：`| **总计** | **108.11s** | 100% | — |`
- **数学核算**：
  - 5 项分项：1.75 + 5.29 + 5.48 + 31.06 + 57.83 = **101.41s** ✅
  - 未归类：108.11 - 101.41 = **6.70s** ✅
  - 百分比：101.41 / 108.11 = 93.80% ✅；6.70 / 108.11 = 6.20% ✅
  - 总计：101.41 + 6.70 = **108.11s** ✅ 与 §2.2 `Duration 108.11s` 完全对齐
- **6.7s 差额归因合理性评估**：
  - 补注归因「Vitest reporter 开销（dot 输出 + 结果汇总）+ 进程调度 + GC + 微任务队列 flush」合理。
  - Vitest `Duration` 是墙钟时间（wall-clock），包含所有未在 `transform/setup/import/tests/environment` 5 项中分解的开销。
  - 6.2% 未归类比例合理（< 10%），与 Vitest 单 fork 串行模式特性一致。
- **结论**：✅ 通过。

### §4.4 P2-DOC-4 abortcontroller-cpu-benchmark.md §3.4 修正 — ✅ 通过

- **代码位置**：`e:\Qin\ai\new_docket_cut\docs\perf\abortcontroller-cpu-benchmark.md:112`
- **实施内容**：§3.4「最坏 2s」→「最坏 ~2.2s（2000ms setTimeout + 50-200ms fetch 回调）」
- **实际验证**：
  - 行 112 当前内容：`- **定性结论明确**：v5.21 AbortController 在 unmount 后立即清理，v5.20 setTimeout 最坏 ~2.2s（2000ms setTimeout + 50-200ms fetch 回调）后才清理（v5.25 P2-DOC-4 / 既有基线-1 修正：原「最坏 2s」与 §2.1/§4.1 的 ~2.2s 口径不一致）`
- **跨章节口径一致性**：
  - §2.1（行 49）：`v5.20 最坏情况总开销：unmount 后 2s 内事件队列占用 + 可能的 fetch 回调处理（~50-200ms 内 ~0.1% CPU）`
  - §2.3（行 66）：`unmount 到完全清理时间 | 最长 2000ms + 50-200ms fetch 回调（≈ 2200ms）`
  - §3.4（行 112，本次修正）：`最坏 ~2.2s（2000ms setTimeout + 50-200ms fetch 回调）`
  - §4.1（行 122）：`将 unmount 后的清理时间从「最长 ~2.2s（2000ms setTimeout + 50-200ms fetch 回调）」缩短到「< 3ms」`
  - ✅ §3.4 现已与 §2.3 + §4.1 口径完全一致（~2.2s = 2000ms + 50-200ms fetch 回调）。
- **残留「2s」引用扫描**：
  - 行 22：`最长 2s 后才触发 r() 让 await 返回` —— 指 setTimeout 自身等待时长（2000ms = 2s），不含 fetch 回调，**口径准确**（非「总清理时间」）。
  - 行 70：`2s 后 GC 可回收` —— 指 setTimeout 触发后 GC 可开始回收闭包，**口径准确**（非「总清理时间」）。
  - ✅ 这两处「2s」是 setTimeout 自身时长（不含 fetch 回调），与 §3.4「最坏 ~2.2s」（含 fetch 回调）不冲突，无需修改。
- **既有基线-1 合并验证**：既有基线-1 与 P2-DOC-4 合并修复，§3.4 已与 §2.3 + §4.1 口径对齐。✅ 既有基线-1 闭环。
- **结论**：✅ 通过。

### §4.5 P2-DOC-5 AGENTS.md + CLAUDE.md V117 补注 — ✅ 通过

- **代码位置**：
  - `e:\Qin\ai\new_docket_cut\AGENTS.md:96`（V117 条目末尾）
  - `e:\Qin\ai\new_docket_cut\CLAUDE.md:112`（V117 条目末尾）
- **实施内容**：V117 条目末尾追加「**v5.25 P2-DOC-5 补注**：v5.24 对抗审核就地修复 P2-SEC-1（panic 路径日志截断）/ P2-CORR-2（marshal 失败路径 shutdownCtx 检查）经 5 维度审核确认无回归（0 P0 / 0 P1），相关测试 TestPanicPathLastErrorTruncationBranch / TestMarshalFailureWritesFailedStatus 全绿。」
- **实际验证**：
  - AGENTS.md:96 V117 条目末尾：`**v5.25 P2-DOC-5 补注**：v5.24 对抗审核就地修复 P2-SEC-1（panic 路径日志截断）/ P2-CORR-2（marshal 失败路径 shutdownCtx 检查）经 5 维度审核确认无回归（0 P0 / 0 P1），相关测试 TestPanicPathLastErrorTruncationBranch / TestMarshalFailureWritesFailedStatus 全绿。` ✅
  - CLAUDE.md:112 V117 条目末尾：与 AGENTS.md 内容完全一致 ✅
  - ✅ 两文件同步、内容准确。
- **补注内容准确性**：
  - 「P2-SEC-1（panic 路径日志截断）」—— 对应 v5.24 GREEN 阶段修复（v5.23 defer 项），与 v5.24 主报告 §2.1 描述一致 ✅
  - 「P2-CORR-2（marshal 失败路径 shutdownCtx 检查）」—— 对应 v5.24 GREEN 阶段修复（v5.23 defer 项），与 v5.24 主报告 §2.1 描述一致 ✅
  - 「经 5 维度审核确认无回归（0 P0 / 0 P1）」—— 对应 v5.24 主报告 §3.2「本轮 5 维度对抗审核 0 P0 / 0 P1」✅
  - 「相关测试 TestPanicPathLastErrorTruncationBranch / TestMarshalFailureWritesFailedStatus 全绿」—— 实测：
    - `TestPanicPathLastErrorTruncationBranch` 在 `ai_plan_async_test.go:831` 定义（v5.25 P2-TC-COV-11 新增）✅
    - `TestMarshalFailureWritesFailedStatus` 在 `ai_plan_shutdown_test.go:308` 定义（v5.24 P2-CORR-2 新增）✅
  - ✅ 补注内容全部准确。
- **措辞口径评估**：
  - 补注措辞「v5.24 对抗审核就地修复 P2-SEC-1 / P2-CORR-2 经 5 维度审核确认无回归」存在轻微歧义：严格说 P2-SEC-1 / P2-CORR-2 是 v5.24 GREEN 阶段修复（在 v5.24 阶段 3 对抗审核之前），而非「对抗审核就地修复」。但补注可读为「v5.24 [GREEN 阶段就地修复的] P2-SEC-1 / P2-CORR-2 [经 v5.24] 对抗审核 [确认] 无回归」，结合上下文（V117 条目已详述阶段 2 GREEN 14 项修复）含义清晰，不构成实质性问题。
- **V118 条目缺失评估**：
  - AGENTS.md / CLAUDE.md 当前最新条目为 V117（v5.24），无 V118（v5.25）条目。
  - v5.25 实施了 28 项 P2 defer 收尾 + 跨维度重构（P2-SEC-3 / P2-LOG-1 / PERF-P2-6 / P2-CORR-1/2/3 / P2-TC-COV-11~18），按 V111 起每次发版双文件同步的惯例，应新增 V118 条目记录 v5.25 改动。
  - **当前缺失 V118 条目属阶段 10 文档同步待办**（详见 §4.9），不阻塞本轮对抗审核 tag。
- **结论**：✅ 通过（V118 条目缺失登记为阶段 10 待同步，详见 §4.9）。

### §4.6 P2-DOC-6 CHANGELOG.md [v5.24] 段补注 — ✅ 通过

- **代码位置**：`e:\Qin\ai\new_docket_cut\CHANGELOG.md:62`
- **实施内容**：[v5.24] 段末尾追加「**v5.25 P2-DOC-6 补注**：v5.24 对抗审核就地修复 P2-SEC-1（panic 路径日志截断）/ P2-CORR-2（marshal 失败路径 shutdownCtx 检查）经 5 维度审核确认无回归（0 P0 / 0 P1），相关测试 TestPanicPathLastErrorTruncationBranch / TestMarshalFailureWritesFailedStatus 全绿。」
- **实际验证**：
  - 行 62 当前内容：`**v5.25 P2-DOC-6 补注**：v5.24 对抗审核就地修复 P2-SEC-1（panic 路径日志截断）/ P2-CORR-2（marshal 失败路径 shutdownCtx 检查）经 5 维度审核确认无回归（0 P0 / 0 P1），相关测试 TestPanicPathLastErrorTruncationBranch / TestMarshalFailureWritesFailedStatus 全绿。`
  - 位置：在 [v5.24] 段的「非目标」段（行 60）之后、`## [v5.23]` 段（行 64）之前 ✅
  - 内容与 AGENTS.md / CLAUDE.md V117 末尾的 P2-DOC-5 补注完全一致 ✅
- **补注位置评估**：
  - 任务交接提出「评估是否应该在 [v5.25] 段（新增）而非 [v5.24] 段补注」。
  - 补注内容是「v5.24 对抗审核就地修复...经 5 维度审核确认无回归」——是对 v5.24 修复的事后确认，归入 [v5.24] 段末尾合理（Keep a Changelog 惯例允许在历史段追加「事后确认」注脚）。
  - 若归入 [v5.25] 段，反而割裂「v5.24 修复 → v5.24 对抗审核确认」的因果链。
  - ✅ 补注位置合理。
- **措辞口径**：与 §4.5 P2-DOC-5 相同的轻微歧义，不构成实质性问题。
- **[v5.25] 段缺失评估**：
  - CHANGELOG.md 当前最新段为 `## [v5.24] - 2026-07-21`（行 10），无 `## [v5.25]` 段。
  - v5.25 实施了 28 项 P2 defer 收尾，按 Keep a Changelog 惯例应新增 `## [v5.25]` 段。
  - **当前缺失 [v5.25] 段属阶段 10 文档同步待办**（详见 §4.9），不阻塞本轮对抗审核 tag。
- **结论**：✅ 通过（[v5.25] 段缺失登记为阶段 10 待同步，详见 §4.9）。

### §4.7 P2-DOC-7 specs L-06 注脚补注 — ✅ 通过

- **代码位置**：`e:\Qin\ai\new_docket_cut\docs\superpowers\specs\2026-06-01-mobile-video-editor-requirements.md:272`
- **实施内容**：L-06 行描述末尾补注「v5.24 新增 test:stress 脚本（vitest --repeat 10）+ verify_no_test_helpers_in_prod.sh 生产二进制验证」
- **实际验证**：
  - 行 272 L-06 行当前内容：`| L-06 | AI 操作前策略计划 | 导入后生成 JSON 计划，时间线彩色标记，用户确认后才应用。v5.20 起改为异步任务化：POST 立即返回 202+generating，前端轮询至 pending/failed，失败可重试；v5.21 新增轻量 status 端点 + ai_plans 表定期清理；v5.24 新增 test:stress 脚本（vitest --repeat 10）+ verify_no_test_helpers_in_prod.sh 生产二进制验证 | ✅ 已实现（V20） |`
- **补注内容准确性**：
  - 「v5.24 新增 test:stress 脚本（vitest --repeat 10）」—— 对应 v5.24 P2-TC-COV-8，`web/package.json` 新增 `"test:stress": "vitest run --repeat 10 src/EditorPage.test.tsx"` ✅
    - 补注简写为「vitest --repeat 10」，省略 `run` 子命令 + 文件路径，作为 spec 注脚简写可接受 ✅
  - 「verify_no_test_helpers_in_prod.sh 生产二进制验证」—— 对应 v5.24 P2-TC-COV-3，`scripts/verify_no_test_helpers_in_prod.sh` 新建（go build → go tool nm 扫描 → 符号检查）✅
- **补注位置评估**：
  - 补注位于 L-06 行描述列末尾，紧接 `✅ 已实现（V20）` 状态列之前。
  - 与既有 v5.20 / v5.21 注脚格式一致（按版本递增追加），位置合理 ✅
- **结论**：✅ 通过。

### §4.8 既有基线-1（与 P2-DOC-4 合并）— ✅ 通过

- **代码位置**：`e:\Qin\ai\new_docket_cut\docs\perf\abortcontroller-cpu-benchmark.md:112`
- **合并状态**：既有基线-1 与 P2-DOC-4 合并修复，§3.4「最坏 2s」→「最坏 ~2.2s」一并修订。
- **验证**：详见 §4.4。
- **其他基线问题扫描**：
  - 扫描 `abortcontroller-cpu-benchmark.md` 全文「最坏 2s」「最长 2s」「~666x」「666x」残留：仅行 22 + 行 70 残留「2s」，均指 setTimeout 自身时长（2000ms），口径准确，非「总清理时间」，无需修改。
  - 无其他基线问题 ✅
- **结论**：✅ 既有基线-1 闭环。

### §4.9 文档同步完整性（阶段 10 待同步清单）— 🟡 不视为 P0/P1

依据任务交接 §9，以下文档同步属于阶段 10 任务，尚未执行。本审核仅标注「待阶段 10 同步」，不视为 P0/P1。

| # | 文件 | 预期状态 | 当前状态 | 待同步动作 |
|---|------|---------|---------|-----------|
| 1 | `CHANGELOG.md` | 新增 `## [v5.25] - 2026-07-22` 段 | ❌ 缺失（最新段为 `## [v5.24] - 2026-07-21`） | 阶段 10 在 `## [v5.24]` 段前追加 `## [v5.25]` 段，列入 28 项 P2 defer 收尾 + 跨维度重构（P2-SEC-3 / P2-LOG-1 / PERF-P2-6 / P2-CORR-1/2/3 / P2-TC-COV-11~18）+ 5 份分维度对抗审核报告 |
| 2 | `AGENTS.md` | 新增 V118 条目 | ❌ 缺失（最新条目为 V117 v5.24） | 阶段 10 在 V117 条目前追加 V118 条目，内容引用 v5.25 改动清单 |
| 3 | `CLAUDE.md` | 新增 V118 条目 | ❌ 缺失（最新条目为 V117 v5.24） | 阶段 10 与 AGENTS.md 同步追加 V118 条目 |
| 4 | `docs/superpowers/plans/README.md` | 新增 V57 v5.25 路线图条目 | ❌ 缺失（最新条目为 V56 v5.24） | 阶段 10 追加 V57 条目 |
| 5 | `web/public/sw.js` | `CACHE_NAME = 'v5.25-pwa-20260722'` | ❌ 仍为 `'v5.24-pwa-20260721'`（行 14） | 阶段 10 升级 `CACHE_NAME` + 注释段（行 11）版本号 |
| 6 | `web/src/pwa.test.ts` | `allowedPrefixes` 追加 `"v5.25-pwa-"` | ❌ 未追加（行 108 首位仍为 `"v5.24-pwa-"`） | 阶段 10 在 `allowedPrefixes` 数组首位追加 `"v5.25-pwa-"` |

**风险评估**：

- v5.25 后端改动（api.go truncateForLog 抽取 + merr/uerr 截断 + marshal 失败路径防御性深度）对应前端调用语义未变（status 字段 / last_error 字段语义未变），PWA 未升级的理论影响为零。
- 但 v5.25 若发布 tag，Service Worker 不会触发 activate 清理旧 v5.24 缓存，旧 SW 缓存的 JS 可能与新版后端不兼容（虽然 v5.25 后端 API 兼容性未变，理论影响为零）。
- **建议**：阶段 10 同步 PWA + CHANGELOG + AGENTS/CLAUDE + 路线图后再发布 v5.25 tag。

**结论**：🟡 6 项阶段 10 待同步，不阻塞本轮对抗审核，但发布 tag 前必须完成。

### §4.10 跨切片累积系统性文档 drift — ⚠️ 发现 2 项新 P2

#### §4.10.1 v5.25 重构对其他测试文件行号引用的影响

v5.25 同时实施了其他维度的就地修复（P2-SEC-3 / P2-LOG-1 / PERF-P2-6），在 `api.go` 行 5965-6064 区域引入 `truncateForLog` 函数（行 5969-5974，6 行新增）+ 多处截断注释（行 5967-5968 / 5983-5985 / 5990 / 6004 / 6029 / 6051-6052 / 6054 / 6060），使 `runAIPlanGeneration` 函数体（行 5986 起）整体下移约 11 行。

本审核扫描 `internal/api/*_test.go` 全部 `api.go:[0-9]+` 引用，发现以下 2 处行号引用过时（非本轮 P2-DOC-1/2 修正目标，但被 v5.25 重构连带影响）：

#### §4.10.2 P2-DOC-NEW-1（P2）— ai_plan_async_test.go:351 行号 + 代码片段双重过时

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_async_test.go:351`
- **事实**：
  - 行 351 当前注释：`// 截断逻辑在 api.go:5985-5986: if len(panicMsg) > 500（严格大于）。`
  - 实际 `api.go` 行 5985-5986：
    - 行 5985：`// panic 路径 r 仅 Sprintf 一次复用（原两次 Sprintf 产生 4MB 二次复制）。`
    - 行 5986：`func (s *server) runAIPlanGeneration(projectID int64, planID int64, planInput llm.PlanInput) {`
  - 行 5985-5986 是注释 + 函数签名，**非截断逻辑**。
  - 实际截断逻辑已抽取至 `truncateForLog` 函数（行 5969-5974）：`if len(s) <= maxLen { return s } return s[:maxLen] + "...(truncated)"`
  - 注释中 `if len(panicMsg) > 500` 代码片段亦过时——v5.25 PERF-P2-6 抽取 `truncateForLog` 后，条件结构改为 `if len(s) <= maxLen`（早返回）+ `return s[:maxLen] + "...(truncated)"`，且变量名从 `panicMsg` 改为 `s`（helper 参数）。
- **双重过时**：
  1. 行号引用 `5985-5986` 过时（指向注释 + 函数签名，非截断逻辑）
  2. 代码片段 `if len(panicMsg) > 500` 过时（实际为 `if len(s) <= maxLen`，条件结构 + 变量名均改变）
- **影响**：
  - 开发者按行号查找截断逻辑时被误导到 v5.25 重构注释段，造成短暂困惑。
  - 不影响测试逻辑正确性（测试 `TestPanicPathLastErrorTruncationBoundary500` 本身仍通过），仅注释引用瑕疵。
- **修复建议**：
  - 选项 A（精确）：行 351 改为 `// 截断逻辑在 api.go:5969-5974 truncateForLog 函数：if len(s) <= maxLen { return s } return s[:maxLen] + "...(truncated)"。`
  - 选项 B（简洁）：行 351 改为 `// 截断逻辑在 api.go:truncateForLog 函数（v5.25 PERF-P2-6 抽取，行 5969-5974）。`
- **验证方法**：`grep -n "api.go:5985" internal/api/ai_plan_async_test.go` 不再命中。

#### §4.10.3 P2-DOC-NEW-2（P2）— ai_plan_async_test.go:601 行号过时

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_async_test.go:601`
- **事实**：
  - 行 601 当前注释：`// 验证 runAIPlanGeneration (api.go:5974-5980) 的 marshal 失败分支：`
  - 实际 `api.go` 行 5974-5980：
    - 行 5974：`}`（truncateForLog 函数闭合）
    - 行 5975：空行
    - 行 5976-5980：`runAIPlanGeneration` 函数文档注释（`// 后台 goroutine：调用 LLM...` / `// 成功 → status='pending'...` / `// 失败 → status='failed'...` / `// 90s 超时...` / `// v5.20 对抗审核 CORR-1/SEC-1/PERF-6/TC-1/DRIFT-1 修复...`）
  - 行 5974-5980 是函数闭合 + 文档注释，**非 marshal 失败分支**。
  - 实际 `runAIPlanGeneration` 函数体起始于行 5986（`func (s *server) runAIPlanGeneration(...)`），marshal 失败分支在行 6042-6058（`planBytes, merr := json.Marshal(output)` 至 `return`）。
- **影响**：
  - 开发者按行号查找 marshal 失败分支时被误导到 `truncateForLog` 函数闭合 + `runAIPlanGeneration` 文档注释段，造成短暂困惑。
  - 不影响测试逻辑正确性（测试 `TestGenerateAIPlanMarshalFailure` 本身仍通过），仅注释行号引用瑕疵。
- **修复建议**：
  - 选项 A（指向函数起始）：行 601 改为 `// 验证 runAIPlanGeneration (api.go:5986 起) 的 marshal 失败分支：`
  - 选项 B（指向 marshal 失败分支）：行 601 改为 `// 验证 runAIPlanGeneration 的 marshal 失败分支 (api.go:6042-6058)：`
- **验证方法**：`grep -n "api.go:5974-5980" internal/api/ai_plan_async_test.go` 不再命中。

#### §4.10.4 跨切片 drift 根因分析

- **根因**：v5.25 P2-SEC-3 / P2-LOG-1 / PERF-P2-6 重构在 `api.go` 行 5965-5985 区域新增 `truncateForLog` 函数 + 多处截断注释（共约 20 行新增），导致 `runAIPlanGeneration` 函数体行号整体下移约 11 行。
- **影响范围**：所有引用 `api.go` 行 5965-6064 区域行号的测试注释均受影响。本轮 P2-DOC-1/2 仅修正了 `ai_plan_shutdown_test.go` 的 2 处引用，未扫描 `ai_plan_async_test.go` 的同类引用，导致 2 处行号引用过时。
- **修复策略**：建议 v5.25 阶段 10 一并修复 P2-DOC-NEW-1/2（< 5 行/项注释修正），或 defer v5.26。
- **历史归因**：P2-DOC-NEW-1 的行号引用 `5985-5986` + 代码片段 `if len(panicMsg) > 500` 疑似 v5.23 P2-TC-22-1 新增时基于 v5.23 代码状态编写，v5.24 P2-SEC-1 + v5.25 PERF-P2-6 重构后未同步更新。本审核不重新审核 v5.20-v5.24 已闭合 P0/P1 项，仅标注当前状态。

#### §4.10.5 docs/review-v5.25-structured-analysis.md 与最终实施一致性

- **结构化分析 §3 E 维度推荐**：
  - P2-DOC-1 推荐 `api.go:6036-6048`
  - P2-DOC-2 推荐 `api.go:6045`
- **实际实施**：
  - P2-DOC-1 实施 `api.go:6042-6058`
  - P2-DOC-2 实施 `api.go:6053`
- **差异原因**：结构化分析基于 v5.24 代码状态编写推荐行号，未反映 v5.25 P2-SEC-3/P2-LOG-1/PERF-P2-6 重构后的行号变化。
- **评估**：实施行号比结构化分析推荐更准确（反映 v5.25 实际代码状态）。结构化分析作为「计划文档」未在实施后回填更新行号，属可接受的计划-实施偏差，不构成 drift。
- **结论**：✅ 结构化分析与最终实施在方向上一致，行号偏差源于 v5.25 重构，实施更准确。

#### §4.10.6 本轮新增注释是否引入新 drift

- 扫描 `ai_plan_shutdown_test.go` 行 305-307 + 行 378-379 新增的 P2-DOC-1/2 补注注释：
  - 行 307：`// v5.25 P2-DOC-1: 修正注释行号引用 api.go:6029-6034 → api.go:6042-6058（v5.25 重构后行号变化）。` ✅ 行号准确
  - 行 379：`// v5.25 P2-DOC-2: 修正注释行号引用 api.go:6031 → api.go:6053（v5.25 重构后行号变化）。` ✅ 行号准确
- 扫描 `api.go` 行 5965-6064 新增的 v5.25 注释：
  - 行 5967：`// v5.25 P2-SEC-3/P2-LOG-1/PERF-P2-6: 统一 4 处错误路径的截断逻辑...` ✅ 描述准确
  - 行 5983-5985：`// v5.25 P2-SEC-3/P2-LOG-1/PERF-P2-6: 统一用 truncateForLog 截断 merr/uerr/panicMsg...` ✅ 描述准确
  - 行 6004 / 6029 / 6051-6052 / 6054 / 6060：`// v5.25 P2-LOG-1: uerr 日志截断至 500 字符...` ✅ 描述准确
- ✅ 本轮新增注释未引入新 drift。

---

## §5 与 v5.24 基线对比

| 维度 | v5.24 基线 | v5.25 实测 | 变化 |
|------|-----------|-----------|------|
| P0 | 0 | 0 | 持平 |
| P1 | 0 | 0 | 持平 |
| P2（本维度登记） | 7 + 1 既有基线 | 2（新发现） | 7 + 1 既有基线 就地修复通过；新发现 2 项跨切片行号引用漂移 |
| 阶段 10 待同步 | 4 项（CHANGELOG [v5.24] / AGENTS-CLAUDE V117 / 路线图 V56 / PWA v5.24） | 6 项（CHANGELOG [v5.25] / AGENTS-CLAUDE V118 / 路线图 V57 / PWA v5.25 + 沿用 v5.24 已闭环的 4 项基线） | v5.24 阶段 6 已闭环 4 项；v5.25 阶段 10 待同步 6 项 |

### 5.1 v5.24 P2-DOC 闭环状态

| v5.24 P2-DOC ID | v5.25 对应 ID | 实施状态 | 验证结果 |
|----------------|--------------|---------|---------|
| v5.24 P2-DOC-1（CHANGELOG 缺 [v5.24]） | v5.24 阶段 6 已闭环 | ✅ `CHANGELOG.md:10` 已有 `## [v5.24]` 段 | 通过 |
| v5.24 P2-DOC-2（AGENTS/CLAUDE 缺 V117） | v5.24 阶段 6 已闭环 | ✅ `AGENTS.md:96` + `CLAUDE.md:112` 已有 V117 条目 | 通过 |
| v5.24 P2-DOC-3（路线图缺 V56） | v5.24 阶段 6 已闭环 | ✅ `docs/superpowers/plans/README.md` 已有 V56 条目 | 通过 |
| v5.24 P2-DOC-4（PWA 未升级 v5.24） | v5.24 阶段 6 已闭环 | ✅ `sw.js:14` `v5.24-pwa-20260721` + `pwa.test.ts:108` `v5.24-pwa-` | 通过 |
| v5.24 P2-DOC-5（ai_plan_shutdown_test.go:280 行号偏差） | v5.25 P2-DOC-1 | ✅ 行 282 `api.go:6042-6058` | 通过（§4.1） |
| v5.24 P2-DOC-6（ai_plan_shutdown_test.go:371 行号错误） | v5.25 P2-DOC-2 | ✅ 行 378 `api.go:6053` | 通过（§4.2） |
| v5.24 P2-DOC-7（vitest-singlefork-benchmark.md §2.3 合计不一致） | v5.25 P2-DOC-3 | ✅ 行 50 追加「未归类」行 | 通过（§4.3） |
| v5.24 既有基线-1（abortcontroller-cpu-benchmark.md §3.4 软不一致） | v5.25 P2-DOC-4 | ✅ 行 112 「最坏 ~2.2s」 | 通过（§4.4 + §4.8） |

### 5.2 v5.25 新发现 P2

| ID | 文件:行 | 描述 | 修复建议 |
|----|--------|------|---------|
| P2-DOC-NEW-1 | `ai_plan_async_test.go:351` | 行号 `5985-5986` + 代码片段 `if len(panicMsg) > 500` 双重过时 | 改为 `api.go:5969-5974 truncateForLog 函数` 或 `api.go:truncateForLog 函数（行 5969-5974）` |
| P2-DOC-NEW-2 | `ai_plan_async_test.go:601` | 行号 `5974-5980` 过时（指向函数闭合 + 文档注释，非 marshal 失败分支） | 改为 `api.go:5986 起` 或 `api.go:6042-6058（marshal 失败分支）` |

---

## §6 结论

### 6.1 总体评估

v5.25 文档/UI 一致性维度本轮 7 项 P2-DOC + 1 既有基线 全部就地修复验证通过：

- **P2-DOC-1** ✅ `ai_plan_shutdown_test.go:282` 行号 `6042-6058` 精确覆盖 marshal 失败路径整个 `if merr != nil { ... }` 块
- **P2-DOC-2** ✅ `ai_plan_shutdown_test.go:378` 行号 `6053` 精确指向 "marshal plan output: " 前缀构造位置（比任务描述预期的 `6045` 更准确——指向前缀构造源头而非 UpdateAIPlanResult 调用行）
- **P2-DOC-3** ✅ `vitest-singlefork-benchmark.md §2.3` 追加「未归类 6.70s / 6.2%」行，数学核算 101.41 + 6.70 = 108.11s 完全对齐
- **P2-DOC-4** ✅ `abortcontroller-cpu-benchmark.md §3.4` 「最坏 2s」→「最坏 ~2.2s（2000ms setTimeout + 50-200ms fetch 回调）」，与 §2.3 + §4.1 口径一致
- **P2-DOC-5** ✅ `AGENTS.md:96` + `CLAUDE.md:112` V117 条目末尾补注同步、内容准确
- **P2-DOC-6** ✅ `CHANGELOG.md:62` [v5.24] 段末尾补注位置合理、内容准确
- **P2-DOC-7** ✅ `specs:272` L-06 行补注内容准确、位置合理
- **既有基线-1** ✅ 与 P2-DOC-4 合并修复，§3.4 已与 §2.3 + §4.1 口径对齐

### 6.2 P0 / P1 / P2 计数

- **P0：0 项**（无阻塞发布问题）
- **P1：0 项**（无 tag 前必修问题）
- **P2：2 项新发现**（P2-DOC-NEW-1 `ai_plan_async_test.go:351` 行号 + 代码片段双重过时 / P2-DOC-NEW-2 `ai_plan_async_test.go:601` 行号过时）
- **就地修复通过：7 项 P2-DOC + 1 既有基线**（v5.24 defer 项全部闭环）
- **阶段 10 待同步：6 项**（不视为 P0/P1，发布 tag 前必须完成）

### 6.3 v5.25 tag 门槛

- **本轮 5 维度对抗审核 文档/UI 一致性维度 0 P0 / 0 P1**，不阻塞 v5.25 tag。
- **2 项新 P2**（P2-DOC-NEW-1/2）均为 < 5 行注释修正，建议 v5.25 阶段 10 一并修复或 defer v5.26。
- **6 项阶段 10 待同步**（CHANGELOG [v5.25] / AGENTS-CLAUDE V118 / 路线图 V57 / PWA v5.25）不阻塞对抗审核 tag，但发布 tag 前必须完成。

### 6.4 阶段 10 同步待办清单

1. `CHANGELOG.md` 追加 `## [v5.25] - 2026-07-22` 段
2. `AGENTS.md` 追加 V118 v5.25 修订历史条目
3. `CLAUDE.md` 追加 V118 v5.25 修订历史条目（与 AGENTS.md 同步）
4. `docs/superpowers/plans/README.md` 追加 V57 v5.25 路线图条目
5. `web/public/sw.js` `CACHE_NAME` 升级 `v5.24-pwa-20260721` → `v5.25-pwa-20260722`
6. `web/src/pwa.test.ts` `allowedPrefixes` 追加 `"v5.25-pwa-"`
7. （可选）`ai_plan_async_test.go:351` 修正 P2-DOC-NEW-1 行号 + 代码片段
8. （可选）`ai_plan_async_test.go:601` 修正 P2-DOC-NEW-2 行号

### 6.5 验证通过项汇总

| 审核项 | 验证结果 |
|--------|---------|
| P2-DOC-1 注释行号 `6042-6058` | ✅ 精确覆盖 marshal 失败路径 `if merr != nil { ... }` 块 |
| P2-DOC-2 注释行号 `6053` | ✅ 精确指向 "marshal plan output: " 前缀构造行（比任务描述 `6045` 更准确） |
| P2-DOC-3 数学核算 101.41 + 6.70 = 108.11s | ✅ 完全对齐 §2.2 Duration |
| P2-DOC-3 6.7s 差额归因 | ✅ reporter + 调度 + GC + 微任务 flush，合理 |
| P2-DOC-4 §3.4 与 §2.3/§4.1 口径一致 | ✅ 统一为 ~2.2s（2000ms + 50-200ms fetch 回调） |
| P2-DOC-4 残留「2s」引用（行 22 / 70） | ✅ 指 setTimeout 自身时长，口径准确，非「总清理时间」 |
| P2-DOC-5 AGENTS.md vs CLAUDE.md V117 补注同步 | ✅ 内容完全一致 |
| P2-DOC-5 补注内容（P2-SEC-1 / P2-CORR-2 / 测试名） | ✅ 与 v5.24 主报告 + 实际测试函数名一致 |
| P2-DOC-6 CHANGELOG.md [v5.24] 段补注位置 | ✅ 在非目标段后、[v5.23] 段前，位置合理 |
| P2-DOC-6 补注内容与 P2-DOC-5 一致 | ✅ 完全一致 |
| P2-DOC-7 L-06 补注内容（test:stress + verify_no_test_helpers） | ✅ 与 v5.24 实际新增脚本一致 |
| P2-DOC-7 L-06 补注位置 | ✅ 描述列末尾，与 v5.20/v5.21 注脚格式一致 |
| 既有基线-1 与 P2-DOC-4 合并 | ✅ §3.4 已与 §2.3 + §4.1 口径对齐 |
| 本轮新增 v5.25 注释未引入新 drift | ✅ 全部行号 + 描述准确 |
| 结构化分析与最终实施一致性 | ✅ 方向一致，行号偏差源于 v5.25 重构，实施更准确 |

### 6.6 不在审核范围

- **代码正确性 / 安全 / 性能 / 测试覆盖维度**：由其他 4 份分维度对抗审核报告覆盖。
- **v5.20-v5.24 已闭合 P0/P1 项**：不重新审核。
- **resume POC / 动态超时 / 历史「仅失败」筛选 / L-11 APK 真机构建**：v5.23 非目标延续。
- **阶段 10 文档同步执行**：本审核仅标注待同步清单，不执行同步。

---

**审核人**：codex-engineering-workflows code-review-bugfix 子代理（文档/UI 一致性维度）

**审核时间**：2026-07-22

**报告路径**：`e:\Qin\ai\new_docket_cut\docs\review-v5.25-adversarial-docs-ui-drift.md`

**问题计数**：**0 P0 / 0 P1 / 2 P2 新发现**（P2-DOC-NEW-1 / P2-DOC-NEW-2 跨切片行号引用漂移）+ 7 项 P2-DOC + 1 既有基线 全部就地修复通过 + 6 项阶段 10 待同步（不阻塞 tag）
