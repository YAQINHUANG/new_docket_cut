# 切片 2 验证报告：源导入 + 代理/抽帧流水线

**日期:** 2026-06-02
**环境:** Windows 11 (Docker Desktop), Go 1.26.3, Node v24.13.1, FFmpeg 5.1.9 (容器内 libx264)
**分支:** main
**对应计划:** `docs/superpowers/plans/2026-06-02-slice2-media-pipeline.md`

修订历史:

- V1 (2026-06-02): 初始验证记录。

## 测试结果

| # | 检查点 | 结果 |
|---|--------|------|
| 1 | 后端全量测试 (9 包) | ✅ 全部 PASS |
| 2 | 前端单元测试 (6 文件, 8 用例) | ✅ 全部 PASS |
| 3 | 前端构建 (`npm run build`) | ✅ |
| 4 | Docker 构建 + 启动 | ✅ |
| 5 | Browse API (`/api/browse?path=`) | ✅ 返回目录+视频列表 |
| 6 | 单帧抽取 (`/frame?sec=0`) | ✅ HTTP 200, 25KB jpeg |
| 7 | quick_hash 去重 | ✅ API 中实现 |
| 8 | WS 进度端点 (`/ws/progress`) | ✅ 端点可达+鉴权 |
| 9 | 编码器配置 (`media.VideoCodec`) | ✅ libx264 软件编码 OK |
| 10 | store 迁移 (幂等ALTER TABLE) | ✅ 新列就绪 |
| 11 | 并发导入队列 (jobs.Queue ≤2) | ✅ 测试通过 |
| 12 | WebSocket Hub (per-project pub/sub) | ✅ 测试通过 |

## 新增文件

```text
internal/media/probe.go + probe_test.go        # ffprobe 元数据探测
internal/media/hash.go + hash_test.go           # quick_hash 指纹
internal/jobs/queue.go + queue_test.go          # 并发任务队列
internal/wshub/hub.go + hub_test.go             # WebSocket 进度 Hub
web/src/SourceBrowser.tsx + .test.tsx           # 源浏览器
web/src/SourceLibrary.tsx + .test.tsx           # 素材库+导入队列
```

## 修改文件

```text
internal/media/ffmpeg.go        — ProxyVariantArgs/StripArgs/FrameArgs
internal/store/store.go         — Source 字段扩展 + 幂等迁移 + FindSourceByHash
internal/api/api.go             — browse/frame/strip/wsProgress + 去重导入流水线
cmd/server/main.go              — 注入 jobs.Queue + wshub.Hub; 注册 /ws/ 路由
web/src/api.ts / .test.ts       — browse/sourceFrameURL/connectProgress
web/src/EditorPage.tsx / .test  — 集成 SourceBrowser + SourceLibrary
web/src/SourceBrowser.tsx       — 类型导入修复
```

## 已修复问题

- WS 端点 `ws/progress` 须通过 mux `Handle("ws/", h)` 注册

## 已知问题

- 帧图缓存 `data/frames/` 按需生成，无清理策略（后续切片处理）
- 条带缩略图仅在 720p 代理就绪后才生成
