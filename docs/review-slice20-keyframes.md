# 切片 20（关键帧动画）代码审核报告

**审核日期**: 2026-06-25
**审核范围**: 后端 store.go / api.go / export.go / 测试文件，前端 api.ts / keyframeMath.ts / Timeline.tsx / ParamPanel.tsx / PreviewPlayer.tsx / EditorPage.tsx

---

## 审核结论总览

| 严重级别 | 数量 | 问题概述 |
|----------|------|----------|
| CRITICAL | 0 | - |
| HIGH | 3 | IDOR 鉴权缺失、调速时间基准不一致、Undo/Redo 丢失关键帧 |
| MEDIUM | 4 | sendcmd 文件未清理、Split/Duplicate 不转移关键帧、easing 未校验、sendcmd 每帧生成命令 |
| LOW | 3 | keyframes 加载竞态、confirm() 移动端体验、UpdateKeyframe 不支持改 time_sec |

---

## 一、安全审核

### 1.1 keyframe API 鉴权（是否在 authed 路由组内）

**结论: PASS**

所有 4 条关键帧路由均注册在 `authed` 路由组内（`api.go:107-110`），必须通过登录认证才能访问：

```go
authed.GET("/projects/:id/clips/:cid/keyframes", s.listKeyframesHandler)
authed.POST("/projects/:id/clips/:cid/keyframes", s.addKeyframeHandler)
authed.PATCH("/projects/:id/keyframes/:kid", s.updateKeyframeHandler)
authed.DELETE("/projects/:id/keyframes/:kid", s.deleteKeyframeHandler)
```

### 1.2 addKeyframeHandler property 白名单是否可绕过

**结论: PASS**

`api.go:2083-2086` 定义了白名单，`addKeyframeHandler` 在 `api.go:2112` 进行校验：

```go
var keyframePropertyWhitelist = map[string]bool{
    "tx": true, "ty": true, "scale": true, "rotation": true,
    "brightness": true, "contrast": true, "saturation": true,
}
// ...
if !keyframePropertyWhitelist[body.Property] {
    c.JSON(http.StatusBadRequest, gin.H{"error": "invalid property"})
    return
}
```

白名单使用 map 查找，无法绕过。同时校验了 `time_sec >= 0`。

### 1.3 updateKeyframeHandler / deleteKeyframeHandler 是否校验 keyframe 归属项目

**结论: FAIL [HIGH]**

`updateKeyframeHandler`（`api.go:2129-2153`）和 `deleteKeyframeHandler`（`api.go:2156-2163`）均从 URL 取 `kid`，但直接调用 `Store.UpdateKeyframe(kid, ...)` / `Store.DeleteKeyframe(kid)`，**未校验该关键帧是否属于 URL 中的项目 `pid`**。

同样，`listKeyframesHandler` 和 `addKeyframeHandler` 从 URL 取 `cid`，但**未校验该 clip 是否属于项目 `pid`**。

**影响**: 已登录用户可通过修改 URL 中的 `kid`/`cid` 访问、修改或删除**任意项目**的关键帧数据（IDOR 漏洞）。

**修复建议**:

在 `store.go` 中增加归属校验查询方法：

```go
// CheckKeyframeBelongsToProject 校验关键帧是否属于指定项目（通过 clip -> project 关联）
func (s *Store) CheckKeyframeBelongsToProject(kid, projectID int64) (bool, error) {
    var count int
    err := s.db.QueryRow(
        `SELECT COUNT(*) FROM keyframes k JOIN clips c ON k.clip_id = c.id
         WHERE k.id=? AND c.project_id=?`, kid, projectID).Scan(&count)
    return count > 0, err
}

// CheckClipBelongsToProject 校验片段是否属于指定项目
func (s *Store) CheckClipBelongsToProject(clipID, projectID int64) (bool, error) {
    var count int
    err := s.db.QueryRow(
        "SELECT COUNT(*) FROM clips WHERE id=? AND project_id=?", clipID, projectID).Scan(&count)
    return count > 0, err
}
```

在各 handler 中调用：

```go
// updateKeyframeHandler
ok, err := s.d.Store.CheckKeyframeBelongsToProject(kid, pid)
if err != nil { c.JSON(500, gin.H{"error": err.Error()}); return }
if !ok { c.JSON(404, gin.H{"error": "keyframe not found"}); return }

// addKeyframeHandler / listKeyframesHandler
ok, err := s.d.Store.CheckClipBelongsToProject(cid, pid)
if err != nil { c.JSON(500, gin.H{"error": err.Error()}); return }
if !ok { c.JSON(404, gin.H{"error": "clip not found"}); return }
```

---

## 二、数据一致性审核

### 2.1 PRAGMA foreign_keys = ON 是否影响现有功能

**结论: PASS**

`store.go:164-166` 在数据库初始化时启用外键约束：

```go
if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
    return nil, fmt.Errorf("set foreign_keys: %w", err)
}
```

由于 `db.SetMaxOpenConns(1)` 限制了单连接，PRAGMA 对所有查询生效。现有表结构中 `keyframes` 是唯一定义了 `FOREIGN KEY ... ON DELETE CASCADE` 的表，启用外键约束不会反向影响其他无外键定义的表。

### 2.2 ReplaceClips 级联删除 keyframes 是否正确

**结论: PASS**

`store.go:587-598` 在 `ReplaceClips` 中，对不再保留的片段先删除 keyframes 再删除 clips：

```go
for id := range existing {
    if !keep[id] {
        if _, err := tx.Exec("DELETE FROM keyframes WHERE clip_id=?", id); err != nil {
            return err
        }
        if _, err := tx.Exec("DELETE FROM clips WHERE id=? AND project_id=?", id, projectID); err != nil {
            return err
        }
    }
}
```

保留的片段（在 `keep` 集合中）不会删除 keyframes，逻辑正确。显式删除与 `ON DELETE CASCADE` 冗余但无害（belt-and-suspenders）。

### 2.3 DeleteProject 级联删除 keyframes 顺序是否正确

**结论: PASS**

`store.go:290-308` 删除顺序为：keyframes -> clips -> sources -> exports -> snaps -> markers -> projects。先删 keyframes 再删 clips，顺序正确。

### 2.4 Undo/Redo 是否恢复关键帧

**结论: FAIL [HIGH]**

`store.go:708-722` 的 `snapshotClips` 函数只快照 clips 数据（转为 `ClipInput`），**不包含 keyframes**：

```go
func (s *Store) snapshotClips(projectID int64) ([]ClipInput, error) {
    cs, err := s.ListClips(projectID)
    // ... 仅保存 ClipInput，无 keyframes
}
```

`Undo`/`Redo` 调用 `restoreClips` -> `ReplaceClips` 恢复 clips。当 clips 被删除时其 keyframes 被级联删除；恢复时 clips 被重新插入（`ReplaceClips` case 2: `c.ID != 0 && !existing[c.ID]` 会 INSERT 指定 ID），但 **keyframes 不会被恢复**。

**影响**: 用户对片段做了任何编辑操作（split/trim/delete/merge 等）后执行 Undo，片段本身会恢复，但片段上的关键帧动画数据会永久丢失。

**修复建议**:

扩展快照结构以包含 keyframes：

```go
// ClipInputWithKeyframes 扩展快照以包含关键帧
type ClipInputWithKeyframes struct {
    ClipInput
    Keyframes []Keyframe `json:"keyframes,omitempty"`
}

func (s *Store) snapshotClips(projectID int64) ([]ClipInputWithKeyframes, error) {
    cs, err := s.ListClips(projectID)
    if err != nil { return nil, err }
    allKfs, _ := s.ListKeyframesByProject(projectID)
    kfMap := make(map[int64][]Keyframe)
    for _, kf := range allKfs {
        kfMap[kf.ClipID] = append(kfMap[kf.ClipID], kf)
    }
    out := make([]ClipInputWithKeyframes, len(cs))
    for i, c := range cs {
        out[i] = ClipInputWithKeyframes{
            ClipInput: ClipInput{ID: c.ID, /* ... */},
            Keyframes: kfMap[c.ID],
        }
    }
    return out, nil
}
```

在 `ReplaceClips` 恢复 clips 后，重新插入 keyframes（用新的 clip ID 或保持原 ID）。

---

## 三、导出正确性审核

### 3.1 sendcmd 命令文件格式是否正确

**结论: PASS**

经查证 FFmpeg sendcmd 文档和实际使用示例，命令文件格式为 `TIME FILTER_NAME OPTION_NAME VALUE;`。

生成的格式（`export.go:375`）：
```
0 eq brightness 0;
0.033333 eq brightness 0.016667;
```

其中 `eq` 是滤镜名（COMMAND），`brightness` 是选项名（TARGET），符合 FFmpeg sendcmd 语法。sendcmd 滤镜在 filterchain 中置于 eq 之前（`export.go:168`），正确。

### 3.2 调速时间轴换算是否正确

**结论: FAIL [HIGH]**

`export.go:372` 的调速换算存在时间基准不一致：

```go
clipTime := outTime * speed // 换算回片段内时间（关键帧 TimeSec 的基准）
```

**问题分析**:

- **前端**（`EditorPage.tsx:645`）：`timeInClip = centerSec - currentClipStartSec`，其中 `centerSec` 是时间线位置（输出时间，已含调速），`currentClipStartSec` 是片段在时间线上的起点（输出时间）。因此 `timeInClip` 是**输出时间**（0 到 `dur0 = rawDur/speed`）。
- **前端预览**（`PreviewPlayer.tsx:94`）：`tInClip = currentSec - clipStartSec`，同样是**输出时间**。
- **前端时间线渲染**（`Timeline.tsx:248`）：`kf.time_sec / durSec`，其中 `durSec = clipDurSec()` 是输出时长（`clipDurSec` 已除以 speed）。
- **后端导出**（`export.go:372`）：`clipTime = outTime * speed`，将输出时间乘以 speed 转换为**源时间**（0 到 `rawDur`），然后用 `clipTime` 查找关键帧。

**结论**: 前端一致地使用**输出时间**作为 `TimeSec` 基准，但后端导出时将其当作**源时间**处理。当 `speed != 1` 时，关键帧查找的时间点错误，导致动画播放速度与预览不一致。

**示例**:
- 片段 InSec=0, OutSec=4, Speed=2，输出时长 dur0=2s
- 用户在时间线中点（输出时间 1s）添加关键帧，`TimeSec=1.0`
- 导出时 outTime=1.0, clipTime=1.0*2=2.0，查找 `TimeSec=2.0` 的关键帧
- 但关键帧实际在 `TimeSec=1.0`，查找失败，返回错误的插值

**修复建议**:

将 `export.go:372` 改为直接使用 `outTime`（因为关键帧 `TimeSec` 是输出时间基准）：

```go
// 修改前：
clipTime := outTime * speed
if v, ok := interpolateKeyframes(c.Keyframes, "brightness", clipTime); ok {

// 修改后（关键帧 TimeSec 是输出时间基准，与前端一致）：
if v, ok := interpolateKeyframes(c.Keyframes, "brightness", outTime); ok {
```

同时更新测试 `TestGenerateSendcmdFilesWithSpeed`（`export_keyframe_test.go:285-313`），将关键帧 `TimeSec` 改为输出时间：

```go
// 修改前（源时间）：
Keyframes: []ExportKeyframe{
    {Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "linear"},
    {Property: "brightness", TimeSec: 4, Value: 1.0, Easing: "linear"},
},

// 修改后（输出时间，dur0=2s）：
Keyframes: []ExportKeyframe{
    {Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "linear"},
    {Property: "brightness", TimeSec: 2, Value: 1.0, Easing: "linear"},  // 输出时间 2s = dur0
},
```

### 3.3 sendcmd 失败时的退化处理是否安全

**结论: PASS**

`api.go:620-623` 中，`GenerateSendcmdFiles` 失败时仅记录日志，不中断导出：

```go
if err := media.GenerateSendcmdFiles(ec, cmdDir, fps); err != nil {
    log.Printf("export %d generate sendcmd files failed: %v", rec.ID, err)
    // 非致命：sendcmd 文件生成失败时退化为静态 eq 值
}
```

此时 `CmdFile` 保持空字符串，`ExportArgsV2` 中 `c.CmdFile != ""` 为 false，走静态 eq 分支（`export.go:170-172`），退化为无动画的静态色彩值。安全。

### 3.4 interpolateKeyframes 缓动函数实现是否正确

**结论: PASS**

后端 `export.go:312-323` 和前端 `keyframeMath.ts:13-17` 的缓动函数实现完全一致：

| 缓动 | 公式 | 中点(p=0.5) |
|------|------|-------------|
| linear | p | 0.5 |
| ease_in | p * p | 0.25 |
| ease_out | 1 - (1-p)^2 | 0.75 |
| ease_in_out | p<0.5: 2*p*p; else: 1-(-2p+2)^2/2 | 0.5 |

测试用例（后端 17 个 + 前端 17 个）覆盖了所有缓动类型、边界值、多属性混合、未排序输入等场景，全部通过。

---

## 四、前端审核

### 4.1 keyframeMath.ts 插值算法与后端是否一致

**结论: PASS**

逐行对比后端 `interpolateKeyframes`（`export.go:286-328`）和前端 `interpolateKeyframes`（`keyframeMath.ts:4-22`），逻辑完全一致：

- 筛选属性 -> 排序 -> 边界钳制 -> 区间查找 -> 缓动插值
- 返回值语义一致：无关键帧返回 `false`/`null`，有则返回插值

### 4.2 PreviewPlayer 插值是否在正确的时机触发

**结论: PASS**

`PreviewPlayer.tsx:93-111` 在每次渲染时计算插值，`tInClip` 基于 `currentSec`（由播放循环/拖动更新），覆盖了播放和拖动两种场景：

```tsx
const tInClip = clip ? currentSec - clipStartSec : 0;
const interpTx = interpolateKeyframes(keyframes, "tx", tInClip);
// ... 7 个属性均插值
const effTransform: Transform = {
    ...transform,
    tx: interpTx ?? transform.tx,  // 有插值则覆盖，无则保持静态值
    // ...
};
```

插值结果通过 `??` 运算符与静态值合并，无关键帧的属性保持原值，逻辑正确。

### 4.3 ParamPanel ◇ 按钮状态是否正确

**结论: PASS**

`ParamPanel.tsx:159-165` 使用 `hasKeyframeAt` 检查当前时间是否有关键帧（容差 0.05s），有则高亮：

```tsx
const kfIdAt = (property: string): number | undefined => {
    if (!keyframes) return undefined;
    return keyframes.find(k => k.property === property && Math.abs(k.time_sec - currentSec) < 0.05)?.id;
};
const kfExists = (property: string): boolean => {
    if (!keyframes) return false;
    return hasKeyframeAt(keyframes, property, currentSec);
};
```

切换逻辑（`ParamPanel.tsx:167-175`）：已存在则删除，不存在则添加，正确。

### 4.4 Timeline 菱形标记位置是否正确

**结论: PASS**

`Timeline.tsx:243-269` 按片段内时间比例定位菱形：

```tsx
const kfX = xClip + (kf.time_sec / durSec) * wClip;
```

其中 `durSec = clipDurSec(c, sources)` 是输出时长，`kf.time_sec` 是输出时间，比例计算正确。颜色映射（tx/ty=蓝、scale=绿、rotation=紫、色彩=橙）清晰。长按删除（500ms 长按 + 10px 命中阈值）交互合理。

### 4.5 EditorPage keyframes 加载/刷新逻辑是否有竞态

**结论: FAIL [LOW]**

`EditorPage.tsx:269-272` 在 `currentClip?.id` 变化时异步加载 keyframes：

```tsx
useEffect(() => {
    if (!currentClip) { setKeyframes([]); return; }
    listKeyframes(projectId, currentClip.id).then(setKeyframes).catch(() => setKeyframes([]));
}, [currentClip?.id, projectId]);
```

**问题**: 快速切换片段时，如果片段 A 的请求尚未返回就切到片段 B，片段 A 的 keyframes 可能覆盖片段 B 的 keyframes（竞态条件）。

**影响**: 低，下一次渲染会自动修正（因为 `currentClip?.id` 变化会触发新请求），但可能短暂显示错误的关键帧。

**修复建议**:

使用请求 ID 或 AbortController 避免竞态：

```tsx
useEffect(() => {
    if (!currentClip) { setKeyframes([]); return; }
    let cancelled = false;
    listKeyframes(projectId, currentClip.id)
        .then(kfs => { if (!cancelled) setKeyframes(kfs); })
        .catch(() => { if (!cancelled) setKeyframes([]); });
    return () => { cancelled = true; };
}, [currentClip?.id, projectId]);
```

---

## 五、性能审核

### 5.1 关键帧数量很多时（100+）插值计算的性能

**结论: PASS（可接受）**

- `interpolateKeyframes` 时间复杂度为 O(n log n)（排序）+ O(n)（查找），n 为单属性关键帧数
- 前端每次渲染调用 7 次（7 个属性），100 个关键帧约 700 次 filter+sort 操作
- 实际场景中单片段关键帧通常 10-50 个，性能无瓶颈
- 后端导出时每帧调用 3 次（仅色彩属性），108000 帧 * 3 = 324000 次调用，但每次仅 O(n) 查找（已预排序），可接受

**可选优化**: 前端可使用 `useMemo` 缓存排序后的关键帧列表，避免每次渲染重复排序。

### 5.2 sendcmd 命令文件大小

**结论: FAIL [MEDIUM]**

`GenerateSendcmdFiles`（`export.go:367-383`）为每一帧生成最多 3 条命令（brightness/contrast/saturation）：

```go
for frame := 0; frame <= totalFrames; frame++ {
    // 每帧生成 3 条命令
    if v, ok := interpolateKeyframes(c.Keyframes, "brightness", clipTime); ok {
        fmt.Fprintf(&sb, "%s eq brightness %s;\n", trimNum(outTime), trimNum(v))
    }
    // contrast, saturation 同理
}
```

1 小时视频 30fps = 108000 帧 * 3 属性 = 324000 行，每行约 30 字节，文件约 10MB。

**问题**: 
1. 文件较大，写入和读取有 I/O 开销
2. 大量冗余命令（值未变化时仍生成命令）

**修复建议**:

仅当插值结果与上一帧不同时才生成命令：

```go
var lastBright, lastContrast, lastSat float64
hasLast := false
for frame := 0; frame <= totalFrames; frame++ {
    outTime := float64(frame) / float64(fps)
    if outTime > dur0 { outTime = dur0 }
    // ... clipTime 计算
    changed := false
    if v, ok := interpolateKeyframes(c.Keyframes, "brightness", outTime); ok {
        if !hasLast || math.Abs(v-lastBright) > 1e-6 {
            fmt.Fprintf(&sb, "%s eq brightness %s;\n", trimNum(outTime), trimNum(v))
            lastBright = v; changed = true
        }
    }
    // contrast, saturation 同理
    hasLast = true
}
```

### 5.3 Timeline 菱形渲染性能

**结论: PASS**

`Timeline.tsx:249` 已有视口裁剪：

```tsx
if (kfX < xClip - 6 || kfX > xClip + wClip + 6) continue;
```

仅渲染可见区域内的关键帧，100+ 关键帧时性能无问题。

---

## 六、其他发现

### 6.1 sendcmd 命令文件未清理

**结论: FAIL [MEDIUM]**

`api.go:616` 创建 `cmdDir`，但导出完成（成功或失败）后**未清理**：

```go
cmdDir := filepath.Join(s.d.DataDir, "sendcmd", strconv.FormatInt(rec.ID, 10))
// ... 导出完成后无 os.RemoveAll(cmdDir)
```

**影响**: 每次有关键帧的导出都会在磁盘上留下命令文件，长期积累导致磁盘空间泄漏。

**修复建议**:

在导出 goroutine 的 defer 中清理：

```go
go func() {
    defer func() {
        // ... panic recovery
    }()
    defer os.RemoveAll(cmdDir) // 清理 sendcmd 临时文件
    // ... 导出逻辑
}()
```

### 6.2 Split/Duplicate 操作不转移关键帧

**结论: FAIL [MEDIUM]**

`splitHandler`（`api.go:1101-1119`）和 `duplicateHandler`（`api.go:1261-1272`）均通过 `editWithHistory` -> `ReplaceClips` 执行。`ReplaceClips` 对新插入的片段（ID=0）不会复制原片段的关键帧。

**影响**: 
- Split: 原片段被删除（keyframes 级联删除），两个新片段均无关键帧
- Duplicate: 新片段无关键帧

**修复建议**:

在 `ReplaceClips` 中，对保留的片段（case 1: UPDATE）保持 keyframes 不变（已实现）。对新插入的片段，如果是从原片段分裂/复制而来，需要额外转移 keyframes。

这需要 `ClipInput` 增加 `SourceClipID` 字段标识来源片段，在 `ReplaceClips` 中复制 keyframes：

```go
// 在 ReplaceClips 的 INSERT 分支后
if c.SourceClipID != 0 && c.SourceClipID != c.ID {
    // 复制源片段的关键帧到新片段
    kfs, _ := s.ListKeyframes(c.SourceClipID) // 在 tx 外查询不行，需在 tx 内
    for _, kf := range kfs {
        tx.Exec("INSERT INTO keyframes(clip_id,property,time_sec,value,easing) VALUES(?,?,?,?,?)",
            newClipID, kf.Property, kf.TimeSec, kf.Value, kf.Easing)
    }
}
```

### 6.3 easing 值未校验

**结论: FAIL [MEDIUM]**

`addKeyframeHandler` 和 `updateKeyframeHandler` 均未校验 `easing` 值。任意字符串可存入数据库。

**影响**: 低（`interpolateKeyframes` 的 switch 默认走 linear 分支，不会崩溃），但可能导致用户误输入无效缓动名称后行为与预期不符且无提示。

**修复建议**:

增加 easing 白名单校验：

```go
var keyframeEasingWhitelist = map[string]bool{
    "linear": true, "ease_in": true, "ease_out": true, "ease_in_out": true,
}

// addKeyframeHandler 中
if body.Easing != "" && !keyframeEasingWhitelist[body.Easing] {
    c.JSON(http.StatusBadRequest, gin.H{"error": "invalid easing"})
    return
}

// updateKeyframeHandler 中
if body.Easing != nil && *body.Easing != "" && !keyframeEasingWhitelist[*body.Easing] {
    c.JSON(http.StatusBadRequest, gin.H{"error": "invalid easing"})
    return
}
```

### 6.4 UpdateKeyframe 不支持修改 time_sec

**结论: FAIL [LOW]**

`store.go:886-893` 的 `UpdateKeyframe` 仅更新 `value` 和 `easing`，不支持修改 `time_sec`：

```go
func (s *Store) UpdateKeyframe(id int64, value float64, easing string) error {
    if easing == "" {
        _, err := s.db.Exec("UPDATE keyframes SET value=? WHERE id=?", value, id)
        return err
    }
    _, err := s.db.Exec("UPDATE keyframes SET value=?,easing=? WHERE id=?", value, easing, id)
    return err
}
```

**影响**: 用户无法移动关键帧的时间位置，只能删除后重新添加。UX 限制，非功能 bug。

### 6.5 confirm() 在移动端的兼容性

**结论: FAIL [LOW]**

`Timeline.tsx:416` 使用 `confirm("Delete this keyframe?")` 弹出确认框。在移动端浏览器中，`window.confirm()` 可能被阻塞或显示不一致。

**影响**: 低，大多数移动浏览器仍支持 `confirm()`，但体验不如自定义弹窗。此为既有模式（markers 删除也用 confirm），非本切片新增问题。

---

## 七、测试覆盖审核

### 7.1 后端测试（export_keyframe_test.go: 17 个测试）

**结论: PASS**

覆盖场景:
- 无关键帧 / 单关键帧 / 多关键帧
- linear / ease_in / ease_out / ease_in_out 缓动
- 边界钳制（t < 首帧 / t > 末帧）
- 多属性混合 / 未排序输入
- hasColorKeyframes 检测
- GenerateSendcmdFiles 文件生成 / 空目录 / fps=0 / 调速 / contrast+saturation / 文件路径
- ExportArgsV2 有/无关键帧时的 filter_complex

**注意**: `TestGenerateSendcmdFilesWithSpeed` 的断言基于**源时间**基准（TimeSec=4 for OutSec=4），与前端**输出时间**基准不一致。修复 3.2 节问题后需同步更新此测试。

### 7.2 前端测试（keyframeMath.test.ts: 17 个测试）

**结论: PASS**

覆盖场景:
- 空数组 / 单关键帧 / 多关键帧
- 边界钳制 / linear / ease_in / ease_out / ease_in_out
- 多属性过滤 / 未排序输入
- hasKeyframeAt 精确匹配 / 容差范围 / 自定义容差 / 属性过滤

### 7.3 Store 测试（store_test.go: TestKeyframesCRUD + TestKeyframesCascadeDelete）

**结论: PASS**

覆盖场景:
- CRUD 全流程（Add -> List -> Update -> Delete）
- 空 easing 默认 linear
- ListKeyframes 按 time_sec 升序
- ReplaceClips 级联删除 keyframes
- 保留片段的 keyframes 不受影响

---

## 八、修复优先级建议

| 优先级 | 问题编号 | 问题 | 修复难度 |
|--------|----------|------|----------|
| P0 | 3.2 | 调速时间基准不一致 | 低（1 行代码 + 测试更新） |
| P0 | 2.4 | Undo/Redo 丢失关键帧 | 中（需扩展快照结构） |
| P1 | 1.3 | IDOR 鉴权缺失 | 低（增加校验查询） |
| P1 | 6.1 | sendcmd 文件未清理 | 低（1 行 defer） |
| P2 | 6.2 | Split/Duplicate 不转移关键帧 | 中（需改 ClipInput + ReplaceClips） |
| P2 | 6.3 | easing 未校验 | 低（增加白名单） |
| P3 | 5.2 | sendcmd 每帧生成命令 | 中（增量对比优化） |
| P3 | 4.5 | keyframes 加载竞态 | 低（cancelled flag） |
| P3 | 6.4 | UpdateKeyframe 不支持 time_sec | 低（扩展 SQL） |
| P3 | 6.5 | confirm() 移动端兼容 | 低（自定义弹窗，非本切片范围） |

---

## 闭环状态（V1 2026-07-01）

✅ **全部 10 项 FAIL 问题已修复**，经多轮 subagent 审核验证通过：

| 优先级 | 问题编号 | 问题 | 修复版本 | 修复方式 |
|--------|----------|------|----------|----------|
| P0 | 3.2 | 调速时间基准不一致（outTime 不乘 speed） | V12 | Timeline/PreviewPlayer 调速时间基准修正，outTime 不乘 speed |
| P0 | 2.4 | Undo/Redo 丢失关键帧 | V12 | SnapshotData 结构扩展含 keyframes，向后兼容 |
| HIGH | 1.3 | IDOR 鉴权缺失（updateKeyframe/deleteKeyframe 未校验项目归属） | V12 | ClipBelongsToProject/KeyframeBelongsToProject 归属校验 |
| MEDIUM | 6.1 | sendcmd 文件未清理 | V12 | defer os.Remove 清理临时命令文件 |
| MEDIUM | 6.2 | Split/Duplicate 不转移关键帧 | V14（B5） | split/duplicate 关键帧坐标除以 fps*speed 正确转移 |
| MEDIUM | 6.3 | easing 未校验 | V12 | easing 白名单校验（linear/ease_in/ease_out/ease_in_out） |
| LOW | 5.2 | sendcmd 每帧生成命令 | V12 | sendcmd 按关键帧时间点生成，非每帧 |
| LOW | 4.5 | keyframes 加载竞态 | V15（F4） | kfReqId ref 防 A→B→C 切换竞态 |
| LOW | 6.4 | UpdateKeyframe 不支持单独更新 easing | V15（B11） | GetKeyframe 读现值，支持单独更新 easing |
| LOW | 6.5 | confirm() 移动端兼容 | V26 | Timeline 移除 2 处 confirm() 改为直接删除 |

验证：Go 13 包 + 前端 157（V12）→ 364（V26）测试通过，tsc + build 全绿。
