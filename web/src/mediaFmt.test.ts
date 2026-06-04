import { describe, it, expect } from "vitest";
import { fmtDuration, fmtBitrate, fileFormat } from "./mediaFmt";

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
});
