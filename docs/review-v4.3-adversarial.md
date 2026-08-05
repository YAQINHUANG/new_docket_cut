# v4.3 对抗性审查报告：性能优化引入的攻击面

**审查方法**：对 R1 修复项（15 项）逐项进行红队复审，聚焦性能优化引入的正确性、安全、并发回归风险

## 攻击面清单

### ASP-1: sendcmd 文件权限过宽（BE-3R，P2）

**攻击路径**：BE-3 将 sendcmd 文件写入从 `os.WriteFile` 改为 `os.Create` + `io.WriteString` 以避免 12MB 额外拷贝。但 `os.Create` 内部使用权限 0666，在容器环境（umask=000，如某些 NAS 飞牛 OS 容器配置）下会创建 world-writable 文件。同一容器内其他非特权进程可篡改 sendcmd 命令文件，注入恶意 ffmpeg 滤镜命令（如读取任意文件通过 filter_complex 泄露到输出视频）。

**修复**：改用 `os.OpenFile(fpath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)`，显式指定 0o644 权限（owner rw / group r / other r），并补充 `f.Close()` 错误检查（磁盘满/NFS 写入延迟时 Close 可能失败）。

**闭合状态**：✅ 已闭合

### ASP-2: 并行 os.Stat 破坏 API 响应顺序确定性（BE-6R，P2）

**攻击路径**：BE-6 将 `missingHandler` 的串行 `os.Stat` 改为 `errgroup.SetLimit(8)` 并行执行以降低延迟。但 goroutine 调度顺序非确定，`missing` 数组的拼接顺序取决于哪个 goroutine 先完成。同一输入多次请求可能返回不同顺序的 missing source 列表，破坏前端假设（如依赖顺序的 diff 渲染），也违反 REST API 的幂等性语义。

**修复**：用 `map[int64]store.Source` 按 source ID 收集结果，g.Wait() 后按 `srcs` 原顺序遍历输出 `missing` 和 `missingIDs`，保持 API 响应顺序确定性。

**闭合状态**：✅ 已闭合

### ASP-3: 缓存 rect 跨手势 stale 风险（FE-7R，P2）

**攻击路径**：FE-7 在 `handlePointerDown` 中将 `getBoundingClientRect()` 结果缓存到 `canvasRectRef`，`handlePointerMove` 复用以消除每帧强制回流。但若单次手势跨多个 pointer 序列（如某些 WebView 的 touch→mouse 事件转换），或手势期间布局位移（手机地址栏显示/隐藏导致视口高度变化），缓存的 rect 与实际位置不符，导致拖拽位置计算错误，片段被拖到错误位置。

**修复**：`handlePointerUp` 中清除 `canvasRectRef.current = null`，确保下次手势重新获取 rect。pointerdown 时总是重新缓存，保证手势内一致性。

**闭合状态**：✅ 已闭合

### ASP-4: centerClip useMemo 注释误导（FE-5R，P2 文档）

**攻击路径**：FE-5 将 `centerClip` 提升到 useMemo，注释声称"滚动/拖拽时每帧不再重复"。但 `centerSec = scrollSec + centerX / pxPerSecond`，滚动时 `scrollSec` 每帧变化，`centerSec` 每帧变化，useMemo 在滚动场景下仍每帧重算，无性能收益。误导性注释会让后续维护者误以为滚动路径已优化，不再寻找真正的滚动优化方案。

**修复**：注释修正为"静止状态下重渲染时避免重复 O(N) clipAtSec"，明确标注滚动场景下 memo 非热点优化。

**闭合状态**：✅ 已闭合

## 累计攻击面统计

| 轮次 | 新增攻击面 | 累计闭合 |
|------|-----------|---------|
| v3.6 | 14 | 14 |
| v3.8 | 0 | 14 |
| v3.9 | 5 | 19 |
| v4.0 | 6 | 25 |
| v4.1 | 2 | 27 |
| v4.2 | 8 | 35 |
| v4.3 | 4 | 39 |

## 对抗性复审结论

所有 4 个性能优化引入的攻击面均已闭合。核心风险点：

1. **权限收敛**：性能优化改用底层 API 时需重新审视权限默认值（os.Create 的 0666 vs os.WriteFile 的 0o644）
2. **顺序保证**：并行化改造必须保留原串行逻辑的顺序语义（用 map 收集 + 原顺序遍历）
3. **缓存生命周期**：跨事件缓存需明确清除时机（pointerup 清除 pointerdown 缓存）
4. **注释准确性**：useMemo 的收益范围必须精确描述，避免误导后续优化决策

无 P0/P1 级未修复问题。24 项已知债务已记录跟踪，均需架构级改动，不阻塞当前版本。
