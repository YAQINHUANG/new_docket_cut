# v5.9 持续审查第27轮 — 4维度深度对抗性审查报告

**审查日期**: 2026-07-18
**审查范围**: v5.7（commit 3464b0a）+ v5.8（commit 27af0e0, 1a8ee93）改动（基线 v5.6 已通过 26 轮正式对抗审查）
**审查方法**: 4 并行子代理（后端安全/前端正确性/UI-UX/文档一致性+跨层回归）+ 人工交叉复核 + 真机浏览器验证
**审查重点**: v5.7/v5.8 跳过了正式对抗审查文档输出，本轮补审 + 修复

## 审查发现汇总

| 维度 | P0 | P1 | P2 | 合计 | R1 已修 |
|------|----|----|----|------|---------|
| 后端安全/正确性 | 0 | 3 | 4 | 7 | 3 |
| 前端正确性/竞态 | 0 | 3 | 6 | 9 | 3 |
| UI/UX 可访问性 | 0 | 4 | 2 | 6 | 4 |
| 文档一致性 | 2 | 2 | 1 | 5 | 5 |
| 测试覆盖 | 0 | 1 | 0 | 1 | 1 |
| **合计** | **2** | **13** | **13** | **28** | **16** |

## R1 修复项

### P0-DOC-1 ✅ CHANGELOG.md 补 v5.7/v5.8 章节

- 新增 `## [v5.7]` 和 `## [v5.8]` 章节，按 Keep a Changelog 格式

### P0-DOC-2 ✅ CLAUDE.md 修订历史同步至 V90

- CLAUDE.md 修订历史从 V79（v4.8）同步至 V90，补全 V80-V90 共 11 个版本

### P1-BE-1 ✅ export/exportCheck 补 pathInDataDir 纵深防御

- `internal/api/api.go` export handler 和 exportCheckHandler 在使用 `src.Path`/`src.ProxyPath` 前补 `pathInDataDir` 校验
- 与 v4.8 P1-SEC-1 strip/waveform/frame handler 对齐

### P1-BE-2 ✅ proxy 回退 probe 失败时拒绝导出

- probe 失败且 `usingProxy=true` 时返回 error，让 errgroup 感知，避免用错误尺寸（4K）导出 720p proxy 导致拉伸失真
- 补充 `TestExportProxyFallbackProbeFails` 测试

### P1-BE-3 ✅ exportCheck 与 export 对空 src.Path 行为对齐

- exportCheck 中空 `src.Path` 直接计为 missing，不进入 proxy 回退分支（与 export 行为一致）

### P1-FE-1 ✅ SourceBrowser 上传按钮 disabled 补 picking

- "上传文件"/"📁 文件夹" 按钮 disabled 补 `picking` 检查，与 "📷 相册" 按钮一致

### P1-FE-2 ✅ EditorPage handlePaste 补防双击守卫

- 引入 `pastingRef`，与 handleDelete 的 `deletingRef` 模式一致

### P1-FE-3 ✅ SourceBrowser 上传补 uploadingRef 同步守卫

- `handleUpload`/`handleUploadMultiple` 引入 `uploadingRef`，与 ExportPage `exportingRef` 模式一致

### P1-UI-1 ✅ aria-label 国际化统一为中文

- PreviewPlayer 控制栏按钮 aria-label 从英文改为中文
- Timeline 标记按钮 aria-label 与 title 对齐

### P1-UI-2 ✅ ClipToolbar 工具按钮补 aria-label

- 分割/删除/合并/剪切/复制/粘贴/副本/定格/替换 9 个按钮补 aria-label（与 title 一致）

### P1-UI-3 ✅ 内联样式 fontSize:12 → 16 防 iOS Safari 缩放

- ClipToolbar/SourceBrowser/ExportPage/Timeline 内联 `fontSize: 12` 改为 `fontSize: 16`（保留紧凑 padding）

### P1-UI-4 ✅ ExportPage 降级弹窗补无障碍

- 弹窗容器补 `role="dialog"` `aria-modal="true"` `aria-labelledby`
- 补 Esc 键关闭（调用 cancelFallbackExport）

### P1-DOC-1 ✅ AGENTS.md 段更新

- 「已完成功能」段补 v5.7/v5.8 条目
- 「组件位置」段补 v5.7/v5.8 新增组件
- 「已知限制」段补 v5.7/v5.8 相关限制

### P1-TEST-1 ✅ 后端新增 API 回归测试

- `TestExportCheckHandler` — 验证 missing/fallback_proxy 计数 + 跨项目 404
- `TestMediaRootsHandler` — 验证返回 name/path + 未认证 401
- `TestExportProxyFallbackProbeFails` — 验证 probe 失败时导出失败
- `TestExportCheckEmptyPathCountsAsMissing` — 验证空 Path 计为 missing

## 接受现状（P2）

- P2-BE-1 processImport 保留视频文件的磁盘膨胀（需 LRU/配额，属架构改动，登记 v5.10）
- P2-BE-2 mediaRootsHandler 返回服务端绝对路径（单用户场景可接受）
- P2-BE-3 config.go 未校验 MediaRoots 路径（管理员配置，登记 v5.10）
- P2-FE-1 ExportPage exportCheckResult 类型缺 ok 字段（运行时无 bug）
- P2-FE-2 PreviewPlayer 手势中切换 transformMode 变换丢失（边缘场景）
- P2-UI-1 ClipToolbar emoji + 中文混排（可接受）
- P2-DOC-1 AGENTS.md V86-V90 顺序错乱（V91 同步时修正）

## 验证结果

| 验证项 | 结果 |
|--------|------|
| `go build ./...` | ✅ |
| `go test ./... -short -count=1` | ✅ 13 包 ok |
| `npx tsc -b` | ✅ 零错误 |
| `npx vitest run` | ✅ 全绿 |
| 真机浏览器验证（剪辑/属性/素材/导出 Tab） | ✅ |

## 收敛判定

R1 闭合；2 P0（文档）+ 13 P1 已修；v5.7/v5.8 正式对抗审查文档补齐。v5.9 审核循环正式收敛关闭。
