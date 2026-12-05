// Frame-time probe for `measure` builds (S-0029). Ported from the spike's perf.ts:
// records animation-frame gaps and 10 ms timer drift. No badge, key or URL flag.

export interface Summary {
  count: number;
  p50: number;
  p95: number;
  p99: number;
  max: number;
  over50: number;
}

/** The p-th percentile (0..100) of an ascending list, by nearest rank. */
export function percentile(sorted: number[], p: number): number {
  if (sorted.length === 0) return 0;
  const rank = Math.ceil((p / 100) * sorted.length);
  return sorted[Math.min(sorted.length, Math.max(1, rank)) - 1];
}

export function summarize(samples: number[]): Summary {
  const sorted = [...samples].sort((a, b) => a - b);
  return {
    count: sorted.length,
    p50: percentile(sorted, 50),
    p95: percentile(sorted, 95),
    p99: percentile(sorted, 99),
    max: sorted.length ? sorted[sorted.length - 1] : 0,
    over50: sorted.filter((v) => v > 50).length,
  };
}

const CAP = 1_000_000;
const TIMER_MS = 10;

export interface Report {
  seconds: number;
  frame: Summary;
  timerDrift: Summary;
}

/** `probe` lines a script can grep. Times are in ms. */
export function formatReport(r: Report): string {
  const row = (name: string, s: Summary) =>
    `probe ${name} n=${s.count} p50=${s.p50.toFixed(1)} p95=${s.p95.toFixed(1)} ` +
    `p99=${s.p99.toFixed(1)} max=${s.max.toFixed(1)} over50ms=${s.over50}`;
  return [
    `probe seconds=${r.seconds.toFixed(1)}`,
    row("frame", r.frame),
    row("timer", r.timerDrift),
    `probe bar frame p99 < 50 ms: ${r.frame.p99 < 50 ? "PASS" : "FAIL"}`,
  ].join("\n");
}

export class ResponsivenessLogger {
  private frames: number[] = [];
  private drift: number[] = [];
  private raf = 0;
  private timer = 0;
  private startedAt = 0;
  running = false;

  start(): void {
    if (this.running) return;
    this.running = true;
    this.frames = [];
    this.drift = [];
    this.startedAt = performance.now();
    let last = this.startedAt;
    const tick = (t: number) => {
      if (this.frames.length < CAP) this.frames.push(t - last);
      last = t;
      this.raf = requestAnimationFrame(tick);
    };
    this.raf = requestAnimationFrame(tick);
    let expected = this.startedAt + TIMER_MS;
    const timer = () => {
      const now = performance.now();
      if (this.drift.length < CAP) this.drift.push(Math.max(0, now - expected));
      expected = now + TIMER_MS;
      this.timer = window.setTimeout(timer, TIMER_MS);
    };
    this.timer = window.setTimeout(timer, TIMER_MS);
  }

  /** The first frame delta is dropped: it spans the start-up, not a frame. */
  stop(): Report {
    cancelAnimationFrame(this.raf);
    clearTimeout(this.timer);
    this.running = false;
    return {
      seconds: (performance.now() - this.startedAt) / 1000,
      frame: summarize(this.frames.slice(1)),
      timerDrift: summarize(this.drift),
    };
  }
}

type Listen = (event: string, cb: () => void) => Promise<() => void>;
type Call = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;

/** Each `measure-probe` event toggles the logger; Rust prints what is sent. */
export async function installProbe(listen: Listen, call: Call): Promise<() => void> {
  const logger = new ResponsivenessLogger();
  const send = (text: string) => call("measure_report", { text }).catch(() => {});
  return listen("measure-probe", () => {
    if (logger.running) {
      void send(formatReport(logger.stop()));
    } else {
      logger.start();
      void send("probe recording");
    }
  });
}
