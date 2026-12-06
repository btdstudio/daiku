import { Channel, invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { readText, writeText } from "@tauri-apps/plugin-clipboard-manager";
import { FitAddon } from "@xterm/addon-fit";
import { Unicode11Addon } from "@xterm/addon-unicode11";
import { WebglAddon } from "@xterm/addon-webgl";
import { type ITerminalOptions, type ITheme, Terminal } from "@xterm/xterm";
import { currentSettings, fontReady, fontStack } from "@/settings/settings";
import { cellPad, measureCharWidth } from "./cellPad";
import { keyAction } from "./keys";
import { terminalTheme } from "./theme";

const FONT = '"JetBrains Mono"';
const SYMBOLS = '"Symbols Nerd Font Mono"';

/** A repaint is over when xterm has parsed every chunk and none came for this long
 *  (four of the backend's 4 ms coalesce windows). */
const QUIET_MS = 16;
/** A repaint drop never lasts longer than this, so continuous output can't hold it
 *  open (a 1.5 MB repaint parses in about 20 ms). */
const MAX_DROP_MS = 500;
/** Data this soon after a key, paste or composition event is the person's input,
 *  and is never dropped. IME commits arrive a timer tick after compositionend. */
const USER_MS = 50;
/** A host narrower than this is a pane mid-collapse: no fit, so the pty keeps its size. */
const MIN_FIT_WIDTH = 100;
/** WebGL reloads after a context loss, per controller. */
const MAX_GL_RELOADS = 3;

/** One terminal for one workspace root: an xterm instance wired to the root's
 *  backend session. It lives from the root opening to its closing; showing and
 *  hiding it only changes `setActive` (fit on show, never while hidden). */
export interface Controller {
  setActive(active: boolean): void;
  /** Re-sends `term_set_hidden(false)` when active (the window came back). */
  resync(): void;
  focus(): void;
  hasFocus(): boolean;
  blur(): void;
  /** Gives the terminal a theme, hidden or not (N-0047). */
  setTheme(theme: ITheme): void;
  /** Sets the font once it is available, then refits when shown (N-0047). */
  setOptions(options: FontOptions): void;
  dispose(): void;
}

/** The terminal font: a CSS family list and a size in px. */
export interface FontOptions {
  fontFamily: string;
  fontSize: number;
}

/** The part of xterm's Terminal this uses. */
export interface TerminalLike {
  cols: number;
  rows: number;
  unicode: { activeVersion: string };
  options: { theme?: ITheme; fontFamily?: string; fontSize?: number; letterSpacing?: number };
  open(parent: HTMLElement): void;
  loadAddon(addon: unknown): void;
  write(data: string | Uint8Array, callback?: () => void): void;
  paste(text: string): void;
  selectAll(): void;
  hasSelection(): boolean;
  getSelection(): string;
  refresh(start: number, end: number): void;
  focus(): void;
  blur(): void;
  dispose(): void;
  onData(cb: (data: string) => void): unknown;
  onBinary(cb: (data: string) => void): unknown;
  onResize(cb: (size: { cols: number; rows: number }) => void): unknown;
  attachCustomKeyEventHandler(cb: (e: KeyboardEvent) => boolean): void;
}

export interface FitLike {
  fit(): void;
}

export interface WebglLike {
  onContextLoss(cb: () => void): unknown;
  dispose(): void;
}

export interface ChannelLike {
  onmessage: (buf: ArrayBuffer) => void;
}

export interface TerminalDeps {
  createTerminal(options: ITerminalOptions): TerminalLike;
  createWebgl(): WebglLike;
  createFit(): FitLike;
  createUnicode11(): unknown;
  invoke(cmd: string, args: Record<string, unknown>): Promise<unknown>;
  listen(event: string, cb: (payload: unknown) => void): Promise<() => void>;
  readText(): Promise<string>;
  writeText(text: string): Promise<void>;
  loadFonts(): Promise<void>;
  /** Waits for one font family list to be available; never rejects the caller. */
  loadFont(fontFamily: string): Promise<void>;
  theme(): ITheme;
  font(): FontOptions;
  /** Device px of letter spacing that gives the font a native-width cell (N-0060). */
  cellPad(font: FontOptions): number;
  /** Calls `cb` when the display scale changes; returns the unsubscribe. */
  onScaleChange(cb: () => void): () => void;
  Channel: new () => ChannelLike;
  ResizeObserver: new (cb: () => void) => { observe(el: Element): void; disconnect(): void };
  raf(cb: () => void): number;
}

interface ExitPayload {
  root: string;
  code: number | null;
}

/** The fonts must be loaded before the WebGL renderer measures its glyph cell. */
async function loadFonts(): Promise<void> {
  try {
    await Promise.all([
      document.fonts.load(`400 12px ${FONT}`),
      document.fonts.load(`700 12px ${FONT}`),
      document.fonts.load(`12px ${SYMBOLS}`, ""),
    ]);
  } catch {
    // Measuring with a fallback font is wrong but not fatal.
  }
}

/** Loads the person's font, if it needs loading (an installed font needs none). */
async function loadFont(fontFamily: string): Promise<void> {
  try {
    await document.fonts.load(`12px ${fontFamily}`);
  } catch {
    // Measuring with a fallback font is wrong but not fatal.
  }
}

/** The real dependencies, or null outside the Tauri webview (unit tests, a browser). */
export function defaultDeps(): TerminalDeps | null {
  if (typeof window === "undefined" || !("__TAURI_INTERNALS__" in window)) return null;
  return {
    createTerminal: (o) => new Terminal(o) as unknown as TerminalLike,
    createWebgl: () => new WebglAddon(),
    createFit: () => new FitAddon(),
    createUnicode11: () => new Unicode11Addon(),
    invoke: (cmd, args) => invoke(cmd, args),
    listen: (event, cb) => listen(event, (e) => cb(e.payload)),
    readText,
    writeText,
    loadFonts: async () => {
      await Promise.all([loadFonts(), fontReady()]);
    },
    loadFont,
    theme: () => terminalTheme(),
    font: () => {
      const { fontFamily, fontSize } = currentSettings().terminal;
      return { fontFamily: fontStack(fontFamily), fontSize };
    },
    cellPad: ({ fontFamily, fontSize }) =>
      cellPad(measureCharWidth(`${fontSize}px ${fontFamily}`), window.devicePixelRatio),
    onScaleChange: (cb) => {
      let mq: MediaQueryList | null = null;
      const onChange = () => {
        watch();
        cb();
      };
      const watch = () => {
        mq?.removeEventListener("change", onChange);
        mq = matchMedia(`(resolution: ${window.devicePixelRatio}dppx)`);
        mq.addEventListener("change", onChange);
      };
      watch();
      return () => mq?.removeEventListener("change", onChange);
    },
    Channel: Channel as unknown as new () => ChannelLike,
    ResizeObserver,
    raf: (cb) => requestAnimationFrame(cb),
  };
}

const INERT: Controller = {
  setActive: () => {},
  resync: () => {},
  focus: () => {},
  hasFocus: () => false,
  blur: () => {},
  setTheme: () => {},
  setOptions: () => {},
  dispose: () => {},
};

/** Pasted text without the bracketed-paste markers, so it can't end the paste
 *  early and run the rest as typed input. Ghostty, iTerm2 and kitty do the same. */
export function sanitizePaste(text: string): string {
  return text.replaceAll("\x1b[200~", "").replaceAll("\x1b[201~", "");
}

/** `null` deps give an inert controller. */
export function createController(
  root: string,
  host: HTMLElement,
  deps: TerminalDeps | null,
): Controller {
  if (!deps) return INERT;
  const d = deps;
  let disposed = false;
  let active = false;
  let started = false;
  let exited = false;
  let term: TerminalLike | null = null;
  let fit: FitLike | null = null;
  let observer: { disconnect(): void } | null = null;
  let unlistenExit: (() => void) | null = null;
  let channel: ChannelLike | null = null;
  let glReloads = 0;
  // Settings that arrived before the terminal existed, or that it must take next.
  let pendingTheme: ITheme | null = null;
  let pendingFont: FontOptions | null = null;
  let fontSeq = 0;
  let unsubScale: (() => void) | null = null;
  // Repaint drop (D5): onData and onBinary send nothing while it is set.
  let dropping = false;
  let dropStart = 0;
  let outstanding = 0;
  let userAt = -Infinity;
  const markUser = () => {
    userAt = Date.now();
  };
  // Only data xterm makes while parsing (answers to queries) is dropped, never input.
  const dropNow = () => {
    if (dropping && Date.now() - dropStart >= MAX_DROP_MS) dropping = false;
    return dropping && Date.now() - userAt > USER_MS;
  };
  const USER_EVENTS = ["compositionend", "input"] as const;
  // Edit > Paste: take over from xterm's own handler so the text is sanitized.
  const onPaste = (e: ClipboardEvent) => {
    e.preventDefault();
    e.stopPropagation();
    const text = sanitizePaste(e.clipboardData?.getData("text/plain") ?? "");
    if (!text) return;
    markUser();
    term?.paste(text);
  };
  let quiet: ReturnType<typeof setTimeout> | undefined;

  const call = (cmd: string, args: Record<string, unknown>) => {
    Promise.resolve(d.invoke(cmd, args)).catch((e) => console.warn(`${cmd} failed`, e));
  };
  const send = (data: string) => call("term_write", { root, data });

  // Under MIN_FIT_WIDTH a collapsing pane would shrink the pty to a few columns (S-0028).
  const refit = () => {
    if (!term || !fit || host.clientWidth < MIN_FIT_WIDTH || host.clientHeight === 0) return;
    try {
      fit.fit();
    } catch {
      // The renderer is not ready yet; the next resize fits.
    }
  };

  const armQuiet = () => {
    clearTimeout(quiet);
    quiet = setTimeout(() => {
      quiet = undefined;
      if (outstanding === 0) dropping = false;
    }, QUIET_MS);
  };

  const onChunk = (t: TerminalLike, buf: ArrayBuffer) => {
    if (disposed) return;
    const bytes = new Uint8Array(buf);
    if (bytes[0] === 0x1b && bytes[1] === 0x63) {
      dropping = true;
      dropStart = Date.now();
    }
    if (dropping) {
      clearTimeout(quiet);
      quiet = undefined;
    }
    outstanding += 1;
    t.write(bytes, () => {
      call("term_ack", { root, bytes: buf.byteLength });
      outstanding -= 1;
      if (dropping && outstanding === 0) armQuiet();
    });
  };

  const notice = (t: TerminalLike, text: string) => t.write(`\r\n\x1b[2m${text}\x1b[0m\r\n`);

  const start = async () => {
    const t = term;
    if (!t) return;
    started = true;
    exited = false;
    const ch = new d.Channel();
    ch.onmessage = (buf) => onChunk(t, buf);
    channel = ch;
    try {
      await d.invoke("term_start", { root, cols: t.cols, rows: t.rows, onOutput: ch });
    } catch (e) {
      started = false;
      t.write(`\r\n\x1b[31mterminal failed to start: ${String(e)}\x1b[0m\r\n`);
    }
  };

  // Show order (D4): fit, then term_resize (xterm's onResize), then start or un-hide.
  const activate = () => {
    refit();
    if (!started) void start();
    else call("term_set_hidden", { root, hidden: false });
    term?.refresh(0, Math.max(0, term.rows - 1));
    term?.focus();
  };

  const loadWebgl = (t: TerminalLike) => {
    try {
      const gl = d.createWebgl();
      gl.onContextLoss(() => {
        gl.dispose();
        if (disposed || glReloads >= MAX_GL_RELOADS) return;
        glReloads += 1;
        loadWebgl(t);
        t.refresh(0, Math.max(0, t.rows - 1));
      });
      t.loadAddon(gl);
    } catch (e) {
      console.warn("WebGL renderer unavailable, using the DOM renderer", e);
    }
  };

  void (async () => {
    await d.loadFonts();
    if (disposed) return;
    const font = pendingFont ?? d.font();
    const t = d.createTerminal({
      fontFamily: font.fontFamily,
      fontSize: font.fontSize,
      fontWeightBold: 700,
      lineHeight: 1, // xterm's default; the old 1.15 made rows taller than native (N-0060)
      letterSpacing: d.cellPad(font),
      scrollback: 10000,
      macOptionIsMeta: true,
      cursorBlink: true,
      allowProposedApi: true,
      theme: pendingTheme ?? d.theme(),
    });
    term = t;
    fit = d.createFit();
    t.loadAddon(fit);
    t.loadAddon(d.createUnicode11());
    t.unicode.activeVersion = "11";
    t.open(host);
    loadWebgl(t);

    // The person's input from outside the key handler (IME, dead keys, menu paste).
    for (const ev of USER_EVENTS) host.addEventListener?.(ev, markUser, true);
    host.addEventListener?.("paste", onPaste as EventListener, true);

    t.attachCustomKeyEventHandler((e) => {
      if (e.type === "keydown") markUser();
      const action = keyAction(e, t.hasSelection());
      switch (action.kind) {
        case "pass":
          return true;
        case "app":
          return false;
        case "copy":
          e.preventDefault();
          d.writeText(t.getSelection()).catch((err) => console.warn("copy failed", err));
          return false;
        case "paste":
          e.preventDefault();
          d.readText()
            .then((text) => {
              const clean = sanitizePaste(text);
              if (!clean) return;
              markUser();
              t.paste(clean);
            })
            .catch((err) => console.warn("paste failed", err));
          return false;
        case "selectAll":
          e.preventDefault();
          t.selectAll();
          return false;
        case "send":
          e.preventDefault();
          send(action.data);
          return false;
      }
    });

    t.onData((data) => {
      if (dropNow()) return;
      if (exited) {
        if (data === "\r") void start();
        return;
      }
      send(data);
    });
    t.onBinary((s) => {
      if (dropNow() || exited) return;
      const bytes = Array.from(s, (c) => c.charCodeAt(0) & 0xff);
      call("term_write_bytes", { root, data: bytes });
    });
    t.onResize(({ cols, rows }) => {
      if (started) call("term_resize", { root, cols, rows });
    });

    // At most one fit per frame, and only while shown and not 0 by 0.
    let framePending = false;
    const ro = new d.ResizeObserver(() => {
      if (!active || framePending) return;
      framePending = true;
      d.raf(() => {
        framePending = false;
        if (active && !disposed) refit();
      });
    });
    ro.observe(host);
    observer = ro;

    // A new display scale changes the device-px width, so the pad is recomputed.
    unsubScale = d.onScaleChange(() => {
      if (disposed || !term) return;
      term.options.letterSpacing = d.cellPad(pendingFont ?? d.font());
      if (active) refit();
    });

    try {
      const un = await d.listen("terminal-exit", (payload) => {
        const p = payload as ExitPayload;
        if (p.root !== root) return;
        exited = true;
        notice(
          t,
          p.code === null
            ? "Session ended. Press Enter to start a new one."
            : `Session ended (exit ${p.code}). Press Enter to start a new one.`,
        );
      });
      unlistenExit = un;
      if (disposed) un();
    } catch (e) {
      console.warn("terminal-exit listener failed", e);
    }
    if (active && !disposed) activate();
  })();

  return {
    setActive(next) {
      const changed = next !== active;
      active = next;
      if (!changed) return;
      if (!next) {
        // A hidden terminal is not sent output (the backend queues it).
        if (started) call("term_set_hidden", { root, hidden: true });
        return;
      }
      if (term) activate();
    },
    resync() {
      if (active && started) call("term_set_hidden", { root, hidden: false });
    },
    setTheme(theme) {
      pendingTheme = theme;
      if (term) term.options.theme = theme;
    },
    setOptions(o) {
      pendingFont = o;
      if (!term) return;
      // The latest call wins if a slow font load finishes after a later one.
      const mine = ++fontSeq;
      void Promise.resolve(d.loadFont(o.fontFamily))
        .catch(() => {})
        .then(() => {
          if (disposed || !term || mine !== fontSeq) return;
          term.options.fontFamily = o.fontFamily;
          term.options.fontSize = o.fontSize;
          term.options.letterSpacing = d.cellPad(o);
          // Active: fit, which sends the new size to the pty. Hidden: the next show refits.
          if (active) refit();
        });
    },
    focus: () => term?.focus(),
    hasFocus: () => !!term && host.contains(document.activeElement),
    blur: () => term?.blur(),
    dispose() {
      disposed = true;
      clearTimeout(quiet);
      for (const ev of USER_EVENTS) host.removeEventListener?.(ev, markUser, true);
      host.removeEventListener?.("paste", onPaste as EventListener, true);
      observer?.disconnect();
      unsubScale?.();
      unlistenExit?.();
      if (channel) channel.onmessage = () => {};
      term?.dispose();
      term = null;
    },
  };
}
