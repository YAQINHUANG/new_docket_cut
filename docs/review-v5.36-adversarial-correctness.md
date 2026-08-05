# v5.36 对抗审核报告 — 正确性维度

**审核日期**: 2026-07-27
**审核范围**: v5.36 闭合 v5.35 P2 defer（CQ-1 container query / C-8-后续-1 双源校验脚本 / TC-后续-1 一致性测试 / S-5-后续-1 CSP nonce 注入 / P2-4 文档说明）
**审核基线**: HEAD 935c493 (v5.35.1) → v5.36 提交
**审核方法**: 源码静态分析 + 真机浏览器测试 + CSS Containment spec 对照
**审核重点**: CQ-1 container query 是否破坏既有响应式行为 / 双源校验脚本是否误报漏报

## 一、变更清单（正确性相关）

| 文件 | 变更类型 | 正确性影响面 |
|------|----------|------------|
| web/src/app.css | 新增 container-type + @container 块 + 文档注释 | 响应式行为 |
| internal/api/csp_nonce.go | 新增 CSP nonce 注入 | nonce 正确性 + 路由正确性 |
| web/scripts/verify-viz-colors-sync.mjs | 新增双源校验脚本 | 校验脚本自身正确性 |
| web/src/v536.test.ts | 新增 11 项测试 | 测试覆盖 |
| cmd/server/main.go | 路由整合 | 路由正确性 |

## 二、CQ-1 container query 正确性审核

### 2.1 实现审查

**改造前（v5.35）**:

```css
@media (max-width: 768px) {
  :root { --toolbar-min-h: 44px; }
}
```

- 基于 viewport 宽度求值
- 桌面端 viewport ≥ 769px 时 `--toolbar-min-h = 30px`
- 桌面端「手机画框」（.phone 容器宽度 384px）内部工具栏仍为 30px（未按移动端规则渲染）

**改造后（v5.36）**:

```css
.phone { container-type: inline-size; ... }

@container (max-width: 768px) {
  * { --toolbar-min-h: 44px; }
}

@media (max-width: 768px) {
  :root { --toolbar-min-h: 44px; }
}
```

- `.phone` 设置 `container-type: inline-size` 成为 query container
- `@container (max-width: 768px)` 基于容器宽度求值
- container query 内使用通用选择器 `*` 覆盖 `.phone` 所有后代的 `--toolbar-min-h`
- 保留 `@media (max-width: 768px)` 作为旧 WebView fallback

### 2.2 正确性风险评估

#### 风险 1: container query 选择器使用 :root 导致规则无效 → 风险等级：已修复（v5.36 开发期发现并修复）

**分析**:

- CSS Containment Module Level 3 限制：container query 仅能样式化 query container 的**后代元素**
- `:root`（`<html>`）不是 `.phone` 的后代，container query 内 `:root` 选择器无效
- 初版实现错误使用 `:root`，导致 container query 规则不生效
- **修复**：改为通用选择器 `*`，作用于 `.phone` 所有后代，子元素经 CSS 自定义属性继承获得 44px 值

**验证**:

- `v536.test.ts` `CQ-1-3` 测试断言 `@container` 块内不使用 `:root` 作为选择器
- 真机浏览器测试 `cq1_container_query` PASS：.phone 容器宽度 384px < 768px，后代元素 `--toolbar-min-h = "44px"`，:root 仍为 `"30px"`（证明 container query 生效而非 media query）

#### 风险 2: 通用选择器 * 性能开销 → 风险等级：无

**分析**:

- `*` 选择器匹配 `.phone` 所有后代，但 `--toolbar-min-h` 是 CSS 自定义属性
- 自定义属性继承机制：子元素自动继承父元素的自定义属性值
- 浏览器仅在容器尺寸变化时求值 container query，非每次渲染
- 实际计算量极小（设置一个变量值，子元素继承）

**验证**: 真机浏览器测试页面加载正常，无性能问题。

#### 风险 3: container-type: inline-size 影响 .phone 布局 → 风险等级：低

**分析**:

- `container-type: inline-size` 将元素建立为 query container，对其 inline-axis（行内方向，即宽度）建立 containment
- **副作用**：元素的 inline-size 不再依赖子内容（containment），由父布局或显式 width 决定
- `.phone` 已显式设置 `width: min(100vw, max(384px, calc(100vh * 384 / 792)))`，不依赖子内容求值宽度
- 因此 `container-type: inline-size` 不影响 `.phone` 宽度计算

**验证**: 真机浏览器测试 `.phone` 容器宽度 = 384px（与 v5.35 一致）。

#### 风险 4: 旧 WebView 不支持 container query → 风险等级：已缓解

**分析**:

- Chrome 105+ / Safari 16+ / Edge 105+ 支持 CSS Containment Module Level 3
- 旧 WebView 不识别 `container-type` 与 `@container`，规则被忽略
- **fallback 行为**：旧 WebView 退化到 `@media (max-width: 768px)` 规则（v5.35 已验证）
- 桌面端旧 WebView viewport ≥ 769px 时 media query 不生效，`--toolbar-min-h = 30px`（v5.35 行为，可接受）
- 移动端旧 WebView viewport ≤ 768px 时 media query 生效，`--toolbar-min-h = 44px`（v5.35 行为）

**验证**:

- `v536.test.ts` `CQ-1-4` 测试断言保留 `@media (max-width: 768px)` fallback
- `v536.test.ts` `P2-4-2` 测试断言注释说明 fallback 策略

#### 风险 5: container query 与 media query 同时生效导致冲突 → 风险等级：无

**分析**:

- 移动端 viewport 375px 场景：
  - `@media (max-width: 768px)` 生效，`:root` 上 `--toolbar-min-h = 44px`
  - `.phone` 容器宽度 375px < 768px，`@container (max-width: 768px)` 生效，`.phone` 后代 `--toolbar-min-h = 44px`
  - 两者值一致，无冲突
- 桌面端 viewport 1024px 场景：
  - `@media (max-width: 768px)` 不生效（viewport > 768px），`:root` 保持 `--toolbar-min-h = 30px`
  - `.phone` 容器宽度 384px < 768px，`@container (max-width: 768px)` 生效，`.phone` 后代 `--toolbar-min-h = 44px`
  - :root 30px，.phone 后代 44px，**符合预期**（桌面端密集布局 30px，手机画框内移动端规则 44px）

**验证**: 真机浏览器测试 `cq1_container_query` PASS，`toolbarMinHInPhone = "44px"` 且 `toolbarMinHAtRoot = "30px"`。

### 2.3 CSS Containment Module Level 3 spec 对照

| 规范要求 | v5.36 实现 | 合规性 |
|----------|------------|--------|
| `container-type: inline-size` 建立查询容器 | `.phone` 设置 | ✅ |
| `@container <condition> { ... }` 语法 | `@container (max-width: 768px)` | ✅ |
| container query 仅样式化容器后代 | 使用 `*` 选择器作用于 .phone 后代 | ✅ |
| 不支持 container query 的环境忽略规则 | 保留 `@media` fallback | ✅ |

## 三、C-8-后续-1 双源校验脚本正确性审核

### 3.1 实现审查

**校验脚本**: `web/scripts/verify-viz-colors-sync.mjs`

- 正则提取 app.css 中 `--color-viz-([\w-]+)\s*:\s*(#[0-9a-fA-F]+)\s*;` → Map<kebab-case, hex>
- 正则提取 ActionSummaryPanel.tsx 中 `(\w+)\s*:\s*"(#[0-9a-fA-F]+)"\s*,?\s*\/\/[^\n]*--color-viz-([\w-]+)` → Map<camelCase, {value, cssName}>
- 逐项比对：每个 TS 常量在 CSS 中必须有对应变量且值一致
- 不一致输出 diff + exit 1

### 3.2 正确性风险评估

#### 风险 1: 正则误报（false positive） → 风险等级：低

**分析**:

- CSS 正则 `--color-viz-([\w-]+)\s*:\s*(#[0-9a-fA-F]+)\s*;` 严格要求 `;` 结尾
- TS 正则要求行尾注释含 `--color-viz-` 字符串
- 若 CSS 变量值非 hex 格式（如 `var(--other)` / `rgb(...)`）不会被匹配，可能漏报
- 当前所有 `--color-viz-*` 值均为 hex 格式（设计意图），无漏报风险

**验证**: `verify:viz-colors` 输出 11 项校验全部 PASS，与人工核对一致。

#### 风险 2: 正则漏报（false negative） → 风险等级：中

**分析**:

- **漏报场景 1**：若开发者新增 `--color-viz-new-var: #abc123;` 但不在 TS 中添加对应常量，脚本不会报错（脚本仅校验 TS 中已有的项）
- **缓解**：`v536.test.ts` `TC-1-4` 反向校验：所有 `--color-viz-*` 操作类型色变量必须在 ACTION_COLORS 中有对应键（排除非操作类型色：fallback / mode-*/ status-* / timeline-bg / warning-text）
- **漏报场景 2**：若开发者新增 TS 常量但注释不含 `--color-viz-`，脚本不会校验该项
- **缓解**：代码审查 + TC-1-2 测试断言 `actionColors.size >= 11`（当前 11 项），新增项必须带注释才会被纳入校验

**验证**:

- 故意修改 app.css 中 `--color-viz-split` 值，脚本 exit 1 报错（开发期验证）
- 故意修改 ActionSummaryPanel.tsx 中 `split` 值，脚本 exit 1 报错（开发期验证）

#### 风险 3: 大小写不一致导致误报 → 风险等级：无

**分析**:

- CSS hex 值大小写不敏感（`#0A84FF` 与 `#0a84ff` 等价）
- 脚本统一转为小写后比对：`cssVars.set(m[1], m[2].toLowerCase())` 与 `tsConsts.set(m[1], m[2].toLowerCase())`
- 不会因大小写差异误报

**验证**: 当前 CSS 与 TS 均使用小写 hex，校验 PASS。

#### 风险 4: 注释格式不一致导致漏报 → 风险等级：低

**分析**:

- TS 正则严格要求行尾注释格式：`// ... --color-viz-xxx`
- 若开发者写为 `/* --color-viz-xxx */` 块注释，不会被匹配
- **缓解**：ActionSummaryPanel.tsx 现有所有 ACTION_COLORS 项均使用行尾 `//` 注释，且注释中明确标注对应 CSS 变量名
- 代码审查 + TC-1-2 测试断言 `actionColors.size >= 11` 防止项数减少

**验证**: 当前 11 项全部使用 `// ... (--color-viz-xxx)` 格式，校验 PASS。

### 3.3 校验脚本输出正确性

**正常路径**（双源一致）:

```text
[verify-viz-colors] app.css 中 --color-viz-* 变量数: 20
[verify-viz-colors] ActionSummaryPanel.tsx 中 ACTION_COLORS 双源约束项: 11
[verify-viz-colors] PASS: ACTION_COLORS 与 --color-viz-* 双源一致
  已校验 11 项：
    split === --color-viz-split === #0a84ff
    ...
```

**异常路径**（双源不一致）:

- 输出缺失项（TS 中有但 CSS 中无）+ 值不一致项（TS 与 CSS 值不同）
- exit 1

**验证**: 当前正常路径输出 11 项 PASS。

## 四、S-5-后续-1 CSP nonce 注入正确性审核

### 4.1 nonce 生成正确性

**实现**: `crypto/rand.Read(b)` 生成 16 字节 → `base64.StdEncoding.EncodeToString(b)` 编码

**验证**:

- `TestCSPNonceInjector_ReplacesPlaceholderForRoot` 断言 nonce 长度 ≥ 22 字符（16 字节 base64 编码后 22 字符）
- `TestCSPNonceInjector_NonceUniquePerRequest` 20 次请求 nonce 全部唯一
- 真机浏览器测试 `uniquenessCheck` 3 次请求 nonce 全部不同

### 4.2 字符串替换正确性

**实现**: `strings.ReplaceAll(tmpl, cspNoncePlaceholder, fmt.Sprintf(`nonce="%s"`, nonce))`

**验证**:

- `TestCSPNonceInjector_ReplacesPlaceholderForRoot` 断言响应不含 `csp-nonce-placeholder` 字符串
- 同次请求中 2 个占位符替换为相同 nonce（同一请求内 nonce 一致）
- `TestCSPNonceInjector_PreservesExternalScriptSrc` 验证外部 script（有 src）不被注入 nonce

### 4.3 路由拦截正确性

**实现**: 仅拦截 `GET /` 与 `GET /index.html`

**验证**:

- `TestCSPNonceInjector_IndexHtmlPathAlsoHandled` 验证 `/index.html` 被拦截
- `TestCSPNonceInjector_OtherPathsPassThrough` 验证 4 个静态资源路径透传
- `TestCSPNonceInjector_PostMethodPassesThrough` 验证 4 个非 GET 方法透传

## 五、回归正确性审核

| 项目 | v5.35 状态 | v5.36 状态 | 回归风险 |
|------|------------|------------|----------|
| 移动端 viewport 375px 工具栏 44px | PASS | PASS（真机测试） | 无（media query + container query 同时生效，值一致） |
| 桌面端 viewport 1024px 工具栏 30px | PASS | PASS（真机测试，:root 仍为 30px） | 无（media query 不生效，:root 保持 30px） |
| 桌面端 .phone 容器内工具栏 | 30px（v5.35 缺陷） | 44px（v5.36 修复） | 改进（符合 v5.35.1 §8.1 建议） |
| 数据可视化色跨主题一致 | PASS | PASS | 无 |
| FOUC 主题初始化 | PASS | PASS | 无（nonce 注入不影响 script 执行） |
| WCAG AA 对比度 | PASS | PASS | 无 |
| 深色模式三态切换 | PASS | PASS | 无 |
| 外部 script 加载 | N/A | PASS | 无（外部 script 不被注入 nonce） |

## 六、问题登记

| 等级 | 数量 | 说明 |
|------|------|------|
| P0 | 0 | — |
| P1 | 0 | — |
| P2 | 0 | — |
| P3 | 0 | — |

## 七、结论

✅ v5.36 正确性维度审核通过，0 P0 / 0 P1 / 0 P2。

- CQ-1 container query 实现符合 CSS Containment Module Level 3 spec：
  - `.phone` 设置 `container-type: inline-size` 成为查询容器
  - container query 内使用通用选择器 `*` 作用于 .phone 后代（修复 :root 选择器无效问题）
  - 保留 media query fallback 兼容旧 WebView
  - container query 与 media query 同时生效时无冲突（值一致或语义独立）
- C-8-后续-1 双源校验脚本正确性：
  - 正则严格匹配 CSS hex 值与 TS 注释格式
  - 大小写统一转小写后比对，无大小写误报
  - 正向 + 反向校验覆盖（TS→CSS + CSS→TS）
  - 漏报场景已通过测试断言缓解（TC-1-2 / TC-1-4）
- S-5-后续-1 CSP nonce 注入正确性：
  - nonce 生成使用 crypto/rand 128 位熵
  - 字符串替换全局一致（同次请求所有占位符替换为相同 nonce）
  - 路由拦截精确（仅 GET / 与 GET /index.html）
- v5.35 已闭合项无回归
- 桌面端「手机画框」内部工具栏从 30px 改进为 44px（符合 v5.35.1 改进建议）
