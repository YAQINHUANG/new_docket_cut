import { useEffect, useState } from "react";

type Connection = EventTarget & { effectiveType?: string; rtt?: number };
const connectionOf = () => (navigator as Navigator & { connection?: Connection }).connection;
const isSlow = (connection?: Connection) => connection?.effectiveType === "2g"
  || connection?.effectiveType === "3g" || (connection?.rtt ?? 0) > 500;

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
