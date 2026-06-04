import { render, screen, waitFor, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { SourceLibrary } from "./SourceLibrary";

vi.mock("./api", () => ({
  listSources: vi.fn().mockResolvedValue([
    { id: 5, status: "ready", proxy_path: "/p/5.mp4", duration_sec: 5, path: "/media/a.mp4", width: 1280, height: 720, fps: 30, bitrate: 2_100_000, codec: "h264" },
    { id: 6, status: "pending", proxy_path: "", duration_sec: 0, path: "/media/b.mp4", codec: "" },
  ]),
  connectProgress: vi.fn().mockReturnValue(() => {}),
}));

describe("SourceLibrary", () => {
  it("shows status and add button only for ready", async () => {
    const onAdd = vi.fn();
    render(<SourceLibrary projectId={1} onAdd={onAdd} />);
    await waitFor(() => screen.getByText(/a.mp4/));
    expect(screen.getByText("添加到时间线")).toBeEnabled();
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
    const meta = await screen.findByText(/1280×720/);
    expect(meta.textContent).toMatch(/MP4/);     // 格式
    expect(meta.textContent).toMatch(/0:05/);    // 时长
    expect(meta.textContent).toMatch(/2\.1 Mbps/); // 码率
  });
});
