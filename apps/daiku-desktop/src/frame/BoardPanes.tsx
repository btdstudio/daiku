import { type ReactNode, useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useGroupRef, usePanelRef } from "react-resizable-panels";
import { ResizableGroup, ResizableHandle, ResizablePanel } from "@/components/ui/resizable";
import { CollapsedHandle } from "./CollapsedHandle";
import {
  COLLAPSED,
  MIN,
  type Panes,
  type SplitFold,
  boardLayout,
  stepFor,
  toPercent,
} from "./panes";
import { useSeamKeys } from "./SplitPanes";
import type { Action } from "./viewState";

interface Props {
  fold: SplitFold;
  /** Board's own terminal state. This is the only pane state it reads or writes. */
  board: Panes["board"];
  dispatch: (a: Action) => void;
  terminal: ReactNode;
  /** The board, in the remainder. */
  content: ReactNode;
}

type Layout = Record<string, number>;

/** The group's width before it is measured: the window minus the workspaces rail. No list
 *  strip in either fold. */
function guessWidth(): number {
  return Math.max(0, window.innerWidth - 52);
}

/** Board's body in the wide and folded folds (N-0049): the terminal (open, or its 16px
 *  strip) beside the board. It saves only to `panes.board`, so List's terminal is never
 *  touched. The caller keys it by fold. */
export function BoardPanes({ fold, board, dispatch, terminal, content }: Props) {
  const groupRef = useGroupRef();
  const terminalRef = usePanelRef();
  const groupEl = useRef<HTMLDivElement | null>(null);
  const width = useRef(guessWidth());
  const last = useRef<Layout | undefined>(undefined);
  const boardRef = useRef(board);
  useLayoutEffect(() => {
    boardRef.current = board;
  }, [board]);

  // Mount layout from the saved width, clamped. Not user input, so never saved.
  const [initial] = useState(() => toPercent({ ...boardLayout(fold, board, guessWidth()) }, guessWidth()));

  const measured = useCallback(() => {
    const w = groupEl.current?.offsetWidth ?? 0;
    return w > 0 ? w : width.current;
  }, []);

  // The group's width changed: lay out again, at most once a frame and not mid-drag.
  useEffect(() => {
    const el = groupEl.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    let frame = 0;
    const apply = () => {
      frame = 0;
      const w = el.offsetWidth;
      if (w <= 0 || w === width.current) return;
      if (el.hasAttribute("data-resizing")) {
        frame = requestAnimationFrame(apply);
        return;
      }
      width.current = w;
      groupRef.current?.setLayout(toPercent({ ...boardLayout(fold, boardRef.current, w) }, w));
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

  // The library collapsed or expanded the panel: mirror it. flushSync, so the content
  // swaps before paint.
  const syncCollapsed = useCallback(() => {
    const h = terminalRef.current;
    if (!h) return;
    const now = h.isCollapsed();
    if (now === boardRef.current.collapsed) return;
    flushSync(() => dispatch({ type: "paneCollapsed", pane: "board", collapsed: now }));
  }, [terminalRef, dispatch]);

  const restore = useCallback(() => {
    const g = groupRef.current;
    if (!g) return;
    const w = measured();
    g.setLayout(toPercent({ ...boardLayout(fold, { ...boardRef.current, collapsed: false }, w) }, w));
  }, [groupRef, measured, fold]);

  // Opened from outside (Cmd+`): follow it. Never dispatches, so it can't loop.
  useEffect(() => {
    if (!board.collapsed && terminalRef.current?.isCollapsed()) restore();
  }, [board.collapsed, terminalRef, restore]);

  // The terminal's width when it was moved to an expanded size the board leaves room for.
  const moved = useCallback(
    (before: Layout | undefined, after: Layout, w: number): number | undefined => {
      const pct = after.terminal;
      if (pct === undefined) return undefined;
      const boardPx = ((after.board ?? Infinity) / 100) * w;
      if (Math.round(boardPx) < MIN.board) return undefined;
      const px = (pct / 100) * w;
      if (Math.round(px) < MIN.terminal) return undefined;
      const prev = before?.terminal;
      if (prev !== undefined && Math.abs((prev / 100) * w - px) < 0.5) return undefined;
      return Math.round(px);
    },
    [],
  );

  // Saved on release or key, never per frame.
  const onLayoutChanged = useCallback(
    (layout: Layout, meta: { isUserInteraction: boolean }) => {
      const before = last.current;
      last.current = layout;
      if (!meta.isUserInteraction) return;
      const px = moved(before, layout, measured());
      if (px !== undefined) dispatch({ type: "paneWidth", pane: "board", width: px });
    },
    [moved, measured, dispatch],
  );

  // Arrow keys on the seam: 16px, 64px with Shift.
  const onSeamKey = useCallback(
    (e: KeyboardEvent) => {
      const step = stepFor(e.key, e.shiftKey);
      if (step === 0 || e.ctrlKey || e.metaKey || e.altKey) return;
      const h = terminalRef.current;
      const g = groupRef.current;
      if (!h || !g || h.isCollapsed()) return;
      e.preventDefault();
      const before = g.getLayout();
      const w = measured();
      h.resize(Math.round(((before.terminal ?? 0) / 100) * w + step));
      const after = g.getLayout();
      last.current = after;
      const px = moved(before, after, w);
      if (px !== undefined) dispatch({ type: "paneWidth", pane: "board", width: px });
    },
    [terminalRef, groupRef, measured, moved, dispatch],
  );
  const seamKeys = useSeamKeys(onSeamKey);

  return (
    <div className="h-full min-h-0 min-w-0">
      <ResizableGroup
        id={`board-${fold}`}
        elementRef={groupEl}
        groupRef={groupRef}
        defaultLayout={initial}
        onLayoutChanged={onLayoutChanged}
      >
        <ResizablePanel
          id="terminal"
          panelRef={terminalRef}
          minSize={MIN.terminal}
          collapsible
          collapsedSize={COLLAPSED.terminal}
          collapsedThreshold={0}
          onResize={syncCollapsed}
        >
          {board.collapsed ? <CollapsedHandle pane="terminal" onClick={restore} /> : terminal}
        </ResizablePanel>
        <ResizableHandle
          id="seam-board"
          aria-label="Resize terminal and board"
          disableDoubleClick
          elementRef={seamKeys}
        />
        <ResizablePanel id="board" minSize={MIN.board}>
          {content}
        </ResizablePanel>
      </ResizableGroup>
    </div>
  );
}
