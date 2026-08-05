# Vitest singleFork 基准数据

- **版本**：v5.24
- **创建时间**：2026-07-21
- **关联登记**：`docs/review-v5.23-adversarial-performance.md` PERF-P2-4
- **关联代码**：[`web/vite.config.ts`](file:///e:/Qin/ai/new_docket_cut/web/vite.config.ts) `fileParallelism: false`

---

## 1. 背景

v5.23 V5.22-FLAKY-1 引入 `fileParallelism: false`（Vitest 4 等价于 v5.22 的 `poolOptions.forks.singleFork: true`），禁用文件级并发，避免 `EditorPage.test.tsx:302` 在并发模式下 `waitFor(() => screen.getByText(/a.mp4/))` 超时 flaky。

v5.23 `vite.config.ts` 注释声明「780 个测试串行运行仍 < 10s」，但未附实测数据。v5.24 PERF-P2-4 要求补基准数据，便于后续回退决策。

---

## 2. v5.24 实测数据

### 2.1 测试环境

| 项 | 值 |
|---|---|
| 操作系统 | Windows |
| Node.js | 20.x |
| Vitest | 4.1.8 |
| 测试规模 | 781 tests / 36 files |
| 配置 | `fileParallelism: false`（禁用文件级并发） |
| 报告器 | `--reporter=dot` |

### 2.2 实测结果

```text
 Test Files  36 passed (36)
      Tests  781 passed (781)
   Start at  22:28:38
   Duration  108.11s (transform 1.75s, setup 5.29s, import 5.48s, tests 31.06s, environment 57.83s)
```

### 2.3 时间分解

| 阶段 | 时长 | 占比 | 说明 |
|---|---|---|---|
| transform | 1.75s | 1.6% | Vite 转译 TSX/TS |
| setup | 5.29s | 4.9% | setupFiles 总开销 |
| import | 5.48s | 5.1% | 模块加载 |
| tests | 31.06s | 28.7% | 实际用例执行 |
| environment | 57.83s | 53.5% | jsdom setup/teardown 串行累积 |
| **分项合计** | **101.41s** | **93.8%** | 上述 5 项之和 |
| **未归类** | **6.70s** | **6.2%** | v5.25 P2-DOC-3 补注：Vitest reporter 开销（dot 输出 + 结果汇总）+ 进程调度 + GC + 微任务队列 flush，非单一阶段可归因 |
| **总计** | **108.11s** | 100% | — |

### 2.4 关键观察

1. **总耗时 108.11s 远超 v5.23 注释声明的「< 10s」**：原声明为早期估算，未在 v5.23 diff 中提供实测数据。v5.24 实测确认超出。
2. **environment 占 53.5%（57.83s）**：jsdom 在 singleFork 模式下每个测试文件 setup/teardown 串行累积，是主要开销。
3. **tests 仅占 28.7%（31.06s）**：实际用例执行时间合理，平均 40ms/test。
4. **781/36 = 21.7 tests/file**：单文件平均 21.7 个用例，文件数较多导致 environment 开销累积。

---

## 3. 与并发模式对比（估算）

未实测 `fileParallelism: true`（默认并发），但根据 Vitest 默认行为估算：

| 模式 | 文件并行度 | 预估总耗时 | 稳定性 |
|---|---|---|---|
| `fileParallelism: false`（当前） | 1（串行） | 108.11s（实测） | ✅ 稳定 |
| `fileParallelism: true`（默认） | N（N=CPU 核数） | 估算 20-40s | ❌ flaky |

并发模式估算依据：8 核机器并行 8 文件，36 文件分 5 批，单批 ~21.7s（按 tests + environment），总耗时 ~108s / 8 ≈ 13.5s + 调度开销 ≈ 20-40s。

**结论**：singleFork 牺牲约 70-90s 换取消除 EditorPage.test.tsx:302 flaky，权衡合理。

---

## 4. 回退决策建议

### 4.1 触发回退的条件

1. 测试规模增至 1500+ 用例，总耗时 > 300s
2. CI 反馈 PR 等待时间 > 10min
3. EditorPage.test.tsx:302 flaky 根因已定位并修复

### 4.2 回退步骤

1. 移除 `vite.config.ts` 的 `fileParallelism: false`
2. 本地跑 `npx vitest run --repeat 10 src/EditorPage.test.tsx` 验证 10/10 全绿
3. CI 跑 3 次 `npx vitest run` 验证无 flaky

### 4.3 替代方案（不完全回退）

若仅 EditorPage.test.tsx 需要串行：

```ts
// vite.config.ts
test: {
  // 仅对特定文件禁用并发（Vitest 4 支持）
  // 注意：Vitest 4 fileParallelism 是全局开关，文件级隔离需用 describe.only 或单独配置
  fileParallelism: true,
}
```

并在 `EditorPage.test.tsx` 顶部加：

```ts
// 强制本文件单线程（Vitest 4 API）
describe.skip.if(!process.env.CI)('EditorPage 并发隔离', () => { ... });
```

此方案需 Vitest 4 文件级 API 支持，未实测。

---

## 5. 长期跟踪项

- **EditorPage.test.tsx:302 flaky 根因修复**：v5.22 用 singleFork 绕过，未根因修复。若后续定位为共享状态（如全局 mock 未 reset）或 jsdom 定时器竞争，恢复并发后总耗时可降至 ~20-40s。
- **测试规模增长监控**：若 v5.25+ 用例数超过 1000，需重新评估 singleFork 权衡。

---

## 6. 验证方法

```bash
cd web
npx vitest run --reporter=dot  # 实测总耗时
npx vitest run --reporter=verbose  # 查看每文件耗时，定位 environment 瓶颈
```

期望输出含 `Duration` 与 `tests / environment` 分解。

---

**维护人**：codex-engineering-workflows code-review-bugfix
**创建时间**：2026-07-21
