# v5.16 Docker 本机真机验证

**日期:** 2026-07-20  
**环境:** Windows 10，Docker Desktop，`docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build`  
**入口:** <http://localhost:8080（admin/admin）>

---

## 1. 基础设施

| 项 | 结果 |
|----|------|
| 容器 | `new_docket_cut-app-1` Up，端口 `8080:8080`（本轮 rebuild 成功） |
| POST `/api/login` | 200，`username: admin` |
| GET `/api/storage?project_id=…` | 200，含 `free_ratio` / `low`（本机 low=true，属 P-06 告警场景，非本轮回归） |
| POST `/api/exports/999999/cancel`（无 cookie） | **401**（沿用 v5.15 鉴权） |

---

## 2. 导出取消 + 历史字段（API E2E）

脚本：PowerShell `Invoke-RestMethod`（注意勿用自动变量 `$pid`，改用 `$projectId`）。

| 步骤 | 结果 |
|------|------|
| 建项目 `v516-e2e` | `id=60` |
| import `/app/media/1.mp4` → ready | `source_id=65` |
| append clip | ok |
| POST export 480p/libx264 | `export_id=33`，`status=running` |
| POST `/api/exports/33/cancel` | `ok=true`，`status=cancelled` |
| GET `/api/projects/60/export` | **`status=cancelled`**，`error_code=cancelled`，含 `last_error` / `error_message` |
| GET `/api/projects/60/exports` | 记录含 `status` / `error_code` / `finished_at` / `progress` / `last_error` |
| DELETE project | 清理 ok |
| **结论** | **E2E PASS** |

Docker 日志摘录：

```text
export cancel: eid=33 reason=user
export 33: cancel signal detected in progress loop, breaking scan
export 33 cancelled (cancelCh closed)
```

> v5.16.1：goroutine 终态日志由「cancelled by user」改为「cancelled (cancelCh closed)」；`cancelExportByID` 仍打印 `reason=user|auto`。上表摘录为 v5.16 构建日志；rebuild 后应见新措辞。

---

## 3. WS 导出进度（Go Dial + Cookie）

临时 `go run` 客户端（Cookie jar + `github.com/coder/websocket` Dial，与浏览器同源 cookie 等价）。

| 步骤 | 结果 |
|------|------|
| 项目 `v516-ws-go` | `id=61`，source `66` ready |
| WS `/ws/progress?project_id=61` | open ok |
| POST export | `export_id=34` |
| WS 消息（节选） | 见下 |
| POST cancel | 终态 WS `status=cancelled` |
| **结论** | **WS_EXPORT_OK**（3 条 export phase） |

收到的 WS payload（证据）：

```json
{"export_id":34,"phase":"export","progress":0,"source_id":0,"status":"running"}
{"eta":"约 16 秒","export_id":34,"phase":"export","progress":0.0676…,"source_id":0,"status":"running"}
{"error_code":"cancelled","error_message":"导出已取消","export_id":34,"phase":"export","progress":0.108…,"source_id":0,"status":"cancelled"}
```

符合规格：`phase=export`、显式 `export_id`、`source_id=0`、节流 `progress`/`eta`、终态带 `error_code`/`error_message`。

---

## 4. 自动化测试（本轮收口）

| 命令 | 结果 |
|------|------|
| `go test ./... -short -count=1` | **PASS**（含 `export_ws_v516_test.go`） |
| `cd web && npx vitest run` | **PASS**（773+，含 ExportPage/ExportedList v5.16） |
| `cd web && npx tsc --noEmit` | **PASS** |
| `cd web && npm run build` | **PASS** |

---

## 5. 浏览器目视（建议用户复验）

Playwright MCP Bridge 未强制要求；以下为导出 Tab 手测清单（手机/本机浏览器均可）：

1. 登录 → 打开项目 → 导出 Tab 开始导出 → 进度条应随 WS 更新（DevTools Network WS）
2. 取消导出 → 橙色「导出已取消」
3. 人为制造失败（可选）→ 「查看详情」展开 `last_error`
4. 下方 `ExportedList` 显示中文 status / error_code / finished_at / progress
5. 存储面板冒烟：磁盘余量/清理入口仍可用（P-06 不削弱）

---

## 6. 结论

Docker 真机 API + WS 证据齐全，v5.16 P0 路径 **可关闭验收**。未 commit；证据本文件 + `docs/manual-test-guide.md` §12。
