/** What the terminal does with a key. `keyAction` is the single table of app
 *  shortcuts: only the rows below return false to xterm. Shift+Enter sends ESC CR.
 *  Everything else, other Cmd chords included, is xterm's. */
export type KeyAction =
  | { kind: "copy" }
  | { kind: "paste" }
  | { kind: "selectAll" }
  | { kind: "send"; data: string }
  | { kind: "app" }
  | { kind: "pass" };

/** The part of a KeyboardEvent this reads. */
export interface KeyLike {
  type: string;
  key: string;
  metaKey: boolean;
  ctrlKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
}

/** Shift+Enter, as Claude Code's /terminal-setup configures it: ESC then CR. */
export const SHIFT_ENTER = "\x1b\r";

/** The keys the terminal does not encode, one row each. */
export const SHORTCUTS: readonly { key: string; does: string }[] = [
  { key: "Cmd+C", does: "copy the selection (nothing without one)" },
  { key: "Cmd+V", does: "paste" },
  { key: "Cmd+A", does: "select all" },
  { key: "Cmd+Q", does: "app: quit" },
  { key: "Cmd+W", does: "app: close window" },
  { key: "Cmd+H", does: "app: hide" },
  { key: "Cmd+M", does: "app: minimize" },
  { key: "Cmd+`", does: "app: move focus out of the terminal, or back (opens Board's terminal strip)" },
  { key: "Shift+Enter", does: "send ESC CR" },
];

const APP_KEYS = ["q", "w", "h", "m", "`"];

export function keyAction(e: KeyLike, hasSelection: boolean): KeyAction {
  if (e.type !== "keydown") return { kind: "pass" };
  if (e.metaKey) {
    if (!e.ctrlKey && !e.altKey && !e.shiftKey) {
      if (e.key === "c") return hasSelection ? { kind: "copy" } : { kind: "app" };
      if (e.key === "v") return { kind: "paste" };
      if (e.key === "a") return { kind: "selectAll" };
      if (APP_KEYS.includes(e.key)) return { kind: "app" };
    }
    return { kind: "pass" };
  }
  if (e.key === "Enter" && e.shiftKey && !e.ctrlKey && !e.altKey) {
    return { kind: "send", data: SHIFT_ENTER };
  }
  return { kind: "pass" };
}

/** The key that moves focus out of the terminal and back (Cmd+`).
 *  Not Cmd+Escape: WebKit on macOS never delivers it to the page. */
export function isFocusToggle(e: Pick<KeyboardEvent, "key" | "metaKey">): boolean {
  return e.metaKey && e.key === "`";
}
