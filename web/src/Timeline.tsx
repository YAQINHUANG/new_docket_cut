import { useEffect, useRef, useCallback, useState, useMemo, memo } from "react";
import { getWaveform, apiUrl, type Source, type Marker, type Keyframe, type AIPlanItem } from "./api";
import { pinchZoom, stripTileIndex, thumbSlots,
  clipStartsSec, clipDurSec, clipAtSec, rulerLabelSec, rulerStepSec, stepFrameSec,
  zoomAnchorScrollSec, dragScrollSec, fpsOfClip, snapSec, totalSec } from "./timelineMath";
import { hapticLight } from "./native";
import { useAutomaticQualityHold } from "./useLowBandwidth";

const FRAMES_PER_SHEET = 100;
const MAX_TIMELINE_SHEETS = 64;
const STEP_GEARS = [1, 5, 10, 30, 60]; // 时间线步进档位(帧)，与预览区一致可调

export interface ClipData {
  id: number;
  source_id: number;
  in_frame: number;
  out_frame: number;
  sort_order: number;
  group_id?: number;
  speed?: number;
  reverse?: boolean;
  freeze_duration_sec?: number;
}

interface TimelineProps {
  clips: ClipData[];
  sources: Source[];
  pxPerSecond: number;
  scrollSec: number;
  projectId: number;
  onScroll?: (sec: number) => void;
  onZoom?: (pxPerSecond: number, anchoredScrollSec: number) => void;
  multiSelectMode?: boolean;
  selectedClipIds?: Set<number>;
  onClipClick?: (clipId: number) => void;
  markers?: Marker[];
  onAddMarker?: (sec: number) => void;
  onDeleteMarker?: (id: number) => void;
  keyframes?: Keyframe[];
  onDeleteKeyframe?: (kid: number) => void;
  onMoveKeyframe?: (kid: number, timeSec: number) => void;
  planItems?: AIPlanItem[];
  onApplyPlanItem?: (index: number) => void;
  onRejectPlanItem?: (index: number) => void;
  applyingPlan?: boolean;
  snapEnabled?: boolean;
  // O-04 长按拾起拖动排序回调：fromClipId 拖动的源片段，toIndex 目标插入位置索引
  onReorder?: (fromClipId: number, toIndex: number) => void;
  // 容器实际宽度变化时通知父组件，用于计算中线偏移（修复 centerOffsetSec 硬编码 195 导致 split 偏移/起点移出开头）
  onWidthChange?: (w: number) => void;
  // 全局控制（所有 Tab 可见）：撤销/重做/输出比例
  onUndo?: () => void;
  onRedo?: () => void;
  canUndo?: boolean;
  canRedo?: boolean;
  aspect?: string;
  onAspectChange?: (ratio: string) => void;
  // 非剪辑 Tab 保留时间线预览，但压缩画布高度给底部操作区让位。
  compact?: boolean;
  lowBandwidth?: boolean;
  deferMediaRequests?: boolean;
  onScrubbingChange?: (active: boolean, cancelled?: boolean) => void;
}

// 时间线 x 轴单位为「秒」：每段宽度 = (out-in)/源fps × pxPerSecond，宽度与时长成正比(混合 fps 不失真)。
export const Timeline = memo(function Timeline({ clips, sources, pxPerSecond, scrollSec, projectId, onScroll, onZoom, multiSelectMode, selectedClipIds, onClipClick, markers, onAddMarker, onDeleteMarker, keyframes, onDeleteKeyframe, onMoveKeyframe, planItems, onApplyPlanItem, onRejectPlanItem, applyingPlan, snapEnabled, onReorder, onWidthChange, onUndo, onRedo, canUndo, canRedo, aspect, onAspectChange, compact = false, lowBandwidth = false, deferMediaRequests = false, onScrubbingChange }: TimelineProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  // AI 计划 overlay canvas：独立层、绝对定位、不拦截主 canvas 交互(为阶段 4 Canvas 分层预留扩展点)
  const overlayRef = useRef<HTMLCanvasElement>(null);
  // 静态层离屏 canvas：缓存色块/缩略图/波形/分组框/刻度尺/关键帧（数据/视图未变时跳过重建）
  const staticCanvasRef = useRef<HTMLCanvasElement | null>(null);
  const staticDirtyRef = useRef(true);
  const pointers = useRef<Map<number, { x: number; y: number }>>(new Map());
  const [hasPointer, setHasPointer] = useState(false);
  useAutomaticQualityHold(hasPointer);
  const deferRequests = deferMediaRequests || (lowBandwidth && hasPointer);
  const deferRequestsRef = useRef(deferRequests);
  if (deferRequestsRef.current && !deferRequests) staticDirtyRef.current = true;
  deferRequestsRef.current = deferRequests;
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
  // 紧凑 Tab 只保留一条可识别的时间线色带，避免手机短视口把 AI 操作区推出屏幕。
  const H = compact ? 30 : 100;
  // 切片61：静态层视口偏移 blit —— margin 既是绘制扩展量也是重建触发线
  // 静态层画布宽度 = W + 2*MARGIN_PX，scrollSec 在 ±MARGIN_PX 内不重建，draw 中用 drawImage 偏移
  const MARGIN_PX = W * 0.5;
  const centerX = W / 2;
  const centerSec = scrollSec + centerX / pxPerSecond;

  // 时间线与预览使用同一段内帧网格。
  const [stepGear, setStepGear] = useState(1);
  // v4.3 FE-5: centerClip 提升到 useMemo，静止状态下重渲染时避免重复 O(N) clipAtSec
  // 注：centerSec 在滚动时每帧变化，memo 在滚动场景下仍每帧重算（非热点优化）
  const centerClip = useMemo(() => clipAtSec(clips, sources, centerSec), [clips, sources, centerSec]);
  const stepScroll = (direction: number) => {
    const target = stepFrameSec(clips, sources, centerSec, direction * stepGear);
    onScroll?.(target - centerX / pxPerSecond);
  };

  // 组件卸载标志：防止图片异步加载完成后对已卸载组件 setState (F12)
  // StrictMode 下 effect 双调用：mount → cleanup → mount，需在 mount 时重置为 true，否则第二次 mount 后仍为 false 导致卸载保护失效 (H-1)
  const mountedRef = useRef(true);
  useEffect(() => {
    const imageCache = imgCache.current;
    const waveformDataCache = waveformCache.current;
    const waveformRequests = pendingWaveforms.current;
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      // v3.9 P2-CACHE-1: 组件卸载时清空缩略图和波形缓存，避免长 session 多项目切换累积内存
      imageCache.clear();
      waveformDataCache.clear();
      waveformRequests.clear();
    };
  }, []);

  // scrollSec ref：双指切单指时用最新值重置 drag.current，避免闭包陈旧导致画面跳变 (M-5)
  const scrollSecRef = useRef(scrollSec);
  scrollSecRef.current = scrollSec;

  // props ref：长按 setTimeout 闭包读取最新 props，避免 500ms 内父组件重渲染传入新 props 时回调用旧值 (M-6)
  const propsRef = useRef({ clips, sources, markers, keyframes, scrollSec, pxPerSecond, onAddMarker, onDeleteMarker, onDeleteKeyframe });
  propsRef.current = { clips, sources, markers, keyframes, scrollSec, pxPerSecond, onAddMarker, onDeleteMarker, onDeleteKeyframe };

  // strip 缩略图缓存：url -> Image；图片加载完成后递增 imgVersion 触发静态层重建（图片内容变化）
  const imgCache = useRef<Map<string, HTMLImageElement>>(new Map());
  const [imgVersion, setImgVersion] = useState(0);

  // 音频波形缓存：source_id -> number[]；加载完成后递增 waveformVersion 触发静态层重建 (L-04)
  const waveformCache = useRef<Map<number, number[]>>(new Map());
  const pendingWaveforms = useRef(new Map<number, Promise<number[]>>());
  const [waveformVersion, setWaveformVersion] = useState(0);

  // v3.8 FE-V38-005: 项目切换时清理缓存，避免历史项目的 Image/波形数据驻留内存
  const prevPidRef = useRef(projectId);
  if (prevPidRef.current !== projectId) {
    prevPidRef.current = projectId;
    imgCache.current.clear();
    waveformCache.current.clear();
    pendingWaveforms.current.clear();
  }

  // 视图版本：ResizeObserver 等触发重绘但不涉及静态层内容变化的场景用（P1-PERF-4）
  // 与 imgVersion/waveformVersion 区分：后者触发静态层重建（内容变化），前者只触发 draw（布局变化）
  const [, setViewVersion] = useState(0);

  // O-06 磁吸辅助线：snap 命中时记录目标秒，draw 时绘制顶到底虚线(issue5)
  // null 时不绘制；pointerUp 时清空，避免遗留残留指示
  const [snapLineSec, setSnapLineSec] = useState<number | null>(null);
  // O-04 拖动排序：长按 500ms 拾起片段后进入拖动态，indicatorX 是插入指示线的 x 坐标(片段间隙)
  // null 时不绘制；pointerUp 时清空，避免遗留残留指示
  const [dragReorder, setDragReorder] = useState<{ clipId: number; indicatorX: number } | null>(null);
  // P1-CORR-1: ref 追踪 snap 目标，避免 useState 闭包陈旧导致 haptic 误触发
  const lastSnapRef = useRef<number | null>(null);
  // P1-CORR-4: ref 镜像 indicatorX，避免 draw 函数闭包陈旧导致指示线位置滞后
  const dragReorderXRef = useRef<number>(0);

  // 视图参数追踪：pxPerSecond/imgVersion/waveformVersion 变化时静态层需重建
  // scrollSec 变化在 MARGIN_PX 内不重建（切片61：blit 偏移即可），超出 MARGIN_PX 才重建
  // 声明在 imgVersion/waveformVersion 之后以避免引用未初始化变量（const TDZ）
  const prevViewRef = useRef<{ pxPerSecond: number; imgVersion: number; waveformVersion: number }>({ pxPerSecond, imgVersion, waveformVersion });
  // 切片61：追踪静态层绘制时的 scrollSec（drawStatic 末尾同步），draw 中计算 blit 偏移
  const staticScrollSecRef = useRef<number>(scrollSec);

  // 数据变化检测：clips/sources/markers/keyframes 引用变化 或 视图参数(pxPerSecond/imgVersion/waveformVersion)变化
  // 或 scrollSec 偏移超出 MARGIN_PX 时标记静态层脏并重建
  if (prevDataRef.current.clips !== clips ||
      prevDataRef.current.sources !== sources ||
      prevDataRef.current.markers !== markers ||
      prevDataRef.current.keyframes !== keyframes ||
      prevViewRef.current.pxPerSecond !== pxPerSecond ||
      prevViewRef.current.imgVersion !== imgVersion ||
      prevViewRef.current.waveformVersion !== waveformVersion) {
    staticDirtyRef.current = true;
    prevDataRef.current = { clips, sources, markers, keyframes };
    prevViewRef.current = { pxPerSecond, imgVersion, waveformVersion };
  }
  // scrollSec 偏移超出 MARGIN_PX 时触发重建（margin 内 blit 偏移即可，无需重建）
  if (Math.abs(scrollSec - staticScrollSecRef.current) * pxPerSecond >= MARGIN_PX) {
    staticDirtyRef.current = true;
  }

  // P2-PERF-1(v1.8): clipStartsSec useMemo 缓存 —— drawStatic/draw 每帧都调用，避免 O(N) 重复计算
  // 复用范围：snapTargets / gapsX / drawStatic / draw / handlePointerDown 多选 / handlePointerDown reorder
  // longPress 回调内使用 propsRef.current 的 curClips/curSources，需独立计算（无法复用此 memo）
  const clipStarts = useMemo(() => clipStartsSec(clips, sources), [clips, sources]);
  // v4.3 FE-8: clipIdxMap 预构建 O(1) 查找，drawPlan 中避免 O(P×N) findIndex
  const clipIdxMap = useMemo(() => {
    const m = new Map<number, number>();
    clips.forEach((c, i) => m.set(c.id, i));
    return m;
  }, [clips]);
  // v4.4 P2-FE-5: keyframesByClip 预构建 O(1) 查找，drawStatic 中避免 O(C×K) filter
  const keyframesByClip = useMemo(() => {
    const m = new Map<number, Keyframe[]>();
    if (!keyframes) return m;
    for (const k of keyframes) {
      const arr = m.get(k.clip_id);
      if (arr) arr.push(k); else m.set(k.clip_id, [k]);
    }
    return m;
  }, [keyframes]);

  // O-06 磁吸目标集合：[起点0, ...各段起点, 末尾totalSec](issue4)
  // 用 useMemo 缓存避免每次 pointermove 重复计算 clipStartsSec(issue11)
  const snapTargets = useMemo(() => {
    const end = totalSec(clips, sources);
    return [0, ...clipStarts, end];
  }, [clipStarts, clips, sources]);

  // 只显示块之间的落点，连续组成员之间没有可插入的间隙。
  const reorderGaps = useMemo(() => {
    const gaps = [{ index: 0, x: -scrollSec * pxPerSecond }];
    for (let i = 0; i < clips.length; i++) {
      const group = clips[i].group_id;
      if (group && group === clips[i + 1]?.group_id) continue;
      const end = clipStarts[i] + clipDurSec(clips[i], sources);
      gaps.push({ index: i + 1, x: (end - scrollSec) * pxPerSecond });
    }
    return gaps;
  }, [clips, sources, scrollSec, pxPerSecond, clipStarts]);

  function nearestReorderGap(x: number) {
    return reorderGaps.reduce((closest, gap) => (
      Math.abs(gap.x - x) < Math.abs(closest.x - x) ? gap : closest
    ));
  }

  // v5.8 P2-PERF: 最近标记缓存 useMemo —— 避免每次 render 遍历 markers O(N) 查找
  const nearestMarker = useMemo(() => {
    if (!markers || markers.length === 0) return null;
    let nearest: Marker | null = null;
    let minDist = Infinity;
    for (const m of markers) {
      const d = Math.abs(m.position_sec - centerSec);
      if (d < minDist) { minDist = d; nearest = m; }
    }
    return minDist < 1.0 ? nearest : null;
  }, [markers, centerSec]);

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
        const newW = Math.max(320, Math.round(w));
        setW(newW);
        onWidthChange?.(newW);
        if (timer) clearTimeout(timer);
        timer = setTimeout(() => {
          staticDirtyRef.current = true;
          setViewVersion(v => v + 1); // 触发重绘（P1-PERF-4：viewVersion 独立，不污染 imgVersion 语义）
        }, 200);
      }
    });
    ro.observe(el);
    return () => {
      ro.disconnect();
      if (timer) clearTimeout(timer);
    };
  }, [onWidthChange]);

  // 加载有音频片段的波形数据（有时长的源可能有音频）
  useEffect(() => {
    if (deferRequests || (lowBandwidth && pointers.current.size > 0)) return;
    const sourceIds = new Set(clips.map(clip => clip.source_id));
    for (const source of sources) {
      const sid = source.id;
      if (!sourceIds.has(sid) || source.duration_sec <= 0 || waveformCache.current.has(sid) || pendingWaveforms.current.has(sid)) continue;
      const request = getWaveform(projectId, sid);
      pendingWaveforms.current.set(sid, request);
      void request.then((data) => {
        if (mountedRef.current && pendingWaveforms.current.get(sid) === request && data.length > 0) {
          waveformCache.current.set(sid, data);
          setWaveformVersion(version => version + 1);
        }
      }).catch(() => {}).finally(() => {
        if (pendingWaveforms.current.get(sid) === request) pendingWaveforms.current.delete(sid);
      });
    }
  }, [clips, sources, projectId, deferRequests, lowBandwidth]);

  const getSheet = useCallback((sid: number, sheet: number, revision?: string): HTMLImageElement | null => {
    const name = `strip_${String(sheet).padStart(3, "0")}.jpg`;
    const path = revision === undefined ? `strip/${name}` : `frame-strip/${sheet}`;
    const url = apiUrl(`/api/projects/${projectId}/sources/${sid}/${path}`);
    const key = revision === undefined ? url : `${url}#${revision}`;
    let img = imgCache.current.get(key);
    if (!img) {
      if (deferRequestsRef.current || (lowBandwidth && pointers.current.size > 0)) return null;
      img = new Image();
      // 图片异步加载完成后触发重绘，但需检查组件是否已卸载 (F12)
      img.onload = () => { if (mountedRef.current) setImgVersion((v) => v + 1); };
      imgCache.current.set(key, img);
      if (imgCache.current.size > MAX_TIMELINE_SHEETS) {
        const oldest = imgCache.current.keys().next().value;
        if (oldest !== undefined) imgCache.current.delete(oldest);
      }
      img.src = url;
      return null;
    }
    return img.complete && img.naturalWidth > 0 ? img : null;
  }, [projectId, lowBandwidth]);

  // ---- 静态层绘制（离屏 canvas）：色块/缩略图/波形/分组框/刻度尺/关键帧/片段边框 ----
  // 数据/视图未变时跳过重建（staticDirtyRef 控制），主 canvas 仅 blit 离屏图像 + 绘制动态层。
  // P1-PERF-3：改用 useRef 模式持有最新闭包，避免 useCallback 依赖项过多导致函数引用频繁重建
  const drawStaticRef = useRef<() => void>(() => {});
  const drawStatic = () => {
    if (!staticCanvasRef.current) {
      staticCanvasRef.current = document.createElement("canvas");
    }
    const sc = staticCanvasRef.current;
    // 切片61：画布宽度扩大到 W + 2*MARGIN_PX（左右各扩展 MARGIN_PX）
    sc.width = (W + 2 * MARGIN_PX) * dpr;
    sc.height = H * dpr;
    const sctx = sc.getContext("2d")!;
    sctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    sctx.clearRect(0, 0, W + 2 * MARGIN_PX, H);
    // 底色镜像 --color-viz-timeline-bg，canvas 不支持 CSS 变量
    sctx.fillStyle = "#2c2c2e";
    sctx.fillRect(0, 0, W + 2 * MARGIN_PX, H);

    // 切片61：以当前 scrollSec 为新基准绘制（重建后 staticScrollSecRef 同步）
    staticScrollSecRef.current = scrollSec;
    const baseSec = scrollSec;
    // P2-PERF-1(v1.8): 复用 useMemo 缓存的 clipStarts，避免每帧重新计算
    const starts = clipStarts;
    const visibleStart = baseSec - MARGIN_PX / pxPerSecond;
    const visibleEnd = baseSec + (W + MARGIN_PX) / pxPerSecond;
    const colors = ["#5a5a5c", "#3a3a4a", "#4a5a4a", "#5a4a3a"];
    // 紧凑模式仍需保留可见片段高度；沿用默认 top=20 会在 H=30 时产生负高度。
    const top = compact ? 4 : 20;
    const bh = Math.max(8, H - top - (compact ? 4 : 20));

    clips.forEach((c, i) => {
      const s = starts[i];
      const durSec = clipDurSec(c, sources);
      // 切片61：x 坐标加 MARGIN_PX 偏移（静态层画布左 margin 区）
      const xClip = (s - baseSec) * pxPerSecond + MARGIN_PX;
      const wClip = durSec * pxPerSecond;
      // 切片61 修复 P1-1：裁剪扩展到全画布 [0, W+2*MARGIN_PX]，确保 margin 区域有内容（blit 偏移时不出现空白带）
      if (xClip + wClip < -50 || xClip > W + 2 * MARGIN_PX + 50) return;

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
      // P2-CORR-5: naturalHeight=0 防护（图片加载异常或元数据缺失时 naturalHeight 可能为 0）
      // 此时 aspect=Infinity 会导致 thumbW 极大值，回退到默认 thumbW=bh（probe 不存在时的行为）
      if (probe && probe.naturalHeight > 0) {
        const aspect = (probe.naturalWidth / 10) / (probe.naturalHeight / 10);
        thumbW = Math.max(8, Math.min(Math.round(bh * aspect), W));
      }
      const slots = thumbSlots(c.in_frame, c.out_frame, wClip, fpsOfClip(c, sources), thumbW,
        -xClip, W + 2 * MARGIN_PX - xClip);
      for (const slot of slots) {
        const segX = xClip + slot.offsetX;
        // 切片61 修复 P1-1：缩略图裁剪扩展到全画布范围
        if (segX + thumbW < 0 || segX > W + 2 * MARGIN_PX) continue;
        const { sheet, col, row } = stripTileIndex(slot.sec);
        const img = getSheet(c.source_id, sheet);
        if (img) {
          const tw = img.naturalWidth / 10;
          const th = img.naturalHeight / 10;
          sctx.drawImage(img, col * tw, row * th, tw, th, segX, top, thumbW, bh);
        }
      }
      // Draw the true source frame in each visible frame slot once the
      // timeline has room to show individual frames. Coarse sheets stay
      // visible while the precise sheet is loading.
      const source = sources.find(s => s.id === c.source_id);
      const clipFps = fpsOfClip(c, sources);
      const frameWidth = pxPerSecond / (clipFps * (c.speed ?? 1));
      if (source?.status === "ready" && frameWidth >= 16 && !c.freeze_duration_sec) {
        const sourceFps = source.fps && source.fps <= 120 ? source.fps : clipFps;
        const first = Math.max(0, Math.floor(-xClip / frameWidth));
        const end = Math.min(c.out_frame - c.in_frame, Math.ceil((W + 2 * MARGIN_PX - xClip) / frameWidth));
        for (let i = first; i < end; i++) {
          const clipFrame = c.reverse ? c.out_frame - 1 - i : c.in_frame + i;
          const sourceFrame = Math.round(clipFrame * sourceFps / clipFps);
          const tile = sourceFrame % FRAMES_PER_SHEET;
          const img = getSheet(c.source_id, Math.floor(sourceFrame / FRAMES_PER_SHEET), source.quick_hash || source.proxy_path || "");
          if (!img) continue;
          const tw = img.naturalWidth / 10;
          const th = img.naturalHeight / 10;
          sctx.drawImage(img, (tile % 10) * tw, Math.floor(tile / 10) * th, tw, th, xClip + i * frameWidth, top, frameWidth, bh);
        }
      }
      sctx.restore();

      // 绘制波形 (L-04)
      const waveData = waveformCache.current.get(c.source_id);
      if (waveData && waveData.length > 0) {
        const srcDur = source?.duration_sec ?? 0;
        const srcFps = clipFps;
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

      // 左上角片段 id 标签（半透明底）
      sctx.fillStyle = "rgba(0,0,0,0.55)";
      sctx.fillRect(xClip, top, Math.min(wClip, 52), 15);
      sctx.fillStyle = "#fff";
      sctx.font = "bold 10px system-ui";
      sctx.fillText(`#${c.id}`, xClip + 4, top + 11);

      // 关键帧菱形标记
      // v4.4 P2-FE-5: 用 keyframesByClip O(1) 查找替代 keyframes.filter O(K) 遍历
      const clipKfs = keyframesByClip.get(c.id);
      if (clipKfs && wClip > 0 && durSec > 0) {
        const kfY = top + bh / 2;
        for (const kf of clipKfs) {
          const kfX = xClip + (kf.time_sec / durSec) * wClip;
          if (kfX < xClip - 6 || kfX > xClip + wClip + 6) continue;
          // 关键帧色镜像 --color-viz-* 变量，canvas 不支持 CSS 变量
          let color = "#ff9500"; // move (--color-viz-move)
          if (kf.property === "tx" || kf.property === "ty") color = "#0a84ff"; // split (--color-viz-split)
          else if (kf.property === "scale") color = "#32d74b";
          else if (kf.property === "rotation") color = "#bf5af2"; // duplicate (--color-viz-duplicate)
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

    // v4.4 P2-FE-6: 单次遍历预计算分组边界，消除 O(G²) includes + O(G×C) 嵌套 forEach
    const groupBounds = new Map<number, {x0: number; x1: number}>();
    const groupOrder: number[] = [];
    clips.forEach((c, i) => {
      const g = c.group_id ?? 0;
      if (g === 0) return;
      const xs = (starts[i] - baseSec) * pxPerSecond + MARGIN_PX;
      const xe = xs + clipDurSec(c, sources) * pxPerSecond;
      const b = groupBounds.get(g);
      if (b) {
        if (xs < b.x0) b.x0 = xs;
        if (xe > b.x1) b.x1 = xe;
      } else {
        groupBounds.set(g, {x0: xs, x1: xe});
        groupOrder.push(g);
      }
    });
    groupOrder.forEach((g, gi) => {
      const b = groupBounds.get(g)!;
      // 切片61 修复 P1-1：分组框裁剪扩展到全画布范围
      if (b.x1 <= 0 || b.x0 >= W + 2 * MARGIN_PX) return;
      sctx.strokeStyle = "#ff3b30";
      sctx.lineWidth = 3;
      sctx.strokeRect(b.x0 + 1, top - 3, b.x1 - b.x0 - 2, bh + 6);
      sctx.fillStyle = "#ff3b30";
      sctx.fillRect(Math.max(MARGIN_PX, b.x0), top - 16, 26, 14);
      sctx.fillStyle = "#fff";
      sctx.font = "bold 10px system-ui";
      sctx.fillText(`G${gi + 1}`, Math.max(MARGIN_PX, b.x0) + 4, top - 5);
    });

    // Ruler（颜色镜像 --color-viz-fallback，canvas 不支持 CSS 变量）
    sctx.fillStyle = "#888";
    sctx.font = "10px system-ui";
    const stepSec = rulerStepSec(pxPerSecond, 64);
    const startT = Math.floor(visibleStart / stepSec) * stepSec;
    for (let t = startT; t <= visibleEnd; t += stepSec) {
      const x = (t - baseSec) * pxPerSecond + MARGIN_PX;
      // 切片61 修复 P1-1：刻度尺裁剪扩展到全画布范围
      if (x < 0 || x > W + 2 * MARGIN_PX) continue;
      sctx.fillRect(x, 0, 1, 8);
      sctx.fillText(rulerLabelSec(t), x + 3, 8);
    }

    staticDirtyRef.current = false;
    // 开发模式渲染计数器：静态层重建后递增
    staticCountRef.current++;
  };
  drawStaticRef.current = drawStatic;

  // ---- 动态层绘制（主 canvas）：blit 静态层 + 播放头/选中高亮/标记点 ----
  // P1-PERF-3：改用 useRef 模式，rAF 调用 drawRef.current() 持有最新闭包
  const drawRef = useRef<() => void>(() => {});
  const lastRenderCountUpdateRef = useRef(0);
  const draw = () => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    // 开发模式渲染计数器：动态层每次绘制递增
    dynamicCountRef.current++;
    const ctx = canvas.getContext("2d")!;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);

    // 静态层脏时先重建离屏 canvas
    // 切片61 修复 P1-2：W 变化时静态画布尺寸可能不匹配，强制重建（避免 blit 越界）
    if (staticCanvasRef.current && staticCanvasRef.current.width !== (W + 2 * MARGIN_PX) * dpr) {
      staticDirtyRef.current = true;
    }
    if (staticDirtyRef.current) {
      drawStaticRef.current();
    }
    // 切片61：blit 静态层到主 canvas，按 scrollSec 偏移计算源坐标
    // 源坐标 = (MARGIN_PX + offsetPx) * dpr，源宽 = W * dpr（设备像素，不受 setTransform 影响）
    if (staticCanvasRef.current) {
      const offsetPx = (scrollSec - staticScrollSecRef.current) * pxPerSecond;
      ctx.drawImage(staticCanvasRef.current,
        (MARGIN_PX + offsetPx) * dpr, 0, W * dpr, H * dpr,
        0, 0, W, H);
    }

    // P2-PERF-1(v1.8): 复用 useMemo 缓存的 clipStarts
    const starts = clipStarts;
    // 与静态层保持相同几何参数，避免紧凑模式动态边框落到负高度区域。
    const top = compact ? 4 : 20;
    const bh = Math.max(8, H - top - (compact ? 4 : 20));
    // v4.4 P2-FE-1: 复用 useMemo 缓存的 centerClip，避免 draw 每帧重复 O(N) clipAtSec
    const isAtCenter = (clipId: number) => centerClip?.id === clipId;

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

      // 多选模式下，选中片段加蓝色高亮边框（色镜像 --color-viz-split，canvas 不支持 CSS 变量）
      if (multiSelectMode && selectedClipIds?.has(c.id)) {
        ctx.strokeStyle = "#0a84ff";
        ctx.lineWidth = 4;
        ctx.strokeRect(xGap, top, wGap, bh);
      }
    });

    // 标记点：垂直橙色线(2px 宽，全高)，顶部小菱形，非空标签显示在顶部
    // 颜色镜像 --color-viz-move，canvas 不支持 CSS 变量；m.color 来自 API 数据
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

    // Center line (playhead)（色镜像 --color-viz-move，canvas 不支持 CSS 变量）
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
    // P1-CORR-4: 使用 ref 镜像的 indicatorX，避免 draw 函数闭包陈旧导致指示线位置滞后
    if (dragReorder) {
      const ix = dragReorderXRef.current;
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
    // 开发模式触发计数器 div 重渲染（P1-PERF-3：节流 100ms 避免每帧 setState 导致 draw→re-render→draw 循环）
    if (import.meta.env.MODE !== "production") {
      const now = Date.now();
      if (now - lastRenderCountUpdateRef.current > 100) {
        lastRenderCountUpdateRef.current = now;
        setRenderCounts(c => c + 1);
      }
    }
  };
  drawRef.current = draw;

  // P1-PERF-3：rAF 调度改为无依赖数组，用 drawRef.current() 持有最新闭包
  // 每次 re-render 都 cleanup + 重新调度（React 18 自动批处理确保同帧多次 setState 只触发一次 re-render）
  // 去掉 [draw] 依赖避免 useCallback 重建触发 effect 重跑（drawRef.current 每渲染更新）
  const drawRafRef = useRef<number | null>(null);
  useEffect(() => {
    if (drawRafRef.current != null) cancelAnimationFrame(drawRafRef.current);
    drawRafRef.current = requestAnimationFrame(() => {
      drawRef.current();
      drawRafRef.current = null;
    });
    return () => {
      if (drawRafRef.current != null) {
        cancelAnimationFrame(drawRafRef.current);
        drawRafRef.current = null;
      }
    };
  });

  // ---- AI 计划 overlay：在主 canvas 之上绘制半透明矩形覆盖层 (L-06) ----
  // 独立 canvas + 绝对定位 + pointer-events:none，不干扰主 canvas 触摸交互。
  // 为阶段 4 Canvas 分层预留扩展点：未来其他装饰层也可按此模式叠加。
  const drawPlan = useCallback(() => {
    const canvas = overlayRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d")!;
    // 高 DPI 适配：overlay canvas 绘图缓冲乘 dpr，逻辑坐标保持 W/H
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);
    const top = 20, bh = H - 40;
    if (planItems && planItems.length > 0) {
      // P2-PERF-1(v1.8): 复用 useMemo 缓存的 clipStarts
      const starts = clipStarts;
      // 按 action 选定颜色：split=蓝、delete=红、transform=紫、speed=绿
      const colorOf = (a: AIPlanItem["action"]) =>
        a === "split" ? "rgba(59, 130, 246, 0.3)"
        : a === "delete" ? "rgba(239, 68, 68, 0.3)"
        : a === "transform" ? "rgba(168, 85, 247, 0.3)"
        : "rgba(34, 197, 94, 0.3)"; // speed
      planItems.forEach((it) => {
        // F2 修复：优先用稳定 clip_id 定位片段，clip_index 仅作旧版兼容回退。
        // 避免生成计划后用户编辑时间线导致下标漂移，画错片段。
        // v4.3 FE-8: 用 clipIdxMap O(1) 查找替代 findIndex O(N)
        let ci = -1;
        if (it.clip_id != null) {
          ci = clipIdxMap.get(it.clip_id) ?? -1;
        }
        if (ci < 0) ci = it.clip_index;
        if (ci < 0 || ci >= clips.length) return;
        const c = clips[ci];
        const s = starts[ci];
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
  }, [clips, sources, pxPerSecond, scrollSec, planItems, W, H, dpr, clipIdxMap, clipStarts]);

  useEffect(() => { drawPlan(); }, [drawPlan]);

  // ---- 触摸手势：单指拖动滚动，双指捏合缩放 ----
  const keyframeDrag = useRef<{ id: number; pointer: number; startX: number; time: number; duration: number } | null>(null);
  const [keyframeDragX, setKeyframeDragX] = useState<number>();
  const scrubbingRef = useRef(false);
  const scrubbingCallbackRef = useRef(onScrubbingChange);
  scrubbingCallbackRef.current = onScrubbingChange;
  const reportScrubbing = useCallback((active: boolean, cancelled = false) => {
    if (scrubbingRef.current === active) return;
    scrubbingRef.current = active;
    if (cancelled) scrubbingCallbackRef.current?.(active, true);
    else scrubbingCallbackRef.current?.(active);
  }, []);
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

  // O-04 拖动排序长按定时器：与标记点长按独立，仅在 onReorder 存在 + 命中片段内部时启动
  // 500ms 触发后进入拖动态(dragReorderRef)，移动超过 10px 时取消（判定为滚动）
  const reorderLongPressRef = useRef<{ timer: ReturnType<typeof setTimeout> | null; clipId: number; startX: number; startY: number; pointerId: number } | null>(null);
  // O-04 拖动态：进入后 drag.current 置 null 避免滚动；onPointerMove 更新 indicatorX，onPointerUp 调用 onReorder
  const dragReorderRef = useRef<{ clipId: number; pointerId: number; targetIndex?: number; beforeClipId?: number } | null>(null);
  // v4.3 FE-6: 缓存 canvas getBoundingClientRect，handlePointerMove 复用避免每帧强制回流
  const canvasRectRef = useRef<DOMRect | null>(null);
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
      reportScrubbing(false, true);
    };
  }, [clearLongPress, clearReorderLongPress, reportScrubbing]);

  const handlePointerDown = (e: React.PointerEvent) => {
    // v4.3 FE-7: 获取一次 rect 缓存到 ref，handlePointerMove 复用，消除每帧 getBoundingClientRect 强制回流
    const rect = (e.currentTarget as HTMLCanvasElement).getBoundingClientRect();
    canvasRectRef.current = rect;
    // 多选模式：点击选中片段，不触发滚动/缩放
    if (multiSelectMode && onClipClick) {
      const x = e.clientX - rect.left;
      const clickSec = scrollSec + x / pxPerSecond;
      // P2-PERF-1(v1.8): 复用 useMemo 缓存的 clipStarts
      const starts = clipStarts;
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
      setHasPointer(true);
      if (onMoveKeyframe && Math.abs(e.clientY - rect.top - H/2) <= 10) {
        const x = e.clientX - rect.left;
        const key = keyframes?.find((frame) => {
          const index = clipIdxMap.get(frame.clip_id);
          return index !== undefined && Math.abs((clipStarts[index] + frame.time_sec - scrollSec) * pxPerSecond - x) <= 7;
        });
        if (key) {
          const clip = clips[clipIdxMap.get(key.clip_id)!];
          keyframeDrag.current = { id: key.id, pointer: e.pointerId, startX: e.clientX, time: key.time_sec, duration: clipDurSec(clip, sources) };
          return;
        }
      }
      drag.current = { startScroll: scrollSec, startX: e.clientX, startPx: pxPerSecond, pinchDist0: 0 };
      // O-04 拖动排序长按：onReorder 存在 + 命中片段内部 → 启动 500ms 长按定时器
      // 与标记点长按独立：命中片段内部时不启动原 longPressRef，避免冲突
      let reorderArmed = false;
      if (onReorder) {
        // v4.3 FE-7: 复用顶部缓存的 rect
        const x2 = e.clientX - rect.left;
        // P2-PERF-1(v1.8): 复用 useMemo 缓存的 clipStarts
        const starts2 = clipStarts;
        for (let i = 0; i < clips.length; i++) {
          const c = clips[i];
          const s = starts2[i];
          const dur = clipDurSec(c, sources);
          const xLeft = (s - scrollSec) * pxPerSecond;
          const xRight = xLeft + dur * pxPerSecond;
          // 命中片段内部 → 启动 O-04 长按
          if (x2 >= xLeft && x2 < xRight) {
            const clipId = c.id;
            const pid = e.pointerId;
            reorderArmed = true;
            reorderLongPressRef.current = { timer: null, clipId, startX: e.clientX, startY: e.clientY, pointerId: pid };
            reorderLongPressRef.current.timer = setTimeout(() => {
              if (!reorderLongPressRef.current) return;
              // 长按触发：进入拖动排序态 + 触觉反馈
              hapticLight(); // v1.6 改用 native helper（浏览器降级 navigator.vibrate，原生用 Haptics）
              dragReorderRef.current = { clipId, pointerId: pid };
              // P1-CORR-4: 同步更新 ref 镜像，draw 函数读取 ref 避免 indicatorX 闭包陈旧
              dragReorderXRef.current = x2;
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
        // v4.3 FE-7: 复用顶部缓存的 rect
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
      keyframeDrag.current = null;
      setKeyframeDragX(undefined);
      reportScrubbing(true);
      clearLongPress(); // 双指缩放时取消长按
      clearReorderLongPress();
      dragReorderRef.current = null;
      setDragReorder(null);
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
    const movingKey = keyframeDrag.current;
    if (movingKey?.pointer === e.pointerId) {
      const rect = canvasRectRef.current;
      if (rect && Math.abs(e.clientX - movingKey.startX) >= 4) setKeyframeDragX(e.clientX - rect.left);
      return;
    }
    // O-04 拖动排序：进入拖动态后计算最近间隙并更新插入指示线位置
    if (dragReorderRef.current) {
      // v4.3 FE-6: 复用 handlePointerDown 缓存的 rect，避免每帧 getBoundingClientRect 强制回流
      const rect = canvasRectRef.current;
      const x = rect ? e.clientX - rect.left : 0;
      if (dragReorderRef.current.pointerId !== e.pointerId) return;
      const gap = nearestReorderGap(x);
      dragReorderRef.current.targetIndex = gap.index;
      dragReorderRef.current.beforeClipId = clips[gap.index]?.id ?? 0;
      setDragReorder({ clipId: dragReorderRef.current.clipId, indicatorX: gap.x });
      dragReorderXRef.current = gap.x;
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
      onZoom?.(newPx, zoomAnchorScrollSec(d.startScroll, centerX, d.startPx, newPx));
    } else {
      // 单指：水平拖动滚动
      const deltaX = e.clientX - d.startX;
      if (Math.abs(deltaX) > 10) reportScrubbing(true);
      // 弱网先识别拖动，再更新中线，避免轻微移动或吸附先触发预览切源。
      else if (lowBandwidth && !scrubbingRef.current) return;
      let newScrollSec = dragScrollSec(d.startScroll, deltaX, pxPerSecond);
      // O-06 磁吸对齐：snapEnabled 时将中线吸附到剪辑点边界（8px 阈值）
      if (snapEnabled) {
        const newCenterSec = newScrollSec + centerX / pxPerSecond;
        // 视口过滤：仅保留视口附近 [scrollSec-1, scrollSec+W/pxPerSecond+1] 的目标(issue7)
        // 避免对大量剪辑点的全量扫描；1 秒缓冲覆盖 snap 阈值(8px≈0.2s)
        const viewStart = scrollSec - 1;
        const viewEnd = scrollSec + W / pxPerSecond + 1;
        const visibleTargets = snapTargets.filter(t => t >= viewStart && t <= viewEnd);
        const threshold = 8 / pxPerSecond;
        const snapResult = snapSec(newCenterSec, visibleTargets, threshold);
        if (snapResult.snapped) {
          const snapped = snapResult.value;
          // snap 命中：记录辅助线位置(issue5) + 触觉反馈(issue6)
          // P1-CORR-1: 使用 ref 追踪避免闭包陈旧（useState 在 pointermove 闭包中是旧值，导致 haptic 误触发）
          if (snapped !== lastSnapRef.current) {
            hapticLight(); // v1.6 改用 native helper（浏览器降级 navigator.vibrate，原生用 Haptics）
          }
          lastSnapRef.current = snapped;
          setSnapLineSec(snapped);
          newScrollSec = snapped - centerX / pxPerSecond;
        } else {
          // 未命中时清空辅助线，避免残留
          if (lastSnapRef.current !== null) lastSnapRef.current = null;
          if (snapLineSec !== null) setSnapLineSec(null);
        }
      }
      onScroll?.(newScrollSec);
    }
  };

  // 抬起时统一清理指针追踪 + drag 状态（P2-F4：提取 dragReorder 早退分支的重复清理）
  const finishPointerUp = (pid: number) => {
    pointers.current.delete(pid);
    if (pointers.current.size === 0) {
      drag.current = null;
      setHasPointer(false);
    }
  };

  const handlePointerUp = (e: React.PointerEvent) => {
    if (!pointers.current.has(e.pointerId)) return;
    reportScrubbing(false, e.type !== "pointerup");
    clearLongPress(); // 抬起时取消标记点长按
    clearReorderLongPress(); // 抬起时取消 O-04 长按（如尚未触发）
    // v4.3 FE-7 对抗性复审：清除缓存的 rect，防止跨手势/布局位移后使用 stale 值
    canvasRectRef.current = null;
    const movingKey = keyframeDrag.current;
    if (movingKey?.pointer === e.pointerId) {
      keyframeDrag.current = null;
      setKeyframeDragX(undefined);
      const delta = e.clientX - movingKey.startX;
      const time = Math.max(0, Math.min(movingKey.duration, movingKey.time + delta / pxPerSecond));
      if (Math.abs(delta) >= 4 && time !== movingKey.time) onMoveKeyframe?.(movingKey.id, time);
      finishPointerUp(e.pointerId);
      return;
    }
    // O-04 拖动排序释放：计算目标索引并调用 onReorder
    if (dragReorderRef.current) {
      if (dragReorderRef.current.pointerId !== e.pointerId) {
        finishPointerUp(e.pointerId);
        return;
      }
      const { clipId, targetIndex, beforeClipId } = dragReorderRef.current;
      dragReorderRef.current = null;
      setDragReorder(null);
      const fromIdx = clips.findIndex(c => c.id === clipId);
      if (fromIdx >= 0 && targetIndex !== undefined && (clips[targetIndex]?.id ?? 0) === beforeClipId) {
        const group = clips[fromIdx].group_id;
        let first = fromIdx;
        let last = fromIdx;
        while (group && clips[first - 1]?.group_id === group) first--;
        while (group && clips[last + 1]?.group_id === group) last++;
        if (targetIndex < first || targetIndex > last + 1) onReorder?.(clipId, targetIndex);
      }
      finishPointerUp(e.pointerId);
      return;
    }
    // O-06 磁吸辅助线在抬起时清空，避免残留(issue5)
    if (snapLineSec !== null) setSnapLineSec(null);
    lastSnapRef.current = null; // v1.7 切片58: 审核 P2-2 修复，清空 snap 追踪以便下次手势重新触发触觉
    finishPointerUp(e.pointerId);
    if (pointers.current.size === 1) {
      const [only] = [...pointers.current.values()];
      // 用 scrollSecRef.current 而非闭包 scrollSec，避免双指拖动期间 setScrollSec 后闭包持有旧值导致切单指瞬间画面跳变 (M-5)
      drag.current = { startScroll: scrollSecRef.current, startX: only.x, startPx: pxPerSecond, pinchDist0: 0 };
    }
  };

  const handlePointerCancel = (e: React.PointerEvent) => {
    if (!pointers.current.has(e.pointerId)) return;
    keyframeDrag.current = null;
    setKeyframeDragX(undefined);
    // 取消和丢失捕获只结束手势，不提交重排。
    dragReorderRef.current = null;
    setDragReorder(null);
    handlePointerUp(e);
  };

  return (
    <div style={{ position: "relative" }}>
      {keyframeDragX !== undefined && <span aria-hidden="true" style={{position:"absolute", left:keyframeDragX, bottom:H/2-4, width:8,height:8,background:"var(--color-accent-blue)", transform:"rotate(45deg)",pointerEvents:"none",zIndex:5}} />}
      <div style={{ display: "flex", gap: 4, marginBottom: 4, fontSize: 12, alignItems: "center", flexWrap: "wrap" }}>
        {/* 全局控制：撤销/重做（所有 Tab 可用） — 缩减到 2/3 尺寸 */}
        {onUndo && <button aria-label="撤销" onClick={onUndo} disabled={!canUndo} style={{ opacity: canUndo ? 1 : 0.4, padding: "4px 6px", minHeight: "var(--toolbar-min-h)", fontSize: 12 }} title="撤销">↶</button>}
        {onRedo && <button aria-label="重做" onClick={onRedo} disabled={!canRedo} style={{ opacity: canRedo ? 1 : 0.4, padding: "4px 6px", minHeight: "var(--toolbar-min-h)", fontSize: 12 }} title="重做">↷</button>}
        <button aria-label="向左步进" onClick={() => stepScroll(-1)} style={{ padding: "4px 6px", minHeight: "var(--toolbar-min-h)", fontSize: 12 }}>◀ {stepGear}帧</button>
        <button aria-label="向右步进" onClick={() => stepScroll(1)} style={{ padding: "4px 6px", minHeight: "var(--toolbar-min-h)", fontSize: 12 }}>{stepGear}帧 ▶</button>
        <button aria-label="切换时间线步进" onClick={() => setStepGear(STEP_GEARS[(STEP_GEARS.indexOf(stepGear) + 1) % STEP_GEARS.length])} style={{ padding: "4px 6px", minHeight: "var(--toolbar-min-h)", fontSize: 12 }}>步进 {stepGear}帧</button>
        {onAddMarker && <button aria-label="添加标记点" title="标记点：在中线位置添加一个标记点，用于快速定位重要时间点" onClick={() => onAddMarker(centerSec)} style={{ padding: "4px 6px", minHeight: "var(--toolbar-min-h)", fontSize: 12 }}>+ 标记</button>}
        {onDeleteMarker && nearestMarker && (
          <button aria-label="删除最近标记点" title="删除中线上最近的标记点" onClick={() => onDeleteMarker(nearestMarker.id)} style={{ padding: "4px 6px", minHeight: "var(--toolbar-min-h)", fontSize: 12, color: "#ff3b30" }}>× 标记</button>
        )}
        {/* 全局控制：输出比例下拉（所有 Tab 可用） — 缩减高度但保留 fontSize:16 防 iOS Safari 聚焦自动缩放 */}
        {aspect && onAspectChange && (
          <select value={aspect} onChange={(e) => onAspectChange(e.target.value)} aria-label="输出比例" style={{ fontSize: 16, padding: "2px 4px", minHeight: "var(--toolbar-min-h)" }} title="输出比例">
            <option value="16:9">16:9</option>
            <option value="9:16">9:16</option>
            <option value="4:3">4:3</option>
            <option value="3:4">3:4</option>
            <option value="1:1">1:1</option>
            <option value="21:9">21:9</option>
            <option value="9:21">9:21</option>
          </select>
        )}
        <span style={{ marginLeft: "auto", color: "var(--color-viz-move)" }}>中线: {rulerLabelSec(centerSec)}</span>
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
          onPointerCancel={handlePointerCancel}
          onLostPointerCapture={handlePointerCancel}
          onDoubleClick={() => onZoom?.(60, zoomAnchorScrollSec(scrollSec, centerX, pxPerSecond, 60))}
          style={{ width: W, height: H, background: "var(--color-viz-timeline-bg)", borderRadius: 4, touchAction: "none" }} />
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
      {/* 接受/拒绝按钮：仅当有计划条目时显示 — 缩减到 2/3 尺寸与控制行一致 */}
      {planItems && planItems.length > 0 && (onApplyPlanItem || onRejectPlanItem) && (
        <div style={{ display: "flex", gap: 6, marginTop: 4, fontSize: 12 }}>
          {onApplyPlanItem && <button disabled={applyingPlan} onClick={() => onApplyPlanItem(0)} style={{ opacity: applyingPlan ? 0.5 : 1, padding: "4px 6px", minHeight: "var(--toolbar-min-h)", fontSize: 12 }}>接受 AI 计划</button>}
          {onRejectPlanItem && <button disabled={applyingPlan} onClick={() => onRejectPlanItem(0)} style={{ opacity: applyingPlan ? 0.5 : 1, padding: "4px 6px", minHeight: "var(--toolbar-min-h)", fontSize: 12 }}>拒绝</button>}
        </div>
      )}
    </div>
  );
});
