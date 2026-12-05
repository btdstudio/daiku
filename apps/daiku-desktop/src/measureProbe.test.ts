// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { formatReport, installProbe, percentile, summarize } from "./measureProbe";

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

describe("formatReport", () => {
  const sum = { count: 3, p50: 16.66, p95: 20, p99: 30.04, max: 31, over50: 0 };
  it("prints probe lines and PASS under 50 ms", () => {
    const lines = formatReport({ seconds: 2.34, frame: sum, timerDrift: sum }).split("\n");
    expect(lines).toEqual([
      "probe seconds=2.3",
      "probe frame n=3 p50=16.7 p95=20.0 p99=30.0 max=31.0 over50ms=0",
      "probe timer n=3 p50=16.7 p95=20.0 p99=30.0 max=31.0 over50ms=0",
      "probe bar frame p99 < 50 ms: PASS",
    ]);
  });
  it("prints FAIL at 50 ms or more", () => {
    const text = formatReport({ seconds: 1, frame: { ...sum, p99: 50 }, timerDrift: sum });
    expect(text).toContain("probe bar frame p99 < 50 ms: FAIL");
  });
});

describe("installProbe", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal("requestAnimationFrame", (cb: (t: number) => void) =>
      window.setTimeout(() => cb(performance.now()), 16),
    );
    vi.stubGlobal("cancelAnimationFrame", (id: number) => clearTimeout(id));
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("records on the first event and reports on the second", async () => {
    let fire = () => {};
    const unlisten = vi.fn();
    const listen = vi.fn(async (_e: string, cb: () => void) => {
      fire = cb;
      return unlisten;
    });
    const call = vi.fn(async () => undefined);
    const off = await installProbe(listen, call);
    expect(listen).toHaveBeenCalledWith("measure-probe", expect.any(Function));
    expect(off).toBe(unlisten);

    fire();
    expect(call).toHaveBeenLastCalledWith("measure_report", { text: "probe recording" });
    vi.advanceTimersByTime(200);
    fire();
    const args = call.mock.calls[1] as unknown as [string, { text: string }];
    expect(args[0]).toBe("measure_report");
    expect(args[1].text.startsWith("probe seconds=")).toBe(true);
  });

  it("swallows a failed call", async () => {
    let fire = () => {};
    const listen = async (_e: string, cb: () => void) => {
      fire = cb;
      return () => {};
    };
    await installProbe(listen, () => Promise.reject(new Error("x")));
    expect(() => fire()).not.toThrow();
  });
});
