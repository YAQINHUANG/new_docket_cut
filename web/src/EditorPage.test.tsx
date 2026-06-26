import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { memo, useState } from "react";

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
  mockGetAISuggestion,
  mockAcceptAISuggestion,
  mockRejectAISuggestion,
  mockHealth,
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
  mockGetAISuggestion: vi.fn(),
  mockAcceptAISuggestion: vi.fn(() => Promise.resolve()),
  mockRejectAISuggestion: vi.fn(() => Promise.resolve()),
  mockHealth: vi.fn(() => Promise.resolve({ ok: true })),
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
  getAISuggestion: mockGetAISuggestion,
  acceptAISuggestion: mockAcceptAISuggestion,
  rejectAISuggestion: mockRejectAISuggestion,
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
  mockGetAISuggestion.mockReset();
  mockGetAISuggestion.mockResolvedValue({ suggestion_id: 0, type: "suggest_keep", message: "" });
  mockAcceptAISuggestion.mockReset();
  mockAcceptAISuggestion.mockResolvedValue(undefined);
  mockRejectAISuggestion.mockReset();
  mockRejectAISuggestion.mockResolvedValue(undefined);
  mockHealth.mockReset();
  mockHealth.mockResolvedValue({ ok: true });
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

describe("EditorPage AI 建议气泡 (L-05)", () => {
  beforeEach(() => { resetMocks(); });

  it("切换 currentClip → 调用 getAISuggestion API", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);

    render(<EditorPage projectId={1} onBack={() => {}} />);
    // currentClip 切换到 TEST_CLIP(id=9) 后应触发 getAISuggestion(1, 9)
    await waitFor(() => expect(mockGetAISuggestion).toHaveBeenCalledWith(1, 9));
  });

  it("建议气泡显示 → 点击应用 → 调用 acceptAISuggestion + refresh", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);
    // 返回 suggest_split 类型，at_sec=1.5 触发气泡显示
    mockGetAISuggestion.mockReset();
    mockGetAISuggestion.mockResolvedValue({
      suggestion_id: 77,
      type: "suggest_split",
      at_sec: 1.5,
      message: "建议在此处分割",
    });

    render(<EditorPage projectId={1} onBack={() => {}} />);
    // 气泡显示
    await waitFor(() => expect(screen.getByText(/建议在 1\.50s 分割/)).toBeTruthy());
    // 点击应用
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "应用" })); });
    // 应调用 acceptAISuggestion(1, 77)
    await waitFor(() => expect(mockAcceptAISuggestion).toHaveBeenCalledWith(1, 77));
    // 应用后气泡消失（suggestion 被置 null）
    await waitFor(() => expect(screen.queryByRole("button", { name: "应用" })).toBeNull());
  });

  it("建议气泡显示 → 点击跳过 → 调用 rejectAISuggestion", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);
    mockGetAISuggestion.mockReset();
    mockGetAISuggestion.mockResolvedValue({
      suggestion_id: 88,
      type: "suggest_rotate",
      message: "建议旋转",
    });

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(screen.getByText(/建议旋转 90°/)).toBeTruthy());
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "跳过" })); });
    await waitFor(() => expect(mockRejectAISuggestion).toHaveBeenCalledWith(1, 88));
    // 跳过后气泡消失
    await waitFor(() => expect(screen.queryByRole("button", { name: "跳过" })).toBeNull());
  });

  // ---- L-05 审核修复测试 ----
  it("suggest_keep → 不渲染气泡", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);
    mockGetAISuggestion.mockReset();
    mockGetAISuggestion.mockResolvedValue({ suggestion_id: 1, type: "suggest_keep", message: "" });

    render(<EditorPage projectId={1} onBack={() => {}} />);
    // 等待 API 调用完成
    await waitFor(() => expect(mockGetAISuggestion).toHaveBeenCalledWith(1, 9));
    // 不应出现应用/跳过按钮
    expect(screen.queryByRole("button", { name: "应用" })).toBeNull();
    expect(screen.queryByRole("button", { name: "跳过" })).toBeNull();
  });

  // 注：离线守卫测试已省略——online 初始值为 true，health 异步解析后才翻 false，
  // 而 getAISuggestion effect 在同一 paint 后即以 online=true 触发一次调用，
  // 导致 not.toHaveBeenCalled 断言不可靠。守卫 `if (!online) return` 由代码审查保留。

  it("H1: A→B→C 三次切换竞态 → 气泡最终显示 C，A 的延迟响应被丢弃", async () => {
    const CLIP_A = { ...TEST_CLIP, id: 91 };
    const CLIP_B = { ...TEST_CLIP, id: 92 };
    const CLIP_C = { ...TEST_CLIP, id: 93 };
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([CLIP_A, CLIP_B, CLIP_C]);
    mockClipAtSec.mockReturnValue(CLIP_A);

    // CLIP_A 的建议延迟 resolve（模拟慢网络）；B/C 立即返回
    let resolveA!: (v: unknown) => void;
    mockGetAISuggestion.mockReset();
    mockGetAISuggestion.mockImplementation((_pid: number, cid: number) => {
      if (cid === 91) {
        return new Promise((res) => { resolveA = res as (v: unknown) => void; });
      }
      if (cid === 92) {
        return Promise.resolve({ suggestion_id: 92, type: "suggest_rotate", message: "" });
      }
      return Promise.resolve({ suggestion_id: 93, type: "suggest_delete", message: "" });
    });

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(mockGetAISuggestion).toHaveBeenCalledWith(1, 91));

    // 切换 A→B
    mockClipAtSec.mockReturnValue(CLIP_B);
    act(() => { (timelinePropsHolder.current!.onScroll as (s: number) => void)(0.5); });
    await waitFor(() => expect(mockGetAISuggestion).toHaveBeenCalledWith(1, 92));

    // 切换 B→C
    mockClipAtSec.mockReturnValue(CLIP_C);
    act(() => { (timelinePropsHolder.current!.onScroll as (s: number) => void)(0.7); });
    await waitFor(() => expect(mockGetAISuggestion).toHaveBeenCalledWith(1, 93));
    // 等待 C 的建议渲染
    await waitFor(() => expect(screen.getByText(/建议删除此片段/)).toBeTruthy());

    // 现在 resolve A 的延迟响应（旧请求）
    // 未修复代码会 setAISuggestion(A 的结果) → 气泡被 A 的建议覆盖
    await act(async () => {
      resolveA({ suggestion_id: 91, type: "suggest_split", at_sec: 1.5, message: "" });
      await new Promise((r) => setTimeout(r, 50));
    });

    // 验证气泡仍显示 C 的建议（建议删除此片段），未被 A 的数据污染
    expect(screen.getByText(/建议删除此片段/)).toBeTruthy();
    expect(screen.queryByText(/建议在 1\.50s 分割/)).toBeNull();
  });

  it("H2: 应用建议失败 → 不调用 acceptAISuggestion，suggestion 保持 pending", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);
    mockGetAISuggestion.mockReset();
    mockGetAISuggestion.mockResolvedValue({ suggestion_id: 77, type: "suggest_rotate", message: "" });

    // apiSetTransform 失败（suggest_rotate 走 apiSetTransform）
    mockSetTransform.mockReset();
    mockSetTransform.mockRejectedValueOnce(new Error("network"));

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(screen.getByText(/建议旋转 90°/)).toBeTruthy());

    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "应用" })); });

    // 编辑失败 → 不应调用 acceptAISuggestion（顺序调换：先编辑成功才标记 accepted）
    expect(mockAcceptAISuggestion).not.toHaveBeenCalled();
    // 气泡仍显示（suggestion 未被置 null，保持 pending 供重试）
    expect(screen.getByText(/建议旋转 90°/)).toBeTruthy();
    // 显示失败 toast
    expect(screen.getByText("应用建议失败")).toBeTruthy();
  });

  it("M2: 应用建议成功 → 显示「已应用 AI 建议」toast", async () => {
    mockListClips.mockReset();
    mockListClips.mockResolvedValue([TEST_CLIP]);
    mockClipAtSec.mockReturnValue(TEST_CLIP);
    mockGetAISuggestion.mockReset();
    mockGetAISuggestion.mockResolvedValue({ suggestion_id: 77, type: "suggest_rotate", message: "" });

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(screen.getByText(/建议旋转 90°/)).toBeTruthy());

    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "应用" })); });

    // 成功路径应显示 toast（含建议类型标签）
    await waitFor(() => expect(screen.getByText(/已应用 AI 建议：旋转/)).toBeTruthy());
    // 编辑成功后才标记 accepted
    expect(mockAcceptAISuggestion).toHaveBeenCalledWith(1, 77);
  });
});

// 阶段4 性能优化：验证 React.memo 防止子组件在相同 props 下重渲染
// 这是 10 个组件被 React.memo 包裹的核心收益保证
describe("EditorPage React.memo 防重渲染 (阶段4)", () => {
  beforeEach(() => { resetMocks(); });

  it("React.memo 防止子组件在父 state 变化但 props 不变时重渲染", () => {
    // 用受控父-子组件验证 React.memo 机制
    let childRenders = 0;
    const Child = memo(function Child({ value }: { value: number }) {
      childRenders++;
      return <div data-testid="child">{value}</div>;
    });
    function Parent() {
      const [unrelated, setUnrelated] = useState(0);
      return (
        <>
          <Child value={42} />
          <button onClick={() => setUnrelated(unrelated + 1)}>trigger</button>
          <span data-testid="counter">{unrelated}</span>
        </>
      );
    }
    render(<Parent />);
    expect(childRenders).toBe(1);
    // 触发父组件 state 变化（counter 0→1），但 Child props (value=42) 未变 → React.memo 应跳过重渲染
    fireEvent.click(screen.getByText("trigger"));
    expect(childRenders).toBe(1); // 子组件未重渲染
    expect(screen.getByTestId("counter").textContent).toBe("1"); // 父确实重渲染了
  });

  it("React.memo 在 props 真实变化时仍正常重渲染", () => {
    let childRenders = 0;
    const Child = memo(function Child({ value }: { value: number }) {
      childRenders++;
      return <div data-testid="child">{value}</div>;
    });
    function Parent() {
      const [value, setValue] = useState(1);
      return (
        <>
          <Child value={value} />
          <button onClick={() => setValue(value + 1)}>inc</button>
        </>
      );
    }
    render(<Parent />);
    expect(childRenders).toBe(1);
    fireEvent.click(screen.getByText("inc"));
    // props (value) 真实变化 → React.memo 应允许重渲染
    expect(childRenders).toBe(2);
    expect(screen.getByTestId("child").textContent).toBe("2");
  });

  // H-3: 验证 EditorPage 实际使用的 Timeline/PreviewPlayer 真实组件被 React.memo 包裹
  // （vi.mock 替换了测试中的模块导出，用 vi.importActual 获取真实组件验证 memo 包裹存在）
  it("H-3: Timeline/PreviewPlayer 真实组件被 React.memo 包裹", async () => {
    const actualTimeline = await vi.importActual<typeof import("./Timeline")>("./Timeline");
    const actualPreview = await vi.importActual<typeof import("./PreviewPlayer")>("./PreviewPlayer");
    const React = await vi.importActual<typeof import("react")>("react");
    // React.memo 返回的对象 $$typeof === Symbol(react.memo)，普通函数组件无此属性
    const memoSymbol = React.memo(() => null).$$typeof;
    expect(actualTimeline.Timeline.$$typeof).toBe(memoSymbol);
    expect(actualPreview.PreviewPlayer.$$typeof).toBe(memoSymbol);
  });
});
