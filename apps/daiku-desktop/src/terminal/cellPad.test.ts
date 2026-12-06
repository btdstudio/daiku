import { describe, expect, it } from "vitest";
import { cellPad } from "./cellPad";

describe("cellPad", () => {
  it.each([
    [7.826, 2, 1],
    [8, 2, 0],
    [7.5, 1, 1],
    [7.5, 2, 0],
    [8.0000000001, 2, 0],
    [0, 2, 0],
    [Number.NaN, 2, 0],
    [8, 0, 0],
    [8, Number.POSITIVE_INFINITY, 0],
  ])("cellPad(%s, %s) is %s", (width, dpr, want) => {
    expect(cellPad(width, dpr)).toBe(want);
  });
});
