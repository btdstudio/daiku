import { List } from "lucide-react";
import { PaneHeader } from "@/frame/PaneHeader";
import type { Tab } from "@/frame/viewState";
import type { Selected } from "@/viewer/selected";
import { BuildBoard } from "./BuildBoard";
import { PlanBoard } from "./PlanBoard";

interface Props {
  tab: Tab;
  root: string | null;
  /** A card was chosen: a ticket (by its `TicketView.path`) or a plan (by name). The
   *  caller selects it and leaves Board for List. */
  onCardSelect: (sel: Selected) => void;
  /** The header's "Show list" button: back to the list view. */
  onShowList: () => void;
  /** The marked ticket row's path (Build) and plan name (Plan), for the next marks. */
  nextPath?: string | null;
  nextPlan?: string | null;
  /** The open item, for its card's mark. */
  selected?: Selected | null;
}

/** The board, shown only as a focus; its header's "Show list" icon returns to the list. The tab picks
 *  the board. Choosing a card goes through `onCardSelect`, which opens it in List. */
export function Board({
  tab,
  root,
  onCardSelect,
  onShowList,
  nextPath,
  nextPlan,
  selected,
}: Props) {
  return (
    <section aria-label="Board" className="flex h-full min-w-0 flex-col bg-surface-window">
      <PaneHeader
        title="Board"
        focused={false}
        onFill={onShowList}
        fill={{ label: "Show list", icon: List }}
      />
      {tab === "build" ? (
        <BuildBoard
          root={root}
          nextPath={nextPath}
          openPath={selected?.kind === "ticket" ? selected.key : null}
          onSelect={(key) => onCardSelect({ kind: "ticket", key })}
        />
      ) : (
        <PlanBoard
          root={root}
          nextPlan={nextPlan}
          openPlan={selected?.kind === "plan" ? selected.name : null}
          onSelect={(name) => onCardSelect({ kind: "plan", name })}
        />
      )}
    </section>
  );
}
