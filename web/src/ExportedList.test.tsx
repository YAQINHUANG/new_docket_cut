import { render, fireEvent, screen, waitFor, act } from "@testing-library/react";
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
    renameExport: vi.fn(() => Promise.resolve({ ok: true })),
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
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText(/已导出/));
    // 第一次点击：进入确认态，按钮文案变"再次点击确认"，不执行删除
    fireEvent.click(screen.getByRole("button", { name: "全部删除" }));
    expect(screen.getByRole("button", { name: "再次点击确认" })).toBeTruthy();
    expect(api.deleteAllExports).not.toHaveBeenCalled();

    // 第二次点击：执行删除
    fireEvent.click(screen.getByRole("button", { name: "再次点击确认" }));
    await waitFor(() => expect(api.deleteAllExports).toHaveBeenCalledWith(5));
  });

  it.each([
    { result: { ok: true, cleanup_status: "completed", cleanup_removed: 1 }, message: "导出记录已删除，已清理 1 个文件" },
    { result: { ok: true, cleanup_status: "completed", cleanup_removed: 0 }, message: "导出记录已删除" },
    { result: { ok: true, cleanup_status: "protected" }, message: "导出记录已删除，受保护文件已保留" },
    { result: { ok: true, cleanup_status: "pending" }, message: "导出记录已删除，仍有文件待恢复" },
  ] satisfies { result: api.CleanupDeleteResult; message: string }[])(
    "删除最后一条后保留后端结果 $message",
    async ({ result, message }) => {
      vi.mocked(api.listExports).mockResolvedValueOnce([records[0]]).mockResolvedValue([]);
      vi.mocked(api.deleteExport).mockResolvedValueOnce(result);
      render(<ExportedList projectId={5} />);
      await screen.findByText("#2");
      fireEvent.click(screen.getByRole("button", { name: "删除" }));
      expect(await screen.findByRole("status")).toHaveTextContent(message);
      expect(screen.getByRole("status").textContent).toBe(message);
      expect(screen.queryByText("#2")).toBeNull();
      expect(screen.queryByRole("button", { name: "全部删除" })).toBeNull();
    },
  );

  it("批量删除清空列表后显示已清理、受保护和待恢复", async () => {
    vi.mocked(api.listExports).mockResolvedValueOnce(records).mockResolvedValue([]);
    vi.mocked(api.deleteAllExports).mockResolvedValueOnce({
      ok: true, cleanup_status: "pending", cleanup_removed: 1, cleanup_protected: true, cleanup_pending: true,
    });
    render(<ExportedList projectId={5} />);
    fireEvent.click(await screen.findByRole("button", { name: "全部删除" }));
    fireEvent.click(screen.getByRole("button", { name: "再次点击确认" }));
    expect(await screen.findByRole("status")).toHaveTextContent(
      "导出记录已删除，已清理 1 个文件，受保护文件已保留，仍有文件待恢复",
    );
    expect(screen.queryByText("#2")).toBeNull();
    expect(screen.queryByText("#1")).toBeNull();
  });

  // ---- 切片35 Task 1.2 二次确认 3 秒自动复位 ----
  it("全部删除确认态 3 秒后自动复位", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    render(<ExportedList projectId={5} />);
    await screen.findByText(/已导出/);
    // 仅 fake setTimeout/clearTimeout，不影响 Promise 微任务
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      // 第一次点击进入确认态
      fireEvent.click(screen.getByRole("button", { name: "全部删除" }));
      expect(screen.getByRole("button", { name: "再次点击确认" })).toBeTruthy();
      // 推进 3 秒，用 act 包裹触发 React setState
      act(() => { vi.advanceTimersByTime(3000); });
      // 自动复位
      expect(screen.getByRole("button", { name: "全部删除" })).toBeTruthy();
      expect(api.deleteAllExports).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  // ---- 切片35 F-04 回退编辑按钮 ----
  it("回退编辑按钮点击调用 onBackToEdit(projectId)", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    const onBackToEdit = vi.fn();
    render(<ExportedList projectId={5} onBackToEdit={onBackToEdit} />);
    await waitFor(() => screen.getByText("#2"));
    const btns = screen.getAllByRole("button", { name: /back to edit|回退编辑/i });
    expect(btns.length).toBeGreaterThan(0);
    fireEvent.click(btns[0]);
    expect(onBackToEdit).toHaveBeenCalledWith(5);
  });

  it("未传 onBackToEdit 时不渲染回退编辑按钮", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText("#2"));
    expect(screen.queryByRole("button", { name: /back to edit|回退编辑/i })).toBeNull();
  });

  // ---- 对抗性审查 B2：projectId 同挂载切换时复位 confirmAll，避免误删新项目全部导出 ----
  it("切换 projectId 时复位 confirmAll（对抗 B2）", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    const { rerender } = render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText(/已导出/));
    // 第一次点击进入确认态
    fireEvent.click(screen.getByRole("button", { name: "全部删除" }));
    expect(screen.getByRole("button", { name: "再次点击确认" })).toBeTruthy();
    // 同挂载切换到新项目
    rerender(<ExportedList projectId={6} />);
    // 确认态必须复位，且不得误删新项目
    expect(screen.queryByRole("button", { name: "再次点击确认" })).toBeNull();
    expect(await screen.findByRole("button", { name: "全部删除" })).toBeTruthy();
    expect(api.deleteAllExports).not.toHaveBeenCalled();
  });

  it.each(["single", "batch"] as const)("切换项目后忽略旧项目的 %s 删除响应", async (mode) => {
    let complete!: (result: api.CleanupDeleteResult) => void;
    const deletion = new Promise<api.CleanupDeleteResult>((resolve) => { complete = resolve; });
    const list = vi.mocked(api.listExports);
    list.mockImplementation(async (id) => id === 5 ? [records[0]] : [{ ...records[0], id: 9, project_id: 6 }]);
    vi.mocked(mode === "single" ? api.deleteExport : api.deleteAllExports).mockReturnValueOnce(deletion);
    const { rerender } = render(<ExportedList projectId={5} />);
    await screen.findByText("#2");
    if (mode === "single") {
      fireEvent.click(screen.getByRole("button", { name: "删除" }));
    } else {
      fireEvent.click(screen.getByRole("button", { name: "全部删除" }));
      fireEvent.click(screen.getByRole("button", { name: "再次点击确认" }));
    }

    rerender(<ExportedList projectId={6} />);
    await screen.findByText("#9");
    await act(async () => complete({ ok: true, cleanup_status: "protected" }));
    expect(list.mock.calls).toEqual([[5], [6]]);
    expect(screen.getByText("#9")).toBeInTheDocument();
    expect(screen.queryByText("#2")).toBeNull();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("切换项目后忽略旧项目删除触发的延迟刷新", async () => {
    let complete!: (list: api.ExportRecord[]) => void;
    const refresh = new Promise<api.ExportRecord[]>((resolve) => { complete = resolve; });
    const list = vi.mocked(api.listExports);
    list.mockResolvedValueOnce(records).mockReturnValueOnce(refresh)
      .mockResolvedValue([{ ...records[0], id: 9, project_id: 6 }]);
    vi.mocked(api.deleteExport).mockResolvedValueOnce({ ok: true, cleanup_status: "protected" });
    const { rerender } = render(<ExportedList projectId={5} />);
    await screen.findByText("#2");
    fireEvent.click(screen.getAllByRole("button", { name: "删除" })[0]);
    expect(await screen.findByRole("status")).toHaveTextContent("受保护文件已保留");
    expect(list.mock.calls).toEqual([[5], [5]]);

    rerender(<ExportedList projectId={6} />);
    await screen.findByText("#9");
    await act(async () => complete([records[1]]));
    expect(screen.getByText("#9")).toBeInTheDocument();
    expect(screen.queryByText("#1")).toBeNull();
    expect(screen.queryByRole("status")).toBeNull();
  });

  // v4.9 P2-FE-1: A→B→C 竞态，旧 listExports 不覆盖新项目
  it("v4.9: 快速切换 projectId 时旧 listExports 不覆盖新列表", async () => {
    let resolveA!: (v: unknown) => void;
    let resolveC!: (v: unknown) => void;
    const pendingA = new Promise((r) => { resolveA = r; });
    const pendingC = new Promise((r) => { resolveC = r; });
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockImplementation((pid: number) => {
      if (pid === 1) return pendingA;
      if (pid === 2) return Promise.resolve([{ id: 20, project_id: 2, file: "/files/export/20.mp4", params: "{}", created_at: "2026-07-11T00:00:00Z", status: "done" }]);
      return pendingC;
    });
    const { rerender } = render(<ExportedList projectId={1} />);
    act(() => { rerender(<ExportedList projectId={2} />); });
    act(() => { rerender(<ExportedList projectId={3} />); });
    await act(async () => {
      resolveC([{ id: 30, project_id: 3, file: "/files/export/30.mp4", params: "{}", created_at: "2026-07-11T00:00:00Z", status: "done" }]);
      await new Promise((r) => setTimeout(r, 30));
    });
    await waitFor(() => expect(screen.getByText("#30")).toBeTruthy());
    await act(async () => {
      resolveA(records);
      await new Promise((r) => setTimeout(r, 30));
    });
    expect(screen.getByText("#30")).toBeTruthy();
    expect(screen.queryByText("#2")).toBeNull();
  });

  // ---- v5.16 P0-3: 历史列表展示五字段 ----
  it("v5.16: 展示 status/error_code/finished_at/progress", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      {
        id: 9,
        project_id: 5,
        file: "",
        params: "{}",
        created_at: "2026-07-20T10:00:00Z",
        status: "failed",
        error_code: "oom",
        last_error: "signal: killed out of memory",
        finished_at: "2026-07-20T10:05:00Z",
        progress: 0.33,
        retry_count: 1,
      },
    ]);
    render(<ExportedList projectId={5} />);
    await waitFor(() => expect(screen.getByText("#9")).toBeTruthy());
    expect(screen.getByTestId("export-status-9").textContent).toBe("失败");
    expect(screen.getByTestId("export-errcode-9").textContent).toMatch(/内存不足/);
    expect(screen.getByTestId("export-progress-9").textContent).toBe("33%");
    expect(screen.getByTestId("export-time-9").textContent).toMatch(/2026-07-20/);
    // 详情展开 last_error
    fireEvent.click(screen.getByRole("button", { name: "详情" }));
    await waitFor(() => expect(screen.getByText(/out of memory/)).toBeTruthy());
  });

  it("v5.16: done 记录显示完成且无进度百分比", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      {
        id: 2, project_id: 5, file: "/files/export/2.mp4", params: "{}",
        created_at: "2026-07-20T09:00:00Z", status: "done", progress: 1, finished_at: "2026-07-20T09:01:00Z",
      },
    ]);
    render(<ExportedList projectId={5} />);
    await waitFor(() => expect(screen.getByTestId("export-status-2").textContent).toBe("完成"));
    expect(screen.queryByTestId("export-progress-2")).toBeNull();
  });

  // v5.31 错误提示优化：统一格式 [错误类型]：[描述 + 建议]
  it("删除单条失败时显示统一格式错误提示", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    (api.deleteExport as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("fail"));
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText("#2"));
    fireEvent.click(screen.getAllByRole("button", { name: "删除" })[0]);
    const errEl = await screen.findByText(/删除失败：/);
    expect(errEl).toBeInTheDocument();
    expect(errEl.textContent).toContain("建议：");
  });

  it("全部删除失败时显示统一格式错误提示", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    (api.deleteAllExports as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("fail"));
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText(/已导出/));
    // 第一次点击进入确认态
    fireEvent.click(screen.getByRole("button", { name: "全部删除" }));
    // 第二次点击执行删除（失败）
    fireEvent.click(screen.getByRole("button", { name: "再次点击确认" }));
    const errEl = await screen.findByText(/删除失败：/);
    expect(errEl).toBeInTheDocument();
    expect(errEl.textContent).toContain("建议：");
  });

  it("重命名失败时显示统一格式错误提示", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(records);
    (api.renameExport as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("fail"));
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText("#2"));
    // 点击"重命名"进入编辑态
    fireEvent.click(screen.getAllByRole("button", { name: "重命名" })[0]);
    // 点击"确定"触发 handleRename
    fireEvent.click(screen.getByRole("button", { name: "确定" }));
    const errEl = await screen.findByText(/重命名失败：/);
    expect(errEl).toBeInTheDocument();
    expect(errEl.textContent).toContain("建议：");
  });

  // v5.30 P2-V30-TC-1：bitrate/vcodec 空字符串时回退显示"自动"
  it("P2-V30-TC-1: bitrate 空字符串时回退显示\"自动\"", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      {
        id: 11, project_id: 5, file: "/files/export/11.mp4",
        params: JSON.stringify({ out_w: 1920, out_h: 1080, fps: 30, bitrate: "", vcodec: "libx264" }),
        created_at: "2026-07-23T10:00:00Z", status: "done",
      },
    ]);
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText("#11"));
    expect(screen.getByText(/1920×1080 · 30fps · 自动 · libx264/)).toBeInTheDocument();
  });

  it("P2-V30-TC-1: vcodec 空字符串时回退显示\"自动\"", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      {
        id: 12, project_id: 5, file: "/files/export/12.mp4",
        params: JSON.stringify({ out_w: 1280, out_h: 720, fps: 24, bitrate: "2M", vcodec: "" }),
        created_at: "2026-07-23T11:00:00Z", status: "done",
      },
    ]);
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText("#12"));
    expect(screen.getByText(/1280×720 · 24fps · 2M · 自动/)).toBeInTheDocument();
  });
});
