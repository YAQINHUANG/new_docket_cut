# v5.26 对抗审核报告 — 文档/UI 一致性维度

- **报告版本**：v1
- **审核时间**：2026-07-22
- **审核范围**：v5.26 本轮 4 个文件的改动（`internal/api/ai_plan_async_test.go` / `internal/api/ai_plan_shutdown_test.go` / `scripts/verify_no_test_helpers_selftest.sh` / `web/src/EditorPage.test.tsx`），仅测试代码 + 脚本健壮性修复，无生产代码变更
- **审核维度**：文档/UI 一致性（参照 `docs/superpowers/audit-checklist.md` §2.5 文档/UI 一致性 checklist）
- **审核方法**：逐文件对照注释/文案/行号/版本号引用；交叉验证矩阵注释一致性；与 `EditorPage.tsx` 生产代码核对用户文案契约；扫描 TC-7 跨测试覆盖矩阵的文件路径与行号引用
- **审核人**：codex-engineering-workflows code-review-bugfix 子代理（文档/UI 一致性维度）
- **结果汇总**：**0 P0 / 0 P1 / 2 P2 新发现**（矩阵标题措辞瑕疵 + 测试注释生产代码引用省略对象前缀），不阻塞 v5.26 tag

---

## §1 审核范围

### 1.1 v5.26 文档/UI 一致性维度本轮改动清单

依据任务交接，本轮 v5.26 文档/UI 一致性维度审核 4 个文件、5 类改动：

| ID | 文件 | 改动类型 | 任务来源 |
|----|------|---------|---------|
| TC-1 | `internal/api/ai_plan_async_test.go:1032-1156` | 新增 `TestPanicPathLogTruncation` 测试（panic 路径 log.Printf 截断） | v5.25 P2-V25-TC-1 defer |
| TC-2 | `internal/api/ai_plan_async_test.go:1008-1029` | 在 `TestMarshalFailureLastErrorTruncation` 末尾追加 TC-2 单元断言 | v5.25 P2-V25-TC-2 defer |
| TC-7 矩阵 ×3 | `internal/api/ai_plan_async_test.go:273-281 / 930-936 / 1042-1045` | 在 3 个 marshal/panic 测试注释中追加 P2-V25-TC-7 覆盖矩阵说明 | v5.25 P2-V25-TC-7 defer |
| TC-7 矩阵 ×1 + 计数修复 | `internal/api/ai_plan_shutdown_test.go:406-412 / 446-465` | TC-7 矩阵注释 + P2-CORR-v5.25-1 计数逻辑修复 | v5.25 P2-V25-TC-7 + P2-CORR-v5.25-1 defer |
| 脚本健壮性 | `scripts/verify_no_test_helpers_selftest.sh:30-64` | tail→sed + cleanup cp 检测 + step 1 备份 cp 检测 | v5.26 P2-CORR-NEW-1/2 + P2-V26-SEC-1 + P1-V26-TC-1 |
| TC-5 | `web/src/EditorPage.test.tsx:668-699` | 新增 TC-5 测试：验证 failed 状态文案含「失败」+「重试」 | v5.25 P2-V25-TC-5 defer |

### 1.2 v5.25 基线对照

- **基线报告**：`docs/review-v5.25-adversarial-docs-ui-drift.md`（0 P0 / 0 P1 / 2 P2 新发现 + 7 项 P2-DOC + 1 既有基线就地修复通过 + 6 项阶段 10 待同步）
- **v5.25 阶段 10 待同步项**：CHANGELOG [v5.25] / AGENTS-CLAUDE V118 / 路线图 V57 / PWA v5.25（本轮 v5.26 阶段 10 将合并升级到 v5.26 对应版本）
- **v5.25 P2-DOC-NEW-1/2**（ai_plan_async_test.go:351/601 行号过时）：本轮未在改动范围内，待 v5.26 阶段 10 或后续 defer 评估

### 1.3 本轮审核边界

- **仅审核代码注释中的版本号一致性**：任务明确「本轮尚未做文档同步（CHANGELOG / AGENTS / CLAUDE / 路线图 / PWA），将在阶段 10 完成」。本审核不审核尚未生成的文档文件，仅审核 4 个文件代码注释中的版本号 / 行号 / 文件路径 / 用户文案 / 测试命名规范一致性。
- **不审核生产代码变更**：本轮无生产代码变更（仅测试代码 + 脚本健壮性修复），EditorPage.tsx:1177 仅作为文案契约参照只读核对。

---

## §2 审核方法

1. **逐文件读取**：Read 4 个目标文件全文（EditorPage.test.tsx 因 157KB 过大，分批 Read + Grep 定位 TC-5 改动段）。
2. **行号引用核实**：Read `internal/api/api.go` 行 5985-6014 区域，核实新增注释中 `api.go:5992` / `api.go:6001` 行号引用是否精确。
3. **用户文案契约核对**：Read `web/src/EditorPage.tsx:1170-1214`，核实 TC-5 测试断言「失败」+「重试」与生产代码 `setLastError(`AI 计划生成失败：${status.last_error || "未知错误"}，可重试`)` 一致。
4. **矩阵一致性扫描**：交叉对照 4 处 TC-7 矩阵注释（ai_plan_async_test.go ×3 + ai_plan_shutdown_test.go ×1）的标题措辞、矩阵行数、行号引用、文件路径引用。
5. **版本号引用扫描**：Grep 4 个文件中所有 `v5.2[0-9]` / `P2-V2[0-9]` / `P2-CORR-v5.2[0-9]` 引用，核实版本号一致性。
6. **测试命名规范扫描**：核实新增测试（TestPanicPathLogTruncation / TC-5 it 描述）是否遵循「中文注释 / 英文标识符」项目约定。

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

无。

### §3.2 P1 问题（tag 前必修，配套回归测试）

无。

### §3.3 P2 问题（快速修复或 defer）

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| P2-DOC-NEW-1 | P2 | 🟡 建议修复 | TC-7 矩阵标题「（3 个 marshal 相关测试覆盖矩阵）」与矩阵实际内容不一致：矩阵列 4 个测试（非 3），且仅 1 个为 marshal 相关（非 3），与矩阵末行「4 个测试互补」自相矛盾。出现在 4 处注释（ai_plan_async_test.go:273/930/1042 + ai_plan_shutdown_test.go:406） |
| P2-DOC-NEW-2 | P2 | 🟡 建议修复 | `EditorPage.test.tsx:673` 注释引用生产代码时省略对象前缀：注释写 `${last_error \|\| "未知错误"}`，实际 `EditorPage.tsx:1177` 为 `${status.last_error \|\| "未知错误"}` |

---

## §4 详细审核记录

### §4.1 TC-1 TestPanicPathLogTruncation 新增 — ✅ 通过（行号引用精确）

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_async_test.go:1032-1156`
- **新增内容**：`TestPanicPathLogTruncation` 测试函数，验证 panic 路径 `log.Printf` 的 `r` 参数被 `truncateForLog` 截断至 500 字符
- **行号引用核实**：
  - 行 1038 注释：`api.go:6001 panicMsg = truncateForLog("internal panic: "+rStr, 500)`
    - 实测 `api.go:6001`：`panicMsg := truncateForLog("internal panic: "+rStr, 500)` ✅ 精确匹配
  - 行 1039 注释：`api.go:5992 log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, truncateForLog(rStr, 500))`
    - 实测 `api.go:5992`：`log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, truncateForLog(rStr, 500))` ✅ 精确匹配
  - 行 1047 注释：`若有人删除 api.go:5992 的 truncateForLog 调用`
    - ✅ 与行 1039 引用一致，行号准确
- **测试命名规范**：
  - 函数名 `TestPanicPathLogTruncation`（英文标识符）✅
  - 注释 `// TestPanicPathLogTruncation v5.26 P2-V25-TC-1:`（中文描述 + 版本号前缀）✅
- **版本号引用**：
  - `v5.26 P2-V25-TC-1`（本轮新增，V25 前缀表示 v5.25 defer 项）✅
  - `v5.25 P2-V25-TC-1 登记`（引用 v5.25 deferral 登记记录）✅
- **结论**：✅ 通过。行号引用精确，测试命名规范，版本号引用一致。

### §4.2 TC-2 TestMarshalFailureLastErrorTruncation 末尾追加单元断言 — ✅ 通过

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_async_test.go:1008-1029`
- **新增内容**：在 `TestMarshalFailureLastErrorTruncation` 末尾追加 TC-2 单元断言（断言 5-7），通过直接调用 `truncateForLog` 构造 600 字符 merr 验证截断分支
- **版本号引用**：
  - 行 1008：`v5.26 P2-V25-TC-2: 验证截断分支被真实触发。` ✅
  - 行 1009：`v5.25 P2-V25-TC-2 登记：NaN merr 仅 ~35 字符` ✅（引用 v5.25 deferral 登记）
- **注释风格**：中文注释 ✅
- **断言编号连续性**：断言 5-7 紧接既有断言 1-4（行 989-1006），编号连续 ✅
- **结论**：✅ 通过。

### §4.3 TC-7 跨测试覆盖矩阵注释（4 处）— ⚠️ 发现 P2-DOC-NEW-1

#### §4.3.1 矩阵主表（ai_plan_async_test.go:273-281）

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_async_test.go:273-281`
- **矩阵内容**（4 行 × 4 列）：

  | 测试 | 路径 | 覆盖点 | 不覆盖 |
  |------|------|--------|--------|
  | 本测试（PanicPath-LastErrorTruncation）| panic | DB last_error 截断 | log.Printf；shutdownCtx |
  | TestMarshalFailureLastErrorTruncation | marshal 失败 | DB last_error 截断 + truncateForLog 单元 | panic；shutdownCtx |
  | TestShutdownCtxCheckAllFourPaths（ai_plan_shutdown_test.go）| 4 路径 | shutdownCtx 计数 | 截断；DB last_error |
  | TestPanicPathLogTruncation（本文件 TC-1）| panic | log.Printf 截断 | DB last_error；shutdownCtx |

- **文件路径引用核实**：
  - 行 278：`TestShutdownCtxCheckAllFourPaths（ai_plan_shutdown_test.go）` ✅ 路径准确（该测试确实在 ai_plan_shutdown_test.go:415）
  - 行 279：`TestPanicPathLogTruncation（本文件 TC-1）` ✅ 「本文件」指 ai_plan_async_test.go，TestPanicPathLogTruncation 确实在本文件
- **矩阵末行一致性**：
  - 行 280：`4 个测试互补：panic 路径 DB + panic 路径 log + marshal 路径 DB + 4 路径 shutdownCtx 计数` ✅ 与矩阵 4 行内容对齐
  - 行 281：`共同覆盖 runAIPlanGeneration 的 4 条错误路径的 3 个维度（截断 / shutdownCtx / log）` ✅ 描述准确

#### §4.3.2 P2-DOC-NEW-1（P2）— 矩阵标题措辞瑕疵

- **事实**：
  - 行 273 矩阵标题：`// v5.26 P2-V25-TC-7 覆盖点差异说明（3 个 marshal 相关测试覆盖矩阵）：`
  - 标题声称「3 个 marshal 相关测试」，但：
    1. **数量不符**：矩阵实际列出 **4 个测试**（行 276-279），非 3 个。与矩阵末行「4 个测试互补」（行 280）自相矛盾。
    2. **类别不符**：4 个测试中仅 1 个（TestMarshalFailureLastErrorTruncation）是 marshal 相关，其余 3 个分别是 panic 路径 DB（TestPanicPathLastErrorTruncation）、4 路径 shutdownCtx（TestShutdownCtxCheckAllFourPaths）、panic 路径 log（TestPanicPathLogTruncation），均非 marshal 相关。
- **同类瑕疵扩散范围**：该标题措辞在 4 处注释中重复出现，均存在同一瑕疵：
  - `ai_plan_async_test.go:273`（矩阵主表）
  - `ai_plan_async_test.go:930`（TestMarshalFailureLastErrorTruncation 引用）
  - `ai_plan_async_test.go:1042`（TestPanicPathLogTruncation 引用）
  - `ai_plan_shutdown_test.go:406`（TestShutdownCtxCheckAllFourPaths 引用）
- **根因分析**：标题措辞疑似源自任务交接描述「在 3 个 marshal 测试注释中追加 P2-V25-TC-7 覆盖矩阵说明」——任务描述的「3 个」指 file 1 中追加矩阵注释的 3 处位置（TestPanicPathLastErrorTruncation / TestMarshalFailureLastErrorTruncation / TestPanicPathLogTruncation），「marshal 测试」是任务描述的简写（实际 3 处中仅 1 处是 marshal 测试）。矩阵标题将任务描述的「3 个 marshal 测试」直接套用为矩阵标题，但矩阵实际跨 2 个文件、4 个测试，且维度为「4 条错误路径 × 3 个维度」，与「3 个 marshal 相关测试」描述不匹配。
- **影响**：
  - 不影响测试逻辑正确性（矩阵内容本身准确，仅标题措辞瑕疵）。
  - 开发者阅读矩阵标题时可能产生短暂困惑（标题说 3 个，矩阵列 4 个；标题说 marshal 相关，矩阵含 panic + shutdownCtx）。
- **修复建议**：将 4 处标题统一改为 `// v5.26 P2-V25-TC-7 覆盖点差异说明（4 测试 × 3 维度覆盖矩阵）：` 或 `// v5.26 P2-V25-TC-7 覆盖点差异说明（runAIPlanGeneration 4 路径 × 3 维度覆盖矩阵）：`，与矩阵末行「4 个测试互补」「4 条错误路径的 3 个维度」口径对齐。
- **验证方法**：`grep -n "3 个 marshal 相关测试" internal/api/ai_plan_async_test.go internal/api/ai_plan_shutdown_test.go` 不再命中。

#### §4.3.3 矩阵交叉引用一致性 — ✅ 通过

- 行 931（ai_plan_async_test.go）：`详见 TestPanicPathLastErrorTruncation 注释中的 4×4 矩阵表（本测试为矩阵第 2 行）。`
  - TestMarshalFailureLastErrorTruncation 确实是矩阵第 2 行 ✅
- 行 1043（ai_plan_async_test.go）：`详见 TestPanicPathLastErrorTruncation 注释中的 4×4 矩阵表（本测试为矩阵第 4 行）。`
  - TestPanicPathLogTruncation 确实是矩阵第 4 行 ✅
- 行 407-408（ai_plan_shutdown_test.go）：`详见 ai_plan_async_test.go TestPanicPathLastErrorTruncation 注释中的 4×4 矩阵表（本测试为矩阵第 3 行）。`
  - TestShutdownCtxCheckAllFourPaths 确实是矩阵第 3 行 ✅
  - 文件路径 `ai_plan_async_test.go` 准确 ✅
- **「4×4 矩阵表」描述准确性**：矩阵为 4 数据行 × 4 列（测试/路径/覆盖点/不覆盖），「4×4」描述准确 ✅
- **结论**：✅ 矩阵交叉引用（行号 / 文件路径 / 行序）全部准确，仅标题措辞瑕疵（P2-DOC-NEW-1）。

### §4.4 ai_plan_shutdown_test.go 计数逻辑修复（P2-CORR-v5.25-1）— ✅ 通过

- **代码位置**：`e:\Qin\ai\new_docket_cut\internal\api\ai_plan_shutdown_test.go:446-465`
- **修复内容**：计数逻辑从 `strings.Count(funcBody, "s.shutdownCtx.Err()")` 改为行扫描 + 跳过注释行
- **版本号引用**：
  - 行 412：`v5.26 P2-CORR-v5.25-1: 计数逻辑已改为行扫描` ✅
  - 行 446：`v5.26 P2-CORR-v5.25-1: 改为行扫描 + 跳过注释行` ✅
- **注释风格**：中文注释，详细说明旧实现脆弱性 + 新实现策略 ✅
- **ID 命名一致性**：`P2-CORR-v5.25-1` 在行 412 + 行 446 两处引用一致 ✅
- **结论**：✅ 通过。

### §4.5 selftest.sh 脚本健壮性修复 — ✅ 通过

- **代码位置**：`e:\Qin\ai\new_docket_cut\scripts\verify_no_test_helpers_selftest.sh:30-64`
- **修复内容**：
  1. cleanup() cp 错误检测 + rm 移入 cp 成功分支（行 30-48）
  2. 步骤 1 备份 cp 错误检测改为 rm -f + exit 1（行 52-56）
  3. tail → sed 精确匹配（行 60-64）
- **版本号引用扫描**：
  - 行 3：`v5.25 P2-TC-COV-18`（原 v5.25 脚本创建标签，保留）✅
  - 行 30：`v5.26 P2-CORR-NEW-2`（cp 错误检测）✅
  - 行 33：`v5.26 P2-V26-SEC-1`（rm 移入 cp 成功分支，安全维度发现）✅
  - 行 52：`v5.26 P2-CORR-NEW-2 + P1-V26-TC-1`（step 1 备份，测试覆盖维度发现）✅
  - 行 60：`v5.26 P2-CORR-v5.25-2 + P2-CORR-NEW-1`（tail→sed，v5.25 defer + 新发现）✅
- **ID 命名一致性核实**：
  - `P2-CORR-NEW-1`（sed 精确删除）—— 行 60 唯一引用 ✅
  - `P2-CORR-NEW-2`（cp 错误检测）—— 行 30 + 行 52 两处引用一致 ✅
  - `P2-V26-SEC-1`（rm 移入分支）—— 行 33 唯一引用 ✅
  - `P1-V26-TC-1`（step 1 不调 cleanup）—— 行 52 唯一引用 ✅
  - `P2-CORR-v5.25-2`（tail→sed，v5.25 defer）—— 行 60 唯一引用 ✅
- **与 ai_plan_shutdown_test.go 的 ID 区分**：
  - `P2-CORR-v5.25-1`：ai_plan_shutdown_test.go 计数逻辑修复（行扫描）
  - `P2-CORR-v5.25-2`：selftest.sh tail→sed 修复
  - 两个 ID 编号不同（1 vs 2），分别对应不同文件的不同修复，无冲突 ✅
- **注释风格**：中文注释，详细说明旧实现问题 + 新实现策略 + 回归风险 ✅
- **结论**：✅ 通过。版本号引用一致，ID 命名无冲突，注释风格统一。

### §4.6 TC-5 EditorPage.test.tsx failed 文案断言 — ⚠️ 发现 P2-DOC-NEW-2

- **代码位置**：`e:\Qin\ai\new_docket_cut\web\src\EditorPage.test.tsx:668-699`
- **新增内容**：`it("v5.26 P2-V25-TC-5: failed 文案显式含「失败」+「重试」两个关键词", ...)` 测试
- **用户文案契约核对**：
  - 测试断言（行 694-696）：

    ```text
    const errorEl = await screen.findByText(/AI 计划生成失败/);
    expect(errorEl.textContent).toContain("失败");
    expect(errorEl.textContent).toContain("重试");
    ```

  - 生产代码 `EditorPage.tsx:1177`：

    ```text
    setLastError(`AI 计划生成失败：${status.last_error || "未知错误"}，可重试`);
    ```

  - 文案含「失败」（在「AI 计划生成失败」）✅
  - 文案含「重试」（在「可重试」）✅
  - ✅ 测试断言与生产代码文案契约一致
- **测试命名规范**：
  - `it` 描述含版本号前缀 `v5.26 P2-V25-TC-5:` ✅
  - 描述主体为中文 `failed 文案显式含「失败」+「重试」两个关键词` ✅
  - 注释（行 668-672）为中文 ✅
- **版本号引用**：
  - 行 668：`v5.26 P2-V25-TC-5` ✅
  - 行 673：`EditorPage.tsx:1177` ✅ 行号准确
- **mock 数据合理性**：
  - 行 681：`mockGetAIPlanLightweightStatus.mockResolvedValue({ status: "failed", last_error: "LLM timeout" })`
  - 与 sibling 测试（行 648）mock 数据一致 ✅

#### §4.6.1 P2-DOC-NEW-2（P2）— 注释引用生产代码省略对象前缀

- **代码位置**：`e:\Qin\ai\new_docket_cut\web\src\EditorPage.test.tsx:673`
- **事实**：
  - 行 673 注释：`// 关联生产代码：EditorPage.tsx:1177 setLastError(`AI 计划生成失败：${last_error || "未知错误"}，可重试`)。`
  - 实际 `EditorPage.tsx:1177`：`setLastError(`AI 计划生成失败：${status.last_error || "未知错误"}，可重试`);`
  - 注释中模板字符串写为 `${last_error || "未知错误"}`，实际代码为 `${status.last_error || "未知错误"}`
  - 注释省略了 `status.` 对象前缀
- **影响**：
  - 不影响测试逻辑正确性（测试断言通过 `findByText` + `toContain` 验证渲染后的 DOM 文本，不依赖注释中的代码引用）。
  - 开发者按注释引用查找生产代码时，可能短暂困惑 `last_error` 变量从何而来（实际是 `status.last_error`，`status` 是轮询轻量端点返回的对象）。
- **修复建议**：行 673 改为 `// 关联生产代码：EditorPage.tsx:1177 setLastError(`AI 计划生成失败：${status.last_error || "未知错误"}，可重试`)。`
- **验证方法**：`grep -n 'setLastError(`AI 计划生成失败：${last_error' web/src/EditorPage.test.tsx` 不再命中。
- **结论**：🟡 P2 建议修复（注释引用精确性瑕疵）。

### §4.7 跨文件版本号引用一致性扫描 — ✅ 通过

扫描 4 个文件中所有 `v5.2[0-9]` / `P2-V2[0-9]` / `P[12]-CORR-v5.2[0-9]` 引用：

| 文件 | 引用 | 一致性 |
|------|------|--------|
| ai_plan_async_test.go:273 | `v5.26 P2-V25-TC-7` | ✅ 本轮新增，V25 defer |
| ai_plan_async_test.go:930 | `v5.26 P2-V25-TC-7` | ✅ 同上 |
| ai_plan_async_test.go:1008 | `v5.26 P2-V25-TC-2` | ✅ 本轮新增 |
| ai_plan_async_test.go:1009 | `v5.25 P2-V25-TC-2 登记` | ✅ 引用 v5.25 deferral |
| ai_plan_async_test.go:1032 | `v5.26 P2-V25-TC-1` | ✅ 本轮新增 |
| ai_plan_async_test.go:1034 | `v5.25 P2-V25-TC-1 登记` | ✅ 引用 v5.25 deferral |
| ai_plan_async_test.go:1042 | `v5.26 P2-V25-TC-7` | ✅ 同上 |
| ai_plan_shutdown_test.go:406 | `v5.26 P2-V25-TC-7` | ✅ 同上 |
| ai_plan_shutdown_test.go:412 | `v5.26 P2-CORR-v5.25-1` | ✅ 本轮新增 |
| ai_plan_shutdown_test.go:446 | `v5.26 P2-CORR-v5.25-1` | ✅ 同上 |
| selftest.sh:3 | `v5.25 P2-TC-COV-18` | ✅ 原 v5.25 标签保留 |
| selftest.sh:30 | `v5.26 P2-CORR-NEW-2` | ✅ 本轮新增 |
| selftest.sh:33 | `v5.26 P2-V26-SEC-1` | ✅ 本轮新增（安全维度） |
| selftest.sh:52 | `v5.26 P2-CORR-NEW-2 + P1-V26-TC-1` | ✅ 本轮新增 |
| selftest.sh:60 | `v5.26 P2-CORR-v5.25-2 + P2-CORR-NEW-1` | ✅ 本轮新增 |
| EditorPage.test.tsx:668 | `v5.26 P2-V25-TC-5` | ✅ 本轮新增 |
| EditorPage.test.tsx:674 | `v5.26 P2-V25-TC-5` | ✅ 同上 |

**版本号前缀约定核实**：

- `P2-V25-TC-N`：V25 前缀表示 v5.25 defer 项（TC-1/2/5/7），本轮在 v5.26 收尾 ✅
- `P2-V26-SEC-N` / `P1-V26-TC-N`：V26 前缀表示 v5.26 新发现项 ✅
- `P2-CORR-v5.25-N`：v5.25 前缀表示 v5.25 代码 CORR 修复 defer 项 ✅
- `P2-CORR-NEW-N`：NEW 后缀表示 v5.26 新发现的 CORR 项 ✅

✅ 4 个文件版本号引用全部一致，无 v5.24 残留、无 v5.27 误写。

### §4.8 测试命名规范一致性 — ✅ 通过

| 文件 | 测试名 / 描述 | 命名规范 |
|------|--------------|---------|
| ai_plan_async_test.go | `TestPanicPathLogTruncation`（英文标识符）+ `// ... v5.26 P2-V25-TC-1:`（中文注释） | ✅ 符合「中文注释 / 英文标识符」约定 |
| EditorPage.test.tsx | `it("v5.26 P2-V25-TC-5: failed 文案显式含「失败」+「重试」两个关键词", ...)` | ✅ 中文描述 + 版本号前缀 |
| ai_plan_shutdown_test.go | `TestShutdownCtxCheckAllFourPaths`（既有，本轮仅改注释） | ✅ 既有命名保持 |

✅ 新增测试命名规范一致。

### §4.9 注释风格一致性 — ✅ 通过

- **中文注释**：4 个文件新增注释全部为中文 ✅
- **版本号前缀**：所有新增注释均以 `v5.26` 开头（或 `v5.25 ... 登记` 引用 deferral）✅
- **任务 ID 引用**：所有注释均含任务 ID（P2-V25-TC-N / P2-CORR-v5.25-N / P2-CORR-NEW-N / P2-V26-SEC-N / P1-V26-TC-N）✅
- **防回归说明**：新增测试注释均含「防回归：若...本测试会失败」说明 ✅

---

## §5 与 v5.25 基线对比

| 维度 | v5.25 基线 | v5.26 实测 | 变化 |
|------|-----------|-----------|------|
| P0 | 0 | 0 | 持平 |
| P1 | 0 | 0 | 持平 |
| P2（本维度登记） | 2（新发现）+ 7 P2-DOC + 1 既有基线 | 2（新发现） | v5.25 2 项 P2-DOC-NEW 待评估；v5.26 新发现 2 项注释瑕疵 |
| 阶段 10 待同步 | 6 项（CHANGELOG/AGENTS/CLAUDE/路线图/PWA） | 同 6 项（合并升级到 v5.26） | 阶段 10 待同步，不阻塞 tag |

### 5.1 v5.25 P2-DOC-NEW-1/2 状态

| v5.25 P2-DOC ID | 文件:行 | v5.26 状态 |
|----------------|---------|-----------|
| v5.25 P2-DOC-NEW-1 | `ai_plan_async_test.go:351` 行号 `5985-5986` + 代码片段过时 | ❌ 未在本轮改动范围内修复（待 v5.26 阶段 10 或 defer v5.27） |
| v5.25 P2-DOC-NEW-2 | `ai_plan_async_test.go:601` 行号 `5974-5980` 过时 | ❌ 未在本轮改动范围内修复（待 v5.26 阶段 10 或 defer v5.27） |

**注**：v5.25 P2-DOC-NEW-1/2 不在 v5.26 本轮 4 个文件的改动范围内（TC-1/2/5/7 改动位于 ai_plan_async_test.go:273-281 / 930-936 / 1008-1029 / 1032-1156，未触及行 351 / 601）。建议 v5.26 阶段 10 一并修复或 defer v5.27。

### 5.2 v5.26 新发现 P2

| ID | 文件:行 | 描述 | 修复建议 |
|----|--------|------|---------|
| P2-DOC-NEW-1 | `ai_plan_async_test.go:273/930/1042` + `ai_plan_shutdown_test.go:406` | 矩阵标题「3 个 marshal 相关测试」与矩阵实际 4 个测试（含 3 个非 marshal）+ 末行「4 个测试互补」自相矛盾 | 改为「4 测试 × 3 维度覆盖矩阵」或「runAIPlanGeneration 4 路径 × 3 维度覆盖矩阵」 |
| P2-DOC-NEW-2 | `EditorPage.test.tsx:673` | 注释引用生产代码省略 `status.` 对象前缀（`${last_error}` vs `${status.last_error}`） | 补全为 `${status.last_error \|\| "未知错误"}` |

---

## §6 结论

### 6.1 总体评估

v5.26 文档/UI 一致性维度本轮 4 个文件改动审核结果：

- **TC-1 TestPanicPathLogTruncation** ✅ 行号引用精确（api.go:5992/6001 实测匹配），测试命名规范
- **TC-2 单元断言追加** ✅ 版本号引用一致，断言编号连续
- **TC-7 跨测试覆盖矩阵** ⚠️ 矩阵内容准确（行号/文件路径/行序全部正确），但标题措辞瑕疵（P2-DOC-NEW-1）
- **P2-CORR-v5.25-1 计数逻辑修复** ✅ ID 命名一致，注释风格统一
- **selftest.sh 脚本健壮性修复** ✅ 5 个版本号引用一致，4 个 ID 无冲突
- **TC-5 failed 文案断言** ⚠️ 文案契约与生产代码一致（含「失败」+「重试」），但注释引用省略对象前缀（P2-DOC-NEW-2）

### 6.2 P0 / P1 / P2 计数

- **P0：0 项**（无阻塞发布问题）
- **P1：0 项**（无 tag 前必修问题）
- **P2：2 项新发现**
  - P2-DOC-NEW-1：TC-7 矩阵标题「3 个 marshal 相关测试」与矩阵实际内容不一致（4 处注释）
  - P2-DOC-NEW-2：EditorPage.test.tsx:673 注释引用省略 `status.` 对象前缀

### 6.3 v5.26 tag 门槛

- **本轮文档/UI 一致性维度 0 P0 / 0 P1**，不阻塞 v5.26 tag。
- **2 项新 P2** 均为注释措辞/引用精确性瑕疵，不影响测试逻辑正确性，建议 v5.26 阶段 10 一并修复或 defer v5.27。
- **阶段 10 待同步**（CHANGELOG [v5.26] / AGENTS-CLAUDE V119 / 路线图 V58 / PWA v5.26）不阻塞对抗审核 tag，但发布 tag 前必须完成。

### 6.4 阶段 10 同步待办清单（合并 v5.25 + v5.26）

1. `CHANGELOG.md` 追加 `## [v5.26] - 2026-07-22` 段（含 v5.25 28 项 P2 defer 收尾 + v5.26 8 项 P2 defer 收尾 + 5 份分维度对抗审核报告）
2. `AGENTS.md` 追加 V119 v5.26 修订历史条目（合并 v5.25 V118 + v5.26 V119，或直接跳 V119 含 v5.25+v5.26）
3. `CLAUDE.md` 追加 V119 v5.26 修订历史条目（与 AGENTS.md 同步）
4. `docs/superpowers/plans/README.md` 追加 V58 v5.26 路线图条目
5. `web/public/sw.js` `CACHE_NAME` 升级 `v5.25-pwa-20260722` → `v5.26-pwa-20260722`
6. `web/src/pwa.test.ts` `allowedPrefixes` 追加 `"v5.26-pwa-"`
7. （可选）`ai_plan_async_test.go:273/930/1042` + `ai_plan_shutdown_test.go:406` 修正 P2-DOC-NEW-1 矩阵标题措辞
8. （可选）`EditorPage.test.tsx:673` 修正 P2-DOC-NEW-2 注释引用补全 `status.` 前缀
9. （可选）`ai_plan_async_test.go:351` 修正 v5.25 P2-DOC-NEW-1 行号 + 代码片段
10. （可选）`ai_plan_async_test.go:601` 修正 v5.25 P2-DOC-NEW-2 行号

### 6.5 验证通过项汇总

| 审核项 | 验证结果 |
|--------|---------|
| TC-1 api.go:5992 行号引用 | ✅ 精确指向 log.Printf + truncateForLog 调用行 |
| TC-1 api.go:6001 行号引用 | ✅ 精确指向 panicMsg = truncateForLog 赋值行 |
| TC-1 测试命名（英文标识符 + 中文注释） | ✅ 符合项目约定 |
| TC-2 版本号引用（v5.26 P2-V25-TC-2 + v5.25 登记） | ✅ 一致 |
| TC-7 矩阵文件路径引用（ai_plan_shutdown_test.go / ai_plan_async_test.go） | ✅ 准确 |
| TC-7 矩阵行序引用（第 2/3/4 行） | ✅ 与矩阵实际行序一致 |
| TC-7 矩阵「4×4 矩阵表」描述 | ✅ 4 数据行 × 4 列，准确 |
| TC-7 矩阵末行「4 个测试互补」 | ✅ 与矩阵 4 行内容对齐 |
| P2-CORR-v5.25-1 ID 一致性（行 412 + 行 446） | ✅ 一致 |
| selftest.sh 5 个版本号引用 | ✅ 全部一致 |
| selftest.sh 4 个 ID 无冲突（NEW-1/NEW-2/V26-SEC-1/V26-TC-1/v5.25-2） | ✅ 无冲突 |
| selftest.sh P2-CORR-v5.25-2 与 ai_plan_shutdown_test.go P2-CORR-v5.25-1 区分 | ✅ 编号不同，分别对应不同修复 |
| TC-5 用户文案「失败」+「重试」与 EditorPage.tsx:1177 一致 | ✅ 文案契约一致 |
| TC-5 测试命名（中文描述 + 版本号前缀） | ✅ 符合项目约定 |
| TC-5 mock 数据与 sibling 测试一致 | ✅ 一致 |
| 跨文件版本号引用（v5.26 新增 / v5.25 defer / V25 vs V26 前缀） | ✅ 全部一致 |
| 注释风格（中文 / 版本号前缀 / 任务 ID / 防回归说明） | ✅ 4 文件统一 |

### 6.6 不在审核范围

- **代码正确性 / 安全 / 性能 / 测试覆盖维度**：由其他 4 份分维度对抗审核报告覆盖。
- **阶段 10 文档同步执行**：本审核仅标注待同步清单，不执行同步（任务明确「本轮尚未做文档同步，将在阶段 10 完成」）。
- **v5.25 P2-DOC-NEW-1/2**（ai_plan_async_test.go:351/601 行号过时）：不在本轮 4 文件改动范围内，待阶段 10 或 defer v5.27 评估。
- **v5.20-v5.25 已闭合 P0/P1 项**：不重新审核。

---

**审核人**：codex-engineering-workflows code-review-bugfix 子代理（文档/UI 一致性维度）

**审核时间**：2026-07-22

**报告路径**：`e:\Qin\ai\new_docket_cut\docs\review-v5.26-adversarial-docs-ui-drift.md`

**问题计数**：**0 P0 / 0 P1 / 2 P2 新发现**（P2-DOC-NEW-1 TC-7 矩阵标题措辞瑕疵 / P2-DOC-NEW-2 EditorPage.test.tsx 注释引用省略对象前缀），不阻塞 v5.26 tag
