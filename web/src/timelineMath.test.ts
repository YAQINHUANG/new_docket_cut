import { describe, it, expect } from "vitest";
import { frameToX, xToFrame, clipAtFrame, snapFrame, clipStarts, totalFrames, boundaries } from "./timelineMath";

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
});
