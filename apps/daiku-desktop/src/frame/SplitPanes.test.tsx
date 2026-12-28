import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { defaultPanes, type Panes } from "./panes";
import { SplitPanes } from "./SplitPanes";

// The real library, in happy-dom: structure, roles and values. No layout here, so no pixels.

function setWidth(w: number) {
  Object.defineProperty(window, "innerWidth", { value: w, configurable: true, writable: true });
}

const withPanes = (o: Partial<Panes>): Panes => ({ ...defaultPanes, ...o });

function mount(fold: "wide" | "folded", panes: Panes = defaultPanes) {
  setWidth(fold === "wide" ? 1500 : 1200);
  return render(
    <SplitPanes
      fold={fold}
      panes={panes}
      dispatch={vi.fn()}
      terminal={<div data-testid="terminal-content" />}
      viewer={<div data-pane="viewer" />}
      list={<div data-pane="list" />}
      tab="build"
    />,
  );
}

const ids = () => Array.from(document.querySelectorAll("[data-panel]")).map((p) => p.id);
const seams = () => Array.from(document.querySelectorAll<HTMLElement>('[role="separator"]'));

afterEach(cleanup);

describe("SplitPanes", () => {
  it("wide: three panels and two separators, each with a value", () => {
    mount("wide");
    expect(ids()).toEqual(["terminal", "viewer", "list"]);
    const s = seams();
    expect(s).toHaveLength(2);
    for (const el of s) {
      expect(el.getAttribute("aria-valuenow")).not.toBeNull();
      expect(Number.isFinite(Number(el.getAttribute("aria-valuenow")))).toBe(true);
      expect(el.getAttribute("aria-label")).toMatch(/^Resize /);
    }
  });

  it("folded: two panels, one separator and the list strip outside the group", () => {
    mount("folded");
    expect(ids()).toEqual(["terminal", "viewer"]);
    expect(seams()).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Open list" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Open list" }).closest("[data-group]")).toBeNull();
  });

  it("wide default: terminal 560 and list 340 of the group, viewer the rest", () => {
    mount("wide");
    // The group is 1500 - 52 = 1448 wide before it is measured.
    const grow = (id: string) =>
      Number.parseFloat((document.getElementById(id) as HTMLElement).style.flexGrow);
    const total = grow("terminal") + grow("viewer") + grow("list");
    expect((grow("terminal") / total) * 1448).toBeCloseTo(560, 0);
    expect((grow("list") / total) * 1448).toBeCloseTo(340, 0);
  });

  it("folded default: the terminal is 45% of the group", () => {
    mount("folded");
    const grow = (id: string) =>
      Number.parseFloat((document.getElementById(id) as HTMLElement).style.flexGrow);
    expect(grow("terminal") / (grow("terminal") + grow("viewer"))).toBeCloseTo(0.45, 2);
  });

  it("a collapsed terminal renders its handle and none of the terminal", () => {
    mount("wide", withPanes({ terminal: { width: 560, collapsed: true } }));
    expect(screen.queryByTestId("terminal-content")).toBeNull();
    expect(screen.getByRole("button", { name: "Show terminal" })).toBeTruthy();
    expect(seams()).toHaveLength(2);
  });

  it("a collapsed viewer has no [data-pane=viewer]", () => {
    mount("wide", withPanes({ viewer: { collapsed: true } }));
    expect(document.querySelector('[data-pane="viewer"]')).toBeNull();
    expect(screen.getByRole("button", { name: "Show viewer" })).toBeTruthy();
    expect(document.querySelector('[data-pane="list"]')).not.toBeNull();
  });

  it("a collapsed list is the strip, and its button restores it", () => {
    mount("wide", withPanes({ list: { width: 340, collapsed: true } }));
    expect(document.querySelector('[data-pane="list"]')).toBeNull();
    expect(screen.getByRole("button", { name: "Expand list" })).toBeTruthy();
  });

  it("folded ignores list.collapsed: still the Open list strip", () => {
    mount("folded", withPanes({ list: { width: 340, collapsed: true } }));
    expect(screen.getByRole("button", { name: "Open list" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Expand list" })).toBeNull();
  });
});
