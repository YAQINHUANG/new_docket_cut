# v5.29 对抗审核报告 — 文档/UI 一致性维度

- **报告版本**：v1
- **审核时间**：2026-07-23
- **审核范围**：v5.29 本轮 2 个文件的改动（`internal/api/ai_plan_shutdown_test.go` / `web/src/pwa.test.ts`），含场景 6-8 追加 + 边界测试 + DOC-2 注释归因澄清 + allowedPrefixes 动态生成
- **审核维度**：文档/UI 一致性（参照 `docs/superpowers/audit-checklist.md` §2.5 文档/UI 一致性 checklist）
- **审核方法**：逐文件读取注释/测试名称/t.Run 名称；交叉验证 api.go 实际行号与注释引用一致性；评估 DOC-2 注释归因准确性；核实 allowedPrefixes 动态生成注释清晰度
- **审核人**：v5.29 文档/UI 一致性维度对抗审核员
- **结果汇总**：**0 P0 / 0 P1 / 1 P2**（v5.29 本轮改动注释准确、测试名称清晰、DOC-2 归因正确；发现 1 项 P2：pwa.test.ts `currentVersion = 28` 与 sw.js CACHE_NAME 存在隐式耦合，需每版手动同步）

---

## §1 审核范围

### 1.1 v5.29 文档/UI 一致性维度本轮改动清单

依据任务交接，本轮 v5.29 文档/UI 一致性维度审核 2 个文件、2 类改动：

| ID | 文件 | 改动类型 | 任务来源 |
|----|------|---------|---------|
| P2-V28-TC-1 | `internal/api/ai_plan_shutdown_test.go:584-610` | 追加场景 6-8（代码+行内块注释组合已知限制） | v5.28 defer |
| P2-V28-TC-2 | `internal/api/ai_plan_shutdown_test.go:612-652` | 新增 4 个基本边界测试（t.Run） | v5.28 defer |
| DOC-2 归因澄清 | `internal/api/ai_plan_shutdown_test.go:466-467` | DOC-2 注释修改，区分两种回归捕获路径 | v5.29 新增 |
| P2-V28-TC-3 | `web/src/pwa.test.ts:104-119` | allowedPrefixes 改为动态生成最近 5 个版本 | v5.28 defer |

### 1.2 v5.28 基线对照

- **基线报告**：`docs/review-v5.28-adversarial-docs-ui-drift.md`（0 P0 / 0 P1 / 0 P2）
- **v5.28 既有瑕疵**（`export_cancel_v515_test.go` 3 项行号引用）：v5.28 报告标注 defer v5.29+，**本轮未修正**——详见 §4.6

### 1.3 本轮审核边界

- **审核代码注释中的版本号/行号/文件路径一致性**
- **特别审核**：DOC-2 注释归因是否准确区分「函数体变更」vs「状态机逻辑变更」的回归捕获
- **特别审核**：allowedPrefixes 动态生成注释是否清晰说明「保留最近 5 个版本」策略
- **不审核生产代码变更**：本轮无生产代码变更（仅测试代码 + 注释）

---

## §2 审核方法

1. **逐文件读取**：Read `ai_plan_shutdown_test.go` 全文（653 行）+ `pwa.test.ts` 全文（147 行）+ `sw.js` 前 20 行 + `api.go:5980-6069`
2. **行号引用核实**：逐一验证注释中引用的 `api.go:NNNN-NNNN` / `api.go:NNNN` 是否指向 api.go 当前正确位置
3. **全量扫描**：Grep `api\.go:\d+` 在所有 `internal/api/*_test.go` 文件中，定位全部 15 处引用
4. **PWA 一致性**：核对 `sw.js:14` CACHE_NAME 前缀 `v5.28-pwa-` 是否在 `pwa.test.ts` 动态生成的 allowedPrefixes 范围内
5. **注释文案准确性**：核对中文注释描述（如「已知限制」「状态机误跳过整行」「保留最近 5 个版本」）与代码实际行为是否一致
6. **DOC-2 归因准确性**：评估修改后的注释是否准确区分两种回归捕获路径

---

## §3 审核结果

### §3.1 P0 问题（阻塞 tag）

**无。**

### §3.2 P1 问题（tag 前必修，配套回归测试）

**无。**

### §3.3 P2 问题（快速修复或 defer）

**1 项（pwa.test.ts currentVersion 隐式耦合）。**

> P2-V29-DOC-1：`pwa.test.ts:107` `currentVersion = 28` 与 `sw.js:14` CACHE_NAME 版本号存在隐式耦合，需每版手动同步——详见 §4.5。

---

## §4 详细审核记录

### §4.1 场景 6-8 注释准确性 — ✅ 通过

**代码位置**：`internal/api/ai_plan_shutdown_test.go:584-610`

**场景 6（行 588-594）— 代码后跟行内块注释**：
- 输入：`s.shutdownCtx.Err() /* trailing comment */`
- 注释：「期望：0（状态机因含 /* 跳过整行，已知限制）」
- 核实：helper 逻辑 line 511 `strings.Contains(trimmedLine, "/*")` → true → line 515 `continue` 跳过整行 ✅
- 测试名称：无独立 t.Run，作为主测试体内场景 ✅

**场景 7（行 596-602）— 行内块注释后跟代码**：
- 输入：`/* leading */ s.shutdownCtx.Err()`
- 注释：「期望：0（状态机因含 /* 跳过整行，已知限制）」
- 核实：同行含 `/*` → 跳过整行 ✅
- 测试名称：清晰 ✅

**场景 8（行 604-610）— 多个行内块注释夹代码**：
- 输入：`/* a */ s.shutdownCtx.Err() /* b */`
- 注释：「期望：0（状态机因含 /* 跳过整行，已知限制）」
- 核实：同行含 `/*` → 跳过整行 ✅
- 测试名称：清晰 ✅

**「已知限制」标记一致性**：
- 场景 6-8 注释均含「已知限制」标记 ✅
- 行 586 注释说明「runAIPlanGeneration 实际无此模式（api.go:5986-6064 无 code /* comment */ 形式），可接受」 ✅
- 行号引用 `api.go:5986-6064`：line 5986 = `func (s *server) runAIPlanGeneration(` 函数声明，line 6064 = 函数闭合 `}` ✅ 范围正确

**结论**：✅ 场景 6-8 注释准确描述状态机行为，「已知限制」标记清晰，行号引用正确。

### §4.2 4 个边界测试 t.Run 名称清晰度 — ✅ 通过

**代码位置**：`internal/api/ai_plan_shutdown_test.go:612-652`

| t.Run 名称 | 行号 | 输入 | 期望 | 核验 |
|------------|------|------|------|------|
| `"empty string"` | 613-618 | `""` | (0,0) | ✅ 名称清晰描述输入 |
| `"pure comments"` | 620-631 | 纯注释（单行+多行块） | (0,0) | ✅ 名称清晰描述输入 |
| `"unclosed block comment"` | 633-642 | `/* unclosed` + 代码 | (0,0) | ✅ 名称清晰描述边界条件 |
| `"no target literals"` | 644-652 | 纯代码（无目标字面量） | (0,0) | ✅ 名称清晰描述输入 |

**t.Run 名称质量评估**：
- 全部 4 个名称使用英文小写 + 空格分隔，符合 Go t.Run 命名惯例 ✅
- 名称准确描述测试输入特征（空字符串 / 纯注释 / 未闭合块注释 / 无目标字面量）✅
- 每个 t.Run 内含注释说明期望值理由（如 line 638「状态机进入块注释模式后直到函数体结束仍未闭合」）✅

**结论**：✅ 4 个 t.Run 名称清晰，注释完整。

### §4.3 DOC-2 注释归因准确性 — ✅ 通过

**代码位置**：`internal/api/ai_plan_shutdown_test.go:466-467`

**修改后注释内容**：
```
//   回归捕获：若函数体引入此类模式导致 count<4，TestShutdownCtxCheckAllFourPaths 会捕获；
//   若状态机逻辑变更（如新增字符串感知），TestBlockCommentStateMachineStringLiteral 场景 5 期望值会失配。
```

**归因准确性评估**：

| 回归路径 | 注释描述 | 实际捕获机制 | 核验 |
|---------|---------|------------|------|
| 函数体变更 | 「若函数体引入此类模式导致 count<4」 | `TestShutdownCtxCheckAllFourPaths` 断言 `codeCount >= 4`，若函数体引入 `str := "/* fake */s.shutdownCtx.Err()"` 导致状态机误跳过、count 偏低 → 断言失败 | ✅ 准确 |
| 状态机逻辑变更 | 「若状态机逻辑变更（如新增字符串感知）」 | `TestBlockCommentStateMachineStringLiteral` 场景 5 期望 `limitCodeCount == 2`，若状态机新增字符串感知支持、正确解析字符串内 `/* */` → count 变为 3 → 期望失配 | ✅ 准确 |

**两种路径区分清晰度**：
- 「函数体变更」→ 影响 `TestShutdownCtxCheckAllFourPaths` 的 `>= 4` 断言 ✅
- 「状态机逻辑变更」→ 影响 `TestBlockCommentStateMachineStringLiteral` 场景 5 的 `== 2` 期望 ✅
- 两条路径指向不同测试函数、不同断言，归因清晰无歧义 ✅

**结论**：✅ DOC-2 注释归因准确区分两种回归捕获路径，措辞无误导。

### §4.4 allowedPrefixes 动态生成注释清晰度 — ✅ 通过（含 P2 观察）

**代码位置**：`web/src/pwa.test.ts:104-119`

**注释内容**：
- 行 104：`// v5.29 P2-V28-TC-3: allowedPrefixes 改为动态生成最近 5 个版本，自动清理旧版本，防止列表无限膨胀。`
- 行 106：`// v5.29 P2-V28-TC-3: 动态生成最近 5 个版本前缀（当前 v5.24-v5.28），自动清理旧版本`
- 行 108：`const keepRecent = 5; // 保留最近 5 个版本`
- 行 114：`// 验证 allowedPrefixes 长度不超过 keepRecent（防回归）`

**注释清晰度评估**：
- 「动态生成最近 5 个版本」✅ 清晰说明策略
- 「当前 v5.24-v5.28」✅ 明确当前范围
- 「自动清理旧版本，防止列表无限膨胀」✅ 说明设计动机
- 「保留最近 5 个版本」✅ 行内注释清晰

**代码行为核实**：
```typescript
const currentVersion = 28; // 当前版本号（v5.28）
const keepRecent = 5;
const allowedPrefixes = Array.from({ length: keepRecent }, (_, i) => `v5.${currentVersion - i}-pwa-`);
```
- 生成结果：`["v5.28-pwa-", "v5.27-pwa-", "v5.26-pwa-", "v5.25-pwa-", "v5.24-pwa-"]` ✅
- sw.js CACHE_NAME = `v5.28-pwa-20260722`，前缀 `v5.28-pwa-` 在 allowedPrefixes 首项 ✅ 匹配
- 长度断言 `expect(allowedPrefixes.length).toBe(keepRecent)` ✅ 防回归

**P2 观察（P2-V29-DOC-1）**：
- `currentVersion = 28` 与 `sw.js:14` CACHE_NAME 版本号 `v5.28-pwa-20260722` 存在**隐式耦合**
- v5.29 发版时，sw.js CACHE_NAME 将升级为 `v5.29-pwa-YYYYMMDD`，但 `currentVersion` 不会自动更新，需手动改为 29
- 若忘记同步，测试会因 `allowedPrefixes` 范围 `v5.25-v5.29` 不含 `v5.28-pwa-` 而失败——**测试会报错但不会静默通过**，因此是 P2 而非 P1
- 此耦合是「动态生成」方案的固有代价：用「每版更新 currentVersion」替代「每版追加列表项」，维护量减少但耦合点转移
- **处置建议**：不阻塞 v5.29 tag，defer 评估。可考虑在 sw.js 注释中增加「同步更新 pwa.test.ts currentVersion」提示

**结论**：✅ 注释清晰说明「保留最近 5 个版本」策略；⚠️ 发现 1 项 P2 隐式耦合（详见 §3.3）。

### §4.5 PWA sw.js 与 pwa.test.ts 版本号一致性 — ✅ 通过

**核实项**：

| 文件 | 行号 | 内容 | 核验 |
|------|------|------|------|
| `web/public/sw.js` | 14 | `const CACHE_NAME = 'v5.28-pwa-20260722';` | ✅ 当前版本 |
| `web/src/pwa.test.ts` | 107-109 | `currentVersion = 28; keepRecent = 5;` 动态生成 `v5.24-pwa-` ~ `v5.28-pwa-` | ✅ 首项为 `v5.28-pwa-` |

**一致性验证**：
- sw.js CACHE_NAME 前缀 `v5.28-pwa-` 在 pwa.test.ts 动态生成的 allowedPrefixes 范围内（首项）✅
- 旧版本漂移排除断言（line 117-119）仍排除 `v5.6-pwa-` / `v2.9-pwa-` / `v5.5-pwa-` ✅
- allowedPrefixes 长度 = 5 = keepRecent ✅

**结论**：✅ PWA 版本号一致，sw.js CACHE_NAME 在动态 allowedPrefixes 范围内。

### §4.6 全量扫描 api.go:\d+ 引用 — ⚠️ 既有瑕疵延续（非 v5.29 引入）

**扫描方法**：Grep `api\.go:\d+` 在所有 `internal/api/*_test.go` 文件中，共定位 15 处引用。

**v5.29 改动范围内（ai_plan_shutdown_test.go）— 6 处全部正确**：

| 文件:行 | 引用 | api.go 实际位置 | 核验 |
|--------|------|----------------|------|
| ai_plan_shutdown_test.go:282 | `api.go:6042-6058` | marshal 失败分支 | ✅ |
| ai_plan_shutdown_test.go:307 | `api.go:6029-6034 → 6042-6058` | 历史修正记录 | ✅ |
| ai_plan_shutdown_test.go:378 | `api.go:6053` | `marshalErrMsg := truncateForLog(...)` | ✅ |
| ai_plan_shutdown_test.go:379 | `api.go:6031 → 6053` | 历史修正记录 | ✅ |
| ai_plan_shutdown_test.go:465 | `api.go:5986-6064` | runAIPlanGeneration 函数体 | ✅ |
| ai_plan_shutdown_test.go:586 | `api.go:5986-6064` | runAIPlanGeneration 函数体 | ✅ |

**非 v5.29 改动范围（export_cancel_v515_test.go）— 3 项既有瑕疵延续**：

| 文件:行 | 引用 | 瑕疵类型 | v5.28 报告处置 |
|--------|------|---------|---------------|
| export_cancel_v515_test.go:699 | `api.go:1477-1585` | 范围不精确 | defer v5.29+ |
| export_cancel_v515_test.go:850 | `api.go:1510-1517 isCancelled` | 引用错误（实为 defer recover 块） | defer v5.29+ |
| export_cancel_v515_test.go:874 | `api.go:1528-1530 短路逻辑` | 引用不精确（描述短路但指向函数定义） | defer v5.29+ |

**处置建议**：
- 3 处瑕疵位于 `export_cancel_v515_test.go`，非 v5.29 引入，v5.28 报告已标注 defer v5.29+
- 本轮任务交接未包含此 3 处修正，建议继续 defer 或单独评估
- **不阻塞 v5.29 tag**

**结论**：v5.29 改动范围内 6 处 api.go 引用全部正确；3 处既有瑕疵延续（v5.28 defer 项）。

### §4.7 注释中文文案准确性 — ✅ 通过

逐条核对 v5.29 新增/修改注释的中文文案与代码行为：

| 文件:行 | 注释文案 | 代码行为 | 核验 |
|--------|---------|---------|------|
| shutdown_test.go:466 | 「若函数体引入此类模式导致 count<4，TestShutdownCtxCheckAllFourPaths 会捕获」 | 主测试断言 codeCount >= 4，count<4 时失败 | ✅ 准确 |
| shutdown_test.go:467 | 「若状态机逻辑变更（如新增字符串感知），场景 5 期望值会失配」 | 场景 5 期望 limitCodeCount == 2，修复后变为 3 → 失配 | ✅ 准确 |
| shutdown_test.go:536-537 | 「代码+行内块注释组合 → 状态机因行含 /* 跳过整行」 | helper line 511-515 遇 /* 即 continue 跳过整行 | ✅ 准确 |
| shutdown_test.go:586 | 「runAIPlanGeneration 实际无此模式（api.go:5986-6064 无 code /* comment */ 形式）」 | api.go:5986-6064 函数体无行内块注释 + 代码组合 | ✅ 准确 |
| shutdown_test.go:591 | 「期望：0（状态机因含 /* 跳过整行，已知限制）」 | 场景 6 输入含 /* → 跳过整行 → count=0 | ✅ 准确 |
| shutdown_test.go:599 | 「期望：0（状态机因含 /* 跳过整行，已知限制）」 | 场景 7 输入含 /* → 跳过整行 → count=0 | ✅ 准确 |
| shutdown_test.go:607 | 「期望：0（状态机因含 /* 跳过整行，已知限制）」 | 场景 8 输入含 /* → 跳过整行 → count=0 | ✅ 准确 |
| pwa.test.ts:104 | 「allowedPrefixes 改为动态生成最近 5 个版本，自动清理旧版本，防止列表无限膨胀」 | Array.from 生成 5 个版本前缀 | ✅ 准确 |
| pwa.test.ts:106 | 「动态生成最近 5 个版本前缀（当前 v5.24-v5.28）」 | currentVersion=28, keepRecent=5 → v5.24~v5.28 | ✅ 准确 |
| pwa.test.ts:108 | 「保留最近 5 个版本」 | keepRecent = 5 | ✅ 准确 |

**结论**：✅ 全部中文文案准确描述代码行为，无误导性措辞。

---

## §5 与 v5.28 基线对比

| 维度 | v5.28 基线 | v5.29 实测 | 变化 |
|------|-----------|-----------|------|
| P0 | 0 | 0 | 持平 |
| P1 | 0 | 0 | 持平 |
| P2（本维度登记） | 0 | 1（P2-V29-DOC-1） | +1 |
| 既有瑕疵（export_cancel_v515_test.go） | 3 项（defer v5.29+） | 3 项（延续，未修正） | 延续 |

### 5.1 v5.28 defer 项收尾状态

| v5.28 defer ID | 文件:行 | v5.29 状态 |
|---------------|---------|-----------|
| export_cancel_v515_test.go:699 `api.go:1477-1585` | 范围不精确 | ⏳ 延续（未修正） |
| export_cancel_v515_test.go:850 `api.go:1510-1517 isCancelled` | 引用错误 | ⏳ 延续（未修正） |
| export_cancel_v515_test.go:874 `api.go:1528-1530 短路逻辑` | 引用不精确 | ⏳ 延续（未修正） |

**注**：v5.28 报告标注 defer v5.29+ 的 3 处瑕疵，本轮任务交接未包含修正，建议继续 defer 或单独评估。

---

## §6 PWA / 文档同步状态审核

### 6.1 阶段 10 待同步清单

| 文件 | 当前版本 | 目标版本 | 状态 |
|------|---------|---------|------|
| `web/public/sw.js` | `v5.28-pwa-20260722` | `v5.29-pwa-YYYYMMDD` | ⏳ 阶段 10 |
| `web/src/pwa.test.ts` | currentVersion=28 | currentVersion=29 | ⏳ 阶段 10（P2-V29-DOC-1） |
| `CHANGELOG.md` | （阶段 10 待执行） | 追加 `[v5.29]` | ⏳ 阶段 10 |
| `AGENTS.md` | （阶段 10 待执行） | 升级版本号 | ⏳ 阶段 10 |
| `CLAUDE.md` | （阶段 10 待执行） | 升级版本号 | ⏳ 阶段 10 |
| `docs/superpowers/plans/README.md` | （阶段 10 待执行） | 升级版本号 | ⏳ 阶段 10 |

### 6.2 审核结论

- PWA sw.js + pwa.test.ts 待阶段 10 同步 ⏳
- pwa.test.ts `currentVersion` 需与 sw.js CACHE_NAME 同步更新（P2-V29-DOC-1）
- 其余 4 项阶段 10 待同步，不阻塞 v5.29 tag

---

## §7 结论

### 7.1 总体评估

v5.29 文档/UI 一致性维度本轮 2 个文件改动审核结果：

- **ai_plan_shutdown_test.go 场景 6-8 已知限制注释** ✅ 准确描述状态机行为，行号引用正确
- **ai_plan_shutdown_test.go 4 个边界测试 t.Run 名称** ✅ 名称清晰，覆盖完整
- **ai_plan_shutdown_test.go DOC-2 注释归因澄清** ✅ 准确区分两种回归捕获路径
- **pwa.test.ts allowedPrefixes 动态生成注释** ✅ 清晰说明「保留最近 5 个版本」策略
- **PWA sw.js 与 pwa.test.ts 版本号一致性** ✅ CACHE_NAME 在动态 allowedPrefixes 范围内
- **全量扫描 api.go:\d+ 引用（15 处）** ✅ v5.29 改动范围内 6 处全部正确；3 处既有瑕疵延续

### 7.2 P0 / P1 / P2 计数

- **P0：0 项**（无阻塞发布问题）
- **P1：0 项**（无 tag 前必修问题）
- **P2：1 项**（P2-V29-DOC-1：pwa.test.ts `currentVersion = 28` 与 sw.js CACHE_NAME 隐式耦合，需每版手动同步）

### 7.3 v5.29 tag 门槛

- **本轮文档/UI 一致性维度 0 P0 / 0 P1 / 1 P2**，P2 为隐式耦合观察项，不阻塞 v5.29 tag。
- **v5.28 defer 项（export_cancel_v515_test.go 3 项既有瑕疵）延续**，未修正，建议继续 defer。
- **阶段 10 待同步**（sw.js / pwa.test.ts currentVersion / CHANGELOG / AGENTS-CLAUDE / 路线图）不阻塞对抗审核 tag，但发布 tag 前必须完成。

### 7.4 验证通过项汇总

| 审核项 | 验证结果 |
|--------|---------|
| 场景 6-8 注释准确描述「状态机因行含 /* 跳过整行」已知限制 | ✅ 验证正确 |
| 场景 6-8 行号引用 api.go:5986-6064 指向 runAIPlanGeneration 函数体 | ✅ 验证正确 |
| 4 个 t.Run 名称（empty string / pure comments / unclosed block comment / no target literals）清晰 | ✅ 验证清晰 |
| DOC-2 注释归因区分「函数体变更 → TestShutdownCtxCheckAllFourPaths」vs「状态机逻辑变更 → 场景 5 期望值失配」 | ✅ 验证准确 |
| allowedPrefixes 动态生成注释说明「保留最近 5 个版本」策略 | ✅ 验证清晰 |
| PWA sw.js CACHE_NAME `v5.28-pwa-20260722` 在 pwa.test.ts 动态 allowedPrefixes 范围内 | ✅ 验证一致 |
| 全量扫描 api.go:\d+（15 处）：v5.29 改动范围内 6 处全部正确 | ✅ 全部正确 |
| 注释中文文案准确描述代码行为（10 处核对） | ✅ 全部准确 |
| 版本号引用（v5.29 P2-V28-TC-1/TC-2/TC-3） | ✅ 全部一致 |

### 7.5 P2 问题详情

**P2-V29-DOC-1：pwa.test.ts `currentVersion` 与 sw.js CACHE_NAME 隐式耦合**

- **位置**：`web/src/pwa.test.ts:107` `const currentVersion = 28;`
- **耦合对象**：`web/public/sw.js:14` `const CACHE_NAME = 'v5.28-pwa-20260722';`
- **问题**：v5.29 发版时 sw.js CACHE_NAME 升级为 `v5.29-pwa-YYYYMMDD`，但 `currentVersion` 不会自动更新，需手动改为 29
- **影响**：若忘记同步，测试会报错（allowedPrefixes 范围 v5.25-v5.29 不含 v5.28-pwa-），**不会静默通过**
- **处置**：defer，不阻塞 v5.29 tag。可考虑在 sw.js 注释中增加「同步更新 pwa.test.ts currentVersion」提示

### 7.6 不在审核范围

- **代码正确性 / 安全 / 性能 / 测试覆盖维度**：由其他分维度对抗审核报告覆盖。
- **阶段 10 文档同步执行**：本审核仅标注待同步清单，不执行同步。
- **export_cancel_v515_test.go 3 项既有瑕疵**：非 v5.29 引入，v5.28 已标注 defer v5.29+，本轮未修正，建议继续 defer。
- **v5.20-v5.28 已闭合 P0/P1 项**：不重新审核。

---

**审核人**：v5.29 文档/UI 一致性维度对抗审核员

**审核时间**：2026-07-23

**报告路径**：`e:\Qin\ai\new_docket_cut\docs\review-v5.29-adversarial-docs-ui-drift.md`

**问题计数**：**0 P0 / 0 P1 / 1 P2**（P2-V29-DOC-1：pwa.test.ts currentVersion 隐式耦合，defer），不阻塞 v5.29 tag
