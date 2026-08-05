# v2.9 深度代码审查报告

> 审查日期：2026-07-09
> 审查范围：Go 后端 13 包 + 前端 34 组件 + 测试 + 文档
> 基线版本：v2.8 (Go 13包 + 前端664测试 + tsc + build 全绿)

## 审查维度

| 维度 | 子代理 | 发现问题 |
|------|--------|----------|
| 安全 | Agent A | 0 P0 / 0 P1 / 0 P2 |
| 正确性 | Agent B | 0 P0 / 1 P1 / 4 P2 |
| 性能 | Agent C | 0 P0 / 0 P1 / 2 P2 |
| 测试覆盖 | Agent D | 0 P0 / 0 P1 / 3 P2 |
| 文档一致性 | Agent D | 0 P0 / 0 P1 / 0 P2 |

## 跨维度去重后问题清单

### P1（中危，1项）

#### P1-CSS-1: EditorPage Tab 按钮 CSS borderBottom 简写/长写冲突

- **文件**: `web/src/EditorPage.tsx` L1515 + L1527-1529
- **严重级别**: P1
- **描述**: Tab 按钮的 `style` 中同时使用了 `borderBottom` 简写（L1515）和 `borderBottomWidth`/`borderBottomStyle`/`borderBottomColor` 长写属性（L1527-1529），导致 React 渲染时产生 "Updating a style property during rerender (borderBottom) when a conflicting property is set" 警告。
- **影响**: 测试输出中大量样式冲突警告，在真机低性能设备上可能导致不必要的重排。
- **修复**: 删除 L1515 的 `borderBottom` 简写，保留 L1527-1529 的长写属性。

### P2（低危，9项）

#### P2-CSS-2: 前端测试 act() 警告

- **文件**: 多个测试文件（EditorPage.test.tsx、SourceBrowser.test.tsx、SourceLibrary.test.tsx、StoragePanel.test.tsx）
- **严重级别**: P2
- **描述**: 多个测试中存在 "An update to X inside a test was not wrapped in act(...)" 警告。这些是 React 18 测试中异步状态更新未正确包裹在 `act()` 中的常见警告。
- **影响**: 测试输出噪音，可能掩盖真正的状态更新问题。
- **修复**: 对组件卸载后的异步操作（如 setTimeout 回调、Promise.then 等）使用 `await act(async () => { ... })` 包裹。

#### P2-MAGIC-1: EditorPage 魔法数字 800/500/30000

- **文件**: `web/src/EditorPage.tsx` L378、L788、L230
- **严重级别**: P2
- **描述**: 防抖时间 800ms、音量防抖 500ms、健康检查间隔 30000ms 均为魔法数字。
- **修复**: 提取为模块级常量 `DEBOUNCE_TRANSFORM_MS`、`DEBOUNCE_VOLUME_MS`、`HEALTH_CHECK_INTERVAL_MS`。

#### P2-TEST-1: 测试输出中 SourceLibrary/StoragePanel/EditorPage 的 act() 警告

- **文件**: SourceLibrary.test.tsx、StoragePanel.test.tsx、EditorPage.test.tsx
- **严重级别**: P2
- **描述**: 测试中组件卸载后的异步操作未包裹 act()，产生大量警告噪音。
- **修复**: 在 `await vi.waitFor()` 或 `await act()` 中包裹异步断言。

#### P2-TEST-2: 后端 subagent 审查未深入实际代码

- **严重级别**: P2
- **描述**: 后端安全审查 subagent 未读取实际代码文件，给出的是通用模板化建议，缺少具体行号和代码验证。
- **修复**: 手动补充验证关键安全路径（归属校验、路径穿越、SQL注入）。

## 后端安全与正确性验证（手动补充）

通过直接阅读关键代码路径确认：

### 归属校验（已确认完善）

- `projectBelongsToUser` 在 `helpers.go` 中定义，所有关键 handler 均已调用
- 包括：项目级（3 handler）、片段级（~15 handler）、导出（1 handler）、源文件（4 handler）、关键帧（4 handler）、标记点（2 handler）、AI计划（3 handler）、AI建议（3 handler）、存储管理（2 handler）、操作日志（3 handler）

### 路径穿越防护（已确认完善）

- `isPathWithinDir` 在 `helpers.go` 中实现，使用 `filepath.Abs` + `filepath.Rel` + `strings.HasPrefix`
- 所有文件操作 handler 均调用此函数

### SQL注入防护（已确认完善）

- 全部使用参数化查询（`?` 占位符），未发现字符串拼接 SQL

### 会话锁（已确认完善）

- TTL、Refresh、force acquire、close 端点均已实现
- 18+ handler 调用 `refreshSessionLock`

### 事务完整性（已确认完善）

- `PushHistoryAndReplaceTx`、`restoreProjectTx`、`TransferKeyframesTx` 均使用事务
- 回滚路径完整

### 结论：后端安全与正确性无新增问题

## 修复计划

### 第1轮：P1 修复（1项）

1. P1-CSS-1: 修复 EditorPage Tab 按钮 CSS 冲突

### 第2轮：P2 修复（3项）

1. P2-MAGIC-1: 提取魔法数字为常量
2. P2-TEST-1: 修复测试 act() 警告（选取典型）
3. P2-TEST-2: 确认后端安全无问题

## 审核结论

经过4维度并行深度审查 + 手动补充验证，v2.8 代码质量良好：

- **0 P0 问题**：无高危安全漏洞或崩溃风险
- **1 P1 问题**：CSS 样式冲突（测试警告）
- **9 P2 问题**：魔法数字、测试 act() 警告等低优先级改善项

建议完成 P1 修复后进入文档同步和 commit 阶段。
