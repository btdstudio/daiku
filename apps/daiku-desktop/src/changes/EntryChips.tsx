import type { ReactNode } from "react";
import { gateStatus, StatusIcon } from "@/status/status";
import type { StripPhase } from "@/plan/phaseStrip";
import type { Entry } from "./choice";

const BASE =
  "flex items-center gap-1.5 rounded-md border px-2 py-1 text-list outline-none focus-visible:ring-2 focus-visible:ring-ring";

const surface = (chosen: boolean) =>
  chosen ? "border-ink-faint bg-surface-selected" : "border-line bg-surface-raised hover:bg-surface-selected";

function Chip({ p, chosen, onChoose }: { p: StripPhase; chosen: boolean; onChoose: () => void }) {
  const gate = gateStatus(p.status);
  return (
    <button
      type="button"
      onClick={onChoose}
      aria-pressed={chosen}
      aria-current={p.current ? "step" : undefined}
      title={p.skipped && p.reason !== "" ? p.reason : undefined}
      className={`${BASE} ${surface(chosen)} ${p.skipped ? "text-ink-faint line-through" : "text-ink"}`}
    >
      <StatusIcon kind={gate.kind} icon={gate.icon} />
      <span>{p.name}</span>
      <span className={`text-label no-underline ${p.current ? "text-ink-secondary" : "text-ink-faint"}`}>
        {p.current ? `${p.status} · current` : p.status}
      </span>
    </button>
  );
}

/** A chip with a label only: no gate status, icon or current mark. */
function PlainChip({ chosen, onChoose, children }: { chosen: boolean; onChoose: () => void; children: ReactNode }) {
  return (
    <button type="button" onClick={onChoose} aria-pressed={chosen} className={`${BASE} ${surface(chosen)} text-ink`}>
      <span>{children}</span>
    </button>
  );
}

/** The strip: an optional lead chip, one chip per phase, then Other when there are other
 *  files. The caller owns the choice. */
export function EntryChips({
  strip,
  hasOther,
  lead,
  entry,
  onChoose,
}: {
  strip: StripPhase[];
  hasOther: boolean;
  lead?: { label: string };
  entry: Entry;
  onChoose: (e: Entry) => void;
}) {
  return (
    <div role="group" aria-label="Phases" className="flex flex-wrap gap-1.5 px-4 pt-3">
      {lead && (
        <PlainChip chosen={entry.kind === "lead"} onChoose={() => onChoose({ kind: "lead" })}>
          {lead.label}
        </PlainChip>
      )}
      {strip.map((p) => (
        <Chip
          key={p.name}
          p={p}
          chosen={entry.kind === "phase" && entry.name === p.name}
          onChoose={() => onChoose({ kind: "phase", name: p.name })}
        />
      ))}
      {hasOther && (
        <PlainChip chosen={entry.kind === "other"} onChoose={() => onChoose({ kind: "other" })}>
          Other
        </PlainChip>
      )}
    </div>
  );
}
