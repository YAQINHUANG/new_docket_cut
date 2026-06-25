import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { SourceBrowser } from "./SourceBrowser";

vi.mock("./api", () => ({
  browse: vi.fn().mockResolvedValue([
    { name: "videos", path: "/media/videos", is_dir: true },
    { name: "clip.mp4", path: "/media/clip.mp4", is_dir: false, size: 5_000_000 },
  ]),
  probeFile: vi.fn().mockResolvedValue({ codec: "h264", width: 1920, height: 1080, fps: 30, duration_sec: 10, bitrate: 2_000_000, has_audio: true }),
  uploadSource: vi.fn(),
}));

describe("SourceBrowser", () => {
  it("renders entries and calls onImport", async () => {
    const onImport = vi.fn();
    render(<SourceBrowser basePath="/media" onImport={onImport} projectId={1} />);
    // 应显示目录和文件
    await waitFor(() => screen.getByText("videos"));
    screen.getByText("clip.mp4");
    // 勾选视频
    const checkbox = screen.getByRole("checkbox");
    fireEvent.click(checkbox);
    // 点导入
    fireEvent.click(screen.getByText("导入选中 (1)"));
    expect(onImport).toHaveBeenCalledWith(["/media/clip.mp4"]);
  });
});
