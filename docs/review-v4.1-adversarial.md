# v4.1 红队对抗性审查报告（第 5 轮）

**修订历史:**
- V2 (2026-07-10): 全部闭合。2 个攻击面全部修复，2 个已知债务记录。

## 攻击面总览

v3.8-v4.0 已闭合 25 个攻击面。v4.1 继续搜索未覆盖的攻击面，发现 2 个新攻击面。

## 攻击面清单

### A1: 前端白屏崩溃（P1-ERR-BOUNDARY-1）

**攻击向量**：React 应用无 ErrorBoundary 组件。若任何渲染层组件抛出未捕获异常（如 canvas 2D 上下文为 null 时调用 drawImage、JSON.parse 失败导致 state 为 undefined 等），React 会卸载整个组件树，页面变为空白。
**影响**：用户正在编辑的项目进度全部丢失，只能刷新页面重来。在高频操作（拖拽时间线、快速切换片段）时更容易触发。
**利用条件**：正常使用即可触发。任何未捕获的渲染异常都能导致白屏。
**修复**：在 main.tsx 中添加 ErrorBoundary 组件包裹 `<App />`，捕获错误后渲染友好的错误提示（含"刷新页面"按钮），并用 `console.error` 记录错误详情。
**闭合状态**：已修复。新增 `ErrorBoundary.tsx` 组件，包裹 `<App />`。

### A2: SSE 连接监听 goroutine 无 panic 恢复（P2-SSE-1）

**攻击向量**：`api.go:1998-2005` 的 SSE 连接监听 goroutine 使用 `conn.Read(ctx)` 循环读取，无 `defer recover()` 保护。虽然 gin 的 SSE `conn.Read` 不太可能 panic，但底层依赖 `net.Conn` 和 `bufio.Reader`，在极端网络异常（如连接被强制关闭、缓冲区溢出）时理论上有 panic 风险。
**影响**：goroutine 静默崩溃，`cancel()` 被调用，SSE 连接意外关闭，前端进度更新中断。用户看到导出进度卡住。
**利用条件**：极端网络异常（如 Tailscale 断连、手机切换网络）。
**修复**：在 `go func()` 内添加 `defer recover()` 保护，记录 panic 日志并确保 `cancel()` 被调用。
**闭合状态**：已修复。添加 `defer recover()` 记录 panic 日志并确保 `cancel()`。

## 已知债务（非攻击面，记录跟踪）

| 编号 | 级别 | 位置 | 说明 |
|------|------|------|------|
| D1 | P2 | internal/api/api.go | 4590 行单文件，建议按功能域拆分（handlers_project.go/handlers_clip.go/handlers_export.go 等） |
| D2 | P2 | web/src/EditorPage.tsx | 1804 行单组件，建议按功能域拆分为自定义 hooks（useClipEditor/useTimeline/useAI 等） |

## 攻击面闭合统计

| 轮次 | 攻击面数 | P0 | P1 | P2 | 闭合状态 |
|------|---------|----|----|----|---------|
| v3.8 | 14 | 1 | 4 | 9 | 全部闭合 |
| v3.9 | 5 | 0 | 0 | 5 | 全部闭合 |
| v4.0 | 6 | 0 | 2 | 4 | 全部闭合 |
| v4.1 | 2 | 0 | 1 | 1 | 全部闭合 |
| **累计** | **27** | **1** | **7** | **19** | **全部闭合** |

## 结论

v4.1 发现 2 个新攻击面（1 P1 + 1 P2），2 个已知债务记录。v4.0 全部闭合攻击面回归通过。4 个问题中 2 个可修复，2 个记录为已知债务。