import { render, fireEvent, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { ClipToolbar } from "./ClipToolbar";

describe("ClipToolbar", () => {
  it("点击按钮时调用对应回调", () => {
    const onSplit = vi.fn();
    const onDelete = vi.fn();
    render(<ClipToolbar hasClip={true} onSplit={onSplit} onDelete={onDelete} />);
    fireEvent.click(screen.getByText("分割"));
    expect(onSplit).toHaveBeenCalled();
    fireEvent.click(screen.getByText("删除"));
    expect(onDelete).toHaveBeenCalled();
  });

  it("disables buttons when no clip selected", () => {
    render(<ClipToolbar hasClip={false} />);
    expect(screen.getByText("分割")).toBeDisabled();
    expect(screen.getByText("删除")).toBeDisabled();
    expect(screen.getByText("合并")).toBeDisabled();
    expect(screen.getByText("复制")).toBeDisabled();
  });

  // ---- 切片35 O-23 替换按钮 ----
  it("渲染「替换」按钮且点击调用 onReplace(O-23)", () => {
    const onReplace = vi.fn();
    render(<ClipToolbar hasClip={true} onReplace={onReplace} />);
    const btn = screen.getByRole("button", { name: /replace|替换/i });
    expect(btn).toBeTruthy();
    fireEvent.click(btn);
    expect(onReplace).toHaveBeenCalled();
  });

  it("无选中片段时「替换」按钮 disabled", () => {
    render(<ClipToolbar hasClip={false} onReplace={() => {}} />);
    expect(screen.getByRole("button", { name: /replace|替换/i })).toBeDisabled();
  });

  it("未传 onReplace 时仍渲染「替换」按钮（disabled 状态由 hasClip 控制）", () => {
    render(<ClipToolbar hasClip={true} />);
    expect(screen.getByRole("button", { name: /replace|替换/i })).toBeTruthy();
  });

  // ---- 切片35 Task 1.2 可访问性 ----
  it("所有按钮带 title 属性（可访问性）", () => {
    render(<ClipToolbar hasClip={true} onSplit={() => {}} onDelete={() => {}} onReplace={() => {}} />);
    const buttons = screen.getAllByRole("button");
    expect(buttons.length).toBeGreaterThan(0);
    for (const btn of buttons) {
      const title = btn.getAttribute("title");
      expect(title).toBeTruthy();
      expect(title!.length).toBeGreaterThan(0);
    }
  });

  // v5.35 C-9: minHeight 改为 CSS 变量 var(--toolbar-min-h)
  // 桌面端 :root 默认 30px，移动端 media query (max-width:768px) 覆盖为 44px
  it("所有按钮 minHeight=var(--toolbar-min-h) fontSize=12px（响应式触摸目标）", () => {
    render(<ClipToolbar hasClip={true} onSplit={() => {}} onDelete={() => {}} onReplace={() => {}} />);
    const buttons = screen.getAllByRole("button");
    for (const btn of buttons) {
      expect(btn.style.minHeight).toBe("var(--toolbar-min-h)");
      expect(btn.style.fontSize).toBe("12px");
    }
  });

  // ---- v2.8 切片95 O-11：变换模式按钮（拆分为缩放/旋转两个按钮） ----
  it("点击 🔍 缩放按钮 → onSetTransformMode('scale') 被调用", () => {
    const onSetTransformMode = vi.fn();
    render(<ClipToolbar hasClip={true} transformMode="off" onSetTransformMode={onSetTransformMode} />);
    const btn = screen.getByRole("button", { name: /缩放模式/i });
    fireEvent.click(btn);
    expect(onSetTransformMode).toHaveBeenCalledWith("scale");
  });

  // v5.35 C-8/D-8: 模式激活色改用 CSS 变量 var(--color-viz-mode-*)
  it("缩放模式激活时 🔍 按钮高亮（background 为强调色）", () => {
    render(<ClipToolbar hasClip={true} transformMode="scale" onSetTransformMode={() => {}} />);
    const btn = screen.getByRole("button", { name: /缩放模式/i });
    expect(btn.style.background).toBe("var(--color-viz-mode-scale)");
    expect(btn.style.color).toBe("white");
  });

  it("旋转模式激活时 🔄 按钮高亮（background 为橙色）", () => {
    render(<ClipToolbar hasClip={true} transformMode="rotate" onSetTransformMode={() => {}} />);
    const btn = screen.getByRole("button", { name: /旋转模式/i });
    expect(btn.style.background).toBe("var(--color-viz-mode-rotate)");
    expect(btn.style.color).toBe("white");
  });

  // ---- v2.8 切片97 测试盲区补全 ----
  it("hasClip=false 时缩放/旋转按钮也 disabled（与剪辑相关按钮一致）", () => {
    render(<ClipToolbar hasClip={false} transformMode="off" onSetTransformMode={() => {}} />);
    expect(screen.getByRole("button", { name: /缩放模式/i })).toBeDisabled();
    expect(screen.getByRole("button", { name: /旋转模式/i })).toBeDisabled();
  });

  it("缩放模式激活时再次点击 → onSetTransformMode('off') 关闭", () => {
    const onSetTransformMode = vi.fn();
    render(<ClipToolbar hasClip={true} transformMode="scale" onSetTransformMode={onSetTransformMode} />);
    fireEvent.click(screen.getByRole("button", { name: /缩放模式/i }));
    expect(onSetTransformMode).toHaveBeenCalledWith("off");
  });

  it("点击 🔄 旋转按钮 → onSetTransformMode('rotate') 被调用", () => {
    const onSetTransformMode = vi.fn();
    render(<ClipToolbar hasClip={true} transformMode="off" onSetTransformMode={onSetTransformMode} />);
    fireEvent.click(screen.getByRole("button", { name: /旋转模式/i }));
    expect(onSetTransformMode).toHaveBeenCalledWith("rotate");
  });

  it("缩放/旋转按钮带 title 属性（可访问性，与其他按钮一致）", () => {
    render(<ClipToolbar hasClip={true} transformMode="off" onSetTransformMode={() => {}} />);
    const scaleBtn = screen.getByRole("button", { name: /缩放模式/i });
    const rotateBtn = screen.getByRole("button", { name: /旋转模式/i });
    expect(scaleBtn.getAttribute("title")).toBeTruthy();
    expect(rotateBtn.getAttribute("title")).toBeTruthy();
  });

  it("未传 onSetTransformMode 时点击缩放/旋转按钮不抛错（防御）", () => {
    render(<ClipToolbar hasClip={true} transformMode="off" />);
    expect(() => {
      fireEvent.click(screen.getByRole("button", { name: /缩放模式/i }));
      fireEvent.click(screen.getByRole("button", { name: /旋转模式/i }));
    }).not.toThrow();
  });

  it("缩放/旋转按钮 disabled 时点击不调用 onSetTransformMode", () => {
    const onSetTransformMode = vi.fn();
    render(<ClipToolbar hasClip={false} transformMode="off" onSetTransformMode={onSetTransformMode} />);
    const scaleBtn = screen.getByRole("button", { name: /缩放模式/i });
    expect(scaleBtn).toBeDisabled();
    fireEvent.click(scaleBtn);
    expect(onSetTransformMode).not.toHaveBeenCalled();
  });
});
