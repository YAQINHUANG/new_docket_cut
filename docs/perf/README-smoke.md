# Docker Compose E2E 冒烟测试

## 前置条件

1. Docker Desktop 已安装并运行
2. 项目根目录有 `config.yaml`、`media/` 目录
3. 宿主机 `ffmpeg` 可用（用于生成测试素材）
4. 容器已构建并启动：

   ```bash
   docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build
   ```

## 运行方式

```bash
# 从项目根目录运行
go run docs/perf/smoke-e2e.go -base-url http://localhost:8080

# 自定义媒体目录
go run docs/perf/smoke-e2e.go -base-url http://localhost:8080 -media-dir ./media
```

## 测试覆盖

| # | 步骤 | 验证点 |
|---|------|--------|
| 0 | 健康检查 | GET /health 返回 200 |
| 1 | 登录 | POST /api/login 返回 200 + cookie |
| 2 | 新建项目 | POST /api/projects 返回 201 + id |
| 3 | 生成测试素材 | ffmpeg 生成 test-smoke.mp4 |
| 4 | 导入素材 | POST /sources/import 返回 200/201 |
| 5 | 等待代理就绪 | GET /sources 轮询直到 status=ready |
| 6 | 添加片段 | POST /clips 返回 200 + id |
| 7 | 打开会话 | POST /open 返回 200 |
| 8 | Split | POST /clips/split 返回 200 + 2 个 clip |
| 9 | Transform | PATCH /transform 返回 200 |
| 10 | Undo | POST /undo 返回 200 |
| 11 | Redo | POST /redo 返回 200 |
| 12 | 导出 | POST /export 返回 202 + export_id |
| 13 | 等待导出 | GET /export 轮询直到 status=done |
| 14 | 清理：删除导出 | DELETE /exports/:eid 返回 200 |
| 15 | 清理：删除项目 | DELETE /projects/:id 返回 200 |

## 退出码

- 0 = 全部通过
- 1 = 有失败项
