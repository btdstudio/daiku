import { cleanup, render, screen } from "@testing-library/react";
import { CircleSlash } from "lucide-react";
import { afterEach, describe, expect, it } from "vitest";
import type { Column } from "@/board/columns";
import {
  NextBadge,
  STATUS_ICON,
  STATUS_INK,
  StatusIcon,
  type StatusKind,
  columnStatus,
  gateStatus,
} from "./status";

afterEach(cleanup);

describe("columnStatus", () => {
  it("is the column itself, and Closed reads as done", () => {
    const cols: [Column, StatusKind][] = [
      ["inBuild", "inBuild"],
      ["ready", "ready"],
      ["draft", "draft"],
      ["done", "done"],
      ["closed", "done"],
    ];
    for (const [c, k] of cols) expect(columnStatus(c)).toBe(k);
  });
});

describe("gateStatus", () => {
  const table: [string | undefined, StatusKind][] = [
    ["draft", "inBuild"],
    ["in-progress", "inBuild"],
    ["await-approval", "ready"],
    ["approved", "done"],
    ["complete", "done"],
    ["skipped", "done"],
    ["not started", "draft"],
    [undefined, "draft"],
    ["something-new", "draft"],
  ];
  it.each(table)("%s is %s", (gate, kind) => {
    expect(gateStatus(gate).kind).toBe(kind);
  });

  it("gives skipped its own icon and the others the kind's", () => {
    expect(gateStatus("skipped").icon).toBe(CircleSlash);
    expect(gateStatus("approved").icon).toBe(STATUS_ICON.done);
    expect(gateStatus(undefined).icon).toBe(STATUS_ICON.draft);
  });
});

describe("StatusIcon", () => {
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
