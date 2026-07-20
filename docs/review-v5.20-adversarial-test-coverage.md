# v5.20 对抗审核报告 — 测试覆盖维度

- **版本**：v5.20
- **维度**：测试覆盖
- **审核日期**：2026-07-20
- **依据**：`docs/superpowers/audit-checklist.md` §2.4 测试覆盖 6 项 checklist

## 审核范围

- `internal/store/store_test.go` — 6 个新测试
- `internal/api/api_test.go` — generateAIPlan 测试改造
- `internal/api/ai_plan_async_test.go` — 4 个新测试
- `internal/api/export_cancel_v515_test.go` — 3 个 retry_count 回归测试
- `internal/media/export_keyframe_test.go` — TestGenerateSendcmdFilesTruncation
- `web/src/api.test.ts` — generateAIPlan / getAIPlanStatus 改造
- `web/src/EditorPage.test.tsx` — 3 个轮询测试

## §2.4 6 项 checklist 评估

| checklist 项 | 评估 | 说明 |
|---|---|---|
| ① 边界覆盖 | 部分通过 | store 三态 + 已 failed 不被覆盖已测；90s 超时、marshal 失败、LLM panic 三个边界未测 |
| ② mock 假阳性 | 不通过 | TC-3 闭包复刻、TC-11 未验证 goroutine 完成 |
| ③ 断言强度 | 部分通过 | TC-6 / TC-7 断言偏宽松 |
| ④ cleanup 验证 | 部分通过 | unmount 已测但基线宽松；aiPlanPollId 自增取消未单独测 |
| ⑤ 跨平台 | 通过 | filepath.Join / t.TempDir 已正确使用 |
| ⑥ 回归测试 | 通过 | v5.19 P2-TC-5 / P2-TC-11 已补回归（但 TC-3 有假阳性风险） |

## 发现项明细

| ID | 严重度 | 文件 | 行号 | 问题描述 | 修复建议 |
|---|---|---|---|---|---|
| TC-1 | **P1** | internal/api/api.go | 5924-5951 | `runAIPlanGeneration` goroutine 缺 `defer recover()` panic 保护（跨安全/正确性/性能维度）。其他 4 处 goroutine（L871/L1493/L2817/L3018）都有 recover。若 LLM 调用或 json.Marshal panic，status 永远停在 'generating'。v5.20 测试未覆盖此 panic 路径。 | 1. 添加 defer recover()；2. 新增 `TestGenerateAIPlanPanicRecovers` 测试：注入会 panic 的 LLM mock，验证 status='failed' + last_error 含 "panic" |
| TC-2 | **P1** | internal/api/ai_plan_async_test.go | 27-68 | 90s 超时路径未直接测试。`TestGenerateAIPlanReturns202Immediately` 用 `delay=2s` 验证 POST < 1s 返回，但未验证 LLM `delay > 90s` 时 `ctx.Done()` 触发后 status='failed' + last_error 含 "context deadline exceeded"。 | 新增 `TestGenerateAIPlanTimeout` 测试：mock LLM delay=95s，POST 后轮询 GET 5s 内验证 status='failed' + last_error 含 "context deadline exceeded" |
| TC-3 | P2 | internal/api/export_cancel_v515_test.go | 697-751 | `TestExportRetryCountIncrementOnRetry` 是「闭包逻辑复刻」而非端到端测试。直接调用 `media.RunWithRetry` + 手动调 `st.UpdateExportRetryCount`，未通过 api.go 真实 export handler 路径。若 api.go 中 RunWithRetry 闭包被删/重构，此测试仍会通过。 | 改为端到端：通过 `Deps.RunExportFn` 注入会失败 2 次后成功的 ffmpeg mock |
| TC-4 | P2 | internal/media/export_keyframe_test.go | 375-429 | `TestGenerateSendcmdFilesTruncation` 未覆盖 export.go L419 `if outTime > dur0 { outTime = dur0 }` 截断分支。 | 新增 `TestGenerateSendcmdFilesOutTimeClamp`：构造 dur0 < float64(totalFrames)/fps 场景 |
| TC-5 | P2 | web/src/EditorPage.test.tsx | 563-687 | 3 个轮询测试均只推进 2s 触发首次轮询，未验证 EditorPage.tsx L1143 `deadline = Date.now() + 120000` 2min 整体超时路径。 | 新增 `it("轮询超过 2min → 显示「AI 计划生成超时，可重试」")` |
| TC-6 | P2 | web/src/EditorPage.test.tsx | 679 | 断言强度偏宽松：`toBeGreaterThanOrEqual(1)` 应为 `toHaveBeenCalledTimes(1)` 强断言。 | 改为 `expect(mockGetAIPlanStatus).toHaveBeenCalledTimes(1)` |
| TC-7 | P2 | internal/api/api_test.go | 1779, 1868 | `if g.StatusCode == 200` 后才 decode，否则静默跳过。 | 改为 `if g.StatusCode != http.StatusOK { t.Fatalf("GET want 200 got %d", g.StatusCode) }` |
| TC-8 | P2 | internal/api/ai_plan_async_test.go | 全文 | 启动期 RecoverStaleGeneratingPlans 调用 wiring 无端到端测试。计划文档 Task 5 提到 `TestRecoverStaleGeneratingPlansOnStartup`，但实际无此测试。 | 新增 `TestRecoverStaleGeneratingPlansOnStartup`：预置 generating 记录后启动 server，验证升级为 failed |
| TC-9 | P2 | internal/api/api.go | 5941-5946 | marshal 失败路径无单测覆盖 | 重构 marshalFn 注入 + TestGenerateAIPlanMarshalFailure |
| TC-10 | P2 | internal/api/ai_plan_async_test.go | 111-156 | 跨项目鉴权已覆盖，但未覆盖「未登录用户访问」401 场景 | 新增 `TestGetAIPlanStatusUnauth`：不调 /login 直接 GET，断言 401 |
| TC-11 | P2 | internal/api/ai_plan_async_test.go | 27-68 | `TestGenerateAIPlanReturns202Immediately` 未验证 goroutine 真的完成 LLM 调用 | 测试末尾追加轮询 GET 验证 final status='pending' |
| TC-12 | P2 | web/src/EditorPage.test.tsx | 658-687 | unmount 防泄漏测试用 `toBe(callsAfterFirstPoll)` 增量断言，但 `callsAfterFirstPoll` 自身是 `>= 1` 的宽松值 | 配合 TC-6 修复：先固定 `toHaveBeenCalledTimes(1)`，unmount 后再 `toHaveBeenCalledTimes(1)` 验证未增加 |

## 汇总

- **P0**：0 项
- **P1**：2 项（TC-1 runAIPlanGeneration 缺 defer recover 测试、TC-2 90s 超时路径未测）
- **P2**：10 项（TC-3 至 TC-12）

## 主要风险

1. **panic 路径无兜底**（TC-1）：runAIPlanGeneration 是 v5.20 新增的唯一不带 recover 的 goroutine，与既有 4 处 goroutine 模式不一致
2. **超时路径无验证**（TC-2）：90s jobContext 是 spec 明示的关键边界，但无测试验证超时后状态转换
3. **回归测试假阳性**（TC-3）：v5.19 audit P2-TC-11 补的 retry_count 测试是「闭包逻辑复刻」

## 已良好覆盖

- store 层三态转换 + last_error 持久化
- RecoverStaleGeneratingPlans 不覆盖已 'failed' 记录的边界
- 跨项目鉴权（plan.ProjectID != URL pid → 404）
- POST 立即返回 202 不阻塞
- maxSendcmdFrames=200000 截断防 OOM
- unmount 后轮询停止（已有测试，但断言强度待加强）
- 跨平台路径（filepath.Join / t.TempDir 正确使用）

## 建议补充的测试

| 优先级 | 测试名 | 覆盖项 |
|---|---|---|
| P1 | TestGenerateAIPlanPanicRecovers | TC-1 |
| P1 | TestGenerateAIPlanTimeout | TC-2 |
| P2 | TestGenerateSendcmdFilesOutTimeClamp | TC-4 |
| P2 | EditorPage "轮询超过 2min → 显示超时" | TC-5 |
| P2 | TestRecoverStaleGeneratingPlansOnStartup | TC-8 |
| P2 | TestGenerateAIPlanMarshalFailure | TC-9 |
| P2 | TestGetAIPlanStatusUnauth | TC-10 |

## 结论

v5.20 测试覆盖整体质量良好，但存在 2 项 P1 严重缺口：TC-1 panic 路径 + TC-2 90s 超时。建议在 tag v5.20 前补齐。
