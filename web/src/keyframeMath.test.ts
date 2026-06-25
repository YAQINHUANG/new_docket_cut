import { describe, it, expect } from "vitest";
import { interpolateKeyframes, hasKeyframeAt } from "./keyframeMath";
import type { Keyframe } from "./api";

// 辅助：构造关键帧
const kf = (id: number, clip_id: number, property: string, time_sec: number, value: number, easing: string = "linear"): Keyframe =>
  ({ id, clip_id, property, time_sec, value, easing });

describe("interpolateKeyframes", () => {
  it("空数组返回 null", () => {
    expect(interpolateKeyframes([], "scale", 1)).toBeNull();
  });

  it("单个关键帧返回该值", () => {
    const kfs = [kf(1, 1, "scale", 0, 2)];
    expect(interpolateKeyframes(kfs, "scale", 0)).toBe(2);
    expect(interpolateKeyframes(kfs, "scale", 5)).toBe(2);
  });

  it("t 在首帧之前返回首帧值", () => {
    const kfs = [kf(1, 1, "scale", 2, 10), kf(2, 1, "scale", 4, 20)];
    expect(interpolateKeyframes(kfs, "scale", 0)).toBe(10);
    expect(interpolateKeyframes(kfs, "scale", 1)).toBe(10);
  });

  it("t 在末帧之后返回末帧值", () => {
    const kfs = [kf(1, 1, "scale", 2, 10), kf(2, 1, "scale", 4, 20)];
    expect(interpolateKeyframes(kfs, "scale", 5)).toBe(20);
    expect(interpolateKeyframes(kfs, "scale", 100)).toBe(20);
  });

  it("linear 缓动线性插值", () => {
    const kfs = [kf(1, 1, "scale", 0, 0), kf(2, 1, "scale", 10, 100)];
    expect(interpolateKeyframes(kfs, "scale", 5)).toBeCloseTo(50);
    expect(interpolateKeyframes(kfs, "scale", 2.5)).toBeCloseTo(25);
  });

  it("ease_in 缓动：前半段较慢", () => {
    const kfs = [kf(1, 1, "scale", 0, 0, "ease_in"), kf(2, 1, "scale", 10, 100)];
    const v = interpolateKeyframes(kfs, "scale", 5);
    // p=0.5, ease_in: p*p=0.25 → 25
    expect(v).toBeCloseTo(25);
  });

  it("ease_out 缓动：后半段较慢", () => {
    const kfs = [kf(1, 1, "scale", 0, 0, "ease_out"), kf(2, 1, "scale", 10, 100)];
    const v = interpolateKeyframes(kfs, "scale", 5);
    // p=0.5, ease_out: 1-(1-0.5)^2=0.75 → 75
    expect(v).toBeCloseTo(75);
  });

  it("ease_in_out 缓动", () => {
    const kfs = [kf(1, 1, "scale", 0, 0, "ease_in_out"), kf(2, 1, "scale", 10, 100)];
    const vMid = interpolateKeyframes(kfs, "scale", 5);
    // p=0.5, ease_in_out: 2*0.5*0.5=0.5 → 50
    expect(vMid).toBeCloseTo(50);
    const vQ = interpolateKeyframes(kfs, "scale", 2.5);
    // p=0.25, ease_in_out: 2*0.25*0.25=0.125 → 12.5
    expect(vQ).toBeCloseTo(12.5);
  });

  it("多关键帧：在中间区间正确插值", () => {
    const kfs = [
      kf(1, 1, "scale", 0, 0),
      kf(2, 1, "scale", 5, 50),
      kf(3, 1, "scale", 10, 100),
    ];
    expect(interpolateKeyframes(kfs, "scale", 2.5)).toBeCloseTo(25);
    expect(interpolateKeyframes(kfs, "scale", 7.5)).toBeCloseTo(75);
  });

  it("只过滤指定属性的关键帧", () => {
    const kfs = [
      kf(1, 1, "scale", 0, 10),
      kf(2, 1, "rotation", 0, 90),
      kf(3, 1, "scale", 5, 20),
    ];
    expect(interpolateKeyframes(kfs, "scale", 2.5)).toBeCloseTo(15);
    expect(interpolateKeyframes(kfs, "rotation", 2.5)).toBe(90); // 单帧
    expect(interpolateKeyframes(kfs, "brightness", 2.5)).toBeNull(); // 无此属性
  });

  it("无序关键帧自动排序后插值", () => {
    const kfs = [
      kf(2, 1, "scale", 10, 100),
      kf(1, 1, "scale", 0, 0),
    ];
    expect(interpolateKeyframes(kfs, "scale", 5)).toBeCloseTo(50);
  });

  it("H4: 两个 time_sec 相同的关键帧 → 返回前一个值而非 NaN(除零防护)", () => {
    const kfs = [
      kf(1, 1, "scale", 5, 10),
      kf(2, 1, "scale", 5, 20),
    ];
    // t=5 落在两个相同 time_sec 之间，dt=0 应返回前一个值 10，而非 NaN
    const v = interpolateKeyframes(kfs, "scale", 5);
    expect(v).toBe(10);
    expect(Number.isNaN(v)).toBe(false);
  });

  it("H4: 中间存在重复 time_sec 的多关键帧 → 不产生 NaN", () => {
    const kfs = [
      kf(1, 1, "scale", 0, 0),
      kf(2, 1, "scale", 5, 50),
      kf(3, 1, "scale", 5, 100),
      kf(4, 1, "scale", 10, 200),
    ];
    // t=5 在中间重复区间，应返回有效数值而非 NaN
    const v = interpolateKeyframes(kfs, "scale", 5);
    expect(Number.isNaN(v)).toBe(false);
    expect(typeof v).toBe("number");
  });
});

describe("hasKeyframeAt", () => {
  it("空数组返回 false", () => {
    expect(hasKeyframeAt([], "scale", 1)).toBe(false);
  });

  it("精确匹配返回 true", () => {
    const kfs = [kf(1, 1, "scale", 2.5, 10)];
    expect(hasKeyframeAt(kfs, "scale", 2.5)).toBe(true);
  });

  it("容差范围内匹配返回 true", () => {
    const kfs = [kf(1, 1, "scale", 2.5, 10)];
    expect(hasKeyframeAt(kfs, "scale", 2.52)).toBe(true);
    expect(hasKeyframeAt(kfs, "scale", 2.48)).toBe(true);
  });

  it("超出容差返回 false", () => {
    const kfs = [kf(1, 1, "scale", 2.5, 10)];
    expect(hasKeyframeAt(kfs, "scale", 2.6)).toBe(false);
    expect(hasKeyframeAt(kfs, "scale", 2.4)).toBe(false);
  });

  it("自定义容差", () => {
    const kfs = [kf(1, 1, "scale", 2.5, 10)];
    expect(hasKeyframeAt(kfs, "scale", 2.6, 0.2)).toBe(true);
    expect(hasKeyframeAt(kfs, "scale", 2.6, 0.05)).toBe(false);
  });

  it("只匹配指定属性", () => {
    const kfs = [
      kf(1, 1, "scale", 2.5, 10),
      kf(2, 1, "rotation", 2.5, 90),
    ];
    expect(hasKeyframeAt(kfs, "scale", 2.5)).toBe(true);
    expect(hasKeyframeAt(kfs, "rotation", 2.5)).toBe(true);
    expect(hasKeyframeAt(kfs, "brightness", 2.5)).toBe(false);
  });
});
