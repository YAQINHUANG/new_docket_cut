import { render, fireEvent, screen, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { PreviewPlayer } from "./PreviewPlayer";

describe("PreviewPlayer", () => {
  beforeEach(() => {
    HTMLVideoElement.prototype.play = vi.fn(() => Promise.resolve());
    HTMLVideoElement.prototype.pause = vi.fn();
    HTMLElement.prototype.requestFullscreen = vi.fn(() => Promise.resolve());
  });

  // clip1: 30fps 90帧=3s, clip2: 30fps 60帧=2s → 总 5s
  const clips = [
    { id: 1, source_id: 10, in_frame: 0, out_frame: 90, sort_order: 0 },
    { id: 2, source_id: 11, in_frame: 0, out_frame: 60, sort_order: 1 },
  ];

  const sources = [
    { id: 10, status: "ready", proxy_path: "/proxy/10.mp4", duration_sec: 3, path: "/src/10.mp4", fps: 30 },
    { id: 11, status: "ready", proxy_path: "/proxy/11.mp4", duration_sec: 2, path: "/src/11.mp4", fps: 30 },
  ];

  const baseProps = {
    clips,
    sources,
    currentSec: 0,
    fps: 30,
    aspect: "9:16",
    onSeekSec: vi.fn(),
    transform: { tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false },
    playing: false,
    onPlayingChange: vi.fn(),
    speed: 1,
    onSpeedChange: vi.fn(),
  };

  it("renders timecode (MM:SS) from currentSec and total", () => {
    render(<PreviewPlayer {...baseProps} currentSec={3.0} />);
    // currentSec=3 → 00:03，total=5s → 00:05
    expect(screen.getByText(/00:03/)).toBeTruthy();
    expect(screen.getByText(/00:05/)).toBeTruthy();
  });

  it("calls onPlayingChange(true) and video.play when play button clicked", () => {
    const play = vi.fn(() => Promise.resolve());
    HTMLVideoElement.prototype.play = play;
    const onPlayingChange = vi.fn();
    const { rerender } = render(
      <PreviewPlayer {...baseProps} playing={false} onPlayingChange={onPlayingChange} />,
    );
    fireEvent.click(screen.getByRole("button", { name: /play/i }));
    expect(onPlayingChange).toHaveBeenCalledWith(true);
    rerender(<PreviewPlayer {...baseProps} playing={true} onPlayingChange={onPlayingChange} />);
    expect(play).toHaveBeenCalled();
  });

  it("calls onPlayingChange(false) and video.pause when pause button clicked", () => {
    const pause = vi.fn();
    HTMLVideoElement.prototype.pause = pause;
    const onPlayingChange = vi.fn();
    const { rerender } = render(
      <PreviewPlayer {...baseProps} playing={true} onPlayingChange={onPlayingChange} />,
    );
    fireEvent.click(screen.getByRole("button", { name: /pause/i }));
    expect(onPlayingChange).toHaveBeenCalledWith(false);
    rerender(<PreviewPlayer {...baseProps} playing={false} onPlayingChange={onPlayingChange} />);
    expect(pause).toHaveBeenCalled();
  });

  it("step forward calls onSeekSec with currentSec + gear/fps (default 1 帧)", () => {
    const onSeekSec = vi.fn();
    render(<PreviewPlayer {...baseProps} currentSec={1.0} onSeekSec={onSeekSec} />);
    fireEvent.click(screen.getByRole("button", { name: /step forward/i }));
    expect(onSeekSec.mock.calls[0][0]).toBeCloseTo(1.0 + 1 / 30);
  });

  it("step backward calls onSeekSec with currentSec - gear/fps", () => {
    const onSeekSec = vi.fn();
    render(<PreviewPlayer {...baseProps} currentSec={1.0} onSeekSec={onSeekSec} />);
    fireEvent.click(screen.getByRole("button", { name: /step back/i }));
    expect(onSeekSec.mock.calls[0][0]).toBeCloseTo(1.0 - 1 / 30);
  });

  it("cycles gear step sizes on gear button click", () => {
    render(<PreviewPlayer {...baseProps} />);
    fireEvent.click(screen.getByRole("button", { name: /cycle gear/i }));
    expect(screen.getByRole("button", { name: /cycle gear/i })).toHaveTextContent("5");
    fireEvent.click(screen.getByRole("button", { name: /cycle gear/i }));
    expect(screen.getByRole("button", { name: /cycle gear/i })).toHaveTextContent("10");
  });

  it("calls container.requestFullscreen on fullscreen click", () => {
    const fs = vi.fn(() => Promise.resolve());
    HTMLElement.prototype.requestFullscreen = fs;
    render(<PreviewPlayer {...baseProps} />);
    fireEvent.click(screen.getByRole("button", { name: /fullscreen/i }));
    expect(fs).toHaveBeenCalled();
  });

  it("clicking speed button calls onSpeedChange with next speed value", () => {
    const onSpeedChange = vi.fn();
    render(<PreviewPlayer {...baseProps} speed={1} onSpeedChange={onSpeedChange} />);
    fireEvent.click(screen.getByRole("button", { name: /speed/i }));
    expect(onSpeedChange).toHaveBeenCalledWith(2);
  });

  it("speed button cycles through 0.5/1/2/4 via onSpeedChange", () => {
    const onSpeedChange = vi.fn();
    const { rerender } = render(<PreviewPlayer {...baseProps} speed={0.5} onSpeedChange={onSpeedChange} />);
    fireEvent.click(screen.getByRole("button", { name: /speed/i }));
    expect(onSpeedChange).toHaveBeenLastCalledWith(1);
    rerender(<PreviewPlayer {...baseProps} speed={2} onSpeedChange={onSpeedChange} />);
    fireEvent.click(screen.getByRole("button", { name: /speed/i }));
    expect(onSpeedChange).toHaveBeenLastCalledWith(4);
  });

  it("uses /files/proxy/{id}.mp4 backend route for active clip's source", () => {
    const { container } = render(<PreviewPlayer {...baseProps} currentSec={0} />);
    const video = container.querySelector("video");
    // currentSec=0 落在 clip1(source 10)
    expect(video?.getAttribute("src")).toBe("/files/proxy/10.mp4");
  });

  it("播放中跨片段换源时重新 seek 并续播", () => {
    const play = vi.fn(() => Promise.resolve());
    HTMLVideoElement.prototype.play = play;
    const { container, rerender } = render(
      <PreviewPlayer {...baseProps} playing={true} currentSec={0} />,
    );
    const video = container.querySelector("video") as HTMLVideoElement;
    expect(video.getAttribute("src")).toBe("/files/proxy/10.mp4");
    play.mockClear();
    // 播放头进入 clip2(4s 落在 3..5) → 源切到 11
    rerender(<PreviewPlayer {...baseProps} playing={true} currentSec={4} />);
    expect(video.getAttribute("src")).toBe("/files/proxy/11.mp4");
    video.dispatchEvent(new Event("loadedmetadata"));
    expect(play).toHaveBeenCalled();
  });

  it("sets playsInline so iOS Safari plays inline instead of forcing fullscreen", () => {
    const { container } = render(<PreviewPlayer {...baseProps} currentSec={0} />);
    const video = container.querySelector("video");
    expect(video?.hasAttribute("playsinline")).toBe(true);
  });

  it("调速后帧推进间隔随 speed 实时变化(bug1)", () => {
    vi.useFakeTimers();
    try {
      const onSeekSec = vi.fn();
      let speed = 1;
      const onSpeedChange = vi.fn((s: number) => { speed = s; });
      // fps=10 → 1x 间隔 100ms；2x 应变为 50ms。
      const { rerender } = render(
        <PreviewPlayer {...baseProps} fps={10} speed={speed} onSpeedChange={onSpeedChange} playing={true} currentSec={0} onSeekSec={onSeekSec} />,
      );
      act(() => { vi.advanceTimersByTime(110); });
      const at1x = onSeekSec.mock.calls.length;
      onSeekSec.mockClear();
      act(() => { fireEvent.click(screen.getByRole("button", { name: /speed/i })); });
      // onSpeedChange 被调用，模拟父组件更新 speed 后 rerender
      expect(onSpeedChange).toHaveBeenCalled();
      speed = onSpeedChange.mock.calls[0][0] as number;
      rerender(
        <PreviewPlayer {...baseProps} fps={10} speed={speed} onSpeedChange={onSpeedChange} playing={true} currentSec={0} onSeekSec={onSeekSec} />,
      );
      act(() => { vi.advanceTimersByTime(110); });
      const at2x = onSeekSec.mock.calls.length;
      expect(at2x).toBeGreaterThan(at1x);
    } finally {
      vi.useRealTimers();
    }
  });

  it("single-finger pan in preview area calls onTransformChange with applyPan", () => {
    const onTransformChange = vi.fn();
    const { container } = render(
      <PreviewPlayer {...baseProps} onTransformChange={onTransformChange} />,
    );
    const preview = container.firstChild as HTMLElement;
    fireEvent.pointerDown(preview, { pointerId: 1, clientX: 100, clientY: 100 });
    fireEvent.pointerMove(preview, { pointerId: 1, clientX: 110, clientY: 105 });
    expect(onTransformChange).toHaveBeenCalled();
    fireEvent.pointerUp(preview, { pointerId: 1, clientX: 110, clientY: 105 });
  });

  it("two-finger pinch in preview area calls onTransformChange with applyScale", () => {
    const onTransformChange = vi.fn();
    const { container } = render(
      <PreviewPlayer {...baseProps} onTransformChange={onTransformChange} />,
    );
    const preview = container.firstChild as HTMLElement;
    fireEvent.pointerDown(preview, { pointerId: 1, clientX: 100, clientY: 100 });
    fireEvent.pointerDown(preview, { pointerId: 2, clientX: 200, clientY: 100 });
    fireEvent.pointerMove(preview, { pointerId: 2, clientX: 300, clientY: 100 });
    expect(onTransformChange).toHaveBeenCalled();
    fireEvent.pointerUp(preview, { pointerId: 1, clientX: 100, clientY: 100 });
    fireEvent.pointerUp(preview, { pointerId: 2, clientX: 300, clientY: 100 });
  });

  it("blur 模式渲染模糊背景视频层(L-09)", () => {
    const { container } = render(
      <PreviewPlayer {...baseProps} fitMode="blur" />,
    );
    const videos = container.querySelectorAll("video");
    expect(videos.length).toBe(2); // 背景模糊层 + 前景层
    // 背景层应有 blur 滤镜
    const bgVideo = videos[0];
    expect(bgVideo.style.filter).toContain("blur(20px)");
    expect(bgVideo.style.objectFit).toBe("cover");
  });

  it("非 blur 模式不渲染背景视频层", () => {
    const { container } = render(
      <PreviewPlayer {...baseProps} fitMode="contain" />,
    );
    const videos = container.querySelectorAll("video");
    expect(videos.length).toBe(1);
  });

  it("调色 props 应用到前景视频的 filter 样式(L-02)", () => {
    const { container } = render(
      <PreviewPlayer {...baseProps} brightness={0.5} contrast={1.5} />,
    );
    const video = container.querySelector("video") as HTMLVideoElement;
    expect(video.style.filter).toContain("brightness(1.5)");
    expect(video.style.filter).toContain("contrast(1.5)");
  });

  it("高帧源×高速档 interval 被 16ms 钳位时，每 tick 推进 intervalMs/1000(speed 由 srcSec 换算)", () => {
    vi.useFakeTimers();
    try {
      const onSeekSec = vi.fn();
      // fps=30, speed=4 → 原始间隔 1000/120≈8.33ms < 16 → 钳位到 16ms
      // 每 tick 推进 = 16/1000 = 0.016 秒（speed 补偿由 srcSec 乘 speed 换算源帧，不在推进量中乘 speed）
      render(
        <PreviewPlayer {...baseProps} fps={30} speed={4} playing={true} currentSec={0} onSeekSec={onSeekSec} />,
      );
      act(() => { vi.advanceTimersByTime(16); });
      expect(onSeekSec).toHaveBeenCalledTimes(1);
      expect(onSeekSec.mock.calls[0][0]).toBeCloseTo(0.016, 5);
    } finally {
      vi.useRealTimers();
    }
  });

  it("未钳位时每 tick 推进 1/fps（与原逻辑一致，F1 不回归）", () => {
    vi.useFakeTimers();
    try {
      const onSeekSec = vi.fn();
      // fps=30, speed=1 → 间隔 1000/30≈33.3ms > 16，未钳位
      // 每 tick 推进 = 33.3/1000 = 1/30 ≈ 0.0333
      render(
        <PreviewPlayer {...baseProps} fps={30} speed={1} playing={true} currentSec={0} onSeekSec={onSeekSec} />,
      );
      act(() => { vi.advanceTimersByTime(34); });
      expect(onSeekSec).toHaveBeenCalledTimes(1);
      expect(onSeekSec.mock.calls[0][0]).toBeCloseTo(1 / 30, 5);
    } finally {
      vi.useRealTimers();
    }
  });
});
