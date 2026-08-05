# v2.0 计划对抗性审核报告

- 审核日期：2026-07-08
- 审核对象：`docs/superpowers/plans/2026-07-08-v2.0-release-prep.md`
- 审核方式：4 维度并行 subagent（完整性/可行性/测试可行性/整体风险）
- 审核结论：**需修订（P0×3 + P1×6 + P2×5）**

---

## 1. 完整性维度（切片66 范围）

### P1-AUDIT-1：路线图漏补切片 65

- **现象**：计划第 51 行写"路线图 README 补切片 59-64 行"，实际应补 59-65（切片65 是 v1.9 tag 闭环）
- **证据**：`docs/superpowers/plans/2026-07-08-v1.9-p2-code-quality.md` 切片65 已标记全部 `[x]` 完成
- **风险**：路线图缺失 v1.9 收尾记录

### P1-AUDIT-2：CLAUDE.md 未纳入同步

- **现象**：计划第 50 行只提"AGENTS.md 补 V48/V49"，未提 CLAUDE.md
- **证据**：项目历史规律要求 AGENTS.md/CLAUDE.md 同步（V28/V32/V33/V44/V45 均双文件同步）；v1.8 计划切片62 任务明确写"CLAUDE.md/AGENTS.md V48"
- **风险**：两文件产生不一致

### P2-AUDIT-1：CHANGELOG v1.2/v1.3 缺失

- **现象**：计划标"v1.2/v1.3 历史久远可补可略"，但实际版本序列断层（v1.1→v1.4 跳跃）
- **证据**：信息在 AGENTS.md V40-V42 可追溯
- **风险**：不符合 Keep a Changelog 规范

### P2-AUDIT-2：dep-audit-v1.0.md 未刷新

- **现象**：v1.6/v1.7 新增 6 个 @capacitor 依赖，依赖审计停留 v1.0/v1.1
- **风险**：依赖安全审计滞后

### 准确项 ✅

- TODO 注释数量：5 处（api.go 4 + api_test.go 1）完全准确
- 过时性确认：5 处均指向 suggested_by_ai 功能（v1.1 V31 已补全）

---

## 2. 可行性维度（切片67 性能基线）

### P0-AUDIT-1：切片66 必须先于切片67

- **现象**：切片67 目标"量化 v1.8 重构收益"，但 v1.8 是否有后端性能重构未证实
- **证据**：v1.9 审核报告显示 v1.9 仅为前端 P2 优化；frameHandler 代码（api.go:1441-1487）无 v1.8 改造痕迹
- **风险**：若无 v1.8 后端重构，切片67 产出"声称重构收益但实际无重构"的误导性基线

### P1-AUDIT-3：v1.8 后端性能重构前提未证实

- **现象**：检索 CHANGELOG/AGENTS.md/review-v1.9-audit.md 均无 v1.8 后端性能重构记录
- **风险**：切片67 目标可能落空

### P1-AUDIT-4：bench 脚本运行环境依赖重

- **现象**：三个 bench 脚本均依赖 Docker 容器运行 + 预置测试数据（project id=20, source id=35, clip id=1065）
- **证据**：bench-export.sh 使用 mktemp/grep -oE/trap，Windows 原生不支持，需 WSL
- **风险**：环境不可用即无法采集

### 准确项 ✅

- bench 脚本全部存在（bench-midframe.go/bench-zoom-max.go/bench-export.sh）
- P-03 p95=286ms 是实测值（n=100 scrub，bench-midframe.go 采集）
- P-04 真机方案设计非重复（realdevice-v1.0.md 仅 checklist）

### 建议方案

拆分 67a（前置验证+文档设计）+ 67b（实测采集），先确认 v1.8 重构存在再采集数据

---

## 3. 测试可行性维度（切片68）

### 整体可行（P2 风险）

5 项 P2 测试与审核报告完全一致，无遗漏/多余。

### P2-AUDIT-3：P2-TEST-6 rAF coalesce 预期需调整

- **现象**：rAF 在 Timeline 中用于调度 draw 函数，非典型"多事件合并"coalesce
- **建议**：从"验证 coalesce 次数"改为"验证 rAF 调度/清理机制正确"（与现有卸载安全测试互补）

### P2-AUDIT-4：P2-TEST-7 揭示设计不一致

- **现象**：`fpsOf` 对 source.fps 做 Math.round（29.97→30），但 `fpsOfClip` 对 clip.frame_fps 直接返回不取整（29.97→29.97）
- **影响**：clipDurSec 计算偏差（300/29.97≈10.01 vs 300/30=10）
- **建议**：P2-TEST-7 作为特征测试记录当前行为，是否修复属后续决策

### 依赖冲突

- P2-TEST-2 + P2-TEST-4 同文件（SourceBrowser.test.tsx）需串行
- P2-TEST-5 + P2-TEST-6 同文件（Timeline.test.tsx）需串行
- P2-TEST-7 独立文件可并行

### 建议实施顺序

P2-TEST-7（纯函数）→ P2-TEST-4（mock 成熟）→ P2-TEST-5（spy 轻量）→ P2-TEST-2+6（React 18 批处理需谨慎）

---

## 4. 整体风险维度

### P0-AUDIT-2：切片顺序应调整

- **现象**：计划按"风险递增"排序 66→67→68，但性能基线应在测试全绿后采集
- **建议**：调整为 66→68测试→67性能→68审核+tag

### P0-AUDIT-3：切片68 审核范围应含自身

- **现象**：计划写"4 维度审核切片66-67"，未包含切片68 自身的 5 项新增测试
- **风险**：新增测试代码（spy/mock 写法）可能有 bug

### P0-AUDIT-4：回滚预案完全缺失

- **现象**：计划未提及 bench 退化、审核 P0、tag 后回滚的处置方案
- **建议**：追加回滚预案章节

### P1-AUDIT-5：sw.js CACHE_NAME 更新遗漏

- **现象**：sw.js 仍为 `v1.2-pwa-20260707`，v2.0 发布前应更新
- **风险**：用户升级后可能命中旧缓存

### P1-AUDIT-6：Docker 冒烟验收遗漏

- **现象**：Dockerfile/docker-compose.yml 均无 HEALTHCHECK，计划未包含冒烟验证
- **建议**：验收标准追加"docker compose up 冒烟"或"smoke-e2e.go 16/16 PASS"

### 准确项 ✅

- Go 13 包：准确（ai/api/auth/config/diskstat/jobs/llm/media/relink/session/store/timeline/wshub）
- 前端 553 测试：准确（33 文件）
- v1.9 遗留 13 项 P2：准确（3+3+3+4=13）

---

## 5. 风险汇总

| 等级 | ID | 问题 | 影响切片 |
|------|-----|------|----------|
| P0 | AUDIT-1 | 切片66 必须先于切片67（v1.8 重构前提验证） | 全局 |
| P0 | AUDIT-2 | 切片顺序调整为 66→68测试→67性能→68审核 | 全局 |
| P0 | AUDIT-3 | 切片68 审核范围含自身 | 68 |
| P0 | AUDIT-4 | 追加回滚预案章节 | 全局 |
| P1 | AUDIT-1 | 路线图补 59-65（非 59-64） | 66 |
| P1 | AUDIT-2 | CLAUDE.md 纳入同步 | 66 |
| P1 | AUDIT-3 | v1.8 重构前提未证实 | 67 |
| P1 | AUDIT-4 | bench 环境依赖重 | 67 |
| P1 | AUDIT-5 | sw.js CACHE_NAME 更新 | 66 |
| P1 | AUDIT-6 | Docker 冒烟验收 | 全局 |
| P2 | AUDIT-1 | CHANGELOG v1.2/v1.3 缺失 | 66 |
| P2 | AUDIT-2 | dep-audit 未刷新 | 66/68 |
| P2 | AUDIT-3 | P2-TEST-6 预期调整 | 68 |
| P2 | AUDIT-4 | P2-TEST-7 揭示设计不一致 | 68 |
| P2 | AUDIT-5 | 切片66 兜底简化（无需跑 553 测试） | 66 |

---

## 6. 修订建议

### 切片顺序调整

- 原：66（文档）→ 67（性能）→ 68（测试+审核+tag）
- 新：66（文档+注释+sw.js）→ 68a（5 项 P2 测试补全）→ 67（性能基线，基于 66 确认的 v1.8 内容）→ 68b（4 维度审核覆盖 66/67/68a + tag v2.0）

### 切片66 任务扩展

- 路线图补 59-65（非 59-64）
- AGENTS.md + CLAUDE.md 双文件同步 V48/V49
- sw.js CACHE_NAME 更新至 v2.0
- 兜底简化：仅 tsc+build，无需跑 553 测试

### 切片67 调整

- 先验证 v1.8 是否有后端性能重构（基于切片66 完成的 CHANGELOG）
- 若无重构 → 降级为"v1.0 基线复测 + v1.9 文档设计"
- 若有重构 → 正常采集 + 对比
- bench 前确认 benchmark 项目数据一致性

### 切片68 调整

- 4 维度审核范围包含切片68a 自身（5 项新增测试）
- P2-TEST-6 调整为验证 rAF 调度/清理机制
- P2-TEST-7 作为特征测试记录 frame_fps 不取整行为

### 全局补充

- 验收标准追加"docker compose up 冒烟"
- 追加回滚预案章节（bench 退化阈值/审核 P0 处置/tag 回滚）
