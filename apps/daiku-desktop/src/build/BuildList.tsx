import { Kanban, Lock } from "lucide-react";
import { useState } from "react";
import { QueryFeedback } from "@/data/QueryFeedback";
import { PaneHeader } from "@/frame/PaneHeader";
import { NextBadge, STATUS_INK, StatusIcon, kindOf } from "@/status/status";
import { Badges } from "./Badges";
import { COLUMN_LABEL, type ListColumn, visibleRows } from "./groups";
import { useBuildBoard } from "./useBuildBoard";

interface Props {
  root: string | null;
  onFill: () => void;
  /** A ticket was chosen: its `TicketView.path`, used only as a key. */
  onSelect: (path: string) => void;
  /** The path of the ticket row to carry the Next badge (S-0023). */
  nextPath?: string | null;
}

/** The Build tab's list (design D7): four groups with status marks, folded at 8
 *  rows, from `useBuildBoard`. */
export function BuildList({ root, onFill, onSelect, nextPath }: Props) {
  const board = useBuildBoard(root);
  // Expanded groups, local; a new workspace folds them again (reset during render).
  const [expanded, setExpanded] = useState<{ root: string | null; groups: ListColumn[] }>({
    root,
    groups: [],
  });
  if (expanded.root !== root) setExpanded({ root, groups: [] });
  const open = (c: ListColumn) => expanded.root === root && expanded.groups.includes(c);

  const empty = board.tickets.length === 0;
  return (
    <section aria-label="Build list" className="flex h-full min-w-0 flex-col bg-surface-chrome">
      <PaneHeader title="Build" focused={false} onFill={onFill} fill={{ label: "Open board", icon: Kanban }} />
      <div className="min-h-0 flex-1 overflow-auto">
        <QueryFeedback warnings={board.warnings} error={board.error} />
        {board.unreadable.length > 0 && (
          <details className="px-3 py-2 text-list text-ink-muted">
            <summary className="cursor-pointer">{board.unreadable.length} unreadable</summary>
            <ul className="mt-1 flex flex-col gap-1">
              {board.unreadable.map((p, i) => (
                <li key={`${p.id}:${i}`}>
                  <span className="font-mono text-id">{p.id}</span> {p.message}
                </li>
              ))}
            </ul>
          </details>
        )}
        {board.loading && empty && <p className="p-4 text-list text-ink-faint">Loading…</p>}
        {!board.loading && empty && board.error === null && (
          <p className="p-4 text-list text-ink-faint">No tickets yet</p>
        )}
        {!empty &&
          board.groups.map((g) => {
            const rows = visibleRows(g.placed, open(g.column));
            return (
              <div key={g.column} role="group" aria-label={COLUMN_LABEL[g.column]}>
                <h3
                  className={`flex items-center gap-2 px-3 pb-1 pt-3 text-label font-medium uppercase tracking-[var(--tracking-label)] ${STATUS_INK[g.kind]}`}
                >
                  <StatusIcon kind={g.kind} icon={g.icon} />
                  {COLUMN_LABEL[g.column]}
                  <span className="font-mono text-ink-faint">{g.placed.length}</span>
                </h3>
                {rows.map((r) => {
                  if (r.kind === "more") {
                    return (
                      <button
                        key="more"
                        type="button"
                        onClick={() =>
                          setExpanded({ root, groups: [...expanded.groups, g.column] })
                        }
                        className="w-full px-3 py-1 text-left text-list text-ink-faint outline-none hover:bg-surface-raised focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        {r.count} more
                      </button>
                    );
                  }
                  const { row, ticket: t } = r.item;
                  const building = g.column === "inBuild" && row.phase !== undefined;
                  return (
                    <button
                      key={t.path}
                      type="button"
                      onClick={() => onSelect(t.path)}
                      className="flex w-full flex-col gap-0.5 px-3 py-1.5 text-left outline-none hover:bg-surface-raised focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <span className="flex items-center gap-2 text-list text-ink">
                        <StatusIcon kind={kindOf(row.kind)} icon={row.icon} />
                        <span className="font-mono text-id text-ink-secondary">{t.id}</span>
                        <span className="min-w-0 flex-1 truncate">{t.title}</span>
                        {row.ticket === nextPath && <NextBadge />}
                      </span>
                      <span className="flex flex-wrap items-center gap-2 text-label text-ink-faint">
                        {t.repo !== "" && <span>{t.repo}</span>}
                        <Badges ticket={t} />
                        {building && <span>{row.phase}</span>}
                        {building && row.holdsLock && (
                          <span className="flex items-center gap-0.5" title="Holds the repo lock">
                            <Lock className="size-3" aria-label="repo lock" />
                            {row.buildRepo}
                          </span>
                        )}
                      </span>
                    </button>
                  );
                })}
              </div>
            );
          })}
      </div>
    </section>
  );
}
