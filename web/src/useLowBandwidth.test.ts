import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { setPreviewQuality, useLowBandwidth, usePreviewQuality } from "./useLowBandwidth";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  localStorage.clear();
});

it("同一档位需连续两次测速，单次链路波动不切换", async () => {
  let now = 0;
  let transferMs = 1800;
  vi.spyOn(performance, "now").mockImplementation(() => now);
  const sample = vi.fn().mockImplementation(async () => {
    now += 85;
    return {
      ok: true,
      arrayBuffer: async () => {
        now += transferMs;
        return new ArrayBuffer(512 * 1024);
      },
    };
  });
  vi.stubGlobal("fetch", sample);
  const slow = renderHook(() => useLowBandwidth());
  await act(async () => {});
  expect(slow.result.current).toBe(false);
  expect(sample).toHaveBeenCalledWith("/api/preview-network-sample", expect.objectContaining({ cache: "no-store" }));
  const measureAgain = async () => { await act(async () => { window.dispatchEvent(new Event("online")); }); };
  transferMs = 400;
  await measureAgain();
  transferMs = 1800;
  await measureAgain();
  expect(slow.result.current).toBe(false);
  await measureAgain();
  expect(slow.result.current).toBe(true);
  transferMs = 400;
  await measureAgain();
  expect(slow.result.current).toBe(true);
  await measureAgain();
  await waitFor(() => expect(slow.result.current).toBe(false));
});

it("播放或拖动期间暂缓自动切换，结束后应用已确认档位", async () => {
  let now = 0;
  vi.spyOn(performance, "now").mockImplementation(() => now);
  vi.stubGlobal("fetch", vi.fn(async () => {
    now += 600;
    return new Response(new Uint8Array(512 * 1024));
  }));
  const view = renderHook(({ active }) => useLowBandwidth(true, active), { initialProps: { active: true } });
  await act(async () => {});
  await act(async () => { window.dispatchEvent(new Event("online")); });
  expect(view.result.current).toBe(false);
  view.rerender({ active: false });
  await waitFor(() => expect(view.result.current).toBe(true));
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
