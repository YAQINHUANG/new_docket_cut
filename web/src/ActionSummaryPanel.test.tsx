import { render, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ActionSummaryPanel } from "./ActionSummaryPanel";
import * as api from "./api";

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    getActionSummary: vi.fn(),
  };
});

const summary = {
  total: 10,
  by_type: { split: 3, delete: 2, speed: 5 },
  top_actions: [
    { id: 1, project_id: 5, action_type: "split", clip_id: 3, params_json: "{}", created_at: "2026-06-25T10:00:00Z" },
    { id: 2, project_id: 5, action_type: "delete", clip_id: 4, params_json: "{}", created_at: "2026-06-25T09:00:00Z" },
  ],
};

describe("ActionSummaryPanel", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("显示操作摘要数据(总数/类型统计/最近操作)", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText(/总操作数/)).toBeTruthy());
    // 总操作数
    expect(screen.getByText(/总操作数/).textContent).toMatch(/10/);
    // 按类型统计（中文标签 + 次数）
    expect(screen.getByText(/分割: 3次/)).toBeTruthy();
    expect(screen.getByText(/删除: 2次/)).toBeTruthy();
    expect(screen.getByText(/调速: 5次/)).toBeTruthy();
    // 最近操作（时间 + 类型 + 片段ID）
    expect(screen.getByText(/2026-06-25 10:00:00/)).toBeTruthy();
    expect(screen.getByText(/#3/)).toBeTruthy();
  });

  it("加载中显示提示", () => {
    // 永不 resolve，保持 loading 态
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockReturnValue(new Promise(() => {}));
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    expect(screen.getByText("加载中...")).toBeTruthy();
  });

  it("加载失败显示错误", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockRejectedValue(new Error("boom"));
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText("加载失败")).toBeTruthy());
  });

  it("关闭按钮调用 onClose", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    const onClose = vi.fn();
    render(<ActionSummaryPanel projectId={5} onClose={onClose} />);
    await waitFor(() => expect(screen.getByText(/总操作数/)).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: "关闭" }));
    expect(onClose).toHaveBeenCalled();
  });

  it("未知操作类型回退为原始字符串", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      total: 1,
      by_type: { unknown_op: 1 },
      top_actions: [],
    });
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText(/unknown_op: 1次/)).toBeTruthy());
  });
});
