// 断网只读条：online=false 时渲染顶部条（online 状态由父组件健康检查维护，仅做展示）。
export function OfflineBanner({ online }: { online: boolean }) {
  if (online) return null;
  return (
    <div role="alert" aria-live="assertive" style={{ background: "var(--color-error)", color: "var(--color-accent-text)", textAlign: "center", padding: "6px", fontSize: 13, fontWeight: "bold" }}>
      网络已断开 · 只读模式
    </div>
  );
}
