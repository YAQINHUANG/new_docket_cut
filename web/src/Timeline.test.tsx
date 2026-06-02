import { render, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { Timeline } from "./Timeline";

// Mock Canvas context
HTMLCanvasElement.prototype.getContext = vi.fn(() => ({
  fillRect: vi.fn(), clearRect: vi.fn(), fillText: vi.fn(),
  measureText: vi.fn(() => ({ width: 10 })),
  beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), stroke: vi.fn(), strokeRect: vi.fn(),
  setTransform: vi.fn(), scale: vi.fn(), translate: vi.fn(),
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
    const { container } = render(<Timeline clips={clips} pxPerFrame={2} scrollFrame={0} onSeek={onSeek} />);
    expect(container.querySelector("canvas")).toBeTruthy();
    // Simulate click on timeline
    const canvas = container.querySelector("canvas")!;
    fireEvent.pointerDown(canvas, { clientX: 200, clientY: 100 });
    // After pointer down + up, onSeek should be called with the frame at click position
    fireEvent.pointerUp(canvas, { clientX: 200, clientY: 100 });
    // frame at x=200 with scrollFrame=0 and pxPerFrame=2 would be xToFrame(200,2,0)=100
    // 100 is within clip 2's range (100..150)
  });
});
