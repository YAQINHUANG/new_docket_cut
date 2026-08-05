# 切片 2：源导入 + 代理/抽帧流水线 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把走路骨架的单一 720p 代理升级为完整素材摄取流水线：源浏览、多规格代理(720p+480p)、CFR/旋转/HDR 归一、quick_hash 去重、条带缩略图、单帧抽取、并发导入队列(≤2)、WebSocket 进度。

**Architecture:** 后端新增 `internal/media` 元数据探测(ffprobe)与多变体参数构造；`internal/store` 扩展 source 字段；新增 `internal/jobs` 并发队列与 `internal/wshub` WebSocket 进度推送；API 增源浏览/条带/帧图端点。前端增源浏览器、导入队列、素材库面板。沿用 slice 1 已提交的 Gin/store/vitest 模式。

**Tech Stack:** Go 1.26、Gin、modernc.org/sqlite、FFmpeg(h264_qsv + zscale/tonemap)、`github.com/coder/websocket`、React+Vite+TS、Vitest。

---

修订历史:

- V1 (2026-06-02): 初始版本。对应需求 V6 的 O-19/O-20/O-21、F-02/F-11/F-12、§8（VFR/旋转/HDR）、D-01/D-06/P-05。前置依赖：slice 1 走路骨架（已完成、已验证）。

---

## 范围

**做：** ffprobe 完整元数据；quick_hash 去重；720p(standard)+480p(low) 代理；导入即 CFR；旋转归一；HDR→SDR 色调映射；不支持格式拒绝；10×10 条带；单帧抽取 API；并发≤2 导入队列；WebSocket 进度；源目录浏览；前端源浏览器/队列/素材库面板。

**不做（后续切片）：** 时间线编辑（slice 3）、画面变换（slice 4）、从源导出与音频（slice 5）、重链/存储清理（slice 6）。

## 文件结构（在 slice 1 基础上）

```text
internal/media/probe.go + probe_test.go        # ffprobe 元数据
internal/media/hash.go + hash_test.go          # quick_hash 指纹
internal/media/ffmpeg.go (修改)                # 代理变体/条带/帧图参数
internal/store/store.go (修改)                 # source 字段扩展 + 迁移
internal/jobs/queue.go + queue_test.go         # 并发任务队列
internal/wshub/hub.go + hub_test.go            # WebSocket 进度
internal/api/api.go (修改)                     # 浏览/导入(去重)/strips/frame/ws 端点
web/src/api.ts (修改)                          # 新增 API
web/src/SourceBrowser.tsx + .test.tsx          # 源浏览器
web/src/SourceLibrary.tsx + .test.tsx          # 素材库 + 导入队列
```

---

## Task 1: ffprobe 完整元数据探测

**Files:** Create `internal/media/probe.go`, `internal/media/probe_test.go`

- [ ] **Step 1: 写解析测试（喂固定 ffprobe JSON，不跑真实进程）**

```go
// internal/media/probe_test.go
package media

import "testing"

func TestParseProbe(t *testing.T) {
 j := []byte(`{"streams":[{"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,"avg_frame_rate":"30000/1001","color_transfer":"smpte2084","side_data_list":[{"rotation":-90}]}],"format":{"duration":"12.5"}}`)
 m, err := parseProbe(j)
 if err != nil {
  t.Fatalf("parse: %v", err)
 }
 if m.Codec != "hevc" || m.Width != 3840 || m.Height != 2160 {
  t.Fatalf("dims: %+v", m)
 }
 if m.Fps < 29.9 || m.Fps > 30.0 {
  t.Fatalf("fps: %v", m.Fps)
 }
 if m.Rotation != 270 {
  t.Fatalf("rotation normalize -90 -> 270, got %d", m.Rotation)
 }
 if !m.IsHDR {
  t.Fatal("smpte2084 should be HDR")
 }
 if m.DurationSec != 12.5 {
  t.Fatalf("dur: %v", m.DurationSec)
 }
}

func TestSupportedCodec(t *testing.T) {
 if !Supported("h264") || !Supported("hevc") {
  t.Fatal("h264/hevc supported")
 }
 if Supported("vp9") {
  t.Fatal("vp9 not supported")
 }
}
```

- [ ] **Step 2: 运行确认失败** — `go test ./internal/media/ -run 'TestParseProbe|TestSupported' -v` → FAIL（未定义）

- [ ] **Step 3: 实现 `probe.go`**

```go
// internal/media/probe.go
package media

import (
 "context"
 "encoding/json"
 "fmt"
 "math"
 "os/exec"
 "strconv"
 "strings"
)

type Meta struct {
 Codec       string
 Width       int
 Height      int
 Fps         float64
 Rotation    int  // 0/90/180/270 顺时针归一
 IsHDR       bool
 DurationSec float64
}

func Supported(codec string) bool {
 switch strings.ToLower(codec) {
 case "h264", "hevc", "h265":
  return true
 }
 return false
}

func Probe(ctx context.Context, ffprobe, in string) (Meta, error) {
 out, err := exec.CommandContext(ctx, ffprobe,
  "-v", "error", "-show_streams", "-show_format", "-of", "json", in).Output()
 if err != nil {
  return Meta{}, fmt.Errorf("ffprobe: %w", err)
 }
 return parseProbe(out)
}

func parseProbe(b []byte) (Meta, error) {
 var p struct {
  Streams []struct {
   CodecType     string `json:"codec_type"`
   CodecName     string `json:"codec_name"`
   Width         int    `json:"width"`
   Height        int    `json:"height"`
   AvgFrameRate  string `json:"avg_frame_rate"`
   ColorTransfer string `json:"color_transfer"`
   SideData      []struct {
    Rotation int `json:"rotation"`
   } `json:"side_data_list"`
  } `json:"streams"`
  Format struct {
   Duration string `json:"duration"`
  } `json:"format"`
 }
 if err := json.Unmarshal(b, &p); err != nil {
  return Meta{}, err
 }
 var m Meta
 for _, s := range p.Streams {
  if s.CodecType != "video" {
   continue
  }
  m.Codec = s.CodecName
  m.Width, m.Height = s.Width, s.Height
  m.Fps = parseRate(s.AvgFrameRate)
  if s.ColorTransfer == "smpte2084" || s.ColorTransfer == "arib-std-b67" {
   m.IsHDR = true
  }
  if len(s.SideData) > 0 {
   m.Rotation = normalizeRotation(s.SideData[0].Rotation)
  }
  break
 }
 m.DurationSec, _ = strconv.ParseFloat(p.Format.Duration, 64)
 if m.Codec == "" {
  return Meta{}, fmt.Errorf("no video stream")
 }
 return m, nil
}

func parseRate(r string) float64 {
 parts := strings.SplitN(r, "/", 2)
 if len(parts) != 2 {
  f, _ := strconv.ParseFloat(r, 64)
  return f
 }
 num, _ := strconv.ParseFloat(parts[0], 64)
 den, _ := strconv.ParseFloat(parts[1], 64)
 if den == 0 {
  return 0
 }
 return math.Round(num/den*1000) / 1000
}

// normalizeRotation 把 ffprobe 的 rotation（常为负、逆时针）归一为 0/90/180/270 顺时针。
func normalizeRotation(r int) int {
 r = ((-r) % 360 + 360) % 360
 switch {
 case r < 45 || r >= 315:
  return 0
 case r < 135:
  return 90
 case r < 225:
  return 180
 default:
  return 270
 }
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git add internal/media/probe.go internal/media/probe_test.go && git commit -m "feat: ffprobe 完整元数据探测(编码/分辨率/帧率/旋转/HDR)"`

---

## Task 2: quick_hash 指纹

**Files:** Create `internal/media/hash.go`, `internal/media/hash_test.go`

- [ ] **Step 1: 写测试**

```go
// internal/media/hash_test.go
package media

import (
 "os"
 "path/filepath"
 "testing"
)

func TestQuickHashStableAndDistinct(t *testing.T) {
 dir := t.TempDir()
 a := filepath.Join(dir, "a.bin")
 os.WriteFile(a, []byte("hello world content for hashing 12345"), 0o600)
 h1, err := QuickHash(a)
 if err != nil || h1 == "" {
  t.Fatalf("hash a: %v", err)
 }
 h2, _ := QuickHash(a)
 if h1 != h2 {
  t.Fatal("hash must be stable")
 }
 b := filepath.Join(dir, "b.bin")
 os.WriteFile(b, []byte("different content entirely here 67890"), 0o600)
 hb, _ := QuickHash(b)
 if hb == h1 {
  t.Fatal("different files must differ")
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现 `hash.go`**

```go
// internal/media/hash.go
package media

import (
 "crypto/sha256"
 "encoding/hex"
 "fmt"
 "io"
 "os"
)

// QuickHash 用 文件大小 + 头 64KB + 尾 64KB 生成指纹（避免全文件哈希）。
func QuickHash(path string) (string, error) {
 f, err := os.Open(path)
 if err != nil {
  return "", err
 }
 defer f.Close()
 st, err := f.Stat()
 if err != nil {
  return "", err
 }
 const chunk = 64 * 1024
 h := sha256.New()
 fmt.Fprintf(h, "size:%d\n", st.Size())
 head := make([]byte, chunk)
 n, _ := f.Read(head)
 h.Write(head[:n])
 if st.Size() > chunk {
  off := st.Size() - chunk
  if off < int64(n) {
   off = int64(n)
  }
  f.Seek(off, io.SeekStart)
  tail := make([]byte, chunk)
  tn, _ := f.Read(tail)
  h.Write(tail[:tn])
 }
 return hex.EncodeToString(h.Sum(nil)), nil
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: quick_hash 源指纹(去重/跨项目匹配)"`

---

## Task 3: store 扩展 source 字段 + 迁移

**Files:** Modify `internal/store/store.go`; add test in `internal/store/store_test.go`

- [ ] **Step 1: 写测试（新字段读写 + quick_hash 查重）**

```go
// internal/store/store_test.go (追加)
func TestSourceMetaAndFindByHash(t *testing.T) {
 s := newTestStore(t)
 p, _ := s.CreateProject("P")
 src, _ := s.CreateSource(p.ID, "/m/a.mp4")
 err := s.UpdateSourceMeta(src.ID, SourceMeta{
  QuickHash: "abc", Codec: "h264", Width: 1920, Height: 1080,
  Fps: 30, Rotation: 90, IsHDR: false, DurationSec: 8,
  Proxy720: "/d/720/1.mp4", Proxy480: "/d/480/1.mp4", StripDir: "/d/strip/1",
  Status: "ready",
 })
 if err != nil {
  t.Fatalf("update meta: %v", err)
 }
 got, _ := s.GetSource(src.ID)
 if got.QuickHash != "abc" || got.Width != 1920 || got.Rotation != 90 || got.Proxy480 == "" {
  t.Fatalf("meta: %+v", got)
 }
 found, _ := s.FindSourceByHash(p.ID, "abc")
 if found == nil || found.ID != src.ID {
  t.Fatalf("find by hash failed")
 }
 none, _ := s.FindSourceByHash(p.ID, "zzz")
 if none != nil {
  t.Fatal("unknown hash should be nil")
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 修改 `store.go`** —
  - 在 `Source` 结构体增字段：`QuickHash, Codec string; Width, Height int; Fps float64; Rotation int; IsHDR bool; Proxy480, StripDir string`（保留原 `ProxyPath` 作为 720p；`Proxy720` 直接读 `ProxyPath`，不另存列）。
  - schema 用幂等迁移（启动时按列名检测后 `ALTER TABLE`）。
  - 新增 `type SourceMeta struct{ QuickHash, Codec string; Width, Height int; Fps float64; Rotation int; IsHDR bool; DurationSec float64; Proxy720, Proxy480, StripDir, Status string }` 与方法 `UpdateSourceMeta(id int64, m SourceMeta) error`（写 proxy_path=Proxy720）、`FindSourceByHash(projectID int64, hash string) (*Source, error)`。
  - `GetSource`/`ListSources` 的 SELECT 增列。

迁移辅助：

```go
// internal/store/store.go (新增)
func (s *Store) ensureColumn(table, col, decl string) {
 rows, err := s.db.Query("PRAGMA table_info(" + table + ")")
 if err != nil {
  return
 }
 defer rows.Close()
 for rows.Next() {
  var cid, notnull, pk int
  var name, ctype string
  var dflt any
  rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk)
  if name == col {
   return
  }
 }
 s.db.Exec("ALTER TABLE " + table + " ADD COLUMN " + col + " " + decl)
}
```

在 `Open` 的 schema Exec 之后调用（对 sources 加 quick_hash/codec/width/height/fps/rotation/is_hdr/proxy480/strip_dir 列）。

- [ ] **Step 4: 运行确认通过** → `go test ./internal/store/ -v` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: store source 元数据字段扩展+迁移+按hash查重"`

---

## Task 4: 代理变体 + CFR + 旋转 + HDR 参数

**Files:** Modify `internal/media/ffmpeg.go`; test in `internal/media/ffmpeg_test.go`

- [ ] **Step 1: 写测试**

```go
// internal/media/ffmpeg_test.go (追加)
func TestProxyVariantArgs(t *testing.T) {
 a := strings.Join(ProxyVariantArgs("/in.mp4", "/o.mp4", 720, 30, false), " ")
 if !strings.Contains(a, "scale=-2:720") || !strings.Contains(a, "h264_qsv") {
  t.Fatalf("720 args: %s", a)
 }
 if !strings.Contains(a, "-r 30") || !strings.Contains(a, "cfr") {
  t.Fatalf("must force CFR: %s", a)
 }
 b := strings.Join(ProxyVariantArgs("/in.mp4", "/o.mp4", 480, 30, false), " ")
 if !strings.Contains(b, "scale=-2:480") || !strings.Contains(b, "800k") {
  t.Fatalf("480 args: %s", b)
 }
 c := strings.Join(ProxyVariantArgs("/in.mp4", "/o.mp4", 720, 30, true), " ")
 if !strings.Contains(c, "tonemap") || !strings.Contains(c, "zscale") {
  t.Fatalf("HDR tonemap missing: %s", c)
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — 在 `ffmpeg.go` 增 `ProxyVariantArgs`，并把旧 `ProxyArgs(in,out)` 改为薄封装以不破坏 slice1 测试：

```go
// internal/media/ffmpeg.go (新增)
func ProxyVariantArgs(in, out string, height int, fps float64, hdr bool) []string {
 var vf []string
 if hdr {
  vf = append(vf, "zscale=transfer=linear:npl=100", "tonemap=tonemap=hable:desat=0",
   "zscale=primaries=bt709:transfer=bt709:matrix=bt709", "format=yuv420p")
 }
 vf = append(vf, fmt.Sprintf("scale=-2:%d", height))
 br := "1500k"
 if height <= 480 {
  br = "800k"
 }
 return []string{
  "-y", "-hide_banner", "-i", in,
  "-vf", strings.Join(vf, ","),
  "-r", trimNum(fps), "-vsync", "cfr",
  "-c:v", "h264_qsv", "-b:v", br,
  "-c:a", "aac", "-b:a", "128k",
  out,
 }
}
```

并把 slice1 的 `func ProxyArgs(in, out string) []string { return ProxyVariantArgs(in, out, 720, 30, false) }`。

- [ ] **Step 4: 运行确认通过** → PASS（slice1 原 ProxyArgs 测试不回归）
- [ ] **Step 5: Commit** — `git commit -am "feat: 720p/480p 代理变体+CFR+HDR色调映射"`

---

## Task 5: 条带 strip 生成参数

**Files:** Modify `internal/media/ffmpeg.go`; test

- [ ] **Step 1: 写测试**

```go
func TestStripArgs(t *testing.T) {
 a := strings.Join(StripArgs("/in.mp4", "/o/strip_%03d.jpg", 10, 10, 160, 1.0), " ")
 if !strings.Contains(a, "fps=1/1") || !strings.Contains(a, "tile=10x10") || !strings.Contains(a, "scale=160:-1") {
  t.Fatalf("strip args: %s", a)
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// StripArgs 生成 cols×rows 网格条带；everySec=每隔多少秒取一帧。
func StripArgs(in, outPattern string, cols, rows, thumbW int, everySec float64) []string {
 return []string{
  "-y", "-hide_banner", "-i", in,
  "-vf", fmt.Sprintf("fps=1/%s,scale=%d:-1,tile=%dx%d", trimNum(everySec), thumbW, cols, rows),
  "-q:v", "4",
  outPattern,
 }
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 时间线条带(10x10网格)生成参数"`

---

## Task 6: 单帧抽取参数

**Files:** Modify `internal/media/ffmpeg.go`; test

- [ ] **Step 1: 写测试**

```go
func TestFrameArgs(t *testing.T) {
 a := strings.Join(FrameArgs("/in.mp4", "/o.jpg", 3.5), " ")
 if !strings.Contains(a, "-ss 3.5") || !strings.Contains(a, "-frames:v 1") || !strings.Contains(a, "/o.jpg") {
  t.Fatalf("frame args: %s", a)
 }
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// FrameArgs 抽取 atSec 处单帧为 jpg（-ss 在 -i 前为快速 seek）。
func FrameArgs(in, out string, atSec float64) []string {
 return []string{
  "-y", "-hide_banner", "-ss", trimNum(atSec), "-i", in,
  "-frames:v", "1", "-q:v", "3", out,
 }
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 单帧抽取参数(scrub/帧图轨)"`

---

## Task 7: 并发导入队列(≤2)

**Files:** Create `internal/jobs/queue.go`, `internal/jobs/queue_test.go`

- [ ] **Step 1: 写测试（并发上限 + 全部完成）**

```go
// internal/jobs/queue_test.go
package jobs

import (
 "sync"
 "sync/atomic"
 "testing"
 "time"
)

func TestQueueConcurrencyCap(t *testing.T) {
 var running, maxSeen int32
 var mu sync.Mutex
 q := New(2, func(j Job) {
  n := atomic.AddInt32(&running, 1)
  mu.Lock()
  if n > maxSeen {
   maxSeen = n
  }
  mu.Unlock()
  time.Sleep(30 * time.Millisecond)
  atomic.AddInt32(&running, -1)
 })
 var wg sync.WaitGroup
 for i := 0; i < 6; i++ {
  wg.Add(1)
  q.Submit(Job{ID: int64(i)}, func() { wg.Done() })
 }
 wg.Wait()
 if maxSeen > 2 {
  t.Fatalf("concurrency exceeded cap: %d", maxSeen)
 }
 q.Close()
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// internal/jobs/queue.go
package jobs

type Job struct {
 ID   int64
 Kind string
}

type item struct {
 job  Job
 done func()
}

type Queue struct {
 ch      chan item
 handler func(Job)
}

func New(workers int, handler func(Job)) *Queue {
 q := &Queue{ch: make(chan item, 256), handler: handler}
 for i := 0; i < workers; i++ {
  go func() {
   for it := range q.ch {
    q.handler(it.job)
    if it.done != nil {
     it.done()
    }
   }
  }()
 }
 return q
}

func (q *Queue) Submit(j Job, done func()) { q.ch <- item{job: j, done: done} }
func (q *Queue) Close()                    { close(q.ch) }
```

- [ ] **Step 4: 运行确认通过** → `go test ./internal/jobs/ -v` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 并发导入队列(worker pool, 上限2)"`

---

## Task 8: WebSocket 进度 Hub

**Files:** Create `internal/wshub/hub.go`, `internal/wshub/hub_test.go`

- [ ] **Step 1: 写测试（订阅 + 广播到对应项目）**

```go
// internal/wshub/hub_test.go
package wshub

import "testing"

func TestBroadcastToProject(t *testing.T) {
 h := New()
 ch := h.Subscribe(7)
 h.Publish(7, []byte(`{"a":1}`))
 select {
 case msg := <-ch:
  if string(msg) != `{"a":1}` {
   t.Fatalf("msg: %s", msg)
  }
 default:
  t.Fatal("expected message")
 }
 h.Publish(9, []byte("x"))
 select {
 case <-ch:
  t.Fatal("should not receive other project's message")
 default:
 }
 h.Unsubscribe(7, ch)
}
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// internal/wshub/hub.go
package wshub

import "sync"

type Hub struct {
 mu   sync.Mutex
 subs map[int64]map[chan []byte]struct{}
}

func New() *Hub { return &Hub{subs: map[int64]map[chan []byte]struct{}{}} }

func (h *Hub) Subscribe(projectID int64) chan []byte {
 ch := make(chan []byte, 16)
 h.mu.Lock()
 if h.subs[projectID] == nil {
  h.subs[projectID] = map[chan []byte]struct{}{}
 }
 h.subs[projectID][ch] = struct{}{}
 h.mu.Unlock()
 return ch
}

func (h *Hub) Unsubscribe(projectID int64, ch chan []byte) {
 h.mu.Lock()
 if m := h.subs[projectID]; m != nil {
  delete(m, ch)
 }
 h.mu.Unlock()
 close(ch)
}

func (h *Hub) Publish(projectID int64, msg []byte) {
 h.mu.Lock()
 defer h.mu.Unlock()
 for ch := range h.subs[projectID] {
  select {
  case ch <- msg:
  default:
  }
 }
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: WebSocket 进度 Hub(按项目订阅/广播)"`

---

## Task 9: API — 源浏览/导入去重/代理变体/条带/帧图/WS 端点

**Files:** Modify `internal/api/api.go`, `cmd/server/main.go`；`go get github.com/coder/websocket`

- [ ] **Step 1: 写 httptest 测试** — 登录后：①`GET /api/browse?path=<media_root>` 返回目录/视频项，越界路径 400；②`GET /api/projects/:id/sources/:sid/frame`（缺 `sec` 400）；③重复导入同文件返回 200 + 相同 `source_id`（不新建）。注入桩 ffmpeg：把 `Deps.FFmpegBin`/`FFprobe` 指向测试用脚本（生成假产物 + 假 ffprobe JSON），或在 Deps 引入可替换的函数字段。沿用 slice1 cookiejar 登录模式。

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — 在 `api.go`：
  - `Deps` 增 `Jobs *jobs.Queue`、`WS *wshub.Hub`。
  - `browseHandler`：列 `path`（须在 media_roots 白名单内）下的目录与 `.mp4/.mov` 文件，返回 `{entries:[{name,path,is_dir}]}`。
  - `importSource` 改造：`media.QuickHash(path)` → `store.FindSourceByHash` 命中则返回该 source(200)；否则建 source、`Jobs.Submit` 异步：`media.Probe`（`!Supported(codec)` → status=failed + WS 提示）→ 生成 `proxy720`(`ProxyVariantArgs(...,720,fps,hdr)`)+`proxy480`(`...,480,...`)+条带(`StripArgs`)→`UpdateSourceMeta(status=ready)`，每阶段 `WS.Publish(projectID, json{source_id,phase,percent})`。
  - `frameHandler`：源就绪后 `media.FrameArgs` 生成并缓存 `data/frames/<sid>/<sec>.jpg` → `c.File`。
  - `stripHandler`：服务 `data/strip/<sid>/strip_NNN.jpg`。
  - `wsHandler`：`websocket.Accept` → cookie 鉴权 → `Subscribe(projectID)`→写循环→关闭 `Unsubscribe`。
  - 路由：`authed.GET("/browse")`、`/projects/:id/sources/:sid/frame`、`/projects/:id/sources/:sid/strip/:n`、`r.GET("/ws/progress")`。
  - `main.go`：`jobs.New(2, handler)`、`wshub.New()` 注入。

- [ ] **Step 4: 运行确认通过** → `go build ./... && go test ./... -short` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: API 源浏览/去重导入流水线/条带/帧图/WS进度"`

---

## Task 10: 前端 API 客户端新增

**Files:** Modify `web/src/api.ts`；test in `web/src/api.test.ts`

- [ ] **Step 1: 写测试** — 断言 `browse(path)` 调 `/api/browse?path=`；`sourceFrameURL(pid,sid,sec)` 拼对 URL。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```ts
// web/src/api.ts (追加)
export type BrowseEntry = { name: string; path: string; is_dir: boolean };
export const browse = (path: string) =>
  fetch(`/api/browse?path=${encodeURIComponent(path)}`).then(j<{ entries: BrowseEntry[] }>).then((r) => r.entries ?? []);
export const sourceFrameURL = (pid: number, sid: number, sec: number) =>
  `/api/projects/${pid}/sources/${sid}/frame?sec=${sec}`;
export function connectProgress(pid: number, onMsg: (m: any) => void): () => void {
  const ws = new WebSocket(`${location.origin.replace("http", "ws")}/ws/progress?project_id=${pid}`);
  ws.onmessage = (e) => onMsg(JSON.parse(e.data));
  return () => ws.close();
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 前端 API 新增 browse/frame/ws"`

---

## Task 11: 前端源浏览器

**Files:** Create `web/src/SourceBrowser.tsx`, `web/src/SourceBrowser.test.tsx`

- [ ] **Step 1: 写测试** — mock `browse` 返回 1 目录 + 1 视频；断言渲染两项；勾选视频 + 点"导入选中"触发 `onImport([path])`。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — 当前路径状态 + `useEffect`→`browse`；目录项点击进入下一级；视频项可勾选；底部"导入选中(N)"调 `onImport`。复用 `.phone/.list-item/.row`。
- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 前端源浏览器(目录导航+多选导入)"`

---

## Task 12: 前端素材库 + 导入队列（WS 进度）

**Files:** Create `web/src/SourceLibrary.tsx`, `web/src/SourceLibrary.test.tsx`；Modify `web/src/EditorPage.tsx`

- [ ] **Step 1: 写测试** — mock `listSources` 返回 pending/ready 各一；断言状态徽标；ready 有"添加到时间线"按钮、pending 禁用。
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现** — `SourceLibrary` 列素材 + 状态 + 进度条（订阅 `connectProgress`，收到 source_id 的消息时刷新该项）；`EditorPage` 用 `SourceBrowser`(导入入口) + `SourceLibrary` 替换 slice1 内联素材列表。
- [ ] **Step 4: 运行确认通过 + 构建** → `npm run test && npm run build` PASS
- [ ] **Step 5: Commit** — `git commit -am "feat: 前端素材库+导入队列(WS进度)"`

---

## Task 13: 集成验证

- [ ] **Step 1:** `go test ./... -short` + `cd web && npm run test` 全绿
- [ ] **Step 2:** 本地起服务，导入合成样片（`ffmpeg -f lavfi -i testsrc=...` 生成 30fps 与变帧率两种），确认生成 720p+480p 代理、条带、帧图；重复导入复用；WS 进度可见
- [ ] **Step 3:** 写 `docs/test/slice2-verification-2026-06-02.md`（含修订历史）
- [ ] **Step 4: Commit** — `git commit -am "test: 切片2 媒体流水线验证记录"`

---

## 完成标准

- 后端/前端测试全绿；导入产出 720p+480p 代理 + 条带 + 可抽帧；quick_hash 去重生效；并发≤2；WS 进度可见；不支持格式被拒。

## Self-Review

- 覆盖：O-19(Task9/11)、O-20(Task7/9/12)、O-21(Task12)、F-02(Task4)、F-11(Task1/4)、F-12(Task1/9)、§8 VFR/旋转/HDR(Task1/4)、D-01/P-05 条带(Task5)、D-06 帧图(Task6)。
- 类型一致：`Meta`(T1)/`SourceMeta`(T3)/`ProxyVariantArgs`(T4)/`jobs.Queue`(T7)/`wshub.Hub`(T8) 贯穿 T9 装配；前端 `browse/sourceFrameURL/connectProgress`(T10) 被 T11/T12 使用。
