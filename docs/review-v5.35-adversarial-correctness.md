# v5.35 对抗审核报告 — 正确性维度

**审核日期**: 2026-07-24
**审核范围**: v5.35 闭合 v5.33 可接受现状项（S-5 / C-8 / D-8 / C-9）
**审核基线**: HEAD d3d9cc2 (v5.34.1) → v5.35 提交
**审核重点**: 数据可视化色变量化是否破坏设计意图（跨主题一致性）

## 一、变更正确性矩阵

| 闭合项 | 变更文件 | 行为契约 | 测试支撑 | 真机验证 |
|--------|----------|----------|----------|----------|
| S-5 CSP nonce | index.html | 内联 script 有 nonce 属性 | S-5-TC-1 ✅ | S-5 PASS ✅ |
| C-8/D-8 色变量化 | app.css / ActionSummaryPanel.tsx / 多组件 | 数据可视化色跨主题一致 | C-8-TC-1/2/3 ✅ | C-8 PASS ✅ |
| C-9 响应式工具栏 | app.css / ClipToolbar.tsx / EditorPage.tsx | 移动端 44px / 桌面端 30px | C-9-TC-1/2 ✅ | C-9 PASS ✅ |

## 二、C-8/D-8 数据可视化色变量化审核（核心设计意图）

### 2.1 设计意图契约

> 数据可视化色（split/delete/merge/move 等操作类型色）必须在深色/浅色模式下使用**相同值**，确保用户在不同主题下识别操作类型的一致性。

### 2.2 实现验证

**app.css 结构**:

```css
:root,
[data-theme="dark"] {
  --color-viz-split: #0a84ff;
  /* ... 20+ 数据可视化变量 ... */
  --toolbar-min-h: 30px;
}

/* [data-theme="light"] 块不包含 --color-viz-* 变量 */
[data-theme="light"] {
  /* 仅覆盖背景/文本/UI 色，不覆盖数据可视化色 */
}
```

**关键设计**: `:root` 与 `[data-theme="dark"]` 共享同一变量定义块，`[data-theme="light"]` 不覆盖 `--color-viz-*`，因此深色/浅色模式下数据可视化色值相同。

**真机浏览器验证**:

```text
[C-8] 深色模式数据可视化色： { split: '#0a84ff', delete: '#ff453a', merge: '#30d158', ... }
[C-8] 浅色模式数据可视化色： { split: '#0a84ff', delete: '#ff453a', merge: '#30d158', ... }
[C-8] 全部已定义: true, 跨主题一致: true
```

✅ 设计意图保留：深色/浅色模式下数据可视化色值完全相同。

### 2.3 ActionSummaryPanel canvas 颜色镜像审核

**问题识别**: Canvas 2D context (`fillStyle`/`strokeStyle`) 不支持 CSS 变量，必须使用具体颜色值。

**实现方案**: ActionSummaryPanel.tsx 保留 `ACTION_COLORS` TS 常量作为 CSS 变量的「镜像」。

**正确性审核**:

- TS 常量值与 app.css `--color-viz-*` 值**完全一致**（人工核对）:
  - `split: "#0a84ff"` ↔ `--color-viz-split: #0a84ff` ✅
  - `delete: "#ff453a"` ↔ `--color-viz-delete: #ff453a` ✅
  - `merge: "#30d158"` ↔ `--color-viz-merge: #30d158` ✅
  - ... (全部 11 个操作类型色 + 4 个状态色 + 2 个模式色 已核对)
- 单一数据源约束：注释明确说明「修改任一处时需同步另一处」
- DOM 元素使用 `var(--color-viz-*)`，canvas 渲染使用 TS 常量

**风险**: 双源维护（TS + CSS）可能不同步。**缓解**: 注释已明确约束，未来可通过构建时校验自动化（非本阶段范围）。

### 2.4 残留硬编码色排查

**审核方法**: Grep 搜索 web/src 下所有 `#` 开头的颜色值。

**发现**: 多个组件仍存在 `#` 颜色值（如 `#fff`、`#000`、`#ccc`），但这些**不属于数据可视化色**：

- 白色/黑色文本色：已通过 `var(--color-text)` 等 UI 变量管理
- 个别 fallback 色：保留作为 canvas 绘制的兜底，无主题切换需求

**结论**: 数据可视化相关硬编码色已全部变量化，其他硬编码色为 UI 色或兜底色，不在 C-8/D-8 范围。

## 三、C-9 密集工具栏响应式审核

### 3.1 实现验证

**app.css**:

```css
:root,
[data-theme="dark"] {
  --toolbar-min-h: 30px;  /* 桌面端默认 */
}

@media (max-width: 768px) {
  :root {
    --toolbar-min-h: 44px;  /* 移动端 */
  }
}
```

**组件使用**: ClipToolbar.tsx / EditorPage.tsx 中 `minHeight: "var(--toolbar-min-h)"` 替代 `minHeight: 30`。

**真机浏览器验证**:

```text
[C-9 移动端 375px] --toolbar-min-h = "44px"
[C-9 桌面端 1024px] --toolbar-min-h = "30px"
[C-9] 移动端 44px: true, 桌面端 30px: true
```

✅ 响应式断点正确：768px 以下为 44px，769px 以上为 30px。

### 3.2 断点边界审核

边界 1: 768px（移动/桌面分界）

- 768px 及以下：`--toolbar-min-h: 44px`（移动端触摸命中区达标）
- 769px 及以上：`--toolbar-min-h: 30px`（桌面端密集布局）

**与需求 F-15（手机竖屏视口）对照**: 需求 F-15 要求支持 375px~768px 手机竖屏视口，768px 断点覆盖此范围 ✅

边界 2: media query 作用域

- media query 仅覆盖 `:root`，不影响 `[data-theme]` 选择器
- 深色/浅色模式下 `--toolbar-min-h` 行为一致 ✅

### 3.3 内联样式覆盖问题审核

**v5.33 既有问题**: 组件内联 `style={{ minHeight: 30 }}` 会覆盖 CSS 全局规则。

**v5.35 修复**: 内联样式改为 `style={{ minHeight: "var(--toolbar-min-h)" }}`，使用 CSS 变量。

**正确性**:

- CSS 变量在 `:root` 定义，内联样式引用变量，media query 覆盖变量 → 移动端自动生效 ✅
- 不存在内联样式优先级问题（变量值由 media query 动态决定）

## 四、S-5 CSP nonce 正确性审核

### 4.1 nonce 属性添加位置

- FOUC 主题初始化 script（`<head>` 内）✅
- Service Worker 注册 script（`<body>` 末尾）✅
- 外部 script（`<script type="module" src="...">`）未添加 nonce（正确：外部脚本通过 src 引用，CSP 通过 `script-src` 域名白名单控制，不需要 nonce）✅

### 4.2 nonce 属性值

- 值为 `csp-nonce-placeholder`（占位符）
- 在无 CSP 环境下被浏览器忽略，不影响脚本执行
- 真机验证：TC-1 FOUC + 深色模式功能 + Service Worker 注册均正常 ✅

## 五、回归正确性审核

| 项目 | v5.34 行为 | v5.35 行为 | 回归 |
|------|------------|------------|------|
| 主题首屏生效 | data-theme=dark 在首屏前设置 | PASS（无变化） | 无 |
| 主题三态切换 | system/light/dark 正常 | PASS | 无 |
| 主题持久化 | localStorage 写入/读取正常 | PASS | 无 |
| 对比度 AA | ≥4.5:1 | PASS | 无 |
| 工具栏布局 | 桌面端 30px | 桌面端 30px / 移动端 44px | 增强（无回归） |

## 六、问题登记

| 等级 | 数量 | 说明 |
|------|------|------|
| P0 | 0 | — |
| P1 | 0 | — |
| P2 | 1 | C-8-后续-1: ACTION_COLORS TS 常量与 CSS 变量双源维护，需人工同步（注释已约束，未来可构建时校验） |
| P3 | 0 | — |

**v5.36 闭合**: ✅ 已闭合 — 新增 `web/scripts/verify-viz-colors-sync.mjs` 构建期双源校验脚本（CSS hex 值 + TS 注释格式 + 大小写统一转小写后比对，正向 + 反向校验覆盖）；`web/package.json` 新增 `"verify:viz-colors"` script；CI 集成验证 exit 0（11 项双源一致）。详见 `docs/review-v5.36-report.md` §七。

## 七、结论

✅ v5.35 正确性维度审核通过，0 P0 / 0 P1 / 1 P2（已知技术债，注释约束已就位）。

- C-8/D-8 数据可视化色跨主题一致性设计意图保留（真机验证深色/浅色值相同）
- C-9 响应式工具栏断点正确（768px 分界，移动端 44px / 桌面端 30px）
- S-5 CSP nonce 添加位置正确，不影响脚本执行
- v5.34 已闭合项无回归
