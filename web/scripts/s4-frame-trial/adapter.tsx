import { useEffect, useRef, type CSSProperties } from "react";
import type { Source } from "./api";

type Entry = { key: string; width: number; height: number; pts: number[]; proxy: string; projectId: number };
type TrialWindow = Window & {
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

export function TrialVideoFrame({ target, defer, style, onReady }: {
  target: NonNullable<ReturnType<typeof selectTrialFrame>>;
  defer: boolean;
  style: CSSProperties;
  onReady?: () => void;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const { key, width, height, frame, pts } = target;
  useEffect(() => {
    if (defer) return;
    const controller = new AbortController();
    const report = (event: string, details: Record<string, unknown> = {}) =>
      (window as TrialWindow).s4FrameEvent?.(event, { key, frame, pts, ...details });
    let decoder: VideoDecoder | undefined;
    let generation = 0;
    const active = () => !controller.signal.aborted;
    async function load() {
      try {
        report("dispatch");
        const response = await fetch(`/assets/__s4_frames/${key}/${frame}.bin`, { signal: controller.signal });
        report("headers", { status: response.status, length: Number(response.headers.get("Content-Length")) });
        if (!response.ok) throw Error("Missing trial packet");
        const payload = await response.arrayBuffer();
        report("body", { bytes: payload.byteLength });
        const tag = new DataView(payload);
        if (tag.getFloat64(0) !== pts || tag.getUint32(8) !== frame) throw Error("Frame identity mismatch");
        if (!active()) return;
        decoder = new VideoDecoder({
          output(video) {
            try {
              if (!active() || video.timestamp !== pts || !ref.current) return;
              const canvas = ref.current;
              const context = canvas.getContext("2d");
              if (!context) return;
              const timestamp = video.timestamp;
              report("decoded", { timestamp });
              context.drawImage(video, 0, 0);
              canvas.dataset.presented = String(pts);
              report("draw", { timestamp: video.timestamp });
              generation = requestAnimationFrame(() => {
                generation = requestAnimationFrame(() => {
                  if (!active() || !canvas.isConnected) return;
                  report("present", { timestamp });
                  onReady?.();
                });
              });
            } finally { video.close(); }
          },
          error(error) { if (active()) report("error", { message: String(error) }); },
        });
        // Annex-B includes the SPS/PPS and IDR in this same response.
        decoder.configure({ codec: "avc1.42c01f", codedWidth: width, codedHeight: height, optimizeForLatency: true });
        decoder.decode(new EncodedVideoChunk({ type: "key", timestamp: pts, data: new Uint8Array(payload, 12) }));
      } catch (error) { if (active()) report("error", { message: String(error) }); }
    }
    void load();
    return () => {
      controller.abort();
      if (generation) cancelAnimationFrame(generation);
      if (decoder && decoder.state !== "closed") decoder.close();
    };
  }, [key, frame, pts, width, height, defer, onReady]);
  return <canvas ref={ref} data-testid="s4-trial-frame" width={width} height={height} style={style} />;
}
