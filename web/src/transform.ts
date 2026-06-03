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

// 预览区单指拖动：dxRatio/dyRatio 为相对容器宽高的位移比例，叠加到平移
export function applyPan(t: Transform, dxRatio: number, dyRatio: number): Transform {
  return { ...t, tx: t.tx + dxRatio, ty: t.ty + dyRatio };
}

// 预览区双指捏合：在起始缩放基础上乘以距离比例，钳到 [min,max]
export function applyScale(t: Transform, startScale: number, ratio: number, min = 0.1, max = 10): Transform {
  return { ...t, scale: Math.min(max, Math.max(min, startScale * ratio)) };
}
