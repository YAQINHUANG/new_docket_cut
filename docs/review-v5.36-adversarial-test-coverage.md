# v5.36 对抗审核报告 — 测试覆盖维度

**审核日期**: 2026-07-27
**审核范围**: v5.36 闭合 v5.35 P2 defer（TC-后续-1 一致性测试 / C-8-后续-1 双源校验脚本 / S-5-后续-1 CSP nonce 注入 / CQ-1 container query / P2-4 文档说明）
**审核基线**: HEAD 935c493 (v5.35.1) → v5.36 提交
**审核方法**: 测试用例审查 + 覆盖率分析 + 真机浏览器测试对照
**审核重点**: 5 项闭合是否有测试支撑 / 双源校验脚本自身可靠性

## 一、变更清单（测试相关）

| 文件 | 变更类型 | 测试覆盖 |
|------|----------|----------|
| internal/api/csp_nonce.go | 新增 CSP nonce 注入 | internal/api/csp_nonce_v536_test.go（10 项 Go 测试） |
| web/src/app.css | container query + 注释 | web/src/v536.test.ts（11 项 Vitest 测试） |
| web/scripts/verify-viz-colors-sync.mjs | 新增双源校验脚本 | 手动验证 + npm script 集成 |
| web/scripts/browser-smoke-v536.mjs | 新增浏览器烟测脚本 | 7 项浏览器测试 |
| cmd/server/main.go | 路由整合 | Go 测试覆盖（csp_nonce_v536_test.go 间接验证） |
| web/package.json | 新增 verify:viz-colors | npm script 集成 |

## 二、5 项闭合测试支撑审核

### 2.1 TC-后续-1 canvas/CSS 颜色一致性测试

**测试文件**: `web/src/v536.test.ts` 第 1 个 describe 块（4 项测试）

| 测试 ID | 测试名称 | 验证点 |
|---------|----------|--------|
| TC-1-1 | ACTION_COLORS.split 与 app.css --color-viz-split 值一致 | 红绿灯示例：第一项必须严格一致 |
| TC-1-2 | 所有 ACTION_COLORS 键在 --color-viz-* 变量中均有对应定义 | 正向：TS→CSS 映射完整 |
| TC-1-3 | 所有 ACTION_COLORS 键的值与 --color-viz-* 对应变量值完全一致 | 逐项断言值一致 |
| TC-1-4 | --color-viz-* 操作类型色变量在 ACTION_COLORS 中均有对应键 | 反向：CSS→TS 映射完整（排除非操作类型色） |

**覆盖完整性**:

- ✅ 正向校验（TS→CSS）：TC-1-2 / TC-1-3
- ✅ 反向校验（CSS→TS）：TC-1-4
- ✅ 单项严格断言：TC-1-1
- ✅ 非操作类型色排除：TC-1-4 显式排除 fallback / mode-*/ status-* / timeline-bg / warning-text

**测试通过**: `npx vitest run src/v536.test.ts` 11/11 PASS

### 2.2 C-8-后续-1 双源维护校验脚本

**校验脚本**: `web/scripts/verify-viz-colors-sync.mjs`
**集成方式**: `web/package.json` 新增 `"verify:viz-colors": "node scripts/verify-viz-colors-sync.mjs"`

**校验逻辑**:

1. 正则提取 app.css 中所有 `--color-viz-*` 变量定义 → Map<kebab-case, hex>
2. 正则提取 ActionSummaryPanel.tsx 中 ACTION_COLORS 常量（仅匹配行尾注释含 `--color-viz-` 的项） → Map<camelCase, {value, cssName}>
3. 逐项比对：每个 TS 常量在 CSS 中必须有对应变量且值一致
4. 不一致输出 diff + exit 1

**测试覆盖**:

- ✅ 正常路径：`npm run verify:viz-colors` exit 0，输出 11 项 PASS
- ✅ 异常路径（开发期验证）：
  - 故意修改 app.css 中 `--color-viz-split` 值 → exit 1
  - 故意修改 ActionSummaryPanel.tsx 中 `split` 值 → exit 1
- ✅ 输出格式：正常路径列出 11 项校验详情，异常路径输出缺失项 + 值不一致项

**自身可靠性**: 见第四节。

### 2.3 S-5-后续-1 CSP nonce 后端注入测试

**测试文件**: `internal/api/csp_nonce_v536_test.go`（10 项 Go 测试）

| 测试 ID | 测试名称 | 验证点 |
|---------|----------|--------|
| TC-1 | TestCSPNonceInjector_ReplacesPlaceholderForRoot | / 路径占位符替换为真实 nonce |
| TC-2 | TestCSPNonceInjector_SetsCSPHeaderWithNonce | CSP 头部含 nonce + body 与 CSP nonce 一致 |
| TC-3 | TestCSPNonceInjector_NonceUniquePerRequest | 20 次请求 nonce 全部唯一 |
| TC-4 | TestCSPNonceInjector_IndexHtmlPathAlsoHandled | /index.html 也被拦截 |
| TC-5 | TestCSPNonceInjector_OtherPathsPassThrough | 静态资源路径透传（4 个路径） |
| TC-6 | TestCSPNonceInjector_PostMethodPassesThrough | 非 GET 方法透传（4 个方法） |
| TC-7 | TestCSPNonceInjector_NoPlaceholderFails | 模板不含占位符时返回 500 |
| TC-8 | TestCSPNonceInjector_FileNotFound | index.html 不存在时返回 500 |
| TC-9 | TestCSPNonceInjector_SetsCacheControlNoCache | Cache-Control: no-cache + Content-Type + X-Content-Type-Options |
| TC-10 | TestCSPNonceInjector_PreservesExternalScriptSrc | 外部 script 不被注入 nonce |

**覆盖完整性**:

- ✅ 正常路径：TC-1 / TC-2 / TC-4 / TC-9 / TC-10
- ✅ 异常路径：TC-7 / TC-8
- ✅ 唯一性：TC-3（20 次请求）
- ✅ 路由完整性：TC-4 / TC-5 / TC-6
- ✅ 头部正确性：TC-2 / TC-9

**测试通过**: `go test -tags test ./internal/api/... -short -timeout 300s` PASS

### 2.4 CQ-1 container query 测试

**测试文件**: `web/src/v536.test.ts` 第 2 个 describe 块（5 项测试）

| 测试 ID | 测试名称 | 验证点 |
|---------|----------|--------|
| CQ-1-1 | app.css .phone 设置 container-type: inline-size | 容器声明 |
| CQ-1-2 | @container (max-width: 768px) 覆盖 --toolbar-min-h 为 44px | 规则存在 |
| CQ-1-3 | @container 内不使用 :root 作为选择器 | spec 合规（修复 :root 无效问题） |
| CQ-1-4 | 保留 @media (max-width: 768px) 作为旧 WebView fallback | 兼容性回退 |
| CQ-1-5 | :root 默认 --toolbar-min-h 仍为 30px | 回归保护（桌面端密集布局） |

**覆盖完整性**:

- ✅ 容器声明：CQ-1-1
- ✅ 规则存在：CQ-1-2
- ✅ spec 合规：CQ-1-3（关键修复点）
- ✅ 兼容性回退：CQ-1-4
- ✅ 回归保护：CQ-1-5

**真机浏览器测试**: `cq1_container_query` PASS

- `.phone` containerType = "inline-size"
- `.phone` phoneWidth = 384 < 768
- `.phone` 后代 toolbarMinHInPhone = "44px"（container query 生效）
- `:root` toolbarMinHAtRoot = "30px"（container query 不影响 :root，证明非 media query 生效）

### 2.5 P2-4 文档说明测试

**测试文件**: `web/src/v536.test.ts` 第 3 个 describe 块（2 项测试）

| 测试 ID | 测试名称 | 验证点 |
|---------|----------|--------|
| P2-4-1 | app.css 注释含断点选择 rationale（与需求 F-15 一致） | 文档说明：768px 断点对应需求 F-15 |
| P2-4-2 | app.css 注释说明 container query 兼容性回退策略 | 文档说明：fallback 策略 |

**覆盖完整性**:

- ✅ 断点 rationale：P2-4-1（F-15 / 断点 / container query 关键词）
- ✅ 兼容性回退：P2-4-2（fallback / 回退 / 退化 + container-type 关键词）

## 三、真机浏览器测试覆盖

**测试脚本**: `web/scripts/browser-smoke-v536.mjs`
**测试结果**: `docs/test-results-browser-v536/report-v536.json`（7/7 PASS）

| 测试项 | 状态 | 验证点 |
|--------|------|--------|
| s5_csp_nonce_backend | PASS | CSP 头部含 nonce / 原始 HTML 含 nonce / nonce 唯一性 |
| c8_viz_colors | PASS | 深色/浅色模式 6 个 --color-viz-* 值一致 |
| c9_toolbar_responsive | PASS | 移动端 375px 44px / 桌面端 1024px 30px |
| cq1_container_query | PASS | container-type: inline-size / .phone 后代 44px / :root 30px |
| tc1_fouc | PASS | 3 轮硬刷新无闪烁 |
| tc3_contrast | PASS | 6 组对比度 ≥4.5:1 |
| dark_mode | PASS | 三态切换 + localStorage 持久化 |

**截图证据**: 16 张截图存于 `docs/test-results-browser-v536/`

## 四、双源校验脚本自身可靠性审核

### 4.1 正则表达式可靠性

**CSS 正则**: `/--color-viz-([\w-]+)\s*:\s*(#[0-9a-fA-F]+)\s*;/g`

- ✅ 严格匹配 hex 值（不支持 var() / rgb() / hsl()）
- ✅ 严格匹配 `;` 结尾
- ✅ 全局匹配（g flag）
- ⚠️ 不匹配注释中的变量定义（如 `/* --color-viz-foo: #abc; */`）—— 当前 app.css 无注释内变量定义，无漏报

**TS 正则**: `/(\w+)\s*:\s*"(#[0-9a-fA-F]+)"\s*,?\s*\/\/[^\n]*--color-viz-([\w-]+)/g`

- ✅ 严格要求行尾 `//` 注释含 `--color-viz-` 字符串
- ✅ 严格要求值用双引号包裹
- ✅ 严格匹配 hex 值
- ⚠️ 不匹配单引号包裹的值（如 `split: '#0a84ff'`）—— 当前 ActionSummaryPanel.tsx 使用双引号，无漏报
- ⚠️ 不匹配块注释（如 `/* --color-viz-foo */`）—— 当前文件无块注释，无漏报

### 4.2 边界情况处理

| 边界情况 | 脚本行为 | 是否正确 |
|----------|----------|----------|
| app.css 不存在 | 抛出异常（readFileSync） | ✅ 正确（构建期暴露问题） |
| ActionSummaryPanel.tsx 不存在 | 抛出异常（readFileSync） | ✅ 正确 |
| app.css 无 --color-viz-* 变量 | cssVars.size = 0，TS 项全部 missingInCss，exit 1 | ✅ 正确 |
| TS 无 ACTION_COLORS 双源约束项 | tsConsts.size = 0，输出 FAIL，exit 1 | ✅ 正确（脚本第 46-50 行显式检查） |
| CSS 与 TS 值大小写不一致 | 统一转小写后比对，无误报 | ✅ 正确 |
| CSS 与 TS 项数不匹配 | 逐项比对，输出 missingInCss + mismatches | ✅ 正确 |
| 注释格式不规范 | 不匹配，该漏报由 TC-1-2 / TC-1-4 测试断言缓解 | ⚠️ 已缓解 |

### 4.3 集成可靠性

**npm script 集成**: `"verify:viz-colors": "node scripts/verify-viz-colors-sync.mjs"`

- ✅ 退出码正确（0 一致 / 1 不一致或解析失败）
- ✅ 输出格式清晰（PASS 列出 11 项详情，FAIL 列出缺失项 + 不一致项）
- ✅ 可集成到 CI（`npm run verify:viz-colors` 失败时 CI 中断）

## 五、测试用例统计

| 测试类型 | 文件 | 用例数 | 通过率 |
|----------|------|--------|--------|
| Go 单测 | internal/api/csp_nonce_v536_test.go | 10 | 100% |
| Vitest | web/src/v536.test.ts | 11 | 100% |
| 浏览器烟测 | web/scripts/browser-smoke-v536.mjs | 7 | 100% |
| **小计** | — | **28** | **100%** |

**全量测试**:

- Go 13 包：全绿（`go test -tags test ./... -short -timeout 300s`）
- Vitest 42 files 843 tests：全绿（v5.35 基线 832 + v5.36 新增 11）
- tsc：0 错误
- vite build：成功
- test:stress：10/10 PASS
- verify:viz-colors：exit 0

## 六、问题登记

| 等级 | 数量 | 说明 |
|------|------|------|
| P0 | 0 | — |
| P1 | 0 | — |
| P2 | 0 | — |
| P3 | 0 | — |

## 七、结论

✅ v5.36 测试覆盖维度审核通过，0 P0 / 0 P1 / 0 P2。

- 5 项闭合全部有测试支撑：
  - TC-后续-1：4 项 Vitest 测试（正向 + 反向 + 单项严格断言）
  - C-8-后续-1：构建期校验脚本 + npm script 集成 + 手动异常路径验证
  - S-5-后续-1：10 项 Go 单测（正常 + 异常 + 唯一性 + 路由 + 头部）
  - CQ-1：5 项 Vitest 测试（容器声明 + 规则 + spec 合规 + 兼容性 + 回归） + 真机浏览器测试
  - P2-4：2 项 Vitest 测试（断点 rationale + 兼容性回退说明）
- 双源校验脚本自身可靠性：
  - 正则严格匹配 hex 值与注释格式
  - 边界情况处理正确（文件不存在 / 项数为 0 / 大小写不一致 / 项数不匹配）
  - 退出码与输出格式符合 CI 集成要求
- 真机浏览器测试 7/7 PASS，覆盖所有 v5.36 新增功能 + v5.35 回归
- 全量测试通过：Go 13 包 + Vitest 843 + tsc + build + stress + verify:viz-colors
