import { mermaidTheme } from "./theme";

export const MAX_DIAGRAMS = 20;
export const MAX_SOURCE = 20_000;
export const RENDER_MS = 4_000;
const CACHE_MAX = 100;
const MESSAGE_MAX = 120;

export type Rendered =
  | { kind: "image"; url: string; width: number; height: number }
  | { kind: "failed"; message: string }
  | { kind: "skipped"; note: string };

type Mermaid = (typeof import("mermaid"))["default"];

let loaded: Promise<Mermaid> | undefined;

/** Mermaid, imported on first use only. Exported so tests can spy on it. */
export const loader = {
  load(): Promise<Mermaid> {
    // A failed import is forgotten, so the next diagram tries again.
    loaded ??= import("mermaid").then(
      (m) => m.default,
      (e: unknown) => {
        loaded = undefined;
        throw e;
      },
    );
    return loaded;
  },
};

/** The first line of an error message, trimmed and cut to 120 characters with "...". */
export function firstLine(message: string): string {
  const line = message.split(/\r?\n/, 1)[0].trim();
  return line.length > MESSAGE_MAX ? `${line.slice(0, MESSAGE_MAX)}...` : line;
}

/** The SVG as an `<img>`-ready data URL sized from its viewBox. Parsing runs nothing. */
export function toImage(svg: string): { url: string; width: number; height: number } {
  const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
  const root = doc.documentElement;
  if (!root || root.nodeName.toLowerCase() !== "svg" || doc.querySelector("parsererror")) {
    throw new Error("The diagram's SVG could not be read");
  }
  const parts = (root.getAttribute("viewBox") ?? "").trim().split(/[\s,]+/).map(Number);
  const [width, height] = [parts[2], parts[3]];
  if (parts.length !== 4 || !(width > 0) || !(height > 0) || !Number.isFinite(width + height)) {
    throw new Error("The diagram's SVG has no valid viewBox");
  }
  root.setAttribute("width", String(width));
  root.setAttribute("height", String(height));
  root.style.removeProperty("max-width");
  if (!root.getAttribute("style")) root.removeAttribute("style");
  const xml = new XMLSerializer().serializeToString(root);
  return { url: `data:image/svg+xml;charset=utf-8,${encodeURIComponent(xml)}`, width, height };
}

let counter = 0;
let tail: Promise<unknown> = Promise.resolve();
const cache = new Map<string, Promise<Rendered>>();

/** Failures from loading Mermaid, not from the diagram: never cached. */
const loadFailures = new WeakSet<Rendered>();

async function run(source: string): Promise<Rendered> {
  let mermaid: Mermaid;
  try {
    mermaid = await loader.load();
  } catch (e) {
    const failed: Rendered = { kind: "failed", message: firstLine(e instanceof Error ? e.message : String(e)) };
    loadFailures.add(failed);
    return failed;
  }
  try {
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      htmlLabels: false,
      suppressErrorRendering: true,
      maxTextSize: MAX_SOURCE,
      maxEdges: 500,
      theme: "base",
      darkMode: true,
      themeVariables: mermaidTheme(),
      fontFamily: "system-ui, sans-serif",
      // Mermaid's default list plus htmlLabels: a `%%{init}%%` directive can't change these.
      secure: [
        "secure",
        "securityLevel",
        "startOnLoad",
        "maxTextSize",
        "suppressErrorRendering",
        "maxEdges",
        "htmlLabels",
      ],
    });
    let timer: ReturnType<typeof setTimeout> | undefined;
    const timeout = new Promise<"timeout">((resolve) => {
      timer = setTimeout(() => resolve("timeout"), RENDER_MS);
    });
    const work = mermaid.render(`daiku-mermaid-${++counter}`, source);
    // A render that loses the race keeps running; its late result is dropped.
    work.catch(() => {});
    const done = await Promise.race([work, timeout]).finally(() => clearTimeout(timer));
    if (done === "timeout") {
      return { kind: "skipped", note: "Diagram not rendered: took too long" };
    }
    return { kind: "image", ...toImage(done.svg) };
  } catch (e) {
    return { kind: "failed", message: firstLine(e instanceof Error ? e.message : String(e)) };
  }
}

/** One diagram as an image, a failure or a skip. Cached by theme and source; one render at a time. */
export function renderDiagram(source: string, themeKey: number): Promise<Rendered> {
  if (source.length > MAX_SOURCE) {
    return Promise.resolve({ kind: "skipped", note: `Diagram not rendered: over ${MAX_SOURCE.toLocaleString("en-US")} characters` });
  }
  const key = `${themeKey}\0${source}`;
  const hit = cache.get(key);
  if (hit) return hit;
  const job = tail.then(() => run(source));
  tail = job;
  cache.set(key, job);
  if (cache.size > CACHE_MAX) cache.delete(cache.keys().next().value as string);
  void job.then((r) => {
    if (loadFailures.has(r) && cache.get(key) === job) cache.delete(key);
  });
  return job;
}

/** Test seam: forget cached renders. */
export function resetRenderForTests() {
  cache.clear();
  tail = Promise.resolve();
  counter = 0;
}
