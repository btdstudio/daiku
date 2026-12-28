// The Build list and board over the real `daiku view --json` goldens (AC1): every
// ticket shows once, in the column and order core gave it.
import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import { invoke } from "@/lib/bridge";
import { BuildBoard } from "@/board/BuildBoard";
import { ok } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import { allRows, goldenNames, loadGolden, ticketsOf } from "@/test/viewGolden";
import { BuildList } from "./BuildList";
import { COLUMN_LABEL } from "./groups";

const NAMES = goldenNames().filter((n) => {
  const g = loadGolden(n);
  return g.data?.build !== undefined && allRows(g.data).length > 0;
});

function serve(name: string) {
  const g = loadGolden(name);
  vi.mocked(invoke).mockImplementation(async (cmd: string) =>
    cmd === "view" ? { ...g } : ok(ticketsOf(g.data)),
  );
  return g.data;
}

const wrap = (ui: React.ReactNode) => (
  <QueryClientProvider client={makeQueryClient()}>{ui}</QueryClientProvider>
);
const idsIn = (el: HTMLElement) =>
  within(el)
    .queryAllByRole("button")
    // Not a list group's header.
    .filter((b) => !b.hasAttribute("aria-expanded"))
    .map((b) => b.querySelector("span.font-mono")?.textContent);

describe("view goldens", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("has goldens with tickets to test", () => {
    expect(NAMES.length).toBeGreaterThanOrEqual(10);
    expect(NAMES).toContain("json-view-next-mixed");
  });

  it.each(NAMES)("%s: the list shows each listed row once, in order, in its group", async (name) => {
    const data = serve(name);
    render(
      wrap(
        <BuildList root="/w" onFill={() => {}} onSelect={() => {}} collapsed={[]} onToggleGroup={() => {}} />,
      ),
    );
    await screen.findByRole("group", { name: "In build" });
    expect(screen.getAllByRole("group").map((g) => g.getAttribute("aria-label"))).toEqual(
      data.build.listOrder.map((c) => COLUMN_LABEL[c]),
    );
    for (const column of data.build.listOrder) {
      const want = data.build.columns[column].map((r) => r.id);
      expect(idsIn(screen.getByRole("group", { name: COLUMN_LABEL[column] }))).toEqual(want);
    }
    // Closed is not a list group, so its rows are nowhere.
    for (const r of data.build.columns.closed) expect(screen.queryByText(r.title)).toBeNull();
  });

  it.each(NAMES)("%s: the board shows each row once, in order, in its column", async (name) => {
    const data = serve(name);
    render(wrap(<BuildBoard root="/w" onSelect={() => {}} />));
    await screen.findByRole("group", { name: "Closed" });
    expect(screen.getAllByRole("group").map((g) => g.getAttribute("aria-label"))).toEqual(
      data.build.boardOrder.map((c) => COLUMN_LABEL[c]),
    );
    for (const column of data.build.boardOrder) {
      const want = data.build.columns[column].map((r) => r.id);
      expect(idsIn(screen.getByRole("group", { name: COLUMN_LABEL[column] }))).toEqual(want);
    }
    expect(screen.getAllByRole("button").length).toBeGreaterThanOrEqual(allRows(data).length);
  });
});
