# 切片 20：P1 第五批 — 关键帧动画

**对应需求:** `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` V7
**覆盖需求:** L-08 关键帧动画
**前置条件:** 切片 1-19 全部完成

## 目标

实现关键帧动画系统：片段属性（position/缩放/旋转/调色）按时间线变化，支持菱形关键帧点拖拽编辑和缓动函数，导出时按关键帧插值。

## 技术方案

### 数据模型

新增 `keyframes` 表：

```sql
CREATE TABLE keyframes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    clip_id INTEGER NOT NULL,
    property TEXT NOT NULL,      -- tx/ty/scale/rotation/brightness/contrast/saturation
    time_sec REAL NOT NULL,      -- 关键帧在片段内的时间位置（秒）
    value REAL NOT NULL,         -- 属性值
    easing TEXT DEFAULT 'linear', -- linear/ease_in/ease_out/ease_in_out
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (clip_id) REFERENCES clips(id) ON DELETE CASCADE
);
CREATE INDEX idx_keyframes_clip ON keyframes(clip_id);
```

### 插值算法

```text
// 在时间 t 处，对 property 的关键帧列表进行插值
function interpolate(keyframes, t):
    if len(keyframes) == 0: return null  // 无关键帧，用静态值
    if len(keyframes) == 1: return keyframes[0].value  // 单关键帧，恒定
    // 找到 t 所在的两个关键帧 k1, k2
    if t <= k1.time: return k1.value
    if t >= kN.time: return kN.value
    find k1, k2 where k1.time <= t < k2.time
    progress = (t - k1.time) / (k2.time - k1.time)
    // 应用缓动函数
    switch k1.easing:
        linear: p = progress
        ease_in: p = progress * progress
        ease_out: p = 1 - (1 - progress) * (1 - progress)
        ease_in_out: p = progress < 0.5 ? 2*p*p : 1 - pow(-2*p+2, 2)/2
    return k1.value + (k2.value - k1.value) * p
```

### 导出方案

使用 FFmpeg `sendcmd` 滤镜动态修改 filter 参数：

- 为每个有关键帧的片段生成 `sendcmd` 命令文件
- 在 filter_complex 中用 `sendcmd` 驱动 `eq`/`scale`/`rotate` 等滤镜参数变化
- 对于 position/scale，用 `zoompan` 滤镜实现帧级控制

简化方案（首版）：仅支持 scale/rotation/brightness/contrast/saturation 的关键帧导出，position(tx/ty) 暂不支持（zoompan 复杂度高）。

## 任务分解

### Task 1：后端 — 数据模型 + CRUD API

- `internal/store/store.go`：
  - 新增 `Keyframe` 结构体
  - 创建 keyframes 表（ensureSchema）
  - `ListKeyframes(clipID) []Keyframe`
  - `AddKeyframe(clipID, property, timeSec, value, easing) *Keyframe`
  - `UpdateKeyframe(id, value, easing)` — 拖拽修改
  - `DeleteKeyframe(id)`
  - `DeleteKeyframesByClip(clipID)` — 级联删除
  - DeleteProject 级联删除 keyframes（通过 clips → keyframes）
- `internal/api/api.go`：
  - `GET /api/projects/:id/clips/:cid/keyframes`
  - `POST /api/projects/:id/clips/:cid/keyframes`
  - `PATCH /api/projects/:id/keyframes/:kid`
  - `DELETE /api/projects/:id/keyframes/:kid`

### Task 2：前端 — Timeline 关键帧 UI

- `web/src/Timeline.tsx`：
  - 在有 keyframes 的片段上绘制菱形标记（◇）
  - 菱形位置 = 片段内 time_sec 对应的 x 坐标
  - 不同属性用不同颜色区分
  - 长按菱形可删除
- `web/src/api.ts`：Keyframe 类型 + CRUD 函数

### Task 3：前端 — ParamPanel + PreviewPlayer 插值

- `web/src/ParamPanel.tsx`：
  - 每个可动画属性旁添加 ◇ 按钮（添加关键帧到当前时间）
  - 按钮高亮表示当前时间有关键帧
- `web/src/PreviewPlayer.tsx`：
  - 播放时根据当前时间插值计算属性值
  - 应用到 CSS transform/filter
- `web/src/EditorPage.tsx`：
  - keyframes 状态管理
  - 加载/保存关键帧

### Task 4：导出关键帧插值

- `internal/media/export.go`：
  - 为有 keyframes 的片段生成 sendcmd 命令文件
  - filter_complex 中集成 sendcmd 驱动 eq/scale 参数
  - 首版仅支持 brightness/contrast/saturation/scale/rotation

### Task 5：测试 + 构建

- `go test ./... -short`
- `cd web && npx vitest run && npx tsc -b && npm run build`
- 新增测试：
  - `store_test.go`：keyframes CRUD
  - `Timeline.test.tsx`：关键帧标记渲染
  - 插值算法单元测试

## 验证方式

- 真机：选中片段 → ParamPanel 点击 ◇ 添加关键帧 → 播放预览插值效果 → 导出验证
- API 冒烟：`GET /api/projects/1/clips/1/keyframes` 返回关键帧列表
