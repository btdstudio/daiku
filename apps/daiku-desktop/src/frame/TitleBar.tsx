import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import type { Tab } from "./viewState";

interface Props {
  tab: Tab;
  onTab: (tab: Tab) => void;
}

/** 44px, and it is the window's title bar: the native one is hidden (the Wails
 *  window, `MacTitleBarHidden`) and the traffic lights sit in the left padding. The Plan/Build switch
 *  sits in the middle of a 1fr auto 1fr grid, so it is centred in the window at
 *  every width (R8, R14). The empty third cell keeps it centred. */
export function TitleBar({ tab, onTab }: Props) {
  return (
    <header
      className="grid [--wails-draggable:drag] h-[44px] shrink-0 grid-cols-[1fr_auto_1fr] items-center border-b border-line bg-surface-chrome pr-3 pl-[88px]"
    >
      <span className="text-body [--wails-draggable:drag] font-semibold text-ink">
        daiku
      </span>
      <ToggleGroup
        className="[--wails-draggable:no-drag]"
        type="single"
        size="sm"
        spacing={0}
        value={tab}
        onValueChange={(v) => v && onTab(v as Tab)}
        aria-label="Plan or Build"
      >
        <ToggleGroupItem value="plan" className="text-list">
          Plan
        </ToggleGroupItem>
        <ToggleGroupItem value="build" className="text-list">
          Build
        </ToggleGroupItem>
      </ToggleGroup>
      <span className="[--wails-draggable:drag]" aria-hidden />
    </header>
  );
}
