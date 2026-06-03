import { describe, it, expect } from "vitest";
import { outputDims, resolutionOptions } from "./exportDims";

describe("exportDims", () => {
  it("outputDims 与后端一致：按比例+短边计算偶数宽高", () => {
    expect(outputDims("16:9", 1080)).toEqual([1920, 1080]);
    expect(outputDims("9:16", 1080)).toEqual([1080, 1920]);
    expect(outputDims("1:1", 1080)).toEqual([1080, 1080]);
    expect(outputDims("", 720)).toEqual([1280, 720]); // 默认 16:9
  });
  it("outputDims：4K 固定 4096×2160(竖屏 2160×4096)", () => {
    expect(outputDims("16:9", 2160)).toEqual([4096, 2160]);
    expect(outputDims("9:16", 2160)).toEqual([2160, 4096]);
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
});
