# 多维度代码审查报告 v3.1

> 持续审查循环第 2 轮（在 v3.0 首轮修复基础上继续推进）
> 日期：2026-07-09
> 范围：后端 `internal/api/api.go` 安全加固（F1 / F14 / F4）

## 1. 本轮目标

v3.0 第一轮审查已修复 6 项并登记了若干「后续轮次」高危项。本轮从登记清单中选取 **3 项确属真实控制失效的安全缺陷** 进行修复，并补充对抗性测试闭环：

| 编号 | 缺陷 | 严重度 | 状态 |
|------|------|--------|------|
| F1 | 跨项目 paste 源 IDOR：直传 `source_id` + `target_project_id` 可引用他人项目源 | P0 | ✅ 已修复 |
| F14 | 登录无暴力防护，可无限探测凭据 | P1 | ✅ 已修复 |
| F4 | 导出 `vcodec`/`bitrate` 无白名单，可传入异常编码参数 | P1 | ✅ 已修复 |

## 2. 测试基线（修复前）

- Go：`go test ./... -short` 全绿（13 包 ok）
- 前端：665 测试通过（v3.0 基线），`tsc`/`build` 绿

## 3. 缺陷详解与修复

### 3.1 F1 — 跨项目 paste 源 IDOR（P0）

**攻击路径**：`pasteHandler` 原逻辑为 `if !crossProject && src.ProjectID != pid { reject }`。
当客户端直传 `source_id`（受害者源 ID）+ `target_project_id`（攻击者自有项目）时，
`crossProject == true`，归属校验被跳过。`GetSource(sid)` 返回受害者源，随后把该源贴入攻击者项目，
攻击者即可通过导出读取受害者媒体文件路径，构成越权引用 + 媒体信息泄露。

**修复**：将校验改为无条件的 `if src.ProjectID != pid { reject }`。
合法的 O-08 跨项目粘贴始终经 `quick_hash` 分支在当前项目内 **复制** 源（`sid` 最终归属 `pid`），
因此该改动不会误伤合法流程；任何直传的外来 `source_id` 一律拒绝。

**验证**：`TestPasteRejectsForeignSource` 断言外来源 + `target_project_id` 返回 400，
对照组（自有源）返回 200。

### 3.2 F14 — 登录暴力防护（P1）

**攻击路径**：`login` 仅调用 `Auth.Check`，无失败计数 / 锁定，攻击者可无限速率探测密码。

**修复**：在 `server` 新增 `loginFails map[string]*loginFailInfo` + 独立 `loginMu`；
连续失败达到 `loginMaxFails = 5` 次后锁定 `loginLockDuration = 5min`，期间返回 429；
登录成功清除该用户名计数。惰性初始化 `loginFails` 以兼容测试直接构造 `server`。

**验证**：`TestLoginRateLimit`（5×401 → 429，锁定期内正确凭据仍 429）、
`TestLoginRateLimitResetsOnSuccess`（成功后计数清零，不继承历史失败）。

### 3.3 F4 — 导出 vcodec/bitrate 白名单（P1）

**攻击路径**：`export` 直接将 `body.VCodec`/`body.Bitrate` 以单 argv 形式传给 ffmpeg 的
`-c:v`/`-b:v`。虽因 argv 非 shell 而无命令注入风险，但历史值未加限制，攻击者可传入异常
编码器 / 码率触发资源耗尽或加载异常 bsf/codec。

**修复**：

- `allowedVideoCodecs` 白名单：`h264_qsv / hevc_qsv / libx264 / libx265 / mpeg4 / vp9 / av1`
- `validBitrate`：正则 `^\d{1,9}[kKmM]?$` + 量级上限（k≤1e6、M≤1000、无后缀≤1e9 bps）
- 在 ffmpeg 构造前返回 400，绝不进入编码流程

**验证**：`TestExportRejectsBadCodecAndBitrate`（非法 codec / 非法 bitrate → 400，
合法参数不被该项拦截）、`TestValidBitrateWhitelist`、`TestAllowedVideoCodecsWhitelist` 覆盖边界。

## 4. 本轮新增测试

| 测试 | 类型 | 覆盖 |
|------|------|------|
| TestLoginRateLimit | 集成 | F14 锁定触发与锁定期拒绝 |
| TestLoginRateLimitResetsOnSuccess | 集成 | F14 成功后计数清零 |
| TestPasteRejectsForeignSource | 集成 | F1 外来源拒绝 + 合法源放行 |
| TestExportRejectsBadCodecAndBitrate | 集成 | F4 非法参数 400 |
| TestValidBitrateWhitelist | 单元 | F4 bitrate 格式/量级边界 |
| TestAllowedVideoCodecsWhitelist | 单元 | F4 codec 白名单边界 |

## 5. 验证结果（修复后）

- `go test ./... -short`：全绿（13 包 ok），新增 6 测试通过
- 前端 `vitest run` + `tsc -b` + `build`：绿（基线 665 → 本轮无前端改动）

## 6. 仍登记、留待后续轮次

- F2 AI 计划 `clip_index` 漂移（split 后索引失效）
- F4-conc 并发读改写串行化（`editWithHistory` 不在 `WithLock` 内）
- F5 上传归属 + 关键帧校验 / 动画一致性
- F9 relink codec 匹配
- F7 快照内存放大
- F10/F11 关键帧范围 + 负时长片段
- B11 前端对抗用例补全

## 7. 结论

第 2 轮修复了 3 项确属真实控制失效的安全缺陷（1×P0 + 2×P1），均补充对抗性测试闭环，
全量测试通过。建议进入第 3 轮，优先处理 F4-conc（并发安全）与 F2（AI 计划索引一致性）。
