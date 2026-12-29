import { QueryFeedback } from "@/data/QueryFeedback";
import { type PlanItem, usePlanTab } from "@/plan/usePlanTab";
import { NextBadge, StatusIcon, kindOf } from "@/status/status";

interface Props {
  root: string | null;
  /** A card was chosen: the plan's name. */
  onSelect: (name: string) => void;
  /** The plan's name to carry the Next badge (S-0023). */
  nextPlan?: string | null;
  /** The open plan's name, for its card's mark. */
  openPlan?: string | null;
}

/** The Plan board (design D9): one column per plan phase, each open plan one card in
 *  the column `view` gives it (its current phase, the first when it has none). */
export function PlanBoard({ root, onSelect, nextPlan, openPlan }: Props) {
  const tab = usePlanTab(root);
  const byColumn = new Map<string, PlanItem[]>(tab.phases.map((p) => [p, []]));
  for (const item of tab.plans) byColumn.get(item.row.column)?.push(item);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {/* Capped, so many warnings scroll here instead of pushing the cards out. */}
      <div className="max-h-1/3 shrink-0 overflow-auto">
        <QueryFeedback warnings={tab.warnings} error={tab.error} />
      </div>
      {tab.loading && <p className="p-4 text-list text-ink-faint">Loading…</p>}
      {tab.loaded && tab.plans.length === 0 && (
        <p className="px-3 pt-3 text-list text-ink-faint">No open plans</p>
      )}
      <div
        className="grid min-h-0 flex-1 gap-3 overflow-auto p-3"
        style={{ gridTemplateColumns: `repeat(${tab.phases.length || 1}, minmax(200px, 1fr))` }}
      >
        {tab.phases.map((phase) => {
          const cards = byColumn.get(phase) ?? [];
          return (
            <section key={phase} role="group" aria-label={phase} className="flex min-w-0 flex-col gap-2">
              <h3 className="text-label font-medium uppercase tracking-[var(--tracking-label)] text-ink-muted">
                {phase} <span className="font-mono text-ink-faint">{cards.length}</span>
              </h3>
              {cards.map(({ row, change }) => (
                <button
                  key={row.name}
                  type="button"
                  onClick={() => onSelect(row.name)}
                  aria-current={row.name === openPlan || undefined}
                  className="flex flex-col gap-1 rounded-md border border-line bg-surface-raised p-2 text-left outline-none hover:bg-surface-selected focus-visible:ring-2 focus-visible:ring-ring aria-[current=true]:border-ink-faint aria-[current=true]:bg-surface-selected"
                >
                  <span className="flex items-start gap-2 text-list text-ink">
                    <span className="min-w-0 flex-1 break-words">{row.name}</span>
                    {row.name === nextPlan && <NextBadge />}
                  </span>
                  {change.repos.length > 0 && (
                    <span className="text-label text-ink-faint">{change.repos.join(", ")}</span>
                  )}
                  <span className="flex items-center gap-1.5 text-label text-ink-muted">
                    <StatusIcon kind={kindOf(row.gateKind)} icon={row.icon} />
                    {row.gate}
                  </span>
                  <span className="font-mono text-label text-ink-faint">{change.updatedAt}</span>
                </button>
              ))}
            </section>
          );
        })}
      </div>
    </div>
  );
}
