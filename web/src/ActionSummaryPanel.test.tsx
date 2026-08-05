import { render, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { ActionSummaryPanel } from "./ActionSummaryPanel";
import * as api from "./api";

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    getActionSummary: vi.fn(),
    getAdoptionRate: vi.fn(),
    getActionTimeline: vi.fn(),
  };
});

// Canvas getContext mock：记录 fillRect/fillText 调用以便验证时间轴绘制
const tlFillRectMock = vi.fn();
const tlClearRectMock = vi.fn();
// 切片30 循环B 第五轮：fillText 改为可追踪 mock，验证时间刻度绘制次数
const tlFillTextMock = vi.fn();
HTMLCanvasElement.prototype.getContext = vi.fn(() => ({
  fillRect: tlFillRectMock, clearRect: tlClearRectMock, fillText: tlFillTextMock,
  measureText: vi.fn(() => ({ width: 10 })),
  beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), fill: vi.fn(), stroke: vi.fn(), strokeRect: vi.fn(),
  setTransform: vi.fn(), scale: vi.fn(), translate: vi.fn(),
  drawImage: vi.fn(), save: vi.fn(), restore: vi.fn(), rect: vi.fn(), clip: vi.fn(),
  canvas: { width: 320, height: 60 },
  fillStyle: "", strokeStyle: "", lineWidth: 0,
  setLineDash: vi.fn(),
} as unknown as CanvasRenderingContext2D)) as unknown as typeof HTMLCanvasElement.prototype.getContext;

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
    // 阶段4 新增的 getActionTimeline 需默认 mock 避免返回 undefined 报错
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([]);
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
    // v5.19 P2-TC-7 回归：三个 useEffect 独立运行，getActionSummary 失败时
    // getAdoptionRate/getActionTimeline 仍应被调用一次。
    // 强断言防止未来重构错误地把三者耦合（如把 getAdoptionRate 放到 getActionSummary.then 里）。
    expect(api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).toHaveBeenCalledTimes(1);
    expect(api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).toHaveBeenCalledTimes(1);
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
  beforeEach(() => {
    vi.clearAllMocks();
    // 阶段4 新增的 getActionTimeline 需默认 mock
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([]);
  });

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

  // P2-F3: adoption.rate=NaN 时采纳率应显示 0% 而非 NaN%（Number.isFinite 防护）
  it("P2-F3: adoption.rate=NaN 时采纳率显示 0%（NaN 防护）", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      total: 0, accepted: 0, rejected: 0, pending: 0, rate: NaN,
    });
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText(/AI 建议采纳率/)).toBeTruthy());
    // 采纳率应显示 0% 而非 NaN%
    const rateText = screen.getByText(/采纳率:/).textContent ?? "";
    expect(rateText).toMatch(/0%/);
    expect(rateText).not.toMatch(/NaN/);
  });

  it("getAdoptionRate 失败 → 显示加载失败", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockRejectedValue(new Error("boom"));
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText(/采纳率加载失败/)).toBeTruthy());
  });
});

describe("ActionSummaryPanel 操作时间轴可视化", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    tlFillRectMock.mockClear();
    tlClearRectMock.mockClear();
    tlFillTextMock.mockClear();
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      total: 0, accepted: 0, rejected: 0, pending: 0, rate: 0,
    });
  });

  it("时间轴加载中显示 加载时间轴...", () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockReturnValue(new Promise(() => {}));
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockReturnValue(new Promise(() => {}));
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockReturnValue(new Promise(() => {}));
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    expect(screen.getByText("加载时间轴...")).toBeTruthy();
  });

  it("加载时间轴数据后渲染 canvas 并按操作点绘制 fillRect", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      { id: 1, project_id: 5, action_type: "split", clip_id: 3, params_json: "{}", created_at: "2026-06-25T10:00:00Z" },
      { id: 2, project_id: 5, action_type: "delete", clip_id: 4, params_json: "{}", created_at: "2026-06-25T10:01:00Z" },
      { id: 3, project_id: 5, action_type: "speed", clip_id: 5, params_json: "{}", created_at: "2026-06-25T10:02:00Z" },
    ]);
    const { container } = render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    // 等待 canvas 出现（timelineLoading 从 true 变 false 后渲染）
    await waitFor(() => expect(container.querySelector("canvas")).toBeTruthy());
    const canvas = container.querySelector("canvas") as HTMLCanvasElement;
    // canvas 高度应为 60px（任务规格）
    expect(canvas.height).toBe(60);
    // 等待 fillRect 被调用（useEffect 异步触发绘制）
    await waitFor(() => expect(tlFillRectMock).toHaveBeenCalled());
    // 至少为 3 条操作各绘制一个点（fillRect 调用次数 >= 3，含底色）
    expect(tlFillRectMock.mock.calls.length).toBeGreaterThanOrEqual(3);
  });

  it("时间轴加载失败不崩溃（静默处理）", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockRejectedValue(new Error("boom"));
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    // 等待 summary 加载完成后时间轴区块应不显示"加载时间轴..."
    await waitFor(() => expect(screen.getByText(/总操作数/)).toBeTruthy());
    expect(screen.queryByText("加载时间轴...")).toBeNull();
  });

  // 阶段4 第三轮审核 修复 5：canvas aria-label
  it("canvas 添加 aria-label 用于无障碍访问", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([]);
    const { container } = render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(container.querySelector("canvas")).toBeTruthy());
    const canvas = container.querySelector("canvas") as HTMLCanvasElement;
    expect(canvas.getAttribute("aria-label")).toBe("操作时间轴，按时间排列的操作点，可点击查看详情");
  });

  // 阶段4 第三轮审核 修复 4：timeline 加载失败 UI 反馈
  it("getActionTimeline reject 时显示 时间轴加载失败 错误提示", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockRejectedValue(new Error("boom"));
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText("时间轴加载失败")).toBeTruthy());
  });

  // 阶段4 第三轮审核 修复 2：按类型统计每个类型前显示与时间轴点一致的颜色色块
  it("按类型统计每个类型前显示与时间轴点一致的颜色色块", async () => {
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([]);
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText(/按类型统计/)).toBeTruthy());
    // summary.by_type = { split: 3, delete: 2, speed: 5 }
    // ACTION_COLORS: split=#0a84ff, delete=#ff453a, speed=#ffd60a
    // jsdom 将 hex 规范化为 rgb 字符串
    const checks: Array<[string, string]> = [
      ["分割", "rgb(10, 132, 255)"],   // #0a84ff
      ["删除", "rgb(255, 69, 58)"],    // #ff453a
      ["调速", "rgb(255, 214, 10)"],   // #ffd60a
    ];
    for (const [label, color] of checks) {
      // 外层 span 直接包含 "类型: N次" 文本，其 firstElementChild 为色块
      const outer = screen.getByText(new RegExp(`${label}: \\d+次`));
      const colorSpan = outer.firstElementChild as HTMLElement;
      expect(colorSpan).toBeTruthy();
      expect(colorSpan.style.background).toBe(color);
    }
  });

  // 切片30 循环B 第五轮：命中检测容差 ±10px
  it("点击命中操作点(≤10px)显示 tooltip，偏离(>10px)清空 hoverAction", async () => {
    // timeline 3 个操作：t1=10:00:00 → x≈3, t2=10:01:00 → x≈160, t3=10:02:00 → x≈317
    // tlWidth=320, dotSize=6, span=120000ms
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      { id: 1, project_id: 5, action_type: "split", clip_id: 3, params_json: "{}", created_at: "2026-06-25T10:00:00Z" },
      { id: 2, project_id: 5, action_type: "delete", clip_id: 4, params_json: "{}", created_at: "2026-06-25T10:01:00Z" },
      { id: 3, project_id: 5, action_type: "speed", clip_id: 5, params_json: "{}", created_at: "2026-06-25T10:02:00Z" },
    ]);
    const { container } = render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    // 等待 canvas 渲染（timelineLoading false → drawTimeline 写入 ref）
    await waitFor(() => expect(container.querySelector("canvas")).toBeTruthy());
    const canvas = container.querySelector("canvas") as HTMLCanvasElement;
    // mock getBoundingClientRect：rect.width=320 与 tlWidth 一致，left=0
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 320, height: 60, right: 320, bottom: 60, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    // 等待 drawTimeline 执行（fillRect 被调用表示 valid 已写入 ref）
    await waitFor(() => expect(tlFillRectMock).toHaveBeenCalled());

    // 命中 t1（x=3，距离 0 ≤ 10）→ 显示 tooltip
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 3, clientY: 30 });
    await waitFor(() => expect(screen.getByText(/分割 #3/)).toBeTruthy());

    // 偏离点击 x=80（距 t1=77, 距 t2=80，均 > 10）→ tooltip 消失
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 80, clientY: 30 });
    await waitFor(() => expect(screen.queryByText(/分割 #3/)).toBeNull());
  });

  // 切片30 循环B 第五轮：tooltip 显示/隐藏（pointerLeave）
  it("tooltip 点击命中后显示，onPointerLeave 后消失", async () => {
    // 3 个操作让 span 非零，t1 落在 x≈3
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      { id: 1, project_id: 5, action_type: "split", clip_id: 3, params_json: "{}", created_at: "2026-06-25T10:00:00Z" },
      { id: 2, project_id: 5, action_type: "delete", clip_id: 4, params_json: "{}", created_at: "2026-06-25T10:01:00Z" },
    ]);
    const { container } = render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(container.querySelector("canvas")).toBeTruthy());
    const canvas = container.querySelector("canvas") as HTMLCanvasElement;
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 320, height: 60, right: 320, bottom: 60, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    await waitFor(() => expect(tlFillRectMock).toHaveBeenCalled());

    // 命中前无 tooltip
    expect(screen.queryByText(/分割 #3/)).toBeNull();
    // 点击命中 t1（x=3）→ tooltip 显示
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 3, clientY: 30 });
    await waitFor(() => expect(screen.getByText(/分割 #3/)).toBeTruthy());
    // pointerLeave → tooltip 消失
    fireEvent.pointerLeave(canvas);
    await waitFor(() => expect(screen.queryByText(/分割 #3/)).toBeNull());
  });

  // 切片30 循环B 第五轮：5 个时间刻度绘制
  it("时间轴 canvas 绘制至少 5 个时间刻度标签(0/25/50/75/100%)", async () => {
    // 2 个操作让 span > 0，触发 5 个刻度的 fillText 调用
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue(summary);
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      { id: 1, project_id: 5, action_type: "split", clip_id: 3, params_json: "{}", created_at: "2026-06-25T10:00:00Z" },
      { id: 2, project_id: 5, action_type: "delete", clip_id: 4, params_json: "{}", created_at: "2026-06-25T10:01:00Z" },
    ]);
    const { container } = render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(container.querySelector("canvas")).toBeTruthy());
    // 等待 drawTimeline 至少调用 5 次 fillText（5 个刻度标签）
    await waitFor(() => expect(tlFillTextMock.mock.calls.length).toBeGreaterThanOrEqual(5));
    expect(tlFillTextMock.mock.calls.length).toBeGreaterThanOrEqual(5);
  });

  // 切片30 循环B 第五轮：颜色图例覆盖 11 种 action_type
  it("按类型统计覆盖 11 种 action_type 色块颜色与 ACTION_COLORS 一致", async () => {
    // 包含全部 11 种 action_type，验证色块颜色映射完整
    const by_type: Record<string, number> = {
      split: 1, delete: 1, merge: 1, move: 1, duplicate: 1,
      transform: 1, speed: 1, volume: 1, freeze: 1, reverse: 1, batch_delete: 1,
    };
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      total: 11,
      by_type,
      top_actions: [],
    });
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([]);
    render(<ActionSummaryPanel projectId={5} onClose={() => {}} />);
    await waitFor(() => expect(screen.getByText(/按类型统计/)).toBeTruthy());

    // 11 种 action_type → 中文标签 + 色块颜色（与 ACTION_COLORS 一致）
    // jsdom 将 hex 规范化为 rgb 字符串
    const checks: Array<[string, string]> = [
      ["分割", "rgb(10, 132, 255)"],     // split #0a84ff
      ["删除", "rgb(255, 69, 58)"],      // delete #ff453a
      ["合并", "rgb(48, 209, 88)"],      // merge #30d158
      ["移动", "rgb(255, 149, 0)"],      // move #ff9500
      ["复制", "rgb(191, 90, 242)"],      // duplicate #bf5af2
      ["变换", "rgb(90, 200, 250)"],      // transform #5ac8fa
      ["调速", "rgb(255, 214, 10)"],      // speed #ffd60a
      ["音量", "rgb(255, 55, 95)"],        // volume #ff375f
      ["定格", "rgb(100, 210, 255)"],     // freeze #64d2ff
      ["倒放", "rgb(0, 135, 90)"],        // reverse #00875a
      ["批量删除", "rgb(160, 32, 32)"],   // batch_delete #a02020
    ];
    for (const [label, color] of checks) {
      // 用 ^ 锚定开头避免子串冲突（"删除" 不应匹配 "批量删除"）
      const outer = screen.getByText(new RegExp(`^${label}: \\d+次`));
      const colorSpan = outer.firstElementChild as HTMLElement;
      expect(colorSpan).toBeTruthy();
      expect(colorSpan.style.background).toBe(color);
    }
  });
});

// ---- 切片34 V25 M-3：ResizeObserver 特性检测守卫 ----
describe("ActionSummaryPanel ResizeObserver feature check (M-3)", () => {
  afterEach(() => {
    // 恢复 ResizeObserver，避免污染后续测试
    vi.unstubAllGlobals();
  });

  it("M-3: when ResizeObserver is undefined the panel does not crash", async () => {
    // 模拟旧 Android WebView 无 ResizeObserver：stub 为 undefined
    vi.stubGlobal("ResizeObserver", undefined);

    // 默认 mock 数据，避免加载失败干扰断言
    (api.getActionSummary as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      total: 0,
      by_type: {},
      top_actions: [],
    });
    (api.getAdoptionRate as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      total: 0, accepted: 0, rejected: 0, pending: 0, rate: 0,
    });
    (api.getActionTimeline as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([]);

    // 渲染不应抛错
    expect(() => {
      render(<ActionSummaryPanel projectId={1} onClose={() => {}} />);
    }).not.toThrow();

    // 等待数据加载完成，组件正常渲染关闭按钮
    await waitFor(() => expect(screen.getByText("关闭")).toBeInTheDocument());
    // 等待时间轴数据加载完毕，canvas 元素渲染出来（验证条件渲染块完整渲染）
    await waitFor(() => expect(screen.getByLabelText("操作时间轴，按时间排列的操作点，可点击查看详情")).toBeInTheDocument());
  });
});
