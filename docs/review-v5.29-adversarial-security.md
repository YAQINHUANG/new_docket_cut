# v5.29 安全维度对抗审核报告

- **版本**：v5.29（仅测试代码 + 注释 + PWA 测试策略变更，无生产代码逻辑变更）
- **审核维度**：安全（参照 `docs/superpowers/audit-checklist.md` §2.1 安全维度 5 项）
- **审核方法**：静态代码审查 + 状态机失效模式推演 + PWA 测试策略变更安全性分析 + 测试代码敏感信息扫描
- **审核范围**：v5.29 本轮实际改动的 2 项文件（详见 §1.1）
- **审核人**：对抗审核员（安全维度）
- **审核时间**：2026-07-23
- **结果汇总**：**0 P0 / 0 P1 / 0 P2**

---

## §1 审核范围

### §1.1 v5.29 修改文件清单（2 项）

| # | 文件 | 改动核心 | 关联登记 | 类型 |
|---|------|---------|---------|------|
| 1 | `internal/api/ai_plan_shutdown_test.go` | 追加场景 6-8（代码+行内块注释组合已知限制验证）+ 基本边界测试（空字符串/纯注释/未闭合块注释/无目标字面量） | P2-V28-TC-1 / P2-V28-TC-2 | 测试代码 |
| 2 | `web/src/pwa.test.ts` | allowedPrefixes 从硬编码数组改为动态生成最近 5 个版本（`Array.from` + `currentVersion - i`），自动清理旧版本防止列表无限膨胀 | P2-V28-TC-3 | 前端测试 |

### §1.2 安全维度审核重点

1. 场景 6-8 新增测试是否泄露内部实现细节或敏感信息
2. 基本边界测试（空字符串/纯注释/未闭合块注释）是否引入路径穿越或注入风险
3. `countShutdownCtxAndUpdateCalls` helper 在新增场景下行为是否安全（fail-closed 方向）
4. allowedPrefixes 动态生成策略是否引入测试绕过风险（如 currentVersion 漂移）
5. PWA 测试策略变更是否影响缓存安全性验证

---

## §2 审核方法

### §2.1 静态代码审查

- 逐行审查 `internal/api/ai_plan_shutdown_test.go:584-652`（场景 6-8 + 基本边界测试）
- 逐行审查 `web/src/pwa.test.ts:104-120`（allowedPrefixes 动态生成 + keepRecent 约束）

### §2.2 状态机失效模式扩展分析

v5.29 新增场景 6-8 验证代码+行内块注释组合的已知限制：

| 场景 | 输入模式 | 状态机行为 | 计数影响 | 测试判定影响 |
|------|---------|-----------|---------|-------------|
| 场景 6 | `code /* trailing */` | 行含 `/*` → continue 跳过整行 | 该行字面量不计入 codeCount | **偏低（假红）**：count < 4 触发 Fatalf |
| 场景 7 | `/* leading */ code` | 行含 `/*` → continue 跳过整行 | 该行字面量不计入 codeCount | **偏低（假红）**：count < 4 触发 Fatalf |
| 场景 8 | `/* a */ code /* b */` | 行含 `/*` → continue 跳过整行 | 该行字面量不计入 codeCount | **偏低（假红）**：count < 4 触发 Fatalf |

**安全分析**：场景 6-8 的失效方向与场景 5 一致，均为 **fail-closed（失败即报错）**。状态机误跳过导致 count 偏低 → `TestShutdownCtxCheckAllFourPaths` 断言 `codeCount < 4` 时 `t.Fatalf`，任何 count 偏低都会被立即捕获为测试失败，不会让缺失 shutdownCtx 检查的代码假绿通过。

**结论**：场景 6-8 已知限制的失效方向安全（fail-closed），不构成安全风险。`runAIPlanGeneration` 实际无 `code /* comment */` 形式（已通过源码审查确认，api.go:5986-6064 无此模式），限制标记 N/A 合理。

### §2.3 基本边界测试安全性分析

v5.29 新增 4 个基本边界测试（`t.Run` 子测试）：

| 边界场景 | 输入 | 期望输出 | 安全性 |
|---------|------|---------|--------|
| 空字符串 | `""` | `(0,0)` | ✅ 无风险：空输入不触发任何计数 |
| 纯注释函数体 | 仅含 `//` 和 `/* */` | `(0,0)` | ✅ 无风险：注释被正确跳过 |
| 未闭合块注释 | `/* unclosed` + 后续行 | `(0,0)` | ✅ 无风险：状态机进入 inBlockComment=true 后跳过所有后续行，count 偏低触发测试失败（fail-closed） |
| 无目标字面量代码 | 纯赋值语句 | `(0,0)` | ✅ 无风险：无目标字面量时计数为 0 |

**安全分析**：所有边界测试的期望输出均为 `(0,0)`，验证状态机在极端输入下的保守行为（不计数）。未闭合块注释场景的失效方向为 fail-closed（count 偏低 → 测试失败），不会假绿放行。

**结论**：基本边界测试无安全风险，验证状态机在极端输入下的保守行为。

### §2.4 PWA 测试策略变更安全性分析

v5.29 将 `allowedPrefixes` 从硬编码数组改为动态生成：

**旧实现**（v5.28）：
```typescript
const allowedPrefixes = ["v5.28-pwa-", "v5.27-pwa-", "v5.26-pwa-", "v5.25-pwa-", "v5.24-pwa-"];
```

**新实现**（v5.29）：
```typescript
const currentVersion = 28; // 当前版本号（v5.28）
const keepRecent = 5; // 保留最近 5 个版本
const allowedPrefixes = Array.from({ length: keepRecent }, (_, i) => `v5.${currentVersion - i}-pwa-`);
```

**安全性推演**：

| 检查点 | 旧实现 | 新实现 | 安全性 |
|--------|--------|--------|--------|
| 版本范围 | 固定 5 个版本（v5.24-v5.28） | 动态 5 个版本（v5.24-v5.28，currentVersion=28） | ✅ 等价：当前版本下生成相同列表 |
| 旧版本排除 | `not.toMatch(/v5\.6-pwa-/)` 等硬编码断言 | 同左（未改变） | ✅ 无变化：旧版本排除断言仍生效 |
| 列表膨胀防护 | 无（手动维护固定列表） | `keepRecent=5` 约束列表长度 | ✅ 改进：自动防止列表无限膨胀 |
| currentVersion 漂移风险 | N/A | 若 currentVersion 未随版本更新，allowedPrefixes 会指向旧版本 | ⚠️ **潜在风险但非安全漏洞**：测试会 fail（sw.js 版本号不在 allowedPrefixes 中），fail-closed 方向 |

**currentVersion 漂移风险详细分析**：

若未来发版时忘记更新 `currentVersion`（如 sw.js 升级到 v5.29 但 pwa.test.ts 仍 currentVersion=28）：
- allowedPrefixes 生成 `["v5.28-pwa-", "v5.27-pwa-", "v5.26-pwa-", "v5.25-pwa-", "v5.24-pwa-"]`
- sw.js 实际 CACHE_NAME 为 `v5.29-pwa-...`
- 测试断言 `matched` 期望 `true`，实际 `false` → **测试失败**

**失效方向**：fail-closed（测试失败 → 阻塞发布），而非 fail-open（假绿放行）。开发者会被迫更新 `currentVersion` 才能通过测试。

**结论**：PWA 测试策略变更为安全性改进（自动防止列表膨胀），currentVersion 漂移风险失效方向为 fail-closed，不构成安全漏洞。

### §2.5 测试代码敏感信息扫描

对 v5.29 改动的测试文件进行敏感信息 grep 扫描：

| 扫描模式 | 命中位置 | 风险评估 |
|---------|---------|---------|
| `password|passwd|pwd` | `[]byte("pw")`（测试密码字面量） | ✅ 无风险：`pw` 是测试用弱密码，配合 `bcrypt.GenerateFromPassword` 仅用于构造测试 fixture，非真实凭据 |
| `secret|token|api_key` | 无命中 | ✅ 无风险 |
| `username.*admin` | `auth.New("admin", string(hash))` | ✅ 无风险：`admin` 是测试用户名，非生产凭据 |
| `localhost|127\.0\.0\.1` | 无命中 | ✅ 无风险 |
| `BEGIN.*PRIVATE KEY` | 无命中 | ✅ 无风险 |
| 真实 LLM API key | 无命中（mockLLMClient 不含真实 key） | ✅ 无风险 |
| 文件系统绝对路径 | `filepath.Join(".", "api.go")`（相对路径） | ✅ 无风险：同包内相对路径读取，无路径穿越 |
| 场景 6-8 字符串字面量 | `/* trailing comment */` 等 | ✅ 无风险：纯注释文本，不含敏感信息 |

**结论**：测试代码无敏感信息泄露。

---

## §3 审核结果

### §3.1 P0 级问题（阻断发布）

**无 P0 级问题。**

### §3.2 P1 级问题（发布前必须修复）

**无 P1 级问题。**

### §3.3 P2 级问题（可 defer）

**无 P2 级问题。**

---

## §4 既有问题延续

### §4.1 v5.28 安全维度状态

v5.28 安全维度审核结果为 0 P0 / 0 P1 / 0 P2，无 defer 项。v5.29 无需承接 v5.28 安全 defer。

### §4.2 P2-V27-CORR-1 已知限制状态

v5.28 登记的 P2-V27-CORR-1（状态机不解析字符串字面量中 `/* */`）在 v5.29 通过场景 6-8 进一步验证了已知限制的边界行为。如 §2.2 分析，该限制的失效方向为 fail-closed，不构成安全风险，可接受现状。

### §4.3 P2-V28-TC-3 currentVersion 漂移风险

v5.29 新引入的 `currentVersion = 28` 硬编码存在漂移风险（如 §2.4 分析），但失效方向为 fail-closed（测试失败 → 阻塞发布），不构成安全漏洞。建议未来版本考虑从 sw.js 动态提取 currentVersion（如正则匹配 `CACHE_NAME`），但当前状态可接受。

---

## §5 结论

v5.29 安全维度审核结果：**0 P0 / 0 P1 / 0 P2**。

本轮改动为测试代码扩展 + PWA 测试策略变更，均未引入安全风险：

1. **场景 6-8 新增测试**：验证代码+行内块注释组合的已知限制，失效方向为 fail-closed（count 偏低 → 测试失败），不会让缺失 shutdownCtx 检查的代码假绿通过，安全可接受
2. **基本边界测试**：空字符串/纯注释/未闭合块注释/无目标字面量 4 个边界场景均验证状态机保守行为（不计数），未闭合块注释场景失效方向为 fail-closed，安全可接受
3. **PWA 测试策略变更**：allowedPrefixes 从硬编码改为动态生成最近 5 个版本，自动防止列表无限膨胀；currentVersion 漂移风险失效方向为 fail-closed（测试失败 → 阻塞发布），不构成安全漏洞
4. **敏感信息扫描**：测试代码无敏感信息泄露，场景 6-8 字符串字面量仅含纯注释文本
5. **既有问题延续**：P2-V27-CORR-1 已知限制在 v5.29 进一步验证，失效方向仍为 fail-closed；P2-V28-TC-3 currentVersion 漂移风险可接受现状

v5.29 可安全 tag。
