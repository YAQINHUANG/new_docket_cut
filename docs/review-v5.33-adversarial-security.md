# v5.33 对抗审核 — 安全维度

**审核时间**: 2026-07-24  
**审核范围**: v5.33 深色模式 + 无障碍增强  
**基线**: ebbfe79 (v5.32) → v5.33

## 审核项

### S-1: localStorage 主题偏好无 XSS 风险

- **文件**: web/src/theme.ts
- **分析**: `readStoredPref()` 仅接受 `"light"` / `"dark"` 两个值，其他值（含任意字符串）一律降级为 `null`（跟随系统）。`setPref()` 只写入 `"light"` / `"dark"` / 删除键。无 `eval` / `innerHTML` / `document.write` 使用。
- **结论**: ✅ 无 XSS 风险。localStorage 值未注入 DOM 字符串。

### S-2: CSS 变量注入风险

- **文件**: web/src/app.css, web/src/theme.ts
- **分析**: CSS 变量值在 app.css 中硬编码（如 `--color-bg: #111`），不从用户输入动态生成。`document.documentElement.dataset.theme` 仅设为 `"light"` / `"dark"`，无法注入任意 CSS。
- **结论**: ✅ 无 CSS 注入风险。

### S-3: FOUC 内联脚本安全性

- **文件**: web/index.html
- **分析**: 内联脚本仅读取 `localStorage.getItem('theme')` 和 `window.matchMedia`，结果仅写入 `dataset.theme`。无外部数据源，无 DOM 操作风险。`try-catch` 兜底默认深色。
- **结论**: ✅ 安全。脚本不执行任何不受信任的数据。

### S-4: 主题切换无敏感信息泄露

- **文件**: web/src/SettingsPanel.tsx
- **分析**: ThemeToggle 组件不涉及任何 API 调用、网络请求或敏感数据。纯前端状态管理。
- **结论**: ✅ 无信息泄露。

### S-5: CSP 兼容性

- **分析**: 内联脚本 `<script>` 在 index.html 中使用。若部署 CSP（Content-Security-Policy），需允许 `script-src 'unsafe-inline'` 或使用 nonce。当前项目无 CSP 头配置（Docker 部署未设置 CSP），不影响现有行为。
- **结论**: ⚠️ P2 — 内联脚本与 CSP 不兼容。建议后续使用 nonce 或将主题初始化移至外部脚本。（与 v5.33 前的 PWA 内联脚本一致，非本次引入的新问题）
- **v5.35 闭合**: ✅ 已闭合 — `web/index.html` 两个内联 script 添加 `nonce="csp-nonce-placeholder"` 属性（占位符，待后端部署 CSP 时注入真实 nonce）。详见 `docs/review-v5.35-report.md` §七。

## 汇总

| 严重度 | 数量 | 说明 |
|--------|------|------|
| P0     | 0    | 无阻断安全问题 |
| P1     | 0    | 无高优先级安全问题 |
| P2     | 1    | S-5: 内联脚本与 CSP 不兼容（既有问题，非本次引入） |

**结论**: v5.33 深色模式与无障碍增强不引入任何新安全问题。
