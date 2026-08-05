# 多维度代码审查报告 v3.2

> 持续审查循环第 3 轮（在 v3.0/v3.1 基础上继续推进）
> 日期：2026-07-09
> 范围：后端 `internal/api/api.go` 并发安全加固（F4-conc）

## 1. 本轮目标

从 v3.1 登记清单中选取并发安全项 **F4-conc** 进行修复：同项目并发编辑的
read→transform→write 临界区未被串行化，存在丢失更新 / 片段状态撕裂风险。

## 2. 测试基线（修复前）

- Go：`go test ./... -short` 全绿（13 包 ok），含 v3.1 新增 6 测试
- 前端：665 测试通过
- `go vet`：仅 pre-existing 测试文件 lint 警告，无新增

## 3. 缺陷详解与修复

### 3.1 F4-conc — 并发读改写未串行化（P1）

**根因**：`editWithHistory` 的流程为 `ListClips`（读）→ `fn`（内存变换）→
`PushHistoryAndReplaceTx`（写）。读与写之间**未持有任何锁**。虽然 `Store.mu`
（`Store.WithLock`）是全局互斥锁，但只有 `group_new` / `group_duplicate` 两个
handler 在外层包裹了 `WithLock`；其余 12 个编辑入口（`split` / `delete` / `move` /
`merge` / `paste` / `speed` / `transform` / `freeze` / `reverse` / `volume` 等）
直接调用 `editWithHistory`，其临界区完全无串行化。

**竞态窗口**（SQLite 已 `SetMaxOpenConns(1)`，但读、写是两次独立操作，非单事务）：

1. T1 `ListClips` → `[A,B]`
2. T2 `ListClips` → `[A,B]`
3. T1 `fn` → `[A,B,C]`（插入 C）
4. T2 `fn` → `[A,B,D]`（插入 D）
5. T1 `PushHistoryAndReplaceTx([A,B,C])`
6. T2 `PushHistoryAndReplaceTx([A,B,D])` → **C 被覆盖丢失**

会话锁（`SessionLocker`）是**软锁**，仅用于多用户协作提示，**不**对同 token 的
并发请求做互斥，因此无法阻止上述竞态。

**修复**：将 `Store.WithLock` 移入 `editWithHistory` 内部，覆盖
`ListClips → fn → PushHistoryAndReplaceTx → ListClips` 整段临界区，使全部 14 个
编辑入口获得一致的串行化语义。同时移除 `group_new` / `group_duplicate` 外层的两处
`WithLock` 包裹——`Store.mu` 为**非可重入**互斥锁，若保留会形成双重加锁死锁。

**验证**：

- `TestEditWithHistoryConcurrentNoLostUpdate`：16 个 goroutine 并发编辑同项目、
  各自把不同片段 `speed` 设为唯一值，结束后断言全部保留。`go test -race` 通过
  （无数据竞争、无丢失更新）。
- 反向验证：临时移除 `editWithHistory` 内的 `WithLock` 重跑该测试 → **15/16 更新丢失、
  测试失败**，证明测试能真实捕获该回归。
- 全量 `go test ./... -short` 绿；`go test -race` 无竞争。

## 4. 本轮新增测试

| 测试 | 类型 | 覆盖 |
|------|------|------|
| TestEditWithHistoryConcurrentNoLostUpdate | 并发集成 | F4-conc 串行化，无丢失更新；`-race` 无竞争 |

## 5. 验证结果（修复后）

- `go test ./... -short`：全绿（13 包 ok），新增 1 测试通过
- `go test ./internal/api/ -race`：无数据竞争
- 前端无改动（665 测试基线）

## 6. 仍登记、留待后续轮次

- F2 AI 计划 `clip_index` 漂移（split 后索引失效）
- F5 上传归属 + 关键帧校验 / 动画一致性
- F9 relink codec 匹配
- F7 快照内存放大
- F10/F11 关键帧范围 + 负时长片段
- B11 前端对抗用例补全

## 7. 结论

第 3 轮修复了并发安全缺陷 F4-conc（P1），将编辑临界区串行化并补充可捕获回归的
并发测试。建议进入第 4 轮，优先处理 F2（AI 计划索引一致性）与 F5（上传归属）。
