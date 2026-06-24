# new_docket_cut 前端

手机端远程视频编辑器的前端应用，基于 React 19 + Vite 8 + TypeScript 6 构建。

## 技术栈

- **React 19** — UI 框架
- **Vite 8** — 构建工具与开发服务器
- **TypeScript 6** — 类型安全
- **Vitest** — 单元测试

## 目录结构

```
web/src/
├── App.tsx              # 应用入口与路由
├── EditorPage.tsx       # 主编排页面（时间线+预览+工具栏）
├── PreviewPlayer.tsx    # 预览播放器（手势+调速+变换）
├── Timeline.tsx         # Canvas 时间线渲染
├── ExportPage.tsx       # 导出参数配置与轮询
├── ProjectsPage.tsx     # 项目列表管理
├── LoginPage.tsx        # 登录页
├── SourceLibrary.tsx    # 素材库（导入+浏览）
├── SourceBrowser.tsx    # 文件浏览器
├── ParamPanel.tsx       # 画面变换参数面板
├── GroupToolbar.tsx     # 分组工具栏
├── ClipToolbar.tsx      # 片段工具栏
├── ExportedList.tsx     # 导出记录列表
├── StatusToasts.tsx     # 状态提示
├── OfflineBanner.tsx    # 断网只读提示
├── api.ts               # API 调用封装
├── timelineMath.ts      # 时间线数学计算（秒基准）
├── timelineGesture.ts   # 时间线手势状态机
├── transform.ts         # 画面变换计算
├── exportDims.ts        # 分辨率档位→宽高
└── mediaFmt.ts          # 媒体信息格式化
```

## 开发命令

```bash
cd web
npm install          # 安装依赖
npm run dev          # 启动开发服务器（需后端在 :8080 运行）
npx tsc -b           # TypeScript 类型检查
npx vitest run       # 运行单元测试
npm run build        # 生产构建到 dist/
```

## 注意事项

- 测试务必在 `web/` 目录运行，否则 Node 环境缺少 `document` 对象
- 前端构建产物在 `web/dist/`，Dockerfile 自动执行 `npm ci + npm run build`
- 代码注释用中文；用户可见文案用英文；标识符用英文
