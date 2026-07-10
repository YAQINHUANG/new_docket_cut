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
  if (srcW <= 0 || srcH <= 0) return 1; // 防御除零(无效源尺寸)
  const sx = outW / srcW;
  const sy = outH / srcH;
  // "blur" 模式前景使用 contain 缩放（背景另铺模糊层），与 contain 一致
  if (mode === "cover") return Math.max(sx, sy);
  return Math.min(sx, sy); // contain / blur / custom 均使用 contain 缩放
}

// 调色 CSS filter 字符串：亮度/对比度/饱和度 + 色温(sepia+hue)/色调(hue)。
// 全默认时返回 "none"，避免无谓的滤镜叠加影响预览性能。
export function colorFilter(
  brightness = 0,
  contrast = 1,
  saturation = 1,
  temperature = 0,
  tint = 0,
): string {
  if (brightness === 0 && contrast === 1 && saturation === 1 && temperature === 0 && tint === 0) {
    return "none";
  }
  const parts: string[] = [];
  parts.push(`brightness(${1 + brightness})`);
  parts.push(`contrast(${contrast})`);
  parts.push(`saturate(${saturation})`);
  // v4.0 P2-COLOR-1: 钳制 temperature/tint 到 [-1, 1]，防止极端CSS filter
  const t = Math.max(-1, Math.min(1, temperature));
  const ti = Math.max(-1, Math.min(1, tint));
  // 色温：正值偏暖(sepia + 负 hue)，负值偏冷(正 hue)
  if (t > 0) {
    parts.push(`sepia(${t})`);
    parts.push(`hue-rotate(${-t * 20}deg)`);
  } else if (t < 0) {
    parts.push(`hue-rotate(${-t * 20}deg)`);
  }
  // 色调：正值/负值对应不同色偏
  if (ti !== 0) {
    parts.push(`hue-rotate(${ti * 30}deg)`);
  }
  return parts.join(" ");
}

// 预览变换只负责旋转/翻转；画面尺寸与位置由 previewGeometry 按导出公式计算。
export function previewTransform(t: Transform): string {
  const sx = t.flip_h ? -1 : 1;
  const sy = t.flip_v ? -1 : 1;
  return `rotate(${t.rotation}deg) scale(${sx}, ${sy})`;
}

export function previewGeometry(
  t: Transform,
  srcW: number, srcH: number,
  containerW: number, containerH: number,
  fitMode: string,
): { left: number; top: number; width: number; height: number; transform: string } {
  const visualScale = fitScale(srcW, srcH, containerW, containerH, fitMode) * t.scale;
  const width = srcW * visualScale;
  const height = srcH * visualScale;
  const left = (containerW - width) / 2 + t.tx * containerW;
  const top = (containerH - height) / 2 + t.ty * containerH;
  return {
    left,
    top,
    width,
    height,
    transform: previewTransform(t),
  };
}

// 预览区单指拖动：dxRatio/dyRatio 为相对容器宽高的位移比例，叠加到平移
export function applyPan(t: Transform, dxRatio: number, dyRatio: number): Transform {
  return { ...t, tx: t.tx + dxRatio, ty: t.ty + dyRatio };
}

// 预览区双指捏合：在起始缩放基础上乘以距离比例，钳到 [min,max]
export function applyScale(t: Transform, startScale: number, ratio: number, min = 0.1, max = 10): Transform {
  return { ...t, scale: Math.min(max, Math.max(min, startScale * ratio)) };
}

// 预览区双指旋转：在起始旋转角度上叠加角度增量（度）
export function applyRotation(t: Transform, startRotation: number, angleDelta: number): Transform {
  return { ...t, rotation: startRotation + angleDelta };
}
