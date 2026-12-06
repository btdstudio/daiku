import { PaneHeader } from "@/frame/PaneHeader";
import { Badges } from "@/build/Badges";
import { COLUMN_LABEL } from "@/build/groups";
import { useBuildBoard } from "@/build/useBuildBoard";
import { type BuildInfo, type Column, columnFor } from "@/board/columns";
import { useArtifacts, useReadTicket } from "@/data/hooks";
import { QueryFeedback } from "@/data/QueryFeedback";
import { type Choice, resolveChoice } from "@/changes/choice";
import { EntryChips } from "@/changes/EntryChips";
import { FileList } from "@/changes/FileList";
import { useFileView } from "@/changes/useFileView";
import { phaseStrip } from "@/plan/phaseStrip";
import { useState, type ReactNode } from "react";
import type { TicketView } from "@/generated/TicketView";
import { STATUS_INK, StatusIcon, columnStatus } from "@/status/status";
import { Markdown } from "./Markdown";
import { splitFrontMatter } from "./splitFrontMatter";

/** Shared, so a view without warnings doesn't allocate one each render. */
const EMPTY_WARNINGS: string[] = [];
const NO_FILES: string[] = [];
/** The Ticket entry: the ticket itself, no file. */
const START: Choice = { entry: { kind: "lead" }, file: null };

interface Props {
  root: string | null;
  /** The ticket's `TicketView.path`: a key into the loaded tickets, nothing more. */
  ticketKey: string;
  focused: boolean;
  onFill: () => void;
  onClose?: () => void;
}

/** The frontmatter statuses a column already implies (R18). */
const IMPLIED: Partial<Record<Column, string[]>> = {
  draft: ["draft"],
  ready: ["ready", "published"],
};

/** The `status` row: the state the list shows (`columnFor`), in its colour and icon, with
 *  the file's own status as a quiet note when it adds something. With no state, the raw
 *  status, uncoloured. */
function statusNode(t: TicketView, builds: Map<string, BuildInfo>, closed: Set<string>): ReactNode {
  const col = columnFor(t, builds, closed);
  if (col === null) return t.status;
  const kind = columnStatus(col);
  const note = t.status !== "" && !(IMPLIED[col] ?? []).includes(t.status);
  return (
    <>
      {/* Inline, not inline-flex: an icon has no baseline, so a flex box starting with
          one sits below the field's label. */}
      <span className={STATUS_INK[kind]}>
        <StatusIcon kind={kind} className="mr-1.5 inline align-[-0.2em]" />
        {COLUMN_LABEL[col]}
      </span>
      {note && <span className="text-ink-faint"> · ticket file: {t.status}</span>}
    </>
  );
}

function fields(t: TicketView, status: ReactNode): [string, ReactNode][] {
  const rows: [string, ReactNode][] = [
    ["id", t.id],
    ["type", t.type],
    ["status", status],
    ["repo", t.repo],
    ["change", t.inbox || t.change === "" ? "Inbox" : t.changeClosed ? `${t.change} (closed)` : t.change],
    ["parent", t.parent],
    ["depends on", t.dependsOn.join(", ")],
    ["requirements", t.requirements.join(", ")],
    ["labels", t.labels.join(", ")],
    ["external", Object.entries(t.external).map(([k, v]) => `${k}=${v}`).join(", ")],
  ];
  return rows.filter(([, v]) => v !== "");
}

/** The ticket's fields, badges, build line and body. `info` is the open build, if any. */
function TicketArticle({
  t,
  info,
  builds,
  closed,
  source,
}: {
  t: TicketView;
  info: BuildInfo | undefined;
  builds: Map<string, BuildInfo>;
  closed: Set<string>;
  source: string;
}) {
  return (
    <article className="p-4">
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-list">
        {fields(t, statusNode(t, builds, closed)).map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-ink-faint">{k}</dt>
            <dd className="min-w-0 break-words text-ink-secondary">{v}</dd>
          </div>
        ))}
      </dl>
      <div className="mt-2">
        <Badges ticket={t} />
      </div>
      {info && (
        <p className="mt-2 text-list text-ink-muted">
          Build: {info.build.phase} · {info.build.status}
          {info.holdsLock && <span> · holds the lock on {info.repo}</span>}
        </p>
      )}
      <div className="mt-3">
        <Markdown source={source} />
      </div>
    </article>
  );
}

/** A ticket in the viewer (design D11): its fields, badges and build from the loaded
 *  `TicketView`, and its body read through `read_ticket` (`S-0019` D7). The list's body
 *  holds until the read resolves; a failed read keeps the last good text and metadata.
 *  A ticket with a build (open or closed) also shows the build's phase strip and files;
 *  the "Ticket" entry is the default. The choice resets with the root or the ticket. */
export function TicketPanel({ root, ticketKey, focused, onFill, onClose }: Props) {
  const board = useBuildBoard(root);
  const t = board.tickets.find((x) => x.path === ticketKey);
  const info = t ? board.builds.get(t.id) : undefined;
  const read = useReadTicket(root, t?.path ?? null);

  const key = `${root}\0${ticketKey}`;
  const [pick, setPick] = useState<{ key: string; choice: Choice }>({ key, choice: START });
  if (pick.key !== key) setPick({ key, choice: START });
  const stored = pick.key === key ? pick.choice : START;

  // A build is named by its ticket id; no build means no query (and no UnknownChange).
  const change = t && (info || board.closed.has(t.id)) ? t.id : null;
  const artifacts = useArtifacts(root, change);
  const strip = artifacts.data ? phaseStrip(artifacts.data) : null;
  const other = artifacts.data?.other ?? NO_FILES;
  // Other emptied: back to Ticket, and forget it so returning files don't reopen it.
  const emptied = stored.entry?.kind === "other" && other.length === 0;
  const chosen = emptied ? START : stored;
  if (emptied) setPick({ key, choice: START });
  const r = strip ? resolveChoice(strip, other, chosen) : null;
  const lead = r === null || r.entry.kind === "lead";
  const view = useFileView(root, change ?? "", lead ? null : r.file);

  const warnings =
    board.warnings.length > 0 ||
    read.warnings.length > 0 ||
    artifacts.warnings.length > 0 ||
    view.warnings.length > 0
      ? [...board.warnings, ...read.warnings, ...artifacts.warnings, ...view.warnings]
      : EMPTY_WARNINGS;
  const error = board.error ?? read.error ?? artifacts.error ?? view.error;

  let body;
  if (t) {
    // The list body is only the initial/fallback source; a successful read supplies
    // the current raw text. Its front matter would duplicate the fields above.
    const source = splitFrontMatter(read.data ?? t.body).body;
    const article = (
      <TicketArticle t={t} info={info} builds={board.builds} closed={board.closed} source={source} />
    );
    if (lead) {
      body = article;
    } else {
      let content;
      if (r.entry.kind === "phase" && r.file === null) {
        content = <p className="p-4 text-list text-ink-faint">No files in this phase</p>;
      } else if (view.body !== undefined) {
        content = view.body;
      } else if (view.isPending && r.file !== null) {
        content = <p className="p-4 text-list text-ink-faint">Reading…</p>;
      }
      body = (
        <>
          {r.phase?.skipped && r.phase.reason !== "" && (
            <p className="px-4 pt-2 text-list text-ink-muted">Skipped: {r.phase.reason}</p>
          )}
          {r.files.length > 0 && (
            <FileList
              files={r.files}
              file={r.file}
              onPick={(file) => setPick({ key, choice: { entry: r.entry, file } })}
            />
          )}
          {content}
        </>
      );
    }
  } else if (board.loading) {
    body = <p className="p-4 text-list text-ink-faint">Reading…</p>;
  } else if (board.error !== null && board.tickets.length === 0) {
    body = (
      <p role="alert" className="p-4 text-list text-ink-muted">
        {board.error}
      </p>
    );
  } else {
    body = <p className="p-4 text-list text-ink-faint">This ticket is no longer in the workspace</p>;
  }

  return (
    <section aria-label="Viewer" className="flex h-full min-w-0 flex-col bg-surface-window">
      <PaneHeader
        title={t ? `${t.id} · ${t.title}` : "Ticket"}
        focused={focused}
        onFill={onFill}
        onClose={onClose}
      />
      <div className="min-h-0 flex-1 overflow-auto">
        {t && <QueryFeedback warnings={warnings} error={error} />}
        {t && strip !== null && r && (
          <EntryChips
            strip={strip}
            hasOther={other.length > 0}
            lead={{ label: "Ticket" }}
            entry={r.entry}
            onChoose={(entry) => setPick({ key, choice: { entry, file: null } })}
          />
        )}
        {body}
      </div>
    </section>
  );
}
