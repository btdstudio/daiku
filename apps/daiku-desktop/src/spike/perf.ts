/** SPIKE: an in-page responsiveness logger for N2. Records the gap between
 *  animation frames and how late a 10 ms timer fires, and reports percentiles.
 *  Toggle with Cmd+Shift+L, or start it from the URL with `?perf=1`. */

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

export function formatReport(r: Report): string {
  const row = (name: string, s: Summary) =>
    `${name.padEnd(12)} n=${s.count} p50=${s.p50.toFixed(1)} p95=${s.p95.toFixed(1)} ` +
    `p99=${s.p99.toFixed(1)} max=${s.max.toFixed(1)} over50ms=${s.over50} (ms)`;
  return [
    `responsiveness over ${r.seconds.toFixed(1)} s`,
    row("frame delta", r.frame),
    row("timer drift", r.timerDrift),
    `N2 bar: frame p99 < 50 ms -> ${r.frame.p99 < 50 ? "PASS" : "FAIL"}`,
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

/** A small fixed badge: "recording" while running, the report after a stop. */
function badge(): HTMLElement {
  let el = document.getElementById("spike-perf");
  if (!el) {
    el = document.createElement("pre");
    el.id = "spike-perf";
    el.style.cssText =
      "position:fixed;right:8px;bottom:36px;z-index:9999;margin:0;padding:6px 8px;" +
      "font:11px/1.4 ui-monospace,monospace;color:#ececef;background:#26262acc;" +
      "border:1px solid #2e2e33;border-radius:4px;max-width:70vw;white-space:pre-wrap";
    el.title = "Click to dismiss";
    el.addEventListener("click", () => el?.remove());
    document.body.appendChild(el);
  }
  return el;
}

/** Wire the toggle key and the query flag. Call once at start-up. */
export function installPerfLogger(): void {
  const logger = new ResponsivenessLogger();
  const toggle = () => {
    if (logger.running) {
      const text = formatReport(logger.stop());
      badge().textContent = text;
      console.log(text);
    } else {
      logger.start();
      badge().textContent = "perf: recording (Cmd+Shift+L to stop)";
    }
  };
  window.addEventListener(
    "keydown",
    (e) => {
      if (e.metaKey && e.shiftKey && e.key.toLowerCase() === "l") {
        e.preventDefault();
        e.stopPropagation();
        toggle();
      }
    },
    true,
  );
  if (new URLSearchParams(window.location.search).get("perf") === "1") toggle();
}
