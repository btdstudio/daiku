import { describe, expect, it } from "vitest";
import readme from "../README.md?raw";

// The keys are the scripts that exist: the app's as "../scripts/...", the repo's
// as "../../../scripts/...". The README names them from the app folder.
const scripts = Object.keys(import.meta.glob(["../scripts/**/*.sh", "../../../scripts/**/*.sh"]));

describe("README terminal measurements", () => {
  const named = [...readme.matchAll(/(?:\.\.\/)*scripts\/[\w./-]+\.sh/g)].map((m) => m[0]);

  it("names scripts that exist", () => {
    expect(named.length).toBeGreaterThan(0);
    for (const rel of named) expect(scripts, rel).toContain(`../${rel}`);
  });

  it("names the four terminal scripts", () => {
    for (const name of ["latency.sh", "flood.sh", "idle-cost.sh", "probe.sh"]) {
      expect(named, name).toContain(`scripts/terminal/${name}`);
    }
  });
});
