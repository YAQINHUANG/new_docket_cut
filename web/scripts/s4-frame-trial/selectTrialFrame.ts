import type { Source } from "./api";

type Entry = { key: string; width: number; height: number; pts: number[]; proxy: string; projectId: number };
export type TrialWindow = Window & {
  s4FrameIndex?: Record<number, Entry>;
  s4FrameEvent?: (event: string, details: Record<string, unknown>) => void;
};

export function selectTrialFrame(projectId: number | undefined, source: Source | null, frame: number) {
  const entry = source && (window as TrialWindow).s4FrameIndex?.[source.id];
  if (!entry || entry.projectId !== projectId || entry.proxy !== source?.proxy480 || typeof VideoDecoder === "undefined") return null;
  const pts = entry.pts[frame];
  if (!Number.isSafeInteger(pts)) return null;
  return { key: entry.key, width: entry.width, height: entry.height, frame, pts };
}
