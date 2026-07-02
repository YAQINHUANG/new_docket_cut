import { render, fireEvent, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { GroupToolbar } from "./GroupToolbar";

const base = {
  grouped: false,
  hasActiveGroup: false,
  onNew: vi.fn(), onJoin: vi.fn(), onLeave: vi.fn(),
  onDelete: vi.fn(), onDuplicate: vi.fn(),
  onMoveLeft: vi.fn(), onMoveRight: vi.fn(), onDissolve: vi.fn(),
  hasClip: true,
};

describe("GroupToolbar", () => {
  it("未分组片段: 新建分组可用, 组级操作禁用", () => {
    render(<GroupToolbar {...base} />);
    expect((screen.getByRole("button", { name: "新建分组" }) as HTMLButtonElement).disabled).toBe(false);
    expect((screen.getByRole("button", { name: "删除整组" }) as HTMLButtonElement).disabled).toBe(true);
  });
  it("已分组片段: 新建禁用, 组级操作可用", () => {
    const onDelete = vi.fn();
    render(<GroupToolbar {...base} grouped={true} onDelete={onDelete} />);
    expect((screen.getByRole("button", { name: "新建分组" }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole("button", { name: "删除整组" }) as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "删除整组" }));
    expect(onDelete).toHaveBeenCalled();
  });
  it("有活动组且当前未分组: 加入本组可用", () => {
    render(<GroupToolbar {...base} hasActiveGroup={true} />);
    expect((screen.getByRole("button", { name: "加入本组" }) as HTMLButtonElement).disabled).toBe(false);
  });

  // ---- 切片35 Task 1.2 可访问性 ----
  it("所有按钮带 title 属性（可访问性）", () => {
    render(<GroupToolbar {...base} grouped={true} />);
    const buttons = screen.getAllByRole("button");
    expect(buttons.length).toBeGreaterThan(0);
    for (const btn of buttons) {
      const title = btn.getAttribute("title");
      expect(title).toBeTruthy();
      expect(title!.length).toBeGreaterThan(0);
    }
  });

  // P2-F5: 按钮不应内联 fontSize:12，让 app.css 全局 button 规则 font-size:16px 生效（避免 iOS 聚焦放大）
  it("P2-F5: 按钮无内联 fontSize 覆盖（继承全局 16px）", () => {
    render(<GroupToolbar {...base} grouped={true} />);
    const buttons = screen.getAllByRole("button");
    for (const btn of buttons) {
      // 内联 style 不应包含 fontSize，让全局 button { font-size: 16px } 生效
      expect(btn.style.fontSize).toBe("");
    }
  });
});
