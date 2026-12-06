/** Device px of letter spacing that makes xterm's cell as wide as a native terminal's
 *  (N-0060). xterm's WebGL renderer floors the char width in device px
 *  (WebglRenderer.ts:566) and adds round(letterSpacing) to get the cell width (:583).
 *  Native terminals round the advance up, so a fractional width needs 1 px. */
export function cellPad(widthCssPx: number, dpr: number): number {
  if (!Number.isFinite(widthCssPx) || !Number.isFinite(dpr) || widthCssPx <= 0 || dpr <= 0) {
    return 0;
  }
  const w = widthCssPx * dpr;
  const nearest = Math.round(w);
  if (Math.abs(w - nearest) < 1e-6) return 0;
  return Math.ceil(w) - Math.floor(w);
}

/** The advance of "W" in a CSS font (`13px "Family"`), in CSS px, measured like xterm's
 *  TextMetricsMeasureStrategy. 0 when it can't be measured. */
export function measureCharWidth(font: string): number {
  if (typeof OffscreenCanvas === "undefined") return 0;
  const ctx = new OffscreenCanvas(1, 1).getContext("2d");
  if (!ctx) return 0;
  ctx.font = font;
  return ctx.measureText("W").width;
}
