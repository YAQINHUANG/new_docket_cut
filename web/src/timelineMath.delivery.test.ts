import { sourceFrameAt, splitFrameOffset, stepFrameSec } from "./timelineMath";
import { describe, expect, it } from "vitest";
import { thumbSlots } from "./timelineMath";

// 独立保留原完整生成算法，再按原包含边界的相交条件过滤。
function originalSlots(input: number, out: number, width: number, fps: number, thumbWidth: number) {
  if (width <= 0 || thumbWidth <= 0) return [];
  const result = [];
  for (let k = 0; k < Math.max(1, Math.ceil(width / thumbWidth)); k++) {
    const fraction = Math.min(k * thumbWidth + thumbWidth / 2, width) / width;
    result.push({ offsetX: k * thumbWidth, sec: Math.max(0, Math.floor((input + fraction * (out - input)) / (fps > 0 ? fps : 30))) });
  }
  return result;
}

describe("F4 可见缩略图槽位", () => {
  it("与原完整算法过滤后的原索引、源秒和包含相交边界完全相同", () => {
    for (const width of [1, 50, 100, 101, 1001, 100000]) {
      for (const thumbWidth of [8, 60, 100]) {
        for (const fps of [0, 24, 29.97, 60]) {
          for (const left of [-width - 1, -100, 0, 60, 100, width - 50, width + 1]) {
            const right = left + 780;
            const expected = originalSlots(97, 30123, width, fps, thumbWidth)
              .filter(slot => slot.offsetX + thumbWidth >= left && slot.offsetX <= right);
            expect(thumbSlots(97, 30123, width, fps, thumbWidth, left, right)).toEqual(expected);
          }
        }
      }
    }
  });
  it("生成量只取决于可见宽度，长片段高缩放无需分配整段槽位", () => {
    const width = 2_000_000;
    expect(thumbSlots(0, 108000, width, 30, 60).length).toBe(33334);
    const visible = thumbSlots(0, 108000, width, 30, 60, 1_000_000, 1_000_780);
    expect(visible.length).toBeLessThanOrEqual(15);
    expect(visible[0].offsetX).toBe(999960);
  });
});

it("F4 记录同输入的完整生成与可见生成数量和纯函数耗时", () => {
  const samples = (run: () => unknown) => {
    for (let warm = 0; warm < 5; warm++) run();
    const times: number[] = [];
    for (let trial = 0; trial < 31; trial++) {
      const start = performance.now();
      run();
      times.push(performance.now() - start);
    }
    times.sort((a, b) => a - b);
    return { samples: times.length, median_ms: times[15], p95_ms: times[29] };
  };
  for (const width of [200_000, 2_000_000]) {
    const left = width / 2;
    const original = () => originalSlots(0, 108000, width, 30, 60).filter(slot => slot.offsetX + 60 >= left && slot.offsetX <= left + 780);
    const visible = () => thumbSlots(0, 108000, width, 30, 60, left, left + 780);
    expect(visible()).toEqual(original());
    console.info("F4_PURE_FUNCTION_BENCHMARK", JSON.stringify({ width, viewport_px: 780, full_slots: Math.ceil(width / 60), visible_slots: visible().length,
      original: samples(original), visible: samples(visible), evidence_level: "纯函数，不代表浏览器Canvas或实体触控" }));
  }
});

describe("S3 跨帧率的逐帧选择", () => {
  it.each([24, 25, 30, 50, 60])("在裁剪和 2 倍速片段上按原始帧计数（%d fps）", fps => {
    const clips = [
      { id: 1, source_id: 1, in_frame: 12, out_frame: 12 + fps, frame_fps: fps, sort_order: 0, speed: 2 },
      { id: 2, source_id: 2, in_frame: 25, out_frame: 50, frame_fps: 25, sort_order: 1 },
    ];
    const lastFrame = (fps - 1) / fps / 2;
    expect(stepFrameSec(clips, [], 0, 1)).toBeCloseTo(1 / fps / 2, 10);
    expect(stepFrameSec(clips, [], lastFrame, 1)).toBeCloseTo(0.5, 10);
    expect(stepFrameSec(clips, [], 0.5, -1)).toBeCloseTo(lastFrame, 10);
    expect(stepFrameSec(clips, [], lastFrame, 2)).toBeCloseTo(0.54, 10);
    expect(stepFrameSec(clips, [], 0, -1)).toBe(0);
  });
});

it("25 fps 的 2x 定格按显式秒数步进，并在边界切换正常片段的速率", () => {
  const held = { id: 1, source_id: 1, in_frame: 12, out_frame: 13, frame_fps: 25, sort_order: 0, speed: 2, freeze_duration_sec: 1 };
  const moving = { ...held, id: 2, out_frame: 62, sort_order: 1, freeze_duration_sec: 0 };
  expect(stepFrameSec([held, moving], [], 0.48, 1)).toBeCloseTo(0.52, 10);
  expect(stepFrameSec([held, moving], [], 0.52, -1)).toBeCloseTo(0.48, 10);
  expect(stepFrameSec([held, moving], [], 0.96, 1)).toBeCloseTo(1, 10);
  expect(stepFrameSec([held, moving], [], 1, -1)).toBeCloseTo(0.96, 10);
  expect(stepFrameSec([held, moving], [], 1, 1)).toBeCloseTo(1.02, 10);
  expect(sourceFrameAt(held, 0.52, 25)).toBe(12);
  expect(splitFrameOffset(held, 25, 0.60)).toBe(15);
  expect(splitFrameOffset(held, 25, 0)).toBeNull();
  expect(splitFrameOffset(held, 25, 1)).toBeNull();
  expect(splitFrameOffset(moving, 25, 0.60)).toBe(30);
});
