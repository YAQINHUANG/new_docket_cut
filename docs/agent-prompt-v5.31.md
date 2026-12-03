# Agent 任务提示词：v5.31 — UX 打磨第二批（错误提示优化）+ v5.30 P2 defer 收尾

**版本**：v5.31
**创建日期**：2026-07-23
**基线**：v5.30.2（内容基线 v5.30.1；功能基线仍为 v5.30 `c90c92e`；开干前 `git rev-parse HEAD`）
**工作流**：`codex-engineering-workflows` → `feature-addition`（主工作流）
**Subagent 模型**：优先 `cursor-grok-4.5-high-fast`；失败回退 `composer-2.5-fast` / `inherit`

---

## 0. 阶段 0 — Skills（先读再动手）

1. `C:\Users\{user}\.claude\skills\using-agent-skills\SKILL.md`
2. `C:\Users\{user}\.agents\skills\codex-engineering-workflows\SKILL.md`
3. `C:\Users\{user}\.agents\skills\codex-engineering-workflows\references\feature-addition.md`（**主工作流**）
4. `C:\Users\{user}\.claude\skills\test-driven-development\SKILL.md`（RED→GREEN→REFACTOR）
5. `C:\Users\{user}\.claude\skills\frontend-ui-engineering\SKILL.md`（UI 工程最佳实践）
6. 方法论：`docs/superpowers/audit-checklist.md`
7. 基线：`AGENTS.md` V126 / `CHANGELOG.md` `[v5.30.2]` / `docs/review-v5.30.2-report.md`
8. 规划参考：`docs/superpowers/specs/2026-07-22-v5.28-next-phase.md` §3 方向 E + 正式 spec `docs/superpowers/specs/2026-07-23-v5.31-error-prompt-optimization.md`

**勿** 重新审核 v5.20-v5.30 已闭合的 P0/P1/P2。
**勿** 提交 `cookies.txt` / `docs/test-results-*.txt`。
**勿** push；**勿** 向 5555 推 APK；**勿** 改动 tag `v2.1`（仍指向 v5.27）。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.30.2**（文档对齐短审；功能代码同 v5.30） |
| 本轮 | **v5.31** — 方向 E 第二批：错误提示优化 + v5.30 P2 defer 收尾 |
| Vitest 基线 | **784** |
| Go 测试 | 必须 `go test -tags test ./... -short` |
| 禁止 | resume POC、动态超时、仅失败筛选、削弱 P-06、L-11 APK 真机构建执行、真机性能基线（需素材）、鸿蒙验收（需设备） |
| Git | 仅在用户要求或本提示词明确要求时 commit；不 push |

---

## 2. 范围（必须做）

### 2.1 主任务：错误提示优化（方向 E 第二批）

v5.30 完成了 UI 文案中文化首批（23 处文案 + PWA 版本号同步），但方向 E 的"错误提示优化"部分尚未实施。本轮完成此部分。

#### 2.1.1 错误提示现状审计

遍历 `web/src/` 所有组件，识别错误提示现状：

1. **错误提示格式不统一**：有的用 `Error: xxx`，有的用 `Failed to xxx`，有的直接显示原始错误
2. **缺少恢复建议**：用户看到错误后不知道下一步做什么
3. **技术细节暴露过多**：如 fetch 网络错误直接显示 `TypeError: Failed to fetch`
4. **`setLastError` 调用点梳理**：识别所有调用 `setLastError` / `setError` / `setExportError` 等的位置

**输出**：错误提示现状审计表（文件 + 行号 + 当前文案 + 优化建议）

#### 2.1.2 错误提示模板设计

统一错误提示格式：

```text
[错误类型] 简短描述
[恢复建议] 用户下一步可做什么
```

**示例**：

- 导出失败：`导出失败：视频合成出错。建议：检查磁盘空间是否充足，或尝试降低导出分辨率。`
- 导入失败：`导入失败：不支持的视频格式。建议：支持 MP4/MOV/AVI 格式，请先转换格式后重试。`
- AI 计划生成失败：`AI 计划生成失败：服务暂时不可用。建议：稍后重试，或手动创建编辑计划。`
- 网络错误：`网络错误：无法连接服务器。建议：检查网络连接后重试。`
- 会话冲突：`会话冲突：项目被其他设备占用。建议：等待对方释放，或强制占用（可能丢失对方未保存的修改）。`

**设计原则**：

- 用户可见文案中文化（技术术语保留：AI / API / FFmpeg / PWA）
- 恢复建议具体可操作（非泛泛的"请重试"）
- 技术细节仅在开发模式显示（`import.meta.env.DEV`）
- 向后兼容：不破坏现有错误处理逻辑（如 `setLastError` 调用签名）

#### 2.1.3 实施错误提示优化

按审计表逐个组件优化错误提示：

1. **EditorPage.tsx** — `setLastError` 调用点（AI 计划失败 / 会话冲突 / 项目加载失败等）
2. **ExportPage.tsx** — 导出失败错误提示
3. **SourceBrowser.tsx** — 上传失败 / 删除失败错误提示
4. **ProjectsPage.tsx** — 项目创建/删除失败错误提示
5. **LoginPage.tsx** — 登录失败错误提示
6. **其他组件** — 按审计表补充

**关键约束**：

- 仅修改用户可见错误文案，不修改错误处理逻辑（不引入新的 try/catch）
- 保持 `setLastError` 等回调签名不变（向后兼容）
- 保持 `import.meta.env.DEV` 守卫（生产环境不暴露技术细节）

#### 2.1.4 测试覆盖

新增/改造 Vitest 测试验证错误提示：

1. **错误提示格式测试**：验证错误提示包含 [错误类型] + [恢复建议]
2. **中文化测试**：验证错误提示已中文化
3. **回归测试**：确保错误处理逻辑未破坏

**TDD 强制**：RED（先加失败测试）→ GREEN → REFACTOR

### 2.2 附加任务：v5.30 P2 defer 收尾（2 项）

依据 `docs/review-v5.30-report.md` §6.2 登记的 2 项 P2 defer：

#### P2-V30-TC-1：ErrorBoundary / SourcePreviewModal / ExportedList 回退文案缺直接测试断言

- **现状**：3 个组件的中文化回退文案无直接测试断言
- **处置**：新增测试用例
  - `ErrorBoundary.test.tsx`（新建）：渲染组件触发错误边界，断言 "出错了" / "应用遇到意外错误，请刷新页面以继续。" / "刷新页面" 显示
  - `SourcePreviewModal.test.tsx`（补充）：传入空 path，断言 "未知文件" 显示
  - `ExportedList.test.tsx`（补充）：传入空 bitrate/vcodec，断言 "自动" 显示

#### P2-V30-TC-2：测试描述（`it()` 名称）未与断言同步中文化

- **现状**：测试断言已中文化，但 `it()` 描述仍含英文（"Contain/Cover/Custom"/"Blur"/"Force acquire"）
- **处置**：将测试描述统一中文化
  - `ParamPanel.test.tsx`：`it("renders Contain/Cover/Custom fit mode buttons", ...)` → `it("渲染 包含/覆盖/自定义 适配模式按钮", ...)`
  - `EditorPage.test.tsx`：`it("F-06: ... Force acquire ...", ...)` → `it("F-06: ... 强制占用 ...", ...)`
  - 其他测试文件的英文描述（按需补充）

### 2.3 工作流阶段（强制）

按 `feature-addition`：

1. **需求分析** — 审计错误提示现状 + 输出审计表
2. **设计** — 输出错误提示模板 + 文案映射表（用户确认后再实施）
3. **实施 TDD** — RED（先加失败测试）→ GREEN → REFACTOR
4. **验证** — 全量测试 + 浏览器抽查
5. **5 维度对抗审核** — 安全 / 正确性 / 性能 / 测试覆盖 / 文档一致性
6. **文档同步** — CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告

### 2.4 文档同步（本轮结束时）

- `CHANGELOG.md` `[v5.31]`
- `AGENTS.md` / `CLAUDE.md` 新 V 条（V127）
- 路线图 `docs/superpowers/plans/README.md` 新 V 行（V66）
- 主报告 `docs/review-v5.31-report.md` + 5 份 `docs/review-v5.31-adversarial-*.md`

### 2.5 真机测试（强制，完成后）

Docker 已起时：

```text
1. POST /api/login → 200（若凭据已知）
2. POST /api/projects → 201
3. 浏览器打开项目管理页 → 验证错误提示格式（触发错误场景）
4. 触发错误场景（如导入不支持格式 / 导出失败 / AI 计划失败）→ 验证错误提示含 [错误类型] + [恢复建议]
5. 删除测试项目
```

浏览器抽查（有素材时）：剪辑 Tab 打开 → 触发各错误场景 → 验证错误提示格式；无素材/凭据时标注 BLOCKED 原因，勿谎报 PASS。

**真机测试要求**（用户明确要求）：

- 开发完成后**必须**进行真机测试
- 真机测试通过后才算任务完成
- 若 Docker 登录失败，标记 BLOCKED 原因（勿谎报 PASS）；**v5.30.1 已确认 admin/admin 可用**
- 补充验证：Vitest 测试已覆盖错误提示断言，间接验证 UI 行为正确

---

## 3. 非目标

- 方向 A 真机性能基线（需用户素材 + 鸿蒙）— **本轮不做**
- 方向 C 鸿蒙端到端验收 — **本轮不做**
- 方向 D L-11 APK 构建执行 — **本轮不做**
- resume / 动态超时 / 仅失败筛选
- 提交 cookies / test-results 日志
- push / 移动 tag v2.1
- 后端代码变更（本轮仅前端错误提示 + 测试）
- 重新审核 v5.20-v5.30 已闭合 P0/P1/P2 项
- v5.30 报告中已标记「可接受现状」或「N/A」的项

---

## 4. 验收标准

- [ ] 错误提示现状审计表完成（文件 + 行号 + 当前文案 + 优化建议）
- [ ] 错误提示模板设计完成（[错误类型] + [恢复建议] 格式）
- [ ] 错误提示优化实施完成（EditorPage/ExportPage/SourceBrowser/ProjectsPage/LoginPage 等）
- [ ] P2-V30-TC-1 闭合：ErrorBoundary.test.tsx 新建 + SourcePreviewModal/ExportedList 回退文案测试补充
- [ ] P2-V30-TC-2 闭合：测试描述（`it()` 名称）中文化
- [ ] 新增 Vitest 测试覆盖错误提示格式 + 中文化
- [ ] `go test -tags test ./... -short` 全绿
- [ ] `cd web && npx vitest run` 全绿（≥784；新增测试则更新计数）
- [ ] `npx tsc --noEmit` 零错误
- [ ] `npx vite build` 成功
- [ ] Docker 真机冒烟 PASS（或 BLOCKED 标注原因）
- [ ] 5 维度对抗审核 0 未修 P0/P1
- [ ] CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告已同步
- [ ] 用户要求时已 commit（不含 cookies.txt）

---

## 5. 完成报告模板

完成后输出：`docs/review-v5.31-report.md`，含：

1. **错误提示审计表**：文件 + 行号 + 原文案 + 优化后文案
2. **错误提示模板**：错误类型 + 恢复建议
3. **P2 defer 收尾**：P2-V30-TC-1 + P2-V30-TC-2 处置详情
4. **测试命令与结果**
5. **冒烟结果**
6. **新发现 P2**（若有）
7. **非目标**
8. **文件清单**
9. **闭环声明**

**下一阶段建议**：若用户真机环境就绪（真实素材 + 鸿蒙设备），可切方向 A+C（真机性能基线 + 端到端验收）；否则继续方向 D（L-11 APK 文档支持）或方向 E 残余（如深色模式、无障碍增强）。

---

## 6. 参考文件

- `web/src/` — 前端组件目录（需遍历）
- `web/src/__tests__/` — 前端测试目录
- `web/src/ErrorBoundary.tsx` — v5.30 已中文化，本轮补充测试（P2-V30-TC-1）
- `web/src/SourcePreviewModal.tsx` — v5.30 已中文化，本轮补充测试（P2-V30-TC-1）
- `web/src/ExportedList.tsx` — v5.30 已中文化，本轮补充测试（P2-V30-TC-1）
- `web/src/ParamPanel.test.tsx` — v5.30 已中文化断言，本轮中文化描述（P2-V30-TC-2）
- `web/src/EditorPage.test.tsx` — v5.30 已中文化断言，本轮中文化描述（P2-V30-TC-2）
- `docs/superpowers/specs/2026-07-22-v5.28-next-phase.md` §3 方向 E
- `docs/review-v5.30-report.md` §6.2 — P2 defer 登记
- `AGENTS.md` V126 — 工程约定 + v5.30.2 文档对齐短审基线
- `docs/review-v5.30.2-report.md` — 短审结论（specs V 编号已对齐）

---

提示词结束。正式 spec / plan / tasks / checklist 已就绪：

- `docs/superpowers/specs/2026-07-23-v5.31-error-prompt-optimization.md`
- `docs/superpowers/specs/2026-07-23-v5.31-error-prompt-optimization-plan.md`
- `docs/superpowers/specs/2026-07-23-v5.31-error-prompt-optimization-tasks.md`
- `docs/superpowers/specs/2026-07-23-v5.31-error-prompt-optimization-checklist.md`

**基线短审：** `docs/review-v5.30.1-report.md`（Docker 冒烟 PASS；勿再假设登录 BLOCKED）。复制本文件全文即可开干。
