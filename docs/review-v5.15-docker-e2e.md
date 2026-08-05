# v5.15 Docker 本机全量验证

**日期:** 2026-07-20（复验刷新）  
**环境:** Windows 10，Docker Desktop，`docker compose -f docker-compose.yml -f docker-compose.local.yml`  
**入口:** <http://localhost:8080（admin/admin）>

---

## 1. 基础设施

| 项 | 结果 |
|----|------|
| 容器 | `new_docket_cut-app-1` Up，端口 `8080:8080` |
| GET `/health` | `{"ok":true}` |
| POST `/api/login` | 200，`username: admin` |
| GET `/api/projects` | 200，34 个项目 |
| GET `/api/projects/58/export`（初始） | 200，`status: idle` |
| POST `/api/exports/999999999/cancel` | **404**（不存在 eid） |
| POST `/api/exports/1/cancel`（无 cookie） | **401** |

---

## 2. 导出取消端到端（本轮复验）

| 步骤 | 结果 |
|------|------|
| 选有 clips 项目 `id=58` | clips=1 |
| POST `/api/projects/58/export` | 202/200，`export_id=32`，`status=running` |
| POST `/api/exports/32/cancel` | `{"ok":true,"status":"cancelled","export_id":32}` |
| GET `/api/projects/58/export` | `status=cancelled`，`error_code=cancelled` |
| GET `/api/storage` | 含 `disk_free_low` / `disk_free_percent` 字段 |

---

## 3. 自动化测试

| 命令 | 结果 |
|------|------|
| `go test ./... -short -count=1` | **PASS**（13 包 ok） |
| `cd web && npx vitest run` | **761/761 PASS**（36 文件） |
| `cd web && npx tsc --noEmit` | **PASS** |
| `cd web && npm run build` | **PASS** |

### 本轮测试加固（flake）

全量 vitest 负载下偶发失败 2 例，根因均为 **disabled 按钮点击不触发 onClick**：

1. `StoragePanel.test.tsx` v5.13-7：`loading` 期间 transfer-button disabled → 等 `not.toBeDisabled()` 再点  
2. `EditorPage.test.tsx` O-08 跨项目粘贴：`!cutClipboard` 时按钮 disabled → 等启用后再点  

---

## 4. 对抗性复审摘要（本轮）

- **P0/P1：** 无新发现；v5.15.1 已闭合项仍成立（见 `review-v5.15-adversarial.md`）
- **新 P2（登记 v5.16，不阻塞）：**
  - 关机 `jobContext` 取消可能被标成 `error_code=cancelled`（非 `interrupted`）
  - `cancelExportByID` 日志 `auto-cancel` 恒 true，用户/自动取消难区分
- **UI/需求 drift：** 6 Tab vs 文档 4 Tab（v5.7 演进未回写）；导出取消相对 R2 基本对齐；「查看详情」等计划内推迟 v5.16

**结论:** Docker 本机真机 + 全量单测 **通过**，v5.15.1 可关闭验收；下一阶段 **v5.16**。
