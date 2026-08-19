# Source 清理生命周期解耦设计

**修订历史:**

- V1 (2026-08-20): 针对 PR #6 P2 的 `Store.mu` 无界文件 I/O 问题，结合当前 AUDIT-001 共享路径不变量，冻结路径级 lease 与持久化 cleanup manifest 设计。
- V2 (2026-08-20): 明确越界路径和符号链接是受保护终态，不进入自动重试，避免重启或配置变化后误删用户媒体。
- V3 (2026-08-20): 明确相对 `DataDir` 已带配置根前缀的路径直接解析；不带受控根的相对路径不猜测性重定位，按越界路径进入受保护终态。

## 1. 背景与问题

`DeleteOrphanSourceWithCleanup` 当前在 `Store.mu` 内执行 `cleanupSourceFiles`。该 callback 会执行 `CountSourcesByPath`、路径校验和 `os.Remove`/`os.RemoveAll`，在慢盘、NAS 或异常文件系统上可能长时间阻塞无关数据库操作。

不能简单释放 `Store.mu` 后再执行文件清理。若 `CountSourcesByPath` 和物理删除之间有新 Source 注册或复制同一路径，会出现数据库保留路径、物理文件已被删除的共享路径竞态。既有 AUDIT-001 设计已把 Source 删除、Source 浅拷贝和共享物理路径放进同一生命周期边界，本设计必须保持该不变量。

## 2. 目标与不变量

1. Source DB 删除成功后，五类待清理路径必须有持久化 manifest，可在进程崩溃或文件系统失败后重试。
2. `Store.mu` 只保护 Source/Project 的数据库生命周期操作，不跨越无界文件 I/O。
3. 清理线程在 `CountSourcesByPath` 和物理删除之间持有受影响路径的独占 lease。
4. 新 Source 注册、Source 浅拷贝和路径元数据更新在同一路径上必须取得读 lease；无关路径不被阻塞。
5. Source 删除必须先取得路径独占 lease，再取得 `Store.mu`，防止“删除提交后、新引用注册前”的窗口。
6. 多路径 lease 按规范化 key 的稳定顺序获取，禁止锁顺序反转。
7. 共享引用、引用查询或物理删除失败时保守保留文件，manifest 保持可重试状态；越界路径和符号链接只保留并标记受保护终态，不在重启时自动重试。
8. Source 删除成功后不恢复 Source；清理失败只改变 manifest 状态，不伪造物理清理成功。

## 3. 数据模型

新增幂等初始化的 `source_cleanup_jobs` 表，不建立指向 `sources` 的外键，避免 Source 删除时级联丢失 cleanup 记录：

- `id INTEGER PRIMARY KEY AUTOINCREMENT`；
- `source_id INTEGER NOT NULL`；
- `paths_json TEXT NOT NULL`，保存 `{path,is_dir}` 列表；
- `status TEXT NOT NULL`，限定为 `pending|running|completed|failed`；
- `attempts INTEGER NOT NULL DEFAULT 0`；
- `last_error TEXT NOT NULL DEFAULT ''`；
- `created_at TEXT NOT NULL`；
- `updated_at TEXT NOT NULL`。

Source 删除和 manifest 插入必须在同一 SQLite 事务内完成。manifest 插入失败时回滚 Source 删除，不能出现无记录孤儿路径。

## 4. 路径级 lease

Store 增加进程内路径 lease 管理器：

- key 使用清理后的绝对路径；Windows 下统一大小写；路径不存在时不依赖 `EvalSymlinks`；
- 每个 key 对应可读写锁和引用计数；
- 读 lease 保护路径注册/更新的短时 DB 操作；
- 写 lease 保护 cleanup manifest 的引用检查和物理清理；
- 多路径按排序后的 key 集合获取；
- release 必须幂等，引用计数归零后移除 key，避免长期内存增长。

涉及两把锁的操作统一遵守：

`path lease → Store.mu → DB 操作 → 释放 Store.mu → 必要时继续持有 path lease 做文件 I/O → release path lease`

禁止反向的 `Store.mu → 等待 path lease`。

## 5. 删除与恢复流程

### 5.1 Orphan Source 删除

1. 读取候选 Source 的当前五类路径。
2. 取得五类路径的写 lease。
3. 取得 `Store.mu`，重新读取 Source 并验证 project、clip 引用和路径快照仍匹配。
4. 在同一事务内插入 cleanup manifest 并删除 Source。
5. 提交事务后立即释放 `Store.mu`，但继续持有路径写 lease。
6. 执行路径归属校验、`CountSourcesByPath` 和物理删除。
7. 全部完成则标记 manifest `completed`；任一步失败则标记 `failed` 并保留路径。
8. 释放路径写 lease。

### 5.2 Project 删除

Project 删除会批量删除 Source，也必须为其五类路径生成 manifest，并使用同一套 lease。否则只修 orphan 删除仍会留下同根因竞态。

### 5.3 启动恢复

Store 打开并完成 schema 初始化后，读取 `pending|failed|running` manifest：

- 将遗留 `running` 重新归类为 `pending`；
- 按 manifest 路径取得写 lease；
- 重新查询所有 Source 路径引用；
- 仍有引用的路径保留并记录原因；
- 无引用的路径按 allowlist、符号链接和文件类型规则清理；
- 更新状态和 attempts；
- 不因为单个 manifest 失败阻断服务启动，但必须输出可诊断日志。

## 6. 路径注册入口

以下入口必须接入读 lease，且先取得 path lease 再进入需要 `Store.mu` 的路径：

- `CreateSource`、`CreateSourceWithQuickHash`；
- `DuplicateSourceToProject`、`DuplicateProjectData`；
- `UpdateSourceMeta` 及所有 generation/current 变体；
- `UpdateSourceProxy` 及所有 generation/current 变体；
- `UpdateSourceProxyPath`、`UpdateSourceProxy480Path`；
- `UpdateSourceStripDir`、`UpdateSourceWaveformPath`；
- `RelinkSource`；
- `TransferSourcePathsTx`。

已有 AUDIT-006 的任务产物锁、代次 CAS 和取消等待继续保留；本设计不把任务临时目录当作 Source cleanup manifest 的替代品。

## 7. API 与失败语义

`cleanupSourceFiles` 改为返回结构化结果，至少区分：

- 完整清理；
- 路径仍被引用；
- 路径不在 allowlist；
- 查询失败；
- 删除失败。

Source 删除成功但文件清理未完成时，API 不恢复 Source；响应必须显式表示 cleanup pending/failed。越界路径或符号链接被安全保留时返回 protected 语义，不能返回无条件的物理清理成功语义，也不能把这类路径留给未来配置变化后的自动删除。

## 8. 测试门禁

必须先 RED 后 GREEN：

1. cleanup 文件 I/O 阻塞时，无关项目 `CreateSource` 能完成；
2. 同一路径 Source 注册在 lease 内等待，清理完成后不会留下错误引用；
3. 新引用已存在时 cleanup 保留文件；
4. `CountSourcesByPath` 失败时保守保留并留下可重试 manifest；
5. `Remove`/`RemoveAll` 失败时 Source 不恢复，manifest 可重试；
6. 进程在 Source 删除提交后、cleanup 前重启时，pending manifest 可恢复；
7. Project 删除和 orphan 删除使用同一 lease 语义；
8. 多路径 lease 乱序请求不会死锁；
9. 既有 AUDIT-001 删除与 Source 浅拷贝交错测试继续通过；
10. AUDIT-006 导入取消、generation CAS、任务产物和 shutdown 回归继续通过。

最终执行：Go 定向测试、Go 全量短测试、vet、staticcheck、必要的竞态测试、Markdownlint、`git diff --check` 和 CodeGraph 同步；真实 NAS、生产盘、真实用户素材和生产服务不作为本地 PASS。

## 9. 非目标

- 不修改 Source ownership、clip remap 或历史坏数据；
- 不自动删除用户媒体；
- 不改变 FFmpeg 参数和前端媒体协议；
- 不使用全局 Store.mu 跨越文件 I/O；
- 不使用一个全局文件锁阻塞所有项目；
- 不提前修改 `PROJECT-STATUS.md`；
- 不自动修改 Issue、PR、远程分支或执行 merge/force-push。
