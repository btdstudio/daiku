import { describe, expect, it } from "vitest";
import { type KeyLike, SHIFT_ENTER, isFocusToggle, keyAction } from "./shortcuts";

const key = (over: Partial<KeyLike>): KeyLike => ({
  type: "keydown",
  key: "a",
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...over,
});

describe("keyAction", () => {
  it("copies with a selection and swallows Cmd+C without one", () => {
    expect(keyAction(key({ key: "c", metaKey: true }), true)).toEqual({ kind: "copy" });
    expect(keyAction(key({ key: "c", metaKey: true }), false)).toEqual({ kind: "swallow" });
  });
  it("pastes on Cmd+V", () => {
    expect(keyAction(key({ key: "v", metaKey: true }), false)).toEqual({ kind: "paste" });
  });
  it("keeps other Cmd chords out of the terminal", () => {
    expect(keyAction(key({ key: "k", metaKey: true }), false)).toEqual({ kind: "swallow" });
  });
  it("sends ESC CR for Shift+Enter", () => {
    expect(keyAction(key({ key: "Enter", shiftKey: true }), false)).toEqual({
      kind: "send",
      data: SHIFT_ENTER,
    });
  });
  it("passes plain keys, Ctrl and Alt chords and key-ups", () => {
    expect(keyAction(key({ key: "c", ctrlKey: true }), true)).toEqual({ kind: "pass" });
    expect(keyAction(key({ key: "b", altKey: true }), false)).toEqual({ kind: "pass" });
    expect(keyAction(key({ type: "keyup", key: "c", metaKey: true }), true)).toEqual({
      kind: "pass",
    });
  });
});

describe("isFocusToggle", () => {
  it("is Cmd+Escape", () => {
    expect(isFocusToggle({ key: "Escape", metaKey: true })).toBe(true);
    expect(isFocusToggle({ key: "Escape", metaKey: false })).toBe(false);
  });
});
