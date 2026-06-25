import { useEffect, useRef, useCallback, useState } from "react";
import { getWaveform, type Source, type Marker, type Keyframe } from "./api";
import { pinchZoom, stripTileIndex, thumbSlots,
  clipStartsSec, clipDurSec, clipAtSec, rulerLabelSec, rulerStepSec,
  zoomAnchorScrollSec, dragScrollSec, fpsOfClip } from "./timelineMath";

const STEP_GEARS = [1, 5, 10, 30, 60]; // 时间线步进档位(帧)，与预览区一致可调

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
  sources: Source[];
  pxPerSecond: number;
  scrollSec: number;
  projectId: number;
  onSeek: (sec: number) => void;
  onScroll?: (sec: number) => void;
  onZoom?: (pxPerSecond: number) => void;
  multiSelectMode?: boolean;
  selectedClipIds?: Set<number>;
  onClipClick?: (clipId: number) => void;
  markers?: Marker[];
  onAddMarker?: (sec: number) => void;
  onDeleteMarker?: (id: number) => void;
  keyframes?: Keyframe[];
  onDeleteKeyframe?: (kid: number) => void;
}

// 时间线 x 轴单位为「秒」：每段宽度 = (out-in)/源fps × pxPerSecond，宽度与时长成正比(混合 fps 不失真)。
export function Timeline({ clips, sources, pxPerSecond, scrollSec, projectId, onScroll, onZoom, multiSelectMode, selectedClipIds, onClipClick, markers, onAddMarker, onDeleteMarker, keyframes, onDeleteKeyframe }: TimelineProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const W = 390, H = 150;
  const centerX = W / 2;
  const centerSec = scrollSec + centerX / pxPerSecond;

  // 步进：按中线片段源 fps 把"帧"换算为秒，优先 clip.frame_fps(relink 安全)(issue3，与预览区可调一致)
  // 调速片段 1 源帧 = 1/(fps*speed) 时间线秒，故除以 speed 与 PreviewPlayer handleStep 一致
  const [stepGear, setStepGear] = useState(1);
  const centerClip = clipAtSec(clips, sources, centerSec);
  const stepSec = stepGear / ((centerClip ? fpsOfClip(centerClip, sources) : 30) * (centerClip?.speed ?? 1));

  // 组件卸载标志：防止图片异步加载完成后对已卸载组件 setState (F12)
  const mountedRef = useRef(true);
  useEffect(() => {
    return () => { mountedRef.current = false; };
  }, []);

  // strip 缩略图缓存：url -> Image；图片加载完成后递增 imgVersion 触发重绘
  const imgCache = useRef<Map<string, HTMLImageElement>>(new Map());
  const [imgVersion, setImgVersion] = useState(0);

  // 音频波形缓存：source_id -> number[]；加载完成后递增 waveformVersion 触发重绘 (L-04)
  const waveformCache = useRef<Map<number, number[]>>(new Map());
  const [waveformVersion, setWaveformVersion] = useState(0);

  // 加载有音频片段的波形数据（有时长的源可能有音频）
  useEffect(() => {
    const audioClips = clips.filter(c => {
      const src = sources.find(s => s.id === c.source_id);
      return src && src.duration_sec > 0;
    });
    audioClips.forEach(async (clip) => {
      if (waveformCache.current.has(clip.source_id)) return;
      try {
        const data = await getWaveform(projectId, clip.source_id);
        if (data.length > 0) {
          waveformCache.current.set(clip.source_id, data);
          if (mountedRef.current) setWaveformVersion(v => v + 1);
        }
      } catch { /* 忽略波形加载失败 */ }
    });
  }, [clips, sources, projectId]);

  const getSheet = useCallback((sid: number, sheet: number): HTMLImageElement | null => {
    const name = `strip_${String(sheet).padStart(3, "0")}.jpg`;
    const url = `/api/projects/${projectId}/sources/${sid}/strip/${name}`;
    let img = imgCache.current.get(url);
    if (!img) {
      img = new Image();
      // 图片异步加载完成后触发重绘，但需检查组件是否已卸载 (F12)
      img.onload = () => { if (mountedRef.current) setImgVersion((v) => v + 1); };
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

    const starts = clipStartsSec(clips, sources);
    const visibleStart = scrollSec;
    const visibleEnd = scrollSec + W / pxPerSecond;
    const colors = ["#5a5a5c", "#3a3a4a", "#4a5a4a", "#5a4a3a"];
    const top = 20, bh = H - 40;

    const activeClip = clipAtSec(clips, sources, centerSec);
    const isAtCenter = (clipId: number) => activeClip?.id === clipId;

    clips.forEach((c, i) => {
      const s = starts[i];
      const durSec = clipDurSec(c, sources);
      const xClip = (s - scrollSec) * pxPerSecond;
      const wClip = durSec * pxPerSecond;
      if (xClip + wClip < -50 || xClip > W + 50) return;

      // 片段间留 2px 间隙，使边界自然可见
      const gap = 2;
      const xGap = xClip + gap / 2;
      const wGap = wClip - gap;

      // 底色块
      ctx.fillStyle = colors[i % colors.length];
      ctx.fillRect(xGap, top, wGap, bh);
      // 片段间白色分隔线（gap 中心画 1px 白线）
      if (i > 0) {
        ctx.strokeStyle = "#fff";
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(xClip, top);
        ctx.lineTo(xClip, top + bh);
        ctx.stroke();
      }

      // 缩略图：裁剪到 clip 区域内，按"固定像素宽 thumbW"平铺，按源真实秒采样。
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
      const slots = thumbSlots(c.in_frame, c.out_frame, wClip, fpsOfClip(c, sources), thumbW);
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

      // 绘制波形 (L-04)：在色块内绘制半透明镜像波形
      // 波形数据覆盖源全时长，需按 clip 的 in_frame/out_frame 裁取对应片段
      const waveData = waveformCache.current.get(c.source_id);
      if (waveData && waveData.length > 0) {
        const src = sources.find(s => s.id === c.source_id);
        const srcDur = src?.duration_sec ?? 0;
        const srcFps = fpsOfClip(c, sources);
        // 计算 clip 在源中的时间范围，映射到波形索引
        let startIdx = 0, endIdx = waveData.length;
        if (srcDur > 0 && srcFps > 0) {
          const inSec = c.in_frame / srcFps;
          const outSec = c.out_frame / srcFps;
          startIdx = Math.max(0, Math.floor((inSec / srcDur) * waveData.length));
          endIdx = Math.min(waveData.length, Math.ceil((outSec / srcDur) * waveData.length));
        }
        const sliceLen = endIdx - startIdx;
        const waveY = top + bh / 2;
        const waveH = bh * 0.6;
        ctx.save();
        ctx.beginPath();
        ctx.rect(xClip, top, wClip, bh);
        ctx.clip();
        ctx.strokeStyle = "rgba(255,255,255,0.4)";
        ctx.lineWidth = 1;
        const samples = Math.min(sliceLen, Math.floor(wClip));
        if (samples > 1) {
          // 上半部分
          ctx.beginPath();
          for (let j = 0; j < samples; j++) {
            const sampleIdx = startIdx + Math.floor((j / samples) * sliceLen);
            const val = waveData[sampleIdx];
            const sx = xClip + (j / samples) * wClip;
            const sy = waveY - val * waveH / 2;
            if (j === 0) ctx.moveTo(sx, sy);
            else ctx.lineTo(sx, sy);
          }
          ctx.stroke();
          // 镜像下半部分
          ctx.beginPath();
          for (let j = 0; j < samples; j++) {
            const sampleIdx = startIdx + Math.floor((j / samples) * sliceLen);
            const val = waveData[sampleIdx];
            const sx = xClip + (j / samples) * wClip;
            const sy = waveY + val * waveH / 2;
            if (j === 0) ctx.moveTo(sx, sy);
            else ctx.lineTo(sx, sy);
          }
          ctx.stroke();
        }
        ctx.restore();
      }

      // 片段边框 — 当前片段用醒目绿色高亮
      const isActive = isAtCenter(c.id);
      ctx.strokeStyle = isActive ? "#32d74b" : "#aaa";
      ctx.lineWidth = isActive ? 3 : 1;
      ctx.strokeRect(xGap, top, wGap, bh);

      // 多选模式下，选中片段加蓝色高亮边框
      if (multiSelectMode && selectedClipIds?.has(c.id)) {
        ctx.strokeStyle = "#0a84ff";
        ctx.lineWidth = 4;
        ctx.strokeRect(xGap, top, wGap, bh);
      }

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

      // 关键帧菱形标记：在片段色块上按 time_sec 定位，不同属性用不同颜色
      if (keyframes && wClip > 0 && durSec > 0) {
        const clipKfs = keyframes.filter(k => k.clip_id === c.id);
        const kfY = top + bh / 2; // 垂直居中
        for (const kf of clipKfs) {
          const kfX = xClip + (kf.time_sec / durSec) * wClip;
          if (kfX < xClip - 6 || kfX > xClip + wClip + 6) continue;
          // 颜色映射：tx/ty=蓝、scale=绿、rotation=紫、brightness/contrast/saturation=橙
          let color = "#ff9500";
          if (kf.property === "tx" || kf.property === "ty") color = "#0a84ff";
          else if (kf.property === "scale") color = "#32d74b";
          else if (kf.property === "rotation") color = "#bf5af2";
          // 菱形 6px
          const half = 3;
          ctx.fillStyle = color;
          ctx.beginPath();
          ctx.moveTo(kfX, kfY - half);
          ctx.lineTo(kfX + half, kfY);
          ctx.lineTo(kfX, kfY + half);
          ctx.lineTo(kfX - half, kfY);
          ctx.closePath();
          ctx.fill();
          // 白色描边增强可见性
          ctx.strokeStyle = "#fff";
          ctx.lineWidth = 1;
          ctx.stroke();
        }
      }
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
        const xs = (starts[i] - scrollSec) * pxPerSecond;
        const xe = xs + clipDurSec(c, sources) * pxPerSecond;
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

    // Ruler: 按秒自适应步长，标签显示时间(与 fps 无关)
    ctx.fillStyle = "#888";
    ctx.font = "10px system-ui";
    const stepSec = rulerStepSec(pxPerSecond, 64);
    const startT = Math.floor(visibleStart / stepSec) * stepSec;
    for (let t = startT; t <= visibleEnd; t += stepSec) {
      const x = (t - scrollSec) * pxPerSecond;
      if (x < 0 || x > W) continue;
      ctx.fillRect(x, 0, 1, 8);
      ctx.fillText(rulerLabelSec(t), x + 3, 8);
    }

    // 标记点：垂直橙色线(2px 宽，全高)，顶部小菱形，非空标签显示在顶部
    if (markers && markers.length) {
      markers.forEach((m) => {
        const x = (m.position_sec - scrollSec) * pxPerSecond;
        if (x < -20 || x > W + 20) return;
        // 垂直线
        ctx.strokeStyle = m.color || "#ff9500";
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.moveTo(x, 0);
        ctx.lineTo(x, H);
        ctx.stroke();
        // 顶部小菱形标记
        ctx.fillStyle = m.color || "#ff9500";
        ctx.beginPath();
        ctx.moveTo(x, 2);
        ctx.lineTo(x + 5, 8);
        ctx.lineTo(x, 14);
        ctx.lineTo(x - 5, 8);
        ctx.closePath();
        ctx.fill();
        // 非空标签：显示在菱形右侧
        if (m.label) {
          ctx.fillStyle = "rgba(0,0,0,0.6)";
          const labelW = Math.min(m.label.length * 6 + 6, 80);
          ctx.fillRect(x + 6, 2, labelW, 12);
          ctx.fillStyle = "#fff";
          ctx.font = "9px system-ui";
          ctx.fillText(m.label, x + 9, 11);
        }
      });
    }

    // Center line (playhead)
    ctx.strokeStyle = "#ff9500";
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(centerX, 0);
    ctx.lineTo(centerX, H);
    ctx.stroke();
  }, [clips, sources, pxPerSecond, scrollSec, W, H, centerX, centerSec, getSheet, imgVersion, waveformVersion, multiSelectMode, selectedClipIds, markers, keyframes]);

  useEffect(() => { draw(); }, [draw]);

  // ---- 触摸手势：单指拖动滚动，双指捏合缩放 ----
  const pointers = useRef<Map<number, { x: number; y: number }>>(new Map());
  const drag = useRef<{ startScroll: number; startX: number; startPx: number; pinchDist0: number } | null>(null);
  // 长按定时器：长按标记点删除，长按空白处添加标记点
  const longPressRef = useRef<{ timer: ReturnType<typeof setTimeout> | null; startX: number; startY: number } | null>(null);
  const clearLongPress = useCallback(() => {
    if (longPressRef.current?.timer) {
      clearTimeout(longPressRef.current.timer);
      longPressRef.current.timer = null;
    }
    longPressRef.current = null;
  }, []);

  // 组件卸载时清理长按定时器
  useEffect(() => {
    return () => clearLongPress();
  }, [clearLongPress]);

  const handlePointerDown = (e: React.PointerEvent) => {
    // 多选模式：点击选中片段，不触发滚动/缩放
    if (multiSelectMode && onClipClick) {
      const rect = (e.currentTarget as HTMLCanvasElement).getBoundingClientRect();
      const x = e.clientX - rect.left;
      const clickSec = scrollSec + x / pxPerSecond;
      const starts = clipStartsSec(clips, sources);
      for (let i = 0; i < clips.length; i++) {
        const s = starts[i];
        const dur = clipDurSec(clips[i], sources);
        if (clickSec >= s && clickSec < s + dur) {
          onClipClick(clips[i].id);
          return;
        }
      }
      return; // 点击空白区域不响应
    }
    (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (pointers.current.size === 1) {
      drag.current = { startScroll: scrollSec, startX: e.clientX, startPx: pxPerSecond, pinchDist0: 0 };
      // 单指按下且提供了标记/关键帧回调时，启动长按定时器(500ms)
      if (onAddMarker || onDeleteMarker || (keyframes && onDeleteKeyframe)) {
        const rect = (e.currentTarget as HTMLCanvasElement).getBoundingClientRect();
        const x = e.clientX - rect.left;
        const clickSec = scrollSec + x / pxPerSecond;
        longPressRef.current = { timer: null, startX: e.clientX, startY: e.clientY };
        longPressRef.current.timer = setTimeout(() => {
          // 检查是否命中关键帧菱形（阈值 10px）
          if (keyframes && onDeleteKeyframe) {
            const starts = clipStartsSec(clips, sources);
            for (let i = 0; i < clips.length; i++) {
              const c = clips[i];
              const clipKfs = keyframes.filter(k => k.clip_id === c.id);
              if (clipKfs.length === 0) continue;
              const s = starts[i];
              const durSec = clipDurSec(c, sources);
              if (durSec <= 0) continue;
              const xClip = (s - scrollSec) * pxPerSecond;
              const wClip = durSec * pxPerSecond;
              for (const kf of clipKfs) {
                const kfX = xClip + (kf.time_sec / durSec) * wClip;
                if (Math.abs(kfX - x) < 10) {
                  if (confirm("Delete this keyframe?")) {
                    onDeleteKeyframe(kf.id);
                  }
                  longPressRef.current = null;
                  return;
                }
              }
            }
          }
          // 检查是否命中已有标记点（阈值 10px）
          const hit = markers?.find((m) => Math.abs((m.position_sec - scrollSec) * pxPerSecond - x) < 10);
          if (hit && onDeleteMarker) {
            if (confirm("Delete this marker?")) {
              onDeleteMarker(hit.id);
            }
          } else if (!hit && onAddMarker) {
            onAddMarker(clickSec);
          }
          longPressRef.current = null;
        }, 500);
      }
    } else if (pointers.current.size === 2) {
      clearLongPress(); // 双指缩放时取消长按
      const pts = [...pointers.current.values()];
      drag.current = {
        startScroll: scrollSec, startX: 0, startPx: pxPerSecond,
        pinchDist0: Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y),
      };
    }
  };

  const handlePointerMove = (e: React.PointerEvent) => {
    if (!pointers.current.has(e.pointerId)) return;
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    // 移动超过阈值时取消长按（判定为拖动而非长按）
    if (longPressRef.current) {
      const dx = Math.abs(e.clientX - longPressRef.current.startX);
      const dy = Math.abs(e.clientY - longPressRef.current.startY);
      if (dx > 10 || dy > 10) clearLongPress();
    }
    const d = drag.current;
    if (!d) return;
    if (pointers.current.size >= 2) {
      // 双指：按距离比例缩放，并以中线为锚保持秒不变
      const pts = [...pointers.current.values()];
      const dist = Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
      const newPx = pinchZoom(d.startPx, d.pinchDist0, dist, 0.2, 2000);
      onZoom?.(newPx);
      onScroll?.(zoomAnchorScrollSec(d.startScroll, centerX, d.startPx, newPx));
    } else {
      // 单指：水平拖动滚动
      onScroll?.(dragScrollSec(d.startScroll, e.clientX - d.startX, pxPerSecond));
    }
  };

  const handlePointerUp = (e: React.PointerEvent) => {
    clearLongPress(); // 抬起时取消长按
    pointers.current.delete(e.pointerId);
    if (pointers.current.size === 0) {
      drag.current = null;
    } else {
      const [only] = [...pointers.current.values()];
      drag.current = { startScroll: scrollSec, startX: only.x, startPx: pxPerSecond, pinchDist0: 0 };
    }
  };

  return (
    <div style={{ position: "relative" }}>
      <div style={{ display: "flex", gap: 4, marginBottom: 4, fontSize: 12 }}>
        <button onClick={() => onScroll?.(scrollSec - stepSec)}>◀ {stepGear}帧</button>
        <button onClick={() => onScroll?.(scrollSec + stepSec)}>{stepGear}帧 ▶</button>
        <button aria-label="Cycle timeline step" onClick={() => setStepGear(STEP_GEARS[(STEP_GEARS.indexOf(stepGear) + 1) % STEP_GEARS.length])}>步进 {stepGear}帧</button>
        {onAddMarker && <button onClick={() => onAddMarker(centerSec)}>+ 标记</button>}
        <span style={{ marginLeft: "auto", color: "#ff9500" }}>中线: {rulerLabelSec(centerSec)}</span>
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
