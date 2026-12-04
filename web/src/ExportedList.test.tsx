import { render, fireEvent, screen, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ExportedList } from "./ExportedList";
import * as api from "./api";

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    listExports: vi.fn(),
    deleteExport: vi.fn(() => Promise.resolve({ results: [] })),
    deleteAllExports: vi.fn(() => Promise.resolve({ results: [] })),
    renameExport: vi.fn(() => Promise.resolve({ ok: true })),
  };
});

const records = [
  { id: 2, project_id: 5, file: "/files/export/2.mp4", params: "{}", created_at: "2026-06-03T10:00:00Z", status: "done" },
  { id: 1, project_id: 5, file: "/files/export/1.mp4", params: "{}", created_at: "2026-06-03T09:00:00Z", status: "done" },
];

const targets = records.map(({ id, file }) => ({ id, file }));
const inventory = (items: api.ExportRecord[], deletions: api.ExportDeletion[] = []) => ({ exports: items, deletions });
const confirm = () => fireEvent.click(screen.getByRole("button", { name: "确认永久删除" }));

describe("ExportedList", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("列出已导出记录", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(inventory(records));
    render(<ExportedList projectId={5} />);
    await waitFor(() => expect(screen.getByText(/已导出 \(2\)/)).toBeTruthy());
    expect(screen.getByText("#2")).toBeTruthy();
    expect(screen.getByText("#1")).toBeTruthy();
  });

  it("说明成片归属已变化，保留记录并隐藏播放器", async () => {
    const changed = { ...records[0], file_issue: "file_changed" as const };
    const result = { export_id: 2, outcome: "protected" as const, reason: "file_changed" };
    vi.mocked(api.listExports).mockResolvedValueOnce(inventory([records[0]])).mockResolvedValue(inventory([changed], [result]));
    vi.mocked(api.deleteExport).mockResolvedValueOnce({ results: [result] });
    const { container } = render(<ExportedList projectId={5} />);
    fireEvent.click(await screen.findByRole("button", { name: "删除成片 #2" }));
    confirm();
    expect(await screen.findByText("#2 成片已移走或更换，原记录和现有文件已保留。")).toBeVisible();
    expect(screen.getByText("成片已移走或更换，原记录和现有文件已保留。")).toBeVisible();
    expect(screen.getByText("#2")).toBeVisible();
    expect(container.querySelector("video")).toBeNull();
  });

  it("旧版成片显示核对提示并保留播放器和删除确认", async () => {
    const unverified = { ...records[0], file_issue: "ownership_unverified" as const };
    vi.mocked(api.listExports).mockResolvedValue(inventory([unverified]));
    const { container } = render(<ExportedList projectId={5} />);
    fireEvent.click(await screen.findByRole("button", { name: "删除成片 #2" }));
    expect(screen.getByText(/请核对画面/)).toBeVisible();
    expect(container.querySelector('video[src="/files/export/2.mp4"]')).toBeVisible();
    expect(screen.getByRole("dialog")).toHaveTextContent("#2");
    expect(api.deleteExport).not.toHaveBeenCalled();
  });

  it("单条首次点击与取消保留记录，确认只提交原目标", async () => {
    vi.mocked(api.listExports).mockResolvedValue(inventory(records));
    render(<ExportedList projectId={5} />);
    const button = await screen.findByRole("button", { name: "删除成片 #2" });
    fireEvent.click(button);
    expect(screen.getByRole("dialog")).toHaveTextContent("不可撤销");
    expect(api.deleteExport).not.toHaveBeenCalled();
    expect(screen.getByText("#2")).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(api.deleteExport).not.toHaveBeenCalled();
    fireEvent.click(button);
    confirm();
    expect(api.deleteExport).toHaveBeenCalledExactlyOnceWith(targets[0]);
  });

  it("批量确认固定目标并逐条显示混合结果，保留刷新时新增的记录", async () => {
    const added = { ...records[0], id: 3 };
    const outcomes: api.ExportDeletion[] = [
      { export_id: 2, outcome: "deleted" },
      { export_id: 1, outcome: "pending" },
    ];
    vi.mocked(api.listExports)
      .mockResolvedValueOnce(inventory(records))
      .mockResolvedValueOnce(inventory([added, ...records]))
      .mockResolvedValue(inventory([added, records[1]], outcomes));
    vi.mocked(api.deleteAllExports).mockResolvedValueOnce({ results: outcomes });
    const { rerender } = render(<ExportedList projectId={5} refreshKey={0} />);
    fireEvent.click(await screen.findByRole("button", { name: "全部删除" }));
    expect(api.deleteAllExports).not.toHaveBeenCalled();
    rerender(<ExportedList projectId={5} refreshKey={1} />);
    await screen.findByText("#3");
    expect(screen.getByRole("dialog")).not.toHaveTextContent("#3");
    confirm();
    expect(api.deleteAllExports).toHaveBeenCalledExactlyOnceWith(5, targets);
    expect(await screen.findByText("#2 文件和记录已永久删除")).toBeVisible();
    expect(screen.getByText("#1 待恢复，记录已保留")).toBeVisible();
    expect(screen.getByRole("button", { name: "删除成片 #1" })).toBeVisible();
    expect(screen.getByRole("button", { name: "删除成片 #3" })).toBeVisible();
    expect(screen.queryByRole("button", { name: "删除成片 #2" })).toBeNull();
  });

  it.each([
    ["protected", "受保护，记录已保留"], ["pending", "待恢复，记录已保留"],
    ["missing", "文件原本不在，记录已保留"], ["failed", "清理失败，记录已保留"],
  ] as const)("清理返回 %s 时保留对应行", async (outcome, message) => {
    const result = { export_id: 2, outcome };
    vi.mocked(api.listExports).mockResolvedValueOnce(inventory(records)).mockResolvedValue(inventory(records, [result]));
    vi.mocked(api.deleteExport).mockResolvedValueOnce({ results: [result] });
    render(<ExportedList projectId={5} />);
    fireEvent.click(await screen.findByRole("button", { name: "删除成片 #2" }));
    confirm();
    expect(await screen.findByText(`#2 ${message}`)).toBeVisible();
    expect(screen.getByRole("button", { name: "删除成片 #2" })).toBeVisible();
  });

  it("存储不支持应用内安全删除时提示在文件管理中手工清理", async () => {
    const result = { export_id: 2, outcome: "protected" as const, reason: "manual_cleanup_storage", relative_path: "export/旧版成片 12:30.mp4" };
    vi.mocked(api.listExports).mockResolvedValueOnce(inventory(records)).mockResolvedValue(inventory(records, [result]));
    vi.mocked(api.deleteExport).mockResolvedValueOnce({ results: [result] });
    render(<ExportedList projectId={5} />);
    fireEvent.click(await screen.findByRole("button", { name: "删除成片 #2" }));
    confirm();
    expect(await screen.findByText(/请在 NAS 文件管理中核对后手工清理/)).toBeVisible();
    expect(screen.getByText(/export\/旧版成片 12:30\.mp4/)).toBeVisible();
    expect(screen.getByRole("button", { name: "删除成片 #2" })).toBeVisible();
  });

  it("刷新后只显示服务端当前仍有效的手工清理提示", async () => {
    const result = { export_id: 2, outcome: "protected" as const, reason: "manual_cleanup_storage", relative_path: "export/old.mp4" };
    vi.mocked(api.listExports)
      .mockResolvedValueOnce(inventory(records))
      .mockResolvedValueOnce(inventory(records, [result]))
      .mockResolvedValue(inventory([{ ...records[0], file_issue: "file_changed" }, records[1]]));
    vi.mocked(api.deleteExport).mockResolvedValueOnce({ results: [result] });
    const { rerender } = render(<ExportedList projectId={5} />);
    fireEvent.click(await screen.findByRole("button", { name: "删除成片 #2" }));
    confirm();
    expect(await screen.findByText(/export\/old\.mp4/)).toBeVisible();
    rerender(<ExportedList projectId={5} refreshKey={1} />);
    expect(await screen.findByText("成片已移走或更换，原记录和现有文件已保留。")).toBeVisible();
    expect(screen.queryByText(/export\/old\.mp4/)).toBeNull();
  });

  it("删除确认返回其他项目正在使用时，断网也撤下手工删除路径", async () => {
    const old = { export_id: 2, outcome: "protected" as const, reason: "manual_cleanup_storage", relative_path: "export/shared.mp4" };
    const protectedResult = { export_id: 2, outcome: "protected" as const, reason: "shared_reference" };
    vi.mocked(api.listExports).mockResolvedValueOnce(inventory(records, [old])).mockRejectedValue(new Error("offline"));
    vi.mocked(api.deleteExport).mockResolvedValueOnce({ results: [protectedResult] });
    render(<ExportedList projectId={5} />);
    expect(await screen.findByText(/export\/shared\.mp4/)).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "删除成片 #2" }));
    confirm();
    expect(await screen.findByText("列表暂时无法核对，请刷新后查看最新清理结果。")).toBeVisible();
    expect(screen.queryByText(/export\/shared\.mp4/)).toBeNull();
    expect(screen.getByText(/仍有项目使用此文件/)).toBeVisible();
  });

  it("删除响应丢失后重新读取持久化结果，刷新仍可核对", async () => {
    const completed = inventory([records[1]], [{ export_id: 2, outcome: "deleted" }]);
    vi.mocked(api.listExports).mockResolvedValueOnce(inventory(records)).mockResolvedValue(completed);
    vi.mocked(api.deleteExport).mockRejectedValueOnce(new Error("response lost"));
    const { unmount } = render(<ExportedList projectId={5} />);
    fireEvent.click(await screen.findByRole("button", { name: "删除成片 #2" }));
    confirm();
    expect(await screen.findByText("删除响应未收到，已重新读取列表和清理结果。")).toBeVisible();
    expect(screen.getByText("#2 文件和记录已永久删除")).toBeVisible();
    expect(screen.queryByRole("button", { name: "删除成片 #2" })).toBeNull();
    unmount();
    render(<ExportedList projectId={5} />);
    expect(await screen.findByText("#2 文件和记录已永久删除")).toBeVisible();
    expect(screen.getByRole("button", { name: "删除成片 #1" })).toBeVisible();
  });

  it.each(["single", "batch"] as const)("清空列表后保留 %s 的逐条回执，刷新及重开可读回", async (mode) => {
    const rows = mode === "single" ? records.slice(0, 1) : records;
    const results = rows.map(({ id }) => ({ export_id: id, outcome: "deleted" as const }));
    const completed = inventory([], results);
    let finishRefresh!: (value: api.ExportInventory) => void;
    const afterConfirm = new Promise<api.ExportInventory>(resolve => { finishRefresh = resolve; });
    vi.mocked(api.listExports).mockResolvedValueOnce(inventory(rows)).mockReturnValueOnce(afterConfirm).mockResolvedValue(completed);
    const deletion = mode === "single" ? vi.mocked(api.deleteExport) : vi.mocked(api.deleteAllExports);
    deletion.mockResolvedValueOnce({ results });
    const control = mode === "single" ? "删除成片 #2" : "全部删除";
    const { rerender, unmount } = render(<ExportedList projectId={5} refreshKey={1} />);
    fireEvent.click(await screen.findByRole("button", { name: control }));
    confirm();
    await screen.findByText("已导出 (0)");
    expect(deletion.mock.calls).toEqual(mode === "single" ? [[targets[0]]] : [[5, targets]]);
    const check = () => {
      expect(screen.getByText("已导出 (0)")).toBeVisible();
      const list = screen.getByRole("list", { name: "逐条清理结果" });
      for (const { export_id } of results) expect(list).toHaveTextContent(`#${export_id} 文件和记录已永久删除`);
      expect(screen.getAllByRole("listitem")).toHaveLength(results.length);
      expect(screen.queryByRole("button", { name: "全部删除" })).toBeNull();
    };
    check();
    await act(async () => finishRefresh(completed));
    rerender(<ExportedList projectId={5} refreshKey={2} />);
    await waitFor(() => expect(api.listExports).toHaveBeenCalledTimes(3));
    check();
    unmount();
    render(<ExportedList projectId={5} />);
    await screen.findByText("已导出 (0)");
    check();
  });

  // ---- 切片35 F-04 回退编辑按钮 ----
  it("回退编辑按钮点击调用 onBackToEdit(projectId)", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(inventory(records));
    const onBackToEdit = vi.fn();
    render(<ExportedList projectId={5} onBackToEdit={onBackToEdit} />);
    await waitFor(() => screen.getByText("#2"));
    const btns = screen.getAllByRole("button", { name: /back to edit|回退编辑/i });
    expect(btns.length).toBeGreaterThan(0);
    fireEvent.click(btns[0]);
    expect(onBackToEdit).toHaveBeenCalledWith(5);
  });

  it("未传 onBackToEdit 时不渲染回退编辑按钮", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(inventory(records));
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText("#2"));
    expect(screen.queryByRole("button", { name: /back to edit|回退编辑/i })).toBeNull();
  });

  // ---- 对抗性审查 B2：projectId 同挂载切换时复位 confirmAll，避免误删新项目全部导出 ----
  it("切换 projectId 时复位 confirmAll（对抗 B2）", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(inventory(records));
    const { rerender } = render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText(/已导出/));
    // 第一次点击进入确认态
    fireEvent.click(screen.getByRole("button", { name: "全部删除" }));
    expect(screen.getByRole("button", { name: "确认永久删除" })).toBeTruthy();
    // 同挂载切换到新项目
    rerender(<ExportedList projectId={6} />);
    // 确认态必须复位，且不得误删新项目
    expect(screen.queryByRole("button", { name: "确认永久删除" })).toBeNull();
    expect(await screen.findByRole("button", { name: "全部删除" })).toBeTruthy();
    expect(api.deleteAllExports).not.toHaveBeenCalled();
  });

  it.each(["single", "batch"] as const)("切换项目后忽略旧项目的 %s 删除响应", async (mode) => {
    let complete!: (result: api.ExportDeletionResponse) => void;
    const deletion = new Promise<api.ExportDeletionResponse>((resolve) => { complete = resolve; });
    const list = vi.mocked(api.listExports);
    list.mockImplementation(async (id) => id === 5 ? inventory([records[0]]) : inventory([{ ...records[0], id: 9, project_id: 6 }]));
    vi.mocked(mode === "single" ? api.deleteExport : api.deleteAllExports).mockReturnValueOnce(deletion);
    const { rerender } = render(<ExportedList projectId={5} />);
    await screen.findByText("#2");
    if (mode === "single") {
      fireEvent.click(screen.getByRole("button", { name: "删除成片 #2" }));
      confirm();
    } else {
      fireEvent.click(screen.getByRole("button", { name: "全部删除" }));
      fireEvent.click(screen.getByRole("button", { name: "确认永久删除" }));
    }

    rerender(<ExportedList projectId={6} />);
    await screen.findByText("#9");
    await act(async () => complete({ results: [{ export_id: 2, outcome: "protected" }] }));
    expect(list.mock.calls).toEqual([[5], [6]]);
    expect(screen.getByText("#9")).toBeInTheDocument();
    expect(screen.queryByText("#2")).toBeNull();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("切换项目后忽略旧项目删除触发的延迟刷新", async () => {
    let complete!: (list: api.ExportInventory) => void;
    const refresh = new Promise<api.ExportInventory>((resolve) => { complete = resolve; });
    const list = vi.mocked(api.listExports);
    list.mockResolvedValueOnce(inventory(records)).mockReturnValueOnce(refresh)
      .mockResolvedValue(inventory([{ ...records[0], id: 9, project_id: 6 }]));
    vi.mocked(api.deleteExport).mockResolvedValueOnce({ results: [{ export_id: 2, outcome: "protected" }] });
    const { rerender } = render(<ExportedList projectId={5} />);
    await screen.findByText("#2");
    fireEvent.click(screen.getByRole("button", { name: "删除成片 #2" }));
    confirm();
    expect(await screen.findByText("#2 受保护，记录已保留")).toBeVisible();
    expect(list.mock.calls).toEqual([[5], [5]]);

    rerender(<ExportedList projectId={6} />);
    await screen.findByText("#9");
    await act(async () => complete(inventory([records[1]])));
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
      if (pid === 2) return Promise.resolve(inventory([{ id: 20, project_id: 2, file: "/files/export/20.mp4", params: "{}", created_at: "2026-07-11T00:00:00Z", status: "done" }]));
      return pendingC;
    });
    const { rerender } = render(<ExportedList projectId={1} />);
    act(() => { rerender(<ExportedList projectId={2} />); });
    act(() => { rerender(<ExportedList projectId={3} />); });
    await act(async () => {
      resolveC(inventory([{ id: 30, project_id: 3, file: "/files/export/30.mp4", params: "{}", created_at: "2026-07-11T00:00:00Z", status: "done" }]));
      await new Promise((r) => setTimeout(r, 30));
    });
    await waitFor(() => expect(screen.getByText("#30")).toBeTruthy());
    await act(async () => {
      resolveA(inventory(records));
      await new Promise((r) => setTimeout(r, 30));
    });
    expect(screen.getByText("#30")).toBeTruthy();
    expect(screen.queryByText("#2")).toBeNull();
  });

  // ---- v5.16 P0-3: 历史列表展示五字段 ----
  it("v5.16: 展示 status/error_code/finished_at/progress", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(inventory([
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
    ]));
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
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(inventory([
      {
        id: 2, project_id: 5, file: "/files/export/2.mp4", params: "{}",
        created_at: "2026-07-20T09:00:00Z", status: "done", progress: 1, finished_at: "2026-07-20T09:01:00Z",
      },
    ]));
    render(<ExportedList projectId={5} />);
    await waitFor(() => expect(screen.getByTestId("export-status-2").textContent).toBe("完成"));
    expect(screen.queryByTestId("export-progress-2")).toBeNull();
  });

  it("重命名失败时显示统一格式错误提示", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(inventory(records));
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

  it("显示成片的新名称，用导出 ID 播放旧版已改名的文件", async () => {
    const legacy = { ...records[0], file: "/files/export/旧影片.mp4", display_name: "海边日落.mp4" };
    vi.mocked(api.listExports).mockResolvedValue(inventory([legacy]));
    const { container } = render(<ExportedList projectId={5} />);
    expect(await screen.findByText("海边日落.mp4")).toBeVisible();
    expect(container.querySelector("video")).toHaveAttribute("src", "/files/export/2.mp4");
    fireEvent.click(screen.getByRole("button", { name: "重命名" }));
    expect(screen.getByRole("textbox")).toHaveValue("海边日落");
  });

  // v5.30 P2-V30-TC-1：bitrate/vcodec 空字符串时回退显示"自动"
  it("P2-V30-TC-1: bitrate 空字符串时回退显示\"自动\"", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(inventory([
      {
        id: 11, project_id: 5, file: "/files/export/11.mp4",
        params: JSON.stringify({ out_w: 1920, out_h: 1080, fps: 30, bitrate: "", vcodec: "libx264" }),
        created_at: "2026-07-23T10:00:00Z", status: "done",
      },
    ]));
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText("#11"));
    expect(screen.getByText(/1920×1080 · 30fps · 自动 · libx264/)).toBeInTheDocument();
  });

  it("P2-V30-TC-1: vcodec 空字符串时回退显示\"自动\"", async () => {
    (api.listExports as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(inventory([
      {
        id: 12, project_id: 5, file: "/files/export/12.mp4",
        params: JSON.stringify({ out_w: 1280, out_h: 720, fps: 24, bitrate: "2M", vcodec: "" }),
        created_at: "2026-07-23T11:00:00Z", status: "done",
      },
    ]));
    render(<ExportedList projectId={5} />);
    await waitFor(() => screen.getByText("#12"));
    expect(screen.getByText(/1280×720 · 24fps · 2M · 自动/)).toBeInTheDocument();
  });
});
