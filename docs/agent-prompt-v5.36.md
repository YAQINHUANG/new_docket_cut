# Agent 提示词 — v5.36：v5.35 P2 defer 收尾 + container query 改进 + 真机浏览器测试 + 自动 commit

> **Supersedes**: `docs/agent-prompt-v5.35.md`（v5.35 已完成）
> **基线 HEAD**: `935c493`（v5.35.1）
> **工作流**: `codex-engineering-workflows` / `code-review-bugfix`（主工作流，6 阶段）
> **参考文件**: `C:\Users\{user}\.agents\skills\codex-engineering-workflows\references\code-review-bugfix.md`
> **需求文档**: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V11

---

## 一、任务背景

v5.35 闭合 v5.33 四项「可接受现状」P2（S-5 CSP nonce / C-8/D-8 数据可视化色变量化 / C-9 密集工具栏响应式）。v5.35.1 独立复核确认 0 P0 / 0 P1 / 1 P2（C-9 桌面端 30px 可接受现状，v5.33 已登记）。

v5.35 对抗审核登记 3 项 P2 defer，v5.35.1 §8 提出 1 项 container query 改进建议，本阶段将其收尾闭合：

| ID | 维度 | 说明 | v5.35 处理 | 本阶段处理 |
|----|------|------|-----------|-----------|
| TC-后续-1 | 测试覆盖 | C-8 未单独测试 canvas 颜色镜像（ACTION_COLORS）与 CSS 变量（--color-viz-*）值一致性 | defer v5.36 | 新增一致性测试 |
| C-8-后续-1 | 正确性 | ACTION_COLORS TS 常量与 --color-viz-* CSS 变量双源维护，修改一处需同步另一处 | defer v5.36 | 新增构建期校验脚本 |
| S-5-后续-1 | 安全 | 部署 CSP 时需后端注入真实 nonce（当前 http.FileServer 静态服务无法注入）| defer v5.36 | 评估并实现后端 index.html 模板注入 nonce + CSP 头部 |
| CQ-1 | 正确性 | media query 基于 viewport，桌面端「手机画框」内部未按移动端规则渲染（v5.35.1 §8.1 建议）| v5.35.1 提出 | 改用 container query |
| P2-4 | 文档/UI | media query 断点 768px 选择说明可加强（v5.35.1 §7 提出）| v5.35.1 提出 | 文档补注断点选择 rationale |

## 二、目标

1. **TC-后续-1 闭合**：新增测试验证 ACTION_COLORS TS 常量与 --color-viz-* CSS 变量值一致
2. **C-8-后续-1 闭合**：新增构建期校验脚本（parse app.css + ActionSummaryPanel.tsx 断言双源一致），集成到 npm script
3. **S-5-后续-1 闭合**：后端 index.html 改为模板渲染注入 per-request nonce + 下发 CSP 头部（若可行）；或评估为 N/A 并文档说明
4. **CQ-1 闭合**：将 `@media (max-width: 768px)` 改为 `@container`，桌面端「手机画框」内部按容器尺寸渲染移动端规则
5. **P2-4 闭合**：文档补注 media query / container query 断点选择 rationale（768px 与需求 F-15 一致）
6. 全量测试通过 + 5 维度对抗审核 + 真机浏览器测试 + 自动 commit

## 三、非目标

- resume / 动态超时 / 仅失败筛选
- L-11 APK 真机构建（需用户本机 JDK/Android Studio）
- 真机性能基线补全（P-03/P-04/P-08 量化指标，需真实素材 + 真机环境）
- 华为鸿蒙端到端验收（需鸿蒙 4.0 设备访问）
- 提交 cookies.txt
- 向 5555 推送 apk 安装
- push tag
- 重新审核 v5.20-v5.35 已闭合 P0/P1 项
- v5.35 报告中已标记「可接受现状」或「N/A」的项（C-9 桌面端 30px）
- 新增产品功能（本阶段仅闭合 defer + 改进）

## 四、工作流（codex-engineering-workflows / code-review-bugfix 6 阶段）

### 通用门禁

1. 先读取 `AGENTS.md` + `CLAUDE.md` + v5.35 主报告 + v5.35.1 复核报告，再检查代码
2. 先建立最小有效基线；区分既有问题与本次问题
3. 未明确需求、验收标准、非目标和影响范围前，不修改代码
4. 行为变更采用 RED → GREEN → REFACTOR；先看到测试按预期失败
5. 保持最小改动，不混入无关清理，不削弱测试，不隐藏错误
6. 外部框架行为必须查权威来源（CSS Containment spec / CSP3 spec / Go html/template）
7. 只有任务、文件、状态和契约彼此独立时才并行；共享代码禁止并行修改
8. 未经明确授权，不执行生产、凭证、破坏性或不可逆操作
9. 完成报告必须列出文件、行为、测试、实际命令、结果、风险和回滚方法

### 阶段 1：确定范围

读取以下文件确认 defer 闭合标准：

- `docs/review-v5.35-report.md` §7（3 项 P2 defer 明细：S-5-后续-1 / C-8-后续-1 / TC-后续-1）
- `docs/review-v5.35-adversarial-correctness.md`（C-8-后续-1 明细）
- `docs/review-v5.35-adversarial-test-coverage.md`（TC-后续-1 明细）
- `docs/review-v5.35-adversarial-security.md`（S-5-后续-1 明细）
- `docs/review-v5.35.1-report.md` §8（CQ-1 container query 改进建议 + P2-4 文档说明建议）
- `web/src/app.css`（CSS 变量体系 + media query）
- `web/src/ActionSummaryPanel.tsx`（ACTION_COLORS TS 常量双源维护）
- `web/index.html`（CSP nonce 占位符）
- 后端静态服务代码：`internal/api/` 或 `cmd/server/` 确认 index.html 服务方式（http.FileServer）

### 阶段 2：结构化审核

确认 5 项的闭合标准：

- **TC-后续-1 canvas/CSS 一致性测试**：新增测试读取 ACTION_COLORS 常量与 app.css 中 --color-viz-* 变量定义，逐项断言值一致。需查阅 Vitest 文件读取 API（fs.readFile / import）。
- **C-8-后续-1 双源维护校验脚本**：新增 `web/scripts/verify-viz-colors-sync.mjs` Node.js 脚本，parse app.css 提取 --color-viz-* 值 + parse ActionSummaryPanel.tsx 提取 ACTION_COLORS 值，逐项比对，不一致则 exit 1。集成到 `npm run verify:viz-colors`。
- **S-5-后续-1 CSP nonce 后端注入**：**若后端使用 http.FileServer 静态服务 index.html**，需改造为 Go html/template 或手动字符串替换注入 per-request nonce + 设置 `Content-Security-Policy` 头部。**若改造影响范围过大（如破坏 SPA 静态资源路由）**，评估为 N/A 并文档说明理由，保留前端 nonce 占位符。
- **CQ-1 container query**：查阅 CSS Containment Module Level 3 spec 确认 `container-type: inline-size` + `@container` 语法兼容性。在 `.phone` 容器设置 `container-type: inline-size`，将 `@media (max-width: 768px)` 改为 `@container (max-width: 768px)`。**需验证浏览器兼容性**（Chrome 105+ / Safari 16+ 支持 container query；若需兼容旧 WebView 需保留 media query fallback）。
- **P2-4 文档说明**：在 app.css 注释中补注断点 768px 选择 rationale（与需求 F-15 手机竖屏视口一致）。

### 阶段 3：分级问题

确认 5 项均为 P2（defer/改进），本阶段为收尾，不涉及 P0/P1。

### 阶段 4：系统化调试

按 doubt-driven-development 方法论：

1. 复现当前状态（截图/CSS 计算值）
2. 验证 container query 浏览器兼容性（Can I Use / MDN）
3. 验证后端 index.html 服务方式（grep http.FileServer / http.ServeFile / html/template）
4. 最小修复（不扩张改动范围）
5. 验证修复（浏览器测试）

### 阶段 5：回归修复 TDD

#### RED：编写失败测试

**TC-后续-1 canvas/CSS 一致性测试**：

- 测试 1：ACTION_COLORS.split === app.css --color-viz-split 值
- 测试 2：所有 ACTION_COLORS 键在 --color-viz-* 变量中均有对应定义
- 测试 3：所有 --color-viz-* 变量在 ACTION_COLORS 中均有对应键（除 --color-viz-timeline-bg / --color-viz-warning-text 等非数据色变量）

**C-8-后续-1 双源维护校验脚本**：

- 脚本 exit code 0（双源一致）/ 1（不一致）
- 手动验证：故意改一处值，脚本 exit 1

**CQ-1 container query**：

- 测试 4：app.css `.phone` 设置 `container-type: inline-size`
- 测试 5：`@container (max-width: 768px)` 覆盖 --toolbar-min-h 为 44px
- 测试 6：桌面端 viewport 下 .phone 容器内 --toolbar-min-h 按容器宽度（非 viewport 宽度）求值

**S-5-后续-1 CSP nonce 后端注入**：

- 测试 7（若实现）：后端响应 index.html 时 nonce 属性为非空唯一值 + CSP 头部包含 `script-src 'nonce-...'`
- 测试 8（若 N/A）：文档说明标记 N/A rationale

#### GREEN：实现功能使测试通过

**A TC-后续-1 canvas/CSS 一致性测试**：

1. 新增 `web/src/v536.test.ts`，读取 `app.css` 文件内容 + import `ActionSummaryPanel.tsx` 的 ACTION_COLORS
2. 逐项断言 ACTION_COLORS[key] 与 --color-viz-{kebab-case-key} 值一致
3. **注意**：ACTION_COLORS 键用 camelCase（batch_delete），CSS 变量用 kebab-case（--color-viz-batch-delete），需键名转换

**B C-8-后续-1 双源维护校验脚本**：

1. 新增 `web/scripts/verify-viz-colors-sync.mjs`：正则提取 app.css 中 `--color-viz-([\w-]+):\s*(#[0-9a-fA-F]+)` + 正则提取 ActionSummaryPanel.tsx 中 `(\w+):\s*"(#[0-9a-fA-F]+)"` 注释含 `--color-viz-`
2. 逐项比对，不一致输出 diff + exit 1
3. `web/package.json` 新增 `"verify:viz-colors": "node scripts/verify-viz-colors-sync.mjs"`

**C CQ-1 container query**：

1. `web/src/app.css` `.phone` 选择器添加 `container-type: inline-size`
2. `@media (max-width: 768px)` 改为 `@container (max-width: 768px)`
3. **兼容性回退**：若需兼容旧 WebView（不支持 container query），保留 `@media (max-width: 768px)` 作为 fallback（media query + container query 共存，container query 优先级更高）
4. 验证桌面端「手机画框」（.phone 容器宽度 < 768px）内工具栏 --toolbar-min-h = 44px

**D S-5-后续-1 CSP nonce 后端注入**：

1. **先评估**：grep 后端代码确认 index.html 服务方式
2. **若 http.FileServer 静态服务**：改造为 handler 读取 index.html + 字符串替换 `nonce="csp-nonce-placeholder"` 为 `nonce="{random}"` + 设置 CSP 头部 `Content-Security-Policy: script-src 'self' 'nonce-{random}'; ...`
3. **若改造破坏 SPA 路由或影响过大**：标记 N/A + 文档说明（http.FileServer 静态服务无法 per-request 注入 nonce，需引入模板引擎或反向代理层注入，超出本阶段范围）
4. **决策原则**：最小改动 + 不破坏现有功能 + 若 N/A 则明确文档说明

**E P2-4 文档说明**：

1. `web/src/app.css` 注释补注断点 768px 选择 rationale（与需求 F-15 手机竖屏视口一致，区分 media query viewport 断点与 container query 容器断点）

#### REFACTOR：代码精简

- 测试与校验脚本命名统一
- container query 兼容性回退策略文档化
- CSP nonce 注入方案（若实现）注释清晰

### 阶段 6：重新审核 + 真机浏览器测试

## 五、真机浏览器测试方案

### 5.1 测试环境

- Docker 容器：`new_docket_cut-app-1` 运行中，端口 8080
- 浏览器：Chromium（本地真实浏览器，Playwright）
- 访问地址：`http://localhost:8080`
- 测试账号：admin / admin
- 测试脚本：`web/scripts/browser-smoke-v536.mjs`（基于 v5.35 脚本扩展）

### 5.2 测试用例

#### TC-后续-1 / C-8-后续-1 数据可视化色一致性验证

1. 打开 `http://localhost:8080`，读取 app.css 计算值
2. 读取 ActionSummaryPanel.tsx 中 ACTION_COLORS（通过页面行为触发 canvas 渲染）
3. **预期**：TS 常量与 CSS 变量值完全一致
4. 截图记录

#### CQ-1 container query 验证

1. 设置桌面端视口 1024px
2. 进入编辑器，检查「手机画框」（.phone 容器）内 --toolbar-min-h 计算值
3. **预期**：.phone 容器宽度 < 768px 时 --toolbar-min-h = 44px（container query 生效，非 viewport query）
4. 对比：若使用 media query，桌面端 1024px 下 --toolbar-min-h = 30px（未按容器宽度求值）
5. 截图记录桌面端「手机画框」内工具栏按钮尺寸

#### S-5-后续-1 CSP nonce 验证（若实现后端注入）

1. 打开 `http://localhost:8080`，查看响应头
2. **预期**：`Content-Security-Policy` 头部存在 + 含 `script-src 'nonce-...'`
3. 查看页面源码
4. **预期**：内联 script 标签 nonce 属性为非空唯一值（非占位符）
5. 截图记录

#### S-5-后续-1 CSP nonce 验证（若 N/A）

1. 确认文档标记 N/A rationale
2. 确认前端 nonce 占位符保留（预防性）

#### 回归验证（v5.35 已闭合项不回归）

1. S-5 CSP nonce：内联 script 有 nonce 属性（占位符或真实值）
2. C-8/D-8 数据可视化色：跨主题一致
3. C-9 密集工具栏响应式：移动端 44px / 桌面端 30px（container query 不破坏既有行为）
4. TC-1 FOUC：硬刷新无闪烁
5. TC-3 WCAG AA：对比度 ≥4.5:1
6. 深色模式功能：三态切换正常

### 5.3 测试工具

使用 **Playwright** 执行真机浏览器测试（沿用 v5.35 模式）：

```javascript
// web/scripts/browser-smoke-v536.mjs
// 基于 browser-smoke-v535.mjs 扩展，新增 TC-后续-1/CQ-1/S-5-后续-1 验证用例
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

# 双源维护校验（C-8-后续-1 新增）
npm run verify:viz-colors
```

**验收标准**：Go 13 包全绿 + Vitest 全绿（基线 832 + 新增）+ tsc 0 错误 + vite build 成功 + test:stress 10/10 PASS + verify:viz-colors exit 0。

## 七、5 维度对抗审核

输出 5 份分维度报告：

- `docs/review-v5.36-adversarial-security.md`（重点：CSP nonce 后端注入是否引入安全风险 / 是否破坏 SPA 路由）
- `docs/review-v5.36-adversarial-correctness.md`（重点：container query 是否破坏既有响应式行为 / 双源校验脚本是否误报漏报）
- `docs/review-v5.36-adversarial-performance.md`（重点：container query 求值开销 / CSP nonce 注入对首屏影响）
- `docs/review-v5.36-adversarial-test-coverage.md`（重点：5 项闭合是否有测试支撑 / 双源校验脚本自身可靠性）
- `docs/review-v5.36-adversarial-docs-ui-drift.md`（重点：文档与实现一致性 / container query 兼容性回退说明）

## 八、文档同步

1. `CHANGELOG.md`：新增 `[v5.36]` 条目
2. `AGENTS.md`：新增 V132 条目
3. `CLAUDE.md`：新增 V132 条目
4. `docs/superpowers/plans/README.md`：新增 V71 条目
5. `docs/review-v5.36-report.md`：主报告闭环
6. 更新 `docs/review-v5.35-adversarial-*.md`：标记 S-5-后续-1 / C-8-后续-1 / TC-后续-1 已闭合
7. PWA `sw.js`：`CACHE_NAME` 升级为 `v5.36-pwa-YYYYMMDD`（若有 PWA 缓存资源变更）
8. `web/src/pwa.test.ts`：`allowedPrefixes` 确认覆盖 `v5.36-pwa-`

## 九、自动 commit

**真机浏览器测试全部通过后，自动执行 commit**（无需用户确认）：

```powershell
# 暂存所有 v5.36 相关文件（不包含 cookies.txt）
git add AGENTS.md CLAUDE.md CHANGELOG.md `
  docs/review-v5.36-*.md `
  docs/review-v5.36-report.md `
  docs/superpowers/plans/README.md `
  docs/review-v5.35-adversarial-security.md `
  docs/review-v5.35-adversarial-correctness.md `
  docs/review-v5.35-adversarial-test-coverage.md `
  web/src/app.css `
  web/src/v536.test.ts `
  web/src/ActionSummaryPanel.tsx `
  web/scripts/browser-smoke-v536.mjs `
  web/scripts/verify-viz-colors-sync.mjs `
  web/package.json `
  web/public/sw.js `
  web/src/pwa.test.ts

# 若有后端改动（CSP nonce 注入）
git add cmd/server/ internal/api/

# 提交（使用文件方式，避免 PowerShell heredoc 问题）
git commit -F commit_msg_v536.txt
```

提交信息格式：

```text
v5.36: v5.35 P2 defer 收尾 + container query 改进 + 真机浏览器测试 + 自动 commit

阶段 1-2 范围确认 + 结构化审核：5 项 P2 defer/改进（TC-后续-1 / C-8-后续-1 / S-5-后续-1 / CQ-1 / P2-4）
阶段 3-4 分级与调试：5 项均为 P2，container query 兼容性验证 + CSP nonce 注入可行性评估
阶段 5 回归修复 TDD：TC-后续-1 一致性测试 + C-8-后续-1 校验脚本 + CQ-1 container query + S-5-后续-1 [实现/N/A] + P2-4 文档说明
阶段 6 真机浏览器测试：TC-后续-1 PASS / CQ-1 PASS / S-5-后续-1 PASS / 回归验证 PASS
全量验证：Go 13 包全绿 + Vitest N/N 全绿 + tsc 0 错误 + vite build 成功 + verify:viz-colors exit 0
5 维度对抗审核：0 P0 / 0 P1 / N P2
文档同步：CHANGELOG [v5.36] + AGENTS/CLAUDE V132 + 路线图 V71 + 主报告 + v5.35 报告更新
```

## 十、设计约束

- **零新增产品功能**：本阶段仅闭合 defer + 改进，不新增功能
- **最小改动**：仅修改必要的样式和属性，不重构组件结构
- **向后兼容**：container query 需保留 media query fallback（若旧 WebView 不支持）；CSP nonce 不破坏当前无 CSP 的运行环境
- **证据留存**：所有浏览器测试截图/日志存入 `docs/test-results-browser-v536/`
- **代码风格**：注释中文，用户文案中文，标识符英文
- **保持既有代码模式**：useRef race protection / mountedRef unmount guard / online/offline guard

## 十一、风险与回滚

| 风险 | 概率 | 影响 | 缓解 |
|------|------|------|------|
| container query 旧 WebView 不支持 | 中 | 中 | 保留 media query fallback，container query 优先级更高 |
| CSP nonce 后端注入破坏 SPA 路由 | 中 | 高 | 评估 N/A 或最小改造仅 index.html 路由，不动静态资源路由 |
| 双源校验脚本误报 | 低 | 低 | 脚本正则宽容 + 手动验证 |
| container query 求值性能开销 | 低 | 低 | CSS Containment spec 设计为低开销，仅容器尺寸变化时求值 |
| 回归 v5.35 已闭合项 | 低 | 中 | 真机浏览器回归验证 |

**回滚方法**：`git revert <v5.36 commit hash>`

## 十二、完成标准

- [ ] TC-后续-1：canvas/CSS 一致性测试通过（ACTION_COLORS 与 --color-viz-* 值一致）
- [ ] C-8-后续-1：双源维护校验脚本 exit 0 + 集成 npm script
- [ ] S-5-后续-1：CSP nonce 后端注入实现（或 N/A 评估文档说明）
- [ ] CQ-1：container query 实现 + 桌面端「手机画框」内移动端规则生效
- [ ] P2-4：media query / container query 断点 rationale 文档说明
- [ ] 回归验证：S-5 / C-8/D-8 / C-9 / TC-1 FOUC / TC-3 WCAG AA / 深色模式功能不回归
- [ ] Go 13 包全绿
- [ ] Vitest 全绿（基线 832 + 新增）
- [ ] tsc 0 错误
- [ ] vite build 成功
- [ ] test:stress 10/10 PASS
- [ ] verify:viz-colors exit 0
- [ ] 5 份分维度对抗审核报告
- [ ] 文档同步（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告 / v5.35 报告更新 / sw.js / pwa.test.ts）
- [ ] 自动 commit 完成
