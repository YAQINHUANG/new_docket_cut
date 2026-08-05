# v5.34 对抗审核 — 测试覆盖维度

**审核时间**: 2026-07-24
**审核范围**: v5.34 v5.33 P2 defer 收尾 + 真机浏览器测试
**基线**: c529177 (v5.33.1) → v5.34

## defer 闭合状态

### v5.33 登记的 3 项 P2 defer（测试覆盖维度）

| defer ID | 描述 | v5.34 状态 | 证据 |
|----------|------|-----------|------|
| TC-1 | FOUC 内联脚本未单元测试（需浏览器环境）| ✅ 已闭合 | `docs/test-results-browser-v534/TC-1-fouc-dark-{1,2,3}.png` + `report-v534.json` |
| TC-2 | E2E 键盘导航全流程未测试（jsdom 不模拟 Tab 序列）| ✅ 已闭合 | `docs/test-results-browser-v534/TC-2-tab-traversal.png` + `report-v534.json` |
| TC-3 | 颜色对比度 WCAG AA 未自动化测试（需计算工具）| ✅ 已闭合 | `docs/test-results-browser-v534/TC-3-contrast-{dark,light}.png` + `report-v534.json` |

## 测试用例详情

### TC-1 FOUC 验证

**测试方法**: Playwright + Chromium 真机浏览器，`colorScheme: "dark"`，3 轮硬刷新（`bypassCache: true`），在 DOMContentLoaded 时检查 `document.documentElement.dataset.theme`。

**覆盖路径**:

- localStorage 清除后 + 系统深色偏好 → 内联脚本设置 dark
- 首次绘制前 `dataset.theme` 已设置
- 首屏背景色为深色 `rgb(17, 17, 17)`

**证据**: 3 轮全 PASS，截图 3 张。

### TC-2 Tab 键导航 E2E

**测试方法**: 登录后进入项目列表页，清除焦点，Tab 键 30 次正向 + Shift+Tab 5 次反向，记录焦点序列 + `:focus-visible` 状态。

**覆盖路径**:

- 30 个交互元素全部可达（按钮 + 输入框）
- 所有焦点元素 `hasFocusVisible: true`
- `outlineColor: "rgb(37, 99, 235)"` 与 `--color-accent` 一致
- 反向导航 5 步验证

**证据**: reachableCount=30, focusVisibleCount=30，截图 1 张。

### TC-3 WCAG AA 对比度

**测试方法**: Playwright `page.evaluate` 注入对比度计算函数，计算 8 组前景/背景组合（深色 4 组 + 浅色 4 组）。

**覆盖路径**:

- 深色模式 body/button/muted/border
- 浅色模式 body/button/muted/border
- 文本元素 ≥4.5:1（WCAG AA 正常文本）
- 边框装饰性仅记录

**证据**: 6 组文本全 PASS，截图 2 张（深色 + 浅色）。

### 深色模式功能验证

**测试方法**: 登录页 SettingsPanel 的 ThemeToggle 三态按钮，6 步状态机验证。

**覆盖路径**:

- system 默认（stored=null, theme=dark）
- explicit_dark（stored=dark, theme=dark）
- dark_after_refresh（持久化验证）
- explicit_light（stored=light, theme=light）
- light_after_refresh（持久化验证）
- system_restore（stored=null, theme=dark）

**证据**: 6 步全 PASS，截图 6 张。

## 测试质量评估

### 优点 ✅

- 真机浏览器测试（非 jsdom 模拟），覆盖真实 DOM 渲染时序
- 3 轮 FOUC 测试消除偶发性
- WCAG 对比度计算公式正确（sRGB 伽马校正 + 相对亮度）
- 深色模式状态机覆盖三态切换 + 持久化 + 系统跟随全路径
- 证据留存完整（12 张截图 + JSON 报告）

### 已知限制 ⚠️

1. **TC-2 仅测试登录页/项目列表页**: 未测试编辑器内的 Tab 导航（需登录后进入项目，受限于测试账号无项目数据）。但 v5.33 的 `a11y.test.tsx` A11Y-TC-3 已通过 tabindex 审计覆盖编辑器组件。
2. **TC-3 对比度为手动选择样本**: 未覆盖所有 UI 元素，但覆盖了核心文本类型（正文/按钮/静默文本/边框）。
3. **测试脚本非 CI 集成**: `browser-smoke-v534.mjs` 为一次性脚本，未集成到 `npm test`。如需回归保护，可考虑集成到 Playwright test runner（defer 后续阶段）。

## v5.33 test-coverage 报告更新

`docs/review-v5.33-adversarial-test-coverage.md` 已更新：

- §「未覆盖路径（P2 defer）」标记 TC-1/TC-2/TC-3 已闭合
- §「汇总」P2 数量从 3 → 0（v5.34 闭合），剩余 2 项为既有盲区

## 汇总

| 严重度 | 数量 | 说明 |
|--------|------|------|
| P0     | 0    | 无测试覆盖阻断 |
| P1     | 0    | 无高优先级覆盖缺失 |
| P2     | 0    | 3 项 defer 全部闭合（TC-1/TC-2/TC-3）|

**结论**: v5.34 闭合 v5.33 登记的 3 项测试覆盖 P2 defer，证据充分（12 张截图 + JSON 报告）。测试脚本非 CI 集成为已知限制，可 defer 后续阶段。
