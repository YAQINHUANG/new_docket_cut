# Agent 提示词 — v5.38：5 维度对抗性深度复审（第 26 轮，v5.20-v5.37.1 累积改动）+ 真机浏览器回归测试 + 自动 commit

修订历史:

- V1 (2026-07-27): 创建 v5.38 累积改动复审、需求/UI 一致性检查与真机浏览器回归任务说明。
- V2 (2026-07-27): 修正审核基线、文件引用、版本/提交计数、浏览器门禁、Go 验收口径与自动提交命令。
- V3 (2026-07-27): 增加提交文件白名单与 Git 失败硬门禁，修正 Markdown 结构及性能/回归审核表述。

> **Supersedes**: `docs/agent-prompt-v5.37.md`（v5.37 + v5.37.1 已完成，HEAD=`e991a9f`）
> **基线 HEAD**: `e991a9f`（v5.37.1）
> **工作流**: `codex-engineering-workflows` / `audit-checklist`（主工作流，5 步）
> **参考文件**: `docs/superpowers/audit-checklist.md` §1-§4
> **需求文档**: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V11

---

## 0. 阶段 0 — Skills（先读再动手）

**agent-workflow**：先读 `using-agent-skills`，再启用 **`codex-engineering-workflows`** + **`audit-checklist`** 方法论（5 步）

必读 Skills：

1. `C:\Users\{user}\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\{user}\.agents\skills\codex-engineering-workflows\SKILL.md`
3. `docs/superpowers/audit-checklist.md`（**主工作流**：5 步执行流程 + 4 维度 checklist + P0 分级策略）
4. `C:\Users\{user}\.claude\skills\doubt-driven-development\SKILL.md`（证伪基调，对抗性审核核心心态）
5. `C:\Users\{user}\.claude\skills\code-review-and-quality\SKILL.md`

基线文件（必读）：

- `AGENTS.md` V134 / `CLAUDE.md` V134 / `CHANGELOG.md` `[v5.37.1]`
- `docs/review-v5.37.1-report.md`（零生产代码变更，纯测试稳定性补丁，5 维度 0 P0 / 0 P1 / 0 P2）
- `docs/review-v5.37-report.md`（v5.37 闭合 P2-V36-TC-1，5 维度 0/0/0）
- `docs/review-v5.36.1-report.md`（v5.36 独立复核，5 项闭合全部 CONFIRMED，0/0/1 P2 已由 v5.37 闭合）
- `docs/review-v5.19-report.md`（**上一轮深度复审，第 25 轮**，0 P0 / 2 P1 / 20 P2，均已在 v5.20-v5.24 闭合）
- `docs/superpowers/audit-checklist.md` §1-§4（4 维度 22 项 checklist + P0 分级策略 + 5 步执行流程）

**勿** 重新审核 v5.20-v5.37.1 已闭合的 P0/P1/P2 项（除非发现新的关联问题）。
**勿** 提交 `cookies.txt` / `docs/test-results-*.txt` / `_commit_msg_*.txt`。
**勿** push；**勿** 向 5555 推 APK；**勿** 改动 tag。

---

## 一、任务背景

### 1.1 累积改动范围

v5.19（HEAD=`6614ca7`）是上一轮 4 维度对抗性深度复审（第 25 轮），其发现的 2 P1 + 20 P2 已在 v5.20-v5.24 全部闭合。此后到 v5.37.1 共累积 **30 个提交（CHANGELOG 20 个版本条目）**，尚未做新一轮深度复审：

| 版本段 | 主线改动 | 风险维度 |
|--------|---------|---------|
| v5.20-v5.22 | AI 计划异步任务化（generateAIPlanHandler 202 + 后台 goroutine + 轮询 + AbortController）+ P2 收尾 + 文档对齐 | 安全（错误日志脱敏）/ 正确性（goroutine panic 兜底）/ 性能（首帧 <1s） |
| v5.23-v5.29 | P2 defer 收尾（selftest.sh 健壮性 / ai_plan_shutdown_test 状态机 / EditorPage 错误文案断言） | 测试覆盖（边界盲区）/ 正确性（错误处理一致性） |
| v5.30-v5.31 | UX 打磨（UI 文案中文化 23 处 + 错误提示优化 7 个组件约 45 处 catch 块） | 文档/UI 一致性（API 枚举值不变）/ 测试覆盖（断言同步中文化） |
| v5.32 | test:stress 跨平台脚本 + 文档漂移修正 | 测试覆盖（stress 可重复执行） |
| v5.33 | 深色模式 + 无障碍增强（CSS 变量体系 + ThemeToggle + FOUC 防闪烁 + 13 组件硬编码色迁移 + 全局 button 44px + :focus-visible） | 性能（CSS 变量切换重绘不重排）/ 正确性（旧 Safari 降级）/ 测试覆盖（FOUC/E2E 键盘/对比度自动化） |
| v5.34 | 真机浏览器回归（TC-1 FOUC / TC-2 Tab 导航 / TC-3 WCAG AA 对比度） | 测试覆盖（spec 验收标准 A11Y-5/A11Y-TC-3 实际验证） |
| v5.35 | CSP nonce 占位 + 数据可视化色变量化 + 密集工具栏响应式 | 安全（CSP 部署约束）/ 正确性（双源维护）/ 性能（CSS 变量查找 O(1)） |
| v5.36 | CSP nonce 后端注入（CSPNonceInjector 中间件）+ container query + 双源校验脚本 | 安全（per-request nonce 唯一性）/ 正确性（CSS Containment Module Level 3 限制）/ 性能（CSP nonce 注入 <1ms） |
| v5.37-v5.37.1 | StoragePanel 测试稳定性修复（per-test 30s + per-call waitFor 10s 双保险） | 测试覆盖（flake 闭合验证方法） |

### 1.2 风险假设（须以实测数据验证，不臆断）

基于 audit-checklist §1.1 第一性原理「发现尚未发现的问题」，本轮重点关注**跨切片累积的系统性问题**：

1. **AI 异步任务化的边界**：v5.20 引入后台 goroutine + 轮询 + AbortController，v5.21 增加 generating 守卫 + 轻量 status 端点，v5.22 增加 shutdownCtx 跟踪 — 累积改动是否在**取消时机 / panic 路径 / DB 状态机一致性**上留有缝隙？
2. **CSP nonce 注入的真实有效性**：v5.35 前端添加占位符 + v5.36 后端注入真实 nonce — 累积改动是否在**SPA 路由 / 错误页 / WebSocket 升级**路径上绕过 nonce 注入？
3. **CSS 变量体系的降级路径**：v5.33 引入 14 个 CSS 变量 + ThemeToggle 三态 + FOUC 防闪烁 + v5.35 数据可视化色变量化 + v5.36 container query — 累积改动是否在**旧 Safari / localStorage 禁用 / 系统主题切换竞态**下出现视觉异常？
4. **测试稳定性的副作用**：v5.37 per-test timeout 30000ms + v5.37.1 per-call waitFor 10000ms — 是否**掩盖了其他测试的真实性能问题**（例如 mock 异常缓慢完成被 timeout 容忍）？
5. **错误处理一致性**：v5.31 7 个组件约 45 处 catch 块统一 formatError — 是否有**遗漏的 catch 块未走 formatError** 或 **rawError 在生产环境泄露**？
6. **PWA 缓存版本号同步**：v5.36 sw.js `CACHE_NAME = v5.36-pwa-20260727` + pwa.test.ts `currentVersion = 36` + allowedPrefixes 覆盖 v5.32-v5.36 — v5.37/v5.37.1 零生产代码变更所以沿用，但**allowedPrefixes 是否仍能匹配未来 v5.38+ 的缓存版本号**？
7. **跨切片资源归属校验**：v5.20-v5.22 新增 ai_plans 端点 + v5.27-v5.29 测试覆盖补全 — 是否有**新增端点漏加 projectBelongsToUser** 或 **resourceBelongsToUser 类守卫**？

### 1.3 范围矩阵

| 范围 | 包含 | 排除 |
|------|------|------|
| 代码改动 | `cmd/server/main.go` / `internal/api/*.go` / `internal/llm/*.go` / `internal/ai/*.go` / `internal/store/*.go` / `web/src/*.tsx` / `web/src/*.ts` / `web/src/app.css` / `web/index.html` / `web/public/sw.js` | `web/src/*.test.tsx`（测试代码改动由测试覆盖维度审查）/ `docs/*`（文档由文档/UI 一致性维度审查） |
| 文档 | `AGENTS.md` / `CLAUDE.md` / `CHANGELOG.md` / `docs/superpowers/specs/*` / `docs/superpowers/plans/*` / `docs/review-v5.*-report.md` | 历史归档（V4-42 ~ V4-53） |
| 跨切片累积 | v5.20-v5.37.1 累积改动（30 个提交，CHANGELOG 20 个版本条目） | v5.19 之前已闭合项（除非发现新关联问题） |

## 二、目标

1. **5 维度对抗性深度复审**：按 `audit-checklist.md` §1-§4 方法论，对 v5.20-v5.37.1 累积改动执行 5 维度（安全 / 正确性 / 性能 / 测试覆盖 / 文档/UI 一致性）跨切片累积扫描
2. **发现新问题**：识别 v5.19 之后累积引入的 P0/P1/P2 问题（**不**重新审核已闭合项，除非发现新关联）
3. **就地修复 P1**：所有 P1 必须在本轮修复；P0 按分级策略处理（< 20 行就地修复，≥ 20 行或需架构改动 defer 到下一版本并在主报告中标注）
4. **登记 P2**：defer 的 P2 登记到下一版本计划，标注维度 + 优先级 + 建议修复路径
5. **真机浏览器回归测试**：回归验证 v5.36/v5.37 已闭合项不回归（7 项核心用例）
6. **全量测试通过 + 自动 commit**

## 三、非目标

- 真机性能基线补全（P-03 scrub p95 / P-04 时间线 <16ms / P-08 导出耗时，需真实素材 + 真机环境，agent 无法自主完成）
- L-11 APK 真机构建（需用户本机 JDK/Android Studio）
- 华为鸿蒙端到端验收（需鸿蒙 4.0 设备访问）
- resume / 动态超时 / 仅失败筛选（用户明确锁定 No-Go）
- 提交 cookies.txt / docs/test-results-*.txt / *commit_msg**.txt
- 向 5555 推送 apk 安装
- push tag
- 重新审核 v5.20-v5.37.1 已闭合 P0/P1/P2 项（除非发现新的关联问题）
- v5.19 之前的归档报告（V4-42 ~ V4-53）
- 大规模重构 / 新增产品功能 / 后端 API 变更
- 重写测试结构（仅修复发现的 P1，不重构）

## 四、工作流（audit-checklist 5 步 + codex-engineering-workflows 6 阶段）

### 通用门禁

1. 先读取 `AGENTS.md` V134 + `CLAUDE.md` V134 + v5.37.1 报告 + v5.19 报告 + audit-checklist，再检查代码
2. 先建立最小有效基线（v5.37.1 5 维度 0/0/0）；区分既有问题与本次问题
3. 未明确范围、验收标准、非目标前，不修改代码
4. 行为变更采用 RED → GREEN → REFACTOR；先看到测试按预期失败
5. 保持最小改动，不混入无关清理，不削弱测试，不隐藏错误
6. 外部框架行为必须查权威来源（Vitest 4 文档 / React 18 文档 / CSP3 规范 / CSS Containment Module Level 3）
7. 只有任务、文件、状态和契约彼此独立时才并行；共享代码禁止并行修改
8. 未经明确授权，不执行生产、凭证、破坏性或不可逆操作
9. 完成报告必须列出文件、行为、测试、实际命令、结果、风险和回滚方法

### 阶段 1：确定范围（确定审核边界 + 基线）

读取以下文件确认审核范围与基线：

- `docs/review-v5.37.1-report.md`（v5.37.1 完整闭合状态，5 维度 0/0/0）
- `docs/review-v5.19-report.md`（上一轮深度复审基线，0 P0 / 2 P1 / 20 P2 均已闭合）
- `docs/superpowers/audit-checklist.md` §1-§4（方法论 + checklist + P0 分级策略）
- `git log 6614ca7..e991a9f --oneline`（v5.19 → v5.37.1 累积清单，预期 30 个提交）
- `git diff --stat 6614ca7..e991a9f`（累积文件改动统计，识别热点文件）
- `web/public/sw.js`（CACHE_NAME = v5.36-pwa-20260727，验证是否同步）
- `web/src/pwa.test.ts`（currentVersion = 36，allowedPrefixes 覆盖范围）
- `web/src/StoragePanel.test.tsx`（v5.37.1 双保险策略是否仍有效）
- `internal/api/csp_nonce.go`（CSPNonceInjector 实现）
- AI 异步任务化核心：`internal/api/api.go`（生成与后台执行）、
  `internal/store/store.go`（状态持久化）、`cmd/server/main.go`（启动恢复与关闭等待）
- `web/src/EditorPage.tsx`（前端轮询 + AbortController + 主题切换集成点）

### 阶段 2：结构化审核（5 维度分批并行 subagent）

按 audit-checklist §4 分五个维度审核。当前 4 个并发槽由主代理占 1 个，子代理最多 3 个并行；
先并行 3 个维度，完成后复用槽位审核其余 2 个维度，每个维度独立输出报告：

#### 2.1 安全维度（audit-checklist §2.1 5 项）

执行 subagent，重点关注 v5.20-v5.37.1 累积改动：

- **路径穿越**：v5.20+ 新增 ai_plans 端点（`/api/projects/:id/ai-plans/:planId` / `/api/projects/:id/ai-plans/:pid/status` / `/api/storage/cleanup-ai-plans`）+ v5.27 export cancel 端点 — 是否有 `filepath.Join(userInput, ...)` 前置 `startsWithDotDot`？
- **密钥泄露**：grep `password|secret|token|api_key|nonce` 扫描 v5.20+ 新增代码与文档；重点检查 AI 计划错误日志是否泄露 LLM 响应内容
- **CSRF**：所有 POST/PUT/DELETE 验证 `credentials: "include"` + session cookie；重点检查 v5.20+ 新增端点
- **注入**：SQL 查询使用 `?` 参数化（grep `fmt.Sprintf.*SELECT|INSERT|UPDATE|DELETE` in `internal/store/*.go`）；重点检查 v5.20+ 新增 `CreateAIPlanWithStatus` / `UpdateAIPlanResult` / `RecoverStaleGeneratingPlans` / `CountActiveGeneratingPlans` / `CleanupOldAIPlans`
- **权限边界**：每个资源访问前 `projectBelongsToUser` / `exportBelongsToUser` 类守卫；重点检查 v5.20+ 新增 ai_plans 端点 + v5.27 ai_plan_status_endpoint + v5.21 cleanup-ai-plans
- **CSP nonce 注入完整性**（v5.36 新增关注点）：CSPNonceInjector 是否拦截所有 HTML 入口路径？SPA 路由刷新（例如 `/projects/123` 直接访问）是否会绕过 nonce 注入？错误页（404 / 500）是否返回带 nonce 的 CSP 头部？WebSocket 升级请求是否被错误拦截？
- **CSP nonce 复用风险**：per-request nonce 唯一性已验证，但 `Cache-Control: no-cache` 是否在所有代理层（Nginx / CDN / 浏览器）生效？

#### 2.2 正确性维度（audit-checklist §2.2 7 项）

执行 subagent，重点关注跨切片累积扫描：

- **错误处理一致性**：v5.31 formatError 统一 7 个组件约 45 处 catch 块 — 扫描是否有**遗漏的 catch 块未走 formatError**？是否有 rawError 在生产环境泄露？重点扫描 `web/src/*.tsx` 与 `web/src/*.ts`
- **孤儿状态**：v5.20 generateAIPlanHandler 预创建记录 + 后台 goroutine — 若 goroutine 启动前 panic，预创建记录是否留在 `generating` 状态？v5.21 `RecoverStaleGeneratingPlans` 启动期恢复是否覆盖所有 panic 路径？
- **竞态**：v5.20 `aiPlanWg sync.WaitGroup` + v5.21 `shutdownCtx` + v5.22 跟踪 — `cancelled` / `closed` 标志是否 atomic 或 mutex 保护？`AbortController.abort()` 与 goroutine 完成的时序关系？
- **边界条件**：纯函数（`exportDims` / `fitScale` / `startsWithDotDot` / `ensureDir` / `truncateForLog` / `countShutdownCtxAndUpdateCalls`）是否覆盖 0 / 负数 / 异常输入 / 空字符串 / NaN / MAX_SAFE_INTEGER？重点检查 v5.24+ 新增纯函数
- **跨平台**：路径处理用 `os.PathSeparator` / `filepath.Join`；重点检查 v5.20+ 新增 `CleanupOldAIPlans` 批量删除 + `cleanupSourceFiles` 5 磁盘路径
- **资源泄漏**：`defer cancel()` / `defer file.Close()` / `defer os.RemoveAll(tmpDir)`；重点检查 v5.20+ 后台 goroutine 的 `defer recover()` + v5.21 轻量 status 端点的 `Cache-Control: no-store` 是否阻止中间件缓存
- **panic 兜底**：goroutine 内 `defer recover()` + 失败状态写入 DB；重点检查 v5.20 `runAIPlanGeneration` 4 条路径（正常 / panic / marshal 失败 / shutdownCtx 取消）的 defer recover 一致性

#### 2.3 性能维度（audit-checklist §2.3 4 项）

执行 subagent，重点关注累积性能影响：

- **主线程**：耗时操作移到 goroutine 或 Web Worker；重点检查 v5.20 generateAIPlanHandler 是否仍有同步阻塞（参考 P-03 首帧 <1s）？v5.36 CSPNonceInjector 是否在主请求路径同步执行 IO？
- **内存**：大对象用完即释放；Canvas / WebSocket 显式 cleanup；重点检查 v5.20 AbortController 三重保护是否在 unmount 时正确释放，以及 ActionSummaryPanel / PreviewPlayer / Timeline 的 ResizeObserver 是否 disconnect
- **重渲染**：React 组件 memoize；useCallback/useMemo 高频回调；重点检查 v5.30-v5.31 UX 打磨引入的 23 处文案变更 + 45 处 catch 块是否引入不必要的 re-render？v5.33 13 个组件硬编码色迁移到 CSS 变量是否引入额外的 style prop 变化？
- **缓存**：PWA `CACHE_NAME` 与版本号同步；HTTP `Cache-Control` 合理；重点检查 v5.36 `CACHE_NAME = v5.36-pwa-20260727` 是否需要升级到 v5.38-pwa-20260727（v5.37/v5.37.1 零生产代码变更所以沿用，但本轮如有生产代码改动需要升级）？v5.21 轻量 status 端点 `Cache-Control: no-store` 是否被中间件覆盖？

#### 2.4 测试覆盖维度（audit-checklist §2.4 6 项）

执行 subagent，重点关注 v5.37/v5.37.1 测试稳定性修复的副作用：

- **边界**：纯函数测试 0/负数/异常/NaN/MAX_SAFE_INTEGER；重点检查 v5.20+ 新增纯函数 `truncateForLog` / `countShutdownCtxAndUpdateCalls` / `RecoverStaleGeneratingPlans` 是否有配套边界测试
- **mock 假阳性**：测试断言强度足够区分「真正阻止」与「自然隔离」；重点检查 v5.20+ ai_plan_shutdown_test 的 mock 是否过度宽松
- **断言强度**：调用次数与关键参数是互补维度；重点扫描新增测试是否同时防住重复调用和错误参数
- **cleanup 验证**：`not.toHaveBeenCalled` 验证未触发的副作用；重点检查 v5.20 AbortController unmount 测试是否验证 `aiPlanAbortRef.current.abort()` 被调用
- **跨平台**：测试用 `os.PathSeparator` 构造路径；重点检查 v5.27 `CleanupOldAIPlans` 批量删除测试是否跨平台
- **回归**：每个 P1 修复配套一个回归测试；重点检查 v5.20-v5.37.1 修复的 P1 是否都有配套回归测试
- **【v5.37.1 副作用专项】**：v5.37 per-test timeout 30000ms + v5.37.1 per-call waitFor 10000ms 是否**掩盖了其他测试的真实性能问题**？验证方法：对比单文件运行 vs 全量套件运行的耗时差异，识别是否有其他测试在单文件运行时快、全量套件运行时慢（潜在的 flake）

#### 2.5 文档/UI 一致性维度

执行 subagent，重点关注文档与实现的一致性：

- **AGENTS.md / CLAUDE.md / CHANGELOG.md / 路线图**：V134 / `[v5.37.1]` / V73 是否与实际改动一致？是否有 over-claim / under-claim？
- **需求文档**：`docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V11 是否反映 v5.20+ 的 AI 异步任务化 + CSP nonce 注入 + container query 改进？
- **6 Tab 模型完整性**：`web/src/EditorPage.tsx` 第 188 行 `type TabKey = 'cut' | 'move' | 'props' | 'ai' | 'src' | 'export'` 是否仍与需求 V11 一致？
- **代码-文档一致性**：v5.20+ 5 份分维度报告（security / correctness / performance / test-coverage / docs-ui-drift）的闭合声明是否与实际代码一致？
- **注释 rationale 清晰**：v5.37.1 双保险策略注释是否清晰说明 P2-V36-TC-1 ID + 原因 + v5.37.1 出处？
- **PWA 版本号同步**：`web/public/sw.js` `CACHE_NAME` = `v5.36-pwa-20260727` + `web/src/pwa.test.ts` `currentVersion = 36` + `allowedPrefixes` 覆盖 v5.32-v5.36 — 若本轮有生产代码改动，是否需要升级到 v5.38-pwa-20260727？
- **真机浏览器测试结果与文档一致**：v5.36/v5.37 真机浏览器测试报告（7/7 PASS）是否与文档声明一致？

### 阶段 3：分级问题（汇总去重 + P0/P1/P2 标注）

按 audit-checklist §4 执行流程步骤 2-3：

1. **汇总去重**：合并 5 份 subagent 报告，去重同一问题被多维度标记的情况
2. **分级标注**：P0/P1/P2 + 处理建议（就地修复 / defer / 不修复理由）
3. **P0 分级策略**（audit-checklist §3）：
   - P0 且 < 20 行：就地修复，阻塞 commit
   - P0 且 ≥ 20 行或需架构改动：defer 到下一版本，主报告中标注已知 P0 + 计划修复版本
   - 修复引入新 P1/P2：不阻塞 commit，登记到下一版本

### 阶段 4：系统化调试 + 回归修复 TDD

按 audit-checklist §4 执行流程步骤 4「修复 P1」+ codex-engineering-workflows 阶段 4-5：

1. **P1 修复**：所有 P1 必须在本轮修复；采用 RED → GREEN → REFACTOR
   - **RED**：为每个 P1 编写失败测试（或复现脚本）
   - **GREEN**：应用最小修复使测试通过
   - **REFACTOR**：验证修复未引入新问题，未削弱断言强度
2. **P0 分级处理**：按 §3 策略处理 P0
3. **P2 登记**：defer 的 P2 登记到 `docs/review-v5.38-report.md` §6.1，标注维度 + 优先级 + 建议修复路径

### 阶段 5：重新审核 + 真机浏览器测试 + 全量验证 + 自动 commit

按 audit-checklist §4 执行流程步骤 5「登记 P2」+ codex-engineering-workflows 阶段 6：

1. **重新审核**：对 P1 修复后的代码做一轮快速复审，确认未引入新问题
2. **真机浏览器回归测试**：见 §五
3. **全量验证**：见 §六
4. **5 维度对抗审核报告**：5 份分维度报告齐全（含本轮发现 + 闭合状态）
5. **文档同步**：见 §八
6. **自动 commit**：见 §九

## 五、真机浏览器测试方案

### 5.1 测试环境

- Go server：`go run ./cmd/server` 直接运行，端口 8080（或 Docker 容器 `new_docket_cut-app-1`）
- 浏览器：Chromium（本地真实浏览器，Playwright）
- 访问地址：`http://localhost:8080`
- 测试账号：admin / admin
- 测试脚本：`web/scripts/browser-smoke-v538.mjs`（基于 v5.37 脚本，回归验证 v5.36/v5.37 已闭合项不回归）

### 5.2 测试用例（回归验证 v5.36/v5.37 已闭合项 + 本轮新修复项）

| # | 用例 | 验证目标 | 来源 |
|---|------|---------|------|
| 1 | S-5-后续-1 CSP nonce | 根路径 3 次请求 nonce 全部唯一 + CSP 头部存在 | v5.36 |
| 2 | C-8/D-8 数据可视化色 | 深色/浅色模式 6 个 `--color-viz-*` 变量值跨主题一致 | v5.36 |
| 3 | C-9 密集工具栏响应式 | 移动端 375px `--toolbar-min-h = "44px"` / 桌面端 1024px `:root = "30px"` | v5.36 |
| 4 | CQ-1 container query | `.phone` 容器宽度 384px < 768px，后代 `--toolbar-min-h = "44px"`，`:root = "30px"` | v5.36 |
| 5 | TC-1 FOUC 回归 | 3 轮硬刷新 `dataset.theme === "dark"` + body 背景色 `rgb(17,17,17)` | v5.34 |
| 6 | TC-3 WCAG AA 回归 | 6 组文本对比度全部 ≥4.5:1 | v5.34 |
| 7 | 深色模式功能回归 | 4 步状态机 + localStorage 持久化 + 系统跟随 | v5.33 |
| 8 | 【新增】CSP nonce SPA 路由完整性 | 直接访问 `/projects/123` / `/exports` 等子路径，CSP 头部仍带 nonce | 本轮新关注点 |
| 9 | 【新增】CSP nonce 错误页 | 访问不存在的路径（404）/ 触发 500，CSP 头部是否仍带 nonce？ | 本轮新关注点 |
| 10+ | 本轮新修复项的回归测试 | 若发生行为修复则逐项新增；零修复时不增加 | 本轮 |

### 5.3 测试工具

使用 **Playwright** 执行真机浏览器测试（沿用 v5.36/v5.37 模式）：

```javascript
// web/scripts/browser-smoke-v538.mjs
// 基于 browser-smoke-v537.mjs 扩展，回归验证 v5.36/v5.37 已闭合项 + 本轮新修复项
```

**若 Playwright 不可用**：降级为手动浏览器测试 + 截图记录。

## 六、全量验证

```powershell
# Go 测试
go test -tags test ./... -short -timeout 300s

# 前端测试（连续运行 3 次验证 v5.37.1 双保险策略仍有效）
cd web
npx vitest run
npx vitest run
npx vitest run

# 类型检查
npx tsc --noEmit

# 构建
npx vite build

# 压力测试
npm run test:stress

# 双源维护校验（v5.36 引入，回归验证）
npm run verify:viz-colors
```

**验收标准**：

- Go 14 个有测试包全量命令 exit 0；若出现 Windows 文件锁 flake，定向复跑仅用于分类，不能替代全量门禁
- Vitest 全绿（基线 843）+ **连续 3 次运行 0 次 v5.13-7 超时失败**（验证 v5.37.1 双保险策略仍有效）
- tsc 0 错误
- vite build 成功
- test:stress 10/10 PASS
- verify:viz-colors exit 0

## 七、5 维度对抗审核

输出 5 份分维度报告（**重点：本轮发现的 NEW 问题 + 闭合状态**）：

- `docs/review-v5.38-adversarial-security.md`（含 CSP nonce 注入完整性专项 + 权限边界扫描）
- `docs/review-v5.38-adversarial-correctness.md`（含 AI 异步任务化边界 + 错误处理一致性扫描）
- `docs/review-v5.38-adversarial-performance.md`（含累积性能影响 + PWA 缓存版本号同步检查）
- `docs/review-v5.38-adversarial-test-coverage.md`（含 v5.37.1 副作用专项 + 断言强度审计）
- `docs/review-v5.38-adversarial-docs-ui-drift.md`（含 6 Tab 完整性 + over-claim/under-claim 检查）

## 八、文档同步

1. `CHANGELOG.md`：新增 `[v5.38]` 条目
2. `AGENTS.md`：新增 V135 条目
3. `CLAUDE.md`：新增 V135 条目
4. `docs/superpowers/plans/README.md`：新增 V74 条目
5. `docs/review-v5.38-report.md`：主报告闭环（含本轮发现 + 闭合状态 + defer P2 登记 §6.1）
6. 更新 v5.19 报告（标注「第 26 轮深度复审已在 v5.38 完成」）
7. **PWA sw.js / pwa.test.ts 升级**（仅在有生产代码改动时）：
   - `web/public/sw.js` `CACHE_NAME` 升级到 `v5.38-pwa-20260727`（仅在本轮修复涉及生产代码改动时）
   - `web/src/pwa.test.ts` `currentVersion` 升级到 38 + `allowedPrefixes` 追加 `v5.38-pwa-`
   - 若本轮零生产代码改动（仅测试/文档修复）：PWA 沿用 v5.36-pwa-20260727 + currentVersion 沿用 36

## 九、自动 commit

**真机浏览器测试全部通过 + 全量自动化测试通过 + 5 维度对抗审核报告齐全后，自动执行 commit**（无需用户确认）：

```powershell
# 固定允许清单；本轮实际修复的源码与测试必须在执行前逐项加入 $repairFiles
$standardFiles = @(
  "AGENTS.md",
  "CLAUDE.md",
  "CHANGELOG.md",
  "docs/agent-prompt-v5.39.md",
  "docs/review-v5.19-report.md",
  "docs/review-v5.38-adversarial-correctness.md",
  "docs/review-v5.38-adversarial-docs-ui-drift.md",
  "docs/review-v5.38-adversarial-performance.md",
  "docs/review-v5.38-adversarial-security.md",
  "docs/review-v5.38-adversarial-test-coverage.md",
  "docs/review-v5.38-report.md",
  "docs/superpowers/plans/README.md",
  "web/public/sw.js",
  "web/scripts/browser-smoke-v538.mjs",
  "web/src/pwa.test.ts"
)
$standardPrefixes = @("docs/test-results-browser-v538/")
$repairFiles = @(
  # 示例："internal/api/api.go"；按本轮实际修复逐项填写，零修复时保持为空
)

$trackedChanges = @(git diff --name-only)
$stagedChanges = @(git diff --cached --name-only)
$untrackedChanges = @(git ls-files --others --exclude-standard)
$candidateChanges = @($trackedChanges + $stagedChanges + $untrackedChanges) |
  Sort-Object -Unique

function Test-V538AllowedPath([string]$path) {
  if ($path -in $standardFiles -or $path -in $repairFiles) {
    return $true
  }
  foreach ($prefix in $standardPrefixes) {
    if ($path.StartsWith($prefix, [System.StringComparison]::OrdinalIgnoreCase)) {
      return $true
    }
  }
  return $false
}

$unexpectedPaths = @($candidateChanges | Where-Object { -not (Test-V538AllowedPath $_) })
if ($unexpectedPaths.Count -gt 0) {
  throw "发现未获准纳入 v5.38 的路径：$($unexpectedPaths -join ', ')"
}
if ($candidateChanges.Count -eq 0) {
  throw "没有可提交的 v5.38 文件"
}

git add -- $candidateChanges
if ($LASTEXITCODE -ne 0) {
  throw "git add 失败"
}

git diff --cached --check
if ($LASTEXITCODE -ne 0) {
  throw "暂存区空白检查失败"
}

$stagedAfterAdd = @(git diff --cached --name-only)
$unexpectedStaged = @($stagedAfterAdd | Where-Object { -not (Test-V538AllowedPath $_) })
if ($unexpectedStaged.Count -gt 0) {
  throw "暂存区含未获准路径：$($unexpectedStaged -join ', ')"
}
$missingStaged = @($candidateChanges | Where-Object { $_ -notin $stagedAfterAdd })
if ($missingStaged.Count -gt 0) {
  throw "以下变更未成功暂存：$($missingStaged -join ', ')"
}

git commit `
  -m "v5.38: 第 26 轮五维对抗复审与真机回归" `
  -m "审核 v5.20-v5.37.1 的 30 个累积提交，记录并闭合本轮发现，完成需求/UI 一致性检查与全量验证。"
if ($LASTEXITCODE -ne 0) {
  throw "git commit 失败"
}
```

提交信息格式：

```text
v5.38: 5 维度对抗性深度复审（第 26 轮，v5.20-v5.37.1 累积改动）+ 真机浏览器回归测试 + 自动 commit

依据 docs/agent-prompt-v5.38.md，使用 audit-checklist 5 步 + codex-engineering-workflows 6 阶段工作流实施。
范围：v5.20-v5.37.1 累积改动（30 个提交、CHANGELOG 20 个版本条目，含 AI 异步任务化 + P2 收尾 + UX 打磨 + 测试稳定性修复）。

阶段 1-2 范围确认 + 5 维度分批并行 subagent 审核：[发现 X 项 NEW 问题]
阶段 3 分级：[P0: X / P1: X / P2: X]
阶段 4 系统化调试 + 回归修复 TDD：[就地修复 X 项 P1 / P0 分级处理 / P2 登记]
阶段 5 重新审核 + 真机浏览器测试：[9+N/9+N PASS] + 全量验证 [Go 14 个有测试包 / Vitest 843 / tsc / build / stress / verify:viz-colors]
5 维度对抗审核：[0/0/X]
文档同步：CHANGELOG [v5.38] + AGENTS/CLAUDE V135 + 路线图 V74 + 主报告 + v5.19 报告更新。
```

## 十、设计约束

- **零新增产品功能**：本阶段仅做深度审核 + P1 修复，不新增功能
- **最小改动**：仅修复发现的 P1（必要时含 P0），不重构测试结构，不削弱断言强度
- **不掩盖真实 bug**：P1 修复必须配套回归测试，验证修复后业务逻辑仍正确
- **证据留存**：5 份分维度报告齐全 + 真机浏览器测试 JSON + 截图 + 全量测试输出
- **代码风格**：注释中文，用户文案中文，标识符英文
- **保持既有代码模式**：useRef race protection / mountedRef unmount guard / online/offline guard / exportingRef
- **P0 分级策略**：严格遵守 audit-checklist §3，避免阻塞 commit
- **不重新审核已闭合项**：v5.20-v5.37.1 已闭合的 P0/P1/P2 不重新审核，除非发现新的关联问题

## 十一、风险与回滚

| 风险 | 概率 | 影响 | 缓解 |
|------|------|------|------|
| 深度审核发现 P0 阻塞 commit | 低 | 高 | 按 audit-checklist §3 P0 分级策略处理：< 20 行就地修复，≥ 20 行 defer + 标注 |
| P1 修复引入新 P1/P2 | 中 | 中 | RED → GREEN → REFACTOR + 修复后重新审核 + 回归测试 |
| P1 修复削弱断言强度 | 低 | 高 | 不删除断言、不放宽期望值、不跳过测试；GREEN 后人工核对测试逻辑 |
| 真机浏览器回归发现 v5.36/v5.37 已闭合项回归 | 低 | 高 | 保持最小改动以降低回归概率，并以完整浏览器回归验证；失败时 `git revert <v5.38 commit hash>` |
| v5.37.1 双保险策略失效（v5.13-7 仍 flake） | 低 | 中 | 连续 3 次 vitest run 验证；若失效，升级到路径 B（describe.configure）或路径 C（global testTimeout） |
| 5 维度 subagent 报告 over-claim / under-claim | 中 | 中 | 主报告汇总去重时独立验证每项声明，参考 v5.36.1 子代理交叉核对模式 |

**回滚方法**：`git revert <v5.38 commit hash>`

## 十二、完成标准

- [ ] 5 份分维度对抗审核报告齐全（security / correctness / performance / test-coverage / docs-ui-drift）
- [ ] 阶段 1-2 范围确认完成（v5.19 → v5.37.1 累积改动清单 + 基线 5 维度 0/0/0 确认）
- [ ] 阶段 3 分级完成（P0/P1/P2 标注 + 处理建议）
- [ ] 阶段 4 P1 修复完成（RED → GREEN → REFACTOR + 配套回归测试）
- [ ] P0 按 audit-checklist §3 分级策略处理（就地修复 / defer + 标注）
- [ ] P2 defer 登记到主报告 §6.1
- [ ] 阶段 5 重新审核：未引入新问题
- [ ] 真机浏览器测试：9+N/9+N PASS（7 项既有回归 + 2 项固定新增关注点 + N 项本轮行为修复）
- [ ] Go 14 个有测试包全量命令 exit 0；定向复跑不能替代全量门禁
- [ ] Vitest 全绿（基线 843，无新增/删除测试除非 P1 修复配套）+ 连续 3 次运行 0 次 v5.13-7 超时失败
- [ ] tsc 0 错误
- [ ] vite build 成功
- [ ] test:stress 10/10 PASS
- [ ] verify:viz-colors exit 0
- [ ] 文档同步（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告 / v5.19 报告更新）
- [ ] PWA sw.js / pwa.test.ts 状态明确（升级或沿用，并说明理由）
- [ ] 自动 commit 完成

## 十三、与 v5.19（第 25 轮）的差异说明

| 维度 | v5.19（第 25 轮） | v5.38（第 26 轮） |
|------|------------------|------------------|
| 审核范围 | L-05/L-06/L-07 AI / 关键帧 / markers / 时间线核心 + v5.14-v5.18 改动 | v5.20-v5.37.1 累积改动（30 个提交、CHANGELOG 20 个版本条目） |
| 维度数 | 4 维度（安全 / 正确性 / 性能 / 测试覆盖） | **5 维度**（新增文档/UI 一致性） |
| Checklist | audit-checklist §2 22 项 | audit-checklist §2 22 项 + 文档/UI 一致性专项 |
| 重点 | AI 模块 + 时间线编辑核心 + 关键帧动画 + markers | **AI 异步任务化累积影响 + CSP nonce 注入完整性 + CSS 变量体系降级 + v5.37.1 双保险副作用** |
| P0 分级策略 | 无（v2.4 才引入） | 应用 audit-checklist §3 |
| 真机浏览器测试 | 无 | 9+N/9+N PASS（2 项固定新增关注点 + N 项行为修复） |

## 十四、若本轮零发现的处理

若 5 维度 subagent 审核后 **0 P0 / 0 P1 / 0 P2**（全部清零），处理方式：

1. 主报告 §7 明确标注「5 维度深度复审 0/0/0，无新发现问题」
2. 仍需完成真机浏览器回归测试（零行为修复时 9/9 PASS）+ 全量自动化测试
3. 仍需更新文档（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告 / v5.19 报告）
4. 自动 commit（提交信息标注「第 26 轮深度复审 0/0/0，v5.20-v5.37.1 累积改动验证通过」）
5. **不**升级 PWA sw.js / pwa.test.ts（零生产代码改动）
6. 输出下一阶段 agent 提示词（v5.39）：建议方向为「真机性能基线补全（合成素材）」或「下一轮深度复审（第 27 轮，v5.20-v5.38 累积改动）」或「用户指定的新功能」
