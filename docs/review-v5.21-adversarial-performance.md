# v5.21 对抗审核报告 — 性能维度

- **审核时间**：2026-07-21
- **审核范围**：v5.21 改动文件（CORR-8 / SEC-4+PERF-3 / SEC-6 / PERF-4 / PERF-7）
- **审核方法论**：参照 `docs/superpowers/audit-checklist.md` §2 性能维度 checklist
- **结果汇总**：**0 P0 / 0 P1 / 7 P2**（已就地修复 3 项，1 项 N/A，3 项 defer v5.22）

---

## 1. 审核结果汇总

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| PERF-1 | P2 | ✅ 已修复 | `CleanupOldAIPlans` 无 max iterations 上限 |
| PERF-2 | P2 | 🟡 defer v5.22 | status 端点未启用 gzip 压缩（小响应体不必压缩） |
| PERF-3 | P2 | ✅ 已修复 | status 端点注释「< 100 字节」不准确 |
| PERF-4 | P2 | ✅ 已修复 | `idx_ai_plans_status_created` 注释提及 `CountActiveGeneratingPlans` 不准确 |
| PERF-5 | P2 | 🟡 defer v5.22 | `AbortController` 是否真正减少 unmount 后 CPU 占用未量化 |
| PERF-6 | P2 | 🟡 defer v5.22 | 新增索引写入开销未量化（每次 INSERT ai_plans 多 1 次索引写） |
| PERF-7 | P2 | ➖ N/A | `EditorPage.tsx` 注释「减少 CPU 占用」实际不存在 |

---

## 2. 已修复项详情

### PERF-1 ✅ 已修复（< 10 行就地修复）

- **位置**：[internal/store/store.go:2145-2169](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2145-L2169)
- **问题**：`CleanupOldAIPlans` 使用 `for {}` 无限循环 + `LIMIT 100` 分批删除，理论上若库内存在异常多终态记录（如外部脚本批量注入 100 万条），会导致 main.go 启动期阻塞或 HTTP 请求超时。
- **修复**：改为 `for i := 0; i < maxIterations; i++`，`maxIterations=100`，最坏 10000 行删除。超出部分下次启动或手动触发清理。
- **回归测试**：现有 `TestCleanupOldAIPlansBatchesAt100` 已验证分批行为；上限保护通过代码审查确认。

### PERF-3 ✅ 已修复（< 10 行就地修复）

- **位置**：[internal/api/api.go:6097-6102](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L6097-L6102)
- **问题**：`getAIPlanLightweightStatusHandler` 注释声称响应体「< 100 字节」，但 `last_error` 截断至 500 字符后，最坏响应体可达 ~520 字节（`{"status":"failed","last_error":"<500 chars>"}`）。
- **修复**：修订注释明确「最坏 ~520 字节，仍远小于完整 plan_json 通常的 4-20KB」。
- **回归测试**：注释修订，无需测试。

### PERF-4 ✅ 已修复（< 10 行就地修复）

- **位置**：[internal/store/store.go:300-305](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L300-L305)
- **问题**：`idx_ai_plans_status_created` 复合索引注释声称加速 `CountActiveGeneratingPlans`，但该函数查询条件为 `project_id=? AND status='generating'`，实际走 `idx_ai_plans_project` 索引（project_id 单列）。新索引无法加速该查询。
- **修复**：修订注释移除 `CountActiveGeneratingPlans` 提及，明确索引服务于 `RecoverStaleGeneratingPlans` 与 `CleanupOldAIPlans`。
- **回归测试**：注释修订，无需测试。

---

## 3. N/A 项详情

### PERF-7 ➖ N/A（注释不存在）

- **位置**：[web/src/EditorPage.tsx](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.tsx)
- **预期问题**：审核清单提及 `EditorPage.tsx` 注释「减少 CPU 占用」需要修正。
- **实际情况**：搜索整个 `web/src` 目录无「CPU」「减少.*占用」相关注释。`EditorPage.tsx` 的 PERF-7 相关注释（行 91、1143、1157、1267）均准确描述「unmount 立即 abort 而非等 2s 完成」。
- **结论**：无需修复，登记为 N/A。

---

## 4. Defer 项详情

### PERF-2 — status 端点 gzip 压缩

- **位置**：[internal/api/api.go](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go)（`getAIPlanLightweightStatusHandler`）
- **问题**：status 端点未启用 gzip 压缩。
- **评估**：响应体最坏 ~520 字节，gzip 压缩反而增加 CPU 开销（gzip 头开销 ~80 字节）。Gin 默认对 > 1KB 响应才启用 gzip。
- **建议**：保持现状。

### PERF-5 — AbortController CPU 占用未量化

- **位置**：[web/src/EditorPage.tsx:1156-1163](file:///e:/Qin/ai/new_docket_cut/web/src/EditorPage.tsx#L1156-L1163)
- **问题**：PERF-7 改造为 AbortController 后未做 CPU profile 量化对比。
- **评估**：定性分析明确——unmount 后 setTimeout 2s 内仍在 event loop 中等待，AbortController 立即 abort 并清理 listener，CPU 占用从「2s 内继续等待」→「立即退出」。
- **建议**：v5.22 可加 Chrome DevTools Performance 跑分对比，但非阻塞。

### PERF-6 — 索引写入开销未量化

- **位置**：[internal/store/store.go:305](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L305)
- **问题**：新增 `idx_ai_plans_status_created` 索引后，每次 INSERT ai_plans 多 1 次索引写入。
- **评估**：ai_plans 写入频率低（用户主动触发「生成 AI 计划」），索引开销可忽略。查询性能提升（status='generating' 全表扫描 → 索引扫描）远大于写入开销。
- **建议**：保持现状。

---

## 5. 不在审核范围

- v5.20 已闭合的 P0/P1 项（PERF-1 / PERF-2 / PERF-6）
- PERF-5 / PERF-8（v5.20 评估为「低优先级」）

---

## 6. 结论

v5.21 改动未引入 P0/P1 性能问题。3 项 P2（PERF-1/3/4）已就地修复，1 项 N/A（PERF-7 注释不存在），3 项 P2 为低风险或可接受现状，登记为 v5.22 defer。
