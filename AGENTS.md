# AGENTS.md

本文件是 Local Codex 的执行入口，只保留稳定规则和导航。

当前状态：

[`docs/PROJECT-STATUS.md`](docs/PROJECT-STATUS.md)

完整流程：

[`docs/AI-ENGINEERING-WORKFLOW.md`](docs/AI-ENGINEERING-WORKFLOW.md)

项目红线：

[`docs/PROJECT-AGENT-OVERLAY.md`](docs/PROJECT-AGENT-OVERLAY.md)

不要在本文件维护版本历史、测试数量或阶段流水账。它们分别属于状态文档、测试输出和正式报告。

## 0. 文档职责与基本约定

- `AGENTS.md`：Local Codex 的入口、职责、门禁和停止规则。
- `docs/PROJECT-STATUS.md`：当前基线、已实现范围、验证证据和阻断项。
- `docs/AI-ENGINEERING-WORKFLOW.md`：风险分级、计划、审核、交接、Git 和完成报告流程。
- `docs/PROJECT-AGENT-OVERLAY.md`：项目路径、数据、安全和外部验收红线。
- 若覆盖层含有历史状态或旧 Git 策略，以本文件、状态文档和工程工作流为准；覆盖层只补充项目红线。
- 回复、代码注释和 commit 使用简体中文；标识符与用户可见的 C 字符串按语言规范保留英文；文件使用 UTF-8。
- 正式 Markdown 文档在标题后维护精简修订历史，最多保留 10 条单独版本；本文件例外。

## 1. 开始任务

先执行：

~~~powershell
git status --short
git branch --show-current
git rev-parse HEAD
git remote -v
~~~

必要时：

~~~powershell
git fetch origin
~~~

GitHub `YAQINHUANG/new_docket_cut` 是唯一跨 Agent 的代码事实源。未 commit、未 push 的本地变更必须标记为 WIP，不能当作已交接事实。

开始开发前按任务读取：

- 当前状态、项目红线和相关需求/设计文档；
- 将修改的源码、相邻测试、配置和已有相似实现；
- 相关运行时或外部环境的最新证据。

`.codegraph/` 存在时先检查状态；每次代码变更后同步并复核 CodeGraph。没有 `.codegraph/` 时只提示初始化，不擅自创建。

## 2. Local Codex 职责

Local Codex 可以独立完成：

- 现状和需求分析；
- 阶段规划、架构设计和审核；
- 实施计划、计划审核和代码审核；
- 开发、调试、测试和运行时验证；
- Docker、SQLite、FFmpeg、Android 和受控 Redroid 验证；
- 整改、本地验收、commit 和 push。

Local Codex 不是网页方案的机械执行器。若冻结方案与当前代码、配置、测试或安全边界冲突，必须带证据提出冲突，不得静默偏离。

## 3. 风险等级

| 等级 | 范围 | 最低闭环 |
| --- | --- | --- |
| 一级 | 文档、测试、小 Bug、小型局部重构 | 本地分析、计划、独立计划审核、开发、测试、独立代码审核、本地验收、commit 和 push。 |
| 二级 | 功能切片、P1、跨模块或重要行为变化 | 完成本地完整闭环并 commit/push，再交网页独立外审。 |
| 三级 | 新阶段、需求、重大架构、数据库迁移、事务、并发、安全、隐私、破坏性 API | 开发前必须完成方案、独立对抗审核、修订、可实施性审核和最终冻结。 |

风险不确定时按更高等级处理。不得为了缩短流程把二级或三级伪装成一级。

## 4. 本地工程闭环

默认顺序：

1. 锁定基线。
2. 读取当前事实源。
3. 分析问题或需求。
4. 制定计划。
5. 独立审核计划。
6. 修订并冻结计划。
7. 开发。
8. 定向测试。
9. 必要的全量和运行时验证。
10. 独立代码审核。
11. 整改并重新测试。
12. 本地验收。
13. commit。
14. push。
15. 完成报告。

禁止计划完成后直接编码；必须先完成风险等级对应的审核和冻结。

禁止代码完成后直接提交；必须先完成适用测试、运行时验证和独立代码审核。

每次实现保持最小范围：不顺手重构、不弱化断言、不把未验证外部结果写成 PASS。

## 5. 独立审核

计划审核和代码审核必须尝试否定原方案。条件允许时优先使用独立 Agent 或 Subagent；方案作者不能成为唯一批准者。

重点检查：

- 正确性、已有可复用实现、重复实现和过度设计；
- 范围是否扩大、状态所有权和隐藏耦合；
- SQLite 事务、并发、迁移和回滚边界；
- goroutine 生命周期、取消、陈旧任务覆盖和关闭顺序；
- FFmpeg 进程取消、临时文件清理和导出状态；
- 文件路径、符号链接、数据目录和项目归属；
- API、WebSocket、CORS、Cookie 与 HTTPS 兼容性；
- Secret、内部路径、URL、模型响应和错误信息脱敏；
- Ollama/LLM 输出的服务端二次校验与 fail-closed；
- 前端异步竞态、卸载清理、触控和响应式；
- 测试是否真正锁定根因，而不是只覆盖表面路径。

审核结论要区分已证实问题、推测和外部条件；同根因问题合并，不制造重复整改项。

## 6. 项目关键红线

详细规则读取 [`docs/PROJECT-AGENT-OVERLAY.md`](docs/PROJECT-AGENT-OVERLAY.md)。必须保持：

- 不自动删除用户媒体；清理和转移必须由用户主动触发。
- 文件访问必须验证路径和项目归属，防止目录或符号链接逃逸。
- 客户端错误不得泄露本机路径、NAS 路径、内部 URL、Secret 或原始模型响应。
- CORS、Cookie、WebSocket Origin 和 HTTPS 安全边界不得弱化。
- LLM 计划必须服务端二次校验，非法输出 fail-closed。
- 不把 Redroid、mock、受控 HTTPS 等替代证据写成实体设备或生产环境通过。
- 未经明确任务授权不得向真实 NAS 或 fnOS 执行破坏性写操作。
- release keystore、密码、Token、真实证书不得提交 Git。

## 7. 测试门禁

Go：

~~~powershell
go test -tags test ./... -short -count=1 -timeout 300s
go vet -tags test ./...
staticcheck -tags test ./...
~~~

前端：

~~~powershell
cd web
npx.cmd vitest run --pool=threads --maxWorkers=1
npx.cmd tsc -b --pretty false
npm.cmd run build
~~~

按改动范围补充：

- Docker / compose；
- 浏览器；
- Redroid；
- Android；
- FFmpeg；
- SMB / NAS；
- Markdownlint；
- CodeGraph。

没有实际执行的验证写 `未运行`。缺少真实环境、授权或材料的验收写 `【阻断】`。不得复用其他 SHA、其他安装包或历史环境的验收证据。

## 8. 网页交接

冻结后的以下内容属于强约束：

- 范围；
- 架构约束；
- 非目标；
- 验收标准；
- 必需测试；
- 基线 SHA。

如果与真实本地事实冲突，可以报告：

- `【审核问题无效】`；
- `【架构冲突】`；
- `【计划冲突】`；
- `【外部条件阻断】`。

每个结论必须附当前源码、测试、运行时或 Git 证据。不得偷偷修改已冻结设计；网页外审也不得要求 Local Codex 机械执行与真实代码冲突的方案。

## 9. Git

本地验收通过后：

`commit → push GitHub`

提交只包含当前范围，提交说明使用中文并列出更新点和验证。禁止 force push、禁止自动 merge、禁止自动启动下一阶段。

提交前检查暂存区、`git diff --cached --check` 和敏感信息；完成后确认本地 SHA 与 `origin/<branch>` 一致。

## 10. 完成报告

报告至少包含：

- 任务和风险等级；
- 分支；
- 基线 SHA 与最终 SHA；
- 根因或设计理由；
- 修改文件；
- 测试和运行时证据；
- 独立审核结果；
- 阻断项和剩余风险；
- commit SHA；
- push 状态；
- 工作树状态。
