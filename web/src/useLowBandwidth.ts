import { useEffect, useState } from "react";

type Connection = EventTarget & { effectiveType?: string; rtt?: number; downlink?: number; saveData?: boolean };
const connectionOf = () => (navigator as Navigator & { connection?: Connection }).connection;
const isSlow = (connection?: Connection) => {
  const link = connection?.downlink;
  const rtt = connection?.rtt ?? 0;
  return connection?.saveData === true
    || ["slow-2g", "2g", "3g"].includes(connection?.effectiveType ?? "")
    || rtt > 500
    // NetInfo rounds and smooths throughput; allow headroom on high-RTT links.
    || (rtt >= 200 && typeof link === "number" && link > 0 && link <= 3);
};

// 编辑器统一持有网络状态；独立预览仍可监听，父层已传入时不重复订阅。
export function useLowBandwidth(enabled = true): boolean {
  const [slow, setSlow] = useState(() => enabled && isSlow(connectionOf()));
  useEffect(() => {
    if (!enabled) return;
    const connection = connectionOf();
    const update = () => setSlow(isSlow(connection));
    update();
    connection?.addEventListener?.("change", update);
    return () => connection?.removeEventListener?.("change", update);
  }, [enabled]);
  return slow;
}
