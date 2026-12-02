import { Channel, invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { readText, writeText } from "@tauri-apps/plugin-clipboard-manager";
import { FitAddon } from "@xterm/addon-fit";
import { Unicode11Addon } from "@xterm/addon-unicode11";
import { WebglAddon } from "@xterm/addon-webgl";
import { Terminal } from "@xterm/xterm";
import { keyAction } from "./shortcuts";
import { terminalTheme } from "./theme";

const FONT = '"JetBrains Mono"';

/** One terminal for one workspace root: an xterm instance wired to the root's
 *  backend session. It lives from the root opening to its closing; showing and
 *  hiding it only changes `setActive` (fit on show, never while hidden). */
export interface Controller {
  setActive(active: boolean): void;
  focus(): void;
  hasFocus(): boolean;
  blur(): void;
  dispose(): void;
}

interface ExitPayload {
  root: string;
  code: number | null;
}

/** The fonts must be loaded before the WebGL renderer measures its glyph cell. */
async function loadFonts(): Promise<void> {
  try {
    await Promise.all(
      ["400", "500", "600"].map((w) => document.fonts.load(`${w} 12px ${FONT}`)),
    );
  } catch {
    // Measuring with a fallback font is wrong but not fatal.
  }
}

const INERT: Controller = {
  setActive: () => {},
  focus: () => {},
  hasFocus: () => false,
  blur: () => {},
  dispose: () => {},
};

export function createController(root: string, host: HTMLElement): Controller {
  // Outside the Tauri webview (the unit tests, a plain browser) there is no backend.
  if (!("__TAURI_INTERNALS__" in window)) return INERT;
  let disposed = false;
  let active = false;
  let started = false;
  let exited = false;
  let term: Terminal | null = null;
  let fit: FitAddon | null = null;
  let observer: ResizeObserver | null = null;
  let unlistenExit: (() => void) | null = null;

  const send = (data: string) => void invoke("term_write", { root, data });

  const refit = () => {
    if (!term || !fit || host.clientWidth === 0 || host.clientHeight === 0) return;
    try {
      fit.fit();
    } catch {
      // The renderer is not ready yet; the next resize fits.
    }
  };

  const start = async () => {
    if (!term) return;
    started = true;
    exited = false;
    const t = term;
    const channel = new Channel<ArrayBuffer>();
    channel.onmessage = (buf) => {
      t.write(new Uint8Array(buf), () => {
        void invoke("term_ack", { root, bytes: buf.byteLength });
      });
    };
    t.reset();
    try {
      await invoke("term_start", { root, cols: t.cols, rows: t.rows, onData: channel });
    } catch (e) {
      started = false;
      t.write(`\r\n\x1b[31mterminal failed to start: ${String(e)}\x1b[0m\r\n`);
    }
  };

  const activate = () => {
    refit();
    if (!started) void start();
    term?.refresh(0, Math.max(0, term.rows - 1));
    term?.focus();
  };

  void (async () => {
    await loadFonts();
    if (disposed) return;
    const t = new Terminal({
      fontFamily: `${FONT}, ui-monospace, monospace`,
      fontSize: 12,
      lineHeight: 1.15,
      scrollback: 10000,
      macOptionIsMeta: true,
      cursorBlink: true,
      allowProposedApi: true,
      theme: terminalTheme(),
    });
    term = t;
    fit = new FitAddon();
    t.loadAddon(fit);
    t.loadAddon(new Unicode11Addon());
    t.unicode.activeVersion = "11";
    t.open(host);
    try {
      const gl = new WebglAddon();
      // On context loss, dispose it: xterm falls back to the DOM renderer.
      gl.onContextLoss(() => gl.dispose());
      t.loadAddon(gl);
    } catch (e) {
      console.warn("WebGL renderer unavailable, using the DOM renderer", e);
    }

    t.attachCustomKeyEventHandler((e) => {
      const action = keyAction(e, t.hasSelection());
      switch (action.kind) {
        case "pass":
          return true;
        case "copy":
          e.preventDefault();
          void writeText(t.getSelection());
          return false;
        case "paste":
          e.preventDefault();
          void readText().then((text) => text && t.paste(text));
          return false;
        case "send":
          e.preventDefault();
          send(action.data);
          return false;
        case "swallow":
          return false;
      }
    });

    t.onData((data) => {
      if (exited) {
        if (data === "\r") void start();
        return;
      }
      send(data);
    });
    t.onBinary((s) => {
      const bytes = Array.from(s, (c) => c.charCodeAt(0) & 0xff);
      void invoke("term_write_bytes", { root, data: bytes });
    });
    t.onResize(({ cols, rows }) => {
      if (started) void invoke("term_resize", { root, cols, rows });
    });

    observer = new ResizeObserver(() => {
      if (active) refit();
    });
    observer.observe(host);
    try {
      unlistenExit = await listen<ExitPayload>("terminal-exit", (e) => {
        if (e.payload.root !== root) return;
        exited = true;
        const code = e.payload.code === null ? "" : ` with code ${e.payload.code}`;
        t.write(`\r\n\x1b[2m[shell exited${code}. Press Enter to start a new one.]\x1b[0m\r\n`);
      });
    } catch (e) {
      console.warn("terminal-exit listener failed", e);
    }
    if (disposed) unlistenExit?.();
    if (active) activate();
  })();

  return {
    setActive(next) {
      const changed = next !== active;
      active = next;
      // A hidden terminal is not sent output (the backend queues it), so a flood
      // in another workspace does not cost this page its main thread.
      if (started && changed) void invoke("term_set_hidden", { root, hidden: !next });
      if (next && term) activate();
    },
    focus: () => term?.focus(),
    hasFocus: () => !!term && host.contains(document.activeElement),
    blur: () => term?.blur(),
    dispose() {
      disposed = true;
      observer?.disconnect();
      unlistenExit?.();
      term?.dispose();
      term = null;
    },
  };
}
