# 切片 5：导出（从源 + 变换 + 音频 + 参数 + 重试）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把走路骨架的"从代理、仅视频"导出升级为成片导出：从**源**按时间裁剪(帧权威)、应用每片段变换(缩放/旋转/平移/镜像/Contain/Cover)与输出比例、拼接**原音**、可配参数(分辨率/帧率/码率/H.264|H.265)、QSV 硬编、失败自动重试(3次指数退避)+手动+降参重试、WebSocket 进度、已导出项目管理(播放/回退/删除)。

**Architecture:** 后端导出从代理改读 `source.Path`（trim at `in/fps..out/fps`，§8.2 时间级精确）；变换映射为 filter_complex（overlay-on-canvas 居中+偏移，90/270 用 transpose，含 flip/rotate）；音频 atrim+concat（缺音轨用静音占位）。重试策略为纯函数。前端导出页配参数 + WS 进度 + 已导出管理。

**Tech Stack:** Go 1.26、FFmpeg(h264_qsv/hevc_qsv, filter_complex)、Gin、SQLite、`coder/websocket`、React+Vite+TS、Vitest。

---

修订历史:

- V1 (2026-06-02): 初始版本。对应需求 V6 F-09/F-11/F-14、P-01/P-02/P-08、F-04、§8.2/8.5。前置依赖：slice 1–4（变换字段由 slice 4 提供）。

---

## 范围

**做：** 从源裁剪拼接；每片段变换+输出比例入滤镜；原音裁剪拼接(缺音轨静音占位)；参数(分辨率/帧率/码率/编码)；QSV 硬编；重试(自动3+手动∞+降参1080p)；WS 进度；已导出项目播放/回退编辑/删除/全删二次确认。
**不做（后续）：** 重链/弱网/存储清理(slice 6)、调速变调音频/调色(后续版本)。

## 文件结构（增量）

```text
internal/media/export.go + export_test.go   # 导出 filter_complex 构造(从源+变换+音频)
internal/media/retry.go + retry_test.go     # 重试退避策略(纯)
internal/store/store.go (修改)              # exports 表(已导出记录)
internal/api/api.go (修改)                  # 导出(参数/进度/重试) + 已导出管理
web/src/ExportPage.tsx + .test.tsx          # 导出参数/进度/结果
web/src/ExportedList.tsx + .test.tsx        # 已导出项目管理
web/src/api.ts (修改)                       # 导出/已导出 API
```

---

## Task 1: 导出 filter_complex 构造（从源 + 变换 + 音频）

**Files:** Create `internal/media/export.go`, `internal/media/export_test.go`

- [ ] **Step 1: 写测试**

```go
// internal/media/export_test.go
package media

import (
 "strings"
 "testing"
)

func TestExportArgsV2Structure(t *testing.T) {
 clips := []ExportClipV2{
  {SrcPath: "/s/0.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 2,
   Scale: 1, Rotation: 0, FitMode: "contain", HasAudio: true},
  {SrcPath: "/s/1.mp4", SrcW: 1080, SrcH: 1920, InSec: 1, OutSec: 3,
   Scale: 1.2, Rotation: 90, FitMode: "cover", FlipH: true, HasAudio: false},
 }
 opts := ExportOpts{OutW: 1080, OutH: 1920, Fps: 30, Bitrate: "8000k", VCodec: "h264_qsv", Out: "/o.mp4"}
 j := strings.Join(ExportArgsV2(clips, opts), " ")
 if strings.Count(j, "-i ") != 2 {
  t.Fatalf("want 2 source inputs: %s", j)
 }
 if !strings.Contains(j, "trim=start=0:end=2") || !strings.Contains(j, "trim=start=1:end=3") {
  t.Fatalf("trim from source seconds: %s", j)
 }
 if !strings.Contains(j, "overlay=") {
  t.Fatalf("overlay-on-canvas missing: %s", j)
 }
 if !strings.Contains(j, "hflip") {
  t.Fatalf("flip missing: %s", j)
 }
 if !strings.Contains(j, "transpose") {
  t.Fatalf("90° transpose missing: %s", j)
 }
 if !strings.Contains(j, "concat=n=2:v=1:a=1") {
  t.Fatalf("av concat missing: %s", j)
 }
 if !strings.Contains(j, "anullsrc") {
  t.Fatalf("silent fallback missing: %s", j)
 }
 if !strings.Contains(j, "h264_qsv") || !strings.Contains(j, "8000k") || !strings.Contains(j, "/o.mp4") {
  t.Fatalf("encode opts missing: %s", j)
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// internal/media/export.go
package media

import (
 "fmt"
 "strconv"
 "strings"
)

type ExportClipV2 struct {
 SrcPath       string
 SrcW, SrcH    int
 InSec, OutSec float64
 TX, TY        float64
 Scale         float64
 Rotation      float64
 FitMode       string
 FlipH, FlipV  bool
 HasAudio      bool
}

type ExportOpts struct {
 OutW, OutH int
 Fps        int
 Bitrate    string
 VCodec     string // h264_qsv | hevc_qsv
 Out        string
}

// ExportArgsV2 构造 从源裁剪 + 变换(overlay到OWxOH黑底) + 音频拼接 的导出参数。
func ExportArgsV2(clips []ExportClipV2, o ExportOpts) []string {
 args := []string{"-y", "-hide_banner"}
 for _, c := range clips {
  args = append(args, "-i", c.SrcPath)
 }
 var fc strings.Builder
 var avLabels []string
 for i, c := range clips {
  base := fitScaleGo(c.SrcW, c.SrcH, o.OutW, o.OutH, c.FitMode) * nz(c.Scale, 1)
  sw := int(float64(c.SrcW) * base)
  sh := int(float64(c.SrcH) * base)
  fmt.Fprintf(&fc, "color=c=black:s=%dx%d:r=%d[bg%d];", o.OutW, o.OutH, o.Fps, i)
  fmt.Fprintf(&fc, "[%d:v]trim=start=%s:end=%s,setpts=PTS-STARTPTS,fps=%d", i, num(c.InSec), num(c.OutSec), o.Fps)
  if c.FlipH {
   fc.WriteString(",hflip")
  }
  if c.FlipV {
   fc.WriteString(",vflip")
  }
  fmt.Fprintf(&fc, ",scale=%d:%d", sw, sh)
  switch int(c.Rotation) % 360 {
  case 90:
   fc.WriteString(",transpose=1")
  case 180:
   fc.WriteString(",transpose=2,transpose=2")
  case 270:
   fc.WriteString(",transpose=2")
  default:
   if c.Rotation != 0 {
    fmt.Fprintf(&fc, ",rotate=%s", num(c.Rotation*3.14159265/180))
   }
  }
  fmt.Fprintf(&fc, "[fg%d];", i)
  fmt.Fprintf(&fc, "[bg%d][fg%d]overlay=x=(W-w)/2+%s*W:y=(H-h)/2+%s*H[v%d];",
   i, i, num(c.TX), num(c.TY), i)
  dur := c.OutSec - c.InSec
  if c.HasAudio {
   fmt.Fprintf(&fc, "[%d:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,aresample=async=1[a%d];", i, num(c.InSec), num(c.OutSec), i)
  } else {
   fmt.Fprintf(&fc, "anullsrc=channel_layout=stereo:sample_rate=48000,atrim=duration=%s[a%d];", num(dur), i)
  }
  avLabels = append(avLabels, fmt.Sprintf("[v%d][a%d]", i, i))
 }
 fmt.Fprintf(&fc, "%sconcat=n=%d:v=1:a=1[v][a]", strings.Join(avLabels, ""), len(clips))
 args = append(args,
  "-filter_complex", fc.String(),
  "-map", "[v]", "-map", "[a]",
  "-c:v", o.VCodec, "-b:v", o.Bitrate, "-r", strconv.Itoa(o.Fps),
  "-c:a", "aac", "-b:a", "192k",
  o.Out,
 )
 return args
}

func fitScaleGo(srcW, srcH, outW, outH int, mode string) float64 {
 sx := float64(outW) / float64(srcW)
 sy := float64(outH) / float64(srcH)
 if mode == "cover" {
  if sx > sy {
   return sx
  }
  return sy
 }
 if sx < sy {
  return sx
 }
 return sy
}
func nz(v, d float64) float64 {
 if v == 0 {
  return d
 }
 return v
}
func num(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }
```

> 注：`trimNum` 已在 slice1 `ffmpeg.go` 定义，功能与 `num` 相同；实现时若同包符号冲突，统一改用 `trimNum` 并删 `num`。`fitScaleGo` 与 slice4 `timeline.FitScale` 同义（不同包，可各自保留或后续抽公共包）。

- [ ] **Step 4: 运行确认通过** → `go test ./internal/media/ -run TestExportArgsV2 -v` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 导出filter_complex(从源+变换+比例+音频拼接)"`

---

## Task 2: 重试退避策略（纯）

**Files:** Create `internal/media/retry.go`, `internal/media/retry_test.go`

- [ ] **Step 1: 写测试**

```go
// internal/media/retry_test.go
package media

import (
 "errors"
 "testing"
 "time"
)

func TestBackoff(t *testing.T) {
 if Backoff(0) != 1*time.Second || Backoff(1) != 2*time.Second || Backoff(2) != 4*time.Second {
  t.Fatalf("backoff: %v %v %v", Backoff(0), Backoff(1), Backoff(2))
 }
}

func TestRunWithRetrySucceedsThirdTry(t *testing.T) {
 n := 0
 err := RunWithRetry(3, func() error {
  n++
  if n < 3 {
   return errors.New("fail")
  }
  return nil
 }, func(time.Duration) {})
 if err != nil || n != 3 {
  t.Fatalf("want success on 3rd try, n=%d err=%v", n, err)
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// internal/media/retry.go
package media

import "time"

func Backoff(attempt int) time.Duration {
 d := time.Second
 for i := 0; i < attempt; i++ {
  d *= 2
 }
 return d
}

// RunWithRetry 最多 maxAttempts 次；sleep 注入便于测试。
func RunWithRetry(maxAttempts int, fn func() error, sleep func(time.Duration)) error {
 var err error
 for a := 0; a < maxAttempts; a++ {
  if err = fn(); err == nil {
   return nil
  }
  if a < maxAttempts-1 {
   sleep(Backoff(a))
  }
 }
 return err
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 导出重试退避策略(纯)"`

---

## Task 3: store — exports 已导出记录

**Files:** Modify `internal/store/store.go`; test in `internal/store/store_test.go`

- [ ] **Step 1: 写测试** — `CreateExport(projectID, file, params)`→`ListExports(projectID)` 含该记录；`DeleteExport(id)` 后列表少 1；`DeleteAllExports(projectID)` 后为空。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — `CREATE TABLE IF NOT EXISTS exports(id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER, file TEXT, params TEXT, created_at TEXT, status TEXT)`；类型 `Export{ID,ProjectID int64; File,Params,CreatedAt,Status string}`；方法 `CreateExport/ListExports/GetExport/DeleteExport/DeleteAllExports`。
- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: store 已导出记录表"`

---

## Task 4: API — 导出(参数/进度/重试) + 已导出管理

**Files:** Modify `internal/api/api.go`

- [ ] **Step 1: 写 httptest 测试** — 用桩 ffmpeg/ffprobe：①`POST /projects/:id/export {resolution,fps,bitrate,vcodec}`→202；②`GET /projects/:id/export` 轮询到 done+file；③失败桩(exit≠0)自动重试达上限→status=failed；④`GET /projects/:id/exports` 列表、`DELETE /exports/:eid`、`DELETE /projects/:id/exports`。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — 改造 slice1 `export`：
  - 读 clips + 各 `source`(原 `Path`、`Width/Height`)；`InSec=in_frame/fps`、`OutSec=out_frame/fps`；ffprobe 探每源 `HasAudio`(有 audio 流)。
  - 解析比例(`project.AspectRatio` "9:16" + resolution → OW×OH)、参数(默认 1080p/30/8M/h264_qsv；4K→hevc_qsv 默认)。
  - `media.ExportArgsV2` → `RunWithRetry(3, run, time.Sleep)`；每阶段 `WS.Publish`；成功 `CreateExport`（status=done，file=/files/export/{eid}.mp4）；失败 status=failed。
  - 手动"降参重试"端点 `POST /projects/:id/export?downscale=1080`。
  - 已导出管理：`GET /projects/:id/exports`、`DELETE /exports/:eid`(删文件+记录)、`DELETE /projects/:id/exports`。
- [ ] **Step 4: 运行确认通过** → `go test ./... -short` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: API 导出(参数/重试/进度)+已导出管理"`

---

## Task 5: 前端 导出页 + 已导出管理

**Files:** Create `web/src/ExportPage.tsx`+`.test.tsx`, `web/src/ExportedList.tsx`+`.test.tsx`; Modify `web/src/EditorPage.tsx`, `web/src/api.ts`

- [ ] **Step 1: 写测试** — `ExportPage`：选分辨率/帧率/码率/编码→点导出调 `startExportV2(params)`；订阅进度显示百分比；done 显示结果 `<video>`；failed 显示"重试"/"降参重试"。`ExportedList`：列已导出、播放、删除、全删(二次确认对话框)。`api.ts`：`startExportV2/listExports/deleteExport/deleteAllExports`。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — `ExportPage` 参数表单 + WS 进度(`connectProgress`)+结果/重试按钮；`ExportedList` 管理(二次确认全删)；入口接入。
- [ ] **Step 4: 运行确认通过 + 构建** → `npm run test && npm run build` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 前端导出页(参数/进度/重试)+已导出管理"`

---

## Task 6: 集成验证（真实 ffmpeg）

- [ ] **Step 1:** `go test ./... -short` + `npm run test` 全绿
- [ ] **Step 2:** 加真实 ffmpeg 集成测试 `internal/media/export_integration_test.go`(short 跳过)：合成两段 testsrc(一段 +sine 音频、一段无音频)，跑 `ExportArgsV2`(h264_qsv→本机无 QSV 则替 libx264)，ffprobe 校验输出含 1 视频+1 音频流、分辨率=OW×OH、时长≈各段和
- [ ] **Step 3:** Docker 起服务，浏览器(电脑+手机)：多片段(变换/不同源/旋转)导出 1080p H.264 与 4K H.265；进度可见；制造失败看重试/降参；已导出播放/删除
- [ ] **Step 4:** 写 `docs/test/slice5-verification-2026-06-02.md`（含修订历史）
- [ ] **Step 5: Commit** — `git commit -am "test: 切片5 导出验证记录"`

---

## 完成标准

- 导出从源、含变换/比例/旋转/翻转/原音；参数可配；QSV 硬编(Docker)；失败自动3次+手动+降参；WS 进度；已导出可播放/回退/删除。真实 ffmpeg 集成测试守护。

## Self-Review

- 覆盖：F-09音频(T1)、F-11从源时间级(T1/T4)、F-14导出重试(T2/T4/T5)、P-01 QSV(T1/T4)、P-02参数(T4/T5)、P-08耗时量级(T6 观测)、F-04已导出管理(T3/T4/T5)、§8.5音画同步 aresample(T1)。
- 类型一致：`ExportClipV2`/`ExportOpts`(T1) 由 T4 handler 从 clip+source 组装；`RunWithRetry/Backoff`(T2) 用于 T4；`exports` 表(T3) 由 T4/T5 读写；前端 `startExportV2/listExports/...`(T5)。
