# 六阶段交付任务与 PR 索引

**修订历史：**

- V3（2026-11-30）：S1–S3 已审核通过，S4 完成一半；剩余工作改按三大阶段计划执行，本索引转为历史记录。
- V2（2026-11-28）：登记 S1 候选交接状态。
- V1（2026-11-28，北京时间）：按用户要求，将六阶段分别建立为任务单Draft PR；统一执行顺序、完成标准和云Codex接手办法。

## 0. 2026-11-30 起的现行安排

**S1、S2、S3 已独立审核通过；S4 的版本更新与离线重连两部分已通过，其余性能门槛转入真机验收。剩余工作改按[首版交付计划（三大阶段）](../superpowers/plans/2026-11-30-v1-delivery-plan-claude.md)执行，依据见[2026-11-30 全量审核报告](../reports/2026-11-30-full-audit-claude.md)。** 每个阶段结束提交 GitHub，由 Claude 审核，通过后并入主版本再进入下一阶段。

下文的 S1–S6 安排保留为历史记录。S4 剩余部分、S5、S6 不再单独执行，对应 PR 在阶段三统一关闭。

## 1. 当前安排（历史，2026-11-28）

**当前只执行S1。六个阶段先备好任务，完成一个阶段后网页集中审核，通过再开展下一个阶段。**

本次建立的是带具体任务和验收清单的Draft PR，业务实现与测试尚未完成。Codex在各自已有PR继续提交实现、测试和整改，不能把任务单或文档检查当作软件交付完成。

总控入口：[PR #8](https://github.com/YAQINHUANG/new_docket_cut/pull/8)。完整范围与依据见[总计划](../superpowers/plans/2026-11-23-phased-delivery-chatgpt.md)、[审核报告](../reports/2026-11-23-full-chain-audit-chatgpt.md)、[需求矩阵](../reports/2026-11-23-feature-coverage-chatgpt.md)和[反例材料](../reports/2026-11-23-audit-reproduction-chatgpt.md)。

## 2. 阶段入口

六个阶段Draft PR均已建立，任务单保存在各自分支；下面链接是实际GitHub入口。后续执行状态以各PR及总控PR #8的最新记录为准。

| 阶段 | 用户将得到的结果 | PR | 任务单 | 当前状态 | 预计有效工程日 |
| --- | --- | --- | --- | --- | --- |
| S1 文件安全 | 清理/转移/取消/失败后，应保留素材仍可用 | [PR #9](https://github.com/YAQINHUANG/new_docket_cut/pull/9) | [S1任务单](https://github.com/YAQINHUANG/new_docket_cut/blob/codex/s1-file-safety-20261128/docs/delivery/stages/S1-file-safety.md) | 候选待网页独立审核，测试与剩余验证见 PR | 4–7 |
| S2 编辑历史 | 撤销/重做/保存/断线/重开不损坏编辑 | [PR #10](https://github.com/YAQINHUANG/new_docket_cut/pull/10) | [S2任务单](https://github.com/YAQINHUANG/new_docket_cut/blob/codex/s2-edit-history-20261128/docs/delivery/stages/S2-edit-history.md) | 待S1审核通过，尚未实施 | 5–8 |
| S3 编辑与导出 | 正确剪辑、保存并生成画面/声音正确的成片 | [PR #11](https://github.com/YAQINHUANG/new_docket_cut/pull/11) | [S3任务单](https://github.com/YAQINHUANG/new_docket_cut/blob/codex/s3-edit-export-20261128/docs/delivery/stages/S3-edit-export.md) | 待S2审核通过，尚未实施 | 3–5 |
| S4 性能与弱网 | 预览/拖动/播放/升级达到既定速度与稳定性 | [PR #12](https://github.com/YAQINHUANG/new_docket_cut/pull/12) | [S4任务单](https://github.com/YAQINHUANG/new_docket_cut/blob/codex/s4-performance-offline-20261128/docs/delivery/stages/S4-performance-offline.md) | 待S3审核通过，尚未实施 | 2–4 |
| S5 真实环境 | 在目标NAS与鸿蒙手机走通完整使用链路 | [PR #13](https://github.com/YAQINHUANG/new_docket_cut/pull/13) | [S5任务单](https://github.com/YAQINHUANG/new_docket_cut/blob/codex/s5-real-environment-20261128/docs/delivery/stages/S5-real-environment.md) | 待S4审核和真实条件，尚未实施 | 3–5 |
| S6 最终交付 | 同版本体验验收，具备使用/备份/恢复/升级说明 | [PR #14](https://github.com/YAQINHUANG/new_docket_cut/pull/14) | [S6任务单](https://github.com/YAQINHUANG/new_docket_cut/blob/codex/s6-release-handoff-20261128/docs/delivery/stages/S6-release-handoff.md) | 待S5审核通过，尚未实施 | 1–2 |

合计仍为原审核估算的18–31个有效工程日，外部等待另计；S1/S2结束后按实际结果重估。这不是发布日期承诺，不通过压缩测试、放宽指标或增加未授权并行任务来凑日期。

## 3. 每阶段怎样做完

1. 读取本阶段PR最新内容及前序审核结论，核对当前分支、HEAD、工作区和现行四份执行文档。
2. 按任务单的优先顺序完成实际开发、测试和自查；普通技术选择自行解决。已有正确修复先验证，不重写。
3. 在同一PR回填任务完成情况、当前提交、真实测试结果及未运行/失败/受阻项；只勾选有证据的项目，保留恢复边界。
4. 当前阶段完成后交网页集中审核，未通过就留在本阶段整改。通过时同时更新下一阶段计划、实际工作量和所需条件。
5. 取得真实通过记录后才进入下一阶段。创建Draft PR、提交文档、CI通过或没有评论均不等于阶段审核通过。

当前开工不需要前置Web A/Web B、Freeze、单独Issue或多份证明文件。网页审核在阶段实现完成后进行，用户不用裁决数据库、分支、测试等技术选择。

已明确安排在后续阶段且不影响当前安全出口的任务，不反复阻断当前开发；仍保留为未完成，不把环境缺失写成通过。新发现影响当前阶段安全的问题须修复或说明受阻，不能换个阶段名称隐藏。

## 4. Codex 分支接续

六个任务单PR初始均以总控分支codex/audit-delivery-plan-20261123-chatgpt为base，分别只增加自己的任务单。当前S1直接在codex/s1-file-safety-20261128接续，不新建重复PR。

S2–S6开工时由Codex完成以下正常衔接，不让用户选择Git策略：

- 读取前序PR最新提交、实际通过记录和总控最新说明。确认没有未审核的前序代码漂移。
- 保留本阶段任务单和其他Agent的工作，将审核通过的前序版本及需要的最新公共说明正常同步到本阶段开发分支。可使用普通merge提交；不强推、不重写历史、不删除WIP，不合并PR或稳定分支。
- 将本阶段PR的base调整为前序已审核候选分支，或已包含该候选的交付分支，检查diff只展示本阶段任务及实现。不得继续以旧业务基线开发而遗漏前序修复。
- 如前序后来有必要修正，先核对影响、同步并补做受影响验证；旧审核不能覆盖新变化。最终集成和发布权限不因开发分支同步而增加。

新云任务必须从GitHub读取以上事实；不能假定另一任务的未提交文件、运行进程或历史聊天已经同步。发生权限/网络阻断时保留已有成果，明确未完成，不伪造PR或测试结果。

## 5. 加快交付的约束

- 首版集中于既有核心流程：导入、编辑、保存、预览、导出以及用户数据安全。先完成S1/S2可靠性，再完成S3功能闭环；S3通过仍不等于真实环境已验收。
- 不增加新AI功能、多人协作、大规模架构重写、已废弃的拖边裁剪或编码断点续跑。已有增强仍对实际暴露的功能和安全负责。
- Issue #1–#5先核对现有代码和回归证据，只修实际剩余缺口。Issue #7保留R1功能要求和H01–H35，不因流程简化删除验收。
- 共享数据库、API、任务状态与编辑器只设一个写入负责人；只读复审、测试准备和文档可以并行，不同时启动多阶段业务改造。
- S5所需设备、授权目录、合成测试素材、部署与HTTPS条件可以提前整理清单；实际外部访问和写操作仍需对应授权。缺少条件尽早说明，不等全部代码结束才发现。
- 修复后优先跑能证明行为的定向回归，阶段结束执行计划规定的完整检查。没有具体风险不重复全仓审核，不为补表格重复重建环境。

## 6. 交付状态

S1 候选包含业务实现和回归证据，详见 PR #9。项目总体状态仍为 CHANGES_REQUIRED。

最终交付必须是同一版本完成适用功能/性能验证、真实目标环境验证、网页最终审核和用户体验验收，并具备可执行的恢复与回退办法。未经对应授权，不合并、部署、发布或关闭Issue。
