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
});
