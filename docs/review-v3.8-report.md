# v3.8 深度审查与对抗性修复报告

审查日期: 2026-07-10
基准: v3.7
审查员: AI (4 维度并行对抗性审查 R1+R2)
方法论: docs/superpowers/audit-checklist.md (安全/正确性/性能/测试覆盖)

---

## 一、本轮审查范围

v3.8 承接 v3.7 收敛状态，通过两轮 4 维度并行对抗性审查识别并修复剩余缺陷：

- **R1**：4 个并行审查 agent（安全/正确性/性能/测试覆盖），发现 1 P0 + 4 P1 + 6 P2 + 测试盲区
- **R2**：修复后回归审查，发现 2 P2 正确性 + 2 P1 测试假阳性 + 5 P1 测试缺口

---

## 二、R1 发现的问题与修复

### P0 严重（必须修复）

| ID | 问题 | 位置 | 修复 |
|----|------|------|------|
| P0-1 | exportHandler 的 exportV2 goroutine 使用 `c.Request.Context()`，HTTP 响应返回时即被取消，导致 ffmpeg 被 SIGKILL | internal/api/api.go | 改用 `context.WithTimeout(context.Background(), 60*time.Minute)`，与 processImport 对齐 |

### P1 重要（安全/正确性）

| ID | 问题 | 位置 | 修复 |
|----|------|------|------|
| SEC-1 | aspectHandler 未限制比例分量上界，100000:1 等极端值可导致导出 OOM | internal/api/api.go | 限制 w/h 为 1-32 正整数 |
| SEC-3 | loginHandler 未限制用户名长度，超长用户名作为 map key 导致内存膨胀；loginFails map 无界增长 | internal/api/api.go | 限制用户名 ≤256 字符；loginFails 超 10000 条时清理过期项 |
| SEC-4 | 7 个 AI handler 中 `refreshSessionLock` 在 `projectBelongsToUser` 之前，不存在的项目会错误续期会话锁 | internal/api/api.go | 将 projectBelongsToUser 移到 refreshSessionLock 之前 |
| P2-6 | updateKeyframeHandler 的 GetKeyframe 在 WithLock 之外，并发 deleteKeyframe 导致 TOCTOU（静默更新 0 行） | internal/api/api.go | GetKeyframe 移入 WithLock 内；引入 httpError 结构体传递 HTTP 级错误 |

### P2 次要（前端类型/健壮性）

| ID | 问题 | 修复 |
|----|------|------|
| FE-V38-001 | OrphanItem.size 前端类型为必选，但后端 stat 可能失败返回缺失 | 改为 `size?: number`；StoragePanel.fmtSize 签名对齐 |
| FE-V38-002 | UserAction 缺少 session_id/suggested_by_ai/before_state/after_state 字段 | 补全为可选字段 |
| FE-V38-004 | splitClip/duplicateClip/freezeClip 返回类型缺少 warning 字段 | 补全 `warning?: string`；前端消费并展示 |
| FE-V38-005 | Timeline.tsx 项目切换时未清理 imgCache/waveformCache，旧项目帧驻留内存 | render 期 prevPidRef 检测切换并 clear() |
| FE-V38-006 | AISuggestionResult.suggestion_id 为必选，但 suggest_keep 类型无 DB 记录 | 改为 `suggestion_id?: number`；accept/reject 路径加 sid 非空守卫 |
| FE-V38-007 | handleAspectChange 无乐观更新回滚，API 失败时 UI 状态与后端不一致 | 保存 oldRatio，catch 中 setAspectState(oldRatio) 回滚 |
| FE-V38-008 | ExportPage.getActionReport 无卸载保护 | 加 mountedRef 检查 |
| FE-V38-010 | ParamPanel scale 输入无下限，0/负值导致画面消失 | `Math.max(0.1, val)` 钳制 |
| FE-V38-011 | suggest_zoom 的 scale 无上限，多次采纳后过度放大 | `Math.min(10, ...)` 钳制 |
| FE-V38-012 | handlePasteCrossProject 未校验 quickHash，空字符串发给后端必然 404 | 加 `!cb.quickHash` 守卫 + 用户提示 |
| FE-V38-013 | AI 建议按钮缺少 aria-label | 补全 aria-label |

---

## 三、R2 发现的问题与修复

### P2 正确性

| ID | 问题 | 位置 | 修复 |
|----|------|------|------|
| R2-CORR-1 | flushTransform 在 API 调用前清空 pendingRef，瞬时网络失败时数据丢失（注释声称"下次保存重试"但 ref 已 null） | web/src/EditorPage.tsx | 改为成功后清空、失败时恢复 pendingRef |
| R2-CORR-2 | AI suggest_split 路径未消费 splitClip 返回的 warning 字段 | web/src/EditorPage.tsx | 捕获 editWarning 并加入 toast |

### P1 测试假阳性修复

| ID | 问题 | 修复 |
|----|------|------|
| R2-TEST-1 | suggest_keep 测试 mock 使用 `suggestion_id: 1`，与后端行为不符（suggest_keep 无 id），无法验证 `sid === undefined` 分支 | mock 改为 `{ type: "suggest_keep" }`（无 suggestion_id） |
| R2-TEST-2 | 默认 mockListSources 缺少 `quick_hash` 字段，导致 FE-V38-012 守卫误拦截其他测试的跨项目粘贴路径 | 默认 mock 补全 `quick_hash: "abc"` |

### P1 测试缺口补充

| ID | 缺口 | 新增测试 |
|----|------|------|
| R2-TEST-3 | aspectHandler ratio 1-32 校验无测试 | `TestAspectRatioValidation`（后端 api_test.go） |
| R2-TEST-4 | loginHandler username 256 限制无测试 | `TestLoginUsernameTooLong`（后端 security_round2_test.go） |
| R2-TEST-5 | exportHandler 409 并发冲突无测试 | `TestExportConflictWhileRunning`（后端 api_test.go） |
| R2-TEST-6 | updateKeyframeHandler TOCTOU 并发竞争无测试 | `TestKeyframeConcurrentDeleteUpdateTOCTOU`（后端 concurrency_round3_test.go） |
| R2-TEST-7 | handleAspectChange 回滚路径无前端测试 | `FE-V38-007: setAspect API 失败时比例回滚`（前端 EditorPage.test.tsx） |
| R2-TEST-8 | FE-V38-012 quickHash 空值守卫无测试 | `FE-V38-012: quick_hash 为空时阻止跨项目粘贴`（前端 EditorPage.test.tsx） |

---

## 四、仍开放的 P2 项（不影响正确性，后续迭代处理）

| ID | 问题 | 维度 | 风险评估 |
|----|------|------|------|
| OPEN-1 | `err.Error()` 直接返回客户端（30+ 处），可能泄露 DB 错误/文件路径 | 安全 | 单用户 NAS 场景风险可控，公网部署前需统一脱敏 |
| OPEN-2 | imgCache 无 LRU 上限，大项目（几十个 source）HTMLImageElement 累积 | 性能 | 非热路径，建议加 LRU 上限 200 |
| OPEN-3 | imgCache/waveformCache 清理放在 render body 而非 useEffect | 性能 | 代码规范，clear() 幂等无功能影响 |
| OPEN-4 | 图片卸载后仍加载完成，浪费带宽 | 性能 | 仅 P2 资源浪费，非内存泄漏 |
| OPEN-5 | CopyKeyframes 事务内逐条 INSERT | 性能 | 关键帧通常 <20，影响极小 |
| OPEN-6 | RefCount 查询无 `source_id` 索引 | 性能 | 非热路径，建议加 `idx_clips_source_id` |
| OPEN-7 | FFmpeg 无进程组管理（Setpgid） | 性能 | ffmpeg 通常不派生子进程，低风险 |
| OPEN-8 | projectBelongsToUser 不校验实际用户归属 | 安全 | 单用户设计，多用户扩展前需补 userID 校验 |

---

## 五、代码变更清单

### 后端 (Go)

- `internal/api/api.go`
  - P0-1: exportHandler context.Background() 修复
  - SEC-1: aspectHandler ratio 1-32 校验
  - SEC-3: loginHandler username ≤256 + loginFails 清理
  - SEC-4: 7 个 AI handler projectBelongsToUser 前置
  - P2-6: updateKeyframeHandler GetKeyframe 移入 WithLock
- `internal/api/helpers.go`
  - 新增 httpError 类型（WithLock 回调内传递 HTTP 错误）
- `internal/api/api_test.go`
  - TestAspectRatioValidation, TestExportConflictWhileRunning
- `internal/api/security_round2_test.go`
  - TestLoginUsernameTooLong
- `internal/api/concurrency_round3_test.go`
  - TestKeyframeConcurrentDeleteUpdateTOCTOU

### 前端 (React/TS)

- `web/src/api.ts`
  - AISuggestionResult.suggestion_id 改可选
  - OrphanItem.size 改可选
  - splitClip/duplicateClip/freezeClip 返回类型加 warning
  - UserAction 补全 session_id 等字段
- `web/src/EditorPage.tsx`
  - FE-V38-006: accept/reject 加 sid 非空守卫
  - FE-V38-007: handleAspectChange 乐观更新回滚
  - FE-V38-011: suggest_zoom scale 上限钳制
  - FE-V38-012: handlePasteCrossProject quickHash 校验
  - FE-V38-013: aria-label
  - R2-CORR-1: flushTransform pendingRef 失败恢复
  - R2-CORR-2: AI suggest_split 消费 warning
- `web/src/EditorPage.test.tsx`
  - suggest_keep mock 修正
  - 默认 mockListSources 补全 quick_hash
  - O-08 测试补全 quick_hash mock
  - 新增 FE-V38-012 quickHash 空值守卫测试
  - 新增 FE-V38-007 aspect 回滚测试
  - mockSetAspect 提取为可配置 mock
- `web/src/StoragePanel.tsx`
  - FE-V38-001: fmtSize 签名改为 `bytes?: number`
- `web/src/ParamPanel.tsx`
  - FE-V38-010: scale 下限钳制 `Math.max(0.1, val)`
- `web/src/Timeline.tsx`
  - FE-V38-005: 项目切换清理 imgCache/waveformCache
- `web/src/ExportPage.tsx`
  - FE-V38-008: getActionReport 卸载保护

---

## 六、验证结果

```text
# 前端
npx tsc -b → 0 errors
npx vitest run → 34 test files, 676 tests passed

# 后端
go build ./... → ok
go test ./... → all packages passed (含 4 个新增 P1 测试)
```

---

## 七、收敛结论

v3.8 经过两轮 4 维度对抗性审查，共修复 1 P0 + 4 P1 + 13 P2 缺陷，补充 6 个 P1 级测试，修复 2 个测试假阳性。无 P0/P1 遗留问题，8 个 P2 开放项均为低风险优化项（安全/性能/规范），不影响功能正确性与系统稳定性。

状态：收敛，可发布。
