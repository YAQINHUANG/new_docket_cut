# v1.7 P2 审核报告

**审核日期**: 2026-07-08
**审核范围**: v1.6 代码变更（native.ts / main.tsx / Timeline.tsx / SourceBrowser.tsx / SettingsPanel.tsx / capacitor.config.json / network_security_config.xml / config.example.yaml）
**审核维度**: 4 维度并行 subagent（安全 / 正确性 / 性能 / 测试覆盖）

---

## 汇总

| 级别 | 安全 | 正确性 | 性能 | 测试覆盖 | 合计 |
|------|------|--------|------|----------|------|
| P0 | 0 | 0 | 2 | 8 | 10 |
| P1 | 2 | 4 | 7 | 12 | 25 |
| P2 | 8 | 10 | 8 | 7 | 33 |
| **合计** | 10 | 14 | 17 | 27 | 68 |

---

## P0 问题（10 项，必须修复）

### 性能 P0

| ID | 文件 | 问题 | 修复方案 |
|----|------|------|----------|
| P0-PERF-1 | main.tsx:13-43 | bootstrap 无超时保护，原生壳可能永久白屏（getNativePref hang 时 render 永不执行） | Promise.race 加 500ms 超时，超时降级 localStorage |
| P0-PERF-2 | Timeline.tsx:124-135 | 静态层每次滚动都全量重建（scrollSec 变化触发 drawStatic 重建+全量重绘缩略图/波形） | ✅ v1.8 切片61 已修复（静态层视口偏移 blit + MARGIN_PX 重建触发线） |

### 测试覆盖 P0

| ID | 文件 | 缺失场景 | 建议用例 |
|----|------|----------|----------|
| P0-TEST-1 | main.tsx:30-32 | bootstrap 外层 catch（getNativePref 抛错）未测 | mockRejectedValue + 验证 console.warn + createRoot 仍调用 |
| P0-TEST-2 | main.tsx:20 | bootstrap 内层 localStorage.getItem catch 未测 | mock getItem 抛错 + 验证不抛错 |
| P0-TEST-3 | main.tsx:27 | bootstrap localStorage.setItem catch 未测 | mock setItem 抛错 + 验证 setApiBase 仍调用 |
| P0-TEST-4 | SourceBrowser.tsx:95-102 | 相册按钮点击流程零覆盖 | 点击按钮 → pickVideoFromGallery → uploadSource 集成测试 |
| P0-TEST-5 | SourceBrowser.tsx:96-97 | 相册取消场景未测 | pickVideoFromGallery 返回 null + 验证不上传 |
| P0-TEST-6 | SettingsPanel.tsx:37 | setNativePref 拒绝未测 | mockRejectedValue + 验证 console.warn + localStorage 仍生效 |
| P0-TEST-7 | SettingsPanel.tsx:47 | removeNativePref 拒绝未测 | mockRejectedValue + 验证 console.warn + localStorage.removeItem 已执行 |
| P0-TEST-8 | Timeline.tsx:810-812 | snap 节流核心逻辑零覆盖 | 同一 snap 目标多次 pointermove 仅触发一次 haptic |

---

## P1 问题（25 项，应修复）

### 安全 P1

| ID | 文件 | 问题 | 修复方案 |
|----|------|------|----------|
| P1-SEC-1 | config.example.yaml:7-9 | 示例配置包含真实 bcrypt 哈希，默认凭据风险 | 改为占位符 "REPLACE_WITH_HASH" |
| P1-SEC-2 | SettingsPanel.tsx:17-27 | validate 允许 http: 协议，原生壳凭据明文传输风险 | 原生壳强制 https |

### 正确性 P1

| ID | 文件 | 问题 | 修复方案 |
|----|------|------|----------|
| P1-CORR-1 | Timeline.tsx:810-812 | snap 节流失效：闭包陈旧导致触觉机枪（snapLineSec 是 useState 闭包值，高频 pointermove 共享陈旧值） | 改用 ref 追踪上次 snap 目标 |
| P1-CORR-2 | main.tsx:17-29 | bootstrap 双写降级路径：Preferences 旧值覆盖 localStorage 新值（setNativePref 失败时 Preferences 残留旧值） | bootstrap 中 Preferences 与 localStorage 不一致时优先信任 localStorage |
| P1-CORR-3 | main.tsx:23 | bootstrap fire-and-forget 回写 Preferences 与 SettingsPanel.save 写写竞态 | 改为 await（接受极小启动延迟） |
| P1-CORR-4 | Timeline.tsx:837 | handlePointerUp 读取 dragReorder.indicatorX 闭包陈旧值，可能导致排序错位 | 用 ref 镜像最新 indicatorX |

### 性能 P1

| ID | 文件 | 问题 | 修复方案 |
|----|------|------|----------|
| P1-PERF-1 | native.ts:11-22 | hapticLight 每次调用 await 动态 import，snap 高频触发累积 microtask | 模块加载结果缓存到顶层变量 |
| P1-PERF-2 | Timeline.tsx:756-762 | pointermove 重复计算 clipStartsSec/gapsX/snapTargets.filter | useMemo 缓存 gapsX |
| P1-PERF-3 | Timeline.tsx:409-540 | draw useCallback 依赖项过多，函数引用频繁重建 | 改为 useRef 模式 |
| P1-PERF-4 | Timeline.tsx:161-164 | setImgVersion 被滥用为通用脏标记，命名混乱且触发不必要重渲染 | 新增独立 viewVersion state |
| P1-PERF-5 | SettingsPanel.tsx:33-37 | 双写在浏览器环境冗余 localStorage.setItem（setNativePref 内部又写一次） | setNativePref 浏览器分支改 no-op |
| P1-PERF-6 | SourceBrowser.tsx:47-68 | metaCache 每次探测完成触发整个列表重渲染 | 批量更新或 `useRef<Map>` |
| P1-PERF-7 | main.tsx:17-29 | bootstrap 原生壳路径 localStorage 回退分支重复写 localStorage | 加来源标记，仅 Preferences 来源才回写 |

### 测试覆盖 P1

| ID | 文件 | 缺失场景 |
|----|------|----------|
| P1-TEST-1 | native.ts:17 | hapticLight 浏览器内层 catch（navigator.vibrate 抛错）未测 |
| P1-TEST-2 | native.ts:55-80 | Preferences 读/写/删失败路径未测 |
| P1-TEST-3 | native.ts:40 | pickVideoFromGallery webPath 空值分支未显式测试 |
| P1-TEST-4 | native.ts:47-48 | pickVideoFromGallery 脱敏断言缺失 |
| P1-TEST-5 | main.tsx:23 | setNativePref 回写失败未测 |
| P1-TEST-6 | main.tsx:17-29 | Preferences 与 localStorage 均空场景未测 |
| P1-TEST-7 | SettingsPanel.tsx:33 | localStorage.setItem 失败未测 |
| P1-TEST-8 | SettingsPanel.tsx:42 | localStorage.removeItem 失败未测 |
| P1-TEST-9 | SettingsPanel.tsx:12-14 | 初始 configured 状态 localStorage.getItem 失败未测 |
| P1-TEST-10 | SourceBrowser.test.tsx:30-33 | pickVideoFromGallery mock 不可控（未通过 vi.hoisted 暴露） |
| P1-TEST-11 | SourceBrowser.test.tsx:219-240 | nativeMock.isNative 未在 afterEach 重置 |
| P1-TEST-12 | Timeline.tsx:810-812 | snap 目标切换未测 haptic 重触发 |

---

## P2 问题（33 项，选择性修复）

### 安全 P2（8 项）

- P2-SEC-1: 多处错误日志未脱敏（native.ts:20 / main.tsx:31 / SettingsPanel.tsx:37,47 / api.ts:20）
- P2-SEC-2: config.example.yaml cookie_secure 字段未被后端解析，误导
- P2-SEC-3: pickVideoFromGallery 未校验 webPath 协议（SSRF 风险）
- P2-SEC-4: handlePickFromGallery 硬编码 .mp4 扩展名
- P2-SEC-5: handleUpload 缺少客户端文件大小/类型校验
- P2-SEC-6: network_security_config.xml 占位域名未替换风险
- P2-SEC-7: bootstrap 缺乏超时保护（与 P0-PERF-1 重复，安全视角）
- P2-SEC-8: capacitor.config.json 缺少 server.hostname 显式声明

### 正确性 P2（10 项）

- P2-CORR-1: SourceBrowser browse 请求失败被完全静默吞掉
- P2-CORR-2: pickVideoFromGallery 权限拒绝与用户取消统一返回 null，无反馈
- P2-CORR-3: 相册按钮在 pickVideoFromGallery 期间未禁用（与 P2-SEC-5 重复）
- P2-CORR-4: stepSec 在 fpsOfClip 返回 0 时变为 Infinity
- P2-CORR-5: 缩略图 aspect 计算可能产生 NaN/Infinity
- P2-CORR-6: handleUpload 中 onUploadComplete 抛错会被误报为"上传失败"
- P2-CORR-7: bootstrap 无重入保护，多次调用会创建多个 React root
- P2-CORR-8: document.getElementById('root')! 非空断言未防御
- P2-CORR-9: 相册选片文件名固定 .mp4（与 P2-SEC-4 重复）
- P2-CORR-10: pickVideoFromGallery 将整段视频加载进内存，大文件 OOM 风险

### 性能 P2（8 项）

- P2-PERF-1: getNativePref 浏览器分支多余 async
- P2-PERF-2: prevDataRef/prevViewRef 在 render 阶段赋值（render 副作用）
- P2-PERF-3: handlePickFromGallery 期间按钮未禁用（与 P2-CORR-3 重复）
- P2-PERF-4: isNativePlatform() 在每次 render 调用
- P2-PERF-5: setNativePref/removeNativePref 失败无 UI 反馈
- P2-PERF-6: validate 函数未提到组件外，每次 render 重建
- P2-PERF-7: 开发模式下 setRenderCounts 在每次 draw 后调用，造成额外重渲染
- P2-PERF-8: 动态 import chunk 未手动配置分割策略

### 测试覆盖 P2（7 项）

- P2-TEST-1: native.test.ts mockState 仅 mockClear 未 mockReset
- P2-TEST-2: native.test.ts isNativePlatform 抛错未测
- P2-TEST-3: Timeline.test.ts getContext 直接赋值未恢复
- P2-TEST-4: Timeline.test.ts O-04 vibrate 测试无 try/finally
- P2-TEST-5: SettingsPanel.test.ts validate 空输入分支未测
- P2-TEST-6: main.test.tsx 未断言 createRoot 调用
- P2-TEST-7: main.test.tsx 注释与代码不一致

---

## 修复计划

### 必须修复（P0 + 关键 P1）

1. P0-PERF-1: bootstrap 超时保护
2. P1-CORR-1: snap 节流闭包陈旧（改用 ref）
3. P1-CORR-2: bootstrap 双写一致性
4. P1-CORR-3: bootstrap 写写竞态（await 回写）
5. P1-CORR-4: dragReorder 闭包陈旧（ref 镜像）
6. P1-SEC-1: 默认凭据占位符
7. P1-SEC-2: 原生壳强制 https
8. P1-PERF-1: hapticLight 模块缓存
9. P1-PERF-5: setNativePref 浏览器 no-op
10. P1-PERF-7: bootstrap localStorage 重复写
11. P0-TEST-1~8: 补 8 个关键测试
12. P1-TEST-10~11: SourceBrowser mock 修复

### 选择性修复（P2 高优）

- P2-SEC-1: 日志脱敏统一
- P2-SEC-2: cookie_secure 文档修正
- P2-CORR-1: browse 错误处理
- P2-CORR-4: stepSec Infinity 防护
- P2-CORR-5: 缩略图 NaN 防护
- P2-CORR-7: bootstrap 重入保护
- P2-CORR-8: 非空断言防御

### 留待后续版本（闭环状态更新于 v2.6）

- P0-PERF-2: 静态层重建优化 —— ✅ v1.8 切片61 已修复（静态层视口偏移 blit）
- P1-PERF-2/3/4: pointermove memo / draw useRef / viewVersion —— ✅ v1.8 切片59/60 已修复
- P1-PERF-6: metaCache 批量更新 —— ✅ v1.9 切片64 已修复
- P2-CORR-10: 大文件 OOM（需 Capacitor Filesystem API 改造）—— ⬜ 仍待实现（登记 v2.7 计划）
- 其他 P2 代码质量项 —— 接受现状
