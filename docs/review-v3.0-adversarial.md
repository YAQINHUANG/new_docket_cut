# 对抗性审查报告 v3.0（红队 / Adversarial）

> 项目：new_docket_cut｜基线：v2.9｜日期：2026-07-09
> 立场：**假设攻击者已持有合法低权限账号（即便当前为单 admin，按多租户威胁模型推演），并掌握弱网、低端机、狂点、快速切项目、混合 fps/旋转素材等对抗条件。**
> 目标：击穿「权限边界、文件路径边界、并发原子性、状态生命周期」四类假设。

## 0. 红队假设与攻击面地图

```text
攻击面                      现有防护                              红队质疑
─────────────────────────────────────────────────────────────────────
HTTP API 归属校验           projectBelongsToUser 全覆盖            软链接越界读取(绕过文件层)
/files/* 路径穿越           isPathWithinDir + .. 剥离 + Clean        Abs 不解析软链接 → 失效
跨项目源引用               crossProject 分支跳过源校验             source_id 客户端任意指定 → IDOR
并发编辑                   会话锁(软锁)                            读改写不在 WithLock → 丢失更新
前端状态生命周期            App 返回列表→重建 EditorPage            同挂载 rerender 切换 projectId 状态残留
登录                        bcrypt 慢哈希                          无失败计数/锁定 → 暴力
导出参数                   分辨率/fps 校验                         VCodec/Bitrate 无白名单
```

## 1. 已击穿的控制（真实可利用）

### A1. 符号链接路径穿越（P1，已修复）

- **假设**：攻击者在任一 `MediaRoots` 内创建软链接 `link → /etc`（或 `/root`、其他项目目录）。
- **失效链**：`pathAllowed` 用 `filepath.Abs(p)` 仅规范化不解析软链接 → `Rel(mediaRoot, /app/media/link)` 返回 `link`（不以 `..` 开头）→ 放行；随后 `c.File(path)`/`os.ReadDir`/`media.Probe` 跟随软链接，读取 `MediaRoots` 之外内容。
- **影响**：信息泄露（读系统/其他项目文件）；若结合写路径可造成更大破坏。
- **修复**：`isPathWithinDir`/`pathAllowed` 对候选路径与根均做 `EvalSymlinks`（末端不存在的文件用 `resolveExistingPrefix` 仅解析已有父链），越界软链接在归属校验阶段即失败。新增 `TestIsPathWithinDirSymlink` 锁定行为。
- **红队复核**：修复后，`Rel(dataReal, EvalSymlinks(/app/media/link))` = `../../etc` → `startsWithDotDot` → 拒绝。✅ 控制闭合。

### A2. 跨项目粘贴源引用 IDOR（P1，登记 R2）

- **假设**：攻击者构造 `POST /clips/paste` body `{source_id: <他人项目的源ID>, target_project_id: <自己项目>, after_clip_id: ...}`。
- **失效链**：`crossProject=true` 时跳过 `src.ProjectID != pid` 校验；`source_id` 由客户端直传，未强制属于 `target_project_id`。
- **影响**：把任意项目的媒体嵌入自己项目（越权引用他人素材）。
- **修复方向**：`crossProject` 时必须经 `quick_hash` 从 target 项目解析源，或对 `body.SourceID` 做 `ClipBelongsToProject`/源归属于 target 的校验，绝不信任直传 `source_id`。

### A3. 跨项目状态残留导致静默数据损坏/丢失（P0×2 + P2，已修复 B1/B2/B8）

- **B1（数据损坏）**：`projectId` 同挂载切换后，`pendingRef` 残留 A 项目的片段 id；随后在 B 项目做结构编辑触发 `flushTransform()`，把 A 的变换写成 B 的同名片段。**这是唯一会损坏「另一项目数据」且在对抗场景（离线→在线翻转 + 快速切项目 + 顺手编辑）下可触发的缺陷。**
  - 修复：`flushTransform/flushColor/flushVolume` 增加「`clips.some(c=>c.id===p.clipId)`」守卫，依赖加入 `clips`。
- **B2（数据丢失）**：`ExportedList.confirmAll` 在 `projectId` 切换后残留，切到新项目单击即 `deleteAllExports(新项目)`。修复：`useEffect(()=>setConfirmAll(false),[projectId])`。
- **B8（误删）**：`StoragePanel.confirmingId` 同挂载切换未复位，可能误清新项目孤儿源。修复：同模式复位。
- **红队复核**：App 正常路径通过「返回列表→重建」卸载清理，缓解上述；但 `EditorPage.test.tsx` 已显式 `rerender({projectId:2/3})` 触发同挂载切换——证明该场景可达，B1–B3 为真实缺陷而非臆测。✅ 修复后守卫 + key 复位覆盖该路径。

### A4. 导出轮询闭包串项目（P1，已修复 B3）

- **假设**：用户在 A 项目启动导出（轮询中）→ 同挂载切到 B 项目。
- **失效链**：`<ExportPage>` 无 `key`，`setInterval` 闭包捕获旧 `projectId`，继续向 B 项目 UI `setStatus/setProgress/setFile/setRefreshKey`。
- **影响**：B 项目显示 A 的导出进度/完成态，并误触发 B 的 `ExportedList` 刷新。
- **修复**：`<ExportPage key={projectId}>` → 切换即卸载并清理 interval。

## 2. 边界 / 竞态 / 假设失效（登记 R2+）

### B. 并发读改写非原子（P2，F4-conc）

会话锁为软锁且设计支持多会话；`editWithHistory` 家族的「`ListClips`→改内存→`PushHistoryAndReplaceTx`」读改写不在 `Store.WithLock` 内。两个标签页并发编辑会 last-writer-wins 丢失其一的编辑；`ReplaceClipsTx` 按切片重排 `sort_order`，丢失更新可破坏时间线顺序。`group_new`/`group_duplicate` 已正确用 `WithLock`，应推广到全部编辑 handler。

### C. 登录无暴力防护（P1，F14）

`login` 仅 bcrypt 慢哈希，无失败计数/锁定/验证码。单 admin 账号可被离线爆破。建议：基于 IP+账号的失败计数 + 指数退避/临时锁定（内存或 Redis），并复用现有 `ConstantTimeCompare`。

### D. 导出参数未白名单（P2，F4）

`body.VCodec`/`body.Bitrate` 原样进 ffmpeg argv。非 shell 注入，但可走私选项或强制导出失败（DoS）。建议：`VCodec ∈ {libx264,libx265,h264_qsv,hevc_qsv,…}` 白名单；`Bitrate` 匹配 `^\d+[kKmM]?$`。

### E. AI 计划 clip_index 漂移（P1，F2）

`applyAIPlanHandler` 在第 i 项 `split` 后，`tcs` 改变，后续项的 `clip_index` 基于「生成计划时的旧顺序」会指向错误片段。建议：维护「原始 index→当前 clipID」映射，或计划内引用稳定 clipID 而非顺序索引。

### F. 关键帧校验/动画不一致（P2，F10/F5-kf）

- 关键帧 `value` 无范围校验（transformHandler 对 transform 有范围校验），非法值流入 sendcmd。
- `keyframePropertyWhitelist` 含 tx/ty/scale/rotation，但导出仅对 brightness/contrast/saturation 发 sendcmd → 位置/缩放/旋转关键帧动画实际不生效。

## 3. 红队未击穿（确认闭合，不重复报告）

- **SQL 注入**：100% 参数化；`IN` 占位符由内部常量切片长度拼接，非外部输入；`ensureColumn` 表/列/类型为 `Open` 内硬编码白名单。✅
- **命令注入**：`exec.CommandContext` 走独立 argv，路径不进 filtergraph，仅数值经 `trimNum` 注入。✅
- **密钥泄露**：日志无密钥；`config.yaml` 用 bcrypt 哈希；`login.json` 已被 `.gitignore` 忽略（非仓库泄露）。✅
- **归属校验覆盖**：逐 handler 核查，project/clip/source/export/marker/keyframe/AI-plan/AI-suggestion/actions/storage/orphans/undo-redo/export-status/poll 全部 `projectBelongsToUser` 或子资源校验。✅

## 4. Round 1 对抗修复验证

| 控制 | 修复 | 验证方式 |
|------|------|----------|
| 软链接越界 | EvalSymlinks + resolveExistingPrefix | `TestIsPathWithinDirSymlink`（受限环境 skip） |
| 跨项目变换污染 | flush 守卫 `clips.some` | 类型检查 + 计划补 EditorPage 对抗用例 |
| 跨项目误删全部导出 | confirmAll 切换复位 | 计划补 ExportedList rerender 用例 |
| 导出轮询串项目 | ExportPage key | 卸载清理 interval（既有测试覆盖 key 重建） |
| rename 非原子 | DB 先更新 + 磁盘失败回滚 | 既有 rename 测试仍通过 |

## 5. 残留对抗风险（R2+ 处理）

见 `review-v3.0-report.md` 第 5 节「已登记延后项」。最高优先级：**A2 跨项目粘贴源 IDOR、E AI 计划索引漂移、C 登录暴力防护、B 并发读改写串行化**。
