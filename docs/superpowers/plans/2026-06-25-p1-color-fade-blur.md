# P1 第二批：调色+音频淡入淡出+模糊背景 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现 L-02 色彩调色（亮度/对比度/饱和度/色温/色调）、L-10 音频淡入淡出、L-09 模糊背景填充，覆盖 DB 迁移、后端 API、导出 filter_complex、前端预览与控件。

**Architecture:** clips 表扩展 7 个字段（brightness/contrast/saturation/temperature/tint/fade_in_sec/fade_out_sec）；导出 filter_complex 在视频链插入 `eq` 滤镜、音频链插入 `afade` 滤镜、fit_mode="blur" 时用源视频模糊版替代黑底；前端 ParamPanel 新增色彩滑块行和淡入淡出控件，PreviewPlayer 用 CSS filter 实时预览色彩，模糊背景用模糊 `<video>` 层。

**Tech Stack:** Go (Gin/SQLite)、React (Vite/TS)、FFmpeg (eq/afade/boxblur 滤镜)、CSS filter

---

## File Structure

- Modify: `internal/store/store.go` — Clip/ClipInput 扩展 7 字段 + DB 迁移 + SQL
- Modify: `internal/timeline/ops.go` — TClip 扩展 7 字段
- Modify: `internal/api/api.go` — 转换函数 + transformHandler + export handler
- Modify: `internal/media/export.go` — ExportClipV2 扩展 + filter_complex 插入 eq/afade/blur
- Create: `internal/media/export_color_test.go` — 色彩/淡入淡出/模糊导出测试
- Modify: `web/src/api.ts` — Clip 类型 + ClipTransform 类型扩展
- Modify: `web/src/transform.ts` — 新增 colorFilter() + fitScale blur 分支
- Modify: `web/src/PreviewPlayer.tsx` — CSS filter + 模糊背景层
- Modify: `web/src/ParamPanel.tsx` — 色彩滑块行 + 淡入淡出控件 + Blur 按钮
- Modify: `web/src/EditorPage.tsx` — color/fade state + 同步/持久化

---

### Task 1: DB 迁移 + 后端结构体扩展

**Files:**
- Modify: `internal/store/store.go`
- Modify: `internal/timeline/ops.go`
- Test: `internal/timeline/ops_test.go`

- [ ] **Step 1: 扩展 TClip 结构体**

在 `internal/timeline/ops.go` 的 TClip 结构体末尾添加：

```go
type TClip struct {
	ID       int64   `json:"id"`
	SourceID int64   `json:"source_id"`
	In       int     `json:"in_frame"`
	Out      int     `json:"out_frame"`
	TX       float64 `json:"tx"`
	TY       float64 `json:"ty"`
	Scale    float64 `json:"scale"`
	Rotation float64 `json:"rotation"`
	FitMode  string  `json:"fit_mode"`
	FlipH    bool    `json:"flip_h"`
	FlipV    bool    `json:"flip_v"`
	GroupID  int64   `json:"group_id"`
	FrameFPS int     `json:"frame_fps"`
	Speed    float64 `json:"speed"`
	Volume   float64 `json:"volume"`
	Muted    bool    `json:"muted"`
	// 色彩调色 (L-02)
	Brightness   float64 `json:"brightness"`
	Contrast     float64 `json:"contrast"`
	Saturation   float64 `json:"saturation"`
	Temperature  float64 `json:"temperature"`
	Tint         float64 `json:"tint"`
	// 音频淡入淡出 (L-10)
	FadeInSec  float64 `json:"fade_in_sec"`
	FadeOutSec float64 `json:"fade_out_sec"`
}
```

- [ ] **Step 2: 扩展 Clip 和 ClipInput 结构体**

在 `internal/store/store.go` 的 Clip 和 ClipInput 结构体末尾添加相同字段：

```go
// Clip 结构体末尾添加：
	Brightness   float64 `json:"brightness"`
	Contrast     float64 `json:"contrast"`
	Saturation   float64 `json:"saturation"`
	Temperature  float64 `json:"temperature"`
	Tint         float64 `json:"tint"`
	FadeInSec    float64 `json:"fade_in_sec"`
	FadeOutSec   float64 `json:"fade_out_sec"`

// ClipInput 结构体末尾添加相同字段
```

- [ ] **Step 3: 添加 ensureColumn 迁移**

在 `internal/store/store.go` 的 `Open()` 函数 `ensureColumn` 循环中添加：

```go
{"brightness", "REAL NOT NULL DEFAULT 0"},
{"contrast", "REAL NOT NULL DEFAULT 1"},
{"saturation", "REAL NOT NULL DEFAULT 1"},
{"temperature", "REAL NOT NULL DEFAULT 0"},
{"tint", "REAL NOT NULL DEFAULT 0"},
{"fade_in_sec", "REAL NOT NULL DEFAULT 0"},
{"fade_out_sec", "REAL NOT NULL DEFAULT 0"},
```

- [ ] **Step 4: 更新 AppendClipWithFPS INSERT**

```go
r, err := tx.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,frame_fps,speed,volume,muted,contrast,saturation) VALUES(?,?,?,?,?,0,0,1,0,'contain',0,0,?,1.0,1.0,0,1,1)",
	projectID, sourceID, inFrame, outFrame, next, frameFPS)
```

返回的 Clip 也需要设置默认值：`Contrast: 1, Saturation: 1`

- [ ] **Step 5: 更新 ListClips SELECT + Scan**

```go
rows, err := s.db.Query("SELECT id,project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id,frame_fps,speed,volume,muted,brightness,contrast,saturation,temperature,tint,fade_in_sec,fade_out_sec FROM clips WHERE project_id=? ORDER BY sort_order", projectID)
```

Scan 添加 `&c.Brightness, &c.Contrast, &c.Saturation, &c.Temperature, &c.Tint, &c.FadeInSec, &c.FadeOutSec`

- [ ] **Step 6: 更新 ReplaceClips UPDATE/INSERT**

UPDATE 语句添加新字段，INSERT 语句添加新字段，使用 `nzf()` 回退默认值（contrast/saturation 默认 1.0，其余默认 0）。

- [ ] **Step 7: 更新 snapshotClips**

ClipInput 构造添加新字段。

- [ ] **Step 8: 更新 InsertAfter 默认值**

在 `internal/timeline/ops.go` 的 `InsertAfter` 中设置新字段默认值：

```go
if nc.Contrast == 0 {
    nc.Contrast = 1.0
}
if nc.Saturation == 0 {
    nc.Saturation = 1.0
}
```

- [ ] **Step 9: 更新转换函数**

在 `internal/api/api.go` 的 `toTClips`、`toClipInputs`、`clipsToInputs` 三个函数中传递新字段。

- [ ] **Step 10: 编写测试并运行**

在 `internal/timeline/ops_test.go` 添加 Split/Duplicate 继承色彩字段的测试。

Run: `go test ./internal/timeline/ ./internal/store/ -v`
Expected: PASS

- [ ] **Step 11: Commit**

```bash
git add internal/store/store.go internal/timeline/ops.go internal/timeline/ops_test.go internal/api/api.go
git commit -m "feat: clips 表扩展色彩/淡入淡出字段 — DB迁移+结构体+SQL+转换函数"
```

---

### Task 2: 导出 filter_complex — eq/afade/blur

**Files:**
- Modify: `internal/media/export.go`
- Modify: `internal/api/api.go` (export handler)
- Create: `internal/media/export_color_test.go`

- [ ] **Step 1: 扩展 ExportClipV2 结构体**

```go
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
	Speed         float64
	Volume        float64
	Muted         bool
	// 色彩调色 (L-02)
	Brightness  float64
	Contrast    float64
	Saturation  float64
	Temperature float64
	Tint        float64
	// 音频淡入淡出 (L-10)
	FadeInSec  float64
	FadeOutSec float64
}
```

- [ ] **Step 2: 在视频链插入 eq 滤镜**

在 `ExportArgsV2` 的视频链中，`scale` 之后、`rotate` 之前插入 eq 滤镜：

```go
// 色彩调色 eq 滤镜（有任一参数偏离默认值时添加）
hasColor := nz(c.Brightness, 0) != 0 || nz(c.Contrast, 1) != 1 || nz(c.Saturation, 1) != 1
if hasColor {
    fmt.Fprintf(&fc, ",eq=brightness=%s:contrast=%s:saturation=%s",
        trimNum(nz(c.Brightness, 0)), trimNum(nz(c.Contrast, 1)), trimNum(nz(c.Saturation, 1)))
}
// 色温/色调用 colorbalance 滤镜近似
hasTempTint := nz(c.Temperature, 0) != 0 || nz(c.Tint, 0) != 0
if hasTempTint {
    temp := nz(c.Temperature, 0)
    tint := nz(c.Tint, 0)
    // 色温：正→暖色(红+蓝-)，负→冷色(蓝+红-)
    // 色调：正→偏绿，负→偏品红
    fmt.Fprintf(&fc, ",colorbalance=rs=%s:bs=%s:gs=%s",
        trimNum(temp*0.3), trimNum(-temp*0.3), trimNum(tint*0.3))
}
```

- [ ] **Step 3: 在音频链插入 afade 滤镜**

在音频链 `volume` 之后、`aresample` 之前插入：

```go
// 音频淡入淡出 (L-10)
fadeIn := nz(c.FadeInSec, 0)
fadeOut := nz(c.FadeOutSec, 0)
if fadeIn > 0 {
    fmt.Fprintf(&fc, ",afade=t=in:st=0:d=%s", trimNum(fadeIn))
}
if fadeOut > 0 {
    fadeOutStart := dur0 - fadeOut
    if fadeOutStart < 0 {
        fadeOutStart = 0
    }
    fmt.Fprintf(&fc, ",afade=t=out:st=%s:d=%s", trimNum(fadeOutStart), trimNum(fadeOut))
}
```

- [ ] **Step 4: 模糊背景填充 (fit_mode="blur")**

在背景生成处添加 blur 分支：

```go
if c.FitMode == "blur" {
    // 模糊背景：源视频缩放到输出尺寸 + boxblur
    fmt.Fprintf(&fc, "[%d:v]trim=start=%s:end=%s,setpts=PTS-STARTPTS,scale=%d:%d,boxblur=20:1[bg%d];",
        i, trimNum(c.InSec), trimNum(c.OutSec), o.OutW, o.OutH, i)
} else {
    fmt.Fprintf(&fc, "color=c=black:s=%dx%d:r=%d:d=%s[bg%d];", o.OutW, o.OutH, o.Fps, trimNum(dur0), i)
}
```

注意：blur 模式下背景也需要调速（与前景一致），所以 trim 后也要加 `setpts=PTS/{speed}`。

- [ ] **Step 5: 更新 fitScaleGo 添加 blur 分支**

在 `fitScaleGo` 中，`"blur"` 与 `"contain"` 使用相同的缩放逻辑（前景 contain 缩放，背景用模糊覆盖）。

- [ ] **Step 6: 更新 export handler 传递新字段**

在 `internal/api/api.go` 的 export handler 中，构造 `ExportClipV2` 时传入色彩和淡入淡出字段。

- [ ] **Step 7: 编写导出测试**

创建 `internal/media/export_color_test.go`，测试：
- eq 滤镜在 brightness≠0 时生成
- afade in/out 在 fadeInSec/fadeOutSec>0 时生成
- blur 模式使用 boxblur 而非 color=black

Run: `go test ./internal/media/ -run TestExportColor -v`
Expected: PASS

- [ ] **Step 8: Commit**

```bash
git add internal/media/export.go internal/media/export_color_test.go internal/api/api.go
git commit -m "feat: 导出 filter_complex 应用色彩(eq)+淡入淡出(afade)+模糊背景(boxblur)"
```

---

### Task 3: 前端类型 + transform.ts

**Files:**
- Modify: `web/src/api.ts`
- Modify: `web/src/transform.ts`

- [ ] **Step 1: 扩展 Clip 和 ClipTransform 类型**

在 `web/src/api.ts` 中：

```typescript
export type Clip = { id: number; source_id: number; sort_order: number; in_frame: number; out_frame: number; group_id?: number; tx?: number; ty?: number; scale?: number; rotation?: number; fit_mode?: string; flip_h?: boolean; flip_v?: boolean; frame_fps?: number; speed?: number; volume?: number; muted?: boolean; brightness?: number; contrast?: number; saturation?: number; temperature?: number; tint?: number; fade_in_sec?: number; fade_out_sec?: number };

export type ClipTransform = {
  tx?: number; ty?: number; scale?: number; rotation?: number;
  fit_mode?: string; flip_h?: boolean; flip_v?: boolean;
  brightness?: number; contrast?: number; saturation?: number;
  temperature?: number; tint?: number;
  fade_in_sec?: number; fade_out_sec?: number;
};
```

- [ ] **Step 2: 新增 colorFilter() 函数**

在 `web/src/transform.ts` 中添加：

```typescript
// 色彩参数 → CSS filter 字符串（用于预览实时反映调色效果）
export function colorFilter(brightness: number = 0, contrast: number = 1, saturation: number = 1, temperature: number = 0, tint: number = 0): string {
  const parts: string[] = [];
  if (brightness !== 0) parts.push(`brightness(${1 + brightness})`);
  if (contrast !== 1) parts.push(`contrast(${contrast})`);
  if (saturation !== 1) parts.push(`saturate(${saturation})`);
  // 色温用 sepia + hue-rotate 近似
  if (temperature > 0) parts.push(`sepia(${temperature * 0.3})`);
  else if (temperature < 0) parts.push(`hue-rotate(${temperature * 30}deg)`);
  // 色调用 hue-rotate 近似
  if (tint !== 0) parts.push(`hue-rotate(${tint * 30}deg)`);
  return parts.length > 0 ? parts.join(" ") : "none";
}
```

- [ ] **Step 3: 更新 fitScale 添加 blur 分支**

在 `web/src/transform.ts` 的 `fitScale` 函数中，`"blur"` 与 `"contain"` 使用相同逻辑。

- [ ] **Step 4: 运行测试**

Run: `cd web && npx vitest run transform.test.ts`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/api.ts web/src/transform.ts
git commit -m "feat: 前端类型扩展色彩/淡入淡出 + colorFilter() + fitScale blur 分支"
```

---

### Task 4: PreviewPlayer CSS filter + 模糊背景层

**Files:**
- Modify: `web/src/PreviewPlayer.tsx`

- [ ] **Step 1: 添加 color props**

PreviewPlayer 接受新的可选 props：`brightness?`, `contrast?`, `saturation?`, `temperature?`, `tint?`

- [ ] **Step 2: 在 video style 中添加 filter**

```tsx
const filter = colorFilter(brightness, contrast, saturation, temperature, tint);

<video
  ref={videoRef}
  src={`/files/proxy/${source.id}.mp4`}
  style={{
    width: "100%",
    height: "100%",
    objectFit: "none",
    transform: previewTransform(transform, srcW, srcH, containerW, containerH, fitMode),
    filter,
  }}
/>
```

- [ ] **Step 3: 模糊背景层**

当 `fitMode === "blur"` 时，在容器内添加一个模糊的背景 `<video>`：

```tsx
{fitMode === "blur" && (
  <video
    src={`/files/proxy/${source.id}.mp4`}
    style={{
      position: "absolute",
      width: "100%",
      height: "100%",
      objectFit: "cover",
      filter: "blur(20px)",
      transform: `scale(1.1)`, // 稍微放大避免边缘
    }}
    playsInline
    muted
    preload="auto"
    // 同步播放状态
    ref={blurVideoRef}
  />
)}
```

- [ ] **Step 4: 同步模糊背景视频播放**

在播放/暂停/seek 的 useEffect 中，同步模糊背景视频的播放状态和 currentTime。

- [ ] **Step 5: 更新测试**

更新 `PreviewPlayer.test.tsx` 的 baseProps 添加色彩默认值。

Run: `cd web && npx vitest run PreviewPlayer.test.tsx`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add web/src/PreviewPlayer.tsx web/src/PreviewPlayer.test.tsx
git commit -m "feat: PreviewPlayer CSS filter 色彩预览 + 模糊背景层"
```

---

### Task 5: ParamPanel 色彩控件 + 淡入淡出 + Blur 按钮

**Files:**
- Modify: `web/src/ParamPanel.tsx`
- Modify: `web/src/EditorPage.tsx`

- [ ] **Step 1: ParamPanel 新增 props**

```typescript
// 色彩参数
brightness?: number;
contrast?: number;
saturation?: number;
temperature?: number;
tint?: number;
onColorChange?: (field: string, value: number) => void;
// 淡入淡出
fadeInSec?: number;
fadeOutSec?: number;
onFadeChange?: (field: "fade_in_sec" | "fade_out_sec", value: number) => void;
```

- [ ] **Step 2: Fit mode 添加 Blur 按钮**

在 Contain/Cover/Custom 按钮组后添加 Blur 按钮。

- [ ] **Step 3: 新增色彩调色行**

在音量行之前添加 5 个 range slider：
- 亮度: -1~1, step 0.05, 默认 0
- 对比度: 0~2, step 0.05, 默认 1
- 饱和度: 0~3, step 0.05, 默认 1
- 色温: -1~1, step 0.05, 默认 0
- 色调: -1~1, step 0.05, 默认 0

每个 slider 双击重置默认值。

- [ ] **Step 4: 新增淡入淡出行**

在音量行之后添加两个 number input：
- 淡入(秒): 0~10, step 0.1, 默认 0
- 淡出(秒): 0~10, step 0.1, 默认 0

- [ ] **Step 5: EditorPage 状态管理**

添加 color state（brightness/contrast/saturation/temperature/tint）和 fade state（fadeInSec/fadeOutSec），参考 volume 的防抖持久化模式：
- 切换片段时从 currentClip 同步
- 修改时乐观更新 clips + 防抖 500ms 持久化（通过 setTransform API）
- transformVersion 依赖确保 undo/redo 同步

- [ ] **Step 6: 传递 props**

将色彩和淡入淡出 props 传递给 PreviewPlayer 和 ParamPanel。

- [ ] **Step 7: 更新测试**

更新 ParamPanel.test.tsx 和 EditorPage.test.tsx。

Run: `cd web && npx vitest run`
Expected: PASS

- [ ] **Step 8: Commit**

```bash
git add web/src/ParamPanel.tsx web/src/ParamPanel.test.tsx web/src/EditorPage.tsx web/src/EditorPage.test.tsx
git commit -m "feat: ParamPanel 色彩滑块+淡入淡出控件+Blur 按钮 + EditorPage 状态管理"
```

---

### Task 6: 全量测试 + 构建验证

- [ ] **Step 1: Go 全量测试**

Run: `go test ./... -short`
Expected: All PASS

- [ ] **Step 2: 前端测试**

Run: `cd web && npx vitest run`
Expected: All PASS

- [ ] **Step 3: TypeScript 类型检查**

Run: `cd web && npx tsc -b`
Expected: 0 errors

- [ ] **Step 4: 生产构建**

Run: `cd web && npm run build`
Expected: Success

- [ ] **Step 5: Commit**

```bash
git add -A
git commit -m "test: 全量测试通过 — P1 第二批调色/淡入淡出/模糊背景"
```

---

## Self-Review

### Spec coverage
- L-02 色彩调色: Task 1 (DB+struct) + Task 2 (eq filter) + Task 3 (colorFilter) + Task 5 (sliders) ✅
- L-10 音频淡入淡出: Task 1 (DB+struct) + Task 2 (afade filter) + Task 5 (inputs) ✅
- L-09 模糊背景: Task 2 (boxblur in export) + Task 3 (fitScale blur) + Task 4 (blur video layer) + Task 5 (Blur button) ✅

### Placeholder scan
- No TBD/TODO found. All steps have concrete code.

### Type consistency
- `Brightness/Contrast/Saturation/Temperature/Tint/FadeInSec/FadeOutSec` used consistently across TClip, Clip, ClipInput, ExportClipV2, Clip (TS), ClipTransform (TS).
- `colorFilter()` function name consistent in transform.ts and PreviewPlayer.tsx.
- `onColorChange` / `onFadeChange` callback names consistent.
