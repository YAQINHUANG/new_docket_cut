import { render, screen } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import { OfflineBanner } from "./OfflineBanner";

describe("OfflineBanner", () => {
  it("online=true 不渲染任何内容", () => {
    const { container } = render(<OfflineBanner online={true} />);
    expect(container.innerHTML).toBe("");
  });

  it("online=false 显示断网只读提示", () => {
    render(<OfflineBanner online={false} />);
    expect(screen.getByText(/断开/)).toBeTruthy();
    expect(screen.getByText(/只读/)).toBeTruthy();
  });
});
