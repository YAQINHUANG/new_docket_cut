# v4.3 性能深度审查报告

**审查日期**: 2026-07-10
**审查范围**: Go 后端性能 + React 前端渲染 + 媒体导出管线
**审查方法**: 3 个并行子代理（search type）分别覆盖三个维度，人工交叉验证

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 |
|------|----|----|----|----|
| Go 后端 | 0 | 4 | 12 | 16 |
| React 前端 | 0 | 5 | 11 | 16 |
| 媒体管线 | 0 | 6 | 9 | 15 |
| **合计** | **0** | **15** | **32** | **47** |

## R1 修复项（15 项 + 4 项对抗性复审修复）

### 前端渲染（8 项）

**P1**:

- **FE-1** EditorPage `currentIdx` 未 useMemo，播放时每帧 O(N) findIndex → 提升到 useMemo
- **FE-2** EditorPage `refresh()` 三个 API 串行 await → Promise.all 并行（省 200-600ms/次）
- **FE-4** Timeline `handlePointerMove` 每帧 `getBoundingClientRect` 强制回流 → `canvasRectRef` 缓存
- **FE-7** Timeline `handlePointerDown` 3 处重复 `getBoundingClientRect` → 合并为 1 处 + 缓存到 ref

**P2**:

- **FE-3** PreviewPlayer `handleStep` 依赖 `currentSec`，播放时每帧重建 → 改读 `secRef.current`
- **FE-4b** ExportPage 进度条用 `width` 动画触发 layout → `transform: scaleX()` GPU 合成
- **FE-5** Timeline `centerClip` 未 useMemo → 提升（注：滚动场景 centerSec 每帧变，memo 非热点优化）
- **FE-8** Timeline `drawPlan` 中 `findIndex` O(P×N) → `clipIdxMap` useMemo O(1) 查找

### 后端性能（7 项）

**P1**:

- **BE-6** `missingHandler` 串行 `os.Stat` 遍历所有 source → `errgroup.SetLimit(8)` 并行（100 source 从 ~1s 降到 ~125ms）

**P2**:

- **BE-1** `downsampleWaveform` `var out []float32` 未预分配 → `make([]float32, 0, ceil(n/g))`
- **BE-2** `ExportArgsV2` `var fc strings.Builder` 未 Grow → `fc.Grow(len(clips) * 512)`
- **BE-3** sendcmd 文件 `os.WriteFile([]byte(sb.String()))` 12MB 额外拷贝 → `os.OpenFile` + `io.WriteString`
- **BE-4** `ProxyVariantArgs`/`StripArgs` 无 `-loglevel error` → 添加，减少 CombinedOutput 内存
- **BE-5** 导出无 `-movflags +faststart` → 添加，Web 播放无需全量下载
- **BE-7** `ActionSummary` 执行 COUNT + GROUP BY 两次查询 → 合并为单次查询 + Go 累加

### 对抗性复审修复（4 项）

- **BE-3R** `os.Create` 权限 0666（umask=000 时不安全）→ `os.OpenFile(..., 0o644)` + Close 错误检查
- **BE-6R** 并行 os.Stat 导致 `missing` 数组顺序非确定 → map 收集后按 `srcs` 原顺序输出
- **FE-7R** `canvasRectRef` stale rect 风险 → `handlePointerUp` 时清除 ref
- **FE-5R** centerClip useMemo 注释误导（暗示滚动场景优化）→ 修正为"静止状态下避免重渲染重复计算"

## 已知债务（未修复，记录跟踪）

### 后端（10 项）

1. **P1** `editWithHistory`/`appendClip` WithLock 内 4 步 DB IO，锁持有过长 → 需乐观锁重构
2. **P1** `DeleteProject` 事务内 10 个 DELETE → 需 FK CASCADE schema 迁移
3. **P2** `ReplaceClipsTx` 循环内逐条 DELETE keyframes+clips → 需批量 DELETE
4. **P2** `CopyKeyframes`/`TransferKeyframesTx` 循环内逐条 INSERT/DELETE → 需多值 INSERT
5. **P2** `cleanupSourceFiles` 5 次全表扫描 → 需合并查询
6. **P2** `AnalyzeActionPatterns` 缓存命中深拷贝 5 个 map → 需不可变视图或 sync.Pool
7. **P2** processImport/export goroutine 无 server context → 需 server-level context 派生
8. **P2** `UpdateStrategyWeights` 锁内 JSON unmarshal → 需移出锁外
9. **P2** `ListProjects` 无 LIMIT 分页 → 需分页支持
10. **P2** `restoreProjectTx` 子查询 DELETE 重复扫描 clips → 需合并

### 前端（6 项）

1. **P1** EditorPage transform 变化每帧 `setClips(prev => prev.map(...))` → 需延迟同步
2. **P1** SourceLibrary/SourceBrowser 大列表无虚拟滚动 → 需 react-window
3. **P2** Timeline `imgCache`/`waveformCache` 无 LRU 上限 → 需容量限制
4. **P2** EditorPage 调色/音量滑块每帧 `setClips` → 同 transform 延迟同步
5. **P2** SourceBrowser `metaCache` 无上限且 spread 拷贝 → 需 Map + LRU
6. **P2** Timeline `ResizeObserver` `setW` 未防抖 → 需移入 200ms 防抖

### 媒体管线（8 项）

1. **P1** 导出无 `-ss` 快速 seek，长片段从第 0 帧解码 → 需 `-ss` before `-i` + `-copyts`
2. **P1** 导出/代理无 `-preset`/`-threads` → 需编码器最优配置
3. **P1** `processImport` 串行 proxy720→proxy480→strips→waveform → 需并行化
4. **P1** 导入队列仅 2 worker → 需提升到 4-6 或配置项
5. **P1** 导出时重新 probe 仅为 hasAudio → 需 DB 增加 `has_audio` 字段
6. **P1** `ExtractWaveform` PCM 全量读入内存（1h≈115MB）→ 需流式读取
7. **P2** proxy480 重新从源解码 → 可从 proxy720 转码
8. **P2** 导出无 `.tmp` + rename 原子写入 → 需临时文件模式

## 变更文件（8 个）

| 文件 | 变更 |
|------|------|
| web/src/EditorPage.tsx | +FE-1 currentIdx useMemo +FE-2 refresh Promise.all |
| web/src/PreviewPlayer.tsx | +FE-3 handleStep secRef |
| web/src/Timeline.tsx | +FE-5 centerClip useMemo +FE-6 clipIdxMap +FE-7 canvasRectRef +FE-8 drawPlan |
| web/src/ExportPage.tsx | +FE-4b scaleX 进度条 |
| internal/media/waveform.go | +BE-1 downsample 预分配 |
| internal/media/export.go | +BE-2 fc.Grow +BE-3 WriteString +BE-5 +faststart |
| internal/media/ffmpeg.go | +BE-4 -loglevel error |
| internal/api/api.go | +BE-6 missingHandler 并行 os.Stat |
| internal/store/store.go | +BE-7 ActionSummary 合并查询 |

## 验证

- `go build ./...` 编译通过
- `go test ./... -count=1 -short` 全绿（13 包 ok）
- `npx tsc -b` 零错误
- `npx vitest run` 677 测试全绿（34 个测试文件）
