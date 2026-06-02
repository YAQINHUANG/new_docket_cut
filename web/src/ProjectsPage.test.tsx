import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { ProjectsPage } from "./ProjectsPage";

vi.mock("./api", () => ({
  listProjects: vi.fn().mockResolvedValue([{ id: 1, name: "Alpha" }]),
  createProject: vi.fn().mockResolvedValue({ id: 2, name: "Beta" }),
}));

describe("ProjectsPage", () => {
  it("lists projects and opens one", async () => {
    const onOpen = vi.fn();
    render(<ProjectsPage onOpen={onOpen} />);
    await waitFor(() => screen.getByText("Alpha"));
    fireEvent.click(screen.getByText("Alpha"));
    expect(onOpen).toHaveBeenCalledWith(1);
  });
});
