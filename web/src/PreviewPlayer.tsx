import { useState, useRef, useEffect, useCallback } from "react";
import type { Clip, Source } from "./api";
import type { Transform } from "./transform";
import { cssTransform, timecode } from "./transform";
import { clipAtFrame, totalFrames } from "./timelineMath";

const GEAR_STEPS = [1, 5, 10, 30, 60];

export function PreviewPlayer({
  clips,
  sources,
  currentFrame,
  fps,
  aspect,
  onSeek,
  transform,
  playing,
  onPlayingChange,
}: {
  clips: Clip[];
  sources: Source[];
  currentFrame: number;
  fps: number;
  aspect: string;
  onSeek: (frame: number) => void;
  transform: Transform;
  playing: boolean;
  onPlayingChange: (p: boolean) => void;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const [gear, setGear] = useState(1);
  const frameRef = useRef(currentFrame);
  const onSeekRef = useRef(onSeek);
  const onPlayingChangeRef = useRef(onPlayingChange);
  frameRef.current = currentFrame;
  onSeekRef.current = onSeek;
  onPlayingChangeRef.current = onPlayingChange;

  const clip = clipAtFrame(clips, currentFrame);
  const source = clip ? sources.find((s) => s.id === clip.source_id) : null;
  const total = totalFrames(clips);
  const effectiveFps = fps > 0 ? fps : 30;

  // Play loop: advance one frame at ~fps interval
  useEffect(() => {
    if (!playing) return;
    const intervalMs = 1000 / effectiveFps;
    const id = window.setInterval(() => {
      const next = frameRef.current + 1;
      if (next < total) {
        onSeekRef.current(next);
      } else {
        onPlayingChangeRef.current(false);
      }
    }, intervalMs);
    return () => clearInterval(id);
  }, [playing, effectiveFps, total]);

  // Sync video element play/pause with playing prop
  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    if (playing) {
      video.play().catch(() => {});
    } else {
      video.pause();
    }
  }, [playing]);

  const handlePlayPause = useCallback(() => {
    onPlayingChange(!playing);
  }, [playing, onPlayingChange]);

  const handleStep = useCallback(
    (dir: number) => {
      const newFrame = currentFrame + dir * gear;
      onSeek(Math.max(0, Math.min(total - 1, newFrame)));
    },
    [currentFrame, gear, onSeek, total],
  );

  const cycleGear = useCallback(() => {
    const idx = GEAR_STEPS.indexOf(gear);
    setGear(GEAR_STEPS[(idx + 1) % GEAR_STEPS.length]);
  }, [gear]);

  const handleFullscreen = useCallback(() => {
    containerRef.current?.requestFullscreen();
  }, []);

  return (
    <div
      ref={containerRef}
      style={{
        aspectRatio: aspect.replace(":", "/"),
        position: "relative",
        overflow: "hidden",
        background: "#000",
        borderRadius: 8,
      }}
    >
      {source && (
        <video
          ref={videoRef}
          src={source.proxy_path}
          style={{
            width: "100%",
            height: "100%",
            objectFit: "contain",
            transform: cssTransform(transform),
          }}
        />
      )}

      {/* Timecode overlay */}
      <div
        style={{
          position: "absolute",
          top: 0,
          left: 0,
          right: 0,
          padding: "4px 8px",
          background: "rgba(0,0,0,0.6)",
          color: "#fff",
          fontSize: 14,
          fontFamily: "monospace",
        }}
      >
        {timecode(currentFrame, effectiveFps)} / {timecode(total, effectiveFps)}
      </div>

      {/* Controls */}
      <div
        style={{
          position: "absolute",
          bottom: 0,
          left: 0,
          right: 0,
          padding: "4px 8px",
          background: "rgba(0,0,0,0.6)",
          display: "flex",
          gap: 8,
          alignItems: "center",
          justifyContent: "center",
        }}
      >
        <button aria-label="Step backward" onClick={() => handleStep(-1)}>
          ⏪
        </button>
        <button
          aria-label={playing ? "Pause" : "Play"}
          onClick={handlePlayPause}
        >
          {playing ? "⏸" : "▶️"}
        </button>
        <button aria-label="Step forward" onClick={() => handleStep(1)}>
          ⏩
        </button>
        <button aria-label="Cycle gear" onClick={cycleGear}>
          {gear}
        </button>
        <button aria-label="Fullscreen" onClick={handleFullscreen}>
          ⛶
        </button>
      </div>
    </div>
  );
}
