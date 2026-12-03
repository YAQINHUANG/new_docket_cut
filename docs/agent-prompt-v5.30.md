# Agent 任务提示词：v5.30 — UX 打磨（UI 文案中文化 + 错误提示优化）

> **Superseded（v5.30.1/v5.30.2）**：本提示词标题含「错误提示优化」属过声称；v5.30 实际仅完成 UI 文案中文化。错误提示优化请使用 **`docs/agent-prompt-v5.31.md`**，勿再按本文件实施或引用为完成态。

**版本**：v5.30  
**创建日期**：2026-07-23  
**基线**：v5.29（commit `120c5c0`）  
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
7. 基线：`AGENTS.md` V123 / `CHANGELOG.md` `[v5.29]` / `docs/review-v5.29-report.md`
8. 规划参考：`docs/superpowers/specs/2026-07-22-v5.28-next-phase.md` §3 方向 E

**勿** 重新审核 v5.20-v5.29 已闭合的 P0/P1/P2。  
**勿** 提交 `cookies.txt` / `docs/test-results-*.txt`。  
**勿** push；**勿** 向 5555 推 APK；**勿** 改动 tag `v2.1`（仍指向 v5.27）。

---

## 1. 基线事实

| 项 | 值 |
|----|-----|
| 当前版本 | **v5.29**（HEAD `120c5c0`） |
| 本轮 | **v5.30** — 方向 E：UX 打磨（UI 文案中文化 + 错误提示优化） |
| Vitest 基线 | **784** |
| Go 测试 | 必须 `go test -tags test ./... -short` |
| 禁止 | resume POC、动态超时、仅失败筛选、削弱 P-06、L-11 APK 真机构建执行、真机性能基线（需素材）、鸿蒙验收（需设备） |
| Git | 仅在用户要求或本提示词明确要求时 commit；不 push |

---

## 2. 范围（必须做）

### 2.1 UX 打磨任务

#### 2.1.1 UI 文案中文化

遍历 `web/src/` 所有组件，识别并中文化以下类型的英文文案：

1. **按钮文案**：如 "Save" → "保存"、"Cancel" → "取消"、"Delete" → "删除"、"Export" → "导出"
2. **提示信息**：如 "Loading..." → "加载中..."、"Success" → "成功"、"Error" → "错误"
3. **表单标签**：如 "Name" → "名称"、"Description" → "描述"
4. **确认对话框**：如 "Are you sure?" → "确定要执行此操作吗？"
5. **空状态文案**：如 "No items" → "暂无项目"

**保留英文的技术术语**：

- "AI Plan" → "AI 计划"（保留 AI）
- "PWA" → "PWA"（保留）
- "FFmpeg" → "FFmpeg"（保留）
- "Timeline" → "时间线"（可翻译）
- "Clip" → "片段"（可翻译）

#### 2.1.2 错误提示优化

统一错误提示格式，提供恢复建议：

**当前问题**（需优化）：

- 错误提示不统一（有的用 "Error:"，有的用 "Failed to..."）
- 缺少恢复建议（用户不知道下一步做什么）
- 技术细节暴露过多（如 stack trace）

**目标格式**：

```text
[错误类型] 简短描述
[恢复建议] 用户下一步可做什么
[技术细节] 可选，折叠或仅在开发模式显示
```

**示例**：

- 导出失败：`导出失败：视频合成出错。建议：检查磁盘空间是否充足，或尝试降低导出分辨率。`
- 导入失败：`导入失败：不支持的视频格式。建议：支持 MP4/MOV/AVI 格式，请先转换格式后重试。`
- AI 计划生成失败：`AI 计划生成失败：服务暂时不可用。建议：稍后重试，或手动创建编辑计划。`

#### 2.1.3 测试覆盖

新增/改造 Vitest 测试验证文案：

1. **文案存在性测试**：验证关键按钮/提示已中文化
2. **错误提示格式测试**：验证错误提示包含 [错误类型] + [恢复建议]
3. **回归测试**：确保文案变更未破坏功能

### 2.2 工作流阶段（强制）

按 `feature-addition`：

1. **需求分析** — 遍历 `web/src/` 识别英文文案 + 错误提示现状
2. **设计** — 输出文案映射表 + 错误提示模板（用户确认后再实施）
3. **实施 TDD** — RED（先加失败测试）→ GREEN → REFACTOR
4. **验证** — 全量测试 + 浏览器抽查
5. **5 维度对抗审核** — 安全 / 正确性 / 性能 / 测试覆盖 / 文档一致性
6. **文档同步** — CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告

### 2.3 文档同步（本轮结束时）

- `CHANGELOG.md` `[v5.30]`
- `AGENTS.md` / `CLAUDE.md` 新 V 条
- 路线图 `docs/superpowers/plans/README.md` 新 V 行
- 主报告 `docs/review-v5.30-report.md` + 5 份 `docs/review-v5.30-adversarial-*.md`

### 2.4 真机测试（强制，完成后）

Docker 已起时：

```text
1. POST /api/login → 200
2. POST /api/projects → 201
3. 浏览器打开项目管理页 → 验证按钮文案已中文化
4. 触发错误场景（如导入不支持格式）→ 验证错误提示格式
5. 删除测试项目
```

浏览器抽查（有素材时）：剪辑 Tab 打开 → 验证所有按钮/提示已中文化；无素材时标注 BLOCKED 原因，勿谎报 PASS。

---

## 3. 非目标

- 方向 A 真机性能基线（需用户素材 + 鸿蒙）— **本轮不做**
- 方向 C 鸿蒙端到端验收 — **本轮不做**
- 方向 D L-11 APK 构建执行 — **本轮不做**
- resume / 动态超时 / 仅失败筛选
- 提交 cookies / test-results 日志
- push / 移动 tag v2.1
- 后端代码变更（本轮仅前端文案）

---

## 4. 验收标准

- [ ] `web/src/` 所有组件按钮/提示/表单标签已中文化（技术术语保留英文）
- [ ] 错误提示统一格式：[错误类型] + [恢复建议]
- [ ] 新增 Vitest 测试覆盖文案存在性 + 错误提示格式
- [ ] `go test -tags test ./... -short` 全绿
- [ ] `cd web && npx vitest run` 全绿（≥784；若新增前端测试则更新计数）
- [ ] `npx tsc --noEmit` 零错误
- [ ] `npx vite build` 成功
- [ ] Docker 真机冒烟 PASS（或 BLOCKED 标注原因）
- [ ] 5 维度对抗审核 0 未修 P0/P1
- [ ] CHANGELOG / AGENTS / CLAUDE / 路线图 / 主报告已同步
- [ ] 用户要求时已 commit（不含 cookies.txt）

---

## 5. 完成报告模板

完成后输出：`docs/review-v5.30-report.md`，含：

1. **文案映射表**：英文 → 中文对照
2. **错误提示模板**：错误类型 + 恢复建议
3. **测试命令与结果**
4. **冒烟结果**
5. **新发现 P2**（若有）
6. **非目标**
7. **文件清单**
8. **闭环声明**

**下一阶段建议**：若用户真机环境就绪（真实素材 + 鸿蒙设备），可切方向 A+C（真机性能基线 + 端到端验收）；否则继续方向 D（L-11 APK 文档支持）或方向 E 残余。

---

## 6. 参考文件

- `web/src/` — 前端组件目录（需遍历）
- `web/src/__tests__/` — 前端测试目录
- `docs/superpowers/specs/2026-07-22-v5.28-next-phase.md` §3 方向 E
- `AGENTS.md` V123 — 工程约定

---

提示词结束。等待用户确认后，按 spec-driven-development 流程输出正式 spec + plan + tasks.md + checklist.md。
