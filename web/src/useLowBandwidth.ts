import { useLayoutEffect, useSyncExternalStore } from "react";
import { apiUrl, requestDeadline } from "./api";

export type PreviewQuality = "auto" | "smooth" | "clear";

const preferenceKey = "docket.previewQuality";
const preferenceEvents = new EventTarget();
let fallbackPreference: PreviewQuality | undefined;

function readPreference(): PreviewQuality {
  if (fallbackPreference) return fallbackPreference;
  try {
    const saved = localStorage.getItem(preferenceKey);
    return saved === "smooth" || saved === "clear" ? saved : "auto";
  } catch {
    return "auto";
  }
}

function subscribePreference(notify: () => void) {
  function onStorage(event: StorageEvent) {
    if (event.key === preferenceKey || event.key === null) notify();
  }
  preferenceEvents.addEventListener("change", notify);
  window.addEventListener("storage", onStorage);
  return () => {
    preferenceEvents.removeEventListener("change", notify);
    window.removeEventListener("storage", onStorage);
  };
}

export function setPreviewQuality(value: PreviewQuality) {
  try {
    localStorage.setItem(preferenceKey, value);
    fallbackPreference = undefined;
  } catch {
    fallbackPreference = value;
  }
  preferenceEvents.dispatchEvent(new Event("change"));
}

export function usePreviewQuality() {
  return useSyncExternalStore(subscribePreference, readPreference);
}

const sampleBytes = 512 * 1024;
const linkListeners = new Set<() => void>();
let weak = false;
let inFlight: AbortController | undefined;
let lastMeasurement: boolean | undefined;
let consecutive = 0;
let switchHolds = 0;
let confirmation: ReturnType<typeof setTimeout> | undefined;

export function isWeakNasLink(latencyMs: number, mbps: number) {
  return latencyMs > 500 || mbps < 3;
}

function applyMeasuredQuality() {
  if (switchHolds || consecutive < 2 || lastMeasurement === undefined || lastMeasurement === weak) return;
  weak = lastMeasurement;
  for (const notify of linkListeners) notify();
}

function publishMeasurement(next: boolean) {
  consecutive = next === lastMeasurement ? Math.min(2, consecutive + 1) : 1;
  lastMeasurement = next;
  clearTimeout(confirmation);
  // Confirm a possible change promptly, while steady links keep the normal polling cadence.
  confirmation = consecutive === 1 && next !== weak ? setTimeout(measure, 1500) : undefined;
  applyMeasuredQuality();
}

async function measure() {
  if (inFlight || !navigator.onLine || document.visibilityState === "hidden") return;
  const controller = new AbortController();
  inFlight = controller;
  const signal = requestDeadline(3000, controller.signal);
  try {
    const start = performance.now();
    const response = await fetch(apiUrl("/api/preview-network-sample"), {
      credentials: "include", cache: "no-store", signal,
    });
    const receivedHeaders = performance.now();
    if (!response.ok) return;
    const bytes = await response.arrayBuffer();
    if (bytes.byteLength !== sampleBytes || controller.signal.aborted) return;
    const transferMs = Math.max(1, performance.now() - receivedHeaders);
    publishMeasurement(isWeakNasLink(receivedHeaders - start, bytes.byteLength * 8 / (transferMs * 1000)));
  } catch {
    if (signal.aborted && !controller.signal.aborted) publishMeasurement(true);
  } finally {
    if (inFlight === controller) inFlight = undefined;
  }
}

let timer: ReturnType<typeof setInterval> | undefined;

function subscribeLink(notify: () => void) {
  linkListeners.add(notify);
  if (linkListeners.size === 1) {
    void measure();
    window.addEventListener("online", measure);
    document.addEventListener("visibilitychange", measure);
    timer = setInterval(measure, 60_000);
  }
  return () => {
    linkListeners.delete(notify);
    if (linkListeners.size !== 0) return;
    clearInterval(timer);
    clearTimeout(confirmation);
    window.removeEventListener("online", measure);
    document.removeEventListener("visibilitychange", measure);
    inFlight?.abort();
    inFlight = undefined;
    weak = false;
    lastMeasurement = undefined;
    consecutive = 0;
  };
}

const subscribeIdle = () => () => {};
const readWeak = () => weak;

// 登录后和编辑器共用一次测速。手动档位切换时立即更新并暂停自动测速。
export function useLowBandwidth(enabled = true, holdAutomaticSwitch = false): boolean {
  const preference = usePreviewQuality();
  const auto = enabled && preference === "auto";
  const measuredWeak = useSyncExternalStore(auto ? subscribeLink : subscribeIdle, readWeak);
  useAutomaticQualityHold(auto && holdAutomaticSwitch);
  return enabled && (preference === "smooth" || (auto && measuredWeak));
}

export function useAutomaticQualityHold(active: boolean) {
  useLayoutEffect(() => {
    if (!active) return;
    switchHolds++;
    return () => {
      switchHolds--;
      applyMeasuredQuality();
    };
  }, [active]);
}
