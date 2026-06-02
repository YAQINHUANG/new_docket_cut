import { render, fireEvent, screen } from "@testing-library/react";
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
});
