import { describe, it, expect } from "vitest";
import { outputDims, resolutionOptions } from "./exportDims";

describe("exportDims", () => {
  it("outputDims 与后端一致：按比例+短边计算偶数宽高", () => {
    expect(outputDims("16:9", 1080)).toEqual([1920, 1080]);
    expect(outputDims("9:16", 1080)).toEqual([1080, 1920]);
    expect(outputDims("1:1", 1080)).toEqual([1080, 1080]);
    expect(outputDims("", 720)).toEqual([1280, 720]); // 默认 16:9
  });
  it("outputDims：4K 按输出比例计算(不再固定 4096×2160)", () => {
    expect(outputDims("16:9", 2160)).toEqual([3840, 2160]);
    expect(outputDims("9:16", 2160)).toEqual([2160, 3840]);
  });
  it("resolutionOptions：每档位带具体分辨率标签，随比例变化", () => {
    const wide = resolutionOptions("16:9");
    const o1080 = wide.find((o) => o.value === "1080p");
    expect(o1080?.label).toBe("1080p (1920×1080)");
    const tall = resolutionOptions("9:16");
    const t1080 = tall.find((o) => o.value === "1080p");
    expect(t1080?.label).toBe("1080p (1080×1920)");
    // 5 个档位 480p/720p/1080p/2k/4k
    expect(wide.map((o) => o.value)).toEqual(["480p", "720p", "1080p", "2k", "4k"]);
  });
  it("outputDims 边界：奇数偶数化/0/异常aspect/竖屏顺序", () => {
    // 奇数 shortSide 偶数化：1081→1082，long=even(round(1082*16/9))=even(1924)=1924
    expect(outputDims("16:9", 1081)).toEqual([1924, 1082]);
    // shortSide=0：even(0)=0，返回 [0,0]
    expect(outputDims("16:9", 0)).toEqual([0, 0]);
    // 异常 aspect 回退默认 16:9（split 后 length!=2 或 parseFloat NaN 时保留默认）
    expect(outputDims("16:9:1", 1080)).toEqual([1920, 1080]); // 3 段不解析
    expect(outputDims("abc", 1080)).toEqual([1920, 1080]); // 非数字回退
    expect(outputDims(":9", 1080)).toEqual([1920, 1080]); // 空第一段回退
    // 竖屏 aspect a<b 分支：返回 [short, long]
    expect(outputDims("9:16", 1080)).toEqual([1080, 1920]);
  });
});
