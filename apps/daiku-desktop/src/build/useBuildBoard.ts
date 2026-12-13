import { useMemo } from "react";
import { failureText, mergeWarnings } from "@/data/envelope";
import { useTickets, useView } from "@/data/hooks";
import type { Problem } from "@/generated/Problem";
import type { TicketView } from "@/generated/TicketView";
import type { Row } from "@/generated/View";
import { type StatusKind, kindOf } from "@/status/status";
import type { Column, ListColumn } from "./groups";

/** A view row joined to its ticket (D-1): the row says where it sits, the ticket has the rest. */
export interface Placed {
  row: Row;
  ticket: TicketView;
}

/** One list group or board column: its header's kind and icon, and its rows in the view's order. */
export interface PlacedGroup<C extends Column = Column> {
  column: C;
  kind: StatusKind;
  /** A core icon name. */
  icon: string;
  placed: Placed[];
}

export interface BuildBoard {
  /** Every ticket, for the filter options. */
  tickets: TicketView[];
  /** The joined rows of each column (all five), unfiltered, in the view's order. */
  columns: Record<Column, Placed[]>;
  /** The list's groups, in `listOrder`. */
  groups: PlacedGroup<ListColumn>[];
  /** The board's columns, in `boardOrder`. */
  board: PlacedGroup[];
  /** The joined rows by ticket path. */
  byPath: Map<string, Placed>;
  /** Each list group's rendered (joined) row count. */
  counts: Record<ListColumn, number>;
  unreadable: Problem[];
  /** The `view` warnings, then the tickets', each text once. */
  warnings: string[];
  /** The first failure, `view` first, as `failureText` gives it; the last data stays
   *  in the other fields. */
  error: string | null;
  loading: boolean;
}

const EMPTY_TICKETS: TicketView[] = [];
const EMPTY_PROBLEMS: Problem[] = [];
const COLUMNS: Column[] = ["draft", "ready", "inBuild", "done", "closed"];

/** `view` and `tickets_list` joined by path (D3). A row with no ticket is left out (R4); a
 *  failed refetch keeps the last data, with `error` set. */
export function useBuildBoard(root: string | null): BuildBoard {
  const view = useView(root);
  const tickets = useTickets(root);
  const viewData = view.data?.build;
  const ticketData = tickets.data;

  const joined = useMemo(() => {
    const list = ticketData?.tickets ?? EMPTY_TICKETS;
    const byTicket = new Map(list.map((t) => [t.path, t]));
    const byPath = new Map<string, Placed>();
    const columns = {} as Record<Column, Placed[]>;
    for (const c of COLUMNS) {
      columns[c] = [];
      for (const row of viewData?.columns[c] ?? []) {
        const ticket = byTicket.get(row.ticket);
        if (!ticket) continue;
        const p = { row, ticket };
        columns[c].push(p);
        byPath.set(row.ticket, p);
      }
    }
    const header = <C extends Column>(column: C): PlacedGroup<C> => {
      const k = viewData?.columnKinds[column];
      return {
        column,
        kind: kindOf(k?.kind ?? ""),
        icon: k?.icon ?? "dashed",
        placed: columns[column],
      };
    };
    const groups = (viewData?.listOrder ?? []).map(header);
    const board = (viewData?.boardOrder ?? []).map(header);
    const counts = Object.fromEntries(groups.map((g) => [g.column, g.placed.length])) as Record<
      ListColumn,
      number
    >;
    return { list, columns, groups, board, byPath, counts };
  }, [viewData, ticketData]);

  const err = view.error ?? tickets.error;
  return {
    tickets: joined.list,
    columns: joined.columns,
    groups: joined.groups,
    board: joined.board,
    byPath: joined.byPath,
    counts: joined.counts,
    unreadable: viewData?.unreadable ?? EMPTY_PROBLEMS,
    warnings: mergeWarnings(view.warnings, tickets.warnings),
    error: err ? failureText(err) : null,
    loading: root !== null && (view.isPending || tickets.isPending) && !err,
  };
}
