import { describe, expect, it } from "vitest";
import { mergeWarnings } from "./envelope";

describe("mergeWarnings", () => {
  it("joins the lists in order and keeps the first of a repeated text", () => {
    expect(mergeWarnings(["a", "b"], ["b", "c"], ["a", "d"])).toEqual(["a", "b", "c", "d"]);
  });

  it("drops a repeat inside one list", () => {
    expect(mergeWarnings(["a", "a"])).toEqual(["a"]);
  });

  it("returns one shared empty list when there are no warnings", () => {
    expect(mergeWarnings([], [])).toBe(mergeWarnings());
    expect(mergeWarnings()).toEqual([]);
  });
});
