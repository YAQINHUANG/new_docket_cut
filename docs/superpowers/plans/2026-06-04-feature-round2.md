# 第二轮功能增强 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 素材管理增强(批量导入/筛选/预览)、导出增强(进度条/队列)、时间线白色分隔线

**Architecture:** 后端新增批量导入端点，前端 SourceLibrary 加筛选/预览弹窗、ExportPage 进度轮询改 UI、Timeline 画布加白色分隔线。

**Tech Stack:** Go 1.26 Gin SQLite + React Vite/TS + Vitest

修订历史:

- V1 (2026-06-04): 初始版本。覆盖素材管理/导出增强/分隔线三项。

---

## 范围

**做：** 批量导入(POST 多路径)、库内筛选(分辨率/编码/状态)、库内预览播放(inline video)、导出进度轮询 UI(进度条)、导出队列管理、时间线白色分隔线。
**不做：** 多页选择、拖拽排序、FFmpeg 实时进度解析(轮询已够用)。

## 文件结构

```text
internal/api/api.go (修改)            # 批量导入端点
internal/store/store.go (修改)         # 批量导入 store
web/src/SourceLibrary.tsx (修改)       # 筛选下拉 + 预览弹窗
web/src/SourceLibrary.test.tsx (修改)  # 筛选测试
web/src/ExportPage.tsx (修改)          # 进度条 UI + 队列
web/src/ExportPage.test.tsx (修改)     # 进度条测试
web/src/Timeline.tsx (修改)            # 白色分隔线
web/src/timelineMath.ts (修改)         # 可选调整
```

---

## Task 1: 时间线白色分隔线

**Files:** Modify `web/src/Timeline.tsx`; Test existing `Timeline.test.tsx`

- [ ] **Step 1: 改 Timeline 底色间隙为白色**
  - 当前 `Timeline.tsx` 片段间靠 `gap = 2` 和底色 `#2c2c2e` 自然留暗缝
  - 改：画完底色块后，在间隙处画白色竖线（`strokeStyle = "#fff"`，`lineWidth = 1`）

```typescript
// 片段底色块之后、缩略图之前：
ctx.fillStyle = colors[i % colors.length];
ctx.fillRect(xGap, top, wGap, bh);
// 片段间白色分隔线
if (i > 0) {
  ctx.strokeStyle = "#fff";
  ctx.lineWidth = 1;
  ctx.beginPath();
  ctx.moveTo(xClip, top);
  ctx.lineTo(xClip, top + bh);
  ctx.stroke();
}
```

- [ ] **Step 2: 运行测试确认无回归**
  Run: `npx vitest run src/Timeline.test.tsx` → PASS

- [ ] **Step 3: Commit**
  `git commit -am "feat: 时间线片段间白色分隔线"`

---

## Task 2: 素材库筛选

**Files:** Modify `web/src/SourceLibrary.tsx`, `web/src/SourceLibrary.test.tsx`

- [ ] **Step 1: 写筛选测试**

```typescript
it("按编码格式筛选", () => {
  // ...
});
```

- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```tsx
// SourceLibrary 顶部加筛选下拉：
const [filterCodec, setFilterCodec] = useState("");
const codecs = [...new Set(sources.map((s) => s.codec).filter(Boolean))];
// 过滤后的 sources:
const filtered = filterCodec ? sources.filter((s) => s.codec === filterCodec) : sources;
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit**

---

## Task 3: 素材预览播放

**Files:** Modify `web/src/SourceLibrary.tsx`; Test in `SourceLibrary.test.tsx`

- [ ] **Step 1: 写测试** — 点击素材弹出视频播放器，有播放/暂停按钮
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```tsx
// SourceLibrary 每个素材条目加"预览"按钮，点击弹出 modal 播放视频
const [previewId, setPreviewId] = useState<number | null>(null);
// modal 内: <video src={/files/proxy/${previewId}.mp4} controls autoPlay />
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit**

---

## Task 4: 批量导入

**Files:** Modify `internal/api/api.go`, `internal/api/api_test.go`, `web/src/SourceBrowser.tsx`

- [ ] **Step 1: 写测试** — `POST /api/projects/:id/sources/import-batch` with `{paths: [...]}` → 202
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```go
// api.go 加路由
authed.POST("/projects/:id/sources/import-batch", s.importBatchHandler)

// handler
func (s *server) importBatchHandler(c *gin.Context) {
 var body struct{ Paths []string `json:"paths"` }
 c.BindJSON(&body)
 var results []map[string]any
 for _, p := range body.Paths {
  if !s.pathAllowed(p) { continue }
  src, _ := s.d.Store.CreateSource(pathID(c), p)
  s.processImport(src, p, "", pathID(c))
  results = append(results, map[string]any{"id": src.ID, "path": p, "status": "importing"})
 }
 c.JSON(202, gin.H{"sources": results})
}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit**

---

## Task 5: 导出进度条

**Files:** Modify `web/src/ExportPage.tsx`, `web/src/ExportPage.test.tsx`

- [ ] **Step 1: 写测试** — 导出中时显示 `<progress>` 元素，轮询状态为 done 时 progress 满
- [ ] **Step 2: 运行确认失败** → FAIL
- [ ] **Step 3: 实现**

```tsx
// 导出中状态改为显示 progress bar
{status === "running" && (
  <progress value={undefined} style={{width:"100%"}} />
)}
// 导出完成: progress value={1}
```

- [ ] **Step 4: 运行确认通过** → PASS
- [ ] **Step 5: Commit**

---

## 完成标准

- 时间线片段间白色分隔线 ✅
- 素材库可按编码筛选 + 预览播放 ✅
- 批量导入端点 ✅
- 导出进度条 ✅
