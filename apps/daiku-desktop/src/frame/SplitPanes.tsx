import { type ReactNode, useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useGroupRef, usePanelRef } from "react-resizable-panels";
import {
  ResizableGroup,
  ResizableHandle,
  ResizablePanel,
} from "@/components/ui/resizable";
import { CollapsedHandle } from "./CollapsedHandle";
import { ListRail, type RailGroup } from "./ListRail";
import {
  COLLAPSED,
  MIN,
  type PaneId,
  type Panes,
  type SplitFold,
  canCollapse,
  layoutFor,
  movedWidths,
  stepFor,
  toPercent,
} from "./panes";
import type { Action, Tab } from "./viewState";

/** The rail's width: the group is the window minus it (and the list strip in folded). */
const RAIL = 52;

interface Props {
  fold: SplitFold;
  panes: Panes;
  dispatch: (a: Action) => void;
  /** The three panes' content. A collapsed pane renders its handle instead. */
  terminal: ReactNode;
  viewer: ReactNode;
  list: ReactNode;
  /** For the folded list strip. */
  tab: Tab;
  counts?: Record<string, number>;
  /** The Build tab's rail groups, from `view`. */
  buildGroups?: RailGroup[];
  nextGroup?: string;
  /** Opens Board; shown as a button on the list rail. */
  onBoard?: () => void;
}

type Layout = Record<string, number>;

/** The group's width before it is measured: the window minus the fixed columns. */
function guessWidth(fold: SplitFold): number {
  return Math.max(0, window.innerWidth - RAIL - (fold === "folded" ? COLLAPSED.list : 0));
}

/** The split body (S-0028): terminal, viewer and, when wide, the list, with seams. The
 *  caller keys it by fold, so each fold mounts with its own layout. Sizes come from
 *  `panes.ts`; the library only tracks the drag. Folded keeps the list as the 52px
 *  strip outside the group. */
export function SplitPanes({
  fold,
  panes,
  dispatch,
  terminal,
  viewer,
  list,
  tab,
  counts,
  buildGroups,
  nextGroup,
  onBoard,
}: Props) {
  const wide = fold === "wide";
  const groupRef = useGroupRef();
  const terminalRef = usePanelRef();
  const viewerRef = usePanelRef();
  const listRef = usePanelRef();
  const groupEl = useRef<HTMLDivElement | null>(null);
  const width = useRef(guessWidth(fold));
  const last = useRef<Layout | undefined>(undefined);
  const panesRef = useRef(panes);
  useLayoutEffect(() => {
    panesRef.current = panes;
  }, [panes]);

  // Mount layout: the saved widths, clamped. Not user input, so never saved.
  const [initial] = useState(() =>
    toPercent({ ...layoutFor(fold, panes, guessWidth(fold)) }, guessWidth(fold)),
  );

  // The group's width changed: lay out again from the saved widths (D2). At most once a
  // frame, and not mid-drag.
  useEffect(() => {
    const el = groupEl.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    let frame = 0;
    const apply = () => {
      frame = 0;
      const w = el.offsetWidth;
      if (w <= 0 || w === width.current) return;
      // The library marks a drag, and its first frames, with data-resizing: wait it out.
      if (el.hasAttribute("data-resizing")) {
        frame = requestAnimationFrame(apply);
        return;
      }
      width.current = w;
      groupRef.current?.setLayout(toPercent({ ...layoutFor(fold, panesRef.current, w) }, w));
    };
    const ro = new ResizeObserver(() => {
      if (frame === 0) frame = requestAnimationFrame(apply);
    });
    ro.observe(el);
    return () => {
      ro.disconnect();
      if (frame !== 0) cancelAnimationFrame(frame);
    };
  }, [fold, groupRef]);

  const panel = useCallback(
    (id: PaneId) => ({ terminal: terminalRef, viewer: viewerRef, list: listRef })[id].current,
    [terminalRef, viewerRef, listRef],
  );
  const measured = useCallback(() => {
    const w = groupEl.current?.offsetWidth ?? 0;
    return w > 0 ? w : width.current;
  }, []);

  // The library collapsed or expanded a panel: mirror it in view state. flushSync, so
  // the content swaps before paint (the terminal slot unmounts at once).
  const syncCollapsed = useCallback(
    (id: PaneId) => {
      const h = panel(id);
      if (!h) return;
      const now = h.isCollapsed();
      if (now === panesRef.current[id].collapsed) return;
      flushSync(() => dispatch({ type: "paneCollapsed", pane: id, collapsed: now }));
    },
    [panel, dispatch],
  );

  const save = useCallback(
    (moved: { terminal?: number; list?: number }) => {
      if (moved.terminal !== undefined)
        dispatch({ type: "paneWidth", pane: "terminal", width: moved.terminal });
      if (moved.list !== undefined) dispatch({ type: "paneWidth", pane: "list", width: moved.list });
    },
    [dispatch],
  );

  // Saved on release or key, never per frame (D6).
  const onLayoutChanged = useCallback(
    (layout: Layout, meta: { isUserInteraction: boolean }) => {
      const before = last.current;
      last.current = layout;
      if (!meta.isUserInteraction) return;
      save(movedWidths(before, layout, measured()));
    },
    [save, measured],
  );

  // Arrow keys on a seam: 16px, 64px with Shift (D8). The seam's fixed pane moves.
  const seamKey = useCallback(
    (seam: "terminal" | "list", e: KeyboardEvent) => {
      const step = stepFor(e.key, e.shiftKey);
      if (step === 0 || e.ctrlKey || e.metaKey || e.altKey) return;
      const h = panel(seam);
      const g = groupRef.current;
      if (!h || !g || h.isCollapsed()) return;
      e.preventDefault();
      const before = g.getLayout();
      const w = measured();
      const cur = ((before[seam] ?? 0) / 100) * w;
      h.resize(Math.round(seam === "terminal" ? cur + step : cur - step));
      const after = g.getLayout();
      last.current = after;
      save(movedWidths(before, after, w));
    },
    [panel, groupRef, measured, save],
  );
  const onTerminalKey = useCallback((e: KeyboardEvent) => seamKey("terminal", e), [seamKey]);
  const onListKey = useCallback((e: KeyboardEvent) => seamKey("list", e), [seamKey]);

  // The whole layout from `panes.ts`, so the neighbours are the ones it names.
  const restore = useCallback(
    (id: PaneId) => {
      const g = groupRef.current;
      if (!g) return;
      const w = measured();
      const p = panesRef.current;
      const open: Panes = {
        ...p,
        terminal: { ...p.terminal, collapsed: id === "terminal" ? false : p.terminal.collapsed },
        list: { ...p.list, collapsed: id === "list" ? false : p.list.collapsed },
        viewer: { collapsed: id === "viewer" ? false : p.viewer.collapsed },
      };
      g.setLayout(toPercent({ ...layoutFor(fold, open, w) }, w));
    },
    [groupRef, measured, fold],
  );

  const terminalKeys = useSeamKeys(onTerminalKey);
  const listKeys = useSeamKeys(onListKey);

  const group = (
    <ResizableGroup
      id={`split-${fold}`}
      elementRef={groupEl}
      groupRef={groupRef}
      defaultLayout={initial}
      onLayoutChanged={onLayoutChanged}
    >
      <ResizablePanel
        id="terminal"
        panelRef={terminalRef}
        minSize={MIN.terminal}
        collapsible={canCollapse("terminal", panes)}
        collapsedSize={COLLAPSED.terminal}
        collapsedThreshold={0}
        onResize={() => syncCollapsed("terminal")}
      >
        {panes.terminal.collapsed ? (
          <CollapsedHandle pane="terminal" onClick={() => restore("terminal")} />
        ) : (
          terminal
        )}
      </ResizablePanel>
      <ResizableHandle
        id="seam-terminal"
        aria-label="Resize terminal and viewer"
        disableDoubleClick
        elementRef={terminalKeys}
      />
      <ResizablePanel
        id="viewer"
        panelRef={viewerRef}
        minSize={MIN.viewer}
        collapsible={canCollapse("viewer", panes)}
        collapsedSize={COLLAPSED.viewer}
        collapsedThreshold={0}
        onResize={() => syncCollapsed("viewer")}
      >
        {panes.viewer.collapsed ? (
          <CollapsedHandle pane="viewer" onClick={() => restore("viewer")} />
        ) : (
          viewer
        )}
      </ResizablePanel>
      {wide && (
        <>
          <ResizableHandle
            id="seam-list"
            aria-label="Resize viewer and list"
            disableDoubleClick
            elementRef={listKeys}
          />
          <ResizablePanel
            id="list"
            panelRef={listRef}
            minSize={MIN.list}
            collapsible
            collapsedSize={COLLAPSED.list}
            collapsedThreshold={0}
            onResize={() => syncCollapsed("list")}
          >
            {panes.list.collapsed ? (
              <ListRail
                tab={tab}
                counts={counts}
                buildGroups={buildGroups}
                nextGroup={nextGroup}
                onExpand={() => restore("list")}
                onBoard={onBoard}
              >
                {null}
              </ListRail>
            ) : (
              list
            )}
          </ResizablePanel>
        </>
      )}
    </ResizableGroup>
  );

  if (wide) return <div className="h-full min-h-0 min-w-0">{group}</div>;
  return (
    <div className="flex h-full min-h-0 min-w-0">
      <div className="h-full min-h-0 min-w-0 flex-1">{group}</div>
      <div className="h-full shrink-0">
        <ListRail
          tab={tab}
          counts={counts}
          buildGroups={buildGroups}
          nextGroup={nextGroup}
          onBoard={onBoard}
        >
          {list}
        </ListRail>
      </div>
    </div>
  );
}

/** A ref callback that adds a capture-phase keydown listener to a separator, so our arrow
 *  steps run before the library's 5% ones (it returns early on `defaultPrevented`). */
export function useSeamKeys(handler: (e: KeyboardEvent) => void) {
  const latest = useRef(handler);
  useLayoutEffect(() => {
    latest.current = handler;
  });
  return useCallback((el: HTMLDivElement | null) => {
    if (!el) return;
    const on = (e: KeyboardEvent) => latest.current(e);
    el.addEventListener("keydown", on, true);
    return () => el.removeEventListener("keydown", on, true);
  }, []);
}
