# v5.28 安全维度对抗审核报告

- **版本**：v5.28（v5.27 安全维度 0 P0/0 P1/0 P2 收尾后继续，仅测试代码重构 + 注释行号修正 + PWA 版本号标准升级，无生产代码变更）
- **审核维度**：安全（参照 `docs/superpowers/audit-checklist.md` §2.1 安全维度 5 项 + `security-and-hardening` 专项）
- **审核方法**：静态代码审查 + helper 提取行为等价性推演 + 注释块状态机失效模式分析 + PWA 缓存清理逻辑推演 + 测试代码敏感信息扫描；分级问题严格按 P0/P1/P2 输出代码位置、事实、影响、复现依据、修复建议、验证方法
- **审核范围**：v5.28 本轮实际改动的 4 项文件（详见 §1.1）
- **审核人**：对抗审核员（安全维度）
- **审核时间**：2026-07-22
- **结果汇总**：**0 P0 / 0 P1 / 0 P2**

---

## §1 审核范围

### §1.1 v5.28 修改文件清单（4 项）

| # | 文件 | 改动核心 | 关联登记 | 类型 |
|---|------|---------|---------|------|
| 1 | `internal/api/ai_plan_shutdown_test.go` | P2-V27-CORR-1：注释说明状态机不解析字符串字面量中 `/* */` 的已知限制（标记 N/A）；P2-V27-TC-1：将 `TestShutdownCtxCheckAllFourPaths` 内联计数逻辑提取为 `countShutdownCtxAndUpdateCalls` helper；新增 `TestBlockCommentStateMachineStringLiteral` 边界测试验证状态机对 `/* */` 各模式的计数行为 | P2-V27-CORR-1 / P2-V27-TC-1 | 测试代码 |
| 2 | `internal/api/ai_plan_async_test.go` | P2-DOC-NEW-2：修正 2 处注释行号引用（line 272: 行 5996-5998 → 行 6024-6032；line 612: api.go:5974-5980 → api.go:6042-6058） | P2-DOC-NEW-2 | 测试代码（纯注释） |
| 3 | `web/public/sw.js` | CACHE_NAME 从 `v5.27-pwa-20260722` 升级为 `v5.28-pwa-20260722` | 版本同步 | 生产代码（PWA） |
| 4 | `web/src/pwa.test.ts` | allowedPrefixes 数组头部追加 `"v5.28-pwa-"` | 版本同步 | 前端测试 |

### §1.2 安全维度审核重点

1. `countShutdownCtxAndUpdateCalls` helper 提取是否改变计数行为（导致安全测试假绿/假红）
2. 注释块状态机对字符串字面量 `/* */` 的已知限制是否有安全副作用（测试失效模式分析）
3. `TestBlockCommentStateMachineStringLiteral` 新增测试是否泄露内部实现细节或敏感信息
4. PWA CACHE_NAME 升级是否安全（旧缓存清理逻辑、版本退化方案、缓存中毒风险）
5. `pwa.test.ts` allowedPrefixes 追加是否引入测试绕过风险
6. 注释行号修正是否掩盖真实代码路径变化（如安全检查被移除但注释仍指向旧行号）

---

## §2 审核方法

### §2.1 静态代码审查

- 逐行审查 `internal/api/ai_plan_shutdown_test.go:461-575`（P2-V27-CORR-1 注释 + helper 提取 + 新增边界测试）
- 逐行审查 `internal/api/ai_plan_async_test.go:268-273` 与 `611-614`（2 处注释行号修正）
- 逐行审查 `web/public/sw.js:14`（CACHE_NAME 升级单行变更）+ 全文 `activate` 清理逻辑（line 25-37）
- 逐行审查 `web/src/pwa.test.ts:106-117`（allowedPrefixes 追加 + 旧版本排除断言）

### §2.2 helper 提取行为等价性推演

对比 `countShutdownCtxAndUpdateCalls` helper（line 499-524）与 v5.27 内联计数逻辑（已在 v5.27 审核中验证），逐行确认：

| 步骤 | v5.27 内联逻辑 | v5.28 helper | 等价性 |
|------|---------------|-------------|--------|
| 行拆分 | `strings.Split(funcBody, "\n")` | `strings.Split(funcBody, "\n")` | ✅ 一致 |
| 块注释状态机 | `inBlockComment` + `Contains "*/"` 退出 | `inBlockComment` + `Contains "*/"` 退出 | ✅ 一致 |
| 块注释进入 | `Contains "/*"` + 非 `Contains "*/"` | `Contains "/*"` + 非 `Contains "*/"` | ✅ 一致 |
| 单行注释跳过 | `HasPrefix(trimmedLine, "//")` | `HasPrefix(trimmedLine, "//")` | ✅ 一致 |
| shutdownCtx 计数 | `strings.Count(line, "s.shutdownCtx.Err()")` | `strings.Count(line, "s.shutdownCtx.Err()")` | ✅ 一致 |
| UpdateAIPlanResult 计数 | `strings.Count(line, "s.d.Store.UpdateAIPlanResult(")` | `strings.Count(line, "s.d.Store.UpdateAIPlanResult(")` | ✅ 一致 |

**结论**：helper 提取为纯重构，计数行为与 v5.27 内联逻辑完全等价，不改变安全测试 `TestShutdownCtxCheckAllFourPaths` 的判定语义（`codeCount >= 4` && `updateCount >= 4`）。

### §2.3 状态机失效模式分析

P2-V27-CORR-1 标记的已知限制：状态机不解析字符串字面量中的 `/* */`。失效模式推演：

| 场景 | 状态机行为 | 计数影响 | 测试判定影响 |
|------|-----------|---------|-------------|
| `str := "/* fake */s.shutdownCtx.Err()` | `Contains "/*"` 为 true + `Contains "*/"` 为 true → 跳过该行 | 该行字面量不计入 codeCount | **偏低（假红）**：若 runAIPlanGeneration 真含此模式，count < 4 触发 Fatalf，测试失败 |
| `str := "/* fake */"` 后续行含真实调用 | 同上跳过该行，但后续行不受影响 | 无影响 | 无影响 |
| `str := "/* unclosed` 后续行含真实调用 | 进入 inBlockComment=true，跳过后续所有行直到 `*/` | 多行被误跳过，count 严重偏低 | **偏低（假红）**：count < 4 触发 Fatalf |

**安全分析**：状态机误跳过导致 count 偏低 → 测试 **fail-closed（失败即报错）**，而非 **fail-open（假绿放行）**。`TestShutdownCtxCheckAllFourPaths` 断言 `codeCount < 4` 时 `t.Fatalf`，因此任何 count 偏低都会被立即捕获为测试失败，不会让缺失 shutdownCtx 检查的代码通过审核。

**结论**：已知限制的失效方向是安全的（fail-closed），不构成安全风险。`runAIPlanGeneration` 实际无字符串字面量含 `/* */` 的模式（已通过源码审查确认，api.go:5986-6064 全部为注释 + 代码调用），限制标记 N/A 合理。

### §2.4 PWA 缓存清理逻辑推演

CACHE_NAME 从 `v5.27-pwa-20260722` 升级为 `v5.28-pwa-20260722` 后，activate 事件清理逻辑（sw.js:25-37）推演：

| 缓存键状态 | otherKeys（非当前） | sort 后 | slice(0, -1) 删除 | 保留 |
|-----------|-------------------|---------|------------------|------|
| 升级前：仅 v5.27 | [] | [] | [] | v5.28（当前） |
| 升级后首次激活：v5.27 + v5.26 | [v5.27, v5.26] | [v5.26, v5.27] | [v5.26] | v5.28 + v5.27 |
| 多版本累积：v5.27 + v5.26 + v5.25 | [v5.27, v5.26, v5.25] | [v5.25, v5.26, v5.27] | [v5.25, v5.26] | v5.28 + v5.27 |

**安全分析**：
1. **缓存中毒防护**：动态资源（`/api/` `/files/` `/exports/`）走 NetworkOnly，绝不缓存（sw.js:68-71），CACHE_NAME 升级不影响此策略
2. **版本退化方案**：保留 v5.27 作为上一版本退化方案，旧页面懒加载 chunk 不会 404（P2-1 修复逻辑延续）
3. **WS 升级请求**：直接放行不受 SW 拦截（sw.js:58-60），版本升级不影响
4. **POST/DELETE/PUT 透传**：非 GET 请求直接透传（sw.js:63-65），版本升级不影响
5. **缓存条目上限**：MAX_CACHE_ENTRIES=100 + trimCache LRU 驱逐（sw.js:42-50），版本升级不改变上限

**结论**：CACHE_NAME 升级为标准版本同步操作，activate 清理逻辑正确保留上一版本退化方案，无缓存中毒/信息泄露/越权风险。

### §2.5 测试代码敏感信息扫描

对 v5.28 改动的测试文件进行敏感信息 grep 扫描：

| 扫描模式 | 命中位置 | 风险评估 |
|---------|---------|---------|
| `password|passwd|pwd` | `[]byte("pw")`（测试密码字面量） | ✅ 无风险：`pw` 是测试用弱密码，配合 `bcrypt.GenerateFromPassword` 仅用于构造测试 fixture，非真实凭据 |
| `secret|token|api_key` | 无命中 | ✅ 无风险 |
| `username.*admin` | `auth.New("admin", string(hash))` | ✅ 无风险：`admin` 是测试用户名，非生产凭据 |
| `localhost|127\.0\.0\.1` | 无命中 | ✅ 无风险 |
| `BEGIN.*PRIVATE KEY` | 无命中 | ✅ 无风险 |
| 真实 LLM API key | 无命中（mockLLMClient 不含真实 key） | ✅ 无风险 |
| 文件系统绝对路径 | `filepath.Join(".", "api.go")`（相对路径） | ✅ 无风险：同包内相对路径读取，无路径穿越 |

**结论**：测试代码无敏感信息泄露。

### §2.6 注释行号修正安全性分析

P2-DOC-NEW-2 修正 2 处注释行号引用，需确认行号修正不掩盖真实代码路径变化：

| 修正位置 | 旧行号 | 新行号 | 对应 api.go 实际内容 | 安全性 |
|---------|--------|--------|---------------------|--------|
| ai_plan_async_test.go:272 | 行 5996-5998 | 行 6024-6032 | 正常错误路径 last_error 500 字符截断 | ✅ 注释指向截断逻辑存在，未掩盖检查移除 |
| ai_plan_async_test.go:612 | api.go:5974-5980 | api.go:6042-6058 | marshal 失败分支 | ✅ 注释指向 marshal 失败路径存在，未掩盖检查移除 |

**验证**：行号修正仅是文档同步，不改变测试断言（测试通过运行时 mock 触发实际路径，不依赖注释行号）。即使行号再次漂移，测试仍能正确验证行为。

**结论**：注释行号修正无安全风险。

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

### §4.1 v5.27 安全维度状态

v5.27 安全维度审核结果为 0 P0 / 0 P1 / 0 P2，无 defer 项。v5.28 无需承接 v5.27 安全 defer。

### §4.2 v5.26 P2-V26-SEC-2 状态

v5.26 登记的 P2-V26-SEC-2（cleanup 空备份覆盖风险）已在 v5.27 修复并验证。v5.28 未触及 `scripts/verify_no_test_helpers_selftest.sh`，无回归风险。

### §4.3 P2-V27-CORR-1 已知限制状态

v5.28 新登记的 P2-V27-CORR-1（状态机不解析字符串字面量中 `/* */`）已标记 N/A 并配套 `TestBlockCommentStateMachineStringLiteral` 边界测试。如 §2.3 分析，该限制的失效方向为 fail-closed（count 偏低 → 测试失败），不构成安全风险，可接受现状。

---

## §5 结论

v5.28 安全维度审核结果：**0 P0 / 0 P1 / 0 P2**。

本轮改动为测试代码重构 + 注释修正 + PWA 版本号标准升级，均未引入安全风险：

1. **helper 提取**（`countShutdownCtxAndUpdateCalls`）：纯重构，计数行为与 v5.27 内联逻辑完全等价，不改变 `TestShutdownCtxCheckAllFourPaths` 的安全判定语义
2. **状态机已知限制**（P2-V27-CORR-1）：失效方向为 fail-closed（count 偏低 → 测试失败），不会让缺失 shutdownCtx 检查的代码假绿通过，安全可接受
3. **新增边界测试**（`TestBlockCommentStateMachineStringLiteral`）：纯测试代码，无敏感信息泄露，验证状态机已知限制的预期行为
4. **注释行号修正**（P2-DOC-NEW-2）：2 处纯文档同步，不改变测试断言，不掩盖安全检查移除
5. **PWA CACHE_NAME 升级**（v5.27 → v5.28）：标准版本同步，activate 清理逻辑正确保留上一版本退化方案，动态资源仍走 NetworkOnly 绝不缓存，无缓存中毒/信息泄露风险
6. **pwa.test.ts allowedPrefixes 追加**：与 sw.js 版本号同步，旧版本排除断言（v5.6/v2.9/v5.5）仍生效，无测试绕过风险

v5.28 可安全 tag。
