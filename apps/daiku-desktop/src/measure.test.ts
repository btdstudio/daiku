import { describe, expect, it, vi } from "vitest";
import { signalReady } from "./measure";

function setup(call: (cmd: string) => Promise<unknown>) {
  const fn = vi.fn((cmd: string, ...rest: unknown[]) => {
    void rest;
    return call(cmd);
  });
  let frame: (() => void) | null = null;
  const raf = vi.fn((cb: () => void) => {
    frame = cb;
    return 7;
  });
  const cancelRaf = vi.fn();
  return { fn, raf, cancelRaf, runFrame: () => frame?.() };
}

const flush = () => new Promise((r) => setTimeout(r, 0));

describe("signalReady", () => {
  it("calls measure_shown at once and measure_ready on the frame", async () => {
    const s = setup(() => Promise.resolve());
    signalReady(s.fn, s.raf, s.cancelRaf);
    expect(s.fn.mock.calls.map((c) => c[0])).toEqual(["measure_shown"]);
    s.runFrame();
    await flush();
    expect(s.fn.mock.calls.map((c) => c[0])).toEqual(["measure_shown", "measure_ready"]);
  });

  it("reports a rejected measure_ready with its reason", async () => {
    const s = setup((cmd) => (cmd === "measure_ready" ? Promise.reject("boom") : Promise.resolve()));
    signalReady(s.fn, s.raf, s.cancelRaf);
    s.runFrame();
    await flush();
    expect(s.fn).toHaveBeenLastCalledWith("measure_failed", { reason: "boom" });
  });

  it("reports a rejected measure_shown", async () => {
    const s = setup((cmd) => (cmd === "measure_shown" ? Promise.reject("nope") : Promise.resolve()));
    signalReady(s.fn, s.raf, s.cancelRaf);
    await flush();
    expect(s.fn).toHaveBeenCalledWith("measure_failed", { reason: "nope" });
  });

  it("never calls measure_ready after cancel", async () => {
    const s = setup(() => Promise.resolve());
    const cancel = signalReady(s.fn, s.raf, s.cancelRaf);
    cancel();
    s.runFrame();
    await flush();
    expect(s.cancelRaf).toHaveBeenCalledWith(7);
    expect(s.fn.mock.calls.map((c) => c[0])).toEqual(["measure_shown"]);
  });
});
