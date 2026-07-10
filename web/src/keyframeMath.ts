import type { Keyframe } from "./api";

// 在时间 t 处对指定属性进行关键帧插值
export function interpolateKeyframes(kfs: Keyframe[], property: string, t: number): number | null {
  const filtered = kfs.filter(k => k.property === property).sort((a, b) => a.time_sec - b.time_sec);
  return interpolateSorted(filtered, t);
}

// v4.2 P1-FE-1: 对已排序的关键帧数组进行插值，避免每次 filter+sort
export function interpolateSorted(sorted: Keyframe[], t: number): number | null {
  if (sorted.length === 0) return null;
  if (sorted.length === 1) return sorted[0].value;
  if (t <= sorted[0].time_sec) return sorted[0].value;
  if (t >= sorted[sorted.length - 1].time_sec) return sorted[sorted.length - 1].value;
  for (let i = 0; i < sorted.length - 1; i++) {
    if (t >= sorted[i].time_sec && t < sorted[i + 1].time_sec) {
      // 除零防护：两个关键帧 time_sec 相同时返回前一个值，避免 NaN (H4)
      const dt = sorted[i + 1].time_sec - sorted[i].time_sec;
      if (dt <= 0) { return sorted[i].value; }
      let p = (t - sorted[i].time_sec) / dt;
      switch (sorted[i].easing) {
        case "ease_in": p = p * p; break;
        case "ease_out": p = 1 - (1 - p) * (1 - p); break;
        case "ease_in_out": p = p < 0.5 ? 2 * p * p : 1 - Math.pow(-2 * p + 2, 2) / 2; break;
      }
      return sorted[i].value + (sorted[i + 1].value - sorted[i].value) * p;
    }
  }
  return sorted[sorted.length - 1].value;
}

// 检查指定属性在时间 t 处是否有关键帧
export function hasKeyframeAt(kfs: Keyframe[], property: string, t: number, tolerance = 0.05): boolean {
  return kfs.some(k => k.property === property && Math.abs(k.time_sec - t) < tolerance);
}
