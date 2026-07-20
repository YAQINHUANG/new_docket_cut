# v5.17 对抗性审查 — resume 规格红队

**日期**: 2026-07-20  
**对象**: `2026-07-20-v5.17-export-resume-poc.md`（无业务代码）  
**基线**: v5.16.1

---

## 攻击面 / 决策面

| ID | 场景 | 结果 |
|----|------|------|
| A1 | 「用 progress% 直接 `-ss` 续编」绕过音画验证 | **闭合**：规格否决 R4-C 为生产路径；音画为 go/nogo |
| A2 | 取消后半成品已删仍声称可 resume | **闭合**：`cancelled` 不可 resume；R-CANCEL |
| A3 | RecoverStaleStatus 标 interrupted 后误自动续编 | **闭合**：默认保持 failed/interrupted；仅 POC 开关才探测段目录 |
| A4 | 新导出顶替旧任务时 resume 写脏 ExportID | **闭合**：§6.3 要求绑定 eid / finalize guard |
| A5 | 段文件占满 SSD 且自动 LRU 误删 | **闭合**：非目标不削弱 P-06；段清理仅终态/手动 |
| A6 | 有 sendcmd 关键帧时分段时间轴错位仍上线 | **闭合**：R-KF；POC 强制关键帧用例；失败则有关键帧禁用 resume |
| A7 | 「本轮必须写 POC」压过无反馈触发条件 | **闭合**：§4.2 跳过 POC + 复测触发表 |
| A8 | 规格默许生产 schema 迁移 | **闭合**：明确不默认 ALTER；旁路 JSON 可选 |

累计：本轮闭合 **8** 个决策/攻击面（承接 v5.16 累计语境，本轮专项）。

---

## 假阳性排查

- 「Docker 第一次 import 60s 仍 pending」→ 重试 120×2s 后 ready；非产品回归，记入 E2E 耗时说明。
- 「vitest StoragePanel 2 fail」→ localStorage 串扰 flake；单独重跑 PASS；与 resume 无关。

---

## 结论

对抗性审查支持规格结论：**不推荐生产 resume；本轮不做代码 POC**。无未闭合的 P0 决策漏洞。

**用户确认（2026-07-20）**：跳过 resume — No-Go 生产开启；本轮及当前阶段跳过代码 POC；§8 未获单独批准前不实现。
