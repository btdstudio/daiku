import type { TicketView } from "@/generated/TicketView";

/** A Build column, as `view` names them. */
export type Column = "inBuild" | "ready" | "draft" | "done" | "closed";
export type ListColumn = "inBuild" | "ready" | "draft" | "done";

export const COLUMN_LABEL: Record<Column, string> = {
  inBuild: "In build",
  ready: "Ready",
  draft: "Draft",
  done: "Done",
  closed: "Closed",
};

export const NO_REPO = "(no repo)";

/** Plan filter: `all`, `inbox` (change is ""), or a plan name. */
export type PlanFilter = { kind: "all" } | { kind: "inbox" } | { kind: "plan"; name: string };
/** Repo filter: `all`, a repo name, or the tickets with no repo. */
export type RepoFilter = { kind: "all" } | { kind: "none" } | { kind: "repo"; name: string };

export function filterTickets(
  tickets: TicketView[],
  plan: PlanFilter,
  repo: RepoFilter,
): TicketView[] {
  return tickets.filter((t) => {
    if (plan.kind === "inbox" && t.change !== "") return false;
    if (plan.kind === "plan" && t.change !== plan.name) return false;
    if (repo.kind === "none" && t.repo !== "") return false;
    if (repo.kind === "repo" && t.repo !== repo.name) return false;
    return true;
  });
}

export interface PlanOption {
  name: string;
  closed: boolean;
}

/** The plans seen among the tickets, by name, with whether each is closed. */
export function planOptions(tickets: TicketView[]): PlanOption[] {
  const seen = new Map<string, boolean>();
  for (const t of tickets) {
    if (t.change !== "" && !seen.has(t.change)) seen.set(t.change, t.changeClosed);
  }
  return [...seen].map(([name, closed]) => ({ name, closed })).sort((a, b) => (a.name < b.name ? -1 : 1));
}

export function repoOptions(tickets: TicketView[]): string[] {
  return [...new Set(tickets.map((t) => t.repo).filter((r) => r !== ""))].sort();
}

/** `filterTickets` over joined rows: keeps each row whose ticket passes, in order. */
export function filterPlaced<T extends { ticket: TicketView }>(
  placed: T[],
  plan: PlanFilter,
  repo: RepoFilter,
): T[] {
  const keep = new Set(
    filterTickets(
      placed.map((p) => p.ticket),
      plan,
      repo,
    ),
  );
  return placed.filter((p) => keep.has(p.ticket));
}
