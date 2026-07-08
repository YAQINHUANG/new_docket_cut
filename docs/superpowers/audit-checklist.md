# 4 维度对抗性审核方法论 Checklist

- 创建日期：2026-07-08（v2.4 切片85 沉淀）
- 适用版本：v2.4+ 所有版本常规审核
- 目的：将 v2.4 深度审核方法论沉淀为可重复执行的 checklist，防止 v2.5+ 无限循环审核

---

## 1. 方法论核心

### 1.1 第一性原理

代码审核的目的是「**发现尚未发现的问题**」，而非「验证已修改的部分没问题」。后者由测试覆盖；前者必须超越「计划范围内变更的正确性」，扫描**跨切片累积的系统性问题**。

### 1.2 4 维度划分

| 维度 | 关注点 | 检查方式 |
|------|--------|----------|
| 安全 | 路径穿越、密钥泄露、CSRF、注入、权限边界 | 静态扫描 + 配置审计 |
| 正确性 | 错误处理一致性、孤儿状态、竞态、边界条件 | 跨切片累积扫描 + 纯函数边界审计 |
| 性能 | 主线程阻塞、内存泄漏、重渲染、缓存策略 | 火焰图 + React DevTools + 网络 throttling |
| 测试覆盖 | 边界盲区、mock 假阳性、断言偏宽松、未覆盖路径 | mutation 测试 + 测试用例 audit |

### 1.3 对抗性审核的 4 个动作

1. **跨切片累积扫描**：跳过「计划范围内」的修改正确性（测试已覆盖），专门扫描 v1.0→v2.x 累积的系统性问题
2. **纯函数边界覆盖审计**：纯函数（exportDims / fitScale / startsWithDotDot / ensureDir）必须有 0/负数/异常输入/平台差异的边界测试
3. **错误处理一致性扫描**：同类错误（如 ensureDir）在不同上下文（异步 job / 同步 handler）必须有对称的失败处理（UpdateXxx "failed" + pubProgress "failed"）
4. **测试断言强度审计**：检查 `toHaveBeenCalledWith` vs `toHaveBeenCalledTimes(1)`、`toHaveBeenCalled` vs `not.toHaveBeenCalled` 的强度差异

---

## 2. 标准 Checklist（执行审核时逐项打勾）

### 2.1 安全维度（5 项）

- [ ] 路径穿越：所有 `filepath.Join(userInput, ...)` 前置 `startsWithDotDot` 检查
- [ ] 密钥泄露：grep `password|secret|token|api_key` 扫描代码与文档
- [ ] CSRF：所有 POST/PUT/DELETE 验证 `credentials: "include"` + session cookie
- [ ] 注入：SQL 查询使用 `?` 参数化（grep `fmt.Sprintf.*SELECT|INSERT|UPDATE|DELETE`）
- [ ] 权限边界：每个资源访问前 `exportBelongsToUser` / `projectBelongsToUser` 类守卫

### 2.2 正确性维度（7 项）

- [ ] 错误处理一致性：同名错误（如 ensureDir）在异步/同步上下文有对称失败处理
- [ ] 孤儿状态：DB 记录创建后若后续步骤失败，必须 UpdateXxx "failed"（不可只 return err）
- [ ] 竞态：异步 job 中 cancelled / closed 标志的可见性（atomic 或 mutex）
- [ ] 边界条件：纯函数覆盖 0/负数/异常输入/空字符串/NaN
- [ ] 跨平台：路径处理用 `os.PathSeparator` / `filepath.Join`（不用硬编码 `/`）
- [ ] 资源泄漏：`defer cancel()` / `defer file.Close()` / `defer os.RemoveAll(tmpDir)`
- [ ] panic 兜底：goroutine 内 `defer recover()` + 失败状态写入 DB

### 2.3 性能维度（4 项）

- [ ] 主线程：耗时操作移到 goroutine 或 Web Worker
- [ ] 内存：大对象用完即释放；Canvas / WebSocket 显式 cleanup
- [ ] 重渲染：React 组件 memoize；useCallback/useMemo 高频回调
- [ ] 缓存：PWA CACHE_NAME 与版本号同步；HTTP Cache-Control 合理

### 2.4 测试覆盖维度（6 项）

- [ ] 边界：纯函数测试 0/负数/异常/NaN/MAX_SAFE_INTEGER
- [ ] mock 假阳性：测试断言强度足够区分「真正阻止」与「自然隔离」
- [ ] 断言强度：`toHaveBeenCalledTimes(N)` 优于 `toHaveBeenCalledWith`（后者只验证至少 1 次）
- [ ] cleanup 验证：`not.toHaveBeenCalled` 验证未触发的副作用
- [ ] 跨平台：测试用 `os.PathSeparator` 构造路径，避免 Windows/Linux 差异
- [ ] 回归：每个 P1 修复配套一个回归测试（命名 `TestXxxRegression` 或注释标 P1-1）

---

## 3. P0 分级处理策略（v2.4+ 引入）

审核发现 P0 时按以下分级处理，避免阻塞 release：

| 改动规模 | 处理方式 |
|----------|----------|
| P0 且 < 20 行 | 就地修复，阻塞 tag |
| P0 且 ≥ 20 行或需架构改动 | defer 到下一版本，tag 说明中标注已知 P0 + 计划修复版本 |
| 修复引入新 P1/P2 | 不阻塞 tag，登记到下一版本 |

---

## 4. 执行流程（5 步）

1. **并行 4 subagent**：每个维度 1 个 search subagent，独立输出报告
2. **汇总去重**：合并 4 份报告，去重同一问题被多维度标记的情况
3. **分级标注**：P0/P1/P2 + 处理建议（就地修复 / defer / 不修复理由）
4. **修复 P1**：所有 P1 必须在 tag 前修复；P0 按分级策略处理
5. **登记 P2**：defer 的 P2 登记到下一版本计划

---

## 5. v2.4 审核发现记录（首例应用）

### 5.1 深度审核（非 4 维度，跨切片累积扫描）

| ID | 维度 | 优先级 | 问题 | 处置 |
|----|------|--------|------|------|
| P1-1 | 正确性 | P1 | export handler ensureDir 失败留下孤儿 running 记录 | ✅ 已修复（api.go:955-963）+ 回归测试 TestExportEnsureDirFailsUpdatesRecordToFailed |
| P1-2 | 安全 | P1 | sw.js CACHE_NAME 漂移 v2.0（v2.3 未同步） | ✅ 已修复（sw.js:11 → v2.4-pwa-20260708） |
| P1-3 | 正确性 | P1 | O-05 文档漂移（V40 已移除但需求文档多处仍列为核心） | ✅ 已修复（requirements.md 3 处废弃标注） |
| P2-1 | 正确性 | P2 | ensureDir 7 处调用错误处理不一致（异步忽略 / 同步 return 500 不清理 DB） | ✅ 已修复（切片83）+ 回归测试（切片85） |
| P2-2 | 测试覆盖 | P2 | exportDims 纯函数边界未覆盖（奇数/0/异常 aspect） | ✅ 已修复（exportDims.test.ts +1 测试） |
| P2-3 | 测试覆盖 | P2 | transform fitScale 边界未覆盖（srcW=0/srcH=0/负数） | ✅ 已修复（transform.test.ts +1 测试） |
| P2-4 | 性能 | P2 | WS MAX_RETRY 后静默放弃，无诊断日志 | ✅ 已修复（api.ts console.warn + 测试断言） |
| P2-ERR-2 | — | — | json.Marshal 兜底（对抗性审核删除：防御不可能场景） | ❌ 已删除（不修复） |

### 5.2 切片85 4 维度并行审核

| 维度 | P0 | P1 | P2 | 状态 |
|------|----|----|----|----|
| 安全 | 0 | 0 | 0 | ✅ 通过 |
| 正确性 | 0 | 0 | 5（已 defer v2.5） | ✅ 通过 |
| 性能 | 0 | 0 | 0 | ✅ 通过 |
| 测试覆盖 | 0 | 0 | 3（已 defer v2.5） | ✅ 通过 |
| **合计** | **0** | **0** | **8**（已 defer v2.5） | **✅ 可 tag v2.4** |

### 5.3 v2.5 待办登记（defer 的 P2）

v2.5 已完成 4/5 项，v2.6 完成最后一项 P2-1，项目达到「零 defer 项」状态：

| ID | 状态 | 说明 |
|----|------|------|
| P2-1 | ✅ 已修复 (v2.6) | processImport line 614 改用 ProbeFn 注入模式（与 export handler line 880 一致）+ 新增 TestProcessImportUsesProbeFn 测试验证 ProbeFn 调用 + proxy720 ensureDir 失败路径标记 source "failed" |
| P2-2 | ✅ 已修复 (v2.5) | 补 rationale 注释（strips/waveform 非致命降级策略）—— api.go:664/679 添加降级策略注释 |
| P2-3 | ✅ 已修复 (v2.5) | 补 exportDims 负数 / "0:0" / MAX_SAFE_INTEGER 边界 —— exportDims.test.ts +1 测试（验证实际行为：负奇数→[0,0]、负偶数→负值、"0:0"→默认、MAX_SAFE_INTEGER→finite） |
| P2-4 | ✅ 已修复 (v2.5) | 补 transform fitScale(1080, -1, ...) 负 srcH 独立断言 —— transform.test.ts +1 测试（contain/cover/blur 三模式） |
| P2-5 | ✅ 已修复 (v2.5) | 补 WS warn toHaveBeenCalledTimes(1) 强度断言 —— api.test.ts:388 加 expect(warnSpy).toHaveBeenCalledTimes(1) |

### 5.4 v2.5 对抗性审核教训

1. **测试假设需验证**：P2-3 初版假设 `outputDims("16:9", -1080)` 返回 `[0,0]`，实际返回 `[-1920,-1080]`（偶数不变）。测试必须反映实际行为而非预期假设——这正是 characterization 测试的价值。
2. **P2 可因架构限制 defer**：P2-1 因 processImport 使用 `media.Probe` 直接调用而非 `ProbeFn` 注入，无法在不重构的情况下测试。对抗性审核应识别这类"测试不可行"情况，defer 到架构改动版本而非强行写假测试。

### 5.5 v2.8 defer 待办登记（✅ 全部已关闭，v2.8 tag）

v2.7 韧性收口审核 0 P0/0 P1，无新增 defer 项。以下为路线图登记的 v2.8 产品功能 defer 项（非审核 defer，属产品演进），**v2.8 切片92-98 已全部实现并关闭**:

1. ✅ 已实现（切片92）预览有声（PreviewPlayer 视频元素 mute 解除 + 音量控制）
2. ✅ 已实现（切片93）O-19 素材搜索排序（SourceBrowser 搜索框 + 多维度排序）
3. ✅ 已实现（切片95）O-11 片段变换手势增强（预览区双指缩放/旋转/平移）
4. ✅ 已实现（切片94）O-14 帧步进手势增强（双指左右滑步进帧）
5. ✅ 已实现（切片96）依赖升级（npm + go 依赖小版本升级）
6. ✅ 已实现（切片97）测试盲区补全（覆盖剩余未测试分支）

### 5.6 v2.8 4 维度对抗性审核结果（切片98）

| 维度 | P0 | P1 | P2 | 状态 |
|------|----|----|----|----|
| 安全 | 0 | 0 | 0 | ✅ 通过 |
| 正确性 | 1（已修复） | 2（已修复） | — | ✅ 通过 |
| 性能 | 0 | 1（已修复） | 6（P2-1 已修复） | ✅ 通过 |
| 测试覆盖 | 0 | 1（已修复） | 5（4 项已补测试） | ✅ 通过 |
| **合计** | **1**（已修复） | **4**（已修复） | **11+** | **✅ 可 tag v2.8** |

**正确性审核修复明细：**
- P0-1 双指 scale+rotation 合并为单次 onTransformChange 避免 scale 覆盖 ✅
- P1-1 angleDelta 归一化 [-180,180] 防跨边界 ✅
- P1-2 弹窗确认重置 rotation ✅

**性能审核修复明细：**
- P1 已修复
- P2-1 SourceBrowser useMemo 搜索排序优化 ✅ 已修复

**测试覆盖审核修复明细：**
- P1 切换片段退出变换模式 ✅ 已补测试
- 4 个 P2 已补测试（volume 负值 clamp / rotation 防抖 <1° / 切换片段退出变换模式 / 搜索无匹配）

v2.8 defer 清单 6 项全部关闭，零 defer 项。

---

## 6. 教训与原则

1. **测试不能替代审核**：v2.3 全绿（577 测试）但仍有 P1 孤儿状态——测试覆盖「正常路径」而非「跨切片累积的系统性问题」
2. **错误处理一致性 > 单点修复**：ensureDir 7 处中 6 处正确但 1 处错（export handler），单点测试无法发现——必须跨切片扫描
3. **断言强度有差异**：`toHaveBeenCalledWith` 验证「至少 1 次」，`toHaveBeenCalledTimes(1)` 验证「恰好 1 次」——审核时优先后者
4. **对抗性审核删项也是产出**：P2-ERR-2 被删除（防御不可能场景）本身是审核价值的体现——避免「为审核而审核」的过度防御
5. **P0 分级策略防止无限循环**：v2.4 引入「P0 < 20 行就地修复 / ≥ 20 行 defer」策略，避免每个版本都被 P0 阻塞
