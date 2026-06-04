import type { Source } from "./api";

// 失败态提示：源缺失/代理失败/导出失败/空间不足
export function StatusToasts({
  sources, storageLow, onRetry,
}: {
  sources: Source[];
  storageLow: boolean;
  onRetry?: () => void;
}) {
  const toasts: { msg: string; key: string }[] = [];

  for (const s of sources) {
    if (s.status === "missing") {
      toasts.push({ msg: `源文件缺失: ${s.path.split("/").pop()}`, key: `missing-${s.id}` });
    } else if (s.status === "failed") {
      toasts.push({ msg: `代理生成失败: ${s.path.split("/").pop()}`, key: `failed-${s.id}` });
    }
  }

  if (storageLow) {
    toasts.push({ msg: "磁盘空间不足，请清理无效媒体文件", key: "storage-low" });
  }

  if (toasts.length === 0) return null;

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 4, margin: "6px 0" }}>
      {toasts.map((t) => (
        <div key={t.key} style={{ background: "#c4452b", color: "#fff", padding: "6px 10px", borderRadius: 4, fontSize: 12 }}>
          {t.msg}
          {t.key.startsWith("missing") && onRetry && (
            <button onClick={onRetry} style={{ marginLeft: 8, background: "#fff", color: "#c4452b", border: "none", borderRadius: 3, padding: "2px 6px", fontSize: 11 }}>重链</button>
          )}
        </div>
      ))}
    </div>
  );
}
