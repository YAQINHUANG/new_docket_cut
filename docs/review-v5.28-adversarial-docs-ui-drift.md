# v5.28 对抗审核报告 — 文档/UI 一致性维度

- **报告版本**：v1
- **审核时间**：2026-07-22
- **审核范围**：v5.28 本轮 4 个文件的改动（`internal/api/ai_plan_shutdown_test.go` / `internal/api/ai_plan_async_test.go` / `web/public/sw.js` / `web/src/pwa.test.ts`），含测试代码 helper 提取 + 注释行号修正 + PWA 版本号同步
- **审核维度**：文档/UI 一致性（参照 `docs/superpowers/audit-checklist.md` §2.5 文档/UI 一致性 checklist）
- **审核方法**：逐文件对照注释/文案/行号/版本号引用；交叉验证 api.go 实际行号与注释引用一致性；扫描全部 `internal/api/*_test.go` 文件中 `api.go:\d+` 引用的当前正确性；核实 PWA sw.js CACHE_NAME 与 pwa.test.ts allowedPrefixes 一致性
- **审核人**：codex-engineering-workflows code-review-bugfix 子代理（文档/UI 一致性维度）
- **结果汇总**：**0 P0 / 0 P1 / 0 P2**（v5.28 本轮改动无新发现文档/UI 一致性问题；扫描发现 3 项 export_cancel_v515_test.go 既有行号引用瑕疵，非 v5.28 引入，建议 defer v5.29+ 评估）

---

## §1 审核范围

### 1.1 v5.28 文档/UI 一致性维度本轮改动清单

依据任务交接，本轮 v5.28 文档/UI 一致性维度审核 4 个文件、4 类改动：

| ID | 文件 | 改动类型 | 任务来源 |
|----|------|---------|---------|
| P2-V27-CORR-1 | `internal/api/ai_plan_shutdown_test.go:461-467` | 已知限制标记 N/A——不解析字符串字面量中的 `/* */` | v5.27 P2-V27-CORR-1 defer |
| P2-V27-TC-1 (helper) | `internal/api/ai_plan_shutdown_test.go:474-524` | 计数逻辑提取为 `countShutdownCtxAndUpdateCalls` helper | v5.27 P2-V27-TC-1 defer |
| P2-V27-TC-1 (boundary) | `internal/api/ai_plan_shutdown_test.go:526-575` | 新增 `TestBlockCommentStateMachineStringLiteral` 边界测试 | v5.27 P2-V27-TC-1 defer |
| P2-DOC-NEW-2 (a) | `internal/api/ai_plan_async_test.go:272-273` | 修正注释行号引用 行 5996-5998 → 行 6024-6032 | v5.25 P2-DOC-NEW-2 defer |
| P2-DOC-NEW-2 (b) | `internal/api/ai_plan_async_test.go:613-614` | 修正注释行号引用 api.go:5974-5980 → api.go:6042-6058 | v5.25 P2-DOC-NEW-2 defer |
| PWA-CACHE | `web/public/sw.js:14` | CACHE_NAME 升级为 `v5.28-pwa-20260722` | 每版同步 |
| PWA-TEST | `web/src/pwa.test.ts:108` | allowedPrefixes 追加 `"v5.28-pwa-"` | 每版同步 |

### 1.2 v5.27 基线对照

- **基线报告**：`docs/review-v5.27-adversarial-docs-ui-drift.md`（0 P0 / 0 P1 / 0 P2）
- **v5.25 P2-DOC-NEW-1**（`ai_plan_async_test.go:351` 行号 `5985-5986` + 代码片段过时）：v5.27 报告标注 defer v5.28+，**本轮核查发现该引用已被修正为 `api.go:5969`（当前行 363），但修正未在 v5.28 改动清单中显式归因到任务 ID**——详见 §4.6
- **v5.25 P2-DOC-NEW-2**（`ai_plan_async_test.go:601` 行号 `5974-5980` 过时）：✅ v5.28 已修复（修正为 `api.go:6042-6058`）

### 1.3 本轮审核边界

- **审核代码注释中的版本号/行号/文件路径/用户文案一致性**
- **特别扫描**：grep `api.go:\d+` 在所有 `internal/api/*_test.go` 文件中，验证每个引用的当前正确性
- **审核 PWA sw.js CACHE_NAME 与 pwa.test.ts allowedPrefixes 一致性**
- **不审核生产代码变更**：本轮无生产代码变更（仅测试代码 helper 提取 + 注释行号修正 + PWA 版本号同步）

---

## §2 审核方法

1. **逐文件读取**：Read 4 个目标文件改动段 + Read `internal/api/api.go` 相关行段（5960-6080, 1470-1600）
2. **行号引用核实**：逐一验证注释中引用的 `api.go:NNNN-NNNN` / `api.go:NNNN` / `行 NNNN-NNNN` 是否指向 api.go 当前正确位置
3. **全量扫描**：Grep `api\.go:\d+` 与 `行 \d+-\d+` 在所有 `internal/api/*_test.go` 文件中，定位全部 14 处引用
4. **PWA 一致性**：核对 `sw.js:14` CACHE_NAME 前缀 `v5.28-pwa-` 与 `pwa.test.ts:108` allowedPrefixes 首项 `v5.28-pwa-` 是否匹配
5. **注释文案准确性**：核对中文注释描述（如「marshal 失败路径」「正常错误路径截断」「已知限制 N/A」）与代码实际行为是否一致
6. **v5.27 defer 项收尾核查**：核实 v5.27 标注 defer v5.28+ 的 v5.25 P2-DOC-NEW-1/2 是否已修复

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

无。

### §3.2 P1 问题（tag 前必修，配套回归测试）

无。

### §3.3 P2 问题（快速修复或 defer）

无（v5.28 本轮改动范围内）。

> 扫描发现 `export_cancel_v515_test.go` 中 3 项既有行号引用瑕疵（api.go:1477-1585 / 1510-1517 / 1528-1530），非 v5.28 引入，不在本轮 4 文件改动范围内，建议 defer v5.29+ 评估——详见 §4.7。

---

## §4 详细审核记录

### §4.1 api.go:6042-6058 marshal 失败分支引用 — ✅ 通过

**任务要求**：验证 `api.go:6042-6058` 是 marshal 失败分支。

**核实结果**（Read `api.go:6042-6058`）：

| 行号 | 代码内容 | 角色定位 |
|------|---------|---------|
| 6042 | `planBytes, merr := json.Marshal(output)` | marshal 调用 |
| 6043 | `if merr != nil {` | marshal 失败分支入口 |
| 6044-6050 | shutdownCtx 检查 + skip 路径 | 防御性深度（P2-CORR-2） |
| 6051-6053 | `marshalErrMsg := truncateForLog("marshal plan output: "+merr.Error(), 500)` | 截断 + 前缀拼接 |
| 6054-6057 | `UpdateAIPlanResult(planID, "", "failed", marshalErrMsg)` + uerr 日志 | DB 写入 + 失败日志 |
| 6058 | `return` | 分支退出 |

**引用位置**：

- `ai_plan_async_test.go:613`：`验证 runAIPlanGeneration (api.go:6042-6058) 的 marshal 失败分支` ✅
- `ai_plan_shutdown_test.go:282`：`验证 marshal 失败路径（api.go:6042-6058）在 shutdownCtx 未取消时正确写入 status='failed'` ✅
- `ai_plan_shutdown_test.go:307`（历史修正记录）：`v5.25 P2-DOC-1: 修正注释行号引用 api.go:6029-6034 → api.go:6042-6058` ✅

**结论**：✅ `api.go:6042-6058` 确实是 marshal 失败分支（含 marshal 调用 + 失败处理 + return），3 处引用全部正确。

### §4.2 api.go:6024-6032 正常错误路径截断引用 — ✅ 通过

**任务要求**：验证 `api.go:6024-6032` 是正常错误路径截断。

**核实结果**（Read `api.go:6024-6032`）：

| 行号 | 代码内容 | 角色定位 |
|------|---------|---------|
| 6024 | `// v5.20 SEC-2 修复：LLM 错误消息可能含 4MB 响应体，截断至 500 字符与 export 惯例对齐` | 截断说明注释 |
| 6025 | `errMsg := truncateForLog(err.Error(), 500)` | **截断调用** |
| 6026-6028 | `if errMsg == "" { errMsg = "unknown error" }` | 空错误兜底 |
| 6029 | `// v5.25 P2-LOG-1: uerr 日志截断至 500 字符` | 日志截断注释 |
| 6030 | `if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", errMsg); uerr != nil {` | DB 写入 |
| 6031 | `log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed (planID=%d): %s", ...)` | uerr 日志 |
| 6032 | `}` | 分支闭合 |

**引用位置**：

- `ai_plan_async_test.go:272`：`与正常错误路径（行 6024-6032）的 500 字符截断保持一致。` ✅
- `ai_plan_async_test.go:273`（v5.28 修正记录）：`v5.28 P2-DOC-NEW-2: 修正注释行号引用 行 5996-5998 → 行 6024-6032（v5.25 重构后行号变化）。` ✅

**「正常错误路径」措辞准确性**：注释中「正常错误路径」指 LLM `GeneratePlan` 返回 `err != nil` 的常规错误分支（非 panic / 非 marshal 失败），与 panic 路径（`api.go:5987-6009` defer recover）相对。措辞准确 ✅

**结论**：✅ `api.go:6024-6032` 确实是 LLM 错误路径（正常错误路径）的 500 字符截断 + DB 写入 + uerr 日志段，引用正确。

### §4.3 PWA sw.js 与 pwa.test.ts 版本号一致性 — ✅ 通过

**核实项**：

| 文件 | 行号 | 内容 | 核验 |
|------|------|------|------|
| `web/public/sw.js` | 14 | `const CACHE_NAME = 'v5.28-pwa-20260722';` | ✅ 升级到 v5.28 |
| `web/src/pwa.test.ts` | 108 | `const allowedPrefixes = ["v5.28-pwa-", "v5.27-pwa-", "v5.26-pwa-", ...]` | ✅ 首项为 `v5.28-pwa-` |

**一致性验证**：

- sw.js CACHE_NAME 前缀 `v5.28-pwa-` 与 pwa.test.ts allowedPrefixes 首项 `v5.28-pwa-` 完全匹配 ✅
- 日期后缀 `20260722` 符合 `YYYYMMDD` 格式，与审核日期一致 ✅
- pwa.test.ts allowedPrefixes 列表按版本倒序排列（v5.28 → v5.19），无遗漏 ✅
- 旧版本漂移排除断言（line 114-116）仍排除 `v5.6-pwa-` / `v2.9-pwa-` / `v5.5-pwa-` ✅

**sw.js:11 历史注释核查**：

```js
// v5.26: CACHE_NAME 与项目版本同步（v5.19 P1-2 修复后每版更新）。
```

此注释是「v5.26 起确立每版同步策略」的历史标记，非当前版本声明，**非过时引用** ✅

**结论**：✅ PWA 版本号同步完整，sw.js 与 pwa.test.ts 一致。

### §4.4 ai_plan_shutdown_test.go P2-V27-CORR-1 已知限制注释 — ✅ 通过

**代码位置**：`internal/api/ai_plan_shutdown_test.go:461-467`

**注释内容**：

```text
// v5.28 P2-V27-CORR-1: 已知限制标记 N/A——不解析字符串字面量中的 /* */。
//   若代码中出现 str := "/* fake */s.shutdownCtx.Err()"，状态机会把字符串内的
//   /* */ 当作真块注释跳过，导致该行被误跳过、count 偏低。
//   标记 N/A 理由：runAIPlanGeneration 函数体实际无此模式（已通过源码审查确认，
//   api.go:5986-6064 全部为注释 + 代码调用，无字符串字面量含 /* */ 的场景）。
//   若未来重构引入此类模式，TestBlockCommentStateMachineStringLiteral 边界测试
//   会捕获并失败（v5.28 P2-V27-TC-1 新增）。
```

**核实项**：

- `api.go:5986-6064` 引用：line 5986 = `func (s *server) runAIPlanGeneration(...)` 函数声明，line 6064 = 函数闭合 `}` ✅ 范围正确
- 「已知限制 N/A」描述：准确描述了状态机不解析字符串字面量的限制 ✅
- 「runAIPlanGeneration 函数体实际无此模式」：经 Read api.go:5986-6064 核查，函数体内无 `str := "/* ... */"` 形式的字符串字面量含块注释 ✅
- 防回归说明：指向 `TestBlockCommentStateMachineStringLiteral` 边界测试 ✅

**结论**：✅ 已知限制注释准确描述代码行为，行号引用正确，防回归路径清晰。

### §4.5 ai_plan_shutdown_test.go P2-V27-TC-1 helper 提取 + 边界测试 — ✅ 通过

**代码位置**：`internal/api/ai_plan_shutdown_test.go:474-575`

**helper 提取（行 499-524）**：

- `countShutdownCtxAndUpdateCalls(funcBody string) (codeCount int, updateCount int)` 签名清晰 ✅
- 逐行扫描 + 跳过单行注释（`//`）+ 多行注释块状态机（`/* ... */`）逻辑完整 ✅
- 函数注释（行 492-498）含已知限制说明（P2-V27-CORR-1 N/A）+ 指向边界测试 ✅

**边界测试（行 526-575）**：

- `TestBlockCommentStateMachineStringLiteral` 测试名清晰 ✅
- 5 个场景覆盖：单行注释 / 多行块注释 / 同行块注释 / 代码行 / 字符串字面量已知限制 ✅
- 场景 5 期望值 `codeCount == 2` 与 helper 实际行为一致（line 2 因字符串内 `/*` 被误跳过）✅
- 测试注释含「若未来修复状态机支持字符串感知，此处应改为 3」防回归说明 ✅

**版本号引用**：

- 行 474：`v5.28 P2-V27-TC-1: 计数逻辑提取为 countShutdownCtxAndUpdateCalls helper` ✅
- 行 492：`countShutdownCtxAndUpdateCalls v5.28 P2-V27-TC-1: 从 TestShutdownCtxCheckAllFourPaths 提取` ✅
- 行 526：`TestBlockCommentStateMachineStringLiteral v5.28 P2-V27-TC-1:` ✅

**结论**：✅ helper 提取干净，边界测试覆盖完整，版本号引用一致。

### §4.6 v5.25 P2-DOC-NEW-1/2 行号修正核查 — ✅ 通过（含归因观察）

**v5.27 基线状态**：

- v5.25 P2-DOC-NEW-1：`ai_plan_async_test.go:351` 行号 `5985-5986` + 代码片段过时 → defer v5.28+
- v5.25 P2-DOC-NEW-2：`ai_plan_async_test.go:601` 行号 `5974-5980` 过时 → defer v5.28+

**v5.28 当前状态核查**：

| v5.25 P2-DOC ID | 原引用（v5.27 基线） | 当前引用（v5.28） | 当前行号 | api.go 实际位置 | 核验 |
|----------------|---------------------|------------------|---------|----------------|------|
| P2-DOC-NEW-1 | `ai_plan_async_test.go:351` `5985-5986` | `api.go:5969` | 行 363 | `5969→func truncateForLog(...)` | ✅ 已修正 |
| P2-DOC-NEW-2 (b) | `ai_plan_async_test.go:601` `5974-5980` | `api.go:6042-6058` | 行 613-614 | `6042-6058` marshal 失败分支 | ✅ 已修正 |
| P2-DOC-NEW-2 (a) | （v5.27 未登记） | `行 6024-6032` | 行 272-273 | `6024-6032` LLM 错误路径截断 | ✅ 已修正 |

**归因观察**（非问题，仅记录）：

- v5.28 改动清单标注「P2-DOC-NEW-2 修正 2 处行号引用」，实际修正了 3 处（含 P2-DOC-NEW-1 的 `5985-5986 → 5969` + P2-DOC-NEW-2 的 `5974-5980 → 6042-6058` + 新发现的 `5996-5998 → 6024-6032`）
- P2-DOC-NEW-1 的修正（`5985-5986 → 5969`）未在 v5.28 改动清单中显式归因到任务 ID，但修正本身正确
- 此为文档归因颗粒度问题，不影响代码正确性，**不构成 P2**

**结论**：✅ v5.25 P2-DOC-NEW-1/2 行号修正全部正确，v5.27 defer 项已收尾。

### §4.7 全量扫描 api.go:\d+ 引用 — ⚠️ 发现 3 项既有瑕疵（非 v5.28 引入）

**扫描方法**：Grep `api\.go:\d+` 在所有 `internal/api/*_test.go` 文件中，共定位 14 处引用。

**v5.28 改动范围内（ai_plan_async_test.go + ai_plan_shutdown_test.go）— 11 处全部正确**：

| 文件:行 | 引用 | api.go 实际位置 | 核验 |
|--------|------|----------------|------|
| ai_plan_async_test.go:272 | `行 6024-6032` | LLM 错误路径截断 | ✅ |
| ai_plan_async_test.go:363 | `api.go:5969` | `func truncateForLog(...)` | ✅ |
| ai_plan_async_test.go:613 | `api.go:6042-6058` | marshal 失败分支 | ✅ |
| ai_plan_async_test.go:614 | `api.go:5974-5980 → 6042-6058` | 历史修正记录 | ✅ |
| ai_plan_async_test.go:1041 | `api.go:6001` | `panicMsg := truncateForLog(...)` | ✅ |
| ai_plan_async_test.go:1042 | `api.go:5992` | `log.Printf("runAIPlanGeneration panic...")` | ✅ |
| ai_plan_async_test.go:1050 | `api.go:5992` | 同上 | ✅ |
| ai_plan_shutdown_test.go:282 | `api.go:6042-6058` | marshal 失败分支 | ✅ |
| ai_plan_shutdown_test.go:307 | `api.go:6029-6034 → 6042-6058` | 历史修正记录 | ✅ |
| ai_plan_shutdown_test.go:378 | `api.go:6053` | `marshalErrMsg := truncateForLog(...)` | ✅ |
| ai_plan_shutdown_test.go:465 | `api.go:5986-6064` | runAIPlanGeneration 函数体 | ✅ |

**非 v5.28 改动范围（export_cancel_v515_test.go）— 3 处既有瑕疵**：

| 文件:行 | 引用 | api.go 实际内容 | 瑕疵类型 |
|--------|------|----------------|---------|
| export_cancel_v515_test.go:699 | `api.go:1477-1585` | 1477=cancelCh 注册，1494=goroutine 启动，1585=failed case 注释 | ⚠️ 范围不精确（起点早于 goroutine，终点在 goroutine 内部） |
| export_cancel_v515_test.go:850 | `api.go:1510-1517 isCancelled` | 1510-1517 实为 `defer recover()` 块，**非 isCancelled** | ⚠️ **引用错误**（isCancelled 实际在 1528-1535） |
| export_cancel_v515_test.go:874 | `api.go:1528-1530 短路逻辑` | 1528-1530 实为 isCancelled 函数定义（select 语句），短路调用在 1546-1548 | ⚠️ 引用不精确（描述「短路逻辑」但指向函数定义） |

**处置建议**：

- 这 3 处瑕疵位于 `export_cancel_v515_test.go`，**不在 v5.28 本轮 4 文件改动范围内**
- 瑕疵为 v5.20 时期遗留（export v5.15 测试在 v5.20 引入），非 v5.28 引入
- 建议 defer v5.29+ 评估时一并修正（将 `api.go:1510-1517 isCancelled` 改为 `api.go:1528-1535 isCancelled 定义`，`api.go:1528-1530 短路逻辑` 改为 `api.go:1546-1548 短路调用`，`api.go:1477-1585` 收窄为 `api.go:1494-1599`）
- **不阻塞 v5.28 tag**

**结论**：v5.28 改动范围内 11 处 api.go 引用全部正确；3 处既有瑕疵非本轮引入，defer 评估。

### §4.8 注释中文文案准确性 — ✅ 通过

逐条核对 v5.28 新增/修改注释的中文文案与代码行为：

| 文件:行 | 注释文案 | 代码行为 | 核验 |
|--------|---------|---------|------|
| shutdown_test.go:461 | 「已知限制标记 N/A——不解析字符串字面量中的 `/* */`」 | helper 不解析字符串字面量，遇 `"/* fake */"` 误跳过 | ✅ 准确 |
| shutdown_test.go:465 | 「runAIPlanGeneration 函数体实际无此模式」 | api.go:5986-6064 无字符串字面量含 `/* */` | ✅ 准确 |
| shutdown_test.go:474 | 「计数逻辑提取为 countShutdownCtxAndUpdateCalls helper」 | helper 已提取（行 499-524） | ✅ 准确 |
| shutdown_test.go:498 | 「runAIPlanGeneration 实际无此模式，可接受」 | 同上 | ✅ 准确 |
| shutdown_test.go:535 | 「字符串字面量含 `/* */` → 状态机误跳过该行」 | 场景 5 验证此行为（codeCount=2） | ✅ 准确 |
| async_test.go:272 | 「与正常错误路径（行 6024-6032）的 500 字符截断保持一致」 | 6024-6032 为 LLM 错误路径截断 | ✅ 准确 |
| async_test.go:613 | 「验证 runAIPlanGeneration (api.go:6042-6058) 的 marshal 失败分支」 | 6042-6058 为 marshal 失败分支 | ✅ 准确 |

**结论**：✅ 全部中文文案准确描述代码行为，无误导性措辞。

---

## §5 与 v5.27 基线对比

| 维度 | v5.27 基线 | v5.28 实测 | 变化 |
|------|-----------|-----------|------|
| P0 | 0 | 0 | 持平 |
| P1 | 0 | 0 | 持平 |
| P2（本维度登记） | 0 | 0 | 持平 |
| v5.25 P2-DOC-NEW-1 状态 | defer v5.28+ | ✅ 已修正（api.go:5969） | 收尾 |
| v5.25 P2-DOC-NEW-2 状态 | defer v5.28+ | ✅ 已修正（api.go:6042-6058 + 行 6024-6032） | 收尾 |
| 既有瑕疵（export_cancel_v515_test.go） | 未登记 | 3 项（defer v5.29+） | 新发现（非 v5.28 引入） |

### 5.1 v5.27 defer 项收尾状态

| v5.27 defer ID | 文件:行 | v5.28 状态 |
|---------------|---------|-----------|
| v5.25 P2-DOC-NEW-1 | `ai_plan_async_test.go:351`（现 363）`5985-5986` | ✅ 已修正为 `api.go:5969` |
| v5.25 P2-DOC-NEW-2 | `ai_plan_async_test.go:601`（现 613-614）`5974-5980` | ✅ 已修正为 `api.go:6042-6058` |
| v5.25 P2-DOC-NEW-2 (新发现) | `ai_plan_async_test.go:272` `5996-5998` | ✅ 已修正为 `行 6024-6032` |

**注**：v5.27 基线仅登记 2 处过时引用（P2-DOC-NEW-1/2），v5.28 实际修正 3 处（含新发现的 `5996-5998`）。3 处修正全部正确。

---

## §6 PWA / 文档同步状态审核

### 6.1 阶段 10 待同步清单

| 文件 | 当前版本 | 目标版本 | 状态 |
|------|---------|---------|------|
| `web/public/sw.js` | `v5.28-pwa-20260722` | `v5.28-pwa-20260722` | ✅ 已同步 |
| `web/src/pwa.test.ts` | allowedPrefixes 首项 `v5.28-pwa-` | 追加 `v5.28-pwa-` | ✅ 已同步 |
| `CHANGELOG.md` | （阶段 10 待执行） | 追加 `[v5.28]` | ⏳ 阶段 10 |
| `AGENTS.md` | （阶段 10 待执行） | 升级版本号 | ⏳ 阶段 10 |
| `CLAUDE.md` | （阶段 10 待执行） | 升级版本号 | ⏳ 阶段 10 |
| `docs/superpowers/plans/README.md` | （阶段 10 待执行） | 升级版本号 | ⏳ 阶段 10 |

### 6.2 审核结论

- PWA sw.js + pwa.test.ts 已同步 ✅
- 其余 4 项阶段 10 待同步，不阻塞 v5.28 tag

---

## §7 结论

### 7.1 总体评估

v5.28 文档/UI 一致性维度本轮 4 个文件改动审核结果：

- **ai_plan_shutdown_test.go P2-V27-CORR-1 已知限制注释** ✅ 行号引用正确，限制描述准确
- **ai_plan_shutdown_test.go P2-V27-TC-1 helper 提取 + 边界测试** ✅ 提取干净，覆盖完整
- **ai_plan_async_test.go P2-DOC-NEW-2 行号修正（2 处）** ✅ 修正后行号全部指向 api.go 正确位置
- **sw.js CACHE_NAME 升级 v5.28-pwa-20260722** ✅ 与 pwa.test.ts allowedPrefixes 一致
- **pwa.test.ts allowedPrefixes 追加 v5.28-pwa-** ✅ 首项匹配 CACHE_NAME 前缀
- **全量扫描 api.go:\d+ 引用（14 处）** ✅ v5.28 改动范围内 11 处全部正确；3 处既有瑕疵非本轮引入

### 7.2 P0 / P1 / P2 计数

- **P0：0 项**（无阻塞发布问题）
- **P1：0 项**（无 tag 前必修问题）
- **P2：0 项**（v5.28 改动范围内无新发现；3 项 export_cancel_v515_test.go 既有瑕疵 defer v5.29+）

### 7.3 v5.28 tag 门槛

- **本轮文档/UI 一致性维度 0 P0 / 0 P1 / 0 P2**，不阻塞 v5.28 tag。
- **v5.27 defer 项（v5.25 P2-DOC-NEW-1/2）已全部收尾** ✅
- **阶段 10 待同步**（CHANGELOG [v5.28] / AGENTS-CLAUDE / 路线图 / PWA 已同步 2/6）不阻塞对抗审核 tag，但发布 tag 前必须完成。

### 7.4 验证通过项汇总

| 审核项 | 验证结果 |
|--------|---------|
| api.go:6042-6058 是 marshal 失败分支（含 marshal 调用 + 失败处理 + return） | ✅ 验证正确 |
| api.go:6024-6032 是正常错误路径（LLM 错误路径）500 字符截断 | ✅ 验证正确 |
| PWA sw.js CACHE_NAME `v5.28-pwa-20260722` 与 pwa.test.ts `v5.28-pwa-` 一致 | ✅ 一致 |
| P2-V27-CORR-1 已知限制注释准确描述状态机不解析字符串字面量 | ✅ 准确 |
| P2-V27-TC-1 helper 提取（countShutdownCtxAndUpdateCalls）逻辑完整 | ✅ 完整 |
| P2-V27-TC-1 边界测试（TestBlockCommentStateMachineStringLiteral）5 场景覆盖 | ✅ 完整 |
| v5.25 P2-DOC-NEW-1 行号修正（5985-5986 → 5969） | ✅ 正确 |
| v5.25 P2-DOC-NEW-2 行号修正（5974-5980 → 6042-6058） | ✅ 正确 |
| 新发现行号修正（5996-5998 → 6024-6032） | ✅ 正确 |
| 全量扫描 api.go:\d+（14 处）：v5.28 改动范围内 11 处全部正确 | ✅ 全部正确 |
| 注释中文文案准确描述代码行为（7 处核对） | ✅ 全部准确 |
| 版本号引用（v5.28 P2-V27-CORR-1 / P2-V27-TC-1 / P2-DOC-NEW-2） | ✅ 全部一致 |

### 7.5 不在审核范围

- **代码正确性 / 安全 / 性能 / 测试覆盖维度**：由其他 4 份分维度对抗审核报告覆盖。
- **阶段 10 文档同步执行**：本审核仅标注待同步清单，不执行同步。
- **export_cancel_v515_test.go 3 项既有瑕疵**：非 v5.28 引入，不在本轮 4 文件改动范围内，defer v5.29+ 评估。
- **v5.20-v5.27 已闭合 P0/P1 项**：不重新审核。

---

**审核人**：codex-engineering-workflows code-review-bugfix 子代理（文档/UI 一致性维度）

**审核时间**：2026-07-22

**报告路径**：`e:\Qin\ai\new_docket_cut\docs\review-v5.28-adversarial-docs-ui-drift.md`

**问题计数**：**0 P0 / 0 P1 / 0 P2**（v5.28 改动范围内无新发现文档/UI 一致性问题；3 项 export_cancel_v515_test.go 既有瑕疵 defer v5.29+），不阻塞 v5.28 tag
