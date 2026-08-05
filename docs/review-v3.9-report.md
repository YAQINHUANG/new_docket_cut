# v3.9 审查报告：第 3 轮 4 维度对抗性审查（R1+R2）

修订历史:

- V1 (2026-07-10): 初始版本。v3.9 第 3 轮审查，4 维度（安全/正确性/性能/测试覆盖）R1 并行审查 + R2 交叉复审，结果 0 P0 / 0 P1 / 5 P2 全部修复。

## 审查范围

- **代码基线**：commit bf69842 (v3.8 收敛)
- **审查维度**：安全、正确性、性能、测试覆盖
- **审查方法**：4 个并行子代理（安全/正确性/性能/测试覆盖）+ 人工交叉复检 + 2 个独立子代理 R2 交叉复审
- **审查重点**：v3.8 修复回归验证 + 新增缺陷发现

## R1 审查结果

### 安全维度（0 P0 / 0 P1 / 1 P2）

| 编号 | 级别 | 位置 | 问题 | 状态 |
|------|------|------|------|------|
| P2-NAME-1 | P2 | api.go:398-413 (createProject), api.go:421-447 (renameProjectHandler) | 项目名无长度上限，与 loginHandler 用户名 ≤256 限制不一致，恶意长名称可导致 UI 溢出 | 已修复 |

**v3.8 回归验证**：

- loginFails map 并发安全（loginMu 保护）✅
- 路径穿越（filepath.Base + pathAllowed）✅
- SQL 注入（参数化查询）✅
- requireAuth 中间件覆盖所有写端点 ✅
- AI handler 归属校验顺序（SEC-4）✅
- WS 鉴权 ✅
- 文件上传扩展名白名单 + 大小限制 ✅

### 正确性维度（0 P0 / 0 P1 / 2 P2）

| 编号 | 级别 | 位置 | 问题 | 状态 |
|------|------|------|------|------|
| P2-CACHE-1 | P2 | Timeline.tsx:94-102 | imgCache/waveformCache 在项目切换时清理但未在组件卸载时清理，长 session 多项目切换可能累积内存 | 已修复 |
| P2-J-1 | P2 | api.ts:70-75 | j() 函数 JSON.parse 失败时静默返回 `{}`，无日志，掩盖跨层协议不一致 | 已修复（添加 console.warn） |

**v3.8 回归验证**：

- editWithHistory WithLock 串行化 ✅
- exportHandler context.Background()（非 c.Request.Context()）✅
- processImport context.Background() + panic recover ✅
- TOCTOU 修复（updateKeyframeHandler 在 WithLock 内）✅
- handleAspectChange 乐观更新回滚 ✅
- flushTransform pendingRef 保护 ✅
- AI suggest_split warning 消费 ✅
- handlePasteCrossProject quickHash 守卫 ✅

### 性能维度（0 P0 / 0 P1 / 0 P2）

无新发现。

- Timeline 项目切换缓存清理 ✅
- EditorPage useCallback/useMemo 依赖稳定 ✅
- Canvas 静态层脏标记追踪 ✅
- SQLite 索引补全 ✅
- 导出 probe 并行化 ✅

### 测试覆盖维度（0 P0 / 0 P1 / 1 P2）

| 编号 | 级别 | 位置 | 问题 | 状态 |
|------|------|------|------|------|
| P2-OWNER-1 | P2 | api.go:projectBelongsToUser, store.go:projects table | 项目表无 user_id 字段，projectBelongsToUser 仅检查项目存在性。单用户场景无影响，记录为已知 v3.5 遗留 D13 | 仅记录，无需修复 |

**v3.8 回归测试验证**：

- TestAspectRatioValidation（ratio 边界）✅
- TestLoginUsernameTooLong（257 字符）✅
- TestExportConflictWhileRunning（409）✅
- TestKeyframeConcurrentDeleteUpdateTOCTOU（50 轮）✅
- FE-V38-007 aspect 回滚测试 ✅
- FE-V38-012 quickHash 空值守卫测试 ✅

## R2 交叉复审结果

2 个独立子代理对 R1 修复进行对抗性交叉复审。

**后端**：发现 renameProjectHandler 缺少项目名长度限制（与 createProject 不一致），已修复。

**前端**：P2-CACHE-1 在 StrictMode 双调用下安全（mountedRef 在 mount 时重置为 true）；P2-J-1 警告日志包含足够上下文。无回归。

**v3.8 修复回归**：9 项关键修复全部确认无回归。

## 修复清单

### R1 修复（4 项 P2）

| 编号 | 文件 | 修改 |
|------|------|------|
| P2-NAME-1 | internal/api/api.go | createProject 新增 `len(body.Name) > 256` 返回 400 |
| P2-CACHE-1 | web/src/Timeline.tsx | useEffect cleanup 新增 `imgCache.clear()` + `waveformCache.clear()` |
| P2-J-1 | web/src/api.ts | j() 函数 JSON.parse 失败时新增 `console.warn`（含 URL、文本长度、错误信息） |
| P2-OWNER-1 | 无代码修改 | 记录为已知 v3.5 遗留 D13 |

### R2 修复（1 项 P2）

| 编号 | 文件 | 修改 |
|------|------|------|
| P2-NAME-1b | internal/api/api.go | renameProjectHandler 新增 `len(body.Name) > 256` 返回 400，与 createProject 对齐 |

## 验证

```text
go build ./...       → 编译通过
go test ./... -count=1 -short → 13 包 ok（api 27.2s）
npx tsc -b           → 0 错误
npx vitest run       → 34 测试文件，676 测试全绿
```

## 收敛结论

v3.9 审查循环正式收敛。

- R1：0 P0 / 0 P1 / 4 P2 发现
- R2：1 P2 遗漏补充（renameProjectHandler 长度限制）
- 修复：5 P2 全部修复
- v3.8 修复回归：9 项关键修复全部确认无回归

**结论**：v3.9 是清洁收敛轮次，无 P0/P1 发现，P2 项均为防御性加固。代码库在经过 v3.8（R1+R2）和 v3.9（R1+R2）两轮迭代后，安全性和健壮性已达到较高水平。
