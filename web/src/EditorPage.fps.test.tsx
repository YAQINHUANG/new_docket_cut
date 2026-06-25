import { render, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

// 捕获子组件收到的 props，以断言 fps 来自源而非写死 30。
let timelineProps: { sources?: { fps?: number }[] } | null = null;
let previewProps: { fps?: number } | null = null;
vi.mock("./Timeline", () => ({ Timeline: (p: { sources?: { fps?: number }[] }) => { timelineProps = p; return null; } }));
vi.mock("./PreviewPlayer", () => ({ PreviewPlayer: (p: { fps?: number }) => { previewProps = p; return null; } }));
vi.mock("./SourceBrowser", () => ({ SourceBrowser: () => null }));
vi.mock("./SourceLibrary", () => ({ SourceLibrary: () => null }));
vi.mock("./ExportPage", () => ({ ExportPage: () => null }));

vi.mock("./api", async (orig) => {
  const actual = await orig<typeof import("./api")>();
  return {
    ...actual,
    getProject: vi.fn(() => Promise.resolve({ id: 1, name: "P", aspect: "16:9" })),
    listSources: vi.fn(() => Promise.resolve([
      { id: 10, status: "ready", proxy_path: "", duration_sec: 10, path: "/s/10.mp4", width: 1920, height: 1080, fps: 60 },
    ])),
    listClips: vi.fn(() => Promise.resolve([
      { id: 1, source_id: 10, sort_order: 0, in_frame: 0, out_frame: 600 },
    ])),
    listMarkers: vi.fn(() => Promise.resolve([])),
    listKeyframes: vi.fn(() => Promise.resolve([])),
  };
});

import { EditorPage } from "./EditorPage";

describe("EditorPage fps", () => {
  beforeEach(() => { timelineProps = null; previewProps = null; });

  it("时间线与预览使用源真实 fps,而非写死 30(60fps 源)", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    // 预览拿到真实 fps；时间线改为按 sources(内含真实 fps)排布
    await waitFor(() => expect(previewProps?.fps).toBe(60));
    expect(timelineProps?.sources?.[0]?.fps).toBe(60);
  });
});
