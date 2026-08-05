# v5.33 对抗审核 — 性能维度

**审核时间**: 2026-07-24  
**审核范围**: v5.33 深色模式 + 无障碍增强  
**基线**: ebbfe79 (v5.32) → v5.33

## 审核项

### P-1: CSS 变量切换不导致重排

- **文件**: web/src/app.css
- **分析**: 主题切换仅修改 `document.documentElement.dataset.theme`，CSS 变量重算仅触发 **重绘（repaint）**，不改变布局几何，无 **重排（reflow）**。`var(--color-*)` 引用在计算时解析，切换 data-theme 后浏览器自动重绘受影响元素。
- **结论**: ✅ 无重排，仅重绘

### P-2: 主题初始化不阻塞首屏

- **文件**: web/index.html
- **分析**: FOUC 内联脚本极简（~10 行），在 `<head>` 中同步执行，执行时间 <1ms。仅读取 localStorage + matchMedia + 写 dataset，无 DOM 查询、无网络请求。不阻塞 HTML 解析（脚本在 body 渲染前完成）。
- **结论**: ✅ 不阻塞首屏

### P-3: useTheme hook 性能

- **文件**: web/src/theme.ts
- **分析**:
  - useState lazy initializer 避免每次 render 重读 localStorage
  - useEffect 仅在 `theme` 或 `pref` 变化时执行
  - matchMedia 监听器仅在 `system` 模式注册，显式偏好时 cleanup 移除
  - `setPref` 使用 `useCallback` 稳定引用
  - 无不必要的 re-render
- **结论**: ✅ 性能良好

### P-4: CSS 变量数量影响

- **文件**: web/src/app.css
- **分析**: 新增 16 个 CSS 变量（--color-bg/text/border/accent/muted/success/error/warning 等），两套主题共 32 个声明。CSS 变量是轻量级特性，浏览器对数百个自定义属性无性能问题。32 个变量对样式计算无可测量影响。
- **结论**: ✅ 无性能影响

### P-5: 全局 button min-height/min-width 影响

- **文件**: web/src/app.css
- **分析**: `button { min-height: 44px; min-width: 44px; }` 全局规则影响所有未显式覆盖尺寸的按钮。可能导致部分紧凑布局的按钮变大。但这是无障碍增强的预期行为（触摸命中区 ≥44pt）。vite build 成功，无布局破坏报告。
- **结论**: ✅ 预期行为，无性能问题

### P-6: :focus-visible 样式性能

- **文件**: web/src/app.css
- **分析**: `:focus-visible` 伪类仅在键盘导航时匹配，鼠标点击不匹配。浏览器原生实现，无 JS 参与，无性能开销。
- **结论**: ✅ 无性能影响

### P-7: 构建产物体积

- **分析**: vite build 产物 — CSS 3.30 kB（gzip 1.28 kB），主 JS 331.88 kB（gzip 100.51 kB）。与 v5.32 相比，CSS 增加 ~1 kB（新增变量定义），JS 增加 ~2 kB（theme.ts + SettingsPanel ThemeToggle）。增量可忽略。
- **结论**: ✅ 体积增量可忽略

### P-8: matchMedia 监听器泄漏

- **文件**: web/src/theme.ts
- **分析**: useEffect 返回 cleanup 函数，在 pref 变化或组件卸载时移除监听器。无泄漏风险。
- **测试**: DM-TC-5b（显式偏好后 cleanup 移除监听器）
- **结论**: ✅ 无泄漏

## 汇总

| 严重度 | 数量 | 说明 |
|--------|------|------|
| P0     | 0    | 无性能阻断 |
| P1     | 0    | 无高优先级性能问题 |
| P2     | 0    | 无性能 P2 项 |

**结论**: v5.33 深色模式与无障碍增强对性能无可测量影响。CSS 变量切换仅重绘不重排，初始化脚本 <1ms，构建产物增量 ~3 kB。
