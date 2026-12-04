# Agent 提示词 — v5.37：StoragePanel 测试稳定性修复 + 真机浏览器测试 + 自动 commit

> **Supersedes**: `docs/agent-prompt-v5.36.md`（v5.36 + v5.36.1 已完成）
> **基线 HEAD**: `563932b`（v5.36.1）
> **工作流**: `codex-engineering-workflows` / `code-review-bugfix`（主工作流，6 阶段）
> **参考文件**: `C:\Users\{user}\.agents\skills\codex-engineering-workflows\references\code-review-bugfix.md`
> **需求文档**: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V11

---

## 0. 阶段 0 — Skills（先读再动手）

**agent-workflow**：先读 `using-agent-skills`，再启用 **`codex-engineering-workflows`** → 主工作流 **`code-review-bugfix`**（6 阶段）

必读 Skills：

1. `C:\Users\{user}\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\{user}\.agents\skills\codex-engineering-workflows\SKILL.md`
3. `C:\Users\{user}\.agents\skills\codex-engineering-workflows\references\code-review-bugfix.md`（**主工作流**）
4. `C:\Users\{user}\.claude\skills\test-driven-development\SKILL.md`（RED→GREEN→REFACTOR）
5. 方法论：`docs/superpowers/audit-checklist.md`

基线文件：

- `AGENTS.md` V132 / `CLAUDE.md` V132 / `CHANGELOG.md` `[v5.36]`
- `docs/review-v5.36-report.md`（5 项闭合 + 0 P0 / 0 P1 / 0 P2）
- `docs/review-v5.36.1-report.md` §6.1（StoragePanel flake 现象 + 建议）/ §8 后续建议 #4
- `web/vite.config.ts`（当前 fileParallelism: false）
- `web/src/StoragePanel.test.tsx`（line 1348 v5.13-7 测试为 flake 点）

**勿** 重新审核 v5.20–v5.36 已闭合的 P0/P1/P2。
**勿** 提交 `cookies.txt` / `docs/test-results-*.txt`。
**勿** push；**勿** 向 5555 推 APK；**勿** 改动 tag。

---

## 一、任务背景

v5.36（1500593）闭合 v5.35 登记的 3 项 P2 defer（TC-后续-1 / C-8-后续-1 / S-5-后续-1）+ v5.35.1 提出的 2 项改进（CQ-1 / P2-4），5 维度对抗审核 **0 P0 / 0 P1 / 0 P2（全部清零）**。

v5.36.1（563932b）独立对抗性复核确认 v5.36 验收通过，**0 P0 / 0 P1 / 1 P2（StoragePanel flake pre-existing，非 v5.36 回归）**，并在 §6.1 / §8 #4 提出修复建议：

> **现象**：并行运行 `npx vitest run` 全套件时，`StoragePanel.test.tsx` 中 `v5.13-7: 连续 2 次转移后展开历史面板显示 2 条记录`（line 1348）在 `waitFor(...)` 5s 超时失败
>
> **独立验证**：单文件运行 `npx vitest run src/StoragePanel.test.tsx` → 42/42 PASS in 3.43s
>
> **判定**：**P2（pre-existing 测试稳定性问题，非 v5.36 回归）**。资源竞争导致 jsdom 下 `waitFor` 轮询超时
>
> **建议**：未来可在 `vitest.config.ts` 全局配置 `testTimeout: 10000` 或对 `StoragePanel.test.tsx` 单独提高 timeout

本阶段（v5.37）将该 P2 收尾闭合。

| ID | 维度 | 说明 | v5.36.1 处理 | 本阶段处理 |
|----|------|------|-------------|-----------|
| P2-V36-TC-1 | 测试覆盖 | StoragePanel.test.tsx v5.13-7 在全量并行套件下 5s `waitFor` 超时 flake（pre-existing） | 登记 + 建议全局/单文件提高 timeout | 根因调查 + 最小修复 + 回归验证 |

## 二、目标

1. **P2-V36-TC-1 闭合**：调查 StoragePanel.test.tsx v5.13-7 flake 根因，应用最小修复（不隐藏真实 bug，不削弱测试断言强度）
2. **回归验证**：连续 5 次运行 `npx vitest run` 全套件，StoragePanel.test.tsx 0 次超时失败
3. 全量测试通过 + 5 维度对抗审核 + 真机浏览器测试 + 自动 commit

## 三、非目标

- 真机性能基线补全（P-03 scrub p95 / P-04 时间线 <16ms / P-08 导出耗时，需真实素材 + 真机环境）
- L-11 APK 真机构建（需用户本机 JDK/Android Studio）
- 华为鸿蒙端到端验收（需鸿蒙 4.0 设备访问）
- resume / 动态超时 / 仅失败筛选
- 提交 cookies.txt
- 向 5555 推送 apk 安装
- push tag
- 重新审核 v5.20–v5.36 已闭合 P0/P1/P2 项
- v5.36 报告中已标记「可接受现状」或「N/A」的项
- 新增产品功能（本阶段仅修复测试稳定性，零产品代码变更）
- 后端 API 变更（纯前端测试任务）
- 重写 StoragePanel.test.tsx 或大规模重构测试结构

## 四、工作流（codex-engineering-workflows / code-review-bugfix 6 阶段）

### 通用门禁

1. 先读取 `AGENTS.md` + `CLAUDE.md` + v5.36 主报告 + v5.36.1 复核报告 §6.1，再检查代码
2. 先建立最小有效基线；区分既有问题与本次问题
3. 未明确需求、验收标准、非目标和影响范围前，不修改代码
4. 行为变更采用 RED → GREEN → REFACTOR；先看到测试按预期失败
5. 保持最小改动，不混入无关清理，不削弱测试，不隐藏错误
6. 外部框架行为必须查权威来源（Vitest 4 文档 / @testing-library/react API）
7. 只有任务、文件、状态和契约彼此独立时才并行；共享代码禁止并行修改
8. 未经明确授权，不执行生产、凭证、破坏性或不可逆操作
9. 完成报告必须列出文件、行为、测试、实际命令、结果、风险和回滚方法

### 阶段 1：确定范围

读取以下文件确认 flake 闭合标准：

- `docs/review-v5.36.1-report.md` §6.1（StoragePanel flake 现象 + 建议修复路径）
- `docs/review-v5.36.1-report.md` §8 #4（独立改进项登记）
- `web/vite.config.ts`（当前 fileParallelism: false，无 testTimeout 配置）
- `web/src/StoragePanel.test.tsx`（重点 line 1348-1389 v5.13-7 测试，含 2 处 `{ timeout: 5000 }`）
- `web/src/setupTests.ts`（mock 配置）
- `web/src/StoragePanel.tsx`（被测组件，确认 transfer-button 启用逻辑）

### 阶段 2：结构化审核

确认 P2-V36-TC-1 闭合标准与可选修复路径：

**根因假设**（须以实测数据验证，不臆断）：

- 假设 A：`waitFor` 5s 超时不足 → 全量套件下 jsdom 资源竞争使 mock 完成更慢
- 假设 B：mock 异步完成时机不确定 → `act()` 包裹不当或 microtask 排序问题
- 假设 C：测试间状态泄漏 → 前序测试未完全清理 localStorage / mock 状态

**可选修复路径**（须按优先级评估，选最小可行方案）：

1. **路径 A（推荐优先评估）**：在 `v5.13-7` 测试内将 `waitFor` 的 `{ timeout: 5000 }` 提高到 `{ timeout: 10000 }`，仅作用于 flake 点，最小影响范围
2. **路径 B**：在 `StoragePanel.test.tsx` 顶部 `describe.configure({ timeout: 10000 })`（Vitest 4 API），作用于该文件所有测试
3. **路径 C**：在 `web/vite.config.ts` 全局 `testTimeout: 10000`，作用于全部 42 files（**最后选项**，可能掩盖其他测试的真实性能问题）
4. **路径 D（若根因是 mock 时机）**：重构测试用 `findByTestId`（隐式 waitFor）替代 `waitFor + getByTestId`，或将异步 mock 改为同步 resolved 值

**决策原则**：

- 优先路径 A（最窄作用域，不掩盖其他测试问题）
- 若路径 A 无效（仍 flake），升级到路径 B
- 路径 C 仅在 A/B 均无效时使用，且必须在主报告中说明理由
- 路径 D 若根因调查发现是 mock 设计问题，可与 A/B 组合

### 阶段 3：分级问题

确认 P2-V36-TC-1 为 P2（pre-existing 测试稳定性，非阻断），本阶段为收尾，不涉及 P0/P1。

### 阶段 4：系统化调试

按 doubt-driven-development 方法论：

1. **复现 flake**：连续运行 `npx vitest run` 全套件 5 次，记录 v5.13-7 失败次数与失败堆栈
2. **单文件基线**：运行 `npx vitest run src/StoragePanel.test.tsx` 5 次，记录通过率与耗时
3. **对比分析**：单文件 PASS vs 全量 flake → 资源竞争假说；单文件也 flake → 测试本身缺陷
4. **检查 mock 时序**：阅读 `web/src/setupTests.ts` + StoragePanel.test.tsx 顶部 mock 配置，确认 `transfer-button` 启用条件（loading state 解除时机）
5. **最小修复**：应用选定的修复路径
6. **验证修复**：再次连续运行 `npx vitest run` 全套件 5 次，确认 0 次超时失败

### 阶段 5：回归修复 TDD

#### RED：编写失败测试（或复现脚本）

**复现脚本**（不进入生产测试套件，仅用于验证修复）：

- 新增 `web/scripts/verify-storagepanel-flake.mjs`：Node.js 脚本，连续运行 `npx vitest run src/StoragePanel.test.tsx` 5 次并断言全部 PASS（或在 v5.37 主报告中记录 5 次运行结果）
- 或在 `web/package.json` 新增 `"test:flake:storage": "node scripts/verify-storagepanel-flake.mjs"`

**预期（修复前）**：连续运行 `npx vitest run` 全套件 5 次，至少 1 次 v5.13-7 超时失败

#### GREEN：应用最小修复使 flake 消失

按阶段 2 决策路径应用修复。**默认推荐路径 A**：

**路径 A 实现示例**：

```typescript
// web/src/StoragePanel.test.tsx line 1361 / 1370
// 将 { timeout: 5000 } 提高到 { timeout: 10000 }
await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled(), { timeout: 10000 });
```

**若选路径 B**：

```typescript
// web/src/StoragePanel.test.tsx 文件顶部（import 之后，第一个 describe 之前）
describe.configure({ timeout: 10000 });
```

**若选路径 C**：

```typescript
// web/vite.config.ts test 块
test: {
  environment: "jsdom",
  globals: true,
  setupFiles: "./src/setupTests.ts",
  passWithNoTests: true,
  fileParallelism: false,
  testTimeout: 10000, // v5.37 P2-V36-TC-1: 缓解 StoragePanel.test.tsx 全量套件下 waitFor 超时 flake
},
```

**修复注释要求**：在修改处添加注释，标记 ID（P2-V36-TC-1）、原因、v5.37 出处。

#### REFACTOR：代码精简

- 验证修复未引入新测试问题
- 验证修复未削弱断言强度（不删除断言、不放宽期望值）
- 验证修复不影响其他测试文件
- 若使用路径 A：确认仅 2 处 `timeout` 修改，无其他副作用
- 若使用路径 B/C：在 vite.config.ts 或文件顶部注释说明 rationale

### 阶段 6：重新审核 + 真机浏览器测试

## 五、真机浏览器测试方案

### 5.1 测试环境

- Go server：`go run ./cmd/server` 直接运行，端口 8080（或 Docker 容器 `new_docket_cut-app-1`）
- 浏览器：Chromium（本地真实浏览器，Playwright）
- 访问地址：`http://localhost:8080`
- 测试账号：admin / admin
- 测试脚本：`web/scripts/browser-smoke-v537.mjs`（基于 v5.36 脚本，回归验证 v5.36 已闭合项不回归）

### 5.2 测试用例（回归验证 v5.36 已闭合项）

本阶段零产品代码变更，真机测试目标为**回归验证 v5.36 已闭合项不回归**：

1. **S-5-后续-1 CSP nonce**：3 次请求 nonce 全部唯一 + CSP 头部存在
2. **C-8/D-8 数据可视化色**：深色/浅色模式 6 个 `--color-viz-*` 变量值跨主题一致
3. **C-9 密集工具栏响应式**：移动端 375px `--toolbar-min-h = "44px"` / 桌面端 1024px `:root = "30px"`
4. **CQ-1 container query**：`.phone` 容器宽度 384px < 768px，后代 `--toolbar-min-h = "44px"`，`:root = "30px"`
5. **TC-1 FOUC 回归**：3 轮硬刷新 `dataset.theme === "dark"` + body 背景色 `rgb(17,17,17)`
6. **TC-3 WCAG AA 回归**：6 组文本对比度全部 ≥4.5:1
7. **深色模式功能回归**：4 步状态机 + localStorage 持久化 + 系统跟随

### 5.3 测试工具

使用 **Playwright** 执行真机浏览器测试（沿用 v5.36 模式）：

```javascript
// web/scripts/browser-smoke-v537.mjs
// 基于 browser-smoke-v536.mjs 扩展，回归验证 v5.36 已闭合项
```

**若 Playwright 不可用**：降级为手动浏览器测试 + 截图记录。

## 六、全量验证

```powershell
# Go 测试
go test -tags test ./... -short -timeout 300s

# 前端测试（连续运行 5 次验证 flake 修复）
cd web
npx vitest run
npx vitest run
npx vitest run
npx vitest run
npx vitest run

# 单文件基线对比
npx vitest run src/StoragePanel.test.tsx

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

- Go 13 包全绿
- Vitest 全绿（基线 843）+ **连续 5 次运行 0 次 v5.13-7 超时失败**
- tsc 0 错误
- vite build 成功
- test:stress 10/10 PASS
- verify:viz-colors exit 0

## 七、5 维度对抗审核

输出 5 份分维度报告：

- `docs/review-v5.37-adversarial-security.md`（重点：测试稳定性修复是否引入安全风险 — 预期 N/A，纯测试改动）
- `docs/review-v5.37-adversarial-correctness.md`（重点：修复是否削弱断言强度 / 是否掩盖真实 bug / 修复路径选择合理性）
- `docs/review-v5.37-adversarial-performance.md`（重点：testTimeout 提升 / 全局配置对测试运行时长影响 — 预期 ≤5% 增长）
- `docs/review-v5.37-adversarial-test-coverage.md`（重点：P2-V36-TC-1 闭合验证方法 / 连续 5 次运行证据 / 单文件基线对比）
- `docs/review-v5.37-adversarial-docs-ui-drift.md`（重点：文档与实现一致 / 零产品代码变更确认 / 注释 rationale 清晰）

## 八、文档同步

1. `CHANGELOG.md`：新增 `[v5.37]` 条目
2. `AGENTS.md`：新增 V133 条目
3. `CLAUDE.md`：新增 V133 条目
4. `docs/superpowers/plans/README.md`：新增 V72 条目
5. `docs/review-v5.37-report.md`：主报告闭环
6. 更新 `docs/review-v5.36.1-report.md` §6.1（标记 P2-V36-TC-1 已闭合）
7. PWA `sw.js`：`CACHE_NAME` 沿用 `v5.36-pwa-20260727`（零产品代码变更，无 PWA 资源变更）
8. `web/src/pwa.test.ts`：`currentVersion` 沿用 36（allowedPrefixes 仍覆盖 v5.32-v5.36）

## 九、自动 commit

**真机浏览器测试全部通过 + 连续 5 次 Vitest 运行 0 次超时失败后，自动执行 commit**（无需用户确认）：

```powershell
# 暂存所有 v5.37 相关文件（不包含 cookies.txt）
git add AGENTS.md CLAUDE.md CHANGELOG.md `
  docs/review-v5.37-*.md `
  docs/review-v5.37-report.md `
  docs/superpowers/plans/README.md `
  docs/review-v5.36.1-report.md `
  web/src/StoragePanel.test.tsx `
  web/vite.config.ts `
  web/scripts/browser-smoke-v537.mjs `
  web/scripts/verify-storagepanel-flake.mjs `
  web/package.json

# 提交（使用文件方式，避免 PowerShell heredoc 问题）
git commit -F commit_msg_v537.txt
```

提交信息格式：

```text
v5.37: StoragePanel 测试稳定性修复 + 真机浏览器回归测试 + 自动 commit

闭合 v5.36.1 §6.1 登记的 1 项 P2（P2-V36-TC-1 StoragePanel.test.tsx v5.13-7 全量套件下 5s waitFor 超时 flake）。

阶段 1-2 范围确认 + 结构化审核：读取 v5.36.1 §6.1 + §8 #4 + vite.config.ts + StoragePanel.test.tsx 确认 flake 闭合标准。
阶段 3-4 分级与调试：P2-V36-TC-1 为 P2（pre-existing 测试稳定性，非阻断）；连续 5 次 vitest run 复现 flake；单文件基线对比；根因调查（资源竞争 vs mock 时机）。
阶段 5 回归修复 TDD：RED 复现脚本 + GREEN 应用最小修复（路径 A/B/C/D）+ REFACTOR 验证未削弱断言强度。
阶段 6 真机浏览器测试：7/7 回归 PASS（S-5-后续-1 / C-8/D-8 / C-9 / CQ-1 / TC-1 / TC-3 / 深色模式）。
全量验证：Go 13 包全绿 + Vitest 连续 5 次 0 次超时 + tsc 0 错误 + vite build 成功 + test:stress 10/10 + verify:viz-colors exit 0。
5 维度对抗审核：0 P0 / 0 P1 / 0 P2。
文档同步：CHANGELOG [v5.37] + AGENTS/CLAUDE V133 + 路线图 V72 + 主报告 + v5.36.1 报告更新。
```

## 十、设计约束

- **零新增产品功能**：本阶段仅修复测试稳定性，不新增功能
- **零产品代码变更**：仅修改测试文件 + 测试配置（vite.config.ts / StoragePanel.test.tsx / 新增复现脚本）
- **最小改动**：仅修改必要的测试与配置，不重构测试结构
- **不削弱断言强度**：不删除断言、不放宽期望值、不跳过测试
- **不掩盖真实 bug**：修复后 v5.13-7 仍验证「连续 2 次转移后历史面板显示 2 条记录」
- **证据留存**：连续 5 次 vitest run 输出存入 `docs/test-results-v537/`
- **代码风格**：注释中文，用户文案中文，标识符英文
- **保持既有代码模式**：useRef race protection / mountedRef unmount guard / online/offline guard

## 十一、风险与回滚

| 风险 | 概率 | 影响 | 缓解 |
|------|------|------|------|
| 修复路径 A 无效（仍 flake） | 中 | 低 | 升级到路径 B（per-file timeout）或路径 C（global timeout） |
| 修复掩盖其他测试真实性能问题 | 低 | 中 | 仅作用于 StoragePanel.test.tsx（路径 A/B），避免全局配置（路径 C） |
| 修复后 v5.13-7 不再验证业务正确性 | 低 | 高 | 不删除/不放宽断言，仅调整 timeout；GREEN 后人工核对测试逻辑 |
| 真机浏览器回归发现 v5.36 已闭合项回归 | 低 | 高 | `git revert <v5.37 commit hash>`；v5.37 零产品代码变更，理论上不可能引入回归 |
| testTimeout 提升延长全量测试时长 | 低 | 低 | 实测对比修复前后总耗时，预期 ≤5% 增长 |

**回滚方法**：`git revert <v5.37 commit hash>`

## 十二、完成标准

- [ ] P2-V36-TC-1：根因调查完成（资源竞争 vs mock 时机 vs 状态泄漏）
- [ ] 修复路径选定（A/B/C/D 之一或组合）并应用
- [ ] 修复未削弱断言强度（断言数量与期望值不变）
- [ ] 连续 5 次 `npx vitest run` 全套件 PASS，0 次 v5.13-7 超时失败
- [ ] 单文件基线对比：`npx vitest run src/StoragePanel.test.tsx` 仍 42/42 PASS
- [ ] 回归验证：v5.36 已闭合 7 项（S-5-后续-1 / C-8/D-8 / C-9 / CQ-1 / TC-1 / TC-3 / 深色模式）真机浏览器回归 PASS
- [ ] Go 13 包全绿
- [ ] Vitest 全绿（基线 843，无新增/删除测试）
- [ ] tsc 0 错误
- [ ] vite build 成功
- [ ] test:stress 10/10 PASS
- [ ] verify:viz-colors exit 0
- [ ] 5 份分维度对抗审核报告
- [ ] 文档同步（CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告 / v5.36.1 报告更新）
- [ ] 自动 commit 完成
