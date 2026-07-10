# v4.0 审查报告：第 4 轮 4 维度对抗性审查（R1+R2）

**修订历史:**
- V1 (2026-07-10): 初始版本。v4.0 第 4 轮审查，4 维度（安全/正确性/性能/测试覆盖）并行审查。
- V2 (2026-07-10): 修复完成。R2 交叉复审通过，8 个问题全部修复（0 P0 / 0 P1 / 0 P2 剩余）。

## 审查范围

- **代码基线**：v3.9 收敛后（v3.9 全部 5 个 P2 已闭合，0 P0 / 0 P1）
- **审查维度**：安全、正确性、性能、测试覆盖
- **审查方法**：4 个并行子代理（安全/正确性/跨层攻击面/性能+测试覆盖）+ 人工交叉复检 + 2 个独立子代理 R2 交叉复审
- **审查重点**：v3.9 修复回归验证 + 新缺陷发现

## R1 审查结果

### 安全维度（1 P1 / 1 P2）

| 编号 | 级别 | 位置 | 问题 | 状态 |
|------|------|------|------|------|
| P1-DOCKER-1 | P1 | Dockerfile:43-45 | 运行时容器以 root 用户运行，无 `USER` 指令。若容器被攻破，攻击者获得 root 权限，可读写宿主机绑定挂载的 data 目录 | 已修复 |
| P2-ERR-1 | P2 | helpers.go:22-27 + api.go 多处 | 部分 handler 直接使用 `err.Error()` 返回给客户端，可能泄露内部路径（如 `/app/data/...`）信息。新增 `logInternalError` 辅助函数，7 处关键路径泄露点已修复 | 已修复 |

**v3.9 回归验证**：
- loginFails map 并发安全 ✅
- 路径穿越（filepath.Base + pathAllowed）✅
- SQL 注入（参数化查询）✅
- requireAuth 中间件覆盖所有写端点 ✅
- AI handler 归属校验顺序 ✅
- WS 鉴权 ✅
- 文件上传扩展名白名单 + 大小限制 ✅
- 项目名 ≤256 字符限制 ✅
- VCodec/Bitrate 白名单校验 ✅
- CORS Origin 严格校验 ✅

### 正确性维度（1 P1 / 4 P2）

| 编号 | 级别 | 位置 | 问题 | 状态 |
|------|------|------|------|------|
| P1-SRC-1 | P1 | web/src/PreviewPlayer.tsx:140-141 | `srcSec = clip.in_frame / clipFps` 当 clipFps 为 0 或 undefined 时产生 NaN/Infinity。修复：添加 `clipFps > 0` 守卫，返回 0 | 已修复 |
| P2-KF-1 | P2 | web/src/EditorPage.tsx:1014-1016 | `clipDurSec(currentClip, sources)` 返回值未校验 NaN/Infinity。修复：添加 `isFinite` 检查，无效时提前 return | 已修复 |
| P2-COLOR-1 | P2 | web/src/transform.ts:52-54 | `colorFilter` 函数对 temperature/tint 参数无范围限制。修复：钳制到 [-1, 1] | 已修复 |
| P2-FETCH-1 | P2 | web/src/api.ts:80-92 | `fetchWithTimeout` 信号与超时组合问题。修复：使用 `AbortSignal.any` 组合，并添加 `AbortSignal.any` 兼容性降级 | 已修复 |
| P2-SNAP-1 | P2 | web/src/timelineMath.ts:116-122 | `snapSec` 返回 `{ value, snapped }` 结构，让调用方明确知道吸附是否成功。同步更新 Timeline.tsx 调用方和测试 | 已修复 |

**v3.9 回归验证**：
- editWithHistory WithLock 串行化 ✅
- exportHandler context.Background() ✅
- processImport context.Background() + panic recover ✅
- TOCTOU 修复 ✅
- handleAspectChange 乐观更新回滚 ✅
- flushTransform pendingRef 保护 ✅
- handleRejectSuggestion undefined 守卫 ✅
- imgCache/waveformCache 组件卸载清理 ✅
- j() target 修复（console.warn）✅

### 性能维度（0 P0 / 0 P1 / 0 P2）

无新发现。

- Timeline 项目切换缓存清理 ✅
- EditorPage useCallback/useMemo 依赖稳定 ✅
- Canvas 静态层脏标记追踪 ✅
- SQLite 索引补全 ✅
- 导出 probe 并行化 ✅
- Store 锁粒度合理 ✅

### 测试覆盖维度（0 P0 / 0 P1 / 1 P2）

| 编号 | 级别 | 位置 | 问题 | 状态 |
|------|------|------|------|------|
| P2-TEST-1 | P2 | web/src/timelineMath.test.ts:90-94 | snapSec 空 targets 测试已添加，P1-SRC-1 为前端纯渲染层防御（无后端 API 可测试），无需额外 API 测试 | 已修复 |

## R2 交叉复审结果

R2 启动 2 个独立子代理交叉复审：

- **A 组**（修复 1-4）：验证通过，发现 1 个 P2 兼容性问题：`AbortSignal.any` 在 Chrome 103-115 不可用。已修复（添加 `typeof AbortSignal.any === "function"` 检查 + 降级逻辑）。
- **B 组**（修复 5-7）：验证通过，无新问题。Dockerfile `useradd` 在 debian:bookworm 兼容，`chown` 在 root 用户下执行无误，`logInternalError` 覆盖 7 处关键路径泄露点，`snapSec` 所有调用方已更新。

## 统计

| 维度 | P0 | P1 | P2 | 合计 |
|------|----|----|----|------|
| 安全 | 0 | 1 | 1 | 2 |
| 正确性 | 0 | 1 | 4 | 5 |
| 性能 | 0 | 0 | 0 | 0 |
| 测试覆盖 | 0 | 0 | 1 | 1 |
| **合计** | **0** | **2** | **6** | **8** |
| **已修复** | **0** | **2** | **6** | **8** |

## 变更清单

| 文件 | 变更类型 | 说明 |
|------|---------|------|
| Dockerfile | 修改 | 添加非 root 用户 app（P1-DOCKER-1） |
| internal/api/helpers.go | 修改 | 新增 `logInternalError` 辅助函数（P2-ERR-1） |
| internal/api/api.go | 修改 | 7 处关键 `err.Error()` 替换为 `logInternalError`（P2-ERR-1） |
| web/src/PreviewPlayer.tsx | 修改 | srcSec/srcFrame 防 NaN 守卫（P1-SRC-1） |
| web/src/EditorPage.tsx | 修改 | handleAddKeyframe clipDur 防 NaN 守卫（P2-KF-1） |
| web/src/transform.ts | 修改 | colorFilter temperature/tint 钳制（P2-COLOR-1） |
| web/src/api.ts | 修改 | fetchWithTimeout AbortSignal.any 组合 + 兼容性降级（P2-FETCH-1） |
| web/src/timelineMath.ts | 修改 | snapSec 返回 `{ value, snapped }`（P2-SNAP-1） |
| web/src/Timeline.tsx | 修改 | snapSec 调用方适配（P2-SNAP-1） |
| web/src/timelineMath.test.ts | 修改 | snapSec 空 targets 测试 + snapped 断言（P2-TEST-1） |

## 结论

v4.0 审查循环收敛：0 P0 / 0 P1 / 0 P2 剩余。所有修复通过 go build、go test（13 包 OK）、tsc、vitest（677 测试全绿）验证。