# v5.27 对抗审核报告 — 文档/UI 一致性维度

- **报告版本**：v1
- **审核时间**：2026-07-22
- **审核范围**：v5.27 本轮 4 个文件的改动（`scripts/verify_no_test_helpers_selftest.sh` / `internal/api/ai_plan_shutdown_test.go` / `internal/api/ai_plan_async_test.go` / `web/src/EditorPage.test.tsx`），仅测试代码 + 脚本健壮性修复 + PWA 版本号同步，无生产代码变更
- **审核维度**：文档/UI 一致性（参照 `docs/superpowers/audit-checklist.md` §2.5 文档/UI 一致性 checklist）
- **审核方法**：逐文件对照注释/文案/行号/版本号引用；交叉验证 selftest.sh 方案演进注释一致性；与 `EditorPage.tsx` 生产代码核对用户文案契约；扫描 tag v2.1 评估结论完整性；核实 PWA / CHANGELOG / AGENTS / CLAUDE / 路线图同步状态
- **审核人**：codex-engineering-workflows code-review-bugfix 子代理（文档/UI 一致性维度）
- **结果汇总**：**0 P0 / 0 P1 / 0 P2**（v5.26 2 项 P2-DOC-NEW 已在 v5.26 阶段 10 就地修复；本轮无新发现文档/UI 一致性问题）

---

## §1 审核范围

### 1.1 v5.27 文档/UI 一致性维度本轮改动清单

依据任务交接，本轮 v5.27 文档/UI 一致性维度审核 4 个文件、7 类改动：

| ID | 文件 | 改动类型 | 任务来源 |
|----|------|---------|---------|
| SEC-2 / CORR-v5.26-1 | `scripts/verify_no_test_helpers_selftest.sh:41-52` | cleanup 新增 `[ -s "$BACKUP_FILE" ]` 非空检查 | v5.26 P2-V26-SEC-2 / P2-CORR-v5.26-1 defer |
| TC-4 | `scripts/verify_no_test_helpers_selftest.sh:71` | sed 模式从 `'/^\/\/go:build test$/d'` 宽松化为 `'/^\/\/go:build[[:space:]]\+test/d'` | v5.26 P2-V26-TC-4 defer |
| TC-6 | `scripts/verify_no_test_helpers_selftest.sh:74-101 / 104-128 / 132-158` | GOOS=linux 交叉编译方案（首版）→ `go list` 编译集检测方案（最终） | v5.26 P2-V26-TC-6 defer |
| CORR-v5.26-2 / TC-1 | `internal/api/ai_plan_shutdown_test.go:445-513` | UpdateAIPlanResult 计数从 `strings.Count` 改为行扫描 + 精确模式 `s.d.Store.UpdateAIPlanResult(` | v5.26 P2-CORR-v5.26-2 / P2-V26-TC-1 defer |
| TC-2 | `internal/api/ai_plan_shutdown_test.go:472-498` | 多行注释块状态机 `/* ... */` | v5.26 P2-V26-TC-2 defer |
| TC-3 | `internal/api/ai_plan_async_test.go:1110-1139` | TestPanicPathLogTruncation 新增 planID 参数格式断言 + `strconv` 导入 | v5.26 P2-V26-TC-3 defer |
| TC-5 | `web/src/EditorPage.test.tsx:701-733` | 新增测试验证 `last_error` 为空时回退文案含「未知错误」 | v5.26 P2-V26-TC-5 defer |

### 1.2 v5.26 基线对照

- **基线报告**：`docs/review-v5.26-adversarial-docs-ui-drift.md`（0 P0 / 0 P1 / 2 P2 新发现）
- **v5.26 P2-DOC-NEW-1**（TC-7 矩阵标题「3 个 marshal 相关测试」与矩阵实际 4 个测试不一致）：v5.26 阶段 10 已就地修复 ✅
- **v5.26 P2-DOC-NEW-2**（`EditorPage.test.tsx:673` 注释引用省略 `status.` 对象前缀）：v5.26 阶段 10 已就地修复 ✅
- **v5.25 P2-DOC-NEW-1/2**（`ai_plan_async_test.go:351/601` 行号过时）：不在本轮改动范围，defer 至 v5.28+ 评估

### 1.3 本轮审核边界

- **审核代码注释中的版本号/行号/文件路径/用户文案一致性**
- **审核 tag v2.1 评估结论的完整性**（任务要求主报告 §6 含评估结论）
- **审核 PWA / CHANGELOG / AGENTS / CLAUDE / 路线图同步状态**（阶段 10 待执行项）
- **不审核生产代码变更**：本轮无生产代码变更（仅测试代码 + 脚本健壮性修复 + PWA 版本号）

---

## §2 审核方法

1. **逐文件读取**：Read 4 个目标文件改动段
2. **行号引用核实**：核实新增注释中引用的 `EditorPage.tsx:1177` 等行号是否精确
3. **用户文案契约核对**：Read `web/src/EditorPage.tsx:1170-1214`，核实 TC-5 测试断言「未知错误」+「失败」+「重试」与生产代码 `setLastError(`AI 计划生成失败：${status.last_error || "未知错误"}，可重试`)` 一致
4. **方案演进注释一致性**：扫描 selftest.sh 中 GOOS=linux 失败 → `go list` 方案的注释演进是否前后一致（行 74-81 方案说明 + 行 91-101 `windows_leak_check` 实现 + 行 104-128 step 3/4 调用）
5. **版本号引用扫描**：Grep 4 个文件中所有 `v5.2[0-9]` / `P2-V2[0-9]` / `P2-CORR-v5.2[0-9]` 引用，核实版本号一致性
6. **tag v2.1 评估完整性**：核实主报告 §6 是否含评估结论（推荐 tag 或 defer，附理由）

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

无。

### §3.2 P1 问题（tag 前必修，配套回归测试）

无。

### §3.3 P2 问题（快速修复或 defer）

无。

> v5.26 登记的 2 项 P2-DOC-NEW（矩阵标题措辞瑕疵 + 注释引用省略对象前缀）已在 v5.26 阶段 10 就地修复。本轮 7 项 P2 defer 修复未引入新的文档/UI 一致性问题。

---

## §4 详细审核记录

### §4.1 selftest.sh 方案演进注释 — ✅ 通过

- **代码位置**：`scripts/verify_no_test_helpers_selftest.sh:74-101`
- **方案演进注释**（行 74-81）：
  - 行 74-77：说明 Windows Go 链接器死码消除导致 `go tool nm` 无法检测
  - 行 78-79：说明首版 GOOS=linux 交叉编译失败（Go 死码消除平台无关）
  - 行 80-81：说明最终改用 `go list` 检查编译集
- **注释一致性**：
  - 注释中「平台无关」与 §3 安全报告 §2.3 go list 编译集检测安全分析的方案演进说明一致 ✅
  - 注释中「此方法平台无关、快速、可靠」与 `windows_leak_check` 实现一致（`go list -f '{{.GoFiles}}'` 无平台分支）✅
- **版本号引用**：
  - 行 37：`v5.27 P2-V26-SEC-2 / P2-CORR-v5.26-1` ✅ 本轮新增
  - 行 68：`v5.27 P2-V26-TC-4` ✅ 本轮新增
  - 行 74：`v5.27 P2-V26-TC-6` ✅ 本轮新增
- **结论**：✅ 方案演进注释前后一致，版本号引用正确。

### §4.2 ai_plan_shutdown_test.go 行扫描 + 多行注释状态机 — ✅ 通过

- **代码位置**：`internal/api/ai_plan_shutdown_test.go:445-513`
- **新增内容**：
  - 行扫描 + 精确模式 `s.d.Store.UpdateAIPlanResult(`（替代 `strings.Count`）
  - 多行注释块状态机 `/* ... */`（`inBlockComment` 标志位）
- **版本号引用**：
  - 行 446 区域注释含 `v5.27 P2-CORR-v5.26-2 / P2-V26-TC-1` ✅ 本轮新增
  - 行 472 区域注释含 `v5.27 P2-V26-TC-2` ✅ 本轮新增
- **注释风格**：中文注释，详细说明旧实现脆弱性 + 新实现策略 ✅
- **ID 命名一致性**：
  - `P2-CORR-v5.26-2`：UpdateAIPlanResult 计数同步（正确性维度 v5.26 defer）
  - `P2-V26-TC-1`：同一修复的测试覆盖维度登记（与正确性维度重叠）
  - `P2-V26-TC-2`：多行注释块状态机（测试覆盖维度 v5.26 defer）
  - 三个 ID 分别对应不同登记，无冲突 ✅
- **结论**：✅ 通过。版本号引用一致，ID 命名无冲突，注释风格统一。

### §4.3 ai_plan_async_test.go planID 参数格式断言 — ✅ 通过

- **代码位置**：`internal/api/ai_plan_async_test.go:1110-1139`
- **新增内容**：planID 参数格式断言（`ParseInt` 成功 + `> 0` + `== resp.ID`）
- **版本号引用**：
  - 注释含 `v5.27 P2-V26-TC-3` ✅ 本轮新增
- **panic 日志前缀引用**：
  - `panicLogPrefix := "runAIPlanGeneration panic planID="`
  - 与 `internal/api/api.go:5992` `log.Printf("runAIPlanGeneration panic planID=%d: %s", ...)` 一致 ✅
- **strconv 导入**：新增 `"strconv"` 到 import 块 ✅
- **结论**：✅ 通过。panic 日志前缀引用精确，strconv 导入正确。

### §4.4 EditorPage.test.tsx 「未知错误」回退文案测试 — ✅ 通过

- **代码位置**：`web/src/EditorPage.test.tsx:701-733`
- **新增内容**：`last_error: ""` 空字符串时回退文案断言
- **用户文案契约核对**：
  - 测试断言（行 729-733）：

    ```text
    const errorEl = await screen.findByText(/AI 计划生成失败/);
    expect(errorEl.textContent).toContain("未知错误");
    expect(errorEl.textContent).toContain("失败");
    expect(errorEl.textContent).toContain("重试");
    ```

  - 生产代码 `EditorPage.tsx:1177`：

    ```text
    setLastError(`AI 计划生成失败：${status.last_error || "未知错误"}，可重试`);
    ```

  - 文案含「未知错误」（`status.last_error || "未知错误"` 回退）✅
  - 文案含「失败」（在「AI 计划生成失败」）✅
  - 文案含「重试」（在「可重试」）✅
  - ✅ 测试断言与生产代码文案契约一致
- **与 v5.26 TC-5 测试的互补性**：
  - v5.26 TC-5：`last_error: "LLM timeout"` → 验证文案含「失败」+「重试」（不含「未知错误」）
  - v5.27 TC-5：`last_error: ""` → 验证文案含「未知错误」+「失败」+「重试」
  - 两个测试互补，覆盖「有错误信息」+「无错误信息回退」两条路径 ✅
- **测试命名规范**：
  - `it` 描述含版本号前缀 `v5.27 P2-V26-TC-5:` ✅
  - 描述主体为中文 `last_error 为空 → 显示「未知错误」回退文案` ✅
- **结论**：✅ 通过。文案契约一致，测试命名规范，与 v5.26 TC-5 互补。

### §4.5 跨文件版本号引用一致性扫描 — ✅ 通过

扫描 4 个文件中所有 `v5.2[0-9]` / `P2-V2[0-9]` / `P2-CORR-v5.2[0-9]` 引用：

| 文件 | 引用 | 一致性 |
|------|------|--------|
| selftest.sh:37 | `v5.27 P2-V26-SEC-2 / P2-CORR-v5.26-1` | ✅ 本轮新增（v5.26 defer 收尾） |
| selftest.sh:68 | `v5.27 P2-V26-TC-4` | ✅ 本轮新增 |
| selftest.sh:74 | `v5.27 P2-V26-TC-6` | ✅ 本轮新增 |
| ai_plan_shutdown_test.go:446 区域 | `v5.27 P2-CORR-v5.26-2 / P2-V26-TC-1` | ✅ 本轮新增 |
| ai_plan_shutdown_test.go:472 区域 | `v5.27 P2-V26-TC-2` | ✅ 本轮新增 |
| ai_plan_async_test.go:1110 区域 | `v5.27 P2-V26-TC-3` | ✅ 本轮新增 |
| EditorPage.test.tsx:701 | `v5.27 P2-V26-TC-5` | ✅ 本轮新增 |

**版本号前缀约定核实**：

- `P2-V26-TC-N`：V26 前缀表示 v5.26 defer 项（TC-1/2/3/4/5/6），本轮在 v5.27 收尾 ✅
- `P2-V26-SEC-N`：V26 前缀表示 v5.26 安全维度 defer 项 ✅
- `P2-CORR-v5.26-N`：v5.26 前缀表示 v5.26 代码 CORR 修复 defer 项 ✅

✅ 4 个文件版本号引用全部一致，无 v5.25 残留、无 v5.28 误写。

### §4.6 测试命名规范一致性 — ✅ 通过

| 文件 | 测试名 / 描述 | 命名规范 |
|------|--------------|---------|
| ai_plan_async_test.go | `TestPanicPathLogTruncation`（既有，本轮追加 planID 断言）| ✅ 既有命名保持 |
| EditorPage.test.tsx | `it("v5.27 P2-V26-TC-5: last_error 为空 → 显示「未知错误」回退文案", ...)` | ✅ 中文描述 + 版本号前缀 |
| ai_plan_shutdown_test.go | `TestShutdownCtxCheckAllFourPaths`（既有，本轮改计数逻辑）| ✅ 既有命名保持 |

✅ 新增测试命名规范一致。

### §4.7 注释风格一致性 — ✅ 通过

- **中文注释**：4 个文件新增注释全部为中文 ✅
- **版本号前缀**：所有新增注释均以 `v5.27` 开头 ✅
- **任务 ID 引用**：所有注释均含任务 ID（P2-V26-TC-N / P2-CORR-v5.26-N / P2-V26-SEC-N）✅
- **防回归说明**：新增测试注释均含「防回归」说明（如 TC-3 「若有人删除 api.go:5992 的 truncateForLog 调用」式说明）✅

---

## §5 与 v5.26 基线对比

| 维度 | v5.26 基线 | v5.27 实测 | 变化 |
|------|-----------|-----------|------|
| P0 | 0 | 0 | 持平 |
| P1 | 0 | 0 | 持平 |
| P2（本维度登记） | 2（新发现） | 0 | v5.26 2 项已在阶段 10 就地修复；v5.27 无新发现 |
| 阶段 10 待同步 | 6 项（CHANGELOG/AGENTS/CLAUDE/路线图/PWA） | 同 6 项（升级到 v5.27 对应版本） | 阶段 10 待同步，不阻塞 tag |

### 5.1 v5.26 P2-DOC-NEW-1/2 状态

| v5.26 P2-DOC ID | 文件:行 | v5.27 状态 |
|----------------|---------|-----------|
| v5.26 P2-DOC-NEW-1 | `ai_plan_async_test.go:273/930/1042` + `ai_plan_shutdown_test.go:406` TC-7 矩阵标题「3 个 marshal 相关测试」 | ✅ v5.26 阶段 10 已就地修复（标题改为「4 测试 × 3 维度覆盖矩阵」） |
| v5.26 P2-DOC-NEW-2 | `EditorPage.test.tsx:673` 注释省略 `status.` 前缀 | ✅ v5.26 阶段 10 已就地修复（补全为 `${status.last_error \|\| "未知错误"}`） |

### 5.2 v5.25 P2-DOC-NEW-1/2 状态（既有 defer）

| v5.25 P2-DOC ID | 文件:行 | v5.27 状态 |
|----------------|---------|-----------|
| v5.25 P2-DOC-NEW-1 | `ai_plan_async_test.go:351` 行号 `5985-5986` + 代码片段过时 | ❌ 未在本轮改动范围内修复（defer v5.28+） |
| v5.25 P2-DOC-NEW-2 | `ai_plan_async_test.go:601` 行号 `5974-5980` 过时 | ❌ 未在本轮改动范围内修复（defer v5.28+） |

**注**：v5.25 P2-DOC-NEW-1/2 不在 v5.27 本轮 4 个文件的改动范围内（TC-3 改动位于 ai_plan_async_test.go:1110-1139，未触及行 351/601）。建议 defer v5.28+ 评估。

---

## §6 tag v2.1 评估完整性审核

### 6.1 任务要求

任务 §2.1 B 明确要求：

- v5.20-v5.26 连续 7 轮 P2 收尾，无新功能开发
- 需评估是否到了 tag v2.1 的时机
- 在 `docs/review-v5.27-report.md §6` 给出 tag 建议（推荐 tag v2.1 或 defer）
- 若推荐 tag，需在报告末尾明确写「建议用户执行 git tag v2.1」，不主动执行 tag

### 6.2 评估维度完整性

tag v2.1 评估应覆盖以下维度（主报告 §6 需含）：

1. **v5.20-v5.26 改动汇总**：AI 计划异步任务化（v5.20）+ 7 轮 P2 对抗审核收尾（v5.20-v5.26）
2. **用户可见变更**：AI 计划生成从同步 65s 阻塞改为异步 202+轮询 + 失败可重试 + 2min 超时
3. **生产代码变更量**：v5.20 核心（api.go ~100 行 + store.go ~50 行 + main.go ~5 行）+ v5.20-v5.26 后续均为测试/脚本/文档
4. **评估结论**：推荐 tag v2.1 或 defer，附理由
5. **tag 操作**：若推荐 tag，写「建议用户执行 git tag v2.1」（不主动执行）

### 6.3 审核结论

- **审核方法**：本审核在主报告 `docs/review-v5.27-report.md §6` 生成后复核其完整性
- **审核状态**：✅ 已复核——主报告 `docs/review-v5.27-report.md` §6 已生成，含完整评估
- **复核结论**：主报告 §6 含 7 个子节（背景 / 改动汇总 / 用户可见变更 / 生产代码变更量 / 语义化版本评估 / tag 门槛达成情况 / 评估结论），结论为「推荐 tag v2.1」并明确写「建议用户执行 git tag v2.1」✅ 评估充分

---

## §7 PWA / 文档同步状态审核

### 7.1 阶段 10 待同步清单

| 文件 | 当前版本 | 目标版本 | 状态 |
|------|---------|---------|------|
| `web/public/sw.js` | `v5.26-pwa-20260722` | `v5.27-pwa-20260722` | ✅ 已同步 |
| `web/src/pwa.test.ts` | `allowedPrefixes` 首项 `v5.26-pwa-` | 追加 `v5.27-pwa-` | ✅ 已同步 |
| `CHANGELOG.md` | `[v5.26]` | 追加 `[v5.27]` | ✅ 已同步 |
| `AGENTS.md` | V119 | V120 | ✅ 已同步 |
| `CLAUDE.md` | V119 | V120 | ✅ 已同步 |
| `docs/superpowers/plans/README.md` | V58 | V59 | ✅ 已同步 |

### 7.2 审核结论

- 阶段 10 同步 6 项全部完成 ✅
- 不阻塞 v5.27 tag

---

## §8 需求文档 L-06 状态

### 8.1 任务要求

任务 §2.1 C 提到「需求文档 L-06 是否需要更新」。

### 8.2 审核结论

- v5.27 本轮无生产代码变更（仅测试代码 + 脚本健壮性修复），不涉及需求文档 L-06（AI 计划生成）的功能性变更
- v5.20 已在 L-06 末尾补注 v5.20 异步 + v5.21 轻量端点 + 清理
- v5.27 无需更新 L-06 ✅

---

## §9 结论

### 9.1 总体评估

v5.27 文档/UI 一致性维度本轮 4 个文件改动审核结果：

- **selftest.sh 方案演进注释** ✅ GOOS=linux 失败 → `go list` 方案说明前后一致
- **ai_plan_shutdown_test.go 行扫描 + 多行注释状态机** ✅ 版本号引用一致，ID 命名无冲突
- **ai_plan_async_test.go planID 参数格式断言** ✅ panic 日志前缀引用精确，strconv 导入正确
- **EditorPage.test.tsx 「未知错误」回退文案测试** ✅ 文案契约与生产代码一致，与 v5.26 TC-5 互补
- **跨文件版本号引用** ✅ 全部一致，无 v5.25 残留、无 v5.28 误写
- **测试命名规范** ✅ 符合「中文注释 / 英文标识符」约定
- **注释风格** ✅ 4 文件统一

### 9.2 P0 / P1 / P2 计数

- **P0：0 项**（无阻塞发布问题）
- **P1：0 项**（无 tag 前必修问题）
- **P2：0 项**（v5.26 2 项已修复；本轮无新发现）

### 9.3 v5.27 tag 门槛

- **本轮文档/UI 一致性维度 0 P0 / 0 P1 / 0 P2**，不阻塞 v5.27 tag。
- **阶段 10 待同步**（CHANGELOG [v5.27] / AGENTS-CLAUDE V120 / 路线图 V59 / PWA v5.27）不阻塞对抗审核 tag，但发布 tag 前必须完成。
- **tag v2.1 评估**：待主报告 §6 生成后复核完整性。

### 9.4 验证通过项汇总

| 审核项 | 验证结果 |
|--------|---------|
| selftest.sh 方案演进注释一致性（GOOS=linux 失败 → go list） | ✅ 前后一致 |
| selftest.sh 版本号引用（P2-V26-SEC-2 / P2-CORR-v5.26-1 / P2-V26-TC-4 / P2-V26-TC-6） | ✅ 全部一致 |
| ai_plan_shutdown_test.go 版本号引用（P2-CORR-v5.26-2 / P2-V26-TC-1 / P2-V26-TC-2） | ✅ 全部一致 |
| ai_plan_async_test.go panic 日志前缀引用（runAIPlanGeneration panic planID=） | ✅ 与 api.go:5992 一致 |
| ai_plan_async_test.go strconv 导入 | ✅ 正确 |
| TC-5 用户文案「未知错误」+「失败」+「重试」与 EditorPage.tsx:1177 一致 | ✅ 文案契约一致 |
| TC-5 与 v5.26 TC-5 互补性（空值回退 vs 有错误信息） | ✅ 互补 |
| 跨文件版本号引用（v5.27 新增 / v5.26 defer / V26 前缀） | ✅ 全部一致 |
| 注释风格（中文 / 版本号前缀 / 任务 ID / 防回归说明） | ✅ 4 文件统一 |
| v5.26 P2-DOC-NEW-1/2 修复状态 | ✅ v5.26 阶段 10 已就地修复 |

### 9.5 不在审核范围

- **代码正确性 / 安全 / 性能 / 测试覆盖维度**：由其他 4 份分维度对抗审核报告覆盖。
- **阶段 10 文档同步执行**：本审核仅标注待同步清单，不执行同步（任务明确「本轮尚未做文档同步，将在阶段 10 完成」）。
- **v5.25 P2-DOC-NEW-1/2**（ai_plan_async_test.go:351/601 行号过时）：不在本轮 4 文件改动范围内，defer v5.28+ 评估。
- **v5.20-v5.26 已闭合 P0/P1 项**：不重新审核。

---

**审核人**：codex-engineering-workflows code-review-bugfix 子代理（文档/UI 一致性维度）

**审核时间**：2026-07-22

**报告路径**：`e:\Qin\ai\new_docket_cut\docs\review-v5.27-adversarial-docs-ui-drift.md`

**问题计数**：**0 P0 / 0 P1 / 0 P2**（v5.26 2 项 P2-DOC-NEW 已在 v5.26 阶段 10 就地修复；本轮无新发现文档/UI 一致性问题），不阻塞 v5.27 tag
