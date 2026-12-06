import { describe, expect, it } from "vitest";
import { fontInstalled, type MeasureContext } from "./fontInstalled";

/** A canvas stub: a family list is as wide as its first family that is "installed". */
function stub(installed: Record<string, number>): MeasureContext {
  const ctx = {
    font: "",
    measureText() {
      const families = ctx.font.replace(/^\d+px /, "");
      const first = families.split(",")[0].trim().replace(/"/g, "");
      if (first in installed) return { width: installed[first] };
      return { width: families.includes("serif") ? 500 : 600 };
    },
  };
  return ctx;
}

describe("fontInstalled", () => {
  it("is true when the font's width differs from the generics", () => {
    expect(fontInstalled("Meslo", stub({ Meslo: 640 }))).toBe(true);
  });

  it("is true when it differs from only one generic", () => {
    expect(fontInstalled("Meslo", stub({ Meslo: 600 }))).toBe(true);
  });

  it("is false when every measurement equals the fallback's", () => {
    expect(fontInstalled("Nope", stub({}))).toBe(false);
  });

  it("is false with no canvas", () => {
    expect(fontInstalled("Meslo", null)).toBe(false);
  });

  it("measures the name quoted, ahead of a generic", () => {
    const seen: string[] = [];
    const ctx: MeasureContext = {
      font: "",
      measureText() {
        seen.push(ctx.font);
        return { width: 1 };
      },
    };
    fontInstalled("Fira Code", ctx);
    expect(seen).toContain('72px "Fira Code", monospace');
    expect(seen).toContain('72px "Fira Code", serif');
  });
});
