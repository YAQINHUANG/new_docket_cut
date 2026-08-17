# AUDIT-001 历史跨项目 Source orphan 删除收口计划

**修订历史:**

- V1 (2026-08-13): 针对历史跨项目 Source 引用绕过 orphan 删除保护的问题，制定最小 Store/API 回归与生命周期修复计划。
- V2 (2026-08-13): 根据独立计划审核补充真实 orphan list→delete 链路、五路径文件断言，并收窄并发保证表述。

> **执行约束：** 本计划处于审核后提交模式。完成 RED、最小修复、回归、独立代码审核和本地验收后停止；未经用户另行批准，不 commit、不 push。

**目标：** 在保持现有 Source 复制、项目删除和 API 协议不变的前提下，收口 `OrphanSources` 与 `DeleteOrphanSource` 的跨项目引用缺口。只要任意存活 clip 引用某个 Source，该 Source 就不能被列为 orphan，也不能通过 orphan API 删除。

**架构：** 保持 Store、Gin API 和现有文件清理分层。Store 的 orphan 列表保留当前项目 Source ownership 过滤，同时使用全局 clip 引用判断；最终 DELETE 继续使用单条带 `NOT EXISTS` 条件的 SQL，确保删除时会再次检查当时已存在的全局引用，不依赖列表页结果。API 只有在 DB 行实际删除后才调用现有五路径文件清理。

**技术栈：** Go、modernc SQLite、httptest、临时 SQLite、临时 DataDir 和临时文件。

## 全局约束

- 基线为当前已重新核对的 `codex/audit-001-005-redroid@c09b4cc3b0c021ef6194776b52bad9c205f76691`；`origin/main` 为 `16e853a6ad069c1570e244e92da2ff414cb911e4`。
- 不修改 #2～#5 的设计或实现；不访问真实 NAS/fnOS/生产环境，不删除用户媒体，不关闭 GitHub Issue。
- 先只改测试取得 RED，再改生产代码取得 GREEN；禁止用测试绕过失败。
- 保持 `source.id = ? AND source.project_id = 当前项目` 的 ownership 边界；全局引用检查只决定是否可删除，不改变归属。
- Source DB 删除失败或被引用时不得调用 `cleanupSourceFiles`；不自动迁移历史坏数据。
- 代码和文档保持外科式修改；正式 Markdown 追加修订历史；完成后同步 CodeGraph。

## 文件边界

### 预计修改

- `internal/store/store.go`
- `internal/store/store_test.go`
- `internal/api/api_test.go`
- `docs/PROJECT-STATUS.md`
- `docs/superpowers/plans/2026-08-11-audit-001-005-remediation.md`

### 不修改

- `internal/api/api.go`（除非测试证明现有 API 层存在独立缺口）
- #2～#5 相关实现、前端、Android、Cookie、WebSocket 和数据库 schema 版本体系。

## 任务 1：RED

- 新增/调整 Store 测试：A 拥有 Source S，B 的 clip 引用 S，断言 `OrphanSources(A)` 不返回 S。
- 新增 Store 删除测试：同一历史数据调用 `DeleteOrphanSource(S,A)` 返回 `deleted=false`，Source、B clip 和 SourceID 保持不变。
- 新增真实 HTTP handler 测试：临时 DataDir 下建立 Source 五类文件和跨项目 clip，先 GET `/api/storage?project_id=A` 断言 S 不在 orphan 列表，再 DELETE `/api/projects/:id/orphans/:sid` 断言 HTTP 409，同时锁定 Source、B clip 和五类文件均保留；基线代码应稳定违反这些契约而取得 RED。

## 任务 2：最小 GREEN

- 将 `OrphanSources` 的引用判断改为全局 `clips.source_id`，保留 `sources.project_id = ?`。
- 将 `DeleteOrphanSource` 的最终原子 DELETE 改为全局 `NOT EXISTS` 引用判断，保留 Source ownership 条件。
- 不重复实现引用计数，不修改已全局化的 `GetSourceRefCount`、`DeleteSourceIfUnreferenced` 和 `CountSourcesByPath`。

## 任务 3：验证与审查

- 定向 Store/API 测试先 GREEN，再执行 `go test -tags test ./internal/store ./internal/api ./internal/llm -count=1`。
- 执行全量 Go、前端 Vitest/tsc/build、`git diff --check` 和适用 Markdownlint；实际未运行的门禁如实记录。
- 用临时 SQLite/DataDir 和真实 httptest handler 验证 orphan list、orphan delete、Source 行、B clip 和 `Path`/`ProxyPath`/`Proxy480`/`WaveformPath`/`StripDir` 五类文件。
- 独立审核检查全局引用、ownership、TOCTOU、DB 删除后才清理文件、其他 Source 删除入口和复制回归；不自动启动新的泛化审核。
- 本轮保证的是列表及最终删除时对当时已存在的全局引用 fail-closed；clips 表当前无 Source 外键，若并发在 Source 删除提交后再写入 clip，不能由本条 SQL 单独覆盖，该边界在报告中明确记录，不扩大为新架构任务。
- 本轮未修改 Android/Web/Origin/Cookie；Redroid 记录为未运行，不将历史结果冒充当前 SHA 验证。

## 停止条件

本地验收和独立代码审核完成后立即停止，保持审核后提交模式；不 commit、不 push、不关闭 Issue。
