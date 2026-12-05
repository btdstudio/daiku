import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@tauri-apps/api/core", () => ({ invoke: vi.fn() }));

import { invoke } from "@tauri-apps/api/core";
import { build, fail, ok, status, ticket } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import type { Status } from "@/generated/Status";
import type { TicketView } from "@/generated/TicketView";
import { BuildList } from "./BuildList";

type Reply = unknown;
function serve(s: Reply, t: Reply) {
  vi.mocked(invoke).mockImplementation(async (cmd: string) => (cmd === "status" ? s : t));
}
const tickets = (list: TicketView[], unreadable: unknown[] = []) =>
  ok({ tickets: list, unreadable });
/** A success envelope carrying core's warnings. */
const warns = (data: unknown, warnings: string[]) => ({ schema: 1, data, warnings });

function show(onSelect = vi.fn(), root = "/w", nextId: string | null = null) {
  const client = makeQueryClient();
  const ui = (r: string) => (
    <QueryClientProvider client={client}>
      <BuildList root={r} onFill={() => {}} onSelect={onSelect} nextId={nextId} />
    </QueryClientProvider>
  );
  const view = render(ui(root));
  return { ...view, client, rerootTo: (r: string) => view.rerender(ui(r)) };
}

const group = (name: string) => screen.getByRole("group", { name });

describe("BuildList", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("shows the four groups with counts, and not the closed one", async () => {
    const s: Status = status(
      [{ repo: "daiku", builds: [build("S-1"), build("S-2", { gates: { ship: "complete" } })] }],
      ["S-3"],
    );
    serve(
      ok(s),
      tickets([
        ticket("S-1"),
        ticket("S-2"),
        ticket("S-3"),
        ticket("S-4", { status: "ready" }),
        ticket("S-5", { status: "draft" }),
      ]),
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

  it("folds a group at 8 rows, expands in place, and folds again on a new workspace", async () => {
    const many = Array.from({ length: 11 }, (_, i) =>
      ticket(`S-${String(i + 1).padStart(2, "0")}`, { status: "draft" }),
    );
    serve(ok(status([])), tickets(many));
    const { rerootTo } = show();
    await screen.findByText("Title S-01");
    expect(within(group("Draft")).getAllByRole("button")).toHaveLength(9);
    expect(screen.queryByText("Title S-09")).toBeNull();
    fireEvent.click(screen.getByText("3 more"));
    expect(screen.getByText("Title S-11")).toBeTruthy();
    expect(screen.queryByText("3 more")).toBeNull();
    rerootTo("/other");
    await waitFor(() => expect(screen.getByText("3 more")).toBeTruthy());
  });

  it("shows the lock mark for the holder only, with its phase", async () => {
    const s = status([
      {
        repo: "daiku",
        holder: "S-1",
        builds: [build("S-1", { phase: "implement" }), build("S-2", { phase: "design" })],
      },
    ]);
    serve(ok(s), tickets([ticket("S-1"), ticket("S-2")]));
    show();
    await screen.findByText("Title S-1");
    const row = (id: string) => screen.getByText(id).closest("button") as HTMLElement;
    expect(within(row("S-1")).getByText("implement")).toBeTruthy();
    expect(within(row("S-1")).getByLabelText("repo lock")).toBeTruthy();
    expect(within(row("S-1")).getAllByText("daiku").length).toBeGreaterThan(0);
    expect(within(row("S-2")).getByText("design")).toBeTruthy();
    expect(within(row("S-2")).queryByLabelText("repo lock")).toBeNull();
  });

  it("selects a ticket by its path", async () => {
    serve(ok(status([])), tickets([ticket("S-1")]));
    const onSelect = vi.fn();
    show(onSelect);
    fireEvent.click(await screen.findByText("Title S-1"));
    expect(onSelect).toHaveBeenCalledWith("plan/specs/4-plan/tickets/S-1.md");
  });

  it("shows both queries' warnings in query order, beside the rows", async () => {
    serve(
      warns(status([]), ["status warning"]),
      warns({ tickets: [ticket("S-1")], unreadable: [] }, ["tickets warning"]),
    );
    show();
    await screen.findByText("Title S-1");
    const list = screen.getByText("status warning").closest("ul") as HTMLElement;
    expect(within(list).getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      "status warning",
      "tickets warning",
    ]);
    expect(screen.getByText("Title S-1")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows an error over the last data and warnings after a failed refetch", async () => {
    serve(
      ok(status([])),
      warns({ tickets: [ticket("S-1")], unreadable: [] }, ["kept warning"]),
    );
    const { client } = show();
    await screen.findByText("Title S-1");
    serve(ok(status([])), fail("Io", "disk went away"));
    await client.refetchQueries();
    expect((await screen.findByRole("alert")).textContent).toBe("Io: disk went away");
    expect(screen.getByText("Title S-1")).toBeTruthy();
    expect(screen.getByText("kept warning")).toBeTruthy();
  });

  it("shows an unreadable count that expands to the messages", async () => {
    serve(
      ok(status([])),
      tickets([ticket("S-1")], [{ id: "S-9", message: "bad front matter", reference: "" }]),
    );
    show();
    await screen.findByText("1 unreadable");
    const details = screen.getByText("1 unreadable").closest("details") as HTMLDetailsElement;
    expect(details.open).toBe(false);
    fireEvent.click(screen.getByText("1 unreadable"));
    expect(screen.getByText(/bad front matter/)).toBeTruthy();
  });

  it("says there are no tickets yet", async () => {
    serve(ok(status([])), tickets([]));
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
      const s: Status = status([
        { repo: "daiku", builds: [build("S-1"), build("S-2", { gates: { ship: "complete" } })] },
      ]);
      serve(
        ok(s),
        tickets([
          ticket("S-1"),
          ticket("S-2"),
          ticket("S-4", { status: "ready" }),
          ticket("S-5", { status: "draft" }),
        ]),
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
        expect(head.querySelector("svg")?.getAttribute("class")).toContain(cls);
        for (const row of within(g).getAllByRole("button")) {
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
        kinds.map(([name]) => within(group(name)).getByRole("heading").textContent?.replace(/\d+$/, "")),
      ).toEqual(["In build", "Ready", "Draft", "Done"]);
    });

    it("badges the next row by name, with no amber edge or next surface", async () => {
      fill();
      const { container } = show(vi.fn(), "/w", "S-1");
      await screen.findByText("Title S-1");
      const row = screen.getByRole("button", { name: /S-1.*next/i });
      expect(row.className).not.toMatch(/border-l-attention|(^|\s)bg-/);
      expect(within(row).getByText("Next")).toBeTruthy();
      expect(row.querySelector("svg")?.getAttribute("class")).toContain("text-status-in-build");
      expect(screen.getAllByText("Next")).toHaveLength(1);
      expect(container.innerHTML).not.toMatch(/border-l-attention/);
    });

    it("shows no badge without a nextId", async () => {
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
        <BuildList root="/w" onFill={onFill} onSelect={vi.fn()} nextId={null}/>
      </QueryClientProvider>,
    );
    const b = screen.getByRole("button", { name: "Open board" });
    expect(b.getAttribute("title")).toBe("Open board");
    fireEvent.click(b);
    expect(onFill).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("button", { name: /Fill window with/ })).toBeNull();
  });
});
