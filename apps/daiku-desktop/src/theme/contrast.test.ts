// eslint-disable-next-line @typescript-eslint/ban-ts-comment -- test compiles under Vitest; app tsconfig has no node types.
// @ts-nocheck
import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

function readTokens(): Record<string, string> {
  const css = fs.readFileSync(path.join(process.cwd(), "src/theme/tokens.css"), "utf8");
  const tokens: Record<string, string> = {};
  for (const m of css.matchAll(/--([\w-]+):\s*([^;]+);/g)) tokens[m[1]] = m[2].trim();
  return tokens;
}

// Resolve var(--x) one level deep.
function resolve(tokens: Record<string, string>, name: string): string {
  const v = tokens[name];
  const ref = v.match(/^var\(--([\w-]+)\)$/);
  return ref ? tokens[ref[1]] : v;
}

function luminance(hex: string): number {
  const h = hex.replace("#", "");
  const lin = [0, 2, 4].map((i) => {
    const c = parseInt(h.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * lin[0] + 0.7152 * lin[1] + 0.0722 * lin[2];
}

function ratio(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

describe("terminal contrast", () => {
  it("computes known ratios (helper pins)", () => {
    expect(ratio("#7e7e88", "#141416").toFixed(2)).toBe("4.58");
    expect(ratio("#5c5c66", "#141416").toFixed(2)).toBe("2.78");
    expect(ratio("#2e2e33", "#141416").toFixed(2)).toBe("1.36");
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
