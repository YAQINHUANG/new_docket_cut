import { describe, it, expect } from "vitest";
import { previewTransform, previewGeometry, timecode, fitScale, applyPan, applyScale, applyRotation, colorFilter } from "./transform";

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
  it("fitScale srcW=0/srcH=0 防御性兜底返回 1（与后端 export.go 一致）", () => {
    expect(fitScale(0, 1080, 1920, 1080, "contain")).toBe(1);
    expect(fitScale(1920, 0, 1920, 1080, "contain")).toBe(1);
    expect(fitScale(0, 0, 1920, 1080, "cover")).toBe(1);
    expect(fitScale(-1, 1080, 1920, 1080, "contain")).toBe(1); // 负数也兜底
  });
  // 切片85 P2-4：独立断言负 srcH（原测试仅覆盖负 srcW，srcH 走同一 || 分支但需独立验证）
  it("fitScale 负 srcH 独立断言返回 1", () => {
    expect(fitScale(1080, -1, 1920, 1080, "contain")).toBe(1);
    expect(fitScale(1080, -1, 1920, 1080, "cover")).toBe(1);
    expect(fitScale(1080, -1, 1920, 1080, "blur")).toBe(1);
  });
  it("previewGeometry 使用与导出同源算法(居中+偏移+旋转)", () => {
    // 16:9 源(1920×1080)在 9:16 容器(390×692)中以 contain 方式显示
    const g = previewGeometry(
      { tx: 0.1, ty: 0, scale: 2, rotation: 90, flip_h: true, flip_v: false },
      1920, 1080, 390, 692, "contain",
    );
    expect(g.width).toBeCloseTo(780);
    expect(g.height).toBeCloseTo(438.75);
    expect(g.left).toBeCloseTo((390 - 780) / 2 + 39);
    expect(g.transform).toBe("rotate(90deg) scale(-1, 1)");
  });
  it("previewGeometry 将源视频按 contain 基础比例缩放到容器内", () => {
    const g = previewGeometry(
      { tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false },
      1920, 1080, 390, 692, "contain",
    );
    expect(g.width).toBeCloseTo(390);
    expect(g.height).toBeCloseTo(219.375);
    expect(g.left).toBeCloseTo(0);
    expect(g.top).toBeCloseTo((692 - 219.375) / 2);
  });
  it("previewTransform 只负责旋转和翻转", () => {
    expect(previewTransform({ tx: 0, ty: 0, scale: 2, rotation: 180, flip_h: true, flip_v: true }))
      .toBe("rotate(180deg) scale(-1, -1)");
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
  // v2.8 切片95 O-11：预览区双指旋转，在起始旋转角度上叠加角度增量
  it("applyRotation 旋转 90 度 → rotation 增加 90", () => {
    const t = { tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false };
    const r = applyRotation(t, 0, 90);
    expect(r.rotation).toBeCloseTo(90);
    // 其余字段不变
    expect(r.scale).toBe(1);
    expect(r.tx).toBe(0);
    expect(r.ty).toBe(0);
  });
  it("applyRotation 旋转 -45 度 → rotation 减少 45", () => {
    const t = { tx: 0.1, ty: 0.2, scale: 1.5, rotation: 30, flip_h: false, flip_v: false };
    const r = applyRotation(t, 30, -45);
    expect(r.rotation).toBeCloseTo(-15);
    // 其余字段不变
    expect(r.scale).toBe(1.5);
    expect(r.tx).toBeCloseTo(0.1);
    expect(r.ty).toBeCloseTo(0.2);
  });
});

describe("colorFilter", () => {
  it("全默认值返回 none", () => {
    expect(colorFilter()).toBe("none");
    expect(colorFilter(0, 1, 1, 0, 0)).toBe("none");
  });
  it("亮度变化生成 brightness 滤镜", () => {
    const f = colorFilter(0.5);
    expect(f).toContain("brightness(1.5)");
    expect(f).not.toBe("none");
  });
  it("对比度/饱和度变化生成对应滤镜", () => {
    const f = colorFilter(0, 1.5, 2);
    expect(f).toContain("contrast(1.5)");
    expect(f).toContain("saturate(2)");
  });
  it("正色温生成 sepia + 负 hue-rotate", () => {
    const f = colorFilter(0, 1, 1, 0.5, 0);
    expect(f).toContain("sepia(0.5)");
    expect(f).toContain("hue-rotate(-10deg)");
  });
  it("负色温生成正 hue-rotate（偏冷）", () => {
    const f = colorFilter(0, 1, 1, -0.5, 0);
    expect(f).toContain("hue-rotate(10deg)");
    expect(f).not.toContain("sepia");
  });
  it("色调变化生成 hue-rotate", () => {
    const f = colorFilter(0, 1, 1, 0, 0.5);
    expect(f).toContain("hue-rotate(15deg)");
  });
  it("blur 模式 fitScale 与 contain 一致", () => {
    expect(fitScale(1920, 1080, 1080, 1920, "blur")).toBeCloseTo(
      fitScale(1920, 1080, 1080, 1920, "contain"),
    );
  });
});
