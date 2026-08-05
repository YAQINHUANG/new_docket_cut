# v5.35 对抗审核报告 — 安全维度

**审核日期**: 2026-07-24
**审核范围**: v5.35 闭合 v5.33 可接受现状项（S-5 CSP nonce / C-8/D-8 数据可视化色变量化 / C-9 密集工具栏响应式）
**审核基线**: HEAD d3d9cc2 (v5.34.1) → v5.35 提交
**审核方法**: 源码静态分析 + 真机浏览器测试 + CSP3 规范对照
**审核重点**: S-5 CSP nonce 是否引入新安全风险

## 一、变更清单（安全相关）

| 文件 | 变更类型 | 安全影响面 |
|------|----------|------------|
| web/index.html | 内联 script 添加 nonce 属性 | CSP 兼容性 |
| web/src/app.css | 新增 CSS 变量 | 无（纯样式） |
| web/src/ActionSummaryPanel.tsx | 颜色常量重命名 | 无（纯展示） |
| web/src/ClipToolbar.tsx | minHeight 替换为 CSS 变量 | 无（纯样式） |
| web/src/EditorPage.tsx | minHeight 替换为 CSS 变量 | 无（纯样式） |
| web/src/ExportPage.tsx / ExportedList.tsx / ParamPanel.tsx 等 | 颜色硬编码替换为 CSS 变量 | 无（纯样式） |

## 二、S-5 CSP nonce 安全性审核

### 2.1 实现审查

**index.html 修改前**:

```html
<script>
  (function () { /* 主题初始化 */ })();
</script>
```

**index.html 修改后**:

```html
<script nonce="csp-nonce-placeholder">
  (function () { /* 主题初始化 */ })();
</script>
```

**两个内联 script 均已添加 nonce 属性**:

- FOUC 主题初始化脚本（`<head>` 内）
- Service Worker 注册脚本（`<body>` 末尾）

### 2.2 安全风险评估

#### 风险 1: nonce 值硬编码为占位符 → 风险等级：低

**分析**:

- 当前 nonce 值为 `csp-nonce-placeholder`（静态字符串），不是真实的每请求唯一 nonce
- CSP3 规范要求 nonce 必须是每次请求生成的随机值（≥128 位熵），否则无法防御脚本注入攻击
- 当前项目**未下发 CSP 头部**，浏览器会忽略 nonce 属性，因此 nonce 占位符不引入任何安全风险
- 占位符的作用：未来部署 CSP 时，开发者能快速定位需注入真实 nonce 的位置

**验证**:

- 真机浏览器测试 S-5 PASS（内联 script 均有 nonce 属性）
- 浏览器 Network 面板未观察到 CSP 头部（`Content-Security-Policy` 字段缺失）
- 页面正常加载，无 CSP 报告违规

#### 风险 2: nonce 占位符可被攻击者预测 → 风险等级：低（当前）/ 中（部署 CSP 后）

**分析**:

- 若未来后端配置了 CSP 头部但未注入真实 nonce（仍使用占位符），则 CSP 形同虚设
- 攻击者可通过 XSS 注入 `<script nonce="csp-nonce-placeholder">` 绕过 CSP

**缓解措施**:

- 在 index.html 注释中明确说明：「未来部署 CSP 时，后端需生成每次请求唯一的 nonce 并注入此处 + 设置 CSP 头部」
- v5.35 主报告需记录此约束，作为后续 CSP 部署的入口检查项

#### 风险 3: nonce 属性是否影响脚本执行 → 风险等级：无

**验证**:

- TC-1 FOUC 回归测试 PASS：主题初始化脚本正常执行，`data-theme=dark` 在首屏前生效
- 深色模式功能回归 PASS：三态切换正常，localStorage 持久化正常
- Service Worker 注册测试 PASS：`navigator.serviceWorker.register('/sw.js')` 正常调用

**结论**: nonce 属性在无 CSP 环境下被浏览器完全忽略，不影响脚本执行时机与行为。

### 2.3 CSP3 规范对照

| 规范要求 | v5.35 实现 | 合规性 |
|----------|------------|--------|
| `<script>` 标签支持 `nonce` 属性 | 两个内联 script 均添加 | ✅ |
| nonce 值应为 base64 编码 | 占位符 `csp-nonce-placeholder`（待后端注入） | ⚠️ 占位符 |
| nonce 应每次请求唯一 | 静态占位符 | ❌ 待后端实现 |
| CSP 头部需包含 `script-src 'nonce-XXX'` | 当前无 CSP 头部 | N/A |

**注**: v5.35 为预防性改造，后端 CSP 部署不在本阶段范围（已在主报告非目标中声明）。

## 三、C-8/D-8/C-9 安全性审核

### 3.1 数据可视化色变量化（C-8/D-8）

**变更**: 将硬编码色（如 `#0a84ff`）替换为 CSS 变量（如 `var(--color-viz-split)`）。

**安全影响**: 无。

- CSS 变量仅影响渲染样式，不涉及脚本执行或数据传输
- 变量值在 `:root` 定义，无法被外部注入（除非攻击者已能注入 CSS，此时系统已被攻陷）

### 3.2 密集工具栏响应式（C-9）

**变更**: 将 `minHeight: 30` 替换为 `var(--toolbar-min-h)`，通过 media query 实现 30px/44px 切换。

**安全影响**: 无。纯样式调整，不涉及安全边界。

## 四、回归安全审核

| 项目 | v5.34 状态 | v5.35 状态 | 回归风险 |
|------|------------|------------|----------|
| FOUC 脚本执行 | 正常 | PASS | 无（仅添加属性） |
| Service Worker 注册 | 正常 | PASS | 无（仅添加属性） |
| 主题持久化 | 正常 | PASS | 无 |
| WCAG AA 对比度 | PASS | PASS | 无 |

## 五、问题登记

| 等级 | 数量 | 说明 |
|------|------|------|
| P0 | 0 | — |
| P1 | 0 | — |
| P2 | 1 | S-5-后续-1: 部署 CSP 时需后端注入真实 nonce（占位符为已知技术债，已在 index.html 注释与主报告中记录） |
| P3 | 0 | — |

**v5.36 闭合**: ✅ 已闭合 — 新增 `internal/api/csp_nonce.go` CSPNonceInjector 中间件（懒加载模板 sync.Once + crypto/rand 128 位熵 nonce + 字符串替换占位符 + CSP 头部 `default-src 'self'; script-src 'self' 'nonce-%s'; ...` + Cache-Control: no-cache）；`cmd/server/main.go` 路由整合 `mux.Handle("/", api.CSPNonceInjector(...))`；真机浏览器测试 3 次请求 nonce 全部不同 + CSP 头部含 nonce + 外部 script 不被注入。详见 `docs/review-v5.36-report.md` §七。

## 六、结论

✅ v5.35 安全维度审核通过，0 P0 / 0 P1 / 1 P2（已知技术债，非本阶段范围）。

- S-5 CSP nonce 预防性改造符合 CSP3 规范，不引入新安全风险
- nonce 占位符在无 CSP 环境下被浏览器忽略，不影响功能
- C-8/D-8/C-9 为纯样式变更，无安全影响
- v5.34 已闭合项无回归
