import type { Clip, Source } from "./api";

// ---- 通用手势/缩略图纯函数 ----

// 双指捏合：双指距离从 dist0 变到 dist1，按比例缩放，钳到 [min,max]（单位无关）。
export function pinchZoom(startPx: number, dist0: number, dist1: number, min = 0.01, max = 100): number {
  if (dist0 <= 0) return startPx;
  const next = startPx * (dist1 / dist0);
  return Math.min(max, Math.max(min, next));
}

// 固定像素宽缩略图槽位：在 clip 像素宽 wClip 内按固定 thumbW 平铺，
// 每个槽位采样其中心对应的"源内秒数"（按源 fps），使缩略图尺寸不随时间线缩放被挤压。
export function thumbSlots(
  clipInFrame: number, clipOutFrame: number,
  wClip: number, fps: number, thumbW: number,
  visibleStart = 0, visibleEnd = wClip,
): { offsetX: number; sec: number }[] {
  if (thumbW <= 0 || wClip <= 0) return [];
  if (fps <= 0) fps = 30;
  const lenFrames = clipOutFrame - clipInFrame;
  const n = Math.max(1, Math.ceil(wClip / thumbW));
  const slots: { offsetX: number; sec: number }[] = [];
  // 保留原槽位索引和包含相交边界，只生成视口相交的槽位。
  const first = Math.max(0, Math.ceil((visibleStart - thumbW) / thumbW));
  const last = Math.min(n - 1, Math.floor(visibleEnd / thumbW));
  for (let k = first; k <= last; k++) {
    const centerPx = Math.min(k * thumbW + thumbW / 2, wClip);
    const frac = wClip > 0 ? centerPx / wClip : 0;
    const sec = Math.floor((clipInFrame + frac * lenFrames) / fps);
    slots.push({ offsetX: k * thumbW, sec: Math.max(0, sec) });
  }
  return slots;
}

// strip sprite sheet 定位：后端每秒 1 个缩略图、按 cols×rows 拼成一张 sheet。
// 给定源内秒数(向下取整)，返回它所在的 sheet 序号与格内行列。
export function stripTileIndex(sec: number, cols = 10, rows = 10): { sheet: number; col: number; row: number } {
  const perSheet = cols * rows;
  const g = Math.max(0, Math.floor(sec));
  return { sheet: Math.floor(g / perSheet), col: (g % perSheet) % cols, row: Math.floor((g % perSheet) / cols) };
}

// ============================================================================
// 秒基准时间线（混合 fps）：x 轴单位为秒。每段时间线时长 = (out-in)/源fps 秒，
// 使各片段宽度与时长成正比，不随源 fps 失真。
// ============================================================================

// 与后端 effectiveFPS 一致：四舍五入取整，无效 fps 回退 30（后端 default_fps 默认 30）。
// 注意：timelineMath 是纯函数，无法读取后端配置的 default_fps；若后端配置了非 30 的默认 fps，
// 需在组件层（EditorPage/PreviewPlayer）从项目配置获取并传入，而非修改此函数。
export const fpsOf = (sources: Source[], sourceId: number): number => {
  const f = sources.find((s) => s.id === sourceId)?.fps;
  return f && f >= 1 ? Math.round(f) : 30;
};

// 优先使用 clip 自身记录的 frame_fps（与后端导出一致，relink 后 source.fps 可能变化但 clip.frame_fps 不变）。
// 仅当 clip.frame_fps 缺失或无效时，才回退到 source.fps（source.fps 无效时 fpsOf 再回退 30）。
export const fpsOfClip = (clip: Clip, sources: Source[]): number => {
  if (clip.frame_fps && clip.frame_fps >= 1) return clip.frame_fps;
  return fpsOf(sources, clip.source_id);
};

// A held frame uses its recorded FPS and explicit timeline duration, regardless of stored speed.
function playbackFrameRate(clip: Clip, fps: number): number {
  return fps * (!clip.freeze_duration_sec && clip.speed && clip.speed > 0 ? clip.speed : 1);
}

export function clipDurSec(clip: Clip, sources: Source[]): number {
  return clip.freeze_duration_sec || (clip.out_frame - clip.in_frame) / playbackFrameRate(clip, fpsOfClip(clip, sources));
}

export function splitFrameOffset(clip: Clip, fps: number, offsetSec: number): number | null {
  const offset = Math.round(offsetSec * playbackFrameRate(clip, fps));
  if (!Number.isFinite(offset) || offset <= 0) return null;
  if (clip.freeze_duration_sec) {
    const splitSec = offset / fps;
    return splitSec >= 0.04 && clip.freeze_duration_sec - splitSec >= 0.04 - 1e-9 ? offset : null;
  }
  return offset < clip.out_frame - clip.in_frame ? offset : null;
}
// 源帧是半开区间 [in, out)。倒放从最后一帧开始；定格始终选同一源帧。
export function sourceFrameAt(clip: Clip, offsetSec: number, fps: number): number {
  if (clip.freeze_duration_sec) return clip.in_frame;
  const relative = offsetSec * fps * (clip.speed ?? 1);
  const offset = clip.reverse ? Math.floor(relative + 1e-7) : Math.round(relative);
  const frame = clip.reverse ? clip.out_frame - 1 - offset : clip.in_frame + offset;
  return Math.max(clip.in_frame, Math.min(clip.out_frame - 1, frame));
}

function frameLength(clip: Clip, sources: Source[]): number {
  if (!clip.freeze_duration_sec) return clip.out_frame - clip.in_frame;
  return Math.max(1, Math.ceil(clip.freeze_duration_sec * fpsOfClip(clip, sources) - 1e-7));
}

// 各段起点(秒)累计。
export function clipStartsSec(clips: Clip[], sources: Source[]): number[] {
  const starts: number[] = [];
  let t = 0;
  for (const c of clips) { starts.push(t); t += clipDurSec(c, sources); }
  return starts;
}
// 时间线总时长(秒)。
export function totalSec(clips: Clip[], sources: Source[]): number {
  return clips.reduce((s, c) => s + clipDurSec(c, sources), 0);
}
// 按秒定位所在片段（超过末尾返回最后一段）。
export function clipAtSec(clips: Clip[], sources: Source[], sec: number): Clip | null {
  let t = 0;
  for (const c of clips) {
    const d = clipDurSec(c, sources);
    if (sec >= t && sec < t + d) return c;
    t += d;
  }
  return clips.length ? clips[clips.length - 1] : null;
}
// 帧步进在每段自己的裁剪范围、帧率和速度上计数，跨段时切换到下一段的帧网格。
export function stepFrameSec(clips: Clip[], sources: Source[], sec: number, frames: number): number {
  if (!clips.length) return sec;
  const starts = clipStartsSec(clips, sources);
  const current = clipAtSec(clips, sources, Math.max(0, sec));
  if (!current) return sec;
  const clipIndex = clips.indexOf(current);
  const clip = current;
  const length = frameLength(clip, sources);
  const offset = Math.max(0, (sec - starts[clipIndex]) * playbackFrameRate(clip, fpsOfClip(clip, sources)));
  // 浮点误差不会把整帧边界视作上一帧。
  const frame = frames > 0 ? Math.floor(offset + 1e-7) : Math.ceil(offset - 1e-7);
  let target = Math.min(length, frame) + frames;
  let i = clipIndex;
  while (target < 0 && i > 0) {
    i--;
    target += frameLength(clips[i], sources);
  }
  while (i < clips.length - 1 && target >= frameLength(clips[i], sources)) {
    target -= frameLength(clips[i], sources);
    i++;
  }
  const dest = clips[i];
  const last = Math.max(0, frameLength(dest, sources) - 1);
  return starts[i] + Math.min(last, Math.max(target, 0)) / playbackFrameRate(dest, fpsOfClip(dest, sources));
}
// 秒 ↔ 像素（秒为连续量，不取整）。
export const secToX = (sec: number, pxPerSec: number, scrollSec: number) => (sec - scrollSec) * pxPerSec;
export const xToSec = (x: number, pxPerSec: number, scrollSec: number) => x / pxPerSec + scrollSec;
// 单指拖动：向左拖(dx<0) → scrollSec 增大；允许负值把左侧内容移到中线。
export function dragScrollSec(startScrollSec: number, dxPixels: number, pxPerSec: number): number {
  return startScrollSec - dxPixels / pxPerSec;
}
// 缩放锚定：以中线秒为锚，缩放前后保持中线对应的秒不变。
export function zoomAnchorScrollSec(startScrollSec: number, halfWidthPx: number, startPxPerSec: number, newPxPerSec: number): number {
  const centerSec = startScrollSec + halfWidthPx / startPxPerSec;
  return centerSec - halfWidthPx / newPxPerSec;
}
// 刻度尺标签：时间格式（≥1h 用 HH:MM:SS，否则 MM:SS），与 fps 无关。
export function rulerLabelSec(sec: number): string {
  const p = (n: number) => String(Math.floor(Math.abs(n))).padStart(2, "0");
  const total = Math.max(0, Math.floor(sec));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  return h > 0 ? `${p(h)}:${p(m)}:${p(s)}` : `${p(m)}:${p(s)}`;
}
// 刻度尺步长(秒)：选第一个使刻度间距 >= minLabelPx 的整齐秒步长，避免标签重叠。
export function rulerStepSec(pxPerSec: number, minLabelPx = 48): number {
  if (pxPerSec <= 0) return 1;
  const cands = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 1800, 3600, 7200, 21600, 43200];
  for (const c of cands) { if (c * pxPerSec >= minLabelPx) return c; }
  return cands[cands.length - 1];
}
// 秒吸附：阈值内吸到最近目标。返回 { value, snapped } 表示是否成功吸附。
// v4.0 P2-SNAP-1: 返回 snapped 标志，让调用方明确知道是否吸附成功。
export function snapSec(sec: number, targets: number[], thresholdSec: number): { value: number; snapped: boolean } {
  let best = sec, bestD = thresholdSec + 1;
  for (const t of targets) {
    const d = Math.abs(t - sec);
    if (d <= thresholdSec && d < bestD) { best = t; bestD = d; }
  }
  return { value: best, snapped: best !== sec };
}
// 移动片段后，按(移动后的)顺序计算 scrollSec，使目标片段内同一相对秒落回中线。
export function scrollSecForOffset(clips: Clip[], sources: Source[], clipId: number, offsetWithinClipSec: number, centerOffsetSec: number): number {
  const idx = clips.findIndex((c) => c.id === clipId);
  if (idx < 0) return 0;
  const start = clipStartsSec(clips, sources)[idx];
  // 不钳到 0：允许负值(最小 -centerOffsetSec)，使片段移到最前时播放头仍能贴在片段内同一相对位置(issue1)
  return start + offsetWithinClipSec - centerOffsetSec;
}
