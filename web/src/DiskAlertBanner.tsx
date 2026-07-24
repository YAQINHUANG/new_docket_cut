// 磁盘空间告警 banner (v5.11 P-06 完整实现)
// 当 SSD 余量 < 配置阈值时显示黄色告警条，提示用户手动清理或转移 proxy/缓存到 HDD。
// 系统不自动删除任何文件，仅提示手动操作。
// dismiss 状态仅 sessionStorage（不持久化，重启后重新提示），避免用户长期忽略告警。
// mountedRef 守卫防止卸载后 setState；aria-live="polite" + role="alert" 保证屏幕阅读器播报。
import { memo, useEffect, useRef, useState } from "react";

interface DiskAlertBannerProps {
  // low=true 时显示告警（剩余空间 < 阈值）
  low: boolean;
  // 当前剩余空间百分比（0-100），用于文案展示
  freePercent: number;
  // 告警阈值（GB），用于文案展示
  thresholdGB: number;
  // 点击「立即清理」回调（通常跳转到 StoragePanel 的清理按钮）
  onCleanup?: () => void;
  // 点击「关闭」回调（可由父组件记录额外状态，本组件自身已用 sessionStorage 记录）
  onDismiss?: () => void;
}

// sessionStorage key：记录本次会话内用户已 dismiss 告警
// 仅 sessionStorage 不持久化，重启浏览器/新会话后重新提示
const DISMISS_KEY = "v511_disk_alert_dismissed";

// 读取 dismiss 状态（仅在客户端运行；SSR 不适用本组件）
function readDismissed(): boolean {
  try {
    return sessionStorage.getItem(DISMISS_KEY) === "1";
  } catch {
    // sessionStorage 不可用（隐私模式/沙箱）时退化为不 dismiss，保证告警可见
    return false;
  }
}

function writeDismissed() {
  try {
    sessionStorage.setItem(DISMISS_KEY, "1");
  } catch {
    // 同上，忽略写入失败
  }
}

export const DiskAlertBanner = memo(function DiskAlertBanner({ low, freePercent, thresholdGB, onCleanup, onDismiss }: DiskAlertBannerProps) {
  // dismissed: 本次会话内是否已 dismiss（懒初始化从 sessionStorage 读取，避免首帧闪烁 P1-2）
  // sessionStorage 在同一标签页内只在用户点击「关闭」时写入，无需在 low 变化时重新读取
  const [dismissed, setDismissed] = useState(() => readDismissed());
  // mountedRef: 卸载守卫，防止 setState on unmounted（参考 v5.9 ExportPage 模式）
  const mountedRef = useRef(true);

  // 仅在 mount/unmount 时维护 mountedRef，避免 low 变化触发 cleanup 将 mountedRef 错误置 false（P1-3）
  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  // 不显示条件：未触发告警 / 已 dismiss
  if (!low || dismissed) return null;

  const handleDismiss = () => {
    if (!mountedRef.current) return;
    writeDismissed();
    setDismissed(true);
    onDismiss?.();
  };

  const handleCleanup = () => {
    if (!mountedRef.current) return;
    onCleanup?.();
  };

  // 文案：阈值 GB + 剩余百分比（保留 1 位小数）
  const thresholdGBText = thresholdGB > 0 ? thresholdGB.toFixed(0) : "未知";
  const freePercentText = freePercent > 0 ? freePercent.toFixed(1) + "%" : "未知";

  return (
    <div
      role="alert"
      aria-live="polite"
      data-testid="disk-alert-banner"
      style={{
        background: "#d4a017",
        color: "var(--color-surface-2)",
        padding: "8px 12px",
        fontSize: 12,
        display: "flex",
        alignItems: "center",
        gap: 8,
        flexWrap: "wrap",
      }}
    >
      <span style={{ flex: 1, minWidth: 200 }}>
        ⚠️ 磁盘剩余空间不足 {freePercentText}（低于阈值 {thresholdGBText}GB），建议手动清理或转移 proxy/缓存到 HDD
      </span>
      <button
        type="button"
        onClick={handleCleanup}
        aria-label="立即清理存储空间"
        style={{
          padding: "6px 12px",
          minHeight: 32,
          fontSize: 12,
          borderRadius: 4,
          border: "1px solid #6a4a0a",
          background: "#fff",
          color: "var(--color-surface-2)",
          cursor: "pointer",
          fontWeight: 600,
        }}
      >
        立即清理
      </button>
      <button
        type="button"
        onClick={handleDismiss}
        aria-label="关闭磁盘空间告警（本次会话不再显示）"
        style={{
          padding: "6px 10px",
          minHeight: 32,
          fontSize: 12,
          borderRadius: 4,
          border: "1px solid #6a4a0a",
          background: "transparent",
          color: "var(--color-surface-2)",
          cursor: "pointer",
        }}
      >
        关闭
      </button>
    </div>
  );
});

