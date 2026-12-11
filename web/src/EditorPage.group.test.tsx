import { render, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";

// 屏蔽 canvas/video 子组件，保留真实 SourceLibrary
vi.mock("./Timeline", () => ({ Timeline: () => null }));
vi.mock("./PreviewPlayer", () => ({ PreviewPlayer: () => null }));
vi.mock("./SourceBrowser", () => ({ SourceBrowser: () => null }));
vi.mock("./ExportPage", () => ({ ExportPage: () => null }));

// 可配置 mock：测试中动态修改 clips 返回值
const mockListClips = vi.hoisted(() => vi.fn());

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    getProject: vi.fn(() => Promise.resolve({ id: 1, name: "P", aspect: "16:9" })),
    listSources: vi.fn(() => Promise.resolve([
      { id: 10, status: "ready", proxy_path: "", duration_sec: 10, path: "/s/10.mp4", width: 1920, height: 1080 },
    ])),
    listClips: mockListClips,
    listMarkers: vi.fn(() => Promise.resolve([])),
    listKeyframes: vi.fn(() => Promise.resolve([])),
    connectProgress: vi.fn(() => () => {}),
    health: vi.fn(() => Promise.resolve({ ok: true })),
    getStorage: vi.fn(() => Promise.resolve({ free_ratio: 0.5, low: false })),
  };
});

import { EditorPageWithClipboard as EditorPage } from "./EditorPage.test-support";

describe("EditorPage 分组按钮使能(审核 P0)", () => {
  beforeEach(() => { vi.clearAllMocks(); });
  afterEach(() => { vi.unstubAllGlobals(); });

  it("未分组片段 + 项目中存在组: 「加入本组」按钮使能", async () => {
    // 当前片段(id=1, group_id=0 未分组) + 项目中已有组(group_id=10)
    mockListClips.mockResolvedValue({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 300, group_id: 0 },
      { id: 2, source_id: 10, sort_order: 1, in_frame: 0, out_frame: 100, group_id: 10 },
      { id: 3, source_id: 10, sort_order: 2, in_frame: 0, out_frame: 100, group_id: 10 },
    ], can_undo: false, can_redo: false });
    vi.stubGlobal("fetch", vi.fn((...args: Parameters<typeof fetch>) => {
      void args;
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ clips: [] }) } as unknown as Response);
    }));

    render(<EditorPage projectId={1} onBack={() => {}} />);
    // 切换到「移动」Tab（GroupToolbar 所在 Tab）
    await waitFor(() => expect(mockListClips).toHaveBeenCalled());
    const moveTab = await screen.findByTestId("tab-move");
    fireEvent.click(moveTab);
    // 「加入本组」按钮应使能（之前 bug：永远 disabled）
    const joinBtn = await screen.findByRole("button", { name: "加入本组" });
    expect((joinBtn as HTMLButtonElement).disabled).toBe(false);
  });

  it("未分组片段 + 项目中有多个组: 显示目标组下拉框", async () => {
    mockListClips.mockResolvedValue({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 300, group_id: 0 },
      { id: 2, source_id: 10, sort_order: 1, in_frame: 0, out_frame: 100, group_id: 10 },
      { id: 3, source_id: 10, sort_order: 2, in_frame: 0, out_frame: 100, group_id: 20 },
    ], can_undo: false, can_redo: false });
    vi.stubGlobal("fetch", vi.fn((...args: Parameters<typeof fetch>) => {
      void args;
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ clips: [] }) } as unknown as Response);
    }));

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(mockListClips).toHaveBeenCalled());
    fireEvent.click(await screen.findByTestId("tab-move"));
    // 应显示目标组下拉框，包含组 #10 和组 #20
    const select = await screen.findByRole("combobox", { name: "选择目标组" });
    expect(select).toBeTruthy();
    const options = (select as HTMLSelectElement).querySelectorAll("option");
    expect(options.length).toBe(2);
  });

  it("已分组片段: 「加入本组」按钮 disabled", async () => {
    // 当前片段已分组(group_id=10)
    mockListClips.mockResolvedValue({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 300, group_id: 10 },
      { id: 2, source_id: 10, sort_order: 1, in_frame: 0, out_frame: 100, group_id: 10 },
    ], can_undo: false, can_redo: false });
    vi.stubGlobal("fetch", vi.fn((...args: Parameters<typeof fetch>) => {
      void args;
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ clips: [] }) } as unknown as Response);
    }));

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(mockListClips).toHaveBeenCalled());
    fireEvent.click(await screen.findByTestId("tab-move"));
    const joinBtn = await screen.findByRole("button", { name: "加入本组" });
    expect((joinBtn as HTMLButtonElement).disabled).toBe(true);
  });

  it("无组的项目: 「加入本组」按钮 disabled", async () => {
    // 所有片段都未分组，项目中无任何组
    mockListClips.mockResolvedValue({ clips: [
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 300, group_id: 0 },
    ], can_undo: false, can_redo: false });
    vi.stubGlobal("fetch", vi.fn((...args: Parameters<typeof fetch>) => {
      void args;
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ clips: [] }) } as unknown as Response);
    }));

    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => expect(mockListClips).toHaveBeenCalled());
    fireEvent.click(await screen.findByTestId("tab-move"));
    const joinBtn = await screen.findByRole("button", { name: "加入本组" });
    expect((joinBtn as HTMLButtonElement).disabled).toBe(true);
  });
});
