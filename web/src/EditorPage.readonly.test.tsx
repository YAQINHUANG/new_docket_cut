import { render, screen, waitFor, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

vi.mock("./Timeline", () => ({ Timeline: () => null }));
vi.mock("./PreviewPlayer", () => ({ PreviewPlayer: () => null }));
vi.mock("./SourceBrowser", () => ({ SourceBrowser: () => null }));
vi.mock("./SourceLibrary", () => ({ SourceLibrary: () => null }));
vi.mock("./ExportPage", () => ({ ExportPage: () => null }));

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    getProject: vi.fn(() => Promise.resolve({ id: 1, name: "P", aspect: "16:9" })),
    listSources: vi.fn(() => Promise.resolve([
      { id: 10, status: "ready", proxy_path: "", duration_sec: 10, path: "/s/10.mp4" },
      { id: 11, status: "missing", proxy_path: "", duration_sec: 0, path: "/s/11.mp4" },
    ])),
    listClips: vi.fn(() => Promise.resolve({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 300 },
    ], can_undo: false, can_redo: false })),
    listMarkers: vi.fn(() => Promise.resolve([])),
    listKeyframes: vi.fn(() => Promise.resolve([])),
    health: vi.fn(() => Promise.resolve({ ok: false })),
    getStorage: vi.fn(() => Promise.resolve({ free_ratio: 0.1, low: true })),
    cutClip: vi.fn(() => Promise.resolve({})),
    pasteClip: vi.fn(() => Promise.resolve({ clips: [] })),
  };
});

import { EditorPage } from "./EditorPage";

describe("EditorPage readonly", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("health 返回假时显示断网只读条", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(screen.getByText(/断开/)).toBeTruthy());
    expect(screen.getByText(/只读/)).toBeTruthy();
  });

  it("storage low 时显示空间不足提示", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(screen.getByText(/空间不足/)).toBeTruthy());
  });

  // v5.8 P2: 离线时复制按钮触发只读守卫（与剪切/粘贴一致）
  it("v5.8 P2: 离线时点击复制按钮显示离线只读提示", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    // 等待片段加载 + health 解析（online=false）
    await waitFor(() => expect(screen.getByText(/断开/)).toBeInTheDocument());
    await waitFor(() => expect(screen.getByText("复制")).toBeInTheDocument());
    // 离线状态下点击复制
    fireEvent.click(screen.getByText("复制"));
    // 应显示"离线模式：只读"错误（不执行复制逻辑）
    await waitFor(() => expect(screen.getByText(/离线模式：只读/)).toBeInTheDocument());
  });
});
