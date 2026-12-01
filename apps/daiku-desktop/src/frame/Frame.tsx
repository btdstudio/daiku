import { type ReactNode, useRef, useState } from "react";
import { Board } from "@/board/Board";
import { BuildList } from "@/build/BuildList";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { TooltipProvider } from "@/components/ui/tooltip";
import { useStatus } from "@/data/hooks";
import { useLiveUpdates } from "@/data/live";
import { useBuildBoard } from "@/build/useBuildBoard";
import { TerminalHost } from "@/terminal/TerminalHost";
import { PlanList } from "@/plan/PlanList";
import { usePlanTab } from "@/plan/usePlanTab";
import type { Selected } from "@/viewer/selected";
import { Viewer } from "@/viewer/Viewer";
import { gridColumns, useFold } from "./fold";
import { LaunchScreen } from "./LaunchScreen";
import { ListRail } from "./ListRail";
import { NotWorkspace } from "./NotWorkspace";
import { useNudge } from "./useNudge";
import { StatusBar } from "./StatusBar";
import { TitleBar } from "./TitleBar";
import type { Action, FrameState, Pane, WorkspaceRef } from "./viewState";
import { WorkspacesRail } from "./WorkspacesRail";

interface Props {
  state: FrameState;
  dispatch: (a: Action) => void;
}

/** Shared, so a status bar without warnings doesn't allocate one each render. */
const NO_WARNINGS: string[] = [];

/** The window: title bar, workspaces rail, the panes for the fold and focus, and the
 *  status bar. No terminal column (R10). */
export function Frame({ state, dispatch }: Props) {
  const fold = useFold();
  const { view, refs, notWorkspace } = state;
  // One watcher per open workspace (`S-0019`): the hook sends the whole open set and
  // the backend reconciles. No watcher state enters view state.
  useLiveUpdates(view.open);

  const refOf = (root: string): WorkspaceRef | undefined => refs[root];
  const open = view.open.map(refOf).filter((r): r is WorkspaceRef => r !== undefined);
  const recents = view.recents.map(refOf).filter((r): r is WorkspaceRef => r !== undefined);
  const selected = view.selected ? (refOf(view.selected) ?? null) : null;

  const setFocus = (focus: typeof view.focus) => dispatch({ type: "focus", focus });
  const toBoard = () => setFocus("board");
  const toSplit = () => setFocus("split");
  const message = notWorkspace ? <NotWorkspace folder={notWorkspace} /> : null;

  const root = selected?.root ?? null;
  // The open ticket, plan, idea or ADR: not view state. Selecting another workspace closes it,
  // so coming back shows the list again (reset during render, React's pattern for
  // state that follows a prop).
  const [opened, setOpened] = useState<{ root: string | null; sel: Selected | null }>({
    root,
    sel: null,
  });
  if (opened.root !== root) setOpened({ root, sel: null });
  const sel = opened.root === root ? opened.sel : null;
  const select = (next: Selected) => setOpened({ root, sel: next });
  // Only the current tab's queries run for the rail's counts.
  const buildCounts = useBuildBoard(view.tab === "build" ? root : null).counts;
  const planCounts = usePlanTab(view.tab === "plan" ? root : null).counts;
  const counts = view.tab === "build" ? buildCounts : planCounts;

  // The nudge (S-0023): the status bar's text, the marks and the click.
  const nudge = useNudge(root, fold);
  const status = useStatus(root);
  const active = status.data?.active?.change;
  // The status bar's feedback (`S-0019`): status's warnings, then the nudge's `next` and
  // `tickets`, in query order.
  const warnings =
    status.warnings.length > 0 || nudge.warnings.length > 0
      ? [...status.warnings, ...nudge.warnings]
      : NO_WARNINGS;
  const nextGroup = view.tab === "build" ? nudge.buildGroup : nudge.planGroup;
  const nudgeClicks = useRef(0);
  const onNudge = () => {
    const t = nudge.target(nudge.item);
    if (!t) return;
    dispatch({ type: "tab", tab: t.tab });
    // A plan carries the click count, so a repeat click starts on the nudge's phase again.
    nudgeClicks.current += 1;
    select(t.sel.kind === "plan" ? { ...t.sel, nonce: nudgeClicks.current } : t.sel);
    if (fold === "narrow") dispatch({ type: "pane", pane: "viewer" });
    if (view.focus === "board") setFocus("split");
  };

  const list =
    view.tab === "build" ? (
      <BuildList
        root={root}
        onFill={toBoard}
        onSelect={(key) => select({ kind: "ticket", key })}
        nextId={nudge.nextTicket}
      />
    ) : (
      <PlanList root={root} onFill={toBoard} onSelect={select} nextPlan={nudge.nextPlan} />
    );
  const viewer = (
    <Viewer
      root={root}
      selected={sel}
      onClose={() => setOpened({ root, sel: null })}
      focused={view.focus === "viewer"}
      onFill={() => setFocus(view.focus === "viewer" ? "split" : "viewer")}
    />
  );

  let columns: string;
  let body: ReactNode;
  if (open.length === 0) {
    columns = gridColumns(fold, "viewer");
    body = (
      <div className="min-h-0 overflow-auto bg-surface-window">
        {message}
        <LaunchScreen recents={recents} dispatch={dispatch} />
      </div>
    );
  } else {
    columns = gridColumns(fold, view.focus);
    if (view.focus === "board") {
      body = message ?? (
        <Board
          tab={view.tab}
          root={root}
          onSelect={select}
          onRestore={toSplit}
          nextTicket={nudge.nextTicket}
          nextPlan={nudge.nextPlan}
        />
      );
    } else if (view.focus === "viewer") {
      body = message ?? viewer;
    } else if (fold === "wide") {
      body = (
        <>
          {message ?? viewer}
          {list}
        </>
      );
    } else if (fold === "folded") {
      body = (
        <>
          {message ?? viewer}
          <ListRail tab={view.tab} counts={counts} nextGroup={nextGroup}>
            {list}
          </ListRail>
        </>
      );
    } else {
      body = (
        <div className="flex min-h-0 min-w-0 flex-col">
          {message}
          <Tabs
            value={view.pane}
            onValueChange={(pane) => dispatch({ type: "pane", pane: pane as Pane })}
            className="min-h-0 flex-1 gap-0"
          >
            <TabsList className="m-2 self-center">
              <TabsTrigger value="viewer">Viewer</TabsTrigger>
              <TabsTrigger value="list">List</TabsTrigger>
            </TabsList>
            <TabsContent value="viewer" className="min-h-0">
              {viewer}
            </TabsContent>
            <TabsContent value="list" className="min-h-0">
              {list}
            </TabsContent>
          </Tabs>
        </div>
      );
    }
  }

  // SPIKE: the terminal column sits between the rail and the viewer in Split focus at the
  // wide and folded folds. It stays mounted (hidden) in every other layout, so no
  // session or screen is lost; the narrow layout has no terminal yet.
  const showTerminal = open.length > 0 && view.focus === "split" && fold !== "narrow";
  if (showTerminal) columns = columns.replace(/^52px /, "52px minmax(380px, 40%) ");

  return (
    <TooltipProvider>
      <div className="grid h-screen grid-rows-[44px_1fr_30px] bg-surface-window">
        <TitleBar
          tab={view.tab}
          onTab={(tab) => dispatch({ type: "tab", tab })}
          focus={view.focus}
          onFocus={setFocus}
        />
        {/* The explicit row keeps long content inside its pane: an implicit row grows to
            the content's height, and the window scrolls the status bar away. */}
        <div
          className="grid min-h-0 grid-rows-[minmax(0,1fr)]"
          style={{ gridTemplateColumns: columns }}
        >
          <WorkspacesRail open={open} selected={view.selected} dispatch={dispatch} />
          <TerminalHost open={open} selected={view.selected} visible={showTerminal} />
          {body}
        </div>
        <StatusBar
          fold={fold}
          name={selected?.name ?? null}
          tab={view.tab}
          active={active ? { name: active.name, phase: active.phase } : null}
          warnings={warnings}
          error={nudge.error}
          nudge={nudge.text}
          onNudge={nudge.target(nudge.item) ? onNudge : undefined}
        />
      </div>
    </TooltipProvider>
  );
}
