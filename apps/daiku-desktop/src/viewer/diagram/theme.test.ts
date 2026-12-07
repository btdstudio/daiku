// eslint-disable-next-line @typescript-eslint/ban-ts-comment -- test compiles under Vitest; app tsconfig has no node types.
// @ts-nocheck
import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { ratio, resolve, themeTokens, parseTokens } from "@/theme/contrast";
import { mermaidTheme } from "./theme";

const dir = path.join(process.cwd(), "src/theme");
const read = (rel: string) => fs.readFileSync(path.join(dir, rel), "utf8");
const base = parseTokens(read("tokens.css"));
const names: string[] = JSON.parse(read("themes/themes.json"));

/** The tokens mermaidTheme asks for, recorded by a probe reader. */
function tokensRead(): string[] {
  const seen: string[] = [];
  mermaidTheme((n) => {
    seen.push(n);
    return "#000000";
  });
  return [...new Set(seen)];
}

const TEXT = ["primaryTextColor", "textColor", "actorTextColor", "signalTextColor", "noteTextColor"];
const FILLS = ["primaryColor", "mainBkg", "actorBkg", "noteBkgColor", "secondaryColor", "tertiaryColor", "clusterBkg"];
const LINES = ["lineColor", "signalColor", "actorBorder", "nodeBorder", "primaryBorderColor", "clusterBorder"];

for (const name of names) {
  describe(`mermaid theme: ${name}`, () => {
    const tokens = name === "daiku" ? base : themeTokens(base, read(`themes/${name}.css`));
    const reader = (n: string) => resolve(tokens, n.replace(/^--/, ""));

    it("defines every token it reads", () => {
      for (const t of tokensRead()) {
        expect(tokens[t.replace(/^--/, "")], `${name} lacks ${t}`).toMatch(/^(#[0-9a-f]{6}|var\(--[\w-]+\))$/i);
      }
    });

    it("has readable text and visible lines", () => {
      const v = mermaidTheme(reader);
      const out: string[] = [];
      let min = Infinity;
      const check = (a: string, b: string, need: number, label: string) => {
        const r = ratio(v[a], v[b]);
        min = Math.min(min, r);
        out.push(`${label} ${r.toFixed(2)}`);
        expect(r, `${name}: ${label} ${r.toFixed(2)}`).toBeGreaterThanOrEqual(need);
      };
      for (const t of TEXT) {
        for (const f of FILLS) check(t, f, 4.5, `${t} on ${f}`);
        check(t, "background", 4.5, `${t} on background`);
      }
      for (const l of LINES) check(l, "background", 3, `${l} on background`);
      console.info(`${name}: min contrast ${min.toFixed(2)}`);
    });
  });
}
