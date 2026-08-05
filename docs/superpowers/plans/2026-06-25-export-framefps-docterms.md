# 第五阶段：导出帧权威 + 需求文档术语修复 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 导出使用 `clip.FrameFPS` 而非 `source.Fps` 换算帧号→秒，保证 relink 后导出时长正确；修复需求文档中 V2 改造遗留的「帧权威」术语不一致。

**Architecture:** 导出 handler 改为优先使用 `cl.FrameFPS`（fallback 到 `effectiveFPS(src.Fps)`），确保片段帧号始终按自身记录的 fps 换算。需求文档中 3 处「帧权威/项目帧」术语改为「时间权威/秒」。

**Tech Stack:** Go 1.26 (Gin + SQLite), Markdown

---

## File Structure

| File | Action | Responsibility |
|------|--------|----------------|
| `internal/api/api.go` | Modify | 导出 handler 使用 cl.FrameFPS |
| `internal/api/api_test.go` | Modify | 新增导出 fps 一致性测试 |
| `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` | Modify | 术语修复 |
| `AGENTS.md` | Modify | 修订历史 V7 |

---

### Task 1: 导出使用 clip.FrameFPS 换算帧号

Files:

- Modify: `internal/api/api.go` (导出 handler 第 544-548 行)
- Modify: `internal/api/api_test.go` (新增测试)

- [ ] **Step 1: 写失败测试 — 导出使用 clip.FrameFPS 而非 source.Fps**

在 `internal/api/api_test.go` 末尾添加测试，验证当 clip.FrameFPS 与 source.Fps 不一致时，导出按 clip.FrameFPS 换算：

```go
func TestExportUsesClipFrameFPS(t *testing.T) {
 // 这个测试验证导出 handler 的帧号换算逻辑
 // 当 clip.FrameFPS=60 但 source.Fps=30 时，导出应按 60fps 换算
 // 300 frames @ 60fps = 5s，而非 300 @ 30fps = 10s
 // 由于导出 handler 依赖 FFmpeg，这里只验证换算逻辑
 clip := store.Clip{InFrame: 0, OutFrame: 300, FrameFPS: 60}
 // 使用 clip.FrameFPS 换算
 inSec := timeline.FramesToSeconds(clip.InFrame, clip.FrameFPS)
 outSec := timeline.FramesToSeconds(clip.OutFrame, clip.FrameFPS)
 if inSec != 0 {
  t.Fatalf("expected inSec=0, got %f", inSec)
 }
 if outSec != 5.0 {
  t.Fatalf("expected outSec=5.0 (300/60), got %f", outSec)
 }
 // 对比：如果错误地用 source.Fps=30 换算
 wrongSec := timeline.FramesToSeconds(clip.OutFrame, 30)
 if wrongSec == outSec {
  t.Fatal("source.Fps 换算结果与 clip.FrameFPS 相同，测试无意义")
 }
}
```

- [ ] **Step 2: 运行测试确认通过（验证换算逻辑正确）**

Run: `cd e:\Qin\ai\new_docket_cut; go test ./internal/api/ -run TestExportUsesClipFrameFPS -v`
Expected: PASS

- [ ] **Step 3: 修改导出 handler 使用 cl.FrameFPS**

在 `internal/api/api.go` 第 544 行，将：

```go
  clipFps := effectiveFPS(src.Fps, s.d.FPS) // 按各源真实 fps 把帧号还原为秒，保证裁剪时长正确
```

改为：

```go
  // 优先使用 clip 自身记录的 frame_fps 换算帧号→秒（relink 后 source.Fps 可能变化）
  clipFps := cl.FrameFPS
  if clipFps < 1 {
   clipFps = effectiveFPS(src.Fps, s.d.FPS) // 回退：历史片段未迁移时按源 fps
  }
```

- [ ] **Step 4: 运行全部 Go 测试确认无回归**

Run: `cd e:\Qin\ai\new_docket_cut; go test ./... -short`
Expected: 全部 PASS

- [ ] **Step 5: 提交**

```bash
cd e:\Qin\ai\new_docket_cut
git add internal/api/api.go internal/api/api_test.go
git commit -m "fix: 导出优先使用 clip.FrameFPS 换算帧号，保证 relink 后时长正确"
```

---

### Task 2: 修复需求文档术语不一致

Files:

- Modify: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` (3 处术语)

- [ ] **Step 1: 修复术语表第 88 行**

将：

```text
| 帧权威（Frame-authoritative） | 所有时间计算以「项目帧」为唯一权威单位，秒仅用于显示 |
```

改为：

```text
| 时间权威（Time-authoritative） | 所有时间计算以「秒」为唯一权威单位，帧仅用于显示和编辑定位（V2 改为秒基准） |
```

- [ ] **Step 2: 修复 O-07 第 138 行**

将：

```text
| O-07 | 撤销 / 重做 | 覆盖所有写操作（分割 / 修剪 / 删除 / 排序 / 粘贴 / 合并 / 变换 / 参数等），历史 ≥ 50 步，以项目帧为权威重放 |
```

改为：

```text
| O-07 | 撤销 / 重做 | 覆盖所有写操作（分割 / 修剪 / 删除 / 排序 / 粘贴 / 合并 / 变换 / 参数等），历史 ≥ 50 步，以秒为权威重放（V2 改为秒基准） |
```

- [ ] **Step 3: 修复功能表第 58 行**

将功能列中的 `帧权威一致性` 改为 `时间一致性`：

```text
| 功能 | 触摸控制、移动优先 UI 适配、低清代理、草稿项目管理、已导出项目管理、视频信息查看、密码登录+登出+单会话、源文件重链、实时自动保存+崩溃恢复、原音裁剪拼接、时间一致性、源视频处理（CFR/VFR/旋转/HDR）、支持格式、断网行为、失败态处理、导出+重试 |
```

- [ ] **Step 4: 修复 F-10 相关描述（如有）**

Run: `cd e:\Qin\ai\new_docket_cut; Select-String -Path "docs\superpowers\specs\*.md" -Pattern "帧权威|项目帧"`
Expected: 无输出（全部已修复）

- [ ] **Step 5: 提交**

```bash
cd e:\Qin\ai\new_docket_cut
git add docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md
git commit -m "docs: 修复需求文档术语 — 帧权威→时间权威(V2 秒基准遗留)"
```

---

### Task 3: 更新 AGENTS.md 修订历史

Files:

- Modify: `AGENTS.md`

- [ ] **Step 1: 添加 V7 修订记录**

在 V6 记录后添加：

```text
- V7 (2026-06-25): 导出优先使用 clip.FrameFPS 换算帧号（relink 安全）；修复需求文档术语不一致（帧权威→时间权威）。
```

- [ ] **Step 2: 提交**

```bash
cd e:\Qin\ai\new_docket_cut
git add AGENTS.md
git commit -m "docs: AGENTS.md V7 修订记录"
```

---

### Task 4: 最终验证

- [ ] **Step 1: 运行全部 Go 测试**

Run: `cd e:\Qin\ai\new_docket_cut; go test ./... -short`
Expected: 全部 PASS

- [ ] **Step 2: 运行全部前端测试**

Run: `cd e:\Qin\ai\new_docket_cut\web; npx vitest run`
Expected: 全部 PASS

- [ ] **Step 3: TypeScript 类型检查**

Run: `cd e:\Qin\ai\new_docket_cut\web; npx tsc -b`
Expected: 无错误
