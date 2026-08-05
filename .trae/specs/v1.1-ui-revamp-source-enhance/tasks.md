# v1.1 UI 重排版与素材库增强 任务清单

> 本任务清单按依赖顺序排序，前序 Task 完成后才能开始后续 Task。每个 Task 都是独立可验证的工作单元。

## 任务依赖关系

- Task 1（文档同步）独立，可与其他 Task 并行
- Task 2（PreviewPlayer 进度条）独立
- Task 3（SourceLibrary 增强）依赖 Task 3.1 类型扩展
- Task 4（SourcePreviewModal 新组件）依赖 Task 3
- Task 5（EditorPage Tab 重构）依赖 Task 2/3/4
- Task 6（ParamPanel 高级折叠）依赖 Task 5
- Task 7（综合测试 + 集成）依赖全部

---

## Task 1: 文档同步（任务 5）

**Files:**
- Modify: `AGENTS.md`（新增 V39 修订记录）
- Modify: `CLAUDE.md`（同步至 V39）
- Modify: `docs/requirements.md`（新增 V10 修订，L-17/L-18）
- Modify: `docs/superpowers/plans/README.md`（路线图补切片 38）
- Modify: `CHANGELOG.md`（新增 [v1.1] 章节）
- Modify: `docs/superpowers/plans/next-phase-roadmap.md`（V5 归档说明）

- [ ] **Step 1: AGENTS.md 新增 V39 修订记录**
  - 记录本次 UI 重排版（4 Tab 模式）+ 素材库增强（帧数/时长/大小/格式+预览播放弹窗）+ 预览进度条 + 文档同步
- [ ] **Step 2: CLAUDE.md 同步至 V39**
- [ ] **Step 3: docs/requirements.md 新增 V10 修订**
  - L-17 素材库增强（帧数/时长/大小/格式+视频预览+预览播放弹窗）
  - L-18 预览播放区进度条拖动
- [ ] **Step 4: 路线图 README 补切片 38**
- [ ] **Step 5: CHANGELOG.md 新增 [v1.1] 章节**
  - 按 Keep a Changelog 格式记录 UI 重排版+素材库增强+预览进度条
- [ ] **Step 6: next-phase-roadmap.md V5 归档说明**
- [ ] **Step 7: Commit**
  ```bash
  git add AGENTS.md CLAUDE.md docs/requirements.md docs/superpowers/plans/README.md CHANGELOG.md docs/superpowers/plans/next-phase-roadmap.md
  git commit -m "docs: V39 同步 v1.1 UI 重排版与素材库增强 spec"
  ```

---

## Task 2: PreviewPlayer 进度条拖动（任务 4）

**Files:**
- Modify: `web/src/PreviewPlayer.tsx`
- Test: `web/src/__tests__/PreviewPlayer.test.tsx`

- [ ] **Step 1: 写失败测试 — 进度条渲染**
  ```typescript
  it('renders progress bar with draggable handle', () => {
    render(<PreviewPlayer {...defaultProps} />);
    const bar = screen.getByRole('slider', { name: /进度/i });
    expect(bar).toBeInTheDocument();
  });
  ```
- [ ] **Step 2: 运行测试验证失败**
  Run: `cd web && npx vitest run src/__tests__/PreviewPlayer.test.tsx -t "progress bar"`
  Expected: FAIL
- [ ] **Step 3: 实现进度条 UI**
  - 在控制条上方增加 `<div role="slider" aria-label="进度">` 容器
  - 内部 `<div>` 表示已播放部分（width: `${pct}%`）
  - 末尾 `<div>` 拖动手柄（14×14, 圆形, 蓝边 #0a84ff + 阴影）
- [ ] **Step 4: 写失败测试 — 拖动 seek**
  ```typescript
  it('seeks when user drags progress handle', () => {
    const onSeek = vi.fn();
    render(<PreviewPlayer {...defaultProps} onSeekSec={onSeek} />);
    const bar = screen.getByRole('slider', { name: /进度/i });
    fireEvent.pointerDown(bar, { clientX: 100 });
    fireEvent.pointerMove(bar, { clientX: 200 });
    fireEvent.pointerUp(bar);
    expect(onSeek).toHaveBeenCalled();
  });
  ```
- [ ] **Step 5: 实现 pointer 事件处理**
  - onPointerDown: 记录起始 x + 设置拖动态
  - onPointerMove: 计算 pct = (clientX - rect.left) / rect.width，调用 onSeekSec(pct * total)
  - onPointerUp: 清除拖动态
- [ ] **Step 6: 进度条与 centerSec 同步**
  - 播放时通过 useEffect 监听 currentSec，更新 width
- [ ] **Step 7: 运行测试验证通过**
  Run: `cd web && npx vitest run src/__tests__/PreviewPlayer.test.tsx`
  Expected: PASS
- [ ] **Step 8: Commit**
  ```bash
  git add web/src/PreviewPlayer.tsx web/src/__tests__/PreviewPlayer.test.tsx
  git commit -m "feat: PreviewPlayer 增加可拖动进度条"
  ```

---

> V3 (2026-08-03) 审核同步：历史任务中的 `size_bytes` 统一按当前实现改为 `file_size`；字段来源为后端真实 `ffprobe`/文件 stat，不得用时长×帧率估算。

## Task 3: SourceLibrary 增强（任务 2.1 — 帧数/时长/大小/格式 + 视频预览缩略图）

**Files:**
- Modify: `web/src/api.ts`（Source 类型扩展 frame_count/file_size 字段）
- Modify: `web/src/SourceLibrary.tsx`
- Test: `web/src/__tests__/SourceLibrary.test.tsx`

- [ ] **Step 1: 扩展 Source 类型**
  ```typescript
  // web/src/api.ts
  export type Source = {
    // ... 原有字段
    frame_count?: number;  // 新增
    file_size?: number;    // 新增，单位字节
    rotation?: number;     // V38 已有，确认前端类型声明
  };
  ```
- [ ] **Step 2: 写失败测试 — 横向卡片渲染**
  ```typescript
  it('renders horizontal card with thumbnail and metadata', () => {
    const source = { id: 1, name: 'test.mp4', status: 'ready', width: 1920, height: 1080, fps: 30, duration_sec: 83.5, frame_count: 2490, file_size: 12300000, bitrate: 8500000, strip_dir: '/strips/1', ... };
    render(<SourceLibrary sources={[source]} ... />);
    expect(screen.getByText('test.mp4')).toBeInTheDocument();
    expect(screen.getByText(/2,490 帧/)).toBeInTheDocument();
    expect(screen.getByText(/12.3 MB/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /预览/ })).toBeInTheDocument();
  });
  ```
- [ ] **Step 3: 运行测试验证失败**
- [ ] **Step 4: 重写 SourceLibrary 卡片 UI**
  - 改为横向 flex 布局：缩略图左(64×48) + 信息中 + 按钮列右
  - 缩略图：`<img src={stripFirstFrameURL(source.id)} onError={fallback to 🎬}/>` + 时长 badge
  - metadata：分辨率 · 帧率 · 格式 · 时长 + 帧数 · 大小 · 码率
  - status indicator：ready 绿/missing 红/failed 黄
  - 3 按钮：插入到当前之后/追加到末尾/预览
  - 空状态：`!loading && filtered.length === 0` 显示"暂无素材"
- [ ] **Step 5: 写失败测试 — missing 状态**
  ```typescript
  it('renders missing source with red icon and no action buttons', () => {
    const source = { id: 2, name: 'missing.mp4', status: 'missing', ... };
    render(<SourceLibrary sources={[source]} ... />);
    expect(screen.getByText('missing')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /插入/ })).not.toBeInTheDocument();
  });
  ```
- [ ] **Step 6: 实现 missing 状态分支**
- [ ] **Step 7: 运行测试验证通过**
- [ ] **Step 8: Commit**
  ```bash
  git add web/src/api.ts web/src/SourceLibrary.tsx web/src/__tests__/SourceLibrary.test.tsx
  git commit -m "feat: SourceLibrary 增强横向卡片+帧数/时长/大小/格式+缩略图"
  ```

---

## Task 4: SourcePreviewModal 新组件（任务 2.1 — 预览播放弹窗）

**Files:**
- Create: `web/src/SourcePreviewModal.tsx`
- Test: `web/src/__tests__/SourcePreviewModal.test.tsx`

- [ ] **Step 1: 写失败测试 — 弹窗渲染**
  ```typescript
  it('renders modal with video + controls + progress bar', () => {
    render(<SourcePreviewModal source={testSource} onClose={vi.fn()} />);
    expect(screen.getByText(/test.mp4/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /播放/ })).toBeInTheDocument();
    expect(screen.getByRole('slider', { name: /进度/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /关闭/ })).toBeInTheDocument();
  });
  ```
- [ ] **Step 2: 创建 SourcePreviewModal.tsx**
  ```typescript
  type Props = { source: Source; onClose: () => void };
  export function SourcePreviewModal({ source, onClose }: Props) {
    // video ref + 倍数 state + 进度 state
    // 控制条：⏪▶⏩ + 2x 倍数 + ⛶ 全屏
    // 进度条：可拖动，pointer 事件
    // × 关闭按钮 + ESC 键监听
    // 卸载时 pause + 释放 src
  }
  ```
- [ ] **Step 3: 实现 video + 控制条 + 进度条**
- [ ] **Step 4: 写失败测试 — 倍数切换**
  ```typescript
  it('cycles playback speed when clicking speed button', () => {
    render(<SourcePreviewModal source={testSource} onClose={vi.fn()} />);
    const speedBtn = screen.getByRole('button', { name: /1x/ });
    fireEvent.click(speedBtn);
    expect(screen.getByRole('button', { name: /2x/ })).toBeInTheDocument();
  });
  ```
- [ ] **Step 5: 实现倍数循环 0.5/1/2/4x**
- [ ] **Step 6: 写失败测试 — ESC 关闭**
  ```typescript
  it('closes on Escape key', () => {
    const onClose = vi.fn();
    render(<SourcePreviewModal source={testSource} onClose={onClose} />);
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(onClose).toHaveBeenCalled();
  });
  ```
- [ ] **Step 7: 实现 ESC 监听 + 卸载清理**
- [ ] **Step 8: SourceLibrary 集成预览弹窗**
  - SourceLibrary 增加 `previewId` state
  - 点击"预览"按钮设置 previewId
  - `previewId !== null` 时渲染 `<SourcePreviewModal source={...} onClose={() => setPreviewId(null)} />`
- [ ] **Step 9: 运行测试验证通过**
- [ ] **Step 10: Commit**
  ```bash
  git add web/src/SourcePreviewModal.tsx web/src/__tests__/SourcePreviewModal.test.tsx web/src/SourceLibrary.tsx
  git commit -m "feat: 新增 SourcePreviewModal 预览播放弹窗（倍数+进度条）"
  ```

---

## Task 5: EditorPage Tab 模式重构（任务 3）

**Files:**
- Modify: `web/src/EditorPage.tsx`
- Test: `web/src/EditorPage.test.tsx`

- [x] **Step 1: 写失败测试 — Tab 切换**
  ```typescript
  it('switches between 4 tabs when clicked', () => {
    render(<EditorPage {...defaultProps} />);
    expect(screen.getByText(/✂ 剪辑/).closest('div')).toHaveStyle({ color: '#0a84ff' });
    fireEvent.click(screen.getByText(/🎨 属性/));
    expect(screen.getByText(/🎨 属性/).closest('div')).toHaveStyle({ color: '#0a84ff' });
  });
  ```
- [x] **Step 2: 运行测试验证失败**
- [x] **Step 3: 添加 tab state**
  ```typescript
  const [activeTab, setActiveTab] = useState<'cut'|'props'|'src'|'export'>('cut');
  ```
- [x] **Step 4: 实现 4 Tab 切换栏 UI**
  - 4 个 div，flex:1，点击切换 activeTab
  - 当前 Tab 蓝色高亮 + 底部 2px 蓝边
- [x] **Step 5: 重排 PreviewPlayer 区域**
  - activeTab === 'cut'：30vh 展开预览
  - 其他 Tab：5vh 迷你条（仅 ▶ + 时间码 + ⌄）
- [x] **Step 6: 剪辑 Tab 内容区**
  - lastAction/lastError 提示条
  - ClipToolbar 8 按钮（6 列 grid）
  - 跳剪辑点 7 按钮 + 磁吸/剪切/跨项目粘贴/粘贴属性
  - 多选/批量删除/AI 计划
  - Timeline
  - 播放头信息
- [x] **Step 7: 属性 Tab 内容区**
  - Timeline 18vh
  - ParamPanel（变换+适配+属性操作+组操作）
  - 高级折叠 details
- [x] **Step 8: 素材 Tab 内容区**
  - SourceBrowser
  - SourceLibrary（含预览弹窗）
- [x] **Step 9: 导出 Tab 内容区**
  - ExportPage
  - ExportedList
- [x] **Step 10: 移除 "+ 标记" 按钮**
  - Timeline onAddMarker prop 不再传入
- [x] **Step 11: 运行测试验证通过**
  Run: `cd web && npx vitest run src/__tests__/EditorPage.test.tsx`
- [x] **Step 12: tsc 类型检查**
  Run: `cd web && npx tsc -b`
- [x] **Step 13: Commit**
  ```bash
  git add web/src/EditorPage.tsx web/src/__tests__/EditorPage.test.tsx
  git commit -m "feat: EditorPage 重构为 4 Tab 模式（剪辑/属性/素材/导出）"
  ```

---

## Task 6: ParamPanel 高级折叠（任务 3 — 不常用操作折叠）

**Files:**
- Modify: `web/src/ParamPanel.tsx`
- Test: `web/src/__tests__/ParamPanel.test.tsx`

- [ ] **Step 1: 写失败测试 — 高级默认折叠**
  ```typescript
  it('collapses advanced section by default', () => {
    render(<ParamPanel {...defaultProps} hasClip={true} />);
    expect(screen.getByText(/高级/)).toBeInTheDocument();
    // 调色滑块不可见
    expect(screen.queryByLabelText(/亮度/)).not.toBeVisible();
  });
  ```
- [ ] **Step 2: 运行测试验证失败**
- [ ] **Step 3: 重排 ParamPanel**
  - 直接显示：变换（比例+旋转+翻转）+ XY/缩放/旋转 输入框 + ◇关键帧 + 适配4 + 属性操作4
  - 折叠 details"▶ 高级"：
    - 调色5项（亮度/对比度/饱和度/色温/色调）+ ◇3 关键帧
    - 音量滑块 + 静音
    - 淡入淡出
    - 倒放
    - 调速
    - freeze
    - AI 建议区块
- [ ] **Step 4: 写失败测试 — 展开高级**
  ```typescript
  it('expands advanced section when clicked', () => {
    render(<ParamPanel {...defaultProps} hasClip={true} />);
    fireEvent.click(screen.getByText(/高级/));
    expect(screen.getByLabelText(/亮度/)).toBeVisible();
  });
  ```
- [ ] **Step 5: 运行测试验证通过**
- [ ] **Step 6: Commit**
  ```bash
  git add web/src/ParamPanel.tsx web/src/__tests__/ParamPanel.test.tsx
  git commit -m "feat: ParamPanel 高级折叠（调色/音量/淡入淡出/倒放/调速/freeze）"
  ```

---

## Task 7: 综合测试 + 集成验证

**Files:**
- Modify: 全部相关测试文件
- Run: 全量测试

- [ ] **Step 1: 运行全部前端测试**
  Run: `cd web && npx vitest run`
  Expected: 所有测试 PASS（≥ 380 测试，新增 ~15 测试）
- [ ] **Step 2: tsc 类型检查**
  Run: `cd web && npx tsc -b`
  Expected: 0 error
- [ ] **Step 3: 生产构建**
  Run: `cd web && npm run build`
  Expected: build 成功
- [ ] **Step 4: 后端测试不受影响**
  Run: `go test ./... -short`
  Expected: PASS（本次无后端改动）
- [ ] **Step 5: 真机目视验证**
  - 手机浏览器访问编辑器
  - 验证 4 Tab 切换
  - 验证素材库横向卡片+预览弹窗
  - 验证预览进度条拖动
  - 验证高级折叠
- [ ] **Step 6: 最终 commit**
  ```bash
  git add .
  git commit -m "test: v1.1 UI 重排版+素材库增强 综合测试通过"
  ```

---

# Task Dependencies

- Task 1（文档同步）独立，可与 Task 2/3 并行
- Task 2（PreviewPlayer 进度条）独立
- Task 3（SourceLibrary 增强）独立
- Task 4（SourcePreviewModal）依赖 Task 3
- Task 5（EditorPage Tab 重构）依赖 Task 2/3/4
- Task 6（ParamPanel 高级折叠）依赖 Task 5
- Task 7（综合测试）依赖全部
