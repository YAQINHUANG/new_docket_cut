import { useEffect, useState, useRef } from "react";
import { getActionSummary, getAdoptionRate } from "./api";
import type { ActionSummary, AdoptionRate } from "./api";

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
// L-05 增强：新增「AI 建议采纳率」区块，展示 AI 学习效果
export function ActionSummaryPanel({ projectId, onClose }: { projectId: number; onClose: () => void }) {
  const [data, setData] = useState<ActionSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);
  // AI 建议采纳率状态 (L-05)
  const [adoption, setAdoption] = useState<AdoptionRate | null>(null);
  const [adoptionError, setAdoptionError] = useState(false);
  const mountedRef = useRef(true); // 卸载保护

  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(false);
    getActionSummary(projectId)
      .then((r) => { if (!cancelled && mountedRef.current) { setData(r); setLoading(false); } })
      .catch(() => { if (!cancelled && mountedRef.current) { setError(true); setLoading(false); } });
    return () => { cancelled = true; };
  }, [projectId]);

  // 加载 AI 建议采纳率 (L-05)
  useEffect(() => {
    let cancelled = false;
    setAdoptionError(false);
    getAdoptionRate(projectId)
      .then((r) => { if (!cancelled && mountedRef.current) setAdoption(r); })
      .catch(() => { if (!cancelled && mountedRef.current) setAdoptionError(true); });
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

      {/* AI 建议采纳率区块 (L-05) */}
      <div style={{ marginTop: 12, paddingTop: 8, borderTop: "1px solid #333" }}>
        <div style={{ fontSize: 12, color: "#aaa", marginBottom: 4 }}>AI 建议采纳率</div>
        {adoptionError && <p style={{ color: "#ff453a", fontSize: 12, margin: 0 }}>采纳率加载失败</p>}
        {!adoptionError && !adoption && <p style={{ color: "#aaa", fontSize: 12, margin: 0 }}>采纳率加载中...</p>}
        {!adoptionError && adoption && (
          <div style={{ fontSize: 12, display: "flex", flexWrap: "wrap", gap: 8 }}>
            <span>总建议数: <strong>{adoption.total}</strong></span>
            <span style={{ color: "#30d158" }}>已采纳: <strong>{adoption.accepted}</strong></span>
            <span style={{ color: "#ff453a" }}>已拒绝: <strong>{adoption.rejected}</strong></span>
            <span style={{ color: "#aaa" }}>待处理: <strong>{adoption.pending}</strong></span>
            <span>采纳率: <strong>{Math.round(adoption.rate * 100)}%</strong></span>
          </div>
        )}
      </div>
    </div>
  );
}
