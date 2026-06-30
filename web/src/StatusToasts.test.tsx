import { render, fireEvent, screen } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { StatusToasts } from "./StatusToasts";
import type { Source } from "./api";

// F-07 源重链：测试 StatusToasts 组件的重链按钮交互
// 改造后使用内联输入框模式（避免 window.prompt），点击"重链"展开 input + 确认/取消按钮
describe("StatusToasts 源重链 (F-07)", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("F-07: 缺失源显示重链按钮，点击后展开输入框，输入新路径确认调用 onRelink", () => {
    const onRelink = vi.fn();
    const sources: Source[] = [
      { id: 5, status: "missing", proxy_path: "", duration_sec: 5, path: "/media/missing.mp4" },
    ];
    render(<StatusToasts sources={sources} storageLow={false} onRelink={onRelink} />);
    // 点击重链按钮 → 展开内联输入框
    fireEvent.click(screen.getByText("重链"));
    // 输入新路径
    const input = screen.getByPlaceholderText("输入新路径") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/media/new.mp4" } });
    // 点击确认
    fireEvent.click(screen.getByText("确认"));
    // 应调用 onRelink(sourceId=5, newPath="/media/new.mp4")
    expect(onRelink).toHaveBeenCalledWith(5, "/media/new.mp4");
  });

  it("F-07: 点击取消不调用 onRelink", () => {
    const onRelink = vi.fn();
    const sources: Source[] = [
      { id: 5, status: "missing", proxy_path: "", duration_sec: 5, path: "/media/missing.mp4" },
    ];
    render(<StatusToasts sources={sources} storageLow={false} onRelink={onRelink} />);
    // 点击重链 → 展开输入框
    fireEvent.click(screen.getByText("重链"));
    // 输入路径后点击取消
    const input = screen.getByPlaceholderText("输入新路径") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/media/new.mp4" } });
    fireEvent.click(screen.getByText("取消"));
    expect(onRelink).not.toHaveBeenCalled();
  });

  it("F-07: 确认时输入空白路径不调用 onRelink", () => {
    const onRelink = vi.fn();
    const sources: Source[] = [
      { id: 5, status: "missing", proxy_path: "", duration_sec: 5, path: "/media/missing.mp4" },
    ];
    render(<StatusToasts sources={sources} storageLow={false} onRelink={onRelink} />);
    // 点击重链 → 展开输入框
    fireEvent.click(screen.getByText("重链"));
    // 不输入任何内容，直接点击确认（空白路径应被拒绝）
    fireEvent.click(screen.getByText("确认"));
    expect(onRelink).not.toHaveBeenCalled();
  });

  it("F-07: 无 onRelink 时回退到 onRetry（兼容旧接口）", () => {
    const onRetry = vi.fn();
    const sources: Source[] = [
      { id: 5, status: "missing", proxy_path: "", duration_sec: 5, path: "/media/missing.mp4" },
    ];
    render(<StatusToasts sources={sources} storageLow={false} onRetry={onRetry} />);
    // 无 onRelink 时显示「重试」按钮并回退到 onRetry
    fireEvent.click(screen.getByText("重试"));
    expect(onRetry).toHaveBeenCalled();
  });

  it("F-07: failed 状态源不显示重链按钮（仅 missing 显示）", () => {
    const onRelink = vi.fn();
    const sources: Source[] = [
      { id: 5, status: "failed", proxy_path: "", duration_sec: 5, path: "/media/failed.mp4" },
    ];
    render(<StatusToasts sources={sources} storageLow={false} onRelink={onRelink} />);
    // failed 状态不应显示重链按钮
    expect(screen.queryByText("重链")).not.toBeInTheDocument();
  });

  // ---- 切片35 Task 1.2 Enter/Escape 按键交互 ----
  it("F-07: 输入路径后按 Enter 调用 onRelink", () => {
    const onRelink = vi.fn();
    const sources: Source[] = [
      { id: 5, status: "missing", proxy_path: "", duration_sec: 5, path: "/media/missing.mp4" },
    ];
    render(<StatusToasts sources={sources} storageLow={false} onRelink={onRelink} />);
    fireEvent.click(screen.getByText("重链"));
    const input = screen.getByPlaceholderText("输入新路径") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/media/new.mp4" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onRelink).toHaveBeenCalledWith(5, "/media/new.mp4");
  });

  it("F-07: 输入路径后按 Escape 取消，不调用 onRelink", () => {
    const onRelink = vi.fn();
    const sources: Source[] = [
      { id: 5, status: "missing", proxy_path: "", duration_sec: 5, path: "/media/missing.mp4" },
    ];
    render(<StatusToasts sources={sources} storageLow={false} onRelink={onRelink} />);
    fireEvent.click(screen.getByText("重链"));
    const input = screen.getByPlaceholderText("输入新路径") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/media/new.mp4" } });
    fireEvent.keyDown(input, { key: "Escape" });
    expect(onRelink).not.toHaveBeenCalled();
    // 取消后重链按钮重新可见
    expect(screen.getByText("重链")).toBeInTheDocument();
  });

  // ---- 切片35 Task 1.2 onRetry 回退按钮文案 ----
  it("F-07: 无 onRelink 时回退按钮文案为「重试」而非「重链」", () => {
    const onRetry = vi.fn();
    const sources: Source[] = [
      { id: 5, status: "missing", proxy_path: "", duration_sec: 5, path: "/media/missing.mp4" },
    ];
    render(<StatusToasts sources={sources} storageLow={false} onRetry={onRetry} />);
    expect(screen.getByText("重试")).toBeTruthy();
    expect(screen.queryByText("重链")).toBeNull();
  });
});
