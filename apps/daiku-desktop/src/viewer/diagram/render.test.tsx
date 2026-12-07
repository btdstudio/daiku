import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const initialize = vi.fn();
const render = vi.fn();
vi.mock("mermaid", () => ({ default: { initialize, render } }));

import {
  firstLine,
  loader,
  MAX_SOURCE,
  RENDER_MS,
  renderDiagram,
  resetRenderForTests,
  toImage,
} from "./render";

const SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" id="d" viewBox="0 0 120.5 60" style="max-width: 120.5px;"><g><rect width="10" height="10"/></g></svg>';

beforeEach(() => {
  initialize.mockReset();
  render.mockReset();
  render.mockResolvedValue({ svg: SVG });
  resetRenderForTests();
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("toImage", () => {
  it("sizes from the viewBox, drops max-width and returns a data URL", () => {
    const img = toImage(SVG);
    expect(img.width).toBe(120.5);
    expect(img.height).toBe(60);
    expect(img.url.startsWith("data:image/svg+xml;charset=utf-8,")).toBe(true);
    const xml = decodeURIComponent(img.url.slice(img.url.indexOf(",") + 1));
    expect(xml).toContain('width="120.5"');
    expect(xml).toContain('height="60"');
    expect(xml).not.toContain("max-width");
  });

  it("throws on bad SVG or a missing or invalid viewBox", () => {
    expect(() => toImage("<svg")).toThrow();
    expect(() => toImage("<div/>")).toThrow();
    expect(() => toImage('<svg xmlns="http://www.w3.org/2000/svg"/>')).toThrow();
    expect(() => toImage('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0 5"/>')).toThrow();
    expect(() => toImage('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 a b"/>')).toThrow();
  });
});

describe("firstLine", () => {
  it("keeps the first line, trimmed", () => {
    expect(firstLine("  Parse error on line 2:\nsource here")).toBe("Parse error on line 2:");
  });
  it("cuts at 120 characters with ...", () => {
    const out = firstLine("x".repeat(300));
    expect(out).toBe(`${"x".repeat(120)}...`);
  });
});

describe("renderDiagram", () => {
  it("configures Mermaid strictly", async () => {
    const r = await renderDiagram("flowchart LR\n a-->b", 1);
    expect(r.kind).toBe("image");
    expect(initialize).toHaveBeenCalledTimes(1);
    const cfg = initialize.mock.calls[0][0];
    expect(cfg).toMatchObject({
      startOnLoad: false,
      securityLevel: "strict",
      htmlLabels: false,
      suppressErrorRendering: true,
      maxTextSize: 20000,
      maxEdges: 500,
      theme: "base",
      darkMode: true,
      fontFamily: "system-ui, sans-serif",
    });
    expect(cfg.secure).toEqual([
      "secure",
      "securityLevel",
      "startOnLoad",
      "maxTextSize",
      "suppressErrorRendering",
      "maxEdges",
      "htmlLabels",
    ]);
    expect(cfg.themeVariables).toHaveProperty("primaryColor");
    expect(render.mock.calls[0][0]).toMatch(/^daiku-mermaid-\d+$/);
  });

  it("reports a failure as its first line", async () => {
    render.mockRejectedValue(new Error(`Parse error on line 2:\n${"y".repeat(50)}`));
    expect(await renderDiagram("bad", 1)).toEqual({ kind: "failed", message: "Parse error on line 2:" });
  });

  it("fails on SVG without a viewBox", async () => {
    render.mockResolvedValue({ svg: '<svg xmlns="http://www.w3.org/2000/svg"/>' });
    expect((await renderDiagram("nobox", 1)).kind).toBe("failed");
  });

  it("skips a source over the limit without loading Mermaid", async () => {
    const load = vi.spyOn(loader, "load");
    const r = await renderDiagram("x".repeat(MAX_SOURCE + 1), 1);
    expect(r).toEqual({ kind: "skipped", note: "Diagram not rendered: over 20,000 characters" });
    expect(load).not.toHaveBeenCalled();
    expect(render).not.toHaveBeenCalled();
  });

  it("doesn't cache a failed load, so the next request tries again", async () => {
    const load = vi.spyOn(loader, "load").mockRejectedValueOnce(new Error("chunk failed\nmore"));
    expect(await renderDiagram("retry", 1)).toEqual({ kind: "failed", message: "chunk failed" });
    expect((await renderDiagram("retry", 1)).kind).toBe("image");
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("gives up after the time bound and moves on", async () => {
    vi.useFakeTimers();
    render.mockImplementationOnce(() => new Promise(() => {}));
    const slow = renderDiagram("slow", 1);
    const next = renderDiagram("next", 1);
    await vi.advanceTimersByTimeAsync(RENDER_MS + 1);
    expect(await slow).toEqual({ kind: "skipped", note: "Diagram not rendered: took too long" });
    expect((await next).kind).toBe("image");
  });

  it("never overlaps two renders", async () => {
    let active = 0;
    let max = 0;
    render.mockImplementation(async () => {
      active++;
      max = Math.max(max, active);
      await new Promise((r) => setTimeout(r, 5));
      active--;
      return { svg: SVG };
    });
    await Promise.all([renderDiagram("a", 1), renderDiagram("b", 1), renderDiagram("c", 1)]);
    expect(render).toHaveBeenCalledTimes(3);
    expect(max).toBe(1);
  });

  it("caches by theme and source", async () => {
    await renderDiagram("a", 1);
    await renderDiagram("a", 1);
    expect(render).toHaveBeenCalledTimes(1);
    await renderDiagram("a", 2);
    expect(render).toHaveBeenCalledTimes(2);
  });

  it("drops the oldest entry past 100", async () => {
    for (let i = 0; i < 101; i++) await renderDiagram(`d${i}`, 1);
    expect(render).toHaveBeenCalledTimes(101);
    await renderDiagram("d100", 1);
    expect(render).toHaveBeenCalledTimes(101);
    await renderDiagram("d0", 1);
    expect(render).toHaveBeenCalledTimes(102);
  });
});
