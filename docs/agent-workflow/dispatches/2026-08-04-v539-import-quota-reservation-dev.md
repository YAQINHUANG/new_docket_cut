# V30 导入 staging 配额预留切片

**修订历史:**

- V1 (2026-08-04): 初始切片计划；按 code-review-bugfix 工作流收口 staging 写入的配额预留与并发检查窗口。

## 目标

在不改变 `storage_quota_gb=0` 向后兼容语义的前提下，修复导入/重链 staging 写入的“配额检查通过后、多个任务同时复制”窗口。每个 staging 快照在复制前预留源文件大小，复制结束或失败均释放预留；并发检查必须把已预留字节纳入配额判断。

## 范围

- `internal/api/api.go`：增加受 `quotaCheckMu` 保护的 staging 配额预留与释放；`checkQuotaExceeded` 计入在途预留；`snapshotImportInputFromHandle` 在创建 staging 前预留源大小，并以 `defer` 释放。
- `internal/api/storage_v539_quota_reservation_test.go`：覆盖配额禁用、预留累加、超配额拒绝、释放后可再次预留和检查接口计入预留。
- `AGENTS.md`、`CLAUDE.md`、`CHANGELOG.md`、`docs/review-v5.39-development-report.md`：仅在代码与回归证据完成后同步 V163/V30 记录。

## 非目标与硬边界

- 不改变 P-06“系统不自动删除文件”的语义，不把配额预留当作真实磁盘空间保证。
- 不修改完整 ContentHash 算法或声称解决普通 Windows/SMB/NAS 单次 `ReadFile` 取消；该 P1 必须用授权 NAS/真实大文件测量。
- 不修改媒体根目录源文件，不把源文件大小直接当作最终代理/导出大小；预留只保护 staging 复制期间的并发写入预算。
- 不执行 Git 写操作。

## 内环门禁

1. 先以新增测试复现“预留未计入并发配额”的 RED。
2. 最小实现预留/释放，禁止顺手重构 quota 或 staging。
3. 定向测试 GREEN 后跑 Go 全量、vet、前端、CodeGraph、Markdownlint 和 5554 redroid 回归。
4. 独立只读审核确认没有 P0/P1 回归；再同步报告和阶段结论。

## 退出条件

- 配额为 0 时无额外行为，已有 staging/import/relink 回归保持通过。
- `usage.Total + reservedBytes + requestBytes` 超过配额时 fail-closed；释放必须幂等且不产生负数。
- 所有新增测试和既有全量软件门禁退出码为 0。
- 真实 NAS、实体设备、HTTPS、账号、素材、弱网、真机性能继续单独标记为外部门禁，不被本切片关闭。
