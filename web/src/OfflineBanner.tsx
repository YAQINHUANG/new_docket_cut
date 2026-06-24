import { useEffect } from "react";

// 断网只读条：online=false 时渲染顶部条并通知父组件进入只读模式。
export function OfflineBanner({ online, onReadonly }: { online: boolean; onReadonly: (r: boolean) => void }) {
  useEffect(() => {
    onReadonly(!online);
  }, [online, onReadonly]);
  if (online) return null;
  return (
    <div style={{ background: "#c4452b", color: "#fff", textAlign: "center", padding: "6px", fontSize: 13, fontWeight: "bold" }}>
      网络已断开 · 只读模式
    </div>
  );
}
