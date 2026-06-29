import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

const { mockBrowse, mockProbeFile, mockUploadSource } = vi.hoisted(() => ({
  mockBrowse: vi.fn<(path: string) => Promise<unknown[]>>(),
  mockProbeFile: vi.fn(() => Promise.resolve(null)),
  mockUploadSource: vi.fn(() => Promise.resolve()),
}));

vi.mock("./api", () => ({
  browse: mockBrowse,
  probeFile: mockProbeFile,
  uploadSource: mockUploadSource,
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
