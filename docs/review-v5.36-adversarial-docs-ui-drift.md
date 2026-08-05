# v5.36 对抗审核报告 — 文档/UI 一致性维度

**审核日期**: 2026-07-27
**审核范围**: v5.36 闭合 v5.35 P2 defer（CQ-1 container query / P2-4 文档说明 / S-5-后续-1 CSP nonce 注入 / C-8-后续-1 双源校验脚本 / TC-后续-1 一致性测试）
**审核基线**: HEAD 935c493 (v5.35.1) → v5.36 提交
**审核方法**: 文档与实现对照 + UI 截图比对 + 注释审查
**审核重点**: 文档与实现一致性 / container query 兼容性回退说明

## 一、变更清单（文档/UI 相关）

| 文件 | 变更类型 | 文档/UI 影响面 |
|------|----------|------------|
| web/src/app.css | container query + 断点 rationale 注释 | UI（工具栏响应式）+ 文档（注释） |
| internal/api/csp_nonce.go | 新增 CSP nonce 注入 | 文档（代码注释） |
| cmd/server/main.go | 路由整合 | 文档（代码注释） |
| web/scripts/verify-viz-colors-sync.mjs | 新增双源校验脚本 | 文档（脚本注释） |
| web/src/v536.test.ts | 新增 11 项测试 | 文档（测试注释） |
| web/scripts/browser-smoke-v536.mjs | 新增浏览器烟测脚本 | 文档（脚本注释） |
| internal/api/csp_nonce_v536_test.go | 新增 10 项 Go 测试 | 文档（测试注释） |
| web/package.json | 新增 verify:viz-colors script | 文档（npm script） |

## 二、文档与实现一致性审核

### 2.1 CQ-1 container query 文档与实现一致性

**实现**:

```css
.phone {
  container-type: inline-size;
  width: min(100vw, max(384px, calc(100vh * 384 / 792)));
  ...
}

@container (max-width: 768px) {
  * { --toolbar-min-h: 44px; }
}

@media (max-width: 768px) {
  :root { --toolbar-min-h: 44px; }
}
```

**文档（app.css 注释）**:

- ✅ 断点 768px 选择 rationale：与需求 F-15 手机竖屏视口（375px~768px）一致
- ✅ 区分两种断点语义：media query 基于 viewport（fallback）/ container query 基于 .phone 容器
- ✅ container query 选择器使用 * 而非 :root 的理由说明（CSS Containment Module Level 3 限制）
- ✅ 兼容性回退策略：旧 WebView 退化到 media query 行为（v5.35 已验证）
- ✅ 桌面端 viewport ≥ 769px 但 .phone 容器宽度 ≤ 384px 时仅 container query 生效的说明

**一致性**: 文档与实现完全一致。

### 2.2 P2-4 断点 rationale 文档与实现一致性

**实现**: `@container (max-width: 768px)` + `@media (max-width: 768px)` 双规则，768px 断点

**文档（app.css 注释）**:

- ✅ 768px 断点对应需求 F-15 手机竖屏视口（375px~768px）
- ✅ 覆盖主流手机竖屏宽度（iPhone SE 375px / iPhone Pro Max 430px / Android 大屏 768px）
- ✅ 区分 media query viewport 断点与 container query 容器断点
- ✅ 与需求文档 `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` F-15 一致

**一致性**: 文档与实现完全一致。

### 2.3 S-5-后续-1 CSP nonce 注入文档与实现一致性

**实现**: `internal/api/csp_nonce.go` CSPNonceInjector 中间件

**文档（csp_nonce.go 代码注释）**:

- ✅ v5.35 S-5 占位符背景说明
- ✅ CSPNonceInjector 实现原理（懒加载 + 字符串替换 + CSP 头部）
- ✅ 安全性说明（crypto/rand 128 位熵 / per-request 唯一 / 不复用不缓存）
- ✅ 兼容性说明（不破坏 SPA 静态资源路由 / 不破坏 SPA 客户端路由）
- ✅ CSP 头部各 directive 用途说明（default-src / script-src / style-src / img-src / 等）

**文档（cmd/server/main.go 代码注释）**:

- ✅ v5.36 S-5-后续-1 标注
- ✅ CSPNonceInjector 包装说明（拦截 GET / 和 GET /index.html 注入 nonce + CSP 头部 / 其他静态资源透传）

**一致性**: 文档与实现完全一致。

### 2.4 C-8-后续-1 双源校验脚本文档与实现一致性

**实现**: `web/scripts/verify-viz-colors-sync.mjs` 正则提取 + 比对

**文档（verify-viz-colors-sync.mjs 代码注释）**:

- ✅ 单一数据源约束说明（app.css 与 ActionSummaryPanel.tsx 必须值一致）
- ✅ canvas 2D context 不支持 CSS 变量的限制说明
- ✅ 构建期 / CI 检测双源不一致的目的说明
- ✅ 用法说明（`node scripts/verify-viz-colors-sync.mjs`）
- ✅ 退出码说明（0 一致 / 1 不一致或解析失败）
- ✅ 正则捕获组说明（CSS 变量名 kebab-case / TS 键名 camelCase / hex 值含 #）

**文档（web/package.json）**:

- ✅ `verify:viz-colors` script 注册

**一致性**: 文档与实现完全一致。

### 2.5 TC-后续-1 一致性测试文档与实现一致性

**实现**: `web/src/v536.test.ts` 11 项测试

**文档（v536.test.ts 代码注释）**:

- ✅ 测试目的说明（闭合 v5.35 P2 defer 3 项 + container query 改进 + 文档说明）
- ✅ TC-后续-1 / CQ-1 / S-5-后续-1 测试归属说明
- ✅ app.css 与 ActionSummaryPanel.tsx 双源校验脚本独立运行说明
- ✅ 每项测试的验证点注释

**一致性**: 文档与实现完全一致。

## 三、UI 一致性审核

### 3.1 桌面端「手机画框」内工具栏（CQ-1 改进点）

**v5.35 行为**:

- 桌面端 viewport 1024px：media query 不生效，`:root --toolbar-min-h = 30px`
- `.phone` 容器内工具栏继承 :root 值 = 30px（桌面端密集布局）
- **缺陷**：手机画框内工具栏按钮 30px < 44px 触摸命中区，不符合移动端规范

**v5.36 行为**:

- 桌面端 viewport 1024px：media query 不生效，`:root --toolbar-min-h = 30px`
- `.phone` 容器宽度 384px < 768px：container query 生效，`.phone` 后代 `--toolbar-min-h = 44px`
- **修复**：手机画框内工具栏按钮 44px，符合移动端触摸命中区规范

**UI 截图比对**:

- v5.35 `C-9-toolbar-desktop-1024.png`：工具栏按钮 30px
- v5.36 `C-9-toolbar-desktop-1024.png` + `CQ-1-container-query-desktop-1024.png`：工具栏按钮 44px

**一致性**: v5.36 改进符合 v5.35.1 §8.1 建议，UI 行为与文档说明一致。

### 3.2 移动端 viewport 工具栏（v5.35 回归）

**v5.35 行为**: 移动端 viewport 375px：media query 生效，`:root --toolbar-min-h = 44px`
**v5.36 行为**: 移动端 viewport 375px：media query 生效 + container query 生效（值一致 44px）

**UI 截图比对**:

- v5.35 `C-9-toolbar-mobile-375.png`：工具栏按钮 44px
- v5.36 `C-9-toolbar-mobile-375.png`：工具栏按钮 44px

**一致性**: 无回归。

### 3.3 数据可视化色跨主题一致（v5.35 回归）

**v5.35 行为**: 深色/浅色模式 6 个 --color-viz-*值完全相同
**v5.36 行为**: 深色/浅色模式 6 个 --color-viz-* 值完全相同（v5.36 增加双源校验脚本验证）

**UI 截图比对**:

- v5.35 `C-8-viz-dark.png` / `C-8-viz-light.png`：6 个颜色值一致
- v5.36 `C-8-viz-dark.png` / `C-8-viz-light.png`：6 个颜色值一致

**一致性**: 无回归。

### 3.4 FOUC 主题初始化（v5.35 回归）

**v5.35 行为**: 3 轮硬刷新 `themeBeforePaint = "dark"` / `bodyBg = "rgb(17, 17, 17)"`
**v5.36 行为**: 3 轮硬刷新 `themeBeforePaint = "dark"` / `bodyBg = "rgb(17, 17, 17)"`

**UI 截图比对**:

- v5.35 `TC-1-fouc-dark-{1,2,3}.png`：深色背景
- v5.36 `TC-1-fouc-dark-{1,2,3}.png`：深色背景

**一致性**: 无回归（nonce 注入不影响 FOUC 脚本执行）。

### 3.5 WCAG AA 对比度（v5.35 回归）

**v5.35 行为**: 6 组对比度全部 ≥4.5:1
**v5.36 行为**: 6 组对比度全部 ≥4.5:1（同 v5.35）

**一致性**: 无回归。

### 3.6 深色模式三态切换（v5.35 回归）

**v5.35 行为**: system_default → explicit_dark → explicit_light → system_restore 四步状态机正确
**v5.36 行为**: 四步状态机正确（同 v5.35）

**一致性**: 无回归。

## 四、需求/UI 原型跑偏审查

### 4.1 需求文档对照

**需求文档**: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V11

| 需求 ID | 需求内容 | v5.36 实现 | 一致性 |
|---------|----------|------------|--------|
| F-15 | 手机竖屏视口 375px~768px | container query + media query 断点 768px | ✅ 一致 |
| F-15 | 移动端触摸命中区 ≥44px | container query 让 .phone 容器内工具栏 44px | ✅ 一致（v5.36 改进） |

### 4.2 v5.35.1 改进建议对照

**v5.35.1 §8.1 改进建议**:
> CQ-1: media query 基于 viewport，桌面端「手机画框」内部未按移动端规则渲染。建议改用 container query。

**v5.36 实现**:

- ✅ 改用 container query（`.phone` 设置 `container-type: inline-size`）
- ✅ 桌面端 .phone 容器内工具栏 44px（v5.36 真机测试验证）
- ✅ 保留 media query fallback（旧 WebView 兼容）

**v5.35.1 §7 改进建议**:
> P2-4: media query 断点 768px 选择说明可加强。

**v5.36 实现**:

- ✅ app.css 注释补注断点 768px 选择 rationale（与需求 F-15 一致）
- ✅ 区分 media query viewport 断点与 container query 容器断点
- ✅ 说明兼容性回退策略

## 五、container query 兼容性回退说明审核

### 5.1 兼容性矩阵

| 浏览器 | container query 支持 | v5.36 行为 |
|--------|---------------------|------------|
| Chrome 105+ (2022-08) | ✅ | container query 生效，.phone 后代 44px |
| Safari 16+ (2022-09) | ✅ | container query 生效，.phone 后代 44px |
| Edge 105+ (2022-08) | ✅ | container query 生效，.phone 后代 44px |
| Firefox 110+ (2023-02) | ✅ | container query 生效，.phone 后代 44px |
| 旧 WebView（< Chrome 105） | ❌ | container query 忽略，退化到 media query |
| 旧 iOS Safari（< 16） | ❌ | container query 忽略，退化到 media query |

### 5.2 fallback 行为说明

**文档（app.css 注释）**:

- ✅ 明确说明 container-type 与 @container 在旧环境被忽略
- ✅ 明确说明退化到 media query 行为（v5.35 已验证）
- ✅ 明确说明桌面端旧 WebView viewport ≥ 769px 时 media query 不生效，`--toolbar-min-h = 30px`（v5.35 行为）
- ✅ 明确说明移动端旧 WebView viewport ≤ 768px 时 media query 生效，`--toolbar-min-h = 44px`（v5.35 行为）

**测试覆盖**:

- ✅ `v536.test.ts` `CQ-1-4` 测试断言保留 `@media (max-width: 768px)` fallback
- ✅ `v536.test.ts` `P2-4-2` 测试断言注释说明 fallback 策略

## 六、注释质量审核

### 6.1 代码注释完整性

| 文件 | 注释质量 | 评价 |
|------|----------|------|
| web/src/app.css | 详细 rationale + 兼容性说明 + spec 引用 | ✅ 优秀 |
| internal/api/csp_nonce.go | 实现原理 + 安全性 + 兼容性 + directive 用途 | ✅ 优秀 |
| cmd/server/main.go | 改动标注 + 包装说明 | ✅ 良好 |
| web/scripts/verify-viz-colors-sync.mjs | 单一数据源约束 + 用法 + 退出码 + 正则说明 | ✅ 优秀 |
| web/src/v536.test.ts | 测试目的 + 验证点 + spec 引用 | ✅ 优秀 |
| web/scripts/browser-smoke-v536.mjs | 测试用例说明 + 注意事项 | ✅ 优秀 |
| internal/api/csp_nonce_v536_test.go | 测试目的 + 验证点 | ✅ 良好 |

### 6.2 注释语言合规性

- ✅ 注释中文（项目规范）
- ✅ 标识符英文（项目规范）
- ✅ 引用规范名称英文（CSP3 / CSS Containment Module Level 3 / crypto/rand）

## 七、问题登记

| 等级 | 数量 | 说明 |
|------|------|------|
| P0 | 0 | — |
| P1 | 0 | — |
| P2 | 0 | — |
| P3 | 0 | — |

## 八、结论

✅ v5.36 文档/UI 一致性维度审核通过，0 P0 / 0 P1 / 0 P2。

- 文档与实现一致性：
  - CQ-1 container query 文档与实现完全一致（断点 rationale / 选择器 rationale / 兼容性回退）
  - P2-4 断点 rationale 文档与需求 F-15 一致
  - S-5-后续-1 CSP nonce 注入文档（csp_nonce.go + main.go 注释）与实现一致
  - C-8-后续-1 双源校验脚本文档（脚本注释 + package.json）与实现一致
  - TC-后续-1 一致性测试文档（测试注释）与实现一致
- UI 一致性：
  - 桌面端 .phone 容器内工具栏从 30px 改进为 44px（v5.35.1 改进建议落实）
  - 移动端 viewport 工具栏无回归（44px）
  - 数据可视化色跨主题一致无回归
  - FOUC / WCAG AA / 深色模式功能无回归
- 需求/UI 原型跑偏审查：
  - 需求 F-15（手机竖屏视口 375px~768px）一致
  - 需求 F-15（移动端触摸命中区 ≥44px）一致（v5.36 改进）
  - v5.35.1 §8.1 CQ-1 改进建议已落实
  - v5.35.1 §7 P2-4 文档说明建议已落实
- container query 兼容性回退说明完整：
  - 兼容性矩阵覆盖主流浏览器
  - fallback 行为说明清晰
  - 测试覆盖 fallback 规则存在性
- 注释质量优秀，语言合规
