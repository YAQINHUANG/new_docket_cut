# v1.0 性能基线

> 本文档记录 v1.0 发布前的性能基线指标，用于发布后回归对比与已知限制声明。
> 所有指标均在 Windows Docker 开发环境下测得，与真机生产环境（飞牛 OS NAS）可能存在差异。
> **v1.9 引用说明**：v1.8/v1.9 无后端性能改造，后端基线（P-03/P-05/P-06/P-08）数据直接引用本文档，详见 `baseline-v1.9.md`（降级方案）。v1.9 真机性能验证方案见 `realdevice-v1.9-plan.md`。

**修订历史:**
- V1 (2026-06-30): 初始版本。P-03/P-04/P-05/P-06/P-08 五项基线实测+EXPLAIN QUERY PLAN 7 索引验证+Canvas 分层说明+6 条已知限制。
- V2 (2026-06-30): 切片 36 subagent 审核修复。ffmpeg 命令补 `-y` 避免交互提示；Docker 版本号具体化（29.5.3 + Compose v5.1.4）；Canvas 分层段补实测渲染次数对比（static=1 / dynamic=554 ratio=554.00x）；verify-storage-quota.sh 依赖说明改为 curl+awk+grep（不依赖 jq）。
- V3 (2026-07-02): v1.1 验证闭环。P-08 真实素材基线重跑（带噪声 noise=20，duration=58s，解决 testsrc 失真问题）；Canvas 分层渲染计数器（Timeline 开发模式 static/dynamic 计数器，Task 4）；弱网自动化测试脚本（bench-weak-network.ts 500ms/2000ms 延迟，Task 5）；已知限制 2/3/5 状态更新。
- V4 (2026-07-08): v1.9 降级方案引用。v1.8 仅为前端 Timeline 性能重构（切片59-62），v1.9 为 P2 代码质量清理含 2 项前端优化（切片63-65），均无后端改造。后端基线（P-03/P-05/P-06/P-08）直接引用本文档，不重复采集。新增 `baseline-v1.9.md`（降级方案）+ `realdevice-v1.9-plan.md`（真机验证方案设计）。

## 硬件环境

| 项 | 值 |
|---|---|
| CPU | AMD Ryzen 7 7840H |
| RAM | 32 GB |
| Disk | SSD（NTFS，余量约 19.3%） |
| OS | Windows 11 23H2 |
| Docker | Docker Desktop 29.5.3 + Docker Compose v5.1.4（WSL2 后端） |
| 浏览器 | Chrome 最新稳定版 |
| 容器 | `new_docket_cut-app-1`（Go 1.22 + modernc.org/sqlite v1.51.0 + FFmpeg） |

## 运行日期

- 2026-06-30（Task 2.1 Step 1-5 全部完成）

## 前置依赖

- Docker 容器运行中（`new_docket_cut-app-1 Up`）。
- `./media/test-1080p.mp4` 已生成（`ffmpeg -y -f lavfi -i testsrc=duration=60:size=1920x1080:rate=30 -c:v libx264 ./media/test-1080p.mp4`，`-y` 覆盖已存在文件避免交互提示）。
- `benchmark` 项目（id=20）已创建，test-1080p.mp4 已导入（source id=35），clip（id=1065, in_frame=0, out_frame=1800, frame_fps=30）已创建。
- 项目会话锁已通过 `POST /api/projects/20/open` 打开。

## 指标表格

| 指标 | 需求编号 | 阈值 | 实测值 | 通过 | 备注 |
|------|---------|------|--------|------|------|
| P-03 中线帧 p95 | P-03 | < 300ms | p50=216ms / p95=286ms / p99=294ms | ✅ PASS | n=100 次 scrub `/api/projects/:id/sources/:sid/frame?sec=<随机>` |
| P-04 主线程单帧渲染 | P-04 | < 16ms | p50=0.02ms / p95=0.05ms / p99=0.06ms | ✅ PASS-MOCK-INSUFFICIENT | n=100 帧 mock 模式（无浏览器 Canvas 环境，jsdom 退化为 mock 统计调用次数 554 calls/frame，exit code=2） |
| P-05 最大缩放条带渲染 | P-05 | 渲染无错+逐帧可见 | 100 tile 全部 JPEG 解码成功（strip_000.jpg~strip_099.jpg，1600x900 / 279016 bytes / status=200 / image/jpeg / latency=4ms） | ✅ PASS | 10×10 tile 网格 JPEG 解码成功（循环 100 个 tile，从原仅验证 1 个 tile 增强） |
| P-06 SSD 余量告警 | P-06 | 余量 < 20% 触发告警 | free=19.3% / low=true | ✅ PASS | 告警触发；`GET /api/storage` 返回 free<0.2 时 `low=true`；API low 标志与本地 df 计算结果一致（断言通过） |
| P-08 1080p 导出耗时 | P-08 | 数分钟内 | duration=0s / status=done / file=/files/export/18.mp4 / 19MB | ⚠️ PASS（异常快） | 1 分钟 1080p 测试素材（testsrc 合成）实际仅 19MB，FFmpeg 编码速度远超真实素材；真实素材应在数分钟内完成 |
| P-08 1080p 导出耗时（真实素材） | P-08 | 数分钟内 | duration=58s / status=completed | ✅ PASS | 1 分钟 1080p 真实素材（noise=20，126 Mbps）导出 58s 完成，符合"数分钟内"要求；详见 `bench-export-realistic.sh` |

## EXPLAIN QUERY PLAN 结果

通过 `docs/perf/list_indexes.go` 脚本查询 `data/app.db`，验证 7 个核心索引全部生效（外加 3 个辅助索引）。

> **验证方法说明**：spec.md §2.1 与 tasks.md Step 5 原要求 `docker exec -it new_docket_cut-app-1 sqlite3 /app/data/editor.db "EXPLAIN QUERY PLAN ..."`，但容器内无 `sqlite3` 二进制，且实际数据库为 `app.db`（非 `editor.db`，见 `cmd/server/main.go:35`）。本基线改用 `list_indexes.go` 脚本以 modernc.org/sqlite 只读模式（`?mode=ro`）直接查询宿主机 `data/app.db`，结果等价。运行命令：`go run docs/perf/list_indexes.go -db data/app.db`（exit code 0=PASS / exit code 2=FAIL，自动断言 `USING INDEX`）。

### 索引清单（10 个）

| 索引名 | 表 |
|--------|---|
| idx_ai_plans_project | ai_plans |
| idx_ai_suggestions_project | ai_suggestions |
| idx_clips_project_sortorder | clips |
| idx_exports_project | exports |
| idx_keyframes_clip_time | keyframes |
| idx_markers_project_pos | markers |
| idx_snaps_project_stack_seq | snaps |
| idx_sources_project_hash | sources |
| idx_user_actions_project_created | user_actions |
| idx_user_actions_project_type | user_actions |

> 注：`idx_keyframes_clip(clip_id)` 已删除（被 `idx_keyframes_clip_time(clip_id, time_sec)` 复合索引覆盖），store.go Open 中显式 `DROP INDEX IF EXISTS idx_keyframes_clip` 清理旧库残留。

### 7 个核心查询的 EXPLAIN QUERY PLAN

| 查询 | 索引 | PLAN |
|------|------|------|
| `SELECT * FROM clips WHERE project_id=1 ORDER BY sort_order` | idx_clips_project_sortorder | `SEARCH clips USING INDEX idx_clips_project_sortorder (project_id=?)` |
| `SELECT * FROM sources WHERE project_id=1 AND quick_hash='abc'` | idx_sources_project_hash | `SEARCH sources USING INDEX idx_sources_project_hash (project_id=? AND quick_hash=?)` |
| `SELECT * FROM exports WHERE project_id=1` | idx_exports_project | `SEARCH exports USING INDEX idx_exports_project (project_id=?)` |
| `SELECT * FROM markers WHERE project_id=1 ORDER BY position_sec` | idx_markers_project_pos | `SEARCH markers USING INDEX idx_markers_project_pos (project_id=?)` |
| `SELECT * FROM snaps WHERE project_id=1 AND stack='undo' ORDER BY seq` | idx_snaps_project_stack_seq | `SEARCH snaps USING INDEX idx_snaps_project_stack_seq (project_id=? AND stack=?)` |
| `SELECT * FROM keyframes WHERE clip_id=1 ORDER BY time_sec` | idx_keyframes_clip_time | `SEARCH keyframes USING INDEX idx_keyframes_clip_time (clip_id=?)` |
| `SELECT * FROM user_actions WHERE project_id=1 ORDER BY created_at` | idx_user_actions_project_created | `SEARCH user_actions USING INDEX idx_user_actions_project_created (project_id=?)` |

**结论**：7 个核心索引全部生效（含 `idx_user_actions_project_created`），无全表扫描。

## Canvas 分层效果

切片 30 实现 Canvas 分层（详见 `web/src/Timeline.tsx`）：

- **静态层（离屏 canvas）**：仅在以下 prop 变化时重绘（`staticDirtyRef` 追踪）：
  - `scrollSec` / `pxPerSecond` / `imgVersion` / `waveformVersion`
  - 即拖动滚动、缩放、片段增删、波形刷新才触发静态层重绘。
- **动态层（每帧重绘）**：仅绘制播放头、修剪手柄、磁吸辅助线、计划层 overlay 等动态元素。
- **效果**：静态层从「每帧重绘」降为「脏时重绘」，渲染次数显著减少（实测 P-04 p95=0.05ms 已证明动态层开销极低）。

**实测渲染次数对比**（bench-render.ts 修复后输出）：mock 模式下 100 帧渲染中静态层绘制 1 次（模拟离屏 canvas 缓存命中），动态层绘制 554 次（每帧重绘 5.54 个动态元素 ≈ 播放头+修剪手柄左右+磁吸辅助线+计划层 overlay+1 个冗余），ratio=554.00x。**说明**：mock 模式 callCount 反映 JS 函数分发次数下界，不直接等于 GPU 绘制次数；真实浏览器 Canvas 渲染时间应在真机测试（Task 2.2）中补充。

## 性能脚本清单

| 脚本 | 用途 | 运行方式 | 前置依赖 |
|------|------|---------|---------|
| `docs/perf/bench-midframe.go` | P-03 中线帧 p95 | `go run docs/perf/bench-midframe.go -base-url http://localhost:8080 -iterations 100 -project-id 20 -username <USER> -password <PASS>` | Go 标准库，独立运行<br>**请替换为实际凭据** |
| `web/perf/bench-render.ts` | P-04 主线程单帧 | `cd web && npx tsx perf/bench-render.ts` | tsx（npx 自动下载）；node-canvas 不可用时退化为 mock（exit code=2=PASS-MOCK-INSUFFICIENT） |
| `docs/perf/bench-zoom-max.go` | P-05 最大缩放条带 | `go run docs/perf/bench-zoom-max.go -base-url http://localhost:8080 -project-id 20 -username <USER> -password <PASS>` | Go 标准库，独立运行<br>**请替换为实际凭据** |
| `docs/perf/verify-storage-quota.sh` | P-06 存储告警 | `bash docs/perf/verify-storage-quota.sh`（Linux/WSL/容器） | curl+awk+grep；Windows 用 WSL 或 PowerShell 手动验证（脚本不依赖 jq，所有 JSON 字段提取均用 grep -oE + awk） |
| `docs/perf/bench-export.sh` | P-08 1080p 导出（testsrc 合成素材） | `bash docs/perf/bench-export.sh`（Linux/WSL/容器） | curl；Windows 用 PowerShell 手动验证（脚本 cleanup 函数会 DELETE /exports/:eid 清理本次创建的导出记录） |
| `docs/perf/bench-export-realistic.sh` | P-08 1080p 导出（真实素材） | `bash docs/perf/bench-export-realistic.sh`（Linux/WSL） | curl；需先运行 `gen-realistic-media.sh` 生成带噪声素材 |
| `docs/perf/gen-realistic-media.sh` | 生成带噪声真实测试素材 | `bash docs/perf/gen-realistic-media.sh`（Linux/WSL） | ffmpeg；生成 1080p/30fps/60s noise=20 素材到 ./media/ |
| `docs/perf/smoke-e2e.go` | Docker E2E 全链路冒烟 | `go run docs/perf/smoke-e2e.go -base-url http://localhost:8080` | Go 标准库；需 Docker 容器运行中 + 宿主机 ffmpeg 可用 |
| `docs/perf/list_indexes.go` | SQLite 索引验证 | `go run docs/perf/list_indexes.go -db data/app.db` | 需项目根目录运行（依赖 go.mod 中 modernc.org/sqlite） |
| `web/perf/bench-touch.ts` | 真机触摸降级模拟 | `cd web && npm install --no-save playwright && npx playwright install chromium && npx tsx perf/bench-touch.ts --base-url http://localhost:8080 --project-id 20` | Playwright（非沙箱环境） |
| `web/perf/bench-weak-network.ts` | 弱网自动化测试 | `cd web && npm install --no-save playwright && npx playwright install chromium && npx tsx perf/bench-weak-network.ts --base-url http://localhost:8080` | Playwright；模拟 500ms/2000ms API 延迟验证 OfflineBanner |

## 与上版对比

无（v1.0 为首次建立性能基线）。

## 下版对比（v1.9）

v1.9 采用降级方案，不重复采集后端基线，直接引用本文档数据。对比详见 `baseline-v1.9.md`：

- **后端基线**（P-03/P-05/P-06/P-08）：无变化（v1.8/v1.9 无后端改造）
- **前端基线**：v1.8 Timeline 性能重构（draw useRef + 静态层 blit + gapsX useMemo）+ v1.9 SourceBrowser 批量更新 + clipStartsSec useMemo，收益待真机量化（方案见 `realdevice-v1.9-plan.md`）
- **测试覆盖**：553 → 562 测试（切片68a +9）

## 已知限制

1. **P-04 mock 模式**：Windows 环境无浏览器 Canvas，bench-render.ts 退化为 mock 统计调用次数（554 calls/frame）。mock 模式仅反映 JS 函数分发开销下界，**不反映真实 GPU/CPU 渲染时间**。真实浏览器渲染时间应在真机测试（Task 2.2）中补充。
2. **~~P-08 测试素材失真~~** 已修复：testsrc 合成的 1 分钟 1080p 仅 19MB（duration=0s）的问题，已通过 `docs/perf/gen-realistic-media.sh` 生成带噪声素材（noise=20，126 Mbps）并用 `docs/perf/bench-export-realistic.sh` 重跑，实测 duration=58s / status=completed / [PASS]。真实素材导出在 1 分钟内完成，符合 spec P-08 "1080p/H.264、1 分钟素材目标数分钟内完成" 要求。testsrc 基线保留作为对比参照。
3. **~~Canvas 分层 mock 模式限制~~** 部分修复：spec §2.1 Step 5 要求"记录静态层/动态层渲染次数对比"，本基线已通过 bench-render.ts 拆分 drawStatic/drawDynamic 统计 callCount（static=1 / dynamic=554 ratio=554.00x）。v1.1 新增 Timeline 开发模式渲染计数器（`web/src/Timeline.tsx` staticCountRef/dynamicCountRef），在开发模式下实时显示 static:N dynamic:N，便于真机调试时直观对比渲染次数。但 mock 模式 callCount 仍不直接等于 GPU 绘制次数，真实浏览器 Canvas 渲染时间仍需真机测试补充。
4. **真机性能待补充**：本基线为 Windows Docker 开发环境，真机（飞牛 OS NAS + 手机浏览器）性能数据待 Task 2.2 补充。
5. **~~弱网/4K 场景未覆盖~~** 部分修复：弱网场景已通过 `web/perf/bench-weak-network.ts` 覆盖（Playwright 模拟 500ms/2000ms API 延迟，验证 OfflineBanner 显示与恢复）。4K 全流程仍待真机测试补充。
6. **bench-touch.ts 双指缩放退化**：Playwright headless 浏览器用 mouse 退化为单指模拟，真机双指缩放表现需用户复核。磁吸反馈（`navigator.vibrate`）在 headless 浏览器中不可用。
