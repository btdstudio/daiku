import { describe, expect, it } from "vitest";
import { isFocusToggle, type KeyLike, keyAction, SHIFT_ENTER, SHORTCUTS } from "./keys";

const key = (over: Partial<KeyLike>): KeyLike => ({
  type: "keydown",
  key: "a",
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...over,
});
const cmd = (k: string) => key({ key: k, metaKey: true });

describe("keyAction, one test per SHORTCUTS row", () => {
  it("Cmd+C copies with a selection, and is the app's without one", () => {
    expect(keyAction(cmd("c"), true)).toEqual({ kind: "copy" });
    expect(keyAction(cmd("c"), false)).toEqual({ kind: "app" });
  });
  it("Cmd+V pastes", () => {
    expect(keyAction(cmd("v"), false)).toEqual({ kind: "paste" });
  });
  it("Cmd+A selects all", () => {
    expect(keyAction(cmd("a"), false)).toEqual({ kind: "selectAll" });
  });
  it.each([
    ["Cmd+Q", "q"],
    ["Cmd+W", "w"],
    ["Cmd+H", "h"],
    ["Cmd+M", "m"],
    ["Cmd+`", "`"],
  ])("%s is the app's", (_name, k) => {
    expect(keyAction(cmd(k), false)).toEqual({ kind: "app" });
  });
  it("Shift+Enter sends ESC CR", () => {
    expect(keyAction(key({ key: "Enter", shiftKey: true }), false)).toEqual({
      kind: "send",
      data: SHIFT_ENTER,
    });
    expect(SHIFT_ENTER).toBe("\x1b\r");
  });
  it("the table has a row for each key above", () => {
    expect(SHORTCUTS.map((r) => r.key)).toEqual([
      "Cmd+C",
      "Cmd+V",
      "Cmd+A",
      "Cmd+Q",
      "Cmd+W",
      "Cmd+H",
      "Cmd+M",
      "Cmd+`",
      "Shift+Enter",
    ]);
  });
});

describe("keyAction pass-through", () => {
  it.each([
    ["Ctrl+R", key({ key: "r", ctrlKey: true })],
    ["Option+B", key({ key: "b", altKey: true })],
    ["Ctrl+Tab", key({ key: "Tab", ctrlKey: true })],
    ["Cmd+K", cmd("k")],
    ["plain a", key({ key: "a" })],
    ["Enter", key({ key: "Enter" })],
    ["Cmd+Shift+C", key({ key: "c", metaKey: true, shiftKey: true })],
    ["a key-up", key({ type: "keyup", key: "c", metaKey: true })],
  ])("%s passes", (_name, e) => {
    expect(keyAction(e, true)).toEqual({ kind: "pass" });
  });
});

describe("isFocusToggle", () => {
  it("is Cmd+`", () => {
    expect(isFocusToggle({ key: "`", metaKey: true })).toBe(true);
    expect(isFocusToggle({ key: "`", metaKey: false })).toBe(false);
    expect(isFocusToggle({ key: "Escape", metaKey: true })).toBe(false);
  });
});
