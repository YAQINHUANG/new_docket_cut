# v5.36 主报告 — v5.35 P2 defer 收尾 + container query 改进 + 真机浏览器测试 + 自动 commit

**报告时间**: 2026-07-27
**基线**: 935c493 (v5.35.1) → v5.36
**工作流**: codex-engineering-workflows / code-review-bugfix（6 阶段）
**需求文档**: docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md V11

## 一、任务背景

v5.35 闭合 v5.33 四项「可接受现状」P2（S-5 CSP nonce / C-8/D-8 数据可视化色变量化 / C-9 密集工具栏响应式）。v5.35 对抗审核登记 3 项 P2 defer，v5.35.1 提出 2 项改进建议，本阶段将其收尾闭合：

| ID | 维度 | 说明 | v5.35 处理 | v5.36 处理 |
|----|------|------|-----------|-----------|
| TC-后续-1 | 测试覆盖 | C-8 未单独测试 canvas 颜色镜像（ACTION_COLORS）与 CSS 变量（--color-viz-*）值一致性 | defer v5.36 | 新增 4 项一致性测试 |
| C-8-后续-1 | 正确性 | ACTION_COLORS TS 常量与 --color-viz-* CSS 变量双源维护 | defer v5.36 | 新增构建期校验脚本 + npm script 集成 |
| S-5-后续-1 | 安全 | 部署 CSP 时需后端注入真实 nonce（v5.35 http.FileServer 无法注入）| defer v5.36 | 后端 CSPNonceInjector 中间件实现 per-request nonce 注入 + CSP 头部 |
| CQ-1 | 正确性 | media query 基于 viewport，桌面端「手机画框」内部未按移动端规则渲染 | v5.35.1 提出 | 改用 container query + 保留 media query fallback |
| P2-4 | 文档/UI | media query 断点 768px 选择说明可加强 | v5.35.1 提出 | 文档补注断点选择 rationale |

## 二、工作流执行（code-review-bugfix 6 阶段）

### 阶段 1：确定范围

读取以下文件确认闭合标准：

- `docs/review-v5.35-report.md` §7（3 项 P2 defer 明细）
- `docs/review-v5.35-adversarial-{security,correctness,test-coverage}.md`（defer 明细）
- `docs/review-v5.35.1-report.md` §7/§8（CQ-1 + P2-4 改进建议）
- `web/src/app.css`（CSS 变量体系 + media query）
- `web/src/ActionSummaryPanel.tsx`（ACTION_COLORS TS 常量双源维护）
- `web/index.html`（CSP nonce 占位符）
- 后端静态服务代码：`cmd/server/main.go` + `internal/api/`（确认 http.FileServer 静态服务方式）

### 阶段 2：结构化审核

确认 5 项的闭合标准：

- **TC-后续-1 canvas/CSS 一致性测试**：Vitest 读取 app.css + ActionSummaryPanel.tsx，逐项断言值一致
- **C-8-后续-1 双源维护校验脚本**：Node.js 脚本 parse + 比对，集成到 `npm run verify:viz-colors`
- **S-5-后续-1 CSP nonce 后端注入**：Go 中间件拦截 `GET /` 与 `GET /index.html`，per-request nonce + CSP 头部
- **CQ-1 container query**：`.phone` 设置 `container-type: inline-size` + `@container (max-width: 768px)`，保留 `@media` fallback
- **P2-4 文档说明**：app.css 注释补注断点 768px 选择 rationale

**规范对照**：

- CSP3 规范确认 nonce 属性用法与 CSP 头部 directive
- CSS Containment Module Level 3 spec 确认 container-type + @container 语法与限制
- container query 仅能样式化 query container 后代（关键限制，影响选择器选择）

### 阶段 3：分级问题

5 项均为 P2（defer/改进），本阶段为收尾，不涉及 P0/P1。

### 阶段 4：系统化调试

按 doubt-driven-development 方法论：

1. 复现 v5.35 桌面端 .phone 容器内工具栏 30px 缺陷
2. 验证 container query 浏览器兼容性（Chrome 105+ / Safari 16+ / Edge 105+ 支持）
3. 验证后端 index.html 服务方式（grep http.FileServer 确认）
4. 评估 CSP nonce 注入方案可行性（最小改造 + 不破坏 SPA 路由）
5. 验证修复（Go 单测 + 浏览器测试）

### 阶段 5：回归修复 TDD（RED → GREEN → REFACTOR）

#### RED：编写失败测试

**TC-后续-1 canvas/CSS 一致性测试**（`web/src/v536.test.ts` 4 项）：

- TC-1-1：ACTION_COLORS.split === app.css --color-viz-split 值
- TC-1-2：所有 ACTION_COLORS 键在 --color-viz-* 变量中均有对应定义
- TC-1-3：所有 ACTION_COLORS 键的值与 --color-viz-* 对应变量值完全一致
- TC-1-4：--color-viz-* 操作类型色变量在 ACTION_COLORS 中均有对应键（排除非操作类型色）

**C-8-后续-1 双源维护校验脚本**（`web/scripts/verify-viz-colors-sync.mjs`）：

- 脚本 exit code 0（双源一致）/ 1（不一致）
- 手动验证：故意改一处值，脚本 exit 1

**CQ-1 container query**（`web/src/v536.test.ts` 5 项）：

- CQ-1-1：app.css .phone 设置 container-type: inline-size
- CQ-1-2：@container (max-width: 768px) 覆盖 --toolbar-min-h 为 44px
- CQ-1-3：@container 内不使用 :root 作为选择器（CSS Containment 限制）
- CQ-1-4：保留 @media (max-width: 768px) 作为旧 WebView fallback
- CQ-1-5：:root 默认 --toolbar-min-h 仍为 30px

**S-5-后续-1 CSP nonce 后端注入**（`internal/api/csp_nonce_v536_test.go` 10 项）：

- TC-1：/ 路径占位符替换为真实 nonce
- TC-2：CSP 头部含 nonce + body 与 CSP nonce 一致
- TC-3：20 次请求 nonce 全部唯一
- TC-4：/index.html 也被拦截
- TC-5：静态资源路径透传（4 个路径）
- TC-6：非 GET 方法透传（4 个方法）
- TC-7：模板不含占位符时返回 500
- TC-8：index.html 不存在时返回 500
- TC-9：Cache-Control: no-cache + Content-Type + X-Content-Type-Options
- TC-10：外部 script 不被注入 nonce

**P2-4 文档说明**（`web/src/v536.test.ts` 2 项）：

- P2-4-1：app.css 注释含断点选择 rationale（与需求 F-15 一致）
- P2-4-2：app.css 注释说明 container query 兼容性回退策略

#### GREEN：实现功能使测试通过

**A TC-后续-1 canvas/CSS 一致性测试**：

- 新增 `web/src/v536.test.ts` 第 1 个 describe 块
- 读取 `app.css` + `ActionSummaryPanel.tsx` 文件内容
- 正则提取 CSS 变量与 TS 常量，逐项比对值

**B C-8-后续-1 双源维护校验脚本**：

- 新增 `web/scripts/verify-viz-colors-sync.mjs`
- 正则提取 app.css `--color-viz-*` 变量 + ActionSummaryPanel.tsx ACTION_COLORS 常量
- 逐项比对，不一致输出 diff + exit 1
- `web/package.json` 新增 `"verify:viz-colors": "node scripts/verify-viz-colors-sync.mjs"`

**C CQ-1 container query**：

- `web/src/app.css` `.phone` 选择器添加 `container-type: inline-size`
- 新增 `@container (max-width: 768px) { * { --toolbar-min-h: 44px; } }`（使用 `*` 通用选择器作用于 .phone 后代）
- 保留 `@media (max-width: 768px)` 作为旧 WebView fallback

**D S-5-后续-1 CSP nonce 后端注入**：

- 新增 `internal/api/csp_nonce.go` 实现 CSPNonceInjector 中间件
- 懒加载 index.html 模板（sync.Once）
- 生成 per-request nonce（crypto/rand 16 字节 + base64 编码）
- 字符串替换占位符 + 设置 CSP 头部
- `cmd/server/main.go` 路由整合：`mux.Handle("/", api.CSPNonceInjector("web/dist/index.html", api.StaticCacheControl(http.FileServer(http.Dir("web/dist")))))`

**E P2-4 文档说明**：

- `web/src/app.css` 注释补注断点 768px 选择 rationale（与需求 F-15 一致）
- 区分 media query viewport 断点与 container query 容器断点
- 说明 container query 选择器使用 * 而非 :root 的理由（CSS Containment 限制）
- 说明兼容性回退策略

#### REFACTOR：代码精简

- 测试与校验脚本命名统一（v536 前缀）
- container query 兼容性回退策略文档化（app.css 注释）
- CSP nonce 注入方案注释清晰（csp_nonce.go + main.go）

### 阶段 6：重新审核 + 真机浏览器测试

执行 5 维度对抗审核 + 真机浏览器测试，详见下文章节。

## 三、真机浏览器测试

### 3.1 测试环境

- Go server：直接运行 `go run ./cmd/server`（Docker 不可用降级方案），端口 8080
- 浏览器：Playwright + 本地 Chromium
- 测试脚本：`web/scripts/browser-smoke-v536.mjs`
- 测试结果：`docs/test-results-browser-v536/report-v536.json` + 16 张截图

### 3.2 测试结果（7/7 PASS）

#### S-5-后续-1 CSP nonce 后端注入验证 — PASS

- CSP 头部：`default-src 'self'; script-src 'self' 'nonce-Lq1AzRSty3Mnrn8WLqMOlg=='; ...`
- 原始 HTML 含 2 个 nonce 属性（FOUC + SW 注册脚本），与 CSP nonce 一致
- 外部 script `/assets/index-BSt98VdM.js` 不带 nonce（CSP `script-src 'self'` 允许）
- 3 次请求 nonce 全部不同（`R6wYKjgIZHZTZbH2fpU//w==` / `c7TScG7CNXGY/GTItOd2CQ==` / `jYb+xEGuSb7h6XOkfBRhkA==`）
- 截图：`S-5-csp-nonce-backend.png`

#### C-8/D-8 数据可视化色验证 — PASS

- 深色模式 6 个 --color-viz-* 变量值：`#0a84ff` / `#ff453a` / `#30d158` / `#ff9500` / `#34c759` / `#ff453a`
- 浅色模式 6 个 --color-viz-* 变量值：完全相同
- `allDefined: true`，`crossThemeEqual: true`
- 截图：`C-8-viz-dark.png` / `C-8-viz-light.png`

#### C-9 密集工具栏响应式验证 — PASS

- 移动端 375px：`--toolbar-min-h = "44px"`（触摸命中区达标）
- 桌面端 1024px：`--toolbar-min-h = "30px"`（:root 密集布局保留）
- `mobilePass: true`，`desktopPass: true`
- 截图：`C-9-toolbar-mobile-375.png` / `C-9-toolbar-desktop-1024.png`

#### CQ-1 container query 验证 — PASS

- `.phone` container-type = "inline-size"
- `.phone` 容器宽度 = 384px < 768px
- `.phone` 后代元素 `--toolbar-min-h = "44px"`（container query 生效）
- `:root` `--toolbar-min-h = "30px"`（container query 不影响 :root，证明非 media query 生效）
- 截图：`CQ-1-container-query-desktop-1024.png`

#### TC-1 FOUC 回归 — PASS

- 3 轮硬刷新（`bypassCache: true`）
- `themeBeforePaint = "dark"` / `themeAfterRender = "dark"` / `bodyBg = "rgb(17, 17, 17)"`
- 截图：`TC-1-fouc-dark-{1,2,3}.png`

#### TC-3 WCAG AA 回归 — PASS

- 6 组文本对比度全部 ≥4.5:1：
  - 深色 body 16.275 / button 5.169 / muted 7.324
  - 浅色 body 15.626 / button 5.169 / muted 5.742
- 截图：`TC-3-contrast-{dark,light}.png`

#### 深色模式功能回归 — PASS

- 4 步状态机（system_default → explicit_dark → explicit_light → system_restore）
- localStorage 持久化 + 系统跟随正确
- 截图：`TC-dark-mode-{1,2,4,6}-*.png`

## 四、全量验证

| 验证项 | 结果 |
|--------|------|
| Go 13 包（`go test -tags test ./... -short -timeout 300s`） | ok（全绿） |
| Vitest 全量（`npx vitest run`） | 843/843 全绿（42 files，v5.35 基线 832 + 新增 11） |
| tsc（`npx tsc --noEmit`） | 0 错误 |
| vite build（`npx vite build`） | 成功（282ms，61 modules） |
| test:stress（`npm run test:stress`） | 10/10 PASS |
| verify:viz-colors（`npm run verify:viz-colors`） | exit 0（11 项双源一致） |

## 五、5 维度对抗审核

5 份分维度报告齐全：

- `docs/review-v5.36-adversarial-security.md`（重点：CSP nonce 后端注入安全风险 + SPA 路由完整性）
- `docs/review-v5.36-adversarial-correctness.md`（重点：container query 既有响应式行为 + 双源校验脚本误报漏报）
- `docs/review-v5.36-adversarial-performance.md`（重点：container query 求值开销 + CSP nonce 注入首屏影响）
- `docs/review-v5.36-adversarial-test-coverage.md`（重点：5 项闭合测试支撑 + 双源校验脚本自身可靠性）
- `docs/review-v5.36-adversarial-docs-ui-drift.md`（重点：文档与实现一致性 + container query 兼容性回退说明）

### 汇总去重后：**0 P0 / 0 P1 / 0 P2**

| 维度 | P0 | P1 | P2 |
|------|----|----|----|
| 安全 | 0 | 0 | 0（CSP nonce 注入符合 CSP3 规范，SPA 路由完整性未破坏） |
| 正确性 | 0 | 0 | 0（container query 修复 :root 选择器无效问题，双源校验脚本正则严格） |
| 性能 | 0 | 0 | 0（CSP nonce 注入 <1ms，container query 求值开销可忽略） |
| 测试覆盖 | 0 | 0 | 0（5 项闭合全部有测试支撑，双源校验脚本自身可靠性已审核） |
| 文档/UI 一致性 | 0 | 0 | 0（文档与实现一致，UI 改进符合 v5.35.1 建议） |

## 六、文档同步

- `CHANGELOG.md`：新增 `[v5.36]` 条目
- `AGENTS.md` / `CLAUDE.md`：新增 V132 条目
- `docs/superpowers/plans/README.md`：新增 V71 条目
- 本主报告：`docs/review-v5.36-report.md`
- 更新 v5.35 三份分维度报告标记 S-5-后续-1 / C-8-后续-1 / TC-后续-1 已闭合
- PWA `web/public/sw.js`：`CACHE_NAME` v5.35-pwa-20260724 → v5.36-pwa-20260727
- PWA `web/src/pwa.test.ts`：`currentVersion` 35 → 36（allowedPrefixes 覆盖 v5.32-v5.36）

## 七、v5.35 P2 defer 闭合状态

| 项 ID | 维度 | v5.35 登记 | v5.36 闭合实现 | 闭合判定 |
|-------|------|-----------|---------------|---------|
| TC-后续-1 | 测试覆盖 | C-8 未单独测试 canvas 颜色镜像与 CSS 变量值一致性 | 新增 `web/src/v536.test.ts` 4 项一致性测试（正向 + 反向 + 单项严格断言） | ✅ 已闭合 |
| C-8-后续-1 | 正确性 | ACTION_COLORS TS 常量与 --color-viz-* CSS 变量双源维护 | 新增 `web/scripts/verify-viz-colors-sync.mjs` 构建期校验脚本 + `npm run verify:viz-colors` 集成 | ✅ 已闭合 |
| S-5-后续-1 | 安全 | 部署 CSP 时需后端注入真实 nonce（v5.35 http.FileServer 无法注入） | 新增 `internal/api/csp_nonce.go` CSPNonceInjector 中间件，per-request nonce + CSP 头部 | ✅ 已闭合 |
| CQ-1 | 正确性 | media query 基于 viewport，桌面端「手机画框」内部未按移动端规则渲染 | 改用 container query（.phone container-type: inline-size + @container），保留 media query fallback | ✅ 已闭合 |
| P2-4 | 文档/UI | media query 断点 768px 选择说明可加强 | app.css 注释补注断点选择 rationale（与需求 F-15 一致） | ✅ 已闭合 |

## 八、非目标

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

## 九、v5.36 任务完成总结

v5.35 3 项 P2 defer + v5.35.1 2 项改进建议全部闭合：

- TC-后续-1：4 项 canvas/CSS 一致性测试
- C-8-后续-1：构建期双源校验脚本 + npm script 集成
- S-5-后续-1：CSPNonceInjector 后端中间件 per-request nonce 注入 + CSP 头部
- CQ-1：container query 改进（桌面端 .phone 容器内移动端规则生效）+ media query fallback
- P2-4：断点 768px 选择 rationale 文档说明

全量验证 Go 13 包 ok + 前端 843/843 全绿 + tsc 零错误 + vite build + test:stress 10/10 + verify:viz-colors exit 0。

5 份分维度对抗审核报告 + 主报告，0 P0 / 0 P1 / 0 P2。

真机浏览器测试 7/7 PASS。

详见本报告各章节。
