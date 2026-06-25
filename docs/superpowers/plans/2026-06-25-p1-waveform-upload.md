# 切片 19：P1 第四批 — 音频波形显示 + 手机本地上传

**对应需求:** `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V7
**覆盖需求:** L-04 音频波形显示 / L-12 手机本地上传
**前置条件:** 切片 1-18 全部完成

## 目标

1. **L-04 音频波形显示**：时间线上为有音频的片段绘制波形，便于按节奏/静音点卡点
2. **L-12 手机本地上传**：从手机浏览器选本地视频上传到 NAS 媒体目录再导入

## 任务分解

### Task 1：后端 — 音频波形提取 + 上传端点

**L-04 音频波形：**
- `internal/media/waveform.go`：新增 `WaveformArgs(srcPath, outPath string, samples int) []string` — 用 FFmpeg `astats` + `abits` 提取降采样振幅数组
  - 方案：`ffmpeg -i <src> -ac 1 -ar 8000 -filter:a astats=metadata=1:reset=1 -f null -` 解析 stderr 获取每帧 RMS
  - 或更简单：`ffmpeg -i <src> -ac 1 -ar 8000 -f f32le -` 输出原始 PCM，Go 端降采样取峰值
  - 选择后者（更可靠）：输出 f32le PCM → Go 读取 → 按 N 个样本一组取 max(abs) → 输出 `[]float32`（0-1 归一化）
- `internal/store/store.go`：sources 表增 `waveform_path` 列（ensureColumn 迁移）
- `internal/api/api.go`：
  - `processImport` 中生成波形文件（`data/waveform/<sid>.f32` 或 JSON）
  - 新增 `GET /api/projects/:id/sources/:sid/waveform` 返回 `[]float32` JSON

**L-12 手机上传：**
- `internal/api/api.go`：新增 `POST /api/projects/:id/sources/upload` — multipart/form-data 接收文件
  - 保存到 `media/uploads/<filename>`（防路径穿越，用 `filepath.Base`）
  - 调用现有 `processImport` 走完整导入流水线（probe → proxy → strips → waveform）
  - 返回 Source 对象
- 限制：单文件最大 2GB（可配置），仅接受视频扩展名

### Task 2：前端 — 音频波形 Canvas 渲染

- `web/src/Timeline.tsx`：
  - 新增 `waveformCache: Map<number, Float32Array>` 缓存波形数据
  - `useEffect` 在 clips 变化时异步加载有音频片段的波形
  - `drawWaveform(ctx, clip, x, w, h, data)` — 在片段色块内绘制半透明波形
  - 波形颜色：浅色半透明（不遮挡片段边框和文字）
- `web/src/api.ts`：新增 `getWaveform(pid, sid) => Promise<Float32Array>`

### Task 3：前端 — 手机上传 UI

- `web/src/SourceBrowser.tsx`：
  - 新增「上传」按钮（📁 图标），触发 `<input type="file" accept="video/*" capture>`
  - 上传中显示进度条（XMLHttpRequest upload.onprogress）
  - 上传完成后自动刷新素材列表
- `web/src/api.ts`：新增 `uploadSource(pid, file, onProgress) => Promise<Source>`
  - 用 FormData + XMLHttpRequest（fetch 不支持上传进度）

### Task 4：测试 + 构建

- `go test ./... -short`
- `cd web && npx vitest run && npx tsc -b && npm run build`
- 新增测试：
  - `store_test.go`：waveform_path 列迁移
  - `api_test.go`：waveform 端点返回数组
  - `Timeline.test.tsx`：波形渲染（mock fetch）
  - `SourceBrowser.test.tsx`：上传按钮存在

## 技术决策

### 波形提取方案

选择 **PCM f32le + Go 降采样** 方案：
- `ffmpeg -i <src> -ac 1 -ar 8000 -f f32le -` 输出单声道 8kHz 32 位浮点 PCM
- Go 端读取全部 PCM 数据，按 `totalSamples / targetBuckets` 分组取 `max(abs(sample))`
- 目标桶数：200（足够绘制波形，数据量小 ~800B JSON）
- 缓存为 JSON 文件 `data/waveform/<sid>.json`，避免每次请求重新提取

### 上传安全

- `filepath.Base(filename)` 防路径穿越
- 扩展名白名单：`.mp4 .mov .mkv .avi .webm .m4v .3gp`
- 文件大小限制：2GB（可配置）
- 上传完成后走 `processImport`，与 NAS 导入完全一致

## 验证方式

- 真机：手机浏览器上传一段视频 → 自动导入 → 时间线显示波形
- 后端日志：`docker logs -f new_docket_cut-app-1` 查看波形提取/上传日志
- API 冒烟：`GET /api/projects/1/sources/1/waveform` 返回 `{"data": [0.1, 0.3, ...]}`
