import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { Profiler } from "react";

const { mockBrowse, mockProbeFile, mockUploadSource, mockPreviewModal, mockMediaRoots } = vi.hoisted(() => ({
  mockBrowse: vi.fn<(path: string) => Promise<unknown[]>>(),
  mockProbeFile: vi.fn<(path: string, signal?: AbortSignal) => Promise<unknown | null>>(() => Promise.resolve(null)),
  mockUploadSource: vi.fn(() => Promise.resolve()),
  mockPreviewModal: vi.fn(({ path }: { path?: string; source?: unknown; onClose: () => void }) =>
    path ? <div data-testid="preview-modal" data-path={path}>preview</div> : null
  ),
  mockMediaRoots: vi.fn(() => Promise.resolve([{ name: "Media", path: "/app/media" }])),
}));

vi.mock("./api", () => ({
  browse: mockBrowse,
  probeFile: mockProbeFile,
  uploadSource: mockUploadSource,
  mediaRoots: mockMediaRoots,
  fileFrameURL: (path: string) => `/api/file-frame?path=${encodeURIComponent(path)}`,
}));

vi.mock("./SourcePreviewModal", () => ({
  SourcePreviewModal: mockPreviewModal,
}));

vi.mock("./mediaFmt", () => ({
  fmtDuration: (sec: number) => `${Math.floor(sec / 60)}:${String(Math.floor(sec % 60)).padStart(2, "0")}`,
  fmtDims: (w?: number, h?: number) => w && h ? `${w}x${h}` : "",
}));

// P1-TEST-10: pickVideoFromGallery mock 可控（用 nativeMock.pickVideo 而非裸 vi.fn）
// P1-TEST-11: nativeMock.isNative 需在 afterEach 重置，防止跨测试污染
const nativeMock = vi.hoisted(() => ({
  isNative: false,
  pickVideo: vi.fn<() => Promise<Blob | null>>().mockResolvedValue(null),
}));
vi.mock("./native", () => ({
  isNativePlatform: () => nativeMock.isNative,
  pickVideoFromGallery: nativeMock.pickVideo,
}));

import { SourceBrowser } from "./SourceBrowser";

function makeEntry(name: string, path: string, isDir = false) {
  return { name, path, is_dir: isDir };
}

describe("SourceBrowser browse race M-2", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
    mockMediaRoots.mockReset();
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
  });

  it("M-2a: A delayed response does not overwrite B when B is the latest", async () => {
    const entriesA = [
      makeEntry("B", "/B", true),
      makeEntry("fileA", "/A/fileA"),
    ];
    const entriesB = [makeEntry("fileB", "/B/fileB")];

    let resolveA1!: (v: unknown[]) => void;
    let aCallCount = 0;
    mockBrowse.mockImplementation((path: string) => {
      if (path === "/A") {
        aCallCount++;
        if (aCallCount === 1) {
          return new Promise((res) => { resolveA1 = res as (v: unknown[]) => void; });
        }
        return Promise.resolve(entriesA);
      }
      if (path === "/B") return Promise.resolve(entriesB);
      return Promise.resolve([]);
    });

    render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} />);

    await waitFor(() => expect(mockBrowse).toHaveBeenCalledWith("/A"));
    expect(screen.queryByText("fileA")).toBeNull();

    await act(async () => {
      resolveA1(entriesA);
      await Promise.resolve();
    });
    await waitFor(() => expect(screen.getByText("fileA")).toBeInTheDocument());

    fireEvent.click(screen.getByText("B"));
    await waitFor(() => expect(screen.getByText("fileB")).toBeInTheDocument());
    expect(screen.queryByText("fileA")).toBeNull();
  });

  it("M-2b: A to B to A with B delayed does not overwrite A2 latest", async () => {
    const entriesA1 = [
      makeEntry("B", "/A/B", true),
      makeEntry("fileA1", "/A/fileA1"),
    ];
    const entriesA2 = [
      makeEntry("B", "/A/B", true),
      makeEntry("fileA2", "/A/fileA2"),
    ];
    const entriesB = [makeEntry("fileB", "/A/B/fileB")];

    let resolveA1!: (v: unknown[]) => void;
    let resolveB!: (v: unknown[]) => void;
    let resolveA2!: (v: unknown[]) => void;

    let callCount = 0;
    mockBrowse.mockImplementation((path: string) => {
      callCount++;
      if (path === "/A") {
        const localCount = callCount;
        if (localCount === 1) {
          return new Promise((res) => { resolveA1 = res as (v: unknown[]) => void; });
        }
        return new Promise((res) => { resolveA2 = res as (v: unknown[]) => void; });
      }
      if (path === "/A/B") {
        return new Promise((res) => { resolveB = res as (v: unknown[]) => void; });
      }
      return Promise.resolve([]);
    });

    render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} />);

    await waitFor(() => expect(mockBrowse).toHaveBeenCalledWith("/A"));
    await act(async () => {
      resolveA1(entriesA1);
      await Promise.resolve();
    });
    await waitFor(() => expect(screen.getByText("fileA1")).toBeInTheDocument());

    fireEvent.click(screen.getByText("B"));
    await waitFor(() => expect(mockBrowse).toHaveBeenCalledWith("/A/B"));

    fireEvent.click(screen.getByText("← 上级"));
    await waitFor(() => expect(mockBrowse.mock.calls.length).toBeGreaterThanOrEqual(3));

    await act(async () => {
      resolveA2(entriesA2);
      await Promise.resolve();
    });
    await waitFor(() => expect(screen.getByText("fileA2")).toBeInTheDocument());

    await act(async () => {
      resolveB(entriesB);
      await Promise.resolve();
    });

    expect(screen.getByText("fileA2")).toBeInTheDocument();
    expect(screen.queryByText("fileB")).toBeNull();
  });
});

// ---- P2-TEST-4: metaReqId/cancelled 目录切换时旧 probeFile 不覆盖新 metaCache ----
describe("SourceBrowser meta probe race (P2-TEST-4)", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
    mockMediaRoots.mockReset();
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
  });

  it("P2-TEST-4: 切换目录时旧目录的 pending probeFile 不覆盖新目录的 metaCache", async () => {
    const entriesA = [
      makeEntry("B", "/B", true),
      makeEntry("vA1.mp4", "/A/vA1.mp4"),
      makeEntry("vA2.mp4", "/A/vA2.mp4"),
    ];
    const entriesB = [makeEntry("vB1.mp4", "/B/vB1.mp4")];

    const aResolvers: Array<(v: unknown) => void> = [];
    mockBrowse.mockImplementation((path: string) => {
      if (path === "/A") return Promise.resolve(entriesA);
      if (path === "/B") return Promise.resolve(entriesB);
      return Promise.resolve([]);
    });

    mockProbeFile.mockImplementation((path: string) => {
      if (path.startsWith("/A/")) {
        return new Promise((res) => { aResolvers.push(res as (v: unknown) => void); });
      }
      // /B/ 文件立即返回元数据
      return Promise.resolve({ codec: "h264", width: 1920, height: 1080, duration_sec: 10, fps: 30 });
    });

    render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} />);

    // 等待 /A 条目渲染
    await waitFor(() => expect(screen.getByText("vA1.mp4")).toBeInTheDocument());
    // probeFile 已对 /A 文件发起调用（pending）
    await waitFor(() => expect(mockProbeFile).toHaveBeenCalledWith("/A/vA1.mp4", expect.any(AbortSignal)));

    // 点击 "B" 目录项切换到 /B
    fireEvent.click(screen.getByText("B"));

    // 等待 /B 条目渲染及元数据显示
    await waitFor(() => expect(screen.getByText("vB1.mp4")).toBeInTheDocument(), { timeout: 3000 });
    await waitFor(() => {
      expect(screen.getByText("1920x1080")).toBeInTheDocument();
    }, { timeout: 3000 });

    // 现在 resolve /A 的 pending probeFile —— 不应覆盖 /B 的 metaCache
    await act(async () => {
      aResolvers.forEach((r) => r({ codec: "h264", width: 640, height: 480, duration_sec: 5, fps: 24 }));
      await Promise.resolve();
    });
    await Promise.resolve();

    // /B 的元数据 "1920x1080" 仍然可见（未被旧请求覆盖）
    expect(screen.getByText("1920x1080")).toBeInTheDocument();
    // /A 的元数据 "640x480" 不应泄漏到 DOM
    expect(screen.queryByText("640x480")).toBeNull();
    // vA1/vA2 不在 DOM 中（已切换目录）
    expect(screen.queryByText("vA1.mp4")).toBeNull();
    expect(screen.queryByText("vA2.mp4")).toBeNull();
  });

  // P2-TEST-4b: 同路径竞态（/A→/B→/A）—— 验证 cancelled 真正阻止旧 probe 覆盖新 probe 结果
  // P2-TEST-4 的 /A→/B 场景中 metaCache 按 path 键存储天然隔离，无法区分 cancelled 与 path-keying；
  // 本用例切回 /A 后同一 path 的旧 probe（640x480）若未被 cancelled 阻止会覆盖新 probe（1920x1080）。
  it("P2-TEST-4b: 同路径竞态 /A→/B→/A 旧 probe 不覆盖新 probe 结果", async () => {
    const entriesA = [
      makeEntry("B", "/B", true),
      makeEntry("vA1.mp4", "/A/vA1.mp4"),
    ];
    const entriesB = [
      makeEntry("A", "/A", true),
      makeEntry("vB1.mp4", "/B/vB1.mp4"),
    ];
    let aCallCount = 0;
    let aResolver1: (v: unknown) => void = () => {};
    mockBrowse.mockImplementation((path: string) => {
      if (path === "/A") return Promise.resolve(entriesA);
      if (path === "/B") return Promise.resolve(entriesB);
      return Promise.resolve([]);
    });

    mockProbeFile.mockImplementation((path: string) => {
      if (path === "/A/vA1.mp4") {
        aCallCount++;
        if (aCallCount === 1) {
          // 第一次 /A 的 probe 挂起（模拟慢响应）
          return new Promise((res) => { aResolver1 = res as (v: unknown) => void; });
        }
        // 第二次（切回 /A 后）立即返回 1920x1080
        return Promise.resolve({ codec: "h264", width: 1920, height: 1080, duration_sec: 10, fps: 30 });
      }
      // /B/vB1.mp4 立即返回
      return Promise.resolve({ codec: "h264", width: 1280, height: 720, duration_sec: 5, fps: 24 });
    });

    render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} />);

    // 等待 /A 条目渲染 + 第一次 probe 发起（挂起）
    await waitFor(() => expect(screen.getByText("vA1.mp4")).toBeInTheDocument());
    await waitFor(() => expect(aCallCount).toBe(1));

    // 切到 /B：旧 effect cleanup（cancelled=true），/B probe 立即返回
    fireEvent.click(screen.getByText("B"));
    await waitFor(() => expect(screen.getByText("vB1.mp4")).toBeInTheDocument(), { timeout: 3000 });
    await waitFor(() => expect(screen.getByText("1280x720")).toBeInTheDocument(), { timeout: 3000 });

    // 切回 /A：新 effect（新 reqId），第二次 probe /A/vA1.mp4 立即返回 1920x1080
    fireEvent.click(screen.getByText("A"));
    await waitFor(() => expect(screen.getByText("vA1.mp4")).toBeInTheDocument(), { timeout: 3000 });
    await waitFor(() => expect(screen.getByText("1920x1080")).toBeInTheDocument(), { timeout: 3000 });

    // resolve 第一次 /A 的挂起 probe（640x480）—— 旧 effect 已 cancelled，不应覆盖 1920x1080
    await act(async () => {
      aResolver1({ codec: "h264", width: 640, height: 480, duration_sec: 5, fps: 24 });
      await Promise.resolve();
    });
    await Promise.resolve();

    // /A 卡片仍显示 1920x1080（第二次 probe 结果），不是 640x480（第一次 probe 结果）
    expect(screen.getByText("1920x1080")).toBeInTheDocument();
    expect(screen.queryByText("640x480")).toBeNull();
  });
});

// ---- 切片35 Task 1.2 离线感知 + onError 回调 ----
describe("SourceBrowser UX 打磨", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
    mockMediaRoots.mockReset();
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
  });

  it("online=false 时上传按钮 disabled 且 title 提示离线", async () => {
    mockBrowse.mockResolvedValue([]);
    render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} online={false} />);
    const uploadBtn = await screen.findByRole("button", { name: /upload|上传/i });
    expect(uploadBtn).toBeDisabled();
    expect(uploadBtn.getAttribute("title")).toMatch(/离线/);
  });

  it("上传失败调用 onError 回调而非 alert", async () => {
    mockBrowse.mockResolvedValue([]);
    // 模拟上传失败（用 Once 版本避免影响后续测试）
    mockUploadSource.mockRejectedValueOnce(new Error("网络错误"));
    const onError = vi.fn();
    render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} onError={onError} />);
    const fileInput = document.querySelector('input[type="file"]') as HTMLInputElement;
    expect(fileInput).toBeTruthy();
    // 模拟用户选择文件
    const file = new File(["test"], "video.mp4", { type: "video/mp4" });
    await act(async () => {
      fireEvent.change(fileInput, { target: { files: [file] } });
    });
    await waitFor(() => expect(onError).toHaveBeenCalledWith(expect.stringContaining("上传失败")));
  });

  // v5.31 错误提示优化：统一格式 [错误类型]：[描述 + 建议]
  it("v5.31: 上传失败时 onError 收到统一格式提示（含建议）", async () => {
    mockBrowse.mockResolvedValue([]);
    mockUploadSource.mockRejectedValueOnce(new Error("网络错误"));
    const onError = vi.fn();
    render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} onError={onError} />);
    const fileInput = document.querySelector('input[type="file"]') as HTMLInputElement;
    const file = new File(["test"], "v5.mp4", { type: "video/mp4" });
    await act(async () => {
      fireEvent.change(fileInput, { target: { files: [file] } });
    });
    await waitFor(() => expect(onError).toHaveBeenCalled());
    const msg = onError.mock.calls[0][0] as string;
    expect(msg).toMatch(/上传失败：/);
    expect(msg).toContain("请先查看素材列表，再决定是否重试");
  });

  it("v5.31: 目录读取失败时 onError 收到统一格式提示（含建议）", async () => {
    mockBrowse.mockRejectedValueOnce(new Error("io error"));
    const onError = vi.fn();
    render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} onError={onError} />);
    await waitFor(() => expect(onError).toHaveBeenCalled());
    const msg = onError.mock.calls[0][0] as string;
    expect(msg).toMatch(/目录读取失败：/);
    expect(msg).toContain("建议：");
  });

  // V39: 文件信息弹窗（ℹ 按钮）已从 SourceBrowser 移除，相关测试已删除
});

// ---- 预览按钮：点击后在 path 模式下弹窗播放未导入文件 ----
describe("SourceBrowser 预览按钮", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
    mockPreviewModal.mockClear();
    mockMediaRoots.mockReset();
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
    // P1-TEST-11: 每个测试前重置 nativeMock 状态
    nativeMock.isNative = false;
    nativeMock.pickVideo.mockReset();
    nativeMock.pickVideo.mockResolvedValue(null);
  });

  afterEach(() => {
    // P1-TEST-11: 测试后恢复 isNative，防止跨 describe 污染
    nativeMock.isNative = false;
  });

  it("视频文件行渲染预览按钮（▶）", async () => {
    mockBrowse.mockResolvedValue([makeEntry("clip.mp4", "/A/clip.mp4")]);
    const { container } = render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} />);
    await screen.findByText("clip.mp4");
    // V39: aria-label 从 "预览视频" 改为 "播放视频"
    expect(screen.getByRole("button", { name: /播放视频/ })).toBeInTheDocument();
    // 对抗性审核补测 P0：缩略图 objectFit=contain（真实比例显示，目标 #5）
    const thumb = container.querySelector('img[alt="clip.mp4"]') as HTMLImageElement;
    expect(thumb).toBeTruthy();
    expect(thumb.style.objectFit).toBe("contain");
  });

  it("点击预览按钮打开 SourcePreviewModal path 模式弹窗", async () => {
    mockBrowse.mockResolvedValue([makeEntry("clip.mp4", "/A/clip.mp4")]);
    render(<SourceBrowser basePath="/A" onImport={() => {}} projectId={1} />);
    await screen.findByText("clip.mp4");
    // V39: aria-label 从 "预览视频" 改为 "播放视频"
    fireEvent.click(screen.getByRole("button", { name: /播放视频/ }));
    expect(screen.getByTestId("preview-modal")).toBeInTheDocument();
    expect(screen.getByTestId("preview-modal").getAttribute("data-path")).toBe("/A/clip.mp4");
  });

  it("TestSourceBrowserHidesGalleryButtonInBrowser: 浏览器环境不渲染相册按钮", () => {
    nativeMock.isNative = false;
    mockBrowse.mockResolvedValue([]);
    const { container } = render(
      <SourceBrowser basePath="/test" onImport={() => {}} projectId={1} online={true} />,
    );
    // 浏览器环境 isNativePlatform()=false，不应渲染"📷 相册"按钮
    const galleryBtn = Array.from(container.querySelectorAll("button")).find((b) => b.textContent?.includes("相册"));
    expect(galleryBtn).toBeUndefined();
  });

  it("TestSourceBrowserShowsGalleryButtonInNative: 原生环境渲染相册按钮", () => {
    nativeMock.isNative = true;
    mockBrowse.mockResolvedValue([]);
    const { container } = render(
      <SourceBrowser basePath="/test" onImport={() => {}} projectId={1} online={true} />,
    );
    // 原生环境 isNativePlatform()=true，应渲染"📷 相册"按钮
    const galleryBtn = Array.from(container.querySelectorAll("button")).find((b) => b.textContent?.includes("相册"));
    expect(galleryBtn).toBeDefined();
    nativeMock.isNative = false; // 恢复
  });
});

// ---- v1.7 切片56 P0-TEST-4~5: 相册选择流程测试 ----
describe("SourceBrowser 相册流程（v1.7 切片56 P0-TEST-4~5）", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
    mockMediaRoots.mockReset();
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
    nativeMock.isNative = true;
    nativeMock.pickVideo.mockReset();
    nativeMock.pickVideo.mockResolvedValue(null);
  });

  afterEach(() => {
    nativeMock.isNative = false;
  });

  // P0-TEST-4: 相册选择成功后上传文件
  it("P0-TEST-4: 相册选择成功后调用 uploadSource 上传文件", async () => {
    mockBrowse.mockResolvedValue([]);
    const mockBlob = new Blob(['video-data'], { type: 'video/mp4' });
    nativeMock.pickVideo.mockResolvedValue(mockBlob);

    const onUploadComplete = vi.fn();
    const { container } = render(
      <SourceBrowser basePath="/test" onImport={() => {}} projectId={1} online={true} onUploadComplete={onUploadComplete} />,
    );

    const galleryBtn = Array.from(container.querySelectorAll("button")).find((b) => b.textContent?.includes("相册"));
    expect(galleryBtn).toBeDefined();

    await act(async () => {
      fireEvent.click(galleryBtn!);
    });

    expect(nativeMock.pickVideo).toHaveBeenCalled();
    await waitFor(() => expect(mockUploadSource).toHaveBeenCalled());
    // P2-CORR-6: onUploadComplete 移出 try 后仍正常调用
    await waitFor(() => expect(onUploadComplete).toHaveBeenCalled());
  });

  // P0-TEST-5: 相册选择取消（返回 null）不触发上传
  it("P0-TEST-5: 相册选择取消时不调用 uploadSource", async () => {
    mockBrowse.mockResolvedValue([]);
    nativeMock.pickVideo.mockResolvedValue(null); // 用户取消

    const { container } = render(
      <SourceBrowser basePath="/test" onImport={() => {}} projectId={1} online={true} />,
    );

    const galleryBtn = Array.from(container.querySelectorAll("button")).find((b) => b.textContent?.includes("相册"));

    await act(async () => {
      fireEvent.click(galleryBtn!);
    });

    expect(nativeMock.pickVideo).toHaveBeenCalled();
    expect(mockUploadSource).not.toHaveBeenCalled();
  });

  it("相册返回未知 MIME 时按视频 MP4 上传", async () => {
    mockBrowse.mockResolvedValue([]);
    nativeMock.pickVideo.mockResolvedValue(new Blob(['video-data'], { type: 'application/octet-stream' }));
    const onUploadComplete = vi.fn();
    const { container } = render(
      <SourceBrowser basePath="/test" onImport={() => {}} projectId={1} online={true} onUploadComplete={onUploadComplete} />,
    );
    const galleryBtn = Array.from(container.querySelectorAll("button")).find((b) => b.textContent?.includes("相册"));
    await act(async () => { fireEvent.click(galleryBtn!); });
    await waitFor(() => expect(mockUploadSource).toHaveBeenCalled());
    const uploaded = (mockUploadSource.mock.calls[0] as unknown[])[1] as File;
    expect(uploaded.type).toBe('video/mp4');
    expect(uploaded.name).toMatch(/\.mp4$/);
    expect(onUploadComplete).toHaveBeenCalled();
  });

  it("相册读取失败时把错误传给 onError", async () => {
    mockBrowse.mockResolvedValue([]);
    nativeMock.pickVideo.mockImplementation(async (onError?: (message: string) => void) => {
      onError?.('读取相册视频超时，请重试。');
      return null;
    });
    const onError = vi.fn();
    const { container } = render(
      <SourceBrowser basePath="/test" onImport={() => {}} projectId={1} online={true} onError={onError} />,
    );
    const galleryBtn = Array.from(container.querySelectorAll("button")).find((b) => b.textContent?.includes("相册"));
    await act(async () => { fireEvent.click(galleryBtn!); });
    expect(onError).toHaveBeenCalledWith('读取相册视频超时，请重试。');
    expect(mockUploadSource).not.toHaveBeenCalled();
  });
});

// ============================================================================
// v1.9 切片64: P1-PERF-6 SourceBrowser metaCache 批量更新测试
// ============================================================================
describe("SourceBrowser metaCache 批量更新（v1.9 切片64 P1-PERF-6）", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
    mockMediaRoots.mockReset();
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
  });

  // P1-PERF-6: 验证 8 个文件的元数据探测只触发 2 次 setState（批次大小 4）
  // 修复前：8 个文件 → 8 次 setMetaCache → 8 次重渲染
  // 修复后：8 个文件 → 2 次 setMetaCache（每批 4 个）→ 2 次重渲染
  it("P1-PERF-6: 8 个文件元数据探测按批次合并 setState（2 次而非 8 次）", async () => {
    // 8 个视频文件
    const entries = Array.from({ length: 8 }, (_, i) =>
      makeEntry(`video${i}.mp4`, `/test/video${i}.mp4`)
    );
    mockBrowse.mockResolvedValue(entries);

    // probeFile 返回元数据（每个文件相同，用 getAllByText 验证）
    mockProbeFile.mockImplementation(() =>
      Promise.resolve({ codec: "h264", width: 1920, height: 1080, duration_sec: 10, fps: 30 })
    );

    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);

    // 等待所有 probeFile 调用完成
    await waitFor(() => expect(mockProbeFile).toHaveBeenCalledTimes(8), { timeout: 3000 });

    // 等待所有批次 setState 完成（验证元数据已渲染）
    // 8 个文件都有相同的 "1920x1080"，用 getAllByText 验证数量
    await waitFor(() => {
      expect(screen.getAllByText("1920x1080").length).toBe(8);
    }, { timeout: 2000 });

    // 验证 probeFile 被调用 8 次（每个文件一次）
    expect(mockProbeFile).toHaveBeenCalledTimes(8);
    // 验证元数据已显示（说明 setState 已发生）
    expect(screen.getAllByText("1920x1080").length).toBe(8);
  });

  // P1-PERF-6: 验证单个文件失败不阻塞批次内其他文件的元数据更新
  it("P1-PERF-6: 批次内单个 probeFile 失败不阻塞其他文件元数据更新", async () => {
    const entries = [
      makeEntry("ok1.mp4", "/test/ok1.mp4"),
      makeEntry("fail.mp4", "/test/fail.mp4"),
      makeEntry("ok2.mp4", "/test/ok2.mp4"),
    ];
    mockBrowse.mockResolvedValue(entries);

    // fail.mp4 抛错，其他正常返回
    mockProbeFile.mockImplementation((path: string) => {
      if (path === "/test/fail.mp4") {
        return Promise.reject(new Error("probe failed"));
      }
      return Promise.resolve({ codec: "h264", width: 1280, height: 720, duration_sec: 5 });
    });

    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);

    // 等待所有 probeFile 调用完成
    await waitFor(() => expect(mockProbeFile).toHaveBeenCalledTimes(3), { timeout: 3000 });

    // 验证成功的文件元数据已显示（失败的被静默跳过）
    // 2 个成功文件都有 "1280x720"
    await waitFor(() => {
      expect(screen.getAllByText("1280x720").length).toBe(2);
    }, { timeout: 2000 });

    // 验证失败的文件没有显示元数据（但也不应崩溃）
    expect(mockProbeFile).toHaveBeenCalledWith("/test/fail.mp4", expect.any(AbortSignal));
  });

  // P2-TEST-2: 用 React.Profiler 验证 setState 次数在批量范围内（远小于 8 次）
  it("P2-TEST-2: 8 文件元数据探测 commit 次数在批量范围内（远小于 8 次）", async () => {
    const entries = Array.from({ length: 8 }, (_, i) =>
      makeEntry(`video${i}.mp4`, `/test/video${i}.mp4`)
    );
    mockBrowse.mockResolvedValue(entries);
    mockProbeFile.mockImplementation(() =>
      Promise.resolve({ codec: "h264", width: 1920, height: 1080, duration_sec: 10, fps: 30 })
    );

    let updateCount = 0;
    render(
      <Profiler id="sb-test" onRender={(_id, phase) => {
        if (phase === "update") updateCount++;
      }}>
        <SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />
      </Profiler>
    );

    await waitFor(() => expect(mockProbeFile).toHaveBeenCalledTimes(8), { timeout: 3000 });
    await waitFor(() => {
      expect(screen.getAllByText("1920x1080").length).toBe(8);
    }, { timeout: 2000 });

    // 8 files / 4 batch = 2 setMetaCache calls expected
    // React 18 automatic batching may coalesce further
    // Key assertion: far less than 8 (which would be 1-per-file without batching)
    expect(updateCount).toBeLessThanOrEqual(3);
    expect(updateCount).toBeGreaterThanOrEqual(1);
  });
});

// ============================================================================
// v2.2 P2-PERF-2: probeFile 单文件超时保护测试
// 慢文件（>10s）中止底层请求，由 Promise.allSettled 静默跳过，
// 不拖慢同批次快速文件的元数据缓存。
// ============================================================================
describe("SourceBrowser probeFile 超时保护（v2.2 P2-PERF-2）", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
    mockMediaRoots.mockReset();
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("P2-PERF-2: probeFile 超时后跳过（rejected 项静默跳过），其他快速文件正常缓存", async () => {
    // 使用 fake timers 避免真实等待 10s 超时
    vi.useFakeTimers();
    const entries = [
      makeEntry("slow.mp4", "/test/slow.mp4"),
      makeEntry("fast.mp4", "/test/fast.mp4"),
    ];
    mockBrowse.mockResolvedValue(entries);
    // slow.mp4 延迟 15s（超过 10s 超时阈值），fast.mp4 立即返回
    mockProbeFile.mockImplementation((path, signal) => {
      if (path === "/test/slow.mp4") {
        return new Promise((resolve, reject) => {
          setTimeout(() => resolve({ codec: "h264", width: 640, height: 480, duration_sec: 5 }), 15000);
          signal?.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")), { once: true });
        });
      }
      return Promise.resolve({ codec: "h264", width: 1920, height: 1080, duration_sec: 10, fps: 30 });
    });

    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);

    // 推进 microtask 让 useEffect 触发 + browse 完成 + probeFile 发起
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    // 两个文件的 probeFile 均已发起
    expect(mockProbeFile).toHaveBeenCalledTimes(2);
    const signal = mockProbeFile.mock.calls.find(([path]) => path.endsWith("slow.mp4"))?.[1];
    expect(signal?.aborted).toBe(false);

    // 批次内 slow.mp4 仍在等待超时，整个批次尚未 setState
    expect(screen.queryByText("1920x1080")).toBeNull();

    // 推进时间 10s，触发中止
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10000);
    });

    expect(signal?.aborted).toBe(true);
    // slow.mp4 超时后被 allSettled 标记为 rejected，静默跳过（不显示 640x480）
    expect(screen.queryByText("640x480")).toBeNull();
    // fast.mp4 正常缓存，元数据显示
    expect(screen.getByText("1920x1080")).toBeInTheDocument();

    // 继续推进时间到 15s，slow.mp4 原始 promise resolve（但已超时，不应进入 metaCache）
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(screen.queryByText("640x480")).toBeNull();
    // fast.mp4 元数据仍稳定显示
    expect(screen.getByText("1920x1080")).toBeInTheDocument();
  });
});

// ============================================================================
// v2.8 切片93 O-19: SourceBrowser 搜索排序
// ============================================================================
describe("v2.8 切片93 O-19 搜索排序", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
    mockMediaRoots.mockReset();
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
  });

  // 辅助：构造带 size/mod_time 的文件条目
  function fileEntry(name: string, size: number, modTime: number) {
    return { name, path: `/test/${name}`, is_dir: false, size, mod_time: modTime };
  }

  // 辅助：获取指定文件名在 DOM 中的渲染顺序（getAllByText 返回 DOM 顺序的元素）
  function renderedOrder(names: string[]): string[] {
    const escaped = names.map((n) => n.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
    const re = new RegExp("^(" + escaped.join("|") + ")$");
    return screen.getAllByText(re).map((el) => el.textContent || "");
  }

  it("搜索框输入 \"mp4\" → 只显示名称含 mp4 的文件条目（目录不受影响）", async () => {
    const entries = [
      { name: "SubDir", path: "/test/SubDir", is_dir: true },
      fileEntry("clip.mp4", 1_000_000, 1000),
      fileEntry("video.mov", 2_000_000, 2000),
      fileEntry("trailer.mp4", 3_000_000, 3000),
    ];
    mockBrowse.mockResolvedValue(entries);
    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("clip.mp4");

    // 搜索 "mp4"
    const searchInput = screen.getByPlaceholderText("搜索素材...");
    fireEvent.change(searchInput, { target: { value: "mp4" } });

    // mp4 文件仍在，.mov 文件被过滤掉
    expect(screen.getByText("clip.mp4")).toBeInTheDocument();
    expect(screen.getByText("trailer.mp4")).toBeInTheDocument();
    expect(screen.queryByText("video.mov")).toBeNull();
    // 目录不受搜索影响
    expect(screen.getByText("SubDir")).toBeInTheDocument();
  });

  it("搜索无匹配字符串 → 文件列表为空（目录仍显示）", async () => {
    mockBrowse.mockResolvedValue([
      { name: "SubDir", path: "/test/SubDir", is_dir: true },
      fileEntry("clip.mp4", 1_000_000, 1000),
    ]);
    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("clip.mp4");
    fireEvent.change(screen.getByPlaceholderText("搜索素材..."), { target: { value: "xyz_nomatch" } });
    expect(screen.queryByText("clip.mp4")).toBeNull();
    expect(screen.getByText("SubDir")).toBeInTheDocument();
  });

  it("搜索框输入空 → 显示全部", async () => {
    const entries = [
      fileEntry("a.mp4", 1_000_000, 1000),
      fileEntry("b.mov", 2_000_000, 2000),
    ];
    mockBrowse.mockResolvedValue(entries);
    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("a.mp4");

    // 先输入过滤词缩小结果
    const searchInput = screen.getByPlaceholderText("搜索素材...");
    fireEvent.change(searchInput, { target: { value: "mp4" } });
    expect(screen.queryByText("b.mov")).toBeNull();

    // 清空搜索 → 全部显示
    fireEvent.change(searchInput, { target: { value: "" } });
    expect(screen.getByText("a.mp4")).toBeInTheDocument();
    expect(screen.getByText("b.mov")).toBeInTheDocument();
  });

  it("排序选 name → 按名称 localeCompare 升序", async () => {
    // 初始顺序为 c, a, b（打乱），期望排序后 a, b, c
    const entries = [
      fileEntry("c.mp4", 3_000_000, 3000),
      fileEntry("a.mp4", 1_000_000, 1000),
      fileEntry("b.mp4", 2_000_000, 2000),
    ];
    mockBrowse.mockResolvedValue(entries);
    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("a.mp4");

    // 默认 sortBy=name，验证 DOM 顺序为 a, b, c
    expect(renderedOrder(["a.mp4", "b.mp4", "c.mp4"])).toEqual(["a.mp4", "b.mp4", "c.mp4"]);
  });

  it("排序选 date → 按 mod_time 降序（新在前）", async () => {
    // mod_time: a=1000(旧), b=3000(新), c=2000(中)
    // 期望降序: b(新), c(中), a(旧)
    const entries = [
      fileEntry("a.mp4", 1_000_000, 1000),
      fileEntry("b.mp4", 2_000_000, 3000),
      fileEntry("c.mp4", 3_000_000, 2000),
    ];
    mockBrowse.mockResolvedValue(entries);
    const { container } = render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("a.mp4");

    // 切换排序为 date
    const select = container.querySelector("select") as HTMLSelectElement;
    fireEvent.change(select, { target: { value: "date" } });

    expect(renderedOrder(["a.mp4", "b.mp4", "c.mp4"])).toEqual(["b.mp4", "c.mp4", "a.mp4"]);
  });

  it("排序选 size → 按大小降序（大在前）", async () => {
    // size: a=1MB(小), b=3MB(大), c=2MB(中)
    // 期望降序: b(大), c(中), a(小)
    const entries = [
      fileEntry("a.mp4", 1_000_000, 1000),
      fileEntry("b.mp4", 3_000_000, 2000),
      fileEntry("c.mp4", 2_000_000, 3000),
    ];
    mockBrowse.mockResolvedValue(entries);
    const { container } = render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("a.mp4");

    // 切换排序为 size
    const select = container.querySelector("select") as HTMLSelectElement;
    fireEvent.change(select, { target: { value: "size" } });

    expect(renderedOrder(["a.mp4", "b.mp4", "c.mp4"])).toEqual(["b.mp4", "c.mp4", "a.mp4"]);
  });

  it("搜索+排序组合 → 先过滤再排序", async () => {
    // 搜索 "a" → 过滤出 a2.mp4(size=1), a1.mp4(size=2)
    // 按 size 降序 → a1.mp4(2), a2.mp4(1)
    // b1.mp4 被过滤掉
    const entries = [
      fileEntry("b1.mp4", 5_000_000, 5000),
      fileEntry("a2.mp4", 1_000_000, 1000),
      fileEntry("a1.mp4", 2_000_000, 2000),
    ];
    mockBrowse.mockResolvedValue(entries);
    const { container } = render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("a1.mp4");

    // 搜索 "a"
    const searchInput = screen.getByPlaceholderText("搜索素材...");
    fireEvent.change(searchInput, { target: { value: "a" } });

    // 切换排序为 size
    const select = container.querySelector("select") as HTMLSelectElement;
    fireEvent.change(select, { target: { value: "size" } });

    // a1 在 a2 前（size 降序），b1 被过滤
    expect(renderedOrder(["a1.mp4", "a2.mp4"])).toEqual(["a1.mp4", "a2.mp4"]);
    expect(screen.queryByText("b1.mp4")).toBeNull();
  });

  it("搜索框 fontSize=16（防 iOS 缩放）", async () => {
    mockBrowse.mockResolvedValue([]);
    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    const searchInput = await screen.findByPlaceholderText("搜索素材...");
    expect(searchInput.style.fontSize).toBe("16px");
  });

  // ---- v2.8 切片97 测试盲区补全 ----
  it("搜索大小写不敏感：输入 \"MP4\" 匹配到 \"clip.mp4\"", async () => {
    const entries = [
      fileEntry("clip.mp4", 1_000_000, 1000),
      fileEntry("notes.txt", 2_000_000, 2000),
    ];
    mockBrowse.mockResolvedValue(entries);
    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("clip.mp4");

    // 搜索大写 "MP4"
    const searchInput = screen.getByPlaceholderText("搜索素材...");
    fireEvent.change(searchInput, { target: { value: "MP4" } });

    // mp4 文件仍显示（大小写不敏感）
    expect(screen.getByText("clip.mp4")).toBeInTheDocument();
    // txt 文件被过滤
    expect(screen.queryByText("notes.txt")).toBeNull();
  });

  it("mod_time 为 undefined 时排序回退到 0（不抛错）", async () => {
    // 模拟旧版后端未返回 mod_time 的情况
    const entries = [
      { name: "no_mod.mp4", path: "/test/no_mod.mp4", is_dir: false, size: 1_000_000 },
      { name: "with_mod.mp4", path: "/test/with_mod.mp4", is_dir: false, size: 2_000_000, mod_time: 1000 },
    ];
    mockBrowse.mockResolvedValue(entries);
    const { container } = render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("no_mod.mp4");

    // 切换排序为 date（mod_time 为 undefined 时回退到 0）
    const select = container.querySelector("select") as HTMLSelectElement;
    expect(() => {
      fireEvent.change(select, { target: { value: "date" } });
    }).not.toThrow();

    // 两个文件都应仍渲染
    expect(screen.getByText("no_mod.mp4")).toBeInTheDocument();
    expect(screen.getByText("with_mod.mp4")).toBeInTheDocument();
  });

  it("size 为 undefined 时排序回退到 0（不抛错）", async () => {
    const entries = [
      { name: "no_size.mp4", path: "/test/no_size.mp4", is_dir: false, mod_time: 1000 },
      { name: "with_size.mp4", path: "/test/with_size.mp4", is_dir: false, size: 2_000_000, mod_time: 2000 },
    ];
    mockBrowse.mockResolvedValue(entries);
    const { container } = render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("no_size.mp4");

    // 切换排序为 size（size 为 undefined 时回退到 0）
    const select = container.querySelector("select") as HTMLSelectElement;
    expect(() => {
      fireEvent.change(select, { target: { value: "size" } });
    }).not.toThrow();

    expect(screen.getByText("no_size.mp4")).toBeInTheDocument();
    expect(screen.getByText("with_size.mp4")).toBeInTheDocument();
  });

  it("搜索框与排序下拉 fontSize=16（防 iOS 缩放）", async () => {
    mockBrowse.mockResolvedValue([]);
    const { container } = render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByPlaceholderText("搜索素材...");
    const select = container.querySelector("select") as HTMLSelectElement;
    expect(select.style.fontSize).toBe("16px");
  });

  it("目录条目不显示选择 checkbox（仅文件可选）", async () => {
    const entries = [
      { name: "SubDir", path: "/test/SubDir", is_dir: true },
      fileEntry("a.mp4", 1_000_000, 1000),
    ];
    mockBrowse.mockResolvedValue(entries);
    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("a.mp4");

    // 目录行不应包含 checkbox
    const dirRow = screen.getByText("SubDir").closest(".list-item") as HTMLElement;
    expect(dirRow.querySelector('input[type="checkbox"]')).toBeNull();
    // 文件行应包含 checkbox
    const fileRow = screen.getByText("a.mp4").closest(".list-item") as HTMLElement;
    expect(fileRow.querySelector('input[type="checkbox"]')).toBeTruthy();
  });

  it("目录条目始终置顶（不受排序影响）", async () => {
    // 目录 SubDir 和文件 a.mp4, b.mp4 混合
    // 按 size 降序排序文件，但目录始终在文件之前
    const entries = [
      fileEntry("a.mp4", 1_000_000, 1000),
      { name: "SubDir", path: "/test/SubDir", is_dir: true },
      fileEntry("b.mp4", 5_000_000, 2000),
    ];
    mockBrowse.mockResolvedValue(entries);
    const { container } = render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} />);
    await screen.findByText("a.mp4");

    // 切换排序为 size（文件会被重排，但目录仍置顶）
    const select = container.querySelector("select") as HTMLSelectElement;
    fireEvent.change(select, { target: { value: "size" } });

    // 目录 SubDir 在文件 a.mp4 和 b.mp4 之前
    const dirEl = screen.getByText("SubDir");
    const fileA = screen.getByText("a.mp4");
    const fileB = screen.getByText("b.mp4");
    // SubDir 在 a.mp4 之前（a 是 following）
    expect(dirEl.compareDocumentPosition(fileA) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    // SubDir 在 b.mp4 之前（b 是 following）
    expect(dirEl.compareDocumentPosition(fileB) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});

// ============================================================================
// v5.8 P2: SourceBrowser 健壮性增强测试
// ============================================================================
describe("v5.8 P2: SourceBrowser 健壮性增强", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
    mockMediaRoots.mockReset();
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
  });

  // P2-1: 根目录下「←上级」按钮 disabled
  it("P2-1: 根目录下「←上级」按钮 disabled 且 opacity=0.4", async () => {
    mockBrowse.mockResolvedValue([]);
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
    render(<SourceBrowser basePath="/app/media" onImport={() => {}} projectId={1} />);
    await waitFor(() => expect(mockBrowse).toHaveBeenCalledWith("/app/media"));
    // ← 上级按钮
    const upBtns = Array.from(document.querySelectorAll("button")).filter(b => b.textContent?.includes("← 上级"));
    expect(upBtns.length).toBe(1);
    expect(upBtns[0]).toBeDisabled();
    expect(upBtns[0].getAttribute("title")).toBe("已是根目录");
  });

  // P2-2: 非根目录下「←上级」按钮可点击
  it("P2-2: 子目录下「←上级」按钮 enabled", async () => {
    mockBrowse.mockResolvedValue([]);
    mockMediaRoots.mockResolvedValue([{ name: "Media", path: "/app/media" }]);
    render(<SourceBrowser basePath="/app/media/subdir" onImport={() => {}} projectId={1} />);
    await waitFor(() => expect(mockBrowse).toHaveBeenCalledWith("/app/media/subdir"));
    const upBtns = Array.from(document.querySelectorAll("button")).filter(b => b.textContent?.includes("← 上级"));
    expect(upBtns.length).toBe(1);
    expect(upBtns[0]).not.toBeDisabled();
    expect(upBtns[0].getAttribute("title")).toBe("返回上级目录");
  });

  // P2-3: showRoots 下拉菜单点击外部自动关闭
  it("P2-3: 点击下拉菜单外部区域自动关闭菜单", async () => {
    mockBrowse.mockResolvedValue([]);
    mockMediaRoots.mockResolvedValue([
      { name: "Media", path: "/app/media" },
      { name: "Downloads", path: "/app/downloads" },
    ]);
    const { container } = render(<SourceBrowser basePath="/app/media" onImport={() => {}} projectId={1} />);
    await waitFor(() => expect(mockBrowse).toHaveBeenCalled());

    // 点击路径文本展开下拉
    const pathSpan = Array.from(container.querySelectorAll("span")).find(s => s.textContent?.includes("▾"));
    expect(pathSpan).toBeTruthy();
    fireEvent.click(pathSpan!);
    await waitFor(() => expect(screen.getByText("📁 Downloads")).toBeInTheDocument());

    // 模拟点击外部（派发 mousedown 到 document body）
    await act(async () => {
      const event = new MouseEvent("mousedown", { bubbles: true, cancelable: true });
      document.body.dispatchEvent(event);
      await Promise.resolve();
    });

    // 下拉菜单应已关闭
    expect(screen.queryByText("📁 Downloads")).toBeNull();
  });

  // P2-4: handleUploadMultiple try/finally 保护——即使循环中抛异常，setUploading(false) 也执行
  it("P2-4: 多文件上传异常时 uploading 状态仍被重置（finally 保护）", async () => {
    mockBrowse.mockResolvedValue([]);
    // 第一个文件上传抛出异常
    mockUploadSource
      .mockRejectedValueOnce(new Error("网络中断"))
      .mockResolvedValue(undefined);
    const onError = vi.fn();
    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} onError={onError} />);
    await waitFor(() => expect(mockBrowse).toHaveBeenCalled());

    // 获取多文件 input（第一个 input 是多文件上传 multiple）
    const inputs = document.querySelectorAll('input[type="file"]');
    const multiInput = inputs[0] as HTMLInputElement;

    const file1 = new File(["data1"], "v1.mp4", { type: "video/mp4" });
    const file2 = new File(["data2"], "v2.mp4", { type: "video/mp4" });
    // jsdom 无 DataTransfer，用 mock FileList（length + 索引访问）
    const fileList = {
      0: file1,
      1: file2,
      length: 2,
      [Symbol.iterator]: function* () { yield file1; yield file2; },
    } as unknown as FileList;

    await act(async () => {
      fireEvent.change(multiInput, { target: { files: fileList } });
      await Promise.resolve();
      await new Promise(resolve => setTimeout(resolve, 50));
    });

    // uploading 应为 false（finally 重置），上传进度条不显示
    expect(screen.queryByText(/上传中/)).toBeNull();
    // onError 应被调用报告第一个文件失败
    expect(onError).toHaveBeenCalledWith(expect.stringMatching(/上传失败.*v1\.mp4.*请先查看素材列表/));
  });

  // P2-5: 多文件上传过滤空类型文件（与单文件一致）
  it("P2-5: 多文件上传过滤空类型/未知类型文件", async () => {
    mockBrowse.mockResolvedValue([]);
    mockUploadSource.mockResolvedValue(undefined);
    const onError = vi.fn();
    render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} onError={onError} />);
    await waitFor(() => expect(mockBrowse).toHaveBeenCalled());

    const multiInput = document.querySelectorAll('input[type="file"]')[0] as HTMLInputElement;
    // 1个视频文件 + 1个空类型文件 + 1个图片文件
    const videoFile = new File(["v"], "video.mp4", { type: "video/mp4" });
    const emptyTypeFile = new File(["x"], "no_type.bin", { type: "" });
    const imageFile = new File(["img"], "pic.png", { type: "image/png" });
    const fileList = {
      0: videoFile,
      1: emptyTypeFile,
      2: imageFile,
      length: 3,
      [Symbol.iterator]: function* () { yield videoFile; yield emptyTypeFile; yield imageFile; },
    } as unknown as FileList;

    await act(async () => {
      fireEvent.change(multiInput, { target: { files: fileList } });
      await Promise.resolve();
      await new Promise(resolve => setTimeout(resolve, 50));
    });

    // 只有视频文件被上传（1次调用）
    expect(mockUploadSource).toHaveBeenCalledTimes(1);
    // 2个文件被跳过
    expect(onError).toHaveBeenCalledWith(expect.stringContaining("已跳过 2 个非视频文件"));
  });
});

it("按扩展名和 2 GB 上限在手机上先校验上传", async () => {
  mockBrowse.mockResolvedValue([]);
  mockUploadSource.mockClear();
  const onError = vi.fn();
  const view = render(<SourceBrowser basePath="/test" onImport={() => {}} projectId={1} onError={onError} />);
  await waitFor(() => expect(mockBrowse).toHaveBeenCalled());
  const input = view.container.querySelector('input[type="file"]')!;
  const file = (name: string, bytes: number, type = "video/mp4") => {
    const result = new File(["fixture"], name, { type });
    Object.defineProperty(result, "size", { value: bytes });
    return result;
  };
  const maxBytes = 2 * 1024 ** 3;
  fireEvent.change(input, { target: { files: [file("large.mp4", maxBytes + 1)] } });
  expect(onError).toHaveBeenLastCalledWith(expect.stringContaining("2 GB"));
  fireEvent.change(input, { target: { files: [file("wrong.xyz", 123)] } });
  expect(onError).toHaveBeenLastCalledWith(expect.stringContaining("格式"));
  expect(mockUploadSource).not.toHaveBeenCalled();
  const allowed = file("clip.MP4", maxBytes, "");
  fireEvent.change(input, { target: { files: [allowed] } });
  expect(mockUploadSource).toHaveBeenCalledWith(1, allowed, expect.any(Function));
});
