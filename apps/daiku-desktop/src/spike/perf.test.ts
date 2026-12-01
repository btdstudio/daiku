import { describe, expect, it } from "vitest";
import { percentile, summarize } from "./perf";

describe("percentile", () => {
  it("uses nearest rank", () => {
    const v = Array.from({ length: 100 }, (_, i) => i + 1);
    expect(percentile(v, 50)).toBe(50);
    expect(percentile(v, 99)).toBe(99);
    expect(percentile(v, 100)).toBe(100);
  });
  it("is zero for no samples", () => {
    expect(percentile([], 99)).toBe(0);
  });
});

describe("summarize", () => {
  it("counts samples over 50 ms", () => {
    const s = summarize([16, 17, 60, 16, 120]);
    expect(s).toMatchObject({ count: 5, max: 120, over50: 2 });
  });
});
