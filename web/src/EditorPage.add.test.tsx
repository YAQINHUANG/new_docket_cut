import { render, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";

// 保留真实 SourceLibrary 与 timelineMath；屏蔽 canvas/video 子组件。
vi.mock("./Timeline", () => ({ Timeline: () => null }));
vi.mock("./PreviewPlayer", () => ({ PreviewPlayer: () => null }));
vi.mock("./SourceBrowser", () => ({ SourceBrowser: () => null }));
vi.mock("./ExportPage", () => ({ ExportPage: () => null }));

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    getProject: vi.fn(() => Promise.resolve({ id: 1, name: "P", aspect: "16:9" })),
    listSources: vi.fn(() => Promise.resolve([
      { id: 10, status: "ready", proxy_path: "", duration_sec: 10, path: "/s/10.mp4", width: 1920, height: 1080 },
    ])),
    listClips: vi.fn(() => Promise.resolve({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 300 },
    ], can_undo: false, can_redo: false })),
    listMarkers: vi.fn(() => Promise.resolve([])),
    listKeyframes: vi.fn(() => Promise.resolve([])),
    connectProgress: vi.fn(() => () => {}),
    health: vi.fn(() => Promise.resolve({ ok: true })),
    getStorage: vi.fn(() => Promise.resolve({ free_ratio: 0.5, low: false })),
  };
});

import { EditorPageWithClipboard as EditorPage } from "./EditorPage.test-support";

describe("EditorPage 素材库追加", () => {
  beforeEach(() => { vi.clearAllMocks(); });
  afterEach(() => { vi.unstubAllGlobals(); });

  it("追加到选中片段后:paste 传 out_frame=0 让后端按源全时长补齐(bug5)", async () => {
    const fetchMock = vi.fn((...args: Parameters<typeof fetch>) => {
      void args;
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ clips: [] }) } as unknown as Response);
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(screen.getByText(/#1 帧/)).toBeInTheDocument());
    fireEvent.click(screen.getByTestId("tab-src"));
    await waitFor(() => expect(screen.getByText("10.mp4")).toBeInTheDocument());
    // O-10 改造后：点击「插入到当前之后」走 pasteClip 路径（after_clip_id=currentClip.id）
    const addBtn = await screen.findByRole("button", { name: /insert after current|插入到当前之后/i });
    fireEvent.click(addBtn);

    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    const pasteCall = fetchMock.mock.calls.find((c) => String(c[0]).includes("/clips/paste"));
    expect(pasteCall).toBeTruthy();
    const body = JSON.parse(String(pasteCall?.[1]?.body));
    expect(body.out_frame).toBe(0);     // 关键：交给后端按源全时长计算
    expect(body.after_clip_id).toBe(1); // 追加到当前选中片段之后
  });
});
