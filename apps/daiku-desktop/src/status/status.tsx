import {
  Circle,
  CircleCheck,
  CircleDashed,
  CircleSlash,
  Contrast,
  type LucideIcon,
} from "lucide-react";
import type { Column } from "@/board/columns";
import { NOT_STARTED } from "@/plan/phaseStrip";

// The one place a status colour is spelled (ADR-0014). Colour sits on icons and header
// labels, never on row or card body text. Amber (`--attention`) is also named only in
// StatusBar.tsx and ListRail.tsx: it means "ready for you".

export type StatusKind = "inBuild" | "ready" | "draft" | "done";

/** The status mark of each kind (design.md, Screens/Build). */
export const STATUS_ICON: Record<StatusKind, LucideIcon> = {
  inBuild: Contrast,
  ready: Circle,
  draft: CircleDashed,
  done: CircleCheck,
};

/** Full literal classes, so Tailwind sees them. */
export const STATUS_INK: Record<StatusKind, string> = {
  inBuild: "text-status-in-build",
  ready: "text-status-ready",
  draft: "text-status-draft",
  done: "text-status-done",
};

/** A board or list column as a status; Closed reads as Done (Q2). */
export function columnStatus(c: Column): StatusKind {
  return c === "closed" ? "done" : c;
}

/** A plan gate as a status and the icon that shows it. */
export function gateStatus(gate: string | undefined): { kind: StatusKind; icon: LucideIcon } {
  switch (gate) {
    case "draft":
    case "in-progress":
      return { kind: "inBuild", icon: STATUS_ICON.inBuild };
    case "await-approval":
      return { kind: "ready", icon: STATUS_ICON.ready };
    case "approved":
    case "complete":
      return { kind: "done", icon: STATUS_ICON.done };
    case "skipped":
      return { kind: "done", icon: CircleSlash };
    case NOT_STARTED:
    default:
      return { kind: "draft", icon: STATUS_ICON.draft };
  }
}

/** A status icon in its colour. Always beside text, so it is hidden from readers. */
export function StatusIcon({
  kind,
  icon,
  className = "",
}: {
  kind: StatusKind;
  icon?: LucideIcon;
  className?: string;
}) {
  const Icon = icon ?? STATUS_ICON[kind];
  return <Icon aria-hidden className={`size-3.5 shrink-0 ${STATUS_INK[kind]} ${className}`.trim()} />;
}

/** The neutral mark of the item `daiku next` suggests: text, no status colour. */
export function NextBadge() {
  return (
    <span className="rounded-pill border border-ink-faint px-1.5 text-label text-ink-secondary">
      Next
    </span>
  );
}
