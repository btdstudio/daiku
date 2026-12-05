import { PanelLeftOpen } from "lucide-react";

interface Props {
  /** "terminal" or "viewer": names the restore button. */
  pane: "terminal" | "viewer";
  onClick: () => void;
}

/** The 16px stand-in for a collapsed terminal or viewer. One click restores it. */
export function CollapsedHandle({ pane, onClick }: Props) {
  return (
    <button
      type="button"
      aria-label={`Show ${pane}`}
      title={`Show ${pane}`}
      data-collapsed={pane}
      onClick={onClick}
      className="flex h-full w-full items-start justify-center bg-surface-chrome pt-2 text-ink-faint outline-none hover:bg-surface-raised hover:text-ink-muted focus-visible:ring-2 focus-visible:ring-ring"
    >
      <PanelLeftOpen className="size-3" />
    </button>
  );
}
