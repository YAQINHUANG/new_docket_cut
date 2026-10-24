# 2026-10-21 软件交付延续状态报告

**修订历史：**

- V1 (2026-10-21): 汇总 T=4d91 有限通过、当前阻断与候选身份门禁，保留既有失败证据。
- V2 (2026-10-21): 补录 C7 执行器失败和 C8 资源阻断，修正受控 Redroid 与实体设备的证据边界。
- V3 (2026-10-21): 续录 ec8 候选八项检查、F2 实际失败及开发修复、C10 阻断和候选发布状态。
- V4 (2026-10-22): 校正候选分支 upstream 与 F2 开发检查范围。
- V5 (2026-10-22): 补录 ec8 只读数据库审计的有限 PASS 及数据文件同一性。

本报告是 2026-10-21 分阶段状态快照：第 1–4 节保留原 D 工作树 T=4d91 的历史范围，第 5 节补录独立候选 ec8 的后续证据。旧 Tree 结果不代表当前候选验收；真机验收由其他线程独立负责，本报告不把受控 Redroid 证据当作实体设备验收。

## 1. Tree 与候选身份

| 对象 | 当前事实 | 边界 |
| --- | --- | --- |
| 隔离测试 Tree T | Phase 1 build/test ledger PASS；SHA 300B5F284D760471B2250408342CFDFF5BC6DF1847F6B08B18B80F5F86825937。 | 仅证明该隔离 Tree 的构建与测试范围。 |
| 数据库审计 | PASS_WITH_LIMITS，同绑 T；binding SHA 9CB9144A2E893B14D6CB1C6989BA83C66DE83BA85141596B937BAE93F7708150。 | 停止态隔离数据库快照；不证明迁移、回滚、生产/NAS 或运行时外键设置。 |
| R4 新镜像运行 | 导入、导出、取消、重启 PASS_WITH_LIMITS，同绑 T。 | 不代表当前候选；当前真实音量复验未运行。 |
| 原 D 工作树分支与 index 快照 | HEAD 6dff4e1932681875ca794aba021470f2c20dad60；index Tree 3973c56dc12007910152ed1fee47a979ebb33814。 | T、HEAD 与当时 index Tree 不同；不是下方独立候选身份。 |
| 原 D 工作树候选与发布快照 | CANDIDATE_TEST_ATTESTATION=NOT_CREATED；资格 NOT_GRANTED；RC NOT_RC。 | 该快照的 reviewed index Tree、commit、push、最新 Web Pro 均未创建。 |

F1 A01/A02 为 DEVELOPMENT_PASS_WITH_LIMITS。精确 tracked 白名单：internal/llm/llm.go、internal/api/api.go、internal/llm/plan_json_boundary_test.go、internal/api/ai_plan_json_boundary_test.go、internal/api/ai_plan_partial_apply_test.go。api.go 同时含诊断 timing 改动；index 另含 internal/api/diagnostic_timing.go、internal/api/diagnostic_timing_test.go 和三份 staged 文档，是否纳入候选需实现范围裁决，不能把当前 index 当作 F1 白名单。

PROJECT-STATUS.md 的 index 版本早于工作树：index 仅含 V20/F1，工作树另含 V21–V25 与 10/18 WIP；按路径重暂存会带入额外 WIP。根已保存 index/worktree binary patch，binding SHA A7FE63F1A4AB4C1D921A49291F1928615C12DADB355EF612B44A50C48C4A3675。本次不改 index。

## 2. F1–F5 状态

| 项目 | 状态 | 边界 |
| --- | --- | --- |
| F1 A01/A02：AI JSON 边界及部分应用 | DEVELOPMENT_PASS_WITH_LIMITS | T 上开发结果；当前候选和运行验收未完成。 |
| F2：volume=0 保存与导出 | HISTORICAL_PASS_WITH_LIMITS | R4 volume 0/1 旧样本通过；当前 UI 复验 NOT_RUN。 |
| F3：Hub 通知与 UI 收敛 | NOT_RUN | 当前 UI/WebSocket 复验未运行。 |
| F4：可见缩略图 slots/UI 横移 | NOT_RUN | 当前 UI 观察未运行。 |
| F5：弱网、媒体缓存与真实取消 | NOT_RUN | 当前弱网和手势取消未运行；历史 cancel 不满足该项。 |

## 3. P-03 首帧

正式系列 FAIL：30/40 个样本，最差 5180.254 ms；未完成样本未补测，当前采样 NOT_RUN。较早诊断为 1/9、1912.6 ms、SLOW_STOP。10/18 历史浏览器观测门曾 BLOCKED；当前 getState/健康 C3 已恢复，新 C7 媒体诊断 NOT_RUN，根因仍 UNKNOWN。10/13 报告的 20/20 受控局部 PASS 保留为历史，不能覆盖正式失败。证据矩阵 SHA EE39331707D931432F1A11DAE47E2CE340254B662F1DE201C9505B4955BAB1ED；见[首帧专项报告](2026-10-11-first-frame-latency-report.md)。

## 4. 资源、真机与远端

C6（2026-10-21 06:07:38–06:07:49 UTC）BLOCKED：CPU 18/51/23%，均值 30.667%、峰值 51%；RAM 0.918/0.940/1.246 GiB，均低于每点 4 GiB 门槛。结果 SHA 39D17C2FE6617B999367EDAF6A4E72002A773496AF406DDF6ED6587E2FB519ED。之后单次 OS 快照可用 RAM 12.85 GiB、总量 31.64 GiB，UTC 未记录，不是准入 PASS；观察 SHA 7AF81DAAE84908A01A6644D13A742084263E1B8DFCF46FC62FDC2C888FB02E07。

C7 资源尝试为 UNKNOWN/SETUP_FAILED：采样函数在 collector dot-source 前被调用，命令退出码 1；原始 stdout/stderr 未保存，现有 stdout 文件是事后重构摘要。记录为 0 个样本点不证明 CIM 未被调用。该次尝试已消耗，不再补采。

C8（2026-10-21 07:33:51.9273747Z–07:34:04.0356474Z）BLOCKED：CPU 均值 62.333333333333336%、峰值 74%；RAM 最低 6.713455 GiB；未超时。结果 SHA `8690047CEE78137E22B6A65C1FFDE6398FC86E92888CAC11DB58828F91E31E4F`，外层 execution SHA `05ADBC6B0B864E91EF4159991067060EEA0B831AC9561416879C85C6478DD2BC`。按既有 Phase 1 规则可在新软件窗口派生 `BUILD_TEST_SAFETY=ADMITTED_CPU_CONTENDED`，仅供串行构建/功能测试；性能仍阻断。尚未创建新候选或运行新测试，不再进行资源补采。

真机 EXTERNALLY_OWNED，由 thread `01a15d0c...` 负责；目标实例识别为受控 Redroid（5554，EXTERNALLY_OWNED），不构成实体设备通过，不以该实例替代真机验收。

根代理只读核验：远端 HEAD 6dff4e1932681875ca794aba021470f2c20dad60 可读，Tree 92269b6643e3b27747515547740d10e0c0b8aa1d；当前 WIP 未 push，无 open PR。Issue #1–#5 仍 OPEN，是旧 AUDIT 生命周期，不是五个新增缺陷；未到同候选 Close 门。最新 Pro NOT_CREATED，RC NOT_RC。后续候选须精确界定文件、隔离 WIP、固定 Tree，并用同一 Tree 完成测试、运行证据和独立复审；不恢复旧首帧失败系列，不合并或发布。

## 5. 独立软件候选续接（2026-10-21）

候选分支 `codex/software-delivery-20261021` 的 HEAD/base 为 `6dff4e1932681875ca794aba021470f2c20dad60`，当前未配置 upstream；已验证测试源 Tree 为 `ec8acc4da5b4b70b9ba84c9a797bf6c6a11be7bb`。七项原始检查及八项账本在该 Tree 上通过，账本 SHA `6CACAA4CA0E8CBAD976AAA9B430EC9C487BE17C60A750CB5A9C0878C267CF600`；原七项结果 SHA `B8DE462D6CD5044EB8DCF82DC21606E6C12F66910612FF20BEF56CB799C55E43`，包括 Go 14 个有测试包和 3 个无测试包、Vitest 45 个文件/915 项。R2 race 子集 PASS，原 R1 构建失败保留。该范围仅为隔离构建与测试，不能单独放行发布。

F2 真实 UI 基线失败：Undo 后 GET 返回 volume=1、muted=false，而面板仍显示 0；结果 SHA `8A0C0E5965679D09191DB44F4370E38433800F80D671477E85D4E6B6873F5DC1`。两个开发修复文件已在该候选工作树修改；修复后的 F2 定向 16 项、EditorPage 文件 138 项、TSC 与 build 开发检查通过，未运行新的整个 web suite，也未在修复后的 UI 上重跑浏览器验收。F3 Hub/UI、F4 slots/UI、F5 weaknet/cancel 的候选 UI 验收仍未完成。

同一 ec8 Tree 的新镜像导入、静音/有声导出、完整解码、实际取消和重启取得有限 PASS；运行账本 SHA `C87CFDB0E9EBF11C96DFED4DED2155F7E2D98F2368F691D2937592AF2F9D3AA4`。ec8 隔离数据库审计为 `PASS_WITH_LIMITS`，binding SHA `1C3754BF3B3AE1F193E6D07271F057A477CE827AB2D6062D4E3059E88E9F809C`，source Tree 为 ec8，绑定镜像 `sha256:a38c93879aad00912bae19ffb52ad23c3bdfb96f6bae7c83f1c7d0eac812b925`；`query_only=1`、完整性检查为 `ok`、外键违规 0、四项逻辑引用计数均为 0，数据库文件 SHA `0B64510FA2CA57AD7C6C9A9CA3556A6F6898EE6A3D34E934192F288AC3A69439` 前后不变。该结果只证明停止态隔离快照，不证明迁移、回滚、生产或 NAS；旧 binding `9CB9144A2E893B14D6CB1C6989BA83C66DE83BA85141596B937BAE93F7708150` 仍只属于 T=4d91。

C10 资源窗口 CPU 21/30/45%、均值 32%、峰值 45%、RAM 最低 7.998 GiB，门仅为诊断资源 PASS；不构成性能放行。随后浏览器预检因 DPR 原始值 `0.9999999801317828` 不等于 1 而 BLOCKED；videoCount=0，未 arm、未 click、无媒体样本。停止操作已确认 STOPPED，source guard 未变。正式 P-03 仍为 30/40 FAIL、最差 5180.254 ms；首帧门未闭合。

候选测试账本的 PASS 仅限八项构建/测试，整体候选验收、最终独立复审、commit/push、最新 Pro、RC 和发布均 BLOCKED/未创建。当前候选文件与 WIP 尚未形成新的最终 reviewed Tree；不把已通过的开发检查、有限 Runtime 或旧历史结论扩大为交付 PASS。
