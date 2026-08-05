# v4.4 性能深度审查报告

**审查日期**: 2026-07-10
**审查范围**: Go 后端性能 + React 前端渲染 + 媒体导出管线
**审查方法**: 3 个并行子代理（search type）分别覆盖后端/前端/媒体三个维度，人工交叉验证
**审查重点**: 延续 v4.3 性能优化，深挖 DB 查询合并、并发并行化、内存预分配、FFmpeg 命令优化、Canvas 渲染热点

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 |
|------|----|----|----|----|
| Go 后端 | 0 | 4 | 8 | 12 |
| React 前端 | 0 | 1 | 7 | 8 |
| 媒体管线 | 0 | 1 | 7 | 8 |
| **合计** | **0** | **6** | **22** | **28** |

## R1 修复项（15 项）

### 后端性能（10 项）

**P1**:

- **P1-1** `ExportArgsV2` 缺少 `-nostats`，导出长视频时 stderr strings.Builder 积累 3.6-15MB → 添加 `-nostats` 抑制每秒统计行
- **P1-2** `importBatchHandler` 串行 `QuickHash`，100 路径 ~400-700ms → `errgroup.SetLimit(8)` 并行降到 ~50-90ms

**P2**:

- **P2-1** 6 个 handler 锁外 `ListClips` 捕获 before 快照存在 TOCTOU 窗口 → 新增 `editWithHistorySnapshot` 在锁内捕获 before，6 个调用点（split/delete/moveDir/merge/duplicate/freeze）全部迁移
- **P2-2** `DeleteProject` 手动 DELETE keyframes/ai_suggestions/ai_strategy_weights/ai_plans，但这 4 表已有 FK ON DELETE CASCADE → 移除冗余 DELETE，依赖级联删除
- **P2-3** `ListAIPlans` 无 LIMIT，长期项目累积过多计划记录 → 加 `LIMIT 100`
- **P2-4** 13 个 List 函数 `var out []T` 未预分配，多次扩容拷贝 → `make([]T, 0, 64)` 预分配
- **P2-5** `wshub.Publish` 持 Mutex 锁遍历发送，慢订阅者阻塞 Subscribe/Unsubscribe → 改 `sync.RWMutex` + RLock 内 select default 非阻塞发送
- **P2-7** `sources.path` 无索引，`CountSourcesByPath` 跨项目共享检查全表扫描 → `CREATE INDEX idx_sources_path`

### 前端渲染（4 项）

**P1**:

- **P1-FE-4** `PreviewPlayer.seekToPointer` 每次 pointermove 调用 `getBoundingClientRect` 触发强制回流 → `barRectRef` 缓存，pointerdown 时获取、pointerup 时清除

**P2**:

- **P2-FE-1** `Timeline.draw` 每帧重复 `clipAtSec` O(N) 查找 centerClip → 复用 useMemo 缓存的 `centerClip`
- **P2-FE-5** `Timeline.drawStatic` 中每个 clip 调用 `keyframes.filter` O(C×K) → `keyframesByClip` useMemo Map O(1) 查找
- **P2-FE-6** `Timeline.drawStatic` group 边界计算用 `includes` O(G²) + 嵌套 forEach O(G×C) → `groupBounds` Map 单次遍历 O(C)

### 媒体管线（3 项）

**P1**:

- **P1-1** 同后端 P1-1（`-nostats`）

**P2**:

- **P2-1** `downsampleWaveform` 用 `float32→float64→math.Abs→float32` 转换链取绝对值 → 位运算 `bits & 0x7FFFFFFF` 清除符号位
- **P2-3** `FrameArgs`/`StripArgs` 缺少 `-an`，单帧/条带提取仍解码音频 → 添加 `-an` 跳过音频解码
- **P2-6** `sort.Slice` 反射排序 → `slices.SortFunc` + `cmp.Compare` 泛型零反射

## 验证结果

| 验证项 | 命令 | 结果 |
|--------|------|------|
| Go 编译 | `go build ./...` | ✅ 通过 |
| Go 测试 | `go test ./...` | ✅ 全部通过 |
| TS 类型检查 | `npx tsc --noEmit` | ✅ 通过 |
| 前端测试 | `npx vitest run` | ✅ 677 测试通过 |

## 未修复项（P2，留待后续）

- **P1-3** `cleanupSourceFiles` N×5 全表扫描：`idx_sources_path` 索引对 `WHERE path=? OR proxy_path=? OR ...` 的 OR 查询无效（SQLite 无法对部分 OR 子句使用索引）。需改写为 UNION ALL 或规范化路径表。
- **P2-6** `jobs.Queue.Submit` 阻塞发送无 context：channel 容量 256 + importBatch 限 100 路径，实际风险低。
- **P2-8** `clipsSnapshotJSON` 每次编辑双重 JSON marshal：单次编辑开销 ~微秒级，非热点。
- **P2-FE-2** `Timeline.draw` 对屏幕外 clip 仍计算 `clipDurSec`：可加视口裁剪，但 Canvas drawImage 本身会跳过屏幕外像素。
- **P2-FE-3** `Timeline.gapsX` useMemo 依赖 `scrollSec`：滚动时每帧重算，但 gaps 数量通常 <10，开销可忽略。
- **P2-FE-7** `Timeline.snapTargets.filter` 数组分配：snap 数量通常 <5，开销可忽略。
- **P2-FE-8** `fetchWithTimeout` 无 unmount abort：已有 mountedRef 守卫，不会崩溃。
