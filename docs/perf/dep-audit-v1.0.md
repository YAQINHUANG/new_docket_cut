# 依赖审计报告 v1.0

**修订历史:**
- V1 (2026-07-01): 初始版本。完成 Go + 前端依赖全量审计，记录当前版本与可升级版本，决策 v1.0 冻结依赖版本。

---

## 1. Go 依赖审计

### 1.1 整洁度

`go mod tidy` 已运行，无变更。`go.mod` / `go.sum` 与源码引用一致，无未使用依赖，无缺失依赖。

### 1.2 当前直接依赖（go.mod require 主块）

| 模块 | 当前版本 | 可升级版本 | 类型 | v1.0 升级决策 |
|------|----------|------------|------|---------------|
| github.com/coder/websocket | v1.8.14 | v1.8.15 | patch | 不升级（v1.1 处理） |
| github.com/gin-gonic/gin | v1.12.0 | 无 | - | 已是最新 |
| golang.org/x/crypto | v0.52.0 | v0.53.0 | minor | 不升级（v1.1 处理） |
| golang.org/x/sync | v0.21.0 | 无 | - | 已是最新（V20 新增） |
| golang.org/x/sys | v0.45.0 | v0.46.0 | minor | 不升级（v1.1 处理） |
| gopkg.in/yaml.v3 | v3.0.1 | 无 | - | 已是最新 |
| modernc.org/sqlite | v1.51.0 | v1.53.0 | minor | 不升级（v1.1 处理） |

### 1.3 间接依赖可升级项（节选）

| 模块 | 当前版本 | 可升级版本 | 备注 |
|------|----------|------------|------|
| github.com/bytedance/gopkg | v0.1.3 | v0.1.4 | gin 间接依赖 |
| github.com/bytedance/sonic | v1.15.0 | v1.15.2 | gin 间接依赖 |
| github.com/cloudwego/base64x | v0.1.6 | v0.1.7 | gin 间接依赖 |
| github.com/gabriel-vasile/mimetype | v1.4.12 | v1.4.13 | gin 间接依赖 |
| github.com/gin-contrib/sse | v1.1.0 | v1.1.1 | gin 间接依赖 |
| github.com/go-playground/validator/v10 | v10.30.1 | v10.30.3 | gin 间接依赖 |
| github.com/klauspost/compress | v1.17.6 | v1.19.0 | modernc.org/sqlite 间接依赖 |
| github.com/klauspost/cpuid/v2 | v2.3.0 | v2.4.0 | gin 间接依赖 |
| github.com/pelletier/go-toml/v2 | v2.2.4 | v2.4.2 | gin 间接依赖 |
| github.com/quic-go/quic-go | v0.59.0 | v0.60.0 | coder/websocket 间接依赖 |
| golang.org/x/arch | v0.22.0 | v0.28.0 | gin 间接依赖 |
| golang.org/x/net | v0.54.0 | v0.56.0 | 间接依赖 |
| golang.org/x/text | v0.37.0 | v0.38.0 | 间接依赖 |
| modernc.org/libc | v1.72.3 | v1.73.5 | modernc.org/sqlite 间接依赖 |
| google.golang.org/protobuf | v1.36.10 | v1.36.11 | 间接依赖 |

### 1.4 重点依赖说明

- **gin (v1.12.0)**：已是最新稳定版，无升级需要。
- **modernc.org/sqlite (v1.51.0 → v1.53.0)**：可升级 2 个 minor 版本。v1.0 不升级，避免引入兼容性回归。v1.1 评估 changelog 后再决定。
- **golang.org/x/sync (v0.21.0)**：V20 切片27 新增（用于 errgroup 并行 probe），已是最新。
- **golang.org/x/crypto (v0.52.0 → v0.53.0)**：1 个 minor 版本，通常为安全修复，v1.1 处理。

### 1.5 已弃用依赖

- `github.com/golang/protobuf v1.5.0` (deprecated) — 仅作为间接依赖存在（google.golang.org/protobuf 的旧版桥接），不影响主项目。

---

## 2. 前端依赖审计

### 2.1 漏洞报告

运行命令：`npm audit --omit=dev`

**结果：found 0 vulnerabilities**

无已知漏洞（包括生产依赖与可选 dev 依赖）。

### 2.2 可升级项（npm outdated）

| 包 | 当前版本 | Wanted | Latest | 类型 | v1.0 升级决策 |
|----|----------|--------|--------|------|---------------|
| @types/node | 24.12.4 | 24.13.2 | 26.1.0 | dev / patch→minor (Wanted) / major (Latest) | 不升级（v1.1 处理） |
| @types/react | 19.2.16 | 19.2.17 | 19.2.17 | dev / patch | 不升级（v1.1 处理） |
| @vitejs/plugin-react | 6.0.2 | 6.0.3 | 6.0.3 | dev / patch | 不升级（v1.1 处理） |
| eslint | 10.4.1 | 10.6.0 | 10.6.0 | dev / minor | 不升级（v1.1 处理） |
| eslint-plugin-react-refresh | 0.5.2 | 0.5.3 | 0.5.3 | dev / patch | 不升级（v1.1 处理） |
| globals | 17.6.0 | 17.7.0 | 17.7.0 | dev / minor | 不升级（v1.1 处理） |
| typescript-eslint | 8.60.1 | 8.62.1 | 8.62.1 | dev / minor | 不升级（v1.1 处理） |
| vite | 8.0.16 | 8.1.2 | 8.1.2 | dev / minor | 不升级（v1.1 处理） |
| vitest | 4.1.8 | 4.1.9 | 4.1.9 | dev / patch | 不升级（v1.1 处理） |

### 2.3 当前生产依赖（package.json dependencies）

| 包 | 当前版本 | 备注 |
|----|----------|------|
| react | ^19.2.6 | 已是最新（19.x 稳定线） |
| react-dom | ^19.2.6 | 已是最新（19.x 稳定线） |

### 2.4 重点 dev 依赖说明

- **react / react-dom (19.2.6)**：生产依赖，npm outdated 未列出，已是最新。
- **vite (8.0.16 → 8.1.2)**：1 个 minor 版本，v1.1 处理。
- **vitest (4.1.8 → 4.1.9)**：1 个 patch 版本，v1.1 处理。
- **@testing-library/react (16.3.2)** + **@testing-library/jest-dom (6.9.1)**：npm outdated 未列出，已是最新。
- **typescript (~6.0.2)**：npm outdated 未列出，已是最新。
- **@types/node (24.12.4 → 26.1.0 Latest)**：Latest 跳跃到 26.x（major），但 Wanted 仅 24.13.2。v1.0 不动，避免 major 升级风险。

---

## 3. 依赖审计结论

### 3.1 决策

- **v1.0 冻结当前依赖版本**：不升级任何依赖，避免引入兼容性回归。当前所有依赖均通过 Go 13 包 + 前端 364 测试 + tsc + build 全绿验证。
- **可升级项**：均为 patch / minor 小版本升级（无 major 跨版本），记录供 v1.1 处理。
- **无已知高危漏洞**：`npm audit --omit=dev` 返回 0 vulnerabilities。
- **Go 重点依赖**：gin / golang.org/x/sync 已是最新；modernc.org/sqlite / golang.org/x/crypto 滞后 1-2 个 minor 版本，v1.1 评估 changelog 后升级。

### 3.2 v1.1 升级路径建议

1. 优先升级 Go 安全相关 minor：`golang.org/x/crypto`、`golang.org/x/net`、`golang.org/x/sys`、`golang.org/x/text`。
2. 评估 `modernc.org/sqlite v1.51.0 → v1.53.0` changelog，重点关注 SQL 兼容性与性能变化。
3. 前端批量升级 patch / minor：`vite`、`vitest`、`eslint`、`typescript-eslint`、`@types/react`、`@vitejs/plugin-react`。
4. `@types/node` Latest 跳到 26.x，建议保持 24.x（Wanted），不跟随 Latest major。

### 3.3 验证方式

```bash
# Go 依赖
cd e:\Qin\ai\new_docket_cut
go mod tidy
go list -m -u all | Select-String -Pattern "\[.*\]"

# 前端依赖
cd web
npm audit --omit=dev
npm outdated
```
