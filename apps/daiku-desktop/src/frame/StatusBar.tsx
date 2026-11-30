import { QueryFeedback } from "@/data/QueryFeedback";
import type { Fold } from "./fold";
import type { Tab } from "./viewState";

interface Props {
  fold: Fold;
  /** The selected workspace's `WorkspaceRef.name`, safe to show. */
  name: string | null;
  tab: Tab;
  /** The active change's name and phase, as the envelope delivers them. */
  active?: { name: string; phase: string } | null;
  /** Core's warnings, status first then the nudge's queries (`S-0019`), as text. */
  warnings?: string[];
  /** The latest `next` read failure, shown beside the nudge as text. */
  error?: unknown;
  /** The nudge's text, or null for none. Rendered as text, never HTML. */
  nudge: string | null;
  /** Makes the nudge a button; without it the text is shown but not clickable. */
  onNudge?: () => void;
}

const NUDGE = "min-w-0 max-w-full shrink-0 truncate whitespace-nowrap text-attention-ink";

/** 30px, left-aligned: the workspace, the tab (wide only, D14) and the active change
 *  with its phase; then, after a `·`, the nudge (S-0023) and the warnings or failure
 *  (S-0019). The location takes at most half the bar, and the nudge keeps its width
 *  before the warnings get any, so neither can push it out. */
export function StatusBar({ fold, name, tab, active, warnings = [], error, nudge, onNudge }: Props) {
  const hasMore = warnings.length > 0 || error != null || nudge !== null;
  return (
    <footer className="flex h-[30px] shrink-0 items-center gap-2 overflow-hidden border-t border-line bg-surface-chrome px-3 text-label text-ink-muted">
      <span className="min-w-0 max-w-1/2 shrink-0 truncate">
        {name && <span className="font-mono text-ink-secondary">{name}</span>}
        {name && fold === "wide" && <span> · {tab === "plan" ? "Plan" : "Build"}</span>}
        {name && active && (
          <span data-slot="active">
            {" · "}
            <span className="font-mono text-ink-secondary">{active.name}</span>{" "}
            <span className="text-ink-muted">{active.phase}</span>
          </span>
        )}
      </span>
      {hasMore && (
        <>
          {name && (
            <span aria-hidden="true" data-slot="separator" className="shrink-0">
              ·
            </span>
          )}
          <span className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
            {nudge !== null &&
              (onNudge ? (
                <button
                  type="button"
                  data-slot="nudge"
                  title={nudge}
                  onClick={onNudge}
                  className={`${NUDGE} cursor-pointer text-left outline-none hover:underline focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring`}
                >
                  {nudge}
                </button>
              ) : (
                <span data-slot="nudge" title={nudge} className={NUDGE}>
                  {nudge}
                </span>
              ))}
            <QueryFeedback inline warnings={warnings} error={error} />
          </span>
        </>
      )}
    </footer>
  );
}
