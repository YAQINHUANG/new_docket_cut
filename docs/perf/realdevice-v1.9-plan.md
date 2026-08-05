# v1.9 真机性能验证方案

> 本文档为 v1.9 发布后的真机性能验证方案设计，聚焦 v1.8 前端 Timeline 性能重构 + v1.9 前端优化的收益量化。
> v1.0 真机触摸降级方案见 `realdevice-v1.0.md`（Playwright headless 模拟，13 项测试用例）。
> 本方案为**设计稿**，数据待用户在真机环境执行后补充。

修订历史:

- V1 (2026-07-08): 初始版本。P-04 真机验证方案设计：Chrome DevTools Performance 录制 + React Profiler 量化 + Timeline 渲染计数器对比。覆盖 v1.8 5 项改造 + v1.9 2 项优化的收益验证。

## 验证目标

### v1.8 前端 Timeline 性能重构（切片59-61）

| 验证项 | 改造点 | 量化指标 | 通过判定 |
|--------|--------|---------|---------|
| V1.8-1 | P1-PERF-3 draw useRef 模式 | React Profiler Timeline render 次数 | 同交互场景下 render 次数 ≤ v1.0 基线 |
| V1.8-2 | P1-PERF-4 viewVersion 独立 | staticCountRef 静态层重建次数 | ResizeObserver 触发不导致静态层重建 |
| V1.8-3 | P0-PERF-2 静态层视口偏移 blit | staticCountRef 滚动时重建次数 | 连续滚动 10s 静态层重建 ≤ 2 次（仅超出 MARGIN_PX 时重建） |
| V1.8-4 | P1-PERF-2 gapsX useMemo | gapsX spy 调用次数 | 拖动排序时 gapsX 计算次数 ≤ clip 数（非每次 pointermove） |
| V1.8-5 | rAF early-return coalesce | rAF spy pending 数 | 同帧多次 setState 后 pending rAF ≤ 1 |

### v1.9 前端优化（切片63-64）

| 验证项 | 改造点 | 量化指标 | 通过判定 |
|--------|--------|---------|---------|
| V1.9-1 | P1-PERF-6 SourceBrowser 批量更新 | React Profiler commit 次数 | 8 文件目录切换 commit 次数 ≤ 4（4 批次合并） |
| V1.9-2 | P2-PERF-1 clipStartsSec useMemo | clipStartsSec spy 调用次数 | 单次 draw 周期内 clipStartsSec 调用 = 1（非 N 次） |

### 后端基线真机复核（继承 v1.0）

| 验证项 | 指标 | v1.0 基线 | 通过判定 |
|--------|------|----------|---------|
| V1.9-3 | P-03 中线帧 p95 | 286ms | 真机 p95 < 300ms（余量仅 14ms，重点复核） |
| V1.9-4 | P-08 1080p 导出 | 58s | 真机 1 分钟素材 < 5 分钟 |

## 测试环境

| 项 | 值 | 备注 |
|---|---|---|
| 机型 | 用户手机（iPhone 14 / 华为鸿蒙 4.0 / Android） | 至少 1 台，覆盖 P-07 机型任选其一 |
| 浏览器 | Chrome 最新稳定版（移动端） | 支持 Chrome DevTools 远程调试 |
| 调试方式 | Chrome DevTools 远程调试（USB/WiFi） | iOS Safari 也可用 Safari Web Inspector |
| 服务地址 | Tailscale `http://100.126.76.54:8080` | 或局域网 `http://192.168.192.24:8080` |
| 项目 ID | 20（benchmark） | source id=35, clip id=1065 |
| 测试素材 | test-1080p.mp4（60s 1080p） | v1.0 基线同素材 |
| 测试日期 | 待用户填写 | |

## Chrome DevTools Performance 录制步骤

### 步骤 1：连接真机 + 启用远程调试

#### Android（Chrome）

1. 手机开启"开发者选项" → 启用"USB 调试"
2. USB 连接电脑，手机弹窗确认"允许 USB 调试"
3. 电脑 Chrome 打开 `chrome://inspect/#devices`
4. 手机 Chrome 打开 `http://100.126.76.54:8080`
5. 在电脑 Chrome `chrome://inspect` 页面找到手机设备，点击 "inspect"

#### iOS（Safari）

1. 手机开启"设置 → Safari → 高级 → Web 检查器"
2. USB 连接 Mac，手机弹窗确认"信任此电脑"
3. Mac Safari 开启"开发菜单"（Safari → 设置 → 高级 → 显示开发菜单）
4. Mac Safari 菜单栏"开发 → <手机名> → <页面>" 选择要调试的页面

### 步骤 2：录制 Timeline 滚动交互（验证 V1.8-3 P0-PERF-2）

**目标**：验证静态层视口偏移 blit 收益（滚动时静态层不重建）

1. Chrome DevTools → Performance 标签页
2. 点击"录制"按钮（●）
3. 在手机上用单指拖动 Timeline 横向滚动 10 秒（来回滚动覆盖整个时间线）
4. 停止录制
5. 分析录制结果：
   - **查看 Main 线程**：观察 `drawStatic` 调用次数（应为 0-2 次，仅超出 MARGIN_PX 时触发）
   - **查看 FCP/LCP**：首次绘制时间应与 v1.0 基线相当
   - **查看 FPS**：滚动期间 FPS 应稳定在 55-60（移动端浏览器）
6. **对照判定**：V1.8-3 通过条件 = 连续滚动 10s 静态层重建 ≤ 2 次

**预期对比**：

- v1.0 行为：每次 scrollSec 变化触发静态层重建（10s 滚动可能触发 50+ 次重建）
- v1.9 行为：仅超出 MARGIN_PX 时重建（10s 滚动应 ≤ 2 次）

### 步骤 3：React Profiler 量化 render 次数（验证 V1.8-1 + V1.9-1）

**目标**：验证 draw useRef 模式 + SourceBrowser 批量更新收益

#### 3a. Timeline render 次数（V1.8-1）

1. Chrome DevTools → Console，注入 React Profiler（或使用 React DevTools Profiler 标签页）
2. 启动 Profiler 录制
3. 在手机上执行以下交互序列：
   - 单指拖动滚动 3 次
   - 双指缩放 2 次
   - 长按添加标记点 1 次
4. 停止 Profiler 录制
5. 分析：
   - **Timeline 组件 render 次数**：应明显少于 v1.0（draw useRef 避免闭包重建触发 render）
   - **commit 次数**：每次交互应 ≤ 1 commit（rAF coalesce 合并同帧多次 setState）

#### 3b. SourceBrowser commit 次数（V1.9-1）

1. Profiler 录制
2. 在手机上切换到含 8+ 文件的目录
3. 停止录制
4. 分析：
   - **SourceBrowser commit 次数**：应 ≤ 4 次（4 批次合并 setState）
   - **v1.0 对比**：v1.0 行为为 8 次（每个文件探测完成触发 1 次重渲染）

### 步骤 4：Timeline 渲染计数器对比（验证 V1.8-2 + V1.8-3）

**目标**：用 dev 模式内置计数器直观对比静态层/动态层渲染次数

1. 访问 `http://100.126.76.54:8080`（开发模式，非 production build）
2. 打开 Console，观察 Timeline 渲染计数器输出（`static:N dynamic:N`）
3. 执行交互并记录计数：
   - **初始加载**：static=1 dynamic=1
   - **单指滚动 10s**：static 应保持 1（或 ≤3，仅超出 margin 时 +1），dynamic 持续增长
   - **双指缩放**：static +1（pxPerSecond 变化触发重建），dynamic 持续增长
   - **片段增删**：static +1（imgVersion 变化触发重建），dynamic 持续增长
4. **对照判定**：
   - V1.8-2 通过 = ResizeObserver 触发不导致 static +1
   - V1.8-3 通过 = 滚动时 static 计数不增长（或仅偶尔 +1）

### 步骤 5：P-03 中线帧 p95 真机复测（验证 V1.9-3）

**目标**：确认 v1.0 基线 286ms 在真机环境是否退化

1. Chrome DevTools → Network 标签页
2. 在手机上快速拖动 Timeline 横向滚动（触发 `/api/projects/20/sources/35/frame?sec=<随机>` 请求）
3. 收集 20 次请求的响应时间（Network 标签页 Time 列）
4. 计算 p50/p95/p99
5. **对照判定**：V1.9-3 通过 = p95 < 300ms

**注意**：真机环境通过 Tailscale 访问，可能存在额外网络延迟。若 p95 > 300ms：

- 先检查 Tailscale 延迟（`ping 100.126.76.54`）
- 若 Tailscale 延迟 < 50ms 且 p95 > 300ms → 记录为真机退化
- 若 Tailscale 延迟 > 100ms → 标注"网络延迟主导"，非后端性能问题
- 若 p95 > 300ms 且 Tailscale 延迟 < 50ms（确认非网络问题）→ 记录退化数据（p50/p95/p99 + 测试时间）→ 触发后端 P-03 优化（缩小缩略图分辨率/增加 frame 缓存/预加载相邻帧）→ 阻塞 v2.2 发布直至修复

### 步骤 6：P-08 1080p 导出真机复测（验证 V1.9-4）

**目标**：确认真机环境导出耗时

1. 在手机上选择 1 分钟 1080p 素材
2. 点击导出
3. 记录导出耗时
4. **对照判定**：V1.9-4 通过 = 耗时 < 5 分钟

## 测试用例清单

| 用例 | 验证项 | 步骤 | 通过判定 | 实际结果 | 备注 |
|------|--------|------|---------|---------|------|
| TC-01 | V1.8-3 | 滚动 10s + Performance 录制 | drawStatic ≤ 2 次 | 待测 | P0-PERF-2 核心收益 |
| TC-02 | V1.8-1 | Timeline 交互 + Profiler | render 次数 ≤ v1.0 | 待测 | P1-PERF-3 收益 |
| TC-03 | V1.9-1 | SourceBrowser 目录切换 + Profiler | commit ≤ 4 次 | 待测 | P1-PERF-6 收益 |
| TC-04 | V1.8-2 | ResizeObserver 触发 + dev 计数器 | static 不 +1 | 待测 | P1-PERF-4 收益 |
| TC-05 | V1.8-3 | 滚动 + dev 计数器 | static 不增长 | 待测 | 与 TC-01 互补 |
| TC-06 | V1.9-3 | 滚动 + Network p95 | p95 < 300ms | 待测 | 真机余量复核 |
| TC-07 | V1.9-4 | 1 分钟 1080p 导出 | < 5 分钟 | 待测 | 真机导出复核 |
| TC-08 | V1.8-5 | 多次 setState + rAF spy | pending ≤ 1 | 待测 | rAF coalesce 收益 |
| TC-09 | V1.9-2 | 单次 draw + clipStartsSec spy | 调用 = 1 | 待测 | P2-PERF-1 收益 |
| TC-10 | V1.8-4 | 拖动排序 + gapsX spy | 调用 ≤ clip 数 | 待测 | P1-PERF-2 收益 |

## 已知限制

1. **dev 模式 vs production build 性能差异**：dev 模式有 React 开发工具开销 + Timeline 渲染计数器本身的 console.log 开销，production build 性能更优。建议先用 dev 模式验证计数器逻辑，再用 production build 验证绝对性能。
2. **Tailscale 网络延迟**：真机通过 Tailscale 访问可能引入 20-100ms 额外延迟，影响 P-03 p95 测量。建议同时测量 Tailscale ping 延迟作为基线参考。
3. **移动端浏览器 GPU 差异**：不同机型 GPU 性能差异大，FPS/渲染时间不可跨机型对比。建议固定 1 台机型作为基线。
4. **Chrome DevTools 远程调试开销**：USB 调试本身有少量性能开销，影响绝对时间测量。建议 Performance 录制用 WiFi 调试，Profiler 用 USB 调试。
5. **本方案为设计稿**：所有测试用例"实际结果"列填充为"待测"，用户执行后请补充数据并更新本文档。

## 执行清单

用户在 v1.9 发布后按以下步骤执行：

- [ ] 连接真机 + 启用 Chrome DevTools 远程调试
- [ ] TC-01：录制 Timeline 滚动 10s Performance（验证 V1.8-3）
- [ ] TC-02：Timeline 交互 React Profiler（验证 V1.8-1）
- [ ] TC-03：SourceBrowser 目录切换 React Profiler（验证 V1.9-1）
- [ ] TC-04 + TC-05：dev 模式渲染计数器对比（验证 V1.8-2 + V1.8-3）
- [ ] TC-06：P-03 p95 真机复测（验证 V1.9-3，重点复核 286ms 余量）
- [ ] TC-07：P-08 1080p 导出真机复测（验证 V1.9-4）
- [ ] TC-08：rAF coalesce 验证（验证 V1.8-5，可选）
- [ ] TC-09：clipStartsSec useMemo 验证（验证 V1.9-2，可选）
- [ ] TC-10：gapsX useMemo 验证（验证 V1.8-4，可选）
- [ ] 补充测试结果到本表格"实际结果"列
- [ ] 若 TC-06 p95 > 300ms，记录 Tailscale 延迟并分析是否为网络问题

## 与 v1.0 真机方案的关系

| 维度 | v1.0 (`realdevice-v1.0.md`) | v1.9（本方案） |
|------|----------------------------|----------------|
| 测试方式 | Playwright headless 降级模拟 | Chrome DevTools 真机远程调试 |
| 覆盖范围 | 13 项触摸交互（双指缩放/长按/双击等） | 10 项性能验证（v1.8/v1.9 重构收益） |
| 量化方式 | 通过/失败 + 录屏归档 | Chrome DevTools Performance + React Profiler |
| 执行状态 | 部分执行（弱网 2/3 PASS，触摸 4/5 PASS） | 设计稿，待用户执行 |
| 互补关系 | 验证功能正确性 | 验证性能收益 |

**建议执行顺序**：先执行 v1.9 性能验证方案（本方案）确认重构收益，再执行 v1.0 触摸交互补充（`realdevice-v1.0.md` 待真机补充项）确认功能完整性。
