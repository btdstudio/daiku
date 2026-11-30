type Call = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;

/** Measure builds only (N-0032, design D1 to D4). Tells Rust the workspace is on
 *  screen (`measure_shown` starts its 3 s fallback), then asks for `measure_ready` on
 *  the next painted frame. A failed invoke goes to `measure_failed`, which exits
 *  non-zero. Returns a cancel for the effect cleanup. */
export function signalReady(
  call: Call,
  raf: (cb: () => void) => number,
  cancelRaf: (id: number) => void,
): () => void {
  let cancelled = false;
  const fail = (e: unknown) => {
    // If this fails too the IPC is broken; scripts/cold-start.sh's 10 s cap reports it.
    call("measure_failed", { reason: String(e) }).catch(() => {});
  };
  call("measure_shown").catch(fail);
  const id = raf(() => {
    if (!cancelled) call("measure_ready").catch(fail);
  });
  return () => {
    cancelled = true;
    cancelRaf(id);
  };
}
