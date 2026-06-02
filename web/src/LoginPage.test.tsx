import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { LoginPage } from "./LoginPage";

vi.mock("./api", () => ({ login: vi.fn().mockResolvedValue({ username: "admin" }) }));

describe("LoginPage", () => {
  it("calls onLoggedIn after submit", async () => {
    const onLoggedIn = vi.fn();
    render(<LoginPage onLoggedIn={onLoggedIn} />);
    fireEvent.change(screen.getByPlaceholderText("用户名"), { target: { value: "admin" } });
    fireEvent.change(screen.getByPlaceholderText("密码"), { target: { value: "pw" } });
    fireEvent.click(screen.getByRole("button", { name: "登录" }));
    await waitFor(() => expect(onLoggedIn).toHaveBeenCalled());
  });
});
