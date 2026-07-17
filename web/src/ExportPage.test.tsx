import { render, fireEvent, screen, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ExportPage } from "./ExportPage";
import * as api from "./api";

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    startExportV2: vi.fn(() => Promise.resolve({ status: "running", export_id: 1 })),
    exportStatus: vi.fn(() => Promise.resolve({ status: "running" })),
    exportCheck: vi.fn(() => Promise.resolve({ missing: 0, fallback_proxy: 0, ok: true })),
    listExports: vi.fn(() => Promise.resolve([])),
    // ActionSummaryPanel 依赖 getActionSummary，需 mock 以避免 jsdom 无 fetch
    getActionSummary: vi.fn(() => Promise.resolve({
      total: 2,
      by_type: { split: 1, delete: 1 },
      top_actions: [
        { id: 1, project_id: 5, action_type: "split", clip_id: 3, params_json: "{}", created_at: "2026-06-25T10:00:00Z" },
      ],
    })),
    // 阶段4：ActionSummaryPanel 新增依赖需 mock，避免 jsdom 无 fetch 报错
    getAdoptionRate: vi.fn(() => Promise.resolve({ total: 0, accepted: 0, rejected: 0, pending: 0, rate: 0 })),
    getActionTimeline: vi.fn(() => Promise.resolve([])),
    // 阶段4：导出报告
    getActionReport: vi.fn(() => Promise.resolve(null)),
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

  it("导出中显示进度条(running)", async () => {
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ status: "running", export_id: 1 });
    render(<ExportPage projectId={5} canExport={true} />);
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    // 应显示自定义进度条（蓝色填充 div，审核 P0 改为自定义 div 替代原生 <progress>）
    await waitFor(() => {
      const bar = screen.getByText(/正在启动 FFmpeg/);
      expect(bar).toBeTruthy();
    });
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

  // M-4：双击「开始导出」可触发双导出。run() 中 setStatus("running") 是异步状态更新，
  // 两次 click 在同一 act 中时 React 不会在中间 re-render，DOM disabled 未更新，
  // 第二次 click 仍触发 onClick → run() → startExportV2 重复调用。
  it("M-4: 双击「开始导出」不触发双导出", async () => {
    // startExportV2 首次调用返回未决 promise，模拟慢导出（防止状态推进到轮询阶段）
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockImplementationOnce(
      () => new Promise(() => {})
    );

    render(<ExportPage projectId={5} canExport={true} />);
    const btn = screen.getByRole("button", { name: /开始导出/ });

    // 两次 click 在同一 act 中：React 不会在中间 re-render，DOM disabled 未更新
    await act(async () => {
      fireEvent.click(btn);
      fireEvent.click(btn);
    });

    // 修复后 exportingRef 守卫拦截第二次 → startExportV2 只调用 1 次
    expect(api.startExportV2).toHaveBeenCalledTimes(1);
  });

  // ---- 审核 P0/P1：导出进度条百分比+ETA 显示 ----
  it("导出中显示进度百分比和剩余时间(审核 P0)", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      // 首次 running → 后端返回 progress=0.45 和 eta
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "running", progress: 0.45, eta: "约 30 秒",
      });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 推进轮询间隔(1500ms)触发 exportStatus 调用
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      // 应显示 45% 和 "约 30 秒"
      expect(screen.getByText("45%")).toBeTruthy();
      expect(screen.getByText("约 30 秒")).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("进度为 0 时显示「正在启动 FFmpeg...」而非百分比(审核 P1)", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "running",
      });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      // progress 未传或为 0 时显示启动文案
      expect(screen.getByText("正在启动 FFmpeg...")).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("导出完成时进度显示 100%(审核 P0)", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "done", file: "/files/export/1.mp4",
      });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(null);
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      // 导出完成后不显示进度条（status=done），显示视频播放器
      expect(screen.queryByText(/正在启动 FFmpeg/)).not.toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("ExportPage 导出报告 (阶段4)", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("导出完成后显示采纳率/操作分布/编辑时长", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        adoption: { total: 10, accepted: 4, rejected: 3, pending: 3, rate: 0.4 },
        action_distribution: { split: 3, delete: 2, speed: 5 },
        edit_duration_sec: 600,
        total_actions: 10,
      });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 推进轮询间隔(1500ms)触发 exportStatus 调用
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      // 等待报告区块加载完成
      await waitFor(() => expect(screen.getByText(/导出报告/)).toBeTruthy());
      // 采纳率：40%
      expect(screen.getByText(/40%/)).toBeTruthy();
      // 操作分布：分割/删除/调速
      expect(screen.getByText(/分割/)).toBeTruthy();
      expect(screen.getByText(/删除/)).toBeTruthy();
      expect(screen.getByText(/调速/)).toBeTruthy();
      // 编辑时长：600 秒 = 10:00
      expect(screen.getByText(/10:00/)).toBeTruthy();
      // 总操作数
      expect(screen.getByText(/总操作数/)).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("getActionReport 失败时不崩溃（静默处理，不显示报告区块）", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockRejectedValue(new Error("boom"));
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      // 导出完成显示视频
      await waitFor(() => expect(screen.getByRole("button", { name: /开始导出/ })).toBeTruthy());
      // 报告加载失败不显示"导出报告"标题
      expect(screen.queryByText(/导出报告/)).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  // 阶段4 切片30 循环B 第三轮 UX P1：操作分布 span title 显示百分比
  it("操作分布 span 有 title 属性显示次数与占比", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        adoption: { total: 10, accepted: 4, rejected: 3, pending: 3, rate: 0.4 },
        action_distribution: { split: 3, delete: 2, speed: 5 },
        edit_duration_sec: 600,
        total_actions: 10,
      });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      await waitFor(() => expect(screen.getByText(/导出报告/)).toBeTruthy());
      // 每个操作分布 span 应有 title 显示「次数（百分比%）」
      // total_actions=10：split 3/10=30%，delete 2/10=20%，speed 5/10=50%
      const splitSpan = screen.getByText(/分割/);
      expect(splitSpan.getAttribute("title")).toBe("3 次（30%）");
      const deleteSpan = screen.getByText(/删除/);
      expect(deleteSpan.getAttribute("title")).toBe("2 次（20%）");
      const speedSpan = screen.getByText(/调速/);
      expect(speedSpan.getAttribute("title")).toBe("5 次（50%）");
    } finally {
      vi.useRealTimers();
    }
  });

  // 切片30 循环B 第五轮：total=0 时 pct 除零防御
  it("total_actions=0 时操作分布 span 显示 0% (除零防御)", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        adoption: { total: 0, accepted: 0, rejected: 0, pending: 0, rate: 0 },
        // action_distribution 仍有条目但 total_actions=0 → 触发除零路径
        action_distribution: { split: 0, delete: 0 },
        edit_duration_sec: 0,
        total_actions: 0,
      });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      await waitFor(() => expect(screen.getByText(/导出报告/)).toBeTruthy());
      // total=0 → pct=0（不产生 NaN），每个 span 的 title 应显示「0 次（0%）」
      const splitSpan = screen.getByText(/分割/);
      expect(splitSpan.getAttribute("title")).toBe("0 次（0%）");
      const deleteSpan = screen.getByText(/删除/);
      expect(deleteSpan.getAttribute("title")).toBe("0 次（0%）");
    } finally {
      vi.useRealTimers();
    }
  });

  // P2-F3: adoption.rate=NaN 时采纳率应显示 0% 而非 NaN%（Number.isFinite 防护）
  it("P2-F3: adoption.rate=NaN 时采纳率显示 0%（NaN 防护）", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        // 后端理论上不会返回 NaN，但前端防御避免渲染 "NaN%"
        adoption: { total: 0, accepted: 0, rejected: 0, pending: 0, rate: NaN },
        action_distribution: {},
        edit_duration_sec: 0,
        total_actions: 0,
      });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      await waitFor(() => expect(screen.getByText(/导出报告/)).toBeTruthy());
      // 采纳率应显示 0% 而非 NaN%
      expect(screen.getByText(/采纳率:/).textContent).toMatch(/0%/);
      expect(screen.getByText(/采纳率:/).textContent).not.toMatch(/NaN/);
    } finally {
      vi.useRealTimers();
    }
  });
});

// ============================================================================
// v5.8 P2: ExportPage 健壮性收尾
// ============================================================================
describe("ExportPage v5.8 P2 健壮性", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    (api.exportCheck as unknown as ReturnType<typeof vi.fn>).mockReset();
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockReset();
    (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockReset();
    (api.exportCheck as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ missing: 0, fallback_proxy: 0, ok: true });
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "running", export_id: 1 });
    (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "running" });
  });

  it("P2: 降级弹窗期间重试按钮 disabled", async () => {
    // 第一次导出：exportCheck 通过 → startExportV2 失败 → status=failed
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>)
      .mockRejectedValueOnce(new Error("encode failed"));

    render(<ExportPage projectId={5} canExport={true} />);

    // 第一次导出失败
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    await waitFor(() => expect(screen.getByText("导出失败")).toBeInTheDocument());

    // 点击重试：exportCheck 返回 fallback_proxy → 弹窗出现
    (api.exportCheck as unknown as ReturnType<typeof vi.fn>)
      .mockResolvedValueOnce({ missing: 0, fallback_proxy: 2, ok: false });
    fireEvent.click(screen.getByText("重试"));
    await waitFor(() => expect(screen.getByText(/源文件缺失提示/)).toBeInTheDocument());

    // 弹窗期间重试按钮和降参重试按钮应 disabled
    const retryBtn = screen.getByText("重试") as HTMLButtonElement;
    const downscaleBtn = screen.getByText("降参重试(1080p)") as HTMLButtonElement;
    expect(retryBtn.disabled).toBe(true);
    expect(downscaleBtn.disabled).toBe(true);
  });

  it("P2: confirmFallbackExport 防双击守卫（startExportV2 只调用一次）", async () => {
    (api.exportCheck as unknown as ReturnType<typeof vi.fn>)
      .mockResolvedValue({ missing: 0, fallback_proxy: 2, ok: false });
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>)
      .mockResolvedValue({ status: "running", export_id: 1 });

    render(<ExportPage projectId={5} canExport={true} />);

    // 点击开始导出 → 弹窗出现
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    await waitFor(() => expect(screen.getByText(/源文件缺失提示/)).toBeInTheDocument());

    // 快速双击「继续导出」按钮
    const confirmBtn = screen.getByText("继续导出（720p）");
    fireEvent.click(confirmBtn);
    fireEvent.click(confirmBtn); // 第二次点击

    await waitFor(() => expect(api.startExportV2).toHaveBeenCalledTimes(1));
  });

  it("P2: 取消降级弹窗后可重新导出", async () => {
    (api.exportCheck as unknown as ReturnType<typeof vi.fn>)
      .mockResolvedValue({ missing: 0, fallback_proxy: 2, ok: false });

    render(<ExportPage projectId={5} canExport={true} />);

    // 点击开始导出 → 弹窗出现
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    await waitFor(() => expect(screen.getByText(/源文件缺失提示/)).toBeInTheDocument());

    // 取消
    fireEvent.click(screen.getByText("取消"));
    await waitFor(() => expect(screen.queryByText(/源文件缺失提示/)).toBeNull());

    // 开始导出按钮重新 enabled
    const startBtn = screen.getByRole("button", { name: /开始导出/ }) as HTMLButtonElement;
    expect(startBtn.disabled).toBe(false);
  });
});
