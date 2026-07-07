import { render, fireEvent, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { GroupToolbar } from "./GroupToolbar";

const base = {
  grouped: false,
  hasActiveGroup: false,
  groupOptions: [] as { id: number; label: string }[],
  activeGroupId: 0,
  onNew: vi.fn(), onJoin: vi.fn(), onLeave: vi.fn(),
  onDelete: vi.fn(), onDuplicate: vi.fn(),
  onMoveLeft: vi.fn(), onMoveRight: vi.fn(), onDissolve: vi.fn(),
  onSelectGroup: vi.fn(),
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

  // 用户要求按钮缩减到 2/3 尺寸，fontSize:12 + minHeight:30
  it("按钮内联 fontSize=12px minHeight=30px（缩减到 2/3 尺寸）", () => {
    render(<GroupToolbar {...base} grouped={true} />);
    const buttons = screen.getAllByRole("button");
    for (const btn of buttons) {
      expect(btn.style.fontSize).toBe("12px");
      expect(btn.style.minHeight).toBe("30px");
    }
  });

  // ---- 审核 P0 修复：多组场景目标组选择下拉框 ----
  it("未分组且有多个组时: 显示目标组下拉框", () => {
    render(<GroupToolbar {...base} hasActiveGroup={true} groupOptions={[
      { id: 10, label: "组 #10" },
      { id: 20, label: "组 #20" },
    ]} activeGroupId={10} />);
    const select = screen.getByRole("combobox", { name: "选择目标组" });
    expect(select).toBeTruthy();
    expect((select as HTMLSelectElement).value).toBe("10");
  });

  it("切换下拉框选项调用 onSelectGroup", () => {
    const onSelectGroup = vi.fn();
    render(<GroupToolbar {...base} hasActiveGroup={true} groupOptions={[
      { id: 10, label: "组 #10" },
      { id: 20, label: "组 #20" },
    ]} activeGroupId={10} onSelectGroup={onSelectGroup} />);
    fireEvent.change(screen.getByRole("combobox", { name: "选择目标组" }), { target: { value: "20" } });
    expect(onSelectGroup).toHaveBeenCalledWith(20);
  });

  it("已分组片段: 不显示目标组下拉框（加入按钮 disabled 无意义）", () => {
    render(<GroupToolbar {...base} grouped={true} hasActiveGroup={true} groupOptions={[
      { id: 10, label: "组 #10" },
    ]} activeGroupId={10} />);
    expect(screen.queryByRole("combobox", { name: "选择目标组" })).not.toBeInTheDocument();
  });

  it("下拉框 fontSize=16px 防 iOS Safari 聚焦缩放", () => {
    render(<GroupToolbar {...base} hasActiveGroup={true} groupOptions={[
      { id: 10, label: "组 #10" },
    ]} activeGroupId={10} />);
    const select = screen.getByRole("combobox", { name: "选择目标组" }) as HTMLSelectElement;
    expect(select.style.fontSize).toBe("16px");
  });
});
