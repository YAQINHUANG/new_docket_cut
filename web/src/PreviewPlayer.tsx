import { useState, useRef, useEffect, useLayoutEffect, useCallback, useMemo, memo, type SyntheticEvent } from "react";
import type { Clip, Source, Keyframe } from "./api";
import { loadReversePreview, proxyMediaURL } from "./api";
import type { Transform } from "./transform";
import { previewGeometry, applyPan, applyScale, applyRotation, colorFilter } from "./transform";
import { clipAtSec, totalSec, clipStartsSec, rulerLabelSec, fpsOfClip, stepFrameSec, sourceFrameAt, clipDurSec } from "./timelineMath";
import { interpolateSorted } from "./keyframeMath";
import { displayDims } from "./mediaFmt";
import { hapticLight } from "./native";
import { useAutomaticQualityHold, useLowBandwidth } from "./useLowBandwidth";

const GEAR_STEPS = [1, 5, 10, 30, 60];
// 调速循环档位 + seek 节流阈值（秒）：低于阈值不触发 seek，避免微小抖动重复定位
const SPEED_OPTIONS = [0.5, 1, 2, 4];
const SEEK_THRESHOLD_SEC = 0.04;
// Native currentTime is quantized to microseconds even for a fractional timeline target.
const MEDIA_TIME_EPSILON = 1e-6;

function previewProxyCredentials(url: string) {
  const media = new URL(url, window.location.href);
  // The Worker's no-store fetch preserves native Range in CORS mode. Scope this
  // to same-origin proxies so they keep session credentials and remote URLs keep their mode.
  return media.origin === window.location.origin && /^https?:$/.test(media.protocol) &&
    media.pathname.startsWith("/files/proxy/") ? "use-credentials" : undefined;
}

type RetainedProxy = { key: string; projectId: number; sourceId: number; path: string; url: string };

export const PreviewPlayer = memo(function PreviewPlayer({
  projectId,
  clips,
  sources,
  currentSec,
  fps,
  aspect,
  onSeekSec,
  transform,
  fitMode = "contain",
  playing,
  onPlayingChange,
  onTransformChange,
  speed = 1,
  onSpeedChange,
  brightness = 0,
  contrast = 1,
  saturation = 1,
  temperature = 0,
  tint = 0,
  keyframes = [],
  showProgress = false,
  onProgressDraggingChange,
  transformMode = 'off' as const,
  onToggleTransformMode,
  onPreviewReady,
  initialProjectLoading,
  lowBandwidth,
  deferMediaRequests = false,
  scrubbing = false,
  scrubCancelled = false,
  seekFeedbackEnabled = true,
}: {
  projectId?: number;
  clips: Clip[];
  sources: Source[];
  currentSec: number;
  fps: number;
  aspect: string;
  onSeekSec: (sec: number) => void;
  transform: Transform;
  fitMode?: string;
  playing: boolean;
  onPlayingChange: (p: boolean) => void;
  onTransformChange?: (t: Transform) => void;
  speed?: number;
  onSpeedChange?: (s: number) => void;
  brightness?: number;
  contrast?: number;
  saturation?: number;
  temperature?: number;
  tint?: number;
  keyframes?: Keyframe[];
  showProgress?: boolean;
  onProgressDraggingChange?: (active: boolean) => void;
  transformMode?: 'off' | 'scale' | 'rotate';
  onToggleTransformMode?: (mode: 'off' | 'scale' | 'rotate') => void;
  onPreviewReady?: () => void;
  initialProjectLoading?: boolean;
  lowBandwidth?: boolean;
  deferMediaRequests?: boolean;
  scrubbing?: boolean;
  scrubCancelled?: boolean;
  seekFeedbackEnabled?: boolean;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const parkedVideoRef = useRef<HTMLVideoElement>(null);
  const issuedProxyRef = useRef<string>(null);
  const bgVideoRef = useRef<HTMLVideoElement>(null); // 模糊背景层视频
  const containerRef = useRef<HTMLDivElement>(null);
  const [gear, setGear] = useState(1);
  // 控制栏可隐藏，避免遮挡视频画面
  const [controlsVisible, setControlsVisible] = useState(true);
  const [progressDragStartedWeak, setProgressDragStartedWeak] = useState<boolean | null>(null);
  const [transformGestureActive, setTransformGestureActive] = useState(false);
  useAutomaticQualityHold(transformGestureActive);
  const dragging = progressDragStartedWeak !== null;
  const progressCancelled = useRef(false);
  const detectedLowBandwidth = useLowBandwidth(lowBandwidth === undefined, playing || scrubbing || dragging);
  const useLowProxy = lowBandwidth ?? detectedLowBandwidth;
  // Keep the weak-start gate until the owning pointer ends, even if the link report improves.
  const deferSeek = (deferMediaRequests || progressDragStartedWeak === true || (useLowProxy && dragging)) && !playing;
  const deferSeekRef = useRef(deferSeek);
  const seekGenerationRef = useRef(0);
  if (deferSeekRef.current !== deferSeek) seekGenerationRef.current++;
  deferSeekRef.current = deferSeek;
  // 时间线读数继续变化，媒体源、档位和定位目标保留最后一次显示值。
  const displayedTargetRef = useRef({ sec: currentSec, lowProxy: useLowProxy, fitMode });
  if (!deferSeek) displayedTargetRef.current = { sec: currentSec, lowProxy: useLowProxy, fitMode };
  const mediaSec = displayedTargetRef.current.sec;
  const mediaFitMode = displayedTargetRef.current.fitMode;
  const secRef = useRef(currentSec);
  const onSeekSecRef = useRef(onSeekSec);
  const onPlayingChangeRef = useRef(onPlayingChange);
  // rAF seek 节流：合并快速连续 srcSec 变化（拖动时间线），仅最后一次值写入 video.currentTime。
  // pendingSeekRafRef == null 表示无待执行 rAF；pendingSeekValueRef 总是保存最新目标值。
  const pendingSeekRafRef = useRef<number | null>(null);
  const pendingSeekValueRef = useRef(0);
  const seekThresholdRef = useRef(0);
  seekThresholdRef.current = scrubbing ? SEEK_THRESHOLD_SEC : MEDIA_TIME_EPSILON;
  // seekResume 闭包防陈旧：readyState<1 时 addEventListener("loadedmetadata") 注册的回调
  // 可能在 srcSec/playing 已变化后才触发，用 ref 同步最新值，回调读 ref.current (M-1)
  secRef.current = currentSec;
  onSeekSecRef.current = onSeekSec;
  onPlayingChangeRef.current = onPlayingChange;

  const [containerW, setContainerW] = useState(0);
  const [containerH, setContainerH] = useState(0);
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    // 特性检测：旧 WebView 不支持 ResizeObserver 会崩 (L-1 兼容性，与 Timeline 一致)
    if (typeof ResizeObserver === "undefined") return;
    const update = () => {
      setContainerW(el.offsetWidth);
      setContainerH(el.offsetHeight);
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  const clip = useMemo(() => clipAtSec(clips, sources, mediaSec), [clips, sources, mediaSec]);
  const source = useMemo(() => clip ? sources.find((s) => s.id === clip.source_id) ?? null : null, [clip, sources]);
  // 代理档位在弱网滚动时随显示目标冻结，避免滚动中换源。
  const use480 = displayedTargetRef.current.lowProxy && !!source?.proxy480;
  const forwardUrl = use480 && source
    ? proxyMediaURL(source.id, "480")
    : source ? proxyMediaURL(source.id) : "";
  const total = useMemo(() => totalSec(clips, sources), [clips, sources]);
  // 与后端 effectiveFPS 一致：fps 无效时回退 30（后端 default_fps 默认 30）。
  // 若后端配置了非 30 的 default_fps，需从项目配置获取后传入此组件。
  const effectiveFps = fps > 0 ? fps : 30;
  const clipFps = clip ? fpsOfClip(clip, sources) : effectiveFps;
  const [aspectW, aspectH] = aspect.split(":").map(Number);
  const safeAspectW = Number.isFinite(aspectW) && aspectW > 0 ? aspectW : 16;
  const safeAspectH = Number.isFinite(aspectH) && aspectH > 0 ? aspectH : 9;
  const visualContainerW = containerW > 0 ? containerW : 390;
  const visualContainerH = containerH > 0 ? containerH : visualContainerW * safeAspectH / safeAspectW;
  const display = displayDims(source?.width, source?.height, source?.rotation);
  const srcW = display.width > 0 ? display.width : visualContainerW;
  const srcH = display.height > 0 ? display.height : visualContainerH;

  // 把中线秒映射到当前片段在源视频内的秒位置。
  // 调速片段时间线时长 = 源时长/speed，故时间线偏移需乘 speed 才能得到源内偏移。
  const starts = useMemo(() => clipStartsSec(clips, sources), [clips, sources]);
  // v4.2 2.3: clipIdx O(N) findIndex 提升到 useMemo，播放时每帧不再重复线性扫描
  const clipIdx = useMemo(() => clip ? clips.findIndex((c) => c.id === clip.id) : -1, [clip, clips]);
  const clipStartSec = clipIdx >= 0 ? starts[clipIdx] : 0;
  const offsetInClip = Math.max(0, mediaSec - clipStartSec);
  const srcFrame = clip ? sourceFrameAt(clip, offsetInClip, clipFps) : 0;
  const isFreeze = !!clip?.freeze_duration_sec;
  const reverseKey = clip?.reverse && !isFreeze && projectId && source?.status === "ready"
    ? [projectId, clip.id, clip.in_frame, clip.out_frame, clipFps, source.proxy_path, source.quick_hash].join("/")
    : "";
  const reverseClipId = reverseKey ? clip?.id : undefined;
  const [reverseMedia, setReverseMedia] = useState<{ key: string; url?: string; failure?: string }>();
  const reverseCache = useRef<{ key: string; url: string; reusable: boolean } | null>(null);

  // A completed rendition belongs to one trim of one source in this mounted editor.
  // Pause keeps that rendition; a clip/source change or leaving the editor releases it.
  useEffect(() => () => {
    const cached = reverseCache.current;
    if (cached?.key === reverseKey) {
      URL.revokeObjectURL(cached.url);
      reverseCache.current = null;
      setReverseMedia((previous) => previous?.url === cached.url ? undefined : previous);
    }
  }, [reverseKey]);

  useEffect(() => {
    if (!playing || !reverseKey || !projectId || reverseClipId === undefined || reverseCache.current?.key === reverseKey) return;
    const controller = new AbortController();
    loadReversePreview(projectId, reverseClipId, controller.signal).then((blob) => {
      if (controller.signal.aborted) return;
      const url = URL.createObjectURL(blob);
      reverseCache.current = { key: reverseKey, url, reusable: blob.size <= 24 * 1024 * 1024 };
      setReverseMedia({ key: reverseKey, url });
    }).catch((error: unknown) => {
      if (controller.signal.aborted) return;
      setReverseMedia({ key: reverseKey, failure: error instanceof Error ? error.message : "无法生成倒放预览" });
      onPlayingChangeRef.current(false);
    });
    return () => controller.abort();
  }, [playing, projectId, reverseClipId, reverseKey]);

  useEffect(() => {
    const cached = reverseCache.current;
    if (!playing && cached && !cached.reusable) {
      URL.revokeObjectURL(cached.url);
      reverseCache.current = null;
      setReverseMedia((previous) => previous?.url === cached.url ? undefined : previous);
    }
  }, [playing]);

  const reverseUrl = reverseKey && reverseMedia?.key === reverseKey ? reverseMedia.url : undefined;
  const proxyUrl = reverseUrl || forwardUrl;
  const weakProxy = projectId && use480 && source?.status === "ready" && source.proxy480 && !reverseUrl
    ? { key: JSON.stringify([projectId, source.id, source.proxy480]), projectId, sourceId: source.id, path: source.proxy480, url: forwardUrl }
    : null;
  const [proxyPool, setProxyPool] = useState<{ current: RetainedProxy | null; parked: RetainedProxy | null; hideUntilSeek: boolean }>(
    { current: weakProxy, parked: null, hideUntilSeek: false },
  );
  const weakKey = weakProxy?.key;
  if (proxyPool.current?.key !== weakKey) {
    const previous = proxyPool.current;
    setProxyPool({
      current: weakProxy,
      parked: weakProxy && previous?.projectId === weakProxy.projectId && issuedProxyRef.current === previous.key ? previous : null,
      hideUntilSeek: Boolean(weakKey && weakKey === proxyPool.parked?.key),
    });
  }
  const parked = proxyPool.parked && sources.some(item => item.id === proxyPool.parked?.sourceId && item.status === "ready" &&
    item.proxy480 === proxyPool.parked.path) ? proxyPool.parked : null;
  const activeVideoKey = weakKey ?? "active";
  useLayoutEffect(() => {
    parkedVideoRef.current?.pause();
  }, [activeVideoKey, parked?.key]);

  const waitingForReverse = playing && !!reverseKey && !reverseUrl;
  const mediaPlaying = playing && !waitingForReverse && !isFreeze;
  const clipSpeed = isFreeze ? 1 : clip?.speed || 1;
  const playbackSpeed = isFreeze ? 1 : speed;
  const srcSec = reverseUrl && clip
    ? playing ? offsetInClip * clipSpeed : (clip.out_frame - 1 - srcFrame) / clipFps
    : clip?.reverse || isFreeze
      ? srcFrame / clipFps
      : clip ? clip.in_frame / clipFps + offsetInClip * clipSpeed : 0;
  const mediaPlayingRef = useRef(mediaPlaying);
  mediaPlayingRef.current = mediaPlaying;
  // seekResume 闭包防陈旧：同步最新 srcSec，loadedmetadata 事件触发时读 ref.current (M-1)
  const srcSecRef = useRef(srcSec);
  srcSecRef.current = srcSec;
  const readyAtTarget = useCallback((video: HTMLVideoElement) =>
    video.readyState >= 2 && !video.seeking && Math.abs(video.currentTime - srcSecRef.current) <= MEDIA_TIME_EPSILON, []);
  const revealRetained = useCallback(() => {
    setProxyPool(pool => pool.current?.key === weakKey && pool.hideUntilSeek ? { ...pool, hideUntilSeek: false } : pool);
  }, [weakKey]);
  useLayoutEffect(() => {
    const video = videoRef.current;
    if (proxyPool.hideUntilSeek && video && readyAtTarget(video)) revealRetained();
  }, [proxyPool.hideUntilSeek, readyAtTarget, revealRetained]);
  const reportPreviewReady = (event: SyntheticEvent<HTMLVideoElement>) => {
    const video = event.currentTarget;
    if (weakKey && video.readyState >= 2) issuedProxyRef.current = weakKey;
    if (proxyPool.hideUntilSeek && readyAtTarget(video)) revealRetained();
    if (video.readyState >= 2 && !video.seeking && Math.abs(video.currentTime - srcSecRef.current) <= 1 / clipFps) {
      onPreviewReady?.();
    }
  };

  const deferredScrub = useRef<{ progress: boolean } | null>(null);
  const openingPreview = useRef({ projectId, pending: true });
  const [seekNotice, setSeekNotice] = useState<"loading" | "failed" | null>(null);
  const seekNoticeRef = useRef<typeof seekNotice>(null);
  const sourceFPS = source?.fps && source.fps > 0 ? source.fps : clipFps;
  const hasPreviewProxy = use480 || Boolean(source?.proxy_path);
  const notice = initialProjectLoading && seekFeedbackEnabled && useLowProxy && !playing && !deferSeek
    ? "project-loading"
    : seekNotice;
  useLayoutEffect(() => {
    if (openingPreview.current.projectId !== projectId) {
      openingPreview.current = { projectId, pending: true };
      deferredScrub.current = null;
    }
    const opening = openingPreview.current;
    const show = (notice: typeof seekNotice) => {
      if (seekNoticeRef.current === notice) return;
      seekNoticeRef.current = notice;
      setSeekNotice(notice);
    };
    show(null);
    if (deferSeek) {
      opening.pending = false;
      deferredScrub.current = { progress: dragging || !!deferredScrub.current?.progress };
      return;
    }
    const released = deferredScrub.current;
    deferredScrub.current = null;
    const cancelled = released && (released.progress ? progressCancelled.current : scrubCancelled);
    if (cancelled || !seekFeedbackEnabled || playing) {
      opening.pending = false;
      return;
    }
    if (initialProjectLoading) return;
    const isOpening = opening.pending && initialProjectLoading === false;
    if (!released && !isOpening) return;
    const element = videoRef.current;
    if (!useLowProxy || source?.status !== "ready" || !element || !Number.isFinite(srcSec) || (isOpening && !hasPreviewProxy)) {
      opening.pending = false;
      return;
    }

    const video = element;
    const url = video.src;
    const ownsMedia = () => videoRef.current === video && video.src === url;
    const sameMedia = () => ownsMedia() && video.currentSrc === url;
    if (sameMedia() && readyAtTarget(video) && video.style.visibility !== "hidden") {
      opening.pending = false;
      return;
    }
    if (sameMedia()) {
      for (let i = 0; i < video.buffered.length; i++) {
        if (video.buffered.start(i) <= srcSec && srcSec < video.buffered.end(i)) {
          opening.pending = false;
          return;
        }
      }
    }
    if (video.error && (sameMedia() || !video.currentSrc)) {
      opening.pending = false;
      show("failed");
      return;
    }
    // 冷打开和冷定位复用当前目标的送显观察，旧媒体及过期目标不能结束提示。
    let active = true;
    let frameId: number | undefined;
    let paintId: number | undefined;
    const hasFrameCallback = typeof video.requestVideoFrameCallback === "function";
    const visibleMedia = () => active && sameMedia() && video.style.visibility !== "hidden";
    const cleanup = () => {
      active = false;
      if (frameId !== undefined) video.cancelVideoFrameCallback(frameId);
      if (paintId !== undefined) cancelAnimationFrame(paintId);
      video.removeEventListener("error", failed);
      video.removeEventListener("abort", cancelledLoad);
      video.removeEventListener("seeked", legacyReady);
      video.removeEventListener("loadeddata", legacyReady);
    };
    function finish(notice: "failed" | null) {
      if (!active || !ownsMedia() || (video.currentSrc && !sameMedia())) return;
      cleanup();
      opening.pending = false;
      show(notice);
    }
    function failed() { finish("failed"); }
    function cancelledLoad() { finish(null); }
    function legacyReady() {
      if (!active || !sameMedia() || !readyAtTarget(video) || paintId !== undefined) return;
      // Older WebViews lack a presentation callback. Give the settled frame
      // a paint before removing the feedback.
      paintId = requestAnimationFrame(() => {
        paintId = requestAnimationFrame(() => {
          paintId = undefined;
          if (visibleMedia() && readyAtTarget(video)) finish(null);
        });
      });
    }
    function frame(_now: number, info: VideoFrameCallbackMetadata) {
      frameId = undefined;
      if (!active) return;
      const end = Number.isFinite(video.duration) ? video.duration : Infinity;
      const target = Math.min(Math.floor(srcSec * sourceFPS + 1e-6), Math.ceil(end * sourceFPS - 1e-6) - 1);
      if (!sameMedia() || Math.round(info.mediaTime * sourceFPS) !== target) {
        frameId = video.requestVideoFrameCallback(frame);
        return;
      }
      const confirmPaint = (now: number) => {
        paintId = undefined;
        if (!active) return;
        // A scrub already matched the exact presented PTS. The native clock
        // can round the settled seek position differently from the requested seconds.
        const settled = released ? !video.seeking && video.readyState >= 2 : readyAtTarget(video);
        if (now >= info.expectedDisplayTime && settled && visibleMedia()) finish(null);
        else paintId = requestAnimationFrame(confirmPaint);
      };
      paintId = requestAnimationFrame(confirmPaint);
    }
    show("loading");
    video.addEventListener("error", failed);
    video.addEventListener("abort", cancelledLoad);
    if (hasFrameCallback) {
      frameId = video.requestVideoFrameCallback(frame);
    } else {
      video.addEventListener("seeked", legacyReady);
      video.addEventListener("loadeddata", legacyReady);
      legacyReady();
    }
    return cleanup;
  }, [projectId, initialProjectLoading, hasPreviewProxy, deferSeek, dragging, playing, proxyUrl, activeVideoKey,
    clip?.id, srcSec, sourceFPS, source?.status, scrubCancelled, seekFeedbackEnabled, useLowProxy, readyAtTarget]);

  // 关键帧插值：根据当前片段内时间用 interpolateKeyframes 计算属性值，有结果则覆盖静态值
  const tInClip = clip ? mediaSec - clipStartSec : 0;
  // v4.2 P1-FE-1: 预排序 keyframeMap，避免每帧 7 次 filter+sort+分配
  const keyframeMap = useMemo(() => {
    const map = new Map<string, Keyframe[]>();
    for (const k of keyframes) {
      const arr = map.get(k.property);
      if (arr) arr.push(k);
      else map.set(k.property, [k]);
    }
    for (const arr of map.values()) arr.sort((a, b) => a.time_sec - b.time_sec);
    return map;
  }, [keyframes]);
  const interpTx = useMemo(() => { const s = keyframeMap.get("tx"); return s ? interpolateSorted(s, tInClip) : null; }, [keyframeMap, tInClip]);
  const interpTy = useMemo(() => { const s = keyframeMap.get("ty"); return s ? interpolateSorted(s, tInClip) : null; }, [keyframeMap, tInClip]);
  const interpScale = useMemo(() => { const s = keyframeMap.get("scale"); return s ? interpolateSorted(s, tInClip) : null; }, [keyframeMap, tInClip]);
  const interpRotation = useMemo(() => { const s = keyframeMap.get("rotation"); return s ? interpolateSorted(s, tInClip) : null; }, [keyframeMap, tInClip]);
  const interpBrightness = useMemo(() => { const s = keyframeMap.get("brightness"); return s ? interpolateSorted(s, tInClip) : null; }, [keyframeMap, tInClip]);
  const interpContrast = useMemo(() => { const s = keyframeMap.get("contrast"); return s ? interpolateSorted(s, tInClip) : null; }, [keyframeMap, tInClip]);
  const interpSaturation = useMemo(() => { const s = keyframeMap.get("saturation"); return s ? interpolateSorted(s, tInClip) : null; }, [keyframeMap, tInClip]);
  // 有效变换：有插值结果则覆盖静态值，无则保持原值
  // v4.2 2.2: effTransform + previewGeometry 提升到 useMemo，播放 60fps rAF 时避免每帧对象分配+重算
  const fg = useMemo(() => {
    const effTransform: Transform = {
      ...transform,
      tx: interpTx ?? transform.tx,
      ty: interpTy ?? transform.ty,
      scale: interpScale ?? transform.scale,
      rotation: interpRotation ?? transform.rotation,
    };
    return previewGeometry(effTransform, srcW, srcH, visualContainerW, visualContainerH, mediaFitMode);
  }, [transform, interpTx, interpTy, interpScale, interpRotation, srcW, srcH, visualContainerW, visualContainerH, mediaFitMode]);
  const effBrightness = interpBrightness ?? brightness;
  const effContrast = interpContrast ?? contrast;
  const effSaturation = interpSaturation ?? saturation;

  useEffect(() => {
    seekGenerationRef.current++;
    if (pendingSeekRafRef.current != null) {
      cancelAnimationFrame(pendingSeekRafRef.current);
      pendingSeekRafRef.current = null;
    }
  }, [proxyUrl, activeVideoKey]);

  // 拖动定位时（未播放）把代理视频 seek 到中线所在帧，让预览实时显示当前画面。
  // rAF 节流：快速连续 srcSec 变化（如拖动时间线）合并为单次 rAF 回调，仅最后一次值生效，
  // 避免每次 srcSec 变化都立即触发视频 seek（开销大、可能造成卡顿）。
  useEffect(() => {
    const v = videoRef.current;
    const bg = bgVideoRef.current;
    if (!v || !clip || mediaPlaying || deferSeek) {
      // 暂停→播放切换时取消待执行 rAF，避免回调把视频 seek 回旧位置导致画面回跳(M1)
      if (pendingSeekRafRef.current != null) {
        cancelAnimationFrame(pendingSeekRafRef.current);
        pendingSeekRafRef.current = null;
      }
      return;
    }
    const t = srcSec;
    if (!Number.isFinite(t)) return;
    // 总是更新最新目标值；若已有 rAF pending 则跳过调度（节流核心）
    pendingSeekValueRef.current = t;
    if (pendingSeekRafRef.current != null) return;
    const generation = seekGenerationRef.current;
    pendingSeekRafRef.current = requestAnimationFrame(() => {
      pendingSeekRafRef.current = null;
      if (deferSeekRef.current || mediaPlayingRef.current || generation !== seekGenerationRef.current) return;
      const latest = pendingSeekValueRef.current;
      if (Math.abs(v.currentTime - latest) > seekThresholdRef.current) {
        try { v.currentTime = latest; } catch { /* jsdom/no-op */ }
      }
      // 模糊背景层同步 seek
      if (bg && Math.abs(bg.currentTime - latest) > seekThresholdRef.current) {
        try { bg.currentTime = latest; } catch { /* no-op */ }
      }
    });
  }, [srcSec, clip?.id, mediaPlaying, deferSeek, scrubbing]); // eslint-disable-line react-hooks/exhaustive-deps

  // 组件卸载时取消待执行的 rAF，防止泄漏
  useEffect(() => {
    return () => {
      seekGenerationRef.current++;
      if (pendingSeekRafRef.current != null) {
        cancelAnimationFrame(pendingSeekRafRef.current);
        pendingSeekRafRef.current = null;
      }
    };
  }, []);

  // 跨片段/换源时：把视频 seek 到该片段在源内的帧并续播。
  // 修复排序后播放到换源片段画面冻住（bug2）：换 src 后浏览器会暂停，需重新 seek + play。
  useEffect(() => {
    const v = videoRef.current;
    const bg = bgVideoRef.current;
    if (!v || !clip || deferSeek) return;
    let active = true;
    const seekResume = (video: HTMLVideoElement) => {
      if (!active || deferSeekRef.current) return;
      // 读 ref.current 而非闭包变量，避免事件触发延迟期间 srcSec/playing 已变化导致用旧值 seek (M-1)
      const t = srcSecRef.current;
      if (Number.isFinite(t) && Math.abs(video.currentTime - t) > MEDIA_TIME_EPSILON) {
        try { video.currentTime = t; } catch { /* no-op */ }
      }
    };
    const pending: Array<{ video: HTMLVideoElement; listener: () => void }> = [];
    for (const video of [v, bg]) {
      if (!video) continue;
      const listener = () => seekResume(video);
      if (video.readyState >= 1) {
        listener();
      } else {
        video.addEventListener("loadedmetadata", listener, { once: true });
        pending.push({ video, listener });
      }
    }
    return () => {
      active = false;
      for (const { video, listener } of pending) video.removeEventListener("loadedmetadata", listener);
    };
  }, [clip?.id, source?.id, proxyUrl, mediaFitMode, deferSeek, activeVideoKey]); // eslint-disable-line react-hooks/exhaustive-deps

  // Playhead follows the decoded media clock. A seek, stall or rejected
  // play keeps the current clip in place until a frame can be presented.
  useEffect(() => {
    if (!playing || waitingForReverse || !clip) return;
    const clipEnd = clipStartSec + clipDurSec(clip, sources);
    const mediaStart = reverseUrl ? 0 : clip.in_frame / clipFps;
    const intervalMs = Math.max(1000 / effectiveFps, 16);
    const id = window.setInterval(() => {
      if (document.hidden) return;
      let next = Math.min(clipEnd, secRef.current + intervalMs / 1000);
      if (!isFreeze) {
        const video = videoRef.current;
        if (!video || video.seeking || (!video.ended && (video.paused || video.readyState < 2))) return;
        next = video.ended ? clipEnd : Math.min(clipEnd, clipStartSec + Math.max(0, video.currentTime - mediaStart) / clipSpeed);
      }
      if (next > secRef.current) onSeekSecRef.current(next);
      if (next >= total) onPlayingChangeRef.current(false);
    }, intervalMs);
    return () => clearInterval(id);
  }, [playing, waitingForReverse, effectiveFps, total, reverseUrl, clipStartSec, clip, sources, clipSpeed, clipFps, isFreeze]);

  useEffect(() => {
    const video = videoRef.current;
    const bg = bgVideoRef.current;
    if (!video) return;
    if (!mediaPlaying) {
      video.pause();
      bg?.pause();
      return;
    }
    let active = true;
    const updatePlayback = () => {
      if (document.hidden) {
        video.pause();
        bg?.pause();
        return;
      }
      video.play().catch((error: unknown) => {
        if (active && !(error instanceof DOMException && error.name === "AbortError")) {
          onPlayingChangeRef.current(false);
        }
      });
      bg?.play().catch(() => {});
    };
    document.addEventListener("visibilitychange", updatePlayback);
    updatePlayback();
    return () => {
      active = false;
      document.removeEventListener("visibilitychange", updatePlayback);
    };
  }, [mediaPlaying, proxyUrl, mediaFitMode, activeVideoKey]);

  // 调速：视频 playbackRate 同步 speed 状态
  useEffect(() => {
    const v = videoRef.current;
    const bg = bgVideoRef.current;
    if (v) v.playbackRate = playbackSpeed;
    if (bg) bg.playbackRate = playbackSpeed;
  }, [playbackSpeed, activeVideoKey]);

  const handlePlayPause = useCallback(() => {
    onPlayingChange(!playing);
  }, [playing, onPlayingChange]);

  const handleStep = useCallback(
    (dir: number) => {
      if (speed <= 0 || !clips.length) return;
      if (playing) onPlayingChange(false);
      onSeekSec(stepFrameSec(clips, sources, secRef.current, dir * gear));
    },
    [gear, onSeekSec, speed, clips, sources, playing, onPlayingChange],
  );

  const cycleGear = useCallback(() => {
    const idx = GEAR_STEPS.indexOf(gear);
    setGear(GEAR_STEPS[(idx + 1) % GEAR_STEPS.length]);
  }, [gear]);

  const handleFullscreen = useCallback(() => {
    containerRef.current?.requestFullscreen();
  }, []);

  // ---- 进度条拖动 seek (Task 2) ----
  // 进度条仅在 showProgress=true 时渲染；通过 onSeekSec 反向同步到 currentSec
  // 一个手势只接收其起始指针，并在移动时复用起始矩形。
  const progressDrag = useRef<{ pointerId: number; rect: DOMRect } | null>(null);
  // 计算并触发 seek：按 clientX 在 bar 内的百分比 × total
  const seekToPointer = (clientX: number, rect: DOMRect) => {
    if (total <= 0 || rect.width <= 0) return;
    const pct = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
    onSeekSec(pct * total);
  };
  const handleProgressDown = (e: React.PointerEvent<HTMLDivElement>) => {
    // stopPropagation 防止冒泡到 container 触发 transform 平移手势
    e.stopPropagation();
    if (progressDrag.current) return;
    const el = e.currentTarget;
    const rect = el.getBoundingClientRect();
    progressDrag.current = { pointerId: e.pointerId, rect };
    progressCancelled.current = false;
    setProgressDragStartedWeak(useLowProxy);
    onProgressDraggingChange?.(true);
    if (playing) onPlayingChange(false);
    // setPointerCapture 在 jsdom/旧 WebView 可能不存在，特性检测后调用
    try { el.setPointerCapture?.(e.pointerId); } catch { /* no-op */ }
    seekToPointer(e.clientX, rect);
  };
  const handleProgressMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const drag = progressDrag.current;
    if (!drag || drag.pointerId !== e.pointerId) return;
    e.stopPropagation();
    seekToPointer(e.clientX, drag.rect);
  };
  const handleProgressUp = (e: React.PointerEvent<HTMLDivElement>) => {
    e.stopPropagation();
    const drag = progressDrag.current;
    if (!drag || drag.pointerId !== e.pointerId) return;
    const el = e.currentTarget;
    // 连续手势可能复用同一个指针 ID。旧的丢失捕获事件不得结束已重新捕获的手势。
    if (e.type === "lostpointercapture" && el.hasPointerCapture?.(e.pointerId)) return;
    progressDrag.current = null;
    progressCancelled.current = e.type !== "pointerup";
    setProgressDragStartedWeak(null);
    onProgressDraggingChange?.(false);
    if (e.type !== "lostpointercapture") {
      try { el.releasePointerCapture?.(e.pointerId); } catch { /* no-op */ }
    }
  };

  // ---- v2.8 切片95: 变换模式 30s 无操作自动退出 ----
  const transformModeTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  // P2-FE-2: 记录最后一次指针事件时间戳，用于区分"活跃手势"与"遗留未释放指针"
  // 活跃手势（5s 内有指针事件）禁止自动退出；超过 5s 无事件视为遗留状态，允许退出
  const lastPointerAtRef = useRef(0);
  const resetTransformModeTimer = useCallback(() => {
    if (transformModeTimer.current) {
      clearTimeout(transformModeTimer.current);
      transformModeTimer.current = null;
    }
    if (transformMode !== 'off' && onToggleTransformMode) {
      transformModeTimer.current = setTimeout(() => {
        // P2-FE-2: 手势进行中（指针仍按下且 5s 内有事件）禁止切换 transformMode，避免打断用户操作导致视觉跳变
        // 5s 阈值避免遗留未释放指针（如测试场景无 pointerUp）无限续期导致 transformMode 卡死
        const gestureActive = gestureRef.current.pointerStart.size > 0
          && (Date.now() - lastPointerAtRef.current) < 5000;
        if (gestureActive) {
          resetTransformModeTimer();
          return;
        }
        onToggleTransformMode('off');
      }, 30000);
    }
  }, [transformMode, onToggleTransformMode]);
  useEffect(() => {
    if (transformMode !== 'off') {
      resetTransformModeTimer();
    } else if (transformModeTimer.current) {
      clearTimeout(transformModeTimer.current);
      transformModeTimer.current = null;
    }
    return () => {
      if (transformModeTimer.current) {
        clearTimeout(transformModeTimer.current);
        transformModeTimer.current = null;
      }
    };
  }, [transformMode, resetTransformModeTimer]);

  // ---- 预览区触摸手势：单指平移、双指缩放、双指水平滑帧步进、双指旋转 ----
  const gestureRef = useRef<{
    startTransform: Transform; startDist: number;
    startX: number; startY: number;
    startAngle: number;
    pointerStart: Map<number, { x: number; y: number }>;
    pairStart: Array<{ x: number; y: number }>;
    blocked: boolean;
    mode: typeof transformMode;
    frameSwipeTriggered: boolean;
    // v4.2 P1-FE-3: 缓存容器尺寸，避免 onPointerMove 中每帧 getBoundingClientRect 强制回流
    containerW: number; containerH: number;
  }>({
    startTransform: transform, startDist: 0, startX: 0, startY: 0,
    startAngle: 0,
    pointerStart: new Map(),
    pairStart: [], blocked: false, mode: transformMode, frameSwipeTriggered: false,
    containerW: 0, containerH: 0,
  });

  useEffect(() => {
    const gesture = gestureRef.current;
    if (gesture.pointerStart.size && gesture.mode !== transformMode) gesture.blocked = true;
  }, [transformMode]);

  const onPointerDown = useCallback((e: React.PointerEvent) => {
    if ((e.target as Element).closest("button, input, [role=slider]")) return;
    e.currentTarget.setPointerCapture?.(e.pointerId);
    gestureRef.current.pointerStart.set(e.pointerId, { x: e.clientX, y: e.clientY });
    // P2-FE-2: 更新最后一次指针事件时间戳，用于 30s 自动退出时的活跃手势判断
    lastPointerAtRef.current = Date.now();
    if (gestureRef.current.pointerStart.size === 1) {
      if (transformMode !== 'off') setTransformGestureActive(true);
      gestureRef.current.mode = transformMode;
      gestureRef.current.startTransform = transform;
      gestureRef.current.startX = e.clientX;
      gestureRef.current.startY = e.clientY;
      // v4.2 P1-FE-3: 手势开始时缓存容器尺寸，避免 onPointerMove 中每帧 getBoundingClientRect
      const rect = e.currentTarget.getBoundingClientRect();
      gestureRef.current.containerW = rect.width;
      gestureRef.current.containerH = rect.height;
      // D15 v3.4: 手势开始时暂停 30s 计时器，防止用户在双指缩放/旋转中途被自动退出变换模式
      if (transformModeTimer.current) {
        clearTimeout(transformModeTimer.current);
        transformModeTimer.current = null;
      }
    } else if (gestureRef.current.pointerStart.size === 2) {
      const pts = [...gestureRef.current.pointerStart.values()];
      gestureRef.current.pairStart = pts;
      gestureRef.current.startDist = Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
      // v2.8 切片95: 记录起始角度（atan2 返回弧度，转角度）
      gestureRef.current.startAngle = Math.atan2(pts[1].y - pts[0].y, pts[1].x - pts[0].x) * 180 / Math.PI;
      gestureRef.current.startTransform = transform;
    } else {
      gestureRef.current.blocked = true;
    }
  }, [transform, transformMode]);

  const onPointerMove = useCallback((e: React.PointerEvent) => {
    if (!gestureRef.current.pointerStart.has(e.pointerId)) return;
    // P2-FE-2: 更新最后一次指针事件时间戳，用于 30s 自动退出时的活跃手势判断
    lastPointerAtRef.current = Date.now();
    const gesture = gestureRef.current;
    gesture.pointerStart.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (gesture.mode !== transformMode) gesture.blocked = true;
    if (gesture.blocked) return;

    if (gesture.pointerStart.size === 2) {
      const updatedAll = [...gesture.pointerStart.values()];
      if (transformMode === 'off' && !gesture.frameSwipeTriggered) {
        const [a, b] = gesture.pairStart;
        const [nowA, nowB] = updatedAll;
        const dxA = nowA.x - a.x;
        const dxB = nowB.x - b.x;
        const dx = (dxA + dxB) / 2;
        const dy = Math.max(Math.abs(nowA.y - a.y), Math.abs(nowB.y - b.y));
        // 两指都沿同一方向移动，同时限制相对位移以排除捏合和转动。
        const drift = Math.hypot(dxA - dxB, (nowA.y - a.y) - (nowB.y - b.y));
        if (Math.abs(dx) >= 40 && dy < 30 && dxA * dxB > 0 && drift <= Math.abs(dx) / 2) {
          gesture.frameSwipeTriggered = true;
          handleStep(Math.sign(dx));
          hapticLight();
          return;
        }
      }

      if (transformMode !== 'off' && onTransformChange) {
        const st = gestureRef.current.startTransform;
        let next = st;
        if (transformMode === 'scale') {
          const dist = Math.hypot(updatedAll[0].x - updatedAll[1].x, updatedAll[0].y - updatedAll[1].y);
          const ratio = gestureRef.current.startDist > 0 ? dist / gestureRef.current.startDist : 1;
          next = applyScale(st, st.scale, ratio);
        } else if (transformMode === 'rotate') {
          const currentAngle = Math.atan2(updatedAll[1].y - updatedAll[0].y, updatedAll[1].x - updatedAll[0].x) * 180 / Math.PI;
          let angleDelta = currentAngle - gestureRef.current.startAngle;
          if (angleDelta > 180) angleDelta -= 360;
          else if (angleDelta < -180) angleDelta += 360;
          if (Math.abs(angleDelta) > 1) {
            next = applyRotation(st, st.rotation, angleDelta);
          }
        }
        onTransformChange(next);
        resetTransformModeTimer();
      }
    } else if (transformMode !== 'off' && onTransformChange) {
      const st = gestureRef.current.startTransform;
      const dx = e.clientX - gestureRef.current.startX;
      const dy = e.clientY - gestureRef.current.startY;
      const cw = gestureRef.current.containerW;
      const ch = gestureRef.current.containerH;
      const dxRatio = cw > 0 ? dx / cw : dx / 200;
      const dyRatio = ch > 0 ? dy / ch : dy / 200;
      if (Math.abs(dxRatio) > 0.005 || Math.abs(dyRatio) > 0.005) {
        onTransformChange(applyPan(st, dxRatio, dyRatio));
        resetTransformModeTimer();
      }
    }
  }, [onTransformChange, transformMode, handleStep, resetTransformModeTimer]);

  const onPointerUp = useCallback((e: React.PointerEvent) => {
    if (!gestureRef.current.pointerStart.delete(e.pointerId)) return;
    if (e.type !== "pointerup") gestureRef.current.blocked = true;
    // P2-FE-2: 更新最后一次指针事件时间戳，用于 30s 自动退出时的活跃手势判断
    lastPointerAtRef.current = Date.now();
    if (gestureRef.current.pointerStart.size === 0) {
      setTransformGestureActive(false);
      // 全部手指抬起时重置帧步进触发标志
      gestureRef.current.frameSwipeTriggered = false;
      gestureRef.current.blocked = false;
      // D15 v3.4: 手势结束恢复 30s 计时器（onPointerDown 时已暂停）
      resetTransformModeTimer();
    }
    // 从双指切回单指时，用剩余手指当前位置重置 pan 起点，防止跳变
    if (gestureRef.current.pointerStart.size === 1) {
      const [rem] = [...gestureRef.current.pointerStart.values()];
      gestureRef.current.startX = rem.x;
      gestureRef.current.startY = rem.y;
      gestureRef.current.startTransform = transform;
    }
  }, [transform, resetTransformModeTimer]);

  // v2.8 切片92 预览有声：解除静音，同步 clip.volume/muted
  // L-01 spec：0.5x-2x 预览有声，>2x 预览无声（speed=2 边界值有声，speed=4 无声）
  const effectiveMuted = isFreeze || clip?.muted === true || speed > 2;
  const fadeIn = clip?.fade_in_sec || 0;
  const fadeOut = clip?.fade_out_sec || 0;
  const remaining = clip ? Math.max(0, clipDurSec(clip, sources) - offsetInClip) : 0;
  const fade = (fadeIn ? Math.min(1, offsetInClip / fadeIn) : 1) *
    (fadeOut ? Math.min(1, remaining / fadeOut) : 1);
  const effectiveVolume = effectiveMuted ? 0 : Math.max(0, Math.min(1, clip?.volume ?? 1.0)) * fade;
  // volume 需通过 ref 设置：React JSX volume prop 不映射到 HTMLMediaElement.volume property
  useEffect(() => {
    const v = videoRef.current;
    if (v) v.volume = effectiveVolume;
  }, [effectiveVolume, activeVideoKey]);

  return (
    <div
      ref={containerRef}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerUp}
      onPointerCancel={onPointerUp}
      onLostPointerCapture={onPointerUp}
      style={{
        position: "relative",
        overflow: "hidden",
        background: "var(--color-bg)",
        borderRadius: 8,
        touchAction: "none",
        width: "100%",
        height: "100%",
        border: transformMode !== 'off' ? `2px solid ${transformMode === 'scale' ? '#4a90d9' : '#e67e22'}` : "none",
        boxSizing: "border-box",
      }}
    >
      {transformMode !== 'off' && (
        <div style={{ position: "absolute", top: 4, left: 4, background: transformMode === 'scale' ? "#4a90d9" : "#e67e22", color: "var(--color-accent-text)", fontSize: 11, padding: "2px 6px", borderRadius: 3, pointerEvents: "none", zIndex: 5 }}>
          {transformMode === 'scale' ? "🔍 缩放模式" : "🔄 旋转模式"}
        </div>
      )}
      {/* 模糊背景层：fitMode==="blur" 时铺满容器，提供模糊背景填充(L-09) */}
      {source && mediaFitMode === "blur" && (
        <video
          ref={bgVideoRef}
          crossOrigin={previewProxyCredentials(proxyUrl)}
          src={proxyUrl}
          playsInline
          muted
          preload="auto"
          style={{
            position: "absolute",
            width: "100%",
            height: "100%",
            objectFit: "cover",
            filter: "blur(20px)",
            transform: "scale(1.1)",
            zIndex: 0,
            pointerEvents: "none",
          }}
        />
      )}
      {source && [parked, { key: activeVideoKey, url: proxyUrl }].filter(entry => entry !== null).map(entry => {
        const active = entry.key === activeVideoKey;
        return (
          <video
            key={entry.key}
            ref={active ? videoRef : parkedVideoRef}
            data-testid={active ? "preview-media" : undefined}
            onLoadedData={active ? reportPreviewReady : undefined}
            onSeeked={active ? reportPreviewReady : undefined}
            crossOrigin={previewProxyCredentials(entry.url)}
            src={entry.url}
            playsInline
            muted={!active || effectiveMuted}
            preload={active ? "auto" : "none"}
            style={active ? {
              visibility: proxyPool.hideUntilSeek ? "hidden" : undefined,
              position: "absolute",
              top: `${fg.top}px`,
              left: `${fg.left}px`,
              width: `${fg.width}px`,
              height: `${fg.height}px`,
              objectFit: "fill",
              transformOrigin: "center center",
              transform: fg.transform,
              filter: colorFilter(effBrightness, effContrast, effSaturation, temperature, tint),
              zIndex: 1,
            } : { display: "none" }}
          />
        );
      })}

      {notice && <div
        data-testid={notice === "loading" ? "preview-seek-loading" : notice === "project-loading" ? "preview-project-loading" : undefined}
        role={notice === "failed" ? "alert" : "status"}
        style={{ position: "absolute", left: 8, top: 34,
          zIndex: 4, padding: "6px 10px", borderRadius: 4, color: "white", background: "rgba(0,0,0,0.75)", pointerEvents: "none" }}
      >{notice === "loading" ? "正在加载预览…" : notice === "project-loading" ? "正在加载项目…" : "无法加载预览"}</div>}
      {waitingForReverse && <div role="status" style={{ position: "absolute", top: 4, left: 8, zIndex: 4 }}>正在生成倒放预览…</div>}
      {clip?.reverse && !playing && reverseMedia?.failure && reverseMedia.key === reverseKey &&
        <div role="alert" style={{ position: "absolute", top: 4, left: 8, zIndex: 4 }}>{reverseMedia.failure}</div>}

      {/* Timecode overlay */}
      <div
        style={{
          position: "absolute",
          top: 0,
          left: 0,
          right: 0,
          padding: "4px 8px",
          background: "rgba(0,0,0,0.6)",
          color: "var(--color-accent-text)",
          fontSize: 14,
          fontFamily: "monospace",
          zIndex: 2,
        }}
      >
        {rulerLabelSec(currentSec)} (#{srcFrame}) / {rulerLabelSec(total)}
        {/* F-02 弱网降级时显示当前代理档位标签 */}
        {use480 && <span style={{ marginLeft: 6, fontSize: 11, color: "#ffd54f" }}>480p</span>}
      </div>

      {/* 进度条 (Task 2)：仅在 showProgress 时渲染，控制条上方 bottom:42 避开按钮 */}
      {showProgress && (
        <div
          role="slider"
          aria-label="进度"
          aria-valuemin={0}
          aria-valuemax={total}
          aria-valuenow={currentSec}
          onPointerDown={handleProgressDown}
          onPointerMove={handleProgressMove}
          onPointerUp={handleProgressUp}
          onPointerCancel={handleProgressUp}
          onLostPointerCapture={handleProgressUp}
          style={{
            position: "absolute",
            bottom: 36,
            left: 8,
            right: 8,
            height: 6,
            background: "rgba(255,255,255,0.2)",
            borderRadius: 3,
            touchAction: "none",
            zIndex: 3,
            cursor: "pointer",
          }}
        >
          {/* 已填充进度 */}
          <div
            style={{
              width: `${total > 0 ? (currentSec / total) * 100 : 0}%`,
              height: "100%",
              background: "var(--color-accent-blue)",
              borderRadius: 3,
              position: "relative",
            }}
          >
            {/* 拖动手柄 */}
            <div
              style={{
                position: "absolute",
                right: -7,
                top: -3,
                width: 14,
                height: 14,
                background: "var(--color-surface)",
                borderRadius: "50%",
                border: "2px solid var(--color-accent-blue)",
                boxShadow: "0 0 6px var(--color-accent-blue)",
              }}
            />
          </div>
        </div>
      )}

      {/* 控制栏切换按钮：点击显示/隐藏控制栏 */}
      <button
        aria-label={controlsVisible ? "隐藏控制栏" : "显示控制栏"}
        onClick={() => setControlsVisible((v) => !v)}
        style={{
          position: "absolute",
          top: 2,
          right: 2,
          width: 44,
          height: 44,
          minHeight: "var(--toolbar-min-h)",
          minWidth: 44,
          fontSize: 11,
          padding: 0,
          background: "rgba(0,0,0,0.5)",
          border: "none",
          borderRadius: 4,
          color: "var(--color-accent-text)",
          cursor: "pointer",
          zIndex: 4,
        }}
      >
        {controlsVisible ? "▾" : "▴"}
      </button>

      {/* Controls：紧凑控制栏，可隐藏 */}
      {controlsVisible && (
        <div
          style={{
            position: "absolute",
            bottom: 0,
            left: 0,
            right: 0,
            padding: "2px 4px",
            background: "rgba(0,0,0,0.55)",
            display: "flex",
            gap: 4,
            alignItems: "center",
            justifyContent: "center",
            zIndex: 2,
          }}
        >
          <button aria-label="上一帧" onClick={() => handleStep(-1)} style={{ minHeight: "var(--toolbar-min-h)", minWidth: 44, fontSize: 13, padding: "2px 4px" }}>⏪</button>
          <button aria-label={playing ? "暂停" : "播放"} onClick={handlePlayPause} style={{ minHeight: "var(--toolbar-min-h)", minWidth: 44, fontSize: 13, padding: "2px 4px" }}>{playing ? "⏸" : "▶️"}</button>
          <button aria-label="下一帧" onClick={() => handleStep(1)} style={{ minHeight: "var(--toolbar-min-h)", minWidth: 44, fontSize: 13, padding: "2px 4px" }}>⏩</button>
          <button aria-label="切换齿轮" onClick={cycleGear} style={{ minHeight: "var(--toolbar-min-h)", minWidth: 44, fontSize: 12, padding: "2px 4px" }}>{gear}</button>
          <button aria-label="切换倍速" title={isFreeze ? "定格时长固定，倍速仅影响普通片段" : undefined} onClick={() => {
            const idx = SPEED_OPTIONS.indexOf(speed);
            onSpeedChange?.(SPEED_OPTIONS[(idx + 1) % SPEED_OPTIONS.length]);
          }} style={{ minHeight: "var(--toolbar-min-h)", minWidth: 44, fontSize: 12, padding: "2px 4px" }}>{speed}x{isFreeze && <small style={{ display: "block" }}>定格时长固定</small>}</button>
          <button aria-label="全屏" onClick={handleFullscreen} style={{ minHeight: "var(--toolbar-min-h)", minWidth: 44, fontSize: 13, padding: "2px 4px" }}>⛶</button>
        </div>
      )}
    </div>
  );
});
