import { render, screen, waitFor } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { SourceLibrary } from "./SourceLibrary";

vi.mock("./api", () => ({
  listSources: vi.fn().mockResolvedValue([
    { id: 5, status: "ready", proxy_path: "/p/5.mp4", duration_sec: 5, path: "/media/a.mp4" },
    { id: 6, status: "pending", proxy_path: "", duration_sec: 0, path: "/media/b.mp4" },
  ]),
  connectProgress: vi.fn().mockReturnValue(() => {}),
}));

describe("SourceLibrary", () => {
  it("shows status and add button only for ready", async () => {
    const onAdd = vi.fn();
    render(<SourceLibrary projectId={1} onAdd={onAdd} />);
    await waitFor(() => screen.getByText(/a.mp4/));
    // ready 源有按钮
    expect(screen.getByText("添加到时间线")).toBeEnabled();
    // pending 源没有按钮或禁用
    expect(screen.getByText(/pending/)).toBeTruthy();
  });
});
