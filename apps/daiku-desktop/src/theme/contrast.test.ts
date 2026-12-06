// eslint-disable-next-line @typescript-eslint/ban-ts-comment -- test compiles under Vitest; app tsconfig has no node types.
// @ts-nocheck
import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { over, parseTokens, ratio, resolve, themeTokens } from "./contrast";

function readFile(rel: string): string {
  return fs.readFileSync(path.join(process.cwd(), "src/theme", rel), "utf8");
}

function readTokens(): Record<string, string> {
  const css = fs.readFileSync(path.join(process.cwd(), "src/theme/tokens.css"), "utf8");
  return parseTokens(css);
}

describe("terminal contrast", () => {
  it("computes known ratios (helper pins)", () => {
    expect(ratio("#7e7e88", "#141416").toFixed(2)).toBe("4.58");
    expect(ratio("#5c5c66", "#141416").toFixed(2)).toBe("2.78");
    expect(ratio("#2e2e33", "#141416").toFixed(2)).toBe("1.36");
  });

  it("blends an alpha colour over a surface (helper pin)", () => {
    expect(over("#7aa7ff55", "#141416")).toBe("#364564");
    expect(over("#283457", "#141416")).toBe("#283457");
  });

  it("only ansi-0 is under 4.5:1 on surface-terminal (N1, N2)", () => {
    const tokens = readTokens();
    const bg = resolve(tokens, "surface-terminal");
    const names = ["ink-terminal", "terminal-cursor"];
    for (let i = 0; i < 16; i++) names.push(`ansi-${i}`);
    const low = names.filter((n) => ratio(resolve(tokens, n), bg) < 4.5);
    expect(low).toEqual(["ansi-0"]);
  });
});

describe("status contrast (N-0048 N1)", () => {
  const names = ["status-in-build", "status-ready", "status-draft", "status-done"];

  it("is at least 4.5:1 on window and chrome, where status colours header text", () => {
    const tokens = readTokens();
    for (const n of names) {
      for (const bg of ["surface-window", "surface-chrome"]) {
        expect(ratio(resolve(tokens, n), resolve(tokens, bg)), `${n} on ${bg}`).toBeGreaterThanOrEqual(4.5);
      }
    }
  });

  it("is at least 3:1 on raised and selected, where it only colours icons", () => {
    const tokens = readTokens();
    for (const n of names) {
      for (const bg of ["surface-raised", "surface-selected"]) {
        expect(ratio(resolve(tokens, n), resolve(tokens, bg)), `${n} on ${bg}`).toBeGreaterThanOrEqual(3);
      }
    }
  });
});

// N-0047 N1: every theme, the daiku one included, meets the same bars.
const themeNames: string[] = JSON.parse(readFile("themes/themes.json"));
/** ANSI tokens allowed under 4.5:1 on the terminal surface, per theme. Exact: a stale entry fails. */
const ANSI_EXEMPT: Record<string, string[]> = {
  daiku: ["ansi-0"],
  "tokyo-night": ["ansi-0", "ansi-8"],
  "catppuccin-mocha": ["ansi-0", "ansi-8"],
  "catppuccin-macchiato": ["ansi-0", "ansi-8"],
  "catppuccin-frappe": ["ansi-0", "ansi-8", "ansi-9"],
};

function tokensFor(theme: string): Record<string, string> {
  const base = readTokens();
  return theme === "daiku" ? base : themeTokens(base, readFile(`themes/${theme}.css`));
}

/** HSL lightness of a hex colour, for the ink tiers' order. */
function lightness(hex: string): number {
  const h = hex.replace("#", "");
  const [r, g, b] = [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
  return (Math.max(r, g, b) + Math.min(r, g, b)) / 2;
}

describe.each(themeNames)("theme %s (N-0047 N1)", (theme) => {
  const t = tokensFor(theme);
  const on = (token: string, surface: string) => ratio(resolve(t, token), resolve(t, surface));
  const check = (token: string, surface: string, min: number) => {
    const r = on(token, surface);
    expect(r, `${theme}: ${token} on ${surface} is ${r.toFixed(2)}, needs ${min}`).toBeGreaterThanOrEqual(min);
  };

  it("has ink and ink-secondary at 4.5:1 on all four surfaces", () => {
    for (const n of ["ink", "ink-secondary"]) {
      for (const s of ["surface-window", "surface-chrome", "surface-raised", "surface-selected"]) check(n, s, 4.5);
    }
  });

  it("has ink-muted and ink-faint at 4.5:1 on window, chrome and raised, and 3:1 on selected", () => {
    for (const n of ["ink-muted", "ink-faint"]) {
      for (const s of ["surface-window", "surface-chrome", "surface-raised"]) check(n, s, 4.5);
      check(n, "surface-selected", 3);
    }
  });

  it("keeps the ink tiers in order of lightness", () => {
    const l = ["ink", "ink-secondary", "ink-muted", "ink-faint"].map((n) => lightness(resolve(t, n)));
    expect(l[0], `${theme}: ink > secondary`).toBeGreaterThan(l[1]);
    expect(l[1], `${theme}: secondary > muted`).toBeGreaterThan(l[2]);
    expect(l[2], `${theme}: muted >= faint`).toBeGreaterThanOrEqual(l[3]);
  });

  it("has each status colour at 4.5:1 on window and chrome, 3:1 on raised and selected", () => {
    for (const n of ["status-in-build", "status-ready", "status-draft", "status-done"]) {
      for (const s of ["surface-window", "surface-chrome"]) check(n, s, 4.5);
      for (const s of ["surface-raised", "surface-selected"]) check(n, s, 3);
    }
  });

  it("has attention-ink at 4.5:1 on window and chrome, and on-attention on attention", () => {
    for (const s of ["surface-window", "surface-chrome"]) check("attention-ink", s, 4.5);
    const r = on("on-attention", "attention");
    expect(r, `${theme}: on-attention on attention is ${r.toFixed(2)}`).toBeGreaterThanOrEqual(4.5);
  });

  it("has ink-terminal and the cursor at 4.5:1 on surface-terminal", () => {
    check("ink-terminal", "surface-terminal", 4.5);
    check("terminal-cursor", "surface-terminal", 4.5);
  });

  it("has ink-terminal at 4.5:1 on the selection over surface-terminal", () => {
    const sel = over(resolve(t, "terminal-selection"), resolve(t, "surface-terminal"));
    const r = ratio(resolve(t, "ink-terminal"), sel);
    expect(r, `${theme}: ink-terminal on selection is ${r.toFixed(2)}`).toBeGreaterThanOrEqual(4.5);
  });

  it("has every ANSI colour at 4.5:1 on surface-terminal except the exempt ones", () => {
    const low = Array.from({ length: 16 }, (_, i) => `ansi-${i}`).filter((n) => on(n, "surface-terminal") < 4.5);
    expect(low, `${theme}: ANSI colours under 4.5:1`).toEqual(ANSI_EXEMPT[theme]);
  });
});
