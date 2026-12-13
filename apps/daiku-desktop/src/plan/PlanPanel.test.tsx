import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@tauri-apps/api/core", () => ({ invoke: vi.fn() }));
vi.mock("@tauri-apps/plugin-opener", () => ({ openUrl: vi.fn() }));

import { invoke } from "@tauri-apps/api/core";
import { PLAN_PHASES, fail, ok, plan, withStrip } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import type { ArtifactList } from "@/generated/ArtifactList";
import { loadArtifacts } from "@/test/viewGolden";
import { PlanPanel } from "./PlanPanel";

const list = (over: Parameters<typeof plan>[1] = {}): ArtifactList =>
  withStrip({
    change: plan("4-plan", over),
    phases: PLAN_PHASES,
    artifacts: [
      { phase: "intake", path: "plan/00_intake/4.md" },
      { phase: "spec", path: "plan/specs/4-plan/a.md" },
      { phase: "spec", path: "plan/specs/4-plan/b.md" },
    ],
    other: [],
  });

const TEXTS: Record<string, string> = {
  "plan/00_intake/4.md": "---\nid: 4\n---\n\n# Intake body",
  "plan/specs/4-plan/a.md": "# First spec",
  "plan/specs/4-plan/b.md": "# Second spec",
};

function serve(l: ArtifactList) {
  vi.mocked(invoke).mockImplementation(async (cmd: string, args?: unknown) => {
    if (cmd === "artifacts") return ok(l);
    const path = (args as { path?: string } | undefined)?.path ?? "";
    return path in TEXTS ? ok(TEXTS[path]) : fail("NotAnArtifact", "nope");
  });
}

/** A success envelope carrying core's warnings. */
const warns = (data: unknown, warnings: string[]) => ({ schema: 1, data, warnings });

function show(name = "4-plan", root = "/w", initialPhase?: string) {
  const client = makeQueryClient();
  const ui = (n: string, r: string, p?: string) => (
    <QueryClientProvider client={client}>
      <PlanPanel root={r} name={n} initialPhase={p} focused={false} onFill={() => {}} />
    </QueryClientProvider>
  );
  const view = render(ui(name, root, initialPhase));
  return {
    ...view,
    client,
    to: (n: string, r = root) => view.rerender(ui(n, r)),
    phase: (p?: string) => view.rerender(ui(name, root, p)),
  };
}

const chip = (name: string) => screen.getByRole("button", { name: new RegExp(`^${name}`) });

describe("PlanPanel", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("shows all phases, research skipped with its reason, the current phase's first file", async () => {
    serve(
      list({
        phase: "spec",
        gates: { intake: "approved", research: "skipped", spec: "draft" },
        reasons: { research: "no vendors" },
      }),
    );
    show();
    await screen.findByText("First spec");
    const chips = screen.getByRole("group", { name: "Phases" }).querySelectorAll("button");
    expect([...chips].map((b) => b.children[1].textContent)).toEqual(PLAN_PHASES);
    expect(chip("research").textContent).toContain("skipped");
    expect(chip("research").getAttribute("title")).toBe("no vendors");
    expect(chip("spec").getAttribute("aria-current")).toBe("step");
    expect(chip("explore").textContent).toContain("not started");
    expect(invoke).toHaveBeenCalledWith("read_artifact", {
      root: "/w",
      change: "4-plan",
      path: "plan/specs/4-plan/a.md",
    });
    // The skipped phase shows its reason inline once chosen.
    fireEvent.click(chip("research"));
    expect(screen.getByText("Skipped: no vendors")).toBeTruthy();
    expect(await screen.findByText("No files in this phase")).toBeTruthy();
    expect(chip("research").getAttribute("aria-pressed")).toBe("true");
  });

  it("starts at the first phase when change.phase is empty, with front matter above the body", async () => {
    serve(list({ phase: "" }));
    const { container } = show();
    await screen.findByText("Intake body");
    expect(chip("intake").getAttribute("aria-current")).toBe("step");
    expect(container.querySelector("pre[data-front-matter]")?.textContent).toBe("id: 4");
  });

  it("lists a phase's files in order and shows another when chosen", async () => {
    serve(list({ phase: "spec" }));
    show();
    await screen.findByText("First spec");
    const files = screen.getByRole("list", { name: "Files" }).querySelectorAll("button");
    expect([...files].map((b) => b.textContent)).toEqual([
      "plan/specs/4-plan/a.md",
      "plan/specs/4-plan/b.md",
    ]);
    fireEvent.click(files[1]);
    expect(await screen.findByText("Second spec")).toBeTruthy();
    expect(screen.queryByText("First spec")).toBeNull();
  });

  it("resets the choice when the plan changes", async () => {
    serve(list({ phase: "spec" }));
    const { to } = show();
    await screen.findByText("First spec");
    fireEvent.click(chip("intake"));
    await screen.findByText("Intake body");
    to("5-other");
    await waitFor(() => expect(screen.getByText("First spec")).toBeTruthy());
    expect(chip("spec").getAttribute("aria-pressed")).toBe("true");
  });

  it("starts on initialPhase and shows its first file", async () => {
    serve(list({ phase: "spec" }));
    show("4-plan", "/w", "intake");
    await screen.findByText("Intake body");
    expect(chip("intake").getAttribute("aria-pressed")).toBe("true");
    expect(chip("spec").getAttribute("aria-current")).toBe("step");
  });

  it("falls back to the current phase for an unknown initialPhase", async () => {
    serve(list({ phase: "spec" }));
    show("4-plan", "/w", "nonesuch");
    await screen.findByText("First spec");
    expect(chip("spec").getAttribute("aria-pressed")).toBe("true");
  });

  it("resets the pick when initialPhase changes", async () => {
    serve(list({ phase: "spec" }));
    const { phase } = show("4-plan", "/w", "intake");
    await screen.findByText("Intake body");
    fireEvent.click(chip("spec"));
    await screen.findByText("First spec");
    phase("spec");
    await screen.findByText("First spec");
    phase("intake");
    await screen.findByText("Intake body");
    expect(chip("intake").getAttribute("aria-pressed")).toBe("true");
  });

  it("shows artifacts and read warnings in query order, beside the file", async () => {
    vi.mocked(invoke).mockImplementation(async (cmd: string, args?: unknown) => {
      if (cmd === "artifacts") return warns(list({ phase: "spec" }), ["artifacts warning"]);
      const path = (args as { path?: string } | undefined)?.path ?? "";
      return path in TEXTS ? warns(TEXTS[path], ["read warning"]) : fail("NotAnArtifact", "nope");
    });
    show();
    await screen.findByText("First spec");
    const feedback = screen.getByText("artifacts warning").closest("ul") as HTMLElement;
    expect(within(feedback).getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      "artifacts warning",
      "read warning",
    ]);
    expect(screen.getByText("First spec")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows No preview with the path and size for a too-large file, and no alert", async () => {
    vi.mocked(invoke).mockImplementation(async (cmd: string) =>
      cmd === "artifacts"
        ? ok(list({ phase: "intake" }))
        : { schema: 1, error: { kind: "TooLarge", message: "file too large to show (1.0 MiB)", bytes: 1048576 } },
    );
    show();
    expect(await screen.findByText("No preview")).toBeTruthy();
    expect(within(screen.getByText("No preview").parentElement as HTMLElement).getByText("plan/00_intake/4.md")).toBeTruthy();
    expect(screen.getByText("1.0 MiB")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows No preview with the path for a file that is not text", async () => {
    vi.mocked(invoke).mockImplementation(async (cmd: string) =>
      cmd === "artifacts" ? ok(list({ phase: "intake" })) : fail("NotText", "file is not UTF-8 text"),
    );
    show();
    expect(await screen.findByText("No preview")).toBeTruthy();
    expect(within(screen.getByText("No preview").parentElement as HTMLElement).getByText("plan/00_intake/4.md")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows a CannotRead failure on the alert line, not No preview", async () => {
    vi.mocked(invoke).mockImplementation(async (cmd: string) =>
      cmd === "artifacts" ? ok(list({ phase: "intake" })) : fail("CannotRead", "denied"),
    );
    show();
    expect((await screen.findByRole("alert")).textContent).toBe("CannotRead: denied");
    expect(screen.queryByText("No preview")).toBeNull();
  });

  it("shows a read failure inline", async () => {
    vi.mocked(invoke).mockImplementation(async (cmd: string) =>
      cmd === "artifacts" ? ok(list({ phase: "intake" })) : fail("Io", "disk went away"),
    );
    show();
    expect((await screen.findByRole("alert")).textContent).toBe("Io: disk went away");
  });

  it("pretty-prints a .json file, and shows one that doesn't parse as it is", async () => {
    const l = withStrip({
      ...list({ phase: "spec" }),
      strip: undefined,
      artifacts: [
        { phase: "spec", path: "plan/specs/4-plan/ok.json" },
        { phase: "spec", path: "plan/specs/4-plan/bad.json" },
        { phase: "spec", path: "plan/specs/4-plan/run.py" },
      ],
    });
    const T: Record<string, string> = {
      "plan/specs/4-plan/ok.json": '{"a":[1]}',
      "plan/specs/4-plan/bad.json": "{nope",
      "plan/specs/4-plan/run.py": "# not a heading\nprint('<b>x</b>')",
    };
    vi.mocked(invoke).mockImplementation(async (cmd: string, args?: unknown) =>
      cmd === "artifacts" ? ok(l) : ok(T[(args as { path?: string } | undefined)?.path ?? ""]),
    );
    const { container } = show();
    await waitFor(() =>
      expect(container.querySelector("pre")?.textContent).toBe('{\n  "a": [\n    1\n  ]\n}'),
    );
    expect(screen.queryByRole("alert")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "plan/specs/4-plan/bad.json" }));
    await waitFor(() => expect(container.querySelector("pre")?.textContent).toBe("{nope"));
    expect(screen.queryByRole("alert")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "plan/specs/4-plan/run.py" }));
    await waitFor(() =>
      expect(container.querySelector("pre")?.textContent).toBe("# not a heading\nprint('<b>x</b>')"),
    );
    expect(container.querySelector("h1")).toBeNull();
    expect(container.querySelector("b")).toBeNull();
  });

  it("shows an empty .txt file as an empty text view, with no alert", async () => {
    const l = withStrip({
      ...list({ phase: "spec" }),
      strip: undefined,
      artifacts: [{ phase: "spec", path: "plan/specs/4-plan/empty.txt" }],
    });
    vi.mocked(invoke).mockImplementation(async (cmd: string) =>
      cmd === "artifacts" ? ok(l) : ok(""),
    );
    const { container } = show();
    await waitFor(() => expect(container.querySelector("pre")?.textContent).toBe(""));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByText("No preview")).toBeNull();
  });

  it("shows No preview, not the old text, when a refetch fails with NotText", async () => {
    serve(list({ phase: "spec" }));
    const { client } = show();
    await screen.findByText("First spec");
    vi.mocked(invoke).mockImplementation(async (cmd: string) =>
      cmd === "artifacts" ? ok(list({ phase: "spec" })) : fail("NotText", "file is not UTF-8 text"),
    );
    await client.refetchQueries();
    expect(await screen.findByText("No preview")).toBeTruthy();
    expect(screen.queryByText("First spec")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps the last file with an error after a failed refetch", async () => {
    serve(list({ phase: "spec" }));
    const { client } = show();
    await screen.findByText("First spec");
    vi.mocked(invoke).mockImplementation(async (cmd: string) =>
      cmd === "artifacts" ? ok(list({ phase: "spec" })) : fail("Io", "disk went away"),
    );
    await client.refetchQueries();
    expect((await screen.findByRole("alert")).textContent).toContain("disk went away");
    expect(screen.getByText("First spec")).toBeTruthy();
  });
});

describe("PlanPanel phase strip colours", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("colours each phase's icon by its gate, and keeps the gate text", async () => {
    serve(
      list({
        phase: "spec",
        gates: {
          intake: "draft",
          research: "in-progress",
          explore: "await-approval",
          synthesis: "approved",
          spec: "complete",
          architecture: "skipped",
        },
      }),
    );
    show();
    await screen.findByText("First spec");
    const want: [string, string, string][] = [
      ["intake", "text-status-in-build", "draft"],
      ["research", "text-status-in-build", "in-progress"],
      ["explore", "text-status-ready", "await-approval"],
      ["synthesis", "text-status-done", "approved"],
      ["spec", "text-status-done", "complete"],
      ["architecture", "text-status-done", "skipped"],
      ["breakdown", "text-status-draft", "not started"],
      ["publish", "text-status-draft", "not started"],
    ];
    for (const [name, cls, text] of want) {
      const svg = chip(name).querySelector("svg");
      expect(svg?.getAttribute("class")).toContain(cls);
      expect(svg?.getAttribute("aria-hidden")).toBe("true");
      expect(chip(name).textContent).toContain(text);
    }
    expect(chip("architecture").querySelector("svg")?.getAttribute("class")).toContain(
      "circle-slash",
    );
  });
});

describe("PlanPanel other files", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  const OTHER = ["plan/specs/4-plan/notes.md", "plan/specs/4-plan/sub/z.md"];
  const OTEXTS: Record<string, string> = {
    ...TEXTS,
    "plan/specs/4-plan/notes.md": "# Notes body",
    "plan/specs/4-plan/sub/z.md": "# Z body",
    "plan/specs/4-plan/<b>x</b>.md": "# Markup body",
  };
  const withOther = (other: string[], over: Parameters<typeof plan>[1] = { phase: "spec" }) => ({
    ...list(over),
    other,
  });
  function serveOther(l: () => ArtifactList, warnings: string[] = []) {
    vi.mocked(invoke).mockImplementation(async (cmd: string, args?: unknown) => {
      if (cmd === "artifacts") return warns(l(), warnings);
      const path = (args as { path?: string } | undefined)?.path ?? "";
      return path in OTEXTS ? ok(OTEXTS[path]) : fail("NotAnArtifact", "nope");
    });
  }
  const otherChip = () => screen.getByRole("button", { name: "Other" });
  const pressed = () =>
    screen
      .getAllByRole("button")
      .filter((b) => b.getAttribute("aria-pressed") === "true")
      .map((b) => b.querySelector("span")?.textContent);
  const fileNames = () =>
    [...screen.getByRole("list", { name: "Files" }).querySelectorAll("button")].map((b) => b.textContent);

  it("adds an Other chip after the last phase, with no status, icon or current mark", async () => {
    serveOther(() => withOther(OTHER));
    show();
    await screen.findByText("First spec");
    const chips = [...screen.getByRole("group", { name: "Phases" }).querySelectorAll("button")];
    expect(chips).toHaveLength(PLAN_PHASES.length + 1);
    const last = chips[chips.length - 1];
    expect(last).toBe(otherChip());
    expect(last.textContent).toBe("Other");
    expect(last.querySelector("svg")).toBeNull();
    expect(last.getAttribute("aria-current")).toBeNull();
    expect(last.getAttribute("aria-pressed")).toBe("false");
  });

  it("shows no Other chip when there are no other files", async () => {
    serveOther(() => withOther([]));
    show();
    await screen.findByText("First spec");
    expect(screen.queryByRole("button", { name: "Other" })).toBeNull();
  });

  it("lists other files as given and reads the first when Other is chosen", async () => {
    serveOther(() => withOther(OTHER, { phase: "spec", gates: { research: "skipped" }, reasons: { research: "r" } }));
    show();
    await screen.findByText("First spec");
    fireEvent.click(chip("research"));
    expect(screen.getByText("Skipped: r")).toBeTruthy();
    fireEvent.click(otherChip());
    expect(await screen.findByText("Notes body")).toBeTruthy();
    expect(pressed()).toEqual(["Other"]);
    expect(screen.queryByText(/^Skipped:/)).toBeNull();
    expect(fileNames()).toEqual(OTHER);
    expect(invoke).toHaveBeenCalledWith("read_artifact", {
      root: "/w",
      change: "4-plan",
      path: OTHER[0],
    });
  });

  it("shows another other file when clicked, and marks it", async () => {
    serveOther(() => withOther(OTHER));
    show();
    await screen.findByText("First spec");
    fireEvent.click(otherChip());
    await screen.findByText("Notes body");
    fireEvent.click(screen.getByRole("button", { name: OTHER[1] }));
    expect(await screen.findByText("Z body")).toBeTruthy();
    expect(screen.getByRole("button", { name: OTHER[1] }).getAttribute("aria-current")).toBe("true");
    expect(screen.getByRole("button", { name: OTHER[0] }).getAttribute("aria-current")).toBeNull();
  });

  it("keeps a phase named other apart from Other", async () => {
    const l = withStrip({ ...withOther(OTHER), strip: undefined, phases: [...PLAN_PHASES, "other"] });
    serveOther(() => l);
    show();
    await screen.findByText("First spec");
    expect(screen.getAllByRole("button", { name: /^other/i })).toHaveLength(2);
    fireEvent.click(screen.getByRole("button", { name: "Other" }));
    await screen.findByText("Notes body");
    expect(pressed()).toEqual(["Other"]);
    fireEvent.click(screen.getByRole("button", { name: /^other not started/ }));
    expect(await screen.findByText("No files in this phase")).toBeTruthy();
    expect(pressed()).toEqual(["other"]);
  });

  it("does not choose Other by default when the current phase has no files", async () => {
    serveOther(() => withOther(OTHER, { phase: "research" }));
    show();
    expect(await screen.findByText("No files in this phase")).toBeTruthy();
    expect(otherChip().getAttribute("aria-pressed")).toBe("false");
    expect(screen.queryByRole("list", { name: "Files" })).toBeNull();
  });

  it("falls back to the current phase when Other empties", async () => {
    let l = withOther(OTHER);
    serveOther(() => l);
    const { client } = show();
    await screen.findByText("First spec");
    fireEvent.click(otherChip());
    await screen.findByText("Notes body");
    l = withOther([]);
    await client.refetchQueries();
    await screen.findByText("First spec");
    expect(screen.queryByRole("button", { name: "Other" })).toBeNull();
    expect(pressed()).toEqual(["spec"]);
  });

  it("does not reopen Other when other files come back after it emptied", async () => {
    let l = withOther(OTHER);
    serveOther(() => l);
    const { client } = show();
    await screen.findByText("First spec");
    fireEvent.click(otherChip());
    await screen.findByText("Notes body");
    l = withOther([]);
    await client.refetchQueries();
    await screen.findByText("First spec");
    l = withOther(OTHER);
    await client.refetchQueries();
    await screen.findByRole("button", { name: "Other" });
    expect(pressed()).toEqual(["spec"]);
    expect(screen.getByText("First spec")).toBeTruthy();
  });

  it("bounds a long Other list, and leaves a short phase list unbounded", async () => {
    const many = Array.from({ length: 1000 }, (_, i) => `plan/specs/4-plan/f${String(i).padStart(4, "0")}.md`);
    serveOther(() => withOther(many));
    show();
    await screen.findByText("First spec");
    expect(screen.getByRole("list", { name: "Files" }).className).not.toContain("max-h-48");
    fireEvent.click(otherChip());
    await screen.findByRole("button", { name: many[999] });
    const ul = screen.getByRole("list", { name: "Files" });
    expect(ul.className).toContain("max-h-48");
    expect(ul.className).toContain("overflow-y-auto");
    expect(ul.querySelectorAll("button")).toHaveLength(1000);
  });

  it("shows the too-many-files warning with Other chosen or not, and with no other files", async () => {
    const warning = "4-plan: too many files to list; showing the first 1000 other files";
    serveOther(() => withOther(OTHER), [warning]);
    show();
    await screen.findByText("First spec");
    expect(screen.getByText(warning)).toBeTruthy();
    fireEvent.click(otherChip());
    await screen.findByText("Notes body");
    expect(screen.getByText(warning)).toBeTruthy();
    cleanup();
    serveOther(() => withOther([]), [warning]);
    show();
    await screen.findByText("First spec");
    expect(screen.getByText(warning)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Other" })).toBeNull();
  });

  it("shows markup in an other file name as literal text", async () => {
    const odd = "plan/specs/4-plan/<b>x</b>.md";
    serveOther(() => withOther([odd]));
    const { container } = show();
    await screen.findByText("First spec");
    fireEvent.click(otherChip());
    await screen.findByText("Markup body");
    expect(screen.getByRole("button", { name: odd })).toBeTruthy();
    expect(container.querySelector("b")).toBeNull();
  });
});

describe("PlanPanel strip from core (AC3)", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  /** The json-artifacts-plan golden: 1-auth-flow with three skipped phases. */
  function serveGolden() {
    const g = loadArtifacts("json-artifacts-plan");
    vi.mocked(invoke).mockImplementation(async (cmd: string, args?: unknown) =>
      cmd === "artifacts" ? ok(g.data) : ok(`# Text of ${(args as { path?: string } | undefined)?.path}`),
    );
    return g.data;
  }

  it("draws each phase with its gate, icon, colour, skip and current mark from strip", async () => {
    const data = serveGolden();
    render(
      <QueryClientProvider client={makeQueryClient()}>
        <PlanPanel root="/w" name="1-auth-flow" focused={false} onFill={() => {}} />
      </QueryClientProvider>,
    );
    await screen.findByRole("group", { name: "Phases" });
    const chips = [...screen.getByRole("group", { name: "Phases" }).querySelectorAll("button")].slice(
      0,
      data.strip.length,
    );
    expect(chips).toHaveLength(data.strip.length);
    data.strip.forEach((step, i) => {
      const c = chips[i] as HTMLElement;
      expect(c.textContent).toBe(`${step.phase}${step.current ? `${step.gate} · current` : step.gate}`);
      expect(c.getAttribute("aria-current")).toBe(step.current ? "step" : null);
      expect(c.getAttribute("title")).toBe(step.skipped && step.reason !== "" ? step.reason : null);
      expect(c.className.includes("line-through")).toBe(step.skipped);
      const svg = c.querySelector("svg")?.getAttribute("class") ?? "";
      expect(svg).toContain(`text-status-${{ inBuild: "in-build", ready: "ready", draft: "draft", done: "done" }[step.kind]}`);
      if (step.icon === "slashed") expect(svg).toContain("circle-slash");
    });
    expect(data.strip.some((s) => s.skipped && s.reason !== "")).toBe(true);
  });

  it("names a skipped phase's reason when it is chosen, and lists its files", async () => {
    serveGolden();
    render(
      <QueryClientProvider client={makeQueryClient()}>
        <PlanPanel root="/w" name="1-auth-flow" focused={false} onFill={() => {}} />
      </QueryClientProvider>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /^research/ }));
    expect(await screen.findByText("Skipped: known domain")).toBeTruthy();
    expect(await screen.findByText("plan/01_research/1-auth-flow/oauth.md")).toBeTruthy();
  });
});
