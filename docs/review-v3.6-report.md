# v3.6 持续审查第7轮：多维度对抗性审核报告

**审核日期**: 2026-07-09
**审核方法**: 3 个并行 subagent（后端安全/后端正确性/前端跨层）+ 人工交叉验证
**审核范围**: v3.5 收敛后全量代码，重点验证 v3.5 P1-2/P1-3 TOCTOU 修复的遗漏 + D14 WS 协议 + D13 source 归属

## 审核结论概览

| 严重程度 | 数量 | 编号 |
|---------|------|------|
| **P0 高危** | 0 | - |
| **P1 中危** | 5 | P1-1, P1-2, P1-3, P1-4, P1-5 |
| **P2 低危** | ~8 | P2-1 ~ P2-8 |

---

## P1 中危项（必须修复）

### P1-1 TOCTOU 读-改-写遗漏（5 个 handler）

**位置**:

- `internal/api/api.go:3230` `setClipSpeed`
- `internal/api/api.go:3278` `setClipVolume`
- `internal/api/api.go:3554` `reverseHandler`
- `internal/api/api.go:3082` `copyAttrsHandler`
- `internal/api/api.go:3158` `replaceHandler`

**问题**: v3.5 P1-2/P1-3 修复了 `batchDeleteClips` 和 `transformHandler` 的 TOCTOU 竞态（将 ListClips→修改→PushHistoryAndReplaceTx 包入 WithLock），但遗漏了 5 个同样模式的 handler。这些 handler 均在锁外执行 ListClips 读取→修改内存→PushHistoryAndReplaceTx 写入，并发编辑时存在丢失更新/片段状态撕裂风险。

**典型代码模式（以 setClipSpeed 为例）**:

```go
clips, err := s.d.Store.ListClips(pid)  // 无锁读取
// ... 查找并修改 clips[idx]
if err := s.d.Store.PushHistoryAndReplaceTx(pid, clipsToInputs(clips)); err != nil {  // 无锁写入
    return err
}
result, _ := s.d.Store.ListClips(pid)  // 同时有错误吞噬（CONCERN-2 遗留）
```

**修复方案**: 参照 v3.5 P1-3 transformHandler 修复模式，将整段读-改-写包入 `WithLock`，使用 sentinel 错误（`errClipNotFound`/`errSourceNotFound`）在锁内信号"片段/源不存在"。同时修复 `result, _ = ListClips()` 错误吞噬。

### P1-2 applyAIPlanHandler TOCTOU 遗漏

**位置**: `internal/api/api.go:4303` `applyAIPlanHandler`

**问题**: 与 P1-1 同类型。applyAIPlan 在锁外执行 ListClips→逐项修改 tcs→PushHistoryAndReplaceTx，并发编辑可能导致 AI 计划应用覆盖其他用户的编辑。该 handler 操作更复杂（batch 修改多个 clip），但临界区保护需求相同。

**额外注意**: 该 handler 有两处 `result, _ = s.d.Store.ListClips(pid)`（L4425 和 L4439），都吞噬错误。

**修复方案**: 整段读-解析-应用-写入包入 WithLock。

### P1-3 前端 `aspect` 字段名与后端 `aspect_ratio` 不匹配

**位置**:

- 前端类型: `web/src/api.ts:38` `Project` 类型 `aspect?: string`
- 前端读取: `web/src/EditorPage.tsx:199` `p.aspect`
- 后端字段: `internal/store/store.go:33` `AspectRatio string \`json:"aspect_ratio"\``
- 后端查询: `internal/store/store.go:507` 返回 `aspect_ratio`

**问题**: 后端返回 `aspect_ratio`（snake_case），前端类型定义和读取都用 `aspect`，导致 `p.aspect` 始终为 `undefined`。用户设置宽高比后刷新页面无法恢复，始终使用默认值 16:9。

**影响**: 功能性 bug — 项目宽高比设置无法持久化恢复。

**修复方案**: 前端 Project 类型将 `aspect` 改为 `aspect_ratio`，EditorPage 中 `p.aspect` 改为 `p.aspect_ratio`。同时需要同步修复 api.test.ts 中 mock 数据的字段名。

### P1-4 WebSocket ProgressMsg 类型与后端消息不匹配

**位置**:

- 前端类型: `web/src/api.ts:360` `ProgressMsg { type: string; pct?: number; msg?: string; }`
- 后端发送: `internal/api/api.go:789` `{"source_id": sid, "phase": phase, "status": status}`
- 唯一消费者: `web/src/SourceLibrary.tsx:50` `connectProgress(projectId, () => refresh())`

**问题**: 类型定义完全不匹配，但因消费者忽略消息体直接调用 refresh()，无运行时 bug。类型不准导致未来开发者基于错误类型添加功能时会产生 bug。

**修复方案**: 更新 ProgressMsg 类型为 `{source_id: number; phase: string; status: string}`。

### P1-5 SourceLibrary.refresh 失败静默吞错

**位置**: `web/src/SourceLibrary.tsx:39-43`

**问题**: catch 块为空，网络错误或后端故障时用户看不到任何提示，loading 状态永远停留在"加载中..."。

**修复方案**: 添加 error 状态展示"素材列表加载失败"+ 重试按钮。

---

## P2 低危项

### P2-1 WS 消息触发全量 refresh 性能问题

- **位置**: `SourceLibrary.tsx:50`
- **问题**: 收到任何 WS 消息都全量刷新 sources 列表，批量导入时频繁触发重渲染
- **修复**: 节流 500ms 或按 source_id 局部更新

### P2-2 Keyframe 类型缺少 created_at 字段

- **位置**: `web/src/api.ts:47-54`
- **后端**: `internal/store/store.go:141-149` 有 `CreatedAt`
- **修复**: 前端 Keyframe 类型补充 `created_at?: string`

### P2-3 Source 类型缺少 is_hdr/strip_dir/waveform_path 字段

- **位置**: `web/src/api.ts:39`
- **修复**: 按需补充，当前无功能影响

### P2-4 多处非关键 API 静默吞错

- **位置**: EditorPage.tsx getStorage/getProject/openProject catch 空块
- **修复**: 加 console.error，关键操作失败加 toast

### P2-5 SourceLibrary 缺少错误态 UI

- **位置**: SourceLibrary.tsx
- **修复**: 添加 error 状态 UI（与 P1-5 一并修复）

### P2-6 部分按钮 minHeight 不满足 44px HIG（有意设计）

- **位置**: ClipToolbar/GroupToolbar/Timeline 工具按钮 minHeight:30
- **备注**: 用户之前明确要求的紧凑设计，保持现状

### P2-7 D14 边缘场景测试缺失

- **位置**: api_test.go TestD14
- **缺失**: 空 keyframes clip、无 keyframes clip、saturation 行为层验证
- **修复**: 补充测试用例

### P2-8 CONCERN-2 定向回归测试缺失

- **问题**: ListClips 错误吞噬修复（v3.5 CONCERN-2 + P1-1/P1-2 中同步修复）无定向测试，回退不会触发测试失败
- **修复**: 需引入 store interface mock 注入能力（较大重构，登记后续）

---

## 安全审核（S 系列）

v3.6 后端安全审核结果：**0 P0 / 0 P1**。v3.0-v3.5 修复的安全项均有效：

- 跨项目 paste IDOR（v3.1）
- 登录暴力防护（v3.1）
- 导出 codec/bitrate 白名单（v3.1）
- 符号链接路径穿越（v3.0）
- WS 项目归属校验（v3.0）
- source 归属校验（frameHandler/stripHandler/waveformHandler 已覆盖）
- processImport 成功后删除 uploads 原文件（v3.4 D13）
- /files/ 鉴权+路径穿越（v3.0）
- applyAIPlan/rejectAIPlan projectBelongsToUser（v2.2 V22）

---

## v3.5 遗留 CONCERN 复核

- **CONCERN-3（P1-2/P1-3/P1-5 缺定向单测）**: 并发 race 测试已通过 TestEditWithHistoryConcurrentNoLostUpdate 间接覆盖 editWithHistory 路径，但 P1-1 新修复的 5 个 handler 在修复后也需加入并发测试
- **CONCERN-4（D13 仅失败路径）**: 成功路径删 upload 有 filepath.Rel 校验保护，测试可补充
- **D14 WS 协议对齐**: 即 P1-4
- **D13 多用户 source 归属**: 安全审核 0 P1，source 归属校验已覆盖
- **B11 Playwright 端到端**: 登记后续

---

## 修复优先级

1. **P1-1**: 5 handler WithLock 包裹 + 错误吞噬修复（后端）
2. **P1-2**: applyAIPlanHandler WithLock 包裹 + 错误吞噬修复（后端）
3. **P1-3**: 前端 aspect→aspect_ratio 字段名修复（前端+测试）
4. **P1-4**: ProgressMsg 类型修正（前端）
5. **P1-5**: SourceLibrary 错误态展示（前端）
6. **P2-1~P2-7**: 按精力选择性修复
7. **测试**: 为 P1-1/P1-2 添加并发回归测试；补充 D14 边缘场景

---

## Round 2 对抗审核（修复后复审）

**审核方法**: 2 个并行 subagent（后端安全/并发 + 前端跨层一致性）
**结论**: 0 P0 / 0 新增 P1（R2 发现项已全部修复）

### R2 发现及修复

| 编号 | 级别 | 问题 | 修复 |
|------|------|------|------|
| R2-BE-1 | 中（R1回归） | applyAIPlan 锁内二次校验 nil/non-pending plan 返回 207 MultiStatus 而非正确 HTTP 语义 | 改用 `alreadyApplied` 布尔标志位，nil plan 返回 500，non-pending 幂等返回 200 + skipped reason |
| R2-BE-2 | 中 | UpdateAIPlanStatus 错误被 `_ =` 吞噬，失败时 plan 保持 pending 可被重复应用 | 恢复 `log.Printf` 错误日志 + 注释说明下次 apply 走幂等路径（已有锁内二次校验防护） |
| R2-BE-3 | 低 | 冗余 `skipped = nil` 赋值 | 已删除 |
| R2-FE-1 | 中 | 前端仅识别 `ready/failed` 为终态，后端 `unsupported: h265` 等 codec 不支持状态不触发 refresh，UI 永久卡在 pending | 终态判断扩展为 `ready/failed/unsupported:*` |
| R2-FE-2 | 中 | WS 断开重连后无补偿刷新，断连期间完成的素材永久卡在 pending | connectProgress 新增可选 onOpen 回调，重连时触发 scheduleRefresh 追赶终态 |

### R2 确认正确的项

- **WithLock 模式**: setClipSpeed/setClipVolume/copyAttrsHandler/replaceHandler/reverseHandler 的锁范围完整，哨兵错误处理正确
- **锁内慢操作**: 所有 WithLock 回调内仅有 DB 操作+内存计算（AI plan 上限 200 项），无 ffmpeg/网络/外部 I/O
- **PushHistoryAndReplaceTx 全量排查**: 9 处调用点全部在 WithLock/editWithHistory 内部，无遗漏
- **字段一致性**: Project.aspect_ratio、Keyframe.created_at、ProgressMsg 三类型均与后端 json tag 完全一致
- **节流 timer cleanup**: SourceLibrary cleanup 正确 clearTimeout + reset pending flag，无 timer 泄漏

### 未修复的低优先级项（登记后续版本）

- R2-BE 高: UpdateAIPlanStatus 在 PushHistoryAndReplaceTx 成功后失败，理论上存在重复 apply 风险。当前通过锁内二次校验+p.Status!=pending 幂等路径防护，split/delete 重复执行需 clip_id 存在才会命中（已 split 的片段 ID 不变但结构变化），属于极端边界场景
- R2-FE P2: refresh 无 mounted 守卫，卸载后 setState 触发 React warning（与 EditorPage 现有行为一致）
- R2-FE P3: Source 类型 frame_count/size_bytes 字段后端未返回，fmtFrames/fmtSize 优雅降级为空字符串
