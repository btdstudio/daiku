import type { Plugin } from "vite";

const CSP_META = /[ \t]*<meta\s+http-equiv="Content-Security-Policy"[^>]*>\n?/g;

/** index.html without its CSP meta. */
export function stripCspMeta(html: string): string {
  return html.replace(CSP_META, "");
}

/**
 * Dev only: the React refresh preamble is an inline script, which the CSP blocks.
 * The built index.html keeps the meta. Tauri dev loads without a CSP too.
 */
export const stripCspInDev: Plugin = {
  name: "daiku:strip-csp-in-dev",
  apply: "serve",
  transformIndexHtml: stripCspMeta,
};
