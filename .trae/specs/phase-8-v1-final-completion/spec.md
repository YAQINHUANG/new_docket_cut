# 阶段 8：v1.0 关闭验收 Spec

## Why

切片 1-34 已完成 P0 核心 + P1 全部 L-01~L-16（除 L-11 预留）+ L-05/L-06/L-07 AI 完整版 + 30 项审核修复 + 多轮打磨 + 真机验证 + 性能优化。Go 13 包 + 前端 ≥310 测试 + tsc + build 全绿。本阶段（切片 35-37）为 v1.0 发布前的**最终质量闭环**：不开发新功能，只做最终审核、UX 打磨、性能量化基线、文档闭环与 tag 发布。

> **切片编号**：
> - 阶段 0 = 本 spec 文档审核循环（元审核，不计入 What Changes 交付物）
> - 阶段 1 = 切片 35 最终全面审核 + UX 打磨
> - 阶段 2 = 切片 36 性能量化基线 + 真机测试
> - 阶段 3 = 切片 37 文档闭环 + tag v1.0 发布
>
> **tag 命名变更说明**：阶段 7 spec 原计划 tag `v1.0-p1-complete` 因切片 32-34 追加而作废，本阶段统一使用 `v1.0`。

## 自动化多智能体审核循环（核心执行原则）

继承阶段 7 的双循环原则：
- **循环 A（文档审核）**：文档输出后并行调用 ≥ 3 个 search subagent 审核（一致性/完整性/可执行性）→ 修复 → 复审 → 全部通过才进入代码开发。阶段 0 是循环 A 在本 spec 文档上的首次应用；阶段 1/2/3 的循环 A 不再重复（spec 文档已闭环）。
- **循环 B（代码审核）**：代码开发完成后并行调用 ≥ 4 个 search subagent 审核（安全/正确性/性能/测试覆盖/UX）→ 修复 → 重跑测试 → 复审 → 全部通过 + 测试绿才同步文档 + commit。

### subagent 调用规范

- **工具**：Trae Task 工具（`subagent_type: "search"` 用于审核，`subagent_type: "general_purpose_task"` 用于修复）。
- **并行**：同一响应内多个 Task 工具调用并行执行（单响应最多 5 个 Task 并行）。
- **prompt 模板**（示例）：
  ```
  审核 e:\Qin\ai\new_docket_cut\internal\{api,store,session,auth,jobs,llm,ai,timeline,media}\ 全部 .go 文件，
  聚焦：鉴权/路径穿越/SQL 注入/密钥泄露/CSRF/会话锁/事务原子性/goroutine 泄漏/资源释放。
  输出格式：发现项列表，每项含 [严重度 P0|P1|P2] 文件:行号 — 问题描述 — 修复建议。无发现则输出 PASS。
  ```
- **输出 schema**：`[{severity, file, line, issue, fix}]` 或 `PASS`。

## What Changes

### 阶段 1（切片 35：最终全面审核 + UX 打磨）

#### 1.1 最终全面审核（多 subagent 多维度）

并行调用 5 个 search subagent 对全项目做最终审核：
- **subagent A（后端安全维度）**：审核 `internal/api/api.go`/`internal/store/store.go`/`internal/session/`/`internal/auth/`/`internal/jobs/`/`internal/llm/`/`internal/ai/`/`internal/timeline/`/`internal/media/` — 鉴权/路径穿越/SQL 注入/密钥泄露/CSRF/会话锁/事务原子性/goroutine 泄漏/资源释放。
- **subagent B（前端正确性维度）**：审核 `web/src/` 全部约 25 个组件 — React Hooks 闭包陈旧/StrictMode 双调用/状态同步/事件竞态/卸载泄漏/类型安全。
- **subagent C（功能完整性维度）**：审核约 39 个 API 端点 + 约 25 个前端组件 — P0+P1+L-05/L-06/L-07 全功能端到端覆盖（执行前以实际清点为准）。
- **subagent D（性能维度）**：审核 SQLite 7 个索引使用（`EXPLAIN QUERY PLAN`）/Canvas 分层效果/React.memo 透传/rAF 节流/懒加载 chunk。
- **subagent E（文档一致性维度）**：审核 AGENTS.md/CLAUDE.md/需求文档/路线图/spec/tasks/checklist/审核报告 是否全部同步且一致。

收集报告 → 逐项修复 → 重跑测试 → 复审 → 全部通过 + 测试绿才进入 1.2。

#### 1.2 UX 打磨（手机端触摸体验审视）

基于多 subagent 审核报告 + 真机测试反馈，修复以下 UX 问题（如有）。**审视组件清单**（16 个核心组件）：EditorPage/PreviewPlayer/Timeline/ParamPanel/ClipToolbar/GroupToolbar/SourceBrowser/SourceLibrary/ExportPage/ExportedList/ActionSummaryPanel/AISuggestionBubble/ProjectsPage/LoginPage/OfflineBanner/StatusToasts。

| 审视项 | 需求编号 | 不合格判定 | 修复模式 |
|--------|---------|-----------|----------|
| 触摸命中区 ≥ 44pt | F-01 | `getBoundingClientRect()` 高或宽 < 44 | 加 `padding`/`minHeight:44` |
| 错误提示统一 toast | — | 存在 `alert()`/`confirm()` | 改用 `StatusToasts` 组件 |
| 加载态完善 | — | 异步操作无 loading 骨架/spinner | 加 `loading` state + 骨架/spinner |
| 可访问性 | — | canvas 无 `aria-label`/按钮无 `title` | 加 `aria-label`/`title` |
| 移动优先 UI | F-15 | 非手机竖屏视口为基准/有宽屏专用布局 | 改为手机竖屏基准 + 电脑浏览器画框呈现 |
| 手势仲裁 | — | `touch-action` 未设置/双指切单指画面跳变 | 设 `touch-action: none` + ref 防陈旧 |
| 离线提示 | F-13 | OfflineBanner 显示时机/恢复机制错误 | 修 `online`/`offline` 事件监听 |

每项修复用 TDD：先写失败测试 → 实现 → 测试绿。测试文件**追加**到对应组件的 `*.test.tsx`（如 `web/src/ClipToolbar.test.tsx`）。

#### 1.3 阶段 1 多 subagent 多维度审核循环（循环 B）

并行调用 4 个 search subagent 审核 UX 打磨结果：
- **subagent A（UX 维度）**：触摸命中区/错误提示/加载态/可访问性/F-15 是否完整修复。
- **subagent B（正确性维度）**：UX 修复是否引入回归（状态同步/事件竞态）。
- **subagent C（性能维度）**：UX 修复是否影响渲染性能（重渲染/内存泄漏）。
- **subagent D（测试覆盖维度）**：UX 修复的测试覆盖是否充分。

收集报告 → 修复 → 重跑测试 → 复审 → 全部通过 + 测试绿才同步文档 + commit。

### 阶段 2（切片 36：性能量化基线 + 真机测试）

#### 2.1 性能量化基线（可重复的性能测试）

建立可重复的性能测试脚本 + 基线指标，覆盖 P-03/P-04/P-05/P-06/P-08：

| 脚本路径 | 需求编号 | 验证内容 | 运行方式 | 阈值 |
|---------|---------|---------|---------|------|
| `docs/perf/bench-midframe.go` | P-03 | 模拟 100 次 scrub 测量中线帧响应时间 | `go run docs/perf/bench-midframe.go -base-url http://localhost:8080 -iterations 100` | p95 < 300ms |
| `web/perf/bench-render.ts` | P-04 | 测量 Timeline 单帧渲染时间 | `cd web && npx tsx perf/bench-render.ts` | < 16ms |
| `docs/perf/bench-zoom-max.go` | P-05 | 最大缩放档位下条带网格 10×10 渲染 + 逐帧可见 | `go run docs/perf/bench-zoom-max.go -base-url http://localhost:8080` | 渲染无错+逐帧可见 |
| `docs/perf/verify-storage-quota.sh` | P-06 | SSD 余量 < 20% 告警 + 手动清理入口 + 引用计数 | `bash docs/perf/verify-storage-quota.sh` | 告警触发+清理可用 |
| `docs/perf/bench-export.sh` | P-08 | 1080p/H.264/1 分钟素材导出耗时 | `bash docs/perf/bench-export.sh` | 数分钟内 |

**前置依赖**（Step 0）：
- Docker 容器运行中（`docker compose ps` 验证 `app-1 Up`）。
- `./media/test-1080p.mp4` 已存在（若不存在，用 `ffmpeg -y -f lavfi -i testsrc=duration=60:size=1920x1080:rate=30 -c:v libx264 ./media/test-1080p.mp4` 生成，`-y` 覆盖已存在文件避免交互提示）。
- `admin/admin` 登录创建 `benchmark` 项目并导入测试素材。
- SQLite 索引验证脚本路径：`go run docs/perf/list_indexes.go -db data/app.db`（在项目根目录运行，依赖 `go.mod` 中 `modernc.org/sqlite`，只读模式 `?mode=ro`）。**说明**：spec 原要求 `docker exec -it new_docket_cut-app-1 sqlite3 /app/data/editor.db "EXPLAIN QUERY PLAN ..."`，但容器内无 `sqlite3` 二进制，且数据库实际为 `app.db`（非 `editor.db`，见 `cmd/server/main.go:35`），改用 `list_indexes.go` 脚本以 modernc.org/sqlite 只读模式查询宿主机 `data/app.db`，结果等价。

**Canvas 分层 + SQLite 7 个索引效果验证**：
- 记录静态层/动态层渲染次数对比。
- `EXPLAIN QUERY PLAN` 验证 7 个索引生效（含 `idx_user_actions_project_created`），记录到基线文档。

性能基线记录到 `docs/perf/baseline-v1.0.md`，结构模板：
```
# v1.0 性能基线
## 硬件环境（CPU/RAM/Disk/OS/Docker 版本）
## 运行日期
## 指标表格（指标名/阈值/实测值/通过）
## 与上版对比（如有）
## EXPLAIN QUERY PLAN 结果
```

**未达标处理**：若实测未达标，进入性能修复迭代；3 轮内无法达标则记录为 v1.0 已知限制并降低阈值。

#### 2.2 真机测试（用户参与 + 降级方案）

通过 Tailscale 访问 `http://100.126.76.54:8080`：

**触摸交互通过判定**：
- 双指缩放：连续 5 次缩放无画面跳变，缩放比例响应 < 100ms。
- 长按拖动：长按 300ms 出现拖动反馈，松手位置准确。
- 修剪手柄：手柄可见且可拖动，修剪后片段长度更新。
- 磁吸反馈：接近 snap 点 8px 内有触觉震动（`navigator.vibrate`）。
- 双击复位：双击 300ms 内缩放复位到 60 pxPerSecond。

**性能感知通过判定**：
- 播放流畅性：60fps 无掉帧（主观感知）。
- 滚动响应：< 100ms 响应。
- 导出耗时：1 分钟 1080p < 5 分钟（与 P-08 基线对齐）。
- 4K 全流程：导入→编辑→导出无 OOM。

**弱网降级通过判定**：
- Chrome DevTools 弱网模拟步骤：F12 → Network → Throttling 下拉 → Add → Custom profile（Network name: `v1-baseline-weak` / Download: 10 Mbps / Upload: 30 Mbps / Latency: 500 ms）→ Apply → 刷新页面。
- 480p 代理自动切换。< 5 秒 OfflineBanner 显示。重连后恢复可编辑。

**崩溃恢复通过判定**：
- 编辑中 `docker compose down` → `docker compose up -d` → 验证项目状态恢复到最后一次自动保存（SQLite WAL 文件时间戳 + 重新打开项目片段数/参数一致）。

**P-07 真机验收机型**：华为鸿蒙 4.0 浏览器（首选）/ PWA / WebView 壳（任选其一或全测，记录到 `docs/perf/realdevice-v1.0.md`）。

**P-09 全功能真实浏览器验证**：电脑浏览器 + 手机浏览器双端全功能端到端验证清单（39 API + 25 组件逐项），记录到 `docs/perf/realdevice-v1.0.md`。

**降级方案**（若用户 48h 内无法参与）：用 `web/perf/bench-touch.ts`（Playwright/CDP 模拟双指缩放 + 长按 + 修剪 + 双击）+ 录屏归档；真机测试文档标注「自动化模拟，待用户后续补充」。

真机测试结果记录到 `docs/perf/realdevice-v1.0.md`，结构模板：
```
# v1.0 真机测试
## 测试环境（机型/OS/浏览器/Tailscale 地址/测试人/测试日期）
## 测试用例（用例/步骤/实际结果/通过判定/截图路径）
## 已知问题与限制
```

#### 2.3 阶段 2 多 subagent 多维度审核循环（循环 B）

并行调用 4 个 search subagent 审核性能基线：
- **subagent A（性能维度）**：基线脚本是否可重复/指标是否准确/是否覆盖 P-03/P-04/P-05/P-06/P-08。
- **subagent B（正确性维度）**：性能测试不引入回归。
- **subagent C（兼容性维度）**：性能脚本在不同硬件环境可运行。
- **subagent D（文档维度）**：基线文档完整可追溯（含 P-07 机型/P-09 双端清单）。

收集报告 → 修复 → 重跑测试 → 复审 → 全部通过 + 测试绿才同步文档 + commit。

### 阶段 3（切片 37：文档闭环 + tag v1.0 发布）

#### 3.1 文档闭环

**审核报告闭环**（枚举清单，逐文件末尾加闭环标注段落 `## 闭环状态（V1 2026-06-29）：✅ 已修复 / ⚠️ 已记录为已知限制`）：
- `docs/review-slice19-waveform-upload.md`
- `docs/review-slice20-keyframes.md`
- `docs/review-slice21-full-audit.md`
- `docs/superpowers/plans/2026-06-24-audit-fixes.md`
- `docs/superpowers/plans/2026-06-24-audit-fixes-phase2.md`
- `docs/superpowers/plans/2026-06-24-audit-fixes-phase3.md`
- `docs/superpowers/plans/2026-06-24-audit-fixes-phase4.md`
- `docs/superpowers/plans/2026-06-25-audit-fixes-phase5-p0.md`

验证命令：`grep -L "闭环状态" docs/review-slice*.md docs/superpowers/plans/2026-06-2*-audit-fixes*.md`（无输出表示全部闭环）。

**需求文档 + 路线图 + AGENTS.md 同步**（版本号变更路径）：
- 先读取当前版本号：`AGENTS.md` 当前 V28（V25=切片34基线 → V26=切片35 → V27=切片36 → V28=切片37 v1.0 发布修订记录）。
- `CLAUDE.md` 同步 V28。
- 需求文档当前 V8 → V9（L-11 状态明确「v1.0 不实现，预留 v1.1+」；其他全部 ✅）。
- 路线图 `docs/superpowers/plans/README.md` 当前 V23（V20=切片34 → V21=切片35 → V22=切片36 → V23=切片37 v1.0 发布声明）。
- `spec/tasks/checklist` 全部勾选完成。

**CHANGELOG + LICENSE + 依赖审计**：
- 创建 `CHANGELOG.md`（v1.0 章节汇总切片 1-37 所有变更，按 Keep a Changelog 格式）。
- 创建 `LICENSE`（明确协议，建议 MIT 或私有声明，由用户决定）。
- 依赖审计：`go mod tidy` + `go list -m -u all` + `cd web && npm audit --omit=dev` + `npm outdated`，结果记录到 `docs/perf/dep-audit-v1.0.md`。

#### 3.2 tag v1.0 发布

**Step 1：最终全量测试**
- `go test ./... -short -count=1`（13 包）+ `cd web && npx vitest run`（≥310）+ `npx tsc -b` + `npm run build` + `npm run lint`（若有）全通过。

**Step 2：创建发布声明**
- 创建 `docs/superpowers/plans/2026-06-29-v1-release.md` 发布声明，含 release notes 章节（功能清单/性能基线摘要/已知限制/升级指南/后续路线 v1.1+）。

**Step 3：tag v1.0（详细命令序列）**
```
1. 确认在 main 分支：git checkout main && git pull
2. 提交发布声明：git add docs/superpowers/plans/2026-06-29-v1-release.md CHANGELOG.md LICENSE && git commit -m "docs: v1.0 发布声明+CHANGELOG+LICENSE"
3. 创建 annotated tag：git tag -a v1.0 -m "v1.0 发布：P0+P1+AI 完整版+性能优化+真机验证"
4. 推送：git push origin main && git push origin v1.0
5. 验证：git tag -l v1.0 && git show v1.0 --stat
```

#### 3.3 阶段 3 多 subagent 多维度审核循环（循环 B 最终轮）

并行调用 4 个 search subagent 做最终发布审核：
- **subagent A（文档完整性维度）**：所有文档闭环且一致。
- **subagent B（代码完整性维度）**：全量测试绿 + 无死代码 + 无未追踪 TODO 残留（AGENTS.md 已记录的预留 TODO 允许，如 `suggested_by_ai` 字段 TODO）。
- **subagent C（发布就绪维度）**：tag 信息正确 + 发布声明完整 + 版本号一致（AGENTS.md V28/需求文档 V9/路线图 V23）。
- **subagent D（回归维度）**：v1.0 tag 可独立构建运行（`git clone --branch v1.0 <repo>` 后 `docker compose up --build` 全功能可用）。

全部通过 + 测试绿 → v1.0 发布完成 → 同步文档 + 最终 commit。

## Impact

- **Affected specs**: 需求文档 §10 L-11 状态明确；路线图 README 切片 35-37。
- **Affected code**: 视审核结果而定，主要是 UX 打磨与性能基线脚本。
- **Affected docs**:
  - AGENTS.md/CLAUDE.md V26（切片 35+36）/V27（切片 37 v1.0 发布）。
  - `docs/perf/baseline-v1.0.md`、`docs/perf/realdevice-v1.0.md`、`docs/perf/dep-audit-v1.0.md`。
  - `docs/superpowers/plans/2026-06-29-v1-release.md`、`2026-06-29-v1-slice35-final-audit-ux.md`、`2026-06-29-v1-slice36-perf-baseline-realdevice.md`。
  - 性能脚本：`docs/perf/bench-midframe.go`、`web/perf/bench-render.ts`、`docs/perf/bench-zoom-max.go`、`docs/perf/verify-storage-quota.sh`、`docs/perf/bench-export.sh`、`web/perf/bench-touch.ts`（降级方案）。
  - 所有 `docs/review-slice*.md` + `docs/superpowers/plans/2026-06-2*-audit-fixes*.md` 闭环标注。
  - `CHANGELOG.md`、`LICENSE`（新建）。
- **No database migration**: 本阶段不修改数据库 schema。
- **No new features**: 本阶段不开发新功能，仅打磨与闭环。

## ADDED Requirements

### Requirement: v1.0 最终质量闭环
The system SHALL 通过多轮多维度 subagent 审核 + UX 打磨 + 性能量化基线 + 文档闭环，确保 v1.0 发布质量。

#### Scenario: 最终全面审核通过
- **WHEN** 5 个 subagent 并行审核全项目
- **THEN** 所有发现项修复并复审通过，全量测试绿

#### Scenario: UX 打磨完成
- **WHEN** 手机端触摸体验审视
- **THEN** 所有可点击元素 ≥ 44pt；错误提示统一 toast；加载态完善；可访问性达标；F-15 移动优先 UI 适配

#### Scenario: 性能量化基线建立
- **WHEN** 运行性能测试脚本
- **THEN** P-03 p95 < 300ms / P-04 < 16ms / P-05 最大缩放逐帧可见 / P-06 告警触发 / P-08 1080p 1 分钟数分钟内；基线文档可追溯

#### Scenario: 真机测试通过
- **WHEN** 用户通过 Tailscale 访问手机端（或降级方案 Playwright 模拟）
- **THEN** 触摸交互/性能感知/弱网降级/崩溃恢复/P-07 机型/P-09 双端全功能全部通过

#### Scenario: v1.0 发布
- **WHEN** 所有阶段完成
- **THEN** 文档闭环 + CHANGELOG + LICENSE + 依赖审计 + tag v1.0 + 发布声明

## MODIFIED Requirements

### Requirement: L-11 手机原生 App
原「预留后续」明确为「v1.0 不实现，预留 v1.1+」。

其他需求无修改。

## REMOVED Requirements

无。
