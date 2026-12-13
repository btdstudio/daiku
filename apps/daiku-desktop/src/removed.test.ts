import { describe, expect, it } from "vitest";

// The view rules live in core (ADR-0021). These names were the app's copies of them; none
// may come back. Test data under `test/` and `board/fixtures.ts` is left out.
const sources = import.meta.glob(
  [
    "./**/*.{ts,tsx}",
    "!./generated/**",
    "!./test/**",
    "!./board/fixtures.ts",
    "!./**/*.test.*",
  ],
  { query: "?raw", import: "default", eager: true },
) as Record<string, string>;

const REMOVED = [
  "columnFor",
  "buildIndex",
  "placeAll",
  "groupsFor",
  "LIST_ORDER",
  "BOARD_ORDER",
  "planColumn",
  "phaseStrip",
  "NOT_STARTED",
  "nudgeText",
  "gateStatus",
  "columnStatus",
  "useNext",
  "nextKey",
];

describe("removed view rules", () => {
  it("reads the app's sources", () => {
    expect(Object.keys(sources).length).toBeGreaterThan(40);
  });

  it.each(REMOVED)("%s is gone", (name) => {
    const users = Object.entries(sources)
      .filter(([, text]) => new RegExp(`\\b${name}\\b`).test(text))
      .map(([file]) => file);
    expect(users).toEqual([]);
  });

  it("writes no nudge wording outside tests", () => {
    const users = Object.entries(sources)
      .filter(([, text]) => text.includes("Next: "))
      .map(([file]) => file);
    expect(users).toEqual([]);
  });
});
