import { describe, expect, it } from "vitest";
import { type Fold, foldFor } from "./fold";

describe("foldFor", () => {
  it.each([
    [1440, "wide"],
    [1920, "wide"],
    [1439, "folded"],
    [1200, "folded"],
    [1000, "folded"],
    [999, "narrow"],
    [900, "narrow"],
  ] as [number, Fold][])("%i is %s", (width, fold) => {
    expect(foldFor(width)).toBe(fold);
  });
});
