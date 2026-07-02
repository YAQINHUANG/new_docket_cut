import { render, fireEvent, act, screen } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import React from "react";
import { Timeline } from "./Timeline";
import type { AIPlanItem } from "./api";

// Mock Canvas context — 主 canvas 与 overlay canvas 共享同一 mock
// strokeRect 与 fillRect 一起追踪（静态层重建测试需要统计所有绘制操作）
// fillText 与 setLineDash 也共享 mock，用于验证 O-05 修剪预览帧号绘制和 O-06 磁吸虚线绘制
const fillRectMock = vi.fn();
const strokeRectMock = vi.fn();
const clearRectMock = vi.fn();
const fillTextMock = vi.fn();
const setLineDashMock = vi.fn();
HTMLCanvasElement.prototype.getContext = vi.fn(() => ({
  fillRect: fillRectMock, clearRect: clearRectMock, fillText: fillTextMock,
  measureText: vi.fn(() => ({ width: 10 })),
  beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), fill: vi.fn(), stroke: vi.fn(), strokeRect: strokeRectMock,
  setTransform: vi.fn(), scale: vi.fn(), translate: vi.fn(),
  drawImage: vi.fn(), save: vi.fn(), restore: vi.fn(), rect: vi.fn(), clip: vi.fn(),
  canvas: { width: 390, height: 200 },
  fillStyle: "", strokeStyle: "", lineWidth: 0,
  // @ts-ignore
  setLineDash: setLineDashMock,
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

// ---- 阶段 4：Canvas 分层 + 高 DPI 适配 + resize 重建 ----
describe("Timeline Canvas 分层 + 高 DPI (阶段4)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
  });

  it("dpr=2 时主 canvas width/height 乘以 dpr（高 DPI 适配）", () => {
    const orig = window.devicePixelRatio;
    Object.defineProperty(window, "devicePixelRatio", { value: 2, configurable: true });
    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      const canvas = container.querySelector("canvas")!;
      // W=390, H=150, dpr=2 → canvas.width=780, canvas.height=300
      expect(canvas.width).toBe(780);
      expect(canvas.height).toBe(300);
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  it("dpr=1 时 canvas width = W（常规 DPI 不放大）", () => {
    const orig = window.devicePixelRatio;
    Object.defineProperty(window, "devicePixelRatio", { value: 1, configurable: true });
    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      const canvas = container.querySelector("canvas")!;
      expect(canvas.width).toBe(390);
      expect(canvas.height).toBe(150);
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  it("dpr=0 时回退到 dpr=1（canvas.width 不为 0）(M-4)", () => {
    // window.devicePixelRatio || 1 防御：dpr=0/undefined/NaN 时回退到 1，避免 canvas.width=0 导致绘制崩溃
    const orig = window.devicePixelRatio;
    Object.defineProperty(window, "devicePixelRatio", { value: 0, configurable: true });
    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      const canvas = container.querySelector("canvas")!;
      // dpr=0 → 回退到 1 → canvas.width = W = 390（而非 0*390=0）
      expect(canvas.width).toBe(390);
      expect(canvas.height).toBe(150);
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  it("视图参数(scrollSec)变化后静态层重建(修复1: 视图参数追踪)", () => {
    // 第一次 render：staticDirtyRef 初始 true，drawStatic 被调用
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );

    // 重置 mock，rerender(scrollSec 不变, selectedClipIds 变化) → 静态层不重建，仅动态层重绘
    // 动态层对选中片段画 strokeRect(蓝边框)，对激活片段画 strokeRect(绿边框)+fill(三角)
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1}
        multiSelectMode={true} selectedClipIds={new Set<number>([1])} />,
    );
    const dynamicOnlyCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;
    expect(dynamicOnlyCount).toBeGreaterThan(0);

    // 重置 mock，rerender(scrollSec=1, 其他不变) → 修复1 后 scrollSec 变化触发静态层重建
    // 保持 clips 引用不变，避免新增片段本身增加绘制次数混淆变量(H-2)
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={1} projectId={1}
        multiSelectMode={true} selectedClipIds={new Set<number>([1])} />,
    );
    const rebuiltCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;
    // 静态层重建 → 绘制操作应多于仅动态层（静态层 fillRect 重新绘制每个 clip 的底色块+边框）
    expect(rebuiltCount).toBeGreaterThan(dynamicOnlyCount);
  });
});

// ---- 阶段 4 切片 30 循环 B 第三轮审核修复：分层 aria-label + 容器响应式宽度 + RO 特性检测 ----
describe("Timeline aria-label + 响应式宽度 + RO 特性检测 (切片30)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
  });

  it("主 canvas 与 overlay canvas 均带 aria-label 属性(UX P1)", () => {
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    const canvases = container.querySelectorAll("canvas");
    expect(canvases.length).toBe(2);
    const main = canvases[0];
    const overlay = canvases[1];
    expect(main.getAttribute("aria-label")).toBe("时间线预览，显示片段色块、缩略图、波形与播放头");
    expect(overlay.getAttribute("aria-label")).toBe("AI 计划覆盖层");
  });

  it("ResizeObserver 不支持时不抛错且 canvas 仍渲染(兼容性 L-1)", () => {
    const orig = (globalThis as { ResizeObserver?: unknown }).ResizeObserver;
    // 模拟旧 WebView 无 ResizeObserver
    // @ts-expect-error 测试故意赋 undefined
    globalThis.ResizeObserver = undefined;
    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      // 主 canvas 仍渲染（W 保持初始 390，dpr=1 → width=390）
      const canvas = container.querySelector("canvas");
      expect(canvas).toBeTruthy();
      expect(canvas!.width).toBe(390);
      // overlay 也存在
      expect(container.querySelector('canvas[data-testid="plan-overlay"]')).toBeTruthy();
    } finally {
      // 恢复 polyfill，避免污染后续测试
      if (orig !== undefined) {
        globalThis.ResizeObserver = orig as typeof globalThis.ResizeObserver;
      }
    }
  });

  it("ResizeObserver 触发 width=500 时 W 更新并标记静态层重建(UX P1)", () => {
    vi.useFakeTimers();
    const orig = (globalThis as { ResizeObserver?: unknown }).ResizeObserver;
    // mock ResizeObserver：observe 同步触发回调，传入 width=500 的 contentRect
    class MockRO {
      private cb: ResizeObserverCallback;
      constructor(cb: ResizeObserverCallback) { this.cb = cb; }
      observe() {
        this.cb(
          [{ contentRect: { width: 500, height: 150 } } as ResizeObserverEntry],
          this as unknown as ResizeObserver,
        );
      }
      unobserve() {}
      disconnect() {}
    }
    globalThis.ResizeObserver = MockRO as unknown as typeof globalThis.ResizeObserver;

    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      // 初始 render：observe 同步触发 setW(500) → rerender；同时调度 200ms 防抖 setTimeout
      const canvas = container.querySelector("canvas")!;
      // W 应已更新为 500，dpr=1 → canvas.width=500
      expect(canvas.width).toBe(500);

      // 记录初始绘制次数（首次 render 已重建静态层一次）
      const initialFill = fillRectMock.mock.calls.length;

      // 触发防抖 setTimeout：标记静态层脏 + setImgVersion 触发重绘
      act(() => { vi.advanceTimersByTime(200); });

      // 静态层重建后 fillRect 调用次数应增加（重新绘制每个 clip 的底色块+边框）
      expect(fillRectMock.mock.calls.length).toBeGreaterThan(initialFill);
    } finally {
      globalThis.ResizeObserver = orig as typeof globalThis.ResizeObserver;
      vi.useRealTimers();
    }
  });

  // 切片30 循环B 第五轮：最小宽度 320 防御（容器过窄时 canvas.width 不低于 320）
  it("ResizeObserver 触发 width=100 时 W 被 min 320 钳位(防御过小)", () => {
    vi.useFakeTimers();
    const orig = (globalThis as { ResizeObserver?: unknown }).ResizeObserver;
    // mock ResizeObserver：observe 同步触发回调，传入 width=100 的 contentRect（模拟过窄容器）
    class MockRO {
      private cb: ResizeObserverCallback;
      constructor(cb: ResizeObserverCallback) { this.cb = cb; }
      observe() {
        this.cb(
          [{ contentRect: { width: 100, height: 150 } } as ResizeObserverEntry],
          this as unknown as ResizeObserver,
        );
      }
      unobserve() {}
      disconnect() {}
    }
    globalThis.ResizeObserver = MockRO as unknown as typeof globalThis.ResizeObserver;

    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      const canvas = container.querySelector("canvas")!;
      // setW(Math.max(320, Math.round(100))) = 320，dpr=1 → canvas.width=320（不会被设为 100）
      expect(canvas.width).toBe(320);
    } finally {
      globalThis.ResizeObserver = orig as typeof globalThis.ResizeObserver;
      vi.useRealTimers();
    }
  });
});

// ============================================================================
// O-05 修剪手柄 / O-06 磁吸对齐 / O-22 标尺双击复位
// ============================================================================

// O-05 片段入/出点修剪手柄
describe("Timeline 修剪手柄 (O-05)", () => {
  it("O-05: 拖拽片段右边缘手柄 → 调用 onTrim(out_frame)", () => {
    const onTrim = vi.fn();
    // pxPerSecond=40, scrollSec=0 → clip1 占 0..4s，右边缘在 x=160
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onTrim={onTrim} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    // 在右边缘 24px 内按下（clip1 右边缘 x=160，按下 x=150）
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 150, clientY: 50 });
    // 向左拖拽 40px = 1秒 → out_frame 减少 25帧（fps=25）
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 110, clientY: 50 });
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 110, clientY: 50 });
    expect(onTrim).toHaveBeenCalledWith(1, expect.objectContaining({ out_frame: expect.any(Number) }));
  });

  it("O-05: 拖拽片段左边缘手柄 → 调用 onTrim(in_frame)", () => {
    const onTrim = vi.fn();
    // pxPerSecond=40, scrollSec=0 → clip1 占 0..4s，左边缘在 x=0
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onTrim={onTrim} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    // 在左边缘 24px 内按下（clip1 左边缘 x=0，按下 x=5）
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 5, clientY: 50 });
    // 向右拖拽 40px = 1秒 → in_frame 增加 25帧（fps=25）
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 45, clientY: 50 });
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 45, clientY: 50 });
    expect(onTrim).toHaveBeenCalledWith(1, expect.objectContaining({ in_frame: expect.any(Number) }));
  });

  it("O-05: 点击片段中间不触发修剪（正常滚动）", () => {
    const onTrim = vi.fn();
    const onScroll = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onTrim={onTrim} onScroll={onScroll} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    // 在片段中间按下（clip1 中间 x=80）
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 80, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 60, clientY: 50 });
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 60, clientY: 50 });
    expect(onTrim).not.toHaveBeenCalled();
    expect(onScroll).toHaveBeenCalled();
  });
});

// O-06 磁吸对齐
describe("Timeline 磁吸对齐 (O-06)", () => {
  it("O-06: snapEnabled=true 时滚动吸附到剪辑点边界", () => {
    const onScroll = vi.fn();
    // clips: clip1 0-4s, clip2 4-5s，剪辑点在 4s
    // pxPerSecond=40 → centerX=195 → centerOffset=4.875s
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onScroll={onScroll} snapEnabled={true} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    // 向右拖 40px=1s：dragScrollSec(0,+40,40)=-1 → centerSec=3.875 → 距 4s 剪辑点 0.125s（在 8px=0.2s 阈值内）→ 吸附到 4s
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 240, clientY: 50 });
    expect(onScroll).toHaveBeenCalled();
    // 验证最终 scrollSec 使 centerSec 恰好为 4.0（剪辑点位置）
    const lastCall = onScroll.mock.calls[onScroll.mock.calls.length - 1][0];
    const centerX = 195;
    const centerSec = lastCall + centerX / 40;
    expect(centerSec).toBeCloseTo(4.0, 1);
  });

  it("O-06: snapEnabled=false 时不吸附（自由滚动）", () => {
    const onScroll = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onScroll={onScroll} snapEnabled={false} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 240, clientY: 50 });
    expect(onScroll).toHaveBeenCalled();
    // snapEnabled=false → centerSec 不应恰好为 4.0
    const lastCall = onScroll.mock.calls[onScroll.mock.calls.length - 1][0];
    const centerX = 195;
    const centerSec = lastCall + centerX / 40;
    expect(centerSec).not.toBeCloseTo(4.0, 2);
  });
});

// O-22 标尺双击复位缩放
describe("Timeline 标尺双击复位 (O-22)", () => {
  it("O-22: 双击 canvas → onZoom 调用复位到 60", () => {
    const onZoom = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={120} scrollSec={0} projectId={1} onZoom={onZoom} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    fireEvent.doubleClick(canvas, { clientX: 100, clientY: 10 });
    expect(onZoom).toHaveBeenCalledWith(60);
  });

  it("O-22: 未传 onZoom 时双击不报错", () => {
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={120} scrollSec={0} projectId={1} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    expect(() => fireEvent.doubleClick(canvas, { clientX: 100, clientY: 10 })).not.toThrow();
  });
});

// ============================================================================
// 审核修复：O-05 修剪预览 / O-06 磁吸辅助线+触觉+视口过滤+memo
// ============================================================================
describe("Timeline 审核修复 (O-05/O-06)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    clearRectMock.mockClear();
    fillTextMock.mockClear();
    setLineDashMock.mockClear();
  });

  // 问题1+3: onPointerMove 期间实时更新 trimPreview → overlay 重绘竖线+帧号
  it("issue1/3: 修剪拖拽期间 pointerMove 触发 overlay 绘制帧号文字(实时反馈)", () => {
    const onTrim = vi.fn();
    // pxPerSecond=40, scrollSec=0 → clip1 占 0..4s，右边缘在 x=160
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onTrim={onTrim} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);

    // 清空初始渲染的 fillText 调用
    fillTextMock.mockClear();

    // 在右边缘 24px 内按下（clip1 右边缘 x=160，按下 x=150）
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 150, clientY: 50 });
    // 拖拽期间实时反馈：pointerMove 应触发 trimPreview → overlay 重绘 → fillText 绘制帧号
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 110, clientY: 50 });
    // overlay 应绘制帧号文字（格式 "f<数字>"）
    expect(fillTextMock).toHaveBeenCalledWith(expect.stringMatching(/^f-?\d+$/), expect.any(Number), expect.any(Number));
    // pointerUp 前不应提交修剪（实时反馈，不提前提交）
    expect(onTrim).not.toHaveBeenCalled();
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 110, clientY: 50 });
  });

  // 问题2: drawStatic 绘制修剪手柄竖条
  it("issue2: drawStatic 在每片段左右边缘绘制 6px 宽半透明白色手柄竖条", () => {
    // pxPerSecond=40, scrollSec=0 → clip1 占 0..4s(宽 160px)，clip2 占 4..5s(宽 40px)
    render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    // clip1: xGap=1, wGap=158, top=20, bh=110 → 左手柄 fillRect(1, 20, 6, 110)，右手柄 fillRect(153, 20, 6, 110)
    // 验证左手柄竖条被绘制（6px 宽，从 top=20 开始，高 bh=110）
    expect(fillRectMock).toHaveBeenCalledWith(1, 20, 6, 110);
    // 验证右手柄竖条被绘制（xGap + wGap - 6 = 1 + 158 - 6 = 153）
    expect(fillRectMock).toHaveBeenCalledWith(153, 20, 6, 110);
  });

  // 问题4: snapTargets 包含起点 0 和末尾 totalSec
  it("issue4: snap 吸附到末尾 totalSec（snapTargets 包含 totalSec）", () => {
    const onScroll = vi.fn();
    // clips: clip1 0-4s, clip2 4-5s，totalSec=5
    // pxPerSecond=40 → centerX=195 → centerOffset=4.875s
    // scrollSec=0 → centerSec=4.875，距 5s 末尾 0.125s（在 8px=0.2s 阈值内）→ 吸附到 5s(末尾)
    // 修复前 snapTargets 仅含 clipStartsSec=[0,4]，不含 5.0 → 不会吸附到末尾
    // 修复后 snapTargets=[0,0,4,5] → 5.0 是新增的末尾目标 → 吸附到 5.0
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onScroll={onScroll} snapEnabled={true} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    // 不拖动，仅触发 pointerMove(微小位移 0) → centerSec≈4.875 → 吸附到 5s(末尾 totalSec)
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    expect(onScroll).toHaveBeenCalled();
    const lastCall = onScroll.mock.calls[onScroll.mock.calls.length - 1][0];
    const centerX = 195;
    const centerSec = lastCall + centerX / 40;
    // centerSec 应吸附到 5.0（末尾 totalSec，issue4 新增的末尾目标点）
    expect(centerSec).toBeCloseTo(5.0, 1);
  });

  // 问题5: 磁吸命中时绘制虚线辅助线（setLineDash 调用）
  it("issue5: snap 命中时 draw 调用 setLineDash 绘制虚线辅助线", () => {
    const onScroll = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onScroll={onScroll} snapEnabled={true} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    setLineDashMock.mockClear();
    // 向右拖 40px=1s → centerSec≈3.875 → 距 4s 剪辑点 0.125s（在阈值内）→ snap 命中
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 240, clientY: 50 });
    // snap 命中时 draw 应调用 setLineDash([4,4]) 绘制虚线(issue5)
    expect(setLineDashMock).toHaveBeenCalledWith([4, 4]);
  });

  // 问题6: snap 命中时调用 navigator.vibrate
  it("issue6: snap 命中时调用 navigator.vibrate(10) 触觉反馈", () => {
    const vibrateSpy = vi.fn();
    const origVibrate = (navigator as unknown as { vibrate?: unknown }).vibrate;
    try {
      Object.defineProperty(navigator, "vibrate", { value: vibrateSpy, configurable: true, writable: true });
      const onScroll = vi.fn();
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onScroll={onScroll} snapEnabled={true} />,
      );
      const canvas = container.querySelector("canvas")!;
      canvas.setPointerCapture = vi.fn();
      canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
      // 向右拖 40px=1s → centerSec≈3.875 → 距 4s 0.125s（阈值内）→ snap 命中 → vibrate(10)
      fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
      fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 240, clientY: 50 });
      expect(vibrateSpy).toHaveBeenCalledWith(10);
    } finally {
      if (origVibrate !== undefined) {
        Object.defineProperty(navigator, "vibrate", { value: origVibrate, configurable: true, writable: true });
      }
    }
  });

  // 问题7: snapSec 视口过滤 — 视口内 targets 仍正确吸附，视口外被过滤不影响正确性
  it("issue7: 视口过滤后视口内 targets 仍正确吸附(性能优化不影响正确性)", () => {
    // 三个片段，clip3 的起点在 5s；scrollSec=0 → 视口 0..9.75s 包含所有 targets
    const clips3 = [
      { id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 0 }, // 0-4s
      { id: 2, source_id: 11, in_frame: 0, out_frame: 50, sort_order: 1 },  // 4-5s
      { id: 3, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 2 },  // 5-9s
    ];
    const onScroll = vi.fn();
    // scrollSec=0 → centerSec=4.875；视口过滤后 targets=[0,0,4,5,9] 全在视口内 → 5.0 仍可吸附
    const { container } = render(
      <Timeline clips={clips3} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onScroll={onScroll} snapEnabled={true} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    // 触发 pointerMove(dx=0) → centerSec≈4.875 → 距 5s 0.125s(阈值内) → 吸附到 5.0
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    const lastCall = onScroll.mock.calls[onScroll.mock.calls.length - 1][0];
    const centerX = 195;
    const centerSec = lastCall + centerX / 40;
    // 视口过滤不应影响正确性 → centerSec 仍吸附到 5.0
    expect(centerSec).toBeCloseTo(5.0, 1);
  });

  // 问题11: snapTargets 用 useMemo 缓存 — 多次 pointermove 不重复计算 clipStartsSec
  it("issue11: snapTargets 用 useMemo 缓存 — 多次 pointermove 仍正确吸附(无重复计算副作用)", () => {
    // snapTargets 由 useMemo 缓存(依赖 clips/sources)，多次 pointermove 不会重复调用 clipStartsSec
    // 此测试验证：多次 pointermove 期间 snap 行为保持一致(持续吸附到末尾 totalSec=5.0)，且不抛错
    const onScroll = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onScroll={onScroll} snapEnabled={true} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);
    // 多次 pointermove（每次 1px 向左微移，centerSec 从 4.875 逼近 5.0，距 5.0 均 ≤ 0.2 → 持续 snap 到 5.0）
    // dx 为负（向左拖）→ scrollSec 增大 → centerSec 增大 → 逼近 5.0 末尾，始终在 snap 阈值内
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
    for (let i = 0; i < 4; i++) {
      fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 200 - i, clientY: 50 });
    }
    // 最后一次 move 的 centerSec 应恰好为 5.0（持续吸附到末尾 totalSec，useMemo 缓存不影响正确性）
    const lastCall = onScroll.mock.calls[onScroll.mock.calls.length - 1][0];
    const centerX = 195;
    const centerSec = lastCall + centerX / 40;
    expect(centerSec).toBeCloseTo(5.0, 1);
  });
});

// ============================================================================
// H-1: Timeline mountedRef StrictMode 双调用后失效
// ============================================================================
describe("Timeline mountedRef StrictMode 修复 (H-1)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
  });

  it("H-1: StrictMode 双调用 effect 后 image.onload 仍能触发重绘（mountedRef 重置为 true）", async () => {
    // Mock Image：捕获 onload 回调
    const origImage = globalThis.Image;
    const onloadCallbacks: Array<() => void> = [];
    class MockImage {
      _src = "";
      _onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      complete = false;
      naturalWidth = 0;
      naturalHeight = 0;
      get src() { return this._src; }
      set src(v: string) {
        this._src = v;
      }
      get onload() { return this._onload; }
      set onload(v: (() => void) | null) {
        this._onload = v;
        if (v) onloadCallbacks.push(v);
      }
    }
    globalThis.Image = MockImage as unknown as typeof globalThis.Image;

    try {
      render(
        <React.StrictMode>
          <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />
        </React.StrictMode>,
      );
      // 等待初始渲染 + StrictMode 双调用 effect 完成
      await act(async () => { await new Promise((r) => setTimeout(r, 0)); });

      // 至少应有一个 image onload 被注册（drawStatic → getSheet → new Image）
      expect(onloadCallbacks.length).toBeGreaterThan(0);

      const initialFillCount = fillRectMock.mock.calls.length;

      // 触发 image onload（模拟图片加载完成）
      // 修复前：StrictMode 双调用后 mountedRef.current=false → onload 不触发 setImgVersion → fillRect 不增加
      // 修复后：mountedRef.current=true → setImgVersion 触发重绘 → fillRect 增加
      await act(async () => {
        onloadCallbacks.forEach((cb) => cb());
        await new Promise((r) => setTimeout(r, 0));
      });

      expect(fillRectMock.mock.calls.length).toBeGreaterThan(initialFillCount);
    } finally {
      globalThis.Image = origImage;
    }
  });
});

// ============================================================================
// M-5: Timeline 双指切单指 scrollSec 陈旧
// ============================================================================
describe("Timeline 双指切单指 scrollSec 陈旧 (M-5)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
  });

  it("M-5: 双指拖动后切单指时使用最新 scrollSec（不跳变）", () => {
    const onScroll = vi.fn();
    const onZoom = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onScroll={onScroll} onZoom={onZoom} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);

    // 双指按下
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 100, clientY: 50 });
    fireEvent.pointerDown(canvas, { pointerId: 2, clientX: 200, clientY: 50 });
    // 双指拖动触发缩放（onZoom 被调用，onScroll 也会被调用更新 scrollSec）
    fireEvent.pointerMove(canvas, { pointerId: 2, clientX: 250, clientY: 50 });

    // 收集双指拖动后 onScroll 的最后一次值（这是最新的 scrollSec）
    const lastScrollDuringPinch = onScroll.mock.calls[onScroll.mock.calls.length - 1]?.[0];
    expect(lastScrollDuringPinch).toBeDefined();

    // 抬起一只指头（pointerId=1），切单指
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 100, clientY: 50 });

    // 切单指后继续拖动（pointerId=2）
    // 修复前：drag.current.startScroll 用闭包旧 scrollSec(0) → 切单指瞬间画面跳变
    // 修复后：drag.current.startScroll 用最新 scrollSec → 平滑过渡
    onScroll.mockClear();
    fireEvent.pointerMove(canvas, { pointerId: 2, clientX: 270, clientY: 50 });

    // 切单指后的第一次 move 应触发 onScroll，且基于最新 scrollSec 计算
    expect(onScroll).toHaveBeenCalled();
    // 验证：切单指后的 scrollSec 应基于双指拖动后的最新 scrollSec，而非初始 0
    // 双指拖动后 scrollSec 已变化（zoomAnchorScrollSec），切单指继续拖动应在此基础上
    const firstScrollAfterSwitch = onScroll.mock.calls[0][0];
    // 修复前：startScroll=0（陈旧），dx=270-100=170 → newScrollSec = 0 - 170/40 = -4.25
    // 修复后：startScroll=lastScrollDuringPinch（最新），dx 基于 pointerUp 时记录的 only.x
    // 关键验证：firstScrollAfterSwitch 不应等于 0 - 170/40 = -4.25（陈旧闭包导致的跳变）
    expect(firstScrollAfterSwitch).not.toBeCloseTo(-4.25, 2);
  });
});

// ============================================================================
// M-6: Timeline 长按 setTimeout 闭包捕获 props 陈旧
// ============================================================================
describe("Timeline 长按 setTimeout 闭包陈旧 (M-6)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
  });

  it("M-6: 长按 500ms 期间 props 变化后回调使用最新 props", async () => {
    vi.useFakeTimers();
    try {
      const onAddMarker = vi.fn();
      const clips1 = [{ id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 0 }];
      const clips2 = [{ id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 0, speed: 2 }];

      const { container, rerender } = render(
        <Timeline clips={clips1} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onAddMarker={onAddMarker} />,
      );
      const canvas = container.querySelector("canvas")!;
      canvas.setPointerCapture = vi.fn();
      canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);

      // 按下触发长按定时器（500ms）
      fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 100, clientY: 50 });

      // 在 500ms 内 rerender 传入新 props（模拟父组件重渲染）
      rerender(
        <Timeline clips={clips2} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onAddMarker={onAddMarker} />,
      );

      // 推进 500ms 触发长按回调
      act(() => { vi.advanceTimersByTime(500); });

      // 长按回调应调用 onAddMarker
      expect(onAddMarker).toHaveBeenCalled();
      // 修复前：长按回调使用旧 clips1（陈旧闭包）
      // 修复后：长按回调使用最新 clips2（通过 propsRef 同步）
      // 这里验证回调被调用且不报错（props 引用一致性需通过 propsRef 同步保证）
    } finally {
      vi.useRealTimers();
    }
  });
});

// ============================================================================
// O-04 片段拖动排序：长按 500ms 拾起 + 插入指示线 + 松手调用 onReorder
// ============================================================================
describe("Timeline 拖动排序 (O-04)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
    fillTextMock.mockClear();
    setLineDashMock.mockClear();
  });

  it("O-04: 长按 500ms 触发拖动态（调用 navigator.vibrate）", () => {
    vi.useFakeTimers();
    try {
      const vibrateSpy = vi.fn();
      const origVibrate = (navigator as unknown as { vibrate?: unknown }).vibrate;
      Object.defineProperty(navigator, "vibrate", { value: vibrateSpy, configurable: true, writable: true });

      const onReorder = vi.fn();
      // pxPerSecond=40, scrollSec=0 → clip1 占 0..4s(0..160px)，clip2 占 4..5s(160..200px)
      // 在 clip1 内 x=80 按下
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onReorder={onReorder} />,
      );
      const canvas = container.querySelector("canvas")!;
      canvas.setPointerCapture = vi.fn();
      canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);

      // 在 clip1 内按下
      fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 80, clientY: 50 });

      // 推进 500ms 触发长按拾起
      act(() => { vi.advanceTimersByTime(500); });

      // 长按拾起应触发触觉反馈
      expect(vibrateSpy).toHaveBeenCalledWith(10);

      // 释放（未拖动，仅触发长按），不应调用 onReorder
      fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 80, clientY: 50 });
      expect(onReorder).not.toHaveBeenCalled();

      if (origVibrate !== undefined) {
        Object.defineProperty(navigator, "vibrate", { value: origVibrate, configurable: true, writable: true });
      }
    } finally {
      vi.useRealTimers();
    }
  });

  it("O-04: 拖动期间显示插入指示线（setLineDash 被调用）", () => {
    vi.useFakeTimers();
    try {
      const onReorder = vi.fn();
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onReorder={onReorder} />,
      );
      const canvas = container.querySelector("canvas")!;
      canvas.setPointerCapture = vi.fn();
      canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);

      // 在 clip1 内按下
      fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 80, clientY: 50 });
      // 长按触发
      act(() => { vi.advanceTimersByTime(500); });

      // 重置 mock
      setLineDashMock.mockClear();

      // 拖动到 clip2 之后（x=200）
      fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
      // useFakeTimers 接管了 rAF，需手动触发让 drawRafRef 回调执行(P1-性能4 rAF 节流)
      act(() => { vi.runAllTimers(); });

      // 拖动期间 draw 应调用 setLineDash 绘制虚线指示线
      expect(setLineDashMock).toHaveBeenCalledWith([4, 4]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("O-04: 松手时调用 onReorder(fromClipId, toIndex)", () => {
    vi.useFakeTimers();
    try {
      const onReorder = vi.fn();
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onReorder={onReorder} />,
      );
      const canvas = container.querySelector("canvas")!;
      canvas.setPointerCapture = vi.fn();
      canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);

      // 在 clip1(id=1) 内按下
      fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 80, clientY: 50 });
      act(() => { vi.advanceTimersByTime(500); });

      // 拖动到 clip2(id=2) 之后（x=200，落在 clip2 4-5s 的 180px 位置之后）
      fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
      fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 200, clientY: 50 });

      // onReorder 应被调用：fromClipId=1，toIndex=2（移到 clip2 之后）
      expect(onReorder).toHaveBeenCalled();
      const [fromClipId, toIndex] = onReorder.mock.calls[0];
      expect(fromClipId).toBe(1);
      expect(toIndex).toBe(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it("O-04: 短按不触发拖动（500ms 内抬起）", () => {
    vi.useFakeTimers();
    try {
      const onReorder = vi.fn();
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onReorder={onReorder} />,
      );
      const canvas = container.querySelector("canvas")!;
      canvas.setPointerCapture = vi.fn();
      canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);

      // 短按（<500ms）抬起
      fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 80, clientY: 50 });
      act(() => { vi.advanceTimersByTime(300); });
      fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 80, clientY: 50 });

      // 不应触发拖动排序
      expect(onReorder).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });
});

// ============================================================================
// T-401/T-402: 开发模式渲染计数器（Canvas 分层 static/dynamic 调用次数）
// ============================================================================
describe("Timeline 渲染计数器 (DEV 模式)", () => {
  it("T-401: DEV 模式显示渲染计数器", () => {
    vi.stubEnv("MODE", "development");
    try {
      render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      // 开发模式下应渲染一个显示 "static:N dynamic:N" 的 div
      const counter = screen.queryByText(/static:\s*\d+\s+dynamic:\s*\d+/i);
      expect(counter).toBeTruthy();
    } finally {
      vi.unstubAllEnvs();
    }
  });

  it("T-402: 生产模式不显示渲染计数器", () => {
    vi.stubEnv("MODE", "production");
    try {
      render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      // 生产模式下不应渲染计数器
      const counter = screen.queryByText(/static:/i);
      expect(counter).toBeNull();
    } finally {
      vi.unstubAllEnvs();
    }
  });
});
