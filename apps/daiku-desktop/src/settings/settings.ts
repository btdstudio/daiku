import { invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { useSyncExternalStore } from "react";
import { registerFont, unregisterFonts } from "./fontLoader";

/** The settings the page uses: what Rust validated, after the font check. */
export interface Settings {
  theme: string;
  terminal: { fontFamily: string | null; fontSize: number };
  warnings: string[];
  /** Counts up one frame after `data-theme` changes, so computed style holds the new values. */
  themeKey: number;
}

/** What `settings_load` returns. */
interface Loaded {
  theme: string;
  fontFamily: string | null;
  fontSize: number;
  warnings: string[];
}

const DEFAULT_THEME = "daiku";
const DEFAULT_SIZE = 12;
/** A load that takes longer is given up on, so the window never waits on it. */
const LOAD_CAP_MS = 300;
const EVENT = "settings-changed";

// The bundled fonts, as in terminal/controller.ts.
const BUNDLED = '"JetBrains Mono", "Symbols Nerd Font Mono", ui-monospace, monospace';

/** xterm's `fontFamily`: the person's font first, then the bundled ones (D10). The name is
 *  safe to quote because Rust refused quotes, backslashes and control characters. */
export function fontStack(family: string | null): string {
  return family ? `"${family}", ${BUNDLED}` : BUNDLED;
}

const defaults = (): Settings => ({
  theme: DEFAULT_THEME,
  terminal: { fontFamily: null, fontSize: DEFAULT_SIZE },
  warnings: [],
  themeKey: 0,
});

let state: Settings = defaults();
const listeners = new Set<() => void>();
let listening = false;
let seq = 0;
// The person's font (N-0047 D18): registered after the first publish, once per family.
let fontTarget: string | null = null;
let fontOk = false;
let fontWarning: string | null = null;
let fontPending = false;
let fontDone: Promise<void> = Promise.resolve();
let baseWarnings: string[] = [];

/** Resolves when the person's font is registered or has failed. A terminal created
 *  at start-up waits for it so it measures its cell with the right font. */
export function fontReady(): Promise<void> {
  return fontDone;
}

function publish(next: Settings) {
  state = next;
  for (const l of listeners) l();
}

const inTauri = () => typeof window !== "undefined" && "__TAURI_INTERNALS__" in window;

function setThemeAttribute(theme: string) {
  const root = document.documentElement;
  if (theme === DEFAULT_THEME) root.removeAttribute("data-theme");
  else root.setAttribute("data-theme", theme);
}

async function fetchLoaded(): Promise<Loaded> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const cap = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(new Error("timed out")), LOAD_CAP_MS);
  });
  try {
    return await Promise.race([invoke<Loaded>("settings_load"), cap]);
  } finally {
    clearTimeout(timer);
  }
}

/** Reads the settings, applies `data-theme`, checks the font and publishes the result. */
export async function loadSettings(): Promise<Settings> {
  if (!inTauri()) return state;
  ensureListening();
  const mine = ++seq;
  let loaded: Loaded;
  try {
    loaded = await fetchLoaded();
  } catch (e) {
    loaded = {
      theme: DEFAULT_THEME,
      fontFamily: null,
      fontSize: DEFAULT_SIZE,
      warnings: [`Settings could not be loaded (${String(e)}). Using defaults.`],
    };
  }
  if (mine !== seq) return state;

  const family = loaded.fontFamily;
  baseWarnings = [...loaded.warnings];
  let fontFamily = state.terminal.fontFamily;
  if (family === null) {
    if (fontTarget !== null) unregisterFonts();
    fontTarget = null;
    fontOk = false;
    fontPending = false;
    fontWarning = null;
    fontFamily = null;
  } else if (family === fontTarget && (fontOk || fontPending)) {
    // Unchanged: nothing is registered again. A load still running publishes itself.
    fontFamily = fontOk ? family : fontFamily;
  } else {
    // A new family, or the same one whose last attempt failed (it may be installed now).
    fontTarget = family;
    fontOk = false;
    fontWarning = null;
    fontPending = true;
    fontDone = registerFont(family).then((warning) => {
      if (fontTarget !== family) return;
      fontPending = false;
      fontOk = warning === null;
      fontWarning = warning;
      publish({
        ...state,
        terminal: { ...state.terminal, fontFamily: fontOk ? family : null },
        warnings: withFontWarning(),
      });
    });
  }
  const changed = state.theme !== loaded.theme;
  setThemeAttribute(loaded.theme);
  publish({
    theme: loaded.theme,
    terminal: { fontFamily, fontSize: loaded.fontSize },
    warnings: withFontWarning(),
    themeKey: state.themeKey,
  });
  if (changed) {
    requestAnimationFrame(() => {
      if (mine === seq) publish({ ...state, themeKey: state.themeKey + 1 });
    });
  }
  return state;
}

const withFontWarning = () => (fontWarning ? [...baseWarnings, fontWarning] : [...baseWarnings]);

function ensureListening() {
  if (listening) return;
  listening = true;
  listen(EVENT, () => void loadSettings()).catch((e) => {
    listening = false;
    console.warn("settings listener failed", e);
  });
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

/** The live settings. */
export function useSettings(): Settings {
  return useSyncExternalStore(subscribe, () => state);
}

/** The settings as last published, for code outside React. */
export function currentSettings(): Settings {
  return state;
}

/** Resets the store. Tests only. */
export function resetSettingsForTests() {
  seq += 1;
  state = defaults();
  listening = false;
  fontTarget = null;
  fontOk = false;
  fontPending = false;
  fontWarning = null;
  fontDone = Promise.resolve();
  baseWarnings = [];
  listeners.clear();
  if (typeof document !== "undefined") document.documentElement.removeAttribute("data-theme");
}
