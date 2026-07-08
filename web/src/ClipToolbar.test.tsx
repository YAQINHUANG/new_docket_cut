import { render, fireEvent, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { ClipToolbar } from "./ClipToolbar";

describe("ClipToolbar", () => {
  it("calls callbacks when buttons clicked", () => {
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
    expect(screen.getByText("复制片段")).toBeDisabled();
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

  // 用户要求按钮缩减到 2/3 尺寸：minHeight:30, fontSize:12, padding:"4px 8px"
  it("所有按钮 minHeight=30px fontSize=12px（缩减到 2/3 尺寸）", () => {
    render(<ClipToolbar hasClip={true} onSplit={() => {}} onDelete={() => {}} onReplace={() => {}} />);
    const buttons = screen.getAllByRole("button");
    for (const btn of buttons) {
      expect(btn.style.minHeight).toBe("30px");
      expect(btn.style.fontSize).toBe("12px");
    }
  });

  // ---- v2.8 切片95 O-11：变换模式按钮 ----
  it("点击 ✋ 变换按钮 → onToggleTransformMode 被调用（取反当前模式）", () => {
    const onToggleTransformMode = vi.fn();
    render(<ClipToolbar hasClip={true} transformMode={false} onToggleTransformMode={onToggleTransformMode} />);
    const btn = screen.getByRole("button", { name: /变换模式/i });
    fireEvent.click(btn);
    // 当前 transformMode=false → 取反为 true
    expect(onToggleTransformMode).toHaveBeenCalledWith(true);
  });

  it("变换模式激活时 ✋ 按钮高亮（background 为强调色）", () => {
    render(<ClipToolbar hasClip={true} transformMode={true} onToggleTransformMode={() => {}} />);
    const btn = screen.getByRole("button", { name: /变换模式/i });
    // 激活态：背景为强调色（jsdom 会把 #4a90d9 序列化为 rgb 形式，用正则匹配）
    expect(btn.style.background).toMatch(/#4a90d9|rgb\(74,\s*144,\s*217\)/);
    expect(btn.style.color).toBe("white");
  });

  // ---- v2.8 切片97 测试盲区补全 ----
  it("hasClip=false 时 ✋ 变换按钮也 disabled（与剪辑相关按钮一致）", () => {
    render(<ClipToolbar hasClip={false} transformMode={false} onToggleTransformMode={() => {}} />);
    const btn = screen.getByRole("button", { name: /变换模式/i });
    expect(btn).toBeDisabled();
  });

  it("transformMode 激活时 ✋ 按钮再次点击 → onToggleTransformMode(false) 取反", () => {
    const onToggleTransformMode = vi.fn();
    render(<ClipToolbar hasClip={true} transformMode={true} onToggleTransformMode={onToggleTransformMode} />);
    fireEvent.click(screen.getByRole("button", { name: /变换模式/i }));
    // 当前 transformMode=true → 取反为 false
    expect(onToggleTransformMode).toHaveBeenCalledWith(false);
  });

  it("未传 transformMode 时默认 false → 点击调用 onToggleTransformMode(true)", () => {
    const onToggleTransformMode = vi.fn();
    render(<ClipToolbar hasClip={true} onToggleTransformMode={onToggleTransformMode} />);
    fireEvent.click(screen.getByRole("button", { name: /变换模式/i }));
    expect(onToggleTransformMode).toHaveBeenCalledWith(true);
  });

  it("变换按钮带 title 属性（可访问性，与其他按钮一致）", () => {
    render(<ClipToolbar hasClip={true} transformMode={false} onToggleTransformMode={() => {}} />);
    const btn = screen.getByRole("button", { name: /变换模式/i });
    expect(btn.getAttribute("title")).toBe("变换模式");
  });

  it("未传 onToggleTransformMode 时点击变换按钮不抛错（防御）", () => {
    render(<ClipToolbar hasClip={true} transformMode={false} />);
    expect(() => {
      fireEvent.click(screen.getByRole("button", { name: /变换模式/i }));
    }).not.toThrow();
  });

  it("变换按钮 disabled 时点击不调用 onToggleTransformMode", () => {
    const onToggleTransformMode = vi.fn();
    render(<ClipToolbar hasClip={false} transformMode={false} onToggleTransformMode={onToggleTransformMode} />);
    const btn = screen.getByRole("button", { name: /变换模式/i });
    expect(btn).toBeDisabled();
    fireEvent.click(btn);
    // disabled 按钮点击不会触发 onClick
    expect(onToggleTransformMode).not.toHaveBeenCalled();
  });
});
