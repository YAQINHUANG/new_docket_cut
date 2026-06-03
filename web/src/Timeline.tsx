import { useEffect, useRef, useCallback, useState } from "react";
import { dragScrollFrame, pinchZoom, zoomAnchorScroll, stripTileIndex, rulerLabel, clipAtFrame,
  rulerStepFrames, thumbSlots } from "./timelineMath";

export interface ClipData {
  id: number;
  source_id: number;
  in_frame: number;
  out_frame: number;
  sort_order: number;
  group_id?: number;
}

interface TimelineProps {
  clips: ClipData[];
  pxPerFrame: number;
  scrollFrame: number;
  projectId: number;
  fps?: number;
  onSeek: (frame: number) => void;
  onScroll?: (frame: number) => void;
  onZoom?: (pxPerFrame: number) => void;
}

function clipStarts(clips: ClipData[]): number[] {
  const s: number[] = []; let f = 0;
  for (const c of clips) { s.push(f); f += c.out_frame - c.in_frame; }
  return s;
}

export function Timeline({ clips, pxPerFrame, scrollFrame, projectId, fps = 30, onScroll, onZoom }: TimelineProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const W = 390, H = 150;
  const centerX = W / 2;
  const centerFrame = Math.round(scrollFrame + centerX / pxPerFrame);

  // strip 缩略图缓存：url -> Image；图片加载完成后递增 imgVersion 触发重绘
  const imgCache = useRef<Map<string, HTMLImageElement>>(new Map());
  const [imgVersion, setImgVersion] = useState(0);

  const getSheet = useCallback((sid: number, sheet: number): HTMLImageElement | null => {
    const name = `strip_${String(sheet).padStart(3, "0")}.jpg`;
    const url = `/api/projects/${projectId}/sources/${sid}/strip/${name}`;
    let img = imgCache.current.get(url);
    if (!img) {
      img = new Image();
      img.onload = () => setImgVersion((v) => v + 1);
      img.onerror = () => {};
      img.src = url;
      imgCache.current.set(url, img);
      return null;
    }
    return img.complete && img.naturalWidth > 0 ? img : null;
  }, [projectId]);

  const draw = useCallback(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d")!;
    ctx.clearRect(0, 0, W, H);
    ctx.fillStyle = "#2c2c2e";
    ctx.fillRect(0, 0, W, H);

    const starts = clipStarts(clips);
    const visibleStart = scrollFrame;
    const visibleEnd = scrollFrame + W / pxPerFrame;
    const colors = ["#5a5a5c", "#3a3a4a", "#4a5a4a", "#5a4a3a"];
    const top = 20, bh = H - 40;

    const isAtCenter = (clipId: number) => {
      const c = clipAtFrame(clips, centerFrame);
      return c?.id === clipId;
    };

    clips.forEach((c, i) => {
      const s = starts[i];
      const len = c.out_frame - c.in_frame;
      const xClip = (s - scrollFrame) * pxPerFrame;
      const wClip = len * pxPerFrame;
      if (xClip + wClip < -50 || xClip > W + 50) return;

      // 片段间留 2px 间隙，使边界自然可见（参考剪映做法）
      const gap = 2;
      const xGap = xClip + gap / 2;
      const wGap = wClip - gap;

      // 底色块
      ctx.fillStyle = colors[i % colors.length];
      ctx.fillRect(xGap, top, wGap, bh);

      // 缩略图：裁剪到 clip 区域内，按"固定像素宽 thumbW"平铺。
      // thumbW 由源真实长宽比决定(高=轨道高 bh)，与预览区 objectFit:contain 一致，
      // 避免硬编 16:9 把非 16:9 源拉伸失真（bug1），也不随时间线缩放被挤压/拉伸。
      ctx.save();
      ctx.beginPath();
      ctx.rect(xClip, top, wClip, bh);
      ctx.clip();
      const probe = getSheet(c.source_id, 0); // 用第 0 张确定源比例
      let thumbW = bh; // 比例未知前的占位（接近方形）
      if (probe) {
        const aspect = (probe.naturalWidth / 10) / (probe.naturalHeight / 10);
        thumbW = Math.max(8, Math.round(bh * aspect));
      }
      const slots = thumbSlots(c.in_frame, c.out_frame, wClip, fps, thumbW);
      for (const slot of slots) {
        const segX = xClip + slot.offsetX;
        if (segX + thumbW < 0 || segX > W) continue;
        const { sheet, col, row } = stripTileIndex(slot.sec);
        const img = getSheet(c.source_id, sheet);
        if (img) {
          const tw = img.naturalWidth / 10;
          const th = img.naturalHeight / 10;
          ctx.drawImage(img, col * tw, row * th, tw, th, segX, top, thumbW, bh);
        }
      }
      ctx.restore();

      // 片段边框 — 当前片段用醒目绿色高亮，其余用亮灰（绿色比黄色更显眼）
      const isActive = isAtCenter(c.id);
      ctx.strokeStyle = isActive ? "#32d74b" : "#aaa";
      ctx.lineWidth = isActive ? 3 : 1;
      ctx.strokeRect(xGap, top, wGap, bh);

      // 选中片段在右侧加小三角标记
      if (isActive) {
        ctx.fillStyle = "#32d74b";
        ctx.beginPath();
        ctx.moveTo(xGap + wGap - 8, top + bh - 8);
        ctx.lineTo(xGap + wGap, top + bh - 8);
        ctx.lineTo(xGap + wGap, top + bh);
        ctx.fill();
      }

      // 左上角片段 id 标签（半透明底）
      ctx.fillStyle = "rgba(0,0,0,0.55)";
      ctx.fillRect(xClip, top, Math.min(wClip, 52), 15);
      ctx.fillStyle = "#fff";
      ctx.font = "bold 10px system-ui";
      ctx.fillText(`#${c.id}`, xClip + 4, top + 11);
    });

    // 分组红框：每个非零 group_id 是一个连续块，画红框 + 组号 G{n}
    const groupOrder: number[] = [];
    clips.forEach((c) => {
      const g = c.group_id ?? 0;
      if (g !== 0 && !groupOrder.includes(g)) groupOrder.push(g);
    });
    groupOrder.forEach((g, gi) => {
      let x0 = Infinity, x1 = -Infinity;
      clips.forEach((c, i) => {
        if ((c.group_id ?? 0) !== g) return;
        const xs = (starts[i] - scrollFrame) * pxPerFrame;
        const xe = xs + (c.out_frame - c.in_frame) * pxPerFrame;
        if (xs < x0) x0 = xs;
        if (xe > x1) x1 = xe;
      });
      if (x1 <= 0 || x0 >= W) return;
      ctx.strokeStyle = "#ff3b30";
      ctx.lineWidth = 3;
      ctx.strokeRect(x0 + 1, top - 3, x1 - x0 - 2, bh + 6);
      ctx.fillStyle = "#ff3b30";
      ctx.fillRect(Math.max(0, x0), top - 16, 26, 14);
      ctx.fillStyle = "#fff";
      ctx.font = "bold 10px system-ui";
      ctx.fillText(`G${gi + 1}`, Math.max(0, x0) + 4, top - 5);
    });

    // Ruler: 随 pxPerFrame 自适应帧/秒/分/时
    ctx.fillStyle = "#888";
    ctx.font = "10px system-ui";
    // 动态步长：保证相邻刻度间距 >= 64px，避免帧级缩放时标签重叠（bug1）
    const stepFrames = rulerStepFrames(pxPerFrame, fps, 64);
    const startF = Math.floor(visibleStart / stepFrames) * stepFrames;
    for (let f = startF; f <= visibleEnd; f += stepFrames) {
      const x = (f - scrollFrame) * pxPerFrame;
      if (x < 0 || x > W) continue;
      ctx.fillRect(x, 0, 1, 8);
      ctx.fillText(rulerLabel(f, fps, pxPerFrame), x + 3, 8);
    }

    // Center line (playhead)
    ctx.strokeStyle = "#ff9500";
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(centerX, 0);
    ctx.lineTo(centerX, H);
    ctx.stroke();
  }, [clips, pxPerFrame, scrollFrame, W, H, centerX, centerFrame, fps, getSheet, imgVersion]);

  useEffect(() => { draw(); }, [draw]);

  // ---- 触摸手势：单指拖动滚动，双指捏合缩放 ----
  const pointers = useRef<Map<number, { x: number; y: number }>>(new Map());
  const drag = useRef<{ startScroll: number; startX: number; startPx: number; pinchDist0: number } | null>(null);

  const handlePointerDown = (e: React.PointerEvent) => {
    (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (pointers.current.size === 1) {
      drag.current = { startScroll: scrollFrame, startX: e.clientX, startPx: pxPerFrame, pinchDist0: 0 };
    } else if (pointers.current.size === 2) {
      const pts = [...pointers.current.values()];
      drag.current = {
        startScroll: scrollFrame, startX: 0, startPx: pxPerFrame,
        pinchDist0: Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y),
      };
    }
  };

  const handlePointerMove = (e: React.PointerEvent) => {
    if (!pointers.current.has(e.pointerId)) return;
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    const d = drag.current;
    if (!d) return;
    if (pointers.current.size >= 2) {
      // 双指：按距离比例缩放，并以中线为锚保持帧不变
      const pts = [...pointers.current.values()];
      const dist = Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
      const newPx = pinchZoom(d.startPx, d.pinchDist0, dist);
      onZoom?.(newPx);
      onScroll?.(zoomAnchorScroll(d.startScroll, centerX, d.startPx, newPx));
    } else {
      // 单指：水平拖动滚动
      onScroll?.(dragScrollFrame(d.startScroll, e.clientX - d.startX, pxPerFrame));
    }
  };

  const handlePointerUp = (e: React.PointerEvent) => {
    pointers.current.delete(e.pointerId);
    if (pointers.current.size === 0) {
      drag.current = null;
    } else {
      // 多指减为单指：用剩余指针重置拖动基准，避免跳变
      const [only] = [...pointers.current.values()];
      drag.current = { startScroll: scrollFrame, startX: only.x, startPx: pxPerFrame, pinchDist0: 0 };
    }
  };

  return (
    <div style={{ position: "relative" }}>
      <div style={{ display: "flex", gap: 4, marginBottom: 4, fontSize: 12 }}>
        <button onClick={() => onScroll?.(Math.max(0, scrollFrame - 30))}>◀ 30帧</button>
        <button onClick={() => onScroll?.(scrollFrame + 30)}>30帧 ▶</button>
        <span style={{ marginLeft: "auto", color: "#ff9500" }}>中线: {rulerLabel(centerFrame, fps, pxPerFrame)}</span>
      </div>
      <canvas ref={canvasRef} width={W} height={H}
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerUp}
        onPointerCancel={handlePointerUp}
        style={{ width: W, height: H, background: "#2c2c2e", borderRadius: 4, touchAction: "none" }} />
    </div>
  );
}
