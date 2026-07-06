# v1.1 UI 重排版与素材库增强 验收检查清单

> 用于 Task 完成后逐项验证。所有检查项必须 ✅ 才能进入下一阶段。

## 任务 1: 文档同步

- [ ] AGENTS.md 新增 V39 修订记录，包含本次全部 UI 改动
- [ ] CLAUDE.md 同步至 V39，与 AGENTS.md 文本一致
- [ ] docs/requirements.md 新增 V10 修订，含 L-17 素材库增强 + L-18 预览进度条
- [ ] docs/superpowers/plans/README.md 路线图补切片 38 行
- [ ] CHANGELOG.md 新增 [v1.1] 独立章节（按 Keep a Changelog 格式）
- [ ] docs/superpowers/plans/next-phase-roadmap.md V5 归档说明更新

## 任务 2: PreviewPlayer 进度条

- [ ] PreviewPlayer 渲染进度条（role=slider, aria-label="进度"）
- [ ] 进度条有白色圆形拖动手柄（14×14, 蓝边 #0a84ff + 阴影）
- [ ] onPointerDown/Move/Up 实现拖动 seek
- [ ] 拖动时调用 onSeekSec，与 Timeline 中线播放头同步
- [ ] 播放时进度条手柄按时间比例移动
- [ ] 弱网降级 480p 标签保留
- [ ] 单元测试：进度条渲染 + 拖动 seek + 播放更新

## 任务 3: SourceLibrary 增强

- [ ] Source 类型扩展 frame_count + size_bytes 字段
- [ ] 卡片改为横向布局（缩略图左 64×48 + 信息中 + 按钮列右）
- [ ] 显示字段：文件名/状态/分辨率/帧率/格式/时长/帧数/大小/码率
- [ ] 缩略图来源 strip_dir 第一帧，加载失败显示 🎬 占位
- [ ] 时长 badge 显示在缩略图右下角
- [ ] status indicator 三态：ready(绿)/missing(红)/failed(黄)
- [ ] ready 显示 3 按钮：插入到当前之后/追加到末尾/预览
- [ ] missing 不显示操作按钮 + opacity:0.6 + "文件缺失"文案
- [ ] 空状态"暂无素材"
- [ ] 单元测试：横向卡片渲染 + missing 状态 + 空状态

## 任务 4: SourcePreviewModal 新组件

- [ ] SourcePreviewModal.tsx 文件已创建
- [ ] 弹窗显示文件名 + 分辨率 + 帧率标签
- [ ] video 元素正确加载 source proxy URL
- [ ] 控制条 5 按钮：⏪▶⏩+倍数+⛶
- [ ] 倍数循环 0.5/1/2/4x（点击切换）
- [ ] 进度条可拖动（pointer 事件）
- [ ] 时间码实时更新
- [ ] × 关闭按钮 + ESC 键监听关闭
- [ ] 卸载时 pause video + 释放 src
- [ ] SourceLibrary 集成预览弹窗（previewId state）
- [ ] 单元测试：弹窗渲染 + 倍数切换 + ESC 关闭 + 进度条拖动

## 任务 5: EditorPage Tab 重构

- [x] 4 Tab 切换栏：剪辑/属性/素材/导出
- [x] 当前 Tab 蓝色高亮（#0a84ff）+ 底部 2px 蓝边
- [x] Tab 切换时仅显示对应内容
- [x] 剪辑 Tab：预览 30vh + 控制条 + ClipToolbar(8) + 跳剪辑点(7) + 磁吸/剪切/跨项目粘贴/粘贴属性 + 多选/AI计划 + Timeline
- [x] 属性 Tab：迷你预览 5vh + ParamPanel + GroupToolbar（Timeline 18vh 暂未加入避免状态重复；高级折叠见 Task 6）
- [x] 素材 Tab：SourceBrowser + SourceLibrary（含预览弹窗）
- [x] 导出 Tab：ExportPage + ExportedList
- [x] 顶部导航保留：← 项目 + 编辑器 + 磁盘百分比
- [x] OfflineBanner/会话冲突/StatusToasts 全 Tab 共享
- [x] 移除 "+ 标记" 按钮（V37 已屏蔽）
- [x] 调速保留在预览控制条（1x 按钮）
- [x] 粘贴属性在剪辑 Tab 保留入口
- [x] 单元测试：Tab 切换 + 内容区显示

## 任务 6: ParamPanel 高级折叠

- [ ] 常用操作直接显示：变换（比例下拉7+旋转+翻转）+ XY/缩放/旋转输入框 + ◇关键帧 + 适配4 + 属性操作4
- [ ] 高级 details 默认折叠
- [ ] summary 文案"▶ 高级（调色5项◇3 + 音量/静音 + 淡入淡出 + 倒放 + 调速 + freeze + AI建议）"
- [ ] 展开后显示：调色5项（亮度/对比度/饱和度/色温/色调）+ ◇3 关键帧 + 音量/静音 + 淡入淡出 + 倒放 + 调速 + freeze + AI建议
- [ ] 组操作在时间线下方（属性 Tab）
- [ ] 单元测试：默认折叠 + 展开显示

## 任务 7: 综合测试 + 集成

- [ ] 前端全量测试 PASS（≥ 380 测试，新增 ~15 测试）
- [ ] tsc 类型检查 0 error
- [ ] npm run build 成功
- [ ] go test ./... -short PASS（无后端改动）
- [ ] 真机目视验证 4 Tab 切换正常
- [ ] 真机目视验证素材库横向卡片+预览弹窗
- [ ] 真机目视验证预览进度条拖动
- [ ] 真机目视验证高级折叠展开/收起

## GUI 风格规范

- [ ] iOS 风暗色：#0a0a0c/#1c1c1e/#2c2c2e 三层灰
- [ ] 主色 #0a84ff
- [ ] 圆角 8px
- [ ] 所有按钮 minHeight ≥ 44px
- [ ] 所有 input fontSize ≥ 16px（防 iOS 聚焦缩放）
- [ ] select 全局规则：min-height:44px, font-size:16px

## 不删减原有 UI 验证

- [ ] 输出比例下拉 7 个完整（16:9/9:16/4:3/3:4/1:1/21:9/9:21）
- [ ] ClipToolbar 8 按钮完整（分割/删除/合并/复制/Freeze/替换/撤销/重做）
- [ ] 跳剪辑点 4 按钮（开头/上一段/下一段/结尾）
- [ ] 左移/右移 2 按钮
- [ ] 磁吸开关 + 剪切 + 跨项目粘贴 + 粘贴属性 4 按钮
- [ ] 多选 + 批量删除 + AI 计划 3 按钮
- [ ] 帧步进按钮（◂1帧/1帧▸/步进选择）
- [ ] Timeline canvas 全部内容（strip 缩略图/音频波形/关键帧菱形/分组红框/片段 id/磁吸辅助线/拖动插入指示线/多选高亮/AI 计划 overlay/开发模式渲染计数器）
- [ ] 变换全部按钮（旋转90°/水平镜像/垂直翻转）
- [ ] XY/缩放/旋转 4 输入框 + ◇关键帧 2 个
- [ ] 适配 4 按钮（contain/cover/custom/blur）
- [ ] 属性操作 4 按钮（重置/复制属性/粘贴属性/替换素材）
- [ ] 组操作 8 按钮（新建/加入/移出/解散/复制/左移/右移/删除）
- [ ] 调色 5 项 + ◇3 关键帧
- [ ] 音量 + 静音
- [ ] 淡入/淡出
- [ ] 倒放
- [ ] 调速（预览控制条 + 高级）
- [ ] Freeze（高级）
- [ ] AI 建议区块（高级）
- [ ] 预览控制条 6 按钮（⏪▶️⏩10帧1x⛶）
- [ ] AISuggestionBubble
- [ ] AI 计划 overlay 接受/拒绝按钮
- [ ] 离线只读守卫覆盖全部写操作
- [ ] 会话锁续期覆盖全部 handler

## 代码注释规范

- [ ] 代码注释用中文
- [ ] 标识符用英文
- [ ] commit message 用中文
- [ ] 文件 UTF-8 无 BOM
