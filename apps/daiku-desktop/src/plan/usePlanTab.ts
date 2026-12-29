import { useMemo } from "react";
import { failureText, mergeWarnings } from "@/data/envelope";
import { useStatus, useView } from "@/data/hooks";
import type { Change } from "@/generated/Change";
import type { AdrRow, IdeaRow, PlanRow } from "@/generated/View";

/** A view plan row joined by name to its `status` change, for `repos` and `updatedAt`. */
export interface PlanItem {
  row: PlanRow;
  change: Change;
}

export interface PlanTab {
  /** Open plans in the view's order (by name), each with its status change. */
  plans: PlanItem[];
  /** The board's columns, in order. */
  phases: string[];
  /** Every idea, by id, as the view lists them. */
  ideas: IdeaRow[];
  /** Newest number first, as the view lists them. */
  adrs: AdrRow[];
  /** Each group's whole size, keyed by the rail's group name. */
  counts: Record<string, number>;
  /** The `view` warnings, then `status`'s, each text once; the data stays in its fields. */
  warnings: string[];
  /** The first failure of the two queries, `view` first, as `failureText` gives it; the
   *  last data stays in the rest. */
  error: string | null;
  /** `view` has data, which is all ideas and ADRs need. */
  viewLoaded: boolean;
  /** Both queries have data. */
  loaded: boolean;
  loading: boolean;
}

const NONE: never[] = [];

/** The Plan tab's two queries joined: `view`'s plans, ideas and ADRs, with `status` for
 *  each plan's repos and update time, and the rail's counts. A plan with no `status`
 *  match is left out (R8). A failed refetch keeps the last data, with `error` set. */
export function usePlanTab(root: string | null): PlanTab {
  const view = useView(root);
  const status = useStatus(root);
  const planView = view.data?.plan;
  const statusPlans = status.data?.plans;

  const joined = useMemo(() => {
    const byName = new Map((statusPlans ?? NONE).map((c) => [c.name, c]));
    const plans: PlanItem[] = [];
    for (const row of planView?.plans ?? NONE) {
      const change = byName.get(row.name);
      if (change) plans.push({ row, change });
    }
    const ideas = planView?.ideas ?? NONE;
    const adrs = planView?.adrs ?? NONE;
    return {
      plans,
      phases: planView?.phases ?? NONE,
      ideas,
      adrs,
      counts: {
        Plans: plans.length,
        Ideas: ideas.length,
        ADRs: adrs.length,
        References: 0,
      },
    };
  }, [planView, statusPlans]);

  const err = view.error ?? status.error;
  return {
    ...joined,
    warnings: mergeWarnings(view.warnings, status.warnings),
    error: err ? failureText(err) : null,
    viewLoaded: view.data !== undefined,
    loaded: view.data !== undefined && status.data !== undefined,
    loading: root !== null && (view.isPending || status.isPending) && !err,
  };
}
