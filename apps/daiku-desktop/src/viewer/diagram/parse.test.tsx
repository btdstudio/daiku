import mermaid from "mermaid";
import { describe, expect, it } from "vitest";
import { PLAN4 } from "./fixtures/plan4";

describe("real Mermaid parses plan 4's diagrams", () => {
  it("has the 11 blocks", () => {
    expect(PLAN4).toHaveLength(11);
  });

  PLAN4.forEach(({ file, source }, i) => {
    it(`${file} block ${i + 1} parses`, async () => {
      await expect(mermaid.parse(source)).resolves.toBeTruthy();
    });
  });

  it("rejects a broken diagram with a parse error", async () => {
    await expect(mermaid.parse("flowchart LR\n  a --> --> b [")).rejects.toThrow(/^Parse error on line/);
  });
});
