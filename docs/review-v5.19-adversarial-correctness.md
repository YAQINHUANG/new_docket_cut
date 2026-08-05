# v5.19 对抗性正确性审核报告

- 审核日期：2026-07-20
- 审核版本：v5.19（HEAD 26561bc，基于 v5.18）
- 审核维度：正确性（依据 `docs/superpowers/audit-checklist.md` §2.2 七项 checklist）
- 审核员：对抗性代码审核员（GLM-5.2）
- 工作区：`E:\Qin\ai\new_docket_cut`

---

## 1. 审核范围与方法

### 1.1 审核范围

**后端**：

- `internal/api/api.go`（export/cancel/AI plan/keyframe/marker/action handlers，≈6200 行）
- `internal/ai/ai.go`（L-05 AI 学习剪辑策略）
- `internal/llm/llm.go`（L-06 LLM 客户端）
- `internal/store/store.go`（DB 层）
- `internal/timeline/ops.go`、`frame.go`、`transform.go`（时间线核心）
- `internal/media/export.go`（关键帧 sendcmd 生成）

**前端**：

- `web/src/api.ts`、`web/src/ExportPage.tsx`、`web/src/ActionSummaryPanel.tsx`
- `web/src/keyframeMath.ts`、`web/src/timelineMath.ts`
- `web/src/EditorPage.tsx`（handlePasteCrossProject）

### 1.2 审核方法

依据 `audit-checklist.md` §2.2 七项正确性 checklist 逐项验证：

1. 错误处理一致性：同名错误（如 ensureDir）在异步/同步上下文有对称失败处理
2. 孤儿状态：DB 记录创建后若后续步骤失败，必须 UpdateXxx "failed"
3. 竞态：异步 job 中 cancelled / closed 标志的可见性（atomic 或 mutex）
4. 边界条件：纯函数覆盖 0/负数/异常输入/空字符串/NaN
5. 跨平台：路径处理用 `os.PathSeparator` / `filepath.Join`
6. 资源泄漏：`defer cancel()` / `defer file.Close()` / `defer os.RemoveAll(tmpDir)`
7. panic 兜底：goroutine 内 `defer recover()` + 失败状态写入 DB

执行命令：`Grep exportCancelChs|exportMu|InvalidatePatternCache|defer recover|denom|fps <= 0`、`Read` 关键代码段、`Grep handlePasteCrossProject|resolvedHash|quick_hash`。

### 1.3 不在范围

- resume / §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选
- L-11 APK 真机构建
- 需求文档/UI 原型图变更
- `docs/agent-prompt-v5.18.md`（按指令跳过）
- 安全维度（已由 `docs/review-v5.19-adversarial-security.md` 覆盖，含 3 个 P2：PWA CACHE_NAME 漂移、config.yaml password_hash、cancelExportHandler 缩进异常；本报告不重复登记）

### 1.4 复核范围（v5.14-v5.18 改动）

- v5.15 export cancel MVP（exportCancelChs map + classifyExportErr + finalizeExportState）
- v5.15.1 cancel 终态 cancelled + retry_count 短路
- v5.16 WS pubExportProgress + ExportPage connectProgress + stalled 二次确认
- v5.16.1 exportTerminalOutcome 防晚到 cancel 误删
- v5.18 handlePasteCrossProject 空 hash 回退

---

## 2. 七项正确性 checklist 逐项结论

### 2.1 错误处理一致性 ✅ 通过

**结论**：同名错误（ensureDir、probe、ffmpeg）在同步/异步上下文均有对称失败处理，DB 记录与 WS 推送成对出现。

**证据**：

- `E:\Qin\ai\new_docket_cut\internal\api\api.go:866-876`（processImport）：defer recover 内同时调用 `UpdateSourceProxy(src.ID, "", 0, "failed")` + `pubProgress(pid, src.ID, "import", "failed")`，DB 与 WS 对称
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:886-890`（probe 失败）：`UpdateSourceProxy("failed")` + `pubProgress("probe", "failed")`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1424-1430`（export ensureDir 失败）：`UpdateExport(rec.ID, "", "failed")` + `setExport(failed)` + `pubExportProgress("failed")`，三路对称
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1491-1498`（export goroutine panic）：defer recover 内 `finalizeExportState("failed", ExportErrPanic)` + `pubExportProgress("failed")`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1556-1579`（export 终态分支）：done/cancelled/failed 三态均走 `finalizeExportState`，统一入口
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1180-1202`（classifyExportErr）：所有错误类型返回 (code, message) 二元组，调用方一致使用
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:900-905`、`937-939`、`951-953`（processImport 内 ensureDir 失败）：仅 log.Printf 不阻断，但后续步骤会因路径无效而失败，最终被 defer recover 兜底标记 "failed"

### 2.2 孤儿状态 ✅ 通过

**结论**：DB 记录创建后若后续步骤失败，均调用 UpdateXxx "failed" 标记，无孤儿 running 记录残留。

**证据**：

- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1418-1422`（CreateExport 后失败）：CreateExport 创建 running 记录，若 ensureDir 失败 → L1425 `UpdateExport(rec.ID, "", "failed")`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1491-1498`（export goroutine panic）：`finalizeExportState` 内部 L1984 `UpdateExportResult` 写入终态
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:866-876`（processImport panic）：`UpdateSourceProxy("failed")` 标记 source 不再 pending
- `E:\Qin\ai\new_docket_cut\internal\store\store.go:1002-1017`（RecoverStaleStatus）：启动时扫描 status='running' 的 exports，标记为 `interrupted`（v5.15 P-07 新增错误码），防止崩溃后孤儿状态
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1960-1987`（finalizeExportState）：即使 ExportID guard 跳过内存更新，DB 仍更新（L1984），保留终态供历史查询

### 2.3 竞态 ⚠️ 通过（含 1 个 P1 发现）

**结论**：exportMu 保护 exportCancelChs/exportCmds map 读写；WithLock 串行化 markers/keyframes/transform；ExportID guard 防止旧 goroutine 覆盖新导出状态。但 `cancelExportByID` 的 close(ch) 在锁外执行，存在并发 panic 风险（详见 §3 P1-1）。

**证据**：

- `E:\Qin\ai\new_docket_cut\internal\api\api.go:145-149`：`exportMu sync.Mutex` 保护 `exportCancelChs` 与 `exportCmds` 两个 map
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1458-1460`（goroutine 启动注册 cancelCh）：`exportMu.Lock()` → `exportCancelChs[rec.ID] = cancelCh` → `Unlock()`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1479-1482`（goroutine 退出清理）：defer 内 `exportMu.Lock()` → `delete(exportCancelChs, thisExportID)` → `delete(exportCmds, thisExportID)` → `Unlock()`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1593-1597`（cancelExportByID 读取 map）：`exportMu.Lock()` → 读取 ch 和 cmd → `Unlock()`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1960-1987`（finalizeExportState ExportID guard）：`cur.ExportID != expectedExportID` 时跳过内存更新，防旧 goroutine 覆盖新导出状态
- `E:\Qin\ai\new_docket_cut\internal\store\store.go:1253-1257`（WithLock）：`s.mu.Lock()` 串行化所有 DB 写入
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1207-1214`（exportTerminalOutcome）：纯函数无共享状态，无竞态
- `E:\Qin\ai\new_docket_cut\internal\ai\ai.go:18-19`（patternCache）：`patternCacheMu sync.Mutex` 保护全局 map
- `E:\Qin\ai\new_docket_cut\internal\ai\ai.go:94-114`（AnalyzeActionPatterns）：`patternCacheMu.Lock()` → 读取/写入 → `Unlock()`
- `E:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx:100`（exportingRef）：前端 ref 同步守卫防双击触发双导出
- `E:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx:104`（exportCancelRef）：防双击取消按钮

### 2.4 边界条件 ✅ 通过

**结论**：纯函数覆盖 0/负数/NaN/Infinity/空字符串/除零等异常输入，均有防御性回退。

**证据**：

- `E:\Qin\ai\new_docket_cut\internal\ai\ai.go:51-57`（clipDurationSec）：`fps <= 0` 回退 30，避免除零
- `E:\Qin\ai\new_docket_cut\internal\ai\ai.go:60-68`（normalizeRotation）：rotation 归一化到 0/90/180/270
- `E:\Qin\ai\new_docket_cut\internal\ai\ai.go:71-79`（scaleBucket）：缩放档位分类，边界值归入相邻档
- `E:\Qin\ai\new_docket_cut\internal\ai\ai.go:142-144`（speed <=0 回退 1.0）
- `E:\Qin\ai\new_docket_cut\internal\media\export.go:322-358`（interpolateSortedKeyframes）：
  - L323-325：`len(kfs) == 0` 返回 (0, false)
  - L326-328：`len(kfs) == 1` 返回唯一值
  - L329-334：`t <= 首帧` / `t >= 末帧` 边界返回
  - L341-343：`denom == 0` 返回前一个值，防除零
- `E:\Qin\ai\new_docket_cut\internal\media\export.go:376`（GenerateSendcmdFiles）：`cmdDir == "" || fps <= 0` 拒绝执行
- `E:\Qin\ai\new_docket_cut\internal\timeline\frame.go`（SecondsToFrames/FramesToSeconds）：`fps <= 0` 返回 0 防御
- `E:\Qin\ai\new_docket_cut\internal\timeline\transform.go`（Timecode）：`fps <= 0` 回退 30
- `E:\Qin\ai\new_docket_cut\web\src\keyframeMath.ts:19`（interpolateSorted）：`dt <= 0` 返回前一个值
- `E:\Qin\ai\new_docket_cut\web\src\timelineMath.ts:7`（pinchZoom）：`dist0 <= 0` 防御
- `E:\Qin\ai\new_docket_cut\web\src\timelineMath.ts:19`（thumbSlots）：`fps <= 0` 回退 30
- `E:\Qin\ai\new_docket_cut\web\src\timelineMath.ts:116-123`（snapSec）：返回 {value, snapped} 标志
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:5608-5612`（keyframeValueRange）：brightness -1~1，contrast/saturation 0~3 范围校验
- `E:\Qin\ai\new_docket_cut\internal\api\api.go`（validateKeyframeValue）：拒绝 NaN/Infinity（从 v5.19 安全审核引用）
- `E:\Qin\ai\new_docket_cut\web\src\ActionSummaryPanel.tsx:303`：`Number.isFinite(adoption.rate) ? adoption.rate : 0` 防 NaN
- `E:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx:242`（noteProgressUpdate）：`typeof p !== "number" || !Number.isFinite(p)` 防御

### 2.5 跨平台 ✅ 通过

**结论**：路径处理统一使用 `filepath.Join` / `filepath.Dir` / `filepath.Base`；进程终止区分 Windows/Unix。

**证据**：

- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1423`（export out 路径）：`filepath.Join(s.d.DataDir, "export", strconv.FormatInt(rec.ID, 10)+".mp4")`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1431`（cmdDir 路径）：`filepath.Join(s.d.DataDir, "sendcmd", ...)`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1424`（ensureDir）：`filepath.Dir(out)` 跨平台取目录
- `E:\Qin\ai\new_docket_cut\internal\api\helpers.go:21-23`（startsWithDotDot）：使用 `os.PathSeparator` 而非硬编码 `/`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1619-1622`（terminateFFmpegCmd）：注释明确「Unix: SIGTERM → 3s → SIGKILL；Windows: 直接 Kill()」，区分平台信号语义
- `E:\Qin\ai\new_docket_cut\internal\media\export.go:437`（os.OpenFile）：`0o644` 权限位跨平台兼容（Windows 忽略权限位）
- 未发现硬编码 `/` 路径分隔符的 `filepath.Join` 调用

### 2.6 资源泄漏 ✅ 通过

**结论**：所有 context/file/cmdDir 均有 defer 释放；goroutine 退出时清理 map 条目。

**证据**：

- `E:\Qin\ai\new_docket_cut\internal\api\api.go:877-878`（processImport）：`ctx, cancel := s.jobContext(...)` + `defer cancel()`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1502-1503`（export goroutine）：`ctx, cancel := s.jobContext(60 * time.Minute)` + `defer cancel()`
- `E:\Qin\ai\new_docket_cut\internal\llm\llm.go:198`、`272`（LLM HTTP 请求）：`defer resp.Body.Close()`
- `E:\Qin\ai\new_docket_cut\internal\llm\llm.go:200`、`274`（io.LimitReader）：4MB 上限防止内存爆炸
- `E:\Qin\ai\new_docket_cut\internal\media\export.go:442-447`（sendcmd 文件）：`defer f.Close()` 错误处理
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1479-1482`（export goroutine 退出）：defer 内 `delete(exportCancelChs, thisExportID)` + `delete(exportCmds, thisExportID)` 清理 map
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1485-1490`（export 输出文件）：`defer os.Remove(out)` 失败时清理（success flag 控制是否删除）
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:2806`（SSE 推送）：defer recover 保护，极端网络异常时防止 goroutine 静默崩溃
- `E:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx:127-140`（stopTracking）：清理 pollTimerRef / stallCheckTimerRef / wsDisconnectRef
- `E:\Qin\ai\new_docket_cut\web\src\ExportPage.tsx:143-149`（组件卸载）：`mountedRef.current = false` + `stopTrackingRef.current()` 卸载保护

### 2.7 panic 兜底 ✅ 通过

**结论**：所有异步 goroutine 均有 `defer recover()` + 失败状态写入 DB，防止 goroutine panic 拖垮主进程或留下永久 loading。

**证据**：

- `E:\Qin\ai\new_docket_cut\internal\api\api.go:866-876`（processImport）：

  ```go
  defer func() {
      if r := recover(); r != nil {
          log.Printf("processImport: panic src=%d path=%s: %v", src.ID, path, r)
          s.d.Store.UpdateSourceProxy(src.ID, "", 0, "failed")
          s.pubProgress(pid, src.ID, "import", "failed")
      }
  }()
  ```

  panic 时标记 source failed + 广播 failed 进度，前端不再 loading
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1491-1498`（export goroutine）：

  ```go
  defer func() {
      if r := recover(); r != nil {
          log.Printf("export %d panic: %v", thisExportID, r)
          raw := truncateErr(fmt.Sprintf("导出异常崩溃: %v", r), maxExportLastErrorLen)
          s.finalizeExportState(pid, thisExportID, "", "failed", ExportErrPanic, raw, s.getExportProgress(pid))
          s.pubExportProgress(pid, thisExportID, "failed", s.getExportProgress(pid), "", 0, ExportErrPanic, friendlyExportErrMsg(ExportErrPanic, raw))
      }
  }()
  ```

  panic 时写入 ExportErrPanic 终态 + 推送 failed 进度
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:3008-3013`（updateWeightsForAction）：

  ```go
  defer func() {
      if r := recover(); r != nil {
          log.Printf("updateWeightsForAction panic: %v", r)
      }
  }()
  ```

  异步权重更新失败仅 log，不影响主流程
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:2806`（SSE 推送 goroutine）：defer recover 保护
- defer 顺序正确（LIFO）：export goroutine 中 panic recover（L1491-1498）先于 os.Remove（L1485-1490）和 map delete（L1479-1482）执行，recover 后才清理资源

---

## 3. 发现问题清单

### P1-1 cancelExportByID 的 close(ch) 在锁外存在并发 panic 风险

- **优先级**：P1
- **文件路径**：`E:\Qin\ai\new_docket_cut\internal\api\api.go`
- **行号**：1593-1617（关键行：1597 Unlock、1602-1607 select+close）
- **证据**：

  ```go
  func (s *server) cancelExportByID(eid int64, reason string) bool {
      s.exportMu.Lock()
      ch, ok := s.exportCancelChs[eid]
      cmd := s.exportCmds[eid]
      s.exportMu.Unlock()          // L1597: 锁释放
      if !ok || ch == nil {
          return false
      }
      // 幂等 close channel（select default 防止重复 close panic）
      select {
      case <-ch:
          // channel 已关闭，幂等返回 true
      default:
          close(ch)                // L1606: close 在锁外
      }
      ...
  }
  ```

  注释 L1601 声称"select default 防止重复 close panic"，但 `select` 评估 case 与 `close` 执行不是原子操作。两个并发调用可能同时进入 `select`、同时看到 ch 未关闭、同时进入 `default` 分支、同时执行 `close(ch)`，第二个 `close` 触发 `panic: close of closed channel`。
- **触发条件**：
  1. 旧导出 running 时，用户在新标签页/客户端发起导出 → export handler L1448 调用 `cancelExportByID(existing.ExportID, "auto")`
  2. 同时另一请求调用 `cancelExportHandler` → L1831 调用 `cancelExportByID(eid, "user")`
  3. 两个 goroutine 几乎同时进入 `select`，ch 均未关闭 → 均走 default → 双 close panic
- **影响**：
  - gin Recovery middleware 会捕获 panic 返回 HTTP 500，主进程不崩溃
  - 但取消信号可能未正确发送（panic 在 close 之后/之前均可能）
  - auto-cancel 场景下 panic 会导致新导出请求返回 500，用户体验差
  - 前端 `exportingRef` 守卫可阻止正常 UI 流程的并发触发，但 API 层仍可被恶意/多标签页并发调用
- **复现依据**：
  - 已确认 `cancelExportByID` 的 `Unlock` 在 L1597，`close` 在 L1606，两者不在同一临界区
  - 已确认 `TestExportCancelIdempotent`（`internal/api/export_cancel_v515_test.go:98-140`）仅测试顺序调用的幂等性，未覆盖并发调用
  - Go `select` 语义：case 评估是原子的，但 case 选择到 body 执行之间有调度窗口
- **修复建议**（仅审核，不由本报告执行）：
  方案 A（推荐）：将 `close(ch)` 移入 `exportMu` 锁内：

  ```go
  s.exportMu.Lock()
  defer s.exportMu.Unlock()
  ch, ok := s.exportCancelChs[eid]
  cmd := s.exportCmds[eid]
  if !ok || ch == nil {
      return false
  }
  select {
  case <-ch:
  default:
      close(ch)
  }
  ```

  方案 B：使用 `sync.Once` 包装 close（每个 export 创建一个 `sync.Once` 存入 map）。
  方案 A 更简单且不增加内存开销，`close` 不阻塞不会死锁。
- **验证方法**：
  1. 编写并发测试：启动 100 个 goroutine 同时调用 `cancelExportByID(sameEid, ...)`，验证无 panic
  2. `go test -race -run TestExportCancelConcurrent` 验证无 data race
  3. 手动验证：两个 HTTP 客户端同时 POST `/api/exports/{eid}/cancel`，确认均返回 200 而非 500

---

## 4. 已确认 vs 推测

### 4.1 已确认（基于代码证据）

| 编号 | 结论 | 证据强度 |
|------|------|----------|
| 2.1 错误处理一致性 | ✅ 通过 | 强（多路径对称失败处理已验证） |
| 2.2 孤儿状态 | ✅ 通过 | 强（RecoverStaleStatus + finalizeExportState 双保险） |
| 2.3 竞态（除 P1-1） | ✅ 通过 | 强（exportMu + WithLock + ExportID guard） |
| 2.4 边界条件 | ✅ 通过 | 强（fps<=0/NaN/Infinity/除零均有防御） |
| 2.5 跨平台 | ✅ 通过 | 强（filepath.Join + Windows/Unix 分支） |
| 2.6 资源泄漏 | ✅ 通过 | 强（defer cancel/Close/RemoveAll 完整） |
| 2.7 panic 兜底 | ✅ 通过 | 强（processImport/export/updateWeights 三处 defer recover） |
| P1-1 cancelExportByID 并发 close panic | ⚠️ 存在风险 | 中（代码路径确认，但无并发测试覆盖；需 `-race` 验证） |

### 4.2 推测（待验证）

| 编号 | 推测内容 | 验证方法 |
|------|----------|----------|
| 推测-1 | P1-1 的实际触发概率较低，因前端 `exportingRef` 守卫阻止正常 UI 流程的并发触发 | 多标签页/多客户端场景真机测试 |
| 推测-2 | gin Recovery middleware 会捕获 P1-1 的 panic 返回 500，主进程不崩溃 | 注入并发请求验证 HTTP 响应码 |
| 推测-3 | `export handler L1442-1448` 的 auto-cancel 在 `s.mu.Unlock()` 后调用 `cancelExportByID`，若此时 `cancelExportHandler` 也调用，两者竞争同一 channel | 并发 HTTP 请求测试 |

### 4.3 v5.14-v5.18 改动正确性复核结论

| 版本 | 改动 | 正确性结论 |
|------|------|------------|
| v5.15 | export cancel MVP（exportCancelChs + classifyExportErr + finalizeExportState） | ✅ 实现正确，但 cancelExportByID 存在 P1-1 并发风险 |
| v5.15.1 | cancel 终态 cancelled + retry_count 短路 | ✅ `exportTerminalOutcome` L1207-1214 正确：err==nil 优先 done，cancelled 标志其次 |
| v5.16 | WS pubExportProgress + ExportPage connectProgress + stalled 二次确认 | ✅ stalled 弹窗 `STALL_MS=10min` 不硬失败（`ExportPage.tsx:14`），Esc 键继续等待（L176-186） |
| v5.16.1 | exportTerminalOutcome 防晚到 cancel 误删 | ✅ L1208 `if err == nil { return "done" }` 优先返回成功，避免晚到 cancel 误删成片 |
| v5.18 | handlePasteCrossProject 空 hash 回退 | ✅ `EditorPage.tsx:1438-1441` 三级回退：`cb.quickHash \|\| sources.find()?.quick_hash \|\| ""`，空 hash 时 L1443-1447 返回友好错误 |

---

## 5. 汇总

### 5.1 问题统计

| 优先级 | 数量 | 说明 |
|--------|------|------|
| P0 | 0 | 无阻塞性正确性缺陷 |
| P1 | 1 | cancelExportByID 并发 close panic 风险（api.go:1593-1617） |
| P2 | 0 | 正确性维度无新增 P2（安全审核已记录 3 个 P2，本报告不重复登记） |

### 5.2 七项 checklist 通过率

| checklist | 结论 |
|-----------|------|
| 2.1 错误处理一致性 | ✅ 通过 |
| 2.2 孤儿状态 | ✅ 通过 |
| 2.3 竞态 | ⚠️ 通过（含 1 个 P1） |
| 2.4 边界条件 | ✅ 通过 |
| 2.5 跨平台 | ✅ 通过 |
| 2.6 资源泄漏 | ✅ 通过 |
| 2.7 panic 兜底 | ✅ 通过 |

**总体结论**：v5.19 正确性维度整体达标，7 项 checklist 中 6 项完全通过，1 项（竞态）存在 1 个 P1 级并发缺陷。该缺陷需特定并发条件触发（多标签页/多客户端同时取消同一导出），前端 `exportingRef` 守卫可阻止正常 UI 流程触发，但 API 层应修复以确保健壮性。建议在 v5.20 修复 P1-1 后再进行正确性回归测试。

### 5.3 关键发现摘要

1. **P1-1（api.go:1593-1617）**：`cancelExportByID` 的 `close(ch)` 在 `exportMu.Unlock()` 之后执行，两个并发调用（auto-cancel + user cancel）可能同时进入 `select` default 分支导致 `close of closed channel` panic。gin Recovery 会兜底返回 500，但取消信号可能丢失。修复建议：将 close 移入锁内。
2. **v5.14-v5.18 改动正确性复核**：export cancel MVP、cancel 终态、WS 推送、stalled 二次确认、exportTerminalOutcome 防误删、handlePasteCrossProject 空 hash 回退均实现正确。
3. **panic 兜底完整**：processImport / export goroutine / updateWeightsForAction 三处异步路径均有 `defer recover()` + DB 失败状态写入，无 goroutine 崩溃导致永久 loading 的风险。
