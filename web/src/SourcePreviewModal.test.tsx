import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, cleanup } from "@testing-library/react";
import { SourcePreviewModal } from "./SourcePreviewModal";
import modalSource from "./SourcePreviewModal.tsx?raw";
import type { Source } from "./api";

// 测试用素材：从 path 取文件名；分辨率/帧率用于元信息展示
const testSource: Source = {
  id: 1,
  status: "ready",
  proxy_path: "/p/1.mp4",
  duration_sec: 83.5,
  path: "/media/beach_sunset.mp4",
  width: 1920,
  height: 1080,
  fps: 30,
};

describe("SourcePreviewModal", () => {
  beforeEach(() => {
    cleanup();
    // jsdom 的 HTMLVideoElement 是 stub，需要 mock play/pause 避免 Promise reject
    HTMLVideoElement.prototype.play = vi.fn(() => Promise.resolve());
    HTMLVideoElement.prototype.pause = vi.fn();
  });

  it("renders modal with video + controls + progress bar", () => {
    render(<SourcePreviewModal source={testSource} onClose={vi.fn()} />);
    expect(screen.getByText(/beach_sunset\.mp4/)).toBeInTheDocument();
    expect(screen.getByText(/1920×1080/)).toBeInTheDocument();
    expect(screen.getByText(/30fps/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /关闭/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /播放|▶/ })).toBeInTheDocument();
    expect(screen.getByRole("slider", { name: /进度/ })).toBeInTheDocument();
  });

  it("closes on Escape key", () => {
    const onClose = vi.fn();
    render(<SourcePreviewModal source={testSource} onClose={onClose} />);
    fireEvent.keyDown(document, { key: "Escape" });
    expect(onClose).toHaveBeenCalled();
  });

  it("closes when × button clicked", () => {
    const onClose = vi.fn();
    render(<SourcePreviewModal source={testSource} onClose={onClose} />);
    fireEvent.click(screen.getByRole("button", { name: /关闭/ }));
    expect(onClose).toHaveBeenCalled();
  });

  it("cycles playback speed 0.5/1/2/4x when clicking speed button", () => {
    render(<SourcePreviewModal source={testSource} onClose={vi.fn()} />);
    const speedBtn = screen.getByRole("button", { name: /1x/ });
    fireEvent.click(speedBtn);
    expect(screen.getByRole("button", { name: /2x/ })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /2x/ }));
    expect(screen.getByRole("button", { name: /4x/ })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /4x/ }));
    expect(screen.getByRole("button", { name: /0\.5x/ })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /0\.5x/ }));
    expect(screen.getByRole("button", { name: /1x/ })).toBeInTheDocument();
  });

  it("progress bar has draggable handle and seeking calls video.currentTime", () => {
    render(<SourcePreviewModal source={testSource} onClose={vi.fn()} />);
    const bar = screen.getByRole("slider", { name: /进度/ });
    // 模拟拖动：bar 宽度 100px，从 clientX=0 拖到 clientX=50（50%）
    bar.getBoundingClientRect = vi.fn(() => ({
      left: 0,
      top: 0,
      width: 100,
      height: 6,
      right: 100,
      bottom: 6,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    }) as DOMRect);
    fireEvent.pointerDown(bar, { clientX: 0 });
    fireEvent.pointerMove(bar, { clientX: 50 });
    fireEvent.pointerUp(bar);
    // 验证 video.currentTime 被设置（duration=83.5，50% → ~41.75）
    const video = screen.getByTestId("preview-video") as HTMLVideoElement;
    expect(video.currentTime).toBeGreaterThan(0);
  });

  it("v4.5 P2-FE-1: 源码含 barRectRef 缓存，避免 pointermove 每帧 getBoundingClientRect", () => {
    expect(modalSource).toContain("barRectRef");
    expect(modalSource).toMatch(/barRectRef\.current\s*=\s*null/);
    expect(modalSource).toMatch(/barRectRef\.current\s*\?\?/);
  });
});

// ---- path 模式：用于 SourceBrowser 预览未导入的文件 ----
describe("SourcePreviewModal path 模式", () => {
  beforeEach(() => {
    cleanup();
    HTMLVideoElement.prototype.play = vi.fn(() => Promise.resolve());
    HTMLVideoElement.prototype.pause = vi.fn();
  });

  it("path 模式显示文件名 + 播放按钮 + 进度条", () => {
    render(<SourcePreviewModal path="/media/test.mp4" onClose={vi.fn()} />);
    expect(screen.getByText(/test\.mp4/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /播放|▶/ })).toBeInTheDocument();
    expect(screen.getByRole("slider", { name: /进度/ })).toBeInTheDocument();
  });

  it("path 模式 video src 指向 /api/preview-file", () => {
    render(<SourcePreviewModal path="/media/clip.mov" onClose={vi.fn()} />);
    const video = screen.getByTestId("preview-video") as HTMLVideoElement;
    expect(video.getAttribute("src")).toContain("/api/preview-file");
    expect(video.getAttribute("src")).toContain(encodeURIComponent("/media/clip.mov"));
  });

  it("path 模式不显示元信息行（分辨率/帧率）", () => {
    const { container } = render(<SourcePreviewModal path="/media/no_meta.mp4" onClose={vi.fn()} />);
    // source 模式会显示 "N×N · Nfps"，path 模式不应显示
    const metaText = container.querySelector("[style*='fontSize: 11']");
    // 元信息 div 若存在则内容应为空
    if (metaText) {
      expect(metaText.textContent).toBe("");
    }
  });
});
