# Agent 提示词 — v5.35：v5.33 可接受现状项收尾 + 真机浏览器测试 + 自动 commit

> **Supersedes**: `docs/agent-prompt-v5.34.md`（v5.34 已完成）
> **基线 HEAD**: `d3d9cc2`（v5.34.1）
> **工作流**: `codex-engineering-workflows` / `code-review-bugfix`（主工作流，6 阶段）
> **参考文件**: `C:\Users\{user}\.agents\skills\codex-engineering-workflows\references\code-review-bugfix.md`
> **需求文档**: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V11

---

## 一、任务背景

v5.34 完成真机浏览器测试，闭合 v5.33 三项 P2 defer。v5.34.1 独立复核确认 0 P0 / 0 P1 / 0 P2。项目功能层（L-01~L-18）已全部实现，代码层零已知 P0/P1。

v5.33 对抗审核登记 4 项「可接受现状」P2，本阶段将其收尾闭合：

| ID | 维度 | 说明 | v5.33 处理 | 本阶段处理 |
|----|------|------|-----------|-----------|
| S-5 | 安全 | 内联脚本与 CSP 不兼容（当前无 CSP 故无影响）| 可接受现状 | 预防性添加 CSP nonce 支持 |
| C-8 | 正确性 | 残留硬编码色为设计意图（数据可视化色跨主题一致）| 可接受现状 | 变量化但保留跨主题一致性 |
| C-9 | 正确性 | 密集工具栏按钮 30px（桌面端场景可接受）| 可接受现状 | 响应式调整（移动端 44px / 桌面端 30px）|
| D-8 | 文档/UI | 数据可视化色可变量化（设计意图保留）| 可接受现状 | 与 C-8 合并处理 |

## 二、目标

1. **S-5 闭合**：FOUC 内联脚本添加 CSP nonce 支持，预防未来部署 CSP 时的兼容问题
2. **C-8/D-8 闭合**：数据可视化色变量化（保留跨主题一致性，深色/浅色模式使用相同色值）
3. **C-9 闭合**：密集工具栏按钮响应式调整（移动端 ≥44px，桌面端允许 30px）
4. 全量测试通过 + 5 维度对抗审核 + 真机浏览器测试 + 自动 commit

## 三、非目标

- resume / 动态超时 / 仅失败筛选
- L-11 APK 真机构建（需用户本机 JDK/Android Studio）
- 真机性能基线补全（P-03/P-04/P-08 量化指标，需真实素材 + 真机环境）
- 华为鸿蒙端到端验收（需鸿蒙 4.0 设备访问）
- 提交 cookies.txt
- 向 5555 推送 apk 安装
- push tag
- 重新审核 v5.20-v5.34 已闭合 P0/P1 项
- v5.34 报告中已标记「可接受现状」或「N/A」的项（本阶段处理 v5.33 的 4 项）
- 后端 API 变更（纯前端任务）
- 新增产品功能（本阶段仅闭合可接受现状项）

## 四、工作流（codex-engineering-workflows / code-review-bugfix 6 阶段）

### 通用门禁

1. 先读取 `AGENTS.md` + `CLAUDE.md` + v5.33 主报告 + v5.34.1 复核报告，再检查代码
2. 先建立最小有效基线；区分既有问题与本次问题
3. 未明确需求、验收标准、非目标和影响范围前，不修改代码
4. 行为变更采用 RED → GREEN → REFACTOR；先看到测试按预期失败
5. 保持最小改动，不混入无关清理，不削弱测试，不隐藏错误
6. 外部框架行为必须查权威来源（CSP nonce 规范、CSS media query 规范）
7. 只有任务、文件、状态和契约彼此独立时才并行；共享代码禁止并行修改
8. 未经明确授权，不执行生产、凭证、破坏性或不可逆操作
9. 完成报告必须列出文件、行为、测试、实际命令、结果、风险和回滚方法

### 阶段 1：确定范围

读取以下文件确认可接受现状项：

- `docs/review-v5.33-adversarial-security.md`（S-5 明细）
- `docs/review-v5.33-adversarial-correctness.md`（C-8/C-9 明细）
- `docs/review-v5.33-adversarial-docs-ui-drift.md`（D-8 明细）
- `docs/review-v5.34.1-report.md` §6.3（长期遗留风险）
- `web/index.html`（FOUC 内联脚本）
- `web/src/app.css`（CSS 变量体系）
- `web/src/EditorPage.tsx`（密集工具栏按钮）

### 阶段 2：结构化审核

确认 4 项的闭合标准：

- **S-5 CSP nonce**：内联脚本添加 `nonce` 属性，后端通过 CSP 头部下发 nonce。需查阅 CSP3 规范确认 nonce 用法。**若后端未下发 CSP 头部，则仅在前端添加 nonce 属性作为预防性措施，不影响当前无 CSP 的运行环境。**
- **C-8/D-8 数据可视化色变量化**：识别残留硬编码色（数据可视化相关），抽取为 CSS 变量。**设计意图保留**：数据可视化色在深色/浅色模式下使用相同色值（不随主题变化），确保数据可读性一致。
- **C-9 密集工具栏响应式**：识别 30px 按钮所在组件，使用 CSS media query 实现：移动端（`max-width: 768px`）≥44px，桌面端（`min-width: 769px`）允许 30px。

### 阶段 3：分级问题

确认 4 项均为 P2（可接受现状），本阶段为预防性收尾，不涉及 P0/P1。

### 阶段 4：系统化调试

按 doubt-driven-development 方法论：

1. 复现当前状态（截图/CSS 计算值）
2. 定位残留硬编码色（grep 搜索 `#` 开头的颜色值）
3. 最小修复（不扩张改动范围）
4. 验证修复（浏览器测试）

### 阶段 5：回归修复 TDD

#### RED：编写失败测试

**S-5 CSP nonce 测试**：

- 测试 1：`web/index.html` 内联 script 标签有 `nonce` 属性

**C-8/D-8 数据可视化色变量化测试**：

- 测试 2：数据可视化色使用 CSS 变量（非硬编码）
- 测试 3：数据可视化色在深色/浅色模式下值相同（设计意图保留）

**C-9 密集工具栏响应式测试**：

- 测试 4：移动端视口（375px）下工具栏按钮 ≥44px
- 测试 5：桌面端视口（1024px）下工具栏按钮允许 30px

#### GREEN：实现功能使测试通过

**A S-5 CSP nonce**：

1. 修改 `web/index.html`：内联 script 标签添加 `nonce` 属性
2. **注意**：当前无 CSP 头部，nonce 值可为空或占位符。若后端未来下发 CSP 头部，需通过模板注入真实 nonce。本阶段仅做前端预防性改造。
3. **若 Go 后端有 HTML 模板渲染**：修改后端注入 nonce（查阅 `internal/api/` 或 `cmd/server/` 确认）

**B C-8/D-8 数据可视化色变量化**：

1. 在 `web/src/app.css` 新增数据可视化色变量（如 `--color-viz-1` / `--color-viz-2` 等）
2. 在 `:root` 和 `[data-theme="dark"]` / `[data-theme="light"]` 下使用相同值（设计意图保留）
3. 遍历组件，将数据可视化相关的硬编码色替换为变量

**C C-9 密集工具栏响应式**：

1. 识别密集工具栏按钮（EditorPage 的 ClipToolbar / GroupToolbar 等）
2. 在 `web/src/app.css` 添加 media query：

   ```css
   @media (max-width: 768px) {
     .toolbar-button { min-height: 44px; min-width: 44px; }
   }
   @media (min-width: 769px) {
     .toolbar-button { min-height: 30px; min-width: 30px; }
   }
   ```

3. 或使用现有 CSS 变量 + media query 覆盖

#### REFACTOR：代码精简

- CSS 变量命名统一（`--color-viz-*` 系列）
- media query 断点与需求 F-15（手机竖屏视口）一致
- 移除调试代码

### 阶段 6：重新审核 + 真机浏览器测试

## 五、真机浏览器测试方案

### 5.1 测试环境

- Docker 容器：`new_docket_cut-app-1` 运行中，端口 8080
- 浏览器：Chromium（本地真实浏览器，Playwright）
- 访问地址：`http://localhost:8080`
- 测试账号：admin / admin
- 测试脚本：`web/scripts/browser-smoke-v535.mjs`（基于 v5.34 脚本扩展）

### 5.2 测试用例

#### S-5 CSP nonce 验证

1. 打开 `http://localhost:8080`，查看页面源码
2. **预期**：`<head>` 内联 script 标签有 `nonce` 属性
3. 截图记录

#### C-8/D-8 数据可视化色验证

1. 切换到深色模式
2. 进入编辑器，检查数据可视化元素（如波形/时间线标记色）
3. **预期**：数据可视化色使用 CSS 变量，深色模式下值正确
4. 切换到浅色模式
5. **预期**：数据可视化色值与深色模式相同（设计意图保留）
6. 截图记录

#### C-9 密集工具栏响应式验证

1. 设置视口为 375px（移动端）
2. 进入编辑器，检查工具栏按钮尺寸
3. **预期**：按钮 ≥44px（触摸命中区）
4. 设置视口为 1024px（桌面端）
5. **预期**：按钮允许 30px（密集布局）
6. 截图记录两种视口

#### 回归验证（v5.34 已闭合项不回归）

1. TC-1 FOUC：硬刷新无闪烁
2. TC-2 Tab 导航：焦点可达
3. TC-3 WCAG AA：对比度 ≥4.5:1
4. 深色模式功能：三态切换正常

### 5.3 测试工具

使用 **Playwright** 执行真机浏览器测试（沿用 v5.34 模式）：

```javascript
// web/scripts/browser-smoke-v535.mjs
// 基于 browser-smoke-v534.mjs 扩展，新增 S-5/C-8/C-9 验证用例
```

**若 Playwright 不可用**：降级为手动浏览器测试 + 截图记录。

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

**验收标准**：Go 13 包全绿 + Vitest 全绿（基线 826 + 新增）+ tsc 0 错误 + vite build 成功 + test:stress 10/10 PASS。

## 七、5 维度对抗审核

输出 5 份分维度报告：

- `docs/review-v5.35-adversarial-security.md`（重点：CSP nonce 是否引入安全风险）
- `docs/review-v5.35-adversarial-correctness.md`（重点：数据可视化色变量化是否破坏设计意图）
- `docs/review-v5.35-adversarial-performance.md`（重点：media query 是否影响渲染性能）
- `docs/review-v5.35-adversarial-test-coverage.md`（重点：4 项闭合是否有测试支撑）
- `docs/review-v5.35-adversarial-docs-ui-drift.md`（重点：文档与实现一致性）

## 八、文档同步

1. `CHANGELOG.md`：新增 `[v5.35]` 条目
2. `AGENTS.md`：新增 V131 条目
3. `CLAUDE.md`：新增 V131 条目
4. `docs/superpowers/plans/README.md`：新增 V70 条目
5. `docs/review-v5.35-report.md`：主报告闭环
6. 更新 `docs/review-v5.33-adversarial-*.md`：标记 S-5/C-8/C-9/D-8 已闭合
7. PWA `sw.js`：`CACHE_NAME` 升级为 `v5.35-pwa-YYYYMMDD`（若有 PWA 缓存资源变更）
8. `web/src/pwa.test.ts`：`allowedPrefixes` 确认覆盖 `v5.35-pwa-`

## 九、自动 commit

**真机浏览器测试全部通过后，自动执行 commit**（无需用户确认）：

```powershell
# 暂存所有 v5.35 相关文件（不包含 cookies.txt）
git add AGENTS.md CLAUDE.md CHANGELOG.md `
  docs/review-v5.35-*.md `
  docs/review-v5.35-report.md `
  docs/superpowers/plans/README.md `
  docs/review-v5.33-adversarial-security.md `
  docs/review-v5.33-adversarial-correctness.md `
  docs/review-v5.33-adversarial-docs-ui-drift.md `
  web/index.html `
  web/src/app.css `
  web/src/EditorPage.tsx `
  web/scripts/browser-smoke-v535.mjs `
  web/public/sw.js `
  web/src/pwa.test.ts

# 若有后端改动（CSP nonce 注入）
git add cmd/server/ internal/api/

# 提交（使用文件方式，避免 PowerShell heredoc 问题）
git commit -F commit_msg_v535.txt
```

提交信息格式：

```text
v5.35: v5.33 可接受现状项收尾 + 真机浏览器测试 + 自动 commit

阶段 1-2 范围确认：4 项可接受现状（S-5 CSP / C-8 数据可视化色 / C-9 密集工具栏 / D-8 数据可视化色）
阶段 3-4 分级与调试：[发现的新问题处理]
阶段 5 回归修复 TDD：S-5 CSP nonce + C-8/D-8 色变量化 + C-9 响应式
阶段 6 真机浏览器测试：S-5 PASS / C-8 PASS / C-9 PASS / 回归验证 PASS
全量验证：Go 13 包全绿 + Vitest N/N 全绿 + tsc 0 错误 + vite build 成功
5 维度对抗审核：0 P0 / 0 P1 / N P2
文档同步：CHANGELOG [v5.35] + AGENTS/CLAUDE V131 + 路线图 V70 + 主报告 + v5.33 报告更新
```

## 十、设计约束

- **零新增产品功能**：本阶段仅闭合可接受现状项，不新增功能
- **最小改动**：仅修改必要的样式和属性，不重构组件结构
- **设计意图保留**：数据可视化色跨主题一致（C-8/D-8 的核心设计意图）
- **向后兼容**：CSP nonce 不破坏当前无 CSP 的运行环境
- **证据留存**：所有浏览器测试截图/日志存入 `docs/test-results-browser-v535/`
- **代码风格**：注释中文，用户文案中文，标识符英文
- **保持既有代码模式**：useRef race protection / mountedRef unmount guard / online/offline guard

## 十一、风险与回滚

| 风险 | 概率 | 影响 | 缓解 |
|------|------|------|------|
| CSP nonce 引入渲染阻塞 | 低 | 中 | nonce 仅为属性，不改变脚本执行时机 |
| 数据可视化色变量化破坏设计意图 | 中 | 中 | 深色/浅色模式使用相同值 + 浏览器验证 |
| 响应式断点导致布局错位 | 中 | 低 | 使用 min-width/max-width 标准断点 + 浏览器验证 |
| 密集工具栏移动端 44px 导致溢出 | 中 | 低 | 检查工具栏容器是否支持换行或滚动 |
| 回归 v5.34 已闭合项 | 低 | 中 | 真机浏览器回归验证 |

**回滚方法**：`git revert <v5.35 commit hash>`

## 十二、完成标准

- [ ] S-5 CSP nonce：内联脚本有 nonce 属性（截图为证）
- [ ] C-8/D-8 数据可视化色变量化：CSS 变量 + 跨主题一致（截图为证）
- [ ] C-9 密集工具栏响应式：移动端 ≥44px / 桌面端 30px（截图为证）
- [ ] 回归验证：TC-1 FOUC / TC-2 Tab / TC-3 WCAG AA / 深色模式功能不回归
- [ ] Go 13 包全绿
- [ ] Vitest 全绿（基线 826 + 新增）
- [ ] tsc 0 错误
- [ ] vite build 成功
- [ ] test:stress 10/10 PASS
- [ ] 5 份分维度对抗审核报告
- [ ] 文档同步（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告 / v5.33 报告更新 / sw.js / pwa.test.ts）
- [ ] 自动 commit 完成
