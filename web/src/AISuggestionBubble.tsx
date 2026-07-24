import { memo } from "react";
import type { AISuggestionResult } from "./api";

// AI 建议气泡：根据用户历史操作模式生成的个性化建议展示 (L-05)
// 5 种建议类型：suggest_split/delete/keep/rotate/zoom
// suggest_keep 默认不展示（保留即默认）
// 颜色与 Timeline plan overlay 一致：split=蓝/delete=红/rotate=紫/zoom=绿
interface AISuggestionBubbleProps {
  suggestion: AISuggestionResult | null;
  onAccept: () => void;
  onReject: () => void;
  onClose?: () => void; // 关闭当前气泡（M4：避免每次切换都弹出）
  loading?: boolean;
}

// 建议类型 → 中文提示文案（拼接后端 message 说明"为什么"建议，M3）
function suggestionText(s: AISuggestionResult): string {
  const reason = s.message ? `（${s.message}）` : "";
  switch (s.type) {
    case "suggest_split":
      return `建议在 ${(s.at_sec ?? 0).toFixed(2)}s 分割${reason}`;
    case "suggest_delete":
      return `建议删除此片段${reason}`;
    case "suggest_rotate":
      return `建议旋转 90°${reason}`;
    case "suggest_zoom":
      return `建议放大到 1.2x${reason}`;
    default:
      return s.message || "AI 建议";
  }
}

// 建议类型 → 图标
function suggestionIcon(s: AISuggestionResult): string {
  switch (s.type) {
    case "suggest_split": return "✂️";
    case "suggest_delete": return "🗑️";
    case "suggest_rotate": return "🔄";
    case "suggest_zoom": return "🔍";
    default: return "💡";
  }
}

// 建议类型 → 主题色（与 Timeline plan overlay 一致）
// v5.35 C-8/D-8: 使用 CSS 变量（跨主题一致），与 ACTION_COLORS 共享色值
function suggestionColor(s: AISuggestionResult): string {
  switch (s.type) {
    case "suggest_split": return "var(--color-viz-split)";       // 蓝
    case "suggest_delete": return "var(--color-viz-delete)";     // 红
    case "suggest_rotate": return "var(--color-viz-duplicate)";  // 紫
    case "suggest_zoom": return "var(--color-viz-merge)";        // 绿
    default: return "var(--color-viz-split)";
  }
}

// 容器样式：top:36 避开 PreviewPlayer 的 timecode bar（约 25px 高 + 11px 间距，H2）
const containerStyle: React.CSSProperties = {
  position: "absolute",
  right: 12,
  top: 36,
  maxWidth: 220,
  background: "var(--color-surface)",
  borderRadius: 10,
  padding: "8px 10px",
  boxShadow: "0 2px 8px rgba(0,0,0,0.4)",
  zIndex: 50,
  fontSize: 12,
  color: "var(--color-text)",
};

// 按钮基础样式：minHeight:44 满足手机端最小触摸目标（H1）
const btnBase: React.CSSProperties = {
  flex: 1,
  fontSize: 14,
  minHeight: 44,
  padding: "10px 16px",
  borderRadius: 6,
  border: "none",
  cursor: "pointer",
};

export const AISuggestionBubble = memo(function AISuggestionBubble({
  suggestion, onAccept, onReject, onClose, loading,
}: AISuggestionBubbleProps) {
  // 首次加载无建议时显示骨架占位，避免气泡突然弹出（M5）
  if (loading && !suggestion) {
    return (
      <div style={containerStyle}>
        <div style={{ padding: "8px 12px", fontSize: 12, color: "var(--color-text-muted)" }}>AI 思考中…</div>
      </div>
    );
  }

  // null 或 suggest_keep 均不渲染（keep 默认保留无需提示）
  if (!suggestion || suggestion.type === "suggest_keep") return null;

  const color = suggestionColor(suggestion);
  return (
    <div style={{ ...containerStyle, border: `1px solid ${color}` }}>
      {onClose && (
        <button
          onClick={onClose}
          aria-label="关闭"
          style={{
            position: "absolute",
            // 挪到容器外避免圆形按钮与容器圆角重叠(P1-9)
            top: -8,
            right: -8,
            width: 44,
            height: 44,
            minHeight: 44,
            padding: 0,
            border: "none",
            borderRadius: 22,
            background: "transparent",
            color: "var(--color-text-muted)",
            fontSize: 18,
            lineHeight: "44px",
            cursor: "pointer",
          }}
        >×</button>
      )}
      <div style={{ display: "flex", alignItems: "center", gap: 6, marginBottom: 6, paddingRight: onClose ? 24 : 0 }}>
        <span style={{ fontSize: 14 }}>{suggestionIcon(suggestion)}</span>
        <span style={{ color }}>{suggestionText(suggestion)}</span>
      </div>
      <div style={{ display: "flex", gap: 6 }}>
        <button
          onClick={onAccept}
          disabled={loading}
          style={{
            ...btnBase,
            background: color,
            color: "var(--color-accent-text)",
            cursor: loading ? "default" : "pointer",
            opacity: loading ? 0.5 : 1,
          }}
        >应用</button>
        <button
          onClick={onReject}
          disabled={loading}
          style={{
            ...btnBase,
            border: "1px solid var(--color-border-2)",
            background: "var(--color-border)",
            color: "var(--color-text)",
            cursor: loading ? "default" : "pointer",
            opacity: loading ? 0.5 : 1,
          }}
        >跳过</button>
      </div>
    </div>
  );
});
