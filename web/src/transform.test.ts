import { describe, it, expect } from "vitest";
import { cssTransform, timecode, fitScale } from "./transform";

describe("transform", () => {
  it("timecode floors seconds", () => {
    expect(timecode(95, 30)).toBe("00:00:03:05");
    expect(timecode(30, 30)).toBe("00:00:01:00");
  });
  it("fitScale contain/cover", () => {
    expect(fitScale(1920, 1080, 1080, 1920, "contain")).toBeCloseTo(
      1080 / 1920,
    );
    expect(fitScale(1920, 1080, 1080, 1920, "cover")).toBeCloseTo(1920 / 1080);
  });
  it("cssTransform composes rotate/flip", () => {
    const s = cssTransform({
      tx: 0.1,
      ty: 0,
      scale: 2,
      rotation: 90,
      flip_h: true,
      flip_v: false,
    });
    expect(s).toContain("rotate(90deg)");
    expect(s).toContain("scale(-2");
  });
});
