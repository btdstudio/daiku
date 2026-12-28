import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, renderHook, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import { invoke } from "@/lib/bridge";
import { BuildBoard } from "@/board/BuildBoard";
import { building, fail, makeView, ok, row, ticket, ticketsOk } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import { BuildList } from "./BuildList";
import { filterPlaced } from "./groups";
import { useBuildBoard } from "./useBuildBoard";

const warns = (data: unknown, warnings: string[]) => ({ schema: 1, data, warnings });

function serve(view: unknown, tickets: unknown) {
  vi.mocked(invoke).mockImplementation(async (cmd: string) => (cmd === "view" ? view : tickets));
}

function hook() {
  const client = makeQueryClient();
  const Wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  return { client, ...renderHook(() => useBuildBoard("/w"), { wrapper: Wrapper }) };
}

const T = {
  a: ticket("S-1", { repo: "daiku" }),
  b: ticket("S-2", { repo: "api", change: "5-other" }),
  c: ticket("S-3", { repo: "daiku" }),
};

describe("useBuildBoard join", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("joins rows to tickets by path, in the view's order, with counts of joined rows", async () => {
    serve(
      ok(
        makeView({
          columns: {
            draft: [row(T.c, "draft"), row(T.a, "draft")],
            inBuild: [row(T.b, "inBuild", building())],
          },
        }),
      ),
      ticketsOk([T.a, T.b, T.c]),
    );
    const { result } = hook();
    await waitFor(() => expect(result.current.loading).toBe(false));
    const b = result.current;
    expect(b.columns.draft.map((p) => p.ticket.id)).toEqual(["S-3", "S-1"]);
    expect(b.groups.map((g) => g.column)).toEqual(["inBuild", "ready", "draft", "done"]);
    expect(b.board.map((g) => g.column)).toEqual(["draft", "ready", "inBuild", "done", "closed"]);
    expect(b.counts).toEqual({ inBuild: 1, ready: 0, draft: 2, done: 0 });
    expect(b.byPath.get(T.b.path)?.row.phase).toBe("implement");
    expect(b.tickets).toHaveLength(3);
  });

  it("takes each header's kind and icon from columnKinds, an empty column included", async () => {
    serve(ok(makeView()), ticketsOk([]));
    const { result } = hook();
    await waitFor(() => expect(result.current.groups).toHaveLength(4));
    const kinds = Object.fromEntries(result.current.board.map((g) => [g.column, [g.kind, g.icon]]));
    expect(kinds).toEqual({
      draft: ["draft", "dashed"],
      ready: ["ready", "open"],
      inBuild: ["inBuild", "half"],
      done: ["done", "check"],
      closed: ["done", "check"],
    });
  });

  it("leaves out a row with no ticket, then shows it once the ticket list has it (AC7)", async () => {
    serve(
      ok(makeView({ columns: { draft: [row(T.a, "draft"), row(T.c, "draft")] } })),
      ticketsOk([T.a]),
    );
    const { result, client } = hook();
    await waitFor(() => expect(result.current.counts.draft).toBe(1));
    expect(result.current.columns.draft.map((p) => p.ticket.id)).toEqual(["S-1"]);

    serve(
      ok(makeView({ columns: { draft: [row(T.a, "draft"), row(T.c, "draft")] } })),
      ticketsOk([T.a, T.c]),
    );
    await client.refetchQueries();
    await waitFor(() => expect(result.current.counts.draft).toBe(2));
    expect(result.current.columns.draft.map((p) => p.ticket.id)).toEqual(["S-1", "S-3"]);
  });

  it("shows no group until view has loaded (D9)", async () => {
    serve(new Promise(() => {}), ticketsOk([T.a]));
    const { result } = hook();
    await waitFor(() => expect(result.current.tickets).toHaveLength(1));
    expect(result.current.groups).toEqual([]);
    expect(result.current.loading).toBe(true);
  });

  it("merges the view's and the tickets' warnings, each text once", async () => {
    serve(
      warns(makeView(), ["a", "shared"]),
      warns({ tickets: [], unreadable: [] }, ["shared", "b"]),
    );
    const { result } = hook();
    await waitFor(() => expect(result.current.warnings).toEqual(["a", "shared", "b"]));
  });

  it("fails with the view's failure first, then the tickets'", async () => {
    serve(fail("Io", "view down"), fail("Io", "tickets down"));
    const { result } = hook();
    await waitFor(() => expect(result.current.error).toBe("Io: view down"));
    expect(result.current.groups).toEqual([]);
  });

  it("shows a tickets failure and no row it cannot join (AC9)", async () => {
    serve(ok(makeView({ columns: { draft: [row(T.a, "draft")] } })), fail("Io", "tickets down"));
    const { result } = hook();
    await waitFor(() => expect(result.current.error).toBe("Io: tickets down"));
    expect(result.current.counts.draft).toBe(0);
    expect(result.current.columns.draft).toEqual([]);
  });

  it("keeps the last data after a failed view refetch, with the failure (AC9)", async () => {
    serve(ok(makeView({ columns: { draft: [row(T.a, "draft")] } })), ticketsOk([T.a]));
    const { result, client } = hook();
    await waitFor(() => expect(result.current.counts.draft).toBe(1));
    serve(fail("Io", "view down"), ticketsOk([T.a]));
    await client.refetchQueries();
    await waitFor(() => expect(result.current.error).toBe("Io: view down"));
    expect(result.current.counts.draft).toBe(1);
  });
});

describe("filterPlaced", () => {
  it("keeps the view's order and never regroups", () => {
    const placed = [T.c, T.b, T.a].map((t) => ({ row: row(t, "draft"), ticket: t }));
    const ids = (p: typeof placed) => p.map((x) => x.ticket.id);
    expect(ids(filterPlaced(placed, { kind: "all" }, { kind: "repo", name: "daiku" }))).toEqual([
      "S-3",
      "S-1",
    ]);
    expect(ids(filterPlaced(placed, { kind: "plan", name: "5-other" }, { kind: "all" }))).toEqual([
      "S-2",
    ]);
    expect(ids(filterPlaced(placed, { kind: "inbox" }, { kind: "all" }))).toEqual([]);
  });
});

describe("Build views, counts and an empty column (AC5, AC15)", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);
  const wrap = (ui: ReactNode) => (
    <QueryClientProvider client={makeQueryClient()}>{ui}</QueryClientProvider>
  );

  it("counts the joined rows in the list and the board headers", async () => {
    serve(
      ok(makeView({ columns: { draft: [row(T.a, "draft"), row(T.c, "draft")] } })),
      ticketsOk([T.a]),
    );
    const { unmount } = render(
      wrap(
        <BuildList root="/w" onFill={() => {}} onSelect={() => {}} collapsed={[]} onToggleGroup={() => {}} />,
      ),
    );
    const head = await screen.findByRole("heading", { name: /Draft/ });
    expect(head.textContent).toBe("Draft 1");
    unmount();
    render(wrap(<BuildBoard root="/w" onSelect={() => {}} />));
    await screen.findByText("Title S-1");
    expect(within(screen.getByRole("group", { name: "Draft" })).getByRole("heading").textContent).toBe(
      "Draft 1",
    );
  });

  it("draws an empty In build column's header with the half icon and its colour", async () => {
    serve(ok(makeView({ columns: { draft: [row(T.a, "draft")] } })), ticketsOk([T.a]));
    render(wrap(<BuildBoard root="/w" onSelect={() => {}} />));
    await screen.findByText("Title S-1");
    const head = within(screen.getByRole("group", { name: "In build" })).getByRole("heading");
    expect(head.className).toContain("text-status-in-build");
    expect(head.querySelector("svg")?.getAttribute("class")).toContain("lucide-contrast");
    expect(head.querySelector("svg")?.getAttribute("class")).toContain("text-status-in-build");
  });
});
