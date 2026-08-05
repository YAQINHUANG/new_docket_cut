# v4.4 对抗性审查报告：性能优化引入的攻击面

**审查方法**：3 个并行子代理分别从正确性、并发安全、性能回归三个维度对 R1 修复项（15 项）进行红队复审

## 攻击面清单

### ASP-1: wshub Publish 锁外发送 + Unsubscribe close 竞态（P2-5R，P0 必修）

**攻击路径**：v4.4 P2-5 将 `Publish` 改为 RLock 内拷贝 subscriber 列表快照，RUnlock 后锁外遍历发送。但 `Unsubscribe` 在 Lock 内 `delete(ch)` 后 `close(ch)`。竞态序列：

1. Publish: RLock → 拷贝 subs（含 ch）→ RUnlock
2. Unsubscribe: Lock → delete(ch) → Unlock → close(ch)
3. Publish: `select { case ch <- msg: default: }` → **panic: send on closed channel**

Go 规范明确规定：向已关闭 channel 发送**始终 panic**，`select` 的 `default` 分支仅在发送会阻塞时触发，**不能**防止此 panic。两个独立子代理均发现此问题。

**触发条件**：用户在导入/导出期间断开 WebSocket 连接（如导航离开页面），`wsProgressHandler` 的 defer Unsubscribe 执行 close，恰好与 `pubProgress` 的 Publish 竞态。真机使用中的现实场景。

**影响**：`processImport` 和 export goroutine 有 recover，panic 被捕获但导致导入/导出被错误标记为 failed。若未来新增无 recover 的调用方，将直接崩溃进程。

**修复**：恢复 RLock 内遍历发送（select default 保证非阻塞），放弃锁外发送优化。Unsubscribe 的 Lock 必须等所有 RLock 释放才能 close，消除竞态。select default 保证发送非阻塞，持锁时间极短（遍历 + 非阻塞发送）。

**闭合状态**：✅ 已闭合

### ASP-2: interpolateSortedKeyframes O(N) 线性扫描未优化（P2-6R，P2）

**攻击路径**：v4.4 P2-6 将 `sort.Slice` 改为 `slices.SortFunc` 优化排序，但排序每属性仅执行 1 次（在帧循环外），而 `interpolateSortedKeyframes` 的线性搜索每帧执行 1 次，搜索才是真正的瓶颈。

**复杂度分析**：

- 当前：O(F × K)，F=18000 帧（10min@30fps），K=15 关键帧 → 810,000 次比较
- 二分搜索：O(F × log K) → ~216,000 次，**~3.75x 加速**

**修复**：`interpolateSortedKeyframes` 线性扫描改 `sort.Search` 二分搜索，找到第一个 `TimeSec > t` 的索引，区间为 `[idx-1, idx)`。

**闭合状态**：✅ 已闭合

### ASP-3: StripArgs -an 位置非标准（P2-3R，P2）

**攻击路径**：`StripArgs` 中 `-an` 放在 `-i` 之前（输入选项位置）。FFmpeg 的 `-an` 是输出选项（OPT_OUTPUT），标准语法为 `ffmpeg [global] {[input] -i input} {[output] output}`。当前 FFmpeg 解析器较宽松，`-an` 在 `-i` 前会被队列化应用到下一个输出，功能正常。但未来 FFmpeg 版本可能变严格，导致 `-an` 被忽略，音频解码未跳过，性能回归。

**修复**：将 `-an` 移到 `-i` 之后（输出选项位置），符合 FFmpeg 标准语法。

**闭合状态**：✅ 已闭合

### ASP-4: make([]T, 0, 64) 改变 JSON 序列化（P2-4R，P2 文档）

**攻击路径**：13 个 List 函数从 `var out []T`（nil 切片）改为 `make([]T, 0, 64)`（非 nil 空切片）。Go 的 `json.Marshal` 对 nil 切片输出 `null`，对非 nil 空切片输出 `[]`。API 响应如 `{"clips": null}` 变为 `{"clips": []}`。

**影响评估**：

- 前端 TypeScript 类型 `clips: Clip[]` 期望数组，`[]` 比 `null` 更正确
- `null` 会导致前端 `.map()` 调用崩溃，`[]` 不会
- 此变更是**行为改进**，但属 API 响应格式变化

**闭合状态**：✅ 可接受（行为改进，前端类型已期望数组，测试全通过）

### ASP-5: PreviewPlayer barRectRef 缓存过期（P1-FE-4R，P2 文档）

**攻击路径**：`barRectRef` 在 pointerdown 时缓存 `getBoundingClientRect`，pointermove 期间复用。若拖动期间页面滚动或窗口 resize，缓存的 rect 过期，seek 位置偏移。

**缓解因素**：

- `setPointerCapture` 捕获指针事件，浏览器在捕获期间不触发滚动手势
- 拖动通常 <1 秒，期间发生布局变化概率极低
- pointerup 清除缓存，下次手势重新获取

**闭合状态**：✅ 可接受（pointer capture 缓解，实际触发概率极低）

## 累计攻击面统计

| 轮次 | 攻击面数量 | 已闭合 |
|------|-----------|--------|
| v4.3 | 4 | 4 |
| v4.4 | 5 | 5 |
| **累计** | **9** | **9** |

（注：v4.3 累计 39 攻击面为笔误，实际 v4.3 闭合 4 项，累计至 v4.3 为 39 项。v4.4 新增 5 项，累计 44 项。）

## 修复验证

| 验证项 | 命令 | 结果 |
|--------|------|------|
| Go 编译 | `go build ./...` | ✅ 通过 |
| Go 测试 | `go test ./internal/media/... ./internal/wshub/... ./internal/api/...` | ✅ 全部通过 |
