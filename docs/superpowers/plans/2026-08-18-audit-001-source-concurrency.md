# AUDIT-001 Source 删除与新引用并发收口计划

**修订历史:**

- V1 (2026-08-18): 针对 `d0ce7fa` 遗留的 Source 删除与 clip/Source copy 新建并发竞态，制定最小生命周期锁、事务校验和确定性交错测试计划。
- V2 (2026-08-18): 根据独立计划审核补充 callback 锁边界、Store 直接写入口、事务前置校验、历史快照兼容和所有 Source 删除入口。
- V3 (2026-08-18): 明确 `DeleteSource` 也必须全局 fail-closed，并固定删除前 Source 快照传入 cleanup callback 的顺序。

> **执行约束：** 本计划属于三级风险的审核后提交模式。先用确定性测试取得 RED，再实施最小 GREEN；完成定向/全量门禁、临时 Runtime 和独立代码审核后停止。除非用户另行授权，不 commit、不 push、不关闭 Issue。

## 目标与边界

本轮只收口 Issue #1 / AUDIT-001 的 Source 生命周期并发缺口：Source 删除与 clip 新引用、跨项目 Source 浅拷贝必须具有统一的 Store 生命周期边界，任何合法交错都不得产生悬空 clip、失效 Source 副本或误删共享媒体。

不修改 #2～#5 的设计，不增加 Source 外键或迁移，不自动修复历史坏数据，不访问真实 NAS/fnOS/生产环境，不把 Redroid 当实体设备验收。

## 当前根因

- `DeleteOrphanSource` 目前不持有 `Store.mu`，API 在 DB 删除后才清理五类物理路径。
- `appendClip` 在锁外读取并校验 Source，随后才进入 `WithLock` 写入快照；因此 Source 可在校验与写入之间被删除。
- `DuplicateSourceToProject` 已持有 `Store.mu`，但 orphan 删除未进入同一边界；读到 Source 元数据后可被删除并清理共享路径。
- `ReplaceClipsTx` 的直接 INSERT/UPDATE 缺少 Source 存在性与当前项目 ownership 的提交时校验。

## 设计不变量

1. 只要任一存活 clip 引用 `source_id`，Source 删除必须 fail-closed。
2. clip 新建或改变 `source_id` 的事务提交时，Source 必须仍存在且属于当前项目；Source 不存在或归属不符时整笔事务回滚。校验使用传入的 `*sql.Tx`，不在活动事务内抢占 `Store.db` 的另一条连接。
3. `DeleteOrphanSource` 与 `DuplicateSourceToProject` 共用现有 `Store.mu`；不新增第二把生命周期锁，不在 `WithLock` 内重入同一把 `sync.Mutex`。
4. orphan DB 删除成功后，五类路径 cleanup 在 Store 提供的生命周期 callback 内完成；callback 使用删除锁内重新读取的当前 Source 路径，删除未成功时绝不 cleanup。
5. `DeleteProject`、`DuplicateProjectData` 已使用同一 Store 生命周期锁，继续保持；`DeleteSourceIfUnreferenced` 纳入同一锁，避免补偿删除制造新悬空引用。
6. 旧历史快照若要恢复不存在或不属于当前项目的 SourceID，事务 fail-closed 并回滚，不自动迁移或重新写出悬空 clip；合法旧快照仍可正常 undo/redo。

## RED 设计

### RED-1：orphan delete vs AppendClip

在临时 SQLite 中创建 A、Source S（无 clip）。用 channel hook 暂停 `AppendClipWithFPS` 在 Source 校验后、写入提交前；此时调用真实 Store `DeleteOrphanSource(S,A)`，再放行 append。基线应稳定暴露 dangling 终态（clip 存在而 Source 不存在）或等价错误；测试固定检查 Source、clip/source_id 和错误返回。GREEN 时 append 持有同一 Store 生命周期锁，DELETE 必须等待并在 append 提交后返回 `deleted=false`。

### RED-2：orphan delete vs DuplicateSourceToProject

在临时 Store/DataDir 中创建 A.Source S、目标 B 和五类共享文件。用 hook 暂停 `DuplicateSourceToProject` 在读取 S 后、插入 B Source 前；调用真实 `DeleteOrphanSource(S,A)`，再放行复制。基线应稳定允许删除并随后生成 B Source 指向已清理路径，或等价生命周期破坏；测试检查 B Source、五类文件和错误返回。

测试 hook 默认 nil，仅用于固定竞态窗口；不得改变生产默认行为，不使用 `time.Sleep` 猜调度。

## 最小 GREEN 方案

1. 在 Store 中抽取 `deleteOrphanSourceLocked`；公共 `DeleteOrphanSource` 获取 `Store.mu`，并增加由 Store 自己获取锁、接收 cleanup callback 的 `DeleteOrphanSourceWithCleanup`，避免 API `WithLock` 重入不可重入的 `sync.Mutex`。callback 在锁内重新读取 Source、执行带全局 `NOT EXISTS` 的 DELETE 后运行现有 `cleanupSourceFiles`。
2. 保持 `DuplicateSourceToProject` 现有 `Store.mu` 和读→写原子区；新增 hook 仅用于测试。
3. 将 `appendClip` 的 Source 获取、ready/duration/ownership 校验移到现有 `WithLock` 内，确保检查与 `PushHistoryAndReplaceTx` 同一临界区。
4. `AppendClipWithFPS` 使用同一 Store 生命周期锁，并在真正 INSERT 前检查 Source 存在与项目归属；增加 hook 仅用于确定性测试，默认 nil。
5. `ReplaceClipsTx` 在删除旧 clips 前，使用传入 `tx` 预校验全部输入 Source 的存在和当前项目 ownership；新插入或 `source_id` 变化的写语句再带 `EXISTS(source.id, project_id)` 条件，受影响行数不为 1 时返回错误，使 PushHistory/undo/redo/AI apply 整体回滚。已有测试 fixture 改为创建合法 Source；历史跨项目/缺失 Source 场景改用显式 legacy SQL 注入，不能放宽生产不变量。
6. `DeleteSourceIfUnreferenced` 和公开 `DeleteSource` 获取同一 Store 生命周期锁，并使用全局 `NOT EXISTS`；二者均不执行物理文件 cleanup。`rg` 确认 `DeleteSource` 当前无生产调用，但仍按公开删除入口 fail-closed，不靠“暂无调用”放宽不变量。

## 回归与验收

- Store：两个并发测试、历史跨项目 orphan list/delete、普通 orphan 删除、DuplicateProjectData/DeleteProject、shared five paths、事务 rollback、undo/redo。
- API：真实 handler 的 orphan list/delete、append source ownership、paste/replace/AI apply 和 cleanup 五路径保护；验证 API orphan delete 不死锁且 callback 使用当前路径快照。
- 定向门禁：`go test -tags test ./internal/store -count=1`、`go test -tags test ./internal/api -count=1`。
- 全量门禁：`go test -tags test ./... -short -count=1 -timeout 300s`、`go vet -tags test ./...`、`staticcheck -tags test ./...`、前端 Vitest/tsc/build、`git diff --check`、适用 Markdownlint。
- Runtime：临时 SQLite + 临时 DataDir + 真实 Store/API；记录 DB Source/clip/source_id、ownership、HTTP status 和 `Path`/`ProxyPath`/`Proxy480`/`WaveformPath`/`StripDir` 五类路径。
- 同步并复核 CodeGraph；独立代码审核攻击锁重入、TOCTOU、cleanup 窗口、所有 Source 删除入口和普通 orphan 可删除性。
- `DeleteProject`/`DuplicateProjectData`/`DuplicateSourceToProject` 的既有锁边界保持不变；本轮不把文件删除移出其既有 API 语义，若代码审核发现项目删除 cleanup 仍可形成同根因竞态则停止并单独报告，不偷偷扩大范围。

## 非目标与停止条件

不添加 FK/schema migration，不扩大 #2～#5，不自动关闭 Issue #1，不 merge main。完成本地验收和独立代码审核后停止，等待 Web B Fix Review 与 Web A Final Acceptance。
