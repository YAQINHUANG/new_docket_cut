import { describe, it, expect, vi, afterEach } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { ErrorBoundary } from "./ErrorBoundary";

// P2-V30-TC-1：ErrorBoundary 渲染崩溃兜底 UI 测试
// 故意抛错的子组件，用于触发 ErrorBoundary 的 getDerivedStateFromError
function ThrowOnRender({ error }: { error: Error }) {
  if (error) throw error;
  return null;
}

describe("ErrorBoundary", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("渲染子组件抛错时显示兜底 UI", () => {
    // 静默 React/ErrorBoundary 的 console.error 输出
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});
    render(
      <ErrorBoundary>
        <ThrowOnRender error={new Error("test crash")} />
      </ErrorBoundary>,
    );
    expect(screen.getByText("出错了")).toBeInTheDocument();
    expect(screen.getByText(/应用遇到意外错误/)).toBeInTheDocument();
    expect(screen.getByText("刷新页面")).toBeInTheDocument();
    spy.mockRestore();
  });

  it("点击「刷新页面」按钮调用 window.location.reload", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const reloadSpy = vi.fn();
    Object.defineProperty(window, "location", {
      value: { reload: reloadSpy },
      writable: true,
    });
    render(
      <ErrorBoundary>
        <ThrowOnRender error={new Error("test crash")} />
      </ErrorBoundary>,
    );
    fireEvent.click(screen.getByText("刷新页面"));
    expect(reloadSpy).toHaveBeenCalledTimes(1);
  });

  it("子组件抛错时记录 console.error（开发者日志）", () => {
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});
    render(
      <ErrorBoundary>
        <ThrowOnRender error={new Error("test crash")} />
      </ErrorBoundary>,
    );
    // ErrorBoundary.componentDidCatch + React 自身错误日志均会调用 console.error
    expect(spy).toHaveBeenCalled();
  });

  it("无错误时正常渲染子组件", () => {
    render(
      <ErrorBoundary>
        <div data-testid="child">child content</div>
      </ErrorBoundary>,
    );
    expect(screen.getByTestId("child")).toBeInTheDocument();
  });
});
