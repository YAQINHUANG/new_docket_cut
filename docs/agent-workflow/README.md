# Agent 工作流包（可复用）

跨项目的「持续阶段开发」编排：**外环 1→5 + 内环 ①→⑧**，并强制挂接：

- **codex-engineering-workflows**（主工作流路由）
- **Superpowers**（计划 / TDD / 并行 Subagent / 审查 / 验证）
- **Agent Skills**（专项覆盖层）

## 文件

| 文件 | 用途 |
|---|---|
| [PHASE-WORKFLOW.md](./PHASE-WORKFLOW.md) | 通用流程宪法 |
| [AGENT-PROMPT-CONTINUOUS.md](./AGENT-PROMPT-CONTINUOUS.md) | 「做到做完」主编排提示词 |
| [AGENT-PROMPT-PHASE.md](./AGENT-PROMPT-PHASE.md) | 单切片内环提示词 |
| [PROJECT-OVERLAY.template.md](./PROJECT-OVERLAY.template.md) | 新项目覆盖层空白模板 |
| [PROMPT-PROJECT-LEAD.md](./PROMPT-PROJECT-LEAD.md) | **总负责人**：把控进度、下发开发提示词、验收对抗、循环至完成 |
| [PROMPT-M3-fix-then-M4-continuous.md](./PROMPT-M3-fix-then-M4-continuous.md) | 单对话免人工执行闭环（文档对抗→编码对抗→commit→下阶段）至 M4 |
| [PROMPT-M1.10-fix-then-M2.md](./PROMPT-M1.10-fix-then-M2.md) | 历史切片提示（已完成，勿再开） |

## 接到新项目

1. 复制整个 `docs/agent-workflow/` 到目标仓库  
2. 复制模板为 `docs/PROJECT-AGENT-OVERLAY.md` 并填真源、测试命令、红线、阶段  
3. 用 CONTINUOUS / PHASE 提示词，把 `{{PROJECT_NAME}}`、`{{OVERLAY_PATH}}` 换成实际值  
4. 确保本机已安装/可访问 codex-engineering-workflows、Superpowers、相关 Agent Skills  

## 本仓库

PM-Pass 覆盖层：[`../PROJECT-AGENT-OVERLAY.md`](../PROJECT-AGENT-OVERLAY.md)  
**现行连续开发提示词**：[`PROMPT-M3-fix-then-M4-continuous.md`](./PROMPT-M3-fix-then-M4-continuous.md)  
根目录入口（兼容旧链接）：[`../PHASE-WORKFLOW.md`](../PHASE-WORKFLOW.md)
