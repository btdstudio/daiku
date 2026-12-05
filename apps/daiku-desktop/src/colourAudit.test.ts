// eslint-disable-next-line @typescript-eslint/ban-ts-comment -- test compiles under Vitest; app tsconfig has no node types.
// @ts-nocheck
import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

// Amber (`attention`) and the `--status-*` colours are spelled in exactly these files
// (ADR-0014). Every other surface uses the status module, so it never names a colour.
// Amber means "ready for you": the nudge, the rail's count, and Ready. Extending this
// list needs a change to ADR-0014 first.
const ALLOWED = ["frame/ListRail.tsx", "frame/StatusBar.tsx", "status/status.tsx"];

// Every source under src/ as raw text, except generated types, the theme, and tests.
const sources = import.meta.glob(
  ["./**/*.{ts,tsx}", "!./generated/**", "!./theme/**", "!./**/*.test.*"],
  { query: "?raw", import: "default", eager: true },
) as Record<string, string>;

describe("the colour audit", () => {
  it("names amber and the status colours only in the allowlisted files", () => {
    expect(Object.keys(sources).length).toBeGreaterThan(40);
    const users = Object.entries(sources)
      .filter(([, text]) => /attention|amber|status-(in-build|ready|draft|done)/i.test(text))
      .map(([file]) => file.replace(/^\.\//, ""))
      .sort();
    expect(users).toEqual(ALLOWED);
  });
});

describe("terminal colours stay separate from status and attention (R22)", () => {
  const css = fs.readFileSync(path.join(process.cwd(), "src/theme/tokens.css"), "utf8");
  const ansi = [...css.matchAll(/--(ansi-\d+):\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]);

  it("finds all sixteen ansi tokens", () => {
    expect(ansi).toHaveLength(16);
  });

  it("gives ansi-3 and ansi-11 literal hex values", () => {
    const get = (n: string) => ansi.find(([k]) => k === n)?.[1];
    expect(get("ansi-3")).toMatch(/^#[0-9a-f]{6}$/i);
    expect(get("ansi-11")).toMatch(/^#[0-9a-f]{6}$/i);
  });

  it("references no status or attention token from any ansi value", () => {
    for (const [name, value] of ansi) expect(value, name).not.toMatch(/status|attention/i);
  });
});
