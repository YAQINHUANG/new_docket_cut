import { render, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { Timeline } from "./Timeline";

// Mock Canvas context
HTMLCanvasElement.prototype.getContext = vi.fn(() => ({
  fillRect: vi.fn(), clearRect: vi.fn(), fillText: vi.fn(),
  measureText: vi.fn(() => ({ width: 10 })),
  beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), fill: vi.fn(), stroke: vi.fn(), strokeRect: vi.fn(),
  setTransform: vi.fn(), scale: vi.fn(), translate: vi.fn(),
  drawImage: vi.fn(), save: vi.fn(), restore: vi.fn(), rect: vi.fn(), clip: vi.fn(),
  canvas: { width: 390, height: 200 },
  fillStyle: "", strokeStyle: "", lineWidth: 0,
  // @ts-ignore
  setLineDash: vi.fn(),
} as any));

const clips = [
  { id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 0 },
  { id: 2, source_id: 11, in_frame: 0, out_frame: 50, sort_order: 1 },
];
const sources = [
  { id: 10, status: "ready", proxy_path: "", duration_sec: 4, path: "", fps: 25 },
  { id: 11, status: "ready", proxy_path: "", duration_sec: 1, path: "", fps: 50 },
];

describe("Timeline", () => {
  it("renders canvas (秒基准)", () => {
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onSeek={() => {}} />,
    );
    expect(container.querySelector("canvas")).toBeTruthy();
  });

  it("single-finger drag triggers onScroll(秒)", () => {
    const onScroll = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onSeek={() => {}} onScroll={onScroll} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 120, clientY: 50 });
    expect(onScroll).toHaveBeenCalled();
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 120, clientY: 50 });
  });

  it("步进按钮按档位(帧)前进且可切换档位(issue3)", () => {
    const onScroll = vi.fn();
    // pxPerSecond=400 → 中线偏移≈0.49s；scrollSec=1 → 中线≈1.49s 落在 clip1(源 fps25)
    const { getByText } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={400} scrollSec={1} projectId={1} onSeek={() => {}} onScroll={onScroll} />,
    );
    fireEvent.click(getByText(/帧 ▶/)); // 默认 1 帧 → +1/25 秒
    expect(onScroll.mock.calls[0][0]).toBeCloseTo(1 + 1 / 25);
    fireEvent.click(getByText(/步进/)); // 切到下一档 5 帧
    expect(getByText("步进 5帧")).toBeTruthy();
  });

  it("two-finger pinch triggers onZoom(px/秒)", () => {
    const onZoom = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onSeek={() => {}} onZoom={onZoom} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 100, clientY: 50 });
    fireEvent.pointerDown(canvas, { pointerId: 2, clientX: 200, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 2, clientX: 300, clientY: 50 });
    expect(onZoom).toHaveBeenCalled();
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 100, clientY: 50 });
    fireEvent.pointerUp(canvas, { pointerId: 2, clientX: 300, clientY: 50 });
  });

  it("multi-select mode: clicking a clip calls onClipClick instead of onScroll", () => {
    const onClipClick = vi.fn();
    const onScroll = vi.fn();
    // pxPerSecond=40, scrollSec=0 → clip1 占 0..4s(100帧/25fps)，x=100 → 2.5s 落在 clip1
    const { container } = render(
      <Timeline
        clips={clips}
        sources={sources}
        pxPerSecond={40}
        scrollSec={0}
        projectId={1}
        onSeek={() => {}}
        onScroll={onScroll}
        multiSelectMode={true}
        selectedClipIds={new Set<number>()}
        onClipClick={onClipClick}
      />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 100, clientY: 50 });
    expect(onClipClick).toHaveBeenCalledWith(1);
    expect(onScroll).not.toHaveBeenCalled();
  });

  it("multi-select mode: clicking empty area does nothing", () => {
    const onClipClick = vi.fn();
    // clips 总时长 5s(4+1)，pxPerSecond=40 → 总宽 200px，x=350 超出所有片段
    const { container } = render(
      <Timeline
        clips={clips}
        sources={sources}
        pxPerSecond={40}
        scrollSec={0}
        projectId={1}
        onSeek={() => {}}
        multiSelectMode={true}
        selectedClipIds={new Set<number>()}
        onClipClick={onClipClick}
      />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 350, clientY: 50 });
    expect(onClipClick).not.toHaveBeenCalled();
  });
});
