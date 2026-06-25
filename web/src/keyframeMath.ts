import type { Keyframe } from "./api";

// 在时间 t 处对指定属性进行关键帧插值
export function interpolateKeyframes(kfs: Keyframe[], property: string, t: number): number | null {
  const filtered = kfs.filter(k => k.property === property).sort((a, b) => a.time_sec - b.time_sec);
  if (filtered.length === 0) return null;
  if (filtered.length === 1) return filtered[0].value;
  if (t <= filtered[0].time_sec) return filtered[0].value;
  if (t >= filtered[filtered.length - 1].time_sec) return filtered[filtered.length - 1].value;
  for (let i = 0; i < filtered.length - 1; i++) {
    if (t >= filtered[i].time_sec && t < filtered[i + 1].time_sec) {
      // 除零防护：两个关键帧 time_sec 相同时返回前一个值，避免 NaN (H4)
      const dt = filtered[i + 1].time_sec - filtered[i].time_sec;
      if (dt <= 0) { return filtered[i].value; }
      let p = (t - filtered[i].time_sec) / dt;
      switch (filtered[i].easing) {
        case "ease_in": p = p * p; break;
        case "ease_out": p = 1 - (1 - p) * (1 - p); break;
        case "ease_in_out": p = p < 0.5 ? 2 * p * p : 1 - Math.pow(-2 * p + 2, 2) / 2; break;
      }
      return filtered[i].value + (filtered[i + 1].value - filtered[i].value) * p;
    }
  }
  return filtered[filtered.length - 1].value;
}

// 检查指定属性在时间 t 处是否有关键帧
export function hasKeyframeAt(kfs: Keyframe[], property: string, t: number, tolerance = 0.05): boolean {
  return kfs.some(k => k.property === property && Math.abs(k.time_sec - t) < tolerance);
}
