import { Call, Events, Stream } from "@wailsio/runtime";

/** The bound Go service, as Wails names it: `<package path>.<Type>`. */
const DESKTOP = "github.com/btdstudio/daiku/apps/daiku-desktop/backend/app.Desktop";

/** Replay cap (1_500_000) plus one chunk (262_144), from backend/terminal/frame.go. */
const PENDING_CAP = 1_762_144;

type Args = Record<string, unknown>;

type Entry = {
  method: string;
  args: (a: Args) => unknown[];
  result?: (r: unknown) => unknown;
};

const m = (
  method: string,
  args: (a: Args) => unknown[] = () => [],
  result?: (r: unknown) => unknown,
): Entry => ({ method, args, result });

const byRoot = (method: string): Entry => m(method, (a) => [a.root]);

/** Decodes a base64 string (a Go `[]byte` result) into an ArrayBuffer. */
function base64ToBuffer(b64: unknown): ArrayBuffer {
  const bin = atob(String(b64));
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return bytes.buffer;
}

/** Page command name to Go method, with the positional argument order. */
const TABLE: Record<string, Entry> = {
  status: byRoot("Status"),
  tickets_list: byRoot("TicketsList"),
  view: byRoot("View"),
  idea_list: byRoot("IdeaList"),
  adr_list: byRoot("AdrList"),
  artifacts: m("Artifacts", (a) => [a.root, a.change]),
  read_artifact: m("ReadArtifact", (a) => [a.root, a.change, a.path]),
  read_ticket: m("ReadTicket", (a) => [a.root, a.path]),
  view_state_load: m("ViewStateLoad"),
  view_state_save: m("ViewStateSave", (a) => [a.state]),
  probe_workspace: byRoot("ProbeWorkspace"),
  settings_load: m("SettingsLoad"),
  font_faces: m("FontFaces", (a) => [a.family]),
  font_face: m("FontFace", (a) => [a.family, a.index], base64ToBuffer),
  sync_watchers: m("SyncWatchers", (a) => [a.roots]),
  sync_sessions: m("SyncSessions", (a) => [a.open]),
  term_write: m("TermWrite", (a) => [a.root, a.data]),
  term_write_bytes: m("TermWriteBytes", (a) => [a.root, a.data]),
  term_resize: m("TermResize", (a) => [a.root, a.cols, a.rows]),
  term_ack: m("TermAck", (a) => [a.root, a.bytes]),
  term_set_hidden: m("TermSetHidden", (a) => [a.root, a.hidden]),
  // Go returns nil for a default build, which arrives as null (the page's contract).
  measure_root: m("MeasureRoot", () => [], (r) => r ?? null),
  measure_shown: m("MeasureShown"),
  measure_ready: m("MeasureReady"),
  measure_failed: m("MeasureFailed", (a) => [a.reason]),
  // A default bundle must not hold this name (scripts/check-no-probe.sh).
  ...(import.meta.env.VITE_DAIKU_MEASURE === "1"
    ? { measure_report: m("MeasureReport", (a) => [a.text]) }
    : {}),
};

/** Calls a Go method by name and rejects with the error text, as a string. */
async function callGo<T>(method: string, ...args: unknown[]): Promise<T> {
  try {
    return (await Call.ByName(`${DESKTOP}.${method}`, ...args)) as T;
  } catch (err) {
    throw err instanceof Error ? err.message : String(err);
  }
}

/** A terminal output sink. The controller sets `onmessage`. */
export class Channel<T = ArrayBuffer> {
  /** Receives each output chunk for the session routed to this channel. */
  onmessage: (msg: T) => void = () => {};
}

type Sock = {
  onmessage: ((ev: { data: unknown }) => void) | null;
  onclose: (() => void) | null;
  onerror: (() => void) | null;
  close(): void;
};

let stream: Sock | null = null;
let streamId: Promise<number> | null = null;
const routes = new Map<number, Channel>();
const rootSid = new Map<string, number>();
const pending = new Map<number, { chunks: ArrayBuffer[]; bytes: number; warned: boolean }>();

/** Clears all router state. Test-only: lets each test start clean. */
export function __resetTerminalForTests(): void {
  stream = null;
  streamId = null;
  routes.clear();
  rootSid.clear();
  pending.clear();
}

/** Opens the shared terminal stream on first use and resolves its stream id. */
function openStream(): Promise<number> {
  if (streamId) return streamId;
  const s = Stream("terminal") as unknown as Sock;
  stream = s;
  let helloed = false;
  let resolveId!: (id: number) => void;
  let rejectId!: (e: Error) => void;
  const idPromise = new Promise<number>((res, rej) => {
    resolveId = res;
    rejectId = rej;
  });
  idPromise.catch(() => {});
  streamId = idPromise;

  const shutdown = (why: string) => {
    if (stream !== s) return;
    console.warn(`terminal stream ${why}`);
    routes.clear();
    rootSid.clear();
    pending.clear();
    stream = null;
    streamId = null;
    if (!helloed) rejectId(new Error(`terminal stream ${why} before hello`));
    try {
      s.close();
    } catch {
      // already closed
    }
  };

  s.onmessage = (ev) => {
    if (stream !== s) return;
    const buf = ev.data as ArrayBuffer;
    if (!helloed) {
      const v = new DataView(buf);
      if (buf.byteLength !== 8 || v.getUint32(0, true) !== 0) {
        shutdown("sent a bad hello");
        return;
      }
      helloed = true;
      resolveId(v.getUint32(4, true));
      return;
    }
    if (buf.byteLength < 4) return;
    const sid = new DataView(buf).getUint32(0, true);
    const chunk = buf.slice(4);
    const ch = routes.get(sid);
    if (ch) {
      ch.onmessage(chunk);
      return;
    }
    let p = pending.get(sid);
    if (!p) {
      p = { chunks: [], bytes: 0, warned: false };
      pending.set(sid, p);
    }
    if (p.bytes + chunk.byteLength > PENDING_CAP) {
      if (!p.warned) {
        p.warned = true;
        console.warn(`terminal output for session ${sid} dropped: pending cap reached`);
      }
      return;
    }
    p.chunks.push(chunk);
    p.bytes += chunk.byteLength;
  };
  s.onclose = () => shutdown("closed");
  s.onerror = () => shutdown("failed");
  return idPromise;
}

/** Starts a terminal session and routes its output frames to `onOutput`. */
async function termStart(args: Args): Promise<number> {
  const root = args.root as string;
  const onOutput = args.onOutput as Channel;
  const idp = openStream();
  const id = await idp;
  const sid = await callGo<number>("TermStart", root, args.cols, args.rows, id);
  if (streamId !== idp) throw "terminal stream closed";
  const old = rootSid.get(root);
  if (old !== undefined) routes.delete(old);
  routes.set(sid, onOutput);
  rootSid.set(root, sid);
  const p = pending.get(sid);
  if (p) {
    pending.delete(sid);
    for (const chunk of p.chunks) onOutput.onmessage(chunk);
  }
  return sid;
}

/**
 * Runs a page command on the Go backend. Rejects with the error text (a string),
 * or with `unknown command: <cmd>` and no call for a name not in the table.
 */
export async function invoke<T = unknown>(cmd: string, args: Args = {}): Promise<T> {
  if (cmd === "term_start") return (await termStart(args)) as T;
  const entry = TABLE[cmd];
  if (!entry) throw `unknown command: ${cmd}`;
  const r = await callGo<unknown>(entry.method, ...entry.args(args));
  return (entry.result ? entry.result(r) : r) as T;
}

/** Subscribes to a Go event. The callback gets `{ payload }`; resolves to the unlisten function. */
export async function listen<T = unknown>(
  event: string,
  cb: (e: { payload: T }) => void,
): Promise<() => void> {
  return Events.On(event, (ev) => cb({ payload: ev.data as T }));
}

type WebviewWindow = {
  webkit?: { messageHandlers?: { external?: unknown } };
  chrome?: { webview?: unknown };
};

/** True inside the Wails webview (macOS or Windows), false in a plain browser or jsdom. */
export function available(): boolean {
  if (typeof window === "undefined") return false;
  const w = window as unknown as WebviewWindow;
  return Boolean(w.webkit?.messageHandlers?.external || w.chrome?.webview);
}

/** Opens the native folder picker. Resolves to the path, or null when cancelled. */
export async function openFolder(): Promise<string | null> {
  const p = await callGo<string>("OpenFolder");
  return p === "" ? null : p;
}

/** Reads the system clipboard as text. */
export function readText(): Promise<string> {
  return callGo<string>("ClipboardRead");
}

/** Writes text to the system clipboard. */
export async function writeText(text: string): Promise<void> {
  await callGo<void>("ClipboardWrite", text);
}

/** Opens a link in the system browser. Go refuses non-https links. */
export async function openUrl(url: string): Promise<void> {
  await callGo<void>("OpenURL", url);
}
