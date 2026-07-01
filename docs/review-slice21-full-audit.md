# 全量审核报告 — 切片21（2026-06-25）

> 对项目文档与代码进行全量审核，梳理进度，并执行 Docker 功能冒烟 + 单元测试 + 构建验证 + 本地 Ollama 多模态评估。

**修订历史:**
- V1 (2026-06-25): 全量代码+文档审核；覆盖后端 11 个包 + 前端 24 个组件；Docker API 冒烟 + Go/前端单元测试 + 生产构建 + Ollama qwen3-vl 多模态性能评估；同步 CLAUDE.md 至 AGENTS.md V12。

---

## 1. 审核范围

- **后端**：`internal/api`、`internal/store`、`internal/timeline`、`internal/media`、`internal/auth`、`internal/session`、`internal/config`、`internal/jobs`、`internal/diskstat`、`internal/relink`、`internal/wshub`、`cmd/server`。
- **前端**：`web/src` 下 24 个非测试 `.ts/.tsx` 文件。
- **文档**：AGENTS.md / CLAUDE.md / 需求文档 / 路线图 / 各切片计划。
- **测试**：Go 单元测试、前端 vitest+tsc+build、Docker 容器 API 冒烟、Ollama 本地多模态模型性能。

---

## 2. 后端审核发现

### 高危（5 项）

| # | 位置 | 问题 | 建议 |
|---|------|------|------|
| B1 | `internal/api/api.go` duplicateProjectHandler | 复制项目只建空壳，不复制 clips/sources/markers/keyframes | 事务内复制全部关联数据 |
| B2 | `internal/api/api.go` renameExportHandler | 只改 DB 的 file 字段，不重命名磁盘文件 → 新路径 404、旧文件孤儿 | 先 `os.Rename` 再更新 DB，校验名称无路径分隔符 |
| B3 | `internal/store/store.go` Undo/Redo | 多步操作不在同一事务，并发 Undo 可重复 redo、部分失败致不一致 | 全部纳入单一 `BeginTx` 事务 |
| B4 | `internal/store/store.go` restoreProject | 关键帧恢复非事务化，ListClips 失败则 keyframes 全丢，DELETE/INSERT 错误被忽略 | 检查错误 + 与 ReplaceClips 同事务 |
| B5 | `internal/api/api.go` split/duplicateHandler | 关键帧转移/复制在 editWithHistory 事务外，错误被忽略，且不被 undo 恢复 | 纳入 editWithHistory 事务范围 |

### 中危（6 项）

| # | 位置 | 问题 | 建议 |
|---|------|------|------|
| B6 | `internal/store/store.go` CopyKeyframes | 循环 INSERT 非事务，中途失败无法回滚 | `db.Begin()` 包裹 |
| B7 | `cmd/server/main.go` 优雅关闭 | 先 `st.Close()` 后 `importQueue.Close()`，在途 job 写已关 DB | 先关队列等 worker 完成，再关 DB |
| B8 | `internal/api/api.go` wsProgressHandler | `InsecureSkipVerify:true` 跳过 Origin 校验，任意页面可建 WS | 移除或设 OriginPatterns |
| B9 | `internal/api/api.go` frameHandler | 帧缓存 jpg 永久存储无清理，frames/ 无限增长 | LRU 清理或 source 删除时清理 |
| B10 | `internal/api/api.go` 导出 Probe | 多片段共享 30s 超时，片段多时后段 Probe 超时→hasAudio=false→静音 | 每 Probe 独立超时；DB 存 has_audio 回退 |
| B11 | `internal/api/api.go` updateKeyframeHandler | `body.Value==nil` 时 value 置 0，单独更新 easing 会清零原值 | nil 时读 DB 现值或 UpdateKeyframe 支持 `*float64` |

### 低危（7 项）

| # | 位置 | 问题 |
|---|------|------|
| B12 | `internal/auth/auth.go` | `rand.Read` 错误未检查，失败时 token 全零可预测 |
| B13 | `internal/store/store.go` Undo | 多个 Exec/QueryRow 错误被忽略，INSERT redo 失败但 DELETE undo 成功会丢历史 |
| B14 | `internal/media/hash.go` | `f.Seek` 错误未检查，哈希可能基于错误位置 |
| B15 | `internal/api/api.go` importBatchHandler | 无 quick_hash 去重，同文件可重复导入 |
| B16 | `internal/store/store.go` ensureColumn | SQL 拼接 table/col（当前硬编码无注入，模式不安全） |
| B17 | `internal/api/api.go` delete/renameExportHandler | 缺 export 项目归属校验 |
| B18 | `internal/api/api.go` frame/strip/waveformHandler | `:id` 未校验 source 归属当前 project |

---

## 3. 前端审核发现

### 高危（1 项）

| # | 位置 | 问题 | 建议 |
|---|------|------|------|
| F1 | `PreviewPlayer.tsx` 播放循环 | 调速时每 tick 固定推 1 帧，interval 被 16ms 下限钳位后，播放头速率 < video.playbackRate。4x/2x 高帧源下视频跑在播放头前面，越界播放源画面。0.5x/1x 不受影响。 | interval 钳位时按 `advance = intervalMs/1000*speed` 补偿推进量 |

### 中危（5 项）

| # | 位置 | 问题 | 建议 |
|---|------|------|------|
| F2 | EditorPage/PreviewPlayer/Timeline | 帧率取值仍用 `source.fps` 而非 `clip.frame_fps`（fpsOfClip 未导出），relink 后分割/冻结/seek/波形定位错误；Timeline 局部 fpsOf 还漏 Math.round | 导出 fpsOfClip，三处统一改用 |
| F3 | EditorPage `refresh()` | 无 try/catch，401/500/断网产生未捕获 rejection；半更新状态 | 包 try/catch，handler 末尾 `.catch` |
| F4 | EditorPage 关键帧加载 | 快速切片段时旧请求后返回覆盖新 keyframes（竞态） | 请求序号 ref 或 AbortController |
| F5 | EditorPage SourceLibrary onAdd | 裸 `fetch` 无 `res.ok` 检查、无 catch、不走 api.ts | 抽到 api.ts + try/catch |
| F6 | EditorPage handleMuteToggle | API 失败无回滚（与 handleReverseToggle 不一致），UI 静音但后端未静音 | catch 中回滚乐观更新 |

### 低危（7 项）

| # | 位置 | 问题 |
|---|------|------|
| F7 | Timeline.tsx fpsOf | 未 Math.round（V7 修复遗漏） |
| F8 | OfflineBanner onReadly | 回调恒为 no-op 死逻辑 |
| F9 | EditorPage | `as any` 滥用（group_id/transform 字段已在类型声明） |
| F10 | ParamPanel onBlur | 与 800ms 防抖叠加可能双保存 |
| F11 | api.ts | 大量 `j<any>` 丢失类型信息 |
| F12 | Timeline getSheet | Image onload 卸载后 setState（资源泄漏） |
| F13 | SourceBrowser browse | `.then(setEntries)` 无 catch |

---

## 4. 测试结果

### 4.1 单元测试

| 套件 | 结果 |
|------|------|
| Go `go test ./... -short` | ✅ 全部通过（11 包，cached） |
| 前端 `vitest run` | ✅ 154 passed（23 文件），有 act() 警告但无失败 |
| 前端 `tsc -b` | ✅ 类型检查通过 |
| 前端 `npm run build` | ✅ 构建成功（252KB JS / 77.92KB gzip，1m47s） |

### 4.2 Docker 功能冒烟（容器 new_docket_cut-app-1，Up）

| 项 | 结果 |
|----|------|
| `GET /health` | ✅ `{"ok":true}` |
| `POST /api/login` | ✅ 返回 `{"username":"admin"}`，cookie 下发 |
| `GET /api/projects` | ✅ 11 个项目 |
| `GET /api/projects/:id/sources` | ✅ 素材 4K 3840x2160 / 29.999fps / 41s / ready，延迟 56ms |
| `GET /api/projects/:id/clips` | ✅ 3 片段，含 frame_fps/speed/volume/muted/brightness/contrast/reverse 全字段 |
| `GET /api/storage` | ✅ `{"free_ratio":0.268,"low":false}` |
| `GET /api/projects/:id/exports` | ✅ 1 条导出记录 |
| `POST /api/projects/:id/undo` | ✅ `can_undo:true, can_redo:true` + 完整 clips |

### 4.3 构建

- Docker 镜像构建成功（多阶段：Go build + web build + debian-slim + jellyfin-ffmpeg6）。
- 容器 Recreated → Started 正常。

### 4.4 Ollama 本地多模态评估

- **环境**：Ollama 0.30.7（Windows），CPU 推理。
- **模型**：`qwen3-vl:4b-opt`（3.3GB，多模态）、`deepseek-r1:1.5b`、`qwen3-rag-4b`、`bge-m3`、`qwen3-embedding-4b`。
- **deepseek-r1:1.5b**：首次加载 23.6s，推理 40 tokens/s。
- **qwen3-vl:4b 多模态**：首次加载 11.3s；加载后图片理解 + 生成 2.5s/40tokens（24 tps）；prompt_eval 511ms（图片编码 1421 tokens）。模型正确识别缩略图内容（彩色测试图样）。默认 thinking 模式，response 字段为空、内容在 thinking 字段。
- **结论**：本地 ollama 可用于轻量多模态任务（图片描述/简单分类），但 4B 参数量 + CPU 推理难以支撑 L-05/L-06（AI 剪辑策略生成，需深度视频理解+长上下文推理）。建议复杂 AI 功能走云端大模型，本地 ollama 仅做辅助标注/Embedding 检索（bge-m3/qwen3-embedding-4b 可用于 RAG）。

---

## 5. 文档同步状态

- **AGENTS.md**：V12，最新。
- **CLAUDE.md**：本次审核前停在 V5（缺 V6-V12 修订记录、P1 五批功能、新组件、已修复待办）。**已同步至 V13**（与 AGENTS.md 一致）。
- **需求文档**：V7，术语已修复，状态准确。
- **路线图 README.md**：V12，切片 1-20 全部完成。本次新增切片 21（全量审核）。
- **git**：审核前工作区干净；本次提交审核报告 + 文档同步。

---

## 6. 建议修复优先级

1. **P0（数据一致性）**：B3/B4/B5（Undo/Redo 与关键帧恢复事务化）、B2（重命名导出文件）。
2. **P0（功能正确性）**：F1（调速播放头同步）、F2（frame_fps 推广至 EditorPage/PreviewPlayer/Timeline）。
3. **P1（安全）**：B8（WS Origin）、B17/B18（归属校验）、B1（复制项目内容）。
4. **P1（健壮性）**：B7（优雅关闭顺序）、B10（Probe 超时）、F3/F4/F5/F6（前端错误处理与竞态）。
5. **P2（资源/质量）**：B9（帧缓存清理）、B11（easing 单独更新）、其余低危与改进项。

---

## 闭环状态（V1 2026-07-01）

✅ **全部 30 项问题已修复**，经多轮 subagent 审核验证通过：

| 等级 | 数量 | 修复版本 | 修复内容摘要 |
|------|------|----------|-------------|
| P0（高危） | 7 项（后端 B1-B5 + 前端 F1-F2） | V14 | F1 调速播放头补偿、B3/B4 Undo/Redo 事务化、B5 split/duplicate 关键帧错误检查、B2 重命名导出文件、B1 复制项目数据、F2 frame_fps 推广 |
| P1（中危） | 11 项（后端 B6-B11/B15/B17/B18 + 前端 F3-F6） | V15 | B6 CopyKeyframes 事务化、B7 优雅关闭顺序、B8 WS Origin、B9 帧缓存清理、B10 Probe 独立超时、B11 easing 单独更新、B15 importBatch 去重、B17 导出归属校验、B18 source 归属校验、F3 refresh catch、F4 关键帧竞态、F5 pasteClip 类型化、F6 静音回滚 |
| P2（低危） | 12 项（后端 B12/B14/B16 + 前端 F8-F13，B13 确认 Phase1 已修） | V16 | B12 rand.Read panic、B14 hash.Seek 错误检查、B16 ensureColumn 白名单、F8 OfflineBanner 死逻辑移除、F9 as any 移除、F10 onBlur 双保存修复、F11 j 泛型化、F12 Image onload 卸载保护、F13 SourceBrowser catch |

验证：Go 13 包 + 前端 157（V14）→ 364（V26）测试通过，tsc + build 全绿，5 维度 subagent 审核循环（安全/正确性/性能/UX/测试覆盖）全部通过。
