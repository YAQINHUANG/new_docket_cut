import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, vi } from "vitest";
import { EditorPage } from "./EditorPage";

vi.mock("./api", () => ({
  listSources: vi.fn().mockResolvedValue([{ id: 5, status: "ready", proxy_path: "/data/p/5.mp4", duration_sec: 5, path: "/media/a.mp4" }]),
  listClips: vi.fn().mockResolvedValueOnce([]).mockResolvedValue([{ id: 9, source_id: 5, sort_order: 0, in_frame: 0, out_frame: 150 }]),
  importSource: vi.fn().mockResolvedValue({ id: 5, status: "pending" }),
  appendClip: vi.fn().mockResolvedValue({ id: 9, source_id: 5, sort_order: 0, in_frame: 0, out_frame: 150 }),
  startExport: vi.fn().mockResolvedValue({}),
  exportStatus: vi.fn().mockResolvedValue({ status: "done", file: "/files/export/1.mp4" }),
  connectProgress: vi.fn().mockReturnValue(() => {}),
  browse: vi.fn().mockResolvedValue([]),
}));

describe("EditorPage", () => {
  it("adds a ready source to the timeline", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => screen.getByText(/a.mp4/));
    fireEvent.click(screen.getByText("添加到时间线"));
    await waitFor(() => screen.getByText(/片段 #9/));
  });
});
