# v1.1 UI 重排版与素材库增强 Spec

**修订历史:**

- V1 (2026-07-06): 初始版本，定义 v1.1 的 4 Tab UI 原型。
- V2 (2026-07-27): 标记本文为历史 4 Tab 原型；当前权威入口改为需求文档 V14 的 6 Tab 实现。
- V3 (2026-08-03): v5.39 审核确认 L-17 的帧数/文件大小必须由后端真实元数据贯通到 UI；当前规范字段名统一为 `frame_count`/`file_size`，本文件仍仅作历史 UI 原型参考。

> **状态:** 历史 4 Tab 原型，不再是当前验收依据。当前权威入口为
> `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`
> V14，实际 UI 为 6 Tab（剪辑、移动、属性、AI、素材、导出）。

## Why

v1.0 发布后真机使用反馈暴露两个核心问题：

1. **UI 排版分散**：当前 EditorPage 是单页垂直滚动，视频预览/操作/时间线分散在长页面中，手机端单屏无法同时查看三区，频繁滚动降低编辑效率。
2. **素材库信息不全 + 无预览**：SourceLibrary 仅显示分辨率/帧率/格式/时长/码率，缺帧数/文件大小；无视频缩略图预览；无独立预览播放功能（仅 Timeline 间接预览）。
3. **预览播放区无进度条**：PreviewPlayer 仅靠 Timeline seek，缺独立进度条拖动手柄，无法快速定位片段内时间点。

## What Changes

### UI 重排版（不删减原有功能）

- **历史设计（视觉）** 本原型曾将 EditorPage 设计为 4 Tab：剪辑/属性/素材/导出；当前实现已演进为 6 Tab
- 剪辑模式：预览区 + 控制条 + ClipToolbar(8) + 跳剪辑点(7) + 磁吸/剪切/跨项目粘贴/粘贴属性 + 多选/AI 计划 + Timeline 同屏
- 属性模式：迷你预览 + 时间线 + 变换(比例下拉7/旋转90°/水平镜像/垂直翻转/X/Y/缩放/旋转+◇关键帧) + 适配4(contain/cover/custom/blur) + 属性操作4(重置/复制属性/粘贴属性/替换素材) + 组操作8 + 高级折叠
- 高级折叠 details：调色5项(亮度/对比度/饱和度/色温/色调)+◇3 关键帧 + 音量/静音 + 淡入淡出 + 倒放 + 调速 + freeze + AI 建议
- 组操作移到时间线下方（属性模式）
- 调速保留在预览控制条（1x 按钮，不删减）
- 粘贴属性在剪辑 Tab 保留入口（同时在属性 Tab 也有）
- 移除 "+ 标记" 按钮（V37 已屏蔽标记点前端入口）

### 素材库增强（新增）

- SourceLibrary 横向卡片：64×48 视频缩略图 + 时长 badge + 帧数/分辨率/帧率/格式/大小/码率 metadata
- status indicator（ready/missing/failed）
- 视频预览缩略图来源：strip_dir 第一帧（已存在）
- 新增预览播放弹窗（独立组件）：video + 自定义控制条（⏪▶⏩+倍数 0.5/1/2/4x+⛶）+ 可拖动进度条 + 时间码 + ×关闭
- "插入到当前之后" + "追加到末尾" + "预览" 3 按钮
- 空状态"暂无素材"

### 预览播放区进度条（新增）

- PreviewPlayer 增加可拖动进度条（底部）
- 白色圆形拖动手柄（14×14, 蓝边 #0a84ff + 阴影）
- 进度条与 Timeline seek 联动（拖动时同步 centerSec）
- 弱网降级 480p 标签保留

### 文档同步

- AGENTS.md 新增 V39 修订记录
- 需求文档新增 V10 修订（L-17 素材库增强 / L-18 预览进度条）
- 路线图 README 补切片 38
- CHANGELOG.md 新增 [v1.1] 章节
- next-phase-roadmap V5 归档说明

## Impact

- Affected specs: phase-8 v1.0 关闭后追加 v1.1
- Affected code:
  - 前端（主要修改）：`web/src/EditorPage.tsx`（Tab 模式重构）、`web/src/PreviewPlayer.tsx`（进度条）、`web/src/SourceLibrary.tsx`（横向卡片+预览弹窗）、`web/src/SourceBrowser.tsx`、`web/src/ParamPanel.tsx`（高级折叠）、`web/src/ClipToolbar.tsx`、`web/src/GroupToolbar.tsx`、`web/src/app.css`
  - 前端（新增）：可能新增 `web/src/SourcePreviewModal.tsx`
  - 后端：`ffprobe -count_frames` 与文件 stat 产出 `frame_count`/`file_size`，由 sources 迁移、Store 和 API 持久化返回
  - 文档：`AGENTS.md`、`CLAUDE.md`、`docs/superpowers/plans/README.md`（路线图）、`docs/requirements.md`、`CHANGELOG.md`、`docs/superpowers/plans/next-phase-roadmap.md`

## ADDED Requirements

### Requirement: 素材库帧数/时长/大小/格式显示

系统 SHALL 在素材库卡片中显示以下字段：文件名、状态(ready/missing/failed)、分辨率、帧率、格式、时长、帧数、文件大小、码率。

#### Scenario: 素材已就绪

- **WHEN** 素材 status === "ready"
- **THEN** 卡片显示 64×48 缩略图 + 时长 badge + 完整 metadata + "插入到当前之后"/"追加到末尾"/"预览" 3 按钮

#### Scenario: 素材缺失

- **WHEN** 素材 status === "missing"
- **THEN** 卡片显示红色 🚫 图标 + "missing" badge + "文件缺失" 文案 + opacity:0.6 + 不显示操作按钮

#### Scenario: 空素材库

- **WHEN** 素材列表为空
- **THEN** 显示"暂无素材"占位文案

### Requirement: 素材库视频预览画面

系统 SHALL 在素材库卡片左侧显示 64×48 视频缩略图，缩略图右下角显示时长 badge。

#### Scenario: 缩略图加载

- **WHEN** 素材有 strip_dir
- **THEN** 从 strip_dir 第一帧 tile 加载缩略图

#### Scenario: 缩略图加载失败

- **WHEN** 素材无 strip_dir 或加载失败
- **THEN** 显示默认 🎬 图标占位

### Requirement: 素材库预览播放弹窗

系统 SHALL 提供"预览"按钮打开独立弹窗，包含视频播放区+自定义控制条+可拖动进度条。

#### Scenario: 打开预览

- **WHEN** 用户点击"预览"按钮
- **THEN** 弹出全屏模态，显示文件名+分辨率+帧率标签 + video 元素 + 控制条 + 可拖动进度条

#### Scenario: 倍数播放

- **WHEN** 用户点击控制条"2x"按钮
- **THEN** 视频以 2x 速度播放，按钮循环 0.5/1/2/4x

#### Scenario: 进度条拖动

- **WHEN** 用户拖动进度条手柄
- **THEN** 视频 seek 到对应时间，时间码实时更新

#### Scenario: 关闭预览

- **WHEN** 用户点击 × 或 ESC
- **THEN** 关闭弹窗，释放 video 资源

### Requirement: 预览播放区进度条拖动

系统 SHALL 在 PreviewPlayer 底部增加可拖动进度条。

#### Scenario: 拖动定位

- **WHEN** 用户拖动进度条手柄
- **THEN** 预览视频 seek 到对应时间，Timeline 中线播放头同步移动

#### Scenario: 播放时进度更新

- **WHEN** 视频播放中
- **THEN** 进度条手柄按时间比例移动，时间码实时更新

### Requirement: Tab 模式切换

系统 SHALL 在 EditorPage 提供 4 个 Tab：剪辑/属性/素材/导出，单次只显示一个 Tab 内容。

#### Scenario: 切换 Tab

- **WHEN** 用户点击 Tab 标签
- **THEN** 切换到对应 Tab 内容，其他 Tab 隐藏，预览区保持迷你状态（属性/素材/导出 Tab）或展开状态（剪辑 Tab）

### Requirement: 高级折叠

系统 SHALL 在属性模式底部提供"高级"details 折叠区，包含：调色5项+◇3 关键帧 + 音量/静音 + 淡入淡出 + 倒放 + 调速 + freeze + AI 建议。

#### Scenario: 默认折叠

- **WHEN** 进入属性模式
- **THEN** 高级 details 默认折叠，仅显示 summary"▶ 高级（...）"

#### Scenario: 展开高级

- **WHEN** 用户点击 summary
- **THEN** 展开显示调色/音量/淡入淡出/倒放/调速/freeze/AI 建议等不常用操作

## MODIFIED Requirements

### Requirement: EditorPage 布局

本历史原型将原 EditorPage 单页垂直滚动改为 4 Tab 模式；当前验收以需求文档 V14 的 6 Tab 为准：

- 顶部导航（← 项目 + 编辑器 + 磁盘百分比）
- OfflineBanner/会话冲突横幅/StatusToasts（条件渲染，全 Tab 共享）
- 预览区（剪辑 Tab 30vh 展开 / 其他 Tab 5vh 迷你条）
- 历史 4 Tab 切换栏
- Tab 内容区
- 保持原有所有功能，仅重新排版

### Requirement: PreviewPlayer 控制条

保留原有 6 按钮（⏪▶️⏩10帧1x⛶），新增可拖动进度条（底部 progress bar）。

### Requirement: SourceLibrary 卡片

原纵向列表改为横向卡片（缩略图左 + 信息右 + 操作按钮列）。

### Requirement: ParamPanel 布局

原 ParamPanel 全部内容平铺改为：常用操作直接显示 + 不常用操作折叠到高级 details。

## REMOVED Requirements

### Requirement: "+ 标记" 按钮

**Reason**: V37 已屏蔽标记点前端入口，后端 markers 表保留兼容旧项目。
**Migration**: 后端 markers API 保留，前端不显示入口，旧项目数据无影响。

---

## 实施约束

- **不删减原有 UI**：所有原有按钮/输入框/显示信息均保留，仅重新排版
- **TDD**：每个新功能先写测试再实现
- **frequent commits**：每个 Task 完成后 commit
- **GUI 风格**：iOS 风暗色（#0a0a0c/#1c1c1e/#2c2c2e 三层灰，#0a84ff 蓝，圆角 8px）
- **触摸命中区**：所有按钮 minHeight ≥ 44px，fontSize ≥ 16px（防 iOS 聚焦缩放）
- **代码注释**：中文；标识符英文；commit message 中文

## Mockup 参考

完整 mockup 见 `.superpowers/brainstorm/182652089-1783354034/content/layout-full-v5.html`，经三路 subagent 审核完整度 95/100，所有功能已覆盖。
