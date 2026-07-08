# v1.9 性能基线（降级方案）

> 本文档为 v1.9 发布前的性能基线文档。
> **降级方案**：v1.8 仅为前端 Timeline 性能重构，无后端性能改造，因此不重新采集后端基线（P-03/P-05/P-06/P-08），直接引用 v1.0 基线数据并补充 v1.8 前端重构说明。
> v1.9 P2 代码质量清理包含 2 项潜在性能影响项（P1-PERF-6 SourceBrowser 批量更新 + P2-PERF-1 clipStartsSec useMemo），均为前端优化，无后端影响。

**修订历史:**
- V1 (2026-07-08): 初始版本。降级方案：v1.8 前端重构说明 + v1.0 基线引用 + v1.9 前端优化影响分析。后端基线（P-03/P-05/P-06/P-08）因无后端改造不重复采集，直接引用 v1.0 数据。真机验证方案见 `realdevice-v1.9-plan.md`。

## 降级方案依据

### v1.8 变更范围（切片59-62）

v1.8 全部为前端 Timeline 核心组件重构，不涉及任何后端代码：

| 切片 | 改造点 | 影响范围 | 后端影响 |
|------|--------|---------|---------|
| 切片59 | draw useRef + viewVersion 独立 | Timeline.tsx 前端渲染管线 | 无 |
| 切片60 | gapsX useMemo 缓存 | Timeline.tsx 拖动排序计算 | 无 |
| 切片61 | 静态层视口偏移 blit | Timeline.tsx 静态层渲染 | 无 |
| 切片62 | 4 维度审核 + 文档闭环 | 文档 | 无 |

**结论**：v1.8 无后端性能改造，P-03 中线帧 p95 仍为 v1.0 基线 286ms（详见 CHANGELOG v1.8 章节"已知限制"）。

### v1.9 变更范围（切片63-65）

v1.9 为 P2 代码质量清理，含 2 项前端性能优化：

| 改造点 | 影响范围 | 后端影响 | 预期收益 |
|--------|---------|---------|---------|
| P1-PERF-6 SourceBrowser metaCache 批量更新 | SourceBrowser.tsx 列表重渲染 | 无 | 重渲染减少 75%（4 批次合并 setState） |
| P2-PERF-1(v1.8) clipStartsSec useMemo 缓存 | Timeline.tsx drawStatic/draw 复用 | 无 | 消除 O(N×M) 重复计算（N=clips, M=draw calls） |
| P2-PERF-1 native.ts getNativePref 去 async | native.ts 浏览器分支 | 无 | 消除多余 await（微优化） |

**结论**：v1.9 性能优化均为前端，后端基线数据不变。

## 后端基线（引用 v1.0，不重复采集）

> 以下数据直接引用 `baseline-v1.0.md`，因 v1.8/v1.9 无后端改造。

| 指标 | 需求编号 | 阈值 | v1.0 实测值 | v1.9 状态 | 备注 |
|------|---------|------|------------|----------|------|
| P-03 中线帧 p95 | P-03 | < 300ms | p50=216ms / p95=286ms / p99=294ms | 无变化（后端无改造） | 余量仅 14ms，真机复核重点 |
| P-05 最大缩放条带渲染 | P-05 | 渲染无错+逐帧可见 | 100 tile 全部 JPEG 解码成功 | 无变化 | strip_000.jpg~strip_099.jpg |
| P-06 SSD 余量告警 | P-06 | 余量 < 20% 触发告警 | free=19.3% / low=true | 无变化 | 环境相关，非版本相关 |
| P-08 1080p 导出耗时 | P-08 | 数分钟内 | duration=58s（真实素材 noise=20） | 无变化 | 后端 FFmpeg 管线未改 |

**不重复采集理由**：
1. v1.8/v1.9 无后端代码变更（frameHandler/api.go/store.go 均无 v1.8/v1.9 改造）
2. v1.0 已建立完整基线，EXPLAIN QUERY PLAN 7 索引全部生效
3. 重复采集会引入环境噪声（Docker 负载、磁盘缓存状态），不增加信息量

## 前端基线（v1.8/v1.9 重构说明）

> v1.8 前端重构无法在 jsdom mock 环境量化收益，真机浏览器性能数据待 `realdevice-v1.9-plan.md` 执行后补充。

### v1.8 Timeline 性能重构（切片59-61）

| 改造点 | 问题 | 解决方案 | 预期收益 | 量化方式 |
|--------|------|---------|---------|---------|
| P1-PERF-3 draw useCallback 依赖膨胀 | draw useCallback 依赖 15 项，任一变化触发闭包重建 | 改 useRef 模式（drawRef.current 持有最新闭包） | 消除闭包重建开销 | React Profiler render 计数 |
| P1-PERF-4 ResizeObserver 借用 imgVersion | ResizeObserver 触发借用 imgVersion 导致静态层误重建 | 新增 viewVersion state 专用通道 | 静态层重建次数减少 | staticCountRef 计数 |
| P0-PERF-2 scrollSec 变化触发静态层重建 | 每次滚动都重建静态层（O(N) 绘制操作） | 改为 blit 偏移（MARGIN_PX = W*0.5） | 滚动时静态层 0 重建 | staticCountRef 计数 |
| P1-PERF-2 gapsX 内联计算 | handlePointerMove/Up 每次内联计算 gapsX | useMemo 缓存 + dragReorder 门控 | 拖动排序时计算次数减少 | spy 调用计数 |
| rAF 同帧多次调度 | 多次 setState 触发多次 rAF 调度 | early-return coalesce（同帧只调度一次） | rAF 调用次数减少 | rAF spy 计数 |

### v1.9 P2 代码质量清理（性能相关项）

| 改造点 | 问题 | 解决方案 | 预期收益 | 量化方式 |
|--------|------|---------|---------|---------|
| P1-PERF-6 SourceBrowser metaCache 逐项更新 | 每次探测完成触发整个列表重渲染 | useRef Map + 批量 setState（4 批次） | 重渲染减少 75% | React Profiler commit 计数 |
| P2-PERF-1(v1.8) clipStartsSec 重复计算 | drawStatic/draw/handlePointerDown 各算一次 | useMemo 缓存 | 消除 O(N×M) 重复计算 | spy 调用计数 |

### 前端基线限制

1. **jsdom mock 模式无法量化渲染时间**：v1.0 已知限制 #1（P-04 mock 模式 554 calls/frame 不反映真实 GPU/CPU 时间）在 v1.9 仍然存在
2. **前端重构收益需真机量化**：v1.8 的 5 项改造 + v1.9 的 2 项优化的真实收益需在真机浏览器（Chrome DevTools Performance）中测量
3. **Timeline 渲染计数器已就绪**：dev 模式下 Timeline 实时显示 `static:N dynamic:N`（v1.1 新增），真机调试可直接观察

## 与 v1.0 对比

| 维度 | v1.0 | v1.9 | 变化 |
|------|------|------|------|
| 后端 P-03 p95 | 286ms | 286ms（引用） | 无变化（后端无改造） |
| 后端 P-05 | 100 tile PASS | 100 tile PASS（引用） | 无变化 |
| 后端 P-08 | 58s（真实素材） | 58s（引用） | 无变化 |
| 前端 Timeline 渲染管线 | 未优化（每帧重建闭包+滚动重建静态层） | v1.8 重构（useRef+blit+useMemo） | 待真机量化 |
| 前端 SourceBrowser 重渲染 | 每探测完成一次重渲染 | v1.9 批量更新（4 批次） | 待真机量化 |
| 测试覆盖 | 553 测试 | 562 测试（切片68a +9） | +9 测试 |
| 已知限制 | 6 条 | 6 条（前端 mock 限制仍存在） | 无新增 |

## 性能脚本清单（同 v1.0）

> 脚本清单与 v1.0 完全一致，详见 `baseline-v1.0.md` §性能脚本清单。

| 脚本 | 用途 | v1.9 是否重新运行 | 理由 |
|------|------|-----------------|------|
| bench-midframe.go | P-03 中线帧 p95 | 否（可选复测） | 后端无改造，复测仅确认无退化 |
| bench-render.ts | P-04 主线程单帧 | 否 | jsdom mock 模式无法量化 v1.8 前端重构收益 |
| bench-zoom-max.go | P-05 最大缩放条带 | 否 | 后端无改造 |
| verify-storage-quota.sh | P-06 存储告警 | 否 | 环境相关非版本相关 |
| bench-export-realistic.sh | P-08 1080p 导出 | 否 | 后端无改造 |
| bench-touch.ts | 真机触摸降级模拟 | 待真机执行 | v1.9 真机验证方案见 realdevice-v1.9-plan.md |

## 已知限制（v1.9）

1. **P-04 mock 模式**（继承 v1.0 #1）：Windows 环境无浏览器 Canvas，bench-render.ts 退化为 mock 统计调用次数，不反映真实 GPU/CPU 渲染时间。v1.8 前端重构收益无法在 mock 模式量化。
2. **前端重构收益待真机量化**（v1.9 新增）：v1.8 的 5 项 Timeline 改造 + v1.9 的 2 项前端优化的真实收益需在真机浏览器中测量，方案见 `realdevice-v1.9-plan.md`。
3. **P-03 p95 余量仅 14ms**（继承 v1.0 #4）：286ms / 300ms 阈值，余量仅 4.7%，真机环境（飞牛 OS NAS + 手机浏览器）若存在额外网络/CPU 开销可能触发退化。真机复核重点。
4. **降级方案不声称后端收益**（v1.9 新增）：本文档明确声明 v1.8/v1.9 无后端性能改造，P-03/P-05/P-06/P-08 数据直接引用 v1.0，不声称任何后端重构收益。

## 待真机验证（v1.9 发布后）

用户在 v1.9 发布后可通过 Tailscale 访问 `http://100.126.76.54:8080` 进行真机性能验证，按 `realdevice-v1.9-plan.md` 执行：

- [ ] Chrome DevTools Performance 录制 Timeline 滚动交互（验证 P0-PERF-2 静态层 blit 收益）
- [ ] React Profiler 量化 Timeline render 次数（验证 P1-PERF-3 draw useRef 收益）
- [ ] staticCountRef/dynamicCountRef dev 模式计数对比（验证静态层重建次数减少）
- [ ] SourceBrowser 目录切换 React Profiler commit 计数（验证 P1-PERF-6 批量更新收益）
- [ ] P-03 中线帧 p95 真机复测（确认 286ms 余量在真机环境是否退化）
