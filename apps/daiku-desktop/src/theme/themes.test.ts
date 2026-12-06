// eslint-disable-next-line @typescript-eslint/ban-ts-comment -- test compiles under Vitest; app tsconfig has no node types.
// @ts-nocheck
import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { parseTokens } from "./contrast";

const dir = path.join(process.cwd(), "src/theme");
const read = (rel: string) => fs.readFileSync(path.join(dir, rel), "utf8");

const names: string[] = JSON.parse(read("themes/themes.json"));
const themes = names.filter((n) => n !== "daiku");

/** Every token from the Surfaces comment to the end of the Terminal block in tokens.css. */
function colourTokens(): string[] {
  const css = read("tokens.css");
  const from = css.indexOf("/* Surfaces */");
  const to = css.indexOf("/* Type */");
  expect(from).toBeGreaterThan(-1);
  expect(to).toBeGreaterThan(from);
  return Object.keys(parseTokens(css.slice(from, to)));
}

describe("theme list", () => {
  it("starts with daiku, the default", () => {
    expect(names[0]).toBe("daiku");
    expect(new Set(names).size).toBe(names.length);
  });

  it("matches the theme files and the imports in index.css exactly", () => {
    const files = fs
      .readdirSync(path.join(dir, "themes"))
      .filter((f) => f.endsWith(".css"))
      .map((f) => f.replace(/\.css$/, ""))
      .sort();
    expect(files).toEqual([...themes].sort());
    const index = fs.readFileSync(path.join(process.cwd(), "src/index.css"), "utf8");
    const imports = [...index.matchAll(/@import "\.\/theme\/themes\/([\w-]+)\.css";/g)]
      .map((m) => m[1])
      .sort();
    expect(imports).toEqual([...themes].sort());
  });

  it("imports each theme after tokens.css", () => {
    const index = fs.readFileSync(path.join(process.cwd(), "src/index.css"), "utf8");
    const tokens = index.indexOf('"./theme/tokens.css"');
    for (const t of themes) expect(index.indexOf(`/themes/${t}.css"`), t).toBeGreaterThan(tokens);
  });
});

describe("theme completeness (AC5)", () => {
  const required = colourTokens();

  it("finds the colour tokens", () => {
    expect(required).toContain("surface-window");
    expect(required).toContain("ansi-15");
    expect(required).toContain("status-done");
    expect(required).not.toContain("font-sans-family");
    expect(required).not.toContain("space-1");
  });

  for (const t of themes) {
    describe(t, () => {
      const css = read(`themes/${t}.css`);
      const defined = parseTokens(css);

      it("defines every colour token", () => {
        for (const token of required) {
          expect(token in defined, `theme ${t} is missing --${token}`).toBe(true);
        }
      });

      it("defines no token that is not a colour token", () => {
        for (const token of Object.keys(defined)) {
          expect(required.includes(token), `theme ${t} sets --${token}, which is not a colour token`).toBe(
            true,
          );
        }
      });

      it("has the exact selector and sets color-scheme: dark", () => {
        const selectors = [...css.matchAll(/^([^\n{]+)\{/gm)].map((m) => m[1].trim());
        expect(selectors).toEqual([`:root[data-theme="${t}"]`]);
        expect(css).toMatch(/color-scheme:\s*dark;/);
      });

      it("gives ansi-3 and ansi-11 literal hex values", () => {
        expect(defined["ansi-3"]).toMatch(/^#[0-9a-f]{6}$/i);
        expect(defined["ansi-11"]).toMatch(/^#[0-9a-f]{6}$/i);
      });

      it("names its source, a commit and its licence in the header (AC7)", () => {
        const header = css.slice(0, css.indexOf("*/"));
        expect(header, t).toMatch(/https:\/\/github\.com\/[\w.-]+\/[\w.-]+/);
        expect(header, t).toMatch(/\b[0-9a-f]{7,40}\b/);
        expect(header, t).toMatch(/\b(MIT|Apache-2\.0)\b/);
      });

      it("is listed in the README with its licence", () => {
        const readme = read("themes/README.md");
        const row = readme.split("\n").find((l) => l.includes(`\`${t}\``));
        expect(row, `${t} is not in themes/README.md`).toBeDefined();
        expect(row).toMatch(/https:\/\/github\.com\//);
        expect(row).toMatch(/[0-9a-f]{40}/);
        expect(row).toMatch(/MIT|Apache-2\.0/);
      });
    });
  }

  it("has a licence file for each licence named, with the upstream text", () => {
    expect(read("themes/LICENSE-tokyonight.txt")).toContain("Apache License");
    expect(read("themes/LICENSE-catppuccin.txt")).toContain("MIT License");
    // The header's licence is the one in the licence file it points to.
    for (const t of themes) {
      const css = read(`themes/${t}.css`);
      if (t === "tokyo-night") expect(css).toContain("Apache-2.0");
      else expect(css).toContain("MIT");
    }
  });
});
