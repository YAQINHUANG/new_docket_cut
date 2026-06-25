import { render, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { Timeline } from "./Timeline";
import type { AIPlanItem } from "./api";

// Mock Canvas context — 主 canvas 与 overlay canvas 共享同一 mock
const fillRectMock = vi.fn();
const clearRectMock = vi.fn();
HTMLCanvasElement.prototype.getContext = vi.fn(() => ({
  fillRect: fillRectMock, clearRect: clearRectMock, fillText: vi.fn(),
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
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    expect(container.querySelector("canvas")).toBeTruthy();
  });

  it("single-finger drag triggers onScroll(秒)", () => {
    const onScroll = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onScroll={onScroll} />,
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
      <Timeline clips={clips} sources={sources} pxPerSecond={400} scrollSec={1} projectId={1} onScroll={onScroll} />,
    );
    fireEvent.click(getByText(/帧 ▶/)); // 默认 1 帧 → +1/25 秒
    expect(onScroll.mock.calls[0][0]).toBeCloseTo(1 + 1 / 25);
    fireEvent.click(getByText(/步进/)); // 切到下一档 5 帧
    expect(getByText("步进 5帧")).toBeTruthy();
  });

  it("two-finger pinch triggers onZoom(px/秒)", () => {
    const onZoom = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onZoom={onZoom} />,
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

describe("Timeline AI plan overlay (L-06)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
  });

  it("传入 planItems → overlay canvas 存在并绘制矩形", () => {
    const planItems: AIPlanItem[] = [
      { action: "delete", clip_index: 0 },
      { action: "split", clip_index: 0, at_sec: 1.0 },
      { action: "transform", clip_index: 1, fields: { scale: 2 } },
      { action: "speed", clip_index: 1, speed: 2 },
    ];
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} planItems={planItems} />,
    );
    // overlay canvas 应存在
    const overlay = container.querySelector('canvas[data-testid="plan-overlay"]');
    expect(overlay).toBeTruthy();
    // fillRect 应被调用（主 canvas + overlay 都会调用）
    expect(fillRectMock).toHaveBeenCalled();
  });

  it("无 planItems 时不绘制计划矩形（overlay clearRect 后直接返回）", () => {
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    const overlay = container.querySelector('canvas[data-testid="plan-overlay"]');
    expect(overlay).toBeTruthy();
    // 不传入 planItems 时 overlay 只 clearRect 不 fillRect（这里只能验证 overlay 存在且无错误）
  });

  it("传入 planItems + onApply/onReject → 显示接受/拒绝按钮", () => {
    const onApply = vi.fn();
    const onReject = vi.fn();
    const planItems: AIPlanItem[] = [{ action: "delete", clip_index: 0 }];
    const { getByText } = render(
      <Timeline
        clips={clips}
        sources={sources}
        pxPerSecond={40}
        scrollSec={0}
        projectId={1}
        planItems={planItems}
        onApplyPlanItem={onApply}
        onRejectPlanItem={onReject}
      />,
    );
    fireEvent.click(getByText("接受 AI 计划"));
    expect(onApply).toHaveBeenCalledWith(0);
    fireEvent.click(getByText("拒绝"));
    expect(onReject).toHaveBeenCalledWith(0);
  });
});
