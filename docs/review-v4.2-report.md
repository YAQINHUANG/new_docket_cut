# v4.2 审查报告：第 6 轮性能深度对抗性审查

**修订历史:**
- V1 (2026-07-10): 初始版本。v4.2 第 6 轮审查，聚焦性能热点（数据库/内存/渲染/并发）。
- V2 (2026-07-10): 扩展深度审查。3 个并行子代理（后端性能/前端渲染/正确性竞态）+ 人工交叉验证。新增 7 项修复。

## 审查范围

- **代码基线**：v4.1 收敛后
- **审查维度**：后端性能热点、前端渲染性能、数据库 schema 与索引、正确性/竞态/错误处理
- **审查方法**：3 个并行子代理（后端性能/前端渲染/正确性竞态）+ 人工交叉验证

## R1 审查结果

### 后端性能（0 P0 / 4 P1 / 3 P2 可修复）

| 编号 | 级别 | 位置 | 问题 | 修复方案 | 状态 |
|------|------|------|------|---------|------|
| P1-INDEX-1 | P1 | store.go:629 | `RefCount` 查询 `WHERE source_id=?` 无索引，全表扫描 clips | 添加 `idx_clips_source` 索引 | ✅ 已修复 |
| P1-HTTP-1 | P1 | api.go:141-147 | 无 gzip 压缩中间件，JSON 响应未压缩传输 | 添加 gzip 中间件 | 已知债务 |
| P1-IO-3 | P1 | probe.go:36-43 | ffprobe 无跨请求缓存，同一文件重复探测 | 优先从 DB 读取 source 元数据 | 已知债务 |
| P1-DB-3 | P1 | api.go:2351-2372 | `missingHandler` N+1 写入，逐条 `MarkSourceMissing` | 批量 `UPDATE ... WHERE id IN (...)` | ✅ 已修复 |
| P1-CONC-3 | P1 | api.go:2173 | `updateWeightsForAction` goroutine 无并发限制 | 用 channel + 单消费者替代 | 已知债务 |
| P2-MEM-3 | P2 | export.go:377 | `strings.Builder` 未预分配 | 添加 `sb.Grow()` | ✅ 已修复 |
| P2-IO-4 | P2 | api.go:1662-1684 | `file_frames/` 目录无清理机制 | 已知债务 | 已知债务 |

### 前端渲染（0 P0 / 3 P1 / 3 P2 可修复）

| 编号 | 级别 | 位置 | 问题 | 修复方案 | 状态 |
|------|------|------|------|---------|------|
| P1-FE-1 | P1 | PreviewPlayer.tsx:119-166 | 播放路径 7 个 `interpolateKeyframes` 每帧 filter+sort+分配 | 预排序 keyframeMap + useMemo | ✅ 已修复 |
| P1-FE-3 | P1 | PreviewPlayer.tsx:451 | `onPointerMove` 中 `getBoundingClientRect` 强制回流 | 在 `onPointerDown` 中缓存尺寸到 ref | ✅ 已修复 |
| P1-FE-2 | P1 | SourcePreviewModal.tsx:222 | `onTimeUpdate` 高频 setState 无节流 | rAF 合并 | 已知债务 |
| P2-FE-3 | P2 | ParamPanel.tsx:150-165 | `colorConfigs` 静态数组每次渲染重建 | 提升到模块级常量 | ✅ 已修复 |
| P2-FE-1 | P2 | Timeline.tsx:725,841,921 | pointer handler 未用 useCallback | 已知债务 | 已知债务 |
| P2-FE-6 | P2 | EditorPage.tsx:1060,1073 | 标记点 CRUD 后全量刷新 | 已知债务 | 已知债务 |

### 数据库 Schema（0 P0 / 2 P1 / 1 P2 可修复）

| 编号 | 级别 | 位置 | 问题 | 修复方案 | 状态 |
|------|------|------|------|---------|------|
| P1-SCHEMA-2 | P1 | store.go:211 | snaps 表无 PK/UNIQUE 约束 | 已知债务（需重建表） | 已知债务 |
| P1-MIGR-2 | P1 | store.go:322 | keyframes 清理 DELETE 每次启动执行 | 用版本号标记跳过 | ❌ 复审回退 |
| P2-INDEX-1 | P2 | store.go:315 | ListSources ORDER BY id 无排序索引 | 已知债务（数据量小） | 已知债务 |

> **P1-MIGR-2 复审回退原因**：版本化迁移会丢失"每次启动清理非白名单关键帧"的安全网。keyframes 表数据量小（通常 <1000 行），DELETE 影响 0 行时开销可忽略（微秒级）。版本化引入的 app_meta 表 + 条件逻辑增加了复杂度，却换不来有意义的性能提升。遵循 code-review-and-quality "避免过度工程化"原则，保留无条件 DELETE。

## 扩展深度审查（3 个并行子代理）

### 后端正确性（1 P1 + 4 P2 可修复）

| 编号 | 级别 | 位置 | 问题 | 修复方案 | 状态 |
|------|------|------|------|---------|------|
| E1 | P1 | api.go:802 | `UpdateSourceMeta` 错误被忽略，source 标记 "ready" 但无 proxy/缩略图，用户卡死 | 失败时标记 failed + pubProgress "failed" | ✅ 已修复 |
| E3 | P2 | api.go:1462-1465 | `scanner.Err()` 未检查，bufio.ErrTooLong 时 pipe 未排空 → ffmpeg SIGPIPE | 添加 scanner.Err() 日志 | ✅ 已修复 |
| D1 | P2 | export.go:373-379 | `totalFrames` 无上限，24h@60fps 视频导致 `sb.Grow(311MB)` OOM | 上限 200000 帧（~55min@60fps） | ✅ 已修复 |
| 4.1-BE | P2 | export.go:292-339 | `interpolateKeyframes` 每帧 filter+sort+分配，3 属性 × N 帧 = 3N 次分配 | 预分区+预排序+`interpolateSortedKeyframes` | ✅ 已修复 |
| 1.1-FE | P2 | EditorPage.tsx:1872 | ExportPage `onBackToEdit` inline 闭包击穿 memo + `totalSec()` 重复计算 | useCallback + 复用 `timelineEndSec` | ✅ 已修复 |

### 前端性能（3 P2 可修复）

| 编号 | 级别 | 位置 | 问题 | 修复方案 | 状态 |
|------|------|------|------|---------|------|
| 2.2 | P2 | PreviewPlayer.tsx:167-177 | `effTransform` 对象 + `previewGeometry` 每帧重建（60fps rAF） | useMemo 包裹 | ✅ 已修复 |
| 2.3 | P2 | PreviewPlayer.tsx:138 | `clipIdx` O(N) findIndex 每帧执行 | useMemo | ✅ 已修复 |
| F1+F2 | P2 | EditorPage.tsx:88-107,199-203 | health check / getProject `fetch().then()` 无 mount guard，unmount 后 setState | cancelled 标志 | ✅ 已修复 |

## 统计

| 维度 | 可修复 | 已知债务 | 合计 |
|------|--------|---------|------|
| 后端性能（R1） | 3 | 4 | 7 |
| 前端渲染（R1） | 3 | 3 | 6 |
| 数据库（R1） | 0 | 3 | 3 |
| 后端正确性（扩展） | 4 | 0 | 4 |
| 前端性能（扩展） | 3 | 0 | 3 |
| **合计** | **13** | **10** | **23** |

## 本轮修复清单（13 项已修复 + 1 项复审回退）

### R1 修复（7 项，含 1 项回退）

1. ✅ **P1-INDEX-1**: `idx_clips_source` 索引（1 行，最高 ROI）
2. ✅ **P1-DB-3**: `MarkSourcesMissingBatch` 批量 UPDATE
3. ✅ **P2-MEM-3**: `strings.Builder` 预分配 `sb.Grow()`
4. ✅ **P1-FE-1**: PreviewPlayer keyframeMap 预排序 + 7 个 useMemo
5. ✅ **P1-FE-3**: `getBoundingClientRect` 缓存到 gestureRef
6. ✅ **P2-FE-3**: `COLOR_CONFIGS` 模块级常量
7. ❌ **P1-MIGR-2**: 复审回退（过度工程化，丢失安全网）

### 扩展深度审查修复（7 项）

8. ✅ **E1** (P1 bug): `UpdateSourceMeta` 错误处理 — 失败时标记 failed
9. ✅ **E3** (P2 bug): `scanner.Err()` 检查 — 防止 SIGPIPE
10. ✅ **D1** (P2 safety): `totalFrames` 上限 — 防 OOM
11. ✅ **4.1-BE** (P2 perf): 导出关键帧预分区+预排序 — 消除每帧分配
12. ✅ **2.2** (P2 perf): PreviewPlayer `effTransform`+`previewGeometry` useMemo
13. ✅ **2.3** (P2 perf): PreviewPlayer `clipIdx` useMemo
14. ✅ **F1+F2** (P2 bug): health check/getProject mount guard
15. ✅ **1.1-FE** (P2 perf): ExportPage `onBackToEdit` useCallback + `timelineEndSec` 复用

## 已知债务（10 项，记录跟踪）

| 编号 | 级别 | 位置 | 问题 |
|------|------|------|------|
| P1-HTTP-1 | P1 | api.go:141 | 无 gzip 压缩中间件 |
| P1-IO-3 | P1 | probe.go:36 | ffprobe 无跨请求缓存 |
| P1-CONC-3 | P1 | api.go:2173 | updateWeightsForAction 无并发限制 |
| P1-SCHEMA-2 | P1 | store.go:211 | snaps 表无 PK/UNIQUE 约束 |
| P1-FE-2 | P1 | SourcePreviewModal.tsx:222 | onTimeUpdate 无 rAF 节流 |
| P2-IO-4 | P2 | api.go:1662 | file_frames/ 无清理机制 |
| P2-FE-1 | P2 | Timeline.tsx:725 | pointer handler 未 useCallback |
| P2-FE-6 | P2 | EditorPage.tsx:1060 | 标记点 CRUD 全量刷新 |
| P2-INDEX-1 | P2 | store.go:315 | ListSources 无排序索引 |
| P2-SIZE-1/2 | P2 | api.go/EditorPage.tsx | 大文件拆分（v4.1 遗留） |

## 验证结果

- ✅ `go build ./...` 编译通过
- ✅ `go test ./... -short -count=1` 全绿（13 包 ok）
- ✅ `npx tsc -b` 零错误
- ✅ `npx vitest run` 677 测试全绿（34 测试文件）

## 变更文件（7 个）

| 文件 | 变更 |
|------|------|
| internal/store/store.go | +idx_clips_source 索引 +MarkSourcesMissingBatch +P1-MIGR-2 回退 |
| internal/api/api.go | +E1 UpdateSourceMeta 错误处理 +E3 scanner.Err +P1-DB-3 批量 UPDATE |
| internal/media/export.go | +D1 totalFrames 上限 +4.1 interpolateSortedKeyframes 预分区 +P2-MEM-3 sb.Grow |
| web/src/PreviewPlayer.tsx | +P1-FE-1 keyframeMap +P1-FE-3 getBoundingClientRect 缓存 +2.2/2.3 useMemo |
| web/src/ParamPanel.tsx | +P2-FE-3 COLOR_CONFIGS 模块级 |
| web/src/EditorPage.tsx | +F1/F2 mount guard +1.1-FE useCallback+timelineEndSec |
| web/src/keyframeMath.ts | +interpolateSorted 导出 |
