# v5.19 对抗性安全审核报告

- 审核日期：2026-07-20
- 审核版本：v5.19（HEAD 26561bc，基于 v5.18）
- 审核维度：安全（依据 `docs/superpowers/audit-checklist.md` §2.1 五项 checklist）
- 审核员：对抗性代码审核员（GLM-5.2）
- 工作区：`E:\Qin\ai\new_docket_cut`

---

## 1. 审核范围与方法

### 1.1 审核范围

- 后端：`internal/api/api.go`、`internal/ai/ai.go`、`internal/llm/llm.go`、`internal/store/store.go`、`internal/timeline/*.go`、`internal/media/export.go`、`internal/api/helpers.go`
- 前端：`web/src/api.ts`、`web/src/ExportPage.tsx`、`web/src/ActionSummaryPanel.tsx`、`web/src/keyframeMath.ts`、`web/src/timelineMath.ts`、`web/public/sw.js`
- 配置：`config.yaml`、`config.example.yaml`、`.gitignore`
- 重点模块：L-05 AI 学习剪辑策略、L-06 AI 策略计划生成、L-07 AI 操作日志、关键帧动画、markers、时间线编辑核心
- 复核范围：v5.14→v5.18 改动（export cancel MVP、cancel 终态、WS pubExportProgress、stalled 二次确认、exportTerminalOutcome、handlePasteCrossProject 空 hash 回退）

### 1.2 审核方法

依据 `audit-checklist.md` §2.1 安全维度 5 项 checklist 逐项验证：

1. 路径穿越：`filepath.Join(userInput, ...)` 前置 `startsWithDotDot`
2. 密钥泄露：grep `password|secret|token|api_key` 扫描代码与文档
3. CSRF：所有 POST/PUT/DELETE 验证 `credentials: "include"` + session cookie
4. 注入：SQL 查询使用 `?` 参数化
5. 权限边界：每个资源访问前 `exportBelongsToUser` / `projectBelongsToUser` 类守卫

执行命令：`Grep filepath.Join`、`Grep startsWithDotDot`、`Grep password|secret|token|api_key`、`Grep credentials:`、`Grep fmt.Sprintf.*SELECT|INSERT|UPDATE|DELETE`、`Grep exportBelongsToUser|projectBelongsToUser`、`git ls-files config.yaml cookies.txt`、`git log --oneline -n 20`、`git show cd5b5b7 -- web/src/EditorPage.tsx`。

### 1.3 不在范围

- resume / §8 POC（已结案 No-Go）
- 后端动态超时 / 历史「仅失败」筛选
- L-11 APK 真机构建
- 需求文档/UI 原型图变更
- `docs/agent-prompt-v5.18.md`（按指令跳过）

---

## 2. 5 项安全 checklist 逐项结论

### 2.1 路径穿越 ✅ 通过

**结论**：所有 `filepath.Join` 调用均基于受信根目录（`s.d.DataDir` / `MediaRoots` / `ExternalStorageDirs`），用户输入路径前置 `..` 段校验，未发现可利用的穿越路径。

**证据**：

- `E:\Qin\ai\new_docket_cut\internal\api\helpers.go:21-23`：`startsWithDotDot` 实现（`rel == ".." || strings.HasPrefix(rel, ".."+os.PathSeparator)`）
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:2119-2122`：`serveFile` 入口 `..` 前缀 + `os.PathSeparator+".."` 段双重校验，命中即 403
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:2277-2295`：`pathAllowed` 用 `filepath.Rel` + `startsWithDotDot` 校验 `MediaRoots` 内路径，并 `EvalSymlinks` 解析符号链接防越界（v3.0 F3 修复）
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:2210-2233`：`resolveExistingPrefix` + `isPathWithinDir` 解析符号链接纵深防御，避免软链接指向目录外
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:2199-2202`：`serveFile` 二次校验 `pathInAllowedDirs`（同时校验 `DataDir` 与 `ExternalStorageDirs`）
- `E:\Qin\ai\new_docket_cut\internal\api\helpers.go:43-79`：`pathInAllowedDirs` 纯函数，空路径/空配置兜底
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:2186`：`filepath.Join(src.StripDir, filepath.Base(segs[2]))` 用 `filepath.Base` 剥离目录，仅保留文件名
- `E:\Qin\ai\new_docket_cut\internal\api\api_test.go:4679`：已有 `..%2F..%2Fetc%2Fpasswd` 穿越测试覆盖

未发现新增 `filepath.Join(userInput, ...)` 未前置校验的调用点。

### 2.2 密钥泄露 ⚠️ 通过（含 P2 提示）

**结论**：仓库未泄露明文密钥；`config.yaml` 与 `cookies.txt` 已 `.gitignore` 排除且 `git ls-files` 确认未追踪。但 `config.yaml` 中 bcrypt 哈希值与 example 占位符不一致，建议统一为占位符。

**证据**：

- `E:\Qin\ai\new_docket_cut\.gitignore:5`：`config.yaml` 已忽略
- `E:\Qin\ai\new_docket_cut\.gitignore:14`：`login.json` 已忽略
- `git ls-files config.yaml cookies.txt login.json` 返回空 → 未被 git 追踪
- `E:\Qin\ai\new_docket_cut\config.yaml:12`：`password_hash: "$2a$10$mO9iZfWUkxwGMBP5MNe3Bu62KgnLr8PICWb9cTvmCiPddKiY6PZ5G"`（bcrypt 哈希，非明文；但与 example `REPLACE_WITH_HASH_FROM_go_run_cmd_hashpw` 不一致）
- `E:\Qin\ai\new_docket_cut\config.yaml:21`：`api_key: ""`（空）
- `E:\Qin\ai\new_docket_cut\config.example.yaml:48-49`：占位符模板正确
- `E:\Qin\ai\new_docket_cut\cookies.txt`：仅含 libcurl 模板注释，无实际 cookie 内容
- `E:\Qin\ai\new_docket_cut\internal\llm\llm.go:192`：`Authorization: Bearer <apiKey>` 仅经 HTTP Header 传递，不写入日志
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:2960-2974`：sessionID 存储 SHA-256(token) 前 16 位 hex，DB 不存原 token
- `E:\Qin\ai\new_docket_cut\internal\auth\auth.go:41`：`rand.Read` 失败 panic，避免生成可预测的全零 token
- 测试中 `password=pw`/`password="secret"` 均为测试 fixture，不构成泄露
- `docs/perf/baseline-v1.0.md:100,102`：脚本示例已提示 `<USER>`/`<PASS>` 占位符替换
- `docs/perf/smoke-e2e.go:151`：`password: "admin"` 是测试辅助脚本默认值（部署时由 `-password` flag 覆盖）

### 2.3 CSRF ✅ 通过

**结论**：所有 POST/PUT/DELETE/PATCH 请求均带 `credentials: "include"`；session cookie `HttpOnly=true` + `SameSite` 可配（默认 Lax）；CORS 白名单严格匹配 Origin，拒绝 `*` 通配符；OPTIONS 预检短路在 requireAuth 之前。

**证据**：

- `E:\Qin\ai\new_docket_cut\web\src\api.ts:106-108`：`post` helper 统一注入 `credentials: "include"`
- 19 处 POST/PUT/DELETE/PATCH 调用全部带 `credentials: "include"`（Grep 结果，无遗漏）
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:254`：`c.SetCookie(name, value, maxAge, "/", "", secure, true)` 最后参数 `HttpOnly=true`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:242-255`：`setAuthCookie` 根据 `sameSite` 派生 `Secure`（`SameSite=None` 强制 `Secure=true`）
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:220-237`：CORS 仅当 origin 非空、非 "null" 且在 `CORSAllowedOrigins` 白名单时回显具体值；`Vary: Origin` 始终添加防缓存串域
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:232-235`：OPTIONS 预检短路返回 204 No Content，在 requireAuth 之前
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:374-381`：`requireAuth` 中间件校验 `cookieName` + `ValidSession(tok)`，所有 `/api/*`（除 login/logout）前置此中间件

### 2.4 SQL 注入 ✅ 通过

**结论**：所有 SQL 查询使用 `?` 参数化；两处动态拼接（`placeholders`）均为固定字符串 `"?"` 的 `strings.Join`，外部数据通过 `args` 参数化传入，无注入面。

**证据**：

- `Grep fmt.Sprintf.*SELECT|INSERT|UPDATE|DELETE` 在 `internal/` 返回 0 命中
- `E:\Qin\ai\new_docket_cut\internal\store\store.go:873`：`UPDATE sources SET status='missing' WHERE id IN ("+placeholders+")` — `placeholders` 是 `strings.Repeat("?,", end-i-1)+"?"`，外部 `ids` 通过 `args[j] = id` 参数化传入（line 870-872）
- `E:\Qin\ai\new_docket_cut\internal\store\store.go:1951`：`WHERE project_id=? AND action_type IN (" + strings.Join(placeholders, ",") + ")` — `placeholders[i] = "?"` 固定字符串（line 1947），外部 `types` 通过 `args = append(args, t)` 参数化传入（line 1948），且代码注释明确「types 为硬编码常量集合，不接收外部输入，无注入风险」
- 其余 200+ SQL 调用全部使用 `?` 占位符 + `args...` 参数化

### 2.5 权限边界 ✅ 通过

**结论**：每个资源访问前置 `projectBelongsToUser` / `exportBelongsToUser` 类守卫；markers/keyframes/AI plan 等子资源额外校验与项目的归属关系；paste 跨项目粘贴已修复 IDOR。

**证据**：

- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1792-1801`：`exportBelongsToUser` 通过 `GetExport` + `GetProject` 双重校验 export 与项目归属
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:1805-1811`：`projectBelongsToUser` 校验项目存在（单用户系统等价于归属当前用户）
- 全代码 87 处 `projectBelongsToUser` / `exportBelongsToUser` 调用，每个 handler 前置校验
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:5343-5351`（getAISuggestionHandler）：`projectBelongsToUser` + `ClipBelongsToProject` 双重校验
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:5448-5451`（acceptAISuggestionHandler）：`sug.ProjectID != pid` 二次校验防越权
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:5642-5650`（listKeyframesHandler）：`projectBelongsToUser` + `ClipBelongsToProject`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:5750-5758`（updateKeyframeHandler）：`projectBelongsToUser` + `KeyframeBelongsToProject`
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:5827-5835`（deleteKeyframeHandler）：`projectBelongsToUser` + `KeyframeBelongsToProject`
- `E:\Qin\ai\new_docket_cut\internal\store\store.go:1484-1487`：`DeleteMarker` DB 层 `WHERE id=? AND project_id=?` 兜底校验
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:4158-4161`（pasteHandler）：`src.ProjectID != pid` 强制校验，防 IDOR 跨项目引用（v5.18 修复，注释明确「攻击者可通过直传 source_id + target_project_id 引用他人项目的源」）
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:4106-4109`（pasteHandler 跨项目）：`projectBelongsToUser(body.TargetProjectID)` 校验目标项目归属
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:5962-5965`（applyAIPlanHandler）：`plan.ProjectID != pid` 校验
- `E:\Qin\ai\new_docket_cut\internal\api\api.go:2186-2194`（serveFile）：按路径前缀 `export/<id>.mp4` → `exportBelongsToUser`；`proxy/strip/frames/waveform/<sid>...` → `GetSource` + `projectBelongsToUser(src.ProjectID)`

---

## 3. 发现问题清单

### P2-1 PWA CACHE_NAME 漂移（v5.6 → v5.19 未同步）

- **优先级**：P2
- **文件路径**：`E:\Qin\ai\new_docket_cut\web\public\sw.js:11`
- **行号**：11
- **证据**：`const CACHE_NAME = 'v5.6-pwa-20260711';` — HEAD 为 v5.19（commit 26561bc），CACHE_NAME 仍停留在 v5.6
- **影响**：旧版本 cache key 残留，前端发版后用户可能命中旧 cache 资源（含可能的旧版 JS/HTML），与 v2.4 P1-2 同类问题。本次仅为 PWA 行为偏差，不构成可利用的安全漏洞（同源 cache 不会跨用户串数据），故定 P2。
- **复现依据**：`Grep CACHE_NAME web/public/sw.js` 返回 `v5.6-pwa-20260711`；`git log` 显示当前 HEAD 为 v5.18.1/v5.19 规划。
- **修复建议**：将 CACHE_NAME 同步为 `v5.19-pwa-20260720`；升级时通过 `caches.keys()` 删除非当前 key（已实现 line 25 `keys.filter((k) => k !== CACHE_NAME)`）。
- **验证方法**：`grep -n "CACHE_NAME" web/public/sw.js` 验证版本号；浏览器 DevTools → Application → Cache Storage 验证升级后旧 cache 被清理。

### P2-2 config.yaml 中 password_hash 与 example 占位符不一致（待验证）

- **优先级**：P2（推测，待验证）
- **文件路径**：`E:\Qin\ai\new_docket_cut\config.yaml:12`
- **行号**：12
- **证据**：`password_hash: "$2a$10$mO9iZfWUkxwGMBP5MNe3Bu62KgnLr8PICWb9cTvmCiPddKiY6PZ5G"` — 是真实的 bcrypt 哈希（非 `REPLACE_WITH_HASH_FROM_go_run_cmd_hashpw` 占位符）
- **影响**：config.yaml 虽已 `.gitignore` 排除且 `git ls-files` 确认未追踪，但本地文件中保留了真实哈希。bcrypt 工作因子 10 仍较强（破解成本高），但开发环境留下可被本地工具/恶意软件读取的哈希，违反「最小化敏感信息留存」原则。
- **复现依据**：`Read config.yaml` 返回真实哈希值；`Read config.example.yaml` 返回占位符。
- **修复建议**：将 `config.yaml` 的 `password_hash` 改回 `REPLACE_WITH_HASH_FROM_go_run_cmd_hashpw` 占位符（与 example 一致），由部署者运行 `go run ./cmd/hashpw <password>` 重新生成；或在 README 明确说明该哈希对应默认密码 `admin`（仅开发环境）。
- **验证方法**：`Read config.yaml` 检查第 12 行；运行 `go run ./cmd/hashpw admin` 验证生成的哈希是否与 config.yaml 一致（若一致则确认是开发默认凭据，需在文档明示）。

### P2-3 cancelExportHandler 代码缩进异常（推测，待验证）

- **优先级**：P2（推测，待验证，非安全问题）
- **文件路径**：`E:\Qin\ai\new_docket_cut\internal\api\api.go:1831-1835`
- **行号**：1831-1835
- **证据**：

  ```go
   if _, ok := s.exportBelongsToUser(eid); !ok {
    c.JSON(http.StatusNotFound, gin.H{"error": "export not found"})
    return
   }
    if !s.cancelExportByID(eid, "user") {
     // map 中无此 eid 条目：无活跃导出可取消
     c.JSON(http.StatusConflict, gin.H{"error": "no export in progress", "export_id": eid})
     return
    }
  ```

  `if !s.cancelExportByID` 缩进多 1 个 tab，与上下文不一致。
- **影响**：纯代码风格问题，不影响运行时行为（Go 编译器忽略缩进）。推测是 v5.15 合并时遗留，未做 `gofmt`。
- **复现依据**：`Read internal/api/api.go line 1824-1837` 可见异常缩进。
- **修复建议**：运行 `gofmt -w internal/api/api.go` 统一缩进。
- **验证方法**：`gofmt -l internal/api/api.go` 应返回空（无文件需要格式化）。

---

## 4. 已确认 vs 推测

### 4.1 已确认

- 5 项安全 checklist 全部通过（路径穿越、密钥泄露、CSRF、SQL 注入、权限边界）
- v5.14→v5.18 改动安全相关逻辑均正确实现：
  - export cancel MVP：cancelExportByID 幂等 + ExportID guard + defer 清理 map（`api.go:1593-1617`、`1480-1483`）
  - cancel 终态 cancelled + retry_count 短路：`exportTerminalOutcome(err, isCancelled())` 优先 done 防误删（`api.go:1207-1215`、`1556-1582`）
  - WS pubExportProgress：节流推送 + 终态必推（`api.go:1021-1046`、`2036-2044`）
  - ExportPage stalled 二次确认：禁止硬失败，弹窗「取消→二次确认」（`web/src/ExportPage.tsx:420-424`）
  - exportTerminalOutcome 防晚到 cancel 误删：`err==nil` 优先返回 "done"（`api.go:1207-1210`）
  - handlePasteCrossProject 空 hash 回退：前端 `sources.find(s.id === cb.sourceId)?.quick_hash` 兜底（`web/src/EditorPage.tsx` v5.18 diff）
- AI/LLM/关键帧/markers 模块权限边界完整：
  - L-05 `ai.go`：patternCache 缓存命中后深拷贝避免污染（`ai.go:101-112`）
  - L-06 `llm.go`：响应体 4MB 上限 + context 超时控制 + apiKey 仅经 Header（`llm.go:192,200,274`）
  - L-06 AI plan handlers：plan_json schema 校验 + items 上限 200 + applyTransformField 字段白名单 + 范围校验（`api.go:5998-6002`、`6118-6170`）
  - 关键帧 export.go：`GenerateSendcmdFiles` 用 `fmt.Fprintf` 写命令文件，`outTime`/`v` 均经 `trimNum` 数字格式化，无命令注入；`os.OpenFile 0o644`（`export.go:425-447`）
  - markers handlers：`MaxMarkerPositionSec=86400` 上限 + `DeleteMarker(id, projectID)` DB 层兜底（`store.go:1484-1487`）
  - keyframe handlers：`MaxKeyframeTimeSec=86400` + value 范围按属性分组 + NaN/Infinity 拒绝（`api.go:5616-5625`）

### 4.2 推测（待验证）

- **P2-2 config.yaml password_hash 真实性**：推测该哈希对应开发默认密码（如 `admin`），但未运行 `bcrypt.CompareHashAndPassword` 验证，标注「待验证」。
- **P2-3 cancelExportHandler 缩进异常**：推测是历史合并遗留，非人工故意。不影响运行，纯风格问题。
- **未发现的潜在风险**：
  - LLM 响应体 `cr.Choices[0].Message.Content` 直接 `json.Unmarshal` 为 `PlanOutput`，未对 `clip_id`/`speed` 等字段做 schema 严格校验（仅在 apply 阶段校验）。推测：恶意/异常 LLM 返回超大 `at_sec` 或 `clip_id=0` 会进入 `resolvePlanClip` 的 `clipIndex` 兼容分支，但因 `applyTransformField` 字段白名单与 `split` 偏移范围校验（`api.go:6049`），不会导致越权或越界。**待验证**：是否需要对 LLM 响应做更严格的 JSON schema 校验（如 `clip_id > 0` 强制）。

---

## 5. 汇总

| 优先级 | 数量 | 状态 |
|--------|------|------|
| P0 | 0 | ✅ 无阻塞 |
| P1 | 0 | ✅ 无阻塞 |
| P2 | 3 | 已登记，不阻塞 tag |

### 5.1 P2 明细

| ID | 问题 | 文件 | 行号 |
|----|------|------|------|
| P2-1 | PWA CACHE_NAME 漂移 v5.6（HEAD=v5.19） | `web/public/sw.js` | 11 |
| P2-2 | config.yaml password_hash 与 example 占位符不一致（待验证） | `config.yaml` | 12 |
| P2-3 | cancelExportHandler 缩进异常（推测，非安全问题） | `internal/api/api.go` | 1831-1835 |

### 5.2 审核结论

**v5.19 安全维度可 tag**：0 P0 / 0 P1 / 3 P2（全部非阻塞）。

5 项 checklist 全部通过：

- 路径穿越：`startsWithDotDot` + `EvalSymlinks` + `pathInAllowedDirs` 三层纵深防御
- 密钥泄露：`config.yaml`/`cookies.txt`/`login.json` 均已 `.gitignore` 且未被 git 追踪；apiKey 仅经 HTTP Header；sessionID 用 SHA-256 哈希存储
- CSRF：所有写请求 `credentials: "include"` + `HttpOnly` + `SameSite` 可配 + CORS 严格白名单
- SQL 注入：全参数化 + 两处动态拼接均为固定 `"?"` 占位符
- 权限边界：87 处 `projectBelongsToUser`/`exportBelongsToUser` 调用覆盖所有 handler；markers/keyframes/AI plan 子资源额外校验归属

v5.14→v5.18 改动安全相关逻辑全部正确实现：export cancel 终态机、ExportID guard、WS 推送节流、stalled 二次确认、exportTerminalOutcome 防误删、paste IDOR 修复均按计划落地。

### 5.3 建议处置

- P2-1（CACHE_NAME）：下一版本同步版本号，或纳入「发版 checklist」自动同步脚本
- P2-2（password_hash）：开发环境使用与 example 一致的占位符，由部署者运行 `hashpw` 生成
- P2-3（缩进）：`gofmt -w` 一键修复，无功能影响
