import { useState } from "react";
import { failureText } from "@/data/envelope";
import { useArtifacts } from "@/data/hooks";
import { QueryFeedback } from "@/data/QueryFeedback";
import { PaneHeader } from "@/frame/PaneHeader";
import { type Choice, resolveChoice } from "@/changes/choice";
import { EntryChips } from "@/changes/EntryChips";
import { FileList } from "@/changes/FileList";
import { useFileView } from "@/changes/useFileView";
import { phaseStrip } from "./phaseStrip";

interface Props {
  root: string | null;
  /** The plan's name. */
  name: string;
  /** A phase to start on (from the nudge); one not in the strip falls back to the current. */
  initialPhase?: string;
  /** The nudge's click count: a repeat click starts on `initialPhase` again. */
  nonce?: number;
  focused: boolean;
  onFill: () => void;
  onClose?: () => void;
}

const EMPTY_WARNINGS: string[] = [];
const NO_FILES: string[] = [];

/** A plan in the viewer (design D6): the phase strip, the chosen phase's files, and
 *  the chosen file read through `read_artifact`. The phase and file choice is local,
 *  and starts again when the plan or the workspace changes. */
export function PlanPanel({ root, name, initialPhase, nonce, focused, onFill, onClose }: Props) {
  const key = `${root}\0${name}\0${initialPhase ?? ""}\0${nonce ?? 0}`;
  const start: { key: string; choice: Choice } = {
    key,
    choice: { entry: initialPhase ? { kind: "phase", name: initialPhase } : null, file: null },
  };
  const [pick, setPick] = useState(start);
  if (pick.key !== key) setPick(start);
  const chosen = pick.key === key ? pick : start;

  const artifacts = useArtifacts(root, name);
  const strip = artifacts.data ? phaseStrip(artifacts.data) : null;
  const other = artifacts.data?.other ?? NO_FILES;
  const r = strip ? resolveChoice(strip, other, chosen.choice) : null;
  // Other emptied: forget it, so other files coming back don't reopen it unasked.
  if (r && chosen.choice.entry?.kind === "other" && r.entry.kind !== "other") {
    setPick({ key, choice: { entry: null, file: null } });
  }
  const view = useFileView(root, name, r?.file ?? null);

  let content;
  if (r?.entry.kind === "phase" && r.file === null) {
    content = <p className="p-4 text-list text-ink-faint">No files in this phase</p>;
  } else if (view.body !== undefined) {
    content = view.body;
  } else if (view.isPending && r?.file != null) {
    content = <p className="p-4 text-list text-ink-faint">Reading…</p>;
  }

  const error = artifacts.error ?? view.error;
  const warnings =
    artifacts.warnings.length > 0 || view.warnings.length > 0
      ? [...artifacts.warnings, ...view.warnings]
      : EMPTY_WARNINGS;
  return (
    <section aria-label="Viewer" className="flex h-full min-w-0 flex-col bg-surface-window">
      <PaneHeader title={name} focused={focused} onFill={onFill} onClose={onClose} />
      <div className="min-h-0 flex-1 overflow-auto">
        {error && (
          <p role="alert" className="px-4 py-2 text-list text-ink-muted">
            {failureText(error)}
          </p>
        )}
        <QueryFeedback warnings={warnings} />
        {strip === null && artifacts.isPending && (
          <p className="p-4 text-list text-ink-faint">Reading…</p>
        )}
        {strip !== null && r && (
          <>
            <EntryChips
              strip={strip}
              hasOther={other.length > 0}
              entry={r.entry}
              onChoose={(entry) => setPick({ key, choice: { entry, file: null } })}
            />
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
          </>
        )}
        {content}
      </div>
    </section>
  );
}
