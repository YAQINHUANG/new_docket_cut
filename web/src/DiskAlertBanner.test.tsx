// DiskAlertBanner 组件测试 (v5.11 P-06)
// 覆盖：low=true/false 渲染、立即清理/关闭按钮回调、sessionStorage dismiss、卸载守卫
import { render, screen, fireEvent, cleanup } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { DiskAlertBanner } from "./DiskAlertBanner";

describe("DiskAlertBanner", () => {
  beforeEach(() => {
    // 每个测试前清空 sessionStorage，避免上一测试 dismiss 状态泄漏
    sessionStorage.clear();
  });

  afterEach(() => {
    cleanup();
  });

  // 1. low=false 不渲染
  it("low=false 不渲染任何内容", () => {
    const { container } = render(<DiskAlertBanner low={false} freePercent={50} thresholdGB={20} />);
    expect(container.innerHTML).toBe("");
  });

  // 2. low=true 渲染 banner + 「立即清理」/「关闭」按钮
  it("low=true 渲染 banner 与立即清理/关闭按钮", () => {
    render(<DiskAlertBanner low={true} freePercent={15.5} thresholdGB={20} />);
    expect(screen.getByTestId("disk-alert-banner")).toBeInTheDocument();
    // 文案应包含百分比与阈值
    expect(screen.getByText(/15\.5%/)).toBeInTheDocument();
    expect(screen.getByText(/20GB/)).toBeInTheDocument();
    // 应有「立即清理」与「关闭」按钮
    expect(screen.getByLabelText("立即清理存储空间")).toBeInTheDocument();
    expect(screen.getByLabelText(/关闭磁盘空间告警/)).toBeInTheDocument();
  });

  // 3. 点击「关闭」调用 onDismiss + sessionStorage 记录 dismiss 状态
  it("点击关闭调用 onDismiss 并写入 sessionStorage", () => {
    const onDismiss = vi.fn();
    render(<DiskAlertBanner low={true} freePercent={10} thresholdGB={20} onDismiss={onDismiss} />);

    fireEvent.click(screen.getByLabelText(/关闭磁盘空间告警/));
    // onDismiss 应被调用
    expect(onDismiss).toHaveBeenCalledTimes(1);
    // sessionStorage 应记录 dismiss 状态
    expect(sessionStorage.getItem("v511_disk_alert_dismissed")).toBe("1");
  });

  // 4. 点击「立即清理」调用 onCleanup
  it("点击立即清理调用 onCleanup", () => {
    const onCleanup = vi.fn();
    render(<DiskAlertBanner low={true} freePercent={10} thresholdGB={20} onCleanup={onCleanup} />);

    fireEvent.click(screen.getByLabelText("立即清理存储空间"));
    expect(onCleanup).toHaveBeenCalledTimes(1);
  });

  // 5. dismiss 后 banner 不再显示（sessionStorage 已记录）
  it("sessionStorage 已 dismiss 时 low=true 也不渲染", () => {
    // 预先设置 sessionStorage
    sessionStorage.setItem("v511_disk_alert_dismissed", "1");
    const { container } = render(<DiskAlertBanner low={true} freePercent={10} thresholdGB={20} />);
    expect(container.innerHTML).toBe("");
  });

  // 6. 卸载时不 setState（mountedRef 守卫）
  // 验证方式：渲染 → 卸载 → 点击按钮不应抛错（因 banner 已卸载，handler 直接 return）
  it("卸载后调用 handler 不抛错（mountedRef 守卫）", () => {
    const onCleanup = vi.fn();
    const onDismiss = vi.fn();
    const { unmount } = render(<DiskAlertBanner low={true} freePercent={10} thresholdGB={20} onCleanup={onCleanup} onDismiss={onDismiss} />);

    // 拿到按钮引用后卸载
    const cleanupBtn = screen.getByLabelText("立即清理存储空间");
    const dismissBtn = screen.getByLabelText(/关闭磁盘空间告警/);
    unmount();

    // 卸载后点击不应抛错（mountedRef.current=false 时 handler 直接 return）
    expect(() => {
      fireEvent.click(cleanupBtn);
      fireEvent.click(dismissBtn);
    }).not.toThrow();
    // 回调不应被调用（守卫拦截）
    expect(onCleanup).not.toHaveBeenCalled();
    expect(onDismiss).not.toHaveBeenCalled();
  });

  // 7. 可访问性：role="alert" + aria-live="polite"
  it("low=true 时 banner 带 role=alert 与 aria-live=polite", () => {
    render(<DiskAlertBanner low={true} freePercent={10} thresholdGB={20} />);
    const alert = screen.getByRole("alert");
    expect(alert).toBeTruthy();
    expect(alert.getAttribute("aria-live")).toBe("polite");
  });

  // 8. 点击关闭后 banner 消失（state 更新触发 re-render）
  it("点击关闭后 banner 从 DOM 消失", () => {
    render(<DiskAlertBanner low={true} freePercent={10} thresholdGB={20} />);
    expect(screen.getByTestId("disk-alert-banner")).toBeInTheDocument();

    fireEvent.click(screen.getByLabelText(/关闭磁盘空间告警/));
    // banner 应消失
    expect(screen.queryByTestId("disk-alert-banner")).not.toBeInTheDocument();
  });

  // 9. freePercent=0 或负数时文案显示「未知」（边界用例）
  it("freePercent=0 时文案显示未知", () => {
    render(<DiskAlertBanner low={true} freePercent={0} thresholdGB={20} />);
    expect(screen.getByText(/未知/)).toBeInTheDocument();
  });

  // 10. thresholdGB=0 时文案显示「未知」（边界用例，理论上不会出现因为后端 threshold=0 不触发告警）
  it("thresholdGB=0 时文案显示未知", () => {
    render(<DiskAlertBanner low={true} freePercent={10} thresholdGB={0} />);
    expect(screen.getByText(/未知/)).toBeInTheDocument();
  });
});
