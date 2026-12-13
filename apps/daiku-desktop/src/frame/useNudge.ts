import { useView } from "@/data/hooks";
import type { Selected } from "@/viewer/selected";
import type { Fold } from "./fold";
import type { Tab } from "./viewState";

export interface Nudge {
  /** The status-bar text (`long`, or `short` when narrow), or null before `view` has loaded. */
  text: string | null;
  /** The path of the ticket row marked next, for the next mark. */
  nextTicket: string | null;
  /** The name of the plan marked next, for the next mark. */
  nextPlan: string | null;
  /** The Build list group holding the marked ticket (the rail's highlighted count). */
  buildGroup: string | undefined;
  /** "Plans" when a plan is marked. */
  planGroup: string | undefined;
  /** The `view` warnings; the text, marks and target are unchanged by them. */
  warnings: string[];
  /** The latest `view` read failure, shown beside the nudge; a refetch failure keeps the
   *  last data, so the text, marks and target stay. */
  error: unknown;
  /** Where clicking the nudge goes, or null when it goes nowhere. */
  target: () => { tab: Tab; sel: Selected } | null;
}

/** The nudge (S-0023 D4): the status bar's text, the marks and the click, all from the
 *  `view` read. */
export function useNudge(root: string | null, fold: Fold): Nudge {
  const view = useView(root);
  const next = view.data?.next;

  const nextTicket = next?.ticket ?? null;
  const nextPlan = next?.plan ?? null;
  // The marked row's column, except closed: the rail has no group for it.
  let buildGroup: string | undefined;
  if (nextTicket !== null && view.data) {
    const { columns } = view.data.build;
    for (const column of ["draft", "ready", "inBuild", "done"] as const) {
      if (columns[column].some((r) => r.ticket === nextTicket)) buildGroup = column;
    }
  }

  const target: Nudge["target"] = () => {
    const t = next?.nudge.target;
    if (!t) return null;
    if (t.kind === "ticket" && t.path !== undefined) {
      return { tab: "build", sel: { kind: "ticket", key: t.path } };
    }
    if (t.kind === "plan" && t.name !== undefined && t.phase !== undefined) {
      return { tab: "plan", sel: { kind: "plan", name: t.name, phase: t.phase } };
    }
    return null;
  };

  return {
    text: next ? (fold === "narrow" ? next.nudge.short : next.nudge.long) : null,
    nextTicket,
    nextPlan,
    buildGroup,
    planGroup: nextPlan !== null ? "Plans" : undefined,
    warnings: view.warnings,
    error: view.error,
    target,
  };
}
