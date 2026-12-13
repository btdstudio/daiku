import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@tauri-apps/api/core", () => ({ invoke: vi.fn() }));
vi.mock("@tauri-apps/plugin-opener", () => ({ openUrl: vi.fn() }));

import { invoke } from "@tauri-apps/api/core";
import { building, buildList, fail, makeView, ok, row as viewRow, ticket } from "@/board/fixtures";
import { invalidateChanged } from "@/data/live";
import { makeQueryClient } from "@/data/queryClient";
import type { ArtifactList } from "@/generated/ArtifactList";
import type { TicketView } from "@/generated/TicketView";
import type { Row } from "@/generated/View";
import { Viewer } from "./Viewer";

const BODY = [
  "# Heading",
  "",
  "| a | b |",
  "|---|---|",
  "| 1 | 2 |",
  "",
  "```",
  "let x = 1;",
  "```",
  "",
  "<script>window.__ran = true</script>",
  "",
  "bell \\x07 here",
].join("\n");

/** A success envelope carrying core's warnings. */
const warns = (data: unknown, warnings: string[]) => ({ schema: 1, data, warnings });

/** Where core puts a ticket: its column, and the row's own fields. */
interface Where {
  column: Row["column"];
  row?: Partial<Row>;
}
/** S-1 has an open build and holds the lock. */
const OPEN: Where = { column: "inBuild", row: { ...building(), holdsLock: true } };

/** The `view` data for a workspace: each ticket in `where`, else by its file's status
 *  (draft in Draft, ready or published in Ready, any other in no column). */
function viewFor(list: TicketView[], where: Record<string, Where>) {
  const at: Record<string, Where> = { "S-1": OPEN, ...where };
  const columns: Record<Row["column"], Row[]> = { draft: [], ready: [], inBuild: [], done: [], closed: [] };
  for (const t of list) {
    const w =
      at[t.id] ??
      (t.status === "draft"
        ? { column: "draft" as const }
        : t.status === "ready" || t.status === "published"
          ? { column: "ready" as const }
          : null);
    if (w) columns[w.column].push(viewRow(t, w.column, w.row));
  }
  return makeView({ columns });
}

/** Serve view, tickets and read_ticket; by default the read echoes the list's body,
 *  so the fallback and the read agree. */
function serve(
  list: TicketView[],
  over: {
    where?: Record<string, Where>;
    viewWarnings?: string[];
    tickets?: unknown;
    readText?: (rel: string) => unknown;
    artifacts?: (change: string) => unknown;
    readArtifact?: (path: string) => unknown;
  } = {},
) {
  const data = viewFor(list, over.where ?? {});
  const readText =
    over.readText ?? ((rel: string) => ok(list.find((t) => t.path === rel)?.body ?? ""));
  vi.mocked(invoke).mockImplementation(async (cmd: string, args?: unknown) => {
    if (cmd === "view") return warns(data, over.viewWarnings ?? []);
    if (cmd === "read_ticket") return readText((args as { path: string }).path);
    if (cmd === "artifacts") {
      const change = (args as { change: string }).change;
      return over.artifacts ? over.artifacts(change) : ok(buildList(change));
    }
    if (cmd === "read_artifact") {
      return over.readArtifact?.((args as { path: string }).path) ?? fail("NotAnArtifact", "nope");
    }
    return over.tickets ?? ok({ tickets: list, unreadable: [] });
  });
}

function show(key: string, onClose = vi.fn()) {
  const client = makeQueryClient();
  const view = render(
    <QueryClientProvider client={client}>
      <Viewer
        root="/w"
        selected={{ kind: "ticket", key }}
        focused={false}
        onFill={() => {}}
        onClose={onClose}
      />
    </QueryClientProvider>,
  );
  return { ...view, client };
}

describe("TicketPanel", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("shows fields, badges, the build and its lock, and reads the ticket's file", async () => {
    const t = ticket("S-1", {
      body: "Hello",
      dependsOn: ["S-0"],
      requirements: ["R1", "R2"],
      labels: ["app"],
      external: { jira: "ABC-1" },
      drifted: true,
      frozen: true,
      status: "published",
    });
    serve([t]);
    const { container } = show(t.path);
    await screen.findByText("Hello");
    const text = container.textContent ?? "";
    expect(text).toContain("S-0");
    expect(text).toContain("R1, R2");
    expect(text).toContain("jira=ABC-1");
    expect(text).toContain("4-plan");
    expect(screen.getByText("drifted")).toBeTruthy();
    expect(screen.getByText("frozen")).toBeTruthy();
    expect(screen.getByText(/Build: implement · in-progress/).textContent).toContain(
      "holds the lock on daiku",
    );
    expect(screen.getByText("S-1 · Title S-1")).toBeTruthy();
    expect(invoke).toHaveBeenCalledWith("read_ticket", { root: "/w", path: t.path });
  });

  it("renders the read body through Markdown: table and code, no script, escapes visible", async () => {
    const t = ticket("S-2", { body: "stale list body" });
    serve([t], { readText: () => ok(BODY) });
    const { container } = show(t.path);
    await screen.findByText("Heading");
    expect(container.querySelector("table")).not.toBeNull();
    expect(container.querySelector("pre code")?.textContent).toContain("let x = 1;");
    expect(container.querySelector("script")).toBeNull();
    expect((window as unknown as { __ran?: boolean }).__ran).toBeUndefined();
    expect(container.textContent).toContain("\\x07");
    expect(container.textContent).not.toContain("\u0007");
    expect(container.textContent).not.toContain("stale list body");
  });

  it("strips the read text's front matter, which the fields already show", async () => {
    const t = ticket("S-4", { body: "stale list body" });
    serve([t], { readText: () => ok("---\nfront-matter-marker: yes\n---\n\n# Fresh body") });
    const { container } = show(t.path);
    await screen.findByText("Fresh body");
    expect(container.textContent).not.toContain("stale list body");
    expect(container.textContent).not.toContain("front-matter-marker");
  });

  it("shows the current body after a ticket edit refetches the read", async () => {
    const t = ticket("S-5", { body: "ignored list body" });
    let current = "First body";
    serve([t], { readText: () => ok(current) });
    const { client } = show(t.path);
    await screen.findByText("First body");

    current = "Second body";
    await client.refetchQueries();
    expect(await screen.findByText("Second body")).toBeTruthy();
    expect(screen.queryByText("First body")).toBeNull();
  });

  it("shows view, tickets and read warnings in query order, beside the body", async () => {
    const t = ticket("S-6");
    serve([t], {
      viewWarnings: ["view warning"],
      tickets: warns({ tickets: [t], unreadable: [] }, ["tickets warning"]),
      readText: () => warns("# Body", ["read warning"]),
    });
    show(t.path);
    await screen.findByText("Body");
    const list = screen.getByText("view warning").closest("ul") as HTMLElement;
    expect(within(list).getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      "view warning",
      "tickets warning",
      "read warning",
    ]);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows a read failure as Kind: message, keeping the list body", async () => {
    const t = ticket("S-7", { body: "Fallback body" });
    serve([t], { readText: () => fail("Syntax", "unexpected end of file") });
    show(t.path);
    expect((await screen.findByRole("alert")).textContent).toBe("Syntax: unexpected end of file");
    expect(screen.getByText("Fallback body")).toBeTruthy();
  });

  it("shows a NotText ticket on the alert line, keeping the fields", async () => {
    const t = ticket("S-7", { title: "Seven", body: "Fallback body" });
    serve([t], { readText: () => fail("NotText", "file is not UTF-8 text") });
    show(t.path);
    expect((await screen.findByRole("alert")).textContent).toBe("File is not UTF-8 text");
    expect(screen.getByText("S-7 · Seven")).toBeTruthy();
    expect(screen.queryByText("No preview")).toBeNull();
  });

  it("keeps the too-large wording on the alert line for a ticket", async () => {
    const t = ticket("S-7", { body: "Fallback body" });
    serve([t], { readText: () => fail("TooLarge", "file too large to show (64.0 MiB)") });
    show(t.path);
    expect((await screen.findByRole("alert")).textContent).toBe("File too large to show (64.0 MiB)");
  });

  it("keeps the last good body and metadata through a failed refetch, then recovers", async () => {
    const t = ticket("S-8", { body: "ignored list body" });
    let reply: unknown = ok("Initial body");
    serve([t], { readText: () => reply });
    const { client } = show(t.path);
    await screen.findByText("Initial body");
    expect(screen.getByText("S-8 · Title S-8")).toBeTruthy();

    reply = fail("Io", "disk went away");
    await client.refetchQueries();
    expect((await screen.findByRole("alert")).textContent).toBe("Io: disk went away");
    expect(screen.getByText("Initial body")).toBeTruthy();
    expect(screen.getByText("S-8 · Title S-8")).toBeTruthy();

    reply = ok("Recovered body");
    await client.refetchQueries();
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
    expect(screen.getByText("Recovered body")).toBeTruthy();
    expect(screen.queryByText("Initial body")).toBeNull();
  });

  it("says when the ticket is no longer in the workspace", async () => {
    serve([ticket("S-3")]);
    show("plan/gone.md");
    expect(await screen.findByText("This ticket is no longer in the workspace")).toBeTruthy();
  });

  it("closes through the pane header", async () => {
    const t = ticket("S-1");
    serve([t]);
    const onClose = vi.fn();
    show(t.path, onClose);
    fireEvent.click(await screen.findByRole("button", { name: "Close file" }));
    expect(onClose).toHaveBeenCalledOnce();
  });

  describe("status row", () => {
    const row = (container: HTMLElement) =>
      [...container.querySelectorAll("dt")].find((d) => d.textContent === "status")
        ?.nextElementSibling as HTMLElement;

    it("shows a shipped ticket as Done, with its stale file status as a note", async () => {
      const t = ticket("S-1", { status: "draft", body: "x" });
      serve([t], { where: { "S-1": { column: "done", row: building("ship", "complete") } } });
      const { container } = show(t.path);
      await screen.findByText("x");
      const r = row(container);
      expect(r.textContent).toBe("Done · ticket file: draft");
      expect(r.querySelector(".text-status-done svg")).not.toBeNull();
      expect(r.querySelector(".text-ink-faint")?.textContent).toContain("ticket file: draft");
      expect(r.innerHTML).not.toContain("attention");
    });

    it("shows a done ticket whose file says ready, with the done icon (AC8)", async () => {
      const t = ticket("S-1", { status: "ready", body: "x" });
      serve([t], { where: { "S-1": { column: "done", row: building("ship", "complete") } } });
      const { container } = show(t.path);
      await screen.findByText("x");
      const r = row(container);
      expect(r.textContent).toBe("Done · ticket file: ready");
      expect(r.querySelector(".text-status-done svg")?.getAttribute("class")).toContain("circle-check");
    });

    it("shows In build and a closed ticket in their colours", async () => {
      const a = ticket("S-1", { status: "ready", body: "x" });
      const b = ticket("S-2", { status: "published", body: "y" });
      serve([a, b], { where: { "S-2": { column: "closed" } } });
      const { container } = show(a.path);
      await screen.findByText("x");
      expect(row(container).textContent).toBe("In build · ticket file: ready");
      expect(row(container).querySelector(".text-status-in-build")).not.toBeNull();
      cleanup();
      const second = show(b.path);
      await screen.findByText("y");
      expect(row(second.container).textContent).toBe("Closed · ticket file: published");
      expect(row(second.container).querySelector(".text-status-done")).not.toBeNull();
    });

    it("shows no note when the file's status is what the state implies", async () => {
      const r = ticket("S-4", { status: "published", body: "r" });
      const d = ticket("S-5", { status: "draft", body: "d" });
      serve([r, d]);
      const first = show(r.path);
      await screen.findByText("r");
      expect(row(first.container).textContent).toBe("Ready");
      expect(row(first.container).querySelector(".text-status-ready")).not.toBeNull();
      cleanup();
      const second = show(d.path);
      await screen.findByText("d");
      expect(row(second.container).textContent).toBe("Draft");
      expect(row(second.container).querySelector(".text-status-draft")).not.toBeNull();
    });

    it("shows the raw status uncoloured when there is no state", async () => {
      const t = ticket("S-6", { status: "wip", body: "w" });
      serve([t]);
      const { container } = show(t.path);
      await screen.findByText("w");
      expect(row(container).textContent).toBe("wip");
      expect(row(container).innerHTML).not.toMatch(/status-|<svg/);
    });
  });
});

describe("TicketPanel build files", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  const TEXTS: Record<string, string> = {
    "build/daiku/changes/S-1/design.md": "# Design one",
    "build/daiku/changes/S-1/design-2.md": "# Design two",
    "build/tickets/N-1.md": "# Inbox source",
    "plan/specs/4-plan/tickets/S-1.md": "# Plan source",
    "build/daiku/changes/S-1/notes.md": "# Notes",
  };
  const readArtifact = (path: string) => (path in TEXTS ? ok(TEXTS[path]) : undefined);
  const DESIGN = [
    { phase: "design", path: "build/daiku/changes/S-1/design.md" },
    { phase: "design", path: "build/daiku/changes/S-1/design-2.md" },
  ];
  const withFiles = (over: Partial<ArtifactList> = {}) => (change: string) =>
    ok(buildList(change, { artifacts: DESIGN, ...over }));

  const chip = (name: string) => screen.getByRole("button", { name: new RegExp(`^${name}`) });
  const lead = () => screen.getByRole("button", { name: "Ticket" });
  const fileNames = () =>
    [...screen.getByRole("list", { name: "Files" }).querySelectorAll("button")].map(
      (b) => b.textContent,
    );
  const artifactCalls = () => vi.mocked(invoke).mock.calls.filter(([c]) => c === "artifacts");
  const readCalls = () => vi.mocked(invoke).mock.calls.filter(([c]) => c === "read_artifact");

  /** `show` with a way to move to another ticket or root. */
  function showAt(key: string, root = "/w") {
    const client = makeQueryClient();
    const ui = (k: string, r: string) => (
      <QueryClientProvider client={client}>
        <Viewer
          root={r}
          selected={{ kind: "ticket", key: k }}
          focused={false}
          onFill={() => {}}
          onClose={() => {}}
        />
      </QueryClientProvider>
    );
    const view = render(ui(key, root));
    return { ...view, client, to: (k: string, r = root) => view.rerender(ui(k, r)) };
  }

  it("shows the strip on the Ticket entry, with the ticket as today", async () => {
    const t = ticket("S-1", { body: "Hello" });
    serve([t], { artifacts: withFiles(), readArtifact });
    showAt(t.path);
    await screen.findByText("Hello");
    await screen.findByRole("group", { name: "Phases" });
    const chips = [...screen.getByRole("group", { name: "Phases" }).querySelectorAll("button")];
    expect(chips.map((b) => b.textContent?.split(/\s/)[0])).toHaveLength(10);
    expect(lead().getAttribute("aria-pressed")).toBe("true");
    expect(chip("design").getAttribute("aria-pressed")).toBe("false");
    expect(chip("implement").getAttribute("aria-current")).toBe("step");
    expect(chip("implement").textContent).toContain("not started · current");
    expect(chip("design").textContent).toContain("not started");
    expect(screen.getByText(/Build: implement · in-progress/)).toBeTruthy();
    expect(screen.queryByRole("list", { name: "Files" })).toBeNull();
    expect(readCalls()).toHaveLength(0);
  });

  it("lists a phase's files, reads the first, switches files, and returns to the ticket", async () => {
    const t = ticket("S-1", { body: "Hello" });
    serve([t], { artifacts: withFiles(), readArtifact });
    showAt(t.path);
    await screen.findByText("Hello");
    fireEvent.click(await screen.findByRole("button", { name: /^design/ }));
    await screen.findByText("Design one");
    expect(chip("design").getAttribute("aria-pressed")).toBe("true");
    expect(lead().getAttribute("aria-pressed")).toBe("false");
    expect(fileNames()).toEqual(DESIGN.map((a) => a.path));
    expect(screen.queryByText("Hello")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: DESIGN[1].path }));
    await screen.findByText("Design two");
    expect(screen.getByRole("button", { name: DESIGN[1].path }).getAttribute("aria-current")).toBe(
      "true",
    );
    fireEvent.click(lead());
    expect(await screen.findByText("Hello")).toBeTruthy();
    expect(screen.queryByRole("list", { name: "Files" })).toBeNull();
    expect(lead().getAttribute("aria-pressed")).toBe("true");
  });

  it("makes no artifacts call for a ticket without a build, during or after the load", async () => {
    const t = ticket("S-9", { body: "Inbox body", inbox: true, change: "" });
    serve([t], { readArtifact });
    showAt(t.path);
    expect(artifactCalls()).toHaveLength(0);
    await screen.findByText("Inbox body");
    expect(artifactCalls()).toHaveLength(0);
    expect(screen.queryByRole("group", { name: "Phases" })).toBeNull();
  });

  it("shows a closed build's strip and files, without the Build line", async () => {
    const t = ticket("S-2", { body: "Closed body", changeClosed: true });
    serve([t], {
      where: { "S-2": { column: "closed" } },
      artifacts: (c) => ok(buildList(c, { artifacts: [{ phase: "design", path: "d.md" }] })),
      readArtifact: () => ok("# Closed design"),
    });
    showAt(t.path);
    await screen.findByText("Closed body");
    fireEvent.click(await screen.findByRole("button", { name: /^design/ }));
    await screen.findByText("Closed design");
    fireEvent.click(lead());
    await screen.findByText("Closed body");
    expect(screen.queryByText(/Build:/)).toBeNull();
    expect(invoke).toHaveBeenCalledWith("artifacts", { root: "/w", change: "S-2" });
  });

  it("lists the ticket phase's sources: an inbox file and a plan file", async () => {
    const t = ticket("S-1", { body: "Hello" });
    const sources = ["build/tickets/N-1.md", "plan/specs/4-plan/tickets/S-1.md"];
    serve([t], {
      artifacts: (c) =>
        ok(buildList(c, { artifacts: sources.map((path) => ({ phase: "ticket", path })) })),
      readArtifact,
    });
    showAt(t.path);
    fireEvent.click(await screen.findByRole("button", { name: /^ticket/ }));
    await screen.findByText("Inbox source");
    expect(fileNames()).toEqual(sources);
    fireEvent.click(screen.getByRole("button", { name: sources[1] }));
    expect(await screen.findByText("Plan source")).toBeTruthy();
  });

  it("says a phase with no files has none", async () => {
    const t = ticket("S-1", { body: "Hello" });
    serve([t], { readArtifact });
    showAt(t.path);
    fireEvent.click(await screen.findByRole("button", { name: /^implement/ }));
    expect(await screen.findByText("No files in this phase")).toBeTruthy();
    expect(screen.queryByRole("list", { name: "Files" })).toBeNull();
  });

  it("adds Other after the phases only when there are other files", async () => {
    const t = ticket("S-1", { body: "Hello" });
    serve([t], { readArtifact });
    const first = showAt(t.path);
    await screen.findByRole("group", { name: "Phases" });
    expect(screen.queryByRole("button", { name: "Other" })).toBeNull();
    first.unmount();
    serve([t], {
      artifacts: withFiles({ other: ["build/daiku/changes/S-1/notes.md"] }),
      readArtifact,
    });
    showAt(t.path);
    const other = await screen.findByRole("button", { name: "Other" });
    const group = screen.getByRole("group", { name: "Phases" });
    expect(group.lastElementChild).toBe(other);
    fireEvent.click(other);
    await screen.findByText("Notes");
    expect(fileNames()).toEqual(["build/daiku/changes/S-1/notes.md"]);
  });

  it("goes back to Ticket when Other empties, and doesn't reopen it", async () => {
    const t = ticket("S-1", { body: "Hello" });
    let other = ["build/daiku/changes/S-1/notes.md"];
    serve([t], {
      artifacts: (c) => ok(buildList(c, { other })),
      readArtifact,
    });
    const { client } = showAt(t.path);
    fireEvent.click(await screen.findByRole("button", { name: "Other" }));
    await screen.findByText("Notes");
    other = [];
    await invalidateChanged(client, "/w", { kind: "buildArtifact", change: "S-1", repo: "daiku" });
    await waitFor(() => expect(screen.queryByRole("button", { name: "Other" })).toBeNull());
    expect(await screen.findByText("Hello")).toBeTruthy();
    expect(lead().getAttribute("aria-pressed")).toBe("true");
    other = ["build/daiku/changes/S-1/notes.md"];
    await invalidateChanged(client, "/w", { kind: "buildArtifact", change: "S-1", repo: "daiku" });
    expect((await screen.findByRole("button", { name: "Other" })).getAttribute("aria-pressed")).toBe(
      "false",
    );
    expect(lead().getAttribute("aria-pressed")).toBe("true");
  });

  it("resets to Ticket when the ticket or the root changes, and keeps the choice on a refetch", async () => {
    const a = ticket("S-1", { body: "Body A" });
    const b = ticket("S-2", { body: "Body B" });
    serve([a, b], {
      where: { "S-2": { column: "inBuild", row: building() } },
      artifacts: withFiles(),
      readArtifact,
    });
    const { client, to } = showAt(a.path);
    fireEvent.click(await screen.findByRole("button", { name: /^design/ }));
    await screen.findByText("Design one");
    await invalidateChanged(client, "/w", { kind: "state" });
    await client.refetchQueries();
    expect(chip("design").getAttribute("aria-pressed")).toBe("true");

    to(b.path);
    expect(await screen.findByText("Body B")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: /^design/ }));
    await screen.findByText("Design one");
    to(a.path);
    expect(await screen.findByText("Body A")).toBeTruthy();

    fireEvent.click(await screen.findByRole("button", { name: /^design/ }));
    await screen.findByText("Design one");
    to(a.path, "/other");
    await waitFor(() => expect(screen.queryByText("Design one")).toBeNull());
    expect(await screen.findByText("Body A")).toBeTruthy();
    // The new root's list loads after the ticket; then Ticket is the choice.
    expect((await screen.findByRole("button", { name: "Ticket" })).getAttribute("aria-pressed")).toBe(
      "true",
    );
  });

  it("orders warnings view, tickets, read, artifacts, file, and shows the first error in that order", async () => {
    const t = ticket("S-1", { body: "Hello" });
    serve([t], {
      viewWarnings: ["view warning"],
      tickets: warns({ tickets: [t], unreadable: [] }, ["tickets warning"]),
      readText: () => warns("# Body", ["read warning"]),
      artifacts: (c) => warns(buildList(c, { artifacts: DESIGN }), ["artifacts warning"]),
      readArtifact: () => warns("# Design", ["file warning"]),
    });
    showAt(t.path);
    await screen.findByText("Body");
    // Artifacts warnings show with Ticket chosen.
    await screen.findByText("artifacts warning");
    fireEvent.click(await screen.findByRole("button", { name: /^design/ }));
    await screen.findByText("file warning");
    const list = screen.getByText("view warning").closest("ul") as HTMLElement;
    expect(within(list).getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      "view warning",
      "tickets warning",
      "read warning",
      "artifacts warning",
      "file warning",
    ]);
    cleanup();

    serve([t], {
      readText: () => fail("Io", "read failed"),
      artifacts: () => fail("UnknownChange", "artifacts failed"),
    });
    showAt(t.path);
    expect((await screen.findByRole("alert")).textContent).toBe("Io: read failed");
  });

  it("shows the artifacts error and the ticket, without a strip", async () => {
    const t = ticket("S-1", { body: "Hello" });
    serve([t], { artifacts: () => fail("UnknownChange", "no such change") });
    showAt(t.path);
    expect((await screen.findByRole("alert")).textContent).toBe("UnknownChange: no such change");
    expect(screen.getByText("Hello")).toBeTruthy();
    expect(screen.queryByRole("group", { name: "Phases" })).toBeNull();
  });

  it("shows a build's .json file with the JSON viewer", async () => {
    const t = ticket("S-1", { body: "Hello" });
    const files = [{ phase: "design", path: "build/daiku/changes/S-1/tasks.json" }];
    serve([t], {
      artifacts: withFiles({ artifacts: files }),
      readArtifact: () => ok('{"a":1}'),
    });
    const { container } = showAt(t.path);
    fireEvent.click(await screen.findByRole("button", { name: /^design/ }));
    await waitFor(() => expect(container.querySelector("pre")?.textContent).toBe('{\n  "a": 1\n}'));
  });

  it("shows a file read error and keeps the strip and the Ticket entry", async () => {
    const t = ticket("S-1", { body: "Hello" });
    serve([t], { artifacts: withFiles(), readArtifact: () => fail("Io", "gone") });
    showAt(t.path);
    fireEvent.click(await screen.findByRole("button", { name: /^design/ }));
    expect((await screen.findByRole("alert")).textContent).toBe("Io: gone");
    fireEvent.click(lead());
    expect(await screen.findByText("Hello")).toBeTruthy();
  });

  it("shows a file added to the build folder under Other, keeping the choice", async () => {
    const t = ticket("S-1", { body: "Hello" });
    let other: string[] = [];
    serve([t], { artifacts: (c) => ok(buildList(c, { artifacts: DESIGN, other })), readArtifact });
    const { client } = showAt(t.path);
    fireEvent.click(await screen.findByRole("button", { name: /^design/ }));
    await screen.findByText("Design one");
    expect(screen.queryByRole("button", { name: "Other" })).toBeNull();

    other = ["build/daiku/changes/S-1/notes.md"];
    await invalidateChanged(client, "/w", { kind: "buildArtifact", change: "S-1", repo: "daiku" });
    expect(await screen.findByRole("button", { name: "Other" })).toBeTruthy();
    expect(chip("design").getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByText("Design one")).toBeTruthy();
  });
});
