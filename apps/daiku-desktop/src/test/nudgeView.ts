// `view.next` as core sends it for each kind of waiting item (test data only): the
// marks, both texts and the click target.
import type { ViewSpec } from "@/board/fixtures";

type Next = Pick<ViewSpec, "ticket" | "plan" | "nudge">;

/** Nothing waiting. */
export const NOTHING: Next = {};

/** A build item for ticket `id`. With a `path` the ticket is in the list: it is marked and
 *  the click opens it; without, core gives text only. `state` is the ticket file's status. */
export function buildItem(id: string, path?: string, state = path === undefined ? "" : "draft"): Next {
  const is = state === "" ? "" : state === "draft" ? " is a draft" : ` is ${state}`;
  return {
    ...(path !== undefined ? { ticket: path } : {}),
    nudge: {
      long: `Next: ${id}${is}. Start its build when you're ready.`,
      short: `Next: ${id}${state === "" ? "" : ` · ${state}`}`,
      ...(path !== undefined ? { target: { kind: "ticket", path } } : {}),
    },
  };
}

/** A plan-loop item: approve a phase, or start it. The plan is marked and the click opens it. */
export function planItem(kind: "approve" | "start", phase = "spec", change = "4-plan"): Next {
  return {
    plan: change,
    nudge: {
      long:
        kind === "approve"
          ? `Next: ${change} ${phase} is waiting for your approval`
          : `Next: start ${phase} for ${change}`,
      short: kind === "approve" ? `Next: ${change} · ${phase}` : `Next: ${change} · start ${phase}`,
      target: { kind: "plan", name: change, phase },
    },
  };
}

/** A build-loop start item: the ticket is marked and the click opens it. */
export function buildStart(id: string, path: string, phase = "implement"): Next {
  return {
    ticket: path,
    nudge: {
      long: `Next: start ${phase} for ${id}`,
      short: `Next: ${id} · start ${phase}`,
      target: { kind: "ticket", path },
    },
  };
}

/** An item of a kind the app has no wording for. */
export const MYSTERY: Next = {
  nudge: { long: "Next: something needs you", short: "Next: something needs you" },
};
