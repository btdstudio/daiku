import { type ReactNode, useRef, useState } from "react";
import { Board } from "@/board/Board";
import { BuildList } from "@/build/BuildList";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { TooltipProvider } from "@/components/ui/tooltip";
import { mergeWarnings } from "@/data/envelope";
import { useStatus } from "@/data/hooks";
import { useLiveUpdates } from "@/data/live";
import { COLUMN_LABEL } from "@/build/groups";
import { useBuildBoard } from "@/build/useBuildBoard";
import { PlanList } from "@/plan/PlanList";
import { useSettings } from "@/settings/settings";
import { iconFor } from "@/status/status";
import { usePlanTab } from "@/plan/usePlanTab";
import { TerminalHost } from "@/terminal/TerminalHost";
import { TerminalPane } from "@/terminal/TerminalPane";
import type { Selected } from "@/viewer/selected";
import { Viewer } from "@/viewer/Viewer";
import { useFold } from "./fold";
import { LaunchScreen } from "./LaunchScreen";
import { NotWorkspace } from "./NotWorkspace";
import { BoardPanes } from "./BoardPanes";
import { SplitPanes } from "./SplitPanes";
import { useNudge } from "./useNudge";
import { StatusBar } from "./StatusBar";
import { TitleBar } from "./TitleBar";
import type { Action, FrameState, Pane, WorkspaceRef } from "./viewState";
import { WorkspacesRail } from "./WorkspacesRail";

interface Props {
  state: FrameState;
  dispatch: (a: Action) => void;
}

/** The window: title bar, workspaces rail, the panes for the fold and focus (the
 *  terminal pane first in a split), and the status bar. */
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
  const select = (next: Selected) => {
    setOpened({ root, sel: next });
    if (fold === "narrow") dispatch({ type: "pane", pane: "viewer" });
  };
  const onCardSelect = (next: Selected) => {
    select(next);
    setFocus("split");
  };
  const closeViewer = () => {
    setOpened({ root, sel: null });
    // Set in every fold, so a later shrink to narrow opens on the list, not an empty viewer.
    if (view.pane !== "list") dispatch({ type: "pane", pane: "list" });
    if (view.focus === "viewer") setFocus("split");
  };
  // Only the current tab's queries run for the rail's counts.
  const buildBoard = useBuildBoard(view.tab === "build" ? root : null);
  const buildCounts = buildBoard.counts;
  // The rail's Build groups come from `view`, so it shows none until `view` first loads (D9).
  const buildGroups = buildBoard.groups.map((g) => ({
    key: g.column,
    label: COLUMN_LABEL[g.column],
    icon: iconFor(g.icon),
  }));
  const planCounts = usePlanTab(view.tab === "plan" ? root : null).counts;
  const counts = view.tab === "build" ? buildCounts : planCounts;

  // The nudge (S-0023): the status bar's text, the marks and the click.
  const nudge = useNudge(root, fold);
  const status = useStatus(root);
  const active = status.data?.active?.change;
  // The status bar's feedback (`S-0019`): the settings file's warnings (N-0047), then
  // status's, then the nudge's (the `view` read's), each text once.
  const settings = useSettings();
  const warnings = mergeWarnings(settings.warnings, status.warnings, nudge.warnings);
  const nextGroup = view.tab === "build" ? nudge.buildGroup : nudge.planGroup;
  const nudgeClicks = useRef(0);
  const onNudge = () => {
    const t = nudge.target();
    if (!t) return;
    dispatch({ type: "tab", tab: t.tab });
    // A plan carries the click count, so a repeat click starts on the nudge's phase again.
    nudgeClicks.current += 1;
    select(t.sel.kind === "plan" ? { ...t.sel, nonce: nudgeClicks.current } : t.sel);
    if (view.focus === "board") setFocus("split");
  };

  const groups = {
    collapsed: view.collapsedGroups,
    onToggleGroup: (name: string) => dispatch({ type: "groupToggled", name }),
  };
  const listPane =
    view.tab === "build" ? (
      <BuildList
        {...groups}
        root={root}
        onFill={toBoard}
        onSelect={(key) => select({ kind: "ticket", key })}
        nextPath={nudge.nextTicket}
        selected={sel}
      />
    ) : (
      <PlanList
        {...groups}
        root={root}
        onFill={toBoard}
        onSelect={select}
        nextPlan={nudge.nextPlan}
        selected={sel}
      />
    );
  const viewerPane = (
    <Viewer
      root={root}
      selected={sel}
      onClose={closeViewer}
      focused={view.focus === "viewer"}
      onFill={() => setFocus(view.focus === "viewer" ? "split" : "viewer")}
    />
  );
  // Focusable wrappers, so Cmd+` can move focus out of the terminal. While a
  // wrapper holds focus, its PaneHeader's bottom border shows it.
  const viewer = (
    <div data-pane="viewer" tabIndex={-1} className="group/pane h-full min-h-0 min-w-0 outline-none">
      {viewerPane}
    </div>
  );
  const list = (
    <div data-pane="list" tabIndex={-1} className="group/pane h-full min-h-0 min-w-0 outline-none">
      {listPane}
    </div>
  );
  const boardEl = (
    <div data-pane="board" tabIndex={-1} className="group/pane h-full min-h-0 min-w-0 outline-none">
      <Board
        tab={view.tab}
        root={root}
        onCardSelect={onCardSelect}
        onShowList={toSplit}
        nextPath={nudge.nextTicket}
        nextPlan={nudge.nextPlan}
        selected={sel}
      />
    </div>
  );
  const terminal = (
    <TerminalPane
      focused={view.focus === "terminal"}
      onFill={() => setFocus(view.focus === "terminal" ? "split" : "terminal")}
    />
  );

  // Cmd+` in Board (wide or folded) with the strip collapsed: open it.
  const onReveal =
    view.focus === "board" && fold !== "narrow" && view.panes.board.collapsed
      ? () => dispatch({ type: "paneCollapsed", pane: "board", collapsed: false })
      : undefined;

  let body: ReactNode;
  if (open.length === 0) {
    body = (
      <div className="min-h-0 overflow-auto bg-surface-window">
        {message}
        <LaunchScreen recents={recents} dispatch={dispatch} />
      </div>
    );
  } else {
    if (view.focus === "board") {
      body =
        message ??
        (fold === "narrow" ? (
          boardEl
        ) : (
          <BoardPanes
            key={fold}
            fold={fold}
            board={view.panes.board}
            dispatch={dispatch}
            terminal={terminal}
            content={boardEl}
          />
        ));
    } else if (view.focus === "viewer") {
      body = message ?? viewer;
    } else if (view.focus === "terminal") {
      body = message ?? terminal;
    } else if (fold === "wide" || fold === "folded") {
      body = (
        <SplitPanes
          key={fold}
          fold={fold}
          panes={view.panes}
          dispatch={dispatch}
          terminal={terminal}
          viewer={message ?? viewer}
          list={list}
          tab={view.tab}
          counts={counts}
          buildGroups={buildGroups}
          nextGroup={nextGroup}
          onBoard={toBoard}
        />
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
              <TabsTrigger value="terminal">Terminal</TabsTrigger>
              <TabsTrigger value="viewer">Viewer</TabsTrigger>
              <TabsTrigger value="list">List</TabsTrigger>
            </TabsList>
            <TabsContent value="terminal" className="min-h-0">
              {terminal}
            </TabsContent>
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

  return (
    <TooltipProvider>
      <TerminalHost
        open={open}
        selected={root}
        onReveal={onReveal}
        themeKey={settings.themeKey}
        terminal={settings.terminal}
      >
        <div className="grid h-screen grid-rows-[44px_1fr_30px] bg-surface-window">
          <TitleBar
            tab={view.tab}
            onTab={(tab) => dispatch({ type: "tab", tab })}
          />
          {/* The explicit row keeps long content inside its pane: an implicit row grows to
              the content's height, and the window scrolls the status bar away. */}
          <div
            className="grid min-h-0 grid-cols-[52px_minmax(0,1fr)] grid-rows-[minmax(0,1fr)]"
          >
            <WorkspacesRail open={open} selected={view.selected} dispatch={dispatch} />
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
            onNudge={nudge.target() ? onNudge : undefined}
          />
        </div>
      </TerminalHost>
    </TooltipProvider>
  );
}
