# v5.19 对抗性审核报告 — 测试覆盖维度

- 审核员：测试覆盖维度 subagent
- 审核目标：new_docket_cut v5.19（HEAD `26561bc`，基于 v5.18）
- 审核依据：`docs/superpowers/audit-checklist.md` §2.4（6 项测试覆盖 checklist）
- 审核范围：L-05 AI 学习剪辑策略 / L-06 LLM 与 AI Plan / L-07 操作日志 / 关键帧动画 / markers / 时间线核心 / v5.14-v5.18 改动回归
- 不在范围：`docs/agent-prompt-v5.18.md`、resume §8 POC、后端动态超时、L-11 APK 真机构建、需求/UI 变更
- 输出原则：只审核不修复；推测必标「待验证」；绝对路径+精确行号

---

## 1. 审核范围与方法

### 1.1 审核目标模块

| 模块 | 后端文件 | 后端测试 | 前端文件 | 前端测试 |
|------|----------|----------|----------|----------|
| L-05 AI 学习剪辑策略 | `internal/ai/ai.go` (341 行) | `internal/ai/ai_test.go` (364 行) | — | — |
| L-06 LLM 客户端 | `internal/llm/llm.go` (292 行) | `internal/llm/llm_test.go` (188 行) | — | — |
| L-06 AI Plan handlers | `internal/api/api.go` L5854-6112 | `internal/api/aiplan_round4_test.go` (142 行) + `api_test.go` L6193-6224 | `web/src/Timeline.tsx` AI overlay | `web/src/Timeline.test.tsx` L146-199 |
| L-07 操作日志 | `internal/api/api.go` action handlers | `internal/api/api_test.go` L818-1146 | `web/src/ActionSummaryPanel.tsx` | `web/src/ActionSummaryPanel.test.tsx` (300 行) |
| 关键帧动画 | `internal/media/export.go` L290-450 | `internal/media/export_keyframe_test.go` (367 行) | `web/src/keyframeMath.ts` (35 行) | `web/src/keyframeMath.test.ts` (153 行) |
| markers | `internal/api/api.go` L5507-5625 | `internal/api/api_test.go` L3774-3812, L5509-5640 | — | — |
| 时间线核心 | `internal/timeline/ops.go` (195 行) / `frame.go` / `transform.go` / `group.go` | `ops_test.go` (71 行) / `frame_test.go` (32 行) / `transform_test.go` (28 行) / `group_test.go` (150 行) | `web/src/timelineMath.ts` (131 行) | `web/src/timelineMath.test.ts` (210 行) |
| v5.15 export cancel | `internal/api/api.go` L1164-1215, L1527-1583, L1960-1987 | `internal/api/export_cancel_v515_test.go` (630 行) | — | — |
| v5.16 WS pubExportProgress | `internal/api/api.go` L1021-1042 | `internal/api/export_ws_v516_test.go` (246 行) | `web/src/ExportPage.tsx` | `web/src/ExportPage.test.tsx` (955 行) |
| v5.18 跨项目粘贴空 hash 回退 | `internal/api/api.go` L4080-4197 | `internal/api/api_test.go` L2411-3108 | `web/src/EditorPage.tsx` L1426-1470 | `web/src/EditorPage.paste.test.tsx` (54 行) + `EditorPage.test.tsx` L1041-1078 |

### 1.2 审核方法

1. 依据 `docs/superpowers/audit-checklist.md` §2.4 六项 checklist 逐项扫描上述文件
2. 优先关注 AI/LLM/关键帧/markers 模块（最近未深度复审）
3. 复核 v5.14-v5.18 改动是否配套回归测试
4. 推测项必须标「待验证」，不写成已确认 Bug
5. 使用 Grep/Read/Glob 交叉验证（避免单一工具盲区）

---

## 2. 6 项 Checklist 逐项结论

### 2.1 边界：纯函数测试 0/负数/异常/NaN/MAX_SAFE_INTEGER

**结论：部分满足，存在 5 处边界盲区**

#### 已确认覆盖（证据）

- `internal/ai/ai_test.go` L236-260 `TestNormalizeRotation`：13 case 覆盖 0/90/180/270/360/45/-90/200/44/134
- `internal/ai/ai_test.go` L263-282 `TestScaleBucket`：7 case 覆盖 0.5/0.99/1.0/1.2/1.5/1.51/2.0
- `internal/ai/ai_test.go` L93-233 `TestGeneratePersonalizedSuggestion`：8 case 含 avg=0 fallback、split 优先于 rotate
- `internal/timeline/frame_test.go` L20-31：覆盖 fps=0 边界（`TestFramesToSecondsZeroFPS`/`TestSecondsToFramesZeroFPS`）
- `web/src/keyframeMath.test.ts` L91-113：H4 除零防护 2 case（重复 time_sec）
- `web/src/timelineMath.test.ts`：pinchZoom dist0=0、thumbSlots 0 边界、stripTileIndex 负数、clipDurSec speed factor

#### P2-TC-1 边界盲区：`clipDurationSec(FrameFPS=0)` 回退 30 缺独立单测（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\internal\ai\ai.go` L51-57
- 代码：
  ```go
  func clipDurationSec(c store.Clip) float64 {
      fps := c.FrameFPS
      if fps <= 0 {
          fps = 30
      }
      return float64(c.OutFrame-c.InFrame) / float64(fps)
  }
  ```
- 现状：仅通过 `TestAnalyzeActionPatterns`（ai_test.go L21-23 全部 frame_fps=30）间接覆盖；无独立测试验证 `FrameFPS=0/-1` 时回退到 30 的行为
- 风险：若未来重构改为 `fps = 60` 默认值，间接测试不会失败（30 仍是测试输入），导致回退行为静默漂移
- 修复建议：补 `TestClipDurationSecZeroFPSFallback` 单元测试，断言 `FrameFPS=0` 时 `clipDurationSec(Clip{InFrame:0, OutFrame:30, FrameFPS:0}) == 1.0`
- 验证方法：`go test ./internal/ai -run TestClipDurationSecZeroFPSFallback`

#### P2-TC-2 边界盲区：`GeneratePersonalizedSuggestion` NaN 输入未测（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\internal\ai\ai.go` L204-272
- 现状：8 case 表驱动覆盖正常值与 avg=0，未测 `clipDurSec=NaN`/`clipRotation=NaN`/`clipScale=NaN`/`stats.AvgClipDurSec=NaN`
- 风险：NaN 比较全部返回 false，会跳过 split/delete/keep/rotate/zoom 全部分支，最终落到默认 `suggest_keep`，但此行为未被显式锁定
- 修复建议：补 1 case `clipDurSec=NaN, avg=10` 验证返回 `suggest_keep`（显式锁定 NaN 走默认分支的行为）
- 验证方法：在 `TestGeneratePersonalizedSuggestion` tests 切片追加 case

#### P2-TC-3 边界盲区：`TopTransforms n=0` 未测（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\internal\ai\ai.go` L275-293
- 代码：`if n > len(list) { n = len(list) }` 后 `out := make([]string, n)`，n=0 时返回空 slice
- 现状：`TestTopTransforms`（ai_test.go L285-303）只测 n=2 与 n=10，未测 n=0/n=-1
- 风险：n=-1 时 `make([]string, -1)` 会 panic（runtime error: makeslice: len out of range）；n=0 行为隐式正确但未锁定
- 修复建议：补 n=0 case 期望空 slice；补 n=-1 case 期望 panic 或防御性返回空 slice（取决于设计意图，建议加 `if n < 0 { n = 0 }` 防御）
- 验证方法：`go test ./internal/ai -run TestTopTransforms -v` 追加 case

#### P2-TC-4 边界盲区：`FitScale` 除零未测（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\internal\timeline\transform.go` L6-19
- 代码：`sx := float64(outW) / float64(srcW)` 在 `srcW=0` 时产生 `+Inf`
- 现状：`TestFitScaleContainCover`（transform_test.go L7-16）仅测 1920×1080→1080×1920 正常值
- 风险：若调用方传入 `srcW=0`（如未初始化的 source），`FitScale` 返回 Inf 导致后续 scale 计算产生 NaN，无显式测试锁定此行为
- 修复建议：补 `TestFitScaleZeroSrc` 验证 `srcW=0/srcH=0` 实际行为（Inf 或 panic），根据结果决定是否加防御
- 验证方法：`go test ./internal/timeline -run TestFitScaleZeroSrc`
- 备注：`docs/superpowers/audit-checklist.md` §5.3 P2-4 提到 v2.5 已修复 `transform.test.ts +1 测试`，但那是前端 `web/src/transform.test.ts` 而非后端 `internal/timeline/transform_test.go`，后端测试未跟进

#### P2-TC-5 边界盲区：`GenerateSendcmdFiles` totalFrames>200000 截断未测（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\internal\media\export.go` L398-400
- 代码：
  ```go
  const maxSendcmdFrames = 200000 // ~55min@60fps
  if totalFrames > maxSendcmdFrames {
      totalFrames = maxSendcmdFrames
  }
  ```
- 现状：`export_keyframe_test.go` 9 个测试均用小 fps（5/10/30）+短时长（1-4s），`totalFrames` 最大 120，从未触发截断分支
- 验证：`Grep "maxSendcmdFrames|200000"` 在 `internal/media` 下只命中 `export.go:398-400` 生产代码，无测试代码命中
- 风险：截断后 `for frame := 0; frame <= totalFrames; frame++` 循环上限变化，但末尾关键帧（如 `TimeSec=dur0`）可能不再被采样，导致 sendcmd 最后一帧 brightness 与预期不符
- 修复建议：补 `TestGenerateSendcmdFilesTruncateAt200k`，构造 `OutSec=3600, fps=60 → totalFrames=216000`，断言生成的 cmd 文件行数 ≈ 200001（截断后）
- 验证方法：`go test ./internal/media -run TestGenerateSendcmdFilesTruncateAt200k`

---

### 2.2 mock 假阳性：测试断言强度足够区分「真正阻止」与「自然隔离」

**结论：基本满足，存在 2 处假阳性风险**

#### 已确认覆盖（证据）

- `web/src/EditorPage.paste.test.tsx` L37-54：用 `expect(api.persistClipProps).toHaveBeenCalledTimes(1)` 强断言，区分「exportingRef 真正阻止」与「自然隔离」
- `internal/api/export_cancel_v515_test.go` L18-50 `TestExportCancelIdempotent`：验证重复 `cancelExportByID` 不 panic，是真正的幂等性验证
- `internal/llm/llm_test.go` L115-146 `TestCloudClientRetry`：用 `calls` 计数器断言 `calls == 2`，强断言区分「重试真正发生」与「单次成功」

#### P2-TC-6 mock 假阳性：`TestApplyAIPlanAlreadyAppliedReturns200` 未区分锁外早返回与锁内二次检查（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\internal\api\api_test.go` L6193-6224
- 测试代码：
  ```go
  planID, _ := st.CreateAIPlan(proj.ID, planJSON)
  st.UpdateAIPlanStatus(planID, "applied") // 请求前预设 status=applied
  r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/apply", proj.ID, planID), `{}`)
  if r.StatusCode != http.StatusOK { ... }
  ```
- 生产代码：`internal/api/api.go` L5966-5975（锁外早返回）+ L6016-6022（锁内 alreadyApplied 二次检查）
- 问题：测试在请求前就把 `status` 改成 `applied`，请求进入 handler 时锁外检查 L5966 `if plan.Status != "pending"` 直接命中早返回 L5973，**从未进入锁内 L6016 的二次检查分支**。测试名暗示覆盖「锁内 alreadyApplied」但实际只覆盖「锁外早返回」
- 风险：若未来移除锁外早返回（认为锁内检查足够），测试仍会通过，但锁内检查的并发竞争场景实际未被验证
- 修复建议：要真正测试锁内二次检查，需在 `WithLock` 执行期间并发修改 `plan.Status`，这需要 store 注入 hook 或使用慢函数。鉴于实现复杂度高，建议至少在测试注释中标注「此测试仅覆盖锁外早返回，锁内二次检查为信任代码」
- 验证方法：审查 `api_test.go` L6193-6224 测试注释与覆盖范围

#### P2-TC-7 mock 假阳性：`ActionSummaryPanel.test.tsx` `getActionSummary` reject 时未验证其他 API 不被调用（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\web\src\ActionSummaryPanel.test.tsx` L82-86
- 测试代码：
  ```tsx
  it("加载失败显示错误", async () => {
    (api.getActionSummary as ...).mockRejectedValue(new Error("boom"));
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText("加载失败")).toBeTruthy());
  });
  ```
- 问题：测试只验证「加载失败」UI 显示，未验证 `getAdoptionRate`/`getActionTimeline` 是否被调用。若组件在 `getActionSummary` 失败后仍调用其他 API（自然隔离 vs 真正阻止），测试无法区分
- 风险：未来重构可能让 `getActionSummary` 失败时仍触发 `getAdoptionRate`（造成不必要的网络请求），测试不会失败
- 修复建议：补 `expect(api.getAdoptionRate).not.toHaveBeenCalled()` 与 `expect(api.getActionTimeline).not.toHaveBeenCalled()` 强断言
- 验证方法：在 L82-86 测试末尾追加断言

---

### 2.3 断言强度：`toHaveBeenCalledTimes(N)` 优于 `toHaveBeenCalledWith`

**结论：基本满足，存在 1 处强度偏弱**

#### 已确认覆盖（证据）

- `web/src/EditorPage.paste.test.tsx` L51：`expect(api.persistClipProps).toHaveBeenCalledTimes(1)` ✅ 强断言
- `web/src/ExportPage.test.tsx` L138：`expect(api.startExportV2).toHaveBeenCalledTimes(1)` ✅ 强断言（M-4 双击守卫）
- `internal/llm/llm_test.go` L140-142：`if calls != 2 { t.Fatalf(...) }` ✅ 强度等价于 `toHaveBeenCalledTimes(2)`
- `internal/ai/ai_test.go` L295-302：`if len(top2) != 2 || top2[0] != "rotation" || top2[1] != "scale"` ✅ 长度+内容双重断言

#### P2-TC-8 断言强度偏弱：`TestExportConflictWhileRunning` 未用 `toHaveBeenCalledTimes(1)` 强断言 `cancelExportByID`（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\internal\api\api_test.go` L5895-5962
- 现状：测试注释 L5958-5961 自承「不强断言 map 立即清空」，仅验证新导出启动成功，未验证 `cancelExportByID` 调用次数
- 风险：若未来 `cancelExportByID` 被错误地调用 0 次（auto-cancel 失效）或 2 次（重复取消），测试不会失败
- 修复建议：在测试中注入 spy 或通过 `exportCancelChs` map 长度变化断言 `cancelExportByID` 恰好被调用 1 次
- 验证方法：审查 L5895-5962 测试断言部分
- 备注：`cancelExportByID` 是未导出函数，直接 spy 需通过接口注入或 `exportCancelChs` map 间接验证

---

### 2.4 cleanup 验证：`not.toHaveBeenCalled` 验证未触发的副作用

**结论：部分满足，存在 2 处 cleanup 验证盲区**

#### 已确认覆盖（证据）

- `web/src/Timeline.test.tsx` L119：`expect(onScroll).not.toHaveBeenCalled()` ✅ 验证 multi-select 模式点击 clip 不触发 scroll
- `web/src/Timeline.test.tsx` L142：`expect(onClipClick).not.toHaveBeenCalled()` ✅ 验证点击空白区域不触发 clip 选中
- `internal/media/export_keyframe_test.go` L343-345：`if strings.Contains(content, "eq brightness")` 反向断言 ✅ 验证无 brightness 关键帧时不生成 brightness 命令
- `web/src/ExportPage.test.tsx` L200：`expect(screen.queryByText(/正在启动 FFmpeg/)).not.toBeInTheDocument()` ✅ 验证完成后不显示进度条

#### P2-TC-9 cleanup 盲区：`ExportPage connectProgress` 返回的 disconnect 函数在 unmount 时未被验证调用（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\web\src\ExportPage.test.tsx` L1-205
- 现状：`vi.mock("./api", ...)` 中 `connectProgress: vi.fn(() => () => {})` 返回空 disconnect，但测试从未验证 unmount 时 disconnect 被调用
- 风险：若 `useEffect` cleanup 函数遗漏调用 `disconnect()`，WS 订阅会泄漏，测试不会失败
- 修复建议：补测试 `const disconnectSpy = vi.fn(); (api.connectProgress as ...).mockReturnValue(disconnectSpy); const { unmount } = render(...); unmount(); expect(disconnectSpy).toHaveBeenCalledTimes(1);`
- 验证方法：在 `ExportPage.test.tsx` 末尾追加 `it("unmount 时调用 connectProgress 返回的 disconnect")` 测试

#### P2-TC-10 cleanup 盲区：`TestGenerateSendcmdFilesEmptyDir` 未验证「无关键帧 clip 不写文件」（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\internal\media\export_keyframe_test.go` L222-240
- 现状：测试验证 `clips[0].CmdFile == ""`（空 cmdDir 与 fps=0 时），但未验证「有关键帧但 cmdDir 有效」时第二个无关键帧 clip 是否也不写文件
- 风险：若未来重构让无关键帧 clip 也生成空 cmd 文件，测试不会失败
- 修复建议：`TestGenerateSendcmdFiles`（L178-219）已部分覆盖（L203 `clips[1].CmdFile != ""` 断言），可加强为「文件系统不存在 clips[1].CmdFile 路径」断言
- 验证方法：审查 L178-219 测试断言强度

---

### 2.5 跨平台：测试用 `os.PathSeparator` 构造路径

**结论：满足，无问题**

#### 已确认覆盖（证据）

- `internal/media/export_keyframe_test.go` L179, L349-366：使用 `t.TempDir()` + `filepath.Base` + `filepath.Join`（而非硬编码 `/` 或 `\`），跨平台兼容
- `internal/api/api_test.go` L6245-6251：`filepath.Join(dir, "src1.mp4")` 等跨平台路径构造
- `internal/ai/ai_test.go` L10-15：使用 `store.Open(":memory:")` 无文件系统依赖
- `internal/llm/llm_test.go` L18-34：使用 `httptest.NewServer` 无文件系统依赖
- `web/src/keyframeMath.test.ts` / `timelineMath.test.ts`：纯函数测试无文件系统依赖

**未发现硬编码路径分隔符的测试代码。**

---

### 2.6 回归：每个 P1 修复配套一个回归测试

**结论：基本满足，存在 2 处回归测试缺口**

#### 已确认覆盖（证据）

- v5.15 export cancel MVP：`internal/api/export_cancel_v515_test.go` 630 行，含 `TestExportCancelIdempotent`/`TestClassifyExportErr`/`TestRecoverStaleExportRunning`/`TestExportStatusRecoversFromDB`/`TestFinalizeExportStateGuardSkipStaleGoroutine`/`TestFinalizeExportStateCancelledStatus`/`TestExportTerminalOutcomeLateCancelAfterSuccess`/`TestExportTerminalOutcome` ✅
- v5.16 WS pubExportProgress：`internal/api/export_ws_v516_test.go` 246 行，含 `TestPubExportProgressPayload`/`TestPubExportProgressTerminalFields`/`TestExportStatusIncludesLastError`/`TestListExportsIncludesV515Fields`/`TestClassifyExportErrShutdownIsInterrupted` ✅
- v5.16.1 exportTerminalOutcome 防晚到 cancel：`TestExportTerminalOutcomeLateCancelAfterSuccess`（export_cancel_v515_test.go）✅
- v5.18 handlePasteCrossProject 空 hash 回退：`web/src/EditorPage.test.tsx` L1041-1078 `it("v5.18: 剪切时 quickHash 空、粘贴时 sources 已有 hash 仍可跨项目粘贴")` ✅
- F2 clip_id 优先于 clip_index：`internal/api/aiplan_round4_test.go` `TestResolvePlanClipPrefersClipID`/`TestApplyAIPlanNoIndexDrift`/`TestApplyAIPlanClipDeletedSkipped` ✅

#### P2-TC-11 回归缺口：v5.15.1 retry_count 短路路径无对应单测（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\internal\api\api.go` L1531-1542
- 代码：
  ```go
  attempt++
  if attempt > 1 {
      rc := attempt - 1
      if uerr := s.d.Store.UpdateExportRetryCount(thisExportID, rc); uerr != nil {
          log.Printf(...)
      }
      s.mu.Lock()
      if cur := s.exports[pid]; cur != nil && cur.ExportID == thisExportID {
          // 内存同步 retry_count
      }
      s.mu.Unlock()
  }
  ```
- 现状：`Grep "retry_count|RetryCount|UpdateExportRetryCount"` 在 `internal/api/export_cancel_v515_test.go` 仅命中注释 L9（`// - exportStatus 从 DB 恢复终态（含 error_code/error_message/retry_count/export_id 字段）`），无实际测试代码命中
- 风险：v5.15.1 引入的 retry_count 持久化 + 内存同步逻辑未被单测覆盖，若 `UpdateExportRetryCount` 失败或 `s.mu` 锁内 ExportID guard 错误，测试不会失败
- 修复建议：补 `TestExportRetryCountPersistedAcrossAttempts`，构造 2 次失败+1 次成功的 mock ffmpeg，断言 DB 中 `retry_count=1` 且 WS 推送 `retry_count=1`
- 验证方法：`go test ./internal/api -run TestExportRetryCountPersisted -v`

#### P2-TC-12 回归缺口：v5.18 P0-3 回归测试位于 `EditorPage.test.tsx` 而非 `EditorPage.paste.test.tsx`（待验证）

- 文件：`E:\Qin\ai\new_docket_cut\web\src\EditorPage.test.tsx` L1041-1078
- 现状：v5.18 P0-3 回归测试「剪切时 quickHash 空、粘贴时 sources 已有 hash 仍可跨项目粘贴」存在于 `EditorPage.test.tsx`，而 `EditorPage.paste.test.tsx` 仅 54 行、只覆盖 bug4（粘贴属性立即持久化）
- 风险：`EditorPage.paste.test.tsx` 文件名暗示覆盖所有 paste 相关回归，但实际 v5.18 P0-3 在另一个文件，维护者可能遗漏
- 修复建议：在 `EditorPage.paste.test.tsx` 顶部注释标注「v5.18 P0-3 回归测试在 EditorPage.test.tsx L1041-1078」，或迁移测试到 `EditorPage.paste.test.tsx` 统一管理
- 验证方法：审查两文件测试分布

---

## 3. 发现问题清单

### 3.1 P0 问题

**无 P0 问题。**

本次审核未发现测试覆盖维度的 P0 问题。所有缺口均为边界盲区或回归测试缺失，不影响生产代码正确性，且生产代码本身已有防御逻辑（如 `clipDurationSec` 的 `fps<=0` 回退、`GenerateSendcmdFiles` 的 `maxSendcmdFrames` 截断）。

### 3.2 P1 问题

**无 P1 问题。**

本次审核未发现测试覆盖维度的 P1 问题。`mock 假阳性`与 `cleanup 验证` 缺口风险等级较低，不会导致生产代码误判。

### 3.3 P2 问题（12 项）

| ID | 模块 | 文件:行号 | 复现依据 | 修复建议 | 验证方法 |
|----|------|-----------|----------|----------|----------|
| P2-TC-1 | L-05 AI | `internal/ai/ai.go` L51-57 | `clipDurationSec(FrameFPS=0)` 回退 30 无独立单测 | 补 `TestClipDurationSecZeroFPSFallback` | `go test ./internal/ai -run TestClipDurationSecZeroFPSFallback` |
| P2-TC-2 | L-05 AI | `internal/ai/ai.go` L204-272 | `GeneratePersonalizedSuggestion` NaN 输入未测 | 在表驱动测试追加 NaN case | `go test ./internal/ai -run TestGeneratePersonalizedSuggestion -v` |
| P2-TC-3 | L-05 AI | `internal/ai/ai.go` L275-293 | `TopTransforms n=0/n=-1` 未测 | 补 n=0 case + n=-1 防御 | `go test ./internal/ai -run TestTopTransforms -v` |
| P2-TC-4 | 时间线 | `internal/timeline/transform.go` L6-19 | `FitScale(srcW=0/srcH=0)` 除零未测 | 补 `TestFitScaleZeroSrc` | `go test ./internal/timeline -run TestFitScaleZeroSrc` |
| P2-TC-5 | 关键帧 | `internal/media/export.go` L398-400 | `GenerateSendcmdFiles` totalFrames>200000 截断未测 | 补 `TestGenerateSendcmdFilesTruncateAt200k` | `go test ./internal/media -run TestGenerateSendcmdFilesTruncateAt200k` |
| P2-TC-6 | L-06 AI Plan | `internal/api/api_test.go` L6193-6224 | `TestApplyAIPlanAlreadyAppliedReturns200` 未区分锁外早返回与锁内二次检查 | 测试注释标注覆盖范围，或注入 hook 测试锁内分支 | 审查测试注释 |
| P2-TC-7 | L-07 操作日志 | `web/src/ActionSummaryPanel.test.tsx` L82-86 | `getActionSummary` reject 时未验证 `getAdoptionRate`/`getActionTimeline` 不被调用 | 追加 `not.toHaveBeenCalled` 断言 | 在 L86 后追加断言 |
| P2-TC-8 | v5.15 export cancel | `internal/api/api_test.go` L5895-5962 | `TestExportConflictWhileRunning` 未用 `toHaveBeenCalledTimes(1)` 强断言 `cancelExportByID` | 注入 spy 或通过 map 长度断言 | 审查测试断言 |
| P2-TC-9 | v5.16 WS | `web/src/ExportPage.test.tsx` L1-205 | `connectProgress` 返回的 disconnect 在 unmount 时未被验证调用 | 补 unmount 测试 + `disconnectSpy` 断言 | 在 `ExportPage.test.tsx` 末尾追加测试 |
| P2-TC-10 | 关键帧 | `internal/media/export_keyframe_test.go` L178-219 | `TestGenerateSendcmdFiles` 未验证无关键帧 clip 不写文件 | 加强为「文件系统不存在 clips[1].CmdFile 路径」断言 | 审查 L203 断言 |
| P2-TC-11 | v5.15.1 retry_count | `internal/api/api.go` L1531-1542 | retry_count 短路路径无对应单测 | 补 `TestExportRetryCountPersistedAcrossAttempts` | `go test ./internal/api -run TestExportRetryCountPersisted` |
| P2-TC-12 | v5.18 跨项目粘贴 | `web/src/EditorPage.paste.test.tsx` L1-54 | v5.18 P0-3 回归测试位于 `EditorPage.test.tsx` 而非 `EditorPage.paste.test.tsx` | 注释标注或迁移测试 | 审查两文件测试分布 |

---

## 4. 已确认 vs 推测

### 4.1 已确认（基于代码与测试文件直接证据）

1. **P2-TC-5**：`Grep "maxSendcmdFrames|200000"` 在 `internal/media` 下只命中 `export.go:398-400` 生产代码，无测试代码命中 → 已确认无截断测试
2. **P2-TC-6**：`TestApplyAIPlanAlreadyAppliedReturns200` 在 L6216 `UpdateAIPlanStatus(planID, "applied")` 后立即 POST，请求进入 handler 时锁外 L5966 `if plan.Status != "pending"` 直接命中早返回 → 已确认未进入锁内 L6016 二次检查
3. **P2-TC-11**：`Grep "retry_count|RetryCount|UpdateExportRetryCount"` 在 `export_cancel_v515_test.go` 仅命中注释 L9，无测试代码 → 已确认无 retry_count 单测
4. **P2-TC-12**：`Grep "quickHash|resolvedHash"` 在 `web/src` 下命中 `EditorPage.test.tsx` L1021-1077 与 `EditorPage.tsx`，未命中 `EditorPage.paste.test.tsx` → 已确认 v5.18 P0-3 回归测试不在 paste 测试文件
5. **P2-TC-1**：`Grep "TestClipDurationSec" ` 在 `internal/ai` 下无命中 → 已确认无独立单测
6. **P2-TC-3**：`TestTopTransforms`（ai_test.go L285-303）只测 n=2 与 n=10 → 已确认 n=0/n=-1 未测
7. **P2-TC-4**：`TestFitScaleContainCover`（transform_test.go L7-16）仅测 1920×1080 → 已确认 srcW=0/srcH=0 未测

### 4.2 推测（待验证）

1. **P2-TC-2**：`GeneratePersonalizedSuggestion` NaN 输入行为 — 推测 NaN 比较全部返回 false 落到默认 `suggest_keep`，但未实测。需补测试确认
2. **P2-TC-7**：`getActionSummary` reject 时 `getAdoptionRate`/`getActionTimeline` 是否被调用 — 推测组件在 `getActionSummary` 失败后仍可能触发其他 API（取决于 `useEffect` 依赖），需读 `ActionSummaryPanel.tsx` 源码确认
3. **P2-TC-8**：`TestExportConflictWhileRunning` 是否真的未强断言 `cancelExportByID` — 推测基于注释 L5958-5961 自承「不强断言」，但可能有其他间接验证。需读完整测试确认
4. **P2-TC-9**：`connectProgress` 返回的 disconnect 是否在 unmount 时被调用 — 推测 `useEffect` cleanup 可能遗漏，需读 `ExportPage.tsx` 源码确认
5. **P2-TC-10**：无关键帧 clip 是否真的不写文件 — 推测基于 `GenerateSendcmdFiles` 生产代码逻辑（`if len(kfByProp) == 0 { continue }`），但测试未显式断言文件系统不存在该路径

---

## 5. 汇总

### 5.1 数量汇总

| 优先级 | 数量 |
|--------|------|
| P0 | 0 |
| P1 | 0 |
| P2 | 12 |
| **合计** | **12** |

### 5.2 按模块分布

| 模块 | P0 | P1 | P2 |
|------|----|----|-----|
| L-05 AI 学习剪辑策略 | 0 | 0 | 3（P2-TC-1/2/3） |
| L-06 LLM 客户端 | 0 | 0 | 0 |
| L-06 AI Plan handlers | 0 | 0 | 1（P2-TC-6） |
| L-07 操作日志 | 0 | 0 | 1（P2-TC-7） |
| 关键帧动画 | 0 | 0 | 3（P2-TC-5/10 + 前端 NaN） |
| markers | 0 | 0 | 0 |
| 时间线核心 | 0 | 0 | 1（P2-TC-4） |
| v5.15 export cancel | 0 | 0 | 1（P2-TC-8） |
| v5.15.1 retry_count | 0 | 0 | 1（P2-TC-11） |
| v5.16 WS pubExportProgress | 0 | 0 | 1（P2-TC-9） |
| v5.18 跨项目粘贴 | 0 | 0 | 1（P2-TC-12） |
| 前端关键帧 NaN | 0 | 0 | 已并入 P2-TC-2 类别 |

### 5.3 按 Checklist 维度分布

| Checklist 项 | P2 数量 |
|--------------|---------|
| 2.1 边界 | 5（P2-TC-1/2/3/4/5） |
| 2.2 mock 假阳性 | 2（P2-TC-6/7） |
| 2.3 断言强度 | 1（P2-TC-8） |
| 2.4 cleanup 验证 | 2（P2-TC-9/10） |
| 2.5 跨平台 | 0 |
| 2.6 回归 | 2（P2-TC-11/12） |

### 5.4 关键发现摘要

1. **AI 模块边界盲区集中**：`clipDurationSec`/`TopTransforms`/`GeneratePersonalizedSuggestion` 三个纯函数均有边界盲区（P2-TC-1/2/3），建议优先补测
2. **关键帧 sendcmd 截断无测试**：`maxSendcmdFrames=200000` 截断分支从未被测试触发（P2-TC-5），是最高风险缺口（虽为 P2，但截断后末尾关键帧采样行为未被锁定）
3. **v5.15.1 retry_count 短路无回归测试**：v5.15.1 引入的 retry_count 持久化逻辑完全无单测覆盖（P2-TC-11），与 v5.15 export cancel MVP 的 630 行测试形成鲜明对比
4. **mock 假阳性风险**：`TestApplyAIPlanAlreadyAppliedReturns200` 测试名暗示覆盖锁内二次检查，实际只覆盖锁外早返回（P2-TC-6），是典型的「自然隔离 vs 真正阻止」混淆
5. **跨平台与回归整体良好**：v5.14-v5.18 改动除 retry_count 外均有配套回归测试；测试代码无硬编码路径分隔符

### 5.5 建议处理策略

依据 `docs/superpowers/audit-checklist.md` §3 P0 分级策略：

- **P2 全部 defer 到 v5.20**：12 项 P2 不阻塞 v5.19 tag，登记到下一版本测试补全计划
- **优先级建议**：P2-TC-5（关键帧截断）> P2-TC-11（retry_count 回归）> P2-TC-1/2/3（AI 边界）> P2-TC-6/7（mock 假阳性）> 其余
- **不修复理由**：本次审核为只读审核，修复由主流程统一处理

---

**审核完成时间**：2026-07-20
**审核员**：测试覆盖维度 subagent
**报告文件**：`E:\Qin\ai\new_docket_cut\docs\review-v5.19-adversarial-test-coverage.md`
