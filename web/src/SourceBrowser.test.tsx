import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { SourceBrowser } from "./SourceBrowser";

vi.mock("./api", () => ({
  browse: vi.fn().mockResolvedValue([
    { name: "videos", path: "/media/videos", is_dir: true },
    { name: "clip.mp4", path: "/media/clip.mp4", is_dir: false },
  ]),
}));

describe("SourceBrowser", () => {
  it("renders entries and calls onImport", async () => {
    const onImport = vi.fn();
    render(<SourceBrowser basePath="/media" onImport={onImport} />);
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
