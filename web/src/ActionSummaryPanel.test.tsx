import { render, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ActionSummaryPanel } from "./ActionSummaryPanel";
import * as api from "./api";

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    getActionSummary: vi.fn(),
    getAdoptionRate: vi.fn(),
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

const adoption = {
  total: 10, accepted: 4, rejected: 3, pending: 3, rate: 0.4,
};

describe("ActionSummaryPanel", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    // L-05 新增的 useEffect 会调用 getAdoptionRate，需默认 mock 避免返回 undefined 报错
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      total: 0, accepted: 0, rejected: 0, pending: 0, rate: 0,
    });
  });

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
    // 同步永不 resolve，避免异步 setAdoption 触发 act 警告
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockReturnValue(new Promise(() => {}));
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    // L-05 采纳率区块也有"加载中..."，使用 getAllByText 验证至少 1 个
    expect(screen.getAllByText("加载中...").length).toBeGreaterThan(0);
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

describe("ActionSummaryPanel AI 建议采纳率 (L-05)", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("加载并展示采纳率：总数/已采纳/已拒绝/待处理/百分比", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(adoption);
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    // AI 建议采纳率区块标题
    await waitFor(() => expect(screen.getByText(/AI 建议采纳率/)).toBeTruthy());
    // 各项统计
    expect(screen.getByText(/总建议数/).textContent).toMatch(/10/);
    expect(screen.getByText(/已采纳/).textContent).toMatch(/4/);
    expect(screen.getByText(/已拒绝/).textContent).toMatch(/3/);
    expect(screen.getByText(/待处理/).textContent).toMatch(/3/);
    // rate=0.4 应展示为 40%
    expect(screen.getByText(/40%/)).toBeTruthy();
  });

  it("adoption 为 0 时显示 0% 避免除零", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      total: 0, accepted: 0, rejected: 0, pending: 0, rate: 0,
    });
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText(/0%/)).toBeTruthy());
  });

  it("getAdoptionRate 失败 → 显示加载失败", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockRejectedValue(new Error("boom"));
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText(/采纳率加载失败/)).toBeTruthy());
  });
});
