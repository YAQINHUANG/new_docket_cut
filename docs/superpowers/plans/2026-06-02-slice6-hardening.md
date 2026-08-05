# 切片 6：健壮性收尾 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 补齐首版健壮性：源文件重链(缺失检测+同源匹配±5%)、存储分层告警+引用计数+手动清理、单用户单活动会话、断网只读+重连恢复、异常失败态 UX 收口(§9 表)、华为鸿蒙真机验收(P-07)。

**Architecture:** 后端新增 `internal/relink`(匹配判定)、存储统计与引用计数、会话锁、health 端点；前端加离线条/只读模式与失败态提示。沿用 slice 1–5 模式。

**Tech Stack:** Go 1.26、Gin、SQLite、`golang.org/x/sys`(磁盘统计)、React+Vite+TS、Vitest、鸿蒙 4.0 真机。

---

修订历史:

- V1 (2026-06-02): 初始版本。对应需求 V6 F-07/F-13、F-06 会话、P-06/P-07、§9 异常表。前置依赖：slice 1–5（完整剪辑闭环）。

---

## 范围

**做：** 源缺失检测+重链(同源 quick_hash 或 分辨率/帧率/时长±5% 匹配)、磁盘统计+20%告警+引用计数+手动清理/转移提示(系统不自动删)、单用户单活动会话(同项目重复打开提示)、断网只读+重连恢复、§9 失败态前端收口、鸿蒙真机 P-07 验收。
**不做：** 后续版本能力(调速/调色/AI/关键帧/手机原生 App/上传/批量删除)。

## 文件结构（增量）

```text
internal/relink/match.go + match_test.go    # 同源匹配判定(±5%)
internal/store/store.go (修改)              # source 缺失状态 + 引用计数 + 孤儿
internal/diskstat/diskstat.go + _test.go    # 磁盘剩余比例
internal/session/lock.go + lock_test.go     # 单活动会话锁
internal/api/api.go (修改)                  # 重链/存储/会话/health 端点
web/src/api.ts (修改)                       # 健康/重链/存储 API
web/src/OfflineBanner.tsx + .test.tsx       # 断网只读条
web/src/StatusToasts.tsx + .test.tsx        # 失败态提示(§9)
web/src/EditorPage.tsx (修改)               # 接线只读/提示
docs/test/p07-haptic-acceptance-2026-06-02.md  # 真机验收
```

---

## Task 1: 同源匹配判定（重链 ±5%）

**Files:** Create `internal/relink/match.go`, `internal/relink/match_test.go`

- [ ] **Step 1: 写测试**

```go
// internal/relink/match_test.go
package relink

import "testing"

func TestMatchByHash(t *testing.T) {
 if !Match(Spec{Hash: "abc"}, Spec{Hash: "abc"}, 0.05) {
  t.Fatal("same hash should match")
 }
}

func TestMatchBySpecsWithinTolerance(t *testing.T) {
 a := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 100}
 b := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 103}
 if !Match(a, b, 0.05) {
  t.Fatal("within 5% should match")
 }
 c := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 120}
 if Match(a, c, 0.05) {
  t.Fatal("20% off should NOT match")
 }
 d := Spec{Width: 1280, Height: 720, Fps: 30, DurationSec: 100}
 if Match(a, d, 0.05) {
  t.Fatal("different resolution should NOT match (needs reproxy path)")
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// internal/relink/match.go
package relink

type Spec struct {
 Hash        string
 Width       int
 Height      int
 Fps         float64
 DurationSec float64
}

// Match：hash 相同直接匹配；否则要求 分辨率严格相等 且 帧率/时长在 tol 容差内。
func Match(a, b Spec, tol float64) bool {
 if a.Hash != "" && a.Hash == b.Hash {
  return true
 }
 if a.Width != b.Width || a.Height != b.Height {
  return false
 }
 return within(a.Fps, b.Fps, tol) && within(a.DurationSec, b.DurationSec, tol)
}

func within(a, b, tol float64) bool {
 if a == 0 {
  return b == 0
 }
 d := (b - a) / a
 if d < 0 {
  d = -d
 }
 return d <= tol
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 源重链同源匹配判定(hash 或 规格±5%)"`

---

## Task 2: store — 缺失检测 + 引用计数 + 孤儿

**Files:** Modify `internal/store/store.go`; test in `internal/store/store_test.go`

- [ ] **Step 1: 写测试** — `RefCount(sourceID)` 返回引用该源的 clip 数；`OrphanSources(projectID)` 返回 refcount=0 的源；`MarkSourceMissing(sourceID)` 置 status=missing；`RelinkSource(sourceID, newPath, SourceMeta)` 改路径+元数据+status=ready。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — `RefCount(sourceID) int`(`SELECT COUNT(*) FROM clips WHERE source_id=?`)；`OrphanSources(projectID) []Source`；`MarkSourceMissing(id) error`；`RelinkSource(id int64, newPath string, m SourceMeta) error`(复用 slice2 `UpdateSourceMeta` + 改 path)。
- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: store 源缺失/引用计数/孤儿/重链"`

---

## Task 3: 磁盘剩余比例（跨平台）

**Files:** Create `internal/diskstat/diskstat.go`(公共), `internal/diskstat/diskstat_unix.go`, `internal/diskstat/diskstat_windows.go`, `internal/diskstat/diskstat_test.go`；`go get golang.org/x/sys`

- [ ] **Step 1: 写测试** — `r,_ := FreeRatio(".")`：`0 < r <= 1`；`LowSpace(0.1, 0.2)`==true、`LowSpace(0.5,0.2)`==false。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** —
  - `diskstat.go`：`func LowSpace(free, threshold float64) bool { return free < threshold }`；`FreeRatio` 声明在平台文件。
  - `diskstat_unix.go`(`//go:build !windows`)：`syscall.Statfs` → `free=Bavail*Bsize`、`total=Blocks*Bsize` → ratio。
  - `diskstat_windows.go`(`//go:build windows`)：`golang.org/x/sys/windows.GetDiskFreeSpaceEx` → freeBytesAvailable/totalBytes。
- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 磁盘剩余比例(跨平台)+低空间判定"`

---

## Task 4: 单活动会话锁

**Files:** Create `internal/session/lock.go`, `internal/session/lock_test.go`

- [ ] **Step 1: 写测试** — `Acquire(7,"tA")`→(true,"")；`Acquire(7,"tB")`→(false,"tA")；`Release(7,"tA")` 后 `Acquire(7,"tB")`→(true,"")。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// internal/session/lock.go
package session

import "sync"

type Lock struct {
 mu   sync.Mutex
 held map[int64]string
}

func New() *Lock { return &Lock{held: map[int64]string{}} }

func (l *Lock) Acquire(projectID int64, token string) (bool, string) {
 l.mu.Lock()
 defer l.mu.Unlock()
 if h, ok := l.held[projectID]; ok && h != token {
  return false, h
 }
 l.held[projectID] = token
 return true, ""
}

func (l *Lock) Release(projectID int64, token string) {
 l.mu.Lock()
 defer l.mu.Unlock()
 if l.held[projectID] == token {
  delete(l.held, projectID)
 }
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 单活动会话锁(同项目重复打开检测)"`

---

## Task 5: API — 重链/存储/会话/health 端点

**Files:** Modify `internal/api/api.go`, `cmd/server/main.go`

- [ ] **Step 1: 写 httptest 测试** — ①`GET /api/health`→200 `{ok:true}`；②`GET /api/projects/:id/missing`(预置不存在 path 的 source)→列缺失；③`POST /api/projects/:id/sources/:sid/relink {path}`：规格匹配→200 ready，不匹配→409；④`GET /api/storage`→`{free_ratio, low, orphans}`；⑤`POST /api/projects/:id/open` 第二个不同 token→409 + holder。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** —
  - `healthHandler`：`{ok:true}`。
  - `missingHandler`：`os.Stat` 每源 path，缺失则 `MarkSourceMissing`，返回列表。
  - `relinkHandler`：新 path `QuickHash`+`Probe`→`relink.Match(old,new,0.05)`；匹配→`RelinkSource`(规格变则重生成代理)；不匹配→409 异常提示。
  - `storageHandler`：`diskstat.FreeRatio(dataDir)`+`LowSpace(.,0.2)`+`OrphanSources`（仅提示手动清理/转移，**不自动删**）；可选 `POST /api/storage/cleanup {source_ids}` 手动删孤儿代理。
  - `openHandler`：`session.Lock.Acquire`；占用→409+holder(F-06)。`main.go` 注入 `session.New()`。
- [ ] **Step 4: 运行确认通过** → `go test ./... -short` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: API 重链/存储告警/会话锁/health"`

---

## Task 6: 前端 断网只读 + 失败态提示

**Files:** Create `web/src/OfflineBanner.tsx`+`.test.tsx`, `web/src/StatusToasts.tsx`+`.test.tsx`; Modify `web/src/EditorPage.tsx`, `web/src/api.ts`

- [ ] **Step 1: 写测试** — `OfflineBanner`：`online=false` 渲染"离线·只读"并调 `onReadonly(true)`；恢复隐藏。`StatusToasts`：sources 含 missing/failed、storage low → 渲染对应文案(源缺失/代理失败/空间不足)。`api.ts`：`health/listMissing/relink/storage` 调对应 URL。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** —
  - `api.ts`：`health()`(超时即离线)、`listMissing/relink/storage`。
  - `OfflineBanner`：轮询 `health` + 监听 WS 断开；离线→顶部条 + EditorPage 只读(禁用编辑/导出)，保护已自动保存进度(F-13)；重连恢复。
  - `StatusToasts`：§9 各失败态映射提示：源缺失→"重链"(relink+文件浏览)、代理失败→"重试/删除"、导出失败→"重试/降参"、空间不足→"清理/转移"。
  - `EditorPage` 接线只读/提示。
- [ ] **Step 4: 运行确认通过 + 构建** → `npm run test && npm run build` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 前端断网只读条+失败态提示(§9收口)"`

---

## Task 7: 鸿蒙真机验收 (P-07) + 最终回归

- [ ] **Step 1:** `go test ./... -short` + `npm run test` 全绿；Docker 起服务
- [ ] **Step 2:** 鸿蒙 4.0 真机(浏览器+PWA+WebView 壳)逐项验证 §13 首版验收基线全链路 + 本切片：源缺失→重链恢复、断网→只读+重连、空间告警、同项目重复打开提示
- [ ] **Step 3:** 多点触控物理体验(双指缩放旋转/长按拖动/双指左右滑)真机确认无误触、无卡顿(P-03/P-04)
- [ ] **Step 4:** 写 `docs/test/p07-haptic-acceptance-2026-06-02.md`(含修订历史)记录机型/结果/问题
- [ ] **Step 5: Commit** — `git commit -am "test: 切片6 健壮性 + 鸿蒙真机P07验收记录"`

---

## 完成标准

- 源缺失可检测并重链(±5%)；磁盘<20%告警 + 引用计数 + 手动清理(不自动删)；单活动会话；断网只读+重连恢复；§9 失败态有提示与恢复入口；鸿蒙真机通过 P-07。
- **至此首版 P0 全部需求(除后续版本项)实现并验收。**

## Self-Review

- 覆盖：F-07重链(T1/T2/T5)、§9异常表(T2/T5/T6)、F-13断网只读(T5/T6)、P-06存储(T3/T5)、F-06单会话(T4/T5)、P-07真机(T7)。
- 类型一致：`relink.Spec/Match`(T1) 用于 T5；store `RefCount/OrphanSources/RelinkSource/MarkSourceMissing`(T2)、`diskstat.FreeRatio/LowSpace`(T3)、`session.Lock`(T4) 均在 T5 装配；前端 `health/listMissing/relink/storage`(T6)。
