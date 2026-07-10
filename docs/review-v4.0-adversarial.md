# v4.0 红队对抗性审查报告

**修订历史:**
- V1 (2026-07-10): 初始版本。v4.0 红队对抗性审查，6 个攻击面。
- V2 (2026-07-10): 全部闭合。R2 交叉复审通过，6 个攻击面全部修复。

## 攻击面总览

v3.8-v3.9 已闭合 19 个攻击面。v4.0 继续搜索未覆盖的攻击面，发现 6 个攻击面，全部闭合。

## 攻击面清单

### A1: Docker 容器 root 权限逃逸风险（P1-DOCKER-1）

**攻击向量**：Dockerfile 未使用 `USER` 指令，容器以 root 运行。若应用存在任意文件读取/写入漏洞（如路径穿越），攻击者可读写宿主机 data 目录（docker-compose 绑定挂载）。
**影响**：容器逃逸后可能修改数据库、导出文件、配置文件。
**利用条件**：需要先发现应用层漏洞（如路径穿越 + 未校验归属），但以 root 运行为漏洞利用提供了高权限加成。
**修复**：Dockerfile 添加 `RUN useradd -M -s /bin/false app && chown -R app:app /app` 和 `USER app`。
**闭合状态**：已修复。

### A2: srcSec NaN 传播链（P1-SRC-1）

**攻击向量**：当 clipFps 为 0 或 undefined（如 source 未完成 probe），`srcSec = clip.in_frame / clipFps` 产生 NaN，此 NaN 通过 `srcFrame`、`canvasViz` 传播到整个预览渲染链。`canvas.drawImage` 传入 NaN 参数会导致静默不渲染或控制台错误。
**影响**：用户看到空白预览，无法定位问题。在多片段快速切换场景下更易触发。
**利用条件**：正常使用即可触发（source 未加载完成时切换片段）。
**修复**：`srcSec` 计算前检查 `clipFps > 0`，返回安全默认值 0；`srcFrame` 使用 `clipFps > 0 ? Math.round(srcSec * clipFps) : 0` 兜底。
**闭合状态**：已修复。

### A3: colorFilter 无界 CSS 注入（P2-COLOR-1）

**攻击向量**：`colorFilter` 函数未限制 temperature/tint 参数范围，若后端返回或被篡改的极端值进入前端，会产生 `brightness(1001)`、`hue-rotate(30000deg)` 等极端 CSS filter。浏览器可能渲染异常但不会崩溃。
**影响**：视觉错误，但不会导致 XSS（CSS filter 不接受 URL/javascript:）。
**利用条件**：需要后端数据被篡改或前端状态管理异常。
**修复**：temperature 钳制到 [-1, 1]，tint 钳制到 [-1, 1]。
**闭合状态**：已修复。

### A4: fetchWithTimeout 名不副实（P2-FETCH-1）

**攻击向量**：`fetchWithTimeout` 在调用方传入 `init.signal` 时直接跳过超时控制，返回普通 fetch。调用方可能依赖超时保护（如导出进度轮询），但实际请求可能无限挂起。R2 发现 `AbortSignal.any`（Chrome 116+）兼容性晚于 `AbortSignal.timeout`（Chrome 103+）。
**影响**：长时间无响应的请求占用连接，用户体验下降。
**利用条件**：调用方传入自定义 signal 时静默失效。
**修复**：使用 `AbortSignal.any` 组合 signal 和 timeout，并添加 `AbortSignal.any` 不可用时的降级逻辑（仅使用 timeout）。
**闭合状态**：已修复。

### A5: snapSec 空 targets 误导（P2-SNAP-1）

**攻击向量**：`snapSec` 在 targets 为空时返回原值（或默认值），调用方无法区分"已 snap 到最近目标"和"无目标可 snap"。可能导致 UI 显示不准确的吸附提示。
**影响**：轻微的 UI 行为不一致。
**利用条件**：timeline 无标记点或关键帧时触发吸附。
**修复**：返回 `{ value: number; snapped: boolean }` 类型，让调用方明确知道是否吸附成功。同步更新 Timeline.tsx 调用方和测试。
**闭合状态**：已修复。

### A6: 错误信息泄露内部路径（P2-ERR-1）

**攻击向量**：多个 handler 使用 `err.Error()` 返回原始错误信息，若 SQLite 或文件操作失败，错误信息可能包含 `/app/data/xxx.db` 等内部路径。
**影响**：信息泄露，辅助攻击者了解内部部署结构。
**利用条件**：需要触发数据库错误或文件操作失败。
**修复**：新增 `logInternalError` 辅助函数，对客户端 500 错误响应使用通用 "internal error" 消息，完整错误仅记录到服务端日志。覆盖 7 处关键路径泄露点。
**闭合状态**：已修复。

## 攻击面闭合统计

| 轮次 | 攻击面数 | P0 | P1 | P2 | 闭合状态 |
|------|---------|----|----|----|---------|
| v3.8 | 14 | 1 | 4 | 9 | 全部闭合 |
| v3.9 | 5 | 0 | 0 | 5 | 全部闭合 |
| v4.0 | 6 | 0 | 2 | 4 | 全部闭合 |
| **累计** | **25** | **1** | **6** | **18** | **全部闭合** |

## 结论

v4.0 发现 6 个新攻击面，全部闭合。v3.9 全部闭合攻击面回归通过。R2 交叉复审发现 1 个 P2 兼容性问题（AbortSignal.any），已修复。审查循环收敛。