import type { Clip } from "./api";

export const frameToX = (frame: number, pxPerFrame: number, scrollFrame: number) =>
  (frame - scrollFrame) * pxPerFrame;
export const xToFrame = (x: number, pxPerFrame: number, scrollFrame: number) =>
  Math.round(x / pxPerFrame + scrollFrame);

export function clipStarts(clips: Clip[]): number[] {
  const starts: number[] = [];
  let f = 0;
  for (const c of clips) { starts.push(f); f += c.out_frame - c.in_frame; }
  return starts;
}
export function totalFrames(clips: Clip[]): number {
  return clips.reduce((s, c) => s + (c.out_frame - c.in_frame), 0);
}
export function clipAtFrame(clips: Clip[], frame: number): Clip | null {
  let f = 0;
  for (const c of clips) {
    const len = c.out_frame - c.in_frame;
    if (frame >= f && frame < f + len) return c;
    f += len;
  }
  return clips.length ? clips[clips.length - 1] : null;
}
// 移动片段后，根据(移动后的)clips 顺序计算 scrollFrame，
// 使目标片段内的同一相对帧(offsetWithinClip)落回中线(bug2)。
// centerOffsetFrames 为中线相对 scrollFrame 的帧偏移(=round(halfWidthPx/pxPerFrame))。
export function scrollFrameForOffset(
  clips: Clip[], clipId: number, offsetWithinClip: number, centerOffsetFrames: number,
): number {
  const idx = clips.findIndex((c) => c.id === clipId);
  if (idx < 0) return 0;
  const start = clipStarts(clips)[idx];
  return Math.max(0, start + offsetWithinClip - centerOffsetFrames);
}
export function boundaries(clips: Clip[]): number[] {
  const b = clipStarts(clips);
  b.push(totalFrames(clips));
  return b;
}
export function snapFrame(frame: number, targets: number[], thresholdFrames: number): number {
  let best = frame, bestD = thresholdFrames + 1;
  for (const t of targets) {
    const d = Math.abs(t - frame);
    if (d <= thresholdFrames && d < bestD) { best = t; bestD = d; }
  }
  return best;
}

// ---- 触摸手势纯函数（供 Timeline 组件复用） ----

// 单指水平拖动：dxPixels 为手指相对起点的水平位移（右为正）。
// 向左拖(dx<0)露出后续帧，scrollFrame 增大；允许负 scrollFrame 以把左侧内容移到中线。
export function dragScrollFrame(startScrollFrame: number, dxPixels: number, pxPerFrame: number): number {
  return Math.round(startScrollFrame - dxPixels / pxPerFrame);
}

// 双指捏合：双指距离从 dist0 变到 dist1，按比例缩放 pxPerFrame，钳到 [min,max]。
// min=0.01 / max=100 不限制用户缩放范围，渲染层自适应。
export function pinchZoom(startPxPerFrame: number, dist0: number, dist1: number, min = 0.01, max = 100): number {
  if (dist0 <= 0) return startPxPerFrame;
  const next = startPxPerFrame * (dist1 / dist0);
  return Math.min(max, Math.max(min, next));
}

// 缩放锚定：以画面中线为锚，缩放前后保持中线对应的帧不变，返回新的 scrollFrame。
// 允许负值以便把左侧第一帧拉到中线。
export function zoomAnchorScroll(startScrollFrame: number, halfWidthPx: number, startPxPerFrame: number, newPxPerFrame: number): number {
  const centerFrame = startScrollFrame + halfWidthPx / startPxPerFrame;
  return Math.round(centerFrame - halfWidthPx / newPxPerFrame);
}

// 自适应刻尺标签：根据 pxPerFrame 缩放级别切换帧/秒/分/时
// 帧级  (pxPF>5)  → HH:MM:SS:FF  参考 CapCut：放大到帧显示完整时间码
// 秒级  (pxPF>0.5)→ MM:SS         常规编辑视图
// 分级  (pxPF>0.05)→ HH:MM        缩略视图
// 小时级(pxPF≤0.05)→ Xh           全景视图
export function rulerLabel(frame: number, fps: number, pxPerFrame: number): string {
  if (fps <= 0) fps = 30;
  const p = (n: number) => String(Math.abs(n)).padStart(2, "0");
  if (pxPerFrame > 5) {
    // 帧级：HH:MM:SS:FF
    const totalSec = Math.floor(frame / fps);
    const ff = frame % fps;
    const h = Math.floor(totalSec / 3600);
    const m = Math.floor((totalSec % 3600) / 60);
    const s = totalSec % 60;
    return `${p(h)}:${p(m)}:${p(s)}:${p(ff)}`;
  }
  if (pxPerFrame > 0.5) {
    // 秒级：MM:SS
    const totalSec = Math.floor(frame / fps);
    const m = Math.floor(totalSec / 60);
    const s = totalSec % 60;
    return `${p(m)}:${p(s)}`;
  }
  if (pxPerFrame > 0.05) {
    // 分级：HH:MM
    const totalSec = Math.floor(frame / fps);
    const h = Math.floor(totalSec / 3600);
    const m = Math.floor((totalSec % 3600) / 60);
    return `${p(h)}:${p(m)}`;
  }
  // 小时级：Xh
  return `${Math.floor(frame / fps / 3600)}h`;
}

// 刻尺步长（帧）：从一组"整齐"候选中选出第一个使刻度间距 >= minLabelPx 的步长，
// 避免帧级缩放时刻度/标签重叠（bug: 放大到帧单位刻度太密集重叠）。
export function rulerStepFrames(pxPerFrame: number, fps: number, minLabelPx = 48): number {
  if (fps <= 0) fps = 30;
  if (pxPerFrame <= 0) return fps;
  // 亚秒 → 秒 → 分 → 时，均为人眼友好的"整齐"间隔
  const candidates = [
    1, 2, 5, 10, 15, fps,            // 亚秒级 → 1 秒
    fps * 2, fps * 5, fps * 10, fps * 15, fps * 30, // 2s..30s
    fps * 60, fps * 120, fps * 300, fps * 600, fps * 1800, // 1m..30m
    fps * 3600, fps * 7200, fps * 21600, fps * 43200,      // 1h..12h
  ].filter((v, i, a) => v >= 1 && a.indexOf(v) === i) // 去重、>=1
    .sort((a, b) => a - b);
  for (const c of candidates) {
    if (c * pxPerFrame >= minLabelPx) return c;
  }
  return candidates[candidates.length - 1];
}

// 固定像素宽缩略图槽位：在 clip 像素宽 wClip 内按固定 thumbW 平铺，
// 每个槽位采样其中心对应的"源内秒数"。使缩略图尺寸不随时间线缩放被挤压成线/拉伸过大。
// 返回相对 clip 头的像素偏移 offsetX 与要采样的源内秒数 sec。
export function thumbSlots(
  clipInFrame: number, clipOutFrame: number,
  wClip: number, fps: number, thumbW: number,
): { offsetX: number; sec: number }[] {
  if (thumbW <= 0 || wClip <= 0) return [];
  if (fps <= 0) fps = 30;
  const lenFrames = clipOutFrame - clipInFrame;
  const n = Math.max(1, Math.ceil(wClip / thumbW));
  const slots: { offsetX: number; sec: number }[] = [];
  for (let k = 0; k < n; k++) {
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
