import { ChevronDown, ChevronRight } from "lucide-react";
import { type ReactNode, useLayoutEffect, useRef, useState } from "react";
import type { Selected } from "@/viewer/selected";

/** Rows an open group shows before its "N more" button. */
export const FOLD_AT = 8;

interface Props<T> {
  label: string;
  icon: ReactNode;
  /** The header's text colour. */
  ink: string;
  items: T[];
  /** One row, with its key. `current` marks the open item's, with `aria-current`. */
  row: (item: T, current: boolean) => ReactNode;
  /** The open item, a new object each time one is opened. */
  selected?: Selected | null;
  isOpen: (item: T) => boolean;
  /** The items have arrived. */
  loaded: boolean;
  collapsed: boolean;
  onToggle: () => void;
  /** Shown when an open group has no items. */
  empty?: ReactNode;
}

/** One group of a list: a header that opens and closes it, and rows folded at `FOLD_AT`.
 *  The open item's row is scrolled into view when it's opened, when the list appears and
 *  when the group is opened, never because the items changed. Whether the fold is open
 *  is local, so the caller's key decides when it folds again. */
export function ListGroup<T>({
  label,
  icon,
  ink,
  items,
  row,
  selected,
  isOpen,
  loaded,
  collapsed,
  onToggle,
  empty,
}: Props<T>) {
  const [expanded, setExpanded] = useState(false);
  // Every group records each opened item, so one that later receives it doesn't scroll.
  const [seen, setSeen] = useState<{
    selected: Selected | null | undefined;
    collapsed: boolean;
  } | null>(null);
  if (loaded && (seen === null || seen.selected !== selected || seen.collapsed !== collapsed)) {
    setSeen({ selected, collapsed });
    if (!collapsed && items.findIndex(isOpen) >= FOLD_AT) setExpanded(true);
  }
  const box = useRef<HTMLDivElement>(null);
  // Before paint, so a list that appears doesn't flash unscrolled.
  useLayoutEffect(() => {
    if (seen) box.current?.querySelector('[aria-current="true"]')?.scrollIntoView({ block: "nearest" });
  }, [seen]);
  const Chevron = collapsed ? ChevronRight : ChevronDown;
  const over = items.length - FOLD_AT;
  return (
    <div ref={box} role="group" aria-label={label}>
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
          {(expanded ? items : items.slice(0, FOLD_AT)).map((i) => row(i, isOpen(i)))}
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
