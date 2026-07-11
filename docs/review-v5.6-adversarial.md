# v5.6 对抗性红队报告

**日期**: 2026-07-11  
**基线**: v5.5（累计攻击面 111）  
**本轮新增攻击面**: 7（全部闭合）→ **累计 118**

## 攻击面清单

| ID | 攻击 / 失败模式 | 严重度 | 状态 | 缓解 |
|----|-----------------|--------|------|------|
| A1 | append 后 undo 无法移除片段（历史污染） | P1 | ✅ | 先快照再 Replace 追加 |
| A2 | AI plan status 仍 pending 时重复 apply 双倍编辑 | P1 | ✅ | 同事务更新 status |
| A3 | 非 pending apply 返回 400 导致客户端错误重试 | P1 | ✅ | 200 幂等 |
| A4 | 弱网 listProjects 失败 → 强制登出有效 cookie | P1 | ✅ | AuthError vs 网络错误 |
| A5 | 共享设备无法主动失效 cookie | P1 | ✅ | 退出按钮 + logout API |
| A6 | 离线 Force acquire 写会话锁 | P1 | ✅ | online 守卫 |
| A7 | EditorPage 返回后 refresh setState | P1 | ✅ | aiMountedRef |

## 红队场景

1. 追加素材 → 撤销 → 时间线应回到空（或追加前状态）。
2. 已 applied 的 AI 计划再次 apply → 200 + skipped，clips 不变。
3. 断网刷新 → 「网络错误 / 重试」，不断开有效会话误判。
4. 项目页点「退出」→ 回到登录页。

## 结论

7 个新攻击面全部闭合；无残留 P0。已知债务（D13/B11 等）不变。
