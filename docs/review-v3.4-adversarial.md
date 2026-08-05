# 对抗性红队审查报告 v3.4

> 红队视角：假设攻击者/异常用户/弱网/低端机/狂点/快速切项目/异常输入
> 日期：2026-07-09
> 范围：跨前后端、跨协议层、跨数据流的控制失效

## 1. 红队假设矩阵

| 假设 | 应用场景 | 发现 |
|------|----------|------|
| 多租户低权限账号 | A 用户访问 B 用户资源 | F5 上传归属已闭合；D13 uploads IDOR 部分缓解 |
| 弱网 | 超时/重试/取消 | fetchWithTimeout 已实现；WS 重连已实现 |
| 狂点 | 并发请求导致数据撕裂 | D5 批量删除双击；editWithHistory 已串行化（v3.2） |
| 快速切项目 | A→B→C 旧响应覆盖新响应 | refreshReqId/kfReqId/aiReqId 已覆盖；D4 scrollSec 越界 |
| 异常输入 | 负数/超大数/空字符串/NaN | D3 淡入负数；D4 关键帧超时长；D7/D10 关键帧 time/value 无上限 |
| 卸载中途 | 异步请求返回时组件已卸载 | mountedRef 完整覆盖 |
| 跨层协议不一致 | 前端类型与后端响应不符 | D2 关键帧预览≠导出；D14 WS 字段不符；D12 旧快照 keyframes 清空 |
| 版本兼容 | 旧数据 + 新代码 | D12 旧快照 keyframes 无 nil 守卫；F2 已闭合 |

## 2. 红队发现（按攻击面分类）

### 2.1 跨层协议攻击面

#### A1 — 关键帧预览导出语义分叉（D2，P1）

**攻击链**：

1. 攻击者（或善意用户）为片段添加 `scale` 关键帧动画
2. 前端 `interpolateKeyframes`（keyframeMath.ts:4-25）对所有属性插值，预览显示缩放动画
3. 用户相信剪辑已配置动画，导出
4. 后端 `hasColorKeyframes`（export.go:344-345）仅检查色彩属性 → 返回 false
5. `GenerateSendcmdFiles` 跳过该片段，不生成 sendcmd
6. 导出 `scale` 使用静态值 `nz(c.Scale, 1)`（export.go:123）
7. **成片是静态的，预览是动画的** — 预览≠导出

**红队评价**：这是产品核心价值（视频编辑正确性）的数据流完整性失效。前端测试只验证插值数学，后端测试只验证 ffmpeg argv，跨层差异无人覆盖。用户无法通过测试发现，只能在使用中发现——损伤信任。

**修复**：方案A 移除非色彩属性白名单，消除预览导出分叉根源。

#### A2 — WS 协议字段谎言（D14，P2）

**攻击链**：

1. 后端 `pubProgress` 发送 `{"source_id":..., "phase":..., "status":...}`（api.go:775）
2. 前端 `ProgressMsg` 类型声明 `{type, pct?, msg?}`（api.ts:360）
3. 当前唯一消费者 `SourceLibrary.tsx:50` 传入 `() => refresh()` 忽略消息体 → 运行时无 bug
4. 未来开发者按 `ProgressMsg` 类型读 `m.type`/`m.pct` → undefined
5. 类型契约是谎言，误导后续开发

**红队评价**：当前无运行时影响，但类型谎言是技术债。任何依赖 pct 的未来功能（如进度条）将基于错误假设。

**修复**：本轮 defer（需前后端协同改造），登记 v3.5。

### 2.2 跨层越权攻击面

#### A3 — relink codec 不校验导致 proxy 污染（D1，P1）

**攻击链**：

1. 用户导入 S1（h264），系统生成 P1（基于 S1）
2. 用户 relink 到 S2（hevc，同分辨率/帧率/时长，5% 容差匹配通过）
3. `relink.Match` 不比 codec → 返回 true
4. `sm.Proxy720 = src.ProxyPath`（P1 旧代理保留）
5. `os.Stat(P1)` 成功 → 不触发重新生成
6. `sources.path = S2`，`sources.proxy_path = P1` → 预览与源不符
7. 导出用 S2（hevc），预览用 P1（基于 S1 h264）→ 用户看到的内容与导出不一致

**红队评价**：即使 codec 相同（h264→h264 不同文件），旧 proxy 也会被保留——新旧源是不同文件，代理内容必须重新生成。这是 relink 功能的核心正确性失效。

**修复**：relink.Spec 加 Codec 字段 + Match 加 codec 校验 + hash/codec 不匹配时强制重生成 proxy。

#### A4 — uploads IDOR（D13，P2）

**攻击链**：

1. 用户 A 上传文件，保存为 `/files/uploads/<unixSec>_<origName>`
2. 用户 B 猜测时间戳 + 文件名，访问 `/files/uploads/<ts>_<name>`
3. serveFile 无 uploads case，仅 requireAuth + isPathWithinDir → B 读取 A 的上传文件

**红队评价**：单 admin 部署下影响有限。多用户场景下是 IDOR。短期删除原文件消除攻击面。

**修复**：processImport 成功后删除 uploads 原文件（proxy 已生成）。

### 2.3 异常输入攻击面

#### A5 — 关键帧 value 无范围校验（D10，P2）

**攻击链**：

1. 攻击者直接 POST `/api/projects/:id/clips/:cid/keyframes` 传 `{"property":"brightness","value":9999}`
2. 后端接受，存入 DB
3. 导出 sendcmd 写入 `eq brightness 9999`
4. FFmpeg eq 滤镜 brightness=9999 → 全白帧或拒绝执行

**红队评价**：前端 ParamPanel 滑块有 min/max，但前端可被绕过。后端必须校验。对比 transformHandler 已有完整范围校验，keyframe handler 遗漏。

**修复**：按 property 分组校验 + 拒绝 NaN/Infinity。

#### A6 — 关键帧 time_sec 无上限（D7，P2）

**攻击链**：

1. 攻击者传 `{"time_sec": 99999}`
2. 后端仅校验 `>= 0`，接受
3. 关键帧 time_sec 远超片段时长，插值永远不到达
4. 污染历史快照

**红队评价**：不会崩溃，但语义错误。对比 addMarkerHandler 有 0..MaxMarkerPositionSec 双向校验。

**修复**：增加常数上限 MaxKeyframeTimeSec=86400。

#### A7 — AI 计划可绕过 fade 范围校验（D8，P2）

**攻击链**：

1. LLM 生成恶意 plan_json（prompt injection 或直接构造），包含 `{"action":"transform","fields":{"fade_out_sec":999999}}`
2. `applyAIPlanHandler` 调用 `applyTransformField`，未校验范围
3. 写入 `clips.fade_out_sec=999999`
4. 导出 `afade=t=out:st=0:d=999999` → 音频完全静音

**红队评价**：plan_json 由 LLM 生成存入 DB，攻击者无法直接控制，属间接攻击路径。但 transformHandler 已有 0~60 校验，applyTransformField 应一致。

**修复**：applyTransformField 增加 fade 范围校验。

### 2.4 狂点攻击面

#### A8 — 批量删除双击（D5，P1）

**攻击链**：

1. 用户狂点"批量删除"按钮
2. 第一次点击：`await batchDeleteClips` 挂起，`selectedClipIds` 未清空
3. 第二次点击：闭包中 `selectedClipIds` 仍有值，发起第二次 API
4. 第一次返回新 clips，第二次可能返回错误或空
5. 第二次 `setClips(res.clips)` 覆盖第一次 → 状态不一致

**红队评价**：对比 ExportPage 有 exportingRef 防双击，handleBatchDelete 遗漏。

**修复**：引入 deletingRef。

### 2.5 版本兼容攻击面

#### A9 — 旧快照恢复清空关键帧（D12，P2）

**攻击链**：

1. DB 中存在升级前（pre-L-20）的 undo/redo 快照（裸 []ClipInput 格式）
2. `unmarshalSnapshot` 回退为 `SnapshotData{Clips: inputs}`，Keyframes=nil
3. 用户 undo 到该快照
4. `restoreProjectTx` 无条件 `DELETE FROM keyframes WHERE ...`（store.go:1392）
5. 遍历 `data.Keyframes`（nil → 0 次迭代）→ 关键帧被清空且不恢复
6. markers 因有 nil 守卫而幸免

**红队评价**：开发者明确为 markers 实现了旧格式兼容，但关键帧未应用相同模式——不对称的版本兼容处理。

**修复**：restoreProjectTx 关键帧 DELETE 前加 `if data.Keyframes != nil` 守卫。

## 3. 红队总结

### 3.1 真实控制失效（本轮修复）

| ID | 攻击面 | 优先级 | 修复 |
|----|--------|--------|------|
| A1/D2 | 跨层协议 | P1 | 移除非色彩关键帧白名单 |
| A3/D1 | 跨层越权 | P1 | relink.Spec 加 Codec + 强制重生成 proxy |
| A5/D10 | 异常输入 | P2 | keyframe value 范围校验 |
| A6/D7 | 异常输入 | P2 | keyframe time_sec 上限 |
| A7/D8 | 异常输入 | P2 | applyTransformField fade 范围 |
| A8/D5 | 狂点 | P1 | handleBatchDelete deletingRef |
| A9/D12 | 版本兼容 | P2 | restoreProjectTx keyframes nil 守卫 |
| A4/D13 | 跨层越权 | P2 | processImport 后删除 uploads 原文件 |

### 3.2 已闭合的对抗假设

- F5 上传归属：pid 来自 URL 路径，无法绕过 ✓
- F2 AI 计划 clip_index 漂移：v3.3 已修复 ✓
- F3 符号链接穿越：EvalSymlinks + resolveExistingPrefix ✓
- F4-conc 并发读改写：editWithHistory 已串行化（v3.2）✓
- F4 codec/bitrate 白名单：v3.1 已实现 ✓
- F14 登录暴力防护：v3.1 已实现 ✓

### 3.3 defer v3.5+

- A2/D14 WS 协议字段对齐（需前后端协同改造）
- D13 uploads 多用户归属校验（短期删除原文件已缓解）
- D15 30s 计时器手势中触发（本轮一并修复，改动小）
- B11 上传/导出中切项目（需 Playwright 集成测试）

## 4. 红队建议

1. **跨层测试覆盖**：本次发现 D2/D12 都是跨层差异（前端测试 vs 后端测试 vs 跨层无测试）。建议建立「跨层契约测试」——前端类型定义与后端 JSON 响应自动比对。
2. **白名单收敛原则**：D2 暴露白名单过度宽松（允许 tx/ty/scale/rotation 但导出不实现）。白名单应与实现一致，未实现的属性不应进白名单。
3. **不对称兼容性审计**：D12 暴露 markers 有 nil 守卫但 keyframes 无。同类操作（恢复子资源）应有对称的兼容性处理。
4. **狂点防护模式**：D5 暴露 handleBatchDelete 缺 deletingRef。所有「await 后才清空 disabled 条件」的 handler 都应有 ref 防双击。
