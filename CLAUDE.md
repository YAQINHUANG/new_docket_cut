# 项目：手机端远程视频编辑器 new_docket_cut

> 本文件为项目级 Codex 指令与状态文档（之前 bug 列表存于 Codex 注入记忆、非仓库文件，现固化为版本化文档）。

**修订历史:**
- V1 (2026-06-04): 初始版本。固化项目上下文；将原「已知待修复 bug」清单中的 Bug 1/2/4/5/6/7 标记为已修复（Bug 3 判定为非代码缺陷），新增审核补修的 Bug 8（MoveGroup 拆散相邻组）、Bug 9（InsertAfter 破坏组连续性）；记录 4K 改为按比例计算、帧↔秒换算改用源真实 fps；附本轮 code-review 审核发现的待处理项。
- V2 (2026-06-04): 时间线坐标系由「帧」改为「秒」（分支 feature/timeline-time-based）：各片段宽度按时长、刻度尺显示时间、播放头显示当前片段真实帧，解决混合 fps 宽度失真；移除已替换的帧基准纯函数。
- V3 (2026-06-24): 审核修复第一阶段：/files/ 鉴权+路径穿越、SQLite WAL、会话锁 TTL+close 端点、WS 连接泄漏、导出 panic 恢复、BindJSON 错误检查、PushHistory 事务化、DeleteProject 级联删除、OfflineBanner useEffect、PreviewPlayer ResizeObserver、EditorPage 卸载 flush、ParamPanel 输入可编辑、api.ts 空响应容错+WS 重连、ExportPage 轮询超时、优雅关闭。更新路线图和需求文档状态。
- V4 (2026-06-24): 审核修复第二阶段：AppendClip sort_order 事务化、MaxGroupID 竞态修复、导出重试独立 context 超时、Cookie SameSite=Lax、pasteHandler InFrame 校验、frameHandler 错误检查、replaceHandler 帧范围校验、undo/redo 返回 can_undo/can_redo、activeGroupId 重置、Clip 类型扩展 transform 字段、SourceBrowser showInfo 竞态修复。
- V5 (2026-06-24): 审核修复第三阶段(TDD)：diskstat 除零防护、QuickHash Read 错误检查、config 必填字段校验、FramesToSeconds fps=0 防护、export handler 错误检查、aspectHandler ratio 格式校验、ProjectsPage/LoginPage/ExportedList 错误处理+Enter 提交、exportDims 取偶修复、aspect.split NaN 容错、StatusToasts onRetry 启用、删除 timelineGesture 死代码、PreviewPlayer 高速档 interval 限制。
- V6 (2026-06-25): 审核修复第四阶段：历史片段 fps 迁移(frame_fps 列+MigrateFrameFPS 幂等迁移)、前后端 fps 取整一致性(timelineMath/PreviewPlayer 改为 Math.round 与后端 effectiveFPS 一致，修复 NTSC 源偏差)、粘贴属性双重历史修复(skipNextDebounce ref)、Reorder 死代码清理、TClip/ClipInput/转换函数全链路传递 frame_fps、AppendClipWithFPS/pasteHandler/replaceHandler 设置 frame_fps。
- V7 (2026-06-25): 导出优先使用 clip.FrameFPS 换算帧号(relink 安全)；提取 `clipEffectiveFPS` 纯函数+测试覆盖；前端 `timelineMath` 新增 `fpsOfClip` 优先使用 `clip.frame_fps` 与后端对齐；修复需求文档术语不一致(帧权威→时间权威/项目帧→源帧率/项目帧率→源帧率)；审核修复 MigrateFrameFPS NULL 防护+事务化、Clip 类型补全 frame_fps、replaceHandler nil 检查、skipNextDebounce 边缘场景防护。
- V8 (2026-06-25): P1 第一批功能实现：clips 表扩展 speed/volume/muted 字段；L-01 调速持久化(PreviewPlayer speed 改 props+API+导出 setpts/atempo 链式)；L-03 音量/静音(ParamPanel 滑块+静音按钮+防抖持久化)；L-13 批量删除(多选模式+蓝色高亮+batch-delete API+残组自动解散)；审核修复静音竞态/undo-redo 同步/音量防抖覆盖/nzf 防御。
- V9 (2026-06-25): P1 第二批功能实现：clips 表扩展 brightness/contrast/saturation/temperature/tint/fade_in_sec/fade_out_sec 字段；L-02 色彩调色(eq+colorbalance 导出+CSS filter 预览+ParamPanel 滑块)；L-10 音频淡入淡出(afade 导出+ParamPanel 输入)；L-09 模糊背景填充(fit_mode=blur+boxblur 导出+模糊 video 层预览)；审核修复 transformHandler 解析色彩/淡入淡出字段+范围校验+contrast/saturation 零值合法。
- V10 (2026-06-25): P1 第三批功能实现：clips 表扩展 reverse 字段+新增 markers 表(id/project_id/position_sec/label/color/created_at)；L-14 定格(freezeHandler 拆分+插入单帧片段+ClipToolbar ❄按钮)；L-15 倒放(reverse 字段+reverseHandler+导出 reverse/areverse 滤镜+ParamPanel 开关)；L-16 标记点(独立表+CRUD API+Timeline canvas 渲染+长按添加/删除)；审核修复 listMarkers 信封解析/DeleteMarker project_id 鉴权/freezeHandler 帧重叠(right.In=frame+1)/blur 背景reverse/handleFreeze+handleReverseToggle flushTransform/handleReverseToggle 乐观回滚+setCanRedo。
- V11 (2026-06-25): P1 第四批功能实现：sources 表扩展 waveform_path 列；L-04 音频波形显示(FFmpeg f32le PCM 降采样+JSON 缓存+Timeline canvas 半透明镜像渲染+按 clip in/out_frame 裁取对应片段)；L-12 手机本地上传(multipart 上传端点+扩展名白名单+2GB 限制+路径穿越防护+SourceBrowser 上传按钮+进度条)；审核修复波形坐标系裁取/上传大小限制/PCM -vn 减开销/上传按钮 disabled/失败文件清理。
- V12 (2026-06-25): P1 第五批功能实现：新增 keyframes 表(id/clip_id/property/time_sec/value/easing/created_at)；L-08 关键帧动画(keyframe CRUD API+Timeline 菱形标记按属性着色+长按删除+ParamPanel ◇开关按钮+PreviewPlayer 插值预览 linear/ease_in/ease_out/ease_in_out+导出 sendcmd 命令文件动态 eq 滤镜)；审核修复调速时间基准(outTime 不乘 speed)/Undo/Redo 恢复关键帧(SnapshotData 结构+向后兼容)/API 项目归属校验(ClipBelongsToProject/KeyframeBelongsToProject)/sendcmd 文件清理/split/duplicate 关键帧转移/easing 白名单。
- V13 (2026-06-25): 切片21全量审核：后端11包+前端24组件代码审核，发现后端5高危/6中危/7低危、前端1高危/5中危/7低危（详见 docs/review-slice21-full-audit.md）；Docker API 冒烟全通过(健康/登录/项目/素材/片段/存储/导出/undo)；Go 单测+前端154测试+tsc+build 全通过；Ollama qwen3-vl:4b 多模态评估(加载后2.5s/40tokens，24tps，可做轻量任务，复杂AI建议云端)；同步 CLAUDE.md 至 AGENTS.md V12。
- V14 (2026-06-25): 切片22 P0高危修复：F1 调速播放头推进量补偿(intervalMs/1000*speed)；B3/B4 Undo/Redo+restoreProject 全事务化(ReplaceClipsTx/restoreProjectTx+包装)；B5 split/duplicate 关键帧操作错误检查；B2 重命名导出同时重命名磁盘文件(os.Rename+路径穿越校验)；B1 复制项目含 clips+markers+keyframes(DuplicateProjectData+ID映射)；F2 frame_fps 推广至 EditorPage/PreviewPlayer/Timeline(导出 fpsOfClip)；顺手修复 splitHandler ListClips error 忽略。Go11包+前端157测试通过，subagent 审核无回归。
- V15 (2026-06-25): 切片23 P1中危修复：B6 CopyKeyframes 事务化；B7 优雅关闭顺序(importQueue先于st.Close)；B8 WS OriginPatterns替换InsecureSkipVerify；B9 删除项目时清理frames缓存；B10 导出Probe每片段独立10s超时；B11 easing单独更新(GetKeyframe读现值)；B15 importBatch去重(QuickHash+FindSourceByHash)；F3 refresh try/catch；F4 关键帧加载竞态(kfReqId ref)；F5 pasteClip类型化(j()容错+try/catch)；F6 handleMuteToggle失败回滚。Go11包+前端157测试通过，subagent 审核无回归。
- V16 (2026-06-25): 切片24 P2低危修复：B12 rand.Read错误检查(panic)；B13 确认Phase1已修复(Undo全链路error检查)；B14 hash.Seek错误检查；B16 ensureColumn白名单校验(sources/clips/projects)；B17 导出归属校验(exportBelongsToUser)；B18 source归属校验(frameHandler/stripHandler/waveformHandler校验ProjectID)；F8 OfflineBanner移除onReadonly死逻辑；F9 EditorPage移除3处as any；F10 onBlur清除pendingRef避免双保存；F11 api.ts j泛型化+消除3处any(MissingItem/OrphanItem/ProgressMsg)；F12 Timeline mountedRef防卸载setState；F13 SourceBrowser browse添加catch。Go11包+前端157测试通过，subagent 审核无回归。审核修复全部完成(P0 7项+P1 11项+P2 12项=30项)。
- V17 (2026-06-25): 切片25 L-07 AI操作日志基础：新增 user_actions 表(id/project_id/action_type/clip_id/params_json/created_at)+索引+DeleteProject级联删除；store层 LogAction/ListActions/ActionSummary 方法；api层 12个编辑handler埋点(split/delete/trim/move/merge/duplicate/transform/speed/volume/batch_delete/freeze/reverse)+失败不阻塞；GET /actions + /actions/summary 端点；前端 ActionSummaryPanel 组件(中文标签映射+加载/错误态+卸载保护)+ExportPage集成+5测试；审核修复 listActions 类型不匹配(j<{actions:UserAction[]}>)。Go11包+前端162测试通过，subagent 审核通过(1缺陷已修复)。
- V18 (2026-06-25): 切片26 多轮审核打磨修复：后端中危3项(appendClip/pasteHandler/replaceHandler source归属校验+interpolateKeyframes除零防护+copyAttrsHandler扩展色彩/音频/调速字段)+低危4项(missingHandler全IO错误/deleteAllExportsHandler ListExports错误检查/store层5处Scan错误检查)；前端中危5项(调速片段源帧换算乘speed+播放循环advancePerTick去speed防speed²+Timeline stepSec除speed+音量防抖切换/卸载flush+切换片段skipNextDebounce)+低危3项(波形mountedRef检查+SourceLibrary refresh try/catch+SourceBrowser any消除)；补充测试(API /actions端点2Go测试+ExportPage集成1前端测试=前端163)；同步文档(已完成功能补L-07+组件位置补ActionSummaryPanel/SourceBrowser/keyframeMath+P0计数修正7项=30项)。Go11包+前端163测试通过，多轮subagent审核通过。
- V19 (2026-06-25): 切片27 P0前置审核修复+循环B四轮打磨：后端3高危(H-1会话锁Refresh续期覆盖18个handler+H-2 editWithHistory改用PushHistoryAndReplaceTx事务化+H-3 freezeHandler关键帧转移坐标修正除以fps*speed)；前端5高危(H1 handleSplit漏乘speed+H2/H3乐观更新失败回滚state/clips+H4 interpolateKeyframes除零防护dt<=0+H5 kfReqId ref防关键帧切换竞态)；中危精选(M-1离线只读守卫覆盖26处写handler含9个group/undo-redo+5个inline+粘贴按钮+flushTransform防抖+M-2 SourceBrowser上级按钮改前缀匹配防路径穿越+M-3 L-07埋点补全11个handler+editWithHistory全链路事务化+freezeHandler转移条件改>=freezeEndSec避免负time_sec+splitHandler关键帧坐标一致性除以fps*speed+aspectHandler+8个项目级handler锁续期)；死代码清理(ProbeDurationSec/onSeek prop/重复cleanup effect合并)；新增19测试(8后端:TestRefreshExtendsTTL/TestEditHandlerRefreshesLock/TestPushHistoryAndReplaceTxRollback/TestFreezeTransfersKeyframes/TestFreezeAtLastFrame/TestCopyAttrsLogsAction/TestSplitTransfersKeyframes/TestSplitTransfersKeyframesWithSpeed+11前端:4个speed档位+4个H2/H3回滚+2个H5竞态含A→B→C三次切换+1个H4除零)；Go11包+前端175测试通过，4轮4维度subagent审核(安全/正确性/性能/测试覆盖)全部通过。
- V20 (2026-06-25): 切片28 L-06 AI策略计划生成：新增ai_plans表(id/project_id/plan_json/status/created_at+FK CASCADE+project_id索引)+store CRUD；新增internal/llm包(Client接口+CloudClient DeepSeek 30s超时+1次重试2s退避+OllamaClient多模态缩略图描述+PlanInput/PlanOutput/PlanItem结构体)；config新增LLMConfig(Provider/APIKey/Endpoint/Model)；main.go按provider注入LLMClient；4个API端点(POST /generate收集素材元数据调用LLM存计划+POST /:pid/apply plan_json schema校验逐项执行split/delete/transform/speed冲突跳过207+PushHistoryAndReplaceTx事务化+全部skipped跳过事务+items上限200+POST /:pid/reject+GET /)；LLM响应4MB上限；前端api.ts新增AIPlan/AIPlanItem类型+parsePlanItems容错+4个API函数；Timeline新增planItems prop+独立overlay canvas层(split蓝/delete红/transform紫/speed绿半透明矩形+视口裁剪+接受/拒绝按钮+applyingPlan disabled)；EditorPage新增aiPlan state+生成按钮(loading态)+3个handler(离线守卫+apply/reject loading态+reject后更新aiPlans状态)；ParamPanel新增AI建议区块(按currentClipIndex过滤+参数显示+接受/拒绝按钮)。新增19测试(7后端:TestGenerateAIPlan/TestGenerateAIPlanLLMFailure/TestApplyAIPlan/TestApplyAIPlanInvalidJSON/TestApplyAIPlanConflictSkipped/TestRejectAIPlan/TestListAIPlans+6 LLM:TestCloudClientGenerate/TestOllamaClientDescribeImage/TestCloudClientRetry/TestCloudClientAllRetriesFail/TestNewCloudClientDefaults/TestNewOllamaClientDefaults+4 store:TestCreateAIPlan/TestListAIPlans/TestUpdateAIPlanStatus/TestDeleteProjectCascadesAIPlans+12前端:6 api+3 Timeline+3 EditorPage)。Go12包+前端187测试通过，5维度subagent审核(安全/正确性/性能/UX/测试覆盖)全部通过。
- V21 (2026-06-26): 切片29 L-05 AI学习剪辑策略：新增internal/ai包(AnalyzeActionPatterns统计5维度PatternStats:平均片段时长/切点频率/删除片段特征/保留片段特征/常用变换/旋转分布/缩放分布/调速分布+GeneratePersonalizedSuggestion按spec表格5类建议:suggest_split(>avg×1.5且>5s)/suggest_delete(<avg×0.5且<2s)/suggest_keep([avg×0.8,avg×1.2])/suggest_rotate(非零旋转占比>30%且当前rotation==0)/suggest_zoom(scale>1.5占比>30%且scale<=1.0)+默认keep)；新增ai_suggestions表(id/project_id/clip_id/suggestion_type/time_sec/status/created_at+FK CASCADE+pending/accepted/rejected三态)+ai_strategy_weights表(project_id PK/weights_json/updated_at)；新增user_actions表session_id/suggested_by_ai字段(幂等迁移)；store层CreateAISuggestion/ListAISuggestions/UpdateAISuggestionStatus/GetAdoptionRate(返回4元组SQL聚合)/GetPendingAISuggestion(复用pending记录避免分母稀释)/UpdateStrategyWeights(mutex+事务串行化EMA公式w*0.9+d*0.1)；api层4个AI建议端点(GET /ai-suggestion?clip_id+POST /:sid/accept+POST /:sid/reject+GET /adoption)+项目归属校验(projectBelongsToUser)+状态机(非pending返回409)+session_id用SHA-256哈希前16位存储防token泄露+logAction后调用ai.InvalidatePatternCache(pid)失效缓存+undo/redo/deleteProject也失效缓存+updateWeightsForAction映射补全(move/freeze/reverse/volume→keep)+goroutine panic recover+store白名单(user_actions/suggestionType 5类/status 3类)；AnalyzeActionPatterns进程内缓存(patternCache+patternClips)+ListActionsByTypes SQL过滤(delete/batch_delete/transform)+limit降到100+GeneratePersonalizedSuggestion复用AnalyzeActionPatterns的clips避免重复查询+缓存命中深拷贝避免污染；前端AISuggestionBubble组件(触摸目标44pt+气泡位置top:36避让timecode bar+5类建议文案拼接s.message理由+×关闭按钮+loading骨架"AI思考中…"+React.memo包裹)+EditorPage集成(aiReqId ref防A→B→C竞态+handleAcceptSuggestion调换顺序先编辑后accept失败不回滚suggestion保持pending+失败toast"应用建议失败"+成功toast"已应用AI建议"+getAISuggestion失败toast"AI建议暂不可用"+suggested_by_ai字段注释明确未实现留TODO)。新增29测试(后端12:TestAnalyzeActionPatterns/TestAnalyzeActionPatternsCached/TestInvalidatePatternCache/TestGeneratePersonalizedSuggestion/TestUpdateWeightsForActionMapping(表驱动15 case)/TestGetAISuggestionReusePending/TestAcceptAlreadyAcceptedReturns409/TestAISuggestionProjectOwnership/TestLogActionSessionHashed/TestGetAdoptionRateEndpoint/TestCreateAISuggestionInvalidType/TestUpdateAISuggestionStatusInvalidStatus/TestGetPendingAISuggestion/TestUpdateStrategyWeightsConcurrent(50 goroutine)/TestListActionsByTypes/TestDeleteProjectCascadesStrategyWeights+前端8:AISuggestionBubble 4类(H1触摸高度/M3 message拼接/M4 onClose/M5 loading骨架)+EditorPage 4类(H1 A→B→C竞态/H2失败回滚/M2成功toast/suggest_keep不渲染))。Go13包+前端214测试通过，5维度subagent审核循环(安全/正确性/性能/UX/测试覆盖)全部通过(4轮修复迭代:11项必修+8项遗留打磨)。
- V22 (2026-06-26): 切片30 L-07完整版+性能优化：L-07完整版(user_actions加before_state/after_state TEXT字段幂等迁移+LogAction签名扩展9参数+logActionSnapshot/clipsSnapshotJSON helper+8个结构操作handler split/delete/merge/move/duplicate/batch_delete/freeze/reverse 传 before/after JSON快照+transform/speed/volume等参数操作复用params_json不写快照避免高频编辑数据库膨胀；GET /actions/timeline + actionTimelineHandler 按时间排序 limit 200+GET /actions/report + actionReportHandler 返回 adoption含rate字段/action_distribution/edit_duration_sec/total_actions+ActionTimeRange 方法用 MIN/MAX 聚合替代 ListActionTimeline 避免加载大 JSON+parseActionTime 辅助函数兼容 RFC3339 和 SQLite 原生时间格式；前端 ActionSummaryPanel canvas 时间轴可视化 操作点+5个时间刻度(0/25/50/75/100% mm:ss)+触摸交互(onPointerDown命中检测±10px+tooltip absolute定位+onPointerLeave清空)+颜色图例(11种 action_type 色块与 ACTION_COLORS 一致)+错误态(timelineError state红色提示)+aria-label+高 DPI 适配；ExportPage 导出报告区块 采纳率进度条+操作分布标签云 span title 百分比+编辑时长统计)；
  性能优化(SQLite 索引补全 6+1 个 idx_clips_project_sortorder/idx_sources_project_hash/idx_exports_project/idx_markers_project_pos/idx_snaps_project_stack_seq/idx_keyframes_clip_time/idx_user_actions_project_created+删除冗余 idx_user_actions_project DROP INDEX IF EXISTS 迁移幂等；导出 probe 并行化 errgroup N×10s→~10s+_ = g.Wait() 死代码清理；React.memo 包裹 11 个组件 PreviewPlayer/Timeline/ParamPanel/ClipToolbar/GroupToolbar/SourceBrowser/SourceLibrary/ExportPage/ExportedList/ActionSummaryPanel/AISuggestionBubble；useMemo 稳定 clipStarts/currentClip/currentFps/currentSrcFrame + refresh 包 useCallback + 7 个 inline 回调 useCallback 化 handleStatusRetry/handlePreviewSeekSec/handlePreviewTransformChange/handleTimelineScroll/handleTimelineZoom/handleSourceBrowserImport/handleSourceLibraryAdd；Canvas 分层 静态层离屏 canvas useRef + staticDirtyRef prevViewRef 追踪 scrollSec/pxPerSecond/imgVersion/waveformVersion 任一变化标记脏 + 动态层每帧重绘；高 DPI 适配 canvas.width=W*dpr + ctx.setTransform(dpr,0,0,dpr,0,0)；ResizeObserver 监听容器尺寸变化防抖 200ms+特性检测 typeof ResizeObserver === "undefined" + Timeline 响应式 W useState + setW(Math.max(320,round(w)))；React.lazy 懒加载 ExportPage/SourceBrowser/SourceLibrary + ActionSummaryPanel + Suspense；PreviewPlayer seek rAF 节流 pendingSeekRafRef + pendingSeekValueRef + 暂停→播放时 cancelAnimationFrame)；
  循环B多轮审核修复(5维度5轮迭代+19测试新增)：第一轮修复(6高危+5中危+10低危 Timeline 静态层脏标记追踪/actionReportHandler rate字段/reverseHandler before_state快照污染修复/NULL→string COALESCE 扫描 ListActions/ListActionTimeline/ListActionsByTypes 三处/inline 回调 useCallback 化/PreviewPlayer seek rAF 暂停→播放时取消/ActionSummaryPanel 颜色索引错位 valid 数组/Timeline 静态层重建测试混淆变量/React.memo 测试与组件脱钩用 vi.importActual)；第三轮修复(11项 4后端 generateAIPlanHandler/listAIPlansHandler/listActionsHandler/actionSummaryHandler 补 projectBelongsToUser 校验+删除冗余 idx_user_actions_project+3前端 Timeline PreviewPlayer RO 特性检测+canvas aria-label+容器响应式 W useState+5前端 ActionSummaryPanel 触摸交互+颜色图例+时间刻度+错误态+aria-label+2前端 ParamPanel 按钮命中区 minHeight 44 + ExportPage span title 百分比)；第五轮修复(2项 P0 applyAIPlanHandler/rejectAIPlanHandler 补 projectBelongsToUser 校验+14测试新增 6后端 TestListActionsNotFound/TestListAIPlansNotFound/TestGenerateAIPlanNotFound/TestApplyAIPlanNotFound/TestRejectAIPlanNotFound/TestDropIndexIdempotent+8前端 Timeline 320钳位+ActionSummaryPanel 命中检测/tooltip/5刻度/11类型色块+ParamPanel btnStyle minHeight+ExportPage total=0 除零+PreviewPlayer 卸载取消 rAF)；
  新增依赖 golang.org/x/sync v0.21.0；新增21测试(后端10: TestLogActionWithSnapshot/TestListActionTimeline/TestIndexesExist/TestListActionsNullHistoricalRows/TestActionTimeRange/TestGetActionTimeline/TestGetActionReport/TestGetActionReport_EmptyProject/TestReverseSnapshot/TestExportProbeParallel + 11测试第五轮新增 = 21；前端14新增: Timeline dpr=2/1/0+静态层重建+RO不支持+W钳位+aria-label+PreviewPlayer seek rAF节流+RO不支持+卸载取消rAF+EditorPage React.memo+ActionSummaryPanel canvas aria-label/错误态/颜色图例/命中检测/tooltip/5刻度/11类型+ParamPanel btnStyle+ExportPage span title/total=0)。Go13包+前端244测试通过，5维度subagent审核循环(安全/正确性/性能/UX/测试覆盖)全部通过(6轮迭代)。

## 概述
Go (Gin) + React (Vite/TS) 视频编辑器，SQLite 存储，FFmpeg 媒体处理，Docker 部署。
用户通过 NAS（飞牛 OS）运行，当前在 Windows Docker 调试，通过 Tailscale 从手机端浏览器访问。

## 启动方式
```bash
cd e:\Qin\ai\new_docket_cut
# 重建并后台运行（Windows 用 local override 去掉 /dev/dri）
docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build
# 访问 http://localhost:8080 登录 admin/admin
# 手机访问 http://192.168.192.24:8080 或 http://100.126.76.54:8080
```

## 测试命令
```bash
go test ./... -short            # Go 全量测试
cd web && npx vitest run        # 前端测试（务必在 web/ 目录运行，否则用默认 node 环境会报 document is not defined）
cd web && npx tsc -b            # TypeScript 类型检查
cd web && npm run build         # 生产构建
```
> 注意：`go test` 会把 shell 工作目录切到仓库根；之后跑前端测试务必先 `cd web`。

## 已完成功能
项目 CRUD、素材导入（QuickHash 去重、FFprobe 探测）、720p/480p 代理生成、strip 缩略图（tile 10x10）。
时间线编辑：段 split/trim/delete/reorder/merge/duplicate + undo/redo（≥50 步快照栈）。
Canvas 时间线渲染（固定中线播放头、交替色块、自适应刻度尺）、单指拖动滚动 + 双指捏合缩放。
Clip 变换（tx/ty/scale/rotation/fit_mode/flip_h/flip_v）入库 + 预览 CSS transform。
ParamPanel + PreviewPlayer（代理视频预览 + playInline + seek + 手势 + 0.5/1/2/4x 调速）。
导出：从源裁剪 + 应用变换 + 音频拼接 + 重试 + 参数配置 + exports 记录管理。
持久视频分组（group_id + 7 个纯函数 + API + 前后端）：新建/加入/移出/删除/复制/整组移动/解散；已分组时禁用单片段结构操作。
分辨率档位 480p/720p/1080p/2k/4K，**按输出比例计算具体宽高**；粘贴属性剪贴板；素材库显示分辨率/帧数。
P1 第一批：调速持久化(0.5/1/2/4x + 导出 setpts/atempo)、每段音量/静音(滑块+静音按钮+导出 volume/anullsrc)、批量删除(多选模式+残组自动解散)。
P1 第二批：色彩调色(亮度/对比度/饱和度/色温/色调 eq+colorbalance 导出+CSS filter 预览)、音频淡入淡出(afade 导出)、模糊背景填充(fit_mode=blur boxblur 导出+模糊 video 层预览)。
P1 第三批：定格帧(freezeHandler 拆分插入单帧片段+ClipToolbar ❄按钮)、倒放(reverse 字段+导出 reverse/areverse 滤镜+ParamPanel 开关)、标记点(独立 markers 表+CRUD+Timeline canvas 渲染+长按添加/删除)。
P1 第四批：音频波形显示(FFmpeg PCM 降采样+JSON 缓存+Timeline canvas 半透明镜像渲染+按 clip 裁取)、手机本地上传(multipart 端点+扩展名白名单+2GB 限制+SourceBrowser 上传按钮+进度条)。
P1 第五批：关键帧动画(keyframes 表+CRUD API+Timeline 菱形标记按属性着色+ParamPanel ◇开关按钮+PreviewPlayer 插值预览 4 种缓动+导出 sendcmd 动态 eq 滤镜+Undo/Redo 恢复关键帧+Split/Duplicate 关键帧转移)。
L-07 AI操作日志基础(user_actions 表+12 个编辑 handler 埋点+操作摘要面板+GET /actions+/actions/summary 端点)。

## 组件位置
- Go 后端：`internal/api/api.go`（路由+handlers）、`internal/store/store.go`（DB CRUD）、`internal/timeline/ops.go`（段编辑纯函数）、`internal/timeline/group.go`（分组纯函数）、`internal/timeline/frame.go`（帧↔秒换算）、`internal/media/export.go`（导出 filter_complex）、`internal/media/probe.go`（FFprobe）、`internal/media/waveform.go`（音频波形提取）、`internal/llm/llm.go`（LLM 客户端：DeepSeek 云端 + Ollama 本地多模态）、`internal/ai/ai.go`（AI 学习剪辑策略：操作模式分析+个性化建议+策略权重缓存）
- 前端：`web/src/EditorPage.tsx`（主编排）、`web/src/PreviewPlayer.tsx`（预览+手势+调速）、`web/src/Timeline.tsx`（canvas 时间线+标记点渲染）、`web/src/ExportPage.tsx`（导出参数）、`web/src/ExportedList.tsx`（导出记录列表）、`web/src/ActionSummaryPanel.tsx`（操作摘要面板）、`web/src/ProjectsPage.tsx`（项目列表页）、`web/src/LoginPage.tsx`（登录页）、`web/src/OfflineBanner.tsx`（离线提示横幅）、`web/src/StatusToasts.tsx`（状态提示）、`web/src/exportDims.ts`（分辨率档位→宽高，与后端一致）、`web/src/GroupToolbar.tsx`、`web/src/ParamPanel.tsx`、`web/src/SourceLibrary.tsx`、`web/src/SourceBrowser.tsx`（素材浏览+上传）、`web/src/timelineMath.ts`、`web/src/keyframeMath.ts`（关键帧插值算法）、`web/src/api.ts`、`web/src/ClipToolbar.tsx`（片段工具栏+定格按钮）、`web/src/transform.ts`（色彩滤镜 CSS 生成）、`web/src/mediaFmt.ts`（媒体格式化工具）

## Bug 修复记录（原「已知待修复」清单）
- **Bug 1 ✅** 调速播放帧推进间隔不随 speed 变化 → `PreviewPlayer` 播放循环 useEffect 依赖加入 `speed`、直接用 `speed` 计算间隔。
- **Bug 2 ✅** 移动片段后播放头用陈旧 clips 计算 → `handleMove` 改用 `moveClipDir` 返回的新顺序 + 纯函数 `scrollFrameForOffset` 还原片段内相对位置。
- **Bug 3 ⏹️ 非代码缺陷** 导出 vcodec 为空 → `main.go` 注入 `media.VideoCodec`，`api.go` 空值回退 config，逻辑正确。仅需真机验证。
- **Bug 4 ✅** 粘贴属性不立即落库 → 粘贴时立即 `apiSetTransform` 持久化，不再仅依赖 800ms 防抖。
- **Bug 5 ✅** 导入 out_frame 用硬编码 fps 估算有误 → 前端传 `out_frame:0`，后端按源真实 fps 计算全时长。
- **Bug 6 ✅** 右移片段插入视频组内部 → 新增组感知纯函数 `MoveClipDir` + `move-dir` 端点，单片段移动整体跨越相邻组。
- **Bug 7 ✅** 导出分辨率需显示具体宽高 → 新增 `exportDims.ts`，按输出比例展示「档位 (宽×高)」，随比例变化。
- **Bug 8 ✅（审核补修）** `MoveGroup` 整组移动经过另一相邻组时拆散对方组 → 改为整体跨越邻块。
- **Bug 9 ✅（审核补修）** `InsertAfter` 在组内片段后插入会破坏组连续性 → 改为插到整组块之后。

## 规格变更
- **4K 不再固定 4096×2160**：按输出比例计算（16:9→3840×2160，9:16→2160×3840），前后端 `outputDims` 一致。
- **帧↔秒换算改用源真实 fps**：新增 `effectiveFPS(srcFps, fallback)`（源 fps 四舍五入取整，无效回退默认）。`appendClip`/`pasteHandler`/`export` 及前端时间线/预览/导出帧率默认均改用源真实 fps，不再写死 30。

## 已知限制与待办（本轮 code-review 审核发现）
- **[已修复] 历史片段 fps 重解释**：clips 表新增 `frame_fps` 列，启动时 `MigrateFrameFPS` 自动迁移历史片段（30fps 基准→源真实 fps），幂等执行。新片段通过 `AppendClipWithFPS`/`pasteHandler`/`replaceHandler` 设置 `frame_fps`。
- **[已修复] 导出帧率孤值**：`ExportPage` 的 `fpsOptions` 已包含当前 `fps`，切换片段后下拉不会为空。
- **[已修复] 粘贴属性双重历史**：`EditorPage` 新增 `skipNextDebounce` ref，粘贴属性时跳过防抖 effect 的重复保存。
- **[已修复] 前后端 fps 取整一致性**：`timelineMath.ts::fpsOf` 和 `PreviewPlayer.tsx::clipFps` 改为 `Math.round`，与后端 `effectiveFPS` 一致，修复 NTSC 源（29.97/23.976）帧级偏差。
- **[已修复] 0 时长源 → 0 长片段**：`appendClip` 已校验 `DurationSec <= 0` 拒绝插入；`pasteHandler` 已添加 `InFrame >= 0` 校验和 `outFrame <= InFrame` 检查。
- **[已修复] 审核发现的高危/中危问题**：两阶段审核修复已覆盖全部 7 项高危和主要中危问题（安全鉴权、并发竞态、资源泄漏、错误处理、类型安全等），详见 V3/V4 修订记录。
- **[已清理] 死代码**：`moveClip`/`/move` 端点/`moveHandler` 已移除；`internal/timeline/ops.go` 的 `Reorder` 函数已移除；`timelineGesture.ts` 已移除。
- **[已解决] 混合 fps 时间线宽度**：时间线已改为按「秒」排布（分支 feature/timeline-time-based）：`timelineMath` 提供 `clipDurSec/clipStartsSec/clipAtSec/...`，`Timeline`/`EditorPage`/`PreviewPlayer` 用 `pxPerSecond/scrollSec/centerSec`，各片段宽度与时长成正比、刻度尺显示时间、播放头读数显示当前片段真实帧。
- **[已修复] 切片21全量审核发现 P0 项**：F1 调速播放头同步、B3/B4 Undo/Redo 事务化、B5 split/duplicate 关键帧错误检查、B2 重命名导出文件、B1 复制项目数据、F2 frame_fps 推广，详见 V14 修订记录和 `docs/superpowers/plans/2026-06-25-audit-fixes-phase5-p0.md`。
- **[已修复] 切片21全量审核发现 P1 中危项**：B6(CopyKeyframes事务)、B7(优雅关闭顺序)、B8(WS Origin)、B9(帧缓存清理)、B10(Probe独立超时)、B11(easing单独更新)、B15(importBatch去重)、F3(refresh catch)、F4(关键帧竞态)、F5(pasteClip类型化)、F6(静音回滚)，详见 V15 修订记录。
- **[已修复] 切片21全量审核发现 P2 低危项**：B12(rand.Read panic)、B14(hash.Seek错误检查)、B16(ensureColumn白名单)、B17(导出归属校验)、B18(source归属校验)、F8(OfflineBanner死逻辑移除)、F9(as any移除)、F10(onBlur双保存修复)、F11(j泛型化+any消除)、F12(Image onload卸载保护)、F13(SourceBrowser catch)，详见 V16 修订记录。B13 确认 Phase1 已修复。
- **审核修复全部完成**：切片21全量审核发现的 30 项问题(P0 7项+P1 11项+P2 12项)已全部修复并通过 subagent 审核。

## 验证方式
- 真机目视：手机浏览器访问上述地址，admin/admin 登录。
- 后端日志：`docker logs -f new_docket_cut-app-1` 查看导出失败原因。
- API 冒烟：登录后对项目做 新建分组→加入→复制→移动→删除→撤销→重做。

## 注意事项
- Windows Git 有 CRLF 警告（LF will be replaced by CRLF），可忽略。
- 所有导入素材源路径在容器内是 `/app/media/xxx`；本地调试确保 `./media` 目录有测试视频。
- 不用 `/dev/dri`（Windows 无 QSV），`config.yaml` 配 `vcodec: libx264`。
- 前端构建产物在 `web/dist/`，Dockerfile 自动 `npm ci + npm run build`。
- 代码注释用中文；代码字符串/用户可见文案用英文；标识符用英文；commit message 用中文；文件 UTF-8（无 BOM）。
