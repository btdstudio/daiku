/** The split's size rules (S-0028): pure, in logical pixels, no DOM. */

export type PaneId = "terminal" | "viewer" | "list";
export type SplitFold = "wide" | "folded";

export interface Panes {
  /** `width: null` means the fold's default. Collapse never changes the width. */
  terminal: { width: number | null; collapsed: boolean };
  list: { width: number | null; collapsed: boolean };
  viewer: { collapsed: boolean };
  /** Board's own terminal (N-0049). Starts collapsed; never touches `terminal`. */
  board: { width: number | null; collapsed: boolean };
}

/** `board` is the board panel's minimum beside Board's terminal. */
export const MIN: Record<PaneId | "board", number> = { terminal: 360, viewer: 360, list: 260, board: 360 };
export const COLLAPSED: Record<PaneId, number> = { terminal: 16, viewer: 16, list: 52 };
export const DEFAULT = { terminal: 560, list: 340 };
export const FOLDED_TERMINAL = 0.45;
export const MAX_WIDTH = 4000;
export const STEP = 16;
export const STEP_BIG = 64;

export const defaultPanes: Panes = {
  terminal: { width: null, collapsed: false },
  list: { width: null, collapsed: false },
  viewer: { collapsed: false },
  board: { width: null, collapsed: true },
};

const isObj = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);

/** A width rounded to whole pixels when it is in `min..=MAX_WIDTH`, else null. */
function width(v: unknown, min: number): number | null {
  if (typeof v !== "number" || !Number.isFinite(v)) return null;
  const w = Math.round(v);
  return w >= min && w <= MAX_WIDTH ? w : null;
}

/** Same per-field rules as Rust's view_state.rs. The terminal and the viewer are never both collapsed. */
export function normalizePanes(v: unknown): Panes {
  const p = isObj(v) ? v : {};
  const t = isObj(p.terminal) ? p.terminal : {};
  const l = isObj(p.list) ? p.list : {};
  const vw = isObj(p.viewer) ? p.viewer : {};
  const b = isObj(p.board) ? p.board : {};
  const terminalCollapsed = t.collapsed === true;
  return {
    terminal: { width: width(t.width, MIN.terminal), collapsed: terminalCollapsed },
    list: { width: width(l.width, MIN.list), collapsed: l.collapsed === true },
    viewer: { collapsed: vw.collapsed === true && !terminalCollapsed },
    board: { width: width(b.width, MIN.terminal), collapsed: b.collapsed !== false },
  };
}

export interface Sizes {
  terminal: number;
  viewer: number;
  /** Absent in the folded layout. */
  list?: number;
}

/**
 * Pixel sizes for the panels of `fold` in a group `groupWidth` wide. The viewer is the
 * remainder (the terminal, when the viewer is collapsed). When the saved widths don't fit,
 * the list gives way first, then the terminal, each down to its minimum.
 */
export function layoutFor(fold: SplitFold, p: Panes, groupWidth: number): Sizes {
  const hasList = fold === "wide";
  const terminalOpen = !p.terminal.collapsed;
  const viewerOpen = !p.viewer.collapsed;
  const listOpen = hasList && !p.list.collapsed;

  const preferredTerminal =
    p.terminal.width ?? (hasList ? DEFAULT.terminal : Math.round(groupWidth * FOLDED_TERMINAL));
  let list = hasList ? (listOpen ? (p.list.width ?? DEFAULT.list) : COLLAPSED.list) : 0;
  let terminal = terminalOpen ? preferredTerminal : COLLAPSED.terminal;

  if (!viewerOpen) {
    // The terminal is the remainder.
    if (listOpen) list = Math.max(MIN.list, Math.min(list, groupWidth - COLLAPSED.viewer - MIN.terminal));
    terminal = groupWidth - COLLAPSED.viewer - list;
    return hasList ? { terminal, viewer: COLLAPSED.viewer, list } : { terminal, viewer: COLLAPSED.viewer };
  }

  if (!terminalOpen) {
    if (listOpen) list = Math.max(MIN.list, Math.min(list, groupWidth - terminal - MIN.viewer));
  } else {
    const room = groupWidth - MIN.viewer;
    if (listOpen && terminal + list > room) list = Math.max(MIN.list, room - terminal);
    if (terminal + list > room) terminal = Math.max(MIN.terminal, room - list);
  }
  const viewer = groupWidth - terminal - list;
  return hasList ? { terminal, viewer, list } : { terminal, viewer };
}

/** The width a collapsed pane returns to, clamped to fit. */
export function expandedWidth(id: PaneId, fold: SplitFold, p: Panes, groupWidth: number): number {
  if (id === "list" && fold === "folded") return COLLAPSED.list;
  const open: Panes = {
    terminal: { ...p.terminal, collapsed: id === "terminal" ? false : p.terminal.collapsed },
    list: { ...p.list, collapsed: id === "list" ? false : p.list.collapsed },
    viewer: { collapsed: id === "viewer" ? false : p.viewer.collapsed },
    board: p.board,
  };
  return layoutFor(fold, open, groupWidth)[id] ?? COLLAPSED[id];
}

/**
 * Board's two panels in a group `groupWidth` wide: the terminal (its strip when collapsed,
 * else the saved or default width, clamped to leave the board its minimum) and the board.
 */
export function boardLayout(
  fold: SplitFold,
  b: Panes["board"],
  groupWidth: number,
): { terminal: number; board: number } {
  let terminal = COLLAPSED.terminal;
  if (!b.collapsed) {
    const preferred =
      b.width ?? (fold === "wide" ? DEFAULT.terminal : Math.round(groupWidth * FOLDED_TERMINAL));
    const max = Math.max(MIN.terminal, groupWidth - MIN.board);
    terminal = Math.max(MIN.terminal, Math.min(preferred, max));
  }
  return { terminal, board: groupWidth - terminal };
}

/** Pixels to the library's percent unit (0..100). */
export function toPercent(px: Record<string, number>, groupWidth: number): Record<string, number> {
  const out: Record<string, number> = {};
  for (const [k, v] of Object.entries(px)) out[k] = groupWidth > 0 ? (v / groupWidth) * 100 : 0;
  return out;
}

/** The library's percent back to pixels. */
export function toPixels(pct: Record<string, number>, groupWidth: number): Record<string, number> {
  const out: Record<string, number> = {};
  for (const [k, v] of Object.entries(pct)) out[k] = (v / 100) * groupWidth;
  return out;
}

/** A key press's move in px: right is positive, 16px, or 64px with Shift. 0 for other keys. */
export function stepFor(key: string, shift: boolean): number {
  const step = shift ? STEP_BIG : STEP;
  if (key === "ArrowRight") return step;
  if (key === "ArrowLeft") return -step;
  return 0;
}

/** The terminal and the viewer are never both collapsed. */
export function canCollapse(id: PaneId, p: Panes): boolean {
  if (id === "terminal") return !p.viewer.collapsed;
  if (id === "viewer") return !p.terminal.collapsed;
  return true;
}

/**
 * The widths worth saving after a user resize: each of terminal and list that is now
 * expanded (at or above its minimum) and moved from `before`. A pane that only sat at a
 * clamped width keeps its stored one. The terminal is skipped when the viewer is below its
 * minimum, since it is then only the remainder. Layouts are the library's percent maps.
 */
export function movedWidths(
  before: Record<string, number> | undefined,
  after: Record<string, number>,
  groupWidth: number,
): { terminal?: number; list?: number } {
  const out: { terminal?: number; list?: number } = {};
  const viewerPx = ((after.viewer ?? Infinity) / 100) * groupWidth;
  for (const id of ["terminal", "list"] as const) {
    const pct = after[id];
    if (pct === undefined) continue;
    if (id === "terminal" && Math.round(viewerPx) < MIN.viewer) continue;
    const px = (pct / 100) * groupWidth;
    if (Math.round(px) < MIN[id]) continue;
    const prev = before?.[id];
    if (prev !== undefined && Math.abs((prev / 100) * groupWidth - px) < 0.5) continue;
    out[id] = Math.round(px);
  }
  return out;
}
