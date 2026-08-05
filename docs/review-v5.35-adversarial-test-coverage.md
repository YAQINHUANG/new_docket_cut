# v5.35 对抗审核报告 — 测试覆盖维度

**审核日期**: 2026-07-24
**审核范围**: v5.35 闭合 v5.33 可接受现状项
**审核基线**: HEAD d3d9cc2 (v5.34.1) → v5.35 提交
**审核重点**: 4 项闭合（S-5 / C-8 / D-8 / C-9）是否有充分测试支撑

## 一、测试覆盖矩阵

| 闭合项 | 单元测试 | 真机浏览器测试 | 回归测试 | 覆盖判定 |
|--------|----------|----------------|----------|----------|
| S-5 CSP nonce | S-5-TC-1 ✅ | S-5 PASS ✅ | TC-1 FOUC ✅ | 充分 |
| C-8 色变量化 | C-8-TC-1/2/3 ✅ | C-8 PASS ✅ | TC-3 AA ✅ | 充分 |
| D-8 色变量化 | 与 C-8 合并 ✅ | 与 C-8 合并 ✅ | — | 充分 |
| C-9 响应式 | C-9-TC-1/2 ✅ | C-9 PASS ✅ | — | 充分 |

## 二、单元测试审核（web/src/v535.test.ts）

### 2.1 S-5-TC-1: index.html 内联 script 标签均有 nonce 属性

```typescript
it("S-5-TC-1: index.html 内联 script 标签均有 nonce 属性", () => {
  const scriptTags = indexHtml.match(/<script\b[^>]*>/g) || [];
  expect(scriptTags.length).toBeGreaterThanOrEqual(2);
  const inlineScripts = scriptTags.filter((t) => !/\bsrc=/.test(t));
  expect(inlineScripts.length).toBeGreaterThanOrEqual(2);
  for (const tag of inlineScripts) {
    expect(tag).toMatch(/\bnonce\s*=/);
  }
});
```

**覆盖维度**:

- ✅ 内联 script 数量 ≥2（FOUC + SW 注册）
- ✅ 外部 script（有 src）排除
- ✅ 每个内联 script 必须有 nonce 属性

**缺失覆盖**:

- ⚠️ 未验证 nonce 值非空（但真机测试已覆盖）

### 2.2 C-8-TC-1: app.css :root 定义数据可视化色 CSS 变量

```typescript
it("C-8-TC-1: app.css :root 定义数据可视化色 CSS 变量", () => {
  const rootMatch = appCss.match(/:root\s*,\s*\[data-theme="dark"\]\s*\{([^}]*)\}/);
  expect(rootMatch).not.toBeNull();
  expect(rootBlock).toMatch(/--color-viz-(split|delete|merge)/);
  expect(rootBlock).toMatch(/--color-viz-(status-ready|status-missing)/);
});
```

**覆盖维度**:

- ✅ `:root` 与 `[data-theme="dark"]` 共享定义块
- ✅ 包含操作类型色（split/delete/merge）
- ✅ 包含状态色（status-ready/status-missing）

### 2.3 C-8-TC-2: 数据可视化色在 [data-theme=light] 下不被覆盖

```typescript
it("C-8-TC-2: 数据可视化色在 [data-theme=light] 下不被覆盖（跨主题一致）", () => {
  const lightMatch = appCss.match(/\[data-theme="light"\]\s*\{([^}]*)\}/);
  expect(lightBlock).not.toMatch(/--color-viz-/);
});
```

**覆盖维度**:

- ✅ `[data-theme="light"]` 块不包含 `--color-viz-*` 变量
- ✅ 验证设计意图：跨主题一致性

### 2.4 C-8-TC-3: 工具栏最小尺寸变量

```typescript
it("C-8-TC-3: app.css 定义密集工具栏最小尺寸 CSS 变量", () => {
  expect(appCss).toMatch(/--toolbar-min-h:\s*30px/);
});
```

### 2.5 C-9-TC-1: 移动端 media query

```typescript
it("C-9-TC-1: 移动端 media query (max-width: 768px) 设置工具栏最小尺寸 ≥44px", () => {
  const mobileMediaMatch = appCss.match(/@media\s*\(\s*max-width:\s*768px\s*\)\s*\{([^}]*)\}/);
  expect(mobileBlock).toMatch(/--toolbar-min-h:\s*44px/);
});
```

### 2.6 C-9-TC-2: 桌面端默认 30px

```typescript
it("C-9-TC-2: :root 默认 --toolbar-min-h 为 30px（桌面端密集布局）", () => {
  expect(rootMatch![1]).toMatch(/--toolbar-min-h:\s*30px/);
});
```

## 三、真机浏览器测试审核（browser-smoke-v535.mjs）

### 3.1 S-5 CSP nonce 验证

**测试步骤**:

1. 打开 <http://localhost:8080>
2. 提取所有 `<script>` 标签
3. 验证每个内联 script 有 nonce 属性

**实测结果**:

```text
[S-5] 找到 3 个 script 标签
  [0] inline=true nonce="csp-nonce-placeholder" (FOUC 脚本)
  [1] inline=false nonce="" (外部模块)
  [2] inline=true nonce="csp-nonce-placeholder" (SW 注册)
[S-5] 内联 script 数: 2, 全部有 nonce: true
[S-5] 结果: PASS
```

### 3.2 C-8/D-8 数据可视化色验证

**测试步骤**:

1. 切换到深色模式，读取 `--color-viz-*` 计算值
2. 切换到浅色模式，读取 `--color-viz-*` 计算值
3. 验证两组值完全相同

**实测结果**:

```text
[C-8] 深色模式: { split: '#0a84ff', delete: '#ff453a', merge: '#30d158', ... }
[C-8] 浅色模式: { split: '#0a84ff', delete: '#ff453a', merge: '#30d158', ... }
[C-8] 全部已定义: true, 跨主题一致: true
[C-8] 结果: PASS
```

### 3.3 C-9 密集工具栏响应式验证

**测试步骤**:

1. 移动端视口（375px），读取 `--toolbar-min-h` 计算值
2. 桌面端视口（1024px），读取 `--toolbar-min-h` 计算值
3. 验证移动端 44px / 桌面端 30px

**实测结果**:

```text
[C-9 移动端 375px] --toolbar-min-h = "44px"
[C-9 桌面端 1024px] --toolbar-min-h = "30px"
[C-9] 移动端 44px: true, 桌面端 30px: true
[C-9] 结果: PASS
```

## 四、回归测试审核

| 回归项 | 测试方法 | 结果 |
|--------|----------|------|
| TC-1 FOUC | 硬刷新 3 次，检查 beforePaint/afterRender | PASS |
| TC-3 WCAG AA | 6 组对比度计算（深色/浅色） | PASS |
| 深色模式功能 | 三态切换 + localStorage 持久化 | PASS |

**缺失回归**: TC-2 Tab 导航 E2E 在 v5.35 未回归（v5.34 已验证，本阶段无相关变更）。

## 五、全量测试结果

### 5.1 Go 测试

```text
go test -tags test ./... -short -timeout 300s
→ 13 包全绿（11 ok + 2 no test files）
```

### 5.2 Vitest 测试

```text
npx vitest run
→ Test Files 41 passed (41)
→ Tests 832 passed (832)
→ Duration 117.44s
```

**基线对比**: v5.34 基线 826 → v5.35 实测 832（+6，对应 v535.test.ts 6 个用例）。

### 5.3 TypeScript 类型检查

```text
npx tsc --noEmit
→ 0 错误
```

### 5.4 Vite 构建

```text
npx vite build
→ ✓ built in 535ms
```

### 5.5 压力测试

```text
npm run test:stress
→ [test-stress] 第 10/10 轮 PASS
→ 通过: 10/10, 失败: 0/10
```

## 六、测试质量评估

### 6.1 测试金字塔

- 单元测试（Vitest）: 832 个，覆盖组件逻辑与 CSS 结构
- 集成测试: 含于单元测试（组件 + API mock）
- E2E 测试（Playwright）: 6 项真机浏览器测试
- 压力测试: 10 轮重复执行

### 6.2 测试有效性

- v535.test.ts 6 个用例：RED → GREEN 已验证（先看到失败，再实现通过）
- 真机浏览器测试：覆盖计算值断言（非仅截图）
- 回归测试：覆盖 v5.34 已闭合的关键路径

### 6.3 测试可维护性

- v535.test.ts 使用 fs 直接读取 app.css/index.html，避免 CSS 模块 stub 问题
- 真机测试脚本沿用 v5.34 模式，结构清晰

## 七、问题登记

| 等级 | 数量 | 说明 |
|------|------|------|
| P0 | 0 | — |
| P1 | 0 | — |
| P2 | 1 | TC-后续-1: C-8 未单独测试 canvas 颜色镜像与 CSS 变量值一致性（人工核对，未来可加构建时校验） |
| P3 | 0 | — |

**v5.36 闭合**: ✅ 已闭合 — 新增 `web/src/v536.test.ts` 第 1 个 describe 块 4 项 canvas/CSS 一致性测试（读取 app.css + ActionSummaryPanel.tsx，正则提取 `--color-viz-*` 变量与 `ACTION_COLORS` TS 常量，逐项比对，正向 + 反向 + 单项严格断言）。详见 `docs/review-v5.36-report.md` §七。

## 八、结论

✅ v5.35 测试覆盖维度审核通过，0 P0 / 0 P1 / 1 P2（已知技术债）。

- 4 项闭合均有单元测试 + 真机浏览器测试支撑
- 全量测试 832/832 通过，基线 +6
- 回归测试覆盖 FOUC / WCAG AA / 深色模式功能
- 真机测试 6/6 PASS，含计算值断言
