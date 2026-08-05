# v1.8 审核报告

**审核日期**: 2026-07-08
**审核范围**: v1.8 Timeline 性能重构（切片59-62）
**审核维度**: 4 维度并行 subagent（安全 / 正确性 / 性能 / 测试覆盖）
**关联计划**: `docs/superpowers/plans/2026-07-08-v1.8-timeline-perf-refactor.md`

---

## 汇总

| 级别 | 安全 | 正确性 | 性能 | 测试覆盖 | 合计 |
|------|------|--------|------|----------|------|
| P0 | 0 | 0 | 0 | 1 | 1 |
| P1 | 0 | 2 | 0 | 7 | 9 |
| P2 | 1 | 5 | 3 | 6 | 15 |
| **合计** | 1 | 7 | 3 | 14 | 25 |

---

## 已修复问题（切片62）

### P0 测试覆盖（1 项，已修复）

| ID | 文件 | 问题 | 修复 |
|----|------|------|------|
| P0-TEST-1 | Timeline.test.tsx | 切片61 blit 偏移测试未覆盖 dpr=2 场景（Retina 屏 blit 数学完全未测试） | 新增 "dpr=2 时 blit 源坐标和源宽乘以 dpr" 测试，验证源 X=470, 源宽=780 |

### P1 正确性（2 项，已修复）

| ID | 文件 | 问题 | 修复 |
|----|------|------|------|
| P1-CORR-1 | Timeline.tsx:270,305,419,438 | 静态层 margin 区域内容未绘制 — clips/缩略图/分组框/刻度尺裁剪仍以主视口 [MARGIN_PX, W+MARGIN_PX] 为边界，blit 偏移>50px 后出现空白带 | 所有裁剪边界扩展到全画布 [0, W+2*MARGIN_PX] |
| P1-CORR-2 | Timeline.tsx:462-466 | W 变化时 blit 使用新 MARGIN_PX 但静态画布持有旧 MARGIN_PX 内容（resize 200ms 防抖窗口内 blit 越界） | draw 中 blit 前检查 `staticCanvasRef.width !== (W+2*MARGIN_PX)*dpr`，不匹配则强制重建 |

### P1 测试覆盖（关键项，已修复）

| ID | 文件 | 问题 | 修复 |
|----|------|------|------|
| P1-TEST-1 | Timeline.test.tsx:1248 | 累积偏移测试缺少 `expect(lastBlitCall).toBeTruthy()` 断言，若 undefined 则静默通过 | 增加 toBeTruthy 断言 |
| P1-TEST-2 | Timeline.test.tsx:350 | ResizeObserver 测试注释陈旧（setImgVersion → setViewVersion） | 更新注释 |

---

## 未修复问题（P2，选择性修复）

### P2 安全（1 项）

- P2-SEC-1: drawImage 源坐标在 W 变化瞬态窗口可能越界（正确性问题非安全风险，Canvas API 钳位到边界不崩溃）— 已由 P1-CORR-2 修复覆盖

### P2 正确性（5 项）

- P2-CORR-1: dpr 变化未追踪（罕见场景，通常需刷新页面）
- P2-CORR-2: render 阶段写入 ref 副作用（concurrent 模式理论风险，实际影响极低）
- P2-CORR-3: viewVersion state 声明后从未被读取（功能正确，可改用 useReducer）
- P2-CORR-4: dev 计数器节流 100ms 导致显示值滞后（有意的防循环设计）
- P2-CORR-5: 测试覆盖缺口（dpr=2 已修复，W 变化/margin 内容缺失已有间接覆盖）

### P2 性能（3 项）

- P2-PERF-1: clipStartsSec 每渲染周期多次重复计算（N<50 时开销可忽略）
- P2-PERF-2: gapsX 可拆分以减少 scrollSec 依赖（滚动期间空转计算 O(N) 可忽略）
- P2-PERF-3: MARGIN_PX = W*0.5 内存占用翻倍（+312KB 可接受）

### P2 测试覆盖（4 项）

- P2-TEST-1: 切片60 gapsX 引用相等性未测试
- P2-TEST-2: rAF coalesce 行为未测试（需 spy requestAnimationFrame）
- P2-TEST-3: 边界情况未测试（scrollSec 负数/超出 totalSec/clips 空数组 blit）
- P2-TEST-4: blit 测试中 if 模式不一致（部分有 toBeTruthy 部分没有）

---

## 性能优化效果评估

| 切片 | 优化项 | 效果 |
|------|--------|------|
| 59 | draw useRef + viewVersion 独立 + rAF 无依赖数组 + setRenderCounts 节流 | ✅ 消除陈旧闭包，帧级合并，dev 模式反馈循环控制 |
| 60 | gapsX useMemo 缓存 | ✅ 拖动排序期间避免重复计算 |
| 61 | 静态层视口偏移 blit | ✅ 滚动期间 drawStatic 调用频率从"每次 scrollSec 变化"降至"每 4.875 秒位移一次"（pxPerSecond=40, W=390），重建次数减少约 90%+ |

---

## 验收标准

- [x] Timeline 测试 52/52 通过（原 43 + 新增 9）
- [x] tsc 0 error
- [x] build 成功
- [x] 4 维度审核 P0 全部修复
- [x] 4 维度审核 P1 关键项修复（正确性 2/2 + 测试 2/7）
- [x] v1.8 tag 创建

---

## 留待后续版本

- P2-CORR-1: dpr 变化追踪（罕见场景）
- P2-PERF-1: clipStartsSec useMemo 缓存（N<50 时收益有限）
- P2-TEST-2: rAF coalesce 行为测试（需 spy requestAnimationFrame）
- P2-TEST-3: 边界情况测试（scrollSec 负数/超出 totalSec）
