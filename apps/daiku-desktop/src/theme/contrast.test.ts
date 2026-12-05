// eslint-disable-next-line @typescript-eslint/ban-ts-comment -- test compiles under Vitest; app tsconfig has no node types.
// @ts-nocheck
import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { parseTokens, ratio, resolve } from "./contrast";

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
