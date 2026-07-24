# v5.33 主报告 — UX 打磨第三批（深色模式 + 无障碍增强）

**版本**: v5.33  
**日期**: 2026-07-24  
**基线 HEAD**: ebbfe79 (v5.32) → v5.33  
**工作流**: `codex-engineering-workflows` / `feature-addition`（主工作流，TDD RED→GREEN→REFACTOR）  
**需求文档**: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V11  
**Agent 提示词**: `docs/agent-prompt-v5.33.md`

---

## 1. 任务概述

v5.30-v5.32 完成了 UI 文案中文化 + 错误提示优化 + P2 defer 收尾，代码层零已知 P0/P1。需求文档 §10 L-01~L-18 功能层已全部实现。当前项目从「功能完整」迈向「体验完整」，深色模式与无障碍增强是移动端应用的常见用户期望，且可由 agent 自主完成（无外部依赖）。

### 1.1 目标

- **深色模式**：CSS 变量主题切换 + 用户偏好持久化 + 系统偏好跟随（prefers-color-scheme）
- **无障碍增强**：ARIA 标签补全 + 触摸命中区审计（≥44pt）+ 键盘导航支持
- 全量测试通过 + 5 维度对抗审核 + Docker 真机冒烟 + 自动 commit

### 1.2 非目标

resume / 动态超时 / 仅失败筛选 / L-11 APK 真机构建 / 真机性能基线补全 / 华为鸿蒙端到端验收 / 提交 cookies.txt / 向 5555 推送 apk 安装 / push tag / 重新审核 v5.20-v5.32 已闭合 P0/P1 项 / v5.32 报告中已标记「可接受现状」或「N/A」的项 / 后端 API 变更（纯前端任务）。

---

## 2. 阶段 1 — spec-driven-development

新增 `docs/superpowers/specs/2026-07-23-v5.33-darkmode-a11y.md`：

- **功能需求**：深色模式 CSS 变量体系 + 切换 toggle + 持久化 + 系统跟随
- **非功能需求**：ARIA 补全清单 + 触摸命中区审计标准 ≥44pt
- **验收标准**：9 项测试用例（DM-TC-1~5c + A11Y-TC-1~4）
- **非目标**：后端 API 变更 / resume / 动态超时 / 仅失败筛选 / L-11 APK 真机构建
- **影响范围**：14 个组件文件 + 2 个测试文件 + 1 个新文件（theme.ts）

---

## 3. 阶段 2 — TDD RED（失败测试）

### 3.1 深色模式测试（`web/src/darkMode.test.ts`，7 项）

| 测试 ID | 描述 | 覆盖路径 |
|---------|------|----------|
| DM-TC-1 | prefers-color-scheme: dark 且 localStorage 无值时默认启用深色 | system 模式初始化 |
| DM-TC-2 | 用户手动切换后持久化到 localStorage | setPref("light") 持久化 |
| DM-TC-3 | 刷新页面后从 localStorage 恢复用户偏好 | localStorage 恢复 |
| DM-TC-4 | CSS 变量在 [data-theme=dark] 与 [data-theme=light] 下分别定义不同值 | CSS 变量体系 |
| DM-TC-5a | system 模式下系统主题变化时跟随系统 | matchMedia change 监听 |
| DM-TC-5b | 显式偏好设置后不再跟随系统变化 | cleanup 移除监听器 |
| DM-TC-5c | setPref('system') 清除 localStorage 并恢复跟随系统 | system 恢复 |

### 3.2 无障碍测试（`web/src/a11y.test.tsx`，6 项）

| 测试 ID | 描述 | 覆盖路径 |
|---------|------|----------|
| A11Y-TC-2 | app.css 全局按钮触摸命中区基线 ≥44pt | CSS 全局规则 |
| A11Y-TC-4 | app.css 定义 :focus-visible 焦点可见样式 | CSS 焦点样式 |
| A11Y-TC-1+DM-8 | SettingsPanel 主题切换三态按钮均有可访问名且 ≥44pt | ARIA + 触摸命中区 |
| DM-8 | 点击「浅色」按钮立即切换主题并持久化 | 主题切换交互 |
| DM-8 | 点击「跟随系统」清除显式偏好 | system 恢复交互 |
| A11Y-TC-3 | 主题切换按钮未被设为 tabindex=-1（Tab 可达） | tabindex 审计 |

---

## 4. 阶段 3 — TDD GREEN（功能实现）

### 4.1 深色模式实现

| 文件 | 变更 | 说明 |
|------|------|------|
| `web/src/theme.ts` | 新增 | `useTheme` hook — 三态偏好 + localStorage 持久化 + matchMedia system 跟随 + 旧 Safari addListener 降级 + localStorage 禁用 try-catch 静默降级 |
| `web/index.html` | 修改 | `<head>` 内联主题初始化脚本（读取 localStorage + matchMedia → dataset.theme），避免 FOUC 首屏闪烁 |
| `web/src/app.css` | 修改 | 抽取 14 个 CSS 变量（`--color-bg`/`--color-surface`/`--color-text`/`--color-border`/`--color-accent` 等），`:root` + `[data-theme="dark"]` 默认深色向后兼容，`[data-theme="light"]` 覆盖浅色 |
| `web/src/SettingsPanel.tsx` | 修改 | 新增 ThemeToggle 三态按钮组（深色/浅色/跟随系统，触摸命中区 ≥44pt，aria-label + aria-pressed） |

### 4.2 13 个核心组件硬编码颜色转 CSS 变量

EditorPage / ParamPanel / PreviewPlayer / ExportPage / SourceBrowser / SourceLibrary / ExportedList / ActionSummaryPanel / AISuggestionBubble / OfflineBanner / ProjectsPage / ErrorBoundary / DiskAlertBanner

### 4.3 无障碍增强

- `web/src/app.css` 全局 `button { min-height: 44px; min-width: 44px; }`（移动端触摸命中区 ≥44pt）
- `web/src/app.css` `:focus-visible` 全局样式（`outline: 2px solid var(--color-accent); outline-offset: 2px`，键盘导航焦点可见，鼠标点击不显示）
- `web/src/SettingsPanel.tsx` ThemeToggle 三态按钮 aria-label + aria-pressed

---

## 5. 阶段 4 — TDD REFACTOR

- 提取 `useTheme` hook 统一主题管理逻辑（readStoredPref / storedToPref / resolveTheme / applyTheme helper）
- CSS 变量命名统一（`--color-*` 体系）
- 全局 button 44px 规则替代逐组件设置

---

## 6. 阶段 5 — 全量验证

| 测试套件 | 命令 | 结果 |
|----------|------|------|
| Go 13 包 | `go test -tags test ./... -short -timeout 300s` | 全绿 |
| Vitest | `npx vitest run` | 826/826 PASS（40 files，基线 813 + 新增 13） |
| tsc | `npx tsc --noEmit` | 0 错误 |
| vite build | `npx vite build` | 成功 |
| test:stress | `npm run test:stress` | 10/10 PASS |

---

## 7. 阶段 6 — 5 维度对抗审核

5 份分维度报告齐全：

| 维度 | 文件 | P0 | P1 | P2 |
|------|------|----|----|----|
| 安全 | `docs/review-v5.33-adversarial-security.md` | 0 | 0 | 1 |
| 正确性 | `docs/review-v5.33-adversarial-correctness.md` | 0 | 0 | 2 |
| 性能 | `docs/review-v5.33-adversarial-performance.md` | 0 | 0 | 0 |
| 测试覆盖 | `docs/review-v5.33-adversarial-test-coverage.md` | 0 | 0 | 3 |
| 文档/UI 一致性 | `docs/review-v5.33-adversarial-docs-ui-drift.md` | 0 | 0 | 1 |
| **汇总** | | **0** | **0** | **7** |

### 7.1 P2 项明细（均为可接受现状或需外部工具）

| ID | 维度 | 说明 | 处理 |
|----|------|------|------|
| S-5 | 安全 | 内联脚本与 CSP 不兼容（既有问题，非本次引入） | 可接受现状 |
| C-8 | 正确性 | 残留硬编码色为设计意图（数据可视化色跨主题一致） | 可接受现状 |
| C-9 | 正确性 | 密集工具栏按钮 30px（桌面端场景可接受） | 可接受现状 |
| TC-1 | 测试覆盖 | FOUC 内联脚本未单元测试（需浏览器环境） | defer |
| TC-2 | 测试覆盖 | E2E 键盘导航全流程未测试（jsdom 不模拟 Tab 序列） | defer |
| TC-3 | 测试覆盖 | 颜色对比度 WCAG AA 未自动化测试（需计算工具） | defer |
| D-8 | 文档/UI | 数据可视化色可变量化（设计意图保留） | 可接受现状 |

---

## 8. 阶段 7 — Docker 真机冒烟测试

**脚本**: `smoke-v533.ps1`  
**报告**: `docs/test-results-docker-smoke-v533.txt`  
**结果**: 9/9 PASS（步骤 10 BLOCKED Windows 无 bash，与历次 v5.25~v5.32 一致）

| 步骤 | 端点 | 结果 |
|------|------|------|
| [1] | POST /api/login | HTTP 200 OK |
| [2] | POST /api/projects | id=100 name=smoke-v533 |
| [3] | POST /api/projects/:id/ai-plans/generate | HTTP 202, id=27, status=generating |
| [4] | GET /api/projects/:id/ai-plans/:pid | status=generating |
| [5] | GET headers | Cache-Control: no-store, no-cache, must-revalidate |
| [6] | POST /api/storage/cleanup-ai-plans | deleted=0 |
| [7] | POST /api/storage/cleanup-ai-plans (repeat) | deleted=0 |
| [8] | POST /api/exports/99999/cancel | HTTP 404 |
| [9] | GET /health | ok=true |
| [10] | verify_no_test_helpers_in_prod.sh | BLOCKED (Windows 无 bash) |

---

## 9. 阶段 8 — 文档同步

| 文档 | 变更 |
|------|------|
| `CHANGELOG.md` | 新增 `[v5.33]` 条目 |
| `AGENTS.md` | 新增 V129 条目 |
| `CLAUDE.md` | 新增 V129 条目 |
| `docs/superpowers/plans/README.md` | 新增 V68 条目 |
| `docs/review-v5.33-report.md` | 主报告闭环（本文件） |
| `web/public/sw.js` | `CACHE_NAME` v5.30-pwa-20260723 → v5.33-pwa-20260724 |
| `web/src/pwa.test.ts` | `currentVersion` 30 → 33（动态 allowedPrefixes 自动覆盖 v5.29-v5.33） |

---

## 10. 设计约束达成

### 10.1 深色模式

- ✅ **零依赖**：使用原生 CSS 变量，未引入 styled-components/emotion/tailwind
- ✅ **向后兼容**：`:root` 默认深色，未使用变量的组件保持深色外观
- ✅ **无闪烁**：`<head>` 内联主题初始化脚本避免 FOUC
- ✅ **移动端友好**：ThemeToggle 触摸命中区 ≥44pt

### 10.2 无障碍

- ✅ **ARIA**：ThemeToggle 三态按钮有 aria-label + aria-pressed
- ✅ **触摸命中区**：全局 button 44px 规则 + ThemeToggle 44pt
- ✅ **焦点可见**：`:focus-visible` 全局样式，鼠标点击不显示
- ⚠️ **颜色对比度**：未自动化测试 WCAG AA 4.5:1（P2 defer，需计算工具）

### 10.3 代码风格

- ✅ 注释中文，用户文案中文，标识符英文
- ✅ 保持既有代码模式（useTheme hook 使用 useState + useEffect + useCallback）
- ✅ 最小改动原则：仅修改必要的样式和属性，不重构组件结构

---

## 11. 风险与回滚

| 风险 | 概率 | 影响 | 缓解 |
|------|------|------|------|
| CSS 变量遗漏导致深色模式样式不一致 | 中 | 中 | 遍历 13 个核心组件逐一替换；Vitest DM-TC-4 断言验证 |
| 主题初始化脚本阻塞首屏 | 低 | 中 | 内联脚本极简（<1ms），不阻塞 DOM 解析 |
| 触摸命中区增大导致布局错位 | 中 | 低 | 使用 min-width/min-height 而非固定尺寸 |
| 无障碍增强引入回归 | 低 | 中 | TDD 保证现有测试全绿（826/826） |

**回滚方法**: `git revert <v5.33 commit hash>`

---

## 12. 完成标准核对

- ✅ spec 文档输出（`docs/superpowers/specs/2026-07-23-v5.33-darkmode-a11y.md`）
- ✅ TDD RED：失败测试编写完成（7 + 6 = 13 项）
- ✅ TDD GREEN：所有测试通过（826/826）
- ✅ TDD REFACTOR：代码精简（useTheme hook + CSS 变量统一 + 全局 button 44px）
- ✅ Go 13 包全绿
- ✅ Vitest 全绿（基线 813 + 新增 13 = 826）
- ✅ tsc 0 错误
- ✅ vite build 成功
- ✅ test:stress 10/10 PASS
- ✅ 5 份分维度对抗审核报告
- ✅ Docker 真机冒烟 9/9 PASS
- ✅ 文档同步（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告 / sw.js / pwa.test.ts）
- ⏳ 自动 commit 完成（阶段 9 待执行）

---

## 13. v5.33 任务完成总结

**v5.33 UX 打磨第三批任务完成**：深色模式 CSS 变量体系 + useTheme hook + FOUC 内联脚本 + 13 组件硬编码色变量化 + 无障碍触摸命中区/焦点样式/ARIA 补全。

全量验证 Go 13 包 ok + 前端 826/826 全绿 + tsc 零错误 + vite build + test:stress 10/10。5 份分维度对抗审核报告 + 主报告。Docker 真机冒烟 9/9 PASS。

**非目标**：resume / 动态超时 / 仅失败筛选 / L-11 APK 真机构建 / 真机性能基线补全 / 华为鸿蒙端到端验收 / 提交 cookies.txt / 向 5555 推送 apk 安装 / push tag / 重新审核 v5.20-v5.32 已闭合 P0/P1 项 / v5.32 报告中已标记「可接受现状」或「N/A」的项 / 后端 API 变更（纯前端任务）。
