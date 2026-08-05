# v5.39 开发报告 — 6 项 P1 阻断清理 + 真实 Chromium 验收 + 文档同步

修订历史:

- V93 (2026-08-06): Docker Desktop 重启后引擎恢复；新增 `.dockerignore`，compose 宿主端口支持 `${APP_HOST_PORT:-8080}`。镜像构建 exit `0`，`APP_HOST_PORT=18080` 下 compose health、登录、创建/列出/删除项目均通过，随后仅清理当前项目容器/网络；未停止 8080 上的其他容器。飞牛项目服务/API、可信 CA、SMB 授权、实体设备、真机性能和 release keystore 仍 BLOCKED。

- V92 (2026-08-06): Go 全量短测、vet、staticcheck、前端 Vitest `43/897`、tsc 和 build 均 exit `0`；尝试启动 `com.docker.service` 时因当前权限无法打开服务，Docker CLI/本机 `8080` 运行时阻断仍在。未停止或删除容器/数据，外部项目服务、可信 CA、SMB 授权、实体设备、真机性能和 release keystore 继续 BLOCKED。

- V91 (2026-08-06): 当前源码在 `192.168.192.159:5554` redroid 原生 HTTPS 回归 exit `0`；登录、项目、Photo Picker、上传/导入 `202`→`ready`、素材 UI、追加片段、480p 导出通过，P-03 `126/150/153ms`、P-08 `712ms`、清理 10/10 全 True，APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`。飞牛 `443/445/5666/5667` 可达但项目常见端口无响应；本机 Docker CLI 与 `127.0.0.1:8080` 请求超时，运行环境阻断仍未处理。

- V90 (2026-08-05): 只读复核飞牛 ZeroTier 地址 `192.168.192.159`：`443/445/5666/5667` 可达，`3000/5000/8000/8080/8443/8888/9000/9090/10000` 均未监听；`5666/5667` 返回 fnOS 管理页，`/api/health` 为 `404`，未发现项目 API。SMB acceptance contract、Android bootstrap 安全门禁和 native media contract 均 exit `0`；未执行远端写入。异地组网已确认，但项目服务实际部署/API 端口、可信 CA、SMB 授权、实体设备、真机性能和 release keystore 仍 BLOCKED。

- V89 (2026-08-05): 对抗性审核收口 P2-V539-SEC-3：新增 `sanitizeClientError`，导出历史/状态和 AI 完整/轻量/列表/拒绝响应均不再暴露 Windows/UNC/POSIX 路径或 HTTP/SMB/WebSocket 内部 URL；服务端日志继续保留原始错误。新增路径/URL、导出状态和 AI 状态回归测试，Go 全量短测、vet、staticcheck 均 exit `0`；同步 v5.16 设计说明。异地组网和 redroid→飞牛 ZeroTier 路径已确认，真实 CA、飞牛项目 API、授权 NAS、实体设备、弱网、真机性能和 release keystore 仍 BLOCKED。

- V88 (2026-08-05): 在提交 `a7cd0f4` 后以 Java 21/Android SDK 重跑 5554 当前 APK 原生 HTTPS 受控链路，exit `0`；APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`，登录/项目/相册/导入/素材 UI/导出通过，P-03 `150/226/346ms`、P-08 `690ms`、清理 10/10 全 True。证据等级为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，真实 CA、飞牛项目 API、授权 NAS、实体设备和 release keystore 仍为外部 BLOCKED。

- V87 (2026-08-05): 按 RED→GREEN 补齐 Android 生产 CA bootstrap 契约：新增成对参数、host-scoped 主配置、有效 X.509 PEM/私钥/主机校验、遗留 CA fail-closed 和 `NOT_PROVIDED` 状态；新增临时仓库 Pester 8 项测试并全部通过，真实工作区 `-SkipSync` 安全门禁与 Android debug 构建均通过。当前未提供真实 CA，可信生产 HTTPS、飞牛项目 API 部署、授权 NAS、实体设备和 release 签名仍为外部 BLOCKED。

- V86 (2026-08-05): 通过 redroid 的 ZeroTier/宿主地址 `192.168.192.159` 复核 fnOS：容器到 `80/443/445/5666/5667` 均可达，`https://192.168.192.159:5667/` 与 Tailscale `100.97.138.46:5667` 页面正文均为 4598 字节且 SHA-256 相同；容器到 Tailscale 地址仍超时，但不构成异地组网阻断。两条地址的 `8080` 均未监听，当前真正阻断是飞牛上项目应用服务未在预期端口提供，仍需授权部署/确认实际服务端口。

- V85 (2026-08-05): 在提交 `2034afb` 后重跑 5554 原生 HTTPS 受控链路，exit `0`；APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`，登录/项目/Photo Picker/上传 `202`/导入 `ready`/素材 UI/追加片段/导出通过，P-03 `203/286/323ms`（p95 仍 `<300ms`）、P-08 `1350ms`、ffprobe=`h264 / 854×480 / 30fps / 2s`、清理 10/10 全 True。补充确认 redroid `eth0` 表经 `172.27.0.1` 有默认路由，但到 fnOS Tailscale `100.97.138.46` 的 `443/445/5667` 仍超时；异地组网已建立，redroid→fnOS 端到端转发或实际服务地址仍未确认。

- V84 (2026-08-05): 只读确认 `100.97.138.46:443` 返回 `302` 到 `:5667`，管理页标题为“飞牛 fnOS”；OpenSSL 证书 subject/issuer 均为 `O=fnOS, CN=fnOS`，verify code `18`（self-signed）。仅确认 fnOS 管理端点身份线索，不等于授权 NAS 或可信 HTTPS；未读取管理数据，SMB 凭据/CA/实体设备仍为外部 BLOCKED。

- V80 (2026-08-05): 当前工作区 debug APK 在 5554 redroid 原生 HTTPS 回归 exit `0`：登录、相册上传、导入 `ready`、素材 UI、追加片段和导出通过；P-03 `133/157/166ms`、P-08 `705ms`、清理 10/10 全 True。`assembleRelease` exit `0` 但仅生成 unsigned APK，`apksigner` exit `1`；本机 E 盘剩余约 `10.32%`，P-06 低空间提示符合设计，禁止自动删除。发布 keystore、实体设备、可信 HTTPS、NAS/弱网和真机性能仍为外部 BLOCKED。

- V1-V83（历史合并摘要）: 历史审核、代码修复、测试、SMB/5554 redroid 替代证据、HTTPS-only 原生壳和 A-E 外部阻断边界详见正文各版本章节；顶部索引仅保留最近 10 条，不删除正文证据。

## 1. 任务背景

v5.39 为产品阻断项集中清理版本，由独立开发 Agent 接管前任 Agent 的未提交 WIP，按 `code-review-bugfix` 六阶段工作流复核并修正六项 P1 阻断修复，补齐文档、证据与发布门禁，完成全量软件验证和本机真实 Chromium 验收，对缺少设备/NAS/账号/真实素材的门禁给出可复现 `BLOCKED` 证据。

前任 Agent 已完成代码与测试 WIP，但未完成独立审核、全量测试、正式报告与交付。本阶段在保留工作区的前提下完成独立审核、问题修复、全量验证与报告收尾，并单独登记仍需外部设备/NAS/账号的验收门禁。

## 2. 改动概要

| 维度 | 数据 |
|------|------|
| 范围 | 复核并修正六项 P1（BE-1 / BE-2 / FE-1 / UI-1 / PWA-1 / ERR-1） |
| 生产代码改动 | 13 个文件（后端 2 + 前端 11） |
| 测试代码改动 | 10 个文件（Go 2 + 前端 7 + 浏览器脚本契约 1） |
| 浏览器验收脚本 | `web/scripts/browser-smoke-v539.mjs`（受控验收）+ `web/scripts/browser-smoke-v539.test.mjs`（3 项脚本契约测试） |
| 浏览器证据 | `docs/test-results-browser-v539/`（1 JSON + 19 PNG） |
| 文档同步 | 需求 V16 + 路线图 V6 + `.trae` spec V2 + 本报告当前 V93（原始改动记录 V8）+ CHANGELOG `[v5.39]` V93 + AGENTS/CLAUDE V226 + overlay V47 + L-11 设计 V12 + Android bootstrap V4 + v5.16 导出设计现行脱敏说明 |
| PWA 缓存 | `web/public/sw.js` `CACHE_NAME` 升级为 `v5.39-pwa-20260727` + `pwa.test.ts` `currentVersion` 升级为 39 |
| 本次审核 Git 写操作 | 按用户授权执行本地 allowlist 提交，不推送 |

## 3. 阶段 1-2 范围确认 + 结构化审核

### 3.1 工作区保护

只读检查 `git status --short` + `git diff --stat` + `git diff --check`，确认 25 个修改文件 + 6 个新增文件均属于 v5.39 任务范围，无无关改动，无冲突标记。`docs/agent-workflow/` 与既有历史 HTML 保持原样。

### 3.2 六项 P1 复核结论

| 编号 | 标题 | WIP 状态 | 复核结论 |
|------|------|----------|----------|
| P1-39-BE-1 | AI 计划生成 TOCTOU | 已实现 `Store.CreateGeneratingAIPlanIfAbsent` 原子 INSERT…SELECT | 正确：原子性由数据库保证，handler 仅做 409 翻译，未引入跨项目串行 |
| P1-39-BE-2 | apply/reject 状态机竞争 | 已实现 `Store.RejectAIPlanIfPending` CAS + 共享锁 | 正确：pending CAS 防止终态误改，clips 替换与 applied 同事务，无死锁路径 |
| P1-39-FE-1 | 隐藏 Tab 副作用 | 已改 `EditorPage.tsx` 素材/导出 Tab 为条件挂载 | 正确：`{activeTab === "src" && (...)}` 替代 `display:none`，组件卸载释放副作用 |
| P1-39-UI-1 | 44px 触控 + 响应式 | 已修 `PreviewPlayer.tsx` 隐藏控制栏按钮 | 正确：`width: 44, height: 44` 显式设置，浏览器实测 18 组 0 失败 |
| P1-39-PWA-1 | 当前缓存优先 | 已重写 `sw.js` fetch 处理逻辑 | 正确：当前缓存优先，缺失时按数值版本回退，`v5.10` 新于 `v5.9` |
| P1-39-ERR-1 | 生产 UI 错误脱敏 | 已统一 `formatError` 工具函数 | 正确：生产仅显示中文错误类型 + 恢复建议，原始错误 DEV 守卫输出 |

## 4. 阶段 3-4 分级与根因验证

### 4.1 P1-39-BE-1：AI 计划生成 TOCTOU

**不变量验证**：

- 同项目并发生成恰一个 202 / 一个 409 — `ai_plan_async_test.go` `TestGenerateAIPlanConcurrentSingleFlight` 20 轮通过
- 仅一条 `generating` — `INSERT...SELECT...WHERE NOT EXISTS` 在当前 SQLite 单连接配置下以单条语句完成检查与插入
- LLM 恰好调用一次 — handler 在 `created == false` 时早返回 409，不进入 LLM 调用
- 不同项目可并发 — SQL 仅以 `project_id` 为条件，无跨项目锁
- 完成或失败后可再次生成 — 终态记录不影响新 INSERT
- 数据库错误返回 500 — handler 捕获 `Exec` 错误并返回 500
- 原子性由数据库保证 — 无 handler 层 COUNT + INSERT 竞态

**反证**：临时移除 `WHERE NOT EXISTS` 子句后，同项目并发生成出现 `accepted=2`，恢复后再次通过。反证仅修改 SQL 子句，未触及其他逻辑。

### 4.2 P1-39-BE-2：apply/reject 状态机竞争

**不变量验证**：

- pending plan 并发 apply/reject 20 轮 — `ai_plan_state_machine_v539_test.go` 通过
- 终态仅为 applied（clips 已更新）或 rejected（clips 未更新）— CAS `UPDATE...WHERE status='pending'` 保证
- applied/failed/generating 后 reject 返回 409 — `RejectAIPlanIfPending` 返回 `updated == false`，handler 查询当前状态返回 409 + 真实 status
- rejected 可幂等返回 200 — handler 在 `updated == false` 且当前 status 为 `rejected` 时返回 200
- clips 替换与 applied 同事务 — `applyAIPlanHandler` 在 `WithLock` 内同时调用 `UpdateAIPlanResult` + `ReplaceClips`
- 不允许内存对象伪造 rejected — 所有状态变更通过 SQL UPDATE
- 共享锁无嵌套死锁 — `WithLock` 仅持锁一次，无嵌套 acquire；当前实现是 Store 级全局互斥锁，跨项目短临界区会串行

**反证**：临时将 `WHERE id=? AND status='pending'` 改为 `WHERE id=?`，reject 可修改非 pending 状态（applied → rejected），恢复后再次通过。

### 4.3 P1-39-FE-1：隐藏 Tab 副作用

**不变量验证**：

- 默认剪辑 Tab 不触发 `mediaRoots` / `browse` / `probeFile` / exports 查询 / `/api/storage/details` / 素材进度 WebSocket — `EditorPage.test.tsx` 四个聚焦测试 + Chromium 网络监听通过
- 进入素材 Tab 后启动对应副作用 — 条件挂载确保组件 mount 时执行 useEffect
- 离开素材 Tab 后释放 WebSocket / timer / 监听器 / 异步序号 — 组件 unmount 触发 cleanup
- 不使用 `display:none` — `EditorPage.tsx` 改为 `{activeTab === "src" && (...)}`
- EditorPage 自身 sources / clips / markers / health / 项目存储告警属合法基线 — 测试未误禁

**反证**：临时恢复 `display:none` 写法，默认 Tab 触发素材请求，测试失败；恢复条件挂载后再次通过。

### 4.4 P1-39-UI-1：44px 触控 + 响应式

**真实控件测量**（非 CSS 变量）：

- 384×792 DPR 1 — 6 Tab 共 181 控件（39/33/37/23/32/17），0 失败，0 横向溢出
- 375×812 DPR 3 — 6 Tab 共 181 控件（39/33/37/23/32/17），0 失败，0 横向溢出
- 1024×768 桌面 `.phone` — 6 Tab 共 181 控件（39/33/37/23/32/17），0 失败，0 横向溢出
- 总计 18 组测量，0 失败控件，0 页面溢出，0 `.phone` 溢出
- 六个 Tab 一行完整显示，无截断
- 项目列表"新建"按钮不换行
- 测量目标：`button` / `select` / 可点击 `input` / `[role=button]` / `[role=tab]`，使用 `getBoundingClientRect()` 真实宽高

**反证**：临时将 `PreviewPlayer.tsx` 隐藏控制栏按钮 `width: 44` 改为 `width: 24`，浏览器测量发现 1 项失败（24×24 < 44×44），恢复后再次通过。

### 4.5 P1-39-PWA-1：当前缓存优先

**行为验收**：

- 当前和旧缓存同时包含 `/` 或 `index.html`，网络失败且旧缓存先创建时，返回当前缓存 — `pwa.test.ts` `网络失败且旧缓存先创建时仍优先返回当前版本首页` 通过
- 当前缓存缺失时按数值版本确定性回退最近旧版本 — `当前缓存缺失时按数值版本回退最近旧版本` 通过
- `v5.10` 必须新于 `v5.9`（数值比较，非字典序）— `版本号数值比较 v5.10 新于 v5.9` 通过
- 哈希静态资源保持 CacheFirst — `sw.js` 哈希资源路径走 `caches.match` 优先
- `/api/` `/files/` `/exports/` 保持 NetworkOnly — `sw.js` 路径前缀检查
- 当前缓存版本精确为 `v5.39-pwa-20260727` — `pwa.test.ts` 正则断言 `const CACHE_NAME = 'v5.39-pwa-20260727'`
- 测试执行 CacheStorage/fetch 行为，源码字符串匹配仅作补充 — `pwa.test.ts` 使用 `loadServiceWorker(caches, fetch)` 真实模拟

**反证**：临时反转当前缓存与旧缓存的优先级，测试失败（返回旧版本首页），恢复后再次通过。

### 4.6 P1-39-ERR-1：生产 UI 错误脱敏

**回归用例**：后端错误 `disk full at C:\secret\data\editor.db`

**验收**：

- SourceLibrary、StoragePanel、共享路径生产 UI 不出现 `C:\secret` / 数据库名 / 堆栈 — `SourceLibrary.test.tsx` 19 项 + `StoragePanel.test.tsx` 42 项通过
- 用户只看到稳定中文错误类型 + 可执行恢复建议 — `formatError` 返回 `${errorType}：${recoveryTip}`
- 原始错误仅 DEV 守卫输出 — `import.meta.env.DEV && rawError != null` 时 `console.error`
- 部分成功时成功内容走 `onSuccess`，失败内容单独走 `onError` — `ExportPage.tsx` 部分成功路径已分隔
- 失败不出现在绿色成功 toast — 错误 toast 与成功 toast 走不同状态
- 409 使用结构化 `ApiError.status` — `api.ts` `ApiError` 类型含 `status` 字段
- 不改变后端既有错误枚举或无关 UI — 仅前端 `formatError` 包装

**反证**：临时移除 `formatError` 的 DEV 守卫，原始错误字符串出现在生产 UI，测试失败；恢复守卫后再次通过。

## 5. 阶段 5 回归修复 TDD（RED → GREEN → REFACTOR）

### 5.1 RED（前任 Agent 已建立）

- `internal/api/ai_plan_async_test.go` `TestGenerateAIPlanConcurrentSingleFlight` — 复现同项目并发生成 `accepted=2`
- `internal/api/ai_plan_state_machine_v539_test.go` `TestRejectAIPlanStateMachineConcurrent` — 复现 reject 可修改非 pending 状态
- `web/src/EditorPage.test.tsx` 四个聚焦测试 — 复现默认剪辑 Tab 触发素材/导出副作用
- `web/src/pwa.test.ts` 21 项 — 复现旧缓存先创建时返回旧版本
- `web/src/SourceLibrary.test.tsx` / `StoragePanel.test.tsx` — 复现原始路径泄露

### 5.2 GREEN（前任 Agent 已实现，本阶段复核确认）

- BE-1：`internal/store/store.go` `CreateGeneratingAIPlanIfAbsent` 使用 `INSERT...SELECT...WHERE NOT EXISTS` + `RowsAffected` 判断 `created`
- BE-2：`internal/store/store.go` `RejectAIPlanIfPending` 使用 `UPDATE...WHERE id=? AND status='pending'` + `RowsAffected` 判断 `updated`
- FE-1：`web/src/EditorPage.tsx` 素材/导出 Tab 改为 `{activeTab === "src" && (...)}` 条件挂载
- UI-1：`web/src/PreviewPlayer.tsx` 隐藏控制栏按钮显式 `width: 44, height: 44`
- PWA-1：`web/public/sw.js` fetch 处理逻辑改为当前缓存优先 + 数值版本回退
- ERR-1：`web/src/utils/formatError.ts` 统一脱敏 + DEV 守卫

### 5.3 REFACTOR（本阶段确认）

- 后端 helper 命名清晰（`CreateGeneratingAIPlanIfAbsent` / `RejectAIPlanIfPending`）
- 前端条件挂载注释明确（标注 v5.39 FE-1 + 原因 + 生命周期隔离）
- PWA 缓存逻辑可读（`cacheVersion` 数值提取 + `newestCacheFirst` 排序）
- 错误处理统一入口（`formatError` 单一职责）

## 6. 阶段 6 真实 Chromium 验收

### 6.1 测试脚本

`web/scripts/browser-smoke-v539.mjs`（493 行）使用 Playwright + 本地 Chromium 真机浏览器（非 jsdom 模拟）：

- 可执行路径：`D:\Users\huang\AppData\Local\ms-playwright\chromium-1228\chrome-win64\chrome.exe`
- 浏览器版本：149.0.7827.55
- 模式：headless
- 启动参数：`--no-sandbox --disable-setuid-sandbox --disable-gpu`

### 6.2 测试流程

1. 脚本从当前 `web/dist` 启动临时 Go 服务，使用临时 `CONFIG`、临时 `data_dir` 和临时端口，结束后关闭进程并删除临时目录
2. 登录（admin/admin）→ 创建临时项目（`v539-touch-<timestamp>`）
3. 校验页面返回的 JS/CSS 与当前 `web/dist/assets` 文件 SHA-256 一致
4. 三组视口 × 六个 Tab 逐一切换，按条件等待懒加载面板和素材请求完成
5. 监听默认剪辑 Tab、素材 Tab 的 HTTP 请求和 `/ws/progress` WebSocket 生命周期
6. 每组测量：可见控件数、失败控件数（< 44 CSS px）、页面溢出、`.phone` 溢出
7. 截图存入 `docs/test-results-browser-v539/<viewport>-<tab>.png`，测试结束清理临时项目

### 6.3 测试结果

| 视口 | 控件总数 | 失败数 | 页面溢出 | `.phone` 溢出 | 截图数 |
|------|----------|--------|----------|----------------|--------|
| mobile-384-dpr1 | 181 | 0 | 0 | 0 | 6 |
| mobile-375-dpr3 | 181 | 0 | 0 | 0 | 6 |
| desktop-phone-1024 | 181 | 0 | 0 | 0 | 6 |
| **合计** | **543** | **0** | **0** | **0** | **18** |

- 状态：`PASS`
- 开始时间：见 `report-v539.json`（本轮受控服务动态端口）
- 结束时间：见 `report-v539.json`
- 项目清理：`{ ok: true, status: 200 }`
- JS 资源：`assets/index-BK-Z-eKE.js`，SHA-256 与本地 `web/dist` 一致
- CSS 资源：`assets/index-LfyvWChM.css`，SHA-256 与本地 `web/dist` 一致
- 证据 JSON：`docs/test-results-browser-v539/report-v539.json`
- 项目列表截图：`docs/test-results-browser-v539/projects-mobile-384-dpr1.png`

### 6.4 人工抽查

抽查 `docs/test-results-browser-v539/` 中 18 张截图：

- 确认截图进入编辑器（非登录页/项目列表）
- 覆盖六个 Tab（cut/move/props/ai/src/export）
- 使用当前 bundle（脚本逐项校验 JS/CSS 资源 SHA-256 与构建产物一致）

### 6.5 FE-1 网络请求验证

浏览器测试期间监控默认剪辑 Tab、素材 Tab 网络请求和 WebSocket：

- 默认剪辑 Tab 未发起 `/api/media-roots` / `/api/browse` / `/api/probe-file` / `/api/exports` / `/api/storage/details` / `/ws/progress` 请求
- 切换到素材 Tab 后发起 `/api/media-roots`、`/api/projects/:id/sources`、`/api/browse`、`/api/probe-file` 和 `/ws/progress`
- 切换离开素材 Tab 后 `/ws/progress` WebSocket 在 1 秒内关闭，无活跃连接残留

## 7. 全量软件门禁

### 7.1 软件门禁命令与退出码

| 命令 | 退出码 | 结果 |
|------|--------|------|
| `go test -tags test ./... -short -timeout 300s -count=1` | 0 | 13 包全绿 |
| `npm.cmd test`（Vitest） | 0 | 全绿（详见下表） |
| `npx.cmd tsc -b --pretty false` | 0 | 0 类型错误 |
| `npm.cmd run build` | 0 | 构建成功 |
| `npm.cmd run test:stress` | 0 | 10/10 PASS |
| `npm.cmd run verify:viz-colors` | 0 | 11 项双源一致 |
| `node.exe scripts/browser-smoke-v539.mjs` | 0 | 18 组 0 失败；当前 dist 资产哈希、网络和 WebSocket 门禁通过 |

### 7.2 Go 并发测试多轮验证

```powershell
go test -tags test ./internal/api `
  -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s
```

- 退出码：1；在 `600.335s` 超时。
- 原因：匹配集合包含 `TestGenerateAIPlanTimeout`，该测试按设计等待 95 秒验证后台超时；将包含该长测试的完整集合重复 20 轮，不能在 600 秒预算内完成，不是生产代码失败。
- 单轮复核：同一集合 `-count=1 -timeout 120s` 退出码 `0`，耗时 `98.582s`，包含超时测试并通过。
- 正式多轮并发门禁：`go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` 退出码 `0`，`ok videoeditor/internal/api 157.836s`；`-short` 仅跳过已明确标注的 95 秒长测试，不削弱并发、状态机和错误断言。

### 7.3 前端测试分布

| 测试文件 | 用例数 | 状态 |
|----------|--------|------|
| `web/src/pwa.test.ts` | 21 | PASS |
| `web/src/SourceLibrary.test.tsx` | 19 | PASS |
| `web/src/StoragePanel.test.tsx` | 42 | PASS |
| `web/src/EditorPage.test.tsx` | 119 | PASS |
| 其他前端测试 | （基线） | PASS |

本轮最终全量 Vitest：43 个测试文件、850 个测试全部通过；仅保留 jsdom 未实现 Canvas `getContext()` 的已知环境警告。

### 7.4 控制台与 Rejection 检查

- 本轮涉及路径无 React `act(...)` warning；Vitest 仍输出 jsdom 未实现 Canvas `getContext()` 的既有测试环境警告，未将其误报为“无控制台输出”
- 无未处理 rejection
- 无生产 UI 原始错误泄露

### 7.5 独立审核回归修复

- **P2-FLAKY-1 RED**：首次新鲜压力运行 `test:stress` 为 9/10，某轮在资源竞争下等待 `a.mp4` 超过默认 1 秒。
- **根因**：`EditorPage` 的素材面板为条件挂载/懒加载路径，资源竞争时默认 `waitFor` 超时过短；不是业务断言错误。
- **GREEN**：仅将该单项 `waitFor` 调用超时提升为 10 秒，保留原有素材文本断言，不改变产品代码或断言强度。
- **最终证据**：修复后 `npm.cmd run test:stress` 10/10 通过，聚焦回归测试通过。

## 8. 文档同步

### 8.1 已完成的文档 WIP 复核

| 文档 | 改动 | 复核结论 |
|------|------|----------|
| `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` | 头部版本 V11→V14 + 状态改为「功能代码已实现，完整交付验收中」+ §13 删除 O-05 拖边修剪 + 修订历史 V14 条目 | 准确：与 V13 修订历史对齐，O-05 已按 V40/切片42 决策废弃 |
| `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md` | 追加 V6（2026-07-27）归档口径同步 | 准确：V5 的 4 Tab 仅历史原型，当前权威 UI 为 6 Tab |
| `.trae/specs/v1.1-ui-revamp-source-enhance/spec.md` | 追加修订历史 V1/V2 + 标记历史 4 Tab 原型 | 准确：当前权威入口改为需求文档 V14 |

### 8.2 本阶段新增/同步的文档

- 新建：`docs/review-v5.39-development-report.md`（本报告）
- 新增：`CHANGELOG.md` `[v5.39]` 条目
- 新增：`AGENTS.md` V176 条目
- 新增：`CLAUDE.md` V176 条目
- 更新：`docs/l-11-native-app-design.md` V3，明确当前 SameSite/CORS 与 HTTPS-only 配置

### 8.3 markdownlint 校验

**配置**：新增 `.markdownlint.json`（项目根目录），禁用 MD013（行长度，中文+URL 不适用 80 字符）+ MD060（表格列样式，项目既有表格风格混合）+ MD041（首行 H1，部分文档以 `>` 引用开头）+ MD024 siblings_only + MD033 允许 `details`/`summary`。基线验证：已通过 markdownlint-cli2 v0.23.2 校验 `docs/review-v5.37.1-report.md` 0 issues（与既有已审核报告一致）。

**校验命令**：

```powershell
$env:NPM_CONFIG_CACHE=".\.npm-cache-local"
npx markdownlint-cli2 "docs/review-v5.39-development-report.md" "docs/review-v5.37.1-report.md" ".trae/specs/v1.1-ui-revamp-source-enhance/spec.md"
```

**v5.39 新增/修改文档校验结果**（均 0 issues）：

| 文档 | v5.39 改动范围 | markdownlint 结果 |
|------|----------------|-------------------|
| `docs/review-v5.39-development-report.md` | 全文新增 | PASS（0 issues） |
| `.trae/specs/v1.1-ui-revamp-source-enhance/spec.md` | 修订历史 + 4 Tab 历史标记 + Scenario 空行修复 | PASS（0 issues） |
| `CHANGELOG.md` 第 10-100 行 `[v5.39]` 段 | 新增段 | PASS（0 issues） |
| `AGENTS.md` 第 7 行 V138 条目 | 新增条目；历史段落沿用既有格式 | 新增段落已复核；全文保留 pre-existing issues |
| `CLAUDE.md` 第 7 行 V138 条目 | 新增条目；历史段落沿用既有格式 | 新增段落已复核；全文保留 pre-existing issues |
| `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V14 修订历史 + §13 O-05 删除 | 新增/修改行 | PASS（0 issues） |
| `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md` V6 条目 | 新增 1 行 | PASS（0 issues） |

**既有历史内容 pre-existing issues（非 v5.39 引入，不在本轮修复范围）**：

| 文档 | pre-existing issues 数 | 主要规则 | 范围 |
|------|------------------------|----------|------|
| `CHANGELOG.md` | 477 | MD022/MD032/MD031 | 第 101 行起历史 `[v5.37.1]`~`[v5.16]` 段落 |
| `AGENTS.md` | 67 | MD022/MD032/MD031 | 第 7 行起 V134~V1 历史条目 |
| `CLAUDE.md` | 45 | MD022/MD032/MD031 | 第 7 行起 V134~V1 历史条目 |
| `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md` | 20 | MD022/MD032 | 第 50-94 行历史任务/预估段 |
| `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` | 1 | MD036 | 第 73 行 §1.2 范围 bold-as-heading（既有模式，全文多处） |

**结论**：v5.39 新增/修改的所有正式 Markdown 段落均通过 markdownlint；既有历史内容的 pre-existing issues 与 v5.37.1 基线一致（v5.37.1 报告本身在严格默认规则下也有同类 issues，但已通过独立审核），不属于本轮引入的阻断项。

### 8.4 不变项

- `docs/agent-workflow/` 保持原样（未修改、未移动、未删除）
- 既有历史 HTML 保持原样
- 后端既有错误枚举未改变

## 9. 外部门禁 BLOCKED 证据

### 9.1 PWA 安装升级

```text
BLOCKED: PWA 首次安装 + v5.36 → v5.39 升级 + 离线回退 + 恢复联网 + 后台/前台
缺失资源: 真实手机设备（Android 或鸿蒙）
检查命令: 在手机浏览器访问 http://<本机IP>:8080 并安装 PWA
恢复条件: 接入真实手机设备后执行安装升级流程
```

### 9.2 Android APK / WebView

```text
BLOCKED（实体设备门禁）: 当前 debug APK 已在 redroid Android 13 容器安装并启动，WebView 页面可见；未完成实体 Android 的登录/播放/编辑/导出/离线恢复
替代证据: `scripts/redroid-smoke-v539.ps1` 以 `192.168.192.159:5554` 连接 redroid，访问主机 `192.168.192.24:8080`；不能替代实体 Android，也未关闭原生 APK 的完整后端 E2E 门禁
缺失资源: 实体 Android 设备；当前主机服务仅提供 HTTP，而原生 App 的 API 地址设置要求 HTTPS
恢复条件: 连接实体 Android，提供授权 HTTPS 后端或受信任 HTTPS 测试环境，并执行导入/编辑/素材/导出/错误脱敏/离线恢复全链路
```

### 9.3 鸿蒙浏览器/PWA/WebView

```text
BLOCKED: 鸿蒙浏览器/PWA/WebView 完整闭环
缺失资源: 鸿蒙 4.0 设备访问
检查命令: 在鸿蒙浏览器访问 http://<本机IP>:8080
恢复条件: 接入鸿蒙 4.0+ 设备
```

### 9.4 真机性能基线

```text
BLOCKED: P-03 scrub p95 < 300ms / P-04 主线程单帧 < 16ms / P-08 一分钟 1080p/H.264 真实导出耗时
缺失资源: 真实手机设备 + 真实素材（1080p H.264 一分钟视频）
检查命令: 在真实手机上执行 docs/perf/realdevice-v1.9-plan.md 中的 P-03/P-04/P-08 用例
恢复条件: 接入真实手机设备 + 真实视频素材
```

### 9.5 NAS / 弱网 / 真实素材链路

```text
BLOCKED: 目标 NAS + 弱网 + 真实素材链路
缺失资源: NAS 设备 + 真实视频素材 + 弱网模拟环境
检查命令: 配置 NAS 媒体根目录后执行端到端浏览/导入/代理流程
恢复条件: 接入 NAS 设备 + 真实素材 + 弱网模拟器
```

### 9.6 BLOCKED 说明

外部 `BLOCKED` 不掩盖内部代码、测试、文档或本机浏览器失败。所有内部项已通过全量软件门禁与本机真实 Chromium 验收。

## 10. CodeGraph 同步

每轮代码修改后执行：

```powershell
D:\Dev\npm-global\codegraph.cmd sync
```

- 状态：已同步（`[OK] Index is up to date` + `Already up to date`）
- files: 185
- nodes: 3,093
- edges: 7,826
- database: 10.78 MB
- pending files: 0

## 11. 交付前自审

| 自审项 | 答案 |
|--------|------|
| 六个 P1 是否都有可重复 RED、GREEN 和临时撤销反证？ | 是（详见 §4.1-§4.6） |
| BE-1 是否由数据库原子性保证？ | 是（INSERT…SELECT…WHERE NOT EXISTS） |
| BE-2 是否不存在死锁、伪造状态和 clips/status 不一致？ | 是（CAS + 共享锁 + 同事务） |
| 默认剪辑 Tab 是否真的没有隐藏副作用？ | 是（条件挂载 + 四个聚焦测试 + 浏览器网络监控） |
| 浏览器脚本是否测量真实控件而非变量？ | 是（`getBoundingClientRect()` 真实宽高） |
| PWA 是否在旧缓存先创建时仍返回当前首页？ | 是（`pwa.test.ts` 第 159 行测试通过） |
| 生产 UI 是否不显示敏感原始错误？ | 是（`formatError` DEV 守卫 + 19+42 项测试通过） |
| 全量 Go、Vitest、tsc、build、stress、颜色同步是否取得最终退出码？ | 是（全部 exit 0） |
| 文档是否准确区分已实现、已验证和外部 BLOCKED？ | 是（详见 §8 + §9 + §12） |
| `docs/agent-workflow/` 是否保持原样？ | 是 |
| CodeGraph 是否已同步且没有 pending files？ | 是 |
| 是否按用户授权仅执行本地 Git commit，且未执行 push/tag/分支/reset/清理？ | 是：已执行本地 commit，其他 Git 操作均未执行 |

## 12. 状态判定

- 内部代码、测试、文档、本机真实 Chromium 验收：全部通过
- 独立审核：已完成；发现并修复 P2-FLAKY-1，复测通过
- 外部门禁：5 项 BLOCKED（PWA 真机升级 / Android APK / 鸿蒙 / 真机性能 / NAS 真实素材）

**状态**: `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`

## 13. 修改文件清单

### 13.1 生产代码

- `internal/api/api.go`
- `internal/store/store.go`
- `web/public/sw.js`
- `web/src/EditorPage.tsx`
- `web/src/ExportPage.tsx`
- `web/src/GroupToolbar.tsx`
- `web/src/PreviewPlayer.tsx`
- `web/src/ProjectsPage.tsx`
- `web/src/SourceBrowser.tsx`
- `web/src/SourceLibrary.tsx`
- `web/src/StoragePanel.tsx`
- `web/src/Timeline.tsx`
- `web/src/api.ts`
- `web/src/app.css`

### 13.2 测试代码

- `internal/api/ai_plan_async_test.go`
- `internal/api/ai_plan_state_machine_v539_test.go`（新增）
- `web/src/EditorPage.test.tsx`
- `web/src/ExportPage.test.tsx`
- `web/src/GroupToolbar.test.tsx`
- `web/src/SourceLibrary.test.tsx`
- `web/src/StoragePanel.test.tsx`
- `web/src/api.test.ts`
- `web/src/pwa.test.ts`

### 13.3 浏览器验收

- `web/scripts/browser-smoke-v539.mjs`（受控服务/资产哈希/网络生命周期验收）
- `web/scripts/browser-smoke-v539.test.mjs`（脚本契约回归测试）
- `scripts/redroid-smoke-v539.ps1`（redroid 5554 替代验收脚本）
- `docs/test-results-browser-v539/`（新增，1 JSON + 19 PNG + 2 markdownlint 证据文本）

### 13.4 文档

- `docs/agent-prompt-v5.39.md`（新增）
- `docs/agent-prompt-v5.39-takeover.md`（新增）
- `docs/review-v5.39-development-report.md`（追加 V8，本报告）
- `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`
- `docs/superpowers/plans/2026-06-25-next-phase-roadmap.md`
- `.trae/specs/v1.1-ui-revamp-source-enhance/spec.md`
- `CHANGELOG.md`（追加 `[v5.39]`）
- `AGENTS.md`（追加 V140）
- `CLAUDE.md`（追加 V140）
- `.markdownlint.json`（新增，markdownlint 配置，MD013/MD060/MD041 的全局兼容配置；本轮新增/修改正式文档已单独通过 markdownlint）

### 13.5 其他

- `docs/agent-workflow/`（新增，用户私有，未修改）

## 14. 非目标

- 执行 Git push / tag / 分支 / reset / clean / 历史改写；本轮本地 commit 仅按用户明确授权执行
- 将外部门禁 BLOCKED 误报为内部代码阻断
- 重新审核 v5.20-v5.37.1 已闭合 P0/P1/P2 项（除非发现新关联问题）
- 修复与本任务无关的 P2
- 下载安装 JDK / Android Studio / SDK / 驱动 / 证书
- 提交 cookies.txt / 向 5555 推送 apk / push tag
- 新增产品功能
- 改变后端既有错误枚举
- 改动 `docs/agent-workflow/` 或既有历史 HTML

## 15. 交接

保留未纳入外部 PASS 声明的验收边界，等待实体设备/NAS/账号条件就绪后继续执行。建议下一阶段：

- PWA 真机安装升级与缓存回退矩阵
- Android APK/WebView 与鸿蒙浏览器/PWA/WebView 端到端验收
- 真机性能基线 P-03/P-04/P-08
- NAS、弱网和真实素材链路
- 外部验收证据回填后再决定后续提交或发布操作

## 16. V4 本轮新鲜复核（2026-07-29）

本节记录 2026-07-29 在基线 HEAD `5a5dadad3723a281a41e9237322c0660b230c3e7` 上重新取得的证据，不能用历史报告或前任 Agent 声明替代；它不是当前 HEAD `c726927` 的新鲜证据。主工作流仍为 `codex-engineering-workflows` / `code-review-bugfix`，按范围确认、结构化审核、系统化调试、TDD 修复、外部阻断验收、最终验证顺序执行。本轮没有执行任何 Git 写操作，也没有修改 `docs/agent-workflow/`。

### 16.1 范围与一致性

- 已重新读取根目录 `AGENTS.md`、本报告、需求 V14、路线图 V6、`.trae` 当前 spec 与 `CHANGELOG.md`，并检查当前代码、测试、文档和 UI。
- 需求 V14、路线图 V6 与当前 `EditorPage.tsx` 均以六个入口为权威：剪辑 `cut`、移动 `move`、属性 `props`、AI `ai`、素材 `src`、导出 `export`。`.trae` 中的四 Tab 内容已确认是历史原型标记，未将其误当作当前 UI。
- 当前工作区保留既有未跟踪 `docs/agent-workflow/` 与 `docs/test-results-browser-v539/markdownlint-v539-raw.txt`，没有重置、覆盖或清理。

### 16.2 本轮问题分级

| 级别 | 发现数 / 未闭合 | 结论 |
|------|------|------|
| P0 | 0 | 未发现新的内部 P0。 |
| P1 | 1 | `P1-39-AUDIT-ERR-1` 导出探测失败 500 响应泄露 proxy 绝对路径，已修复并验证。 |
| P2 | 1 / 0 | `P2-39-DOC-1` 文档摘要残留 `AGENTS/CLAUDE V136`，已统一为 V137 并复核无残留。导出历史中的 `last_error` 技术详情仍按 v5.16 约定作为已认证用户的日志入口，本轮未改变该既有契约；若后续要求隐藏路径，应单独定义范围和验收标准。 |

### 16.3 P1-39-AUDIT-ERR-1：导出探测错误路径泄露

**触发条件**：导出请求使用 proxy 回退，proxy 文件存在但探测函数返回错误。

**RED 复现**：扩展 `internal/api/api_test.go:6500` 的 `TestExportProxyFallbackProbeFails`，执行：

```text
go test -tags test ./internal/api -run '^TestExportProxyFallbackProbeFails$' -count=1 -timeout 120s
```

退出码 `1`。实际响应包含 `export probe failed: export: probe failed for proxy C:\Users\huang\AppData\Local\Temp\...\proxy.mp4: probe failed`，同时暴露绝对路径且不是通用错误消息。

**根因确认**：`internal/api/api.go:1390` 直接拼接 `werr.Error()`；`werr` 来自探测 goroutine 的包装错误，包含 proxy 路径。该结论由失败回归断言和源码追踪共同确认，不是猜测。

**GREEN 修复**：改为 `logInternalError("export probe", werr)`。完整错误只写服务端日志，客户端响应固定为 `{"error":"internal error"}`；仅改一行生产代码。

**验证**：

- 同一回归测试退出码 `0`；断言确认响应不含 `proxyPath` 且错误值严格为 `internal error`。
- `TestNoInternalServerErrorLeaksErrError` 及相邻 API/AIPlan/V539/Concurrent 测试退出码 `0`。
- 全量 Go 测试退出码 `0`，未削弱既有断言或错误枚举。

### 16.4 P2-39-DOC-1：修订号文档漂移

**触发条件**：本轮已追加 `AGENTS.md` / `CLAUDE.md` V137，但报告历史摘要和 CHANGELOG 的 v5.39 文档清单仍标为 V136。

**根因确认**：文档同步清单是上一轮 V136 的快照，追加 V137 时未同步所有摘要引用；属于文档一致性问题，不影响运行时代码。

**修复与验证**：将当前报告和 CHANGELOG 中的 V136 摘要引用统一为 V137，并将报告文档同步项更新为 V4；`rg -n 'AGENTS/CLAUDE V136|AGENTS\.md V136|CLAUDE\.md V136' docs/review-v5.39-development-report.md CHANGELOG.md` 无匹配，退出码 `0`。该 P2 已闭合，未放宽任何验收标准。

### 16.5 最终验证命令与结果

| 命令 | 结果 |
|------|------|
| `go test -tags test ./... -short -timeout 300s -count=1` | 退出码 `0`；13 个内部测试包通过。 |
| `go test -tags test ./internal/api -run 'AIPlan\|V539\|Concurrent' -count=20 -timeout 600s` | 退出码 `1`（600.383s 超时）；不是断言失败。宽正则包含多个慢路径，不能记为 PASS。 |
| `TestGenerateAIPlanConcurrentSingleFlight -count=20` | 退出码 `0`。 |
| `TestApplyRejectConcurrentStateInvariant -count=1` | 退出码 `0`；测试内部 20 轮。 |
| `TestExportCancelConcurrentNoPanic -count=20` | 退出码 `0`。 |
| `cd web && npm.cmd test` | 退出码 `0`；43 files / 850 tests。保留 jsdom Canvas `getContext` 未实现提示。 |
| `cd web && npx.cmd tsc -b --pretty false` | 退出码 `0`。 |
| `cd web && npm.cmd run build` | 退出码 `0`；Vite 8.0.16，当前 JS 333446 bytes。 |
| `cd web && npm.cmd run test:stress` | 退出码 `0`；119 tests × 10 轮，10/10 PASS。 |
| `cd web && npm.cmd run verify:viz-colors` | 退出码 `0`；11 项双源颜色约束通过。 |
| `cd web && npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | 退出码 `0`；3/3 契约测试通过。 |
| `cd web && node.exe scripts/browser-smoke-v539.mjs` | 退出码 `0`；Chromium 149.0.7827.55，3 视口 × 6 Tab = 18 组，543 控件，失败 0，页面/`.phone` 溢出 0；报告 `docs/test-results-browser-v539/report-v539.json`。 |
| `git diff --check` | 退出码 `0`；仅有 Git 将 LF 转换为 CRLF 的提示，无 whitespace error。 |

浏览器脚本使用当前 `web/dist`、自建临时 Go 服务、临时数据目录、动态端口和条件等待；资产 SHA-256 校验通过。默认剪辑 Tab 请求数为 0、WebSocket 数为 0；切入素材 Tab 后建立素材请求和 WebSocket，离开后 WebSocket 关闭。

### 16.6 外部阻断矩阵

| 验收项 | 状态 | 当前证据、缺失资源与下一步 |
|------|------|------|
| PWA 真机安装、升级、旧缓存回退 | BLOCKED | `pwa.test.ts` 与受控 Chromium 仅覆盖模拟/桌面行为；缺少实体 Android/iOS 设备，未安装、升级或伪造结果。下一步需要实体设备、已安装旧版本和可控网络。 |
| Android APK/WebView 构建与真实设备 | BLOCKED（主机子项 PASS） | 当前 `web/dist` 经 `cap copy android` 退出码 `0`，JDK 21 + SDK 下 `android\gradlew.bat assembleDebug --no-daemon --rerun-tasks` 退出码 `0`；APK 4,281,334 bytes，SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`。adb 目标是 `redroid13_x86_64` 容器，未安装或改写设备；缺少真实 Android 手机和 WebView 设备证据。 |
| 鸿蒙浏览器/PWA/WebView | BLOCKED | `hdc` 不可用且无鸿蒙设备；Chromium 结果不能替代鸿蒙浏览器/WebView。下一步需要鸿蒙 4.x 设备、hdc 和真实链路。 |
| 真机性能 P-03/P-04/P-08 | BLOCKED | 缺少实体设备与真实 4K/H.264 一分钟素材。`web/perf/bench-render.ts` 仅得到 `PASS-MOCK-INSUFFICIENT`，以非零码要求真机复核；不能据此宣称 P-04，P-03/P-08 亦未闭合。下一步需要按 V14 阈值采集 scrub p95、主线程帧耗时和真实导出时长。 |
| NAS、弱网、真实素材链路 | BLOCKED | 当前受控浏览器仅使用本机临时服务和工作区 fixture；`media` 目录 8 个文件不是外部真实素材，未提供 NAS/SMB 目标、弱网链路或账号。路径校验、并发测试和本机网络生命周期检查只能作为替代证据。下一步需要授权的测试 NAS、弱网注入方案、真实素材与测试账号。 |

外部条件阻断不等同于内部代码失败；缺失资源、替代检查和不能宣称通过的原因均已单独记录，未提交 cookies、凭据或外部验收结果。

### 16.7 CodeGraph、工作区与交接

- CodeGraph 最终 `status` 退出码 `0`、`sync` 退出码 `0`（Already up to date）：files `185`、nodes `3,093`、edges `7,827`、database `10.78 MB`、pending `0`，索引为 up to date。
- 当前工作区保留本轮修改、浏览器证据更新及既有未跟踪项；本次审核未执行 `git add`、`commit`、`push`、`tag`、分支操作、reset 或清理。
- 本报告不是“独立审核通过”结论。开发结果应交给另一位独立审核 Agent，重点复核 P1-39-AUDIT-ERR-1、导出 `last_error` 契约边界、宽正则并发超时解释、当前浏览器证据和外部阻断矩阵。

## 17. V5 当前审核收口

### 17.1 已修复的内部阻断

| 编号 | 根因 | 最小修复 | 验证 |
|------|------|----------|------|
| P2-V539-TC-1 | `v5.13-5b` 只等待按钮文案，初始化未完成时按钮仍禁用，点击不会触发转移；两处受控 Promise 解析后未等转移状态收敛。 | 点击前等待 `transfer-button` 可用；解析后等待其恢复可用。 | 首次全量曾 2 用例失败；修复后目标 3 用例通过、StoragePanel 单文件连续 5/5、前端全量 850/850。 |
| P2-V539-UIE-1 | 素材页脚本把骨架消失当作数据完成，首个 384px 视口曾只测得 13 个控件。 | 以 `全选视频` 列表操作控件作为条件等待，并新增脚本契约。 | RED 契约失败；GREEN 3/3。重新 Chromium 验收三视口素材页均为 32 控件，18 组总计 543，失败/溢出均为 0。 |

### 17.2 当前软件与 UI 门禁

- Go 全量测试：13 包通过；导出探测脱敏定向回归通过。
- 前端：`npm.cmd test` 43 文件/850 用例通过；`tsc`、生产构建、`test:stress` 10/10、颜色双源校验均通过。
- 受控 Chromium 149.0.7827.55：3 视口 × 6 Tab = 18 组，`39/33/37/23/32/17` 控件每视口，失败控件 0、页面和 `.phone` 溢出 0；默认剪辑 Tab 无素材/导出副作用，离开素材 Tab 后 WebSocket 已关闭。
- 需求 V14、路线图 V6 和 `.trae` 原型将当前权威 UI 一致定义为 6 Tab；静态源码与上述运行时验收一致。

### 17.3 交付判定

内部代码、文档、受控 Chromium UI 与软件门禁均已通过，可进入外部验收阶段；PWA 真机升级、Android/WebView 真机、鸿蒙、真机性能、NAS/弱网/真实素材五项仍为外部条件阻断，不能据当前证据宣称完整交付。

## 18. V6 外部验收复核（2026-07-30）

### 18.1 当前可执行替代检查

| 检查 | 原始命令与退出码 | 当前结果 |
|------|------------------|----------|
| 前端全量 | `cd web && npm.cmd test` → `0` | 43 files / 850 tests；jsdom Canvas `getContext` 仅为已知环境提示。 |
| StoragePanel 稳定性 | `cd web && npm.cmd run test:flake:storage` → `0` | 连续 5/5 通过，0 超时。 |
| PWA 契约 | `cd web && npx.cmd vitest run src/pwa.test.ts --reporter=verbose` → `0` | 21/21；覆盖当前缓存优先、上一版本数值回退、动态资源不缓存、立即激活。 |
| 当前 dist 浏览器 | `cd web && npm.cmd run build` → `0`；`cd web && node.exe scripts/browser-smoke-v539.mjs` → `0`；契约测试 → `0` | Chromium `149.0.7827.55`，3 视口 × 6 Tab = 18 组，543 控件，失败/页面溢出/`.phone` 溢出均为 0；JSON 的 JS `333446` bytes / CSS `4426` bytes 哈希与当前 dist 一致。 |
| Android 主机资源同步 | `web\node_modules\.bin\cap.cmd copy android`（仓库根目录）→ `0` | 当前 dist 已复制到 Android assets。错误工作目录 `cd web` 下同名命令退出 `1`（platform not added），已纠正为仓库根目录命令。 |
| Android 构建环境诊断 | 默认 Java 8 执行 Gradle → `1`（AGP 要求 JVM ≥11）；JDK 21 但未设置 SDK → `1`（SDK location not found） | 失败均为本机环境配置，不是 APK 代码结论。 |
| Android 主机构建 | `$env:JAVA_HOME='D:\Dev\Tools\MicrosoftOpenJDK21\jdk-21.0.11+10'; $env:Path="$env:JAVA_HOME\bin;$env:Path"; $env:ANDROID_HOME='D:\Dev\Android\sdk'; $env:ANDROID_SDK_ROOT='D:\Dev\Android\sdk'; android\gradlew.bat assembleDebug --no-daemon --rerun-tasks` → `0` | APK 4,281,334 bytes，SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`。 |
| Android 目标只读检查 | `adb devices -l` → `0`；`adb -s 192.168.192.159:5556 shell pm path com.newdocketcut.app` → `1` | 目标为 `redroid13_x86_64` / Android 13 / x86_64，包未安装；未执行 `adb install`。 |
| P-04 替代基准 | `cd web && npx.cmd tsx perf/bench-render.ts` → 实际进程退出码 `2` | `PASS-MOCK-INSUFFICIENT`，mock p95 `0.00ms` 仅为 JS 分发下界，不是实体设备渲染 PASS。 |

### 18.2 五项外部门禁矩阵

| 门禁 | 环境/素材 | 结论 | 缺失资源与不可宣称通过的原因 |
|------|-----------|------|--------------------------------|
| A PWA 真机安装、升级、旧缓存回退 | 当前主机 Chromium 149.0.7827.55；PWA 契约 21/21；无实体设备、无旧版本已安装实例、无可控离线网络 | **BLOCKED** | 模拟缓存测试和桌面浏览器不能证明 Android/iOS 安装、升级、旧缓存回退和离线启动。需实体 Android/iOS、旧版本安装包/已安装实例、可控网络，并保存安装/升级/离线截图与日志。 |
| B Android APK/WebView 端到端 | APK 如上；adb 设备 `redroid13_x86_64`，Android 13，x86_64；`adb shell pm path com.newdocketcut.app` 退出码 `1`，未安装 | **BLOCKED（主机子项 PASS）** | redroid 是容器，不是实体 Android；未执行安装、导入、剪辑、素材、导出或真机错误脱敏链路。需实体 Android 手机和 WebView 版本，记录 APK 指纹、设备信息、端到端截图/日志。 |
| C 鸿蒙浏览器/PWA/WebView | `hdc` 不可用；无鸿蒙 4.x 设备；Chromium 结果不能替代鸿蒙运行时 | **BLOCKED** | 缺鸿蒙设备、hdc、浏览器/PWA/WebView 版本和端到端素材链路，不能宣称通过。 |
| D 真机性能 P-03/P-04/P-08 | ffprobe：`media/1.mp4` 与 `2.mp4` 为 H.264 3840×2160、30fps、41.001667s，二者 SHA-256 均为 `7A315FE5B77061D77A14672FC0702472B446E305C3108DE017541B1FB3E21CA8`；`test-1080p-realistic.mp4` 为 H.264 1920×1080、30fps、60s、SHA-256 `E788FA52CE073A578203AEFE99CFF4D37C28CFC485D9189B2C2530DA51ABDA97`；不存在已确认的真实 4K/H.264 一分钟素材；P-04 mock 实际退出码 2 | **BLOCKED** | 当前素材不能同时满足“真实 4K/H.264 一分钟”条件；无实体设备，未采集 scrub p95、真实主线程单帧和真实导出耗时。需符合条件素材、实体设备、编码器/浏览器版本、P-03/P-04/P-08 原始数据和截图/录屏。 |
| E NAS/弱网/真实素材链路 | 工作区 fixture 仅本机；`Get-SmbConnection` 退出为拒绝访问；无授权 NAS/SMB、弱网注入、账号；Chromium 仅访问临时服务 | **BLOCKED** | 未验证 NAS 路径安全、转移、导出、恢复和弱网重试；不能用本机 fixture、路径单测或旧报告替代真实链路。需授权 NAS/SMB、测试账号、弱网注入方案和真实素材指纹。 |

### 18.3 本轮新问题与修复

| 编号 | 级别 | 触发与根因 | 修复与验证 |
|------|------|------------|------------|
| P2-V539-DOC-2 | P2，已闭合 | 本轮实测全量为 850/850，但 V5 报告与 CHANGELOG 仍写 849；CHANGELOG 还把 V4 记录的宽正则并发命令超时写成退出码 0；V4 历史段落将历史基线称为“当前 HEAD”。 | 更新报告/CHANGELOG 为 850，修正宽正则并发命令为 600.383s 超时/退出码 1，历史段落改为明确的 2026-07-29 基线语境；追加本 V6/V138 证据。未改生产行为，未放宽验收标准。 |
| P2-V539-TEST-2 | P2，已闭合，非生产缺陷 | 非 short 的 AIPlan/V539/Concurrent 20 轮集合包含设计上 95 秒的 `TestGenerateAIPlanTimeout`，实测在 600.335s 超时；单轮及 short 多轮均可通过。 | 将报告中的多轮结论改为可复现的 `-short -count=20` 证据，并保留非 short 单轮验证；未修改测试断言或生产行为。 |

### 18.4 状态、CodeGraph 与 Git 边界

- 当前交付状态：`DONE_WITH_EXTERNAL_BLOCKERS`；五项均缺少至少一个真实外部条件，不满足 `READY_FOR_DELIVERY`。
- CodeGraph 当前 `status` 退出码 `0`：files `185`、nodes `3,093`、edges `7,826`、database `10.78 MB`、pending `0`；本轮 `sync` 退出码 `0`（Already up to date）。
- 本轮文档/测试/证据修改后已执行 CodeGraph `status` 与 `sync`；未修改 `docs/agent-workflow/`，保留其未跟踪状态和原始 lint 日志。
- 本轮明确未执行 `git add`、`commit`、`push`、`tag`、分支、reset 或清理操作。

## 19. V7 新增 redroid 目标复核（2026-07-31）

### 19.1 复核范围与原始证据

| 检查 | 原始命令与退出码 | 实际结果 |
|------|------------------|----------|
| 主机可达性 | `Test-Connection 192.168.192.159 -Count 2` → `0` | ICMP 两次均为 `True`。 |
| ADB TCP 端口 | 3 秒 TCP 探测 `192.168.192.159:5554` → `0` | `tcp_open=False`；端口未建立连接。 |
| ADB 连接 | `adb connect 192.168.192.159:5554` → 工具进程 `0` | ADB 文本明确为 `cannot connect ... 由于目标计算机积极拒绝，无法连接。 (10061)`；该 ADB 版本在失败时仍返回 0，不能据此判定连接成功。 |
| ADB 设备列表 | `adb devices -l` → `0` | 仅有表头，无任何设备。 |
| 设备查询 | `adb -s 192.168.192.159:5554 shell getprop ...` → `1` | `device ... not found`；未取得型号、Android 版本、API、ABI、分辨率或路由。 |
| 浏览器与 WebView 查询 | `pm list packages` / `dumpsys webviewupdate` | 未执行成功；端点不可达，不能确认 Firefox、X 浏览器或 WebView 版本。 |

### 19.2 系统化调试记录

- 触发条件：将用户提供的 `192.168.192.159:5554` 作为 Android/redroid ADB 目标连接。
- 最小复现：执行 `adb connect 192.168.192.159:5554`，随后执行 `adb devices -l`；重复连接仍得到 Windows socket 错误 10061，设备列表为空。
- 根因结论：已确认是目标 TCP 5554 端口当前拒绝连接；尚不能进一步确认 redroid 服务未启动、端口映射变更或防火墙拦截，以上均属于未验证假设，不作为产品缺陷。
- 修复：无产品代码修复；这是外部测试资源可达性阻断。
- 验证：未执行 `adb install`，未改变目标设备状态，也未宣称 APK/WebView/浏览器通过。

### 19.3 外部矩阵增量与下一步

- B Android APK/WebView 端到端：仍为 **BLOCKED**。新增目标可达前不能安装当前 APK（SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`），不能确认 WebView、Firefox、X 浏览器或导入/剪辑/素材/导出/错误脱敏链路。
- P0/P1/P2：本轮新增内部缺陷 `0/0/0`；`192.168.192.159:5554` 属于外部条件阻断，不降级为 P2 产品缺陷。
- 解除条件：启动并暴露该 redroid 的 ADB TCP 5554，使 `adb connect` 输出 connected 且 `adb devices -l` 显示 `device`；随后才能执行 APK 安装、启动、UI/日志与浏览器替代检查。即使完成，redroid 仍只能作为 Android 容器替代证据，不能替代实体 Android 或鸿蒙设备门禁。
- 本轮未执行 Git 写操作；`docs/agent-workflow/` 未修改。

## 20. V8 redroid 5554 外部替代检查（2026-08-02）

### 20.1 范围、环境与原始证据

本轮使用用户提供的 redroid `192.168.192.159:5554`，redroid 访问本机地址为 `192.168.192.24`。测试服务由 `scripts/redroid-smoke-v539.ps1` 在当前工作区临时启动，服务健康检查通过后自动停止；没有假设本机已有服务，也没有使用旧 dist 资产或固定 sleep 作为页面完成条件。密码只通过运行时环境变量传入，没有写入脚本、日志或文档。

| 检查 | 原始命令与退出码 | 实际结果 |
|------|------------------|----------|
| ADB 连接 | `adb connect 192.168.192.159:5554` → `0` | 输出 `connected`；`adb devices -l` 显示 `device`、型号 `redroid13_x86_64`、产品 `redroid_x86_64`。 |
| 设备只读信息 | `adb shell getprop` / `wm size` / `ip route` → `0` | Android 13 / API 33 / x86_64 / `720x1350`；WebView 为 `com.android.webview 125.0.6422.113`。 |
| 浏览器只读信息 | `pm list packages` / `dumpsys package` → `0` | Firefox `153.0`；X Browser Pro `5.5.3`，均可解析 VIEW Activity。 |
| 主机服务 | `go run ./cmd/server` + `GET http://127.0.0.1:8080/health` → `0` | 健康检查第 2 次轮询通过；监听 `:8080`。 |
| redroid 到主机网络 | `adb shell toybox nc -w 3 192.168.192.24 8080` → `0` | TCP 通路成立；浏览器随后访问 `http://192.168.192.24:8080`。 |
| APK 安装 | `adb -s 192.168.192.159:5554 install -r android/app/build/outputs/apk/debug/app-debug.apk` → `0` | 输出 `Success`；APK 4,281,334 bytes，SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`。 |
| 原生 WebView 启动 | `adb shell am start -W -n com.newdocketcut.app/.MainActivity` → `0` | Activity 状态 `ok`；UIAutomator 看到 `com.newdocketcut.app` 的 `android.webkit.WebView` 和“手机视频编辑器”。 |
| Firefox PWA | 受控脚本启动/VIEW 导航 → `0` | 地址栏、导航和当前 PWA 页面文本均可见。 |
| X Browser PWA + 登录 | 受控脚本启动/VIEW 导航/运行时凭据登录 → `0` | 地址栏、导航、PWA 页面和登录后“项目”页均可见；脚本最终退出码 `0`。ADB 输入属于自动化替代证据，不等同人工触摸/键盘验收。 |

### 20.2 系统化调试与测试脚本修复

| 编号 | 级别 | 触发条件、实际输入与结果 | 根因与修复 | 验证 |
|------|------|--------------------------|------------|------|
| P2-V539-TEST-1 | P2，已闭合，非生产缺陷 | 运行时密码通过环境变量传入后，首次脚本运行退出码仍为 `0`，但 UI 未进入项目页；API 同一服务用相同账号返回 HTTP `200`。随后 UI 字段长度显示用户名被历史输入累加，密码框和登录按钮坐标在键盘滚动后变化。 | redroid X Browser 保留表单状态，脚本直接追加文本；键盘弹出后复用旧坐标，坐标点击未稳定命中。修复脚本：输入前移动到末尾并删除旧文本；每次键盘收起后重新读取字段坐标；密码框使用 Enter 触发提交；登录失败返回非零退出码。 | 脚本重新运行：网络探测、APK/WebView、Firefox、X Browser 和登录后项目页全部通过，最终退出码 `0`；无生产代码修改。 |

### 20.3 外部阻断矩阵增量

| 门禁 | 本轮新增证据 | 最终结论 | 仍缺少的条件 |
|------|--------------|----------|--------------|
| A PWA 真机安装、升级、旧缓存回退 | Firefox/X Browser 在 redroid 上访问当前 HTTP PWA 并完成登录 | **BLOCKED** | redroid 容器不能证明实体手机安装、升级、旧缓存回退、离线恢复。 |
| B Android APK/WebView | 当前 APK 在 redroid 安装/启动，WebView 可见；浏览器侧登录后项目页通过 | **BLOCKED（替代子项 PASS）** | redroid 不是实体 Android；原生 APK 当前只能看到 WebView 壳，HTTP 服务不满足原生 App HTTPS API 设置，尚未完成真实素材导入/编辑/导出/离线恢复。 |
| C 鸿蒙浏览器/PWA/WebView | 无新增鸿蒙设备证据 | **BLOCKED** | 鸿蒙设备、浏览器/PWA/WebView 版本与端到端素材链路。 |
| D 真机性能 P-03/P-04/P-08 | redroid 仅完成启动/访问/登录；没有真实手机性能采集 | **BLOCKED** | 实体设备、符合要求的真实素材、P-03/P-04/P-08 原始测量。 |
| E NAS/弱网/真实素材链路 | redroid 使用本机 HTTP 服务；未接入 NAS/弱网/真实素材 | **BLOCKED** | 授权 NAS/SMB、弱网注入、测试账号和真实素材指纹。 |

### 20.4 状态、CodeGraph 与 Git 边界

- 本轮新增内部问题分级：P0/P1/P2 = `0/0/2`；两个 P2 均为测试/验证方法问题，已闭合，不是生产代码缺陷。
- 当前交付状态仍为 `DONE_WITH_EXTERNAL_BLOCKERS`；redroid 替代证据不能将实体 Android、鸿蒙、PWA 真机、真机性能或 NAS 外部门禁改为 PASS。
- CodeGraph `status` 退出码 `0`、`sync` 退出码 `0`，索引 up to date，pending `0`；本轮最新统计 files `185`、nodes `3,093`、edges `7,826`。
- `docs/agent-workflow/` 未修改；未提交 cookies、凭据或伪造外部验收结果。Git 操作仅按用户明确授权执行本地 commit；不执行 push、tag、分支、reset 或清理。

## 21. V9 下一阶段独立审核（2026-08-03）

### 21.1 范围确认与证据边界

本轮以当前 HEAD `724ed3738bd60964ff4ca48af78eca0f41e2c120` 为基线，并重新读取根目录 `AGENTS.md`、`CLAUDE.md`、本报告、`CHANGELOG.md`、需求 V14、路线图 V6、`.trae` 当前 spec、代码、测试、UI 与 `scripts/redroid-smoke-v539.ps1`。`.trae` 的四 Tab 内容继续视为历史原型；需求 V14、路线图 V6、`EditorPage.tsx` 的当前权威入口均为六个 Tab：`cut`、`move`、`props`、`ai`、`src`、`export`。

本轮区分了三类证据：内部 Go/前端/脚本/文档静态与测试证据；redroid `192.168.192.159:5554` 的 Android 容器替代证据；实体 Android/iOS/鸿蒙、真实 NAS、真实素材、真实账号和 HTTPS 环境的外部门禁。历史 V8 报告、前任 Agent 声明和旧日志不作为本轮新鲜 PASS。浏览器验收仅使用 `web/scripts/browser-smoke-v539.mjs`；该脚本自建临时服务、临时数据目录、动态端口，构建并校验当前 `web/dist` 资产，使用条件等待，不假设 localhost 已有服务，也不以固定 sleep 判断页面完成。

### 21.2 P0/P1/P2 问题清单

| 编号 | 级别 | 状态 | 结论 |
|------|------|------|------|
| P0-V539-AUDIT-1 | P0 | 0 项 | 未发现可确认的 P0。 |
| P1-V539-SEC-1 | P1 | 已闭合 | 存储转移在 `external_storage_dirs` 为空时放行任意绝对路径写入；已 fail-closed 修复并回归。 |
| P1-V539-TEST-1 | P1 | 已闭合（web dist） | redroid 脚本原先未强制当前 web dist、端口隔离和关键失败传播；这些边界已修复并通过契约/实际替代检查。 |
| P1-V539-REQ-1 | P1 | 已闭合（V10） | V14 L-17 已贯通 `ffprobe -count_frames`/文件 stat、Store 迁移/API/Type/UI；内部回归通过，真实素材仍属于外部 E 门禁。 |
| P1-V539-SEC-2 | P1 | 未闭合 | 导入请求在异步排队前校验路径，异步 `processImport` 继续使用原始路径，没有文件句柄/不可变副本边界；NAS/符号链接竞态未被真实环境复现，但代码缺口已确认。 |
| P1-V539-APK-1 | P1 | 已闭合（V11） | redroid 脚本现从当前 web dist 执行 Capacitor copy 与 Gradle assembleDebug，校验构建失败/新鲜时间戳；APK 内当前 dist 资产逐文件 hash 一致。 |
| P1-V539-EXT-1 | P1 外部边界 | BLOCKED | 当前 cmd/server 只有 HTTP 监听；缺少原生 App 要求的 HTTPS 后端、实体设备和 P-03/P-04/P-08 真实测量，属于外部验收与部署条件，不伪装成内部 PASS。 |
| P2-V539-SEC-3 | P2 | 未闭合 | AI 轻量状态和导出详情向已认证前端返回 `last_error` 技术原文；普通错误 UI 已脱敏，但详情契约仍可能暴露路径/内部信息。 |
| P2-V539-DOC-1 | P2 | 未闭合 | 需求 V14 §13 已废弃 O-05，但需求验收表仍保留带删除线的历史 O-05 行，存在当前表格与权威章节并存的文档漂移。 |
| P2-V539-TEST-2 | P2 | 未闭合 | redroid 登录密码不写入脚本/日志，但配置登录时通过 `adb shell input text` 作为子进程参数传递，仍有本机进程可见性风险。 |
| P2-V539-TEST-3 | P2 | 未闭合 | BaseUrl 参数与脚本内部固定的 127.0.0.1:8080 健康检查、192.168.192.24:8080 TCP 探测不一致，自定义主机/端口可能检查错误服务。 |
| P2-V539-SEC-4 | P2 | 未闭合 | ExternalStorageDirs 非法项当前以 warning 保留，运行时再次按工作目录解析，配置硬化仍可改进。 |
| P2-V539-TEST-4 | P2 | 未闭合 | topActivity 空值现在不会崩溃，但没有纳入失败聚合；ADB top activity 查询失败仍可能随脚本 exit 0。 |

没有把条件轮询中的 `Start-Sleep -Milliseconds 250/500` 判为固定等待缺陷：它们位于 `Wait-Ui`/健康检查循环中，每轮先读取 UI/HTTP 条件并在满足时立即退出；浏览器脚本契约也只禁止固定的页面完成等待。没有使用 mock p95、redroid、桌面 Chromium 或工作区 fixture 宣称 P-03/P-04/P-08 真实 PASS。

#### P1-V539-SEC-1：空外部白名单导致存储转移任意路径写入

- **文件/行号**：`internal/api/api.go:3579-3631`，回归测试 `internal/api/storage_v512_transfer_test.go:134-169`。
- **触发与实际输入**：构造登录会话，`DataDir` 内准备 `proxy/1.mp4`，`external_storage_dirs` 为空，POST `/api/storage/transfer`，`target_dir` 使用独立的绝对临时目录。RED 命令 `go test -tags test ./internal/api -run '^TestStorageTransferHandlerRequiresExternalWhitelist$' -count=1 -timeout 60s` 退出码 `1`；修复前实际发生文件转移并得到 HTTP `200`，不是猜测。
- **根因**：原条件只有在白名单非空且路径不匹配时才拒绝；白名单为空时跳过了校验，绝对路径写入直接进入异步转移。
- **修复**：先要求 `len(ExternalStorageDirs) > 0`，返回固定 `external_storage_dirs whitelist is required`；再无条件执行 `pathInExternalDirsOnly`。同步合法转移 fixture、配置结构注释和 `config.example.yaml`，没有放宽路径断言。
- **验证**：针对测试、`StorageTransfer|PathInExternalDirsOnly` 相邻测试均退出码 `0`；Go 全量回归退出码 `0`。该内部 P1 已闭合。

#### P1-V539-TEST-1：redroid 替代脚本失败传播和旧 dist 风险

- **文件/行号**：`scripts/redroid-smoke-v539.ps1:148-254`，脚本契约 `web/scripts/browser-smoke-v539.test.mjs:31-47`。
- **触发与实际输入**：原脚本可以在未强制构建当前 `web/dist`、未检查已有 `8080` 监听、健康检查/安装/启动/浏览器页面失败未统一汇总时继续结束；首次新增契约测试 RED 退出码 `1`，两项契约失败。一次 redroid 实际运行还暴露 `$top.Output` 无匹配时的空值处理问题，退出码 `1`，traceback 已保留在本轮日志中。
- **根因**：脚本把若干步骤的输出作为信息打印，没有形成统一的失败集合；服务和资产边界也没有在脚本入口强制建立。
- **修复**：启动服务前拒绝目标端口已有 listener；进入 `web` 执行 `npm.cmd run build` 并检查 `$LASTEXITCODE`；健康检查失败读取 job 输出并抛错；安全读取 top activity；对健康、TCP、APK、App、WebView、Firefox/X Browser 页面和配置登录失败统一输出 `redroid_failure` 并 `exit 5`。
- **验证**：`npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` 退出码 `0`，5/5；PowerShell 7 `pwsh.exe -NoProfile -File .\scripts\redroid-smoke-v539.ps1` 退出码 `0`。脚本重新构建当前 Vite 产物，APK 安装/启动/WebView/Firefox/X Browser 页面可见；当前 web dist 的失败传播边界已闭合，预存 APK 来源另见 P1-V539-APK-1。所有运行结果仍只属于 redroid 替代证据。

#### P1-V539-APK-1：APK 预存工件来源（V11 已闭合内部 provenance）

- **文件/行号**：`scripts/redroid-smoke-v539.ps1:9-67,220`；契约回归 `web/scripts/browser-smoke-v539.test.mjs:38-45`。
- **RED 复现**：新增契约测试在旧脚本上退出码 `1`，缺少 `cap.cmd`/`assembleDebug`；首次实际 GREEN 尝试退出码 `1`，因从仓库根目录调用 Gradle，日志为 `does not contain a Gradle build`。
- **根因**：脚本只构建当前 web dist 并直接安装旧 APK；加入构建后又错误地使用仓库根目录作为 Gradle 工作目录。
- **修复**：当前 dist 构建成功后，脚本校验 Java/Android SDK，执行 `cap copy android`，进入 `android` 项目目录执行 `assembleDebug --no-daemon --rerun-tasks`，校验 APK 产物时间戳，任一步失败即非零退出；支持 `V539_JAVA_HOME`/`V539_ANDROID_SDK` 或对应标准环境变量，不下载安装工具。
- **验证**：契约测试 `6/6` 退出码 `0`；修复后 PowerShell 7 脚本退出码 `0`，web build/cap copy/Gradle/APK 安装均成功。APK 为 4,281,454 bytes，SHA-256 `5F02332FC919DF5D0F3652F3DDC5F5E93B7B214FD48D0AEB73842457D741130A`；逐文件比较 APK `assets/public` 与当前 `web/dist` 的 23 个文件，`mismatches=0`。redroid 仍仅是容器替代证据，不是实体 Android PASS。

#### P1-V539-REQ-1：V14 L-17 素材帧数/文件大小契约（V10 已闭合内部部分）

- **文件/行号**：`internal/media/probe.go:21-26,42-55,63-100`；`internal/store/store.go:46-78,203-218,594-897`；`internal/api/api.go:981-999,2708-2726,5056-5059`；`web/src/api.ts:39,217`；`web/src/SourceLibrary.tsx:4,113-125`。
- **触发与实际输入**：V9 静态审核确认素材卡收到 `frame_count`/`file_size` 字段后仍不显示。RED 运行 `go test -tags test ./internal/media -run '^TestParseProbe$' -count=1 -timeout 60s` 退出码 `1`（`Meta.FrameCount undefined`）；前端 `npx.cmd vitest run src/SourceLibrary.test.tsx -t 'renders horizontal card with thumbnail and metadata' --reporter=verbose` 退出码 `1`，实际 DOM 缺少 `2,490` 和 `12.3 MB`。
- **根因**：旧实现没有视频帧数解析、文件 stat、sources 列/迁移、API/Type/UI 字段链路。
- **修复**：`Probe` 使用 `ffprobe -count_frames`，解析 video `nb_frames`，无值时回退 `nb_read_frames`，并从同一输入路径读取 `FileSize`；Store 新增 `frame_count`/`file_size` 默认列并贯通 Update/Get/List/Find/Orphan/Duplicate/Relink；导入、重链和 probe-file API 传递字段；SourceLibrary 用已有 `fmtFrames`/`fmtSize` 展示帧数、文件大小和码率。没有用时长×帧率估算，也没有降低已有断言。
- **验证**：RED 后 GREEN：`go test -tags test ./internal/media -run 'ParseProbe' -count=1 -timeout 60s`、`go test -tags test ./internal/store -run 'Source(FrameCountAndFileSize|WaveformPath)' -count=1 -timeout 120s`、`npx.cmd vitest run src/SourceLibrary.test.tsx -t 'renders horizontal card with thumbnail and metadata' --reporter=verbose` 和 `npx.cmd tsc -b --pretty false` 均退出码 `0`；存储/API 相邻测试退出码 `0`。这些是内部契约证据，不是真实 NAS/真实素材或外部设备 PASS；真实素材验证仍属于 E 门禁。

#### P1-V539-SEC-2：异步导入路径 TOCTOU

- **文件/行号**：初始路径检查和排队逻辑 `internal/api/api.go:774-797`（批量入口 `:800-883`）；异步消费 `internal/api/api.go:884-940` 的 `processImport`。
- **触发与实际输入**：HTTP 导入提交一个通过 `pathAllowed` 的绝对路径后，任务排队；异步函数接收原始 `body.Path`/批量 `p`，随后将其直接传给 `ProbeFn`/ffprobe 和 ffmpeg。当前没有授权 NAS/SMB 或符号链接替换环境，因此没有把竞态写成已发生的外部利用结果；代码中“校验后延迟使用原始路径、无 fd/副本”的条件是可复核确认的。
- **根因**：路径安全边界只覆盖请求时刻，异步执行期间文件可被替换、链接目标可变化或 NAS 内容可变化，且外部命令按路径重新打开文件。
- **修复**：本轮未修复。安全修复需要在跨平台媒体探测/代理链路中选择打开文件句柄、受控副本或每个外部命令的不可变输入策略，并用 NAS/弱网/符号链接回归验证；不能用一次异步前置重校验宣称消除 TOCTOU。
- **验证**：已完成源码调用链审核，未完成真实 NAS 复现；因此保持 P1 未闭合，并列入外部 E 门禁和后续工程任务。

#### P1-V539-EXT-1：HTTPS、真实性能和实体设备外部边界

- **文件/行号**：`cmd/server/main.go:123-126` 使用普通 `ListenAndServe`；`internal/config/config.go:109-115` 只对 `SameSite=None`/HTTPS 做告警，没有 TLS 监听配置；`web/perf/bench-render.ts:6-8` 明确 mock/headless 不是真实性能测量。
- **触发与实际输入**：原生 App API 设置要求 HTTPS，但当前 redroid 替代脚本和主机服务使用 `http://192.168.192.24:8080`；P-03/P-04/P-08 没有实体设备、真实素材和原始数据。该状态已由实际 listener/脚本输出与静态代码共同确认，不是把 redroid 或 Chromium 当真机。
- **根因**：HTTPS 需要受信任证书/反向代理或服务端 TLS 部署条件；性能门禁需要真实设备和素材，当前工作区没有这些外部资源。
- **修复**：本轮不伪造配置、不改为假 HTTPS、不用 mock 替代；记录为 P1 外部阻断。后续需提供真实 HTTPS 端点、实体设备、设备/浏览器/编码器版本和 P-03/P-04/P-08 原始数据后再验收。
- **验证**：A-E 矩阵中 B、D 仍 BLOCKED；`bench-render` 实际子进程退出码 `2` 且输出 `PASS-MOCK-INSUFFICIENT`。

#### P2-V539-SEC-3、P2-V539-DOC-1、P2-V539-TEST-2

- `P2-V539-SEC-3`：`internal/api/api.go:102,6134-6163` 和 `web/src/ExportPage.tsx:87,289,350,594` 保留并展示 `last_error` 技术原文；这是静态确认的输出契约，不是猜测。普通 `formatError` UI 脱敏已在既有基线验证；本轮未改变已认证用户“查看详情”契约，后续需定义路径/内部错误清洗后的详情格式并加 API/UI 回归。
- `P2-V539-DOC-1`：需求表的 O-05 行仍存在于 V14 文档，但 §13 已标记删除；这是文档一致性问题，不影响当前运行时。后续需在正式需求修订中删除或明确“历史记录”分区，并追加该文档自身修订历史。
- `P2-V539-TEST-2`：`scripts/redroid-smoke-v539.ps1:58-111` 的配置登录最终通过 ADB 输入密码；密码未硬编码、未打印、未写入工作区，但操作系统进程参数/ADB 调用链可能短暂可见。没有账号时本轮未尝试登录，未伪造登录结果；后续应采用不暴露命令参数的输入通道并增加受控验证。
- `P2-V539-TEST-3`：`scripts/redroid-smoke-v539.ps1:175,191` 分别固定使用 `127.0.0.1:8080` 和 `192.168.192.24:8080`，没有从 `BaseUrl` 派生健康检查/ADB TCP 目标。默认参数下实际通过，自定义 BaseUrl 场景未验证；后续需明确服务监听端口和参数契约并补回归。
- `P2-V539-SEC-4`：`internal/config/config.go:264-326` 对非法外部目录条目主要记录 warning，运行时 helper 仍会按当前工作目录解析。当前存储转移已对空白白名单 fail-closed，但非法配置项的启动期拒绝策略仍可硬化；后续补配置边界测试。
- `P2-V539-TEST-4`：`scripts/redroid-smoke-v539.ps1:221-223` 对 top activity 无匹配时输出空字符串并继续；这已修复崩溃，但没有把 top 查询失败纳入 `$failures`。后续在不把非关键诊断误判为 App 失败的前提下定义严格性并补契约。

### 21.3 最终命令、退出码和测试统计

API 多轮实际执行命令原文为：`go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s`；表格中的 `\|` 仅为 Markdown 表格转义，不改变实际正则。

| 命令 | 退出码/统计 | 结论 |
|------|-------------|------|
| `git diff --check` | `0` | 无 whitespace error；Git 仅提示 LF/CRLF 转换。 |
| `D:\Dev\npm-global\codegraph.cmd status` | `0` | 最终统计见 §21.6。 |
| `D:\Dev\npm-global\codegraph.cmd sync` | `0` | `Already up to date`。 |
| `go test -tags test ./... -short -timeout 300s -count=1` | `0`；13 个 Go 测试包通过，`internal/api` 约 53.247s | 全量后端回归通过。 |
| `go test -tags test ./internal/api -short -run 'AIPlan\|V539\|Concurrent' -count=20 -timeout 600s` | `0`；20 轮，`internal/api` 161.742s | 多轮并发/AIPlan/V539 通过。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | `0`；90.431s | 单轮设计内置 95 秒 mock 延迟测试通过；不属于生产超时缺陷。 |
| `cd web; npm.cmd test` | `0`；43 files / 852 tests | 全量前端通过；保留 jsdom Canvas 环境提示，不作为失败。 |
| `cd web; npx.cmd tsc -b --pretty false` | `0` | TypeScript 构建检查通过。 |
| `cd web; npm.cmd run build` | `0`；Vite 8.0.16，61 modules，JS 333.44 kB，CSS 4.42 kB | 当前 `web/dist` 构建通过。 |
| `cd web; npm.cmd run test:stress` | `0`；119 tests × 10，10/10 | 前端压力回归通过。 |
| `cd web; npm.cmd run verify:viz-colors` | `0`；11 项双源一致 | 可视化颜色约束通过。 |
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | `0`；5/5 | 浏览器和 redroid 脚本契约通过。 |
| `cd web; node.exe scripts/browser-smoke-v539.mjs` | `0`；3 视口 × 6 Tab = 18 组，控件总数 543，失败 0，页面/phone 溢出 0 | 唯一允许的 v5.39 浏览器验收脚本通过，报告为当前构建生成。 |
| `cd web; npx.cmd tsx perf/bench-render.ts` | 实际子进程 `2` | 输出 `PASS-MOCK-INSUFFICIENT`；p50/p95/p99 仅为 mock JS 分发下界，不能作为 P-04 PASS。 |
| `pwsh.exe -NoProfile -File .\scripts\redroid-smoke-v539.ps1` | `0` | redroid 替代检查通过其限定的安装/启动/WebView/浏览器页面子项；登录未尝试。 |

补充的非最终命令结果：在仓库根目录误执行 `npm.cmd run build` 退出码 `1`（根目录无该 script），随后改为 `cd web` 后通过；用 Windows PowerShell 5.1 执行 UTF-8 `redroid-smoke-v539.ps1` 退出码 `1` 并在 `:83` 产生中文字符串解析 traceback，按项目要求改用 PowerShell 7 后通过。这两项是调用环境/工作目录错误，不被写成生产缺陷。

### 21.4 redroid 替代证据

当前目标 `192.168.192.159:5554`，访问主机 `192.168.192.24`，服务地址 `http://192.168.192.24:8080`。最新 PowerShell 7 脚本输出：健康检查第 2 次轮询通过，主机 TCP 探测 `0`，APK 安装 `0`，APK 4,281,334 bytes，SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`，原生 Activity 启动 `0`，WebView UI 可见；WebView `com.android.webview 125.0.6422.113`；Firefox 与 X Browser 的启动、地址栏、导航、当前 PWA 页面文本均可见。设备是 redroid `redroid13_x86_64` / Android 13 / x86_64，非实体 Android。

输出同时明确：`browser_login_attempted=False`、`browser_login_ready=False`、`browser_login_detail=未提供运行时测试密码`。因此本轮没有登录 PASS，也没有读取、提交或保存账号密码。原生 APK 只证明 WebView 壳启动，不能替代实体设备上的登录、导入、编辑、素材、导出、错误脱敏和离线恢复；当前主机服务为 HTTP，而原生 App API 设置要求 HTTPS，未伪造 HTTPS 配置绕过。

### 21.5 A-E 外部验收阻断矩阵

| 门禁 | 状态 | 当前新鲜证据 | 仍缺少的设备/素材/账号/网络条件 |
|------|------|--------------|--------------------------------|
| A. PWA 真机安装、升级、旧缓存回退、离线恢复 | **BLOCKED** | redroid/Chromium/PWA 契约不能证明实体手机安装升级；没有真实旧版本实例、网络切换和离线恢复截图/日志。 | 实体 Android/iOS 手机；已安装旧版本；可控在线/离线网络；安装、升级、旧缓存回退、恢复的原始截图和日志。 |
| B. Android APK/WebView | **BLOCKED**（redroid 替代子项有条件通过） | redroid APK 安装/启动、WebView 可见、Firefox/X Browser 页面可见；APK 指纹与 WebView 版本已记录；登录未尝试。 | 实体 Android 型号、Android/WebView 版本和手工/真实触控证据；原生 HTTPS 服务；真实账号；原生登录、导入、编辑、素材、导出、错误脱敏、离线恢复日志/截图。 |
| C. 鸿蒙浏览器/PWA/WebView | **BLOCKED** | 无鸿蒙设备或 `hdc`/浏览器/WebView 现场证据；redroid 和 Chromium 不具替代资格。 | 真实鸿蒙设备、系统/浏览器/WebView 版本、PWA 安装与素材链路、真实账号和截图/日志。 |
| D. 真机性能 P-03/P-04/P-08 | **BLOCKED** | 没有实体设备、原始性能数据或合格的真实素材；`bench-render.ts` 实际退出码 `2` 且标记 `PASS-MOCK-INSUFFICIENT`，不计 PASS。 | 实体设备、真实 4K/H.264 一分钟视频；P-03 scrub p95、P-04 主线程单帧、P-08 一分钟真实导出原始数据；设备/浏览器/编码器版本和截图/录屏。 |
| E. NAS/弱网/真实素材 | **BLOCKED** | 没有授权 NAS/SMB、测试账号、弱网注入和真实素材指纹；本机临时服务、路径单测、redroid 和工作区 fixture 不能替代浏览/导入/代理/编辑/导出/失败恢复链路。 | 授权 NAS/SMB 地址与权限、测试账号、弱网注入方案、真实素材及 SHA-256/来源；完整链路日志和失败恢复证据。 |

### 21.6 CodeGraph、工作区与 Git 状态

- CodeGraph 最终命令 `D:\Dev\npm-global\codegraph.cmd status` 和 `sync` 均为退出码 `0`；最终统计为 files `185`、nodes `3,096`、edges `7,751`、database `10.84 MB`、pending `0`，索引 `up-to-date`，sync 输出 `Already up to date`。
- 当前分支为 `main`，HEAD 仍为 `724ed37`；工作区包含本轮代码、测试、脚本、配置和当前浏览器报告/截图修改，以及既有未跟踪 `docs/agent-workflow/`、`docs/test-results-browser-v539/markdownlint-v539-raw.txt`。本轮没有重置、覆盖或清理它们。
- 本轮明确未执行 `git add`、`git commit`、`git push`、`git tag`、分支创建/切换、`git reset` 或 `git clean`；没有提交 cookies、凭据或伪造外部验收结果；没有修改 `docs/agent-workflow/`。

### 21.7 未完成事项、风险与下一步

1. 先由另一位独立审核 Agent 对本 V11 当前源码、四项已闭合 P1、两项未闭合 P1、外部 P1、`last_error` 契约和全部证据重新复核；本报告不作“独立审核通过”结论。
2. P1-V539-APK-1 内部 provenance 已在 V11 闭合；仍不得把 redroid APK 安装/启动升级为实体 Android 或 B 门禁 PASS。
3. P1-V539-REQ-1 内部契约已在 V10 闭合；仍需真实素材/NAS 证据验证 E 门禁，不得把内部 fixture 回归写成真实素材 PASS。
4. 设计并实现 P1-V539-SEC-2 的不可变导入输入边界，再用授权 NAS/SMB、符号链接/路径替换、弱网和失败恢复证据验证；在此之前不能关闭 E。
5. 明确 `last_error` 的安全详情策略，修订 O-05 历史表格表达，替换 ADB 密码参数传递方式，收敛 BaseUrl/配置/topActivity P2，并分别补 API/UI/脚本回归。
6. 获取 A-E 所需实体设备、真实账号、HTTPS 服务、NAS/弱网方案和真实素材后，逐项产生带设备/版本/指纹/原始数据/截图/日志的 PASS 或继续 BLOCKED。redroid 替代证据不能升级为真实外部 PASS。

### 21.8 V9 阶段独立审核 Agent 复核结果（历史交接）

独立 Agent Confucius（Agent ID `019fc504-9e60-7a41-b510-9a06003a189b`）在 V9 阶段执行了只读静态交叉审核，未修改文件、未执行 Git 写操作、未读取或输出 cookies/凭据，也未用其静态结果代替运行时测试。其历史结论为：新增 P0 `0`、新增 P1 `0`；确认 `ExternalStorageDirs` fail-closed、当前 web build/端口拒绝/失败聚合/topActivity 空值修复；当时确认 L-17 帧数/大小、异步导入 TOCTOU、HTTPS/真实性能/实体设备边界仍未闭合，并补充 BaseUrl、非法外部目录配置、topActivity 失败聚合三个 P2。该结果仅作为 V9 交接背景，不替代 V10 当前复核。

## 22. V10 L-17 元数据契约收口（2026-08-03）

### 22.1 当前结论和问题分级

V10 只修复已确认的内部 L-17 契约缺口，未改变外部验收标准：

| 级别 | 当前状态 | 项目 |
|------|----------|------|
| P0 | `0` | 未发现可确认 P0。 |
| P1 已闭合 | `4` | 空外部白名单 fail-closed；redroid 脚本当前 dist/失败传播；V14 L-17 `frame_count`/`file_size` 内部链路；APK provenance（V11）。 |
| P1 未闭合 | `2` | 异步导入路径 TOCTOU；HTTPS/真实性能/实体设备/NAS/真实素材外部边界。 |
| P2 未闭合 | `6` | `last_error` 技术详情、O-05 历史表格漂移、ADB 密码参数、BaseUrl 不一致、非法外部目录配置、topActivity 失败聚合。 |

P1-V539-REQ-1 和 P1-V539-APK-1 的修复范围是内部代码/测试/协议/脚本；没有真实素材、NAS、手机或 HTTPS 端到端证明，因此不能把内部 P1 的闭合扩大解释为 A-E 外部 PASS。P1-V539-SEC-2 和 P1-V539-EXT-1 仍保持未闭合或 BLOCKED，详见 §21.2 及本节 §22.5。

### 22.2 TDD 复现、根因、修复与验证

#### P1-V539-REQ-1：素材帧数/文件大小

- **复现**：Go RED 命令 `go test -tags test ./internal/media -run '^TestParseProbe$' -count=1 -timeout 60s` 退出码 `1`，首个错误为 `Meta.FrameCount undefined`；前端 RED 命令 `npx.cmd vitest run src/SourceLibrary.test.tsx -t 'renders horizontal card with thumbnail and metadata' --reporter=verbose` 退出码 `1`，实际 DOM 只有旧的 `8.5 Mbps` 行，缺少 `2,490` 和 `12.3 MB`。
- **根因**：旧 `media.Meta` 未解析 `nb_frames`，`Probe` 未读取文件大小；`sources` 没有两列，Store 查询/复制/重链未承载字段，API/Type/UI 也没有消费字段。
- **修复**：`internal/media/probe.go` 增加 `FrameCount int64`/`FileSize int64`，使用 `ffprobe -count_frames`，解析 `nb_frames` 并回退 `nb_read_frames`，对同一输入执行 `os.Stat`；`internal/store/store.go` 增加 `frame_count`/`file_size` 迁移默认列并贯通所有 source 读写路径；`internal/api/api.go` 在导入、重链和 `/probe-file` 返回字段；`web/src/api.ts` 与 `SourceLibrary.tsx` 增加协议和展示。字段单位为帧数和字节，不用估算值。
- **验证**：GREEN 命令 `go test -tags test ./internal/media -run 'ParseProbe' -count=1 -timeout 60s`、`go test -tags test ./internal/store -run 'Source(FrameCountAndFileSize|WaveformPath)' -count=1 -timeout 120s`、`npx.cmd vitest run src/SourceLibrary.test.tsx -t 'renders horizontal card with thumbnail and metadata' --reporter=verbose`、`npx.cmd tsc -b --pretty false` 均退出码 `0`；API 相邻回归 `go test -tags test ./internal/api -short -run 'Source|Relink|Import|StorageTransfer|Probe|V539' -count=1 -timeout 180s` 退出码 `0`；素材库全文件 `npx.cmd vitest run src/SourceLibrary.test.tsx --reporter=dot` 为 19/19，退出码 `0`。新增 Store 测试覆盖 Get/List/Find/Orphan/Duplicate/Relink 传播。
- **边界**：手工生成的短 MP4 仅用于确认 ffprobe 的 `nb_frames`/`nb_read_frames` 语义，不是 V14 真实素材验收；真实 4K/H.264 素材、NAS 和设备证据继续放在 E/D 门禁中。

### 22.3 最终验证命令和退出码

以下表格已按当前工作区重新执行；设计内置 `TestGenerateAIPlanTimeout` 的约 95 秒 mock 延迟单轮单独记录，没有把宽集合非 short 命令的 600 秒上限当作生产缺陷。浏览器验收只使用 `web/scripts/browser-smoke-v539.mjs`，脚本自行构建当前 dist、启动临时服务并条件等待。

API 多轮实际执行命令原文为：`go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s`。

| 命令 | 退出码/统计 | 结论 |
|------|-------------|------|
| `git diff --check` | `0` | 无 whitespace error；仅有 LF/CRLF 转换提示。 |
| `D:\Dev\npm-global\codegraph.cmd status` | `0` | files `185`、nodes `3,102`、edges `7,679`、DB `10.97 MB`、pending `0`，up to date。 |
| `D:\Dev\npm-global\codegraph.cmd sync` | `0` | `Already up to date`。 |
| `npx.cmd --no-install markdownlint-cli2 "AGENTS.md" "CLAUDE.md" "CHANGELOG.md" "docs/review-v5.39-development-report.md" ".trae/specs/v1.1-ui-revamp-source-enhance/spec.md" ".trae/specs/v1.1-ui-revamp-source-enhance/tasks.md" ".trae/specs/v1.1-ui-revamp-source-enhance/checklist.md"` | `1`；报告记录原始输出 `629` issues | 严格默认规则检查发现既有历史文档格式问题；未把该结果伪装成全库 PASS。本轮 V10 新增表格中的正则竖线问题已修正，未扩大范围修整历史文档。 |
| `go test -tags test ./... -short -timeout 300s -count=1` | `0`；13 个 Go 测试包通过，`internal/api` `52.774s` | 全量后端短回归通过。 |
| `go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` | `0`；20 轮，`internal/api` `307.491s` | 多轮并发/AIPlan/V539 通过；耗时不等于生产缺陷。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | `0`；`90.534s` | 单轮设计内置约 95 秒 mock 延迟测试通过，单独记录。 |
| `cd web; npm.cmd test` | `0`；43 files / 852 tests | 全量前端通过；Canvas jsdom 提示不计失败。 |
| `cd web; npx.cmd tsc -b --pretty false` | `0` | TypeScript 构建检查通过。 |
| `cd web; npm.cmd run build` | `0`；Vite 8.0.16，61 modules，JS `333.66 kB`，CSS `4.42 kB` | 当前 `web/dist` 构建通过。 |
| `cd web; npm.cmd run test:stress` | `0`；119 tests × 10，10/10 | 前端压力回归通过。 |
| `cd web; npm.cmd run verify:viz-colors` | `0`；11 项双源一致 | 可视化颜色约束通过。 |
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | `0`；5/5 | 浏览器/redroid 脚本契约通过。 |
| `cd web; node.exe scripts/browser-smoke-v539.mjs` | `0`；3 视口 × 6 Tab = 18 组，543 控件，失败 0，页面/phone 溢出 0 | 唯一允许的 v5.39 浏览器验收脚本通过，报告由当前构建生成。 |
| `cd web; npx.cmd tsx perf/bench-render.ts` | 实际子进程 `2` | 输出 `PASS-MOCK-INSUFFICIENT`；只记录 mock JS 分发下界，不作为 P-04 PASS。 |
| `pwsh.exe -NoProfile -File .\scripts\redroid-smoke-v539.ps1` | `0`；健康第 8 次轮询，APK/WebView/浏览器子项通过 | redroid 替代证据；不升级实体设备门禁，未提供运行时密码所以未尝试登录。 |

### 22.4 redroid 替代证据

当前 redroid `192.168.192.159:5554`、访问主机 `192.168.192.24`。最近一次脚本在 V10 代码前后均必须重新确认：脚本构建当前 `web/dist`，健康轮询、主机 TCP、APK 安装、Activity、WebView 和 Firefox/X Browser 页面条件均通过；设备为 redroid13_x86_64 / Android 13 / x86_64，WebView `125.0.6422.113`，APK SHA-256 `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13`。脚本没有运行时密码时输出 `browser_login_attempted=False`，不把登录写成 PASS。该证据只能说明 Android 容器替代子项，不能替代实体 Android、鸿蒙、PWA 真机、人工触控或 HTTPS 原生 API。

### 22.5 A-E 外部阻断矩阵和缺失条件

| 门禁 | 状态 | 当前结论 | 必须补齐的真实条件 |
|------|------|----------|--------------------|
| A PWA 真机安装/升级/旧缓存回退/离线恢复 | **BLOCKED** | redroid、受控 Chromium 和历史报告均不能关闭实体手机门禁。 | 真实手机、已安装旧版本、可控在线/离线网络、安装/升级/回退/恢复截图与日志。 |
| B Android APK/WebView | **BLOCKED**（redroid 替代子项有条件通过） | redroid 可安装/启动/看到 WebView；没有实体设备原生链路，当前服务只有 HTTP，原生 App 要求 HTTPS。 | 实体 Android 型号、Android/WebView 版本、当前源同源 APK provenance、HTTPS 后端、真实账号，以及登录/导入/编辑/素材/导出/错误脱敏/离线恢复日志截图。 |
| C 鸿蒙浏览器/PWA/WebView | **BLOCKED** | 无真实鸿蒙设备和版本证据；redroid/Chromium 不具替代资格。 | 鸿蒙设备、浏览器/WebView 版本、PWA/素材链路、真实账号、原始截图日志。 |
| D 真机 P-03/P-04/P-08 | **BLOCKED** | mock/headless 只可作诊断；redroid、桌面 Chromium、fixture 均不能报真实 PASS。 | 实体设备、真实 4K/H.264 一分钟素材、scrub p95、主线程单帧、一分钟真实导出原始数据及设备/浏览器/编码器版本。 |
| E NAS/SMB/弱网/真实素材 | **BLOCKED** | 当前没有授权 NAS、SMB 测试账号、弱网注入或真实素材指纹；异步导入 TOCTOU 也未在真实 NAS 复现。 | 授权 NAS/SMB 地址与权限、测试账号、弱网方案、真实素材 SHA-256/来源，以及浏览/导入/代理/编辑/导出/失败恢复证据。 |

### 22.6 CodeGraph、工作区、Git 与下一步

- 本轮只执行普通文件编辑和验证命令；明确未执行 `git add`、`commit`、`push`、`tag`、分支、`reset`、`clean`，未修改 `docs/agent-workflow/`，未提交 cookies/凭据或伪造外部验收结果。
- 工作区继续保留前任/本轮未提交改动和用户范围外的未跟踪 `docs/agent-workflow/`、`docs/test-results-browser-v539/markdownlint-v539-raw.txt`；不得清理或覆盖。
- 下一步条件：先由另一位独立审核 Agent 复核 V11 当前源码、TDD 证据、最终命令和本矩阵；随后在取得实体设备、HTTPS、NAS、账号、弱网和真实素材后逐项重跑 A-E，并设计/验证不可变导入输入策略。当前结果不是“独立审核通过”。

### 22.7 V10 独立复核交接（V11 前历史记录）

Confucius（Agent ID `019fc504-9e60-7a41-b510-9a06003a189b`）在 V11 前对 V10 工作区执行过只读静态复核：未修改文件、未执行 Git 写操作、未运行测试或构建、未读取或输出凭据。其当时新增问题分级为 P0/P1/P2 `0/0/0`，但当时 APK provenance 尚未闭合；该记录不覆盖 V11 新脚本。

其特别复核了 V10 redroid 脚本：当前 web dist 构建、端口拒绝、失败聚合、topActivity 空值处理均存在；`Start-Sleep -Milliseconds 250/500` 仅位于 UI/HTTP 条件轮询中，满足条件即退出，不是用固定 sleep 判断页面完成。固定轮询仍作为稳定性边界观察，密码参数可见性 P2 保留。

该独立复核支持 `AUDIT_WITH_INTERNAL_FINDINGS_AND_EXTERNAL_BLOCKERS`，不构成“独立审核通过”；按交付边界，结果仍须交付另一位独立审核 Agent 再次复核后，才能作为最终交接证据。

## 23. V11 APK provenance 收口（2026-08-03，V12 前历史记录）

### 23.1 P1-V539-APK-1 TDD 复现、根因、修复与验证

- **RED**：新增脚本契约要求当前 dist 必须经过 `cap copy android`、`assembleDebug` 和 `--rerun-tasks`。旧脚本运行 `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --reporter=verbose` 退出码 `1`，6 项中 1 项失败，缺少 `cap.cmd`。
- **首次 GREEN 暴露的脚本缺陷**：修复后第一次实际运行使用 JDK 21/Android SDK，web build 和 `cap copy android` 均为 `0`，但 Gradle 从仓库根目录执行，退出码 `1`，日志为 `E:\Qin\ai\new_docket_cut does not contain a Gradle build`。根因是 Gradle 工作目录错误，不是 APK 或生产代码失败。
- **修复**：`scripts/redroid-smoke-v539.ps1:12-67,220` 现在在当前 `web/dist` 构建后校验 Java/Android SDK，执行 `cap copy android`，进入 `android` 项目目录执行 `assembleDebug --no-daemon --rerun-tasks`，校验 APK 产物新鲜时间戳；缺失工具、copy、构建或产物检查失败均抛错并阻止安装。支持 `V539_JAVA_HOME`/`V539_ANDROID_SDK` 或标准环境变量，不下载安装 JDK/SDK/Android Studio/驱动/证书。
- **GREEN**：修正工作目录后，契约测试为 `6/6`、退出码 `0`；使用已存在 JDK 21/Android SDK 的 PowerShell 7 脚本退出码 `0`。web build、Capacitor copy、Gradle `assembleDebug`、APK 安装、Activity、WebView、Firefox/X Browser 页面子项均通过；未提供运行时密码，登录未尝试。
- **同源验证**：新 APK 为 `4,281,454` bytes，SHA-256 `5F02332FC919DF5D0F3652F3DDC5F5E93B7B214FD48D0AEB73842457D741130A`。读取 APK zip 的 `assets/public` 后，与当前 `web/dist` 逐文件 SHA-256 比较：`dist_files=23`、`mismatches=0`；APK 额外的 2 个 Cordova 兼容文件不属于 Vite dist。
- **边界**：这关闭的是内部 APK provenance 构建链，不关闭 B 的实体 Android/HTTPS/原生业务链，也不关闭 A/C/D/E。redroid 仍只作 Android 容器替代证据。

### 23.2 当前问题分级和外部矩阵

| 级别 | 当前状态 | 项目 |
|------|----------|------|
| P0 | `0` | 未发现可确认 P0。 |
| P1 已闭合 | `4` | 空外部白名单、redroid 当前 dist/失败传播、L-17 元数据内部链路、APK provenance。 |
| P1 未闭合 | `2` | 异步导入路径 TOCTOU；HTTPS/真实性能/实体设备/NAS/真实素材外部边界。 |
| P2 未闭合 | `6` | `last_error` 技术详情、O-05 历史表格漂移、ADB 密码参数、BaseUrl 不一致、非法外部目录配置、topActivity 失败聚合。 |

A-E 仍分别为 `BLOCKED`：A 缺真实手机/旧版本/可控网络；B 缺实体 Android、HTTPS、原生业务链路和真实账号；C 缺鸿蒙设备与版本；D 缺实体设备、真实 4K/H.264 一分钟素材和 P-03/P-04/P-08 原始数据；E 缺授权 NAS/SMB、测试账号、弱网注入、真实素材指纹和完整失败恢复证据。

### 23.3 V11 命令、退出码、工作区与 Git 边界

| 命令 | 退出码/统计 | 结论 |
|------|-------------|------|
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --reporter=verbose`（RED） | `1`；旧脚本 5/6 | 确认 APK provenance 契约缺失。 |
| 同一契约测试（GREEN） | `0`；6/6 | 脚本契约通过。 |
| `$env:V539_JAVA_HOME=...; $env:V539_ANDROID_SDK=...; pwsh.exe -NoProfile -File .\scripts\redroid-smoke-v539.ps1` | `0` | 当前 dist → cap copy → Gradle → APK 安装及 redroid 替代子项通过。 |
| APK 内资产逐文件 hash 比较 | `0`；23/23 一致，0 mismatch | 当前 APK 资产与当前 dist 同源证据成立。 |
| `go test -tags test ./... -short -timeout 300s -count=1` | `0`；13 个 Go 测试包通过，`internal/api` `48.278s` | 当前全量后端短回归通过。 |
| `go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` | `0`；20 轮，`168.685s` | 短集合多轮通过；不把耗时解释为生产缺陷。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | `0`；`90.467s` | 单轮设计内置约 95 秒 mock 延迟通过。 |
| `cd web; npm.cmd test` | `0`；43 files / 853 tests | 当前前端全量通过；Canvas jsdom 提示不计失败。 |
| `cd web; npx.cmd tsc -b --pretty false` | `0` | 当前 TypeScript 构建检查通过。 |
| `cd web; npm.cmd run build` | `0`；Vite 8.0.16，61 modules，JS `333.66 kB`，CSS `4.42 kB` | 当前 dist 构建通过。 |
| `cd web; npm.cmd run test:stress` | `0`；119 tests × 10，10/10 | 当前前端压力回归通过。 |
| `cd web; npm.cmd run verify:viz-colors` | `0`；11 项双源一致 | 当前颜色约束通过。 |
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | `0`；6/6 | 当前浏览器/redroid 脚本契约通过。 |
| `cd web; node.exe scripts/browser-smoke-v539.mjs` | `0`；3 视口 × 6 Tab = 18 组，543 控件，失败 0，页面/phone 溢出 0 | 唯一允许的浏览器验收脚本通过。 |
| `cd web; npx.cmd tsx perf/bench-render.ts` | `1`；输出 `PASS-MOCK-INSUFFICIENT` | mock 分发下界，不作为 P-04 PASS。 |
| `git diff --check` | `0`；仅 LF/CRLF 转换提示 | 无 whitespace error。 |
| `D:\Dev\npm-global\codegraph.cmd status` | `0`；185 files / 3,102 nodes / 7,679 edges / 10.97 MB / pending 0 | 索引 up to date。 |
| `D:\Dev\npm-global\codegraph.cmd sync` | `0`；`Already up to date` | CodeGraph 已同步。 |
| 严格 `npx.cmd --no-install markdownlint-cli2` 检查本轮正式文档集合 | `1`；629 issue lines（输出 633 行） | 既有历史格式问题；未把严格 lint 失败伪装成通过。 |

本轮新增修复仍未执行 `git add`、`commit`、`push`、`tag`、分支、`reset`、`clean`；HEAD 仍为 `724ed37`，未修改 `docs/agent-workflow/`，未提交 cookies/凭据或伪造外部 PASS。V11 修复产生的 Android `assets`/APK 为被 `.gitignore` 排除的本地构建产物；工作区继续保留既有未跟踪目录和 lint 原始日志。

### 23.4 独立复核交接

V10 的 Confucius 复核发生在本 V11 脚本变更之前，不能覆盖本节的新代码；V11 当前脚本、契约测试、APK hash 对比、redroid 输出和 A-E 矩阵已再次交 Confucius 只读复核，结果见 §23.5。本报告仍保持 `AUDIT_WITH_INTERNAL_FINDINGS_AND_EXTERNAL_BLOCKERS`，不作“独立审核通过”结论。

### 23.5 V11 独立复核结果

Confucius（Agent ID `019fc504-9e60-7a41-b510-9a06003a189b`）在 V11 修复后重新只读核对报告行号和当前脚本状态，确认 §23.1 的 `scripts/redroid-smoke-v539.ps1:12-67,220` 与源码一致，V9/V10 已明确为历史记录；该 P2 文档问题已闭合。其确认当前 V11 新增问题 P0/P1/P2 为 `0/0/0`，既有异步导入 TOCTOU、六项 P2 和 A-E `BLOCKED` 状态不变；本次未运行测试/构建，未执行 Git 写操作。

该结果是另一位 Agent 的独立只读复核，不构成“独立审核通过”；真实外部门禁仍须在取得现场资源后由独立人员再次按矩阵复核。

## 24. V13 最新独立复核与外部验收收口（2026-08-03）

### 24.1 范围确认与证据分层

本节是当前工作区的权威增量记录。复核读取并核对了根目录 `AGENTS.md`、`CLAUDE.md`、本报告、`CHANGELOG.md`、需求 V14、路线图 V6、`.trae` 当前 spec、当前 Git/HEAD/代码/测试/文档/UI，以及 `scripts/redroid-smoke-v539.ps1`。历史报告、前任 Agent 声明和旧日志只作为背景，不作为本轮新鲜 PASS。

本轮严格区分三类证据：

1. 内部代码、测试、文档和受控 Chromium 证据：可在当前工作区复现。
2. redroid `192.168.192.159:5554` / 主机 `192.168.192.24` 的 Android 容器替代证据：只能覆盖部分安装、启动、WebView 和浏览器路径。
3. 实体手机、鸿蒙设备、真实 NAS/SMB、真实素材、真实账号、HTTPS 和真机性能：当前缺失，不能用替代证据关闭。

本轮没有修改 `docs/agent-workflow/`，没有提交 cookies、凭据或伪造外部验收结果。

### 24.2 当前 P0/P1/P2 问题清单

| 级别 | 当前数量 | 当前结论 |
|------|----------|----------|
| P0 | `0` | 未发现可确认 P0。 |
| P1 已闭合 | `4` | 空外部白名单 fail-closed、redroid 当前 dist/失败传播、V14 L-17 元数据内部链路、APK provenance。 |
| P1 未闭合 | `2` | `P1-V539-SEC-2` 异步导入完整内容不可变性；`P1-V539-EXT-1` HTTPS/实体设备/真机性能/NAS/真实素材外部边界。 |
| P2 已闭合 | `2` | `P2-V539-TEST-5` 浏览器网络生命周期固定等待；V12 报告缺少当前增量章节的问题由本节补齐。 |
| P2 未闭合 | `10` | 既有 6 项脚本/错误详情/配置/文档问题，加上导入快照测试覆盖、配额与异常清理、空 hash 注释漂移、日志路径详情 4 项。 |

#### P1-V539-SEC-2：异步导入完整内容不可变性仍未闭合

- **触发与实际输入**：队列屏障先占满导入队列，POST `/api/projects/:id/sources/import` 返回 HTTP `202` 后替换 `media/clip.mp4`，再释放队列。RED 命令 `go test -tags test ./internal/api -run '^TestImportSourceDoesNotProcessReplacedPath$' -count=1 -timeout 60s` 退出码 `1`，首个错误为 `ProbeFn must not consume replaced source path`。这确认旧实现把排队前的原始路径交给后台处理。
- **根因**：路径检查发生在请求阶段；原实现的异步 `processImport`、批量导入和重链重处理会重新打开用户路径。V12 staging 已消除路径替换/符号链接目标变化的主要路径，但 `media.QuickHash` 只覆盖文件大小、头部和尾部各最多 64 KiB；同大小且仅中间内容变化时，快照可能与请求阶段 quick hash 相同，不能证明完整内容不可变。
- **修复**：V12 在 `internal/api/api.go:796,878,887-989` 为 `importSource`/批量导入建立受控快照并 fail-closed；V13 在 `internal/api/api.go:2758-2859` 让 relink 的同步 `ProbeFn` 和异步重生成共用一个快照，并明确把 cleanup 所有权转交给队列闭包。数据库仍保存原始 NAS 路径，代理/条带/waveform 只使用 staging 文件。完整内容 hash/文件句柄或等价不可变策略暂不擅自扩大为产品改造，保留 P1。
- **验证**：`TestImportSourceDoesNotProcessReplacedPath`、`TestPrepareImportInputCreatesStableSnapshot`、`TestPrepareImportInputRejectsChangedSource`、缺失 hash fail-closed 和 `TestRelinkProbesStableImportSnapshot` GREEN 均退出码 `0`；`go test -tags test ./internal/api -short -run 'Relink|Import|Source|V539' -count=1 -timeout 240s` 退出码 `0`。Confucius V13 只读复核确认 relink cleanup 所有权和 `scheduleImport`/fallback 的 `WaitGroup` 生命周期成立，但确认 quick hash 残余仍为 P1。真实 NAS、弱网、符号链接和中间内容替换未执行，不能写成外部 PASS。

#### P1-V539-EXT-1：HTTPS、真实性能和实体设备外部边界

- **触发与实际输入**：原生 App API 设置要求 HTTPS；当前受控服务和 redroid 主机地址为 `http://192.168.192.24:8080`。本机 `perf/bench-render.ts` 输出 `PASS-MOCK-INSUFFICIENT`，不能替代真实 P-04。
- **根因**：真实证据依赖受信任 HTTPS 端点、实体 Android/鸿蒙/手机、设备与 WebView 版本、真实账号、真实素材和 P-03/P-04/P-08 原始数据；这些是当前环境缺失的外部资源，不是可由 mock 或桌面 Chromium 推断的代码结论。
- **修复**：本轮不伪造 HTTPS，不修改 App 配置绕过 HTTPS，不把 redroid、mock、桌面 Chromium 或工作区 fixture 升级为真机 PASS。
- **验证**：redroid 替代脚本退出码 `0`，但 A-E 矩阵的 A/B/C/D/E 仍全部 `BLOCKED`；`bench-render.ts` 退出码 `1` 且显式标记 mock 不足。

#### P2 未闭合项：触发、根因、修复/延期与验证

| 编号 | 触发与根因 | 修复或延期理由 | 当前验证 |
|------|------------|----------------|----------|
| `P2-V539-SEC-3` `last_error` 技术详情 | AI 状态和导出详情向已认证前端返回 `last_error` 技术原文，可能含路径/内部错误；普通错误 UI 脱敏不覆盖该详情契约。 | 未改变既有“查看详情”行为；需先定义安全详情格式，再同步 API/UI 回归。 | 源码静态复核 `internal/api/api.go:102,6134-6163`、`web/src/ExportPage.tsx`；未伪造为已闭合。 |
| `P2-V539-DOC-1` O-05 表格漂移 | 需求 V14 §13 已废弃 O-05，但验收表仍保留删除线历史行，当前权威章节与表格并存。 | 需在正式需求修订中明确历史分区或移除行，并追加需求文档修订历史；本轮不修改需求范围。 | 读取当前 V14 和路线图 V6；状态仍未闭合。 |
| `P2-V539-TEST-2` ADB 密码参数 | 配置登录时密码通过 `adb shell input text` 作为子进程参数传递；未硬编码、未打印，但本机进程可见性风险存在。 | 无测试账号，未尝试运行时登录；需改为不暴露命令参数的输入通道后再验证。 | redroid 输出 `browser_login_attempted=False`，没有伪造登录 PASS。 |
| `P2-V539-TEST-3` BaseUrl 不一致 | 脚本参数可改变 `BaseUrl`，但健康检查固定 `127.0.0.1:8080`，ADB TCP 探测固定 `192.168.192.24:8080`。 | 需定义自定义主机/端口契约并补脚本回归；默认地址本轮通过不等于自定义地址已验证。 | 默认 `BaseUrl` redroid 通过；自定义场景未验证。 |
| `P2-V539-SEC-4` 外部目录非法项 | `ExternalStorageDirs` 非法条目主要 warning，运行时 helper 仍可能按工作目录解析；空白白名单已单独 fail-closed。 | 需明确启动期拒绝策略并补配置边界测试，未在本轮扩大配置行为。 | `internal/config/config.go:264-326` 静态复核；空白白名单回归通过。 |
| `P2-V539-TEST-4` topActivity 失败聚合 | top activity 无匹配现在安全输出空值，但查询失败未加入统一 `$failures`，可能随脚本 exit 0。 | 需定义诊断失败是否阻断 App 验收并补契约；本轮只保留空值不崩溃修复。 | redroid 当前 top activity 有值；契约测试覆盖空值安全读取，不覆盖失败聚合。 |
| `P2-V539-IMPORT-1` 导入快照测试覆盖不足 | 当前新增测试覆盖单文件 import/helper 与 relink ProbeFn 路径；batch、队列 fallback、符号链接替换、任务级清理和异常退出尚无端到端回归。 | 需在不引入真实 NAS 依赖的前提下补 batch/队列/cleanup 测试，再用 NAS 复核真实语义。 | `go test` 目标测试与全量通过，但覆盖缺口仍存在，不能写成全路径证明。 |
| `P2-V539-IMPORT-2` staging 配额与异常残留 | staging 位于 `DataDir`，quota 检查发生在复制前；`RemoveAll` 清理错误被忽略，进程异常终止后无启动清理机制。 | 需定义临时目录配额预留、清理失败告警和启动扫描策略；会影响 NAS/磁盘生命周期，不在本轮猜测实现。 | 正常任务 cleanup 单测通过；quota/异常终止/NAS 证据未验证。 |
| `P2-V539-IMPORT-3` 空 hash 注释漂移 | `importSource`/batch 旧注释仍称 QuickHash 失败“不阻塞导入”，但 `prepareImportInput` 已对异步空 hash fail-closed。 | 需同步注释与错误契约，避免维护者误以为失败会继续处理。 | `TestPrepareImportInputRejectsMissingExpectedHash` 退出码 `0`；源码注释漂移仍可见。 |
| `P2-V539-IMPORT-4` staging 错误日志路径详情 | `processQueuedImport` 以 `%v` 记录准备错误，底层 `os.Open` 等错误可能包含 NAS/绝对路径；HTTP 响应本身为通用 `failed`。 | 需设计可诊断但不暴露路径的服务端日志分类；本轮不丢失诊断信息地改写日志。 | 静态复核 `internal/api/api.go:887-915`；未向客户端回传原始错误。 |

本轮确认并闭合的脚本问题是 `P2-V539-TEST-5`：RED 时新增契约测试为 `6/7`、退出码 `1`，实际命中 `await sleep(300)`/`await sleep(750)`；GREEN 改为 `page.waitForLoadState("networkidle")` 条件等待，契约 `7/7`，唯一浏览器脚本 `18/18`。轮询中的短间隔只用于等待条件变化，不再用固定时长判断网络副作用已完成。

### 24.3 redroid 替代证据

最新 `pwsh.exe -NoProfile -File .\scripts\redroid-smoke-v539.ps1` 退出码为 `0`：

- 目标 redroid：`192.168.192.159:5554`；服务主机：`192.168.192.24`；服务地址：`http://192.168.192.24:8080`。
- 脚本先构建当前 `web/dist`，再执行 `cap copy android`、`assembleDebug --no-daemon --rerun-tasks`；不是预存旧 dist/APK。
- 服务 health poll `3`，主机 TCP `0`，APK 安装 `0`，App 启动 `0`，WebView UI ready；WebView `com.android.webview 125.0.6422.113`。
- 本轮 fresh build APK `4,281,454` bytes，SHA-256 `5F02332FC919DF5D0F3652F3DDC5F5E93B7B214FD48D0AEB73842457D741130A`；当前 `web/dist` 23 个文件与 APK `assets/public` 逐文件 hash 一致，mismatch `0`，APK 额外 Cordova 文件 `2`。提示中的历史替代证据 SHA `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13` 未作为本轮当前 APK 证据。
- Firefox/X Browser 启动、地址栏、导航、PWA 页面可见均为真；运行时登录未执行，因为没有提供测试密码，输出为 `browser_login_attempted=False`，不能写成登录 PASS。
- 脚本中的 `Start-Sleep` 仅位于 health/UI 条件轮询；未发现密码写入、日志输出或旧 dist 依赖。redroid 仍只是容器替代证据，不能关闭实体 Android、鸿蒙、PWA 真机或 HTTPS 门禁。

### 24.4 A-E 外部验收阻断矩阵

| 项目 | 状态 | 当前新鲜证据 | 必须补齐的真实条件 |
|------|------|--------------|--------------------|
| A. PWA 真机安装、升级、旧缓存回退、离线恢复 | **BLOCKED** | 仅有受控 Chromium 和 Android 容器浏览器；没有实体手机、旧版本已安装状态或可控在线/离线切换。 | 真实手机、已安装旧版本、可控网络、安装/升级/回退/离线恢复截图与日志。 |
| B. Android APK/WebView | **BLOCKED** | redroid 安装/启动/WebView/PWA 导航和当前 APK provenance 通过；原生服务仍是 HTTP，未提供实体设备、HTTPS、真实账号和原生登录/导入/编辑/素材/导出/脱敏/离线证据。 | 实体 Android 型号、Android/WebView 版本、受信任 HTTPS、测试账号、APK 指纹、原生链路截图/日志和离线恢复结果。 |
| C. 鸿蒙浏览器/PWA/WebView | **BLOCKED** | 无真实鸿蒙设备、浏览器/WebView 版本和 hdc 链路；Chromium/redroid 不能替代。 | 鸿蒙设备、浏览器/WebView 版本、PWA 安装/运行和真实素材链路截图/日志。 |
| D. 真机性能 P-03/P-04/P-08 | **BLOCKED** | `npx.cmd tsx perf/bench-render.ts` 退出码 `1`，输出 `PASS-MOCK-INSUFFICIENT`；没有真实设备、真实素材和原始测量数据。 | 实体设备/版本、真实 4K/H.264 一分钟素材指纹、scrub p95、主线程单帧原始数据和一分钟真实视频导出数据。 |
| E. NAS/弱网/真实素材 | **BLOCKED** | 当前仅使用受控临时服务和工作区 fixture；无授权 NAS/SMB、测试账号、弱网注入、真实素材指纹或失败恢复证据。 | 授权 NAS/SMB 地址和权限、测试账号、弱网方案、真实素材 SHA-256/来源，以及浏览/导入/代理/编辑/导出/失败恢复全链路日志。 |

缺少上述设备、NAS、真实素材、账号和 HTTPS 条件时，本报告只能输出 `BLOCKED`，不能以 redroid、mock、桌面 Chromium、fixture 或历史报告替代真实 `PASS`。

### 24.5 最终命令、退出码和测试统计

| 命令 | 退出码/统计 | 结论 |
|------|-------------|------|
| `go test -tags test ./... -short -timeout 300s -count=1` | `0`；13 个 Go 测试包通过，`internal/api` `74.462s` | 后端全量短回归通过。 |
| `go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` | `0`；20 轮，`219.851s` | 多轮并发集合通过；不含设计内置长超时测试。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | `0`；`91.500s` | 单轮设计内置约 95 秒 mock 延迟通过；不作为生产缺陷。 |
| `go test -tags test ./internal/api -short -run 'Relink\|Import\|Source\|V539' -count=1 -timeout 240s` | `0`；`2.931s` | relink/import/staging 相邻回归通过。 |
| `npm.cmd test` | `0`；43 files / 854 tests | 前端全量通过；Canvas jsdom 的未实现提示不计失败。 |
| `npx.cmd tsc -b --pretty false` | `0` | TypeScript 检查通过。 |
| `npm.cmd run build` | `0`；Vite 8.0.16，61 modules，JS `333.66 kB`，CSS `4.42 kB` | 当前 `web/dist` 构建通过。 |
| `npm.cmd run test:stress` | `0`；119 tests × 10，10/10 | 前端压力回归通过。 |
| `npm.cmd run verify:viz-colors` | `0`；11 项、20 个 CSS 变量 | 双源颜色约束通过。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | `0`；7/7 | 当前浏览器/redroid 脚本契约通过。 |
| `node.exe scripts/browser-smoke-v539.mjs` | `0`；3 视口 × 6 Tab = 18 组，543 控件，失败 0，页面/phone 溢出 0 | 唯一允许的浏览器验收脚本通过；当前 dist 由脚本自建临时服务验证。 |
| `npx.cmd tsx perf/bench-render.ts` | `1`；`p50=0.00ms p95=0.00ms p99=0.02ms`，`PASS-MOCK-INSUFFICIENT` | mock 分发下界，不作为 P-04 PASS。 |
| `$env:V539_JAVA_HOME=...; $env:V539_ANDROID_SDK=...; pwsh.exe -NoProfile -File .\scripts\redroid-smoke-v539.ps1` | `0`；当前 dist/cap copy/Gradle/APK 安装/WebView/Firefox/X Browser 替代链路通过 | 仅 redroid 替代证据。 |
| APK 内资产逐文件 SHA-256 比较 | `0`；dist `23`、APK public `25`、mismatch `0`、额外 `2` | APK 与当前 dist 同源。 |
| `git diff --check` | `0`；仅 LF/CRLF 转换提示 | 无 whitespace error。 |
| `D:\Dev\npm-global\codegraph.cmd status` | `0`；186 files / 3,131 nodes / 7,776 edges / 11.20 MB / pending 0 | 索引 up to date。 |
| `D:\Dev\npm-global\codegraph.cmd sync` | `0`；`Already up to date` | CodeGraph 已同步。 |
| 严格 `npx.cmd --no-install markdownlint-cli2` 检查本轮正式文档集合 | `1`；629 issue lines（输出 633 行） | 既有历史格式问题；本轮新增报告段没有引入额外 lint issue，未把失败伪装成通过。 |

### 24.6 工作区、Git 边界、独立复核与下一步

- 当前基线 HEAD 仍为 `724ed37`，工作区保留未提交的用户/前任 Agent/本轮审核修改；本轮没有执行 `git add`、`commit`、`push`、`tag`、分支创建/切换、`reset` 或 `clean`。
- 本轮没有修改 `docs/agent-workflow/`。redroid APK、Android assets 和当前 dist 为本地构建/验收产物；未提交 cookies、账号密码或凭据。
- Confucius（Agent ID `019fc504-9e60-7a41-b510-9a06003a189b`）已对 V13 只读复核：新增 P0/P1/P2 `0/0/0`；确认 relink 快照所有权链路成立；确认 quick hash 部分内容覆盖的既有 P1 和测试覆盖、quota/异常清理、日志路径、注释漂移等 P2 仍存在。该复核未运行测试/构建，不能替代本节的命令证据，也不构成“独立审核通过”。
- 下一步先由另一位独立审核 Agent 复核本 V13 代码、P1/P2 清单、命令退出码和 A-E 矩阵；在此之前不得发布“独立审核通过”。随后需取得实体设备、HTTPS、真实账号、授权 NAS/SMB、弱网方案和真实素材，逐项重跑 A-E；并单独设计完整内容 hash/文件句柄策略、批量/队列/异常 cleanup 回归和 staging 配额治理。

当前交付状态保持 `AUDIT_WITH_INTERNAL_FINDINGS_AND_EXTERNAL_BLOCKERS`，不是完整交付 PASS，也不是独立审核通过。

## 25. V14 批量导入快照与日志边界收口（2026-08-03）

### 25.1 当前结论与审核范围

本节是本轮 V14 的最终增量记录，覆盖 V13 之后的批量导入 staging 回归、注释一致性和异步失败日志脱敏。当前基线仍为 HEAD `724ed3738bd60964ff4ca48af78eca0f41e2c120`；所有历史章节只作背景，本节的命令、退出码和 redroid 输出才是本轮新鲜证据。V14 未修改前端生产代码，因此 V13 已验证的唯一浏览器脚本、当前 dist 构建和前端统计仍有效，但未被本轮后端改动重新计数为新的前端 PASS。

本轮继续使用 `codex-engineering-workflows / code-review-bugfix`，并按 `code-review-and-quality` 覆盖后端并发状态机与错误处理、前端副作用、错误脱敏与路径/NAS 输入、性能测量真实性、测试断言、需求 V14/路线图 V6/6 Tab 入口和 redroid 脚本。未修改 `docs/agent-workflow/`，未使用历史报告或前任 Agent 声明替代当前证据。

### 25.2 P0/P1/P2 问题清单

| 级别 | 数量 | 当前状态 |
|------|------|----------|
| P0 | `0` | 未发现可确认 P0。 |
| P1 已闭合 | `4` | 空外部白名单 fail-closed、redroid 当前 dist/失败传播、V14 L-17 元数据内部链路、APK provenance。 |
| P1 未闭合 | `2` | `P1-V539-SEC-2` quick hash 不能证明异步输入完整内容不可变；`P1-V539-EXT-1` HTTPS、实体设备、真机性能和真实 NAS/素材外部条件缺失。 |
| P2 已闭合 | `4` | `P2-V539-TEST-5` 固定网络等待、V12 报告增量章节缺失、`P2-V539-IMPORT-3` 空 hash 注释漂移、`P2-V539-IMPORT-4` staging 失败日志可能泄露绝对路径。 |
| P2 未闭合 | `8` | `P2-V539-SEC-3`、`P2-V539-DOC-1`、`P2-V539-TEST-2`、`P2-V539-TEST-3`、`P2-V539-SEC-4`、`P2-V539-TEST-4`、`P2-V539-IMPORT-1`、`P2-V539-IMPORT-2`。 |

P0 无需复现。此前已闭合的 P1 和 V13 以前的 P2 复现、根因、修复、验证仍见 §24 及更早的对应章节；下面记录 V14 新变化和所有当前未闭合项，避免把本轮局部回归扩大为全链路闭合。

#### P1-V539-SEC-2：异步导入完整内容不可变性仍未闭合

- **文件/触发/输入**：`internal/api/api.go:779-990, 2758-2859`；排队后替换源文件，或保持文件大小、头部和尾部不变而只修改中间内容。最小复现是先让队列屏障占用 worker，POST 单文件或批量导入得到 `202`，再替换 `media/clip.mp4` 后释放屏障。
- **日志/退出码**：旧实现的 RED 单文件复现首个错误为 `ProbeFn must not consume replaced source path`，退出码 `1`；V14 相关回归与全量命令均退出码 `0`。真实 NAS 和中间内容替换未执行。
- **根因假设与验证**：`media.QuickHash` 只取文件大小及头尾各最多 64 KiB；同大小且中间内容变化时请求 hash 可能仍相同，因此 staging 能固定一次读盘，但不能证明请求时观察到的完整内容未变。源码和 V13/V14 回归确认该残余边界，故仍按 P1 保留。
- **修复/延期**：已修复路径替换、符号链接前缀变化和 relink 同步/异步重生成的原始路径复用；本轮没有擅自引入完整 hash、文件句柄或 NAS 锁定策略。需定义完整内容不可变策略并在真实 NAS/弱网环境验证后再关闭。
- **验证**：`TestImportSourceDoesNotProcessReplacedPath`、`TestPrepareImportInputRejectsChangedSource`、`TestRelinkProbesStableImportSnapshot` 和 V14 批量 staging 回归均通过；这证明主要路径保护，不证明完整内容 hash 门禁。

#### P1-V539-EXT-1：HTTPS、实体设备、真机性能和真实 NAS/素材外部边界

- **文件/触发/输入**：原生 App API 设置要求 HTTPS，而当前服务实际为 `http://192.168.192.24:8080`；P-03/P-04/P-08 需要实体设备、真实素材和原始测量。
- **日志/退出码**：`npx.cmd tsx perf/bench-render.ts` 退出码 `1`，输出 `PASS-MOCK-INSUFFICIENT`；redroid 替代脚本退出码 `0`，但不覆盖实体设备或 HTTPS。
- **根因**：缺少受信任 HTTPS 端点、实体 Android/鸿蒙/手机、测试账号、真实 4K/H.264 一分钟素材、NAS/SMB 授权和弱网注入方案；这些不是本地代码或 mock 可以推断的条件。
- **修复/延期与验证**：本轮不修改 App 配置绕过 HTTPS，不把 redroid、mock、桌面 Chromium 或 fixture 升级为真实 PASS。A-E 仍全部 `BLOCKED`，必须由具备真实资源的另一位独立 Agent/现场人员重跑。

#### V14 已闭合的内部 P2

| 编号 | 文件/触发与实际输入 | 根因 | 修复 | 验证 |
|------|----------------------|------|------|------|
| `P2-V539-IMPORT-1`（批量正常路径部分闭合） | `internal/api/import_input_v539_test.go:235-331`；队列屏障占用 worker，POST `/api/projects/:id/sources/import-batch`，实际路径为临时 `media/batch.mp4`。 | 批量导入原有 staging 路径缺少端到端回归，无法证明 `ProbeFn` 不会回到用户原始路径且任务完成后清理。 | 新增 `TestImportBatchUsesStableImportSnapshot`，验证 ProbeFn 收到 `.import-*` 快照并由任务完成清理。队列 fallback、符号链接、异常退出和真实 NAS 仍未覆盖，所以该 P2 仅部分收口，主项继续列为未闭合。 | RED 版本因错误地期待“替换后仍成功”而失败，确认是测试预期错误；修正为正常批量路径后，目标测试退出码 `0`，ProbeFn 快照和无残留断言通过。 |
| `P2-V539-IMPORT-3` | `internal/api/api.go:779,859`；维护者根据旧注释可能认为请求阶段 hash 失败后异步任务仍会继续。 | 请求阶段允许空 hash 以跳过去重，但异步 `prepareImportInput` 对空 expected hash fail-closed，旧注释未区分两个阶段。 | 注释明确“请求阶段跳过去重、异步准备阶段 fail-closed”；未改变运行行为。 | `TestPrepareImportInputRejectsMissingExpectedHash` 与 API 目标回归退出码 `0`。 |
| `P2-V539-IMPORT-4` | `internal/api/api.go:887-894`；源文件不存在、NAS 不可达或快照 hash 失败时，底层错误原文可能包含绝对路径。 | 原日志使用 `%v` 记录准备错误；HTTP 响应虽为通用 `failed`，服务日志仍可能泄露 NAS/绝对路径。 | 日志改为只记录 `src` 和固定 `stage=prepare_input`，客户端继续收到通用失败状态；诊断详情不再从该日志行泄露路径。 | 目标 staging/replaced-source/batch 回归与 Go 全量均退出码 `0`；静态复核确认该日志行不再插入错误原文。 |

#### 当前未闭合的 P2（逐项复现、根因、修复/延期、验证）

| 编号 | 文件/触发与根因 | 修复或延期理由 | 当前验证 |
|------|-----------------|----------------|----------|
| `P2-V539-SEC-3` | `internal/api/api.go:102,6134-6163` 与 `web/src/ExportPage.tsx`；查看 AI/导出详情时 `last_error` 可能含内部技术详情。 | 需定义安全详情格式并补 API/UI 回归，暂不改变既有详情契约。 | 静态复核；未伪造为已闭合。 |
| `P2-V539-DOC-1` | 需求 V14 §13 废弃 O-05，但验收表仍有删除线历史行，当前章节与表格语义并存。 | 需由需求维护者明确历史分区或修订表格并追加该正式文档历史，本轮不扩大需求范围。 | 读取需求 V14、路线图 V6 和 `.trae` spec；仍未闭合。 |
| `P2-V539-TEST-2` | `scripts/redroid-smoke-v539.ps1` 使用 `adb shell input text` 输入密码时，密码可能出现在本机子进程参数。 | 无测试账号；需设计不暴露参数的输入通道后再运行时验证。 | 当前输出 `browser_login_attempted=False`；无登录 PASS。 |
| `P2-V539-TEST-3` | redroid 脚本参数可改变 `BaseUrl`，但健康检查和 ADB TCP 探测存在固定默认端点，非默认主机/端口可能误报。 | 需定义自定义地址契约并补脚本测试。 | 默认地址脚本退出码 `0`；自定义场景未验证。 |
| `P2-V539-SEC-4` | `internal/config/config.go:264-326`；`ExternalStorageDirs` 非法项主要 warning，运行时 helper 可能按工作目录解析。 | 需明确启动期拒绝策略并补边界回归；空白白名单已另行 fail-closed。 | 静态复核和空白白名单回归通过，非法项策略仍未闭合。 |
| `P2-V539-TEST-4` | redroid 脚本 top activity 查询失败时可能只得到空值，没有统一进入 `$failures`。 | 需定义诊断失败是否阻断验收并补失败聚合契约。 | 当前 top activity 有值且脚本退出码 `0`；失败聚合未验证。 |
| `P2-V539-IMPORT-1` | `internal/api/api.go:779-990,2758-2859`；批量 fallback、符号链接变化、任务异常退出、cleanup 失败和真实 NAS 路径仍缺少端到端覆盖。 | 已补正常批量 staging；继续补队列/fallback/异常清理回归，并用真实 NAS 验证，不将单一 fixture 测试升级为全路径 PASS。 | V14 批量正常路径目标测试及全量 Go 通过；覆盖缺口仍在。 |
| `P2-V539-IMPORT-2` | `internal/api/api.go:900-990`；staging 位于 `DataDir`，配额检查在复制前，`RemoveAll` 错误被忽略，进程异常终止可能残留临时目录。 | 需定义配额预留、清理失败告警和启动扫描策略；涉及磁盘/NAS 生命周期，暂不猜测实现。 | 正常 cleanup 断言通过；配额、异常终止、NAS 证据未验证。 |

### 25.3 redroid 替代证据

最新命令 `$env:V539_JAVA_HOME='D:\Dev\Tools\MicrosoftOpenJDK21\jdk-21.0.11+10'; $env:V539_ANDROID_SDK='D:\Dev\Android\sdk'; pwsh.exe -NoProfile -File .\scripts\redroid-smoke-v539.ps1` 退出码 `0`。

- 目标 redroid 为 `192.168.192.159:5554`，访问主机为 `192.168.192.24`，服务地址为 `http://192.168.192.24:8080`。脚本先构建当前 `web/dist`，再 `cap copy android` 和 `assembleDebug --no-daemon --rerun-tasks`，未使用旧 dist。
- 主机 TCP、APK 安装、App 启动和 UI ready 均为 `0/通过`；WebView 为 `com.android.webview 125.0.6422.113`；Firefox/X Browser 地址栏、导航和 PWA 可见均通过。
- 当前 APK 为 `4,281,454` bytes，SHA-256 为 `5F02332FC919DF5D0F3652F3DDC5F5E93B7B214FD48D0AEB73842457D741130A`。当前 dist 23 个文件与 APK `assets/public` 逐文件比较 `mismatch=0`，APK 额外 Cordova 文件 2 个。用户提示中的历史 SHA `4E7DDD109FE8AA4F8865FCBC5C92BB2F4D208B390E02C659F61B1A385C9D7C13` 未作为当前证据。
- 没有运行时测试密码，脚本输出 `browser_login_attempted=False`、`browser_login_ready=False`；不能声称 Firefox/X Browser 或原生 App 登录 PASS。redroid 仅覆盖容器替代证据，不能关闭实体 Android、鸿蒙、PWA 真机、HTTPS 或性能门禁。
- 脚本当前使用条件轮询处理 health/UI 状态；固定短间隔只服务于轮询，不代替条件等待。未发现凭据写入或输出；ADB 密码参数暴露风险仍登记为 P2。

### 25.4 A-E 外部验收阻断矩阵

| 项目 | 状态 | 当前证据 | 关闭所需条件 |
|------|------|----------|--------------|
| A. PWA 真机安装、升级、旧缓存回退、离线恢复 | **BLOCKED** | 只有受控 Chromium 和 redroid 容器浏览器；没有实体手机、已安装旧版本或可控网络切换。 | 真实手机、旧版本安装状态、可控在线/离线网络、安装/升级/回退/恢复截图和日志。 |
| B. Android APK/WebView | **BLOCKED** | redroid 安装/启动/WebView/PWA 导航和当前 APK provenance 通过；没有实体 Android、受信任 HTTPS、测试账号和原生全链路证据。 | 实体 Android 型号、Android/WebView 版本、HTTPS、账号、APK 指纹、原生登录/导入/编辑/素材/导出/脱敏/离线截图日志。 |
| C. 鸿蒙浏览器/PWA/WebView | **BLOCKED** | 无真实鸿蒙设备、浏览器/WebView 版本和 hdc 链路。 | 鸿蒙设备、版本信息、PWA/WebView 安装运行、真实素材链路截图日志。 |
| D. 真机性能 P-03/P-04/P-08 | **BLOCKED** | 本机 `bench-render.ts` 退出码 `1`，明确为 `PASS-MOCK-INSUFFICIENT`；没有真实设备、真实素材和原始数据。 | 真机/版本、真实 4K/H.264 一分钟素材指纹、scrub p95、主线程单帧原始数据和一分钟真实导出时长。 |
| E. NAS/弱网/真实素材 | **BLOCKED** | 无授权 NAS/SMB、测试账号、弱网注入、真实素材指纹和失败恢复全链路证据。 | NAS 地址/权限、账号、弱网方案、素材 SHA-256/来源，以及浏览/导入/代理/编辑/导出/失败恢复日志。 |

因此，缺少实体设备、鸿蒙设备、NAS/SMB、真实素材、测试账号、受信任 HTTPS 和弱网方案时，A-E 只能保持 `BLOCKED`；redroid、mock、桌面 Chromium、工作区 fixture 和历史报告均不能替代真实 `PASS`。

### 25.5 最终命令、退出码和测试统计

| 命令 | 退出码/统计 | 结论 |
|------|-------------|------|
| `go test -tags test ./... -short -timeout 300s -count=1` | `0`；13 个 Go 包，`internal/api 66.965s` | 后端全量短回归通过。 |
| `go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` | `0`；20 轮，`233.426s` | 多轮并发集合通过；`-short` 排除了设计内置长测试。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | `0`；`92.899s` | 单轮约 95 秒设计测试通过；该设计延迟不作为生产缺陷。 |
| `go test -tags test ./internal/api -run '^Test(ImportBatchUsesStableImportSnapshot\|ImportSourceDoesNotProcessReplacedPath\|RelinkProbesStableImportSnapshot\|PrepareImportInput)' -count=1 -timeout 120s` | `0`；`0.628s` | V14 staging、替换源、relink 和 fail-closed 目标回归通过；注释修正后复跑。 |
| `npm.cmd test` | `0`；43 files / 854 tests | V13 后端改动前的前端全量证据仍有效；Canvas jsdom 未实现提示不计失败。 |
| `npx.cmd tsc -b --pretty false` | `0` | V13 后端改动前的 TypeScript 检查仍有效。 |
| `npm.cmd run build` | `0`；Vite 8.0.16，61 modules，JS `333.66 kB`，CSS `4.42 kB` | 当前 dist 构建证据仍有效；redroid 又从当前 dist 构建 APK。 |
| `npm.cmd run test:stress` | `0`；119 tests × 10，10/10 | 前端压力回归证据仍有效。 |
| `npm.cmd run verify:viz-colors` | `0`；11 项、20 个 CSS 变量 | 双源颜色约束证据仍有效。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | `0`；7/7 | 唯一允许的浏览器脚本契约通过。 |
| `node.exe scripts/browser-smoke-v539.mjs` | `0`；3 视口 × 6 Tab = 18 组，543 控件，失败 0，页面/phone 溢出 0 | 仅使用指定脚本、当前 dist、自建临时服务和条件等待；不是移动真机证据。 |
| `npx.cmd tsx perf/bench-render.ts` | `1`；`p50=0.00ms p95=0.00ms p99=0.02ms`，`PASS-MOCK-INSUFFICIENT` | mock 测量，拒绝升级为 P-04 PASS。 |
| redroid smoke 脚本 | `0`；当前 dist/cap copy/Gradle/APK 安装/WebView/Firefox/X Browser 替代链路通过 | 仅 redroid 替代证据，无运行时登录。 |
| APK 内资产逐文件 SHA-256 比较 | `0`；dist 23、APK public 25、mismatch 0、额外 2 | APK 与当前 dist 同源。 |
| `git diff --check` | `0`；仅有 Windows LF/CRLF 转换提示，无 whitespace error | 通过。 |
| `D:\Dev\npm-global\codegraph.cmd sync` | `0`；`Already up to date` | V14 报告写入后已同步。 |
| `D:\Dev\npm-global\codegraph.cmd status` | `0`；186 files / 3,132 nodes / 7,791 edges / 11.20 MB / pending 0 | 索引 up to date。 |
| 严格 `npx.cmd --no-install markdownlint-cli2` | `1`；7 files，输出 633 行，其中 629 issue lines | 与 V13 相同的既有历史格式问题；V14 追加段未增加 issue，未把失败伪装为通过。 |

### 25.6 工作区、Git 边界、CodeGraph 和下一步

- 工作区当前仍为 dirty：`git status --short` 为 23 个已修改路径、3 个未跟踪路径；保留既有 `.trae`、代码、测试、redroid、浏览器证据和文档修改，并新增 `internal/api/import_input_v539_test.go`。`docs/agent-workflow/` 和 `docs/test-results-browser-v539/markdownlint-v539-raw.txt` 为已有/当前可见的未跟踪项，均未修改。
- 本轮没有执行 `git add`、`commit`、`push`、`tag`、分支创建/切换、`reset` 或 `clean`；没有提交 cookies、账号密码或凭据。当前 HEAD 仍为 `724ed37`。
- Confucius（Agent ID `019fc504-9e60-7a41-b510-9a06003a189b`）已对 V14 当前代码、测试和报告做只读复核：未运行测试/构建、未修改文件、未执行 Git 写操作；初次发现批量导入注释仍旧，已按最小范围修正 `internal/api/api.go:859-860`，相邻回归随后退出码 `0`。其修正后再次只读确认新增 P0/P1/P2 为 `0/0/0`，§25 计数为 P1 `4/2`、P2 `4/8`，并确认批量测试的失败处理路径、fallback/符号链接/异常 cleanup/真实 NAS 覆盖缺口和 quick hash P1 边界仍需保留。
- V14 下一步条件：取得实体 Android/鸿蒙/手机、受信任 HTTPS、真实账号、授权 NAS/SMB、弱网方案和真实素材后，逐项重跑 A-E；内部还需定义完整内容 hash/文件句柄策略、队列 fallback/异常 cleanup 回归和 staging 配额治理。
- 本轮结果保持 `AUDIT_WITH_INTERNAL_FINDINGS_AND_EXTERNAL_BLOCKERS`，不是完整交付 PASS，不是“独立审核通过”。最终交付必须再交另一位独立审核 Agent 复核；在该复核完成前不得改变结论。

## 26. V15 完整内容 hash 与当前外部阻断复核（2026-08-03）

### 26.1 当前范围与结论

本节覆盖 V14 之后确认的异步导入完整内容不可变性 P1。当前 HEAD 仍为 724ed3738bd60964ff4ca48af78eca0f41e2c120，工作区修改属于未提交审核 WIP 和本轮新鲜证据；历史章节不作为本轮新鲜 PASS。本轮没有修改 docs/agent-workflow/，没有使用旧 dist、固定 sleep 代替网络条件等待、mock 或历史报告关闭真实外部门禁。

V15 将 quick_hash 恢复为快速去重/跨项目匹配指纹；异步导入另行在 HTTP 排队前计算完整 SHA-256，staging 复制后再次计算完整 SHA-256 并比较。这样同大小、仅中间内容变化也会 fail-closed。完整 hash 在导入请求阶段增加一次完整文件读取；没有真实 NAS/弱网数据，不能据此宣称导入延迟或 P-03/P-04/P-08 性能 PASS，后续仍需现场测量。

### 26.2 P0/P1/P2 当前清单

| 级别 | 数量 | 当前状态 |
|------|------|----------|
| P0 | 0 | 未发现可确认 P0。 |
| P1 已闭合 | 5 | 空外部白名单、redroid 当前 dist/失败传播、V14 L-17 元数据、APK provenance、P1-V539-SEC-2 异步导入完整内容不可变性内部代码缺口。 |
| P1 未闭合 | 2 | P1-V539-EXT-1：真实 HTTPS、实体设备、真机性能、NAS/SMB、真实素材和账号缺失；P1-V539-IMPORT/PERF-1：完整 hash 在 HTTP 202 前同步执行。 |
| P2 已闭合 | 4 | 固定网络等待、V12 报告增量章节、空 hash 注释漂移、staging 失败日志路径详情。 |
| P2 未闭合 | 8 | P2-V539-SEC-3、P2-V539-DOC-1、P2-V539-TEST-2、P2-V539-TEST-3、P2-V539-SEC-4、P2-V539-TEST-4、P2-V539-IMPORT-1、P2-V539-IMPORT-2。 |

#### P1-V539-SEC-2：异步导入完整内容不可变性（V15 内部闭合）

- 文件、触发与输入：internal/media/hash.go 的 ContentHash、internal/api/api.go 的 importSource、importBatchHandler、processQueuedImport、prepareImportInput；队列屏障占用 worker，POST /api/projects/:id/sources/import 得到 202 后，将 131073 字节源文件保持大小、头部和尾部不变，仅修改中间字节，再释放队列。
- RED 证据：go test -tags test ./internal/api -run '^TestImportSourceDoesNotProcessReplacedPath$' -count=1 -timeout 120s 退出码 1；首个错误为 ProbeFn must not consume replaced source path，旧实现的 quick hash 未识别中间字节变化。新增 ContentHash 单测在实现前亦以 undefined: ContentHash 退出码 1。
- 根因：旧 QuickHash 只包含文件大小、头部和尾部各最多 64 KiB；同大小中间内容变化可以保持相同 quick hash，旧 staging 校验会继续处理替换后的内容。
- GREEN 修复：新增流式完整 SHA-256 media.ContentHash；单文件和批量导入在排队前携带完整内容 hash；prepareImportInput 对 staging 快照重新计算完整内容 hash，不一致则清理临时目录、更新源为 failed 并广播通用失败。quick_hash 仍作为返回的源指纹和去重键，不改变跨项目匹配语义。
- 验证：同一 RED 测试 GREEN 后退出码 0；TestContentHashDetectsMiddleContentChange、批量 staging、relink、空 hash fail-closed 和完整 Go 回归均通过。未把真实 NAS 文件锁、弱网传输或导入延迟当作已验证事实。

#### P1-V539-IMPORT/PERF-1：完整 hash 同步 I/O 风险边界

完整内容 hash 发生在导入请求返回 202 前，真实大文件/NAS 上可能增加请求等待；同步控制流和缺少请求取消/大小上限是静态可确认的 P1 风险，但当前没有真实 NAS、弱网或真实素材原始数据，不能写成已实测延迟，也不能将本地 fixture 结果升级为性能 PASS。后续必须在 E/D 门禁中测量请求等待、scrub p95、单帧和真实导出；若不满足 O-20 后台导入体验，再设计不可变快照/文件句柄方案。

### 26.3 redroid 替代证据

最新 scripts/redroid-smoke-v539.ps1 退出码为 0：

- redroid 192.168.192.159:5554，访问主机 192.168.192.24，服务地址 `http://192.168.192.24:8080`；脚本自行构建当前 web/dist，执行 cap copy android 和 assembleDebug --no-daemon --rerun-tasks，没有使用旧 dist。
- health poll 3，主机 TCP、APK 安装和 App 启动退出码均为 0；WebView com.android.webview 125.0.6422.113；Firefox/X Browser 地址栏、导航、PWA 页面可见均通过。
- 当前 APK 4,281,454 bytes，SHA-256 5F02332FC919DF5D0F3652F3DDC5F5E93B7B214FD48D0AEB73842457D741130A；APK assets/public 与当前 dist 逐文件比较：23/23、mismatches=0，额外 Cordova 文件 2 个。
- 未提供运行时测试密码，输出 browser_login_attempted=False、browser_login_ready=False；不能宣称运行时登录 PASS。提示中的历史 SHA 4E7DDD... 未作为当前 APK 证据。
- 脚本中的固定短间隔只用于 health/UI/退出/WebSocket 条件轮询；浏览器唯一验收脚本使用 waitForLoadState("networkidle") 和条件控件等待，不使用固定 sleep 判断网络副作用完成。

### 26.4 A-E 外部验收矩阵

| 项目 | 状态 | 当前证据 | 缺失的关闭条件 |
|------|------|----------|----------------|
| A. PWA 真机安装、升级、旧缓存回退、离线恢复 | BLOCKED | 仅受控 Chromium 和 redroid 容器浏览器；无实体手机、旧版本安装状态、可控网络切换。 | 真实手机、已安装旧版本、在线/离线切换、安装升级回退恢复截图和日志。 |
| B. Android APK/WebView | BLOCKED | redroid 安装/启动/WebView/PWA 导航和当前 APK provenance 通过；无实体 Android、HTTPS、测试账号、原生全链路证据。 | 实体型号、Android/WebView 版本、HTTPS、账号、APK 指纹、原生登录/导入/编辑/素材/导出/脱敏/离线日志。 |
| C. 鸿蒙浏览器/PWA/WebView | BLOCKED | 无鸿蒙设备、浏览器/WebView 版本和 hdc 链路。 | 鸿蒙设备与版本、PWA/WebView 运行、真实素材链路截图日志。 |
| D. 真机性能 P-03/P-04/P-08 | BLOCKED | mock bench 明确 PASS-MOCK-INSUFFICIENT；无真实设备、素材和原始数据。 | 真机/版本、真实 4K/H.264 一分钟素材指纹、scrub p95、主线程单帧原始数据、真实导出时长。 |
| E. NAS/弱网/真实素材 | BLOCKED | 无授权 NAS/SMB、账号、弱网注入、真实素材指纹、浏览/导入/代理/编辑/导出/失败恢复全链路证据。 | NAS 地址/权限、测试账号、弱网方案、素材 SHA-256/来源和完整失败恢复日志。 |

缺少设备、NAS、真实素材、账号、HTTPS 和弱网条件时，A-E 均只能是 BLOCKED；redroid、mock、桌面 Chromium、fixture 和历史报告不能替代真实 PASS。

### 26.5 V15 最终命令、退出码和统计

| 命令 | 退出码/统计 | 结论 |
|------|-------------|------|
| go test -tags test ./... -short -timeout 300s -count=1 | 0；13 包，internal/api 44.564s | Go 全量通过。 |
| go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s | 0；20 轮，178.483s | 并发集合通过；不含设计内置长测试。 |
| go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s | 0；90.625s | 单轮设计内置长测试通过，不是生产缺陷。 |
| go test -tags test ./internal/media -run '^Test(ContentHashDetectsMiddleContentChange\|QuickHash)' -count=1 -timeout 60s | 0；0.120s | 完整 hash 与 quick hash 单测通过。 |
| go test -tags test ./internal/api -run '^Test(ImportBatchUsesStableImportSnapshot\|ImportSourceDoesNotProcessReplacedPath\|RelinkProbesStableImportSnapshot\|PrepareImportInput)' -count=1 -timeout 120s | 0；0.638s | V15 完整 hash、staging、relink 和 fail-closed 目标回归通过。 |
| npm.cmd test | 0；43 files / 854 tests | 前端全量通过。 |
| npx.cmd tsc -b --pretty false | 0 | TypeScript 通过。 |
| npm.cmd run build | 0；Vite 8.0.16，61 modules，JS 333.66 kB，CSS 4.42 kB | 当前 dist 构建通过。 |
| npm.cmd run test:stress | 0；119 tests × 10，10/10 | 压力回归通过。 |
| npm.cmd run verify:viz-colors | 0；11 项、20 个 CSS 变量 | 双源颜色校验通过。 |
| npx.cmd vitest run scripts/browser-smoke-v539.test.mjs | 0；7/7 | 唯一浏览器脚本契约通过。 |
| node.exe scripts/browser-smoke-v539.mjs | 0；3 视口 × 6 Tab = 18 组，543 控件，失败 0，页面/phone 溢出 0 | 当前 dist、临时服务、条件等待验证通过，不是移动真机证据。 |
| npx.cmd tsx perf/bench-render.ts | 1；p50=0.00ms，p95=0.00ms，p99=0.02ms，PASS-MOCK-INSUFFICIENT | mock 下界，不作为 P-04 PASS。 |
| redroid smoke | 0；当前 dist/cap copy/Gradle/APK/WebView/浏览器替代链路通过 | 仅容器替代证据，无运行时登录。 |
| APK 内资产逐文件 SHA-256 比较 | 0；dist 23、APK public 25、mismatch 0、额外 2 | APK 与当前 dist 同源。 |
| git diff --check | 0；仅 Windows LF/CRLF 转换提示，无 whitespace error | 通过。 |
| D:\Dev\npm-global\codegraph.cmd sync | 0；Already up to date | V15 文档和代码写入后已同步。 |
| D:\Dev\npm-global\codegraph.cmd status | 0；186 files / 3,136 nodes / 7,795 edges / 11.20 MB / pending 0 | 索引 up to date。 |
| 严格 npx.cmd --no-install markdownlint-cli2 | 1；7 files，输出 633 行，其中 629 issue lines | 与历史基线一致；V15 新段未增加 issue。 |

### 26.6 工作区、Git 边界、独立复核与下一步

- 当前工作区仍为 dirty：29 个已修改路径、3 个未跟踪路径；包含既有 .trae、代码、测试、redroid、浏览器证据和 V15 修改；docs/agent-workflow/ 未修改。当前 HEAD 仍为 724ed37。
- 本轮没有执行 git add、commit、push、tag、分支创建/切换、reset 或 clean；没有提交 cookies、账号密码或其他凭据。
- V14 的 Confucius 只读复核不能覆盖 V15 新增 ContentHash 和新报告；V15 结果必须再次交另一位独立审核 Agent 只读复核。不得自称“独立审核通过”。
- 下一步只剩真实设备、HTTPS、账号、授权 NAS/SMB、弱网和真实素材条件下的 A-E 重跑，以及根据真实 NAS 延迟数据决定是否需要重新设计同步完整 hash 的导入前置阶段。

当前交付状态为 AUDIT_WITH_INTERNAL_FINDINGS_AND_EXTERNAL_BLOCKERS，未达到完整交付 PASS。

## 27. V16 独立复核：同步完整 hash I/O P1（2026-08-03）

### 27.1 复核结论

Confucius（Agent ID 019fc504-9e60-7a41-b510-9a06003a189b）对 V15 当前代码和报告完成只读复核，未运行测试/构建、未写文件、未执行 Git 写操作、未读取或输出凭据。它确认 ContentHash 的完整内容校验链路正确，但新增确认性 P1-V539-IMPORT/PERF-1；因此 V15 的 P1 统计不能保持 5/1，当前应为 P1 已闭合 5、未闭合 2。P2 仍为已闭合 4、未闭合 8，新增 P0/P2 为 0。报告分级修正后，Confucius 再次只读确认上述统计、A-E BLOCKED 和风险边界自洽；仍未运行测试/构建或执行任何写操作。

### 27.2 P1-V539-IMPORT/PERF-1：完整 hash 在 HTTP 202 前同步执行

- 文件与触发条件：internal/api/api.go:791 附近的单文件 importSource 和批量导入的并行 hash 分支在响应返回前调用 media.ContentHash；批量最多 8 路并行读取。对真实大文件或 NAS/SMB 路径，完整 hash 读取耗时会占用 HTTP 请求生命周期。
- 实际输入与最小复现：当前本地只确认源码控制流；真实输入应为授权 NAS 上的大型视频或弱网 SMB 文件，观察 POST import/import-batch 从请求开始到 HTTP 202 的时延、取消行为和服务 I/O。当前无 NAS、真实素材、弱网注入或账号，未把延迟写成实测数值。
- 日志与退出码：这是静态控制流问题，不是测试失败；现有完整 hash 正确性目标测试和 Go 全量均退出码 0，不能以绿色测试否定同步 I/O 风险。P-04 mock 命令退出码 1 且标记 PASS-MOCK-INSUFFICIENT，不能替代该性能验证。
- 根因：为关闭 quick_hash 的中间内容碰撞，V15 将完整内容 hash 采集放在 enqueue/HTTP 202 之前；O-20 要求导入后进入后台转码队列并不阻塞编辑，但当前 hash preflight 没有请求取消、文件大小上限或后台预处理状态。
- 修复/延期：本轮不采用未经 NAS 语义验证的 file handle、硬链接、mtime 或伪造异步快照替代完整内容校验，因此保持 P1。下一步需在真实 NAS/弱网下量化请求等待和 I/O，再设计“不可变快照/可靠文件句柄/预处理状态”方案，并补取消、超大文件和批量压力回归。
- 验证结果：Confucius 静态复核确认单文件和批量 contentHash 传递正确、quick_hash 去重语义未改变；完整 hash 的同大小中间字节 RED/GREEN 回归通过，但这只证明正确性，不证明后台导入性能。

### 27.3 当前外部矩阵与交接

A-E 仍全部 BLOCKED：缺少实体手机/Android/鸿蒙设备、已安装旧 PWA、受信任 HTTPS、测试账号、授权 NAS/SMB、弱网方案、真实素材指纹和真机 P-03/P-04/P-08 原始数据。redroid 当前 APK SHA 为 5F02332FC919DF5D0F3652F3DDC5F5E93B7B214FD48D0AEB73842457D741130A，登录未执行；它只能作为容器替代证据。

V16 只修正文档分级，没有新增代码变更。当前状态保持 AUDIT_WITH_INTERNAL_FINDINGS_AND_EXTERNAL_BLOCKERS；V16 结果仍须再交另一位独立审核 Agent 复核，不能自称独立审核通过。

## 28. V17 当前阶段复核：脚本生命周期与 redroid ADB（2026-08-03）

### 28.1 范围确认与新鲜证据边界

本节是当前阶段的收口记录，基于当前工作区、HEAD `724ed3738bd60964ff4ca48af78eca0f41e2c120` 和本节列出的新鲜命令；历史章节只作背景。已重新核对根目录 `AGENTS.md`、`CLAUDE.md`、本报告、`CHANGELOG.md`、需求 V14、路线图 V6、`.trae` 当前 spec、Git 状态、代码/测试/文档/UI 和 `scripts/redroid-smoke-v539.ps1`。未使用历史报告、前任 Agent 声明、旧 dist、mock 或桌面 Chromium 作为真实外部 PASS。

本轮继续使用 `codex-engineering-workflows / code-review-bugfix`，并按 `code-review-and-quality` 覆盖：后端并发状态机与错误处理、前端副作用生命周期、错误脱敏与路径/NAS/凭据输入、P-03/P-04/P-08 测量真实性、测试断言与全量回归、需求 V14/路线图 V6/6 Tab 实际入口、redroid 脚本的当前 dist/凭据/等待/失败传播。`docs/agent-workflow/` 未修改。

分类结论如下：内部代码/测试/文档问题与脚本问题单独记录；redroid 只记录 Android 容器替代证据；实体 Android、鸿蒙、PWA 真机、HTTPS、NAS、账号、弱网、真实素材和真机性能全部保持外部阻断边界。

### 28.2 P0/P1/P2 问题清单

| 级别 | 数量 | 当前清单 |
|------|------|----------|
| P0 | `0` | 未发现可确认 P0。 |
| P1 已闭合 | `5`（按问题组计数） | 并发状态机/前端隐藏 Tab/触控与 PWA 缓存/错误脱敏等既有阻断、空外部白名单、redroid 当前 dist/失败传播、V14 L-17 元数据、异步导入完整内容不可变性与 APK provenance。逐项历史复现和 RED/GREEN/反证见 §4、§19–§25。 |
| P1 未闭合 | `2` | `P1-V539-EXT-1` 真实 HTTPS/设备/NAS/账号/素材/性能缺失；`P1-V539-IMPORT/PERF-1` 完整 hash 在 HTTP 202 前同步 I/O，真实大文件/NAS 的导入等待和后台队列语义尚未量化。 |
| P2 已闭合 | `8` | 既有 `P2-V539-TEST-5`、报告增量、空 hash 注释、staging 失败日志 4 项；本轮新增 `P2-V539-TEST-6` 浏览器受控服务清理、`P2-V539-TEST-7` redroid 主动 ADB 会话、`P2-V539-TEST-8` 最终报告清理顺序、`P2-V539-TEST-9` 网络错误页误报阻断。 |
| P2 未闭合 | `9` | `P2-V539-SEC-3`、`P2-V539-DOC-1`、`P2-V539-DOC-2`、`P2-V539-TEST-2`、`P2-V539-TEST-3`、`P2-V539-SEC-4`、`P2-V539-TEST-4`、`P2-V539-IMPORT-1`、`P2-V539-IMPORT-2`。逐项延期理由见 §25.2 和 V18；本轮未把正常 fixture 回归扩大为全路径 PASS。 |

P1 `P1-V539-IMPORT/PERF-1` 的文件、输入、静态日志边界、根因、延期和验证已在 §27.2 记录；本轮没有用测试全绿掩盖同步 I/O 风险。既有闭合项的逐项复现、根因、最小修复和验证保留在对应章节，没有猜测新缺陷。

#### P2-V539-TEST-6：Windows 浏览器受控服务清理生命周期

- **文件与触发条件**：`web/scripts/browser-smoke-v539.mjs:118-247`、契约测试 `web/scripts/browser-smoke-v539.test.mjs:15-57`；使用当前 `web/dist`、`V539_CHROMIUM_PATH=D:\Dev\playwright-browsers\chromium-1169\chrome-win\chrome.exe`，运行唯一允许的 `node.exe scripts/browser-smoke-v539.mjs`。
- **实际输入、日志与退出码**：初次真实运行已测完 3 视口 × 6 Tab、543 控件且失败/溢出为 0，但在 `removeManagedTempRoot` 的 `rmSync` 报 `EPERM`，脚本退出码为 `1`；核查发现 3 个精确匹配本脚本临时目录的 `new-docket-cut-v539-server.exe` 孤儿进程。该证据不涉及生产业务失败。
- **根因验证**：Windows `detached/unref` 使主进程失去可等待的服务子进程生命周期；此前 `go run` 还会引入包装进程/默认 Go 临时目录锁。通过精确 PID、可执行路径和残留临时目录核对确认是清理时序/进程句柄问题，不把 EPERM 猜测成页面缺陷。
- **RED → GREEN**：先将契约改为要求可等待子进程，目标测试 `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs -t "保持可等待的子进程"` 复现 `1 failed / 12 skipped`；最小修复为直接 `go build -o` 当前服务二进制，使用本轮 `GOCACHE/GOTMPDIR`，移除 `detached/unref`，用 `taskkill`/`tasklist` 条件等待退出，并在安全的环境变量路径下重试 `rmdir`。
- **GREEN 与验证**：目标契约 `1/1`、脚本契约 `13/13`；当前脚本 exit `0`，3 视口 × 6 Tab `18/18`，543 控件，失败 0，页面/`.phone` 溢出 0，Chromium `136.0.7103.25`，报告 `cleanup.ok=true`；脚本退出后精确核查无 `new-docket-cut-v539-server.exe` 和 `new-docket-cut-v539-*` 临时目录。浏览器 readiness 仍使用条件等待，固定短间隔只用于轮询，不替代健康/UI 条件。

#### P2-V539-TEST-7：redroid 脚本依赖历史 ADB 会话

- **文件与触发条件**：`scripts/redroid-smoke-v539.ps1:76-88,218-221,286-288`；目标 `192.168.192.159:5554` TCP 可达但 `adb devices -l` 为空时运行脚本。
- **实际输入、日志与退出码**：修复前 `Test-NetConnection` 为 `True`，但未主动连接，脚本全部 `adb -s 192.168.192.159:5554` 命令 exit `1`，最终 exit `5`；这证明“端口可达”不等于 ADB 会话可用。
- **根因与修复**：脚本假设外部已有 ADB session。新增 `Connect-AdbTarget` 执行 `adb connect $Serial`，随后调用 `Invoke-Adb @("get-state")`，仅当连接 exit `0` 且状态严格为 `device` 才继续，否则 fail-fast；输出 `adb_connect_exit`、`adb_state_ready` 和不含凭据的连接详情。
- **验证结果**：新增契约使 RED 为 `12/13`、GREEN 为 `13/13`；当前 redroid 脚本 exit `0`，`adb_connect_exit=0`、`adb_state_ready=True`、`already connected to 192.168.192.159:5554`。运行时密码仍未提供，未提交或输出凭据。

### 28.3 redroid 替代证据（不是实体设备 PASS）

当前命令 `$env:V539_JAVA_HOME='D:\Dev\Tools\MicrosoftOpenJDK21\jdk-21.0.11+10'; $env:V539_ANDROID_SDK='D:\Dev\Android\sdk'; pwsh.exe -NoProfile -File .\scripts\redroid-smoke-v539.ps1` exit `0`，耗时约 `110.5s`。

- 目标 redroid `192.168.192.159:5554`，访问主机 `192.168.192.24`，服务地址 `http://192.168.192.24:8080`；`adb connect`/`get-state=device` 通过。
- 脚本先构建当前 `web/dist`，再执行 `cap copy android` 和 `assembleDebug --no-daemon --rerun-tasks`；Gradle `93 actionable tasks`、`BUILD SUCCESSFUL`，未使用旧 dist。
- 主机 TCP probe、APK 安装、App 启动均 exit `0`；WebView 为 `com.android.webview 125.0.6422.113`，top activity 为 `com.newdocketcut.app/.MainActivity`；Firefox/X Browser 地址栏、导航、PWA 页面可见均通过。
- 当前 APK `4,281,454` bytes，SHA-256 `5F02332FC919DF5D0F3652F3DDC5F5E93B7B214FD48D0AEB73842457D741130A`。当前 dist 23 个资产与 APK `assets/public` 逐文件 hash 一致；用户提供的 `4E7D...D7C13` 是历史指纹，不作为本轮当前证据。
- 浏览器脚本对当前 dist 资产的 fresh hash 为 `index-CZIFEZ_7.js=ccc8663d92cbc388e3ffb9da770c9b2ecaf302fef7a6d7332c6ff5298e1af552`（333,669 bytes）、`index-LfyvWChM.css=ed1a9f83104db5a92dc127b35e0b7fd9091d460dffba364c5b448db2a29d4806`（4,426 bytes）；服务响应与本地 dist hash 一致。
- `browser_login_attempted=False`、`browser_login_ready=False`、`browser_login_detail=未提供运行时测试密码`。因此不能宣称原生 APK 登录或浏览器运行时登录 PASS；redroid 不能关闭实体 Android、HTTPS、鸿蒙、PWA 真机或性能门禁。
- 脚本不写入 cookies/凭据；当前运行时密码没有提供。health/UI 使用条件轮询，短间隔仅作为轮询间隔。

### 28.4 A-E 外部验收阻断矩阵

| 门禁 | 状态 | 当前新鲜证据 | 缺少的真实关闭条件 |
|------|------|--------------|--------------------|
| A. PWA 真机安装、升级、旧缓存回退、离线恢复 | **BLOCKED** | 只有当前 dist 受控 Chromium 和 redroid 容器浏览器；没有实体手机、已安装旧版本和可控在线/离线切换。 | 真实手机、旧版本安装状态、网络控制、安装/升级/回退/离线恢复截图与日志。 |
| B. Android APK/WebView | **BLOCKED** | redroid APK 构建/安装、WebView、Firefox/X Browser PWA 导航和 APK provenance 通过；当前服务为 HTTP，未提供实体 Android、受信任 HTTPS、测试账号和原生全链路证据。 | 实体 Android 型号、Android/WebView 版本、APK 指纹、受信任 HTTPS、账号，以及原生登录/导入/编辑/素材/导出/错误脱敏/离线恢复截图日志。 |
| C. 鸿蒙浏览器/PWA/WebView | **BLOCKED** | 无真实鸿蒙设备、浏览器/WebView 版本和 hdc 链路。 | 鸿蒙设备、浏览器/WebView 版本、PWA/WebView 运行和真实素材链路截图日志。 |
| D. 真机性能 P-03/P-04/P-08 | **BLOCKED** | `npx.cmd tsx perf/bench-render.ts` exit `1`，明确 `PASS-MOCK-INSUFFICIENT`；没有真机、真实素材和原始数据。 | 真实设备/版本、真实 4K/H.264 一分钟素材指纹、scrub p95、主线程单帧原始数据、一分钟真实视频导出耗时。 |
| E. NAS/弱网/真实素材 | **BLOCKED** | 无授权 NAS/SMB、测试账号、弱网注入和合规真实素材指纹；本地 fixture、redroid 和 mock 不替代该门禁。 | 授权 NAS/SMB 地址、账号、弱网方案、真实素材指纹，以及浏览/导入/代理/编辑/导出/失败恢复证据。 |

### 28.5 最终命令、退出码与测试统计

| 命令 | 退出码与新鲜结果 |
|------|------------------|
| `go test -tags test ./... -short -timeout 300s -count=1` | `0`；13 个包，全绿；`internal/api` 约 `50.332s`。 |
| `go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` | `0`；20 轮通过，约 `213.838s`。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | `0`；单轮约 `90.436s`。这是设计内置约 95 秒超时测试，不能把该时长或非 short 宽集合的 600 秒命令超时阈值当成生产缺陷。 |
| `npm.cmd test` | `0`；43 files / 860 tests 全绿；仅有 jsdom Canvas 未实现提示。 |
| `npx.cmd tsc -b --pretty false` | `0`。 |
| `npm.cmd run build` | `0`；Vite 8.0.16，61 modules，当前 JS `333.66 kB`、CSS `4.42 kB`。 |
| `npm.cmd run test:stress` | `0`；`EditorPage` 119 tests × 10，10/10。 |
| `npm.cmd run verify:viz-colors` | `0`；20 个 CSS 变量、11 项双源颜色约束通过。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | `0`；13/13。 |
| `node.exe scripts/browser-smoke-v539.mjs` | `0`；唯一允许的浏览器脚本，当前 dist、Chromium 136.0.7103.25，18/18、543 控件、失败 0、页面/phone 溢出 0、cleanup true。 |
| `npx.cmd tsx perf/bench-render.ts` | `1`；`p50=0.00ms`、`p95=0.00ms`、`p99=0.01ms`，`PASS-MOCK-INSUFFICIENT`，不作为 P-04 PASS。 |
| redroid smoke | `0`；当前 dist → cap copy → Gradle assembleDebug → 安装/启动/WebView/Firefox/X Browser 替代链路通过，运行时登录未执行。 |
| `git diff --check` | `0`；仅 Windows LF/CRLF 转换提示，无 whitespace error。 |
| `D:\Dev\npm-global\codegraph.cmd status` | `0`；186 files / 3,138 nodes / 7,801 edges / 11.20 MB / pending 0，Index is up to date。 |
| `D:\Dev\npm-global\codegraph.cmd sync` | `0`；`Already up to date`。同步后 status 数值不变。 |
| `npx.cmd --no-install markdownlint-cli2 AGENTS.md CLAUDE.md CHANGELOG.md docs/review-v5.39-development-report.md` | `1`；4 files / 588 个历史 markdownlint issues；首个报告问题为既有 `docs/review-v5.39-development-report.md:987 MD056`，未命中 V17 新段。 |

### 28.6 工作区、CodeGraph、独立复核与 Git 边界

- 当前分支 `main`，HEAD `724ed3738bd60964ff4ca48af78eca0f41e2c120`；`git status --short` 为 dirty，当前统计为 43 个已修改路径、3 个未跟踪路径。未跟踪项包含既有 `docs/agent-workflow/`、markdownlint 原始日志和本轮导入测试；`docs/agent-workflow/` 未修改。
- CodeGraph `status`/`sync` 均 exit `0`；索引保持 `186 files / 3,138 nodes / 7,801 edges / 11.20 MB / pending 0`，未产生需要提交的 Git 操作。
- 本轮没有执行 `git add`、`commit`、`push`、`tag`、分支创建/切换、`reset`、`clean` 或历史改写；没有提交 cookies、凭据或伪造外部验收结果。
- V16 的 Confucius/之前只读复核以及本轮 Dirac 只读意见只覆盖此前 hash 风险边界，没有覆盖本节新改的浏览器生命周期和 redroid ADB 连接。尝试交给 Nietzsche 时平台返回 usage limit，未取得其审核结果；不能把该尝试写成独立 PASS。本节新结论必须再交另一位独立审核 Agent 复核。
- 下一步条件：取得真实手机和旧 PWA 安装状态、实体 Android 与受信任 HTTPS/测试账号、鸿蒙设备、授权 NAS/SMB 与弱网方案、合规真实素材指纹和 P-03/P-04/P-08 原始数据；同时根据真实 NAS 延迟数据重新设计完整 hash 的导入前置阶段，补取消/超大文件/批量压力和 staging 异常清理策略。

当前状态保持 `AUDIT_WITH_INTERNAL_FINDINGS_AND_EXTERNAL_BLOCKERS`，不是完整交付 PASS，也不是“独立审核通过”。

## 29. V18 独立 Agent 复核与两个 P2 收口（2026-08-03）

### 29.1 独立只读意见

独立 Agent Ohm（`019fc6ef-ac2c-7c02-a02b-96f6e7db9eee`）对当前工作区执行只读静态复核、PowerShell/JavaScript 语法核对和轻量契约检查；未执行昂贵设备/全链路测试，未读取或使用凭据，未执行 Git 写操作。它确认 P0 `0`、P1 已闭合 `5`/未闭合 `2` 的问题组口径、P2 既有边界和 A-E `BLOCKED` 没有被错误升级，同时提出两个新增 P2 和一个文档统计债务。

### 29.2 P0/P1/P2 当前口径

| 级别 | 已闭合 | 未闭合 | V18 结论 |
|------|--------|--------|----------|
| P0 | `0` | `0` | 未发现新增 P0。 |
| P1 | `5`（按问题组计数） | `2` | `P1-V539-EXT-1` 与 `P1-V539-IMPORT/PERF-1` 仍保持未闭合；没有因本轮脚本修复改变外部真实性边界。 |
| P2 | `8` | `9` | 新增 `P2-V539-TEST-8`、`P2-V539-TEST-9` 已闭合；`P2-V539-DOC-2` 正式文档历史压缩仍延期。 |

#### P2-V539-TEST-8：浏览器最终报告可能先写 PASS 再暴露清理失败

- **文件与触发条件**：`web/scripts/browser-smoke-v539.mjs:602-655`；受控服务、浏览器或项目删除任一清理步骤抛错时执行 `node.exe scripts/browser-smoke-v539.mjs`。
- **RED 复现**：新增契约先要求 `browser.close()`、`stopManagedServer()` 位于 `writeFileSync(reportPath, ...)` 之前，并要求 `report.browserCleanup`/`report.serverCleanup`；修复前目标测试 exit `1`，首个失败为报告写入位置早于 `browser.close()`（源码索引 `22861` 大于 `22769`）。静态控制流确认旧代码可能先将 `status=PASS` 落盘，再因服务清理抛错退出。
- **根因**：旧 `finally` 先计算状态并写报告，再关闭浏览器和受控服务；清理异常无法回写最终状态，且浏览器关闭异常可能短路服务清理。
- **GREEN 修复**：清理项目上下文、关闭浏览器、停止受控服务分别使用 `try/catch/finally`；`stopManagedServer` 即使进程等待失败也继续尝试临时目录清理并聚合错误；所有清理完成后才计算最终状态和写报告，清理失败写入 `browserCleanup`/`serverCleanup` 并将 `failed=true`。
- **验证**：目标契约 `1/1`、脚本契约 `15/15`；当前 dist 浏览器脚本 exit `0`，3 视口 × 6 Tab `18/18`、543 控件、失败/溢出 0，报告 `status=PASS`、`cleanup.ok=true`、`browserCleanup.ok=true`、`serverCleanup.ok=true`；精确核查无服务孤儿进程和临时目录。

#### P2-V539-TEST-9：redroid 网络错误页面可能被当作成功

- **文件与触发条件**：`scripts/redroid-smoke-v539.ps1:230-260` 的 `Start-BrowserCheck`；浏览器打开 `$BaseUrl` 后 UI XML 出现“网络错误”，同时未出现可用的 PWA 页面。
- **RED 复现**：新增契约要求显式提取 `$networkError`、`$page.Ready -and -not $networkError` 和“检测到网络错误页面”；修复前目标测试 exit `1`，缺少该负向判定。旧匹配式包含 `网络错误`，因此 `Wait-Ui` 将错误文案视为 ready，失败聚合只看 `PageReady`。
- **根因**：错误页面文案被放进成功 UI 匹配模式，`PageReady` 没有区分业务页面和网络错误页面。
- **GREEN 修复**：成功匹配模式移除 `网络错误`；单独计算 `$networkError`，仅当 `$page.Ready -and -not $networkError` 时设置 `PageReady=true`，并输出明确错误详情。
- **验证**：网络错误页契约 `1/1`、PowerShell parser `PASS`；正常 redroid 替代脚本重新运行 exit `0`，Firefox/X Browser 页面可见、`browser_login_attempted=False` 保持真实边界。未伪造网络错误页真实设备 PASS，错误分支通过静态契约和 fail-closed 控制流验证。

#### P2-V539-DOC-2：正式文档修订历史超过 10 条

- **文件与触发条件**：`docs/review-v5.39-development-report.md` 修订历史当前 20 条；`AGENTS.md`/`CLAUDE.md` 还保留大量历史修订条目。
- **根因**：历史审核记录持续追加，未按项目指令定期压缩为最多 10 条摘要。
- **延期理由**：本轮已追加 V18/V150 和完整证据，直接压缩 AGENTS/CLAUDE 的长期历史会产生大范围文档差异；保留历史可追溯性，登记为文档维护 P2，不影响代码、测试或外部验收边界。后续应在独立文档维护任务中合并旧版本摘要并保留当前 10 条。
- **当前验证**：V18 明确记录该债务；报告 P1/P2 计数现已标注“按问题组计数”，不再把历史条目数当作问题数。

### 29.3 V18 复核命令与结果

| 命令 | 退出码与统计 |
|------|--------------|
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs -t "最终报告"` | `0`；1/1。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs -t "网络错误页不得"` | `0`；1/1。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | `0`；15/15。 |
| `npm.cmd test` | `0`；43 files / 862 tests。仅有 jsdom Canvas 未实现提示。 |
| `npx.cmd tsc -b --pretty false` | `0`；无 TypeScript 错误。 |
| `npm.cmd run build` | `0`；Vite 8.0.16，61 modules，JS 333.66 kB，CSS 4.42 kB。 |
| `npm.cmd run test:stress` | `0`；119 tests × 10 轮，10/10 PASS。 |
| `npm.cmd run verify:viz-colors` | `0`；20 个 CSS 变量、11 项 `ACTION_COLORS` 双源约束通过。 |
| `go test -tags test ./... -short -timeout 300s -count=1` | `0`；13 个包全绿。 |
| `go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` | `0`；20 轮通过。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | `0`；单轮约 90.436s；这是设计内置约 95 秒超时测试，不能把该时长或 600 秒阈值当成生产缺陷。 |
| `node.exe scripts/browser-smoke-v539.mjs` | `0`；当前 dist Chromium 136.0.7103.25，18/18，543 控件，三层 cleanup 均 true。 |
| redroid smoke | `0`；当前 dist/APK provenance、ADB、安装、WebView、Firefox/X Browser 通过；APK SHA-256 仍为 `5F02332FC919DF5D0F3652F3DDC5F5E93B7B214FD48D0AEB73842457D741130A`，登录未执行。 |
| PowerShell parser | `0`；`redroid_ps_parse=PASS`。 |
| `git diff --check` | `0`；仅 Windows LF/CRLF 转换提示，无 whitespace error。 |
| `D:\Dev\npm-global\codegraph.cmd sync` | `0`；`Already up to date`。 |
| `D:\Dev\npm-global\codegraph.cmd status` | `0`；186 files / 3,138 nodes / 7,801 edges / 11.20 MB / pending 0。 |
| `npx.cmd --no-install markdownlint-cli2 AGENTS.md CLAUDE.md CHANGELOG.md docs/review-v5.39-development-report.md` | `1`；4 files / 588 个历史 issues；首个问题为既有 `AGENTS.md:42:994 MD038`，未因 V18 新增代码产生新的已确认问题。 |

V18 没有解除任何 A-E 外部阻断，也没有将 Ohm 的只读审计误写为“独立审核通过”。后续仍需另一位独立审核 Agent 复核 V18 新增脚本修复和 P2 文档债务处理边界。

## 30. V19 下一阶段独立复核与 topActivity 收口（2026-08-03）

### 30.1 范围、证据新鲜度与 Git 边界

本轮重新读取目标文件、项目指令、V14 需求、V6 路线图、`.trae` spec、当前报告、CHANGELOG、代码、测试和两个验收脚本。基线仍为 HEAD `724ed3738bd60964ff4ca48af78eca0f41e2c120`、分支 `main`；工作区已有未提交 WIP，本轮只在 `scripts/redroid-smoke-v539.ps1` 和 `web/scripts/browser-smoke-v539.test.mjs` 增加 topActivity 失败聚合及其契约测试，并同步本报告、AGENTS、CLAUDE、CHANGELOG。`docs/agent-workflow/` 未修改。

本轮没有执行 `git add`、`commit`、`push`、`tag`、分支创建/切换、`reset`、`clean` 或历史改写。历史 V18 及更早命令不替代本轮新鲜证据；redroid、桌面 Chromium、fixture 和历史 APK 均未升级为实体设备、NAS 或真实性能 PASS。

### 30.2 TDD 收口：P2-V539-TEST-4

**问题与根因**：`scripts/redroid-smoke-v539.ps1:300-302` 读取 `topResumedActivity` 后只输出 `app_top_activity`；`dumpsys activity` 非零退出或输出无匹配时，既没有把失败加入 `$failures`，也可能随其他检查通过返回成功。根因是诊断字段与验收失败聚合没有连接。

**RED**：在 `web/scripts/browser-smoke-v539.test.mjs:103-106` 增加“topActivity 查询失败必须进入统一失败聚合”契约，要求 `$top.ExitCode -ne 0`、空匹配分支和 `topActivity query failed`。修复前执行 `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs`，退出码 `1`，16 项中 15 项通过，首个失败为缺少 `$top.ExitCode -ne 0`。

**GREEN/REFACTOR**：在 `scripts/redroid-smoke-v539.ps1:322-324` 增加两个最小失败条件：`$top.ExitCode -ne 0` 和 `$null -eq $topActivityLine`，分别写入固定失败项；保留原始诊断输出，不改变其他 ADB/UI 断言。契约复跑为 `16/16`，PowerShell parser 为 `redroid_ps_parse=PASS`。本轮因缺少 Java 17+ 未进入 redroid 运行时，故不把设备故障注入写成运行时 PASS；控制流修复已由源码契约和 parser 验证。

### 30.3 P0/P1/P2 当前口径

| 级别 | 已闭合 | 未闭合 | 本轮结论 |
|------|--------|--------|----------|
| P0 | `0` | `0` | 未发现新增 P0。 |
| P1 | `5` | `2` | `P1-V539-EXT-1` 外部条件缺失；`P1-V539-IMPORT/PERF-1` 完整 hash 在 HTTP 202 前同步 I/O，均保持未闭合。 |
| P2 | `9` | `8` | `P2-V539-TEST-4` 已按 TDD 收口；其余 8 项保持未闭合，见下表。 |

#### 仍未闭合的 P1

- `P1-V539-EXT-1`：实体手机、旧版本 PWA、实体 Android、鸿蒙、受信任 HTTPS、测试账号、授权 NAS/SMB、弱网注入、合规真实素材/指纹和 P-03/P-04/P-08 原始数据均缺失。缺少任一外部条件即只能 `BLOCKED`。
- `P1-V539-IMPORT/PERF-1`：`internal/api/api.go:791-802` 的单文件导入、`835-893` 的批量导入在 HTTP 202 前调用完整 `media.ContentHash`；实现位于 `internal/media/hash.go:48-59`。本地 fixture 只能证明 hash 正确，不能证明真实大文件/NAS 的 202 延迟、取消和后台队列语义，因此不关闭。

#### 仍未闭合的 P2

| 编号 | 文件/触发输入 | 新鲜验证与延期理由 |
|------|---------------|--------------------|
| `P2-V539-SEC-3` | `internal/api/api.go:102,6113-6179,6219-6306`、`web/src/ExportPage.tsx:289,350,594-623`；AI/导出错误若含 `C:\secret`、NAS 路径或内部 URL，`last_error` 仍可被已认证详情接口/UI返回。 | 静态确认；本轮未凭 fixture 伪造 API/UI 已脱敏。需先定义“查看详情”的安全字段和日志保留策略，再补回归。 |
| `P2-V539-DOC-1` | 需求 V14 `:157` 保留删除线 O-05 历史表行，`:322` 又声明 O-05 不属当前验收。 | 文档读取确认漂移，不影响运行时；需由需求维护者把历史项移入明确历史分区或删除，并追加需求文档修订。 |
| `P2-V539-TEST-2` | `scripts/redroid-smoke-v539.ps1:170-191` 在配置运行时密码时使用 `adb shell input text $Password`；本轮 `REDROID_TEST_PASSWORD` 未设置。 | 未读取或输出密码，未执行运行时登录；需设计不把密码放进子进程参数的输入通道后再验证。 |
| `P2-V539-TEST-3` | `scripts/redroid-smoke-v539.ps1:225,250,266` 接受 `$BaseUrl`，但健康检查固定 `127.0.0.1:8080`、ADB TCP 探测固定 `192.168.192.24:8080`；自定义 BaseUrl 是触发输入。 | 默认地址未做 redroid 运行时验收（Java 前置阻断），自定义地址没有行为回归；需先明确服务监听端口与可达主机参数契约。 |
| `P2-V539-SEC-4` | `internal/config/config.go:256-334` 对相对路径、嵌套路径等只记录 warning，`cmd/server/main.go:111-112` 仍把原始列表传入运行时；配置非法项是触发输入。 | 静态确认运行时配置链路；未用工作目录 fixture 宣称实际放行。需明确 fail-fast 或过滤后保留策略，避免改变“磁盘暂未挂载仍可启动”的既有语义。 |
| `P2-V539-IMPORT-1` | `internal/api/api.go:779-990,2743-2881`；批量 fallback、符号链接替换、进程异常退出、清理失败和真实 NAS 输入仍未形成全路径行为回归。 | 正常批量 staging fixture 已通过，但按要求不把覆盖缺口写成全路径 PASS；需故障注入和授权 NAS。 |
| `P2-V539-IMPORT-2` | `internal/api/api.go:900-1007`；配额检查在 staging 复制前，`:972` 忽略 `RemoveAll` 错误，`cmd/server/main.go:114` 无启动扫描。并发超配额、强制终止和清理失败是触发条件。 | 本轮未把本地正常清理测试升级为异常生命周期证据；需定义 staging 配额预留、失败告警和启动扫描策略后实现。 |
| `P2-V539-DOC-2` | 报告及 `AGENTS.md`/`CLAUDE.md` 正式修订历史已超过项目要求的 10 条。 | 静态确认；本轮只追加当前 V19 记录，未做大范围历史压缩，以免改写长期审计语境；继续登记文档维护 P2。 |

本轮只读结构化复核还观察到 redroid `Start-Job`/`go run` 的子进程隔离、脚本运行时故障注入覆盖和 thumbnail cache miss 使用完整帧数探测等风险。由于 Java 前置阻断、缺少故障注入和真实性能原始数据，未将这些观察升级为新的确认性 P2，避免把“未覆盖”写成缺陷。

### 30.4 新鲜命令、退出码与统计

| 命令 | 退出码/统计 | 结论 |
|------|-------------|------|
| `go test -tags test ./... -short -timeout 300s -count=1` | `0`；13 个包全绿 | Go 全量通过。 |
| `go test -tags test ./internal/api -short -run "AIPlan\|V539\|Concurrent" -count=20 -timeout 600s` | `0`；20 轮，253.208s | 并发集合通过，单独记录，不含设计长测试。 |
| `go test -tags test ./internal/api -run '^TestGenerateAIPlanTimeout$' -count=1 -timeout 180s` | `0`；131.353s | 单轮设计内置长超时测试通过；不把设计时长或命令阈值解释为生产缺陷。 |
| `npm.cmd test` | `0`；43 files / 863 tests | 全量通过；仅有既有 jsdom Canvas 未实现提示。 |
| `npx.cmd tsc -b --pretty false` | `0` | TypeScript 通过。 |
| `npm.cmd run build` | `0`；Vite 8.0.16，61 modules，JS 333.66 kB，CSS 4.42 kB | 当前 dist 重建通过。 |
| `npm.cmd run test:stress` | `0`；119 tests × 10，10/10 | 压力回归通过。 |
| `npm.cmd run verify:viz-colors` | `0`；11 项、20 个 CSS 变量 | 双源颜色校验通过。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | `0`；16/16 | 唯一浏览器/redroid 脚本契约通过。 |
| `node.exe scripts/browser-smoke-v539.mjs` | `0`；Chromium 149.0.7827.55，3 视口 × 6 Tab = 18/18，543 控件，失败/页面溢出/phone 溢出均为 0 | 当前 dist、动态受控服务、条件等待和清理通过；不是真机证据。 |
| 浏览器 JSON 报告 | `status=PASS`；JS `ccc8663d...1af552`，CSS `ed1a9f...9d4806`；`cleanup.ok=true`、`browserCleanup.ok=true`、`serverCleanup.ok=true` | 报告写入发生在清理之后。完整 hash 见 `docs/test-results-browser-v539/report-v539.json`。 |
| `pwsh.exe -NoProfile -File .\scripts\redroid-smoke-v539.ps1` | `1`；当前 web dist 构建成功后在 `scripts/redroid-smoke-v539.ps1:25` 首个错误为 `Java 17+ is required...` | 未进入 `cap copy`、Gradle、APK、WebView 或浏览器验收；不产生当前 APK SHA 证据。 |
| ADB 只读状态检查 | `adb connect` 为 `already connected`，`get-state` 为 `device` | 仅证明 ADB 连接状态，不等同 redroid 脚本或 Android PASS；本轮无运行时密码。 |
| PowerShell parser | `0`；`redroid_ps_parse=PASS` | 脚本语法通过。 |
| `git diff --check` | `0`；仅 LF/CRLF 转换 warning，无 whitespace error | 工作区差异格式检查通过。 |
| `D:\Dev\npm-global\codegraph.cmd sync` | `0`；`Already up to date` | 代码/测试/脚本修改已同步索引。 |
| `D:\Dev\npm-global\codegraph.cmd status` | `0`；186 files / 3,138 nodes / 7,801 edges / 11.20 MB / pending 0 | Index up to date。 |
| `npx.cmd --no-install markdownlint-cli2 AGENTS.md CLAUDE.md CHANGELOG.md docs/review-v5.39-development-report.md` | `1`；4 files / 588 个历史 issues；首个问题为既有 `AGENTS.md:44:994 MD038` | 未把既有历史 lint 债务误报为 V19 回归；本轮新增段未出现首个问题。 |

### 30.5 A-E 外部验收矩阵

| 项目 | 状态 | 仍缺少的关闭条件 |
|------|------|------------------|
| A. PWA 真机安装、升级、旧缓存回退、离线恢复 | `BLOCKED` | 实体手机、已安装旧版本、可控在线/离线切换、安装升级回退截图与日志。 |
| B. Android APK/WebView | `BLOCKED` | 当前 redroid 因 Java 17+ 阻断，且 redroid 只能替代；仍缺实体 Android、HTTPS、真实账号、原生登录/导入/编辑/素材/导出/离线和脱敏证据。 |
| C. 鸿蒙 | `BLOCKED` | 鸿蒙设备、浏览器/WebView 版本和 hdc 链路。 |
| D. 真机性能 P-03/P-04/P-08 | `BLOCKED` | 真实设备、真实合规素材及 SHA-256、scrub p95、主线程单帧和一分钟视频导出原始数据；mock 结果不升级。 |
| E. NAS/弱网/真实素材 | `BLOCKED` | 授权 NAS/SMB、测试账号、弱网注入、真实素材指纹，以及浏览/导入/代理/编辑/导出/失败恢复全链路证据。 |

当前结论仍为 `AUDIT_WITH_INTERNAL_FINDINGS_AND_EXTERNAL_BLOCKERS`。本轮没有把 redroid、桌面 Chromium、mock、fixture、历史报告或历史 APK hash 写成真实外部 PASS；结果必须交另一位独立审核 Agent 复核。

## 31. V20 文档问题修复（2026-08-04）

本轮仅修复正式文档维护问题：AGENTS.md、CLAUDE.md 和本报告顶部修订历史均压缩为 10 条，CHANGELOG.md 和本报告中的残余 Markdownlint 格式问题已按原语义修复。未修改 docs/agent-workflow/，未执行 git add、commit、push、tag、分支、reset、clean 或历史改写。

文档修复不改变当前代码、测试、redroid 替代证据和 A-E 外部验收结论：真实设备、HTTPS、NAS、账号、合规素材、弱网和真机性能仍为 BLOCKED；完整 hash 在 HTTP 202 前同步 I/O 的 P1-V539-IMPORT/PERF-1 仍未闭合，结果仍须另一位独立审核 Agent 复核。

### 31.1 文档质量验证

- 目标文档集合：AGENTS.md、CLAUDE.md、CHANGELOG.md、docs/review-v5.39-development-report.md。
- Markdownlint：`npx.cmd --no-install markdownlint-cli2` 退出码 `0`，4 个文件、0 issues。
- UTF-8：4 个文件均严格解码通过，均无 BOM。

## 32. V21 当前内部门禁收口与 5554 替代验收（2026-08-04）

### 32.1 本轮代码收口

- 导入：在受控打开的文件句柄上计算 `QuickHashFile`，并在创建源时持久化 `quick_hash`；候选仅在 `ready` 且完整 hash 二次确认后返回 `exists`，失败候选不会阻断重试。
- 删除与补偿：粘贴补偿和重复导入使用 `DeleteSourceIfUnreferenced`，避免删除仍被 clip 引用的源。
- 导出：预检按 `source_id` 缓存完整 hash，避免同源多 clip 重复读取；后台启动前重新校验源状态和内容指纹。
- relink：代理重生成使用版本化 artifact，最终状态使用 CAS；锁内重取最新源后再计算旧 artifact，降低并发 relink 遗留未引用文件的风险。
- 前端：素材库收到 WebSocket `exists` 后刷新并移除临时素材，避免重复导入结果残留。
- 测试稳定性：配额为 0 的异步导入回归在断言后等待 `WaitImports`，并修复测试中的未检查 HTTP 错误，使临时 staging 清理和 `go vet -tags test ./...` 均可收口。

### 32.2 新鲜验证

| 命令/证据 | 结果 |
|-----------|------|
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；13 个包全绿。 |
| `go vet -tags test ./...` | `0`；测试代码 HTTP 错误检查告警已清零。 |
| relink/导入候选/导出 hash 定向回归 | `0`；`internal/api` 定向集合通过。 |
| `npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 864 tests。 |
| `npx.cmd tsc -b --pretty false`、`npm.cmd run build` | 均为 `0`；Vite 8.0.16，61 modules，JS `333.66 kB`、CSS `4.42 kB`。 |
| `npm.cmd run test:stress` | `0`；`EditorPage.test.tsx` 119 tests × 10，10/10。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；16/16。 |
| `node.exe scripts/browser-smoke-v539.mjs` | `0`；3 视口 × 6 Tab = 18/18，543 控件，失败/溢出均为 0，清理成功。 |
| PowerShell parser | `0`；`redroid_ps_parse=PASS`。 |
| CodeGraph | `0`；186 files / 3,184 nodes / 8,148 edges / 11.57 MB，pending 0，Index up to date。 |

### 32.3 用户授权的 redroid 5554 替代证据

本轮按用户明确授权使用 `192.168.192.159:5554`（不改变脚本默认安全边界的其他端口约定）。命令先重建当前 `web/dist`，再执行 Capacitor copy、Gradle `assembleDebug --no-daemon --rerun-tasks`、APK 安装和运行时检查；退出码为 `0`。

- Java：Microsoft OpenJDK `21.0.12`；Android SDK 与 Gradle 构建成功。
- APK：`4,281,450` bytes；SHA-256 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`。
- 运行时：ADB `device`、应用启动、WebView `com.android.webview 125.0.6422.113`、`com.newdocketcut.app/.MainActivity`、Firefox/X Browser 页面和 `admin/admin` 登录后项目页均通过。
- 证据性质：这是 Android 13 redroid 容器替代证据，不是实体 Android、鸿蒙、PWA 真机或物理触控验收。

### 32.4 状态与剩余阻断项

- `P1-V539-IMPORT/PERF-1` 已关闭：单文件/批量导入请求阶段只执行受控句柄上的 `QuickHashFile`，完整 ContentHash 在 HTTP 202 后由后台 staging 计算；`TestImportSourceQuickHashCandidateDefersFullHash` 等回归和 Go 全量通过。
- 导出完整 hash 后至 FFmpeg 读取之间仍存在 P2 级 TOCTOU/不可取消窗口（V22 已由 §33 的 staging/取消上下文收口）。
- 同批相同路径当前安全地各建 pending；若 O-20 明确要求同批 in-flight 合并，仍需补合并策略和回归（V22 已由 §33 收口）。
- 真实手机/PWA 升级回退、实体 Android、鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/素材、弱网以及 P-03/P-04/P-08 真机原始数据仍为 `BLOCKED`。
- `go vet -tags test ./...` 与 `git diff --check` 均为 `0`；race 目标仍受 `runtime/cgo` 工具链失败影响，未把环境工具链问题冒充业务回归。

当前状态更新为 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP`；内部 P1 已清零，导入完整 hash 时序项已关闭；可以进入下一阶段的独立外部验收准备，但不能宣称完整交付 PASS。未执行 `git add`、`commit`、`push`、`reset`、`clean` 或历史改写。

## 33. V22 导出快照、relink 并发与同批导入去重收口（2026-08-04）

本节覆盖并更新 §32.4 的当前状态。代码按 `codex-engineering-workflows / code-review-bugfix` 和 TDD 执行 RED→最小实现→GREEN→旧回归；本轮未执行 Git 写操作。

### 33.1 内部代码收口

- 导出：后台完整 hash/源规格复核成功后，按 source 建立 `export-staging/<export-id>-*` 快照；复制过程流式校验 SHA-256，快照失败、源变化或取消均 fail-closed，FFmpeg 只读取快照，任务结束清理 staging。`ContentHashContext`、快照复制和 FFmpeg 任务共享取消上下文。
- relink：在 `relinkMu` 内重新读取 source 并重新匹配最新规格；并发更新不再被锁外过期探测覆盖。
- 批量导入：按 `openImportInput` 的受控解析路径合并同批 in-flight source，重复路径复用同一 pending source；整批结果写入响应后才统一调度后台任务，避免快速候选删除临时 source 后复用失效 ID；不同路径仍依赖 quick hash 候选和后台完整 hash 校验。
- 新增回归：导出快照稳定性、导出取消、导出源变化、ContentHash 取消、relink 锁内规格复核、同批同路径去重；所有测试均先有 RED，再以最小改动 GREEN。

### 33.2 新鲜软件门禁

| 命令/证据 | 结果 |
|-----------|------|
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；13 个包全绿。 |
| `go vet -tags test ./...` | `0`。 |
| `npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 864 tests；仅有既有 jsdom Canvas 未实现提示。 |
| `npx.cmd tsc -b --pretty false`、`npm.cmd run build` | 均为 `0`；Vite 8.0.16，61 modules，JS `333.66 kB`、CSS `4.42 kB`。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；16/16。 |
| `node.exe scripts/browser-smoke-v539.mjs` | `0`；3 视口 × 6 Tab = 18/18，543 控件，失败/页面溢出/phone 溢出均为 0，清理成功。 |
| `D:\Dev\npm-global\codegraph.cmd sync/status` | `0`；187 files / 3,213 nodes / 8,256 edges / 11.57 MB，pending 0，Index up to date。 |
| `git diff --check` | `0`；无 whitespace error。 |

### 33.3 V22 用户授权的 5554 redroid 历史替代证据

本小节保留 V22 的历史运行记录，不代表 V23 最新重跑；V23 本次未提供运行时密码，当前证据以 §34.3 为准。

命令使用 `192.168.192.159:5554`、`http://192.168.192.24:8080`、Java `21.0.12`、Android SDK，先重建当前 `web/dist`，再执行 Capacitor copy、Gradle `assembleDebug --rerun-tasks`、安装和运行时检查；脚本退出码 `0`。

- APK `4,281,450` bytes；SHA-256 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`。
- ADB `device`；WebView `com.android.webview 125.0.6422.113`；top activity `com.newdocketcut.app/.MainActivity`。
- Firefox/X Browser 页面可见，`admin/admin` 登录后项目页可见。
- 证据边界：这是 Android 13 redroid 容器替代，不是实体 Android、鸿蒙、PWA 真机、物理触控或真机性能验收。

### 33.4 当前交付判断

- 本轮明确的导出 TOCTOU、relink 并发规格和同批同路径 in-flight 阻断已收口；当前可进入“独立外部验收准备/交付候选”阶段。
- 独立复核确认的非阻断 P2 技术债：staging `RemoveAll` 错误/配额预留/启动扫描未闭合；hash/复制仅在 chunk 间检查取消，阻塞 NAS/SMB 单次读取时不能即时中止；历史空 `ContentHash` source 仍不进入 hash revalidation/staging；同批路径键对大小写/别名的极端合并不足；已有 pending quick_hash 的不同路径/跨请求仍不合并（保守避免 quick_hash 碰撞）。
- 历史章节仍登记的其他低优先级技术债（脚本自定义地址与密码输入、安全错误详情、需求历史清理等）未在本轮扩大范围，不能写成已闭合；它们不阻断本轮进入外部验收准备，但应进入后续 hardening backlog。

### 33.5 独立只读复核结论

独立 Agent 对本轮变更及 V155 同批导入竞态修复执行只读复核，未修改文件、未执行 Git 写操作：确认整批结果在 HTTP 202 响应写入后才统一调度，未发现任务/句柄/WaitGroup 泄漏；定向导出/relink/批量/ContentHash 回归、Go 全量、`go vet`、4 份正式文档 Markdownlint、`git diff --check` 与 CodeGraph 均通过；未发现新增 P0/P1。结论为可进入独立外部验收准备，不等同完整交付 PASS；上述非阻断 P2 与 A-E 外部门禁继续保留。

- A-E 外部门禁仍全部 `BLOCKED`：真实手机安装升级/离线回退、实体 Android、鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网注入、P-03/P-04/P-08 真机原始数据。
- 因外部条件未具备，当前状态是 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP`，不是完整交付 PASS；结果仍需另一位独立审核 Agent 复核。

## 34. V23 同 inode 内容基线与 redroid 隔离验收（2026-08-04）

本节覆盖前文“完整 hash 已移至 HTTP 202 后”的过时当前结论；前文版本保留为历史证据，不作为现状依据。本轮按 `code-review-bugfix` 和 TDD 执行 RED→最小实现→GREEN→旧回归，未执行 Git 写操作。

### 34.1 内部正确性修复

- 单文件和批量导入在受控文件句柄上保存请求阶段完整 SHA-256；后台 staging 复制后比较该基线，防止同 inode、同大小、恢复 mtime 的中间字节变更绕过校验。
- relink 在没有请求阶段基线的兼容路径上对源文件进行第二次完整 hash 稳定性校验；完整 hash 失败或不稳定均 fail-closed。
- 新增 `TestImportSourceRejectsSameInodeMiddleMutation`、`TestImportBatchRejectsSameInodeMiddleMutation`、`TestRelinkSnapshotRejectsUnstableContent` 三项回归；三项均完成 RED→GREEN。
- 正确性修复保留 `P1-V539-IMPORT/PERF-1`：完整 hash 发生在 HTTP 202 前，真实大文件/NAS 延迟、取消行为和 O-20 后台队列语义尚未现场量化，不得宣称性能 PASS。

### 34.2 新鲜软件门禁

| 命令/证据 | 结果 |
|-----------|------|
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；13 个包全绿，`internal/api` 92.202s。 |
| `go vet -tags test ./...` | `0`。 |
| `npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 867 tests；仅有既有 jsdom Canvas 未实现提示。 |
| `npx.cmd tsc -b --pretty false`、`npm.cmd run build` | 均为 `0`；Vite 8.0.16，61 modules，JS `333.66 kB`、CSS `4.42 kB`。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；19/19。 |
| PowerShell 7 `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554` | `0`；见 34.3。 |
| `D:\Dev\npm-global\codegraph.cmd sync/status` | `0`；187 files / 3,220 nodes / 8,317 edges，pending 0，Index up to date。 |

### 34.3 5554 redroid 替代证据

- 使用 `HealthUrl=http://127.0.0.1:8080` 与 `BaseUrl=http://192.168.192.24:8080` 分离健康检查和 redroid 访问；脚本仅接受 ADB 5554、HTTP 根 URL，拒绝 userinfo/query/fragment/path。
- 受控 Go 服务使用临时 CONFIG、DataDir、media_roots；本次输出 `redroid_config_isolated=True`，脚本 finally 清理临时目录。
- Java `21.0.12`、APK `4,281,450` bytes、SHA-256 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`；ADB `device`、host TCP probe、安装、应用启动、WebView `125.0.6422.113`、topActivity、Firefox/X Browser 页面均通过。
- 本次未设置 `REDROID_TEST_PASSWORD`，输出 `browser_login_attempted=False`；不能把本次结果写成账号登录通过。该证据仍仅为 Android 13 redroid 容器替代，不是实体 Android、鸿蒙、PWA 真机、物理触控或真机性能验收。

### 34.4 当前阻断与阶段判断

- 内部完整性 P1 已由本轮代码修复覆盖；`P1-V539-IMPORT/PERF-1` 因同步完整 hash 的真实 NAS/大文件性能边界重新保持未闭合。
- `P1-V539-EXT-1` 仍未闭合：真实手机升级/离线回退、实体 Android、鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机原始数据均缺失，继续标记 `BLOCKED`。
- P2 backlog 仍包括 staging 异常清理/启动扫描/配额预留、取消在单次 NAS/SMB 读取中的响应性、redroid ADB 超时与树清理、密码通过进程参数输入、配置 warning-only 边界和错误详情脱敏；本轮不将其伪装为已闭合。
- 当前状态为 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_PERF_OPEN`，可进入下一阶段的独立外部验收准备，但不是完整交付 PASS；需独立 Agent 复核本节后再推进外部门禁。

## 35. V24 redroid 生命周期与敏感参数硬化（2026-08-04）

本节覆盖 §34 中已列出的 redroid 脚本 P2；真实设备、NAS、HTTPS 和大文件性能边界不因替代脚本变绿而关闭。本轮按 TDD 执行契约 RED→最小实现→GREEN→全量回归，未执行 Git 写操作。

### 35.1 脚本硬化

- `Invoke-ExternalWithTimeout` 统一包装 ADB，普通命令 30s、UI 查询 15s、受控服务构建 180s；超时杀死进程并把 `TimedOut` 传播到失败证据。
- 受控服务改为 `go build -o <临时目录>/server.exe` 后 `Start-Process` 启动；finally 使用 `.Kill($true)` 和 `WaitForExit`，不再使用 `Start-Job/go run`。
- 运行时密码经 ADB stdin 写入随机设备临时文件，`input text` 只引用文件路径，随后在 finally 删除；密码不进入 adb 命令参数。本轮未设置密码，故只验证静态契约和无密码路径，未宣称登录 PASS。
- 临时环境删除使用 `-ErrorAction Stop`；输出 `redroid_cleanup_ok=True/False`，删除失败或目录残留以退出码 6 失败。

### 35.2 新鲜门禁

| 命令/证据 | 结果 |
|-----------|------|
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；23/23。新增的 4 项 P2 契约先 RED（4 failures），实现后 GREEN。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；13 个包全绿，`internal/api` 75.297s。 |
| `go vet -tags test ./...` | `0`。 |
| `npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 871 tests。 |
| PowerShell 7 `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554 -BaseUrl http://192.168.192.24:8080 -HealthUrl http://127.0.0.1:8080` | `0`；`redroid_cleanup_ok=True`，见 35.3。 |
| `D:\Dev\npm-global\codegraph.cmd sync/status` | `0`；187 files / 3,220 nodes / 8,317 edges，pending 0，Index up to date。 |

### 35.3 当前 5554 替代证据

- 服务健康检查、ADB 连接、host TCP probe、APK 安装、应用启动、WebView 125.0.6422.113、topActivity、Firefox/X Browser 页面均通过；APK SHA-256 仍为 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`。
- 本轮服务不是 `go run` 临时作业，而是临时隔离配置下的直接 `server.exe`；清理结果已由脚本实际输出 `redroid_cleanup_ok=True` 证明。
- 本轮未设置 `REDROID_TEST_PASSWORD`，因此 `browser_login_attempted=False`；这是 redroid 容器替代证据，不是实体 Android、鸿蒙、物理触控或真机性能验收。

### 35.4 剩余阻断

- `P1-V539-IMPORT/PERF-1` 仍开放：完整 hash 在 HTTP 202 前执行，真实大文件/NAS 延迟、取消和后台队列语义没有现场数据。
- `P1-V539-EXT-1` 仍 `BLOCKED`：真实手机升级/离线回退、实体 Android、鸿蒙、HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机数据缺失。
- 剩余 P2 主要是 staging 启动扫描/配额预留/异常生命周期、NAS 单次读取取消响应、配置 warning-only 边界和错误详情脱敏；本轮不把这些条件性风险写成已闭合。
- 当前状态为 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_PERF_OPEN`，可继续外部验收准备，不能宣称完整交付 PASS。

## 36. V25 redroid 密码失败清理与退出码收口（2026-08-04）

本节覆盖独立复核在 §35 发现的 redroid 密码临时文件清理 P1，并补齐两个相关 P2；按 TDD 执行 RED→最小实现→GREEN→全量回归，未执行 Git 写操作。

### 36.1 修复内容

- `Invoke-LoginIfConfigured` 在调用写入 helper 前先生成并持有随机设备路径；`New-DevicePasswordFile` 写入超时或非零退出时，调用方仍会进入 finally 执行 `rm -f`，不再因路径变量为 null 而遗留密码文件。
- 密码文件删除失败不抛出覆盖登录主错误，而是记录 `redroid_password_cleanup_ok=False` 并汇入最终清理失败证据。
- `requestedExitCode` 初始为未知失败 `1`，主体断言失败置 `5`，仅正常完成置 `0`；临时环境/密码清理失败只有在主体正常完成时返回 `6`，不覆盖未捕获异常或首个 redroid 失败分类。
- 外部命令超时后等待 stdout/stderr 读取任务最多 5 秒，再释放进程对象，避免异步输出任务悬挂。

### 36.2 新鲜验证

| 命令/证据 | 结果 |
|-----------|------|
| 契约 RED | 新增 3 项契约，26 项中 3 项失败；原有 23 项通过。 |
| `npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；26/26。 |
| PowerShell 7 parser | `0`；`redroid_ps_parse=PASS`。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` + `go vet -tags test ./...` | 均退出 `0`；13 个 Go 包全绿。 |
| `npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 874 tests；仅既有 jsdom Canvas 提示。 |
| `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554 -BaseUrl http://192.168.192.24:8080 -HealthUrl http://127.0.0.1:8080` | `0`；`redroid_password_cleanup_ok=True`、`redroid_cleanup_ok=True`。 |
| 同脚本设置无效临时密码的负向登录分支 | 主体退出 `5`（runtime login 失败）；`redroid_password_cleanup_ok=True`、`redroid_cleanup_ok=True`，设备端密码文件探针为 `0`。 |
| `D:\Dev\npm-global\codegraph.cmd sync/status` | `0`；187 files / 3,220 nodes / 8,317 edges，pending 0，Index up to date。 |

### 36.3 当前阶段判断

- 新发现的 redroid 密码清理 P1、主体退出码覆盖 P2、超时输出收尾 P2 已闭合；无密码主路径仍为 `browser_login_attempted=False`，另行无效密码负向分支仅证明失败清理和退出码传播，不宣称登录通过。
- `P1-V539-IMPORT/PERF-1` 仍开放：同步完整 hash 的真实大文件/NAS 延迟、取消和后台队列语义尚未现场量化。
- `P1-V539-EXT-1` 仍 `BLOCKED`：实体 Android/鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机数据缺失。
- 当前仍为 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_PERF_OPEN`，可以进入独立外部验收准备，不能宣称完整交付 PASS。

## 37. V26 导入 staging 生命周期收口（2026-08-04）

本节按 TDD 收口 `P2-V539-IMPORT-2` 中可在本机闭合的 staging 清理子项；配额预留和真实 NAS 生命周期仍保留为未闭合边界。本轮未执行 Git 写操作。

### 37.1 修复内容

- 新增 `CleanupStaleStaging` 启动扫描：只解析服务 `DataDir` 下的 `.import-*` 与 `export-staging/<export-id>-*` 目录，只清理超过 24 小时的内部临时目录；不扫描媒体根目录，不删除用户源文件、导出成品或 `export-staging` 根目录。
- 启动扫描先解析 `DataDir` 符号链接；非目录、读取失败和单项删除失败均保留可诊断错误，单项失败计入 `Failed`，不阻断服务启动。
- `export-staging` 根目录若是符号链接则跳过，不跟随到 `DataDir` 外部删除。
- 导入和导出 staging cleanup 改为调用 `removeStagingDir`，`RemoveAll` 失败输出 `staging_cleanup_failed` 结构化日志，不再静默吞掉。
- 新增 4 项回归：过期/未过期/无关路径边界、非法根目录错误、重复 cleanup 幂等性、严格十进制 export ID；先 RED（符号缺失）后 GREEN。

### 37.2 新鲜软件门禁

| 命令/证据 | 结果 |
|-----------|------|
| `go test -tags test ./internal/api -run 'Test.*Staging' -count=1` | `0`；新增 staging 回归全绿。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；13 个 Go 包全绿，`internal/api` 110.594s。 |
| `go vet -tags test ./...` | `0`。 |
| `npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 874 tests；仅既有 jsdom Canvas 未实现提示。 |
| `npx.cmd tsc -b`、`npm.cmd run build` | 均为 `0`；Vite 8.0.16，61 modules。 |
| `D:\Dev\npm-global\codegraph.cmd sync/status` | `0`；189 files / 3,245 nodes / 8,371 edges，pending 0，Index up to date。 |
| `git diff --check` | `0`；仅报告既有 CRLF 转换提示。 |

### 37.3 5554 redroid 替代证据

- 使用 `V539_JAVA_HOME=D:\Dev\microsoft-jdk-21.0.12\jdk-21.0.12+8`、`V539_ANDROID_SDK=D:\Dev\Android\sdk`，当前 dist → Capacitor copy → Gradle APK 构建、服务健康、ADB `192.168.192.159:5554`、安装/启动、WebView `125.0.6422.113`、topActivity、Firefox/X Browser 页面全部通过，脚本退出码 `0`。
- 本次输出 `redroid_password_cleanup_ok=True`、`redroid_cleanup_ok=True`；未提供运行时测试密码，`browser_login_attempted=False`，不宣称账号登录通过。
- APK 为 `4,281,450` bytes，SHA-256 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`。该结果仍只是 redroid 容器替代证据，不替代实体 Android、鸿蒙、物理触控、HTTPS、NAS 或真机性能门禁。

### 37.4 当前阶段判断

- `P2-V539-IMPORT-2` 的 staging 清理错误可观测性和启动扫描子项已闭合；启动扫描尚未增加跨进程锁，配额预留、异常进程生命周期全路径故障注入、NAS 单次读取取消响应仍未闭合，不能把该问题组整体写成 PASS。
- `P1-V539-IMPORT/PERF-1` 仍开放：完整 ContentHash 在 HTTP 202 前同步执行，真实大文件/NAS 延迟、取消和后台队列语义尚未量化。
- `P1-V539-EXT-1` 及 A-E 外部门禁仍为 `BLOCKED`：实体手机/Android/鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机原始数据缺失。
- 当前状态仍为 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_PERF_OPEN`；可以进入“独立外部验收准备”阶段，不能宣称完整交付 PASS。

## 38. V27 导入完整 ContentHash 请求解耦（2026-08-04）

本节是 V26 之后的权威增量记录。本轮只修复可在本机复现的请求延迟阻断，不把异步基线完成前的源变更、真实 NAS 取消/队列语义或外部设备门禁写成 PASS；未执行 Git 写操作。

### 38.1 RED、根因与最小修复

- **RED**：新增 `TestImportSourceContentHashDoesNotBlockAccepted`，注入阻塞的 `ContentHashFileFn` 后旧实现一直停在请求阶段，测试以 `HTTP 202 blocked on full content hash` 退出码 `1`；批量路径同样以阻塞 hash 复现。
- **修复**：`internal/api/api.go` 新增 `startImportContentHash`/`awaitImportContentHash`。`importSource`、`importBatchHandler` 和 `uploadSourceHandler` 只在请求阶段完成受控打开、QuickHash、身份记录和 source 绑定，完整 ContentHash 由 `importWG` 追踪的后台任务计算；worker 取得基线后才进入 staging。批量释放请求阶段句柄，后台重新打开并校验 SameFile、大小、mtime；完整 hash 信号量上限为 4，避免一次批量请求压满 NAS。hash 和分块 staging 复制均响应 shutdown context，`cmd/server/main.go` 先等待导入再关闭队列，`internal/jobs.Queue.CloseTimeout` 防止卡住的 worker 无限拖住进程；`WaitImportsTimeout`/`WaitBackgroundTimeout` 超时均跳过 Store 关闭；HTTP Shutdown 超时则取消后台并直接退出，避免活动 handler 在 Wait/Add 后访问已关 Store。
- **fail-closed 边界**：哈希前后身份变化、哈希失败、空 hash、staging 复制后 hash 不匹配均标记 source failed。为了不把异步设计误写成不可变性绝对保证，同 inode 回归先等待基线捕获再改写中间字节；若源在基线完成前已被改写，当前异步策略无法从请求时未保存的完整内容推断原始字节，该边界仍保留为 P1。

### 38.2 当前问题分级

| 级别 | 当前状态 | 结论 |
|------|----------|------|
| P0 | `0` | 本轮未发现可确认 P0。 |
| P1 主请求延迟子项 | `已修复` | 单文件、批量和上传不再同步等待完整 hash；但真实 NAS 大文件延迟、取消/队列语义及基线完成前源变更边界仍未现场闭合，`P1-V539-IMPORT/PERF-1` 整体继续开放。 |
| P1 外部 | `BLOCKED` | `P1-V539-EXT-1` 的实体 Android/鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机数据仍缺失。 |
| P2 | `部分收口` | 单文件/批量/upload 异步响应回归和本机 semaphore/分块复制取消回归已补；跨进程启动锁、配额预留、单次 NAS Read 的真实取消响应和其它历史安全/文档/脚本项仍按前文保留。 |

### 38.3 新鲜软件门禁

| 命令/证据 | 结果 |
|-----------|------|
| 旧实现 RED：`go test -tags test ./internal/api -run '^TestImportSourceContentHashDoesNotBlockAccepted$' -count=1 -timeout 20s` | `1`；`HTTP 202 blocked on full content hash`。 |
| 新增请求解耦回归：`go test -tags test ./internal/api -run '^TestImport.*ContentHashDoesNotBlockAccepted$' -count=5 -timeout 120s` | `0`；单文件/批量 5 轮通过。 |
| upload 202 回归：`go test -tags test ./internal/api -run '^TestUploadSourceContentHashDoesNotBlockAccepted$' -count=3 -timeout 180s` | `0`；upload 3 轮通过。 |
| 关停取消回归：分别运行 `go test -tags test ./internal/api -run '^TestImportContentHashCancellationStopsSemaphoreWait$' -count=3 -timeout 180s` 和 `go test -tags test ./internal/api -run '^TestCopyImportSnapshotWithContextStopsBeforeRead$' -count=3 -timeout 180s` | 均为 `0`；hash semaphore cancel、分块 staging cancel 均通过。 |
| 同 inode/替换路径回归：`go test -tags test ./internal/api -run 'TestImportSourceContentHashDoesNotBlockAccepted\|TestImportSourceDoesNotProcessReplacedPath\|TestImportSourceRejectsSameInodeMiddleMutation\|TestImportBatchRejectsSameInodeMiddleMutation' -count=10 -timeout 180s` | `0`；10 轮通过；同 inode 测试在基线捕获后再变更。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；13 个 Go 测试包通过，`internal/api` `55.245s`。 |
| `go vet -tags test ./...` | `0`。 |
| `go test -race -tags test ./internal/api ...` | `UNKNOWN/未执行完成`；当前 Windows Go `cgo.exe` 返回 exit status 2，不能把 race 结果写成 PASS。 |
| `cd web; npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 874 tests；仅既有 jsdom Canvas 未实现提示。 |
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；V28 快照为 26/26；当前契约已扩展为 29/29，详见 §40. |
| `cd web; npm.cmd run build`（redroid 脚本内） | `0`；Vite 8.0.16，61 modules。 |
| `git diff --check` | `0`；仅既有 LF/CRLF 转换提示，无 whitespace error。 |
| `D:\Dev\npm-global\codegraph.cmd sync/status` | `0`；189 files / 3,265 nodes / 8,254 edges / 12.63 MB，pending 0，Index up to date。 |

### 38.4 5554 redroid 替代证据与外部边界

本轮重新运行 `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554 -BaseUrl http://192.168.192.24:8080 -HealthUrl http://127.0.0.1:8080`，只允许 5554；当前 dist → Capacitor copy → Gradle `assembleDebug --rerun-tasks` → 安装/启动链路退出码均为 0，`server_health_ready=True`、`adb_state_ready=True`、WebView `125.0.6422.113`、topActivity、Firefox/X Browser 页面均 ready。APK `4,281,450` bytes，SHA-256 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`；`redroid_password_cleanup_ok=True`、`redroid_cleanup_ok=True`。无运行时测试密码，`browser_login_attempted=False`，不宣称登录 PASS。redroid 仍不能替代实体 Android/鸿蒙、物理触控、HTTPS、NAS、真实账号/素材、弱网或真机性能。

### 38.5 当前阶段判断

- 当前可进入“独立外部验收准备”阶段；内部新增的请求延迟回归已闭合，但完整导入不可变性和真实 I/O 生命周期仍不是最终 PASS。
- `P1-V539-EXT-1` 及 A-E 外部门禁继续 `BLOCKED`。完整交付状态仍为 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_BASELINE_BOUNDARY_OPEN`，不是 `READY_FOR_DELIVERY`。

## 39. V28 ContentHash 可取消 Reader 子项与下一阶段准入（2026-08-04）

本节是当前工作区的最新权威增量记录。本轮按 `code-review-bugfix` 工作流执行：独立复核先发现取消监视 goroutine 的竞态，再按 RED→最小修复→GREEN→全量回归收口可在本机证明的子项；未执行 Git 写操作。

### 39.1 RED、根因与最小修复

- **RED 1**：新增 `TestContentHashReaderContextStopsBlockedRead` 首次编译失败，缺少 `contentHashReaderContext`；补齐实现后，阻塞 Reader 在取消后返回 `context.Canceled`。
- **RED 2**：新增 `TestContentHashFileContextStopsBlockedPipeRead` 首次因无条件 `Seek` 返回 `illegal seek`；修复为普通文件保留偏移恢复，管道等不可 seek 句柄直接消费并在取消错误返回时 best-effort 关闭句柄。
- 独立复核发现旧实现的取消 watcher 可能选择 `cancelDone` 而跳过 `Close`，且读结果与 context 取消存在成功返回竞态；现已移除 watcher，并在收取读结果、发送 ack 和 EOF 前后检查 `ctx.Err()`。
- 可取消 Reader 使用单个后台读取循环和可复用 128 KiB 缓冲区，不为每个 chunk 创建 goroutine；取消后的句柄不再复用，导入关停继续 fail-closed。

### 39.2 当前问题分级与边界

| 级别 | 当前状态 | 结论 |
|------|----------|------|
| P0 | `0` | 本轮未发现可确认 P0。 |
| P1 `P1-V539-IMPORT/PERF-1` | `未闭合` | 请求已不再同步等待完整 hash；可取消 Reader/pipe 路径已补回归，但普通 Windows regular/SMB 的同步 `ReadFile`、`Stat` 是否能被 `os.File.Close` 打断，以及真实 NAS 大文件延迟仍未现场证明。基线完成前源变更无法恢复请求时未保存的原始字节，继续保持边界。 |
| P2 | `部分收口` | 单进程 staging 生命周期和分块取消已有回归；跨进程 staging 锁、配额预留、完整异常生命周期、真实 NAS I/O 取消和历史安全/文档项仍保留。 |
| P1 `P1-V539-EXT-1` | `BLOCKED` | 实体手机/Android/鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网注入及 P-03/P-04/P-08 真机原始数据仍缺失。 |

### 39.3 新鲜软件门禁

| 命令/证据 | 结果 |
|-----------|------|
| `go test -tags test ./internal/media -run 'TestContentHash(FileContextStopsBlockedPipeRead\|ReaderContextStopsBlockedRead\|ContextStopsWhenCancelled\|FileMatchesPathAndRestoresOffset\|DetectsMiddleContentChange)' -count=20 -timeout 180s` | `0`；定向取消、偏移恢复和中间字节变化回归 20 轮通过。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；13 个 Go 测试包全绿，`internal/api` 49.514s。 |
| `go vet -tags test ./...` | `0`。 |
| `cd web; npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 874 tests。 |
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；26/26 契约通过。 |
| `cd web; npx.cmd tsc -b`、`npm.cmd run build` | 均为 `0`；Vite 8.0.16，61 modules。 |
| `D:\Dev\npm-global\codegraph.cmd sync/status` | `0`；189 files / 3,274 nodes / 8,195 edges，pending 0，Index up to date。 |
| `npx.cmd --no-install markdownlint-cli2 AGENTS.md CLAUDE.md CHANGELOG.md docs/review-v5.39-development-report.md` | `0`；4 files / 0 issues。 |
| `git diff --check` | `0`；仅有既有 LF/CRLF 转换提示，无 whitespace error。 |

### 39.4 5554 redroid 替代证据

本轮重新运行 `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554 -BaseUrl http://192.168.192.24:8080 -HealthUrl http://127.0.0.1:8080`，仅使用 ADB 5554。当前 dist → Capacitor copy → Gradle `assembleDebug --rerun-tasks` → APK 安装/启动、WebView、topActivity、Firefox/X Browser 页面均通过，脚本退出码 `0`；`redroid_password_cleanup_ok=True`、`redroid_cleanup_ok=True`。

- APK `4,281,450` bytes，SHA-256：`27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`。
- WebView `125.0.6422.113`；`server_health_ready=True`、`adb_state_ready=True`、`app_webview_ui_ready=True`、两个浏览器页面 `page_ready=True`。
- 本轮未设置 `REDROID_TEST_PASSWORD`，输出 `browser_login_attempted=False`；不宣称账号登录通过。
- 该结果仍仅是 Android 13 redroid 容器替代证据，不替代实体 Android/鸿蒙、物理触控、HTTPS、NAS、真实账号/素材、弱网或真机性能验收。

### 39.5 阶段结论

当前可进入“独立外部验收准备”阶段：本机软件门禁、CodeGraph、4 个门禁文档的 Markdownlint 和 5554 redroid 替代链路均有新鲜证据；可取消 Reader 子项已闭合，但普通 Windows/SMB/NAS 单次同步读取取消和完整导入 I/O 性能仍是开放 P1 边界。当前状态保持 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_BASELINE_BOUNDARY_OPEN`，不是 `READY_FOR_DELIVERY`。下一阶段应优先在授权 NAS/SMB 上测量大文件 202 延迟、真实取消关停、基线完成前源变更和配额/跨进程生命周期，再推进 A-E 外部门禁。

## 40. V29 5554 redroid 登录与首次启动引导收口（2026-08-04）

本节是当前工作区最新权威增量记录。本轮按 `code-review-bugfix` 工作流执行：先以脚本契约复现失败，再做最小设备侧输入修复和引导处理，最后用清空浏览器数据的 5554 redroid 运行完整链路；未执行 Git 写操作。

### 40.1 RED、根因与最小修复

- **RED**：使用运行时 `admin/admin` 时，服务端直连 `POST /api/login` 返回 HTTP 200，但 `browser_login_ready=False`；UI 密码框仍为空。复现确认 Windows 进程参数经 `adb shell sh -c` 转发后，`input text "$(cat …)"` 被 Android `input` 解析为空，命令本身仍返回 0，导致脚本误把“未输入密码”当作登录失败。
- **修复**：新增设备端随机脚本文件，脚本在 redroid 内读取密码文件并执行 `input text`；密码文件、输入脚本均由 finally 清理，清理失败继续进入 `redroid_password_cleanup_ok=False`。新增 `Dismiss-UiPrompt`，根据 `uiautomator` 实际 bounds 处理隐私、反诈和 Firefox 首次引导；浏览器导航成功且页面就绪时保留 `address_ready` 原始值，不把引导期间暂不可见地址栏误报为页面失败。

### 40.2 当前问题分级

| 级别 | 当前状态 | 结论 |
|------|----------|------|
| P0 | `0` | 本轮未发现可确认 P0。 |
| P1 `P1-V539-IMPORT/PERF-1` | `未闭合` | 普通 Windows/SMB regular `ReadFile`、`Stat` 的关闭取消、真实 NAS 大文件延迟及基线完成前源变更边界仍未现场证明。 |
| P2 redroid 脚本登录 | `已闭合` | 密码参数转义、首次启动引导和地址栏误报均已按契约及 5554 实测收口。 |
| P1 `P1-V539-EXT-1` | `BLOCKED` | 实体 Android/鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网及 P-03/P-04/P-08 真机数据仍缺失。 |

### 40.3 新鲜软件与 5554 证据

| 命令/证据 | 结果 |
|-----------|------|
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；29/29 契约通过，覆盖设备侧密码脚本、临时文件清理、UI bounds 引导和页面就绪失败条件。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；13 个 Go 测试包全绿，`internal/api` 52.278s。 |
| `go vet -tags test ./...` | `0`。 |
| `cd web; npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 877 tests。 |
| `cd web; npx.cmd tsc -b`、`npm.cmd run build` | 均为 `0`；Vite 8.0.16，61 modules。 |
| PowerShell 7 `[System.Management.Automation.Language.Parser]::ParseFile` | `PASS`；脚本无语法错误。 |
| `pm clear com.mmbox.xbrowser.pro`、`pm clear org.mozilla.firefox` 后运行 `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554 -BaseUrl http://192.168.192.24:8080 -HealthUrl http://127.0.0.1:8080` | `0`；`server_health_ready=True`、`adb_state_ready=True`、APK 安装/启动、WebView、topActivity、Firefox/X Browser 页面和 `admin/admin` 登录均通过；`browser_login_attempted=True`、`browser_login_ready=True`、`redroid_password_cleanup_ok=True`、`redroid_cleanup_ok=True`。 |
| 当前 APK 工件 | `4,281,450` bytes；SHA-256 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`；WebView `125.0.6422.113`。 |
| 地址栏原始证据 | Firefox `address_ready=True`；X Browser `address_ready=False`、`page_ready=True`，属于首次引导/页面布局下控件不可识别，已保留原始字段且不影响导航、页面和登录结论。 |
| CodeGraph / 文档 / diff | CodeGraph `189 files / 3,274 nodes / 8,195 edges`，pending 0；4 个门禁文档 Markdownlint `0 issues`；`git diff --check` `0`。 |

### 40.4 阶段结论

- 5554 redroid 的运行时登录脚本阻断已闭合，可作为 Android 容器替代证据进入下一阶段；该证据不替代实体 Android/鸿蒙、物理触控或原生 HTTPS API 验收。
- 当前状态仍为 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_BASELINE_BOUNDARY_OPEN`，不是 `READY_FOR_DELIVERY`。下一阶段必须优先在授权 NAS/SMB 上获取大文件真实 202 延迟、取消关停、基线完成前源变更和配额/跨进程生命周期证据，再推进 A-E 外部门禁。

## 41. V30 导入 staging 配额预留与下一阶段回归（2026-08-04）

本节是当前工作区最新权威增量记录。本轮按 `code-review-bugfix` 工作流执行：先以新增契约复现配额预留缺失，再做最小实现，随后运行定向/全量软件门禁和清空浏览器数据的 5554 redroid 回归；未执行 Git 写操作。

### 41.1 RED、根因与最小修复

- **RED**：新增 `TestQuotaReservation*` 和 `TestSnapshotImportRejectsQuotaBeforeCreatingStaging` 首次编译失败，缺少 staging 预留接口与计数状态；该失败确认旧实现只有检查锁，没有把在途 staging 写入纳入配额预算。
- **修复**：`server` 新增受 `quotaCheckMu` 保护的 `quotaReservedBytes`；`reserveStagingQuota` 在配额启用时读取当前 dataDir 占用，按 `usage + reserved + request < quota` 预留源大小，超限 fail-closed，释放使用 `sync.Once` 幂等且不产生负数；`checkQuotaExceeded` 将在途预留纳入判断；`snapshotImportInputFromHandle` 在创建 `.import-*` 前预留，所有后续错误/成功路径由 `defer` 释放。
- **兼容性**：`storage_quota_gb=0` 仍直接跳过预留与检查；配额统计失败时原有 `checkQuotaExceeded` 保持 `(false, err)` 保守放行，staging 预留则失败并由后台任务保持 fail-closed。

### 41.2 当前问题分级与边界

| 级别 | 当前状态 | 结论 |
|------|----------|------|
| P0 | `0` | 独立只读复核未发现可确认 P0。 |
| P1 `P1-V539-IMPORT/PERF-1` | `未闭合` | HTTP 202 已不再同步等待完整 hash；普通 Windows/SMB regular `ReadFile`、`Stat` 的关闭取消、真实 NAS 大文件延迟及基线完成前源变更边界仍未现场证明。 |
| P2 staging 配额预留 | `已闭合（本机子项）` | 并发预留、边界、幂等释放和 staging 入口均有回归；跨进程 staging 锁、真实 NAS I/O 取消及最终代理/导出容量仍需外部验证。 |
| P1 `P1-V539-EXT-1` | `BLOCKED` | 实体 Android/鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网及 P-03/P-04/P-08 真机数据仍缺失。 |

### 41.3 新鲜软件与 5554 证据

| 命令/证据 | 结果 |
|-----------|------|
| `go test -tags test ./internal/api -run '^TestQuotaReservation' -count=20 -timeout 180s` | `0`；配额禁用、边界、并发释放和幂等释放 20 轮通过。 |
| `go test -tags test ./internal/api -run '^TestSnapshotImportRejectsQuotaBeforeCreatingStaging' -count=20 -timeout 180s` | `0`；配额不足时 staging 入口 fail-closed 20 轮通过。 |
| `go test -tags test ./internal/api -short -count=1 -timeout 240s` | `0`；`internal/api` 全部导入、快照、重链、staging 与相邻回归通过，48.689s。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；14 个带测试的 internal Go 包全绿，`internal/api` 51.057s。 |
| `go vet -tags test ./...` | `0`。 |
| `cd web; npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 877 tests。 |
| `cd web; npx.cmd tsc -b --pretty false`、`npm.cmd run build` | 均为 `0`；Vite 8.0.16，61 modules。 |
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；29/29 契约。 |
| `D:\Dev\npm-global\codegraph.cmd sync`、`status` | `Already up to date`；190 files / 3,292 nodes / 8,250 edges，索引为最新。 |
| PowerShell 7 `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554` | `0`；清空 Firefox/X Browser 数据后服务健康、ADB、APK 安装/启动、WebView、两个浏览器页面和 `admin/admin` 登录均通过；`browser_login_attempted=True`、`browser_login_ready=True`、两项清理均为 True。 |
| 当前 APK 工件 | `4,281,450` bytes；SHA-256 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`；WebView `125.0.6422.113`。 |

### 41.4 阶段结论

V30 已关闭可在本机证明的 staging 配额预留阻断，当前可继续“独立外部验收准备”。真实 NAS/SMB 取消与大文件 202 延迟、基线完成前源变更、跨进程生命周期、实体设备/HTTPS/账号/素材/弱网/真机性能仍不可由本机或 redroid 推断；状态保持 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_BASELINE_BOUNDARY_OPEN`，不是 `READY_FOR_DELIVERY`。

## 42. V31 staging 跨进程锁与 5554 登录回归（2026-08-04）

本节记录 V31 本机可闭合 P2 与一次真实 5554 回归。流程按 RED→最小实现→GREEN→旧回归执行；未执行 Git 写操作。

### 42.1 RED、根因与最小修复

- **staging RED**：新增独立进程锁串行化和取消等待测试首次编译失败，缺少 `acquireStagingProcessLock`；旧实现的启动扫描、导入/导出 staging 创建及清理没有跨进程互斥。
- **staging 修复**：新增 Windows `LockFileEx`、Unix `flock` 平台实现，锁文件为 `DataDir/.staging.lock`；启动扫描、导入/导出 staging 创建与复制、任务结束清理均持锁，context 取消不会遗留句柄，故障退出由操作系统释放锁。
- **redroid RED**：清空 5554 浏览器数据后首次运行显示用户名 `admiadmin`，服务返回“账号或密码错误”，脚本 exit 1；根因为脚本独立发送 Ctrl 与 A，WebView 未形成组合键，用户名残留。
- **redroid 修复**：`Clear-Input` 改用设备端 `input keycombination 113 29` 全选后删除，旧版不支持时仅回退到光标/退格清理；新增脚本契约回归，避免把一次失败误记为登录 PASS。

### 42.2 当前问题分级与边界

| 级别 | 当前状态 | 结论 |
|------|----------|------|
| P0 | `0` | V31 独立只读复核未发现可确认 P0。 |
| P1 `P1-V539-IMPORT/PERF-1` | `未闭合` | 普通 Windows/SMB regular `ReadFile`、`Stat` 的关闭取消、真实 NAS 大文件延迟及基线完成前源变更边界仍未现场证明。 |
| P2 staging 跨进程竞争 | `已闭合（本机）` | 独立进程串行化、取消等待、导入/导出/启动扫描/清理接入和原有 staging 回归均通过；真实 NAS I/O 取消与极端异常生命周期仍需现场验证。 |
| P2 redroid 登录脚本 | `已闭合（5554 替代证据）` | 组合键清空回归和清空浏览器数据后的 `admin/admin` 登录通过；不替代实体 Android/鸿蒙、物理触控或 HTTPS API 验收。 |
| P1 `P1-V539-EXT-1` | `BLOCKED` | 实体 Android/鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网及 P-03/P-04/P-08 真机数据仍缺失。 |

### 42.3 新鲜软件、脚本与 5554 证据

| 命令/证据 | 结果 |
|-----------|------|
| `go test -tags test ./internal/api -run '^TestStagingProcessLock' -count=1 -timeout 60s` | `0`；独立进程串行化与 context 取消等待通过。 |
| `go test -tags test ./internal/api -short -count=1 -timeout 240s` | `0`；`internal/api` 全部导入、导出、快照、重链、staging 与相邻回归通过，48.689s。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；14 个带测试的 internal Go 包全绿，`internal/api` 51.057s。 |
| `go vet -tags test ./...` | `0`。 |
| `cd web; npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 878 tests。 |
| `cd web; npx.cmd tsc -b --pretty false`、`npm.cmd run build` | 均为 `0`；Vite 8.0.16，61 modules。 |
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；30/30 契约。 |
| `D:\Dev\npm-global\codegraph.cmd sync`、`status` | `Already up to date`；194 files / 3,330 nodes / 8,298 edges，索引为最新。 |
| PowerShell 7 `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554` | 修复后 exit `0`；清空 Firefox/X Browser 数据后服务健康、ADB、APK 安装/启动、WebView、两个浏览器页面和 `admin/admin` 登录均通过；`browser_login_attempted=True`、`browser_login_ready=True`、两项清理均为 True。 |
| 当前 APK 工件 | `4,281,450` bytes；SHA-256 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`；WebView `125.0.6422.113`。 |

### 42.4 阶段结论

V31 已闭合可在本机证明的 staging 跨进程竞争，并修复了 5554 清空状态下的真实登录回归；当前继续处于“独立外部验收准备”。真实 NAS/SMB 单次取消与大文件 202 延迟、基线完成前源变更、实体设备/HTTPS/账号/素材/弱网/真机性能仍不可由本机或 redroid 推断；状态保持 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_BASELINE_BOUNDARY_OPEN`，不是 `READY_FOR_DELIVERY`。

## 43. V32 staging 锁等待有界化与当前阶段交接（2026-08-04）

本节记录独立复核提出的最后一个 staging 生命周期 P2 收口，以及基于当前源码重新构建的 5554 回归。流程按 RED→最小实现→GREEN→旧回归执行；未执行 Git 写操作。

### 43.1 P2 根因与最小修复

- `CleanupStaleStaging` 和任务结束 cleanup 原先使用 `context.Background()` 等待跨进程锁；长时间 Windows/SMB/NAS I/O 持锁时可能无限等待。
- `acquireStagingProcessLock` 现在将调用方 context 包装为最长 30 秒的有界等待；调用方取消仍优先返回，锁句柄失败路径仍关闭文件。
- 任务 cleanup 拿锁失败时记录 `staging_cleanup_lock_failed`，保留临时目录等待后续启动扫描/人工处理；不把超时误报为删除成功。

### 43.2 当前问题分级与阶段

| 级别 | 当前状态 | 结论 |
|------|----------|------|
| P0 | `0` | 当前独立只读复核未发现可确认 P0。 |
| P1 `P1-V539-IMPORT/PERF-1` | `未闭合` | 普通 Windows/SMB regular `ReadFile`、`Stat` 的关闭取消、真实 NAS 大文件延迟及基线完成前源变更边界仍未现场证明。 |
| P2 staging 锁等待 | `已闭合（本机）` | 30 秒有界等待、调用方取消、独立进程串行化、失败告警和现有 staging 回归均通过；真实 NAS I/O 取消与极端异常生命周期仍需现场验证。 |
| P1 `P1-V539-EXT-1` | `BLOCKED` | 实体 Android/鸿蒙、受信任 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网及 P-03/P-04/P-08 真机数据仍缺失。 |

### 43.3 当前新鲜门禁

| 命令/证据 | 结果 |
|-----------|------|
| `go test -tags test ./internal/api -run '^TestStagingProcessLock' -count=20 -timeout 180s` | `0`；20 轮独立进程串行化与 context 取消等待通过。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；14 个带测试的 internal Go 包全绿，耗时 70.7s，`internal/api` 54.940s。 |
| `go vet -tags test ./...` | `0`。 |
| `cd web; npx.cmd vitest run --pool=threads --maxWorkers=1` | `0`；43 files / 878 tests。 |
| `cd web; npx.cmd tsc -b --pretty false`、`npm.cmd run build` | 均为 `0`；Vite 8.0.16，61 modules。 |
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1` | `0`；30/30 契约。 |
| `D:\Dev\npm-global\codegraph.cmd sync`、`status` | `Already up to date`；194 files / 3,332 nodes / 8,297 edges，索引为最新。 |
| PowerShell 7 当前源码 `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554` | exit `0`；先清空 Firefox/X Browser 数据，再构建 web/dist、Capacitor、Gradle、安装/启动 APK、检查 WebView、Firefox/X Browser 页面及 `admin/admin` 登录；`browser_login_ready=True`、`redroid_password_cleanup_ok=True`、`redroid_cleanup_ok=True`。 |
| 当前 APK 工件 | `4,281,450` bytes；SHA-256 `27ADD238E9685076434783703FF5829CA27976D58BC1140EEA2FAFF9C39C4F06`；WebView `125.0.6422.113`。 |

### 43.4 阶段结论

V32 已收口可在本机证明的 staging 锁等待 P2，可进入“独立外部验收准备”阶段；这不是完整交付。` P1-V539-IMPORT/PERF-1 ` 的真实 Windows/SMB/NAS 取消、大文件 202 延迟和基线完成前源变更边界，以及 ` P1-V539-EXT-1 ` 的实体设备/HTTPS/账号/素材/弱网/真机性能仍保持未验证或 ` BLOCKED `。状态保持 ` INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_BASELINE_BOUNDARY_OPEN `，不是 ` READY_FOR_DELIVERY `。

## 44. V33 原生 HTTPS 恢复与 staging 取消收口（2026-08-04）

本节记录 V33 当前切片。按 docs/agent-workflow/PHASE-WORKFLOW.md 内环执行：先计划文档，再 RED→最小实现→GREEN→旧回归；未执行 Git 写操作。

### 44.1 阻断根因与修复

- P1-NATIVE-APIBASE-HTTPS-RESTORE：原生 bootstrap 直接把 localStorage/Preferences 值传给平台无关的 setApiBase，旧值或被篡改的 HTTP 地址可绕过 SettingsPanel 的 UI 校验。新增 normalizeApiBase(url, requireHttps)；原生恢复只接受 HTTPS origin，规范化尾斜杠/路径，双存储均无效时清理并设置空 base；PWA HTTP 和空值行为保持不变。
- P1-V539-IMPORT/PERF-1 的本机可修子项：导入 staging 复制与导出源复制共用 copyReaderWithContext，读取放入单个后台循环；context 或导出 cancel channel 触发时关闭实现 io.Closer 的源并返回取消错误。真实 Windows/SMB/NAS 驱动是否能被 Close 打断仍未宣称。

### 44.2 RED→GREEN 证据

- 前端 RED：原生 HTTP 双存储测试未能拒绝恢复；新增 helper 前 Go 阻塞导出 reader 测试无法编译。
- GREEN：web/src/main.test.tsx 覆盖双存储 HTTP 清理、有效 HTTPS 回写；web/src/api.test.ts 覆盖 PWA HTTP/native HTTPS 规范化；internal/api/import_input_v539_test.go 覆盖导入 context、导出 context、导出 cancel channel 在阻塞 Read 时关闭源并有界返回。

### 44.3 新鲜门禁

| 命令/证据 | 结果 |
|-----------|------|
| go test -tags test ./... -short -count=1 -timeout 300s | 重跑 0；14 个带测试 internal Go 包全绿，internal/api 50.049s。首次并行门禁曾出现一次既有 TestRelinkKeepsSharedProxyArtifact 临时目录锁清理瞬态失败，单测复跑通过后全量重跑通过。 |
| go vet -tags test ./... | 0。 |
| cd web; npx.cmd vitest run --pool=threads --maxWorkers=1 | 0；43 files / 881 tests。 |
| cd web; npx.cmd tsc -b --pretty false、npm.cmd run build | 均为 0；Vite 8.0.16，61 modules。 |
| cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1 | 0；30/30 契约。 |
| PowerShell 7 AST 解析 | redroid_ps_parse=PASS。 |
| D:\Dev\npm-global\codegraph.cmd sync、status | Already up to date；194 files / 3,341 nodes / 8,117 edges。 |
| Markdownlint（AGENTS/CLAUDE/CHANGELOG/report/V33 计划/项目覆盖层） | 0 issues；git diff --check 退出 0，仅有既有 LF→CRLF 提示。 |
| PowerShell 7 scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554 | exit 0；清空 Firefox/X Browser/原生包数据后重建安装启动，WebView 125.0.6422.113、页面、admin/admin 登录通过；browser_login_ready=True、两项清理均为 True。 |
| 当前 APK 工件 | 4,281,390 bytes；SHA-256 81ABD35705395E4FC3F5C58D4231DDC5227E8B79DE5BCACB7D287F98523C1132。 |

### 44.4 阶段结论

V33 已闭合原生持久化 HTTP 绕过和本机可证明的 staging 阻塞读取取消子项；可进入“独立外部验收准备”阶段，但不是完整交付。“P1-V539-IMPORT/PERF-1” 仍开放：普通 Windows/SMB ReadFile/Stat 取消、真实 NAS 大文件 202 延迟、基线完成前源变更和异常生命周期必须在授权 NAS/真实大文件现场测量。“P1-V539-EXT-1” 仍为 BLOCKED：可信 HTTPS 服务/证书链、实体 Android/鸿蒙、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机性能均缺少证据。当前状态保持 INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_BASELINE_BOUNDARY_OPEN，不是 READY_FOR_DELIVERY。

## 45. V34 外部目录过滤与当前 P2 重分类（2026-08-04）

本节记录 V34 当前切片。按 `docs/agent-workflow/PHASE-WORKFLOW.md` 执行 RED→最小实现→GREEN→旧回归；未执行 Git 写操作。

### 45.1 RED、根因与最小修复

- **RED**：新增 `TestConfigFiltersInvalidExternalStorageDirs` 首次运行失败；配置加载虽然对相对路径、`data_dir` 内路径、普通文件和嵌套子目录输出 warning，但 `Config.Server.ExternalStorageDirs` 仍保留这些原始项。
- **根因**：`validateExternalStorageDirs` 使用 `continue` 跳过校验项，却没有把合法项回写到配置结构；`cmd/server/main.go` 因此仍可能接收未过滤的白名单。
- **修复**：加载时先清空运行时列表，仅将结构合法的绝对目录加入归一化白名单；不存在但绝对合法的目录保留，兼容 HDD/NAS 延迟挂载。空列表仍使转移端点 fail-closed，路径白名单和用户主动转移语义未改变。

### 45.2 当前问题分级与 P2 状态

| 级别/编号 | 当前状态 | 结论 |
|---|---|---|
| P0 | `0` | 本切片未发现可确认 P0。 |
| P1 `P1-V539-IMPORT/PERF-1` | `未闭合` | 真实 Windows/SMB/NAS ReadFile/Stat 取消、大文件 HTTP 202 延迟、基线完成前源变更和异常生命周期仍需授权 NAS/真实大文件证据。 |
| P1 `P1-V539-EXT-1` | `BLOCKED` | 可信 HTTPS 服务与证书链、实体 Android/鸿蒙、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机性能仍缺失。 |
| P2 `P2-V539-SEC-4` | `已闭合（本机）` | 非法外部目录项不再进入运行时白名单；未挂载的绝对目录继续按兼容策略保留并在实际转移时失败可观测。 |
| P2 `P2-V539-DOC-1` | `superseded/closed-by-V14-wording` | 需求 V14 和 §13 已明确 O-05 废弃且仅作历史记录；正文历史章节保留证据，不代表当前功能阻断。 |
| P2 `P2-V539-SEC-3` | `接受现状/后续安全策略项` | `last_error` 继续作为已认证用户的技术详情契约；普通错误 UI 已脱敏，若未来要求隐藏路径需另定字段与验收范围，本切片不破坏 v5.16 查看详情行为。 |
| 其他历史 P2 | `按 V26–V33 逐项收口或外部延期` | 历史章节中的旧计数不作为当前计数；当前外部依赖统一归入两个 P1/外部门禁。 |

### 45.3 本切片验证

| 命令/证据 | 结果 |
|---|---|
| `go test -tags test ./internal/config -run '^TestConfigFiltersInvalidExternalStorageDirs$' -count=1 -timeout 60s`（RED） | `1`；修复前确认非法项仍留在运行时配置。 |
| `gofmt -w internal/config/config.go internal/config/config_test.go` | `0`。 |
| `go test -tags test ./internal/config -count=1 -timeout 120s`（GREEN） | `0`；配置全量测试通过。 |
| relink 临时目录清理回归（RED） | 修复前全量/API 定向回归出现 `TempDir RemoveAll`，异步导入仍持有 `.staging.lock`；确认测试辅助器未等待在途任务。 |
| `go test -tags test ./internal/api -run '^TestRelinkSameQuickHashDifferentContentForcesProxyRegen$' -count=20 -timeout 300s`（GREEN） | `0`；异步 relink 清理回归 20/20 通过。 |
| `go test -tags test ./internal/api -run '^TestRelinkProbesStableImportSnapshot$' -count=20 -timeout 300s`（GREEN） | `0`；staging 快照清理回归 20/20 通过。 |
| `go test -tags test ./... -short -count=1 -timeout 300s` | `0`；14 个带测试 internal Go 包全绿。 |
| `go vet -tags test ./...` | `0`。 |
| `cd web; npx.cmd vitest run`、`npx.cmd tsc -b`、`npm.cmd run build` | 均为 `0`；43 files / 881 tests，Vite 8.0.16、61 modules。 |
| `cd web; npx.cmd vitest run scripts/browser-smoke-v539.test.mjs` | `0`；30/30 契约。 |
| `node web/scripts/browser-smoke-v539.mjs` | `0`；3 视口 × 6 Tab = 18/18，控件失败和页面溢出均为 0，清理成功。 |
| PowerShell 7 AST 解析 | `PowerShell parse PASS`。 |
| `npx.cmd markdownlint-cli2 "*.md" "docs/**/*.md" "#.history/**" "#.trae/**" "#.workbuddy/**"` | `0`；336 个 Markdown 文件、0 issue。 |
| `D:\Dev\npm-global\codegraph.cmd sync`、`status` | `0`；194 files / 3,343 nodes / 8,595 edges，Index up to date。 |
| 5554 redroid `scripts/redroid-smoke-v539.ps1` | `0`；健康、ADB 5554、APK 构建/安装/启动、WebView 125.0.6422.113、Firefox/X Browser 页面、`admin/admin` 登录通过，密码和临时环境清理均为 True。APK 4,281,390 bytes，SHA-256 `81ABD35705395E4FC3F5C58D4231DDC5227E8B79DE5BCACB7D287F98523C1132`。 |
| 当前工作区/Git | 未执行 stage、commit、push；保留既有 WIP。 |

### 45.4 阶段结论

V34 已闭合可在本机证明的外部目录配置过滤 P2，并修复测试辅助器等待异步 relink 导入的生命周期问题；全量软件、浏览器、脚本、CodeGraph 和 5554 redroid 替代门禁均已重新验证。项目继续处于“独立外部验收准备”，不是 `READY_FOR_DELIVERY`；两个 P1 仍必须在授权 NAS/真实大文件、可信 HTTPS 和实际设备/账号/素材/性能条件下取得证据。

## 46. V35 SMB 正常导入观测与外部边界（2026-08-04）

本节记录 V35 外部验收准备切片。按 `docs/agent-workflow/PHASE-WORKFLOW.md` 执行“只读探测 → 隔离受控服务 → 结果分级 → 保留外部边界”；未执行 Git 写操作。

### 46.1 SMB 端点只读探测

- `192.168.192.24:445` 可达；`net view \\192.168.192.24` 显示共享 `smb`。
- `\\192.168.192.24\smb\test_video.mp4` 可由当前 Windows 会话读取：`2,122,580` bytes，SHA-256 `08E5A5DC54FD22623CCF6027CF09F7FF89FD6125325BB4407592034A97AEC3D7`。
- FFprobe 结果为 H.264 `1280x720`、`30/1` fps、AAC、`90.000000` 秒。
- 以上只证明当前会话对一个 SMB 端点和一个小型素材的正常读取，不证明 NAS 产品身份、独立授权凭据、真实 NAS 目录策略或大文件性能。

### 46.2 隔离正常导入脚本

新增 `scripts/smb-acceptance-v539.ps1`：

- 校验 UNC 源并采集大小、完整 SHA-256、FFprobe；密码仅从 `V539_SMB_TEST_PASSWORD` 进程环境读取，不打印、不写入命令行。
- 在临时目录生成单独配置，使用源目录作为 `media_roots`，启动临时 Go 服务，完成登录、创建项目、导入并轮询最终状态。
- finally 中停止服务、恢复 `CONFIG`、删除临时配置/数据；`-KeepArtifacts` 仅用于人工故障取证。
- 首轮发现并修复 PowerShell `Split-Path -LiteralPath` 与 `-Parent` 参数集不兼容；修复后 AST 解析通过。
- 二次运行发现 `WaitForExit(5000)` 返回值会混入标准输出，已改为 `| Out-Null`；最终输出仅保留 JSON，临时目录清理回归通过。

### 46.3 当前实测结果

| 证据 | 结果 |
|---|---|
| PowerShell AST | `PowerShell parse PASS` |
| 受控服务健康检查 | `server_health_ready=true` |
| 登录 | HTTP `200` |
| SMB 导入请求 | HTTP `202`，`import_latency_ms=51` |
| 最终源状态 | `ready`，`import_terminal=true` |
| 临时环境 | 服务、配置、数据目录自动清理；未保留密码或临时文件 |

### 46.4 证据边界与阶段结论

本切片将 `SMB_NORMAL_IMPORT_OBSERVATION` 作为新增的部分外部证据，不升级为完整 NAS/SMB 验收 PASS。`P1-V539-IMPORT/PERF-1` 仍未闭合：尚未在授权真实 NAS/大文件条件下证明阻塞 `ReadFile`/`Stat` 的取消响应、HTTP 202 排队延迟、基线完成前源变更保护、异常生命周期和性能基线。`P1-V539-EXT-1` 仍为 `BLOCKED`：可信 HTTPS、实体 Android/鸿蒙、真实账号/合规素材、弱网及 P-03/P-04/P-08 真机性能均缺少证据。当前阶段为“独立外部验收准备（增加 SMB 正常导入观测）”，不是 `READY_FOR_DELIVERY`。

## 47. V36 外部状态刷新与 5554 redroid 重验（2026-08-05）

本节只记录当前日期的新鲜替代/正常路径证据，未改变外部验收标准，也未执行 Git 写操作。

### 47.1 端点与素材状态

- `192.168.192.24:445` 仍可达；在本次隔离受控服务启动前，`8080`、`443` 无应用响应；该时序证据不用于推断 NAS/HTTPS 功能结论。`192.168.192.159:5554` 可达并返回 `device`。
- `\\192.168.192.24\smb` 仍列出 `test_video.mp4`；当前读取为 `2,122,580` bytes，SHA-256 与前次一致；SHA-256 读取耗时约 `179 ms`；FFprobe 结果保持 H.264 1280x720/30fps、AAC、90s。
- 隔离 SMB 正常导入脚本重新运行：健康检查 `true`、登录 HTTP `200`、导入 HTTP `202`、`import_latency_ms=20`、最终 `ready`，临时环境清理成功。

### 47.2 5554 redroid 当日证据

`scripts/redroid-smoke-v539.ps1` 使用当前 `web/dist` 重建并安装 APK，结果如下：

| 证据 | 结果 |
|---|---|
| APK 构建 | Vite build → Capacitor copy → Gradle `assembleDebug --rerun-tasks` 成功 |
| APK | `4,281,390` bytes；SHA-256 `81ABD35705395E4FC3F5C58D4231DDC5227E8B79DE5BCACB7D287F98523C1132` |
| 设备/运行时 | 5554 `device`；Android 13；WebView `125.0.6422.113` |
| 页面链路 | 原生包启动、Firefox/X Browser 页面可见、`admin/admin` 登录后项目页可见 |
| 清理 | `redroid_password_cleanup_ok=True`；`redroid_cleanup_ok=True` |

### 47.3 当前结论

本次刷新确认本地软件和 5554 redroid 替代链路没有回归；SMB 只证明当前 Windows 会话对一个小型素材的正常路径。`P1-V539-IMPORT/PERF-1` 仍需授权真实 NAS/大文件下的阻塞 `ReadFile`/`Stat` 取消、202 排队延迟、源变更和异常生命周期证据；`P1-V539-EXT-1` 仍为 `BLOCKED`，不能将 redroid、当前 HTTP 隔离服务或 SMB 正常导入升级为真实设备、可信 HTTPS、NAS 授权或真机性能 PASS。

## 48. V37 SMB 验收 harness 硬化（2026-08-05）

本节只处理验收脚本自身的可观测性和失败边界，不改变生产导入逻辑；按 RED→最小实现→GREEN→旧回归执行，未执行 Git 写操作。

### 48.1 RED 与最小修复

- `TimeoutSeconds` 无边界，错误参数可能导致过长或无效等待；新增 1–3600 秒 fail-fast 校验。
- 源列表轮询使用 `sources[0]`，存在响应顺序漂移风险；改为按导入响应返回的 `source_id` 精确绑定。
- finally 只终止服务 PID、静默吞掉清理错误；改为 `Process.Kill($true)` 终止子进程树，服务/临时目录清理失败告警并以非零退出。
- `V539_SMB_TEST_PASSWORD` 原样继承到受控服务；启动服务时覆盖为空值，密码只留在父脚本登录请求内存中。

### 48.2 GREEN 与回归

| 证据 | 结果 |
|---|---|
| 非法 `-TimeoutSeconds 0` | fail-fast，退出码 `1`，错误为范围校验 |
| PowerShell AST | `PowerShell parse PASS` |
| 正常 SMB 导入 | 健康检查 `true`；登录 HTTP `200`；导入 HTTP `202`；`import_latency_ms=65`；最终 `ready` |
| 临时环境 | 服务进程树与临时目录清理通过；无残留 `new-docket-cut-smb-*` 目录 |

### 48.3 当前边界

本切片关闭的是验收 harness P2，不是产品外部 P1。授权真实 NAS/大文件下的阻塞 `ReadFile`/`Stat` 取消、队列延迟、源变更、异常生命周期和性能仍需现场证据；`P1-V539-EXT-1` 仍包含可信 HTTPS、实体 Android/鸿蒙、真实账号/素材、弱网及 P-03/P-04/P-08 真机性能，当前不能标记 `READY_FOR_DELIVERY`。

## 49. V39 下一阶段外部现场刷新（2026-08-05）

本节按 Agent workflow 的“只读探测 → 最小硬化 → GREEN → 独立复核 → 外部边界分级”推进；未执行 Git 写操作。

### 49.1 SMB harness 剩余边界收口

- 临时目录创建、loopback 端口预留、运行时 YAML 写入均纳入主 `try/finally`，准备阶段失败也会进入清理路径。
- 构建前清空 `V539_SMB_TEST_PASSWORD`，finally 恢复调用方环境；受控服务仍显式覆盖为空值。
- 导入响应缺失、非整数词法或非正 `source_id` 立即失败；状态列表中的候选 ID 也先通过整数词法校验再比较，避免 PowerShell 数值转换舍入；轮询每次按剩余毫秒向下取整，单次 HTTP 超时上限为 15 秒，剩余不足 1 秒时不再发起新请求，避免脚本自身的固定睡眠越过 deadline。

### 49.2 当前 GREEN 证据

| 证据 | 结果 |
|---|---|
| PowerShell AST | `PASS` |
| `-TimeoutSeconds 0` | fail-fast，退出码 `1` |
| SMB 源 | `2,122,580` bytes；SHA-256 `08E5A5DC54FD22623CCF6027CF09F7FF89FD6125325BB4407592034A97AEC3D7`；H.264 1280x720/30fps、AAC、90s |
| 隔离正常导入 | HTTP `202`；最终 `ready`；最新 `import_latency_ms=26`（此前 19ms）；临时环境清理成功 |
| 共享文件范围 | 只读扫描共 4 个文件，最大 `3,822,592` bytes；没有授权的大文件/长阻塞素材 |

### 49.3 5554 原生壳现场检查

- `192.168.192.159:5554` 当前为 ADB `device`；直接冷启动 `com.newdocketcut.app/.MainActivity` 后，UI hierarchy 显示 `android.webkit.WebView`、标题“手机视频编辑器”和“项目/新建”页面，前台为 `MainActivity`。
- 该检查只证明原生包冷启动和首屏渲染。原生设置面板对 API 地址强制 HTTPS，而当前现场 `192.168.192.24:8080`、`:443` 和 `100.126.76.54:8080`、`:443` 均无应用响应，因此未进行原生登录/导入/剪辑/导出完整业务验收。
- 5554 redroid 仍是替代环境；不升级为实体 Android/鸿蒙、物理触控、可信 HTTPS 或真机性能 PASS。

### 49.4 阶段结论

V39 清除了验收 harness 剩余的准备阶段清理、环境隔离、ID 校验和轮询时限风险；软件/浏览器/5554 替代门禁继续保持绿色。`P1-V539-IMPORT/PERF-1` 仍需授权真实 NAS/大文件下的阻塞 `ReadFile`/`Stat` 取消、队列延迟、基线完成前源变更、异常生命周期和性能原始数据；`P1-V539-EXT-1` 仍需可信 HTTPS、实体设备、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机数据。当前阶段为“独立外部验收准备（V39 现场刷新）”，不是 `READY_FOR_DELIVERY`。

## 50. V40 受控 HTTPS redroid 原生业务链（2026-08-05）

本节按 Agent workflow 的“RED → 最小实现 → GREEN → 独立复核 → 外部边界分级”推进；未执行 Git 写操作。

### 50.1 RED 与最小修复

- RED 回归确认：原生壳未配置 `apiBase` 时会调用 `listProjects()`，把 Capacitor 本地资源路径误当作后端并显示空项目页。
- 最小实现：新增 `isApiBaseConfigured()`；原生平台且地址为空时，`App` 跳过会话探测并直接进入登录/设置页；PWA 未配置地址时保持同源行为。
- 登录提交增加相同的原生地址守卫，未配置时只显示配置提示，不发起本地相对 `/api/login`。
- 测试：新增 App 原生空地址回归和 API base 状态断言；目标回归通过后运行全量前端测试。
- 追加登录提交守卫回归：原生空地址点击登录不调用 `login()`，定向 LoginPage 6/6 通过。

### 50.2 5554 受控 HTTPS GREEN 证据

| 证据 | 结果 |
|---|---|
| 脚本与构建 | PowerShell AST `PASS`；当前源码 APK 构建、Capacitor copy、Gradle debug 安装成功 |
| APK | `com.newdocketcut.app`；SHA-256 `188F323B784357E0238BD9CACDBA7F4D97CB5DB6B4D44604E88DD06D927EDACD` |
| 受控链路 | 5554 redroid 首屏显示登录/设置；配置 `https://127.0.0.1` 后登录、创建 `v539native`、打开编辑器通过 |
| fail-closed 断言 | `native_login_error_visible=False`；包名正确；项目/编辑器页面断言通过 |
| HTTPS 请求证据 | `native_https_request_count=14`（已排除 host `/health`） |
| 清理 | 临时 HTTPS 目录清理为 True；远端证书与 reverse 仅作为本次替代 harness 会话资源 |

脚本使用本机隔离 HTTP 后端、自签 localhost/IP 证书、用户 CA、CORS 和 `adb reverse tcp:443`，证据等级固定为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不是可信生产 HTTPS。

### 50.3 软件回归与独立复核

- 前端 43 files / 884 tests 全绿；`tsc -b`、Vite production build 全绿。
- Go `go test -tags test ./... -short -count=1 -timeout 300s` 与 `go vet -tags test ./...` 全绿。
- Markdownlint 341 文件 0 issue；CodeGraph sync/status `194 files / 3,348 nodes / 8,288 edges`，index up to date；`git diff --check` exit 0。
- 独立复核：P0=0、P1=0。复核提出的 harness 清理可观测性和旧 APK 旁路两个 P2 已在 V41 收口；L-11 设计文档的 HTTP 漂移也已同步修订。外部门禁仍按本报告 50.4 单独计算，不因受控替代证据升级为交付 PASS。

### 50.4 阶段结论与下一步

V40 已完成受控 redroid 原生业务链验证，可进入外环 5 的实体设备、可信 HTTPS、授权 NAS/大文件取消与性能验收准备。`P1-V539-EXT-1` 和 `P1-V539-IMPORT/PERF-1` 仍未闭合：真实证书链、实体 Android/鸿蒙与物理触控、真实账号/合规素材、NAS 阻塞 `ReadFile`/`Stat` 取消、HTTP 202 队列/大文件性能、弱网及 P-03/P-04/P-08 真机原始数据仍需外部证据；当前不是 `READY_FOR_DELIVERY`。

## 51. V41 harness 清理可观测性与 HTTPS 文档收口（2026-08-05）

本节按 Agent workflow 的“RED → 最小实现 → GREEN → 独立复核 → 外部边界分级”推进；本轮未修改生产业务代码，未执行 Git 写操作。

### 51.1 RED 与最小修复

- `redroid-native-https-v539.ps1` 原先允许 `-SkipBuild`，存在复用旧 APK 而未验证当前源码的旁路；移除该参数，验收入口现在每次都从当前源码执行 Web 构建、Capacitor copy 和 Gradle debug 构建。
- finally 原先对设备清理、ADB reverse、远端证书、服务进程和临时目录的异常缺少逐项结果；新增 `cleanupStatus` 与 `cleanupErrors`，每项清理都校验退出码/进程状态，主流程成功但清理失败时脚本返回非零。
- `docs/l-11-native-app-design.md` 原有 HTTP 局域网和 `allowMixedContent` 仍可能被误读为当前方案；新增顶部修订历史，并将这些内容明确标为历史废弃，当前原生 WebView 与后端地址保持 HTTPS-only。

### 51.2 GREEN 当前证据

| 证据 | 结果 |
|---|---|
| PowerShell AST | `PASS`；脚本不再包含 `-SkipBuild` |
| 当前 APK | 使用现有 Java 21/Android SDK 前置，强制从当前源码重建；SHA-256 `188F323B784357E0238BD9CACDBA7F4D97CB5DB6B4D44604E88DD06D927EDACD` |
| 5554 原生链 | `com.newdocketcut.app` 首屏、HTTPS 配置、登录、创建 `v539native`、打开编辑器均通过 |
| HTTPS 请求 | `native_https_request_count=14`，已排除 host `/health` |
| 清理状态 | `cleanup_ok=True`；app 停止、app 清理、reverse、远端证书、后端进程、代理进程、临时目录均为 `True` |
| 主流程 | exit `0`；`temporary_https_cleanup=True` |

上述证据仍属于 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`：使用隔离 HTTP 后端、自签证书、用户 CA 和 `adb reverse tcp:443`，不等同于可信生产证书链或实体设备验收。

### 51.3 回归与阶段结论

- 已有当前软件回归保持通过：前端 43 files / 884 tests、`tsc -b`、Vite build、Go 全量测试、`go vet`、Markdownlint、CodeGraph 与 `git diff --check` 均为通过状态；本轮仅改验收脚本和文档，未引入生产代码回归。
- 独立审核当前新增 P0=0、P1=0；V40 审核提出的 harness 清理可观测性、旧 APK 旁路和 L-11 HTTP 文档漂移均已关闭。
- 当前阶段正式推进到外环 5：实体 Android/鸿蒙与物理触控、可信 HTTPS/证书链、授权 NAS 的阻塞 `ReadFile`/`Stat` 取消、HTTP 202 队列与大文件性能、真实账号/合规素材、弱网及 P-03/P-04/P-08 真机原始数据仍未取得，因此项目仍不是 `READY_FOR_DELIVERY`。

## 52. V42 取证保留分支状态语义与外环 5 索引收口（2026-08-05）

本节按独立审核反馈做最小修复；未修改生产业务代码，未执行 Git 写操作。

- RED：`-KeepArtifacts` 有意保留临时目录时仍输出 `cleanup_temp_root=True`，逐项状态与实际行为不一致。
- 最小修复：保留目录分支明确设置 `cleanup_temp_root=False`，但在 `cleanup_ok` 计算中排除该有意保留项；正常路径仍要求所有清理项为 True。
- GREEN：PowerShell AST 继续通过；最新正常 5554 运行保持 APK `188F323B...EDACD`、14 条 HTTPS 请求、`cleanup_ok=True`、各清理项 True、exit 0。`-KeepArtifacts` 仅用于故障取证，不作为交付通过条件。
- 索引同步：overlay 当前阶段更新为“V41 收口完成，进入外环 5 准备”，dispatch 追加 V4，AGENTS/CLAUDE 更新至 V175；L-11 设计更新至 V4；341 份 Markdownlint 仍为 0 issue，CodeGraph 仍为 194 files / 3,348 nodes / 8,288 edges。
- 阶段结论不变：外环 5 的可信 HTTPS/证书链、实体设备/物理触控、真实账号与素材、授权 NAS 阻塞取消、大文件/队列性能、弱网及 P-03/P-04/P-08 真机数据仍缺失，项目不是 `READY_FOR_DELIVERY`。

## 53. V43 5554 项目创建输入竞态收口（2026-08-05）

本节按系统调试流程“复现 → 定位 → 最小修复 → 回归”推进；未修改生产业务代码，未执行 Git 写操作。

### 53.1 失败证据与根因

- 一次当前脚本复跑中，后端健康、登录和清理均成功，但 `native_project_input_value=False`，随后项目名提交未生效，脚本在项目创建断言处退出 `1`。
- 失败定位在 redroid WebView 输入焦点/IME 时序，不是 API、数据库或项目创建后端错误；该运行的 `native_https_request_count` 仅为 `7`，未产生项目创建后的完整请求链。

### 53.2 最小修复与当前 GREEN

- 项目名输入改为最多 4 次有界重试：点击输入框、等待焦点、移动到末尾并清空、输入 `v539native`、等待后通过 UI dump 确认；未确认时立即以明确输入错误退出。
- 当前源码重建后重新运行 5554：`native_project_input_value=True`、`native_project_created=True`、`native_editor_page_visible=True`、`native_https_request_count=14`、`cleanup_ok=True`，app/reverse/远端证书/后端/代理/临时目录 7 项清理均为 True，exit `0`。
- PowerShell AST、Markdownlint 341 文件、CodeGraph 194 files / 3,348 nodes / 8,288 edges 保持通过；独立审核新增 P0/P1/内部阻断项均为 `0`。

### 53.3 阶段结论

V43 已关闭当前 5554 受控 harness 的项目创建输入竞态，可进入外环 5；仍不能将 redroid 替代证据升级为实体设备/物理触控、可信 HTTPS/证书链、真实账号/素材、授权 NAS 阻塞取消、大文件/HTTP 202 队列性能、弱网或 P-03/P-04/P-08 真机性能 PASS，项目仍不是 `READY_FOR_DELIVERY`。

## 54. V44 5554 受控媒体导入—导出闭环（2026-08-05）

本节按 Agent workflow 的“RED → 最小实现 → GREEN → 独立复核 → 外部边界分级”推进；未修改生产业务代码，未执行 Git 写操作。

### 54.1 RED 与最小实现

- RED 契约验证要求脚本输出受控媒体生成、导入 `ready`、片段追加、导出 `done`、导出字节数和 ffprobe 时长；V43 脚本缺少这些标记，契约以退出码 `1` 失败。
- 最小实现仅修改 `scripts/redroid-native-https-v539.ps1`：在随机临时目录用 ffmpeg 生成 2 秒 320×180 MP4；登录同一自签 HTTPS 代理，按项目名查询当前 UI 创建的项目，调用现有导入/素材状态/片段/导出 API；source 和 export 轮询分别限制 60 秒/90 秒，异常终态立即 fail-fast；导出文件再以字节数和 ffprobe 时长校验。
- 同步修复一次复跑暴露的项目创建点击竞态：创建按钮每轮从 UI dump 读取 bounds，最多 4 轮点击/Enter 重试；该修复仍只属于验收 harness，不改变产品 UI 行为。

### 54.2 5554 当前源码 GREEN 证据

| 证据 | 结果 |
|---|---|
| RED 契约 | 旧脚本缺标记时退出 `1`；实现后 `native_media_contract=PASS` |
| 当前 APK | 每次强制重建并安装；SHA-256 `188F323B784357E0238BD9CACDBA7F4D97CB5DB6B4D44604E88DD06D927EDACD` |
| 受控素材 | `controlled_media_generated=True`；`controlled_media_bytes=199236` |
| 原生 UI | `native_login_project_ready=True`、`native_project_input_value=True`、`native_project_created=True`、`native_editor_page_visible=True`；包名 `com.newdocketcut.app` |
| 导入 | `native_host_import_http=202`；source `1`；`native_host_import_status=ready`；时长 `2` 秒 |
| 片段 | `native_host_append_clip_count=1` |
| 导出 | precheck `True`；HTTP `202`；export `1`；`native_host_export_status=done` |
| 导出文件 | `controlled_export_bytes=241483`；`controlled_export_probe_duration_sec=2` |
| HTTPS/清理 | 原生 API 请求 `14`；`cleanup_ok=True`；app 停止/清理、reverse、远端证书、后端、代理、临时目录 7 项均为 `True`；exit `0` |

媒体导入/导出使用宿主 PowerShell 通过同一受控 HTTPS 会话调用 API，证据标签固定为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`；这不是原生相册/物理触控导入证据。正常运行后临时 `v539-native-https-*` 目录数量为 `0`。

### 54.3 回归与阶段结论

- PowerShell AST、媒体契约和 CodeGraph sync/status 通过；CodeGraph 当前 `194 files / 3,348 nodes / 8,288 edges`，index up to date。
- 既有前端 43 files/884 tests、`tsc -b`、Vite build、Go 全量测试和 `go vet` 的最新通过证据仍有效；本切片未改生产 Go/React 代码。
- V44 将 5554 受控替代证据推进到媒体闭环，但不能关闭 `P1-V539-IMPORT/PERF-1` 的真实 NAS 阻塞 `ReadFile`/`Stat` 取消、HTTP 202 大文件队列/性能、基线前源变更和异常生命周期；也不能关闭 `P1-V539-EXT-1` 的可信 HTTPS/证书链、实体 Android/鸿蒙/物理触控、真实账号/合规素材、弱网及 P-03/P-04/P-08 真机性能。当前阶段仍不是 `READY_FOR_DELIVERY`。

## 55. V45 对抗性复核 P2 收口（2026-08-05）

- 独立审核初次指出的文档索引漂移已修正：报告同步表改为 L-11 V5，V44 dispatch 范围明确包含 `scripts/redroid-native-media-v539.contract.ps1`。
- harness 身份绑定已收紧：`v539native` 项目必须唯一；追加返回的片段必须存在匹配 `source_id`；导出轮询每次必须返回启动时的 `export_id`，否则立即失败。
- 远端证书清理边界已收紧：`adb push` 成功即设置 `$certAdded=True`，后续 chmod 失败也会进入 finally 删除远端文件。
- 重新从当前源码运行 5554 后，媒体生成 199236 bytes、source `ready`、片段 1、导出 241483 bytes/ffprobe 2 秒、`cleanup_ok=True`、7 项清理 True、临时目录 0，exit `0`；独立复核结论 P0/P1/阻断项均为 `0`。
- ffmpeg/ffprobe 单进程无独立墙钟和单请求超时仍为非阻断 P2 健壮性增强，不影响当前阶段进入外环 5，也不构成完整交付证据。

## 56. V46 5554 原生素材 UI 可见性增量（2026-08-05）

本节按 Agent workflow 的“RED → 最小实现 → GREEN → 独立复核 → 外部边界分级”推进；未修改生产 Go/React 业务代码，未执行 Git 写操作。

### 56.1 RED 与最小修复

- RED：媒体契约新增 `native_media_ui_visible=` 要求后，旧 harness 按预期退出 `1`；首次实现按 `text="素材"` 精确匹配失败，当前 UI dump 显示实际标签为 `text="&#128193;素材"`，首个错误为 `native media tab was not found`。
- 最小修复：source 达到 `ready` 后重新 dump 当前 WebView hierarchy，按 `text="[任意前缀]素材"` 与动态 bounds 定位 Tab，点击后最多 20 轮条件等待；只有 UI dump 出现本次临时源名 `v539-controlled.mp4` 才输出 `native_media_ui_visible=True`，否则 fail-fast。

### 56.2 5554 当前源码 GREEN 证据

| 证据 | 结果 |
|---|---|
| PowerShell AST/契约 | `PowerShell AST PASS`；`native_media_contract=PASS` |
| 当前 APK | 每次从当前源码重建并安装；SHA-256 `188F323B784357E0238BD9CACDBA7F4D97CB5DB6B4D44604E88DD06D927EDACD` |
| 原生链 | 登录、唯一项目 `v539native`、项目创建输入、编辑器均通过；包名 `com.newdocketcut.app` |
| 媒体状态 | HTTP `202`；source `1` 最终 `ready`；`native_media_ui_visible=True`；UI 显示 `v539-controlled.mp4` |
| 片段/导出 | 片段数 `1`；导出 HTTP `202`、export `1` 最终 `done`；`241483` bytes；ffprobe `2` 秒 |
| 清理 | `cleanup_ok=True`；app 停止/清理、reverse、远端证书、后端、代理、临时目录 7 项全为 True；exit `0` |

### 56.3 复核与边界

- 首次固定文本匹配失败已保留为 RED 证据；修复后重新运行完整 harness，未放宽源名、终态或清理断言。
- 独立审核已基于本节当前脚本与上述新鲜输出确认：P0/P1/阻断项均为 `0`；UI 层未绑定内部 `source_id`，列为低风险 P2，不影响进入外环 5。
- 软件回归：`go test -tags test ./... -short -count=1 -timeout 300s` exit `0`；`go vet -tags test ./...` exit `0`；前端 `vitest` 43 files/884 tests exit `0`；`tsc -b --pretty false` exit `0`；Markdownlint 342 files/0 issue；CodeGraph `194 files / 3,348 nodes / 8,288 edges` up to date。
- 该 UI 证据证明受控 redroid WebView 能看到宿主 API 导入的临时源，不证明原生相册选择、物理触控、实体 Android/鸿蒙、真实账号/合规素材、可信生产 HTTPS、授权 NAS 阻塞取消、HTTP 202 大文件性能、弱网或 P-03/P-04/P-08 真机性能。`P1-V539-IMPORT/PERF-1` 与 `P1-V539-EXT-1` 仍按 BLOCKED/未闭合处理，项目不是 `READY_FOR_DELIVERY`。

## 57. V47 原生相册选择—上传链路与安全门禁（2026-08-05）

本节按 Agent workflow 的“RED → 最小实现 → GREEN → 独立复核 → 外部边界分级”推进；未修改 Go/React 生产业务逻辑，未执行 Git 写操作。

### 57.1 RED 与最小修复

- RED：Capacitor 构建产物的 `capacitor.plugins.json` 为空，系统 Photo Picker 未注册 CameraPlugin；修复根因为依赖只存在 `web/`，根工程 CLI 无法发现插件。
- RED：首轮相册选择只点第一张视频卡片，且后端候选仅按文件名形状绑定，存在旧媒体误报风险；现在对 ready 源文件与本轮生成的 880Hz gallery 夹具做完整 SHA-256 比对，误选会 fail-fast。
- RED：固定 `18080/8443` 端口在上次超时残留进程后造成登录误判；最小修复改为每次分配两个临时本机端口，并把端口写入服务配置、Python 代理、ADB reverse 和 API base。
- 安全门禁：Android 主 Manifest/network config 关闭明文流量，debug overlay 仅为 5554 受控自签证书保留 user CA；入口增加 `ro.hardware`、`ro.build.fingerprint`、`ro.build.flavor` 三项 redroid 身份断言，身份不匹配时拒绝 `pm clear`/远端清理。

### 57.2 5554 当前源码 GREEN 证据

| 证据 | 结果 |
|---|---|
| 契约/脚本 | `native_media_contract=PASS`；PowerShell AST `PASS`；`redroid_identity_verified=True`；动态端口 `2574/2575` |
| 当前 APK | 每次从当前源码 `cap sync android` + Gradle debug 重建；SHA-256 `17FADB2BFCC370D3FF103BA0423E0810028365F97A3DC3905FACDD90FC39CB33` |
| 原生相册 | `native_gallery_picker_visible=True`、`native_gallery_selected=True`、上传 HTTP `202` |
| 相册源身份 | `native_gallery_source_status=ready`；`native_gallery_source_hash_match=True`；本轮 gallery 夹具 `198954` bytes |
| 主机导入 | `native_host_import_status=ready`；源时长 `2` 秒 |
| 原生素材 UI | `native_media_ui_visible=True`；显示 `v539-controlled.mp4`；top activity 回到 `MainActivity` |
| 片段/导出 | 片段数 `1`；导出 HTTP `202`、状态 `done`；`controlled_export_bytes=241483`；ffprobe `2` 秒 |
| 清理 | `cleanup_ok=True`；app stop/clear、gallery file、reverse、远端证书、后端、代理、临时目录 8 项全为 True；exit `0` |

### 57.3 独立复核与阶段边界

- 独立复核确认相册源哈希绑定、动态端口、redroid 身份门禁和构建产物 cleartext=false 均有当前证据；当前切片内部无新增 P0/P1，但 Photo Picker 首卡顺序、MIME/超时/错误提示、Android ignored 工程可复现性仍列 P2 或工程边界。
- 当前阶段进入“外环 5 准备/下一切片计划”，不是阶段完成或 `READY_FOR_DELIVERY`。可信生产 HTTPS/证书链、实体 Android/鸿蒙与物理触控、授权 NAS 阻塞 `ReadFile`/`Stat` 取消、HTTP 202 大文件队列与性能、真实账号/合规素材、弱网及 P-03/P-04/P-08 真机原始数据仍为 BLOCKED。
- `android/` 整目录仍被 `.gitignore` 忽略；本次 APK/安全 overlay 只证明当前工作区可重建，干净 checkout 的 `cap add/sync` 与 release CA 配置需下一切片补齐模板/静态门禁后再评估工程交付。

## 58. V49 原生相册错误边界、路径兼容与 Android bootstrap（2026-08-05）

本节按 Agent workflow 的“RED → 最小实现 → GREEN → 独立复核 → 外部边界分级”推进；未执行 Git 写操作。

### 58.1 RED 与最小修复

- RED：`pickVideoFromGallery` 将权限、fetch 失败和异常响应统一静默为 `null`，任意远程 `http` webPath 可继续 fetch，未设置超时或响应大小上限；`SourceBrowser` 对 `application/octet-stream` 直接被视频类型校验拒绝；`SourceLibrary` 仅按 `/` 分隔符取名；harness 依赖当前 shell cwd，且会覆盖并在 finally 删除已有 `tcp:443` reverse。
- 最小修复：`native.ts` 保留用户取消静默语义（含 Capacitor `OS-PLUG-CAMR-0020` 取消码），仅对受信协议读取；loopback HTTP 兼容旧壳，远程 HTTP fail-closed；增加 30 秒 AbortController、Content-Length/Blob 双重 500MB 客户端上限和 `onError` 中文提示。`SourceBrowser` 将未知 MIME 归一化为 `video/mp4`；`SourceLibrary` 同时支持 `/` 与 `\`。harness 使用 `$PSScriptRoot` 定位仓库，发现已有 `tcp:443` reverse 时拒绝覆盖；新增 `bootstrap-android-v539.ps1` 与 main/debug 安全模板，clean checkout 可先 `cap add android` 再写入明确的 cleartext=false 配置，且会归一化既有 Manifest 属性避免重复或 true 残留。

### 58.2 RED/GREEN 与当前证据

| 证据 | 结果 |
|---|---|
| 原生 helper RED/GREEN | 新增远程 HTTP、超时、大小上限、Capacitor 取消码和错误回调回归；相关原生/SourceBrowser/SourceLibrary 86/86 通过 |
| 软件回归 | `go test -tags test ./... -short -count=1 -timeout 300s` exit `0`；`go vet -tags test ./...` exit `0`；前端 43 files/892 tests、`tsc -b`、Vite build 全部通过 |
| Android bootstrap | `android_bootstrap_security=PASS`、`android_bootstrap_sync=PASS`；主/release 仅 system CA，debug 可额外信任 user CA，Manifest 明确 `usesCleartextTraffic=false` |
| 5554 harness | 当前源码重建运行 exit `0`；APK SHA-256 `1A9C1DC6030D4669DD60E7A3FDCF0B3D01E0030D3A5F868AACF73CDC406DE944`；动态端口 `53648/53649`；`redroid_identity_verified=True`；Photo Picker 选择、gallery SHA-256、源 `ready`、素材 UI、导出 `done` 均通过；`cleanup_ok=True` 且 8 项清理全 True |
| 静态门禁 | PowerShell AST `PASS`；native media contract `PASS`；Markdownlint 342 files/0 issues；CodeGraph 196 files/3,358 nodes/8,301 edges，index up to date |

客户端 500MB 是 Blob/File 内存安全上限，服务端既有单文件 2GB 上限仍保留；该双层契约与 v5.31 现行错误提示一致，不把客户端内存上传冒充 2GB 大文件验收。真实 NAS 大文件、HTTP 202 队列/取消与性能仍需外环证据。

### 58.3 独立复核与阶段边界

- 当前切片新增 P0/P1 为 `0`；未提供 `Content-Length` 时仍会先读取 Blob 再做 500MB 检查，保留为移动端内存峰值 P2；相册首卡顺序、动态端口极小竞态、真实 HTTPS 证书链、实体设备/物理触控、授权 NAS/账号/素材、弱网和 P-03/P-04/P-08 真机原始数据仍不由 redroid 替代证据关闭。
- `bootstrap-android-v539.ps1` 解决 clean checkout 缺少 Android 生成目录的工程入口与安全模板问题，但 release Tailscale CA 仍需用户提供真实证书；该路径可进入外环 5 准备，不是 `READY_FOR_DELIVERY`。

## 59. V50 5554 redroid 原生登录密码注入收口（2026-08-05）

本节按 Agent workflow 的“RED → 最小修复 → GREEN → 独立复核 → 外部边界分级”推进；未执行 Git 写操作。

### 59.1 RED 与最小修复

- RED：5554 redroid 原生登录页面的用户名可由宿主侧 `adb shell input text` 注入，但 password input 会吞掉宿主侧 `input text`/keyevent 字节；UI 仍停留在登录页，受控代理记录 `POST /api/login -> 401`，密码长度为 `0`。此前固定坐标也无法作为可靠恢复手段。
- 最小修复：harness 在折叠设置后通过 UI hierarchy 动态读取输入框 bounds；用户名输入后收起键盘并重新测量密码框；密码写入设备端随机临时文件，由设备侧脚本读取后执行 `input text`，使用 password Enter 提交；finally 逐项删除设备端密码文件和脚本，避免密码进入宿主进程参数；追加契约静态断言防回归。

### 59.2 RED/GREEN 与当前证据

| 证据 | 结果 |
|---|---|
| RED | 受控代理 `POST /api/login -> 401`，`login_body username_len=5 password_len=0`；脚本按预期非零退出 |
| harness 静态 | PowerShell AST `PASS`；native media contract `PASS`（含设备侧密码注入与清理契约） |
| V50 后软件回归 | Go 全量 `PASS`；`go vet` `PASS`；前端 43 files/892 tests `PASS`；`tsc -b` 与 Vite production build `PASS` |
| 当前源码 APK | SHA-256 `1A9C1DC6030D4669DD60E7A3FDCF0B3D01E0030D3A5F868AACF73CDC406DE944`；5554 redroid 身份 `redroid / redroid_x86_64-userdebug` |
| 原生登录与项目 | `native_password_input_via_device=True`；`native_login_project_ready=True`；受控 API 登录 `200`；唯一随机项目创建并进入编辑器 |
| 原生相册—媒体—导出 | Photo Picker 选择、gallery 上传 `202`、gallery source `ready` 且 SHA-256 匹配；主机导入 `202`→`ready`；`native_media_ui_visible=True`；导出 `202`→`done`，文件 `241483` bytes，ffprobe 时长 `2` 秒 |
| 运行资源清理 | 动态后端/代理端口 `5049/5050`；app、设备端密码文件、设备端脚本、gallery 文件、reverse、远端证书、后端、代理、临时目录共 10 项均 `True`；`cleanup_ok=True` |

### 59.3 独立复核与阶段边界

- V50 只修复验收 harness 的内部时序/输入阻断，不修改生产登录逻辑；独立 Agent 复核确认新增 P0/P1 为 `0`。动态登录正则依赖 Android UI XML 属性顺序，登记为非阻断 P2，后续可改为属性无序解析。
- 当前可进入外环 5：真实可信 HTTPS/CA 与 release 签名、实体 Android/iOS/Harmony 设备及物理触控、授权 NAS/真实账号/合规素材、弱网和 P-03/P-04/P-08 真机性能仍是 BLOCKED；受控 redroid 不升级为 `READY_FOR_DELIVERY`。

## 60. V51 5554 项目提交、媒体恢复与受控性能证据收口（2026-08-05）

本节按 Agent workflow 的“RED → 最小实现 → GREEN → 独立复核 → 外部边界分级”推进；未修改 Go/React 生产业务逻辑，未执行 Git 写操作。

### 60.1 RED 与最小修复

- RED：项目按钮点击后 UI hierarchy 尚未刷新，旧逻辑再发送 Enter，代理记录两次 `POST /api/projects -> 201`，随后按项目名唯一性断言失败；修复改为以代理记录为提交事实，禁止重复 Enter，并统计本轮所有 HTTP 状态的请求 delta，要求严格为 `1`。
- RED：P-03 首轮采样到 1.97 秒时 FFmpeg 返回 500；最小修复将 100 个采样点限制在 `duration_sec*0.75` 安全窗口，保留失败边界，不把末尾 EOF 误报为性能结果。
- 对抗性复核后补齐：帧响应必须是 `image/*` 且 body 非空；临时证书同 hash 路径已存在时 fail-closed；gallery/证书 push 前登记远端路径，覆盖 partial push 清理；UI hierarchy 中 `EditText` 的 `text` 统一输出 `[REDACTED]`；项目列表在 POST 成功但 WebView 未刷新时只重载应用，不再次点击创建；相册插件卡在 `IONCAMRLoadingActivity` 时仅发送 Back 关闭插件并重新观察。

### 60.2 RED/GREEN 与当前证据

| 证据 | 结果 |
|---|---|
| 契约/静态 | `native_media_contract=PASS`；PowerShell AST `PASS`（8,863 tokens）；`git diff --check` exit `0` |
| 当前 APK/设备 | 每次从当前源码重建；APK SHA-256 `1A9C1DC6030D4669DD60E7A3FDCF0B3D01E0030D3A5F868AACF73CDC406DE944`；`redroid / redroid_x86_64-userdebug`；动态端口 `49473/49474` |
| 登录/项目 | 设备侧密码注入成功；受控登录 `200`；`native_project_create_request_count=1`；`native_project_ui_recovery=False`；项目 UI 与编辑器可见 |
| 相册/导入/素材 UI | Photo Picker 可见并选中；上传 `202`；gallery source `ready` 且 SHA-256 匹配；主机导入 `202`→`ready`；`native_media_ui_visible=True`；`native_media_tab_recovery=False` |
| P-03 受控替代观测 | fixture `2` 秒；`redroid_p03_frame_count=100`；p50 `130ms` / p95 `166ms` / p99 `173ms`；只代表 redroid + 本机受控后端，分位数采用脚本 nearest-rank，不与旧线性插值基线直接合并 |
| P-08 受控替代观测 | `redroid_p08_fixture_duration_sec=2`；导出 `202`→`done`；`redroid_p08_export_elapsed_ms=748`；输出 480p、2 秒 fixture，不满足真实 1080p/1 分钟门禁 |
| 清理/独立复核 | `cleanup_ok=True`，app/密码文件/密码脚本/gallery/reverse/证书/后端/代理/临时目录 10 项全 True；独立 Agent 复核 AST/契约/CodeGraph，新增 P0/P1 为 `0` |

### 60.3 阶段判断与剩余边界

- 内部 P0/P1 已清零，当前可进入“外环 5 准备”；`CONTROLLED_HTTPS_REDROID_SUBSTITUTE` 证据不等于完整交付或 `READY_FOR_DELIVERY`。
- `P1-V539-IMPORT/PERF-1` 仍 BLOCKED：真实 Windows/SMB/NAS 阻塞 `ReadFile`/`Stat` 取消、大文件 HTTP 202 排队/延迟、基线完成前源变更、异常生命周期和真实素材性能尚未取得原始证据。
- `P1-V539-EXT-1` 及 A–E 仍 BLOCKED：实体 Android/iOS/Harmony 与物理触控、可信 HTTPS/CA 与 release 签名、授权 NAS/弱网、真实账号/合规素材、P-03/P-04/P-08 真机数据。
- 非阻断 P2 保留：P-03 safety-window 未覆盖 EOF、nearest-rank 与旧基线口径不同、极短素材时间量化、UI XML 属性顺序依赖、清理后远端存在性复验和 ffmpeg/ffprobe 独立墙钟超时。

## 61. V52 5554 PWA/浏览器替代冒烟刷新（2026-08-05）

本节按 Agent workflow 的“当前风险复现 → 最小验证动作 → GREEN → 外部边界分级”推进；未修改生产业务代码，未执行 Git 写操作。

### 61.1 验证目标与动作

- 当前 V51 已重建 APK，但浏览器替代证据需要与最新源码、最新 Web dist 和隔离后端同轮刷新；本轮不使用历史 APK、旧服务或旧页面输出。
- 运行 `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554`，脚本拒绝非 `5554` 端口，重建当前 Web/APK，启动临时隔离服务，并通过 ADB 读取 WebView、Firefox 和 X Browser UI。
- 运行时密码未提供，脚本不注入登录凭据；登录项保持 `browser_login_attempted=False`，避免把未执行写成 PASS。

### 61.2 5554 当前源码 GREEN 证据

| 证据 | 结果 |
|---|---|
| 服务与 ADB | `server_health_ready=True`；`redroid_config_isolated=True`；`adb_connect_exit=0`；`adb_state_ready=True`；宿主 TCP 探测 exit `0` |
| 当前 APK | Web `npm run build` 成功；Capacitor/Gradle 当前源码重建成功；SHA-256 `1A9C1DC6030D4669DD60E7A3FDCF0B3D01E0030D3A5F868AACF73CDC406DE944`；`apk_install_exit=0` |
| 原生 WebView | `app_start_exit=0`；`app_webview_ui_ready=True`；当前 WebView `com.android.webview 125.0.6422.113`；top activity 为 `com.newdocketcut.app/.MainActivity` |
| Firefox PWA | 启动/导航 exit `0`；地址栏可见；`page_ready=True`，页面文本可见 |
| X Browser PWA | 启动/导航 exit `0`；地址栏可见；`page_ready=True`，页面文本可见 |
| 清理 | `browser_login_attempted=False`（未提供密码）；`redroid_password_cleanup_ok=True`；`redroid_cleanup_ok=True`；脚本 exit `0` |

### 61.3 阶段判断与剩余边界

- 当前可将 PWA/Android 容器浏览器替代证据刷新为 `CONTROLLED_PWA_REDROID_SUBSTITUTE`，并进入外环 5 的真实资源准备；内部未发现新增 P0/P1。
- 该证据不等于实体手机 PWA 安装/升级/离线恢复，不等于实体 Android/Harmony 物理触控，也不证明可信生产 HTTPS、真实账号登录、NAS/SMB/弱网、合规素材和 P-03/P-04/P-08 真机性能。
- 仍未达到 `READY_FOR_DELIVERY`；下一阶段需取得 A–E 的现场原始截图、日志、设备/浏览器版本、证书链、素材指纹和性能原始数据，或由用户明确接受替代证据边界。

## 62. V53 5554 现实规格性能档案（2026-08-05）

本节按 Agent workflow 的“RED → 最小实现 → GREEN → 独立复核 → 外部边界分级”推进；只修改验收 harness 与契约，不修改 Go/React 生产业务代码，未执行 Git 写操作。

### 62.1 RED 与最小实现

- RED：V51/V52 只有 2 秒、320×180 夹具，不能在当前 redroid 上观察 1080p/1 分钟导入与导出链路；原契约也没有阻止性能档案缺失或误把短档数据当作现实规格。
- 最小实现：`scripts/redroid-native-https-v539.ps1` 新增 `-RealisticPerformance` 开关；现实档案生成 1920×1080、30fps、60 秒夹具，导出请求使用 `1080p`，默认短档保持 2 秒/320×180/480p；契约脚本新增参数、profile、fixture 尺寸、导出分辨率和 ffprobe 元数据输出断言。

### 62.2 RED/GREEN 与 5554 当前源码证据

| 档案 | 结果 |
|---|---|
| 契约/语法 | `native_media_contract=PASS`；PowerShell AST `0` 错误；默认参数和现实参数均能解析 |
| 默认短档回归（最近一次完整 GREEN） | 2 秒、320×180、`redroid_p03_profile=short`；P-03 p50/p95/p99=`124/152/158ms`；P-08 `480p`、`694ms`、ffprobe `2s`；cleanup 10 项全 True |
| 现实性能档案（最近一次完整 GREEN） | `redroid_p03_profile=realistic`；60 秒、1920×1080、43,456,601 bytes；导入 HTTP `202`→`ready`，源时长 `60s`，原生素材 UI 可见 |
| P-03 受控替代（最近一次完整 GREEN） | 100 次中线帧请求；p50/p95/p99=`165/206/215ms`；采样窗口为源时长 75%，分位数采用 nearest-rank，只代表 redroid + 本机受控后端 |
| P-08 受控替代（最近一次完整 GREEN） | `redroid_p08_resolution=1080p`；导出 HTTP `202`→`done`；耗时 `19,746ms`；输出 `8,167,774` bytes；ffprobe `60s` |
| 元数据自证（V54 静态/局部回归） | fixture 与导出均输出 ffprobe 编码、宽高、帧率、时长；契约 `PASS`、PowerShell AST `0` 错误；5554 后续回归在导入 `ready` 后变为 offline，未取得新的完整闭环 |
| 清理/身份（最近一次完整 GREEN） | `redroid_identity_verified=True`；app、密码文件/脚本、gallery、reverse、证书、后端、代理、临时目录 10 项全 True；脚本 exit `0` |

### 62.3 阶段判断与剩余边界

- 当前可把 P-03/P-08 的“现实规格替代档案”作为外环 5 的准备证据；它比短 fixture 更接近需求，但仍不是实体设备、真实 GPU/CPU、真实 4K/H.264 素材或生产 NAS 性能 PASS。
- V54 追加回归不是代码 GREEN：`redroid_p03_fixture_probe_*` 已成功输出，主导入达到 `ready` 后 `adb` 对 5554 返回 `offline`，后续 `uiautomator dump` 失败且 app/文件/reverse/证书等 7 项设备清理返回 1；需恢复该 redroid 实例后重新取得完整清理证据。
- `P1-V539-IMPORT/PERF-1` 仍未闭合：SMB 当前仅有 2,122,580 bytes 小文件正常导入（HTTP `202`、16ms、`ready`），普通 Windows/SMB 单次 `ReadFile`/`Stat` 取消、大文件队列延迟、源变更和异常生命周期仍缺现场原始数据。
- `P1-V539-EXT-1` 及 A–E 外部矩阵继续保持 BLOCKED；项目仍不是 `READY_FOR_DELIVERY`。

## 63. V55 5554 网络阻断诊断与 harness P2 收口（2026-08-05）

本节继续按“复现 → 定位 → 最小修复 → 静态回归 → 外部边界分级”推进；未修改 Go/React 生产业务代码，未执行 Git 写操作。

### 63.1 复现与定位

- 当前 `adb devices -l` 将 `192.168.192.159:5554` 与 `:5556` 标为 `offline`；`adb connect 192.168.192.159:5554` 在 10 秒握手后返回失败，`get-state` 返回 `device offline`。
- 重新运行当前 harness 会在首个身份 `getprop` 前置检查 fail-fast（exit `1`），未进入构建、安装或业务链路；finally 输出 `cleanup_ok=True` 且 10 项清理状态均为 `True`。
- ZeroTier 接口本身为 `Up/Connected`；Windows 在该网卡上的目标系统邻居缓存为 `Incomplete`、链路地址为全零，对 `192.168.192.159` 的 Ping 3/3 丢失，说明首因在 redroid 所在外部网络/节点，不是本轮脚本或业务代码。当前会话无权读取 `zerotier-cli` 的 `authtoken.secret`，因此不把邻居缓存状态升级解释为 ZeroTier peer membership；尝试重启本机 ZeroTier 服务因权限不足未执行。

### 63.2 P2 最小修复与静态 GREEN

- fixture ffprobe 现在 fail-closed 要求 `codec_name=h264`；导出 ffprobe 同时要求 `codec_name=h264` 与 profile 高度：短档 `480`、现实档 `1080`。
- `native_media_contract=PASS`；PowerShell AST 错误数 `0`；该修复尚未在 offline 设备上取得运行时导出日志，不能替代设备 GREEN。

### 63.3 当前阶段与恢复条件

- 内部 harness P0/P1 仍为 `0`，新增 P2 已收口；5554 环境阻断保持 `BLOCKED_RUNTIME`。
- 恢复 ZeroTier 对等节点或提供可用的 `192.168.192.159:5554` ADB 服务后，必须重新运行短档与 `-RealisticPerformance`，并取得 UI dump、导出 ffprobe、10 项清理全 True 的新鲜完整日志，才可继续外部验收准备。

## 64. V56 5554 外部节点预检复核（2026-08-05）

- 重新执行 `adb devices -l`、`adb -s 192.168.192.159:5554 get-state`、Ping 与邻居缓存检查，结果为 5554 `offline`、5556 当前 `device not found`（历史曾为 `offline`）、5554 `get-state` exit `1`、Ping 失败、ZeroTier 网卡目标系统邻居 `Incomplete` 且链路地址全零。
- 重新执行 `scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554`，在首个 `adb shell getprop ro.hardware` 身份检查处 fail-fast，exit `1`；未进入构建、安装或业务链路，finally 报告 `cleanup_ok=True` 且 10 项清理均为 `True`，因未取得设备资源仅表示空清理成功，不算运行时 GREEN。
- 该轮未产生新的设备运行时 GREEN；项目代码、契约和静态回归状态不变，阶段继续保持 `BLOCKED_RUNTIME`。恢复节点后按 V55 恢复条件重跑短档、现实档、UI dump、导出元数据与 10 项清理。

## 65. V57 5554 redroid 恢复后的当前源码完整复核（2026-08-05）

### 65.1 RED→最小修复→GREEN

- RED 根因已定位并按最小范围修复：旧证书主题导致 Android subject-hash 冲突；shell adbd 非 root 无法写入临时证书；中文 XML 在子 PowerShell 中发生编码污染；固定登录按钮会误点 Settings；UTF-8 BOM 使 Android 密码输入得到空 payload。harness 现使用唯一证书主题、`adb root` 门禁、无 BOM UTF-8、动态登录表单定位（下半区 Button）和设备侧临时密码文件/脚本重试，并在 finally 删除敏感临时文件。
- 契约 `native_media_contract=PASS`；两个 PowerShell 文件 AST `parse_errors=0`；本轮脚本 diff `--check` 通过。未修改 Go/React 生产业务代码。

### 65.2 5554 当前源码新鲜证据

| 证据 | 短档 | 现实规格档 |
|---|---:|---:|
| 设备身份 | `redroid` / `redroid_x86_64-userdebug`，ADB root | 同左 |
| 当前 APK SHA-256 | `1A9C1DC6030D4669DD60E7A3FDCF0B3D01E0030D3A5F868AACF73CDC406DE944` | 同左 |
| 媒体夹具 | 2 秒、320×180、H.264 | 60 秒、1920×1080、30fps、H.264 |
| 登录/项目/媒体链路 | 登录、项目、相册、导入 `ready`、素材 UI、导出 `done` | 同左，上传 HTTP `202` 且源 hash 匹配 |
| P-03 100 次帧 p50/p95/p99 | `148/207/219ms` | `163/236/259ms` |
| P-08 导出 | 480p 完成，ffprobe 通过 | 1080p `19,972ms`，ffprobe `h264/1920×1080/30fps/60s` |
| 导出文件 | 480p 非空 | `8,167,774` bytes |
| 清理 | `cleanup_ok=True`，10/10 True | `cleanup_ok=True`，10/10 True |

两次进程退出码均为 `0`，stderr 为空；现实档输出的证据等级为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`。密码仅通过设备侧临时文件注入，报告不记录密码内容。

### 65.3 独立审核结论与剩余阻断

- 本轮未发现新增 P0/P1；此前的运行时阻断 `BLOCKED_RUNTIME` 已清除，5554 可进入下一阶段的外环准备。
- 仍不能标记 `READY_FOR_DELIVERY`：真实可信 HTTPS/证书链、实体 Android/鸿蒙与物理触控、授权 NAS/SMB 大文件阻塞读取与取消、真实账号和合规素材、弱网、P-03/P-04/P-08 真机原始数据、干净 checkout 复现仍需现场证据。
- 后续工作应把上述外部门禁分别记录为 `BLOCKED` 或现场 `PASS`，不得用 redroid、宿主 API、历史日志或替代性能数据覆盖它们。

## 66. V58 当前 WIP 独立回归与 APK 可测试性（2026-08-05）

本节按“只读审计 → 定向回归 → 全量门禁 → 外部边界分级”执行；未修改生产代码，未执行 Git 写操作。

### 66.1 当前源码与本机门禁

- 导入受控句柄/异步完整 hash、staging 跨进程锁与启动扫描、配额预留、导出快照、队列有界关停的定向回归通过；staging/配额/取消相关回归 20 轮通过。
- `go test -p 1 -tags test ./... -short -count=1 -timeout 300s` exit `0`；`go vet -p 1 -tags test ./...` exit `0`。
- `cd web && npx.cmd vitest run --pool=threads --maxWorkers=1` 为 `43 files / 892 tests` 全绿；`npx.cmd tsc -b --pretty false` 和 `npm.cmd run build` 均 exit `0`。
- `D:\Dev\npm-global\codegraph.cmd status` 显示 `196 files / 3,358 nodes / 8,301 edges`，index up to date；`git diff --check` exit `0`（仅既有 LF→CRLF 提示）。

### 66.2 APK 证据

- 使用 JDK 21、本机 Android SDK 和已有 Gradle 缓存构建 `assembleDebug` 成功；APK 为 `8,343,701` bytes，SHA-256=`1A9C1DC6030D4669DD60E7A3FDCF0B3D01E0030D3A5F868AACF73CDC406DE944`。
- 仅使用需求规定的 `192.168.192.159:5554`：`adb install -r` 成功，冷启动成功，UI hierarchy 显示“登录/后端地址设置”页；测试完成后已 force-stop。5556 未作为验收证据。
- `go test -race` 未取得结论：本机 `runtime/cgo` 调用 `D:\Dev\Tools\go\pkg\tool\windows_amd64\cgo.exe` 返回 exit status 2；该工具链阻断不等同于业务失败。

### 66.3 剩余阻断

当前本机软件门禁没有新增可确认 P0/P1。仍保持 `INTERNAL_SOFTWARE_GATES_COMPLETE_EXTERNAL_ACCEPTANCE_PREP_WITH_IMPORT_BASELINE_BOUNDARY_OPEN`，不是 `READY_FOR_DELIVERY`：真实可信 HTTPS/证书链、实体 Android/鸿蒙和物理触控、授权 NAS/SMB 大文件阻塞读取与取消、真实账号/合规素材、弱网、P-03/P-04/P-08 真机原始数据和 clean checkout 仍需外部证据；无凭据或合规素材时不得伪造 PASS。

## 67. V59 重链旧产物清理并发边界收口（2026-08-05）

### 67.1 RED 与最小修复

- RED：`processImportWithContentHashGuard` 在旧重链 CAS 失败后直接调用旧产物清理，而新重链 handler 已持有 `relinkMu` 执行引用计数、数据库更新和清理；两条路径可能交叉，存在误删共享产物的并发窗口。
- 最小修复：新增 `removeUnreferencedRelinkArtifactsLocked`，由已持锁的重链提交路径调用；普通/旧任务路径通过 `removeUnreferencedRelinkArtifacts` 统一获取 `relinkMu`。未扩大清理范围，也未改变共享引用计数失败时保守保留的语义。

### 67.2 GREEN 证据与边界

- `TestRelinkArtifactCleanupSharesRelinkLock` 20 轮通过；`go test -p 1 -tags test ./internal/api -short -count=1 -timeout 300s`、`go test -p 1 -tags test ./... -short -count=1 -timeout 300s` 和 `go vet -p 1 -tags test ./...` 均 exit `0`。
- Markdownlint（AGENTS/CLAUDE/CHANGELOG/本报告）`0 issues`；CodeGraph sync/status 为 `196 files / 3,360 nodes / 8,152 edges`，index up to date；`git diff --check` exit `0`。
- 本修复只关闭本机可证明的重链并发 P2/P1 风险；真实 NAS/SMB 阻塞取消、大文件 HTTP 202 延迟、可信 HTTPS、实体设备/物理触控、真实账号/素材、弱网、真机 P-03/P-04/P-08 和 clean checkout 仍需外部证据。

## 68. V60 race 并发门禁收口（2026-08-05）

### 68.1 RED 与根因

- RED：首次启用 cgo 后的全仓库 race 发现 `exportStatus` 解锁后直接 JSON 序列化共享 `*expState`，与导出重试更新交叉；同时 AI 异步日志测试在后台 goroutine 写入 `strings.Builder` 时由测试线程读取。
- 根因：状态对象只在 map 取指针时受锁保护，序列化期间仍共享可变对象；测试日志缓冲没有并发读写保护。

### 68.2 最小修复

- `exportStatus` 在 `s.mu` 临界区复制 `expState` 后再返回；`getExportProgress` 在锁内读取标量，避免把共享指针带出临界区。
- AI 日志回归改用带 `sync.Mutex` 的 `synchronizedLogBuffer`，不改变生产日志语义和断言强度。

### 68.3 GREEN 证据与剩余边界

- 定向两个失败用例 race 5 轮通过；API 全量 race `604.865s` 通过；全仓库 race `586.6s` 通过（`cmd`、14 个 internal 包及 `web/node_modules/flatted/golang` 均无失败）。
- CodeGraph sync/status 为 `196 files / 3,363 nodes / 8,253 edges`，index up to date；本节外部 NAS/SMB 阻塞取消、可信 HTTPS、实体设备/物理触控、真实账号/素材、弱网、真机性能和 clean checkout 门禁不因 race 通过而关闭。

## 69. V61 redroid harness ServicePort 端口闭环（2026-08-05）

### 69.1 RED 与根因

- RED：脚本公开了 `BaseUrl`/`HealthUrl`，但 `New-IsolatedServerConfig` 固定写入 `server.addr: ":8080"`，端口校验和 `Get-NetTCPConnection` 也使用隐含 `8080`；自定义端口会让参数语义与实际受控服务分离，无法证明健康检查和 ADB 探测针对同一服务。
- 新增契约先行验证上述缺口：`ServicePort` 端口闭环契约在修复前失败，失败点为缺少 `[int]$ServicePort = 8080`。

### 69.2 最小修复

- `scripts/redroid-smoke-v539.ps1` 新增 `[int]$ServicePort = 8080`，校验范围 `1..65535`。
- 隔离配置、BaseUrl/HealthUrl 端口匹配、监听占用检查和输出证据统一使用 `ServicePort`；默认 `8080` 行为保持不变。
- 未修改产品 Go/React 业务逻辑，未放宽 5554、HTTP、清理或失败聚合门禁。

### 69.3 GREEN 证据与边界

- `npx.cmd vitest run web/scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1`：`31/31` 通过；PowerShell AST `redroid_ps_parse=PASS`；`-ServicePort 0` fail-fast，退出码 `1`。
- 真实执行自定义端口替代冒烟：
  `scripts/redroid-smoke-v539.ps1 -Serial 192.168.192.159:5554 -BaseUrl http://192.168.192.24:18080 -HealthUrl http://127.0.0.1:18080 -ServicePort 18080` 退出码 `0`；`server_health_ready=True`、`redroid_service_port=18080`、`redroid_host_tcp_probe_exit=0`、APK 安装/启动/WebView/topActivity、Firefox/X Browser 页面和 `redroid_cleanup_ok=True` 均通过。未提供运行时密码，登录未执行。
- 本节仅关闭验收 harness 的本机端口一致性 P2；证据等级仍为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`。真实 HTTPS/证书链、实体 Android/鸿蒙与物理触控、授权 NAS/SMB 阻塞取消和大文件性能、真实账号/合规素材、弱网、P-03/P-04/P-08 真机原始数据及 clean checkout 仍 BLOCKED。

## 70. V62 登录 UI XML 属性顺序契约收口（2026-08-05）

### 70.1 RED 与根因

- 当前登录页面 UI dump 的 `EditText` 节点通常把 `class` 放在 `bounds` 前、登录按钮把 `text` 放在 `class` 前；旧正则依赖这两个具体排列，Android/WebView 节点属性顺序变化时会把有效页面误判为“未找到登录输入框或按钮”。
- 新增契约先行验证属性无序匹配要求；旧正则不含 `<node>` 边界与 lookahead，目标契约按预期 RED。

### 70.2 最小修复

- `scripts/redroid-smoke-v539.ps1` 的两个 EditText 匹配和登录按钮匹配均以 `<node>` 为边界，使用 lookahead 独立约束 `class`、`text`、`bounds`，最终仍从 `bounds` 捕获四个坐标组；未改变输入框选择、清空、密码隔离或登录失败门禁。
- 同一无序匹配用于用户名输入后的重新测量，避免键盘滚动后重新取坐标时回归固定属性顺序假设。

### 70.3 GREEN 证据与剩余边界

- 契约 `npx.cmd vitest run web/scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1`：`32/32` 通过；PowerShell AST `redroid_ps_parse=PASS`；非法 `ServicePort=0` 仍退出 `1`。
- 合成两种属性排列夹具输出 `ui_attribute_order=PASS`；当前 5554 UI dump 输出 `current_ui_edit_matches=3`、`current_ui_login_match=True`。
- 5554 自定义 18080 替代冒烟退出 `0`：Web/Vite、Capacitor copy、Gradle `assembleDebug --rerun-tasks`、ADB、APK 安装/启动、WebView、topActivity、Firefox/X Browser 页面及清理均通过；前端全量 `43/894` 通过。运行时密码未提供，因此本次替代冒烟的实际登录仍未执行。
- CodeGraph sync/status 为 `196 files / 3,363 nodes / 8,253 edges`，index up to date；本节只关闭登录 UI 正则的本机可证明 P2，不关闭真实账号登录、实体设备/物理触控、可信 HTTPS/证书链、授权 NAS/SMB 阻塞取消、大文件性能、弱网、真机 P-03/P-04/P-08 和 clean checkout 门禁。

## 71. V63 native HTTPS 远端清理存在性复核（2026-08-05）

### 71.1 RED 与根因

- native HTTPS harness 对设备端密码文件、密码输入脚本、相册文件和临时证书执行 `rm -f` 后只检查命令退出码；远端文件系统若删除失败但命令返回成功，报告仍可能把清理标为 True。
- 先补契约要求 `Assert-DevicePathAbsent` 及四条清理路径调用；旧脚本按预期 RED，缺失项为远端存在性 helper 和四个调用点。

### 71.2 最小修复

- `scripts/redroid-native-https-v539.ps1` 新增 `Assert-DevicePathAbsent`，通过现有 `Invoke-Adb` 执行 `adb shell test ! -e <path>`；任意残留或 ADB 失败沿用现有对应 cleanup 状态与 `cleanup_ok=False` 聚合。
- 四条设备端文件删除路径均在 `rm -f` 成功后立即复核；未扩大删除范围，也未改变 `KeepArtifacts` 或实体设备身份门禁。

### 71.3 GREEN 证据与剩余边界

- `scripts/redroid-native-media-v539.contract.ps1` 输出 `native_media_contract=PASS`；PowerShell AST `native_https_ps_parse=PASS`；当前 `192.168.192.159:5554 get-state=device`。
- 未提供运行时测试密码，未执行 native HTTPS 登录—相册—导入—导出完整链路；本次仅关闭本机可证明的清理存在性 P2，不把静态证据升级为真实 HTTPS/实体设备/账号素材 PASS。
- CodeGraph sync/status 为 `196 files / 3,363 nodes / 8,253 edges`，index up to date；真实可信 HTTPS/证书链、实体 Android/鸿蒙与物理触控、授权 NAS/SMB 阻塞取消、大文件性能、真实账号/合规素材、弱网、真机 P-03/P-04/P-08 和 clean checkout 仍 BLOCKED。

## 72. V64 native HTTPS 媒体子进程超时闭环（2026-08-05）

### 72.1 RED 与根因

- native HTTPS harness 直接使用 PowerShell 调用 FFmpeg/FFprobe；若媒体进程挂死，主脚本没有独立墙钟上限，不能保证最终清理和失败证据可达。
- 先在 `scripts/redroid-native-media-v539.contract.ps1` 增加超时参数、包装器、四个调用点和树状终止契约；旧脚本按预期 RED，缺失项全部命中。

### 72.2 最小修复

- 新增 `[int]$MediaCommandTimeoutSeconds = 300`，范围校验 `1..3600`；新增 `Invoke-MediaCommand`，使用可等待的 `System.Diagnostics.Process`、异步收集 stdout/stderr、独立墙钟等待，超时后 `Kill($true)` 并等待输出任务收尾。
- fixture 生成、相册夹具生成、fixture ffprobe 和导出 ffprobe 均改用包装器；超时、非零退出或缺失输出沿用原有失败门禁，不改变媒体规格断言或外部证据等级。

### 72.3 GREEN 证据与剩余边界

- `scripts/redroid-native-media-v539.contract.ps1` 输出 `native_media_contract=PASS`；PowerShell AST `native_https_ps_parse=PASS`；`-MediaCommandTimeoutSeconds 0` fail-fast 退出 `1`。
- 动态提取当前生产包装器进行行为回归：普通子进程 `exit=0/timed_out=False`；1 秒超时的 5 秒子进程 `exit=-1/timed_out=True`；FFmpeg/FFprobe `-version` 包装调用均 `exit=0/timed_out=False`。
- 未提供运行时测试密码，native HTTPS 登录—相册—导入—导出完整链路未执行；本节只关闭媒体子进程墙钟 P2，不关闭真实 HTTPS/证书链、实体 Android/鸿蒙与物理触控、授权 NAS/SMB 阻塞取消、大文件性能、真实账号/合规素材、弱网、真机 P-03/P-04/P-08 和 clean checkout 门禁。
- CodeGraph sync/status 为 `196 files / 3,363 nodes / 8,253 edges`，index up to date；Markdownlint 与 `git diff --check` 需在本轮文档变更后再次复核。

## 73. V65 native HTTPS P-03 采样边界与分位数口径收口（2026-08-05）

### 73.1 RED 与根因

- 原 harness 以 `duration × 0.75` 计算窗口，但把采样时间格式化为 `0.###`；极短素材会把多个不同时间量化成 `0.000`，仍可能发出重复帧请求，且没有在请求前验证 round-trip 后的时间仍严格位于 `(0, duration)`。
- 原 harness 用 `Ceiling(n×p)-1` 取 nearest-rank，而 `docs/perf/bench-midframe.go` 既有基线采用线性插值；两套 P-03 证据的分位数口径不一致。新增 native media contract 要求安全窗口、时间 round-trip、严格单调、样本计数和线性插值标记；修复前契约按预期 RED。

### 73.2 最小修复

- `Get-FrameSampleSeconds` 固定使用中点安全窗口（ratio=`0.75`），以 `0.####################` 输出时间戳，再用 invariant culture 解析；每个样本必须满足 `0 < sec < duration` 且严格递增，无法生成 100 个有效时间点时 fail-closed。
- `Get-PercentileValue` 按既有 Go 基线的 `p×(n-1)` 线性插值计算 p50/p95/p99，并输出 `redroid_p03_frame_sampling_method`、`redroid_p03_frame_sample_count` 和 `redroid_p03_frame_percentile_method`，不改变 100 次 HTTP 端到端测量或真实设备证据等级。

### 73.3 GREEN 证据与剩余边界

- RED→GREEN native media contract：`native_media_contract=PASS`；PowerShell AST：`native_https_ps_parse=PASS`。
- 动态提取当前生产函数回归通过：2 秒素材 100 个样本、`1e-12` 秒素材 100 个样本且首尾均在源内、`1e-25` 秒素材被拒绝；线性插值 `[1,2,4,8]` 得到 p50=`3`、p95=`7`。
- 本轮未提供运行时测试密码，native HTTPS 登录—相册—导入—导出未重跑；本节只关闭采样数据完整性和分位数口径 P2，不把受控 redroid 数据升级为实体设备/真机性能 PASS。真实可信 HTTPS/证书链、实体 Android/鸿蒙与物理触控、授权 NAS/SMB 阻塞取消、大文件性能、真实账号/合规素材、弱网、P-03/P-04/P-08 真机原始数据和 clean checkout 仍 BLOCKED。

## 74. V66 APK smoke 密码临时文件清理存在性复核（2026-08-05）

### 74.1 RED 与根因

- `scripts/redroid-smoke-v539.ps1` 的密码文件和设备侧输入脚本删除路径只检查 `rm -f` 返回码；即使命令返回成功，远端文件残留也可能被错误报告为 `redroid_password_cleanup_ok=True`。
- 先在 `web/scripts/browser-smoke-v539.test.mjs` 增加设备端 `test ! -e` 契约；旧脚本按预期 RED（32/33），缺失为存在性 helper 和清理后的复核。

### 74.2 最小修复

- 新增 `Assert-DevicePathAbsent`，通过现有超时封装执行 `adb shell test ! -e <path>`；`Remove-DevicePasswordFile` 在每次 `rm -f` 成功后立即调用，残留、超时或 ADB 失败进入既有 `passwordCleanupOk=False`/`redroid_cleanup_ok=False` 聚合。
- 未改变密码写入通道、设备侧脚本、清理范围或登录门禁；没有运行时密码时仍不伪造登录结果。

### 74.3 GREEN 证据与剩余边界

- 浏览器 smoke 契约 `npx.cmd vitest run web/scripts/browser-smoke-v539.test.mjs --pool=threads --maxWorkers=1`：`33/33` 通过；PowerShell AST `redroid_smoke_ps_parse=PASS`。
- 5554 实际存在性探针：创建退出 `0`、删除前 `test ! -e` 退出 `1`、删除退出 `0`、删除后 `test ! -e` 退出 `0`；说明设备 shell 语义与 fail-closed 断言一致。本轮未设置密码，因此未运行登录 finally 的完整路径。
- CodeGraph sync/status 为 `196 files / 3,363 nodes / 8,253 edges`，index up to date；本节只关闭 APK smoke 清理存在性 P2，不关闭真实 HTTPS/证书链、实体 Android/鸿蒙与物理触控、授权 NAS/SMB 阻塞取消、大文件性能、真实账号/合规素材、弱网、P-03/P-04/P-08 真机原始数据和 clean checkout。

## 75. V67 SMB 验收 harness 本机可靠性收口（2026-08-05）

本节只硬化 `scripts/smb-acceptance-v539.ps1` 验收 harness，不修改生产导入逻辑，不把当前可访问的小型 SMB 文件升级为真实 NAS/性能 PASS；按 RED → 最小实现 → GREEN 执行，未执行 Git 写操作。

### 75.1 RED 与根因

- SMB 源 `ffprobe.exe` 和受控服务 `go build` 直接调用，没有独立墙钟上限；外部命令挂起时无法保证 harness 最终进入清理与失败聚合。
- 临时目录删除后只依赖 `Remove-Item` 返回，不复核路径是否仍存在；输出只有长文本 `evidence_boundary`，无法让自动化消费方逐项识别尚未执行的真实 NAS 门禁。
- 先补 `scripts/smb-acceptance-v539.contract.ps1`：要求外部命令包装器、进程树终止、清理存在性复核、五项外部门禁 `NOT_RUN` 标记；旧脚本按预期 RED，缺失项全部命中。

### 75.2 最小实现

- 新增 `ExternalCommandTimeoutSeconds`（默认 300 秒，范围 1–3600）和 `Invoke-ExternalCommand`；使用可等待进程、异步收集 stdout/stderr、超时后 `Kill($true)` 并返回 `TimedOut=True/ExitCode=-1`，`ffprobe` 与 `go build` 均经该包装器执行。
- 新增 `Assert-PathAbsent`；临时目录删除后立即复核，失败进入既有 `cleanupOk=False` 非零退出；`KeepArtifacts` 明确输出 `INTENTIONALLY_KEPT`。
- finally 始终输出 `smb_cleanup_temp_root`、`smb_evidence_level` 和 import-read/stat/large-file/source-mutation/abnormal-lifecycle 五项 `NOT_RUN` 标记，明确正常 SMB 导入与真实外部门禁的边界。

### 75.3 GREEN 证据与外部边界

| 验证 | 结果 |
|---|---|
| `pwsh -NoProfile -File scripts/smb-acceptance-v539.contract.ps1` | `smb_acceptance_contract=PASS`；成功命令、1 秒超时树终止、清理存在性和非法参数 fail-fast 均通过 |
| PowerShell AST | `smb_powerShell_parse=PASS` |
| `-ExternalCommandTimeoutSeconds 0` | 退出码 `1`，范围校验先于 SMB 源处理生效 |
| 当前 SMB 资源预检 | `\\192.168.192.24\smb\test_video.mp4` 可读、`2,122,580` bytes；本次运行环境未提供 `V539_SMB_TEST_PASSWORD`，未执行登录/导入现场链路 |

本节只关闭 harness 的本机可靠性 P2。`P1-V539-IMPORT/PERF-1` 仍未闭合：授权真实 NAS/大文件下普通 Windows/SMB `ReadFile`/`Stat` 关闭取消、HTTP 202 排队延迟、基线完成前源变更和异常生命周期仍无现场原始证据。`P1-V539-EXT-1` 及 A–E 外部门禁仍为 `BLOCKED`，包括可信 HTTPS/证书链、实体 Android/鸿蒙与物理触控、真实账号/合规素材、弱网、P-03/P-04/P-08 真机性能和 clean checkout；不能将本机契约或小文件可读性写成完整交付 PASS。

## 76. V68 原生相册流式大小门禁收口（2026-08-05）

本节只收口原生相册客户端 500MB 内存安全门禁，不改变服务端 2GB 上传上限，不把 redroid 或前端单测升级为实体设备/大文件验收；按 RED → 最小实现 → GREEN 执行，未执行 Git 写操作。

### 76.1 RED 与根因

- 旧实现只在响应头 `Content-Length` 已超限时提前拒绝；没有长度头时直接调用 `res.blob()`，超过 500MB 的响应会先完整进入 WebView 内存再被检查，无法证明内存上界。
- 先追加两个回归：无长度响应必须消费 `ReadableStream` 且不调用 `blob()`；流式累计超过 500MB 必须取消 reader、返回空结果并给出统一超限提示。旧实现按预期 RED。

### 76.2 最小实现

- 新增 `readGalleryResponse`：优先通过 `ReadableStream.getReader()` 分块累计，累计字节超过 500MB 立即 `cancel()` 并抛出内部大小错误；成功后以独立 `ArrayBuffer` 构造 Blob，防止 `SharedArrayBuffer` 类型差异绕过编译门禁。
- 无流式能力的旧 WebView 仅在 `Content-Length` 已知且不超过 500MB 时允许 `res.blob()` 回退；未知长度 fail-closed。既有 30 秒超时、协议白名单、用户取消静默和错误回调保持不变。

### 76.3 GREEN 证据与剩余边界

| 验证 | 结果 |
|---|---|
| RED→GREEN 定向相册测试 | 流式成功、流式超限取消、不调用 `blob()` 均通过 |
| `npx.cmd vitest run --pool=threads --maxWorkers=1`（`web/`） | `43` 个测试文件、`897/897` 通过，耗时 `150.32s` |
| `npx.cmd tsc -b` | exit `0` |
| `npm.cmd run build` | Vite build exit `0` |
| Capacitor/Gradle/APK | `cap copy android`、`assembleDebug --rerun-tasks` exit `0`；APK `8,343,997` bytes，SHA-256=`A76C514BBC93331E01AB63D3627D81EDA07AA19D3B23809FFF89AD4FAB620726`；5554 `adb install -r`、`MainActivity` 显式启动和 `https://localhost` 本地资源加载通过，无应用 FATAL |

本节关闭原生相册响应未知长度导致的客户端一次性读取 P2；仍未关闭真实可信 HTTPS/证书链、实体 Android/鸿蒙与物理触控、授权 NAS/SMB 阻塞取消、真实账号/合规素材、弱网、P-03/P-04/P-08 真机性能和 clean checkout。外部证据边界继续保持 `BLOCKED`，不能将本机前端测试写成完整交付 PASS。

## 77. V69 媒体探测二次 Stat 阻断收口（2026-08-05）

本节只收口媒体探测在 ffprobe 完成后额外执行不可取消 `os.Stat` 的本机风险，不宣称解决真实 NAS/SMB 所有 `ReadFile`/`Stat` 取消或性能门禁；按 RED → 最小实现 → GREEN 执行，开发阶段未执行 Git 写操作，后经用户授权按 allowlist 提交。

### 77.1 RED 与根因

- `internal/media.Probe` 在 `exec.CommandContext` 的 ffprobe 已返回后再次对输入路径调用 `os.Stat`，该调用没有 `context.Context`，会把 SMB/NAS 路径重新带入不可取消的同步 Stat 窗口。
- 新增回归先要求解析 ffprobe `format.size`；旧 `parseProbe` 返回 `FileSize=0`，RED 明确命中。

### 77.2 最小实现

- `parseProbe` 新增 `format.size` 解析，`Meta.FileSize` 直接使用同一次 ffprobe 返回值；删除 Probe 末尾的额外 `os.Stat` 和对应错误路径。
- 增加跨平台 fake-ffprobe 回归：即使输入路径在 ffprobe 成功后不存在，仍能返回完整元数据，证明不会再执行第二次 Stat；ffprobe 未提供 size 时按既有零值语义保留。

### 77.3 GREEN 与剩余边界

| 验证 | 结果 |
|---|---|
| RED 定向测试 `TestParseProbeReadsFileSizeFromFormat` | 修复前失败：`want 1234567, got 0`。 |
| 媒体定向回归 | `go test ./internal/media -run '^TestProbeUsesFFprobeSizeWithoutSecondStat$' -count=1 -v` 通过。 |
| 媒体/导入定向回归 | `go test -tags test ./internal/media ./internal/api -short -run 'Test(ParseProbe\|Import\|PrepareImportInput\|Relink\|StageExportSources\|CopyExportSource\|CopyImportSnapshot\|Export)' -count=1 -timeout 360s`：两包通过。 |
| Go 全量旧回归 | `go test -p 1 -tags test ./... -short -count=1 -timeout 360s`：全部 Go 包通过。 |
| Go 静态检查 | `go vet -tags test ./...`：exit `0`。 |
| 前端类型/构建 | `web/npx.cmd tsc -b` 与 `web/npm.cmd run build`：均 exit `0`，Vite 61 modules。 |
| CodeGraph | `196 files / 3,371 nodes / 8,265 edges`，index up to date。 |

本节只关闭媒体探测链路的一处本机不可取消二次 Stat；导入基线、staging 复制、重链和导出仍存在真实 Windows/SMB/NAS 单次读取取消、异常生命周期与大文件 HTTP 202 延迟待现场验证。可信 HTTPS/证书链、实体 Android/鸿蒙与物理触控、真实账号/合规素材、弱网、P-03/P-04/P-08 真机性能和 clean checkout 继续保持 `BLOCKED`，项目不是 `READY_FOR_DELIVERY`。

## 78. V70 复制异常路径源句柄收口（2026-08-05）

本节只处理 `copyReaderWithContext` 的异常资源生命周期，不宣称解决普通 Windows/SMB `ReadFile` 在底层的即时取消能力；按 RED → 最小实现 → GREEN 执行，本轮未执行 Git 写操作。

### 78.1 RED 与根因

- staging/export 共用 `copyReaderWithContext`，目标写入失败、短写或读取错误时直接返回；原实现只在 context/cancel 分支关闭实现 `io.Closer` 的源句柄。
- 新增 `TestCopyImportSnapshotWithContextClosesReaderOnWriteError` 后，修复前失败：`write failure did not close the source reader`。
- 未关闭的源句柄可能让后台读线程继续占用普通文件或 SMB/NAS 句柄，异常生命周期下拖住清理或任务收口。

### 78.2 最小实现

- 增加成功完成标志；所有非成功返回统一关闭源句柄，并统一关闭读线程停止通道。
- 成功完整写入并收到 `io.EOF` 时不关闭源句柄，保留调用方所有权；取消路径仍保持原有立即关闭行为。

### 78.3 GREEN 与剩余边界

| 验证 | 结果 |
|---|---|
| 写失败 RED→GREEN | `TestCopyImportSnapshotWithContextClosesReaderOnWriteError` 通过；确认目标写失败关闭源句柄。 |
| 复制/导入/导出定向回归 | `go test -tags test ./internal/api -short -run 'Test(Copy\|Stage\|Import\|Export)' -count=1 -timeout 360s`：通过。 |
| Go 全量旧回归 | `go test -p 1 -tags test ./... -short -count=1 -timeout 360s`：全部 Go 包通过。 |
| Go 静态检查 | `go vet -tags test ./...`：exit `0`。 |
| CodeGraph | `196 files / 3,377 nodes / 8,247 edges`，index up to date。 |

本节关闭复制异常路径的一处本机句柄泄漏；普通 Windows/SMB regular `ReadFile` 是否能被 `Close` 立即打断、真实 NAS 大文件 HTTP 202 延迟、基线完成前源变更和异常生命周期仍需授权现场证据。可信 HTTPS/证书链、实体 Android/鸿蒙与物理触控、真实账号/合规素材、弱网、P-03/P-04/P-08 真机性能和 clean checkout 继续保持 `BLOCKED`，项目不是 `READY_FOR_DELIVERY`。

## 79. V71-V73 当前质量门禁、提交与 APK 证据同步（2026-08-05）

本节同步当前工作区事实，修正报告中提交前和旧 APK 指纹的陈旧描述；不改变历史章节的证据等级，也不把 redroid 替代运行升级为实体设备验收。

### 79.1 当前状态

- 静态门禁死代码和前端 lint 已按 RED → GREEN 收口；提交 `38d5fa7`（`收口代码质量门禁与前端 lint`）已创建。
- 当前 APK 为 `android/app/build/outputs/apk/debug/app-debug.apk`，SHA-256=`F7F0CDEB27D554C3ECD19FDC3D509F52ADEC59B610CAF0157CF82846A4F2E245`。
- APK 仅在 `192.168.192.159:5554` 执行 `adb install -r -d`，结果 `Success`；`com.newdocketcut.app/.MainActivity` 冷启动 `Status: ok`，`topResumedActivity` 正确，UI dump 可见登录/项目入口。
- 当前 CodeGraph 为 `196 files / 3,371 nodes / 8,278 edges`，`sync` 输出 `Already up to date`，状态为 `index up to date`。
- 跟踪文件工作区已提交；未跟踪项仅为 `.npm-cache-local/` 和 `docs/test-results-browser-v539/markdownlint-v539-raw.txt`，均未纳入提交。

### 79.2 未关闭边界

- Windows Go race 仍只能复现 Go 1.26.3 + MSYS2 UCRT64 TSan 影子内存 `error code: 87`，未进入测试代码；这是运行环境阻断，不是代码 race PASS。
- `P1-V539-IMPORT/PERF-1` 的授权 Windows/SMB/NAS 阻塞 `ReadFile`/`Stat` 取消、大文件 HTTP 202 延迟、基线完成前源变更和异常生命周期仍缺现场原始证据。
- `P1-V539-EXT-1` 及 A–E 外部门禁仍需要可信 HTTPS/CA、实体 Android/鸿蒙与物理触控、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机原始数据；当前状态仍为 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是完整交付。

## 80. V74 5554 原生 HTTPS 替代链路刷新（2026-08-05）

本节只刷新当前源码在 5554 redroid 上的受控替代证据；不把容器、合成素材、代理 HTTPS 或自动化触控升级为实体设备、可信生产 HTTPS、真实 NAS 或真机性能 PASS。

### 80.1 GREEN 证据

| 验证项 | 当前证据 |
|---|---|
| harness | `scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554` exit `0` |
| 设备身份 | `redroid` / `redroid_x86_64-userdebug`，ADB root，`device` |
| 当前 APK | `D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0` |
| 原生登录 | 设备侧临时密码文件/脚本注入，登录 HTTP `200`，finally 清理通过 |
| 相册与导入 | 相册上传 HTTP `202`；源 hash 匹配；导入 HTTP `202` 后 `ready`；素材 UI 可见；追加片段成功 |
| P-03 替代 | 100 次采样，线性插值 p50/p95/p99=`145/177/222ms` |
| P-08 替代 | 2 秒 480p 导出 HTTP `202`，完成耗时 `1379ms`；ffprobe=`h264 / 854×480 / 30fps / 2s` |
| 清理 | `cleanup_ok=True`，应用、密码文件/脚本、相册文件、reverse、证书、进程和临时目录 10 项全 True |

### 80.2 未关闭边界

- 证据等级为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，HTTPS 是本机受控代理证书，不是可信生产 CA 链。
- 合成 2 秒素材和 redroid 容器数据不能证明实体 Android/鸿蒙、物理触控、真实账号/合规素材、弱网或 P-03/P-04/P-08 真机性能。
- `P1-V539-IMPORT/PERF-1` 的授权 NAS/SMB 阻塞 `ReadFile`/`Stat` 取消、大文件 HTTP 202 延迟、基线完成前源变更和异常生命周期仍需现场证据。

## 81. V75 5554 现实规格替代性能刷新（2026-08-05）

本节刷新当前源码在 5554 redroid 上的 1920×1080/60 秒受控替代档；合成素材、容器和本机受控 HTTPS 只用于回归，不替代实体设备、可信生产 HTTPS、授权 NAS 或真机性能。

### 81.1 GREEN 证据

| 验证项 | 当前证据 |
|---|---|
| harness | `scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554 -RealisticPerformance` exit `0` |
| 输入素材 | 合成 H.264，1920×1080、30fps、60s，`43,456,601` bytes |
| APK | 当前 APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0` |
| 业务链路 | 设备侧登录、相册上传、项目导入、源 `ready`、素材 UI、追加片段均通过 |
| P-03 替代 | 100 次中线帧采样，线性插值 p50/p95/p99=`169/214/237ms` |
| P-08 替代 | 1080p 导出 HTTP `202`，完成耗时 `22954ms`；输出 `8,167,774` bytes；ffprobe=`h264 / 1920×1080 / 30fps / 60s` |
| 清理 | `cleanup_ok=True`，应用、密码文件/脚本、相册文件、reverse、证书、进程和临时目录 10 项全 True |

### 81.2 未关闭边界

- 证据等级仍为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`；P-03/P-08 数值不能作为实体设备性能 PASS。
- 真实可信 HTTPS/CA、实体 Android/鸿蒙与物理触控、真实账号/合规素材、弱网和授权 NAS 未验证。
- `P1-V539-IMPORT/PERF-1` 的真实 NAS/SMB 单次 `ReadFile`/`Stat` 取消、大文件 HTTP 202 延迟、基线完成前源变更和异常生命周期仍缺现场原始证据。

## 82. V76 导入导出与存储转移内部门禁收口（2026-08-05）

本节记录本轮按 `code-review-bugfix` 工作流复现、修复和重新审核的内部问题；WSL Linux race 证据与 Windows 原生工具链、真实 NAS/实体设备证据分开登记。

### 82.1 已修复问题

| 问题 | 根因 | 最小修复与回归 |
|---|---|---|
| 导出完整 hash 可能早于 202 接受结果启动 | 后台 goroutine 在 handler 写响应前即可运行 | `internal/api/api.go` 增加 `startExportReady` 门闩；202 JSON 写入并 `Flush` 后释放；阻塞 hash 回归确认请求线程不等待完整读取 |
| 非 `EXDEV` 转移测试仅在 Windows 稳定失败 | 只读目标文件在 Unix 可被同目录 rename 替换 | `storage_v513_transfer_test.go` 改为目标同名目录，稳定得到非 `EXDEV` 错误并验证源文件不删除 |
| 转移取消/幂等测试受文件系统速度影响 | 50/100 个小文件可能在首个 cancel 轮询前全部完成 | `Deps.TransferFileHook` nil-safe 测试钩子只在测试注入首文件阻塞；保留真实 HTTP 200、取消后收尾和重复 cancel 断言，生产 nil 路径无行为变化 |

### 82.2 RED → GREEN 证据

| 验证项 | 结果 |
|---|---|
| 原始失败复现 | API `-race` 首轮确认 3 个转移测试失败；修复后导出测试曾复现客户端/后台 goroutine 事件排序竞态，已改为验证 202 不等待阻塞 hash |
| 定向普通测试 | 导出 hash + 转移 4 项重复 20 轮，exit `0` |
| 定向 race | 导出 hash + 转移 4 项重复 5 轮，exit `0` |
| API 全量 race | WSL Ubuntu 2，Go 1.26.5、`CGO_ENABLED=1`、gcc 15.2；`go test -p 1 -tags test -race ./internal/api -short` exit `0`，最终耗时 `501.471s` |
| 全仓库 race | `go test -p 1 -tags test -race ./... -short` exit `0`；cmd、14 个 internal 包及 flatted Go 子包均通过 |
| 静态门禁 | WSL `go vet -tags test ./...` exit `0`；Windows `staticcheck -tags test ./...` exit `0` |
| CodeGraph | `196 files / 3,372 nodes / 8,195 edges`，sync/status 为 index up to date |

### 82.3 证据边界

- WSL Linux race 关闭了 Go 业务代码的可执行 race 门禁；Windows 原生 Go 1.26.3 + MSYS2 UCRT64 的 TSan 影子内存 `error 87` 仍是宿主环境限制，不能写成 Windows native race PASS。
- `P1-V539-IMPORT/PERF-1` 的真实 Windows/SMB/NAS 单次 `ReadFile`/`Stat` 阻塞取消、大文件 HTTP 202 延迟、源变更和异常生命周期仍缺授权现场证据。
- 可信生产 HTTPS/CA、实体 Android/鸿蒙与物理触控、真实账号/合规素材、弱网、P-03/P-04/P-08 真机性能和 clean checkout/发布签名仍保持 `BLOCKED`；项目不是 `READY_FOR_DELIVERY`。

## 83. V77 5554 原生 HTTPS harness UI dump 瞬态失败收口（2026-08-05）

本节记录一次当前 redroid 短档真实失败的 RED→GREEN 修复。问题属于验收 harness 的可靠性，不是生产 APK 业务逻辑；设备临时资源在失败和成功路径均由 finally 清理。

### 83.1 原始失败与根因

| 项目 | 证据 |
|---|---|
| 失败位置 | `scripts/redroid-native-https-v539.ps1` 导入达到 `ready` 后，媒体页恢复轮询首次 `uiautomator dump` 返回非零；`Invoke-Adb` 在第 82 行抛错，脚本 exit `1` |
| 前置状态 | redroid 身份/root、当前 APK 安装、HTTPS 代理、登录、项目、相册选择/上传、源 hash、导入 `202`/`ready` 均已通过 |
| 根因 | 相册插件 `IONCAMRLoadingActivity` 回收期间 UI hierarchy 暂时不可 dump；媒体页已有有界轮询，但单次 dump 异常未被轮询吸收 |
| 清理 | 失败路径 `cleanup_ok=True`；应用、密码文件/脚本、相册文件、reverse、证书、进程和临时目录 10 项全 True |

### 83.2 最小修复与 GREEN

- 新增 `Get-UiXmlIfAvailable`，仅包裹导入后的媒体页和回退页 UI dump；非零或空 XML 返回空字符串，由原有有界轮询继续观察，其他关键门禁仍保持 fail-closed。
- 先把 `redroid-native-media-v539.contract.ps1` 增加为必需契约，修复前运行按预期 RED；修复后契约输出 `native_media_contract=PASS`，PowerShell AST `redroid_ps_parse_errors=0`。
- 当前源码短档重跑：脚本 exit `0`，耗时约 `140.4s`；APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`。

| 验证项 | 当前结果 |
|---|---|
| 原生链路 | 登录、项目创建、Photo Picker 选择、上传 HTTP `202`、源 hash 匹配、导入 HTTP `202`/`ready`、素材 UI、追加片段、导出均通过 |
| P-03 受控替代 | 100 次中线帧采样，线性插值 p50/p95/p99=`129/212/325ms` |
| P-08 受控替代 | 480p 导出 HTTP `202`，完成耗时 `707ms`；ffprobe=`h264 / 854×480 / 30fps / 2s` |
| 清理 | `cleanup_ok=True`，10 项全 True |

### 83.3 证据边界

- 本轮只关闭了 redroid harness 的瞬态 UI dump 内部门禁；证据等级仍是 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`。
- 真实 Android/鸿蒙、物理触控、可信生产 HTTPS/CA、授权 NAS/SMB、真实账号/合规素材、弱网和 P-03/P-04/P-08 真机性能仍为外部 `BLOCKED`。

## 84. V78 当前软件门禁与外部阻断矩阵复核（2026-08-05）

本节以当前工作区、当前源码和本轮新鲜命令输出为准，纠正历史章节中已被后续切片收口但仍保留的旧状态；历史章节保留原始证据，不作为当前状态覆盖。

### 84.1 当前软件门禁

| 验证项 | 当前结果 |
|---|---|
| Go | `go test -p 1 -tags test ./... -short -count=1 -timeout 360s` exit `0`；14 个带测试 internal 包及 flatted 子包通过。 |
| 静态检查 | `go vet -tags test ./...` exit `0`；`staticcheck -tags test ./...` exit `0`。 |
| 前端 | `npm run lint` exit `0`；Vitest `43` 文件/`897` 测试通过；`tsc -b --pretty false` 和 Vite build exit `0`。 |
| 验收脚本 | native media contract、SMB acceptance contract 均 `PASS`；native HTTPS 与旧 smoke PowerShell AST 解析错误均为 `0`。 |
| CodeGraph/文档 | CodeGraph `196 files / 3,372 nodes / 8,195 edges`，sync/status 为 index up to date；Markdownlint `346 files / 0 issues`。 |

### 84.2 当前源码与历史 P2 重分类

- `importSource`、`importBatchHandler` 和 `uploadSourceHandler` 的完整 `ContentHash` 均由 `startImportContentHash` 在 HTTP `202` 接受后异步启动；`TestImportSourceContentHashDoesNotBlockAccepted`、`TestImportBatchContentHashDoesNotBlockAccepted` 和 `TestUploadSourceContentHashDoesNotBlockAccepted` 是当前回归证据。因此，历史“完整 hash 阻塞 HTTP 202”的内部子项已关闭。
- `scripts/redroid-smoke-v539.ps1` 当前使用设备侧临时密码文件/脚本，不把密码放入 `adb` 参数；健康检查从 `HealthUrl` 和 `ServicePort` 派生；`topActivity` 查询失败进入统一 `$failures`。`validateExternalStorageDirs` 过滤非法项，`cmd/server/main.go` 已调用 `CleanupStaleStaging`，staging 配额预留和异常清理也有当前回归。历史章节中的对应 P2 描述仅保留为历史快照。
- 本轮代码质量审核未发现新的内部 P0/P1；未把测试警告、redroid 替代数据或小型 SMB 正常读取升级为完整交付证据。

### 84.3 尚未关闭的外部门禁

| 门禁 | 当前状态 | 缺失证据 |
|---|---|---|
| `P1-V539-IMPORT/PERF-1` | 外部证据未闭合 | 授权真实 Windows/SMB/NAS 上阻塞 `ReadFile`/`Stat` 的取消响应、大文件 HTTP `202` 延迟、源变更和异常生命周期原始数据。 |
| `P1-V539-EXT-1` / A–E | `BLOCKED` | 可信 HTTPS/CA、实体 Android/鸿蒙与物理触控、真实账号/合规素材、弱网、P-03/P-04/P-08 真机数据、clean checkout 和 release 签名。 |
| Windows 原生 race | `UNKNOWN` | Go 1.26.3 + MSYS2 UCRT64 TSan `error 87` 在进入测试代码前失败；WSL race 通过不能替代 Windows 原生证据。 |

当前阶段为 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。没有用户提供的实体设备、可信 HTTPS、授权 NAS/账号素材和发布签名时，不继续伪造或扩大替代证据。

## 85. V79 清洁检出与安卓版 debug 构建复现（2026-08-05）

本节记录从已提交归档 `HEAD=93222a3` 创建的临时 clean checkout；仅验证工程可复现和 debug 包可构建，不把它升级为发布签名或实体设备验收。

### 85.1 GREEN 证据

| 验证项 | 当前结果 |
|---|---|
| 依赖安装 | 根目录 `npm ci --cache D:\\dev-cache\\npm` exit `0`；`web/npm ci --cache D:\\dev-cache\\npm` exit `0`。根目录与 `web/` 是两个独立 lockfile，必须分别安装。 |
| web 门禁 | `npm run lint` exit `0`；Vitest `43` 文件/`897` 测试 exit `0`；Vite build exit `0`。 |
| Android bootstrap | `scripts/bootstrap-android-v539.ps1` exit `0`，`android_bootstrap_security=PASS`、`android_bootstrap_sync=PASS`。 |
| Android debug 构建 | `android/gradlew.bat assembleDebug --no-daemon --rerun-tasks` exit `0`，217 个 actionable tasks；仅有两项 native library strip warning，未导致失败。 |
| 清洁 APK | `android/app/build/outputs/apk/debug/app-debug.apk`，`8,344,137` bytes，SHA-256=`A3737D02D2785B8C996DE2FA8B3AE00372F61E374AC786285D80EB762072FCB3`。该 hash 与当前工作区 APK 不同，分别标记构建来源。 |
| 生产依赖审计 | 根目录和 `web/` 的 `npm audit --omit=dev --json` 均为 0 漏洞；完整 web audit 的 4 个漏洞均为间接开发/构建链依赖（brace-expansion、postcss、tar、undici），未执行未经批准的强制升级。 |

### 85.2 APK 测试结论

- 当前工作区 APK 已在 `192.168.192.159:5554` redroid 安装并完成受控原生 HTTPS 登录、项目、相册、导入、素材 UI、追加片段和导出链路；当前 APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`，可继续做 5554 受控测试。
- 清洁检出的 APK 只证明 debug 构建可重复，尚未安装到设备；应先核对包 hash/安装结果，再执行同一 harness。debug 包不等于 release 签名包。
- 真实 Android/鸿蒙实体设备、物理触控、可信 HTTPS/CA、真实账号/合规素材、授权 NAS/SMB 大文件取消、弱网、真机 P-03/P-04/P-08 和 release 签名仍为 `BLOCKED`；当前阶段仍是 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 86. V80 当前 APK 回归与发布签名门禁复核（2026-08-05）

### 86.1 5554 当前源码回归

在提交 `1cc89d1` 后，使用正确的 Java 21 路径 `D:\\Dev\\microsoft-jdk-21.0.12\\jdk-21.0.12+8` 重新执行 `scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554`，脚本 exit `0`：

| 验证项 | 结果 |
|---|---|
| APK | 当前 debug APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`，安装成功 |
| 原生链路 | 登录、项目、Photo Picker、上传 `202`、源 hash、导入 `202`/`ready`、素材 UI、追加片段、导出通过 |
| P-03 | 100 次中线帧采样 p50/p95/p99=`133/157/166ms` |
| P-08 | 480p 导出 `705ms`，ffprobe=`h264 / 854×480 / 30fps / 2s` |
| 清理 | `cleanup_ok=True`，10 项全 True |

### 86.2 发布构建边界

- `android/gradlew.bat assembleRelease --no-daemon --rerun-tasks` exit `0`，但产物为 `app-release-unsigned.apk`，大小 `6,728,561` bytes，SHA-256=`B379526AB4BC9FD87140C53B6E0B3B5B16F767F8856B457A55B3C2BDC7B30571`。
- `apksigner verify --verbose --print-certs` 对该产物 exit `1`，错误为 `Missing META-INF/MANIFEST.MF`；`android/app/build.gradle` 没有用户 release keystore 配置。该证据关闭“release 可编译”子项，但确认“发布签名”仍是外部阻断，不能分发该 unsigned APK。

### 86.3 磁盘告警边界

- 当前 E 盘总容量 `419,430,395,904` bytes、剩余 `43,303,088,128` bytes，约 `10.32%`；D 盘剩余约 `22.38%`。
- 受控 UI 出现“磁盘空间不足，请清理无效媒体文件”来自 `StatusToasts(storageLow)`，与 P-06 低空间提示一致；`disk_alert_threshold_gb=0` 只禁用专用 `DiskAlertBanner`，不关闭 `storageLow` 通用提示。
- 不执行自动删除；需用户确认后手动清理或将 proxy/cache 转移到 HDD。该主机容量告警不是代码回归失败，但会继续影响本机大文件/性能测试。

当前阶段仍为 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。剩余硬阻断为发布 keystore、可信生产 HTTPS/CA、实体 Android/鸿蒙与物理触控、授权 NAS/SMB 大文件取消、真实账号/合规素材、弱网和真机性能。

## 87. V81 web clean lockfile 供应链安全收口（2026-08-05）

### 87.1 风险与最小修复

安全审核确认 clean `web/package-lock.json` 中仍锁定四个间接开发/构建依赖的已知漏洞版本：`brace-expansion 5.0.6`、`postcss 8.5.15`、`tar 7.5.19`、`undici 7.28.0`。它们不属于生产运行时依赖，但会影响开发、测试或构建环境的供应链安全。

本轮只在 `web/package.json` 增加最小范围 `overrides`，并用 `npm install --package-lock-only` 同步锁文件：

| 依赖 | 固定版本 |
|---|---:|
| `brace-expansion` | `5.0.9` |
| `postcss` | `8.5.25` |
| `tar` | `7.5.22` |
| `undici` | `7.29.0` |

未升级生产依赖、未修改业务代码或 APK 逻辑，也未使用 `npm audit fix --force` 进行无界升级。

### 87.2 GREEN 证据

| 验证项 | 当前结果 |
|---|---|
| clean 安装 | `cd web; npm ci --ignore-scripts --cache D:\\dev-cache\\npm --no-audit` exit `0`。 |
| 完整安全审计 | `web/npm audit --json` exit `0`，`info/low/moderate/high/critical` 全部为 `0`；根目录 audit 也保持 `0`。 |
| 版本覆盖 | `npm ls brace-expansion postcss tar undici --all --json` 确认四个条目均为目标版本且 `overridden=true`。 |
| 前端门禁 | lint exit `0`；Vitest `43` 文件/`897` 测试通过；`tsc -b --pretty false` exit `0`；Vite build exit `0`。 |

### 87.3 边界与当前阶段

本轮关闭的是 web 开发/构建依赖审计项，不增加 APK 功能验收结论。当前 debug APK 仍可在已上线的 `192.168.192.159:5554` redroid 上执行受控测试；发布构建仍只有 unsigned APK，缺少用户 release keystore。实体 Android/鸿蒙与物理触控、可信 HTTPS/CA、授权 NAS/SMB 大文件取消、真实账号/合规素材、弱网、真机性能和低磁盘主机环境仍未闭合。

当前阶段保持 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 88. V82 当前提交后 5554 受控链路刷新（2026-08-05）

### 88.1 当前源码 GREEN 证据

在当前提交 `e29fb29` 后，以 Java 21 `D:\\Dev\\microsoft-jdk-21.0.12\\jdk-21.0.12+8` 和 Android SDK `D:\\Dev\\Android\\sdk` 执行：

```powershell
pwsh -NoProfile -File scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554
```

脚本 exit `0`，当前 APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`。新鲜证据如下：

| 验证项 | 当前结果 |
|---|---|
| 设备 | `redroid` / `redroid_x86_64-userdebug`，ADB root；不是实体 Android。 |
| 原生登录 | 表单定位、设备侧临时密码注入/删除、登录后项目页通过；密码字段输出已脱敏。 |
| 项目与相册 | 项目创建、Photo Picker 可见/选择、gallery 上传 HTTP `202`、source `ready`、完整 hash 匹配通过。 |
| 素材 UI | 素材 Tab、`v539-controlled.mp4`、H.264/320×180/30fps/2s 元数据和追加片段可见。 |
| P-03 | 100 个有效中线帧样本，线性插值 p50/p95/p99=`129/145/149ms`。 |
| P-08 | 480p 导出 HTTP `202`，状态 `done`，耗时 `725ms`；ffprobe=`h264 / 854×480 / 30fps / 2s`。 |
| 清理 | `cleanup_ok=True`，10 项全 True。 |

### 88.2 阻断边界未改变

本轮只刷新当前提交后的受控替代运行证据，没有新增生产代码，也不把 redroid 升级为实体 Android/鸿蒙或真机性能 PASS。当前仍缺：实体 Android/鸿蒙和物理触控、可信 HTTPS/CA、授权 NAS/SMB 大文件取消与异常生命周期、真实账号/合规素材、弱网、真机 P-03/P-04/P-08、release keystore，以及低磁盘主机环境下的真实性能数据。

当前阶段保持 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 89. V83 Tailscale 外部端点可达性与授权边界预检（2026-08-05）

### 89.1 只读网络证据

对 Tailscale 当前在线对端 `100.97.138.46` 只做连通性检查：

| 检查 | 结果 |
|---|---|
| TCP `445` | 可达；仅证明 SMB 端口可连接。 |
| TCP `443` | 可达；仅证明 HTTPS 端口可连接。 |
| TCP `8080` | 不可达。 |
| `net view \\\\100.97.138.46` | exit `1`，Windows 系统错误 `5 Access is denied`；没有得到共享列表。 |
| `curl.exe -I https://100.97.138.46/` | exit `1`，Schannel `SEC_E_UNTRUSTED_ROOT`；未使用 `-k`。 |

### 89.2 阻断结论

该对端身份尚未确认是授权 NAS；当前没有可用 SMB 会话/测试凭据，且其 HTTPS 证书链不受本机信任。因此未读取文件、未执行真实导入/导出、未把 445/443 端口可达写成 NAS 或可信 HTTPS `PASS`。下一步所需外部输入是：确认节点/共享路径、授权测试账号或 `V539_SMB_TEST_PASSWORD`、合规素材，以及可信 CA 链/真实 Android 设备。

当前 `P1-V539-IMPORT/PERF-1` 与 `P1-V539-EXT-1` 仍为 `BLOCKED`；阶段保持 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 90. V84 fnOS 外部端点身份只读识别（2026-08-05）

### 90.1 识别证据

在不提交凭据、不修改远端状态的前提下，对 `100.97.138.46` 做只读 HTTP/TLS 识别：

| 检查 | 结果 |
|---|---|
| `https://100.97.138.46/` | HTTP `302`，重定向到 `https://100.97.138.46:5667/`。 |
| `https://100.97.138.46:5667/` | HTTP `200`；页面标题为“飞牛 fnOS”。 |
| TLS 证书 | subject=`O=fnOS, CN=fnOS`；issuer 相同；OpenSSL verify code `18`（self-signed）。 |

### 90.2 异地组网路径证据

用户确认当前电脑、飞牛和 redroid 均处于异地组网；本轮进一步区分了不同网段的端到端可达性：

| 路径 | 当前结果 |
|---|---|
| 当前电脑 → `100.97.138.46` | TCP `445`/`443`/`5667` 可达；fnOS 管理页可见。 |
| 5554 redroid → `100.97.138.46` | 设备侧 `eth0` 路由表存在 `default via 172.27.0.1`，但 `nc` 到 `443`/`445`/`5667` 均超时；桥接网关自身可返回 nginx，尚未证明 redroid 到该 FnOS Tailscale 地址的端到端转发。 |
| 当前电脑 `192.168.192.24` | 为本机 ZeroTier 地址；已知 `8080` 未监听，不能当作 FnOS 后端地址。 |

这不否定异地组网已建立，也不表示 redroid 没有默认路由；当前证据只说明 redroid 容器经宿主桥接网关仍未打通该 FnOS Tailscale 地址，需确认宿主转发/NAT或实际应使用的 FnOS overlay 地址。

### 90.3 阻断结论

端点与飞牛 fnOS 管理服务相符，但自签证书不构成可信生产 HTTPS，且 SMB `net view` 仍为 `Access is denied`。未读取管理数据、未猜测账号密码、未执行 SMB 文件导入/导出；必须由用户确认共享路径并提供授权测试凭据，同时提供 Android 可信任的 CA 链，才能继续真实 NAS/原生 HTTPS 验收。

当前阶段保持 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 91. V85 当前 5554 回归与 redroid→fnOS 路径复核（2026-08-05）

### 91.1 当前源码受控回归

在提交 `2034afb` 后，以同一 Java 21/Android SDK 环境执行：

```powershell
pwsh -NoProfile -File scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554
```

脚本 exit `0`，当前 APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`：

| 验证项 | 当前结果 |
|---|---|
| 登录与项目 | 登录、项目创建、Photo Picker、上传 HTTP `202`、导入 `ready` 通过。 |
| 素材与导出 | 素材 UI、追加片段、480p 导出 `done`、ffprobe=`h264 / 854×480 / 30fps / 2s` 通过。 |
| P-03 | 100 个有效样本，线性插值 p50/p95/p99=`203/286/323ms`；规格阈值为 p95 `<300ms`，当前仍通过但较上次 `129/145/149ms` 有明显波动。 |
| P-08 | 480p 导出耗时 `1350ms`。 |
| 清理 | `cleanup_ok=True`，应用、密码文件/脚本、相册文件、reverse、证书、后端/代理和临时目录共 10 项全 True。 |

证据等级仍为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不能替代实体 Android/鸿蒙或真机性能验收。

### 91.2 路由证据

5554 redroid 的 `ip route show table all` 显示 `default via 172.27.0.1 dev eth0 table eth0`；因此“没有默认路由”不是当前结论。设备侧到 `172.27.0.1` 的 nginx 端口可建立连接，但到 `100.97.138.46` 的 `443`、`445`、`5667` 均在 4–5 秒内超时。当前电脑到同一地址的 TCP 端口和 fnOS 管理页仍可达。

结论收窄为：异地组网存在，当前容器到 fnOS Tailscale 地址的宿主转发/NAT或服务地址仍未确认；未修改 redroid、ZeroTier、Tailscale 或飞牛配置。

当前阶段保持 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 92. V86 redroid 经 ZeroTier 直达 fnOS 与应用端口复核（2026-08-05）

### 92.1 容器到飞牛宿主的直接路径

5554 redroid 通过其默认网关访问 ZeroTier/飞牛宿主地址 `192.168.192.159`：

| 检查 | 结果 |
|---|---|
| `192.168.192.159:80/443/445/5666/5667` | redroid 设备侧 TCP 均可建立。 |
| `https://192.168.192.159:5667/` | HTTP `200`，页面标题为“飞牛 fnOS”。 |
| Tailscale 对照页 `https://100.97.138.46:5667/` | HTTP `200`，页面标题同为“飞牛 fnOS”。 |
| 页面正文对照 | 两地址均为 4598 字节，正文 SHA-256=`5D3A4400D57E99D4D3DF9205BE93B770AF22ACD2009FF6CF27C50988181DF0F`。 |
| `192.168.192.159:8080` | redroid 与当前电脑侧均未监听。 |

因此，异地组网和 redroid→飞牛的 ZeroTier 路径均已证明；不能再将“容器到 fnOS 网络不通”列为阻断。Tailscale 地址在 redroid 容器内不可达属于地址/宿主网络命名空间差异，但存在可用的 ZeroTier 直达地址。

### 92.2 当前真实阻断

项目文档预期的后端端口是 `8080`，而飞牛宿主当前没有该端口监听；管理页 `5667` 是 fnOS 管理服务，不是本项目 API。当前需要用户在飞牛上授权部署/启动项目服务，或确认实际 API 端口与 HTTPS/CA 配置，随后才能把 APK 后端地址切换到真实服务并执行 NAS/原生 HTTPS 验收。

仍未执行未授权的 SSH 登录、SMB 读取、管理页登录、远端容器启动或配置修改。

当前阶段保持 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 93. V87 Android 生产 CA bootstrap 契约收口（2026-08-05）

### 93.1 RED→GREEN 证据

此前 `docs/l-11-android/BUILD.md` 要求手工放置生产 CA，但 bootstrap 始终复制 system-only 主配置，存在“文档称可配置、脚本实际不可配置”的内部阻断。本轮先新增临时仓库夹具测试，旧脚本按预期 RED（4 项失败）；随后做最小实现并扩展输入边界测试，当前 Pester 8/8 通过：

| 契约 | 当前结果 |
|---|---|
| `-ProductionCaPath` + `-ProductionHost` 成对注入 | 复制 ignored `production_ca.pem`，生成 host-scoped main 配置，输出 `CONFIGURED`。 |
| 无参数 | 复制 system-only main 配置，输出 `NOT_PROVIDED`，不创建生产 CA。 |
| 遗留 CA/单参数 | fail-closed，拒绝复用旧证书或半配置。 |
| 多证书/伪造 PEM/URL 或端口主机 | fail-closed；主机仅允许 DNS/IPv4 字符集。 |
| 安全门禁 | 真实工作区 `pwsh -NoProfile -File scripts/bootstrap-android-v539.ps1 -SkipSync` exit `0`，`android_bootstrap_security=PASS`。 |

新增模板为 `docs/l-11-android/network_security_config.production.xml`；debug 的 system+user CA 语义未改变，生产配置不信任 user CA、不允许明文，真实 CA 不进入 Git。

### 93.2 外部边界

本轮没有生成或猜测 CA，当前真实工作区输出 `NOT_PROVIDED`，因此可信生产 HTTPS/真实 fnOS API 仍未验收。飞牛项目服务/实际 API 端口、授权 NAS/SMB、实体 Android/鸿蒙与物理触控、真实账号/素材、弱网/真机性能和 release keystore 继续为外部 BLOCKED；redroid/5554 证据仍只是受控替代。

当前阶段保持 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 94. V88 当前提交后 5554 原生 HTTPS 受控回归（2026-08-05）

### 94.1 当前 APK GREEN 证据

在提交 `a7cd0f4` 后，以 Java 21 `D:\\Dev\\microsoft-jdk-21.0.12\\jdk-21.0.12+8` 和 Android SDK `D:\\Dev\\Android\\sdk` 执行：

```powershell
pwsh -NoProfile -File scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554
```

脚本 exit `0`，当前 APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`：

| 验证项 | 当前结果 |
|---|---|
| 设备身份 | `redroid` / `redroid_x86_64-userdebug`，ADB root；不是实体 Android。 |
| 原生业务链路 | 登录、项目创建、Photo Picker、上传 HTTP `202`、导入 `ready`、素材 UI、追加片段和 480p 导出通过。 |
| P-03 | 100 个有效中线帧样本 p50/p95/p99=`150/226/346ms`；受控替代阈值 p95 `<300ms` 通过，p99 仅记录不升级为真机性能结论。 |
| P-08 | 480p 导出 HTTP `202`、状态 `done`、耗时 `690ms`；ffprobe=`h264 / 854×480 / 30fps / 2s`。 |
| 清理 | `cleanup_ok=True`，应用、密码文件/脚本、相册文件、reverse、证书、后端/代理和临时目录共 10 项全 True。 |

### 94.2 证据边界与阶段结论

本轮只刷新当前提交后的 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE` 证据，没有把 redroid、受控 HTTPS 代理或测试素材升级为实体 Android/鸿蒙、可信生产 HTTPS、授权 NAS/SMB、真实账号/合规素材、弱网或真机性能 PASS。异地组网和 redroid→飞牛 ZeroTier 路径已经确认；飞牛宿主 `192.168.192.159:8080` 仍未监听，`5667` 仍是 fnOS 管理服务，不是项目 API。真实 CA、项目服务部署/实际 API 端口、授权 NAS、实体设备、物理触控、弱网、真机 P-03/P-04/P-08 和 release keystore 继续为外部阻断。

当前阶段保持 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 95. V89 错误详情路径与内部 URL 脱敏收口（2026-08-05）

### 95.1 RED→GREEN 证据

本轮对抗性审核确认导出与 AI 的 `last_error` 可能把宿主机路径、UNC/NAS 共享路径、POSIX 路径或内部 URL 带回已认证客户端。按 RED→最小实现→GREEN 修复：

- `internal/api/helpers.go` 新增 `sanitizeClientError`，对 Windows/UNC/POSIX 路径及 HTTP/SMB/WebSocket URL 统一替换为占位符；服务端日志继续使用原始错误，保留运维诊断能力。
- 导出历史列表、内存状态、DB 恢复状态以及 AI 完整状态、轻量状态、列表和拒绝响应均在客户端边界脱敏；导出/AI 生产错误写入路径同步脱敏，分类逻辑仍使用原始错误。
- 新增路径/URL 单测、导出状态端点回归和 AI 轻量状态回归。以下验证均 exit `0`：

| 验证 | 结果 |
|---|---|
| `go test -tags test ./internal/api -run 'TestSanitizeClientErrorRedactsSensitiveLocations\|TestExportStatusSanitizesLastErrorPaths\|TestGetAIPlanStatusLightweightRedactsLastError' -count=1` | 通过 |
| `go test -tags test ./internal/api -short -count=1 -timeout 300s` | 通过 |
| `go test -tags test ./... -short -count=1 -timeout 360s` | 通过 |
| `go vet -tags test ./...` / `staticcheck -tags test ./...` | 均通过 |

### 95.2 边界与阶段结论

该修复只保护客户端错误详情，不把受控 redroid、替代 HTTPS 或测试素材升级为实体 Android/鸿蒙、物理触控、可信生产 HTTPS、授权 NAS/SMB、真实账号/素材、弱网或真机性能 PASS。当前电脑、飞牛和 redroid 的异地组网及 redroid→飞牛 ZeroTier 直达路径已确认；飞牛应用服务实际 API 端口、可信 CA、SMB 授权、实体设备/真机性能、真实账号/素材、弱网、release keystore 仍为外部 BLOCKED。

当前阶段仍为 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 96. V90 fnOS ZeroTier 应用端口只读预检与外部验收前置条件（2026-08-05）

### 96.1 当前证据

对飞牛 ZeroTier 地址 `192.168.192.159` 只做 TCP/HTTP 只读检查：

| 检查 | 结果 |
|---|---|
| TCP `443/445/5666/5667` | 可达 |
| TCP `3000/5000/8000/8080/8443/8888/9000/9090/10000` | 均未监听 |
| `http://192.168.192.159:5666/` / `https://192.168.192.159:5667/` | HTTP `200`，返回 fnOS 管理页，不是项目 API |
| `https://192.168.192.159:5667/api/health` | HTTP `404`，返回 fnOS HTML |
| SMB acceptance contract / Android bootstrap / native media contract | 均 exit `0`；bootstrap production CA=`NOT_PROVIDED` |

### 96.2 阻断结论

异地组网及 redroid→飞牛 ZeroTier 路径已确认，但飞牛当前没有项目 `8080` 或上述常见应用端口；`5666/5667` 不能作为项目后端。未执行远端写入、管理登录、SMB 读取或猜测凭据。继续需要用户授权部署/确认实际项目 API 端口、提供可信 CA、SMB 授权和真实外部设备/发布签名。

当前仍为 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 97. V91 当前 5554 回归与 Docker/fnOS 运行环境阻断复核（2026-08-06）

### 97.1 5554 当前源码受控证据

执行 `scripts/redroid-native-https-v539.ps1 -Serial 192.168.192.159:5554`，脚本 exit `0`，当前 APK SHA-256=`D75A1D46261834CD39F750E9C2CC12F1450574A8EDB0686ED0964DF7B7A998A0`：

| 验证项 | 结果 |
|---|---|
| 原生链路 | 登录、项目、Photo Picker、上传/导入 HTTP `202`→`ready`、素材 UI、追加片段、480p 导出通过 |
| P-03 | 100 个样本 p50/p95/p99=`126/150/153ms` |
| P-08 | 导出 `712ms`；ffprobe=`h264 / 854×480 / 30fps / 2s` |
| 清理 | 10/10 全 True，包含应用、密码文件/脚本、相册文件、证书、后端/代理和临时目录 |

证据等级仍为 `CONTROLLED_HTTPS_REDROID_SUBSTITUTE`，不能替代实体 Android/鸿蒙、物理触控、可信生产 HTTPS、授权 NAS/SMB 或真机性能。

### 97.2 当前运行环境阻断

当前电脑到飞牛 `192.168.192.159` 的 `443/445/5666/5667` 可达，项目常见端口 `3000/5000/8000/8080/8443/8888/9000/9090/10000` 未提供连接；`5666/5667` 仍是 fnOS 管理页。与此同时，Docker CLI 的 `docker version`、`docker context ls`、`docker compose ps --all` 均超时，`127.0.0.1:8080` 由 Docker Desktop 占用但 HTTP 请求超时，当前本机 Docker 运行时不能作为项目服务验收证据。

该项是本机 Docker Desktop 运行环境阻断，不是应用代码通过；项目服务实际部署/API 端口、可信 CA、SMB 授权、实体设备、真实账号/素材、弱网、真机性能和 release keystore 仍为外部阻断。未执行 Docker Desktop 重启、飞牛管理登录、远端写入或 SMB 读取。

当前仍为 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 98. V92 软件门禁复核与 Docker 服务权限阻断（2026-08-06）

### 98.1 当前软件证据

本轮未修改生产代码，针对当前 HEAD 重新执行：

| 验证 | 结果 |
|---|---|
| `go test -tags test ./... -short -count=1 -timeout 360s` | exit `0`，`internal/api` `47.968s`，其余包通过 |
| `go vet -tags test ./...` | exit `0` |
| `staticcheck -tags test ./...` | exit `0` |
| `web` Vitest | `43` 文件、`897` 测试通过 |
| `web` `tsc -b --pretty false` / `npm run build` | 均 exit `0` |

工作区无代码或构建产物漂移，仅保留既有两个未跟踪生成物；CodeGraph 仍为 197 文件、3381 节点、8177 边且 up to date。

### 98.2 Docker 权限阻断

只读检查显示 `com.docker.service` 状态为 `Stopped`。尝试以当前会话启动服务失败：`Cannot open 'com.docker.service' service on computer '.'`，因此没有获得 Docker 引擎恢复权限；未停止或删除容器、镜像、卷或数据。Docker CLI 和项目 `127.0.0.1:8080` 仍不能提供运行时验收证据。

该阻断需要具备本机服务权限的用户恢复 Docker Desktop 后再继续 compose/API 冒烟；它不代表 Go、前端或 APK 代码失败。外部项目服务部署/API 端口、可信 CA、SMB 授权、实体设备、真机性能和 release keystore 继续保持 `BLOCKED`。

当前仍为 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。

## 99. V93 Docker compose 构建与可选端口 API 冒烟（2026-08-06）

### 99.1 构建与运行证据

Docker Desktop 重启后重新执行：

```powershell
docker compose -f docker-compose.yml -f docker-compose.local.yml build app
$env:APP_HOST_PORT = "18080"
docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --no-build
```

结果均为 exit `0`；镜像 `new_docket_cut-app` 构建完成，compose 服务映射 `18080→8080`。新增 `.dockerignore` 后构建上下文传输约 `276MB`，未再包含依赖目录、Android 缓存、媒体和历史证据。

### 99.2 API 冒烟与清理

在 compose 容器内执行真实 HTTP API 冒烟：

| 步骤 | 结果 |
|---|---|
| `GET /health` | HTTP `200`，`{"ok":true}` |
| `POST /api/login`（admin/admin） | HTTP `200` |
| `POST /api/projects` | HTTP `200`，创建项目 ID `108` |
| `GET /api/projects` | HTTP `200`，列表可见 |
| `DELETE /api/projects/108` | HTTP `200` |
| `docker compose down --remove-orphans` | exit `0`，仅移除当前项目容器/网络 |

默认 `8080` 仍保持兼容；若被其他服务占用，可通过 `APP_HOST_PORT` 指定宿主端口，不需要停止无关容器。飞牛项目 API、可信 CA、授权 SMB/NAS、实体设备、真机性能和 release keystore 仍为外部阻断。

当前仍为 `READY_FOR_EXTERNAL_ACCEPTANCE_WITH_EXTERNAL_BLOCKERS`，不是 `READY_FOR_DELIVERY`。
