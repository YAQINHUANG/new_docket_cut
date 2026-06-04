import { describe, it, expect } from "vitest";
import { previewTransform, timecode, fitScale, applyPan, applyScale } from "./transform";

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
  it("previewTransform 使用与导出同源算法(居中+偏移+旋转)", () => {
    // 16:9 源(1920×1080)在 9:16 容器(390×692)中以 contain 方式显示
    const s = previewTransform(
      { tx: 0.1, ty: 0, scale: 2, rotation: 90, flip_h: true, flip_v: false },
      1920, 1080, 390, 692, "contain",
    );
    expect(s).toContain("rotate(90deg)");
    expect(s).toContain("scale(-1"); // flip_h → 负 x
  });
  it("applyPan 把 dx/dy 比例叠加到 tx/ty，其余不变", () => {
    const t = { tx: 0.1, ty: 0.1, scale: 1, rotation: 0, flip_h: false, flip_v: false };
    const r = applyPan(t, 0.05, -0.2);
    expect(r.tx).toBeCloseTo(0.15);
    expect(r.ty).toBeCloseTo(-0.1);
    expect(r.scale).toBe(1);
  });
  it("applyScale 在起始缩放上乘比例并钳到 [min,max]", () => {
    const t = { tx: 0, ty: 0, scale: 2, rotation: 0, flip_h: false, flip_v: false };
    expect(applyScale(t, 2, 1.5).scale).toBeCloseTo(3);
    expect(applyScale(t, 2, 100, 0.1, 10).scale).toBe(10); // 上限
    expect(applyScale(t, 2, 0.001, 0.1, 10).scale).toBe(0.1); // 下限
  });
});
