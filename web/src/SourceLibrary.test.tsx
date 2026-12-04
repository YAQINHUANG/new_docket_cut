import { render, screen, waitFor, fireEvent, act } from "@testing-library/react";
import { describe, it, expect, vi, afterEach } from "vitest";
import { SourceLibrary } from "./SourceLibrary";

// 默认 mock 数据：listSources 返回 ready + pending 两条；connectProgress 返回空 disconnect
// 用 vi.hoisted 提升，使 vi.mock factory 可引用；afterEach 中恢复，防止 K-1 等测试改写 mock 后污染（P1-2）
const { DEFAULT_SOURCES } = vi.hoisted(() => ({
  DEFAULT_SOURCES: [
    { id: 5, status: "ready", proxy_path: "/p/5.mp4", duration_sec: 5, path: "/media/a.mp4", width: 3840, height: 2160, rotation: 270, fps: 30, bitrate: 2_100_000, codec: "h264" },
    { id: 6, status: "pending", proxy_path: "", duration_sec: 0, path: "/media/b.mp4", codec: "" },
  ],
}));

vi.mock("./api", () => ({
  listSources: vi.fn().mockResolvedValue(DEFAULT_SOURCES),
  connectProgress: vi.fn().mockReturnValue(() => {}),
  sourceFrameURL: vi.fn((pid: number, sid: number, sec: number) => `/api/projects/${pid}/sources/${sid}/frame?sec=${sec}`),
  // 切片51：SourcePreviewModal 现通过 proxyMediaURL helper 构造代理视频 URL，mock 需导出该 helper
  proxyMediaURL: vi.fn((sourceId: number) => `/files/proxy/${sourceId}.mp4`),
  // 审核 P0 修复：SourcePreviewModal path 模式迁移到 previewFileURL helper
  previewFileURL: vi.fn((path: string) => `/api/preview-file?path=${encodeURIComponent(path)}`),
}));

describe("SourceLibrary", () => {
  // P1-2: 恢复 listSources / connectProgress 默认 mock，防止前一个测试改写后污染后续测试
  afterEach(async () => {
    const { listSources, connectProgress } = await import("./api");
    (listSources as unknown as ReturnType<typeof vi.fn>).mockReset();
    (listSources as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(DEFAULT_SOURCES);
    (connectProgress as unknown as ReturnType<typeof vi.fn>).mockReset();
    (connectProgress as unknown as ReturnType<typeof vi.fn>).mockReturnValue(() => {});
  });

  it("shows status and add button only for ready", async () => {
    const onAdd = vi.fn();
    render(<SourceLibrary projectId={1} onAdd={onAdd} />);
    await waitFor(() => screen.getByText(/a.mp4/));
    // O-10 改造后：ready 素材显示「追加到末尾」按钮且 enabled
    expect(screen.getByRole("button", { name: /append to end|追加到末尾/i })).toBeEnabled();
    expect(screen.getByText(/pending/)).toBeTruthy();
  });

  it("重试耗尽时可在原素材库恢复，服务端快照和连接补偿各读取一次", async () => {
    const { listSources, connectProgress } = await import("./api");
    const progress = vi.mocked(connectProgress);
    const list = vi.mocked(listSources);
    const disconnect = vi.fn();
    progress.mockReturnValue(disconnect);
    const onAdd = vi.fn();
    const { rerender } = render(<SourceLibrary projectId={1} onAdd={onAdd} online={false} />);
    await screen.findByText(/pending/);
    act(() => progress.mock.calls[0][5]!());
    const button = screen.getByRole("button", { name: "恢复素材进度" });
    expect(button).toBeDisabled();
    rerender(<SourceLibrary projectId={1} onAdd={onAdd} online />);
    expect(button).toBeEnabled();
    list.mockResolvedValueOnce(DEFAULT_SOURCES).mockResolvedValueOnce([
      DEFAULT_SOURCES[0], { ...DEFAULT_SOURCES[1], status: "ready" },
    ]);
    fireEvent.click(button);
    expect(disconnect).toHaveBeenCalledTimes(1);
    expect(progress).toHaveBeenCalledTimes(2);
    expect(progress.mock.calls[1][4]).toBe(true);
    expect(list).toHaveBeenCalledTimes(2);
    act(() => progress.mock.calls[1][2]!());
    await waitFor(() => expect(screen.getAllByRole("button", { name: "追加到末尾" })).toHaveLength(2));
    act(() => progress.mock.calls[0][5]!());
    expect(screen.queryByRole("button", { name: "恢复素材进度" })).toBeNull();
    expect(onAdd).not.toHaveBeenCalled();
  });

  it("切换项目会清除已耗尽状态，迟来的旧项目通知不会显示恢复按钮", async () => {
    const { connectProgress } = await import("./api");
    const progress = vi.mocked(connectProgress);
    const onAdd = vi.fn();
    const { rerender } = render(<SourceLibrary projectId={1} onAdd={onAdd} />);
    await screen.findByText(/pending/);
    const oldExhausted = progress.mock.calls[0][5]!;
    act(() => oldExhausted());
    expect(screen.getByRole("button", { name: "恢复素材进度" })).toBeVisible();
    rerender(<SourceLibrary projectId={2} onAdd={onAdd} />);
    act(() => oldExhausted());
    expect(screen.queryByRole("button", { name: "恢复素材进度" })).toBeNull();
  });

  it("Windows 路径按反斜杠取素材文件名", async () => {
    const { listSources } = await import("./api");
    (listSources as unknown as ReturnType<typeof vi.fn>).mockResolvedValueOnce([
      { id: 10, status: "ready", proxy_path: "/p/10.mp4", duration_sec: 1, path: "C:\\media\\clip.mp4", codec: "h264" },
    ]);
    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    expect(await screen.findByText("clip.mp4")).toBeInTheDocument();
  });

  it("重复导入判定 exists 后刷新并移除临时素材", async () => {
    const { listSources, connectProgress } = await import("./api");
    const pendingSource = { id: 9, status: "pending", proxy_path: "", duration_sec: 0, path: "/media/duplicate.mp4", codec: "" };
    let wsCallback: ((m: unknown) => void) | null = null;
    (listSources as unknown as ReturnType<typeof vi.fn>).mockReset();
    (listSources as unknown as ReturnType<typeof vi.fn>)
      .mockResolvedValueOnce([pendingSource])
      .mockResolvedValueOnce([]);
    (connectProgress as unknown as ReturnType<typeof vi.fn>).mockReset();
    (connectProgress as unknown as ReturnType<typeof vi.fn>).mockImplementation(
      (_pid: number, cb: (m: unknown) => void) => {
        wsCallback = cb;
        return () => {};
      },
    );

    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    await screen.findByText(/duplicate\.mp4/);
    await act(async () => {
      wsCallback!({ source_id: 9, phase: "import", status: "exists" });
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    await waitFor(() => expect(screen.queryByText(/duplicate\.mp4/)).toBeNull(), { timeout: 5000 });
    expect(listSources).toHaveBeenCalledTimes(2);
  });

  it("预览按钮点击弹出视频播放器", async () => {
    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    await screen.findByText(/a.mp4/);
    // V39: 预览按钮文字从 "预览" 改为 "▶ 播放"
    fireEvent.click(screen.getAllByText("▶ 播放")[0]);
    // 预览弹窗应显示视频元素
    const video = document.querySelector("video[src*='/files/proxy/']");
    expect(video).toBeTruthy();
    // 关闭按钮应存在（× 图标 + aria-label="关闭"）
    expect(screen.getByRole("button", { name: /关闭/ })).toBeTruthy();
  });

  it("可按编码格式筛选素材", async () => {
    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    await screen.findByText(/a.mp4/);
    // 选择 h264 过滤器
    fireEvent.change(screen.getByLabelText("格式"), { target: { value: "h264" } });
    expect(screen.getByText(/a.mp4/)).toBeTruthy(); // h264 → 显示
    expect(screen.queryByText(/b.mp4/)).toBeNull();  // 无编码 → 隐藏
  });

  it("显示码率/格式/时长(issue3)", async () => {
    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    // 元信息分两行：行1=分辨率·帧率·格式·时长，行2=帧数·大小·码率
    const row1 = await screen.findByText(/2160×3840/);
    expect(row1.textContent).toMatch(/MP4/);      // 格式
    expect(row1.textContent).toMatch(/0:05/);      // 时长
    expect(row1.textContent).toMatch(/30fps/);     // 帧率
    // 码率在行2
    const row2 = screen.getByText(/2\.1 Mbps/);
    expect(row2).toBeTruthy();
  });

  // ---- 切片35 O-10 添加到时间线两种模式 ----
  it("素材项同时显示「插入到当前之后」和「追加到末尾」两个按钮(O-10)", async () => {
    render(<SourceLibrary projectId={1} onAdd={() => {}} currentClipId={7} />);
    await screen.findByText(/a.mp4/);
    expect(screen.getByRole("button", { name: /insert after current|插入到当前之后/i })).toBeTruthy();
    expect(screen.getByRole("button", { name: /append to end|追加到末尾/i })).toBeTruthy();
  });

  it("点击「插入到当前之后」调用 onAdd(sourceId, 'insert')", async () => {
    const onAdd = vi.fn();
    render(<SourceLibrary projectId={1} onAdd={onAdd} currentClipId={7} />);
    await screen.findByText(/a.mp4/);
    fireEvent.click(screen.getByRole("button", { name: /insert after current|插入到当前之后/i }));
    expect(onAdd).toHaveBeenCalledWith(5, "insert");
  });

  it("点击「追加到末尾」调用 onAdd(sourceId, 'append')", async () => {
    const onAdd = vi.fn();
    render(<SourceLibrary projectId={1} onAdd={onAdd} currentClipId={7} />);
    await screen.findByText(/a.mp4/);
    fireEvent.click(screen.getByRole("button", { name: /append to end|追加到末尾/i }));
    expect(onAdd).toHaveBeenCalledWith(5, "append");
  });

  it("无 currentClipId 时「插入到当前之后」按钮 disabled", async () => {
    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    await screen.findByText(/a.mp4/);
    expect(screen.getByRole("button", { name: /insert after current|插入到当前之后/i })).toBeDisabled();
    // 追加按钮仍可用
    expect(screen.getByRole("button", { name: /append to end|追加到末尾/i })).toBeEnabled();
  });

  it("追加到末尾按钮在无 currentClipId 时仍可调用 onAdd(sourceId, 'append')", async () => {
    const onAdd = vi.fn();
    render(<SourceLibrary projectId={1} onAdd={onAdd} />);
    await screen.findByText(/a.mp4/);
    fireEvent.click(screen.getByRole("button", { name: /append to end|追加到末尾/i }));
    expect(onAdd).toHaveBeenCalledWith(5, "append");
  });

  // ---- 切片35 Task 1.2 加载态 + 离线感知 ----
  it("首次加载时显示「加载中...」而非「暂无素材」", async () => {
    // listSources 永不 resolve，loading 保持 true
    const { listSources } = await import("./api");
    (listSources as unknown as ReturnType<typeof vi.fn>).mockImplementation(() => new Promise(() => {}));
    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    expect(screen.getByText("加载中...")).toBeTruthy();
    expect(screen.queryByText("暂无素材")).toBeNull();
  });

  it("v5.39: 素材列表加载失败时不向用户展示原始路径或堆栈", async () => {
    const { listSources } = await import("./api");
    (listSources as unknown as ReturnType<typeof vi.fn>).mockRejectedValue(
      new Error("disk full at C:\\secret\\data\\editor.db\n    at loadSources (server.go:42)"),
    );

    render(<SourceLibrary projectId={1} onAdd={() => {}} />);

    const errorMessage = await screen.findByText(/素材列表加载失败/);
    expect(errorMessage.textContent).toContain("建议");
    expect(errorMessage.textContent).not.toMatch(/disk full|C:\\secret|editor\.db|server\.go|at loadSources/i);
  });

  it("online=false 时插入/追加按钮 disabled 且 title 提示离线", async () => {
    // 重新设置 listSources mock（前一个测试改成了永不 resolve）
    const { listSources } = await import("./api");
    (listSources as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      { id: 5, status: "ready", proxy_path: "/p/5.mp4", duration_sec: 5, path: "/media/a.mp4", width: 1280, height: 720, fps: 30, bitrate: 2_100_000, codec: "h264" },
    ]);
    render(<SourceLibrary projectId={1} onAdd={() => {}} currentClipId={7} online={false} />);
    await screen.findByText(/a.mp4/);
    const insertBtn = screen.getByRole("button", { name: /insert after current|插入到当前之后/i });
    const appendBtn = screen.getByRole("button", { name: /append to end|追加到末尾/i });
    expect(insertBtn).toBeDisabled();
    expect(appendBtn).toBeDisabled();
    expect(insertBtn.getAttribute("title")).toMatch(/离线/);
    expect(appendBtn.getAttribute("title")).toMatch(/离线/);
  });

  // ---- Task 3 横向卡片增强 ----
  it("上传素材卡片和播放器显示原文件名", async () => {
    const { listSources } = await import("./api");
    vi.mocked(listSources).mockResolvedValue([
      { id: 1, path: "/data/uploads/source-8732.mp4", display_name: "海边日落.mp4", status: "ready", proxy_path: "/proxy/1.mp4", duration_sec: 5 },
    ]);
    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    expect(await screen.findByText("海边日落.mp4")).toBeVisible();
    expect(screen.queryByText("source-8732.mp4")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /播放/ }));
    expect(screen.getAllByText("海边日落.mp4")).toHaveLength(2);
  });

  it("renders horizontal card with thumbnail and metadata", async () => {
    const { listSources } = await import("./api");
    (listSources as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      {
        id: 1,
        name: "beach_sunset.mp4",
        status: "ready",
        proxy_path: "/p/1.mp4",
        duration_sec: 83.5,
        path: "/media/beach_sunset.mp4",
        width: 1920,
        height: 1080,
        fps: 30,
        frame_count: 2490,
        file_size: 12_300_000,
        bitrate: 8_500_000,
        codec: "h264",
      },
    ]);
    const { container } = render(<SourceLibrary projectId={1} onAdd={() => {}} currentClipId={7} online={true} />);
    await screen.findByText(/beach_sunset\.mp4/);
    // 元信息行2：帧数 · 大小 · 码率
    expect(screen.getByText(/2,490/)).toBeInTheDocument();
    expect(screen.getByText(/12\.3 MB/)).toBeInTheDocument();
    expect(screen.getByText(/8\.5 Mbps/)).toBeInTheDocument();
    // 元信息行1：分辨率 · 帧率 · 格式 · 时长
    expect(screen.getByText(/1920×1080/)).toBeInTheDocument();
    expect(screen.getByText(/30fps/)).toBeInTheDocument();
    expect(screen.getByText(/MP4/)).toBeInTheDocument();
    // 时长 1:23 (83s) — 同时显示在缩略图 badge 和元信息行1
    expect(screen.getAllByText(/1:23/).length).toBeGreaterThan(0);
    // 三个按钮（V39: 预览按钮文字改为 "▶ 播放"）
    expect(screen.getByRole("button", { name: /播放/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /插入到当前之后/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /追加到末尾/ })).toBeInTheDocument();
    // 对抗性审核补测 P0：缩略图 objectFit=contain（真实比例显示，目标 #5）
    const thumb = container.querySelector('img[alt="beach_sunset.mp4"]') as HTMLImageElement;
    expect(thumb).toBeTruthy();
    expect(thumb.style.objectFit).toBe("contain");
  });

  it("renders missing source with red icon and no action buttons", async () => {
    const { listSources } = await import("./api");
    (listSources as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      {
        id: 2,
        status: "missing",
        proxy_path: "",
        duration_sec: 0,
        path: "/media/old_intro.mp4",
        width: 1920,
        height: 1080,
      },
    ]);
    render(<SourceLibrary projectId={1} onAdd={() => {}} currentClipId={7} online={true} />);
    await screen.findByText(/old_intro\.mp4/);
    expect(screen.getByText(/文件缺失/)).toBeInTheDocument();
    // missing 不显示操作按钮
    expect(screen.queryByRole("button", { name: /插入到当前之后/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /追加到末尾/ })).not.toBeInTheDocument();
    // V39: 预览按钮文字改为 "▶ 播放"
    expect(screen.queryByRole("button", { name: /播放/ })).not.toBeInTheDocument();
  });

  it("renders empty state when sources is empty", async () => {
    const { listSources } = await import("./api");
    (listSources as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([]);
    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    expect(await screen.findByText(/暂无素材/)).toBeInTheDocument();
  });

  it("renders failed source with warning icon", async () => {
    const { listSources } = await import("./api");
    (listSources as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      {
        id: 3,
        status: "failed",
        proxy_path: "",
        duration_sec: 0,
        path: "/media/corrupt.mp4",
      },
    ]);
    render(<SourceLibrary projectId={1} onAdd={() => {}} currentClipId={7} online={true} />);
    await screen.findByText(/corrupt\.mp4/);
    // failed 状态显示 ⚠ 图标 + failed badge
    expect(screen.getByText(/failed/i)).toBeInTheDocument();
    // failed 不显示操作按钮
    expect(screen.queryByRole("button", { name: /插入到当前之后/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /追加到末尾/ })).not.toBeInTheDocument();
  });

  // ---- K-1: refresh 竞态保护（reqIdRef 模式，与 EditorPage/StoragePanel 一致）----
  // 辅助：按 key 缓存 Promise，确保多次调用 listSources(pid) 返回同一 Promise
  function createCachedPromises() {
    const cache: Record<string, { p: Promise<unknown>; r: (v: unknown) => void }> = {};
    return {
      get(key: string): Promise<unknown> {
        if (!cache[key]) {
          let r!: (v: unknown) => void;
          cache[key] = { p: new Promise((res) => { r = res; }), r };
        }
        return cache[key].p;
      },
      resolve(key: string, val: unknown) {
        cache[key]?.r(val);
      },
    };
  }

  it("K-1: A→B→C 三次快速切换，最终渲染 C 的素材（A/B 旧响应被丢弃）", async () => {
    const { listSources } = await import("./api");
    const SOURCES_A = [{ id: 1, status: "ready", proxy_path: "/p/1.mp4", duration_sec: 5, path: "/media/a.mp4" }];
    const SOURCES_B = [{ id: 2, status: "ready", proxy_path: "/p/2.mp4", duration_sec: 5, path: "/media/b.mp4" }];
    const SOURCES_C = [{ id: 3, status: "ready", proxy_path: "/p/3.mp4", duration_sec: 5, path: "/media/c.mp4" }];

    // 用缓存 Promise 控制每个 pid 的 resolve 时机（与 EditorPage P2-10 测试一致）
    const cp = createCachedPromises();
    (listSources as unknown as ReturnType<typeof vi.fn>).mockReset();
    (listSources as unknown as ReturnType<typeof vi.fn>).mockImplementation((pid: number) => cp.get(`S${pid}`));

    const { rerender } = render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    // A 请求已发出（pending）

    // 快速切换 1→2→3
    act(() => { rerender(<SourceLibrary projectId={2} onAdd={() => {}} />); });
    act(() => { rerender(<SourceLibrary projectId={3} onAdd={() => {}} />); });

    // 先 resolve C，验证 C 数据显示
    await act(async () => {
      cp.resolve("S3", SOURCES_C);
      await new Promise((r) => setTimeout(r, 50));
    });
    await screen.findByText(/c\.mp4/);

    // 再 resolve A（模拟旧请求晚到），不应覆盖 C
    await act(async () => {
      cp.resolve("S1", SOURCES_A);
      await new Promise((r) => setTimeout(r, 50));
    });

    // 最终仍显示 C，不是 A（A 的旧响应被 reqIdRef 竞态保护丢弃）
    expect(screen.getByText(/c\.mp4/)).toBeTruthy();
    expect(screen.queryByText(/a\.mp4/)).toBeNull();

    // 清理：resolve B 避免未处理 promise 影响后续测试
    cp.resolve("S2", SOURCES_B);
  });

  it("K-1: WS 推送触发的 refresh 在 projectId 切换后不覆盖新项目素材", async () => {
    const { listSources, connectProgress } = await import("./api");
    const SOURCE_A = { id: 1, status: "ready", proxy_path: "/p/1.mp4", duration_sec: 5, path: "/media/a.mp4" };
    const SOURCES_A_B = [
      { id: 1, status: "ready", proxy_path: "/p/1.mp4", duration_sec: 5, path: "/media/a.mp4" },
      { id: 2, status: "ready", proxy_path: "/p/2.mp4", duration_sec: 5, path: "/media/b.mp4" },
    ];
    const SOURCE_C = { id: 3, status: "ready", proxy_path: "/p/3.mp4", duration_sec: 5, path: "/media/c.mp4" };

    // 捕获 connectProgress 回调（用于后续手动触发 WS 推送）
    let wsCallback: ((m: unknown) => void) | null = null;
    (connectProgress as unknown as ReturnType<typeof vi.fn>).mockImplementation(
      (_pid: number, cb: (m: unknown) => void) => {
        wsCallback = cb;
        return () => {};
      },
    );

    // 第一次 listSources（mount）立即返回 [SOURCE_A]
    (listSources as unknown as ReturnType<typeof vi.fn>).mockReset();
    (listSources as unknown as ReturnType<typeof vi.fn>).mockResolvedValueOnce([SOURCE_A]);

    const { rerender } = render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    await screen.findByText(/a\.mp4/);

    // 后续 listSources 调用用 controlled promise（模拟网络延迟）
    let resolveWSRefresh!: (v: unknown) => void;
    let resolvePid2!: (v: unknown) => void;
    (listSources as unknown as ReturnType<typeof vi.fn>).mockImplementation((pid: number) => {
      if (pid === 1) {
        // WS 推送触发的 refresh（pid=1）
        return new Promise((res) => { resolveWSRefresh = res; });
      }
      // pid=2 的 refresh（projectId 切换触发）
      return new Promise((res) => { resolvePid2 = res; });
    });

    // 触发 WS 回调（pid=1 的 refresh 开始，listSources(1) pending）
    // P1-5/P2-1 v3.6: 必须传 status=ready 才会触发 refresh，且首次调用立即执行（throttle 首跳不延迟）
    act(() => { wsCallback!({ source_id: 1, phase: "proxy", status: "ready" }); });

    // 立即切换 projectId 到 2（触发新的 refresh，reqId 递增）
    act(() => { rerender(<SourceLibrary projectId={2} onAdd={() => {}} />); });

    // resolve pid=2 的请求（先返回，新项目素材显示）
    await act(async () => {
      resolvePid2([SOURCE_C]);
      await new Promise((r) => setTimeout(r, 50));
    });
    await screen.findByText(/c\.mp4/);

    // 再 resolve WS 推送的旧 pid=1 请求（晚到），不应覆盖 pid=2 的素材
    await act(async () => {
      resolveWSRefresh(SOURCES_A_B);
      await new Promise((r) => setTimeout(r, 50));
    });

    // 最终仍显示 C，不显示 B（WS 推送的旧结果被 reqIdRef 竞态保护丢弃）
    expect(screen.getByText(/c\.mp4/)).toBeTruthy();
    expect(screen.queryByText(/b\.mp4/)).toBeNull();
  });

  // v4.7 P2-FE-1: 卸载后晚到的 listSources 不得 setState
  it("v4.7: 卸载后晚到的 refresh 不更新 state", async () => {
    const { listSources } = await import("./api");
    let resolveList!: (v: unknown) => void;
    const pending = new Promise((r) => { resolveList = r; });
    (listSources as unknown as ReturnType<typeof vi.fn>).mockReset();
    (listSources as unknown as ReturnType<typeof vi.fn>).mockReturnValue(pending);

    const { unmount } = render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    unmount();
    await act(async () => {
      resolveList([{ id: 9, status: "ready", proxy_path: "/p/9.mp4", duration_sec: 1, path: "/media/gone.mp4" }]);
      await new Promise((r) => setTimeout(r, 30));
    });
    // 卸载后不应再出现素材文案（无崩溃即通过；query 在已卸载树返回 null）
    expect(screen.queryByText(/gone\.mp4/)).toBeNull();
  });
});
