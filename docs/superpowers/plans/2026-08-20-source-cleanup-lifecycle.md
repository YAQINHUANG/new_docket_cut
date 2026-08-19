# Source 清理生命周期解耦实施计划

**修订历史:**

- V1 (2026-08-20): 根据 `2026-08-20-source-cleanup-lifecycle-design.md`，冻结路径级 lease、持久化 cleanup manifest 和 Source/Project 删除入口的实现顺序。
- V2 (2026-08-20): 补充 Store/API cleanup 实现文件，并将越界路径与符号链接定义为 protected 终态，避免自动重试删除用户媒体。
- V3 (2026-08-20): 修复相对 `DataDir` artifact 的重复拼接；不带受控根的相对路径按 protected 处理，禁止猜测性映射到 `DataDir`。

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task with verification checkpoints.

**Goal:** 在不持有 `Store.mu` 执行无界文件 I/O 的前提下，完成 Source/Project 物理路径 cleanup，并保持共享路径不误删、失败可重试和进程重启可恢复。

**Architecture:** Source 删除事务先持久化 cleanup manifest，再删除 Source；路径级 lease 在 DB 生命周期操作和物理清理之间提供精确协调。所有 Source 路径注册/更新使用读 lease，cleanup 使用写 lease；`Store.mu` 只覆盖短时数据库临界区。

**Tech Stack:** Go、`database/sql`、SQLite、现有 `internal/api`、现有 `internal/store`、现有 `cleanupSourceFiles` 路径校验。

## Global Constraints

- 保持 AUDIT-006 的任务 registry、generation CAS、任务目录、发布冲突拒绝和启动孤儿产物扫描不变。
- 所有路径删除继续执行 DataDir/ExternalStorageDirs allowlist、符号链接跳过和 `CountSourcesByPath` 保守保护。
- 越界路径和符号链接只保留并标记 protected；不进入启动自动重试，防止配置变化后删除用户媒体。
- 不自动删除用户媒体；Source DB 删除成功后不恢复 Source。
- 不能持有 `Store.mu` 跨越 `os.Remove`、`os.RemoveAll`、NAS 或其他无界文件 I/O。
- 路径 lease 必须按规范化 key 排序获取，release 幂等，不能泄漏 path lock 条目。
- 不修改前端媒体协议、FFmpeg 参数、Issue、PR、远程分支或 `PROJECT-STATUS.md`。
- 每个任务先 RED 再 GREEN；不使用 `git add -A`。

---

### Task 1: Store cleanup manifest schema and path lease manager

**Files:**

- Modify: `internal/store/store.go`
- Test: `internal/store/source_cleanup_test.go`
- Test: `internal/store/store_test.go`

**Interfaces:**

- Produces `SourceCleanupPath`, `SourceCleanupManifest`, `SourcePathLease`。
- Produces `Store.AcquireSourcePathRead(paths []string) *SourcePathLease`。
- Produces `Store.AcquireSourcePathWrite(paths []SourceCleanupPath) *SourcePathLease`。
- Produces `Store.ListPendingSourceCleanup()` and manifest status update methods。

- [ ] **Step 1: Write the schema migration test**

  新建临时 SQLite，调用 `Open`，断言 `source_cleanup_jobs` 存在，包含 `id`、`source_id`、`paths_json`、`status`、`attempts`、`last_error`、`created_at`、`updated_at`；关闭并重新打开后仍可查询。

- [ ] **Step 2: Run the migration test and verify it fails**

  Run:

  ```powershell
  go test -tags test ./internal/store -run '^TestSourceCleanupSchemaIsMigrated$' -count=1 -timeout 60s
  ```

  Expected: FAIL because the table and Store manifest methods do not exist.

- [ ] **Step 3: Add manifest types, idempotent schema creation, and status methods**

  在 `Store` 初始化 schema 后增加 `CREATE TABLE IF NOT EXISTS source_cleanup_jobs (...)`。manifest JSON 只保存路径和 `is_dir`，不保存 Secret、用户可见错误或原始系统输出。查询 pending/failed/running 时把遗留 `running` 作为待恢复记录返回；状态更新使用参数化 SQL 和 `RowsAffected` 检查。

- [ ] **Step 4: Write the path lease tests**

  覆盖：不同路径的读 lease 可以并行；同一路径的写 lease 会阻塞读 lease；多路径乱序获取最终都完成；重复 `Release` 不 panic；所有 lease 释放后 manager 条目回收。

- [ ] **Step 5: Run the lease tests and verify they fail**

  Run:

  ```powershell
  go test -tags test ./internal/store -run '^TestSourcePathLease' -count=1 -timeout 60s
  ```

  Expected: FAIL because the lease manager does not exist.

- [ ] **Step 6: Implement sorted path lease manager**

  使用按规范化路径 key 排序的 per-path `sync.RWMutex` 和引用计数。读 lease 用于 Source 路径注册/更新，写 lease 用于 cleanup。多路径 acquisition 失败或 panic 时按已获取顺序反向释放；`SourcePathLease.Release` 由 `sync.Once` 保护。

- [ ] **Step 7: Run Task 1 tests**

  Run:

  ```powershell
  go test -tags test ./internal/store -run '^(TestSourceCleanupSchemaIsMigrated|TestSourcePathLease)' -count=3 -timeout 120s
  ```

  Expected: PASS。

### Task 2: Atomic orphan deletion and project deletion manifests

**Files:**

- Modify: `internal/store/store.go`
- Test: `internal/store/source_cleanup_test.go`
- Modify: `internal/store/store_test.go`

**Interfaces:**

- Replaces `DeleteOrphanSourceWithCleanup` callback signature with a manifest-returning operation that does not execute callbacks or filesystem I/O。
- Adds a project deletion variant returning all Source cleanup manifests。

- [ ] **Step 1: Write orphan deletion RED tests**

  固定以下交错：cleanup lease 对应的 callback/file gate 阻塞时，`Store.mu` 必须已经释放；不同路径的 `CreateSource` 可以完成；同一路径 Source 注册必须等待。删除提交后重读 Source 必须得到 `sql.ErrNoRows`，manifest 必须为 `pending`。

- [ ] **Step 2: Run the RED tests**

  Run:

  ```powershell
  go test -tags test ./internal/store -run '^(TestDeleteOrphanReturnsCleanupManifest|TestCleanupLeaseDoesNotHoldStoreMutex|TestSamePathRegistrationWaitsForCleanupLease)$' -count=1 -timeout 120s
  ```

  Expected: FAIL because the current callback runs under `Store.mu` and no manifest is persisted.

- [ ] **Step 3: Implement manifest-backed orphan deletion**

  删除流程固定为：读取候选路径 → 取得写 lease → 取得 `Store.mu` → 重读 Source/Project/clip 条件 → 在同一事务插入 manifest 并执行 `DELETE ... NOT EXISTS` → 提交 → 释放 `Store.mu`、保留 lease → 返回 manifest 和 lease。若路径快照在 lease 前后变化，释放并重试；Source 不存在返回可判定错误。

- [ ] **Step 4: Write the project manifest RED tests**

  创建包含两个 Source 的 Project，调用 project deletion variant，断言事务返回两个 manifest，Source 和 Project 均删除，未执行任何文件 I/O；任一 manifest 插入失败时 DB 回滚。

- [ ] **Step 5: Implement project deletion manifest variant**

  在 project delete transaction 中先读取并持久化所有 Source 路径 manifest，再删除 clips/sources/exports/project。保持现有跨项目引用 fail-closed 语义，不改变 `DeleteProject` 的普通 DB-only 调用。

- [ ] **Step 6: Run Task 2 tests**

  Run:

  ```powershell
  go test -tags test ./internal/store -run '^(TestDeleteOrphan|TestCleanupLease|TestDeleteProject.*Cleanup)' -count=3 -timeout 180s
  ```

  Expected: PASS。

### Task 3: Integrate read leases into every Source path writer

**Files:**

- Modify: `internal/store/store.go`
- Modify: `internal/api/api.go`
- Test: `internal/store/source_cleanup_test.go`
- Test: `internal/api/source_cleanup_test.go`

**Interfaces:**

- All path writers acquire read lease before SQL path mutation。
- `TransferSourcePathsTx` owns its Store lock ordering instead of requiring an outer `WithLock` that could invert lease order。

- [ ] **Step 1: Write path writer interleaving tests**

  用 cleanup write lease阻塞以下操作并确认其只在 lease release 后提交：`CreateSource`、`DuplicateSourceToProject`、`UpdateSourceMeta`、`RelinkSource` 和 `TransferSourcePathsTx`。不同路径的 `CreateSource` 必须在 cleanup I/O 阻塞时完成。

- [ ] **Step 2: Run the RED tests**

  Run:

  ```powershell
  go test -tags test ./internal/store -run '^TestSourcePathWriter' -count=1 -timeout 180s
  ```

  Expected: FAIL because path writers do not use the cleanup lease.

- [ ] **Step 3: Add read lease coverage to source creation and duplication**

  `createSource` 先取得新 `path` 的读 lease，再取得 `Store.mu`；`DuplicateSourceToProject` 和 `DuplicateProjectData` 先收集源路径并取得读 lease，再进入原有 DB 临界区。所有重新读取/校验失败路径释放 lease 并返回。

- [ ] **Step 4: Add read lease coverage to metadata, relink, and transfer updates**

  对更新操作锁住旧路径和新路径的并集；`RowsAffected=0` 仍保持现有错误/CAS 语义。Transfer 更新不再由外层先持有 `Store.mu` 再等待 path lease，统一在 Store 内按 path lease → `Store.mu` 顺序执行。

- [ ] **Step 5: Run Task 3 tests**

  Run:

  ```powershell
  go test -tags test ./internal/store -run '^TestSourcePathWriter' -count=3 -timeout 240s
  go test -tags test ./internal/api -run 'OrphanSource|DuplicateSource|StorageTransfer|Relink|Import' -count=1 -timeout 240s
  ```

  Expected: PASS。

### Task 4: Execute manifests outside Store.mu and recover them

**Files:**

- Create: `internal/api/source_cleanup.go`
- Modify: `internal/api/api.go`
- Modify: `cmd/server/main.go`
- Test: `internal/api/source_cleanup_test.go`

**Interfaces:**

- Produces `executeSourceCleanupManifest(st, manifest, dataDir, externalDirs)` with structured result。
- Produces startup recovery for `pending|failed|running` manifests。

- [ ] **Step 1: Write cleanup executor RED tests**

  覆盖引用保留、路径越界保留、符号链接跳过、删除失败保留、manifest 状态更新和相对 `data_dir` 路径匹配。用可控 remove hook 固定 cleanup I/O 窗口，确认 Store DB 写操作可以继续。

- [ ] **Step 2: Implement manifest executor**

  执行器取得 manifest 路径的写 lease后，逐项执行 `CountSourcesByPath`、allowlist/path ownership 校验和 idempotent remove。任何 DB 查询或删除失败都保留路径并返回 failed；不恢复 Source，不吞掉状态更新错误。

- [ ] **Step 3: Update orphan and project API handlers**

  handler 调用 Store manifest operation；在 Store.mu 已释放后执行 cleanup；lease 只在 manifest 状态写回后释放。响应明确区分 DB 删除成功与 cleanup pending，不再通过 Store callback 运行文件 I/O。

- [ ] **Step 4: Add startup recovery and shutdown accounting**

  `store.Open` 后、服务接收请求前恢复 pending manifests；将 `running` 恢复为 `pending`；恢复失败只记录 failed，不阻断服务启动。若新增后台执行器，加入 API shutdown wait，禁止 Store.Close 前仍有 manifest DB 写入。

- [ ] **Step 5: Run Task 4 tests**

  Run:

  ```powershell
  go test -tags test ./internal/api -run '^(TestSourceCleanup|TestDeleteOrphan|TestDeleteProject)' -count=3 -timeout 300s
  ```

  Expected: PASS。

### Task 5: Full verification and independent review

**Files:**

- Modify: `docs/superpowers/specs/2026-08-20-source-cleanup-lifecycle-design.md` only if review finds a design correction。
- Modify: `docs/superpowers/plans/2026-08-20-source-cleanup-lifecycle.md` with a new revision-history entry only when implementation changes the frozen behavior。

- [ ] **Step 1: Run focused race tests**

  Use the sanitized Go/MSYS2 PATH already required by this host and run API/Store cleanup, import lifecycle, duplicate-source and transfer race tests with `-count=3`。

- [ ] **Step 2: Run full local gates**

  ```powershell
  go test -tags test ./... -short -count=1 -timeout 300s
  go vet -tags test ./...
  staticcheck -tags test ./...
  npx.cmd --no-install markdownlint-cli2 docs/superpowers/specs/2026-08-20-source-cleanup-lifecycle-design.md docs/superpowers/plans/2026-08-20-source-cleanup-lifecycle.md
  git diff --check
  codegraph sync
  codegraph status --json
  ```

- [ ] **Step 3: Perform five-axis code review**

  Review lock ordering, path-key normalization, transaction rollback, manifest retry, API response semantics, cleanup error handling, shutdown, symlink/path traversal, and every Source path writer. Do not claim independent PASS if the independent reviewer does not return a conclusion.

- [ ] **Step 4: Preserve external acceptance boundaries**

  Record that real NAS, production disks, real user media, hardware, PR/Issue publication and Web B/Web A acceptance remain separate gates. Do not update `PROJECT-STATUS.md` before the local review and publication decision.
