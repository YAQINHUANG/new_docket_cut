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
});
