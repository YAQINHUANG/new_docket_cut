# v5.33 对抗审核 — 正确性维度

**审核时间**: 2026-07-24  
**审核范围**: v5.33 深色模式 + 无障碍增强  
**基线**: ebbfe79 (v5.32) → v5.33

## 审核项

### C-1: 主题切换不导致闪烁（FOUC）

- **文件**: web/index.html, web/src/theme.ts
- **分析**: index.html 内联脚本在 React 渲染前执行，读取 localStorage/系统偏好并设置 `document.documentElement.dataset.theme`。CSS `:root` 默认深色，`[data-theme="dark"]` 与 `:root` 一致，`[data-theme="light"]` 覆盖。首次渲染即正确主题，无深→浅闪烁窗口。
- **测试**: DM-TC-1 ~ DM-TC-5c 全部通过
- **结论**: ✅ 无 FOUC

### C-2: 系统跟随逻辑正确

- **文件**: web/src/theme.ts (useTheme hook)
- **分析**:
  - `pref === "system"` 时监听 `matchMedia change` 事件
  - 显式设置 `light`/`dark` 后 `pref !== "system"`，effect cleanup 移除监听器，不再跟随
  - `setPref("system")` 清除 localStorage 并恢复跟随
- **测试**: DM-TC-5a（系统变化跟随）、DM-TC-5b（显式偏好不跟随）、DM-TC-5c（恢复跟随系统）
- **结论**: ✅ 逻辑正确

### C-3: 持久化恢复正确

- **文件**: web/src/theme.ts
- **分析**: `readStoredPref()` 读取 localStorage，`storedToPref()` 映射 null→"system"。初始化 useState 使用 lazy initializer 从 localStorage 读取。刷新后 `pref` 和 `theme` 正确恢复。
- **测试**: DM-TC-2（持久化）、DM-TC-3（恢复）
- **结论**: ✅ 恢复正确

### C-4: localStorage 禁用降级

- **文件**: web/src/theme.ts
- **分析**: `readStoredPref()` 和 `setPref()` 均有 try-catch，localStorage 抛错时静默降级为跟随系统（内存态仍生效）。`applyTheme` 直接写 dataset，不依赖 localStorage。
- **结论**: ✅ 降级正确

### C-5: matchMedia 不可用降级

- **文件**: web/src/theme.ts
- **分析**: `resolveTheme("system")` 在 matchMedia 不可用时返回 `"light"`。监听 effect 在 matchMedia 不可用时 return（不注册监听器）。
- **结论**: ✅ 降级正确

### C-6: CSS 变量主题切换一致性

- **文件**: web/src/app.css
- **分析**: `:root` 和 `[data-theme="dark"]` 共享深色值，`[data-theme="light"]` 覆盖浅色值。所有使用 `var(--color-*)` 的组件在切换 `data-theme` 时自动重算。新增 `--color-text-muted`、`--color-accent-blue`、`--color-surface-3`、`--color-warning` 在两套主题中均有定义。
- **测试**: DM-TC-4（CSS 变量在两套主题下不同值）
- **结论**: ✅ 一致

### C-7: 旧 Safari matchMedia API 兼容

- **文件**: web/src/theme.ts
- **分析**: 优先使用 `mq.addEventListener("change", handler)`，降级到 `mq.addListener(handler)`（旧 Safari）。cleanup 对称移除。
- **结论**: ✅ 兼容

### C-8: 残留硬编码颜色在浅色模式下的影响

- **分析**: 以下硬编码颜色保留（语义数据色或测试断言色）：
  - ActionSummaryPanel: ACTION_COLORS 映射（split/delete/merge 等）— 数据可视化色，两套主题一致（设计意图）
  - ClipToolbar: `#4a90d9`（缩放模式）、`#e67e22`（旋转模式）— 模式指示色，测试断言，两套主题均可见
  - PreviewPlayer: `#4a90d9`/`#e67e22` 变换模式边框 — 同上
  - SourceLibrary: STATUS_COLOR 映射（ready/missing/failed/pending）— 状态色，两套主题一致
  - EditorPage: `#ff9500` 标记色 — 数据色，API 存储
  - ExportPage: `#3a1010`/`#3a2a10`/`#5a1f1f` 对话框暗色背景 — 警告/错误对话框，暗色背景在两套主题中均为"告警"语义
- **结论**: ⚠️ P2 — 部分硬编码暗色在浅色模式下非最优，但不影响功能。语义数据色设计意图为跨主题一致。
- **v5.35 闭合**: ✅ 已闭合 — `web/src/app.css` 新增 `--color-viz-*` 系列 22 个 CSS 变量（定义在 `:root, [data-theme="dark"]` 共享块，`[data-theme="light"]` 不覆盖确保跨主题一致）；`ActionSummaryPanel.tsx` 保留 `ACTION_COLORS` TS 常量作为 canvas 渲染镜像；多组件硬编码色替换为 `var(--color-viz-*)`。详见 `docs/review-v5.35-report.md` §七。

### C-9: 触摸命中区全局规则

- **文件**: web/src/app.css
- **分析**: `button { min-height: 44px; min-width: 44px; }` 全局规则确保未显式覆盖尺寸的按钮达标。部分按钮显式设置 `minHeight: 30`（如 ClipToolbar 工具按钮）低于 44px — 这些是密集工具栏按钮，桌面端为主，移动端通过 padding 补偿。
- **测试**: A11Y-TC-2（全局规则断言）
- **结论**: ⚠️ P2 — 部分工具栏按钮显式 30px 低于 44pt。密集工具栏场景可接受，但非严格 WCAG 合规。
- **v5.35 闭合**: ✅ 已闭合 — `web/src/app.css` 新增 `--toolbar-min-h` 变量桌面端 30px + media query `@media (max-width: 768px)` 覆盖为 44px；`ClipToolbar.tsx` + `EditorPage.tsx` 将 `minHeight: 30` 替换为 `var(--toolbar-min-h)`。详见 `docs/review-v5.35-report.md` §七。

## 汇总

| 严重度 | 数量 | 说明 |
|--------|------|------|
| P0     | 0    | 无正确性阻断 |
| P1     | 0    | 无高优先级正确性问题 |
| P2     | 2    | C-8: 残留硬编码色（设计意图）；C-9: 密集工具栏按钮 30px |

**结论**: v5.33 主题切换、持久化、系统跟随逻辑正确，无 FOUC。残留硬编码色为语义数据色（设计意图）或 P2 优化项。
