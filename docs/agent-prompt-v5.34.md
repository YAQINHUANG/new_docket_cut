# Agent 提示词 — v5.34：v5.33 P2 defer 收尾 + 真机浏览器测试 + 自动 commit

> **Supersedes**: `docs/agent-prompt-v5.33.md`（v5.33 已完成）
> **基线 HEAD**: `c529177`（v5.33.1）
> **工作流**: `codex-engineering-workflows` / `code-review-bugfix`（主工作流，6 阶段）
> **参考文件**: `C:\Users\{user}\.agents\skills\codex-engineering-workflows\references\code-review-bugfix.md`
> **需求文档**: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V11

---

## 一、任务背景

v5.33 完成深色模式 + 无障碍增强，5 维度对抗审核登记 7 项 P2，其中 3 项为 defer（需浏览器环境）：

- **TC-1**：FOUC 内联脚本未单元测试（需浏览器环境）
- **TC-2**：E2E 键盘导航全流程未测试（jsdom 不模拟 Tab 序列）
- **TC-3**：颜色对比度 WCAG AA 未自动化测试（需计算工具）

v5.33.1 独立复核确认 0 P0 / 0 P1，并识别程序性问题：spec 验收标准 A11Y-5（WCAG AA）与 A11Y-TC-3（Tab 导航）实际未验证即归档。

本阶段任务：闭合 3 项 defer + 真机浏览器验证深色模式与无障碍功能 + 自动 commit。

## 二、目标

1. **TC-1 闭合**：真机浏览器验证 FOUC 内联脚本（深色模式无首屏闪烁）
2. **TC-2 闭合**：真机浏览器 E2E 验证 Tab 键导航可达所有交互元素
3. **TC-3 闭合**：真机浏览器 DevTools 验证 WCAG AA 4.5:1 文本对比度（深色 + 浅色模式）
4. **真机浏览器功能验证**：深色模式切换 + 三态偏好 + 持久化 + 系统跟随
5. 全量测试通过 + 5 维度对抗审核 + 自动 commit

## 三、非目标

- resume / 动态超时 / 仅失败筛选
- L-11 APK 真机构建
- 真机性能基线补全（P-03/P-04/P-08 量化指标，需真实素材 + 真机环境）
- 华为鸿蒙端到端验收（需鸿蒙 4.0 设备访问）
- 提交 cookies.txt
- 向 5555 推送 apk 安装
- push tag
- 重新审核 v5.20-v5.33 已闭合 P0/P1 项
- v5.33 报告中已标记「可接受现状」或「N/A」的项（S-5 CSP / C-8 数据可视化色 / C-9 密集工具栏 30px / D-8 数据可视化色）
- 后端 API 变更（纯前端 + 测试任务）
- 新增产品功能（本阶段仅闭合 defer + 验证）

## 四、工作流（codex-engineering-workflows / code-review-bugfix 6 阶段）

### 通用门禁

1. 先读取 `AGENTS.md` + `CLAUDE.md` + v5.33 主报告 + v5.33.1 复核报告，再检查代码
2. 先建立最小有效基线；区分既有问题与本次问题
3. 未明确需求、验收标准、非目标和影响范围前，不修改代码
4. 行为变更采用 RED → GREEN → REFACTOR；先看到测试按预期失败
5. 保持最小改动，不混入无关清理，不削弱测试，不隐藏错误
6. 外部框架行为必须查权威来源
7. 只有任务、文件、状态和契约彼此独立时才并行；共享代码禁止并行修改
8. 未经明确授权，不执行生产、凭证、破坏性或不可逆操作
9. 完成报告必须列出文件、行为、测试、实际命令、结果、风险和回滚方法

### 阶段 1：确定范围

读取以下文件确认 defer 项：

- `docs/review-v5.33-adversarial-test-coverage.md`（TC-1/TC-2/TC-3 明细）
- `docs/review-v5.33-report.md` §7.1（P2 项处理状态）
- `docs/review-v5.33.1-report.md` §6（程序性问题）
- `web/src/theme.ts`（useTheme hook 实现）
- `web/index.html`（FOUC 内联脚本）
- `web/src/app.css`（CSS 变量 + :focus-visible）
- `web/src/SettingsPanel.tsx`（ThemeToggle 三态按钮）

### 阶段 2：结构化审核

确认 3 项 defer 的闭合标准：

- **TC-1 FOUC**：浏览器渲染 HTML 时 `<head>` 内联脚本在 body 绘制前执行，`document.documentElement.dataset.theme` 已设置，CSS 首次绘制即为正确主题。验证方法：浏览器 Performance 面板录制首屏，检查无样式闪烁帧。
- **TC-2 Tab 导航**：浏览器中按 Tab 键，焦点依次可达所有交互元素（按钮/链接/输入框），焦点可见（`:focus-visible`），顺序合理。验证方法：浏览器手动 Tab 遍历 + 截图记录焦点位置。
- **TC-3 WCAG AA**：深色模式与浅色模式下的文本与背景对比度均 ≥4.5:1。验证方法：浏览器 DevTools Elements → Accessibility → Contrast ratio 检查，或 Chrome DevTools Lighthouse Accessibility 审计。

### 阶段 3：分级问题

若真机浏览器测试中发现新问题：

- **P0**：立即修复（阻塞用户使用）
- **P1**：本阶段修复（严重影响体验）
- **P2**：登记并评估是否 defer

### 阶段 4：系统化调试（若发现新问题）

按 doubt-driven-development 方法论：

1. 复现问题（浏览器截图 + 控制台日志）
2. 定位根因（DOM 检查 + CSS 计算 + 事件追踪）
3. 最小修复（不扩张改动范围）
4. 验证修复（重新浏览器测试）

### 阶段 5：回归修复 TDD（若发现新问题）

若需代码修复：

1. **RED**：先编写失败测试（Vitest 或浏览器测试）
2. **GREEN**：最小改动使测试通过
3. **REFACTOR**：代码精简

### 阶段 6：重新审核 + 真机浏览器测试

## 五、真机浏览器测试方案

### 5.1 测试环境

- **Docker 容器**：`new_docket_cut-app-1` 运行中，端口 8080
- **浏览器**：Chrome/Edge（本地真实浏览器，非 jsdom）
- **访问地址**：`http://localhost:8080`
- **测试账号**：admin / admin

### 5.2 测试用例

#### TC-1 FOUC 验证（深色模式无首屏闪烁）

1. 浏览器打开 `http://localhost:8080`，清除 localStorage
2. 设置系统主题为深色
3. 硬刷新页面（Ctrl+Shift+R）
4. **预期**：首屏即为深色主题，无白色闪烁
5. 截图记录首屏
6. 重复 3 次确认无闪烁

#### TC-2 Tab 键导航 E2E

1. 登录后进入编辑器
2. 点击地址栏确保焦点不在页面
3. 按 Tab 键开始导航
4. **预期**：焦点依次可达：主题切换按钮 → 各 Tab 按钮 → 工具栏按钮 → 参数面板 → 素材库 → 导出
5. 每次按 Tab 截图记录焦点位置（`:focus-visible` 轮廓可见）
6. 按 Shift+Tab 反向导航验证
7. 确认所有交互元素可达，无 tabindex=-1 阻断（设计性除外）

#### TC-3 WCAG AA 对比度

1. 切换到深色模式
2. 打开 DevTools → Elements 面板
3. 选择以下元素检查对比度：
   - body 文本（`--color-text` on `--color-bg`）
   - 按钮文本（`--color-accent-text` on `--color-accent`）
   - 静默文本（`--color-text-muted` on `--color-surface`）
   - 边框（`--color-border` on `--color-bg`）
4. **预期**：所有文本对比度 ≥4.5:1（正常文本）或 ≥3:1（大文本 ≥18pt）
5. 切换到浅色模式重复检查
6. 截图记录 DevTools 对比度数值

#### 深色模式功能验证

1. 点击「跟随系统」按钮 → 主题跟随系统
2. 点击「深色」按钮 → 立即切换深色 + localStorage 存储 `"dark"`
3. 刷新页面 → 恢复深色（持久化验证）
4. 点击「浅色」按钮 → 立即切换浅色 + localStorage 存储 `"light"`
5. 刷新页面 → 恢复浅色
6. 点击「跟随系统」→ localStorage 清除 + 跟随系统
7. 修改系统主题 → 页面主题跟随变化
8. 截图记录每个状态

### 5.3 测试工具

使用 **browser-use subagent** 或 **Playwright** 执行真机浏览器测试：

```text
# 方式 1：browser-use subagent（推荐）
# 通过 Task 工具启动 browser_use subagent，执行上述测试用例

# 方式 2：Playwright 脚本
# 编写 web/scripts/browser-smoke-v534.mjs，使用 Playwright 自动化
```

**若 browser-use 不可用**：降级为手动浏览器测试 + 截图记录。

## 六、全量验证

```powershell
# Go 测试
go test -tags test ./... -short -timeout 300s

# 前端测试
cd web
npx vitest run

# 类型检查
npx tsc --noEmit

# 构建
npx vite build

# 压力测试
npm run test:stress
```

**验收标准**：Go 13 包全绿 + Vitest 全绿（基线 826）+ tsc 0 错误 + vite build 成功 + test:stress 10/10 PASS。

## 七、5 维度对抗审核

输出 5 份分维度报告（仅针对本阶段改动，若纯测试无代码改动则简化）：

- `docs/review-v5.34-adversarial-security.md`
- `docs/review-v5.34-adversarial-correctness.md`
- `docs/review-v5.34-adversarial-performance.md`
- `docs/review-v5.34-adversarial-test-coverage.md`
- `docs/review-v5.34-adversarial-docs-ui-drift.md`

审核重点：

- **安全**：浏览器测试不引入安全风险（无凭证写入测试脚本）
- **正确性**：defer 项闭合标准达成（截图/日志为证）
- **性能**：浏览器测试不影响生产代码性能
- **测试覆盖**：3 项 defer 全部闭合，有截图/日志证据
- **文档/UI 一致性**：主报告登记 defer 闭合状态，验收标准与实际验证对齐

## 八、文档同步

1. `CHANGELOG.md`：新增 `[v5.34]` 条目
2. `AGENTS.md`：新增 V130 条目
3. `CLAUDE.md`：新增 V130 条目
4. `docs/superpowers/plans/README.md`：新增 V69 条目
5. `docs/review-v5.34-report.md`：主报告闭环
6. 更新 `docs/review-v5.33-adversarial-test-coverage.md`：标记 TC-1/TC-2/TC-3 已闭合
7. 若有 PWA 资源变更：`web/public/sw.js` CACHE_NAME 升级 + `web/src/pwa.test.ts` allowedPrefixes 覆盖

## 九、自动 commit

**真机浏览器测试全部通过后，自动执行 commit**（无需用户确认）：

```powershell
# 暂存所有 v5.34 相关文件（不包含 cookies.txt）
git add AGENTS.md CLAUDE.md CHANGELOG.md `
  docs/review-v5.34-*.md `
  docs/review-v5.34-report.md `
  docs/superpowers/plans/README.md `
  docs/review-v5.33-adversarial-test-coverage.md

# 若有测试脚本新增
git add web/scripts/browser-smoke-v534.mjs

# 若有代码修复
git add web/src/

# 提交（使用文件方式，避免 PowerShell heredoc 问题）
git commit -F commit_msg_v534.txt
```

提交信息格式：

```text
v5.34: v5.33 P2 defer 收尾 + 真机浏览器测试 + 自动 commit

阶段 1-2 范围确认：3 项 defer（TC-1 FOUC / TC-2 Tab 导航 / TC-3 WCAG AA 对比度）
阶段 3-4 分级与调试：[发现的新问题处理]
阶段 5 回归修复：[若有代码修复]
阶段 6 真机浏览器测试：TC-1 PASS / TC-2 PASS / TC-3 PASS / 深色模式功能 PASS
全量验证：Go 13 包全绿 + Vitest N/N 全绿 + tsc 0 错误 + vite build 成功
5 维度对抗审核：0 P0 / 0 P1 / N P2
文档同步：CHANGELOG [v5.34] + AGENTS/CLAUDE V130 + 路线图 V69 + 主报告
```

## 十、设计约束

- **零新增产品功能**：本阶段仅闭合 defer + 验证，不新增功能
- **最小改动**：若发现新问题，仅修复必要部分，不重构
- **证据留存**：所有浏览器测试截图/日志存入 `docs/test-results-browser-v534/`
- **代码风格**：注释中文，用户文案中文，标识符英文
- **保持既有代码模式**：useRef race protection / mountedRef unmount guard / online/offline guard

## 十一、风险与回滚

| 风险 | 概率 | 影响 | 缓解 |
|------|------|------|------|
| 浏览器测试发现深色模式回归 | 低 | 中 | 截图记录 + 最小修复 + TDD |
| WCAG AA 对比度不达标 | 中 | 中 | 调整 CSS 变量色值 + 重新验证 |
| Tab 导航有不可达元素 | 低 | 低 | 补全 tabindex 或 aria-hidden |
| FOUC 闪烁复现 | 低 | 中 | 检查内联脚本执行时机 + 修复 |
| browser-use subagent 不可用 | 中 | 低 | 降级为手动浏览器测试 + 截图 |

**回滚方法**：`git revert <v5.34 commit hash>`

## 十二、完成标准

- [ ] TC-1 FOUC 验证：浏览器首屏无闪烁（截图为证）
- [ ] TC-2 Tab 导航 E2E：所有交互元素可达（截图为证）
- [ ] TC-3 WCAG AA 对比度：深色 + 浅色模式文本对比度 ≥4.5:1（DevTools 数值为证）
- [ ] 深色模式功能验证：三态切换 + 持久化 + 系统跟随（截图为证）
- [ ] Go 13 包全绿
- [ ] Vitest 全绿（基线 826）
- [ ] tsc 0 错误
- [ ] vite build 成功
- [ ] test:stress 10/10 PASS
- [ ] 5 份分维度对抗审核报告
- [ ] 文档同步（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告 / v5.33 test-coverage 更新）
- [ ] 自动 commit 完成
