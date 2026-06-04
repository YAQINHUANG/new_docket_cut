# 项目管理 + 导出列表管理 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development

**Goal:** 项目管理(新建/配置素材路径/复制/删除/重命名) + 导出列表(删除/播放/属性/重命名)

**修订历史:**
- V1 (2026-06-04): 初始版本

---

## Task 1: 项目重命名

**Files:** Modify `internal/api/api.go`, `web/src/ProjectsPage.tsx`, `internal/api/api_test.go`

- [ ] 后端: `PUT /api/projects/:id/rename {name}` → 更新 projects.name
- [ ] 前端: 项目卡片加重命名按钮 → inline input 编辑

## Task 2: 项目删除

**Files:** Modify `internal/api/api.go`, `internal/store/store.go`, `web/src/ProjectsPage.tsx`

- [ ] 后端: `DELETE /api/projects/:id` → 删除项目及关联 clips/sources/exports/代理文件
- [ ] 前端: 删除按钮 + 确认提示

## Task 3: 项目复制

**Files:** Modify `internal/api/api.go`, `web/src/ProjectsPage.tsx`

- [ ] 后端: `POST /api/projects/:id/duplicate` → 复制项目名称+"(副本)"
- [ ] 前端: 复制按钮

## Task 4: 导出属性 + 重命名

**Files:** Modify `internal/api/api.go`, `web/src/ExportedList.tsx`

- [ ] 后端: `PUT /exports/:id/rename {name}` → 更新导出文件名
- [ ] 前端: ExportedList 显示分辨率/帧率/码率/文件大小/时长 + 重命名按钮
