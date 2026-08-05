# v5.30 对抗审核报告 — 安全维度

**审核日期**: 2026-07-23
**版本**: v5.30
**审核范围**: v5.30 工作目录改动（9 文件）
**工作流**: codex-engineering-workflows / feature-addition
**审核人**: 对抗审核员（安全维度）
**审核方法**: 静态代码审查 + PWA 缓存版本更新安全性分析 + 敏感信息扫描

---

## 1. 审核结论

| P0 | P1 | P2 | 说明 |
|----|----|----|----|
| 0 | 0 | 0 | 本轮为纯 UI 文案中文化（英→中）+ PWA 缓存版本号更新（v5.28→v5.30-pwa-20260723），无 API/auth/逻辑变更，无安全风险 |

---

## 2. 审核详情

### 2.1 改动文件清单（9 项）

| # | 文件 | 改动核心 | 安全影响 |
|---|------|---------|---------|
| 1 | `web/src/ErrorBoundary.tsx` | "Something went wrong"→"出错了"、"The application encountered..."→"应用遇到意外错误，请刷新页面以继续。"、"Refresh Page"→"刷新页面" | ✅ 无：纯显示文案变更 |
| 2 | `web/src/ParamPanel.tsx` | Contain→包含、Cover→覆盖、Custom→自定义、Blur→模糊、Muted→已静音、Unmute/Mute→取消静音/静音、Reverse→倒放、AI plan 描述中文化（split→分割/delete→删除/transform→变换/speed→调速）、Apply plan→接受建议、Reject plan→拒绝建议 | ✅ 无：纯显示文案 + aria-label 变更 |
| 3 | `web/src/EditorPage.tsx` | "Session conflict: held by"→"会话冲突：被{}占用"、"Force acquire"→"强制占用"、"unknown"→"未知" | ✅ 无：纯显示文案变更 |
| 4 | `web/src/SourcePreviewModal.tsx` | "unknown"→"未知文件" | ✅ 无：纯显示文案变更 |
| 5 | `web/src/ExportedList.tsx` | "auto"→"自动" | ✅ 无：纯显示文案变更 |
| 6 | `web/public/sw.js` | CACHE_NAME `v5.28-pwa-20260722`→`v5.30-pwa-20260723` | ✅ 无：标准版本号更新（见 §2.3） |
| 7 | `web/src/pwa.test.ts` | currentVersion 28→30 + 测试断言中文化 | ✅ 无：测试代码不进入生产构建 |
| 8 | `web/src/ParamPanel.test.tsx` | 测试断言中文化（包含/覆盖/自定义/模糊/已静音/接受建议/拒绝建议/静音/取消静音） | ✅ 无：测试代码不进入生产构建 |
| 9 | `web/src/EditorPage.test.tsx` | 测试断言中文化（会话冲突/强制占用） | ✅ 无：测试代码不进入生产构建 |

### 2.2 UI 文案变更安全性分析

本轮 9 项改动中，6 项为生产代码（ErrorBoundary/ParamPanel/EditorPage/SourcePreviewModal/ExportedList/sw.js），3 项为测试代码（pwa.test.ts/ParamPanel.test.tsx/EditorPage.test.tsx）。

**生产代码改动分类**：

| 改动类型 | 文件 | 安全评估 |
|---------|------|---------|
| 用户可见文案（英文→中文） | ErrorBoundary/ParamPanel/EditorPage/SourcePreviewModal/ExportedList | ✅ 纯显示层字符串字面量替换，不涉及 API 调用、认证、授权、数据存储、网络请求 |
| aria-label 文案（英文→中文） | ParamPanel（mute/unmute/reverse/apply/reject 按钮） | ✅ 辅助功能标签变更，不影响交互逻辑，仅影响屏幕阅读器播报内容 |
| AI plan action label 映射 | ParamPanel（actionLabel 函数：split→分割等） | ✅ 仅 UI 显示层映射，`onFitModeChange("contain")` 等回调参数仍为英文枚举值，后端 API 契约不变 |
| PWA 缓存版本号 | sw.js（CACHE_NAME） | ✅ 标准版本号更新（见 §2.3） |

**关键确认**：

- `onFitModeChange("contain")` / `onFitModeChange("cover")` / `onFitModeChange("blur")` — 回调参数仍为英文枚举，后端 API 契约未变 ✅
- `onApplyPlanItem(idx)` / `onRejectPlanItem(idx)` — 回调签名未变 ✅
- AI plan `actionLabel` 函数仅影响显示文本，`it.action` 仍为英文枚举值（"split"/"delete"/"transform"/"speed"） ✅
- `window.location.reload()` — ErrorBoundary 刷新按钮行为未变 ✅

**结论**：所有 UI 文案变更均不涉及 API/auth/逻辑变更，无安全影响。

### 2.3 PWA 缓存版本更新安全性分析

**改动**：`web/public/sw.js:14`

```javascript
// v5.28: const CACHE_NAME = 'v5.28-pwa-20260722';
// v5.30: const CACHE_NAME = 'v5.30-pwa-20260723';
```

**版本号跳跃分析**：

- v5.29 未修改 sw.js（v5.29 为纯测试代码变更），故 CACHE_NAME 从 v5.28 直接跳到 v5.30
- pwa.test.ts `currentVersion` 同步更新为 30，`allowedPrefixes` 动态生成 `["v5.30-pwa-", "v5.29-pwa-", "v5.28-pwa-", "v5.27-pwa-", "v5.26-pwa-"]`
- v5.29 未实际部署 `v5.29-pwa-` 缓存，`allowedPrefixes` 中的 `v5.29-pwa-` 前缀无实际匹配——这是安全的冗余项

**安全性推演**：

| 检查点 | 状态 | 说明 |
|--------|------|------|
| 缓存隔离 | ✅ | 新 CACHE_NAME `v5.30-pwa-20260723` 与旧缓存 `v5.28-pwa-20260722` 不同，activate 事件会清理旧缓存 |
| 旧缓存保留策略 | ✅ | activate 保留 1 个最新非当前缓存（`otherKeys.slice(0, -1)`），作为上一版本退化方案，防旧页面懒加载 chunk 404 |
| 动态资源不缓存 | ✅ | `/api/` `/files/` `/exports/` 仍为 NetworkOnly，未受影响 |
| WS 放行 | ✅ | `ws://` / `wss://` 仍直接 return，未受影响 |
| 缓存条目上限 | ✅ | MAX_CACHE_ENTRIES=100 + trimCache LRU 驱逐，未受影响 |
| currentVersion 同步 | ✅ | pwa.test.ts currentVersion=30 与 sw.js CACHE_NAME 版本号一致 |

**结论**：PWA 缓存版本更新为标准操作，安全性无影响。

### 2.4 敏感信息扫描

对 v5.30 改动的 9 个文件进行敏感信息 grep 扫描：

| 扫描模式 | 命中 | 风险评估 |
|---------|------|---------|
| `password\|passwd\|pwd\|secret\|token\|api_key` | 无命中 | ✅ 无风险 |
| `BEGIN.*PRIVATE KEY` | 无命中 | ✅ 无风险 |
| 真实 LLM API key | 无命中 | ✅ 无风险 |
| 文件系统绝对路径 | 无命中 | ✅ 无风险 |
| 硬编码 IP/URL（非 localhost） | 无命中 | ✅ 无风险 |
| 中文文案内容 | "出错了"/"包含"/"覆盖"/"会话冲突" 等 | ✅ 无风险：纯 UI 显示文本，不含敏感信息 |

**结论**：无敏感信息泄露。

### 2.5 XSS / 注入风险分析

本轮中文化文案均为硬编码字符串字面量，不涉及用户输入拼接：

| 文件 | 文案来源 | XSS 风险 |
|------|---------|---------|
| ErrorBoundary.tsx | 硬编码 `<h1>出错了</h1>` | ✅ 无：React 自动转义 |
| ParamPanel.tsx | 硬编码 `包含`/`覆盖` 等 + `aria-label` | ✅ 无：React 自动转义 |
| EditorPage.tsx | `会话冲突：被 {sessionConflict} 占用` — `sessionConflict` 来自 API 响应 | ✅ 无：React JSX `{}` 插值自动转义，非 `dangerouslySetInnerHTML` |
| SourcePreviewModal.tsx | `path?.split("/").pop() ?? "未知文件"` — `path` 来自用户文件 | ✅ 无：React 自动转义 |
| ExportedList.tsx | `params.bitrate \|\| "自动"` — `params` 来自 API 响应 | ✅ 无：React 自动转义 |

**结论**：无 XSS / 注入风险。所有动态变量通过 React JSX `{}` 插值渲染，自动转义。

---

## 3. 汇总

v5.30 安全维度审核结果：**0 P0 / 0 P1 / 0 P2**。

本轮改动为纯 UI 文案中文化（英→中）+ PWA 缓存版本号更新，安全影响分析如下：

1. **UI 文案变更**：6 项生产代码改动均为显示层字符串字面量替换，不涉及 API 调用、认证、授权、数据存储、网络请求。回调参数（`onFitModeChange("contain")` 等）仍为英文枚举值，后端 API 契约不变
2. **PWA 缓存版本更新**：CACHE_NAME 从 `v5.28-pwa-20260722` 更新为 `v5.30-pwa-20260723`，标准版本号更新操作。版本号跳跃（v5.28→v5.30）因 v5.29 未修改 sw.js，安全无影响。旧缓存保留策略、动态资源不缓存、WS 放行、缓存上限均未受影响
3. **测试代码变更**：3 项测试代码改动不进入生产构建
4. **敏感信息扫描**：无敏感信息泄露
5. **XSS / 注入风险**：所有动态变量通过 React JSX `{}` 插值渲染，自动转义，无注入风险

v5.30 可安全 tag。
