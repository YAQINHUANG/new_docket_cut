# 切片 5（导出：从源 + 变换 + 音频 + 参数 + 重试）验证记录

**修订历史:**
- V1 (2026-06-03): 初始版本。记录切片 5 六个任务的实现与验证结果，含 ExportArgsV2 无限黑底源导致内存撑爆的 bug 修复。

---

## 1. 范围

把走路骨架的「从代理、仅视频」导出升级为成片导出：从**源**按帧裁剪、应用每片段变换（缩放/旋转/平移/镜像/Contain/Cover）与输出比例、拼接**原音**（缺音轨静音占位）、参数可配（分辨率/帧率/码率/编码）、失败自动重试（3 次指数退避）+ 手动 + 降参重试、已导出项目管理（列表/播放/删除/全删二次确认）。

## 2. 实现概要

| 模块 | 文件 | 说明 |
|---|---|---|
| 导出滤镜 | `internal/media/export.go` | `ExportArgsV2` 构造 `filter_complex`：从源 trim→setpts→fps→flip→scale(fit×scale)→rotate/transpose→overlay 到限定时长黑底；音频 atrim 或 anullsrc 占位；concat av |
| 重试策略 | `internal/media/retry.go` | `Backoff`(2^n s) + `RunWithRetry`(sleep 注入) |
| 探测 | `internal/media/probe.go` | `Meta.HasAudio`：探测是否含音频流 |
| 已导出记录 | `internal/store/store.go` | `exports` 表 + `CreateExport/ListExports/GetExport/UpdateExport/DeleteExport/DeleteAllExports` |
| API | `internal/api/api.go` | 改造 `export`：参数解析、`outputDims`(比例×短边→宽高)、`RunWithRetry`、WS 进度、记录持久化；`GET /projects/:id/exports`、`DELETE /exports/:eid`、`DELETE /projects/:id/exports` |
| 前端 | `web/src/ExportPage.tsx`、`ExportedList.tsx`、`api.ts` | 参数表单 + 轮询进度 + 结果/重试/降参；已导出管理(二次确认全删) |

## 3. 关键 bug 修复：无限黑底源撑爆内存

**现象：** 跑真实 ffmpeg 导出时机器内存被挤爆，旧后台测试观测到 `frame=6 speed=0.000936x elapsed=0:02:22`（爬行 541s 后报错）。

**根因：** `filter_complex` 中每段黑底用 `color=c=black:s=WxH:r=fps[bgN]`——lavfi `color` 是**无限时长**源；`overlay` 输出时长跟随第一个输入(bg)，bg 永不 EOF → `[vN]` 流永不结束 → `concat` 无限缓冲帧 → 内存爆。（音频侧 `anullsrc` 因有 `atrim` 限时长未受影响。）

**修复：**
- 黑底加时长：`color=c=black:s=WxH:r=fps:d=<段时长>[bgN]`
- overlay 加 `:shortest=1` 双保险，以较短输入结束。

**防御：** 集成测试用 `context.WithTimeout(60s)` 硬性约束 ffmpeg 子进程时限，异常也不会拖垮机器。

## 4. 测试结果

### 4.1 单元测试（`go test ./...`，含 2s 真实 ffmpeg 集成）
- `internal/media`：`TestExportArgsV2Structure`（滤镜结构）、`TestBackoff`/`TestRunWithRetry*`（重试）、`TestExportArgsV2RealFFmpeg`（真实 ffmpeg，**2.00s 通过**）
- `internal/store`：`TestExportsRecordCRUD`（已导出记录 CRUD）
- `internal/api`：`TestOutputDims`（比例→宽高）、`TestExportsManagement`（列表/删除/全删端点）
- 全部 8 个内部包 **PASS**

### 4.2 前端（`npm test`）
- `ExportPage.test.tsx`：参数控件渲染、按所选参数调 `startExportV2`、无片段禁用、失败显示重试/降参
- `ExportedList.test.tsx`：列出记录、删除调 `deleteExport`、全删二次确认
- 15 文件 **78 用例 PASS**；`tsc -b` 与 `vite build` **通过**

### 4.3 真实 ffmpeg 集成（本机 ffmpeg 8.1.1）
- 合成两段源（A 320×240 含 sine 音频 / B 240×320 无音频），`ExportArgsV2`(libx264 替 QSV)，输出 640×360
- ffprobe 校验：**1 视频 + 1 音频流**（无音轨段静音占位生效）、**分辨率 640×360**、**时长≈3s**（2s+1s）→ 通过

## 5. 待真机/Docker 验证（不在自动化范围）
- Docker 内 QSV 硬编（h264_qsv/hevc_qsv）实机导出
- 手机浏览器端：多片段（变换/旋转/不同源）导出 1080p H.264 与 4K H.265；进度可见；制造失败看重试/降参；已导出播放/删除
- P-08 导出耗时量级观测
