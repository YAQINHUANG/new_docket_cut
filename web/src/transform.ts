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

// 预览变换：使用与导出完全相同的算法(fitScale → scale → 居中+偏移)，去掉 object-fit: contain，
// 确保预览与导出视觉效果一致(issue: 16:9 源+9:16 输出时缩放/位移对齐)。
export function previewTransform(
  t: Transform,
  srcW: number, srcH: number,
  containerW: number, containerH: number,
  fitMode: string,
): string {
  const base = fitScale(srcW, srcH, containerW, containerH, fitMode) * t.scale;
  const sw = srcW * base;
  const sh = srcH * base;
  // 居中 + 用户偏移(tx/ty 为输出宽高比例)
  const txPx = (containerW - sw) / 2 + t.tx * containerW;
  const tyPx = (containerH - sh) / 2 + t.ty * containerH;
  const sx = (t.flip_h ? -1 : 1);
  const sy = (t.flip_v ? -1 : 1);
  return `translate(${txPx}px, ${tyPx}px) rotate(${t.rotation}deg) scale(${sx}, ${sy})`;
}

// 预览区单指拖动：dxRatio/dyRatio 为相对容器宽高的位移比例，叠加到平移
export function applyPan(t: Transform, dxRatio: number, dyRatio: number): Transform {
  return { ...t, tx: t.tx + dxRatio, ty: t.ty + dyRatio };
}

// 预览区双指捏合：在起始缩放基础上乘以距离比例，钳到 [min,max]
export function applyScale(t: Transform, startScale: number, ratio: number, min = 0.1, max = 10): Transform {
  return { ...t, scale: Math.min(max, Math.max(min, startScale * ratio)) };
}
