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
