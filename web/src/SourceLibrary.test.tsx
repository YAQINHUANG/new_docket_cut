import { render, screen, waitFor, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { SourceLibrary } from "./SourceLibrary";

vi.mock("./api", () => ({
  listSources: vi.fn().mockResolvedValue([
    { id: 5, status: "ready", proxy_path: "/p/5.mp4", duration_sec: 5, path: "/media/a.mp4", width: 3840, height: 2160, rotation: 270, fps: 30, bitrate: 2_100_000, codec: "h264" },
    { id: 6, status: "pending", proxy_path: "", duration_sec: 0, path: "/media/b.mp4", codec: "" },
  ]),
  connectProgress: vi.fn().mockReturnValue(() => {}),
}));

describe("SourceLibrary", () => {
  it("shows status and add button only for ready", async () => {
    const onAdd = vi.fn();
    render(<SourceLibrary projectId={1} onAdd={onAdd} />);
    await waitFor(() => screen.getByText(/a.mp4/));
    // O-10 改造后：ready 素材显示「追加到末尾」按钮且 enabled
    expect(screen.getByRole("button", { name: /append to end|追加到末尾/i })).toBeEnabled();
    expect(screen.getByText(/pending/)).toBeTruthy();
  });

  it("预览按钮点击弹出视频播放器", async () => {
    render(<SourceLibrary projectId={1} onAdd={() => {}} />);
    await screen.findByText(/a.mp4/);
    fireEvent.click(screen.getAllByText("预览")[0]);
    // 预览弹窗应显示视频元素
    const video = document.querySelector("video[src*='/files/proxy/']");
    expect(video).toBeTruthy();
    // 关闭按钮应存在
    expect(screen.getByText("关闭")).toBeTruthy();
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
    // 元信息合并为一行：分辨率 · fps · 格式 · 时长 · 码率
    const meta = await screen.findByText(/2160×3840/);
    expect(meta.textContent).toMatch(/MP4/);     // 格式
    expect(meta.textContent).toMatch(/0:05/);    // 时长
    expect(meta.textContent).toMatch(/2\.1 Mbps/); // 码率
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
});
