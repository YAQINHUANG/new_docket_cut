import { useState, useRef, useEffect, useCallback, memo } from "react";
import { createPortal } from "react-dom";
import type { Source } from "./api";
import { proxyMediaURL, previewFileURL } from "./api";
import { fmtDuration, fmtDims } from "./mediaFmt";

// 调速循环档位（与 PreviewPlayer 一致）
const SPEED_OPTIONS = [0.5, 1, 2, 4];

// 控制按钮通用样式：触摸命中区 ≥44px
const btnStyle: React.CSSProperties = {
  minHeight: 44,
  minWidth: 44,
  border: "none",
  background: "transparent",
  color: "var(--color-accent-text)",
  fontSize: 18,
  cursor: "pointer",
  padding: "0 8px",
  borderRadius: 4,
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
};

// 素材预览弹窗：全屏覆盖 + 自定义控制条 + 可拖动进度条
// 用于在素材库中点击「预览」按钮时弹窗播放素材代理视频
// 支持两种模式：source 模式（已导入素材，用代理 URL）和 path 模式（未导入文件，用 /api/preview-file）
// source 和 path 二选一，优先 source
export const SourcePreviewModal = memo(function SourcePreviewModal({
  source,
  path,
  onClose,
}: {
  source?: Source;
  path?: string;
  onClose: () => void;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const barRef = useRef<HTMLDivElement>(null);
  // v4.5 P2-FE-1: 与 PreviewPlayer 对齐，pointermove 复用 down 时缓存的 rect，避免每帧强制回流
  const barRectRef = useRef<DOMRect | null>(null);
  const [speed, setSpeed] = useState(1);
  const [isPlaying, setIsPlaying] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  // 初始 duration 用 source.duration_sec：jsdom 不会触发 loadedmetadata，
  // 真机环境下 loadedmetadata 会用真实值覆盖；path 模式无元信息，初始为 0
  const [duration, setDuration] = useState(source?.duration_sec || 0);
  const [dragging, setDragging] = useState(false);

  // ESC 键关闭弹窗
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);

  // 卸载时清理 video 资源：pause + 移除 src 防止后台继续加载
  useEffect(() => {
    return () => {
      const v = videoRef.current;
      if (!v) return;
      try { v.pause(); } catch { /* no-op */ }
      v.removeAttribute("src");
      try { v.load(); } catch { /* no-op */ }
    };
  }, []);

  // 调速：同步 video.playbackRate
  useEffect(() => {
    const v = videoRef.current;
    if (v) v.playbackRate = speed;
  }, [speed]);

  const togglePlay = useCallback(() => {
    const v = videoRef.current;
    if (!v) return;
    if (v.paused) {
      v.play().then(() => setIsPlaying(true)).catch(() => {});
    } else {
      v.pause();
      setIsPlaying(false);
    }
  }, []);

  // 相对 seek：用于 ⏪/⏩ 按钮，按 delta 秒数偏移
  const seekBy = useCallback((delta: number) => {
    const v = videoRef.current;
    if (!v) return;
    const t = Math.max(0, Math.min(duration, v.currentTime + delta));
    try { v.currentTime = t; } catch { /* no-op */ }
    setCurrentTime(t);
  }, [duration]);

  const cycleSpeed = useCallback(() => {
    const idx = SPEED_OPTIONS.indexOf(speed);
    setSpeed(SPEED_OPTIONS[(idx + 1) % SPEED_OPTIONS.length]);
  }, [speed]);

  const handleFullscreen = useCallback(() => {
    const v = videoRef.current;
    if (v && v.requestFullscreen) {
      v.requestFullscreen().catch(() => {});
    }
  }, []);

  // ---- 进度条拖动 seek（与 PreviewPlayer 实现模式一致）----
  const seekToPointer = useCallback((e: React.PointerEvent) => {
    if (!barRef.current || duration <= 0) return; // 除零防护
    // v4.5 P2-FE-1: 优先复用 down 时缓存的 rect
    const rect = barRectRef.current ?? barRef.current.getBoundingClientRect();
    if (rect.width <= 0) return;
    const pct = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
    const t = pct * duration;
    const v = videoRef.current;
    if (v) {
      try { v.currentTime = t; } catch { /* no-op */ }
    }
    setCurrentTime(t);
  }, [duration]);

  const handleProgressDown = useCallback((e: React.PointerEvent) => {
    e.stopPropagation();
    setDragging(true);
    // setPointerCapture 在 jsdom/旧 WebView 可能不存在，特性检测后调用
    const el = e.currentTarget as HTMLElement & {
      setPointerCapture?: (id: number) => void;
    };
    try { el.setPointerCapture?.(e.pointerId); } catch { /* no-op */ }
    // v4.5 P2-FE-1: down 时缓存 rect，move 时复用
    if (barRef.current) {
      barRectRef.current = barRef.current.getBoundingClientRect();
    }
    seekToPointer(e);
  }, [seekToPointer]);

  const handleProgressMove = useCallback((e: React.PointerEvent) => {
    if (!dragging) return;
    e.stopPropagation();
    seekToPointer(e);
  }, [dragging, seekToPointer]);

  const handleProgressUp = useCallback((e: React.PointerEvent) => {
    e.stopPropagation();
    setDragging(false);
    barRectRef.current = null;
    const el = e.currentTarget as HTMLElement & {
      releasePointerCapture?: (id: number) => void;
    };
    try { el.releasePointerCapture?.(e.pointerId); } catch { /* no-op */ }
  }, []);

  // 从 path 取文件名（source 模式从 source.path，path 模式从 path）
  const fileName = source
    ? (source.path.split("/").pop() ?? source.path)
    : (path?.split("/").pop() ?? "未知文件");
  // 元信息行：source 模式显示分辨率 · 帧率，path 模式无元信息
  const metaText = source
    ? [fmtDims(source.width, source.height, source.rotation), (source.fps ?? 0) > 0 ? `${Math.round(source.fps!)}fps` : ""].filter(Boolean).join(" · ")
    : "";
  // 视频 src：source 模式用代理 URL，path 模式用 /api/preview-file
  const videoSrc = source
    ? proxyMediaURL(source.id)
    : previewFileURL(path ?? "");

  return createPortal(
    <div
      style={{
        position: "fixed",
        inset: 0,
        background: "rgba(0,0,0,0.95)",
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        justifyContent: "center",
        zIndex: 1000,
      }}
    >
      {/* 头部：文件名 + 元信息 + 关闭按钮 */}
      <div
        style={{
          position: "absolute",
          top: 0,
          left: 0,
          right: 0,
          padding: "8px 12px",
          display: "flex",
          alignItems: "center",
          gap: 12,
          background: "rgba(0,0,0,0.7)",
          color: "var(--color-accent-text)",
          zIndex: 2,
        }}
      >
        <div style={{ flex: 1, minWidth: 0 }}>
          <div style={{ fontSize: 14, fontWeight: 600, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>{fileName}</div>
          {metaText && <div style={{ fontSize: 11, color: "#aaa", marginTop: 2 }}>{metaText}</div>}
        </div>
        <button
          onClick={onClose}
          aria-label="关闭"
          title="关闭预览"
          style={{
            width: 32,
            height: 32,
            minHeight: 44,
            minWidth: 44,
            border: "none",
            background: "transparent",
            color: "var(--color-accent-text)",
            fontSize: 22,
            cursor: "pointer",
            borderRadius: "50%",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
          }}
        >×</button>
      </div>

      {/* 视频区：source 模式用 720p 代理，path 模式用 /api/preview-file（支持 Range seek） */}
      <video
        ref={videoRef}
        data-testid="preview-video"
        src={videoSrc}
        playsInline
        autoPlay
        onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime)}
        onLoadedMetadata={(e) => {
          const d = e.currentTarget.duration;
          if (Number.isFinite(d) && d > 0) setDuration(d);
        }}
        onPlay={() => setIsPlaying(true)}
        onPause={() => setIsPlaying(false)}
        style={{
          maxWidth: "100vw",
          maxHeight: "80vh",
          background: "var(--color-bg)",
          borderRadius: 8,
        }}
      />

      {/* 控制条 + 进度条 */}
      <div
        style={{
          position: "absolute",
          bottom: 0,
          left: 0,
          right: 0,
          padding: "8px 12px",
          background: "rgba(0,0,0,0.7)",
          display: "flex",
          flexDirection: "column",
          gap: 6,
          zIndex: 2,
        }}
      >
        {/* 进度条 */}
        <div
          ref={barRef}
          role="slider"
          aria-label="进度"
          aria-valuemin={0}
          aria-valuemax={duration}
          aria-valuenow={currentTime}
          onPointerDown={handleProgressDown}
          onPointerMove={handleProgressMove}
          onPointerUp={handleProgressUp}
          onPointerCancel={handleProgressUp}
          style={{
            position: "relative",
            width: "100%",
            height: 6,
            background: "rgba(255,255,255,0.2)",
            borderRadius: 3,
            touchAction: "none",
            cursor: "pointer",
          }}
        >
          {/* 已填充进度 */}
          <div
            style={{
              width: `${duration > 0 ? (currentTime / duration) * 100 : 0}%`,
              height: "100%",
              background: "var(--color-viz-split)",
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
                background: "#fff",
                borderRadius: "50%",
                border: "2px solid var(--color-viz-split)",
                boxShadow: "0 0 6px var(--color-viz-split)",
              }}
            />
          </div>
        </div>

        {/* 时间码 + 控制按钮 */}
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 8,
            color: "var(--color-accent-text)",
            fontSize: 12,
            fontFamily: "monospace",
          }}
        >
          <span>{fmtDuration(currentTime)}</span>
          <span style={{ color: "#888" }}>/</span>
          <span style={{ color: "#888" }}>{fmtDuration(duration)}</span>
          <div style={{ flex: 1 }} />
          <button aria-label="后退10秒" onClick={() => seekBy(-10)} style={btnStyle}>⏪</button>
          <button
            aria-label={isPlaying ? "暂停" : "播放"}
            onClick={togglePlay}
            style={btnStyle}
          >{isPlaying ? "⏸" : "▶"}</button>
          <button aria-label="前进10秒" onClick={() => seekBy(10)} style={btnStyle}>⏩</button>
          <button onClick={cycleSpeed} style={btnStyle}>{speed}x</button>
          <button aria-label="全屏" onClick={handleFullscreen} style={btnStyle}>⛶</button>
        </div>
      </div>
    </div>,
    document.body,
  );
});
