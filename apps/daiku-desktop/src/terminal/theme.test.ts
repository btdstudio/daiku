import { describe, expect, it } from "vitest";
import { terminalTheme } from "./theme";

describe("terminalTheme", () => {
  const read = (name: string) => `<${name}>`;
  const theme = terminalTheme(read);

  it("reads the surface, ink, cursor and selection tokens", () => {
    expect(theme.background).toBe("<--surface-terminal>");
    expect(theme.foreground).toBe("<--ink-terminal>");
    expect(theme.cursor).toBe("<--terminal-cursor>");
    expect(theme.selectionBackground).toBe("<--terminal-selection>");
    expect(theme.cursorAccent).toBe(theme.background);
  });

  it("reads all 16 ANSI colours from --ansi-0 to --ansi-15, in order", () => {
    const names = [
      "black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
      "brightBlack", "brightRed", "brightGreen", "brightYellow", "brightBlue",
      "brightMagenta", "brightCyan", "brightWhite",
    ] as const;
    names.forEach((n, i) => expect(theme[n]).toBe(`<--ansi-${i}>`));
  });

  it("has no hard-coded colour: every value is a token read", () => {
    for (const v of Object.values(theme)) expect(v).toMatch(/^<--[a-z0-9-]+>$/);
  });
});
