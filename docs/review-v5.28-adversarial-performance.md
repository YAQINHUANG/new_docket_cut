# v5.28 性能维度对抗审核报告

- **版本**：v5.28（v5.27 性能维度零问题延续，本轮无生产代码变更）
- **审核维度**：性能（参照 `docs/superpowers/audit-checklist.md` §2.3 性能维度）
- **审核方法**：helper 提取开销分析 + 行扫描状态机复杂度分析 + PWA 缓存重建成本评估 + 测试套件增量耗时分析
- **审核范围**：v5.28 本轮实际改动的 4 项文件（同 §1.1）
- **审核人**：对抗审核员（性能维度）
- **审核时间**：2026-07-22
- **结果汇总**：**0 P0 / 0 P1 / 0 P2**

---

## §1 审核重点

1. `countShutdownCtxAndUpdateCalls` helper 提取是否引入函数调用开销回退
2. 新增 `TestBlockCommentStateMachineStringLiteral` 边界测试的 `strings.Split`/`strings.Count` 在小输入上的开销
3. PWA `CACHE_NAME` 升级为 `v5.28-pwa-20260722` 是否触发不必要的缓存重建
4. `pwa.test.ts` `allowedPrefixes` 追加一项对测试耗时的影响
5. 改动是否影响生产代码性能（本轮无生产代码变更）

---

## §2 审核结果

### §2.1 P0/P1

**无 P0 / 无 P1 级问题。**

### §2.2 P2 级问题（可 defer）

**无 P2 级问题。**

### §2.3 各改动性能影响

| 改动 | 性能影响 | 评估 |
|------|---------|------|
| `countShutdownCtxAndUpdateCalls` helper 提取 | Go 函数调用开销 < 1ns（高频内联），测试代码调用 1 次 | 忽略不计 |
| helper 内 `strings.Split(funcBody, "\n")` | O(n)，n = runAIPlanGeneration 行数 (~100 行) | 忽略不计（< 10μs） |
| helper 内逐行状态机扫描 | O(n) 行扫描，每行 O(1) `HasPrefix`/`Contains`/`Count` | 忽略不计（< 50μs） |
| `TestBlockCommentStateMachineStringLiteral` 新增测试 | +1 Go 测试，输入 4-5 行字符串，< 1ms | 忽略不计 |
| `ai_plan_async_test.go` 行号引用修正 | 仅注释文本变化，零运行时影响 | 忽略不计 |
| `sw.js` CACHE_NAME v5.27 → v5.28 | 触发 1 次 SW activate：`caches.keys()` + filter + sort + slice(0,-1) | 一次性 O(n)，n = 历史缓存版本数（≤ 10），客户端 < 5ms |
| `pwa.test.ts` allowedPrefixes 追加 "v5.28-pwa-" | `Array.some()` O(n)，n=10（原 9），单测内执行 1 次 | 忽略不计（< 0.1ms） |

---

## §3 详细分析

### §3.1 helper 提取性能影响

**改动**：`TestShutdownCtxCheckAllFourPaths` 内联计数逻辑提取为 `countShutdownCtxAndUpdateCalls(funcBody) (codeCount, updateCount int)`。

**分析**：
- Go 函数调用开销在纳秒级，且编译器对小函数会自动内联，实际开销趋近于 0
- 调用频次：单测内调用 1 次（主测试）+ 2 次（边界测试）= 3 次/测试运行
- helper 内部复杂度：`strings.Split` O(n) + 逐行扫描 O(n) = O(n)，n ≈ 100 行
- 总耗时估算：< 100μs，远低于 Go 测试框架的 `testing.Short()` 阈值

**结论**：无性能回退。helper 提取是纯结构性重构，运行时行为等价。

### §3.2 新增边界测试性能影响

**改动**：`TestBlockCommentStateMachineStringLiteral` 验证状态机对各种 `/* */` 模式的计数行为。

**分析**：
- 输入规模：`normalBody` 8 行 + `limitBody` 4 行，均为小字符串（< 200 字节）
- `strings.Split`/`strings.Count`/`strings.HasPrefix`/`strings.Contains` 在小输入上均为 O(n) 且常数极小
- 测试新增 1 个 `t.Fatalf` 路径，无 goroutine、无 HTTP、无 DB
- 增量耗时：< 1ms

**结论**：无性能问题。

### §3.3 PWA 版本更新缓存重建成本

**改动**：`web/public/sw.js` `CACHE_NAME` 由 `v5.27-pwa-*` 升级为 `v5.28-pwa-20260722`。

**分析**：
- 版本升级触发 SW `activate` 事件，执行缓存清理逻辑：
  ```js
  const keys = await caches.keys();
  const otherKeys = keys.filter((k) => k !== CACHE_NAME);
  if (otherKeys.length > 1) {
    otherKeys.sort();
    const toDelete = otherKeys.slice(0, -1);  // 保留上一版本作为退化方案
    await Promise.all(toDelete.map((k) => caches.delete(k)));
  }
  ```
- 复杂度：`caches.keys()` O(n) + `filter` O(n) + `sort` O(n log n) + `slice` O(n) + `Promise.all(delete)` O(n)，n = 历史缓存版本数
- 实际 n 值：用户浏览器中通常 ≤ 3（当前 + 上一版本 + 偶发残留），最坏 ≤ 10
- 保留策略（`slice(0, -1)`）确保上一版本缓存不删除，避免旧页面懒加载 chunk 404
- 新 `v5.28` 缓存首次为空，按 CacheFirst/NetworkFirst 策略在用户访问时逐步填充——这是 PWA 标准行为，非"不必要的重建"

**与 v5.27 对比**：模式完全一致，仅 `CACHE_NAME` 字符串变化，无策略性改动。

**结论**：缓存重建为发版必需成本，保留策略避免不必要的全量删除，无性能回退。

### §3.4 pwa.test.ts allowedPrefixes 扩展

**改动**：`allowedPrefixes` 数组追加 `"v5.28-pwa-"`（现 10 项，原 9 项）。

**分析**：
- `Array.some()` 线性扫描，O(n)，n=10
- 每项内执行 1 次正则 `test()`，正则长度 ~30 字符
- 单测内执行 1 次，增量耗时 < 0.1ms

**结论**：忽略不计。

### §3.5 生产代码性能影响

**本轮无生产代码变更**：
- `ai_plan_shutdown_test.go` / `ai_plan_async_test.go`：`_test.go` 后缀，Go 编译器不将其纳入生产二进制
- `sw.js`：PWA Service Worker，已在前述 §3.3 评估
- `pwa.test.ts`：Vitest 测试文件，不进入生产构建

**结论**：零生产代码性能影响。

---

## §4 既有问题延续

### §4.1 v5.26/v5.27 性能维度 P2

- v5.26 登记的 2 项性能 P2（P2-V26-PERF-1/PERF-2）均标记为「可接受现状」
- v5.27 无相关改动，延续此评估
- v5.28 无相关改动，继续延续此评估

### §4.2 v5.27 性能维度状态

- v5.27 性能审核结果：0 P0 / 0 P1 / 0 P2
- v5.28 改动规模与 v5.27 相当（均为测试代码 + PWA 版本号），无新增性能维度风险

---

## §5 结论

v5.28 性能维度审核结果：**0 P0 / 0 P1 / 0 P2**。

本轮改动均为测试代码（Go test helper 提取 + 边界测试新增 + 注释行号修正）和 PWA 配置（CACHE_NAME 版本同步 + 测试 allowedPrefixes 追加），无生产代码变更。

- helper 提取为纯结构性重构，Go 函数调用开销可忽略，复杂度保持 O(n)
- 新增边界测试输入规模小（< 10 行字符串），`strings.Split`/`Count` 开销 < 1ms
- PWA 版本升级触发标准 SW activate 流程，保留上一版本策略避免全量重建，与 v5.27 模式一致
- `allowedPrefixes` 追加一项对 `Array.some()` O(n) 影响可忽略

无性能回退，无新增性能风险，可 tag v5.28。
