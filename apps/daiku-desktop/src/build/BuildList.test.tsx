import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import { invoke } from "@/lib/bridge";
import type { TicketView } from "@/generated/TicketView";
import { building, fail, makeView, ok, row, ticket, ticketsOk as tickets } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import type { Selected } from "@/viewer/selected";
import { BuildList } from "./BuildList";

type Reply = unknown;
/** `view` answers `v`; `tickets_list` answers `t`. */
function serve(v: Reply, t: Reply) {
  vi.mocked(invoke).mockImplementation(async (cmd: string) => (cmd === "view" ? v : t));
}
/** A success envelope carrying core's warnings. */
const warns = (data: unknown, warnings: string[]) => ({ schema: 1, data, warnings });

function show(onSelect = vi.fn(), root = "/w", nextPath: string | null = null) {
  const client = makeQueryClient();
  const ui = (r: string, collapsed: string[] = [], selected: Selected | null = null) => (
    <QueryClientProvider client={client}>
      <BuildList
        root={r}
        onFill={() => {}}
        onSelect={onSelect}
        nextPath={nextPath}
        selected={selected}
        collapsed={collapsed}
        onToggleGroup={() => {}}
      />
    </QueryClientProvider>
  );
  const view = render(ui(root));
  return {
    ...view,
    client,
    rerootTo: (r: string) => view.rerender(ui(r)),
    collapse: (...names: string[]) => view.rerender(ui(root, names)),
    open: (selected: Selected | null, ...names: string[]) => view.rerender(ui(root, names, selected)),
  };
}

const S1 = ticket("S-1");
const group = (name: string) => screen.getByRole("group", { name });
/** A group's buttons below its header. */
const rowsOf = (name: string) =>
  within(group(name))
    .getAllByRole("button")
    .filter((b) => !b.hasAttribute("aria-expanded"));

describe("BuildList", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("shows the four groups with counts, and not the closed one", async () => {
    const all = [
      ticket("S-1"),
      ticket("S-2"),
      ticket("S-3"),
      ticket("S-4", { status: "ready" }),
      ticket("S-5", { status: "draft" }),
    ];
    const [s1, s2, s3, s4, s5] = all as [TicketView, TicketView, TicketView, TicketView, TicketView];
    serve(
      ok(
        makeView({
          columns: {
            inBuild: [row(s1, "inBuild", building())],
            done: [row(s2, "done", building("ship", "complete"))],
            closed: [row(s3, "closed")],
            ready: [row(s4, "ready")],
            draft: [row(s5, "draft")],
          },
        }),
      ),
      tickets(all),
    );
    show();
    await screen.findByText("Title S-1");
    expect(screen.getAllByRole("group").map((g) => g.getAttribute("aria-label"))).toEqual([
      "In build",
      "Ready",
      "Draft",
      "Done",
    ]);
    expect(within(group("In build")).getByText("S-1")).toBeTruthy();
    expect(within(group("Done")).getByText("S-2")).toBeTruthy();
    expect(within(group("Ready")).getByText("S-4")).toBeTruthy();
    expect(within(group("Draft")).getByText("S-5")).toBeTruthy();
    expect(screen.queryByText("S-3")).toBeNull();
  });

  it("folds a group at 8 rows and back, and folds again on a new workspace", async () => {
    const many = Array.from({ length: 11 }, (_, i) =>
      ticket(`S-${String(i + 1).padStart(2, "0")}`, { status: "draft" }),
    );
    const drafts = (n: number) =>
      serve(
        ok(makeView({ columns: { draft: many.slice(0, n).map((t) => row(t, "draft")) } })),
        tickets(many),
      );
    drafts(11);
    const { client, rerootTo, collapse } = show();
    await screen.findByText("Title S-01");
    expect(rowsOf("Draft")).toHaveLength(9);
    expect(screen.queryByText("Title S-09")).toBeNull();

    // One control both ways, so focus stays on it.
    const fold = screen.getByRole("button", { name: "3 more" });
    fold.focus();
    fireEvent.click(fold);
    expect(screen.getByText("Title S-11")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Show fewer" })).toBe(fold);
    expect(document.activeElement).toBe(fold);
    fireEvent.click(fold);
    expect(screen.queryByText("Title S-09")).toBeNull();
    expect(screen.getByRole("button", { name: "3 more" })).toBe(fold);
    expect(document.activeElement).toBe(fold);

    // Collapsed, only the header shows, and the group stays expanded underneath.
    fireEvent.click(fold);
    collapse("draft");
    expect(within(group("Draft")).getByRole("heading").querySelector("svg")?.getAttribute("class")).toContain(
      "lucide-chevron-right",
    );
    expect(within(group("Draft")).getAllByRole("button")).toHaveLength(1);
    expect(screen.queryByText("Title S-01")).toBeNull();
    collapse();
    expect(rowsOf("Draft")).toHaveLength(12);

    // A second workspace, then back to the first, which is cached: folded both times.
    rerootTo("/other");
    fireEvent.click(await screen.findByRole("button", { name: "3 more" }));
    rerootTo("/w");
    expect(screen.getByRole("button", { name: "3 more" })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "3 more" }));
    drafts(8);
    await client.refetchQueries();
    await waitFor(() => expect(screen.queryByText("Title S-09")).toBeNull());
    expect(rowsOf("Draft")).toHaveLength(8);
  });

  it("marks the open row, and asks it to scroll into view only when the person acts", async () => {
    const many = Array.from({ length: 11 }, (_, i) =>
      ticket(`S-${String(i + 1).padStart(2, "0")}`, { status: "draft" }),
    );
    const listed = (draft: TicketView[], ready: TicketView[] = []) =>
      serve(
        ok(makeView({ columns: { draft: draft.map((t) => row(t, "draft")), ready: ready.map((t) => row(t, "ready")) } })),
        tickets(many),
      );
    listed(many);
    const item = (n: number): Selected => ({ kind: "ticket", key: (many[n - 1] as TicketView).path });
    const scroll = vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(() => {});
    /** The rows asked to scroll since the last call, by ticket id. */
    const asked = () => {
      const ids = scroll.mock.contexts.map((el) => (el as Element).textContent?.match(/S-\d\d/)?.[0]);
      expect(scroll.mock.calls.every(([o]) => JSON.stringify(o) === '{"block":"nearest"}')).toBe(true);
      scroll.mockClear();
      return ids;
    };
    const current = () =>
      [...document.querySelectorAll("[aria-current]")].map((el) => el.textContent?.match(/S-\d\d/)?.[0]);
    try {
      const { client, open } = show();
      // Before the rows arrive.
      const second = item(2);
      open(second);
      await screen.findByText("Title S-01");
      expect(current()).toEqual(["S-02"]);
      expect(asked()).toEqual(["S-02"]);
      open(second);
      expect(asked()).toEqual([]);
      // The same item, opened again.
      open(item(2));
      expect(asked()).toEqual(["S-02"]);

      const tenth = item(10);
      open(tenth);
      expect(current()).toEqual(["S-10"]);
      expect(asked()).toEqual(["S-10"]);
      fireEvent.click(screen.getByRole("button", { name: "Show fewer" }));
      expect(rowsOf("Draft")).toHaveLength(9);
      expect(screen.queryByText("Title S-10")).toBeNull();
      expect(asked()).toEqual([]);

      // Closed, the group stays closed. Opening it brings the row into view.
      const third = item(3);
      open(third, "draft");
      expect(within(group("Draft")).getAllByRole("button")).toHaveLength(1);
      expect(asked()).toEqual([]);
      open(third);
      expect(asked()).toEqual(["S-03"]);

      // A live update moves the open ticket to another group.
      listed(
        many.filter((t) => t.id !== "S-03"),
        [many[2] as TicketView],
      );
      await client.refetchQueries();
      await waitFor(() => expect(within(group("Ready")).getByText("S-03")).toBeTruthy());
      expect(current()).toEqual(["S-03"]);
      expect(asked()).toEqual([]);
    } finally {
      scroll.mockRestore();
    }
  });

  it("shows the lock mark for the holder only, with its phase", async () => {
    const [t1, t2] = [ticket("S-1"), ticket("S-2")] as [TicketView, TicketView];
    serve(
      ok(
        makeView({
          columns: {
            inBuild: [
              row(t1, "inBuild", { ...building("implement"), holdsLock: true }),
              row(t2, "inBuild", building("design")),
            ],
          },
        }),
      ),
      tickets([t1, t2]),
    );
    show();
    await screen.findByText("Title S-1");
    const rowOf = (id: string) => screen.getByText(id).closest("button") as HTMLElement;
    expect(within(rowOf("S-1")).getByText("implement")).toBeTruthy();
    expect(within(rowOf("S-1")).getByLabelText("repo lock")).toBeTruthy();
    expect(within(rowOf("S-1")).getAllByText("daiku").length).toBeGreaterThan(0);
    expect(within(rowOf("S-2")).getByText("design")).toBeTruthy();
    expect(within(rowOf("S-2")).queryByLabelText("repo lock")).toBeNull();
  });

  it("selects a ticket by its path", async () => {
    serve(ok(makeView({ columns: { draft: [row(S1, "draft")] } })), tickets([S1]));
    const onSelect = vi.fn();
    show(onSelect);
    fireEvent.click(await screen.findByText("Title S-1"));
    expect(onSelect).toHaveBeenCalledWith("plan/specs/4-plan/tickets/S-1.md");
  });

  it("shows both queries' warnings in query order, beside the rows", async () => {
    serve(
      warns(makeView({ columns: { draft: [row(S1, "draft")] } }), ["view warning"]),
      warns({ tickets: [S1], unreadable: [] }, ["tickets warning"]),
    );
    show();
    await screen.findByText("Title S-1");
    const list = screen.getByText("view warning").closest("ul") as HTMLElement;
    expect(within(list).getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      "view warning",
      "tickets warning",
    ]);
    expect(screen.getByText("Title S-1")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows an error over the last data and warnings after a failed refetch", async () => {
    const v = ok(makeView({ columns: { draft: [row(S1, "draft")] } }));
    serve(v, warns({ tickets: [S1], unreadable: [] }, ["kept warning"]));
    const { client } = show();
    await screen.findByText("Title S-1");
    serve(v, fail("Io", "disk went away"));
    await client.refetchQueries();
    expect((await screen.findByRole("alert")).textContent).toBe("Io: disk went away");
    expect(screen.getByText("Title S-1")).toBeTruthy();
    expect(screen.getByText("kept warning")).toBeTruthy();
  });

  it("shows an unreadable count that expands to the messages", async () => {
    serve(
      ok(
        makeView({
          columns: { draft: [row(S1, "draft")] },
          unreadable: [{ id: "S-9", message: "bad front matter", reference: "" }],
        }),
      ),
      tickets([S1]),
    );
    show();
    await screen.findByText("1 unreadable");
    const details = screen.getByText("1 unreadable").closest("details") as HTMLDetailsElement;
    expect(details.open).toBe(false);
    fireEvent.click(screen.getByText("1 unreadable"));
    expect(screen.getByText(/bad front matter/)).toBeTruthy();
  });

  it("says there are no tickets yet", async () => {
    serve(ok(makeView()), tickets([]));
    show();
    expect(await screen.findByText("No tickets yet")).toBeTruthy();
  });

  describe("status colours", () => {
    const kinds: [string, string][] = [
      ["In build", "text-status-in-build"],
      ["Ready", "text-status-ready"],
      ["Draft", "text-status-draft"],
      ["Done", "text-status-done"],
    ];
    function fill() {
      const all = [
        ticket("S-1"),
        ticket("S-2"),
        ticket("S-4", { status: "ready" }),
        ticket("S-5", { status: "draft" }),
      ];
      const [s1, s2, s4, s5] = all as [TicketView, TicketView, TicketView, TicketView];
      serve(
        ok(
          makeView({
            columns: {
              inBuild: [row(s1, "inBuild", building())],
              done: [row(s2, "done", building("ship", "complete"))],
              ready: [row(s4, "ready")],
              draft: [row(s5, "draft")],
            },
          }),
        ),
        tickets(all),
      );
    }

    it("starts every row with its group's coloured icon, and colours each header", async () => {
      fill();
      show();
      await screen.findByText("Title S-1");
      for (const [name, cls] of kinds) {
        const g = group(name);
        const head = within(g).getByRole("heading");
        expect(head.className).toContain(cls);
        // The chevron, then the status icon.
        const [chevron, icon] = head.querySelectorAll("svg");
        expect(chevron?.getAttribute("class")).toContain("lucide-chevron-down");
        expect(icon?.getAttribute("class")).toContain(cls);
        for (const row of within(g).queryAllByRole("button").filter((b) => !head.contains(b))) {
          expect(row.querySelector("svg")?.getAttribute("class")).toContain(cls);
        }
      }
    });

    it("still names each status in text with the colour classes stripped", async () => {
      fill();
      const { container } = show();
      await screen.findByText("Title S-1");
      for (const el of container.querySelectorAll("[class*='text-status-']")) {
        el.className = el.className.replace(/text-status-[\w-]+/g, "");
      }
      expect(container.innerHTML).not.toContain("text-status-");
      expect(
        kinds.map(([name]) => within(group(name)).getByRole("heading").textContent?.replace(/ \d+$/, "")),
      ).toEqual(["In build", "Ready", "Draft", "Done"]);
    });

    it("badges the next row by name, with no amber edge or next surface", async () => {
      fill();
      const { container } = show(vi.fn(), "/w", "plan/specs/4-plan/tickets/S-1.md");
      await screen.findByText("Title S-1");
      const row = screen.getByRole("button", { name: /S-1.*next/i });
      expect(row.className).not.toMatch(/border-l-attention|(^|\s)bg-/);
      expect(within(row).getByText("Next")).toBeTruthy();
      expect(row.querySelector("svg")?.getAttribute("class")).toContain("text-status-in-build");
      expect(screen.getAllByText("Next")).toHaveLength(1);
      expect(container.innerHTML).not.toMatch(/border-l-attention/);
    });

    it("shows no badge without a nextPath", async () => {
      fill();
      show();
      await screen.findByText("Title S-1");
      expect(screen.queryByText("Next")).toBeNull();
    });
  });

  it("the fill button is Open board, with a tooltip, and calls onFill", () => {
    vi.mocked(invoke).mockResolvedValue(ok({}));
    const onFill = vi.fn();
    render(
      <QueryClientProvider client={makeQueryClient()}>
        <BuildList
          root="/w"
          onFill={onFill}
          onSelect={vi.fn()}
          nextPath={null}
          collapsed={[]}
          onToggleGroup={() => {}}
        />
      </QueryClientProvider>,
    );
    const b = screen.getByRole("button", { name: "Open board" });
    expect(b.getAttribute("title")).toBe("Open board");
    fireEvent.click(b);
    expect(onFill).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("button", { name: /Fill window with/ })).toBeNull();
  });
});
