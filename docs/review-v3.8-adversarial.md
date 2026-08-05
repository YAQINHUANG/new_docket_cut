# 对抗性红队审查报告 v3.8

> 红队视角：假设攻击者/异常用户/弱网/低端机/狂点/快速切项目/异常输入
> 日期：2026-07-10
> 范围：v3.7 → v3.8 修复后的全量回归对抗性审查
> 方法论：4 维度并行（安全/正确性/性能/测试覆盖），R1 发现 + R2 修复后回归

---

## 1. 红队假设矩阵

| 假设 | 应用场景 | 发现 |
|------|----------|------|
| 多租户低权限账号 | A 用户访问 B 用户资源 | SEC-4 AI handler 归属校验前置已闭合；OPEN-8 projectBelongsToUser 不校验 userID（单用户设计风险） |
| 弱网 | 超时/重试/取消 | P0-1 exportHandler context 取消回归已修复；R2-CORR-1 flushTransform 瞬时失败数据丢失已修复 |
| 狂点 | 并发请求导致数据撕裂 | P2-6 keyframe TOCTOU 已修复；editWithHistory WithLock 串行化已覆盖 |
| 快速切项目 | A→B→C 旧响应覆盖新响应 | FE-V38-005 缓存清理已修复；refreshReqId/aiReqId 竞态保护已覆盖 |
| 异常输入 | 负数/超大数/空字符串/NaN | SEC-1 ratio 上界已修复；FE-V38-010/011 scale 钳制已修复；FE-V38-012 quickHash 空值已修复 |
| 卸载中途 | 异步请求返回时组件已卸载 | FE-V38-008 卸载保护已修复；mountedRef 完整覆盖 |
| 跨层协议不一致 | 前端类型与后端响应不符 | FE-V38-001/002/004/006 类型对齐已修复 |
| 资源耗尽 | map/缓存无界增长 | SEC-3 loginFails 清理已修复；FE-V38-005 缓存清理已修复；OPEN-2 imgCache LRU 待加 |

---

## 2. 红队发现（按攻击面分类）

### 2.1 Context 生命周期攻击面

#### A1 — exportHandler context 取消回归（P0-1，已修复）

**攻击链**：

1. 用户点击"导出"，HTTP 请求到达 exportHandler
2. handler 启动 goroutine 执行 ffmpeg，传入 `c.Request.Context()`
3. handler 返回 HTTP 202（ServeHTTP 结束），`c.Request.Context()` 被取消
4. goroutine 内的 ffmpeg 收到 SIGKILL，导出静默失败
5. 用户看到"导出失败"，但不知原因是 HTTP 响应返回导致 context 取消

**根因**：v3.7 P1-2 修复引入的回归——将 exportV2 从同步改为异步时，错误地复用了请求 context。

**修复**：改用 `context.WithTimeout(context.Background(), 60*time.Minute)`，与 processImport 对齐。probe 阶段仍用 `c.Request.Context()`（同步执行，context 尚未取消）是正确的。

**红队评价**：这是最危险的回归类型——功能"看起来"在工作（probe 成功、导出目录创建成功），但核心 ffmpeg 步骤被静默杀死。用户无法通过日志快速定位，因为 ffmpeg 被 SIGKILL 不产生正常退出码。

#### A2 — flushTransform 瞬时失败数据丢失（R2-CORR-1，已修复）

**攻击链**：

1. 用户拖动 transform 滑块，防抖 800ms 后触发 flushTransform
2. flushTransform 清空 `pendingRef.current = null`（line 318）
3. 调用 `apiSetTransform`，此时网络瞬时抖动 → 请求失败
4. catch 块注释"下次保存重试"，但 pendingRef 已为 null
5. 用户不再次修改 transform，切换到另一个片段
6. 该次 transform 变更永久丢失

**修复**：改为成功后清空、失败时恢复 `pendingRef.current = p`。

**红队评价**：典型的"注释与实现不符"缺陷。代码审查时容易因为注释"下次保存重试"而认为已处理，实际数据已丢失。flushColor/flushVolume 不受此影响（数据在 colorRef/volumeRef 中保留，下次编辑会重新触发防抖）。

### 2.2 越权与归属攻击面

#### A3 — AI handler 归属校验顺序（SEC-4，已修复）

**攻击链**：

1. 攻击者请求 `/api/projects/99999/ai-suggestion`（不存在的项目）
2. `refreshSessionLock(c, 99999)` 先执行，为不存在的项目续期会话锁
3. `projectBelongsToUser(99999)` 返回 false，返回 404
4. 但会话锁已被错误续期，可能影响其他项目的锁状态

**修复**：将 `projectBelongsToUser` 移到 `refreshSessionLock` 之前，7 个 AI handler 全部修正。

**红队评价**：虽然实际影响有限（会话锁续期不会导致数据损坏），但违反了"先校验后操作"的安全原则。攻击者可以通过大量请求不存在的项目 ID 来干扰会话锁管理。

#### A4 — suggestion/plan 跨项目越权（已闭合）

`acceptAISuggestionHandler` 和 `rejectAISuggestionHandler` 额外校验 `sug.ProjectID != pid`，防止通过合法项目 ID 访问其他项目的 suggestion。`applyAIPlanHandler` 同样校验 `plan.ProjectID != pid`。

### 2.3 异常输入攻击面

#### A5 — aspectHandler 比例分量无上界（SEC-1，已修复）

**攻击链**：

1. 用户（或脚本）提交 `aspect = "100000:1"`
2. `strconv.Atoi` 解析成功，w=100000, h=1
3. 导出时 ffmpeg 按此比例计算分辨率 → 极大值 → OOM 或磁盘耗尽

**修复**：限制 w/h 为 1-32 正整数。

#### A6 — scale 输入无下限/上限（FE-V38-010/011，已修复）

**攻击链（下限）**：

1. 用户在 ParamPanel 输入 scale=0 或负值
2. transform.scale=0 → 画面消失（CSS scale(0)）
3. 用户困惑，不知如何恢复

**攻击链（上限）**：

1. 用户多次采纳 suggest_zoom AI 建议
2. 每次放大 1.2 倍，10 次后 scale=6.2，20 次后 scale=38.3
3. 画面极度放大，性能下降

**修复**：ParamPanel `Math.max(0.1, val)`；suggest_zoom `Math.min(10, ...)`。

#### A7 — quickHash 空值导致不友好 404（FE-V38-012，已修复）

**攻击链**：

1. 源文件因 stat 失败或导入异常导致 quick_hash 为空
2. 用户点击"跨项目粘贴"
3. 前端发送 `quick_hash: ""` 给后端
4. 后端 FindSourceByHash 查询空字符串 → 返回 404
5. 用户看到"未找到"但不知原因是源文件缺少哈希

**修复**：前端加 `!cb.quickHash` 守卫，直接提示"源文件缺少快速哈希，无法跨项目粘贴"。

### 2.4 资源耗尽攻击面

#### A8 — loginFails map 无界增长（SEC-3，已修复）

**攻击链**：

1. 攻击者使用不同用户名持续尝试登录（每次换一个随机用户名）
2. 每个失败的用户名作为 key 存入 loginFails map
3. 长时间攻击后 map 膨胀至数十万条目 → 内存耗尽

**修复**：loginFails 超 10000 条时清理已过期条目（`lockedUntil` 已过期的）。

#### A9 — loginHandler 用户名超长（SEC-3，已修复）

**攻击链**：

1. 攻击者提交 1MB 长度的用户名
2. 作为 map key 存储 → 每个 key 1MB，10000 个 key = 10GB

**修复**：限制用户名 ≤256 字符。

### 2.5 跨层协议攻击面

#### A10 — AISuggestionResult.suggestion_id 类型谎言（FE-V38-006，已修复）

**攻击链**：

1. 后端 suggest_keep 类型不返回 suggestion_id（无 DB 记录）
2. 前端类型声明 `suggestion_id: number`（必选）
3. 前端 `acceptAISuggestion(pid, sid)` 传入 undefined → 运行时 NaN 或 500
4. 或前端代码因类型假设不检查 undefined → 调用 API 失败

**修复**：类型改为 `suggestion_id?: number`；accept/reject 路径加 `sid !== undefined` 守卫。

#### A11 — OrphanItem.size 类型谎言（FE-V38-001，已修复）

后端 stat 失败时 size 字段缺失，前端类型声明为必选。修复为 `size?: number`，fmtSize 签名对齐。

### 2.6 TOCTOU 竞争攻击面

#### A12 — updateKeyframeHandler TOCTOU（P2-6，已修复）

**攻击链**：

1. 线程 A 调用 `updateKeyframe(kid=1, value=0.5)`
2. handler 在 WithLock 外执行 `GetKeyframe(1)` → 成功，existing.keyframe 存在
3. 线程 B 调用 `deleteKeyframe(kid=1)` → 在 WithLock 内删除成功
4. 线程 A 进入 WithLock，执行 `UpdateKeyframe(1, 0.5)` → 更新 0 行（keyframe 已不存在）
5. handler 返回 200 OK，用户以为更新成功

**修复**：GetKeyframe 移入 WithLock 内，sql.ErrNoRows 转为 404。

**测试验证**：`TestKeyframeConcurrentDeleteUpdateTOCTOU` — 50 轮并发 delete + update，验证 update 始终返回 200 或 404（从不返回 500 或静默 0 行更新）。

### 2.7 测试假阳性攻击面

#### A13 — suggest_keep 测试 mock 假阳性（R2-TEST-1，已修复）

**攻击链**：

1. 测试 mock `getAISuggestion` 返回 `{ suggestion_id: 1, type: "suggest_keep" }`
2. 但后端 suggest_keep 实际不返回 suggestion_id
3. 测试通过（验证气泡不渲染），但未覆盖 `sid === undefined` 分支
4. 若未来修改 AISuggestionBubble 对 suggest_keep 也渲染按钮，测试仍会通过（因为 sid=1 不是 undefined）
5. 但生产环境中 sid=undefined，accept 路径会出错

**修复**：mock 改为 `{ type: "suggest_keep" }`（无 suggestion_id）。

#### A14 — mockListSources 缺少 quick_hash（R2-TEST-2，已修复）

默认 mock source 不含 `quick_hash`，导致 FE-V38-012 守卫在其他测试中误拦截跨项目粘贴路径。测试通过是因为没有测试触发跨项目粘贴，但若有人添加此类测试会遇到莫名其妙的失败。

**修复**：默认 mock 补全 `quick_hash: "abc"`。

---

## 3. 并发导出冲突验证

### A15 — exportHandler 409 Conflict（R2-TEST-5，已补测试）

**验证场景**：

1. 预置 `s.exports[pid] = &expState{Status: "running"}`
2. POST `/api/projects/:id/export`
3. 验证返回 409 Conflict + `"export already in progress"`
4. 验证失败路径清理：`UpdateExport(rec.ID, "", "failed")` + `os.RemoveAll(cmdDir)`

**测试结果**：`TestExportConflictWhileRunning` 通过。

---

## 4. 仍开放的攻击面（P2，不阻塞发布）

| 攻击面 | 风险 | 条件 |
|--------|------|------|
| err.Error() 泄露内部信息 | 公网部署时可能泄露 DB 错误/路径 | 单用户 NAS 场景风险可控 |
| projectBelongsToUser 不校验 userID | 多用户场景下 IDOR | 当前单用户设计 |
| imgCache 无 LRU | 大项目内存累积 | 几十个 source 才有明显影响 |
| FFmpeg 无进程组管理 | 硬件加速场景可能产生孤儿子进程 | ffmpeg 通常不派生子进程 |

---

## 5. 收敛结论

v3.8 红队审查覆盖了 14 个攻击面（A1-A14），全部已修复并补测试验证。4 个 P2 开放攻击面均需特定条件触发（公网部署/多用户/超大项目/硬件加速），在当前单用户 NAS 部署场景下不构成可利用漏洞。

红队评价：收敛，无 P0/P1 遗留攻击面。
