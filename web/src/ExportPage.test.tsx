import { render, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ExportPage } from "./ExportPage";
import * as api from "./api";

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    startExportV2: vi.fn(() => Promise.resolve({ status: "running", export_id: 1 })),
    exportStatus: vi.fn(() => Promise.resolve({ status: "running" })),
    listExports: vi.fn(() => Promise.resolve([])),
    // ActionSummaryPanel 依赖 getActionSummary，需 mock 以避免 jsdom 无 fetch
    getActionSummary: vi.fn(() => Promise.resolve({
      total: 2,
      by_type: { split: 1, delete: 1 },
      top_actions: [
        { id: 1, project_id: 5, action_type: "split", clip_id: 3, params_json: "{}", created_at: "2026-06-25T10:00:00Z" },
      ],
    })),
  };
});

describe("ExportPage", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("renders parameter controls", () => {
    render(<ExportPage projectId={5} canExport={true} />);
    expect(screen.getByLabelText("分辨率")).toBeTruthy();
    expect(screen.getByLabelText("帧率")).toBeTruthy();
    expect(screen.getByLabelText("编码")).toBeTruthy();
  });

  it("启动导出时按所选参数调用 startExportV2", async () => {
    render(<ExportPage projectId={5} canExport={true} />);
    fireEvent.change(screen.getByLabelText("分辨率"), { target: { value: "4k" } });
    fireEvent.change(screen.getByLabelText("帧率"), { target: { value: "60" } });
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    await waitFor(() => expect(api.startExportV2).toHaveBeenCalled());
    const call = (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mock.calls[0];
    expect(call[0]).toBe(5);
    expect(call[1]).toMatchObject({ resolution: "4k", fps: 60, vcodec: "" });
  });

  it("分辨率档位按输出比例显示具体宽高(bug7)", () => {
    render(<ExportPage projectId={5} canExport={true} aspect="9:16" />);
    expect(screen.getByRole("option", { name: "1080p (1080×1920)" })).toBeTruthy();
    expect(screen.getByRole("option", { name: "4k (2160×3840)" })).toBeTruthy();
  });

  it("导出帧率默认采用源真实 fps 并补入选项(不再写死 30)", () => {
    render(<ExportPage projectId={5} canExport={true} sourceFps={50} />);
    const sel = screen.getByLabelText("帧率") as HTMLSelectElement;
    expect(sel.value).toBe("50");
    expect(screen.getByRole("option", { name: "50" })).toBeTruthy();
  });

  it("导出中显示进度条(running)", () => {
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ status: "running", export_id: 1 });
    render(<ExportPage projectId={5} canExport={true} />);
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    // 应显示 progress 元素
    const progress = document.querySelector("progress");
    expect(progress).toBeTruthy();
  });

  it("显示导出摘要:分辨率/帧数/格式/时长(issue4)", () => {
    render(<ExportPage projectId={5} canExport={true} aspect="16:9" durationSec={24} />);
    const summary = screen.getByText(/将导出/);
    expect(summary.textContent).toMatch(/1920×1080/);
    expect(summary.textContent).toMatch(/30fps/);
    expect(summary.textContent).toMatch(/MP4/);
    expect(summary.textContent).toMatch(/0:24/);
  });

  it("导出按钮在无片段时禁用", () => {
    render(<ExportPage projectId={5} canExport={false} />);
    expect((screen.getByRole("button", { name: /开始导出/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("startExportV2 失败时显示重试与降参重试", async () => {
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("boom"));
    render(<ExportPage projectId={5} canExport={true} />);
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    await waitFor(() => expect(screen.getByText("导出失败")).toBeTruthy());
    expect(screen.getByRole("button", { name: /^重试$/ })).toBeTruthy();
    expect(screen.getByRole("button", { name: /降参重试/ })).toBeTruthy();
  });

  it("点击「操作摘要」按钮显示/隐藏 ActionSummaryPanel", async () => {
    render(<ExportPage projectId={5} canExport={true} />);
    const btn = screen.getByRole("button", { name: "操作摘要" });
    // 初始未渲染面板
    expect(screen.queryByText(/总操作数/)).toBeNull();
    // 点击显示
    fireEvent.click(btn);
    await waitFor(() => expect(screen.getByText(/总操作数/)).toBeTruthy());
    // 已调用 getActionSummary 获取摘要
    expect(api.getActionSummary).toHaveBeenCalledWith(5);
    // 面板内「关闭」按钮存在
    expect(screen.getByRole("button", { name: "关闭" })).toBeTruthy();
    // 再次点击隐藏面板
    fireEvent.click(btn);
    expect(screen.queryByText(/总操作数/)).toBeNull();
  });
});
