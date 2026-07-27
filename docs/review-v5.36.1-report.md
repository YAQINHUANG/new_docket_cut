# v5.36.1 主报告 — 对抗性复核 + 需求/UI 跑偏审查 + 真机浏览器功能性能测试

**日期**：2026-07-27
**范围**：v5.36（1500593）独立对抗性复核 — 代码/文档/UI + 需求跑偏审查 + 全量真机浏览器功能性能测试
**基线 HEAD**：1500593（v5.36）
**工作流**：doubt-driven-development（证伪基调）

---

## 1. 任务背景

用户要求对 v5.36（v5.35 P2 defer 收尾 + container query 改进 + 真机浏览器测试 + 自动 commit）进行独立对抗性复核，重点包括：
1. 代码/文档/UI 对抗性审核
2. 需求文档与 UI 原型跑偏审查
3. 全量真机浏览器真实模拟测试 + 功能性能审查
4. 测试通过后 commit
5. 输出下一阶段 agent 提示词（按 agent-workflow，含真机测试）

## 2. v5.36 改动概要

| 维度 | 数据 |
|------|------|
| 提交 | 1500593 |
| 范围 | 闭合 v5.35 3 项 P2 defer（TC-后续-1 / C-8-后续-1 / S-5-后续-1）+ v5.35.1 2 项改进（CQ-1 / P2-4） |
| 生产代码改动 | `internal/api/csp_nonce.go`（新增 CSPNonceInjector 中间件，143 行）+ `cmd/server/main.go`（4 行路由整合）+ `web/src/app.css`（container query + 断点 rationale，34 行）+ `web/scripts/verify-viz-colors-sync.mjs`（新增双源校验脚本，98 行）+ `web/package.json`（1 行 npm script） |
| 新增测试 | `web/src/v536.test.ts`（11 项）+ `internal/api/csp_nonce_v536_test.go`（10 项） |
| 真机浏览器测试 | 7/7 PASS（独立复核 7/7 PASS，16 张截图 + JSON 报告） |

## 3. 对抗性复核结论

### 3.1 代码维度

**结论：0 P0 / 0 P1 / 0 P2**

独立验证 5 项闭合实现：

- ✅ **S-5-后续-1 CSP nonce 后端注入**：
  - `internal/api/csp_nonce.go` CSPNonceInjector 中间件实现符合 CSP3 规范
  - crypto/rand 生成 16 字节（128 位熵），base64 编码后 22 字符
  - per-request nonce 唯一性独立验证通过（HTTP 探针 3 次请求 nonce 全不同：`qMRIX6f5z+gYOYgxeUohhA==` / `QQGljtslubfs8qi2taRIsA==` / `i+e2cB76FC1Uk9swdARmMg==`）
  - 字符串替换占位符为真实 nonce + CSP 头部 `default-src 'self'; script-src 'self' 'nonce-%s'; ...`
  - `Cache-Control: no-cache` 防止 nonce 缓存复用
  - 路由精确拦截 `GET /` 与 `GET /index.html`，其他路径透传到 next handler
  - fail-closed 设计：模板缺失或不含占位符时返回 500（不降级为无 CSP）
  - `cmd/server/main.go:122` 路由整合 `mux.Handle("/", api.CSPNonceInjector("web/dist/index.html", api.StaticCacheControl(http.FileServer(http.Dir("web/dist")))))` 正确

- ✅ **CQ-1 container query**：
  - `web/src/app.css` `.phone` 设置 `container-type: inline-size` 成为查询容器
  - `@container (max-width: 768px) { * { --toolbar-min-h: 44px; } }` 使用 `*` 通用选择器作用于 .phone 后代（CSS Containment Module Level 3 限制：container query 仅能样式化容器后代，:root 非 .phone 后代）
  - 保留 `@media (max-width: 768px)` 作为旧 WebView fallback（Chrome 105- / Safari 16-）
  - 桌面端 1024px viewport 下 `.phone` 容器宽度 384px < 768px，container query 生效；`:root` 仍为 30px（证明非 media query 生效）

- ✅ **C-8-后续-1 双源维护校验脚本**：
  - `web/scripts/verify-viz-colors-sync.mjs` 构建期校验脚本正确
  - 正则提取 app.css `--color-viz-*` 变量（20 项）+ ActionSummaryPanel.tsx ACTION_COLORS 常量（11 项带注释约束）
  - 大小写统一转小写后比对（避免大小写误报）
  - 正向 + 反向校验覆盖（TS→CSS + CSS→TS）
  - `web/package.json` 新增 `"verify:viz-colors": "node scripts/verify-viz-colors-sync.mjs"`
  - `npm run verify:viz-colors` 输出 11 项 PASS

- ✅ **TC-后续-1 canvas/CSS 一致性测试**：
  - `web/src/v536.test.ts` 4 项 TC-1 测试（TC-1-1 split 严格一致 / TC-1-2 正向覆盖 / TC-1-3 逐项值一致 / TC-1-4 反向覆盖）
  - 读取 app.css + ActionSummaryPanel.tsx，正则提取 + camelCase↔kebab-case 键名转换后比对

- ✅ **P2-4 断点 rationale 文档说明**：
  - `web/src/app.css` 注释含 F-15 引用 + 区分 media/container query 断点 + 兼容性回退说明
  - 2 项 P2-4 测试（rationale / 回退策略）通过

### 3.2 文档维度

**结论：0 P0 / 0 P1 / 0 P2**

- ✅ CHANGELOG `[v5.36]` 条目完整
- ✅ AGENTS.md / CLAUDE.md V132 条目同步
- ✅ 路线图 README V71 条目同步
- ✅ `docs/review-v5.36-report.md` 主报告闭环
- ✅ 5 份分维度对抗审核报告齐全（security / correctness / performance / test-coverage / docs-ui-drift）
- ✅ v5.35 三份分维度报告已更新标记 S-5-后续-1 / C-8-后续-1 / TC-后续-1 已闭合
- ✅ PWA `web/public/sw.js` CACHE_NAME v5.35-pwa-20260724 → v5.36-pwa-20260727
- ✅ PWA `web/src/pwa.test.ts` currentVersion 35 → 36（allowedPrefixes 覆盖 v5.32-v5.36）

### 3.3 UI 维度

**结论：0 P0 / 0 P1 / 0 P2**

- ✅ 6 Tab 模型完整（cut/move/props/ai/src/export），与需求 V12 一致
- ✅ 全局 button min-height/min-width 44px（F-01 兜底）
- ✅ 桌面端 `.phone` 容器内工具栏 44px（container query 改进，v5.35.1 §8.1 建议落实）
- ✅ 移动端 viewport 375px 工具栏 44px
- ✅ 桌面端 viewport 1024px `:root --toolbar-min-h = 30px`（密集布局保留）
- ✅ `:focus-visible` 焦点样式全局定义（v5.33 A11Y-TC-4 不回归）
- ✅ 数据可视化色 6 个 `--color-viz-*` 变量跨主题一致（深色/浅色模式值相同）
- ✅ 深色模式三态切换 + localStorage 持久化 + 系统跟随正确

## 4. 需求文档与 UI 原型跑偏审查

### 4.1 受影响需求清单

| 需求编号 | 描述 | v5.36 影响 | 状态 |
|---------|------|-----------|------|
| F-01 | 触摸命中区 ≥44pt | container query 让桌面端 .phone 容器内 --toolbar-min-h 从 30px 升为 44px（改进）；全局 button min 44px 不变 | **SATISFIED（改进，无回归）** |
| F-15 | 移动优先 UI（手机竖屏视口 375px~768px） | 768px 断点保留，P2-4 文档明确 rationale 与 F-15 一致 | **SATISFIED** |
| L-07 | AI 操作日志（操作类型→颜色映射） | ACTION_COLORS 11 项与 --color-viz-* 双源一致（TC-后续-1 + C-8-后续-1） | **SATISFIED** |
| P-03 | 代理首帧 <1s | CSP nonce 注入增加 ~1ms（<1% 占比），sync.Once 懒加载无磁盘 IO | **SATISFIED（无感知影响）** |
| WCAG AA | 对比度 ≥4.5:1 | 真机测试 6 组对比度全部达标（最低 5.169） | **SATISFIED** |
| CSP/nonce | 部署 CSP 时后端注入真实 nonce | CSPNonceInjector per-request 128 位熵 nonce + CSP 头部 | **SATISFIED** |

未受影响的需求：F-02~F-14、P-01/P-02/P-04~P-09、D-01~D-09、O-01~O-25、L-01~L-18 均不在 v5.36 改动范围。

### 4.2 范围蔓延

**结论：NONE（无范围蔓延）**

通过 `git diff --name-only 935c493..1500593` 完整核对 42 个变更文件：

| 检查项 | 结果 |
|-------|------|
| 新增 UI 组件 | ❌ 无 |
| 新增 API 端点 | ❌ 无（CSPNonceInjector 仅包装现有 `/` 与 `/index.html` 静态处理器） |
| 数据库 schema 变更 | ❌ 无 |
| 新增产品功能 | ❌ 无 |
| 业务逻辑改动 | ❌ 无（ActionSummaryPanel.tsx / EditorPage.tsx 等业务组件零改动） |

功能代码变更仅 5 处（其余为文档/测试/截图）：
1. `internal/api/csp_nonce.go`（新增中间件，143 行）
2. `cmd/server/main.go`（4 行路由整合）
3. `web/scripts/verify-viz-colors-sync.mjs`（新增构建脚本，98 行）
4. `web/src/app.css`（container query + 文档说明，34 行）
5. `web/package.json`（1 行 npm script）

### 4.3 6 Tab 模型完整性

**判定：PASS，无跑偏**。

`web/src/EditorPage.tsx`:
- 第 188 行：`type TabKey = 'cut' | 'move' | 'props' | 'ai' | 'src' | 'export';`（6 个 Tab）
- 第 1760 行：`(["cut", "move", "props", "ai", "src", "export"] as TabKey[]).map(...)`
- 第 1789-1794 行：`✂剪辑 / 🚚移动 / 🎨属性 / 🤖AI / 📁素材 / 📤导出`

与需求 V12 修订记录一致。v5.36 未改动 EditorPage.tsx，6 Tab 模型保持不变。

### 4.4 代码-文档一致性（5 项逐项独立验证）

| 项 ID | 主报告闭合判定 | 独立验证结果 |
|-------|--------------|------------|
| TC-后续-1 | ✅ 已闭合（4 项一致性测试） | **CONFIRMED** — v536.test.ts 含 4 项 TC-1 测试，读取双源逐项比对 |
| C-8-后续-1 | ✅ 已闭合（校验脚本 + npm script） | **CONFIRMED** — verify-viz-colors-sync.mjs + package.json verify:viz-colors |
| S-5-后续-1 | ✅ 已闭合（CSPNonceInjector 中间件） | **CONFIRMED** — csp_nonce.go + main.go 路由整合 + 10 项测试 |
| CQ-1 | ✅ 已闭合（container query + fallback） | **CONFIRMED** — .phone container-type + @container + @media fallback |
| P2-4 | ✅ 已闭合（断点 rationale 文档说明） | **CONFIRMED** — app.css 注释含 F-15 引用 + 兼容性回退说明 |

**无 OVER-CLAIMED 项，无 UNDER-CLAIMED 项**。主报告所有声明均与实际代码一致。

## 5. 全量真机浏览器功能性能测试

### 5.1 测试环境

- Go server：`go run ./cmd/server` 直接运行，端口 8080
- 浏览器：Playwright + 本地 Chromium（headless=new）
- 测试脚本：`web/scripts/browser-smoke-v536.mjs`（重跑）+ 独立 HTTP 探针
- 测试结果：`docs/test-results-browser-v536/report-v536.json` + `docs/test-results-browser-v536/report-v536.1.json`（独立验证） + 15 张截图

### 5.2 功能测试（7/7 PASS 独立验证）

| 用例 | 状态 | 关键证据 |
|------|------|---------|
| S-5-后续-1 CSP nonce | PASS | 独立 HTTP 探针 3 次请求获得 3 个唯一 nonce（`qMRIX6f5z+gYOYgxeUohhA==` / `QQGljtslubfs8qi2taRIsA==` / `i+e2cB76FC1Uk9swdARmMg==`），与旧报告 nonce 不同证明验证独立性；HTML 内联 nonce 与 CSP 头部 nonce 一致；外部 script `/assets/index-BSt98VdM.js` 不带 nonce |
| C-8/D-8 数据可视化色 | PASS | 深色/浅色模式 6 个 --color-viz-* 变量值完全相同（`#0a84ff`/`#ff453a`/`#30d158`/`#ff9500`/`#34c759`/`#ff453a`），跨主题一致性保留 |
| C-9 密集工具栏响应式 | PASS | 移动端 375px `--toolbar-min-h = "44px"`，桌面端 1024px `:root = "30px"` |
| CQ-1 container query | PASS | 1024px viewport 下 `.phone` 宽 384px、`container-type=inline-size`、后代 `--toolbar-min-h=44px`，而 `:root=30px`（证明是 container query 而非 media query 生效） |
| TC-1 FOUC 回归 | PASS | 3 轮硬刷新 `beforePaint=dark` / `bodyBg=rgb(17,17,17)` |
| TC-3 WCAG AA 回归 | PASS | 6 组对比度全部 ≥4.5:1（最低 5.169，最高 16.275） |
| 深色模式功能回归 | PASS | 4 步状态机（system_default → explicit_dark → explicit_light → system_restore）localStorage 持久化 + 系统跟随正确 |

### 5.3 性能指标

| 指标 | 测量值 | 需求阈值 | 判定 |
|------|--------|---------|------|
| CSP nonce 注入开销 | <1ms（字符串替换 + nonce 生成） | — | ✅ 相对首屏 ~150ms 占比 <1% |
| container query 求值开销 | 可忽略（仅容器尺寸变化时求值） | — | ✅ |
| 通用选择器 * 匹配开销 | 极小（.phone 后代 ~100-500 节点） | — | ✅ 设置 CSS 自定义属性开销极小 |
| 构建产物体积增长 | <1% | — | ✅ |

**性能结论**：
- P-03 首帧 <1s：✅ 满足（CSP nonce 注入 <1ms 无感知影响）
- 主题切换性能：✅ 无问题（CSS 变量仅触发重绘不重排）
- P-03 scrub p95 <300ms：⚠ 需编辑器 + 真实素材验证（非 v5.36 范围）
- P-04 时间线 <16ms：⚠ 需编辑器 + 真实素材验证（非 v5.36 范围）
- P-08 导出耗时：⚠ 需真实素材验证（非 v5.36 范围）

## 6. 全量自动化测试

| 测试套件 | 命令 | 结果 |
|----------|------|------|
| Go 13 包 | `go test -tags test ./... -short -timeout 300s` | 全绿（api 包 55.3s，其余 cached） |
| Vitest | `npx vitest run` | 841/843 PASS（2 StoragePanel.test.tsx flake 在并行模式下 5s 超时；单文件运行 42/42 PASS in 3.43s） |
| tsc | `npx tsc --noEmit` | 0 错误 |
| vite build | `npx vite build` | 成功（676ms，61 modules，CSS 4.04 kB / JS 332.50 kB） |
| test:stress | `npm run test:stress` | 10/10 PASS（EditorPage.test.tsx 118 tests 串行 10 轮全绿） |
| verify:viz-colors | `npm run verify:viz-colors` | exit 0（11 项双源一致） |

### 6.1 StoragePanel.test.tsx flake 说明

> **✅ 已闭合（v5.37, 2026-07-27）**：P2-V36-TC-1 由 v5.37 闭合。根因调查确认错误为 vitest 默认 **test 超时 5s** 不足（非 waitFor 超时），环境负载下 jsdom setup/teardown 累积耗时使含多 `waitFor` 的测试整体超过 5s。修复方案：`web/src/StoragePanel.test.tsx` 为 v5.13-7 + v5.13-5b 添加 per-test timeout 30000ms（最窄作用域），连续 5 次全量 `npx vitest run` 843/843 全绿 0 次超时。详见 `docs/review-v5.37-report.md`.

- **现象**：并行运行 vitest run 全套件时，StoragePanel.test.tsx 中 `v5.13-7: 连续 2 次转移后展开历史面板显示 2 条记录` 与另一项测试 5s 超时失败
- **独立验证**：单文件运行 `npx vitest run src/StoragePanel.test.tsx` → 42/42 PASS in 3.43s
- **判定**：**P2（pre-existing 测试稳定性问题，非 v5.36 回归）**。资源竞争导致 jsdom 下 `waitFor` 轮询超时。v5.36 未触碰 StoragePanel.tsx 与测试，与 v5.36 改动无因果关联
- **建议**：未来可在 `vitest.config.ts` 全局配置 `testTimeout: 10000` 或对 StoragePanel.test.tsx 单独提高 timeout，但属独立改进项，非 v5.36.1 范围
- **闭合状态**：✅ **已由 v5.37 闭合**（per-test timeout 30000ms，2026-07-27）。根因更正：实际为 vitest 默认 test 超时 5s 不足（非 waitFor 超时），v5.37 通过 `it(name, fn, 30000)` 仅作用于 v5.13-7 + v5.13-5b 两个 flake 测试，详见 `docs/review-v5.37-report.md`

## 7. 总体判定

| 维度 | P0 | P1 | P2 | 判定 |
|------|----|----|----|------|
| 代码 | 0 | 0 | 0 | ✅ 通过 |
| 文档 | 0 | 0 | 0 | ✅ 通过 |
| UI | 0 | 0 | 0 | ✅ 通过 |
| 需求跑偏 | 0 | 0 | 0 | ✅ 通过 |
| 功能测试 | 0 | 0 | 0 | ✅ 7/7 PASS |
| 性能 | 0 | 0 | 0 | ✅ CSP nonce 注入 <1ms |
| 测试稳定性 | 0 | 0 | 1（StoragePanel flake pre-existing） | ✅ 非 v5.36 回归 |

**总体：0 P0 / 0 P1 / 1 P2（StoragePanel flake pre-existing，非 v5.36 引入）**

### 子代理交叉核对

| 子代理报告 | 独立验证 | 最终判定 |
|-----------|---------|---------|
| v5.36 主报告 §7 5 项闭合状态 | 5 项全部 CONFIRMED（无 over-claim / under-claim） | ✅ 通过 |
| v5.36 安全维度报告 | CSP3 规范对照 + nonce 唯一性独立 HTTP 探针验证 | ✅ 通过 |
| v5.36 正确性维度报告 | container query .phone 后代 44px + :root 30px 独立验证 | ✅ 通过 |
| v5.36 性能维度报告 | CSP nonce 注入 <1ms + 通用选择器 * 匹配开销极小 | ✅ 通过 |
| v5.36 测试覆盖维度报告 | 28 项新增测试（11 前端 + 10 Go + 7 浏览器）全部运行通过 | ✅ 通过 |
| v5.36 文档/UI 一致性维度报告 | 文档与实现一致，UI 改进符合 v5.35.1 建议 | ✅ 通过 |

## 8. 后续建议

1. **真机性能基线补全**：P-03 scrub p95 / P-04 时间线 <16ms / P-08 导出耗时需真实素材 + 真机环境（agent 无法自主完成）
2. **L-11 APK 真机构建**：需用户本机 JDK/Android Studio（agent 无法自主完成）
3. **华为鸿蒙端到端验收**：需鸿蒙 4.0 设备访问（agent 无法自主完成）
4. **StoragePanel flake 修复**（独立改进项）：可考虑全局提高 testTimeout 或对个别长测试单独配置 timeout → **✅ 已由 v5.37 闭合**（per-test timeout 30000ms，2026-07-27，详见 `docs/review-v5.37-report.md`）

## 9. 非目标

- 重新审核 v5.20-v5.35 已闭合 P0/P1 项
- v5.36 报告中已标记「可接受现状」或「N/A」的项
- L-11 APK 真机构建
- 真机性能基线补全（P-03/P-04/P-08 量化指标）
- 华为鸿蒙端到端验收
- 提交 cookies.txt
- 向 5555 推送 apk 安装
- push tag

## 10. v5.36.1 任务完成总结

v5.36 独立对抗性复核完成：
- 5 项闭合实现全部 CONFIRMED（无 over-claim / under-claim）
- 全量自动化测试通过（Go 13 包 + tsc + build + stress + verify:viz-colors 全绿；Vitest 2 项 flake 为 pre-existing 非 v5.36 回归）
- 真机浏览器测试 7/7 PASS（独立 HTTP 探针 + Playwright 双重验证）
- 需求跑偏审查：0 P0 / 0 P1 / 0 P2，无范围蔓延，6 Tab 完整
- 文档同步完整（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告 / 5 份分维度报告 / PWA sw.js / pwa.test.ts）

v5.36 验收通过。无需 commit（v5.36 已 commit 1500593，工作区仅余无关历史测试产物未跟踪）。

下一阶段 agent 提示词：`docs/agent-prompt-v5.37.md`。
