import { beforeEach, describe, expect, it, vi } from "vitest";

const h = vi.hoisted(() => ({
  byName: vi.fn(),
  on: vi.fn(),
  stream: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
  Call: { ByName: h.byName },
  Events: { On: h.on },
  Stream: h.stream,
}));

import {
  Channel,
  __resetTerminalForTests,
  available,
  invoke,
  listen,
  openFolder,
  openUrl,
  readText,
  writeText,
} from "./bridge";

const DESKTOP = "github.com/btdstudio/daiku/apps/daiku-desktop/backend/app.Desktop";

type Fake = {
  onmessage: ((ev: { data: unknown }) => void) | null;
  onclose: (() => void) | null;
  onerror: (() => void) | null;
  push: (sid: number, bytes: number[]) => void;
  hello: (id: number) => void;
  close: ReturnType<typeof vi.fn>;
};

let fake: Fake;

function u32(n: number): number[] {
  return [n & 255, (n >> 8) & 255, (n >> 16) & 255, (n >>> 24) & 255];
}

function buf(bytes: number[]): ArrayBuffer {
  return new Uint8Array(bytes).buffer;
}

function makeFake(): Fake {
  const f: Fake = {
    onmessage: null,
    onclose: null,
    onerror: null,
    push: (sid, bytes) => f.onmessage?.({ data: buf([...u32(sid), ...bytes]) }),
    hello: (id) => f.onmessage?.({ data: buf([...u32(0), ...u32(id)]) }),
    close: vi.fn(),
  };
  return f;
}

const flush = () => new Promise((r) => setTimeout(r, 0));

function collect(ch: Channel): number[][] {
  const got: number[][] = [];
  ch.onmessage = (b) => got.push([...new Uint8Array(b)]);
  return got;
}

beforeEach(() => {
  vi.restoreAllMocks();
  h.byName.mockReset();
  h.on.mockReset();
  h.stream.mockReset();
  __resetTerminalForTests();
  fake = makeFake();
  h.stream.mockImplementation(() => fake);
  h.byName.mockResolvedValue({ ok: true });
  delete (globalThis as { window?: unknown }).window;
});

describe("command table", () => {
  const cases: [string, Record<string, unknown>, string, unknown[]][] = [
    ["status", { root: "/r" }, "Status", ["/r"]],
    ["tickets_list", { root: "/r" }, "TicketsList", ["/r"]],
    ["view", { root: "/r" }, "View", ["/r"]],
    ["idea_list", { root: "/r" }, "IdeaList", ["/r"]],
    ["adr_list", { root: "/r" }, "AdrList", ["/r"]],
    ["artifacts", { root: "/r", change: "c" }, "Artifacts", ["/r", "c"]],
    ["read_artifact", { root: "/r", change: "c", path: "p" }, "ReadArtifact", ["/r", "c", "p"]],
    ["read_ticket", { root: "/r", path: "p" }, "ReadTicket", ["/r", "p"]],
    ["view_state_load", {}, "ViewStateLoad", []],
    ["view_state_save", { state: { a: 1 } }, "ViewStateSave", [{ a: 1 }]],
    ["probe_workspace", { root: "/r" }, "ProbeWorkspace", ["/r"]],
    ["settings_load", {}, "SettingsLoad", []],
    ["font_faces", { family: "f" }, "FontFaces", ["f"]],
    ["font_face", { family: "f", index: 2 }, "FontFace", ["f", 2]],
    ["sync_watchers", { roots: ["/a"] }, "SyncWatchers", [["/a"]]],
    ["sync_sessions", { open: ["/a"] }, "SyncSessions", [["/a"]]],
    ["term_write", { root: "/r", data: "ls" }, "TermWrite", ["/r", "ls"]],
    ["term_write_bytes", { root: "/r", data: [1, 2] }, "TermWriteBytes", ["/r", [1, 2]]],
    ["term_resize", { root: "/r", cols: 80, rows: 24 }, "TermResize", ["/r", 80, 24]],
    ["term_ack", { root: "/r", bytes: 9 }, "TermAck", ["/r", 9]],
    ["term_set_hidden", { root: "/r", hidden: true }, "TermSetHidden", ["/r", true]],
  ];

  it.each(cases)("%s calls %s with positional args", async (cmd, args, method, expected) => {
    if (cmd === "font_face") h.byName.mockResolvedValue("AQI=");
    await invoke(cmd, args);
    expect(h.byName).toHaveBeenCalledTimes(1);
    expect(h.byName).toHaveBeenCalledWith(`${DESKTOP}.${method}`, ...expected);
  });

  it("rejects an unknown command with no call", async () => {
    await expect(invoke("nope")).rejects.toBe("unknown command: nope");
    expect(h.byName).not.toHaveBeenCalled();
  });

  it("turns a RuntimeError rejection into its message string", async () => {
    h.byName.mockRejectedValue(new Error("boom"));
    await expect(invoke("status", { root: "/r" })).rejects.toBe("boom");
  });

  it("passes a plain envelope through", async () => {
    h.byName.mockResolvedValue({ schema: 1, data: 5 });
    await expect(invoke("status", { root: "/r" })).resolves.toEqual({ schema: 1, data: 5 });
  });

  it("font_face decodes base64 to an ArrayBuffer with the same bytes", async () => {
    h.byName.mockResolvedValue(btoa(String.fromCharCode(1, 2, 255)));
    const out = await invoke<ArrayBuffer>("font_face", { family: "f", index: 0 });
    expect(out).toBeInstanceOf(ArrayBuffer);
    expect([...new Uint8Array(out)]).toEqual([1, 2, 255]);
  });
});

describe("listen", () => {
  it("wraps data as payload and resolves to the unlisten fn", async () => {
    const off = vi.fn();
    h.on.mockReturnValue(off);
    const cb = vi.fn();
    const un = await listen("workspace-changed", cb);
    expect(un).toBe(off);
    expect(h.on.mock.calls[0]?.[0]).toBe("workspace-changed");
    h.on.mock.calls[0]?.[1]({ data: { root: "/r" } });
    expect(cb).toHaveBeenCalledWith({ payload: { root: "/r" } });
  });
});

describe("terminal router", () => {
  function start(root: string, ch: Channel, sid: number) {
    h.byName.mockResolvedValueOnce(sid);
    return invoke<number>("term_start", { root, cols: 80, rows: 24, onOutput: ch });
  }

  it("gets the stream id from Hello and passes it to TermStart", async () => {
    const ch = new Channel();
    const p = start("/r", ch, 7);
    fake.hello(42);
    await expect(p).resolves.toBe(7);
    expect(h.byName).toHaveBeenCalledWith(`${DESKTOP}.TermStart`, "/r", 80, 24, 42);
  });

  it("flushes frames that arrive before TermStart resolves, in order", async () => {
    const ch = new Channel();
    const got = collect(ch);
    let release!: (n: number) => void;
    h.byName.mockReturnValueOnce(new Promise<number>((r) => (release = r)));
    const p = invoke("term_start", { root: "/r", cols: 80, rows: 24, onOutput: ch });
    fake.hello(1);
    await flush();
    fake.push(5, [1]);
    fake.push(5, [2, 3]);
    release(5);
    await p;
    expect(got).toEqual([[1], [2, 3]]);
    fake.push(5, [4]);
    expect(got).toEqual([[1], [2, 3], [4]]);
  });

  it("does not deliver a frame for another sid to this channel", async () => {
    const ch = new Channel();
    const got = collect(ch);
    const p = start("/r", ch, 5);
    fake.hello(1);
    await p;
    fake.push(6, [9]);
    fake.push(5, [1]);
    expect(got).toEqual([[1]]);
  });

  it("a second term_start for a root routes only the new sid", async () => {
    const a = new Channel();
    const b = new Channel();
    const ga = collect(a);
    const gb = collect(b);
    const p1 = start("/r", a, 5);
    fake.hello(1);
    await p1;
    await start("/r", b, 6);
    fake.push(5, [1]);
    fake.push(6, [2]);
    expect(ga).toEqual([]);
    expect(gb).toEqual([[2]]);
  });

  it("two roots each get only their own frames", async () => {
    const a = new Channel();
    const b = new Channel();
    const ga = collect(a);
    const gb = collect(b);
    const p1 = start("/a", a, 5);
    fake.hello(1);
    await p1;
    await start("/b", b, 6);
    fake.push(5, [1]);
    fake.push(6, [2]);
    expect(ga).toEqual([[1]]);
    expect(gb).toEqual([[2]]);
  });

  it("reuses the stream across term_start calls", async () => {
    const p1 = start("/a", new Channel(), 5);
    fake.hello(1);
    await p1;
    await start("/b", new Channel(), 6);
    expect(h.stream).toHaveBeenCalledTimes(1);
    expect(h.stream).toHaveBeenCalledWith("terminal");
  });

  it("clears state on close and opens a new stream next time", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    const a = new Channel();
    const ga = collect(a);
    const p1 = start("/a", a, 5);
    fake.hello(1);
    await p1;
    const old = fake;
    old.onclose?.();
    old.push(5, [1]);
    expect(ga).toEqual([]);
    fake = makeFake();
    const p2 = start("/a", new Channel(), 8);
    fake.hello(2);
    await p2;
    expect(h.stream).toHaveBeenCalledTimes(2);
  });

  it("a frame on a closed socket reaches no channel, even a later one with the same sid", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    const p1 = start("/a", new Channel(), 5);
    fake.hello(1);
    await p1;
    const old = fake;
    old.onclose?.();
    fake = makeFake();
    const b = new Channel();
    const gb = collect(b);
    const p2 = start("/a", b, 5);
    fake.hello(2);
    await p2;
    old.push(5, [9]);
    expect(gb).toEqual([]);
    fake.push(5, [1]);
    expect(gb).toEqual([[1]]);
  });

  it("shutdown closes the socket, and a throwing close is caught", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    const p1 = start("/a", new Channel(), 5);
    fake.hello(1);
    await p1;
    fake.close.mockImplementation(() => {
      throw new Error("x");
    });
    fake.onerror?.();
    expect(fake.close).toHaveBeenCalledTimes(1);
  });

  it("rejects term_start when the stream closes while TermStart is pending", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    const a = new Channel();
    const ga = collect(a);
    let release!: (n: number) => void;
    h.byName.mockReturnValueOnce(new Promise<number>((r) => (release = r)));
    const p = invoke("term_start", { root: "/a", cols: 80, rows: 24, onOutput: a });
    const old = fake;
    old.hello(1);
    await flush();
    old.onclose?.();
    release(5);
    await expect(p).rejects.toBe("terminal stream closed");
    fake = makeFake();
    const p2 = start("/b", new Channel(), 6);
    fake.hello(2);
    await p2;
    fake.push(5, [1]);
    expect(ga).toEqual([]);
  });

  it("rejects term_start when the stream closes before Hello", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    const p = start("/a", new Channel(), 5);
    fake.onerror?.();
    await expect(p).rejects.toBeInstanceOf(Error);
  });

  it("drops and warns once when the pending cap is passed", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const ch = new Channel();
    const got = collect(ch);
    let release!: (n: number) => void;
    h.byName.mockReturnValueOnce(new Promise<number>((r) => (release = r)));
    const p = invoke("term_start", { root: "/r", cols: 80, rows: 24, onOutput: ch });
    fake.hello(1);
    await flush();
    const big = new Array(262_144).fill(0);
    for (let i = 0; i < 8; i++) fake.push(5, big);
    release(5);
    await p;
    expect(got.length).toBe(6);
    expect(warn).toHaveBeenCalledTimes(1);
  });
});

describe("available", () => {
  const g = globalThis as { window?: unknown };

  it("is false with no window", () => {
    expect(available()).toBe(false);
  });

  it("is false with a window and no webview", () => {
    g.window = {};
    expect(available()).toBe(false);
  });

  it("is true with webkit.messageHandlers.external", () => {
    g.window = { webkit: { messageHandlers: { external: {} } } };
    expect(available()).toBe(true);
  });

  it("is true with chrome.webview", () => {
    g.window = { chrome: { webview: {} } };
    expect(available()).toBe(true);
  });
});

describe("native helpers", () => {
  it("openFolder maps empty to null and passes a path through", async () => {
    h.byName.mockResolvedValueOnce("");
    await expect(openFolder()).resolves.toBeNull();
    h.byName.mockResolvedValueOnce("/x");
    await expect(openFolder()).resolves.toBe("/x");
    expect(h.byName).toHaveBeenCalledWith(`${DESKTOP}.OpenFolder`);
  });

  it("readText, writeText and openUrl call their methods", async () => {
    h.byName.mockResolvedValueOnce("clip");
    await expect(readText()).resolves.toBe("clip");
    expect(h.byName).toHaveBeenLastCalledWith(`${DESKTOP}.ClipboardRead`);
    await writeText("hi");
    expect(h.byName).toHaveBeenLastCalledWith(`${DESKTOP}.ClipboardWrite`, "hi");
    await openUrl("https://a.b");
    expect(h.byName).toHaveBeenLastCalledWith(`${DESKTOP}.OpenURL`, "https://a.b");
  });

  it("an OpenURL error rejects with its text", async () => {
    h.byName.mockRejectedValue(new Error("only https links"));
    await expect(openUrl("http://a")).rejects.toBe("only https links");
  });
});

describe("measure commands", () => {
  it("measure_root calls MeasureRoot with no args and maps nil to null", async () => {
    h.byName.mockResolvedValueOnce(undefined);
    await expect(invoke("measure_root")).resolves.toBeNull();
    expect(h.byName).toHaveBeenLastCalledWith(`${DESKTOP}.MeasureRoot`);
    h.byName.mockResolvedValueOnce(null);
    await expect(invoke("measure_root")).resolves.toBeNull();
    h.byName.mockResolvedValueOnce("/ws");
    await expect(invoke("measure_root")).resolves.toBe("/ws");
  });

  it("measure_shown, measure_ready and measure_failed call their methods", async () => {
    await invoke("measure_shown");
    expect(h.byName).toHaveBeenLastCalledWith(`${DESKTOP}.MeasureShown`);
    await invoke("measure_ready");
    expect(h.byName).toHaveBeenLastCalledWith(`${DESKTOP}.MeasureReady`);
    await invoke("measure_failed", { reason: "boom" });
    expect(h.byName).toHaveBeenLastCalledWith(`${DESKTOP}.MeasureFailed`, "boom");
  });

  it("measure_report is unknown without the flag", async () => {
    await expect(invoke("measure_report", { text: "x" })).rejects.toBe(
      "unknown command: measure_report",
    );
    expect(h.byName).not.toHaveBeenCalled();
  });

  it("measure_report calls MeasureReport with the flag set", async () => {
    vi.stubEnv("VITE_DAIKU_MEASURE", "1");
    vi.resetModules();
    try {
      const mod = await import("./bridge");
      await mod.invoke("measure_report", { text: "frames" });
      expect(h.byName).toHaveBeenLastCalledWith(`${DESKTOP}.MeasureReport`, "frames");
    } finally {
      vi.unstubAllEnvs();
      vi.resetModules();
    }
  });
});
