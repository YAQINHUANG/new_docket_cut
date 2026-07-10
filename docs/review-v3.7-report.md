# v3.7 对抗性审查与稳健性修复报告

审查日期: 2026-03-20
基准: v3.6
审查员: AI (多维度对抗性审查 R1+R2)

---

## 一、本轮修复范围

v3.7 承接 v3.6，重点针对**导出流程稳健性、并发安全、错误处理一致性、前后端类型对齐**四大维度，
通过两轮对抗性审查 (R1 后端/并发/导出, R2 前端/协议/类型) 识别并修复剩余缺陷。

---

## 二、R1 发现的问题与修复（后端侧）

### P0 严重（必须修复）

| ID | 问题 | 位置 | 修复 |
|----|------|------|------|
| P0-1 | undoHandler/redoHandler 未使用 WithLock 包裹，存在 TOCTOU 竞态 | internal/api/api.go | 用 `s.d.Store.WithLock` 将 Undo/Redo + ListClips + CanUndoRedo 包裹为原子临界区；区分 400/500 错误码 |
| P0-2 | exportHandler 允许并发启动双导出，exports map 无互斥；失败时未清理 cmdDir 和数据库记录 | internal/api/api.go | 引入 `s.mu sync.Mutex` 保护 exports map；冲突时返回 409；失败路径 `os.RemoveAll(cmdDir)` + `UpdateExport(..., "failed")` |

### P1 重要（应当修复）

| ID | 问题 | 修复 |
|----|------|------|
| P1-1 | BelongsToProject/SourceBelongsTo/KeyframeBelongsTo 多处 `ok, _ :=` 吞掉 DB 错误 | 所有 ownership 检查点补全错误处理，DB 错误返回 500，归属失败返回 404 |
| P1-2 | PushHistoryAndReplaceTx 调用方忽略返回的 err | 统一检查 err，失败时回滚 HTTP 响应 |
| P1-3 | Undo/Redo 历史栈无长度上限，长时间使用会无限增长 | store 新增 `maxHistoryStack = 50` 常量，Undo/Redo 出栈后清理超过阈值的旧快照 |
| P1-4 | listKeyframesHandler 变量重命名后残留 `list` 未定义引用（编译错误） | 统一使用 `kfs` 变量名，修复编译错误 |

---

## 三、R2 发现的问题与修复（前端/协议侧）

### P0 严重

| ID | 问题 | 位置 | 修复 |
|----|------|------|------|
| P0-1 | 导出视频 URL 直接拼接 `/media/exports/...`，在 apiBase 非同源部署时无法跨域播放 | web/src/ExportPage.tsx, web/src/ExportedList.tsx | 使用已存在的 `exportFileURL(file)` 工具函数（内部走 apiUrl 支持 apiBase 前缀） |

### P1 重要

| ID | 问题 | 修复 |
|----|------|------|
| P1-1 | 前端 `j()` 函数在 !res.ok 时仅抛 "HTTP xxx"，吞掉后端 `{"error":"..."}` 详情，用户看不到导出冲突等具体原因 | j() 解析响应体 error 字段，throw Error(msg) 携带后端具体消息；409 "export already in progress" 等消息可直达 UI |
| P1-2 | handleUndo/handleRedo catch 块统一显示"已无可撤销"，无法区分业务提示（400）和服务器错误（500） | catch(e) 按 e.message.includes("nothing to undo/redo") 分流：业务提示走绿色 lastAction，服务器错误走红色 lastError |
| P1-3 | Source TS 类型声明了后端从未返回的 frame_count/size_bytes 字段，造成类型幻觉 | 从 Source type 中移除这两个死字段；SourceLibrary.metaRow2 同步简化（仅保留码率）；测试 mock 数据同步清理 |

### P2 次要

| ID | 问题 | 修复 |
|----|------|------|
| P2-1 | exportFileURL 之前是直接返回 `/media/exports/`+file 的死代码（没有走 apiBase），与 downloadURL 逻辑重复 | P0-1 修复时一并修正为 apiUrl 正确实现，不再是死代码 |
| P2-2 | Marker TS 类型缺少 created_at 字段（后端 Marker 结构体有 created_at） | Marker type 补 created_at?: string |

---

## 四、代码变更清单

- internal/api/api.go
  - undoHandler/redoHandler: WithLock 包裹 + 错误码区分
  - exportHandler: s.mu 互斥保护 + 409 冲突 + 失败清理
  - 所有 BelongsTo 检查点补全错误处理
  - listKeyframesHandler: 修复编译错误
- internal/store/store.go
  - 新增 maxHistoryStack 常量 + Undo/Redo 栈裁剪逻辑
- web/src/api.ts
  - Source 类型移除 frame_count/size_bytes
  - Marker 类型补 created_at
  - j() 函数解析后端 error 响应体
  - exportFileURL 正确使用 apiUrl（已存在但之前实现错误）
- web/src/ExportPage.tsx
  - 视频 src 使用 exportFileURL(file)
- web/src/ExportedList.tsx
  - 视频 src 使用 exportFileURL(file)
- web/src/SourceLibrary.tsx
  - metaRow2 移除帧数/大小显示
- web/src/EditorPage.tsx
  - handleUndo/handleRedo catch 块分流错误提示
- web/src/SourceLibrary.test.tsx
  - 测试 mock 数据和断言同步更新（移除帧数/大小断言，补码率断言）

---

## 五、测试结果

### 后端测试

```
$ go build ./...
(exit 0)

$ go test ./... -count=1 -timeout 120s
ok   videoeditor/internal/ai        0.147s
ok   videoeditor/internal/api       25.304s
ok   videoeditor/internal/auth       0.945s
ok   videoeditor/internal/config     0.392s
ok   videoeditor/internal/diskstat   0.427s
ok   videoeditor/internal/jobs       0.515s
ok   videoeditor/internal/llm        0.363s
ok   videoeditor/internal/media     14.516s
ok   videoeditor/internal/relink     0.369s
ok   videoeditor/internal/session    0.339s
ok   videoeditor/internal/store      3.632s
ok   videoeditor/internal/timeline   0.314s
ok   videoeditor/internal/wshub      0.412s
PASS
```

### 前端测试

```
$ npx tsc --noEmit
(exit 0, 0 错误)

$ npx vitest run
Test Files  34 passed (34)
     Tests  674 passed (674)
```

---

## 六、残留观察（非阻塞、下一轮继续）

1. **导出进度补偿**：WebSocket 重连后导出进度需客户端主动轮询 status 补偿，目前已有 5s 轮询兜底，下一轮可考虑显式 progress_since 参数做差量同步
2. **历史栈大小可配置化**：maxHistoryStack=50 是写死常量，未来可放入 config
3. **Source 帧数/大小字段**：若产品确有展示需求，应在后端 sources 表加列 + ffprobe 解析后返回，而不是仅在前端声明不存在的字段
4. **exports map 重启丢失**：服务重启后内存态 exports 丢失，但数据库 records 仍在，客户端靠 status 字段恢复状态；属于可接受的设计

---

## 七、结论

v3.7 通过 R1+R2 两轮对抗性审查，共修复 **2 个 P0 严重问题、7 个 P1 重要问题、2 个 P2 次要问题**。
后端 13 个包全部测试通过，前端 674 个测试用例 0 失败，TypeScript 编译 0 错误。
核心并发安全（WithLock/export mutex）、错误处理路径、前后端类型契约对齐达到收敛标准。
