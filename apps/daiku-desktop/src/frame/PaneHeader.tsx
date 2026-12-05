import { Maximize2, Minimize2, X, type LucideIcon } from "lucide-react";
import { Button } from "@/components/ui/button";

interface Props {
  title: string;
  /** The pane fills the window, so the button restores the split. */
  focused: boolean;
  onFill: () => void;
  /** Replaces the unfocused fill button's icon, label and tooltip (the lists' "Open board"). */
  fill?: { label: string; icon: LucideIcon };
  /** When set, a close button that closes what the pane shows (the viewer's file). */
  onClose?: () => void;
}

/** 36px: the pane's title and its fill or restore button (D10). Inside a focused
 *  `group/pane` wrapper (Frame), the bottom border turns `prompt` to show focus. */
export function PaneHeader({ title, focused, onFill, fill, onClose }: Props) {
  return (
    <div className="flex h-[36px] shrink-0 items-center justify-between border-b border-line px-3 group-focus/pane:border-b-prompt">
      <h2 className="text-label font-medium uppercase tracking-[var(--tracking-label)] text-ink-muted">
        {title}
      </h2>
      <div className="flex items-center gap-1">
        {onClose && (
          <Button variant="ghost" size="icon-xs" onClick={onClose} aria-label="Close file">
            <X />
          </Button>
        )}
        {focused ? (
          <Button variant="ghost" size="xs" onClick={onFill}>
            <Minimize2 />
            Restore
          </Button>
        ) : fill ? (
          <Button variant="ghost" size="icon-xs" onClick={onFill} aria-label={fill.label} title={fill.label}>
            <fill.icon />
          </Button>
        ) : (
          <Button variant="ghost" size="icon-xs" onClick={onFill} aria-label={`Fill window with ${title}`}>
            <Maximize2 />
          </Button>
        )}
      </div>
    </div>
  );
}
