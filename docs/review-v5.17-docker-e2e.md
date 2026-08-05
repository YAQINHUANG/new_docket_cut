# v5.17 Docker 本机真机验证（基线冒烟，无 resume 业务代码）

**日期:** 2026-07-20  
**基线:** v5.16.1（`68cc771`）  
**环境:** Windows，Docker Desktop，`docker compose -f docker-compose.yml -f docker-compose.local.yml`  
**入口:** <http://localhost:8080（admin/admin）> \
**说明:** 本轮为 resume **预研**；未实现断点续编。本文件证明 v5.16 导出取消/历史/存储基线未回归。

---

## 1. 基础设施

| 项 | 结果 |
|----|------|
| `docker compose … ps` | `new_docket_cut-app-1` Up，`8080:8080` |
| POST `/api/login` | 200，`username: admin` |
| POST `/api/exports/999999/cancel` | **404**（鉴权后资源不存在） |
| GET `/api/storage?project_id=…` | 200，含 `free_ratio` / `low`（本机 `low=true`，P-06 告警场景，非本轮回归） |

---

## 2. 导出取消 + 历史字段（API E2E）

| 步骤 | 结果 |
|------|------|
| 建项目 `v517-e2e-*` | `id=63` |
| import `/app/media/1.mp4` → ready | `source_id=68`（约 20–40s） |
| append clip | ok |
| POST export 480p/libx264 | `export_id=35`，`status=running` |
| POST `/api/exports/35/cancel` | `ok=true`，`status=cancelled` |
| GET `/api/projects/63/export` | **`status=cancelled`**，`error_code=cancelled`，含 `last_error` / `error_message` |
| GET `/api/projects/63/exports` | 记录含 `status` / `error_code` / `finished_at` / `progress`（progress≈0.017） |
| GET `/api/storage` | `free_ratio` / `low` 存在 |
| DELETE project | 清理 ok |
| **结论** | **E2E_PASS**（对齐 v5.16 路径；无 resume 端点） |

---

## 3. 自动化测试（本轮收口）

| 命令 | 结果 |
|------|------|
| `go test ./... -short -count=1` | **PASS**（15 包 ok） |
| `cd web && npx vitest run` | 全量 771 pass / 2 flake（`StoragePanel` v5.13-5b/v5.13-7 localStorage 串扰）；单独 `-t "v5.13-5b\|v5.13-7:"` **PASS**；与本轮无业务改动无关 |
| `cd web && npm run build`（含 `tsc -b`） | **PASS** |

---

## 4. 结论

- 基线导出取消 / 终态详情 / 历史字段 / 存储面板冒烟 **未回归**。
- **未** 部署 resume 业务代码；规格见 `docs/superpowers/plans/2026-07-20-v5.17-export-resume-poc.md`。
- 随 v5.17 文档结案提交；勿提交 `cookies.txt`。
