import { useEffect, useState } from "react";
import { getActionSummary } from "./api";
import type { ActionSummary } from "./api";

// 操作类型 → 中文标签映射 (L-07)
const ACTION_LABELS: Record<string, string> = {
  split: "分割",
  delete: "删除",
  move: "移动",
  duplicate: "复制",
  merge: "合并",
  transform: "变换",
  speed: "调速",
  volume: "音量",
  mute: "静音",
  freeze: "定格",
  reverse: "倒放",
  batch_delete: "批量删除",
};

// 未知操作类型回退为原始字符串
function actionLabel(type: string): string {
  return ACTION_LABELS[type] ?? type;
}

// ISO 时间字符串 → 可读格式（与 ExportedList 风格一致）
function fmtTime(s: string): string {
  return s ? s.replace("T", " ").replace("Z", "") : "";
}

// 操作摘要面板：展示项目操作统计与最近操作，为后续 AI 功能提供可视化基础 (L-07)
export function ActionSummaryPanel({ projectId, onClose }: { projectId: number; onClose: () => void }) {
  const [data, setData] = useState<ActionSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(false);
    getActionSummary(projectId)
      .then((r) => { if (!cancelled) { setData(r); setLoading(false); } })
      .catch(() => { if (!cancelled) { setError(true); setLoading(false); } });
    return () => { cancelled = true; };
  }, [projectId]);

  return (
    <div style={{
      background: "#1c1c1e",
      borderRadius: 10,
      padding: 12,
      marginTop: 8,
      border: "1px solid #333",
    }}>
      <div style={{ display: "flex", alignItems: "center", marginBottom: 8 }}>
        <h4 style={{ margin: 0 }}>操作摘要</h4>
        <button onClick={onClose} style={{ marginLeft: "auto", fontSize: 12 }}>关闭</button>
      </div>

      {loading && <p style={{ color: "#aaa", fontSize: 13, margin: 0 }}>加载中...</p>}
      {error && <p style={{ color: "#ff453a", fontSize: 13, margin: 0 }}>加载失败</p>}

      {!loading && !error && data && (
        <>
          <div style={{ fontSize: 13, marginBottom: 8 }}>
            总操作数: <strong>{data.total ?? 0}</strong>
          </div>

          {Object.keys(data.by_type ?? {}).length > 0 && (
            <div style={{ marginBottom: 8 }}>
              <div style={{ fontSize: 12, color: "#aaa", marginBottom: 4 }}>按类型统计</div>
              <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
                {Object.entries(data.by_type).map(([type, count]) => (
                  <span key={type} style={{
                    fontSize: 12,
                    background: "#2c2c2e",
                    padding: "2px 8px",
                    borderRadius: 8,
                  }}>
                    {actionLabel(type)}: {count}次
                  </span>
                ))}
              </div>
            </div>
          )}

          {(data.top_actions ?? []).length > 0 && (
            <div>
              <div style={{ fontSize: 12, color: "#aaa", marginBottom: 4 }}>最近操作</div>
              {(data.top_actions ?? []).slice(0, 5).map((a) => (
                <div key={a.id} style={{
                  fontSize: 12,
                  padding: "4px 0",
                  borderTop: "1px solid #333",
                  display: "flex",
                  gap: 8,
                  flexWrap: "wrap",
                }}>
                  <span style={{ color: "#888" }}>{fmtTime(a.created_at)}</span>
                  <span>{actionLabel(a.action_type)}</span>
                  <span style={{ color: "#888" }}>#{a.clip_id}</span>
                </div>
              ))}
            </div>
          )}
        </>
      )}
    </div>
  );
}
