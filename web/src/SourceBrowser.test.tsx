import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

const { mockBrowse, mockProbeFile, mockUploadSource, mockPreviewModal } = vi.hoisted(() => ({
  mockBrowse: vi.fn<(path: string) => Promise<unknown[]>>(),
  mockProbeFile: vi.fn<(path: string) => Promise<unknown | null>>(() => Promise.resolve(null)),
  mockUploadSource: vi.fn(() => Promise.resolve()),
  mockPreviewModal: vi.fn(({ path }: { path?: string; source?: unknown; onClose: () => void }) =>
    path ? <div data-testid="preview-modal" data-path={path}>preview</div> : null
  ),
}));

vi.mock("./api", () => ({
  browse: mockBrowse,
  probeFile: mockProbeFile,
  uploadSource: mockUploadSource,
  fileFrameURL: (path: string) => `/api/file-frame?path=${encodeURIComponent(path)}`,
}));

vi.mock("./SourcePreviewModal", () => ({
  SourcePreviewModal: mockPreviewModal,
}));

vi.mock("./mediaFmt", () => ({
  fmtDuration: (sec: number) => `${Math.floor(sec / 60)}:${String(Math.floor(sec % 60)).padStart(2, "0")}`,
  fmtDims: (w?: number, h?: number) => w && h ? `${w}x${h}` : "",
}));

const nativeMock = vi.hoisted(() => ({ isNative: false }));
vi.mock("./native", () => ({
  isNativePlatform: () => nativeMock.isNative,
  pickVideoFromGallery: vi.fn(),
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
      makeEntry("B", "/B", true),
      makeEntry("fileA1", "/A/fileA1"),
    ];
    const entriesA2 = [
      makeEntry("B", "/B", true),
      makeEntry("fileA2", "/A/fileA2"),
    ];
    const entriesB = [makeEntry("fileB", "/B/fileB")];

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
      if (path === "/B") {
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
    await waitFor(() => expect(mockBrowse).toHaveBeenCalledWith("/B"));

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

// ---- 切片35 Task 1.2 离线感知 + onError 回调 ----
describe("SourceBrowser UX 打磨", () => {
  beforeEach(() => {
    mockBrowse.mockReset();
    mockProbeFile.mockReset();
    mockProbeFile.mockResolvedValue(null);
    mockUploadSource.mockReset();
    mockUploadSource.mockResolvedValue(undefined);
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
