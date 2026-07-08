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
  // 切片85 P2-3：负数 shortSide / "0:0" / MAX_SAFE_INTEGER 边界
  // 验证纯函数在极端输入下的实际行为（而非防御性兜底——这些是真实可能的自定义输入）
  it("outputDims 极端边界：负数/0:0/MAX_SAFE_INTEGER", () => {
    // 负奇数 shortSide：even(-1) = (-1 % 2 !== 0 ? -1+1 : -1) = 0，long=even(round(0*16/9))=0 → [0,0]
    expect(outputDims("16:9", -1)).toEqual([0, 0]);
    // 负偶数 shortSide：even(-1080) = -1080（偶数不变），long=even(round(-1080*16/9))=even(-1920)=-1920 → [-1920,-1080]
    // 实际行为：负偶数保持负值（非防御性兜底， documenting 真实计算结果）
    expect(outputDims("16:9", -1080)).toEqual([-1920, -1080]);
    // "0:0"：x=0/y=0 都不满足 > 0，a/b 保持默认 16/9
    expect(outputDims("0:0", 1080)).toEqual([1920, 1080]);
    // 负比例 "16:-9"：y=-9 不满足 > 0，b 保持默认 9
    expect(outputDims("16:-9", 1080)).toEqual([1920, 1080]);
    // MAX_SAFE_INTEGER：finite 且 > 0，会计算超大偶数（验证不崩溃）
    const max = Number.MAX_SAFE_INTEGER;
    const r = outputDims("16:9", max);
    expect(r[0]).toBeGreaterThan(0);
    expect(r[1]).toBeGreaterThan(0);
    // even(max) 可能溢出但 JS 数字不崩溃，仅验证返回有限数
    expect(Number.isFinite(r[0])).toBe(true);
    expect(Number.isFinite(r[1])).toBe(true);
  });
});
