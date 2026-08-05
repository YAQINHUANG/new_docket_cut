# 切片 3 验证报告：时间线 + 编辑核心

**日期:** 2026-06-02
**环境:** Windows 11 (Docker Desktop), Go 1.26.3, Node v24.13.1, React 18
**分支:** main
**对应计划:** `docs/superpowers/plans/2026-06-02-slice3-timeline-editing.md`

修订历史:

- V1 (2026-06-02): 初始验证记录。

## 测试结果

| # | 检查点 | 结果 |
|---|--------|------|
| 1 | 后端全量测试 (8 包) | ✅ |
| 2 | 前端单元测试 (10 文件, 23 用例) | ✅ |
| 3 | 前端构建 | ✅ tsc + vite |
| 4 | Docker 构建 + 启动 | ✅ |
| 5 | 分割 API | ✅ clip 1→2 |
| 6 | 撤销后帧保留 | ✅ 快照 JSON 修复 |
| 7 | 重做 | ✅ |
| 8 | 纯函数 8 测试 (split/trim/delete/reorder/merge/duplicate) | ✅ |
| 9 | Canvas 时间线渲染 + ClipToolbar | ✅ |
| 10 | ClipInput json 修复 | ✅ in_frame/out_frame |

## 修复

`ClipInput.InFrame`/`OutFrame` 标签 `json:"-"` → `json:"in_frame"/"out_frame"`。撤销快照帧数据不再丢失。

## 新增文件

```text
internal/timeline/ops.go + ops_test.go
internal/store/history_test.go
web/src/timelineMath.ts + .test.ts
web/src/timelineGesture.ts + .test.ts
web/src/Timeline.tsx + .test.tsx
web/src/ClipToolbar.tsx + .test.tsx
```

## 修改文件

```text
internal/store/store.go, internal/api/api.go, web/src/api.ts
web/src/EditorPage.tsx, web/src/EditorPage.test.tsx
