import { describe, it, expect } from "vitest";
import type { Clip, Source } from "./api";
import { pinchZoom, stripTileIndex, thumbSlots } from "./timelineMath";
import { clipDurSec, clipStartsSec, totalSec, clipAtSec, secToX, xToSec,
  dragScrollSec, zoomAnchorScrollSec, rulerLabelSec, rulerStepSec, snapSec,
  scrollSecForOffset, fpsOfClip } from "./timelineMath";

/* eslint-disable @typescript-eslint/no-explicit-any -- 这些夹具故意省略可选/历史字段，验证运行时回退逻辑。 */

describe("timelineMath 通用", () => {
  it("pinchZoom: 双指距离比例缩放，钳到 [min,max]", () => {
    expect(pinchZoom(2, 100, 200)).toBe(4);
    expect(pinchZoom(2, 100, 50)).toBe(1);
    expect(pinchZoom(2, 0, 200)).toBe(2);
    expect(pinchZoom(10, 100, 100000, 0.01, 100)).toBe(100);
    expect(pinchZoom(1, 100, 0.01, 0.01, 100)).toBe(0.01); // 低于下限 => 钳到 0.01
  });
  it("thumbSlots: 固定thumbW平铺,槽位中心采样源内秒数", () => {
    const s = thumbSlots(0, 3000, 400, 30, 100); // 100秒clip,400px宽,thumb=100px
    expect(s.map((x) => x.offsetX)).toEqual([0, 100, 200, 300]);
    expect(s[0].sec).toBeLessThan(s[3].sec);
    const narrow = thumbSlots(0, 300, 50, 30, 100);
    expect(narrow.length).toBe(1);
    expect(thumbSlots(0, 100, 0, 30, 100)).toEqual([]);
    expect(thumbSlots(0, 100, 100, 30, 0)).toEqual([]);
  });
  it("stripTileIndex: 源秒映射到 sprite sheet 的 sheet/col/row(10x10)", () => {
    expect(stripTileIndex(0)).toEqual({ sheet: 0, col: 0, row: 0 });
    expect(stripTileIndex(5)).toEqual({ sheet: 0, col: 5, row: 0 });
    expect(stripTileIndex(10)).toEqual({ sheet: 0, col: 0, row: 1 });
    expect(stripTileIndex(100)).toEqual({ sheet: 1, col: 0, row: 0 });
    expect(stripTileIndex(105)).toEqual({ sheet: 1, col: 5, row: 0 });
    expect(stripTileIndex(-3)).toEqual({ sheet: 0, col: 0, row: 0 }); // 负数钳到0
  });
});

// 秒基准时间线（混合 fps）：每段跨度 = (out-in)/源fps 秒
const secClips = [
  { id: 1, source_id: 10, in_frame: 0, out_frame: 240, sort_order: 0 }, // 24fps → 10s
  { id: 2, source_id: 11, in_frame: 0, out_frame: 360, sort_order: 1 }, // 60fps → 6s
];
const secSources = [
  { id: 10, status: "ready", proxy_path: "", duration_sec: 10, path: "", fps: 24 },
  { id: 11, status: "ready", proxy_path: "", duration_sec: 6, path: "", fps: 60 },
];

describe("timelineMath 秒基准", () => {
  it("clipDurSec: 按源 fps 把帧长换算为秒，无效 fps 回退 30", () => {
    expect(clipDurSec(secClips[0], secSources)).toBeCloseTo(10);
    expect(clipDurSec(secClips[1], secSources)).toBeCloseTo(6);
    expect(clipDurSec({ id: 9, source_id: 99, in_frame: 0, out_frame: 300, sort_order: 0 }, secSources)).toBeCloseTo(10);
  });
  it("clipStartsSec / totalSec: 累计秒、总秒", () => {
    expect(clipStartsSec(secClips, secSources)).toEqual([0, 10]);
    expect(totalSec(secClips, secSources)).toBeCloseTo(16);
  });
  it("clipAtSec: 按秒定位片段(混合 fps)", () => {
    expect(clipAtSec(secClips, secSources, 0)?.id).toBe(1);
    expect(clipAtSec(secClips, secSources, 9.9)?.id).toBe(1);
    expect(clipAtSec(secClips, secSources, 10)?.id).toBe(2);
    expect(clipAtSec(secClips, secSources, 15.9)?.id).toBe(2);
  });
  it("secToX / xToSec 互逆(秒不取整)", () => {
    expect(secToX(10, 20, 0)).toBe(200);
    expect(secToX(10, 20, 5)).toBe(100);
    expect(xToSec(200, 20, 0)).toBeCloseTo(10);
    expect(xToSec(100, 20, 5)).toBeCloseTo(10);
  });
  it("dragScrollSec: 拖动换算到秒(允许负)", () => {
    expect(dragScrollSec(0, -80, 20)).toBeCloseTo(4);
    expect(dragScrollSec(0, 80, 20)).toBeCloseTo(-4);
    expect(dragScrollSec(10, 200, 20)).toBeCloseTo(0);
  });
  it("zoomAnchorScrollSec: 缩放保持中线秒不变", () => {
    expect(zoomAnchorScrollSec(0, 195, 20, 40)).toBeCloseTo(4.875);
  });
  it("rulerLabelSec: 时间格式 MM:SS / HH:MM:SS", () => {
    expect(rulerLabelSec(0)).toBe("00:00");
    expect(rulerLabelSec(95)).toBe("01:35");
    expect(rulerLabelSec(3725)).toBe("01:02:05");
  });
  it("rulerStepSec: 选出使间距>=minLabelPx 的整齐秒步长", () => {
    expect(rulerStepSec(50, 48)).toBe(1);
    expect(rulerStepSec(10, 48)).toBe(5);
    expect(rulerStepSec(0)).toBe(1);
  });
  it("snapSec: 阈值内吸附", () => {
    expect(snapSec(9.9, [0, 10, 16], 0.2).value).toBeCloseTo(10);
    expect(snapSec(9.9, [0, 10, 16], 0.2).snapped).toBe(true);
    expect(snapSec(9.0, [0, 10, 16], 0.2).snapped).toBe(false);
  });
  it("snapSec: 空targets", () => {
    const r = snapSec(5, [], 0.2);
    expect(r.value).toBeCloseTo(5);
    expect(r.snapped).toBe(false);
  });
  it("scrollSecForOffset: 移动后让目标片段内同一相对秒落回中线(允许负值贴到开头)", () => {
    expect(scrollSecForOffset(secClips, secSources, 2, 2, 4.875)).toBeCloseTo(7.125);
    expect(scrollSecForOffset(secClips, secSources, 999, 2, 4.875)).toBe(0); // 找不到→0
    // 片段在最前(start=0)且组内偏移<中线偏移 → 返回负值(不钳到0)，使播放头能贴到时间线开头(issue1)
    expect(scrollSecForOffset(secClips, secSources, 1, 1, 4.875)).toBeCloseTo(-3.875);
  });
});

describe("fps rounding consistency", () => {
  it("fpsOf 对 29.97 返回 30（与后端 effectiveFPS 一致）", () => {
    const sources: Source[] = [{ id: 1, fps: 29.97 } as any];
    const clip: Clip = { in_frame: 0, out_frame: 300, source_id: 1 } as any;
    const dur = clipDurSec(clip, sources);
    expect(dur).toBe(10); // 300/30=10, not 300/29.97=10.01
  });

  it("fpsOf 对 23.976 返回 24", () => {
    const sources: Source[] = [{ id: 1, fps: 23.976 } as any];
    const clip: Clip = { in_frame: 0, out_frame: 240, source_id: 1 } as any;
    const dur = clipDurSec(clip, sources);
    expect(dur).toBe(10); // 240/24=10, not 240/23.976=10.01
  });

  it("fpsOf 对无效 fps(0/undefined/缺失源)回退 30（与后端 effectiveFPS 一致，后端 default_fps 默认 30）", () => {
    // source.fps = 0 → 回退 30
    const zeroFpsSources: Source[] = [{ id: 1, fps: 0 } as any];
    const clip0: Clip = { in_frame: 0, out_frame: 300, source_id: 1 } as any;
    expect(clipDurSec(clip0, zeroFpsSources)).toBeCloseTo(10); // 300/30=10

    // source.fps = undefined → 回退 30
    const undefFpsSources: Source[] = [{ id: 1 } as any];
    const clipUndef: Clip = { in_frame: 0, out_frame: 300, source_id: 1 } as any;
    expect(clipDurSec(clipUndef, undefFpsSources)).toBeCloseTo(10);

    // 源不存在 → 回退 30
    const clipMissing: Clip = { in_frame: 0, out_frame: 300, source_id: 999 } as any;
    expect(clipDurSec(clipMissing, zeroFpsSources)).toBeCloseTo(10);
  });
});

describe("fpsOfClip priority", () => {
  it("clip.frame_fps 优先于 source.fps", () => {
    const sources: Source[] = [{ id: 1, fps: 30 } as any];
    const clip: Clip = { in_frame: 0, out_frame: 300, source_id: 1, frame_fps: 60 } as any;
    const dur = clipDurSec(clip, sources);
    expect(dur).toBe(5); // 300/60=5, not 300/30=10
  });

  it("clip.frame_fps 缺失时回退到 source.fps", () => {
    const sources: Source[] = [{ id: 1, fps: 30 } as any];
    const clip: Clip = { in_frame: 0, out_frame: 300, source_id: 1 } as any;
    const dur = clipDurSec(clip, sources);
    expect(dur).toBe(10); // 300/30=10
  });

  it("clip.frame_fps=0 时回退到 source.fps", () => {
    const sources: Source[] = [{ id: 1, fps: 60 } as any];
    const clip: Clip = { in_frame: 0, out_frame: 300, source_id: 1, frame_fps: 0 } as any;
    const dur = clipDurSec(clip, sources);
    expect(dur).toBe(5); // 300/60=5
  });

  it("fpsOfClip 直接调用: frame_fps 优先, 缺失/无效回退 source.fps(四舍五入)/30", () => {
    const sources: Source[] = [{ id: 1, fps: 30 } as any, { id: 2, fps: 29.97 } as any];
    expect(fpsOfClip({ source_id: 1, frame_fps: 60 } as any, sources)).toBe(60); // frame_fps 优先
    expect(fpsOfClip({ source_id: 1, frame_fps: 0 } as any, sources)).toBe(30); // 0 无效→source.fps
    expect(fpsOfClip({ source_id: 1 } as any, sources)).toBe(30); // 缺失→source.fps
    expect(fpsOfClip({ source_id: 2 } as any, sources)).toBe(30); // 29.97→Math.round=30
    expect(fpsOfClip({ source_id: 999 } as any, sources)).toBe(30); // 源不存在→30
  });

  it("P2-TEST-7: frame_fps 小数(29.97)不四舍五入，原样返回（与 source.fps 路径有意不对称）", () => {
    const sources: Source[] = [{ id: 1, fps: 30 } as any];
    // frame_fps 路径：原样返回 29.97，不 Math.round
    expect(fpsOfClip({ source_id: 1, frame_fps: 29.97 } as any, sources)).toBe(29.97);
    // 对比：source.fps=29.97 经 fpsOf 会被 Math.round 成 30（已在上一用例覆盖）
  });

  it("P2-TEST-7b: frame_fps=29.97 时 clipDurSec 用 29.97 计算（不取整为 30）", () => {
    const sources: Source[] = [{ id: 1, fps: 30 } as any];
    const clip: Clip = { in_frame: 0, out_frame: 2997, source_id: 1, frame_fps: 29.97 } as any;
    // 2997 / 29.97 = 100，而非 2997 / 30 = 99.9
    expect(clipDurSec(clip, sources)).toBeCloseTo(100);
  });

  it("P2-TEST-7c: frame_fps=0 回退到 source.fps", () => {
    const sources: Source[] = [{ id: 1, fps: 60 } as any];
    // fpsOfClip: frame_fps=0 视为无效，回退到 source.fps
    expect(fpsOfClip({ source_id: 1, frame_fps: 0 } as any, sources)).toBe(60);
    // clipDurSec: frame_fps=0 时也用 source.fps
    const clip: Clip = { in_frame: 0, out_frame: 300, source_id: 1, frame_fps: 0 } as any;
    expect(clipDurSec(clip, sources)).toBe(5); // 300/60=5
  });
});

describe("clipDurSec speed factor", () => {
  it("clipDurSec divides by speed", () => {
    const sources: Source[] = [{ id: 1, fps: 30 } as any];
    const clip: Clip = { id: 1, source_id: 1, sort_order: 0, in_frame: 0, out_frame: 300, frame_fps: 30, speed: 2.0 } as any;
    // 300 frames / 30 fps = 10 sec, / 2x speed = 5 sec
    expect(clipDurSec(clip, sources)).toBe(5);
  });

  it("clipDurSec defaults speed to 1 when missing", () => {
    const sources: Source[] = [{ id: 1, fps: 30 } as any];
    const clip: Clip = { id: 1, source_id: 1, sort_order: 0, in_frame: 0, out_frame: 300, frame_fps: 30 } as any;
    expect(clipDurSec(clip, sources)).toBe(10);
  });

  it("clipDurSec handles 0.5x speed (doubles duration)", () => {
    const sources: Source[] = [{ id: 1, fps: 30 } as any];
    const clip: Clip = { id: 1, source_id: 1, sort_order: 0, in_frame: 0, out_frame: 300, frame_fps: 30, speed: 0.5 } as any;
    // 300/30 = 10s, / 0.5 = 20s
    expect(clipDurSec(clip, sources)).toBe(20);
  });
});
