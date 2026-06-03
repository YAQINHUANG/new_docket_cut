import { describe, it, expect } from "vitest";
import { frameToX, xToFrame, clipAtFrame, snapFrame, clipStarts, totalFrames, boundaries,
  dragScrollFrame, pinchZoom, zoomAnchorScroll, stripTileIndex, rulerLabel,
  rulerStepFrames, thumbSlots, scrollFrameForOffset } from "./timelineMath";
import { clipDurSec, clipStartsSec, totalSec, clipAtSec, secToX, xToSec,
  dragScrollSec, zoomAnchorScrollSec, rulerLabelSec, rulerStepSec, snapSec,
  scrollSecForOffset } from "./timelineMath";

const clips = [
  { id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 0 },
  { id: 2, source_id: 11, in_frame: 0, out_frame: 50, sort_order: 1 },
];

describe("timelineMath", () => {
  it("frameToX and xToFrame roundtrip", () => {
    expect(frameToX(60, 2, 0)).toBe(120);
    expect(xToFrame(120, 2, 0)).toBe(60);
  });
  it("frameToX with scroll offset", () => {
    expect(frameToX(60, 2, 50)).toBe(20);
  });
  it("clipAtFrame finds correct clip by cumulative start", () => {
    expect(clipAtFrame(clips, 0)?.id).toBe(1);
    expect(clipAtFrame(clips, 99)?.id).toBe(1);
    expect(clipAtFrame(clips, 100)?.id).toBe(2);
  });
  it("snapFrame snaps within threshold", () => {
    expect(snapFrame(98, [0, 100, 150], 4)).toBe(100);
    expect(snapFrame(90, [0, 100, 150], 4)).toBe(90); // out of threshold
  });
  it("clipStarts returns cumulative lengths", () => {
    expect(clipStarts(clips)).toEqual([0, 100]);
  });
  it("totalFrames sums clip lengths", () => {
    expect(totalFrames(clips)).toBe(150);
  });
  it("boundaries includes start and total", () => {
    expect(boundaries(clips)).toEqual([0, 100, 150]);
  });
  it("dragScrollFrame: 允许负值让左边内容移到中线", () => {
    expect(dragScrollFrame(0, -80, 2)).toBe(40);
    expect(dragScrollFrame(0, 80, 2)).toBe(-40); // 右拖 → 负 scrollFrame
    expect(dragScrollFrame(10, 200, 2)).toBe(-90);
  });
  it("pinchZoom: 双指距离比例缩放 pxPerFrame，无硬限制(0.01~100)", () => {
    expect(pinchZoom(2, 100, 200)).toBe(4);
    expect(pinchZoom(2, 100, 50)).toBe(1);
    expect(pinchZoom(2, 0, 200)).toBe(2);
    expect(pinchZoom(10, 100, 100000, 0.01, 100)).toBe(100);
    expect(pinchZoom(1, 100, 0.01, 0.01, 100)).toBe(0.01); // 低于下限 => 钳到 0.01
  });
  it("zoomAnchorScroll: 缩放时保持中线帧不变，允许负 scrollFrame", () => {
    expect(zoomAnchorScroll(0, 195, 2, 4)).toBe(49);
    expect(zoomAnchorScroll(0, 195, 0.5, 0.25)).toBe(-390);
  });
  it("rulerLabel: 根据 pxPerFrame 自适应显示帧/秒/分/时", () => {
    // 帧级 (pxPF > 5)：HH:MM:SS:FF
    expect(rulerLabel(0, 30, 10)).toBe("00:00:00:00");
    expect(rulerLabel(95, 30, 10)).toBe("00:00:03:05");
    // 秒级 (pxPF > 0.5)：MM:SS
    expect(rulerLabel(95, 30, 2)).toBe("00:03");
    expect(rulerLabel(3720, 30, 2)).toBe("02:04");
    // 分级 (pxPF > 0.05)：HH:MM  (3720f@30=124s=2m04s → 0h 02m = "00:02")
    expect(rulerLabel(3720, 30, 0.1)).toBe("00:02");
    expect(rulerLabel(18000, 30, 0.1)).toBe("00:10"); // 600s = 10m
    // 小时级 (pxPF < 0.05)：Xh
    expect(rulerLabel(216000, 30, 0.01)).toBe("2h"); // 2h 的帧数
  });
  it("rulerStepFrames: 选出使刻度间距>=minLabelPx的整齐步长(避免重叠)", () => {
    // 帧级放大：pxPerFrame=10, 步长1帧只有10px<48 → 应跳到更大步长(5帧=50px>=48)
    expect(rulerStepFrames(10, 30, 48)).toBe(5);
    // pxPerFrame=2: 1帧2px,2帧4px... fps=30帧=60px>=48 → 30(=1秒)
    expect(rulerStepFrames(2, 30, 48)).toBe(30);
    // 任意结果都满足间距约束
    for (const px of [0.02, 0.1, 0.5, 1, 3, 8, 20]) {
      const step = rulerStepFrames(px, 30, 48);
      expect(step * px).toBeGreaterThanOrEqual(48 - 1e-9);
    }
    // pxPerFrame<=0 安全返回
    expect(rulerStepFrames(0, 30)).toBe(30);
  });
  it("thumbSlots: 固定thumbW平铺,槽位中心采样源内秒数", () => {
    const s = thumbSlots(0, 3000, 400, 30, 100); // 100秒clip,400px宽,thumb=100px
    expect(s.map((x) => x.offsetX)).toEqual([0, 100, 200, 300]);
    // 秒数随槽位递增
    expect(s[0].sec).toBeLessThan(s[3].sec);
    // 窄clip: wClip<thumbW → 仅1个槽位
    const narrow = thumbSlots(0, 300, 50, 30, 100);
    expect(narrow.length).toBe(1);
    // 退化输入安全
    expect(thumbSlots(0, 100, 0, 30, 100)).toEqual([]);
    expect(thumbSlots(0, 100, 100, 30, 0)).toEqual([]);
  });
  it("scrollFrameForOffset: 移动后让目标片段内同一相对帧落在中线(bug2)", () => {
    // 移动后新顺序 [C(50), D(80), A(100)]，clipStarts=[0,50,130]
    const moved = [
      { id: 2, source_id: 11, in_frame: 0, out_frame: 50, sort_order: 0 },
      { id: 3, source_id: 12, in_frame: 0, out_frame: 80, sort_order: 1 },
      { id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 2 },
    ];
    // A 新起点=130，组内偏移 20，中线偏移 98 → 130+20-98=52
    expect(scrollFrameForOffset(moved, 1, 20, 98)).toBe(52);
    // 找不到片段 → 0
    expect(scrollFrameForOffset(moved, 999, 20, 98)).toBe(0);
    // 钳到 >=0
    expect(scrollFrameForOffset(moved, 2, 0, 98)).toBe(0);
  });
  it("stripTileIndex: 源秒映射到 sprite sheet 的 sheet/col/row(10x10)", () => {
    expect(stripTileIndex(0)).toEqual({ sheet: 0, col: 0, row: 0 });
    expect(stripTileIndex(5)).toEqual({ sheet: 0, col: 5, row: 0 });
    expect(stripTileIndex(10)).toEqual({ sheet: 0, col: 0, row: 1 });
    expect(stripTileIndex(100)).toEqual({ sheet: 1, col: 0, row: 0 });
    expect(stripTileIndex(105)).toEqual({ sheet: 1, col: 5, row: 0 });
    expect(stripTileIndex(-3)).toEqual({ sheet: 0, col: 0, row: 0 }); // 负数钳到0
  });
});

// 秒基准时间线（混合 fps）：每段跨度 = (out-in)/源fps 秒
const secClips = [
  { id: 1, source_id: 10, in_frame: 0, out_frame: 240, sort_order: 0 }, // 24fps → 10s
  { id: 2, source_id: 11, in_frame: 0, out_frame: 360, sort_order: 1 }, // 60fps → 6s
];
const secSources = [
  { id: 10, status: "ready", proxy_path: "", duration_sec: 10, path: "", fps: 24 },
  { id: 11, status: "ready", proxy_path: "", duration_sec: 6, path: "", fps: 60 },
];

describe("timelineMath 秒基准", () => {
  it("clipDurSec: 按源 fps 把帧长换算为秒，无效 fps 回退 30", () => {
    expect(clipDurSec(secClips[0], secSources)).toBeCloseTo(10);
    expect(clipDurSec(secClips[1], secSources)).toBeCloseTo(6);
    // 源缺失/无 fps → 回退 30：300/30=10
    expect(clipDurSec({ id: 9, source_id: 99, in_frame: 0, out_frame: 300, sort_order: 0 }, secSources)).toBeCloseTo(10);
  });
  it("clipStartsSec / totalSec: 累计秒、总秒", () => {
    expect(clipStartsSec(secClips, secSources)).toEqual([0, 10]);
    expect(totalSec(secClips, secSources)).toBeCloseTo(16);
  });
  it("clipAtSec: 按秒定位片段(混合 fps)", () => {
    expect(clipAtSec(secClips, secSources, 0)?.id).toBe(1);
    expect(clipAtSec(secClips, secSources, 9.9)?.id).toBe(1);
    expect(clipAtSec(secClips, secSources, 10)?.id).toBe(2);
    expect(clipAtSec(secClips, secSources, 15.9)?.id).toBe(2);
  });
  it("secToX / xToSec 互逆(秒不取整)", () => {
    expect(secToX(10, 20, 0)).toBe(200);
    expect(secToX(10, 20, 5)).toBe(100);
    expect(xToSec(200, 20, 0)).toBeCloseTo(10);
    expect(xToSec(100, 20, 5)).toBeCloseTo(10);
  });
  it("dragScrollSec: 拖动换算到秒(允许负)", () => {
    expect(dragScrollSec(0, -80, 20)).toBeCloseTo(4);
    expect(dragScrollSec(0, 80, 20)).toBeCloseTo(-4);
    expect(dragScrollSec(10, 200, 20)).toBeCloseTo(0);
  });
  it("zoomAnchorScrollSec: 缩放保持中线秒不变", () => {
    expect(zoomAnchorScrollSec(0, 195, 20, 40)).toBeCloseTo(4.875);
  });
  it("rulerLabelSec: 时间格式 MM:SS / HH:MM:SS", () => {
    expect(rulerLabelSec(0)).toBe("00:00");
    expect(rulerLabelSec(95)).toBe("01:35");
    expect(rulerLabelSec(3725)).toBe("01:02:05");
  });
  it("rulerStepSec: 选出使间距>=minLabelPx 的整齐秒步长", () => {
    expect(rulerStepSec(50, 48)).toBe(1);
    expect(rulerStepSec(10, 48)).toBe(5);
    expect(rulerStepSec(0)).toBe(1);
  });
  it("snapSec: 阈值内吸附", () => {
    expect(snapSec(9.9, [0, 10, 16], 0.2)).toBeCloseTo(10);
    expect(snapSec(9.0, [0, 10, 16], 0.2)).toBeCloseTo(9);
  });
  it("scrollSecForOffset: 移动后让目标片段内同一相对秒落回中线", () => {
    // clip2 起点 10s，组内偏移 2s，中线偏移 4.875s → 10+2-4.875=7.125
    expect(scrollSecForOffset(secClips, secSources, 2, 2, 4.875)).toBeCloseTo(7.125);
    expect(scrollSecForOffset(secClips, secSources, 999, 2, 4.875)).toBe(0);
  });
});
