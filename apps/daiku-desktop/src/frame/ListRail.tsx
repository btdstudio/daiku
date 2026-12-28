import { BookOpen, Kanban, Lightbulb, List, Scale, type LucideIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import type { Tab } from "./viewState";

/** One rail group: its count's key, its title and its icon. */
export interface RailGroup {
  key: string;
  label: string;
  icon: LucideIcon;
}

/** The Plan tab's groups; the Build tab's come from `view` (`buildGroups`). */
const PLAN_GROUPS: RailGroup[] = [
  { key: "Plans", label: "Plans", icon: List },
  { key: "Ideas", label: "Ideas", icon: Lightbulb },
  { key: "ADRs", label: "ADRs", icon: Scale },
  { key: "References", label: "References", icon: BookOpen },
];
const NO_GROUPS: RailGroup[] = [];

interface Props {
  tab: Tab;
  /** Each group's whole size, keyed by group name; a missing count shows 0. */
  counts?: Record<string, number>;
  /** The Build tab's groups, from `view`; none until it has loaded. */
  buildGroups?: RailGroup[];
  /** The group whose count is amber: the one holding the next mark (S-0023 D9). */
  nextGroup?: string;
  /** The tab's list, shown in the overlay. */
  children: ReactNode;
  /** Wide layout only: restores the collapsed list instead of opening the overlay. */
  onExpand?: () => void;
  /** Shows an "Open board" icon button at the bottom of the rail. */
  onBoard?: () => void;
}

/** The folded list (D9, D15): 52px, each group's icon with a count (Build's and
 *  Plan's from their lists). Clicking opens the list as a 340px overlay over the viewer's
 *  right edge; Escape or a click outside closes it. Local state, not view state. */
export function ListRail({
  tab,
  counts,
  buildGroups = NO_GROUPS,
  nextGroup,
  children,
  onExpand,
  onBoard,
}: Props) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    const onDown = (e: PointerEvent) => {
      if (root.current && !root.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onDown);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onDown);
    };
  }, [open]);

  return (
    <div ref={root} className="relative flex h-full w-[52px] flex-col border-l border-line bg-surface-chrome">
      <button
        type="button"
        aria-label={onExpand ? "Expand list" : open ? "Close list" : "Open list"}
        aria-expanded={onExpand ? undefined : open}
        onClick={onExpand ?? (() => setOpen((o) => !o))}
        className="flex w-full flex-1 flex-col items-center gap-3 py-3 outline-none hover:bg-surface-raised focus-visible:ring-2 focus-visible:ring-ring"
      >
        {(tab === "build" ? buildGroups : PLAN_GROUPS).map(({ key, label, icon: Icon }) => (
          <span
            key={key}
            title={label}
            className="flex flex-col items-center gap-0.5 text-ink-faint"
          >
            <Icon className="size-4" />
            <span
              className={`font-mono text-label ${key === nextGroup ? "text-attention-ink" : ""}`}
            >
              {counts?.[key] ?? 0}
            </span>
          </span>
        ))}
      </button>
      {onBoard && (
        <button
          type="button"
          aria-label="Open board"
          title="Open board"
          onClick={onBoard}
          className="flex h-10 w-full shrink-0 items-center justify-center text-ink-faint outline-none hover:bg-surface-raised focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Kanban className="size-4" />
        </button>
      )}
      {open && !onExpand && (
        <div className="absolute inset-y-0 right-[52px] z-10 w-[340px] border-l border-line bg-surface-chrome">
          {children}
        </div>
      )}
    </div>
  );
}
