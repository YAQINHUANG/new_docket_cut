# V72 前端 lint 门禁收口

**修订历史:**

- V1 (2026-08-05): 按 RED→GREEN 收口 React/TypeScript lint 阻断，保留行为和外部验收边界。

## 范围

只处理 `web` lint 的真实错误和可证明的规则告警，不改变导入、时间线、导出或会话锁业务契约；后端和真实设备/NAS 验收不在本切片内。

## RED

- `npm run lint` 初始为 `81 errors / 54 warnings`。
- 生产问题包括 EditorPage 渲染阶段写入 ref、多个 effect/回调依赖缺失、Projects/App 的同步状态 effect，以及 Timeline/SourcePreviewModal 清理期间直接读取 ref。
- 测试/基线问题包括 `any` 夹具、未使用参数、canvas mock 类型、无用变量、空 catch 和旧 smoke `eslint-disable`。

## 最小实现

- 新增 `useLatest`，把 EditorPage 的最新值 ref 更新放入 effect，保留异步回滚和卸载 flush 语义。
- 使用 ESLint 提供的精确依赖建议补齐 EditorPage 回调依赖；只对远端同步、片段切换和卸载最新值读取保留局部、带中文原因的规则例外。
- 用 `unknown as CanvasRenderingContext2D` 修正测试 mock 边界，fetch mock 保留真实 `Parameters<typeof fetch>` 签名；删除性能脚本无用变量和无效禁用指令。

## GREEN

- `npm.cmd test -- --run`：43 个测试文件、897 个测试通过。
- `npm.cmd run test:stress`：EditorPage 119 测试连续 10/10 通过。
- `npm.cmd run build`：`tsc -b` 和 Vite 构建通过。
- `npm.cmd run lint`：exit `0`，0 errors、0 warnings。
- CodeGraph：`196 files / 3,371 nodes / 8,278 edges`，index up to date。

## 未关闭边界

Windows Go race 仅复现到 Go 1.26.3 + MSYS2 UCRT64 的 TSan 影子内存 error 87，未进入测试代码；WSL 当前无 Go。该环境问题不冒充代码 race PASS。真实 SMB/NAS 阻塞 `ReadFile`/`Stat` 取消、大文件 HTTP 202 延迟、源变更和异常生命周期、可信 HTTPS/CA、实体设备/物理触控、真实账号与合规素材、弱网、P-03/P-04/P-08 真机性能以及 clean checkout/发布签名仍未验证。

## Git 状态

前序提交为 `bf97338`；本切片代码和文档仍为未提交 WIP，未执行新的 `git add`、`git commit` 或推送。
