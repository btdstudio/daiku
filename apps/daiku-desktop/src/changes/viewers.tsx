import { useMemo } from "react";

export type ViewerKind = "markdown" | "json" | "text";

/** The viewer for a file, from the extension of the path's last segment. A leading
 *  dot alone (a dotfile) is not an extension. */
export function viewerFor(path: string): ViewerKind {
  const name = path.slice(path.lastIndexOf("/") + 1);
  const dot = name.lastIndexOf(".");
  const ext = dot > 0 ? name.slice(dot + 1).toLowerCase() : "";
  if (ext === "md" || ext === "markdown") return "markdown";
  if (ext === "json") return "json";
  return "text";
}

/** Text as written, in monospace, wrapped. A React child, so never markup. */
export function TextView({ text }: { text: string }) {
  return (
    <pre className="whitespace-pre-wrap break-words p-4 font-mono text-list text-ink">{text}</pre>
  );
}

/**
 * The characters ADR-0008 shows as escapes (crates/daiku-core/src/text.rs `escaped`),
 * less C0, which JSON.stringify already escapes.
 */
const HIDDEN = /[\u007f-\u009f\u061c\u200b\u200e\u200f\u2028\u2029\u202a-\u202e\u2066-\u2069\ufeff\u{e0000}-\u{e007f}]/gu;

/** A JSON `\u` escape for one code point, a surrogate pair above the BMP. */
function jsonEscape(ch: string): string {
  const hex = (n: number) => `\\u${n.toString(16).padStart(4, "0")}`;
  const cp = ch.codePointAt(0) ?? 0;
  if (cp < 0x10000) return hex(cp);
  const v = cp - 0x10000;
  return hex(0xd800 + (v >> 10)) + hex(0xdc00 + (v & 0x3ff));
}

/** JSON pretty-printed with two spaces; text that doesn't parse shows as it is. */
/**
 * Pretty-printing indents every line by its depth, so deep nesting grows
 * quadratically (security review finding 1). Estimate the output's size in one
 * pass over the text, skipping string contents, and stop once it passes `budget`.
 */
function prettyCost(text: string, budget: number): number {
  let cost = 0;
  let depth = 0;
  let prev = "";
  let inString = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (inString) {
      cost++;
      if (c === "\\") i++;
      else if (c === '"') inString = false;
    } else if (c === " " || c === "\n" || c === "\r" || c === "\t") {
      continue;
    } else {
      cost++;
      if (c === "]" || c === "}") {
        depth = Math.max(0, depth - 1);
        if (prev !== "[" && prev !== "{") cost += 2 * depth + 1;
      } else if (prev === "[" || prev === "{" || c === ",") {
        cost += 2 * depth + 1;
      }
      if (c === "[" || c === "{") depth++;
      else if (c === '"') inString = true;
      prev = c;
    }
    if (cost > budget) return cost;
  }
  return cost;
}

const MIN_PRETTY_BUDGET = 1048576;

export function JsonView({ text }: { text: string }) {
  const shown = useMemo(() => {
    try {
      const budget = Math.max(4 * text.length, MIN_PRETTY_BUDGET);
      if (prettyCost(text, budget) > budget) return text;
      return JSON.stringify(JSON.parse(text), null, 2).replace(HIDDEN, jsonEscape);
    } catch {
      return text;
    }
  }, [text]);
  return <TextView text={shown} />;
}

/** In place of a file that can't be shown: not text, or too large (with its size). */
export function NoPreview({ path, bytes }: { path: string; bytes?: number }) {
  return (
    <div className="p-4 text-list text-ink-faint">
      <p>No preview</p>
      <p className="font-mono">{path}</p>
      {typeof bytes === "number" && (
        <p>{`${(Math.round((bytes * 10) / 1048576) / 10).toFixed(1)} MiB`}</p>
      )}
    </div>
  );
}
