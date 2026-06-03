import { describe, it, expect } from "vitest";
import { frameToX, xToFrame, clipAtFrame, snapFrame, clipStarts, totalFrames, boundaries,
  dragScrollFrame, pinchZoom, zoomAnchorScroll, stripTileIndex, rulerLabel } from "./timelineMath";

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
  it("stripTileIndex: 源秒映射到 sprite sheet 的 sheet/col/row(10x10)", () => {
    expect(stripTileIndex(0)).toEqual({ sheet: 0, col: 0, row: 0 });
    expect(stripTileIndex(5)).toEqual({ sheet: 0, col: 5, row: 0 });
    expect(stripTileIndex(10)).toEqual({ sheet: 0, col: 0, row: 1 });
    expect(stripTileIndex(100)).toEqual({ sheet: 1, col: 0, row: 0 });
    expect(stripTileIndex(105)).toEqual({ sheet: 1, col: 5, row: 0 });
    expect(stripTileIndex(-3)).toEqual({ sheet: 0, col: 0, row: 0 }); // 负数钳到0
  });
});
