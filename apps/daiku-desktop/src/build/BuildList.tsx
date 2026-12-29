import { Kanban, Lock } from "lucide-react";
import { QueryFeedback } from "@/data/QueryFeedback";
import { ListGroup } from "@/frame/ListGroup";
import { PaneHeader } from "@/frame/PaneHeader";
import { NextBadge, STATUS_INK, StatusIcon, kindOf } from "@/status/status";
import type { Selected } from "@/viewer/selected";
import { Badges } from "./Badges";
import { COLUMN_LABEL } from "./groups";
import { useBuildBoard } from "./useBuildBoard";

interface Props {
  root: string | null;
  onFill: () => void;
  /** A ticket was chosen: its `TicketView.path`, used only as a key. */
  onSelect: (path: string) => void;
  /** The path of the ticket row to carry the Next badge (S-0023). */
  nextPath?: string | null;
  /** The open item, for its row's mark. */
  selected?: Selected | null;
  /** The closed groups' names. */
  collapsed: string[];
  onToggleGroup: (name: string) => void;
}

/** The Build tab's list (design D7): four groups with status marks, from
 *  `useBuildBoard`. */
export function BuildList({ root, onFill, onSelect, nextPath, selected, collapsed, onToggleGroup }: Props) {
  const board = useBuildBoard(root);
  const openKey = selected?.kind === "ticket" ? selected.key : null;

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
          board.groups.map((g) => (
            <ListGroup
              // The root folds the group again in another workspace.
              key={`${root}:${g.column}`}
              label={COLUMN_LABEL[g.column]}
              icon={<StatusIcon kind={g.kind} icon={g.icon} />}
              ink={STATUS_INK[g.kind]}
              items={g.placed}
              selected={selected}
              isOpen={({ ticket: t }) => t.path === openKey}
              loaded={!board.loading}
              collapsed={collapsed.includes(g.column)}
              onToggle={() => onToggleGroup(g.column)}
              row={({ row, ticket: t }, current) => {
                const building = g.column === "inBuild" && row.phase !== undefined;
                return (
                  <button
                    key={t.path}
                    type="button"
                    onClick={() => onSelect(t.path)}
                    aria-current={current || undefined}
                    className="flex w-full flex-col gap-0.5 px-3 py-1.5 text-left outline-none hover:bg-surface-raised focus-visible:ring-2 focus-visible:ring-ring aria-[current=true]:bg-surface-selected"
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
              }}
            />
          ))}
      </div>
    </section>
  );
}
