import { useEffect, useRef, useCallback } from "react";

export interface ClipData {
  id: number;
  source_id: number;
  in_frame: number;
  out_frame: number;
  sort_order: number;
}

interface TimelineProps {
  clips: ClipData[];
  pxPerFrame: number;
  scrollFrame: number;
  onSeek: (frame: number) => void;
  onScroll?: (frame: number) => void;
  onSplit?: (frame: number) => void;
}

function clipStarts(clips: ClipData[]): number[] {
  const s: number[] = []; let f = 0;
  for (const c of clips) { s.push(f); f += c.out_frame - c.in_frame; }
  return s;
}

export function Timeline({ clips, pxPerFrame, scrollFrame, onSeek, onScroll, onSplit }: TimelineProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const W = 390, H = 150;
  const centerX = W / 2;
  const centerFrame = Math.round(scrollFrame + centerX / pxPerFrame);

  const draw = useCallback(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d")!;
    ctx.clearRect(0, 0, W, H);
    // Background
    ctx.fillStyle = "#2c2c2e";
    ctx.fillRect(0, 0, W, H);

    const starts = clipStarts(clips);
    const visibleStart = scrollFrame;
    const visibleEnd = scrollFrame + W / pxPerFrame;

    // Draw clip blocks
    ctx.fillStyle = "#3a3a3c";
    clips.forEach((c, i) => {
      const s = starts[i];
      const len = c.out_frame - c.in_frame;
      const x = (s - scrollFrame) * pxPerFrame;
      const w = len * pxPerFrame;
      if (x + w < -50 || x > W + 50) return; // culling
      ctx.fillStyle = "#48484a";
      ctx.fillRect(x, 20, w, H - 40);
      ctx.strokeStyle = "#666";
      ctx.lineWidth = 1;
      ctx.strokeRect(x, 20, w, H - 40);
      // Label
      ctx.fillStyle = "#ccc";
      ctx.font = "11px system-ui";
      ctx.fillText(`#${c.id}`, x + 4, H / 2);
    });

    // Ruler (adaptive: show 1s marks when pxPerFrame > 5)
    ctx.fillStyle = "#888";
    ctx.font = "10px system-ui";
    let step = Math.max(1, Math.floor(30 / pxPerFrame));
    if (pxPerFrame > 10) step = 1;
    else if (pxPerFrame > 3) step = 5;
    else if (pxPerFrame > 1) step = 30;
    else step = 300;
    for (let f = Math.floor(visibleStart / step) * step; f <= visibleEnd; f += step) {
      const x = (f - scrollFrame) * pxPerFrame;
      if (x < 0 || x > W) continue;
      ctx.fillRect(x, 0, 1, 8);
      ctx.fillText(`${f}`, x + 3, 8);
    }

    // Center line (playhead)
    ctx.strokeStyle = "#ff9500";
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(centerX, 0);
    ctx.lineTo(centerX, H);
    ctx.stroke();
  }, [clips, pxPerFrame, scrollFrame, W, H, centerX, centerFrame]);

  useEffect(() => { draw(); }, [draw]);

  const handlePointerDown = (e: React.PointerEvent) => {
    const rect = canvasRef.current!.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const frame = Math.round(scrollFrame + x / pxPerFrame);
    onSeek(frame);
  };

  return (
    <div style={{ position: "relative" }}>
      <div style={{ display: "flex", gap: 4, marginBottom: 4 }}>
        <button onClick={() => onScroll?.(Math.max(0, scrollFrame - Math.round(W / pxPerFrame)))}>←</button>
        <button onClick={() => onScroll?.(scrollFrame + Math.round(W / pxPerFrame))}>→</button>
        <button onClick={() => onSplit?.(centerFrame)} style={{ marginLeft: "auto" }}>分割</button>
      </div>
      <canvas ref={canvasRef} width={W} height={H}
        onPointerDown={handlePointerDown}
        style={{ width: W, height: H, background: "#2c2c2e", borderRadius: 4, touchAction: "none" }} />
      <div style={{ textAlign: "center", fontSize: 12, color: "#ff9500", marginTop: 2 }}>
        中线: frame {centerFrame}
      </div>
    </div>
  );
}
