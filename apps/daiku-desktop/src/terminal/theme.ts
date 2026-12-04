import type { ITheme } from "@xterm/xterm";

/** A CSS custom property's value from the design tokens. */
export function cssVar(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

const ANSI_NAMES = [
  "black",
  "red",
  "green",
  "yellow",
  "blue",
  "magenta",
  "cyan",
  "white",
  "brightBlack",
  "brightRed",
  "brightGreen",
  "brightYellow",
  "brightBlue",
  "brightMagenta",
  "brightCyan",
  "brightWhite",
] as const;

/** xterm's theme, every colour read from the S-0026 tokens through `read`. */
export function terminalTheme(read: (name: string) => string = cssVar): ITheme {
  const background = read("--surface-terminal");
  const theme: ITheme = {
    background,
    foreground: read("--ink-terminal"),
    cursor: read("--terminal-cursor"),
    cursorAccent: background,
    selectionBackground: read("--terminal-selection"),
  };
  ANSI_NAMES.forEach((name, i) => {
    theme[name] = read(`--ansi-${i}`);
  });
  return theme;
}
