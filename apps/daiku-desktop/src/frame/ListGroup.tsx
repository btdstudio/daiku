import { ChevronDown, ChevronRight } from "lucide-react";
import { type ReactNode, useState } from "react";

/** Rows an open group shows before its "N more" button. */
export const FOLD_AT = 8;

interface Props<T> {
  label: string;
  icon: ReactNode;
  /** The header's text colour. */
  ink: string;
  items: T[];
  /** One row, with its key. */
  row: (item: T) => ReactNode;
  collapsed: boolean;
  onToggle: () => void;
  /** Shown when an open group has no items. */
  empty?: ReactNode;
}

/** One group of a list: a header that opens and closes it, and rows folded at `FOLD_AT`.
 *  Whether the fold is open is local, so the caller's key decides when it folds again. */
export function ListGroup<T>({ label, icon, ink, items, row, collapsed, onToggle, empty }: Props<T>) {
  const [expanded, setExpanded] = useState(false);
  const Chevron = collapsed ? ChevronRight : ChevronDown;
  const over = items.length - FOLD_AT;
  return (
    <div role="group" aria-label={label}>
      <h3 className={`text-label font-medium ${ink}`}>
        <button
          type="button"
          aria-expanded={!collapsed}
          onClick={onToggle}
          className="flex w-full items-center gap-2 px-3 pb-1 pt-3 text-left uppercase tracking-[var(--tracking-label)] outline-none hover:bg-surface-raised focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Chevron aria-hidden className="size-3.5 shrink-0" />
          {icon}
          {/* The space keeps the count apart in the button's name. */}
          {label}{" "}
          <span className="font-mono text-ink-faint">{items.length}</span>
        </button>
      </h3>
      {!collapsed && (
        <>
          {items.length === 0 && empty}
          {(expanded ? items : items.slice(0, FOLD_AT)).map(row)}
          {/* One button both ways, so keyboard focus stays on it. */}
          {over > 0 && (
            <button
              type="button"
              onClick={() => setExpanded((e) => !e)}
              className="w-full px-3 py-1 text-left text-list text-ink-faint outline-none hover:bg-surface-raised focus-visible:ring-2 focus-visible:ring-ring"
            >
              {expanded ? "Show fewer" : `${over} more`}
            </button>
          )}
        </>
      )}
    </div>
  );
}
