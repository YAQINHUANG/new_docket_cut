# 项目：手机端远程视频编辑器 new_docket_cut

> 本文件为项目级 Claude 指令与状态文档（之前 bug 列表存于 Claude Code 注入记忆、非仓库文件，现固化为版本化文档）。

**修订历史:**
- V1 (2026-06-04): 初始版本。固化项目上下文；将原「已知待修复 bug」清单中的 Bug 1/2/4/5/6/7 标记为已修复（Bug 3 判定为非代码缺陷），新增审核补修的 Bug 8（MoveGroup 拆散相邻组）、Bug 9（InsertAfter 破坏组连续性）；记录 4K 改为按比例计算、帧↔秒换算改用源真实 fps；附本轮 code-review 审核发现的待处理项。
- V2 (2026-06-04): 时间线坐标系由「帧」改为「秒」（分支 feature/timeline-time-based）：各片段宽度按时长、刻度尺显示时间、播放头显示当前片段真实帧，解决混合 fps 宽度失真；移除已替换的帧基准纯函数。
- V3 (2026-06-24): 审核修复第一阶段：/files/ 鉴权+路径穿越、SQLite WAL、会话锁 TTL+close 端点、WS 连接泄漏、导出 panic 恢复、BindJSON 错误检查、PushHistory 事务化、DeleteProject 级联删除、OfflineBanner useEffect、PreviewPlayer ResizeObserver、EditorPage 卸载 flush、ParamPanel 输入可编辑、api.ts 空响应容错+WS 重连、ExportPage 轮询超时、优雅关闭。更新路线图和需求文档状态。
- V4 (2026-06-24): 审核修复第二阶段：AppendClip sort_order 事务化、MaxGroupID 竞态修复、导出重试独立 context 超时、Cookie SameSite=Lax、pasteHandler InFrame 校验、frameHandler 错误检查、replaceHandler 帧范围校验、undo/redo 返回 can_undo/can_redo、activeGroupId 重置、Clip 类型扩展 transform 字段、SourceBrowser showInfo 竞态修复。
- V5 (2026-06-24): 审核修复第三阶段(TDD)：diskstat 除零防护、QuickHash Read 错误检查、config 必填字段校验、FramesToSeconds fps=0 防护、export handler 错误检查、aspectHandler ratio 格式校验、ProjectsPage/LoginPage/ExportedList 错误处理+Enter 提交、exportDims 取偶修复、aspect.split NaN 容错、StatusToasts onRetry 启用、删除 timelineGesture 死代码、PreviewPlayer 高速档 interval 限制。

## 概述
Go (Gin) + React (Vite/TS) 视频编辑器，SQLite 存储，FFmpeg 媒体处理，Docker 部署。
用户通过 NAS（飞牛 OS）运行，当前在 Windows Docker 调试，通过 Tailscale 从手机端浏览器访问。

## 启动方式
```bash
cd e:\Qin\ai\new_docket_cut
# 重建并后台运行（Windows 用 local override 去掉 /dev/dri）
docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build
# 访问 http://localhost:8080 登录 admin/admin
# 手机访问 http://192.168.192.24:8080 或 http://100.126.76.54:8080
```

## 测试命令
```bash
go test ./... -short            # Go 全量测试
cd web && npx vitest run        # 前端测试（务必在 web/ 目录运行，否则用默认 node 环境会报 document is not defined）
cd web && npx tsc -b            # TypeScript 类型检查
cd web && npm run build         # 生产构建
```
> 注意：`go test` 会把 shell 工作目录切到仓库根；之后跑前端测试务必先 `cd web`。

## 已完成功能
项目 CRUD、素材导入（QuickHash 去重、FFprobe 探测）、720p/480p 代理生成、strip 缩略图（tile 10x10）。
时间线编辑：段 split/trim/delete/reorder/merge/duplicate + undo/redo（≥50 步快照栈）。
Canvas 时间线渲染（固定中线播放头、交替色块、自适应刻度尺）、单指拖动滚动 + 双指捏合缩放。
Clip 变换（tx/ty/scale/rotation/fit_mode/flip_h/flip_v）入库 + 预览 CSS transform。
ParamPanel + PreviewPlayer（代理视频预览 + playInline + seek + 手势 + 0.5/1/2/4x 调速）。
导出：从源裁剪 + 应用变换 + 音频拼接 + 重试 + 参数配置 + exports 记录管理。
持久视频分组（group_id + 7 个纯函数 + API + 前后端）：新建/加入/移出/删除/复制/整组移动/解散；已分组时禁用单片段结构操作。
分辨率档位 480p/720p/1080p/2k/4K，**按输出比例计算具体宽高**；粘贴属性剪贴板；素材库显示分辨率/帧数。

## 组件位置
- Go 后端：`internal/api/api.go`（路由+handlers）、`internal/store/store.go`（DB CRUD）、`internal/timeline/ops.go`（段编辑纯函数）、`internal/timeline/group.go`（分组纯函数）、`internal/timeline/frame.go`（帧↔秒换算）、`internal/media/export.go`（导出 filter_complex）、`internal/media/probe.go`（FFprobe）
- 前端：`web/src/EditorPage.tsx`（主编排）、`web/src/PreviewPlayer.tsx`（预览+手势+调速）、`web/src/Timeline.tsx`（canvas 时间线）、`web/src/ExportPage.tsx`（导出参数）、`web/src/exportDims.ts`（分辨率档位→宽高，与后端一致）、`web/src/GroupToolbar.tsx`、`web/src/ParamPanel.tsx`、`web/src/SourceLibrary.tsx`、`web/src/timelineMath.ts`、`web/src/api.ts`

## Bug 修复记录（原「已知待修复」清单）
- **Bug 1 ✅** 调速播放帧推进间隔不随 speed 变化 → `PreviewPlayer` 播放循环 useEffect 依赖加入 `speed`、直接用 `speed` 计算间隔。
- **Bug 2 ✅** 移动片段后播放头用陈旧 clips 计算 → `handleMove` 改用 `moveClipDir` 返回的新顺序 + 纯函数 `scrollFrameForOffset` 还原片段内相对位置。
- **Bug 3 ⏹️ 非代码缺陷** 导出 vcodec 为空 → `main.go` 注入 `media.VideoCodec`，`api.go` 空值回退 config，逻辑正确。仅需真机验证。
- **Bug 4 ✅** 粘贴属性不立即落库 → 粘贴时立即 `apiSetTransform` 持久化，不再仅依赖 800ms 防抖。
- **Bug 5 ✅** 导入 out_frame 用硬编码 fps 估算有误 → 前端传 `out_frame:0`，后端按源真实 fps 计算全时长。
- **Bug 6 ✅** 右移片段插入视频组内部 → 新增组感知纯函数 `MoveClipDir` + `move-dir` 端点，单片段移动整体跨越相邻组。
- **Bug 7 ✅** 导出分辨率需显示具体宽高 → 新增 `exportDims.ts`，按输出比例展示「档位 (宽×高)」，随比例变化。
- **Bug 8 ✅（审核补修）** `MoveGroup` 整组移动经过另一相邻组时拆散对方组 → 改为整体跨越邻块。
- **Bug 9 ✅（审核补修）** `InsertAfter` 在组内片段后插入会破坏组连续性 → 改为插到整组块之后。

## 规格变更
- **4K 不再固定 4096×2160**：按输出比例计算（16:9→3840×2160，9:16→2160×3840），前后端 `outputDims` 一致。
- **帧↔秒换算改用源真实 fps**：新增 `effectiveFPS(srcFps, fallback)`（源 fps 四舍五入取整，无效回退默认）。`appendClip`/`pasteHandler`/`export` 及前端时间线/预览/导出帧率默认均改用源真实 fps，不再写死 30。

## 已知限制与待办（本轮 code-review 审核发现）
- **[中] 历史片段 fps 重解释**：本次 fps 改动前创建的片段 in/out_frame 是按 30fps 存的；现导出会用源真实 fps 还原为秒。若源非 ~30fps（如 60fps），既有片段会按错误时长导出/显示（300 帧被当作 60fps→5s）。**对策**：非 30fps 源的既有片段需重新添加，或写一次性迁移脚本按比例换算 frame。30fps 源不受影响。
- **[低] 导出帧率孤值**：手动选了某源专属 fps（如 50）后切到不同 fps 的片段，`fps` 可能不在下拉选项内，下拉显示空（导出仍按 state 值发送）。对策：把当前 `fps` 并入 `fpsOptions`。
- **[低] 粘贴属性双重历史**：粘贴立即保存 + 800ms 防抖再保存同值 → 一次粘贴可能产生两条 undo 记录。代码中已设 `pendingRef.current = null` 尝试避免，但 `setTransformState` 触发重渲染后防抖 effect 可能重新设置 pendingRef。
- **[已修复] 0 时长源 → 0 长片段**：`appendClip` 已校验 `DurationSec <= 0` 拒绝插入；`pasteHandler` 已添加 `InFrame >= 0` 校验和 `outFrame <= InFrame` 检查。
- **[已修复] 审核发现的高危/中危问题**：两阶段审核修复已覆盖全部 7 项高危和主要中危问题（安全鉴权、并发竞态、资源泄漏、错误处理、类型安全等），详见 V3/V4 修订记录。
- **[清理] 死代码**：`moveClip`/`/move` 端点/`moveHandler` 已移除；`internal/timeline/ops.go` 的 `Reorder` 函数仍无调用方，可移除。
- **[已解决] 混合 fps 时间线宽度**：时间线已改为按「秒」排布（分支 feature/timeline-time-based）：`timelineMath` 提供 `clipDurSec/clipStartsSec/clipAtSec/...`，`Timeline`/`EditorPage`/`PreviewPlayer` 用 `pxPerSecond/scrollSec/centerSec`，各片段宽度与时长成正比、刻度尺显示时间、播放头读数显示当前片段真实帧。

## 验证方式
- 真机目视：手机浏览器访问上述地址，admin/admin 登录。
- 后端日志：`docker logs -f new_docket_cut-app-1` 查看导出失败原因。
- API 冒烟：登录后对项目做 新建分组→加入→复制→移动→删除→撤销→重做。

## 注意事项
- Windows Git 有 CRLF 警告（LF will be replaced by CRLF），可忽略。
- 所有导入素材源路径在容器内是 `/app/media/xxx`；本地调试确保 `./media` 目录有测试视频。
- 不用 `/dev/dri`（Windows 无 QSV），`config.yaml` 配 `vcodec: libx264`。
- 前端构建产物在 `web/dist/`，Dockerfile 自动 `npm ci + npm run build`。
- 代码注释用中文；代码字符串/用户可见文案用英文；标识符用英文；commit message 用中文；文件 UTF-8（无 BOM）。
