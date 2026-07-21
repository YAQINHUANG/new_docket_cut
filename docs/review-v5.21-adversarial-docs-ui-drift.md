# v5.21 对抗审核报告 — 文档/UI 一致性维度

- **审核时间**：2026-07-21
- **审核范围**：v5.21 改动文档（CHANGELOG / AGENTS V112 / CLAUDE V112 / 路线图 V53 / PWA sw.js + pwa.test.ts）+ DRIFT-6~15 闭合验证
- **审核方法论**：参照 `docs/superpowers/audit-checklist.md` §2 文档/UI 一致性 checklist
- **结果汇总**：**0 P0 / 1 P1（遗留，defer v5.22）/ 4 P2**（全部 defer 或可接受现状）

---

## 1. 审核结果汇总

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| NEW-1 | P1 | 🟡 defer v5.22（遗留） | 路线图 README.md V53 编号冲突（v5.14 起遗留，非 v5.21 引入） |
| NEW-2 | P2 | ➖ 可接受 | CHANGELOG `[v5.21]` 段未明确标注 SEC-21-1/2 修复 |
| NEW-3 | P2 | 🟡 defer v5.22 | AGENTS V112 / CLAUDE V112 未提及 PERF-1 maxIterations 修复 |
| NEW-4 | P2 | 🟡 defer v5.22 | 需求文档 L-06 注脚未提及 PERF-4 轻量端点 |
| NEW-5 | P2 | ➖ 可接受 | sw.js CACHE_NAME `v5.21-pwa-20260721` 与 pwa.test.ts allowedPrefixes 对齐 ✅ |

---

## 2. P1 项详情（遗留，defer v5.22）

### NEW-1 — 路线图 README.md V53 编号冲突

- **位置**：[docs/superpowers/plans/README.md](file:///e:/Qin/ai/new_docket_cut/docs/superpowers/plans/README.md)
- **问题**：V42-V53 编号在文件内被重复使用两次：
  - 行 8-19：v5.14-v5.21 段（最新路线图）
  - 行 61-72：v4.5-v5.6 段（历史路线图）
- **根因**：v5.14 起路线图编号重置但未清理历史段，导致 V42-V53 双重使用。
- **影响**：文档阅读时产生歧义，但无功能影响。
- **结论**：确认为 v5.14 起遗留问题，非 v5.21 引入，登记为 v5.22 defer。
- **建议**：v5.22 重命名历史段为 `V4-42` ~ `V4-53`，或在历史段前加 `## 历史路线图（已归档，编号与最新不冲突）` 标题。

---

## 3. P2 项详情

### NEW-2 — CHANGELOG `[v5.21]` 段未标注 SEC-21-1/2 修复

- **位置**：[CHANGELOG.md](file:///e:/Qin/ai/new_docket_cut/CHANGELOG.md) `[v5.21]` 段
- **问题**：v5.21 对抗审核发现的 SEC-21-1/2 已就地修复，但 CHANGELOG 在 v5.21 段未追加修复说明。
- **评估**：SEC-21-1/2 是 v5.21 审核发现的 v5.21 引入问题就地修复，可视为 v5.21 范围内变更的一部分。
- **建议**：v5.22 起首条追加「v5.21 对抗审核就地修复」段落，或保持现状（修复在 v5.21 范围内）。

### NEW-3 — AGENTS V112 / CLAUDE V112 未提及 PERF-1 maxIterations

- **位置**：[AGENTS.md](file:///e:/Qin/ai/new_docket_cut/AGENTS.md) V112 / [CLAUDE.md](file:///e:/Qin/ai/new_docket_cut/CLAUDE.md) V112
- **问题**：V112 条目描述了 CORR-8 / SEC-4 / PERF-3 / SEC-6 / PERF-4 / PERF-7，但未提及 PERF-1（maxIterations=100 上限）和 SEC-21-1/2（panic 路径修复）。
- **评估**：PERF-1 和 SEC-21-1/2 是对抗审核后新增的修复，V112 在审核前定稿。
- **建议**：v5.22 V113 条目追加 PERF-1 / SEC-21-1 / SEC-21-2 描述。

### NEW-4 — 需求文档 L-06 注脚未提及 PERF-4 轻量端点

- **位置**：[docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md](file:///e:/Qin/ai/new_docket_cut/docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md) L-06 行
- **问题**：DRIFT-11 修订时补注了「v5.21 新增轻量 status 端点 + ai_plans 表定期清理」，但未具体说明 PERF-4 端点路径 `/api/projects/:id/ai-plans/:pid/status`。
- **评估**：需求文档为高层描述，具体 API 路径属于实现细节，spec/plan 已详细记录。
- **建议**：保持现状。

### NEW-5 — sw.js 与 pwa.test.ts 对齐 ✅

- **位置**：[web/public/sw.js](file:///e:/Qin/ai/new_docket_cut/web/public/sw.js) + [web/src/pwa.test.ts](file:///e:/Qin/ai/new_docket_cut/web/src/pwa.test.ts)
- **验证**：
  - `sw.js` `CACHE_NAME = 'v5.21-pwa-20260721'` ✅
  - `pwa.test.ts` `allowedPrefixes` 数组包含 `'v5.21-pwa-'` ✅
  - 测试通过 ✅
- **结论**：PWA 缓存版本号对齐，无 drift。

---

## 4. DRIFT-6 ~ DRIFT-15 闭合验证

| ID | 状态 | 验证 |
|----|------|------|
| DRIFT-6 | ✅ 闭合 | spec §Testing Strategy 测试清单已对齐实际 |
| DRIFT-7 | ✅ 闭合 | spec §Code Style Go 示例已改为 `s.jobContext(90 * time.Second)` |
| DRIFT-8 | ✅ 闭合 | CHANGELOG `[v5.20]` + AGENTS V111 已修订为「goroutine 内 `log.Printf`」 |
| DRIFT-9 | ✅ 闭合 | spec §Success Criteria 已修订为「< 1s」 |
| DRIFT-10 | ✅ 闭合 | AGENTS V111 + CLAUDE V111 统一描述 |
| DRIFT-11 | ✅ 闭合 | 需求文档 L-06 行已补注 v5.20/v5.21 变更 |
| DRIFT-12 | ✅ 闭合 | CHANGELOG `[v5.21]` 段已明确三句中文用户文案 |
| DRIFT-13 | ✅ 闭合 | spec §Code Style 前端示例已对齐实际代码 |
| DRIFT-14 | ✅ 闭合 | plan §3 Task 3 行号已对齐 |
| DRIFT-15 | ✅ 闭合 | plan §8 第 1 项已补注轮询间隔/超时说明 |

---

## 5. 不在审核范围

- v5.20 已闭合的 P0/P1 项（DRIFT-1/2/3/4/5）
- 需求文档/UI 原型图变更（本轮纯 P2 收尾 + 测试 + 文档对齐）

---

## 6. 结论

v5.21 改动未引入 P0 文档/UI drift。1 项 P1（NEW-1，路线图 V53 编号冲突）确认为 v5.14 起遗留问题，defer v5.22。4 项 P2 中 1 项已验证对齐（NEW-5 PWA），1 项可接受现状（NEW-2 CHANGELOG 修复范围），2 项 defer v5.22（NEW-3/4 文档增量）。DRIFT-6~15 全部闭合验证通过。
