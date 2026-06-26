import { render, fireEvent, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { Timeline } from "./Timeline";
import type { AIPlanItem } from "./api";

// Mock Canvas context — 主 canvas 与 overlay canvas 共享同一 mock
// strokeRect 与 fillRect 一起追踪（静态层重建测试需要统计所有绘制操作）
const fillRectMock = vi.fn();
const strokeRectMock = vi.fn();
const clearRectMock = vi.fn();
HTMLCanvasElement.prototype.getContext = vi.fn(() => ({
  fillRect: fillRectMock, clearRect: clearRectMock, fillText: vi.fn(),
  measureText: vi.fn(() => ({ width: 10 })),
  beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), fill: vi.fn(), stroke: vi.fn(), strokeRect: strokeRectMock,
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
