# 多维度代码审查报告 v3.4

> 持续审查循环第 5 轮（在 v3.0/v3.1/v3.2/v3.3 基础上继续推进）
> 日期：2026-07-09
> 范围：后端安全/正确性 + 前端正确性 + 跨层攻击面，3 个独立子代理并行审查
> 登记待办项验证：F5 上传归属 + 关键帧校验、F9 relink codec、F7 快照内存放大、F10/F11 关键帧范围 + 负时长、B11 前端对抗用例

## 1. 本轮目标

在 v3.3 关闭 F2（AI 计划 clip_index 漂移）基础上，从登记清单中选取剩余待办项进行验证与修复，并对未登记的跨切片累积问题进行新鲜对抗性扫描。

## 2. 测试基线（修复前）

- Go：`go test ./... -short` 全绿（13 包 ok）
- 前端：665 测试通过
- 工作树：clean（仅 `.workbuddy/` 未跟踪）

## 3. 审查流程

3 个独立子代理并行：

- **后端安全审核员**：扫描 internal/ 全部包，验证 F5/F9/F7/F10/F11
- **前端正确性审核员**：扫描 web/src/ 全部组件，验证 B11/F10/F11
- **跨层攻击面审核员**：红队视角，扫描前后端数据契约/WS/文件路径/Cookie-CORS/AI计划/关键帧/导出/重链/快照/L-11

汇总去重后输出本报告。

## 4. 已验证闭合的登记待办项

以下登记项经验证**已闭合**，不再列为缺陷：

| 登记项 | 验证结果 |
|--------|----------|
| F5 上传归属（uploadSource/importSource/importBatch） | 三处均校验 `projectBelongsToUser(pid)`，pid 来自 URL 路径参数，前端无法绕过 ✓ |
| F5 关键帧 CRUD 归属（ClipBelongsToProject/KeyframeBelongsToProject） | list/add/update/delete 全链路校验 ✓ |
| F5 关键帧 easing/property 白名单 | `keyframePropertyWhitelist` + `keyframeEasingWhitelist` 完整 ✓ |
| F7 listActionsHandler 内存放大 | 500 上限（api.go:3543-3551）✓ |
| F7 ListActionTimeline 内存放大 | 200 硬上限（store.go:1588）✓ |
| F11 pasteHandler 负时长 | `outFrame <= body.InFrame` 拒绝（api.go:2619-2622）✓ |
| F11 replaceHandler 防御性裁剪 | `OutFrame > maxFrame` 裁剪到 maxFrame（api.go:3159-3161）✓ |
| F11 freezeHandler frame 范围 | `frame <= clip.In \|\| frame >= clip.Out` 拒绝（api.go:3406）✓ |
| F11 timeline.Split offset 范围 | `offset <= 0 \|\| offset >= c.Len()` 拒绝（ops.go:63）✓ |

## 5. 发现项汇总（去重后）

| ID | 维度 | 优先级 | 登记待办 | 简述 | 涉及文件 |
|----|------|--------|----------|------|----------|
| D1 | 正确性/跨层 | **P1** | F9 | relink 不校验 codec 且复用旧 proxy | relink/match.go:4-22, api.go:1734-1789 |
| D2 | 数据流/跨层 | **P1** | F5-kf | 关键帧 scale/rotation/tx/ty 预览动导出静 | api.go:3930-3934, export.go:341-393, ParamPanel.tsx:285/298 |
| D3 | 正确性 | **P1** | F10/F11 | 前端淡入淡出输入框可输入负数 | ParamPanel.tsx:481-502 |
| D4 | 正确性 | **P1** | F10/F11 | handleAddKeyframe 未校验 timeInClip 范围 | EditorPage.tsx:972/983 |
| D5 | 正确性 | **P1** | B11 | handleBatchDelete 无防双击保护 | EditorPage.tsx:1277-1292/1693-1699 |
| D6 | 正确性 | P2 | F10/F11 | clampScrollSec 无上限钳制（D4 根因） | EditorPage.tsx:270 |
| D7 | 正确性 | P2 | F10 | 后端关键帧 time_sec 无上限校验 | api.go:3994-3997 |
| D8 | 正确性 | P2 | — | applyTransformField fade_in/out_sec 无范围校验 | api.go:4375-4378 |
| D9 | 正确性 | P2 | F11 | store 层缺乏负时长片段兜底校验 | store.go:692-713/853-878 |
| D10 | 正确性 | P2 | F10 | 关键帧 value 无范围校验 | api.go:3965-4068 |
| D11 | 数据流 | P2 | F7 | timeline 端点加载前端不使用的 before/after_state | store.go:1587-1602, api.go:3579-3591 |
| D12 | 版本兼容 | P2 | — | 旧格式快照恢复时关键帧被无条件清空（markers 有 nil 守卫，keyframes 无） | store.go:1392-1420 |
| D13 | 跨层越权 | P2 | F5 | serveFile 对 /files/uploads/* 无归属校验 | api.go:1385-1449 |
| D14 | 协议一致性 | P2 | — | WS pubProgress 字段与前端 ProgressMsg 类型不匹配 | api.go:775, api.ts:360 |
| D15 | 正确性 | P2 | B11 | 变换模式 30s 计时器可在手势进行中触发模式切换 | PreviewPlayer.tsx:343-353 |
| D16 | 测试覆盖 | P2 | B11 | 6 个对抗用例测试盲区 | 多文件 |

**P0 发现**：0 项
**P1 发现**：5 项（D1-D5）
**P2 发现**：11 项（D6-D16）

## 6. 缺陷详解（P1）

### D1 — relink 不校验 codec 且复用旧 proxy（F9）

**根因**：`relink.Spec` 仅含 `Hash/Width/Height/Fps/DurationSec`（match.go:4-10），无 `Codec` 字段。`Match()` 仅比较分辨率/帧率/时长，不比 codec。`relinkHandler` 构造 spec 时不传 Codec（api.go:1734-1746），匹配通过后 `Proxy720: src.ProxyPath`（api.go:1763）直接复用旧 proxy。

**失败模式**：

1. 用户导入 S1（h264），系统生成代理 P1
2. 用户 relink 到 S2（hevc，与 S1 同分辨率/帧率/时长，5% 容差匹配通过）
3. `relink.Match` 返回 true（codec 未校验）
4. `sm.Proxy720 = src.ProxyPath`（P1 旧代理保留）
5. `os.Stat(P1)` 成功 → 不触发重新生成
6. 结果：`sources.path` 指向 S2，但 `sources.proxy_path` 指向 P1（基于 S1）→ 预览与源不符

**修复方案**：

1. `relink.Spec` 新增 `Codec string` 字段
2. `Match()` 在 hash 不匹配时增加 codec 相等校验
3. `relinkHandler` 构造 spec 时传 Codec
4. codec 不匹配或 hash 不匹配时强制重新生成 proxy（删除旧代理文件 + 置空路径 + 触发 processImport）

### D2 — 关键帧 scale/rotation/tx/ty 预览动导出静（F5-kf）

**根因**：`keyframePropertyWhitelist` 接受 `tx/ty/scale/rotation/brightness/contrast/saturation` 七种属性（api.go:3932-3933），前端 ParamPanel 为 scale/rotation 渲染关键帧按钮（ParamPanel.tsx:285/298），前端 `interpolateKeyframes` 对所有属性插值用于预览动画（keyframeMath.ts:4-25）。

但导出滤镜链中：

- `scale` 使用片段静态值 `nz(c.Scale, 1)`（export.go:123），不读关键帧
- `eq` 滤镜 sendcmd 仅覆盖 `brightness/contrast/saturation`（export.go:174/385-393）
- `hasColorKeyframes` 仅检查色彩属性（export.go:344-345）

**失败模式**：用户在预览看到缩放/旋转关键帧动画，导出后成片是静态的——预览≠导出。

**修复方案**（方案A，推荐）：从 `keyframePropertyWhitelist` 移除 `tx/ty/scale/rotation`，后端拒绝非色彩关键帧，前端 ParamPanel 移除对应 kfButton。已存在的非色彩关键帧导出时忽略（hasColorKeyframes 已正确过滤）。

### D3 — 前端淡入淡出输入框可输入负数（F10/F11）

**根因**：ParamPanel 淡入/淡出 `onChange` 仅检查 `!isNaN(v)`，不校验范围。HTML `min={0} max={10}` 仅为浏览器提示，用户可直接输入负数。

**失败模式**：用户输入 `fade_in_sec = -3`，后端 transformHandler 有 `0~60` 校验会拒绝，但前端无校验导致用户体验差且依赖后端兜底。

**修复方案**：ParamPanel onChange 钳制 `[0, 10]`（与 HTML min/max 一致）。

### D4 — handleAddKeyframe 未校验 timeInClip 范围（F10/F11）

**根因**：`timeInClip = centerSec - currentClipStartSec`（EditorPage.tsx:972），当 `centerSec > totalSec`（用户滚动到末尾后继续拖拽），`timeInClip` 超出片段时长，仍传给 `addKeyframe` API。

**根因根因**：`clampScrollSec` 仅有下限钳制（EditorPage.tsx:270），无上限。

**失败模式**：用户滚动到末尾后添加关键帧 → `time_sec` 超出片段时长 → 后端存储无效关键帧，插值永远不到达。

**修复方案**：

1. `clampScrollSec` 加上限 `Math.min(upper, ...)`（D6 一并修复）
2. `handleAddKeyframe` 中 `timeInClip` 钳制到 `[0, clipDurSec]`

### D5 — handleBatchDelete 无防双击保护（B11）

**根因**：`handleBatchDelete`（EditorPage.tsx:1277-1292）在 `await batchDeleteClips` 完成后才清空 `selectedClipIds`，期间按钮仍可点击，第二次点击使用闭包中相同的 `selectedClipIds` 发起第二次 API 调用。对比 `ExportPage.tsx` 有 `exportingRef` 防双击，`handleBatchDelete` 无类似 ref。

**失败模式**：狂点批量删除 → 两次 API 并发 → 第二次 `setClips(res.clips)` 覆盖第一次 → 片段状态不一致。

**修复方案**：引入 `deletingRef`，handler 入口检查并设置，finally 清空。

## 7. 缺陷详解（P2，本轮一并修复）

### D6 — clampScrollSec 无上限钳制（F4，D4 根因）

`clampScrollSec`（EditorPage.tsx:270）仅 `Math.max(-centerOffsetSec, s)`，无上限。修复：加 `Math.min(totalSec - centerOffsetSec, ...)`。

### D7 — 后端关键帧 time_sec 无上限校验（F10）

`addKeyframeHandler`（api.go:3994-3997）仅校验 `< 0`，无上限。修复：增加常数上限 `MaxKeyframeTimeSec = 86400`（与 marker position_sec 一致），避免存储明显无效值。

### D8 — applyTransformField fade_in/out_sec 无范围校验

`applyTransformField`（api.go:4375-4378）未校验 fade 范围，AI 计划可绕过 transformHandler 的 `0~60` 限制。修复：增加范围校验。

### D9 — store 层缺乏负时长片段兜底校验（F11）

`AppendClipWithFPS`/`ReplaceClipsTx` 不校验 `outFrame > inFrame`。修复：AppendClipWithFPS 增加校验；ReplaceClipsTx 改为日志警告（避免阻断历史快照恢复）。

### D10 — 关键帧 value 无范围校验（F10）

`addKeyframeHandler`/`updateKeyframeHandler` 对 value 无范围校验。修复：按 property 分组校验（brightness -1~1、contrast/saturation 0~3、scale >0），并拒绝 NaN/Infinity。

### D11 — timeline 端点加载前端不使用的 before/after_state（F7）

`ListActionTimeline`（store.go:1589）SELECT 含 before_state/after_state，前端 UserAction 类型无此字段，ActionSummaryPanel 仅用 created_at + action_type。修复：SQL 去掉这两列。

### D12 — 旧格式快照恢复时关键帧被无条件清空

`restoreProjectTx` 关键帧 DELETE 无 nil 守卫（store.go:1392），markers 有（store.go:1425）。修复：增加 `if data.Keyframes != nil` 守卫，与 markers 对称。

### D13 — serveFile 对 /files/uploads/* 无归属校验（F5）

短期方案：导入流水线完成后删除 uploads 原始文件（proxy 已生成），消除 IDOR 攻击面。

### D14 — WS pubProgress 字段与前端 ProgressMsg 类型不匹配

后端发 `{source_id, phase, status}`，前端类型 `{type, pct?, msg?}`。修复：前端类型改为匹配实际 wire format。

### D15 — 变换模式 30s 计时器可在手势进行中触发

修复：`pointerStart.size > 0` 时暂停计时器。

### D16 — 6 个对抗用例测试盲区（B11）

补充：负数淡入/超时长关键帧/批量删除双击/scrollSec越界/30s计时器手势中触发/上传导出中切项目。

## 8. 修复优先级

**本轮修复（v3.4）**：

- P1 全部 5 项（D1-D5）
- P2 关键 6 项（D6/D7/D8/D9/D10/D11/D12）— 与 P1 同根或同模块，一并修复避免无限循环
- P2 测试覆盖 1 项（D16）— 配套对抗测试

**接受现状或 defer v3.5**：

- D13 serveFile /files/uploads/* 归属 — 短期删除原文件已消除攻击面，多用户归属校验 defer
- D14 WS pubProgress 类型对齐 — 当前唯一消费者忽略消息体，运行时无 bug，defer
- D15 30s 计时器手势中触发 — 罕见场景，本轮一并修复（改动小）

## 9. 仍登记、留待 v3.5+ 后续轮次

- F5 serveFile uploads 多用户归属校验（D13 部分缓解）
- F7 ListActionTimeline 已去掉 before/after_state，但 listActions 仍返回完整 params_json（已 500 上限）
- B11 剩余对抗用例（上传/导出中切项目，需 Playwright 集成测试）
- D14 WS 协议字段对齐（需前后端协同改造）

## 10. 结论

第 5 轮审查发现 0 P0 + 5 P1 + 11 P2，去重后确认 5 项 P1 为真实控制失效，影响产品核心功能（relink 正确性、关键帧预览导出一致性、输入校验、防双击）。本轮修复全部 P1 + 关键 P2 + 对抗测试，关闭登记待办 F9/F10/F11/F5-kf/B11。
