import { describe, expect, it } from "vitest";
import type { PhaseStep } from "@/generated/PhaseStep";
import { type Choice, resolveChoice } from "./choice";

const ph = (name: string, files: string[] = [], current = false): PhaseStep => ({
  phase: name,
  gate: "draft",
  kind: "inBuild",
  icon: "half",
  skipped: false,
  reason: "",
  current,
  files,
});

const strip = [ph("intake", ["i.md"]), ph("spec", ["a.md", "b.md"], true), ph("publish")];
const OTHER = ["x/one.md", "x/two.md"];
const c = (entry: Choice["entry"], file: string | null = null): Choice => ({ entry, file });
const phase = (name: string) => ({ kind: "phase" as const, name });

describe("resolveChoice", () => {
  it("defaults to the current phase and its first file", () => {
    const r = resolveChoice(strip, OTHER, c(null));
    expect(r?.entry).toEqual(phase("spec"));
    expect(r?.files).toEqual(["a.md", "b.md"]);
    expect(r?.file).toBe("a.md");
  });

  it("defaults to the first phase when none is current", () => {
    const r = resolveChoice([ph("intake", ["i.md"]), ph("spec")], [], c(null));
    expect(r?.entry).toEqual(phase("intake"));
  });

  it("never defaults to Other, even when the current phase has no files", () => {
    const r = resolveChoice([ph("intake", [], true)], OTHER, c(null));
    expect(r?.entry).toEqual(phase("intake"));
    expect(r?.files).toEqual([]);
    expect(r?.file).toBeNull();
  });

  it("shows a chosen phase, and the picked file when listed", () => {
    expect(resolveChoice(strip, OTHER, c(phase("intake")))?.file).toBe("i.md");
    expect(resolveChoice(strip, OTHER, c(phase("spec"), "b.md"))?.file).toBe("b.md");
    expect(resolveChoice(strip, OTHER, c(phase("spec"), "gone.md"))?.file).toBe("a.md");
  });

  it("falls back to the current phase for a phase not in the strip", () => {
    const r = resolveChoice(strip, OTHER, c(phase("nonesuch")));
    expect(r?.entry).toEqual(phase("spec"));
  });

  it("lists other files as given, first shown unless one is picked", () => {
    const r = resolveChoice(strip, OTHER, c({ kind: "other" }));
    expect(r?.entry).toEqual({ kind: "other" });
    expect(r?.phase).toBeUndefined();
    expect(r?.files).toBe(OTHER);
    expect(r?.file).toBe("x/one.md");
    expect(resolveChoice(strip, OTHER, c({ kind: "other" }, "x/two.md"))?.file).toBe("x/two.md");
  });

  it("falls back to the first other file when the picked one is gone", () => {
    expect(resolveChoice(strip, OTHER, c({ kind: "other" }, "x/gone.md"))?.file).toBe("x/one.md");
  });

  it("falls back to the default phase when Other has no files", () => {
    const r = resolveChoice(strip, [], c({ kind: "other" }));
    expect(r?.entry).toEqual(phase("spec"));
    expect(r?.file).toBe("a.md");
  });

  it("resolves the lead entry to no phase, files or file", () => {
    const r = resolveChoice(strip, OTHER, c({ kind: "lead" }, "a.md"));
    expect(r).toEqual({ entry: { kind: "lead" }, phase: undefined, files: [], file: null });
  });

  it("is null for an empty strip, except for the lead", () => {
    expect(resolveChoice([], OTHER, c(null))).toBeNull();
    expect(resolveChoice([], OTHER, c({ kind: "other" }))).toBeNull();
    expect(resolveChoice([], [], c({ kind: "lead" }))?.entry).toEqual({ kind: "lead" });
  });

  it("keeps a phase named other apart from Other", () => {
    const s = [ph("other", ["p.md"], true)];
    const asPhase = resolveChoice(s, OTHER, c(phase("other")));
    expect(asPhase?.entry).toEqual(phase("other"));
    expect(asPhase?.files).toEqual(["p.md"]);
    const asOther = resolveChoice(s, OTHER, c({ kind: "other" }));
    expect(asOther?.entry).toEqual({ kind: "other" });
    expect(asOther?.files).toEqual(OTHER);
  });
});
