import { render, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ExportedList } from "./ExportedList";
import * as api from "./api";

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    listExports: vi.fn(),
    deleteExport: vi.fn(() => Promise.resolve({ ok: true })),
    deleteAllExports: vi.fn(() => Promise.resolve({ ok: true })),
  };
});

const records = [
  { id: 2, project_id: 5, file: "/files/export/2.mp4", params: "{}", created_at: "2026-06-03T10:00:00Z", status: "done" },
  { id: 1, project_id: 5, file: "/files/export/1.mp4", params: "{}", created_at: "2026-06-03T09:00:00Z", status: "done" },
];

describe("ExportedList", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("列出已导出记录", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    render(<ExportedList projectId={5} />);
    await waitFor(() => expect(screen.getByText(/已导出 \(2\)/)).toBeTruthy());
    expect(screen.getByText("#2")).toBeTruthy();
    expect(screen.getByText("#1")).toBeTruthy();
  });

  it("删除单条调用 deleteExport", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText("#2"));
    fireEvent.click(screen.getAllByRole("button", { name: "删除" })[0]);
    await waitFor(() => expect(api.deleteExport).toHaveBeenCalledWith(2));
  });

  it("全部删除需二次确认", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText(/已导出/));
    fireEvent.click(screen.getByRole("button", { name: "全部删除" }));
    expect(confirmSpy).toHaveBeenCalled();
    expect(api.deleteAllExports).not.toHaveBeenCalled(); // 取消则不删

    confirmSpy.mockReturnValue(true);
    fireEvent.click(screen.getByRole("button", { name: "全部删除" }));
    await waitFor(() => expect(api.deleteAllExports).toHaveBeenCalledWith(5));
    confirmSpy.mockRestore();
  });
});
