# v4.1 审查报告：第 5 轮 5 轴对抗性审查（架构/可读性/正确性/错误处理）

修订历史:

- V1 (2026-07-10): 初始版本。v4.1 第 5 轮审查，5 轴（架构/可读性/正确性/安全/错误处理）深度对抗性审查。
- V2 (2026-07-10): 修复完成。2 个可修复问题已修复，2 个已知债务记录。

## 审查范围

- **代码基线**：v4.0 收敛后（v4.0 全部 8 个问题已闭合，0 P0 / 0 P1 / 0 P2 剩余）
- **审查维度**：架构设计、可读性与简洁性、深层正确性、错误处理与日志质量
- **审查方法**：4 个并行子代理（架构/可读性/正确性/错误处理）+ 人工交叉验证
- **审查重点**：v4.0 未覆盖的结构性维度 — 模块边界、代码规模、panic 恢复、错误边界

## R1 审查结果

### 架构维度（0 P0 / 0 P1 / 2 P2）

| 编号 | 级别 | 位置 | 问题 | 状态 |
|------|------|------|------|------|
| P2-SIZE-1 | P2 | internal/api/api.go (4590 行) | 单文件远超 1000 行健康边界。380 次 `c.JSON` 调用 + 70+ handler 函数挤在同一文件，维护和审查成本高。建议按功能域拆分（如 handlers_project.go / handlers_clip.go / handlers_export.go） | 已知债务 |
| P2-SIZE-2 | P2 | web/src/EditorPage.tsx (1804 行) | 单组件远超 500 行健康边界。包含 70+ 个 handler 函数、乐观更新逻辑、keyboard shortcuts、dnd 全部混在一起。建议按功能域拆分为自定义 hooks | 已知债务 |

**正面发现**：

- 无循环依赖（api → store/media/llm/auth，单向依赖）
- 无 `any` 滥用（仅 2 处测试文件）
- 无死代码（trim handler 已清理）
- 无重复的 handler 实现模式（editWithHistory 统一）
- 无 TypeScript 类型不一致

### 深层正确性维度（0 P0 / 1 P1 / 0 P2）

| 编号 | 级别 | 位置 | 问题 | 状态 |
|------|------|------|------|------|
| P1-ERR-BOUNDARY-1 | P1 | web/src/main.tsx | 无 React ErrorBoundary 组件。若任何渲染层组件抛出未捕获异常，整个页面崩溃为白屏。新增 `ErrorBoundary.tsx` 组件，包裹 `<App />`，捕获异常后渲染友好错误提示（含"刷新页面"按钮）| 已修复 |

**正面发现**：

- 导出 goroutine 有 `defer recover()` 保护（api.go:1143-1150）
- 外键约束完整（clips→projects CASCADE, keyframes→clips CASCADE, history→projects CASCADE）
- 状态机转换完整（pending→running→done/failed/cancelled）
- 无 `defer f.Close()` 遗漏错误检查（无 Close 调用依赖）
- 无 `result, _ = fn()` 错误吞噬

### 错误处理维度（0 P0 / 0 P1 / 1 P2）

| 编号 | 级别 | 位置 | 问题 | 状态 |
|------|------|------|------|------|
| P2-SSE-1 | P2 | internal/api/api.go:1998-2011 | SSE 连接监听的 `conn.Read` goroutine 无 `defer recover()` 保护。添加 `defer recover()` 记录 panic 日志并确保 `cancel()` 被调用 | 已修复 |

**正面发现**：

- `logInternalError` 正确应用于 8 处关键路径（v4.0 P2-ERR-1 修复）
- 所有 `go func()` 都有 `defer` 清理资源
- 导出 `defer os.RemoveAll(cmdDir)` 正确清理临时目录
- 所有错误都有 `log.Printf` 记录，包含上下文信息
- 无 token/密码泄露到日志

### 可读性维度（0 P0 / 0 P1 / 0 P2）

无新发现。

- 命名清晰一致（前后端字段名对齐）
- 控制流无深层嵌套
- 硬编码值已提取为常量（maxHistoryStack、allowedVideoCodecs 等）
- 注释质量高（解释"为什么"而非"什么"）
- 测试命名描述行为（Arrange/Act/Assert 清晰）

## 统计

| 维度 | P0 | P1 | P2 | 合计 |
|------|----|----|----|------|
| 架构 | 0 | 0 | 2 | 2 |
| 深层正确性 | 0 | 1 | 0 | 1 |
| 错误处理 | 0 | 0 | 1 | 1 |
| 可读性 | 0 | 0 | 0 | 0 |
| **合计** | **0** | **1** | **3** | **4** |
| **已修复** | **0** | **1** | **1** | **2** |
| **已知债务** | **0** | **0** | **2** | **2** |

## 变更清单

| 文件 | 变更类型 | 说明 |
|------|---------|------|
| web/src/ErrorBoundary.tsx | 新增 | React ErrorBoundary 组件（P1-ERR-BOUNDARY-1） |
| web/src/main.tsx | 修改 | 导入 ErrorBoundary 并包裹 App（P1-ERR-BOUNDARY-1） |
| internal/api/api.go | 修改 | SSE goroutine 添加 defer recover 保护（P2-SSE-1） |

## 结论

v4.1 审查循环收敛：0 P0 / 0 P1 / 0 P2 可修复项剩余。2 个已知债务（P2-SIZE-1 + P2-SIZE-2）记录跟踪。所有修复通过 go build、go test（13 包 OK）、tsc、vitest（677 测试全绿）验证。
