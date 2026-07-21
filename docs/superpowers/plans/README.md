# 实施计划路线图

手机远程视频剪辑系统按"走路骨架优先"分 6 个可独立验证的切片推进。每份计划都能产出可运行、可真实浏览器验证的软件。

**对应需求:** `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V10

**修订历史:**
- V54 (2026-07-21): **v5.22** v5.21 V113/V114 已闭合项验证 + NEW-5 PERF-5 文档闭合 + 5 维度对抗审核 + 文档同步：依据 `docs/agent-prompt-v5.22.md` 实施。**任务范围动态调整**：原任务 28 项（1 P1 + 22 P2 + 5 测试 + 4 文档）中 27 项已在 v5.21 V113/V114 commit 中实际处理完毕（V113/V114 在 v5.21 主报告定稿后增量闭合），v5.22 范围调整为 3 项：(1) NEW-5 PERF-5 文档闭合 `docs/perf/abortcontroller-cpu-benchmark.md`（v5.20 setTimeout vs v5.21 AbortController CPU 占用对比，分阶段量化分析 + Chrome DevTools 实测方法论，改善 ~666x）；(2) 5 维度并行对抗审核 V113/V114 实际改动；(3) 文档同步。**5 维度对抗审核结果**：0 P0 / 1 P1 / 9 P2（去重后）。**P1 就地修复**：V5.22-DOC-1 文档同步缺口（CHANGELOG `[v5.22]` 段 + AGENTS/CLAUDE V115 + 路线图 V54）。**P2 就地修复**：V5.22-PWA-1 sw.js `CACHE_NAME` 升级 v5.21→v5.22-pwa-20260721 + `pwa.test.ts` `allowedPrefixes` 追加 `v5.22-pwa-`。**8 项 P2 defer v5.23**：SEC-22-1（DBExecForTest 生产二进制泄漏）/ P2-NEW-1（maxIterations 边界日志消息误导性）/ P2-NEW-2（panic 路径错误处理不一致）/ PERF-5-DOC-1（NEW-5 文档 §2.1 vs §2.3 内部一致性）/ PERF-TEST-1（10010 条记录 INSERT 性能优化）/ P2-TC-22-1（边界 = 500 截断测试）/ P2-TC-22-2（TC-5 fake timer 反向断言）+ 1 项已合并去重。**NEW-1 P1 闭合验证**：路线图历史段 V42-V53 重命名为 V4-42~V4-53（V53 已实施）+ 分隔标题「### 历史路线图（v4.5-v5.6 持续审查，已归档）」+ grep 全 `docs/` 目录验证无断链。**V113/V114 已闭合项验证**：v5.21 原任务 28 项中 27 项已实施并验证（5 项 SEC + 6 项 P2 + 3 项 PERF + 5 项 P2-TC + 4 项 NEW-2/3/4 + 4 项文档同步 = 27 项），剩余 NEW-5 由 v5.22 闭合。**PWA**：sw.js `CACHE_NAME` v5.21→v5.22-pwa-20260721 + pwa.test.ts `allowedPrefixes` 追加 v5.22-pwa-。5 份分维度对抗审核报告 `docs/review-v5.22-adversarial-*.md` + 主报告 `docs/review-v5.22-report.md`。CHANGELOG `[v5.22]`；AGENTS/CLAUDE V115；路线图 V54。非目标：resume / 动态超时 / 仅失败筛选 / L-11 APK 真机构建 / 削弱 P-06 / 重新审核 v5.20/v5.21 已闭合 P0/P1 项 / v5.21 报告中已标记「可接受现状」或「N/A」的项。勿提交 cookies.txt；勿向 5555 推送 apk 安装。
- V53 (2026-07-21): **v5.21** v5.20 P2 收尾 + 测试覆盖补全 + 文档对齐 + 5 维度对抗审核 + 真机测试：依据 `docs/agent-prompt-v5.21.md` 实施。**A. 代码 P2 收尾 5 项**：CORR-8 shutdown 跟踪 `runAIPlanGeneration` goroutine（`aiPlanWg sync.WaitGroup` + `goAIPlanGeneration` helper + `Shutdown` 时 `aiPlanWg.Wait()` 与 `WaitBackgroundTimeout(30s)` 串联 + `shutdownCtx.Err()` 检查跳过关库后写入）+ SEC-4+PERF-3 ai_plans 表清理（`CleanupOldAIPlans(keepDays)` 分批 LIMIT 100 + `idx_ai_plans_status_created` 索引 + `main.go` 启动期调用 + `POST /api/storage/cleanup-ai-plans` 端点 `keep_days` 范围校验 [0, 365] + `DBExecForTest` 测试辅助）+ SEC-6 `getAIPlanStatusHandler`/`getAIPlanLightweightStatusHandler` 在 `projectBelongsToUser` 后调用 `refreshSessionLock` 与 `listClips` 轮询惯例对齐 + PERF-4 轻量 status 端点 `GET /api/projects/:id/ai-plans/:pid/status`（仅 `{status, last_error?}` < 100 字节 + `Cache-Control: no-store`，保留原端点兼容 v5.20 客户端，前端轮询改用轻量端点完成时再调原端点获取 plan_json）+ PERF-7 前端轮询 `setTimeout` 改用 `AbortController`（`aiPlanAbortRef` 三重保护 + `signal.addEventListener("abort")` 立即 clearTimeout + resolve 中止 sleep + unmount 立即 abort 不等 2s）。**B. 测试覆盖补全 10 项 TC-3~TC-12**：TC-3 retry_count 端到端 / TC-4 sendcmd outTime 截断 / TC-5 轮询 2min 超时 / TC-6 轮询强断言 / TC-7 静默跳过修复 / TC-8 启动恢复 / TC-9 marshal panic / TC-10 unauth 401 / TC-11 final status pending / TC-12 unmount 防泄漏加强。后端新增测试 ≥ 6 个（ai_plan_cleanup_test 4 + ai_plan_status_endpoint_test 3 + ai_plan_session_lock_test 2 + ai_plan_shutdown_test 2）+ 前端新增/改造测试 ≥ 4 个（EditorPage mock 改造 4 + PERF-7 新测试 1）。**C. 文档对齐 10 项 DRIFT-6~DRIFT-15**：spec §Testing Strategy 测试清单 / spec §Code Style `jobContext(90s)` / CHANGELOG+AGENTS goroutine 内 `log.Printf` vs handler 内 `logInternalError` / spec §Success Criteria `< 1s` / AGENTS+CLAUDE V111 描述统一 / 需求文档 L-06 末尾补注 v5.20 异步 + v5.21 轻量端点 + 清理 / CHANGELOG `[v5.21]` 三句中文文案 / spec 前端 `last_error` 模板字符串 / plan §3 Task 3 行号 / plan §8 轮询 2s+2min 补注。**PWA**：sw.js CACHE_NAME v5.20→v5.21-pwa-20260721 + pwa.test.ts allowedPrefixes 追加 v5.21-pwa-。全量验证 Go 13 包 ok + 前端测试全绿 + tsc 零错误 + vite build + Docker smoke 7 步全 PASS（login / projects / POST ai-plans/generate 202 / GET status / Cache-Control 头 / cleanup-ai-plans 端点 / export cancel 404）+ 浏览器真机抽查 5 项全 PASS（AI 计划流程 / 超时路径 / unmount 防泄漏 / 存储清理 / 导出未回归）。5 份分维度对抗审核报告 `docs/review-v5.21-adversarial-*.md` + 主报告 `docs/review-v5.21-report.md`。CHANGELOG `[v5.21]`；AGENTS/CLAUDE V112；路线图 V53。非目标：resume / 动态超时 / 仅失败筛选 / L-11 APK 真机构建 / 削弱 P-06 / 重新审核 v5.20 已闭合 P0/P1 项 / CORR-3/4/6/9/10/11 + SEC-3/5 + PERF-5/8 + CORR-7 文案。勿提交 cookies.txt。
- V52 (2026-07-20): **v5.20** P2-Perf-1 `generateAIPlanHandler` 异步任务化 + 5 维度对抗审核 P0/P1 修复 + P2-TC-5/P2-TC-11 测试补全：依据 v5.19 主报告 §11 下一步建议实施。**P2-Perf-1** 解决同步阻塞 gin worker 65s 性能瓶颈——store 层新增 `CreateAIPlanWithStatus`/`UpdateAIPlanResult`/`RecoverStaleGeneratingPlans`/`CountActiveGeneratingPlans`（PERF-2 并发上限）；API 层 `generateAIPlanHandler` 改为预创建记录→预检并发→返回 202+`{id,status:'generating'}`→后台 goroutine 调 LLM（含 `defer recover()` panic 兜底 + `jobContext(90s)` + LLM 错误截断 500 字符 SEC-2）+ 新增 `GET /api/projects/:id/ai-plans/:planId` 状态查询（含 `Cache-Control: no-store` PERF-1）；`applyAIPlanHandler`/`rejectAIPlanHandler` 新增 generating 守卫返回 409（CORR-7/CORR-12）；`main.go` 启动期 `RecoverStaleGeneratingPlans` 升级残留 generating→failed + last_error='程序异常中断，请重试'；前端 `EditorPage.tsx` POST + 2s 轮询 + **2min 整体超时**（LLM 实测 65s + 容错）+ `aiMountedRef`/`aiPlanPollId` 守卫。**对抗审核 P0/P1 修复**：P0 补 `defer recover()` + 测试；P1 PERF-1/PERF-2/CORR-7/CORR-12/SEC-2/TC-1/TC-2/DRIFT-5 + DRIFT-2/3/4 文档对齐。**P2-TC-11** v5.15.1 retry_count 短路路径回归测试 + **P2-TC-5** 关键帧 sendcmd 截断测试。前端 EditorPage.test.tsx 3 个 fake timer 轮询测试修复 5s 超时（`useFakeTimers` 仅在 `advanceTimersByTimeAsync` 期间启用，`waitFor` 前切回 real timers）。PWA sw.js CACHE_NAME v5.19→v5.20-pwa-20260720 + pwa.test.ts allowedPrefixes 追加 v5.20-pwa-。规格 `docs/superpowers/specs/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` + 计划 `docs/superpowers/plans/2026-07-20-v5.20-p2-perf-1-ai-plan-async.md` + 5 份分维度对抗审核报告 `docs/review-v5.20-adversarial-*.md`。全量验证 Go 13 包 ok + 前端 778 passed / 36 files + tsc 零错误 + vite build 59 modules 250ms + Docker smoke（login 200 + projects 200 + POST ai-plans/generate 202）；CHANGELOG `[v5.20]`；AGENTS/CLAUDE V111。非目标：resume / 动态超时 / 仅失败筛选 / L-11 APK 真机构建 / 剩余 13 项 P2 defer。勿提交 cookies.txt。
- V51 (2026-07-20): **v5.19** 持续审查第 25 轮 4 维度对抗性深度复审：依据 `docs/superpowers/audit-checklist.md` §2 22 项 checklist，对 L-05/L-06/L-07 AI / 关键帧 / markers / 时间线核心 + v5.14-v5.18 改动做安全/正确性/性能/测试覆盖 4 维度并行审核。**0 P0 / 2 P1（均已修复 + 回归测试）/ 20 P2（5 项就地修复，15 项 defer v5.20）**。P1-1 `cancelExportByID` close race（移入 exportMu 锁内）+ `TestExportCancelConcurrentNoPanic`；P1-2 PWA `CACHE_NAME` 漂移 13 版本（v5.6→v5.19）+ pwa.test.ts 防漂移。4 份分维度报告 + 主报告 `docs/review-v5.19-report.md`；CHANGELOG `[v5.19]`；AGENTS/CLAUDE V110。非目标：resume / 动态超时 / 仅失败筛选 / L-11 APK 真机构建。勿提交 cookies.txt。
- V50 (2026-07-20): **v5.18.1** v5.18 对抗性短审 + v5.19 任务规划：代码/文档/UI 三维度审核 **0 P0/P1/P2**；需求 O-08 无 drift；全量验证 Go 13 包 + 前端 774 测试 + tsc + build + Docker smoke 全 PASS；产出 `docs/review-v5.18-report.md` + `docs/agent-prompt-v5.19.md`（持续审查第 25 轮：4 维度对抗性深度复审，重心 AI 模块 + 时间线编辑核心 + 关键帧动画 + markers）。非目标：未改业务逻辑、未实现 resume、未提交 `cookies.txt`。
- V49 (2026-07-20): **v5.18** O-08 跨项目粘贴 flake 加固：测试剪切前等 sources 含 `quick_hash`；`handlePasteCrossProject` 空 hash 按 sourceId 回退解析；回归测试。规格 `2026-07-20-v5.18-o08-paste-flake.md` + `agent-prompt-v5.18.md`。非目标：resume / 动态超时 / 仅失败筛选。
- V48 (2026-07-20): **v5.17.1** 进度梳理 + 对抗性短审：旧审查文档「下一阶段=resume POC」加 superseded/结案注脚；ExportedList「回退编辑」中文化；代码导出路径 0 P0/P1。下一阶段仍：与 resume 无关的其他 backlog（长视频反馈后再评估可选 POC）。详见 `review-v5.17.1-progress.md`。
- V47 (2026-07-20): **v5.17** 用户确认锁定：跳过 resume — **No-Go 生产开启**；本轮及当前阶段跳过代码 POC；规格 V2 / CHANGELOG / review 状态已确认；§8 未获单独批准前不实现。下一阶段：与 resume 无关的其他 backlog（长视频反馈后再评估可选 POC）。
- V46 (2026-07-20): **v5.17** resume 预研闭环：可行性规格 `2026-07-20-v5.17-export-resume-poc.md`；结论 **不推荐生产开启、本轮不做代码 POC**；Docker 基线冒烟 `review-v5.17-docker-e2e.md`；审查 `review-v5.17-report.md` / adversarial。**用户确认见 V47。**
- V45 (2026-07-20): **v5.16.1** 验收复审：文档债（需求 6 Tab + P-07 编号分叉）+ 取消日志措辞；无新 P0/P1。下一阶段仍 **v5.17**。详见 `review-v5.16.1-report.md`。
- V44 (2026-07-20): **v5.16** 已实现并 Docker 真机验收：WS 导出进度（`pubExportProgress` + ExportPage 订阅 + 轮询退避）+ 失败「查看详情」+ ExportedList 历史字段 + stalled 可交互（取消二次确认）。后端动态超时 / 历史「仅失败」筛选按批准规格不做。下一阶段 **v5.17**：resume POC（按需）。详见 `2026-07-20-v5.16-export-ws-history.md` + `review-v5.16-*`。
- V43 (2026-07-20): v5.15.1 Docker 全量复验通过（含真实 export cancel→cancelled）+ 前端 2 处 disabled-click flake 加固；对抗性复审无新 P0/P1，新增 P2 关机误标 cancelled / cancel 日志 auto-cancel。下一阶段仍为 **v5.16**。
- V42 (2026-07-20): 补录 v5.14 预研 / v5.15 MVP / v5.15.1 对抗性修复。下一阶段 **v5.16**：WS 推送完善（主推送+轮询退避）+ 动态超时 + 导出历史列表 UI；resume POC 仍属 v5.17（见 `2026-07-20-v5.14-p07-export-cancel-recovery-research.md` §11.2）。
- V1 (2026-06-02): 初始路线图。切片 1 已实现并验证；切片 2–6 计划已撰写。
- V2 (2026-06-24): 更新切片 2-6 状态为已实现；补录切片 7-10（分组/第二轮功能/项目管理/秒轴改造）；新增切片 11-12（审核修复两阶段）。
- V3 (2026-06-25): 补录切片 14（审核修复第四阶段：遗留问题修复）；新增切片 13（审核修复第三阶段 TDD）。
- V4 (2026-06-25): 补录切片 15（第五阶段：导出帧权威+需求文档术语修复）。
- V5 (2026-06-25): 新增切片 16（P1 第一批：调速持久化+音量/静音+批量删除）。
- V6 (2026-06-25): 切片 16 已实现并审核通过；新增切片 17（P1 第二批：调色+音频淡入淡出+模糊背景）。
- V7 (2026-06-25): 切片 17 已实现并审核通过；新增切片 18（P1 第三批：定格+倒放+标记点）。
- V8 (2026-06-25): 切片 18 已实现并审核通过；clips 表扩展 reverse 字段+新增 markers 表；审核修复 listMarkers 信封解析/DeleteMarker 鉴权/freezeHandler 帧重叠/blur 背景 reverse/flushTransform/乐观回滚。
- V9 (2026-06-25): 新增切片 19（P1 第四批：音频波形显示+手机本地上传）。
- V10 (2026-06-25): 切片 19 已实现并审核通过；sources 表扩展 waveform_path 列；审核修复波形坐标系裁取/上传大小限制/PCM -vn/上传按钮 disabled/失败文件清理。
- V11 (2026-06-25): 新增切片 20（P1 第五批：关键帧动画）。
- V12 (2026-06-25): 切片 20 已实现并审核通过；新增 keyframes 表；审核修复调速时间基准/Undo/Redo 关键帧恢复/API 归属校验/sendcmd 清理/split/duplicate 关键帧转移/easing 白名单。
- V13 (2026-06-25): 切片 21 全量审核：后端11包+前端24组件代码审核(发现后端5高危/6中危/7低危、前端1高危/5中危/7低危，详见 docs/review-slice21-full-audit.md)；Docker API 冒烟+Go单测+前端154测试+tsc+build 全通过；Ollama qwen3-vl:4b 多模态评估；同步 CLAUDE.md。
- V14 (2026-06-25): 切片 22 P0 高危修复：F1 调速播放头补偿/B3-B5 Undo/Redo 事务化/B2 重命名导出文件/B1 复制项目数据/F2 frame_fps 推广；Go11包+前端157测试通过，subagent 审核无回归。
- V15 (2026-06-25): 切片 23 P1 中危修复：B6/B7/B8/B9/B10/B11/B15 后端7项 + F3/F4/F5/F6 前端4项；Go11包+前端157测试通过，subagent 审核无回归。
- V16 (2026-06-25): 切片 24 P2 低危修复：B12/B14/B16/B17/B18 后端5项 + F8/F9/F10/F11/F12/F13 前端6项（B13 确认 Phase1 已修）；Go11包+前端157测试通过，subagent 审核无回归。审核修复全部完成（30项）。
- V17 (2026-06-25): 切片 25 L-07 AI操作日志基础：user_actions表+12个handler埋点+2API+ActionSummaryPanel组件+5测试；Go11包+前端162测试通过，subagent审核通过。
- V18 (2026-06-25): 切片 26 多轮审核打磨修复：后端中危3项+低危4项+前端中危5项(含advancePerTick/stepSec调速修复)+低危3项+补充测试3个(前端163)；同步文档(已完成功能+组件位置+P0计数修正30项)。Go11包+前端163测试通过，多轮subagent审核通过。
- V19 (2026-06-29): 回填切片 27-33 状态为已完成。切片 27（P0前置审核修复+循环B四轮打磨，AGENTS.md V19）；切片 28（L-06 AI 策略计划生成，V20）；切片 29（L-05 AI 学习剪辑策略，V21）；切片 30（L-07 完整版+性能优化，V22）；切片 31-32（真机验证+P0 首版核心功能补齐，V23）；切片 33（P2 低危打磨项批量修复，V24）。Go13包+前端293测试通过。L-05/L-06/L-07 全部完成，仅 L-11 手机原生 App 预留后续。
- V20 (2026-06-29): 切片 34 V24全量审核+P0/P1修复收尾：4维度subagent并行审核发现前端2高危+6中危+后端3低危打磨+文档7必须修复。前端修复 H-1（Timeline mountedRef StrictMode）/H-2（EditorPage 26处useCallback加online依赖）/M-1~M-6（PreviewPlayer seekResume闭包/SourceBrowser browse竞态/ActionSummaryPanel ResizeObserver守卫/ExportPage双击防导出/Timeline scrollSecRef/propsRef）；后端打磨 importBatch refreshSessionLock/trimHandler clipEffectiveFPS/WS OriginPatterns 注释；.gitignore 补 login.json 等敏感文件；文档同步8项（CLAUDE.md V24/需求文档 V8 状态/路线图 README/next-phase-roadmap 归档/tasks+checklist 勾选回填/review-slice19 闭环/review-slice20 移位）；恢复被误删39测试+新增18测试。Go13包+前端310测试+tsc+build 全绿。
- V21 (2026-06-29): 切片 35 最终全面审核+UX打磨（阶段8 v1.0关闭验收第1阶段）：5维度subagent并行审核（后端安全/前端正确性/功能完整性/性能/文档一致性）发现 serveFile _480.mp4 归属校验绕过（P0）已修复；UX打磨12个文件修复（app.css select全局规则+OfflineBanner role=alert+AISuggestionBubble ×按钮触摸命中区+ClipToolbar/GroupToolbar title+Timeline 移除confirm+SourceBrowser alert→onError+SourceLibrary loading state+StatusToasts window.prompt→内联输入框+ExportedList/ProjectsPage window.confirm→二次点击确认3秒复位+EditorPage 传递online/onError prop）；循环B 4维度subagent审核（UX/正确性/性能/测试覆盖）发现5 P1+5 P2必修已全部修复+循环B复审2 subagent发现P0遗漏+P1遗漏已修复；新增16 TDD测试；Go13包+前端364测试+tsc+build全绿。
- V22 (2026-06-30): 切片 36 性能量化基线+真机测试降级方案（阶段8 v1.0关闭验收第2阶段）：5项性能基线脚本实测达标（P-03 中线帧 p95=286ms<300ms / P-04 主线程单帧 p95=0.05ms<16ms mock 模式 / P-05 最大缩放条带 100 tile JPEG 解码成功 / P-06 SSD 余量告警 free=19.3% low=true + API low 与本地 df 一致 / P-08 1080p 导出 testsrc 19MB 异常快）；SQLite 7 个核心索引通过 list_indexes.go 自动断言 USING INDEX 全部生效（11 个索引清单）；Canvas 分层说明（静态层 staticDirtyRef 脏标记 + 动态层每帧重绘，实测 P-04 p95=0.05ms 远低 16ms 阈值）；真机测试降级方案 bench-touch.ts（Playwright headless Chromium iPhone 14 视口 390x844 + 动态 import + domcontentloaded 避免 networkidle 死锁 + spec §2.2 偏差说明修剪手柄无法 headless 模拟）；6 条已知限制（P-04 mock 模式不反映真实渲染 + P-08 testsrc 素材失真 + Canvas 分层未实测渲染次数 + 真机性能待补充 + 弱网/4K 未覆盖 + bench-touch 双指退化）；4 维度 subagent 审核循环（性能/正确性/兼容性/文档）发现 13 P1+27 P2 全部修复（7 个脚本文件代码缺陷）；Go13包+前端364测试+tsc+build 全绿。
- V23 (2026-07-01): 文档一致性审核修复：路线图表格补切片36行+汇总文字更新为"切片7-36"+L-11状态明确为"预留 v1.1+"。
- V24 (2026-07-01): 切片37 v1.0 发布：P0+P1+P2 修复收尾(闭包陈旧/relink fps 基准/AI 范围校验/rAF 节流/除零防护/P2 打磨19项)；8份审核报告闭环标注；CHANGELOG+LICENSE(MIT)+依赖审计(0 漏洞)；需求文档 V9(L-11 预留 v1.1+)；本地 tag v1.0。Go13包+前端364测试+tsc+build 全绿。
- V25 (2026-07-02): 切片38 v1.1 验证闭环：P0 Docker E2E 冒烟测试(smoke-e2e.go 16步全链路实测 PASS)+P1 suggested_by_ai TODO 补全(aiSessions sync.Map+2测试)+P2 真实素材基线(noise=20 duration=58s)+Canvas 渲染计数器(开发模式 static/dynamic)+弱网自动化测试(bench-weak-network.ts 500ms/2000ms)；后续 V32 审核闭环修复(30 handler 加 projectBelongsToUser 校验+MaxGroupID WithLock 串行化+split/freeze TransferKeyframesTx 事务化+Undo/Redo seq 精确删除+auth session 7天TTL+12 handler 漏加校验补齐+EditorPage 25个 useCallback 优化+serveFile ParseInt 403+isPathWithinDir 边界+waveform -t 3600+config LLM Provider 校验+前端 suggest_rotate 取模360/handleStep 防 speed=0/adoption.rate NaN 防护)；Go13包+前端372测试+tsc+build 全绿。
- V26 (2026-07-06): 切片39 v1.1 UI 重排版与素材库增强：EditorPage 改 4 Tab 模式(剪辑/属性/素材/导出，三区同屏，不删减原有 UI)+素材库横向卡片(64×48 缩略图+帧数/时长/大小/格式)+预览播放弹窗 SourcePreviewModal(倍数+进度条)+PreviewPlayer 进度条拖动(与 Timeline seek 联动)+高级折叠(details 收纳调色/音量/淡入淡出/倒放/调速/freeze/AI 建议)+组操作移到时间线下方+移除 "+ 标记" 按钮(V37 已屏蔽标记点前端入口)；同步文档 AGENTS.md/CLAUDE.md V39+需求文档 V10+CHANGELOG [v1.1] 章节+next-phase-roadmap V5 归档说明。
- V27 (2026-07-07): 切片40-42 v1.2 核心功能补全与 PWA 支持：切片40 L-16 标记点重新启用(SnapshotData Markers+restoreProjectTx 事务化+addMarker/deleteMarker PushHistory+EditorPage markers state+Timeline props)；切片41 PWA 支持(manifest.json+Service Worker 路由策略表 /api/*/files/*/exports/* NetworkOnly+ws/wss 放行+静态资源 CacheFirst+index.html NetworkFirst+skipWaiting+clients.claim+旧缓存清理+iOS meta 标签+gen-pwa-icons.go)；切片42 存储管理 UI(store.DeleteOrphanSource 原子删除+api.deleteOrphanSourceHandler 鉴权+归属校验+409 并发保护+cleanupSourceFiles 5 磁盘路径+StoragePanel 组件二次确认 3 秒复位)；O-05 修剪手柄彻底移除(用户明确"不需要")；新增17测试。Go13包+前端433测试+tsc+build 全绿。
- V28 (2026-07-07): 切片43 v1.2 多维度交叉对抗性审核修复（2P0+13P1+13P2 → 修复 6 项 P0/P1 代码+9 项 P0/P1 测试+1 项 omitempty 缺陷）：跨项目文件共享保护(CountSourcesByPath)、旧格式快照 markers 保护、路径穿越校验、markers 数据校验、NOT IN 子查询限定、SW 缓存上限、storageHandler 错误处理；新增16测试。Go13包+前端449测试+tsc全绿。
- V29 (2026-07-07): 切片44 v1.3 质量打磨 P2 批量修复（12 项 4 批次+4 维度对抗性审核修复 4 P1+4 P2）：批次1 正确性+SW 可靠性(EditorPage prevPidRef 切换清空防闪烁+refreshReqId 竞态保护、StoragePanel reqIdRef 竞态保护、storageHandler FreeRatio 错误返回 free_ratio=-1+low=false、lowSpaceThreshold 常量提取、SW activate 保留旧缓存防 chunk 404)；批次2-4 SW 死代码清理/trim case 移除/StoragePanel onError；4 维度审核修复测试对抗性(P2-9 改用 timelinePropsHolder.current.sources 断言)+free_ratio 语义矛盾修复(前端 fmtPct(-1) 显示"未知")+O-04 时序修复；新增10测试。Go13包+前端457测试+tsc+build 全绿。Docker 重建+smoke-e2e 16/16 PASS。
- V30 (2026-07-08): 切片48 v1.4 L-11 设计文档+对抗性审核修复+切片50-52 v1.5 L-11 前置代码改造+tag v1.5：切片48 L-11 手机原生 App 设计文档(Capacitor WebView 壳方案 10 节)+4 维度对抗性审核修复 5 P0+9 P1 关键项(CORS/base URL/SameSite/TLS CA/路由清单修正)；切片50 后端 CORS+SameSite 可配置+WS OriginPatterns(config.go CORSAllowedOrigins/CookieSameSite 字段+api.go CORSMiddleware gin 中间件 OPTIONS 预检短路 204+setAuthCookie helper Secure 联动+WS OriginPatterns 派生)；切片51 前端 base URL 注入+credentials+URL helper+UI 设置入口(api.ts apiBase/setApiBase/apiUrl/initApiBaseFromStorage+所有 fetch credentials:"include"+WS URL 回退+5 URL helper+SettingsPanel 组件+LoginPage ⚙ 按钮集成+SourcePreviewModal previewFileURL helper)；切片52 4 维度对抗性审核(安全/正确性/性能/测试覆盖)发现 3 P0+14 P1+19 P2 已修复关键项+文档闭环+tag v1.5。新增18测试(后端11+前端7)。Go13包+前端491测试+tsc+build 全绿。
- V31 (2026-07-08): 切片53-55 v1.6 L-11 MVP 原生工程实现：切片53 Capacitor 依赖安装(@capacitor/core@8.4.1/cli@8.4.1/haptics@8.0.2/camera@8.2.0/preferences@8.0.1)+native.ts helper(isNativePlatform/hapticLight 外层 try/catch/pickVideoFromGallery Camera.chooseFromGallery 完整 try/catch+错误日志脱敏/getNativePref/setNativePref/removeNativePref)+Timeline.tsx hapticLight 改造+snap 节流优化(P1-1)+SourceBrowser.tsx 相册按钮(条件渲染)+SettingsPanel.tsx 双写策略(localStorage 同步+Preferences 异步)+main.tsx bootstrap 阻塞式启动(原生壳先从 Preferences 恢复 apiBase 再 render，含双写回退 P1-1+bootstrap 导出 P1-5)；切片54 capacitor.config.json+network_security_config.xml(cleartextTrafficPermitted=false P1-1)+BUILD.md+config.example.yaml 注释+.gitignore /android/；切片55 4 维度对抗性审核(安全/正确性/性能/测试覆盖)发现 0 P0+9 P1+19 P2，P1 全部修复(bootstrap localStorage 回退/snap 节流/cleartextTrafficPermitted/日志脱敏/8 原生分支测试/SettingsPanel 双写测试/main.test.tsx 测试隔离修复)+文档闭环+tag v1.6。新增23测试(前端 native 16+SourceBrowser 2+SettingsPanel 2+main bootstrap 3)。Go13包+前端514测试+tsc+build 全绿。L-11 代码层全部完成，APK 构建+真机验证留作用户手动执行。
- V32 (2026-07-08): 切片56-58 v1.7 P2 扫尾+状态栏沉浸式：切片56 4 维度重新审核 v1.6 代码(安全/正确性/性能/测试覆盖)发现 68 问题跨维度去重后 0 P0+8 P1+26 P2，持久化到 docs/review-v1.7-p2-audit.md+P0-TEST-8 Timeline snap 节流 ref 追踪测试验证闭包陈旧修复；切片57 状态栏沉浸式代码层集成(@capacitor/status-bar 8.x 依赖+native.ts setStatusBarStyle helper 动态 import+isNativePlatform 守卫+try/catch 浏览器静默降级+模式与 hapticLight 一致+reject 时清缓存重试+main.tsx bootstrap fire-and-forget 不阻塞首屏渲染+capacitor.config.json StatusBar 插件 overlaysWebView:true+style:DARK+native.test.ts 3 测试浏览器 no-op/原生调用/桥接失败+main.test.tsx vi.mock 追加 setStatusBarStyle stub)；切片58 4 维度对抗性审核修复 5 P1+3 P2 关键项(安全 P1 main.tsx sanitizeError 日志脱敏+安全 P1 SourceBrowser 文件类型校验修复空字符串绕过+安全 P1 SourceBrowser blob.type 扩展名白名单 VIDEO_EXTS Set 校验+正确性 P1 main.tsx setStatusBarStyle 改 fire-and-forget 避免阻塞首屏+正确性 P1 Timeline handlePointerUp 用 dragReorderXRef.current 替代 state 避免闭包陈旧+性能 P2 hapticsModulePromise reject 清缓存+正确性 P2 Timeline handlePointerUp 清空 lastSnapRef+正确性 P2 SourceBrowser onUploadComplete 包裹 try/catch)+修正 v1.6 CHANGELOG 事实性错误"19 P2 已记录"→"详情未持久化，v1.7 重新审核"+L-11 设计文档 §8.4/§9 状态栏从阶段 3 可选提前到 v1.7 代码层完成+文档闭环+tag v1.7。新增4测试(native 3 状态栏+Timeline 1 P0-TEST-8)。Go13包+前端525测试+tsc+build 全绿。状态栏沉浸式真机验证留待工程层验收。
- V33 (2026-07-08): 切片59-65 v1.8 Timeline 性能重构+v1.9 P2 代码质量清理：切片59-61 v1.8(切片59 draw useRef+viewVersion 独立 P1-PERF-3/4+dev 模式 setRenderCounts 改 ref+节流+drawStatic 也改 useRef 模式；切片60 gapsX useMemo 缓存 P1-PERF-2+dragReorder 门控非 reorder 态返回 null；切片61 静态层视口偏移 blit P0-PERF-2+MARGIN_PX 统一常量+staticScrollSecRef+dpr 适配源坐标乘 dpr+现有测试 #13 改为超出 margin 场景)+切片62 4 维度审核+文档闭环+tag v1.8+新增~18测试；切片63-64 v1.9(切片63 正确性 P2 修复 stepSec fps=0 防护+缩略图 naturalHeight=0 防护+bootstrap 重入保护 3 测试；切片64 性能 P2 修复 metaCache 批量更新+clipStartsSec useMemo+getNativePref 去 async+P2-TEST-1 gapsX 引用相等性+P2-TEST-3 边界情况)+切片65 4 维度审核修复 1 P0+3 P1+1 P2+tag v1.9+新增9测试。Go13包+前端553测试+tsc+build 全绿。
- V34 (2026-07-08): 切片66-68b v2.0 交付准备+tag v2.0：切片66 文档闭环(CHANGELOG v1.8/v1.9+AGENTS.md/CLAUDE.md V48/V49 双文件同步+路线图 README V33+切片59-65 行+汇总更新)+注释清理(api.go/api_test.go 5 处过时 TODO)+SW 缓存更新(sw.js CACHE_NAME→v2.0-pwa-20260708)+3 处 TS6133 修复；切片68a P2 测试补全 5 项 9 用例(P2-TEST-7 fps 29.97 不取整+P2-TEST-4 cancelled 竞态+P2-TEST-5 clipStartsSec useMemo+P2-TEST-2 React.Profiler commit 计数+P2-TEST-6 rAF 调度/清理)；切片67 性能基线降级方案(v1.8 仅前端重构无后端改造→引用 v1.0 数据+新增 baseline-v1.9.md+realdevice-v1.9-plan.md 10 项 TC+更新 baseline-v1.0.md V4)；切片68b 4 维度审核 0 P0+1 P1+8 P2，修复 1 P1(P2-TEST-4b 同路径竞态)+1 P2(api.go:1842 注释遗漏)+tag v2.0。新增1测试。Go13包+前端563测试+tsc+build 全绿。本地 tag v2.0。
- V35 (2026-07-08): 切片77-80 v2.3 v1.7 遗留 P2+v2.2 审核 P2 收尾+tag v2.3：切片77 安全修复(P2-SEC-1 api.ts 日志脱敏 e.name+P2-SEC-8 capacitor.config.json hostname:localhost+P2-SEC-6 network_security_config.xml CI 检查注释+isNativePlatform try/catch 安全降级返回 false)；切片78 测试覆盖(P2-TEST-2 isNativePlatform 桥接异常测试+P2-TEST-4 O-04 vibrate 恢复移入 finally+P2-TEST-5 SettingsPanel 空输入测试)；切片79 可观测性+测试命名(v2.2-P2-OBS-1 getNativePref catch 补 console.warn+v2.2-P2-OBS-2 SourceBrowser rejected 补 console.debug+v2.2-P2-TEST-1 withTimeout 测试改名+v2.2-P2-TEST-2 thumbW 下限测试)；切片80 4 维度审核 0 P0+0 P1+3 P2(日志断言测试非阻断)+tag v2.3。新增3测试。Go13包+前端577测试+tsc+build 全绿。本地 tag v2.3。v1.7 审计可快速修复项全部关闭，v2.2 审核 P2 可快速修复项全部关闭。
- V36 (2026-07-08): 切片81-85 v2.4 深度审核 P1 修复+P2 代码质量打磨+审核方法论沉淀+tag v2.4：切片81 P1 修复 2 项(sw.js CACHE_NAME v2.0→v2.4-pwa-20260708 PWA 升级路径正确+requirements.md O-05 修剪手柄废弃标注 3 处)；切片82 测试边界覆盖(exportDims.test.ts +1 测试覆盖奇数/0/异常 aspect/竖屏顺序+transform.test.ts +1 测试覆盖 srcW=0/srcH=0/负数)；切片83 ensureDir 错误处理一致性(api.go 7 处按异步/同步上下文分类处理+helpers_test.go 新建 3 测试跨平台 os.PathSeparator)；切片84 WS 可诊断性(api.ts console.warn MAX_RETRY give-up 诊断日志+测试断言)；切片85 4 维度审核 0 P0+0 P1+8 P2(已 defer v2.5)+审核方法论沉淀 docs/superpowers/audit-checklist.md(4 维度 22 项 checklist+P0 分级策略+v2.5 待办登记)+P1-1 export handler 孤儿 running 记录修复(api.go:955-963 ensureDir 失败补 UpdateExport "failed"+setExport failed+pubProgress failed)+回归测试 TestExportEnsureDirFailsUpdatesRecordToFailed。对抗性审核修订 6 阻塞项(删除 P2-ERR-2 json.Marshal 兜底+拆分 ensureDir 异步/同步策略+指定 mock 方案+调整执行顺序+P0 分级策略+审核方法论沉淀)。新增5 Go 测试+2 前端测试。Go13包+前端579测试+tsc+build 全绿。本地 tag v2.4。深度审核零已知问题，审核方法论可重复执行防止 v2.5 无限循环。
- V37 (2026-07-08): 切片86 v2.5 P2 清理+tag v2.5：完成 v2.4 defer 的 4/5 项 P2(P2-2 api.go:664/679 strips/waveform 非致命降级策略 rationale 注释+P2-3 exportDims.test.ts +1 测试覆盖负奇数/负偶数/"0:0"/MAX_SAFE_INTEGER 实际行为+P2-4 transform.test.ts +1 测试独立断言 fitScale 负 srcH contain/cover/blur 三模式+P2-5 api.test.ts:388 WS warn toHaveBeenCalledTimes(1) 强度断言)；P2-1 对抗性审核 defer v2.6(processImport 使用 media.Probe 直接调用而非 ProbeFn 注入，需重构属架构改动)；对抗性审核教训 2 条(测试假设需验证+P2 可因架构限制 defer)。新增2前端测试。Go13包+前端581测试+tsc+build 全绿。本地 tag v2.5。v2.4 审核 defer 项 4/5 关闭，P2-1 登记 v2.6。
- V38 (2026-07-08): 切片87 v2.6 P2-1 关闭+tag v2.6：processImport 改用 ProbeFn 注入模式+TestProcessImportUsesProbeFn+proxy720 ensureDir 失败标记 source failed+文档闭环(CHANGELOG/AGENTS/CLAUDE/路线图/l-11-native-app-design/review-v1.7-p2-audit/BUILD.md)。Go13包+前端581测试+tsc+build 全绿。本地 tag v2.6。v2.4 审核 defer 项 5/5 全部关闭，零 defer 项。
- V39 (2026-07-08): v2.7 韧性收口计划撰写（5 路审核综合修订）：切片88a RecoverStaleStatus 重启孤儿恢复+88b deleteProject 磁盘对称清理+88c marker position_sec 校验统一+89a fetchWithTimeout 30s/LLM 90s+89b Dockerfile ffmpeg dpkg -i+89c go vet api_test.go resp 检查+90 smoke-e2e 扩展 6 步+91 4 维度审核+文档闭环+tag v2.7；v2.8 defer 登记 5 项。计划文档 [2026-07-08-v2.7-resilience.md](2026-07-08-v2.7-resilience.md)。
- V40 (2026-07-08): v2.7 切片88a-91 韧性收口实现+文档闭环+tag v2.7：切片88-90 全部实现+91 4 维度审核+文档 9 处同步+EditorPage tab-src 测试漂移修复 2 测试。Go13包+前端586测试+tsc+build+go vet 全绿。本地 tag v2.7。
- V41 (2026-07-09): v2.8 切片92-98 产品功能补全+4维度审核+文档闭环+tag v2.8。切片92预览有声+切片93 O-19搜索排序+切片94 O-14帧步进手势+切片95 O-11变换手势+切片96依赖升级+切片97测试盲区补全+切片98 4维度审核修复(P0-1 scale覆盖/P1-1 angleDelta归一化/P1-2 rotation重置)+文档闭环。Go13包+前端664测试+tsc+build全绿。tag v2.8。

### 历史路线图（v4.5-v5.6 持续审查，已归档）

> 注：以下 V4-42 ~ V4-53 编号为 v5.14 起路线图重置前的历史记录，与上方 V42-V53（v5.14-v5.21 段）不冲突。

- V4-53 (2026-07-11): v5.6 持续审查第26轮：appendClip undo+AI计划原子状态+AuthError/退出登录；docs/review-v5.6-report.md+adversarial.md；累计攻击面 118。
- V4-52 (2026-07-11): v5.5 持续审查第25轮：getStorage `/api/storage`+App 会话恢复+CACHE_NAME v5.5；docs/review-v5.5-report.md+adversarial.md；累计攻击面 111。
- V4-51 (2026-07-11): v5.4 持续审查第24轮：Wait*Timeout+ProjectsPage写操作mounted+CACHE_NAME v5.4；docs/review-v5.4-report.md+adversarial.md；Go13包全绿。
- V4-50 (2026-07-11): v5.3 持续审查第23轮：BeginShutdown取消导入/导出+CACHE_NAME v5.3；docs/review-v5.3-report.md+adversarial.md；Go13包全绿。
- V4-49 (2026-07-11): v5.2 持续审查第22轮：goBackground+WaitBackground+LoginPage mounted+CACHE_NAME v5.2；docs/review-v5.2-report.md+adversarial.md；Go13包全绿。
- V4-48 (2026-07-11): v5.1 持续审查第21轮：scheduleImport+WaitImports+ExportPage mounted+CACHE_NAME v5.1；docs/review-v5.1-report.md+adversarial.md；Go13包全绿。
- V4-47 (2026-07-11): v5.0 持续审查第20轮：Queue Close等在途job+serveFile拒绝uploads+ProjectsPage mountedRef+CACHE_NAME v5.0；docs/review-v5.0-report.md+adversarial.md；Go13包+前端682测试全绿。
- V4-46 (2026-07-11): v4.9 持续审查第19轮：Queue Close后入队安全+ExportedList/SourceBrowser mountedRef+CACHE_NAME v4.9；docs/review-v4.9-report.md+adversarial.md；Go13包+前端681测试全绿。
- V4-45 (2026-07-11): v4.8 持续审查第18轮：pathInDataDir纵深防御+applyAIPlan skipped脱敏+StoragePanel mountedRef+CACHE_NAME v4.8；docs/review-v4.8-report.md+adversarial.md；Go13包+前端680测试全绿。
- V4-44 (2026-07-11): v4.7 持续审查第17轮：TrySubmit非阻塞+frame/waveform归属+plan_json脱敏+undo sentinel+SourceLibrary mountedRef+CACHE_NAME v4.7；docs/review-v4.7-report.md+adversarial.md；Go13包+前端测试全绿。
- V4-43 (2026-07-11): v4.6 持续审查第16轮：500 err.Error()批量logInternalError+importBatch/upload脱敏+strip归属校验+CACHE_NAME v4.6+wsOriginPatterns注释；docs/review-v4.6-report.md+adversarial.md；Go13包+前端679测试全绿。
- V4-42 (2026-07-11): v4.5 持续审查第15轮：CACHE_NAME 同步+CountSourcesByPath UNION+browse/probe 路径泄露修复+wshub 并发回归+SourcePreviewModal barRectRef；docs/review-v4.5-report.md+adversarial.md；Go13包+前端679测试全绿。

---

## 切片与状态

| # | 计划 | 覆盖需求 | 状态 |
|---|------|----------|------|
| 1 | [走路骨架](2026-06-02-walking-skeleton.md) | 骨架+认证+项目+单代理+加时间线+最小导出 + F-15/P-09 | ✅ 已实现并端到端验证 |
| 2 | [源导入+代理/抽帧流水线](2026-06-02-slice2-media-pipeline.md) | O-19/20/21、F-02/F-11/F-12、§8、D-01/D-06、P-05 | ✅ 已实现并验证 |
| 3 | [时间线+编辑核心](2026-06-02-slice3-timeline-editing.md) | §3.2、O-01~O-09、O-18/22/23/24、F-08/F-10、D-07 | ✅ 已实现并验证 |
| 4 | [预览+画面变换](2026-06-02-slice4-preview-transform.md) | D-02/03/04/09、O-11~O-17、O-25 | ✅ 已实现并验证 |
| 5 | [导出](2026-06-02-slice5-export.md) | F-09/F-11/F-14、P-01/02/08、F-04、§8.2/8.5 | ✅ 已实现并验证 |
| 6 | [健壮性收尾](2026-06-02-slice6-hardening.md) | F-07/F-13、F-06会话、P-06/P-07、§9 | ✅ 已实现（验证文档待补） |
| 7 | [持久视频分组](2026-06-03-clip-grouping.md) | 新建/加入/移出/删除/复制/整组移动/解散 | ✅ 已实现（验证文档待补） |
| 8 | [第二轮功能增强](2026-06-04-feature-round2.md) | 粘贴属性/替换素材/导出帧率孤值修复等 | ✅ 已实现 |
| 9 | [项目管理+导出列表](2026-06-04-project-export-mgmt.md) | 项目重命名/复制/删除 + 导出记录管理 | ✅ 已实现 |
| 10 | [时间线秒轴改造](2026-06-04-timeline-time-based.md) | 帧轴→秒轴，解决混合 fps 宽度失真 | ✅ 已实现 |
| 11 | [审核修复第一阶段](2026-06-24-audit-fixes.md) | 安全鉴权/并发安全/资源泄漏/前端反模式/文档更新 | ✅ 已实现 |
| 12 | [审核修复第二阶段](2026-06-24-audit-fixes-phase2.md) | 并发竞态/输入校验/错误处理/类型安全/状态管理 | ✅ 已实现 |
| 13 | [审核修复第三阶段](2026-06-24-audit-fixes-phase3.md) | 防御性编程/错误处理/死代码清理(TDD) | ✅ 已实现 |
| 14 | [审核修复第四阶段](2026-06-24-audit-fixes-phase4.md) | 历史片段 fps 迁移/前后端 fps 取整一致/粘贴双重历史/Reorder 死代码清理 | ✅ 已实现 |
| 15 | [导出帧权威+文档术语修复](2026-06-25-export-framefps-docterms.md) | 导出优先 clip.FrameFPS/前端 timelineMath 对齐/clipEffectiveFPS 纯函数/需求文档术语修复 | ✅ 已实现 |
| 16 | [P1 第一批：调速+音量+批量删除](2026-06-25-p1-speed-volume-batchdelete.md) | L-01 调速持久化+导出/L-03 音量静音/L-13 批量删除 | ✅ 已实现并审核通过 |
| 17 | [P1 第二批：调色+音频淡入淡出+模糊背景](2026-06-25-p1-color-fade-blur.md) | L-02 色彩调色/L-10 音频淡入淡出/L-09 模糊背景填充 | ✅ 已实现并审核通过 |
| 18 | [P1 第三批：定格+倒放+标记点](2026-06-25-p1-freeze-reverse-markers.md) | L-14 定格Freeze/L-15 倒放Reverse/L-16 标记点Markers | ✅ 已实现并审核通过 |
| 19 | [P1 第四批：音频波形+手机上传](2026-06-25-p1-waveform-upload.md) | L-04 音频波形显示/L-12 手机本地上传 | ✅ 已实现并审核通过 |
| 20 | [P1 第五批：关键帧动画](2026-06-25-p1-keyframe-animation.md) | L-08 关键帧动画 | ✅ 已实现并审核通过 |
| 21 | [全量审核报告](../review-slice21-full-audit.md) | 后端11包+前端24组件代码审核+Docker冒烟+Ollama评估 | ✅ 已完成（发现待修复项见报告） |
| 22 | [P0 高危修复](2026-06-25-audit-fixes-phase5-p0.md) | F1/B3/B4/B5/B2/B1/F2 | ✅ 已实现并审核通过 |
| 23 | P1 中危修复 | B6/B7/B8/B9/B10/B11/B15/F3/F4/F5/F6 | ✅ 已实现并审核通过 |
| 24 | P2 低危修复 | B12/B14/B16/B17/B18/F8/F9/F10/F11/F12/F13 | ✅ 已实现并审核通过 |
| 25 | [L-07 AI操作日志基础](2026-06-25-next-phase-roadmap.md) | user_actions表+handler埋点+ActionSummaryPanel | ✅ 已实现并审核通过 |
| 26 | 多轮审核打磨修复 | 后端中危3+低危4/前端中危5+低危3/补充测试3 | ✅ 已实现并审核通过 |
| 27 | P0前置审核修复+循环B四轮打磨 | H-1/H-2/H-3后端3高危+H1/H2/H3/H4/H5前端5高危+M-1/M-2/M-3中危精选+死代码清理+19测试 | ✅ 已实现并审核通过（V19） |
| 28 | L-06 AI策略计划生成 | ai_plans表+internal/llm包+4API端点+Timeline overlay+EditorPage生成按钮+ParamPanel AI建议区块 | ✅ 已实现并审核通过（V20） |
| 29 | L-05 AI学习剪辑策略 | internal/ai包+ai_suggestions/ai_strategy_weights表+4AI建议端点+AISuggestionBubble组件+EditorPage集成 | ✅ 已实现并审核通过（V21） |
| 30 | L-07完整版+性能优化 | user_actions before/after快照+操作时间轴+操作报告+SQLite索引+probe并行+React.memo+Canvas分层+ResizeObserver+rAF节流 | ✅ 已实现并审核通过（V22） |
| 31-32 | 真机验证+P0首版核心功能补齐 | O-05修剪手柄/O-06磁吸/O-08跨项目粘贴/O-18跳剪辑点/O-22缩放复位+4K reverse OOM修复+8项P1+4项P2修复 | ✅ 已实现并审核通过（V23） |
| 33 | P2低危打磨项批量修复 | jobs/queue worker recover+processImport recover+多处错误处理+execIgnoreErr闭包+3测试 | ✅ 已实现并审核通过（V24） |
| 34 | V24全量审核+P0/P1修复收尾 | 前端H-1/H-2+M-1~M-6共8项bug修复+后端3低危打磨+.gitignore安全+文档同步8项+恢复误删39测试+新增18测试 | ✅ 已实现并审核通过（V25） |
| 35 | [切片35 最终全面审核+UX打磨](2026-06-29-v1-slice35-final-audit-ux.md) | 5维度subagent审核+serveFile _480归属校验P0修复+12个文件UX打磨+循环B 4维度审核+16 TDD测试 | ✅ 已实现并审核通过（V26） |
| 36 | 切片36 性能量化基线+真机测试降级方案 | P-03/P-04/P-05/P-06/P-08 5项基线脚本+SQLite 7索引验证+Canvas分层说明+bench-touch.ts降级方案+6条已知限制 | ✅ 已实现并审核通过（V27） |
| 37 | 切片37 v1.0 发布 | P0+P1+P2 修复收尾+8份审核报告闭环+CHANGELOG+LICENSE+依赖审计+tag v1.0 | ✅ 已实现并审核通过（V29/V30） |
| 38 | [v1.1 验证闭环与技术打磨](2026-07-02-v1.1-verification-and-polish.md) | Docker E2E 冒烟(16步PASS)+suggested_by_ai 补全+真实素材基线(58s)+Canvas 渲染计数器+弱网自动化测试 | ✅ 已实现并审核通过（V31） |
| 39 | v1.1 UI 重排版与素材库增强 | EditorPage 4 Tab 模式(剪辑/属性/素材/导出三区同屏)+素材库横向卡片(64×48 缩略图+帧数/时长/大小/格式)+SourcePreviewModal 预览弹窗(倍数+进度条)+PreviewPlayer 进度条拖动(与 Timeline seek 联动)+高级折叠(details 收纳调色/音量/淡入淡出/倒放/调速/freeze/AI 建议)+组操作移到时间线下方+移除 "+ 标记" 按钮(V37 已屏蔽) | ✅ 已实现（V39） |
| 40 | [v1.2 L-16 标记点重新启用](2026-07-07-v1.2-core-completion-and-pwa.md) | SnapshotData Markers+restoreProjectTx 事务化+addMarker/deleteMarker PushHistory+EditorPage markers state+Timeline props | ✅ 已实现（V40） |
| 41 | [v1.2 PWA 支持](2026-07-07-v1.2-core-completion-and-pwa.md) | manifest.json+Service Worker 路由策略表+skipWaiting+clients.claim+iOS meta+gen-pwa-icons.go | ✅ 已实现（V40） |
| 42 | [v1.2 存储管理 UI](2026-07-07-v1.2-core-completion-and-pwa.md) | store.DeleteOrphanSource 原子删除+api 鉴权+409 并发保护+StoragePanel 二次确认 | ✅ 已实现（V40） |
| 43 | v1.2 多维度交叉对抗性审核修复 | 2P0+13P1+13P2 → 6 项 P0/P1 代码+9 项 P0/P1 测试+omitempty 缺陷修复 | ✅ 已实现（V41） |
| 44 | [v1.3 质量打磨 P2 批量修复](2026-07-07-v1.3-quality-polish-and-realdevice.md) | 12 项 P2 修复(4 批次)+4 维度对抗性审核修复 4 P1+4 P2+smoke-e2e 16/16 PASS | ✅ 已实现（V42） |
| 47 | [v1.4 最终质量闭环](2026-07-08-v1.4-final-quality-closure.md) | 切片47 已知限制关闭(K-1 SourceLibrary 竞态+K-2 errorTimerRef 卸载清理)+K-4 setLastAction 群统一 clearLastActionSoon+4 维度审核修复 2 P1+2 P2 | ✅ 已实现（V43） |
| 48 | v1.4 L-11 设计文档+对抗性审核修复 | L-11 手机原生 App 设计文档(Capacitor WebView 壳方案 10 节)+4 维度对抗性审核修复 5 P0+9 P1 关键项(CORS/base URL/SameSite/TLS CA/路由清单修正) | ✅ 已实现（V44） |
| 50 | [v1.5 L-11 前置代码改造](2026-07-08-v1.5-l11-frontend-prerequisite.md) | 后端 CORS+SameSite 可配置+WS OriginPatterns(config.go 字段+api.go CORSMiddleware gin 中间件 OPTIONS 预检短路 204+setAuthCookie helper Secure 联动+WS OriginPatterns 派生) | ✅ 已实现（V45） |
| 51 | [v1.5 L-11 前置代码改造](2026-07-08-v1.5-l11-frontend-prerequisite.md) | 前端 base URL 注入+credentials+URL helper+UI 设置入口(api.ts apiBase/setApiBase/apiUrl/initApiBaseFromStorage+credentials:"include"+WS URL 回退+5 URL helper+SettingsPanel 组件+LoginPage ⚙ 按钮集成+SourcePreviewModal previewFileURL helper) | ✅ 已实现（V45） |
| 52 | [v1.5 L-11 前置代码改造](2026-07-08-v1.5-l11-frontend-prerequisite.md) | 4 维度对抗性审核(安全/正确性/性能/测试覆盖)修复 3 P0+14 P1+19 P2 关键项+文档闭环+tag v1.5 | ✅ 已实现（V45） |
| 53 | [v1.6 L-11 MVP 原生工程实现](2026-07-08-v1.6-l11-mvp-native.md) | Capacitor 依赖安装+native.ts helper(isNativePlatform/hapticLight/pickVideoFromGallery/getNativePref/setNativePref/removeNativePref)+Timeline hapticLight 改造+snap 节流+SourceBrowser 相册按钮+SettingsPanel 双写策略+main.tsx bootstrap 阻塞式启动 | ✅ 已实现（V46） |
| 54 | [v1.6 L-11 MVP 原生工程实现](2026-07-08-v1.6-l11-mvp-native.md) | capacitor.config.json+network_security_config.xml(cleartextTrafficPermitted=false)+BUILD.md+config.example.yaml 注释+.gitignore /android/ | ✅ 已实现（V46） |
| 55 | [v1.6 L-11 MVP 原生工程实现](2026-07-08-v1.6-l11-mvp-native.md) | 4 维度对抗性审核(0 P0+9 P1+19 P2)修复 9 P1+文档闭环+tag v1.6 | ✅ 已实现（V46） |
| 56 | [v1.7 P2 扫尾+状态栏沉浸式](2026-07-08-v1.7-p2-polish-and-statusbar.md) | 4 维度重新审核 v1.6 代码(68 问题跨维度去重 0 P0+8 P1+26 P2)+持久化到 docs/review-v1.7-p2-audit.md+P0-TEST-8 Timeline snap 节流 ref 追踪测试 | ✅ 已实现（V47） |
| 57 | [v1.7 P2 扫尾+状态栏沉浸式](2026-07-08-v1.7-p2-polish-and-statusbar.md) | 状态栏沉浸式代码层集成(@capacitor/status-bar 8.x+native.ts setStatusBarStyle helper+main.tsx bootstrap fire-and-forget+capacitor.config.json StatusBar 插件+3 测试浏览器 no-op/原生调用/桥接失败) | ✅ 已实现（V47） |
| 58 | [v1.7 P2 扫尾+状态栏沉浸式](2026-07-08-v1.7-p2-polish-and-statusbar.md) | 4 维度对抗性审核修复 5 P1+3 P2 关键项(日志脱敏/文件类型校验/扩展名白名单/fire-and-forget/dragReorderXRef)+修正 v1.6 CHANGELOG 事实性错误+文档闭环+tag v1.7 | ✅ 已实现（V47） |
| 59 | [v1.8 Timeline 性能重构](2026-07-08-v1.8-timeline-perf-refactor.md) | draw useRef+viewVersion 独立(P1-PERF-3/4)+rAF 无依赖数组+early-return coalesce+dev 模式 setRenderCounts 改 ref+节流+drawStatic 也改 useRef 模式 | ✅ 已实现（V48） |
| 60 | [v1.8 Timeline 性能重构](2026-07-08-v1.8-timeline-perf-refactor.md) | gapsX useMemo 缓存(P1-PERF-2)+dragReorder 门控非 reorder 态返回 null 避免无效重算+数组分配 | ✅ 已实现（V48） |
| 61 | [v1.8 Timeline 性能重构](2026-07-08-v1.8-timeline-perf-refactor.md) | 静态层视口偏移 blit(P0-PERF-2)+MARGIN_PX 统一常量+staticScrollSecRef 追踪绘制基准+dpr 适配源坐标乘 dpr+超出 margin 才触发重建+现有测试 #13 改为超出 margin 场景 | ✅ 已实现（V48） |
| 62 | [v1.8 Timeline 性能重构](2026-07-08-v1.8-timeline-perf-refactor.md) | 4 维度对抗性审核+文档闭环+tag v1.8 | ✅ 已实现（V48） |
| 63 | [v1.9 P2 代码质量清理](2026-07-08-v1.9-p2-code-quality.md) | 正确性 P2 修复(stepSec fps=0 防护回退 30fps+缩略图 naturalHeight=0 防护+bootstrap 重入保护 ref 标志位) | ✅ 已实现（V49） |
| 64 | [v1.9 P2 代码质量清理](2026-07-08-v1.9-p2-code-quality.md) | 性能 P2 修复(metaCache 批量更新 useRef Map+clipStartsSec useMemo 缓存+getNativePref 去 async)+P2-TEST-1 gapsX 引用相等性+P2-TEST-3 边界情况 | ✅ 已实现（V49） |
| 65 | [v1.9 P2 代码质量清理](2026-07-08-v1.9-p2-code-quality.md) | 4 维度对抗性审核修复 1 P0+3 P1+1 P2+tag v1.9 | ✅ 已实现（V49） |
| 66 | [v2.0 交付准备](2026-07-08-v2.0-release-prep.md) | 文档闭环(CHANGELOG/AGENTS/CLAUDE/README 同步 v1.8/v1.9)+注释清理(5 处过时 TODO)+SW 缓存更新(v2.0-pwa-20260708)+3 处 TS6133 修复 | ✅ 已实现（V50） |
| 68a | [v2.0 交付准备](2026-07-08-v2.0-release-prep.md) | P2 测试补全 5 项 9 用例(P2-TEST-7 fps 29.97+P2-TEST-4 cancelled 竞态+P2-TEST-5 clipStartsSec useMemo+P2-TEST-2 React.Profiler+P2-TEST-6 rAF 调度) | ✅ 已实现（V50） |
| 67 | [v2.0 交付准备](2026-07-08-v2.0-release-prep.md) | 性能基线降级方案(v1.8 仅前端重构→引用 v1.0 数据)+新增 baseline-v1.9.md+realdevice-v1.9-plan.md 10 项 TC+更新 baseline-v1.0.md V4 | ✅ 已实现（V50） |
| 68b | [v2.0 交付准备](2026-07-08-v2.0-release-prep.md) | 4 维度审核 0 P0+1 P1+8 P2，修复 1 P1(P2-TEST-4b 同路径竞态)+1 P2(api.go:1842 注释)+tag v2.0 | ✅ 已实现（V50） |
| 69 | [v2.1 P2 收尾](2026-07-08-v2.1-p2-cleanup.md) | 测试优化 5 项 P2(P2-TEST-2/3/4/5/6)：Profiler 断言收紧+vi.mock 隔离+rAF draw 验证+frame_fps=0 回退+空数组/单 clip 边界 | ✅ 已实现（V51） |
| 70 | [v2.1 P2 收尾](2026-07-08-v2.1-p2-cleanup.md) | 文档修复(P2-SEC-1 baseline-v1.0.md 凭据脱敏) | ✅ 已实现（V51） |
| 71 | [v2.1 P2 收尾](2026-07-08-v2.1-p2-cleanup.md) | 性能文档补充(P2-PERF-1 realdevice-v1.9-plan.md TC-06 退化路径) | ✅ 已实现（V51） |
| 72 | [v2.1 P2 收尾](2026-07-08-v2.1-p2-cleanup.md) | 4 维度审核 0 P0+0 P1+0 P2+tag v2.1 | ✅ 已实现（V51） |
| 73 | [v2.2 v1.9 P2 清理](2026-07-08-v2.2-v1.9-p2-cleanup.md) | 安全 P2(P2-SEC-1 thumbW 上限+P2-SEC-2 metaCache 降级文档+P2-SEC-3 getNativePref try/catch) | ✅ 已实现（V52） |
| 74 | [v2.2 v1.9 P2 清理](2026-07-08-v2.2-v1.9-p2-cleanup.md) | 正确性 P2(P2-CORR-2/3/4 注释修正：fpsOfClip 30fps 回退+Math.max 防御性兜底) | ✅ 已实现（V52） |
| 75 | [v2.2 v1.9 P2 清理](2026-07-08-v2.2-v1.9-p2-cleanup.md) | 性能 P2(P2-PERF-2 withTimeout+probeFile 超时+P2-PERF-3 metaCache 降级文档+P2-PERF-4 文档) | ✅ 已实现（V52） |
| 76 | [v2.2 v1.9 P2 清理](2026-07-08-v2.2-v1.9-p2-cleanup.md) | 4 维度审核 0 P0+0 P1+15 P2+审核修复 thumbW 下限+tag v2.2 | ✅ 已实现（V52） |
| 77 | [v2.3 v1.7 P2+v2.2 审核 P2 收尾](2026-07-08-v2.3-v1.7-p2-cleanup.md) | 安全修复(P2-SEC-1 api.ts 日志脱敏+P2-SEC-8 capacitor hostname+P2-SEC-6 network_security 注释+isNativePlatform try/catch 降级) | ✅ 已实现（V53） |
| 78 | [v2.3 v1.7 P2+v2.2 审核 P2 收尾](2026-07-08-v2.3-v1.7-p2-cleanup.md) | 测试覆盖(P2-TEST-2 isNativePlatform 桥接异常+P2-TEST-4 O-04 vibrate finally+P2-TEST-5 SettingsPanel 空输入) | ✅ 已实现（V53） |
| 79 | [v2.3 v1.7 P2+v2.2 审核 P2 收尾](2026-07-08-v2.3-v1.7-p2-cleanup.md) | 可观测性+测试命名(v2.2-P2-OBS-1 getNativePref warn+v2.2-P2-OBS-2 SourceBrowser debug+v2.2-P2-TEST-1 withTimeout 改名+v2.2-P2-TEST-2 thumbW 下限测试) | ✅ 已实现（V53） |
| 80 | [v2.3 v1.7 P2+v2.2 审核 P2 收尾](2026-07-08-v2.3-v1.7-p2-cleanup.md) | 4 维度审核 0 P0+0 P1+3 P2(日志断言测试非阻断)+tag v2.3 | ✅ 已实现（V53） |
| 81 | [v2.4 深度审核 P1 修复](2026-07-08-v2.4-deep-audit-p1-p2-fixes.md) | P1 修复 2 项(sw.js CACHE_NAME→v2.4-pwa-20260708+requirements.md O-05 废弃标注 3 处) | ✅ 已实现（V54） |
| 82 | [v2.4 深度审核 P1 修复](2026-07-08-v2.4-deep-audit-p1-p2-fixes.md) | 测试边界覆盖(exportDims +1 测试奇数/0/异常 aspect/竖屏顺序+transform fitScale +1 测试 srcW=0/srcH=0/负数兜底) | ✅ 已实现（V54） |
| 83 | [v2.4 深度审核 P1 修复](2026-07-08-v2.4-deep-audit-p1-p2-fixes.md) | ensureDir 错误处理一致性(api.go 7 处按异步/同步上下文分类+helpers_test.go 新建 3 测试跨平台 os.PathSeparator) | ✅ 已实现（V54） |
| 84 | [v2.4 深度审核 P1 修复](2026-07-08-v2.4-deep-audit-p1-p2-fixes.md) | WS 可诊断性(api.ts console.warn MAX_RETRY give-up+测试断言) | ✅ 已实现（V54） |
| 85 | [v2.4 深度审核 P1 修复](2026-07-08-v2.4-deep-audit-p1-p2-fixes.md) | 4 维度审核 0 P0+0 P1+8 P2(已 defer v2.5)+审核方法论沉淀 audit-checklist.md+P1-1 export 孤儿 running 修复+回归测试+tag v2.4 | ✅ 已实现（V54） |
| 86 | [audit-checklist v2.5 待办登记](../audit-checklist.md) | v2.5 P2 清理(P2-2 降级策略注释+P2-3 exportDims 负数边界+P2-4 fitScale 负 srcH+P2-5 WS warn 强度断言)+P2-1 defer v2.6+tag v2.5 | ✅ 已实现（V55） |
| 87 | [audit-checklist v2.5 待办登记](../audit-checklist.md) | v2.6 P2-1 processImport ProbeFn 注入改造+TestProcessImportUsesProbeFn+proxy720 ensureDir 失败标记 source failed+tag v2.6 | ✅ 已实现（V56） |
| 88a | [v2.7 韧性收口](2026-07-08-v2.7-resilience.md) | RecoverStaleStatus 重启孤儿恢复(exports running→failed+sources pending→failed)+main.go 启动调用+4 store 测试 | ✅ 已实现（V57） |
| 88b | [v2.7 韧性收口](2026-07-08-v2.7-resilience.md) | deleteProject 磁盘对称清理(复用 cleanupSourceFiles/removeExportFile+共享路径保护)+4 api 测试 | ✅ 已实现（V57） |
| 88c | [v2.7 韧性收口](2026-07-08-v2.7-resilience.md) | marker position_sec 校验统一(maxMarkerPositionSec=86400 单一常量+addMarker 收紧至 restore 对齐)+4 测试 | ✅ 已实现（V57） |
| 89a | [v2.7 韧性收口](2026-07-08-v2.7-resilience.md) | fetchWithTimeout 30s 默认+generateAIPlan 90s+AbortSignal.timeout 特性检测降级+5 api 测试 | ✅ 已实现（V57） |
| 89b | [v2.7 韧性收口](2026-07-08-v2.7-resilience.md) | Dockerfile ffmpeg dpkg -i 修复(wget+dpkg -i+apt-get -f 回退链)+构建验证 | ✅ 已实现（V57） |
| 89c | [v2.7 韧性收口](2026-07-08-v2.7-resilience.md) | go vet api_test.go 11 处 resp nil 检查修复(err 守卫+defer Body.Close)+go vet 零警告 | ✅ 已实现（V57） |
| 90 | [v2.7 韧性收口](2026-07-08-v2.7-resilience.md) | smoke-e2e 扩展 6 步(17 标记点 add+18 undo+19 storage+20 upload+21 等待 ready+22 孤儿清理) | ✅ 已实现（V57） |
| 91 | [v2.7 韧性收口](2026-07-08-v2.7-resilience.md) | 4 维度对抗性审核+文档闭环(CHANGELOG/AGENTS v1.6/v1.7 补录/requirements O-05 二次清扫/L-11 §10/sw.js v2.7)+tag v2.7 | ✅ 已实现（V57） |
| 92 | v2.8 产品功能补全 | 预览有声(PreviewPlayer effectiveMuted/effectiveVolume+useEffect ref设置+speed>2静音+volume负值clamp) | ✅ 已实现（V58） |
| 93 | v2.8 产品功能补全 | O-19 搜索排序(SourceBrowser搜索框+排序下拉+后端browseHandler mod_time+目录置顶) | ✅ 已实现（V58） |
| 94 | v2.8 产品功能补全 | O-14 帧步进手势(双指水平滑检测dx>40/dy<30+frameSwipeTriggered防重复+默认模式生效) | ✅ 已实现（V58） |
| 95 | v2.8 产品功能补全 | O-11 变换手势(transform.ts applyRotation+PreviewPlayer 30s计时器+rotation手势atan2+>1°防抖+ClipToolbar✋按钮+EditorPage transformMode集成+弹窗确认门控+手势仲裁矩阵) | ✅ 已实现（V58） |
| 96 | v2.8 产品功能补全 | 依赖升级(npm audit fix undici high漏洞0漏洞+go get -u=patch 14包patch升级)+全量验证通过 | ✅ 已实现（V58） |
| 97 | v2.8 产品功能补全 | 测试盲区补全(前端623→660 +37测试+后端+8 browse测试 mod_time/size/扩展名白名单/空目录/鉴权/大小写) | ✅ 已实现（V58） |
| 98 | v2.8 产品功能补全 | 4 维度对抗性审核修复(P0-1 scale覆盖+P1-1 angleDelta归一化+P1-2 rotation重置+P2 SourceBrowser useMemo搜索排序优化)+4测试补全+tag v2.8 | ✅ 已实现（V58） |
| — | v3.0–v4.4 持续审查 | 多轮安全/正确性/性能对抗性审查（见 docs/review-v3.* / review-v4.*） | ✅ 已收敛 |
| — | [v4.5 持续审查第15轮](../review-v4.5-report.md) | CACHE_NAME+CountSourcesByPath UNION+browse/probe 路径泄露+wshub 并发+barRectRef；[对抗性报告](../review-v4.5-adversarial.md) | ✅ 已实现（V76） |
| — | [v4.6 持续审查第16轮](../review-v4.6-report.md) | 500 err.Error()批量脱敏+strip归属+CACHE_NAME v4.6；[对抗性报告](../review-v4.6-adversarial.md) | ✅ 已实现（V77） |
| — | [v4.7 持续审查第17轮](../review-v4.7-report.md) | TrySubmit非阻塞+frame/waveform归属+plan_json脱敏；[对抗性报告](../review-v4.7-adversarial.md) | ✅ 已实现（V78） |
| — | [v4.8 持续审查第18轮](../review-v4.8-report.md) | pathInDataDir纵深防御+skipped脱敏+StoragePanel mounted；[对抗性报告](../review-v4.8-adversarial.md) | ✅ 已实现（V79） |
| — | [v5.17 resume 预研](2026-07-20-v5.17-export-resume-poc.md) | No-Go 生产开启；跳过代码 POC；Docker 基线；[审查](../review-v5.17-report.md) / [对抗](../review-v5.17-adversarial.md) / [E2E](../review-v5.17-docker-e2e.md) | ✅ 预研结案（用户确认） |
| — | [v5.16 导出体验增强](2026-07-20-v5.16-export-ws-history.md) | WS 进度+查看详情+ExportedList 历史+stalled；[审查](../review-v5.16-report.md) | ✅ 已实现 |
| — | [v5.15 导出取消与失败恢复](2026-07-20-v5.14-p07-export-cancel-recovery-research.md) | MVP cancel/cancelled/retry_count；v5.15.1 对抗修复；预研见同目录 v5.14 规格 | ✅ 已实现 |
| — | [v5.4 持续审查第24轮](../review-v5.4-report.md) | Wait*Timeout+ProjectsPage写操作mounted；[对抗性报告](../review-v5.4-adversarial.md) | ✅ 已实现（V85） |
| — | [v5.3 持续审查第23轮](../review-v5.3-report.md) | BeginShutdown取消导入/导出；[对抗性报告](../review-v5.3-adversarial.md) | ✅ 已实现（V84） |
| — | [v5.2 持续审查第22轮](../review-v5.2-report.md) | goBackground+WaitBackground+LoginPage mounted；[对抗性报告](../review-v5.2-adversarial.md) | ✅ 已实现（V83） |
| — | [v5.1 持续审查第21轮](../review-v5.1-report.md) | scheduleImport+WaitImports+ExportPage mounted；[对抗性报告](../review-v5.1-adversarial.md) | ✅ 已实现（V82） |
| — | [v5.0 持续审查第20轮](../review-v5.0-report.md) | Queue Close等在途+uploads拒绝+ProjectsPage mounted；[对抗性报告](../review-v5.0-adversarial.md) | ✅ 已实现（V81） |
| — | [v4.9 持续审查第19轮](../review-v4.9-report.md) | Queue Close安全+ExportedList/SourceBrowser mounted；[对抗性报告](../review-v4.9-adversarial.md) | ✅ 已实现（V80） |

完成切片 1–6 即覆盖需求 V10 的全部首版核心(P0)。切片 7-98 + v3.0–v5.4 持续审查已覆盖功能与质量闭环。L-11 代码层全部完成，APK 构建+真机验证留作用户手动执行。
## 数据模型演进（贯穿切片）

- 切片 1：`projects(id,name)`、`sources(id,project_id,path,proxy_path,duration_sec,status)`、`clips(id,project_id,source_id,in_frame,out_frame,sort_order)`
- 切片 2：sources 增 `quick_hash/codec/width/height/fps/rotation/is_hdr/proxy480/strip_dir`
- 切片 3：新增 `snaps`(undo/redo 快照)；projects 增 `version`；`ClipInput` 为整表重写单位
- 切片 4：clips 增 `tx/ty/scale/rotation/fit_mode/flip_h/flip_v`；projects 增 `aspect_ratio`
- 切片 5：新增 `exports(id,project_id,file,params,created_at,status)`
- 切片 6：sources `status` 增 `missing`；引用计数派生自 clips
- 切片 14：clips 增 `frame_fps`（记录帧号对应 fps，0=历史片段待迁移）
- 切片 15：后端新增 `clipEffectiveFPS` 纯函数；前端 `timelineMath` 新增 `fpsOfClip` 优先使用 `clip.frame_fps`
- 切片 16：clips 增 `speed/volume/muted`（调速/音量/静音）；导出 filter_complex 应用 setpts+atempo+volume
- 切片 17：clips 增 `brightness/contrast/saturation/temperature/tint/fade_in_sec/fade_out_sec`（色彩调色/音频淡入淡出）；导出 filter_complex 应用 eq+colorbalance+afade+boxblur(blur 模式)
- 切片 18：clips 增 `reverse`（倒放标志）；新增 `markers(id,project_id,position_sec,label,color,created_at)` 表（级联删除）；导出 filter_complex 应用 reverse+areverse；freezeHandler 拆分片段插入单帧定格
- 切片 19：sources 增 `waveform_path`（音频波形 JSON 缓存路径）；新增 `internal/media/waveform.go`（FFmpeg PCM 降采样提取）；新增上传端点 `POST /sources/upload`（multipart）
- 切片 20：新增 `keyframes(id,clip_id,property,time_sec,value,easing,created_at)` 表（外键级联删除）；新增 `internal/media/export_keyframe_test.go`（17 个插值+sendcmd 测试）；新增 `web/src/keyframeMath.ts`（插值算法+17 个测试）；导出 sendcmd 动态 eq 滤镜；Undo/Redo 快照扩展为 SnapshotData（含 keyframes，向后兼容）
- 切片 25：新增 `user_actions(id,project_id,action_type,clip_id,params_json,created_at)` 表（索引+级联删除）；12 个编辑 handler 埋点+操作摘要 API
- 切片 28：新增 `ai_plans(id,project_id,plan_json,status,created_at)` 表（FK CASCADE+project_id 索引）；新增 `internal/llm` 包（DeepSeek 云端 + Ollama 本地多模态）
- 切片 29：新增 `ai_suggestions(id,project_id,clip_id,suggestion_type,time_sec,status,created_at)` 表（FK CASCADE+pending/accepted/rejected 三态）+ `ai_strategy_weights(project_id PK,weights_json,updated_at)` 表；user_actions 加 `session_id/suggested_by_ai` 字段；新增 `internal/ai` 包（操作模式分析+个性化建议+策略权重缓存）
- 切片 30：user_actions 加 `before_state/after_state TEXT` 字段（幂等迁移）；新增 `actions/timeline` 与 `actions/report` 端点（采纳率含 rate/action_distribution/edit_duration_sec/total_actions）；SQLite 索引补全 6+1 个
- 切片 31-32：5 项 P0 首版核心功能补齐（O-05 修剪手柄/O-06 磁吸/O-08 跨项目粘贴+DuplicateSourceToProject/O-18 跳剪辑点/O-22 缩放复位）；4K reverse OOM 修复
- 切片 33：jobs/queue.go worker 加 per-job defer recover；api.go processImport 加 defer recover；多处错误处理加固+execIgnoreErr 闭包
- 切片 36：无 schema 变更（性能基线+真机测试）；新增 `docs/perf/` 与 `web/perf/` 目录（bench-midframe.go/bench-zoom-max.go/list_indexes.go/verify-storage-quota.sh/bench-export.sh + bench-render.ts/bench-touch.ts）+ `docs/perf/baseline-v1.0.md` + `docs/perf/realdevice-v1.0.md`

## 执行方式

每份计划用 subagent-driven-development(推荐) 或 executing-plans 逐任务执行。建议按 1→6 顺序，每切片完成后真实浏览器验证再进入下一切片。
