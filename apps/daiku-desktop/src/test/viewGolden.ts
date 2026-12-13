// eslint-disable-next-line @typescript-eslint/ban-ts-comment -- test data reads files with node; app tsconfig has no node types.
// @ts-nocheck
// The `daiku view --json` goldens as test data, so the app is tested against what core
// really sends (S-0047 D15). Read with node:fs (Vite will not serve files outside the app
// root). No TOML dependency: a golden's `stdout` is the text between
// `stdout = '''` and the closing `'''`.
import fs from "node:fs";
import path from "node:path";
import { ticket } from "@/board/fixtures";
import type { ArtifactList } from "@/generated/ArtifactList";
import type { TicketList } from "@/generated/TicketList";
import type { TicketView } from "@/generated/TicketView";
import type { Row, View } from "@/generated/View";

const DIR = path.resolve(import.meta.dirname, "../../../../fixtures/json-cases");

/** The golden names (`json-view-next-mixed`, ...) that exist. */
export function goldenNames(): string[] {
  return fs
    .readdirSync(DIR)
    .filter((n) => n.startsWith("json-view-"))
    .sort();
}

/** The stdout of one golden (`json-view-*` or `json-artifacts-*`), parsed. */
function loadCase(name: string): unknown {
  const text = fs.readFileSync(path.join(DIR, name, "case.toml"), "utf8");
  const start = text.indexOf("stdout = '''\n");
  if (start < 0) throw new Error(`golden ${name} has no stdout block`);
  const body = text.slice(start + "stdout = '''\n".length);
  const end = body.indexOf("'''");
  if (end < 0) throw new Error(`golden ${name} stdout block is not closed`);
  return JSON.parse(body.slice(0, end).replaceAll("{TIMESTAMP}", "2026-01-15T00:00:00.000Z"));
}

/** The `view` envelope of one golden. */
export function loadGolden(name: string): { schema: number; data: View; warnings: string[] } {
  return loadCase(name) as { schema: number; data: View; warnings: string[] };
}

/** The `artifacts` envelope of one golden. */
export function loadArtifacts(name: string): { schema: number; data: ArtifactList; warnings: string[] } {
  return loadCase(name) as { schema: number; data: ArtifactList; warnings: string[] };
}

/** Every row of a view, in board order. */
export function allRows(view: View): Row[] {
  const c = view.build.columns;
  return [...c.draft, ...c.ready, ...c.inBuild, ...c.done, ...c.closed];
}

/** The `TicketView` a row stands for: same path, id, title, type, repo and `dependsOn`,
 *  and a file status that agrees with the column. */
export function ticketOf(r: Row): TicketView {
  const m = /^plan\/specs\/([^/]+)\/tickets\//.exec(r.ticket);
  const inbox = m === null;
  return ticket(r.id, {
    path: r.ticket,
    title: r.title,
    type: r.type,
    repo: r.repo,
    dependsOn: r.dependsOn,
    drifted: r.drifted,
    frozen: r.frozen,
    inbox,
    change: m?.[1] ?? "",
    status: r.column === "draft" ? "draft" : r.published ? "published" : "ready",
  });
}

/** A `tickets_list` payload matching a view: one ticket per row. */
export function ticketsOf(view: View): TicketList {
  return { tickets: allRows(view).map(ticketOf), unreadable: view.build.unreadable };
}
