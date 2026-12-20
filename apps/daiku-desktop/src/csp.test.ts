// eslint-disable-next-line @typescript-eslint/ban-ts-comment -- test compiles under Vitest; app tsconfig has no node types.
// @ts-nocheck
import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { stripCspMeta } from "../vite.csp";

/** Each directive that governs script, with the CSP3 fallback chain it reads. */
const SCRIPT_DIRECTIVES: Record<string, string[]> = {
  "script-src": ["script-src", "default-src"],
  "script-src-elem": ["script-src-elem", "script-src", "default-src"],
  "script-src-attr": ["script-src-attr", "script-src", "default-src"],
  "worker-src": ["worker-src", "child-src", "script-src", "default-src"],
};

/** Directive name to its lowercased sources. The first of a repeated name wins, as in CSP. */
function directives(csp: string): Map<string, string[]> {
  const out = new Map<string, string[]>();
  for (const part of csp.split(";")) {
    const [name, ...sources] = part.trim().toLowerCase().split(/\s+/);
    if (name && !out.has(name)) out.set(name, sources);
  }
  return out;
}

/**
 * A source that lets script run from inline text, eval, or somewhere outside the bundle.
 * Only quoted keywords (`'self'`, `'none'`, `'strict-dynamic'`, nonces, hashes) can pass:
 * every host or scheme source (`https:`, `data:`, `cdn.example.com`, `*`) is unquoted.
 */
function loosens(source: string): boolean {
  return !source.startsWith("'") || source.includes("unsafe");
}

/**
 * One message per way the script policy is loosened, empty when clean. Each script directive
 * is judged through its fallback chain (CSP3), so style-src does not count.
 * `csp` is read as a string: the pin below fails if Tauri's object form is used.
 */
function scriptPolicyProblems(csp: string): string[] {
  const d = directives(csp);
  const problems: string[] = [];
  for (const [name, chain] of Object.entries(SCRIPT_DIRECTIVES)) {
    const from = chain.find((n) => d.has(n));
    for (const source of from ? d.get(from) : []) {
      if (loosens(source)) problems.push(`${name} (from ${from}) allows ${source}`);
    }
  }
  return problems;
}

const TODAY =
  "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src ipc: http://ipc.localhost; base-uri 'none'; form-action 'none'; object-src 'none'";

const INDEX_POLICY =
  "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'self' ipc: http://ipc.localhost; base-uri 'none'; form-action 'none'; object-src 'none'";

function indexPolicies(): string[] {
  const html = fs.readFileSync(path.join(process.cwd(), "index.html"), "utf8");
  return [...html.matchAll(/<meta\s+http-equiv="Content-Security-Policy"\s+content="([^"]*)"/g)].map((m) => m[1]);
}

describe("index.html csp", () => {
  it("has exactly one CSP meta, equal to the pinned policy", () => {
    expect(indexPolicies()).toEqual([INDEX_POLICY]);
  });

  it("allows no inline, eval or outside script", () => {
    expect(scriptPolicyProblems(indexPolicies()[0])).toEqual([]);
  });

  it("sets base-uri, form-action and object-src to 'none'", () => {
    const d = directives(indexPolicies()[0]);
    for (const name of ["base-uri", "form-action", "object-src"]) {
      expect(d.get(name), name).toEqual(["'none'"]);
    }
  });
});

describe("stripCspMeta", () => {
  it("removes the CSP meta and leaves the rest of index.html", () => {
    const html = fs.readFileSync(path.join(process.cwd(), "index.html"), "utf8");
    const out = stripCspMeta(html);
    expect(out).not.toContain("Content-Security-Policy");
    expect(out).toContain('<meta charset="UTF-8" />');
    expect(out).toContain("<title>daiku</title>");
    expect(out).toContain('<script type="module" src="/src/main.tsx"></script>');
  });
});

describe("csp", () => {
  it("is unchanged (no font-src, no data: for fonts)", () => {
    const conf = JSON.parse(fs.readFileSync(path.join(process.cwd(), "src-tauri/tauri.conf.json"), "utf8"));
    expect(conf.app.security.csp).toBe(
      "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src ipc: http://ipc.localhost; base-uri 'none'; form-action 'none'; object-src 'none'",
    );
  });

  it("allows no inline, eval or outside script", () => {
    const conf = JSON.parse(fs.readFileSync(path.join(process.cwd(), "src-tauri/tauri.conf.json"), "utf8"));
    expect(scriptPolicyProblems(conf.app.security.csp)).toEqual([]);
  });

  it("sets no other security option", () => {
    const conf = JSON.parse(fs.readFileSync(path.join(process.cwd(), "src-tauri/tauri.conf.json"), "utf8"));
    // devCsp, dangerousDisableAssetCspModification, freezePrototype and the rest can weaken
    // the policy without touching the csp string, so any new key needs a deliberate change here.
    expect(Object.keys(conf.app.security)).toEqual(["csp"]);
    expect(conf.app.withGlobalTauri).toBeUndefined();
  });

  it("sets base-uri, form-action and object-src to 'none'", () => {
    const conf = JSON.parse(fs.readFileSync(path.join(process.cwd(), "src-tauri/tauri.conf.json"), "utf8"));
    const d = directives(conf.app.security.csp);
    for (const name of ["base-uri", "form-action", "object-src"]) {
      expect(d.get(name), name).toEqual(["'none'"]);
    }
  });

  it("the script check fails on loosened policies", () => {
    for (const bad of [
      "default-src 'self' 'unsafe-inline'",
      "default-src 'self'; script-src 'self' 'unsafe-eval'",
      "default-src 'self'; script-src-elem 'self' 'unsafe-inline'",
      "default-src 'self'; script-src 'self' data:",
      "default-src 'self'; script-src 'self' https://cdn.example.com",
      "default-src 'self'; script-src 'self' cdn.example.com",
      "default-src 'self'; script-src 'self' ws:",
      "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'",
      "default-src 'self'; worker-src blob:",
      "default-src 'self'; child-src blob:",
      "default-src *",
    ]) {
      expect(scriptPolicyProblems(bad), bad).not.toEqual([]);
    }
  });

  it("the script check ignores style and judges script-src over default-src", () => {
    for (const ok of [
      TODAY,
      "default-src 'self' 'unsafe-inline'; script-src 'self'",
      "default-src 'none'; script-src 'self' 'strict-dynamic' 'sha256-abc='",
      "default-src 'self'; worker-src 'self'",
    ]) {
      expect(scriptPolicyProblems(ok), ok).toEqual([]);
    }
  });
});
