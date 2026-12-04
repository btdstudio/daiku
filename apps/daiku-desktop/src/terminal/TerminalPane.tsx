import { PaneHeader } from "@/frame/PaneHeader";
import { TerminalSlot } from "./TerminalSlot";

interface Props {
  focused: boolean;
  onFill: () => void;
}

/** The terminal's pane: a header, then the slot filling the rest. */
export function TerminalPane({ focused, onFill }: Props) {
  return (
    <section
      aria-label="Terminal"
      className="flex h-full min-h-0 min-w-0 flex-col bg-surface-terminal"
    >
      <PaneHeader title="Terminal" focused={focused} onFill={onFill} />
      <TerminalSlot />
    </section>
  );
}
