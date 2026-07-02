import { useEffect, useRef, useCallback, useState, useMemo, memo } from "react";
import { getWaveform, type Source, type Marker, type Keyframe, type AIPlanItem } from "./api";
import { pinchZoom, stripTileIndex, thumbSlots,
  clipStartsSec, clipDurSec, clipAtSec, rulerLabelSec, rulerStepSec,
  zoomAnchorScrollSec, dragScrollSec, fpsOfClip, snapSec, totalSec } from "./timelineMath";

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
  planItems?: AIPlanItem[];
  onApplyPlanItem?: (index: number) => void;
  onRejectPlanItem?: (index: number) => void;
  applyingPlan?: boolean;
  onTrim?: (cid: number, params: { in_frame?: number; out_frame?: number }) => void;
  snapEnabled?: boolean;
  // O-04 长按拾起拖动排序回调：fromClipId 拖动的源片段，toIndex 目标插入位置索引
  onReorder?: (fromClipId: number, toIndex: number) => void;
}

// 时间线 x 轴单位为「秒」：每段宽度 = (out-in)/源fps × pxPerSecond，宽度与时长成正比(混合 fps 不失真)。
export const Timeline = memo(function Timeline({ clips, sources, pxPerSecond, scrollSec, projectId, onScroll, onZoom, multiSelectMode, selectedClipIds, onClipClick, markers, onAddMarker, onDeleteMarker, keyframes, onDeleteKeyframe, planItems, onApplyPlanItem, onRejectPlanItem, applyingPlan, onTrim, snapEnabled, onReorder }: TimelineProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  // AI 计划 overlay canvas：独立层、绝对定位、不拦截主 canvas 交互(为阶段 4 Canvas 分层预留扩展点)
  const overlayRef = useRef<HTMLCanvasElement>(null);
  // 静态层离屏 canvas：缓存色块/缩略图/波形/分组框/刻度尺/关键帧（数据/视图未变时跳过重建）
  const staticCanvasRef = useRef<HTMLCanvasElement | null>(null);
  const staticDirtyRef = useRef(true);
  // 开发模式渲染计数器：追踪 static/dynamic 层绘制次数，便于性能调试
  const staticCountRef = useRef(0);
  const dynamicCountRef = useRef(0);
  // 触发计数器 div 重渲染（ref 变化本身不触发重渲染，需 setState 驱动）
  const [, setRenderCounts] = useState(0);
  const prevDataRef = useRef<{ clips: typeof clips | null; sources: typeof sources | null; markers: typeof markers | null; keyframes: typeof keyframes | null }>({ clips: null, sources: null, markers: null, keyframes: null });
  // 视图参数追踪 ref 声明位置见 imgVersion/waveformVersion 之后（避免引用未初始化变量）
  // 容器 ref（ResizeObserver 监听尺寸变化，防抖 200ms 后标记静态层脏）
  const containerRef = useRef<HTMLDivElement>(null);
  // 高 DPI 适配：canvas 绘图缓冲乘 dpr，CSS 尺寸保持 W/H
  const dpr = typeof window !== "undefined" ? (window.devicePixelRatio || 1) : 1;
  // 容器宽度响应式：通过 ResizeObserver 跟随父级宽度（解决硬编码 390px 在手机横屏/窄屏不适配问题）
  const [W, setW] = useState(390);
  const H = 150;
  const centerX = W / 2;
  const centerSec = scrollSec + centerX / pxPerSecond;

  // 步进：按中线片段源 fps 把"帧"换算为秒，优先 clip.frame_fps(relink 安全)(issue3，与预览区可调一致)
  // 调速片段 1 源帧 = 1/(fps*speed) 时间线秒，故除以 speed 与 PreviewPlayer handleStep 一致
  // 防除零：speed=0 时回退到 0.01，避免 Infinity(P1-8)
  const [stepGear, setStepGear] = useState(1);
  const centerClip = clipAtSec(clips, sources, centerSec);
  const safeSpeed = Math.max(centerClip?.speed ?? 1, 0.01);
  const stepSec = stepGear / ((centerClip ? fpsOfClip(centerClip, sources) : 30) * safeSpeed);

  // 组件卸载标志：防止图片异步加载完成后对已卸载组件 setState (F12)
  // StrictMode 下 effect 双调用：mount → cleanup → mount，需在 mount 时重置为 true，否则第二次 mount 后仍为 false 导致卸载保护失效 (H-1)
  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  // scrollSec ref：双指切单指时用最新值重置 drag.current，避免闭包陈旧导致画面跳变 (M-5)
  const scrollSecRef = useRef(scrollSec);
  scrollSecRef.current = scrollSec;

  // props ref：长按 setTimeout 闭包读取最新 props，避免 500ms 内父组件重渲染传入新 props 时回调用旧值 (M-6)
  const propsRef = useRef({ clips, sources, markers, keyframes, scrollSec, pxPerSecond, onAddMarker, onDeleteMarker, onDeleteKeyframe });
  propsRef.current = { clips, sources, markers, keyframes, scrollSec, pxPerSecond, onAddMarker, onDeleteMarker, onDeleteKeyframe };

  // strip 缩略图缓存：url -> Image；图片加载完成后递增 imgVersion 触发重绘
  const imgCache = useRef<Map<string, HTMLImageElement>>(new Map());
  const [imgVersion, setImgVersion] = useState(0);

  // 音频波形缓存：source_id -> number[]；加载完成后递增 waveformVersion 触发重绘 (L-04)
  const waveformCache = useRef<Map<number, number[]>>(new Map());
  const [waveformVersion, setWaveformVersion] = useState(0);

  // O-05 修剪预览：拖拽期间实时记录当前修剪边的新位置(秒偏移)，驱动 overlay 重绘竖线+帧号(issue1/issue3)
  // null 时不绘制；pointerUp 时清空，避免遗留残留指示
  const [trimPreview, setTrimPreview] = useState<{ clipId: number; edge: "left" | "right"; deltaSec: number } | null>(null);
  // O-06 磁吸辅助线：snap 命中时记录目标秒，draw 时绘制顶到底虚线(issue5)
  // null 时不绘制；pointerUp 时清空，避免遗留残留指示
  const [snapLineSec, setSnapLineSec] = useState<number | null>(null);
  // O-04 拖动排序：长按 500ms 拾起片段后进入拖动态，indicatorX 是插入指示线的 x 坐标(片段间隙)
  // null 时不绘制；pointerUp 时清空，避免遗留残留指示
  const [dragReorder, setDragReorder] = useState<{ clipId: number; indicatorX: number } | null>(null);

  // 视图参数追踪：scrollSec/pxPerSecond/imgVersion/waveformVersion 任一变化时静态层需重建
  // 否则滚动/缩放时静态层不重建，色块/缩略图/波形/刻度尺冻结在旧位置(H1)
  // 声明在 imgVersion/waveformVersion 之后以避免引用未初始化变量（const TDZ）
  const prevViewRef = useRef<{ scrollSec: number; pxPerSecond: number; imgVersion: number; waveformVersion: number }>({ scrollSec, pxPerSecond, imgVersion, waveformVersion });

  // 数据变化检测：clips/sources/markers/keyframes 引用变化 或 视图参数(scrollSec/pxPerSecond/imgVersion/waveformVersion)变化
  // 时标记静态层脏并重建。视图参数变化必须追踪，否则滚动/缩放时静态层不重建，色块/缩略图/波形/刻度尺冻结在旧位置(H1)
  if (prevDataRef.current.clips !== clips ||
      prevDataRef.current.sources !== sources ||
      prevDataRef.current.markers !== markers ||
      prevDataRef.current.keyframes !== keyframes ||
      prevViewRef.current.scrollSec !== scrollSec ||
      prevViewRef.current.pxPerSecond !== pxPerSecond ||
      prevViewRef.current.imgVersion !== imgVersion ||
      prevViewRef.current.waveformVersion !== waveformVersion) {
    staticDirtyRef.current = true;
    prevDataRef.current = { clips, sources, markers, keyframes };
    prevViewRef.current = { scrollSec, pxPerSecond, imgVersion, waveformVersion };
  }

  // O-06 磁吸目标集合：[起点0, ...各段起点, 末尾totalSec](issue4)
  // 用 useMemo 缓存避免每次 pointermove 重复计算 clipStartsSec(issue11)
  const snapTargets = useMemo(() => {
    const starts = clipStartsSec(clips, sources);
    const end = totalSec(clips, sources);
    return [0, ...starts, end];
  }, [clips, sources]);

  // ResizeObserver：容器尺寸变化时防抖 200ms 后标记静态层脏（触发重建）
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    // 特性检测：旧 WebView 不支持 ResizeObserver 会崩 (L-1 兼容性)
    if (typeof ResizeObserver === "undefined") return;
    let timer: ReturnType<typeof setTimeout> | null = null;
    const ro = new ResizeObserver((entries) => {
      if (entries.length === 0) return; // 忽略 polyfill 空回调
      const w = entries[0].contentRect.width;
      if (w > 0) {
        // 容器宽度响应式：最小 320 防过小，跟随父级宽度
        setW(Math.max(320, Math.round(w)));
        if (timer) clearTimeout(timer);
        timer = setTimeout(() => {
          staticDirtyRef.current = true;
          setImgVersion(v => v + 1); // 触发重绘
        }, 200);
      }
    });
    ro.observe(el);
    return () => {
      ro.disconnect();
      if (timer) clearTimeout(timer);
    };
  }, []);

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

  // ---- 静态层绘制（离屏 canvas）：色块/缩略图/波形/分组框/刻度尺/关键帧/片段边框 ----
  // 数据/视图未变时跳过重建（staticDirtyRef 控制），主 canvas 仅 blit 离屏图像 + 绘制动态层。
  const drawStatic = useCallback(() => {
    if (!staticCanvasRef.current) {
      staticCanvasRef.current = document.createElement("canvas");
    }
    const sc = staticCanvasRef.current;
    sc.width = W * dpr;
    sc.height = H * dpr;
    const sctx = sc.getContext("2d")!;
    sctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    sctx.clearRect(0, 0, W, H);
    sctx.fillStyle = "#2c2c2e";
    sctx.fillRect(0, 0, W, H);

    const starts = clipStartsSec(clips, sources);
    const visibleStart = scrollSec;
    const visibleEnd = scrollSec + W / pxPerSecond;
    const colors = ["#5a5a5c", "#3a3a4a", "#4a5a4a", "#5a4a3a"];
    const top = 20, bh = H - 40;

    clips.forEach((c, i) => {
      const s = starts[i];
      const durSec = clipDurSec(c, sources);
      const xClip = (s - scrollSec) * pxPerSecond;
      const wClip = durSec * pxPerSecond;
      if (xClip + wClip < -50 || xClip > W + 50) return;

      const gap = 2;
      const xGap = xClip + gap / 2;
      const wGap = wClip - gap;

      // 底色块
      sctx.fillStyle = colors[i % colors.length];
      sctx.fillRect(xGap, top, wGap, bh);
      // 片段间白色分隔线（gap 中心画 1px 白线）
      if (i > 0) {
        sctx.strokeStyle = "#fff";
        sctx.lineWidth = 1;
        sctx.beginPath();
        sctx.moveTo(xClip, top);
        sctx.lineTo(xClip, top + bh);
        sctx.stroke();
      }

      // 缩略图：裁剪到 clip 区域内，按"固定像素宽 thumbW"平铺，按源真实秒采样。
      sctx.save();
      sctx.beginPath();
      sctx.rect(xClip, top, wClip, bh);
      sctx.clip();
      const probe = getSheet(c.source_id, 0);
      let thumbW = bh;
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
          sctx.drawImage(img, col * tw, row * th, tw, th, segX, top, thumbW, bh);
        }
      }
      sctx.restore();

      // 绘制波形 (L-04)
      const waveData = waveformCache.current.get(c.source_id);
      if (waveData && waveData.length > 0) {
        const src = sources.find(s => s.id === c.source_id);
        const srcDur = src?.duration_sec ?? 0;
        const srcFps = fpsOfClip(c, sources);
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
        sctx.save();
        sctx.beginPath();
        sctx.rect(xClip, top, wClip, bh);
        sctx.clip();
        sctx.strokeStyle = "rgba(255,255,255,0.4)";
        sctx.lineWidth = 1;
        const samples = Math.min(sliceLen, Math.floor(wClip));
        if (samples > 1) {
          sctx.beginPath();
          for (let j = 0; j < samples; j++) {
            const sampleIdx = startIdx + Math.floor((j / samples) * sliceLen);
            const val = waveData[sampleIdx];
            const sx = xClip + (j / samples) * wClip;
            const sy = waveY - val * waveH / 2;
            if (j === 0) sctx.moveTo(sx, sy);
            else sctx.lineTo(sx, sy);
          }
          sctx.stroke();
          sctx.beginPath();
          for (let j = 0; j < samples; j++) {
            const sampleIdx = startIdx + Math.floor((j / samples) * sliceLen);
            const val = waveData[sampleIdx];
            const sx = xClip + (j / samples) * wClip;
            const sy = waveY + val * waveH / 2;
            if (j === 0) sctx.moveTo(sx, sy);
            else sctx.lineTo(sx, sy);
          }
          sctx.stroke();
        }
        sctx.restore();
      }

      // 片段边框（静态层统一灰色，激活高亮在动态层覆盖）
      sctx.strokeStyle = "#aaa";
      sctx.lineWidth = 1;
      sctx.strokeRect(xGap, top, wGap, bh);

      // O-05 修剪手柄：左右边缘 6px 宽半透明白色竖条作为视觉指示(issue2)
      // 宽 6px、高 = 片段高度，仅当 clip 宽度足够时绘制避免小片段视觉污染
      if (wGap > 12) {
        sctx.fillStyle = "rgba(255,255,255,0.4)";
        sctx.fillRect(xGap, top, 6, bh);
        sctx.fillRect(xGap + wGap - 6, top, 6, bh);
      }

      // 左上角片段 id 标签（半透明底）
      sctx.fillStyle = "rgba(0,0,0,0.55)";
      sctx.fillRect(xClip, top, Math.min(wClip, 52), 15);
      sctx.fillStyle = "#fff";
      sctx.font = "bold 10px system-ui";
      sctx.fillText(`#${c.id}`, xClip + 4, top + 11);

      // 关键帧菱形标记
      if (keyframes && wClip > 0 && durSec > 0) {
        const clipKfs = keyframes.filter(k => k.clip_id === c.id);
        const kfY = top + bh / 2;
        for (const kf of clipKfs) {
          const kfX = xClip + (kf.time_sec / durSec) * wClip;
          if (kfX < xClip - 6 || kfX > xClip + wClip + 6) continue;
          let color = "#ff9500";
          if (kf.property === "tx" || kf.property === "ty") color = "#0a84ff";
          else if (kf.property === "scale") color = "#32d74b";
          else if (kf.property === "rotation") color = "#bf5af2";
          const half = 3;
          sctx.fillStyle = color;
          sctx.beginPath();
          sctx.moveTo(kfX, kfY - half);
          sctx.lineTo(kfX + half, kfY);
          sctx.lineTo(kfX, kfY + half);
          sctx.lineTo(kfX - half, kfY);
          sctx.closePath();
          sctx.fill();
          sctx.strokeStyle = "#fff";
          sctx.lineWidth = 1;
          sctx.stroke();
        }
      }
    });

    // 分组红框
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
      sctx.strokeStyle = "#ff3b30";
      sctx.lineWidth = 3;
      sctx.strokeRect(x0 + 1, top - 3, x1 - x0 - 2, bh + 6);
      sctx.fillStyle = "#ff3b30";
      sctx.fillRect(Math.max(0, x0), top - 16, 26, 14);
      sctx.fillStyle = "#fff";
      sctx.font = "bold 10px system-ui";
      sctx.fillText(`G${gi + 1}`, Math.max(0, x0) + 4, top - 5);
    });

    // Ruler
    sctx.fillStyle = "#888";
    sctx.font = "10px system-ui";
    const stepSec = rulerStepSec(pxPerSecond, 64);
    const startT = Math.floor(visibleStart / stepSec) * stepSec;
    for (let t = startT; t <= visibleEnd; t += stepSec) {
      const x = (t - scrollSec) * pxPerSecond;
      if (x < 0 || x > W) continue;
      sctx.fillRect(x, 0, 1, 8);
      sctx.fillText(rulerLabelSec(t), x + 3, 8);
    }

    staticDirtyRef.current = false;
    // 开发模式渲染计数器：静态层重建后递增
    staticCountRef.current++;
  }, [clips, sources, pxPerSecond, scrollSec, W, H, getSheet, imgVersion, waveformVersion, keyframes, dpr]);

  // ---- 动态层绘制（主 canvas）：blit 静态层 + 播放头/选中高亮/标记点 ----
  const draw = useCallback(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    // 开发模式渲染计数器：动态层每次绘制递增
    dynamicCountRef.current++;
    const ctx = canvas.getContext("2d")!;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);

    // 静态层脏时先重建离屏 canvas
    if (staticDirtyRef.current) {
      drawStatic();
    }
    // blit 静态层到主 canvas（设备像素 → CSS 像素映射）
    if (staticCanvasRef.current) {
      ctx.drawImage(staticCanvasRef.current, 0, 0, W * dpr, H * dpr, 0, 0, W, H);
    }

    const starts = clipStartsSec(clips, sources);
    const top = 20, bh = H - 40;
    const activeClip = clipAtSec(clips, sources, centerSec);
    const isAtCenter = (clipId: number) => activeClip?.id === clipId;

    clips.forEach((c, i) => {
      const s = starts[i];
      const durSec = clipDurSec(c, sources);
      const xClip = (s - scrollSec) * pxPerSecond;
      const wClip = durSec * pxPerSecond;
      if (xClip + wClip < -50 || xClip > W + 50) return;
      const gap = 2;
      const xGap = xClip + gap / 2;
      const wGap = wClip - gap;

      // 激活片段绿色高亮边框 + 右下角三角标记
      const isActive = isAtCenter(c.id);
      if (isActive) {
        ctx.strokeStyle = "#32d74b";
        ctx.lineWidth = 3;
        ctx.strokeRect(xGap, top, wGap, bh);
        ctx.fillStyle = "#32d74b";
        ctx.beginPath();
        ctx.moveTo(xGap + wGap - 8, top + bh - 8);
        ctx.lineTo(xGap + wGap, top + bh - 8);
        ctx.lineTo(xGap + wGap, top + bh);
        ctx.fill();
      }

      // 多选模式下，选中片段加蓝色高亮边框
      if (multiSelectMode && selectedClipIds?.has(c.id)) {
        ctx.strokeStyle = "#0a84ff";
        ctx.lineWidth = 4;
        ctx.strokeRect(xGap, top, wGap, bh);
      }
    });

    // 标记点：垂直橙色线(2px 宽，全高)，顶部小菱形，非空标签显示在顶部
    if (markers && markers.length) {
      markers.forEach((m) => {
        const x = (m.position_sec - scrollSec) * pxPerSecond;
        if (x < -20 || x > W + 20) return;
        ctx.strokeStyle = m.color || "#ff9500";
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.moveTo(x, 0);
        ctx.lineTo(x, H);
        ctx.stroke();
        ctx.fillStyle = m.color || "#ff9500";
        ctx.beginPath();
        ctx.moveTo(x, 2);
        ctx.lineTo(x + 5, 8);
        ctx.lineTo(x, 14);
        ctx.lineTo(x - 5, 8);
        ctx.closePath();
        ctx.fill();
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

    // O-06 磁吸辅助线：snapLineSec 非 null 时绘制从顶到底的虚线(issue5)
    if (snapLineSec !== null) {
      const sx = (snapLineSec - scrollSec) * pxPerSecond;
      if (sx >= -20 && sx <= W + 20) {
        ctx.save();
        ctx.setLineDash([4, 4]);
        ctx.strokeStyle = "rgba(255,255,255,0.6)";
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(sx, 0);
        ctx.lineTo(sx, H);
        ctx.stroke();
        ctx.setLineDash([]);
        ctx.restore();
      }
    }

    // O-04 拖动排序插入指示线：dragReorder 非 null 时在 indicatorX 位置绘制红色虚线
    // 使用与 O-06 相同的 setLineDash([4,4]) 风格，颜色用红色 #ff3b30 区分以提示插入位置
    if (dragReorder) {
      const ix = dragReorder.indicatorX;
      if (ix >= -20 && ix <= W + 20) {
        ctx.save();
        ctx.setLineDash([4, 4]);
        ctx.strokeStyle = "#ff3b30";
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.moveTo(ix, 0);
        ctx.lineTo(ix, H);
        ctx.stroke();
        ctx.setLineDash([]);
        ctx.restore();
      }
    }
    // 开发模式触发计数器 div 重渲染（ref 变化本身不触发重渲染）
    if (import.meta.env.MODE !== "production") {
      setRenderCounts(c => c + 1);
    }
  }, [drawStatic, clips, sources, pxPerSecond, scrollSec, W, H, centerX, centerSec, multiSelectMode, selectedClipIds, markers, dpr, snapLineSec, dragReorder]);

  // P1-性能4：draw 调度引入 rAF 节流，pointermove 高频触发 setScrollSec 时合并到下一帧绘制，
  // 避免每次 re-render 都同步执行 draw 造成主线程阻塞。新 draw 触发时 cancel 旧的 rAF。
  const drawRafRef = useRef<number | null>(null);
  useEffect(() => {
    if (drawRafRef.current != null) cancelAnimationFrame(drawRafRef.current);
    drawRafRef.current = requestAnimationFrame(() => {
      draw();
      drawRafRef.current = null;
    });
    return () => {
      if (drawRafRef.current != null) {
        cancelAnimationFrame(drawRafRef.current);
        drawRafRef.current = null;
      }
    };
  }, [draw]);

  // ---- AI 计划 overlay：在主 canvas 之上绘制半透明矩形覆盖层 (L-06) ----
  // 独立 canvas + 绝对定位 + pointer-events:none，不干扰主 canvas 触摸交互。
  // 为阶段 4 Canvas 分层预留扩展点：未来其他装饰层也可按此模式叠加。
  // O-05 修剪预览(issue3)：复用此 overlay 在 trim 拖拽期间绘制竖线+帧号
  const drawPlan = useCallback(() => {
    const canvas = overlayRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d")!;
    // 高 DPI 适配：overlay canvas 绘图缓冲乘 dpr，逻辑坐标保持 W/H
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);
    const top = 20, bh = H - 40;
    if (planItems && planItems.length > 0) {
      const starts = clipStartsSec(clips, sources);
      // 按 action 选定颜色：split=蓝、delete=红、transform=紫、speed=绿
      const colorOf = (a: AIPlanItem["action"]) =>
        a === "split" ? "rgba(59, 130, 246, 0.3)"
        : a === "delete" ? "rgba(239, 68, 68, 0.3)"
        : a === "transform" ? "rgba(168, 85, 247, 0.3)"
        : "rgba(34, 197, 94, 0.3)"; // speed
      planItems.forEach((it) => {
        if (it.clip_index < 0 || it.clip_index >= clips.length) return;
        const c = clips[it.clip_index];
        const s = starts[it.clip_index];
        const durSec = clipDurSec(c, sources);
        const xClip = (s - scrollSec) * pxPerSecond;
        const wClip = durSec * pxPerSecond;
        if (xClip + wClip < -50 || xClip > W + 50) return;
        ctx.fillStyle = colorOf(it.action);
        if (it.action === "split" && it.at_sec !== undefined) {
          // split：在 clip 内 at_sec 处画 4px 宽竖线 + 小色块
          const sx = xClip + it.at_sec * pxPerSecond;
          if (sx < xClip - 4 || sx > xClip + wClip + 4) return;
          ctx.fillRect(sx - 2, top, 4, bh);
        } else {
          // delete/transform/speed：覆盖整个片段
          ctx.fillRect(xClip, top, wClip, bh);
        }
      });
    }
    // O-05 修剪预览：trimPreview 非 null 时在修剪边的新位置画竖线+帧号(issue3)
    if (trimPreview) {
      const clip = clips.find(c => c.id === trimPreview.clipId);
      if (clip) {
        const idx = clips.indexOf(clip);
        const starts = clipStartsSec(clips, sources);
        const clipStart = starts[idx];
        const durSec = clipDurSec(clip, sources);
        // 修剪边新位置(秒)：左边缘 = clipStart + deltaSec；右边缘 = clipStart + durSec + deltaSec
        const edgeSec = trimPreview.edge === "left"
          ? clipStart + trimPreview.deltaSec
          : clipStart + durSec + trimPreview.deltaSec;
        const x = (edgeSec - scrollSec) * pxPerSecond;
        if (x >= -20 && x <= W + 20) {
          ctx.strokeStyle = "#ffd60a";
          ctx.lineWidth = 2;
          ctx.beginPath();
          ctx.moveTo(x, 0);
          ctx.lineTo(x, H);
          ctx.stroke();
          // 计算新位置的帧号用于显示：deltaSec * fps 得到帧差
          const fps = fpsOfClip(clip, sources);
          const startFrame = trimPreview.edge === "left" ? clip.in_frame : clip.out_frame;
          const dFrame = Math.round(trimPreview.deltaSec * fps);
          const newFrame = startFrame + dFrame;
          ctx.fillStyle = "rgba(0,0,0,0.7)";
          ctx.fillRect(x + 2, top + 2, 56, 14);
          ctx.fillStyle = "#fff";
          ctx.font = "10px system-ui";
          ctx.fillText(`f${newFrame}`, x + 5, top + 12);
        }
      }
    }
  }, [clips, sources, pxPerSecond, scrollSec, planItems, W, H, dpr, trimPreview]);

  useEffect(() => { drawPlan(); }, [drawPlan]);

  // ---- 触摸手势：单指拖动滚动，双指捏合缩放 ----
  const pointers = useRef<Map<number, { x: number; y: number }>>(new Map());
  const drag = useRef<{ startScroll: number; startX: number; startPx: number; pinchDist0: number } | null>(null);
  // 长按定时器：长按标记点删除，长按空白处添加标记点
  const longPressRef = useRef<{ timer: ReturnType<typeof setTimeout> | null; startX: number; startY: number } | null>(null);
  // O-05 修剪手柄拖拽状态：记录正在拖拽的片段 ID、边缘、起始帧和起始 x 坐标
  const trimDrag = useRef<{ clipId: number; edge: "left" | "right"; startFrame: number; startClientX: number } | null>(null);
  const clearLongPress = useCallback(() => {
    if (longPressRef.current?.timer) {
      clearTimeout(longPressRef.current.timer);
      longPressRef.current.timer = null;
    }
    longPressRef.current = null;
  }, []);

  // O-04 拖动排序长按定时器：与标记点长按独立，仅在 onReorder 存在 + 命中片段内部时启动
  // 500ms 触发后进入拖动态(dragReorderRef)，移动超过 10px 时取消（判定为滚动）
  const reorderLongPressRef = useRef<{ timer: ReturnType<typeof setTimeout> | null; clipId: number; startX: number; startY: number; pointerId: number } | null>(null);
  // O-04 拖动态：进入后 drag.current 置 null 避免滚动；onPointerMove 更新 indicatorX，onPointerUp 调用 onReorder
  const dragReorderRef = useRef<{ clipId: number; pointerId: number } | null>(null);
  const clearReorderLongPress = useCallback(() => {
    if (reorderLongPressRef.current?.timer) {
      clearTimeout(reorderLongPressRef.current.timer);
      reorderLongPressRef.current.timer = null;
    }
    reorderLongPressRef.current = null;
  }, []);

  // 组件卸载时清理长按定时器
  useEffect(() => {
    return () => {
      clearLongPress();
      clearReorderLongPress();
    };
  }, [clearLongPress, clearReorderLongPress]);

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
    // O-05 修剪手柄检测：单指按下时检查是否在片段左/右边缘 24px 命区内
    if (onTrim && pointers.current.size === 0) {
      const rect = (e.currentTarget as HTMLCanvasElement).getBoundingClientRect();
      const x = e.clientX - rect.left;
      const starts = clipStartsSec(clips, sources);
      const TRIM_HANDLE_PX = 24;
      for (let i = 0; i < clips.length; i++) {
        const c = clips[i];
        const s = starts[i];
        const dur = clipDurSec(c, sources);
        const xLeft = (s - scrollSec) * pxPerSecond;
        const xRight = xLeft + dur * pxPerSecond;
        if (Math.abs(x - xLeft) < TRIM_HANDLE_PX) {
          trimDrag.current = { clipId: c.id, edge: "left", startFrame: c.in_frame, startClientX: e.clientX };
          (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
          pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
          return;
        }
        if (Math.abs(x - xRight) < TRIM_HANDLE_PX) {
          trimDrag.current = { clipId: c.id, edge: "right", startFrame: c.out_frame, startClientX: e.clientX };
          (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
          pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
          return;
        }
      }
    }
    (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (pointers.current.size === 1) {
      drag.current = { startScroll: scrollSec, startX: e.clientX, startPx: pxPerSecond, pinchDist0: 0 };
      // O-04 拖动排序长按：onReorder 存在 + 命中片段内部(非边缘 24px 修剪手柄) → 启动 500ms 长按定时器
      // 与标记点长按独立：命中片段内部时不启动原 longPressRef，避免冲突
      let reorderArmed = false;
      if (onReorder) {
        const rect2 = (e.currentTarget as HTMLCanvasElement).getBoundingClientRect();
        const x2 = e.clientX - rect2.left;
        const starts2 = clipStartsSec(clips, sources);
        const TRIM_HANDLE_PX = 24;
        for (let i = 0; i < clips.length; i++) {
          const c = clips[i];
          const s = starts2[i];
          const dur = clipDurSec(c, sources);
          const xLeft = (s - scrollSec) * pxPerSecond;
          const xRight = xLeft + dur * pxPerSecond;
          // 命中片段内部(不在修剪手柄区域) → 启动 O-04 长按
          if (x2 >= xLeft + TRIM_HANDLE_PX && x2 < xRight - TRIM_HANDLE_PX) {
            const clipId = c.id;
            const pid = e.pointerId;
            reorderArmed = true;
            reorderLongPressRef.current = { timer: null, clipId, startX: e.clientX, startY: e.clientY, pointerId: pid };
            reorderLongPressRef.current.timer = setTimeout(() => {
              if (!reorderLongPressRef.current) return;
              // 长按触发：进入拖动排序态 + 触觉反馈
              try { navigator.vibrate?.(10); } catch { /* 不支持 vibrate 的设备忽略 */ }
              dragReorderRef.current = { clipId, pointerId: pid };
              setDragReorder({ clipId, indicatorX: x2 });
              reorderLongPressRef.current = null;
              // 取消正常滚动 drag，避免长按后拖动同时滚动
              drag.current = null;
            }, 500);
            break;
          }
        }
      }
      // 单指按下且提供了标记/关键帧回调时，启动长按定时器(500ms)
      // O-04 长按已 armed 时跳过，避免与标记点长按冲突
      if (!reorderArmed && (onAddMarker || onDeleteMarker || (keyframes && onDeleteKeyframe))) {
        const rect = (e.currentTarget as HTMLCanvasElement).getBoundingClientRect();
        const x = e.clientX - rect.left;
        const clickSec = scrollSec + x / pxPerSecond;
        longPressRef.current = { timer: null, startX: e.clientX, startY: e.clientY };
        longPressRef.current.timer = setTimeout(() => {
          // 用 propsRef.current 读取最新 props，避免 500ms 内父组件重渲染传入新 props时回调用旧值 (M-6)
          const {
            clips: curClips, sources: curSources, markers: curMarkers, keyframes: curKeyframes,
            scrollSec: curScrollSec, pxPerSecond: curPxPerSecond,
            onAddMarker: curOnAddMarker, onDeleteMarker: curOnDeleteMarker, onDeleteKeyframe: curOnDeleteKeyframe,
          } = propsRef.current;
          // 检查是否命中关键帧菱形（阈值 10px）
          if (curKeyframes && curOnDeleteKeyframe) {
            const starts = clipStartsSec(curClips, curSources);
            for (let i = 0; i < curClips.length; i++) {
              const c = curClips[i];
              const clipKfs = curKeyframes.filter(k => k.clip_id === c.id);
              if (clipKfs.length === 0) continue;
              const s = starts[i];
              const durSec = clipDurSec(c, curSources);
              if (durSec <= 0) continue;
              const xClip = (s - curScrollSec) * curPxPerSecond;
              const wClip = durSec * curPxPerSecond;
              for (const kf of clipKfs) {
                const kfX = xClip + (kf.time_sec / durSec) * wClip;
                if (Math.abs(kfX - x) < 10) {
                  // 长按 500ms 已防误触，直接删除（undo 仅能恢复至上一次快照中的关键帧集合）
                  curOnDeleteKeyframe(kf.id);
                  longPressRef.current = null;
                  return;
                }
              }
            }
          }
          // 检查是否命中已有标记点（阈值 10px）
          const hit = curMarkers?.find((m) => Math.abs((m.position_sec - curScrollSec) * curPxPerSecond - x) < 10);
          if (hit && curOnDeleteMarker) {
            // 长按 500ms 已防误触，直接删除（标记点不在 undo 快照中，不可 undo 恢复）
            curOnDeleteMarker(hit.id);
          } else if (!hit && curOnAddMarker) {
            curOnAddMarker(clickSec);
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
    // O-04 拖动排序：进入拖动态后计算最近间隙并更新插入指示线位置
    if (dragReorderRef.current) {
      const rect = (e.currentTarget as HTMLCanvasElement).getBoundingClientRect();
      const x = e.clientX - rect.left;
      // 间隙位置数组：gapsX[0]=开头, gapsX[i]=clip[i-1] 末尾, ..., gapsX[N]=末尾
      const starts = clipStartsSec(clips, sources);
      const gapsX: number[] = [0];
      for (let i = 0; i < clips.length; i++) {
        const s = starts[i];
        const dur = clipDurSec(clips[i], sources);
        gapsX.push((s - scrollSec) * pxPerSecond + dur * pxPerSecond);
      }
      // 找到 x 最近的间隙
      let nearestIdx = 0;
      let minDist = Math.abs(x - gapsX[0]);
      for (let i = 1; i < gapsX.length; i++) {
        const d = Math.abs(x - gapsX[i]);
        if (d < minDist) { minDist = d; nearestIdx = i; }
      }
      setDragReorder({ clipId: dragReorderRef.current.clipId, indicatorX: gapsX[nearestIdx] });
      return;
    }
    // O-05 修剪手柄拖拽：实时计算 deltaSec 并更新 trimPreview 驱动 overlay 重绘(issue1)
    // 不再 return：拖拽期间持续反馈新位置竖线+帧号；提交在 pointerUp 统一处理
    if (trimDrag.current) {
      const t = trimDrag.current;
      const dx = e.clientX - t.startClientX;
      const deltaSec = dx / pxPerSecond;
      setTrimPreview({ clipId: t.clipId, edge: t.edge, deltaSec });
      return;
    }
    // O-04 长按期间移动超过阈值 → 取消长按（判定为滚动而非长按拾起）
    if (reorderLongPressRef.current) {
      const dx = Math.abs(e.clientX - reorderLongPressRef.current.startX);
      const dy = Math.abs(e.clientY - reorderLongPressRef.current.startY);
      if (dx > 10 || dy > 10) clearReorderLongPress();
    }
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
      let newScrollSec = dragScrollSec(d.startScroll, e.clientX - d.startX, pxPerSecond);
      // O-06 磁吸对齐：snapEnabled 时将中线吸附到剪辑点边界（8px 阈值）
      if (snapEnabled) {
        const newCenterSec = newScrollSec + centerX / pxPerSecond;
        // 视口过滤：仅保留视口附近 [scrollSec-1, scrollSec+W/pxPerSecond+1] 的目标(issue7)
        // 避免对大量剪辑点的全量扫描；1 秒缓冲覆盖 snap 阈值(8px≈0.2s)
        const viewStart = scrollSec - 1;
        const viewEnd = scrollSec + W / pxPerSecond + 1;
        const visibleTargets = snapTargets.filter(t => t >= viewStart && t <= viewEnd);
        const threshold = 8 / pxPerSecond;
        const snapped = snapSec(newCenterSec, visibleTargets, threshold);
        if (snapped !== newCenterSec) {
          // snap 命中：记录辅助线位置(issue5) + 触觉反馈(issue6)
          setSnapLineSec(snapped);
          try { navigator.vibrate?.(10); } catch { /* 不支持 vibrate 的设备忽略 */ }
        } else {
          // 未命中时清空辅助线，避免残留
          if (snapLineSec !== null) setSnapLineSec(null);
        }
        newScrollSec = snapped - centerX / pxPerSecond;
      }
      onScroll?.(newScrollSec);
    }
  };

  // 抬起时统一清理指针追踪 + drag 状态（P2-F4：提取 dragReorder/trimDrag 早退分支的重复清理）
  const finishPointerUp = (pid: number) => {
    pointers.current.delete(pid);
    if (pointers.current.size === 0) drag.current = null;
  };

  const handlePointerUp = (e: React.PointerEvent) => {
    clearLongPress(); // 抬起时取消标记点长按
    clearReorderLongPress(); // 抬起时取消 O-04 长按（如尚未触发）
    // O-04 拖动排序释放：计算目标索引并调用 onReorder
    if (dragReorderRef.current) {
      const { clipId } = dragReorderRef.current;
      dragReorderRef.current = null;
      const indicatorX = dragReorder?.indicatorX ?? 0;
      setDragReorder(null);
      // 根据 indicatorX 计算目标间隙索引（在原 clips 数组中的插入位置）
      const starts = clipStartsSec(clips, sources);
      const gapsX: number[] = [0];
      for (let i = 0; i < clips.length; i++) {
        const s = starts[i];
        const dur = clipDurSec(clips[i], sources);
        gapsX.push((s - scrollSec) * pxPerSecond + dur * pxPerSecond);
      }
      let toIndex = 0;
      let minDist = Math.abs(indicatorX - gapsX[0]);
      for (let i = 1; i < gapsX.length; i++) {
        const d = Math.abs(indicatorX - gapsX[i]);
        if (d < minDist) { minDist = d; toIndex = i; }
      }
      const fromIdx = clips.findIndex(c => c.id === clipId);
      // 仅当 toIndex 不等于原索引且不等于原索引+1（即插入位置不变）时调用
      if (fromIdx >= 0 && toIndex !== fromIdx && toIndex !== fromIdx + 1) {
        onReorder?.(clipId, toIndex);
      }
      finishPointerUp(e.pointerId);
      return;
    }
    // O-05 修剪手柄释放：按拖拽位移换算帧差并提交修剪
    if (trimDrag.current) {
      const t = trimDrag.current;
      trimDrag.current = null;
      // 清空修剪预览，避免 overlay 残留竖线+帧号(issue1/issue3)
      setTrimPreview(null);
      const clip = clips.find(c => c.id === t.clipId);
      if (clip) {
        const fps = fpsOfClip(clip, sources);
        const dx = e.clientX - t.startClientX;
        const dFrame = Math.round((dx / pxPerSecond) * fps);
        if (t.edge === "left") {
          onTrim?.(t.clipId, { in_frame: t.startFrame + dFrame });
        } else {
          onTrim?.(t.clipId, { out_frame: t.startFrame + dFrame });
        }
      }
      finishPointerUp(e.pointerId);
      return;
    }
    // O-06 磁吸辅助线在抬起时清空，避免残留(issue5)
    if (snapLineSec !== null) setSnapLineSec(null);
    pointers.current.delete(e.pointerId);
    if (pointers.current.size === 0) {
      drag.current = null;
    } else {
      const [only] = [...pointers.current.values()];
      // 用 scrollSecRef.current 而非闭包 scrollSec，避免双指拖动期间 setScrollSec 后闭包持有旧值导致切单指瞬间画面跳变 (M-5)
      drag.current = { startScroll: scrollSecRef.current, startX: only.x, startPx: pxPerSecond, pinchDist0: 0 };
    }
  };

  return (
    <div style={{ position: "relative" }}>
      <div style={{ display: "flex", gap: 4, marginBottom: 4, fontSize: 12 }}>
        <button aria-label="Step left" onClick={() => onScroll?.(scrollSec - stepSec)}>◀ {stepGear}帧</button>
        <button aria-label="Step right" onClick={() => onScroll?.(scrollSec + stepSec)}>{stepGear}帧 ▶</button>
        <button aria-label="Cycle timeline step" onClick={() => setStepGear(STEP_GEARS[(STEP_GEARS.indexOf(stepGear) + 1) % STEP_GEARS.length])}>步进 {stepGear}帧</button>
        {onAddMarker && <button aria-label="Add marker" onClick={() => onAddMarker(centerSec)}>+ 标记</button>}
        <span style={{ marginLeft: "auto", color: "#ff9500" }}>中线: {rulerLabelSec(centerSec)}</span>
      </div>
      {/* 相对容器：包裹主 canvas + overlay，让 overlay 精确覆盖主 canvas。
          containerRef 用于 ResizeObserver 监听容器尺寸变化（防抖 200ms 触发静态层重建）。
          容器宽度 100% 跟随父级，W 状态由 ResizeObserver 更新，canvas 缓冲与 CSS 尺寸同步。 */}
      <div ref={containerRef} style={{ position: "relative", width: "100%", height: H }}>
        {/* 高 DPI 适配：绘图缓冲 W*dpr × H*dpr，CSS 尺寸保持 W × H */}
        <canvas ref={canvasRef} width={W * dpr} height={H * dpr}
          aria-label="时间线预览，显示片段色块、缩略图、波形与播放头"
          onPointerDown={handlePointerDown}
          onPointerMove={handlePointerMove}
          onPointerUp={handlePointerUp}
          onPointerCancel={handlePointerUp}
          onDoubleClick={() => onZoom?.(60)}
          style={{ width: W, height: H, background: "#2c2c2e", borderRadius: 4, touchAction: "none" }} />
        {/* AI 计划 overlay：绝对定位覆盖在主 canvas 之上，不拦截触摸事件 */}
        <canvas ref={overlayRef} width={W * dpr} height={H * dpr} data-testid="plan-overlay"
          aria-label="AI 计划覆盖层"
          style={{ position: "absolute", left: 0, top: 0, width: W, height: H, pointerEvents: "none", borderRadius: 4 }} />
        {/* 开发模式渲染计数器：显示 static/dynamic 层绘制次数，便于性能调试 */}
        {import.meta.env.MODE !== "production" && (
          <div style={{ position: "absolute", bottom: 2, left: 4, fontSize: 10, fontFamily: "monospace", color: "rgba(255,255,0,0.8)", pointerEvents: "none", zIndex: 10 }}>
            static:{staticCountRef.current} dynamic:{dynamicCountRef.current}
          </div>
        )}
      </div>
      {/* 接受/拒绝按钮：仅当有计划条目时显示 */}
      {planItems && planItems.length > 0 && (onApplyPlanItem || onRejectPlanItem) && (
        <div style={{ display: "flex", gap: 6, marginTop: 4, fontSize: 12 }}>
          {onApplyPlanItem && <button disabled={applyingPlan} onClick={() => onApplyPlanItem(0)} style={{ opacity: applyingPlan ? 0.5 : 1 }}>接受 AI 计划</button>}
          {onRejectPlanItem && <button disabled={applyingPlan} onClick={() => onRejectPlanItem(0)} style={{ opacity: applyingPlan ? 0.5 : 1 }}>拒绝</button>}
        </div>
      )}
    </div>
  );
});
