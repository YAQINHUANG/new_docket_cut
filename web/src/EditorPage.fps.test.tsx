import { render, waitFor, fireEvent, screen, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

// 捕获子组件收到的 props，以断言 fps 来自源而非写死 30。
let timelineProps: { sources?: { fps?: number }[]; onScroll?: (sec: number) => void } | null = null;
let previewProps: { fps?: number } | null = null;
vi.mock("./Timeline", () => ({ Timeline: (p: { sources?: { fps?: number }[]; onScroll?: (sec: number) => void }) => { timelineProps = p; return null; } }));
vi.mock("./PreviewPlayer", () => ({ PreviewPlayer: (p: { fps?: number }) => { previewProps = p; return null; } }));
vi.mock("./SourceBrowser", () => ({ SourceBrowser: () => null }));
vi.mock("./SourceLibrary", () => ({ SourceLibrary: () => null }));
vi.mock("./ExportPage", () => ({ ExportPage: () => null }));

// 捕获 splitClip 调用参数(用于断言 at_frame 按源帧而非时间线帧计算)
// vi.mock 是 hoisted，必须用 vi.hoisted 声明 mock 变量才能在 factory 中引用
const { splitClipMock } = vi.hoisted(() => ({
  splitClipMock: vi.fn(() => Promise.resolve({ clips: [] })),
}));

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    getProject: vi.fn(() => Promise.resolve({ id: 1, name: "P", aspect: "16:9" })),
    listSources: vi.fn(() => Promise.resolve([
      { id: 10, status: "ready", proxy_path: "", duration_sec: 10, path: "/s/10.mp4", width: 1920, height: 1080, fps: 60 },
    ])),
    listClips: vi.fn(() => Promise.resolve({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 600 },
    ], can_undo: false, can_redo: false })),
    listMarkers: vi.fn(() => Promise.resolve([])),
    listKeyframes: vi.fn(() => Promise.resolve([])),
    splitClip: splitClipMock,
    health: vi.fn(() => Promise.resolve({ ok: true })), // 在线状态(M-1 离线只读检查需要)
    getStorage: vi.fn(() => Promise.resolve({ free_ratio: 0.5, low: false })),
  };
});

import { EditorPageWithClipboard as EditorPage } from "./EditorPage.test-support";

describe("EditorPage fps", () => {
  beforeEach(() => { timelineProps = null; previewProps = null; splitClipMock.mockClear(); });

  it("时间线与预览使用源真实 fps,而非写死 30(60fps 源)", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    // 预览拿到真实 fps；时间线改为按 sources(内含真实 fps)排布
    await waitFor(() => expect(previewProps?.fps).toBe(60));
    expect(timelineProps?.sources?.[0]?.fps).toBe(60);
  });

  it("H1: speed=2 片段在中线分割 → splitClip 收到的 at_frame 按源帧 1/2 处而非 1/4 处", async () => {
    // 重写 listClips mock 返回 speed=2 的片段
    const { listClips } = await import("./api");
    (listClips as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 600, speed: 2 },
    ], can_undo: false, can_redo: false });
    render(<EditorPage projectId={1} onBack={() => {}} />);
    // 等 PreviewPlayer 拿到 fps(说明 clips 已加载并完成首次渲染)
    await waitFor(() => expect(previewProps?.fps).toBe(60));
    // speed=2 时片段时间线时长 = (600-0)/60/2 = 5s；中线应在片段 1/2 处 = 2.5s
    // centerOffsetSec = 195/60 = 3.25s，故 scrollSec = 2.5 - 3.25 = -0.75
    act(() => { timelineProps?.onScroll?.(-0.75); });
    // 触发分割
    const splitBtn = await screen.findByText("分割");
    await act(async () => { fireEvent.click(splitBtn); });
    // 验证 at_frame = 2.5 * 2 * 60 = 300(源帧 1/2 处)，而非 2.5 * 60 = 150(1/4 处)
    await waitFor(() => expect(splitClipMock).toHaveBeenCalled());
    expect(splitClipMock).toHaveBeenCalledWith(1, 1, 300);
  });

  it("H1: speed=0.5 片段在中线分割 → at_frame 按源帧 1/2 处", async () => {
    const { listClips } = await import("./api");
    (listClips as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 600, speed: 0.5 },
    ], can_undo: false, can_redo: false });
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(previewProps?.fps).toBe(60));
    // speed=0.5 时片段时间线时长 = 10/0.5 = 20s；中线 = 10s
    // centerOffsetSec = 195/60 = 3.25s，故 scrollSec = 10 - 3.25 = 6.75
    act(() => { timelineProps?.onScroll?.(6.75); });
    const splitBtn = await screen.findByText("分割");
    await act(async () => { fireEvent.click(splitBtn); });
    // at_frame = offsetSec * speed * fps = 10 * 0.5 * 60 = 300(源帧 1/2 处)
    await waitFor(() => expect(splitClipMock).toHaveBeenCalled());
    expect(splitClipMock).toHaveBeenCalledWith(1, 1, 300);
  });

  it("H1: speed=1 片段在中线分割 → at_frame 按源帧 1/2 处", async () => {
    const { listClips } = await import("./api");
    (listClips as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 600, speed: 1 },
    ], can_undo: false, can_redo: false });
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(previewProps?.fps).toBe(60));
    // speed=1 时片段时间线时长 = 10s；中线 = 5s
    // scrollSec = 5 - 3.25 = 1.75
    act(() => { timelineProps?.onScroll?.(1.75); });
    const splitBtn = await screen.findByText("分割");
    await act(async () => { fireEvent.click(splitBtn); });
    // at_frame = 5 * 1 * 60 = 300(源帧 1/2 处)
    await waitFor(() => expect(splitClipMock).toHaveBeenCalled());
    expect(splitClipMock).toHaveBeenCalledWith(1, 1, 300);
  });

  it("H1: speed=4 片段在中线分割 → at_frame 按源帧 1/2 处", async () => {
    const { listClips } = await import("./api");
    (listClips as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 600, speed: 4 },
    ], can_undo: false, can_redo: false });
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(previewProps?.fps).toBe(60));
    // speed=4 时片段时间线时长 = 10/4 = 2.5s；中线 = 1.25s
    // scrollSec = 1.25 - 3.25 = -2
    act(() => { timelineProps?.onScroll?.(-2); });
    const splitBtn = await screen.findByText("分割");
    await act(async () => { fireEvent.click(splitBtn); });
    // at_frame = 1.25 * 4 * 60 = 300(源帧 1/2 处)
    await waitFor(() => expect(splitClipMock).toHaveBeenCalled());
    expect(splitClipMock).toHaveBeenCalledWith(1, 1, 300);
  });
});
