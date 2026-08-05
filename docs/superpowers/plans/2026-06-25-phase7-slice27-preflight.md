# 切片 27 — 阶段 7 前置审核修复（P0 高危 + 中危精选）

**日期**: 2026-06-25
**阶段**: 阶段 7 第 1 步（切片 27）
**状态**: 已完成
**关联 spec**: `.trae/specs/phase-7-ai-and-final-completion/spec.md`

---

## 目标

在进入 L-06/L-05/L-07 完整版 + 性能优化 + 真机验证之前，修复切片 21 全量审核遗留的高危问题，确保后续 AI 功能开发建立在稳固的基础上。

## 修复清单

### 后端高危（3 项）

| ID | 问题 | 修复方式 | 测试 |
|---|---|---|---|
| H-1 | 会话锁 Refresh 方法从未被调用，长编辑会话 TTL 过期会被他人抢占 | 新增 `refreshSessionLock(c, pid)` 函数，在 18 个编辑 handler 入口调用（editWithHistory 自动覆盖 15 个 + undoHandler/redoHandler/aspectHandler + 8 个项目级 handler 显式调用） | TestRefreshExtendsTTL + TestEditHandlerRefreshesLock |
| H-2 | PushHistory + ReplaceClips 非事务化，中间失败导致状态不一致 | 提取 `PushHistoryTx(tx, pid)` + 新增 `PushHistoryAndReplaceTx(pid, inputs)`（snapshotProject 在事务外读取避免 MaxOpenConn=1 死锁），editWithHistory 改用此方法 | TestPushHistoryAndReplaceTxRollback |
| H-3 | freezeHandler 关键帧转移坐标混用：freezeTimeSec 用源帧坐标（未除 speed），kf.TimeSec 是时间线坐标 | freezeTimeSec 改为 `float64(body.Frame-origInFrame) / float64(origFPS*speed)`；转移条件改 `>= freezeEndSec`（freezeEndSec = freezeTimeSec + frameDurSec）避免负 time_sec；转移时间 `kf.TimeSec - freezeEndSec` | TestFreezeTransfersKeyframes + TestFreezeAtLastFrame |

### 前端高危（5 项）

| ID | 问题 | 修复方式 | 测试 |
|---|---|---|---|
| H1 | handleSplit 中 offsetWithin 漏乘 speed，调速片段分割位置错误 | `offsetWithin = Math.round(offsetSec * (currentClip.speed ?? 1) * currentFps)` | 4 个 speed 档位测试（0.5/1/2/4） |
| H2/H3 | handleSpeedChange/handleColorChange/handleFadeChange/handleVolumeChange 失败时不回滚 state/clips | 参照 handleMuteToggle 模式，catch 块中 setSpeedState/setColorState/setVolumeState/setClips 回滚 | 4 个回滚测试 |
| H4 | interpolateKeyframes 除零：两个 time_sec 相同的关键帧导致 dt=0，返回 NaN | `if (dt <= 0) { return filtered[i].value; }` | keyframeMath.test.ts 除零测试 |
| H5 | handleAddKeyframe/handleDeleteKeyframe 切换片段竞态：await 期间切换 currentClip 导致旧片段数据写入新片段 | `kfReqId` ref 模式，await 返回后比对 reqId 是否过期 | A→B→C 三次切换测试 |

### 中危精选（8 项）

| ID | 问题 | 修复方式 |
|---|---|---|
| M-1 | 离线只读守卫仅覆盖部分 handler，9 个 group/undo-redo + 5 个 inline + 粘贴按钮 + flushTransform 防抖缺失 | 26 处写 handler 全部添加 `if (!online) { setLastAction("离线模式：只读"); return; }` |
| M-2 | SourceBrowser 上级按钮用字符串长度比较夹紧 basePath，可被同长度前缀绕过 | 改为 `parent === basePath \|\| parent.startsWith(basePath + "/")` 前缀匹配 |
| M-3 | L-07 埋点缺失 11 个 handler（copyAttrs/replace/paste/7 个分组/aspect） | 11 个 handler 末尾调用 `s.logAction(pid, actionType, clipID, paramsJSON)`，失败不阻塞 |
| M-4 | Timeline onSeek 死代码 prop 声明 + EditorPage 传值 | 删除 prop 声明 + 传值 + 6 处测试 onSeek 传值 |
| M-5 | editWithHistory 仍用非事务化 PushHistory + ReplaceClips | 改用 PushHistoryAndReplaceTx（与 H-2 同一修复） |
| M-6 | splitHandler 关键帧转移坐标不一致：splitTimeSec 未除 speed | splitTimeSec 改为 `float64(body.Offset) / float64(origFPS*speed)`，与 freezeHandler 一致 |
| M-7 | aspectHandler 缺少 refreshSessionLock | 添加 `s.refreshSessionLock(c, pid)` |
| M-8 | 8 个项目级写操作 handler 缺少 refreshSessionLock（importSource/appendClip/uploadSourceHandler/addMarker/deleteMarker/addKeyframe/updateKeyframe/deleteKeyframe） | 全部添加 `s.refreshSessionLock(c, pid)` |

### 死代码清理（3 项）

- 删除 `internal/media/ffmpeg.go` 的 `ProbeDurationSec` 函数（无调用方）
- 删除 `Timeline.tsx` 的 `onSeek` prop 声明 + `EditorPage.tsx` 传值
- 合并 `EditorPage.tsx` 两个重复的 cleanup effect 为 1 个

## 测试新增

### 后端（8 个）

1. `TestRefreshExtendsTTL` (lock_test.go) — 会话锁 TTL 续期
2. `TestEditHandlerRefreshesLock` (api_test.go) — 编辑 handler 调用 Refresh
3. `TestPushHistoryAndReplaceTxRollback` (store_test.go) — 事务回滚验证
4. `TestFreezeTransfersKeyframes` (api_test.go) — freeze 关键帧转移
5. `TestFreezeAtLastFrame` (api_test.go) — freeze 最后一帧边缘场景
6. `TestCopyAttrsLogsAction` (api_test.go) — L-07 埋点验证
7. `TestSplitTransfersKeyframes` (api_test.go) — split 关键帧转移 speed=1
8. `TestSplitTransfersKeyframesWithSpeed` (api_test.go) — split 关键帧转移 speed=2

### 前端（11 个）

1-4. `EditorPage.fps.test.tsx` speed=0.5/1/2/4 调速分割测试
5-8. `EditorPage.test.tsx` H2/H3 乐观回滚测试（4 个）
9-10. `EditorPage.test.tsx` H5 竞态测试（单切换 + A→B→C 三次切换）
11. `keyframeMath.test.ts` H4 除零测试

## 验证结果

- `go test ./... -short -count=1`：11 包全绿
- `cd web && npx vitest run`：24 文件 / 175 测试全绿
- `cd web && npx tsc -b`：无错误
- `cd web && npm run build`：成功

## 循环 B 多 subagent 多维度审核

4 轮 4 维度（安全/正确性/性能/测试覆盖）并行审核：

| 轮次 | 安全 | 正确性 | 性能 | 测试覆盖 | 结果 |
|---|---|---|---|---|---|
| 第 1 轮 | 不通过（1 中+4 低） | 不通过（3 中+2 低） | 通过 | 不通过（2 中+8 低） | 修复 6 中危 |
| 第 2 轮 | 不通过（1 中：5 inline 守卫缺失） | 通过（1 低） | 通过 | 通过 | 修复 5 inline 守卫 + freeze 边界 + split 坐标 + aspect 续期 |
| 第 3 轮 | 通过（2 低） | 通过（1 低：split 无测试） | 通过 | 通过 | 修复 粘贴守卫 + 8 handler 续期 + 2 split 测试 |
| 第 4 轮 | 通过 | 通过 | 通过 | 通过 | **全部通过** |

## 下一阶段

进入切片 28 — L-06 AI 策略计划生成（ai_plans 表 + LLM 客户端 + 生成/应用/拒绝 API + Timeline 计划层 + EditorPage 按钮）。
