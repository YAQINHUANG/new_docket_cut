# v5.33 对抗审核 — 测试覆盖维度

**审核时间**: 2026-07-24  
**审核范围**: v5.33 深色模式 + 无障碍增强  
**基线**: ebbfe79 (v5.32) → v5.33

## 测试基线

| 指标 | v5.32 基线 | v5.33 | 增量 |
|------|-----------|-------|------|
| Vitest 测试数 | 813 | 826 | +13 |
| 测试文件数 | 38 | 40 | +2 |
| Go 测试包 | 13 | 13 | 0 |
| tsc 错误 | 0 | 0 | 0 |
| test:stress | 10/10 | 10/10 | 0 |

## 新增测试清单

### 深色模式测试 (web/src/darkMode.test.ts) — 7 个

| 测试 ID | 描述 | 覆盖路径 |
|---------|------|----------|
| DM-TC-1 | prefers-color-scheme: dark 且 localStorage 无值时默认启用深色 | system 模式初始化 |
| DM-TC-2 | 用户手动切换后持久化到 localStorage | setPref("light") 持久化 |
| DM-TC-3 | 刷新页面后从 localStorage 恢复用户偏好 | localStorage 恢复 |
| DM-TC-4 | CSS 变量在 [data-theme=dark] 与 [data-theme=light] 下分别定义不同值 | CSS 变量体系结构 |
| DM-TC-5a | system 模式下系统主题变化时跟随系统 | matchMedia change 监听 |
| DM-TC-5b | 显式偏好设置后不再跟随系统变化 | cleanup 移除监听器 |
| DM-TC-5c | setPref('system') 清除 localStorage 并恢复跟随系统 | system 恢复 |

### 无障碍测试 (web/src/a11y.test.tsx) — 6 个

| 测试 ID | 描述 | 覆盖路径 |
|---------|------|----------|
| A11Y-TC-2 | app.css 全局按钮触摸命中区基线 ≥44pt | CSS 全局规则 |
| A11Y-TC-4 | app.css 定义 :focus-visible 焦点可见样式 | CSS 焦点样式 |
| A11Y-TC-1+DM-8 | SettingsPanel 主题切换三态按钮均有可访问名且 ≥44pt | ARIA + 触摸命中区 |
| DM-8 | 点击「浅色」按钮立即切换主题并持久化 | 主题切换交互 |
| DM-8 | 点击「跟随系统」清除显式偏好 | system 恢复交互 |
| A11Y-TC-3 | 主题切换按钮未被设为 tabindex=-1（Tab 可达） | tabindex 审计 |

## 覆盖路径分析

### 已覆盖路径 ✅

1. **主题初始化**: system/light/dark 三种初始状态
2. **主题切换**: 三态切换 + 持久化
3. **系统跟随**: matchMedia change 事件监听 + cleanup
4. **localStorage 禁用**: try-catch 降级（theme.ts 代码路径覆盖，未单独测试）
5. **CSS 变量体系**: 两套主题变量定义存在性 + 值不同
6. **ARIA**: 主题切换按钮可访问名 + aria-pressed
7. **触摸命中区**: 全局 44pt 规则 + 主题按钮 44pt
8. **焦点可见**: :focus-visible CSS 规则存在性
9. **Tab 可达**: tabindex 审计

### 未覆盖路径（P2 defer）⚠️

> **v5.34 闭合状态**：TC-1 / TC-2 / TC-3 三项 defer 已于 v5.34 通过真机浏览器测试全部闭合，详见 `docs/review-v5.34-report.md` 与 `docs/test-results-browser-v534/report-v534.json`。剩余 TC-4 / TC-5 为既有覆盖盲区非本次引入，保留登记。

1. ~~**FOUC 内联脚本**: index.html 中的内联脚本未单元测试（需浏览器环境，jsdom 无法测试 `<head>` 内联脚本执行时序）~~ **[v5.34 已闭合 TC-1]** 真机浏览器 3 轮硬刷新验证 `document.documentElement.dataset.theme === "dark"` 在 DOMContentLoaded 即设置，首屏无白色闪烁，截图 `docs/test-results-browser-v534/TC-1-fouc-dark-{1,2,3}.png` 为证。
2. **旧 Safari addListener API**: theme.ts 有降级路径但测试使用现代 API mock（既有盲区，非本次引入）
3. ~~**颜色对比度 WCAG AA**: 未自动化测试对比度比值（需计算工具）~~ **[v5.34 已闭合 TC-3]** 真机浏览器 Playwright 脚本计算 8 组文本/背景对比度，深色模式 body 16.275 / button 5.169 / muted 7.324，浅色模式 body 15.626 / button 5.169 / muted 5.742，均 ≥4.5:1（WCAG AA 正常文本），边框为装饰性仅记录比值。
4. ~~**键盘导航全流程**: Tab 键遍历所有交互元素未端到端测试（jsdom 不模拟 Tab 键序列）~~ **[v5.34 已闭合 TC-2]** 真机浏览器 30 次 Tab 正向遍历 + 5 次 Shift+Tab 反向遍历，所有交互元素（退出/新建/重命名/复制/删除按钮 + 新项目名输入框）可达，焦点可见 `:focus-visible` 轮廓 `rgb(37, 99, 235)`。
5. **可点击 span 键盘可达性**: ProjectsPage/SourceBrowser 中 4 个 `onClick` span 未有键盘 handler 测试（既有盲区，非本次引入）

## 测试质量评估

### 优点 ✅

- 测试命名清晰（DM-TC-N / A11Y-TC-N），可读性强
- DAMP 原则：每个测试自包含，不依赖共享状态
- matchMedia mock 完整，支持 dispatchChange 模拟系统主题变化
- CSS 变量测试使用 fs 直接读取文件，避免 Vitest CSS stub 问题
- 主题切换交互测试验证 dataset.theme + localStorage 双写

### 改进空间（P2）⚠️

1. **FOUC 脚本测试**: 可考虑 Puppeteer/Playwright E2E 测试首屏无闪烁
2. **对比度自动化**: 可引入 `axe-core` 进行 WCAG 对比度自动审计
3. **键盘导航 E2E**: 可考虑 Playwright 键盘遍历测试

## 汇总

| 严重度 | 数量 | 说明 |
|--------|------|------|
| P0     | 0    | 无测试覆盖阻断 |
| P1     | 0    | 无高优先级覆盖缺失 |
| P2     | 3 → 0 (v5.34 闭合) | ~~TC-1 FOUC / TC-2 Tab 导航 / TC-3 对比度~~ → v5.34 真机浏览器测试全部 PASS，详见 `docs/review-v5.34-report.md`。剩余 2 项（旧 Safari API / 可点击 span 键盘可达性）为既有盲区非本次引入，保留登记。 |

**结论**: v5.33 新增 13 个测试覆盖深色模式全路径和无障碍核心要求。测试 826/826 全绿。**v5.34 已闭合 3 项浏览器环境依赖的 P2 defer（TC-1/TC-2/TC-3）**，剩余 2 项为既有覆盖盲区。
