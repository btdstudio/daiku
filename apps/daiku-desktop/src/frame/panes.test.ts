import { describe, expect, it } from "vitest";
import {
  COLLAPSED,
  boardLayout,
  type Panes,
  canCollapse,
  defaultPanes,
  expandedWidth,
  layoutFor,
  movedWidths,
  normalizePanes,
  stepFor,
  toPercent,
  toPixels,
} from "./panes";

const withPanes = (o: Partial<Panes>): Panes => ({ ...defaultPanes, ...o });
const sum = (s: { terminal: number; viewer: number; list?: number }) =>
  s.terminal + s.viewer + (s.list ?? 0);

describe("layoutFor defaults", () => {
  it("wide: terminal 560, list 340, viewer the rest", () => {
    const s = layoutFor("wide", defaultPanes, 1388);
    expect(s).toEqual({ terminal: 560, viewer: 488, list: 340 });
  });
  it("folded: terminal 45% of the group, no list, viewer the rest", () => {
    const s = layoutFor("folded", defaultPanes, 1000);
    expect(s).toEqual({ terminal: 450, viewer: 550 });
    expect(s.list).toBeUndefined();
  });
  it("folded default follows the group until a width is saved", () => {
    expect(layoutFor("folded", defaultPanes, 1200).terminal).toBe(540);
  });
});

describe("layoutFor clamping", () => {
  const saved = withPanes({
    terminal: { width: 800, collapsed: false },
    list: { width: 500, collapsed: false },
  });
  it("fits as saved when there is room", () => {
    expect(layoutFor("wide", saved, 1900)).toEqual({ terminal: 800, viewer: 600, list: 500 });
  });
  it("the list gives way first", () => {
    // 1500: room for terminal + list is 1140, so the list drops from 500 to 340.
    const s = layoutFor("wide", saved, 1500);
    expect(s).toEqual({ terminal: 800, viewer: 360, list: 340 });
  });
  it("the list stops at its minimum, then the terminal gives way", () => {
    const s = layoutFor("wide", saved, 1388);
    expect(s).toEqual({ terminal: 768, viewer: 360, list: 260 });
  });
  it("then the terminal, down to its minimum", () => {
    const s = layoutFor("wide", saved, 1000);
    expect(s).toEqual({ terminal: 380, viewer: 360, list: 260 });
  });
  it("at the smallest wide group nothing is below a minimum", () => {
    const s = layoutFor("wide", saved, 980);
    expect(s.terminal).toBeGreaterThanOrEqual(360);
    expect(s.list).toBeGreaterThanOrEqual(260);
    expect(s.viewer).toBeGreaterThanOrEqual(360);
  });
  it("the saved widths come back when the width grows", () => {
    const small = layoutFor("wide", saved, 1100);
    expect(small.terminal).toBeLessThan(800);
    expect(layoutFor("wide", saved, 1900)).toEqual({ terminal: 800, viewer: 600, list: 500 });
  });
  it("folded keeps the viewer at 360 or more", () => {
    const p = withPanes({ terminal: { width: 900, collapsed: false } });
    expect(layoutFor("folded", p, 896)).toEqual({ terminal: 536, viewer: 360 });
  });
  it("never writes back: the input is unchanged", () => {
    const before = JSON.stringify(saved);
    layoutFor("wide", saved, 1100);
    expect(JSON.stringify(saved)).toBe(before);
  });
});

describe("layoutFor collapse", () => {
  it("a collapsed list is the 52px strip, keeping its width", () => {
    const p = withPanes({ list: { width: 400, collapsed: true } });
    expect(layoutFor("wide", p, 1388)).toEqual({ terminal: 560, viewer: 776, list: 52 });
    expect(p.list.width).toBe(400);
  });
  it("a collapsed terminal is 16px and the viewer takes the room", () => {
    const p = withPanes({ terminal: { width: 560, collapsed: true } });
    expect(layoutFor("wide", p, 1388)).toEqual({ terminal: 16, viewer: 1032, list: 340 });
  });
  it("a collapsed viewer is 16px and the terminal takes the room", () => {
    const p = withPanes({ viewer: { collapsed: true } });
    expect(layoutFor("wide", p, 1388)).toEqual({ terminal: 1032, viewer: 16, list: 340 });
  });
  it("folded ignores list.collapsed", () => {
    const p = withPanes({ list: { width: 400, collapsed: true } });
    expect(layoutFor("folded", p, 1000)).toEqual({ terminal: 450, viewer: 550 });
  });
  it("sums to the group width in every combination", () => {
    for (const tc of [false, true])
      for (const vc of [false, true])
        for (const lc of [false, true]) {
          if (tc && vc) continue;
          const p: Panes = {
            ...defaultPanes,
            terminal: { width: 700, collapsed: tc },
            list: { width: 300, collapsed: lc },
            viewer: { collapsed: vc },
          };
          expect(sum(layoutFor("wide", p, 1388))).toBe(1388);
        }
  });
});

describe("expandedWidth", () => {
  it("returns the stored width for a collapsed pane", () => {
    const p = withPanes({ terminal: { width: 620, collapsed: true } });
    expect(expandedWidth("terminal", "wide", p, 1388)).toBe(620);
  });
  it("is clamped to fit", () => {
    const p = withPanes({ list: { width: 900, collapsed: true } });
    expect(expandedWidth("list", "wide", p, 1388)).toBe(468);
  });
  it("the viewer returns as the remainder", () => {
    const p = withPanes({ viewer: { collapsed: true } });
    expect(expandedWidth("viewer", "wide", p, 1388)).toBe(488);
  });
  it("the folded list stays the strip", () => {
    expect(expandedWidth("list", "folded", defaultPanes, 1000)).toBe(COLLAPSED.list);
  });
});

describe("conversion", () => {
  it("round trips within a pixel", () => {
    const px = { terminal: 561.4, viewer: 487, list: 340 };
    for (const w of [900, 1388, 2200]) {
      const back = toPixels(toPercent(px, w), w);
      for (const k of Object.keys(px)) expect(Math.abs(back[k] - px[k as keyof typeof px])).toBeLessThan(1);
    }
  });
  it("percent sums to 100 for a full layout", () => {
    const s = layoutFor("wide", defaultPanes, 1388);
    const pct = toPercent({ ...s } as Record<string, number>, 1388);
    expect(Object.values(pct).reduce((a, b) => a + b, 0)).toBeCloseTo(100, 6);
  });
  it("a zero group gives zeros", () => {
    expect(toPercent({ a: 5 }, 0)).toEqual({ a: 0 });
  });
});

describe("stepFor", () => {
  it.each([
    ["ArrowRight", false, 16],
    ["ArrowLeft", false, -16],
    ["ArrowRight", true, 64],
    ["ArrowLeft", true, -64],
    ["ArrowUp", false, 0],
    ["Enter", true, 0],
  ] as [string, boolean, number][])("%s shift=%s is %i", (key, shift, want) => {
    expect(stepFor(key, shift)).toBe(want);
  });
});

describe("canCollapse", () => {
  it("the list always can", () => {
    expect(canCollapse("list", withPanes({ viewer: { collapsed: true } }))).toBe(true);
  });
  it("terminal and viewer exclude each other", () => {
    const t = withPanes({ terminal: { width: null, collapsed: true } });
    const v = withPanes({ viewer: { collapsed: true } });
    expect(canCollapse("viewer", t)).toBe(false);
    expect(canCollapse("terminal", v)).toBe(false);
    expect(canCollapse("terminal", defaultPanes)).toBe(true);
    expect(canCollapse("viewer", defaultPanes)).toBe(true);
  });
});

describe("normalizePanes", () => {
  it("missing or non-object gives the defaults", () => {
    expect(normalizePanes(undefined)).toEqual(defaultPanes);
    expect(normalizePanes(null)).toEqual(defaultPanes);
    expect(normalizePanes("x")).toEqual(defaultPanes);
    expect(normalizePanes([])).toEqual(defaultPanes);
  });
  it("keeps good values and rounds widths", () => {
    const p = normalizePanes({
      terminal: { width: 620.4, collapsed: true },
      list: { width: 300, collapsed: false },
      viewer: { collapsed: false },
      board: { width: 700.2, collapsed: false },
    });
    expect(p).toEqual({
      terminal: { width: 620, collapsed: true },
      list: { width: 300, collapsed: false },
      viewer: { collapsed: false },
      board: { width: 700, collapsed: false },
    });
  });
  it("drops bad widths per field", () => {
    const p = normalizePanes({
      terminal: { width: 100, collapsed: "yes" },
      list: { width: "340", collapsed: 1 },
    });
    expect(p).toEqual(defaultPanes);
    expect(normalizePanes({ terminal: { width: 4001 } }).terminal.width).toBeNull();
    expect(normalizePanes({ terminal: { width: NaN } }).terminal.width).toBeNull();
    expect(normalizePanes({ list: { width: 259 } }).list.width).toBeNull();
    expect(normalizePanes({ list: { width: 4000 } }).list.width).toBe(4000);
    expect(normalizePanes({ terminal: { width: 360 } }).terminal.width).toBe(360);
  });
  it("clears the viewer when both are collapsed", () => {
    const p = normalizePanes({ terminal: { collapsed: true }, viewer: { collapsed: true } });
    expect(p.terminal.collapsed).toBe(true);
    expect(p.viewer.collapsed).toBe(false);
  });
});

describe("movedWidths", () => {
  const w = 1000;
  it("reports an expanded pane that moved, rounded", () => {
    expect(movedWidths({ terminal: 50, list: 30 }, { terminal: 62.04, list: 30 }, w)).toEqual({
      terminal: 620,
    });
  });
  it("skips a pane that did not move, so a clamped width keeps its stored value", () => {
    expect(movedWidths({ terminal: 40, list: 26 }, { terminal: 40, list: 30 }, w)).toEqual({
      list: 300,
    });
  });
  it("skips a collapsed or under-minimum pane", () => {
    expect(movedWidths({ terminal: 50, list: 30 }, { terminal: 1.6, list: 5.2 }, w)).toEqual({});
    expect(movedWidths({ terminal: 50 }, { terminal: 35.9 }, w)).toEqual({});
    expect(movedWidths({ terminal: 50 }, { terminal: 36 }, w)).toEqual({ terminal: 360 });
  });
  it("skips the terminal when the viewer is below its minimum, keeps a moved list", () => {
    const after = { terminal: 70, viewer: 1.6, list: 28.4 };
    expect(movedWidths({ terminal: 50, viewer: 20, list: 30 }, after, w)).toEqual({ list: 284 });
  });
  it("reports everything with no earlier layout", () => {
    expect(movedWidths(undefined, { terminal: 50, list: 30 }, w)).toEqual({
      terminal: 500,
      list: 300,
    });
  });
});

describe("normalizePanes board", () => {
  it("absent board reads collapsed with no width", () => {
    expect(normalizePanes({ terminal: { collapsed: false } }).board).toEqual({
      width: null,
      collapsed: true,
    });
  });
  it("keeps collapsed false and a good width", () => {
    expect(normalizePanes({ board: { collapsed: false, width: 700 } }).board).toEqual({
      width: 700,
      collapsed: false,
    });
  });
  it("a non-bool collapsed reads collapsed", () => {
    expect(normalizePanes({ board: { collapsed: "x", width: 10 } }).board).toEqual({
      width: null,
      collapsed: true,
    });
  });
  it("a width below the terminal minimum is dropped", () => {
    expect(normalizePanes({ board: { collapsed: false, width: 359 } }).board.width).toBeNull();
  });
});

describe("boardLayout", () => {
  const open = { width: null, collapsed: false };
  it("collapsed gives the strip and the rest to the board", () => {
    expect(boardLayout("wide", { width: 700, collapsed: true }, 1200)).toEqual({
      terminal: COLLAPSED.terminal,
      board: 1200 - COLLAPSED.terminal,
    });
  });
  it("wide default is the terminal default", () => {
    expect(boardLayout("wide", open, 1400)).toEqual({ terminal: 560, board: 840 });
  });
  it("folded default is 45% of the group", () => {
    expect(boardLayout("folded", open, 1000)).toEqual({ terminal: 450, board: 550 });
  });
  it("a saved width too big for the group leaves the board its minimum", () => {
    expect(boardLayout("wide", { width: 1500, collapsed: false }, 1000)).toEqual({
      terminal: 640,
      board: 360,
    });
  });
  it("never goes under the terminal minimum", () => {
    expect(boardLayout("wide", { width: 400, collapsed: false }, 500).terminal).toBe(360);
  });
});
