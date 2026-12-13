import type { PhaseStep } from "@/generated/PhaseStep";

/** What the strip has chosen. Other and the caller's lead entry are kinds, not names,
 *  so a phase called "other" cannot clash with them. */
export type Entry = { kind: "phase"; name: string } | { kind: "other" } | { kind: "lead" };

/** The caller's state: an entry (null for the default) and a picked file (null for the first). */
export interface Choice {
  entry: Entry | null;
  file: string | null;
}

export interface Resolved {
  /** Never null: the default is resolved. */
  entry: Entry;
  /** Set for a phase entry. */
  phase: PhaseStep | undefined;
  files: string[];
  file: string | null;
}

/** The entry shown, its files and the file shown. Other with no files, a missing phase and
 *  no choice all fall back to the current phase, else the first. Null for an empty strip,
 *  unless the entry is the lead. */
export function resolveChoice(
  strip: PhaseStep[],
  other: string[],
  choice: Choice,
): Resolved | null {
  const { entry } = choice;
  if (entry?.kind === "lead") return { entry, phase: undefined, files: [], file: null };
  if (strip.length === 0) return null;
  if (entry?.kind === "other" && other.length > 0) {
    return { entry, phase: undefined, files: other, file: pick(other, choice.file) };
  }
  const named = entry?.kind === "phase" ? strip.find((p) => p.phase === entry.name) : undefined;
  const phase = named ?? strip.find((p) => p.current) ?? strip[0];
  if (!phase) return null;
  return {
    entry: { kind: "phase", name: phase.phase },
    phase,
    files: phase.files,
    file: pick(phase.files, choice.file),
  };
}

function pick(files: string[], file: string | null): string | null {
  return files.find((f) => f === file) ?? files[0] ?? null;
}
