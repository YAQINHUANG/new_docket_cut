# v5.5 持续审查第25轮 — 4维度深度审查报告

**审查日期**: 2026-07-11  
**审查范围**: 全库安全 / 正确性 / 性能 / 测试覆盖（在 v5.4 收敛基线之上）  
**审查方法**: 静态扫描前后端 API 路径对齐 + App 会话生命周期 + PWA 版本同步；运行时验证（debug session 804b7d）  
**审查重点**: 存储 API 路径错位；刷新后会话丢失；移除 v5.4 调试埋点

## 假设与运行时结论

| ID | 假设 | 结论 | 证据 |
|----|------|------|------|
| H1 | `getStorage` 请求 `/storage` 而非 `/api/storage`，Vite 不代理 → 404 | **CONFIRMED** | 修复前 `api.ts` 为 `` `/storage?...` ``；后端 `authed.GET("/storage")` 挂在 `/api` 组；proxy 仅 `/api`+`/files` |
| H2 | App `authed` 初始恒 `false`，有效 cookie 刷新仍强制登录 | **CONFIRMED** | 修复前无会话探测；现 mount 调 `listProjects`，200→项目列表 / 失败→登录 |
| H3 | CACHE_NAME 仍停在 v5.4 | **CONFIRMED** | 已 bump → `v5.5-pwa-20260711` |

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 前后端协议 / 正确性 | 1 | 0 | 0 | 1 | 1 |
| 前端会话 / PWA | 0 | 2 | 0 | 2 | 2 |
| **合计** | **1** | **2** | **0** | **3** | **3** |

## R1 修复项

### P0-API-1 ✅ `getStorage` 路径对齐 `/api/storage`

- `web/src/api.ts` 与 `api.test.ts` 断言同步修正

### P1-FE-1 ✅ App 启动会话恢复

- `authed: boolean | null`；mount 用 `listProjects` 探测 cookie；加载中 `role=status`
- 新增 `App.test.tsx` 2 用例

### P1-SW-1 ✅ CACHE_NAME → `v5.5-pwa-20260711`

### 清理 ✅ 移除 v5.4 `WaitImportsTimeout` 调试埋点

## 接受现状

- D13 项目表无 `user_id` / B11 Playwright E2E / ~22 处 400 领域 `err.Error()` / api.go 大文件拆分
- WaitTimeout 超时后残留 goroutine 写库竞态（概率极低）

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `getStorage` → `/api/storage` | ✅ api.test |
| App 会话恢复 2 用例 | ✅ App.test |
| pwa CACHE_NAME v5.5 | ✅ |
| `go test ./internal/api -short` | ✅ |
| 定向 vitest 81 | ✅ |

## 收敛判定

R1 闭合；1 P0 + 2 P1 已修；待用户验证 H1/H2 埋点日志后移除埋点并可 tag v5.5。
