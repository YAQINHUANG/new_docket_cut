import { describe, it, expect } from "vitest";
import { fmtDuration, fmtBitrate, fileFormat, displayDims, fmtDims } from "./mediaFmt";

describe("mediaFmt", () => {
  it("fmtDuration: 秒 → M:SS / H:MM:SS", () => {
    expect(fmtDuration(0)).toBe("0:00");
    expect(fmtDuration(95)).toBe("1:35");
    expect(fmtDuration(3725)).toBe("1:02:05");
  });
  it("fmtBitrate: bps → Mbps/kbps，无效为空", () => {
    expect(fmtBitrate(8_000_000)).toBe("8.0 Mbps");
    expect(fmtBitrate(800_000)).toBe("800 kbps");
    expect(fmtBitrate(0)).toBe("");
    expect(fmtBitrate(undefined)).toBe("");
  });
  it("fileFormat: 从路径取扩展名(大写)，无扩展名为空", () => {
    expect(fileFormat("/app/media/a.mp4")).toBe("MP4");
    expect(fileFormat("b.MOV")).toBe("MOV");
    expect(fileFormat("noext")).toBe("");
  });

  it("displayDims: rotation=90/270 的手机竖屏素材按显示尺寸交换宽高", () => {
    expect(displayDims(3840, 2160, 270)).toEqual({ width: 2160, height: 3840 });
    expect(displayDims(568, 320, 90)).toEqual({ width: 320, height: 568 });
    expect(displayDims(1920, 1080, 0)).toEqual({ width: 1920, height: 1080 });
    expect(displayDims(1920, 1080, -90)).toEqual({ width: 1080, height: 1920 });
  });

  it("fmtDims: 显示 rotation 修正后的分辨率", () => {
    expect(fmtDims(3840, 2160, 270)).toBe("2160×3840");
    expect(fmtDims(0, 2160, 270)).toBe("");
  });
});
