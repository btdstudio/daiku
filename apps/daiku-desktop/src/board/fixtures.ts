// Test builders for tickets, builds and status.
import type { Record as Adr } from "@/generated/AdrRecord";
import type { ArtifactList } from "@/generated/ArtifactList";
import type { Change } from "@/generated/Change";
import type { Idea } from "@/generated/Idea";
import type { PhaseStep } from "@/generated/PhaseStep";
import type { Status } from "@/generated/Status";
import type { TicketView } from "@/generated/TicketView";
import type { View, Row, PlanRow, IdeaRow, AdrRow, Nudge } from "@/generated/View";

/** The plan machine's phase names, as `Status.planPhases` carries them. */
export const PLAN_PHASES = [
  "intake",
  "research",
  "explore",
  "synthesis",
  "spec",
  "architecture",
  "breakdown",
  "publish",
];

/** The build machine's phase names, as `artifacts` lists them for a build. */
export const BUILD_PHASES = [
  "ticket",
  "requirements",
  "design",
  "tasks",
  "implement",
  "test",
  "review",
  "security",
  "ship",
];

/** An `artifacts` reply for a build: its nine phases, no files unless `over` adds them. */
export function buildList(name: string, over: Partial<ArtifactList> = {}): ArtifactList {
  return withStrip({ change: build(name), phases: BUILD_PHASES, artifacts: [], other: [], ...over });
}

const GATE_KIND: Record<string, Pick<PhaseStep, "kind" | "icon">> = {
  draft: { kind: "inBuild", icon: "half" },
  "in-progress": { kind: "inBuild", icon: "half" },
  "await-approval": { kind: "ready", icon: "open" },
  approved: { kind: "done", icon: "check" },
  complete: { kind: "done", icon: "check" },
  skipped: { kind: "done", icon: "slashed" },
};

/** A fixture's `strip`, built the way core builds it (`daiku artifacts --json`), from the
 *  list's own change, phases and files. For test data only. */
export function withStrip(list: Pick<ArtifactList, "artifacts" | "change" | "other" | "phases"> & { strip?: PhaseStep[] }): ArtifactList {
  const current = list.change.phase || list.phases[0];
  const strip = list.phases.map((phase): PhaseStep => {
    const gate = list.change.gates[phase] ?? "not started";
    return {
      phase,
      gate,
      ...(GATE_KIND[gate] ?? { kind: "draft", icon: "dashed" }),
      skipped: gate === "skipped",
      reason: list.change.reasons[phase] ?? "",
      current: phase === current,
      files: list.artifacts.filter((a) => a.phase === phase).map((a) => a.path),
    };
  });
  return { ...list, strip: list.strip ?? strip };
}

export function ticket(id: string, over: Partial<TicketView> = {}): TicketView {
  return {
    body: "",
    change: "4-plan",
    changeClosed: false,
    dependsOn: [],
    drifted: false,
    external: {},
    frozen: false,
    id,
    inbox: false,
    labels: [],
    parent: "",
    path: `plan/specs/4-plan/tickets/${id}.md`,
    repo: "daiku",
    requirements: [],
    status: "draft",
    title: `Title ${id}`,
    type: "story",
    ...over,
  };
}

export function build(name: string, over: Partial<Change> = {}): Change {
  return {
    gates: {},
    loop: "build",
    name,
    phase: "implement",
    reasons: {},
    repos: ["daiku"],
    sources: [],
    status: "in-progress",
    updatedAt: "2026-01-01T00:00:00.000Z",
    ...over,
  };
}

/** A status for the Plan tab: open plans, with the machine's phase names. */
export function planStatus(plans: Change[]): Status {
  return { ...status([]), plans };
}

export function idea(id: number, over: Partial<Idea> = {}): Idea {
  return {
    body: "",
    changes: [],
    dir: `ideas/${id}-idea`,
    id,
    reason: "",
    slug: "idea",
    status: "open",
    title: `Idea ${id}`,
    updated: "2026-01-02",
    ...over,
  };
}

export function adr(number: number, over: Partial<Adr> = {}): Adr {
  return {
    date: "2026-01-03",
    deciders: "",
    file: `${String(number).padStart(4, "0")}-adr.md`,
    number,
    path: `plan/04_architecture/adr/${String(number).padStart(4, "0")}-adr.md`,
    raw: "",
    slug: "adr",
    status: "accepted",
    title: `Decision ${number}`,
    ...over,
  };
}

export function status(
  builds: { repo: string; holder?: string | null; builds: Change[] }[],
  closedBuilds: string[] = [],
): Status {
  return {
    vcs: "git",
    active: null,
    noChanges: false,
    plans: [],
    builds: builds.map((b) => ({ repo: b.repo, holder: b.holder ?? null, builds: b.builds })),
    closedBuilds,
    planPhases: PLAN_PHASES,
  };
}


/** A success envelope. */
export const ok = (data: unknown) => ({ schema: 1, data, warnings: [] });
/** A Failure envelope. */
export const fail = (kind: string, message: string) => ({ schema: 1, error: { kind, message } });

export function plan(name: string, over: Partial<Change> = {}): Change {
  return {
    gates: {},
    loop: "plan",
    name,
    phase: "",
    reasons: {},
    repos: [],
    sources: [],
    status: "in-progress",
    updatedAt: "2026-01-01T00:00:00.000Z",
    ...over,
  };
}

type ColumnName = Row["column"];

const COLUMN_KIND: Record<ColumnName, Pick<Row, "kind" | "icon">> = {
  draft: { kind: "draft", icon: "dashed" },
  ready: { kind: "ready", icon: "open" },
  inBuild: { kind: "inBuild", icon: "half" },
  done: { kind: "done", icon: "check" },
  closed: { kind: "done", icon: "check" },
};

/** A `view` row for ticket `t` in `column`, as core gives it (test data only). */
export function row(t: TicketView, column: ColumnName, over: Partial<Row> = {}): Row {
  return {
    ticket: t.path,
    id: t.id,
    column,
    ...COLUMN_KIND[column],
    holdsLock: false,
    title: t.title,
    type: t.type,
    repo: t.repo,
    dependsOn: t.dependsOn,
    drifted: t.drifted,
    published: t.status === "published",
    frozen: t.frozen,
    ...over,
  };
}

/** An open build's fields on a row. */
export function building(phase = "implement", gate = "in-progress", repo = "daiku"): Partial<Row> {
  return { phase, gate, gateKind: GATE_KIND[gate]?.kind ?? "draft", buildRepo: repo };
}

/** A `view` plan row for plan `name`, with the gate's kind and icon. */
export function planRow(name: string, over: Partial<PlanRow> = {}): PlanRow {
  const phase = over.phase ?? "intake";
  const gate = over.gate ?? "not started";
  const k = GATE_KIND[gate] ?? { kind: "draft", icon: "dashed" };
  return { name, phase, gate, gateKind: k.kind, icon: k.icon, column: phase, ...over };
}

export function ideaRow(id: number, over: Partial<IdeaRow> = {}): IdeaRow {
  return { id, title: `Idea ${id}`, path: `ideas/${id}-idea/summary.md`, status: "open", ...over };
}

export function adrRow(number: number, over: Partial<AdrRow> = {}): AdrRow {
  const n = String(number).padStart(4, "0");
  return {
    number,
    title: `Decision ${number}`,
    path: `plan/04_architecture/adr/${n}-adr.md`,
    status: "accepted",
    ...over,
  };
}

export interface ViewSpec {
  columns?: Partial<Record<ColumnName, Row[]>>;
  unreadable?: View["build"]["unreadable"];
  plans?: PlanRow[];
  ideas?: IdeaRow[];
  adrs?: AdrRow[];
  /** The marked ticket row's path and plan name. */
  ticket?: string;
  plan?: string;
  nudge?: Partial<Nudge>;
}

const KINDS = {
  draft: COLUMN_KIND.draft,
  ready: COLUMN_KIND.ready,
  inBuild: COLUMN_KIND.inBuild,
  done: COLUMN_KIND.done,
  closed: COLUMN_KIND.closed,
};

/** A `view` reply's data (test data only): the orders and column kinds core sends, the
 *  rows and plans given, and a nudge that says nothing is waiting unless given. */
export function makeView(o: ViewSpec = {}): View {
  const c = o.columns ?? {};
  return {
    build: {
      listOrder: ["inBuild", "ready", "draft", "done"],
      boardOrder: ["draft", "ready", "inBuild", "done", "closed"],
      columnKinds: KINDS,
      columns: {
        draft: c.draft ?? [],
        ready: c.ready ?? [],
        inBuild: c.inBuild ?? [],
        done: c.done ?? [],
        closed: c.closed ?? [],
      },
      unreadable: o.unreadable ?? [],
    },
    plan: { plans: o.plans ?? [], ideas: o.ideas ?? [], adrs: o.adrs ?? [], phases: PLAN_PHASES },
    next: {
      ...(o.ticket !== undefined ? { ticket: o.ticket } : {}),
      ...(o.plan !== undefined ? { plan: o.plan } : {}),
      nudge: { long: "Nothing is waiting on you", short: "Nothing is waiting on you", ...o.nudge },
    },
  };
}

/** A `tickets_list` envelope. */
export const ticketsOk = (list: TicketView[], unreadable: unknown[] = []) =>
  ok({ tickets: list, unreadable });

/** The `status` and `view` replies' data for open plans (test data only): the view's
 *  plan rows are in name order, each at its change's phase, as core gives them. */
export function planData(changes: Change[], over: ViewSpec = {}): { status: Status; view: View } {
  const rows = [...changes]
    .sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0))
    .map((c) => {
      const phase = c.phase || PLAN_PHASES[0] || "intake";
      return planRow(c.name, { phase, gate: c.gates[phase] ?? "not started" });
    });
  return { status: planStatus(changes), view: makeView({ plans: rows, ...over }) };
}
