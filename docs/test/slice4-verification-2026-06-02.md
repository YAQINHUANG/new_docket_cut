# 切片 4 验证报告：预览 + 画面变换

**日期:** 2026-06-02
**环境:** Windows 11 (Docker Desktop), Go 1.26.3, Node v24.13.1, React 18
**分支:** main
**对应计划:** `docs/superpowers/plans/2026-06-02-slice4-preview-transform.md`

修订历史:

- V1 (2026-06-02): 初始验证记录。

## 测试结果

| # | 检查点 | 结果 |
|---|--------|------|
| 1 | 后端全量测试 (8 包) | ✅ |
| 2 | 前端单元测试 (13 文件, 56 用例) | ✅ |
| 3 | 前端 TypeScript + Vite 构建 | ✅ |
| 4 | Docker 构建 + 启动 | ✅ |
| 5 | store: clip transform 字段持久化 (tx/ty/scale/rotation/fit_mode/flip_h/flip_v) | ✅ |
| 6 | store: SetAspectRatio + GetProject | ✅ |
| 7 | 后端 FitScale/Timecode 纯数学 | ✅ |
| 8 | API PATCH transform → fit_mode='custom' | ✅ |
| 9 | API PUT aspect ratio | ✅ |
| 10 | API POST copy-attrs-to | ✅ |
| 11 | API POST replace source | ✅ |
| 12 | TClip/toClipInputs 保留 transform (防 editWithHistory 丢数据) | ✅ |
| 13 | 前端 timecode/fitScale/cssTransform 纯函数 | ✅ |
| 14 | 前端 PreviewPlayer 组件 (时间码/播放暂停/全屏/帧步进) | ✅ |
| 15 | 前端 ParamPanel 组件 (双向绑定/比例/旋转/镜像/复制属性/替换) | ✅ |
| 16 | 前端 EditorPage 集成 (PreviewPlayer + ParamPanel 接线) | ✅ |

## 新增文件

```text
internal/timeline/transform.go + transform_test.go
web/src/transform.ts + transform.test.ts
web/src/PreviewPlayer.tsx + PreviewPlayer.test.tsx
web/src/ParamPanel.tsx + ParamPanel.test.tsx
```

## 修改文件

```text
internal/store/store.go, internal/store/store_test.go
internal/timeline/ops.go
internal/api/api.go, internal/api/api_test.go
web/src/api.ts, web/src/api.test.ts
web/src/EditorPage.tsx, web/src/EditorPage.test.tsx
```

## Commit 历史

```text
24d6fb7 feat: 参数面板双向绑定+变换手势+比例/旋转/镜像/复制属性/替换
2e9eb98 feat: 预览播放器(中线帧/时间码/播放暂停/全屏/帧步进)
4ef659f feat: 前端 适配/CSS变换/时间码 纯模块
4e1e6bd fix: TClip/toClipInputs 保留 transform 字段，防 editWithHistory 丢数据
af64140 feat: API 变换/比例/复制属性/替换源
cd6c21a feat: 适配缩放/时间码(向下取整)纯数学
e75cc23 fix: AppendClip 插入含 transform 列默认值，返回结构体与 DB 一致
f959385 feat: store clip 变换字段 + 项目输出比例
```
