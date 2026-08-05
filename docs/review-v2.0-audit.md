# v2.0 审核报告

- 审核日期：2026-07-08
- 审核范围：切片66（文档闭环）+ 切片67（性能基线降级方案）+ 切片68a（P2 测试补全）+ 切片68b（本轮审核修复）
- 审核方式：4 维度并行 subagent（安全/正确性/性能/测试覆盖）
- 关联计划：`docs/superpowers/plans/2026-07-08-v2.0-release-prep.md`

## 审核结果汇总

| 维度 | P0 | P1 | P2 | 状态 |
|------|----|----|----|----|
| 安全 | 0 | 0 | 2 | ✅ 通过 |
| 正确性 | 0 | 0 | 1 | ✅ 通过 |
| 性能 | 0 | 0 | 1 | ✅ 通过 |
| 测试覆盖 | 0 | 1 | 4 | ✅ 通过（P1 已修复） |
| **合计** | **0** | **1** | **8**（部分重复） | **✅ 可 tag v2.0** |

## 已修复问题

### P1-TEST-1：P2-TEST-4 假阳性（测试覆盖维度）

- **问题**：P2-TEST-4（/A→/B 场景）中 metaCache 按 path 键存储天然隔离，即使 cancelled 失效，/A 的 probe 结果也不会覆盖 /B 的数据。测试无法区分"cancelled 真正阻止了 setState"与"path-keying 自然隔离"两种情况。
- **修复**：新增 P2-TEST-4b（/A→/B→/A 同路径竞态测试）。切回 /A 后同一 path 的旧 probe（640x480）若未被 cancelled 阻止会覆盖新 probe（1920x1080）。测试断言 /A 卡片显示 1920x1080 而非 640x480，真正验证了 cancelled 机制的价值。
- **文件**：`web/src/SourceBrowser.test.tsx` line 220-280
- **验证**：前端 563 测试全绿（+1 新测试）

### P2-CORR-1：api.go:1842 注释清理遗漏（安全 + 正确性维度重复）

- **问题**：切片66 计划清理 api.go 4 处 "(P1 TODO 补全)" 过时注释，但实际只清理了 3 处（line 82/1852/3622），line 1842 的 `// suggestedByAI 在该 session 已采纳 AI 建议时为 true，否则 false (P1 TODO 补全)。` 被遗漏。commit message 声称"4 处"但 diff 只有 3 个 hunk。
- **修复**：删除 line 1842 的 `(P1 TODO 补全)` 字样，使其与 line 82/1852/3622 的清理风格一致。
- **文件**：`internal/api/api.go` line 1842
- **验证**：Go 13 包全绿（注释变更无代码逻辑影响）

## 未修复问题（P2，登记为后续清理项）

### P2-SEC-1：文档含开发环境内网地址与默认凭据（安全维度）

- **位置**：`docs/perf/baseline-v1.9.md` + `docs/perf/realdevice-v1.9-plan.md` + `docs/perf/baseline-v1.0.md`
- **问题**：文档含 Tailscale IP `100.126.76.54:8080`、局域网 IP `192.168.192.24:8080`、`baseline-v1.0.md` 脚本命令中的 `-username admin -password admin` 默认凭据。
- **可接受理由**：这些地址在 AGENTS.md/CLAUDE.md 中已作为"预期访问方式"公开声明（用户自用 NAS + Tailscale 从手机访问），属项目内部预期公开信息，非密钥泄露。若仓库未来开源需替换为占位符。
- **处置**：登记为 v2.1 后续清理项（若开源）

### P2-PERF-1：TC-06 真机退化应对方案缺少后续行动路径（性能维度）

- **位置**：`docs/perf/realdevice-v1.9-plan.md` TC-06
- **问题**：应对方案仅区分 Tailscale 延迟 < 50ms / > 100ms 的归因判定，未明确"真机 p95 > 300ms 且确认非网络问题"时的后续行动（是否阻塞发布、是否触发后端优化）。
- **可接受理由**：当前方案已覆盖诊断分流，v1.0 基线本身已 PASS（286ms < 300ms），真机退化风险属低概率。
- **处置**：登记为 v2.1 真机测试后补充

### P2-TEST-2：P2-TEST-2 Profiler commit 计数范围断言偏宽松（测试覆盖维度）

- **位置**：`web/src/SourceBrowser.test.tsx` P2-TEST-2
- **问题**：`toBeLessThanOrEqual(4) && toBeGreaterThanOrEqual(1)` 给了 1 的冗余，上界可收紧到 3。
- **可接受理由**：当前断言能捕获"批量更新失效"的回归（commitCount ≥ 8），仅缺少精确性。
- **处置**：登记为 v2.1 测试优化项

### P2-TEST-3：P2-TEST-5 vi.mock 模块级提升影响整个文件（测试覆盖维度）

- **位置**：`web/src/Timeline.test.tsx` P2-TEST-5
- **问题**：`vi.mock("./timelineMath", ...)` 被 vitest 自动提升到文件顶部，作用于所有 describe block。其他 describe 未在 beforeEach 中 mockClear，spy 会累积调用计数。
- **可接受理由**：当前无其他测试断言 clipStartsSec 调用次数，无实际故障。
- **处置**：登记为 v2.1 测试隔离优化项

### P2-TEST-4：P2-TEST-6 未验证 rAF callback 实际执行 draw（测试覆盖维度）

- **位置**：`web/src/Timeline.test.tsx` P2-TEST-6
- **问题**：rAF mock 只存 callback 不执行，三个 it 用例只验证调度/cleanup 机制，未覆盖"rAF callback 被触发后确实调用了 draw"。
- **可接受理由**：设计取舍（聚焦调度语义），现有测试已验证 early-return coalesce 机制。
- **处置**：登记为 v2.1 测试补充项

### P2-TEST-5：P2-TEST-7 边界覆盖依赖外部 describe block（测试覆盖维度）

- **位置**：`web/src/timelineMath.test.ts` P2-TEST-7
- **问题**：frame_fps=0 边界在 `fpsOfClip priority` describe 中覆盖，不在 P2-TEST-7 命名空间内。
- **可接受理由**：边界已被覆盖，仅命名空间不自包含。
- **处置**：登记为 v2.1 测试重组项

### P2-TEST-6：P2-TEST-5 边界覆盖不足（测试覆盖维度）

- **位置**：`web/src/Timeline.test.tsx` P2-TEST-5
- **问题**：仅测试 2-clips 场景，clips 空数组、单 clip 场景未在 P2-TEST-5 内覆盖。
- **可接受理由**：clips=[] 在其他测试中覆盖（P2-TEST-3c / gapsX test），仅非缓存语义测试。
- **处置**：登记为 v2.1 测试补充项

## 通过项汇总

### 安全维度

- SW 缓存策略安全（CACHE_NAME 更新 + 旧缓存保留退化方案 + 动态资源 NetworkOnly）
- 注释清理无误删代码逻辑（git diff 验证）
- 测试 mock 数据无生产信息泄露
- 文档引用数据准确

### 正确性维度

- AGENTS.md/CLAUDE.md V48/V49 双文件完全同步
- 路线图 README V33 + 切片 59-65 行 + 汇总文字更新
- CHANGELOG v1.8/v1.9 章节与 AGENTS.md 一致
- TS6133 修复正确（viewVersion 确实未读取 + 未使用参数/变量修复）
- 性能数据引用一致（baseline-v1.9.md 引用值 = baseline-v1.0.md 原值）

### 性能维度

- 降级方案依据准确（v1.8/v1.9 确实无后端改造，CHANGELOG + 代码交叉验证）
- P-03 余量风险已有诊断方案（TC-06 三段式分流）
- viewVersion 修复不影响 P1-PERF-4 优化（setViewVersion 调用路径不变）
- 切片68a 测试无性能污染（rAF spy afterEach 恢复 + mockClear）
- 真机验证方案完整（10 项 TC 覆盖全部 7 项改造 + 2 项后端复核）

### 测试覆盖维度

- P2-TEST-7 断言有效（frame_fps=29.97 不取整行为精确验证）
- P2-TEST-5 vi.mock 写法正确（...actual 透传 + vi.fn 包裹）
- P2-TEST-6 测试隔离完整（afterEach 恢复全局 rAF）
- P2-TEST-2 React.Profiler 用法正确（phase === "update" 过滤 mount）
- viewVersion 修复无影响（无测试断言 viewVersion 值）

## tag v2.0 决策

**决策**：✅ 可 tag v2.0

**依据**：

1. 0 P0（计划要求"不允许带 P0 tag"已满足）
2. 1 P1 已修复（P2-TEST-4b 同路径竞态测试补充）
3. 8 P2 均可接受，登记为 v2.1 后续清理项
4. 兜底验证全绿：前端 563 测试 + tsc 0 error + Go 13 包 + build 成功

**v2.0 交付内容**：

- 切片66：文档闭环 + 注释清理 + SW 缓存更新（commit a225d79）
- 切片68a：P2 测试补全 5 项 9 用例（commit 0d9b051）
- 切片67：性能基线降级方案 + 真机验证方案设计（commit bac194d）
- 切片68b：4 维度审核 + 1 P1 修复 + 1 P2 补齐 + tag v2.0（本轮）
