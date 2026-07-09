# 审查报告 v3.0 — 多维度代码深度审查

> 项目：new_docket_cut（手机端远程视频编辑器）｜基线版本：v2.9｜审查日期：2026-07-09
> 审查方式：3 个独立子代理并行审查（后端安全/正确性、前端正确性/性能、跨层攻击面）+ 人工交叉复核。
> 维度：安全 / 正确性 / 性能 / 测试覆盖。

## 1. 测试基线（审查前）

| 层 | 命令 | 结果 |
|----|------|------|
| Go 构建 | `go build ./...` | ✅ 通过 |
| Go 静态 | `go vet ./...` | ✅ 零警告 |
| Go 测试 | `go test ./... -short` | ✅ 全绿（13 包） |
| 前端类型 | `npx tsc -b` | ✅ 通过 |
| 前端测试 | `npx vitest run` | ✅ 全绿（664 用例） |

结论：项目在 v2.9 已闭环全部历史审计项，代码层零已知问题。本轮为**新鲜对抗性复核**，目标是发现仍真实存在的缺陷，而非重复报告已修复项。

## 2. 发现汇总

| 严重度 | 数量 | 本轮处理 |
|--------|------|----------|
| P0（数据损坏/越权） | 2 | ✅ 已修复 2 |
| P1（安全/正确性） | 6 | ✅ 已修复 2（符号链接穿越、rename 非原子）；🟡 登记 4（跨项目粘贴源、AI 计划索引漂移、登录暴力防护、并发读改写） |
| P2（打磨/纵深） | 12 | ✅ 已修复 1（跨项目状态残留×3）；🟡 登记 11 |

## 3. 详细发现

### 3.1 正确性（数据损坏风险）— 本轮最高优先级

| ID | 严重度 | 位置 | 描述 | 状态 |
|----|--------|------|------|------|
| B1 | **P0** | web/src/EditorPage.tsx（flushTransform/flushColor/flushVolume） | `pendingRef`/`pendingVolumeRef`/调色/淡入淡出 debounce 在 `projectId` 同挂载切换时不清空；`flushTransform` 用残留旧片段 id + 新 `projectId` 落库，会把 A 项目的变换静默写成 B 项目的同名片段。 | ✅ R1 修复：三个 flush 增加「片段必须仍属于当前 `clips`」守卫 |
| B2 | **P0** | web/src/ExportedList.tsx:16/32 | `confirmAll`（二次点击确认删除全部导出）在 `projectId` 同挂载切换后残留；切到新项目单击即 `deleteAllExports(新项目)`。 | ✅ R1 修复：`useEffect(()=>setConfirmAll(false),[projectId])` |
| B3 | P1 | web/src/ExportPage.tsx（轮询闭包） | `<ExportPage>` 无 `key`，`setInterval` 闭包捕获旧 `projectId`，项目切换后继续向新项目 UI 写入旧项目的导出进度/完成态。 | ✅ R1 修复：`<ExportPage key={projectId}>` |
| B8 | P2 | web/src/StoragePanel.tsx:33 | `confirmingId`（清理孤儿源二次确认）同挂载切换未复位，存在误删新项目孤儿源风险。 | ✅ R1 修复：`useEffect(()=>setConfirmingId(null),[projectId])` |
| F2 | P1 | internal/api/api.go:4078 | `applyAIPlanHandler` 逐项应用时，`split`/`delete` 改写了 `tcs` 并使后续 `clip_index` 整体漂移，导致后续 transform/delete 作用于错误片段。 | 🟡 登记 R2 |
| F11 | P2 | internal/api/api.go:919 | 导出对 `OutSec<=InSec` 的异常片段仅累加 `totalSec` 保护，但仍纳入 `ExportArgsV2` 生成负/零时长 trim，可能令 ffmpeg 整体失败。 | 🟡 登记 R2 |

### 3.2 安全（越权/穿越）

| ID | 严重度 | 位置 | 描述 | 状态 |
|----|--------|------|------|------|
| F3 | **P1** | internal/api/api.go:1368/1353（pathAllowed/isPathWithinDir） | `pathAllowed` 仅用 `filepath.Abs` **不解析符号链接**；而 `c.File`/`os.ReadDir`/ffmpeg 跟随软链接。在 media_root 内放置指向 `/etc` 等目录的软链接即可越界读取/探测。v2.9 审计声明「路径穿越防护已完成」存在真实控制失效。 | ✅ R1 修复：`EvalSymlinks` 解析 + `resolveExistingPrefix` 辅助 |
| F1 | P1 | internal/api/api.go:2456 | `pasteHandler` 当请求带 `target_project_id`（≠pid）时 `crossProject=true`，跳过「源必须属本项目」校验，而 `source_id` 由客户端任意指定，可把任意项目的源粘贴进自己项目（IDOR）。 | 🟡 登记 R2 |
| F14 | P1 | internal/api/api.go:296（login） | 登录无速率限制/暴力防护，单 admin 账号可被无限次口令尝试。 | 🟡 登记 R2（加固） |
| F5 | P2 | internal/api/api.go:1297/1700 | `serveFile` 对 `/files/uploads/*` 豁免归属校验；上传文件名仅 `<unixSec>_<origName>`（1s 精度 + 可控名），存在碰撞/枚举风险（多用户场景下 IDOR）。 | 🟡 登记 R2 |
| F4 | P2 | internal/media/export.go:253 | `body.VCodec`/`body.Bitrate` 原样进入 ffmpeg argv，无白名单/正则校验（分辨率/fps 已校验，codec/bitrate 未校验）。 | 🟡 登记 R2 |
| F8-sec | P2 | internal/api/api.go:427 | `renameExportHandler` 先重命名磁盘文件、后更新 DB，二者非原子；DB 更新失败会残留「磁盘新名 + DB 旧名」的孤立文件。 | ✅ R1 修复：先更新 DB，磁盘失败回滚 DB |
| F9 | P2 | internal/relink/match.go | relink 的 Match 仅比分辨率/帧率/时长，忽略 codec，可能复用错误编码的旧 proxy。 | 🟡 登记 R2 |

### 3.3 并发 / 事务完整性

| ID | 严重度 | 位置 | 描述 | 状态 |
|----|--------|------|------|------|
| F4-conc | P2 | internal/api/api.go（editWithHistory 家族） | 除 `group_new`/`group_duplicate` 外，split/merge/delete/move/transform/speed/volume/copyAttrs/replace/batchDelete/applyAIPlan 均为「`ListClips`→改内存→`PushHistoryAndReplaceTx`」读改写，不在 `Store.WithLock` 内，并发编辑（会话锁支持多会话）会 last-writer-wins 丢失编辑，且 `ReplaceClipsTx` 按切片重排 `sort_order` 可能破坏时间线。 | 🟡 登记 R2 |

### 3.4 性能

| ID | 严重度 | 位置 | 描述 | 状态 |
|----|--------|------|------|------|
| F7 | P2 | internal/api/api.go:2005/2064/… | 结构操作 handler 在 `editWithHistory` 外额外 `ListClips` 一次；`logActionSnapshot` 把完整 clips JSON 写入 before/after_state，大时间线放大 user_actions 与 listActions 内存。 | 🟡 登记 R2（采样/复用） |

### 3.5 测试覆盖缺口

| ID | 严重度 | 位置 | 描述 | 状态 |
|----|--------|------|------|------|
| B11 | P2 | 前端测试 | 缺少：B1 跨项目 flush 污染、B2 confirmAll 跨项目残留、B3 导出轮询跨项目、v2.9 魔法常量、v2.8 变换手势/预览音频离线守卫等对抗用例。 | 🟡 R1 已补 B2 用例（计划）；其余 R2 |
| F10 | P2 | internal/api/api.go:3851 | 关键帧 `value` 无范围校验（transformHandler 对 transform 有 −1..1/0..3 校验，关键帧端点无），非法值（如 brightness=9999）流入 sendcmd 致导出失败。 | 🟡 登记 R2 |
| F5-kf | P2 | internal/media/export.go:342 | `keyframePropertyWhitelist` 含 tx/ty/scale/rotation，但导出仅对 brightness/contrast/saturation 发 sendcmd，位置/缩放/旋转关键帧动画实际不生效（渲染为静态）。 | 🟡 登记 R2 |

## 4. Round 1 已修复清单（v3.0）

1. **F3 符号链接路径穿越**（P1，安全）：`isPathWithinDir` / `pathAllowed` 增加 `EvalSymlinks` 解析 + `resolveExistingPrefix` 辅助函数；新增 `TestIsPathWithinDirSymlink`（受限环境自动 skip）。
2. **F8-sec renameExport 非原子**（P2，正确性）：改为先更新 DB 再重命名磁盘，磁盘失败回滚 DB。
3. **B1 跨项目变换污染**（P0，正确性）：`flushTransform`/`flushColor`/`flushVolume` 增加「片段必须仍属于当前 `clips`」守卫，依赖加入 `clips`。
4. **B2 跨项目误删全部导出**（P0，正确性）：`ExportedList` 增加 `projectId` 切换复位 `confirmAll`。
5. **B3 导出轮询串项目**（P1，正确性）：`<ExportPage>` 增加 `key={projectId}`，切换即卸载并清理 `setInterval`。
6. **B8 跨项目误清孤儿源**（P2，正确性）：`StoragePanel` 增加 `projectId` 切换复位 `confirmingId`。

## 5. 已登记延后项（Round 2+ 处理）

| ID | 严重度 | 计划轮次 |
|----|--------|----------|
| F1 跨项目粘贴源归属 | P1 | R2 |
| F2 AI 计划 clip_index 漂移 | P1 | R2 |
| F14 登录暴力防护 | P1 | R2 |
| F4-conc 并发读改写串行化 | P2 | R2/R3 |
| F4 codec/bitrate 白名单 | P2 | R2 |
| F5/F5-kf 上传归属 + 关键帧校验/动画一致性 | P2 | R2 |
| F9 relink codec 匹配 | P2 | R3 |
| F7 快照内存放大 | P2 | R3 |
| F10/F11 关键帧范围 + 负时长片段 | P2 | R2 |
| B11 前端对抗用例补全 | P2 | R2/R3 |

## 6. 交叉验证结论

- **归属校验 / SQL 注入 / 命令注入**：经独立子代理逐 handler 核查，全部写/读 handler 均调用 `projectBelongsToUser`（子资源 `ClipBelongsToProject`/`KeyframeBelongsToUser`），SQL 100% 参数化，ffmpeg 走独立 argv（无 shell 注入）。**结论：这些控制确实闭合**，仅「符号链接越界」是真实失效点（已修复）。
- **测试套件完整性**：仅 `internal/media/*_test.go` 存在合法的 `t.Skip`（按 ffmpeg/short 门控），前端无 `xit`/`describe.skip`。无被静默禁用却通过的错误断言。
