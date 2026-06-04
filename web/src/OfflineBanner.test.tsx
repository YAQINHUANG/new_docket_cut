import { render, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { OfflineBanner } from "./OfflineBanner";

describe("OfflineBanner", () => {
  it("online=true 不渲染任何内容", () => {
    const onReadonly = vi.fn();
    const { container } = render(<OfflineBanner online={true} onReadonly={onReadonly} />);
    expect(container.innerHTML).toBe("");
  });

  it("online=false 显示断网只读提示", () => {
    const onReadonly = vi.fn();
    render(<OfflineBanner online={false} onReadonly={onReadonly} />);
    expect(screen.getByText(/断开/)).toBeTruthy();
    expect(screen.getByText(/只读/)).toBeTruthy();
    expect(onReadonly).toHaveBeenCalledWith(true);
  });
});
