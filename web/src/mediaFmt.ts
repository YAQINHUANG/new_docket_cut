// 媒体信息显示格式化（素材库/导出面板共用）。

import type { Source } from "./api";

export function sourceDisplayName(source: Pick<Source, "path" | "display_name">): string {
  return source.display_name || source.path.split(/[\\/]/).pop() || "未知文件";
}

// 秒 → M:SS（不足 1 小时）或 H:MM:SS。
export function fmtDuration(sec: number): string {
  const s = Math.max(0, Math.floor(sec));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = s % 60;
  const p = (n: number) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${p(m)}:${p(ss)}` : `${m}:${p(ss)}`;
}

// 码率 bps → "x.x Mbps" / "x kbps"；无效返回空串。
export function fmtBitrate(bps?: number): string {
  if (!bps || bps <= 0) return "";
  return bps >= 1_000_000 ? `${(bps / 1_000_000).toFixed(1)} Mbps` : `${Math.round(bps / 1000)} kbps`;
}

// 从路径取容器格式(扩展名大写)；无扩展名返回空串。
export function fileFormat(path: string): string {
  const name = path.split("/").pop() ?? "";
  const i = name.lastIndexOf(".");
  return i > 0 ? name.slice(i + 1).toUpperCase() : "";
}

export function displayDims(width?: number, height?: number, rotation?: number): { width: number; height: number } {
  const w = width ?? 0;
  const h = height ?? 0;
  const r = ((rotation ?? 0) % 360 + 360) % 360;
  if (w > 0 && h > 0 && (r === 90 || r === 270)) {
    return { width: h, height: w };
  }
  return { width: w, height: h };
}

export function fmtDims(width?: number, height?: number, rotation?: number): string {
  const d = displayDims(width, height, rotation);
  return d.width > 0 && d.height > 0 ? `${d.width}×${d.height}` : "";
}

// 文件大小字节 → "x.x KB/MB/GB"（十进制 1000 进制，与 spec 期望 12.3MB 一致），无效返回空串。
export function fmtSize(bytes?: number): string {
  if (!bytes || bytes <= 0) return "";
  if (bytes < 1000 * 1000) return `${(bytes / 1000).toFixed(1)} KB`;
  if (bytes < 1000 * 1000 * 1000) return `${(bytes / (1000 * 1000)).toFixed(1)} MB`;
  return `${(bytes / (1000 * 1000 * 1000)).toFixed(1)} GB`;
}

// 帧数加千位分隔符（如 2490 → "2,490"），无效返回空串。
export function fmtFrames(n?: number): string {
  if (!n || n <= 0) return "";
  return n.toLocaleString("en-US");
}
