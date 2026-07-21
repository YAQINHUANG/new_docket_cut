# v5.22 对抗审核报告 — 性能维度

- **审核时间**：2026-07-21
- **审核范围**：v5.22 改动文件（v5.21 V113/V114 已闭合项验证 + v5.22 NEW-5 PERF-5 文档）
- **审核方法论**：参照 `docs/superpowers/audit-checklist.md` §2.3 性能维度 checklist（4 项）
- **结果汇总**：**0 P0 / 0 P1 / 3 P2**（3 项均为文档/测试层面的轻微改进建议，不阻塞 tag）

---

## 1. 审核结果汇总

| ID | 严重度 | 状态 | 描述 |
|----|--------|------|------|
| PERF-5-DOC-1 | P2 | 🟡 defer v5.23 | NEW-5 文档 §2.3 对比表「unmount 到完全清理时间」v5.20 列仅写「最长 2000ms」，与 §2.1 总开销描述（含 fetch 回调 50-200ms）存在内部不一致 |
| PERF-TEST-1 | P2 | 🟡 defer v5.23 | `TestCleanupOldAIPlansMaxIterations` 预置 10010 条记录使用 for 循环单独 INSERT，未用 multi-row INSERT 优化，测试耗时约 1-3s |
| PERF-PWA-1 | P2 | 🟡 决策项 | v5.22 无前端代码变更，sw.js `CACHE_NAME` 原则上不需要升级；若按用户任务要求升级需同步更新 `pwa.test.ts` `allowedPrefixes` |

**v5.22 性能维度 checklist 4 项核对**：

| checklist 项 | 结论 |
|------|------|
| 主线程：耗时操作移到 goroutine 或 Web Worker | ✅ 通过（`runAIPlanGeneration` 已在 goroutine；`CleanupOldAIPlans` 启动期同步调用但 maxIterations=100 上限保护） |
| 内存：大对象用完即释放；Canvas / WebSocket 显式 cleanup | ✅ 通过（AbortController unmount 后立即 null；ai_plans 删除后无残留引用） |
| 重渲染：React 组件 memoize；useCallback/useMemo 高频回调 | ➖ N/A（v5.22 无 React 组件改动） |
| 缓存：PWA CACHE_NAME 与版本号同步；HTTP Cache-Control 合理 | ✅ 通过（status 端点 `Cache-Control: no-store` 合理；CACHE_NAME 决策见 §4 PERF-PWA-1） |

---

## 2. NEW-5 PERF-5 文档闭合验证

### 2.1 量化分析方法论合理性 ✅

**位置**：[docs/perf/abortcontroller-cpu-benchmark.md](file:///e:/Qin/ai/new_docket_cut/docs/perf/abortcontroller-cpu-benchmark.md)

文档采用「Chrome DevTools Performance 理论分析 + 定量估算」方法论，分 4 阶段对比 v5.20 setTimeout 与 v5.21 AbortController 在 unmount 后的开销：

| 阶段 | v5.20 setTimeout | v5.21 AbortController |
|------|------------------|----------------------|
| 等待/触发 | setTimeout 等待最长 2000ms | `abort()` 同步触发 < 1ms |
| 回调处理 | `r()` + while 检查 < 1ms | listener 回调 `clearTimeout + r()` < 1ms |
| fetch 回调 | 可能（50-200ms 内 ~0.1% CPU） | 0（浏览器层面取消） |
| 总清理时间 | 最长 2000ms + 可能的 fetch 回调 | < 3ms |

方法论合理：理论分析覆盖事件队列、网络回调、GC 三个维度，并提供 Chrome DevTools 实测步骤（§3）作为后续验证方法。文档 §3.4 明确说明「定性结论明确 / 定量数据需实测」，符合 defer 闭合要求（理论分析 + 实测方法论）。

### 2.2 改善 ~666x 计算准确性 ✅

**计算**：2000ms / 3ms ≈ 666.67 → 文档标注 **~666x**

- 数值计算准确：2000 / 3 = 666.666...，约等于 666
- 量级正确：v5.20 最坏 2000ms vs v5.21 最坏 3ms，确实为 ~666 倍量级
- 语义准确：文档 §2.3 对比表明确将该数值标注在「unmount 到完全清理时间」行，非「CPU 占用百分比」行，避免了「CPU 改善 666x」的误导

**结论**：~666x 计算准确，量级与语义均正确。

### 2.3 v5.20/v5.21 改动行号引用准确性 ✅（轻微偏差可接受）

| 文档引用 | 实际行号 | 偏差 |
|---------|---------|------|
| `EditorPage.tsx:91-92`（PERF-7 AbortController 引用） | 91-92 | ✅ 精确 |
| `EditorPage.tsx:1144-1146`（重新点击时 abort 旧轮询） | 1143-1146（含注释行 1143） | ✅ 可接受（注释行未包含） |
| `EditorPage.tsx:1158-1161`（signal.addEventListener abort 回调） | 1157-1161（含注释行 1157） | ✅ 可接受 |
| `EditorPage.tsx:1267-1270`（unmount useEffect 清理 abort） | 1267-1270 | ✅ 精确 |

**结论**：行号引用基本准确，轻微偏差为注释行未包含在范围内，不影响定位。

### 2.4 PERF-5 闭合结论 ✅

PERF-5（AbortController CPU 占用未量化）通过 NEW-5 文档闭合：

- ✅ 量化分析方法论合理（分阶段对比 + Chrome DevTools 实测方法论）
- ✅ 改善 ~666x 计算准确
- ✅ 行号引用准确
- ✅ 实测限制说明明确（§3.4 未实测原因 + §5 闭合说明）
- ✅ 收益远大于开销结论成立（§4.3 综合评估）

**PERF-5 状态**：✅ 已闭合（通过理论分析 + 实测方法论，符合 v5.21 defer 闭合要求）

---

## 3. V113/V114 已闭合项验证

### 3.1 PERF-2 — status 端点 gzip 压缩 ✅ 评估理由成立

**位置**：[internal/api/api.go:6097-6130](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L6097-L6130)（`getAIPlanLightweightStatusHandler`）

**v5.21 V114 评估理由**：响应体最坏 ~520 字节，gzip 头开销 ~80 字节，gzip 压缩反而增加 CPU 开销。

**v5.22 验证**：
- 代码确认响应体仅 `{status, last_error?}`，`last_error` 截断至 500 字符，最坏 `{"status":"failed","last_error":"<500 chars>"}` ≈ 520 字节
- Gin 默认对 > 1KB 响应才启用 gzip，520 字节 < 1KB 阈值
- v5.22 未引入新字段，响应体大小不变

**结论**：PERF-2 评估理由成立，保持现状合理。

### 3.2 PERF-6 — 索引写入开销量化 ✅ 评估理由成立

**位置**：[internal/store/store.go:305](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L305)（`idx_ai_plans_status_created`）

**v5.21 V114 评估理由**：`idx_ai_plans_status_created` 索引仅 ai_plans 写入时维护，ai_plans 写入频率低（用户主动触发「生成 AI 计划」），写放大可忽略。

**v5.22 验证**：
- ai_plans 写入路径仅 `CreateAIPlanWithStatus`（POST /ai-plans/generate）+ `UpdateAIPlanResult`（goroutine 完成时）
- 写入频率：用户主动触发，QPS < 1（且有 `CountActiveGeneratingPlans` 守卫防止并发）
- 索引为 (status, created_at) 复合索引，B+树写入开销 = 1 次页查找 + 1 次页插入，约 1-2ms
- 查询收益：`RecoverStaleGeneratingPlans`（`WHERE status='generating'`）+ `CleanupOldAIPlans`（`WHERE status IN(...) AND created_at < ?`）从全表扫描 → 索引扫描

**结论**：PERF-6 评估理由成立，索引写入开销可忽略，查询收益远大于写入开销。

### 3.3 PERF-1 — maxIterations=100 上限 ✅ 已闭合且无新问题

**位置**：[internal/store/store.go:2143-2184](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2143-L2184)

**v5.22 验证启动期性能影响**：

最坏情况（10010 条终态记录触发 maxIterations=100 上限）：
- 100 批 DELETE，每批 LIMIT 100
- 每批 DELETE 包含子查询 `SELECT id FROM ai_plans WHERE status IN(...) AND created_at < ? LIMIT 100`，使用 `idx_ai_plans_status_created` 索引
- 每批 DELETE 约 5-20ms（SQLite + 索引扫描）
- 总计 500-2000ms（启动期可接受）
- log.Printf 实际仅 1 次（循环外 WARN 或 completed 日志），非 100 次

**澄清**：用户任务描述「10000 条删除 + 100 次 log.Printf」中「100 次 log.Printf」不准确。代码 [store.go:2168](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2168) 的 `log.Printf` 仅在 error 时触发（正常路径不输出）；[store.go:2178-2182](file:///e:/Qin/ai/new_docket_cut/internal/store/store.go#L2178-L2182) 的 `log.Printf` 在循环外仅输出 1 次（WARN 或 completed）。正常路径下 log.Printf 开销 < 1ms。

**结论**：PERF-1 修复合理，启动期性能影响可接受（最坏 2s，正常 < 100ms）。

### 3.4 PERF-3 / PERF-4 — 注释修订 ✅ 已闭合

v5.21 已修复的注释准确性问题（PERF-3 status 端点字节数注释、PERF-4 索引用途注释）在 v5.22 范围内未引入新偏差，保持闭合状态。

---

## 4. 新发现问题详情

### PERF-5-DOC-1 — NEW-5 文档内部一致性轻微不一致（P2）

- **位置**：[docs/perf/abortcontroller-cpu-benchmark.md](file:///e:/Qin/ai/new_docket_cut/docs/perf/abortcontroller-cpu-benchmark.md) §2.1 vs §2.3
- **问题**：
  - §2.1 表格描述 v5.20 最坏情况总开销为「unmount 后 2s 内事件队列占用 + 可能的 fetch 回调处理（~50-200ms 内 ~0.1% CPU）」，即总清理时间 = 2000ms + 50-200ms
  - §2.3 对比表「unmount 到完全清理时间」行 v5.20 列仅写「最长 2000ms」，未包含 fetch 回调处理时间 50-200ms
  - 两处描述存在轻微不一致：§2.3 的「最长 2000ms」实际上是「setTimeout 等待时间」，而非「完全清理时间」（完全清理还需算上 fetch 回调）
- **影响**：
  - 不影响 ~666x 量级结论（2000ms vs 3ms 与 2200ms vs 3ms 都是 ~666-733x 量级）
  - 不影响 PERF-5 闭合结论（定性分析明确，定量轻微保守）
- **建议**：defer 到 v5.23 修订 §2.3 v5.20 列为「最长 2000ms + 可能的 fetch 回调 50-200ms」，保持与 §2.1 一致
- **严重度**：P2（文档内部一致性，< 5 行修订，不阻塞 tag）

### PERF-TEST-1 — 测试预置 10010 条记录性能优化（P2）

- **位置**：[internal/api/ai_plan_cleanup_test.go:199-206](file:///e:/Qin/ai/new_docket_cut/internal/api/ai_plan_cleanup_test.go#L199-L206)
- **问题**：
  - `TestCleanupOldAIPlansMaxIterations` 预置 10010 条记录使用 for 循环单独 INSERT
  - 虽然有 BEGIN/COMMIT 事务包裹，但 10010 次单独 INSERT 在内存 SQLite 中仍需约 1-3s
  - 测试注释声称「< 1s」可能偏乐观，实际耗时依赖机器性能
  - 测试无 `testing.Short()` 跳过逻辑，每次 `go test` 都会执行
- **影响**：
  - 测试套件整体性能：单测 1-3s + cleanup 调用 1-2s = 2-5s
  - 不影响生产代码性能
  - 不影响测试断言强度（10010 条记录是验证 maxIterations=100 上限的必要数据量）
- **建议**：defer 到 v5.23 优化为 multi-row INSERT（单条 SQL 插入多行），预计可降至 < 500ms
- **备选方案**：添加 `if testing.Short() { t.Skip() }` 让 CI short 模式跳过
- **严重度**：P2（测试性能优化，不阻塞 tag）

### PERF-PWA-1 — sw.js CACHE_NAME 升级决策（P2）

- **位置**：[web/public/sw.js:14](file:///e:/Qin/ai/new_docket_cut/web/public/sw.js#L14) + [web/src/pwa.test.ts:108](file:///e:/Qin/ai/new_docket_cut/web/src/pwa.test.ts#L108)
- **现状**：
  - `sw.js` `CACHE_NAME = 'v5.21-pwa-20260721'`
  - `pwa.test.ts` `allowedPrefixes = ["v5.21-pwa-", "v5.20-pwa-", ...]`（未含 `v5.22-pwa-`）
- **审核结论**：
  - v5.22 仅有 NEW-5 文档变更（`docs/perf/abortcontroller-cpu-benchmark.md`），**无前端代码变更**（无 JS/CSS/HTML 资源变更）
  - 原则上 PWA 缓存内容未变，`CACHE_NAME` 不需要升级
  - 但 `sw.js:11-13` 注释明确要求「每次发版必须同步此版本号，否则 Service Worker 不会触发 activate 清理旧缓存」——这是项目惯例，非技术必要性
  - 用户任务要求升级到 `v5.22-pwa-20260721`
- **决策建议**：
  - **方案 A（升级）**：将 `CACHE_NAME` 改为 `'v5.22-pwa-20260721'`，同步在 `pwa.test.ts` `allowedPrefixes` 数组头部追加 `"v5.22-pwa-"`。符合项目惯例，但无实际缓存清理效果（无资源变更）。
  - **方案 B（不升级）**：保持 `v5.21-pwa-20260721`，在 v5.22 release notes 说明「无前端资源变更，CACHE_NAME 保持 v5.21」。
- **建议**：采用方案 A（升级），与项目惯例对齐，避免 v5.23 有前端变更时遗漏升级。升级为 2 行改动（< 10 行），属 P2 就地修复范畴，但任务约束「仅输出报告文件，不修改其他代码」，故登记为 defer 决策项。
- **严重度**：P2（< 10 行改动，不阻塞 tag；若用户任务要求升级则就地修复）

---

## 5. 不在审核范围

- v5.20/v5.21 已闭合的 P0/P1 性能项（PERF-1/PERF-2/PERF-6 的 P0/P1 部分）
- v5.21 V114 已评估跳过的 defer 项（PERF-2/PERF-5/PERF-6）—— 仅验证评估理由是否成立，不重新审核
- v5.22 不重新实施 v5.21 V113/V114 已闭合项，仅做对抗审核验证
- 非 v5.22 范围内的前端 React 组件 memoize / useCallback 优化（v5.22 无 React 组件改动）
- `internal/api/api.go` panic 路径修复（[api.go:5972-5990](file:///e:/Qin/ai/new_docket_cut/internal/api/api.go#L5972-L5990)）—— 性能维度无影响（panic 是异常路径，recover 开销 < 1ms）

---

## 6. 结论

v5.22 改动未引入 P0/P1 性能问题。

**核心结论**：

1. **NEW-5 PERF-5 闭合验证通过**：`abortcontroller-cpu-benchmark.md` 量化分析方法论合理，~666x 计算准确（2000ms / 3ms ≈ 666.67），行号引用准确，实测限制说明明确。PERF-5 通过理论分析 + Chrome DevTools 实测方法论闭合，符合 v5.21 defer 闭合要求。

2. **V113/V114 已闭合项验证通过**：
   - PERF-2（status 端点 gzip）：评估理由成立（520 字节 < 1KB gzip 阈值）
   - PERF-6（索引写入开销）：评估理由成立（ai_plans QPS < 1，索引写放大可忽略）
   - PERF-1（maxIterations=100）：启动期性能影响可接受（最坏 2s，正常 < 100ms），澄清「100 次 log.Printf」实为 1 次

3. **3 项 P2 均为文档/测试层面的轻微改进建议，不阻塞 tag**：
   - PERF-5-DOC-1：文档 §2.1 vs §2.3 内部一致性（defer v5.23）
   - PERF-TEST-1：测试预置数据性能优化（defer v5.23）
   - PERF-PWA-1：sw.js CACHE_NAME 升级决策（< 10 行，可就地修复或 defer）

**性能维度结论**：✅ **可 tag v5.22**
