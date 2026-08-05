> **已结案（2026-07-20）**：用户已确认 **跳过 resume** — **No-Go 生产开启**；本轮及当前阶段 **跳过代码 POC**。规格 V2 + `review-v5.17-*` + Docker 基线冒烟已交付。本文仅作历史任务记录；**勿按本文再实现 resume**。

# Agent 任务：new_docket_cut v5.17 — P-07 断点续编（resume）预研（历史）

工作区：`E:\Qin\ai\new_docket_cut`  
语言：中文注释 / 中文用户文案 / 中文 commit message  
**agent-workflow**：`using-agent-skills` 阶段路由 + `codex-engineering-workflows` → **feature-addition**（`references/feature-addition.md`）  
> **本轮偏预研**：先 **research / spec-driven** 产出可行性报告与规格；仅在报告结论「值得做」且用户确认后，才做**可选最小 POC 原型**。禁止一上来写生产级 resume。  
> **结案状态**：报告路径已闭环（不做 POC）；用户确认 No-Go。  
Subagent 模型：**优先 `cursor-grok-4.5-high-fast`**；连接失败回退 `cursor-grok-4.5-high` → `composer-2.5-fast`；禁止对同一失败模型空转重试。

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\huang\.claude\skills\using-agent-skills\SKILL.md`（阶段路由）
2. `C:\Users\huang\.agents\skills\codex-engineering-workflows\SKILL.md` + `references/feature-addition.md`
3. `C:\Users\huang\.claude\skills\spec-driven-development\SKILL.md`（**本轮主路径**：契约先于代码）
4. `C:\Users\huang\.claude\skills\test-driven-development\SKILL.md`（若做 POC 原型：先失败测试再实现）
5. Superpowers `verification-before-completion`（声称完成前必须有命令 + Docker 证据）
6. 项目基线：`AGENTS.md` / `CLAUDE.md` / `CHANGELOG.md` **`[v5.16.1]`**
7. 规格源头：`docs/superpowers/plans/2026-07-20-v5.14-p07-export-cancel-recovery-research.md` **§4 R4** + **§11.2**
8. 上轮验收：`docs/review-v5.16.1-report.md` / `docs/review-v5.16-docker-e2e.md` / `docs/review-v5.16-report.md` / `docs/review-v5.16-adversarial.md`

宣告：`使用 codex-engineering-workflows → feature-addition（research-first）；按 using-agent-skills 阶段推进；规格获批前不写 resume 业务实现。`

---

## 1. 基线事实（禁止写回 v5.15.1）

| 项 | 值 |
|----|-----|
| HEAD / 版本 | **v5.16.1**（约 commit `68cc771`） |
| 已交付（勿重做） | cancel / `cancelled` / retry_count / WS 导出进度 / 查看详情 / ExportedList 历史字段 / stalled 可交互 / 关机 interrupted / cancel reason=user\|auto |
| 本轮目标 | **v5.17 resume 预研**（可行性报告；可选 POC 已确认跳过） |
| 触发前提（规格原话） | 「有真实长视频用户反馈」——本轮仍可做 **可行性评估**；**默认不开启**生产 resume |

非目标（禁止做）：

- 完整生产级 resume（默认开启、全链路 UI「继续导出」上线）
- 后端动态超时（v5.16 规格已锁定不做）
- 并发多导出 UI / 独立 `export_errors` 表
- 削弱 P-06（自动删文件、改配额语义）
- 重做 v5.16 已交付项（WS/详情/历史/stalled）

---

## 2. 定义功能契约（只读产出规格）

基线：**v5.16.1 已交付**。对照 R4 选项：

| ID | 内容 | 验收 |
|----|------|------|
| P0-1 | **可行性报告**：对比 R4-B（`-segment` + concat）vs R4-C（`-ss` 到关键帧）vs「不做真 resume」 | 书面结论：推荐/不推荐进生产；复杂度/风险/音画同步 |
| P0-2 | **风险清单**：音画同步、关键帧/sendcmd、滤镜状态、proxy 回退、取消与 resume 交互、半成品清理 | 每项有缓解或「不可接受→放弃」 |
| P0-3 | **API/DB 草案**（仅文档）：若 POC 需要，草案字段/状态机（如 `resume_from_sec` / segment 索引）；**不默认迁移生产 schema** | 与现有 `exports.progress` / ExportID guard / RecoverStaleStatus 兼容说明 |
| P1 | （可选）**最小 POC 原型**：配置开关或实验路径；短片打断后能否从记录点续编；音画目视/探针证据 | 失败则报告写「POC 否决」；成功也不默认开启 |
| 文档 | CHANGELOG `[v5.17]` + AGENTS/CLAUDE 修订 + 路线图；`docs/review-v5.17-*` | 与基线版本号一致 |

产出规格（获批前不写业务实现）：

`docs/superpowers/plans/2026-07-20-v5.17-export-resume-poc.md`

须含：范围 / 非目标 / 方案对比 / 风险（**音画同步**必写）/ 验收 / Docker 真机计划 / Go·nogo 决策门槛。

**规格获批前不写 resume 业务实现。** 若仅交付报告 +「不做 POC」决策，仍算本轮可完成（须 Docker 冒烟证明基线未回归）。

---

## 3. 核验假设

- 对照现有：`ExportArgsV2` / `runFFmpegWithProgress` / `finalizeExportState` / `RecoverStaleStatus` / `exports.progress` / cancel 双信号 / ExportID guard
- ffmpeg **无原生 resume**；`-ss` 精度依赖关键帧；分段需 concat + 滤镜/关键帧分段处理
- 产品场景仍以手机短视频为主；长视频收益未证实前 **默认不做生产开启**
- 复用：不破坏 v5.16 WS payload / 轮询退避 / P-06 手动清理

---

## 4. 计划切片（最小纵向）

| 切片 | 内容 | 建议模型 |
|------|------|----------|
| S1 | 规格 + 可行性报告（B vs C vs 不做） | high-fast |
| S2 | （可选）POC 设计：开关、状态机、半成品路径、测试夹具 | high-fast |
| S3 | （可选）TDD 最小原型 + 单测 | high-fast / composer |
| S4 | 4 维对抗审核（安全/正确性/性能/测试）+ 修 P0/P1 | high-fast |
| S5 | Docker 真机 + 文档闭环 + commit（**用户确认后**） | high-fast |

---

## 5. TDD 实施（仅当做 POC 原型时）

每个实现切片：**先写失败测试 → 最小实现 → 绿 → 再下一刀。**

- 后端：resume 入口鉴权 + 归属；半成品不泄漏跨项目；取消仍删半成品或明确保留策略
- 音画：至少一种探针（ffprobe 时长/起播 PTS）或人工目视清单写入 E2E 文档
- 前端：若暴露实验 UI，须 `online` / 双击守卫 / aria；默认可完全无 UI（仅 API 实验）
- 禁用按钮交互测试：`waitFor(...).not.toBeDisabled()`（历史教训）

若本轮 **不做代码 POC**：跳过本节实现，但须在报告中写明「为何跳过」与复测计划。

---

## 6. 对抗审核 + 全量验证

产出：`docs/review-v5.17-report.md` + `docs/review-v5.17-adversarial.md`  
P0/P1 先修再测；P2 可登记后续版本。

```bash
go test ./... -short -count=1
cd web && npx vitest run && npx tsc --noEmit && npm run build
```

---

## 7. 本机 Docker 真机（必须，完成后写证据）

1. `docker compose -f docker-compose.yml -f docker-compose.local.yml ps`（健康则复用；否则 `up -d --build`）
2. <http://localhost:8080> — admin/admin
3. **最低必做（基线不回归）**：登录 → 项目 → 导出 → 取消/失败 → 查看详情 → 历史列表 → 存储面板冒烟（对齐 `review-v5.16-docker-e2e.md`）
4. **若做了 POC**：额外记录打断点、续编命令/API、音画结果、失败截图或日志
5. 写入 `docs/review-v5.17-docker-e2e.md` + `docs/manual-test-guide.md` 新章节  
6. **未拿到 Docker E2E 证据不得声称完成**

---

## 8. 文档与提交

- 同步 CHANGELOG / AGENTS / CLAUDE / 路线图；标明 v5.17 = resume 预研结案（No-Go；非生产默认开启；POC 已跳过）
- **用户明确要求后再 commit**；勿提交 `cookies.txt` / 密钥；不 push
- 完成定义（满足其一即可闭环，但均需 Docker 证据）：
  - **报告路径**：可行性报告结论清晰（推荐/否决）+ 全量测试绿 + Docker 基线冒烟 PASS + 审核文档齐全；或
  - **POC 路径**：同上 + 最小原型可复现证据 + 明确「默认关闭」

---

## 附录：开场假设（粘贴给执行 agent）

```text
ASSUMPTIONS I'M MAKING:
1. 基线是 v5.16.1（68cc771），不是 v5.15.1；v5.16 功能已交付勿重做。
2. v5.17 主交付是 resume 可行性报告；代码 POC 可选且默认关闭。
3. 动态超时 / 多导出 UI / export_errors / 削弱 P-06 均不做。
4. 音画同步风险是 go/nogo 关键门槛之一。
→ 纠正我，否则按此推进。
```
