import { invoke } from "@/lib/bridge";
import { useCallback, useEffect, useReducer } from "react";
import type { Focus } from "./fold";
import { defaultPanes, normalizePanes, type PaneId, type Panes } from "./panes";

export type Tab = "plan" | "build";
export type Pane = "viewer" | "list" | "terminal";

const TABS: readonly Tab[] = ["plan", "build"];
const FOCUSES: readonly Focus[] = ["split", "viewer", "board", "terminal"];
const PANES: readonly Pane[] = ["viewer", "list", "terminal"];

/** `value` when it is one of `allowed`, else `fallback`. */
function oneOf<T extends string>(allowed: readonly T[], value: unknown, fallback: T): T {
  return allowed.includes(value as T) ? (value as T) : fallback;
}

/** What `view-state.json` holds (backend/viewstate). Roots are raw. */
export interface ViewState {
  schema: number;
  open: string[];
  recents: string[];
  selected: string | null;
  tab: Tab;
  focus: Focus;
  pane: Pane;
  window: { width: number; height: number } | null;
  panes: Panes;
  /** The list groups the person closed: Build's column keys and Plan's group names. */
  collapsedGroups: string[];
}

/** A root and what is safe to show for it. Never show `root` itself (design D6). */
export interface WorkspaceRef {
  root: string;
  name: string;
  shown: string;
  isWorkspace: boolean;
}

export const RECENTS_CAP = 10;

export interface FrameState {
  view: ViewState;
  refs: Record<string, WorkspaceRef>;
  notWorkspace: WorkspaceRef | null;
  /** Counts changes worth saving; the save effect watches it. */
  changes: number;
}

export type Action =
  | { type: "loaded"; state: ViewState; refs: WorkspaceRef[] }
  | { type: "opened"; ref: WorkspaceRef }
  | { type: "notAWorkspace"; ref: WorkspaceRef }
  | { type: "selected"; root: string }
  | { type: "closed"; root: string }
  | { type: "tab"; tab: Tab }
  | { type: "focus"; focus: Focus }
  | { type: "pane"; pane: Pane }
  | { type: "groupToggled"; name: string }
  | { type: "paneWidth"; pane: "terminal" | "list" | "board"; width: number }
  | { type: "paneCollapsed"; pane: PaneId | "board"; collapsed: boolean };

export const defaultView: ViewState = {
  schema: 1,
  open: [],
  recents: [],
  selected: null,
  tab: "build",
  focus: "split",
  pane: "viewer",
  window: null,
  panes: defaultPanes,
  collapsedGroups: [],
};

export const initialState: FrameState = {
  view: defaultView,
  refs: {},
  notWorkspace: null,
  changes: 0,
};

function changed(s: FrameState, view: ViewState, extra: Partial<FrameState> = {}): FrameState {
  return { ...s, ...extra, view, changes: s.changes + 1 };
}

export function reducer(s: FrameState, a: Action): FrameState {
  switch (a.type) {
    case "loaded": {
      const refs: Record<string, WorkspaceRef> = {};
      for (const r of a.refs) refs[r.root] = r;
      const view: ViewState = {
        ...defaultView,
        ...a.state,
        tab: oneOf(TABS, a.state.tab, defaultView.tab),
        focus: oneOf(FOCUSES, a.state.focus, defaultView.focus),
        pane: oneOf(PANES, a.state.pane, defaultView.pane),
        panes: normalizePanes(a.state.panes),
      };
      return { ...s, view, refs, notWorkspace: null };
    }
    case "opened": {
      const { root } = a.ref;
      const refs = { ...s.refs, [root]: a.ref };
      if (s.view.open.includes(root)) {
        return changed(s, { ...s.view, selected: root }, { refs, notWorkspace: null });
      }
      const recents = [root, ...s.view.recents.filter((r) => r !== root)].slice(0, RECENTS_CAP);
      const view = { ...s.view, open: [...s.view.open, root], recents, selected: root };
      return changed(s, view, { refs, notWorkspace: null });
    }
    case "notAWorkspace":
      return { ...s, notWorkspace: a.ref };
    case "selected":
      if (!s.view.open.includes(a.root)) return s;
      return changed(s, { ...s.view, selected: a.root }, { notWorkspace: null });
    case "closed": {
      const i = s.view.open.indexOf(a.root);
      if (i < 0) return s;
      const open = s.view.open.filter((r) => r !== a.root);
      const selected =
        s.view.selected === a.root ? (open[i] ?? open[i - 1] ?? null) : s.view.selected;
      return changed(s, { ...s.view, open, selected });
    }
    case "tab":
      return changed(s, { ...s.view, tab: a.tab });
    case "focus": {
      // Filling a collapsed pane expands it first (R7). Only from the list view: Board's
      // terminal fills too, and must never change `panes.terminal` (N-0049 R12).
      const { panes } = s.view;
      const next: Panes =
        a.focus === "terminal" && s.view.focus === "split" && panes.terminal.collapsed
          ? { ...panes, terminal: { ...panes.terminal, collapsed: false } }
          : a.focus === "viewer" && panes.viewer.collapsed
            ? { ...panes, viewer: { collapsed: false } }
            : panes;
      return changed(s, { ...s.view, focus: a.focus, panes: next });
    }
    case "pane":
      return changed(s, { ...s.view, pane: a.pane });
    case "groupToggled": {
      const cur = s.view.collapsedGroups;
      const collapsedGroups = cur.includes(a.name) ? cur.filter((n) => n !== a.name) : [...cur, a.name];
      return changed(s, { ...s.view, collapsedGroups });
    }
    case "paneWidth": {
      const cur = s.view.panes[a.pane];
      if (cur.width === a.width) return s;
      const panes = { ...s.view.panes, [a.pane]: { ...cur, width: a.width } };
      return changed(s, { ...s.view, panes });
    }
    case "paneCollapsed": {
      const cur = s.view.panes[a.pane];
      if (cur.collapsed === a.collapsed) return s;
      const panes = { ...s.view.panes, [a.pane]: { ...cur, collapsed: a.collapsed } };
      return changed(s, { ...s.view, panes });
    }
  }
}

/**
 * The frame's state: loads `view-state.json` once and, when `persist` is on, saves
 * on every change. Changes are clicks, so there is nothing to debounce, and a
 * debounced save could be lost at quit. A rejected load leaves the defaults.
 */
export function useViewState(persist = true) {
  const [state, dispatch] = useReducer(reducer, initialState);
  const [ready, markReady] = useReducer(() => true, false);

  useEffect(() => {
    if (!persist) {
      markReady();
      return;
    }
    let live = true;
    invoke<{ state: ViewState; refs: WorkspaceRef[] }>("view_state_load")
      .then((r) => {
        if (live) dispatch({ type: "loaded", state: r.state, refs: r.refs });
      })
      .catch((err) => console.error("view_state_load failed", err))
      .finally(() => {
        if (live) markReady();
      });
    return () => {
      live = false;
    };
  }, [persist]);

  useEffect(() => {
    if (!persist || state.changes === 0) return;
    invoke("view_state_save", { state: state.view }).catch((err) =>
      console.error("view_state_save failed", err),
    );
  }, [persist, state.changes, state.view]);

  const stable = useCallback((a: Action) => dispatch(a), []);
  return { state, dispatch: stable, ready };
}
