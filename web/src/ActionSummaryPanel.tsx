import { useEffect, useState, useRef, useCallback, memo } from "react";
import { getActionSummary, getAdoptionRate, getActionTimeline } from "./api";
import type { ActionSummary, AdoptionRate, UserAction } from "./api";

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

// v5.35 C-8/D-8: 操作类型 → 时间轴点颜色映射
// canvas 2D context 不支持 CSS 变量，因此保留 TS 常量作为 CSS 变量 --color-viz-* 的镜像。
// 单一数据源：app.css 中 :root 定义的 --color-viz-* 与本常量值保持一致；
// 跨主题一致性：深色/浅色模式使用相同值（app.css 不在 [data-theme="light"] 覆盖）。
// 修改任一处时需同步另一处。DOM 元素应使用 var(--color-viz-*)，canvas 渲染使用本常量。
const ACTION_COLORS: Record<string, string> = {
  split: "#0a84ff",       // 蓝   (--color-viz-split)
  delete: "#ff453a",      // 红   (--color-viz-delete)
  merge: "#30d158",       // 绿   (--color-viz-merge)
  move: "#ff9500",        // 橙   (--color-viz-move)
  duplicate: "#bf5af2",   // 紫   (--color-viz-duplicate)
  transform: "#5ac8fa",   // 青   (--color-viz-transform)
  speed: "#ffd60a",       // 黄   (--color-viz-speed)
  volume: "#ff375f",      // 粉   (--color-viz-volume)
  freeze: "#64d2ff",      // 浅蓝 (--color-viz-freeze)
  reverse: "#00875a",     // 深绿 (--color-viz-reverse)
  batch_delete: "#a02020",// 深红 (--color-viz-batch-delete)
};

function actionColor(type: string): string {
  // canvas fallback 与 --color-viz-fallback 镜像
  return ACTION_COLORS[type] ?? "#888";
}

// ISO 时间字符串 → 可读格式（与 ExportedList 风格一致）
function fmtTime(s: string): string {
  return s ? s.replace("T", " ").replace("Z", "") : "";
}

// 操作摘要面板：展示项目操作统计与最近操作，为后续 AI 功能提供可视化基础 (L-07)
// L-05 增强：新增「AI 建议采纳率」区块，展示 AI 学习效果
// 阶段4 增强：新增「操作时间轴」canvas 可视化，按时间排列操作点并按类型着色
export const ActionSummaryPanel = memo(function ActionSummaryPanel({ projectId, onClose }: { projectId: number; onClose: () => void }) {
  const [data, setData] = useState<ActionSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);
  // AI 建议采纳率状态 (L-05)
  const [adoption, setAdoption] = useState<AdoptionRate | null>(null);
  const [adoptionError, setAdoptionError] = useState(false);
  // 操作时间轴状态（阶段4 新增）
  const [timeline, setTimeline] = useState<UserAction[] | null>(null);
  const [timelineLoading, setTimelineLoading] = useState(true);
  // 时间轴加载失败 UI 反馈（阶段4 第三轮审核 修复 4）
  const [timelineError, setTimelineError] = useState<string | null>(null);
  // 时间轴点击 hover 操作点（阶段4 第三轮审核 修复 1）
  const [hoverAction, setHoverAction] = useState<{ action: UserAction; x: number } | null>(null);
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

  // 加载操作时间轴数据（阶段4 新增；阶段4 第三轮审核 修复 4：失败时设置 timelineError 提供 UI 反馈）
  useEffect(() => {
    let cancelled = false;
    setTimelineLoading(true);
    setTimelineError(null);
    getActionTimeline(projectId)
      .then((r) => { if (!cancelled && mountedRef.current) { setTimeline(r); setTimelineLoading(false); } })
      .catch(() => { if (!cancelled && mountedRef.current) { setTimeline(null); setTimelineError("时间轴加载失败"); setTimelineLoading(false); } });
    return () => { cancelled = true; };
  }, [projectId]);

  // ---- 时间轴 canvas 绘制 ----
  const tlCanvasRef = useRef<HTMLCanvasElement>(null);
  const tlContainerRef = useRef<HTMLDivElement>(null);
  const [tlWidth, setTlWidth] = useState(320); // 容器宽度，默认 320，ResizeObserver 更新
  // 命中检测缓存（阶段4 第三轮审核 修复 1）：onPointerDown 时无需重新计算 valid/range
  const tlValidRef = useRef<{ t: number; a: UserAction }[]>([]);
  const tlRangeRef = useRef<{ min: number; max: number }>({ min: 0, max: 0 });

  // 测量容器宽度（自适应）
  useEffect(() => {
    const el = tlContainerRef.current;
    if (!el) return;
    // 特性检测：旧 WebView 不支持 ResizeObserver 会崩 (M-3，与 PreviewPlayer/Timeline 一致)
    if (typeof ResizeObserver === "undefined") return;
    const update = () => {
      const w = el.offsetWidth;
      if (w > 0) setTlWidth(w);
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  // 毫秒时间戳 → mm:ss 格式（阶段4 第三轮审核 修复 3：时间轴时间刻度标签）
  function fmtClock(ms: number): string {
    const total = Math.floor(ms / 1000);
    const mm = Math.floor(total / 60);
    const ss = total % 60;
    return `${String(mm).padStart(2, "0")}:${String(ss).padStart(2, "0")}`;
  }

  const drawTimeline = useCallback(() => {
    const canvas = tlCanvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    // 高 DPI 适配：逻辑坐标保持 W/H，绘图缓冲乘 dpr (L1)
    const dpr = typeof window !== "undefined" ? (window.devicePixelRatio || 1) : 1;
    const W = tlWidth;
    const H = 60;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);
    // 底色（镜像 --color-viz-timeline-bg，canvas 不支持 CSS 变量）
    ctx.fillStyle = "#2c2c2e";
    ctx.fillRect(0, 0, W, H);
    if (!timeline || timeline.length === 0) {
      tlValidRef.current = [];
      tlRangeRef.current = { min: 0, max: 0 };
      return;
    }
    // 时间范围：首尾操作的时间戳。
    // 保留元素本身避免索引错位：用 .map().filter() 时 times.length 可能 < timeline.length，
    // times[i] 与 timeline[i] 不再一一对应，颜色会张冠李戴(M2)。改为保留 action 引用，直接取 valid[i].a.action_type。
    const valid = timeline
      .map((a) => ({ t: new Date(a.created_at).getTime(), a }))
      .filter((x) => !isNaN(x.t));
    if (valid.length === 0) {
      tlValidRef.current = [];
      tlRangeRef.current = { min: 0, max: 0 };
      return;
    }
    const tMin = Math.min(...valid.map((v) => v.t));
    const tMax = Math.max(...valid.map((v) => v.t));
    // 缓存供 onPointerDown 命中检测使用（修复 1）
    tlValidRef.current = valid;
    tlRangeRef.current = { min: tMin, max: tMax };
    const span = tMax - tMin;
    const y = H / 2;
    const dotSize = 6;
    valid.forEach(({ t, a }) => {
      const x = span > 0 ? ((t - tMin) / span) * (W - dotSize) + dotSize / 2 : W / 2;
      ctx.fillStyle = actionColor(a.action_type);
      ctx.fillRect(x - dotSize / 2, y - dotSize / 2, dotSize, dotSize);
    });
    // 时间刻度标签（阶段4 第三轮审核 修复 3）：0% / 25% / 50% / 75% / 100% 位置
    // 颜色镜像 --color-viz-fallback，canvas 不支持 CSS 变量
    ctx.fillStyle = "#888";
    ctx.font = "10px sans-serif";
    const ticks = [0, 0.25, 0.5, 0.75, 1];
    ticks.forEach((ratio) => {
      const t = tMin + Math.round(span * ratio);
      const x = span > 0 ? ratio * (W - dotSize) + dotSize / 2 : W / 2;
      // 文本居中：避免溢出左/右边界
      const label = fmtClock(t - tMin);
      const textW = ctx.measureText(label).width;
      let tx = x - textW / 2;
      if (tx < 0) tx = 0;
      if (tx + textW > W) tx = W - textW;
      ctx.fillText(label, tx, H - 4);
    });
  }, [timeline, tlWidth]);

  useEffect(() => { drawTimeline(); }, [drawTimeline]);

  // 点击 canvas 命中操作点（阶段4 第三轮审核 修复 1）：容差 ±10px
  const handleTimelinePointerDown = useCallback((e: React.PointerEvent<HTMLCanvasElement>) => {
    const canvas = tlCanvasRef.current;
    if (!canvas) return;
    const rect = canvas.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const W = rect.width;
    const valid = tlValidRef.current;
    const { min, max } = tlRangeRef.current;
    const span = max - min;
    if (valid.length === 0) return;
    const dotSize = 6;
    let bestIdx = -1;
    let bestDist = Infinity;
    valid.forEach(({ t }, i) => {
      const px = span > 0 ? ((t - min) / span) * (W - dotSize) + dotSize / 2 : W / 2;
      const dist = Math.abs(px - x);
      if (dist < bestDist) { bestDist = dist; bestIdx = i; }
    });
    if (bestIdx >= 0 && bestDist <= 10) {
      setHoverAction({ action: valid[bestIdx].a, x });
    } else {
      setHoverAction(null);
    }
  }, []);

  return (
    <div style={{
      background: "var(--color-surface)",
      borderRadius: 10,
      padding: 12,
      marginTop: 8,
      border: "1px solid var(--color-border)",
    }}>
      <div style={{ display: "flex", alignItems: "center", marginBottom: 8 }}>
        <h4 style={{ margin: 0 }}>操作摘要</h4>
        <button onClick={onClose} style={{ marginLeft: "auto", fontSize: 12 }}>关闭</button>
      </div>

      {loading && <p style={{ color: "var(--color-text-muted)", fontSize: 13, margin: 0 }}>加载中...</p>}
      {error && <p style={{ color: "var(--color-viz-delete)", fontSize: 13, margin: 0 }}>加载失败</p>}

      {!loading && !error && data && (
        <>
          <div style={{ fontSize: 13, marginBottom: 8 }}>
            总操作数: <strong>{data.total ?? 0}</strong>
          </div>

          {Object.keys(data.by_type ?? {}).length > 0 && (
            <div style={{ marginBottom: 8 }}>
              <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginBottom: 4 }}>按类型统计</div>
              <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
                {Object.entries(data.by_type).map(([type, count]) => (
                  <span key={type} style={{
                    fontSize: 12,
                    background: "var(--color-surface-3)",
                    padding: "2px 8px",
                    borderRadius: 8,
                    display: "inline-flex",
                    alignItems: "center",
                  }}>
                    {/* 颜色编码色块（阶段4 第三轮审核 修复 2）：与时间轴点颜色一致 */}
                    <span style={{ display: "inline-block", width: 8, height: 8, background: actionColor(type), marginRight: 4, borderRadius: 2 }} />
                    {actionLabel(type)}: {count}次
                  </span>
                ))}
              </div>
            </div>
          )}

          {(data.top_actions ?? []).length > 0 && (
            <div>
              <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginBottom: 4 }}>最近操作</div>
              {(data.top_actions ?? []).slice(0, 5).map((a) => (
                <div key={a.id} style={{
                  fontSize: 12,
                  padding: "4px 0",
                  borderTop: "1px solid var(--color-border)",
                  display: "flex",
                  gap: 8,
                  flexWrap: "wrap",
                }}>
                  <span style={{ color: "var(--color-text-muted)" }}>{fmtTime(a.created_at)}</span>
                  <span>{actionLabel(a.action_type)}</span>
                  <span style={{ color: "var(--color-text-muted)" }}>#{a.clip_id}</span>
                </div>
              ))}
            </div>
          )}
        </>
      )}

      {/* AI 建议采纳率区块 (L-05) */}
      <div style={{ marginTop: 12, paddingTop: 8, borderTop: "1px solid var(--color-border)" }}>
        <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginBottom: 4 }}>AI 建议采纳率</div>
        {adoptionError && <p style={{ color: "var(--color-viz-delete)", fontSize: 12, margin: 0 }}>采纳率加载失败</p>}
        {!adoptionError && !adoption && <p style={{ color: "var(--color-text-muted)", fontSize: 12, margin: 0 }}>采纳率加载中...</p>}
        {!adoptionError && adoption && (
          <div style={{ fontSize: 12, display: "flex", flexWrap: "wrap", gap: 8 }}>
            <span>总建议数: <strong>{adoption.total}</strong></span>
            <span style={{ color: "var(--color-viz-merge)" }}>已采纳: <strong>{adoption.accepted}</strong></span>
            <span style={{ color: "var(--color-viz-delete)" }}>已拒绝: <strong>{adoption.rejected}</strong></span>
            <span style={{ color: "var(--color-text-muted)" }}>待处理: <strong>{adoption.pending}</strong></span>
            {/* 防 NaN：total=0 时后端兜底 rate=0，前端再防御避免 "NaN%" 渲染（P2-F3） */}
            <span>采纳率: <strong>{Math.round((Number.isFinite(adoption.rate) ? adoption.rate : 0) * 100)}%</strong></span>
          </div>
        )}
      </div>

      {/* 操作时间轴可视化（阶段4 新增）：canvas 按时间排列操作点，颜色区分类型 */}
      <div style={{ marginTop: 12, paddingTop: 8, borderTop: "1px solid var(--color-border)" }}>
        <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginBottom: 4 }}>操作时间轴</div>
        {timelineLoading && <p style={{ color: "var(--color-text-muted)", fontSize: 12, margin: 0 }}>加载时间轴...</p>}
        {/* 时间轴加载失败 UI 反馈（阶段4 第三轮审核 修复 4） */}
        {!timelineLoading && timelineError && (
          <div style={{ padding: 12, color: "var(--color-viz-warning-text)", fontSize: 12 }}>{timelineError}</div>
        )}
        {!timelineLoading && !timelineError && (
          <div ref={tlContainerRef} style={{ width: "100%", position: "relative" }}>
            {/* 高 DPI 适配：绘图缓冲乘 dpr，CSS 尺寸保持 100% × 60px (L1) */}
            {/* 阶段4 第三轮审核 修复 1：onPointerDown 命中检测 + 修复 5：aria-label */}
            <canvas
              ref={tlCanvasRef}
              width={tlWidth * (typeof window !== "undefined" ? (window.devicePixelRatio || 1) : 1)}
              height={60 * (typeof window !== "undefined" ? (window.devicePixelRatio || 1) : 1)}
              style={{ width: "100%", height: 60, display: "block", borderRadius: 4, touchAction: "none" }}
              aria-label="操作时间轴，按时间排列的操作点，可点击查看详情"
              onPointerDown={handleTimelinePointerDown}
              onPointerLeave={() => setHoverAction(null)}
            />
            {/* 点击命中后显示详情 tooltip（阶段4 第三轮审核 修复 1） */}
            {hoverAction && (
              <div style={{
                position: "absolute",
                left: Math.min(Math.max(hoverAction.x - 60, 0), tlWidth - 120),
                top: 0,
                background: "var(--color-surface-3)",
                color: "var(--color-text-h)",
                fontSize: 11,
                padding: "4px 8px",
                borderRadius: 4,
                pointerEvents: "none",
                whiteSpace: "nowrap",
                boxShadow: "0 2px 6px rgba(0,0,0,0.4)",
              }}>
                <div>{actionLabel(hoverAction.action.action_type)} #{hoverAction.action.clip_id}</div>
                <div style={{ color: "var(--color-text)" }}>{fmtTime(hoverAction.action.created_at)}</div>
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
});
