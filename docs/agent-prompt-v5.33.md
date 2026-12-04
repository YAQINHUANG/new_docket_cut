# Agent 提示词 — v5.33：UX 打磨第三批（深色模式 + 无障碍增强）

> **Supersedes**: `docs/agent-prompt-v5.31.md`（v5.31 已完成）
> **基线 HEAD**: `ebbfe79`（v5.32）
> **工作流**: `codex-engineering-workflows` / `feature-addition`（主工作流，TDD RED→GREEN→REFACTOR）
> **参考文件**: `C:\Users\{user}\.agents\skills\codex-engineering-workflows\references\feature-addition.md`
> **需求文档**: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V11

---

## 一、任务背景

v5.30-v5.32 完成了 UI 文案中文化 + 错误提示优化 + P2 defer 收尾，代码层零已知 P0/P1。需求文档 §10 L-01~L-18 功能层已全部实现。当前项目从「功能完整」迈向「体验完整」，深色模式与无障碍增强是移动端应用的常见用户期望，且可由 agent 自主完成（无外部依赖）。

## 二、目标

1. **深色模式**：CSS 变量主题切换 + 用户偏好持久化 + 系统偏好跟随（`prefers-color-scheme`）
2. **无障碍增强**：ARIA 标签补全 + 触摸命中区审计（≥44pt）+ 键盘导航支持
3. 全量测试通过 + 5 维度对抗审核 + Docker 真机冒烟 + 自动 commit

## 三、非目标

- resume / 动态超时 / 仅失败筛选
- L-11 APK 真机构建（需用户本机 JDK/Android Studio）
- 真机性能基线补全（需真实素材 + 真机环境）
- 华为鸿蒙端到端验收（需真机设备访问）
- 提交 cookies.txt
- 向 5555 推送 apk 安装
- push tag
- 重新审核 v5.20-v5.32 已闭合 P0/P1 项
- v5.32 报告中已标记「可接受现状」或「N/A」的项
- 后端 API 变更（纯前端任务）

## 四、工作流（codex-engineering-workflows / feature-addition）

### 通用门禁

1. 先读取 `AGENTS.md` + `CLAUDE.md` + 需求文档，再检查代码、测试、配置
2. 先建立最小有效基线；区分既有问题与本次问题
3. 未明确需求、验收标准、非目标和影响范围前，不修改代码
4. 行为变更采用 RED → GREEN → REFACTOR；先看到测试按预期失败
5. 保持最小改动，不混入无关清理，不削弱测试，不隐藏错误
6. 外部框架行为必须查权威来源
7. 只有任务、文件、状态和契约彼此独立时才并行；共享代码禁止并行修改
8. 未经明确授权，不执行生产、凭证、破坏性或不可逆操作
9. 完成报告必须列出文件、行为、测试、实际命令、结果、风险和回滚方法

### 阶段 1：spec-driven-development — 编写 spec

1. 读取需求文档 §6（UI 设计规范）+ §8（无障碍要求）+ §9（深色模式要求，如有）
2. 输出 `docs/superpowers/specs/2026-07-23-v5.33-darkmode-a11y.md`，包含：
   - 功能需求（深色模式 CSS 变量体系 + 切换 toggle + 持久化 + 系统跟随）
   - 非功能需求（无障碍 ARIA 补全清单 + 触摸命中区审计标准 ≥44pt）
   - 验收标准（每项功能对应测试用例）
   - 非目标列表
   - 影响范围（列出受影响组件文件）

### 阶段 2：TDD RED — 编写失败测试

**深色模式测试**（`web/src/darkMode.test.ts` 或集成到现有测试文件）：

- 测试 1：`prefers-color-scheme: dark` 时默认启用深色模式
- 测试 2：用户手动切换后持久化到 localStorage
- 测试 3：刷新页面后从 localStorage 恢复用户偏好
- 测试 4：CSS 变量在 `[data-theme="dark"]` 下正确应用
- 测试 5：系统主题变化时（若用户未手动设置）跟随系统

**无障碍测试**（集成到现有组件测试或新建）：

- 测试 6：所有交互按钮有 aria-label 或可读文本
- 测试 7：触摸命中区 ≥44pt（44×44 CSS 像素）
- 测试 8：Tab 键导航可达所有交互元素
- 测试 9：焦点可见（focus-visible 样式）

### 阶段 3：TDD GREEN — 实现功能使测试通过

**A 深色模式实现**：

1. 新增 `web/src/theme.ts`：主题管理 hook（`useTheme`）
   - 读取 `localStorage.getItem("theme")`（`"light"` / `"dark"` / `null`）
   - `null` 时跟随 `window.matchMedia("(prefers-color-scheme: dark)")`
   - `setTheme(theme)`：写入 localStorage + 设置 `document.documentElement.dataset.theme`
   - 监听 `matchMedia` change 事件（仅当 localStorage 为 null 时跟随）
2. 修改 `web/src/main.tsx` 或 `web/src/App.tsx`：初始化主题
3. 修改 CSS：抽取颜色为 CSS 变量，定义 `[data-theme="dark"]` 暗色值
   - 优先使用 CSS 自定义属性（`--color-bg` / `--color-text` / `--color-border` 等）
   - 不引入第三方 CSS 框架（保持现有零依赖）
4. 新增主题切换 UI（设置入口或 Header toggle）
5. 遍历所有组件 CSS，替换硬编码颜色为 CSS 变量

**B 无障碍增强**：

1. 审计所有交互元素（button / a / input / [role="button"]），补全 aria-label
2. 审计触摸命中区，过小元素增加 `min-width` / `min-height` / `padding`
3. 添加 `:focus-visible` 样式（确保键盘导航焦点可见）
4. 确保 Tab 顺序合理（`tabindex` 审计）

### 阶段 4：TDD REFACTOR — 代码精简

- 提取重复的主题切换逻辑到 `useTheme` hook
- CSS 变量命名统一（`--color-*` / `--spacing-*` / `--font-*`）
- 移除调试代码

### 阶段 5：全量验证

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

**验收标准**：Go 13 包全绿 + Vitest 全绿 + tsc 0 错误 + vite build 成功 + test:stress 10/10 PASS。

### 阶段 6：5 维度对抗审核

输出 5 份分维度报告：

- `docs/review-v5.33-adversarial-security.md`
- `docs/review-v5.33-adversarial-correctness.md`
- `docs/review-v5.33-adversarial-performance.md`
- `docs/review-v5.33-adversarial-test-coverage.md`
- `docs/review-v5.33-adversarial-docs-ui-drift.md`

审核重点：

- **安全**：localStorage 主题偏好无 XSS 风险；CSS 变量注入风险
- **正确性**：主题切换不导致闪烁（FOUC）；系统跟随逻辑正确；持久化恢复正确
- **性能**：CSS 变量切换不导致重排；主题初始化不阻塞首屏
- **测试覆盖**：深色模式所有路径覆盖；无障碍审计有测试支撑
- **文档/UI 一致性**：需求文档无障碍要求已对齐；深色模式与设计文档一致

### 阶段 7：Docker 真机冒烟测试

```powershell
# 1. 确认 Docker 容器运行
docker ps

# 2. 重建镜像（如需）
# docker compose up -d --build

# 3. 10 步冒烟测试
# [1] POST /api/login → OK
# [2] POST /api/projects → 创建项目
# [3] POST /api/projects/:id/ai-plans/generate → 202
# [4] GET /api/projects/:id/ai-plans/:pid → status=generating
# [5] GET /api/projects/:id/ai-plans/:pid headers → Cache-Control: no-store, no-cache, must-revalidate
# [6] POST /api/storage/cleanup-ai-plans → {"deleted":N}
# [7] POST /api/storage/cleanup-ai-plans → {"deleted":0}
# [8] POST /api/exports/99999/cancel → 404
# [9] GET /health → {"ok":true}
# [10] verify_no_test_helpers_in_prod.sh → PASS（Windows BLOCKED 则标记原因）
```

**验收标准**：9/9 PASS（步骤 10 Windows 无 bash 可 BLOCKED，与历次一致）。

### 阶段 8：文档同步

1. `CHANGELOG.md`：新增 `[v5.33]` 条目
2. `AGENTS.md`：新增 V129 条目
3. `CLAUDE.md`：新增 V129 条目
4. `docs/superpowers/plans/README.md`：新增 V68 条目
5. `docs/review-v5.33-report.md`：主报告闭环
6. PWA `sw.js`：`CACHE_NAME` 升级为 `v5.33-pwa-YYYYMMDD`（如有 PWA 缓存资源变更）
7. `web/src/pwa.test.ts`：`allowedPrefixes` 追加 `v5.33-pwa-`（动态生成机制自动覆盖，确认即可）

### 阶段 9：自动 commit

**测试全部通过后，自动执行 commit**（无需用户确认）：

```powershell
# 暂存所有 v5.33 相关文件（不包含 cookies.txt）
git add AGENTS.md CLAUDE.md CHANGELOG.md `
  docs/review-v5.33-*.md `
  docs/superpowers/plans/README.md `
  docs/superpowers/specs/2026-07-23-v5.33-darkmode-a11y.md `
  web/src/theme.ts `
  web/src/darkMode.test.ts `
  web/src/App.tsx `
  web/src/main.tsx `
  web/src/index.css `
  web/src/components/*.tsx `
  web/sw.js `
  web/src/pwa.test.ts

# 提交（使用文件方式，避免 PowerShell heredoc 问题）
git commit -F commit_msg_v533.txt
```

提交信息格式：

```text
v5.33: UX 打磨第三批 深色模式 + 无障碍增强 + 5 维度对抗审核 + 真机测试

阶段 1 spec：...
阶段 2 RED：...
阶段 3 GREEN：...
阶段 4 REFACTOR：...
阶段 5 全量验证：Go 13 包全绿 + Vitest N/N 全绿 + tsc 0 错误 + vite build 成功 + test:stress 10/10 PASS
阶段 6 5 维度对抗审核：0 P0 / 0 P1 / N P2
阶段 7 Docker 真机冒烟：9/9 PASS
阶段 8 文档同步：CHANGELOG [v5.33] + AGENTS/CLAUDE V129 + 路线图 V68 + 主报告
```

## 五、设计约束

### 深色模式

- **零依赖**：不引入 styled-components / emotion / tailwind，使用原生 CSS 变量
- **向后兼容**：不破坏现有样式，CSS 变量默认值为当前浅色值
- **无闪烁**：在 `<head>` 中内联主题初始化脚本（`<script>document.documentElement.dataset.theme = localStorage.getItem("theme") || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light")</script>`），避免 FOUC
- **移动端友好**：切换 toggle 触摸命中区 ≥44pt

### 无障碍

- **ARIA**：所有图标按钮必须有 `aria-label`（已有 `aria-label` 的不需重复）
- **触摸命中区**：移动端 ≥44pt（44×44 CSS 像素），桌面端 ≥24px
- **焦点可见**：`:focus-visible` 轮廓样式，不依赖 `:focus`（鼠标点击不显示）
- **颜色对比度**：深色模式与浅色模式均满足 WCAG AA（4.5:1 文本对比度）

### 代码风格

- 注释中文，用户文案中文，标识符英文
- 保持既有代码模式（useRef race protection / mountedRef unmount guard / online/offline guard）
- 最小改动原则：仅修改必要的样式和属性，不重构组件结构

## 六、风险与回滚

| 风险 | 概率 | 影响 | 缓解 |
|------|------|------|------|
| CSS 变量遗漏导致深色模式样式不一致 | 中 | 中 | 遍历所有 CSS 文件，逐一替换；Vitest 断言验证 |
| 主题初始化脚本阻塞首屏 | 低 | 中 | 内联脚本极简（<200ms），不阻塞 DOM 解析 |
| 触摸命中区增大导致布局错位 | 中 | 低 | 使用 `min-width`/`min-height` 而非固定尺寸 |
| 无障碍增强引入回归 | 低 | 中 | TDD 保证现有测试全绿 |

**回滚方法**：`git revert <v5.33 commit hash>`

## 七、完成标准

- [ ] spec 文档输出
- [ ] TDD RED：失败测试编写完成
- [ ] TDD GREEN：所有测试通过
- [ ] TDD REFACTOR：代码精简
- [ ] Go 13 包全绿
- [ ] Vitest 全绿（基线 813 + 新增测试）
- [ ] tsc 0 错误
- [ ] vite build 成功
- [ ] test:stress 10/10 PASS
- [ ] 5 份分维度对抗审核报告
- [ ] Docker 真机冒烟 9/9 PASS
- [ ] 文档同步（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告）
- [ ] 自动 commit 完成
