import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { setPreviewQuality, useLowBandwidth, usePreviewQuality } from "./useLowBandwidth";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  localStorage.clear();
});

it("使用 NAS 响应耗时判断弱网，无需读取浏览器网络信息", async () => {
  let now = 0;
  vi.spyOn(performance, "now").mockImplementation(() => now);
  const sample = vi.fn().mockImplementation(async () => {
    now += 600;
    return new Response(new Uint8Array(64 * 1024));
  });
  vi.stubGlobal("fetch", sample);
  const slow = renderHook(() => useLowBandwidth());
  await waitFor(() => expect(slow.result.current).toBe(true));
  expect(sample).toHaveBeenCalledWith("/api/preview-network-sample", expect.objectContaining({ cache: "no-store" }));
  sample.mockImplementation(async () => {
    now += 10;
    return new Response(new Uint8Array(64 * 1024));
  });
  act(() => window.dispatchEvent(new Event("online")));
  await waitFor(() => expect(slow.result.current).toBe(false));
});

it("多个预览共用测速请求，最后一个离开时取消", () => {
  const fetchMock = vi.fn(() => new Promise<Response>(() => {}));
  vi.stubGlobal("fetch", fetchMock);
  const first = renderHook(() => useLowBandwidth());
  const second = renderHook(() => useLowBandwidth());
  expect(fetchMock).toHaveBeenCalledTimes(1);
  const options = (fetchMock.mock.calls as unknown as [string, RequestInit][])[0][1];
  first.unmount();
  expect(options.signal?.aborted).toBe(false);
  second.unmount();
  expect(options.signal?.aborted).toBe(true);
});

it("手动画质立即生效，重开后保留", () => {
  const fetchMock = vi.fn(() => new Promise<Response>(() => {}));
  vi.stubGlobal("fetch", fetchMock);
  const view = renderHook(() => ({ weak: useLowBandwidth(), mode: usePreviewQuality() }));
  act(() => setPreviewQuality("smooth"));
  expect(view.result.current).toEqual({ weak: true, mode: "smooth" });
  view.unmount();
  const reopened = renderHook(() => ({ weak: useLowBandwidth(), mode: usePreviewQuality() }));
  expect(reopened.result.current).toEqual({ weak: true, mode: "smooth" });
  act(() => setPreviewQuality("clear"));
  expect(reopened.result.current).toEqual({ weak: false, mode: "clear" });
  expect(fetchMock).toHaveBeenCalledTimes(1);
});
