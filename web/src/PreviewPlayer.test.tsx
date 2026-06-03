import { render, fireEvent, screen, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { PreviewPlayer } from "./PreviewPlayer";

describe("PreviewPlayer", () => {
  beforeEach(() => {
    HTMLVideoElement.prototype.play = vi.fn(() => Promise.resolve());
    HTMLVideoElement.prototype.pause = vi.fn();
    HTMLElement.prototype.requestFullscreen = vi.fn(() => Promise.resolve());
  });

  const clips = [
    { id: 1, source_id: 10, in_frame: 0, out_frame: 100, sort_order: 0 },
    { id: 2, source_id: 11, in_frame: 0, out_frame: 50, sort_order: 1 },
  ];

  const sources = [
    { id: 10, status: "ready", proxy_path: "/proxy/10.mp4", duration_sec: 10, path: "/src/10.mp4" },
    { id: 11, status: "ready", proxy_path: "/proxy/11.mp4", duration_sec: 5, path: "/src/11.mp4" },
  ];

  const baseProps = {
    clips,
    sources,
    currentFrame: 0,
    fps: 30,
    aspect: "9:16",
    onSeek: vi.fn(),
    transform: { tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false },
    playing: false,
    onPlayingChange: vi.fn(),
  };

  it("renders correct timecode from currentFrame and fps", () => {
    render(<PreviewPlayer {...baseProps} currentFrame={95} />);
    // timecode(95, 30) = "00:00:03:05"
    expect(screen.getByText(/00:00:03:05/)).toBeTruthy();
  });

  it("renders total duration", () => {
    render(<PreviewPlayer {...baseProps} />);
    // totalFrames = 150, timecode(150, 30) = "00:00:05:00"
    expect(screen.getByText(/00:00:05:00/)).toBeTruthy();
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
    // Simulate parent setting playing=true
    rerender(
      <PreviewPlayer {...baseProps} playing={true} onPlayingChange={onPlayingChange} />,
    );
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
    // Simulate parent setting playing=false
    rerender(
      <PreviewPlayer {...baseProps} playing={false} onPlayingChange={onPlayingChange} />,
    );
    expect(pause).toHaveBeenCalled();
  });

  it("step forward calls onSeek with currentFrame + gear (default 1)", () => {
    const onSeek = vi.fn();
    render(<PreviewPlayer {...baseProps} currentFrame={50} onSeek={onSeek} />);
    fireEvent.click(screen.getByRole("button", { name: /step forward/i }));
    expect(onSeek).toHaveBeenCalledWith(51);
  });

  it("step backward calls onSeek with currentFrame - gear (default 1)", () => {
    const onSeek = vi.fn();
    render(<PreviewPlayer {...baseProps} currentFrame={50} onSeek={onSeek} />);
    fireEvent.click(screen.getByRole("button", { name: /step back/i }));
    expect(onSeek).toHaveBeenCalledWith(49);
  });

  it("cycles gear step sizes on gear button click", () => {
    render(<PreviewPlayer {...baseProps} />);
    // Default gear is 1
    fireEvent.click(screen.getByRole("button", { name: /cycle gear/i }));
    // After first click: gear should be 5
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

  it("uses /files/proxy/{id}.mp4 backend route as video src for active clip's source", () => {
    const { container } = render(<PreviewPlayer {...baseProps} currentFrame={0} />);
    const video = container.querySelector("video");
    // currentFrame=0 falls in clip 1 (source 10) → must hit the real backend route
    expect(video?.getAttribute("src")).toBe("/files/proxy/10.mp4");
  });

  it("播放中跨片段换源时重新 seek 并续播(bug2: 排序后播放到换源片段不再冻屏)", () => {
    const play = vi.fn(() => Promise.resolve());
    HTMLVideoElement.prototype.play = play;
    // clip1=source10 (0..100), clip2=source11 (100..150)
    const { container, rerender } = render(
      <PreviewPlayer {...baseProps} playing={true} currentFrame={0} />,
    );
    const video = container.querySelector("video") as HTMLVideoElement;
    expect(video.getAttribute("src")).toBe("/files/proxy/10.mp4");
    play.mockClear();
    // 播放头进入 clip2 → 源切到 11
    rerender(<PreviewPlayer {...baseProps} playing={true} currentFrame={120} />);
    expect(video.getAttribute("src")).toBe("/files/proxy/11.mp4");
    // jsdom readyState 默认 0 → 触发 loadedmetadata 后应续播
    video.dispatchEvent(new Event("loadedmetadata"));
    expect(play).toHaveBeenCalled();
  });

  it("调速后帧推进间隔随 speed 实时变化(bug1)", () => {
    vi.useFakeTimers();
    try {
      const onSeek = vi.fn();
      // fps=10 → 1x 间隔 100ms；2x 应变为 50ms。total=150 保证不会播放到末尾停止。
      render(<PreviewPlayer {...baseProps} fps={10} playing={true} currentFrame={0} onSeek={onSeek} />);
      // 1x：110ms 内仅触发 1 次(100ms 处)
      act(() => { vi.advanceTimersByTime(110); });
      const at1x = onSeek.mock.calls.length;
      // 切到 2x：间隔应缩短，相同时间窗内触发次数应增加
      onSeek.mockClear();
      act(() => { fireEvent.click(screen.getByRole("button", { name: /speed/i })); });
      act(() => { vi.advanceTimersByTime(110); });
      const at2x = onSeek.mock.calls.length;
      expect(at2x).toBeGreaterThan(at1x);
    } finally {
      vi.useRealTimers();
    }
  });

  it("sets playsInline so iOS Safari plays inline instead of forcing fullscreen", () => {
    const { container } = render(<PreviewPlayer {...baseProps} currentFrame={0} />);
    const video = container.querySelector("video");
    expect(video?.hasAttribute("playsinline")).toBe(true);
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
});
