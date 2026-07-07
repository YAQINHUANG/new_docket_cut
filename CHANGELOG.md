# Changelog

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 格式，版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [v1.4] - 2026-07-08

v1.4 最终质量闭环：基于第一性原理分析（正确性 > 完整性 > 交付），关闭 v1.3 登记的 2 项已知限制，补齐 L-11 手机原生 App 设计文档，完成 v1.4 文档闭环与 tag 发布。

### 新增
- **L-11 手机原生 App 设计文档**：Capacitor WebView 壳方案（docs/l-11-native-app-design.md），覆盖技术选型对比（Capacitor vs React Native vs 纯 WebView）、架构设计、平台支持、依赖清单、配置构建、离线支持、原生增强、实现路线图 10 节，经 4 维度对抗性审核修复 5 P0+6 P1（CORS/base URL/SameSite/TLS CA/路由清单等）

### 修复
- **K-1 SourceLibrary refresh 竞态保护**：引入 reqIdRef 模式（与 EditorPage refreshReqId/StoragePanel reqIdRef 一致），A→B→C 快速切换项目时旧响应不覆盖新响应
- **K-2 errorTimerRef 卸载清理**：EditorPage 卸载 cleanup 中 clearTimeout errorTimerRef
- **K-4 setLastAction 匿名 setTimeout 群统一**：引入 lastActionTimerRef 单 timer 复用模式，替换 34 处匿名 setTimeout，卸载时清理
- **4 维度审核 P1 修复**：setLastAction("") 副作用断言 + SourceLibrary afterEach 恢复 mock + 卸载 cleanup 补 setLastError/setLastAction 清空 + 注释措辞修正

### 测试
- 新增 4 测试：SourceLibrary A→B→C 竞态 + WS 推送竞态 + EditorPage 卸载清理 timer + clearLastActionSoon 单 timer 复用
- Go 13 包全绿 + 前端 461 测试全绿 + tsc 0 error + build 成功

## [v1.1] - 2026-07-02

v1.1 验证闭环与技术打磨：在 v1.0 基础上补全端到端冒烟测试、AI 建议采纳率统计闭环、真实素材性能基线、Canvas 渲染计数器、弱网自动化测试，并完成 v1.1 审核闭环修复（30 handler 补 projectBelongsToUser 校验、MaxGroupID 串行化、关键帧转移事务化等）。

### 新增
- **Docker E2E 冒烟测试**：smoke-e2e.go 16 步全链路（健康→登录→建项目→ffmpeg 生成素材→导入→等代理→加片段→开会话→split→transform→undo→redo→导出→轮询→清理），实测 16/16 PASS
- **suggested_by_ai 字段补全**：aiSessions sync.Map + acceptAISuggestionHandler 标记 + logActionSnapshot 检查，AI 建议采纳率统计闭环
- **真实素材性能基线**：gen-realistic-media.sh (noise=20, 126Mbps) + bench-export-realistic.sh (duration=58s PASS)，解决 testsrc 0s 失真问题
- **Canvas 渲染计数器**：Timeline 开发模式 staticCountRef/dynamicCountRef + setRenderCounts 驱动 div 显示，部分缓解 P-04 mock 模式限制
- **弱网自动化测试**：bench-weak-network.ts (Playwright 500ms/2000ms 延迟 + OfflineBanner role=alert 检测 + 恢复验证 + 录屏)，实测 2/3 PASS
- **4 Tab 模式**：EditorPage 改为剪辑/属性/素材/导出 4 Tab 切换，三区同屏不互斥，保留全部按钮/输入框不删减原有 UI
- **素材库增强**：素材库面板改为横向卡片网格，每张卡片显示 64×48 缩略图 + 帧数 + 时长 + 大小 + 格式；点击卡片打开预览播放弹窗 SourcePreviewModal（倍数播放+进度条拖动）
- **预览进度条**：PreviewPlayer 底部增加可拖动进度条，拖动时与 Timeline seek 联动（拖动进度条 → PreviewPlayer seek → Timeline 中线跟随）

### 变更
- **ParamPanel 高级折叠**：调色/音量/淡入淡出/倒放/调速/freeze/AI 建议等高级选项折叠到 `<details>` 元素，默认收起，点击展开；基础变换（X/Y/缩放/旋转/适配模式）保持常显
- **组操作位置**：GroupToolbar 从片段上下文位置移到时间线下方固定区域，便于整组操作时不遮挡时间线

### 移除
- **"+ 标记" 按钮**：V37 已屏蔽标记点前端入口（保留后端 markers 表和 API 兼容旧项目），UI 上同步移除 "+ 标记" 按钮避免误触

### 修复
- **P1 后端 5 项**：30 handler 加 projectBelongsToUser 校验 + MaxGroupID WithLock 串行化防竞态 + split/freeze TransferKeyframesTx 事务化 + Undo/Redo seq 精确删除 + auth session 7 天 TTL + logout 清理 aiSessions
- **P1 前端**：EditorPage 25 个 useCallback 优化含 online 守卫 + ref 模式
- **P2 后端 10 项**：serveFile ParseInt 403 + isPathWithinDir 边界 + importBatch 错误日志 + frameHandler sec 上限 + waveform -t 3600 + auth ConstantTimeCompare + config LLM Provider 校验等
- **P2 前端 5 项**：suggest_rotate 取模 360 + handleStep 防 speed=0 + adoption.rate NaN 防护 + pointerUp 重复代码提取
- **subagent 审核闭环**：4 维度（安全正确性/测试覆盖/性能回归/文档一致性）发现 12 handler 漏加 projectBelongsToUser 校验已全部补齐 + TransferKeyframesTx toClipID=0 测试 + main.go 启用 CleanupExpiredSessions 定期清理

### 性能基线更新（详见 docs/perf/baseline-v1.0.md V3）
- 限制 2（P-08 testsrc 失真）已修复：真实素材 noise=20 duration=58s PASS
- 限制 3（Canvas 分层未实测）部分修复：开发模式渲染计数器
- 限制 5（弱网未覆盖）部分修复：bench-weak-network.ts 覆盖 500ms/2000ms

### 测试覆盖
- Go 13 包全量测试通过
- 前端 372 测试通过（v1.0 为 364，新增 8 测试）
- TypeScript tsc -b + npm run build 全绿

### 已知限制
- 弱网自动化测试高延迟（2000ms）未触发 OfflineBanner（仅 500ms 触发成功，2000ms 场景待真机复核）
- 端到端 docker compose 验证因环境限制待用户后续执行（v1.1 已用 smoke-e2e.go 16 步全链路冒烟测试覆盖，实测 16/16 PASS）

## [v1.0] - 2026-07-01

手机端远程视频编辑器 v1.0 首次正式发布。Go (Gin) + React (Vite/TS) + SQLite + FFmpeg，Docker 部署，手机浏览器通过 Tailscale 远程访问 NAS。

### 核心功能
- 项目 CRUD + 素材导入（QuickHash 去重、FFprobe 探测、720p/480p 代理生成、strip 缩略图 tile 10×10）
- 时间线编辑：split/trim/delete/reorder/merge/duplicate + undo/redo（≥50 步快照栈）
- Canvas 时间线渲染（固定中线播放头、交替色块、自适应刻度尺、单指拖动 + 双指捏合缩放）
- Clip 变换（tx/ty/scale/rotation/fit_mode/flip_h/flip_v）入库 + CSS transform 预览
- 持久视频分组（group_id + 7 个纯函数 + API + 前后端）：新建/加入/移出/删除/复制/整组移动/解散
- 分辨率档位 480p/720p/1080p/2k/4K，按输出比例计算具体宽高
- 导出：从源裁剪 + 应用变换 + 音频拼接 + 重试 + 参数配置 + exports 记录管理

### P1 增强功能
- **L-01 调速持久化**：0.5/1/2/4x 预设，导出 setpts/atempo 链式
- **L-02 色彩调色**：亮度/对比度/饱和度/色温/色调，eq+colorbalance 导出 + CSS filter 预览
- **L-03 每段音量/静音**：滑块 + 静音按钮 + 防抖持久化
- **L-04 音频波形显示**：FFmpeg PCM 降采样 + JSON 缓存 + Timeline canvas 半透明镜像渲染
- **L-05 AI 学习剪辑策略**：5 维度操作模式分析 + 5 类个性化建议 + 在线学习 EMA 权重 + 采纳率统计
- **L-06 AI 策略计划生成**：DeepSeek 云端 + Ollama 本地多模态 + 生成/应用/拒绝 API + Timeline 计划层 overlay
- **L-07 AI 操作日志完整版**：before/after 快照 + 12+11 个 handler 埋点 + canvas 时间轴可视化 + 导出报告
- **L-08 关键帧动画**：keyframes 表 + CRUD API + 4 种缓动插值 + 导出 sendcmd 动态滤镜
- **L-09 模糊背景填充**：fit_mode=blur + boxblur 导出 + 模糊 video 层预览
- **L-10 音频淡入淡出**：afade 导出 + ParamPanel 输入
- **L-12 手机本地上传**：multipart 端点 + 扩展名白名单 + 2GB 限制
- **L-13 批量删除**：多选模式 + batch-delete API + 残组自动解散
- **L-14 定格**：freezeHandler 拆分插入单帧片段
- **L-15 倒放**：reverse 字段 + reverse/areverse 滤镜
- **L-16 标记点**：独立 markers 表 + CRUD + Timeline canvas 渲染 + 长按添加/删除

### 真机功能补齐
- 修剪手柄 24px 命中区 + 实时预览 + 视觉手柄 6px 竖条
- 磁吸对齐（8px 阈值 + 虚线辅助线 + 触觉反馈 + 视口过滤）
- 跨项目粘贴/剪切（quick_hash 匹配源 + 源副本避免孤儿引用）
- 跳剪辑点 + 缩放复位 + 首尾跳转

### 性能优化
- SQLite 11 个索引（7 核心 + 4 扩展），EXPLAIN QUERY PLAN 全部 USING INDEX
- Canvas 分层（静态层离屏 canvas + 动态层每帧重绘 + staticDirtyRef 脏标记）
- React.memo 包裹 11 个组件 + useMemo 稳定派生数据 + useCallback 稳定回调
- React.lazy 懒加载 ExportPage/SourceBrowser/SourceLibrary
- PreviewPlayer seek rAF 节流 + Timeline draw rAF 节流
- 导出 probe 并行化（errgroup + SetLimit(4)）
- 高 DPI 适配 + ResizeObserver 响应式

### 性能基线（详见 docs/perf/baseline-v1.0.md）
- P-03 中线帧 p95 = 286ms < 300ms ✅
- P-04 主线程单帧 p95 = 0.05ms < 16ms ✅（mock 模式）
- P-05 最大缩放条带渲染 100 tile JPEG 解码成功 ✅
- P-06 SSD 余量告警 free=19.3% low=true ✅
- P-08 1080p 导出 testsrc 19MB ✅（合成素材，真实素材待测）

### 安全加固
- /files/ 鉴权 + 路径穿越防护
- SQLite WAL 模式 + 事务化操作
- 会话锁 TTL + close 端点 + force acquire
- WebSocket OriginPatterns + 指数退避重连
- Cookie SameSite=Lax
- 导出/源/关键帧/标记点 全链路归属校验
- AI 计划/建议 projectBelongsToUser 校验
- session_id SHA-256 哈希存储防 token 泄露

### 测试覆盖
- Go 13 包全量测试通过
- 前端 372 测试通过
- TypeScript tsc -b + npm run build 全绿

### 已知限制
- L-11 手机原生 App 预留 v1.1+
- P-04 bench-render.ts 为 mock 模式，不反映真实 GPU/CPU 渲染时间（v1.1 新增 Canvas 渲染计数器部分缓解）
- P-08 bench-export.sh 使用 testsrc 合成素材（v1.1 已用真实素材 noise=20 重跑，duration=58s PASS）
- Canvas 分层未实测渲染次数对比（v1.1 新增开发模式 static/dynamic 渲染计数器）
- 真机性能数据待补充（需在真机浏览器运行 bench-touch.ts）
- 弱网场景与 4K 导出场景未在自动化测试中覆盖（v1.1 新增 bench-weak-network.ts 覆盖弱网，高延迟 2000ms 未触发 OfflineBanner 为已知限制；4K 仍待补充）
- bench-touch.ts 双指缩放退化为单指模拟（Playwright headless 限制）
- 端到端 docker compose 验证因环境限制待用户后续执行（v1.1 已用 smoke-e2e.go 16步全链路冒烟测试覆盖）

### 开发历程（切片 1-38）
- 切片 1-6：走路骨架 + 媒体管道 + 时间线编辑 + 预览变换 + 导出 + 加固
- 切片 7-10：分组 + 第二轮功能 + 项目管理 + 秒轴改造
- 切片 11-15：审核修复四阶段（P0/P1/P2/TDD）
- 切片 16-21：P1 五批功能（调速/调色/定格倒放标记点/波形上传/关键帧）
- 切片 22-24：切片21全量审核 P0/P1/P2 修复（30 项）
- 切片 25-26：L-07 AI 操作日志 + 多轮审核打磨
- 切片 27-30：P0 前置审核 + L-06 AI 策略 + L-05 AI 学习 + L-07 完整版 + 性能优化
- 切片 31-33：真机验证 + 首版核心功能补齐 + P2 批量修复
- 切片 34-35：V24 全量审核收尾 + 最终全面审核 + UX 打磨
- 切片 36：性能量化基线 + 真机测试降级方案
- 切片 37：v1.0 文档闭环 + tag 发布
- 切片 38：v1.1 验证闭环（Docker E2E 16步冒烟 PASS + suggested_by_ai 字段补全 + 真实素材基线 58s + Canvas 渲染计数器 + 弱网自动化测试 2/3 PASS）
