import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { EditorPage } from "./EditorPage";

vi.mock("./api", () => ({
  listSources: vi.fn().mockResolvedValue([{ id: 5, status: "ready", proxy_path: "/data/p/5.mp4", duration_sec: 5, path: "/media/a.mp4" }]),
  listClips: vi.fn().mockResolvedValueOnce([]).mockResolvedValue([{ id: 9, source_id: 5, sort_order: 0, in_frame: 0, out_frame: 150 }]),
  importSource: vi.fn().mockResolvedValue({ id: 5, status: "pending" }),
  appendClip: vi.fn().mockResolvedValue({ id: 9, source_id: 5, sort_order: 0, in_frame: 0, out_frame: 150 }),
  startExport: vi.fn().mockResolvedValue({}),
  exportStatus: vi.fn().mockResolvedValue({ status: "done", file: "/files/export/1.mp4" }),
  connectProgress: vi.fn().mockReturnValue(() => {}),
  browse: vi.fn().mockResolvedValue([]),
  splitClip: vi.fn().mockResolvedValue({}),
  deleteClip: vi.fn().mockResolvedValue({}),
  mergeNext: vi.fn().mockResolvedValue({}),
  duplicateClip: vi.fn().mockResolvedValue({}),
  undo: vi.fn().mockResolvedValue({}),
  redo: vi.fn().mockResolvedValue({}),
  setTransform: vi.fn().mockResolvedValue({}),
  setAspect: vi.fn().mockResolvedValue({}),
  copyAttrs: vi.fn().mockResolvedValue({}),
  replaceSource: vi.fn().mockResolvedValue({}),
  setSpeed: vi.fn().mockResolvedValue({ clips: [] }),
  setVolume: vi.fn().mockResolvedValue({ clips: [] }),
  batchDeleteClips: vi.fn().mockResolvedValue({ clips: [], deleted: 0 }),
  getProject: vi.fn().mockResolvedValue({ id: 1, name: "P", aspect: "16:9" }),
  health: vi.fn().mockResolvedValue({ ok: true }),
  getStorage: vi.fn().mockResolvedValue({ free_ratio: 0.5, low: false }),
  freezeClip: vi.fn().mockResolvedValue({ clips: [] }),
  setReverse: vi.fn().mockResolvedValue({ clips: [] }),
  listMarkers: vi.fn().mockResolvedValue([]),
  addMarker: vi.fn().mockResolvedValue({ id: 1, project_id: 1, position_sec: 0, label: "", color: "#ff9500" }),
  deleteMarker: vi.fn().mockResolvedValue({ ok: true }),
  listKeyframes: vi.fn().mockResolvedValue([]),
}));

vi.mock("./Timeline", () => ({
  Timeline: () => <div data-testid="timeline-mock" />,
}));

vi.mock("./ClipToolbar", () => ({
  ClipToolbar: () => <div data-testid="cliptoolbar-mock" />,
}));

vi.mock("./PreviewPlayer", () => ({
  PreviewPlayer: () => <div data-testid="previewplayer-mock" />,
}));

vi.mock("./ParamPanel", () => ({
  ParamPanel: () => <div data-testid="parampanel-mock" />,
}));

vi.mock("./timelineMath", () => ({
  clipAtSec: () => null,
  rulerLabelSec: () => "00:00",
  totalSec: () => 0,
}));

describe("EditorPage", () => {
  it("renders timeline and clip toolbar after adding source", async () => {
    render(<EditorPage projectId={1} onBack={() => {}} />);
    await waitFor(() => screen.getByText(/a.mp4/));
    fireEvent.click(screen.getByText("添加到时间线"));
    await waitFor(() => expect(screen.getByTestId("timeline-mock")).toBeInTheDocument());
    expect(screen.getByTestId("cliptoolbar-mock")).toBeInTheDocument();
    expect(screen.getByTestId("previewplayer-mock")).toBeInTheDocument();
    expect(screen.getByTestId("parampanel-mock")).toBeInTheDocument();
    expect(screen.getByText(/播放头/)).toBeInTheDocument();
  });
});
