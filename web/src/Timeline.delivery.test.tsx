import { act, cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Timeline } from "./Timeline";
import { PreviewPlayer } from "./PreviewPlayer";
import { getWaveform } from "./api";

vi.mock("./api", async importOriginal => ({ ...await importOriginal<typeof import("./api")>(), getWaveform: vi.fn(async () => []) }));
const clips = [
  { id: 1, source_id: 10, in_frame: 0, out_frame: 90000, sort_order: 0 },
  { id: 2, source_id: 11, in_frame: 300, out_frame: 600, sort_order: 1 },
];
const sources = [
  { id: 10, fps: 30, status: "ready", duration_sec: 3000, proxy_path: "a", path: "", proxy480: "480" },
  { id: 11, fps: 30, status: "ready", duration_sec: 20, proxy_path: "b", path: "", proxy480: "480" },
];
const previewProps = { clips, sources, currentSec: 1, fps: 30, aspect: "16:9", onSeekSec: vi.fn(),
  transform: { tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false }, playing: false, onPlayingChange: vi.fn() };
const drawImage = vi.fn();
let imageRequests: string[];
let images: TestImage[];
class TestImage {
  complete = false; naturalWidth = 1000; naturalHeight = 1000;
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  set src(value: string) { imageRequests.push(value); images.push(this); }
}

beforeEach(() => {
  imageRequests = []; images = []; drawImage.mockClear();
  vi.stubGlobal("Image", TestImage);
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
    setTransform: vi.fn(), clearRect: vi.fn(), fillRect: vi.fn(), fillText: vi.fn(), measureText: () => ({ width: 10 }),
    beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), fill: vi.fn(), stroke: vi.fn(), strokeRect: vi.fn(), closePath: vi.fn(),
    drawImage, save: vi.fn(), restore: vi.fn(), rect: vi.fn(), clip: vi.fn(), setLineDash: vi.fn(),
  } as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLVideoElement.prototype, "play").mockResolvedValue(undefined);
  vi.spyOn(HTMLVideoElement.prototype, "pause").mockImplementation(() => {});
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.unstubAllGlobals(); vi.useRealTimers(); });

function pointer(canvas: HTMLCanvasElement, type: string, id: number, x: number, y = 50) {
  // jsdom 的 PointerEvent 支持随版本变化，显式定义指针字段。
  const event = new MouseEvent(type, { bubbles: true, clientX: x, clientY: y });
  Object.defineProperty(event, "pointerId", { value: id });
  fireEvent(canvas, event);
}

describe("F5 单指滚动态", () => {
  it("弱网在识别拖动前不移动中线，激活后反向回到阈值内仍跟手", () => {
    const change = vi.fn();
    const scroll = vi.fn();
    const view = render(<Timeline clips={clips} sources={sources} projectId={1} pxPerSecond={100} scrollSec={25}
      onScrubbingChange={change} onScroll={scroll} lowBandwidth />);
    const canvas = view.container.querySelector("canvas")!;
    pointer(canvas, "pointerdown", 1, 100);
    pointer(canvas, "pointermove", 1, 100);
    pointer(canvas, "pointermove", 1, 91);
    expect(change).not.toHaveBeenCalled();
    expect(scroll).not.toHaveBeenCalled();
    pointer(canvas, "pointermove", 1, 89);
    expect(change).toHaveBeenLastCalledWith(true);
    expect(scroll).toHaveBeenLastCalledWith(25.11);
    expect(change.mock.invocationCallOrder[0]).toBeLessThan(scroll.mock.invocationCallOrder[0]);
    pointer(canvas, "pointermove", 1, 104);
    expect(scroll).toHaveBeenLastCalledWith(24.96);
    pointer(canvas, "pointercancel", 1, 104);
    expect(change).toHaveBeenLastCalledWith(false, true);
    pointer(canvas, "pointerdown", 1, 100);
    pointer(canvas, "pointermove", 1, 109);
    pointer(canvas, "pointerup", 1, 109);
    expect(scroll).toHaveBeenCalledTimes(2);
  });

  it("常规网络保留小幅移动", () => {
    const change = vi.fn();
    const scroll = vi.fn();
    const view = render(<Timeline clips={clips} sources={sources} projectId={1} pxPerSecond={100} scrollSec={25}
      onScrubbingChange={change} onScroll={scroll} />);
    const canvas = view.container.querySelector("canvas")!;
    pointer(canvas, "pointerdown", 1, 100);
    pointer(canvas, "pointermove", 1, 91);
    pointer(canvas, "pointerup", 1, 91);
    expect(scroll).toHaveBeenCalledWith(25.09);
    expect(change).not.toHaveBeenCalled();
  });

  it("单指越过阈值后及双指缩放期间门控请求，释放和取消后重设基准", () => {
    const change = vi.fn();
    const view = render(<Timeline clips={clips} sources={sources} projectId={1} pxPerSecond={100} scrollSec={0} onScrubbingChange={change} />);
    const canvas = view.container.querySelector("canvas")!;
    pointer(canvas, "pointerdown", 1, 100);
    pointer(canvas, "pointermove", 1, 110);
    expect(change).not.toHaveBeenCalledWith(true);
    pointer(canvas, "pointermove", 1, 111);
    expect(change).toHaveBeenLastCalledWith(true);
    pointer(canvas, "pointerdown", 2, 200);
    expect(change).toHaveBeenLastCalledWith(true);
    pointer(canvas, "pointerup", 2, 200);
    expect(change).toHaveBeenLastCalledWith(false);
    change.mockClear();
    pointer(canvas, "pointermove", 1, 119);
    expect(change).not.toHaveBeenCalledWith(true);
    pointer(canvas, "pointermove", 1, 123);
    expect(change).toHaveBeenLastCalledWith(true);
    pointer(canvas, "pointercancel", 1, 123);
    expect(change).toHaveBeenLastCalledWith(false, true);
    pointer(canvas, "pointerdown", 1, 100);
    pointer(canvas, "pointermove", 1, 130);
    pointer(canvas, "lostpointercapture", 1, 130);
    expect(change).toHaveBeenLastCalledWith(false, true);
    pointer(canvas, "pointerdown", 1, 100);
    pointer(canvas, "pointermove", 1, 130);
    view.unmount();
    expect(change).toHaveBeenLastCalledWith(false, true);
  });
  it("长按拾起后的重排不会进入滚动态", () => {
    vi.useFakeTimers();
    const change = vi.fn();
    const view = render(<Timeline clips={clips} sources={sources} projectId={1} pxPerSecond={100} scrollSec={0} onReorder={vi.fn()} onScrubbingChange={change} />);
    const canvas = view.container.querySelector("canvas")!;
    pointer(canvas, "pointerdown", 1, 100);
    act(() => vi.advanceTimersByTime(501));
    pointer(canvas, "pointermove", 1, 130);
    expect(change).not.toHaveBeenCalledWith(true);
  });
});

describe("F5 缩略图内存门控", () => {
  it("M04 从按下到最后释放保持旧请求，异步解除外部门控后也只补最终视口", () => {
    vi.useFakeTimers();
    const loadWaveform = vi.mocked(getWaveform);
    loadWaveform.mockClear();
    const props = { clips, sources, projectId: 1, pxPerSecond: 900, scrollSec: 0, lowBandwidth: true };
    const view = render(<Timeline {...props} deferMediaRequests />);
    const canvas = view.container.querySelector("canvas")!;
    pointer(canvas, "pointerdown", 1, 100);
    // 模拟按住时预览 seeked 及后续绘制解除外部延迟。
    view.rerender(<Timeline {...props} />);
    act(() => vi.advanceTimersByTime(25));
    expect(loadWaveform).not.toHaveBeenCalled();
    expect(imageRequests).toHaveLength(0);
    pointer(canvas, "pointermove", 1, 150);
    pointer(canvas, "pointerdown", 2, 240);
    view.rerender(<Timeline {...props} scrollSec={1000} />);
    act(() => vi.advanceTimersByTime(25));
    pointer(canvas, "pointerup", 2, 240);
    pointer(canvas, "pointermove", 1, 70);
    view.rerender(<Timeline {...props} scrollSec={504} />);
    act(() => vi.advanceTimersByTime(25));
    expect(loadWaveform).not.toHaveBeenCalled();
    expect(imageRequests).toHaveLength(0);
    pointer(canvas, "pointerup", 1, 70);
    act(() => vi.advanceTimersByTime(25));
    expect(loadWaveform).toHaveBeenCalledTimes(2);
    expect(imageRequests.some(url => /\/frame-strip\/151$/.test(url))).toBe(true);
    expect(imageRequests.some(url => /\/frame-strip\/300$/.test(url))).toBe(false);
    expect(imageRequests.some(url => url.includes("strip_005"))).toBe(true);
  });

  it("冷波形在强滑期间不请求，松手后加载", () => {
    const loadWaveform = vi.mocked(getWaveform);
    loadWaveform.mockClear();
    const props = { clips, sources, projectId: 1, pxPerSecond: 100, scrollSec: 0 };
    const view = render(<Timeline {...props} deferMediaRequests />);
    expect(loadWaveform).not.toHaveBeenCalled();
    view.rerender(<Timeline {...props} />);
    expect(loadWaveform).toHaveBeenCalled();
  });
  it("冷缓存门控期间连探测图片也不请求，释放后恢复", () => {
    const props = { clips, sources, projectId: 1, pxPerSecond: 100, scrollSec: 500 };
    const view = render(<Timeline {...props} deferMediaRequests />);
    expect(imageRequests).toHaveLength(0);
    view.rerender(<Timeline {...props} />);
    expect(imageRequests.length).toBeGreaterThan(0);
  });
  it("未命中不创建图片，已有图片继续绘制，释放后只补最新视口", () => {
    const props = { clips, sources, projectId: 1, pxPerSecond: 100, scrollSec: 0 };
    const view = render(<Timeline {...props} />);
    act(() => images.slice().forEach(img => { img.complete = true; img.onload?.(); }));
    imageRequests.length = 0; drawImage.mockClear();
    view.rerender(<Timeline {...props} scrollSec={3} deferMediaRequests />);
    expect(imageRequests).toHaveLength(0);
    expect(drawImage.mock.calls.some(call => call[0] instanceof TestImage)).toBe(true);
    view.rerender(<Timeline {...props} scrollSec={500} deferMediaRequests />);
    view.rerender(<Timeline {...props} scrollSec={1000} deferMediaRequests />);
    expect(imageRequests).toHaveLength(0);
    view.rerender(<Timeline {...props} scrollSec={1000} />);
    expect(imageRequests.length).toBeGreaterThan(0);
    expect(imageRequests.some(url => url.includes("strip_005"))).toBe(false);
    expect(imageRequests.some(url => url.includes("strip_010"))).toBe(true);
  });
});

describe("F5 预览媒体门控", () => {
  it("跨片段切换填充模式时，强滑期间不增减视频或切换媒体地址", () => {
    const contain = render(<PreviewPlayer {...previewProps} fitMode="contain" lowBandwidth />);
    contain.rerender(<PreviewPlayer {...previewProps} fitMode="blur" lowBandwidth currentSec={3002} deferMediaRequests />);
    expect(contain.container.querySelectorAll("video")).toHaveLength(1);
    expect(contain.container.querySelector("video")?.getAttribute("src")).toBe("/files/proxy/10_480.mp4");
    contain.rerender(<PreviewPlayer {...previewProps} fitMode="blur" lowBandwidth currentSec={3002} />);
    expect(contain.container.querySelectorAll("video")).toHaveLength(2);
    expect([...contain.container.querySelectorAll("video")].every(video => video.getAttribute("src") === "/files/proxy/11_480.mp4")).toBe(true);
    contain.unmount();

    const blur = render(<PreviewPlayer {...previewProps} fitMode="blur" lowBandwidth />);
    blur.rerender(<PreviewPlayer {...previewProps} fitMode="contain" lowBandwidth currentSec={3002} deferMediaRequests />);
    expect(blur.container.querySelectorAll("video")).toHaveLength(2);
    expect([...blur.container.querySelectorAll("video")].every(video => video.getAttribute("src") === "/files/proxy/10_480.mp4")).toBe(true);
    blur.rerender(<PreviewPlayer {...previewProps} fitMode="contain" lowBandwidth currentSec={3002} />);
    expect(blur.container.querySelectorAll("video")).toHaveLength(1);
    expect(blur.container.querySelector("video")?.getAttribute("src")).toBe("/files/proxy/11_480.mp4");
  });
  it("已加载视频切换720/480代理后按新 metadata 定位续播，门控期间不换档", () => {
    const view = render(<PreviewPlayer {...previewProps} lowBandwidth={false} currentSec={4} playing />);
    const video = view.container.querySelector("video")!;
    act(() => fireEvent.loadedMetadata(video));
    expect(video.currentTime).toBe(4);
    const play = vi.spyOn(video, "play");
    play.mockClear();
    video.currentTime = 0;
    view.rerender(<PreviewPlayer {...previewProps} lowBandwidth currentSec={5} playing />);
    expect(video.getAttribute("src")).toBe("/files/proxy/10_480.mp4");
    act(() => fireEvent.loadedMetadata(video));
    expect(video.currentTime).toBe(5);
    expect(play).toHaveBeenCalled();

    view.rerender(<PreviewPlayer {...previewProps} lowBandwidth={false} currentSec={5} />);
    expect(video.getAttribute("src")).toBe("/files/proxy/10.mp4");
    view.rerender(<PreviewPlayer {...previewProps} lowBandwidth currentSec={6} deferMediaRequests />);
    expect(video.getAttribute("src")).toBe("/files/proxy/10.mp4");
    view.rerender(<PreviewPlayer {...previewProps} lowBandwidth currentSec={6} />);
    expect(video.getAttribute("src")).toBe("/files/proxy/10_480.mp4");
  });
  it("换档时 metadata 已就绪且不再派发事件，仍定位当前帧", () => {
    const pending = new Map<number, FrameRequestCallback>();
    let sequence = 0;
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => { pending.set(++sequence, callback); return sequence; });
    vi.stubGlobal("cancelAnimationFrame", (id: number) => pending.delete(id));
    const view = render(<PreviewPlayer {...previewProps} currentSec={4} lowBandwidth={false} />);
    const video = view.container.querySelector("video")!;
    act(() => fireEvent.loadedMetadata(video));
    expect(video.currentTime).toBe(4);
    pending.clear();
    video.currentTime = 0;
    vi.spyOn(video, "readyState", "get").mockReturnValue(1);
    view.rerender(<PreviewPlayer {...previewProps} currentSec={4} lowBandwidth />);
    expect(video.getAttribute("src")).toBe("/files/proxy/10_480.mp4");
    expect(video.currentTime).toBe(4);
  });
  it("冻结源与两层视频定位，metadata和旧rAF不可穿透，松手补最新，快速再拖不执行旧任务", () => {
    const pending = new Map<number, FrameRequestCallback>();
    let sequence = 0;
    vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => { pending.set(++sequence, cb); return sequence; });
    vi.stubGlobal("cancelAnimationFrame", (id: number) => pending.delete(id));
    const view = render(<PreviewPlayer {...previewProps} fitMode="blur" lowBandwidth />);
    const videos = [...view.container.querySelectorAll("video")];
    const writes = videos.map(video => vi.spyOn(video, "currentTime", "set"));
    const oldCallbacks = [...pending.values()];
    view.rerender(<PreviewPlayer {...previewProps} fitMode="blur" lowBandwidth currentSec={3002} deferMediaRequests />);
    expect(videos.every(video => video.getAttribute("src") === "/files/proxy/10_480.mp4")).toBe(true);
    act(() => { videos.forEach(video => fireEvent.loadedMetadata(video)); oldCallbacks.forEach(cb => cb(0)); });
    expect(writes.every(write => write.mock.calls.length === 0)).toBe(true);
    expect(pending.size).toBe(0);
    view.rerender(<PreviewPlayer {...previewProps} fitMode="blur" lowBandwidth currentSec={3004} />);
    expect(videos.every(video => video.getAttribute("src") === "/files/proxy/11_480.mp4")).toBe(true);
    act(() => { videos.forEach(video => fireEvent.loadedMetadata(video)); [...pending.values()].forEach(cb => cb(0)); pending.clear(); });
    expect(videos.every(video => video.currentTime === 14)).toBe(true);
    writes.forEach(write => write.mockClear());
    act(() => oldCallbacks.forEach(cb => cb(0)));
    expect(writes.every(write => write.mock.calls.length === 0)).toBe(true);
    writes.forEach(write => write.mockClear());
    view.rerender(<PreviewPlayer {...previewProps} fitMode="blur" lowBandwidth currentSec={3005} />);
    const previous = [...pending.values()];
    view.rerender(<PreviewPlayer {...previewProps} fitMode="blur" lowBandwidth currentSec={2} deferMediaRequests />);
    act(() => previous.forEach(cb => cb(0)));
    expect(writes.every(write => write.mock.calls.length === 0)).toBe(true);
    view.unmount();
    expect(pending.size).toBe(0);
  });
  it("弱网普通逐帧定位与播放不会被手势门控误抑制", () => {
    const view = render(<PreviewPlayer {...previewProps} lowBandwidth />);
    const video = view.container.querySelector("video")!;
    act(() => fireEvent.loadedMetadata(video));
    fireEvent.click(view.getByRole("button", { name: "下一帧" }));
    expect(previewProps.onSeekSec).toHaveBeenCalled();
    view.rerender(<PreviewPlayer {...previewProps} lowBandwidth currentSec={3002} playing deferMediaRequests />);
    expect(video.getAttribute("src")).toBe("/files/proxy/11_480.mp4");
    act(() => fireEvent.loadedMetadata(video));
    expect(video.currentTime).toBe(12);
    expect(HTMLVideoElement.prototype.play).toHaveBeenCalled();
  });
});

it("弱网缩放最后一指丢失捕获时恢复素材请求且忽略重复结束事件", () => {
  vi.useFakeTimers();
  const loadWaveform = vi.mocked(getWaveform);
  loadWaveform.mockClear();
  const props = { clips, sources, projectId: 1, pxPerSecond: 900, scrollSec: 504, lowBandwidth: true };
  const view = render(<Timeline {...props} deferMediaRequests />);
  const canvas = view.container.querySelector("canvas")!;
  pointer(canvas, "pointerdown", 1, 100);
  pointer(canvas, "pointerdown", 2, 230);
  pointer(canvas, "pointerup", 2, 230);
  view.rerender(<Timeline {...props} />);
  act(() => vi.advanceTimersByTime(25));
  expect(loadWaveform).not.toHaveBeenCalled();
  expect(imageRequests).toHaveLength(0);
  pointer(canvas, "lostpointercapture", 1, 100);
  act(() => vi.advanceTimersByTime(25));
  expect(loadWaveform).toHaveBeenCalledTimes(2);
  expect(imageRequests.some(url => url.includes("strip_005"))).toBe(true);
  const requests = imageRequests.length;
  pointer(canvas, "pointercancel", 1, 100);
  act(() => vi.advanceTimersByTime(25));
  expect(imageRequests).toHaveLength(requests);
});
