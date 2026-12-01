/** What the terminal does with a key. The spike's app shortcut set (see SPIKE.md):
 *  every Cmd chord stays out of the terminal; Shift+Enter sends ESC CR. Everything
 *  else is the terminal's. */
export type KeyAction =
  | { kind: "copy" }
  | { kind: "paste" }
  | { kind: "swallow" }
  | { kind: "send"; data: string }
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

export function keyAction(e: KeyLike, hasSelection: boolean): KeyAction {
  if (e.type !== "keydown") return { kind: "pass" };
  if (e.metaKey) {
    if (!e.ctrlKey && !e.altKey && !e.shiftKey) {
      if (e.key === "c") return hasSelection ? { kind: "copy" } : { kind: "swallow" };
      if (e.key === "v") return { kind: "paste" };
    }
    return { kind: "swallow" };
  }
  if (e.key === "Enter" && e.shiftKey && !e.ctrlKey && !e.altKey) {
    return { kind: "send", data: SHIFT_ENTER };
  }
  return { kind: "pass" };
}

/** The key that moves focus out of the terminal and back (Cmd+Escape). */
export function isFocusToggle(e: Pick<KeyboardEvent, "key" | "metaKey">): boolean {
  return e.metaKey && e.key === "Escape";
}
