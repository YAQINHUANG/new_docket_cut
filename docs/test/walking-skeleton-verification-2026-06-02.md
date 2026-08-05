# 走路骨架端到端验证报告

**日期:** 2026-06-02
**环境:** Windows 11 (Docker Desktop), Go 1.26.3, Node v24.13.1, React 18, FFmpeg 8.1.1
**分支:** main
**对应计划:** `docs/superpowers/plans/2026-06-02-walking-skeleton.md`
**对应需求:** `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V6

修订历史:

- V1 (2026-06-02): 初始验证记录。
- V2 (2026-06-02): 补充 Docker + Playwright 浏览器仿真验证（手机竖屏 390×800）；编码器改为可配置（media.VideoCodec）；新增 docker-compose.local.yml 去掉 Windows 不可用的 /dev/dri。

---

## 验证结果

| # | 检查点 | 结果 |
|---|--------|------|
| 1 | `go build ./...` 编译通过 | ✅ |
| 2 | 后端单元测试 (6 包, -short) | ✅ 全部 PASS |
| 3 | 前端单元测试 (4 文件, 5 用例) | ✅ 全部 PASS |
| 4 | 前端构建 (`npm run build`) | ✅ web/dist 产出 |
| 5 | `POST /api/login` (admin/admin) | ✅ 200 + Cookie |
| 6 | `POST /api/projects` 创建项目 | ✅ 201 |
| 7 | `POST /api/projects/1/sources/import` 导入 | ✅ 202 accepted |
| 8 | 代理生成 (poll → ready) | ✅ proxy 文件 242KB |
| 9 | `POST /api/projects/1/clips` 追加片段 | ✅ 201 |
| 10 | `POST /api/projects/1/export` 导出 | ✅ 202 running |
| 11 | 导出完成 (poll → done) | ✅ 导出文件 673KB |
| 12 | Docker 镜像构建 | ✅ 含 ffmpeg + intel QSV 驱动 |
| 13 | Docker 容器启动（本地 override） | ✅ 无 /dev/dri 时 libx264 软件编码 |
| 14 | Playwright 浏览器 E2E（手机竖屏 390×800） | ✅ 10/10 全绿：登录→项目→导入(代理)→片段→导出→截图 |
| 15 | 导出文件 ffprobe 验证 | ✅ h264 1280×720 150帧(5s@30fps) |

## 全链路覆盖

```text
登录 → 建项目 → 导入素材(代理就绪) → 加时间线 → 导出成片 ✅
```

## 已知问题

- `config.yaml` 中的 `password_hash` 需用 `go run ./cmd/hashpw <password>` 生成当前密码的 bcrypt 哈希
- Docker 容器 `/dev/dri` 在 Windows 不可用，已用 `docker-compose.local.yml` override 移除 + 配置 `vcodec: libx264` 软件编码
- NAS 部署时还原 `devices: ["/dev/dri:/dev/dri"]` + 置空 `vcodec`（默认 h264_qsv 硬编）
- 导入路径使用容器内绝对路径（如 `/app/media/sample.mp4`）
