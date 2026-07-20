import { render, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

// v5.19 P2-TC-12 注释：v5.18 P0-3 回归测试「剪切时 quickHash 空、粘贴时 sources 已有 hash 仍可跨项目粘贴」
// 位于 EditorPage.test.tsx L1041-1078（因需要 EditorPage 完整 fixture，与本文件轻量 mock 不同）。
// 本文件仅覆盖 bug4（粘贴属性立即持久化），跨项目粘贴 hash 回退见上述位置。

// 屏蔽依赖 canvas/video/网络的重型子组件；保留真实 ParamPanel(提供"复制属性")与真实 timelineMath。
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
      { id: 10, status: "ready", proxy_path: "", duration_sec: 10, path: "/s/10.mp4", width: 1920, height: 1080 },
    ])),
    listClips: vi.fn(() => Promise.resolve({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 300 },
    ], can_undo: false, can_redo: false })),
    listMarkers: vi.fn(() => Promise.resolve([])),
    listKeyframes: vi.fn(() => Promise.resolve([])),
    copyAttrs: vi.fn(() => Promise.resolve({ clips: [] })),
    setTransform: vi.fn(() => Promise.resolve({ clips: [] })),
    health: vi.fn(() => Promise.resolve({ ok: true })),
    getStorage: vi.fn(() => Promise.resolve({ free_ratio: 0.5, low: false })),
  };
});

import { EditorPage } from "./EditorPage";
import * as api from "./api";

describe("EditorPage 粘贴属性", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("粘贴属性应立即持久化到当前片段(bug4)", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    // 片段加载后 ParamPanel 出现"复制属性"，点击设置剪贴板
    await screen.findByText("复制属性");
    fireEvent.click(screen.getByText("复制属性"));
    // 粘贴属性按钮启用
    const pasteBtn = screen.getByText("粘贴属性") as HTMLButtonElement;
    await waitFor(() => expect(pasteBtn.disabled).toBe(false));
    // 清掉挂载期防抖可能产生的调用，确保只统计粘贴触发的"立即保存"
    (api.setTransform as unknown as ReturnType<typeof vi.fn>).mockClear();
    fireEvent.click(pasteBtn);
    // 关键：必须同步立即调用持久化，而非依赖 800ms 防抖
    expect(api.setTransform).toHaveBeenCalledTimes(1);
    const call = (api.setTransform as unknown as ReturnType<typeof vi.fn>).mock.calls[0];
    expect(call[0]).toBe(1); // projectId
    expect(call[1]).toBe(1); // currentClip.id
  });
});
