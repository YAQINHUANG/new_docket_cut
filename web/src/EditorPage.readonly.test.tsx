import { render, screen, waitFor } from "@testing-library/react";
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

import { EditorPageWithClipboard as EditorPage } from "./EditorPage.test-support";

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

  it("离线时锁定剪辑写入和剪贴板操作", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await screen.findByText(/网络已断开/);
    expect(screen.getByRole("button", { name: "分割当前片段" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "复制当前片段到剪贴板" })).toBeDisabled();
  });
});
