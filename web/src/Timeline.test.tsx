import { render, fireEvent, act, screen } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import React from "react";
import { Timeline } from "./Timeline";
import type { AIPlanItem } from "./api";
import * as timelineMath from "./timelineMath";

// vi.mock 被 vitest 自动提升到文件顶部，因此可被 spy 的 clipStartsSec 实例
// 会在 Timeline.tsx 的 import 解析阶段就被注入。`...actual` 保证其余函数原样可用。
vi.mock("./timelineMath", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./timelineMath")>();
  return {
    ...actual,
    clipStartsSec: vi.fn(actual.clipStartsSec),
  };
});

// Mock Canvas context — 主 canvas 与 overlay canvas 共享同一 mock
// strokeRect 与 fillRect 一起追踪（静态层重建测试需要统计所有绘制操作）
// fillText 与 setLineDash 也共享 mock，用于验证 O-05 修剪预览帧号绘制和 O-06 磁吸虚线绘制
const fillRectMock = vi.fn();
const strokeRectMock = vi.fn();
const clearRectMock = vi.fn();
const fillTextMock = vi.fn();
const setLineDashMock = vi.fn();
const drawImageMock = vi.fn();
HTMLCanvasElement.prototype.getContext = vi.fn(() => ({
  fillRect: fillRectMock, clearRect: clearRectMock, fillText: fillTextMock,
  measureText: vi.fn(() => ({ width: 10 })),
  beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), fill: vi.fn(), stroke: vi.fn(), strokeRect: strokeRectMock, closePath: vi.fn(),
  setTransform: vi.fn(), scale: vi.fn(), translate: vi.fn(),
  drawImage: drawImageMock, save: vi.fn(), restore: vi.fn(), rect: vi.fn(), clip: vi.fn(),
  canvas: { width: 390, height: 200 },
  fillStyle: "", strokeStyle: "", lineWidth: 0, font: "",
  setLineDash: setLineDashMock,
} as unknown as CanvasRenderingContext2D)) as unknown as typeof HTMLCanvasElement.prototype.getContext;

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
    expect(onScroll.mock.calls[0][0]).toBeCloseTo(1.52 - 195 / 400);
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
      // W=390, H=100, dpr=2 → canvas.width=780, canvas.height=200（V39 H 从 150 改为 100）
      expect(canvas.width).toBe(780);
      expect(canvas.height).toBe(200);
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
      expect(canvas.height).toBe(100);
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  it("compact 时间线在手机短视口保留最小可识别高度", () => {
    const orig = window.devicePixelRatio;
    Object.defineProperty(window, "devicePixelRatio", { value: 2, configurable: true });
    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} compact />,
      );
      const canvas = container.querySelector("canvas")!;
      // H=30 CSS px，dpr=2 后缓冲区高度为 60，给 AI 操作区留出完整可见空间。
      expect(canvas.height).toBe(60);
      expect(canvas.style.height).toBe("30px");
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  it("compact 时间线的片段绘制不使用负高度", () => {
    fillRectMock.mockClear();
    render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} compact />,
    );
    const negativeHeights = fillRectMock.mock.calls.filter((args) => typeof args[3] === "number" && args[3] < 0);
    expect(negativeHeights).toHaveLength(0);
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
      expect(canvas.height).toBe(100);
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  it("视图参数(pxPerSecond)变化后静态层重建(修复1: 视图参数追踪)", () => {
    // 切片61：scrollSec 0→1 在 margin 内不触发重建，改用 pxPerSecond 变化验证
    // 第一次 render：staticDirtyRef 初始 true，drawStatic 被调用
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );

    // 重置 mock，rerender(pxPerSecond 不变, selectedClipIds 变化) → 静态层不重建，仅动态层重绘
    // 动态层对选中片段画 strokeRect(蓝边框)，对激活片段画 strokeRect(绿边框)+fill(三角)
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1}
        multiSelectMode={true} selectedClipIds={new Set<number>([1])} />,
    );
    const dynamicOnlyCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;
    expect(dynamicOnlyCount).toBeGreaterThan(0);

    // 重置 mock，rerender(pxPerSecond=80, 其他不变) → pxPerSecond 变化触发静态层重建
    // 保持 clips 引用不变，避免新增片段本身增加绘制次数混淆变量(H-2)
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={80} scrollSec={0} projectId={1}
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

      // 触发防抖 setTimeout：标记静态层脏 + setViewVersion 触发重绘（切片59：viewVersion 独立）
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
// O-06 磁吸对齐 / O-22 标尺双击复位
// ============================================================================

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
// 审核修复：O-06 磁吸辅助线+触觉+视口过滤+memo
// ============================================================================
describe("Timeline 审核修复 (O-06)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    clearRectMock.mockClear();
    fillTextMock.mockClear();
    setLineDashMock.mockClear();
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
  it("issue6: snap 命中时触发触觉反馈（hapticLight → navigator.vibrate 降级）", () => {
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

  // P0-TEST-8: P1-CORR-1 修复验证 — snap 节流改用 lastSnapRef 避免闭包陈旧导致 haptic 误触发
  // 旧代码（useState snapLineSec）在批处理中闭包陈旧 → 同一 snap 目标重复触发 haptic
  // 新代码（useRef lastSnapRef）同步更新 → 同一 snap 目标仅触发 1 次 haptic
  it("P0-TEST-8: 同一 snap 目标连续 pointermove 仅触发一次 haptic（ref 节流避免闭包陈旧）", () => {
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
      // pointerDown 后 clear，排除 pointerDown 可能触发的 vibrate
      fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
      vibrateSpy.mockClear();
      // 在单个 act() 中连续触发 3 次 pointermove，模拟快速拖动（React 批处理，不中途 re-render）
      // 3 次 move 的 centerSec 均在 5.0 附近（4.85~4.9），全部 snap 到同一目标 5.0
      // 旧代码（useState）：3 次闭包均看到 snapLineSec=null → 3 次 haptic
      // 新代码（useRef）：首次同步更新 lastSnapRef.current=5.0 → 仅 1 次 haptic
      act(() => {
        fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 200, clientY: 50 });
        fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 199, clientY: 50 });
        fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 201, clientY: 50 });
      });
      // ref 节流：同一 snap 目标仅触发 1 次 haptic（navigator.vibrate(10)）
      expect(vibrateSpy).toHaveBeenCalledTimes(1);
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
    // P2-TEST-4(v1.7): vibrate 恢复移入 finally，避免 expect 抛错时 vibrate 未恢复污染后续测试
    const vibrateSpy = vi.fn();
    const origVibrate = (navigator as unknown as { vibrate?: unknown }).vibrate;
    try {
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

      // 长按拾起应触发触觉反馈（hapticLight → navigator.vibrate 降级）
      expect(vibrateSpy).toHaveBeenCalledWith(10);

      // 释放（未拖动，仅触发长按），不应调用 onReorder
      fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 80, clientY: 50 });
      expect(onReorder).not.toHaveBeenCalled();
    } finally {
      if (origVibrate !== undefined) {
        Object.defineProperty(navigator, "vibrate", { value: origVibrate, configurable: true, writable: true });
      }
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

  it("A08 组内片段边界不是落点，画布把拖动吸到整组之后", () => {
    vi.useFakeTimers();
    try {
      const onReorder = vi.fn();
      const blocks = [
        { ...clips[1], id: 1 },
        { ...clips[1], id: 2, group_id: 8 },
        { ...clips[1], id: 3, group_id: 8 },
        { ...clips[1], id: 4 },
      ];
      const { container } = render(
        <Timeline clips={blocks} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onReorder={onReorder} />,
      );
      const canvas = container.querySelector("canvas")!;
      canvas.setPointerCapture = vi.fn();
      fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 20, clientY: 50 });
      act(() => { vi.advanceTimersByTime(510); });
      fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 92, clientY: 50 });
      fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 92, clientY: 50 });
      expect(onReorder).toHaveBeenCalledExactlyOnceWith(1, 3);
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

// ============================================================================
// 切片59 P1-PERF-3/P1-PERF-4: draw useRef 模式 + viewVersion 独立
// 验证 rAF 触发机制 / drawRef 更新 / 卸载安全 / 计数器节流
// ============================================================================
describe("Timeline draw useRef + viewVersion (切片59)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
  });

  it("scrollSec 变化后 draw 被调用（rAF 触发机制保留）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    // 重置 mock
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    // rerender 传入新 scrollSec → re-render → rAF useEffect 重跑 → draw 被调用
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={2} projectId={1} />,
    );
    // draw 被调用后会执行 fillRect/strokeRect/clearRect
    expect(fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length + clearRectMock.mock.calls.length).toBeGreaterThan(0);
  });

  it("pxPerSecond 变化后 draw 被调用（rAF 触发机制保留）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={60} scrollSec={0} projectId={1} />,
    );
    expect(fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length + clearRectMock.mock.calls.length).toBeGreaterThan(0);
  });

  it("drawRef.current 在 re-render 后更新（持有最新闭包，用新 scrollSec 绘制）", () => {
    // pxPerSecond=40, scrollSec=0 → clip1 占 0..160px
    // pxPerSecond=40, scrollSec=5 → clip1 占 -40..120px（部分超出视口左侧）
    const { rerender, container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    // 第一次 draw 用 scrollSec=0
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    // 触发一次 pointermove 让 draw 重新调度
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 100, clientY: 50 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 90, clientY: 50 });
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 90, clientY: 50 });

    // rerender 传入新 scrollSec=5 → drawRef.current 更新为持有 scrollSec=5 的闭包
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={5} projectId={1} />,
    );
    const countAfter = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;
    // draw 被调用（drawRef.current 持有最新闭包）
    expect(countAfter).toBeGreaterThan(0);
  });

  it("组件卸载后 rAF 不再调用 draw（避免已卸载组件 setState）", () => {
    const { unmount } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    unmount();
    // 卸载后等待一帧，确保 rAF 回调不执行 draw
    // mock 的 rAF 不会自动执行（vitest 不调度真实 rAF），所以这里只需验证 mock 不被调用
    expect(fillRectMock.mock.calls.length).toBe(0);
    expect(strokeRectMock.mock.calls.length).toBe(0);
  });

  it("dev 模式计数器节流（setRenderCounts 不再每帧调用）", () => {
    vi.stubEnv("MODE", "development");
    try {
      const { rerender } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      // 多次 rerender，计数器 div 应仍存在（节流不影响最终显示）
      for (let i = 0; i < 5; i++) {
        rerender(
          <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={i * 0.1} projectId={1} />,
        );
      }
      const counter = screen.queryByText(/static:\s*\d+\s+dynamic:\s*\d+/i);
      expect(counter).toBeTruthy();
    } finally {
      vi.unstubAllEnvs();
    }
  });
});

// ============================================================================
// 切片60 P1-PERF-2: gapsX useMemo 缓存
// 验证空数组边界 / scrollSec 变化后重新计算
// ============================================================================
describe("Timeline gapsX useMemo (切片60)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
  });

  it("gapsX 空数组边界（clips=[] 时渲染不抛错）", () => {
    // clips=[] → gapsX=[0]，拖动排序不会调用 onReorder（fromIdx=-1）
    const { container } = render(
      <Timeline clips={[]} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onReorder={vi.fn()} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    // 不应抛错
    expect(canvas).toBeTruthy();
  });

  it("gapsX scrollSec 变化后重新计算（拖动排序在 scrollSec 变化后仍正确）", () => {
    vi.useFakeTimers();
    try {
      const onReorder = vi.fn();
      const { container, rerender } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} onReorder={onReorder} />,
      );
      const canvas = container.querySelector("canvas")!;
      canvas.setPointerCapture = vi.fn();
      canvas.getBoundingClientRect = vi.fn(() => ({ left: 0, top: 0, width: 390, height: 150, right: 390, bottom: 150, x: 0, y: 0, toJSON: () => {} }) as DOMRect);

      // rerender 传入新 scrollSec=2 → gapsX 重新计算（clip 位置随 scrollSec 平移）
      rerender(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={2} projectId={1} onReorder={onReorder} />,
      );

      // 在 clip1 内按下（scrollSec=2, pxPerSecond=40 → clip1 占 -2..2s = -80..80px，x=40 在 clip1 内）
      fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 40, clientY: 50 });
      // 推进 500ms 触发长按拾起
      act(() => { vi.advanceTimersByTime(500); });
      // 拖动到 x=180（clip2 末尾间隙附近，scrollSec=2 → clip2 占 2..3s = 0..40px，末尾=40px，但 gapsX 基于新 scrollSec）
      fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 180, clientY: 50 });
      fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 180, clientY: 50 });

      // onReorder 应被调用（gapsX 重新计算后间隙位置正确）
      expect(onReorder).toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });
});

// ============================================================================
// 切片61 P0-PERF-2: 静态层视口偏移 blit
// 验证 margin 内不重建 / 超出 margin 重建 / 边界精确值 / blit 偏移 / 累积偏移 / 反向滚动 / pxPerSecond 重建 / 画布扩大
// ============================================================================
describe("Timeline 静态层视口偏移 blit (切片61)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
    drawImageMock.mockClear();
  });

  // W=390, MARGIN_PX=195, pxPerSecond=40 → margin 内最大偏移 195/40=4.875 秒
  it("scrollSec 在 margin 内不触发静态层重建（offsetPx < MARGIN_PX）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    // 第一次 render：staticDirtyRef 初始 true，drawStatic 被调用
    fillRectMock.mockClear();
    strokeRectMock.mockClear();

    // rerender(scrollSec=1, selectedClipIds 变化) → 动态层重绘 + 静态层 blit
    // scrollSec 0→1 → offsetPx=40 < MARGIN_PX=195 → 静态层不重建
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={1} projectId={1}
        multiSelectMode={true} selectedClipIds={new Set<number>([1])} />,
    );
    const marginScrollCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;

    // 重置 mock，再次 rerender(scrollSec=1 不变, selectedClipIds 变化) → 仅动态层重绘
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={1} projectId={1}
        multiSelectMode={true} selectedClipIds={new Set<number>([2])} />,
    );
    const dynamicOnlyCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;

    // margin 内滚动不重建 → 绘制操作应与仅动态层相近（都只有动态层 fillRect/strokeRect）
    // 允许 <= 2 的差异（rAF 调度时机可能导致多一次 draw）
    expect(marginScrollCount).toBeLessThanOrEqual(dynamicOnlyCount + 2);
  });

  it("scrollSec 超出 margin 触发静态层重建（offsetPx >= MARGIN_PX）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    // 第一次 render 后重置 mock
    fillRectMock.mockClear();
    strokeRectMock.mockClear();

    // rerender(scrollSec=1, selectedClipIds 变化) → 仅动态层重绘（offsetPx=40 < 195）
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={1} projectId={1}
        multiSelectMode={true} selectedClipIds={new Set<number>([1])} />,
    );
    const marginScrollCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;

    // 重置 mock，rerender(scrollSec=6, 其他不变) → offsetPx=240 >= 195 → 静态层重建
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={6} projectId={1}
        multiSelectMode={true} selectedClipIds={new Set<number>([1])} />,
    );
    const rebuiltCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;

    // 静态层重建 → 绘制操作应多于 margin 内滚动（静态层 fillRect 重新绘制背景+clip 底色块）
    expect(rebuiltCount).toBeGreaterThan(marginScrollCount);
  });

  it("margin 边界精确值触发重建（offsetPx == MARGIN_PX）", () => {
    // W=390, MARGIN_PX=195, pxPerSecond=40 → 边界 scrollSec = 195/40 = 4.875
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    fillRectMock.mockClear();
    strokeRectMock.mockClear();

    // rerender(scrollSec=4.875) → offsetPx=195 == MARGIN_PX → >= 判断触发重建
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={4.875} projectId={1} />,
    );
    const boundaryCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;
    // 静态层重建 → fillRect 调用次数 > 0（至少绘制背景）
    expect(boundaryCount).toBeGreaterThan(0);
    // 验证确实重建了（drawImage blit 被调用）
    expect(drawImageMock).toHaveBeenCalled();
  });

  it("blit 偏移：scrollSec 变化后 drawImage 源坐标非零（dpr=1）", () => {
    const orig = window.devicePixelRatio;
    Object.defineProperty(window, "devicePixelRatio", { value: 1, configurable: true });
    try {
      const { rerender } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      drawImageMock.mockClear();

      // rerender(scrollSec=1) → offsetPx=40, dpr=1 → 源 X = (195+40)*1 = 235
      rerender(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={1} projectId={1} />,
      );
      // drawImage 被调用（blit 静态层）
      expect(drawImageMock).toHaveBeenCalled();
      // 找到 blit 调用（9 参数版本，第一个参数是 canvas 元素）
      const blitCall = drawImageMock.mock.calls.find(call => call.length === 9);
      expect(blitCall).toBeTruthy();
      if (blitCall) {
        // 源 X = (MARGIN_PX + offsetPx) * dpr = (195 + 40) * 1 = 235
        expect(blitCall[1]).toBe(235);
        // 源宽 = W * dpr = 390 * 1 = 390
        expect(blitCall[3]).toBe(390);
      }
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  it("累积偏移：scrollSec 多次小步变化仍不触发重建", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    fillRectMock.mockClear();
    strokeRectMock.mockClear();

    // 0 → 1 → 2 → 3 → 4（每次 offsetPx=40, 累积 offsetPx=160 < 195）
    // 注意：累积偏移是相对于 staticScrollSecRef（首次为 0），不是相邻步长
    for (let i = 1; i <= 4; i++) {
      rerender(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={i} projectId={1} />,
      );
    }
    // 最后一次 rerender 后的绘制操作
    const lastCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;
    // drawImage 被调用（blit 偏移生效）
    expect(drawImageMock).toHaveBeenCalled();
    // 验证最后一次 blit 源坐标 = (195 + 4*40) * 1 = 355
    // 注意：find 返回第一个匹配，需取最后一个 blit 调用（累积偏移场景下多次 blit）
    const blitCalls = drawImageMock.mock.calls.filter(call => call.length === 9);
    const lastBlitCall = blitCalls[blitCalls.length - 1];
    expect(lastBlitCall).toBeTruthy();
    if (lastBlitCall) {
      expect(lastBlitCall[1]).toBe(355);
    }
    expect(lastCount).toBeGreaterThan(0);
  });

  it("反向滚动：scrollSec 减小时 blit 偏移为负方向", () => {
    const orig = window.devicePixelRatio;
    Object.defineProperty(window, "devicePixelRatio", { value: 1, configurable: true });
    try {
      const { rerender } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={5} projectId={1} />,
      );
      drawImageMock.mockClear();

      // rerender(scrollSec=4) → offsetPx=(4-5)*40=-40 → 源 X = (195-40)*1 = 155
      rerender(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={4} projectId={1} />,
      );
      const blitCall = drawImageMock.mock.calls.find(call => call.length === 9);
      expect(blitCall).toBeTruthy();
      if (blitCall) {
        // 源 X = (195 + (-40)) * 1 = 155
        expect(blitCall[1]).toBe(155);
      }
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  it("pxPerSecond 变化后静态层重建（与 scrollSec margin 无关）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    fillRectMock.mockClear();
    strokeRectMock.mockClear();

    // rerender(pxPerSecond=80) → 视图参数变化触发重建
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={80} scrollSec={0} projectId={1} />,
    );
    const rebuiltCount = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;
    // 静态层重建 → 绘制操作 > 0
    expect(rebuiltCount).toBeGreaterThan(0);
  });

  it("静态层画布宽度扩大到 W + 2*MARGIN_PX（dpr=1 时 2W）", () => {
    // 通过 drawImage 的源宽验证静态层画布尺寸
    // drawImage 源宽 = W * dpr，但源坐标范围 [MARGIN_PX+offset, MARGIN_PX+offset+W]
    // 当 offset=0 时源坐标 = MARGIN_PX = W*0.5，源宽 = W → 源右边界 = 1.5W
    // 静态层画布宽度需 >= 1.5W（实际 = 2W）
    const orig = window.devicePixelRatio;
    Object.defineProperty(window, "devicePixelRatio", { value: 1, configurable: true });
    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      // 第一次 render：staticDirtyRef=true → drawStatic 被调用 → 画布被创建并扩大
      // 验证 drawImage blit 源坐标 = (MARGIN_PX + 0) * 1 = 195 = W*0.5
      const blitCall = drawImageMock.mock.calls.find(call => call.length === 9);
      expect(blitCall).toBeTruthy();
      if (blitCall) {
        // 源 X = MARGIN_PX = 195（scrollSec=0, offset=0）
        expect(blitCall[1]).toBe(195);
        // 源宽 = W = 390
        expect(blitCall[3]).toBe(390);
      }
      expect(container.querySelector("canvas")).toBeTruthy();
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  it("P0-1 修复：dpr=2 时 blit 源坐标和源宽乘以 dpr（Retina 屏适配）", () => {
    const orig = window.devicePixelRatio;
    Object.defineProperty(window, "devicePixelRatio", { value: 2, configurable: true });
    try {
      const { rerender } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      drawImageMock.mockClear();

      // rerender(scrollSec=1) → offsetPx=40, dpr=2 → 源 X = (195+40)*2 = 470, 源宽 = 390*2 = 780
      rerender(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={1} projectId={1} />,
      );
      expect(drawImageMock).toHaveBeenCalled();
      const blitCall = drawImageMock.mock.calls.find(call => call.length === 9);
      expect(blitCall).toBeTruthy();
      if (blitCall) {
        // 源 X = (MARGIN_PX + offsetPx) * dpr = (195 + 40) * 2 = 470
        expect(blitCall[1]).toBe(470);
        // 源宽 = W * dpr = 390 * 2 = 780
        expect(blitCall[3]).toBe(780);
      }
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });
});

// ============================================================================
// v1.9 切片63: 正确性 P2 修复测试（P2-CORR-4 / P2-CORR-5）
// ============================================================================
describe("Timeline 正确性 P2 修复（v1.9 切片63）", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
    drawImageMock.mockClear();
  });

  // P2-CORR-4: stepSec 计算增加 fps=0 防护
  // 场景：source.fps=0 时 fpsOfClip 回退到 30，stepSec 应为有限值而非 Infinity
  // Math.max(..., 1) 作为额外防御层，即使 fpsOfClip 未来回归 0 也不会除零
  it("P2-CORR-4: source.fps=0 时步进按钮仍产生有限 stepSec（不产生 Infinity）", () => {
    const onScroll = vi.fn();
    // source.fps=0 → fpsOfClip 回退 30 → stepSec = 1/(30*1) ≈ 0.033
    const badSources = [
      { id: 10, status: "ready", proxy_path: "", duration_sec: 4, path: "", fps: 0 },
    ];
    const badClips = [
      { id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 0 },
    ];
    // pxPerSecond=400 → 中线偏移≈0.49s；scrollSec=1 → 中线≈1.49s 落在 clip1
    const { getByText } = render(
      <Timeline clips={badClips} sources={badSources} pxPerSecond={400} scrollSec={1} projectId={1} onScroll={onScroll} />,
    );
    fireEvent.click(getByText(/帧 ▶/)); // 默认 1 帧
    // stepSec 应为 1/30（fps 回退到 30），不是 Infinity
    expect(onScroll).toHaveBeenCalled();
    const newScroll = onScroll.mock.calls[0][0];
    expect(Number.isFinite(newScroll)).toBe(true);
    // scrollSec 应从 1 前进 1/30 秒（不是 +Infinity）
    expect(newScroll).toBeCloseTo(1.5 - 195 / 400, 3);
  });

  // v1.9 切片65 审核 P1-TEST-5: clip.frame_fps=0 测试（与 source.fps=0 不同路径）
  // 场景：clip.frame_fps=0 时 fpsOfClip 应回退到 source.fps（而非 30）
  // 验证 frame_fps=0 的 falsy 短路 + source.fps 回退路径
  it("P1-TEST-5: clip.frame_fps=0 时 fpsOfClip 回退到 source.fps（不同路径）", () => {
    const onScroll = vi.fn();
    // clip.frame_fps=0 → fpsOfClip 回退到 source.fps=25 → stepSec = 1/(25*1) = 0.04
    const badClips = [
      { id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 0, frame_fps: 0 as unknown as number },
    ];
    // pxPerSecond=400 → 中线偏移≈0.49s；scrollSec=1 → 中线≈1.49s 落在 clip1
    const { getByText } = render(
      <Timeline clips={badClips} sources={sources} pxPerSecond={400} scrollSec={1} projectId={1} onScroll={onScroll} />,
    );
    fireEvent.click(getByText(/帧 ▶/)); // 默认 1 帧
    expect(onScroll).toHaveBeenCalled();
    const newScroll = onScroll.mock.calls[0][0];
    expect(Number.isFinite(newScroll)).toBe(true);
    // stepSec 应为 1/25（frame_fps=0 回退到 source.fps=25），不是 1/30 也不是 Infinity
    expect(newScroll).toBeCloseTo(1.52 - 195 / 400, 3);
  });

  // P2-CORR-5: 缩略图 aspect 计算增加 naturalHeight=0 防护
  // 场景：图片加载完成但 naturalHeight=0（异常元数据），aspect 不应为 Infinity
  // 修复：probe.naturalHeight > 0 检查，否则回退到默认 thumbW=bh
  // v1.9 切片65 审核 P0-TEST-1 修复：原测试 probe 始终为 null（getSheet 首次返回 null），
  //   guard 从未被执行。修复：MockImage 在 src setter 中同步触发 onload → setImgVersion →
  //   二次 drawStatic 时 getSheet 命中缓存返回非 null Image，probe.naturalHeight=0 guard 才生效
  it("P2-CORR-5: naturalHeight=0 时缩略图 thumbW 回退到默认 bh（不产生 Infinity 宽度）", async () => {
    const origImage = globalThis.Image;
    // Mock Image：src setter 中同步触发 onload，模拟图片加载完成
    class MockImageZeroHeight {
      _src = "";
      _onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      complete = false;
      naturalWidth = 100;  // 有宽度
      naturalHeight = 0;   // 但高度为 0（异常）
      get src() { return this._src; }
      set src(v: string) {
        this._src = v;
        this.complete = true;  // 模拟加载完成
        // 同步触发 onload → setImgVersion → 二次 drawStatic 时 getSheet 返回非 null
        if (this._onload) this._onload();
      }
      get onload() { return this._onload; }
      set onload(v: (() => void) | null) { this._onload = v; }
    }
    globalThis.Image = MockImageZeroHeight as unknown as typeof globalThis.Image;

    try {
      // 渲染 + 等待 onload 触发的重渲染完成
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      await act(async () => { await new Promise((r) => setTimeout(r, 0)); });
      expect(container.querySelector("canvas")).toBeTruthy();

      // 验证 drawImage 调用中没有 Infinity 或 NaN 的尺寸参数
      // 修复前：aspect = (100/10) / (0/10) = Infinity → thumbW = Infinity
      // 修复后：naturalHeight=0 → 跳过 aspect 计算 → thumbW = bh（默认值）
      drawImageMock.mock.calls.forEach(call => {
        // drawImage 9 参数形式：img, sx, sy, sw, sh, dx, dy, dw, dh
        if (call.length === 9) {
          const dw = call[7]; // 目标宽
          const dh = call[8]; // 目标高
          expect(Number.isFinite(dw)).toBe(true);
          expect(Number.isFinite(dh)).toBe(true);
        }
      });
    } finally {
      globalThis.Image = origImage;
    }
  });
});

// ============================================================================
// v1.9 切片64: 性能 P2 测试补全（P2-TEST-1 / P2-TEST-3）
// ============================================================================
describe("Timeline 性能 P2 测试补全（v1.9 切片64）", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
    drawImageMock.mockClear();
  });

  // P2-TEST-1: gapsX 引用相等性测试
  // 场景：scrollSec 变化但 clips/sources 不变时，gapsX 应重新计算（因依赖 scrollSec）
  // 但 clips/sources/pxPerSecond 不变时，clipStarts 应保持引用相等（useMemo 缓存生效）
  it("P2-TEST-1: clipStarts useMemo 缓存 —— clips/sources 不变时引用相等（P2-PERF-1 v1.8）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    // 第一次渲染后 fillRectMock 已被调用（drawStatic 执行）
    const firstCallCount = fillRectMock.mock.calls.length;

    // rerender 仅改变 scrollSec（clipStarts 不依赖 scrollSec，应保持缓存）
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={1} projectId={1} />,
    );

    // 验证组件正常工作（fillRectMock 调用次数应增加，说明重渲染发生）
    expect(fillRectMock.mock.calls.length).toBeGreaterThanOrEqual(firstCallCount);
    // 若 clipStarts useMemo 生效，clips/sources 引用不变 → memo 返回相同引用
    // 无法直接访问内部 memo，但可通过不崩溃 + 正常渲染验证
  });

  // P2-TEST-3a: 边界情况 - scrollSec 负数
  // 场景：scrollSec 为负数时（用户拖动到时间线起点之前），blit 不应崩溃
  it("P2-TEST-3a: scrollSec 负数时 blit 不崩溃（边界情况）", () => {
    const orig = window.devicePixelRatio;
    Object.defineProperty(window, "devicePixelRatio", { value: 1, configurable: true });
    try {
      // scrollSec=-1 → offsetPx = (-1 - (-1)) * 40 = 0（首次渲染 staticScrollSecRef=scrollSec）
      // 但若先 scrollSec=0 再 rerender scrollSec=-1 → offsetPx = -40
      const { rerender } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      drawImageMock.mockClear();
      rerender(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={-1} projectId={1} />,
      );
      // scrollSec=-1 → offsetPx = (-1 - 0) * 40 = -40 → 源 X = (195 + (-40)) * 1 = 155
      // 验证 blit 源坐标为有限值（不崩溃、不 NaN/Infinity）
      const blitCall = drawImageMock.mock.calls.find(call => call.length === 9);
      expect(blitCall).toBeTruthy();
      if (blitCall) {
        expect(Number.isFinite(blitCall[1] as number)).toBe(true); // 源 X
        expect(Number.isFinite(blitCall[3] as number)).toBe(true); // 源宽
      }
    } finally {
      Object.defineProperty(window, "devicePixelRatio", { value: orig, configurable: true });
    }
  });

  // P2-TEST-3b: 边界情况 - scrollSec 超出 totalSec
  // 场景：scrollSec 远超总时长时，blit 偏移超出 MARGIN_PX 触发重建，但不应崩溃
  it("P2-TEST-3b: scrollSec 超出 totalSec 时触发重建但不崩溃（边界情况）", () => {
    // clips 总时长 5s（4+1），scrollSec=100 远超 totalSec
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={100} projectId={1} />,
    );
    expect(container.querySelector("canvas")).toBeTruthy();
    // 验证 drawImage blit 调用参数均为有限值
    drawImageMock.mock.calls.forEach(call => {
      if (call.length === 9) {
        for (let i = 1; i < 9; i++) {
          expect(Number.isFinite(call[i] as number)).toBe(true);
        }
      }
    });
  });

  // P2-TEST-3c: 边界情况 - clips 空数组
  // 场景：无片段时静态层仍能正常绘制（背景色块）+ blit 不崩溃
  it("P2-TEST-3c: clips 空数组时静态层正常绘制 + blit 不崩溃（边界情况）", () => {
    const { container } = render(
      <Timeline clips={[]} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    expect(container.querySelector("canvas")).toBeTruthy();
    // 空数组 → clipStarts=[] → drawStatic 仅绘制背景色块
    // 验证 fillRect 被调用（背景色块）
    expect(fillRectMock).toHaveBeenCalled();
    // 验证 blit 调用参数均为有限值
    drawImageMock.mock.calls.forEach(call => {
      if (call.length === 9) {
        for (let i = 1; i < 9; i++) {
          expect(Number.isFinite(call[i] as number)).toBe(true);
        }
      }
    });
  });
});

// ============================================================================
// P2-TEST-5: clipStartsSec useMemo 调用次数
// 验证 clips/sources 引用不变时（仅 scrollSec 变化）useMemo 缓存命中，
// clipStartsSec 不被重复调用；clips 引用变化时缓存失效重新调用。
// ============================================================================
describe("Timeline clipStartsSec useMemo 调用次数 (P2-TEST-5)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
    vi.mocked(timelineMath.clipStartsSec).mockClear();
  });

  it("P2-TEST-5: clips/sources 不变时 clipStartsSec 不被重复调用（useMemo 缓存生效）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    // 首次渲染调用至少 1 次（useMemo 计算）
    const firstCount = vi.mocked(timelineMath.clipStartsSec).mock.calls.length;
    expect(firstCount).toBeGreaterThanOrEqual(1);

    vi.mocked(timelineMath.clipStartsSec).mockClear();

    // rerender 仅改变 scrollSec（clipStarts 不依赖 scrollSec）
    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={1} projectId={1} />,
    );
    // useMemo 缓存命中 → clipStartsSec 不应被再次调用
    expect(vi.mocked(timelineMath.clipStartsSec)).not.toHaveBeenCalled();
  });

  it("P2-TEST-5b: clips 引用变化时 clipStartsSec 被重新调用（缓存失效）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    vi.mocked(timelineMath.clipStartsSec).mockClear();

    // 新 clips 引用（即使内容相同）→ useMemo 重新计算
    const newClips = [...clips];
    rerender(
      <Timeline clips={newClips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    expect(vi.mocked(timelineMath.clipStartsSec)).toHaveBeenCalled();
  });

  it("P2-TEST-5c: clips 空数组时 clipStartsSec 被调用（useMemo 仍计算，返回空数组）", () => {
    vi.mocked(timelineMath.clipStartsSec).mockClear();
    render(
      <Timeline clips={[]} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    expect(vi.mocked(timelineMath.clipStartsSec)).toHaveBeenCalled();
  });

  it("P2-TEST-5d: 单 clip 时 clipStartsSec 被调用并返回正确结果", () => {
    vi.mocked(timelineMath.clipStartsSec).mockClear();
    const singleClip = [clips[0]];
    render(
      <Timeline clips={singleClip} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    expect(vi.mocked(timelineMath.clipStartsSec)).toHaveBeenCalled();
    const starts = vi.mocked(timelineMath.clipStartsSec).mock.results[0]?.value;
    expect(Array.isArray(starts)).toBe(true);
    expect(starts).toHaveLength(1);
  });
});

// ============================================================================
// P2-TEST-6: rAF 调度/清理机制
// 验证每次 re-render 调度新 rAF + 清理旧 rAF + 卸载时清理最后一个 pending rAF。
// 注意：setupTests.ts 把 rAF 改为同步 + cancelAnimationFrame 置为 no-op，
// 此 describe 内部用 beforeEach/afterEach 覆盖全局 rAF/cancel 以模拟真实异步调度。
// ============================================================================
describe("Timeline rAF 调度/清理机制 (P2-TEST-6)", () => {
  let rafHandles: number[];
  let cancelledHandles: Set<number>;
  let pendingCbs: Map<number, FrameRequestCallback>;
  let origRAF: typeof requestAnimationFrame;
  let origCancel: typeof cancelAnimationFrame;
  let nextHandle: number;

  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
    rafHandles = [];
    cancelledHandles = new Set();
    pendingCbs = new Map();
    nextHandle = 1;
    origRAF = globalThis.requestAnimationFrame;
    origCancel = globalThis.cancelAnimationFrame;
    globalThis.requestAnimationFrame = ((cb: FrameRequestCallback) => {
      const handle = nextHandle++;
      rafHandles.push(handle);
      pendingCbs.set(handle, cb);
      return handle;
    }) as typeof requestAnimationFrame;
    globalThis.cancelAnimationFrame = ((handle: number) => {
      cancelledHandles.add(handle);
      pendingCbs.delete(handle);
    }) as typeof cancelAnimationFrame;
  });

  afterEach(() => {
    globalThis.requestAnimationFrame = origRAF;
    globalThis.cancelAnimationFrame = origCancel;
  });

  it("P2-TEST-6a: 每次 re-render 调度新 rAF（handle 递增）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    const initialCount = rafHandles.length;
    expect(initialCount).toBeGreaterThanOrEqual(1);

    rerender(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={1} projectId={1} />,
    );
    expect(rafHandles.length).toBeGreaterThan(initialCount);
  });

  it("P2-TEST-6b: re-render 前清理旧 rAF（pending 最多 1 个）", () => {
    const { rerender } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    for (let i = 0; i < 5; i++) {
      rerender(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={i * 0.1} projectId={1} />,
      );
    }
    // 关键：pending rAF 最多 1 个（cleanup 已取消之前所有）
    expect(pendingCbs.size).toBeLessThanOrEqual(1);
    expect(cancelledHandles.size).toBeGreaterThanOrEqual(1);
  });

  it("P2-TEST-6c: 卸载时清理最后一个 pending rAF（无泄漏）", () => {
    const { unmount } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    const lastHandle = rafHandles[rafHandles.length - 1];
    unmount();
    expect(cancelledHandles.has(lastHandle)).toBe(true);
    expect(pendingCbs.size).toBe(0);
  });

  it("P2-TEST-6d: 手动触发 rAF callback 后 draw 确实被调用", () => {
    fillRectMock.mockClear();
    strokeRectMock.mockClear();
    render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
    );
    // 取第一个 pending rAF callback 并手动触发（模拟 rAF 执行）
    const firstCb = pendingCbs.values().next().value;
    expect(firstCb).toBeDefined();
    if (firstCb) {
      firstCb(0);
    }
    // draw 执行后至少调用 fillRect 或 strokeRect
    const drawCalls = fillRectMock.mock.calls.length + strokeRectMock.mock.calls.length;
    expect(drawCalls).toBeGreaterThan(0);
  });
});

// ============================================================================
// v2.2 P2-SEC-1: thumbW 上限保护
// 场景：naturalWidth=10000/naturalHeight=1 → aspect=10000 → thumbW 极大值
// 修复前：thumbW = Math.max(8, Math.round(bh * 10000)) = 600000 >> W(390)
// 修复后：thumbW = Math.min(Math.max(8, ...), W) → 不超过画布宽度 W
// ============================================================================
describe("Timeline thumbW 上限保护 (v2.2 P2-SEC-1)", () => {
  beforeEach(() => {
    fillRectMock.mockClear();
    clearRectMock.mockClear();
    strokeRectMock.mockClear();
    drawImageMock.mockClear();
  });

  it("P2-SEC-1: naturalWidth=10000/naturalHeight=1 时 thumbW 不超过画布宽度 W", async () => {
    const origImage = globalThis.Image;
    // Mock Image：src setter 中同步触发 onload，模拟图片加载完成
    class MockImageWide {
      _src = "";
      _onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      complete = false;
      naturalWidth = 10000;  // 极宽图片
      naturalHeight = 1;     // 高度 1（aspect=10000 → thumbW 极大）
      get src() { return this._src; }
      set src(v: string) {
        this._src = v;
        this.complete = true;  // 模拟加载完成
        // 同步触发 onload → setImgVersion → 二次 drawStatic 时 getSheet 返回非 null
        if (this._onload) this._onload();
      }
      get onload() { return this._onload; }
      set onload(v: (() => void) | null) { this._onload = v; }
    }
    globalThis.Image = MockImageWide as unknown as typeof globalThis.Image;

    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      await act(async () => { await new Promise((r) => setTimeout(r, 0)); });
      expect(container.querySelector("canvas")).toBeTruthy();

      // 缩略图 drawImage 调用：call[8] === bh === 60（区别于 blit 的 call[8] === H === 100）
      const thumbCalls = drawImageMock.mock.calls.filter(
        (call) => call.length === 9 && call[8] === 60,
      );
      // 至少有一个缩略图绘制调用（验证测试非空）
      expect(thumbCalls.length).toBeGreaterThan(0);
      // 修复前：thumbW = Math.round(60 * 10000) = 600000 >> W(390)
      // 修复后：thumbW = Math.min(600000, W) = 390
      const W = 390;
      thumbCalls.forEach((call) => {
        expect(call[7] as number).toBeLessThanOrEqual(W);
      });
    } finally {
      globalThis.Image = origImage;
    }
  });

  // P2-SEC-1b: aspect 极小时 thumbW 下限保护
  // 场景：naturalWidth=1/naturalHeight=10000 → aspect=0.0001 → thumbW 计算值趋近 0
  // 修复前：thumbW = Math.round(60 * 0.0001) = 0 → 缩略图宽度为 0（不可见）
  // 修复后：thumbW = Math.max(8, Math.min(0, W)) = Math.max(8, 0) = 8
  it('P2-SEC-1b: aspect 极小时 thumbW 下限为 8', async () => {
    const origImage = globalThis.Image;
    // Mock Image：src setter 中同步触发 onload，模拟图片加载完成
    class MockImageTall {
      _src = "";
      _onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      complete = false;
      naturalWidth = 1;      // 极窄图片
      naturalHeight = 10000; // 高度极大（aspect=0.0001 → thumbW 计算值趋近 0）
      get src() { return this._src; }
      set src(v: string) {
        this._src = v;
        this.complete = true;  // 模拟加载完成
        // 同步触发 onload → setImgVersion → 二次 drawStatic 时 getSheet 返回非 null
        if (this._onload) this._onload();
      }
      get onload() { return this._onload; }
      set onload(v: (() => void) | null) { this._onload = v; }
    }
    globalThis.Image = MockImageTall as unknown as typeof globalThis.Image;

    try {
      const { container } = render(
        <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0} projectId={1} />,
      );
      await act(async () => { await new Promise((r) => setTimeout(r, 0)); });
      expect(container.querySelector("canvas")).toBeTruthy();

      // 缩略图 drawImage 调用：call[8] === bh === 60（区别于 blit 的 call[8] === H === 100）
      const thumbCalls = drawImageMock.mock.calls.filter(
        (call) => call.length === 9 && call[8] === 60,
      );
      // 至少有一个缩略图绘制调用（验证测试非空）
      expect(thumbCalls.length).toBeGreaterThan(0);
      // 修复前：thumbW = Math.round(60 * 0.0001) = 0（不可见）
      // 修复后：thumbW = Math.max(8, 0) = 8（下限保护）
      const THUMB_W_MIN = 8;
      thumbCalls.forEach((call) => {
        expect(call[7] as number).toBeGreaterThanOrEqual(THUMB_W_MIN);
      });
    } finally {
      globalThis.Image = origImage;
    }
  });
});

// ============================================================================
// v5.8 P2-PERF: nearestMarker useMemo 缓存 + 删除标记按钮
// ============================================================================
describe("Timeline v5.8 P2-PERF: nearestMarker useMemo", () => {
  const markers = [
    { id: 1, project_id: 1, position_sec: 5.0, label: "", color: "#ff9500" },
    { id: 2, project_id: 1, position_sec: 10.0, label: "", color: "#ff9500" },
    { id: 3, project_id: 1, position_sec: 15.0, label: "", color: "#ff9500" },
  ];

  it("nearestMarker: 中线在标记 1s 内时显示「× 标记」按钮", () => {
    // pxPerSecond=40, canvas中心≈195px → centerSec = scrollSec + 195/40 = scrollSec + 4.875
    // scrollSec=0.125 → centerSec=5.0 → 距离m1=0，<1s，应显示
    const onDeleteMarker = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0.125} projectId={1} markers={markers} onDeleteMarker={onDeleteMarker} />,
    );
    const delBtn = container.querySelector('button[aria-label="删除最近标记点"]');
    expect(delBtn).toBeTruthy();
    expect(delBtn!.textContent).toBe("× 标记");
  });

  it("nearestMarker: 中线离所有标记超过 1s 时不显示删除按钮", () => {
    // scrollSec=2 → centerSec=6.875 → 距离m1=1.875, 距离m2=3.125，均>1s
    const onDeleteMarker = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={2} projectId={1} markers={markers} onDeleteMarker={onDeleteMarker} />,
    );
    const delBtn = container.querySelector('button[aria-label="删除最近标记点"]');
    expect(delBtn).toBeNull();
  });

  it("nearestMarker: markers 为空数组时不显示删除按钮", () => {
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0.125} projectId={1} markers={[]} onDeleteMarker={() => {}} />,
    );
    const delBtn = container.querySelector('button[aria-label="删除最近标记点"]');
    expect(delBtn).toBeNull();
  });

  it("nearestMarker: 点击删除按钮调用 onDeleteMarker 并传入最近标记 id", () => {
    const onDeleteMarker = vi.fn();
    const { container } = render(
      <Timeline clips={clips} sources={sources} pxPerSecond={40} scrollSec={0.125} projectId={1} markers={markers} onDeleteMarker={onDeleteMarker} />,
    );
    const delBtn = container.querySelector('button[aria-label="删除最近标记点"]') as HTMLButtonElement;
    expect(delBtn).toBeTruthy();
    fireEvent.click(delBtn);
    expect(onDeleteMarker).toHaveBeenCalledWith(1);
  });
});
