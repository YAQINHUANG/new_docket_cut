# v5.15 Docker 本机全量验证

**日期:** 2026-07-20  
**环境:** Windows 10，Docker Desktop，`docker compose -f docker-compose.yml -f docker-compose.local.yml`  
**入口:** http://localhost:8080（admin/admin）

---

## 1. 基础设施

| 项 | 结果 |
|----|------|
| 容器 | `new_docket_cut-app-1` Up，端口 `8080:8080` |
| GET `/health` | `{"ok":true}` |
| POST `/api/login` | 200，`username: admin` |
| GET `/api/projects` | 200，34 个项目 |
| GET `/api/projects/:id/export` | 200，`status: idle`（示例 project=58） |
| POST `/api/exports/999999999/cancel` | **404**（不存在 eid，符合预期） |

---

## 2. 自动化测试

| 命令 | 结果 |
|------|------|
| `go test ./... -short -count=1` | **PASS**（13 包 ok，api ~38s） |
| `cd web && npx vitest run` | **761/761 PASS**（36 文件） |
| `cd web && npx tsc --noEmit` | **PASS** |
| `cd web && npm run build` | **PASS** |

---

## 3. 说明

- v5.15.1 代码已在 commit `d936ca1`；本轮为 **验收复跑**，无新业务代码变更。
- 浏览器 Tab 目视（6 Tab / 导出取消 UI）见 `docs/review-v5.15-progress-drift.md` 与 `docs/manual-test-guide.md` §11。
- 完整导出→取消→`status=cancelled` 链路已在 v5.15.1 开发轮次 API E2E 验证；本轮 idle + cancel 404 冒烟通过。

**结论:** Docker 本机 + 全量单测 **通过**，可发布 v5.15.1 验收状态。
