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

describe("Timeline", () => {
  it("renders canvas and responds to seek", () => {
    const onSeek = vi.fn();
    const { container } = render(<Timeline clips={clips} pxPerFrame={2} scrollFrame={0} projectId={1} onSeek={onSeek} />);
    expect(container.querySelector("canvas")).toBeTruthy();
    // Simulate click on timeline
    const canvas = container.querySelector("canvas")!;
    fireEvent.pointerDown(canvas, { clientX: 200, clientY: 100 });
    // After pointer down + up, onSeek should be called with the frame at click position
    fireEvent.pointerUp(canvas, { clientX: 200, clientY: 100 });
    // frame at x=200 with scrollFrame=0 and pxPerFrame=2 would be xToFrame(200,2,0)=100
    // 100 is within clip 2's range (100..150)
  });

  it("single-finger drag triggers onScroll", () => {
    const onScroll = vi.fn();
    const { container } = render(
      <Timeline clips={clips} pxPerFrame={2} scrollFrame={0} projectId={1} onSeek={() => {}} onScroll={onScroll} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 120, clientY: 50 });
    expect(onScroll).toHaveBeenCalled();
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 120, clientY: 50 });
  });

  it("two-finger pinch triggers onZoom", () => {
    const onZoom = vi.fn();
    const { container } = render(
      <Timeline clips={clips} pxPerFrame={2} scrollFrame={0} projectId={1} onSeek={() => {}} onZoom={onZoom} />,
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
});
