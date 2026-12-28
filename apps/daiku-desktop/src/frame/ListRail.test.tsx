import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ListRail } from "./ListRail";

afterEach(cleanup);

const list = <div data-testid="list" />;

describe("ListRail Open board", () => {
  it("is absent without onBoard", () => {
    render(<ListRail tab="build">{list}</ListRail>);
    expect(screen.queryByRole("button", { name: "Open board" })).toBeNull();
  });

  it("calls onBoard without opening the overlay or expanding", () => {
    const onBoard = vi.fn();
    const onExpand = vi.fn();
    const { rerender } = render(
      <ListRail tab="build" onBoard={onBoard}>
        {list}
      </ListRail>,
    );
    const b = screen.getByRole("button", { name: "Open board" });
    expect(b.getAttribute("title")).toBe("Open board");
    fireEvent.click(b);
    expect(onBoard).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId("list")).toBeNull();
    rerender(
      <ListRail tab="build" onBoard={onBoard} onExpand={onExpand}>
        {list}
      </ListRail>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Open board" }));
    expect(onExpand).not.toHaveBeenCalled();
  });

  it("the top button still toggles the overlay or expands", () => {
    const onExpand = vi.fn();
    const { rerender } = render(
      <ListRail tab="build" onBoard={vi.fn()}>
        {list}
      </ListRail>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Open list" }));
    expect(screen.getByTestId("list")).toBeTruthy();
    rerender(
      <ListRail tab="build" onBoard={vi.fn()} onExpand={onExpand}>
        {list}
      </ListRail>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Expand list" }));
    expect(onExpand).toHaveBeenCalledTimes(1);
  });
});
