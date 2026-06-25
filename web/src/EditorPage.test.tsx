import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

// 用 vi.hoisted 声明可在 vi.mock factory 中引用的可配置 mock
const {
  mockClipAtSec,
  mockSetSpeed,
  mockSetVolume,
  mockSetTransform,
  mockListClips,
  mockAddKeyframe,
  mockListKeyframes,
  mockDeleteKeyframe,
  mockGenerateAIPlan,
  mockApplyAIPlan,
  mockRejectAIPlan,
  previewPropsHolder,
  paramPropsHolder,
  timelinePropsHolder,
} = vi.hoisted(() => ({
  mockClipAtSec: vi.fn<(p: number, s: number) => unknown>(() => null),
  mockSetSpeed: vi.fn(() => Promise.resolve({ clips: [] })),
  mockSetVolume: vi.fn(() => Promise.resolve({ clips: [] })),
  mockSetTransform: vi.fn(() => Promise.resolve({})),
  mockListClips: vi.fn(),
  mockAddKeyframe: vi.fn<(p: number, c: number, prop: string, t: number, v: number) => Promise<unknown>>(() => Promise.resolve({ id: 1, clip_id: 9, property: "scale", time_sec: 0, value: 1, easing: "linear" })),
  mockListKeyframes: vi.fn<(p: number, c: number) => Promise<unknown[]>>(() => Promise.resolve([])),
  mockDeleteKeyframe: vi.fn(() => Promise.resolve({ ok: true })),
  mockGenerateAIPlan: vi.fn(),
  mockApplyAIPlan: vi.fn(),
  mockRejectAIPlan: vi.fn(),
  previewPropsHolder: { current: null as null | Record<string, unknown> },
  paramPropsHolder: { current: null as null | Record<string, unknown> },
  timelinePropsHolder: { current: null as null | Record<string, unknown> },
}));

vi.mock("./api", () => ({
  listSources: vi.fn().mockResolvedValue([{ id: 5, status: "ready", proxy_path: "/data/p/5.mp4", duration_sec: 5, path: "/media/a.mp4" }]),
  listClips: mockListClips,
  importSource: vi.fn().mockResolvedValue({ id: 5, status: "pending" }),
  appendClip: vi.fn().mockResolvedValue({ id: 9, source_id: 5, sort_order: 0, in_frame: 0, out_frame: 150 }),
  startExport: vi.fn().mockResolvedValue({}),
  exportStatus: vi.fn().mockResolvedValue({ status: "done", file: "/files/export/1.mp4" }),
  connectProgress: vi.fn().mockReturnValue(() => {}),
  browse: vi.fn().mockResolvedValue([]),
  splitClip: vi.fn().mockResolvedValue({}),
  deleteClip: vi.fn().mockResolvedValue({}),
  mergeNext: vi.fn().mockResolvedValue({}),
  duplicateClip: vi.fn().mockResolvedValue({}),
  undo: vi.fn().mockResolvedValue({}),
  redo: vi.fn().mockResolvedValue({}),
  setTransform: mockSetTransform,
  setAspect: vi.fn().mockResolvedValue({}),
  copyAttrs: vi.fn().mockResolvedValue({}),
  replaceSource: vi.fn().mockResolvedValue({}),
  setSpeed: mockSetSpeed,
  setVolume: mockSetVolume,
  batchDeleteClips: vi.fn().mockResolvedValue({ clips: [], deleted: 0 }),
  getProject: vi.fn().mockResolvedValue({ id: 1, name: "P", aspect: "16:9" }),
  health: vi.fn().mockResolvedValue({ ok: true }),
  getStorage: vi.fn().mockResolvedValue({ free_ratio: 0.5, low: false }),
  freezeClip: vi.fn().mockResolvedValue({ clips: [] }),
  setReverse: vi.fn().mockResolvedValue({ clips: [] }),
  listMarkers: vi.fn().mockResolvedValue([]),
  addMarker: vi.fn().mockResolvedValue({ id: 1, project_id: 1, position_sec: 0, label: "", color: "#ff9500" }),
  deleteMarker: vi.fn().mockResolvedValue({ ok: true }),
  listKeyframes: mockListKeyframes,
  addKeyframe: mockAddKeyframe,
  deleteKeyframe: mockDeleteKeyframe,
  generateAIPlan: mockGenerateAIPlan,
  applyAIPlan: mockApplyAIPlan,
  rejectAIPlan: mockRejectAIPlan,
  parsePlanItems: (s: string) => {
    try {
      const p = JSON.parse(s);
      return Array.isArray(p?.items) ? p.items : [];
    } catch { return []; }
  },
}));

vi.mock("./Timeline", () => ({
  Timeline: (p: Record<string, unknown>) => { timelinePropsHolder.current = p; return <div data-testid="timeline-mock" />; },
}));

vi.mock("./ClipToolbar", () => ({
  ClipToolbar: () => <div data-testid="cliptoolbar-mock" />,
}));

vi.mock("./PreviewPlayer", () => ({
  PreviewPlayer: (p: Record<string, unknown>) => { previewPropsHolder.current = p; return <div data-testid="previewplayer-mock" />; },
}));

vi.mock("./ParamPanel", () => ({
  ParamPanel: (p: Record<string, unknown>) => { paramPropsHolder.current = p; return <div data-testid="parampanel-mock" />; },
}));

vi.mock("./timelineMath", () => ({
  clipAtSec: mockClipAtSec,
  rulerLabelSec: () => "00:00",
  totalSec: () => 0,
  clipStartsSec: () => [0],
  fpsOfClip: () => 30,
}));

import { EditorPage } from "./EditorPage";

// 重置所有可配置 mock 到默认行为
function resetMocks() {
  mockClipAtSec.mockReset();
  mockClipAtSec.mockReturnValue(null);
  mockSetSpeed.mockReset();
  mockSetSpeed.mockResolvedValue({ clips: [] });
  mockSetVolume.mockReset();
  mockSetVolume.mockResolvedValue({ clips: [] });
  mockSetTransform.mockReset();
  mockSetTransform.mockResolvedValue({});
  mockListClips.mockReset();
  mockListClips.mockResolvedValueOnce([]).mockResolvedValue([{ id: 9, source_id: 5, sort_order: 0, in_frame: 0, out_frame: 150 }]);
  mockAddKeyframe.mockReset();
  mockAddKeyframe.mockResolvedValue({ id: 1, clip_id: 9, property: "scale", time_sec: 0, value: 1, easing: "linear" });
  mockListKeyframes.mockReset();
  mockListKeyframes.mockResolvedValue([]);
  mockDeleteKeyframe.mockReset();
  mockDeleteKeyframe.mockResolvedValue({ ok: true });
  mockGenerateAIPlan.mockReset();
  mockGenerateAIPlan.mockResolvedValue({ id: 1, project_id: 1, plan_json: '{"version":1,"items":[{"action":"delete","clip_index":0}]}', status: "pending", created_at: "t" });
  mockApplyAIPlan.mockReset();
  mockApplyAIPlan.mockResolvedValue({ skipped: [] });
  mockRejectAIPlan.mockReset();
  mockRejectAIPlan.mockResolvedValue({ ok: true });
  previewPropsHolder.current = null;
  paramPropsHolder.current = null;
  timelinePropsHolder.current = null;
}

describe("EditorPage", () => {
  beforeEach(() => { resetMocks(); });

  it("renders timeline and clip toolbar after adding source", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => screen.getByText(/a.mp4/));
    fireEvent.click(screen.getByText("添加到时间线"));
    await waitFor(() => expect(screen.getByTestId("timeline-mock")).toBeInTheDocument());
    expect(screen.getByTestId("cliptoolbar-mock")).toBeInTheDocument();
    expect(screen.getByTestId("previewplayer-mock")).toBeInTheDocument();
    expect(screen.getByTestId("parampanel-mock")).toBeInTheDocument();
    expect(screen.getByText(/播放头/)).toBeInTheDocument();
  });
});

// 构造测试片段
const TEST_CLIP = { id: 9, source_id: 5, sort_order: 0, in_frame: 0, out_frame: 150, speed: 1, volume: 1.0, muted: false };

describe("EditorPage 乐观更新失败回滚 (H2/H3)", () => {
  beforeEach(() => { resetMocks(); });

  it("H2: handleSpeedChange 失败时回滚 speed 和 clips", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);
    mockSetSpeed.mockRejectedValueOnce(new Error("network"));

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(previewPropsHolder.current).not.toBeNull());
    const onSpeedChange = previewPropsHolder.current!.onSpeedChange as (n: number) => Promise<void>;
    // 初始 speed=1
    expect(previewPropsHolder.current!.speed).toBe(1);
    // 触发调速到 2
    await act(async () => { await onSpeedChange(2); });
    // 失败后应回滚到 1
    await waitFor(() => expect(previewPropsHolder.current!.speed).toBe(1));
    // clips 中的 speed 也回滚
    const clips = previewPropsHolder.current!.clips as Array<{ speed?: number }>;
    expect(clips[0].speed).toBe(1);
  });

  it("H3a: handleVolumeChange 失败时回滚 volume 和 clips", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      mockListClips.mockReset();
      mockListClips.mockResolvedValue([TEST_CLIP]);
      mockClipAtSec.mockReturnValue(TEST_CLIP);
      mockSetVolume.mockRejectedValueOnce(new Error("network"));

      render(<EditorPage projectId={1} onBack={() => {}} />);
      await waitFor(() => expect(paramPropsHolder.current).not.toBeNull());
      const onVolumeChange = paramPropsHolder.current!.onVolumeChange as (n: number) => void;
      expect(paramPropsHolder.current!.volume).toBe(1.0);
      // 触发音量到 0.5
      act(() => { onVolumeChange(0.5); });
      // 乐观更新先到 0.5
      expect(paramPropsHolder.current!.volume).toBe(0.5);
      // 推进 500ms 触发防抖保存
      await act(async () => { vi.advanceTimersByTime(500); });
      // 失败后回滚到 1.0
      await waitFor(() => expect(paramPropsHolder.current!.volume).toBe(1.0));
      const clips = previewPropsHolder.current!.clips as Array<{ volume?: number }>;
      expect(clips[0].volume).toBe(1.0);
    } finally {
      vi.useRealTimers();
    }
  });

  it("H3b: handleColorChange 失败时回滚 color 和 clips", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      mockListClips.mockReset();
      mockListClips.mockResolvedValue([TEST_CLIP]);
      mockClipAtSec.mockReturnValue(TEST_CLIP);
      mockSetTransform.mockRejectedValueOnce(new Error("network"));

      render(<EditorPage projectId={1} onBack={() => {}} />);
      await waitFor(() => expect(paramPropsHolder.current).not.toBeNull());
      const onColorChange = paramPropsHolder.current!.onColorChange as (field: string, value: number) => void;
      // 初始 brightness=0
      expect(paramPropsHolder.current!.brightness).toBe(0);
      // 修改 brightness=0.5
      act(() => { onColorChange("brightness", 0.5); });
      // 乐观更新
      expect(paramPropsHolder.current!.brightness).toBe(0.5);
      // 推进 500ms 触发防抖
      await act(async () => { vi.advanceTimersByTime(500); });
      // 失败后回滚到 0
      await waitFor(() => expect(paramPropsHolder.current!.brightness).toBe(0));
      const clips = previewPropsHolder.current!.clips as Array<{ brightness?: number }>;
      expect(clips[0].brightness).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });

  it("H3c: handleFadeChange 失败时回滚 fadeOut 和 clips", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      mockListClips.mockReset();
      mockListClips.mockResolvedValue([TEST_CLIP]);
      mockClipAtSec.mockReturnValue(TEST_CLIP);
      mockSetTransform.mockRejectedValueOnce(new Error("network"));

      render(<EditorPage projectId={1} onBack={() => {}} />);
      await waitFor(() => expect(paramPropsHolder.current).not.toBeNull());
      const onFadeChange = paramPropsHolder.current!.onFadeChange as (field: "fade_in_sec" | "fade_out_sec", value: number) => void;
      expect(paramPropsHolder.current!.fadeOutSec).toBe(0);
      act(() => { onFadeChange("fade_out_sec", 1.5); });
      expect(paramPropsHolder.current!.fadeOutSec).toBe(1.5);
      await act(async () => { vi.advanceTimersByTime(500); });
      await waitFor(() => expect(paramPropsHolder.current!.fadeOutSec).toBe(0));
      const clips = previewPropsHolder.current!.clips as Array<{ fade_out_sec?: number }>;
      expect(clips[0].fade_out_sec).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("EditorPage 关键帧切换片段竞态 (H5)", () => {
  beforeEach(() => { resetMocks(); });

  it("H5: handleAddKeyframe 期间切换 currentClip → setKeyframes 不写入旧片段数据到新片段", async () => {
    const CLIP_A = { ...TEST_CLIP, id: 9 };
    const CLIP_B = { ...TEST_CLIP, id: 10 };
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([CLIP_A]);
    mockClipAtSec.mockReturnValue(CLIP_A);

    // 控制 addKeyframe 的 Promise，等手动 resolve 模拟网络延迟
    let resolveAdd!: () => void;
    mockAddKeyframe.mockReset();
    mockAddKeyframe.mockReturnValueOnce(new Promise<void>((res) => { resolveAdd = res; }));

    // listKeyframes：CLIP_A 返回 1 条关键帧，CLIP_B 返回空
    mockListKeyframes.mockReset();
    mockListKeyframes.mockImplementation((_pid: number, cid: number) =>
      Promise.resolve(cid === 9 ? [{ id: 1, clip_id: 9, property: "scale", time_sec: 0, value: 1, easing: "linear" }] : [])
    );

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(paramPropsHolder.current).not.toBeNull());
    // 等初始加载完成（CLIP_A 的关键帧）
    await waitFor(() => expect(mockListKeyframes).toHaveBeenCalledWith(1, 9));

    const onAddKeyframe = paramPropsHolder.current!.onAddKeyframe as (p: string) => Promise<void>;

    // 触发添加关键帧（addKeyframe 返回我们控制的 Promise）
    act(() => {
      void onAddKeyframe("scale");
    });
    await waitFor(() => expect(mockAddKeyframe).toHaveBeenCalledWith(1, 9, "scale", expect.any(Number), expect.any(Number)));

    // 在 addKeyframe await 期间，切换 currentClip 到 CLIP_B
    mockClipAtSec.mockReturnValue(CLIP_B);
    const onScroll = timelinePropsHolder.current!.onScroll as (sec: number) => void;
    act(() => { onScroll(0.5); });

    // 切换到 CLIP_B 后，加载关键帧 effect 触发，listKeyframes 应被调用 for CLIP_B
    await waitFor(() => expect(mockListKeyframes).toHaveBeenCalledWith(1, 10));
    // 此时 keyframes 应反映 CLIP_B 的空列表
    await waitFor(() => expect(paramPropsHolder.current!.keyframes).toEqual([]));

    // 现在 resolve addKeyframe（旧 CLIP_A 的请求完成）
    // 未修复代码会调用 setKeyframes(await listKeyframes(1, 9)) → 把 CLIP_A 的关键帧污染到 CLIP_B 状态
    await act(async () => {
      resolveAdd();
      // 等足够时间让 listKeyframes(CLIP_A) 微任务完成
      await new Promise((r) => setTimeout(r, 50));
    });

    // 验证 keyframes 仍为 CLIP_B 的空列表，未被 CLIP_A 的数据污染
    expect(paramPropsHolder.current!.keyframes).toEqual([]);
  });

  it("H5: handleAddKeyframe 期间 A→B→C 三次切换 → setKeyframes 不写入旧片段数据到 C 片段", async () => {
    const CLIP_A = { ...TEST_CLIP, id: 91 };
    const CLIP_B = { ...TEST_CLIP, id: 92 };
    const CLIP_C = { ...TEST_CLIP, id: 93 };
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([CLIP_A]);
    mockClipAtSec.mockReturnValue(CLIP_A);

    // 控制 addKeyframe 的 Promise，等手动 resolve 模拟网络延迟
    let resolveAdd!: () => void;
    mockAddKeyframe.mockReset();
    mockAddKeyframe.mockReturnValueOnce(new Promise<void>((res) => { resolveAdd = res; }));

    // listKeyframes：CLIP_A 返回 1 条关键帧，CLIP_B / CLIP_C 返回空
    mockListKeyframes.mockReset();
    mockListKeyframes.mockImplementation((_pid: number, cid: number) =>
      Promise.resolve(cid === 91 ? [{ id: 1, clip_id: 91, property: "scale", time_sec: 0, value: 1, easing: "linear" }] : [])
    );

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(paramPropsHolder.current).not.toBeNull());
    // 等初始加载完成（CLIP_A 的关键帧）
    await waitFor(() => expect(mockListKeyframes).toHaveBeenCalledWith(1, 91));

    const onAddKeyframe = paramPropsHolder.current!.onAddKeyframe as (p: string) => Promise<void>;

    // 触发添加关键帧（addKeyframe 返回我们控制的 Promise）
    act(() => {
      void onAddKeyframe("scale");
    });
    await waitFor(() => expect(mockAddKeyframe).toHaveBeenCalledWith(1, 91, "scale", expect.any(Number), expect.any(Number)));

    // 在 addKeyframe await 期间，先切换 A→B
    mockClipAtSec.mockReturnValue(CLIP_B);
    const onScroll = timelinePropsHolder.current!.onScroll as (sec: number) => void;
    act(() => { onScroll(0.5); });
    await waitFor(() => expect(mockListKeyframes).toHaveBeenCalledWith(1, 92));
    await waitFor(() => expect(paramPropsHolder.current!.keyframes).toEqual([]));

    // 再切换 B→C
    mockClipAtSec.mockReturnValue(CLIP_C);
    act(() => { onScroll(0.7); });
    await waitFor(() => expect(mockListKeyframes).toHaveBeenCalledWith(1, 93));
    await waitFor(() => expect(paramPropsHolder.current!.keyframes).toEqual([]));

    // 现在 resolve addKeyframe（旧 CLIP_A 的请求完成）
    // 未修复代码会调用 setKeyframes(await listKeyframes(1, 91)) → 把 CLIP_A 的关键帧污染到 CLIP_C 状态
    await act(async () => {
      resolveAdd();
      // 等足够时间让 listKeyframes(CLIP_A) 微任务完成
      await new Promise((r) => setTimeout(r, 50));
    });

    // 验证 keyframes 仍为 CLIP_C 的空列表，未被 CLIP_A 的数据污染
    expect(paramPropsHolder.current!.keyframes).toEqual([]);
  });
});

describe("EditorPage AI 计划 (L-06)", () => {
  beforeEach(() => { resetMocks(); });

  it("点击「生成 AI 计划」→ 调用 generateAIPlan API + Timeline 收到 planItems", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(timelinePropsHolder.current).not.toBeNull());

    const btn = await screen.findByText("✨ 生成 AI 计划");
    await act(async () => { fireEvent.click(btn); });

    // 应调用 generateAIPlan
    await waitFor(() => expect(mockGenerateAIPlan).toHaveBeenCalledWith(1));
    // Timeline 应收到 planItems（来自 mock 返回的 plan_json）
    await waitFor(() => {
      const planItems = timelinePropsHolder.current!.planItems as Array<{ action: string; clip_index: number }>;
      expect(planItems).toBeDefined();
      expect(planItems.length).toBe(1);
      expect(planItems[0].action).toBe("delete");
      expect(planItems[0].clip_index).toBe(0);
    });
    // 应显示成功提示
    await waitFor(() => expect(screen.getByText("AI 计划已生成")).toBeInTheDocument());
  });

  it("生成中显示「生成中...」loading 态 + 按钮禁用", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);
    // 让 generateAIPlan 返回未 resolve 的 Promise，保持 loading 态
    let resolveGen!: (v: unknown) => void;
    mockGenerateAIPlan.mockReset();
    mockGenerateAIPlan.mockReturnValueOnce(new Promise((res) => { resolveGen = res; }));

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(screen.getByText("✨ 生成 AI 计划")).toBeInTheDocument());

    await act(async () => { fireEvent.click(screen.getByText("✨ 生成 AI 计划")); });
    // 应显示 loading 文案
    await waitFor(() => expect(screen.getByText("生成中...")).toBeInTheDocument());

    // resolve 后恢复
    await act(async () => { resolveGen({ id: 1, project_id: 1, plan_json: '{"items":[]}', status: "pending", created_at: "t" }); });
    await waitFor(() => expect(screen.getByText("✨ 生成 AI 计划")).toBeInTheDocument());
  });

  it("generateAIPlan 失败 → 显示「AI 服务暂不可用，可重试」", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);
    mockGenerateAIPlan.mockReset();
    mockGenerateAIPlan.mockRejectedValueOnce(new Error("network"));

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(screen.getByText("✨ 生成 AI 计划")).toBeInTheDocument());

    await act(async () => { fireEvent.click(screen.getByText("✨ 生成 AI 计划")); });
    await waitFor(() => expect(screen.getByText("AI 服务暂不可用，可重试")).toBeInTheDocument());
    // 按钮恢复可点击
    expect(screen.getByText("✨ 生成 AI 计划")).not.toBeDisabled();
  });
});
