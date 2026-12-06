import { beforeEach, describe, expect, it, vi } from "vitest";
import { type LoaderDeps, registerFont, unregisterFonts } from "./fontLoader";

class Face {
  loaded = false;
  constructor(
    public family: string,
    public bytes: ArrayBuffer,
    public weight: string,
    public style: string,
  ) {}
  async load() {
    this.loaded = true;
  }
}

interface Rig {
  deps: LoaderDeps;
  set: Set<Face>;
  calls: [string, Record<string, unknown>][];
  /** Families the page can see before any face is added. */
  visible: Set<string>;
}

function rig(opts: { faces?: Record<string, { index: number; weight: number; style: string }[]> } = {}): Rig {
  const set = new Set<Face>();
  const calls: Rig["calls"] = [];
  const visible = new Set<string>();
  const faces = opts.faces ?? {};
  const deps: LoaderDeps = {
    invoke: async (cmd, args) => {
      calls.push([cmd, args]);
      const family = args.family as string;
      if (cmd === "font_faces") return faces[family] ?? [];
      return new ArrayBuffer(8 + (args.index as number));
    },
    newFace: (family, bytes, weight, style) => new Face(family, bytes, weight, style),
    fonts: {
      add: (f: Face) => set.add(f),
      delete: (f: Face) => set.delete(f),
    } as unknown as LoaderDeps["fonts"],
    // A family is visible when the page already sees it, or a face for it was added.
    fontInstalled: (family) => visible.has(family) || [...set].some((f) => f.family === family),
  };
  return { deps, set, calls, visible };
}

const MESLO = [
  { index: 0, weight: 400, style: "normal" },
  { index: 1, weight: 400, style: "italic" },
  { index: 2, weight: 700, style: "normal" },
  { index: 3, weight: 700, style: "italic" },
];

beforeEach(() => unregisterFonts({ delete: () => {}, add: () => {} } as never));

describe("registerFont", () => {
  it("loads nothing for a font the page already sees", async () => {
    const r = rig();
    r.visible.add("Menlo");
    expect(await registerFont("Menlo", r.deps)).toBeNull();
    expect(r.calls).toEqual([]);
    expect(r.set.size).toBe(0);
  });

  it("registers each face with its weight and style", async () => {
    const r = rig({ faces: { Meslo: MESLO } });
    expect(await registerFont("Meslo", r.deps)).toBeNull();
    expect(r.calls.map((c) => c[0])).toEqual([
      "font_faces",
      "font_face",
      "font_face",
      "font_face",
      "font_face",
    ]);
    expect(r.calls[2][1]).toEqual({ family: "Meslo", index: 1 });
    const added = [...r.set];
    expect(added.map((f) => [f.weight, f.style])).toEqual([
      ["400", "normal"],
      ["400", "italic"],
      ["700", "normal"],
      ["700", "italic"],
    ]);
    expect(added.every((f) => f.loaded && f.family === "Meslo")).toBe(true);
    expect(added[1].bytes.byteLength).toBe(9);
  });

  it("removes the first family's faces when a second is registered", async () => {
    const r = rig({ faces: { A: MESLO.slice(0, 2), B: MESLO.slice(0, 1) } });
    await registerFont("A", r.deps);
    expect(r.set.size).toBe(2);
    await registerFont("B", r.deps);
    expect([...r.set].map((f) => f.family)).toEqual(["B"]);
  });

  it("removes the faces when the next family is one the page already sees", async () => {
    const r = rig({ faces: { A: MESLO.slice(0, 1) } });
    await registerFont("A", r.deps);
    r.visible.add("Menlo");
    await registerFont("Menlo", r.deps);
    expect(r.set.size).toBe(0);
  });

  it("registers the same family once", async () => {
    const r = rig({ faces: { A: MESLO } });
    await registerFont("A", r.deps);
    const n = r.calls.length;
    expect(await registerFont("A", r.deps)).toBeNull();
    expect(r.calls).toHaveLength(n);
    expect(r.set.size).toBe(4);
  });

  it("warns, naming the font, when the app crate has no faces", async () => {
    const r = rig();
    expect(await registerFont("Ghost", r.deps)).toBe(
      "Terminal font not found: Ghost. Using the bundled font.",
    );
    expect(r.set.size).toBe(0);
  });

  it("returns the app crate's own text when it refuses", async () => {
    const r = rig();
    r.deps.invoke = async () => {
      throw "Terminal font Big can't be loaded (a file is over 16 MiB). Using the bundled font.";
    };
    expect(await registerFont("Big", r.deps)).toContain("over 16 MiB");
  });

  it("removes what it added when a later step throws", async () => {
    const r = rig({ faces: { A: MESLO } });
    const base = r.deps.invoke;
    r.deps.invoke = async (cmd, args) => {
      if (cmd === "font_face" && args.index === 2) throw new Error("read failed");
      return base(cmd, args);
    };
    expect(await registerFont("A", r.deps)).toBe("Terminal font not found: A. Using the bundled font.");
    expect(r.set.size).toBe(0);
  });

  it("removes the faces and warns when the page still can't see the font", async () => {
    const r = rig({ faces: { A: MESLO.slice(0, 1) } });
    r.deps.fontInstalled = () => false;
    const warning = await registerFont("A", r.deps);
    expect(warning).toContain("A");
    expect(r.set.size).toBe(0);
  });
});

describe("registerFont overlapping calls", () => {
  it("runs them in order, so only the last family's faces stay", async () => {
    const r = rig({ faces: { A: MESLO, B: MESLO.slice(0, 2) } });
    const base = r.deps.invoke;
    let release!: () => void;
    const gate = new Promise<void>((res) => (release = res));
    r.deps.invoke = async (cmd, args) => {
      // A is slow: its first face waits on the gate.
      if (cmd === "font_face" && args.family === "A" && args.index === 0) await gate;
      return base(cmd, args);
    };
    const a = registerFont("A", r.deps);
    const b = registerFont("B", r.deps);
    release();
    await Promise.all([a, b]);
    expect([...r.set].map((f) => f.family)).toEqual(["B", "B"]);
    // The shortcut now knows B: a repeat loads nothing.
    const n = r.calls.length;
    await registerFont("B", r.deps);
    expect(r.calls).toHaveLength(n);
  });
});

describe("registerFont never touches a path", () => {
  it("sends only the family and an index", async () => {
    const r = rig({ faces: { A: MESLO.slice(0, 1) } });
    const spy = vi.spyOn(r.deps, "invoke");
    await registerFont("A", r.deps);
    for (const [, args] of spy.mock.calls) {
      expect(Object.keys(args).sort()).toSatisfy((k: string[]) => ["family", "family,index"].includes(k.join()));
    }
  });
});
