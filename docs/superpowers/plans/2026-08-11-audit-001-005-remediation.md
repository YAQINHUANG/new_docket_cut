# AUDIT-001～005 整改实施计划

**修订历史:**

- V1 (2026-08-11): 按五个已冻结 GitHub Issue 拆分 Source 生命周期、LLM 计划校验、SQLite 迁移、Origin 防护和 LLM 错误隔离的 TDD 整改任务。
- V2 (2026-08-11): 根据三路独立对抗审核收窄 Source 复制范围，补充必需 schema 完整性门禁、Origin 判定边界和最小 provider 错误隔离策略。
- V3 (2026-08-11): 根据最终代码复审补充复制/删除生命周期串行、历史跨项目引用删除防线、provider 固定错误分类及对应回归。
- V4 (2026-08-13): 继续收口 AUDIT-001：orphan 列表与最终删除统一检查所有项目的 clip 引用；临时 SQLite/DataDir 真实 HTTP 回归确认跨项目历史引用返回 409 且五类文件保留。

> **执行约束：** 本计划处于审核后提交模式。完成代码、测试、独立代码审核和本地验收后停止；未经用户另行批准，不 commit、不 push。

**目标：** 在不改变现有产品功能和客户端协议的前提下，关闭 Issues #1～#5 已冻结的五个根因，并用临时 SQLite、临时 DataDir、隔离 HTTP 服务和现有测试证明修复有效。

**架构：** 保持现有 Store、Gin API 和 LLM Client 分层。项目复制在同一 SQLite 事务内复制 Source 所有权；Store.Open 将必需 schema 与可选索引迁移分级；所有 provider 的计划输出在进入 `pending` 前经过同一业务校验；不可信 LLM body 在 provider 边界被丢弃；所有 unsafe HTTP 请求在业务 handler 前经过统一 Origin gate。

**技术栈：** Go 1.26、Gin、modernc SQLite、httptest、临时 DataDir、PowerShell/curl。

## 全局约束

- 基线为 `main@f3f4fbc66d91faf8eef74b1c5e31f7e245eac384`；实施前五个 Issue 必须保持 `【已冻结】`。
- 每个切片执行 RED → 确认失败原因 → 最小 GREEN → 定向回归；不得先改生产代码。
- 不访问真实 NAS/fnOS/生产环境，不删除用户媒体，不改变 Cookie 模式、WebSocket Origin 契约或前端交互。
- 不把 `不能 apply` 当成 `不能进入 pending`；非法 LLM 计划必须在写入 `pending` 前失败。
- 错误响应不得泄露模型原始 body、URL、路径或 Secret；测试 marker 不含 URL/path。
- SQLite 必需 table/column 迁移失败必须阻止 `Store.Open` 成功；可选索引失败只记录日志。
- 修改保持外科式范围，不做无关重构；正式 Markdown 同步修订历史并通过 markdownlint。
- 五个共享文件的切片顺序执行，推荐顺序为 #3 → #1 → #5 → #2 → #4；不得由多个写 Agent 并行修改同一工作树。

## 文件边界

### 预计修改

- `internal/store/store.go`
- `internal/store/store_test.go`
- `internal/api/api.go`
- `internal/api/api_test.go`
- `internal/api/ai_plan_async_test.go`
- `internal/api/ai_plan_cleanup_test.go`
- `internal/api/cors_test.go` 或新增窄范围 Origin 测试文件
- `internal/llm/llm.go`
- `internal/llm/llm_test.go`
- `docs/PROJECT-STATUS.md`
- 与 `cors_allowed_origins` 现有说明直接相关的配置/设计文档（仅在实现改变其语义时同步）

### 不修改

- `web/src`、Android/Capacitor 客户端、Cookie 属性、WebSocket OriginPatterns。
- 数据库 schema 版本体系、AI apply 的 207/skip 兼容策略、真实 NAS/fnOS 配置。

## Task 1：AUDIT-001 Source 生命周期

**根因：** `DuplicateProjectData` 复制 clip 时复用原 `source_id`，却不为目标项目复制 Source 行；删除源项目后，目标 clip 悬空且共享物理文件会被回收。

- [x] 在 Store/API 测试中创建 A、一个完整 Source、多个引用该 Source 的 clips，复制 B；断言当前 B 没有独立 Source 或 clip 仍指向 A Source，先取得 RED。
- [x] 只收集 A 的 clips 实际引用且归属 A 的 Source；在 `DuplicateProjectData` 的同一事务内按被引用 Source 一对一插入目标 Source，复制全部元数据和五个物理路径字段，建立 `oldSourceID -> newSourceID` 映射。同一 Source 被多个 clips 引用时只复制一次，不扩展到未引用素材。
- [x] 插入目标 clips 时必须使用映射后的 Source ID；引用的 Source 不存在时返回错误并回滚，不得复制悬空依赖。
- [x] 不调用当前使用 `s.db` 的 `DuplicateSourceToProject` 嵌套到事务中，避免破坏原子性或单连接死锁。
- [x] 提取仅封装 Source 列清单的最小私有插入 helper，供事务与现有单 Source 复制共用，避免两处字段漂移。
- [x] 补真实删除链路测试：删除 A 后，B 的 `ListSources` 可解析，clip 不悬空，`Path / ProxyPath / Proxy480 / WaveformPath / StripDir` 仍存在，`CountSourcesByPath` 能看到 B 的独立 Source 依赖。
- [x] 最终复审补强：复制与删除共用生命周期锁；旧版跨项目 Source 引用使删除 fail-closed 返回 409，不自动迁移或删除媒体。

**定向门禁：**

~~~powershell
go test -tags test ./internal/store ./internal/api -run 'TestDuplicateProject.*Source|TestDeleteProject.*SharedSource' -count=1
~~~

## Task 2：AUDIT-003 必需迁移 fail-closed

**根因：** `execIgnoreErr` 和无返回值的 `ensureColumn` 吞掉必需 table/column DDL 错误，导致 Store 和服务在不完整 schema 上继续运行。

- [x] 用真实临时 SQLite 预建基础表和同名 `ai_plans` view，使 `ALTER TABLE ai_plans ADD COLUMN last_error ...` 失败；断言当前 `Store.Open` 错误地返回成功，先取得 RED。
- [x] 将必需 table、必需 column 和数据正确性迁移改为返回带上下文的错误并由 `Open` 立即返回；确保失败路径关闭 DB。
- [x] 保留 `CREATE/DROP INDEX` 为可选优化：失败只记录日志，不阻止启动；不得把所有 DDL 一刀切为 fatal。
- [x] 增加最小 required-schema 门禁，确认必需对象确为 table 且当前必需列可查询；防止 `CREATE TABLE IF NOT EXISTS` 遇到同名 view 时 no-op 后假成功。
- [x] 补空库首次 Open、同库重复 Open、可选索引异常降级的回归测试。
- [x] 用临时服务进程复验：故障库下 `Store.Open` 非 nil error，服务不得开始监听；记录具体 SQL/SQLite error。

**定向门禁：**

~~~powershell
go test -tags test ./internal/store -run 'TestOpen.*Migration|TestDropIndexIdempotent' -count=1
~~~

## Task 3：AUDIT-002 provider 无关的计划校验

**根因：** 当前业务 validator 只在 Ollama client 内调用；Cloud/Hybrid 输出可绕过验证并被 API 写为 `pending`。

- [x] 在 API 异步状态机测试中用 mock Client 分别返回 wrong version、unknown action、unknown clip_id、split 越界、speed 越界和 101 items；断言当前会进入 `pending`，先取得 RED。
- [x] 将现有 validator 暴露为 `llm.ValidatePlanOutput`，保留 legacy `clip_index` 到当前 clip 的兼容解析。
- [x] `runAIPlanGeneration` 在任意 provider `GeneratePlan` 成功后、marshal 和 `pending` 写入前统一调用 validator；失败写 `failed`、空 `plan_json` 和固定安全错误。
- [x] 保留 shutdown/cancel 的现有不落库语义；不改变 apply 层的 207/skip 后置防线。
- [x] 更新仅测试异步 202 的旧 fixture，使其产生合法计划；不得弱化原断言。
- [x] 补合法 Cloud/Hybrid/Ollama 及合法 legacy `clip_index` 可进入 `pending` 的回归。

**定向门禁：**

~~~powershell
go test -tags test ./internal/llm ./internal/api -run 'TestValidatePlanOutput|TestGenerateAIPlan.*Invalid|TestGenerateAIPlanReturns202Immediately' -count=1
~~~

## Task 4：AUDIT-005 LLM 错误隔离

**根因：** Cloud non-2xx body 和 Ollama 200 JSON `error` 被拼入 error，经重试包装、截断和现有 sanitizer 后仍可进入 `ai_plans.last_error` 与状态 API。

- [x] Cloud mock 502 普通文本/JSON body 含 `RAW_MARKER_9F3A`；Ollama 分别覆盖 non-2xx body 与 200 JSON `error`，先证明 Cloud 与 Ollama JSON error marker 可传播。
- [x] Cloud non-2xx 只保留 provider 和 status code，不拼接 response body；Ollama non-2xx 继续只保留 status code，Ollama JSON `error` 改为固定安全错误。保留现有重试包装，不引入跨包错误类型体系。
- [x] 不在 Store 或状态 API 全局抹除全部错误；隔离在外部 provider 响应进入内部错误链的边界完成。
- [x] 通过 SQL、full status API、light status API 断言 marker 均不存在，同时保留固定 provider、失败类别、status code 和重试分类。

**定向门禁：**

~~~powershell
go test -tags test ./internal/llm ./internal/api -run 'Test.*Error.*Isolation|Test.*Marker|Test.*Non2xx' -count=1
~~~

## Task 5：AUDIT-004 unsafe request Origin gate

**根因：** 现有 CORS 中间件只控制响应头；非白名单 Origin 的 simple unsafe request 仍会进入携带 Cookie 的业务 handler。

- [x] 先补中间件单测：evil/null/malformed/multiple Origin 的 POST 必须 403 且 handler 计数为 0；当前行为先取得 RED。
- [x] 新增统一 unsafe-request Origin 中间件并在业务路由前注册。仅 `GET/HEAD/OPTIONS` 视为 safe，其他方法默认 unsafe。
- [x] unsafe request 的允许规则：显式 allowlist 精确匹配；同源 PWA Origin 匹配请求 scheme/host；无 Origin 且无 `Sec-Fetch-Site: cross-site` 的受控非浏览器客户端继续允许。
- [x] 拒绝非白名单跨站 Origin、`null`、非法/多个 Origin，以及无 Origin 但 `Sec-Fetch-Site: cross-site`；固定返回 403，不回显 Origin/Cookie，不调用 handler。
- [x] Origin gate 设置 `Vary: Origin, Sec-Fetch-Site`；不信任任意 `X-Forwarded-Proto`，显式 allowlist 优先于 Fetch Metadata，避免误拒绝 `https://localhost` 原生 WebView。
- [x] 保持合法 `https://localhost` CORS、PWA 同源、OPTIONS 204、safe GET、无 Origin PowerShell/curl 与 WebSocket GET/独立 OriginPatterns 兼容。
- [x] 补副作用集成测试：合法 session cookie + evil Origin 调用 cleanup-ai-plans 返回 403、无 ACAO、记录仍存在；合法 Origin 随后可执行删除。
- [x] 若 `cors_allowed_origins` 的安全含义因实现发生变化，同步最窄配置/设计文档并追加修订历史。

**定向门禁：**

~~~powershell
go test -tags test ./internal/api -run 'TestUnsafeRequestOrigin|TestCleanupAIPlansRejectsUnknownOrigin|TestCORS' -count=1
~~~

## Task 6：独立代码审核、整改与本地验收

- [x] 对五个切片做独立代码审核，重点尝试推翻：事务原子性、迁移分级、validator 放置、错误 marker 全链路、handler 是否真正未执行。
- [x] 整改审查发现并重新执行全部定向测试。
- [x] 使用临时 SQLite/DataDir/隔离 HTTP 服务复验 #1、#3、#4；使用 Cloud/Ollama mock 复验 #2、#5。
- [x] 执行 Go 全量门禁：

~~~powershell
go test -tags test ./... -short -count=1 -timeout 300s
go vet -tags test ./...
staticcheck -tags test ./...
~~~

- [x] 前端完整回归、TypeScript 检查和生产 build 已执行并通过。
- [x] 对 4 个改动 Markdown 执行定向 markdownlint，并更新 `docs/PROJECT-STATUS.md` 的动态事实和修订历史。
- [x] 复核 `git diff --check`、工作树和 Issue 验收条件；输出完成报告后停止，不 commit、不 push、不关闭 Issue。

### 本地验收证据

- Go：`go test -tags test ./... -short -count=1 -timeout 300s`、`go vet -tags test ./...`、`staticcheck -tags test ./...` 全部通过。
- 前端：Vitest 43 个文件、901 项测试通过；`tsc -b` 与 `npm run build` 通过。
- SQLite 故障服务：`ALTER TABLE ai_plans ADD COLUMN last_error ...` 返回 `Cannot add a column to a view (1)`；进程退出码 1，`/health` 未监听。
- Markdown：`markdownlint-cli2 v0.23.2` 定向检查 4 个文件，0 issue。
- 独立最终复审：AUDIT-001～005 均为 0 P0 / 0 P1；复审整改后的 LLM/Store/Origin 范围可进入本地验收。

## 对抗性计划自审

- #1 不能只修改 cleanup 计数；那会保留跨项目 Source 所有权错误。必须复制 Source 行并重映射 clip。
- #2 不能只依赖 apply validator；冻结条件要求非法计划不能进入 `pending`。
- #3 不能把 index 失败升级为全服务不可用，也不能只测试 index；必须真实击穿当前必需 column/table。
- #4 不能以无 ACAO 或浏览器第三方 Cookie 策略替代服务端拒绝；必须证明 handler 未执行。
- #5 不能只依赖当前路径/URL sanitizer；普通 marker 已证明可穿透，必须在 provider 边界丢弃原始 body。
- 不通过扩大到 CSRF token、前端改造、数据库版本框架或全局错误抹除来解决局部冻结问题。
- provider 错误类型保持 `internal/llm` 私有且只输出固定 allowlist；历史数据不自动回填，但删除会 fail-closed。复制全部未引用 Source 仍不纳入本次。
