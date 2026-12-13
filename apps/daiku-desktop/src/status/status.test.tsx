import { cleanup, render, screen } from "@testing-library/react";
import { CircleSlash } from "lucide-react";
import { afterEach, describe, expect, it } from "vitest";
import {
  NextBadge,
  STATUS_ICON,
  STATUS_INK,
  StatusIcon,
  type StatusKind,
  iconFor,
  kindOf,
} from "./status";

afterEach(cleanup);

describe("iconFor", () => {
  it("maps each core icon name to its lucide icon", () => {
    expect(iconFor("half")).toBe(STATUS_ICON.inBuild);
    expect(iconFor("open")).toBe(STATUS_ICON.ready);
    expect(iconFor("dashed")).toBe(STATUS_ICON.draft);
    expect(iconFor("check")).toBe(STATUS_ICON.done);
    expect(iconFor("slashed")).toBe(CircleSlash);
  });

  it("reads an unknown name as dashed", () => {
    expect(iconFor("sparkle")).toBe(STATUS_ICON.draft);
    expect(iconFor("")).toBe(STATUS_ICON.draft);
    expect(iconFor("constructor")).toBe(STATUS_ICON.draft);
  });
});

describe("kindOf", () => {
  it("keeps the four known kinds and reads any other as draft", () => {
    for (const k of ["inBuild", "ready", "draft", "done"]) expect(kindOf(k)).toBe(k);
    expect(kindOf("other")).toBe("draft");
    expect(kindOf("toString")).toBe("draft");
  });
});

describe("StatusIcon", () => {
  it("draws the icon a core name maps to, and dashed for an unknown name", () => {
    const named = render(<StatusIcon kind="done" icon="slashed" />).container.innerHTML;
    expect(named).toContain("circle-slash");
    const unknown = render(<StatusIcon kind="done" icon="nope" />).container.innerHTML;
    const dashed = render(<StatusIcon kind="done" icon="dashed" />).container.innerHTML;
    expect(unknown).toBe(dashed);
  });

  it("is aria-hidden and carries its kind's ink class", () => {
    const kinds: [StatusKind, string][] = [
      ["inBuild", "text-status-in-build"],
      ["ready", "text-status-ready"],
      ["draft", "text-status-draft"],
      ["done", "text-status-done"],
    ];
    for (const [kind, cls] of kinds) {
      expect(STATUS_INK[kind]).toBe(cls);
      const { container, unmount } = render(<StatusIcon kind={kind} />);
      const svg = container.querySelector("svg");
      expect(svg?.getAttribute("aria-hidden")).toBe("true");
      expect(svg?.getAttribute("class")).toContain(cls);
      unmount();
    }
  });
});

describe("NextBadge", () => {
  it("reads Next and carries no status or selected-surface class", () => {
    render(<NextBadge />);
    const el = screen.getByText("Next");
    expect(el.className).not.toMatch(/status-|surface-selected|attention/);
  });
});
