> **已过时**：v5.17 预研已结案（用户确认跳过 resume / No-Go）。历史任务见 [`docs/agent-prompt-v5.17.md`](./agent-prompt-v5.17.md)。本文仅作 v5.16 历史任务记录。

# Agent 任务：new_docket_cut v5.16 — P-07 导出体验增强

工作区：`E:\Qin\ai\new_docket_cut`  
语言：中文注释 / 中文用户文案 / 中文 commit message  
**agent-workflow**：`using-agent-skills` 阶段路由 + `codex-engineering-workflows` → **feature-addition**（`references/feature-addition.md`）  
Subagent 模型：**优先 `cursor-grok-4.5-high-fast`**；连接失败回退 `cursor-grok-4.5-high` → `composer-2.5-fast`；禁止对同一失败模型空转重试。

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\huang\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\huang\.agents\skills\codex-engineering-workflows\SKILL.md` + `references/feature-addition.md`
3. `C:\Users\huang\.claude\skills\spec-driven-development\SKILL.md`
4. `C:\Users\huang\.claude\skills\test-driven-development\SKILL.md`
5. Superpowers `verification-before-completion`
6. 项目基线：`AGENTS.md` / `CLAUDE.md` / `docs/superpowers/plans/2026-07-20-v5.14-p07-export-cancel-recovery-research.md` **§11.2**
7. 上轮验收：`docs/review-v5.15-docker-e2e.md` / `docs/review-v5.15-progress-drift.md` / `docs/review-v5.15-adversarial.md`

宣告：`使用 codex-engineering-workflows → feature-addition；按 using-agent-skills 阶段推进。`

---

## 1. 定义功能契约（只读产出规格）

基线：**v5.15.1 已交付**（cancel / `status=cancelled` / retry_count / stalled 告警）。

| ID | 内容 | 验收 |
|----|------|------|
| P0-1 | ExportPage 订阅 WS 导出进度（过滤 project + export_id）；轮询兜底 + 指数退避 | 导出中进度可经 WS 更新；断 WS 仍靠轮询 |
| P0-2 | 失败态「查看详情」展开 `last_error`（截断、aria） | 失败可见详情；取消态可不显示 |
| P0-3 | 导出历史列表 UI（复用 exports / 现有 list API） | 展示 status/error_code/finished_at/progress |
| P0-4 | 动态超时 / 长时间无进展交互完善（对齐 R7，**禁止**恢复 10 分钟硬失败） | stalled 可继续等或取消 |
| P1 | （可选）关机取消标 `interrupted`；cancel 日志区分用户/auto | 见 adversarial A15/A16 |
| 文档 | CHANGELOG `[v5.16]` + AGENTS/CLAUDE V103 + 路线图 V44；需求 4→6 Tab / P-07 编号分叉说明 | 文档一致 |

**非目标（禁止做）：** resume/断点续编（v5.17）、并发多导出 UI、独立 `export_errors` 表、削弱 P-06、自动删文件。

产出：`docs/superpowers/plans/2026-07-20-v5.16-export-ws-history.md`（范围/API/UI/验收/非目标）  
**规格获批前不写业务实现。**

---

## 2. 核验假设

- 对照现有：`ExportPage.tsx`、`api.ts`（cancelExport/exportStatus/connectProgress）、`pubProgress`/`wshub`、`exports` 表五字段
- WS 消息字段与内存/DB 进度对齐；不破坏导入进度订阅
- 复用：`exportCancelRef` / `mountedRef` / `finalizeExportState` / ExportID guard

---

## 3. 计划切片（最小纵向）

| 切片 | 内容 | 建议模型 |
|------|------|----------|
| S1 | 规格文档 | high-fast |
| S2 | WS 进度 + 轮询退避（后端字段对齐 + 前端订阅） | high-fast / composer |
| S3 | 「查看详情」+ 历史列表 UI + 测试 | high-fast |
| S4 | 4 维对抗审核 + 修 P0/P1 | high-fast |
| S5 | Docker 真机 + 文档闭环 + commit（用户确认后） | high-fast |

---

## 4. TDD 实施

每个切片：**先写失败测试 → 最小实现 → 绿 → 再下一刀。**

- 后端：WS payload 含 export_id/progress/status；必要时 list exports 字段
- 前端：`ExportPage.test.tsx` + `api.test.ts`（WS、详情、历史、退避）
- 禁用按钮交互测试必须 `waitFor(...).not.toBeDisabled()`（v5.15.1 复验教训）

---

## 5. 对抗审核 + 全量验证

产出：`docs/review-v5.16-report.md` + `docs/review-v5.16-adversarial.md`  
P0/P1 先修再测；P2 可登记 v5.17。

```bash
go test ./... -short -count=1
cd web && npx vitest run && npx tsc --noEmit && npm run build
```

---

## 6. 本机 Docker 真机（必须，完成后写证据）

1. `docker compose -f docker-compose.yml -f docker-compose.local.yml ps`（健康则复用；否则 `up -d --build`）
2. http://localhost:8080 — admin/admin
3. 覆盖：登录 → 项目 → 导出（观察 **WS/轮询**）→ 取消/失败 → **查看详情** → **历史列表** → 存储面板冒烟
4. 写入 `docs/review-v5.16-docker-e2e.md` + `docs/manual-test-guide.md` §12  
5. **未拿到 Docker E2E 证据不得声称完成**

---

## 7. 文档与提交

- 同步 CHANGELOG / AGENTS / CLAUDE / 路线图
- **用户明确要求后再 commit**；勿提交 `cookies.txt` / 密钥；不 push
- 完成定义：P0 全绿 + Docker E2E 通过 + vitest≥761 + tsc/build 绿 + 审核文档齐全
