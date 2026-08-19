# AUDIT-006 导入任务生命周期收口计划

**修订历史:**

- V1 (2026-08-20): 基于网页 A/B 方案和当前 `b493bcab4d46c1aec866aed38e832fa9245ed85f` 源码事实，冻结第一切片的本地实施边界。
- V2 (2026-08-20): 根据独立对抗复核结果拆分 A0～A3；补充项目原子建源、删除快照时序、任务 manifest、子协程收敛和存储生命周期要求，撤销“当前切片已冻结”的结论。
- V3 (2026-08-20): 根据独立代码复核补充 admission finalizer 等待、取消与最终 CAS 线性化、重链任务目录归属、跨重启发布标识和目标碰撞拒绝约束。
- V4 (2026-08-20): 根据修复后复审补充 Store 感知的启动扫描，回收发布后、最终 CAS 前崩溃留下的未引用 `*-import-*` 受管产物。
- V5 (2026-08-20): 根据相对 `data_dir` 回归发现，启动扫描同时按规范化绝对路径和配置路径查询 Source 引用，避免误删相对路径归属的产物。

## 1. 任务与风险

- 问题：Source 或 Project 删除后，已排队的异步导入仍可能继续运行、写入文件并发布 `ready`；普通 Source 更新忽略 `RowsAffected=0`。
- 风险等级：三级，涉及 SQLite 迁移、并发、后台进程、文件归属和删除语义。
- 基线：`codex/audit-001-005-redroid@b493bcab4d46c1aec866aed38e832fa9245ed85f`。
- 工作模式：连续工作模式，仅在本计划冻结范围内推进；不自动进入未批准的新阶段。

## 2. 目标与不变量

1. 每个普通导入任务绑定 Source 的当前导入代次；Source 删除或 Project 删除后，旧任务不能提交 `ready` 或其他终态。
2. 删除入口先取消并等待已登记的任务；等待超时必须 fail-closed，不执行数据库删除。
3. 内容 hash、Probe、FFmpeg/FFprobe 和后续阶段共享任务取消上下文；取消后不再产生新的阶段进度。
4. 任务产物在最终 CAS 提交前写入任务独立目录；任务取消、代次失效或提交失败时清理自身未归属产物。
5. `UpdateSourceProxy`、`UpdateSourceMeta` 及导入专用 CAS 更新都必须区分真实更新和零行更新；目标 Source 不存在不能返回成功。
6. 删除后，旧任务的任何延迟回调只能得到陈旧结果或 `sql.ErrNoRows`，不能覆盖新 Source、Project 或同 ID 复用后的状态。

## 3. 本轮范围

独立复核结论为 `REQUEST CHANGES`。当前 WIP 只能作为中间实现，不能直接标记为完成；本轮按以下顺序收口：

- A0：Store 生命周期与迁移；
- A1：任务 admission、子协程和取消闭合；
- A2：普通导入任务产物、归属和 CAS；
- A3：Project/Source 删除入口和删除后快照。

### 3.1 必须修改

- `internal/store/store.go`：增加 `sources.import_generation` 必需迁移；导入建源原子确认 Project 存在；增加读取代次和按 Source/Project/代次的 CAS 更新接口；修复普通 Source 更新的零行语义。
- `internal/api/api.go`：增加导入任务登记、可证明的 admission/finalizer、子协程等待和取消；把 content hash 与处理阶段接入任务 context；普通导入使用代次 CAS；删除 Source/Project 前取消并等待；阶段进度仅由当前任务发布；任务产物使用 manifest 和受管理的最终路径。
- `internal/api/staging.go`：补充任务目录和 Store 感知的受管导入产物启动恢复清理边界，不扫描用户媒体或仍被 Source 引用的文件。
- `internal/store/import_lifecycle_test.go`：锁定代次迁移、旧库迁移、Project 原子建源、CAS、删除后的陈旧更新和零行错误。
- `internal/api/import_lifecycle_test.go`：锁定任务登记/取消/等待、admission 失败、hash 子协程收敛、删除前等待、任务取消后的无 `ready` 终态和任务产物清理。

### 3.2 非目标

- 不修改 Source 外键、历史坏数据修复、项目复制/clip remap、导出任务生命周期或整个 jobs 队列架构；仅为导入调度增加可观测的 admission/finalizer 结果。
- 不修改 FFmpeg 参数、媒体编码策略和前端协议字段；只保持现有阶段字段，并阻止陈旧任务发布。
- 不访问真实 NAS、fnOS、生产服务、真实账号、证书或密钥。
- 不直接实施网页方案 Plan B 的全局锁外异步 cleanup。当前 cleanup callback 仍有路径引用检查和删除响应语义；把它移出 `Store.mu` 需要另一个带路径复用/TOCTOU 证明的三级切片。
- 不把未完成任务交给普通存储转移；重链和普通导入均先写任务目录，成功后发布到现有 proxy/strip/waveform 目录。
- 不更新 `PROJECT-STATUS.md` 的阶段状态，直到实现、审核、测试和 Git 交接事实全部确定。

## 4. 设计约束

### 4.1 代次与 CAS

`import_generation` 使用 `INTEGER NOT NULL DEFAULT 1`，只通过针对性 SQL 读取和更新，不把字段加入所有历史 `Source` 扫描，减少迁移面和重复 Scan 修改。任务登记时读取 `(source_id, project_id, generation)`；导入最终写入使用 `WHERE id=? AND project_id=? AND import_generation=?`，受影响行数必须为 1。

Source 删除和 Project 删除会使对应行消失，陈旧任务的 CAS 自动失败。若保留 Source 行的失败更新，也必须带同一代次条件；不得以无条件 `UPDATE ... WHERE id=?` 作为导入任务的回退路径。

### 4.2 任务注册与删除时序

任务注册表由 API 层独立 mutex 保护，不复用 `Store.mu`。取消动作只在注册表内取出任务并调用 cancel，随后在锁外等待；不能持有 `Store.mu` 等待任务，因为任务最终 CAS 需要访问 Store。

删除 handler 的顺序固定为：鉴权 → 获取生命周期锁 → 取消/等待任务 → 重新读取最新 Source/Export 快照 → Store 删除 → 物理 cleanup。等待超时或任务无法收敛时保留 Source/Project，不返回成功。

### 4.3 产物归属

普通导入使用任务唯一 staging 根目录生成 proxy、strip 和 waveform；最终代次 CAS 成功前不得把 staging 路径写成长期归属资产。提交时必须有明确的 manifest 和受管理的最终路径，陈旧/取消任务清理 manifest 中自身拥有的所有产物。源输入文件不属于任务产物，不能因取消被删除。任务目录必须有启动恢复清理、统计/转移边界或明确不进入这些生命周期的证据。

重链任务与普通导入一样写入任务独立目录，不再把 `*-relink-*` 产物直接写进受管目录；最终发布使用任务目录中的时间戳标识，目标已存在时拒绝覆盖。所有失败、取消、admission 失败和 CAS 失败路径都要清理或保守保留并记录原因。

### 4.4 进度与失败

Probe、proxy、strip、waveform、complete 和 failed 发布前都要检查任务尚存、context 未取消且 Source/Project/代次仍匹配。陈旧任务不发布 `ready`，也不把已删除 Source 写成 `failed`。

## 5. TDD 实施顺序

1. A0 RED→GREEN：Store 旧库迁移、Project 原子建源、代次 CAS、零行更新和 `RelinkSource` 代次自增。
2. A1 RED→GREEN：任务 admission/finalizer、queued 取消、hash 子协程 WaitGroup、context-aware hash 依赖、input 句柄所有权，以及 admission 失败返回前的 finalizer 等待。
3. A2 RED→GREEN：普通导入和重链统一使用 manifest、阶段失败/取消清理、最终路径归属和 generation CAS；最终 CAS 与任务取消必须线性化。
4. A3 RED→GREEN：Project/Source 删除先 cancel/wait 后重取快照；覆盖 timeout 503、重试、迟到建源和锁顺序。
5. 每个切片完成后运行定向测试和独立对抗审查；全部切片通过后再运行 Go 全量短测试、vet、staticcheck、`git diff --check` 和 CodeGraph。

## 6. 验收标准

- Source 在 Probe 阻塞期间删除：删除前任务被取消并收敛；放行后无 `ready`、无任务归属 proxy/strip/waveform；HTTP 不在等待超时前返回成功。
- FFmpeg 阶段删除 Source：FFmpeg 收到取消，任务不提交元数据，临时产物可清理；既有 Source 删除的跨项目引用保护保持有效。
- Project 删除：该 Project 的所有已登记导入任务均取消并等待，等待后重新取得 Source/Export 快照；旧任务不能写入已删除 Project 的 Source 或发布 ready。
- 删除后新增任务或未登记旧任务：代次/Project 条件使最终 CAS 失败，且不会以无条件更新回退。
- 导入建源：Project 删除完成后，Store 原子建源返回可判定错误，不产生迟到孤儿 Source。
- 任务产物：失败、取消、admission 失败、panic 和 CAS 失败都能按 manifest 收敛；成功产物进入现有 proxy/strip/waveform 生命周期。
- 任务发布：跨重启任务标识不会复用旧发布路径；目标已存在时发布失败且不覆盖旧文件。
- 启动恢复：Store 打开后扫描过期 `*-import-*` 受管产物，按规范化绝对路径和配置路径查询引用；DB 仍引用的路径保留，未引用路径才允许回收。
- 目标 Source 不存在时，普通 `UpdateSourceProxy`/`UpdateSourceMeta` 返回可判定错误；真实更新仍成功。
- 现有普通导入、重链 CAS、QuickHash 去重、上传导入和关闭等待测试不回归。

## 7. 回滚与停止条件

- 回滚边界为本计划新增的迁移、API 任务 registry、导入 context、CAS 和测试文件；不回退基线已有 AUDIT-001 修改。
- 任一必需测试失败、出现新的 P0/P1、发现需要修改冻结架构、需要真实外部环境或发现 Plan B 与当前删除响应契约冲突时停止，不静默扩大当前 A0～A3 范围。
- A0～A3 完成后先完成本地验收和网页复核；Plan B 另行形成设计、独立审核和测试，不从本计划自动延伸。
