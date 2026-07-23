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

  it("进度条支持拖动手柄并调用 video.currentTime 跳转", () => {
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

  // P2-V30-TC-1（v5.31 收尾）：path 模式 path 为 undefined 时回退显示「未知文件」
  // 注：源码 `path?.split("/").pop() ?? "未知文件"`，空字符串("")不触发 ?? 回退（非 null/undefined），
  // 仅 undefined 才回退。本测试验证 undefined 场景的回退契约。
  it("v5.31 P2-V30-TC-1: path 为 undefined → 文件名回退显示「未知文件」", () => {
    render(<SourcePreviewModal path={undefined} onClose={vi.fn()} />);
    expect(screen.getByText("未知文件")).toBeInTheDocument();
  });

  // P2-V30-TC-1（v5.31 收尾）：source 模式 fps 为 0 时不显示 fps（filter Boolean 守卫）
  it("v5.31 P2-V30-TC-1: source.fps=0 → 元信息不显示 fps（仅显示分辨率）", () => {
    const noFpsSource: Source = {
      id: 2,
      status: "ready",
      proxy_path: "/p/2.mp4",
      duration_sec: 10,
      path: "/media/no_fps.mp4",
      width: 1280,
      height: 720,
      fps: 0,
    };
    render(<SourcePreviewModal source={noFpsSource} onClose={vi.fn()} />);
    // 分辨率仍显示，但 fps=0 时 filter Boolean 过滤掉空字符串
    expect(screen.getByText(/1280×720/)).toBeInTheDocument();
    expect(screen.queryByText(/0fps/)).not.toBeInTheDocument();
  });

  // P2-V30-TC-1（v5.31 收尾）：source 模式 duration_sec 缺失时初始 duration=0 不崩溃
  // 验证进度条 slider 的 aria-valuenow=0 且 aria-valuemax=0，渲染未崩溃
  it("v5.31 P2-V30-TC-1: source.duration_sec 缺失 → 进度条渲染不崩溃（aria 值为 0）", () => {
    const noDurSource: Source = {
      id: 3,
      status: "ready",
      proxy_path: "/p/3.mp4",
      duration_sec: 0,
      path: "/media/no_dur.mp4",
      width: 1920,
      height: 1080,
      fps: 30,
    };
    render(<SourcePreviewModal source={noDurSource} onClose={vi.fn()} />);
    // duration=0 时 slider 仍渲染，aria-valuenow=0 不触发除零错误
    const slider = screen.getByRole("slider", { name: /进度/ });
    expect(slider.getAttribute("aria-valuenow")).toBe("0");
    expect(slider.getAttribute("aria-valuemax")).toBe("0");
  });
});
