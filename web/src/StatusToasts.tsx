import { useState, useEffect, memo } from "react";
import type { Source } from "./api";
import { sourceDisplayName } from "./mediaFmt";

// 重链/重试按钮共享基础样式（仅 color 不同，4 处复用）
const relinkBtnBase: React.CSSProperties = {
  background: "#fff", border: "none", borderRadius: 3,
  padding: "10px 12px", fontSize: 11, minHeight: 44,
};

// 失败态提示：源缺失/代理失败/导出失败/空间不足
// F-07 源重链：onRelink 存在时"重链"按钮展开内联输入框，否则回退到 onRetry
export const StatusToasts = memo(function StatusToasts({
  sources, storageLow, onRetry, onRelink,
}: {
  sources: Source[];
  storageLow: boolean;
  onRetry?: () => void;
  onRelink?: (sourceId: number, newPath: string) => void;
}) {
  // F-07 内联重链输入：relinkingId 记录当前正在编辑路径的 sourceId，避免使用 window.prompt
  const [relinkingId, setRelinkingId] = useState<number | null>(null);
  const [relinkPath, setRelinkPath] = useState("");

  // sources 刷新后，若正在重链的 source 已不再 missing（重链成功或被删除），重置内联输入态避免 state 泄漏
  useEffect(() => {
    if (relinkingId !== null && !sources.some((s) => s.id === relinkingId && s.status === "missing")) {
      setRelinkingId(null);
      setRelinkPath("");
    }
  }, [sources, relinkingId]);

  const toasts: { msg: string; key: string; sourceId?: number }[] = [];

  for (const s of sources) {
    if (s.status === "missing") {
      toasts.push({ msg: `源文件缺失: ${sourceDisplayName(s)}`, key: `missing-${s.id}`, sourceId: s.id });
    } else if (s.status === "failed") {
      toasts.push({ msg: `代理生成失败: ${sourceDisplayName(s)}`, key: `failed-${s.id}` });
    }
  }

  if (storageLow) {
    toasts.push({ msg: "磁盘空间不足，请清理无效媒体文件", key: "storage-low" });
  }

  if (toasts.length === 0) return null;

  // F-07 点击"重链"按钮：展开内联输入框，确认后调用 onRelink(sourceId, newPath)
  // 不预填旧路径（t.msg 是错误消息非有效路径），用户从零输入新路径
  const startRelink = (sourceId: number) => {
    setRelinkingId(sourceId);
    setRelinkPath("");
  };
  const confirmRelink = () => {
    if (relinkingId !== null && relinkPath.trim()) {
      onRelink?.(relinkingId, relinkPath.trim());
    }
    setRelinkingId(null);
    setRelinkPath("");
  };
  const cancelRelink = () => {
    setRelinkingId(null);
    setRelinkPath("");
  };

  return (
    <div role="status" aria-live="polite" style={{ display: "flex", flexDirection: "column", gap: 4, margin: "6px 0" }}>
      {toasts.map((t) => (
        <div key={t.key} style={{ background: "#c4452b", color: "var(--color-accent-text)", padding: "6px 10px", borderRadius: 4, fontSize: 12 }}>
          {t.msg}
          {t.key.startsWith("missing") && onRelink && t.sourceId !== undefined && relinkingId !== t.sourceId && (
            <button onClick={() => startRelink(t.sourceId!)} style={{ ...relinkBtnBase, marginLeft: 8, color: "#c4452b" }} title="输入新路径重链源文件">重链</button>
          )}
          {t.key.startsWith("missing") && !onRelink && onRetry && (
            <button onClick={onRetry} style={{ ...relinkBtnBase, marginLeft: 8, color: "#c4452b" }} title="重试刷新素材列表">重试</button>
          )}
          {t.key.startsWith("missing") && relinkingId === t.sourceId && (
            <div style={{ marginTop: 6, display: "flex", gap: 4, alignItems: "center" }}>
              <input
                value={relinkPath}
                onChange={(e) => setRelinkPath(e.target.value)}
                placeholder="输入新路径"
                autoFocus
                onKeyDown={(e) => {
                  if (e.key === "Enter") confirmRelink();
                  if (e.key === "Escape") cancelRelink();
                }}
                // fontSize:16 避免 iOS Safari 聚焦 input 时自动缩放页面（F-15 移动优先）
                style={{ flex: 1, fontSize: 16, background: "#fff", color: "var(--color-bg)" }}
              />
              <button onClick={confirmRelink} style={{ ...relinkBtnBase, color: "var(--color-viz-merge)" }} title="确认重链">确认</button>
              <button onClick={cancelRelink} style={{ ...relinkBtnBase, color: "#666" }} title="取消重链">取消</button>
            </div>
          )}
        </div>
      ))}
    </div>
  );
});
