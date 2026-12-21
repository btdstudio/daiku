import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import {
  type ChannelLike,
  createController,
  defaultDeps,
  sanitizePaste,
  type FitLike,
  type TerminalDeps,
  type TerminalLike,
  type WebglLike,
} from "./controller";
import { available } from "@/lib/bridge";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

const ready = vi.hoisted(() => ({ promise: Promise.resolve() as Promise<void> }));
vi.mock("@/settings/settings", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/settings/settings")>()),
  fontReady: () => ready.promise,
}));

const ESC_C = [0x1b, 0x63];

class FakeTerm implements TerminalLike {
  cols = 80;
  rows = 24;
  unicode = { activeVersion: "6" };
  options: Record<string, unknown> & TerminalLike["options"];
  writes: { data: string | Uint8Array; done?: () => void }[] = [];
  pasted: string[] = [];
  selected = "";
  selectAllCalls = 0;
  refreshes: [number, number][] = [];
  disposed = false;
  handler: ((e: KeyboardEvent) => boolean) | null = null;
  dataCb: (d: string) => void = () => {};
  binaryCb: (d: string) => void = () => {};
  resizeCb: (s: { cols: number; rows: number }) => void = () => {};
  constructor(options: Record<string, unknown>) {
    this.options = options as FakeTerm["options"];
  }
  open() {}
  loadAddon() {}
  write(data: string | Uint8Array, done?: () => void) {
    this.writes.push({ data, done });
  }
  paste(t: string) {
    this.pasted.push(t);
  }
  selectAll() {
    this.selectAllCalls += 1;
  }
  hasSelection() {
    return this.selected !== "";
  }
  getSelection() {
    return this.selected;
  }
  refresh(a: number, b: number) {
    this.refreshes.push([a, b]);
  }
  focus() {}
  blur() {}
  dispose() {
    this.disposed = true;
  }
  onData(cb: (d: string) => void) {
    this.dataCb = cb;
  }
  onBinary(cb: (d: string) => void) {
    this.binaryCb = cb;
  }
  onResize(cb: (s: { cols: number; rows: number }) => void) {
    this.resizeCb = cb;
  }
  attachCustomKeyEventHandler(cb: (e: KeyboardEvent) => boolean) {
    this.handler = cb;
  }
  /** Complete every write callback, as xterm does once parsed. */
  flush() {
    for (const w of this.writes.splice(0)) w.done?.();
  }
  text() {
    return this.writes.map((w) => (typeof w.data === "string" ? w.data : "")).join("");
  }
}

class FakeGl implements WebglLike {
  lost: () => void = () => {};
  disposed = false;
  onContextLoss(cb: () => void) {
    this.lost = cb;
  }
  dispose() {
    this.disposed = true;
  }
}

class FakeChannel implements ChannelLike {
  onmessage: (buf: ArrayBuffer) => void = () => {};
}

interface Rig {
  deps: TerminalDeps;
  calls: [string, Record<string, unknown>][];
  term: () => FakeTerm;
  terms: FakeTerm[];
  gls: FakeGl[];
  fit: { count: number; onFit: () => void };
  events: Map<string, (p: unknown) => void>;
  unlisten: Mock<() => void>;
  clip: { written: string[]; read: string };
  frames: (() => void)[];
  observers: { cb: () => void; disconnected: boolean }[];
  glFails: { n: number };
  channel: () => FakeChannel;
  names: () => string[];
  /** Resolves every loadFont call made so far. */
  fonts: { family: string; done: () => void }[];
  font: { fontFamily: string; fontSize: number };
  /** Letter spacing by font size, for the fake cellPad; default 0. */
  pads: Map<number, number>;
  scale: { cbs: Set<() => void>; unsubscribed: number };
}

function rig(): Rig {
  const calls: Rig["calls"] = [];
  const terms: FakeTerm[] = [];
  const gls: FakeGl[] = [];
  const events = new Map<string, (p: unknown) => void>();
  const unlisten = vi.fn<() => void>();
  const clip = { written: [] as string[], read: "" };
  const frames: (() => void)[] = [];
  const observers: Rig["observers"] = [];
  const fit = { count: 0, onFit: () => {} };
  const glFails = { n: 0 };
  const fonts: Rig["fonts"] = [];
  const font = {
    fontFamily: '"JetBrains Mono", "Symbols Nerd Font Mono", ui-monospace, monospace',
    fontSize: 12,
  };
  const pads = new Map<number, number>();
  const scale = { cbs: new Set<() => void>(), unsubscribed: 0 };
  const channels: FakeChannel[] = [];
  const deps: TerminalDeps = {
    createTerminal: (o) => {
      const t = new FakeTerm(o as Record<string, unknown>);
      terms.push(t);
      return t;
    },
    createWebgl: () => {
      if (glFails.n > 0) {
        glFails.n -= 1;
        throw new Error("no webgl");
      }
      const g = new FakeGl();
      gls.push(g);
      return g;
    },
    createFit: (): FitLike => ({
      fit: () => {
        fit.count += 1;
        fit.onFit();
      },
    }),
    createUnicode11: () => ({}),
    invoke: async (cmd, args) => {
      calls.push([cmd, args]);
    },
    listen: async (event, cb) => {
      events.set(event, cb);
      return unlisten;
    },
    readText: async () => clip.read,
    writeText: async (t) => {
      clip.written.push(t);
    },
    loadFonts: async () => {},
    loadFont: (family) => new Promise<void>((done) => fonts.push({ family, done })),
    theme: () => ({}),
    font: () => ({ ...font }),
    cellPad: (f) => pads.get(f.fontSize) ?? 0,
    onScaleChange: (cb) => {
      scale.cbs.add(cb);
      return () => {
        scale.cbs.delete(cb);
        scale.unsubscribed += 1;
      };
    },
    Channel: class extends FakeChannel {
      constructor() {
        super();
        channels.push(this);
      }
    },
    ResizeObserver: class {
      constructor(cb: () => void) {
        observers.push({ cb, disconnected: false });
      }
      observe() {}
      disconnect() {
        observers[observers.length - 1].disconnected = true;
      }
    },
    raf: (cb) => frames.push(cb),
  };
  return {
    deps,
    calls,
    terms,
    gls,
    fit,
    events,
    unlisten,
    clip,
    frames,
    observers,
    glFails,
    term: () => terms[0],
    channel: () => channels[channels.length - 1],
    names: () => calls.map((c) => c[0]),
    fonts,
    font,
    pads,
    scale,
  };
}

// A plain object: these tests run in Node, and the controller reads only the size.
const sized = (clientWidth = 800, clientHeight = 600) =>
  ({ clientWidth, clientHeight, contains: () => false }) as unknown as HTMLElement;
// A host that holds listeners, so a paste event can be dispatched at it.
const listening = () => {
  const target = new EventTarget();
  return Object.assign(target, {
    clientWidth: 800,
    clientHeight: 600,
    contains: () => false,
  }) as unknown as HTMLElement;
};
const pasteEvent = (text: string) =>
  Object.assign(new Event("paste", { cancelable: true }), {
    clipboardData: { getData: () => text },
  });
const settle = () => vi.advanceTimersByTimeAsync(0);
const keydown = (init: Partial<KeyboardEvent>) =>
  Object.assign(new Event("keydown", { cancelable: true }), {
    key: "a",
    metaKey: false,
    ctrlKey: false,
    altKey: false,
    shiftKey: false,
    ...init,
  }) as unknown as KeyboardEvent;

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe("sanitizePaste", () => {
  it("removes every start and end marker, including adjacent ones", () => {
    expect(sanitizePaste("a\x1b[200~b\x1b[201~\x1b[201~\x1b[200~c")).toBe("abc");
  });

  it("leaves other escapes and normal text alone", () => {
    const t = "ls\x1b[31m red\x1b[0m\r\n[201~ 200~";
    expect(sanitizePaste(t)).toBe(t);
  });
});

describe("createController", () => {
  it("null deps give an inert controller", () => {
    const c = createController("/w", sized(), null);
    c.setActive(true);
    c.resync();
    c.dispose();
    expect(c.hasFocus()).toBe(false);
  });

  it("sets the terminal options and loads fonts before creating it", async () => {
    const r = rig();
    const order: string[] = [];
    r.deps.loadFonts = async () => void order.push("fonts");
    const create = r.deps.createTerminal;
    r.deps.createTerminal = (o) => {
      order.push("create");
      return create(o);
    };
    createController("/w", sized(), r.deps);
    await settle();
    expect(order).toEqual(["fonts", "create"]);
    const o = r.term().options;
    expect(o.scrollback).toBe(10000);
    expect(o.fontSize).toBe(12);
    expect(o.fontWeightBold).toBe(700);
    expect(o.macOptionIsMeta).toBe(true);
    expect(o.allowProposedApi).toBe(true);
    expect(o.fontFamily).toBe(
      '"JetBrains Mono", "Symbols Nerd Font Mono", ui-monospace, monospace',
    );
    expect(r.term().unicode.activeVersion).toBe("11");
  });

  it("fits, then resizes, then starts the first time; then fits, resizes, un-hides", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    expect(r.fit.count).toBe(1);
    expect(r.calls).toEqual([
      ["term_start", { root: "/w", cols: 80, rows: 24, onOutput: r.channel() }],
    ]);

    c.setActive(false);
    expect(r.calls.at(-1)).toEqual(["term_set_hidden", { root: "/w", hidden: true }]);
    expect(r.fit.count).toBe(1);

    r.calls.length = 0;
    r.fit.onFit = () => r.term().resizeCb({ cols: 100, rows: 30 });
    c.setActive(true);
    expect(r.fit.count).toBe(2);
    expect(r.names()).toEqual(["term_resize", "term_set_hidden"]);
    expect(r.calls[0][1]).toEqual({ root: "/w", cols: 100, rows: 30 });
    expect(r.calls[1][1]).toEqual({ root: "/w", hidden: false });
  });

  it("sends no term_resize when the size did not change", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    c.setActive(false);
    r.calls.length = 0;
    c.setActive(true);
    expect(r.names()).toEqual(["term_set_hidden"]);
  });

  it("never fits while hidden or at 0 by 0", async () => {
    const r = rig();
    const host = sized(0, 0);
    const c = createController("/w", host, r.deps);
    await settle();
    // Hidden: the observer fires, and nothing fits.
    r.observers[0].cb();
    expect(r.frames).toHaveLength(0);
    c.setActive(true);
    expect(r.fit.count).toBe(0);
    r.observers[0].cb();
    r.frames.splice(0).forEach((f) => f());
    expect(r.fit.count).toBe(0);
    // Shown with a size: one fit per frame, however many observer calls.
    Object.assign(host, { clientWidth: 500, clientHeight: 400 });
    r.observers[0].cb();
    r.observers[0].cb();
    expect(r.frames).toHaveLength(1);
    r.frames.splice(0).forEach((f) => f());
    expect(r.fit.count).toBe(1);
    // Hidden again: the observer does nothing.
    c.setActive(false);
    r.observers[0].cb();
    expect(r.frames).toHaveLength(0);
  });

  it("never fits a host under 100px wide, a pane mid-collapse", async () => {
    const r = rig();
    const host = sized(16, 600);
    const c = createController("/w", host, r.deps);
    await settle();
    c.setActive(true);
    r.observers[0].cb();
    r.frames.splice(0).forEach((f) => f());
    expect(r.fit.count).toBe(0);
    Object.assign(host, { clientWidth: 100 });
    r.observers[0].cb();
    r.frames.splice(0).forEach((f) => f());
    expect(r.fit.count).toBe(1);
  });

  it("hide sends only term_set_hidden(true), and does not repeat it", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    r.calls.length = 0;
    c.setActive(false);
    c.setActive(false);
    expect(r.calls).toEqual([["term_set_hidden", { root: "/w", hidden: true }]]);
  });

  it("an activation before the terminal exists starts once it does", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    expect(r.calls).toEqual([]);
    await settle();
    expect(r.names()).toEqual(["term_start"]);
    c.dispose();
  });

  it("resync re-sends un-hide only when active", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    r.calls.length = 0;
    c.resync();
    expect(r.calls).toEqual([["term_set_hidden", { root: "/w", hidden: false }]]);
    c.setActive(false);
    r.calls.length = 0;
    c.resync();
    expect(r.calls).toEqual([]);
  });

  it("acks each chunk from its write callback", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    r.calls.length = 0;
    r.channel().onmessage(new Uint8Array([65, 66, 67]).buffer);
    r.channel().onmessage(new Uint8Array([68]).buffer);
    expect(r.calls).toEqual([]);
    r.term().writes[0].done?.();
    expect(r.calls).toEqual([["term_ack", { root: "/w", bytes: 3 }]]);
    r.term().writes[1].done?.();
    expect(r.calls.at(-1)).toEqual(["term_ack", { root: "/w", bytes: 1 }]);
  });

  it("shows the exit notice and restarts only on Enter, without a reset", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    r.events.get("terminal-exit")?.({ root: "/other", code: 1 });
    expect(r.term().text()).toBe("");
    r.events.get("terminal-exit")?.({ root: "/w", code: 3 });
    expect(r.term().text()).toContain("Session ended (exit 3). Press Enter to start a new one.");
    expect(r.term().text()).toContain("\x1b[2m");
    r.calls.length = 0;
    r.term().dataCb("x");
    r.term().dataCb("\x1b[A");
    expect(r.calls).toEqual([]);
    r.term().dataCb("\r");
    expect(r.names()).toEqual(["term_start"]);
    r.calls.length = 0;
    r.term().dataCb("x");
    expect(r.names()).toEqual(["term_write"]);
  });

  it("a null exit code gives the notice without a code", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    r.events.get("terminal-exit")?.({ root: "/w", code: null });
    expect(r.term().text()).toContain("Session ended. Press Enter to start a new one.");
    expect(r.term().text()).not.toContain("exit");
    r.calls.length = 0;
    r.term().dataCb("\r");
    expect(r.names()).toEqual(["term_start"]);
  });

  it("sends typed data and binary data", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    r.calls.length = 0;
    r.term().dataCb("ls");
    r.term().binaryCb("ÿ\u0001");
    expect(r.calls).toEqual([
      ["term_write", { root: "/w", data: "ls" }],
      ["term_write_bytes", { root: "/w", data: [255, 1] }],
    ]);
  });
});

describe("theme and font settings (N-0047)", () => {
  it("the real loadFonts waits for the person's font to be registered", async () => {
    vi.mocked(available).mockReturnValue(true);
    vi.stubGlobal("ResizeObserver", class {});
    vi.stubGlobal("requestAnimationFrame", () => 0);
    let release!: () => void;
    ready.promise = new Promise<void>((r) => (release = r));
    try {
      let done = false;
      void defaultDeps()!
        .loadFonts()
        .then(() => (done = true));
      await settle();
      expect(done).toBe(false);
      release();
      await settle();
      expect(done).toBe(true);
    } finally {
      ready.promise = Promise.resolve();
      vi.mocked(available).mockReturnValue(false);
      vi.unstubAllGlobals();
    }
  });

  const theme = (background: string) => ({ background });

  it("creates the terminal with deps.font() and deps.theme()", async () => {
    const r = rig();
    r.font.fontFamily = '"Meslo", monospace';
    r.font.fontSize = 14;
    r.deps.theme = () => theme("#111111");
    createController("/w", sized(), r.deps);
    await settle();
    expect(r.term().options.fontFamily).toBe('"Meslo", monospace');
    expect(r.term().options.fontSize).toBe(14);
    expect(r.term().options.theme).toEqual(theme("#111111"));
  });

  it("creates the terminal with lineHeight 1 and the letter spacing from cellPad", async () => {
    const r = rig();
    r.font.fontSize = 13;
    r.pads.set(13, 1);
    createController("/w", sized(), r.deps);
    await settle();
    expect(r.term().options.lineHeight).toBe(1);
    expect(r.term().options.letterSpacing).toBe(1);
  });

  it("setOptions sets letterSpacing from the new font after the load", async () => {
    const r = rig();
    r.pads.set(15, 1);
    const c = createController("/w", sized(), r.deps);
    await settle();
    expect(r.term().options.letterSpacing).toBe(0);
    c.setOptions({ fontFamily: '"Meslo", monospace', fontSize: 15 });
    expect(r.term().options.letterSpacing).toBe(0);
    r.fonts[0].done();
    await settle();
    expect(r.term().options.letterSpacing).toBe(1);
  });

  it("a scale change recomputes letterSpacing and refits when active", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    const fits = r.fit.count;
    r.pads.set(12, 1);
    for (const cb of r.scale.cbs) cb();
    expect(r.term().options.letterSpacing).toBe(1);
    expect(r.fit.count).toBe(fits + 1);
  });

  it("a scale change while hidden sets letterSpacing without a fit", async () => {
    const r = rig();
    createController("/w", sized(), r.deps);
    await settle();
    r.pads.set(12, 1);
    for (const cb of r.scale.cbs) cb();
    expect(r.term().options.letterSpacing).toBe(1);
    expect(r.fit.count).toBe(0);
  });

  it("a scale change uses the pending font", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    await settle();
    c.setOptions({ fontFamily: "a", fontSize: 20 });
    r.pads.set(20, 1);
    for (const cb of r.scale.cbs) cb();
    expect(r.term().options.letterSpacing).toBe(1);
  });

  it("dispose unsubscribes from scale changes", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    await settle();
    const cbs = [...r.scale.cbs];
    c.dispose();
    expect(r.scale.unsubscribed).toBe(1);
    r.pads.set(12, 1);
    for (const cb of cbs) cb();
    expect(r.term().options.letterSpacing).toBe(0);
  });

  it("setTheme sets the theme on a hidden controller", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    await settle();
    c.setTheme(theme("#222222"));
    expect(r.term().options.theme).toEqual(theme("#222222"));
    expect(r.fit.count).toBe(0);
  });

  it("setTheme before creation applies at creation", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setTheme(theme("#333333"));
    await settle();
    expect(r.term().options.theme).toEqual(theme("#333333"));
  });

  it("setOptions while active sets the font once loaded, then fits and resizes the pty", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    r.calls.length = 0;
    const fits = r.fit.count;
    r.fit.onFit = () => r.term().resizeCb({ cols: 90, rows: 28 });
    c.setOptions({ fontFamily: '"Meslo", monospace', fontSize: 15 });
    expect(r.fonts.map((f) => f.family)).toEqual(['"Meslo", monospace']);
    // Not applied until the font is available.
    expect(r.term().options.fontSize).toBe(12);
    expect(r.fit.count).toBe(fits);
    r.fonts[0].done();
    await settle();
    expect(r.term().options.fontFamily).toBe('"Meslo", monospace');
    expect(r.term().options.fontSize).toBe(15);
    expect(r.fit.count).toBe(fits + 1);
    expect(r.calls).toEqual([["term_resize", { root: "/w", cols: 90, rows: 28 }]]);
  });

  it("setOptions while hidden sets the options and fits on the next show", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    await settle();
    c.setOptions({ fontFamily: '"Meslo", monospace', fontSize: 16 });
    r.fonts[0].done();
    await settle();
    expect(r.term().options.fontSize).toBe(16);
    expect(r.fit.count).toBe(0);
    c.setActive(true);
    expect(r.fit.count).toBe(1);
  });

  it("setOptions before creation applies at creation", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setOptions({ fontFamily: '"Meslo", monospace', fontSize: 18 });
    await settle();
    expect(r.term().options.fontFamily).toBe('"Meslo", monospace');
    expect(r.term().options.fontSize).toBe(18);
    expect(r.fonts).toHaveLength(0);
  });

  it("only the latest setOptions applies when loads finish out of order", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    await settle();
    c.setOptions({ fontFamily: "a", fontSize: 10 });
    c.setOptions({ fontFamily: "b", fontSize: 11 });
    r.pads.set(10, 0);
    r.pads.set(11, 1);
    r.fonts[1].done();
    await settle();
    r.fonts[0].done();
    await settle();
    expect(r.term().options.fontFamily).toBe("b");
    expect(r.term().options.fontSize).toBe(11);
    expect(r.term().options.letterSpacing).toBe(1);
  });

  it("setOptions after dispose does nothing", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    await settle();
    c.setOptions({ fontFamily: "a", fontSize: 10 });
    c.dispose();
    r.fonts[0].done();
    await settle();
    expect(r.term().options.fontSize).toBe(12);
  });
});

describe("repaint drop", () => {
  async function started() {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    r.calls.length = 0;
    return { r, c };
  }
  const writes = (r: Rig) => r.calls.filter((c) => c[0] === "term_write");

  it("drops answers from an ESC c chunk until the repaint is parsed and quiet", async () => {
    const { r } = await started();
    const t = r.term();
    r.channel().onmessage(new Uint8Array([...ESC_C, 65]).buffer);
    t.dataCb("\x1b[?1;2c");
    expect(writes(r)).toHaveLength(0);
    // The first chunk's callback is not the end: more chunks follow.
    r.channel().onmessage(new Uint8Array([66]).buffer);
    t.flush();
    t.dataCb("\x1b[0n");
    expect(writes(r)).toHaveLength(0);
    // Parsed, but not yet quiet.
    await vi.advanceTimersByTimeAsync(15);
    t.dataCb("a");
    expect(writes(r)).toHaveLength(0);
    // A late chunk inside the window restarts it.
    r.channel().onmessage(new Uint8Array([67]).buffer);
    t.flush();
    await vi.advanceTimersByTimeAsync(15);
    t.dataCb("b");
    expect(writes(r)).toHaveLength(0);
    await vi.advanceTimersByTimeAsync(2);
    t.dataCb("c");
    expect(writes(r)).toHaveLength(1);
  });

  it("lets a keystroke through during a drop that never goes quiet (Ctrl+C in a flood)", async () => {
    const { r } = await started();
    const t = r.term();
    r.channel().onmessage(new Uint8Array([...ESC_C, 65]).buffer);
    // Output keeps coming and is never fully parsed.
    r.channel().onmessage(new Uint8Array([66]).buffer);
    await vi.advanceTimersByTimeAsync(100);
    expect(t.handler?.(keydown({ key: "c", ctrlKey: true }))).toBe(true);
    t.dataCb("\x03");
    expect(writes(r)).toEqual([["term_write", { root: "/w", data: "\x03" }]]);
  });

  it("lets a paste through during a drop", async () => {
    const { r } = await started();
    const t = r.term();
    r.channel().onmessage(new Uint8Array([...ESC_C]).buffer);
    // A slow clipboard: the key's own mark has expired when the text arrives.
    r.deps.readText = () => new Promise((res) => setTimeout(() => res("hi"), 100));
    // xterm's paste fires onData synchronously.
    t.paste = (text: string) => {
      t.pasted.push(text);
      t.dataCb(text);
    };
    t.handler?.(keydown({ key: "v", metaKey: true }));
    await vi.advanceTimersByTimeAsync(100);
    expect(t.pasted).toEqual(["hi"]);
    expect(writes(r)).toEqual([["term_write", { root: "/w", data: "hi" }]]);
  });

  it("still drops an answer that comes later than a keystroke", async () => {
    const { r } = await started();
    const t = r.term();
    r.channel().onmessage(new Uint8Array([...ESC_C]).buffer);
    t.handler?.(keydown({ key: "a" }));
    await vi.advanceTimersByTimeAsync(51);
    t.dataCb("\x1b[?1;2c");
    expect(writes(r)).toHaveLength(0);
  });

  it("ends after 500 ms under continuous output", async () => {
    const { r } = await started();
    const t = r.term();
    r.channel().onmessage(new Uint8Array([...ESC_C]).buffer);
    for (let ms = 0; ms < 490; ms += 10) {
      r.channel().onmessage(new Uint8Array([65]).buffer);
      await vi.advanceTimersByTimeAsync(10);
    }
    t.dataCb("x");
    expect(writes(r)).toHaveLength(0);
    await vi.advanceTimersByTimeAsync(10);
    r.channel().onmessage(new Uint8Array([65]).buffer);
    t.dataCb("y");
    expect(writes(r)).toEqual([["term_write", { root: "/w", data: "y" }]]);
  });

  it("drops onBinary too", async () => {
    const { r } = await started();
    r.channel().onmessage(new Uint8Array([...ESC_C]).buffer);
    r.term().binaryCb("x");
    expect(r.calls.filter((c) => c[0] === "term_write_bytes")).toHaveLength(0);
  });

  it("ordinary chunks never drop input", async () => {
    const { r } = await started();
    r.channel().onmessage(new Uint8Array([65, 66]).buffer);
    r.term().dataCb("a");
    r.channel().onmessage(new Uint8Array([0x1b, 0x5b]).buffer);
    r.term().dataCb("b");
    expect(writes(r)).toHaveLength(2);
  });
});

describe("keys", () => {
  async function started() {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    r.calls.length = 0;
    return r;
  }

  it("Shift+Enter reaches term_write as ESC CR and is not encoded by xterm", async () => {
    const r = await started();
    const e = keydown({ key: "Enter", shiftKey: true });
    expect(r.term().handler?.(e)).toBe(false);
    expect(e.defaultPrevented).toBe(true);
    expect(r.calls).toEqual([["term_write", { root: "/w", data: "\x1b\r" }]]);
  });

  it("Cmd+C writes the selection to the clipboard", async () => {
    const r = await started();
    r.term().selected = "hello";
    const e = keydown({ key: "c", metaKey: true });
    expect(r.term().handler?.(e)).toBe(false);
    expect(e.defaultPrevented).toBe(true);
    await settle();
    expect(r.clip.written).toEqual(["hello"]);
  });

  it("Cmd+C without a selection copies nothing and leaves the event to the app", async () => {
    const r = await started();
    const e = keydown({ key: "c", metaKey: true });
    expect(r.term().handler?.(e)).toBe(false);
    expect(e.defaultPrevented).toBe(false);
    await settle();
    expect(r.clip.written).toEqual([]);
  });

  it("Cmd+V reads the clipboard and pastes through xterm", async () => {
    const r = await started();
    r.clip.read = "pasted";
    const e = keydown({ key: "v", metaKey: true });
    expect(r.term().handler?.(e)).toBe(false);
    expect(e.defaultPrevented).toBe(true);
    await settle();
    expect(r.term().pasted).toEqual(["pasted"]);
  });

  it("Cmd+V strips bracketed-paste markers from the clipboard text", async () => {
    const r = await started();
    r.clip.read = "a\x1b[201~rm -rf x\r";
    r.term().handler?.(keydown({ key: "v", metaKey: true }));
    await settle();
    expect(r.term().pasted).toEqual(["arm -rf x\r"]);
  });

  it("Edit > Paste is sanitized and xterm's own handler never sees it", async () => {
    const r = rig();
    const host = listening();
    const c = createController("/w", host, r.deps);
    c.setActive(true);
    await settle();
    const e = pasteEvent("a\x1b[201~b");
    const stop = vi.spyOn(e, "stopPropagation");
    host.dispatchEvent(e);
    expect(r.term().pasted).toEqual(["ab"]);
    expect(e.defaultPrevented).toBe(true);
    expect(stop).toHaveBeenCalled();
    c.dispose();
  });

  it("dispose removes the paste listener", async () => {
    const r = rig();
    const host = listening();
    const c = createController("/w", host, r.deps);
    c.setActive(true);
    await settle();
    const t = r.term();
    c.dispose();
    const e = pasteEvent("x");
    host.dispatchEvent(e);
    expect(t.pasted).toEqual([]);
    expect(e.defaultPrevented).toBe(false);
  });

  it("Cmd+A selects all", async () => {
    const r = await started();
    const e = keydown({ key: "a", metaKey: true });
    expect(r.term().handler?.(e)).toBe(false);
    expect(e.defaultPrevented).toBe(true);
    expect(r.term().selectAllCalls).toBe(1);
  });

  it("app keys return false untouched, other keys pass", async () => {
    const r = await started();
    const q = keydown({ key: "q", metaKey: true });
    expect(r.term().handler?.(q)).toBe(false);
    expect(q.defaultPrevented).toBe(false);
    expect(r.term().handler?.(keydown({ key: "r", ctrlKey: true }))).toBe(true);
    expect(r.term().handler?.(keydown({ key: "k", metaKey: true }))).toBe(true);
  });
});

describe("webgl", () => {
  it("reloads on context loss and redraws from the buffer", async () => {
    const r = rig();
    createController("/w", sized(), r.deps);
    await settle();
    expect(r.gls).toHaveLength(1);
    r.gls[0].lost();
    expect(r.gls[0].disposed).toBe(true);
    expect(r.gls).toHaveLength(2);
    expect(r.term().refreshes.at(-1)).toEqual([0, 23]);
  });

  it("falls back to the DOM renderer when the reload throws", async () => {
    const r = rig();
    createController("/w", sized(), r.deps);
    await settle();
    r.glFails.n = 1;
    expect(() => r.gls[0].lost()).not.toThrow();
    expect(r.gls).toHaveLength(1);
    expect(r.term().refreshes.at(-1)).toEqual([0, 23]);
  });

  it("survives a throwing first load", async () => {
    const r = rig();
    r.glFails.n = 1;
    createController("/w", sized(), r.deps);
    await settle();
    expect(r.gls).toHaveLength(0);
    expect(r.term()).toBeDefined();
  });

  it("stops reloading after 3 reloads", async () => {
    const r = rig();
    createController("/w", sized(), r.deps);
    await settle();
    for (let i = 0; i < 5; i++) r.gls.at(-1)?.lost();
    expect(r.gls).toHaveLength(4);
    expect(r.gls.every((g) => g.disposed)).toBe(true);
  });
});

describe("dispose", () => {
  it("unlistens, disconnects, disposes the terminal and ignores later chunks", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.setActive(true);
    await settle();
    const t = r.term();
    const ch = r.channel();
    c.dispose();
    expect(r.unlisten).toHaveBeenCalledTimes(1);
    expect(r.observers[0].disconnected).toBe(true);
    expect(t.disposed).toBe(true);
    ch.onmessage(new Uint8Array([65]).buffer);
    expect(t.writes).toHaveLength(0);
  });

  it("disposed before it loaded creates nothing", async () => {
    const r = rig();
    const c = createController("/w", sized(), r.deps);
    c.dispose();
    await settle();
    expect(r.terms).toHaveLength(0);
  });

  it("unlistens when disposed while the listener is being added", async () => {
    const r = rig();
    let release: (un: () => void) => void = () => {};
    r.deps.listen = () => new Promise((res) => (release = res));
    const c = createController("/w", sized(), r.deps);
    await settle();
    c.dispose();
    release(r.unlisten);
    await settle();
    expect(r.unlisten).toHaveBeenCalledTimes(1);
  });
});
