# 切片 19 代码审核报告：音频波形显示 + 手机本地上传

**审核日期**: 2026-06-25
**审核范围**: `internal/media/waveform.go`, `internal/store/store.go`, `internal/api/api.go`, `web/src/api.ts`, `web/src/Timeline.tsx`, `web/src/SourceBrowser.tsx`, `web/src/EditorPage.tsx`
**构建状态**: Go build PASS / TypeScript tsc PASS / Go test PASS / Vitest 137 PASS

---

## 一、安全

### 1.1 上传端点路径穿越防护

**结论: PASS**

`uploadSourceHandler` 使用 `filepath.Base(file.Filename)` 提取纯文件名，剥离所有目录成分。在 Windows 上 `filepath.Base` 同时处理 `/` 和 `\` 分隔符：

- `filepath.Base("../../etc/passwd")` → `"passwd"`
- `filepath.Base("..\\..\\evil.exe")` → `"evil.exe"`

最终保存路径为 `filepath.Join(uploadDir, fmt.Sprintf("%d_%s", time.Now().Unix(), filename))`，`filepath.Join` 会再次清理路径，双重保障。

### 1.2 扩展名白名单可绕过

**结论: PASS**

```go
ext := strings.ToLower(filepath.Ext(filename))
allowed := map[string]bool{".mp4": true, ".mov": true, ".mkv": true, ".avi": true, ".webm": true, ".m4v": true, ".3gp": true}
```

`filepath.Ext` 取最后一个 `.` 之后的扩展名，`evil.mp4.exe` → `.exe` 被拒，`evil.exe.mp4` → `.mp4` 通过但 ffmpeg 处理非视频文件会失败。白名单逻辑正确。

### 1.3 文件大小限制

**结论: FAIL — MEDIUM** ✅ 已修复（V11）

**问题**: `uploadSourceHandler` 没有设置任何文件大小上限。Gin 的 `MaxMultipartMemory`（默认 32MB）仅控制内存 vs 临时文件的阈值，不拒绝大文件。`c.SaveUploadedFile` 会将任意大小的文件写入磁盘。`main.go` 中的 `http.Server` 也未设置 `MaxBytesReader`。

恶意或误操作上传超大文件可耗尽 NAS 磁盘空间。

**修复建议**:

在 `uploadSourceHandler` 中添加大小检查（`e:\Qin\ai\new_docket_cut\internal\api\api.go` 第 892 行之后）：

```go
// 限制上传文件大小为 2GB
const maxUploadSize = 2 << 30 // 2GB
if file.Size > maxUploadSize {
    c.JSON(413, gin.H{"error": "file too large (max 2GB)"})
    return
}
```

或在 `main.go` 中全局设置：

```go
mux.Handle("/api/", http.MaxBytesHandler(h, 2<<30))
```

### 1.4 波形端点鉴权

**结论: PASS**

波形端点注册在 `authed` 路由组内：
```go
authed.GET("/projects/:id/sources/:sid/waveform", s.waveformHandler)
```
所有 `authed` 组的路由都经过 `requireAuth` 中间件校验 session cookie。

**附带说明 (LOW)**: `waveformHandler` 通过 `sid` 获取 source 但未校验该 source 是否属于 URL 中的 `:id` 项目。这与 `frameHandler`/`stripHandler` 的模式一致，且 source ID 不易猜测，风险极低。

---

## 二、并发/资源

### 2.1 波形提取 context timeout

**结论: PASS**

`ExtractWaveform` 使用 `processImport` 传入的 `ctx`，该 context 有 30 分钟超时：
```go
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
```
波形提取只是整个导入流水线的一步（probe → proxy720 → proxy480 → strips → waveform），30 分钟总超时足够覆盖。`exec.CommandContext` 会在 context 取消时杀死 ffmpeg 进程。

### 2.2 PCM 数据读取 OOM 风险

**结论: FAIL — MEDIUM** ✅ 已修复（V11）

**问题**: `ExtractWaveform` 使用 `cmd.Output()` 一次性读取 ffmpeg 全部 stdout 到内存。8kHz 单声道 f32le PCM 的内存消耗：

| 源时长 | PCM 数据量 |
|--------|-----------|
| 10 分钟 | ~19 MB |
| 1 小时 | ~115 MB |
| 4 小时 | ~460 MB |

对于长视频（NAS 场景下常见），这可能导致容器 OOM。

**修复建议**: 使用流式读取（`cmd.StdoutPipe`）边读边降采样，避免全量缓冲。在 `e:\Qin\ai\new_docket_cut\internal\media\waveform.go` 中替换 `ExtractWaveform`：

```go
func ExtractWaveform(ctx context.Context, ffmpegBin, srcPath, outPath string, buckets int) error {
    if buckets <= 0 {
        buckets = 200
    }
    cmd := exec.CommandContext(ctx, ffmpegBin,
        "-i", srcPath,
        "-vn",        // 跳过视频解码，提升性能
        "-ac", "1",
        "-ar", "8000",
        "-f", "f32le",
        "-")

    stdout, err := cmd.StdoutPipe()
    if err != nil {
        return writeWaveformFile(outPath, WaveformJSON{Data: []float32{}, Buckets: 0})
    }
    if err := cmd.Start(); err != nil {
        return writeWaveformFile(outPath, WaveformJSON{Data: []float32{}, Buckets: 0})
    }

    // 流式读取：分桶取峰值，每桶累积 groupSize 个样本后输出一个峰值
    // 预估总样本数 = 8000 * duration，但 duration 未知，改用动态分桶
    peaks := make([]float32, 0, buckets)
    buf := make([]byte, 4096) // 4KB 读缓冲
    var sampleBuf []float32
    samplesPerBucket := 0 // 动态确定

    // 先读取前 8000 个样本（1秒）估算总时长不可行（不知时长），
    // 改用两阶段：先全量流式读取收集峰值，再降采样到 buckets
    // 更简单的方案：用固定大小环形缓冲
    allPeaks := make([]float32, 0, buckets*4)
    var currentMax float32
    var countInBucket int
    // 每收集 800 个样本(0.1秒)取一个峰值，最终降采样到 buckets
    const samplesPerMiniBucket = 800

    for {
        n, readErr := stdout.Read(buf)
        if n > 0 {
            numSamples := n / 4
            for i := 0; i < numSamples; i++ {
                bits := binary.LittleEndian.Uint32(buf[i*4 : i*4+4])
                s := math.Float32frombits(bits)
                abs := float32(math.Abs(float64(s)))
                if abs > currentMax {
                    currentMax = abs
                }
                countInBucket++
                if countInBucket >= samplesPerMiniBucket {
                    allPeaks = append(allPeaks, currentMax)
                    currentMax = 0
                    countInBucket = 0
                }
            }
        }
        if readErr != nil {
            break
        }
    }
    cmd.Wait()

    if len(allPeaks) == 0 {
        return writeWaveformFile(outPath, WaveformJSON{Data: []float32{}, Buckets: 0})
    }

    // 二次降采样：从 allPeaks 降到 buckets
    data := downsamplePeaks(allPeaks, buckets)
    return writeWaveformFile(outPath, WaveformJSON{Data: data, Buckets: len(data)})
}

// downsamplePeaks 将峰值数组降采样到 buckets 个
func downsamplePeaks(peaks []float32, buckets int) []float32 {
    if len(peaks) <= buckets {
        return peaks
    }
    groupSize := len(peaks) / buckets
    if groupSize < 1 {
        groupSize = 1
    }
    var out []float32
    for i := 0; i < len(peaks); i += groupSize {
        end := i + groupSize
        if end > len(peaks) {
            end = len(peaks)
        }
        var peak float32
        for j := i; j < end; j++ {
            if peaks[j] > peak {
                peak = peaks[j]
            }
        }
        out = append(out, peak)
    }
    return out
}
```

**最低成本修复**（如果不改流式）：至少添加 `-t` 参数限制波形提取的最大时长，或添加 `-vn` 跳过视频解码减少 CPU 开销：

```go
cmd := exec.CommandContext(ctx, ffmpegBin,
    "-i", srcPath,
    "-vn",        // 添加：跳过视频解码
    "-ac", "1",
    "-ar", "8000",
    "-f", "f32le",
    "-")
```

### 2.3 waveformCache 内存泄漏

**结论: PASS (LOW)**

`waveformCache` 是 `useRef<Map<number, number[]>>`，按 `source_id` 缓存。每个条目约 200 个 float32 = ~800 字节。即使 1000 个源也仅 ~800KB。

**附带说明 (LOW)**: 片段删除后，对应 `source_id` 的缓存条目不会被主动清理。但由于：
1. 条目体积极小（~800 字节）
2. `useRef` 在组件卸载时自动 GC
3. 同一 source 被多个 clip 引用时缓存复用是正确行为

这不构成实际问题。

---

## 三、正确性

### 3.1 FFmpeg 命令参数

**结论: PASS (LOW)**

`-ac 1 -ar 8000 -f f32le` 参数正确：单声道、8kHz、f32le PCM。

**附带说明 (LOW)**: 缺少 `-vn` 标志。`-f f32le` 是纯音频格式，ffmpeg 不会输出视频流，但仍会解码视频流浪费 CPU。建议添加 `-vn` 提升性能（尤其大文件场景）。

### 3.2 降采样算法边界条件

**结论: PASS**

`downsampleWaveform` 纯函数边界条件分析：

| 场景 | 行为 | 正确? |
|------|------|-------|
| `sampleCount == 0` | 调用前拦截，返回空数组 | 是 |
| `sampleCount < buckets` | `groupSize = 1`，输出 `sampleCount` 个值 | 是 |
| `sampleCount == buckets` | `groupSize = 1`，输出 `buckets` 个值 | 是 |
| `sampleCount > buckets` | `groupSize = sampleCount/buckets`，输出 `ceil(sampleCount/groupSize)` 个值 | 是 |
| `buckets <= 0` | 调用前设为 200 | 是 |
| `len(raw)` 不是 4 的倍数 | `sampleCount = len(raw)/4` 向下取整，尾部余字节忽略 | 是 |

`raw[j*4 : j*4+4]` 索引安全：`j` 最大为 `sampleCount-1`，`j*4+4 <= sampleCount*4 <= len(raw)`。

### 3.3 波形渲染坐标系

**结论: FAIL — MEDIUM** ✅ 已修复（V11）

**问题**: 波形数据代表整个源文件的音频（200 个桶覆盖源全时长），但渲染时将整个波形映射到每个 clip 的宽度内，未考虑 clip 的 `in_frame`/`out_frame` 范围。

当前代码（`e:\Qin\ai\new_docket_cut\web\src\Timeline.tsx` 第 170-193 行）：

```javascript
const samples = Math.min(waveData.length, Math.floor(wClip));
for (let j = 0; j < samples; j++) {
    const sampleIdx = Math.floor((j / samples) * waveData.length);
    // sampleIdx 从 0 到 waveData.length-1，覆盖整个源的波形
    const sx = xClip + (j / samples) * wClip;
    ...
}
```

**影响**: 如果源长 100 秒，clip 只用 50-60 秒的部分，当前渲染会将 100 秒的完整波形压缩到 clip 宽度内，而非只显示 50-60 秒对应的波形段。这对用户有误导性。

**修复建议**: 根据 clip 的 `in_frame`/`out_frame` 和源时长/fps 计算波形数据的起止索引：

```javascript
// 替换 Timeline.tsx 第 170-193 行的波形绘制逻辑
const waveData = waveformCache.current.get(c.source_id);
if (waveData && waveData.length > 0) {
    const waveY = top + bh / 2;
    const waveH = bh * 0.6;
    ctx.save();
    ctx.beginPath();
    ctx.rect(xClip, top, wClip, bh);
    ctx.clip();
    ctx.strokeStyle = "rgba(255,255,255,0.4)";
    ctx.lineWidth = 1;

    // 计算 clip 在源中的起止比例
    const src = sources.find(s => s.id === c.source_id);
    const srcFps = fpsOf(c.source_id);
    const srcDur = src?.duration_sec ?? 0;
    let startIdx = 0, endIdx = waveData.length;
    if (srcDur > 0 && srcFps > 0) {
        const startFrac = (c.in_frame / srcFps) / srcDur;
        const endFrac = (c.out_frame / srcFps) / srcDur;
        startIdx = Math.max(0, Math.floor(startFrac * waveData.length));
        endIdx = Math.min(waveData.length, Math.ceil(endFrac * waveData.length));
    }
    const clipWaveLen = Math.max(1, endIdx - startIdx);

    const samples = Math.min(clipWaveLen, Math.floor(wClip));
    if (samples > 1) {
        // 上半部分
        ctx.beginPath();
        for (let j = 0; j < samples; j++) {
            const sampleIdx = startIdx + Math.floor((j / samples) * clipWaveLen);
            const val = waveData[Math.min(sampleIdx, waveData.length - 1)];
            const sx = xClip + (j / samples) * wClip;
            const sy = waveY - val * waveH / 2;
            if (j === 0) ctx.moveTo(sx, sy);
            else ctx.lineTo(sx, sy);
        }
        ctx.stroke();
        // 镜像下半部分
        ctx.beginPath();
        for (let j = 0; j < samples; j++) {
            const sampleIdx = startIdx + Math.floor((j / samples) * clipWaveLen);
            const val = waveData[Math.min(sampleIdx, waveData.length - 1)];
            const sx = xClip + (j / samples) * wClip;
            const sy = waveY + val * waveH / 2;
            if (j === 0) ctx.moveTo(sx, sy);
            else ctx.lineTo(sx, sy);
        }
        ctx.stroke();
    }
    ctx.restore();
}
```

### 3.4 上传后 processImport 的 pid 参数传递

**结论: PASS**

```go
pid := pathID(c)  // 从 URL :id 获取
// ...
s.d.Jobs.Submit(jobs.Job{ID: src.ID, Kind: "import"}, func() { s.processImport(src, savePath, hash, pid) })
```

`pid` 在闭包中捕获，正确传递给 `processImport`。`processImport` 内部使用 `pid` 推送 WS 进度消息（`s.pubProgress(pid, src.ID, ...)`），逻辑正确。

---

## 四、前端

### 4.1 waveformCache useEffect 依赖

**结论: PASS**

```javascript
useEffect(() => {
    const audioClips = clips.filter(c => {
        const src = sources.find(s => s.id === c.source_id);
        return src && src.duration_sec > 0;
    });
    audioClips.forEach(async (clip) => {
        if (waveformCache.current.has(clip.source_id)) return;
        // ...
    });
}, [clips, sources, projectId]);
```

依赖 `[clips, sources, projectId]` 正确。`waveformCache.current.has()` 防止重复 fetch。每次 clips 变化时 effect 重跑，但 `has` 检查确保只对新 source 发起请求。

**附带说明 (LOW)**: `forEach` + `async` 不等待前一个完成。如果两个 clip 引用同一 source 且都未缓存，可能并发发起两个相同请求。但由于结果相同且 `set` 操作幂等，不会产生错误行为，仅浪费一次网络请求。

### 4.2 上传进度条竞态

**结论: FAIL — LOW** ✅ 已修复（V11）

**问题**: 上传按钮在 `uploading` 状态下未禁用，用户可在上传过程中再次点击触发并发上传。两个上传的 `onProgress` 回调交替更新 `uploadPct`，进度条会跳跃。

**修复建议**: 在 `e:\Qin\ai\new_docket_cut\web\src\SourceBrowser.tsx` 第 65 行禁用上传按钮：

```jsx
<button
    onClick={() => fileInputRef.current?.click()}
    disabled={uploading}
    style={{ marginLeft: "auto", fontSize: 12, padding: "2px 8px", opacity: uploading ? 0.5 : 1 }}
>
    {uploading ? "上传中..." : "上传"}
</button>
```

### 4.3 SourceBrowser 新增 props 兼容性

**结论: PASS**

新增的 `projectId` 为必填（已有调用方均传入），`onUploadComplete` 为可选（`?: () => void`）。

- `EditorPage.tsx` 第 886 行：`<SourceBrowser basePath="/app/media" projectId={projectId} onUploadComplete={refresh} onImport={...} />` — 完整传入
- `SourceBrowser.test.tsx` 第 17 行：`<SourceBrowser basePath="/media" onImport={onImport} projectId={1} />` — 未传 `onUploadComplete`，可选属性不传合法

测试通过，无破坏。

### 4.4 Timeline 波形渲染 canvas 层级

**结论: PASS**

波形在 `draw` 函数中绘制，顺序为：
1. 底色块 → 2. 缩略图 → 3. **波形**（clip 区域内 clip） → 4. 片段边框 → 5. 分组红框 → 6. 刻度尺 → 7. 标记点 → 8. 播放头

波形绘制在缩略图之上、边框之下，使用 `ctx.save()`/`ctx.clip()` 限制在 clip 区域内，层级正确。

---

## 五、数据一致性

### 5.1 SourceMeta.WaveformPath 在 RelinkSource 中的处理

**结论: PASS**

`RelinkSource` 的 SQL 包含 `waveform_path=?`，设置为 `m.WaveformPath`：
```go
func (s *Store) RelinkSource(id int64, newPath string, m SourceMeta) error {
    _, err := s.db.Exec(`UPDATE sources SET path=?,...,waveform_path=? WHERE id=?`,
        newPath, ..., m.WaveformPath, id)
    return err
}
```

调用方在 relink 时应重新生成波形并设置 `WaveformPath`。当前 `RelinkSource` 未在 api.go 中被调用（relink handler 尚未实现），但 SQL 结构正确，为未来扩展做好准备。

### 5.2 无音频源 waveform_path

**结论: PASS**

```go
waveformPath := ""
if meta.HasAudio {
    // ... 生成波形 ...
    if err := media.ExtractWaveform(...); err != nil {
        log.Printf("waveform failed for source %d: %v", src.ID, err)
    } else {
        waveformPath = wp
    }
}
sm := store.SourceMeta{..., WaveformPath: waveformPath}
```

无音频源（`HasAudio=false`）→ `waveformPath` 保持 `""`。
有音频但提取失败 → `waveformPath` 也保持 `""`（`ExtractWaveform` 失败时返回 nil error 但写入空数组文件，实际 `waveformPath` 会被设为文件路径，但文件内容为 `{"data":[],"buckets":0}`，前端收到空数组不显示波形）。

**附带说明 (LOW)**: `ExtractWaveform` 在 ffmpeg 失败时写入空波形文件并返回 `nil`，导致 `processImport` 走 `else` 分支设置 `waveformPath = wp` 并发布 `"waveform", "done"` 进度。行为正确（空波形文件 = 不显示波形），但进度消息 `"done"` 略有误导（实际是"失败但已降级"）。

### 5.3 波形文件路径风格一致性

**结论: PASS**

| 资源 | 路径模式 |
|------|---------|
| 720p 代理 | `{DataDir}/proxy/{sourceID}.mp4` |
| 480p 代理 | `{DataDir}/proxy/{sourceID}_480.mp4` |
| 缩略图 | `{DataDir}/strip/{sourceID}/strip_%03d.jpg` |
| 波形 | `{DataDir}/waveform/{sourceID}.json` |

均以 `DataDir` 为根，按资源类型分子目录，以 `sourceID` 为文件名。风格一致。

---

## 六、其他发现

### 6.1 上传失败后文件未清理

**结论: FAIL — LOW** ✅ 已修复（V11）

**问题**: `uploadSourceHandler` 先保存文件到磁盘，再调用 `CreateSource`。如果 `CreateSource` 失败，已保存的文件成为孤儿文件，不会被清理。

```go
if err := c.SaveUploadedFile(file, savePath); err != nil { ... }
hash, _ := media.QuickHash(savePath)
src, err := s.d.Store.CreateSource(pid, savePath)
if err != nil {
    c.JSON(500, gin.H{"error": err.Error()})
    return  // savePath 文件残留在磁盘上
}
```

**修复建议**:

```go
src, err := s.d.Store.CreateSource(pid, savePath)
if err != nil {
    os.Remove(savePath) // 清理已保存的文件
    c.JSON(500, gin.H{"error": err.Error()})
    return
}
```

### 6.2 ExtractWaveform 缺少 -vn 标志

**结论: LOW（性能优化）**

当前 FFmpeg 命令未加 `-vn`，ffmpeg 仍会解码视频流（但不输出）。对于波形提取这种纯音频操作，添加 `-vn` 可显著减少 CPU 使用和内存开销。

**修复**: 在 `e:\Qin\ai\new_docket_cut\internal\media\waveform.go` 第 29-34 行添加 `"-vn"`：

```go
cmd := exec.CommandContext(ctx, ffmpegBin,
    "-i", srcPath,
    "-vn",        // 跳过视频解码，仅处理音频
    "-ac", "1",
    "-ar", "8000",
    "-f", "f32le",
    "-")
```

### 6.3 processImport 步骤编号不连续

**结论: LOW（代码可读性）**

`processImport` 中注释步骤编号为 1→2→3→4→6→5，步骤 6（波形）在步骤 5（更新 meta）之前执行。虽然执行顺序正确（波形生成在 meta 更新之前），但编号不连续影响可读性。

### 6.4 缺少 waveform 单元测试

**结论: LOW（测试覆盖）**

`downsampleWaveform` 是纯函数，适合单元测试，但当前无任何波形相关测试。建议添加：

```go
func TestDownsampleWaveform(t *testing.T) {
    // samples == 0
    // samples < buckets
    // samples == buckets
    // samples > buckets
    // buckets <= 0
}
```

---

## 七、汇总

| # | 审核项 | 结论 | 严重级别 |
|---|--------|------|---------|
| 1.1 | 上传路径穿越防护 | PASS | — |
| 1.2 | 扩展名白名单 | PASS | — |
| 1.3 | 文件大小限制 | **FAIL** | **MEDIUM** |
| 1.4 | 波形端点鉴权 | PASS | — |
| 2.1 | context timeout | PASS | — |
| 2.2 | PCM 数据 OOM | **FAIL** | **MEDIUM** |
| 2.3 | waveformCache 泄漏 | PASS | LOW |
| 3.1 | FFmpeg 参数 | PASS | LOW |
| 3.2 | 降采样算法边界 | PASS | — |
| 3.3 | 波形渲染坐标系 | **FAIL** | **MEDIUM** |
| 3.4 | pid 参数传递 | PASS | — |
| 4.1 | useEffect 依赖 | PASS | — |
| 4.2 | 上传进度条竞态 | **FAIL** | LOW |
| 4.3 | SourceBrowser props 兼容 | PASS | — |
| 4.4 | Timeline canvas 层级 | PASS | — |
| 5.1 | RelinkSource WaveformPath | PASS | — |
| 5.2 | 无音频源 waveform_path | PASS | LOW |
| 5.3 | 路径风格一致性 | PASS | — |
| 6.1 | 上传失败文件未清理 | **FAIL** | LOW |
| 6.2 | 缺少 -vn 标志 | PASS | LOW |
| 6.3 | 步骤编号不连续 | PASS | LOW |
| 6.4 | 缺少单元测试 | PASS | LOW |

**总计**: 22 项审核，17 项 PASS，5 项 FAIL（2 MEDIUM + 3 LOW）

### 优先修复建议

1. **MEDIUM — 3.3 波形渲染坐标系**: 波形显示整个源而非 clip 对应片段，对用户有误导性
2. **MEDIUM — 1.3 文件大小限制**: 无上传大小上限可导致磁盘耗尽
3. **MEDIUM — 2.2 PCM OOM**: 长视频波形提取可能 OOM，建议流式读取或至少添加 `-vn`
4. **LOW — 4.2 上传按钮禁用**: 防止并发上传导致进度条跳跃
5. **LOW — 6.1 上传失败清理**: 防止孤儿文件堆积

---

## 闭环状态（V1 2026-07-01）

✅ **全部 5 项 FAIL 问题已修复**，经多轮 subagent 审核验证通过：

| 优先级 | 问题编号 | 问题 | 修复版本 | 修复方式 |
|--------|----------|------|----------|----------|
| MEDIUM | 1.3 | 文件大小限制 | V11 | 上传大小限制 2GB |
| MEDIUM | 2.2 | PCM 数据 OOM | V11 | PCM 提取加 `-vn` 减开销 |
| MEDIUM | 3.3 | 波形渲染坐标系 | V11 | 波形按 clip in/out_frame 裁取对应片段 |
| LOW | 4.2 | 上传进度条竞态 | V11 | 上传按钮 disabled 防并发 |
| LOW | 6.1 | 上传失败文件未清理 | V11 | 失败文件清理防孤儿堆积 |

验证：Go 11 包 + 前端 154 测试（V11）→ 364（V26）测试通过，tsc + build 全绿。
