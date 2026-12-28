import { BookOpen, Kanban, Lightbulb, List, Scale, type LucideIcon } from "lucide-react";
import type { ReactNode } from "react";
import { QueryFeedback } from "@/data/QueryFeedback";
import { ListGroup } from "@/frame/ListGroup";
import { PaneHeader } from "@/frame/PaneHeader";
import { NextBadge, StatusIcon, kindOf } from "@/status/status";
import type { Selected } from "@/viewer/selected";
import { usePlanTab } from "./usePlanTab";

interface Props {
  root: string | null;
  onFill: () => void;
  onSelect: (sel: Selected) => void;
  /** The plan's name to carry the Next badge (S-0023). */
  nextPlan?: string | null;
  /** The closed groups' names. */
  collapsed: string[];
  onToggleGroup: (name: string) => void;
}

type GroupName = "Plans" | "Ideas" | "ADRs";

const rowClass =
  "flex w-full flex-col gap-0.5 px-3 py-1.5 text-left outline-none hover:bg-surface-raised focus-visible:ring-2 focus-visible:ring-ring";

const headingClass =
  "flex items-center gap-2 px-3 pb-1 pt-3 text-label font-medium uppercase tracking-[var(--tracking-label)] text-ink-muted";

/** The Plan tab's list (design D8): Plans, Ideas, ADRs and a References heading,
 *  each with its icon and count. */
export function PlanList({ root, onFill, onSelect, nextPlan, collapsed, onToggleGroup }: Props) {
  const tab = usePlanTab(root);

  function group<T>(
    name: GroupName,
    Icon: LucideIcon,
    items: T[],
    key: (i: T) => string,
    row: (i: T) => ReactNode,
  ) {
    return (
      <ListGroup
        // The root folds the group again in another workspace.
        key={`${root}:${name}`}
        label={name}
        icon={<Icon className="size-3.5" />}
        ink="text-ink-muted"
        items={items}
        row={(i) => <div key={key(i)}>{row(i)}</div>}
        collapsed={collapsed.includes(name)}
        onToggle={() => onToggleGroup(name)}
        empty={!tab.loading && <p className="px-3 py-1 text-list text-ink-faint">Nothing here yet</p>}
      />
    );
  }

  return (
    <section aria-label="Plan list" className="flex h-full min-w-0 flex-col bg-surface-chrome">
      <PaneHeader title="Plan" focused={false} onFill={onFill} fill={{ label: "Open board", icon: Kanban }} />
      <div className="min-h-0 flex-1 overflow-auto">
        <QueryFeedback warnings={tab.warnings} error={tab.error} />
        {tab.loading && <p className="p-4 text-list text-ink-faint">Loading…</p>}
        {group(
          "Plans",
          List,
          tab.plans,
          (p) => p.row.name,
          ({ row }) => (
            <button
              type="button"
              onClick={() => onSelect({ kind: "plan", name: row.name })}
              className={rowClass}
            >
              <span className="flex items-center gap-2 text-list text-ink">
                <StatusIcon kind={kindOf(row.gateKind)} icon={row.icon} />
                <span className="min-w-0 flex-1 truncate">{row.name}</span>
                {row.name === nextPlan && <NextBadge />}
              </span>
              <span className="text-label text-ink-faint">
                {row.phase} · {row.gate}
              </span>
            </button>
          ),
        )}
        {group(
          "Ideas",
          Lightbulb,
          tab.ideas,
          (i) => String(i.id),
          (i) => {
            const muted = i.status === "parked" || i.status === "dropped";
            return (
              <button type="button" onClick={() => onSelect({ kind: "idea", id: i.id })} className={rowClass}>
                <span
                  className={`flex items-baseline gap-2 text-list ${muted ? "text-ink-faint" : "text-ink"}`}
                >
                  <span className="font-mono text-id text-ink-secondary">{i.id}</span>
                  <span className="min-w-0 flex-1 truncate">{i.title}</span>
                </span>
                <span className="text-label text-ink-faint">{i.status}</span>
              </button>
            );
          },
        )}
        {group(
          "ADRs",
          Scale,
          tab.adrs,
          (a) => String(a.number),
          (a) => (
            <button type="button" onClick={() => onSelect({ kind: "adr", number: a.number })} className={rowClass}>
              <span className="flex items-baseline gap-2 text-list text-ink">
                <span className="font-mono text-id text-ink-secondary">
                  {String(a.number).padStart(4, "0")}
                </span>
                <span className="min-w-0 flex-1 truncate">{a.title}</span>
              </span>
              <span className="text-label text-ink-faint">{a.status}</span>
            </button>
          ),
        )}
        <h3 className={headingClass}>
          <BookOpen className="size-3.5" />
          References · later
        </h3>
      </div>
    </section>
  );
}
