import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TitleBar } from "./TitleBar";

afterEach(cleanup);

describe("TitleBar", () => {
  it("has no focus switch", () => {
    render(<TitleBar tab="build" onTab={vi.fn()} />);
    expect(screen.queryByRole("radiogroup", { name: "Focus" })).toBeNull();
    expect(screen.queryByRole("radio", { name: "List" })).toBeNull();
    expect(screen.queryByRole("radio", { name: "Board" })).toBeNull();
  });

  it("keeps Plan and Build, and onTab works", () => {
    const onTab = vi.fn();
    render(<TitleBar tab="build" onTab={onTab} />);
    expect(screen.getAllByRole("radio").map((r) => r.textContent)).toEqual(["Plan", "Build"]);
    fireEvent.click(screen.getByRole("radio", { name: "Plan" }));
    expect(onTab).toHaveBeenCalledWith("plan");
  });
});
