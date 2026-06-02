export type Transform = {
  tx: number;
  ty: number;
  scale: number;
  rotation: number;
  flip_h: boolean;
  flip_v: boolean;
};

export function timecode(frame: number, fps: number): string {
  if (fps <= 0) fps = 30;
  const totalSec = Math.floor(frame / fps);
  const ff = frame % fps;
  const h = Math.floor(totalSec / 3600);
  const m = Math.floor((totalSec % 3600) / 60);
  const s = totalSec % 60;
  const p = (n: number) => String(n).padStart(2, "0");
  return `${p(h)}:${p(m)}:${p(s)}:${p(ff)}`;
}

export function fitScale(
  srcW: number,
  srcH: number,
  outW: number,
  outH: number,
  mode: string,
): number {
  const sx = outW / srcW;
  const sy = outH / srcH;
  return mode === "cover" ? Math.max(sx, sy) : Math.min(sx, sy);
}

export function cssTransform(t: Transform): string {
  const sx = t.scale * (t.flip_h ? -1 : 1);
  const sy = t.scale * (t.flip_v ? -1 : 1);
  return `translate(${t.tx * 100}%, ${t.ty * 100}%) rotate(${t.rotation}deg) scale(${sx}, ${sy})`;
}
