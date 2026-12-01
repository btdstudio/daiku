import type { ITheme } from "@xterm/xterm";

/** A CSS custom property's value from the design tokens, or `fallback`. */
function token(name: string, fallback: string): string {
  try {
    const v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
    return v || fallback;
  } catch {
    return fallback;
  }
}

/** The terminal's colours: `surface-terminal` for the background, `prompt` for blue
 *  and the cursor, `ink` for text, and a 16-colour palette tuned to sit on them. */
export function terminalTheme(): ITheme {
  const bg = token("--surface-terminal", "#141416");
  const prompt = token("--prompt", "#7aa7ff");
  return {
    background: bg,
    foreground: token("--ink", "#ececef"),
    cursor: prompt,
    cursorAccent: bg,
    selectionBackground: "#7aa7ff55",
    black: "#2e2e33",
    red: "#ef6b73",
    green: "#8fcf8a",
    yellow: "#f0b45a",
    blue: prompt,
    magenta: "#c792ea",
    cyan: "#5fd0d6",
    white: "#c9c9cf",
    brightBlack: "#5c5c66",
    brightRed: "#f58a91",
    brightGreen: "#a8e0a3",
    brightYellow: "#f0c27a",
    brightBlue: "#9bbcff",
    brightMagenta: "#d7aaf2",
    brightCyan: "#84e0e5",
    brightWhite: "#ececef",
  };
}
