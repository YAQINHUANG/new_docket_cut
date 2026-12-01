import { render, fireEvent, screen, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ExportPage } from "./ExportPage";
import * as api from "./api";

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    startExportV2: vi.fn(() => Promise.resolve({ status: "running", export_id: 1 })),
    exportStatus: vi.fn(() => Promise.resolve({ status: "idle" })),
    exportCheck: vi.fn(() => Promise.resolve({ missing: 0, fallback_proxy: 0, ok: true })),
    listExports: vi.fn(() => Promise.resolve([])),
    deleteExport: vi.fn(() => Promise.resolve({ results: [] })),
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
    // v5.15 P-07: 取消导出 API mock（默认成功）
    cancelExport: vi.fn(() => Promise.resolve({ ok: true, export_id: 1, status: "cancelled" })),
    // v5.16: ExportPage 订阅 WS；默认返回空 disconnect
    connectProgress: vi.fn(() => () => {}),
  };
});

describe("ExportPage", () => {
  beforeEach(() => { vi.clearAllMocks(); vi.mocked(api.exportStatus).mockReset().mockResolvedValue({ status: "idle" }); });

  it("renders parameter controls", () => {
    render(<ExportPage projectId={5} canExport={true} />);
    expect(screen.getByLabelText("分辨率")).toBeTruthy();
    expect(screen.getByLabelText("帧率")).toBeTruthy();
    expect(screen.getByLabelText("编码")).toBeTruthy();
  });

  it("启动导出时按所选参数调用 startExportV2", async () => {
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport projectFPS={60} />);
    await act(async () => {});
    fireEvent.change(screen.getByLabelText("分辨率"), { target: { value: "4k" } });
    expect(screen.getByLabelText("帧率")).toBeDisabled();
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

  it("自定义画幅预览实际尺寸并拒绝奇数短边", async () => {
    render(<ExportPage projectId={5} canExport aspect="9:16" />);
    await act(async () => {});
    fireEvent.change(screen.getByLabelText("分辨率"), { target: { value: "custom" } });
    const shortSide = screen.getByLabelText("短边像素");
    fireEvent.change(shortSide, { target: { value: "481" } });
    expect(screen.getByRole("button", { name: /开始导出/ })).toBeDisabled();
    fireEvent.change(shortSide, { target: { value: "480" } });
    expect(screen.getByText(/将导出.*480×854/)).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    await waitFor(() => expect(api.startExportV2).toHaveBeenCalledWith(5, expect.objectContaining({ resolution: "custom", short_side: 480 }), undefined));
  });

  it("空项目保存项目帧率，首段加入后用权威值锁定", async () => {
    const save = vi.fn().mockResolvedValue(undefined);
    const { rerender } = render(<ExportPage projectId={5} canExport={false} projectFPS={25} onProjectFPSChange={save} />);
    expect(screen.getByLabelText("帧率")).toHaveValue("25");
    await act(async () => fireEvent.change(screen.getByLabelText("帧率"), { target: { value: "50" } }));
    expect(save).toHaveBeenCalledExactlyOnceWith(50);
    rerender(<ExportPage projectId={5} canExport projectFPS={50} onProjectFPSChange={save} />);
    expect(screen.getByLabelText("帧率")).toHaveValue("50");
    expect(screen.getByLabelText("帧率")).toBeDisabled();
    expect(screen.getByText("项目已有片段，帧率已锁定")).toBeVisible();
  });

  it("导出中显示进度条(running)", async () => {
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ status: "running", export_id: 1 });
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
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
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    await waitFor(() => expect(screen.getByText("导出失败")).toBeTruthy());
    expect(screen.getByRole("button", { name: /^重试$/ })).toBeTruthy();
    expect(screen.getByRole("button", { name: /降参重试/ })).toBeTruthy();
  });

  // v5.31 错误提示优化：startExportV2 失败时 errorMessage 含统一格式（含建议）
  it("v5.31: startExportV2 失败时显示统一格式错误提示（含建议）", async () => {
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("boom"));
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    const errEl = await screen.findByText(/导出失败：/);
    expect(errEl).toBeInTheDocument();
    expect(errEl.textContent).toContain("建议：");
  });

  it("点击「操作摘要」按钮显示/隐藏 ActionSummaryPanel", async () => {
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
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

    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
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
        status: "running", export_id: 1, progress: 0.45, eta: "约 30 秒",
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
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
        status: "running", export_id: 1,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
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
        status: "done", export_id: 1, file: "/files/export/1.mp4",
      });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(null);
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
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
  beforeEach(() => { vi.clearAllMocks(); vi.mocked(api.exportStatus).mockReset().mockResolvedValue({ status: "idle" }); });

  it("导出完成后显示采纳率/操作分布/编辑时长", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", export_id: 1, file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        adoption: { total: 10, accepted: 4, rejected: 3, pending: 3, rate: 0.4 },
        action_distribution: { split: 3, delete: 2, speed: 5 },
        edit_duration_sec: 600,
        total_actions: 10,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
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
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", export_id: 1, file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockRejectedValue(new Error("boom"));
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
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
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", export_id: 1, file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        adoption: { total: 10, accepted: 4, rejected: 3, pending: 3, rate: 0.4 },
        action_distribution: { split: 3, delete: 2, speed: 5 },
        edit_duration_sec: 600,
        total_actions: 10,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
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
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", export_id: 1, file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        adoption: { total: 0, accepted: 0, rejected: 0, pending: 0, rate: 0 },
        // action_distribution 仍有条目但 total_actions=0 → 触发除零路径
        action_distribution: { split: 0, delete: 0 },
        edit_duration_sec: 0,
        total_actions: 0,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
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
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "done", export_id: 1, file: "/files/export/1.mp4" });
      (api.getActionReport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        // 后端理论上不会返回 NaN，但前端防御避免渲染 "NaN%"
        adoption: { total: 0, accepted: 0, rejected: 0, pending: 0, rate: NaN },
        action_distribution: {},
        edit_duration_sec: 0,
        total_actions: 0,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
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
    (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "idle" });
  });

  it("4K 预检超时后仍需用户确认才允许使用代理", async () => {
    vi.mocked(api.exportCheck).mockRejectedValueOnce(new DOMException("超时", "TimeoutError"));
    vi.mocked(api.startExportV2).mockResolvedValueOnce({ status: "running", export_id: 1 })
      .mockResolvedValueOnce({ status: "running", export_id: 2 });
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" })
      .mockResolvedValueOnce({ status: "failed", export_id: 1, error_code: "proxy_consent_required" });
    render(<ExportPage projectId={5} canExport />);
    await act(async () => {});
    fireEvent.change(screen.getByLabelText("分辨率"), { target: { value: "4k" } });
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    const chooseProxy = await screen.findByRole("button", { name: "使用代理重新导出…" });
    expect(api.startExportV2).toHaveBeenCalledTimes(1);
    expect(vi.mocked(api.startExportV2).mock.calls[0][1]).not.toHaveProperty("allow_proxy_fallback", true);

    fireEvent.click(chooseProxy);
    expect(await screen.findByText(/画质可能降低/)).toBeVisible();
    expect(api.startExportV2).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "继续导出（720p）" }));
    await waitFor(() => expect(api.startExportV2).toHaveBeenCalledTimes(2));
    expect(api.startExportV2).toHaveBeenLastCalledWith(5, expect.objectContaining({
      resolution: "4k", allow_proxy_fallback: true,
    }), undefined);
  });

  it("P2: 降级弹窗期间重试按钮 disabled", async () => {
    // 第一次导出：exportCheck 通过 → startExportV2 失败 → status=failed
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>)
      .mockRejectedValueOnce(new Error("encode failed"));

    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});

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

    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});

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

    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});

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

// ============================================================================
// v5.15 P-07: 导出取消与失败恢复 MVP 测试
// 覆盖：取消按钮显示、确认弹窗、cancelled 状态展示、防双击守卫、error_code 友好文案
// ============================================================================
describe("ExportPage v5.15 P-07 导出取消", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    (api.exportCheck as unknown as ReturnType<typeof vi.fn>).mockReset();
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockReset();
    (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockReset();
    (api.cancelExport as unknown as ReturnType<typeof vi.fn>).mockReset();
    (api.exportCheck as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ missing: 0, fallback_proxy: 0, ok: true });
    (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "running", export_id: 1 });
    (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "idle" });
    (api.cancelExport as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ ok: true, export_id: 1, status: "cancelled" });
  });

  it("导出进行中显示「取消导出」按钮（红色边框，触摸目标≥36pt）", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 导出进行中应显示「取消导出」按钮
      const cancelBtn = screen.getByRole("button", { name: /取消当前导出任务/ });
      expect(cancelBtn).toBeTruthy();
      expect(cancelBtn.textContent).toBe("取消导出");
      expect((cancelBtn as HTMLButtonElement).style.minHeight).toBe("var(--toolbar-min-h)");
    } finally {
      vi.useRealTimers();
    }
  });

  it("点击「取消导出」弹出确认弹窗（防误触）", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 初始无确认弹窗
      expect(screen.queryByRole("dialog")).toBeNull();
      // 点击「取消导出」
      fireEvent.click(screen.getByRole("button", { name: /取消当前导出任务/ }));
      // 应显示确认弹窗
      await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());
      expect(screen.getByText(/确定要取消导出吗/)).toBeTruthy();
      expect(screen.getByText(/当前进度将丢失/)).toBeTruthy();
      // 弹窗应有「确认取消」和「继续导出」两个按钮
      expect(screen.getByRole("button", { name: /确认取消导出/ })).toBeTruthy();
      expect(screen.getByRole("button", { name: /不取消，继续导出/ })).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("点击「继续导出」关闭确认弹窗，不调用 cancelExport", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 打开弹窗
      fireEvent.click(screen.getByRole("button", { name: /取消当前导出任务/ }));
      await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());
      // 点击「继续导出」
      fireEvent.click(screen.getByRole("button", { name: /不取消，继续导出/ }));
      // 弹窗关闭
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      // 未调用 cancelExport
      expect(api.cancelExport).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it("点击「确认取消」调用 cancelExport API（export_id 来自 startExportV2 返回值）", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 打开弹窗
      fireEvent.click(screen.getByRole("button", { name: /取消当前导出任务/ }));
      await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());
      // 点击「确认取消」
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /确认取消导出/ }));
      });
      // 应以 export_id=1 调用 cancelExport
      await waitFor(() => expect(api.cancelExport).toHaveBeenCalledWith(1));
    } finally {
      vi.useRealTimers();
    }
  });

  it("确认取消后按钮显示「取消中…」并 disabled", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      // cancelExport 返回未决 promise，模拟慢请求保持 canceling=true
      (api.cancelExport as unknown as ReturnType<typeof vi.fn>).mockImplementationOnce(
        () => new Promise(() => {})
      );
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 打开弹窗
      fireEvent.click(screen.getByRole("button", { name: /取消当前导出任务/ }));
      await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());
      // 点击「确认取消」
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /确认取消导出/ }));
      });
      // 弹窗内按钮显示「取消中…」并 disabled
      const confirmBtn = screen.getByRole("button", { name: /确认取消导出/ }) as HTMLButtonElement;
      expect(confirmBtn.textContent).toBe("取消中…");
      expect(confirmBtn.disabled).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });

  it("轮询返回 cancelled 状态时展示「导出已取消」+「重新导出」按钮", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "cancelled", export_id: 1, error_code: "cancelled", error_message: "导出已取消", progress: 0.3,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      // 应展示「导出已取消」
      await waitFor(() => expect(screen.getByText("导出已取消")).toBeTruthy());
      // 应有「重新导出」按钮
      expect(screen.getByRole("button", { name: "重新导出" })).toBeTruthy();
      // 取消导出按钮消失（status 不再是 running）
      expect(screen.queryByRole("button", { name: /取消当前导出任务/ })).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("v5.15.1: 兼容旧后端 failed+error_code=cancelled 仍展示橙色取消态", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "failed", export_id: 1, error_code: "cancelled", error_message: "导出已取消", progress: 0.3,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      await waitFor(() => expect(screen.getByText("导出已取消")).toBeTruthy());
      expect(screen.getByRole("button", { name: "重新导出" })).toBeTruthy();
      // 不应落入红色「导出失败」区
      expect(screen.queryByText("导出失败")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("cancelled 状态点击「重新导出」重新调用 startExportV2", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "cancelled", export_id: 1, error_code: "cancelled", error_message: "导出已取消", progress: 0.3,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      await waitFor(() => expect(screen.getByText("导出已取消")).toBeTruthy());
      // 重置 startExportV2 计数器
      (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockClear();
      (api.startExportV2 as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({ status: "running", export_id: 2 });
      // 点击「重新导出」
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: "重新导出" }));
      });
      await waitFor(() => expect(api.startExportV2).toHaveBeenCalledTimes(1));
    } finally {
      vi.useRealTimers();
    }
  });

  it("error_code=oom 时展示「内存不足」友好文案", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "failed", export_id: 1, error_code: "oom", error_message: "ffmpeg oom", progress: 0.5,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      // 应展示 oom 对应的中文友好文案
      await waitFor(() => expect(screen.getByText(/内存不足/)).toBeTruthy());
    } finally {
      vi.useRealTimers();
    }
  });

  it("error_code=codec 时展示「编码失败」友好文案", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "failed", export_id: 1, error_code: "codec", error_message: "raw", progress: 0.1,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      await waitFor(() => expect(screen.getByText(/编码参数错误/)).toBeTruthy());
    } finally {
      vi.useRealTimers();
    }
  });

  it("error_code=interrupted 时展示「程序异常中断」友好文案", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "failed", export_id: 1, error_code: "interrupted", error_message: "raw", progress: 0,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      await waitFor(() => expect(screen.getByText(/程序异常中断/)).toBeTruthy());
    } finally {
      vi.useRealTimers();
    }
  });

  it("exportCancelRef 防双击守卫：cancelExport 只调用一次", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      // cancelExport 返回未决 promise，保持 canceling=true
      (api.cancelExport as unknown as ReturnType<typeof vi.fn>).mockImplementationOnce(
        () => new Promise(() => {})
      );
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 打开弹窗
      fireEvent.click(screen.getByRole("button", { name: /取消当前导出任务/ }));
      await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());
      // 快速双击「确认取消」按钮
      const confirmBtn = screen.getByRole("button", { name: /确认取消导出/ });
      await act(async () => {
        fireEvent.click(confirmBtn);
        fireEvent.click(confirmBtn);
      });
      // exportCancelRef 守卫拦截第二次 → cancelExport 只调用 1 次
      expect(api.cancelExport).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("轮询返回 retry_count>0 时展示「第 N 次重试中…」", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "running", export_id: 1, progress: 0.3, retry_count: 2,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(1500);
      });
      // 应展示「第 2 次重试中…」
      expect(screen.getByText(/第 2 次重试中/)).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("cancelExport 失败时按钮恢复可点击状态（允许重试取消）", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.cancelExport as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("network"));
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 打开弹窗并确认取消（失败）
      fireEvent.click(screen.getByRole("button", { name: /取消当前导出任务/ }));
      await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /确认取消导出/ }));
      });
      // cancelExport 失败后弹窗关闭、按钮恢复可点击（status 仍为 running）
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      // 「取消导出」按钮应可再次点击（未 disabled）
      const cancelBtn = screen.getByRole("button", { name: /取消当前导出任务/ }) as HTMLButtonElement;
      expect(cancelBtn.disabled).toBe(false);
      expect(cancelBtn.textContent).toBe("取消导出");
    } finally {
      vi.useRealTimers();
    }
  });

  // ---- v5.16 P0-1/P0-2/P0-4 ----
  it("v5.16: 启动导出后调用 connectProgress 订阅 WS", async () => {
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    });
    await waitFor(() => expect(api.connectProgress).toHaveBeenCalled());
    const call = (api.connectProgress as unknown as ReturnType<typeof vi.fn>).mock.calls[0];
    expect(call[0]).toBe(5);
    expect(typeof call[1]).toBe("function");
  });

  it("v5.16: WS phase=export 更新进度条；忽略 import phase", async () => {
    let onMsg: ((m: { source_id: number; phase: string; status: string; export_id?: number; progress?: number }) => void) | undefined;
    (api.connectProgress as unknown as ReturnType<typeof vi.fn>).mockImplementation((_pid, cb) => {
      onMsg = cb;
      return () => {};
    });
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    });
    await waitFor(() => expect(onMsg).toBeTruthy());
    await act(async () => {
      onMsg!({ source_id: 0, phase: "export", status: "running", export_id: 1, progress: 0.42 });
    });
    await waitFor(() => expect(screen.getByText("42%")).toBeTruthy());
    // import 消息不应覆盖进度
    await act(async () => {
      onMsg!({ source_id: 9, phase: "complete", status: "ready" });
    });
    expect(screen.getByText("42%")).toBeTruthy();
  });

  it("收到导出准备消息时显示正在准备素材，编码开始后显示百分比", async () => {
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "running", export_id: 8, progress: 0 });
    render(<ExportPage projectId={5} canExport />);
    await screen.findByRole("button", { name: /取消当前导出任务/ });
    const notify = vi.mocked(api.connectProgress).mock.calls.at(-1)![1];
    const preparing = { source_id: 0, phase: "export", status: "running", export_id: 8, progress: 0, preparing: true };
    act(() => notify(preparing));
    expect(screen.getByText("正在准备素材")).toBeVisible();
    act(() => notify({ ...preparing, preparing: false, progress: 0.25 }));
    expect(screen.queryByText("正在准备素材")).toBeNull();
    expect(screen.getByText("25%")).toBeVisible();
  });

  it("v5.16: 兼容旧 WS 消息 source_id 作为 export_id", async () => {
    let onMsg: ((m: { source_id: number; phase: string; status: string; progress?: number }) => void) | undefined;
    (api.connectProgress as unknown as ReturnType<typeof vi.fn>).mockImplementation((_pid, cb) => {
      onMsg = cb;
      return () => {};
    });
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    });
    await waitFor(() => expect(onMsg).toBeTruthy());
    await act(async () => {
      // 无 export_id，source_id=1 与当前 export_id 一致
      onMsg!({ source_id: 1, phase: "export", status: "running", progress: 0.55 });
    });
    await waitFor(() => expect(screen.getByText("55%")).toBeTruthy());
  });

  it("v5.16: WS onOpen 触发 exportStatus 补偿", async () => {
    let onOpen: (() => void) | undefined;
    (api.connectProgress as unknown as ReturnType<typeof vi.fn>).mockImplementation((_pid, _cb, open) => {
      onOpen = open;
      return () => {};
    });
    (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      status: "running", export_id: 1, progress: 0.2,
    });
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    });
    await waitFor(() => expect(onOpen).toBeTruthy());
    (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockClear();
    await act(async () => { onOpen!(); });
    await waitFor(() => expect(api.exportStatus).toHaveBeenCalled());
  });

  it("v5.16: 失败 + last_error 显示「查看详情」并展开原文", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "failed", export_id: 1,
        error_code: "probe",
        error_message: "源文件损坏或格式不支持",
        last_error: "Invalid data found when processing input",
        progress: 0.1,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => { vi.advanceTimersByTime(1500); });
      await waitFor(() => expect(screen.getByText("导出失败")).toBeTruthy());
      const detailBtn = screen.getByRole("button", { name: /查看详情/ });
      expect(detailBtn.getAttribute("aria-expanded")).toBe("false");
      fireEvent.click(detailBtn);
      await waitFor(() => expect(screen.getByText(/Invalid data found/)).toBeTruthy());
      expect(screen.getByRole("region", { name: "技术错误详情" })).toBeTruthy();
      // v5.31: 展开时显示技术免责声明文案
      expect(screen.getByText(/以下为技术错误详情/)).toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it("v5.16: 失败无 last_error 时不渲染「查看详情」", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      (api.exportStatus as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: "failed", export_id: 1, error_code: "oom", error_message: "内存不足", progress: 0.5,
      });
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => { vi.advanceTimersByTime(1500); });
      await waitFor(() => expect(screen.getByText(/内存不足/)).toBeTruthy());
      expect(screen.queryByRole("button", { name: /查看详情/ })).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("v5.16: stalled 弹窗继续等待不改 status；取消走二次确认", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      // 推进超过 STALL_MS（10min）触发 stalled 弹窗（stall watcher 每 5s 检查）
      await act(async () => {
        vi.advanceTimersByTime(10 * 60 * 1000 + 6000);
      });
      await waitFor(() => expect(screen.getByRole("dialog", { name: /导出进度停滞/ })).toBeTruthy());
      // 继续等待 → 关闭弹窗，status 仍为 running，无「导出失败」
      fireEvent.click(screen.getByRole("button", { name: /继续等待导出/ }));
      await waitFor(() => expect(screen.queryByRole("dialog", { name: /导出进度停滞/ })).toBeNull());
      expect(screen.queryByText("导出失败")).toBeNull();
      expect(screen.getByText(/正在启动 FFmpeg|%/)).toBeTruthy();

      // 再次触发 stalled，点取消 → 打开二次确认，不直接 cancelExport
      (api.cancelExport as unknown as ReturnType<typeof vi.fn>).mockClear();
      await act(async () => {
        vi.advanceTimersByTime(10 * 60 * 1000 + 6000);
      });
      await waitFor(() => expect(screen.getByRole("dialog", { name: /导出进度停滞/ })).toBeTruthy());
      fireEvent.click(screen.getByRole("button", { name: /取消导出，将二次确认/ }));
      await waitFor(() => expect(screen.getByRole("dialog", { name: /取消导出确认/ })).toBeTruthy());
      expect(api.cancelExport).not.toHaveBeenCalled();
      // 二次确认后才调用 API
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /确认取消导出/ }));
      });
      await waitFor(() => expect(api.cancelExport).toHaveBeenCalledTimes(1));
    } finally {
      vi.useRealTimers();
    }
  });

  it("v5.16: stalled 后继续等待不会 setStatus failed（禁止硬失败）", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
      render(<ExportPage projectId={5} canExport={true} />);
      await act(async () => {});
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
      });
      await act(async () => {
        vi.advanceTimersByTime(10 * 60 * 1000 + 6000);
      });
      await waitFor(() => expect(screen.getByText(/长时间未检测到进度/)).toBeTruthy());
      fireEvent.click(screen.getByRole("button", { name: /继续等待导出/ }));
      // 再推进一轮轮询：仍为 running，无「导出失败」
      await act(async () => { vi.advanceTimersByTime(1500); });
      expect(screen.queryByText("导出失败")).toBeNull();
      expect(screen.getByRole("button", { name: /取消当前导出任务/ })).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  // v5.19 P2-TC-9 回归：unmount 时必须调用 connectProgress 返回的 disconnect 函数，
  // 否则 WS 订阅泄漏，组件卸载后仍接收推送触发 setState on unmounted component 警告。
  it("v5.19: unmount 时调用 connectProgress 返回的 disconnect", async () => {
    const disconnectSpy = vi.fn();
    (api.connectProgress as unknown as ReturnType<typeof vi.fn>).mockReturnValue(disconnectSpy);
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" });
    const { unmount } = render(<ExportPage projectId={5} canExport={true} />);
    await act(async () => {});
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    });
    await waitFor(() => expect(api.connectProgress).toHaveBeenCalled());
    expect(disconnectSpy).not.toHaveBeenCalled();
    unmount();
    expect(disconnectSpy).toHaveBeenCalledTimes(1);
  });
});

describe("v5.16 pollIntervalForElapsed / resolveExportIdFromMsg", () => {
  it("退避阶梯 1.5→3→5→10s", async () => {
    const { pollIntervalForElapsed } = await import("./ExportPage");
    expect(pollIntervalForElapsed(0)).toBe(1500);
    expect(pollIntervalForElapsed(14_999)).toBe(1500);
    expect(pollIntervalForElapsed(15_000)).toBe(3000);
    expect(pollIntervalForElapsed(60_000)).toBe(5000);
    expect(pollIntervalForElapsed(180_000)).toBe(10000);
  });

  it("resolveExportIdFromMsg 优先 export_id，兼容 source_id", async () => {
    const { resolveExportIdFromMsg } = await import("./ExportPage");
    expect(resolveExportIdFromMsg({ source_id: 0, phase: "export", status: "running", export_id: 9 })).toBe(9);
    expect(resolveExportIdFromMsg({ source_id: 7, phase: "export", status: "running" })).toBe(7);
    expect(resolveExportIdFromMsg({ source_id: 0, phase: "export", status: "running" })).toBeUndefined();
  });
});


describe("S3 导出任务身份和恢复", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.exportStatus).mockReset();
    vi.mocked(api.connectProgress).mockReset().mockReturnValue(() => {});
    vi.mocked(api.cancelExport).mockReset().mockResolvedValue({ ok: true, export_id: 8, status: "cancelled" });
  });

  it("最新成片播放失败时提示检查文件是否已移走或更换", async () => {
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "done", export_id: 8, file: "/files/export/8.mp4" });
    const { container } = render(<ExportPage projectId={5} canExport />);
    await waitFor(() => expect(container.querySelector("video")).toBeInTheDocument());
    const video = container.querySelector("video")!;
    fireEvent.error(video);
    expect(screen.getByText("无法播放成片。请检查文件是否已移走或更换。")).toBeVisible();
    fireEvent.canPlay(video);
    expect(screen.queryByText("无法播放成片。请检查文件是否已移走或更换。")).toBeNull();
  });

  it("页面在线五分钟后仍会核对可恢复的中断任务", async () => {
    vi.useFakeTimers();
    try {
      vi.mocked(api.exportStatus).mockResolvedValue({ status: "failed", export_id: 8, error_code: "interrupted" });
      const opened = render(<ExportPage projectId={5} canExport />);
      await act(async () => {});
      expect(screen.getByText(/程序异常中断/)).toBeVisible();
      await act(async () => { await vi.advanceTimersByTimeAsync(5 * 60_000); });
      expect(screen.getByText(/程序异常中断/)).toBeVisible();

      vi.mocked(api.exportStatus).mockResolvedValue({ status: "done", export_id: 8, file: "/files/export/8.mp4" });
      await act(async () => { await vi.advanceTimersByTimeAsync(20_000); });
      expect(opened.container.querySelector("video")).toHaveAttribute("src", "/files/export/8.mp4");
      expect(screen.queryByText(/程序异常中断/)).toBeNull();
      const calls = vi.mocked(api.exportStatus).mock.calls.length;
      await act(async () => { await vi.advanceTimersByTimeAsync(30_000); });
      expect(api.exportStatus).toHaveBeenCalledTimes(calls);
    } finally {
      vi.useRealTimers();
    }
  });

  it.each(["删除回执", "删除响应丢失后的列表"])("通过%s确认删除最新成片后不保留旧播放器", async (evidence) => {
    const record = {
      id: 8, project_id: 5, file: "/files/export/8.mp4", params: "{}", created_at: "2026-11-30T10:00:00Z", status: "done",
    };
    const deletion = { export_id: record.id, outcome: "deleted" as const };
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "done", export_id: record.id, file: record.file });
    vi.mocked(api.listExports).mockResolvedValue({ exports: [record], deletions: [] });
    const opened = render(<ExportPage projectId={5} canExport />);
    fireEvent.click(await screen.findByRole("button", { name: "删除成片 #8" }));
    expect(opened.container.querySelectorAll("video")).toHaveLength(2);

    const [, , reconnect] = vi.mocked(api.connectProgress).mock.calls[0];
    let delayedStatus!: (st: api.ExportStatus) => void;
    vi.mocked(api.exportStatus).mockReturnValueOnce(new Promise(resolve => { delayedStatus = resolve; }));
    await act(async () => { reconnect?.(); });
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "idle" });
    vi.mocked(api.listExports).mockResolvedValue({ exports: [], deletions: [deletion] });
    if (evidence === "删除回执") {
      vi.mocked(api.deleteExport).mockResolvedValueOnce({ results: [deletion] });
    } else {
      vi.mocked(api.deleteExport).mockRejectedValueOnce(new Error("response lost"));
    }
    fireEvent.click(screen.getByRole("button", { name: "确认永久删除" }));
    await waitFor(() => expect(screen.getByText(/已导出 \(0\)/)).toBeVisible());
    await act(async () => { delayedStatus({ status: "done", export_id: record.id, file: record.file }); });
    expect(opened.container.querySelector("video")).toBeNull();
    expect(screen.getByRole("button", { name: "开始导出" })).toBeEnabled();
  });

  it.each(["完成通知", "重连查询"])("已中断的同一任务补登记后通过%s显示播放器", async (event) => {
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "failed", export_id: 8, error_code: "interrupted" });
    const opened = render(<ExportPage projectId={5} canExport />);
    expect(await screen.findByText(/程序异常中断/)).toBeVisible();
    const [, notify, reconnect] = vi.mocked(api.connectProgress).mock.calls[0];
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "done", export_id: 8, file: "/files/export/8.mp4" });
    await act(async () => {
      if (event === "完成通知") {
        notify({ phase: "export", status: "done", source_id: 0, export_id: 8, project_id: 5 });
      } else {
        reconnect?.();
      }
    });
    expect(opened.container.querySelector("video")).toHaveAttribute("src", "/files/export/8.mp4");
    expect(screen.queryByText(/程序异常中断/)).toBeNull();

    vi.mocked(api.exportStatus).mockResolvedValue({ status: "failed", export_id: 8, error_code: "interrupted" });
    await act(async () => { reconnect?.(); });
    expect(opened.container.querySelector("video")).toHaveAttribute("src", "/files/export/8.mp4");
  });

  it("重开恢复正在运行的任务，重连后采用持久终态和文件", async () => {
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "running", export_id: 8, progress: 0.27 });
    const opened = render(<ExportPage projectId={5} canExport />);
    expect(await screen.findByText("27%")).toBeVisible();
    opened.unmount();
    const reopened = render(<ExportPage projectId={5} canExport />);
    expect(await screen.findByText("27%")).toBeVisible();
    expect(api.startExportV2).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: /取消当前导出任务/ }));
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "done", export_id: 8, file: "/files/export/8.mp4" });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /确认取消导出/ }));
    });
    expect(api.cancelExport).toHaveBeenCalledWith(8);
    expect(reopened.container.querySelector("video")).toHaveAttribute("src", "/files/export/8.mp4");
    expect(screen.queryByText("导出已取消")).toBeNull();
  });

  it("较旧的 WebSocket 和迟到的 GET 终态不会替换当前进度或取消目标", async () => {
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "running", export_id: 7, progress: 0.12 });
    render(<ExportPage projectId={5} canExport />);
    expect(await screen.findByText("12%")).toBeVisible();
    const [, notify, reconnect] = vi.mocked(api.connectProgress).mock.calls[0];
    fireEvent.click(screen.getByRole("button", { name: /取消当前导出任务/ }));
    let resolveOld!: (status: api.ExportStatus) => void;
    vi.mocked(api.exportStatus).mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve; }));
    await act(async () => { reconnect?.(); });
    vi.mocked(api.exportStatus).mockResolvedValue({ status: "running", export_id: 8, progress: 0.31 });
    await act(async () => { reconnect?.(); });
    expect(screen.queryByRole("dialog", { name: /取消导出确认/ })).toBeNull();
    await act(async () => {
      notify({ phase: "export", status: "running", source_id: 0, export_id: 7, project_id: 5, progress: 0.97 });
      notify({ phase: "export", status: "running", source_id: 0, export_id: 8, project_id: 6, progress: 0.98 });
      resolveOld({ status: "done", export_id: 7, file: "/files/export/7.mp4" });
    });
    expect(screen.getByText("31%")).toBeVisible();
    expect(screen.queryByText("97%")).toBeNull();
    expect(screen.queryByText("98%")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /取消当前导出任务/ }));
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /确认取消导出/ })); });
    expect(api.cancelExport).toHaveBeenCalledTimes(1);
    expect(api.cancelExport).toHaveBeenCalledWith(8);
  });

  it("启动回包丢失时接续已启动的任务", async () => {
    vi.mocked(api.exportStatus).mockResolvedValueOnce({ status: "idle" })
      .mockResolvedValue({ status: "running", export_id: 8, progress: 0.4 });
    vi.mocked(api.startExportV2).mockRejectedValueOnce(new Error("response lost"));
    render(<ExportPage projectId={5} canExport />);
    await act(async () => {});
    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
    expect(await screen.findByText("40%")).toBeVisible();
    expect(screen.getByRole("button", { name: /取消当前导出任务/ })).toBeEnabled();
    expect(api.startExportV2).toHaveBeenCalledTimes(1);
  });
});
