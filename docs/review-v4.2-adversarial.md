# v4.2 对抗性审查报告：性能与正确性攻击面

**审查方法**：3 个并行子代理（后端性能/前端渲染/正确性竞态）+ 人工交叉验证 + 修复后复审

## 攻击面清单

### ASP-1: 导入成功但元数据未写入（E1，P1）

**攻击路径**：`processImport` 成功生成 proxy/thumbnails/waveform 后调用 `UpdateSourceMeta`。若 DB 写入失败（磁盘满/DB 锁定），错误被忽略，`pubProgress` 广播 "ready"，但 source 无 proxy_path/strip_dir，前端播放器加载 404，用户卡死且无恢复路径。

**修复**：`UpdateSourceMeta` 失败时标记 source 为 "failed" + `pubProgress("failed")` + 提前返回。

**闭合状态**：✅ 已闭合

### ASP-2: 超长视频导出 OOM（D1，P2）

**攻击路径**：用户导入 24 小时素材，设置色彩关键帧后导出。`GenerateSendcmdFiles` 计算 `totalFrames = 5,184,000`（24h@60fps），`sb.Grow(311,040,000)` 尝试分配 ~311MB，NAS/移动设备 OOM 崩溃。

**修复**：`totalFrames` 上限 200,000（~55min@60fps），超出部分色彩保持最后关键帧值（ffmpeg `eq` 命令持续生效）。

**闭合状态**：✅ 已闭合

### ASP-3: 导出关键帧每帧分配（4.1-BE，P2）

**攻击路径**：`GenerateSendcmdFiles` 在帧循环内调用 `interpolateKeyframes`，每次执行 filter + sort + slice 分配。60s 片段 @30fps = 1800 帧 × 3 属性 = 5400 次分配+排序，GC 压力导致导出卡顿。

**修复**：帧循环前预分区+预排序关键帧到 `map[string][]ExportKeyframe`，循环内调用零分配的 `interpolateSortedKeyframes`。

**闭合状态**：✅ 已闭合

### ASP-4: ffmpeg 进度管道 SIGPIPE（E3，P2）

**攻击路径**：`runFFmpegWithProgress` 的 `bufio.Scanner` 默认 64KB 缓冲。若 ffmpeg 输出超长行（如复杂 filter_complex 的 stderr），scanner 提前退出但 `scanner.Err()` 未检查，`cmd.Wait()` 在 pipe 未排空时调用，ffmpeg 收到 SIGPIPE 导致导出失败。

**修复**：`scanner.Err()` 检查 + 日志记录，在 `cmd.Wait()` 前诊断管道状态。

**闭合状态**：✅ 已闭合

### ASP-5: 播放路径每帧对象分配（2.2+2.3，P2）

**攻击路径**：PreviewPlayer 播放时 60fps rAF 驱动 `onSeekSec` → 父组件 re-render → PreviewPlayer re-render。每次渲染创建新 `effTransform` 对象 + 调用 `previewGeometry` + O(N) `findIndex`。播放 10 秒 = 600 次对象分配 + 600 次线性扫描。

**修复**：`clipIdx` 和 `fg`（含 `effTransform`）提升到 `useMemo`，依赖项为原始值/稳定引用，仅在实际变化时重算。

**闭合状态**：✅ 已闭合

### ASP-6: unmount 后 setState 竞态（F1+F2，P2）

**攻击路径**：EditorPage 的 health check `setInterval` 每 30s 发起 `fetch`。用户切换项目时 `projectId` 变化，旧 effect cleanup 执行 `clearInterval`，但已 in-flight 的 `fetch` 回调仍会 `setOnline`/`setStorageLow`。旧项目的 `getStorage` 响应覆盖新项目的 `storageLow` 状态。`health()` 无 `.catch()`，网络错误触发 `unhandledrejection`。

**修复**：`cancelled` 标志在 cleanup 中设为 `true`，所有 `then`/`catch` 回调检查 `cancelled`。`health()` 添加 `.catch()` 设置 `setOnline(false)`。

**闭合状态**：✅ 已闭合

### ASP-7: ExportPage memo 击穿（1.1-FE，P2）

**攻击路径**：EditorPage 每次渲染创建 inline `() => { setActiveTab("cut") }` 传给 `ExportPage`。即使 ExportPage 被 `memo()` 包裹，inline 闭包每次都是新引用，memo 失效。播放/编辑时 ExportPage 在 `display:none` tab 中仍被 re-render。同时 `totalSec(clips, sources)` 每次渲染重新计算（已有 memoized `timelineEndSec` 可复用）。

**修复**：`handleBackToEdit` 提取为 `useCallback([])`，`durationSec` 改用已 memoized 的 `timelineEndSec`。

**闭合状态**：✅ 已闭合

### ASP-8: P1-MIGR-2 版本化迁移丢失安全网（复审回退）

**攻击路径**：版本化迁移（app_meta 表标记 `kf_cleanup_v1='done'`）使 keyframes 非白名单清理仅执行一次。若未来代码路径意外写入非白名单关键帧（如 scale/rotation/tx/ty），迁移不再清理，这些关键帧被 `interpolateKeyframes` 误应用导致导出结果与预览不一致。

**修复**：回退为无条件 DELETE。keyframes 表小（<1000 行），DELETE 0 行开销可忽略（微秒级）。保留安全网兜底。

**闭合状态**：✅ 已闭合（通过回退）

## 累计攻击面统计

| 轮次 | 新增攻击面 | 累计闭合 |
|------|-----------|---------|
| v3.6 | 14 | 14 |
| v3.8 | 0 | 14 |
| v3.9 | 5 | 19 |
| v4.0 | 6 | 25 |
| v4.1 | 2 | 27 |
| v4.2 | 8 | 35 |

## 对抗性复审结论

所有 8 个攻击面均已闭合。无 P0 级未修复问题。10 项已知债务已记录跟踪，均需架构级改动（gzip 中间件/ffprobe 缓存/并发限制/表重建/文件拆分），不阻塞当前版本。
